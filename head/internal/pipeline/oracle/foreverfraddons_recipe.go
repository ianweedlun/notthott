package oracle

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	_ "modernc.org/sqlite"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pipeline/client"
)

// Wave-2 foreverfraddons recipe fill layer (additive-only, no rules_version
// bump).
//
// Source: the same sha256-pinned foreverfraddons/forever-db slice sqlite
// (commit 4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381, slice_build 2026-12-29,
// target_client_build 1.60.1.71542). Table `kv`, tbl='recipe' rows are keyed
// by the RECIPE SPELL id and carry `s` (skill line), `l` (learnable skill
// level), `y`/`g`/`r` (yellow/green/grey skill), `k` (origin of `l`: 1 trainer
// list, 2 Warcraft Wiki, missing = server DB), `m` (item made), `re`
// ({reagent_item_id: count} exact quantities), `t` (trainer NPC ids) and
// `i` (recipe-book item ids).
//
// Emits ONE `item_source` statement per held item with property `crafted_by`
// aggregating every recipe that makes that item (`recipes` sorted by
// recipe_spell_id ascending), join-gated to held `item` and `npc` entities.
// Skill-line display names come from the first-party client DB2 `SkillLine`
// table (DisplayName_lang, build 1.60.1.71619); an absent ID keeps the empty
// string and is never invented. Existing statements are never modified.
const (
	foreverRecipeSource        = trainerExactProvenanceTemplate + " / recipe"
	foreverSkillLineNameLayer  = "client SkillLine 1.60.1.71619"
	foreverSkillThresholdLabel = oracle2.ForeverSkillThresholdSource
)

// foreverSkillThreshold is one recipe spell's client SkillLineAbility
// yellow/grey skill-up breakpoints (TrivialSkillLineRankLow/High).
type foreverSkillThreshold struct {
	Yellow int64
	Grey   int64
}

// foreverSkillAbilityLookup is the pinned client SkillLineAbility lookup
// (Spell -> yellow/grey). Duplicate Spell rows (same values measured on the
// pinned build) resolve deterministically to the lowest SkillLineAbility ID.
type foreverSkillAbilityLookup struct {
	Rows                  int
	DistinctSpells        int
	DuplicateSpells       int
	ConflictingDuplicates int
	BySpell               map[int64]foreverSkillThreshold
}

// foreverRecipeReagent is one reagent entry in the crafted_by value envelope.
type foreverRecipeReagent struct {
	ItemID int64 `json:"item_id"`
	Count  int64 `json:"count"`
}

// foreverRecipeValueRecipe is one recipe entry in the crafted_by value envelope.
type foreverRecipeValueRecipe struct {
	RecipeSpellID        int64                  `json:"recipe_spell_id"`
	SkillLine            int64                  `json:"skill_line"`
	SkillLineName        string                 `json:"skill_line_name"`
	LearnableSkill       int64                  `json:"learnable_skill"`
	YellowSkill          int64                  `json:"yellow_skill"`
	GreySkill            int64                  `json:"grey_skill"`
	SkillThresholdSource string                 `json:"skill_threshold_source"`
	LearnableSkillSource string                 `json:"learnable_skill_source"`
	TrainerNPCIDs        []int64                `json:"trainer_npc_ids"`
	RecipeItemIDs        []int64                `json:"recipe_item_ids"`
	Reagents             []foreverRecipeReagent `json:"reagents"`
}

// foreverCraftedByValue is the item_source.crafted_by value_json envelope.
type foreverCraftedByValue struct {
	Recipes             []foreverRecipeValueRecipe `json:"recipes"`
	Count               int                        `json:"count"`
	Attribution         string                     `json:"attribution"`
	Source              string                     `json:"source"`
	TargetBuild         string                     `json:"target_build"`
	SliceBuild          string                     `json:"slice_build"`
	SourceCommit        string                     `json:"source_commit"`
	SkillLineNameSource string                     `json:"skill_line_name_source"`
}

// foreverRecipeEntry is one decoded recipe row (skill_line_name resolved from
// the client SkillLine map during decode; absent id -> "").
type foreverRecipeEntry struct {
	RecipeSpellID        int64
	SkillLine            int64
	SkillLineName        string
	LearnableSkill       int64
	YellowSkill          int64
	GreySkill            int64
	KBadge               int64
	LearnableSkillSource string
	ItemMade             int64
	TrainerNPCIDs        []int64
	RecipeItemIDs        []int64
	Reagents             []foreverRecipeReagent
}

// foreverRecipeDecoded is the decoded `recipe` table.
type foreverRecipeDecoded struct {
	TotalRows       int
	SkippedBadKey   int
	SkippedBadValue int
	SkippedBadMade  int
	BadReagents     int
	Entries         []foreverRecipeEntry
	// SkillAbilities is the first-party client SkillLineAbility lookup used to
	// attach client-verified yellow/grey breakpoints to emitted recipes.
	SkillAbilities *foreverSkillAbilityLookup
}

// foreverRecipeAccounting carries the join-gate reconciliation counts for the
// build log and tests.
type foreverRecipeAccounting struct {
	RecipeRows                int `json:"recipe_rows"`
	SkippedBadKey             int `json:"skipped_bad_key"`
	SkippedBadValue           int `json:"skipped_bad_value"`
	SkippedBadMade            int `json:"skipped_bad_made"`
	BadReagents               int `json:"bad_reagents"`
	RecipesEmitted            int `json:"recipes_emitted"`
	RecipesSkippedUnknownItem int `json:"recipes_skipped_unknown_item"`
	CraftedByItems            int `json:"crafted_by_items"`
	MultiRecipeItems          int `json:"multi_recipe_items"`
	ReagentEntriesValid       int `json:"reagent_entries_valid"`
	ReagentEntriesSkipped     int `json:"reagent_entries_skipped"`
	TrainerRefsValid          int `json:"trainer_refs_valid"`
	TrainerRefsSkipped        int `json:"trainer_refs_skipped"`
	RecipeItemRefsValid       int `json:"recipe_item_refs_valid"`
	RecipeItemRefsSkipped     int `json:"recipe_item_refs_skipped"`
	SkillThresholdsResolved   int `json:"skill_thresholds_resolved"`
	SkillThresholdMismatches  int `json:"skill_threshold_mismatches"`
}

// loadClientSkillLineNames reads ID -> DisplayName_lang from the pinned client
// DB2 SkillLine table. Missing/empty names stay absent (never invented).
func loadClientSkillLineNames(clientDBPath string) (map[int64]string, error) {
	if clientDBPath == "" {
		clientDBPath = client.DefaultClientDB
	}
	db, err := sql.Open("sqlite", "file:"+clientDBPath+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("open client db %s: %w", clientDBPath, err)
	}
	defer db.Close()
	rows, err := db.Query(`SELECT ID, DisplayName_lang FROM SkillLine`)
	if err != nil {
		return nil, fmt.Errorf("query client SkillLine: %w", err)
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var name sql.NullString
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		if id > 0 && name.Valid && strings.TrimSpace(name.String) != "" {
			out[id] = strings.TrimSpace(name.String)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// loadClientSkillAbilities reads recipe spell -> (yellow, grey) thresholds from
// the pinned client DB2 SkillLineAbility table (TrivialSkillLineRankLow = the
// yellow skill-up threshold, TrivialSkillLineRankHigh = the grey threshold).
// Rows are ordered by (Spell, ID) so duplicate Spell rows resolve
// deterministically to the lowest SkillLineAbility ID; conflicting duplicate
// values are counted (zero on the pinned build) and never silently merged.
func loadClientSkillAbilities(clientDBPath string) (*foreverSkillAbilityLookup, error) {
	if clientDBPath == "" {
		clientDBPath = client.DefaultClientDB
	}
	db, err := sql.Open("sqlite", "file:"+clientDBPath+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("open client db %s: %w", clientDBPath, err)
	}
	defer db.Close()
	rows, err := db.Query(`SELECT Spell, TrivialSkillLineRankLow, TrivialSkillLineRankHigh, ID FROM SkillLineAbility ORDER BY Spell, ID`)
	if err != nil {
		return nil, fmt.Errorf("query client SkillLineAbility: %w", err)
	}
	defer rows.Close()
	out := &foreverSkillAbilityLookup{BySpell: map[int64]foreverSkillThreshold{}}
	dupSeen := map[int64]bool{}
	for rows.Next() {
		var spell, yellow, grey, id sql.NullInt64
		if err := rows.Scan(&spell, &yellow, &grey, &id); err != nil {
			return nil, err
		}
		out.Rows++
		if !spell.Valid || spell.Int64 <= 0 {
			continue
		}
		th := foreverSkillThreshold{}
		if yellow.Valid {
			th.Yellow = yellow.Int64
		}
		if grey.Valid {
			th.Grey = grey.Int64
		}
		prev, exists := out.BySpell[spell.Int64]
		if !exists {
			out.BySpell[spell.Int64] = th
			continue
		}
		if !dupSeen[spell.Int64] {
			dupSeen[spell.Int64] = true
			out.DuplicateSpells++
		}
		if prev != th {
			out.ConflictingDuplicates++
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out.DistinctSpells = len(out.BySpell)
	return out, nil
}

func foreverLearnableSkillSource(k int64) string {
	switch k {
	case 1:
		return "trainer_observed"
	case 2:
		return "warcraft_wiki_forever"
	default:
		return "server_derived"
	}
}

func foreverDecodeInt64(raw json.RawMessage) (int64, bool) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return 0, false
	}
	var n int64
	if err := json.Unmarshal([]byte(trimmed), &n); err == nil {
		return n, true
	}
	var s string
	if err := json.Unmarshal([]byte(trimmed), &s); err == nil {
		if v, perr := strconv.ParseInt(strings.TrimSpace(s), 10, 64); perr == nil {
			return v, true
		}
	}
	return 0, false
}

func foreverDecodeInt64List(raw json.RawMessage) []int64 {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	var elems []json.RawMessage
	if err := json.Unmarshal([]byte(trimmed), &elems); err != nil {
		return nil
	}
	seen := map[int64]bool{}
	out := make([]int64, 0, len(elems))
	for _, el := range elems {
		v, ok := foreverDecodeInt64(el)
		if !ok || v <= 0 || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// decodeForeverFraddonsRecipes reads tbl='recipe' from the already verified
// sqlite handle, resolving skill-line names from the client map. Malformed
// rows are counted and skipped, never guessed.
func decodeForeverFraddonsRecipes(db *sql.DB, skillLineNames map[int64]string) (*foreverRecipeDecoded, error) {
	if db == nil {
		return nil, fmt.Errorf("foreverfraddons recipe: nil db handle")
	}
	doc := &foreverRecipeDecoded{}
	rows, err := db.Query(`SELECT entity_key, value_json FROM kv WHERE tbl = 'recipe' ORDER BY CAST(entity_key AS INTEGER), entity_key`)
	if err != nil {
		return nil, fmt.Errorf("query foreverfraddons recipe: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var key, raw string
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, err
		}
		doc.TotalRows++
		recipeSpellID, perr := strconv.ParseInt(strings.TrimSpace(key), 10, 64)
		if perr != nil || recipeSpellID <= 0 {
			doc.SkippedBadKey++
			continue
		}
		var obj struct {
			S  json.RawMessage            `json:"s"`
			L  json.RawMessage            `json:"l"`
			Y  json.RawMessage            `json:"y"`
			R  json.RawMessage            `json:"r"`
			K  json.RawMessage            `json:"k"`
			M  json.RawMessage            `json:"m"`
			Re map[string]json.RawMessage `json:"re"`
			T  json.RawMessage            `json:"t"`
			I  json.RawMessage            `json:"i"`
		}
		if err := json.Unmarshal([]byte(raw), &obj); err != nil {
			doc.SkippedBadValue++
			continue
		}
		made, ok := foreverDecodeInt64(obj.M)
		if !ok || made <= 0 {
			doc.SkippedBadMade++
			continue
		}
		entry := foreverRecipeEntry{RecipeSpellID: recipeSpellID, ItemMade: made}
		if v, ok := foreverDecodeInt64(obj.S); ok {
			entry.SkillLine = v
		}
		if v, ok := foreverDecodeInt64(obj.L); ok {
			entry.LearnableSkill = v
		}
		if v, ok := foreverDecodeInt64(obj.Y); ok {
			entry.YellowSkill = v
		}
		if v, ok := foreverDecodeInt64(obj.R); ok {
			entry.GreySkill = v
		}
		if v, ok := foreverDecodeInt64(obj.K); ok {
			entry.KBadge = v
		}
		entry.LearnableSkillSource = foreverLearnableSkillSource(entry.KBadge)
		if entry.SkillLine > 0 && skillLineNames != nil {
			entry.SkillLineName = skillLineNames[entry.SkillLine]
		}
		entry.TrainerNPCIDs = foreverDecodeInt64List(obj.T)
		entry.RecipeItemIDs = foreverDecodeInt64List(obj.I)
		// Reagents: exact integer quantities, sorted by item_id ascending.
		if len(obj.Re) > 0 {
			seen := map[int64]bool{}
			reagents := make([]foreverRecipeReagent, 0, len(obj.Re))
			for k, v := range obj.Re {
				itemID, perr := strconv.ParseInt(strings.TrimSpace(k), 10, 64)
				if perr != nil || itemID <= 0 || seen[itemID] {
					doc.BadReagents++
					continue
				}
				count, ok := foreverDecodeInt64(v)
				if !ok || count < 0 {
					doc.BadReagents++
					continue
				}
				seen[itemID] = true
				reagents = append(reagents, foreverRecipeReagent{ItemID: itemID, Count: count})
			}
			sort.Slice(reagents, func(i, j int) bool { return reagents[i].ItemID < reagents[j].ItemID })
			entry.Reagents = reagents
		}
		if entry.TrainerNPCIDs == nil {
			entry.TrainerNPCIDs = []int64{}
		}
		if entry.RecipeItemIDs == nil {
			entry.RecipeItemIDs = []int64{}
		}
		if entry.Reagents == nil {
			entry.Reagents = []foreverRecipeReagent{}
		}
		doc.Entries = append(doc.Entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(doc.Entries, func(i, j int) bool {
		if doc.Entries[i].ItemMade != doc.Entries[j].ItemMade {
			return doc.Entries[i].ItemMade < doc.Entries[j].ItemMade
		}
		return doc.Entries[i].RecipeSpellID < doc.Entries[j].RecipeSpellID
	})
	return doc, nil
}

// addForeverFraddonsRecipes emits additive item_source.crafted_by statements
// from the decoded recipe table, join-gated to held item and npc entities.
// Existing statements are never modified.
func addForeverFraddonsRecipes(b *builder, doc *foreverRecipeDecoded) (foreverRecipeAccounting, error) {
	var acct foreverRecipeAccounting
	if doc == nil {
		return acct, nil
	}
	if doc.SkillAbilities == nil || len(doc.SkillAbilities.BySpell) == 0 {
		return acct, fmt.Errorf("foreverfraddons recipe: missing client SkillLineAbility yellow/grey lookup")
	}
	heldItems := heldEntityIDSet(b.stmts, "item")
	heldNPCs := heldEntityIDSet(b.stmts, "npc")
	acct.RecipeRows = doc.TotalRows
	acct.SkippedBadKey = doc.SkippedBadKey
	acct.SkippedBadValue = doc.SkippedBadValue
	acct.SkippedBadMade = doc.SkippedBadMade
	acct.BadReagents = doc.BadReagents

	perItem := map[int64][]foreverRecipeValueRecipe{}
	for _, e := range doc.Entries {
		if !heldItems[e.ItemMade] {
			acct.RecipesSkippedUnknownItem++
			continue
		}
		// First-party client SkillLineAbility breakpoints (tier 0). A recipe
		// spell with no client row is a loud build error — never emitted with
		// unverified thresholds and never guessed from MinSkillLineRank.
		threshold, ok := doc.SkillAbilities.BySpell[e.RecipeSpellID]
		if !ok {
			return acct, fmt.Errorf("foreverfraddons recipe: recipe spell %d has no client SkillLineAbility row", e.RecipeSpellID)
		}
		if threshold.Yellow != e.YellowSkill || threshold.Grey != e.GreySkill {
			acct.SkillThresholdMismatches++
		}
		acct.SkillThresholdsResolved++
		rec := foreverRecipeValueRecipe{
			RecipeSpellID:        e.RecipeSpellID,
			SkillLine:            e.SkillLine,
			SkillLineName:        e.SkillLineName,
			LearnableSkill:       e.LearnableSkill,
			YellowSkill:          threshold.Yellow,
			GreySkill:            threshold.Grey,
			SkillThresholdSource: foreverSkillThresholdLabel,
			LearnableSkillSource: e.LearnableSkillSource,
			TrainerNPCIDs:        []int64{},
			RecipeItemIDs:        []int64{},
			Reagents:             []foreverRecipeReagent{},
		}
		for _, nid := range e.TrainerNPCIDs {
			if heldNPCs[nid] {
				rec.TrainerNPCIDs = append(rec.TrainerNPCIDs, nid)
				acct.TrainerRefsValid++
				continue
			}
			acct.TrainerRefsSkipped++
		}
		sort.Slice(rec.TrainerNPCIDs, func(i, j int) bool { return rec.TrainerNPCIDs[i] < rec.TrainerNPCIDs[j] })
		for _, rid := range e.RecipeItemIDs {
			if heldItems[rid] {
				rec.RecipeItemIDs = append(rec.RecipeItemIDs, rid)
				acct.RecipeItemRefsValid++
				continue
			}
			acct.RecipeItemRefsSkipped++
		}
		sort.Slice(rec.RecipeItemIDs, func(i, j int) bool { return rec.RecipeItemIDs[i] < rec.RecipeItemIDs[j] })
		for _, rg := range e.Reagents {
			if !heldItems[rg.ItemID] {
				acct.ReagentEntriesSkipped++
				continue
			}
			rec.Reagents = append(rec.Reagents, rg)
			acct.ReagentEntriesValid++
		}
		sort.Slice(rec.Reagents, func(i, j int) bool { return rec.Reagents[i].ItemID < rec.Reagents[j].ItemID })
		perItem[e.ItemMade] = append(perItem[e.ItemMade], rec)
		acct.RecipesEmitted++
	}

	itemIDs := make([]int64, 0, len(perItem))
	for iid := range perItem {
		itemIDs = append(itemIDs, iid)
	}
	sort.Slice(itemIDs, func(i, j int) bool { return itemIDs[i] < itemIDs[j] })
	for _, itemID := range itemIDs {
		recipes := perItem[itemID]
		sort.Slice(recipes, func(i, j int) bool { return recipes[i].RecipeSpellID < recipes[j].RecipeSpellID })
		val := foreverCraftedByValue{
			Recipes:             recipes,
			Count:               len(recipes),
			Attribution:         foreverFillsAttribution,
			Source:              foreverRecipeSource,
			TargetBuild:         foreverFillsTargetBuild,
			SliceBuild:          foreverFillsSliceBuild,
			SourceCommit:        foreverFillsSourceCommit,
			SkillLineNameSource: foreverSkillLineNameLayer,
		}
		if err := b.addBaseLayer("item_source", itemID, "crafted_by", val, foreverFillsLayer, foreverRecipeSource); err != nil {
			return acct, err
		}
		acct.CraftedByItems++
		if len(recipes) > 1 {
			acct.MultiRecipeItems++
		}
	}

	fmt.Fprintf(os.Stderr,
		"foreverfraddons recipe layer: rows=%d -> crafted_by items=%d (multi-recipe images=%d, recipes emitted=%d, skipped unknown item=%d, bad key/value/made=%d/%d/%d, bad reagents=%d; trainer refs valid=%d skipped=%d; recipe-item refs valid=%d skipped=%d; reagent entries valid=%d skipped=%d; client SkillLineAbility rows=%d distinct=%d dup spells=%d conflicting dup=%d; thresholds resolved=%d recipe mismatch=%d)\n",
		acct.RecipeRows, acct.CraftedByItems, acct.MultiRecipeItems, acct.RecipesEmitted,
		acct.RecipesSkippedUnknownItem, acct.SkippedBadKey, acct.SkippedBadValue, acct.SkippedBadMade,
		acct.BadReagents, acct.TrainerRefsValid, acct.TrainerRefsSkipped,
		acct.RecipeItemRefsValid, acct.RecipeItemRefsSkipped,
		acct.ReagentEntriesValid, acct.ReagentEntriesSkipped,
		doc.SkillAbilities.Rows, doc.SkillAbilities.DistinctSpells, doc.SkillAbilities.DuplicateSpells,
		doc.SkillAbilities.ConflictingDuplicates, acct.SkillThresholdsResolved, acct.SkillThresholdMismatches)
	return acct, nil
}

// foreverFillsAttribution mirrors foreverdb.SourceAttribution without an
// import cycle; kept in one place for the recipe envelope.
const foreverFillsAttribution = oracle2.ForeverFraddonsAttribution
