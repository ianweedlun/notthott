package askengine

import (
	"context"
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/jackc/pgx/v5/pgxpool"
)

const travelFlightCSVName = "ask-eval-25-travel-flight.csv"

func TestTravelFlightParsePhrasings(t *testing.T) {
	for _, tc := range []struct {
		in, from, to string
		ok           bool
	}{
		{"how long is the flight from Stormwind to Sentinel Hill", "Stormwind", "Sentinel Hill", true},
		{"Flight from Stormwind to Sentinel Hill", "Stormwind", "Sentinel Hill", true},
		{"flight time from Ironforge to Stormwind", "Ironforge", "Stormwind", true},
		{"how long does it take to fly from <A> to <B>", "<A>", "<B>", true},
		{"how long is the flight from Stormwind to Sentinel Hill?", "Stormwind", "Sentinel Hill", true},
		{"  HOW LONG DOES IT TAKE TO FLY FROM Ironforge TO Stormwind?  ", "Ironforge", "Stormwind", true},
		{"flight duration from 2 to 4", "2", "4", true},
		// Neighbours must NOT be claimed:
		{"flight path from Stormwind to Ironforge", "", "", false},
		{"how much is the flight from Stormwind to Ironforge?", "", "", false},
		{"how do I get from Stormwind to Ironforge", "", "", false},
		{"flights from Stormwind", "", "", false},
		{"where can I fly from Stormwind", "", "", false},
		{"flight from Stormwind", "", "", false},
	} {
		f, to, ok := parseTravelFlight(tc.in)
		if ok != tc.ok || f != tc.from || to != tc.to {
			t.Errorf("parseTravelFlight(%q) = (%q, %q, %v); want (%q, %q, %v)", tc.in, f, to, ok, tc.from, tc.to, tc.ok)
		}
	}
}

func TestTravelFlightFrozenQueriesUnclaimed(t *testing.T) {
	files, err := filepath.Glob("../../../toolkit/validation/ask-eval-*.csv")
	if err != nil || len(files) < 2 {
		t.Fatalf("find eval fixtures: %v, %v", files, err)
	}
	for _, file := range files {
		if filepath.Base(file) == travelFlightCSVName {
			continue
		}
		f, err := os.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		r := csv.NewReader(f)
		r.FieldsPerRecord = -1
		rows, err := r.ReadAll()
		f.Close()
		if err != nil || len(rows) == 0 {
			t.Fatalf("%s: read rows: %v", file, err)
		}
		for i, row := range rows[1:] {
			if len(row) == 0 {
				continue
			}
			if _, _, ok := parseTravelFlight(row[0]); ok {
				t.Errorf("%s:%d: pre-existing query captured by travel.flight: %q", file, i+2, row[0])
			}
		}
	}
}

func TestTravelFlightResolveNode(t *testing.T) {
	nodes := []flightNodeEntry{
		{ID: 4, Name: "Sentinel Hill, Westfall"},
		{ID: 2, Name: "Stormwind, Elwynn"},
		{ID: 19, Name: "Booty Bay, Stranglethorn"},
		{ID: 18, Name: "Booty Bay, Stranglethorn"},
		{ID: 6, Name: "Ironforge, Dun Morogh"},
	}
	for _, tc := range []struct {
		in     string
		wantID int64
		st     string
		nCands int
	}{
		{"Stormwind, Elwynn", 2, "found", 0},
		{"Stormwind", 2, "found", 0},
		{"stormwind", 2, "found", 0},
		{"Sentinel", 4, "found", 0},
		{"2", 2, "found", 0},
		{"node 4", 4, "found", 0},
		{"#4", 4, "found", 0},
		{"999999", 0, "unknown", 0},
		{"Nowhereville", 0, "unknown", 0},
		{"Booty Bay", 0, "ambiguous", 2},
	} {
		e, st, cands := resolveTravelFlightNode(nodes, tc.in)
		if st != tc.st || e.ID != tc.wantID || len(cands) != tc.nCands {
			t.Errorf("resolveTravelFlightNode(%q) = (%+v, %s, %d cands); want id=%d st=%s nCands=%d", tc.in, e, st, len(cands), tc.wantID, tc.st, tc.nCands)
		}
		if st == "ambiguous" && (len(cands) < 2 || cands[0].ID != 18 || cands[1].ID != 19) {
			t.Errorf("ambiguous candidates must be sorted by ID: %+v", cands)
		}
	}
}

func TestTravelFlightDurationLabel(t *testing.T) {
	for sec, want := range map[int]string{78: "1m 18s", 74: "1m 14s", 45: "45s", 120: "2m 0s", 3661: "1h 1m 1s"} {
		if got := travelFlightDurationLabel(sec); got != want {
			t.Errorf("travelFlightDurationLabel(%d) = %q, want %q", sec, got, want)
		}
	}
}

func travelFlightFakeDeps(rows []oracle2.FlightDurationLeg, avail bool) travelFlightDeps {
	return travelFlightDeps{
		nodes: func(ctx context.Context) ([]flightNodeEntry, error) {
			return []flightNodeEntry{
				{ID: 2, Name: "Stormwind, Elwynn"}, {ID: 4, Name: "Sentinel Hill, Westfall"},
				{ID: 18, Name: "Booty Bay, Stranglethorn"}, {ID: 19, Name: "Booty Bay, Stranglethorn"},
			}, nil
		},
		leg: func(ctx context.Context, fromID, toID int) (oracle2.FlightDurationsResult, error) {
			out := oracle2.FlightDurationsResult{
				Available: avail, Reason: "flight_durations_table_missing",
				Meta: oracle2.FlightDurationsMeta{Layer: "world:inflight", SourceCommit: "38c6a71a612f9dc0b0fa756f985bc518f21d36e4", License: "MIT"},
			}
			if !avail {
				return out, nil
			}
			out.Meta.PairCount = len(rows)
			for _, l := range rows {
				if l.FromNode == fromID && l.ToNode == toID {
					out.Legs = append(out.Legs, l)
				}
			}
			return out, nil
		},
	}
}

func TestTravelFlightAnswerHermetic(t *testing.T) {
	ctx := context.Background()
	measured := oracle2.FlightDurationLeg{
		FromNode: 2, FromName: "Stormwind, Elwynn", ToNode: 4, ToName: "Sentinel Hill, Westfall",
		Seconds: 78, Estimated: false, Layer: "world:inflight", SourceCommit: "38c6a71a612f9dc0b0fa756f985bc518f21d36e4",
	}

	t.Run("found_measured", func(t *testing.T) {
		r := travelFlightAnswerWithDeps(ctx, "Stormwind", "Sentinel Hill", travelFlightFakeDeps([]oracle2.FlightDurationLeg{measured}, true))
		if r.Intent != travelFlightIntent || r.Status != "answered" || r.Fields["seconds"] != 78 {
			t.Fatalf("got %+v", r)
		}
		v := r.View
		if v == nil || v.Seconds == nil || *v.Seconds != 78 || v.DurationLabel != "1m 18s" || v.Estimated == nil || *v.Estimated || v.Layer != "world:inflight" {
			t.Fatalf("view = %+v", v)
		}
		main, body := Headline(r)
		for _, s := range []string{main + " " + body} {
			if !strings.Contains(s, "Measured flight time") || !strings.Contains(s, "1m 18s") || !strings.Contains(s, "world:inflight") || !strings.Contains(s, "38c6a71") || !strings.Contains(s, "MIT") {
				t.Errorf("headline missing label/layer/pin/license: main=%q body=%q", main, body)
			}
		}
		joined := strings.Join(r.Provenance, ",") + " " + v.Provenance[0]
		if !strings.Contains(joined, "world:inflight") {
			t.Errorf("provenance missing world:inflight: %+v", r.Provenance)
		}
	})

	for _, bad := range []oracle2.FlightDurationLeg{
		{FromNode: 2, ToNode: 4, Seconds: 99, Estimated: true, Layer: "world:inflight"},
		{FromNode: 2, ToNode: 4, Seconds: 99, Estimated: false, Layer: "world:other"},
	} {
		r := travelFlightAnswerWithDeps(ctx, "Stormwind", "Sentinel Hill", travelFlightFakeDeps([]oracle2.FlightDurationLeg{bad}, true))
		if r.Status != "not_found" || r.Reason != "flight_time_not_recorded" || r.Fields != nil || r.View != nil {
			t.Fatalf("non-measured row must be honest miss, got %+v", r)
		}
	}

	t.Run("honest_misses_never_item_not_found", func(t *testing.T) {
		for _, tc := range []struct{ from, to, reason string }{
			{"Stormwind", "Sentinel Hill", "flight_time_not_recorded"}, // unrecorded pair
			{"Nowhereville", "Stormwind", "unknown_flight_node"},
			{"Stormwind", "Nowhereville", "unknown_flight_node"},
		} {
			r := travelFlightAnswerWithDeps(ctx, tc.from, tc.to, travelFlightFakeDeps(nil, true))
			if r.Status != "not_found" || r.Reason != tc.reason || r.View != nil || r.Fields != nil {
				t.Fatalf("%s->%s: got status=%s reason=%s fields=%v", tc.from, tc.to, r.Status, r.Reason, r.Fields)
			}
			m, b := Headline(r)
			if !strings.Contains(m+" "+b, "No measured flight time held for that leg") || strings.Contains(strings.ToLower(m+" "+b), "item") {
				t.Errorf("miss headline wrong: main=%q body=%q", m, b)
			}
		}
	})

	t.Run("ambiguous_hrefs", func(t *testing.T) {
		r := travelFlightAnswerWithDeps(ctx, "Booty Bay", "Stormwind", travelFlightFakeDeps(nil, true))
		if r.Status != "ambiguous" || len(r.Candidates) != 2 {
			t.Fatalf("got %+v", r)
		}
		for i, wantID := range []int64{18, 19} {
			c := r.Candidates[i]
			wantHref := "/travel/nodes/18"
			if i == 1 {
				wantHref = "/travel/nodes/19"
			}
			if c.ID != wantID || c.Href != wantHref {
				t.Errorf("candidate[%d] = %+v, want ID %d href %s", i, c, wantID, wantHref)
			}
		}
	})

	t.Run("table_missing", func(t *testing.T) {
		d := travelFlightFakeDeps(nil, false)
		d.nodes = func(ctx context.Context) ([]flightNodeEntry, error) { return nil, errTravelFlightTableMissing }
		r := travelFlightAnswerWithDeps(ctx, "Stormwind", "Sentinel Hill", d)
		if r.Status != "clarify" || r.Reason != "flight_duration_layer_unavailable" {
			t.Fatalf("got %+v", r)
		}
	})
}

func TestTravelFlightDispatchAndNeighborsHermetic(t *testing.T) {
	ctx := context.Background()
	st := &memStore{build: "1.60.1.71619", records: map[string]map[int64]*RecordData{}}
	for _, q := range []string{
		"flight from Stormwind to Sentinel Hill",
		"how long is the flight from Stormwind to Sentinel Hill",
		"flight time from Ironforge to Stormwind",
	} {
		r := Ask(ctx, st, q, nil)
		if r.Intent != travelFlightIntent || r.Status == "not_found" {
			t.Errorf("%q: got intent=%s status=%s", q, r.Intent, r.Status)
		}
	}
	for _, q := range []string{"flight path from Stormwind to Ironforge", "how much is the flight from Stormwind to Ironforge?"} {
		if r := Ask(ctx, st, q, nil); r.Intent != "route_flight" {
			t.Errorf("neighbor %q routed to %s, want route_flight", q, r.Intent)
		}
	}
}

func readTravelFlightCSVStrict(t *testing.T) ([][]string, []evalRow) {
	t.Helper()
	path := filepath.Join("..", "..", "..", "toolkit", "validation", travelFlightCSVName)
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	recs, err := r.ReadAll()
	if err != nil {
		t.Fatalf("read csv: %v", err)
	}
	if len(recs) < 2 {
		t.Fatalf("csv has no data rows")
	}
	h24, err := os.Open(filepath.Join("..", "..", "..", "toolkit", "validation", "ask-eval-24-chain-grammar.csv"))
	if err != nil {
		t.Fatal(err)
	}
	hdr24, err := csv.NewReader(h24).Read()
	h24.Close()
	if err != nil {
		t.Fatal(err)
	}
	wantHdr := strings.Join(hdr24, "|")
	if len(recs[0]) != 18 || strings.Join(recs[0], "|") != wantHdr {
		t.Fatalf("header mismatch (len=%d): %v", len(recs[0]), recs[0])
	}
	for i, rec := range recs {
		if len(rec) != 18 {
			t.Fatalf("row %d has %d fields, want 18 (row would be partially dropped by eval loader)", i+1, len(rec))
		}
	}
	// Also assert via loadAllEvalRows that the production Go loader sees the exact
	// same count and every field (no silently skipped or shifted rows).
	all := loadAllEvalRows(t)
	var got []evalRow
	idx := map[string]int{}
	for i, rec := range recs[1:] {
		idx[rec[0]] = i
	}
	for _, row := range all {
		if row.File == travelFlightCSVName {
			got = append(got, row)
			want := recs[idx[row.Query]+1]
			if len(want) != 18 || row.Intent != want[1] || row.Field != want[4] || row.ExpectedStatus != want[5] || row.ExpectedValue != want[6] || row.ExpectedCandidateIDs != want[10] || row.ExpectedReason != want[15] {
				t.Fatalf("loader mismatch for row %d (%q): %+v vs %v", row.RowNum, row.Query, row, want)
			}
		}
	}
	if len(got) != len(recs)-1 {
		t.Fatalf("Go eval loader loaded %d rows from %s, strict CSV has %d", len(got), travelFlightCSVName, len(recs)-1)
	}
	return recs, got
}

func TestTravelFlightEvalCSVStrictShapeAndLoader(t *testing.T) {
	recs, loaded := readTravelFlightCSVStrict(t)
	t.Logf("%s: strict 18-column data rows=%d, Go loader rows=%d", travelFlightCSVName, len(recs)-1, len(loaded))
}

func TestTravelFlightLivePGNewCSVRowsAndMeasuredParity(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG travel.flight checks")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect pg: %v", err)
	}
	defer pool.Close()
	store := NewOracle2Store(pool)

	_, loaded := readTravelFlightCSVStrict(t)
	if len(loaded) == 0 {
		t.Fatal("no new CSV rows loaded")
	}
	pass := 0
	for _, row := range loaded {
		resp := Ask(ctx, store, row.Query, nil)
		if fails := checkEvalRow(row, resp); len(fails) > 0 {
			t.Errorf("CSV row %q failed: %v", row.Query, fails)
			continue
		}
		if row.ExpectedStatus == "answered" {
			main, body := Headline(resp)
			if !strings.Contains(main, "Measured flight time") || !strings.Contains(body, "world:inflight") {
				t.Errorf("answered row %q headline lacks label/layer: %q / %q", row.Query, main, body)
			}
		}
		pass++
	}
	t.Logf("travel.flight new CSV rows via checkEvalRow: pass=%d total=%d", pass, len(loaded))
}
