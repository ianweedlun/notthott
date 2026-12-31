package search

import (
	"sort"
	"strconv"
	"strings"
	"unicode"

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
	ranked := oracle2.RankSearchHitsTierFirst(hits, query, spellRanks)
	return waveASearchTieBreak(ranked, query)
}

// searchHitQuality returns the item quality for ranking; hits without a
// quality statement sort below every quality-bearing item.
func searchHitQuality(h oracle2.SearchHit) int {
	if h.Quality != nil {
		return *h.Quality
	}
	return -1
}

// multiTokenParts normalizes a search query into alphanumeric tokens plus
// their concatenation. ok=false means the strict multi-token relevance rules
// do not apply (fewer than two tokens, a token shorter than two characters,
// or a total query shorter than four characters), so callers must leave the
// hit set untouched.
func multiTokenParts(query string) (tokens []string, joined string, ok bool) {
	trimmed := strings.TrimSpace(query)
	if len([]rune(trimmed)) < 4 {
		return nil, "", false
	}
	for _, raw := range strings.Fields(strings.ToLower(trimmed)) {
		tok := searchAlnumOnly(raw)
		if len([]rune(tok)) < 2 {
			return nil, "", false
		}
		tokens = append(tokens, tok)
		joined += tok
	}
	if len(tokens) < 2 {
		return nil, "", false
	}
	return tokens, joined, true
}

// isMultiTokenQuery reports whether the strict multi-token filter applies.
func isMultiTokenQuery(query string) bool {
	_, _, ok := multiTokenParts(query)
	return ok
}

// searchAlnumOnly lowercases s and keeps only letters and digits.
func searchAlnumOnly(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// searchNameWords splits a display name into lowercase alphanumeric words.
func searchNameWords(name string) []string {
	return strings.FieldsFunc(strings.ToLower(name), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// joinedMatchClass classifies a name against a multi-token query:
//
//	0 the alphanumeric name equals the concatenated tokens ("Deadmines")
//	1 the alphanumeric name starts with the concatenation ("Deadmines Cleaver")
//	2 the alphanumeric name contains the concatenation ("The Deadmines")
//	3 every token is a word-boundary prefix of some name word
//	4 none of the above
func joinedMatchClass(name string, tokens []string, joined string) int {
	alnum := searchAlnumOnly(name)
	if alnum == "" {
		return 4
	}
	if alnum == joined {
		return 0
	}
	if strings.HasPrefix(alnum, joined) {
		return 1
	}
	if strings.Contains(alnum, joined) {
		return 2
	}
	words := searchNameWords(name)
	for _, tok := range tokens {
		found := false
		for _, w := range words {
			if strings.HasPrefix(w, tok) {
				found = true
				break
			}
		}
		if !found {
			return 4
		}
	}
	return 3
}

// filterMultiTokenHits drops hits that do not genuinely match a multi-token
// query. For queries with at least two tokens (each at least two characters)
// a hit is kept only when every token matches at a word boundary in its name
// or when the concatenated tokens appear in the alphanumeric name — so
// "dead mines" keeps "Deadmines" and "Deadmines Cleaver" but rejects the
// trigram noise spells "Mine!" and "Deadliness". Single-token (and otherwise
// inapplicable) queries return the hits untouched.
func filterMultiTokenHits(hits []oracle2.SearchHit, query string) []oracle2.SearchHit {
	tokens, joined, ok := multiTokenParts(query)
	if !ok {
		return hits
	}
	out := make([]oracle2.SearchHit, 0, len(hits))
	for _, h := range hits {
		if joinedMatchClass(h.Name, tokens, joined) <= 3 {
			out = append(out, h)
		}
	}
	return out
}

// waveASearchTieBreak applies the Wave A presentation tie-breaks on top of
// the shared tier-first order without ever crossing tiers:
//
//   - multi-token queries: joined-token match class first, so the exact
//     concatenated record ("Deadmines") outranks prefix/contains matches;
//   - prefix tier: kind order, then items by quality DESC (rarer items such
//     as Thunderfury quality 5 ahead of Thunder Ale quality 1), then
//     non-deprecated, then shorter name, then numeric ID.
//
// Everything else keeps the oracle2 order (stable sort).
func waveASearchTieBreak(hits []oracle2.SearchHit, query string) []oracle2.SearchHit {
	if len(hits) < 2 {
		return hits
	}
	qNorm := searchNormalizeName(query)
	if qNorm == "" {
		return hits
	}
	tokens, joined, multi := multiTokenParts(query)
	type indexed struct {
		hit   oracle2.SearchHit
		tier  int
		class int
	}
	items := make([]indexed, len(hits))
	for i, h := range hits {
		class := 4
		if multi {
			class = joinedMatchClass(h.Name, tokens, joined)
		}
		items[i] = indexed{hit: h, tier: searchMatchTier(h, qNorm), class: class}
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.tier != b.tier {
			return a.tier < b.tier
		}
		if multi && a.class != b.class {
			return a.class < b.class
		}
		if a.tier != 1 {
			return false
		}
		ka, kb := searchKindOrderIndex(a.hit.Kind), searchKindOrderIndex(b.hit.Kind)
		if ka != kb {
			return ka < kb
		}
		if a.hit.Kind == "item" && b.hit.Kind == "item" {
			if qa, qb := searchHitQuality(a.hit), searchHitQuality(b.hit); qa != qb {
				return qa > qb
			}
			if da, db := searchIsDeprecatedName(a.hit.Name), searchIsDeprecatedName(b.hit.Name); da != db {
				return !da
			}
			if la, lb := len(searchNormalizeName(a.hit.Name)), len(searchNormalizeName(b.hit.Name)); la != lb {
				return la < lb
			}
			if ia, ib := searchIDNumber(a.hit.ID), searchIDNumber(b.hit.ID); ia != ib {
				return ia < ib
			}
			return a.hit.ID < b.hit.ID
		}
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
