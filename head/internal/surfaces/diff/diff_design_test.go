package diff

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func renderDiffPageForTest(t *testing.T, vm DiffViewModel) string {
	t.Helper()
	if vm.Meta.Title == "" {
		vm.Meta = render.PageMeta{Title: "Diff", Build: "1.60.1.71542"}
	}
	var buf bytes.Buffer
	if err := DiffPage(vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render DiffPage: %v", err)
	}
	return buf.String()
}

func designTestVM() DiffViewModel {
	return DiffViewModel{
		Meta:        render.PageMeta{Title: "Diff", Build: "1.60.1.71542"},
		Cross:       true,
		Live:        oracle2.DiffSide{Product: "wowf", Version: "1.60.1.71542", DbcacheStatus: "applied"},
		Era:         oracle2.DiffSide{Product: "wow_classic_era", Version: "1.15.9.71313", DbcacheStatus: "missing"},
		LiveV:       "1.60.1.71542",
		EraV:        "1.15.9.71313",
		Summary:     []oracle2.DiffKindCount{{Kind: "item", OnlyLive: 2, OnlyEra: 1, Changed: 1, Unchanged: 0, Total: 4}},
		SummaryLine: "1 kinds: 2 new in Forever · 1 only in Era · 1 changed · 0 unchanged · 4 total.",
		PinLine:     "Live 1.60.1.71542 (wowf, hotfixes applied) vs Classic Era 1.15.9.71313 (wow_classic_era, build-only)",
		KindOptions: []KindOption{
			{Value: "", Label: "All five kinds (sectioned)"},
			{Value: "item", Label: "Items", Selected: true},
			{Value: "spell", Label: "Spells"},
			{Value: "quest", Label: "Quests"},
			{Value: "npc", Label: "NPCs"},
			{Value: "object", Label: "Objects"},
		},
		VerdictOptions: []VerdictOption{
			{Value: "all", Label: "All verdicts", Selected: true},
			{Value: "only_live", Label: "New in Forever"},
			{Value: "only_era", Label: "Only in Era"},
			{Value: "changed", Label: "Changed"},
			{Value: "unchanged", Label: "Unchanged"},
		},
		Census:        oracle2.DiffCensus{},
		CensusSummary: "test census",
		SkippedNames:  "BroadcastText",
	}
}

func TestDiffDesignRowCellsWithAndWithoutNames(t *testing.T) {
	// Linked rows with a resolved name render "[Name] #id"; linked rows without
	// a name keep the plain numeric anchor fallback; unlinked rows stay plain
	// numeric text with zero anchors and never render a name.
	vm := designTestVM()
	vm.Kind = "item"
	vm.KindView = true
	vm.Total = 4
	vm.RecordStart = 1
	vm.RecordEnd = 4
	vm.Records = []oracle2.DiffEntityRow{
		{Kind: "item", EntityID: "18", Verdict: "changed", ChangedFields: []string{"name"}},
		{Kind: "item", EntityID: "30", Verdict: "only_live", ChangedFields: []string{"name"}},
		{Kind: "item", EntityID: "40", Verdict: "only_era", ChangedFields: []string{"name"}},
		{Kind: "item", EntityID: "25", Verdict: "unchanged"},
	}
	vm.UnlinkedRowKeys = map[string]bool{diffRowKey("item", "40"): true}
	vm.RowNames = map[string]string{
		diffRowKey("item", "18"): "Example Sword",
		diffRowKey("item", "40"): "Must Not Render",
	}
	body := renderDiffPageForTest(t, vm)
	doc := semtest.ParseHTML(t, body)

	rows := diffRecordRows(doc)
	if rows.Length() != 4 {
		t.Fatalf("record rows = %d, want 4", rows.Length())
	}

	// Row 0: linked + named.
	r0 := rows.Eq(0).Find("td").Eq(0)
	if got := r0.Find("a").Length(); got != 1 {
		t.Fatalf("named linked row anchors = %d, want 1", got)
	}
	if got := strings.TrimSpace(r0.Find("a").First().Text()); got != "[Example Sword]" {
		t.Errorf("named link text = %q, want [Example Sword]", got)
	}
	if href, _ := r0.Find("a").First().Attr("href"); href != "/items/18" {
		t.Errorf("named link href = %q, want /items/18", href)
	}
	if mute := r0.Find("span.diff-id-mute"); mute.Length() != 1 || strings.TrimSpace(mute.Text()) != "#18" {
		t.Errorf("named row mute id span = %q, want #18", mute.Text())
	}
	if !strings.Contains(r0.Text(), "#18") {
		t.Errorf("named cell text %q missing #18", r0.Text())
	}

	// Row 1: linked, no name -> plain numeric anchor fallback (unchanged from live).
	r1 := rows.Eq(1).Find("td").Eq(0)
	if got := r1.Find("a").Length(); got != 1 {
		t.Fatalf("fallback linked row anchors = %d, want 1", got)
	}
	if got := strings.TrimSpace(r1.Find("a").First().Text()); got != "30" {
		t.Errorf("fallback link text = %q, want 30", got)
	}
	if r1.Find("span.diff-id-mute").Length() != 0 {
		t.Errorf("fallback linked row must not render a mute id span")
	}

	// Row 2: unlinked -> exact numeric text, zero anchors even if a name map hit exists.
	r2 := rows.Eq(2).Find("td").Eq(0)
	if got := r2.Find("a").Length(); got != 0 {
		t.Errorf("unlinked row anchors = %d, want 0", got)
	}
	if got := strings.TrimSpace(r2.Text()); got != "40" {
		t.Errorf("unlinked cell text = %q, want 40", got)
	}
	if strings.Contains(body, "Must Not Render") {
		t.Errorf("unlinked row leaked a display name")
	}

	// Row 3: unchanged linked row without a name stays a plain anchor.
	r3 := rows.Eq(3).Find("td").Eq(0)
	if got := strings.TrimSpace(r3.Find("a").First().Text()); got != "25" {
		t.Errorf("unchanged link text = %q, want 25", got)
	}
}

func TestDiffDesignUnlinkedSpellRowsRenderNoRecordLinks(t *testing.T) {
	vm := designTestVM()
	vm.Kind = "spell"
	vm.KindView = true
	vm.Total = 1
	vm.RecordStart = 1
	vm.RecordEnd = 1
	vm.Records = []oracle2.DiffEntityRow{
		{Kind: "spell", EntityID: "3", Verdict: "only_era", ChangedFields: []string{"name"}},
	}
	vm.UnlinkedRowKeys = map[string]bool{diffRowKey("spell", "3"): true}
	body := renderDiffPageForTest(t, vm)
	doc := semtest.ParseHTML(t, body)
	if n := doc.Find(`a[href^="/spells/"]`).Length(); n != 0 {
		t.Errorf("/spells/ links on unlinked spell view = %d, want 0", n)
	}
	rows := diffRecordRows(doc)
	if rows.Length() != 1 {
		t.Fatalf("spell rows = %d, want 1", rows.Length())
	}
	cell := rows.First().Find("td").Eq(0)
	if cell.Find("a").Length() != 0 {
		t.Errorf("unlinked spell ID cell renders an anchor")
	}
	if got := strings.TrimSpace(cell.Text()); got != "3" {
		t.Errorf("unlinked spell ID cell text = %q, want 3", got)
	}
}

func TestDiffDesignLayoutStructureAndDrawers(t *testing.T) {
	vm := designTestVM()
	vm.Kind = "item"
	vm.KindView = true
	vm.Records = []oracle2.DiffEntityRow{{Kind: "item", EntityID: "18", Verdict: "changed", ChangedFields: []string{"name"}}}
	vm.Total = 1
	vm.RecordStart = 1
	vm.RecordEnd = 1
	vm.Stale = true
	vm.ServedBuild = "1.60.1.71400"
	body := renderDiffPageForTest(t, vm)
	doc := semtest.ParseHTML(t, body)

	if got := strings.TrimSpace(doc.Find("h1").First().Text()); got != "Diff" {
		t.Errorf("h1 = %q, want Diff", got)
	}
	// Kind summary is the first table in <main>, with the 6 contract headers.
	first := doc.Find("main table").First()
	head := first.Find("thead").Text()
	for _, want := range []string{"Kind", "New in Forever", "Only in Era", "Changed", "Unchanged", "Total"} {
		if !strings.Contains(head, want) {
			t.Errorf("first table thead missing %q: %q", want, head)
		}
	}
	if got := first.Find("tbody tr").First().Find("td.num").Length(); got != 5 {
		t.Errorf("first summary row td.num count = %d, want 5", got)
	}
	// Filter form contract.
	form := doc.Find(`form.bfilters[method="get"][action="/diff"]`)
	if form.Length() != 1 {
		t.Fatalf("form.bfilters count = %d, want 1", form.Length())
	}
	if form.Find(`select[name="kind"] option`).Length() != 6 {
		t.Errorf("kind options = %d, want 6", form.Find(`select[name="kind"] option`).Length())
	}
	if form.Find(`select[name="verdict"] option`).Length() != 5 {
		t.Errorf("verdict options = %d, want 5", form.Find(`select[name="verdict"] option`).Length())
	}
	if form.Find(`input[name="id"]`).Length() != 1 {
		t.Errorf("missing Entity ID input name=id")
	}
	if !strings.Contains(form.Text(), "Apply") || !strings.Contains(form.Text(), "Clear") {
		t.Errorf("form missing Apply/Clear labels")
	}
	if form.Find(`a.bf-clear[href="/diff"]`).Length() != 1 {
		t.Errorf("Clear link missing or wrong href")
	}
	// Filter panel + summary panel both exist; form is inside the filter panel.
	if doc.Find("form.bfilters").Closest("section.d-panel").Length() != 1 {
		t.Errorf("form.bfilters must live inside a .d-panel section")
	}
	// Drawer stack sits after the records panel; all four drawers closed.
	recIdx := strings.Index(body, "d-rec-panel")
	drawerIdx := strings.Index(body, `class="drawers-all"`)
	if recIdx < 0 || drawerIdx < 0 || recIdx > drawerIdx {
		t.Errorf("drawers-all (%d) must follow records panel (%d)", drawerIdx, recIdx)
	}
	drawers := doc.Find(".drawers-all > details")
	if drawers.Length() != 3 {
		t.Fatalf("drawers-all details = %d, want 3", drawers.Length())
	}
	drawers.Each(func(i int, d *goquery.Selection) {
		if _, open := d.Attr("open"); open {
			t.Errorf("drawer %d must be closed by default", i)
		}
	})
	for _, want := range []string{"Builds & branch caveats", "Field-change breakdown", "Table census"} {
		if !strings.Contains(doc.Find(".drawers-all > details > summary").Text(), want) {
			t.Errorf("drawers-all missing summary %q", want)
		}
	}
	if doc.Find(".diff-prov").Length() != 0 || strings.Contains(doc.Find(".drawers-all").Text(), "Where this came from") {
		t.Errorf("provenance drawer or summary still rendered in drawers-all")
	}
	// Stale banner stays visible outside details.
	if doc.Find("p.d-stale").Length() != 1 {
		t.Errorf("stale banner count = %d, want 1", doc.Find("p.d-stale").Length())
	}
	if !strings.Contains(body, "does not describe the served build") {
		t.Errorf("stale banner lost its exact sentence")
	}
	// JS-off: no script inside main, and no in-main onclick handlers needed.
	if n := doc.Find("main script").Length(); n != 0 {
		t.Errorf("main script count = %d, want 0", n)
	}
}

func TestDiffDesignDefaultSectionsStayClosedAndUnlinkedRuleHolds(t *testing.T) {
	path := writeDiffArtifact(t, "1.60.1.71542")
	setDiffEnv(t, path, "live_vs_era")
	h := newDiffRouter(t, "1.60.1.71542")
	rec := do(t, h, http.MethodGet, "/diff")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /diff status = %d", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())

	// Default section page keeps each kind table inside a closed <details>
	// (density budget contract) while the four shared drawers sit below them.
	kindDetails := doc.Find("details.d-kind-details")
	if kindDetails.Length() != 5 {
		t.Fatalf("default kind details = %d, want 5", kindDetails.Length())
	}
	kindDetails.Each(func(i int, d *goquery.Selection) {
		if _, open := d.Attr("open"); open {
			t.Errorf("default kind details %d must stay closed", i)
		}
	})
	if got := doc.Find(".drawers-all > details").Length(); got != 4 {
		t.Errorf("drawers-all details = %d, want 4", got)
	}
	if got := doc.Find("main table").First().Find("thead").Text(); !strings.Contains(got, "Kind") {
		t.Errorf("first main table is not Kind summary: %q", got)
	}
	// Unlinked spell era-only row 3 stays plain; linked spell rows 1 and 2 keep
	// exactly their two record anchors on the default page.
	if n := doc.Find(`a[href="/spells/3"]`).Length(); n != 0 {
		t.Errorf("default page linked unlinked spell 3 (%d anchors), want 0", n)
	}
	for _, href := range []string{"/spells/1", "/spells/2"} {
		if n := doc.Find(`a[href="` + href + `"]`).Length(); n != 1 {
			t.Errorf("default page linked %s count = %d, want 1", href, n)
		}
	}
	// Linked era-only item 40 keeps exactly one anchor and one mute-free cell.
	if n := doc.Find(`a[href="/items/40"]`).Length(); n != 1 {
		t.Errorf("item 40 link count = %d, want 1", n)
	}
	rows := diffRecordRows(doc)
	var item40 *goquery.Selection
	rows.EachWithBreak(func(_ int, tr *goquery.Selection) bool {
		a := tr.Find("td").First().Find("a")
		if a.Length() == 1 {
			if href, _ := a.Attr("href"); href == "/items/40" {
				item40 = tr
				return false
			}
		}
		return true
	})
	if item40 == nil {
		t.Fatalf("item 40 row not found among record rows")
	}
	if got := strings.TrimSpace(item40.Find("td").First().Text()); got != "40" {
		t.Errorf("pool-nil linked item 40 cell text = %q, want 40 fallback", got)
	}
	if item40.Find("td").First().Find("span.diff-id-mute").Length() != 0 {
		t.Errorf("pool-nil linked row rendered a mute id span without a name")
	}
}

func TestDiffDesignCollectNameIDsLinkedDedupCap(t *testing.T) {
	vm := DiffViewModel{
		UnlinkedRowKeys: map[string]bool{diffRowKey("spell", "3"): true, diffRowKey("object", "557"): true},
	}
	vm.Records = []oracle2.DiffEntityRow{
		{Kind: "item", EntityID: "40", Verdict: "only_era"}, // linked (not in unlinked map)
		{Kind: "spell", EntityID: "3", Verdict: "only_era"}, // unlinked
	}
	vm.RecordSections = []RecordSection{{
		Kind: "item",
		Rows: []oracle2.DiffEntityRow{
			{Kind: "item", EntityID: "40", Verdict: "only_era"}, // dup of vm.Records entry
			{Kind: "item", EntityID: "41", Verdict: "only_live"},
		},
	}}
	got := vm.diffNameIDs()
	if len(got["item"]) != 2 || got["item"][0] != "40" || got["item"][1] != "41" {
		t.Errorf("item ids = %v, want [40 41] deduped", got["item"])
	}
	if len(got["spell"]) != 0 {
		t.Errorf("unlinked spell id must be excluded, got %v", got["spell"])
	}

	// Cap per kind.
	big := DiffViewModel{}
	for i := 0; i < diffNameMaxIDsPerKind+25; i++ {
		big.Records = append(big.Records, oracle2.DiffEntityRow{Kind: "npc", EntityID: strconvItoa(i), Verdict: "only_live"})
	}
	if ids := big.diffNameIDs()["npc"]; len(ids) != diffNameMaxIDsPerKind {
		t.Errorf("capped ids = %d, want %d", len(ids), diffNameMaxIDsPerKind)
	}

	// RowName only answers for entries present in the map.
	if vm.RowName(oracle2.DiffEntityRow{Kind: "item", EntityID: "40"}) != "" {
		t.Errorf("RowName with nil map must be empty")
	}
	vm.RowNames = map[string]string{diffRowKey("item", "40"): "Recruit's Boots"}
	if got := vm.RowName(oracle2.DiffEntityRow{Kind: "item", EntityID: "40"}); got != "Recruit's Boots" {
		t.Errorf("RowName = %q, want Recruit's Boots", got)
	}
	if got := vm.RowName(oracle2.DiffEntityRow{Kind: "spell", EntityID: "40"}); got != "" {
		t.Errorf("RowName must be kind-scoped, got %q", got)
	}
	if got := recTableClass(true); strings.Contains(got, "d-rec-3col") {
		t.Errorf("4-col table must not carry the mobile 3-col hide class: %q", got)
	}
	if got := recTableClass(false); !strings.Contains(got, "d-rec-3col") || !strings.Contains(got, "d-rec-table") {
		t.Errorf("3-col table class = %q, want d-rec-table d-rec-3col", got)
	}
}

func strconvItoa(i int) string {
	// small local helper to keep imports minimal in this test file
	if i == 0 {
		return "0"
	}
	var buf [20]byte
	pos := len(buf)
	for i > 0 {
		pos--
		buf[pos] = byte('0' + i%10)
		i /= 10
	}
	return string(buf[pos:])
}
