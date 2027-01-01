package layerindex

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/apiv1"
	"github.com/jackc/pgx/v5/pgxpool"
)

// inPlaceHTMLStub is a hermetic layerindex store: fixture export + stub PG
// winning view with the contract's 14-id divergence.
type inPlaceHTMLStub struct {
	pg    oracle2.TrainerInPlacePG
	names map[int64]string
}

func (s *inPlaceHTMLStub) BuildMeta(ctx context.Context) (oracle2.BuildMeta, error) {
	return oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 870588}, nil
}

func (s *inPlaceHTMLStub) VendorsIndex(context.Context, int, int) ([]oracle2.VendorIndexRow, int64, error) {
	return nil, 0, nil
}

func (s *inPlaceHTMLStub) TrainersIndex(page, pageSize int) ([]oracle2.TrainerIndexRow, int64, error) {
	return nil, 0, errInPlaceHTMLStub
}

var errInPlaceHTMLStub = errStub("in-place HTML stub must not use the legacy trainer index")

type errStub string

func (e errStub) Error() string { return string(e) }

func (s *inPlaceHTMLStub) TrainersInPlaceExport(page, pageSize int, f oracle2.TrainerInPlaceFilters) (oracle2.TrainerInPlaceIndex, error) {
	return oracle2.QueryTrainersInPlaceExport(page, pageSize, f)
}

func (s *inPlaceHTMLStub) TrainersInPlaceFacets() (map[string]int64, map[int64]int64, error) {
	return oracle2.QueryTrainersInPlaceFacets()
}

func (s *inPlaceHTMLStub) TrainersInPlacePG(ctx context.Context) (oracle2.TrainerInPlacePG, error) {
	return s.pg, nil
}

func (s *inPlaceHTMLStub) ZoneNamesFor(ctx context.Context, ids []int64) (map[int64]string, error) {
	return s.names, nil
}

type inPlaceHTMLRow struct {
	id    int64
	name  string
	label string
	zone  *int64
}

func loadInPlaceHTMLRows(t *testing.T, pool *pgxpool.Pool) []inPlaceHTMLRow {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	rows, err := pool.Query(ctx, `SELECT id, COALESCE(name,''), COALESCE(subname,''), zone FROM public.pg_held_oracle_npcs WHERE origin_key = 'held-oracle-v14-20261223' AND snapshot_id = (SELECT max(snapshot_id) FROM public.pg_held_oracle_npcs WHERE origin_key = 'held-oracle-v14-20261223') AND subname ILIKE '%Trainer%' ORDER BY id`)
	if err != nil {
		t.Fatalf("query fixture: %v", err)
	}
	defer rows.Close()
	out := make([]inPlaceHTMLRow, 0, 512)
	for rows.Next() {
		var r inPlaceHTMLRow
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

func buildInPlaceHTMLStub(t *testing.T) *inPlaceHTMLStub {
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
	rows := loadInPlaceHTMLRows(t, pool)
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
	add(246152, "Paladin Trainer", nil)
	for _, id := range []int64{251374, 251376, 254082, 254087, 258930} {
		add(id, "Shaman Trainer", nil)
	}
	zone148 := int64(148)
	add(3702, "Pet Trainer", &zone148)
	pg.Total = int64(len(pg.Labels))
	pg.DistinctNZ = int64(len(pg.Zones))
	return &inPlaceHTMLStub{
		pg: pg,
		names: map[int64]string{
			1519: "Stormwind City", 1537: "Ironforge", 1637: "Orgrimmar", 1638: "Thunder Bluff",
			1497: "Undercity", 1657: "Darnassus", 12: "Elwynn Forest", 40: "Westfall", 148: "Western Plaguelands",
		},
	}
}

func newInPlaceHTMLServer(t *testing.T) (string, func(*httptest.ResponseRecorder, *http.Request)) {
	t.Helper()
	stub := buildInPlaceHTMLStub(t)
	router := platform.NewRouterWithPinger(nil, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(WithIndexStore(r.Context(), stub)))
		})
	}, Routes())
	serve := func(rec *httptest.ResponseRecorder, req *http.Request) {
		router.ServeHTTP(rec, req)
	}
	return "", serve
}

func inPlaceHTMLGet(t *testing.T, serve func(*httptest.ResponseRecorder, *http.Request), target string) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	serve(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec.Code, rec.Body.String()
}

var inPlaceRowID = regexp.MustCompile(`href="/npcs/(\d+)"[^>]*>\[([^\]]*)\]`)

func inPlaceHTMLIDs(t *testing.T, body string) []int64 {
	t.Helper()
	matches := inPlaceRowID.FindAllStringSubmatch(body, -1)
	out := make([]int64, 0, len(matches))
	for _, m := range matches {
		id, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil {
			t.Fatalf("parse npc id %q: %v", m[1], err)
		}
		out = append(out, id)
	}
	return out
}

// tableFragment returns the results table markup so option-list strings in
// the filter form are not mistaken for row cells.
func tableFragment(body string) string {
	start := strings.Index(body, "<tbody")
	if start < 0 {
		return ""
	}
	end := strings.Index(body[start:], "</tbody>")
	if end < 0 {
		return body[start:]
	}
	return body[start : start+end+8]
}

// mainRegion returns the <main>...</main> fragment (chrome nav/build drawers
// live outside it).
func mainRegion(body string) string {
	start := strings.Index(body, "<main")
	if start < 0 {
		return body
	}
	if end := strings.Index(body[start:], "</main>"); end >= 0 {
		return body[start : start+end+7]
	}
	return body[start:]
}

// footerRegion returns the footer fragment holding the provenance drawer.
func footerRegion(body string) string {
	start := strings.Index(body, "<footer")
	if start < 0 {
		return ""
	}
	if end := strings.Index(body[start:], "</footer>"); end >= 0 {
		return body[start : start+end+9]
	}
	return body[start:]
}

func countOccurrences(haystack, needle string) int {
	return len(strings.Split(haystack, needle)) - 1
}

func TestTrainersInPlaceHTMLDisclosureDrawerAndLinks(t *testing.T) {
	_, serve := newInPlaceHTMLServer(t)
	code, body := inPlaceHTMLGet(t, serve, "/trainers/in_place")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %.400s)", code, body)
	}
	for _, want := range []string{
		"oracle-v1.4-2026-12-23", "world:polestar", "1.60.1.71619",
		"298 zoned / 118 zone 0 / 86 NULL", "299/118/85", "14-id divergence",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page missing %q", want)
		}
	}
	// Exactly one collapsed provenance drawer in the footer, and no drawer in
	// the page content (site chrome nav/build drawers are outside <main>).
	if got := countOccurrences(body, `class="prov-drawer"`); got != 1 {
		t.Errorf("prov-drawer count = %d, want 1", got)
	}
	main := mainRegion(body)
	mainDetails := regexp.MustCompile(`(?s)<details[^>]*>`).FindAllString(main, -1)
	if len(mainDetails) != 1 {
		t.Errorf("page content has %d <details> elements, want 1 (only the footer provenance drawer)", len(mainDetails))
	}
	if !strings.HasPrefix(mainDetails[0], `<details class="prov-drawer"`) {
		t.Errorf("the only <details> in the page is not the provenance drawer: %s", mainDetails[0])
	}
	footer := footerRegion(body)
	if got := countOccurrences(footer, `class="prov-drawer"`); got != 1 {
		t.Errorf("footer prov-drawer count = %d, want 1", got)
	}
	if !strings.Contains(footer, "Source ledger") {
		t.Errorf("footer drawer missing the source ledger")
	}
	drawerOpen := regexp.MustCompile(`<details class="prov-drawer"[^>]*\bopen\b`).FindString(body)
	if drawerOpen != "" {
		t.Errorf("provenance drawer must be closed by default, found: %s", drawerOpen)
	}
	if !strings.Contains(body, `id="prov-drawer"`) {
		t.Errorf("page footer is missing #prov-drawer")
	}
	// Every record link is a bracketed [Name] link to /npcs/<id>.
	ids := inPlaceHTMLIDs(t, body)
	if len(ids) == 0 {
		t.Fatalf("no record links rendered")
	}
	if !strings.Contains(body, `[Fixture NPC `) {
		t.Errorf("record names are not rendered in bracket form")
	}
	for _, id := range ids[:10] {
		if !strings.Contains(body, "/npcs/"+strconv.FormatInt(id, 10)) {
			t.Errorf("record link missing for npc %d", id)
		}
	}
	// The disclosure copy names the divergence and the zone-148 id.
	for _, want := range []string{"14", "3702", "148", "251366"} {
		if !strings.Contains(body, want) {
			t.Errorf("disclosure missing %q", want)
		}
	}
}

func TestTrainersInPlaceHTMLFiltersParityAndHonestZero(t *testing.T) {
	_, serve := newInPlaceHTMLServer(t)
	code, body := inPlaceHTMLGet(t, serve, "/trainers/in_place?zone=1519")
	if code != http.StatusOK {
		t.Fatalf("zone=1519 status = %d", code)
	}
	if !strings.Contains(body, "32") {
		t.Errorf("zone=1519 count text missing 32")
	}
	ids := inPlaceHTMLIDs(t, body)
	if len(ids) != 20 {
		t.Errorf("zone=1519 page rows = %d, want 20", len(ids))
	}
	if !strings.Contains(body, "Stormwind City") {
		t.Errorf("zone=1519 page missing zone name")
	}
	// Next-page link is a real href with the filter preserved.
	next := regexp.MustCompile(`rel="next" href="([^"]*page=2[^"]*)"`).FindStringSubmatch(body)
	if len(next) != 2 {
		t.Errorf("zone=1519 page missing a next-page link with page=2")
	} else if !strings.Contains(next[1], "zone=1519") {
		t.Errorf("next-page link lost the zone filter: %s", next[1])
	}
	// Zone 40 is a measured empty: HTTP 200, "0 held labels" + the reason.
	code, body = inPlaceHTMLGet(t, serve, "/trainers/in_place?zone=40")
	if code != http.StatusOK {
		t.Errorf("zone=40 status = %d, want 200 (never 404)", code)
	}
	if !strings.Contains(body, "0 held labels") {
		t.Errorf("zone=40 page missing '0 held labels'")
	}
	if !strings.Contains(body, "zone_has_no_recorded_trainer_labels") {
		t.Errorf("zone=40 page missing the zero reason")
	}
	if !strings.Contains(body, "never a 404") {
		t.Errorf("zone=40 page missing the honest-zero disclaimer")
	}
	if got := len(inPlaceHTMLIDs(t, body)); got != 0 {
		t.Errorf("zone=40 rendered %d record rows, want 0", got)
	}
	// NULL and 0 are distinct: unknown shows the NULL bucket, 0 shows Zone #0.
	code, body = inPlaceHTMLGet(t, serve, "/trainers/in_place?zone=unknown")
	if code != http.StatusOK {
		t.Fatalf("zone=unknown status = %d", code)
	}
	if !strings.Contains(body, "Unmapped positions") {
		t.Errorf("zone=unknown page missing the Unmapped positions bucket")
	}
	if strings.Contains(tableFragment(body), "Zone #0") {
		t.Errorf("zone=unknown results table unexpectedly shows Zone #0")
	}
	code, body = inPlaceHTMLGet(t, serve, "/trainers/in_place?zone=0")
	if code != http.StatusOK {
		t.Fatalf("zone=0 status = %d", code)
	}
	if !strings.Contains(body, "Zone #0") {
		t.Errorf("zone=0 page missing Zone #0")
	}
	if strings.Contains(tableFragment(body), "Unmapped positions") {
		t.Errorf("zone=0 results table unexpectedly shows Unmapped positions")
	}
	// Filtered empty (a label that does not exist) is distinct from the zero.
	code, body = inPlaceHTMLGet(t, serve, "/trainers/in_place?label=No%20Such%20Trainer")
	if code != http.StatusOK {
		t.Fatalf("filtered-empty status = %d", code)
	}
	if !strings.Contains(body, "0 rows") {
		t.Errorf("filtered-empty page missing '0 rows'")
	}
	if !strings.Contains(body, "Clear the filters or choose another zone") {
		t.Errorf("filtered-empty page missing the clear-filters hint")
	}
}

func TestTrainersInPlaceHTMLValidationAndOutOfRange(t *testing.T) {
	_, serve := newInPlaceHTMLServer(t)
	code, _ := inPlaceHTMLGet(t, serve, "/trainers/in_place?zone=abc")
	if code != http.StatusBadRequest {
		t.Errorf("zone=abc status = %d, want 400", code)
	}
	code, _ = inPlaceHTMLGet(t, serve, "/trainers/in_place?zone=1.5")
	if code != http.StatusBadRequest {
		t.Errorf("zone=1.5 status = %d, want 400", code)
	}
	// A page past the end is an honest 404 with a link back to the last page,
	// not a fake result set.
	code, body := inPlaceHTMLGet(t, serve, "/trainers/in_place?zone=1519&page=99")
	if code != http.StatusNotFound {
		t.Errorf("page=99 status = %d, want 404", code)
	}
	if !strings.Contains(body, "Page not available") {
		t.Errorf("out-of-range page missing the 'Page not available' state")
	}
	// The form is a GET form with a real action, so it works without JS.
	code, body = inPlaceHTMLGet(t, serve, "/trainers/in_place")
	if code != http.StatusOK {
		t.Fatalf("baseline status = %d", code)
	}
	if !strings.Contains(body, `method="get"`) || !strings.Contains(body, `action="/trainers/in_place"`) {
		t.Errorf("filters are not a native GET form")
	}
	if !strings.Contains(body, `<nav class="flex items-center gap-3 text-xs" aria-label="Pages">`) {
		t.Errorf("pagination is not a nav of links")
	}
	if !strings.Contains(body, "JavaScript off") {
		t.Errorf("page missing the JS-off noscript note")
	}
}

type inPlaceAPIStub struct {
	pg    oracle2.TrainerInPlacePG
	names map[int64]string
}

func (s *inPlaceAPIStub) TrainersInPlaceExport(page, pageSize int, f oracle2.TrainerInPlaceFilters) (oracle2.TrainerInPlaceIndex, error) {
	return oracle2.QueryTrainersInPlaceExport(page, pageSize, f)
}

func (s *inPlaceAPIStub) TrainersInPlaceFacets() (map[string]int64, map[int64]int64, error) {
	return oracle2.QueryTrainersInPlaceFacets()
}

func (s *inPlaceAPIStub) TrainersInPlacePG(ctx context.Context) (oracle2.TrainerInPlacePG, error) {
	return s.pg, nil
}

func (s *inPlaceAPIStub) ZoneNamesFor(ctx context.Context, ids []int64) (map[int64]string, error) {
	return s.names, nil
}

func TestTrainersInPlaceHTMLAPIRowParity(t *testing.T) {
	_, htmlServe := newInPlaceHTMLServer(t)
	stub := buildInPlaceHTMLStub(t)
	apiRouter := platform.NewRouter(nil, apiv1.Routes())
	apiServe := func(rec *httptest.ResponseRecorder, req *http.Request) {
		apiRouter.ServeHTTP(rec, req.WithContext(apiv1.WithTrainersInPlaceStore(req.Context(), stub)))
	}
	for _, q := range []string{"?zone=1519&page_size=20", "?zone=unknown&page_size=20", "?zone=0&page=2&page_size=20", "?label=mining%20trainer&page_size=20&page=2"} {
		_, htmlBody := inPlaceHTMLGet(t, htmlServe, "/trainers/in_place"+q)
		rec := httptest.NewRecorder()
		apiServe(rec, httptest.NewRequest(http.MethodGet, "/api/v1/trainers/in_place"+q, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("API %s status = %d", q, rec.Code)
		}
		var body struct {
			Total int64            `json:"total"`
			Rows  []map[string]any `json:"rows"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("API %s invalid JSON: %v", q, err)
		}
		htmlIDs := inPlaceHTMLIDs(t, htmlBody)
		if len(htmlIDs) != len(body.Rows) {
			t.Errorf("%s: HTML rows %d != API rows %d", q, len(htmlIDs), len(body.Rows))
			continue
		}
		for i := range htmlIDs {
			if htmlIDs[i] != int64(body.Rows[i]["npc_id"].(float64)) {
				t.Errorf("%s: row %d id %d != API %v", q, i, htmlIDs[i], body.Rows[i]["npc_id"])
			}
		}
	}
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
