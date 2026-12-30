package search

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// Search result ranking for the /search surface (fresh-eyes P0-8).
//
// The shared oracle2.MergeSearchHits ordering puts kind order ahead of match
// tier, so cross-kind substring hits (items) outrank exact-name hits of other
// kinds (spells, NPCs). This file re-ranks the candidate hits the search
// querier already returned, tier-first:
//
//	exact ID > exact name (incl. comma-subtitle base) > prefix > substring/typo
//
// Within the exact-name tier the existing kind order breaks ties (so an item
// and a spell sharing an exact name keep the item first), deprecated rows are
// demoted, and exact-name spell ties sort by their data-driven rank
// (statements property "subtext" -> "Rank N"), lowest rank first, then ID.
//
// Only the /search page uses this re-rank; /api/v1/search and the omni-box
// dropdown call oracle2.SearchEntities directly (out of this package's scope).

var (
	// spellRankPattern matches the rank subtext carried by spell statements,
	// e.g. "Rank 1". Non-rank subtext values ("Passive", "Expert", "") are
	// ignored: no rank label is invented for spells that have no rank.
	spellRankPattern = regexp.MustCompile(`(?i)^\s*rank\s+(\d+)\s*$`)

	// deprecatedSuffixPattern matches a trailing DEPRECATED token in a record
	// name, either bare ("Name DEPRECATED") or bracketed ("Name [DEPRECATED]").
	deprecatedSuffixPattern = regexp.MustCompile(`(?i)\s*(?:\[\s*deprecated\s*\]|deprecated)\s*$`)
)

// searchNormalizeName lowercases and trims a display name for comparison.
func searchNormalizeName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// searchMatchTier classifies a hit against the normalized query:
//
//	-1 exact ID (oracle2 SearchHit.Tier == 4)
//	 0 exact name
//	 1 prefix
//	 2 substring / typo / anything else
//
// The exact-name tier also accepts a comma-delimited subtitle base: a name
// like "Thunderfury, Blessed Blade of the Windseeker" matches the query
// "Thunderfury" exactly at its base name. That keeps iconic comma-titled
// records (Thunderfury) in the top tier alongside bare exact-name spells
// while ordinary prefix/substring names ("Tome of Frostbolt") stay below.
func searchMatchTier(h oracle2.SearchHit, qNorm string) int {
	if h.Tier == 4 {
		return -1
	}
	n := searchNormalizeName(h.Name)
	if n == "" || qNorm == "" {
		return 2
	}
	if n == qNorm {
		return 0
	}
	if i := strings.IndexByte(n, ','); i > 0 && strings.TrimSpace(n[:i]) == qNorm {
		return 0
	}
	if strings.HasPrefix(n, qNorm) {
		return 1
	}
	return 2
}

// searchKindOrderIndex mirrors oracle2's KindOrder tie-break within a tier.
func searchKindOrderIndex(kind string) int {
	for i, k := range oracle2.KindOrder {
		if k == kind {
			return i
		}
	}
	return len(oracle2.KindOrder)
}

func searchIDNumber(id string) int64 {
	if n, err := strconv.ParseInt(id, 10, 64); err == nil {
		return n
	}
	return 0
}

// rankSearchHits reorders hits tier-first while preserving the querier's
// relative relevance inside the prefix and substring tiers.
//
// spellRanks maps spell entity ID -> parsed rank number (data-driven from the
// spell's "subtext" statement). Spells with no rank are ordered after ranked
// spells of the same exact name, by ID.
func rankSearchHits(hits []oracle2.SearchHit, query string, spellRanks map[string]int) []oracle2.SearchHit {
	if len(hits) < 2 {
		return hits
	}
	qNorm := searchNormalizeName(query)
	if qNorm == "" {
		return hits
	}

	type indexed struct {
		hit  oracle2.SearchHit
		tier int
	}
	items := make([]indexed, len(hits))
	for i, h := range hits {
		items[i] = indexed{hit: h, tier: searchMatchTier(h, qNorm)}
	}

	exactLess := func(a, b oracle2.SearchHit) bool {
		da, db := searchIsDeprecatedName(a.Name), searchIsDeprecatedName(b.Name)
		if da != db {
			return !da
		}
		ka, kb := searchKindOrderIndex(a.Kind), searchKindOrderIndex(b.Kind)
		if ka != kb {
			return ka < kb
		}
		if a.Kind == "spell" && b.Kind == "spell" {
			ra, oka := spellRanks[a.ID]
			rb, okb := spellRanks[b.ID]
			if oka != okb {
				return oka // ranked spells before unranked
			}
			if oka && ra != rb {
				return ra < rb
			}
		}
		ia, ib := searchIDNumber(a.ID), searchIDNumber(b.ID)
		if ia != ib {
			return ia < ib
		}
		return a.ID < b.ID
	}

	sort.SliceStable(items, func(i, j int) bool {
		if items[i].tier != items[j].tier {
			return items[i].tier < items[j].tier
		}
		if items[i].tier == 0 {
			return exactLess(items[i].hit, items[j].hit)
		}
		// Keep the querier's existing relevance order inside prefix/substring.
		return false
	})

	out := make([]oracle2.SearchHit, len(items))
	for i, it := range items {
		out[i] = it.hit
	}
	return out
}

// spellHitIDs returns the distinct spell entity IDs in hits, preserving order.
func spellHitIDs(hits []oracle2.SearchHit) []string {
	seen := make(map[string]bool)
	var ids []string
	for _, h := range hits {
		if h.Kind != "spell" || seen[h.ID] {
			continue
		}
		seen[h.ID] = true
		ids = append(ids, h.ID)
	}
	return ids
}

// parseSpellRank extracts the rank number and display label from a spell's
// subtext statement. Only "Rank N" subtext counts as rank data; everything
// else (empty, "Passive", "Expert") returns ok=false.
func parseSpellRank(subtext string) (rank int, label string, ok bool) {
	m := spellRankPattern.FindStringSubmatch(subtext)
	if m == nil {
		return 0, "", false
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, "", false
	}
	return n, fmt.Sprintf("Rank %d", n), true
}

// searchCleanName strips a trailing DEPRECATED token from a record name for
// display. The record's href is unaffected.
func searchCleanName(name string) string {
	loc := deprecatedSuffixPattern.FindStringIndex(name)
	if loc == nil {
		return name
	}
	return strings.TrimSpace(name[:loc[0]])
}

// searchIsDeprecatedName reports whether the record name carried a trailing
// DEPRECATED token (stripped from display by searchCleanName).
func searchIsDeprecatedName(name string) bool {
	return deprecatedSuffixPattern.MatchString(name)
}

// spellRankLabel returns the rank label for a spell row, or "" for non-spell
// kinds and unranked spells.
func (vm SearchViewModel) spellRankLabel(kind, id string) string {
	if kind != "spell" || len(vm.SpellRanks) == 0 {
		return ""
	}
	return vm.SpellRanks[id]
}
