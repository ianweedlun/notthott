package apiv1

import (
	"context"
	"strconv"

	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
)

// attachSpellDetailExtra adds read-only client SpellLevels / SpellClassOptions
// fields at the TOP level of the spell detail payload (fields and provenance
// maps stay byte-identical). When a table has no row for the spell its keys are
// omitted — never fabricated 0. When class_set is outside player sets 3..11,
// class_name is emitted as JSON null (never a guessed class label).
func attachSpellDetailExtra(ctx context.Context, id int64, rec map[string]any) {
	spEx := records.LookupSpellClientExtra(ctx, strconv.FormatInt(id, 10))
	if !spEx.Available {
		return
	}
	if lv := spEx.Levels; lv != nil {
		rec["learn_level"] = lv.SpellLevel
		rec["base_level"] = lv.BaseLevel
		rec["max_level"] = lv.MaxLevel
	}
	if cl := spEx.Class; cl != nil {
		rec["class_set"] = cl.ClassSet
		if name := records.SpellClassSetName(cl.ClassSet); name != "" {
			rec["class_name"] = name
		} else {
			rec["class_name"] = nil
		}
		rec["class_mask_0"] = cl.Masks[0]
		rec["class_mask_1"] = cl.Masks[1]
		rec["class_mask_2"] = cl.Masks[2]
		rec["class_mask_3"] = cl.Masks[3]
	}
}

// attachSpellClassicComparison adds the pinned "All ranks vs Classic Era"
// comparison object on ranked spell detail responses (page + API share the
// same SpellRankFamily builder). Omitted for non-ranked spells and fixture
// stores without an injected family.
func attachSpellClassicComparison(ctx context.Context, id int64, live bool, rec map[string]any) {
	fam := records.SpellRankFamilyForContext(ctx, live, strconv.FormatInt(id, 10))
	if fam == nil {
		return
	}
	rec["classic_comparison"] = fam
}

// attachKindDiffDetailExtra adds top-level diff_verdict on spell/quest detail
// responses with the exact item badge string values. Omitted unless the
// diff_entity pin and publication policy gates pass (same policy as browse).
// Spell detail reads diff through LookupKindDiffsForDetail: the pinned
// diff_entity spell comparison ignores SpellEffect rows, so an unchanged
// diff_entity verdict is enriched from the pinned Forever-vs-Classic Era rank
// family comparison (damage range / spell power coefficient / level).
func attachKindDiffDetailExtra(ctx context.Context, kind string, id int64, info BuildInfo, rec map[string]any) {
	idStr := strconv.FormatInt(id, 10)
	dr := records.LookupKindDiffsForDetail(ctx, kind, info.Version, info.BuildKey, []string{idStr})
	if dr.Status == records.ItemDiffStatusOK {
		v := dr.VerdictFor(idStr)
		rec["diff_verdict"] = v.Verdict
		if v.Verdict == records.ItemVerdictChanged && len(v.ChangedFields) > 0 {
			rec["changed_fields"] = v.ChangedFields
		}
	}
}
