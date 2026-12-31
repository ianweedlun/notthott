package search

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func TestSearchIconAvailable(t *testing.T) {
	t.Cleanup(func() { SetIconDir("") })

	SetIconDir("")
	if !searchIconAvailable(135349) {
		t.Fatal("hermetic default: expected positive id to be available")
	}
	if searchIconAvailable(0) {
		t.Fatal("expected id 0 to be unavailable")
	}
	if searchIconAvailable(-5) {
		t.Fatal("expected negative id to be unavailable")
	}

	tmp := t.TempDir()
	SetIconDir(tmp)
	if searchIconAvailable(6893245) {
		t.Fatal("empty sidecar dir: expected missing 6893245.png to be unavailable")
	}
	if err := os.WriteFile(filepath.Join(tmp, "135349.png"), []byte{0x89, 0x50, 0x4e, 0x47}, 0o644); err != nil {
		t.Fatalf("write png: %v", err)
	}
	if !searchIconAvailable(135349) {
		t.Fatal("expected 135349.png present to be available")
	}
	if searchIconAvailable(135846) {
		t.Fatal("expected missing 135846.png to be unavailable")
	}
}

func TestSearchIconTileSidecarFallback(t *testing.T) {
	t.Cleanup(func() { SetIconDir("") })

	ctx := context.Background()

	SetIconDir(t.TempDir())
	var missing bytes.Buffer
	if err := searchIconTile(6893245, 22).Render(ctx, &missing); err != nil {
		t.Fatalf("render missing tile: %v", err)
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(missing.String()))
	if err != nil {
		t.Fatalf("parse missing tile html: %v", err)
	}
	if got := doc.Find("img").Length(); got != 0 {
		t.Fatalf("missing png: expected 0 <img>, got %d (%s)", got, missing.String())
	}
	html := missing.String()
	if !strings.Contains(html, `<span class="s-ic s-ic-off"`) {
		t.Fatalf("missing png: expected s-ic s-ic-off placeholder, got %s", html)
	}
	if !strings.Contains(html, "width:22px;height:22px;") {
		t.Fatalf("missing png: expected 22px placeholder size, got %s", html)
	}
	if !strings.Contains(html, `aria-hidden="true"`) {
		t.Fatalf("missing png: expected aria-hidden placeholder, got %s", html)
	}

	SetIconDir("")
	var present bytes.Buffer
	if err := searchIconTile(135349, 22).Render(ctx, &present); err != nil {
		t.Fatalf("render present tile: %v", err)
	}
	doc, err = goquery.NewDocumentFromReader(strings.NewReader(present.String()))
	if err != nil {
		t.Fatalf("parse present tile html: %v", err)
	}
	if got := doc.Find("img").Length(); got != 1 {
		t.Fatalf("hermetic default: expected 1 <img>, got %d (%s)", got, present.String())
	}
	if got := doc.Find(`span.s-ic img[src="/icons/135349.png"]`).Length(); got != 1 {
		t.Fatalf("hermetic default: expected /icons/135349.png inside span.s-ic, got %s", present.String())
	}
}
