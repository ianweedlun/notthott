package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestFixtureExpectationsAllMappedAndArchetypesPresent(t *testing.T) {
	seenKinds := map[string]bool{}
	for _, exp := range fixtureExpectations {
		m, ok := httpKindMappings[exp.Kind]
		if !ok {
			t.Fatalf("fixture expectation kind %q has no HTTP route mapping", exp.Kind)
		}
		seenKinds[exp.Kind] = true
		found := false
		for _, p := range m.Properties {
			if p == exp.Property {
				found = true
			}
		}
		if !found {
			t.Fatalf("fixture property %s/%s is not in mapped HTTP fields — HTTP loop would silently skip it", exp.Kind, exp.Property)
		}
		if exp.WantStmtCount < 1 || exp.WantLayer == "" {
			t.Fatalf("degenerate fixture expectation %+v", exp)
		}
	}
	if len(seenKinds) < 2 {
		t.Fatalf("fixture expectations cover %d kinds, want >=2", len(seenKinds))
	}

	// Archetype presence: preferred beats normal, guid-ASC tie, deprecated loser.
	var pref, tie, depr bool
	for _, exp := range fixtureExpectations {
		if exp.Kind == "item" && exp.EntityID == "990001" && exp.Property == "name" &&
			exp.WantLayer == "synthetic:ci_preferred" && exp.WantStmtCount == 2 {
			pref = true
		}
		if exp.Kind == "item" && exp.EntityID == "990002" && exp.Property == "name" &&
			exp.WantLayer == "synthetic:ci_tie_alpha" && exp.WantStmtCount == 2 {
			tie = true
		}
		if exp.Kind == "zone" && exp.EntityID == "990101" && exp.Property == "name" &&
			exp.WantLayer == "synthetic:ci_zone_normal" && exp.WantStmtCount == 2 {
			depr = true
		}
	}
	if !pref || !tie || !depr {
		t.Fatalf("missing fixture archetype: preferred=%v tie=%v deprecatedLoser=%v", pref, tie, depr)
	}
}

func TestJSONSemanticEqual(t *testing.T) {
	if !jsonSemanticEqual(`{"b":2,"a":1}`, `{"a":1,"b":2}`) {
		t.Fatal("expected key-order-independent JSON equality")
	}
	if !jsonSemanticEqual(`77`, `77.0`) {
		t.Fatal("expected numeric 77 == 77.0 after JSON decode")
	}
	if jsonSemanticEqual(`"77"`, `77`) {
		t.Fatal("string '77' must not equal number 77")
	}
	if jsonSemanticEqual(`not-json`, `1`) {
		t.Fatal("invalid JSON must not compare equal")
	}
}

func TestCheckOnePayloadSabotage(t *testing.T) {
	target := httpCheckTarget{Kind: "item", EntityID: "990001", Property: "name"}
	good := map[string]any{
		"fields": map[string]any{"name": "Synthetic CI Preferred Sword"},
		"provenance": map[string]any{
			"name": map[string]any{"layer": "synthetic:ci_preferred"},
		},
	}
	if err := checkOnePayload(good, target, "Synthetic CI Preferred Sword", "synthetic:ci_preferred"); err != nil {
		t.Fatalf("expected pass, got %v", err)
	}
	// Sabotage 1: wrong served value must fail.
	badVal := map[string]any{
		"fields": map[string]any{"name": "Synthetic CI Normal Sword"},
		"provenance": map[string]any{
			"name": map[string]any{"layer": "synthetic:ci_preferred"},
		},
	}
	if err := checkOnePayload(badVal, target, "Synthetic CI Preferred Sword", "synthetic:ci_preferred"); err == nil {
		t.Fatal("wrong value was NOT caught")
	}
	// Sabotage 2: wrong provenance layer must fail even when value matches.
	badLayer := map[string]any{
		"fields": map[string]any{"name": "Synthetic CI Preferred Sword"},
		"provenance": map[string]any{
			"name": map[string]any{"layer": "synthetic:ci_normal"},
		},
	}
	if err := checkOnePayload(badLayer, target, "Synthetic CI Preferred Sword", "synthetic:ci_preferred"); err == nil {
		t.Fatal("wrong provenance layer was NOT caught")
	}
}

func TestFetchJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			_, _ = w.Write([]byte(`{"fields":{"name":"x"}}`))
		case "/badjson":
			_, _ = w.Write([]byte(`{broken`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	m, err := fetchJSON(context.Background(), srv.Client(), srv.URL+"/ok")
	if err != nil || m["fields"] == nil {
		t.Fatalf("fetch /ok failed: %v", err)
	}
	if _, err := fetchJSON(context.Background(), srv.Client(), srv.URL+"/missing"); err == nil {
		t.Fatal("expected error on HTTP 404")
	}
	if _, err := fetchJSON(context.Background(), srv.Client(), srv.URL+"/badjson"); err == nil {
		t.Fatal("expected error on malformed JSON")
	}
}

func TestRunNeverSkipsOnMissingOrUnreachableDSN(t *testing.T) {
	t.Setenv("NOTTHOTT_DSN", "")
	t.Setenv("DATABASE_URL", "")
	var out, errOut bytes.Buffer
	if err := run(context.Background(), nil, &out, &errOut); err == nil {
		t.Fatal("run with no DSN returned nil error (skipped!)")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := run(ctx, []string{"-dsn", "postgres://notthott@127.0.0.1:1/nonexistent?sslmode=disable&connect_timeout=2"}, &out, &errOut)
	if err == nil || !strings.Contains(err.Error(), "connect db") {
		t.Fatalf("expected connect db failure on unreachable DSN, got %v", err)
	}

	err = run(ctx, []string{"-dsn", "postgres://notthott@127.0.0.1:1/x", "-canon-sample", "0"}, &out, &errOut)
	if err == nil || !strings.Contains(err.Error(), "-canon-sample") {
		t.Fatalf("expected canon-sample validation error, got %v", err)
	}
}

// Live integration test runs only when explicitly pointed at a disposable
// fixture-loaded database via DBVERIFY_TEST_DSN (never uses ambient prod DSN).
func TestLiveFixtureDB(t *testing.T) {
	dsn := os.Getenv("DBVERIFY_TEST_DSN")
	if dsn == "" {
		t.Skip("DBVERIFY_TEST_DSN not set; hermetic tests only")
	}
	var out, errOut bytes.Buffer
	err := run(context.Background(), []string{
		"-dsn", dsn, "-fixture",
		"-expected-reprohash", "4436ba9ca2ece6a339366794591eac8d851fb9ce8b956ded3094ca39bdaeb7e8",
	}, &out, &errOut)
	if err != nil {
		t.Fatalf("live fixture run failed: %v\n%s\n%s", err, out.String(), errOut.String())
	}
}
