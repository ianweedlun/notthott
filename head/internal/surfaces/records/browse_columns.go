package records

import (
	"context"
	"database/sql"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/jackc/pgx/v5/pgxpool"
)

// fillNPCBrowseLevels fills LevelText for NPC browse rows. The oracle stores
// npc.level as a [min,max] JSON array, so BrowseRow.Level is nil for NPCs;
// this batches one read-only lookup per page and formats through the same
// render.FormatNPCLevelDisplay helper the record detail page uses.
func fillNPCBrowseLevels(ctx context.Context, pool *pgxpool.Pool, items []BrowseItem) {
	if pool == nil || len(items) == 0 {
		return
	}
	need := make([]string, 0, len(items))
	for i := range items {
		if items[i].LevelText == "" {
			need = append(need, items[i].ID)
		}
	}
	if len(need) == 0 {
		return
	}
	qctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	rows, err := pool.Query(qctx,
		`SELECT entity_id, value_json::text FROM public.v_field_provenance WHERE kind = 'npc' AND property = 'level' AND entity_id = ANY($1::text[])`,
		need)
	if err != nil {
		return
	}
	defer rows.Close()
	levels := make(map[string]string, len(need))
	for rows.Next() {
		var id, raw string
		if err := rows.Scan(&id, &raw); err != nil {
			return
		}
		if txt, ok := render.FormatNPCLevelDisplay(raw); ok {
			levels[id] = txt
		}
	}
	if rows.Err() != nil {
		return
	}
	for i := range items {
		if items[i].LevelText == "" {
			if txt := levels[items[i].ID]; txt != "" {
				items[i].LevelText = txt
			}
		}
	}
}

// fillSpellBrowseLevels fills LevelText for spell browse rows from the pinned
// client SpellLevels table (same read-only source and DifficultyID=0 ordering
// as the record detail page's Learn level field). Missing rows stay empty and
// render as an em dash.
func fillSpellBrowseLevels(ctx context.Context, items []BrowseItem) {
	if len(items) == 0 {
		return
	}
	ids := make([]int64, 0, len(items))
	rowOf := make(map[int64]int, len(items))
	for i := range items {
		if items[i].LevelText != "" {
			continue
		}
		id, err := strconv.ParseInt(strings.TrimSpace(items[i].ID), 10, 64)
		if err != nil || id <= 0 {
			continue
		}
		if _, ok := rowOf[id]; !ok {
			rowOf[id] = i
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return
	}
	abs, err := filepath.Abs(oracle2.ClientSpellDBPath())
	if err != nil {
		return
	}
	u := url.URL{Scheme: "file", Path: abs}
	db, err := sql.Open("sqlite", u.String()+"?mode=ro")
	if err != nil {
		return
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	qctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := db.PingContext(qctx); err != nil {
		return
	}
	ph := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		ph[i] = "?"
		args[i] = id
	}
	rows, err := db.QueryContext(qctx,
		`SELECT SpellID, SpellLevel FROM SpellLevels WHERE SpellID IN (`+strings.Join(ph, ",")+`) ORDER BY CASE WHEN DifficultyID = 0 THEN 0 ELSE 1 END, ID`,
		args...)
	if err != nil {
		return
	}
	defer rows.Close()
	seen := make(map[int64]bool, len(ids))
	for rows.Next() {
		var spellID, level int64
		if err := rows.Scan(&spellID, &level); err != nil {
			return
		}
		if seen[spellID] {
			continue
		}
		seen[spellID] = true
		items[rowOf[spellID]].LevelText = strconv.FormatInt(level, 10)
	}
}
