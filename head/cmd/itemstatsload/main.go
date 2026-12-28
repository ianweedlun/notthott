// Command itemstatsload loads the community-verified TrinityCore item-stat recipe
// (StatPercentEditor x RandPropPoints, enum ItemModType) from a pinned client DB2
// SQLite export into the item_stats sidecar table without touching statements,
// entities, qualifiers, or field_provenance_mat (canonical reprohash unchanged).
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/ianweedlun/notthott/head/internal/pipeline/recipes"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "modernc.org/sqlite"
)

const (
	defaultSourceBuild = "1.60.1.71619"
	sourceTableLabel   = "ItemSparse+RandPropPoints"

	// Recipe citations (same pinned TrinityCore commit 57d1ed6b48f46e29de409f64950ed4bc61f63a4f):
	//   Slot mapping: https://github.com/TrinityCore/TrinityCore/blob/57d1ed6b48f46e29de409f64950ed4bc61f63a4f/src/server/game/Entities/Item/ItemEnchantmentMgr.cpp
	//   Stat enum:    https://github.com/TrinityCore/TrinityCore/blob/57d1ed6b48f46e29de409f64950ed4bc61f63a4f/src/server/game/Entities/Item/ItemTemplate.h
	//   Formula:      Item.cpp GetItemStatValue value = StatPercentEditor * randPoints * 0.0001, math.Round (half away from zero).

	itemStatsMigrationSQL = `
CREATE TABLE IF NOT EXISTS public.item_stats (
  item_id BIGINT NOT NULL,
  stat_type_id SMALLINT NOT NULL,
  value_int INTEGER NOT NULL,
  value_unrounded REAL NOT NULL,
  stat_percent_editor INTEGER NOT NULL,
  rand_prop_points REAL NOT NULL,
  source_field TEXT NOT NULL,
  source_build TEXT NOT NULL,
  source_table TEXT NOT NULL,
  PRIMARY KEY (item_id, stat_type_id)
);
CREATE INDEX IF NOT EXISTS idx_item_stats_type_val ON public.item_stats (stat_type_id, value_int);
`
)

type itemStatRow struct {
	itemID         int64
	statTypeID     int
	valueInt       int
	valueUnrounded float64
	spe            int64
	randPoints     float64
	sourceField    string
}

// loadRandPropPoints reads RandPropPoints (keyed by ID = item level) into
// quality-specific 5-column arrays GoodF / SuperiorF / EpicF.
func loadRandPropPoints(db *sql.DB) (map[int][3][5]float64, error) {
	cols := []string{"ID"}
	for _, prefix := range []string{"GoodF_", "SuperiorF_", "EpicF_"} {
		for i := 0; i < 5; i++ {
			cols = append(cols, fmt.Sprintf("COALESCE(%s%d, 0)", prefix, i))
		}
	}
	rows, err := db.Query(`SELECT ` + strings.Join(cols, ", ") + ` FROM RandPropPoints`)
	if err != nil {
		return nil, fmt.Errorf("query RandPropPoints: %w", err)
	}
	defer rows.Close()
	out := map[int][3][5]float64{}
	for rows.Next() {
		var id int
		var g, s, e [5]float64
		if err := rows.Scan(&id, &g[0], &g[1], &g[2], &g[3], &g[4],
			&s[0], &s[1], &s[2], &s[3], &s[4],
			&e[0], &e[1], &e[2], &e[3], &e[4]); err != nil {
			return nil, fmt.Errorf("scan RandPropPoints: %w", err)
		}
		out[id] = [3][5]float64{g, s, e}
	}
	return out, rows.Err()
}

// computeItemStatRows streams ItemSparse joined to Item (SubclassID) and decodes
// deterministic base item stats via recipes.DecodeItemStats.
// Returns rows (sorted by item_id, stat_type_id), count of items with >=1 output
// row, and skipped_unscored (items carrying at least one nonzero stat slot pair
// whose decode yielded no positive integer stat rows).
func computeItemStatRows(db *sql.DB) ([]itemStatRow, int, int, error) {
	randByLevel, err := loadRandPropPoints(db)
	if err != nil {
		return nil, 0, 0, err
	}
	sel := []string{
		"s.ID", "s.ItemLevel", "s.OverallQualityID", "s.InventoryType",
		"COALESCE(i.SubclassID, -1)",
		"COALESCE(s.ItemSquishEraID, 0)",
		"COALESCE(s.PlayerLevelToItemLevelCurveID, 0)",
		"COALESCE(s.ItemLevelOffsetCurveID, 0)",
	}
	for i := 0; i < 10; i++ {
		sel = append(sel, fmt.Sprintf("COALESCE(s.StatModifier_bonusStat_%d, -1)", i))
	}
	for i := 0; i < 10; i++ {
		sel = append(sel, fmt.Sprintf("COALESCE(s.StatPercentEditor_%d, 0)", i))
	}
	for i := 0; i < 10; i++ {
		sel = append(sel, fmt.Sprintf("COALESCE(s.StatPercentageOfSocket_%d, 0)", i))
	}
	q := `SELECT ` + strings.Join(sel, ", ") + ` FROM ItemSparse s LEFT JOIN Item i ON i.ID = s.ID ORDER BY s.ID`
	rows, err := db.Query(q)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("query ItemSparse: %w", err)
	}
	defer rows.Close()

	var out []itemStatRow
	itemsWithStats, skippedUnscored := 0, 0
	for rows.Next() {
		var itemID int64
		var in recipes.ItemStatInput
		dest := []any{&itemID, &in.ItemLevel, &in.OverallQualityID, &in.InventoryType, &in.SubClass,
			&in.ItemSquishEraID, &in.PlayerLevelToItemLevelCurveID, &in.ItemLevelOffsetCurveID}
		for i := 0; i < 10; i++ {
			dest = append(dest, &in.BonusStat[i])
		}
		for i := 0; i < 10; i++ {
			dest = append(dest, &in.StatPercentEditor[i])
		}
		for i := 0; i < 10; i++ {
			dest = append(dest, &in.StatPercentageOfSocket[i])
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, 0, 0, fmt.Errorf("scan ItemSparse: %w", err)
		}
		hasNonzeroPair := false
		for s := 0; s < 10; s++ {
			if in.BonusStat[s] >= 0 && in.StatPercentEditor[s] != 0 {
				hasNonzeroPair = true
				break
			}
		}
		good, sup, epic := [5]float64{}, [5]float64{}, [5]float64{}
		rr, hasLevel := randByLevel[in.ItemLevel]
		if hasLevel {
			good, sup, epic = rr[0], rr[1], rr[2]
		}
		pts, qOK := recipes.RandPropPointsForQuality(in.OverallQualityID, good, sup, epic)
		vals := recipes.DecodeItemStats(in, pts, hasLevel && qOK)
		if len(vals) == 0 {
			if hasNonzeroPair {
				skippedUnscored++
			}
			continue
		}
		itemsWithStats++
		for _, v := range vals {
			out = append(out, itemStatRow{
				itemID:         itemID,
				statTypeID:     v.StatTypeID,
				valueInt:       v.ValueInt,
				valueUnrounded: v.ValueUnrounded,
				spe:            v.StatPercentEditor,
				randPoints:     v.RandPropPoints,
				sourceField:    v.SourceField,
			})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, 0, 0, err
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].itemID != out[j].itemID {
			return out[i].itemID < out[j].itemID
		}
		return out[i].statTypeID < out[j].statTypeID
	})
	return out, itemsWithStats, skippedUnscored, nil
}

func applyItemStats(ctx context.Context, pool *pgxpool.Pool, rows []itemStatRow, sourceBuild string) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(context.Background())

	if _, err := tx.Exec(ctx, itemStatsMigrationSQL); err != nil {
		return fmt.Errorf("create item_stats sidecar: %w", err)
	}
	if _, err := tx.Exec(ctx, `TRUNCATE public.item_stats`); err != nil {
		return fmt.Errorf("truncate item_stats: %w", err)
	}
	copyRows := make([][]any, 0, len(rows))
	for _, r := range rows {
		copyRows = append(copyRows, []any{
			r.itemID, r.statTypeID, r.valueInt, r.valueUnrounded, r.spe,
			r.randPoints, r.sourceField, sourceBuild, sourceTableLabel,
		})
	}
	copied, err := tx.CopyFrom(ctx,
		pgx.Identifier{"public", "item_stats"},
		[]string{"item_id", "stat_type_id", "value_int", "value_unrounded", "stat_percent_editor", "rand_prop_points", "source_field", "source_build", "source_table"},
		pgx.CopyFromRows(copyRows))
	if err != nil {
		return fmt.Errorf("copy item_stats rows: %w", err)
	}
	if int(copied) != len(rows) {
		return fmt.Errorf("CopyFrom inserted %d rows, expected %d", copied, len(rows))
	}
	return tx.Commit(ctx)
}

func main() {
	dsnFlag := flag.String("dsn", "", "PostgreSQL DSN (default: NOTTHOTT_DSN or DATABASE_URL)")
	sqlitePath := flag.String("sqlite", "", "Pinned wowf client SQLite export path (required, opened read-only)")
	buildFlag := flag.String("build", defaultSourceBuild, "Pinned client build recorded in source_build")
	dryRun := flag.Bool("dry-run", false, "Compute and print counts only; do not write to PostgreSQL (default applies, matching inflightload)")
	flag.Parse()

	if strings.TrimSpace(*sqlitePath) == "" {
		log.Fatal("-sqlite is required (pinned wowf client SQLite path; no hardcoded default)")
	}
	// Match inflightload transaction convention: applies by default inside one
	// atomic transaction unless -dry-run is explicitly requested.
	db, err := sql.Open("sqlite", "file:"+*sqlitePath+"?mode=ro")
	if err != nil {
		log.Fatalf("open client sqlite read-only: %v", err)
	}
	defer db.Close()

	rows, itemsWithStats, skippedUnscored, err := computeItemStatRows(db)
	if err != nil {
		log.Fatalf("compute item stats: %v", err)
	}

	if *dryRun {
		fmt.Fprintln(os.Stderr, "itemstatsload: dry-run (no PostgreSQL writes)")
	} else {
		dsn := *dsnFlag
		if dsn == "" {
			dsn = platform.DefaultDSN()
		}
		if dsn == "" {
			log.Fatal("-dsn or NOTTHOTT_DSN is required (unless -dry-run)")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()
		pool, err := platform.OpenPool(ctx, dsn)
		if err != nil {
			log.Fatalf("open db pool: %v", err)
		}
		defer pool.Close()
		if err := applyItemStats(ctx, pool, rows, *buildFlag); err != nil {
			log.Fatalf("apply item stats: %v", err)
		}
	}

	fmt.Printf("itemstatsload: items_with_stats=%d stat_rows=%d skipped_unscored=%d\n", itemsWithStats, len(rows), skippedUnscored)
}
