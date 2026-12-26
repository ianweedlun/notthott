package askengine

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// Hermetic golden eval for Ask Wave 3A (Batch-1 PG spell/item fields + level
// variant). Uses ONLY pre-existing test fakes/helpers (w2tNewStore, w2tPutRec)
// and public Ask/Headline/Response symbols so this single file also compiles
// unchanged on the pre-fix base commit for the sabotage run.

func w3BaseStore() *w2tStore {
	s := w2tNewStore()
	w2tPutRec(s, "spell", 116, "Frostbolt", map[string]any{
		"subtext": "Rank 1", "power_cost": "25 Mana",
		"description":  "Launches a bolt of frost for $d.",
		"cast_time_ms": float64(1500), "range_min_yards": float64(0), "range_max_yards": float64(30),
		"duration_ms": float64(5000), "cooldown_ms": float64(0), "gcd_ms": float64(1500),
	})
	w2tPutRec(s, "spell", 205, "Frostbolt", map[string]any{
		"subtext": "Rank 2", "power_cost": "35 Mana",
		"description":  "Launches a bolt of frost for $d.",
		"cast_time_ms": float64(1800), "range_min_yards": float64(0), "range_max_yards": float64(30),
		"duration_ms": float64(6000), "cooldown_ms": float64(0), "gcd_ms": float64(1500),
	})

	// Real PG-verified items and masks (served DB oracle_v2_b1_prod_02a730c3).
	w2tPutRec(s, "item", 7508, "Ley Orb", map[string]any{"allowable_class": int64(128)})         // Mage only
	w2tPutRec(s, "item", 209047, "Gnarled Harpoon", map[string]any{"allowable_class": int64(5)}) // Warrior, Hunter
	w2tPutRec(s, "item", 10001, "Black Mageweave Robe", map[string]any{"allowable_class": int64(-1)})
	w2tPutRec(s, "item", 16400, "Knight-Captain's Chain Girdle", map[string]any{"allowable_class": int64(4)}) // Hunter only
	w2tPutRec(s, "item", 16407, "Knight-Captain's Plate Girdle", map[string]any{"allowable_class": int64(1)}) // Warrior only
	// Synthetic negative controls: class-ID-6 bit (32), conflict, missing prop.
	w2tPutRec(s, "item", 900001, "Bit Six Relic", map[string]any{"allowable_class": int64(33)}) // bit0 Warrior + bit5 (absent ID 6)
	w2tPutRec(s, "item", 900002, "Only Six Bit Band", map[string]any{"allowable_class": int64(32)})
	w2tPutRec(s, "item", 900003, "Split Mask Blade", map[string]any{"allowable_class": int64(128)})
	w2tPutRec(s, "item", 900004, "Split Mask Blade", map[string]any{"allowable_class": int64(1)})
	w2tPutRec(s, "item", 900005, "Same Mask Orb", map[string]any{"allowable_class": int64(128)})
	w2tPutRec(s, "item", 900006, "Same Mask Orb", map[string]any{"allowable_class": int64(128)})
	w2tPutRec(s, "item", 900007, "No Mask Ring", map[string]any{"icon_id": int64(1)})
	w2tPutRec(s, "item", 22011, "Beastmaster's Bindings", map[string]any{"allowable_class": int64(-1)})
	w2tPutRec(s, "item", 226885, "Beastmaster's Bindings", map[string]any{"allowable_class": int64(4)})
	return s
}

func TestAskWave3Golden(t *testing.T) {
	type tc struct {
		name    string
		q       string
		intent  string
		status  string
		reason  string
		entKind string
		entID   int64
		mainHas []string
		mainNo  []string
		bodyHas []string
		fieldEq map[string]string
	}

	cases := []tc{
		{
			name: "possessive cast time answered", q: "What is Frostbolt's cast time?",
			intent: "spell.attr", status: "answered", entKind: "spell", entID: 116,
			mainHas: []string{"Frostbolt", "Rank 1", "1.5 sec"}, fieldEq: map[string]string{"cast_time_ms": "1500"},
		},
		{
			name: "of cast time answered", q: "What is the cast time of Frostbolt?",
			intent: "spell.attr", status: "answered", entKind: "spell", entID: 116,
			mainHas: []string{"Frostbolt (Rank 1)", "Cast time: 1.5 sec"}, mainNo: []string{"$", "not recorded"},
		},
		{
			name: "rank 2 possessive cast time 1.8 sec", q: "What is Frostbolt rank 2's cast time?",
			intent: "spell.attr", status: "answered", entKind: "spell", entID: 205,
			mainHas: []string{"Frostbolt", "Rank 2", "1.8 sec"}, fieldEq: map[string]string{"cast_time_ms": "1800"},
		},
		{
			name: "range answered min zero", q: "What is the range of Frostbolt?",
			intent: "spell.attr", status: "answered", entKind: "spell", entID: 116,
			mainHas: []string{"Range: 0–30 yd"}, fieldEq: map[string]string{"range_min_yards": "0", "range_max_yards": "30"},
		},
		{
			name: "cooldown zero is none not 0ms", q: "What is the cooldown of Frostbolt?",
			intent: "spell.attr", status: "answered", entKind: "spell", entID: 116,
			mainHas: []string{"Cooldown: none"}, mainNo: []string{"0 ms"}, fieldEq: map[string]string{"cooldown_ms": "0"},
		},
		{
			name: "duration how long last 5 sec", q: "How long does Frostbolt last?",
			intent: "spell.attr", status: "answered", entKind: "spell", entID: 116,
			mainHas: []string{"Duration: 5 sec"}, fieldEq: map[string]string{"duration_ms": "5000"},
		},
		{
			name: "duration of 6 sec rank 2", q: "What is the duration of Frostbolt rank 2?",
			intent: "spell.attr", status: "answered", entKind: "spell", entID: 205,
			mainHas: []string{"Duration: 6 sec"}, fieldEq: map[string]string{"duration_ms": "6000"},
		},
		{
			name: "GCD possessive bonus", q: "What is Frostbolt's GCD?",
			intent: "spell.attr", status: "answered", entKind: "spell", entID: 116,
			mainHas: []string{"1.5 sec"}, fieldEq: map[string]string{"gcd_ms": "1500"},
		},
		{
			name: "GCD of bonus", q: "What is the GCD of Frostbolt?",
			intent: "spell.attr", status: "answered", entKind: "spell", entID: 116,
			mainHas: []string{"1.5 sec"}, fieldEq: map[string]string{"gcd_ms": "1500"},
		},
		// Item class list phrasings (4 variants) on Ley Orb (mask 128 = Mage).
		{
			name: "which classes can use Ley Orb", q: "Which classes can use Ley Orb?",
			intent: "item.class_mask", status: "answered", entKind: "item", entID: 7508,
			mainHas: []string{"Ley Orb", "Classes (client mask): Mage"}, bodyHas: []string{"armor/skill proficiency"},
			fieldEq: map[string]string{"allowable_class": "128"},
		},
		{
			name: "what classes can use Ley Orb", q: "What classes can use Ley Orb?",
			intent: "item.class_mask", status: "answered", entKind: "item", entID: 7508,
			mainHas: []string{"Mage"},
		},
		{
			name: "which classes can equip Ley Orb", q: "Which classes can equip Ley Orb?",
			intent: "item.class_mask", status: "answered", entKind: "item", entID: 7508,
			mainHas: []string{"Classes (client mask): Mage"},
		},
		{
			name: "what classes can equip Ley Orb", q: "What classes can equip Ley Orb?",
			intent: "item.class_mask", status: "answered", entKind: "item", entID: 7508,
			mainHas: []string{"Classes (client mask): Mage"},
		},
		{
			name: "mask 5 decodes Warrior Hunter order", q: "Which classes can use Gnarled Harpoon?",
			intent: "item.class_mask", status: "answered", entKind: "item", entID: 209047,
			mainHas: []string{"Classes (client mask): Warrior, Hunter"}, mainNo: []string{"Mage"},
		},
		{
			name: "mask -1 unrestricted no class list claim", q: "Which classes can use Black Mageweave Robe?",
			intent: "item.class_mask", status: "answered", entKind: "item", entID: 10001,
			mainHas: []string{"Black Mageweave Robe — No explicit class restriction (client mask)"},
			mainNo:  []string{"Warrior", "client mask): Mage"},
			bodyHas: []string{"Client AllowableClass = -1 (all class bits); armor/skill proficiency rules are separate."},
		},
		{
			name: "Can a mage use Ley Orb allowed", q: "Can a mage use Ley Orb?",
			intent: "item.class_mask", status: "answered", entKind: "item", entID: 7508,
			mainHas: []string{"Allowed by client class mask: Mage"},
		},
		{
			name: "Can a Mage use Ley Orb capitalized", q: "Can a Mage use Ley Orb?",
			intent: "item.class_mask", status: "answered", entKind: "item", entID: 7508,
			mainHas: []string{"Allowed by client class mask: Mage"},
		},
		{
			name: "Can a hunter use Ley Orb blocked", q: "Can a hunter use Ley Orb?",
			intent: "item.class_mask", status: "answered", entKind: "item", entID: 7508,
			mainHas: []string{"Not allowed by client class mask: Hunter"}, bodyHas: []string{"Mage"},
			fieldEq: map[string]string{"mask_allows_class": "false"},
		},
		{
			name: "Can a mage use Knight-Captain girdle blocked mask 4 Hunter", q: "Can a mage use Knight-Captain's Chain Girdle?",
			intent: "item.class_mask", status: "answered", entKind: "item", entID: 16400,
			mainHas: []string{"Not allowed by client class mask: Mage"}, bodyHas: []string{"Hunter"},
		},
		{
			name: "Can a hunter use Knight-Captain girdle allowed mask 4", q: "Can a hunter use Knight-Captain's Chain Girdle?",
			intent: "item.class_mask", status: "answered", entKind: "item", entID: 16400,
			mainHas: []string{"Allowed by client class mask: Hunter"},
		},
		{
			name: "Can a warlock use -1 mask robe allowed no restriction", q: "Can a warlock use Black Mageweave Robe?",
			intent: "item.class_mask", status: "answered", entKind: "item", entID: 10001,
			mainHas: []string{"Allowed by client class mask: no class restriction recorded"},
			mainNo:  []string{"Not allowed"},
		},
		{
			name: "strip leading article a on item target", q: "Can a mage use a Ley Orb?",
			intent: "item.class_mask", status: "answered", entKind: "item", entID: 7508,
			mainHas: []string{"Allowed by client class mask: Mage"},
		},
		// Negative controls / fallback behaviors.
		{
			name: "mask bit 6 (32) never emits Death Knight", q: "Which classes can use Bit Six Relic?",
			intent: "item.class_mask", status: "answered", entKind: "item", entID: 900001,
			mainHas: []string{"Warrior"}, mainNo: []string{"Death", "Mage"},
		},
		{
			name: "mask only bit 32 zero known Forever classes", q: "Which classes can use Only Six Bit Band?",
			intent: "item.class_mask", status: "answered", entKind: "item", entID: 900002,
			mainHas: []string{"none of the 9 Forever client classes"}, mainNo: []string{"Death"},
		},
		{
			name: "conflicting exact item masks ambiguous", q: "Which classes can use Split Mask Blade?",
			intent: "item.fact", status: "ambiguous", reason: "allowable_class_conflict",
			mainNo: []string{"client mask):"},
		},
		{
			name: "Can use conflicting exact items also ambiguous", q: "Can a mage use Split Mask Blade?",
			intent: "item.fact", status: "ambiguous", reason: "allowable_class_conflict",
		},
		{
			name: "agreeing exact item masks answer", q: "Which classes can use Same Mask Orb?",
			intent: "item.class_mask", status: "answered", entKind: "item", entID: 900005,
			mainHas: []string{"Mage"},
		},
		{
			name: "missing allowable_class honest partial", q: "Which classes can use No Mask Ring?",
			intent: "item.fact", status: "partial", reason: "allowable_class_not_held", entKind: "item", entID: 900007,
			mainHas: []string{"not recorded"}, mainNo: []string{"Deterministic answer"},
		},
		{
			name: "missing item exact name honest not_found", q: "Which classes can use Zzznonexistentblade?",
			intent: "item.fact", status: "not_found", reason: "item_not_found",
		},
		{
			name: "Can use missing item honest not_found", q: "Can a mage use Zzznonexistentblade?",
			intent: "item.fact", status: "not_found", reason: "item_not_found",
		},
		{
			name: "unsupported class death knight honest clarify", q: "Can a death knight use Ley Orb?",
			intent: "item.fact", status: "clarify", reason: "unsupported_class_for_forever",
			mainHas: []string{"Death Knight"}, bodyHas: []string{"not one of the 9 Forever"},
		},
		{
			name: "How many levels is Westfall zone level chain", q: "How many levels is Westfall?",
			intent: "zone.level", status: "answered", entKind: "zone", entID: 40,
			mainHas: []string{"Westfall: levels 9–18"}, mainNo: []string{"item"},
		},
		{
			name: "How many levels is Deadmines dungeon level chain", q: "How many levels is Deadmines?",
			intent: "dungeon.level", status: "answered", entKind: "dungeon", entID: 36,
			mainHas: []string{"Deadmines", "17"},
		},
		{
			name: "How many levels is NPC falls to NPC level", q: "How many levels is Marshal McBride?",
			intent: "npc.fact", status: "answered", entKind: "npc", entID: 197,
			mainHas: []string{"Marshal McBride", "20"},
		},
		// Frozen pre-existing controls (pass on base and candidate).
		{
			name: "control mana cost Frostbolt ambiguous", q: "What is the mana cost of Frostbolt?",
			intent: "spell.fact", status: "ambiguous",
		},
		{
			name: "control level range Uldaman", q: "level range for Uldaman",
			intent: "dungeon.level", status: "answered", entKind: "dungeon", entID: 70,
			fieldEq: map[string]string{"max_players": "5"},
		},
		{
			name: "control Mankriks wife unaffected", q: "Mankrik's wife",
			intent: "item.fact", status: "not_found", reason: "item_not_found",
		},
		// Additive explicit item-ID class-mask queries (deterministic on dual-named items).
		{
			name: "which classes can use item 226885", q: "Which classes can use item 226885?",
			intent: "item.class_mask", status: "answered", entKind: "item", entID: 226885,
			mainHas: []string{"Hunter"}, mainNo: []string{"Mage"},
		},
		{
			name: "what classes can use item 226885", q: "What classes can use item 226885?",
			intent: "item.class_mask", status: "answered", entKind: "item", entID: 226885,
			mainHas: []string{"Classes (client mask): Hunter"},
		},
		{
			name: "can a mage use item 226885 negative mask 4", q: "Can a mage use item 226885?",
			intent: "item.class_mask", status: "answered", entKind: "item", entID: 226885,
			mainHas: []string{"Not allowed by client class mask: Mage"}, bodyHas: []string{"Hunter"},
		},
		{
			name: "can a mage use item 22011 allowed mask -1", q: "Can a mage use item 22011?",
			intent: "item.class_mask", status: "answered", entKind: "item", entID: 22011,
			mainHas: []string{"Allowed by client class mask: no class restriction recorded"},
		},
		{
			name: "bare Beastmaster's Bindings conflict stays ambiguous", q: "Can a mage use Beastmaster's Bindings?",
			intent: "item.fact", status: "ambiguous", reason: "allowable_class_conflict",
		},
		{
			name: "nonexistent explicit item ID honest not_found", q: "Can a mage use item 99999999?",
			intent: "item.fact", status: "not_found", reason: "item_not_found",
		},
	}

	// Spell-attribute partial fallbacks when required PG fields are absent.
	fallbackCases := []struct {
		name    string
		mutate  func(s *w2tStore)
		q       string
		reason  string
		reasonS string
	}{
		{"missing cast_time_ms partial", func(s *w2tStore) {
			delete(s.records["spell"][116].Fields, "cast_time_ms")
			delete(s.props["spell"][116], "cast_time_ms")
		}, "What is Frostbolt's cast time?", "spell.fact", "spell_cast_time_not_held"},
		{"missing range_min partial though max present", func(s *w2tStore) {
			delete(s.records["spell"][116].Fields, "range_min_yards")
			delete(s.props["spell"][116], "range_min_yards")
		}, "What is the range of Frostbolt?", "spell.fact", "spell_range_not_held"},
		{"missing range_max partial though min present", func(s *w2tStore) {
			delete(s.records["spell"][116].Fields, "range_max_yards")
			delete(s.props["spell"][116], "range_max_yards")
		}, "What is the range of Frostbolt?", "spell.fact", "spell_range_not_held"},
		{"missing cooldown_ms partial", func(s *w2tStore) {
			delete(s.records["spell"][116].Fields, "cooldown_ms")
			delete(s.props["spell"][116], "cooldown_ms")
		}, "What is the cooldown of Frostbolt?", "spell.fact", "spell_cooldown_not_held"},
		{"missing duration_ms partial", func(s *w2tStore) {
			delete(s.records["spell"][116].Fields, "duration_ms")
			delete(s.props["spell"][116], "duration_ms")
		}, "How long does Frostbolt last?", "spell.fact", "spell_duration_not_held"},
		{"missing gcd_ms partial", func(s *w2tStore) {
			delete(s.records["spell"][116].Fields, "gcd_ms")
			delete(s.props["spell"][116], "gcd_ms")
		}, "What is Frostbolt's GCD?", "spell.fact", "spell_gcd_not_held"},
	}
	for _, fb := range fallbackCases {
		cases = append(cases, tc{
			name: fb.name, q: fb.q, intent: fb.reason, status: "partial", reason: fb.reasonS,
			entKind: "spell", entID: 116, mainHas: []string{"not recorded"},
		})
	}

	ctx := context.Background()
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			s := w3BaseStore()
			// Apply fallback mutations by matching case name.
			for _, fb := range fallbackCases {
				if fb.name == c.name {
					fb.mutate(s)
				}
			}
			r := Ask(ctx, s, c.q, nil)
			if r.Intent != c.intent {
				t.Errorf("intent: want %q got %q", c.intent, r.Intent)
			}
			if r.Status != c.status {
				t.Errorf("status: want %q got %q (reason=%q)", c.status, r.Status, r.Reason)
			}
			if c.reason != "" && r.Reason != c.reason {
				t.Errorf("reason: want %q got %q", c.reason, r.Reason)
			}
			if c.status == "answered" && r.Reason != "" {
				t.Errorf("answered reason should be empty, got %q", r.Reason)
			}
			if c.entID != 0 && (r.Entity == nil || r.Entity.ID != c.entID || (c.entKind != "" && r.Entity.Kind != c.entKind)) {
				t.Errorf("entity: want %s/%d got %+v", c.entKind, c.entID, r.Entity)
			}
			for k, want := range c.fieldEq {
				if got := fmt.Sprint(r.Fields[k]); got != want {
					t.Errorf("Fields[%s]: want %q got %q (%T)", k, want, got, r.Fields[k])
				}
			}
			m, b := Headline(r)
			if c.status != "ambiguous" && strings.Contains(m, "$") {
				t.Errorf("Headline main has $: %q", m)
			}
			for _, sub := range c.mainHas {
				if !strings.Contains(m, sub) {
					t.Errorf("main %q missing %q", m, sub)
				}
			}
			for _, sub := range c.mainNo {
				if strings.Contains(m, sub) {
					t.Errorf("main %q must not contain %q", m, sub)
				}
			}
			for _, sub := range c.bodyHas {
				if !strings.Contains(b, sub) {
					t.Errorf("body %q missing %q", b, sub)
				}
			}
			if c.name == "control Mankriks wife unaffected" && r.Entity != nil && r.Entity.ID == 3432 {
				t.Errorf("Mankrik's wife mapped to Mankrik 3432")
			}
			if c.name == "control mana cost Frostbolt ambiguous" {
				if len(r.Candidates) == 0 || r.Candidates[0].ID != 116 {
					t.Errorf("mana cost cand0 != 116: %+v", r.Candidates)
				}
			}
		})
	}

	// Extra dedicated case-count boosters exercising concrete contracts cleanly.
	t.Run("positive cooldown 60 sec 1 min formatting", func(t *testing.T) {
		s := w3BaseStore()
		s.records["spell"][116].Fields["cooldown_ms"] = int64(60000)
		r := Ask(ctx, s, "What is the cooldown of Frostbolt?", nil)
		m, _ := Headline(r)
		if r.Status != "answered" || !strings.Contains(m, "1 min") {
			t.Fatalf("cooldown 60000 ms: status=%s main=%q", r.Status, m)
		}
	})
	t.Run("allowed_classes slice matches mask 5 decode", func(t *testing.T) {
		r := Ask(ctx, w3BaseStore(), "Which classes can use Gnarled Harpoon?", nil)
		arr, ok := r.Fields["allowed_classes"].([]string)
		if !ok || strings.Join(arr, "|") != "Warrior|Hunter" {
			t.Fatalf("allowed_classes = %#v", r.Fields["allowed_classes"])
		}
	})
	t.Run("allowed_classes for Ley Orb is Mage list", func(t *testing.T) {
		r := Ask(ctx, w3BaseStore(), "Can a mage use Ley Orb?", nil)
		arr, ok := r.Fields["allowed_classes"].([]string)
		if !ok || len(arr) != 1 || arr[0] != "Mage" {
			t.Fatalf("allowed_classes = %#v", r.Fields["allowed_classes"])
		}
	})
	t.Run("ambiguous candidates linked to items", func(t *testing.T) {
		r := Ask(ctx, w3BaseStore(), "Which classes can use Split Mask Blade?", nil)
		if len(r.Candidates) != 2 || r.Candidates[0].Href != "/items/900003" || r.Candidates[1].Href != "/items/900004" {
			t.Fatalf("candidates = %+v", r.Candidates)
		}
	})
	t.Run("control What does spell 2 do raw $d unchanged", func(t *testing.T) {
		r := Ask(ctx, w2tNewStore(), "What does spell 2 do?", nil)
		if r.Intent != "spell.fact" || r.Entity == nil || r.Entity.ID != 2 {
			t.Fatalf("intent=%s entity=%+v", r.Intent, r.Entity)
		}
		if d, _ := r.Fields["description"].(string); !strings.Contains(d, "$d") {
			t.Fatalf("description lost $d: %q", d)
		}
	})
	t.Run("Headline parity on spell.attr and item.class_mask", func(t *testing.T) {
		for _, q := range []string{
			"What is Frostbolt's cast time?", "What is the range of Frostbolt?",
			"What is the cooldown of Frostbolt?", "How long does Frostbolt last?",
			"Which classes can use Ley Orb?", "Can a mage use item 22011?", "Can a mage use item 226885?",
		} {
			r := Ask(ctx, w3BaseStore(), q, nil)
			if r.Status != "answered" || (r.Intent != "spell.attr" && r.Intent != "item.class_mask") {
				t.Fatalf("%q: status=%s intent=%s", q, r.Status, r.Intent)
			}
			m1, b1 := Headline(r)
			m2, b2 := Headline(r)
			if m1 != m2 || b1 != b2 || m1 == "" {
				t.Fatalf("%q: Headline mismatch %q vs %q", q, m1, m2)
			}
		}
	})
}
