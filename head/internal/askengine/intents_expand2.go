package askengine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Ask deterministic expansion phase 2 (fry brief ASK-NO-MODEL-COVERAGE-BRIEF-2026-12-27
// §3 rows 6-8, §6 honesty checklist):
//   - Alias batch onto existing intents: npc.quests_given ("which quests does X
//     give?"), item_set + piece count ("how many pieces are in set 201?"),
//     npc.rare + count from the listed view ("how many rare mobs are in X?").
//   - Generic compare (compare.quests / compare.npcs / compare.sets) over held
//     record facts, fail-closed on name ties. Frozen item/spell compare logic is
//     never modified; compareGenericBranch returns false for it.
//   - holiday.schedule over held kind='holiday' statements (duration, flags,
//     recorded packed date values). Packed Date_N values have no export decode
//     (house /events convention), so no real-world calendar date is ever invented.
//
// Deterministic only: no LLM, model, provider or network egress.

const (
	intentCompareQuests   = "compare.quests"
	intentCompareNPCs     = "compare.npcs"
	intentCompareSets     = "compare.sets"
	intentHolidaySchedule = "holiday.schedule"

	viewKindCompareRecords  = "compare_records"
	viewKindHolidaySchedule = "holiday_schedule"
)

var (
	expand2QuestsGivenRe  = regexp.MustCompile(`(?i)^which\s+quests\s+(?:does|do)\s+(.+?)\s+give\s*[?.!]*$`)
	expand2SetPiecesRe    = regexp.MustCompile(`(?i)^how\s+many\s+(?:pieces?|items?)\s+(?:are|is)\s+in\s+(?:the\s+)?(?:item\s+)?set\s+(.+?)\s*[?.!]*$`)
	expand2RareAreInRe    = regexp.MustCompile(`(?i)^how\s+many\s+rare\s+(?:mobs?|npcs?|elites?)\s+are\s+in\s+(.+?)\s*[?.!]*$`)
	expand2RareInRe       = regexp.MustCompile(`(?i)^how\s+many\s+rare\s+(?:mobs?|npcs?|elites?)\s+in\s+(.+?)\s*[?.!]*$`)
	expand2HolidayWhenRe  = regexp.MustCompile(`(?i)^when\s+is\s+(?:the\s+)?(.+?)\s*[?.!]*$`)
	expand2HolidayStartRe = regexp.MustCompile(`(?i)^when\s+does\s+(?:the\s+)?(.+?)\s+(?:start|begin)\s*[?.!]*$`)

	expand2SetCueRe      = regexp.MustCompile(`(?i)\b(?:item\s+set|set)\b`)
	expand2SetPrefixRe   = regexp.MustCompile(`(?i)^(?:item\s+set|set)\s+`)
	expand2QuestCueRe    = regexp.MustCompile(`(?i)\bquest\b`)
	expand2NPCCueRe      = regexp.MustCompile(`(?i)\bnpc\b`)
	expand2ItemCueRe     = regexp.MustCompile(`(?i)\bitem\b`)
	expand2SpellCueRe    = regexp.MustCompile(`(?i)\bspell\b|\brank\s+\d+\b`)
	expand2HolidayPrefRe = regexp.MustCompile(`(?i)^holiday\s+`)
	expand2NoSetWordRe   = regexp.MustCompile(`(?i)\bitem\s+set\b|\bset\b`)
	expand2NPCPrefixRe   = regexp.MustCompile(`(?i)^npc\s+`)
	expand2QuestPrefixRe = regexp.MustCompile(`(?i)^quest\s+`)
)

// expand2AllPatterns lists every new regex for the hermetic collision gate
// (0 matches across the 323 frozen rows AND the 21 phase-1 rows).
func expand2AllPatterns() []*regexp.Regexp {
	return []*regexp.Regexp{
		expand2QuestsGivenRe, expand2SetPiecesRe,
		expand2RareAreInRe, expand2RareInRe,
		expand2HolidayWhenRe, expand2HolidayStartRe,
	}
}

// expand2PreDispatch runs in engine.go immediately after expandPreDispatch.
// Once a phase-2 pattern matches it answers under its own (or aliased) intent
// with fail-closed statuses and never falls through to item.fact.
func expand2PreDispatch(ctx context.Context, store Store, text string) (*Response, bool) {
	if store == nil {
		return nil, false
	}
	trimmed := strings.TrimSpace(text)
	var resp Response
	switch {
	case expand2QuestsGivenRe.MatchString(trimmed):
		m := expand2QuestsGivenRe.FindStringSubmatch(trimmed)
		resp = npcQuestsGivenAnswer(ctx, store, m[1])
		if resp.Intent == "" {
			resp.Intent = "npc.quests_given"
		}
	case expand2SetPiecesRe.MatchString(trimmed):
		m := expand2SetPiecesRe.FindStringSubmatch(trimmed)
		resp = expand2SetPieceCount(ctx, store, m[1])
	case expand2RareAreInRe.MatchString(trimmed):
		m := expand2RareAreInRe.FindStringSubmatch(trimmed)
		resp = expand2RareCount(ctx, store, m[1])
	case expand2RareInRe.MatchString(trimmed):
		m := expand2RareInRe.FindStringSubmatch(trimmed)
		resp = expand2RareCount(ctx, store, m[1])
	case expand2HolidayWhenRe.MatchString(trimmed):
		m := expand2HolidayWhenRe.FindStringSubmatch(trimmed)
		resp = handleHolidaySchedule(ctx, store, m[1])
	case expand2HolidayStartRe.MatchString(trimmed):
		m := expand2HolidayStartRe.FindStringSubmatch(trimmed)
		resp = handleHolidaySchedule(ctx, store, m[1])
	default:
		return nil, false
	}
	if resp.Intent == "" {
		return nil, false
	}
	resp.Query = trimmed
	return &resp, true
}

func expand2IntPtr(n int) *int { return &n }

func expand2SliceLen(v any) (int, bool) {
	if v == nil {
		return 0, false
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array {
		return rv.Len(), true
	}
	return 0, false
}

// 1a. Alias: how many pieces are in set 201? -> item_set + piece_count field.
func expand2SetPieceCount(ctx context.Context, store Store, rawTarget string) Response {
	target := cleanExTarget(rawTarget)
	r, err := store.QueryItemSet(ctx, target)
	if err != nil || r == nil {
		if errors.Is(err, ErrLayerUnavailable) {
			return Response{Status: "clarify", Intent: "item_set", Reason: "item_set_layer_unavailable"}
		}
		return Response{Status: "not_found", Intent: "item_set", Reason: "item_set_not_found"}
	}
	r.Intent = "item_set"
	if r.Status != "answered" && r.Status != "partial" {
		return *r
	}
	count := 0
	if r.Fields != nil {
		if n, ok := expand2SliceLen(r.Fields["members"]); ok {
			count = n
		} else if r.View != nil && r.View.TotalMatch != nil {
			count = *r.View.TotalMatch
		}
	} else if r.View != nil && r.View.TotalMatch != nil {
		count = *r.View.TotalMatch
	}
	if r.Fields == nil {
		r.Fields = map[string]any{}
	}
	// Count comes from the members list QueryItemSet built, never raw guesses.
	r.Fields["piece_count"] = count
	r.Fields["member_count"] = count
	if r.View != nil {
		r.View.TotalMatch = expand2IntPtr(count)
	}
	return *r
}

// 1b. Alias: how many rare mobs (are) in <zone>? -> npc.rare + rare_count from
// the LIST the rare view builds (View.TotalMatch / Listed), never raw npc_rare
// status rows and never unverified spawn tables.
func expand2RareCount(ctx context.Context, store Store, rawZone string) Response {
	r, err := store.QueryRareNPCs(ctx, strings.TrimSpace(rawZone))
	if err != nil || r == nil {
		if errors.Is(err, ErrLayerUnavailable) {
			return Response{Status: "clarify", Intent: "npc.rare", Reason: "rare_layer_unavailable"}
		}
		return Response{Status: "not_found", Intent: "npc.rare", Reason: "area_zone_not_found"}
	}
	r.Intent = "npc.rare"
	if (r.Status == "answered" || r.Status == "partial") && r.View != nil {
		count := len(r.View.Rows)
		if r.View.Listed != nil {
			count = *r.View.Listed
		} else if r.View.TotalMatch != nil {
			count = *r.View.TotalMatch
		}
		if r.Fields == nil {
			r.Fields = map[string]any{}
		}
		r.Fields["rare_count"] = count
	}
	return *r
}

// 3. holiday.schedule --------------------------------------------------------

// expand2HolidayFlagsText mirrors the house /events WoWDBDefs decoding
// (Holidays.Flags: &1 IsRegionwide, &2 DontShowInCalendar, &4 DontDisplayEnd,
// &8 DontDisplayBanner, &0x10 NotAvailableClientSide). Unknown bits are named,
// never guessed.
func expand2HolidayFlagsText(v int64, ok bool) string {
	if !ok {
		return "Flags not recorded"
	}
	if v == 0 {
		return "No flags (0)"
	}
	bits := []struct {
		mask  int64
		label string
	}{
		{1, "Is regionwide"},
		{2, "Don't show in calendar"},
		{4, "Don't display end"},
		{8, "Don't display banner"},
		{16, "Not available client-side"},
	}
	var parts []string
	known := int64(0)
	for _, b := range bits {
		if v&b.mask != 0 {
			parts = append(parts, b.label)
			known |= b.mask
		}
	}
	if rest := v &^ known; rest != 0 {
		parts = append(parts, fmt.Sprintf("Unknown flag bits %d", rest))
	}
	return strings.Join(parts, " · ") + fmt.Sprintf(" (raw %d)", v)
}

// expand2DurationText renders the held Duration_0 value in hours with a
// human label. Duration_0 is the client Holidays duration in hours (measured:
// Darkmoon Faire 168 h = 7 days, Winter Veil 432 h = 18 days, fishing 2 h).
func expand2DurationText(d int64, ok bool) string {
	if !ok {
		return "Duration not recorded"
	}
	if d >= 24 && d%24 == 0 {
		return fmt.Sprintf("%d hours (%d days)", d, d/24)
	}
	return fmt.Sprintf("%d hours", d)
}

func handleHolidaySchedule(ctx context.Context, store Store, rawTarget string) Response {
	target := strings.TrimSpace(expand2HolidayPrefRe.ReplaceAllString(cleanExTarget(rawTarget), ""))
	pool := expandPGPool(store)
	if pool == nil {
		return Response{
			Status: "clarify", Intent: intentHolidaySchedule, Reason: "holiday_layer_unavailable",
			Fields: map[string]any{"target": target},
		}
	}
	ids, err := pgExpand2HolidayIDs(ctx, pool, target)
	if err != nil {
		return Response{Status: "error", Intent: intentHolidaySchedule, Reason: "holiday_lookup_error", Query: target}
	}
	if len(ids) == 0 {
		return Response{
			Status: "not_found", Intent: intentHolidaySchedule, Reason: "holiday_not_found",
			Fields: map[string]any{"target": target},
		}
	}
	ls := newLayerSet()
	rows := make([]map[string]any, 0, len(ids))
	entities := make([]Entity, 0, len(ids))
	for _, id := range ids {
		idStr := strconv.FormatInt(id, 10)
		frows, qerr := queryFieldRows(ctx, pool, "holiday", idStr, "name", "duration", "flags", "dates")
		if qerr != nil {
			return Response{Status: "error", Intent: intentHolidaySchedule, Reason: "holiday_lookup_error"}
		}
		var name string
		var nameSet, durOK, flagsOK bool
		var dur, flags int64
		dates := []int64{}
		rowLayer, rowBuild := "", ""
		rowLS := newLayerSet()
		for _, f := range frows {
			ls.add(f.Layer, f.Build, f.Source)
			rowLS.add(f.Layer, f.Build, f.Source)
			if rowLayer == "" && f.Layer != "" {
				rowLayer, rowBuild = f.Layer, f.Build
			}
			switch f.Property {
			case "name":
				name, nameSet = jsonScalarString(f.ValueJSON), true
			case "duration":
				dur, durOK = jsonScalarInt(f.ValueJSON)
			case "flags":
				flags, flagsOK = jsonScalarInt(f.ValueJSON)
			case "dates":
				_ = json.Unmarshal([]byte(f.ValueJSON), &dates)
				if dates == nil {
					dates = []int64{}
				}
			}
		}
		if !nameSet {
			name = ""
		}
		displayName := name
		if strings.TrimSpace(displayName) == "" {
			displayName = "(name not available)"
		}
		datesText := fmt.Sprintf("%d recorded calendar values — raw in provenance", len(dates))
		rows = append(rows, map[string]any{
			"id":            id,
			"holiday_id":    id,
			"kind":          "holiday",
			"name":          displayName,
			"name_raw":      name,
			"duration":      dur,
			"duration_set":  durOK,
			"duration_text": expand2DurationText(dur, durOK),
			"flags":         flags,
			"flags_set":     flagsOK,
			"flags_text":    expand2HolidayFlagsText(flags, flagsOK),
			"dates_count":   len(dates),
			"dates_text":    datesText,
			"dates_raw":     dates,
			"layer":         rowLayer,
			"build":         rowBuild,
			"provenance":    strings.Join(rowLS.provenance(), ", "),
		})
		// No holiday detail route exists in this base tree: entities carry no
		// invented link; the row table renders the name + #id as text.
		entities = append(entities, Entity{Kind: "holiday", ID: id, Name: displayName})
	}
	total := len(rows)
	alt := fmt.Sprintf("%s: %d held holiday records (duration, flags, packed calendar counts; no decoded real-world dates held)", rows[0]["name"], total)
	if len(alt) > 240 {
		alt = alt[:237] + "..."
	}
	fields := map[string]any{"holiday_count": total}
	if d, ok := rows[0]["duration"].(int64); ok {
		fields["duration_hours"] = int(d)
	}
	prov := ls.provenance()
	sort.Strings(prov)
	return Response{
		Status:     "answered",
		Intent:     intentHolidaySchedule,
		Entities:   entities,
		Fields:     fields,
		Provenance: prov,
		Layers:     ls.refs(),
		View: &ViewPayload{
			Kind: viewKindHolidaySchedule, Mode: "schedule", Alt: alt,
			TotalMatch: expand2IntPtr(total), Cap: total, Truncated: false,
			Rows: rows, Provenance: prov, Gaps: []GapEntry{},
		},
	}
}

// 2. compare.quests / compare.npcs / compare.sets -----------------------------

type expand2CompareField struct {
	Key   string
	Label string
}

func expand2CompareSpec(kind string) ([]expand2CompareField, string, string) {
	switch kind {
	case "quest":
		return []expand2CompareField{
			{"title", "Title"}, {"level", "Level"}, {"min_level", "Min level"},
			{"side", "Side"}, {"type", "Type"}, {"zone_name", "Zone"},
		}, intentCompareQuests, "quests"
	case "npc":
		return []expand2CompareField{
			{"name", "Name"}, {"subname", "Subname"}, {"level", "Level"}, {"zone_name", "Zone"},
		}, intentCompareNPCs, "npcs"
	default: // item_set
		return []expand2CompareField{
			{"piece_count", "Pieces in set"}, {"required_skill", "Required skill"}, {"required_skill_rank", "Required skill rank"},
		}, intentCompareSets, "sets"
	}
}

func cleanExpand2CompareSide(raw, kind string) string {
	s := cleanExTarget(raw)
	switch kind {
	case "item_set":
		s = strings.TrimSpace(expand2SetPrefixRe.ReplaceAllString(s, ""))
	case "npc":
		s = strings.TrimSpace(expand2NPCPrefixRe.ReplaceAllString(s, ""))
	case "quest":
		s = strings.TrimSpace(expand2QuestPrefixRe.ReplaceAllString(s, ""))
	}
	return s
}

// resolveExpand2Exact: D4 exact ID or exact full-name resolution (quest title
// for quests); name ties return status "ambiguous" with candidates.
func resolveExpand2Exact(ctx context.Context, store Store, kind, rawTarget string) (*RecordData, []Candidate, string) {
	t := cleanExpand2CompareSide(rawTarget, kind)
	if t == "" {
		return nil, nil, "not_found"
	}
	if id, ok := bareID(t); ok {
		rec, err := store.GetRecord(ctx, kind, id)
		if err == nil && rec != nil {
			return rec, nil, "ok"
		}
		return nil, nil, "not_found"
	}
	pool := expandPGPool(store)
	var ids []int64
	if pool != nil {
		got, err := expand2ExactNameIDs(ctx, pool, kind, t)
		if err == nil {
			ids = got
		}
	} else if recs, err := store.SearchRecordsByName(ctx, kind, t); err == nil {
		seen := map[int64]bool{}
		for _, r := range recs {
			matchName := r.Name
			if kind == "quest" {
				if title, ok := r.Fields["title"].(string); ok && title != "" {
					matchName = title
				}
			}
			if strings.EqualFold(strings.TrimSpace(matchName), t) && !seen[r.ID] {
				seen[r.ID] = true
				ids = append(ids, r.ID)
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	}
	if len(ids) == 0 {
		return nil, nil, "not_found"
	}
	recs := make([]RecordData, 0, len(ids))
	for _, id := range ids {
		if rec, err := store.GetRecord(ctx, kind, id); err == nil && rec != nil {
			recs = append(recs, *rec)
		}
	}
	if len(recs) == 1 {
		return &recs[0], nil, "ok"
	}
	if len(recs) > 1 {
		cands := make([]Candidate, 0, len(recs))
		for _, r := range recs {
			cands = append(cands, Candidate{Kind: kind, ID: r.ID, Name: r.Name, Href: kindHref(kind, r.ID)})
		}
		return nil, cands, "ambiguous"
	}
	return nil, nil, "not_found"
}

func expand2CompareFieldValue(rec *RecordData, key string) (any, bool) {
	if rec == nil || rec.Fields == nil {
		return nil, false
	}
	if key == "piece_count" {
		if n, ok := expand2SliceLen(rec.Fields["members"]); ok {
			return n, true
		}
	}
	v, ok := rec.Fields[key]
	if !ok || v == nil {
		return nil, false
	}
	return v, true
}

func expand2DisplayVal(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case nil:
		return ""
	}
	if b, err := json.Marshal(v); err == nil {
		s := string(b)
		if len(s) > 160 {
			s = s[:157] + "..."
		}
		return s
	}
	return fmt.Sprint(v)
}

func expand2ItemExactAny(ctx context.Context, store Store, left, right string) bool {
	_, _, ls := resolveExpand2Exact(ctx, store, "item", left)
	_, _, rs := resolveExpand2Exact(ctx, store, "item", right)
	return ls == "ok" || rs == "ok"
}

// compareGenericBranch is inserted at the very top of compareAnswer. It returns
// handled=false for every frozen item/spell compare shape so the original
// compareAnswer body below runs byte-for-byte unchanged.
func compareGenericBranch(ctx context.Context, store Store, query string) (*Response, bool) {
	if store == nil || !isCompareQuery(query) {
		return nil, false
	}
	leftQ, rightQ, hasPair := splitCompare(query)
	if !hasPair {
		return nil, false
	}
	// Remove "set" / "item set" occurrences so "item set" is not read as an
	// item cue and bare set comparisons still carry the set domain.
	noSet := expand2NoSetWordRe.ReplaceAllString(query, " ")
	domains := map[string]bool{}
	if expand2QuestCueRe.MatchString(noSet) {
		domains["quest"] = true
	}
	if expand2NPCCueRe.MatchString(noSet) {
		domains["npc"] = true
	}
	if expand2SetCueRe.MatchString(query) {
		domains["set"] = true
	}
	itemCue := expand2ItemCueRe.MatchString(noSet) || len(extractIDs(query, "item")) > 0
	spellCue := expand2SpellCueRe.MatchString(query) || len(extractIDs(query, "spell")) > 0
	if itemCue {
		domains["item"] = true
	}
	if spellCue {
		domains["spell"] = true
	}

	if len(domains) == 0 {
		// Bare pair ("Compare Jitters and Tharynn Bouden"): claim for NPC compare
		// only when both sides resolve as NPCs and neither matches an item name;
		// otherwise defer to the original item compare logic.
		_, _, ls := resolveExpand2Exact(ctx, store, "npc", leftQ)
		_, _, rs := resolveExpand2Exact(ctx, store, "npc", rightQ)
		if (ls == "ok" || ls == "ambiguous") && (rs == "ok" || rs == "ambiguous") && !expand2ItemExactAny(ctx, store, leftQ, rightQ) {
			resp := genericCompareAnswer(ctx, store, "npc", leftQ, rightQ)
			return &resp, true
		}
		return nil, false
	}

	// Pick our non-item/spell domain if exactly one of quest/npc/set is named.
	var named []string
	for _, d := range []string{"quest", "npc", "set"} {
		if domains[d] {
			named = append(named, d)
		}
	}
	if len(named) == 0 {
		return nil, false
	}
	recKind := named[0]
	if named[0] == "set" {
		recKind = "item_set"
	}
	if len(named) > 1 || (itemCue && recKind != "item_set") || spellCue {
		_, intent, _ := expand2CompareSpec(recKind)
		resp := Response{
			Status: "clarify", Intent: intent, Reason: "mixed_entity_types_not_supported",
			Query: strings.TrimSpace(query),
		}
		return &resp, true
	}
	resp := genericCompareAnswer(ctx, store, recKind, leftQ, rightQ)
	return &resp, true
}

func genericCompareAnswer(ctx context.Context, store Store, kind, leftRaw, rightRaw string) Response {
	spec, intent, mode := expand2CompareSpec(kind)
	leftQ := cleanExpand2CompareSide(leftRaw, kind)
	rightQ := cleanExpand2CompareSide(rightRaw, kind)
	lRec, lCands, lSt := resolveExpand2Exact(ctx, store, kind, leftQ)
	rRec, rCands, rSt := resolveExpand2Exact(ctx, store, kind, rightQ)

	if lSt == "ambiguous" || rSt == "ambiguous" {
		// AskCandidate.kind enum covers quest and npc (not item_set); for an
		// item_set name tie the options are listed in copy rather than emitted
		// with an out-of-enum kind tag. Candidates stays a non-nil empty slice
		// (never nil -> JSON null, which violates AskResult).
		if kind != "item_set" {
			seen := map[int64]bool{}
			cands := make([]Candidate, 0, len(lCands)+len(rCands))
			for _, c := range append(append([]Candidate{}, lCands...), rCands...) {
				if seen[c.ID] {
					continue
				}
				seen[c.ID] = true
				cands = append(cands, c)
			}
			sort.Slice(cands, func(i, j int) bool { return cands[i].ID < cands[j].ID })
			return Response{Status: "ambiguous", Intent: intent, Reason: "compare_entity_ambiguous", Candidates: cands}
		}
		var opts []string
		for _, c := range append(append([]Candidate{}, lCands...), rCands...) {
			opts = append(opts, fmt.Sprintf("[%s] (#%d)", c.Name, c.ID))
		}
		sort.Strings(opts)
		return Response{
			Status: "ambiguous", Intent: intent, Reason: "compare_entity_ambiguous",
			Candidates: []Candidate{},
			Fields:     map[string]any{"candidate_sets": strings.Join(opts, ", ")},
		}
	}

	if lSt != "ok" || rSt != "ok" {
		var entities []Entity
		var missing []string
		if lRec != nil {
			entities = append(entities, entityFromRecord(lRec))
		} else {
			missing = append(missing, leftQ)
		}
		if rRec != nil {
			entities = append(entities, entityFromRecord(rRec))
		} else {
			missing = append(missing, rightQ)
		}
		return Response{
			Status: "not_found", Intent: intent, Reason: "compare_entity_not_resolved",
			Entities: entities,
			Fields:   map[string]any{"missing_target": strings.Join(missing, ", ")},
		}
	}

	lEnt, rEnt := entityFromRecord(lRec), entityFromRecord(rRec)
	rows := []map[string]any{{
		"field": "_entity", "label": "Record", "is_entity_row": true,
		"left_name": lEnt.Name, "right_name": rEnt.Name,
		"left_href": lEnt.Href, "right_href": rEnt.Href,
		"left_id": lEnt.ID, "right_id": rEnt.ID,
	}}
	missingSet := map[string]bool{}
	var missing []string
	provSet := map[string]bool{}
	var prov []string
	for _, r := range []RecordData{*lRec, *rRec} {
		for _, p := range r.Provenance {
			if !provSet[p] {
				provSet[p] = true
				prov = append(prov, p)
			}
		}
	}
	sort.Strings(prov)

	var layers []LayerRef
	lSeen := map[string]bool{}
	for _, l := range append(append([]LayerRef{}, lRec.Layers...), rRec.Layers...) {
		k := l.Layer + "\x00" + l.Build + "\x00" + l.Source
		if !lSeen[k] {
			lSeen[k] = true
			layers = append(layers, l)
		}
	}
	sort.Slice(layers, func(i, j int) bool {
		if layers[i].Layer != layers[j].Layer {
			return layers[i].Layer < layers[j].Layer
		}
		return layers[i].Build < layers[j].Build
	})

	for _, f := range spec {
		lv, lok := expand2CompareFieldValue(lRec, f.Key)
		rv, rok := expand2CompareFieldValue(rRec, f.Key)
		if !lok {
			missingSet[f.Key] = true
		}
		if !rok {
			missingSet[f.Key] = true
		}
		lt, rt := "not recorded", "not recorded"
		if lok {
			lt = expand2DisplayVal(lv)
		}
		if rok {
			rt = expand2DisplayVal(rv)
		}
		rows = append(rows, map[string]any{
			"field": f.Key, "label": f.Label,
			"left": lv, "right": rv, "left_text": lt, "right_text": rt,
			"left_name": lEnt.Name, "right_name": rEnt.Name,
		})
	}
	for _, f := range spec {
		if missingSet[f.Key] {
			missing = append(missing, f.Key)
		}
	}
	status := "answered"
	if len(missing) > 0 {
		status = "partial"
	}
	total := len(rows)
	alt := fmt.Sprintf("Comparison of %s (#%d) and %s (#%d) over %d held fields", lEnt.Name, lEnt.ID, rEnt.Name, rEnt.ID, len(spec))
	if len(alt) > 240 {
		alt = alt[:237] + "..."
	}
	return Response{
		Status: status, Intent: intent,
		Entities: []Entity{lEnt, rEnt}, Missing: missing,
		Provenance: prov, Layers: layers,
		View: &ViewPayload{
			Kind: viewKindCompareRecords, Mode: mode, Alt: alt,
			TotalMatch: expand2IntPtr(total), Cap: total, Truncated: false,
			Rows: rows, Provenance: prov, Gaps: []GapEntry{},
		},
	}
}

// ------------------------------------------------------------------ Headline

func expand2Headline(resp Response) (string, string) {
	b := buildOf(resp)
	f := resp.Fields
	if f == nil {
		f = map[string]any{}
	}

	switch resp.Intent {
	case intentHolidaySchedule:
		switch resp.Status {
		case "answered":
			n := 0
			if resp.View != nil {
				n = len(resp.View.Rows)
			}
			name := "Holiday"
			durTxt, flagsTxt := "", ""
			if n > 0 {
				name = exStr(resp.View.Rows[0]["name"])
				durTxt = exStr(resp.View.Rows[0]["duration_text"])
				flagsTxt = exStr(resp.View.Rows[0]["flags_text"])
			}
			main := fmt.Sprintf("%s: %s", name, durTxt)
			body := fmt.Sprintf(
				"%d holiday record(s) matched in the held calendar (client Holidays, build %s). Duration_0 is held as hours (%s); flags decode from WoWDBDefs (%s). Packed Date_N values are held per record (shown as recorded value counts; raw integers in row data): the export provides no calendar-date decode, and a resolved real-world next start date and server timezone are not held. No real-world date is invented. Reported, not guessed.",
				n, b, durTxt, flagsTxt)
			return main, body
		case "not_found":
			target := exStr(f["target"])
			return "Holiday not recorded in the held layers", fmt.Sprintf(
				"No exact holiday name or ID %q is recorded in the held holiday calendar (build %s). Only holiday names and IDs present in the held client Holidays rows match; real-world dates are never invented for missing records. Reported, not guessed.", target, b)
		case "clarify":
			return "Holiday data layer unavailable", "The held holiday layer is not available to this store, so holiday duration and calendar values cannot be read here. Reported, not guessed."
		default:
			return "Holiday schedule lookup did not complete", "The held holiday rows could not be read without error; no date or duration was invented. Reported, not guessed."
		}
	}
	return expand2CompareHeadline(resp)
}

func expand2CompareHeadline(resp Response) (string, string) {
	b := buildOf(resp)
	f := resp.Fields
	if f == nil {
		f = map[string]any{}
	}
	// compare.quests / compare.npcs / compare.sets
	kindLabel := "record"
	switch resp.Intent {
	case intentCompareQuests:
		kindLabel = "quest"
	case intentCompareNPCs:
		kindLabel = "NPC"
	case intentCompareSets:
		kindLabel = "item set"
	}
	switch resp.Status {
	case "answered", "partial":
		var names []string
		for _, e := range resp.Entities {
			names = append(names, e.Name)
		}
		if len(names) < 2 {
			return "Comparison resolved to fewer than two records", "Both comparison sides must resolve to held records. Reported, not guessed."
		}
		nFields := 0
		if resp.View != nil && len(resp.View.Rows) > 0 {
			nFields = len(resp.View.Rows) - 1
		}
		main := fmt.Sprintf("Compare %s vs %s", names[0], names[1])
		body := fmt.Sprintf("Compared %d held %s fields side by side (values and missing fields in the table; source layers and builds in provenance).", nFields, kindLabel)
		if len(resp.Missing) > 0 {
			body += " Not recorded on at least one side: " + strings.Join(resp.Missing, ", ") + " (shown as not recorded, never filled in)."
		}
		body += " Reported, not guessed."
		return main, body
	case "ambiguous":
		if opts := exStr(f["candidate_sets"]); opts != "" {
			return "Multiple held item sets share that exact name", "Matching held sets: " + opts + ". No first result is chosen; name an exact set ID to compare. Reported, not guessed."
		}
		return "Multiple held records share that exact name", fmt.Sprintf(
			"%d exact-name candidates are listed below in the held layers (build %s); no first result is chosen. Pick a candidate record ID to compare. Reported, not guessed.", len(resp.Candidates), b)
	case "not_found":
		mt := exStr(f["missing_target"])
		if mt == "" {
			mt = "one or both comparison sides"
		}
		return "Comparison target not in the held layers", fmt.Sprintf(
			"No exact held %s record matched %s by ID or full name (build %s). Short-name aliases and first-ID picks are not substituted. Reported, not guessed.", kindLabel, mt, b)
	default: // clarify
		if resp.Reason == "mixed_entity_types_not_supported" {
			return "Cannot compare across different record types", "Quests, NPCs, item sets, items and spells compare within their own held record type only. Compare two quests, two NPCs, or two item sets in one question. Reported, not guessed."
		}
		return "Comparison needs two targets of one type", "Name two quests, two NPCs, or two item sets (by ID or exact full name) to compare their held fields. Reported, not guessed."
	}
}
