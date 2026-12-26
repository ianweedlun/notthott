package records

import (
	"math"
	"strconv"
	"strings"
)

// formatSpellBaseFact renders the six Batch-1 spell base-fact numeric fields
// with friendly labels and explicit units for SSR spell pages only. ok is false
// for unknown properties or unparseable numbers so callers fall back to the
// generic present rendering. API fields read ValueJSON directly and are
// unaffected.
func formatSpellBaseFact(prop, raw string) (lbl, text string, ok bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return "", "", false
	}
	switch prop {
	case "cast_time_ms":
		return "Cast time", formatSpellMsDuration(v), true
	case "duration_ms":
		return "Duration", formatSpellMsDuration(v), true
	case "cooldown_ms":
		switch {
		case v == 0:
			return "Cooldown", "No cooldown", true
		case v > 0:
			return "Cooldown", formatSpellMsDuration(v), true
		default:
			return "Cooldown", formatSpellPlainNumber(v) + " ms", true
		}
	case "gcd_ms":
		return "Global cooldown", formatSpellMsDuration(v), true
	case "range_min_yards":
		return "Min range", formatSpellPlainNumber(v) + " yd", true
	case "range_max_yards":
		return "Max range", formatSpellPlainNumber(v) + " yd", true
	}
	return "", "", false
}

func formatSpellMsDuration(ms float64) string {
	return strconv.FormatFloat(ms/1000, 'f', -1, 64) + " sec (" + formatSpellPlainNumber(ms) + " ms)"
}

func formatSpellPlainNumber(v float64) string {
	if math.Trunc(v) == v && math.Abs(v) < 1e15 {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}
