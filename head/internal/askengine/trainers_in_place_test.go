package askengine

import (
	"context"
	"encoding/csv"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/jackc/pgx/v5/pgxpool"
)

const trainersInPlaceCSVName = "ask-eval-22-trainers-in-place.csv"

func TestTrainersInPlaceCollisionGateHermetic(t *testing.T) {
	regexps := []*regexp.Regexp{expandTrainersInPlaceRe, expandTrainersBareRe}

	// Brief-mandated 323 frozen + 21 phase-1 collision check (own assertion so
	// the existing 344 pin in intents_expand2_test.go stays untouched).
	frozen344 := loadCSVQueriesByName(t, append(append([]string{}, frozenAskEvalFiles...), "ask-eval-13-expand.csv"))
	if len(frozen344) != 344 {
		t.Fatalf("frozen+phase1 count = %d, want 344", len(frozen344))
	}
	for i, re := range regexps {
		for _, q := range frozen344 {
			if re.MatchString(q) {
				t.Errorf("regex[%d] %s matches frozen/phase-1 query %q", i, re.String(), q)
			}
		}
	}

	// Class check across EVERY pre-existing eval CSV (not only 344) so the
	// offline routing gate (TestAskEvalAll302RoutingOffline) never re-routes an
	// existing row. Only our own new additive CSV is excluded.
	dir := filepath.Join("testdata", "eval")
	files, err := filepath.Glob(filepath.Join(dir, "ask-eval-*.csv"))
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, fpath := range files {
		name := filepath.Base(fpath)
		if name == trainersInPlaceCSVName {
			continue
		}
		f, err := os.Open(fpath)
		if err != nil {
			t.Fatal(err)
		}
		r := csv.NewReader(f)
		r.FieldsPerRecord = -1
		recs, err := r.ReadAll()
		f.Close()
		if err != nil || len(recs) < 1 {
			t.Fatalf("read %s: err=%v", name, err)
		}
		qi := -1
		for i, h := range recs[0] {
			if h == "query" {
				qi = i
			}
		}
		if qi < 0 {
			continue
		}
		for _, rec := range recs[1:] {
			if qi >= len(rec) || strings.TrimSpace(rec[qi]) == "" {
				continue
			}
			q := rec[qi]
			checked++
			for i, re := range regexps {
				if re.MatchString(q) {
					t.Errorf("%s query %q matches listing regex[%d]", name, q, i)
				}
			}
			if rule, _, ok := matchExpandRule(q); ok && rule.intent == intentTrainersInPlace {
				t.Errorf("%s query %q claimed by listing rule %+v", name, q, rule)
			}
		}
	}
	if checked < 300 {
		t.Fatalf("checked only %d pre-existing CSV queries, want >300 (non-vacuous)", checked)
	}

	// Non-vacuous positive control: our new CSV's 12 listing rows all match
	// the listing intent via matchExpandRule, and the control row matches profession.
	rows := loadCSVRowsByName(t, trainersInPlaceCSVName)
	listingSeen := 0
	for _, rec := range rows {
		q := rec[0]
		wantIntent := rec[1]
		rule, _, ok := matchExpandRule(q)
		if !ok || rule.intent != wantIntent {
			t.Errorf("new CSV query %q -> rule=%+v ok=%v, want intent %s", q, rule, ok, wantIntent)
			continue
		}
		if rule.intent == intentTrainersInPlace {
			listingSeen++
		}
	}
	if listingSeen != 12 {
		t.Fatalf("listing rule matched %d new CSV rows, want 12", listingSeen)
	}
	t.Logf("trainers.in_place collision gate: 2 regexes x %d (344 frozen+phase1, %d all pre-existing CSV) queries -> 0 collisions", 344+checked, checked)
}

func loadCSVRowsByName(t *testing.T, name string) [][]string {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", "eval", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	recs, err := csv.NewReader(f).ReadAll()
	if err != nil || len(recs) < 2 {
		t.Fatalf("read %s: err=%v rows=%d", name, err, len(recs))
	}
	return recs[1:]
}

func TestTrainersInPlaceRoutingHermetic(t *testing.T) {
	for _, q := range []string{
		"trainers in stormwind", "trainers in Stormwind City?", "TRAINERS IN ORGRIMMAR!",
		"trainers in #1519", "trainers in zone 1519", "trainers", "Trainers",
	} {
		rule, _, ok := matchExpandRule(q)
		if !ok || rule.intent != intentTrainersInPlace || rule.kind != "trainers_in_place" {
			t.Errorf("%q -> rule=%+v ok=%v, want trainers.in_place / trainers_in_place", q, rule, ok)
		}
	}
	// Profession and category phrasings must never be claimed by the listing rule.
	for _, q := range []string{
		"fishing trainer in stormwind", "who trains Mining in Stormwind",
		"where is the mining trainer in Stormwind", "class trainers in stormwind",
		"trainer", "what trainer service teaches Mining",
	} {
		if rule, _, ok := matchExpandRule(q); ok && rule.intent == intentTrainersInPlace {
			t.Errorf("listing rule hijacked %q (%+v)", q, rule)
		}
	}
	// Brief grammar `trainers?` also accepts singular `trainer in <place>` (no CSV collision).
	if rule, _, ok := matchExpandRule("trainer in stormwind"); !ok || rule.intent != intentTrainersInPlace {
		t.Errorf("singular generic trainer-in phrasing should follow brief trainers? regex: %+v ok=%v", rule, ok)
	}
	for _, q := range []string{"fishing trainer in stormwind", "who trains Mining in Stormwind"} {
		rule, _, ok := matchExpandRule(q)
		if !ok || rule.intent != intentProfTrainer {
			t.Errorf("profession phrasing %q lost profession rule: %+v ok=%v", q, rule, ok)
		}
	}

	// Full dispatcher offline routing on all rows of the new CSV (including
	// non-PG store fallback paths): intent must always match the CSV intent.
	st := &memStore{build: "1.60.1.71619"}
	loaded := loadAllEvalRows(t)
	found := 0
	for _, row := range loaded {
		if row.File != trainersInPlaceCSVName {
			continue
		}
		found++
		resp := Ask(context.Background(), st, row.Query, nil)
		if resp.Intent != row.Intent {
			t.Errorf("offline Ask(%q) intent=%q, want %q", row.Query, resp.Intent, row.Intent)
		}
	}
	if found != 13 {
		t.Fatalf("found %d rows for %s, want 13", found, trainersInPlaceCSVName)
	}
}

func inPlaceHermeticFixture(t *testing.T) (oracle2.TrainerInPlaceIndex, oracle2.TrainerInPlacePG, map[int64]string) {
	t.Helper()
	pool := openHeldTrainersTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, cleanup, err := oracle2.WriteTrainerInPlaceFixturePG(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cctx, ccancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer ccancel()
		if err := cleanup(cctx); err != nil {
			t.Errorf("cleanup in-place fixture: %v", err)
		}
	})

	// Collect all 502 export rows through the slice-1 reader itself (3 pages of 200).
	var allRows []oracle2.TrainerInPlaceRow
	for page := 1; page <= 3; page++ {
		idx, err := oracle2.QueryTrainersInPlaceExport(page, 200, oracle2.TrainerInPlaceFilters{})
		if err != nil {
			t.Fatal(err)
		}
		allRows = append(allRows, idx.Rows...)
	}
	if len(allRows) != 502 {
		t.Fatalf("fixture export rows = %d, want 502", len(allRows))
	}

	exportOnly := map[int64]bool{251366: true, 251902: true, 254360: true, 255002: true, 256518: true, 258934: true, 263645: true}
	pg := oracle2.TrainerInPlacePG{Labels: map[int64]string{}, Layers: map[int64]string{}, Zones: map[int64]*int64{}}
	add := func(id int64, label, layer string, zone *int64) {
		pg.Labels[id] = label
		pg.Layers[id] = layer
		if zone != nil {
			v := *zone
			pg.Zones[id] = &v
		}
	}
	for _, r := range allRows {
		if exportOnly[r.NPCID] {
			continue
		}
		lbl := ""
		if r.Label != nil {
			lbl = *r.Label
		}
		add(r.NPCID, lbl, "world:polestar", r.ZoneID)
	}
	for _, id := range []int64{246152, 251374, 251376, 254082, 254087, 258930} {
		add(id, "Shaman Trainer", "world:eglink", nil)
	}
	z148 := int64(148)
	add(3702, "Pet Trainer", "world:eglink", &z148)
	pg.Total = int64(len(pg.Labels))

	names := map[int64]string{
		1519: "Stormwind City", 1537: "Ironforge", 1637: "Orgrimmar", 1638: "Thunder Bluff",
		1497: "Undercity", 1657: "Darnassus", 12: "Elwynn Forest", 40: "Westfall",
		148: "Darkshore", 1: "Dun Morogh", 14: "Duskwood", 85: "Tirisfal Glades",
		141: "Mulgore", 215: "Barrens",
	}
	idx1519, err := oracle2.QueryTrainersInPlaceExport(1, expandRowCap, oracle2.TrainerInPlaceFilters{Zone: "1519"})
	if err != nil {
		t.Fatal(err)
	}
	return idx1519, pg, names
}

func TestTrainersInPlaceProjectionHermetic(t *testing.T) {
	idx1519, pg, names := inPlaceHermeticFixture(t)
	zSW := expandZoneHit{ID: 1519, Name: "Stormwind City"}

	// 1. Zone 1519 answered: 32 rows, parity fields, 14-id disclosure, headline.
	resp := buildTrainersInPlaceResponse(idx1519, pg, names, oracle2.TrainersInPlaceDivergenceFromIndex(idx1519, pg), &zSW, []int64{16509}, nil)
	if resp.Status != "answered" || resp.Intent != intentTrainersInPlace {
		t.Fatalf("status/intent = %s/%s", resp.Status, resp.Intent)
	}
	if resp.View == nil || resp.View.Kind != viewKindTrainersInPlace || resp.View.Mode != "trainers_in_place" {
		t.Fatalf("view = %+v", resp.View)
	}
	if resp.View.Zone == nil || resp.View.Zone.ID != 1519 || *resp.View.TotalMatch != 32 || len(resp.View.Rows) != 32 || resp.View.Truncated {
		t.Fatalf("view totals/rows/zone mismatch: total=%v rows=%d zone=%+v trunc=%v", resp.View.TotalMatch, len(resp.View.Rows), resp.View.Zone, resp.View.Truncated)
	}
	div := oracle2.TrainersInPlaceDivergenceFromIndex(idx1519, pg)
	if div.Count != 14 || div.Zone148PGOnlyID != 3702 {
		t.Fatalf("fixture divergence = %+v, want count 14 and 3702 at 148", div)
	}
	row0 := resp.View.Rows[0]
	for _, k := range []string{"npc_id", "name", "label", "subname", "zone_id", "zone_state", "zone_name", "href", "label_basis", "provenance", "layer", "build"} {
		if _, ok := row0[k]; !ok {
			t.Fatalf("row 0 missing field %q: %v", k, row0)
		}
	}
	main, body := Headline(resp)
	if !strings.Contains(main, "Stormwind City") || !strings.Contains(main, "32") {
		t.Errorf("main = %q", main)
	}
	for _, lit := range []string{"oracle-v1.4-2026-12-23", "world:polestar", "1.60.1.71619", "14 ids", "3702", "zone 148", "16509"} {
		if !strings.Contains(body, lit) {
			t.Errorf("body missing %q: %s", lit, body)
		}
	}

	// eval-row check parity with CSV expectations (answered row).
	ev := evalRow{
		Query: "trainers in stormwind", Intent: intentTrainersInPlace,
		Field: "total_matching", ExpectedStatus: "answered", ExpectedValue: "32",
		ExpectedViewKind: viewKindTrainersInPlace, ExpectedViewMode: "trainers_in_place", ExpectedViewZoneID: "1519",
		HasViewCols: true,
	}
	if fails := checkEvalRow(ev, resp); len(fails) != 0 {
		t.Errorf("checkEvalRow zone 1519 fails: %v", fails)
	}

	// 2. Unfiltered bare export: reader caps pageSize at 200 and reports total 502
	// with truncated=true.
	full, err := oracle2.QueryTrainersInPlaceExport(1, 200, oracle2.TrainerInPlaceFilters{})
	if err != nil {
		t.Fatal(err)
	}
	if full.Total != 502 || len(full.Rows) != 200 {
		t.Fatalf("unfiltered export reader: total=%d len(rows)=%d, want 502/200", full.Total, len(full.Rows))
	}
	bareResp := buildTrainersInPlaceResponse(full, pg, names, div, nil, nil, nil)
	if bareResp.View == nil || !bareResp.View.Truncated || bareResp.View.Cap != expandRowCap || len(bareResp.View.Rows) != expandRowCap || *bareResp.View.TotalMatch != 502 || bareResp.View.Zone != nil {
		t.Fatalf("bare view cap/truncation wrong: %+v", bareResp.View)
	}
	evBare := evalRow{
		Query: "trainers", Intent: intentTrainersInPlace,
		Field: "total_matching", ExpectedStatus: "answered", ExpectedValue: "502",
		ExpectedViewKind: viewKindTrainersInPlace, ExpectedViewMode: "trainers_in_place",
		HasViewCols: true,
	}
	if fails := checkEvalRow(evBare, bareResp); len(fails) != 0 {
		t.Errorf("checkEvalRow bare trainers fails: %v", fails)
	}
	bm, bb := Headline(bareResp)
	if !strings.Contains(bm, "502") || !strings.Contains(bb, "Showing first 200 of 502") {
		t.Errorf("bare headline = %q / %q", bm, bb)
	}

	// 3. Westfall (zone 40, measured 0 export labels) honest zero != missing zone.
	idx40, err := oracle2.QueryTrainersInPlaceExport(1, expandRowCap, oracle2.TrainerInPlaceFilters{Zone: "40"})
	if err != nil {
		t.Fatal(err)
	}
	zW := expandZoneHit{ID: 40, Name: "Westfall"}
	zeroResp := buildTrainersInPlaceResponse(idx40, pg, names, div, &zW, []int64{206, 16149}, nil)
	if zeroResp.Status != "not_found" || zeroResp.Reason != "zone_has_no_recorded_trainer_labels" || zeroResp.View != nil {
		t.Fatalf("zero response = status=%s reason=%s view=%v", zeroResp.Status, zeroResp.Reason, zeroResp.View)
	}
	zm, zb := Headline(zeroResp)
	if zm != "0 held labels in Westfall" || !strings.Contains(zb, "measured empty set") || !strings.Contains(zb, "0 held Trainer subname labels") {
		t.Errorf("zero headline = %q / %q", zm, zb)
	}
	evZero := evalRow{
		Query: "trainers in westfall", Intent: intentTrainersInPlace,
		ExpectedStatus: "not_found", ExpectedReason: "zone_has_no_recorded_trainer_labels",
		HasViewCols: true, ExpectedViewKind: "",
	}
	if fails := checkEvalRow(evZero, zeroResp); len(fails) != 0 {
		t.Errorf("checkEvalRow westfall zero fails: %v", fails)
	}

	// 4. Explicit zone-id parser parity (Browse filter zone=0 vs unknown stay distinct in export).
	idxZero, _ := oracle2.QueryTrainersInPlaceExport(1, 200, oracle2.TrainerInPlaceFilters{Zone: "0"})
	idxNull, _ := oracle2.QueryTrainersInPlaceExport(1, 200, oracle2.TrainerInPlaceFilters{Zone: "unknown"})
	if idxZero.Total != 118 || idxNull.Total != 86 || full.Counts.ZoneZero != 118 || full.Counts.ZoneNull != 86 {
		t.Fatalf("NULL vs 0 buckets conflated: zero=%d null=%d counts=%+v", idxZero.Total, idxNull.Total, full.Counts)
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
