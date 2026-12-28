package askengine

import (
	"context"
	"encoding/json"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TestAskWave4LivePGAccuracy cross-checks Wave 4 answers against real held SQL
// values (R55 accuracy oracle, not merely self-consistency). Read-only SELECTs
// only; skips cleanly when NOTTHOTT_DSN is unset or PG is unreachable.
func TestAskWave4LivePGAccuracy(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("NOTTHOTT_DSN"))
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG Wave 4 test")
	}
	baseCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	pool, err := pgxpool.New(baseCtx, dsn)
	if err != nil {
		t.Skipf("live PG pool config unreachable: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(baseCtx); err != nil {
		t.Skipf("live PG unreachable: %v", err)
	}
	ctx, cancelRun := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancelRun()
	store := NewOracle2Store(pool)

	t.Run("entrance and rare and locate parity", func(t *testing.T) {
		baseEnt := Ask(ctx, store, "Where is the entrance to Deadmines?", nil)
		for _, q := range []string{"Where do I find the entrance to Deadmines?", "How do I get into Deadmines?"} {
			r := Ask(ctx, store, q, nil)
			m1, b1 := Headline(r)
			m2, b2 := Headline(baseEnt)
			if r.Intent != "dungeon.entrance" || r.Status != "answered" || m1 != m2 || b1 != b2 {
				t.Fatalf("%q entrance parity mismatch: %s/%s main=%q want %q", q, r.Intent, r.Status, m1, m2)
			}
			if !strings.Contains(m1, "Deadmines entrance:") {
				t.Fatalf("unexpected entrance main %q", m1)
			}
		}
		rBad := Ask(ctx, store, "Where do I find the entrance to NonexistentDungeon999?", nil)
		if rBad.Intent != "dungeon.entrance" || rBad.Status != "not_found" {
			t.Fatalf("unknown entrance intent=%s status=%s", rBad.Intent, rBad.Status)
		}
		rRoute := Ask(ctx, store, "How do I get from Stormwind to Ironforge?", nil)
		if rRoute.Intent != "route_flight" || rRoute.Status != "answered" {
			t.Fatalf("route_flight hijacked: %s/%s", rRoute.Intent, rRoute.Status)
		}

		baseRare := Ask(ctx, store, "rare mobs in Westfall", nil)
		baseRM, _ := Headline(baseRare)
		for _, q := range []string{"Where are rare NPCs in Westfall?", "Rare NPCs in Westfall"} {
			r := Ask(ctx, store, q, nil)
			m, _ := Headline(r)
			if r.Intent != "npc.rare" || r.Status != "answered" || m != baseRM || m != "9 listed rare NPCs in Westfall" {
				t.Fatalf("%q rare parity mismatch: intent=%s st=%s main=%q", q, r.Intent, r.Status, m)
			}
			if r.View == nil || r.View.Kind != "rare" || baseRare.View == nil || r.View.Listed == nil || *r.View.Listed != *baseRare.View.Listed {
				t.Fatalf("%q rare view mismatch", q)
			}
		}
		for _, q := range []string{"Where are rare NPCs in Atlantis?", "Rare NPCs in Atlantis"} {
			r := Ask(ctx, store, q, nil)
			if r.Intent != "npc.rare" || r.Status != "not_found" {
				t.Fatalf("%q Atlantis mismatch: %s/%s", q, r.Intent, r.Status)
			}
		}
		if r := Ask(ctx, store, "rare mobs in Atlantis", nil); r.Intent != "npc.rare" || r.Status != "not_found" {
			t.Fatalf("rare mobs Atlantis changed: %s/%s", r.Intent, r.Status)
		}
		if r := Ask(ctx, store, "rare mobs in Elwynn at level 99", nil); r.Intent != "npc.rare" || r.Status != "clarify" {
			t.Fatalf("rare mobs level 99 changed: %s/%s", r.Intent, r.Status)
		}

		baseLoc := Ask(ctx, store, "Where is Jitters?", nil)
		baseLM, baseLB := Headline(baseLoc)
		for _, q := range []string{"Where is Jitters located?", "Where does Jitters spawn?", "Find Jitters"} {
			r := Ask(ctx, store, q, nil)
			m, b := Headline(r)
			if r.Intent != "map_locate" || r.Status != "answered" || r.Entity == nil || r.Entity.ID != 288 || m != baseLM || b != baseLB {
				t.Fatalf("%q locate parity mismatch: %s/%s ent=%+v main=%q want %q", q, r.Intent, r.Status, r.Entity, m, baseLM)
			}
		}
		mcBase := Ask(ctx, store, "Where is Marshal McBride?", nil)
		mcAlt := Ask(ctx, store, "Where is Marshal McBride located?", nil)
		if mcBase.Status != mcAlt.Status || mcBase.Intent != mcAlt.Intent || mcBase.Reason != mcAlt.Reason {
			t.Fatalf("McBride outcome mismatch: %+v vs %+v", mcBase, mcAlt)
		}
		m1, _ := Headline(mcBase)
		m2, _ := Headline(mcAlt)
		if m1 != m2 {
			t.Fatalf("McBride main mismatch: %q vs %q", m1, m2)
		}
		if r := Ask(ctx, store, "Find ZzythNonexistent999", nil); r.Intent != "map_locate" || r.Status != "not_found" {
			t.Fatalf("Find unknown mismatch: %s/%s", r.Intent, r.Status)
		}
		if r := Ask(ctx, store, "Where does Linen Cloth drop?", nil); r.Intent != "item.sources" || r.Status != "partial" { // SUPERSEDED 2026-12-28: exact name Linen Cloth is 1 item ID 2589 (2996 = Bolt of Linen Cloth)
			t.Fatalf("Linen Cloth drop control changed (want item.sources/partial for unique exact ID 2589): %s/%s", r.Intent, r.Status)
		}
		if r := Ask(ctx, store, "where does item 14047 drop?", nil); r.Intent != "item.sources" || r.Status != "partial" {
			t.Fatalf("item 14047 drop control changed: %s/%s", r.Intent, r.Status)
		}
	})

	t.Run("level chain and next chain parity and SQL band", func(t *testing.T) {
		var mn, mx int
		err := pool.QueryRow(ctx, `
SELECT (r.value_json->>'min')::int, (r.value_json->>'max')::int
  FROM public.v_field_provenance r
 WHERE r.kind = 'zone' AND r.property = 'level_range' AND r.entity_id = '10'`).Scan(&mn, &mx)
		if err != nil {
			t.Fatalf("SQL Duskwood level_range: %v", err)
		}
		rz := Ask(ctx, store, "What level range is Duskwood?", nil)
		zm, _ := Headline(rz)
		wantBand := "levels " + strconv.Itoa(mn) + "–" + strconv.Itoa(mx)
		if rz.Intent != "zone.level" || rz.Status != "answered" || !strings.Contains(zm, wantBand) {
			t.Fatalf("Duskwood level mismatch: %s/%s main=%q want band %q (SQL %d-%d)", rz.Intent, rz.Status, zm, wantBand, mn, mx)
		}
		if mn != 18 || mx != 30 {
			t.Logf("note: live SQL Duskwood band is %d-%d (card measured 18-30)", mn, mx)
		}
		if ru := Ask(ctx, store, "level range for Uldaman", nil); ru.Intent != "dungeon.level" || ru.Status != "answered" {
			t.Fatalf("Uldaman control changed: %s/%s", ru.Intent, ru.Status)
		}

		baseCh := Ask(ctx, store, "Next quest after Jitters' Growling Gut?", nil)
		bm, bb := Headline(baseCh)
		for _, q := range []string{"What is the next quest after quest 5?", "What quest follows Jitters' Growling Gut?"} {
			r := Ask(ctx, store, q, nil)
			m, b := Headline(r)
			if r.Intent != "chain" || r.Status != "answered" || m != bm || b != bb || !strings.Contains(m, "Quest chain for Jitters' Growling Gut (#5)") {
				t.Fatalf("%q chain mismatch: %s/%s main=%q want %q", q, r.Intent, r.Status, m, bm)
			}
		}
		if r := Ask(ctx, store, "What quest follows ZzythNonexistent999?", nil); r.Intent != "chain" || r.Status != "not_found" {
			t.Fatalf("unknown chain mismatch: %s/%s", r.Intent, r.Status)
		}
	})

	t.Run("quest prereq accuracy vs SQL prereq JSON and titles", func(t *testing.T) {
		var t163 string
		if err := pool.QueryRow(ctx, `SELECT value_json#>>'{}' FROM public.v_field_provenance WHERE kind='quest' AND entity_id='163' AND property='title'`).Scan(&t163); err != nil {
			t.Fatalf("SQL title 163: %v", err)
		}
		if t163 != "Raven Hill" {
			t.Fatalf("SQL title of quest 163 = %q, want hard-asserted Raven Hill", t163)
		}
		cases := []struct {
			q         string
			wantQID   string
			wantIDs   []int64
			mainMust  []string
			mainNo    []string
			wantBCInM bool
		}{
			{"What do I need to do before quest 5?", "5", []int64{163}, []string{t163, "Raven Hill", "breadcrumb", "lead-in"}, []string{"[{"}, true},
			{"Is there a quest before quest 5?", "5", []int64{163}, []string{t163}, []string{"[{"}, true},
			{"What quest do I need before Jitters' Growling Gut?", "5", []int64{163}, []string{t163}, []string{"[{"}, true},
			{"What do I need to do before quest 93?", "93", []int64{5}, []string{"Jitters' Growling Gut"}, []string{"[{", "breadcrumb"}, false},
		}
		for _, tc := range cases {
			var rawP string
			if err := pool.QueryRow(ctx, `SELECT value_json::text FROM public.v_field_provenance WHERE kind='quest' AND entity_id=$1 AND property='prereq'`, tc.wantQID).Scan(&rawP); err != nil {
				t.Fatalf("SQL prereq %s: %v", tc.wantQID, err)
			}
			var dec []map[string]any
			if err := json.Unmarshal([]byte(rawP), &dec); err != nil {
				t.Fatalf("unmarshal SQL prereq: %v", err)
			}
			var sqlIDs []int64
			for _, m := range dec {
				if id, ok := exInt64(m["quest"]); ok {
					sqlIDs = append(sqlIDs, id)
				}
			}
			sort.Slice(sqlIDs, func(i, j int) bool { return sqlIDs[i] < sqlIDs[j] })
			wantSorted := append([]int64(nil), tc.wantIDs...)
			sort.Slice(wantSorted, func(i, j int) bool { return wantSorted[i] < wantSorted[j] })

			r := Ask(ctx, store, tc.q, nil)
			m, b := Headline(r)
			if r.Status != "answered" || r.Intent != "quest.prereq" {
				t.Fatalf("%q: status=%s intent=%s", tc.q, r.Status, r.Intent)
			}
			gotIDs := int64SliceOfField(r.Fields["prereq_ids"])
			sort.Slice(gotIDs, func(i, j int) bool { return gotIDs[i] < gotIDs[j] })
			gotSQLSorted := append([]int64(nil), gotIDs...)
			if !reflectInt64Equal(gotIDs, sqlIDs) || !reflectInt64Equal(wantSorted, sqlIDs) || !reflectInt64Equal(gotSQLSorted, wantSorted) {
				t.Fatalf("%q prereq_ids=%v SQL=%v want=%v", tc.q, gotIDs, sqlIDs, wantSorted)
			}
			for _, sub := range tc.mainMust {
				if !strings.Contains(m, sub) {
					t.Errorf("%q main %q missing %q", tc.q, m, sub)
				}
			}
			for _, sub := range tc.mainNo {
				if strings.Contains(strings.ToLower(m), strings.ToLower(sub)) || strings.Contains(b, "[{") {
					t.Errorf("%q main/body leaked %q: m=%q b=%q", tc.q, sub, m, b)
				}
			}
			if !tc.wantBCInM && strings.Contains(strings.ToLower(b), "breadcrumb") {
				t.Errorf("%q non-breadcrumb prereq body must not mislabel as breadcrumb: %q", tc.q, b)
			}
			wantTargetID, _ := strconv.ParseInt(tc.wantQID, 10, 64)
			if r.Entity == nil || r.Entity.ID != wantTargetID || r.Entity.Kind != "quest" {
				t.Errorf("%q target entity = %+v, want quest %d", tc.q, r.Entity, wantTargetID)
			}
		}

		// Absent prereq winner row: find a real quest ID via SQL that has title
		// winner but zero prereq rows; must return partial prereq_not_recorded.
		var noPrcID string
		if err := pool.QueryRow(ctx, `
SELECT entity_id FROM public.v_field_provenance
 WHERE kind='quest' AND property='title'
   AND entity_id NOT IN (SELECT entity_id FROM public.v_field_provenance WHERE kind='quest' AND property='prereq')
 ORDER BY entity_id LIMIT 1`).Scan(&noPrcID); err != nil {
			t.Fatalf("SQL find quest without prereq: %v", err)
		}
		rp := Ask(ctx, store, "Is there a quest before quest "+noPrcID+"?", nil)
		pm, pb := Headline(rp)
		if rp.Status != "partial" || rp.Intent != "quest.prereq" || rp.Reason != "prereq_not_recorded" {
			t.Fatalf("absent prereq quest %s: got %s/%s/%s", noPrcID, rp.Status, rp.Intent, rp.Reason)
		}
		if !strings.Contains(pm, "No prerequisite winner recorded in held data") || strings.Contains(strings.ToLower(pb), "has no prerequisites") {
			t.Fatalf("dishonest absent-prereq wording: m=%q b=%q", pm, pb)
		}

		if rnf := Ask(ctx, store, "Is there a quest before quest 99999999?", nil); rnf.Status != "not_found" || rnf.Intent != "quest.prereq" {
			t.Fatalf("nonexistent prereq quest: %s/%s", rnf.Intent, rnf.Status)
		}
		if rc := Ask(ctx, store, "prereqs for quest 135", &SessionState{Version: 1}); rc.Intent != "quest.fact" || rc.Status != "answered" {
			t.Fatalf("prereqs for quest 135 changed: intent=%s status=%s", rc.Intent, rc.Status)
		}
	})

	t.Run("zone.npcs SQL count and first 20 ID/name accuracy", func(t *testing.T) {
		var sqlCount int
		if err := pool.QueryRow(ctx, `
SELECT count(DISTINCT entity_id) FROM public.v_field_provenance
 WHERE kind='npc' AND property='zone' AND (value_json#>>'{}') = '40'`).Scan(&sqlCount); err != nil {
			t.Fatalf("SQL count zone=40: %v", err)
		}
		r := Ask(ctx, store, "What mobs are in Westfall?", nil)
		m, b := Headline(r)
		if r.Status != "answered" || r.Intent != zoneNPCsIntent {
			t.Fatalf("zone.npcs status=%s intent=%s", r.Status, r.Intent)
		}
		if !strings.Contains(m, "Westfall: "+strconv.Itoa(sqlCount)+" NPCs") || strings.Contains(m, "[") {
			t.Fatalf("zone.npcs main %q does not carry SQL count %d cleanly", m, sqlCount)
		}
		if !strings.Contains(b, "Source: npc.zone from world:questie (zone 40); first 20 of ") {
			t.Fatalf("zone.npcs body missing provenance note: %q", b)
		}
		if r.View == nil || len(r.View.Rows) != 20 {
			t.Fatalf("expected 20 view rows, got %+v", r.View)
		}
		// Fetch first 20 SQL-sorted IDs and compare names against SQL too.
		rows, err := pool.Query(ctx, `
SELECT entity_id FROM (
  SELECT DISTINCT entity_id FROM public.v_field_provenance
   WHERE kind='npc' AND property='zone' AND (value_json#>>'{}') = '40'
) t ORDER BY (entity_id::bigint) ASC LIMIT 20`)
		if err != nil {
			t.Fatalf("SQL first 20 query: %v", err)
		}
		var sqlIDs []int64
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			id, _ := strconv.ParseInt(s, 10, 64)
			sqlIDs = append(sqlIDs, id)
		}
		rows.Close()
		sort.Slice(sqlIDs, func(i, j int) bool { return sqlIDs[i] < sqlIDs[j] })

		for i, vr := range r.View.Rows {
			vid, _ := exInt64(vr["id"])
			if vid != sqlIDs[i] {
				t.Fatalf("row %d id=%d, want SQL sorted id %d", i, vid, sqlIDs[i])
			}
			var sqlName string
			if err := pool.QueryRow(ctx, `SELECT value_json#>>'{}' FROM public.v_field_provenance WHERE kind='npc' AND entity_id=$1 AND property='name' LIMIT 1`, strconv.FormatInt(sqlIDs[i], 10)).Scan(&sqlName); err == nil {
				if exStr(vr["name"]) != sqlName {
					t.Errorf("row %d npc %d name=%q SQL name=%q", i, vid, vr["name"], sqlName)
				}
			}
			if lv := exStr(vr["level"]); strings.Contains(lv, "[") {
				t.Errorf("row %d raw level array leaked: %q", i, lv)
			}
		}
		for _, q := range []string{"What NPCs are in Westfall?", "Who can I find in Westfall?"} {
			rq := Ask(ctx, store, q, nil)
			qm, _ := Headline(rq)
			if rq.Intent != zoneNPCsIntent || rq.Status != "answered" || qm != m {
				t.Fatalf("%q zone.npcs parity failed: %s/%s %q", q, rq.Intent, rq.Status, qm)
			}
		}
		for _, bad := range []string{"What NPCs are in NonexistentZone999?", "What mobs are in NonexistentZone999?"} {
			rb := Ask(ctx, store, bad, nil)
			if rb.Intent != zoneNPCsIntent || rb.Status != "not_found" {
				t.Fatalf("%q: expected zone.npcs not_found, got %s/%s", bad, rb.Intent, rb.Status)
			}
		}
		if rr := Ask(ctx, store, "rare mobs in Westfall", nil); rr.Intent != "npc.rare" {
			t.Fatalf("rare mobs in Westfall became %s", rr.Intent)
		}
	})
}

func reflectInt64Equal(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
