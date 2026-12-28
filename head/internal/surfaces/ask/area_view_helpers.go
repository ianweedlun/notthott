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
	HasZone          bool
	ZoneLink         viewLinkItem
	ZoneCandidates   []viewLinkItem
	SuggestionsText  string
	HasZoneFacts     bool
	ZoneFactLines    []string
	HasDungeonStats  bool
	DungeonLink      viewLinkItem
	DungeonStatLines []string
	Rows             []areaQuestItem
	SummaryText      string
	GapsText         string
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
	model := areaViewDataModel{
		HasZone:         hasZone,
		ZoneLink:        zoneLink,
		ZoneCandidates:  cands,
		SuggestionsText: suggText,
		Rows:            rows,
		SummaryText:     summaryText,
		GapsText:        areaGapsText(v.Gaps),
	}
	if zf := v.ZoneFacts; zf != nil {
		model.HasZoneFacts = true
		lvlLine := "Level range: not recorded"
		if zf.LevelMin != nil && zf.LevelMax != nil {
			lbl := zf.LevelLabel
			if lbl == "" {
				lbl = "not recorded"
			}
			layer := zf.LevelLayer
			if layer == "" {
				layer = "not recorded"
			}
			lvlLine = fmt.Sprintf("Level range: %d–%d · label %s · layer %s", *zf.LevelMin, *zf.LevelMax, lbl, layer)
		}
		countLayer := zf.QuestCountLayer
		if countLayer == "" {
			countLayer = "not recorded"
		}
		model.ZoneFactLines = []string{
			lvlLine,
			fmt.Sprintf("Counts (%s): %d quests · %d NPCs · %d objects", countLayer, zf.QuestCount, zf.NPCCount, zf.ObjectCount),
		}
	}
	if ds := v.DungeonStats; ds != nil {
		model.HasDungeonStats = true
		href := fmt.Sprintf("/dungeons/%d", ds.DungeonID)
		model.DungeonLink = viewLinkItem{Href: href, Spec: tooltipSpecFromHref(href), Name: ds.Name}
		maxP := "not recorded"
		if ds.MaxPlayers != nil {
			maxP = fmt.Sprintf("%d", *ds.MaxPlayers)
		}
		lvlSpan := "not recorded"
		if ds.MinLevel != nil && ds.MaxLevelSuggestion != nil {
			lvlSpan = fmt.Sprintf("%d–%d", *ds.MinLevel, *ds.MaxLevelSuggestion)
		}
		entTxt := "entrance not recorded"
		if ds.Entrance != nil {
			entTxt = fmt.Sprintf("ui_map %d, x %g, y %g", ds.Entrance.UIMap, ds.Entrance.X, ds.Entrance.Y)
		}
		model.DungeonStatLines = []string{
			fmt.Sprintf("Encounters: %d · Level range: %s · Max players: %s", ds.EncounterCount, lvlSpan, maxP),
			"Entrance: " + entTxt,
			fmt.Sprintf("Loot sources total: %d (%d distinct items)", ds.LootSourcesTotal, ds.LootItemCount),
		}
		if len(ds.Gaps) > 0 {
			model.DungeonStatLines = append(model.DungeonStatLines, "Dungeon gaps: "+strings.Join(ds.Gaps, ", "))
		}
	}
	return model
}
