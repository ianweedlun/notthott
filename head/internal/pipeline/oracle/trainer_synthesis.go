package oracle

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/pipeline/cjber"
	"github.com/ianweedlun/notthott/head/internal/pipeline/eglink"
)

// Trainer-service synthesis (rules v1.6).
//
// One synthesized trainer_service relation consumed by Ask, /api/v1 and the
// record pages. Precedence per spell:
//
//   - Spell IS in the embedded cross-checked reference map
//     (data/trainer_reference_forever.json, layer reference:wowhead-forever):
//     NPC membership is the reference NPC set exactly (derivation
//     cross_checked_reference). world:eglink per-NPC observed rows corroborate
//     (eg_observed, EG costs in sources[]); annot:cjber class-curriculum rows
//     may supply labeled level/fee corroboration. Extra unverified NPCs are
//     NEVER added: cjber-only / EG-only NPCs are counted in the synthesis
//     summary (excluded_count + conflict_summary) and nothing else.
//   - Spell is NOT in the reference map: union of world:eglink observed rows
//     (derivation observed, layer world:eglink, build 1.60.1.71542) with
//     annot:cjber class-curriculum rows (class_trainers x class_spells,
//     derivation class_curriculum_inferred, layer annot:cjber, build
//     1.60.1.71542, level + fee_copper from class_spells, attribution carried).
//     Observed-specialist guard: an NPC whose held world:eglink trainer row
//     lists services but omits this spell is NEVER inferred for the spell
//     (e.g. portal specialists 2492/5957/5958 have 2 EG services excluding
//     116, so they are never inferred for 116).
//
// The resulting statements are (npc_id, spell_id) deduped and carry every
// entry's derivation + per-source layer/build/provenance. Statement layer is
// oracle:synth-trainer at the model target build so v_field_provenance stays
// accurate.

const (
	trainerSynthLayer = "oracle:synth-trainer"
	trainerSynthRule  = "trainer-synthesis-v1.6"
	trainerRefLayer   = "reference:wowhead-forever"
	cjberAttribution  = "cjber (GPL-3.0-or-later; CMaNGOS classic-db server-derived)"

	trainerDerivReference     = "cross_checked_reference"
	trainerDerivObserved      = "observed"
	trainerDerivCJBERInferred = "class_curriculum_inferred"
)

//go:embed data/trainer_reference_forever.json
var trainerReferenceForeverJSON []byte

type trainerRefSpell struct {
	TrainerNPCIDs []int64 `json:"trainer_npc_ids"`
	SourceURL     string  `json:"source_url"`
	RetrievedAt   string  `json:"retrieved_at"`
	TargetBuild   string  `json:"target_build"`
	Layer         string  `json:"layer"`
}

type trainerRefDoc struct {
	Layer       string                     `json:"layer"`
	TargetBuild string                     `json:"target_build"`
	RetrievedAt string                     `json:"retrieved_at"`
	Spells      map[string]trainerRefSpell `json:"spells"`
}

func loadTrainerReference() (*trainerRefDoc, error) {
	var doc trainerRefDoc
	if err := json.Unmarshal(trainerReferenceForeverJSON, &doc); err != nil {
		return nil, fmt.Errorf("decode trainer reference: %w", err)
	}
	if doc.Layer == "" {
		doc.Layer = trainerRefLayer
	}
	return &doc, nil
}

type trainerSourceOut struct {
	Layer       string `json:"layer"`
	Build       string `json:"build,omitempty"`
	Provenance  string `json:"provenance,omitempty"`
	URL         string `json:"url,omitempty"`
	Attribution string `json:"attribution,omitempty"`
}

type trainerEntryOut struct {
	NPCID        int64              `json:"npc_id"`
	SpellID      int64              `json:"spell_id"`
	ClassName    string             `json:"class_name,omitempty"`
	RankText     *string            `json:"rank_text,omitempty"`
	Level        *int64             `json:"level,omitempty"`
	Costs        map[string]any     `json:"costs,omitempty"`
	CostCopper   *int64             `json:"cost_copper,omitempty"`
	FeeCopper    *int64             `json:"fee_copper,omitempty"`
	Skill        any                `json:"skill,omitempty"`
	SkillRank    *int64             `json:"skill_rank,omitempty"`
	EntrySources *int64             `json:"entry_sources,omitempty"`
	Derivation   string             `json:"derivation"`
	EGPObserved  bool               `json:"eg_observed,omitempty"`
	SourceLayer  string             `json:"source_layer"`
	SourceBuild  string             `json:"source_build"`
	Attribution  string             `json:"attribution,omitempty"`
	Sources      []trainerSourceOut `json:"sources"`
}

type trainerSynthesisSummary struct {
	Rule                            string         `json:"rule"`
	ReferenceBacked                 bool           `json:"reference_backed"`
	ReferenceLayer                  string         `json:"reference_layer,omitempty"`
	ReferenceURL                    string         `json:"reference_url,omitempty"`
	ReferenceRetrievedAt            string         `json:"reference_retrieved_at,omitempty"`
	ReferenceTargetBuild            string         `json:"reference_target_build,omitempty"`
	TrainerCount                    int            `json:"trainer_count"`
	EGPObservedCount                int            `json:"eg_observed_count"`
	EGPObservedNPCs                 []int64        `json:"eg_observed_npcs,omitempty"`
	ClassCurriculumInferredCount    int            `json:"class_curriculum_inferred_count"`
	CJBERCurriculumNPCsInReference  int            `json:"cjber_curriculum_npcs_in_reference,omitempty"`
	ObservedSpecialistGuardExcluded int            `json:"observed_specialist_guard_excluded_count,omitempty"`
	ExcludedCount                   int            `json:"excluded_count"`
	ExcludedNPCs                    []int64        `json:"excluded_npcs,omitempty"`
	ClassNames                      []string       `json:"class_names,omitempty"`
	ConflictSummary                 map[string]int `json:"conflict_summary,omitempty"`
}

// classSpellRow is one annot:cjber class_spells curriculum row joined to its
// class's class_trainers NPC set.
type classSpellRow struct {
	ClassName string
	SpellID   int64
	Level     int64
	FeeCopper int64
	SkillLine int64
}

// trainerCurriculum is the parsed annot:cjber ClassSpells.lua view reused by
// the trainer synthesis (no parallel Lua parser — reads cjber.Data.Namespaces,
// the same loader that feeds every other cjber consumer).
type trainerCurriculum struct {
	bySpell         map[int64][]classSpellRow
	trainersByClass map[string][]int64
	spellsByClass   map[string]map[int64]classSpellRow
}

func newTrainerCurriculum() *trainerCurriculum {
	return &trainerCurriculum{
		bySpell:         map[int64][]classSpellRow{},
		trainersByClass: map[string][]int64{},
		spellsByClass:   map[string]map[int64]classSpellRow{},
	}
}

func luaInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case int:
		return int64(x), true
	case float64:
		return int64(x), true
	case json.Number:
		n, err := x.Int64()
		return n, err == nil
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n, err == nil
	}
	return 0, false
}

func luaInt64List(v any) []int64 {
	arr, ok := v.([]any)
	if !ok {
		if m, ok2 := v.(map[string]any); ok2 {
			// mixed table: numeric keys 1..n
			keys := make([]int, 0, len(m))
			for k := range m {
				if n, err := strconv.Atoi(k); err == nil && n >= 1 {
					keys = append(keys, n)
				}
			}
			sort.Ints(keys)
			out := make([]int64, 0, len(keys))
			for _, k := range keys {
				if n, ok := luaInt64(m[strconv.Itoa(k)]); ok {
					out = append(out, n)
				}
			}
			return out
		}
		return nil
	}
	out := make([]int64, 0, len(arr))
	for _, el := range arr {
		if n, ok := luaInt64(el); ok {
			out = append(out, n)
		}
	}
	return out
}

func parseClassSpellRow(raw any) (spellID, level, fee, skillLine int64, ok bool) {
	pick := func(vals []any) bool {
		if len(vals) < 4 {
			return false
		}
		a, aok := luaInt64(vals[0])
		b, bok := luaInt64(vals[1])
		c, cok := luaInt64(vals[2])
		d, dok := luaInt64(vals[3])
		if !aok || !bok || !cok || !dok {
			return false
		}
		spellID, level, fee, skillLine = a, b, c, d
		return true
	}
	switch r := raw.(type) {
	case []any:
		return spellID, level, fee, skillLine, pick(r)
	case map[string]any:
		if pick([]any{r["1"], r["2"], r["3"], r["4"]}) {
			return spellID, level, fee, skillLine, true
		}
	}
	return 0, 0, 0, 0, false
}

// parseTrainerCurriculum extracts ClassSpells.lua from the already-loaded
// cjber data. Missing/malformed classes are skipped deterministically.
func parseTrainerCurriculum(cData *cjber.Data) *trainerCurriculum {
	cur := newTrainerCurriculum()
	if cData == nil {
		return cur
	}
	ns := cData.Namespaces["tweaks-forever/Data/ClassSpells.lua"]
	if ns == nil {
		return cur
	}
	classNode, _ := ns["ClassSpells"].(map[string]any)
	if len(classNode) == 0 {
		return cur
	}
	classNames := make([]string, 0, len(classNode))
	for cn := range classNode {
		classNames = append(classNames, cn)
	}
	sort.Strings(classNames)
	for _, className := range classNames {
		node, ok := classNode[className].(map[string]any)
		if !ok {
			continue
		}
		trainers := luaInt64List(node["trainers"])
		sort.Slice(trainers, func(i, j int) bool { return trainers[i] < trainers[j] })
		seenN := map[int64]bool{}
		uniq := trainers[:0]
		for _, n := range trainers {
			if n > 0 && !seenN[n] {
				seenN[n] = true
				uniq = append(uniq, n)
			}
		}
		cur.trainersByClass[className] = uniq
		cur.spellsByClass[className] = map[int64]classSpellRow{}
		rawSpells, _ := node["spells"].([]any)
		for _, raw := range rawSpells {
			spellID, level, fee, skillLine, ok := parseClassSpellRow(raw)
			if !ok || spellID <= 0 {
				continue
			}
			row := classSpellRow{ClassName: className, SpellID: spellID, Level: level, FeeCopper: fee, SkillLine: skillLine}
			if _, dup := cur.spellsByClass[className][spellID]; dup {
				continue
			}
			cur.spellsByClass[className][spellID] = row
			cur.bySpell[spellID] = append(cur.bySpell[spellID], row)
		}
	}
	for sp, rows := range cur.bySpell {
		sort.Slice(rows, func(i, j int) bool { return rows[i].ClassName < rows[j].ClassName })
		cur.bySpell[sp] = rows
	}
	return cur
}

// trainerCurriculumMatch finds the class-curriculum row for (npc, spell), if
// the NPC is a class trainer of a class whose curriculum lists the spell.
func (c *trainerCurriculum) match(npcID, spellID int64) (classSpellRow, bool) {
	for _, row := range c.bySpell[spellID] {
		for _, n := range c.trainersByClass[row.ClassName] {
			if n == npcID {
				return row, true
			}
		}
	}
	return classSpellRow{}, false
}

// trainersForSpell returns every class-trainer NPC of every class whose
// curriculum lists spellID.
func (c *trainerCurriculum) trainersForSpell(spellID int64) []int64 {
	seen := map[int64]bool{}
	var out []int64
	for _, row := range c.bySpell[spellID] {
		for _, n := range c.trainersByClass[row.ClassName] {
			if n > 0 && !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func (c *trainerCurriculum) classesForSpell(spellID int64) []string {
	out := make([]string, 0, len(c.bySpell[spellID]))
	for _, row := range c.bySpell[spellID] {
		out = append(out, row.ClassName)
	}
	sort.Strings(out)
	return out
}

func anyInt64Value(v any) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case int:
		return int64(x), true
	case float64:
		return int64(x), true
	case json.Number:
		n, err := x.Int64()
		return n, err == nil
	}
	return 0, false
}

// costsCopper picks the single copper magnitude out of an EG costs map: the
// "5" key when present, else the numerically smallest key with a numeric value.
func costsCopper(costs map[string]any) *int64 {
	if len(costs) == 0 {
		return nil
	}
	if v, ok := costs["5"]; ok {
		if n, ok := anyInt64Value(v); ok {
			return &n
		}
	}
	keys := make([]string, 0, len(costs))
	for k := range costs {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		ai, aerr := strconv.ParseInt(keys[i], 10, 64)
		aj, ajerr := strconv.ParseInt(keys[j], 10, 64)
		if aerr == nil && ajerr == nil {
			return ai < aj
		}
		if (aerr == nil) != (ajerr == nil) {
			return aerr == nil
		}
		return keys[i] < keys[j]
	})
	for _, k := range keys {
		if n, ok := anyInt64Value(costs[k]); ok {
			return &n
		}
	}
	return nil
}

// buildObservedTrainerIndex groups EG Link observed trainer rows two ways:
// per spell (spell -> npc -> service) and per NPC (npc -> set of observed
// spell ids, with the NPC's full observed service count).
func buildObservedTrainerIndex(trainers []eglink.TrainerRow) (map[int64]map[int64]eglink.TrainerServiceRow, map[int64]map[int64]bool, map[int64]int) {
	bySpell := map[int64]map[int64]eglink.TrainerServiceRow{}
	spellsByNPC := map[int64]map[int64]bool{}
	serviceCountByNPC := map[int64]int{}
	for _, tr := range trainers {
		if tr.NPCID <= 0 {
			continue
		}
		if spellsByNPC[tr.NPCID] == nil {
			spellsByNPC[tr.NPCID] = map[int64]bool{}
		}
		seenSvc := map[int64]bool{}
		for _, svc := range tr.Services {
			if svc.SpellID <= 0 {
				continue
			}
			seenSvc[svc.SpellID] = true
			spellsByNPC[tr.NPCID][svc.SpellID] = true
			if bySpell[svc.SpellID] == nil {
				bySpell[svc.SpellID] = map[int64]eglink.TrainerServiceRow{}
			}
			if _, dup := bySpell[svc.SpellID][tr.NPCID]; !dup {
				bySpell[svc.SpellID][tr.NPCID] = svc
			}
		}
		serviceCountByNPC[tr.NPCID] = len(seenSvc)
	}
	return bySpell, spellsByNPC, serviceCountByNPC
}

func egTrainerSource() trainerSourceOut {
	return trainerSourceOut{
		Layer:      eglink.Layer,
		Build:      eglink.TargetBuild,
		Provenance: eglink.Layer + " trainers.json",
	}
}

func cjberTrainerSource() trainerSourceOut {
	return trainerSourceOut{
		Layer:       cjber.Layer,
		Build:       cjber.SourceBuild,
		Provenance:  cjberAttribution,
		Attribution: cjberAttribution,
	}
}

func applyObservedFields(e *trainerEntryOut, svc eglink.TrainerServiceRow) {
	e.RankText = svc.RankText
	e.Level = svc.Level
	if svc.Costs != nil {
		e.Costs = svc.Costs
		e.CostCopper = costsCopper(svc.Costs)
	}
	if svc.Skill != nil {
		e.Skill = svc.Skill
	}
	e.SkillRank = svc.SkillRank
	e.EntrySources = svc.EntrySources
	e.EGPObserved = true
}

func sortedKeys[V any](m map[int64]V) []int64 {
	out := make([]int64, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

type trainerSynthResult struct {
	services  map[int64][]trainerEntryOut
	summaries map[int64]trainerSynthesisSummary
}

// synthesizeTrainerServices computes the single synthesized trainer relation
// for every spell. Deterministic: inputs sorted, outputs sorted by spell id and
// npc id.
func synthesizeTrainerServices(trainers []eglink.TrainerRow, cur *trainerCurriculum, ref *trainerRefDoc) trainerSynthResult {
	if cur == nil {
		cur = newTrainerCurriculum()
	}
	if ref == nil {
		ref = &trainerRefDoc{Layer: trainerRefLayer}
	}
	bySpell, spellsByNPC, svcCountByNPC := buildObservedTrainerIndex(trainers)
	res := trainerSynthResult{
		services:  map[int64][]trainerEntryOut{},
		summaries: map[int64]trainerSynthesisSummary{},
	}

	// 1) Reference-backed spells: membership = reference NPC set exactly.
	refSpells := make([]int64, 0, len(ref.Spells))
	refSpellMap := map[int64]trainerRefSpell{}
	for k, v := range ref.Spells {
		sp, err := strconv.ParseInt(strings.TrimSpace(k), 10, 64)
		if err != nil || sp <= 0 {
			continue
		}
		refSpells = append(refSpells, sp)
		refSpellMap[sp] = v
	}
	sort.Slice(refSpells, func(i, j int) bool { return refSpells[i] < refSpells[j] })

	for _, sp := range refSpells {
		rs := refSpellMap[sp]
		refLayer := rs.Layer
		if refLayer == "" {
			refLayer = ref.Layer
		}
		refBuild := rs.TargetBuild
		if refBuild == "" {
			refBuild = ref.TargetBuild
		}
		refRetrieved := rs.RetrievedAt
		if refRetrieved == "" {
			refRetrieved = ref.RetrievedAt
		}
		refIDs := make([]int64, 0, len(rs.TrainerNPCIDs))
		refSet := map[int64]bool{}
		for _, n := range rs.TrainerNPCIDs {
			if n > 0 && !refSet[n] {
				refSet[n] = true
				refIDs = append(refIDs, n)
			}
		}
		sort.Slice(refIDs, func(i, j int) bool { return refIDs[i] < refIDs[j] })

		egRows := bySpell[sp]
		cjNpcs := cur.trainersForSpell(sp)
		var entries []trainerEntryOut
		egObserved := []int64{}
		cjInRef := 0
		for _, npc := range refIDs {
			e := trainerEntryOut{
				NPCID:       npc,
				SpellID:     sp,
				Derivation:  trainerDerivReference,
				SourceLayer: refLayer,
				SourceBuild: refBuild,
				Sources: []trainerSourceOut{{
					Layer:      refLayer,
					Build:      refBuild,
					Provenance: fmt.Sprintf("wowhead-forever cross-reference %s", refRetrieved),
					URL:        rs.SourceURL,
				}},
			}
			if svc, ok := egRows[npc]; ok {
				applyObservedFields(&e, svc)
				e.Sources = append(e.Sources, egTrainerSource())
				egObserved = append(egObserved, npc)
			}
			if info, ok := cur.match(npc, sp); ok {
				cjInRef++
				e.ClassName = info.ClassName
				e.Attribution = cjberAttribution
				if !e.EGPObserved {
					if info.Level > 0 {
						lvl := info.Level
						e.Level = &lvl
					}
					if info.FeeCopper > 0 {
						fee := info.FeeCopper
						e.FeeCopper = &fee
						e.CostCopper = &fee
					}
				} else if info.FeeCopper > 0 && e.CostCopper == nil {
					fee := info.FeeCopper
					e.FeeCopper = &fee
					e.CostCopper = &fee
				}
				e.Sources = append(e.Sources, cjberTrainerSource())
			}
			entries = append(entries, e)
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].NPCID < entries[j].NPCID })

		// Conflicts excluded from the reference set (counted, never added).
		cjOnly := []int64{}
		cjSet := map[int64]bool{}
		for _, n := range cjNpcs {
			cjSet[n] = true
			if !refSet[n] {
				cjOnly = append(cjOnly, n)
			}
		}
		egOnly := []int64{}
		for _, n := range sortedKeys(egRows) {
			if !refSet[n] {
				egOnly = append(egOnly, n)
			}
		}
		excluded := map[int64]bool{}
		for _, n := range cjOnly {
			excluded[n] = true
		}
		for _, n := range egOnly {
			excluded[n] = true
		}
		excludedIDs := sortedKeys(excluded)
		summary := trainerSynthesisSummary{
			Rule:                           trainerSynthRule,
			ReferenceBacked:                true,
			ReferenceLayer:                 refLayer,
			ReferenceURL:                   rs.SourceURL,
			ReferenceRetrievedAt:           refRetrieved,
			ReferenceTargetBuild:           refBuild,
			TrainerCount:                   len(entries),
			EGPObservedCount:               len(egObserved),
			EGPObservedNPCs:                egObserved,
			CJBERCurriculumNPCsInReference: cjInRef,
			ClassCurriculumInferredCount:   0,
			ExcludedCount:                  len(excludedIDs),
			ExcludedNPCs:                   excludedIDs,
			ClassNames:                     cur.classesForSpell(sp),
			ConflictSummary: map[string]int{
				"reference_vs_cjber_class_inference_excluded": len(cjOnly),
				"reference_vs_eg_observed_excluded":           len(egOnly),
			},
		}
		res.services[sp] = entries
		res.summaries[sp] = summary
	}

	// 2) Unlisted spells: observed ∪ class-curriculum, with the
	// observed-specialist guard.
	spellSet := map[int64]bool{}
	for sp := range bySpell {
		spellSet[sp] = true
	}
	for sp := range cur.bySpell {
		spellSet[sp] = true
	}
	spells := sortedKeys(spellSet)
	for _, sp := range spells {
		if _, isRef := refSpellMap[sp]; isRef {
			continue
		}
		entries := map[int64]*trainerEntryOut{}
		egObserved := []int64{}
		for _, npc := range sortedKeys(bySpell[sp]) {
			svc := bySpell[sp][npc]
			e := &trainerEntryOut{
				NPCID:       npc,
				SpellID:     sp,
				Derivation:  trainerDerivObserved,
				SourceLayer: eglink.Layer,
				SourceBuild: eglink.TargetBuild,
				Sources:     []trainerSourceOut{egTrainerSource()},
			}
			applyObservedFields(e, svc)
			if info, ok := cur.match(npc, sp); ok {
				e.ClassName = info.ClassName
			}
			entries[npc] = e
			egObserved = append(egObserved, npc)
		}
		guardExcluded := []int64{}
		guardSeen := map[int64]bool{}
		inferred := 0
		for _, info := range cur.bySpell[sp] {
			for _, npc := range cur.trainersByClass[info.ClassName] {
				if _, exists := entries[npc]; exists {
					continue
				}
				// Observed-specialist guard: an NPC whose EG Link trainer row
				// lists services omitting this spell is never inferred for it.
				if svcCountByNPC[npc] > 0 && !spellsByNPC[npc][sp] {
					if !guardSeen[npc] {
						guardSeen[npc] = true
						guardExcluded = append(guardExcluded, npc)
					}
					continue
				}
				e := &trainerEntryOut{
					NPCID:       npc,
					SpellID:     sp,
					ClassName:   info.ClassName,
					Derivation:  trainerDerivCJBERInferred,
					SourceLayer: cjber.Layer,
					SourceBuild: cjber.SourceBuild,
					Attribution: cjberAttribution,
					Sources:     []trainerSourceOut{cjberTrainerSource()},
				}
				if info.Level > 0 {
					lvl := info.Level
					e.Level = &lvl
				}
				if info.FeeCopper > 0 {
					fee := info.FeeCopper
					e.FeeCopper = &fee
					e.CostCopper = &fee
				}
				entries[npc] = e
				inferred++
			}
		}
		if len(entries) == 0 {
			continue
		}
		npcIDs := make([]int64, 0, len(entries))
		for n := range entries {
			npcIDs = append(npcIDs, n)
		}
		sort.Slice(npcIDs, func(i, j int) bool { return npcIDs[i] < npcIDs[j] })
		out := make([]trainerEntryOut, 0, len(npcIDs))
		for _, n := range npcIDs {
			out = append(out, *entries[n])
		}
		sort.Slice(guardExcluded, func(i, j int) bool { return guardExcluded[i] < guardExcluded[j] })
		res.services[sp] = out
		res.summaries[sp] = trainerSynthesisSummary{
			Rule:                            trainerSynthRule,
			ReferenceBacked:                 false,
			TrainerCount:                    len(out),
			EGPObservedCount:                len(egObserved),
			EGPObservedNPCs:                 egObserved,
			ClassCurriculumInferredCount:    inferred,
			ObservedSpecialistGuardExcluded: len(guardExcluded),
			ExcludedCount:                   len(guardExcluded),
			ExcludedNPCs:                    guardExcluded,
			ClassNames:                      cur.classesForSpell(sp),
			ConflictSummary:                 map[string]int{"observed_specialist_guard_excluded": len(guardExcluded)},
		}
	}
	return res
}

// addTrainerServices emits the synthesized trainer_service statements:
// property "trainers" (the deduped entry list every surface reads) and
// property "synthesis" (structured metadata: rule, counts, excluded NPCs).
func addTrainerServices(b *builder, trainers []eglink.TrainerRow, cData *cjber.Data) error {
	ref, err := loadTrainerReference()
	if err != nil {
		return err
	}
	cur := parseTrainerCurriculum(cData)
	res := synthesizeTrainerServices(trainers, cur, ref)
	spells := make([]int64, 0, len(res.services))
	for sp := range res.services {
		spells = append(spells, sp)
	}
	sort.Slice(spells, func(i, j int) bool { return spells[i] < spells[j] })
	src := trainerSynthLayer + " " + trainerSynthRule
	for _, sp := range spells {
		entries := res.services[sp]
		if len(entries) == 0 {
			continue
		}
		if err := b.addBaseLayer("trainer_service", sp, "trainers", entries, trainerSynthLayer, src); err != nil {
			return err
		}
		if sum, ok := res.summaries[sp]; ok {
			if err := b.addBaseLayer("trainer_service", sp, "synthesis", sum, trainerSynthLayer, src); err != nil {
				return err
			}
		}
	}
	return nil
}
