package oracle2

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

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

func insertTestDiffSnapshot(t *testing.T, pool *pgxpool.Pool, origin, filePath, fileSHA string, meta map[string]string) int64 {
	t.Helper()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO public.source_registry(origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes) VALUES ($1, 'test', 'test diff fixture', 'test', 'test', '', 'community_designed', '') ON CONFLICT (origin_key) DO NOTHING`, origin); err != nil {
		t.Fatalf("insert test source_registry: %v", err)
	}
	var snapshotID int64
	err := pool.QueryRow(ctx, `INSERT INTO public.source_snapshots (origin_key, source_commit, client_build, file_path, file_sha256, parser_version, row_count) VALUES ($1, '', '', $2, $3, 'test', 0) RETURNING snapshot_id`, origin, filePath, fileSHA).Scan(&snapshotID)
	if err != nil {
		t.Fatalf("insert test source_snapshots: %v", err)
	}
	dsn := os.Getenv("DIFF_STORE_TEST_PG_DSN")
	t.Cleanup(func() {
		cp, err := pgxpool.New(context.Background(), dsn)
		if err != nil {
			return
		}
		defer cp.Close()
		_, _ = cp.Exec(context.Background(), `DELETE FROM public.source_snapshots WHERE snapshot_id = $1`, snapshotID)
		_, _ = cp.Exec(context.Background(), `DELETE FROM public.source_registry WHERE origin_key = $1`, origin)
	})
	for k, v := range meta {
		if _, err := pool.Exec(ctx, `INSERT INTO public.pg_diff_meta(origin_key, snapshot_id, meta_key, meta_value) VALUES ($1, $2, $3, $4)`, origin, snapshotID, k, v); err != nil {
			t.Fatalf("insert meta %s: %v", k, err)
		}
	}
	return snapshotID
}

func writeTestDiffArtifact(t *testing.T, liveVersion string) string {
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
	snapshotID := insertTestDiffSnapshot(t, pool, origin, "/tmp/"+origin+".sqlite", "testsha-"+origin, meta)
	exec := func(q string, args ...any) {
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatalf("exec %q: %v", q, err)
		}
	}
	summary := [][3]any{
		{"item", "changed", 1}, {"item", "only_era", 1}, {"item", "only_live", 1}, {"item", "unchanged", 1},
		{"spell", "changed", 1}, {"spell", "only_era", 1}, {"spell", "only_live", 1},
		{"quest", "changed", 1}, {"quest", "only_live", 1}, {"quest", "unchanged", 1},
		{"npc", "only_live", 1}, {"npc", "unchanged", 1},
		{"object", "only_era", 1}, {"object", "only_live", 1}, {"object", "unchanged", 1},
	}
	for _, r := range summary {
		exec(`INSERT INTO public.pg_diff_kind_summary(origin_key, snapshot_id, kind, verdict, "count") VALUES ($1, $2, $3, $4, $5)`, origin, snapshotID, r[0], r[1], r[2])
	}
	entities := [][4]string{
		{"item", "18", "changed", `{"name":true}`},
		{"item", "25", "unchanged", `{}`},
		{"item", "30", "only_live", `{}`},
		{"item", "40", "only_era", `{}`},
		{"spell", "1", "changed", `{"rank":true}`},
		{"spell", "2", "only_live", `{}`},
		{"spell", "3", "only_era", `{}`},
		{"quest", "9001", "unchanged", `{}`},
		{"quest", "9002", "changed", `{"title":true}`},
		{"quest", "9003", "only_live", `{}`},
		{"npc", "111", "unchanged", `{}`},
		{"npc", "112", "only_live", `{}`},
		{"object", "555", "unchanged", `{}`},
		{"object", "556", "only_live", `{}`},
		{"object", "557", "only_era", `{}`},
	}
	for _, e := range entities {
		exec(`INSERT INTO public.pg_diff_entity(origin_key, snapshot_id, kind, entity_id, verdict, changed_fields_json) VALUES ($1, $2, $3, $4, $5, $6)`,
			origin, snapshotID, e[0], e[1], e[2], e[3])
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

func TestValidReleaseID(t *testing.T) {
	for _, bad := range []string{"2026.12.1", "v2026.13.1", "vabcd.12.1", "v2026.12", "v2026.12.1.2", "", "vx2026.12.1"} {
		if ValidReleaseID(bad) {
			t.Errorf("ValidReleaseID(%q) = true, want false", bad)
		}
	}
	for _, good := range []string{"v2026.12.1", "v2026.1.12", "v2026.12.100"} {
		if !ValidReleaseID(good) {
			t.Errorf("ValidReleaseID(%q) = false, want true", good)
		}
	}
}

const testReleaseV0 = `{
  "id": "v2026.11.1",
  "created_at": "2026-11-30T09:00:00Z",
  "build": {"product":"wowf","version":"1.60.1.71542","build_key":"8974db19","locale":"enUS","hotfix":{"status":"applied","dbcache_sha256":"abc123"}},
  "layers": [{"artifact":"wowf-1.60.1.71542.sqlite","layer":"client","source_type":"cdn","namespace":"wowf","target_build":"1.60.1.71542","retrieved_at":"2026-12-22T01:34:11Z","sha256":"1111"}],
  "diff": null,
  "repin_trigger": "layer-reimport",
  "policy": {"diff_publish": "live_only"}
}`

const testReleaseV1 = `{
  "id": "v2026.12.1",
  "created_at": "2026-12-23T12:00:00Z",
  "build": {"product":"wowf","version":"1.60.1.71619","build_key":"2544a6cb","locale":"enUS","hotfix":{"status":"applied","dbcache_sha256":"0f6e676b"}},
  "layers": [
    {"artifact":"wowf-1.60.1.71619.sqlite","layer":"client","source_type":"cdn","namespace":"wowf","target_build":"1.60.1.71619","retrieved_at":"2026-12-23T16:05:06Z","sha256":"2222"},
    {"artifact":"oracle-v1-2026-12-23.sqlite","layer":"oracle","source_type":"derived","commit":"c739c0ab","namespace":"wowf","target_build":"1.60.1.71619","retrieved_at":"2026-12-23T10:00:00Z","sha256":"3333"}
  ],
  "diff": {"id":"diff-forever-1601-vs-era-1159","schema_version":"1","live":{"product":"wowf","version":"1.60.1.71619","build_key":"2544a6cb"},"era":{"product":"wow_classic_era","version":"1.15.9.71313","build_key":"e9ece7b8"},"sha256":"7d53ae4b","policy":"live_vs_era"},
  "repin_trigger": "build-pin-change",
  "policy": {"diff_publish": "live_vs_era"}
}`

func writeIndex(t *testing.T, doc string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "index.json")
	if err := os.WriteFile(p, []byte(doc), 0o644); err != nil {
		t.Fatalf("write index: %v", err)
	}
	return p
}

func TestLoadReleaseIndexValid(t *testing.T) {
	p := writeIndex(t, `{"schema_version":1,"releases":[`+testReleaseV0+`,`+testReleaseV1+`]}`)
	rels, err := LoadReleaseIndex(p)
	if err != nil {
		t.Fatalf("LoadReleaseIndex: %v", err)
	}
	if len(rels) != 2 || rels[0].ID != "v2026.11.1" || rels[1].ID != "v2026.12.1" {
		t.Fatalf("unexpected releases: %+v", rels)
	}
	if cur := CurrentRelease(rels); cur == nil || cur.ID != "v2026.12.1" {
		t.Fatalf("current = %+v, want v2026.12.1", cur)
	}
	if CurrentRelease(nil) != nil || CurrentRelease([]Release{}) != nil {
		t.Fatalf("CurrentRelease empty should be nil")
	}
	if rels[0].Diff != nil {
		t.Fatalf("release v0 diff should be nil")
	}
	if rels[1].Diff == nil || rels[1].Diff.Era.Version != "1.15.9.71313" {
		t.Fatalf("release v1 diff = %+v", rels[1].Diff)
	}
	if got := EffectiveDiffPolicy("", rels); got != "live_vs_era" {
		t.Errorf("EffectiveDiffPolicy fallback = %q, want live_vs_era", got)
	}
	if got := EffectiveDiffPolicy("live_only", rels); got != "live_only" {
		t.Errorf("EffectiveDiffPolicy override = %q, want live_only", got)
	}
	if got := EffectiveDiffPolicy("", nil); got != "" {
		t.Errorf("EffectiveDiffPolicy none = %q, want empty", got)
	}
}

func TestLoadReleaseIndexRejectsMalformedWhole(t *testing.T) {
	var v1 map[string]any
	if err := json.Unmarshal([]byte(testReleaseV1), &v1); err != nil {
		t.Fatal(err)
	}
	clone := func() map[string]any {
		b, _ := json.Marshal(v1)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		return m
	}
	cases := map[string]any{
		"bad id":                map[string]any{"releases": []any{map[string]any{"id": "2026.12.1"}}},
		"duplicate id":          map[string]any{"releases": []any{map[string]any{"id": "v2026.11.1"}, map[string]any{"id": "v2026.11.1"}}},
		"backwards created_at":  map[string]any{"releases": []any{v1, map[string]any{"id": "v2026.10.1", "created_at": "2026-11-01T00:00:00Z"}}},
		"bad repin_trigger":     map[string]any{"releases": []any{map[string]any{"repin_trigger": "whim"}}},
		"bad policy":            map[string]any{"releases": []any{map[string]any{"policy": map[string]any{"diff_publish": "ptr"}}}},
		"missing keys":          map[string]any{"releases": []any{map[string]any{"id": "v2026.12.1"}}},
		"layers not a list":     map[string]any{"releases": []any{map[string]any{"layers": map[string]any{}}}},
		"layer not an object":   map[string]any{"releases": []any{map[string]any{"layers": []any{"client"}}}},
		"build missing version": map[string]any{"releases": []any{map[string]any{"build": map[string]any{"product": "wowf", "version": ""}}}},
		"created_at not ISO":    map[string]any{"releases": []any{map[string]any{"created_at": "tomorrow"}}},
		"releases not array":    map[string]any{"releases": "nope"},
	}
	base := clone()
	for name, doc := range cases {
		t.Run(name, func(t *testing.T) {
			m := map[string]any{}
			for k, v := range base {
				m[k] = v
			}
			// overlay case fields on a single release record when the case is a release field
			if rels, ok := doc.(map[string]any)["releases"].([]any); ok && len(rels) == 1 {
				if overlay, ok := rels[0].(map[string]any); ok {
					if name == "missing keys" {
						// Replace the record outright so required keys are absent.
						rels[0] = overlay
					} else {
						merged := clone()
						for k, v := range overlay {
							merged[k] = v
						}
						rels[0] = merged
					}
				}
			}
			if name == "duplicate id" || name == "backwards created_at" {
				rels := doc.(map[string]any)["releases"].([]any)
				if name == "duplicate id" {
					rels[1] = map[string]any{"id": "v2026.11.1", "created_at": "2026-12-24T00:00:00Z", "build": map[string]any{"product": "wowf", "version": "1.60.1.71619"}, "layers": []any{}, "diff": nil, "repin_trigger": "other", "policy": map[string]any{"diff_publish": "live_vs_era"}}
				} else {
					rels[0] = map[string]any{"id": "v2026.12.1", "created_at": "2026-12-24T00:00:00Z", "build": map[string]any{"product": "wowf", "version": "1.60.1.71619"}, "layers": []any{}, "diff": nil, "repin_trigger": "other", "policy": map[string]any{"diff_publish": "live_vs_era"}}
					rels[1] = map[string]any{"id": "v2026.10.1", "created_at": "2026-11-01T00:00:00Z", "build": map[string]any{"product": "wowf", "version": "1.60.1.71619"}, "layers": []any{}, "diff": nil, "repin_trigger": "other", "policy": map[string]any{"diff_publish": "live_vs_era"}}
				}
			}
			m["releases"] = doc.(map[string]any)["releases"]
			b, _ := json.Marshal(m)
			if _, err := LoadReleaseIndex(writeIndex(t, string(b))); err == nil {
				t.Fatalf("expected error for case %q", name)
			}
		})
	}
	// non-JSON, missing file
	p := filepath.Join(t.TempDir(), "bad.json")
	_ = os.WriteFile(p, []byte("{not json"), 0o644)
	if _, err := LoadReleaseIndex(p); err == nil {
		t.Errorf("expected error for non-JSON index")
	}
	if _, err := LoadReleaseIndex(filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Errorf("expected error for missing index")
	}
}

func TestDiffStoreSynthetic(t *testing.T) {
	path := writeTestDiffArtifact(t, "1.60.1.71542")
	store, err := OpenDiffStorePG(context.Background(), testDiffPool(t), path)
	if err != nil {
		t.Fatalf("OpenDiffStore: %v", err)
	}
	defer store.Close()

	if got := store.ArtifactClass(); got != "cross_product" {
		t.Errorf("ArtifactClass = %q, want cross_product", got)
	}
	live, era := store.LivePin(), store.EraPin()
	if live.Version != "1.60.1.71542" || live.Product != "wowf" || live.BuildKey != "8974db196b2e67b4609f41ce1a88f552" {
		t.Errorf("live pin = %+v", live)
	}
	if era.Version != "1.15.9.71313" || era.Product != "wow_classic_era" {
		t.Errorf("era pin = %+v", era)
	}
	if store.ToolVersion() != "diff-v0-1" || store.SchemaVersion() != "1" {
		t.Errorf("tool/schema = %q/%q", store.ToolVersion(), store.SchemaVersion())
	}
	if store.StaleVsManifest("1.60.1.71542") {
		t.Errorf("StaleVsManifest(71542) = true, want false")
	}
	if !store.StaleVsManifest("1.60.1.71619") {
		t.Errorf("StaleVsManifest(71619) = true, want true")
	}
	if !store.StaleVsManifest("") {
		t.Errorf("StaleVsManifest('') = false, want true")
	}

	summary, err := store.KindSummary()
	if err != nil {
		t.Fatalf("KindSummary: %v", err)
	}
	if len(summary) != 5 {
		t.Fatalf("summary len = %d", len(summary))
	}
	if summary[0].Kind != "item" || summary[0].OnlyLive != 1 || summary[0].OnlyEra != 1 || summary[0].Changed != 1 || summary[0].Unchanged != 1 || summary[0].Total != 4 {
		t.Errorf("item summary = %+v", summary[0])
	}

	rows, total, err := store.Entities("item", "only_live", 1, 50)
	if err != nil {
		t.Fatalf("Entities: %v", err)
	}
	if total != 1 || len(rows) != 1 || rows[0].EntityID != "30" || rows[0].Verdict != "only_live" {
		t.Errorf("only_live item rows = %+v total=%d", rows, total)
	}
	changed, _, _ := store.Entities("item", "changed", 1, 50)
	if len(changed) != 1 || changed[0].EntityID != "18" || len(changed[0].ChangedFields) != 1 || changed[0].ChangedFields[0] != "name" {
		t.Errorf("changed item rows = %+v", changed)
	}
	all, totalAll, _ := store.Entities("item", "all", 2, 2)
	if totalAll != 4 || len(all) != 2 {
		t.Errorf("page 2 item rows = %+v total=%d", all, totalAll)
	}
	none, totalNone, _ := store.Entities("npc", "only_era", 1, 50)
	if totalNone != 0 || len(none) != 0 {
		t.Errorf("empty filter rows = %+v total=%d", none, totalNone)
	}

	breakdown, err := store.FieldBreakdown()
	if err != nil {
		t.Fatalf("FieldBreakdown: %v", err)
	}
	stateBy := map[string]string{}
	for _, r := range breakdown {
		stateBy[r.Kind+"/"+r.Field] = r.State
	}
	if stateBy["quest/unique_bit_flag"] != "not_compared" {
		t.Errorf("quest/unique_bit_flag state = %q, want not_compared", stateBy["quest/unique_bit_flag"])
	}
	if stateBy["npc/level_min"] != "live_only_side" {
		t.Errorf("npc/level_min state = %q, want live_only_side", stateBy["npc/level_min"])
	}
	if stateBy["item/name"] != "compared" {
		t.Errorf("item/name state = %q, want compared", stateBy["item/name"])
	}

	census, err := store.Census()
	if err != nil {
		t.Fatalf("Census: %v", err)
	}
	if census.Shared != 9 || census.LiveOnly != 1 || census.EraOnly != 1 {
		t.Errorf("census = %+v", census)
	}
	if len(census.Skipped) != 1 || census.Skipped[0].Table != "BroadcastText" || census.Skipped[0].Reason != "no ID column on one side" {
		t.Errorf("census skipped = %+v", census.Skipped)
	}
	// Python parity: sorted by -(changed+only_live+only_era), then table name;
	// tables with both=0 (live-only / era-only) are included.
	wantDeltas := []string{"Item", "ItemSparse", "GameObjects", "QuestV2", "Creature", "Spell", "SpellLevels", "SpellName", "EraOnlyTable", "LiveOnlyTable"}
	if len(census.TopDeltas) != len(wantDeltas) {
		t.Fatalf("top deltas = %+v, want %d rows", census.TopDeltas, len(wantDeltas))
	}
	for i, want := range wantDeltas {
		if census.TopDeltas[i].Table != want {
			t.Errorf("top delta[%d] = %q, want %q (all: %+v)", i, census.TopDeltas[i].Table, want, census.TopDeltas)
		}
	}

	caveats := store.Caveats()
	joined := ""
	for _, c := range caveats {
		joined += c + " "
	}
	if !containsSub(joined, "not a like-for-like build delta") || !containsSub(joined, "Hotfix boundary") || !containsSub(joined, "shared tables differ in column lists") {
		t.Errorf("caveats = %v", caveats)
	}

	// policy matrix
	if ok, code, _ := DiffPolicyDecision(store, ""); ok || code != "policy_unconfigured" {
		t.Errorf("policy '' = %v %q", ok, code)
	}
	if ok, code, _ := DiffPolicyDecision(store, "bogus"); ok || code != "policy_invalid" {
		t.Errorf("policy bogus = %v %q", ok, code)
	}
	if ok, code, _ := DiffPolicyDecision(store, "live_only"); ok || code != "policy_live_only" {
		t.Errorf("policy live_only = %v %q", ok, code)
	}
	if ok, code, _ := DiffPolicyDecision(store, "live_vs_era"); !ok || code != "" {
		t.Errorf("policy live_vs_era = %v %q", ok, code)
	}
}

func containsSub(haystack, needle string) bool {
	return len(haystack) >= len(needle) && (func() bool {
		for i := 0; i+len(needle) <= len(haystack); i++ {
			if haystack[i:i+len(needle)] == needle {
				return true
			}
		}
		return false
	})()
}

func TestServedChecksSynthetic(t *testing.T) {
	rels, err := LoadReleaseIndex(writeIndex(t, `{"releases":[`+testReleaseV0+`,`+testReleaseV1+`]}`))
	if err != nil {
		t.Fatal(err)
	}
	current := CurrentRelease(rels)
	v1 := rels[1]
	served := ServedBuild{Version: "1.60.1.71619", BuildKey: ""}
	sc := ServedChecks(v1, current, served, "/tmp/diff-forever-1601-vs-era-1159.sqlite", "deadbeef", "")
	if !sc.ReleaseCurrent {
		t.Fatalf("ReleaseCurrent = false")
	}
	if len(sc.Checks) != 4 {
		t.Fatalf("checks = %d, want 4 (build + 2 layers + diff)", len(sc.Checks))
	}
	if sc.Checks[0].Status != "unverified" {
		t.Errorf("build check status = %q, want unverified (no served build_key)", sc.Checks[0].Status)
	}
	if sc.Checks[1].Status != "not_checked" || sc.Checks[2].Status != "not_checked" {
		t.Errorf("layer statuses = %q/%q, want not_checked", sc.Checks[1].Status, sc.Checks[2].Status)
	}
	if sc.Checks[3].Status != "mismatch" {
		t.Errorf("diff check status = %q, want mismatch", sc.Checks[3].Status)
	}
	if sc.OK == nil || *sc.OK {
		t.Errorf("OK = %v, want false", sc.OK)
	}

	// matching diff sha -> match, and served build with key -> match
	sc2 := ServedChecks(v1, current, ServedBuild{Version: "1.60.1.71619", BuildKey: "2544a6cb"}, "/tmp/diff-forever-1601-vs-era-1159.sqlite", "7d53ae4b", "")
	if sc2.Checks[0].Status != "match" {
		t.Errorf("build with key status = %q, want match", sc2.Checks[0].Status)
	}
	if sc2.Checks[3].Status != "match" {
		t.Errorf("diff match status = %q, want match", sc2.Checks[3].Status)
	}
	// not current release
	sc3 := ServedChecks(rels[0], current, served, "", "", "")
	if sc3.ReleaseCurrent || sc3.OK != nil || len(sc3.Checks) != 0 {
		t.Errorf("non-current check = %+v", sc3)
	}
	// unattached diff -> not_checked
	sc4 := ServedChecks(v1, current, served, "", "", "")
	if sc4.Checks[3].Status != "not_checked" || sc4.Checks[3].Release != "diff-forever-1601-vs-era-1159" {
		t.Errorf("unattached diff check = %+v", sc4.Checks[3])
	}
}

func TestHeldArtifactsLive(t *testing.T) {
	pool := testDiffPool(t)
	if _, err := os.Stat(testDiffArtifactSQLitePath); err != nil {
		t.Skip("held diff artifact not present; skipping live artifact test")
	}
	store, err := OpenDiffStorePG(context.Background(), pool, testDiffArtifactSQLitePath)
	if err != nil {
		t.Fatalf("OpenDiffStore: %v", err)
	}
	defer store.Close()
	if got := store.ArtifactClass(); got != "cross_product" {
		t.Errorf("ArtifactClass = %q, want cross_product", got)
	}
	live, era := store.LivePin(), store.EraPin()
	if live.Version != "1.60.1.71619" || live.Product != "wowf" || live.DbcacheStatus != "applied" {
		t.Errorf("live pin = %+v", live)
	}
	if era.Version != "1.15.9.71313" || era.Product != "wow_classic_era" || era.DbcacheStatus != "missing" {
		t.Errorf("era pin = %+v", era)
	}
	if store.ToolVersion() != "diff-v0-1" {
		t.Errorf("tool version = %q", store.ToolVersion())
	}
	summary, err := store.KindSummary()
	if err != nil {
		t.Fatalf("KindSummary: %v", err)
	}
	// Verify page counts equal the artifact SQL exactly (same query).
	db, err := sql.Open("sqlite", "file:"+testDiffArtifactSQLitePath+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, row := range summary {
		var total int64
		if err := db.QueryRow(`SELECT count(*) FROM diff_entity WHERE kind = ?`, row.Kind).Scan(&total); err != nil {
			t.Fatal(err)
		}
		if int64(row.Total) != total {
			t.Errorf("kind %s summary total = %d, artifact SQL count = %d", row.Kind, row.Total, total)
		}
	}
	rows, total, err := store.Entities("item", "only_live", 1, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 5 || total == 0 {
		t.Errorf("sampled item only_live rows = %d total=%d", len(rows), total)
	}
	for _, r := range rows {
		var verdict string
		if err := db.QueryRow(`SELECT verdict FROM diff_entity WHERE kind = 'item' AND entity_id = ?`, r.EntityID).Scan(&verdict); err != nil {
			t.Fatal(err)
		}
		if verdict != r.Verdict {
			t.Errorf("entity %s verdict = %q, artifact SQL = %q", r.EntityID, r.Verdict, verdict)
		}
	}
	caveats := ""
	for _, c := range store.Caveats() {
		caveats += c + " "
	}
	if !containsSub(caveats, "not a like-for-like build delta") || !containsSub(caveats, "Hotfix boundary") {
		t.Errorf("caveats = %v", store.Caveats())
	}

	if _, err := os.Stat(DefaultReleaseIndexPath); err == nil {
		rels, err := LoadReleaseIndex(DefaultReleaseIndexPath)
		if err != nil {
			t.Fatalf("LoadReleaseIndex(real): %v", err)
		}
		cur := CurrentRelease(rels)
		if cur == nil || cur.ID != "v2026.12.3" || cur.Policy.DiffPublish != "live_vs_era" {
			t.Errorf("current real release = %+v", cur)
		}
		sha, err := FileSHA256(testDiffArtifactSQLitePath)
		if err != nil {
			t.Fatal(err)
		}
		sc := ServedChecks(*cur, cur, ServedBuild{Version: "1.60.1.71619"}, testDiffArtifactSQLitePath, sha, "")
		last := sc.Checks[len(sc.Checks)-1]
		if last.Pin != "diff" || last.Status != "match" {
			t.Errorf("real release diff pin check = %+v, want match", last)
		}
	}
}
