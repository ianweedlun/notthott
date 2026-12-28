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

// attachKindDiffDetailExtra adds top-level diff_verdict on spell/quest detail
// responses with the exact item badge string values. Omitted unless the
// diff_entity pin and publication policy gates pass (same policy as browse).
func attachKindDiffDetailExtra(ctx context.Context, kind string, id int64, info BuildInfo, rec map[string]any) {
	idStr := strconv.FormatInt(id, 10)
	dr := records.LookupKindDiffs(ctx, kind, info.Version, info.BuildKey, []string{idStr})
	if dr.Status == records.ItemDiffStatusOK {
		rec["diff_verdict"] = dr.VerdictFor(idStr).Verdict
	}
}
