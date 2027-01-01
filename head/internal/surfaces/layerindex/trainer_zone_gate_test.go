package layerindex

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/apiv1"
)

// This is the gate for /trainers?zone= and /api/v1/trainers?zone=.
// It builds a private held-sidecar-shaped PG fixture (real trainer/ui_map
// rows on ORACLE2_TRAINERS_TEST_PG_DSN, skipped when unset), serves the real HTML and API routers, and
// checks the filter, the unknown sentinel, 400 validation, negative zones, the
// empty zone, pagination parity, the negative control, and the /vendors
// non-regression (no filter control, unchanged rows).

// zoneGateOrigin is the exact held producer origin the sidecar fixture
// seeds under (production readers filter on it plus the latest snapshot).
const zoneGateOrigin = "held-oracle-v14-20261223"

// zoneGateFixtureRows copies the held export's positional and non-positional
// trainer rows plus three edge trainers: 997 sits on a ui_map that maps to two
// areas (777/778), 998 has a position on an unmapped ui_map, and 999 has
// positions in two areas (12 and 1497).
const zoneGateFixtureRows = `
INSERT INTO oracle_trainers (npc_id,name_oracle,eg_present,trainer_type,tradeskill,services_count,sources_players,last_seen,positions_json,cjber_class,cjber_trainer_index,cjber_sets_json) VALUES (927,'Brother Wilhelm',1,0,0,147,1,'2026-12-19','[{"instance": 0, "mapX": 0.411, "mapY": 0.6595, "uiMap": 1429, "worldX": -9466, "worldY": 109}]','PALADIN',2,NULL);
INSERT INTO oracle_trainers (npc_id,name_oracle,eg_present,trainer_type,tradeskill,services_count,sources_players,last_seen,positions_json,cjber_class,cjber_trainer_index,cjber_sets_json) VALUES (1430,'Tomas',1,2,1,10,1,'2026-12-19','[{"instance": 0, "mapX": 0.4429, "mapY": 0.66, "uiMap": 1429, "worldX": -9467.2, "worldY": -1.9}]',NULL,NULL,'[9]');
INSERT INTO oracle_trainers (npc_id,name_oracle,eg_present,trainer_type,tradeskill,services_count,sources_players,last_seen,positions_json,cjber_class,cjber_trainer_index,cjber_sets_json) VALUES (2492,'Lexington Mortaim',1,0,0,2,1,'2026-12-19','[{"instance": 0, "mapX": 0.8404, "mapY": 0.1592, "uiMap": 1458, "worldX": 1776, "worldY": 66.9}]','MAGE',10,NULL);
INSERT INTO oracle_trainers (npc_id,name_oracle,eg_present,trainer_type,tradeskill,services_count,sources_players,last_seen,positions_json,cjber_class,cjber_trainer_index,cjber_sets_json) VALUES (3047,'Archmage Shymm',1,0,0,161,1,'2026-12-19','[{"instance": 1, "mapX": 0.225, "mapY": 0.1498, "uiMap": 1456, "worldX": -954.2, "worldY": 281.8}]','MAGE',11,NULL);
INSERT INTO oracle_trainers (npc_id,name_oracle,eg_present,trainer_type,tradeskill,services_count,sources_players,last_seen,positions_json,cjber_class,cjber_trainer_index,cjber_sets_json) VALUES (4568,'Anastasia Hartwell',1,0,0,161,1,'2026-12-19','[{"instance": 0, "mapX": 0.85, "mapY": 0.1053, "uiMap": 1458, "worldX": 1810.5, "worldY": 57.7}]','MAGE',17,NULL);
INSERT INTO oracle_trainers (npc_id,name_oracle,eg_present,trainer_type,tradeskill,services_count,sources_players,last_seen,positions_json,cjber_class,cjber_trainer_index,cjber_sets_json) VALUES (4732,'Randal Hunter',1,0,0,2,1,'2026-12-20','[{"instance": 0, "mapX": 0.843, "mapY": 0.6489, "uiMap": 1429, "worldX": -9441.6, "worldY": -1390.4}]',NULL,NULL,NULL);
INSERT INTO oracle_trainers (npc_id,name_oracle,eg_present,trainer_type,tradeskill,services_count,sources_players,last_seen,positions_json,cjber_class,cjber_trainer_index,cjber_sets_json) VALUES (4773,'Velma Warnam',1,0,0,2,1,'2026-12-19','[{"instance": 0, "mapX": 0.6016, "mapY": 0.5256, "uiMap": 1420, "worldX": 2254.3, "worldY": 315.1}]',NULL,NULL,NULL);
INSERT INTO oracle_trainers (npc_id,name_oracle,eg_present,trainer_type,tradeskill,services_count,sources_players,last_seen,positions_json,cjber_class,cjber_trainer_index,cjber_sets_json) VALUES (5484,'Brother Benjamin',1,0,0,164,1,'2026-12-20','[{"instance": 0, "mapX": 0.5194, "mapY": 0.4715, "uiMap": 1453, "worldX": -8542, "worldY": 820.5}, {"instance": 0, "mapX": 0.5085, "mapY": 0.4506, "uiMap": 1453, "worldX": -8517.8, "worldY": 839.4}]','PRIEST',24,NULL);
INSERT INTO oracle_trainers (npc_id,name_oracle,eg_present,trainer_type,tradeskill,services_count,sources_players,last_seen,positions_json,cjber_class,cjber_trainer_index,cjber_sets_json) VALUES (5957,'Birgitte Cranston',1,0,0,2,1,'2026-12-19','[{"instance": 1, "mapX": 0.2218, "mapY": 0.1722, "uiMap": 1456, "worldX": -969.8, "worldY": 285.2}]','MAGE',28,NULL);
INSERT INTO oracle_trainers (npc_id,name_oracle,eg_present,trainer_type,tradeskill,services_count,sources_players,last_seen,positions_json,cjber_class,cjber_trainer_index,cjber_sets_json) VALUES (5958,'Thuul',1,0,0,2,1,'2026-12-19','[{"instance": 1, "mapX": 0.3851, "mapY": 0.8548, "uiMap": 1454, "worldX": 1474.3, "worldY": -4220.8}]','MAGE',29,NULL);
INSERT INTO oracle_trainers (npc_id,name_oracle,eg_present,trainer_type,tradeskill,services_count,sources_players,last_seen,positions_json,cjber_class,cjber_trainer_index,cjber_sets_json) VALUES (11031,'Franklin Lloyd',1,2,1,34,1,'2026-12-19','[{"instance": 0, "mapX": 0.7616, "mapY": 0.7459, "uiMap": 1458, "worldX": 1400.5, "worldY": 142.6}, {"instance": 0, "mapX": 0.7567, "mapY": 0.7403, "uiMap": 1458, "worldX": 1404.1, "worldY": 147.2}]',NULL,NULL,'[22,23,24]');
INSERT INTO oracle_trainers (npc_id,name_oracle,eg_present,trainer_type,tradeskill,services_count,sources_players,last_seen,positions_json,cjber_class,cjber_trainer_index,cjber_sets_json) VALUES (11865,'Buliwyf Stonehand',1,0,0,6,1,'2026-12-19','[{"instance": 0, "mapX": 0.6143, "mapY": 0.8926, "uiMap": 1455, "worldX": -5040.2, "worldY": -1199.3}]',NULL,NULL,NULL);
INSERT INTO oracle_trainers (npc_id,name_oracle,eg_present,trainer_type,tradeskill,services_count,sources_players,last_seen,positions_json,cjber_class,cjber_trainer_index,cjber_sets_json) VALUES (251389,'Akeri Duskblade',1,0,0,5,1,'2026-12-21','[{"instance": 2991, "mapX": 0.4372, "mapY": 0.243, "uiMap": 2521, "worldX": 4055, "worldY": 1799.3}]',NULL,NULL,NULL);
INSERT INTO oracle_trainers (npc_id,name_oracle,eg_present,trainer_type,tradeskill,services_count,sources_players,last_seen,positions_json,cjber_class,cjber_trainer_index,cjber_sets_json) VALUES (252389,'Quel''ana Quickgale',1,0,0,124,1,'2026-12-20','[{"instance": 2991, "mapX": 0.5962, "mapY": 0.7269, "uiMap": 2521, "worldX": 2260.8, "worldY": 914.7}]',NULL,NULL,NULL);
INSERT INTO oracle_trainers (npc_id,name_oracle,eg_present,trainer_type,tradeskill,services_count,sources_players,last_seen,positions_json,cjber_class,cjber_trainer_index,cjber_sets_json) VALUES (254411,'Quel''dora Quickgale',1,0,0,45,1,'2026-12-20','[{"instance": 2991, "mapX": 0.5964, "mapY": 0.7257, "uiMap": 2521, "worldX": 2265.3, "worldY": 913.6}]',NULL,NULL,NULL);
INSERT INTO oracle_trainers (npc_id,name_oracle,eg_present,trainer_type,tradeskill,services_count,sources_players,last_seen,positions_json,cjber_class,cjber_trainer_index,cjber_sets_json) VALUES (198,'Khelden Bremen',0,NULL,NULL,NULL,NULL,NULL,NULL,'MAGE',0,NULL);
INSERT INTO oracle_trainers (npc_id,name_oracle,eg_present,trainer_type,tradeskill,services_count,sources_players,last_seen,positions_json,cjber_class,cjber_trainer_index,cjber_sets_json) VALUES (223,'Dan Golthas',0,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,'[1,3]');
INSERT INTO oracle_trainers (npc_id,name_oracle,eg_present,trainer_type,tradeskill,services_count,sources_players,last_seen,positions_json,cjber_class,cjber_trainer_index,cjber_sets_json) VALUES (313,'Theocritus',0,NULL,NULL,NULL,NULL,NULL,NULL,'MAGE',1,NULL);
INSERT INTO oracle_trainers (npc_id,name_oracle,eg_present,trainer_type,tradeskill,services_count,sources_players,last_seen,positions_json,cjber_class,cjber_trainer_index,cjber_sets_json) VALUES (328,'Zaldimar Wefhellt',0,NULL,NULL,NULL,NULL,NULL,NULL,'MAGE',2,NULL);
INSERT INTO oracle_trainers (npc_id,name_oracle,eg_present,trainer_type,tradeskill,services_count,sources_players,last_seen,positions_json,cjber_class,cjber_trainer_index,cjber_sets_json) VALUES (373,'Murak Winterborn',0,NULL,NULL,NULL,NULL,NULL,NULL,'SHAMAN',0,NULL);
INSERT INTO oracle_trainers (npc_id,name_oracle,eg_present,trainer_type,tradeskill,services_count,sources_players,last_seen,positions_json,cjber_class,cjber_trainer_index,cjber_sets_json) VALUES (997,'Dual Area Trainer',1,0,0,2,1,'2026-12-19','[{"instance":0,"mapX":0.5,"mapY":0.5,"uiMap":999998,"worldX":0,"worldY":0}]',NULL,NULL,NULL);
INSERT INTO oracle_trainers (npc_id,name_oracle,eg_present,trainer_type,tradeskill,services_count,sources_players,last_seen,positions_json,cjber_class,cjber_trainer_index,cjber_sets_json) VALUES (998,'Unmapped Position Trainer',1,0,0,2,1,'2026-12-19','[{"instance":0,"mapX":0.5,"mapY":0.5,"uiMap":999999,"worldX":0,"worldY":0}]',NULL,NULL,NULL);
INSERT INTO oracle_trainers (npc_id,name_oracle,eg_present,trainer_type,tradeskill,services_count,sources_players,last_seen,positions_json,cjber_class,cjber_trainer_index,cjber_sets_json) VALUES (999,'Cross Zone Trainer',1,0,0,2,1,'2026-12-19','[{"instance":0,"mapX":0.5,"mapY":0.5,"uiMap":1429,"worldX":0,"worldY":0},{"instance":0,"mapX":0.6,"mapY":0.6,"uiMap":1458,"worldX":1,"worldY":2}]',NULL,NULL,NULL);
INSERT INTO oracle_zone_levels (area_id, ui_map_id) VALUES (12, 1429);
INSERT INTO oracle_zone_levels (area_id, ui_map_id) VALUES (1497, 1458);
INSERT INTO oracle_zone_levels (area_id, ui_map_id) VALUES (1638, 1456);
INSERT INTO oracle_zone_levels (area_id, ui_map_id) VALUES (85, 1420);
INSERT INTO oracle_zone_levels (area_id, ui_map_id) VALUES (1519, 1453);
INSERT INTO oracle_zone_levels (area_id, ui_map_id) VALUES (1637, 1454);
INSERT INTO oracle_zone_levels (area_id, ui_map_id) VALUES (1537, 1455);
INSERT INTO oracle_zone_levels (area_id, ui_map_id) VALUES (16593, 2521);
INSERT INTO oracle_zone_levels (area_id, ui_map_id) VALUES (777, 999998);
INSERT INTO oracle_zone_levels (area_id, ui_map_id) VALUES (778, 999998);
`

// buildTrainerZoneFixture seeds zoneGateFixtureRows into the PG sidecars
// under a fresh snapshot for the held origin (latest-snapshot-wins in the
// production readers) and registers cleanup asserting exact deleted counts:
// 23 trainer rows, 10 zone_levels rows, then the snapshot row itself.
func buildTrainerZoneFixture(t *testing.T) string {
	t.Helper()
	pool := openHeldTrainersTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	token := fmt.Sprintf("%d-%d", os.Getpid(), time.Now().UnixNano())
	sum := sha256.Sum256([]byte(token))
	var snapshotID int64
	if err := pool.QueryRow(ctx, `INSERT INTO public.source_snapshots (origin_key, source_commit, client_build, file_path, file_sha256, parser_version, row_count) VALUES ($1, '', '1.60.1.71619', $2, $3, 'test', 33) RETURNING snapshot_id`, zoneGateOrigin, "/tmp/held-trainers-zone-"+token, hex.EncodeToString(sum[:])).Scan(&snapshotID); err != nil {
		t.Fatalf("create fixture snapshot: %v", err)
	}
	t.Cleanup(func() {
		cctx, ccancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer ccancel()
		for _, tc := range []struct {
			table string
			want  int64
		}{
			{"public.pg_held_oracle_trainers", 23},
			{"public.pg_held_oracle_zone_levels", 10},
		} {
			ct, err := pool.Exec(cctx, `DELETE FROM `+tc.table+` WHERE snapshot_id = $1`, snapshotID)
			if err != nil {
				t.Errorf("cleanup %s: %v", tc.table, err)
			} else if ct.RowsAffected() != tc.want {
				t.Errorf("cleanup %s deleted %d rows, want %d seeded", tc.table, ct.RowsAffected(), tc.want)
			}
		}
		ct, err := pool.Exec(cctx, `DELETE FROM public.source_snapshots WHERE snapshot_id = $1`, snapshotID)
		if err != nil {
			t.Errorf("cleanup snapshot: %v", err)
		} else if ct.RowsAffected() != 1 {
			t.Errorf("cleanup snapshot deleted %d rows, want 1", ct.RowsAffected())
		}
	})

	for _, line := range strings.Split(strings.TrimSpace(zoneGateFixtureRows), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		stmt := line
		switch {
		case strings.HasPrefix(stmt, "INSERT INTO oracle_trainers"):
			stmt = strings.Replace(stmt, "INSERT INTO oracle_trainers (npc_id,", "INSERT INTO public.pg_held_oracle_trainers (origin_key, snapshot_id, npc_id,", 1)
			stmt = strings.Replace(stmt, "cjber_sets_json) VALUES (", "cjber_sets_json, rules_version) VALUES ('"+zoneGateOrigin+"', $1, ", 1)
			stmt = strings.TrimSuffix(stmt, ");") + ", 'test');"
		case strings.HasPrefix(stmt, "INSERT INTO oracle_zone_levels"):
			stmt = strings.Replace(stmt, "INSERT INTO oracle_zone_levels (area_id, ui_map_id) VALUES (",
				"INSERT INTO public.pg_held_oracle_zone_levels (origin_key, snapshot_id, area_id, ui_map_id, min_level, max_level, method, derivation, label, attribution, tier, formula, sample_n, inputs_json, source_commit, source_build, retrieved_at, rules_version) VALUES ('"+zoneGateOrigin+"', $1, ", 1)
			stmt = strings.TrimSuffix(stmt, ");") + ", 0, 0, '', '', '', '', '', '', 0, '{}', '', '', '', 'test');"
		default:
			t.Fatalf("unhandled fixture row: %s", stmt)
		}
		if _, err := pool.Exec(ctx, stmt, snapshotID); err != nil {
			t.Fatalf("seed fixture row %q: %v", stmt, err)
		}
	}
	return fmt.Sprint(snapshotID)
}

// zoneGateStore satisfies the layerindex IndexStore (with the optional union and
// zone-membership hooks) and the apiv1 Store (BuildInfo plus the embedded nil
// interface; the trainer detail route only calls BuildInfo and the held oracle).
type zoneGateStore struct {
	apiv1.Store
	meta        oracle2.BuildMeta
	build       apiv1.BuildInfo
	vendorRows  []oracle2.VendorIndexRow
	vendorTotal int64
}

func (s *zoneGateStore) BuildMeta(context.Context) (oracle2.BuildMeta, error) { return s.meta, nil }

func (s *zoneGateStore) BuildInfo(context.Context) (apiv1.BuildInfo, error) { return s.build, nil }

func (s *zoneGateStore) VendorsIndex(context.Context, int, int) ([]oracle2.VendorIndexRow, int64, error) {
	return s.vendorRows, s.vendorTotal, nil
}

func (s *zoneGateStore) TrainersIndex(page, pageSize int) ([]oracle2.TrainerIndexRow, int64, error) {
	return nil, 0, fmt.Errorf("zone gate: legacy thin TrainersIndex must not be used")
}

func (s *zoneGateStore) TrainersUnion(page, pageSize int) (*oracle2.TrainerIndexAPI, error) {
	return oracle2.QueryTrainersIndexAPI(page, pageSize)
}

func (s *zoneGateStore) TrainerZoneMembership() (map[int64]map[int64]struct{}, error) {
	return oracle2.QueryTrainerZoneMembership()
}

func newZoneGateServers(t *testing.T, store *zoneGateStore) (string, string) {
	t.Helper()
	htmlHandler := platform.NewRouterWithPinger(nil, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(WithIndexStore(r.Context(), store)))
		})
	}, Routes())
	apiBase := platform.NewRouter(nil, apiv1.Routes())
	apiHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		apiBase.ServeHTTP(w, r.WithContext(apiv1.WithStore(r.Context(), store)))
	})
	htmlSrv := httptest.NewServer(htmlHandler)
	apiSrv := httptest.NewServer(apiHandler)
	t.Cleanup(htmlSrv.Close)
	t.Cleanup(apiSrv.Close)
	return htmlSrv.URL, apiSrv.URL
}

type zoneGateAPIPage struct {
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
	Rows     []struct {
		NPCID int64 `json:"npc_id"`
	} `json:"rows"`
	Groups struct {
		Recorded   int64 `json:"recorded"`
		Union      int64 `json:"union"`
		CjberUnion int64 `json:"cjber_union"`
	} `json:"groups"`
}

func zoneGateGet(t *testing.T, base, path string) (int, string) {
	t.Helper()
	resp, err := http.Get(base + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read GET %s: %v", path, err)
	}
	return resp.StatusCode, string(body)
}

func zoneGateFetchAPIPage(t *testing.T, base, path string) zoneGateAPIPage {
	t.Helper()
	code, body := zoneGateGet(t, base, path)
	if code != http.StatusOK {
		t.Fatalf("GET %s status = %d, want 200; body = %.400s", path, code, body)
	}
	var page zoneGateAPIPage
	if err := json.Unmarshal([]byte(body), &page); err != nil {
		t.Fatalf("decode GET %s: %v; body = %.400s", path, err, body)
	}
	return page
}

func zoneGateHTMLIDs(t *testing.T, base, path string) []int64 {
	t.Helper()
	code, body := zoneGateGet(t, base, path)
	if code != http.StatusOK {
		t.Fatalf("GET %s status = %d, want 200; body = %.400s", path, code, body)
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse GET %s: %v", path, err)
	}
	ids := make([]int64, 0, 64)
	doc.Find("table.sources-table tbody tr").Each(func(_ int, s *goquery.Selection) {
		href, ok := s.Find("a").First().Attr("href")
		if !ok {
			t.Fatalf("GET %s: row without a link: %s", path, s.Text())
		}
		id, err := strconv.ParseInt(strings.TrimPrefix(href, "/trainers/"), 10, 64)
		if err != nil {
			t.Fatalf("GET %s: row link %q is not a trainer id", path, href)
		}
		ids = append(ids, id)
	})
	return ids
}

type zoneGateDetail struct {
	Recorded *struct {
		Positions []map[string]any `json:"positions"`
	} `json:"recorded"`
}

func zoneGateDetailPositions(t *testing.T, base string, npcID int64) []map[string]any {
	t.Helper()
	code, body := zoneGateGet(t, base, fmt.Sprintf("/api/v1/trainers/%d", npcID))
	if code != http.StatusOK {
		t.Fatalf("GET /api/v1/trainers/%d status = %d, want 200; body = %.400s", npcID, code, body)
	}
	var detail zoneGateDetail
	if err := json.Unmarshal([]byte(body), &detail); err != nil {
		t.Fatalf("decode /api/v1/trainers/%d: %v", npcID, err)
	}
	if detail.Recorded == nil {
		return nil
	}
	return detail.Recorded.Positions
}

// zoneGatePositionZoneID returns the position's mapped area and whether it has
// one. A null/absent zone_id is unmapped, never 0.
func zoneGatePositionZoneID(pos map[string]any) (int64, bool) {
	raw, ok := pos["zone_id"]
	if !ok || raw == nil {
		return 0, false
	}
	switch v := raw.(type) {
	case float64:
		return int64(v), true
	case json.Number:
		n, err := v.Int64()
		return n, err == nil
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		return n, err == nil
	case int64:
		return v, true
	}
	return 0, false
}

func zoneGateSortedIDs(ids []int64) []int64 {
	out := append([]int64(nil), ids...)
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func zoneGateEqualIDs(t *testing.T, label string, got, want []int64) {
	t.Helper()
	gotSorted, wantSorted := zoneGateSortedIDs(got), zoneGateSortedIDs(want)
	if !reflect.DeepEqual(gotSorted, wantSorted) {
		t.Errorf("%s ids = %v, want %v", label, gotSorted, wantSorted)
	}
}

// TestTrainersZoneFilterHermeticGate exercises the real /trainers HTML and
// /api/v1/trainers JSON on a private held-oracle-shaped fixture.
func TestTrainersZoneFilterHermeticGate(t *testing.T) {
	buildTrainerZoneFixture(t)
	store := &zoneGateStore{
		meta:        oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		build:       apiv1.BuildInfo{Version: "1.60.1.71619", BuildKey: "test", Locale: "enUS", Source: "test", HotfixStatus: "not_recorded", StatementCount: 573612},
		vendorRows:  []oracle2.VendorIndexRow{{NPCID: 10, Name: strptr("Susan"), EntriesCount: 4, DistinctItems: 3, Visits: int64ptr(5), Sources: int64ptr(2), LastSeen: strptr("2026-12-19"), Layer: "world:eglink"}},
		vendorTotal: 1,
	}
	htmlBase, apiBase := newZoneGateServers(t, store)

	t.Run("area filter matches by mapped position and keeps the union row set", func(t *testing.T) {
		const zone = "12"
		want := []int64{927, 1430, 4732, 999} // 999 also has a 1497 position
		htmlIDs := zoneGateHTMLIDs(t, htmlBase, "/trainers?zone="+zone)
		zoneGateEqualIDs(t, "HTML /trainers?zone=12", htmlIDs, want)

		apiPage := zoneGateFetchAPIPage(t, apiBase, "/api/v1/trainers?zone="+zone)
		if apiPage.Total != int64(len(want)) {
			t.Errorf("API total = %d, want %d", apiPage.Total, len(want))
		}
		zoneGateEqualIDs(t, "API /api/v1/trainers?zone=12", apiPageRows(apiPage), want)
		if apiPage.Groups.Union != apiPage.Total {
			t.Errorf("API filtered groups.union = %d, want total %d", apiPage.Groups.Union, apiPage.Total)
		}
		if apiPage.Groups.Recorded != apiPage.Total {
			t.Errorf("API filtered groups.recorded = %d, want %d (all four are EG-recorded)", apiPage.Groups.Recorded, apiPage.Total)
		}

		// Every HTML row is verified in the zone through the detail API positions
		// and the held ui_map -> area mapping (999's 1429 position maps to 12).
		for _, id := range want {
			positions := zoneGateDetailPositions(t, apiBase, id)
			mapped := false
			for _, pos := range positions {
				if zoneID, ok := zoneGatePositionZoneID(pos); ok && zoneID == 12 {
					mapped = true
					break
				}
			}
			if !mapped {
				t.Errorf("trainer %d returned by zone=12 has no position mapped to area 12 (positions: %s)", id, zoneGatePositionsString(positions))
			}
		}

		// Negative control: cross-zone trainers never leak into zone=12.
		for _, id := range []int64{2492, 4568, 11031, 3047, 5957, 251389, 252389, 254411, 4773, 5484, 5958, 11865, 997} {
			for _, page := range [][]int64{htmlIDs, apiPageRows(apiPage)} {
				for _, got := range page {
					if got == id {
						t.Errorf("zone=12 returned zone-1497/other trainer %d (negative control failed)", id)
					}
				}
			}
		}
		// 999 legitimately spans 12 and 1497: it appears in both filters.
		zone1497 := zoneGateHTMLIDs(t, htmlBase, "/trainers?zone=1497")
		zoneGateEqualIDs(t, "HTML /trainers?zone=1497", zone1497, []int64{2492, 4568, 11031, 999})
	})

	t.Run("pagination parity preserves zone and totals", func(t *testing.T) {
		first := "/trainers?zone=12&page_size=2"
		page1 := zoneGateHTMLIDs(t, htmlBase, first)
		if len(page1) != 2 {
			t.Fatalf("HTML zone=12 page_size=2 page 1 has %d rows, want 2", len(page1))
		}
		apiPage := zoneGateFetchAPIPage(t, apiBase, "/api/v1/trainers?zone=12&page_size=2")
		if apiPage.Total != 4 || apiPage.PageSize != 2 {
			t.Errorf("API page totals = total %d/page_size %d, want 4/2", apiPage.Total, apiPage.PageSize)
		}
		zoneGateEqualIDs(t, "API zone=12 page_size=2 page 1", apiPageRows(apiPage), page1)

		code, body := zoneGateGet(t, htmlBase, first)
		if code != http.StatusOK {
			t.Fatalf("GET %s status = %d", first, code)
		}
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
		if err != nil {
			t.Fatalf("parse HTML: %v", err)
		}
		next, ok := doc.Find(`nav.pager a[rel="next"]`).Attr("href")
		if !ok {
			t.Fatal("zone=12 page 1 missing Next link")
		}
		u, err := url.Parse(next)
		if err != nil {
			t.Fatalf("parse Next href %q: %v", next, err)
		}
		if got := u.Query().Get("zone"); got != "12" {
			t.Errorf("Next href zone = %q, want 12", got)
		}
		if got := u.Query().Get("page"); got != "2" {
			t.Errorf("Next href page = %q, want 2", got)
		}
		if got := u.Query().Get("page_size"); got != "2" {
			t.Errorf("Next href page_size = %q, want 2", got)
		}
		page2 := zoneGateHTMLIDs(t, htmlBase, next)
		if len(page2) != 2 {
			t.Fatalf("HTML zone=12 page 2 has %d rows, want 2", len(page2))
		}
		union := append(append([]int64(nil), page1...), page2...)
		zoneGateEqualIDs(t, "HTML zone=12 pages union", union, []int64{927, 1430, 4732, 999})
		page2API := zoneGateFetchAPIPage(t, apiBase, "/api/v1/trainers?zone=12&page=2&page_size=2")
		zoneGateEqualIDs(t, "API zone=12 page 2", apiPageRows(page2API), page2)
		if page2API.Total != 4 {
			t.Errorf("API page 2 total = %d, want 4", page2API.Total)
		}
	})

	t.Run("unknown matches only trainers with no position mapped to any area", func(t *testing.T) {
		want := []int64{198, 223, 313, 328, 373, 998} // 998 has a position on an unmapped ui_map
		htmlIDs := zoneGateHTMLIDs(t, htmlBase, "/trainers?zone=unknown")
		zoneGateEqualIDs(t, "HTML /trainers?zone=unknown", htmlIDs, want)
		apiPage := zoneGateFetchAPIPage(t, apiBase, "/api/v1/trainers?zone=unknown")
		if apiPage.Total != int64(len(want)) {
			t.Errorf("API unknown total = %d, want %d", apiPage.Total, len(want))
		}
		zoneGateEqualIDs(t, "API /api/v1/trainers?zone=unknown", apiPageRows(apiPage), want)

		// 998 has one position but no mapped area: its zone_id must be null,
		// never 0 and never a leaked mapped area.
		positions := zoneGateDetailPositions(t, apiBase, 998)
		if len(positions) != 1 {
			t.Fatalf("trainer 998 positions = %d, want 1", len(positions))
		}
		if zoneID, ok := zoneGatePositionZoneID(positions[0]); ok || zoneID != 0 {
			t.Errorf("trainer 998 position zone_id = %d (present=%v), want null/unmapped", zoneID, ok)
		}
		// No mapped trainer leaks into unknown.
		for _, id := range []int64{927, 1430, 4732, 999, 2492, 997} {
			for _, page := range [][]int64{htmlIDs, apiPageRows(apiPage)} {
				for _, got := range page {
					if got == id {
						t.Errorf("zone=unknown leaked mapped trainer %d", id)
					}
				}
			}
		}
		// The sentinel is not over-broad: 927 maps to 12 only.
		for _, pos := range zoneGateDetailPositions(t, apiBase, 927) {
			if zoneID, ok := zoneGatePositionZoneID(pos); !ok || zoneID != 12 {
				t.Errorf("trainer 927 position zone_id = %d (present=%v), want 12", zoneID, ok)
			}
		}
	})

	t.Run("invalid zone is 400 invalid_filter and negatives are valid", func(t *testing.T) {
		for _, target := range []string{"/trainers?zone=abc", "/trainers?zone=12x"} {
			code, body := zoneGateGet(t, htmlBase, target)
			if code != http.StatusBadRequest {
				t.Errorf("GET %s status = %d, want 400; body = %.300s", target, code, body)
			}
			if !strings.Contains(body, "invalid_filter") {
				t.Errorf("GET %s body missing invalid_filter: %.300s", target, body)
			}
		}
		code, body := zoneGateGet(t, apiBase, "/api/v1/trainers?zone=abc")
		if code != http.StatusBadRequest {
			t.Errorf("GET /api/v1/trainers?zone=abc status = %d, want 400", code)
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(body), &payload); err != nil {
			t.Fatalf("API invalid zone body is not JSON: %v", err)
		}
		if payload["error"] != "invalid_filter" {
			t.Errorf("API invalid zone error = %v, want invalid_filter", payload["error"])
		}

		// Negative ids are valid filter values: no matches, 200 empty (not 400).
		for _, target := range []string{"/trainers?zone=-1", "/api/v1/trainers?zone=-1"} {
			if strings.HasPrefix(target, "/trainers") {
				code, body := zoneGateGet(t, htmlBase, target)
				if code != http.StatusOK {
					t.Errorf("GET %s status = %d, want 200 (negative is a valid filter)", target, code)
				}
				if !strings.Contains(body, "No trainers match these filters.") {
					t.Errorf("GET %s missing honest empty note: %.300s", target, body)
				}
			} else {
				page := zoneGateFetchAPIPage(t, apiBase, target)
				if page.Total != 0 || len(page.Rows) != 0 {
					t.Errorf("API %s = total %d rows %d, want 0/0", target, page.Total, len(page.Rows))
				}
			}
		}

		// A real area with no trainers in the fixture: 200 empty, not 503.
		code, body = zoneGateGet(t, htmlBase, "/trainers?zone=1")
		if code != http.StatusOK {
			t.Errorf("GET /trainers?zone=1 status = %d, want 200 (zero matches, layer available)", code)
		}
		if !strings.Contains(body, "No trainers match these filters.") {
			t.Errorf("GET /trainers?zone=1 missing honest empty note: %.300s", body)
		}
		page := zoneGateFetchAPIPage(t, apiBase, "/api/v1/trainers?zone=1")
		if page.Total != 0 || len(page.Rows) != 0 {
			t.Errorf("API zone=1 = total %d rows %d, want 0/0", page.Total, len(page.Rows))
		}
	})

	t.Run("multi-area ui_map and unmapped position edges", func(t *testing.T) {
		// 997's single ui_map maps to two areas (777/778): it must match both.
		zone777 := zoneGateHTMLIDs(t, htmlBase, "/trainers?zone=777")
		zoneGateEqualIDs(t, "HTML zone=777", zone777, []int64{997})
		zone778 := zoneGateHTMLIDs(t, htmlBase, "/trainers?zone=778")
		zoneGateEqualIDs(t, "HTML zone=778", zone778, []int64{997})
		api777 := zoneGateFetchAPIPage(t, apiBase, "/api/v1/trainers?zone=777")
		zoneGateEqualIDs(t, "API zone=777", apiPageRows(api777), []int64{997})

		// 998 has a position but no mapped area: unknown only, never a zone.
		unknown := zoneGateHTMLIDs(t, htmlBase, "/trainers?zone=unknown")
		found998 := false
		for _, id := range unknown {
			if id == 998 {
				found998 = true
			}
		}
		if !found998 {
			t.Error("trainer 998 (unmapped ui_map position) missing from zone=unknown")
		}
		for _, zone := range []string{"777", "778", "12", "1497"} {
			for _, id := range zoneGateHTMLIDs(t, htmlBase, "/trainers?zone="+zone) {
				if id == 998 {
					t.Errorf("trainer 998 leaked into zone=%s", zone)
				}
			}
		}
	})

	t.Run("vendors keep their rows and render no zone control", func(t *testing.T) {
		for _, target := range []string{"/vendors", "/vendors?zone=12", "/vendors?zone=unknown"} {
			code, body := zoneGateGet(t, htmlBase, target)
			if code != http.StatusOK {
				t.Errorf("GET %s status = %d, want 200", target, code)
				continue
			}
			if !strings.Contains(body, `href="/vendors/10"`) || !strings.Contains(body, "Susan") {
				t.Errorf("GET %s lost the vendor row", target)
			}
			if strings.Contains(body, `name="zone"`) {
				t.Errorf("GET %s renders a zone filter control on /vendors", target)
			}
		}
		plain, _ := zoneGateGet(t, htmlBase, "/vendors")
		filtered, _ := zoneGateGet(t, htmlBase, "/vendors?zone=12")
		if plain != filtered {
			t.Error("/vendors?zone=12 body differs from /vendors (zone must be ignored on vendors)")
		}
	})

	t.Run("unfiltered trainers page is unchanged in rows and offers the zone control", func(t *testing.T) {
		htmlIDs := zoneGateHTMLIDs(t, htmlBase, "/trainers")
		apiPage := zoneGateFetchAPIPage(t, apiBase, "/api/v1/trainers")
		if apiPage.Total != 23 {
			t.Errorf("unfiltered API total = %d, want 23", apiPage.Total)
		}
		zoneGateEqualIDs(t, "unfiltered HTML vs API", htmlIDs, apiPageRows(apiPage))

		code, body := zoneGateGet(t, htmlBase, "/trainers")
		if code != http.StatusOK {
			t.Fatalf("GET /trainers status = %d", code)
		}
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
		if err != nil {
			t.Fatalf("parse /trainers: %v", err)
		}
		if doc.Find(`select[name="zone"]`).Length() != 1 {
			t.Error("/trainers missing the zone select")
		}
		options := map[string]bool{}
		doc.Find(`select[name="zone"] option`).Each(func(_ int, s *goquery.Selection) {
			value, _ := s.Attr("value")
			options[value] = true
		})
		for _, want := range []string{"", "unknown", "12", "1497", "16593", "777", "778"} {
			if !options[want] {
				t.Errorf("/trainers zone select missing option %q", want)
			}
		}
		if doc.Find(`select[name="tier"]`).Length() != 1 {
			t.Error("/trainers lost the tier select")
		}
	})
}

func apiPageRows(page zoneGateAPIPage) []int64 {
	ids := make([]int64, 0, len(page.Rows))
	for _, row := range page.Rows {
		ids = append(ids, row.NPCID)
	}
	return ids
}

func zoneGatePositionsString(positions []map[string]any) string {
	parts := make([]string, 0, len(positions))
	for _, pos := range positions {
		zoneID, ok := zoneGatePositionZoneID(pos)
		if ok {
			parts = append(parts, fmt.Sprintf("{zone_id:%d}", zoneID))
		} else {
			parts = append(parts, "{zone_id:null}")
		}
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func strptr(s string) *string { return &s }

func int64ptr(v int64) *int64 { return &v }
