package diff

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/semtest"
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
func writeDiffArtifact(t *testing.T, liveVersion string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "diff-forever-1601-vs-era-1159.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()
	stmts := []string{
		`PRAGMA user_version = 1`,
		`CREATE TABLE diff_meta(key TEXT, value TEXT)`,
		`CREATE TABLE diff_table(table_name TEXT, status TEXT, both INTEGER, only_live INTEGER, only_era INTEGER, changed INTEGER, id_column_live TEXT, id_column_era TEXT, live_rows INTEGER, era_rows INTEGER, live_column_names_json TEXT, era_column_names_json TEXT, only_live_columns INTEGER, only_era_columns INTEGER)`,
		`CREATE TABLE diff_entity(kind TEXT, entity_id TEXT, verdict TEXT, changed_fields_json TEXT, live_hash TEXT, era_hash TEXT)`,
		`CREATE TABLE diff_kind_summary(kind TEXT, verdict TEXT, count INTEGER)`,
		`CREATE TABLE diff_field_status(kind TEXT, field TEXT, status TEXT, count INTEGER)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("exec %q: %v", s, err)
		}
	}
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
	for k, v := range meta {
		if _, err := db.Exec(`INSERT INTO diff_meta(key, value) VALUES (?, ?)`, k, v); err != nil {
			t.Fatalf("insert meta %s: %v", k, err)
		}
	}
	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("exec %q: %v", q, err)
		}
	}
	summary := [][3]any{
		{"item", "changed", 1}, {"item", "only_era", 1}, {"item", "only_live", 1}, {"item", "unchanged", 1},
		{"npc", "only_live", 1}, {"npc", "unchanged", 1},
		{"object", "only_era", 1}, {"object", "only_live", 1}, {"object", "unchanged", 1},
		{"quest", "changed", 1}, {"quest", "only_live", 1}, {"quest", "unchanged", 1},
		{"spell", "changed", 1}, {"spell", "only_era", 1}, {"spell", "only_live", 1},
	}
	for _, r := range summary {
		exec(`INSERT INTO diff_kind_summary(kind, verdict, count) VALUES (?, ?, ?)`, r[0], r[1], r[2])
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
		exec(`INSERT INTO diff_entity(kind, entity_id, verdict, changed_fields_json) VALUES (?, ?, ?, ?)`, e[0], e[1], e[2], e[3])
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
		exec(`INSERT INTO diff_table(table_name,status,both,only_live,only_era,changed,id_column_live,id_column_era,live_rows,era_rows,live_column_names_json,era_column_names_json,only_live_columns,only_era_columns) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			r.name, r.status, r.both, r.ol, r.oe, r.changed, r.idLive, r.idEra, r.live, r.era, r.liveCols, r.eraCols, r.olCols, r.oeCols)
	}
	fields := [][4]any{
		{"item", "name", "changed", 1}, {"item", "name", "only-live", 1}, {"item", "name", "only-era", 1},
		{"npc", "level_min", "only-live", 1}, {"npc", "level_max", "changed", 0},
	}
	for _, f := range fields {
		exec(`INSERT INTO diff_field_status(kind, field, status, count) VALUES (?, ?, ?, ?)`, f[0], f[1], f[2], f[3])
	}
	return path
}

func newDiffRouter(t *testing.T, servedBuild string) http.Handler {
	t.Helper()
	q := metaQuerier{meta: oracle2.BuildMeta{TargetBuild: servedBuild, StatementCount: 348239}}
	mw := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(WithQuerier(r.Context(), q)))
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
		"Where this came from",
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
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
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
			if err := db.QueryRow(`SELECT COALESCE((SELECT count FROM diff_kind_summary WHERE kind=? AND verdict=?),0)`, kind, verdict).Scan(&n); err != nil {
				t.Fatal(err)
			}
			want = append(want, n)
		}
		var total int64
		if err := db.QueryRow(`SELECT count(*) FROM diff_entity WHERE kind = ?`, kind).Scan(&total); err != nil {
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
	semtest.AssertRawContainsAll(t, body,
		"8974db196b2e67b4609f41ce1a88f552",
		"e9ece7b81caa1e36953fda756d341de7",
		"3a7954cfb8ee4f1132c83cd1859753294ee8964b",
		"diff-v0-1",
		"live_vs_era",
		"diff-forever-1601-vs-era-1159",
	)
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
	if _, err := os.Stat(oracle2.DefaultDiffDBPath); err != nil {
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
	t.Setenv("NOTTHOTT_DIFF_DB", oracle2.DefaultDiffDBPath)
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
		"Where this came from",
	)
	// Artifact-kind summary parity against direct SQL on the held artifact.
	db, err := sql.Open("sqlite", "file:"+oracle2.DefaultDiffDBPath+"?mode=ro")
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
