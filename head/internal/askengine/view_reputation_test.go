package askengine

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestReputationViewMatchesHeadlineCounts(t *testing.T) {
	ctx := context.Background()
	counts := reputationCounts{QuestCount: 700, ConflictCount: 658, AmountDisagreementCount: 609}
	view := buildReputationView(ctx, nil, 72, "Stormwind", counts, nil)
	if view == nil {
		t.Fatal("buildReputationView returned nil")
	}
	if view.TotalMatch == nil || *view.TotalMatch != 700 {
		t.Fatalf("TotalMatch = %v, want 700", view.TotalMatch)
	}
	if view.ConflictsTotal == nil || *view.ConflictsTotal != 609 {
		t.Fatalf("ConflictsTotal = %v, want 609", view.ConflictsTotal)
	}
	if view.Availability != "partial" {
		t.Fatalf("Availability = %q, want partial", view.Availability)
	}
	if !strings.Contains(view.Alt, "700 rep quests, 609 per-faction amount disagreements (658 ledger conflict markers)") {
		t.Fatalf("view.Alt = %q, want 700 rep quests, 609 per-faction amount disagreements (658 ledger conflict markers)", view.Alt)
	}
	var gapCount *int
	for _, g := range view.Gaps {
		if g.Code == "rep_reward_conflicts" {
			gapCount = g.Count
		}
	}
	if gapCount == nil || *gapCount != 609 {
		t.Fatalf("rep_reward_conflicts gap count = %v, want 609", gapCount)
	}

	resp := Response{
		Status: "partial",
		Intent: "reputation",
		Entity: &Entity{Kind: "reputation", ID: 72, Name: "Stormwind", Href: "/factions/72"},
		Fields: map[string]any{
			"rep_quest_count":           counts.QuestCount,
			"conflict_count":            counts.ConflictCount,
			"amount_disagreement_count": counts.AmountDisagreementCount,
		},
		View: view,
	}
	main, body := Headline(resp)
	if !strings.Contains(main, "700 rep quests (609 per-faction amount disagreements; 658 ledger conflict markers)") {
		t.Fatalf("main = %q, want 700 rep quests (609 per-faction amount disagreements; 658 ledger conflict markers)", main)
	}
	if !strings.Contains(body, "658 quests carry a Polestar conflict marker; 609 disagree on per-faction amounts") {
		t.Fatalf("body = %q, want 658 markers + 609 disagreements", body)
	}
	if !strings.Contains(body, "rep_reward_conflicts (609)") {
		t.Fatalf("body = %q, want rep_reward_conflicts (609)", body)
	}
}

func TestReputationStormwindConsistencyLive(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG reputation consistency test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect pg: %v", err)
	}
	defer pool.Close()

	store := NewOracle2Store(pool)
	resp := Ask(ctx, store, "Stormwind reputation", nil)
	if resp.Status != "partial" {
		t.Fatalf("status = %q, want partial", resp.Status)
	}
	if got, _ := mapSliceLen(resp.Fields["conflict_count"]); got != 658 {
		t.Fatalf("fields.conflict_count = %d, want 658", got)
	}
	if got, _ := mapSliceLen(resp.Fields["amount_disagreement_count"]); got != 609 {
		t.Fatalf("fields.amount_disagreement_count = %d, want 609", got)
	}
	if resp.View == nil {
		t.Fatal("resp.View is nil")
	}
	if resp.View.ConflictsTotal == nil || *resp.View.ConflictsTotal != 609 {
		t.Fatalf("view.ConflictsTotal = %v, want 609", resp.View.ConflictsTotal)
	}
	var gapCount *int
	for _, g := range resp.View.Gaps {
		if g.Code == "rep_reward_conflicts" {
			gapCount = g.Count
		}
	}
	if gapCount == nil || *gapCount != 609 {
		t.Fatalf("view.Gaps[rep_reward_conflicts] = %v, want 609", gapCount)
	}
	if !strings.Contains(resp.View.Alt, "609 per-faction amount disagreements (658 ledger conflict markers)") {
		t.Fatalf("view.Alt = %q, want 609 per-faction amount disagreements (658 ledger conflict markers)", resp.View.Alt)
	}
	main, body := Headline(resp)
	if !strings.Contains(main, "609 per-faction amount disagreements; 658 ledger conflict markers") {
		t.Fatalf("main = %q, want 609 per-faction amount disagreements; 658 ledger conflict markers", main)
	}
	if !strings.Contains(body, "658 quests carry a Polestar conflict marker; 609 disagree on per-faction amounts") || !strings.Contains(body, "rep_reward_conflicts (609)") {
		t.Fatalf("body = %q, want 658 markers + 609 disagreements + rep_reward_conflicts (609)", body)
	}
	// Accuracy: equal-amount pair quest 5 (world:questie 25 vs world:polestar 25) must be agreed=true, conflict=false.
	foundQ5 := false
	for _, r := range resp.View.Rows {
		if id, ok := r["quest_id"].(int64); ok && id == 5 {
			foundQ5 = true
			if agreed, _ := r["agreed"].(bool); !agreed {
				t.Fatalf("quest 5 agreed = %v, want true (25 vs 25 equal per-faction amount)", r["agreed"])
			}
			if conf, _ := r["conflict"].(bool); conf {
				t.Fatalf("quest 5 conflict = %v, want false (25 vs 25 equal per-faction amount)", r["conflict"])
			}
		}
	}
	if !foundQ5 {
		t.Fatal("quest 5 not found in Stormwind reputation rows")
	}
	for _, c := range resp.View.Conflicts {
		if id, ok := c["quest_id"].(int64); ok && id == 5 {
			t.Fatal("quest 5 (25 vs 25) must not appear in per-faction amount disagreement drawer")
		}
		if c["chosen_amount"] != nil && c["other_amount"] != nil && c["chosen_amount"] == c["other_amount"] {
			t.Fatalf("equal-amount conflict entry in drawer: %v", c)
		}
	}
}

func TestReputationAmbiguityAll253NamesLive(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG 253-faction ambiguity test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect pg: %v", err)
	}
	defer pool.Close()

	rows, err := pool.Query(ctx, `SELECT DISTINCT value_json #>> '{}' FROM statements WHERE kind='reputation' AND property='name'`)
	if err != nil {
		t.Fatalf("query faction names: %v", err)
	}
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err == nil && n != "" {
			names = append(names, n)
		}
	}
	rows.Close()
	if len(names) < 250 {
		t.Fatalf("expected ~253 faction names, got %d", len(names))
	}

	store := NewOracle2Store(pool)
	ambig := 0
	for _, name := range names {
		resp := Ask(ctx, store, name+" reputation", nil)
		if resp.Status == "ambiguous" {
			ambig++
			_, body := Headline(resp)
			if strings.Contains(body, ", ,") || strings.Contains(body, ": ,") || strings.HasSuffix(body, ": .") {
				t.Fatalf("empty candidate name in body for %q: %q", name, body)
			}
			for _, c := range resp.Candidates {
				if c.Name == "" || c.Name == "(name not available)" {
					t.Fatalf("candidate %d for %q missing Name: %+v", c.ID, name, c)
				}
				if !strings.HasPrefix(c.Href, "/factions/") {
					t.Fatalf("candidate %d for %q bad Href %q (want /factions/{id})", c.ID, name, c.Href)
				}
			}
		}
	}
	if ambig == 0 {
		t.Fatal("expected ambiguous faction queries among 253 names, got 0")
	}
}
