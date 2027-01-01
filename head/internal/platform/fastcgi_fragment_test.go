package platform_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func shortSockDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "fcgif")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// writeFragRecord writes a FastCGI record as separate header and payload
// writes with a scheduling-style pause between them, then performs a trailing
// 0-byte write after a short delay (mirroring clients that issue a separate
// zero-length write or trailing record after the stream terminator).
func writeFragRecord(t *testing.T, conn net.Conn, typ byte, content []byte, pause time.Duration, trailingWrite bool) {
	t.Helper()
	var hdr [8]byte
	hdr[0] = 1
	hdr[1] = typ
	binary.BigEndian.PutUint16(hdr[2:4], 1)
	binary.BigEndian.PutUint16(hdr[4:6], uint16(len(content)))
	if _, err := conn.Write(hdr[:]); err != nil {
		t.Fatalf("fragmented hdr write (type %d): %v", typ, err)
	}
	if pause > 0 {
		time.Sleep(pause)
	}
	if len(content) > 0 {
		if _, err := conn.Write(content); err != nil {
			t.Fatalf("fragmented content write (type %d, len %d): %v", typ, len(content), err)
		}
	}
	if trailingWrite {
		// Give the peer time to process the terminator and finish its response.
		time.Sleep(2 * time.Millisecond)
		if _, err := conn.Write(nil); err != nil {
			t.Fatalf("trailing write after %d terminator: %v", typ, err)
		}
	}
}

func readFragResponse(t *testing.T, conn net.Conn) fcgiResult {
	t.Helper()
	var stdout bytes.Buffer
	for {
		var hdr [8]byte
		if _, err := io.ReadFull(conn, hdr[:]); err != nil {
			t.Fatalf("read response header: %v", err)
		}
		if hdr[0] != 1 {
			t.Fatalf("bad FastCGI version byte %d", hdr[0])
		}
		contentLen := int(binary.BigEndian.Uint16(hdr[4:6]))
		paddingLen := int(hdr[6])
		buf := make([]byte, contentLen+paddingLen)
		if _, err := io.ReadFull(conn, buf); err != nil {
			t.Fatalf("read response body: %v", err)
		}
		switch hdr[1] {
		case 6: // FCGI_STDOUT
			stdout.Write(buf[:contentLen])
		case 3: // FCGI_END_REQUEST
			return parseFCGIResponse(stdout.Bytes())
		}
	}
}

func TestServeFastCGIFragmentedWrites(t *testing.T) {
	t.Run("GET fragmented records with delayed trailing writes", func(t *testing.T) {
		sock := filepath.Join(shortSockDir(t), "sub", "frag.sock")
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Test-Out", "yes")
			w.WriteHeader(http.StatusCreated)
			fmt.Fprintf(w, "%s|%s|%s", r.Method, r.URL.Path, r.URL.RawQuery)
		})
		cancel, errCh := startFastCGI(t, handler, "unix:"+sock)
		defer func() { stopFastCGI(t, cancel, errCh) }()
		waitForSocket(t, sock)

		for i := 0; i < 5; i++ {
			conn := dialUDS(t, sock)
			// BEGIN_REQUEST: responder role, flags 0 (no FCGI_KEEP_CONN).
			begin := make([]byte, 8)
			binary.BigEndian.PutUint16(begin[0:2], 1)
			writeFragRecord(t, conn, 1, begin, 1*time.Millisecond, false)

			// Split encoded params across two non-empty PARAMS records.
			var pbuf bytes.Buffer
			for _, p := range getParams("/frag-get?x=1") {
				pbuf.Write(fcgiEncodePair(p.k, p.v))
			}
			raw := pbuf.Bytes()
			split := len(raw) / 2
			writeFragRecord(t, conn, 4, raw[:split], 1*time.Millisecond, false)
			writeFragRecord(t, conn, 4, raw[split:], 1*time.Millisecond, false)
			writeFragRecord(t, conn, 4, nil, 1*time.Millisecond, false)
			writeFragRecord(t, conn, 5, nil, 1*time.Millisecond, true)

			res := readFragResponse(t, conn)
			if res.status != http.StatusCreated {
				t.Fatalf("status = %d, want 201 (body %q)", res.status, res.body)
			}
			if res.headers["X-Test-Out"] != "yes" {
				t.Fatalf("X-Test-Out = %q, want yes", res.headers["X-Test-Out"])
			}
			if res.body != "GET|/frag-get|x=1" {
				t.Fatalf("body = %q, want %q", res.body, "GET|/frag-get|x=1")
			}
			_ = conn.Close()
		}
	})

	t.Run("POST fragmented stdin chunks", func(t *testing.T) {
		sock := filepath.Join(shortSockDir(t), "post.sock")
		body := "fragmented-fastcgi-post-body-987654321"
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			b, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(b)
		})
		cancel, errCh := startFastCGI(t, handler, "unix:"+sock)
		defer func() { stopFastCGI(t, cancel, errCh) }()
		waitForSocket(t, sock)

		conn := dialUDS(t, sock)
		begin := make([]byte, 8)
		binary.BigEndian.PutUint16(begin[0:2], 1)
		writeFragRecord(t, conn, 1, begin, 1*time.Millisecond, false)

		params := []fcgiPair{
			{"REQUEST_METHOD", "POST"},
			{"SERVER_PROTOCOL", "HTTP/1.1"},
			{"REQUEST_URI", "/frag-post"},
			{"HTTP_HOST", "test.local"},
			{"CONTENT_LENGTH", fmt.Sprint(len(body))},
		}
		var pbuf bytes.Buffer
		for _, p := range params {
			pbuf.Write(fcgiEncodePair(p.k, p.v))
		}
		writeFragRecord(t, conn, 4, pbuf.Bytes(), 1*time.Millisecond, false)
		writeFragRecord(t, conn, 4, nil, 1*time.Millisecond, false)
		writeFragRecord(t, conn, 5, []byte("fragmented-fastcgi-"), 1*time.Millisecond, false)
		writeFragRecord(t, conn, 5, []byte("post-body-987654321"), 1*time.Millisecond, false)
		writeFragRecord(t, conn, 5, nil, 1*time.Millisecond, true)

		res := readFragResponse(t, conn)
		if res.status != http.StatusOK || res.body != body {
			t.Fatalf("got status %d body %q, want 200 body %q", res.status, res.body, body)
		}
		_ = conn.Close()
	})
}
