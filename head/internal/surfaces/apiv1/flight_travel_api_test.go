package apiv1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

type fakeFlightQuerier struct {
	fn func(oracle2.FlightDurationsQuery) (oracle2.FlightDurationsResult, error)
}

func (f fakeFlightQuerier) QueryFlightDurations(ctx context.Context, q oracle2.FlightDurationsQuery) (oracle2.FlightDurationsResult, error) {
	return f.fn(q)
}

func doFlightReq(t *testing.T, target string, q flightTravelQuerier) (int, map[string]any) {
	t.Helper()
	router := platform.NewRouter(nil, Routes())
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if q != nil {
		req = req.WithContext(WithFlightTravelStore(req.Context(), q))
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("%s: decode JSON (%d) %q: %v", target, rec.Code, rec.Body.String(), err)
	}
	return rec.Code, body
}

func sampleFlightResult() oracle2.FlightDurationsResult {
	return oracle2.FlightDurationsResult{
		Available: true,
		Meta: oracle2.FlightDurationsMeta{
			Layer: "world:inflight", SourceCommit: "38c6a71a612f9dc0b0fa756f985bc518f21d36e4",
			License: "MIT", SourceURL: "https://github.com/LudiusMaximus/InFlight",
			InputSHA256: "5ca83a5650f13aca1643ece94e955e641c485833ca3d6d01056b1015320ce8dd", PairCount: 924,
		},
		Legs: []oracle2.FlightDurationLeg{{
			FromNode: 10, FromName: "The Sepulcher, Silverpine Forest",
			ToNode: 13, ToName: "Undercity, Tirisfal Glades", Seconds: 78,
			Estimated: false, Layer: "world:inflight", SourceCommit: "38c6a71a612f9dc0b0fa756f985bc518f21d36e4",
		}},
		Total: 1,
	}
}

func TestFlightDurationLabel(t *testing.T) {
	cases := map[int]string{78: "1m 18s", 74: "1m 14s", 45: "45s", 120: "2m 0s", 3661: "1h 1m 1s"}
	for in, want := range cases {
		if got := flightDurationLabel(in); got != want {
			t.Errorf("flightDurationLabel(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestFlightTravelAPIExactAndMiss(t *testing.T) {
	q := fakeFlightQuerier{fn: func(query oracle2.FlightDurationsQuery) (oracle2.FlightDurationsResult, error) {
		if query.From != nil && *query.From == 10 && query.To != nil && *query.To == 13 {
			return sampleFlightResult(), nil
		}
		res := sampleFlightResult()
		res.Legs = []oracle2.FlightDurationLeg{}
		res.Total = 0
		return res, nil
	}}

	code, body := doFlightReq(t, "/api/v1/travel/flights?from=10&to=13", q)
	if code != http.StatusOK {
		t.Fatalf("status = %d body=%v", code, body)
	}
	if body["available"] != true || body["status"] != "ok" || body["count"].(float64) != 1 || body["total"].(float64) != 1 {
		t.Fatalf("unexpected hit envelope: %v", body)
	}
	legs := body["legs"].([]any)
	leg := legs[0].(map[string]any)
	if leg["seconds"].(float64) != 78 || leg["duration_label"] != "1m 18s" || leg["estimated"] != false ||
		leg["layer"] != "world:inflight" || leg["source"] != "InFlight" || leg["license"] != "MIT" {
		t.Errorf("leg fields mismatch: %v", leg)
	}
	if body["layer"] != "world:inflight" || body["provenance"] == nil {
		t.Errorf("top-level provenance missing: %v", body)
	}
	validateSchema(t, body, "FlightDurationsResponse")

	// Unknown pair -> count 0 + not_found / no_measured_flight_time (HTTP 200 honest envelope).
	code, body = doFlightReq(t, "/api/v1/travel/flights?from=10&to=999", q)
	if code != http.StatusOK || body["count"].(float64) != 0 || body["status"] != "not_found" || body["reason"] != "no_measured_flight_time" {
		t.Fatalf("miss envelope = %d %v", code, body)
	}
	validateSchema(t, body, "FlightDurationsResponse")
}

func TestFlightTravelAPIInvalidParams(t *testing.T) {
	for _, target := range []string{
		"/api/v1/travel/flights?from=abc",
		"/api/v1/travel/flights?to=-1",
		"/api/v1/travel/flights?from=-5&to=10",
		"/api/v1/travel/flights?from=0",
		"/api/v1/travel/flights?from=1.5",
		"/api/v1/travel/flights?to=99999999999999999999",
		"/api/v1/travel/flights?limit=0",
		"/api/v1/travel/flights?limit=201",
		"/api/v1/travel/flights?limit=xyz",
		"/api/v1/travel/flights?offset=-1",
	} {
		code, body := doFlightReq(t, target, nil)
		if code != http.StatusBadRequest || body["error"] != "invalid_param" || body["detail"] == nil {
			t.Errorf("%s: got %d %v, want 400 invalid_param", target, code, body)
		}
	}
}

func TestFlightTravelAPIUnavailableIsHonest200(t *testing.T) {
	q := fakeFlightQuerier{fn: func(query oracle2.FlightDurationsQuery) (oracle2.FlightDurationsResult, error) {
		return oracle2.FlightDurationsResult{Available: false, Reason: "flight_durations_table_missing", Legs: []oracle2.FlightDurationLeg{}}, nil
	}}
	code, body := doFlightReq(t, "/api/v1/travel/flights?from=10", q)
	if code != http.StatusOK || body["available"] != false || body["count"].(float64) != 0 || body["reason"] != "flight_durations_table_missing" {
		t.Fatalf("unavailable envelope = %d %v", code, body)
	}
	validateSchema(t, body, "FlightDurationsResponse")

	// No pool and no test store must also never panic/500: returns available:false.
	code, body = doFlightReq(t, "/api/v1/travel/flights?from=10", nil)
	if code != http.StatusOK || body["available"] != false {
		t.Fatalf("nil pool envelope = %d %v", code, body)
	}
}

func TestFlightTravelAPILivePG(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG flight API test")
	}
	pool, err := platform.OpenPool(context.Background(), dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()

	router := platform.NewRouter(pool, Routes())
	get := func(path string) (int, map[string]any) {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		var m map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}
		return rec.Code, m
	}

	code, body := get("/api/v1/travel/flights?from=10&to=13")
	if code != 200 || body["available"] != true || body["count"].(float64) != 1 {
		t.Fatalf("exact leg 10->13 = %d %v", code, body)
	}
	leg := body["legs"].([]any)[0].(map[string]any)
	if leg["seconds"].(float64) != 74 || leg["estimated"] != false || leg["from_name"] == "" || leg["to_name"] == "" {
		t.Errorf("live leg mismatch (expect forever override 74s): %v", leg)
	}
	validateSchema(t, body, "FlightDurationsResponse")

	code, body = get("/api/v1/travel/flights?from=10&limit=200")
	if code != 200 || body["total"].(float64) < 1 || body["count"].(float64) > 200 {
		t.Errorf("from-only listing = %d total=%v count=%v", code, body["total"], body["count"])
	}

	code, body = get("/api/v1/travel/flights?to=13&limit=200")
	if code != 200 || body["total"].(float64) < 1 {
		t.Errorf("to-only listing = %d %v", code, body)
	}

	code, body = get("/api/v1/travel/flights?from=10&to=999999")
	if code != 200 || body["count"].(float64) != 0 || !strings.Contains(body["reason"].(string), "no_measured_flight_time") {
		t.Errorf("missing direct leg = %d %v", code, body)
	}
}
