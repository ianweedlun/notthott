package apiv1

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/jackc/pgx/v5/pgxpool"
)

func doInPlaceLiveRouter(t *testing.T, pool *pgxpool.Pool, store Store, cfg Config, path string) (int, map[string]any) {
	t.Helper()
	baseH := newTestRouter(store, cfg)
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		baseH.ServeHTTP(w, r.WithContext(platform.WithPool(r.Context(), pool)))
	})
	if strings.HasPrefix(path, "/api/v1/ask?q=") {
		raw := strings.TrimPrefix(path, "/api/v1/ask?q=")
		code, body, _ := doRequest(t, h, store, cfg, http.MethodGet, "/api/v1/ask?q="+raw)
		return code, body
	}
	code, body, _ := doRequest(t, h, store, cfg, http.MethodGet, path)
	return code, body
}

// TestTrainersInPlaceAskOpenAPIEnvelopeLive validates live /api/v1/ask envelopes
// for trainers.in_place against the authored OpenAPI AskResult schema and checks
// row/total parity with /api/v1/trainers/in_place on the same query/filter.
// Live opt-in (skips when NOTTHOTT_DSN is unset, like TestAskViewEnvelopesValidateLivePG).
func TestTrainersInPlaceAskOpenAPIEnvelopeLive(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live trainers.in_place Ask OpenAPI validation")
	}
	ctx := context.Background()
	pool, err := platform.OpenPool(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()
	prevPool := platform.DefaultPool()
	platform.SetDefaultPool(pool)
	t.Cleanup(func() { platform.SetDefaultPool(prevPool) })
	store := livePGStore{pool: pool}
	cfg := Config{Limiter: NewRateLimiter(), AskRateLimit: 1000}

	cases := []struct {
		q        string
		wantStat string
		zone     string
		wantTot  float64
	}{
		{"trainers in stormwind", "answered", "1519", 32},
		{"trainers in #1519", "answered", "1519", 32},
		{"trainers in elwynn forest", "answered", "12", 15},
		{"trainers", "answered", "", 502},
		{"trainers in westfall", "not_found", "", 0},
		{"trainers in storm_ind", "not_found", "", 0},
	}
	for _, tc := range cases {
		code, body := doInPlaceLiveRouter(t, pool, store, cfg, "/api/v1/ask?q="+url.QueryEscape(tc.q))
		requireStatus(t, code, http.StatusOK, tc.q)
		validateSchema(t, body, "AskResult")
		if body["intent"] != "trainers.in_place" || body["status"] != tc.wantStat {
			t.Errorf("%q: intent=%v status=%v, want trainers.in_place/%s", tc.q, body["intent"], body["status"], tc.wantStat)
		}
		if body["main"] == "" || body["main"] == nil {
			t.Errorf("%q: empty main", tc.q)
		}
		if tc.wantStat != "answered" {
			if body["view"] != nil {
				t.Errorf("%q: not_found view must be null, got %v", tc.q, body["view"])
			}
			continue
		}
		view, ok := body["view"].(map[string]any)
		if !ok || view["kind"] != "trainers_in_place" || view["mode"] != "trainers_in_place" {
			t.Errorf("%q: view kind/mode wrong: %v", tc.q, view)
			continue
		}
		if view["total_matching"] != tc.wantTot {
			t.Errorf("%q: total_matching=%v, want %v", tc.q, view["total_matching"], tc.wantTot)
		}
		if tc.zone != "" {
			codeB, apiBody := doInPlaceLiveRouter(t, pool, store, cfg, "/api/v1/trainers/in_place?zone="+tc.zone+"&page_size=200")
			requireStatus(t, codeB, http.StatusOK, "in_place api")
			if apiBody["total"] != view["total_matching"] {
				t.Errorf("%q: browse total %v != ask total %v", tc.q, apiBody["total"], view["total_matching"])
			}
			apiRows := apiBody["rows"].([]any)
			vRows := view["rows"].([]any)
			if len(apiRows) != len(vRows) || len(vRows) != int(tc.wantTot) {
				t.Fatalf("%q: row lengths api=%d ask=%d want=%v", tc.q, len(apiRows), len(vRows), tc.wantTot)
			}
			for i := range vRows {
				ar := apiRows[i].(map[string]any)
				vr := vRows[i].(map[string]any)
				if ar["npc_id"] != vr["npc_id"] || ar["label"] != vr["label"] || ar["zone_id"] != vr["zone_id"] || ar["zone_name"] != vr["zone_name"] {
					t.Fatalf("%q row %d mismatch: api=%v ask=%v", tc.q, i, ar, vr)
				}
			}
		}
	}
}
