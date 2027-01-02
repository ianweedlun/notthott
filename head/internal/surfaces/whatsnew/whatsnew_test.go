package whatsnew

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/diff"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	detailsBlockRE = regexp.MustCompile(`(?s)<details\b.*?</details>`)
	scriptStyleRE  = regexp.MustCompile(`(?s)<script\b.*?</script>|<style\b.*?</style>`)
	tagRE          = regexp.MustCompile(`<[^>]+>`)
)

// outsideDetailsText returns the page's visible text with <details> disclosures
// and script/style content removed, whitespace normalized (mirrors the QA
// outside-details contract).
func outsideDetailsText(body string) string {
	t := scriptStyleRE.ReplaceAllString(body, " ")
	t = detailsBlockRE.ReplaceAllString(t, " ")
	t = tagRE.ReplaceAllString(t, " ")
	return strings.Join(strings.Fields(html.UnescapeString(t)), " ")
}

type fakeQuerier struct {
	meta  oracle2.BuildMeta
	byKey map[string]map[string]EntityMeta
}

func (f fakeQuerier) QueryBuildMeta(context.Context) (oracle2.BuildMeta, error) {
	return f.meta, nil
}

func (f fakeQuerier) EntityMeta(_ context.Context, kind string, ids []string) (map[string]EntityMeta, error) {
	out := map[string]EntityMeta{}
	for _, id := range ids {
		if m, ok := f.byKey[kind][id]; ok {
			out[id] = m
		}
	}
	return out, nil
}

// testDiffPool is the shared DIFF_STORE_TEST_PG_DSN pool opened by TestMain.
var testDiffPool *pgxpool.Pool

func TestMain(m *testing.M) {
	if dsn := os.Getenv("DIFF_STORE_TEST_PG_DSN"); dsn != "" {
		pool, err := pgxpool.New(context.Background(), dsn)
		if err != nil {
			fmt.Fprintln(os.Stderr, "open DIFF_STORE_TEST_PG_DSN pool:", err)
			os.Exit(1)
		}
		testDiffPool = pool
	}
	code := m.Run()
	if testDiffPool != nil {
		testDiffPool.Close()
	}
	os.Exit(code)
}

func fixtureMeta() map[string]string {
	return map[string]string{
		"diff.kinds":                `["item","npc","object","quest","spell"]`,
		"diff.schema_version":       "1",
		"diff.tool_version":         "diff-v0-1",
		"live._meta.product":        "wowf",
		"live._meta.build_version":  "1.60.1.71619",
		"live._meta.build_key":      "2544a6cbf19971cf97258bcc87b3285c",
		"live._meta.dbcache_status": "applied",
		"live._meta.locale":         "enUS",
		"live.file_name":            "wowf-1.60.1.71619.sqlite",
		"era._meta.product":         "wow_classic_era",
		"era._meta.build_version":   "1.15.9.71313",
		"era._meta.build_key":       "e9ece7b81caa1e36953fda756d341de7",
		"era._meta.dbcache_status":  "missing",
		"era._meta.locale":          "enUS",
		"era.file_name":             "classicera-1.15.9.71313.sqlite",
	}
}

func fixtureSummaryRows() [][3]any {
	return [][3]any{
		{"item", "only_live", 2}, {"item", "only_era", 1}, {"item", "changed", 2}, {"item", "unchanged", 5},
		{"spell", "only_live", 2}, {"spell", "only_era", 1}, {"spell", "changed", 1}, {"spell", "unchanged", 3},
		{"quest", "only_live", 2}, {"quest", "only_era", 0}, {"quest", "changed", 0}, {"quest", "unchanged", 4},
		{"npc", "only_live", 1}, {"npc", "only_era", 0}, {"npc", "changed", 0}, {"npc", "unchanged", 1},
		{"object", "only_live", 0}, {"object", "only_era", 1}, {"object", "changed", 0}, {"object", "unchanged", 2},
	}
}

func fixtureEntityRows() [][4]string {
	return [][4]string{
		{"item", "7066", "only_live", `{}`},
		{"item", "10037", "only_live", `{}`},
		{"item", "40", "changed", `{"quality":true,"name":true}`},
		{"item", "43", "changed", `{"item_level":true}`},
		{"item", "41", "only_era", `{}`},
		{"item", "1", "unchanged", `{}`},
		{"spell", "87", "only_live", `{}`},
		{"spell", "424", "only_live", `{}`},
		{"spell", "45", "changed", `{"cost":true}`},
		{"spell", "1", "unchanged", `{}`},
		{"quest", "3382", "only_live", `{}`},
		{"quest", "82027", "only_live", `{}`},
		{"quest", "10", "unchanged", `{}`},
		{"npc", "2671", "only_live", `{}`},
		{"npc", "2", "unchanged", `{}`},
		{"object", "1738", "only_era", `{}`},
	}
}

// fakeDiffStore is the hermetic in-memory store used when no PG pool is set.
type fakeDiffStore struct {
	kinds    []string
	entities []oracle2.DiffEntityRow
}

func (s *fakeDiffStore) HasKind(kind string) bool {
	for _, k := range s.kinds {
		if k == kind {
			return true
		}
	}
	return false
}

func (s *fakeDiffStore) Close() error { return nil }

func (s *fakeDiffStore) Entities(kind, verdict string, page, pageSize int) ([]oracle2.DiffEntityRow, int, error) {
	if page < 1 {
		page = 1
	}
	var filtered []oracle2.DiffEntityRow
	for _, e := range s.entities {
		if e.Kind != kind {
			continue
		}
		if verdict != "all" && e.Verdict != verdict {
			continue
		}
		filtered = append(filtered, e)
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		a, errA := strconv.ParseInt(filtered[i].EntityID, 10, 64)
		b, errB := strconv.ParseInt(filtered[j].EntityID, 10, 64)
		if errA == nil && errB == nil {
			return a < b
		}
		return filtered[i].EntityID < filtered[j].EntityID
	})
	total := len(filtered)
	if pageSize <= 0 {
		return filtered, total, nil
	}
	start := (page - 1) * pageSize
	if start >= total {
		return []oracle2.DiffEntityRow{}, total, nil
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	return filtered[start:end], total, nil
}

func fakeFixtureStore() *fakeDiffStore {
	var entities []oracle2.DiffEntityRow
	for _, e := range fixtureEntityRows() {
		var fields map[string]bool
		var changed []string
		if err := json.Unmarshal([]byte(e[3]), &fields); err == nil {
			for k := range fields {
				changed = append(changed, k)
			}
			sort.Strings(changed)
		}
		if changed == nil {
			changed = []string{}
		}
		entities = append(entities, oracle2.DiffEntityRow{Kind: e[0], EntityID: e[1], Verdict: e[2], ChangedFields: changed})
	}
	return &fakeDiffStore{kinds: []string{"item", "npc", "object", "quest", "spell"}, entities: entities}
}

func fakeLoadDiffData(_ context.Context, _ *pgxpool.Pool, path, policy, servedBuild string) (diffStoreAPI, diff.DiffData, error) {
	byKind := map[string]*oracle2.DiffKindCount{}
	for _, r := range fixtureSummaryRows() {
		kind := r[0].(string)
		c := byKind[kind]
		if c == nil {
			c = &oracle2.DiffKindCount{Kind: kind}
			byKind[kind] = c
		}
		n := int64(r[2].(int))
		switch r[1].(string) {
		case "only_live":
			c.OnlyLive = n
		case "only_era":
			c.OnlyEra = n
		case "changed":
			c.Changed = n
		case "unchanged":
			c.Unchanged = n
		}
		c.Total = c.OnlyLive + c.OnlyEra + c.Changed + c.Unchanged
	}
	kinds := []string{"item", "npc", "object", "quest", "spell"}
	var summary []oracle2.DiffKindCount
	for _, k := range kinds {
		if c := byKind[k]; c != nil {
			summary = append(summary, *c)
		}
	}
	live := oracle2.DiffSide{Product: "wowf", Version: "1.60.1.71619", BuildKey: "2544a6cbf19971cf97258bcc87b3285c", Locale: "enUS", DbcacheStatus: "applied", FileName: "wowf-1.60.1.71619.sqlite"}
	era := oracle2.DiffSide{Product: "wow_classic_era", Version: "1.15.9.71313", BuildKey: "e9ece7b81caa1e36953fda756d341de7", Locale: "enUS", DbcacheStatus: "missing", FileName: "classicera-1.15.9.71313.sqlite"}
	return fakeFixtureStore(), diff.DiffData{
		Path:          path,
		DiffID:        "diff-fixture",
		Policy:        policy,
		Summary:       summary,
		Kinds:         kinds,
		Live:          live,
		Era:           era,
		Cross:         true,
		Stale:         servedBuild != live.Version,
		ToolVersion:   "diff-v0-1",
		SchemaVersion: "1",
		DiffSHA:       "testsha-diff-fixture",
	}, nil
}

// writeFixtureArtifact seeds the same synthetic fixture either into the
// isolated test PG (DIFF_STORE_TEST_PG_DSN set, returns the test origin_key)
// or, hermetically, as an in-memory fake served via loadDiffDataWithPool.
func writeFixtureArtifact(t *testing.T) string {
	t.Helper()
	if testDiffPool == nil {
		prev := loadDiffDataWithPool
		loadDiffDataWithPool = fakeLoadDiffData
		t.Cleanup(func() { loadDiffDataWithPool = prev })
		return "test-fixture-origin"
	}
	ctx := context.Background()
	origin := fmt.Sprintf("test-whatsnew-diff-%d", time.Now().UnixNano())
	filePath := filepath.Join(t.TempDir(), "diff-fixture.sqlite")
	pool := testDiffPool
	if _, err := pool.Exec(ctx, `INSERT INTO public.source_registry(origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes) VALUES ($1, 'test', 'test whatsnew diff fixture', 'test', 'test', '', 'community_designed', '') ON CONFLICT (origin_key) DO NOTHING`, origin); err != nil {
		t.Fatalf("insert test source_registry: %v", err)
	}
	var snapshotID int64
	if err := pool.QueryRow(ctx, `INSERT INTO public.source_snapshots (origin_key, source_commit, client_build, file_path, file_sha256, parser_version, row_count) VALUES ($1, '', '', $2, $3, 'test', 0) RETURNING snapshot_id`, origin, filePath, "testsha-"+origin).Scan(&snapshotID); err != nil {
		t.Fatalf("insert test source_snapshots: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM public.source_snapshots WHERE snapshot_id = $1`, snapshotID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM public.source_registry WHERE origin_key = $1`, origin)
	})
	for k, v := range fixtureMeta() {
		if _, err := pool.Exec(ctx, `INSERT INTO public.pg_diff_meta(origin_key, snapshot_id, meta_key, meta_value) VALUES ($1, $2, $3, $4)`, origin, snapshotID, k, v); err != nil {
			t.Fatalf("insert meta %s: %v", k, err)
		}
	}
	for _, r := range fixtureSummaryRows() {
		if _, err := pool.Exec(ctx, `INSERT INTO public.pg_diff_kind_summary(origin_key, snapshot_id, kind, verdict, "count") VALUES ($1, $2, $3, $4, $5)`, origin, snapshotID, r[0], r[1], r[2]); err != nil {
			t.Fatalf("insert summary: %v", err)
		}
	}
	for _, e := range fixtureEntityRows() {
		if _, err := pool.Exec(ctx, `INSERT INTO public.pg_diff_entity(origin_key, snapshot_id, kind, entity_id, verdict, changed_fields_json) VALUES ($1, $2, $3, $4, $5, $6)`, origin, snapshotID, e[0], e[1], e[2], e[3]); err != nil {
			t.Fatalf("insert entity: %v", err)
		}
	}
	for _, tbl := range []string{"ItemSparse", "SpellName", "QuestV2", "Creature", "GameObjects"} {
		if _, err := pool.Exec(ctx, `INSERT INTO public.pg_diff_table(origin_key,snapshot_id,table_name,status,both_rows,only_live,only_era,changed,id_column_live,id_column_era,live_rows,era_rows,live_column_names_json,era_column_names_json,only_live_columns,only_era_columns,duplicate_ids_live,duplicate_ids_era) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,0,0)`,
			origin, snapshotID, tbl, "shared", 1, 1, 0, 1, "ID", "ID", 2, 1, `["ID"]`, `["ID"]`, 0, 0); err != nil {
			t.Fatalf("insert table: %v", err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO public.pg_diff_field_status(origin_key,snapshot_id,kind,field,status,"count") VALUES ($1,$2,'item','name','changed',1)`, origin, snapshotID); err != nil {
		t.Fatalf("insert field: %v", err)
	}
	return origin
}

func setupEnv(t *testing.T) (string, string) {
	t.Helper()
	art := writeFixtureArtifact(t)
	t.Setenv("NOTTHOTT_DIFF_DB", art)
	t.Setenv("NOTTHOTT_DIFF_PATH", "")
	t.Setenv("NOTTHOTT_RELEASE_INDEX", "")
	t.Setenv("NOTTHOTT_DIFF_POLICY", "live_vs_era")

	iconDir := t.TempDir()
	// Only icon 135016 has a sidecar PNG on disk (dummy bytes in temp dir, never committed).
	if err := os.WriteFile(filepath.Join(iconDir, "135016.png"), []byte("fake-png"), 0o644); err != nil {
		t.Fatal(err)
	}
	SetIconDir(iconDir)
	t.Cleanup(func() { SetIconDir(DefaultIconDir) })
	return art, iconDir
}

func newTestRouter(q Querier) http.Handler {
	mw := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := WithQuerier(r.Context(), q)
			if testDiffPool != nil {
				ctx = platform.WithPool(ctx, testDiffPool)
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
	return platform.NewRouterWithPinger(nil, mw, Routes())
}

func sampleQuerier() fakeQuerier {
	q := 2
	return fakeQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 869579},
		byKey: map[string]map[string]EntityMeta{
			"item": {
				"7066":  {Name: "Exotic Silk Dress", IconID: 135016, Quality: &q},
				"10037": {Name: "DEPRECATED", IconID: 133763}, // icon PNG absent from sidecar -> placeholder
				"40":    {Name: "Recruit's Boots"},
				"43":    {Name: "Squire's Boots"},
			},
			"spell": {
				"87":  {Name: "Windwalk"},
				"424": {Name: "Earthquake"},
				"45":  {Name: "War Stomp"},
			},
			"quest": {
				"3382": {Name: "A Crew Under Fire"},
				// 82027 intentionally has no served-DB name -> honest gap text.
			},
			"npc": {
				"2671": {Name: "Mechanical Squirrel"},
			},
		},
	}
}

func get(t *testing.T, h http.Handler, target string) (*httptest.ResponseRecorder, *goquery.Document) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(rec.Body.String()))
	if err != nil {
		t.Fatalf("parse html: %v", err)
	}
	return rec, doc
}

func TestRoutesExportsWhatsNew(t *testing.T) {
	rs := Routes()
	if len(rs) != 1 || rs[0].Pattern != "/whats-new" || rs[0].Method != http.MethodGet {
		t.Fatalf("unexpected routes: %+v", rs)
	}
}

func TestWhatsNewPageRendersCountsLinksAndHonestEmpty(t *testing.T) {
	setupEnv(t)
	h := newTestRouter(sampleQuerier())
	rec, doc := get(t, h, "/whats-new")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String()[:300])
	}
	// Summary table carries the same SQL-verifiable counts the old KPI cards
	// showed for items, now for every held kind, in data-cell-count attributes.
	wantSummary := map[string]map[string]string{
		"item":   {"only_live": "2", "only_era": "1", "changed": "2"},
		"spell":  {"only_live": "2", "only_era": "1", "changed": "1"},
		"quest":  {"only_live": "2", "only_era": "0", "changed": "0"},
		"npc":    {"only_live": "1", "only_era": "0", "changed": "0"},
		"object": {"only_live": "0", "only_era": "1", "changed": "0"},
	}
	rowsSeen := 0
	doc.Find(`[data-coverage-kind]`).Each(func(_ int, tr *goquery.Selection) {
		kind := tr.AttrOr("data-coverage-kind", "")
		want, ok := wantSummary[kind]
		if !ok {
			t.Errorf("unexpected summary row kind %q", kind)
			return
		}
		rowsSeen++
		for verdict, cnt := range want {
			td := tr.Find(`td[data-cell-verdict="` + verdict + `"]`)
			if td.Length() != 1 {
				t.Errorf("summary row %s missing data-cell-verdict=%s cell", kind, verdict)
				continue
			}
			if got := td.AttrOr("data-cell-count", ""); got != cnt {
				t.Errorf("summary %s/%s data-cell-count = %q, want %s", kind, verdict, got, cnt)
			}
		}
	})
	if rowsSeen != len(wantSummary) {
		t.Errorf("summary table rendered %d kind rows, want %d", rowsSeen, len(wantSummary))
	}
	// [Name] bracket record links.
	foundBracket := false
	doc.Find(`a[href="/items/7066"]`).Each(func(_ int, s *goquery.Selection) {
		if strings.TrimSpace(s.Text()) == "[Exotic Silk Dress]" {
			foundBracket = true
		}
	})
	if !foundBracket {
		t.Errorf("expected [Exotic Silk Dress] bracket link to /items/7066")
	}
	// Quest title resolution uses quest Name from EntityMeta.
	if doc.Find(`a[href="/quests/3382"]`).Text() != "[A Crew Under Fire]" {
		t.Errorf("expected quest bracket link [A Crew Under Fire], got %q", doc.Find(`a[href="/quests/3382"]`).Text())
	}
	// Unnamed diff row renders honest gap text and never an invented [Name] link to /quests/82027.
	if doc.Find(`a[href="/quests/82027"]`).Length() != 0 {
		t.Errorf("unnamed quest must not link as a bracketed record name")
	}
	if !strings.Contains(doc.Find(`[data-section="new"][data-kind="quest"]`).Text(), "Unnamed record") {
		t.Errorf("missing honest unnamed-record text")
	}
	if strings.Contains(doc.Find(`[data-section="new"]`).Text(), "name not held") {
		t.Errorf("raw served-DB gap phrase must not render")
	}
	if strings.Contains(rec.Body.String(), "DEPRECATED") {
		t.Errorf("raw DEPRECATED token must never render on the page")
	}
	if got := doc.Find(`a[href="/items/10037"]`).Text(); got != "[Deprecated item (no clean name)]" {
		t.Errorf("deprecated item link text = %q, want [Deprecated item (no clean name)]", got)
	}
	// Changed rows also resolve names (not just the first-cached New finds batch).
	if doc.Find(`[data-section="changed"][data-kind="item"] a[href="/items/40"]`).Text() != "[Recruit's Boots]" {
		t.Errorf("expected changed item bracket link [Recruit's Boots], got %q", doc.Find(`[data-section="changed"][data-kind="item"] a[href="/items/40"]`).Text())
	}
	// Changed deep-dive links to /diff?kind=item&id=40.
	if doc.Find(`a.wn-diff-link[href="/diff?kind=item&id=40"]`).Length() != 1 {
		t.Errorf("expected changed deep-dive link /diff?kind=item&id=40")
	}
	// Icon image vs placeholder.
	imgWrap := doc.Find(`[data-section="new"][data-kind="item"] [data-icon-state="image"]`)
	if imgWrap.Length() != 1 || imgWrap.Find("img").Length() != 1 {
		t.Errorf("expected 1 sidecar-backed image icon, got %d", imgWrap.Length())
	}
	if doc.Find(`[data-section="new"][data-kind="item"] [data-icon-state="placeholder"]`).Length() == 0 {
		t.Errorf("expected honest placeholder for missing sidecar PNG")
	}
	// Honest empties for 0-changed kinds (quest, npc, object).
	for _, kind := range []string{"quest", "npc", "object"} {
		if doc.Find(`[data-section="changed"][data-kind="`+kind+`"] [data-empty-kind="`+kind+`"]`).Length() != 1 {
			t.Errorf("expected honest empty for changed kind %s", kind)
		}
	}
	// Provenance drawers are closed and never nested (Method M / JS-off contract).
	if doc.Find(`details[open]`).Length() != 0 {
		t.Errorf("all details must be closed by default")
	}
	if doc.Find(`details details`).Length() != 0 {
		t.Errorf("no nested details allowed")
	}
	// Coverage kind labels have no raw underscores.
	doc.Find(`[data-coverage-kind] td:first-child`).Each(func(_ int, s *goquery.Selection) {
		if strings.Contains(s.Text(), "_") {
			t.Errorf("snake_case label in kind cell: %q", s.Text())
		}
	})
	if doc.Find(`[data-whats-new]`).AttrOr("data-all-counts-match", "") != "true" {
		t.Errorf("expected all_counts_match=true")
	}
}

// TestWhatsNewPlainCopyNoJargonAndCleanNames pins the fresh-eyes P0-6/P1-28
// fixes: a plain-English lead sentence, legend wording, clean placeholder names
// (never raw DEPRECATED / "(name not held in served DB)"), no internal jargon
// outside <details>, plain drawer copy, and readable collapsed Changed rows.
func TestWhatsNewPlainCopyNoJargonAndCleanNames(t *testing.T) {
	setupEnv(t)
	h := newTestRouter(sampleQuerier())
	rec, doc := get(t, h, "/whats-new")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	if doc.Find("nav.site-nav").Length() != 1 || doc.Find("footer").Length() < 1 {
		t.Fatalf("whats-new shell chrome missing nav.site-nav or footer")
	}
	outClone := goquery.CloneDocument(doc)
	outClone.Find("details, script, style, nav.site-nav, footer").Remove()
	out := strings.Join(strings.Fields(outClone.Find("body").First().Text()), " ")

	for _, want := range []string{
		"This compares the game data tables between Forever and Classic Era",
		"it is not a gameplay patch-notes list",
		"New in Forever = in Forever's tables but not Classic Era's",
		"Changed = same ID with different values",
		"Only in Classic Era = in Classic Era's tables but not Forever's",
		"Deprecated item (no clean name)",
		"Unnamed record",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("outside-details text missing %q", want)
		}
	}
	for _, banned := range []string{"DEPRECATED", "name not held", "held", "1.60.", "SQL-verifiable", "not a held layer", "field deltas", "entity"} {
		if strings.Contains(out, banned) {
			t.Errorf("outside-details text contains banned jargon %q", banned)
		}
	}
	if n := len(strings.Fields(out)); n > 420 {
		t.Errorf("outside-details words = %d, want <= 420", n)
	}

	// Deprecated rows keep their exact href, with clean link text.
	dep := doc.Find(`a[href="/items/10037"]`)
	if dep.Length() != 1 {
		t.Fatalf("deprecated item link count = %d, want 1", dep.Length())
	}
	if got := strings.TrimSpace(dep.Text()); got != "[Deprecated item (no clean name)]" {
		t.Errorf("deprecated item link text = %q", got)
	}
	// Unnamed rows keep the Diff row link and show "Unnamed record" (no raw gap phrase).
	if doc.Find(`a[href="/diff?kind=quest&id=82027"]`).Length() != 1 {
		t.Errorf("unnamed quest Diff row link missing")
	}
	if q := doc.Find(`[data-section="new"][data-kind="quest"]`).Text(); !strings.Contains(q, "Unnamed record") || strings.Contains(q, "name not held") {
		t.Errorf("quest section unnamed copy = %q", q)
	}
	// Summary table headers stay unchanged.
	var headers []string
	doc.Find(".wn-summary-table thead th").Each(func(_ int, s *goquery.Selection) {
		headers = append(headers, strings.TrimSpace(s.Text()))
	})
	if strings.Join(headers, "|") != "Kind|New in Forever|Changed vs Classic Era|Only in Classic Era tables" {
		t.Errorf("summary headers = %v", headers)
	}
	// Plain drawer body copy replaces SQL jargon.
	for _, want := range []string{
		"Compare numbers between specific game builds in the diff browser.",
		"publish editorial buff/nerf rankings",
		"before-and-after values in the diff browser",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("drawer copy missing %q", want)
		}
	}
	// Collapsed Changed summaries get readable color + border styling.
	if !strings.Contains(body, "wn-changed-details") || !strings.Contains(body, "#e5e7eb") {
		t.Errorf("collapsed Changed summary contrast styling missing")
	}
	// Diff links intact: the exact /diff href sequence (summary kind links +
	// new/changed kind links + row diff links + changelog/buff links).
	wantDiffHrefs := []string{
		// S8 B KPI strip links first: /diff?kind=<kind> for each held kind.
		"/diff?kind=item", "/diff?kind=spell", "/diff?kind=quest", "/diff?kind=npc", "/diff?kind=object",
		// New finds column (left of pair-grid).
		"/diff?kind=item&verdict=only_live", "/diff?kind=spell&verdict=only_live", "/diff?kind=quest&verdict=only_live", "/diff?kind=quest&id=82027", "/diff?kind=npc&verdict=only_live", "/diff?kind=object&verdict=only_live",
		// Changed column (right of pair-grid).
		"/diff?kind=item&verdict=changed", "/diff?kind=item&id=40", "/diff?kind=item&id=43", "/diff?kind=spell&verdict=changed", "/diff?kind=spell&id=45", "/diff?kind=quest&verdict=changed", "/diff?kind=npc&verdict=changed", "/diff?kind=object&verdict=changed",
		// Kind coverage table (full width below the pair grid).
		"/diff?kind=item", "/diff?kind=spell", "/diff?kind=quest", "/diff?kind=npc", "/diff?kind=object",
		// Bottom drawers.
		"/diff?mode=build", "/diff", "/diff?kind=spell&verdict=changed",
	}
	var gotDiffHrefs []string
	doc.Find(`main a[href^="/diff"]`).Each(func(_ int, s *goquery.Selection) {
		h, _ := s.Attr("href")
		gotDiffHrefs = append(gotDiffHrefs, h)
	})
	if strings.Join(gotDiffHrefs, "\n") != strings.Join(wantDiffHrefs, "\n") {
		t.Errorf("/diff href sequence mismatch:\n got %v\nwant %v", gotDiffHrefs, wantDiffHrefs)
	}
}

func TestWhatsNewKindFilterAndErrors(t *testing.T) {
	setupEnv(t)
	h := newTestRouter(sampleQuerier())

	rec, doc := get(t, h, "/whats-new?kind=spell")
	if rec.Code != http.StatusOK {
		t.Fatalf("filter status = %d", rec.Code)
	}
	if doc.Find(`[data-section="new"]`).Length() != 1 || doc.Find(`[data-section="new"][data-kind="spell"]`).Length() != 1 {
		t.Errorf("kind filter did not restrict New finds to spell")
	}
	if doc.Find(`[data-coverage-kind]`).Length() != 5 {
		t.Errorf("coverage table must remain all-kinds when filtered")
	}

	if code, _ := get(t, h, "/whats-new?kind=bogus"); code.Code != http.StatusBadRequest {
		t.Errorf("invalid kind status = %d, want 400", code.Code)
	}

	// Detached artifact -> 503 honest state page.
	t.Setenv("NOTTHOTT_DIFF_DB", "")
	t.Setenv("NOTTHOTT_DIFF_PATH", "")
	if code, _ := get(t, h, "/whats-new"); code.Code != http.StatusServiceUnavailable {
		t.Errorf("unattached diff status = %d, want 503", code.Code)
	}
}
