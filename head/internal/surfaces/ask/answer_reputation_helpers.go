package ask

import (
	"fmt"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/askengine"
)

type repRowItem struct {
	Link       viewLinkItem
	AmountText string
	StatusText string
	LayerText  string
}

type repConflictItem struct {
	Link       viewLinkItem
	ChosenText string
	OtherText  string
}

type repViewData struct {
	Rows               []repRowItem
	RowsShown          int
	TotalMatch         int
	Truncated          bool
	FactionID          int64
	FactionHref        string
	FactionAPIHref     string
	Conflicts          []repConflictItem
	ConflictsShown     int
	ConflictsTotal     int
	ConflictsTruncated bool
	GapsText           string
}

func reputationFactionID(v *askengine.ViewPayload) int64 {
	if v != nil && v.Faction != nil && v.Faction.ID > 0 {
		return v.Faction.ID
	}
	return 0
}

func reputationRowItems(v *askengine.ViewPayload) []repRowItem {
	if v == nil || len(v.Rows) == 0 {
		return nil
	}
	out := make([]repRowItem, 0, len(v.Rows))
	for _, r := range v.Rows {
		qid, _ := intOf(r["quest_id"])
		qtitle := strOf(r["quest_title"])
		if qtitle == "" {
			qtitle = fmt.Sprintf("Quest %d", qid)
		}
		href := ""
		if qid > 0 {
			href = fmt.Sprintf("/quests/%d", qid)
		}
		amt := strOf(r["amount"])
		if amt == "" {
			amt = "—"
		}
		status := "Agreed"
		if conf, _ := r["conflict"].(bool); conf {
			status = "Disputed"
		}
		out = append(out, repRowItem{
			Link: viewLinkItem{
				Href: href,
				Spec: tooltipSpecFromHref(href),
				Name: qtitle,
			},
			AmountText: amt,
			StatusText: status,
			LayerText:  strOf(r["layer"]),
		})
	}
	return out
}

func reputationConflictItems(v *askengine.ViewPayload) []repConflictItem {
	if v == nil || len(v.Conflicts) == 0 {
		return nil
	}
	out := make([]repConflictItem, 0, len(v.Conflicts))
	for _, c := range v.Conflicts {
		qid, _ := intOf(c["quest_id"])
		qtitle := strOf(c["quest_title"])
		if qtitle == "" {
			qtitle = fmt.Sprintf("Quest %d", qid)
		}
		href := ""
		if qid > 0 {
			href = fmt.Sprintf("/quests/%d", qid)
		}
		out = append(out, repConflictItem{
			Link: viewLinkItem{
				Href: href,
				Spec: tooltipSpecFromHref(href),
				Name: qtitle,
			},
			ChosenText: fmt.Sprintf("%s: %s", strOf(c["chosen_layer"]), strOf(c["chosen_amount"])),
			OtherText:  fmt.Sprintf("%s: %s", strOf(c["other_layer"]), strOf(c["other_amount"])),
		})
	}
	return out
}

func reputationGapsText(gaps []askengine.GapEntry) string {
	if len(gaps) == 0 {
		return ""
	}
	parts := make([]string, 0, len(gaps))
	for _, g := range gaps {
		label := strings.ReplaceAll(g.Code, "_", " ")
		if g.Count != nil {
			parts = append(parts, fmt.Sprintf("%s (%d)", label, *g.Count))
		} else {
			parts = append(parts, label)
		}
	}
	return strings.Join(parts, "; ")
}

func reputationViewData(v *askengine.ViewPayload) repViewData {
	if v == nil {
		return repViewData{}
	}
	fid := reputationFactionID(v)
	var fHref, fAPIHref string
	if fid > 0 {
		fHref = fmt.Sprintf("/factions/%d", fid)
		fAPIHref = fmt.Sprintf("/api/v1/factions/%d", fid)
	}
	totalMatch := 0
	if v.TotalMatch != nil {
		totalMatch = *v.TotalMatch
	}
	rows := reputationRowItems(v)
	rowsShown := len(rows)
	if v.Cap > 0 && v.Cap < rowsShown {
		rowsShown = v.Cap
	}
	conflictsTotal := 0
	if v.ConflictsTotal != nil {
		conflictsTotal = *v.ConflictsTotal
	}
	conflicts := reputationConflictItems(v)
	conflictsShown := len(conflicts)
	if v.CapConflict > 0 && v.CapConflict < conflictsShown {
		conflictsShown = v.CapConflict
	}
	return repViewData{
		Rows:               rows,
		RowsShown:          rowsShown,
		TotalMatch:         totalMatch,
		Truncated:          v.Truncated,
		FactionID:          fid,
		FactionHref:        fHref,
		FactionAPIHref:     fAPIHref,
		Conflicts:          conflicts,
		ConflictsShown:     conflictsShown,
		ConflictsTotal:     conflictsTotal,
		ConflictsTruncated: v.ConflictsTruncated,
		GapsText:           reputationGapsText(v.Gaps),
	}
}
