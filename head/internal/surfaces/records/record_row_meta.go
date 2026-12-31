package records

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// itemRowMeta is the batched row enrichment (client icon + quality) for item
// rows inside NPC Loot / Sells and vendor Stock tables.
type itemRowMeta struct {
	IconID  int64
	Quality *int
}

// resolveItemRowMeta resolves item icon_id and quality for a page's item row
// IDs in ONE batched statements query (never per-row HTTP or N+1 queries).
func resolveItemRowMeta(ctx context.Context, stmtSrc StatementQuerier, ids []int64) map[int64]itemRowMeta {
	out := map[int64]itemRowMeta{}
	if stmtSrc == nil || len(ids) == 0 {
		return out
	}
	seen := map[int64]bool{}
	entIDs := make([]string, 0, len(ids))
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		entIDs = append(entIDs, strconv.FormatInt(id, 10))
	}
	if len(entIDs) == 0 {
		return out
	}
	stmts, err := stmtSrc.QueryStatementsByKinds(ctx, []string{"item"}, entIDs)
	if err != nil {
		return out
	}
	for _, st := range stmts {
		if st.Kind != "item" {
			continue
		}
		iid, perr := strconv.ParseInt(strings.TrimSpace(st.EntityID), 10, 64)
		if perr != nil || iid <= 0 {
			continue
		}
		raw := strings.Trim(strings.TrimSpace(st.ValueJSON), `"`)
		switch st.Property {
		case "icon_id":
			if v, e := strconv.ParseInt(raw, 10, 64); e == nil && v > 0 {
				m := out[iid]
				m.IconID = v
				out[iid] = m
			}
		case "quality":
			if v, e := strconv.Atoi(raw); e == nil {
				q := v
				m := out[iid]
				m.Quality = &q
				out[iid] = m
			}
		}
	}
	return out
}

// restockLabel renders the clean human restock cadence for timed vendor stock.
// Seconds are divided by 3600 for whole-hour intervals.
func restockLabel(sec *int64) string {
	if sec == nil || *sec <= 0 {
		return ""
	}
	s := *sec
	switch {
	case s%3600 == 0:
		h := s / 3600
		if h == 1 {
			return "Restocks every 1 hour"
		}
		return fmt.Sprintf("Restocks every %d hours", h)
	case s%60 == 0:
		m := s / 60
		if m == 1 {
			return "Restocks every 1 minute"
		}
		return fmt.Sprintf("Restocks every %d minutes", m)
	default:
		return fmt.Sprintf("Restocks every %d seconds", s)
	}
}
