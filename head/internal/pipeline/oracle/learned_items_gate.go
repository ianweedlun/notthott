package oracle

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pipeline"
	"github.com/ianweedlun/notthott/head/internal/pipeline/client"
)

// Item-taught availability gate (rules v1.6).
//
// A client DB2 item→teach-spell edge (ItemXItemEffect → ItemEffect
// TriggerType=6, layer client) is kept in the primary `learned_from_items`
// statement only when BOTH hold:
//
//  1. the item's client `Item.ClassID` does NOT map to an OBSOLETE ItemClass
//     name, and
//  2. the item has >0 held acquisition sources (item_source designed/recorded
//     rollup, a vendor stock entry, or a quest item_reward).
//
// Excluded edges are moved to the non-primary provenance property
// `learned_from_items_unconfirmed` with an explicit reason list — never linked
// in the primary learn block. Documented OR rule: exclude if ItemClass is
// obsolete OR no held acquisition source.
const (
	itemLearnGateRule = "item-learn-availability-gate-v1.6"
	unconfirmedLabel  = "unconfirmed DB2 item link, no acquisition source"
)

// obsoleteItemClassIDs are the pinned client ItemClass IDs whose ClassName_lang
// contains "OBSOLETE" in wowf-1.60.1.71619.sqlite (measured:
// SELECT ID, ClassName_lang FROM ItemClass WHERE ClassName_lang LIKE '%OBSOLETE%'):
//   - 4  Jewelry(OBSOLETE)
//   - 9  Generic(OBSOLETE)
//   - 11 Money(OBSOLETE)
//   - 15 Permanent(OBSOLETE)
var obsoleteItemClassIDs = map[int64]bool{4: true, 9: true, 11: true, 15: true}

type unconfirmedItemLearn struct {
	ItemID        int64    `json:"item_id"`
	RequiredLevel int64    `json:"required_level"`
	IconID        int64    `json:"icon_id,omitempty"`
	ItemEffectID  int64    `json:"item_effect_id"`
	ItemClassID   *int64   `json:"item_class_id,omitempty"`
	Reasons       []string `json:"reasons"`
	Label         string   `json:"label"`
}

type unconfirmedLearnedFrom struct {
	Label string                 `json:"label"`
	Rule  string                 `json:"rule"`
	Items []unconfirmedItemLearn `json:"items"`
}

// collectHeldItemAcquisition returns item ids with held acquisition evidence
// from already-emitted statements: item_source designed/recorded rollup
// (non-empty) or recorded_base_sources > 0, vendor stock entries, and quest
// item_rewards (kind "item").
func collectHeldItemAcquisition(stmts []oracle2.StatementInput) map[int64]bool {
	out := map[int64]bool{}
	for _, st := range stmts {
		id, err := strconv.ParseInt(st.EntityID, 10, 64)
		if err != nil || id <= 0 {
			continue
		}
		switch st.Kind {
		case "item_source":
			switch st.Property {
			case "designed", "recorded":
				var arr []json.RawMessage
				if json.Unmarshal([]byte(st.ValueJSON), &arr) == nil && len(arr) > 0 {
					out[id] = true
				}
			case "recorded_base_sources":
				var n int64
				if json.Unmarshal([]byte(st.ValueJSON), &n) == nil && n > 0 {
					out[id] = true
				}
			}
		case "vendor":
			if st.Property != "stock" {
				continue
			}
			var arr []struct {
				ItemID int64 `json:"item_id"`
			}
			if json.Unmarshal([]byte(st.ValueJSON), &arr) == nil {
				for _, el := range arr {
					if el.ItemID > 0 {
						out[el.ItemID] = true
					}
				}
			}
		case "quest":
			if st.Property != "item_rewards" {
				continue
			}
			var arr []struct {
				ID   int64  `json:"id"`
				Kind string `json:"kind"`
			}
			if json.Unmarshal([]byte(st.ValueJSON), &arr) == nil {
				for _, el := range arr {
					if el.ID > 0 && el.Kind == "item" {
						out[el.ID] = true
					}
				}
			}
		}
	}
	return out
}

// filterItemLearnSources applies the rules-v1.6 item-learn availability gate
// after all statement synthesis has run. It returns the statement slice with
// primary learned_from_items statements filtered (dropped when no item
// survives) and non-primary learned_from_items_unconfirmed notes appended for
// every excluded edge.
func filterItemLearnSources(stmts []oracle2.StatementInput, cl *client.Data) ([]oracle2.StatementInput, error) {
	acq := collectHeldItemAcquisition(stmts)
	out := make([]oracle2.StatementInput, 0, len(stmts))
	var extra []oracle2.StatementInput
	for _, st := range stmts {
		if st.Kind != "spell" || st.Property != "learned_from_items" {
			out = append(out, st)
			continue
		}
		items, ok := oracle2.DecodeLearnedFromItems(st.ValueJSON)
		if !ok || len(items) == 0 {
			out = append(out, st)
			continue
		}
		kept := make([]oracle2.LearnedFromItem, 0, len(items))
		var excluded []unconfirmedItemLearn
		for _, it := range items {
			if it.ItemID <= 0 {
				continue
			}
			var reasons []string
			var classID *int64
			if cl != nil {
				if cls, hasCls := cl.ItemClass[it.ItemID]; hasCls {
					cid := cls[0]
					if obsoleteItemClassIDs[cid] {
						classID = &cid
						reasons = append(reasons, fmt.Sprintf("obsolete_item_class:%d", cid))
					}
				}
			}
			if !acq[it.ItemID] {
				reasons = append(reasons, "no_held_acquisition_source")
			}
			if len(reasons) == 0 {
				kept = append(kept, it)
				continue
			}
			label := "unconfirmed DB2 item learn link (excluded from primary learned_from_items)"
			if !acq[it.ItemID] {
				label = unconfirmedLabel
			}
			excluded = append(excluded, unconfirmedItemLearn{
				ItemID:        it.ItemID,
				RequiredLevel: it.RequiredLevel,
				IconID:        it.IconID,
				ItemEffectID:  it.ItemEffectID,
				ItemClassID:   classID,
				Reasons:       reasons,
				Label:         label,
			})
		}
		if len(kept) > 0 {
			vj, err := pipeline.CanonJSON(kept)
			if err != nil {
				return nil, err
			}
			filtered := st
			filtered.ValueJSON = vj
			out = append(out, filtered)
		}
		if len(excluded) > 0 {
			note := unconfirmedLearnedFrom{
				Label: "unconfirmed DB2 item links — excluded from primary learn sources",
				Rule:  itemLearnGateRule,
				Items: excluded,
			}
			vj, err := pipeline.CanonJSON(note)
			if err != nil {
				return nil, err
			}
			guid := strings.Replace(st.GUID, ":learned_from_items:", ":learned_from_items_unconfirmed:", 1)
			if guid == st.GUID {
				guid = fmt.Sprintf("spell:%s:learned_from_items_unconfirmed:1", st.EntityID)
			}
			extra = append(extra, oracle2.StatementInput{
				GUID:         guid,
				Kind:         st.Kind,
				EntityID:     st.EntityID,
				Property:     "learned_from_items_unconfirmed",
				ValueJSON:    vj,
				Rank:         st.Rank,
				Layer:        st.Layer,
				Source:       st.Source,
				SourceCommit: st.SourceCommit,
				TargetBuild:  st.TargetBuild,
				RetrievedAt:  st.RetrievedAt,
			})
		}
	}
	return append(out, extra...), nil
}
