package ask

import (
	"fmt"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/askengine"
)

type areaQuestItem struct {
	QuestID   int64
	QuestLink viewLinkItem
	HasGiver  bool
	GiverLink viewLinkItem
	LevelText string
}

type areaViewDataModel struct {
	HasZone         bool
	ZoneLink        viewLinkItem
	ZoneCandidates  []viewLinkItem
	SuggestionsText string
	Rows            []areaQuestItem
	SummaryText     string
	GapsText        string
}

func areaQuestItems(rows []map[string]any) []areaQuestItem {
	if len(rows) == 0 {
		return nil
	}
	out := make([]areaQuestItem, 0, len(rows))
	for _, r := range rows {
		id, _ := intOf(r["id"])
		title := strOf(r["title"])
		if title == "" {
			title = fmt.Sprintf("Quest %d", id)
		}
		href := ""
		if id > 0 {
			href = fmt.Sprintf("/quests/%d", id)
		}
		level := "Level not recorded"
		if lv, ok := intOf(r["level"]); ok {
			level = fmt.Sprintf("Level %d", lv)
		}
		var hasGiver bool
		var giverLink viewLinkItem
		if gm, ok := r["giver"].(map[string]any); ok {
			gid, _ := intOf(gm["id"])
			if gid > 0 {
				gname := strOf(gm["name"])
				if gname == "" {
					gname = fmt.Sprintf("NPC %d", gid)
				}
				ghref := fmt.Sprintf("/npcs/%d", gid)
				hasGiver = true
				giverLink = viewLinkItem{
					Href: ghref,
					Spec: tooltipSpecFromHref(ghref),
					Name: gname,
				}
			}
		}
		out = append(out, areaQuestItem{
			QuestID: id,
			QuestLink: viewLinkItem{
				Href: href,
				Spec: tooltipSpecFromHref(href),
				Name: title,
			},
			HasGiver:  hasGiver,
			GiverLink: giverLink,
			LevelText: level,
		})
	}
	return out
}

func areaGapsText(gaps []askengine.GapEntry) string {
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

func areaViewData(v *askengine.ViewPayload) areaViewDataModel {
	if v == nil {
		return areaViewDataModel{}
	}
	var hasZone bool
	var zoneLink viewLinkItem
	if v.Zone != nil && v.Zone.ID > 0 {
		zname := v.Zone.Name
		if zname == "" {
			zname = fmt.Sprintf("Zone %d", v.Zone.ID)
		}
		hasZone = true
		zoneLink = viewLinkItem{
			Href: fmt.Sprintf("/zones/%d", v.Zone.ID),
			Name: zname,
		}
	}
	var cands []viewLinkItem
	if len(v.ZoneCandidates) > 0 {
		cands = make([]viewLinkItem, 0, len(v.ZoneCandidates))
		for _, c := range v.ZoneCandidates {
			if c.ID <= 0 {
				continue
			}
			label := fmt.Sprintf("zone %d", c.ID)
			if c.Name != "" {
				label = fmt.Sprintf("zone %d — %s", c.ID, c.Name)
			}
			cands = append(cands, viewLinkItem{
				Href: fmt.Sprintf("/zones/%d", c.ID),
				Name: label,
			})
		}
	}
	var suggText string
	if len(v.Suggestions) > 0 {
		chips := make([]string, 0, len(v.Suggestions))
		for _, s := range v.Suggestions {
			chips = append(chips, fmt.Sprintf("%s (%d)", s.Name, s.CountInBand))
		}
		suggText = strings.Join(chips, ", ")
	}
	rows := areaQuestItems(v.Rows)
	total := len(rows)
	if v.TotalMatch != nil {
		total = *v.TotalMatch
	}
	summaryText := ""
	if len(rows) > 0 {
		summaryText = fmt.Sprintf("Quests in this area (showing %d of %d).", len(rows), total)
	}
	return areaViewDataModel{
		HasZone:         hasZone,
		ZoneLink:        zoneLink,
		ZoneCandidates:  cands,
		SuggestionsText: suggText,
		Rows:            rows,
		SummaryText:     summaryText,
		GapsText:        areaGapsText(v.Gaps),
	}
}
