package records

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBrowseFilterLabelNPCLevel(t *testing.T) {
	cases := []struct {
		kind  string
		param string
		want  string
	}{
		{"npc", "level_min", "NPC level ≥"},
		{"npc", "level_max", "NPC level ≤"},
		{"quest", "level_min", "Quest level ≥"},
		{"quest", "level_max", "Quest level ≤"},
		{"item", "level_min", "Item level ≥"},
		{"item", "level_max", "Item level ≤"},
		{"spell", "level_min", "Item level ≥"},
		{"object", "level_max", "Item level ≤"},
	}
	for _, tc := range cases {
		ctrl := FilterControl{Param: tc.param, Label: "raw " + tc.param, Type: "number"}
		if got := browseFilterLabel(tc.kind, ctrl, true); got != tc.want {
			t.Errorf("browseFilterLabel(%q, %q, true) = %q, want %q", tc.kind, tc.param, got, tc.want)
		}
	}
	// The NPC index VM carries Kind "npc" (kindMetas); the template path passes
	// it through to browseFilterLabel and must render the NPC wording.
	if kindMetas["npc"].Kind != "npc" {
		t.Fatalf("kindMetas[npc].Kind = %q, want npc", kindMetas["npc"].Kind)
	}
	f := BrowseFilterField{Controls: []FilterControl{
		{Param: "level_min", Label: "NPC level at least", Type: "number"},
		{Param: "level_max", Label: "NPC level at most", Type: "number"},
	}}
	var buf bytes.Buffer
	if err := browseFilterField(kindMetas["npc"].Kind, f).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render npc filter field: %v", err)
	}
	out := buf.String()
	for _, want := range []string{"NPC level ≥", "NPC level ≤"} {
		if !strings.Contains(out, want) {
			t.Errorf("rendered NPC filter field missing %q: %s", want, out)
		}
	}
	if strings.Contains(out, "Item level") {
		t.Errorf("rendered NPC filter field still mentions Item level: %s", out)
	}
}

func writeTestIconPNG(t *testing.T, dir string, id int64) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.RGBA{R: 0x5e, G: 0xb9, B: 0x8a, A: 0xff})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.png", id)), buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write icon png: %v", err)
	}
}

func renderBrowseItemsRows(t *testing.T, items []BrowseItem) string {
	t.Helper()
	vm := BrowseViewModel{
		Meta:  kindMetas["item"],
		Items: items,
		Total: int64(len(items)),
		Page:  1,
	}
	var buf bytes.Buffer
	if err := browseItemsTable(vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render browse items table: %v", err)
	}
	return buf.String()
}

func TestBrowseIconSidecarMissingSlot(t *testing.T) {
	const presentID = int64(133016)
	const missingID = int64(8422168)
	const slotSpan = `<span class="rec-row-ic" aria-hidden="true" style="display:inline-block;width:22px;height:22px;border-radius:4px;background:#1c2026;border:1px solid #23262c;box-sizing:border-box;"></span>`

	dir := t.TempDir()
	writeTestIconPNG(t, dir, presentID)

	SetIconDir(dir)
	t.Cleanup(func() { SetIconDir("") })

	items := []BrowseItem{
		{ID: "1", Name: "Present Icon Item", Href: "/items/1", IconID: presentID, LevelText: "10", SlotText: "Head"},
		{ID: "2", Name: "Missing Icon Item", Href: "/items/2", IconID: missingID, LevelText: "20", SlotText: "Head"},
	}
	out := renderBrowseItemsRows(t, items)

	if got := strings.Count(out, "<img"); got != 1 {
		t.Errorf("sidecar-enabled render has %d <img>, want 1", got)
	}
	if !strings.Contains(out, fmt.Sprintf(`src="/icons/%d.png"`, presentID)) {
		t.Errorf("present row missing /icons/%d.png <img>", presentID)
	}
	if strings.Contains(out, fmt.Sprintf("/icons/%d.png", missingID)) {
		t.Errorf("missing row still references /icons/%d.png", missingID)
	}
	if strings.Contains(out, "data-icon-state") {
		t.Errorf("render must not emit any data-icon-state attribute")
	}
	if got := strings.Count(out, slotSpan); got != 1 {
		t.Errorf("slot span count = %d, want 1", got)
	}

	parts := strings.Split(out, `<td class="bt-name">`)
	if len(parts) != len(items)+1 {
		t.Fatalf("expected %d row cells, got %d", len(items), len(parts)-1)
	}
	if !strings.Contains(parts[1], fmt.Sprintf(`src="/icons/%d.png"`, presentID)) || strings.Contains(parts[1], "rec-row-ic") {
		t.Errorf("present row should render only its <img> tile: %s", parts[1])
	}
	if strings.Contains(parts[2], "<img") || !strings.Contains(parts[2], slotSpan) {
		t.Errorf("missing row should render the slot span and no <img>: %s", parts[2])
	}

	// Empty dir resets the hermetic default: every IconID > 0 renders an <img>
	// exactly as before (no sidecar check on CI runners without icons).
	SetIconDir("")
	outDefault := renderBrowseItemsRows(t, items)
	if got := strings.Count(outDefault, "<img"); got != 2 {
		t.Errorf("hermetic default render has %d <img>, want 2", got)
	}
	if strings.Contains(outDefault, "rec-row-ic") {
		t.Errorf("hermetic default render must not emit slot spans")
	}
	if !strings.Contains(outDefault, fmt.Sprintf(`src="/icons/%d.png"`, missingID)) {
		t.Errorf("hermetic default render missing /icons/%d.png <img>", missingID)
	}
}
