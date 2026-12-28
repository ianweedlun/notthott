package askengine

import (
	"context"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ianweedlun/notthott/head/internal/gatekit"
)

// itemSourcesCoveragePatterns returns the two phrasings this card pins in
// itemSourcesPatterns: the explicit plural "what drops" form and "where can I
// get". The legacy "what drops?" optional-s pattern and the who-drops form are
// not coverage patterns; they stay covered by their own lines.
func itemSourcesCoveragePatterns() []*regexp.Regexp {
	var out []*regexp.Regexp
	for _, pat := range itemSourcesPatterns {
		s := pat.String()
		if strings.Contains(s, `what\s+drops\s`) || strings.Contains(s, `can\s+i\s+get\s`) {
			out = append(out, pat)
		}
	}
	return out
}

func TestItemSourcesCoveragePatternsHermetic(t *testing.T) {
	newPatterns := itemSourcesCoveragePatterns()
	if len(newPatterns) != 2 {
		t.Fatalf("expected 2 coverage patterns in itemSourcesPatterns, got %d", len(newPatterns))
	}

	cases := map[string]string{
		"what drops silk cloth":       "silk cloth",
		"where can I get Linen Cloth": "Linen Cloth",
		"What DROPS Linen Cloth?":     "Linen Cloth",
		"WHERE CAN I GET silk cloth!": "silk cloth",
	}
	for q, want := range cases {
		matched := false
		for _, pat := range newPatterns {
			if m := pat.FindStringSubmatch(q); m != nil {
				matched = true
				if got := strings.Trim(m[1], " ?."); got != want {
					t.Errorf("%q: target %q, want %q", q, got, want)
				}
				break
			}
		}
		if !matched {
			t.Errorf("%q: no coverage pattern matched", q)
		}
	}

	// The new coverage phrasings must not claim the legacy who-drops form or an
	// unrelated zone/quest query.
	for _, pat := range newPatterns {
		for _, q := range []string{"who drops silk cloth", "quests in elwynn forest"} {
			if pat.MatchString(q) {
				t.Errorf("coverage pattern %q must not match %q", pat, q)
			}
		}
	}

	// Class check: no item.sources pattern may claim a quest/zone phrasing.
	for _, pat := range itemSourcesPatterns {
		if pat.MatchString("quests in elwynn forest") {
			t.Errorf("item.sources pattern %q must not match quest phrasing", pat)
		}
	}
}

// TestItemSourcesCoverageGate is the live gate for the coverage phrasings. It
// skips cleanly when no live DSN is configured (CI hermetic runs).
func TestItemSourcesCoverageGate(t *testing.T) {
	pool := gatekit.ReadOnlyPool(t)
	base := gatekit.StartServer(t)

	for _, q := range []string{"what drops silk cloth", "where can I get linen cloth"} {
		m := askGateJSON(t, base, q)
		if m["intent"] != "item.sources" {
			t.Errorf("%q: intent = %v, want item.sources", q, m["intent"])
		}
		status, _ := m["status"].(string)
		if status != "answered" && status != "partial" {
			t.Errorf("%q: status = %q, want answered or partial", q, status)
		}
		main, _ := m["main"].(string)
		if strings.TrimSpace(main) == "" || strings.Contains(main, "Ambiguous item") {
			t.Errorf("%q: main = %q, want non-empty non-ambiguous headline", q, main)
		}
	}

	// Genuine exact-name duplicates (multiple distinct item IDs sharing one
	// name) must stay fail-closed ambiguous under "what drops"; the coverage
	// patterns must not pick the first ID and answer it.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	rows, err := pool.Query(ctx, `SELECT lower(value_json #>> '{}') FROM public.v_field_provenance WHERE kind='item' AND property='name' GROUP BY 1 HAVING count(DISTINCT entity_id) > 1 AND lower(value_json #>> '{}') ~ '^[a-z ]+$' ORDER BY 1 LIMIT 5`)
	if err != nil {
		t.Fatalf("query duplicate item names: %v", err)
	}
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			t.Fatalf("scan duplicate item name: %v", err)
		}
		name = strings.TrimSpace(name)
		if n := len([]rune(name)); n >= 4 && n <= 30 && len(names) < 5 {
			names = append(names, name)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		t.Fatalf("iterate duplicate item names: %v", err)
	}
	rows.Close()
	if len(names) < 3 {
		t.Fatalf("expected at least 3 clean duplicate item names, got %d: %v", len(names), names)
	}
	for _, name := range names {
		m := askGateJSON(t, base, "what drops "+name)
		if m["status"] != "ambiguous" || m["intent"] != "item.sources" {
			t.Errorf("what drops %q: got status=%v intent=%v, want ambiguous/item.sources", name, m["status"], m["intent"])
		}
	}

	// Controls: legacy who-drops still routes to item.sources, and the NPC
	// quest phrasing is not hijacked by the widened item.sources grammar.
	m := askGateJSON(t, base, "who drops copper ore")
	if m["status"] != "partial" || m["intent"] != "item.sources" {
		t.Errorf("who drops copper ore: got status=%v intent=%v, want partial/item.sources", m["status"], m["intent"])
	}
	m = askGateJSON(t, base, "quests from archmage shymm")
	if m["status"] != "answered" || m["intent"] != "npc.quests_given" {
		t.Errorf("quests from archmage shymm: got status=%v intent=%v, want answered/npc.quests_given", m["status"], m["intent"])
	}
}
