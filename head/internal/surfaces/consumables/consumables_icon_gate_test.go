package consumables

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func writeConsumableIconPNG(t *testing.T, dir string, id int64) {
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

func renderConsumablesRows(t *testing.T, rows []BrowseRow) string {
	t.Helper()
	q := &stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 863001},
		opts: BrowseOptions{Qualities: []int{1}, Slots: []int{0}},
		rows: rows,
		total: int64(len(rows)),
	}
	router := newTestRouter(q)
	req := httptest.NewRequest(http.MethodGet, "/consumables", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /consumables status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

func TestBrowseIconSidecarMissingSlot(t *testing.T) {
	const presentID = int64(133972)
	const missingID = int64(6893245)
	const slotSpan = `<span class="consumable-icon-slot" aria-hidden="true" style="display:inline-block;width:24px;height:24px;border-radius:4px;background:#1c2026;border:1px solid #23262c;box-sizing:border-box;"></span>`

	dir := t.TempDir()
	writeConsumableIconPNG(t, dir, presentID)

	SetIconDir(dir)
	t.Cleanup(func() { SetIconDir("") })

	rows := []BrowseRow{
		{ID: "117", Name: "Tough Jerky", Quality: intPtr(1), ItemLevel: intPtr(5), RequiredLevel: intPtr(1), IconID: presentID},
		{ID: "244231", Name: "Stillwater Fisher Attire", Quality: intPtr(1), ItemLevel: intPtr(5), RequiredLevel: intPtr(1), IconID: missingID},
	}
	out := renderConsumablesRows(t, rows)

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

	doc := semtest.ParseHTML(t, out)
	missingRow := findTableRow(doc, "/items/244231")
	if missingRow == nil {
		t.Fatal("row for missing-icon item 244231 not found")
	}
	if missingRow.Find("img").Length() != 0 {
		t.Errorf("missing-icon row rendered an <img>")
	}
	if missingRow.Find("span.consumable-icon-slot").Length() != 1 {
		t.Errorf("missing-icon row did not render the slot span")
	}
	if missingRow.Find(`a[data-notthott="item:244231"]`).Length() != 1 {
		t.Errorf("missing-icon row lost its data-notthott item link")
	}

	// Empty dir resets the hermetic default: every IconID > 0 renders an <img>
	// exactly as before (no sidecar check on CI runners without icons).
	SetIconDir("")
	outDefault := renderConsumablesRows(t, rows)
	if got := strings.Count(outDefault, "<img"); got != 2 {
		t.Errorf("hermetic default render has %d <img>, want 2", got)
	}
	if strings.Contains(outDefault, "consumable-icon-slot") {
		t.Errorf("hermetic default render must not emit slot spans")
	}
	if !strings.Contains(outDefault, fmt.Sprintf(`src="/icons/%d.png"`, presentID)) {
		t.Errorf("hermetic default render missing /icons/%d.png <img>", presentID)
	}
	if !strings.Contains(outDefault, fmt.Sprintf(`src="/icons/%d.png"`, missingID)) {
		t.Errorf("hermetic default render missing /icons/%d.png <img>", missingID)
	}
}
