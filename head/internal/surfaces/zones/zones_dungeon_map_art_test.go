package zones

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/platform"
)

const realSpecFloorDir = "/home/ian/notthott-backups/dungeon-art-poc/spec-floors"

func copyRealDungeonFloor(t *testing.T, dir, name string) {
	t.Helper()
	src := filepath.Join(realSpecFloorDir, name)
	data, err := os.ReadFile(src)
	if err != nil {
		t.Skipf("real spec floor %s unavailable: %v", src, err)
	}
	dstDir := filepath.Join(dir, "dungeon")
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dstDir, name), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func dungeonArtServer(t *testing.T) (http.Handler, string) {
	t.Helper()
	dir := t.TempDir()
	copyRealDungeonFloor(t, dir, "d36_f1.png")
	copyRealDungeonFloor(t, dir, "d36_f2.png")
	// Legacy zone art alongside, to prove no route collision.
	legacyDir := filepath.Join(dir, "zone", "art")
	if err := os.MkdirAll(legacyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	legacyPNG, err := os.ReadFile(filepath.Join(realSpecFloorDir, "d36_f1.png"))
	if err != nil {
		t.Skipf("real spec floor unavailable: %v", err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "1436.png"), legacyPNG, 0o644); err != nil {
		t.Fatal(err)
	}
	prev := mapArtDir
	SetMapArtDir(dir)
	t.Cleanup(func() { SetMapArtDir(prev) })
	return platform.NewRouterWithPinger(nil, nil, Routes()), dir
}

func getPath(t *testing.T, srv http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestDungeonMapArtServesRealPNGAndLegacyUnchanged(t *testing.T) {
	srv, dir := dungeonArtServer(t)
	want, err := os.ReadFile(filepath.Join(dir, "dungeon", "d36_f1.png"))
	if err != nil {
		t.Fatal(err)
	}
	rec := getPath(t, srv, "/map-art/dungeon/d36_f1.png")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /map-art/dungeon/d36_f1.png status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Fatalf("Content-Type = %q, want image/png", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=604800, immutable" {
		t.Fatalf("Cache-Control = %q, want legacy immutable value", cc)
	}
	body, _ := io.ReadAll(rec.Result().Body)
	if !bytes.Equal(body, want) {
		t.Fatalf("served bytes differ from sidecar (%d vs %d bytes)", len(body), len(want))
	}
	// Floor 2 also serves.
	if r2 := getPath(t, srv, "/map-art/dungeon/d36_f2.png"); r2.Code != http.StatusOK {
		t.Fatalf("GET d36_f2.png status = %d, want 200", r2.Code)
	}
	// Legacy single-segment route still works (no collision).
	lrec := getPath(t, srv, "/map-art/1436.png")
	if lrec.Code != http.StatusOK {
		t.Fatalf("legacy GET /map-art/1436.png status = %d, want 200", lrec.Code)
	}
	// Missing PNG -> 404, never a broken-image 200.
	if mrec := getPath(t, srv, "/map-art/dungeon/d36_f9.png"); mrec.Code != http.StatusNotFound {
		t.Fatalf("missing floor status = %d, want 404", mrec.Code)
	}
}

func TestDungeonMapArtRejectsTraversalAndBadNames(t *testing.T) {
	srv, _ := dungeonArtServer(t)
	for _, path := range []string{
		"/map-art/dungeon/..%2f..%2fd36_f1.png",
		"/map-art/dungeon/%2e%2e%2fd36_f1.png",
		"/map-art/dungeon/%2e%2e.png",
		"/map-art/dungeon/d36_f1.jpg",
		"/map-art/dungeon/d36_f1.png.exe",
		"/map-art/dungeon/x36_f1.png",
		"/map-art/dungeon/d36_f1",
		"/map-art/dungeon/d36_f-1.png",
		"/map-art/dungeon/D36_f1.png",
		"/map-art/dungeon/d36_f1.png%00",
		"/map-art/dungeon/",
	} {
		rec := getPath(t, srv, path)
		if rec.Code == http.StatusOK {
			t.Errorf("GET %s status = 200, want rejection (400/404)", path)
		}
		if rec.Code != http.StatusNotFound && rec.Code != http.StatusBadRequest {
			t.Errorf("GET %s status = %d, want 400 or 404", path, rec.Code)
		}
	}
	for _, bad := range []string{"../d36_f1.png", "..\\d36_f1.png", "/etc/passwd", "d36_f1.jpg", "", "d36_f1.png/extra"} {
		if DungeonMapImageExists(bad) {
			t.Errorf("DungeonMapImageExists(%q) = true, want false", bad)
		}
	}
	if !DungeonMapImageExists("d36_f1.png") {
		t.Error("DungeonMapImageExists(d36_f1.png) = false, want true for copied real PNG")
	}
	if DungeonMapImageExists("d36_f9.png") {
		t.Error("DungeonMapImageExists(d36_f9.png) = true for missing PNG, want false")
	}
	// Unset dir -> 404 cleanly.
	prev := mapArtDir
	SetMapArtDir("")
	t.Cleanup(func() { SetMapArtDir(prev) })
	if rec := getPath(t, srv, "/map-art/dungeon/d36_f1.png"); rec.Code != http.StatusNotFound {
		t.Fatalf("unset mapArtDir status = %d, want 404", rec.Code)
	}
	if DungeonMapImageExists("d36_f1.png") {
		t.Error("DungeonMapImageExists with unset dir = true, want false")
	}
}

func TestDungeonMapArtRouteRegistered(t *testing.T) {
	found := false
	for _, rt := range Routes() {
		if rt.Method == http.MethodGet && rt.Pattern == "/map-art/dungeon/{file}" {
			found = true
		}
		if rt.Method == http.MethodGet && rt.Pattern == "/map-art/{file}" {
			// legacy route must remain
			continue
		}
	}
	if !found {
		t.Fatal("route GET /map-art/dungeon/{file} not registered")
	}
}
