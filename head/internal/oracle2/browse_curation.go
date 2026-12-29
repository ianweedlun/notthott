package oracle2

import "strings"

// Browse-listing curation (QA-UX-ROUND-91 RED-2).
//
// Default browse listings sort the full raw row set. This file supplies the
// presentation-only ordering key that ranks real named records ahead of
// client test/placeholder/dev rows, and ranks the first row for each name
// ahead of identical duplicate-name copies. The raw totals are NOT changed:
// every row stays in the index and "Showing X–Y of N" still counts every raw
// row (the same raw-client-rows figure the home curated cards disclose).
//
// The marker set matches the curated home count rule (home/curated.go
// testAndPlaceholderMarkers: "excludes test and placeholder names") and adds
// kind-specific dev-row markers measured against the pinned oracle DB.

// BrowseCuratedKind reports whether the default browse ordering for kind
// deprioritizes test/placeholder rows. Quests keep their existing ordering.
func BrowseCuratedKind(kind string) bool {
	switch kind {
	case "item", "spell", "npc", "object":
		return true
	}
	return false
}

// browseTestPlaceholderMarkers are the name markers every curated kind treats
// as a client test/placeholder/dev row. Mirrors the curated home markers
// (TEST, [PH], [DNT], DEPRECATED, ***On Map Dungeon***) and adds the
// equivalent UNUSED / PLACEHOLDER / (DNT) spellings and the explicit
// "DO NOT TRANSLATE" dev note.
var browseTestPlaceholderMarkers = []string{
	"TEST",
	"[PH]",
	"[PH[",
	"DNT",
	"UNUSED",
	"DEPRECATED",
	"PLACEHOLDER",
	"***On Map Dungeon***",
	"DO NOT TRANSLATE",
}

// browseKindDeprioritizedSQL returns the kind-specific extra markers as a
// list of boolean SQL fragments over nameExpr (already coalesced text).
func browseKindDeprioritizedSQL(kind, nameExpr string) []string {
	trimmed := "btrim(" + nameExpr + ")"
	switch kind {
	case "item":
		// Client template-item family "NN Green <Class> <slot>"
		// (79 rows, e.g. "63 Green Frost Belt"): not player-facing items.
		return []string{nameExpr + " ~ '^[0-9]+ Green '"}
	case "spell":
		// Version-prefixed dev rows: "1.60.0 - Item - Tier 1 …",
		// "1.60.0 ALPHA RIDING TEMP (DO NOT TRANSLATE)", "1.50 Sound - …".
		return []string{nameExpr + " ~ '^[0-9]+\\.[0-9]'"}
	case "npc":
		// Version-prefixed dev rows, "7:XT"-style tokens, and one-letter
		// placeholder names ("A").
		return []string{nameExpr + " ~ '^[0-9]'", "length(" + trimmed + ") <= 1"}
	case "object":
		// Pure numeric placeholder names ("0"), one-character names, and
		// collision-marker dev objects.
		return []string{
			nameExpr + " ~ '^[0-9]+$'",
			"length(" + trimmed + ") <= 1",
			nameExpr + " ILIKE '%COLLISION%'",
		}
	case "faction":
		// Version-prefixed dev rows ("1.50.0 - Hyjal Attunement - …").
		return []string{nameExpr + " ~ '^[0-9]'", "length(" + trimmed + ") <= 1"}
	case "zone":
		// Version-prefixed dev rows; UNUSED names come from the shared markers.
		return []string{nameExpr + " ~ '^[0-9]'"}
	}
	return nil
}

// BrowseNameDeprioritizedSQL returns a boolean SQL expression over nameExpr
// (a coalesced text SQL expression) that is TRUE when the name is a client
// test/placeholder/dev row. Such rows sort after real named records while
// staying in the raw total. Unknown kinds return "FALSE".
func BrowseNameDeprioritizedSQL(kind, nameExpr string) string {
	if kind != "item" && kind != "spell" && kind != "npc" && kind != "object" && kind != "faction" && kind != "zone" {
		return "FALSE"
	}
	clauses := make([]string, 0, len(browseTestPlaceholderMarkers)+3)
	for _, marker := range browseTestPlaceholderMarkers {
		clauses = append(clauses, nameExpr+" ILIKE '%"+marker+"%'")
	}
	clauses = append(clauses, browseKindDeprioritizedSQL(kind, nameExpr)...)
	return "(" + strings.Join(clauses, " OR ") + ")"
}

// BrowseNameOccurrenceNumberSQL returns a window expression numbering rows
// that share the same case-insensitive name, ordered by numeric ID then ID.
// "(<expr> > 1)" is TRUE for duplicate-name copies, so the first occurrence
// of each name sorts before its duplicates.
func BrowseNameOccurrenceNumberSQL(nameExpr, idExpr string) string {
	return "ROW_NUMBER() OVER (PARTITION BY lower(" + nameExpr + ") ORDER BY (CASE WHEN " + idExpr +
		" ~ '^[0-9]+$' THEN " + idExpr + "::bigint ELSE 0 END) ASC, " + idExpr + " ASC)"
}
