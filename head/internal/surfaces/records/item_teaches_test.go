package records

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

type fakeItemLearnQuerier struct {
	edges   map[int64][]oracle2.SpellLearnEdge
	stmts   []oracle2.StatementRow
	wantIDs map[string]bool
}

func (f fakeItemLearnQuerier) QueryStatementsByKinds(_ context.Context, kinds, entityIDs []string) ([]oracle2.StatementRow, error) {
	ks := map[string]bool{}
	for _, k := range kinds {
		ks[k] = true
	}
	is := map[string]bool{}
	for _, id := range entityIDs {
		is[id] = true
	}
	var out []oracle2.StatementRow
	for _, st := range f.stmts {
		if ks[st.Kind] && is[st.EntityID] {
			out = append(out, st)
		}
	}
	return out, nil
}

func (f fakeItemLearnQuerier) ItemLearnEdges(context.Context) (map[int64][]oracle2.SpellLearnEdge, error) {
	return f.edges, nil
}

func TestBuildItemTeachesSourceBacked(t *testing.T) {
	edges := []oracle2.SpellLearnEdge{{
		SpellID: 116, ItemID: 4000, RequiredLevel: 4, ItemEffectID: 9001,
		Layer: "client", Source: oracle2.SpellLearnedFromItemsSource, TargetBuild: "1.60.1.71619",
	}}
	stmts := []oracle2.StatementRow{
		{Kind: "spell", EntityID: "116", Property: "name", ValueJSON: `"Frostbolt"`, Layer: "client", TargetBuild: "1.60.1.71619"},
		{Kind: "spell", EntityID: "116", Property: "subtext", ValueJSON: `"Rank 1"`, Layer: "client", TargetBuild: "1.60.1.71619"},
	}
	res := BuildItemTeaches(edges, stmts)
	if res == nil {
		t.Fatal("BuildItemTeaches returned nil for a source-backed edge")
	}
	if res.Total != 1 || len(res.Spells) != 1 {
		t.Fatalf("Total=%d rows=%d, want 1", res.Total, len(res.Spells))
	}
	if res.Rule != ItemLearnedFromGateRule || res.Layer != "client" || res.Build != "1.60.1.71619" {
		t.Errorf("meta = rule:%q layer:%q build:%q", res.Rule, res.Layer, res.Build)
	}
	row := res.Spells[0]
	if row.SpellID != 116 || row.Name != "Frostbolt" || row.RankText != "Rank 1" || row.Href != "/spells/116" || row.RequiredLevel != 4 {
		t.Errorf("row = %+v", row)
	}

	var buf bytes.Buffer
	if err := ItemTeachesSection(*res).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	html := buf.String()
	for _, needle := range []string{`data-section="item-teaches"`, "Teaches", `href="/spells/116"`, "[Frostbolt]", "Rank 1"} {
		if !strings.Contains(html, needle) {
			t.Errorf("Teaches HTML missing %q", needle)
		}
	}

	// No description statement -> no Use paragraph, never fabricated.
	if strings.Contains(html, "data-item-use-text") {
		t.Errorf("unexpected Use text without a held description statement")
	}
}

func TestBuildItemTeachesUnresolvedTemplateNotComputed(t *testing.T) {
	edges := []oracle2.SpellLearnEdge{{SpellID: 999999, ItemID: 4000, Layer: "client", TargetBuild: "1.60.1.71619"}}
	stmts := []oracle2.StatementRow{
		{Kind: "spell", EntityID: "999999", Property: "name", ValueJSON: `"Synthetic Spell"`, TargetBuild: "1.60.1.71619"},
		{Kind: "spell", EntityID: "999999", Property: "description", ValueJSON: `"Restores ${$<power>} health."`, TargetBuild: "1.60.1.71619"},
	}
	res := BuildItemTeaches(edges, stmts)
	if res == nil || len(res.Spells) != 1 {
		t.Fatalf("res = %+v", res)
	}
	row := res.Spells[0]
	if row.Description != "" || row.DescriptionStatus != "not_computed" {
		t.Errorf("row Description=%q status=%q, want empty/not_computed", row.Description, row.DescriptionStatus)
	}
	var buf bytes.Buffer
	if err := ItemTeachesSection(*res).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	html := buf.String()
	if !strings.Contains(html, "Use text not computed") {
		t.Errorf("not-computed note missing: %s", html)
	}
	if strings.Contains(html, "[value]") || strings.Contains(html, "$<") {
		t.Errorf("primary view leaked placeholder/token: %s", html)
	}
}

// TestItemTeachesForDetailZeroSourceUntouched proves the rules-v1.6 scope
// amendment: an item with no kept learned_from_items edge (item 3090, whose
// zero-source DB2 link lives only in learned_from_items_unconfirmed) resolves
// NO Teaches block at all — the item page never surfaces it as a teach source.
func TestItemTeachesForDetailZeroSourceUntouched(t *testing.T) {
	q := fakeItemLearnQuerier{
		edges: map[int64][]oracle2.SpellLearnEdge{
			4000: {{SpellID: 116, ItemID: 4000, Layer: "client", TargetBuild: "1.60.1.71619"}},
		},
		stmts: []oracle2.StatementRow{
			{Kind: "spell", EntityID: "116", Property: "name", ValueJSON: `"Frostbolt"`, TargetBuild: "1.60.1.71619"},
			{Kind: "spell", EntityID: "116", Property: "subtext", ValueJSON: `"Rank 1"`, TargetBuild: "1.60.1.71619"},
		},
	}
	if res := ItemTeachesForDetail(context.Background(), "3090", q); res != nil {
		t.Errorf("item 3090 (no kept edge) must resolve nil, got %+v", res)
	}
	res := ItemTeachesForDetail(context.Background(), "4000", q)
	if res == nil || res.Total != 1 || res.Spells[0].Name != "Frostbolt" || res.Spells[0].RankText != "Rank 1" {
		t.Errorf("source-backed item 4000 = %+v", res)
	}

	// Injected fixture path: only the injected item resolves.
	ctx := WithItemTeachesForTest(context.Background(), map[string]*ItemTeachesResult{
		"4000": res,
	})
	if got := ItemTeachesForDetail(ctx, "4000", nil); got == nil || got.Total != 1 {
		t.Errorf("injected 4000 = %+v", got)
	}
	if got := ItemTeachesForDetail(ctx, "3090", nil); got != nil {
		t.Errorf("injected 3090 must stay nil, got %+v", got)
	}
}

// TestBuildItemTeachesEmptyEdgesNoBlock ensures a querier without edges yields
// no block (never an empty placeholder section on every item page).
func TestBuildItemTeachesEmptyEdgesNoBlock(t *testing.T) {
	if res := BuildItemTeaches(nil, nil); res != nil {
		t.Errorf("empty edges must return nil, got %+v", res)
	}
	if res := ItemTeachesForDetail(context.Background(), "3090", fakeItemLearnQuerier{edges: map[int64][]oracle2.SpellLearnEdge{}}); res != nil {
		t.Errorf("empty reverse index must return nil, got %+v", res)
	}
}
