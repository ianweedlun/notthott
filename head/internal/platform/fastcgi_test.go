package platform_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ianweedlun/notthott/head/internal/platform"
)

// --- minimal FastCGI client (test-only) ---

type fcgiPair struct{ k, v string }

type fcgiResult struct {
	status  int
	headers map[string]string
	body    string
}

func fcgiWriteRecord(w io.Writer, typ byte, reqID uint16, content []byte) error {
	var hdr [8]byte
	hdr[0] = 1
	hdr[1] = typ
	binary.BigEndian.PutUint16(hdr[2:4], reqID)
	binary.BigEndian.PutUint16(hdr[4:6], uint16(len(content)))
	// paddingLen 0, reserved 0
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	_, err := w.Write(content)
	return err
}

func fcgiEncodeLen(n int) []byte {
	if n < 128 {
		return []byte{byte(n)}
	}
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, uint32(n)|(1<<31))
	return b
}

func fcgiEncodePair(k, v string) []byte {
	var buf bytes.Buffer
	buf.Write(fcgiEncodeLen(len(k)))
	buf.Write(fcgiEncodeLen(len(v)))
	buf.WriteString(k)
	buf.WriteString(v)
	return buf.Bytes()
}

// fcgiDo sends one request (reqID 1) on conn and reads until END_REQUEST.
func fcgiDo(conn net.Conn, params []fcgiPair, stdinChunks [][]byte) (fcgiResult, error) {
	const reqID = 1
	// FCGI_BEGIN_REQUEST (1), role responder (1)
	begin := make([]byte, 8)
	binary.BigEndian.PutUint16(begin[0:2], 1)
	if err := fcgiWriteRecord(conn, 1, reqID, begin); err != nil {
		return fcgiResult{}, fmt.Errorf("begin: %w", err)
	}
	var pbuf bytes.Buffer
	for _, p := range params {
		pbuf.Write(fcgiEncodePair(p.k, p.v))
	}
	if err := fcgiWriteRecord(conn, 4, reqID, pbuf.Bytes()); err != nil {
		return fcgiResult{}, fmt.Errorf("params: %w", err)
	}
	if err := fcgiWriteRecord(conn, 4, reqID, nil); err != nil { // empty PARAMS terminator
		return fcgiResult{}, fmt.Errorf("params end: %w", err)
	}
	for _, chunk := range stdinChunks {
		if err := fcgiWriteRecord(conn, 5, reqID, chunk); err != nil {
			return fcgiResult{}, fmt.Errorf("stdin: %w", err)
		}
	}
	if err := fcgiWriteRecord(conn, 5, reqID, nil); err != nil { // empty STDIN terminator
		return fcgiResult{}, fmt.Errorf("stdin end: %w", err)
	}

	var stdout bytes.Buffer
	for {
		var hdr [8]byte
		if _, err := io.ReadFull(conn, hdr[:]); err != nil {
			return fcgiResult{}, fmt.Errorf("read header: %w", err)
		}
		if hdr[0] != 1 {
			return fcgiResult{}, fmt.Errorf("bad version %d", hdr[0])
		}
		typ := hdr[1]
		contentLen := int(binary.BigEndian.Uint16(hdr[4:6]))
		paddingLen := int(hdr[6])
		content := make([]byte, contentLen+paddingLen)
		if _, err := io.ReadFull(conn, content); err != nil {
			return fcgiResult{}, fmt.Errorf("read content: %w", err)
		}
		content = content[:contentLen]
		switch typ {
		case 6: // STDOUT
			stdout.Write(content)
		case 7: // STDERR - ignore
		case 3: // END_REQUEST
			return parseFCGIResponse(stdout.Bytes()), nil
		default:
			// ignore others
		}
	}
}

func parseFCGIResponse(out []byte) fcgiResult {
	res := fcgiResult{headers: map[string]string{}}
	s := string(out)
	idx := strings.Index(s, "\r\n\r\n")
	if idx < 0 {
		res.body = s
		return res
	}
	head := s[:idx]
	res.body = s[idx+4:]
	for i, line := range strings.Split(head, "\r\n") {
		if i == 0 {
			// "Status: 201 Created"
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				if code, err := strconv.Atoi(parts[1]); err == nil {
					res.status = code
				}
			}
			continue
		}
		k, v, ok := strings.Cut(line, ": ")
		if !ok {
			k, v, ok = strings.Cut(line, ":")
			v = strings.TrimSpace(v)
		}
		if ok {
			res.headers[k] = v
		}
	}
	return res
}

func startFastCGI(t *testing.T, handler http.Handler, addr string) (context.CancelFunc, chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() { errCh <- platform.ServeFastCGI(ctx, handler, addr) }()
	return cancel, errCh
}

func stopFastCGI(t *testing.T, cancel context.CancelFunc, errCh chan error) {
	t.Helper()
	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("ServeFastCGI: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ServeFastCGI did not return within 5s after cancel")
	}
}

func waitForSocket(t *testing.T, sock string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if fi, err := os.Stat(sock); err == nil && fi.Mode()&os.ModeSocket != 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("socket %s did not appear", sock)
}

func waitForTCP(t *testing.T, addr string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		c, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
		if err == nil {
			_ = c.Close()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("tcp %s did not become dialable", addr)
}

func dialUDS(t *testing.T, sock string) net.Conn {
	t.Helper()
	c, err := net.DialTimeout("unix", sock, 2*time.Second)
	if err != nil {
		t.Fatalf("dial unix: %v", err)
	}
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func getParams(uri string) []fcgiPair {
	return []fcgiPair{
		{"REQUEST_METHOD", "GET"},
		{"SERVER_PROTOCOL", "HTTP/1.1"},
		{"REQUEST_URI", uri},
		{"HTTP_HOST", "test.local"},
		{"REMOTE_ADDR", "127.0.0.1"},
		{"HTTP_X_TEST", "abc"},
	}
}

// --- tests ---

func TestServeFastCGIUDSGet(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "sub", "test.sock")
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Test-Out", "yes")
		w.WriteHeader(http.StatusCreated)
		fmt.Fprintf(w, "%s|%s|%s|%s|%s|%s", r.Method, r.URL.Path, r.URL.RawQuery, r.Host, r.Header.Get("X-Test"), r.RemoteAddr)
	})
	cancel, errCh := startFastCGI(t, handler, "unix:"+sock)
	waitForSocket(t, sock)

	// Perm 0660 while running (poll briefly for chmod to land).
	deadline := time.Now().Add(2 * time.Second)
	for {
		fi, err := os.Stat(sock)
		if err != nil {
			t.Fatalf("stat socket: %v", err)
		}
		if fi.Mode().Perm() == 0660 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("socket perm = %o, want 0660", fi.Mode().Perm())
		}
		time.Sleep(10 * time.Millisecond)
	}

	conn := dialUDS(t, sock)
	res, err := fcgiDo(conn, getParams("/echo?a=1"), nil)
	if err != nil {
		t.Fatalf("fcgiDo: %v", err)
	}
	if res.status != 201 {
		t.Fatalf("status = %d, want 201 (body %q)", res.status, res.body)
	}
	if got := res.headers["X-Test-Out"]; got != "yes" {
		t.Fatalf("X-Test-Out = %q, want yes (headers %v)", got, res.headers)
	}
	wantPrefix := "GET|/echo|a=1|test.local|abc|"
	if !strings.HasPrefix(res.body, wantPrefix) {
		t.Fatalf("body = %q, want prefix %q", res.body, wantPrefix)
	}
	if rest := strings.TrimPrefix(res.body, wantPrefix); !strings.Contains(rest, "127.0.0.1") || rest == "" {
		t.Fatalf("RemoteAddr suffix = %q, want non-empty containing 127.0.0.1", rest)
	}

	stopFastCGI(t, cancel, errCh)
	if _, err := os.Stat(sock); !os.IsNotExist(err) {
		t.Fatalf("socket should be removed after shutdown, stat err = %v", err)
	}
}

func TestServeFastCGIPostBodyChunks(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "test.sock")
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_, _ = w.Write(b)
	})
	cancel, errCh := startFastCGI(t, handler, "unix:"+sock)
	waitForSocket(t, sock)

	body := "hello-fastcgi-body-0123456789"
	params := []fcgiPair{
		{"REQUEST_METHOD", "POST"},
		{"SERVER_PROTOCOL", "HTTP/1.1"},
		{"REQUEST_URI", "/echo-post"},
		{"HTTP_HOST", "test.local"},
		{"REMOTE_ADDR", "127.0.0.1"},
		{"CONTENT_TYPE", "text/plain"},
		{"CONTENT_LENGTH", strconv.Itoa(len(body))},
	}
	chunks := [][]byte{[]byte("hello-fastcgi-"), []byte("body-01234"), []byte("56789")}

	conn := dialUDS(t, sock)
	res, err := fcgiDo(conn, params, chunks)
	if err != nil {
		t.Fatalf("fcgiDo: %v", err)
	}
	if res.status != 200 {
		t.Fatalf("status = %d, want 200 (body %q)", res.status, res.body)
	}
	if res.body != body {
		t.Fatalf("body = %q, want %q", res.body, body)
	}
	stopFastCGI(t, cancel, errCh)
}

func TestServeFastCGIGracefulDrain(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "drain.sock")
	entered := make(chan struct{}, 1)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case entered <- struct{}{}:
		default:
		}
		time.Sleep(150 * time.Millisecond)
		_, _ = w.Write([]byte("done"))
	})
	cancel, errCh := startFastCGI(t, handler, "unix:"+sock)
	waitForSocket(t, sock)

	type outcome struct {
		res fcgiResult
		err error
	}
	outCh := make(chan outcome, 1)
	go func() {
		conn, err := net.DialTimeout("unix", sock, 2*time.Second)
		if err != nil {
			outCh <- outcome{err: err}
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		res, err := fcgiDo(conn, getParams("/slow"), nil)
		outCh <- outcome{res: res, err: err}
	}()

	// Wait until handler is in-flight, then cancel (request must drain).
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("handler never entered")
	}
	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case out := <-outCh:
		if out.err != nil {
			t.Fatalf("client: %v", out.err)
		}
		if out.res.body != "done" {
			t.Fatalf("client body = %q, want done (status %d)", out.res.body, out.res.status)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("client did not receive drained response")
	}

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("ServeFastCGI = %v, want nil", err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("ServeFastCGI did not return after drain")
	}
	if _, err := os.Stat(sock); !os.IsNotExist(err) {
		t.Fatalf("socket should be removed after shutdown, stat err = %v", err)
	}
}

func TestServeFastCGIGuards(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})

	// Non-socket guard: regular file must be refused and left untouched.
	dir := t.TempDir()
	regular := filepath.Join(dir, "keep.sock")
	if err := os.WriteFile(regular, []byte("keep"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := platform.ServeFastCGI(context.Background(), handler, "unix:"+regular); err == nil {
		t.Fatal("ServeFastCGI on regular file: want error, got nil")
	}
	b, err := os.ReadFile(regular)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "keep" {
		t.Fatalf("regular file content = %q, want keep", b)
	}

	if err := platform.ServeFastCGI(context.Background(), handler, "unix:"); err == nil {
		t.Fatal("ServeFastCGI unix: (empty): want error, got nil")
	}
	if err := platform.ServeFastCGI(nil, handler, "127.0.0.1:0"); err == nil { //nolint:staticcheck // intentional nil ctx guard test
		t.Fatal("ServeFastCGI nil ctx: want error, got nil")
	}
}

func TestServeFastCGITCPAndNotHTTP(t *testing.T) {
	// Reserve a free port, then release it for ServeFastCGI.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%s|%s", r.Method, r.URL.Path)
	})
	cancel, errCh := startFastCGI(t, handler, addr)
	waitForTCP(t, addr)

	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatalf("dial tcp: %v", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	res, err := fcgiDo(conn, getParams("/tcp-echo"), nil)
	if err != nil {
		t.Fatalf("fcgiDo tcp: %v", err)
	}
	if res.body != "GET|/tcp-echo" {
		t.Fatalf("tcp body = %q, want GET|/tcp-echo", res.body)
	}
	_ = conn.Close()

	// Plain HTTP must NOT get an HTTP response: socket speaks FastCGI only.
	hc := &http.Client{Timeout: time.Second}
	resp, err := hc.Get("http://" + addr + "/")
	if err == nil {
		_ = resp.Body.Close()
		t.Fatal("plain HTTP GET unexpectedly succeeded; socket must speak FastCGI, not HTTP")
	}

	// Raw HTTP bytes likewise yield no HTTP response bytes.
	raw, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatalf("dial raw: %v", err)
	}
	defer raw.Close()
	_ = raw.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := raw.Write([]byte("GET / HTTP/1.1\r\nHost: x\r\n\r\n")); err != nil {
		t.Fatalf("write raw: %v", err)
	}
	got, _ := io.ReadAll(raw)
	if len(got) != 0 {
		t.Fatalf("raw HTTP got %d bytes %q, want 0 (no HTTP server)", len(got), got)
	}

	stopFastCGI(t, cancel, errCh)
}
