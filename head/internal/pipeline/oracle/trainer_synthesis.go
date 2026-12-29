package oracle

import (
	"encoding/json"
	"sort"
	"strconv"

	"github.com/ianweedlun/notthott/head/internal/pipeline/eglink"
	"github.com/ianweedlun/notthott/head/internal/pipeline/foreverdb"
)

// Trainer-service synthesis (rules v1.6.1).
//
// One synthesized trainer_service relation consumed by Ask, /api/v1 and the
// record pages. Membership is the union of TWO independent exact per-NPC
// sources, deduped on (npc_id, spell_id):
//
//   - annot:foreverfraddons (exact per-NPC trainer rows decoded from the pinned
//     foreverfraddons/forever-db sqlite; trainer -> tspell.learn; tuple
//     [cost_copper, needed_skill, needed_skill_value, needed_level];
//     build 1.60.1.71542, slice_build 2026-12-29, attribution
//     foreverdb.SourceAttribution, derivation per_npc_recorded).
//   - world:eglink observed trainer rows (CC BY 4.0, build 1.60.1.71542,
//     derivation observed). When both sources hold a pair, the observed row's
//     cost/rank/service fields stay primary (never overwritten) and both
//     sources are carried in sources[].
//
// annot:cjber class-curriculum rows are NOT part of trainer_service: class-level
// inference inflated portal specialists and over-counted exact per-NPC sets.
//
// The resulting statements are deduped and carry every entry's derivation +
// per-source layer/build/provenance. Statement layer is oracle:synth-trainer at
// the model target build so v_field_provenance stays accurate.

const (
	trainerSynthLayer = "oracle:synth-trainer"
	trainerSynthRule  = "trainer-synthesis-v1.6.1"

	trainerDerivExact    = "per_npc_recorded"
	trainerDerivObserved = "observed"
)

type trainerSourceOut struct {
	Layer       string `json:"layer"`
	Build       string `json:"build,omitempty"`
	Provenance  string `json:"provenance,omitempty"`
	URL         string `json:"url,omitempty"`
	Attribution string `json:"attribution,omitempty"`
	CostCopper  *int64 `json:"cost_copper,omitempty"`
	Level       *int64 `json:"level,omitempty"`
	SrcBadge    string `json:"src_badge,omitempty"`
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
	Rule                string         `json:"rule"`
	ExactLayer          string         `json:"exact_layer,omitempty"`
	ExactBuild          string         `json:"exact_build,omitempty"`
	SliceBuild          string         `json:"slice_build,omitempty"`
	Attribution         string         `json:"attribution,omitempty"`
	TrainerCount        int            `json:"trainer_count"`
	PerNPCRecordedCount int            `json:"per_npc_recorded_count"`
	EGPObservedCount    int            `json:"eg_observed_count"`
	EGOnlyCount         int            `json:"eg_only_count,omitempty"`
	EGPObservedNPCs     []int64        `json:"eg_observed_npcs,omitempty"`
	ExcludedCount       int            `json:"excluded_count"`
	ExcludedNPCs        []int64        `json:"excluded_npcs,omitempty"`
	ConflictSummary     map[string]int `json:"conflict_summary,omitempty"`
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

// buildObservedTrainerIndex groups EG Link observed trainer rows per spell:
// spell -> npc -> service.
func buildObservedTrainerIndex(trainers []eglink.TrainerRow) map[int64]map[int64]eglink.TrainerServiceRow {
	bySpell := map[int64]map[int64]eglink.TrainerServiceRow{}
	for _, tr := range trainers {
		if tr.NPCID <= 0 {
			continue
		}
		for _, svc := range tr.Services {
			if svc.SpellID <= 0 {
				continue
			}
			if bySpell[svc.SpellID] == nil {
				bySpell[svc.SpellID] = map[int64]eglink.TrainerServiceRow{}
			}
			if _, dup := bySpell[svc.SpellID][tr.NPCID]; !dup {
				bySpell[svc.SpellID][tr.NPCID] = svc
			}
		}
	}
	return bySpell
}

func egTrainerSource() trainerSourceOut {
	return trainerSourceOut{
		Layer:       eglink.Layer,
		Build:       eglink.TargetBuild,
		Provenance:  eglink.Layer + " trainers.json",
		Attribution: eglink.Attribution,
	}
}

func foreverTrainerSource(row foreverTrainerRefRow) trainerSourceOut {
	return trainerSourceOut{
		Layer:       trainerExactLayer,
		Build:       trainerExactBuild,
		Provenance:  trainerExactProvenanceTemplate + " / tspell.learn",
		Attribution: foreverdb.SourceAttribution,
		CostCopper:  row.CostCopper,
		Level:       row.Level,
		SrcBadge:    row.SrcBadge,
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
func synthesizeTrainerServices(trainers []eglink.TrainerRow, ff *foreverTrainerDoc) trainerSynthResult {
	if ff == nil {
		ff = &foreverTrainerDoc{Spells: map[int64][]foreverTrainerRefRow{}}
	}
	egBySpell := buildObservedTrainerIndex(trainers)
	res := trainerSynthResult{
		services:  map[int64][]trainerEntryOut{},
		summaries: map[int64]trainerSynthesisSummary{},
	}

	spellSet := map[int64]bool{}
	for sp := range ff.Spells {
		spellSet[sp] = true
	}
	for sp := range egBySpell {
		spellSet[sp] = true
	}

	for _, sp := range sortedKeys(spellSet) {
		entries := map[int64]*trainerEntryOut{}
		exactCount := 0
		egObserved := []int64{}
		egOnly := 0

		// 1) annot:foreverfraddons exact per-NPC membership.
		for _, row := range ff.Spells[sp] {
			if row.NPCID <= 0 {
				continue
			}
			if _, dup := entries[row.NPCID]; dup {
				continue
			}
			e := &trainerEntryOut{
				NPCID:       row.NPCID,
				SpellID:     sp,
				Derivation:  trainerDerivExact,
				SourceLayer: trainerExactLayer,
				SourceBuild: trainerExactBuild,
				Attribution: foreverdb.SourceAttribution,
			}
			if row.CostCopper != nil {
				v := *row.CostCopper
				e.CostCopper = &v
			}
			if row.Level != nil {
				v := *row.Level
				e.Level = &v
			}
			e.Sources = []trainerSourceOut{foreverTrainerSource(row)}
			entries[row.NPCID] = e
			exactCount++
		}

		// 2) world:eglink observed union; observed fields stay primary.
		for _, npc := range sortedKeys(egBySpell[sp]) {
			svc := egBySpell[sp][npc]
			if e, ok := entries[npc]; ok {
				applyObservedFields(e, svc)
				e.Sources = append(e.Sources, egTrainerSource())
				egObserved = append(egObserved, npc)
				continue
			}
			e := &trainerEntryOut{
				NPCID:       npc,
				SpellID:     sp,
				Derivation:  trainerDerivObserved,
				SourceLayer: eglink.Layer,
				SourceBuild: eglink.TargetBuild,
				Sources:     []trainerSourceOut{egTrainerSource()},
			}
			applyObservedFields(e, svc)
			entries[npc] = e
			egObserved = append(egObserved, npc)
			egOnly++
		}

		if len(entries) == 0 {
			continue
		}
		npcIDs := sortedKeys(entries)
		out := make([]trainerEntryOut, 0, len(npcIDs))
		for _, n := range npcIDs {
			out = append(out, *entries[n])
		}
		sort.Slice(egObserved, func(i, j int) bool { return egObserved[i] < egObserved[j] })
		summary := trainerSynthesisSummary{
			Rule:                trainerSynthRule,
			ExactLayer:          trainerExactLayer,
			ExactBuild:          trainerExactBuild,
			SliceBuild:          trainerExactSliceBuild,
			Attribution:         foreverdb.SourceAttribution,
			TrainerCount:        len(out),
			PerNPCRecordedCount: exactCount,
			EGPObservedCount:    len(egObserved),
			EGOnlyCount:         egOnly,
			EGPObservedNPCs:     egObserved,
		}
		if egOnly > 0 {
			summary.ConflictSummary = map[string]int{"eg_only_union_added": egOnly}
		}
		res.services[sp] = out
		res.summaries[sp] = summary
	}
	return res
}

// addTrainerServices emits the synthesized trainer_service statements:
// property "trainers" (the deduped entry list every surface reads) and
// property "synthesis" (structured metadata: rule, counts, attribution).
func addTrainerServices(b *builder, trainers []eglink.TrainerRow, ff *foreverTrainerDoc) error {
	res := synthesizeTrainerServices(trainers, ff)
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
