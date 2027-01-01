package gatekit

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ianweedlun/notthott/head/internal/platform"
)

func startFcgiBridge(t *testing.T, handler http.Handler) string {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "s.sock")
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() { errCh <- platform.ServeFastCGI(ctx, handler, "unix:"+sock) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-errCh:
			if err != nil {
				t.Errorf("ServeFastCGI: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("ServeFastCGI did not return after cancel")
		}
	})
	deadline := time.Now().Add(3 * time.Second)
	for {
		if fi, err := os.Stat(sock); err == nil && fi.Mode()&os.ModeSocket != 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("socket %s did not appear", sock)
		}
		time.Sleep(10 * time.Millisecond)
	}
	ts := httptest.NewServer(newFastCGIHTTPHandler(sock))
	t.Cleanup(ts.Close)
	return ts.URL
}

func TestFcgiBridgeGetForwardsQueryAndHeaders(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header()["X-Multi"] = []string{"one", "two"}
		w.WriteHeader(http.StatusCreated)
		fmt.Fprintf(w, "q=%s|hx=%s|xtest=%s|host_nonempty=%t|method=%s", r.URL.RawQuery, r.Header.Get("Hx-Request"), r.Header.Get("X-Test"), r.Host != "", r.Method)
	})
	base := startFcgiBridge(t, handler)
	req, err := http.NewRequest(http.MethodGet, base+"/echo?a=1&b=two", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("HX-Request", "true")
	req.Header.Set("X-Test", "abc")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body %q)", resp.StatusCode, body)
	}
	if got := resp.Header.Values("X-Multi"); len(got) != 2 || got[0] != "one" || got[1] != "two" {
		t.Fatalf("X-Multi = %v, want [one two]", got)
	}
	want := "q=a=1&b=two|hx=true|xtest=abc|host_nonempty=true|method=GET"
	if string(body) != want {
		t.Fatalf("body = %q, want %q", body, want)
	}
}

func TestFcgiBridgeRedirectPassesThrough(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "/target?x=1")
		w.WriteHeader(http.StatusFound)
	})
	base := startFcgiBridge(t, handler)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(base + "/redir")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("status = %d, want 302", resp.StatusCode)
	}
	if got := resp.Header.Get("Location"); got != "/target?x=1" {
		t.Fatalf("Location = %q, want %q", got, "/target?x=1")
	}
}

func TestFcgiBridgePostLargeBody(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "read body", http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(b)
	})
	base := startFcgiBridge(t, handler)
	payload := bytes.Repeat([]byte("0123456789abcdef"), 80*1024/16)
	resp, err := http.Post(base+"/echo-post", "application/octet-stream", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	got, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("body mismatch: got %d bytes, want %d byte-identical", len(got), len(payload))
	}
}

func TestFcgiBridgeNotFoundPassesThrough(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, "nope\n")
	})
	base := startFcgiBridge(t, handler)
	resp, err := http.Get(base + "/missing")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
	if string(body) != "nope\n" {
		t.Fatalf("body = %q, want %q", body, "nope\n")
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Fatalf("Content-Type = %q", ct)
	}
}
