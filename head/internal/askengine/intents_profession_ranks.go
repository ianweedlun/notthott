package askengine

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// Deterministic profession-rank trainer intents:
//
//	"where can I learn <profession>?"            -> profession.rank_trainers
//	"where do I learn Expert <profession>?"      -> profession.rank_trainers
//	"who teaches <profession>?"                  -> profession.rank_trainers
//
// The intercept matches ONLY when the captured target equals a held
// skill_line_name (with an optional rank prefix) from the held
// annot:foreverfraddons skill_line.rank_trainers statements — every other
// learning/trainer query falls through to the existing trainers.taught_by
// behavior unchanged. Data comes from the held profession-rank trainer lists
// (server trainer-list data plus recorded Forever trainer lists); absence from
// held lists is never asserted as proof no trainer exists. No LLM, no guessed
// skill line names, no hardcoded profession names.

const (
	intentProfessionRankTrainers   = "profession.rank_trainers"
	viewKindProfessionRankTrainers = "profession_rank_trainers"
)

var professionRankLearnRe = regexp.MustCompile(`(?i)^(?:where\s+(?:can|do)\s+i\s+(?:learn|train)|how\s+(?:can|do)\s+i\s+learn|who\s+teaches|who\s+can\s+teach\s+me)\s+(.+?)$`)

// professionRankTrainerStore is the optional store extension exposing the
// shared held profession-rank trainer index.
type professionRankTrainerStore interface {
	ProfessionRankTrainerIndex(ctx context.Context) (*oracle2.ProfessionRankTrainerIndex, error)
}

// ProfessionRankTrainerIndex loads the held skill_line.rank_trainers index from
// PostgreSQL.
func (s *Oracle2Store) ProfessionRankTrainerIndex(ctx context.Context) (*oracle2.ProfessionRankTrainerIndex, error) {
	if s == nil || s.pool == nil {
		return nil, nil
	}
	return oracle2.LoadProfessionRankTrainerIndex(ctx, s.pool)
}

// normalizeProfessionRankQuery lowercases, strips trailing sentence
// punctuation, and collapses whitespace.
func normalizeProfessionRankQuery(text string) string {
	s := strings.ToLower(strings.TrimSpace(text))
	s = strings.TrimRight(s, "?!. \t\r\n")
	return strings.Join(strings.Fields(s), " ")
}

type professionRankMatch struct {
	Held          *oracle2.HeldSkillLineRankTrainers
	Step          int
	RankSpecified bool
}

// matchProfessionRankTarget matches a normalized target against the held skill
// line names: "<rankword> <skill_line_name>" (explicit rank) or bare
// "<skill_line_name>" (default Apprentice). ok is false when nothing matches —
// the caller then must not intercept.
func matchProfessionRankTarget(idx *oracle2.ProfessionRankTrainerIndex, target string) (professionRankMatch, bool) {
	t := strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(target))), " ")
	if t == "" || idx == nil {
		return professionRankMatch{}, false
	}
	for _, id := range idx.SkillLineIDs {
		held := idx.BySkillLine[id]
		if held == nil {
			continue
		}
		name := strings.Join(strings.Fields(strings.ToLower(held.SkillLineName)), " ")
		if name == "" {
			continue
		}
		if t == name {
			return professionRankMatch{Held: held, Step: 1, RankSpecified: false}, true
		}
		for step := 1; step <= 4; step++ {
			label := strings.ToLower(oracle2.ProfessionRankLabel(step))
			if label != "" && t == label+" "+name {
				return professionRankMatch{Held: held, Step: step, RankSpecified: true}, true
			}
		}
	}
	return professionRankMatch{}, false
}

// professionRankTrainersPreDispatch runs early in dispatch (before the broad
// NPC/expansion waves and before trainers.taught_by) and intercepts only when
// the captured target matches a held skill_line_name so non-profession
// learning queries keep their existing behavior.
func professionRankTrainersPreDispatch(ctx context.Context, store Store, text string) (*Response, bool) {
	if store == nil {
		return nil, false
	}
	norm := normalizeProfessionRankQuery(text)
	m := professionRankLearnRe.FindStringSubmatch(norm)
	if m == nil {
		return nil, false
	}
	target := strings.TrimSpace(m[1])
	if target == "" {
		return nil, false
	}
	ps, ok := store.(professionRankTrainerStore)
	if !ok {
		return nil, false
	}
	idx, err := ps.ProfessionRankTrainerIndex(ctx)
	if err != nil || idx == nil || len(idx.SkillLineIDs) == 0 {
		return nil, false
	}
	match, ok := matchProfessionRankTarget(idx, target)
	if !ok {
		return nil, false
	}
	resp := professionRankTrainersAnswer(ctx, store, idx, match)
	resp.Query = strings.TrimSpace(text)
	return &resp, true
}

func professionRankNPCName(ctx context.Context, store Store, id int64) (string, *layerSet) {
	ls := newLayerSet()
	rec, err := store.GetRecord(ctx, "npc", id)
	if err == nil && rec != nil {
		if len(rec.Layers) > 0 {
			ls.merge(&layerSet{seen: map[string]bool{}, list: rec.Layers})
		}
		if strings.TrimSpace(rec.Name) != "" {
			return strings.TrimSpace(rec.Name), ls
		}
	}
	return fmt.Sprintf("NPC %d", id), ls
}

func professionRankPayloadMeta(held *oracle2.HeldSkillLineRankTrainers) (layer, attribution, source, build, sliceBuild, commit, derivation string) {
	layer = oracle2.ProfessionRankTrainersLayer
	attribution = oracle2.ForeverFraddonsAttribution
	build = "1.60.1.71542"
	derivation = oracle2.ProfessionRankTrainersDerivation
	if held != nil {
		if held.Attribution != "" {
			attribution = held.Attribution
		}
		if held.Source != "" {
			source = held.Source
		}
		if held.TargetBuild != "" {
			build = held.TargetBuild
		}
		if held.SliceBuild != "" {
			sliceBuild = held.SliceBuild
		}
		if held.SourceCommit != "" {
			commit = held.SourceCommit
		}
		if held.Derivation != "" {
			derivation = held.Derivation
		}
	}
	if source == "" {
		source = "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / prank"
	}
	return
}

func professionRankTrainersAnswer(ctx context.Context, store Store, idx *oracle2.ProfessionRankTrainerIndex, match professionRankMatch) Response {
	held := match.Held
	layer, attribution, source, build, sliceBuild, commit, derivation := professionRankPayloadMeta(held)
	ls := newLayerSet()
	ls.add(layer, build, source)

	heldRanks := idx.HeldRankLabels(held.SkillLine)
	requestedStep := match.Step
	rankLabel := oracle2.ProfessionRankLabel(requestedStep)
	if rankLabel == "" {
		rankLabel = "Apprentice"
		requestedStep = 1
	}

	// Select the rank to answer. A specified rank must be present; a bare
	// profession query defaults to Apprentice (step 1), falling back to the
	// first held step when Apprentice is absent.
	selectedRank := -1
	fallbackStep := false
	if match.RankSpecified {
		if len(idx.SkillLineRankStep(held.SkillLine, requestedStep)) > 0 {
			selectedRank = requestedStep
		}
	} else {
		if len(idx.SkillLineRankStep(held.SkillLine, requestedStep)) > 0 {
			selectedRank = requestedStep
		} else if held != nil && len(held.Ranks) > 0 {
			selectedRank = held.Ranks[0].Step
			fallbackStep = true
		}
	}

	otherRankSet := make([]string, 0, len(heldRanks))
	for _, label := range heldRanks {
		if selectedRank > 0 && label == oracle2.ProfessionRankLabel(selectedRank) {
			continue
		}
		otherRankSet = append(otherRankSet, label)
	}

	fields := map[string]any{
		"skill_line":            held.SkillLine,
		"skill_line_name":       held.SkillLineName,
		"rank_specified":        match.RankSpecified,
		"held_ranks":            heldRanks,
		"attribution":           attribution,
		"source":                source,
		"layer":                 layer,
		"target_build":          build,
		"slice_build":           sliceBuild,
		"source_commit":         commit,
		"derivation":            derivation,
		"provenance_note":       oracle2.ProfessionRankTrainersNote,
		"other_held_ranks":      otherRankSet,
		"rank_default_fallback": fallbackStep,
		"requested_step":        requestedStep,
		"requested_rank_label":  rankLabel,
	}

	if selectedRank <= 0 {
		// Rank specified but not held, or a held skill line with no held ranks:
		// honest partial answer, never invented NPCs, never not_found.
		fields["step"] = requestedStep
		fields["rank_label"] = rankLabel
		fields["rank_present"] = false
		fields["recorded_count"] = 0
		fields["total_matching"] = 0
		fields["npc_ids"] = []int64{}
		rows := []map[string]any{}
		view := &ViewPayload{
			Kind:       viewKindProfessionRankTrainers,
			Alt:        professionRankPartialAlt(rankLabel, held.SkillLineName, heldRanks),
			TotalMatch: intPtr(0),
			Cap:        200,
			Rows:       rows,
			Provenance: ls.provenance(),
			Gaps:       []GapEntry{},
		}
		normalizeView(view)
		view.Zone = nil
		view.ZoneCandidates = []ViewZone{}
		view.Filters = nil
		view.ByLevelBand = []ViewAreaBand{}
		view.Suggestions = []ViewAreaSuggestion{}
		return Response{
			Status:     "partial",
			Intent:     intentProfessionRankTrainers,
			Reason:     "profession_rank_not_held",
			Fields:     fields,
			View:       view,
			Provenance: ls.provenance(),
			Layers:     ls.refs(),
		}
	}

	actualLabel := oracle2.ProfessionRankLabel(selectedRank)
	if actualLabel == "" {
		actualLabel = rankLabel
	}
	npcIDs := idx.SkillLineRankStep(held.SkillLine, selectedRank)
	rows := make([]map[string]any, 0, len(npcIDs))
	entities := make([]Entity, 0, len(npcIDs))
	names := make([]string, 0, len(npcIDs))
	for _, npcID := range npcIDs {
		name, nls := professionRankNPCName(ctx, store, npcID)
		ls.merge(nls)
		names = append(names, name)
		entities = append(entities, Entity{Kind: "npc", ID: npcID, Name: name, Href: fmt.Sprintf("/npcs/%d", npcID)})
		rows = append(rows, map[string]any{
			"npc_id":          npcID,
			"name":            name,
			"href":            fmt.Sprintf("/npcs/%d", npcID),
			"skill_line":      held.SkillLine,
			"skill_line_name": held.SkillLineName,
			"step":            selectedRank,
			"rank_label":      actualLabel,
			"provenance":      fmt.Sprintf("%s (%s) · %s", layer, build, source),
		})
	}
	fields["step"] = selectedRank
	fields["rank_label"] = actualLabel
	fields["rank_present"] = true
	fields["recorded_count"] = len(npcIDs)
	fields["total_matching"] = len(npcIDs)
	fields["npc_ids"] = append([]int64(nil), npcIDs...)
	fields["npc_names"] = names

	view := &ViewPayload{
		Kind:       viewKindProfessionRankTrainers,
		Alt:        fmt.Sprintf("%d recorded profession trainers for %s %s (#%d)", len(npcIDs), actualLabel, held.SkillLineName, held.SkillLine),
		TotalMatch: intPtr(len(npcIDs)),
		Cap:        200,
		Rows:       rows,
		Provenance: ls.provenance(),
		Gaps:       []GapEntry{},
	}
	normalizeView(view)
	view.Zone = nil
	view.ZoneCandidates = []ViewZone{}
	view.Filters = nil
	view.ByLevelBand = []ViewAreaBand{}
	view.Suggestions = []ViewAreaSuggestion{}
	return Response{
		Status:     "answered",
		Intent:     intentProfessionRankTrainers,
		Entities:   entities,
		Fields:     fields,
		View:       view,
		Provenance: ls.provenance(),
		Layers:     ls.refs(),
	}
}

func professionRankPartialAlt(rankLabel, skillLineName string, heldRanks []string) string {
	held := "none"
	if len(heldRanks) > 0 {
		held = strings.Join(heldRanks, ", ")
	}
	return fmt.Sprintf("No held trainer list for %s %s (held ranks: %s); absence from held lists is not proof no trainer exists.", rankLabel, skillLineName, held)
}

func professionRankStrings(v any) []string {
	switch x := v.(type) {
	case []string:
		return x
	case []any:
		out := make([]string, 0, len(x))
		for _, el := range x {
			if s, ok := el.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// professionRankTrainersHeadline projects the /api/v1/ask main/body wording and
// the /ask HTML headline for profession.rank_trainers.
func professionRankTrainersHeadline(resp Response) (string, string) {
	f := resp.Fields
	if f == nil {
		f = map[string]any{}
	}
	name := exStr(f["skill_line_name"])
	id := fieldInt64(f, "skill_line")
	label := exStr(f["rank_label"])
	if label == "" {
		label = exStr(f["requested_rank_label"])
	}
	if label == "" {
		label = "Apprentice"
	}
	count := exIntDefault(f["recorded_count"], 0)
	heldRanks := professionRankStrings(f["held_ranks"])
	otherRanks := professionRankStrings(f["other_held_ranks"])
	specified, _ := f["rank_specified"].(bool)
	fallback, _ := f["rank_default_fallback"].(bool)
	attribution := exStr(f["attribution"])
	if attribution == "" {
		attribution = oracle2.ForeverFraddonsAttribution
	}
	source := exStr(f["source"])
	if source == "" {
		source = "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / prank"
	}
	build := exStr(f["target_build"])
	if build == "" {
		build = "1.60.1.71542"
	}
	layer := exStr(f["layer"])
	if layer == "" {
		layer = oracle2.ProfessionRankTrainersLayer
	}
	if resp.Status != "answered" {
		held := "none"
		if len(heldRanks) > 0 {
			held = strings.Join(heldRanks, ", ")
		}
		main := fmt.Sprintf("No held trainer list for %s %s in profession-rank data (held ranks: %s); absence from held lists is not proof no trainer exists.", label, name, held)
		body := fmt.Sprintf("Skill line %s (#%d) is held in annot:foreverfraddons prank trainer lists (layer %s, build %s) without a %s trainer list. Held profession-rank trainer lists are server and recorded list data — not a complete player-observed census. Source: %s (%s).", name, id, layer, build, label, source, attribution)
		return main, body
	}
	var main string
	if specified {
		main = fmt.Sprintf("%d recorded profession trainers for %s %s", count, label, name)
	} else {
		main = fmt.Sprintf("%d recorded trainers for %s %s", count, label, name)
	}
	parts := []string{
		fmt.Sprintf("Held profession-rank trainer lists (server and recorded list data — not a complete player-observed census): layer %s, build %s, source %s (%s).", layer, build, source, attribution),
	}
	if !specified {
		if len(otherRanks) > 0 {
			parts = append(parts, "Other held ranks: "+strings.Join(otherRanks, ", ")+".")
		} else if len(heldRanks) > 0 {
			parts = append(parts, "Only held rank: "+strings.Join(heldRanks, ", ")+".")
		}
		if fallback {
			parts = append(parts, fmt.Sprintf("Apprentice trainers are not held for %s; showing the first held rank (%s).", name, label))
		}
	}
	body := strings.Join(parts, " ")
	return main, body
}
