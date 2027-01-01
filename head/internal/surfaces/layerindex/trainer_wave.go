package layerindex

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// trainerSkillLineLabelForIDWithNames returns a human label for a skill_line
// ID. It never returns a bare digit-only string: known IDs map to their
// held SkillLine name (read from the PostgreSQL Assertion Ledger), unknown
// positive IDs fall back to "Class spell", and non-positive IDs fall back
// to "—".
func trainerSkillLineLabelForIDWithNames(id int64, names map[int64]string) string {
	if id <= 0 {
		return "—"
	}
	if name, ok := names[id]; ok {
		return name
	}
	return "Class spell"
}

// trainerSkillLineLabelWithNames normalizes a raw skill_line value (int64,
// float64, numeric string, or a human string such as "Cooking") to a clean
// label using the supplied Ledger skill-line name dictionary.
// Digit-only values are never returned outside provenance drawers.
func trainerSkillLineLabelWithNames(v any, names map[int64]string) string {
	if id, ok := anyInt64OK(v); ok {
		// A string value that anyInt64OK parsed is digit-only by
		// construction; treat it exactly like the numeric ID.
		return trainerSkillLineLabelForIDWithNames(id, names)
	}
	if s := strings.TrimSpace(anyString(v)); s != "" {
		if isAllDigits(s) {
			return "Class spell"
		}
		return s
	}
	return "—"
}

// querySkillLineNames reads client SkillLine names from the PostgreSQL
// Assertion Ledger (kind='skill_line', property='name',
// origin_key='client-db2-skill-line', rank='preferred', layer='client'), keyed by
// SkillLine ID. When ids is non-empty the lookup is an indexed
// entity_id = ANY(...) point lookup; empty ids loads the full (small)
// label dictionary.
func querySkillLineNames(ctx context.Context, pool *pgxpool.Pool, ids []int64) (map[int64]string, error) {
	if pool == nil {
		return nil, nil
	}
	const baseSQL = `SELECT entity_id, value_json #>> '{}' FROM public.statement_assertions WHERE kind = 'skill_line' AND property = 'name' AND origin_key = 'client-db2-skill-line' AND rank = 'preferred' AND layer = 'client'`
	var (
		rows pgx.Rows
		qerr error
	)
	if len(ids) == 0 {
		pgRows, err := pool.Query(ctx, baseSQL)
		rows, qerr = pgRows, err
	} else {
		idStrs := make([]string, 0, len(ids))
		for _, id := range ids {
			idStrs = append(idStrs, strconv.FormatInt(id, 10))
		}
		pgRows, err := pool.Query(ctx, baseSQL+` AND entity_id = ANY($1::text[])`, idStrs)
		rows, qerr = pgRows, err
	}
	if qerr != nil {
		return nil, fmt.Errorf("query skill line names: %w", qerr)
	}
	defer rows.Close()
	names := map[int64]string{}
	for rows.Next() {
		var entityID, name string
		if err := rows.Scan(&entityID, &name); err != nil {
			return nil, fmt.Errorf("scan skill line names: %w", err)
		}
		if id, perr := strconv.ParseInt(strings.TrimSpace(entityID), 10, 64); perr == nil {
			names[id] = name
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("skill line name rows: %w", err)
	}
	return names, nil
}

// skillNamesForTrainer batch-loads Ledger SkillLine names for the distinct
// skill_line IDs in core's class-trainer spells. On any failure it logs and
// returns nil so labels fall back to "Class spell" rather than failing the
// trainer page.
func skillNamesForTrainer(ctx context.Context, pool *pgxpool.Pool, core *oracle2.TrainerRecordCore) map[int64]string {
	if pool == nil || core == nil {
		return nil
	}
	seen := map[int64]bool{}
	var ids []int64
	if ct := anyMap(core.ClassTrainer); ct != nil {
		for _, s := range anyMapSlice(ct["spells"]) {
			if sid, ok := anyInt64OK(s["skill_line"]); ok && sid > 0 && !seen[sid] {
				seen[sid] = true
				ids = append(ids, sid)
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	names, err := querySkillLineNames(ctx, pool, ids)
	if err != nil {
		log.Printf("trainer detail skill line names: %v", err)
		return nil
	}
	return names
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// TrainerReagentVM is one reagent of a crafted item on a profession recipe.
type TrainerReagentVM struct {
	ItemID int64
	Name   string
	Count  int64
}

// TrainerCraftedVM is the crafted_by enrichment for one recipe spell:
// the item it crafts, its profession skill line, and its reagents.
type TrainerCraftedVM struct {
	ItemID        int64
	SkillLine     int64
	SkillLineName string
	Reagents      []TrainerReagentVM
}

// trainerRecipeSpellIDs collects the distinct recipe spell IDs shown in the
// trainer-set tables of vm.
func trainerRecipeSpellIDs(vm *TrainerDetailVM) []int64 {
	seen := map[int64]bool{}
	var ids []int64
	for _, st := range vm.TrainerSets {
		for _, rc := range st.Recipes {
			if rc.SpellID > 0 && !seen[rc.SpellID] {
				seen[rc.SpellID] = true
				ids = append(ids, rc.SpellID)
			}
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// applyTrainerCrafted fills crafted-item/reagent/profession fields on vm
// from a pre-fetched recipe-spell -> crafted map. itemNames resolves item
// IDs (crafted items and reagents) to display names; a missing name falls
// back to a clean label, never a bare ID inside the link text.
func applyTrainerCrafted(vm *TrainerDetailVM, crafted map[int64]TrainerCraftedVM, itemNames map[int64]string) {
	if vm == nil || len(crafted) == 0 {
		return
	}
	for si := range vm.TrainerSets {
		st := &vm.TrainerSets[si]
		professions := map[string]bool{}
		for ri := range st.Recipes {
			rc := &st.Recipes[ri]
			c, ok := crafted[rc.SpellID]
			if !ok || c.ItemID <= 0 {
				continue
			}
			rc.CraftedItemID = c.ItemID
			rc.CraftedItemName = itemDisplayName(itemNames, c.ItemID)
			rc.SkillLineName = c.SkillLineName
			for _, rg := range c.Reagents {
				if rg.ItemID <= 0 {
					continue
				}
				rc.Reagents = append(rc.Reagents, TrainerReagentVM{
					ItemID: rg.ItemID,
					Name:   itemDisplayName(itemNames, rg.ItemID),
					Count:  rg.Count,
				})
			}
			if name := strings.TrimSpace(c.SkillLineName); name != "" {
				professions[name] = true
			}
		}
		if len(professions) > 0 {
			names := make([]string, 0, len(professions))
			for name := range professions {
				names = append(names, name)
			}
			sort.Strings(names)
			st.Profession = strings.Join(names, " · ")
		}
	}
}

func itemDisplayName(names map[int64]string, id int64) string {
	if name := strings.TrimSpace(names[id]); name != "" {
		return name
	}
	return "Crafted item"
}

// queryTrainerCrafted batch-loads crafted_by enrichment for the given
// recipe spell IDs: one query over item_source.crafted_by statements
// (filtered by recipe_spell_id inside the payload), plus one batch
// item-name lookup for crafted items and their reagents. No N+1.
func queryTrainerCrafted(ctx context.Context, pool *pgxpool.Pool, spellIDs []int64) (map[int64]TrainerCraftedVM, map[int64]string, error) {
	crafted := map[int64]TrainerCraftedVM{}
	names := map[int64]string{}
	if pool == nil || len(spellIDs) == 0 {
		return crafted, names, nil
	}
	idStrs := make([]string, 0, len(spellIDs))
	for _, id := range spellIDs {
		idStrs = append(idStrs, strconv.FormatInt(id, 10))
	}
	rows, err := pool.Query(ctx, `
SELECT entity_id, value_json::text
  FROM public.statements
 WHERE kind = 'item_source' AND property = 'crafted_by'
   AND EXISTS (SELECT 1 FROM jsonb_array_elements(value_json->'recipes') r
                WHERE (r->>'recipe_spell_id') = ANY($1::text[]))`, idStrs)
	if err != nil {
		return nil, nil, fmt.Errorf("query trainer crafted_by: %w", err)
	}
	defer rows.Close()
	itemIDSet := map[int64]bool{}
	for rows.Next() {
		var entityID, raw string
		if err := rows.Scan(&entityID, &raw); err != nil {
			return nil, nil, fmt.Errorf("scan trainer crafted_by: %w", err)
		}
		itemID, perr := strconv.ParseInt(strings.TrimSpace(entityID), 10, 64)
		if perr != nil || itemID <= 0 {
			continue
		}
		held, ok := oracle2.ParseCraftedByValue(raw)
		if !ok {
			continue
		}
		for _, rec := range held.Recipes {
			if _, dup := crafted[rec.RecipeSpellID]; dup {
				continue
			}
			skillName := strings.TrimSpace(rec.SkillLineName)
			c := TrainerCraftedVM{
				ItemID:        itemID,
				SkillLine:     rec.SkillLine,
				SkillLineName: skillName,
			}
			for _, rg := range rec.Reagents {
				if rg.ItemID <= 0 {
					continue
				}
				c.Reagents = append(c.Reagents, TrainerReagentVM{ItemID: rg.ItemID, Count: rg.Count})
				itemIDSet[rg.ItemID] = true
			}
			crafted[rec.RecipeSpellID] = c
			itemIDSet[itemID] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("trainer crafted_by rows: %w", err)
	}
	rows.Close()

	// Fill any missing SkillLine names from the Assertion Ledger in one
	// indexed batch lookup. A Ledger failure degrades to the held recipe
	// name (possibly empty) rather than dropping all crafted enrichment.
	missingSkillIDs := map[int64]bool{}
	for _, c := range crafted {
		if c.SkillLineName == "" && c.SkillLine > 0 {
			missingSkillIDs[c.SkillLine] = true
		}
	}
	if len(missingSkillIDs) > 0 {
		missingIDs := make([]int64, 0, len(missingSkillIDs))
		for id := range missingSkillIDs {
			missingIDs = append(missingIDs, id)
		}
		skillNames, skillErr := querySkillLineNames(ctx, pool, missingIDs)
		if skillErr != nil {
			log.Printf("trainer crafted skill line names: %v", skillErr)
		} else {
			for spellID, c := range crafted {
				if c.SkillLineName == "" {
					if name, ok := skillNames[c.SkillLine]; ok {
						c.SkillLineName = name
						crafted[spellID] = c
					}
				}
			}
		}
	}

	if len(itemIDSet) == 0 {
		return crafted, names, nil
	}
	nameIDs := make([]string, 0, len(itemIDSet))
	for id := range itemIDSet {
		nameIDs = append(nameIDs, strconv.FormatInt(id, 10))
	}
	sort.Strings(nameIDs)
	nameRows, err := pool.Query(ctx, `
SELECT entity_id, value_json #>> '{}'
  FROM public.statements
 WHERE kind = 'item' AND property = 'name' AND entity_id = ANY($1::text[])`, nameIDs)
	if err != nil {
		return nil, nil, fmt.Errorf("query trainer crafted item names: %w", err)
	}
	defer nameRows.Close()
	for nameRows.Next() {
		var entityID, name string
		if err := nameRows.Scan(&entityID, &name); err != nil {
			return nil, nil, fmt.Errorf("scan trainer crafted item names: %w", err)
		}
		if id, perr := strconv.ParseInt(strings.TrimSpace(entityID), 10, 64); perr == nil {
			names[id] = name
		}
	}
	if err := nameRows.Err(); err != nil {
		return nil, nil, fmt.Errorf("trainer crafted item name rows: %w", err)
	}
	return crafted, names, nil
}

// enrichTrainerDetailCrafted loads and applies crafted enrichment for vm.
// Failures are logged and leave the page un-enriched rather than failing
// the whole trainer record.
func enrichTrainerDetailCrafted(ctx context.Context, pool *pgxpool.Pool, vm *TrainerDetailVM) {
	crafted, names, err := queryTrainerCrafted(ctx, pool, trainerRecipeSpellIDs(vm))
	if err != nil {
		log.Printf("trainer detail crafted enrichment: %v", err)
		return
	}
	applyTrainerCrafted(vm, crafted, names)
}
