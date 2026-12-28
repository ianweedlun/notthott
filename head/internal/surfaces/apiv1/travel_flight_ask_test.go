package apiv1

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/jackc/pgx/v5/pgxpool"
)

func doPoolRouterReq(t *testing.T, pool *pgxpool.Pool, path string) (int, map[string]any) {
	t.Helper()
	router := platform.NewRouter(nil, Routes())
	req := httptest.NewRequest(http.MethodGet, path, nil)
	cfg := Config{Limiter: NewRateLimiter(), AskRateLimit: 100000}
	ctx := req.Context()
	ctx = WithStore(ctx, livePGStore{pool: pool})
	ctx = WithConfig(ctx, cfg)
	ctx = platform.WithPool(ctx, pool)
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	body := map[string]any{}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("%s: status=%d non-JSON body %q: %v", path, rec.Code, rec.Body.String(), err)
	}
	return rec.Code, body
}

func TestTravelFlightAskAPICrossCheckLivePG(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live travel.flight API cross-check")
	}
	ctx := context.Background()
	pool, err := platform.OpenPool(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()

	// Verify sidecar present on this DSN before cross-checking.
	var legsCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.flight_durations`).Scan(&legsCount); err != nil || legsCount == 0 {
		t.Fatalf("flight_durations not loaded on NOTTHOTT_DSN: count=%d err=%v", legsCount, err)
	}

	type sample struct {
		fromID, toID     int
		fromName, toName string
		dbSeconds        int
		query            string
	}
	samples := []sample{
		{2, 4, "Stormwind, Elwynn", "Sentinel Hill, Westfall", 0, "how long is the flight from Stormwind to Sentinel Hill"},
		{4, 2, "Sentinel Hill, Westfall", "Stormwind, Elwynn", 0, "flight from Sentinel Hill to Stormwind"},
		{6, 2, "Ironforge, Dun Morogh", "Stormwind, Elwynn", 0, "flight time from Ironforge to Stormwind"},
		{2, 12, "Stormwind, Elwynn", "Darkshire, Duskwood", 0, "how long does it take to fly from Stormwind to Darkshire"},
		{10, 13, "The Sepulcher, Silverpine Forest", "Tarren Mill, Hillsbrad", 0, "flight duration from The Sepulcher to Tarren Mill"},
	}
	for i := range samples {
		s := &samples[i]
		if err := pool.QueryRow(ctx, `SELECT seconds FROM public.flight_durations WHERE from_node=$1 AND to_node=$2 AND estimated=false AND layer='world:inflight'`, s.fromID, s.toID).Scan(&s.dbSeconds); err != nil {
			t.Fatalf("DB leg %d->%d: %v", s.fromID, s.toID, err)
		}
		// 1. /api/v1/travel/flights seconds
		code, fl := doPoolRouterReq(t, pool, fmt.Sprintf("/api/v1/travel/flights?from=%d&to=%d", s.fromID, s.toID))
		if code != http.StatusOK {
			t.Fatalf("/travel/flights %d->%d status=%d", s.fromID, s.toID, code)
		}
		flLegs, ok := fl["legs"].([]any)
		if !ok || len(flLegs) != 1 {
			t.Fatalf("/travel/flights %d->%d legs=%#v", s.fromID, s.toID, fl["legs"])
		}
		flSec := int(flLegs[0].(map[string]any)["seconds"].(float64))

		// 2. Ask API seconds + OpenAPI schema + provenance
		code, ask := doPoolRouterReq(t, pool, "/api/v1/ask?q="+url.QueryEscape(s.query))
		if code != http.StatusOK || ask["status"] != "answered" || ask["intent"] != "travel.flight" {
			t.Fatalf("ask %q: code=%d status=%v intent=%v", s.query, code, ask["status"], ask["intent"])
		}
		if err := schemaVal.validate(ask, schemaFor("AskResult")); err != nil {
			t.Fatalf("ask %q fails OpenAPI AskResult: %v", s.query, err)
		}
		v := ask["view"].(map[string]any)
		askSec := int(v["seconds"].(float64))
		if askSec != flSec || askSec != s.dbSeconds {
			t.Errorf("seconds mismatch for %q: ask=%d flights_api=%d db=%d", s.query, askSec, flSec, s.dbSeconds)
		}
		if v["duration_label"] != flLegs[0].(map[string]any)["duration_label"] {
			t.Errorf("duration_label mismatch: ask=%v api=%v", v["duration_label"], flLegs[0].(map[string]any)["duration_label"])
		}
		if v["estimated"] != false || v["layer"] != "world:inflight" {
			t.Errorf("view estimated/layer wrong: %v / %v", v["estimated"], v["layer"])
		}
		main, _ := ask["main"].(string)
		if !strings.Contains(main, "Measured flight time") || !strings.Contains(main, v["duration_label"].(string)) {
			t.Errorf("main missing label: %q", main)
		}
		traceJSON, _ := json.Marshal(ask["trace"])
		provJSON, _ := json.Marshal(ask["provenance"])
		for _, blob := range []string{string(traceJSON), string(provJSON)} {
			if !strings.Contains(blob, "world:inflight") {
				t.Errorf("provenance/trace missing world:inflight: %s", blob)
			}
		}
		if !strings.Contains(string(traceJSON), "38c6a71") || !strings.Contains(string(traceJSON), "MIT") {
			t.Errorf("trace missing pin 38c6a71 or MIT: %s", traceJSON)
		}
	}

	// Honest misses & ambiguity validate against OpenAPI and invent no seconds.
	for _, tc := range []struct{ q, wantStatus, wantReason string }{
		{"flight time from Ironforge to Orgrimmar", "not_found", "flight_time_not_recorded"},
		{"how long is the flight from Stormwind to Nowhereville", "not_found", "unknown_flight_node"},
		{"flight time from Booty Bay to Stormwind", "ambiguous", "flight_node_ambiguous"},
	} {
		code, body := doPoolRouterReq(t, pool, "/api/v1/ask?q="+url.QueryEscape(tc.q))
		if code != http.StatusOK || body["status"] != tc.wantStatus || body["reason"] != tc.wantReason {
			t.Fatalf("%q: code=%d status=%v reason=%v", tc.q, code, body["status"], body["reason"])
		}
		if err := schemaVal.validate(body, schemaFor("AskResult")); err != nil {
			t.Errorf("%q fails OpenAPI AskResult: %v", tc.q, err)
		}
		raw, _ := json.Marshal(body)
		if strings.Contains(string(raw), "item_not_found") {
			t.Errorf("%q leaked item_not_found: %s", tc.q, raw)
		}
		if _, has := body["view"].(map[string]any); has {
			t.Errorf("%q non-answered must have view null: %s", tc.q, raw)
		}
	}
}
