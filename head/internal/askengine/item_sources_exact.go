package askengine

import (
	"fmt"
	"strings"
)

// exactNamedItemRecords returns the item search hits whose name equals target
// exactly (case-insensitive, surrounding whitespace ignored) and deduplicates
// them by entity ID so repeated rows for one item never read as separate
// candidates.
func exactNamedItemRecords(recs []RecordData, target string) []RecordData {
	want := strings.TrimSpace(target)
	if want == "" {
		return nil
	}
	seen := make(map[string]struct{}, len(recs))
	var out []RecordData
	for _, r := range recs {
		if !strings.EqualFold(strings.TrimSpace(r.Name), want) {
			continue
		}
		key := fmt.Sprint(r.ID)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, r)
	}
	return out
}
