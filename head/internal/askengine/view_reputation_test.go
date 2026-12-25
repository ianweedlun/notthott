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
	counts := reputationCounts{QuestCount: 700, ConflictCount: 658}
	view := buildReputationView(ctx, nil, 72, "Stormwind", counts, nil)
	if view == nil {
		t.Fatal("buildReputationView returned nil")
	}
	if view.TotalMatch == nil || *view.TotalMatch != 700 {
		t.Fatalf("TotalMatch = %v, want 700", view.TotalMatch)
	}
	if view.ConflictsTotal == nil || *view.ConflictsTotal != 658 {
		t.Fatalf("ConflictsTotal = %v, want 658", view.ConflictsTotal)
	}
	if view.Availability != "partial" {
		t.Fatalf("Availability = %q, want partial", view.Availability)
	}
	if !strings.Contains(view.Alt, "700 rep quests, 658 per-faction conflicts") {
		t.Fatalf("view.Alt = %q, want 700 rep quests, 658 per-faction conflicts", view.Alt)
	}
	var gapCount *int
	for _, g := range view.Gaps {
		if g.Code == "rep_reward_conflicts" {
			gapCount = g.Count
		}
	}
	if gapCount == nil || *gapCount != 658 {
		t.Fatalf("rep_reward_conflicts gap count = %v, want 658", gapCount)
	}

	resp := Response{
		Status: "partial",
		Intent: "reputation",
		Entity: &Entity{Kind: "reputation", ID: 72, Name: "Stormwind"},
		Fields: map[string]any{
			"rep_quest_count": counts.QuestCount,
			"conflict_count":  counts.ConflictCount,
		},
		View: view,
	}
	main, body := Headline(resp)
	if !strings.Contains(main, "700 rep quests (658 per-faction conflicts)") {
		t.Fatalf("main = %q, want 700 rep quests (658 per-faction conflicts)", main)
	}
	if !strings.Contains(body, "658 quest(s) disagree") {
		t.Fatalf("body = %q, want 658 quest(s) disagree", body)
	}
	if !strings.Contains(body, "rep_reward_conflicts (658)") {
		t.Fatalf("body = %q, want rep_reward_conflicts (658)", body)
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
	if resp.View == nil {
		t.Fatal("resp.View is nil")
	}
	if resp.View.ConflictsTotal == nil || *resp.View.ConflictsTotal != 658 {
		t.Fatalf("view.ConflictsTotal = %v, want 658", resp.View.ConflictsTotal)
	}
	var gapCount *int
	for _, g := range resp.View.Gaps {
		if g.Code == "rep_reward_conflicts" {
			gapCount = g.Count
		}
	}
	if gapCount == nil || *gapCount != 658 {
		t.Fatalf("view.Gaps[rep_reward_conflicts] = %v, want 658", gapCount)
	}
	if !strings.Contains(resp.View.Alt, "658 per-faction conflicts") {
		t.Fatalf("view.Alt = %q, want 658 per-faction conflicts", resp.View.Alt)
	}
	main, body := Headline(resp)
	if !strings.Contains(main, "658 per-faction conflicts") {
		t.Fatalf("main = %q, want 658 per-faction conflicts", main)
	}
	if !strings.Contains(body, "658 quest(s) disagree") || !strings.Contains(body, "rep_reward_conflicts (658)") {
		t.Fatalf("body = %q, want 658 in both clause and gapNote", body)
	}
}
