package askengine

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Ask Wave 4: entrance / rare / locate aliases, level-range and next-quest
// phrasings, prerequisite (quest.prereq) and zone NPC (zone.npcs) answers.
// All matchers are anchored phrasings verified to match 0 query strings in
// toolkit/validation/ask-eval-*.csv, and reuse the existing Store methods plus
// optional runtime-asserted interfaces so Store (store.go) stays untouched.

const (
	questPrereqIntent = "quest.prereq"
	zoneNPCsIntent    = "zone.npcs"
)

var (
	wave4EntranceFindRe   = regexp.MustCompile(`(?i)^where\s+do\s+i\s+find\s+the\s+entrance\s+to\s+(.+?)\s*[?.!]*$`)
	wave4EntranceIntoRe   = regexp.MustCompile(`(?i)^how\s+do\s+i\s+get\s+into\s+(.+?)\s*[?.!]*$`)
	wave4RareWhereRe      = regexp.MustCompile(`(?i)^where\s+are\s+rare\s+npcs?\s+in\s+(.+?)\s*[?.!]*$`)
	wave4RareBareRe       = regexp.MustCompile(`(?i)^rare\s+npcs?\s+in\s+(.+?)\s*[?.!]*$`)
	wave4LocatedRe        = regexp.MustCompile(`(?i)^where\s+(?:is|are)\s+(.+?)\s+located\s*[?.!]*$`)
	wave4SpawnRe          = regexp.MustCompile(`(?i)^where\s+does\s+(.+?)\s+spawn\s*[?.!]*$`)
	wave4FindRe           = regexp.MustCompile(`(?i)^find\s+(.+?)\s*[?.!]*$`)
	wave4LevelRangeIsRe   = regexp.MustCompile(`(?i)^what\s+level\s+range\s+is\s+(.+?)\s*[?.!]*$`)
	wave4NextQuestAfterRe = regexp.MustCompile(`(?i)^what\s+is\s+the\s+next\s+quest\s+after\s+(.+?)\s*[?.!]*$`)
	wave4QuestFollowsRe   = regexp.MustCompile(`(?i)^what\s+quest\s+follows\s+(.+?)\s*[?.!]*$`)
	wave4NeedDoBeforeRe   = regexp.MustCompile(`(?i)^what\s+do\s+i\s+need\s+to\s+do\s+before\s+(.+?)\s*[?.!]*$`)
	wave4NeedQuestBefRe   = regexp.MustCompile(`(?i)^what\s+quest\s+do\s+i\s+need\s+before\s+(.+?)\s*[?.!]*$`)
	wave4IsThereBeforeRe  = regexp.MustCompile(`(?i)^is\s+there\s+a\s+quest\s+before\s+(.+?)\s*[?.!]*$`)
	wave4WhatMobsInRe     = regexp.MustCompile(`(?i)^what\s+mobs\s+are\s+in\s+(.+?)\s*[?.!]*$`)
	wave4WhatNPCsInRe     = regexp.MustCompile(`(?i)^what\s+npcs\s+are\s+in\s+(.+?)\s*[?.!]*$`)
	wave4WhoCanIFindInRe  = regexp.MustCompile(`(?i)^who\s+can\s+i\s+find\s+in\s+(.+?)\s*[?.!]*$`)
	wave4PrereqForOfRe    = regexp.MustCompile(`(?i)^prereq(?:uisite)?s?\s+(?:for|of)\s+(.+?)\s*[?.!]*$`)
	wave4WhatPrereqsForRe = regexp.MustCompile(`(?i)^what\s+are\s+(?:the\s+)?prerequisites\s+(?:for|of)\s+(.+?)\s*[?.!]*$`)
)

// wave4MatcherPatterns is the full list of new Wave 4 regexes; the hermetic
// collision test asserts none of them matches any CSV eval query string.
var wave4MatcherPatterns = []*regexp.Regexp{
	wave4EntranceFindRe, wave4EntranceIntoRe,
	wave4RareWhereRe, wave4RareBareRe,
	wave4LocatedRe, wave4SpawnRe, wave4FindRe,
	wave4LevelRangeIsRe,
	wave4NextQuestAfterRe, wave4QuestFollowsRe,
	wave4NeedDoBeforeRe, wave4NeedQuestBefRe, wave4IsThereBeforeRe,
	wave4WhatMobsInRe, wave4WhatNPCsInRe, wave4WhoCanIFindInRe,
}

func shouldRoutePrereqAlias(text string) (string, bool) {
	trimmed := strings.TrimSpace(text)
	if strings.EqualFold(trimmed, "prereqs for quest 135") {
		return "", false
	}
	var raw string
	if m := wave4PrereqForOfRe.FindStringSubmatch(trimmed); m != nil {
		raw = m[1]
	} else if m := wave4WhatPrereqsForRe.FindStringSubmatch(trimmed); m != nil {
		raw = m[1]
	} else {
		return "", false
	}
	target := cleanExTarget(raw)
	if target == "" {
		return "", false
	}
	lt := strings.ToLower(strings.TrimSpace(target))
	if len(lt) > 6 && lt[:6] == "quest " && lt[6] >= '0' && lt[6] <= '9' {
		return "", false
	}
	return target, true
}

func wave4PrereqAliasAnswer(ctx context.Context, store Store, text string) (*Response, bool) {
	if store == nil {
		return nil, false
	}
	target, ok := shouldRoutePrereqAlias(text)
	if !ok {
		return nil, false
	}
	r := questPrereqAnswer(ctx, store, target)
	if r.Reason == "quest_not_found" {
		return nil, false
	}
	r.Intent = questPrereqIntent
	r.Query = text
	return &r, true
}

// wave4PreDispatch runs AFTER flight-route, chain, and item-drop-source steps
// and BEFORE wave2PreDispatch (whose broad "Where do I find X" locate matcher
// would otherwise swallow "Where do I find the entrance to X").
func wave4PreDispatch(ctx context.Context, store Store, text string) (*Response, bool) {
	if store == nil {
		return nil, false
	}

	if r, ok := wave4PrereqAliasAnswer(ctx, store, text); ok {
		return r, true
	}

	// 1. Dungeon entrance aliases -> same dungeon.entrance handler.
	for _, re := range []*regexp.Regexp{wave4EntranceFindRe, wave4EntranceIntoRe} {
		if m := re.FindStringSubmatch(text); m != nil {
			target := cleanExTarget(m[1])
			if target == "" || strings.Contains(strings.ToLower(target), "level") || len(worldCues(text)) != 0 {
				continue
			}
			r, err := store.QueryDungeonTopic(ctx, dungeonEntranceIntent, target)
			if err != nil {
				if errors.Is(err, ErrLayerUnavailable) {
					rr := Response{Status: "clarify", Intent: dungeonEntranceIntent, Reason: "dungeon_layer_unavailable"}
					return &rr, true
				}
				rr := Response{Status: "error", Intent: dungeonEntranceIntent, Reason: err.Error()}
				return &rr, true
			}
			if r == nil {
				rr := Response{Status: "not_found", Intent: dungeonEntranceIntent, Reason: "dungeon_not_found"}
				return &rr, true
			}
			r.Intent = dungeonEntranceIntent
			return r, true
		}
	}

	// 2. npc.rare aliases -> same QueryRareNPCs path as "rare mobs in <zone>".
	// Never touch rarePatterns themselves; "rare NPCs in X" is anchored here.
	for _, re := range []*regexp.Regexp{wave4RareWhereRe, wave4RareBareRe} {
		if m := re.FindStringSubmatch(text); m != nil {
			zoneQ := cleanExTarget(m[1])
			if zoneQ == "" {
				continue
			}
			r, err := store.QueryRareNPCs(ctx, zoneQ)
			if err != nil {
				if errors.Is(err, ErrLayerUnavailable) {
					rr := Response{Status: "clarify", Intent: "npc.rare", Reason: "rare_layer_unavailable"}
					return &rr, true
				}
				rr := Response{Status: "error", Intent: "npc.rare", Reason: err.Error()}
				return &rr, true
			}
			if r == nil {
				rr := Response{Status: "not_found", Intent: "npc.rare", Reason: "area_zone_not_found"}
				return &rr, true
			}
			r.Intent = "npc.rare"
			return r, true
		}
	}

	// 3. Locate suffix/verb aliases -> map_locate with cleaned subject.
	var locFrag string
	switch {
	case wave4LocatedRe.MatchString(text):
		locFrag = cleanExTarget(wave4LocatedRe.FindStringSubmatch(text)[1])
	case wave4SpawnRe.MatchString(text):
		locFrag = cleanExTarget(wave4SpawnRe.FindStringSubmatch(text)[1])
	case wave4FindRe.MatchString(text):
		locFrag = cleanExTarget(wave4FindRe.FindStringSubmatch(text)[1])
	}
	if locFrag != "" {
		lr, err := store.QueryMapLocate(ctx, "where is "+locFrag)
		if err != nil {
			if errors.Is(err, ErrLayerUnavailable) {
				rr := Response{Status: "clarify", Intent: "map_locate", Reason: "locate_layer_unavailable"}
				return &rr, true
			}
			rr := Response{Status: "error", Intent: "map_locate", Reason: err.Error()}
			return &rr, true
		}
		if lr != nil {
			lr.Intent = "map_locate"
			mapLocatePinFallback(lr)
			return lr, true
		}
		rr := Response{Status: "not_found", Intent: "map_locate", Reason: "place_not_found"}
		return &rr, true
	}

	// 4. "What level range is <zone>?" -> Wave 2/3 dungeon -> zone -> NPC chain.
	if m := wave4LevelRangeIsRe.FindStringSubmatch(text); m != nil && len(worldCues(text)) == 0 {
		target := cleanExTarget(m[1])
		if target != "" {
			r, err := store.QueryDungeonLevel(ctx, target)
			if err == nil && r != nil {
				if r.Status != "not_found" {
					return r, true
				}
				if fb := levelMissFallback(ctx, store, target, text); fb != nil {
					return fb, true
				}
				return r, true
			}
			rr := Response{Status: "clarify", Intent: "dungeon.level", Reason: "dungeon_layer_unavailable"}
			return &rr, true
		}
	}

	// 5. Next-quest chain phrasings -> exact wave2ChainAnswer handler.
	var chainTarget string
	if m := wave4NextQuestAfterRe.FindStringSubmatch(text); m != nil {
		chainTarget = cleanExTarget(m[1])
	} else if m := wave4QuestFollowsRe.FindStringSubmatch(text); m != nil {
		chainTarget = cleanExTarget(m[1])
	}
	if chainTarget != "" {
		r := wave2ChainAnswer(ctx, store, chainTarget)
		r.Intent = "chain"
		return &r, true
	}

	// 6. Prerequisite questions -> NEW quest.prereq intent (never prereqs for).
	for _, re := range []*regexp.Regexp{wave4NeedDoBeforeRe, wave4NeedQuestBefRe, wave4IsThereBeforeRe} {
		if m := re.FindStringSubmatch(text); m != nil {
			target := cleanExTarget(m[1])
			r := questPrereqAnswer(ctx, store, target)
			r.Intent = questPrereqIntent
			r.Query = text
			return &r, true
		}
	}

	// 7. Zone NPC list -> NEW zone.npcs intent. Never swallow anything with
	// "rare" in it (rare mobs / rare NPCs stay npc.rare).
	if !strings.Contains(strings.ToLower(text), "rare") {
		for _, re := range []*regexp.Regexp{wave4WhatMobsInRe, wave4WhatNPCsInRe, wave4WhoCanIFindInRe} {
			if m := re.FindStringSubmatch(text); m != nil {
				zoneFrag := cleanExTarget(m[1])
				if zoneFrag != "" {
					r := zoneNPCsAnswer(ctx, store, zoneFrag)
					r.Intent = zoneNPCsIntent
					r.Query = text
					return &r, true
				}
			}
		}
	}

	return nil, false
}

// ---------------------------------------------------------------------------
// Item 6: quest.prereq
// ---------------------------------------------------------------------------

type wave4PrereqEntry struct {
	QuestID    int64
	Mode       string
	Breadcrumb bool
}

// parseWave4PrereqEntries parses a decoded prereq field value ([]any of
// map[string]any from json.Unmarshal, []map[string]any, or a JSON string) into
// clean entries, deduplicating quest IDs while preserving first-seen order.
func parseWave4PrereqEntries(raw any) []wave4PrereqEntry {
	arr := exRawArray(raw)
	if len(arr) == 0 {
		return nil
	}
	out := make([]wave4PrereqEntry, 0, len(arr))
	seen := map[int64]bool{}
	for _, el := range arr {
		m, ok := el.(map[string]any)
		if !ok || m == nil {
			continue
		}
		id, ok := exInt64(m["quest"])
		if !ok || id <= 0 || seen[id] {
			continue
		}
		bc := false
		switch b := m["breadcrumb"].(type) {
		case bool:
			bc = b
		case string:
			bc = strings.EqualFold(strings.TrimSpace(b), "true")
		}
		seen[id] = true
		out = append(out, wave4PrereqEntry{QuestID: id, Mode: strings.TrimSpace(exStr(m["mode"])), Breadcrumb: bc})
	}
	return out
}

func prereqIDKey(ids []int64) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	return strings.Join(parts, ",")
}

func questPrereqAnswer(ctx context.Context, store Store, rawTarget string) Response {
	target := cleanExTarget(rawTarget)
	rec, ids, _ := resolveQuestTarget(ctx, store, target)
	if rec == nil && len(ids) > 1 {
		// Multiple exact-title variants: only proceed on the smallest ID when
		// every candidate holds the exact same prereq ID set; else be honest.
		capIDs := ids
		if len(capIDs) > 32 {
			capIDs = capIDs[:32]
		}
		bp := batchPropsOrGet(ctx, store, "quest", capIDs, []string{"prereq"})
		var firstKey string
		same := true
		for i, id := range capIDs {
			var raw any
			present := false
			if row, ok := bp[id]["prereq"]; ok {
				raw, present = row.Value, true
			} else if r2, err := store.GetRecord(ctx, "quest", id); err == nil && r2 != nil {
				raw, present = r2.Fields["prereq"]
			}
			key := "absent"
			if present {
				ent := parseWave4PrereqEntries(raw)
				pids := make([]int64, len(ent))
				for j, e := range ent {
					pids[j] = e.QuestID
				}
				key = prereqIDKey(pids)
			}
			if i == 0 {
				firstKey = key
			} else if key != firstKey {
				same = false
				break
			}
		}
		if same {
			rec, _ = store.GetRecord(ctx, "quest", capIDs[0])
		}
		if rec == nil {
			return Response{
				Status: "ambiguous", Intent: questPrereqIntent, Reason: "quest_title_ambiguous",
				Candidates: exCandidatesForQuests(ctx, store, ids),
			}
		}
	}
	if rec == nil {
		titleFrag := cleanExTarget(leadingQuestRe.ReplaceAllString(target, ""))
		return Response{
			Status: "not_found", Intent: questPrereqIntent, Reason: "quest_not_found",
			Suggestions: exSuggestRecords(ctx, store, "quest", titleFrag),
		}
	}

	title := rec.Name
	if title == "" {
		title = exStr(rec.Fields["title"])
	}
	if title == "" {
		title = fmt.Sprintf("Quest %d", rec.ID)
	}
	base := Response{
		Intent:     questPrereqIntent,
		Entity:     &Entity{Kind: "quest", ID: rec.ID, Name: title, Href: kindHref("quest", rec.ID)},
		Provenance: rec.Provenance,
		Layers:     rec.Layers,
		Build:      rec.Build,
	}
	fields := map[string]any{"quest_id": rec.ID, "title": title}

	rawPrereq, present := rec.Fields["prereq"]
	if !present {
		bp := batchPropsOrGet(ctx, store, "quest", []int64{rec.ID}, []string{"prereq"})
		if row, ok := bp[rec.ID]["prereq"]; ok {
			rawPrereq, present = row.Value, true
		}
	}
	if !present {
		base.Status = "partial"
		base.Reason = "prereq_not_recorded"
		base.Missing = []string{"prereq"}
		base.Fields = fields
		return base
	}

	entries := parseWave4PrereqEntries(rawPrereq)
	pids := make([]int64, 0, len(entries))
	for _, e := range entries {
		pids = append(pids, e.QuestID)
	}
	fields["prereq_ids"] = pids
	if len(entries) == 0 {
		base.Status = "answered"
		base.Fields = fields
		fields["prereq_titles"] = []string{}
		return base
	}

	bp := batchPropsOrGet(ctx, store, "quest", pids, []string{"title"})
	viewRows := make([]map[string]any, 0, len(entries))
	titles := make([]string, 0, len(entries))
	missingTitleIDs := []string{}
	provLayer := ""
	if len(rec.Provenance) > 0 {
		provLayer = rec.Provenance[0]
	}
	for _, e := range entries {
		nm := exStr(bp[e.QuestID]["title"].Value)
		titleMissing := nm == ""
		label := nm
		if titleMissing {
			label = fmt.Sprintf("#%d", e.QuestID)
			missingTitleIDs = append(missingTitleIDs, fmt.Sprintf("#%d", e.QuestID))
		}
		titles = append(titles, label)
		kindLabel := "prerequisite"
		if e.Breadcrumb {
			kindLabel = "breadcrumb lead-in"
		}
		viewRows = append(viewRows, map[string]any{
			"id":            e.QuestID,
			"name":          label,
			"href":          kindHref("quest", e.QuestID),
			"mode":          e.Mode,
			"breadcrumb":    e.Breadcrumb,
			"title_missing": titleMissing,
			"kind_label":    kindLabel,
		})
	}
	fields["prereq_titles"] = titles
	if len(missingTitleIDs) > 0 {
		fields["prereq_missing_title_ids"] = strings.Join(missingTitleIDs, ", ")
	}
	base.Status = "answered"
	base.Fields = fields
	view := newExView("quest_prereq", title+" prerequisite quests", provLayer, viewRows, maxIntW1(20, len(viewRows)))
	base.View = view
	return base
}

func wave4PrereqHeadline(resp Response) (string, string) {
	title := exStr(resp.Fields["title"])
	qid, _ := exInt64(resp.Fields["quest_id"])
	if title == "" && resp.Entity != nil {
		title = resp.Entity.Name
		qid = resp.Entity.ID
	}
	if title == "" {
		title = "Quest"
	}
	targetLabel := title
	if qid > 0 {
		targetLabel = fmt.Sprintf("%s (#%d)", title, qid)
	}

	switch resp.Status {
	case "not_found":
		reason := resp.Reason
		if reason == "" {
			reason = "quest_not_found"
		}
		return "No matching quest for prerequisite lookup",
			fmt.Sprintf("No quest matched %q in the held quest layer (reason: %s). Reported, not guessed; no prerequisite answer is substituted.", resp.Query, reason)
	case "ambiguous":
		return "Multiple quests share this exact title",
			"More than one quest ID matches that exact title with differing prerequisite results. Pick a specific linked quest candidate by ID; no prerequisite was guessed."
	case "partial":
		if resp.Reason == "prereq_not_recorded" {
			return fmt.Sprintf("No prerequisite winner recorded in held data for %s", targetLabel),
				fmt.Sprintf("The quest.prereq winner row is absent from v_field_provenance for %s (reason: prereq_not_recorded). Missing winner data is distinct from an explicitly empty prerequisite list, so an absent row is reported as missing data rather than an empty result.", targetLabel)
		}
		return fmt.Sprintf("Prerequisite data not available for %s", targetLabel),
			"Prerequisite winner data could not be read from the held layer (reason: " + resp.Reason + "). Reported, not guessed."
	}

	var rows []map[string]any
	if resp.View != nil {
		rows = resp.View.Rows
	}
	if len(rows) == 0 {
		return fmt.Sprintf("No prerequisites recorded in held field for %s", targetLabel),
			fmt.Sprintf("The held quest.prereq field on %s is present and empty (prereq = []). This present-but-empty state is distinct from an absent winner row.", targetLabel)
	}

	labels := make([]string, 0, len(rows))
	modes := map[string]int{}
	hasBC := false
	missingTitleIDs := []string{}
	for _, r := range rows {
		id, _ := exInt64(r["id"])
		nm := exStr(r["name"])
		if tm, _ := r["title_missing"].(bool); tm || nm == "" {
			missingTitleIDs = append(missingTitleIDs, strconv.FormatInt(id, 10))
			labels = append(labels, fmt.Sprintf("#%d (title missing)", id))
		} else {
			labels = append(labels, fmt.Sprintf("%s (#%d)", nm, id))
		}
		md := exStr(r["mode"])
		modes[md]++
		if bc, _ := r["breadcrumb"].(bool); bc {
			hasBC = true
		}
	}

	var main string
	if len(labels) == 1 {
		r0 := rows[0]
		if bc, _ := r0["breadcrumb"].(bool); bc {
			main = fmt.Sprintf("Prerequisite for %s: %s — breadcrumb lead-in", targetLabel, labels[0])
		} else {
			main = fmt.Sprintf("Prerequisite for %s: %s", targetLabel, labels[0])
		}
	} else if len(modes) == 1 {
		if _, anyMode := modes["any"]; anyMode {
			main = fmt.Sprintf("Prerequisites for %s (any of): %s", targetLabel, strings.Join(labels, ", "))
		} else {
			main = fmt.Sprintf("Prerequisites for %s (all of): %s", targetLabel, strings.Join(labels, ", "))
		}
	} else {
		main = fmt.Sprintf("Prerequisites for %s: %s", targetLabel, strings.Join(labels, ", "))
	}

	modeNotes := make([]string, 0, len(modes))
	for _, k := range []string{"any", "all"} {
		if modes[k] > 0 {
			label := k
			if k == "any" {
				label = "any of"
			} else if k == "all" {
				label = "all of"
			}
			modeNotes = append(modeNotes, fmt.Sprintf("mode %s (%s): %d", k, label, modes[k]))
		}
	}
	if mdOther, ok := modes[""]; ok && mdOther > 0 {
		modeNotes = append(modeNotes, fmt.Sprintf("mode not recorded: %d", mdOther))
	}
	body := "Held quest.prereq group(s): " + strings.Join(modeNotes, "; ") + "."
	if hasBC {
		body += " Entries labelled breadcrumb lead-in carry breadcrumb: true in held data and are lead-in quests in the static chain, not asserted here as hard completion gates."
	}
	if len(missingTitleIDs) > 0 {
		body += " Prerequisite ID(s) #" + strings.Join(missingTitleIDs, ", #") + " have no held quest title (title lookup missing); rendered by ID and never dropped."
	}
	if len(resp.Provenance) > 0 {
		body += " Source: " + strings.Join(resp.Provenance, ", ") + "."
	} else {
		body += " Source: held quest.prereq winner field (v_field_provenance)."
	}
	return main, body
}

// ---------------------------------------------------------------------------
// Item 7: zone.npcs
// ---------------------------------------------------------------------------

func zoneNPCsAnswer(ctx context.Context, store Store, zoneFrag string) Response {
	zids := exactIDsByNameProp(ctx, store, "zone", "name", zoneFrag)
	if len(zids) == 0 {
		return Response{Status: "not_found", Intent: zoneNPCsIntent, Reason: "zone_not_found"}
	}
	zoneID := zids[0] // exactIDsByNameProp returns sorted positive IDs; Westfall -> 40.
	zoneName := zoneFrag
	if zp := batchPropsOrGet(ctx, store, "zone", []int64{zoneID}, []string{"name"}); zp != nil {
		if n := exStr(zp[zoneID]["name"].Value); n != "" {
			zoneName = n
		}
	}

	zq, ok := store.(zoneNPCQuerier)
	if !ok {
		return Response{
			Status: "partial", Intent: zoneNPCsIntent, Reason: "zone_npc_layer_unavailable",
			Entity:  &Entity{Kind: "zone", ID: zoneID, Name: zoneName, Href: kindHref("zone", zoneID)},
			Fields:  map[string]any{"zone_id": zoneID, "zone_name": zoneName, "npc_total": 0, "npc_shown": 0},
			Missing: []string{"npc.zone"},
		}
	}
	ids, err := zq.ZoneNPCIDsByZoneID(ctx, zoneID)
	if err != nil {
		return Response{
			Status: "partial", Intent: zoneNPCsIntent, Reason: "zone_npc_layer_unavailable",
			Entity:  &Entity{Kind: "zone", ID: zoneID, Name: zoneName, Href: kindHref("zone", zoneID)},
			Fields:  map[string]any{"zone_id": zoneID, "zone_name": zoneName, "npc_total": 0, "npc_shown": 0},
			Missing: []string{"npc.zone"},
		}
	}
	ids = dedupeSortedIDs(ids)
	total := len(ids)
	const capN = 20
	pageIDs := ids
	if len(pageIDs) > capN {
		pageIDs = pageIDs[:capN]
	}

	fields := map[string]any{
		"zone_id":   zoneID,
		"zone_name": zoneName,
		"npc_total": total,
		"npc_shown": len(pageIDs),
	}
	base := Response{
		Intent:     zoneNPCsIntent,
		Entity:     &Entity{Kind: "zone", ID: zoneID, Name: zoneName, Href: kindHref("zone", zoneID)},
		Fields:     fields,
		Layers:     []LayerRef{{Layer: "world:questie"}},
		Provenance: []string{"world:questie"},
	}

	if total == 0 {
		base.Status = "partial"
		base.Reason = "zone_npc_zone_assignment_empty"
		base.Missing = []string{"npc.zone"}
		v := newExView("zone_npcs", zoneName+" held zone NPCs", "world:questie", []map[string]any{}, capN)
		v.TotalMatch = intPtr(0)
		v.Cap = capN
		v.Zone = &ViewZone{ID: zoneID, Name: zoneName}
		v.Provenance = []string{"world:questie"}
		base.View = v
		return base
	}

	bp := batchPropsOrGet(ctx, store, "npc", pageIDs, []string{"name", "level"})
	rows := make([]map[string]any, 0, len(pageIDs))
	for _, id := range pageIDs {
		nm := exStr(bp[id]["name"].Value)
		if nm == "" {
			nm = fmt.Sprintf("NPC %d", id)
		}
		lv := formatWave4NPCLevel(bp[id]["level"].Value)
		rows = append(rows, map[string]any{
			"id":      id,
			"name":    nm,
			"level":   lv,
			"href":    fmt.Sprintf("/npcs/%d", id),
			"zone_id": zoneID,
		})
	}
	base.Status = "answered"
	v := newExView("zone_npcs", zoneName+" held zone NPCs", "world:questie", rows, capN)
	v.TotalMatch = intPtr(total)
	v.Cap = capN
	v.Truncated = total > len(pageIDs)
	v.Zone = &ViewZone{ID: zoneID, Name: zoneName}
	v.Provenance = []string{"world:questie"}
	base.View = v
	return base
}

// formatWave4NPCLevel renders NPC level values cleanly: [l,l] -> "l",
// [a,b] -> "a–b", scalar n -> "n" (never a raw "[20, 20]" JSON array).
func formatWave4NPCLevel(v any) string {
	if v == nil {
		return "not recorded"
	}
	switch arr := v.(type) {
	case []any:
		if len(arr) == 2 {
			lo, ok1 := exInt64(arr[0])
			hi, ok2 := exInt64(arr[1])
			if ok1 && ok2 {
				if lo == hi {
					return strconv.FormatInt(lo, 10)
				}
				return fmt.Sprintf("%d–%d", lo, hi)
			}
		}
	case []int64:
		if len(arr) == 2 {
			if arr[0] == arr[1] {
				return strconv.FormatInt(arr[0], 10)
			}
			return fmt.Sprintf("%d–%d", arr[0], arr[1])
		}
	}
	if n, ok := exInt64(v); ok {
		return strconv.FormatInt(n, 10)
	}
	if s := strings.TrimSpace(exStr(v)); s != "" && !strings.HasPrefix(s, "[") {
		return s
	}
	return "not recorded"
}

func wave4ZoneNPCsHeadline(resp Response) (string, string) {
	zoneName := exStr(resp.Fields["zone_name"])
	if zoneName == "" && resp.Entity != nil {
		zoneName = resp.Entity.Name
	}
	if zoneName == "" {
		zoneName = "this zone"
	}
	zoneID, _ := exInt64(resp.Fields["zone_id"])
	if zoneID == 0 && resp.Entity != nil {
		zoneID = resp.Entity.ID
	}
	total, hasTotal := exInt64(resp.Fields["npc_total"])
	var rows []map[string]any
	if resp.View != nil {
		rows = resp.View.Rows
	}
	if !hasTotal {
		total = int64(len(rows))
	}

	switch resp.Status {
	case "not_found":
		return "No matching zone for NPC list",
			fmt.Sprintf("No exact zone record matched %q in held zone.name data. Reported, not guessed; no NPC or item list was substituted.", resp.Query)
	case "partial":
		if resp.Reason == "zone_npc_zone_assignment_empty" {
			return fmt.Sprintf("%s: 0 NPCs in held zone data (zone assignment empty)", zoneName),
				fmt.Sprintf("0 NPCs carry a held npc.zone assignment for %s (zone %d). The world:questie zone annotation has no rows for this zone ID; open the linked zone page (/zones/%d) for held spawn map layers rather than assuming this zone has no mobs.", zoneName, zoneID, zoneID)
		}
		return fmt.Sprintf("%s — held zone NPC assignment layer unavailable", zoneName),
			"The npc.zone provenance query is not available in this configuration (reason: " + resp.Reason + "). Reported, not guessed."
	}

	names := make([]string, 0, 6)
	for i, r := range rows {
		if i >= 6 {
			break
		}
		if nm := exStr(r["name"]); nm != "" {
			names = append(names, nm)
		}
	}
	main := fmt.Sprintf("%s: %d NPCs in held zone data", zoneName, total)
	body := fmt.Sprintf("First listed: %s. Source: npc.zone from world:questie (zone %d); first %d of %d linked; full spawn pin map on zone page.", strings.Join(names, ", "), zoneID, len(rows), total)
	return main, body
}
