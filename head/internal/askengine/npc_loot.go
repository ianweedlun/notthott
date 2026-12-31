package askengine

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NPC loot-drop union answer + anchored routing for the natural loot phrasings
// ("what does <NPC> drop?", "what drops from <NPC>?", "loot from <NPC>?").
// The union/count matches the NPC API fields.loot/fields.loot_total and the
// HTML Loot table by construction (all three read oracle2.QueryNPCLootForNPC).

var (
	npcLootWhatDoesDropRe  = regexp.MustCompile(`(?i)^what\s+does\s+(.+?)\s+drop\s*[?.!]*$`)
	npcLootWhatDropsFromRe = regexp.MustCompile(`(?i)^what\s+drops\s+from\s+(.+?)\s*[?.!]*$`)
	npcLootLootFromRe      = regexp.MustCompile(`(?i)^loot\s+(?:from|of)\s+(.+?)\s*[?.!]*$`)

	// npcLootExplicitOtherKindRe guards the NPC-only target rule: an explicit
	// item/spell/quest/object prefix ("item 100") is never resolved as an NPC
	// numeric id and falls through to the original intent matching.
	npcLootExplicitOtherKindRe = regexp.MustCompile(`(?i)^(?:item|spell|quest|object)\b`)
)

func matchNPCLootPattern(text string) (string, bool) {
	trimmed := strings.TrimSpace(text)
	for _, re := range []*regexp.Regexp{npcLootWhatDoesDropRe, npcLootWhatDropsFromRe, npcLootLootFromRe} {
		if m := re.FindStringSubmatch(trimmed); m != nil {
			return m[1], true
		}
	}
	return "", false
}

// normalizeNPCLootTarget strips an optional leading "npc" / "npc #" marker
// when the remainder is a numeric NPC id ("npc 4306", "npc #4306" -> "4306").
func normalizeNPCLootTarget(raw string) string {
	t := strings.TrimSpace(cleanExTarget(raw))
	lt := strings.ToLower(t)
	if strings.HasPrefix(lt, "npc") && len(t) > 3 {
		rest := t[3:]
		if rest[0] == ' ' || rest[0] == '\t' || rest[0] == '#' {
			r := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rest), "#"))
			if isAllDigits(r) {
				return r
			}
		}
	}
	return t
}

// npcLootPreDispatch runs in engine.go before itemSourcesPatterns so the
// anchored natural loot phrasings ("what does <NPC> drop?", "what drops from
// <NPC>?", "loot from <NPC>?") route to npc.drops when the target resolves to
// a held NPC. Targets that do not resolve to an NPC (an item name, "item 100",
// an ambiguous non-NPC) fall through untouched so "what drops item 100?" and
// "where does X drop?" keep their item.sources routing.
func npcLootPreDispatch(ctx context.Context, store Store, text string) (*Response, bool) {
	if store == nil {
		return nil, false
	}
	raw, ok := matchNPCLootPattern(text)
	if !ok {
		return nil, false
	}
	target := normalizeNPCLootTarget(raw)
	if target == "" || npcLootExplicitOtherKindRe.MatchString(target) {
		return nil, false
	}
	rec, cands, st := resolveExpandExact(ctx, store, "npc", target)
	switch st {
	case "ok":
		if rec == nil {
			return nil, false
		}
		resp := handleExpandNPCDrops(ctx, store, target)
		return &resp, true
	case "ambiguous":
		return &Response{Status: "ambiguous", Intent: intentNPCDrops, Reason: "npc_ambiguous", Candidates: cands}, true
	default:
		return nil, false
	}
}

// pgCountHeldItemSourceNPCs returns the distinct NPC sources held across both
// loot layers (dropped_by + designed/recorded item_source), used for the honest
// zero-row miss copy field item_source_npcs_held.
func pgCountHeldItemSourceNPCs(ctx context.Context, pool *pgxpool.Pool) int {
	if pool == nil {
		return 0
	}
	var n int
	err := pool.QueryRow(ctx, `
WITH db AS (
  SELECT e->>'npc_id' AS npc_id
    FROM public.statements s, jsonb_array_elements(s.value_json->'npcs') AS e
   WHERE s.kind = 'item_source' AND s.property = 'dropped_by'
     AND jsonb_typeof(s.value_json->'npcs') = 'array'
), des AS (
  SELECT e.el->>'source_id' AS npc_id
    FROM public.v_field_provenance, jsonb_array_elements(value_json::jsonb) AS e(el)
   WHERE kind = 'item_source' AND property IN ('designed', 'recorded')
     AND e.el->>'source_kind' = 'npc'
)
SELECT count(DISTINCT npc_id) FROM (SELECT npc_id FROM db UNION SELECT npc_id FROM des) x`).Scan(&n)
	if err != nil {
		return 0
	}
	return n
}

// formatLootItemCount renders the visible NPC loot count with correct
// pluralization ("1 loot-drop item" vs "N loot-drop items").
func formatLootItemCount(n int) string {
	if n == 1 {
		return "1 loot-drop item"
	}
	return fmt.Sprintf("%d loot-drop items", n)
}

// dropTableCountPhrase renders the inner drop-table count with correct
// pluralization ("1 drop-table entry" vs "N drop-table entries").
func dropTableCountPhrase(n int) string {
	if n == 1 {
		return "1 drop-table entry"
	}
	return fmt.Sprintf("%d drop-table entries", n)
}

// NPCLootForNPCResponse builds the npc.drops answer from the shared oracle2
// held loot-drop union (annot:foreverfraddons item_source.dropped_by +
// designed/recorded item_source rows naming the NPC). The row set/count equals
// the record API fields.loot and the HTML Loot table by construction.
func NPCLootForNPCResponse(rec *RecordData, res *oracle2.NPCLootForNPC, npcSources int, build string) Response {
	const intent = intentNPCDrops
	if rec == nil {
		rec = &RecordData{Kind: "npc"}
	}
	npcEnt := entityFromRecord(rec)
	if res == nil || len(res.Rows) == 0 {
		return Response{
			Status: "not_found", Intent: intent, Reason: "npc_drop_sources_not_recorded",
			Entity: &npcEnt,
			Fields: map[string]any{"item_source_npcs_held": npcSources},
		}
	}

	rows := res.APIRows()
	total := len(rows)

	ls := newLayerSet()
	if res.DroppedByTotal > 0 {
		ls.add(res.DroppedByLayerName(), res.DroppedByBuild, res.DroppedBySource)
	}
	if res.DesignedTotal > 0 {
		ls.add(res.DesignedLayerName(), res.DesignedBuild, res.DesignedSource)
	}
	prov := ls.provenance()
	layers := ls.refs()

	capN := expandRowCap
	if total > capN {
		capN = total
	}
	var alt string
	switch {
	case res.DroppedByTotal > 0 && res.DesignedOnlyTotal > 0:
		alt = fmt.Sprintf("%s (#%d): %s (%s with recorded drop rates, %d game-data-only item-source entries from %s).",
			rec.Name, rec.ID, formatLootItemCount(total), dropTableCountPhrase(res.DroppedByTotal), res.DesignedOnlyTotal, res.DesignedLayerName())
	case res.DroppedByTotal > 0:
		alt = fmt.Sprintf("%s (#%d): %s (%s from %s with recorded drop rates).",
			rec.Name, rec.ID, formatLootItemCount(total), dropTableCountPhrase(res.DroppedByTotal), res.DroppedByLayerName())
	default:
		alt = fmt.Sprintf("%s (#%d): %d designed item-source entries (%s; game-data acquisition, not mob drop rolls; rate not recorded).",
			rec.Name, rec.ID, total, res.DesignedLayerName())
	}

	view := &ViewPayload{
		Kind: viewKindNPCDrops, Mode: "npc_drops",
		Alt: clampExpandAlt(alt), TotalMatch: intPtr(total), Cap: capN, Truncated: false,
		Provenance: prov, Gaps: []GapEntry{}, Rows: rows,
	}
	fields := map[string]any{
		"total_matching":        total,
		"dropped_by_count":      res.DroppedByTotal,
		"designed_count":        res.DesignedTotal,
		"designed_only_count":   res.DesignedOnlyTotal,
		"both_count":            res.BothTotal,
		"item_source_npcs_held": npcSources,
		"loot_provenance": map[string]any{
			"layers":       res.LayerNames(),
			"attribution":  res.AttributionText(),
			"source":       res.SourceText(),
			"target_build": res.TargetBuild(),
			"note":         oracle2.NPCLootNote,
		},
	}
	return Response{
		Status: "answered", Intent: intent,
		Entity: &npcEnt,
		Fields: fields,
		View:   view, Provenance: prov, Layers: layers, Build: build,
	}
}
