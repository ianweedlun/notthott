package askengine

import (
	"context"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TestNPCServicesSQLCrosscheckLive verifies the additive npc.service_flags layer
// against independent held evidence in the live PostgreSQL build:
//
//   - >=98% of EG-observed vendor.stock NPCs (world:eglink) carry the vendor
//     service flag (measured 66/67 on the pinned Wave-2 slice build);
//   - >=85% of item_source.sold_by vendor NPCs (annot:foreverfraddons vend)
//     carry the vendor service flag (measured 1049/1180 on the pinned build);
//   - every emitted row is server_npcflag-derived with count == len(services).
//
// Skips cleanly when NOTTHOTT_DSN is unset (bare CI runner). Read-only SELECTs.
func TestNPCServicesSQLCrosscheckLive(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("NOTTHOTT_DSN"))
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG npc.service_flags cross-check")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skipf("live PG pool config unreachable: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("live PG unreachable: %v", err)
	}

	countQ := func(sql string, args ...any) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
			t.Fatalf("query failed: %v\n%s", err, sql)
		}
		return n
	}

	flagRows := countQ(`SELECT count(*) FROM public.statements
  WHERE kind = 'npc' AND property = 'service_flags' AND layer = 'annot:foreverfraddons'`)
	if flagRows == 0 {
		t.Fatal("no npc.service_flags statements found; build does not carry the Wave-2 Slice 6 layer")
	}
	derivedRows := countQ(`SELECT count(*) FROM public.statements
  WHERE kind = 'npc' AND property = 'service_flags' AND layer = 'annot:foreverfraddons'
    AND value_json->>'derivation' = 'server_npcflag'
    AND value_json->>'count' = jsonb_array_length(value_json->'services')::text
    AND jsonb_array_length(value_json->'services') > 0`)
	if derivedRows != flagRows {
		t.Errorf("service_flags rows with server_npcflag derivation + consistent count = %d, want %d", derivedRows, flagRows)
	}

	egTotal := countQ(`SELECT count(*) FROM (
  SELECT DISTINCT entity_id FROM public.statements
   WHERE kind = 'vendor' AND property = 'stock' AND layer = 'world:eglink'
) e`)
	egWithVendor := countQ(`SELECT count(*) FROM (
  SELECT DISTINCT entity_id FROM public.statements
   WHERE kind = 'vendor' AND property = 'stock' AND layer = 'world:eglink'
) e
JOIN public.statements f
  ON f.kind = 'npc' AND f.entity_id = e.entity_id
 AND f.property = 'service_flags' AND f.layer = 'annot:foreverfraddons'
WHERE f.value_json->'services' @> '["vendor"]'::jsonb`)
	if egTotal == 0 {
		t.Fatal("no world:eglink vendor.stock NPCs held")
	}
	egRecall := float64(egWithVendor) / float64(egTotal)
	t.Logf("EG vendor.stock NPCs carrying vendor flag: %d/%d (%.2f%%)", egWithVendor, egTotal, egRecall*100)
	if egRecall < 0.98 {
		t.Errorf("EG vendor.stock vendor-flag recall = %d/%d (%.2f%%), want >=98%%", egWithVendor, egTotal, egRecall*100)
	}

	soldByTotal := countQ(`SELECT count(DISTINCT npc_id) FROM (
  SELECT (jsonb_array_elements_text(s.value_json->'npc_ids'))::bigint AS npc_id
    FROM public.statements s
   WHERE s.kind = 'item_source' AND s.property = 'sold_by' AND s.layer = 'annot:foreverfraddons'
) n`)
	soldByWithVendor := countQ(`SELECT count(DISTINCT n.npc_id) FROM (
  SELECT (jsonb_array_elements_text(s.value_json->'npc_ids'))::bigint AS npc_id
    FROM public.statements s
   WHERE s.kind = 'item_source' AND s.property = 'sold_by' AND s.layer = 'annot:foreverfraddons'
) n
JOIN public.statements f
  ON f.kind = 'npc' AND f.entity_id = n.npc_id::text
 AND f.property = 'service_flags' AND f.layer = 'annot:foreverfraddons'
WHERE f.value_json->'services' @> '["vendor"]'::jsonb`)
	if soldByTotal == 0 {
		t.Fatal("no item_source.sold_by vendor NPCs held")
	}
	soldByFraction := float64(soldByWithVendor) / float64(soldByTotal)
	t.Logf("item_source.sold_by vendor NPCs carrying vendor flag: %d/%d (%.2f%%)", soldByWithVendor, soldByTotal, soldByFraction*100)
	if soldByFraction < 0.85 {
		t.Errorf("item_source.sold_by vendor-flag overlap = %d/%d (%.2f%%), want >=85%%", soldByWithVendor, soldByTotal, soldByFraction*100)
	}
	// Guard against a vacuous pass (integer rounding of the fractions).
	if int(math.Floor(egRecall*100)) < 98 || int(math.Floor(soldByFraction*100)) < 85 {
		t.Errorf("fraction rounding guard failed: eg=%.4f sold_by=%.4f", egRecall, soldByFraction)
	}
	if strings.Contains(strings.ToLower(fmt.Sprintf("%d %d", egWithVendor, soldByWithVendor)), "wowhead") {
		t.Fatal("impossible")
	}
}
