// Command dbverify verifies PostgreSQL provenance invariants, deterministic
// reprohash, and database<->served-API agreement against a live database.
// It never skips when DSN is missing or DB is unreachable: any failure exits 1.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"time"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/jackc/pgx/v5/pgxpool"
)

type expectedColumn struct {
	Name     string
	DataType string
}

// Expected exact column set/order/types of public.v_field_provenance.
var expectedViewColumns = []expectedColumn{
	{"kind", "text"},
	{"entity_id", "text"},
	{"property", "text"},
	{"value_json", "jsonb"},
	{"rank", "text"},
	{"layer", "text"},
	{"source", "text"},
	{"target_build", "text"},
	{"statement_count", "bigint"},
	{"all_statements", "text"},
}

type fixtureExpectation struct {
	Kind          string
	EntityID      string
	Property      string
	WantValueJSON string // expected canonical JSON literal
	WantLayer     string
	WantStmtCount int64
}

// Expected synthetic fixture winners in testdata/ci_provenance_fixture.sql.
var fixtureExpectations = []fixtureExpectation{
	{Kind: "item", EntityID: "990001", Property: "name", WantValueJSON: `"Synthetic CI Preferred Sword"`, WantLayer: "synthetic:ci_preferred", WantStmtCount: 2},
	{Kind: "item", EntityID: "990001", Property: "item_level", WantValueJSON: `77`, WantLayer: "synthetic:ci_client", WantStmtCount: 1},
	{Kind: "item", EntityID: "990001", Property: "required_level", WantValueJSON: `12`, WantLayer: "synthetic:ci_client", WantStmtCount: 1},
	{Kind: "item", EntityID: "990001", Property: "sell_price", WantValueJSON: `345`, WantLayer: "synthetic:ci_client", WantStmtCount: 1},
	{Kind: "item", EntityID: "990002", Property: "name", WantValueJSON: `"Synthetic CI Tie Alpha"`, WantLayer: "synthetic:ci_tie_alpha", WantStmtCount: 2},
	{Kind: "item", EntityID: "990002", Property: "item_level", WantValueJSON: `88`, WantLayer: "synthetic:ci_client", WantStmtCount: 1},
	{Kind: "item", EntityID: "990002", Property: "sell_price", WantValueJSON: `456`, WantLayer: "synthetic:ci_client", WantStmtCount: 1},
	{Kind: "zone", EntityID: "990101", Property: "name", WantValueJSON: `"Synthetic CI Normal Vale"`, WantLayer: "synthetic:ci_zone_normal", WantStmtCount: 2},
	{Kind: "zone", EntityID: "990101", Property: "uimap_id", WantValueJSON: `900101`, WantLayer: "synthetic:ci_zone_client", WantStmtCount: 1},
	{Kind: "zone", EntityID: "990101", Property: "uimap_name", WantValueJSON: `"Synthetic CI Vale Map"`, WantLayer: "synthetic:ci_zone_client", WantStmtCount: 1},
	{Kind: "zone", EntityID: "990102", Property: "name", WantValueJSON: `"Synthetic CI Second Vale"`, WantLayer: "synthetic:ci_zone_extra", WantStmtCount: 1},
	{Kind: "zone", EntityID: "990102", Property: "uimap_id", WantValueJSON: `900102`, WantLayer: "synthetic:ci_zone_client", WantStmtCount: 1},
	{Kind: "zone", EntityID: "990102", Property: "uimap_name", WantValueJSON: `"Synthetic CI Second Map"`, WantLayer: "synthetic:ci_zone_client", WantStmtCount: 1},
}

// API field mappings: kind -> URL path prefix and 1:1 DB property -> JSON fields key.
// Both handleRecord and handleZone copy rows into fields[prop] verbatim via
// decodeFieldValue (avoiding item 'quality' which is renamed quality_id) and set
// provenance[prop].layer = layer (non-empty layer guaranteed by invariant 2).
var httpKindMappings = map[string]struct {
	PathPrefix string
	Properties []string
}{
	"item": {PathPrefix: "/api/v1/items/", Properties: []string{"name", "item_level", "required_level", "sell_price"}},
	"zone": {PathPrefix: "/api/v1/zones/", Properties: []string{"name", "uimap_id", "uimap_name"}},
}

type checkStats struct {
	SQLInvariants    int
	FixtureCases     int
	HTTPFieldChecks  int
	HTTPChecksPassed int // value-equality + layer-equality assertions passed
	ReproHash        string
	SQLSeconds       float64
	ReproSeconds     float64
	HTTPSecs         float64
}

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "dbverify FAILED: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out, errOut io.Writer) error {
	fs := flag.NewFlagSet("dbverify", flag.ContinueOnError)
	fs.SetOutput(errOut)
	dsnFlag := fs.String("dsn", "", "PostgreSQL DSN (fallback NOTTHOTT_DSN / DATABASE_URL; required)")
	fixture := fs.Bool("fixture", false, "check synthetic fixture expectations in testdata")
	expectedHash := fs.String("expected-reprohash", "", "expected deterministic reprohash hex (optional)")
	baseURL := fs.String("base-url", "", "base URL of running notthott server for DB<->HTTP checks (optional)")
	canonSample := fs.Int("canon-sample", 40, "number of real winners to check in non-fixture HTTP mode")
	wave2Sidecars := fs.Bool("wave2-sidecars", false, "verify Wave 2 sidecar tables against Vault provenance and print a JSON report")
	if err := fs.Parse(args); err != nil {
		return err
	}

	dsn := *dsnFlag
	if strings.TrimSpace(dsn) == "" {
		dsn = platform.DefaultDSN()
	}
	if strings.TrimSpace(dsn) == "" {
		return errors.New("-dsn or NOTTHOTT_DSN / DATABASE_URL is required (never skipping)")
	}
	if *canonSample < 1 {
		return errors.New("-canon-sample must be >= 1")
	}

	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()

	pool, err := platform.OpenPool(ctx, dsn)
	if err != nil {
		return fmt.Errorf("connect db: %w", err)
	}
	defer pool.Close()

	if *wave2Sidecars {
		return runWave2Sidecars(ctx, pool, out)
	}

	stats := &checkStats{}

	t0 := time.Now()
	if err := checkSQLInvariants(ctx, pool); err != nil {
		return fmt.Errorf("SQL invariants: %w", err)
	}
	stats.SQLInvariants = 4
	if *fixture {
		if err := checkFixtureExpectations(ctx, pool); err != nil {
			return fmt.Errorf("fixture expectations: %w", err)
		}
		stats.FixtureCases = len(fixtureExpectations)
	}
	stats.SQLSeconds = time.Since(t0).Seconds()
	fmt.Fprintf(out, "[ok] SQL provenance invariants passed (4/4, sql_seconds=%.3f)\n", stats.SQLSeconds)

	if strings.TrimSpace(*expectedHash) != "" {
		tr := time.Now()
		res, err := oracle2.ComputeReproHash(ctx, pool)
		stats.ReproSeconds = time.Since(tr).Seconds()
		if err != nil {
			return fmt.Errorf("ComputeReproHash: %w", err)
		}
		stats.ReproHash = res.ReproHash
		if res.ReproHash != strings.ToLower(strings.TrimSpace(*expectedHash)) {
			return fmt.Errorf("reprohash mismatch: got %s (statements=%d qualifiers=%d entities=%d), want %s",
				res.ReproHash, res.Statements, res.Qualifiers, res.Entities, *expectedHash)
		}
		fmt.Fprintf(out, "[ok] reprohash matched %s (statements=%d qualifiers=%d entities=%d repro_seconds=%.3f)\n",
			res.ReproHash, res.Statements, res.Qualifiers, res.Entities, stats.ReproSeconds)
	}

	if strings.TrimSpace(*baseURL) != "" {
		th := time.Now()
		fc, hc, err := runHTTPAgreement(ctx, pool, *baseURL, *fixture, *canonSample, &http.Client{Timeout: 15 * time.Second})
		stats.HTTPSecs = time.Since(th).Seconds()
		if err != nil {
			return fmt.Errorf("DB<->HTTP agreement: %w", err)
		}
		if fc == 0 || hc == 0 {
			return fmt.Errorf("vacuous HTTP check run (field_checks=%d checks=%d)", fc, hc)
		}
		stats.HTTPFieldChecks = fc
		stats.HTTPChecksPassed = hc
		fmt.Fprintf(out, "[ok] DB<->HTTP agreement passed: field_comparisons=%d http_checks_passed=%d http_seconds=%.3f\n", fc, hc, stats.HTTPSecs)
	}

	fmt.Fprintf(out, "dbverify OK: total_seconds=%.3f fixture_cases=%d field_comparisons=%d http_checks_passed=%d reprohash=%s\n",
		time.Since(start).Seconds(), stats.FixtureCases, stats.HTTPFieldChecks, stats.HTTPChecksPassed, stats.ReproHash)
	return nil
}

func checkSQLInvariants(ctx context.Context, pool *pgxpool.Pool) error {
	// 1. v_field_provenance column set/order/types.
	rows, err := pool.Query(ctx, `
SELECT column_name, data_type
  FROM information_schema.columns
 WHERE table_schema = 'public' AND table_name = 'v_field_provenance'
 ORDER BY ordinal_position`)
	if err != nil {
		return fmt.Errorf("query columns: %w", err)
	}
	var gotCols []expectedColumn
	for rows.Next() {
		var c expectedColumn
		if err := rows.Scan(&c.Name, &c.DataType); err != nil {
			rows.Close()
			return fmt.Errorf("scan column: %w", err)
		}
		gotCols = append(gotCols, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate columns: %w", err)
	}
	if !reflect.DeepEqual(gotCols, expectedViewColumns) {
		return fmt.Errorf("v_field_provenance columns mismatch: got %+v, want %+v", gotCols, expectedViewColumns)
	}

	// 2. Zero provenance-less winners.
	var noLayer int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.v_field_provenance WHERE layer IS NULL OR btrim(layer) = ''`).Scan(&noLayer); err != nil {
		return fmt.Errorf("count provenance-less winners: %w", err)
	}
	if noLayer != 0 {
		return fmt.Errorf("provenance-less winners count = %d, want 0", noLayer)
	}

	// 3. View/mat equivalence & exact statement_count when materialized.
	var hasMat bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('public.field_provenance_mat') IS NOT NULL`).Scan(&hasMat); err != nil {
		return fmt.Errorf("check field_provenance_mat existence: %w", err)
	}
	if hasMat {
		var diff int64
		if err := pool.QueryRow(ctx, `
SELECT (SELECT count(*) FROM (SELECT * FROM public.v_field_provenance EXCEPT SELECT * FROM public.field_provenance_mat) a)
     + (SELECT count(*) FROM (SELECT * FROM public.field_provenance_mat EXCEPT SELECT * FROM public.v_field_provenance) b)`).Scan(&diff); err != nil {
			return fmt.Errorf("view/mat EXCEPT check: %w", err)
		}
		if diff != 0 {
			return fmt.Errorf("v_field_provenance vs field_provenance_mat EXCEPT both ways = %d rows, want 0", diff)
		}

		var countMismatch int64
		if err := pool.QueryRow(ctx, `
SELECT count(*)
  FROM (SELECT kind, entity_id, property, count(*)::bigint AS cnt
          FROM public.statements GROUP BY 1, 2, 3) s
  FULL JOIN public.v_field_provenance f USING (kind, entity_id, property)
 WHERE s.cnt IS NULL OR f.statement_count IS NULL OR s.cnt <> f.statement_count`).Scan(&countMismatch); err != nil {
			return fmt.Errorf("statement_count mismatch check: %w", err)
		}
		if countMismatch != 0 {
			return fmt.Errorf("statement_count mismatch count = %d, want 0", countMismatch)
		}
	}

	// 4. Winner rank order matches exact view ORDER BY (s.rank DESC, s.guid ASC).
	// Groups with statement_count = 1 provably have no other statement once
	// statement_count parity above holds; check every multi-statement group by
	// resolving its exact top-1 statement under the view ORDER BY and verifying
	// (a) the served winner equals that statement's rank/value and (b) no
	// competitor statement sorts strictly before it.
	var orderMismatch int64
	if err := pool.QueryRow(ctx, `
SELECT count(*)
  FROM public.v_field_provenance f
  LEFT JOIN LATERAL (
    SELECT s.guid, s.rank, s.value_json
      FROM public.statements s
     WHERE s.kind = f.kind AND s.entity_id = f.entity_id AND s.property = f.property
     ORDER BY s.rank DESC, s.guid ASC
     LIMIT 1
  ) w ON true
 WHERE f.statement_count > 1
   AND (w.guid IS NULL
        OR f.rank <> w.rank
        OR f.value_json <> w.value_json
        OR EXISTS (
             SELECT 1 FROM public.statements c
              WHERE c.kind = f.kind AND c.entity_id = f.entity_id AND c.property = f.property
                AND (c.rank > w.rank OR (c.rank = w.rank AND c.guid < w.guid))
           ))`).Scan(&orderMismatch); err != nil {
		return fmt.Errorf("winner order check: %w", err)
	}
	if orderMismatch != 0 {
		return fmt.Errorf("winner rank-order anti-join mismatch count = %d, want 0", orderMismatch)
	}
	return nil
}

func checkFixtureExpectations(ctx context.Context, pool *pgxpool.Pool) error {
	for _, exp := range fixtureExpectations {
		var valueJSON, layer, allStatements string
		var stmtCount int64
		err := pool.QueryRow(ctx, `
SELECT value_json::text, layer, statement_count, COALESCE(all_statements, '')
  FROM public.v_field_provenance
 WHERE kind = $1 AND entity_id = $2 AND property = $3`,
			exp.Kind, exp.EntityID, exp.Property).Scan(&valueJSON, &layer, &stmtCount, &allStatements)
		if err != nil {
			return fmt.Errorf("fixture winner %s/%s/%s: %w", exp.Kind, exp.EntityID, exp.Property, err)
		}
		if layer != exp.WantLayer || stmtCount != exp.WantStmtCount {
			return fmt.Errorf("fixture %s/%s/%s: got layer=%q count=%d, want layer=%q count=%d",
				exp.Kind, exp.EntityID, exp.Property, layer, stmtCount, exp.WantLayer, exp.WantStmtCount)
		}
		if !jsonSemanticEqual(valueJSON, exp.WantValueJSON) {
			return fmt.Errorf("fixture %s/%s/%s: got value_json=%s, want %s",
				exp.Kind, exp.EntityID, exp.Property, valueJSON, exp.WantValueJSON)
		}

		// all_statements must mention every competing statement's rank:layer= tag,
		// and statement_count must equal the real statements row count for group.
		cRows, err := pool.Query(ctx, `
SELECT rank || ':' || layer || '=' FROM public.statements
 WHERE kind = $1 AND entity_id = $2 AND property = $3`,
			exp.Kind, exp.EntityID, exp.Property)
		if err != nil {
			return fmt.Errorf("query competing layers: %w", err)
		}
		var tags []string
		for cRows.Next() {
			var tag string
			if err := cRows.Scan(&tag); err != nil {
				cRows.Close()
				return fmt.Errorf("scan competing tag: %w", err)
			}
			tags = append(tags, tag)
		}
		cRows.Close()
		if err := cRows.Err(); err != nil {
			return err
		}
		if int64(len(tags)) != exp.WantStmtCount {
			return fmt.Errorf("fixture %s/%s/%s: statements table has %d rows, want %d",
				exp.Kind, exp.EntityID, exp.Property, len(tags), exp.WantStmtCount)
		}
		for _, tag := range tags {
			if !strings.Contains(allStatements, tag) {
				return fmt.Errorf("fixture %s/%s/%s: all_statements %q missing competing layer tag %q",
					exp.Kind, exp.EntityID, exp.Property, allStatements, tag)
			}
		}
	}
	return nil
}

func jsonSemanticEqual(a, b string) bool {
	var va, vb any
	if json.Unmarshal([]byte(a), &va) != nil || json.Unmarshal([]byte(b), &vb) != nil {
		return false
	}
	return reflect.DeepEqual(va, vb)
}

type httpCheckTarget struct {
	Kind     string
	EntityID string
	Property string
}

func runHTTPAgreement(ctx context.Context, pool *pgxpool.Pool, baseURL string, fixture bool, canonSample int, client *http.Client) (fieldChecks, checksPassed int, err error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	var targets []httpCheckTarget

	if fixture {
		for _, exp := range fixtureExpectations {
			m, ok := httpKindMappings[exp.Kind]
			if !ok {
				continue
			}
			mapped := false
			for _, p := range m.Properties {
				if p == exp.Property {
					mapped = true
					break
				}
			}
			if !mapped {
				return 0, 0, fmt.Errorf("fixture expectation property %s on %s is not in mapped HTTP fields", exp.Property, exp.Kind)
			}
			targets = append(targets, httpCheckTarget{Kind: exp.Kind, EntityID: exp.EntityID, Property: exp.Property})
		}
	} else {
		perKind := canonSample / 2
		rem := canonSample - perKind*2
		for _, kind := range []string{"item", "zone"} {
			lim := perKind
			if kind == "zone" {
				lim += rem
			}
			m := httpKindMappings[kind]
			rows, qerr := pool.Query(ctx, `
SELECT kind, entity_id, property
  FROM public.v_field_provenance
 WHERE kind = $1 AND property = ANY($2)
   AND entity_id ~ '^[1-9][0-9]{0,8}$'
   AND jsonb_typeof(value_json) IN ('string', 'number')
 ORDER BY md5(kind || ':' || entity_id || ':' || property)
 LIMIT $3`, kind, m.Properties, lim)
			if qerr != nil {
				return 0, 0, fmt.Errorf("sample canon winners %s: %w", kind, qerr)
			}
			for rows.Next() {
				var t httpCheckTarget
				if serr := rows.Scan(&t.Kind, &t.EntityID, &t.Property); serr != nil {
					rows.Close()
					return 0, 0, fmt.Errorf("scan canon target: %w", serr)
				}
				targets = append(targets, t)
			}
			rows.Close()
			if rerr := rows.Err(); rerr != nil {
				return 0, 0, fmt.Errorf("iterate canon targets: %w", rerr)
			}
		}
		if len(targets) == 0 {
			return 0, 0, errors.New("canon sample returned 0 candidate winners")
		}
	}

	pageCache := map[string]map[string]any{}
	seenTargets := map[string]bool{}
	for _, t := range targets {
		key := t.Kind + "\x00" + t.EntityID + "\x00" + t.Property
		if seenTargets[key] {
			continue
		}
		seenTargets[key] = true

		m := httpKindMappings[t.Kind]
		url := baseURL + m.PathPrefix + t.EntityID
		payload, ok := pageCache[t.Kind+"/"+t.EntityID]
		if !ok {
			payload, err = fetchJSON(ctx, client, url)
			if err != nil {
				return fieldChecks, checksPassed, fmt.Errorf("GET %s: %w", url, err)
			}
			pageCache[t.Kind+"/"+t.EntityID] = payload
		}

		var dbValRaw, dbLayer string
		err = pool.QueryRow(ctx, `
SELECT value_json::text, layer FROM public.v_field_provenance
 WHERE kind = $1 AND entity_id = $2 AND property = $3`, t.Kind, t.EntityID, t.Property).Scan(&dbValRaw, &dbLayer)
		if err != nil {
			return fieldChecks, checksPassed, fmt.Errorf("DB winner %s/%s/%s missing: %w", t.Kind, t.EntityID, t.Property, err)
		}
		if strings.TrimSpace(dbLayer) == "" {
			return fieldChecks, checksPassed, fmt.Errorf("DB winner %s/%s/%s has empty layer", t.Kind, t.EntityID, t.Property)
		}
		var dbVal any
		if uerr := json.Unmarshal([]byte(dbValRaw), &dbVal); uerr != nil {
			return fieldChecks, checksPassed, fmt.Errorf("decode DB value_json %s: %w", dbValRaw, uerr)
		}

		if err := checkOnePayload(payload, t, dbVal, dbLayer); err != nil {
			return fieldChecks, checksPassed, err
		}
		checksPassed += 2 // value equality + layer equality
		fieldChecks++
	}
	return fieldChecks, checksPassed, nil
}

// checkOnePayload verifies one field's served value and provenance layer against DB.
func checkOnePayload(payload map[string]any, t httpCheckTarget, dbVal any, dbLayer string) error {
	fields, ok := payload["fields"].(map[string]any)
	if !ok {
		return fmt.Errorf("%s %s: response missing fields object", t.Kind, t.EntityID)
	}
	gotVal, exists := fields[t.Property]
	if !exists {
		return fmt.Errorf("%s %s: response fields missing %q", t.Kind, t.EntityID, t.Property)
	}
	if !reflect.DeepEqual(gotVal, dbVal) {
		return fmt.Errorf("%s %s %s: API value %#v != DB winner value %#v", t.Kind, t.EntityID, t.Property, gotVal, dbVal)
	}
	prov, ok := payload["provenance"].(map[string]any)
	if !ok {
		return fmt.Errorf("%s %s: response missing provenance object", t.Kind, t.EntityID)
	}
	pEntry, ok := prov[t.Property].(map[string]any)
	if !ok {
		return fmt.Errorf("%s %s: provenance missing entry for %q", t.Kind, t.EntityID, t.Property)
	}
	gotLayer, _ := pEntry["layer"].(string)
	if gotLayer != dbLayer {
		return fmt.Errorf("%s %s %s: API provenance.layer %q != DB layer %q", t.Kind, t.EntityID, t.Property, gotLayer, dbLayer)
	}
	return nil
}

func fetchJSON(ctx context.Context, client *http.Client, url string) (map[string]any, error) {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP status %d (want 200): %s", resp.StatusCode, string(body[:min(len(body), 300)]))
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("decode JSON: %w", err)
	}
	return out, nil
}
