package records_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/askengine"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/semtest"
	"github.com/ianweedlun/notthott/head/internal/surfaces/apiv1"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
	_ "modernc.org/sqlite"
)

const (
	testLivePin = "1.60.1.71619"
	testEraPin  = "1.15.9.71313"
)

type diffFixture struct {
	diffPath string
	db       *sql.DB
}

func newItemDiffFixture(t *testing.T, liveVersion, liveKey, liveFileName string) *diffFixture {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "diff-fixture-71619.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open fixture sqlite: %v", err)
	}
	stmts := []string{
		`CREATE TABLE diff_meta(key TEXT PRIMARY KEY, value TEXT)`,
		`CREATE TABLE diff_entity(kind TEXT, entity_id TEXT, verdict TEXT, changed_fields_json TEXT, live_hash TEXT, era_hash TEXT)`,
		`CREATE TABLE diff_table(table_name TEXT, category TEXT, only_live INT)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("schema fixture: %v", err)
		}
	}
	meta := map[string]string{
		"diff.tool_version":        "diff-v0-1",
		"diff.schema_version":      "1",
		"diff.kinds":               `["item"]`,
		"live._meta.product":       "wowf",
		"live._meta.build_version": liveVersion,
		"live._meta.build_key":     liveKey,
		"live.file_name":           liveFileName,
		"era._meta.product":        "wow_classic_era",
		"era._meta.build_version":  testEraPin,
		"era._meta.build_key":      "era-key-1159",
	}
	for k, v := range meta {
		if _, err := db.Exec(`INSERT INTO diff_meta(key,value) VALUES (?,?)`, k, v); err != nil {
			t.Fatalf("insert meta: %v", err)
		}
	}
	rows := [][4]string{
		{"item", "101", "only_live", `{}`},
		{"item", "102", "changed", `{"subclass":"changed","quality":"changed"}`},
		{"item", "103", "changed", `{"name":"changed","class":"changed","item_level":"changed","quality":"changed","subclass":"changed"}`},
		{"item", "104", "unchanged", `{}`},
		{"item", "105", "only_era", `{}`},
		{"spell", "101", "only_live", `{}`},
	}
	for _, r := range rows {
		if _, err := db.Exec(`INSERT INTO diff_entity(kind,entity_id,verdict,changed_fields_json) VALUES (?,?,?,?)`, r[0], r[1], r[2], r[3]); err != nil {
			t.Fatalf("insert entity: %v", err)
		}
	}
	// Deliberate decoy in diff_table: badge code must never read it.
	if _, err := db.Exec(`INSERT INTO diff_table(table_name,category,only_live) VALUES ('Item','shared',99999)`); err != nil {
		t.Fatalf("insert decoy diff_table: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	t.Setenv("NOTTHOTT_DIFF_PATH", path)
	t.Setenv("NOTTHOTT_DIFF_DB", path)
	t.Setenv("NOTTHOTT_DIFF_POLICY", "live_vs_era")
	// Point release index at a nonexistent file so ambient operator release
	// index never leaks into fixture expectations; override policy is explicit.
	t.Setenv("NOTTHOTT_RELEASE_INDEX", filepath.Join(dir, "no-release-index.json"))
	return &diffFixture{diffPath: path, db: db}
}

type itemDiffQuerier struct {
	servedBuild string
}

func (q itemDiffQuerier) QueryBuildMeta(context.Context) (oracle2.BuildMeta, error) {
	return oracle2.BuildMeta{TargetBuild: q.servedBuild, StatementCount: 1000}, nil
}

func (q itemDiffQuerier) QueryBrowseOptions(context.Context, string) (oracle2.BrowseOptions, error) {
	return oracle2.BrowseOptions{}, nil
}

func (q itemDiffQuerier) QueryBrowseRecords(_ context.Context, kind string, f oracle2.BrowseFilter) (oracle2.BrowseResult, error) {
	if kind != "item" {
		return oracle2.BrowseResult{Rows: []oracle2.BrowseRow{{ID: "7", Name: "NonItemRow"}}, Total: 1, Page: 1, PageSize: f.PageSize}, nil
	}
	ids := []string{"101", "102", "103", "104", "105", "106"}
	rows := make([]oracle2.BrowseRow, 0, len(ids))
	for _, id := range ids {
		rows = append(rows, oracle2.BrowseRow{ID: id, Name: "Item " + id})
	}
	return oracle2.BrowseResult{Rows: rows, Total: int64(len(rows)), Page: f.Page, PageSize: f.PageSize}, nil
}

func (q itemDiffQuerier) QueryEntityExists(_ context.Context, kind, id string) (bool, error) {
	if kind != "item" {
		return id == "7", nil
	}
	for _, v := range []string{"101", "102", "103", "104", "105", "106"} {
		if id == v {
			return true, nil
		}
	}
	return false, nil
}

func (q itemDiffQuerier) QueryFieldProvenance(_ context.Context, kind, id string) ([]oracle2.FieldRow, error) {
	return []oracle2.FieldRow{{
		Kind: kind, EntityID: id, Property: "name", ValueJSON: `"Item ` + id + `"`,
		Rank: "normal", Layer: "client", Source: "client:Item.Name_lang",
		TargetBuild: q.servedBuild, StatementCount: 1,
	}}, nil
}

func (q itemDiffQuerier) QueryEntityStatements(context.Context, string, string) ([]oracle2.StatementRow, error) {
	return nil, nil
}

func (q itemDiffQuerier) ResolveEntityNames(context.Context, []oracle2.EntityRef) (map[oracle2.EntityRef]string, error) {
	return map[oracle2.EntityRef]string{}, nil
}

// Minimal apiv1.Store stub for item/quest browse-list API checks.
type itemDiffAPIStore struct {
	build apiv1.BuildInfo
}

func (s itemDiffAPIStore) BuildInfo(context.Context) (apiv1.BuildInfo, error) { return s.build, nil }
func (s itemDiffAPIStore) EntityExists(context.Context, string, string) (bool, error) {
	return true, nil
}
func (s itemDiffAPIStore) FieldProvenance(context.Context, string, string) ([]oracle2.FieldRow, error) {
	return nil, nil
}
func (s itemDiffAPIStore) EntityStatements(context.Context, string, string) ([]oracle2.StatementRow, error) {
	return nil, nil
}
func (s itemDiffAPIStore) Search(context.Context, string, int) (apiv1.SearchPage, error) {
	return apiv1.SearchPage{}, nil
}
func (s itemDiffAPIStore) Browse(_ context.Context, kind string, f oracle2.BrowseFilter) (oracle2.BrowseResult, error) {
	if kind != "item" {
		return oracle2.BrowseResult{Rows: []oracle2.BrowseRow{{ID: "7", Name: "NonItemRow"}}, Total: 1, Page: 1, PageSize: f.PageSize}, nil
	}
	ids := []string{"101", "102", "103", "104", "105", "106"}
	rows := make([]oracle2.BrowseRow, 0, len(ids))
	for _, id := range ids {
		rows = append(rows, oracle2.BrowseRow{ID: id, Name: "Item " + id})
	}
	return oracle2.BrowseResult{Rows: rows, Total: int64(len(rows)), Page: f.Page, PageSize: f.PageSize}, nil
}
func (s itemDiffAPIStore) AskStore(context.Context) askengine.Store { return nil }
func (s itemDiffAPIStore) SpellEffectValues(context.Context, int64) (map[string]string, error) {
	return nil, nil
}
func (s itemDiffAPIStore) Coverage(context.Context) (oracle2.CoverageData, error) {
	return oracle2.CoverageData{}, nil
}
func (s itemDiffAPIStore) ReputationFactions(context.Context) ([]oracle2.ReputationFactionRow, error) {
	return nil, nil
}
func (s itemDiffAPIStore) QuestReputationRows(context.Context) ([]oracle2.QuestReputationRow, error) {
	return nil, nil
}
func (s itemDiffAPIStore) FactionQuests(context.Context, int64) ([]oracle2.FactionQuestRow, error) {
	return nil, nil
}
func (s itemDiffAPIStore) VendorsIndex(context.Context, int, int) ([]oracle2.VendorIndexRow, int64, error) {
	return nil, 0, nil
}
func (s itemDiffAPIStore) VendorRecord(context.Context, int64) (*oracle2.VendorRecord, error) {
	return nil, nil
}
func (s itemDiffAPIStore) AskCandidateFields(context.Context, string, int64) (map[string]any, error) {
	return nil, nil
}
func (s itemDiffAPIStore) AskSuggestions(context.Context, string) ([]askengine.Candidate, error) {
	return nil, nil
}

func itemDiffHTMLGet(t *testing.T, target, servedBuild string) (int, string, *goquery.Document) {
	t.Helper()
	base := platform.NewRouter(nil, records.Routes())
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base.ServeHTTP(w, r.WithContext(records.WithQuerier(r.Context(), itemDiffQuerier{servedBuild: servedBuild})))
	})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(rec.Body.String()))
	if err != nil {
		t.Fatalf("parse html %s: %v", target, err)
	}
	return rec.Code, rec.Body.String(), doc
}

func itemDiffAPIGet(t *testing.T, target string, build apiv1.BuildInfo) (int, map[string]any) {
	t.Helper()
	base := platform.NewRouter(nil, apiv1.Routes())
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := apiv1.WithStore(r.Context(), itemDiffAPIStore{build: build})
		base.ServeHTTP(w, r.WithContext(ctx))
	})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode api %s: %v (%s)", target, err, rec.Body.String())
	}
	return rec.Code, body
}

func TestItemDiffHTMLBrowseBadgesAndNoVerdict(t *testing.T) {
	newItemDiffFixture(t, testLivePin, "2544a6cbf19971cf97258bcc87b3285c", "wowf-"+testLivePin+".sqlite")
	code, raw, doc := itemDiffHTMLGet(t, "/items", testLivePin)
	if code != http.StatusOK {
		t.Fatalf("GET /items status = %d, want 200", code)
	}
	if got := doc.Find(browseRowSelector).Length(); got != 6 {
		t.Fatalf("browse rows = %d, want 6", got)
	}
	// Badge label rendered once per only_live row; decoy diff_table ignored.
	if got := strings.Count(raw, "New in Forever"); got != 1 {
		t.Errorf("raw HTML count of 'New in Forever' = %d, want 1", got)
	}
	badges := doc.Find(browseRowsWith(".diff-verdict-badge"))
	if badges.Length() != 3 {
		t.Fatalf("badge count = %d, want 3 (1 New + 2 Changed)", badges.Length())
	}
	if got := doc.Find(browseRowsWith(".diff-no-verdict")).Length(); got != 1 {
		t.Errorf("no-verdict count = %d, want 1 (item 106 only)", got)
	}
	wantVerdicts := []string{"new_in_forever", "changed", "changed", "unchanged", "unchanged", "no_verdict"}
	doc.Find(browseRowSelector).Each(func(i int, s *goquery.Selection) {
		got, ok := s.Attr("data-diff-verdict")
		if !ok || got != wantVerdicts[i] {
			t.Errorf("row %d data-diff-verdict = %q (%v), want %q", i, got, ok, wantVerdicts[i])
		}
	})

	// only_live tooltip names both pins and diff id, with no date or Speculation.
	nw := doc.Find(browseRowsForVerdictWith("new_in_forever", ".diff-verdict-badge"))
	title, _ := nw.Attr("title")
	for _, want := range []string{testLivePin, testEraPin, "diff-fixture-71619"} {
		if !strings.Contains(title, want) {
			t.Errorf("New badge title %q missing %q", title, want)
		}
	}
	if strings.Contains(raw, "Speculation") {
		t.Errorf("page contains forbidden 'Speculation' label")
	}

	// Changed item 103 shows concise capped human field labels on row, full raw list in title.
	row103 := doc.Find(browseRowsForVerdict("changed")).Eq(1)
	fs := row103.Find(".diff-changed-fields")
	if strings.TrimSpace(fs.Text()) != "class, item level, name +2 more" {
		t.Errorf("concise fields = %q, want capped human 'class, item level, name +2 more'", fs.Text())
	}
	ft, _ := fs.Attr("title")
	for _, f := range []string{"class", "item_level", "name", "quality", "subclass"} {
		if !strings.Contains(ft, f) {
			t.Errorf("full field title %q missing %q", ft, f)
		}
	}
	// unchanged row 104 and only_era row 105 carry no badges and no notes.
	for _, id := range []string{"104", "105"} {
		row := doc.Find(browseRowsForVerdict("unchanged")).Eq(map[string]int{"104": 0, "105": 1}[id])
		if row.Find(".diff-verdict-badge, .diff-no-verdict").Length() != 0 {
			t.Errorf("row %s unexpectedly rendered badge or note", id)
		}
	}
	counts := semtest.MeasureHTML(raw)
	if counts.Reading > 800 {
		t.Errorf("browse reading words = %d, exceeds 800", counts.Reading)
	}
}

func TestItemDiffHTMLDetailBadges(t *testing.T) {
	newItemDiffFixture(t, testLivePin, "k", "wowf-"+testLivePin+".sqlite")
	// changed detail 102: human "Differs from Classic" badge + field labels visible,
	// raw field list preserved inside a closed <details>.
	code, raw, doc := itemDiffHTMLGet(t, "/items/102", testLivePin)
	if code != http.StatusOK {
		t.Fatalf("/items/102 status = %d", code)
	}
	if got := strings.TrimSpace(doc.Find(".item-diff-badge-row .diff-verdict-badge").Text()); got != "Differs from Classic" {
		t.Errorf("detail 102 badge = %q, want Differs from Classic", got)
	}
	ft := doc.Find(".item-diff-badge-row .diff-changed-fields")
	if s := strings.TrimSpace(ft.Text()); !strings.Contains(s, "quality") || !strings.Contains(s, "item type") || strings.Contains(s, "subclass") {
		t.Errorf("detail 102 fields text = %q, want human labels quality and item type (no raw subclass)", s)
	}
	if got := strings.TrimSpace(doc.Find(".item-diff-badge-row").Text()); got != "Differs from Classic: quality, item type" {
		t.Errorf("detail 102 badge row = %q, want 'Differs from Classic: quality, item type' (no space before colon, no raw snake_case)", got)
	}
	if rawDrawer := doc.Find("details.diff-raw-fields"); rawDrawer.Length() != 1 || !strings.Contains(rawDrawer.Text(), "quality, subclass") {
		t.Errorf("detail 102 raw compared fields missing from <details>: count=%d text=%q", rawDrawer.Length(), rawDrawer.Text())
	}
	if !strings.Contains(raw, "Diff status: changed") {
		t.Errorf("detail 102 provenance drawer missing Diff status row")
	}
	// unchanged detail 104: no badge, no no-verdict note.
	_, raw104, doc104 := itemDiffHTMLGet(t, "/items/104", testLivePin)
	if doc104.Find(".diff-verdict-badge, .diff-no-verdict").Length() != 0 || strings.Contains(raw104, "New in Forever") {
		t.Errorf("unchanged detail 104 rendered badge: %v", doc104.Find(".diff-verdict-badge").Length())
	}
	// absent detail 106: explicit no-verdict state, no badge.
	_, _, doc106 := itemDiffHTMLGet(t, "/items/106", testLivePin)
	if doc106.Find(".diff-verdict-badge").Length() != 0 || strings.TrimSpace(doc106.Find(".diff-no-verdict").Text()) != "no verdict in pinned diff" {
		t.Errorf("detail 106 expected no badge + explicit no-verdict note")
	}
	// only_era detail 105: no badge, never labelled Only in Era on live page.
	_, raw105, doc105 := itemDiffHTMLGet(t, "/items/105", testLivePin)
	if doc105.Find(".diff-verdict-badge").Length() != 0 || strings.Contains(raw105, "Only in Era") {
		t.Errorf("only_era detail 105 must not render an Era-only badge on live page")
	}
}

func TestItemDiffPinGateMismatchHTMLAndAPI(t *testing.T) {
	// Diff pinned to 71542 while served build is 71619.
	newItemDiffFixture(t, "1.60.1.71542", "old-key-71542", "wowf-1.60.1.71542.sqlite")
	wantNote := "diff pinned to 1.60.1.71542; served build " + testLivePin

	code, raw, doc := itemDiffHTMLGet(t, "/items", testLivePin)
	if code != http.StatusOK {
		t.Fatalf("GET /items status = %d", code)
	}
	if doc.Find(".diff-verdict-badge, .diff-no-verdict").Length() != 0 {
		t.Errorf("pin mismatch: expected zero badges/verdict notes on /items")
	}
	if strings.Count(raw, wantNote) != 1 {
		t.Errorf("pin mismatch drawer note count = %d, want 1 (%s)", strings.Count(raw, wantNote), wantNote)
	}
	if doc.Find("footer [data-page-prov-footer]").Length() == 0 || !strings.Contains(doc.Find("footer [data-page-prov-footer]").Text(), wantNote) {
		t.Errorf("pin mismatch note must render inside footer provenance drawer")
	}

	_, _, docDetail := itemDiffHTMLGet(t, "/items/102", testLivePin)
	if docDetail.Find(".diff-verdict-badge, .diff-no-verdict").Length() != 0 {
		t.Errorf("pin mismatch: detail page rendered badges")
	}
	if !strings.Contains(docDetail.Find("footer [data-page-prov-footer]").Text(), wantNote) {
		t.Errorf("pin mismatch: detail footer drawer missing note")
	}

	// API on pin mismatch: diff_status = unavailable_pin_mismatch, rows omit diff_verdict.
	bInfo := apiv1.BuildInfo{Version: testLivePin, BuildKey: "served-key"}
	code, body := itemDiffAPIGet(t, "/api/v1/items", bInfo)
	if code != http.StatusOK {
		t.Fatalf("API /api/v1/items status = %d", code)
	}
	if body["diff_status"] != records.ItemDiffStatusPinMismatch {
		t.Errorf("API diff_status = %v, want unavailable_pin_mismatch", body["diff_status"])
	}
	pair, ok := body["diff_build_pair"].(map[string]any)
	if !ok || pair["live_version"] != "1.60.1.71542" || pair["era_version"] != testEraPin {
		t.Errorf("API diff_build_pair = %v", body["diff_build_pair"])
	}
	for i, r := range body["results"].([]any) {
		row := r.(map[string]any)
		if _, has := row["diff_verdict"]; has {
			t.Errorf("pin mismatch: API row %d still has diff_verdict", i)
		}
	}

	// Build-key mismatch alone (version equal) also closes the gate for API.
	newItemDiffFixture(t, testLivePin, "diff-key", "wowf-"+testLivePin+".sqlite")
	_, bodyKeyMis := itemDiffAPIGet(t, "/api/v1/items", apiv1.BuildInfo{Version: testLivePin, BuildKey: "different-served-key"})
	if bodyKeyMis["diff_status"] != records.ItemDiffStatusPinMismatch {
		t.Errorf("build-key mismatch diff_status = %v, want unavailable_pin_mismatch", bodyKeyMis["diff_status"])
	}
}

func TestItemDiffAPIFieldsAndSequenceParity(t *testing.T) {
	newItemDiffFixture(t, testLivePin, "live-key", "wowf-"+testLivePin+".sqlite")
	build := apiv1.BuildInfo{Version: testLivePin, BuildKey: "live-key"}
	code, body := itemDiffAPIGet(t, "/api/v1/items", build)
	if code != http.StatusOK {
		t.Fatalf("API /api/v1/items status = %d", code)
	}
	if body["diff_status"] != records.ItemDiffStatusOK {
		t.Fatalf("API diff_status = %v, want ok", body["diff_status"])
	}
	_, _, doc := itemDiffHTMLGet(t, "/items", testLivePin)
	var htmlVerdicts []string
	doc.Find(browseRowSelector).Each(func(_ int, s *goquery.Selection) {
		v, _ := s.Attr("data-diff-verdict")
		htmlVerdicts = append(htmlVerdicts, v)
	})
	var apiVerdicts []string
	rows := body["results"].([]any)
	for _, r := range rows {
		m := r.(map[string]any)
		v, ok := m["diff_verdict"].(string)
		if !ok {
			t.Fatalf("API row missing diff_verdict: %v", m)
		}
		apiVerdicts = append(apiVerdicts, v)
	}
	if strings.Join(apiVerdicts, ",") != strings.Join(htmlVerdicts, ",") {
		t.Errorf("API verdicts %v != HTML verdicts %v", apiVerdicts, htmlVerdicts)
	}
	wantSeq := "new_in_forever,changed,changed,unchanged,unchanged,no_verdict"
	if strings.Join(apiVerdicts, ",") != wantSeq {
		t.Errorf("verdict sequence = %v, want %s", apiVerdicts, wantSeq)
	}
	// Full changed_fields list in API even when HTML caps display.
	r103 := rows[2].(map[string]any)
	cf, ok := r103["changed_fields"].([]any)
	if !ok || len(cf) != 5 {
		t.Errorf("API row 103 changed_fields = %v, want 5 full field names", r103["changed_fields"])
	}
	if _, has := rows[0].(map[string]any)["changed_fields"]; has {
		t.Errorf("non-changed row must omit changed_fields")
	}
	// Strictly item-only: non-item HTML and API carry zero badge/verdict artifacts.
	for _, p := range []string{"/spells", "/quests", "/npcs", "/objects"} {
		_, nraw, ndoc := itemDiffHTMLGet(t, p, testLivePin)
		if strings.Contains(nraw, "New in Forever") || strings.Contains(nraw, "no verdict in pinned diff") || ndoc.Find(".diff-verdict-badge").Length() > 0 {
			t.Errorf("non-item %s leaked item badges", p)
		}
	}
	_, qbody := itemDiffAPIGet(t, "/api/v1/quests", build)
	if _, ok := qbody["diff_status"]; ok {
		t.Errorf("/api/v1/quests must not carry diff_status")
	}
	for _, r := range qbody["results"].([]any) {
		if _, ok := r.(map[string]any)["diff_verdict"]; ok {
			t.Errorf("/api/v1/quests row leaked diff_verdict")
		}
	}
}

func TestItemDiffUnavailableAndPolicyGates(t *testing.T) {
	f := newItemDiffFixture(t, testLivePin, "k", "wowf-"+testLivePin+".sqlite")
	// Missing SQLite file (mode=ro must not create it): unavailable, zero badges.
	missing := filepath.Join(t.TempDir(), "does-not-exist.sqlite")
	t.Setenv("NOTTHOTT_DIFF_PATH", missing)
	dr := records.LookupItemDiffs(context.Background(), testLivePin, "", []string{"101"})
	if dr.Status != records.ItemDiffStatusUnavailable {
		t.Errorf("missing DB status = %s, want diff_unavailable", dr.Status)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Errorf("mode=ro must never create missing SQLite file (err=%v)", err)
	}
	_, raw, doc := itemDiffHTMLGet(t, "/items", testLivePin)
	if doc.Find(".diff-verdict-badge, .diff-no-verdict").Length() != 0 || strings.Contains(raw, "New in Forever") {
		t.Errorf("unavailable diff DB rendered badges")
	}

	// live_only publication policy rejects cross-product diff (like /diff 503).
	_ = f
	t.Setenv("NOTTHOTT_DIFF_PATH", f.diffPath)
	t.Setenv("NOTTHOTT_DIFF_POLICY", "live_only")
	drPol := records.LookupItemDiffs(context.Background(), testLivePin, "", []string{"101"})
	if drPol.Status != records.ItemDiffStatusUnavailable {
		t.Errorf("live_only cross-product status = %s, want diff_unavailable", drPol.Status)
	}
	// PTR namespace pin rejected under every policy.
	fdb := f.db
	if _, err := fdb.Exec(`UPDATE diff_meta SET value = '1.60.2.71567' WHERE key = 'live._meta.build_version'`); err != nil {
		t.Fatal(err)
	}
	if _, err := fdb.Exec(`UPDATE diff_meta SET value = 'wowf-1.60.2.71567.sqlite' WHERE key = 'live.file_name'`); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NOTTHOTT_DIFF_POLICY", "live_vs_era")
	if drPTR := records.LookupItemDiffs(context.Background(), "1.60.2.71567", "", []string{"101"}); drPTR.Status == records.ItemDiffStatusOK {
		t.Errorf("PTR diff pin must never publish badges")
	}
}

var _ = fmt.Sprintf
