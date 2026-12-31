package ask

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// humanGapLabel turns an engine gap key such as "sold_by" into a human label
// ("Sold by") for visible copy. Items that already read as prose (anything
// containing whitespace) or that carry no snake_case underscore are returned
// trimmed and unchanged.
func humanGapLabel(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if strings.ContainsAny(s, " \t\n\r") || !strings.Contains(s, "_") {
		return s
	}
	replaced := strings.ReplaceAll(s, "_", " ")
	r, size := utf8.DecodeRuneInString(replaced)
	if size == 0 {
		return replaced
	}
	return string(unicode.ToUpper(r)) + replaced[size:]
}

// humanGapLabels renders a list of engine gap keys as a comma-separated line
// of human labels. Raw keys stay verbatim in the provenance drawer.
func humanGapLabels(items []string) string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		if lbl := humanGapLabel(it); lbl != "" {
			out = append(out, lbl)
		}
	}
	return strings.Join(out, ", ")
}
