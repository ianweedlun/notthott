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

// Wave-2 foreverfraddons recipe-book teaching fill layer (additive-only, no
// rules_version bump).
//
// Source: the same sha256-pinned foreverfraddons/forever-db slice sqlite
// (commit 4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381, slice_build 2026-12-29,
// target_client_build 1.60.1.71542). Table `kv`, tbl='recipe' rows are keyed
// by the RECIPE SPELL id and carry `i` (recipe-book item ids that teach the
// recipe).
//
// Emits ONE additive `item` statement per held recipe-book item with property
// `recipe_teaches` (sorted unique spell ids, client cross-checked). Every
// (book_item, recipe_spell) pair must pass THREE gates before emission:
//
//  1. the book item is a held `item` entity (PG entity existence),
//  2. the recipe spell is a held `spell` entity (PG entity existence), and
//  3. the exact pair is present in the first-party client ItemEffect join
//     `ItemXItemEffect x JOIN ItemEffect e ON e.ID = x.ItemEffectID WHERE
//     e.TriggerType = 6` on the pinned client build 1.60.1.71619.
//
// A pair failing any gate is skipped and counted, never guessed. Existing
// statements (including the rules-v1.6 `learned_from_items` availability gate
// and its zero-source item 3090 exclusion) are never modified.
const (
	foreverRecipeTeachSource        = trainerExactProvenanceTemplate + " / recipe.i"
	foreverRecipeTeachLayer         = foreverFillsLayer
	foreverRecipeTeachCorroboration = "all spell_ids verified in client ItemEffect TriggerType=6 on 1.60.1.71619"
)

// foreverRecipeTeachesValue is the item.recipe_teaches value_json envelope.
type foreverRecipeTeachesValue struct {
	SpellIDs            []int64 `json:"spell_ids"`
	Count               int     `json:"count"`
	Attribution         string  `json:"attribution"`
	Source              string  `json:"source"`
	TargetBuild         string  `json:"target_build"`
	SliceBuild          string  `json:"slice_build"`
	ClientCorroboration string  `json:"client_corroboration"`
}

// foreverRecipeTeachPair is one decoded (recipe-book item, recipe spell) pair
// from tbl='recipe' `i` fields.
type foreverRecipeTeachPair struct {
	BookItemID    int64
	RecipeSpellID int64
}

// foreverRecipeTeachDecoded is the decoded recipe-book teaching edge set.
type foreverRecipeTeachDecoded struct {
	TotalRows       int
	SkippedBadKey   int
	SkippedBadValue int
	RawPairCount    int
	DuplicatePairs  int
	Pairs           []foreverRecipeTeachPair
}

// foreverRecipeTeachAccounting carries the join-gate reconciliation counts for
// the build log and tests. On the pinned slice:
//
//	raw_recipe_i_pairs = emitted_pairs + skipped_item_entity +
//	                     skipped_spell_entity + skipped_client_crosscheck +
//	                     duplicate_pairs
//
// and emitted_statements == distinct book items with >=1 emitted pair.
type foreverRecipeTeachAccounting struct {
	RecipeRows              int        `json:"recipe_rows"`
	SkippedBadKey           int        `json:"skipped_bad_key"`
	SkippedBadValue         int        `json:"skipped_bad_value"`
	DuplicatePairs          int        `json:"duplicate_pairs"`
	RawPairs                int        `json:"raw_recipe_i_pairs"`
	SkippedItemEntity       int        `json:"skipped_item_entity"`
	SkippedSpellEntity      int        `json:"skipped_spell_entity"`
	SkippedClientCrosscheck int        `json:"skipped_client_crosscheck"`
	EmittedPairs            int        `json:"emitted_pairs"`
	EmittedStatements       int        `json:"emitted_statements"`
	SkippedItemIDs          []int64    `json:"skipped_item_entity_ids,omitempty"`
	SkippedSpellIDs         []int64    `json:"skipped_spell_entity_ids,omitempty"`
	SkippedClientPairs      [][2]int64 `json:"skipped_client_pairs,omitempty"`
}

// clientItemTeachPairs is the set of exact (item, spell) teaching pairs from
// the pinned client ItemXItemEffect/ItemEffect TriggerType=6 join.
type clientItemTeachPairs struct {
	PairCount int
	Distinct  int
	Pairs     map[[2]int64]bool
}

// decodeForeverFraddonsRecipeTeaches reads the `i` recipe-book item lists from
// every tbl='recipe' row (independent of the `m` crafted-item field: recipes
// with a missing/bad `m` still carry recipe-book teaching pairs). Malformed
// rows are counted and skipped, never guessed.
func decodeForeverFraddonsRecipeTeaches(db *sql.DB) (*foreverRecipeTeachDecoded, error) {
	if db == nil {
		return nil, fmt.Errorf("foreverfraddons recipe teaches: nil db handle")
	}
	doc := &foreverRecipeTeachDecoded{}
	rows, err := db.Query(`SELECT entity_key, value_json FROM kv WHERE tbl = 'recipe' ORDER BY CAST(entity_key AS INTEGER), entity_key`)
	if err != nil {
		return nil, fmt.Errorf("query foreverfraddons recipe.teaches: %w", err)
	}
	defer rows.Close()
	seen := map[[2]int64]bool{}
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
		var obj map[string]json.RawMessage
		if err := json.Unmarshal([]byte(raw), &obj); err != nil {
			doc.SkippedBadValue++
			continue
		}
		rawI, ok := obj["i"]
		if !ok {
			continue
		}
		books := foreverDecodeInt64List(rawI)
		for _, bookID := range books {
			doc.RawPairCount++
			pair := foreverRecipeTeachPair{BookItemID: bookID, RecipeSpellID: recipeSpellID}
			pk := [2]int64{bookID, recipeSpellID}
			if seen[pk] {
				doc.DuplicatePairs++
				continue
			}
			seen[pk] = true
			doc.Pairs = append(doc.Pairs, pair)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(doc.Pairs, func(i, j int) bool {
		if doc.Pairs[i].BookItemID != doc.Pairs[j].BookItemID {
			return doc.Pairs[i].BookItemID < doc.Pairs[j].BookItemID
		}
		return doc.Pairs[i].RecipeSpellID < doc.Pairs[j].RecipeSpellID
	})
	return doc, nil
}

// loadClientItemTeachPairs reads the exact first-party client teaching pairs
// from ItemXItemEffect/ItemEffect (TriggerType=6, spell taught by item) on the
// pinned client sqlite. Read-only.
func loadClientItemTeachPairs(clientDBPath string) (*clientItemTeachPairs, error) {
	if clientDBPath == "" {
		clientDBPath = client.DefaultClientDB
	}
	db, err := sql.Open("sqlite", "file:"+clientDBPath+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("open client db %s: %w", clientDBPath, err)
	}
	defer db.Close()
	rows, err := db.Query(`SELECT x.ItemID, e.SpellID
  FROM ItemXItemEffect x JOIN ItemEffect e ON e.ID = x.ItemEffectID
 WHERE e.TriggerType = 6`)
	if err != nil {
		return nil, fmt.Errorf("query client ItemEffect TriggerType=6: %w", err)
	}
	defer rows.Close()
	out := &clientItemTeachPairs{Pairs: map[[2]int64]bool{}}
	for rows.Next() {
		var itemID, spellID sql.NullInt64
		if err := rows.Scan(&itemID, &spellID); err != nil {
			return nil, err
		}
		out.PairCount++
		if !itemID.Valid || !spellID.Valid || itemID.Int64 <= 0 || spellID.Int64 <= 0 {
			continue
		}
		out.Pairs[[2]int64{itemID.Int64, spellID.Int64}] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out.Distinct = len(out.Pairs)
	return out, nil
}

// addForeverFraddonsRecipeTeaches emits additive item.recipe_teaches statements
// from the decoded recipe `i` lists, join-gated to held item/spell entities and
// exact client ItemEffect TriggerType=6 pair membership. Existing statements
// are never modified.
func addForeverFraddonsRecipeTeaches(b *builder, doc *foreverRecipeTeachDecoded, clientPairs *clientItemTeachPairs) (foreverRecipeTeachAccounting, error) {
	var acct foreverRecipeTeachAccounting
	if doc == nil {
		return acct, nil
	}
	heldItems := heldEntityIDSet(b.stmts, "item")
	heldSpells := heldEntityIDSet(b.stmts, "spell")
	acct.RecipeRows = doc.TotalRows
	acct.SkippedBadKey = doc.SkippedBadKey
	acct.SkippedBadValue = doc.SkippedBadValue
	acct.DuplicatePairs = doc.DuplicatePairs
	acct.RawPairs = doc.RawPairCount

	perBook := map[int64]map[int64]bool{}
	skippedItemIDs := map[int64]bool{}
	skippedSpellIDs := map[int64]bool{}
	for _, pair := range doc.Pairs {
		if !heldItems[pair.BookItemID] {
			acct.SkippedItemEntity++
			skippedItemIDs[pair.BookItemID] = true
			acct.SkippedItemIDs = append(acct.SkippedItemIDs, pair.BookItemID)
			continue
		}
		if !heldSpells[pair.RecipeSpellID] {
			acct.SkippedSpellEntity++
			skippedSpellIDs[pair.RecipeSpellID] = true
			acct.SkippedSpellIDs = append(acct.SkippedSpellIDs, pair.RecipeSpellID)
			continue
		}
		if clientPairs == nil || !clientPairs.Pairs[[2]int64{pair.BookItemID, pair.RecipeSpellID}] {
			acct.SkippedClientCrosscheck++
			acct.SkippedClientPairs = append(acct.SkippedClientPairs, [2]int64{pair.BookItemID, pair.RecipeSpellID})
			continue
		}
		if perBook[pair.BookItemID] == nil {
			perBook[pair.BookItemID] = map[int64]bool{}
		}
		perBook[pair.BookItemID][pair.RecipeSpellID] = true
		acct.EmittedPairs++
	}
	sort.Slice(acct.SkippedItemIDs, func(i, j int) bool { return acct.SkippedItemIDs[i] < acct.SkippedItemIDs[j] })
	sort.Slice(acct.SkippedSpellIDs, func(i, j int) bool { return acct.SkippedSpellIDs[i] < acct.SkippedSpellIDs[j] })

	bookIDs := make([]int64, 0, len(perBook))
	for id := range perBook {
		bookIDs = append(bookIDs, id)
	}
	sort.Slice(bookIDs, func(i, j int) bool { return bookIDs[i] < bookIDs[j] })
	for _, bookID := range bookIDs {
		spellSet := perBook[bookID]
		spellIDs := make([]int64, 0, len(spellSet))
		for sid := range spellSet {
			spellIDs = append(spellIDs, sid)
		}
		sort.Slice(spellIDs, func(i, j int) bool { return spellIDs[i] < spellIDs[j] })
		val := foreverRecipeTeachesValue{
			SpellIDs:            spellIDs,
			Count:               len(spellIDs),
			Attribution:         foreverFillsAttribution,
			Source:              foreverRecipeTeachSource,
			TargetBuild:         foreverFillsTargetBuild,
			SliceBuild:          foreverFillsSliceBuild,
			ClientCorroboration: foreverRecipeTeachCorroboration,
		}
		if err := b.addBaseLayer("item", bookID, "recipe_teaches", val, foreverRecipeTeachLayer, foreverRecipeTeachSource); err != nil {
			return acct, err
		}
		acct.EmittedStatements++
	}

	clientDistinct := 0
	if clientPairs != nil {
		clientDistinct = clientPairs.Distinct
	}
	fmt.Fprintf(os.Stderr,
		"foreverfraddons recipe.teaches layer: rows=%d bad key/value=%d/%d raw_pairs=%d dup_pairs=%d -> emitted_statements=%d emitted_pairs=%d (skipped item entity=%d %v, spell entity=%d %v, client crosscheck=%d %v; client TriggerType=6 distinct pairs=%d)\n",
		acct.RecipeRows, acct.SkippedBadKey, acct.SkippedBadValue, acct.RawPairs, acct.DuplicatePairs,
		acct.EmittedStatements, acct.EmittedPairs,
		acct.SkippedItemEntity, acct.SkippedItemIDs,
		acct.SkippedSpellEntity, acct.SkippedSpellIDs,
		acct.SkippedClientCrosscheck, acct.SkippedClientPairs,
		clientDistinct)
	return acct, nil
}

// Compile-time guard that the shared reader type stays in oracle2.
var _ = oracle2.ForeverFraddonsAttribution
