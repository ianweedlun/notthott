package oracle2

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestKindsALivePG(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG kinds_a test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect pg: %v", err)
	}
	defer pool.Close()

	// 1. Spell record view (Frostbolt 116)
	sp, err := QuerySpellRecord(ctx, pool, "116")
	if err != nil {
		t.Fatalf("QuerySpellRecord(116): %v", err)
	}
	if sp == nil {
		t.Fatalf("QuerySpellRecord(116) returned nil")
	}
	if sp.Name != "Frostbolt" {
		t.Fatalf("spell 116 name = %q, want Frostbolt", sp.Name)
	}
	if sp.Subtext == nil || *sp.Subtext != "Rank 1" {
		t.Fatalf("spell 116 subtext = %v, want Rank 1", sp.Subtext)
	}
	if sp.IconID == nil || *sp.IconID != 135846 {
		t.Fatalf("spell 116 icon_id = %v, want 135846", sp.IconID)
	}
	if sp.PowerCost == nil || *sp.PowerCost != "25 Mana" {
		t.Fatalf("spell 116 power_cost = %v, want 25 Mana", sp.PowerCost)
	}

	// 2. Spell empty_text preservation (spell 3)
	sp3, err := QuerySpellRecord(ctx, pool, "3")
	if err != nil {
		t.Fatalf("QuerySpellRecord(3): %v", err)
	}
	if sp3 == nil || sp3.Description == nil || *sp3.Description != "" {
		t.Fatalf("spell 3 description should be non-nil empty string, got %+v", sp3)
	}

	// 3. Spell search rows (name/id/icon_id)
	spHits, err := QueryKindASearchRows(ctx, pool, "spell", "Frostbolt", 10)
	if err != nil {
		t.Fatalf("QueryKindASearchRows(spell): %v", err)
	}
	if len(spHits) == 0 {
		t.Fatalf("expected spell search hits for Frostbolt")
	}
	found116 := false
	for _, h := range spHits {
		if h.ID == "116" && h.IconID == 135846 && h.Href == "/spells/116" {
			found116 = true
		}
	}
	if !found116 {
		t.Logf("note: spell 116 not in top 10 Frostbolt hits (count=%d)", len(spHits))
	}

	// 4. ItemSet record view (Arcanist Regalia 201)
	iset, err := QueryItemSetRecord(ctx, pool, "201")
	if err != nil {
		t.Fatalf("QueryItemSetRecord(201): %v", err)
	}
	if iset == nil {
		t.Fatalf("QueryItemSetRecord(201) returned nil")
	}
	if iset.Name != "Arcanist Regalia" {
		t.Fatalf("item_set 201 name = %q, want Arcanist Regalia", iset.Name)
	}
	if len(iset.Members) != 8 {
		t.Fatalf("item_set 201 members len = %d, want 8", len(iset.Members))
	}
	if len(iset.Bonuses) != 3 {
		t.Fatalf("item_set 201 bonuses len = %d, want 3", len(iset.Bonuses))
	}
	if iset.IconID == nil || *iset.IconID <= 0 {
		t.Fatalf("item_set 201 icon_id = %v, want > 0", iset.IconID)
	}

	// 5. ItemSet search rows
	isetHits, err := QueryKindASearchRows(ctx, pool, "item_set", "Arcanist Regalia", 10)
	if err != nil {
		t.Fatalf("QueryKindASearchRows(item_set): %v", err)
	}
	if len(isetHits) < 2 {
		t.Fatalf("expected >= 2 item_set hits for Arcanist Regalia, got %d", len(isetHits))
	}
}
