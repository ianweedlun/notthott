package static

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEmbeddedSourceSerif4Assets(t *testing.T) {
	font, err := FS.ReadFile("fonts/source-serif-4-latin.woff2")
	if err != nil {
		t.Fatalf("ReadFile font: %v", err)
	}
	if len(font) < 1024 || len(font) >= 150*1024 {
		t.Fatalf("unexpected font size %d", len(font))
	}
	if !bytes.HasPrefix(font, []byte("wOF2")) {
		t.Fatalf("font magic bytes %q, want wOF2", font[:4])
	}

	f, err := http.FS(FS).Open("/fonts/source-serif-4-latin.woff2")
	if err != nil {
		t.Fatalf("http.FS Open font: %v", err)
	}
	_ = f.Close()

	ofl, err := FS.ReadFile("fonts/OFL-source-serif-4.txt")
	if err != nil {
		t.Fatalf("ReadFile OFL: %v", err)
	}
	if !strings.Contains(string(ofl), "SIL OPEN FONT LICENSE Version 1.1") {
		t.Fatalf("OFL text missing SIL OPEN FONT LICENSE Version 1.1 header")
	}

	h := http.StripPrefix("/static/", http.FileServer(http.FS(FS)))
	for _, path := range []string{"/static/fonts/source-serif-4-latin.woff2", "/static/fonts/OFL-source-serif-4.txt"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", path, rec.Code)
		}
		if rec.Body.Len() == 0 {
			t.Fatalf("GET %s returned empty body", path)
		}
	}
}
