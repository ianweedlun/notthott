package apiv1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/jackc/pgx/v5/pgxpool"
)

// inPlaceStubStore is a hermetic in-place listing: the fixture export plus a
// stub PG winning view that reproduces the contract's 14-id divergence.
type inPlaceStubStore struct {
	exportPath string
	pg         oracle2.TrainerInPlacePG
	names      map[int64]string
}

func (s *inPlaceStubStore) TrainersInPlaceExport(page, pageSize int, f oracle2.TrainerInPlaceFilters) (oracle2.TrainerInPlaceIndex, error) {
	return oracle2.QueryTrainersInPlaceExport(page, pageSize, f)
}

func (s *inPlaceStubStore) TrainersInPlaceFacets() (map[string]int64, map[int64]int64, error) {
	return oracle2.QueryTrainersInPlaceFacets()
}

func (s *inPlaceStubStore) TrainersInPlacePG(ctx context.Context) (oracle2.TrainerInPlacePG, error) {
	return s.pg, nil
}

func (s *inPlaceStubStore) ZoneNamesFor(ctx context.Context, ids []int64) (map[int64]string, error) {
	return s.names, nil
}

type inPlaceFixtureRow struct {
	id    int64
	name  string
	label string
	zone  *int64
}

// loadInPlaceFixtureRows reads the seeded pg_held_oracle_npcs fixture rows
// (latest snapshot for the held origin, matching production readers).
func loadInPlaceFixtureRows(t *testing.T, pool *pgxpool.Pool) []inPlaceFixtureRow {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	rows, err := pool.Query(ctx, `SELECT id, COALESCE(name,''), COALESCE(subname,''), zone FROM public.pg_held_oracle_npcs WHERE origin_key = 'held-oracle-v14-20261223' AND snapshot_id = (SELECT max(snapshot_id) FROM public.pg_held_oracle_npcs WHERE origin_key = 'held-oracle-v14-20261223') AND subname ILIKE '%Trainer%' ORDER BY id`)
	if err != nil {
		t.Fatalf("query fixture: %v", err)
	}
	defer rows.Close()
	out := make([]inPlaceFixtureRow, 0, 512)
	for rows.Next() {
		var r inPlaceFixtureRow
		if err := rows.Scan(&r.id, &r.name, &r.label, &r.zone); err != nil {
			t.Fatalf("scan fixture: %v", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate fixture: %v", err)
	}
	return out
}

const (
	inPlaceExportOnly251366 int64 = 251366
	inPlacePGOnly1          int64 = 246152
	inPlacePGOnlyZone148    int64 = 3702
)

// buildInPlaceStubPG constructs the PG winning view from the export: the 7
// export-only ids are dropped, six PG-only NULL ids and 3702 (zone 148) are
// added, yielding 502 PG entities and the contract's 14-id divergence.
func buildInPlaceStubPG(t *testing.T, rows []inPlaceFixtureRow) oracle2.TrainerInPlacePG {
	t.Helper()
	exportOnly := map[int64]bool{
		251366: true, 251902: true, 254360: true, 255002: true, 256518: true, 258934: true, 263645: true,
	}
	pg := oracle2.TrainerInPlacePG{
		Labels: map[int64]string{},
		Layers: map[int64]string{},
		Zones:  map[int64]*int64{},
	}
	for _, r := range rows {
		if exportOnly[r.id] {
			continue
		}
		pg.Labels[r.id] = r.label
		pg.Layers[r.id] = "world:polestar"
		if r.zone != nil {
			z := *r.zone
			pg.Zones[r.id] = &z
			if z == 0 {
				pg.ZoneZero++
			} else {
				pg.ZonedGT0++
			}
		} else {
			pg.NoZoneRow++
		}
	}
	add := func(id int64, label string, zone *int64) {
		pg.Labels[id] = label
		pg.Layers[id] = "world:eglink"
		if zone != nil {
			z := *zone
			pg.Zones[id] = &z
			if z == 0 {
				pg.ZoneZero++
			} else {
				pg.ZonedGT0++
			}
		} else {
			pg.NoZoneRow++
		}
	}
	add(inPlacePGOnly1, "Paladin Trainer", nil)
	for _, id := range []int64{251374, 251376, 254082, 254087, 258930} {
		add(id, "Shaman Trainer", nil)
	}
	zone148 := int64(148)
	add(inPlacePGOnlyZone148, "Pet Trainer", &zone148)
	pg.Total = int64(len(pg.Labels))
	pg.DistinctNZ = int64(len(pg.Zones))
	return pg
}

// buildInPlaceStubNames supplies PG zone names for the fixture zones.
func buildInPlaceStubNames() map[int64]string {
	return map[int64]string{
		1519: "Stormwind City", 1537: "Ironforge", 1637: "Orgrimmar", 1638: "Thunder Bluff",
		1497: "Undercity", 1657: "Darnassus", 12: "Elwynn Forest", 40: "Westfall", 1: "Copperhill", 14: "Duskwood",
		85: "Wildwood", 141: "Mulgore", 215: "Barrens", 148: "Western Plaguelands",
	}
}

func newInPlaceAPITest(t *testing.T) (string, func(*httptest.ResponseRecorder, *http.Request)) {
	t.Helper()
	pool := openHeldTrainersTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, cleanup, err := oracle2.WriteTrainerInPlaceFixturePG(ctx, pool)
	if err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	t.Cleanup(func() {
		cctx, ccancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer ccancel()
		if err := cleanup(cctx); err != nil {
			t.Errorf("cleanup in-place fixture: %v", err)
		}
	})
	rows := loadInPlaceFixtureRows(t, pool)
	stub := &inPlaceStubStore{
		exportPath: "",
		pg:         buildInPlaceStubPG(t, rows),
		names:      buildInPlaceStubNames(),
	}
	router := platform.NewRouter(nil, Routes())
	serve := func(rec *httptest.ResponseRecorder, req *http.Request) {
		req = req.WithContext(WithTrainersInPlaceStore(req.Context(), stub))
		router.ServeHTTP(rec, req)
	}
	return "", serve
}

func inPlaceAPIGet(t *testing.T, serve func(*httptest.ResponseRecorder, *http.Request), target string) (int, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	serve(rec, httptest.NewRequest(http.MethodGet, target, nil))
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("GET %s invalid JSON: %v (body %s)", target, err, rec.Body.String())
	}
	return rec.Code, body
}

func inPlaceRows(t *testing.T, body map[string]any) []map[string]any {
	t.Helper()
	raw, ok := body["rows"].([]any)
	if !ok {
		t.Fatalf("rows missing or wrong type: %T", body["rows"])
	}
	out := make([]map[string]any, 0, len(raw))
	for _, r := range raw {
		m, ok := r.(map[string]any)
		if !ok {
			t.Fatalf("row not an object: %T", r)
		}
		out = append(out, m)
	}
	return out
}

func TestTrainersInPlaceAPICountsDivergenceAndZero(t *testing.T) {
	_, serve := newInPlaceAPITest(t)
	code, body := inPlaceAPIGet(t, serve, "/api/v1/trainers/in_place")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", code, body)
	}
	if got := body["total"]; got != float64(502) {
		t.Errorf("total = %v, want 502", got)
	}
	counts := body["counts"].(map[string]any)
	for _, tc := range []struct {
		key  string
		want float64
	}{{"total", 502}, {"zoned_gt0", 298}, {"zone_zero", 118}, {"zone_null", 86}, {"distinct_nonzero_zones", 28}, {"westfall_zone_40", 0}} {
		if got := counts[tc.key]; got != tc.want {
			t.Errorf("counts.%s = %v, want %v", tc.key, got, tc.want)
		}
	}
	pg := body["pg_winning_view"].(map[string]any)
	for _, tc := range []struct {
		key  string
		want float64
	}{{"total", 502}, {"zoned_gt0", 299}, {"zone_zero", 118}, {"no_zone_row", 85}} {
		if got := pg[tc.key]; got != tc.want {
			t.Errorf("pg_winning_view.%s = %v, want %v", tc.key, got, tc.want)
		}
	}
	div := body["divergence"].(map[string]any)
	if got := div["count"]; got != float64(14) {
		t.Errorf("divergence.count = %v, want 14", got)
	}
	if got := div["zone_148_pg_only_id"]; got != float64(inPlacePGOnlyZone148) {
		t.Errorf("divergence.zone_148_pg_only_id = %v, want %d", got, inPlacePGOnlyZone148)
	}
	exportOnly := toInt64Set(t, div["export_only_ids"].([]any))
	pgOnly := toInt64Set(t, div["pg_only_ids"].([]any))
	if len(exportOnly) != 7 || len(pgOnly) != 7 {
		t.Errorf("divergence id sets = %d/%d, want 7/7", len(exportOnly), len(pgOnly))
	}
	if !exportOnly[inPlaceExportOnly251366] {
		t.Errorf("export_only_ids missing %d", inPlaceExportOnly251366)
	}
	if !pgOnly[inPlacePGOnly1] || !pgOnly[inPlacePGOnlyZone148] {
		t.Errorf("pg_only_ids missing %d/%d", inPlacePGOnly1, inPlacePGOnlyZone148)
	}
	if !strings.Contains(div["note"].(string), "148") {
		t.Errorf("divergence note missing 148: %q", div["note"])
	}
	prov := body["provenance"].(map[string]any)
	for _, want := range []string{"oracle-v1.4-2026-12-23", "world:polestar", "1.60.1.71619", "14", "3702", "148"} {
		if !strings.Contains(prov["disclosure"].(string), want) {
			t.Errorf("disclosure missing %q: %s", want, prov["disclosure"])
		}
	}
	rows := inPlaceRows(t, body)
	if len(rows) != 50 {
		t.Errorf("page 1 rows = %d, want 50 (default page_size)", len(rows))
	}
	for _, r := range rows {
		if _, ok := r["npc_id"].(float64); !ok {
			t.Errorf("row missing npc_id: %v", r)
		}
		if r["zone_state"] == "" {
			t.Errorf("row missing zone_state: %v", r)
		}
	}
}

func TestTrainersInPlaceAPIFiltersAndParity(t *testing.T) {
	_, serve := newInPlaceAPITest(t)
	code, body := inPlaceAPIGet(t, serve, "/api/v1/trainers/in_place?zone=1519&page_size=20")
	if code != http.StatusOK {
		t.Fatalf("zone=1519 status = %d", code)
	}
	if got := body["total"]; got != float64(32) {
		t.Errorf("zone=1519 total = %v, want 32", got)
	}
	rows := inPlaceRows(t, body)
	if len(rows) != 20 {
		t.Errorf("zone=1519 page rows = %d, want 20 (page_size=20)", len(rows))
	}
	for _, r := range rows {
		if r["zone_id"] == nil {
			t.Errorf("zone=1519 row has null zone_id: %v", r)
		}
		if got := r["zone_id"].(float64); got != 1519 {
			t.Errorf("zone=1519 row zone_id = %v, want 1519", got)
		}
		if r["zone_name"] != "Stormwind City" {
			t.Errorf("zone=1519 row zone_name = %v, want Stormwind City", r["zone_name"])
		}
	}
	// Page 2 holds the remaining 12.
	code, body2 := inPlaceAPIGet(t, serve, "/api/v1/trainers/in_place?zone=1519&page=2&page_size=20")
	if code != http.StatusOK {
		t.Fatalf("zone=1519 page=2 status = %d", code)
	}
	if got := body2["total"]; got != float64(32) {
		t.Errorf("zone=1519 page=2 total = %v, want 32", got)
	}
	if got := len(inPlaceRows(t, body2)); got != 12 {
		t.Errorf("zone=1519 page=2 rows = %d, want 12", got)
	}
	// Explicit NULL and 0 buckets are distinct and not "missing".
	for _, tc := range []struct {
		zone string
		want float64
	}{{"unknown", 86}, {"0", 118}} {
		code, body := inPlaceAPIGet(t, serve, "/api/v1/trainers/in_place?zone="+tc.zone)
		if code != http.StatusOK {
			t.Errorf("zone=%s status = %d", tc.zone, code)
			continue
		}
		if got := body["total"]; got != tc.want {
			t.Errorf("zone=%s total = %v, want %v", tc.zone, got, tc.want)
		}
		for _, r := range inPlaceRows(t, body) {
			if tc.zone == "unknown" && r["zone_id"] != nil {
				t.Errorf("zone=unknown row has zone_id %v", r["zone_id"])
			}
			if tc.zone == "0" && r["zone_id"] == nil {
				t.Errorf("zone=0 row has null zone_id: %v", r)
			} else if tc.zone == "0" && r["zone_id"].(float64) != 0 {
				t.Errorf("zone=0 row zone_id = %v, want 0", r["zone_id"])
			}
		}
	}
	// Measured-empty zone 40 is HTTP 200 with an empty page, never 404.
	code, body = inPlaceAPIGet(t, serve, "/api/v1/trainers/in_place?zone=40")
	if code != http.StatusOK {
		t.Errorf("zone=40 status = %d, want 200 (never 404)", code)
	}
	if got := body["total"]; got != float64(0) {
		t.Errorf("zone=40 total = %v, want 0", got)
	}
	if rows := inPlaceRows(t, body); len(rows) != 0 {
		t.Errorf("zone=40 rows = %d, want 0", len(rows))
	}
	// Label filter is exact and case-insensitive.
	code, body = inPlaceAPIGet(t, serve, "/api/v1/trainers/in_place?label=mining%20trainer")
	if code != http.StatusOK {
		t.Fatalf("label filter status = %d", code)
	}
	// The fixture puts 258 rows in the twelve named zones (the contract's 298
	// zoned total includes 40 more in other zones).
	if got := body["total"]; got != float64(258) {
		t.Errorf("label=Mining Trainer total = %v, want 258", got)
	}
	// Name filter is a substring.
	code, body = inPlaceAPIGet(t, serve, "/api/v1/trainers/in_place?name=fixture+npc+1000")
	if code != http.StatusOK {
		t.Fatalf("name filter status = %d", code)
	}
	if got := body["total"]; got != float64(1) {
		t.Errorf("name filter total = %v, want 1", got)
	}
}

func TestTrainersInPlaceAPIValidationAndCaps(t *testing.T) {
	_, serve := newInPlaceAPITest(t)
	cases := []struct {
		target string
		want   int
		err    string
	}{
		{"/api/v1/trainers/in_place?zone=abc", http.StatusBadRequest, "invalid_filter"},
		{"/api/v1/trainers/in_place?zone=1.5", http.StatusBadRequest, "invalid_filter"},
		{"/api/v1/trainers/in_place?page=0", http.StatusBadRequest, "invalid_param"},
		{"/api/v1/trainers/in_place?page_size=201", http.StatusBadRequest, "invalid_param"},
		{"/api/v1/trainers/in_place?page_size=0", http.StatusBadRequest, "invalid_param"},
	}
	for _, tc := range cases {
		code, body := inPlaceAPIGet(t, serve, tc.target)
		if code != tc.want {
			t.Errorf("GET %s status = %d, want %d (body %s)", tc.target, code, tc.want, body)
			continue
		}
		if body["error"] != tc.err {
			t.Errorf("GET %s error = %v, want %s", tc.target, body["error"], tc.err)
		}
	}
	// page_size caps at 200 without error.
	code, body := inPlaceAPIGet(t, serve, "/api/v1/trainers/in_place?page_size=200")
	if code != http.StatusOK {
		t.Fatalf("page_size=200 status = %d", code)
	}
	if got := len(inPlaceRows(t, body)); got != 200 {
		t.Errorf("page_size=200 rows = %d, want 200", got)
	}
	// A page past the end is 200 with the full total and an empty row page.
	code, body = inPlaceAPIGet(t, serve, "/api/v1/trainers/in_place?page=9999")
	if code != http.StatusOK {
		t.Fatalf("page=9999 status = %d, want 200", code)
	}
	if got := body["total"]; got != float64(502) {
		t.Errorf("page=9999 total = %v, want 502", got)
	}
	if rows := inPlaceRows(t, body); len(rows) != 0 {
		t.Errorf("page=9999 rows = %d, want 0", len(rows))
	}
}

func toInt64Set(t *testing.T, raw []any) map[int64]bool {
	t.Helper()
	out := map[int64]bool{}
	for _, v := range raw {
		n, ok := v.(float64)
		if !ok {
			t.Fatalf("divergence id not a number: %T", v)
		}
		out[int64(n)] = true
	}
	return out
}

// openHeldTrainersTestPool opens the isolated PG sidecar test pool from
// ORACLE2_TRAINERS_TEST_PG_DSN (skipping cleanly when unset) and registers it
// as the process-default pool the ctx-less held readers use.
func openHeldTrainersTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("ORACLE2_TRAINERS_TEST_PG_DSN"))
	if dsn == "" {
		t.Skip("ORACLE2_TRAINERS_TEST_PG_DSN not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open ORACLE2_TRAINERS_TEST_PG_DSN pool: %v", err)
	}
	prev := platform.DefaultPool()
	platform.SetDefaultPool(pool)
	t.Cleanup(func() { platform.SetDefaultPool(prev); pool.Close() })
	return pool
}
