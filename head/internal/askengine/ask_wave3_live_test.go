package askengine

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ianweedlun/notthott/head/internal/pipeline/recipes"
)

// TestAskWave3LivePG verifies Wave 3A Batch-1 field answers against real
// PostgreSQL v_field_provenance ground truth. Skips cleanly when NOTTHOTT_DSN is
// unset or unreachable (bare CI runner). Read-only SELECTs only; caller sets
// PGOPTIONS='-c default_transaction_read_only=on'.
func TestAskWave3LivePG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("NOTTHOTT_DSN"))
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG Wave 3 test")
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

	sqlMask := func(entityID int64) (int64, bool) {
		t.Helper()
		var m int64
		err := pool.QueryRow(ctx, `SELECT value_json::text::bigint FROM public.v_field_provenance WHERE kind='item' AND property='allowable_class' AND entity_id=$1 LIMIT 1`, strconv.FormatInt(entityID, 10)).Scan(&m)
		if err != nil {
			return 0, false
		}
		return m, true
	}
	sqlItemName := func(entityID int64) string {
		t.Helper()
		var nm string
		if err := pool.QueryRow(ctx, `SELECT value_json#>>'{}' FROM public.v_field_provenance WHERE kind='item' AND property='name' AND entity_id=$1 LIMIT 1`, strconv.FormatInt(entityID, 10)).Scan(&nm); err != nil {
			t.Fatalf("name lookup for %d: %v", entityID, err)
		}
		return nm
	}
	allowedList := func(r Response) []string {
		t.Helper()
		arr, ok := r.Fields["allowed_classes"].([]string)
		if !ok {
			t.Fatalf("Fields[allowed_classes] type %T (%v), want []string", r.Fields["allowed_classes"], r.Fields["allowed_classes"])
		}
		return arr
	}

	// --- Spell attribute accuracy against PG v_field_provenance ---
	spellField := func(spellID int64, prop string) (int64, bool) {
		t.Helper()
		var v int64
		err := pool.QueryRow(ctx, `SELECT value_json::text::bigint FROM public.v_field_provenance WHERE kind='spell' AND property=$1 AND entity_id=$2 LIMIT 1`, prop, strconv.FormatInt(spellID, 10)).Scan(&v)
		if err != nil {
			return 0, false
		}
		return v, true
	}

	t.Run("spell_116_held_attributes_match_SQL", func(t *testing.T) {
		type sc struct {
			q      string
			mainIn string
			props  []string
		}
		for _, c := range []sc{
			{"What is Frostbolt's cast time?", "Cast time: 1.5 sec", []string{"cast_time_ms"}},
			{"What is the cast time of Frostbolt?", "Cast time: 1.5 sec (1500 ms)", []string{"cast_time_ms"}},
			{"What is the range of Frostbolt?", "Range: 0–30 yd", []string{"range_min_yards", "range_max_yards"}},
			{"What is the cooldown of Frostbolt?", "Cooldown: none", []string{"cooldown_ms"}},
			{"How long does Frostbolt last?", "Duration: 5 sec (5000 ms)", []string{"duration_ms"}},
			{"What is Frostbolt's GCD?", "1.5 sec", []string{"gcd_ms"}},
			{"What is the GCD of Frostbolt?", "1.5 sec", []string{"gcd_ms"}},
		} {
			r := Ask(ctx, store, c.q, nil)
			m, b := Headline(r)
			if r.Intent != "spell.attr" || r.Status != "answered" || r.Reason != "" {
				t.Fatalf("%q: got intent=%s status=%s reason=%q", c.q, r.Intent, r.Status, r.Reason)
			}
			if r.Entity == nil || r.Entity.Kind != "spell" || r.Entity.ID != 116 {
				t.Errorf("%q: entity = %+v, want spell 116", c.q, r.Entity)
			}
			if !strings.Contains(m, c.mainIn) || strings.Contains(m, "$") {
				t.Errorf("%q: main %q missing %q or has $", c.q, m, c.mainIn)
			}
			if b == "" || !strings.Contains(strings.ToLower(b), "client") {
				t.Errorf("%q: body missing client source: %q", c.q, b)
			}
			for _, p := range c.props {
				want, ok := spellField(116, p)
				if !ok {
					t.Fatalf("SQL missing %s on spell 116", p)
				}
				got, ok := exInt64(r.Fields[p])
				if !ok || got != want {
					t.Errorf("%q Fields[%s]: got %v want SQL %d", c.q, p, r.Fields[p], want)
				}
			}
		}
	})

	t.Run("spell_205_cast_time_1800ms_1.8sec", func(t *testing.T) {
		wantMs, ok := spellField(205, "cast_time_ms")
		if !ok || wantMs != 1800 {
			t.Fatalf("spell 205 cast_time_ms SQL = %d ok=%v, want 1800", wantMs, ok)
		}
		r := Ask(ctx, store, "What is Frostbolt rank 2's cast time?", nil)
		m, _ := Headline(r)
		if r.Status != "answered" || r.Entity == nil || r.Entity.ID != 205 || !strings.Contains(m, "1.8 sec") || !strings.Contains(m, "Rank 2") {
			t.Fatalf("rank 2 cast time: status=%s entity=%+v main=%q", r.Status, r.Entity, m)
		}
	})

	t.Run("item_class_lists_match_SQL_and_DecodeClassMask", func(t *testing.T) {
		for _, id := range []int64{7508, 209047, 10001, 16400} {
			mask, ok := sqlMask(id)
			if !ok {
				t.Fatalf("SQL missing allowable_class for item %d", id)
			}
			name := sqlItemName(id)
			wantClasses := recipes.DecodeClassMask(uint32(int32(mask)), wave3ForeverClassesByID)

			for _, tmpl := range []string{"Which classes can use %s?", "What classes can use %s?", "Which classes can equip %s?", "What classes can equip %s?"} {
				q := sprintfClassQuery(tmpl, name)
				r := Ask(ctx, store, q, nil)
				m, b := Headline(r)
				if r.Status != "answered" || r.Intent != "item.class_mask" || r.Entity == nil || r.Entity.ID != id {
					t.Fatalf("%q: status=%s intent=%s entity=%+v reason=%s", q, r.Status, r.Intent, r.Entity, r.Reason)
				}
				if gotM := exInt64OrZero(r.Fields["allowable_class"]); gotM != mask {
					t.Errorf("%q: Fields allowable_class=%d want SQL %d", q, gotM, mask)
				}
				gotArr := allowedList(r)
				if strings.Join(gotArr, "|") != strings.Join(wantClasses, "|") {
					t.Errorf("%q: allowed_classes %v want DecodeClassMask %v", q, gotArr, wantClasses)
				}
				if strings.Contains(m, "[") && strings.Contains(m, "]") || strings.Contains(m, "{") {
					t.Errorf("%q: main contains raw array/JSON: %q", q, m)
				}
				if mask == -1 {
					if !strings.Contains(m, "No explicit class restriction (client mask)") || !strings.Contains(b, "armor/skill proficiency rules are separate") {
						t.Errorf("-1 mask wording off: main=%q body=%q", m, b)
					}
				} else if !strings.Contains(m, strings.Join(wantClasses, ", ")) {
					t.Errorf("%q: main %q missing decoded classes %v", q, m, wantClasses)
				}
			}
		}
	})

	t.Run("can_class_use_yes_no_matches_bit_decision", func(t *testing.T) {
		for _, tc := range []struct {
			id      int64
			clsID   int
			clsName string
		}{
			{7508, 8, "Mage"}, {7508, 3, "Hunter"},
			{209047, 1, "Warrior"}, {209047, 8, "Mage"}, {209047, 3, "Hunter"},
			{10001, 9, "Warlock"}, {10001, 11, "Druid"},
			{16400, 8, "Mage"}, {16400, 3, "Hunter"},
		} {
			mask, ok := sqlMask(tc.id)
			if !ok {
				t.Fatalf("missing SQL mask for %d", tc.id)
			}
			name := sqlItemName(tc.id)
			wantAllow := mask == -1 || uint32(int32(mask))&(uint32(1)<<uint(tc.clsID-1)) != 0
			r := Ask(ctx, store, "Can a "+strings.ToLower(tc.clsName)+" use "+name+"?", nil)
			m, b := Headline(r)
			if r.Status != "answered" || r.Intent != "item.class_mask" || r.Entity == nil || r.Entity.ID != tc.id {
				t.Fatalf("id=%d cls=%s: status=%s intent=%s entity=%+v", tc.id, tc.clsName, r.Status, r.Intent, r.Entity)
			}
			gotAllow := r.Fields["mask_allows_class"] == true
			if gotAllow != wantAllow {
				t.Errorf("id=%d %s mask=%d: Fields mask_allows_class=%v want %v", tc.id, tc.clsName, mask, gotAllow, wantAllow)
			}
			if wantAllow && !strings.Contains(m, "Allowed by client class mask:") {
				t.Errorf("want allowed main, got %q", m)
			}
			if !wantAllow && (!strings.Contains(m, "Not allowed by client class mask: "+tc.clsName) || !strings.Contains(b, "Allowed classes on this mask:")) {
				t.Errorf("want blocked main naming class + body allowed list, got %q / %q", m, b)
			}
			gotArr := allowedList(r)
			wantClasses := recipes.DecodeClassMask(uint32(int32(mask)), wave3ForeverClassesByID)
			if strings.Join(gotArr, "|") != strings.Join(wantClasses, "|") {
				t.Errorf("can-use allowed_classes %v != DecodeClassMask %v", gotArr, wantClasses)
			}
		}
	})

	t.Run("real_bit6_item_excludes_death_knight", func(t *testing.T) {
		var id int64
		err := pool.QueryRow(ctx, `SELECT entity_id::bigint FROM public.v_field_provenance WHERE kind='item' AND property='allowable_class' AND value_json::text::bigint > 0 AND (value_json::text::bigint & 32) <> 0 LIMIT 1`).Scan(&id)
		if err != nil {
			t.Skipf("no bit-32 item in DB: %v", err)
		}
		name := sqlItemName(id)
		r := Ask(ctx, store, "Which classes can use "+name+"?", nil)
		m, _ := Headline(r)
		if strings.Contains(m, "Death Knight") {
			t.Errorf("bit 32 leaked a class into main: %q", m)
		}
		wantClasses := recipes.DecodeClassMask(uint32(int32(exInt64OrZero(r.Fields["allowable_class"]))), wave3ForeverClassesByID)
		if strings.Join(allowedList(r), "|") != strings.Join(wantClasses, "|") {
			t.Errorf("bit-32 item allowed_classes mismatch: %v vs %v", allowedList(r), wantClasses)
		}
	})

	t.Run("Beastmasters_Bindings_real_name_resolution_and_conflict_rule", func(t *testing.T) {
		rows, err := pool.Query(ctx, `SELECT a.entity_id::bigint, b.value_json::text::bigint FROM public.v_field_provenance a JOIN public.v_field_provenance b ON a.entity_id=b.entity_id AND a.kind=b.kind AND b.property='allowable_class' WHERE a.kind='item' AND a.property='name' AND lower(a.value_json#>>'{}')=lower('Beastmaster''s Bindings')`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		masks := map[int64]int64{}
		for rows.Next() {
			var id, m int64
			if err := rows.Scan(&id, &m); err != nil {
				t.Fatal(err)
			}
			masks[id] = m
		}
		r := Ask(ctx, store, "Which classes can use Beastmaster's Bindings?", nil)
		if len(masks) > 1 && masks[22011] != masks[226885] && r.Status != "ambiguous" {
			t.Fatalf("conflicting real masks %v expected ambiguous, got %s", masks, r.Status)
		}
		if r.Status == "ambiguous" && len(r.Candidates) < 2 {
			t.Errorf("ambiguous candidates missing: %+v", r.Candidates)
		}
	})

	t.Run("unsupported_class_missing_item_and_honest_not_found", func(t *testing.T) {
		r := Ask(ctx, store, "Can a death knight use Ley Orb?", nil)
		m, b := Headline(r)
		if r.Status != "clarify" || r.Reason != "unsupported_class_for_forever" || !strings.Contains(m, "Death Knight") || !strings.Contains(b, "not one of the 9 Forever") {
			t.Errorf("unsupported class result off: status=%s reason=%s main=%q body=%q", r.Status, r.Reason, m, b)
		}
		r2 := Ask(ctx, store, "Which classes can use Zzznotarealitem9999?", nil)
		if r2.Intent != "item.fact" || r2.Status != "not_found" || r2.Reason != "item_not_found" {
			t.Errorf("missing item: status=%s intent=%s reason=%s", r2.Status, r2.Intent, r2.Reason)
		}
	})

	t.Run("live_spell_missing_cast_time_still_partial_fallback", func(t *testing.T) {
		// Find a real spell with an exact name that has NO cast_time_ms row in PG.
		nameRows, err := pool.Query(ctx, `SELECT entity_id, value_json#>>'{}' FROM public.v_field_provenance WHERE kind='spell' AND property='name'`)
		if err != nil {
			t.Fatal(err)
		}
		type nmID struct{ id, name string }
		var all []nmID
		counts := map[string]int{}
		for nameRows.Next() {
			var id, nm string
			if err := nameRows.Scan(&id, &nm); err != nil {
				nameRows.Close()
				t.Fatal(err)
			}
			all = append(all, nmID{id, nm})
			counts[nm]++
		}
		nameRows.Close()
		hasCast := map[string]bool{}
		cRows, err := pool.Query(ctx, `SELECT entity_id FROM public.v_field_provenance WHERE kind='spell' AND property='cast_time_ms'`)
		if err != nil {
			t.Fatal(err)
		}
		for cRows.Next() {
			var id string
			if err := cRows.Scan(&id); err == nil {
				hasCast[id] = true
			}
		}
		cRows.Close()
		name := ""
		for _, e := range all {
			if counts[e.name] == 1 && !hasCast[e.id] {
				name = e.name
				break
			}
		}
		if name == "" {
			t.Skip("no unique spell name lacking cast_time_ms found")
		}
		r := Ask(ctx, store, "What is the cast time of "+name+"?", nil)
		if r.Status != "partial" || r.Reason != "spell_cast_time_not_held" {
			t.Errorf("spell %q without cast_time_ms should fall back partial, got status=%s reason=%s", name, r.Status, r.Reason)
		}
	})

	t.Run("level_variant_chain_live", func(t *testing.T) {
		rw := Ask(ctx, store, "How many levels is Westfall?", nil)
		mw, _ := Headline(rw)
		if rw.Intent != "zone.level" || rw.Status != "answered" || mw != "Westfall: levels 9–18" {
			t.Errorf("Westfall levels: intent=%s status=%s main=%q", rw.Intent, rw.Status, mw)
		}
		rd := Ask(ctx, store, "How many levels is Deadmines?", nil)
		md, _ := Headline(rd)
		if rd.Intent != "dungeon.level" || rd.Status != "answered" || !strings.Contains(md, "Deadmines") || !strings.Contains(md, "17") {
			t.Errorf("Deadmines levels: intent=%s status=%s main=%q", rd.Intent, rd.Status, md)
		}
	})
}

func sprintfClassQuery(tmpl, name string) string {
	return strings.Replace(tmpl, "%s", name, 1)
}
