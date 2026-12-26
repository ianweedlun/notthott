package ask

import (
	"path/filepath"
	"testing"
)

func TestAskMapArtLookupCandidatesAndDimensions(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("NOTTHOTT_MAP_ART_DIR", dir)

	if _, ok := findSidecarArt(1436); ok {
		t.Fatal("expected missing art before fixture creation")
	}
	writeSidecarPNG(t, dir, filepath.Join("zone", "art", "1436.png"), 200, 150)
	art, ok := findSidecarArt(1436)
	if !ok || art.Width != 200 || art.Height != 150 {
		t.Fatalf("zone/art candidate: got %+v ok=%v want 200x150", art, ok)
	}
	writeSidecarPNG(t, dir, filepath.Join("zone", "1436.png"), 90, 60)
	writeSidecarPNG(t, dir, "1436.png", 120, 80)
	art, ok = findSidecarArt(1436)
	if !ok || art.Width != 120 || art.Height != 80 {
		t.Fatalf("<dir>/<uimap>.png must win first: got %+v", art)
	}
	// Third candidate <dir>/zone/<uimap>.png.
	writeSidecarPNG(t, dir, filepath.Join("zone", "1431.png"), 75, 50)
	if art, ok := findSidecarArt(1431); !ok || art.Width != 75 || art.Height != 50 {
		t.Fatalf("zone/<uimap>.png candidate: got %+v ok=%v", art, ok)
	}
}
