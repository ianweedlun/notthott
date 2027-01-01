package mounts

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/go-chi/chi/v5"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

type stubQuerier struct {
	meta      oracle2.BuildMeta
	mounts    []MountRecord
	icons     map[string]int64
	stmts     map[string][]oracle2.StatementRow
	metaErr   error
	mountsErr error
	mountErr  error
	iconsErr  error
	stmtsErr  error
}

func (s *stubQuerier) BuildMeta(context.Context) (oracle2.BuildMeta, error) {
	if s.metaErr != nil {
		return oracle2.BuildMeta{}, s.metaErr
	}
	return s.meta, nil
}

func (s *stubQuerier) Mounts(context.Context) ([]MountRecord, error) {
	if s.mountsErr != nil {
		return nil, s.mountsErr
	}
	return s.mounts, nil
}

func (s *stubQuerier) Mount(_ context.Context, id string) (*MountRecord, error) {
	if s.mountErr != nil {
		return nil, s.mountErr
	}
	for i := range s.mounts {
		if s.mounts[i].ID == id {
			rec := s.mounts[i]
			return &rec, nil
		}
	}
	return nil, nil
}

func (s *stubQuerier) SpellIcons(_ context.Context, _ []string) (map[string]int64, error) {
	if s.iconsErr != nil {
		return nil, s.iconsErr
	}
	return s.icons, nil
}

func (s *stubQuerier) Statements(_ context.Context, id string) ([]oracle2.StatementRow, error) {
	if s.stmtsErr != nil {
		return nil, s.stmtsErr
	}
	return s.stmts[id], nil
}

// MountSpeeds implements the optional mountSpeedQuerier extension for tests,
// returning the speeds for the MountTypeIDs used by the fixtures above
// (469 and 453 at 60%, 485 dual-speed at 100%/60%).
func (s stubQuerier) MountSpeeds(_ context.Context) (map[string]mountSpeed, error) {
	return map[string]mountSpeed{
		"453": {Primary: 60},
		"469": {Primary: 60},
		"485": {Primary: 100, Alt: 60},
	}, nil
}

func testMeta() oracle2.BuildMeta {
	return oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 868731}
}

func fieldRow(id, prop, valueJSON string) oracle2.FieldRow {
	return oracle2.FieldRow{
		Kind:           "mount",
		EntityID:       id,
		Property:       prop,
		ValueJSON:      valueJSON,
		Rank:           "normal",
		Layer:          "client",
		Source:         "client:Mount." + prop,
		TargetBuild:    "1.60.1.71619",
		StatementCount: 1,
	}
}

func sampleMount6() MountRecord {
	id := "6"
	return MountRecord{
		ID:            id,
		Name:          "Brown Horse",
		SourceSpellID: "458",
		MountTypeID:   "469",
		SourceText:    "",
		Fields: []oracle2.FieldRow{
			fieldRow(id, "description", `""`),
			fieldRow(id, "flags", `0`),
			fieldRow(id, "mount_type_id", `469`),
			fieldRow(id, "name", `"Brown Horse"`),
			fieldRow(id, "name_lang", `"Brown Horse"`),
			fieldRow(id, "source_spell_id", `458`),
			fieldRow(id, "source_text", `""`),
			fieldRow(id, "source_type_enum", `-1`),
			fieldRow(id, "ui_model_scene_id", `4`),
		},
	}
}

func sampleMountNoName() MountRecord {
	id := "3112"
	return MountRecord{
		ID:            id,
		Name:          "",
		SourceSpellID: "1292482",
		MountTypeID:   "453",
		SourceText:    "",
		Fields: []oracle2.FieldRow{
			fieldRow(id, "description", `""`),
			fieldRow(id, "flags", `64`),
			fieldRow(id, "mount_type_id", `453`),
			fieldRow(id, "name", `""`),
			fieldRow(id, "name_lang", `"[PH] Purple Prideclaw"`),
			fieldRow(id, "source_spell_id", `1292482`),
			fieldRow(id, "source_text", `""`),
			fieldRow(id, "source_type_enum", `-1`),
			fieldRow(id, "ui_model_scene_id", `4`),
		},
	}
}

func sampleMountDualSpeed() MountRecord {
	id := "3130"
	return MountRecord{
		ID:            id,
		Name:          "Veteran Adventurer's Loyal Companion",
		SourceSpellID: "1309405",
		MountTypeID:   "485",
		SourceText:    "",
		Fields: []oracle2.FieldRow{
			fieldRow(id, "description", `""`),
			fieldRow(id, "flags", `0`),
			fieldRow(id, "mount_type_id", `485`),
			fieldRow(id, "name", `"Veteran Adventurer's Loyal Companion"`),
			fieldRow(id, "name_lang", `"Veteran Adventurer's Loyal Companion"`),
			fieldRow(id, "source_spell_id", `1309405`),
			fieldRow(id, "source_text", `""`),
			fieldRow(id, "source_type_enum", `-1`),
			fieldRow(id, "ui_model_scene_id", `4`),
		},
	}
}

func setupIconDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "132261.png"), []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := iconDir
	iconDir = dir
	t.Cleanup(func() { iconDir = old })
	return dir
}

func newTestStub() *stubQuerier {
	recs := []MountRecord{sampleMount6()}
	// 52 generated 60% mounts so /mounts paginates 50/50/... (55 records total).
	for i := 0; i < 52; i++ {
		id := fmt.Sprintf("%d", 100+i)
		nm := fmt.Sprintf("Mount %d", i+1)
		recs = append(recs, MountRecord{
			ID:            id,
			Name:          nm,
			SourceSpellID: "999999",
			MountTypeID:   "469",
			Fields: []oracle2.FieldRow{
				fieldRow(id, "description", `""`),
				fieldRow(id, "flags", `0`),
				fieldRow(id, "mount_type_id", `469`),
				fieldRow(id, "name", `"`+nm+`"`),
				fieldRow(id, "name_lang", `"`+nm+`"`),
				fieldRow(id, "source_spell_id", `999999`),
				fieldRow(id, "source_text", `""`),
				fieldRow(id, "source_type_enum", `-1`),
				fieldRow(id, "ui_model_scene_id", `4`),
			},
		})
	}
	recs = append(recs, sampleMountNoName(), sampleMountDualSpeed())
	return &stubQuerier{
		meta:   testMeta(),
		mounts: recs,
		icons: map[string]int64{
			"458":     132261,
			"1309405": 7949870, // no sidecar file -> placeholder
			"1292482": 0,
		},
	}
}

func doBrowse(t *testing.T, target string, q Querier) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req = req.WithContext(WithQuerier(req.Context(), q))
	rec := httptest.NewRecorder()
	handleBrowse(rec, req)
	return rec
}

func doDetail(t *testing.T, target string, q Querier) *httptest.ResponseRecorder {
	t.Helper()
	router := chi.NewRouter()
	router.Get("/mounts/{id}", handleDetail)
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req = req.WithContext(WithQuerier(req.Context(), q))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func visibleMainText(t *testing.T, body string) string {
	t.Helper()
	doc := semtest.ParseHTML(t, body)
	doc.Find("script, style, noscript, template, details, svg").Remove()
	return doc.Find("main").Text()
}

func TestRoutesRegistersBrowseAndDetail(t *testing.T) {
	routes := Routes()
	if len(routes) != 2 {
		t.Fatalf("route count = %d, want 2", len(routes))
	}
	if routes[0].Pattern != "/mounts" || routes[1].Pattern != "/mounts/{id}" {
		t.Fatalf("routes = %q, %q", routes[0].Pattern, routes[1].Pattern)
	}
	for _, rt := range routes {
		if rt.Method != http.MethodGet {
			t.Errorf("route %s method = %s, want GET", rt.Pattern, rt.Method)
		}
		if strings.HasPrefix(rt.Pattern, "/api/") {
			t.Errorf("no API routes are allowed, got %s", rt.Pattern)
		}
	}
}

func TestBrowsePageHouseConventions(t *testing.T) {
	setupIconDir(t)
	rec := doBrowse(t, "/mounts", newTestStub())
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /mounts status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<title>Mounts — Notthott</title>") {
		t.Error("browse page missing <title>Mounts — Notthott</title>")
	}
	doc := semtest.ParseHTML(t, body)
	if h1 := strings.TrimSpace(doc.Find("h1").Text()); h1 != "Mounts" {
		t.Errorf("h1 = %q, want Mounts", h1)
	}
	if rows := doc.Find("tr.mount-row").Length(); rows != 50 {
		t.Fatalf("page 1 row count = %d, want 50", rows)
	}
	if subtitle := strings.TrimSpace(doc.Find("h1").Next().Text()); subtitle != "55 mounts" {
		t.Errorf("subtitle = %q, want 55 mounts", subtitle)
	}
	if strings.Contains(body, "with icons") {
		t.Error("icon-coverage data apology must not appear in the marketing subtitle")
	}
	pager := doc.Find("nav.pager")
	if pager.Length() != 1 {
		t.Fatalf("pager nav count = %d, want 1", pager.Length())
	}
	if st, _ := pager.Attr("style"); !strings.Contains(st, "margin-top") || !strings.Contains(st, "margin-left: 0.5rem") {
		t.Errorf("pager inline spacing style = %q, want margin-top and margin-left 0.5rem", st)
	}
	if !strings.Contains(body, "Source text is empty in the client export for every mount") {
		t.Error("missing honest source-text-empty note")
	}
	// Clean aligned table: 3 header columns, 3 cells per data row, headers present.
	if ths := doc.Find("table thead th").Length(); ths != 3 {
		t.Errorf("table header column count = %d, want 3", ths)
	}
	if heads := doc.Find("table thead th"); heads.Length() == 3 {
		for i, want := range []string{"Mount", "Speed", "ID"} {
			if got := strings.TrimSpace(heads.Eq(i).Text()); got != want {
				t.Errorf("header %d = %q, want %q", i, got, want)
			}
		}
	}
	doc.Find("tr.mount-row").Each(func(i int, tr *goquery.Selection) {
		if tds := tr.Find("td").Length(); tds != 3 {
			t.Errorf("row %d cell count = %d, want 3", i, tds)
		}
	})
	// Caveats live inside closed <details>: no build pin or derivation prose outside.
	if visible := visibleMainText(t, body); strings.Contains(visible, "1.60.") {
		t.Errorf("build string visible outside <details>: %q", visible[:minInt(len(visible), 160)])
	}
	if visible := visibleMainText(t, body); strings.Contains(visible, "Speed is derived from the mount type") {
		t.Errorf("derivation prose visible outside <details>")
	}
	if !strings.Contains(body, "1.60.1.71619") {
		t.Error("build pin dropped from raw HTML (must stay inside <details>)")
	}
	// Filter contract stays inside the form (now disclosed in <details>).
	speedOpts := []string{}
	doc.Find("form.bfilters select[name='speed'] option").Each(func(_ int, s *goquery.Selection) {
		v, _ := s.Attr("value")
		speedOpts = append(speedOpts, v)
	})
	if got := strings.Join(speedOpts, ","); got != ",60,100" {
		t.Errorf("speed option values = %q, want ,60,100", got)
	}
	if doc.Find("form.bfilters input[name='q']").Length() != 1 {
		t.Error("name filter input missing from form")
	}
	if got := strings.Count(body, `<script src="/embed/tooltips.js" defer></script>`); got != 1 {
		t.Errorf("tooltips script count = %d, want 1", got)
	}
	row := doc.Find("tr.mount-row[data-mount-id='6']")
	if row.Length() != 1 {
		t.Fatal("mount row 6 not found on page 1")
	}
	link := row.Find("a[href='/mounts/6']")
	if link.Length() != 1 {
		t.Fatalf("mount 6 link count = %d, want 1", link.Length())
	}
	if text := strings.TrimSpace(link.Text()); text != "[Brown Horse]" {
		t.Errorf("mount 6 link text = %q, want [Brown Horse]", text)
	}
	if v, _ := link.Attr("data-notthott"); v != "mount:6" {
		t.Errorf("mount 6 data-notthott = %q, want mount:6 on index link", v)
	}
	if img := row.Find("img[src='/icons/132261.png']"); img.Length() != 1 {
		t.Errorf("mount 6 icon img count = %d, want 1", img.Length())
	} else if alt, _ := img.Attr("alt"); alt != "Brown Horse" {
		t.Errorf("mount 6 icon alt = %q", alt)
	}
	if sp := strings.TrimSpace(row.Find(".mount-speed").Text()); sp != "+60%" {
		t.Errorf("mount 6 speed = %q, want +60%%", sp)
	}
	if src, _ := row.Attr("data-source-text"); src != "" {
		t.Errorf("mount 6 data-source-text = %q, want empty raw source text", src)
	}
	if row.Find(".mount-source").Length() != 0 {
		t.Error("empty source text must not render a fabricated source span")
	}
	// Generated rows have no icon statement -> honest placeholder with no <img>.
	gen := doc.Find("tr.mount-row[data-mount-id='100']")
	if gen.Find("img").Length() != 0 {
		t.Error("mount row without icon statement must not emit <img>")
	}
	if ph := gen.Find("[data-icon-state='placeholder']"); ph.Length() != 1 {
		t.Errorf("mount row without icon statement placeholder count = %d, want 1", ph.Length())
	}
	if visible := visibleMainText(t, body); strings.Contains(visible, "_") {
		t.Errorf("visible main text contains underscore: %q", visible[:minInt(len(visible), 120)])
	}
}

func TestBrowsePaginationFiltersAndHonestEmpty(t *testing.T) {
	setupIconDir(t)
	q := newTestStub()
	// Page 2 holds the last 5 rows: 149,150,151,3112,3130.
	rec := doBrowse(t, "/mounts?page=2", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("page 2 status = %d", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	if rows := doc.Find("tr.mount-row").Length(); rows != 5 {
		t.Fatalf("page 2 row count = %d, want 5", rows)
	}
	noname := doc.Find("tr.mount-row[data-mount-id='3112']")
	if noname.Length() != 1 {
		t.Fatal("mount 3112 not on page 2")
	}
	if text := strings.TrimSpace(noname.Find("a[href='/mounts/3112']").Text()); text != "[(name not available)]" {
		t.Errorf("empty-name link text = %q, want [(name not available)]", text)
	}
	if noname.Find("img").Length() != 0 {
		t.Error("mount 3112 has no icon FDID and must not render <img>")
	}
	if ph := noname.Find("[data-icon-state='placeholder']"); ph.Length() != 1 {
		t.Errorf("mount 3112 placeholder count = %d, want 1", ph.Length())
	}
	dual := doc.Find("tr.mount-row[data-mount-id='3130']")
	if dual.Length() != 1 {
		t.Fatal("mount 3130 not on page 2")
	}
	if sp := strings.TrimSpace(dual.Find(".mount-speed").Text()); sp != "+100% (or +60%)" {
		t.Errorf("mount 3130 speed = %q, want +100%% (or +60%%)", sp)
	}
	if dual.Find("img").Length() != 0 {
		t.Error("mount 3130 references a missing sidecar FDID -> placeholder expected, no <img>")
	}
	if prev := doc.Find("nav.pager a[rel='prev']"); prev.Length() != 1 {
		t.Error("page 2 missing previous link")
	}
	if next := doc.Find("nav.pager a[rel='next']"); next.Length() != 0 {
		t.Error("page 2 should not have a next link")
	}

	// Name filter.
	rec = doBrowse(t, "/mounts?q=brown", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("q filter status = %d", rec.Code)
	}
	doc = semtest.ParseHTML(t, rec.Body.String())
	if rows := doc.Find("tr.mount-row").Length(); rows != 1 {
		t.Errorf("q=brown rows = %d, want 1", rows)
	}
	if doc.Find("tr.mount-row[data-mount-id='6']").Length() != 1 {
		t.Error("q=brown should match mount 6")
	}
	// Speed filter.
	rec = doBrowse(t, "/mounts?speed=100", q)
	doc = semtest.ParseHTML(t, rec.Body.String())
	if rows := doc.Find("tr.mount-row").Length(); rows != 1 {
		t.Errorf("speed=100 rows = %d, want 1 (only the dual-speed mount 3130)", rows)
	}
	if doc.Find("tr.mount-row[data-mount-id='3130']").Length() != 1 {
		t.Error("speed=100 should match mount 3130")
	}
	// No match.
	rec = doBrowse(t, "/mounts?q=zzzznomatch", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("no-match status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "No mounts match these filters.") {
		t.Error("filtered empty state missing")
	}
	// Invalid params -> 400 (mirroring house browse vocabulary).
	for _, target := range []string{"/mounts?page=abc", "/mounts?page=0", "/mounts?page=-1", "/mounts?speed=55"} {
		rec = doBrowse(t, target, q)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s status = %d, want 400", target, rec.Code)
		}
	}
	// Out-of-range page -> honest 404 with no rows.
	rec = doBrowse(t, "/mounts?page=99", q)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("page=99 status = %d, want 404", rec.Code)
	}
	body99 := rec.Body.String()
	if !strings.Contains(body99, "Out of range") || strings.Contains(body99, "tr.mount-row") {
		t.Errorf("out-of-range page not honest: %s", body99[:minInt(len(body99), 300)])
	}
	// Empty store.
	rec = doBrowse(t, "/mounts", &stubQuerier{meta: testMeta()})
	if rec.Code != http.StatusOK {
		t.Fatalf("empty store status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "No mounts are recorded for this build.") {
		t.Error("empty-store state missing")
	}
}

func TestDetailPageRendersAllStatementsWithDrawers(t *testing.T) {
	setupIconDir(t)
	q := newTestStub()
	q.stmts = map[string][]oracle2.StatementRow{
		"6": {{
			GUID: "mount:6:name:1", Kind: "mount", EntityID: "6", Property: "name",
			ValueJSON: `"Brown Horse"`, Rank: "normal", Layer: "client",
			Source: "client:SpellName.Name_lang", TargetBuild: "1.60.1.71619",
		}},
	}
	rec := doDetail(t, "/mounts/6", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /mounts/6 status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<title>Brown Horse — Notthott</title>") {
		t.Errorf("detail title missing; body head: %s", body[:minInt(len(body), 300)])
	}
	doc := semtest.ParseHTML(t, body)
	if h1 := strings.TrimSpace(doc.Find("h1").Text()); h1 != "Brown Horse" {
		t.Errorf("h1 = %q, want Brown Horse", h1)
	}
	if img := doc.Find("img[src='/icons/132261.png']"); img.Length() != 1 {
		t.Errorf("hero icon count = %d, want 1", img.Length())
	}
	// Summary strip at top carries the source-spell link without fabricating data.
	if link := doc.Find("h1").Parent().Find("a[href='/spells/458']"); link.Length() != 1 {
		t.Errorf("summary source spell link count = %d, want 1", link.Length())
	} else if got := strings.TrimSpace(link.Text()); got != "[Brown Horse]" {
		t.Errorf("summary source spell link text = %q, want [Brown Horse]", got)
	}
	// Raw Fields & provenance table lives inside a closed <details> drawer.
	if got := doc.Find("details tr[data-field]").Length(); got != 9 {
		t.Errorf("field rows inside <details> = %d, want 9", got)
	}
	vis := visibleMainText(t, body)
	if strings.Contains(vis, "1.60.") {
		t.Errorf("build string visible outside <details>")
	}
	if strings.Contains(vis, "empty — no description") || strings.Contains(vis, "Mount type") {
		t.Errorf("raw field statuses visible outside <details>")
	}
	if !strings.Contains(vis, "We don't know where this mount comes from yet.") {
		t.Errorf("plain no-source sentence missing from summary; visible=%q", vis[:minInt(len(vis), 160)])
	}
	if strings.Contains(vis, "No acquisition text is stored in this build.") {
		t.Error("engineer-voice acquisition note still visible outside <details>")
	}
	if strings.Contains(strings.ToLower(vis), "held") {
		t.Errorf("internal 'held' wording visible outside <details>: %q", vis[:minInt(len(vis), 160)])
	}
	if !strings.Contains(body, "1.60.1.71619") || !strings.Contains(body, "empty — no description in client") {
		t.Error("caveat/field strings dropped from raw HTML inside <details>")
	}
	rows := doc.Find("tr[data-field]")
	if rows.Length() != 9 {
		t.Fatalf("detail statement row count = %d, want 9", rows.Length())
	}
	seen := map[string]bool{}
	rows.Each(func(_ int, s *goquery.Selection) {
		prop, _ := s.Attr("data-field")
		seen[prop] = true
		label := strings.TrimSpace(s.Find("td").Eq(0).Text())
		if label == "" || strings.Contains(label, "_") {
			t.Errorf("property %s human label = %q (must be non-empty, no underscore)", prop, label)
		}
		drawer := doc.Find("footer div[data-field='" + prop + "']")
		if drawer.Length() != 1 {
			t.Errorf("property %s provenance drawer count = %d, want 1", prop, drawer.Length())
		}
	})
	for _, want := range []string{"name", "name_lang", "source_spell_id", "mount_type_id", "flags", "source_text", "description", "source_type_enum", "ui_model_scene_id"} {
		if !seen[want] {
			t.Errorf("detail missing statement row %q", want)
		}
	}
	// Raw JSON value stays in the drawer for each row.
	nameRow := doc.Find("footer div[data-field='name']")
	if raw := strings.TrimSpace(nameRow.Find("code").First().Text()); raw != `"Brown Horse"` {
		t.Errorf("name drawer raw = %q, want %q", raw, `"Brown Horse"`)
	}
	flagsRow := doc.Find("tr[data-field='flags']")
	if val := strings.TrimSpace(flagsRow.Find("td").Eq(1).Text()); val != "No bits set" {
		t.Errorf("flags value cell = %q, want No bits set", val)
	}
	if raw := strings.TrimSpace(doc.Find("footer div[data-field='flags'] code").First().Text()); raw != "0" {
		t.Errorf("flags drawer raw = %q, want 0", raw)
	}
	srcRow := doc.Find("tr[data-field='source_text']")
	if val := strings.TrimSpace(srcRow.Find("td").Eq(1).Text()); !strings.Contains(val, "empty — no acquisition text in client") {
		t.Errorf("source_text value cell = %q, want honest empty state", val)
	}
	spellLink := doc.Find("tr[data-field='source_spell_id'] a[href='/spells/458']")
	if spellLink.Length() != 1 {
		t.Fatalf("source spell link count = %d, want 1", spellLink.Length())
	}
	if v, _ := spellLink.Attr("data-notthott"); v != "spell:458" {
		t.Errorf("spell link data-notthott = %q, want spell:458", v)
	}
	if text := strings.TrimSpace(spellLink.Text()); text != "[Brown Horse]" {
		t.Errorf("spell link text = %q, want [Brown Horse]", text)
	}
	if visible := visibleMainText(t, body); strings.Contains(visible, "_") {
		t.Errorf("detail visible main text contains underscore: %q", visible[:minInt(len(visible), 120)])
	}
	if strings.Count(body, `<script src="/embed/tooltips.js" defer></script>`) != 1 {
		t.Error("detail page must load tooltips script exactly once")
	}
}

func TestDetailEmptyNameAndNotFound(t *testing.T) {
	setupIconDir(t)
	// Mount 3112's source spell (1292482 in this fixture) is absent from
	// the spell model, so its detail page must not link to /spells/1292482.
	q := spellPresenceStub{
		stubQuerier:  newTestStub(),
		absentSpells: map[string]bool{"1292482": true},
	}
	rec := doDetail(t, "/mounts/3112", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /mounts/3112 status = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<title>Mount #3112 — Notthott</title>") {
		t.Error("empty-name detail title should be Mount #3112")
	}
	doc := semtest.ParseHTML(t, body)
	if h1 := strings.TrimSpace(doc.Find("h1").Text()); h1 != "(name not available)" {
		t.Errorf("empty-name h1 = %q", h1)
	}
	if got := doc.Find("tr[data-field='source_spell_id'] a[href='/spells/1292482']").Length(); got != 0 {
		t.Errorf("absent-spell field link count = %d, want 0 (spell not in model)", got)
	}
	if strings.Contains(body, `href="/spells/1292482"`) {
		t.Error("absent-spell detail must not contain a /spells/1292482 href anywhere")
	}
	srcRow := doc.Find("tr[data-field='source_spell_id']")
	if val := strings.TrimSpace(srcRow.Find("td").Eq(1).Text()); val != "Spell 1292482 (not in model)" {
		t.Errorf("absent-spell row plain text = %q, want Spell 1292482 (not in model)", val)
	}
	if doc.Find("img").Length() != 0 {
		t.Error("empty-name mount without icon FDID must not render <img>")
	}
	if link := doc.Find("h1").Parent().Find("a[href='/spells/1292482']"); link.Length() != 0 {
		t.Errorf("absent-spell summary link count = %d, want 0", link.Length())
	}
	if vis := visibleMainText(t, body); strings.Contains(vis, "1.60.") {
		t.Error("empty-name detail build string visible outside <details>")
	}
	if nameRow := doc.Find("tr[data-field='name']"); !strings.Contains(nameRow.Find("td").Eq(1).Text(), "empty — no SpellName row") {
		t.Errorf("empty-name row value = %q", nameRow.Find("td").Eq(1).Text())
	}

	rec = doDetail(t, "/mounts/99999", q)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /mounts/99999 status = %d, want 404", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Mount not available") || !strings.Contains(rec.Body.String(), "does not fabricate a record") {
		t.Error("404 page is not the honest house not-found page")
	}
	rec = doDetail(t, "/mounts/abc", q)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("GET /mounts/abc status = %d, want 400", rec.Code)
	}
}

func TestDatabaseErrorsAndNoPool(t *testing.T) {
	rec := doBrowse(t, "/mounts", &stubQuerier{metaErr: errors.New("boom")})
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("meta error status = %d, want 500", rec.Code)
	}
	rec = doBrowse(t, "/mounts", &stubQuerier{meta: testMeta(), mountsErr: errors.New("boom")})
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("mounts error status = %d, want 500", rec.Code)
	}
	req := httptest.NewRequest(http.MethodGet, "/mounts", nil)
	w := httptest.NewRecorder()
	handleBrowse(w, req)
	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("no-pool status = %d, want 503", w.Code)
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
