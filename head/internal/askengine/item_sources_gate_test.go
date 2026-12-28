package askengine

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ianweedlun/notthott/head/internal/gatekit"
)

func TestItemSourcesAcquisitionPatterns(t *testing.T) {
	var acquisition []*regexp.Regexp
	for _, pat := range itemSourcesPatterns {
		if pat.MatchString("where to get silk cloth") || pat.MatchString("sources for Linen Cloth") {
			acquisition = append(acquisition, pat)
		}
	}
	if len(acquisition) < 2 {
		t.Fatalf("expected at least 2 acquisition patterns in itemSourcesPatterns, got %d", len(acquisition))
	}
	for _, pat := range acquisition {
		if pat.MatchString("quests in elwynn forest") {
			t.Errorf("acquisition pattern %q must not match unrelated phrasing", pat.String())
		}
		if pat.MatchString("who drops silk cloth") {
			t.Errorf("acquisition pattern %q must not match legacy who-drops phrasing", pat.String())
		}
	}
	wantTargets := map[string]string{
		"where to get silk cloth":  "silk cloth",
		"where to get Silk Cloth?": "Silk Cloth",
		"sources for Linen Cloth":  "Linen Cloth",
		"source for linen cloth?":  "linen cloth",
	}
	for q, want := range wantTargets {
		matched := false
		for _, pat := range itemSourcesPatterns {
			if m := pat.FindStringSubmatch(q); m != nil {
				matched = true
				if got := strings.Trim(m[1], " ?."); got != want {
					t.Errorf("%q: matched target %q, want %q", q, got, want)
				}
				break
			}
		}
		if !matched {
			t.Errorf("%q: no item.sources pattern matched", q)
		}
	}
}

func TestItemSourcesExactNamedRecords(t *testing.T) {
	substringHits := []RecordData{
		{ID: 4305, Name: "Bolt of Silk Cloth"},
		{ID: 4306, Name: "Silk Cloth"},
	}
	exact := exactNamedItemRecords(substringHits, "Silk Cloth")
	if len(exact) != 1 || exact[0].ID != 4306 {
		t.Fatalf("exact match among substrings: got %+v, want only item 4306", exact)
	}

	dupeID := []RecordData{
		{ID: 4306, Name: "Silk Cloth"},
		{ID: 4306, Name: "Silk Cloth"},
	}
	if got := exactNamedItemRecords(dupeID, "Silk Cloth"); len(got) != 1 {
		t.Fatalf("repeated same-ID entry must dedupe to 1, got %d: %+v", len(got), got)
	}

	distinctIDs := []RecordData{
		{ID: 4306, Name: "Silk Cloth"},
		{ID: 9001, Name: "Silk Cloth"},
	}
	if got := exactNamedItemRecords(distinctIDs, "Silk Cloth"); len(got) != 2 {
		t.Fatalf("two distinct IDs sharing exact name must yield 2, got %d", len(got))
	}

	onlySubstrings := []RecordData{
		{ID: 4305, Name: "Bolt of Silk Cloth"},
		{ID: 2589, Name: "Bolt of Linen Cloth"},
	}
	if got := exactNamedItemRecords(onlySubstrings, "Silk Cloth"); len(got) != 0 {
		t.Fatalf("no exact match among substrings must yield 0, got %d", len(got))
	}

	if got := exactNamedItemRecords([]RecordData{{ID: 4306, Name: "Silk Cloth"}}, "  silk cloth "); len(got) != 1 {
		t.Fatalf("case/whitespace target must match exact name, got %d", len(got))
	}
}

func askGateJSON(t *testing.T, base, q string) map[string]any {
	t.Helper()
	var m map[string]any
	gatekit.GetJSON(t, base, "/api/v1/ask?"+url.Values{"q": {q}}.Encode(), &m)
	return m
}

func TestItemSourcesGate(t *testing.T) {
	pool := gatekit.ReadOnlyPool(t)
	base := gatekit.StartServer(t)

	for _, q := range []string{"who drops silk cloth", "who drops linen cloth"} {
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
	for _, q := range []string{"where to get silk cloth", "sources for linen cloth"} {
		m := askGateJSON(t, base, q)
		if m["intent"] != "item.sources" {
			t.Errorf("%q: intent = %v, want item.sources (never item.fact)", q, m["intent"])
		}
	}

	// Genuine exact-name duplicates (multiple distinct item IDs sharing the
	// same name) must stay fail-closed ambiguous.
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
		m := askGateJSON(t, base, "who drops "+name)
		if m["status"] != "ambiguous" || m["intent"] != "item.sources" {
			t.Errorf("who drops %q: got status=%v intent=%v, want ambiguous/item.sources", name, m["status"], m["intent"])
		}
	}

	// Controls: numeric item drops still route to item.sources; NPC quest
	// phrasing is not hijacked by the widened item.sources grammar.
	m := askGateJSON(t, base, "where does item 14047 drop")
	if m["intent"] != "item.sources" {
		t.Errorf("where does item 14047 drop: intent = %v, want item.sources", m["intent"])
	}
	m = askGateJSON(t, base, "quests from archmage shymm")
	if m["status"] != "answered" || m["intent"] != "npc.quests_given" {
		t.Errorf("quests from archmage shymm: got status=%v intent=%v, want answered/npc.quests_given", m["status"], m["intent"])
	}
}
