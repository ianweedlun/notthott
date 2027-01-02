package records

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
)

// taughtSpellsBareQuerier satisfies Querier + StatementQuerier but deliberately
// lacks TaughtSpellsForNPC (exercises the optional-interface type assertion).
type taughtSpellsBareQuerier struct {
	Querier
	fieldRows []oracle2.FieldRow
}

func (q *taughtSpellsBareQuerier) QueryBuildMeta(context.Context) (oracle2.BuildMeta, error) {
	return oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 10}, nil
}
func (q *taughtSpellsBareQuerier) QueryEntityExists(_ context.Context, kind, id string) (bool, error) {
	return kind == "npc" && id != "", nil
}
func (q *taughtSpellsBareQuerier) QueryFieldProvenance(context.Context, string, string) ([]oracle2.FieldRow, error) {
	return q.fieldRows, nil
}
func (q *taughtSpellsBareQuerier) QueryEntityStatements(context.Context, string, string) ([]oracle2.StatementRow, error) {
	return nil, nil
}
func (q *taughtSpellsBareQuerier) ResolveEntityNames(context.Context, []oracle2.EntityRef) (map[oracle2.EntityRef]string, error) {
	return map[oracle2.EntityRef]string{}, nil
}
func (q *taughtSpellsBareQuerier) QueryStatementsByKinds(context.Context, []string, []string) ([]oracle2.StatementRow, error) {
	return nil, nil
}

// taughtSpellsCapableQuerier adds the optional taughtSpellsQuerier method.
type taughtSpellsCapableQuerier struct {
	*taughtSpellsBareQuerier
	resByNPC   map[int64]*oracle2.TaughtSpellsForNPC
	errByNPC   map[int64]error
	blockByNPC map[int64]bool
}

func (q *taughtSpellsCapableQuerier) TaughtSpellsForNPC(ctx context.Context, npcID int64) (*oracle2.TaughtSpellsForNPC, error) {
	if q.blockByNPC[npcID] {
		// Simulate a slow inner PG query hitting the bounded query timeout:
		// ctx passed here must carry a deadline (<= 3s), and returning
		// context.DeadlineExceeded must fail open while r.Context() stays live.
		if dl, ok := ctx.Deadline(); !ok || time.Until(dl) > 3*time.Second {
			return nil, errors.New("taughtSpellsQuerier ctx missing bounded 3s deadline")
		}
		select {
		case <-time.After(20 * time.Millisecond):
			return nil, context.DeadlineExceeded
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if err := q.errByNPC[npcID]; err != nil {
		return nil, err
	}
	if res, ok := q.resByNPC[npcID]; ok {
		return res, nil
	}
	return &oracle2.TaughtSpellsForNPC{Rows: []oracle2.TaughtSpellEntry{}}, nil
}

func syntheticTaughtSpellsResult(n int) *oracle2.TaughtSpellsForNPC {
	rows := make([]oracle2.TaughtSpellEntry, 0, n)
	for i := 0; i < n; i++ {
		sid := int64(91001 + i)
		lv := (i % 20) + 1
		cost := int64(100 + i*50)
		var iconID int64
		if i%2 == 0 {
			iconID = 135846
		}
		rows = append(rows, oracle2.TaughtSpellEntry{
			SpellID:     sid,
			Name:        fmt.Sprintf("Synthetic Spell %d", sid),
			Level:       lv,
			CostCopper:  cost,
			IconID:      iconID,
			Layer:       "test:layer",
			Source:      "test:source",
			TargetBuild: "1.60.1.test",
			SourceLayer: "test:source-layer",
			Attribution: "Test Source Attribution (GPL-3.0)",
		})
	}
	return &oracle2.TaughtSpellsForNPC{Rows: rows}
}

func renderNPCWithQuerier(t *testing.T, q Querier, npcID string, parentCtx context.Context) (int, string) {
	t.Helper()
	router := platform.NewRouter(nil, Routes())
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		router.ServeHTTP(w, r.WithContext(WithQuerier(r.Context(), q)))
	})
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	req := httptest.NewRequest(http.MethodGet, "/npcs/"+npcID, nil).WithContext(parentCtx)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func parseHTMLDoc(t *testing.T, html string) *goquery.Document {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func outerHTMLs(s *goquery.Selection) []string {
	out := make([]string, 0, s.Length())
	s.Each(func(_ int, sel *goquery.Selection) {
		h, err := goquery.OuterHtml(sel)
		if err == nil {
			out = append(out, h)
		}
	})
	return out
}

func TestNPCTaughtSpellsSectionRenderAndMeta(t *testing.T) {
	oldDir := browseIconsDir
	t.Cleanup(func() { browseIconsDir = oldDir })
	browseIconsDir = "" // hermetic default: treat positive icon IDs as present

	res := syntheticTaughtSpellsResult(35)
	res.Rows[0].CostCopper = 2000 // -> 20s via render.FormatMoney
	res.Rows[1].CostCopper = 0    // unknown -> omit cost text (never 0c)
	res.Rows[2].CostCopper = -50  // negative -> omit cost text
	res.Rows[3].Level = 0         // unrecorded level -> omit level text
	res.Rows[4].RankText = "Rank 7"

	vm := NPCTaughtSpellsForResult(res, 328)
	if vm == nil || vm.Total != 35 || len(vm.Entries) != 35 {
		t.Fatalf("VM = %+v, want 35 entries/total 35", vm)
	}
	if vm.Entries[0].CostText != "20s" {
		t.Errorf("2000 copper CostText = %q, want 20s", vm.Entries[0].CostText)
	}
	for _, idx := range []int{1, 2} {
		if vm.Entries[idx].CostText != "" || strings.Contains(taughtSpellMetaText(vm.Entries[idx]), "c") {
			t.Errorf("row %d non-positive cost leaked into meta: %q", idx, taughtSpellMetaText(vm.Entries[idx]))
		}
	}
	if vm.Entries[3].LevelText != "" || strings.Contains(taughtSpellMetaText(vm.Entries[3]), "level") {
		t.Errorf("level 0 leaked level label: %q", taughtSpellMetaText(vm.Entries[3]))
	}
	if !strings.Contains(taughtSpellMetaText(vm.Entries[4]), "Rank 7") {
		t.Errorf("non-empty rank_text not rendered: %q", taughtSpellMetaText(vm.Entries[4]))
	}
	if strings.Contains(taughtSpellMetaText(vm.Entries[0]), "Rank") {
		t.Errorf("blank rank_text rendered on row 0: %q", taughtSpellMetaText(vm.Entries[0]))
	}

	var buf strings.Builder
	if err := NPCTaughtSpellsSection(*vm).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	if strings.Contains(strings.ToLower(html), "wowhead") {
		t.Error("section HTML contains wowhead")
	}
	doc := parseHTMLDoc(t, html)
	sec := doc.Find("section#taught-spells")
	if sec.Length() != 1 {
		t.Fatalf("section#taught-spells count = %d, want 1", sec.Length())
	}
	if h := strings.TrimSpace(sec.Find("h2").Text()); h != "Spells taught" {
		t.Errorf("heading = %q, want Spells taught", h)
	}
	if !strings.Contains(sec.Find("h2").Parent().Text(), "35") {
		t.Errorf("heading header missing count 35: %q", sec.Find("h2").Parent().Text())
	}
	links := sec.Find(`a[href^="/spells/"]`)
	if links.Length() != 35 || vm.Total != links.Length() {
		t.Errorf("DOM spell link count = %d, want Total = 35", links.Length())
	}
	links.Each(func(_ int, s *goquery.Selection) {
		txt := strings.TrimSpace(s.Text())
		if !strings.HasPrefix(txt, "[") || !strings.HasSuffix(txt, "]") {
			t.Errorf("link text %q not in [Name] bracket convention", txt)
		}
	})

	// Unique spell_ids and drawer split: 30 preview outside details, 5 inside.
	seenID := map[string]bool{}
	sec.Find("li[data-taught-spell-row='1']").Each(func(_ int, li *goquery.Selection) {
		id := li.AttrOr("data-spell-id", "")
		if seenID[id] {
			t.Errorf("duplicate spell_id in DOM: %s", id)
		}
		seenID[id] = true
	})
	if len(seenID) != 35 {
		t.Errorf("unique data-spell-id count = %d, want 35", len(seenID))
	}
	det := sec.Find("details.record-more-rows")
	if det.Length() != 1 {
		t.Fatalf("expected 1 record-more-rows drawer, got %d", det.Length())
	}
	if s := strings.TrimSpace(det.Find("summary").Text()); s != "All 35 spells taught" {
		t.Errorf("drawer summary = %q, want All 35 spells taught", s)
	}
	if n := det.Find(`a[href^="/spells/"]`).Length(); n != 5 {
		t.Errorf("drawer spell links = %d, want 5 remaining", n)
	}
	if n := sec.Find("div.rec-tbl-wrap > ul.taught-spells-list > li").Length(); n != 30 {
		t.Errorf("preview rows outside drawer = %d, want 30", n)
	}

	// Icons beside [Spell] links only when sidecar icon is available.
	if n := sec.Find("img.rec-row-ic").Length(); n != 18 { // indices 0,2,...,34 -> 18 even rows
		t.Errorf("rendered icon count (sidecar permissive) = %d, want 18", n)
	}

	// No redundant /trainers/<id> self-link + quiet attribution inside <details> provenance drawer.
	if tr := sec.Find(`a[href="/trainers/328"]`); tr.Length() != 0 {
		t.Errorf("taught-spells section /trainers/328 links = %d, want 0", tr.Length())
	}
	fullPageAnchors := sec.Find("a").FilterFunction(func(_ int, s *goquery.Selection) bool {
		return strings.Contains(s.Text(), "Full trainer page")
	})
	if fullPageAnchors.Length() != 0 {
		t.Errorf(`taught-spells section "Full trainer page" anchors = %d, want 0`, fullPageAnchors.Length())
	}
	if !strings.Contains(sec.Find("details.record-section-prov").Text(), "Test Source Attribution (GPL-3.0)") {
		t.Errorf("attribution missing from provenance <details>: %s", sec.Find("details.record-section-prov").Text())
	}

	// House presentation polish: attribution never visible outside <details>.
	outsideDoc := parseHTMLDoc(t, html)
	outsideDoc.Find("details").Remove()
	if strings.Contains(outsideDoc.Text(), "Test Source Attribution") || strings.Contains(outsideDoc.Text(), "Data from") {
		t.Errorf("attribution leaked outside <details>")
	}

	// Missing sidecar PNG -> never emit <img> tags that would 404.
	browseIconsDir = t.TempDir()
	var bufNoIcon strings.Builder
	if err := NPCTaughtSpellsSection(*vm).Render(context.Background(), &bufNoIcon); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(bufNoIcon.String(), "<img") {
		t.Error("emitted <img> icons for PNGs missing from sidecar directory")
	}
}

func TestNPCTaughtSpellsPreviewBoundariesAndNil(t *testing.T) {
	oldDir := browseIconsDir
	browseIconsDir = ""
	t.Cleanup(func() { browseIconsDir = oldDir })
	for _, tc := range []struct {
		n       int
		wantDet int
	}{
		{1, 0},
		{30, 0},
		{31, 1},
	} {
		res := syntheticTaughtSpellsResult(tc.n)
		vm := NPCTaughtSpellsForResult(res, 375)
		var buf strings.Builder
		if err := NPCTaughtSpellsSection(*vm).Render(context.Background(), &buf); err != nil {
			t.Fatal(err)
		}
		doc := parseHTMLDoc(t, buf.String())
		sec := doc.Find("section#taught-spells")
		if got := sec.Find("details.record-more-rows").Length(); got != tc.wantDet {
			t.Errorf("n=%d drawer count = %d, want %d", tc.n, got, tc.wantDet)
		}
		if got := sec.Find(`a[href^="/spells/"]`).Length(); got != tc.n {
			t.Errorf("n=%d DOM spell links = %d, want %d", tc.n, got, tc.n)
		}
		if sec.Find("img").Length() == 0 {
			// Icon presence on at least the first even-indexed row.
			t.Errorf("n=%d expected icon <img> on even rows", tc.n)
		}
	}
	if NPCTaughtSpellsForResult(nil, 328) != nil ||
		NPCTaughtSpellsForResult(&oracle2.TaughtSpellsForNPC{}, 328) != nil ||
		NPCTaughtSpellsForResult(syntheticTaughtSpellsResult(1), 0) != nil {
		t.Error("empty or invalid result must yield nil VM (no empty section)")
	}
}

func TestNPCTaughtSpellsHTTPPageOptionalInterfaceAndParity(t *testing.T) {
	fieldRows := []oracle2.FieldRow{
		{Kind: "npc", EntityID: "328", Property: "name", ValueJSON: `"Synthetic Trainer"`, Layer: "client", Source: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "npc", EntityID: "328", Property: "subname", ValueJSON: `"Mage Trainer"`, Layer: "client", Source: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
	}
	bare := &taughtSpellsBareQuerier{fieldRows: fieldRows}
	if _, ok := interface{}(bare).(taughtSpellsQuerier); ok {
		t.Fatal("bare test stub unexpectedly implements taughtSpellsQuerier")
	}

	res35 := syntheticTaughtSpellsResult(35)
	// Sort res35 deterministically the same way oracle2 does via Dedupe path is
	// already sorted for this synthetic fixture; verify order contract on VM.
	capable := &taughtSpellsCapableQuerier{
		taughtSpellsBareQuerier: bare,
		resByNPC: map[int64]*oracle2.TaughtSpellsForNPC{
			328: res35,
			375: syntheticTaughtSpellsResult(5),
		},
	}

	codeBare, bodyBare := renderNPCWithQuerier(t, bare, "328", nil)
	if codeBare != http.StatusOK {
		t.Fatalf("bare /npcs/328 status = %d", codeBare)
	}
	if strings.Contains(bodyBare, `id="taught-spells"`) {
		t.Fatal("bare stub (no optional interface) rendered taught-spells section")
	}

	codeCap, bodyCap := renderNPCWithQuerier(t, capable, "328", nil)
	if codeCap != http.StatusOK {
		t.Fatalf("capable /npcs/328 status = %d: %s", codeCap, bodyCap)
	}
	if strings.Contains(strings.ToLower(bodyCap), "wowhead") {
		t.Error("NPC HTML mentions wowhead")
	}
	docBare := parseHTMLDoc(t, bodyBare)
	docCap := parseHTMLDoc(t, bodyCap)
	sec := docCap.Find("section#taught-spells")
	if sec.Length() != 1 {
		t.Fatalf("capable NPC page missing section#taught-spells: sections=%v", docCap.Find("section").Map(func(_ int, s *goquery.Selection) string { return s.AttrOr("id", "") }))
	}
	links := sec.Find(`a[href^="/spells/"]`)
	if links.Length() != 35 {
		t.Errorf("HTML section spell link count = %d, want 35 (matches API total convention)", links.Length())
	}
	// Check exact set of linked spell IDs equals fixture IDs, no duplicates.
	gotIDs := map[string]int{}
	links.Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		gotIDs[strings.TrimPrefix(href, "/spells/")]++
	})
	for _, e := range res35.Rows {
		key := strconv.FormatInt(e.SpellID, 10)
		if gotIDs[key] != 1 {
			t.Errorf("spell link %s count = %d, want exactly 1", key, gotIDs[key])
		}
	}

	// Hero and fieldRows untouched vs stub lacking the optional interface.
	if !reflect.DeepEqual(outerHTMLs(docBare.Find(".rec-hero")), outerHTMLs(docCap.Find(".rec-hero"))) {
		t.Errorf("NPC hero changed when taught-spells attached")
	}
	if !reflect.DeepEqual(outerHTMLs(docBare.Find("tr[data-field]")), outerHTMLs(docCap.Find("tr[data-field]"))) {
		t.Errorf("fieldRows rows changed when taught-spells attached")
	}

	// Non-trainer NPC HTML (and NPC with empty result) byte-identical to bare stub.
	codeBareNT, bodyBareNT := renderNPCWithQuerier(t, bare, "999", nil)
	codeCapNT, bodyCapNT := renderNPCWithQuerier(t, capable, "999", nil)
	if codeBareNT != http.StatusOK || codeCapNT != http.StatusOK {
		t.Fatalf("non-trainer status codes %d / %d", codeBareNT, codeCapNT)
	}
	if bodyBareNT != bodyCapNT {
		t.Error("non-trainer NPC page body is not byte-identical between stubs with/without optional interface")
	}
	if strings.Contains(bodyCapNT, `id="taught-spells"`) || strings.Contains(bodyCapNT, "Spells taught") {
		t.Error("non-trainer NPC page rendered taught-spells section/heading")
	}

	// Empty result on capable stub for /npcs/328 also byte-identical to bare.
	capEmpty := &taughtSpellsCapableQuerier{
		taughtSpellsBareQuerier: bare,
		resByNPC:                map[int64]*oracle2.TaughtSpellsForNPC{328: {Rows: []oracle2.TaughtSpellEntry{}}},
	}
	_, bodyCapEmpty := renderNPCWithQuerier(t, capEmpty, "328", nil)
	if bodyCapEmpty != bodyBare {
		t.Error("trainer-capable stub with 0 entries did not render byte-identical NPC page")
	}
}

func TestNPCTaughtSpellsHTTPFaultAndTimeoutFailOpen(t *testing.T) {
	fieldRows := []oracle2.FieldRow{
		{Kind: "npc", EntityID: "328", Property: "name", ValueJSON: `"Synthetic Trainer"`, Layer: "client", Source: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
	}
	bare := &taughtSpellsBareQuerier{fieldRows: fieldRows}
	_, bodyBare := renderNPCWithQuerier(t, bare, "328", nil)

	// DB error -> page 200, section omitted, zero error leak, byte-identical page.
	errCap := &taughtSpellsCapableQuerier{
		taughtSpellsBareQuerier: bare,
		errByNPC:                map[int64]error{328: errors.New("simulated pg connection failure password=secret")},
	}
	codeErr, bodyErr := renderNPCWithQuerier(t, errCap, "328", nil)
	if codeErr != http.StatusOK {
		t.Fatalf("DB error page status = %d, want 200", codeErr)
	}
	if strings.Contains(bodyErr, "simulated pg") || strings.Contains(bodyErr, "password=") {
		t.Error("DB error text leaked into HTML")
	}
	if bodyErr != bodyBare {
		t.Error("DB error page not byte-identical to page without section")
	}

	// Timeout/cancellation -> bounded and fail-open (200, no section, no error text).
	blkCap := &taughtSpellsCapableQuerier{
		taughtSpellsBareQuerier: bare,
		blockByNPC:              map[int64]bool{328: true},
	}
	start := time.Now()
	codeBlk, bodyBlk := renderNPCWithQuerier(t, blkCap, "328", nil)
	elapsed := time.Since(start)
	if codeBlk != http.StatusOK {
		t.Fatalf("timeout page status = %d, want 200", codeBlk)
	}
	if elapsed > time.Second {
		t.Errorf("timeout page took %v, want < 1s", elapsed)
	}
	if strings.Contains(bodyBlk, `id="taught-spells"`) || strings.Contains(bodyBlk, "context deadline") {
		t.Error("timeout page leaked section or timeout error")
	}
	if bodyBlk != bodyBare {
		t.Error("timeout page not byte-identical to page without section")
	}

	// attachNPCTaughtSpellsDisplay nil/bare guards.
	dvm := &DetailViewModel{ID: "328"}
	attachNPCTaughtSpellsDisplay(context.Background(), dvm, "328", nil)
	if dvm.NPCTaughtSpells != nil {
		t.Error("nil stmtSrc must not attach VM")
	}
	attachNPCTaughtSpellsDisplay(context.Background(), dvm, "328", bare)
	if dvm.NPCTaughtSpells != nil {
		t.Error("stmtSrc without optional method must not attach VM")
	}
	attachNPCTaughtSpellsDisplay(context.Background(), dvm, "not-a-number", &taughtSpellsCapableQuerier{taughtSpellsBareQuerier: bare})
	if dvm.NPCTaughtSpells != nil {
		t.Error("non-numeric NPC id must not attach VM")
	}
}

func TestNPCTaughtSpellsFullDetailPageProvenanceDrawer(t *testing.T) {
	fields := []oracle2.FieldRow{
		{Kind: "npc", EntityID: "328", Property: "name", ValueJSON: `"Synthetic Trainer"`, Layer: "client", Source: "client:NPCName", TargetBuild: "1.60.1.71619", StatementCount: 1},
	}
	vm := buildDetailViewModel("npc", "328", fields, nil, nil)
	vm.SiteBuild = "1.60.1.71619"
	vm.NPCTaughtSpells = NPCTaughtSpellsForResult(syntheticTaughtSpellsResult(35), 328)

	var buf strings.Builder
	if err := DetailPage(render.PageMeta{Title: "Synthetic Trainer", Build: "1.60.1.71619"}, vm).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	raw := buf.String()
	doc := parseHTMLDoc(t, raw)
	sec := doc.Find("section#taught-spells")
	if sec.Length() != 1 {
		t.Fatalf("full DetailPage missing section#taught-spells")
	}
	if got := sec.Find(`a[href^="/spells/"]`).Length(); got != vm.NPCTaughtSpells.Total {
		t.Errorf("full page DOM spell links = %d, want Total %d", got, vm.NPCTaughtSpells.Total)
	}
	// Clean single-winner UI: full DetailPage no longer renders provenance
	// drawer chrome or attribution text.
	if got := doc.Find("details.prov-drawer").Length(); got != 0 {
		t.Errorf("full page rendered %d provenance <details> drawers, want 0", got)
	}
	if got := sec.Find("details.record-section-prov").Length(); got != 0 {
		t.Errorf("taught-spells section rendered %d inline provenance drawers, want 0", got)
	}
	if strings.Contains(raw, "Test Source Attribution") || strings.Contains(raw, "Data from") {
		t.Error("attribution rendered on full DetailPage despite removed provenance chrome")
	}
	// Non-trainer DetailPage (NPCTaughtSpells nil) has no section or heading.
	vmPlain := buildDetailViewModel("npc", "999", fields, nil, nil)
	vmPlain.SiteBuild = "1.60.1.71619"
	var bufPlain strings.Builder
	if err := DetailPage(render.PageMeta{Title: "Synthetic NPC", Build: "1.60.1.71619"}, vmPlain).Render(context.Background(), &bufPlain); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(bufPlain.String(), `id="taught-spells"`) || strings.Contains(bufPlain.String(), "Spells taught") {
		t.Error("nil NPCTaughtSpells rendered taught-spells section/heading")
	}
}
