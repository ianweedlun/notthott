package diff

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/gatekit"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/semtest"
	"github.com/jackc/pgx/v5/pgxpool"
)

type metaQuerier struct {
	meta oracle2.BuildMeta
}

func (m metaQuerier) QueryBuildMeta(context.Context) (oracle2.BuildMeta, error) {
	return m.meta, nil
}

// writeDiffArtifact builds a synthetic diff artifact (schema v1) mirroring the
// Python test fixture: every verdict class, one-side fields, a skipped table,
// and five kinds. Values are hashes only, never client values.
const testDiffArtifactSQLitePath = "/home/ian/notthott-data/diff-forever-1601-71619-vs-era-1159.sqlite"

func testDiffPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DIFF_STORE_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("DIFF_STORE_TEST_PG_DSN not set")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("open DIFF_STORE_TEST_PG_DSN pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// writeDiffArtifact builds a synthetic diff fixture (schema v1) in the
// isolated test PG (DIFF_STORE_TEST_PG_DSN) mirroring the Python test
// fixture: every verdict class, one-side fields, a skipped table, and five
// kinds. Values are hashes only, never client values. It returns the unique
// test origin_key to place in NOTTHOTT_DIFF_DB.
func writeDiffArtifact(t *testing.T, liveVersion string) string {
	t.Helper()
	pool := testDiffPool(t)
	ctx := context.Background()
	origin := fmt.Sprintf("test-diff-%d", time.Now().UnixNano())
	meta := map[string]string{
		"diff.kinds":                       `["item","npc","object","quest","spell"]`,
		"diff.schema_version":              "1",
		"diff.tool_version":                "diff-v0-1",
		"live._meta.product":               "wowf",
		"live._meta.build_version":         liveVersion,
		"live._meta.build_key":             "8974db196b2e67b4609f41ce1a88f552",
		"live._meta.dbcache_status":        "applied",
		"live._meta.exported_at":           "2026-12-22T01:34:11Z",
		"live._meta.source":                "cdn",
		"live.file_name":                   "wowf-" + liveVersion + ".sqlite",
		"live._meta.defs_wowdbdefs_commit": "3a7954cfb8ee4f1132c83cd1859753294ee8964b",
		"era._meta.product":                "wow_classic_era",
		"era._meta.build_version":          "1.15.9.71313",
		"era._meta.build_key":              "e9ece7b81caa1e36953fda756d341de7",
		"era._meta.dbcache_status":         "missing",
		"era._meta.exported_at":            "2026-12-22T19:19:18Z",
		"era._meta.source":                 "cdn",
		"era.file_name":                    "classicera-1.15.9.71313.sqlite",
		"era._meta.defs_wowdbdefs_commit":  "8121761b42268d411e6bc2a3c9294e0c93c609e3",
	}
	var snapshotID int64
	if _, err := pool.Exec(ctx, `INSERT INTO public.source_registry(origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes) VALUES ($1, 'test', 'test diff fixture', 'test', 'test', '', 'community_designed', '') ON CONFLICT (origin_key) DO NOTHING`, origin); err != nil {
		t.Fatalf("insert test source_registry: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO public.source_snapshots (origin_key, source_commit, client_build, file_path, file_sha256, parser_version, row_count) VALUES ($1, '', '', $2, $3, 'test', 0) RETURNING snapshot_id`, origin, "/tmp/diff-forever-1601-vs-era-1159.sqlite", "testsha-"+origin).Scan(&snapshotID); err != nil {
		t.Fatalf("insert test source_snapshots: %v", err)
	}
	dsn := os.Getenv("DIFF_STORE_TEST_PG_DSN")
	t.Cleanup(func() {
		cp, err := pgxpool.New(context.Background(), dsn)
		if err != nil {
			return
		}
		defer cp.Close()
		_, _ = cp.Exec(context.Background(), `DELETE FROM public.entities WHERE (kind = 'item' AND id = '40') OR (kind = 'object' AND id = '557')`)
		_, _ = cp.Exec(context.Background(), `DELETE FROM public.source_snapshots WHERE snapshot_id = $1`, snapshotID)
		_, _ = cp.Exec(context.Background(), `DELETE FROM public.source_registry WHERE origin_key = $1`, origin)
	})
	for k, v := range meta {
		if _, err := pool.Exec(ctx, `INSERT INTO public.pg_diff_meta(origin_key, snapshot_id, meta_key, meta_value) VALUES ($1, $2, $3, $4)`, origin, snapshotID, k, v); err != nil {
			t.Fatalf("insert meta %s: %v", k, err)
		}
	}
	exec := func(q string, args ...any) {
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatalf("exec %q: %v", q, err)
		}
	}
	// Seed the two era-only item/object records the fixture expects to link
	// (best-effort: if the canonical entities table is absent the handler's
	// no-store fallback applies instead).
	_, _ = pool.Exec(ctx, `INSERT INTO public.entities(kind, id) VALUES ('item', '40'), ('object', '557') ON CONFLICT DO NOTHING`)
	summary := [][3]any{
		{"item", "changed", 1}, {"item", "only_era", 1}, {"item", "only_live", 1}, {"item", "unchanged", 1},
		{"npc", "only_live", 1}, {"npc", "unchanged", 1},
		{"object", "only_era", 1}, {"object", "only_live", 1}, {"object", "unchanged", 1},
		{"quest", "changed", 1}, {"quest", "only_live", 1}, {"quest", "unchanged", 1},
		{"spell", "changed", 1}, {"spell", "only_era", 1}, {"spell", "only_live", 1},
	}
	for _, r := range summary {
		exec(`INSERT INTO public.pg_diff_kind_summary(origin_key, snapshot_id, kind, verdict, "count") VALUES ($1, $2, $3, $4, $5)`, origin, snapshotID, r[0], r[1], r[2])
	}
	entities := [][4]string{
		{"item", "18", "changed", `{"name":true}`},
		{"item", "25", "unchanged", `{}`},
		{"item", "30", "only_live", `{}`},
		{"item", "40", "only_era", `{}`},
		{"npc", "111", "unchanged", `{}`},
		{"npc", "112", "only_live", `{}`},
		{"object", "555", "unchanged", `{}`},
		{"object", "556", "only_live", `{}`},
		{"object", "557", "only_era", `{}`},
		{"quest", "9001", "unchanged", `{}`},
		{"quest", "9002", "changed", `{"title":true}`},
		{"quest", "9003", "only_live", `{}`},
		{"spell", "1", "changed", `{"rank":true}`},
		{"spell", "2", "only_live", `{}`},
		{"spell", "3", "only_era", `{}`},
	}
	for _, e := range entities {
		exec(`INSERT INTO public.pg_diff_entity(origin_key, snapshot_id, kind, entity_id, verdict, changed_fields_json) VALUES ($1, $2, $3, $4, $5, $6)`, origin, snapshotID, e[0], e[1], e[2], e[3])
	}
	type trow struct {
		name, status      string
		both, live, era   any
		changed, ol, oe   any
		idLive, idEra     any
		liveCols, eraCols string
		olCols, oeCols    any
	}
	trows := []trow{
		{"ItemSparse", "shared", 3, 3, 3, 2, 1, 1, "ID", "ID", `["ID","Display_lang","OverallQualityID","ItemLevel","RequiredLevel"]`, `["ID","Display_lang","OverallQualityID","ItemLevel","RequiredLevel"]`, 0, 0},
		{"Item", "shared", 3, 3, 3, 2, 1, 1, "ID", "ID", `["ID","ClassID","SubclassID"]`, `["ID","ClassID","SubclassID"]`, 0, 0},
		{"SpellName", "shared", 2, 2, 2, 1, 0, 0, "ID", "ID", `["ID","Name_lang"]`, `["ID","Name_lang"]`, 0, 0},
		{"Spell", "shared", 2, 2, 2, 1, 0, 0, "ID", "ID", `["ID","NameSubtext_lang"]`, `["ID"]`, 1, 0},
		{"SpellLevels", "shared", 2, 2, 2, 1, 0, 0, "SpellID", "SpellID", `["SpellID","BaseLevel","SpellLevel"]`, `["SpellID","BaseLevel","SpellLevel"]`, 0, 0},
		{"QuestV2", "shared", 3, 3, 2, 1, 1, 1, "ID", "ID", `["ID","Title_lang","Level","ZoneID","Objectives_lang"]`, `["ID","Title_lang","Level","ZoneID","Objectives_lang"]`, 0, 0},
		{"Creature", "shared", 2, 2, 1, 1, 0, 1, "ID", "ID", `["ID","Name_lang","MaxLevel","MinLevel"]`, `["ID","Name_lang","MaxLevel"]`, 1, 0},
		{"GameObjects", "shared", 3, 2, 1, 2, 0, 1, "ID", "ID", `["ID","Name_lang","TypeID"]`, `["ID","Name_lang","TypeID"]`, 0, 0},
		{"BroadcastText", "shared", nil, nil, nil, nil, nil, nil, nil, nil, `[]`, `[]`, 0, 0},
		{"LiveOnlyTable", "live_only", 0, 2, 0, 0, nil, nil, "ID", nil, `["ID"]`, `[]`, 0, 0},
		{"EraOnlyTable", "era_only", 0, 0, 2, 0, nil, nil, nil, "ID", `[]`, `["ID"]`, 0, 0},
	}
	for _, r := range trows {
		exec(`INSERT INTO public.pg_diff_table(origin_key,snapshot_id,table_name,status,both_rows,only_live,only_era,changed,id_column_live,id_column_era,live_rows,era_rows,live_column_names_json,era_column_names_json,only_live_columns,only_era_columns,duplicate_ids_live,duplicate_ids_era) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,0,0)`,
			origin, snapshotID, r.name, r.status, r.both, r.ol, r.oe, r.changed, r.idLive, r.idEra, r.live, r.era, r.liveCols, r.eraCols, r.olCols, r.oeCols)
	}
	fields := [][4]any{
		{"item", "name", "changed", 1}, {"item", "name", "only-live", 1}, {"item", "name", "only-era", 1},
		{"npc", "level_min", "only-live", 1}, {"npc", "level_max", "changed", 0},
	}
	for _, f := range fields {
		exec(`INSERT INTO public.pg_diff_field_status(origin_key,snapshot_id,kind,field,status,"count") VALUES ($1,$2,$3,$4,$5,$6)`, origin, snapshotID, f[0], f[1], f[2], f[3])
	}
	return origin
}

func newDiffRouter(t *testing.T, servedBuild string) http.Handler {
	t.Helper()
	q := metaQuerier{meta: oracle2.BuildMeta{TargetBuild: servedBuild, StatementCount: 348239}}
	return newDiffRouterWithQuerier(t, q)
}

func newDiffRouterWithQuerier(t *testing.T, q Querier) http.Handler {
	t.Helper()
	var pool *pgxpool.Pool
	if dsn := os.Getenv("DIFF_STORE_TEST_PG_DSN"); dsn != "" {
		p, err := pgxpool.New(context.Background(), dsn)
		if err != nil {
			t.Fatalf("open DIFF_STORE_TEST_PG_DSN pool: %v", err)
		}
		pool = p
		t.Cleanup(pool.Close)
	}
	mw := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := WithQuerier(r.Context(), q)
			if pool != nil {
				ctx = platform.WithPool(ctx, pool)
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
	return platform.NewRouterWithPinger(nil, mw, Routes())
}

func do(t *testing.T, h http.Handler, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// setDiffEnv points the surface at a fresh synthetic artifact and disables the
// held release index so the policy comes from NOTTHOTT_DIFF_POLICY only.
func setDiffEnv(t *testing.T, diffPath, policy string) {
	t.Helper()
	t.Setenv("NOTTHOTT_DIFF_DB", diffPath)
	t.Setenv("NOTTHOTT_RELEASE_INDEX", "")
	t.Setenv("NOTTHOTT_DIFF_POLICY", policy)
}

var rawClientValues = []string{
	"Worn Shortsword", "Test Sword", "Era Only Item", "Live Only Item",
	"Word of Recall", "A test quest", "Test NPC", "Test Object",
}

func TestDiffPageSemanticAndDensity(t *testing.T) {
	path := writeDiffArtifact(t, "1.60.1.71542")
	setDiffEnv(t, path, "live_vs_era")
	h := newDiffRouter(t, "1.60.1.71542")

	rec := do(t, h, http.MethodGet, "/diff")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /diff status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	// Shell + heading + both pins from diff_meta (never typed).
	if got := strings.TrimSpace(doc.Find("h1").Text()); got != "Diff" {
		t.Errorf("h1 = %q, want Diff", got)
	}
	semtest.AssertRawContainsAll(t, body,
		"<!doctype html>",
		`<nav`,
		"Live 1.60.1.71542 (wowf, hotfixes applied)",
		"Classic Era 1.15.9.71313 (wow_classic_era, build-only)",
		"Different product/branch",
		"not a like-for-like build delta",
		"Kind summary",
		"Field-change breakdown",
		"Table census",
		"BroadcastText", // skipped table is named
		"New in Forever",
		"Only in Era",
		"not compared — column absent on both sides",
		"live-side only",
	)

	// House bfilters form (GET, JS-off): kind + verdict selects wired to real values.
	form := doc.Find(`form.bfilters[method="get"][action="/diff"]`)
	if form.Length() != 1 {
		t.Fatalf("diff page must carry form.bfilters[action=/diff], got %d", form.Length())
	}
	if form.Find(`select[name="kind"] option[value="item"]`).Length() != 1 {
		t.Errorf("bfilters missing kind=item option")
	}
	if form.Find(`select[name="verdict"] option[value="only_live"]`).Length() != 1 {
		t.Errorf("bfilters missing verdict=only_live option")
	}
	if form.Find(`select[name="verdict"] option[value="changed"]`).Length() != 1 {
		t.Errorf("bfilters missing verdict=changed option")
	}

	// Summary counts equal the artifact SQL exactly.
	pgpool := testDiffPool(t)
	db := pgpool
	gotSummary := map[string][]string{}
	doc.Find("table").First().Find("tbody tr").Each(func(_ int, row *goquery.Selection) {
		// The summary renders the plural house label ("Items"); the artifact
		// keys are singular ("item"). Normalize the display label to the key so
		// the count comparison is against the artifact, not the label.
		kind := summaryKindKey(strings.ToLower(strings.TrimSpace(row.Find("td").Eq(0).Text())))
		var nums []string
		row.Find("td.num").Each(func(_ int, td *goquery.Selection) {
			nums = append(nums, strings.TrimSpace(td.Text()))
		})
		gotSummary[kind] = nums
	})
	for _, kind := range []string{"item", "npc", "object", "quest", "spell"} {
		want := []int64{}
		for _, verdict := range []string{"only_live", "only_era", "changed", "unchanged"} {
			var n int64
			if err := db.QueryRow(context.Background(), `SELECT COALESCE((SELECT "count" FROM public.pg_diff_kind_summary WHERE origin_key=$1 AND kind=$2 AND verdict=$3),0)`, path, kind, verdict).Scan(&n); err != nil {
				t.Fatal(err)
			}
			want = append(want, n)
		}
		var total int64
		if err := db.QueryRow(context.Background(), `SELECT count(*) FROM public.pg_diff_entity WHERE origin_key = $1 AND kind = $2`, path, kind).Scan(&total); err != nil {
			t.Fatal(err)
		}
		want = append(want, total)
		got, ok := gotSummary[kind]
		if !ok {
			t.Errorf("summary table missing kind %q", kind)
			continue
		}
		if len(got) != len(want) {
			t.Errorf("summary row %s has %d numeric cells, want %d", kind, len(got), len(want))
			continue
		}
		for i := range want {
			if got[i] != renderInt(want[i]) {
				t.Errorf("summary %s col %d = %q, artifact SQL = %q", kind, i, got[i], renderInt(want[i]))
			}
		}
	}

	// Section view: all five kinds with links to kind views and record pages.
	for _, kind := range oracle2.DiffKinds {
		if doc.Find(`a[href="/diff?kind=`+kind+`"]`).Length() == 0 {
			t.Errorf("diff page missing section/kind link /diff?kind=%s", kind)
		}
	}
	for _, href := range []string{"/items/30", "/items/40", "/spells/2", "/npcs/111", "/objects/555", "/quests/9002"} {
		if doc.Find(`a[href="`+href+`"]`).Length() == 0 {
			t.Errorf("diff page missing record link %s", href)
		}
	}

	// Provenance pins from the artifact.
	for _, pin := range []string{
		"8974db196b2e67b4609f41ce1a88f552",
		"e9ece7b81caa1e36953fda756d341de7",
		"3a7954cfb8ee4f1132c83cd1859753294ee8964b",
		"diff-v0-1",
		"diff-forever-1601-vs-era-1159",
	} {
		if strings.Contains(body, pin) {
			t.Errorf("diff page leaked provenance pin %q", pin)
		}
	}
	if strings.Contains(doc.Find("main").Text(), "live_vs_era") {
		t.Errorf("diff page visible main text leaked mode token live_vs_era")
	}
	// The artifact stores hashes only: no raw client values may leak.
	for _, v := range rawClientValues {
		if strings.Contains(body, v) {
			t.Errorf("diff page leaked raw client value %q", v)
		}
	}

	// JS-off: the main content needs no script.
	if doc.Find("main script").Length() != 0 {
		t.Errorf("diff main contains a <script>; page must be JS-off complete")
	}

	// Density: /diff is the all-tiers index shape; measured reading is well
	// under the 800-word house cap on the Go head (closed details hold the
	// field breakdown, per-kind rows, census and provenance).
	counts := semtest.MeasureHTML(body)
	t.Logf("density /diff: %+v", counts)
	if err := semtest.CheckBudget(counts, 800, 0); err != nil {
		t.Errorf("density budget failed for /diff: %v (counts=%+v)", err, counts)
	}

	// Kind view density + content.
	krec := do(t, h, http.MethodGet, "/diff/item")
	if krec.Code != http.StatusOK {
		t.Fatalf("GET /diff/item status = %d, want 200", krec.Code)
	}
	kcounts := semtest.MeasureHTML(krec.Body.String())
	t.Logf("density /diff/item: %+v", kcounts)
	if err := semtest.CheckBudget(kcounts, 800, 0); err != nil {
		t.Errorf("density budget failed for /diff/item: %v (counts=%+v)", err, kcounts)
	}
}

// summaryKindKey maps a rendered summary label back to the artifact key. The
// house UI labels kinds in the plural ("Items"); the diff artifact keys them
// singular ("item"), so the label must not be mistaken for a different kind.
var summaryKindLabels = map[string]string{
	"items":   "item",
	"spells":  "spell",
	"quests":  "quest",
	"npcs":    "npc",
	"objects": "object",
}

func summaryKindKey(label string) string {
	if k, ok := summaryKindLabels[label]; ok {
		return k
	}
	return label
}

func renderInt(n int64) string {
	s := strings.TrimSpace(strings.ReplaceAll(strings.TrimSpace(formatInt(n)), "\u00a0", ""))
	return s
}

func formatInt(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	digits := []byte{}
	if n == 0 {
		return "0"
	}
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	var out []byte
	rem := len(digits) % 3
	if rem > 0 {
		out = append(out, digits[:rem]...)
	}
	for i := rem; i < len(digits); i += 3 {
		if len(out) > 0 {
			out = append(out, ',')
		}
		out = append(out, digits[i:i+3]...)
	}
	return string(out)
}

func TestDiffKindFiltersAndErrors(t *testing.T) {
	path := writeDiffArtifact(t, "1.60.1.71542")
	setDiffEnv(t, path, "live_vs_era")
	h := newDiffRouter(t, "1.60.1.71542")

	// kind filter via query, verdict narrows rows.
	rec := do(t, h, http.MethodGet, "/diff?kind=item&verdict=only_live")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /diff?kind=item&verdict=only_live status = %d", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)
	if !strings.Contains(body, "Items records") {
		t.Errorf("kind view missing 'Items records' heading")
	}
	if doc.Find(`a[href="/items/30"]`).Length() == 0 {
		t.Errorf("only_live item 30 link missing")
	}
	if doc.Find(`a[href="/items/18"]`).Length() != 0 {
		t.Errorf("changed item 18 must not appear under only_live")
	}

	rec = do(t, h, http.MethodGet, "/diff?kind=item&verdict=changed")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET changed status = %d", rec.Code)
	}
	cdoc := semtest.ParseHTML(t, rec.Body.String())
	if cdoc.Find(`a[href="/items/18"]`).Length() == 0 {
		t.Errorf("changed item 18 link missing")
	}
	if cdoc.Find(`a[href="/items/30"]`).Length() != 0 {
		t.Errorf("only_live item 30 must not appear under changed")
	}

	// Path form /diff/{kind} answers the same kind view.
	prec := do(t, h, http.MethodGet, "/diff/npc")
	if prec.Code != http.StatusOK {
		t.Fatalf("GET /diff/npc status = %d, want 200", prec.Code)
	}
	pdoc := semtest.ParseHTML(t, prec.Body.String())
	if pdoc.Find(`a[href="/npcs/111"]`).Length() == 0 || pdoc.Find(`a[href="/npcs/112"]`).Length() == 0 {
		t.Errorf("/diff/npc missing NPC record links")
	}

	// Honest empty state for a filter with no rows (200, explicit note).
	erec := do(t, h, http.MethodGet, "/diff/npc?verdict=only_era")
	if erec.Code != http.StatusOK {
		t.Fatalf("empty filter status = %d, want 200", erec.Code)
	}
	if !strings.Contains(erec.Body.String(), "No entities compared for this kind") {
		t.Errorf("empty filter missing honest empty state note")
	}

	// Invalid inputs: 400/404 HTML with honest notes.
	cases := []struct {
		target string
		code   int
		want   string
	}{
		{"/diff?kind=widget", http.StatusBadRequest, "not a diffed kind"},
		{"/diff/widget", http.StatusBadRequest, "not a diffed kind"},
		{"/diff?verdict=bogus", http.StatusBadRequest, "not a verdict filter"},
		{"/diff?kind=item&page=abc", http.StatusBadRequest, "positive whole number"},
		{"/diff?kind=item&page=0", http.StatusBadRequest, "positive whole number"},
		{"/diff?kind=item&verdict=only_live&page=2", http.StatusNotFound, "beyond the last page"},
	}
	for _, c := range cases {
		r := do(t, h, http.MethodGet, c.target)
		if r.Code != c.code {
			t.Errorf("GET %s status = %d, want %d", c.target, r.Code, c.code)
		}
		if !strings.Contains(r.Body.String(), c.want) {
			t.Errorf("GET %s body missing %q", c.target, c.want)
		}
	}
}

func TestDiffStaleAndFreshPinBanner(t *testing.T) {
	// Artifact pinned at 71619; server serves 71542 -> stale banner names both.
	path := writeDiffArtifact(t, "1.60.1.71619")
	setDiffEnv(t, path, "live_vs_era")
	h := newDiffRouter(t, "1.60.1.71542")
	rec := do(t, h, http.MethodGet, "/diff")
	if rec.Code != http.StatusOK {
		t.Fatalf("stale GET /diff status = %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{"Stale diff pin", "1.60.1.71619", "1.60.1.71542", "does not describe the served build", "Kind summary"} {
		if !strings.Contains(body, want) {
			t.Errorf("stale /diff missing %q", want)
		}
	}

	// Fresh: artifact live pin equals served build -> no stale banner.
	fresh := writeDiffArtifact(t, "1.60.1.71542")
	setDiffEnv(t, fresh, "live_vs_era")
	h2 := newDiffRouter(t, "1.60.1.71542")
	rec2 := do(t, h2, http.MethodGet, "/diff")
	if rec2.Code != http.StatusOK {
		t.Fatalf("fresh GET /diff status = %d", rec2.Code)
	}
	if strings.Contains(rec2.Body.String(), "Stale diff pin") {
		t.Errorf("fresh diff must not show stale banner")
	}
}

func TestDiffPolicyAndAttachmentGates(t *testing.T) {
	path := writeDiffArtifact(t, "1.60.1.71542")

	// Unconfigured policy: never serves a diff.
	setDiffEnv(t, path, "")
	h := newDiffRouter(t, "1.60.1.71542")
	rec := do(t, h, http.MethodGet, "/diff")
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("unconfigured policy status = %d, want 503", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Diff publish policy is not configured") {
		t.Errorf("unconfigured policy missing honest message")
	}

	// Invalid policy.
	setDiffEnv(t, path, "bogus")
	rec = do(t, h, http.MethodGet, "/diff")
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "Unknown diff publish policy") {
		t.Errorf("invalid policy => %d body=%s", rec.Code, rec.Body.String())
	}

	// live_only does not publish a cross-product artifact.
	setDiffEnv(t, path, "live_only")
	rec = do(t, h, http.MethodGet, "/diff")
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "cross-product") {
		t.Errorf("live_only cross-product => %d body=%s", rec.Code, rec.Body.String())
	}

	// Unattached artifact path -> 503 "not configured".
	setDiffEnv(t, "", "live_vs_era")
	rec = do(t, h, http.MethodGet, "/diff")
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "Diff not configured") {
		t.Errorf("unattached diff => %d body=%s", rec.Code, rec.Body.String())
	}

	// Missing artifact file -> 503 "could not be read".
	setDiffEnv(t, filepath.Join(t.TempDir(), "missing.sqlite"), "live_vs_era")
	rec = do(t, h, http.MethodGet, "/diff")
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "could not be read") {
		t.Errorf("missing artifact => %d body=%s", rec.Code, rec.Body.String())
	}

	// Garbage file -> 503, never a partial page.
	garbage := filepath.Join(t.TempDir(), "garbage.sqlite")
	if err := os.WriteFile(garbage, []byte("not a sqlite file"), 0o644); err != nil {
		t.Fatal(err)
	}
	setDiffEnv(t, garbage, "live_vs_era")
	rec = do(t, h, http.MethodGet, "/diff")
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("garbage artifact status = %d, want 503", rec.Code)
	}
}

func TestDiffHeldArtifactSemanticParity(t *testing.T) {
	_ = testDiffPool(t)
	if _, err := os.Stat(testDiffArtifactSQLitePath); err != nil {
		t.Skip("held diff artifact not present; skipping live artifact test")
	}
	if _, err := os.Stat(oracle2.DefaultReleaseIndexPath); err != nil {
		t.Skip("held release index not present; skipping live artifact test")
	}
	// Default paths: no env overrides.
	t.Setenv("NOTTHOTT_DIFF_DB", "")
	t.Setenv("NOTTHOTT_RELEASE_INDEX", "")
	t.Setenv("NOTTHOTT_DIFF_POLICY", "")
	// ResolveDiffDBPath treats an explicitly empty env as "unattached", so
	// reattach the held artifact explicitly and use the held release index
	// (policy comes from its current release).
	t.Setenv("NOTTHOTT_DIFF_DB", testDiffArtifactSQLitePath)
	t.Setenv("NOTTHOTT_RELEASE_INDEX", oracle2.DefaultReleaseIndexPath)

	h := newDiffRouter(t, "1.60.1.71619")
	rec := do(t, h, http.MethodGet, "/diff")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /diff (held artifact) status = %d; body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)
	semtest.AssertRawContainsAll(t, body,
		"Live 1.60.1.71619 (wowf, hotfixes applied)",
		"Classic Era 1.15.9.71313 (wow_classic_era, build-only)",
		"Different product/branch",
	)
	// Artifact-kind summary parity against direct SQL on the held artifact.
	db, err := sql.Open("sqlite", "file:"+testDiffArtifactSQLitePath+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(`SELECT kind, verdict, count FROM diff_kind_summary`)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]map[string]int64{}
	for rows.Next() {
		var kind, verdict string
		var n int64
		if err := rows.Scan(&kind, &verdict, &n); err != nil {
			t.Fatal(err)
		}
		if want[kind] == nil {
			want[kind] = map[string]int64{}
		}
		want[kind][verdict] = n
	}
	rows.Close()
	seen := 0
	doc.Find("table").First().Find("tbody tr").Each(func(_ int, row *goquery.Selection) {
		kind := summaryKindKey(strings.ToLower(strings.TrimSpace(row.Find("td").Eq(0).Text())))
		w, ok := want[kind]
		if !ok {
			t.Errorf("renderer showed kind %q not in artifact summary", kind)
			return
		}
		seen++
		cols := []string{"only_live", "only_era", "changed", "unchanged"}
		row.Find("td.num").Each(func(i int, td *goquery.Selection) {
			if i >= len(cols) {
				return
			}
			got := strings.ReplaceAll(strings.TrimSpace(td.Text()), ",", "")
			if got != strconvFormat(w[cols[i]]) {
				t.Errorf("held artifact %s/%s page=%s SQL=%s", kind, cols[i], got, strconvFormat(w[cols[i]]))
			}
		})
	})
	if seen != len(want) {
		t.Errorf("held artifact summary rendered %d kinds, SQL has %d", seen, len(want))
	}
	// Density on the same held artifact: the all-kinds page must stay under the
	// universal 800-word house cap (the budget row for /diff records the live
	// reading; this is the offline regression guard).
	if counts := semtest.MeasureHTML(body); counts.Reading > 800 {
		t.Errorf("held /diff reading %d exceeds the 800-word house cap (counts=%+v)", counts.Reading, counts)
	} else {
		t.Logf("density held /diff: %+v", counts)
	}

	// Sampled per-record case: item only_live page 1 first row equals artifact SQL rowid order.
	rec = do(t, h, http.MethodGet, "/diff/item?verdict=only_live")
	if rec.Code != http.StatusOK {
		t.Fatalf("held /diff/item?verdict=only_live status = %d", rec.Code)
	}
	var firstID string
	if err := db.QueryRow(`SELECT entity_id FROM diff_entity WHERE kind='item' AND verdict='only_live' ORDER BY rowid LIMIT 1`).Scan(&firstID); err != nil {
		t.Fatal(err)
	}
	kdoc := semtest.ParseHTML(t, rec.Body.String())
	if kdoc.Find(`a[href="/items/`+firstID+`"]`).Length() == 0 {
		t.Errorf("held /diff/item?verdict=only_live missing first SQL entity %s", firstID)
	}
	kcounts := semtest.MeasureHTML(rec.Body.String())
	t.Logf("density held /diff/item: %+v", kcounts)
	if err := semtest.CheckBudget(kcounts, 800, 0); err != nil {
		t.Errorf("held /diff/item density failed: %v", err)
	}
}

func strconvFormat(n int64) string {
	return strings.ReplaceAll(strings.TrimSpace(renderInt(n)), ",", "")
}

// diffRecordRows selects the record tables (kind view or per-kind sections):
// those with Entity ID and Verdict columns.
func diffRecordRows(doc *goquery.Document) *goquery.Selection {
	tables := doc.Find("table").FilterFunction(func(_ int, s *goquery.Selection) bool {
		head := s.Find("thead").Text()
		return strings.Contains(head, "Entity ID") && strings.Contains(head, "Verdict")
	})
	return tables.Find("tbody tr")
}

func TestDiffOnlyEraIDCellsUnlinkedHermetic(t *testing.T) {
	path := writeDiffArtifact(t, "1.60.1.71542")
	setDiffEnv(t, path, "live_vs_era")
	h := newDiffRouter(t, "1.60.1.71542")

	// Spell only_era row 3 does not exist in Forever: plain ID cell, no link.
	rec := do(t, h, http.MethodGet, "/diff?kind=spell&verdict=only_era")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET spell only_era status = %d, want 200", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	if n := doc.Find(`a[href="/spells/3"]`).Length(); n != 0 {
		t.Errorf("spell only_era ID cell links to /spells/3 (%d anchors), want none", n)
	}
	if n := doc.Find(`a[href^="/spells/"]`).Length(); n != 0 {
		t.Errorf("spell only_era page has %d /spells/ record links, want 0", n)
	}
	rows := diffRecordRows(doc)
	if rows.Length() != 1 {
		t.Fatalf("spell only_era rows = %d, want 1", rows.Length())
	}
	idCell := rows.First().Find("td").Eq(0)
	if idCell.Find("a").Length() != 0 {
		t.Errorf("spell only_era ID cell is an anchor, want plain ID")
	}
	if got := strings.TrimSpace(idCell.Text()); got != "3" {
		t.Errorf("spell only_era ID cell text = %q, want 3", got)
	}

	// Item and object era-only ids still exist on the Forever site: keep links.
	irec := do(t, h, http.MethodGet, "/diff?kind=item&verdict=only_era")
	if irec.Code != http.StatusOK {
		t.Fatalf("GET item only_era status = %d, want 200", irec.Code)
	}
	idoc := semtest.ParseHTML(t, irec.Body.String())
	if n := idoc.Find(`a[href="/items/40"]`).Length(); n != 1 {
		t.Errorf("item only_era ID cell link /items/40 count = %d, want 1", n)
	}
	orec := do(t, h, http.MethodGet, "/diff?kind=object&verdict=only_era")
	if orec.Code != http.StatusOK {
		t.Fatalf("GET object only_era status = %d, want 200", orec.Code)
	}
	odoc := semtest.ParseHTML(t, orec.Body.String())
	if n := odoc.Find(`a[href="/objects/557"]`).Length(); n != 1 {
		t.Errorf("object only_era ID cell link /objects/557 count = %d, want 1", n)
	}

	// All-kinds section view applies the same rule to its per-kind rows.
	arec := do(t, h, http.MethodGet, "/diff")
	if arec.Code != http.StatusOK {
		t.Fatalf("GET /diff status = %d, want 200", arec.Code)
	}
	adoc := semtest.ParseHTML(t, arec.Body.String())
	if n := adoc.Find(`a[href="/spells/3"]`).Length(); n != 0 {
		t.Errorf("/diff section view still links spell only_era row to /spells/3 (%d)", n)
	}
	if n := adoc.Find(`a[href="/items/40"]`).Length(); n != 1 {
		t.Errorf("/diff section view item only_era link /items/40 count = %d, want 1", n)
	}
	if n := adoc.Find(`a[href="/objects/557"]`).Length(); n != 1 {
		t.Errorf("/diff section view object only_era link /objects/557 count = %d, want 1", n)
	}
}

type metaQuerierWithExists struct {
	meta   metaQuerier
	exists map[string]bool
	calls  []string
}

func (m *metaQuerierWithExists) QueryBuildMeta(ctx context.Context) (oracle2.BuildMeta, error) {
	return m.meta.QueryBuildMeta(ctx)
}

func (m *metaQuerierWithExists) QueryEntityExists(_ context.Context, kind, entityID string) (bool, error) {
	key := kind + ":" + entityID
	m.calls = append(m.calls, key)
	return m.exists[key], nil
}

func TestDiffOnlyEraRecordLinkUsesServedStoreHermetic(t *testing.T) {
	path := writeDiffArtifact(t, "1.60.1.71542")
	setDiffEnv(t, path, "live_vs_era")
	q := &metaQuerierWithExists{
		meta: metaQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71542", StatementCount: 348239}},
		exists: map[string]bool{
			"item:40":    true,
			"spell:3":    true,
			"object:557": false,
		},
	}
	h := newDiffRouterWithQuerier(t, q)

	spellDoc := semtest.ParseHTML(t, do(t, h, http.MethodGet, "/diff?kind=spell&verdict=only_era").Body.String())
	if n := spellDoc.Find(`a[href="/spells/3"]`).Length(); n != 1 {
		t.Errorf("store-resident spell only_era row link count = %d, want 1", n)
	}
	objDoc := semtest.ParseHTML(t, do(t, h, http.MethodGet, "/diff?kind=object&verdict=only_era").Body.String())
	if n := objDoc.Find(`a[href="/objects/557"]`).Length(); n != 0 {
		t.Errorf("absent object only_era row linked despite store miss (%d anchors)", n)
	}
	itemDoc := semtest.ParseHTML(t, do(t, h, http.MethodGet, "/diff?kind=item&verdict=only_era").Body.String())
	if n := itemDoc.Find(`a[href="/items/40"]`).Length(); n != 1 {
		t.Errorf("store-resident item only_era row link count = %d, want 1", n)
	}
	if len(q.calls) == 0 {
		t.Errorf("existence querier was never consulted for only_era rows")
	}
}

func TestDiffOnlyEraLinksLiveGate(t *testing.T) {
	if gatekit.LiveDSN() == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live /diff only_era link gate")
	}
	base := gatekit.StartServer(t)

	// RED-5: era-only spell rows must not link to /spells/{id} (404s).
	code, body := gatekit.RawGet(t, base, "/diff?kind=spell&verdict=only_era")
	if code != http.StatusOK {
		t.Fatalf("GET /diff?kind=spell&verdict=only_era status = %d, want 200", code)
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if n := doc.Find(`a[href^="/spells/"]`).Length(); n != 0 {
		t.Errorf("spell only_era page 1 has %d /spells/ record links, want 0", n)
	}
	rows := diffRecordRows(doc)
	if rows.Length() == 0 {
		t.Fatalf("spell only_era page 1 rendered no rows")
	}
	rows.Each(func(i int, tr *goquery.Selection) {
		if tr.Find("td").Eq(0).Find("a").Length() != 0 {
			t.Errorf("spell only_era row %d ID cell links to its record page", i)
		}
	})

	// Item and object era-only links still work on the Forever site.
	code, ibody := gatekit.RawGet(t, base, "/diff?kind=item&verdict=only_era")
	if code != http.StatusOK {
		t.Fatalf("GET /diff?kind=item&verdict=only_era status = %d, want 200", code)
	}
	idoc, err := goquery.NewDocumentFromReader(strings.NewReader(ibody))
	if err != nil {
		t.Fatal(err)
	}
	ihref := idoc.Find(`a[href^="/items/"]`).First().AttrOr("href", "")
	if ihref == "" {
		t.Fatalf("item only_era page 1 has no record link")
	}
	if c, _ := gatekit.RawGet(t, base, ihref); c != http.StatusOK {
		t.Errorf("item only_era link %s status = %d, want 200", ihref, c)
	}

	code, obody := gatekit.RawGet(t, base, "/diff?kind=object&verdict=only_era")
	if code != http.StatusOK {
		t.Fatalf("GET /diff?kind=object&verdict=only_era status = %d, want 200", code)
	}
	odoc, err := goquery.NewDocumentFromReader(strings.NewReader(obody))
	if err != nil {
		t.Fatal(err)
	}
	ohref := odoc.Find(`a[href^="/objects/"]`).First().AttrOr("href", "")
	if ohref == "" {
		t.Fatalf("object only_era page 1 has no record link")
	}
	if c, _ := gatekit.RawGet(t, base, ohref); c != http.StatusOK {
		t.Errorf("object only_era link %s status = %d, want 200", ohref, c)
	}
}
