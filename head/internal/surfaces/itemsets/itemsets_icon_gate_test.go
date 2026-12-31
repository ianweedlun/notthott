package itemsets

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func writeItemSetIconPNG(t *testing.T, dir string, id int64) {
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

func TestDetailMemberIconSidecarMissingSlot(t *testing.T) {
	const presentID = int64(132519)
	const missingID = int64(6893245)
	const slotSpan = `<span aria-hidden="true" style="display:inline-block;width:28px;height:28px;border-radius:4px;background:#1c2026;border:1px solid #23262c;box-sizing:border-box;" class="member-item-icon shrink-0"></span>`

	dir := t.TempDir()
	writeItemSetIconPNG(t, dir, presentID)

	SetIconDir(dir)
	t.Cleanup(func() { SetIconDir("") })

	icon := int64(132519)
	rec := &oracle2.ItemSetRecord{
		ID:     "201",
		Name:   "Arcanist Regalia",
		IconID: &icon,
		Members: []oracle2.ItemSetMember{
			{ID: 16802, Name: strPtr("Arcanist Belt")},
			{ID: 244231, Name: strPtr("Stillwater Fisher Attire")},
		},
	}
	q := &memberIconStubQuerier{
		stubQuerier: &stubQuerier{
			meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 863001},
			rec:  rec,
		},
		icons: map[int64]int64{
			16802:  presentID,
			244231: missingID,
		},
	}
	res := newDetailReq(t, "/item-sets/201", q)
	if res.Code != http.StatusOK {
		t.Fatalf("detail status = %d, want 200 (body: %s)", res.Code, res.Body.String())
	}
	body := res.Body.String()

	if strings.Contains(body, "data-icon-state") {
		t.Errorf("render must not emit any data-icon-state attribute")
	}
	if strings.Contains(body, fmt.Sprintf(`/icons/%d.png`, missingID)) {
		t.Errorf("missing member still references /icons/%d.png", missingID)
	}
	if got := strings.Count(body, slotSpan); got != 1 {
		t.Errorf("member slot span count = %d, want 1", got)
	}

	doc := semtest.ParseHTML(t, body)
	if doc.Find(`img.member-item-icon[src="/icons/132519.png"]`).Length() != 1 {
		t.Errorf("present member missing img.member-item-icon for /icons/%d.png", presentID)
	}
	if got := doc.Find("img.member-item-icon").Length(); got != 1 {
		t.Errorf("img.member-item-icon count = %d, want 1 (missing member must not emit an img)", got)
	}
	if doc.Find(`li:has(span.member-item-icon) > span.member-item-icon`).Length() != 1 {
		t.Errorf("missing member did not render the 28x28 slot span")
	}
	for _, id := range []string{"16802", "244231"} {
		sel := doc.Find(`a[href="/items/` + id + `"]`)
		if sel.Length() != 1 {
			t.Fatalf("member link /items/%s count = %d, want 1", id, sel.Length())
		}
		if dn, ok := sel.Attr("data-notthott"); !ok || dn != "item:"+id {
			t.Errorf("member link /items/%s data-notthott = %q (ok=%v), want %q", id, dn, ok, "item:"+id)
		}
	}

	// Empty dir resets the hermetic default: every IconID > 0 renders an <img>
	// exactly as before (no sidecar check on CI runners without icons).
	SetIconDir("")
	resDefault := newDetailReq(t, "/item-sets/201", q)
	if resDefault.Code != http.StatusOK {
		t.Fatalf("default detail status = %d, want 200", resDefault.Code)
	}
	bodyDefault := resDefault.Body.String()
	if got := strings.Count(bodyDefault, "member-item-icon rounded"); got != 2 {
		t.Errorf("hermetic default member icon imgs = %d, want 2", got)
	}
	if strings.Contains(bodyDefault, "member-item-icon shrink-0\"") {
		t.Errorf("hermetic default render must not emit slot spans")
	}
	if !strings.Contains(bodyDefault, fmt.Sprintf(`/icons/%d.png`, missingID)) {
		t.Errorf("hermetic default render missing /icons/%d.png <img>", missingID)
	}
}
