package oracle2

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestUniqueOverworldZone(t *testing.T) {
	cases := []struct {
		name         string
		matches      []overworldZoneMatch
		wantID       int64
		wantName     string
	}{
		{"zero matches", nil, 0, ""},
		{"one match", []overworldZoneMatch{{id: 40, name: "Westfall"}}, 40, "Westfall"},
		{"two matches never pick first", []overworldZoneMatch{{id: 40, name: "Westfall"}, {id: 999, name: "Other"}}, 0, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			id, name := uniqueOverworldZone(tc.matches)
			if id != tc.wantID || name != tc.wantName {
				t.Fatalf("uniqueOverworldZone(%v) = (%d, %q), want (%d, %q)", tc.matches, id, name, tc.wantID, tc.wantName)
			}
		})
	}
}

func TestQueryOverworldZoneByUIMapLivePG(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG zone_uimap test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	defer pool.Close()

	id, name, err := QueryOverworldZoneByUIMap(ctx, pool, 1436)
	if err != nil {
		t.Fatalf("QueryOverworldZoneByUIMap(1436): %v", err)
	}
	if id != 40 || name != "Westfall" {
		t.Fatalf("QueryOverworldZoneByUIMap(1436) = (%d, %q), want (40, \"Westfall\")", id, name)
	}

	// 0 matches -> no zone.
	id, name, err = QueryOverworldZoneByUIMap(ctx, pool, 999999999)
	if err != nil {
		t.Fatalf("QueryOverworldZoneByUIMap(no match): %v", err)
	}
	if id != 0 || name != "" {
		t.Fatalf("expected (0, \"\") on zero matches, got (%d, %q)", id, name)
	}

	// Dynamic >1 check: find any uimap with multiple top-level zones, if any.
	var multiUIMap int64
	err = pool.QueryRow(ctx, `
SELECT (ui.value_json #>> '{}')::bigint
  FROM public.v_field_provenance ui
  JOIN public.v_field_provenance pa
    ON pa.kind = 'zone' AND pa.entity_id = ui.entity_id AND pa.property = 'parent_area_id'
 WHERE ui.kind = 'zone' AND ui.property = 'uimap_id'
   AND (pa.value_json #>> '{}') = '0'
 GROUP BY 1
HAVING count(*) > 1
 LIMIT 1`).Scan(&multiUIMap)
	if err == nil {
		id, name, err = QueryOverworldZoneByUIMap(ctx, pool, multiUIMap)
		if err != nil {
			t.Fatalf("QueryOverworldZoneByUIMap(multi %d): %v", multiUIMap, err)
		}
		if id != 0 || name != "" {
			t.Fatalf("uimap %d has >1 top-level zones; expected (0, \"\"), got (%d, %q)", multiUIMap, id, name)
		}
	}
}
