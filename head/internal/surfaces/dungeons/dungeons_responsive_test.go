package dungeons

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/render"
)

// TestBrowseZoneColumnHiddenOnNarrowScreens guards the NA-4-fix1 responsive
// regression: at 390px the four-column dungeon table squeezed the Zone column
// and clipped zone names mid-word at the right edge. The Zone column must be
// present in the DOM for desktop/tests but hidden below 640px via CSS, and the
// remaining columns must fit without horizontal overflow.
func TestBrowseZoneColumnHiddenOnNarrowScreens(t *testing.T) {
	q := &stubQuerier{
		meta:  oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rows:  []oracle2.DungeonBrowseRow{{ID: "531", Name: "Ahn'Qiraj Temple", InstanceType: "raid", EncounterCount: int64Ptr(9), ZoneName: "Silithus"}},
		total: 1,
		types: []string{"raid"},
	}
	req := httptest.NewRequest(http.MethodGet, "/dungeons", nil)
	req = req.WithContext(WithQuerier(req.Context(), q))
	rec := httptest.NewRecorder()
	handleBrowse(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("browse status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`@media (max-width: 639px)`,
		`table.results .dungeons-zone-col { display: none; }`,
		`class="text-left dungeons-zone-col">Zone</th>`,
		`<td class="text-xs text-base-content/75 dungeons-zone-col">`,
		`Silithus`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("browse page missing %q", want)
		}
	}
	for _, bad := range []string{"break-all", "dungeons-zone-col { display: none; } table"} {
		if strings.Contains(body, bad) {
			t.Errorf("browse page must not contain %q", bad)
		}
	}
}

// TestDetailLootTableNarrowScreenClasses guards the companion 390px fix on
// /dungeons/{id}: the loot table wraps at word boundaries and hides the
// secondary Basis / layer column below 640px (counts stay in the drawer).
func TestDetailLootTableNarrowScreenClasses(t *testing.T) {
	vm := DetailViewModel{
		ID:          "531",
		Name:        "Ahn'Qiraj Temple",
		TargetBuild: "1.60.1.71619",
		JSONHref:    "/api/v1/dungeons/531",
		LootRows: []LootRowVM{
			{ItemID: "1", ItemName: "Uldaman Test Item", BossNPCID: 2, BossName: "Shadow Guardian", ChanceText: "100%", Basis: "designed"},
		},
		LootShown: 1,
		LootTotal: 1,
	}
	var buf bytes.Buffer
	if err := DetailPage(render.PageMeta{Title: "Ahn'Qiraj Temple", Build: "1.60.1.71619"}, vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render DetailPage: %v", err)
	}
	body := buf.String()
	for _, want := range []string{
		`class="table table-zebra w-full text-sm dungeons-loot-table"`,
		`<th class="dungeons-loot-basis-col">Basis / layer</th>`,
		`class="text-xs text-base-content/80 dungeons-loot-basis-col"`,
		`table.dungeons-loot-table .dungeons-loot-basis-col { display: none; }`,
		`table.dungeons-loot-table th, table.dungeons-loot-table td { white-space: normal; overflow-wrap: break-word;`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("detail page missing %q", want)
		}
	}
	if strings.Contains(body, "break-all") {
		t.Error("detail page must not use break-all on loot cells")
	}
}
