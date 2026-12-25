package oracle2

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestMergeSearchHitsTieringAndFairShare(t *testing.T) {
	candidates := []SearchHit{
		{Kind: "item", ID: "100", Name: "Thunderfury Blade"},
		{Kind: "item", ID: "200", Name: "Thunder"},
		{Kind: "item", ID: "300", Name: "Deprecated Thunder"},
		{Kind: "npc", ID: "50", Name: "Thunder Guard"},
		{Kind: "quest", ID: "19019", Name: "Unrelated Quest"},
		{Kind: "item", ID: "19019", Name: "Thunderfury, Blessed Blade of the Windseeker"},
	}

	// Exact ID query "19019" must put exact-ID matches first across kinds
	hits := MergeSearchHits(candidates, "19019", 10)
	if len(hits) < 2 {
		t.Fatalf("expected >= 2 hits, got %d", len(hits))
	}
	if hits[0].Tier != 4 || hits[0].ID != "19019" {
		t.Fatalf("expected tier 4 ID 19019 first, got %+v", hits[0])
	}

	// Name query "thunder": exact name (tier 3) > prefix (tier 2) > substring, and fair-share keeps npc/quest
	hits = MergeSearchHits(candidates, "thunder", 3)
	if len(hits) != 3 {
		t.Fatalf("expected 3 hits, got %d", len(hits))
	}
	if hits[0].Kind != "item" || hits[0].ID != "200" || hits[0].Tier != 3 {
		t.Fatalf("expected exact name item 200 first, got %+v", hits[0])
	}
	seenNPC := false
	for _, h := range hits {
		if h.Kind == "npc" {
			seenNPC = true
		}
	}
	if !seenNPC {
		t.Fatalf("expected fair-share to reserve a slot for npc, got %+v", hits)
	}
}

func TestValidateSearchQueryRejectsMalformedInput(t *testing.T) {
	bad := []string{"\x00", "fire\x00ball", "\xff", "a\xc3"}
	for _, q := range bad {
		if err := ValidateSearchQuery(q); err == nil {
			t.Errorf("ValidateSearchQuery(%q) = nil, want invalid_query error", q)
		}
	}
	for _, q := range []string{"thunderfury", "#19019", "a b", ""} {
		if err := ValidateSearchQuery(q); err != nil {
			t.Errorf("ValidateSearchQuery(%q) = %v, want nil", q, err)
		}
	}
}

func TestSearchEntitiesLivePG(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG search test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect pg: %v", err)
	}
	defer pool.Close()

	// Verify pg_trgm partial index exists
	var idxExists bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_indexes WHERE indexname = 'idx_stmt_name_trgm')`).Scan(&idxExists); err != nil {
		t.Fatalf("check index: %v", err)
	}
	if !idxExists {
		t.Fatal("idx_stmt_name_trgm index missing")
	}

	// Exact ID search
	res, err := SearchEntities(ctx, pool, "19019", "", 20)
	if err != nil {
		t.Fatalf("search 19019: %v", err)
	}
	if len(res.Hits) == 0 || res.Hits[0].Kind != "item" || res.Hits[0].ID != "19019" || res.Hits[0].IconID == 0 {
		t.Fatalf("unexpected 19019 hits: %+v", res.Hits)
	}

	// Typo-tolerant trigram search
	res, err = SearchEntities(ctx, pool, "Thundrfury", "", 20)
	if err != nil {
		t.Fatalf("search Thundrfury: %v", err)
	}
	if len(res.Hits) == 0 {
		t.Fatal("expected trigram hit for Thundrfury")
	}

	// 2-char short-circuit
	res, err = SearchEntities(ctx, pool, "ri", "", 20)
	if err != nil {
		t.Fatalf("search ri: %v", err)
	}
	if !res.ShortCircuited {
		t.Fatal("expected 2-char query 'ri' to short-circuit")
	}
}
