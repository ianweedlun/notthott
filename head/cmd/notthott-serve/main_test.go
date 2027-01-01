package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/urfave/cli/v3"
)

func findFlag(cmd *cli.Command, name string) cli.Flag {
	for _, f := range cmd.Flags {
		for _, n := range f.Names() {
			if n == name {
				return f
			}
		}
	}
	return nil
}

func TestBuildAppShape(t *testing.T) {
	app := buildApp()
	if app.Name != "notthott-serve" {
		t.Fatalf("app name %q", app.Name)
	}
	if app.DefaultCommand != "serve" {
		t.Fatalf("DefaultCommand %q, want serve", app.DefaultCommand)
	}
	want := []string{"serve", "ask", "reprohash", "manifest"}
	if len(app.Commands) != len(want) {
		t.Fatalf("got %d commands, want %d", len(app.Commands), len(want))
	}
	for i, name := range want {
		if app.Commands[i].Name != name {
			t.Errorf("command %d = %q, want %q", i, app.Commands[i].Name, name)
		}
	}
	serve := app.Commands[0]
	wantFlags := map[string]string{
		"addr":        ":8124",
		"icons-dir":   "/home/ian/notthott-icons",
		"map-art-dir": "",
		"models-dir":  "",
	}
	for name, wantVal := range wantFlags {
		f := findFlag(serve, name)
		if f == nil {
			t.Fatalf("serve missing flag %q", name)
		}
		sf, ok := f.(*cli.StringFlag)
		if !ok {
			t.Fatalf("serve flag %q type %T", name, f)
		}
		if sf.Value != wantVal {
			t.Errorf("serve flag %q default %q, want %q", name, sf.Value, wantVal)
		}
	}
	if findFlag(serve, "dsn") == nil {
		t.Fatal("serve missing dsn flag")
	}
}

// --- minimal FastCGI client (test-only) ---

func fcgiWriteRecord(w io.Writer, typ byte, reqID uint16, content []byte) error {
	for len(content) > 32768 {
		if err := fcgiWriteChunk(w, typ, reqID, content[:32768]); err != nil {
			return err
		}
		content = content[32768:]
	}
	return fcgiWriteChunk(w, typ, reqID, content)
}

func fcgiWriteChunk(w io.Writer, typ byte, reqID uint16, content []byte) error {
	var hdr [8]byte
	hdr[0] = 1
	hdr[1] = typ
	binary.BigEndian.PutUint16(hdr[2:4], reqID)
	binary.BigEndian.PutUint16(hdr[4:6], uint16(len(content)))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	_, err := w.Write(content)
	return err
}

func fcgiEncLen(n int) []byte {
	if n < 128 {
		return []byte{byte(n)}
	}
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, uint32(n)|(1<<31))
	return b
}

func fcgiEncPair(buf *bytes.Buffer, name, value string) {
	buf.Write(fcgiEncLen(len(name)))
	buf.Write(fcgiEncLen(len(value)))
	buf.WriteString(name)
	buf.WriteString(value)
}

func fcgiGet(t *testing.T, sockPath, path string) (int, string) {
	t.Helper()
	var dialer net.Dialer
	dialer.Timeout = 5 * time.Second
	conn, err := dialer.Dial("unix", sockPath)
	if err != nil {
		t.Fatalf("dial %s: %v", sockPath, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	const reqID = 1
	if err := fcgiWriteRecord(conn, 1, reqID, []byte{0, 1, 0, 0, 0, 0, 0, 0}); err != nil {
		t.Fatalf("begin: %v", err)
	}
	var pbuf bytes.Buffer
	for _, kv := range [][2]string{
		{"REQUEST_METHOD", "GET"},
		{"REQUEST_URI", path},
		{"SCRIPT_NAME", path},
		{"SERVER_PROTOCOL", "HTTP/1.1"},
		{"SERVER_NAME", "127.0.0.1"},
		{"HTTP_HOST", "127.0.0.1"},
		{"GATEWAY_INTERFACE", "CGI/1.1"},
	} {
		fcgiEncPair(&pbuf, kv[0], kv[1])
	}
	if err := fcgiWriteRecord(conn, 4, reqID, pbuf.Bytes()); err != nil {
		t.Fatalf("params: %v", err)
	}
	if err := fcgiWriteRecord(conn, 4, reqID, nil); err != nil {
		t.Fatalf("params end: %v", err)
	}
	if err := fcgiWriteRecord(conn, 5, reqID, nil); err != nil {
		t.Fatalf("stdin end: %v", err)
	}
	var outBuf bytes.Buffer
	for {
		var hdr [8]byte
		if _, err := io.ReadFull(conn, hdr[:]); err != nil {
			t.Fatalf("read hdr (%s): %v out=%q", path, err, outBuf.String())
		}
		typ := hdr[1]
		clen := int(binary.BigEndian.Uint16(hdr[4:6]))
		plen := int(hdr[6])
		content := make([]byte, clen+plen)
		if _, err := io.ReadFull(conn, content); err != nil {
			t.Fatalf("read body: %v", err)
		}
		content = content[:clen]
		switch typ {
		case 6:
			outBuf.Write(content)
		case 3:
			goto done
		}
	}
done:
	br := bufio.NewReader(bytes.NewReader(outBuf.Bytes()))
	mh, err := textproto.NewReader(br).ReadMIMEHeader()
	if err != nil {
		t.Fatalf("parse fcgi headers %s: %v raw=%q", path, err, outBuf.String())
	}
	body, _ := io.ReadAll(br)
	status := 200
	if st := mh.Get("Status"); st != "" {
		fields := strings.Fields(st)
		if len(fields) > 0 {
			if n, err := strconv.Atoi(fields[0]); err == nil && n > 0 {
				status = n
			}
		}
	}
	return status, string(body)
}

func captureStdout(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	orig := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	os.Stdout = w
	runErr := fn()
	_ = w.Close()
	os.Stdout = orig
	data, _ := io.ReadAll(r)
	return string(data), runErr
}

func TestServerBinaryPGSmoke(t *testing.T) {
	dsn := os.Getenv("SERVERBIN_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("SERVERBIN_TEST_PG_DSN unset")
	}
	// reprohash twice: equal 64-hex.
	var hashes []string
	for i := 0; i < 2; i++ {
		out, err := captureStdout(t, func() error {
			return buildApp().Run(context.Background(), []string{"notthott-serve", "reprohash", "--dsn", dsn})
		})
		if err != nil {
			t.Fatalf("reprohash run %d: %v out=%s", i, err, out)
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(out), &m); err != nil {
			t.Fatalf("reprohash json %d: %v out=%s", i, err, out)
		}
		rh, _ := m["reprohash"].(string)
		if len(rh) != 64 {
			t.Fatalf("reprohash len %d %q", len(rh), rh)
		}
		for _, ch := range rh {
			if !(ch >= '0' && ch <= '9' || ch >= 'a' && ch <= 'f') {
				t.Fatalf("reprohash non-hex %q", rh)
			}
		}
		hashes = append(hashes, rh)
	}
	if hashes[0] != hashes[1] {
		t.Fatalf("reprohash unstable %v", hashes)
	}

	// serve over unix socket + FastCGI /health and /api/v1/manifest.
	sock := filepath.Join(t.TempDir(), "notthott.sock")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() {
		errCh <- buildApp().Run(ctx, []string{"notthott-serve", "serve", "--dsn", dsn, "--addr", "unix:" + sock, "--icons-dir", ""})
	}()
	deadline := time.Now().Add(15 * time.Second)
	for {
		if _, err := os.Stat(sock); err == nil {
			break
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatalf("socket %s never appeared; serve err=%v", sock, <-errCh)
		}
		time.Sleep(100 * time.Millisecond)
	}
	status, body := fcgiGet(t, sock, "/health")
	if status != 200 {
		t.Fatalf("/health status %d body=%q", status, body)
	}
	status, body = fcgiGet(t, sock, "/api/v1/manifest")
	if status != 200 {
		t.Fatalf("/api/v1/manifest status %d body=%q", status, body)
	}
	var man map[string]any
	if err := json.Unmarshal([]byte(body), &man); err != nil {
		t.Fatalf("manifest json: %v body=%q", err, body)
	}
	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("serve shutdown err: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal(fmt.Sprint("serve did not stop"))
	}
}
