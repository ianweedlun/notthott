package askengine

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TestAskWave2LivePG verifies Wave 2 friend prompts against real PostgreSQL
// statement data. Skips cleanly when NOTTHOTT_DSN is unset or unreachable (bare
// CI runner). All queries are read-only (engine SELECTs only; caller sets
// PGOPTIONS='-c default_transaction_read_only=on').
func TestAskWave2LivePG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("NOTTHOTT_DSN"))
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG Wave 2 test")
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
	ctx, cancelRun := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancelRun()
	store := NewOracle2Store(pool)

	type lcase struct {
		q        string
		intent   string
		status   string
		reason   string
		entKind  string
		entID    int64
		cand0ID  int64
		field    string
		fieldVal string
		mainHas  []string
	}
	cases := []lcase{
		{"What do I get from Jitters' Growling Gut?", "quest.rewards", "answered", "", "quest", 5, 0, "rep_count", "5", []string{"Jitters' Growling Gut"}},
		{"Frostbolt", "spell.fact", "ambiguous", "", "", 0, 116, "", "", []string{"Frostbolt", "Rank 1", "25 Mana"}},
		{`Show me "Frostbolt"`, "spell.fact", "ambiguous", "", "", 0, 116, "", "", []string{"Frostbolt", "Rank 1"}},
		{"Info on Marshal McBride", "npc.fact", "", "", "npc", 197, 0, "name", "Marshal McBride", nil},
		{"Details about Westfall", "zone.level", "answered", "", "zone", 40, 0, "min_level", "9", []string{"Westfall: levels 9–18"}},
		{"What is Frostbolt's cast time?", "spell.attr", "answered", "", "spell", 116, 0, "cast_time_ms", "1500", []string{"Frostbolt", "Rank 1", "Cast time: 1.5 sec"}},
		{"What is the cast time of Frostbolt?", "spell.attr", "answered", "", "spell", 116, 0, "cast_time_ms", "1500", []string{"Frostbolt", "Rank 1", "1.5 sec"}},
		{"What is the range of Frostbolt?", "spell.attr", "answered", "", "spell", 116, 0, "range_max_yards", "30", []string{"Frostbolt", "Range: 0–30 yd"}},
		{"What is the cooldown of Frostbolt?", "spell.attr", "answered", "", "spell", 116, 0, "cooldown_ms", "0", []string{"Frostbolt", "Cooldown: none"}},
		{"How long does Frostbolt last?", "spell.attr", "answered", "", "spell", 116, 0, "duration_ms", "5000", []string{"Frostbolt", "Duration: 5 sec"}},
		{"Rank 2 Frostbolt", "spell.fact", "answered", "", "spell", 205, 0, "subtext", "Rank 2", []string{"Frostbolt", "Rank 2", "35 Mana"}},
		{"Frostbolt rank 2", "spell.fact", "answered", "", "spell", 205, 0, "name", "Frostbolt", nil},
		{"What rewards does quest 5 give?", "quest.rewards", "answered", "", "quest", 5, 0, "rep_count", "5", nil},
		{"What rewards do I get from quest 8906?", "quest.rewards", "answered", "", "quest", 8906, 0, "money_text", "Turn-in cost: 20 gold (200,000 copper)", nil},
		{"What do I get for completing quest 12?", "quest.rewards", "answered", "", "quest", 12, 0, "", "", nil},
		{"How much does An Earnest Proposition cost?", "quest.money", "answered", "", "", 0, 0, "money_text", "Turn-in cost: 20 gold (200,000 copper)", []string{"Turn-in cost: 20 gold (200,000 copper)"}},
		{"How much gold do I need for quest 8906?", "quest.money", "answered", "", "quest", 8906, 0, "money_text", "Turn-in cost: 20 gold (200,000 copper)", []string{"Turn-in cost: 20 gold (200,000 copper)"}},
		{"What does turn-in for 8906 cost?", "quest.money", "answered", "", "quest", 8906, 0, "money_text", "Turn-in cost: 20 gold (200,000 copper)", []string{"Turn-in cost: 20 gold (200,000 copper)"}},
		{"Level range for The Barrens", "zone.level", "answered", "", "zone", 17, 0, "min_level", "10", []string{"The Barrens", "10–33"}},
		{"What level are the Deadmines?", "dungeon.level", "answered", "", "dungeon", 36, 0, "min_level", "17", nil},
		{"What level is Senir Whitebeard?", "npc.fact", "answered", "", "npc", 1252, 0, "level", "8-12", []string{"Senir Whitebeard", "8-12"}},
		{"What level is Marshal McBride?", "npc.fact", "answered", "", "npc", 197, 0, "level", "20", []string{"20"}},
		{"Who do I turn in quest 5 to?", "quest.turn_in", "answered", "", "quest", 5, 0, "", "", []string{"Turn in to Chef Grual (#272)"}},
		{"Where do I turn in Jitters' Growling Gut?", "quest.turn_in", "answered", "", "quest", 5, 0, "", "", []string{"Turn in to Chef Grual (#272)"}},
		{"Chain for quest 12", "chain", "answered", "", "quest", 12, 0, "", "", []string{"Quest chain"}},
		{"Next quest after Jitters' Growling Gut?", "chain", "answered", "", "quest", 5, 0, "", "", []string{"Jitters' Growling Gut"}},
		{"Show me quests in Westfall", "area", "answered", "", "", 0, 0, "", "", []string{"35 quests in Westfall"}},
		{"Where are quests for Westfall?", "area", "answered", "", "", 0, 0, "", "", []string{"35 quests in Westfall"}},
		{"Quests in Westfall", "area", "answered", "", "", 0, 0, "", "", []string{"35 quests in Westfall"}},
		{"Where can I find Mankrik?", "map_locate", "answered", "", "npc", 3432, 0, "", "", nil},
		{"Where do I find Mankrik's wife?", "map_locate", "not_found", "place_not_found", "", 0, 0, "", "", nil},
		// Negative / CSV-pinned controls.
		{"mana cost of Frostbolt", "spell.fact", "ambiguous", "", "", 0, 116, "", "", nil},
		{"level range for Uldaman", "dungeon.level", "answered", "", "dungeon", 70, 0, "max_players", "5", nil},
		{"what level is NPC Jitters?", "npc.fact", "answered", "", "npc", 288, 0, "level", "25", nil},
		{"who gives quest 5?", "quest.givers", "answered", "", "quest", 5, 0, "giver_total", "1", []string{"Pick up Jitters' Growling Gut from Jitters (#288)"}},
		{"How do I get Sun Shades?", "item.fact", "not_found", "item_not_found", "", 0, 0, "", "", nil},
	}
	for _, c := range cases {
		c := c
		t.Run(strings.NewReplacer(" ", "_", "'", "", "?", "").Replace(c.q), func(t *testing.T) {
			r := Ask(ctx, store, c.q, nil)
			if r.Intent != c.intent || (c.status != "" && r.Status != c.status) {
				t.Errorf("got status=%s intent=%s reason=%s, want status=%s intent=%s", r.Status, r.Intent, r.Reason, c.status, c.intent)
			}
			if c.reason != "" && r.Reason != c.reason {
				t.Errorf("reason: want %q got %q", c.reason, r.Reason)
			}
			if c.entID != 0 && (r.Entity == nil || r.Entity.ID != c.entID || (c.entKind != "" && r.Entity.Kind != c.entKind)) {
				t.Errorf("entity: want %s %d, got %+v", c.entKind, c.entID, r.Entity)
			}
			if c.cand0ID != 0 && (len(r.Candidates) == 0 || r.Candidates[0].ID != c.cand0ID) {
				t.Errorf("candidates[0] want id %d, got %+v", c.cand0ID, r.Candidates)
			}
			if c.field != "" && fmt.Sprint(r.Fields[c.field]) != c.fieldVal {
				t.Errorf("Fields[%s]: want %q got %v", c.field, c.fieldVal, r.Fields[c.field])
			}
			m, b := Headline(r)
			if strings.Contains(m, "$") {
				t.Errorf("Headline main contains $: %q", m)
			}
			for _, sub := range c.mainHas {
				if !strings.Contains(m, sub) {
					t.Errorf("main %q missing %q", m, sub)
				}
			}
			switch c.q {
			case "What is Frostbolt's cast time?", "What is the cast time of Frostbolt?", "What is the range of Frostbolt?", "What is the cooldown of Frostbolt?", "How long does Frostbolt last?":
				if r.Reason != "" || strings.Contains(b, "not recorded") {
					t.Errorf("held spell attr still reported unheld: reason=%q body=%q", r.Reason, b)
				}
			case "What do I get from Jitters' Growling Gut?", "What rewards does quest 5 give?":
				if r.Fields["fixed_count"] != 0 || r.Fields["choice_count"] != 0 {
					t.Errorf("quest 5 item reward count should be 0, got %+v", r.Fields)
				}
				if !strings.Contains(b, "No item rewards are recorded") {
					t.Errorf("honest no-item-reward note missing: %q", b)
				}
			case "What rewards do I get from quest 8906?":
				found := false
				for _, row := range r.View.Rows {
					if row["name"] == "Beastmaster's Bindings" && row["href"] == "/items/22011" {
						found = true
						if row["count"] != nil {
							t.Errorf("count:null should be nil, got %v", row["count"])
						}
					}
				}
				if !found {
					t.Errorf("Beastmaster's Bindings /items/22011 row missing: %+v", r.View.Rows)
				}
			case "Frostbolt rank 2":
				rec, err := store.GetRecord(ctx, "spell", 205)
				if err != nil || rec == nil {
					t.Fatalf("spell 205 lookup: %v", err)
				}
				if r.Fields["description"] != rec.Fields["description"] {
					t.Errorf("Fields[description] not raw/unmodified")
				}
			case "Show me quests in Westfall", "Where are quests for Westfall?", "Quests in Westfall":
				if r.View == nil || r.View.Zone == nil || r.View.Zone.ID != 40 || r.View.TotalMatch == nil || *r.View.TotalMatch != 35 {
					t.Errorf("Westfall area oracle failed: view=%+v", r.View)
				}
			case "Where do I turn in Jitters' Growling Gut?":
				if _, hasG := r.Fields["givers"]; hasG {
					t.Errorf("turn-in Fields includes givers")
				}
			case "Where do I find Mankrik's wife?":
				if r.Reason == "item_not_found" || (r.Entity != nil && r.Entity.ID == 3432) {
					t.Errorf("Mankrik's wife returned wrong-entity/wrong-kind result: %+v", r)
				}
			}
			if c.q == "Who do I turn in quest 5 to?" {
				if _, hasG := r.Fields["givers"]; hasG {
					t.Errorf("turn-in Fields includes givers: %+v", r.Fields)
				}
			}
			if c.q == "Where can I find Mankrik?" && (r.Reason == "item_not_found") {
				t.Errorf("Mankrik locate returned item_not_found")
			}
		})
	}

	// Chain for Westfall must stay on chain intent (never item.fact item_not_found),
	// and prereqs for quest 135 keeps frozen quest.fact intent (with CSV session setup).
	rw := Ask(ctx, store, "Chain for Westfall", nil)
	if rw.Intent != "chain" || rw.Reason == "item_not_found" || rw.Intent == "item.fact" {
		t.Errorf("Chain for Westfall intent=%s reason=%s, want chain intent and no item_not_found", rw.Intent, rw.Reason)
	}
	rp := Ask(ctx, store, "prereqs for quest 135", &SessionState{Version: 1})
	if rp.Intent != "quest.fact" || (rp.Entity != nil && rp.Entity.ID != 135) {
		t.Errorf("prereqs for quest 135 changed: intent=%s entity=%+v", rp.Intent, rp.Entity)
	}
	rc := Ask(ctx, store, "chain for quest 135", &SessionState{Version: 1})
	if rc.Intent != "quest.fact" {
		t.Errorf("frozen chain for quest 135 intent changed: %s", rc.Intent)
	}
}
