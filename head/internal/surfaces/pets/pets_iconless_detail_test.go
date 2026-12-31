package pets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Owner ruling 10A: an iconless pet-family detail hero renders a clean
// empty 48x48 tile (no visible "?" / "no icon") and an honest provenance
// sentence, instead of a placeholder tile plus a dangling placeholder note.
func TestPetDetailIconlessCleanTile(t *testing.T) {
	q := sampleQuerier(t)

	// Remote Control (28) has no icon_fdid statement in the fixture.
	rec, doc := serveTest(t, q, "/pets/28")
	if rec.Code != 200 {
		t.Fatalf("detail 28 status = %d", rec.Code)
	}
	body := rec.Body.String()
	visible := outsideDetailsText(t, body)
	if strings.Contains(visible, "no icon") {
		t.Errorf("detail 28 visible text must not contain 'no icon': %q", visible)
	}
	if strings.Contains(strings.TrimSpace(visible), "?") {
		t.Errorf("detail 28 visible text must not contain a standalone '?' tile: %q", visible)
	}
	if strings.Contains(visible, "showing a placeholder") {
		t.Errorf("detail 28 visible text must not mention a placeholder: %q", visible)
	}
	if !strings.Contains(visible, "Icon image not recorded in this client build.") {
		t.Errorf("detail 28 must carry the honest icon sentence outside <details>: %q", visible)
	}
	if strings.Contains(body, "showing a placeholder") {
		t.Error("detail 28 raw HTML must not mention showing a placeholder")
	}

	tiles := doc.Find("span.pf-tile-lg")
	if tiles.Length() != 1 {
		t.Fatalf("detail 28 pf-tile-lg tiles = %d, want 1", tiles.Length())
	}
	tile := tiles.First()
	if aria, _ := tile.Attr("aria-hidden"); aria != "true" {
		t.Errorf("iconless tile aria-hidden = %q, want true", aria)
	}
	if strings.TrimSpace(tile.Text()) != "" {
		t.Errorf("iconless tile text = %q, want empty", tile.Text())
	}
	if st, has := tile.Attr("data-icon-state"); has && st == "placeholder" {
		t.Error("iconless tile must not carry data-icon-state=placeholder")
	}
	if tile.Find("img").Length() != 0 {
		t.Error("iconless tile must not render an <img>")
	}

	// Icon-present path unchanged: with the PNG in the sidecar dir, Wolf
	// (1) detail still renders the real <img> tile and no icon sentence.
	if err := os.WriteFile(filepath.Join(iconDir, "132203.png"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec1, doc1 := serveTest(t, q, "/pets/1")
	if rec1.Code != 200 {
		t.Fatalf("detail 1 status = %d", rec1.Code)
	}
	img := doc1.Find("span.pf-tile-lg img[src='/icons/132203.png']")
	if img.Length() != 1 {
		t.Fatalf("detail 1 icon-present <img> count = %d, want 1", img.Length())
	}
	if visible1 := outsideDetailsText(t, rec1.Body.String()); strings.Contains(visible1, "Icon image not recorded in this client build.") {
		t.Errorf("detail 1 icon-present must not carry the iconless sentence: %q", visible1)
	}
	// Icon recorded but PNG absent (HasIconStmt branch): no placeholder
	// wording either.
	q2 := sampleQuerier(t)
	rec2, _ := serveTest(t, q2, "/pets/1")
	if visible2 := outsideDetailsText(t, rec2.Body.String()); strings.Contains(visible2, "showing a placeholder") {
		t.Errorf("detail 1 icon-recorded-but-missing must not mention a placeholder: %q", visible2)
	}
}
