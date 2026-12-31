package records

import "github.com/ianweedlun/notthott/head/internal/render"

// browseQualityLabel returns the browse quality <select> option label.
// Owner-locked S2 C (2026-12-30): client GlobalStrings ITEM_QUALITY6_DESC =
// "Artifact" and ITEM_QUALITY7_DESC = "Heirloom". Only the option label text
// changes — the <option value> stays the raw quality id ("6" / "7"), and the
// option count/order stays identical to the source facet query.
func browseQualityLabel(id int) string {
	switch id {
	case 6:
		return "Artifact"
	case 7:
		return "Heirloom"
	}
	return render.DecodeQuality(id)
}

// browseFilterFieldWide reports whether a primary filter cell spans two grid
// columns on the shared 4/2 S2 browse filter grid. The wide Name cell keeps
// the Filter submit button in the same grid row as the remaining inputs so
// the button bottom edge aligns with the input bottoms on desktop.
func browseFilterFieldWide(kind, param string) bool {
	if param != "q" {
		return false
	}
	switch kind {
	case "item", "spell", "object":
		return true
	}
	return false
}
