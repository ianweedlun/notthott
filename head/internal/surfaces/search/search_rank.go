package search

import (
	"strconv"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// Search result ranking helpers for the /search surface (fresh-eyes P0-8).
//
// The locked tier-first rank rule now lives in ONE place: oracle2
// (search_tier.go). oracle2.SearchEntities applies it to the merged candidate
// pool before slicing, so /search Ranked list, /api/v1/search (and therefore
// the omnibar dropdown) and the CLI all share the same order:
//
//	exact ID > exact name (incl. comma-subtitle base) > prefix > substring/typo
//
// The functions below are thin wrappers that keep the /search package's
// existing names and signatures (and its templates/tests) delegating to the
// shared oracle2 implementation.

// searchNormalizeName lowercases and trims a display name for comparison.
func searchNormalizeName(name string) string {
	return oracle2.NormalizeSearchName(name)
}

// searchMatchTier classifies a hit against the normalized query:
//
//	-1 exact ID (oracle2 SearchHit.Tier == 4)
//	 0 exact name
//	 1 prefix
//	 2 substring / typo / anything else
func searchMatchTier(h oracle2.SearchHit, qNorm string) int {
	return oracle2.SearchMatchTier(h, qNorm)
}

// searchKindOrderIndex mirrors oracle2's KindOrder tie-break within a tier.
func searchKindOrderIndex(kind string) int {
	return oracle2.KindOrderIndex(kind)
}

func searchIDNumber(id string) int64 {
	if n, err := strconv.ParseInt(id, 10, 64); err == nil {
		return n
	}
	return 0
}

// rankSearchHits reorders hits tier-first via the shared oracle2 ranker. It is
// idempotent: oracle2.SearchEntities already returns tier-ranked hits, so the
// page's call preserves the order.
//
// spellRanks maps spell entity ID -> parsed rank number (data-driven from the
// spell's "subtext" statement). Spells with no rank are ordered after ranked
// spells of the same exact name, by ID.
func rankSearchHits(hits []oracle2.SearchHit, query string, spellRanks map[string]int) []oracle2.SearchHit {
	return oracle2.RankSearchHitsTierFirst(hits, query, spellRanks)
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
	return oracle2.ParseSpellRank(subtext)
}

// searchCleanName strips a trailing DEPRECATED token from a record name for
// display. The record's href is unaffected.
func searchCleanName(name string) string {
	return oracle2.CleanSearchName(name)
}

// searchIsDeprecatedName reports whether the record name carried a trailing
// DEPRECATED token (stripped from display by searchCleanName).
func searchIsDeprecatedName(name string) bool {
	return oracle2.IsDeprecatedSearchName(name)
}

// spellRankLabel returns the rank label for a spell row, or "" for non-spell
// kinds and unranked spells.
func (vm SearchViewModel) spellRankLabel(kind, id string) string {
	if kind != "spell" || len(vm.SpellRanks) == 0 {
		return ""
	}
	return vm.SpellRanks[id]
}
