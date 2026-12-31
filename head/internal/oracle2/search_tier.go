package oracle2

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Locked search rank rule (dwight W1-search review) shared by /search
// (Ranked list), /api/v1/search (and therefore the omnibar dropdown) and the
// CLI: one ranking source of truth for every search surface.
//
// MergeSearchHits orders by kind before match tier, so cross-kind substring
// hits (items) outrank exact-name hits of other kinds (spells, NPCs). This file
// applies the locked tier-first order on top of the merged candidate pool:
//
//	exact ID > exact name (incl. comma-subtitle base) > prefix > substring/typo
//
// Within the exact-name tier: non-deprecated before deprecated, then KindOrder
// (so an item and a spell sharing an exact name keep the item first),
// exact-name spell ties by their data-driven rank (statements property
// "subtext" -> "Rank N"), lowest rank first, then numeric ID, then ID string.
// Prefix/substring tiers keep the relative order they arrive in.

var (
	// SpellRankPattern matches the rank subtext carried by spell statements,
	// e.g. "Rank 1". Non-rank subtext values ("Passive", "Expert", "") are
	// ignored: no rank label is invented for spells that have no rank.
	SpellRankPattern = regexp.MustCompile(`(?i)^\s*rank\s+(\d+)\s*$`)

	// DeprecatedSuffixPattern matches a trailing DEPRECATED token in a record
	// name, either bare ("Name DEPRECATED") or bracketed ("Name [DEPRECATED]").
	DeprecatedSuffixPattern = regexp.MustCompile(`(?i)\s*(?:\[\s*deprecated\s*\]|deprecated)\s*$`)
)

// NormalizeSearchName lowercases and trims a display name for comparison.
func NormalizeSearchName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// SearchMatchTier classifies a hit against the normalized query:
//
//	-1 exact ID (SearchHit.Tier == 4)
//	 0 exact name
//	 1 prefix
//	 2 substring / typo / anything else
//
// The exact-name tier also accepts a comma-delimited subtitle base: a name
// like "Thunderfury, Blessed Blade of the Windseeker" matches the query
// "Thunderfury" exactly at its base name. That keeps iconic comma-titled
// records (Thunderfury) in the top tier alongside bare exact-name spells
// while ordinary prefix/substring names ("Tome of Frostbolt") stay below.
func SearchMatchTier(h SearchHit, qNorm string) int {
	if h.Tier == 4 {
		return -1
	}
	n := NormalizeSearchName(h.Name)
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

// KindOrderIndex reports the tie-break index of kind within KindOrder, or
// len(KindOrder) for kinds not listed.
func KindOrderIndex(kind string) int {
	for i, k := range KindOrder {
		if k == kind {
			return i
		}
	}
	return len(KindOrder)
}

func searchIDNumber(id string) int64 {
	if n, err := strconv.ParseInt(id, 10, 64); err == nil {
		return n
	}
	return 0
}

// ParseSpellRank extracts the rank number and display label from a spell's
// subtext statement. Only "Rank N" subtext counts as rank data; everything
// else (empty, "Passive", "Expert") returns ok=false.
func ParseSpellRank(subtext string) (rank int, label string, ok bool) {
	m := SpellRankPattern.FindStringSubmatch(subtext)
	if m == nil {
		return 0, "", false
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, "", false
	}
	return n, fmt.Sprintf("Rank %d", n), true
}

// CleanSearchName strips a trailing DEPRECATED token from a record name for
// display. The record's href is unaffected.
func CleanSearchName(name string) string {
	loc := DeprecatedSuffixPattern.FindStringIndex(name)
	if loc == nil {
		return name
	}
	return strings.TrimSpace(name[:loc[0]])
}

// IsDeprecatedSearchName reports whether the record name carried a trailing
// DEPRECATED token (stripped from display by CleanSearchName).
func IsDeprecatedSearchName(name string) bool {
	return DeprecatedSuffixPattern.MatchString(name)
}

// RankSearchHitsTierFirst reorders hits tier-first while preserving the
// incoming relative relevance inside the prefix and substring tiers.
//
// spellRanks maps spell entity ID -> parsed rank number (data-driven from the
// spell's "subtext" statement). Spells with no rank are ordered after ranked
// spells of the same exact name, by ID.
//
// The function is idempotent: re-running it on an already-ranked slice returns
// the same order.
func RankSearchHitsTierFirst(hits []SearchHit, query string, spellRanks map[string]int) []SearchHit {
	if len(hits) < 2 {
		return hits
	}
	qNorm := NormalizeSearchName(query)
	if qNorm == "" {
		return hits
	}

	type indexed struct {
		hit  SearchHit
		tier int
	}
	items := make([]indexed, len(hits))
	for i, h := range hits {
		items[i] = indexed{hit: h, tier: SearchMatchTier(h, qNorm)}
	}

	exactLess := func(a, b SearchHit) bool {
		da, db := IsDeprecatedSearchName(a.Name), IsDeprecatedSearchName(b.Name)
		if da != db {
			return !da
		}
		ka, kb := KindOrderIndex(a.Kind), KindOrderIndex(b.Kind)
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

	out := make([]SearchHit, len(items))
	for i, it := range items {
		out[i] = it.hit
	}
	return out
}

// SearchTierMergeCap returns the candidate-merge pool depth for a result
// limit. MergeSearchHits applies fair-share per-kind caps before returning, so
// merging at exactly `limit` can crowd best-tier exact-name hits out of the
// pool before the locked tier-first rank ever sees them. A deeper bounded pool
// (>= 100, <= 400) keeps per-kind representatives available, then
// RankSearchHitsTierFirst orders and the caller slices to `limit`.
func SearchTierMergeCap(limit int) int {
	if limit <= 0 {
		limit = 50
	}
	mergeCap := limit * 4
	if mergeCap < 100 {
		mergeCap = 100
	}
	if mergeCap > 400 {
		mergeCap = 400
	}
	return mergeCap
}
