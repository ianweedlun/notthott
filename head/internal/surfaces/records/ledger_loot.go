package records

import (
	"context"
	"sort"
	"strconv"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

// Read-side Ledger helpers for record pages. Optional interfaces allow hermetic
// fakes to inject (or fail) Ledger reads without touching PostgreSQL; existing
// fakes that do not implement them fall back to the context pool (nil in
// hermetic tests). Every Ledger error fails open to canonical rendering.

type ledgerItemSourceQuerier interface {
	LedgerDropRatesForItem(ctx context.Context, itemID string) ([]oracle2.LedgerDropRate, error)
	LedgerItemRewardsForItem(ctx context.Context, itemID string) ([]oracle2.LedgerItemReward, error)
}

type ledgerQuestRewardsQuerier interface {
	LedgerQuestRewards(ctx context.Context, questID string) ([]oracle2.LedgerItemReward, *int64, error)
}

func (p pgStatementQuerier) LedgerDropRatesForItem(ctx context.Context, itemID string) ([]oracle2.LedgerDropRate, error) {
	return oracle2.QueryLedgerDropRatesForItem(ctx, p.pool, itemID)
}

func (p pgStatementQuerier) LedgerItemRewardsForItem(ctx context.Context, itemID string) ([]oracle2.LedgerItemReward, error) {
	return oracle2.QueryLedgerItemRewardsForItem(ctx, p.pool, itemID)
}

func (p pgStatementQuerier) LedgerQuestRewards(ctx context.Context, questID string) ([]oracle2.LedgerItemReward, *int64, error) {
	return oracle2.QueryLedgerQuestRewards(ctx, p.pool, questID)
}

func fetchLedgerDropsForItem(ctx context.Context, stmtSrc StatementQuerier, itemID string) []oracle2.LedgerDropRate {
	if lq, ok := stmtSrc.(ledgerItemSourceQuerier); ok {
		rows, err := lq.LedgerDropRatesForItem(ctx, itemID)
		if err != nil {
			return nil
		}
		return rows
	}
	if pool := platform.PoolFromContext(ctx); pool != nil {
		rows, err := oracle2.QueryLedgerDropRatesForItem(ctx, pool, itemID)
		if err != nil {
			return nil
		}
		return rows
	}
	return nil
}

func fetchLedgerItemRewardsForItem(ctx context.Context, stmtSrc StatementQuerier, itemID string) []oracle2.LedgerItemReward {
	if lq, ok := stmtSrc.(ledgerItemSourceQuerier); ok {
		rows, err := lq.LedgerItemRewardsForItem(ctx, itemID)
		if err != nil {
			return nil
		}
		return rows
	}
	if pool := platform.PoolFromContext(ctx); pool != nil {
		rows, err := oracle2.QueryLedgerItemRewardsForItem(ctx, pool, itemID)
		if err != nil {
			return nil
		}
		return rows
	}
	return nil
}

func fetchLedgerQuestRewards(ctx context.Context, stmtSrc StatementQuerier, questID string) ([]oracle2.LedgerItemReward, *int64) {
	if lq, ok := stmtSrc.(ledgerQuestRewardsQuerier); ok {
		r, m, err := lq.LedgerQuestRewards(ctx, questID)
		if err != nil {
			return nil, nil
		}
		return r, m
	}
	if pool := platform.PoolFromContext(ctx); pool != nil {
		r, m, err := oracle2.QueryLedgerQuestRewards(ctx, pool, questID)
		if err != nil {
			return nil, nil
		}
		return r, m
	}
	return nil, nil
}

type itemSourceLedgerEntry struct {
	raw   itemSourceRaw
	basis string
	layer string
}

// mergeItemSourceLedgerEntries merges Ledger NPC drop rates into canonical NPC
// item_source entries, deduped per npc_id. Canonical non-nil rates win; unknown
// canonical rates are filled only from positive Ledger rates; unknown (NULL)
// Ledger rates create real rows with nil chance (rendered "unknown", never "0%").
// Output NPC rows are sorted by known chance desc (nil last), then npc_id asc,
// followed by non-NPC canonical rows. Never mutates its inputs.
func mergeItemSourceLedgerEntries(canonical []itemSourceLedgerEntry, drops []oracle2.LedgerDropRate) ([]itemSourceLedgerEntry, []string) {
	extraLayerSet := map[string]bool{}
	dedupDrops := make([]oracle2.LedgerDropRate, 0, len(drops))
	for _, d := range drops {
		if oracle2.LedgerDropRateHasEntry(d) {
			dedupDrops = append(dedupDrops, d)
		}
	}
	sort.Slice(dedupDrops, func(i, j int) bool {
		if dedupDrops[i].NPCID != dedupDrops[j].NPCID {
			return dedupDrops[i].NPCID < dedupDrops[j].NPCID
		}
		// Known positive rates beat unknown rates for the same NPC, then chance desc.
		pi, pj := dedupDrops[i].ChancePer10000 > 0, dedupDrops[j].ChancePer10000 > 0
		if pi != pj {
			return pi
		}
		if dedupDrops[i].ChancePer10000 != dedupDrops[j].ChancePer10000 {
			return dedupDrops[i].ChancePer10000 > dedupDrops[j].ChancePer10000
		}
		if dedupDrops[i].Layer != dedupDrops[j].Layer {
			return dedupDrops[i].Layer < dedupDrops[j].Layer
		}
		return dedupDrops[i].OriginKey < dedupDrops[j].OriginKey
	})

	dropByNPC := map[int64]oracle2.LedgerDropRate{}
	for _, d := range dedupDrops {
		if _, ok := dropByNPC[d.NPCID]; !ok {
			dropByNPC[d.NPCID] = d
		}
	}

	npcEntries := make([]itemSourceLedgerEntry, 0, len(canonical))
	otherEntries := make([]itemSourceLedgerEntry, 0)
	seenNPC := map[int64]bool{}
	for _, e := range canonical {
		if e.raw.SourceKind == "npc" && e.raw.SourceID > 0 {
			if seenNPC[e.raw.SourceID] {
				continue
			}
			seenNPC[e.raw.SourceID] = true
			if d, ok := dropByNPC[e.raw.SourceID]; ok {
				extraLayerSet[d.Layer] = true
				if (e.raw.Chance == nil || *e.raw.Chance <= 0) && d.ChancePer10000 > 0 {
					pct := float64(d.ChancePer10000) / 100.0
					e.raw.Chance = &pct
				}
			}
			npcEntries = append(npcEntries, e)
		} else {
			otherEntries = append(otherEntries, e)
		}
	}
	for npcID, d := range dropByNPC {
		if seenNPC[npcID] {
			continue
		}
		extraLayerSet[d.Layer] = true
		raw := itemSourceRaw{SourceID: npcID, SourceKind: "npc"}
		if d.ChancePer10000 > 0 {
			pct := float64(d.ChancePer10000) / 100.0
			raw.Chance = &pct
		}
		npcEntries = append(npcEntries, itemSourceLedgerEntry{
			raw:   raw,
			basis: "drop_rate",
			layer: d.Layer,
		})
	}
	sort.Slice(npcEntries, func(i, j int) bool {
		ci, cj := npcEntries[i].raw.Chance, npcEntries[j].raw.Chance
		ki, kj := ci != nil && *ci > 0, cj != nil && *cj > 0
		if ki != kj {
			return ki
		}
		if ki && *ci != *cj {
			return *ci > *cj
		}
		return npcEntries[i].raw.SourceID < npcEntries[j].raw.SourceID
	})
	sort.Slice(otherEntries, func(i, j int) bool {
		return otherEntries[i].raw.SourceID < otherEntries[j].raw.SourceID
	})
	extraLayers := make([]string, 0, len(extraLayerSet))
	for l := range extraLayerSet {
		extraLayers = append(extraLayers, l)
	}
	sort.Strings(extraLayers)
	return append(npcEntries, otherEntries...), extraLayers
}

func itemSourceQuestRewardLinks(rewards []oracle2.LedgerItemReward, allNames map[oracle2.EntityRef]string) ([]LinkedEntity, []string) {
	byQID := map[int64]string{}
	for _, r := range rewards {
		qid, err := strconv.ParseInt(r.QuestID, 10, 64)
		if err != nil || qid <= 0 {
			continue
		}
		if _, ok := byQID[qid]; !ok {
			byQID[qid] = r.Layer
		}
	}
	ids := make([]int64, 0, len(byQID))
	for id := range byQID {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	links := make([]LinkedEntity, 0, len(ids))
	layerSet := map[string]bool{}
	for _, id := range ids {
		qid := strconv.FormatInt(id, 10)
		links = append(links, LinkedEntity{
			Href: "/quests/" + qid,
			Name: lookupEntityName(allNames, "quest", qid, "Quest"),
		})
		if l := byQID[id]; l != "" {
			layerSet[l] = true
		}
	}
	layers := make([]string, 0, len(layerSet))
	for l := range layerSet {
		layers = append(layers, l)
	}
	sort.Strings(layers)
	return links, layers
}
