package sources

import (
	"context"
	"strings"
	"testing"
)

// namedStub wraps the legacy stubQuerier with the optional batched
// item-name capability (no edits to the legacy test file).
type namedStub struct {
	stubQuerier
	names map[string]string
	calls int
}

func (s *namedStub) ItemNames(_ context.Context, ids []string) (map[string]string, error) {
	s.calls++
	out := map[string]string{}
	for _, id := range ids {
		if v, ok := s.names[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}

func TestConflictCaptionAndCountFormatPolish(t *testing.T) {
	cases := map[int64]string{
		0:       "0",
		999:     "999",
		1000:    "1,000",
		3158:    "3,158",
		139513:  "139,513",
		1234567: "1,234,567",
	}
	for n, want := range cases {
		if got := formatCount(n); got != want {
			t.Errorf("formatCount(%d) = %q, want %q", n, got, want)
		}
	}
	if got := conflictCaption(15, 3158); got != "Showing first 15 of 3,158 differences" {
		t.Errorf("conflictCaption = %q", got)
	}
	if got := conflictCaption(2, 3); got != "Showing first 2 of 3 differences" {
		t.Errorf("conflictCaption small = %q", got)
	}
}

func TestConflictSQLOrderingPolish(t *testing.T) {
	for _, want := range []string{"v_fact_conflicts", "ORDER BY kind, entity_id, property", "LIMIT 15"} {
		if !strings.Contains(conflictCandidateSQL, want) || strings.Contains(conflictCandidateSQL, "drop_rate') DESC") {
			t.Errorf("conflictCandidateSQL missing %q or still biased:\n%s", want, conflictCandidateSQL)
		}
	}
	for _, want := range []string{"unnest($1::text[], $2::text[], $3::text[])", "statement_assertions", "source_registry", "origin_family", "rank <> 'deprecated'"} {
		if !strings.Contains(conflictDetailSQL, want) || strings.Contains(conflictDetailSQL, "DISTINCT ON") {
			t.Errorf("conflictDetailSQL missing %q or still DISTINCT ON", want)
		}
	}
	if got := recordHref("item_source", "117"); got != "/items/117" {
		t.Errorf("recordHref item_source = %q, want /items/117", got)
	}
	if got := parseItemName(`"Tough Jerky"`); got != "Tough Jerky" {
		t.Errorf("parseItemName = %q", got)
	}
	if got := parseItemName("Plain Name"); got != "Plain Name" {
		t.Errorf("parseItemName plain = %q", got)
	}
}

func TestSourcesConflictNamesAndCaptionPolish(t *testing.T) {
	base := populatedStub()
	base.confN = 3158
	base.confs = []ConflictRow{
		{Kind: "item_source", EntityID: "117", Property: "drop_rate", ValueJSON: `{"npc_id":2964,"chance_per_10000":161}`, OriginKey: "whatitdrops-drop-tables", Rank: "preferred"},
		{Kind: "item", EntityID: "10576", Property: "spell_trigger", ValueJSON: `1`, OriginKey: "client-db2", Rank: "normal"},
	}
	q := &namedStub{stubQuerier: base, names: map[string]string{"117": "Tough Jerky"}}
	rec, _ := serveSources(t, q)
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	visible := outsideDetailsSrc(t, body)
	for _, want := range []string{
		"Cross-source differences currently tracked:",
		"Showing first 2 of 3,158 differences",
		`href="/items/117"`,
		"[Tough Jerky]</a> #117",
		`href="/items/10576"`,
		"#10576",
		"Drop rate",
		"Spell trigger",
	} {
		if !strings.Contains(body, want) && !strings.Contains(visible, want) {
			t.Errorf("missing %q", want)
		}
	}
	// Batched lookup used exactly once for the <=15 preview rows.
	if q.calls != 1 {
		t.Errorf("ItemNames calls = %d, want 1 batched call", q.calls)
	}
	// Raw origin/value stays inside the details drawer only.
	for _, bad := range []string{"whatitdrops-drop-tables", "client-db2"} {
		if strings.Contains(visible, bad) {
			t.Errorf("raw %q visible outside details", bad)
		}
		if !strings.Contains(body, bad) {
			t.Errorf("raw %q missing inside details", bad)
		}
	}
	if strings.Contains(body, `href="#"`) {
		t.Error("href=# found")
	}
}
