package askengine

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// Deterministic item.craft_breakpoints intent: narrow skill-up breakpoint
// questions answered from the item's held annot:foreverfraddons
// item_source.crafted_by recipes (the exact same store helper/parser used by
// the item detail API and page):
//
//	"at what skill does item <id/name> turn grey?"   -> grey_skill
//	"at what skill does item <id/name> turn yellow?" -> yellow_skill
//	"at what skill does item <id/name> go grey?"     -> grey_skill
//	"when does item <id/name> turn grey?"            -> grey_skill (only when
//	                                                     the target resolves to a
//	                                                     craftable item; every
//	                                                     other query falls through)
//
// Breakpoints are first-party client SkillLineAbility thresholds
// (TrivialSkillLineRankLow = yellow, TrivialSkillLineRankHigh = grey). A held
// item with no crafted_by recipe returns an honest partial answer; a target
// that does not resolve to a held item falls through untouched. No LLM, no
// guessed breakpoints, zero wowhead.

const intentItemCraftBreakpoints = "item.craft_breakpoints"

// craftBreakpointMainSource is the compact client label used in the answer
// headline (matching the projected JSON main/body contract).
const craftBreakpointMainSource = "client SkillLineAbility 1.60.1.71619"

var (
	craftBreakpointTurnRe = regexp.MustCompile(`(?i)^at\s+what\s+skill\s+does\s+(.+?)\s+turn\s+(grey|gray|yellow)$`)
	craftBreakpointGoRe   = regexp.MustCompile(`(?i)^at\s+what\s+skill\s+does\s+(.+?)\s+go\s+(grey|gray)$`)
	craftBreakpointWhenRe = regexp.MustCompile(`(?i)^when\s+does\s+(.+?)\s+turn\s+(grey|gray)$`)
)

func normalizeCraftBreakpointQuery(text string) string {
	s := strings.TrimSpace(text)
	s = strings.TrimRight(s, "?!. \t\r\n")
	return strings.Join(strings.Fields(s), " ")
}

func normalizeCraftBreakpointKind(raw string) string {
	if strings.ToLower(strings.TrimSpace(raw)) == "yellow" {
		return "yellow"
	}
	return "grey"
}

// craftBreakpointsPreDispatch runs in dispatch before the generic item-source
// phrasings. It intercepts only the three anchored breakpoint phrasings above;
// unresolved targets (and the "when does ..." form for non-craftable items)
// fall through unchanged so non-item / non-craft queries keep their behavior.
func craftBreakpointsPreDispatch(ctx context.Context, store Store, text string) (*Response, bool) {
	if store == nil {
		return nil, false
	}
	norm := normalizeCraftBreakpointQuery(text)
	if norm == "" {
		return nil, false
	}
	target, kind, whenForm := "", "", false
	if m := craftBreakpointTurnRe.FindStringSubmatch(norm); m != nil {
		target = strings.TrimSpace(m[1])
		kind = normalizeCraftBreakpointKind(m[2])
	} else if m := craftBreakpointGoRe.FindStringSubmatch(norm); m != nil {
		target = strings.TrimSpace(m[1])
		kind = "grey"
	} else if m := craftBreakpointWhenRe.FindStringSubmatch(norm); m != nil {
		target = strings.TrimSpace(m[1])
		kind = "grey"
		whenForm = true
	} else {
		return nil, false
	}
	if target == "" {
		return nil, false
	}
	rec, fail := resolveItemSourcesTarget(ctx, store, target)
	if fail != nil {
		if !whenForm && fail.Status == "ambiguous" {
			return &Response{
				Status:     "ambiguous",
				Intent:     intentItemCraftBreakpoints,
				Query:      strings.TrimSpace(text),
				Reason:     fail.Reason,
				Candidates: fail.Candidates,
			}, true
		}
		return nil, false
	}
	if rec == nil {
		return nil, false
	}
	r, err := store.QueryItemSources(ctx, rec)
	if err != nil {
		if whenForm {
			return nil, false
		}
		if errors.Is(err, ErrLayerUnavailable) {
			return &Response{
				Status:  "partial",
				Intent:  intentItemCraftBreakpoints,
				Query:   strings.TrimSpace(text),
				Reason:  "craft_breakpoints_unavailable",
				Entity:  &Entity{Kind: "item", ID: rec.ID, Name: rec.Name, Href: kindHref("item", rec.ID)},
				Fields:  map[string]any{"item_id": rec.ID, "item_name": rec.Name, "breakpoint_kind": kind},
				Missing: []string{"crafted_by"},
			}, true
		}
		return &Response{Status: "error", Intent: intentItemCraftBreakpoints, Reason: err.Error()}, true
	}
	if r == nil {
		return nil, false
	}
	rows := craftedByRowsFromFields(r.Fields)
	total := int(fieldInt64(r.Fields, "crafted_by_total"))
	if len(rows) == 0 || total == 0 {
		if whenForm {
			return nil, false
		}
		resp := craftBreakpointsNoRecipeResponse(rec, kind, r)
		resp.Query = strings.TrimSpace(text)
		return &resp, true
	}
	resp := craftBreakpointsAnswer(rec, kind, rows, r)
	resp.Query = strings.TrimSpace(text)
	return &resp, true
}

func craftBreakpointsNoRecipeResponse(rec *RecordData, kind string, src *Response) Response {
	itemEnt := Entity{Kind: "item", ID: rec.ID, Name: rec.Name, Href: kindHref("item", rec.ID)}
	fields := map[string]any{
		"item_id":           rec.ID,
		"item_name":         rec.Name,
		"breakpoint_kind":   kind,
		"crafted_by_total":  0,
		"breakpoints_total": 0,
		"no_recipe_message": "No held crafting recipe for this item, so skill breakpoints are not recorded.",
	}
	resp := Response{
		Status:  "partial",
		Intent:  intentItemCraftBreakpoints,
		Reason:  "no_crafting_recipe",
		Entity:  &itemEnt,
		Fields:  fields,
		Missing: []string{"crafted_by"},
	}
	if src != nil {
		resp.Provenance = src.Provenance
		resp.Layers = src.Layers
	}
	return resp
}

func craftBreakpointsAnswer(rec *RecordData, kind string, rows []map[string]any, src *Response) Response {
	itemEnt := Entity{Kind: "item", ID: rec.ID, Name: rec.Name, Href: kindHref("item", rec.ID)}
	valueKey := "grey_skill"
	if kind == "yellow" {
		valueKey = "yellow_skill"
	}
	breakpoints := make([]map[string]any, 0, len(rows))
	distinct := map[int64]bool{}
	sourceLabel := ""
	for _, row := range rows {
		val := fieldInt64(row, valueKey)
		distinct[val] = true
		srcLabel := exStr(row["skill_threshold_source"])
		if srcLabel == "" {
			srcLabel = oracle2.ForeverSkillThresholdSource
		}
		sourceLabel = srcLabel
		breakpoints = append(breakpoints, map[string]any{
			"recipe_spell_id":        fieldInt64(row, "recipe_spell_id"),
			"recipe_spell_name":      exStr(row["recipe_spell_name"]),
			"skill_line":             fieldInt64(row, "skill_line"),
			"skill_line_name":        exStr(row["skill_line_name"]),
			"value":                  val,
			"yellow_skill":           fieldInt64(row, "yellow_skill"),
			"grey_skill":             fieldInt64(row, "grey_skill"),
			"skill_threshold_source": srcLabel,
		})
	}
	if sourceLabel == "" {
		sourceLabel = oracle2.ForeverSkillThresholdSource
	}
	fields := map[string]any{
		"item_id":                rec.ID,
		"item_name":              rec.Name,
		"breakpoint_kind":        kind,
		"breakpoints":            breakpoints,
		"breakpoints_total":      len(breakpoints),
		"crafted_by_total":       len(rows),
		"skill_threshold_source": sourceLabel,
	}
	if len(distinct) == 1 {
		for v := range distinct {
			fields[valueKey] = v
		}
	}
	if src != nil {
		for _, k := range []string{
			"crafted_by_layer", "crafted_by_build", "crafted_by_source",
			"crafted_by_attribution", "crafted_by_skill_line_name_source",
		} {
			if v, ok := src.Fields[k]; ok {
				fields[k] = v
			}
		}
	}
	resp := Response{
		Status: "answered",
		Intent: intentItemCraftBreakpoints,
		Entity: &itemEnt,
		Fields: fields,
	}
	if src != nil {
		resp.Provenance = src.Provenance
		resp.Layers = src.Layers
	}
	return resp
}

// itemCraftBreakpointsHeadline is the deterministic main/body projection shared
// by the JSON Ask API and the HTML Ask surface.
func itemCraftBreakpointsHeadline(resp Response) (string, string) {
	f := resp.Fields
	if f == nil {
		f = map[string]any{}
	}
	itemID := fieldInt64(f, "item_id")
	itemName := exStr(f["item_name"])
	if itemName == "" && resp.Entity != nil {
		itemName = resp.Entity.Name
		if itemID == 0 {
			itemID = resp.Entity.ID
		}
	}
	if itemName == "" {
		itemName = fmt.Sprintf("Item %d", itemID)
	}
	if resp.Status != "answered" {
		main := fmt.Sprintf("No held crafting recipe for %s", itemName)
		body := fmt.Sprintf("No held crafting recipe for this item, so skill breakpoints are not recorded. Item %s (#%d) has no annot:foreverfraddons item_source.crafted_by recipe on build %s; this is a measured empty held set, not a claim it cannot be crafted in game.", itemName, itemID, buildOf(resp))
		return main, body
	}
	kind := exStr(f["breakpoint_kind"])
	if kind == "" {
		kind = "grey"
	}
	kindLabel := "Grey"
	if kind == "yellow" {
		kindLabel = "Yellow"
	}
	sourceLabel := exStr(f["skill_threshold_source"])
	if sourceLabel == "" {
		sourceLabel = oracle2.ForeverSkillThresholdSource
	}
	bps := fieldRowList(f["breakpoints"])
	if len(bps) == 0 {
		return fallbackHeadline(resp)
	}
	allSame := true
	for _, bp := range bps {
		if fieldInt64(bp, "value") != fieldInt64(bps[0], "value") {
			allSame = false
		}
	}
	if allSame {
		val := fieldInt64(bps[0], "value")
		main := fmt.Sprintf("%s skill for %s: %d (%s)", kindLabel, itemName, val, craftBreakpointMainSource)
		body := craftBreakpointsBody(resp, f, itemName, itemID, kindLabel, sourceLabel, bps)
		return main, body
	}
	parts := make([]string, 0, len(bps))
	for i, bp := range bps {
		skillName := exStr(bp["skill_line_name"])
		if skillName == "" {
			skillName = fmt.Sprintf("SkillLine #%d", fieldInt64(bp, "skill_line"))
		}
		parts = append(parts, fmt.Sprintf("%d (recipe %d: %s #%d)", fieldInt64(bp, "value"), i+1, skillName, fieldInt64(bp, "recipe_spell_id")))
	}
	main := fmt.Sprintf("%s skill for %s: %s (%s)", kindLabel, itemName, strings.Join(parts, "; "), craftBreakpointMainSource)
	body := craftBreakpointsBody(resp, f, itemName, itemID, kindLabel, sourceLabel, bps)
	return main, body
}

func craftBreakpointsBody(resp Response, f map[string]any, itemName string, itemID int64, kindLabel, sourceLabel string, bps []map[string]any) string {
	attr := exStr(f["crafted_by_attribution"])
	if attr == "" {
		attr = oracle2.ForeverFraddonsAttribution
	}
	lines := make([]string, 0, len(bps))
	for i, bp := range bps {
		spellID := fieldInt64(bp, "recipe_spell_id")
		spellName := exStr(bp["recipe_spell_name"])
		if spellName == "" {
			spellName = fmt.Sprintf("Spell #%d", spellID)
		}
		skillID := fieldInt64(bp, "skill_line")
		skillName := exStr(bp["skill_line_name"])
		if skillName == "" {
			skillName = fmt.Sprintf("SkillLine #%d", skillID)
		}
		src := exStr(bp["skill_threshold_source"])
		if src == "" {
			src = sourceLabel
		}
		lines = append(lines, fmt.Sprintf("Recipe %d: [%s] (#%d), profession %s (#%d): yellow %d, grey %d [%s].",
			i+1, spellName, spellID, skillName, skillID,
			fieldInt64(bp, "yellow_skill"), fieldInt64(bp, "grey_skill"), src))
	}
	body := fmt.Sprintf("%s (#%d) is crafted with %d held recipe(s) from annot:foreverfraddons item_source.crafted_by (source: %s; %s). %s skill-up breakpoints are client-verified from first-party SkillLineAbility on 1.60.1.71619 (%s): %s",
		itemName, itemID, len(bps), exStr(f["crafted_by_source"]), attr, kindLabel, sourceLabel, strings.Join(lines, " "))
	return body
}
