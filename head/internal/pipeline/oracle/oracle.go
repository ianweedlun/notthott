// Package oracle synthesizes the pinned source layers directly in Go and loads
// canonical Wikibase statements and qualifiers straight into PostgreSQL.
package oracle

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pipeline"
	"github.com/ianweedlun/notthott/head/internal/pipeline/cjber"
	"github.com/ianweedlun/notthott/head/internal/pipeline/client"
	"github.com/ianweedlun/notthott/head/internal/pipeline/eglink"
	"github.com/ianweedlun/notthott/head/internal/pipeline/polestar"
	"github.com/ianweedlun/notthott/head/internal/pipeline/questie"
	"github.com/ianweedlun/notthott/head/internal/pipeline/zone"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	RulesVersion       = "1.7.0"
	DefaultTargetBuild = "1.60.1.71619"
	// DefaultZoneAnchorsPath is the Forever reference zone level anchor JSON
	// (lives outside git in /home/ian/notthott-data; missing file = empty map).
	DefaultZoneAnchorsPath = "/home/ian/notthott-data/zone-level-anchors-forever-2026-12-26.json"
)

// Options configures a full Go oracle build straight to PostgreSQL.
type Options struct {
	ClientDB          string
	QuestieDir        string
	PolestarDir       string
	EGLinkDir         string
	CJBErDir          string
	ForeverFraddonsDB string
	// ForeverFraddonsPrank is the sha256-pinned prank profession-rank trainer
	// JSON slice; empty uses DefaultForeverFraddonsPrank (missing file = no
	// statements, present-but-mismatched fails closed).
	ForeverFraddonsPrank string
	RareArtifact         string
	TargetBuild          string
	RetrievedAt          string
	ZoneAnchorsPath      string
}

// BuildReport summarizes a full Go oracle build + PG load.
type BuildReport struct {
	RulesVersion string                  `json:"rules_version"`
	TargetBuild  string                  `json:"target_build"`
	Stats        oracle2.LoadStats       `json:"stats"`
	ReproHash    oracle2.ReproHashResult `json:"reprohash"`
}

type builder struct {
	targetBuild string
	stmts       []oracle2.StatementInput
	quals       []oracle2.QualifierInput
	cSeq        map[string]int
	layerCommit map[string]string
	retrievedAt map[string]string
}

func newBuilder(targetBuild string) *builder {
	return &builder{
		targetBuild: targetBuild,
		stmts:       make([]oracle2.StatementInput, 0, 390000),
		quals:       make([]oracle2.QualifierInput, 0, 6000),
		cSeq:        make(map[string]int),
		layerCommit: map[string]string{rareLayer: rareSourceCommit, trainerExactLayer: trainerExactSourceCommit},
		retrievedAt: map[string]string{rareLayer: "2026-12-23T15:33:02Z"},
	}
}

// layerForSource maps an addBase source descriptor onto the statement layer.
// Importer layer constants ("world:questie", "world:polestar", "world:eglink",
// "annot:cjber") win; client descriptors ("client", "client:Table.Column") and
// derived client-side descriptors keep the client layer.
func layerForSource(src string) string {
	switch {
	case strings.HasPrefix(src, questie.Layer):
		return questie.Layer
	case strings.HasPrefix(src, polestar.Layer):
		return polestar.Layer
	case strings.HasPrefix(src, eglink.Layer):
		return eglink.Layer
	case strings.HasPrefix(src, cjber.Layer):
		return cjber.Layer
	case strings.HasPrefix(src, rareLayer):
		return rareLayer
	case strings.HasPrefix(src, trainerExactLayer):
		return trainerExactLayer
	default:
		return "client"
	}
}

// buildForLayer returns the pinned target build for an importer layer, falling
// back to the model target build for client and derived/oracle layers.
func buildForLayer(layer, fallback string) string {
	switch layer {
	case questie.Layer:
		return questie.TargetBuild
	case polestar.Layer:
		return polestar.TargetBuild
	case eglink.Layer:
		return eglink.TargetBuild
	case cjber.Layer:
		return cjber.SourceBuild
	case trainerExactLayer:
		return trainerExactBuild
	default:
		return fallback
	}
}

func (b *builder) addBase(kind string, id int64, prop string, val any, src string) error {
	return b.addBaseLayer(kind, id, prop, val, layerForSource(src), src)
}

func (b *builder) addBaseLayer(kind string, id int64, prop string, val any, layer, src string) error {
	if val == nil {
		return nil
	}
	vj, err := pipeline.CanonJSON(val)
	if err != nil {
		return err
	}
	eid := strconv.FormatInt(id, 10)
	var srcArg any
	if src != "" {
		srcArg = src
	}
	var commitArg any
	if c := b.layerCommit[layer]; c != "" {
		commitArg = c
	}
	var retArg any
	if r := b.retrievedAt[layer]; r != "" {
		retArg = r
	}
	b.stmts = append(b.stmts, oracle2.StatementInput{
		GUID:         fmt.Sprintf("%s:%s:%s:1", kind, eid, prop),
		Kind:         kind,
		EntityID:     eid,
		Property:     prop,
		ValueJSON:    vj,
		Rank:         "normal",
		Layer:        layer,
		Source:       srcArg,
		SourceCommit: commitArg,
		TargetBuild:  buildForLayer(layer, b.targetBuild),
		RetrievedAt:  retArg,
	})
	return nil
}

func (b *builder) addConflict(kind string, id int64, prop, chosenLayer, otherLayer string, otherVal any) error {
	eid := strconv.FormatInt(id, 10)
	key := kind + "\x00" + eid + "\x00" + prop
	b.cSeq[key]++
	guid := fmt.Sprintf("%s:%s:%s:c%d", kind, eid, prop, b.cSeq[key])

	vj, err := pipeline.CanonJSON(otherVal)
	if err != nil {
		return err
	}
	b.stmts = append(b.stmts, oracle2.StatementInput{
		GUID:        guid,
		Kind:        kind,
		EntityID:    eid,
		Property:    prop,
		ValueJSON:   vj,
		Rank:        "normal",
		Layer:       otherLayer,
		Source:      nil,
		TargetBuild: buildForLayer(otherLayer, b.targetBuild),
	})
	qvj, err := pipeline.CanonJSON(chosenLayer)
	if err != nil {
		return err
	}
	b.quals = append(b.quals, oracle2.QualifierInput{
		GUID:      guid,
		Qualifier: "conflict_with_layer",
		ValueJSON: qvj,
	})
	return nil
}

func rstrip(s string) string {
	return strings.TrimRight(s, " \t\r\n")
}

func decodeEGText(s string) string {
	s = strings.ReplaceAll(s, "$B", "\n")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return rstrip(s)
}

// BuildToPG runs all Go importers directly from pinned sources, synthesizes the
// canonical statement model in memory, and bulk-loads straight to PostgreSQL.
func BuildToPG(ctx context.Context, pool *pgxpool.Pool, opts Options) (*BuildReport, error) {
	cl, err := client.Load(opts.ClientDB)
	if err != nil {
		return nil, fmt.Errorf("load client: %w", err)
	}
	ffDB, err := openPinnedForeverFraddons(opts.ForeverFraddonsDB)
	if err != nil {
		return nil, fmt.Errorf("load foreverfraddons trainer layer: %w", err)
	}
	defer ffDB.Close()
	ffTrainers, err := decodeForeverFraddonsTrainers(ffDB, opts.ClientDB)
	if err != nil {
		return nil, fmt.Errorf("load foreverfraddons trainer layer: %w", err)
	}
	ffFills, err := decodeForeverFraddonsFills(ffDB)
	if err != nil {
		return nil, fmt.Errorf("load foreverfraddons fill layer: %w", err)
	}
	ffSkillLineNames, err := loadClientSkillLineNames(opts.ClientDB)
	if err != nil {
		return nil, fmt.Errorf("load client SkillLine names: %w", err)
	}
	ffSkillAbilities, err := loadClientSkillAbilities(opts.ClientDB)
	if err != nil {
		return nil, fmt.Errorf("load client SkillLineAbility thresholds: %w", err)
	}
	ffRecipes, err := decodeForeverFraddonsRecipes(ffDB, ffSkillLineNames)
	if err != nil {
		return nil, fmt.Errorf("load foreverfraddons recipe layer: %w", err)
	}
	ffRecipes.SkillAbilities = ffSkillAbilities
	ffRecipeTeaches, err := decodeForeverFraddonsRecipeTeaches(ffDB)
	if err != nil {
		return nil, fmt.Errorf("load foreverfraddons recipe.teaches layer: %w", err)
	}
	ffServices, err := decodeForeverFraddonsServices(ffDB)
	if err != nil {
		return nil, fmt.Errorf("load foreverfraddons service_flags layer: %w", err)
	}
	ffVlim, err := decodeForeverFraddonsVlim(ffDB)
	if err != nil {
		return nil, fmt.Errorf("load foreverfraddons limited_stock layer: %w", err)
	}
	ffQG, err := decodeForeverFraddonsQG(ffDB)
	if err != nil {
		return nil, fmt.Errorf("load foreverfraddons object_givers layer: %w", err)
	}
	ffQuestNPCFill, err := decodeForeverFraddonsQuestNPCFill(ffDB)
	if err != nil {
		return nil, fmt.Errorf("load foreverfraddons quest npc fill layer: %w", err)
	}
	ffPrank, err := loadPinnedForeverFraddonsPrank(opts.ForeverFraddonsPrank)
	if err != nil {
		return nil, fmt.Errorf("load foreverfraddons prank layer: %w", err)
	}
	ffClientTeachPairs, err := loadClientItemTeachPairs(opts.ClientDB)
	if err != nil {
		return nil, fmt.Errorf("load client ItemEffect TriggerType=6 teach pairs: %w", err)
	}
	qData, _, err := questie.Load(questie.Options{SourceDir: opts.QuestieDir, RetrievedAt: opts.RetrievedAt})
	if err != nil {
		return nil, fmt.Errorf("load questie: %w", err)
	}
	pData, _, err := polestar.Load(polestar.Options{PackageDir: opts.PolestarDir, RetrievedAt: opts.RetrievedAt})
	if err != nil {
		return nil, fmt.Errorf("load polestar: %w", err)
	}
	eData, _, err := eglink.Load(eglink.Options{SrcDir: opts.EGLinkDir, RetrievedAt: opts.RetrievedAt})
	if err != nil {
		return nil, fmt.Errorf("load eglink: %w", err)
	}
	cData, _, err := cjber.Load(cjber.Options{SrcDir: opts.CJBErDir, RetrievedAt: opts.RetrievedAt})
	if err != nil {
		return nil, fmt.Errorf("load cjber: %w", err)
	}
	rareSrc, err := loadRareSource(opts.RareArtifact)
	if err != nil {
		return nil, fmt.Errorf("load rare annotation: %w", err)
	}
	zoneAnchorsPath := opts.ZoneAnchorsPath
	if zoneAnchorsPath == "" {
		zoneAnchorsPath = DefaultZoneAnchorsPath
	}
	foreverAnchors, err := loadForeverZoneAnchors(zoneAnchorsPath)
	if err != nil {
		return nil, fmt.Errorf("load zone anchors: %w", err)
	}

	targetBuild := opts.TargetBuild
	if targetBuild == "" {
		targetBuild = DefaultTargetBuild
	}
	b := newBuilder(targetBuild)

	// Index Questie
	qQuests := make(map[int64]questie.QuestRow, len(qData.Quests))
	for _, r := range qData.Quests {
		qQuests[r.ID] = r
	}
	qNPCs := make(map[int64]questie.NPCRow, len(qData.NPCs))
	for _, r := range qData.NPCs {
		qNPCs[r.ID] = r
	}
	qObjs := make(map[int64]questie.ObjectRow, len(qData.Objects))
	for _, r := range qData.Objects {
		qObjs[r.ID] = r
	}
	qItems := make(map[int64]questie.ItemRow, len(qData.Items))
	for _, r := range qData.Items {
		qItems[r.ID] = r
	}
	qQuestRewards := make(map[int64][]int64)
	for _, it := range qData.Items {
		for _, qid := range it.QuestRewards {
			if qid > 0 {
				qQuestRewards[qid] = append(qQuestRewards[qid], it.ID)
			}
		}
	}
	qRelations := make(map[int64][]questRelationOut)
	for _, rel := range qData.QuestRelations {
		qRelations[rel.QuestID] = append(qRelations[rel.QuestID], questRelationOut{
			RelatedQuestID: rel.Related, RelationType: rel.Relation,
		})
	}
	for qid := range qRelations {
		arr := qRelations[qid]
		sort.Slice(arr, func(i, j int) bool {
			if arr[i].RelationType != arr[j].RelationType {
				return arr[i].RelationType < arr[j].RelationType
			}
			return arr[i].RelatedQuestID < arr[j].RelatedQuestID
		})
		qRelations[qid] = arr
	}
	qPreEdges := indexQuestiePreQuests(qData.QuestRelations)

	// Index Polestar
	pQuests := make(map[int64]polestar.QuestRow, len(pData.Quests))
	for _, r := range pData.Quests {
		pQuests[r.ID] = r
	}
	pStarts := make(map[int64][]typedLink)
	for _, r := range pData.QuestStarts {
		pStarts[r.Quest] = append(pStarts[r.Quest], typedLink{Kind: r.Kind, ID: r.ID})
	}
	pEnds := make(map[int64][]typedLink)
	for _, r := range pData.QuestEnds {
		pEnds[r.Quest] = append(pEnds[r.Quest], typedLink{Kind: r.Kind, ID: r.ID})
	}
	pObjs := make(map[int64][]polestar.QuestObjectiveRow)
	for _, r := range pData.QuestObjectives {
		pObjs[r.Quest] = append(pObjs[r.Quest], r)
	}
	pPrereqs := make(map[int64][]polestar.QuestPrereqRow)
	for _, r := range pData.QuestPrereqs {
		pPrereqs[r.Quest] = append(pPrereqs[r.Quest], r)
	}
	pRewards := make(map[int64][]polestar.QuestRewardRow)
	for _, r := range pData.QuestRewards {
		pRewards[r.Quest] = append(pRewards[r.Quest], r)
	}
	pNPCs := make(map[int64]polestar.NPCRow, len(pData.NPCs))
	for _, r := range pData.NPCs {
		pNPCs[r.ID] = r
	}
	pObjects := make(map[int64]polestar.ObjectRow, len(pData.Objects))
	for _, r := range pData.Objects {
		pObjects[r.ID] = r
	}
	pObjQuests := make(map[int64]map[int64]bool)
	for _, r := range pData.QuestStarts {
		if r.Kind == "object" {
			if pObjQuests[r.ID] == nil {
				pObjQuests[r.ID] = make(map[int64]bool)
			}
			pObjQuests[r.ID][r.Quest] = true
		}
	}
	for _, r := range pData.QuestEnds {
		if r.Kind == "object" {
			if pObjQuests[r.ID] == nil {
				pObjQuests[r.ID] = make(map[int64]bool)
			}
			pObjQuests[r.ID][r.Quest] = true
		}
	}
	pItems := make(map[int64]polestar.ItemRow, len(pData.Items))
	for _, r := range pData.Items {
		pItems[r.ID] = r
	}
	pSpawnNPCs, pSpawnObjects := polestarSpawnPoints(pData.Spawns)

	// Index EGLink
	eQuests := make(map[int64]eglink.QuestRow, len(eData.Quests))
	for _, r := range eData.Quests {
		eQuests[r.QuestID] = r
	}
	eCreatures := make(map[int64]eglink.CreatureRow, len(eData.Creatures))
	for _, r := range eData.Creatures {
		eCreatures[r.CreatureID] = r
	}
	eNPCs := make(map[int64]eglink.NPCRow, len(eData.NPCs))
	for _, r := range eData.NPCs {
		eNPCs[r.ID] = r
	}
	eObjects := make(map[int64]eglink.ObjectRow, len(eData.Objects))
	for _, r := range eData.Objects {
		eObjects[r.ObjectID] = r
	}

	// 1. Quests
	qIDs := sortedUnionKeys(qQuests, pQuests, eQuests)
	questZoneMap := make(map[int64][]int64) // zone_id -> quest levels
	for _, qid := range qIDs {
		qq, hasQ := qQuests[qid]
		pq, hasP := pQuests[qid]
		eq, hasE := eQuests[qid]

		// title: Q -> P -> E
		var title *string
		var titleSrc string
		if hasQ {
			s := rstrip(qq.Title)
			title = &s
			titleSrc = questie.Layer
		} else if hasP && pq.Title != nil {
			s := rstrip(*pq.Title)
			title = &s
			titleSrc = polestar.Layer
		} else if hasE && eq.Title != nil {
			s := rstrip(*eq.Title)
			title = &s
			titleSrc = eglink.Layer
		}
		if title != nil {
			if err := b.addBase("quest", qid, "title", *title, titleSrc); err != nil {
				return nil, err
			}
			if titleSrc != polestar.Layer && hasP && pq.Title != nil && rstrip(*pq.Title) != *title {
				_ = b.addConflict("quest", qid, "title", titleSrc, polestar.Layer, rstrip(*pq.Title))
			}
			if titleSrc != eglink.Layer && hasE && eq.Title != nil && rstrip(*eq.Title) != *title {
				_ = b.addConflict("quest", qid, "title", titleSrc, eglink.Layer, rstrip(*eq.Title))
			}
		}

		// level: E (> 0) -> Q -> P (rules v1.5)
		lvl, err := emitQuestLevel(b, qid, hasQ, qq, hasP, pq, hasE, eq)
		if err != nil {
			return nil, err
		}

		// zone: Q -> P -> E (0 = missing)
		var zone *int64
		var zoneSrc string
		if hasQ && qq.Zone != nil && *qq.Zone != 0 {
			zone = qq.Zone
			zoneSrc = questie.Layer
		} else if hasP && pq.ZoneArea != nil && *pq.ZoneArea != 0 {
			zone = pq.ZoneArea
			zoneSrc = polestar.Layer
		} else if hasE && eq.ZoneAreaID != nil && *eq.ZoneAreaID != 0 {
			zone = eq.ZoneAreaID
			zoneSrc = eglink.Layer
		}
		if zone != nil {
			if err := b.addBase("quest", qid, "zone", *zone, zoneSrc); err != nil {
				return nil, err
			}
			if *zone > 0 && lvl != nil && *lvl > 0 {
				questZoneMap[*zone] = append(questZoneMap[*zone], *lvl)
			}
			if *zone > 0 {
				if zoneSrc != polestar.Layer && hasP && pq.ZoneArea != nil && *pq.ZoneArea > 0 && *pq.ZoneArea != *zone {
					_ = b.addConflict("quest", qid, "zone", zoneSrc, polestar.Layer, *pq.ZoneArea)
				}
				if zoneSrc != eglink.Layer && hasE && eq.ZoneAreaID != nil && *eq.ZoneAreaID > 0 && *eq.ZoneAreaID != *zone {
					_ = b.addConflict("quest", qid, "zone", zoneSrc, eglink.Layer, *eq.ZoneAreaID)
				}
			}
			// zone_name
			if *zone > 0 {
				if zn, ok := cl.AreaNames[*zone]; ok {
					_ = b.addBase("quest", qid, "zone_name", zn, "client:AreaTable.AreaName_lang")
				}
			} else if *zone < 0 {
				if zn, ok := cl.QuestSorts[-*zone]; ok {
					_ = b.addBase("quest", qid, "zone_name", zn, "client:QuestSort.SortName_lang")
				}
			}
		}

		// side: P only
		if hasP && pq.Side != nil {
			_ = b.addBase("quest", qid, "side", *pq.Side, polestar.Layer)
		}
		// min_level: P -> E
		if hasP && pq.MinLevel != nil {
			_ = b.addBase("quest", qid, "min_level", *pq.MinLevel, polestar.Layer)
		} else if hasE && eq.MinLevel != nil {
			_ = b.addBase("quest", qid, "min_level", *eq.MinLevel, eglink.Layer)
		}
		// races: P -> E (hex -> decimal string)
		if hasP && pq.Races != nil {
			_ = b.addBase("quest", qid, "races", strconv.FormatInt(*pq.Races, 10), polestar.Layer)
		} else if hasE && eq.RaceMask != nil && strings.TrimSpace(*eq.RaceMask) != "" {
			if u, err := strconv.ParseUint(strings.TrimSpace(*eq.RaceMask), 16, 64); err == nil {
				_ = b.addBase("quest", qid, "races", strconv.FormatUint(u, 10), eglink.Layer)
			}
		}
		// classes: P only
		if hasP && pq.Classes != nil {
			_ = b.addBase("quest", qid, "classes", *pq.Classes, polestar.Layer)
		}
		// type: P -> E
		if hasP && pq.Type != nil {
			_ = b.addBase("quest", qid, "type", *pq.Type, polestar.Layer)
		} else if hasE && eq.QuestType != nil {
			_ = b.addBase("quest", qid, "type", *eq.QuestType, eglink.Layer)
		}
		// description: E -> Q
		if hasE && eq.Description != nil {
			_ = b.addBase("quest", qid, "description", decodeEGText(*eq.Description), eglink.Layer)
		} else if hasQ && qq.Description != nil {
			_ = b.addBase("quest", qid, "description", rstrip(*qq.Description), questie.Layer)
		}
		// objective_text: E -> Q
		var objText *string
		var objTextSrc string
		if hasE && eq.ObjectivesText != nil {
			s := decodeEGText(*eq.ObjectivesText)
			objText = &s
			objTextSrc = eglink.Layer
		} else if hasQ && qq.ObjectiveText != nil {
			s := rstrip(*qq.ObjectiveText)
			objText = &s
			objTextSrc = questie.Layer
		}
		if objText != nil {
			_ = b.addBase("quest", qid, "objective_text", *objText, objTextSrc)
			if objTextSrc == eglink.Layer && hasQ && qq.ObjectiveText != nil && rstrip(*qq.ObjectiveText) != *objText {
				_ = b.addConflict("quest", qid, "objective_text", eglink.Layer, questie.Layer, rstrip(*qq.ObjectiveText))
			}
		}

		// givers: Q starts -> P quest_start
		qGivers := extractQuestieLinks(qq.Starts, true)
		pGivers := sortUniqueLinks(pStarts[qid])
		if len(qGivers) > 0 {
			_ = b.addBase("quest", qid, "givers", qGivers, questie.Layer)
			if len(qq.GiverNPCs) > 0 {
				pNPCsSet := npcOnlySet(pGivers)
				qNPCsSet := intSliceToSet(qq.GiverNPCs)
				if len(pNPCsSet) > 0 && !equalIntSets(qNPCsSet, pNPCsSet) {
					_ = b.addBase("quest", qid, "giver_npcs", sortedSetKeys(qNPCsSet), questie.Layer)
					_ = b.addConflict("quest", qid, "giver_npcs", questie.Layer, polestar.Layer, sortedSetKeys(pNPCsSet))
				}
			}
		} else if len(pGivers) > 0 {
			_ = b.addBase("quest", qid, "givers", pGivers, polestar.Layer)
		}

		// finishers: Q ends -> P quest_end
		qFinishers := extractQuestieLinks(qq.Ends, false)
		pFinishers := sortUniqueLinks(pEnds[qid])
		if len(qFinishers) > 0 {
			_ = b.addBase("quest", qid, "finishers", qFinishers, questie.Layer)
			if len(qq.FinisherNPCs) > 0 {
				pNPCsSet := npcOnlySet(pFinishers)
				qNPCsSet := intSliceToSet(qq.FinisherNPCs)
				if len(pNPCsSet) > 0 && !equalIntSets(qNPCsSet, pNPCsSet) {
					_ = b.addBase("quest", qid, "finisher_npcs", sortedSetKeys(qNPCsSet), questie.Layer)
					_ = b.addConflict("quest", qid, "finisher_npcs", questie.Layer, polestar.Layer, sortedSetKeys(pNPCsSet))
				}
			}
		} else if len(pFinishers) > 0 {
			_ = b.addBase("quest", qid, "finishers", pFinishers, polestar.Layer)
		}

		// prereq: P only (winner unchanged); Questie pre_quest_single/pre_quest_group
		// set disagreements are logged to the conflict ledger only (rules v1.5.1).
		emitQuestPrereq(b, qid, pPrereqs[qid], qPreEdges[qid])

		// typed_objectives: P -> E
		var pObjArr, eObjArr []objOut
		if pos := pObjs[qid]; len(pos) > 0 {
			sort.Slice(pos, func(i, j int) bool { return pos[i].N < pos[j].N })
			for _, o := range pos {
				k := o.Kind
				if k == "" {
					k = "unidentified"
				}
				pObjArr = append(pObjArr, objOut{Count: o.Count, Kind: k, N: o.N, Target: o.Target})
			}
		}
		if hasE && len(eq.Objectives) > 0 {
			for i, o := range eq.Objectives {
				k := o.Type
				switch k {
				case "monster":
					k = "kill"
				case "talkTo":
					k = "talk"
				case "gameObject":
					k = "object"
				case "areaTrigger", "areaTriggerEnter", "criteriaTree":
					k = "event"
				case "":
					k = "unidentified"
				}
				amt := o.Amount
				tgt := o.ObjectID
				eObjArr = append(eObjArr, objOut{Count: &amt, Kind: k, N: int64(i + 1), Target: &tgt})
			}
		}
		if len(pObjArr) > 0 {
			_ = b.addBase("quest", qid, "typed_objectives", pObjArr, polestar.Layer)
			if len(eObjArr) > 0 && !equalObjTargetCounts(pObjArr, eObjArr) {
				_ = b.addConflict("quest", qid, "typed_objectives", polestar.Layer, eglink.Layer, sortedObjTargetPairs(eObjArr))
			}
		} else if len(eObjArr) > 0 {
			_ = b.addBase("quest", qid, "typed_objectives", eObjArr, eglink.Layer)
		}

		// item_rewards: P (non-rep) -> Q
		type rewOut struct {
			Count *int64 `json:"count"`
			ID    int64  `json:"id"`
			Kind  string `json:"kind"`
		}
		var pItemRew []rewOut
		pRepMap := make(map[int64]int64)
		for _, rw := range pRewards[qid] {
			if rw.Kind == "rep" {
				if rw.Count != nil {
					pRepMap[rw.ID] = *rw.Count
				}
				continue
			}
			pItemRew = append(pItemRew, rewOut{Count: rw.Count, ID: rw.ID, Kind: rw.Kind})
		}
		sort.Slice(pItemRew, func(i, j int) bool {
			if pItemRew[i].Kind != pItemRew[j].Kind {
				return pItemRew[i].Kind < pItemRew[j].Kind
			}
			return pItemRew[i].ID < pItemRew[j].ID
		})
		qItemIDs := qQuestRewards[qid]
		sort.Slice(qItemIDs, func(i, j int) bool { return qItemIDs[i] < qItemIDs[j] })
		if len(pItemRew) > 0 {
			_ = b.addBase("quest", qid, "item_rewards", pItemRew, polestar.Layer)
			if hasQ && len(qItemIDs) > 0 {
				pIDs := make(map[int64]bool)
				for _, r := range pItemRew {
					pIDs[r.ID] = true
				}
				qIDsSet := intSliceToSet(qItemIDs)
				if !equalIntSets(pIDs, qIDsSet) {
					var qRew []rewOut
					for _, id := range qItemIDs {
						qRew = append(qRew, rewOut{Count: nil, ID: id, Kind: "item"})
					}
					_ = b.addConflict("quest", qid, "item_rewards", polestar.Layer, questie.Layer, qRew)
				}
			}
		} else if len(qItemIDs) > 0 {
			var qRew []rewOut
			for _, id := range qItemIDs {
				qRew = append(qRew, rewOut{Count: nil, ID: id, Kind: "item"})
			}
			_ = b.addBase("quest", qid, "item_rewards", qRew, questie.Layer)
		}

		// reputation_rewards: Q only
		if hasQ && qq.ReputationReward != nil {
			if arr, ok := qq.ReputationReward.([]any); ok && len(arr) > 0 {
				type repOut struct {
					Amount  any   `json:"amount"`
					Faction int64 `json:"faction"`
				}
				var repArr []repOut
				for _, pairAny := range arr {
					pair, ok := pairAny.([]any)
					if !ok || len(pair) < 2 {
						continue
					}
					fid, ok1 := toInt64(pair[0])
					if !ok1 {
						continue
					}
					repArr = append(repArr, repOut{Amount: pair[1], Faction: fid})
				}
				if len(repArr) > 0 {
					_ = b.addBase("quest", qid, "reputation_rewards", repArr, questie.Layer)
				}
			}
			if len(pRepMap) > 0 {
				qRepMap := parseQRepMap(qq.ReputationReward)
				if !equalRepMaps(qRepMap, pRepMap) {
					var pPairs [][]int64
					for _, fid := range sortedMapKeys(pRepMap) {
						pPairs = append(pPairs, []int64{fid, pRepMap[fid]})
					}
					_ = b.addConflict("quest", qid, "reputation_rewards", questie.Layer, polestar.Layer, pPairs)
				}
			}
		}

		// relations: QuestieDB static quest_relations (oriented edges) in their
		// own ask-support kind so the authored quest record keeps its field set.
		if rels := qRelations[qid]; len(rels) > 0 {
			_ = b.addBase("quest_relation", qid, "relations", rels, questie.Layer+" quest_relations")
		}

		// money: E -> P
		var money *int64
		var moneySrc string
		if hasE && eq.Rewards != nil && eq.Rewards.Money != nil {
			money = eq.Rewards.Money
			moneySrc = eglink.Layer
		} else if hasP && pq.MoneyCopper != nil {
			money = pq.MoneyCopper
			moneySrc = polestar.Layer
		}
		if money != nil {
			_ = b.addBase("quest", qid, "money", *money, moneySrc)
			if moneySrc == eglink.Layer && hasP && pq.MoneyCopper != nil && *pq.MoneyCopper != *money {
				_ = b.addConflict("quest", qid, "money", eglink.Layer, polestar.Layer, *pq.MoneyCopper)
			}
		}
	}

	// 2. NPCs
	npcIDs := sortedUnionNPCs(qNPCs, pNPCs, eCreatures, eNPCs, cl.Creatures)
	for _, nid := range npcIDs {
		qn, hasQ := qNPCs[nid]
		pn, hasP := pNPCs[nid]
		ec, hasEC := eCreatures[nid]
		en, hasEN := eNPCs[nid]
		cn, hasC := cl.Creatures[nid]

		var name *string
		var nameSrc string
		if hasQ {
			s := rstrip(qn.Name)
			name = &s
			nameSrc = questie.Layer
		} else if hasP && pn.Name != nil {
			s := rstrip(*pn.Name)
			name = &s
			nameSrc = polestar.Layer
		} else if hasEC && ec.Name != nil {
			s := rstrip(*ec.Name)
			name = &s
			nameSrc = eglink.Layer
		} else if hasEN && en.Name != nil {
			s := rstrip(*en.Name)
			name = &s
			nameSrc = eglink.Layer
		} else if hasC {
			s := rstrip(cn)
			name = &s
			nameSrc = "client"
		}
		if name != nil {
			_ = b.addBase("npc", nid, "name", *name, nameSrc)
			if nameSrc != polestar.Layer && hasP && pn.Name != nil && rstrip(*pn.Name) != *name {
				_ = b.addConflict("npc", nid, "name", nameSrc, polestar.Layer, rstrip(*pn.Name))
			}
			if nameSrc != eglink.Layer && hasEC && ec.Name != nil && rstrip(*ec.Name) != *name {
				_ = b.addConflict("npc", nid, "name", nameSrc, eglink.Layer, rstrip(*ec.Name))
			}
			if nameSrc != "client" && hasC && rstrip(cn) != *name {
				_ = b.addConflict("npc", nid, "name", nameSrc, "client", rstrip(cn))
			}
		}
		if hasQ && qn.Zone != nil {
			_ = b.addBase("npc", nid, "zone", *qn.Zone, questie.Layer)
		}
		emitNPCSubname(b, nid, ec, hasEC, pn, hasP)
		// npc.level: point-vs-span demotion -> Q -> P -> client(CreatureID) -> E
		var qRange, pRange, eRange []int64
		if hasQ && qn.Level != "" {
			if qMin, qMax, ok := parseLevelRange(qn.Level); ok {
				qRange = []int64{qMin, qMax}
			}
		}
		if hasP && pn.LevelMin != nil && pn.LevelMax != nil {
			pRange = []int64{*pn.LevelMin, *pn.LevelMax}
		}
		if hasEN && len(en.Levels) > 0 {
			mn, mx := en.Levels[0], en.Levels[0]
			for _, v := range en.Levels[1:] {
				if v < mn {
					mn = v
				}
				if v > mx {
					mx = v
				}
			}
			eRange = []int64{mn, mx}
		}
		emitNPCLevel(b, nid, qRange, pRange, cl.CreatureDiff, eRange)
		// npc.spawns: questie zone-percent points primary, polestar yard rows fill.
		if val, src := spawnPayload(qn.Spawns, pSpawnNPCs[nid]); val != nil {
			_ = b.addBase("npc_spawn", nid, "points", val, src+" npcs.spawns")
		}
	}

	// 3. Objects
	objIDs := sortedUnionObjects(qObjs, pObjects, eObjects, cl.GameObjects)
	for _, oid := range objIDs {
		qo, hasQ := qObjs[oid]
		po, hasP := pObjects[oid]
		eo, hasE := eObjects[oid]
		co, hasC := cl.GameObjects[oid]

		var name *string
		var nameSrc string
		if hasQ {
			s := rstrip(qo.Name)
			name = &s
			nameSrc = questie.Layer
		} else if hasP && po.Name != nil {
			s := rstrip(*po.Name)
			name = &s
			nameSrc = polestar.Layer
		} else if hasE && eo.Name != nil {
			s := rstrip(*eo.Name)
			name = &s
			nameSrc = eglink.Layer
		} else if hasC {
			s := rstrip(co)
			name = &s
			nameSrc = "client"
		}
		if name != nil {
			_ = b.addBase("object", oid, "name", *name, nameSrc)
			if nameSrc != polestar.Layer && hasP && po.Name != nil && rstrip(*po.Name) != *name {
				_ = b.addConflict("object", oid, "name", nameSrc, polestar.Layer, rstrip(*po.Name))
			}
			if nameSrc != eglink.Layer && hasE && eo.Name != nil && rstrip(*eo.Name) != *name {
				_ = b.addConflict("object", oid, "name", nameSrc, eglink.Layer, rstrip(*eo.Name))
			}
			if nameSrc != "client" && hasC && rstrip(co) != *name {
				_ = b.addConflict("object", oid, "name", nameSrc, "client", rstrip(co))
			}
		}
		if hasP && po.Type != nil {
			_ = b.addBase("object", oid, "type", *po.Type, polestar.Layer)
		} else if hasE && eo.Type != nil {
			_ = b.addBase("object", oid, "type", *eo.Type, eglink.Layer)
		}
		if hasQ && qo.Zone != nil {
			_ = b.addBase("object", oid, "zone", *qo.Zone, questie.Layer)
		}
		pQSet := pObjQuests[oid]
		if hasQ {
			qids := qo.QuestIDs
			if qids == nil {
				qids = []int64{}
			}
			_ = b.addBase("object", oid, "quest_ids", qids, questie.Layer)
			if hasP {
				qSet := intSliceToSet(qids)
				if !equalIntSets(qSet, pQSet) && (len(qSet) > 0 || len(pQSet) > 0) {
					keys := sortedSetKeys(pQSet)
					if keys == nil {
						keys = []int64{}
					}
					_ = b.addBase("object", oid, "quest_links", sortedSetKeys(qSet), questie.Layer)
					_ = b.addConflict("object", oid, "quest_links", questie.Layer, polestar.Layer, keys)
				}
			}
		} else if len(pQSet) > 0 {
			_ = b.addBase("object", oid, "quest_ids", sortedSetKeys(pQSet), polestar.Layer)
		}
		// object.spawns: questie zone-percent points primary, polestar yard rows fill.
		if val, src := spawnPayload(qo.Spawns, pSpawnObjects[oid]); val != nil {
			_ = b.addBase("object_spawn", oid, "points", val, src+" objects.spawns")
		}
	}

	// 4. Items
	itemIDs := sortedUnionItems(cl.ItemSparse, cl.ItemIcons, qItems, pItems)
	for _, iid := range itemIDs {
		sp, hasSp := cl.ItemSparse[iid]
		icon, hasIcon := cl.ItemIcons[iid]
		qi, hasQ := qItems[iid]
		pi, hasP := pItems[iid]

		var name *string
		var nameSrc string
		if hasSp && sp.DisplayLang != nil {
			s := rstrip(*sp.DisplayLang)
			name = &s
			nameSrc = "client"
		} else if hasQ {
			s := rstrip(qi.Name)
			name = &s
			nameSrc = questie.Layer
		} else if hasP && pi.Name != nil {
			s := rstrip(*pi.Name)
			name = &s
			nameSrc = polestar.Layer
		}
		if name != nil {
			_ = b.addBase("item", iid, "name", *name, nameSrc)
			if nameSrc != questie.Layer && hasQ && rstrip(qi.Name) != *name {
				_ = b.addConflict("item", iid, "name", nameSrc, questie.Layer, rstrip(qi.Name))
			}
			if nameSrc != polestar.Layer && hasP && pi.Name != nil && rstrip(*pi.Name) != *name {
				_ = b.addConflict("item", iid, "name", nameSrc, polestar.Layer, rstrip(*pi.Name))
			}
		}
		if hasSp {
			if sp.OverallQualityID != nil {
				_ = b.addBase("item", iid, "quality", *sp.OverallQualityID, "client")
			}
			if sp.ItemLevel != nil {
				_ = b.addBase("item", iid, "item_level", *sp.ItemLevel, "client")
			}
			if sp.RequiredLevel != nil {
				_ = b.addBase("item", iid, "required_level", *sp.RequiredLevel, "client")
			}
			if sp.InventoryType != nil {
				_ = b.addBase("item", iid, "inventory_type", *sp.InventoryType, "client")
			}
			if sp.SellPrice != nil {
				_ = b.addBase("item", iid, "sell_price", *sp.SellPrice, "client")
			}
			if sp.BuyPrice != nil {
				_ = b.addBase("item", iid, "buy_price", *sp.BuyPrice, "client")
			}
		}
		if val, ok := cl.ItemAllowableClass[iid]; ok {
			_ = b.addBase("item", iid, "allowable_class", val, "client:ItemSparse.AllowableClass")
		}
		if hasIcon {
			_ = b.addBase("item", iid, "icon_id", icon, "client")
		}
		// Ask-support client fields live in kind item_detail so the display item
		// record keeps its authored field set.
		if hasSp && sp.DescriptionLang != nil {
			_ = b.addBase("item_detail", iid, "description", *sp.DescriptionLang, "client:ItemSparse.Description_lang")
		}
		if hasSp {
			if cls, ok := cl.ItemClass[iid]; ok {
				_ = b.addBase("item_detail", iid, "class_id", cls[0], "client:Item.ClassID")
				_ = b.addBase("item_detail", iid, "subclass_id", cls[1], "client:Item.SubclassID")
			}
		}
	}

	// 5. item_source conflicts (world:polestar vs world:eglink)
	if err := addItemSourceConflicts(b, pData.ItemSources, eData.LootSources); err != nil {
		return nil, err
	}

	// 6. zone level_range (unified zone + zone_level writer, rules v1.5)
	if err := addZoneLevelConflicts(b, cl, cData, questZoneMap, qNPCs, pNPCs, eNPCs, foreverAnchors); err != nil {
		return nil, err
	}

	// 6b. Ask-support layers: full item-source rollup, trainer services, taxi
	// geometry and the community rare annotation status.
	if err := addItemSourceRollup(b, pData.ItemSources, eData.LootSources); err != nil {
		return nil, err
	}
	if err := addTrainerServices(b, eData.Trainers, ffTrainers); err != nil {
		return nil, err
	}
	if err := addTaxiGraph(b, cl); err != nil {
		return nil, err
	}
	if err := addRareStatus(b, npcIDs, rareSrc); err != nil {
		return nil, err
	}
	if _, err := addForeverFraddonsFills(b, ffFills); err != nil {
		return nil, err
	}
	if _, err := addForeverFraddonsRecipes(b, ffRecipes); err != nil {
		return nil, err
	}
	// Additive npc.service_flags (server npcflag-derived service flags) joined
	// to the npc entities synthesized in step 2 above.
	if _, err := addForeverFraddonsServices(b, ffServices); err != nil {
		return nil, err
	}
	// Additive npc.limited_stock (server npc_vendor base stock capacity and
	// base restock interval) joined to held npc/item entities.
	if _, err := addForeverFraddonsVlim(b, ffVlim); err != nil {
		return nil, err
	}
	// Additive quest.object_givers (qg 'o' object-starter refs) joined to held
	// quest/object entities; 'c' NPC refs are counted and ignored.
	if _, err := addForeverFraddonsObjectGivers(b, ffQG); err != nil {
		return nil, err
	}
	// Additive quest.ffdb_giver_npcs / quest.ffdb_finisher_npcs (qg/qe 'c'
	// NPC refs) joined to held quest/npc entities, subtracting NPC links
	// already held in quest.givers / quest.finishers; 'o' refs are counted
	// and ignored here.
	if _, _, err := addForeverFraddonsQuestNPCFill(b, ffQuestNPCFill); err != nil {
		return nil, err
	}
	// Additive skill_line.rank_trainers (profession-rank trainer lists) gated on
	// client SkillLine names and held npc entities.
	if _, err := addForeverFraddonsPrank(b, ffPrank, ffSkillLineNames); err != nil {
		return nil, err
	}

	// 7. Additive registered kind synthesizers (D7)
	if len(extraKinds) > 0 {
		sctx := &SynthContext{
			Client:   cl,
			Questie:  qData,
			Polestar: pData,
			EGLink:   eData,
			CJBEr:    cData,
			Builder:  b,
		}
		for _, ek := range extraKinds {
			if err := ek.fn(sctx); err != nil {
				return nil, fmt.Errorf("kind %s: %w", ek.name, err)
			}
		}
	}

	// 7b. Recipe-book teaching links (item.recipe_teaches) run after every
	// registered kind synthesizer so both held `item` and held `spell` entities
	// exist for the entity-existence join gates.
	if _, err := addForeverFraddonsRecipeTeaches(b, ffRecipeTeaches, ffClientTeachPairs); err != nil {
		return nil, err
	}

	// Item-taught availability gate (rules v1.6): runs after every kind
	// synthesizer so item_source / vendor / quest item_rewards evidence and the
	// client ItemClass map are all available.
	var ferr error
	b.stmts, ferr = filterItemLearnSources(b.stmts, cl)
	if ferr != nil {
		return nil, ferr
	}

	stats, err := oracle2.LoadStatements(ctx, pool, b.stmts, b.quals, targetBuild)
	if err != nil {
		return nil, err
	}
	rh, err := oracle2.ComputeReproHash(ctx, pool)
	if err != nil {
		return nil, err
	}
	return &BuildReport{
		RulesVersion: RulesVersion,
		TargetBuild:  targetBuild,
		Stats:        stats,
		ReproHash:    rh,
	}, nil
}

// --- helpers ---

type typedLink struct {
	ID   int64  `json:"id"`
	Kind string `json:"kind"`
}

func extractQuestieLinks(v any, includeItem bool) []typedLink {
	if v == nil {
		return nil
	}
	var out []typedLink
	kinds := []string{"npc", "object"}
	if includeItem {
		kinds = append(kinds, "item")
	}
	getSlot := func(idx int) any {
		switch container := v.(type) {
		case []any:
			if idx < len(container) {
				return container[idx]
			}
		case map[string]any:
			return container[strconv.Itoa(idx+1)]
		}
		return nil
	}
	for idx, k := range kinds {
		sub, ok := getSlot(idx).([]any)
		if !ok {
			continue
		}
		for _, item := range sub {
			switch n := item.(type) {
			case int64:
				if n > 0 {
					out = append(out, typedLink{Kind: k, ID: n})
				}
			case float64:
				if int64(n) > 0 {
					out = append(out, typedLink{Kind: k, ID: int64(n)})
				}
			}
		}
	}
	return sortUniqueLinks(out)
}

func sortUniqueLinks(in []typedLink) []typedLink {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[typedLink]bool, len(in))
	var out []typedLink
	for _, l := range in {
		if !seen[l] {
			seen[l] = true
			out = append(out, l)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func npcOnlySet(links []typedLink) map[int64]bool {
	m := make(map[int64]bool)
	for _, l := range links {
		if l.Kind == "npc" {
			m[l.ID] = true
		}
	}
	return m
}

func intSliceToSet(s []int64) map[int64]bool {
	m := make(map[int64]bool, len(s))
	for _, x := range s {
		m[x] = true
	}
	return m
}

func equalIntSets(a, b map[int64]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

func sortedSetKeys(m map[int64]bool) []int64 {
	out := make([]int64, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func sortedMapKeys[V any](m map[int64]V) []int64 {
	out := make([]int64, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

type objOut struct {
	Count  *int64 `json:"count"`
	Kind   string `json:"kind"`
	N      int64  `json:"n"`
	Target *int64 `json:"target"`
}

func equalObjTargetCounts(a, b []objOut) bool {
	type tc struct {
		hasT bool
		t    int64
		hasC bool
		c    int64
	}
	makeMap := func(arr []objOut) map[tc]int {
		m := make(map[tc]int, len(arr))
		for _, x := range arr {
			var k tc
			if x.Target != nil {
				k.hasT = true
				k.t = *x.Target
			}
			if x.Count != nil {
				k.hasC = true
				k.c = *x.Count
			}
			m[k]++
		}
		return m
	}
	ma := makeMap(a)
	mb := makeMap(b)
	if len(ma) != len(mb) {
		return false
	}
	for k, v := range ma {
		if mb[k] != v {
			return false
		}
	}
	return true
}

func sortedObjTargetPairs(arr []objOut) [][]any {
	type pair struct {
		hasT bool
		t    int64
		c    int64
	}
	ps := make([]pair, len(arr))
	for i, x := range arr {
		if x.Target != nil {
			ps[i].hasT = true
			ps[i].t = *x.Target
		}
		if x.Count != nil {
			ps[i].c = *x.Count
		}
	}
	sort.Slice(ps, func(i, j int) bool {
		if ps[i].hasT != ps[j].hasT {
			return !ps[i].hasT
		}
		if ps[i].t != ps[j].t {
			return ps[i].t < ps[j].t
		}
		return ps[i].c < ps[j].c
	})
	out := make([][]any, len(ps))
	for i, p := range ps {
		var tVal any
		if p.hasT {
			tVal = p.t
		}
		out[i] = []any{tVal, p.c}
	}
	return out
}

func parseQRepMap(v any) map[int64]float64 {
	m := make(map[int64]float64)
	arr, ok := v.([]any)
	if !ok {
		return m
	}
	for _, pairAny := range arr {
		pair, ok := pairAny.([]any)
		if !ok || len(pair) < 2 {
			continue
		}
		fid, ok1 := toInt64(pair[0])
		amt, ok2 := toFloat64(pair[1])
		if ok1 && ok2 {
			m[fid] = amt
		}
	}
	return m
}

func equalRepMaps(q map[int64]float64, p map[int64]int64) bool {
	if len(q) != len(p) {
		return false
	}
	for k, v := range q {
		pv, ok := p[k]
		if !ok || float64(pv) != v {
			return false
		}
	}
	return true
}

func toInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case float64:
		return int64(x), true
	default:
		return 0, false
	}
}

func toFloat64(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int64:
		return float64(x), true
	default:
		return 0, false
	}
}

func parseLevelRange(s string) (int64, int64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, 0, false
	}
	if idx := strings.IndexByte(s, '-'); idx > 0 {
		a, err1 := strconv.ParseInt(s[:idx], 10, 64)
		b, err2 := strconv.ParseInt(s[idx+1:], 10, 64)
		if err1 != nil || err2 != nil {
			return a, b, false
		}
		// Reject inverted ranges (a > b) instead of swapping them: Questie
		// NPC 89 ("Infernal") carries the source typo '51-50', while Polestar
		// has the clean [51,60]. Swapping would invent [50,51]; rejecting lets
		// chooseNPCLevel fall through to the Polestar range. Equal bounds
		// (a == b) remain a valid single-point range.
		if a > b {
			return 0, 0, false
		}
		return a, b, true
	}
	a, err := strconv.ParseInt(s, 10, 64)
	return a, a, err == nil
}

func sortedUnionKeys(q map[int64]questie.QuestRow, p map[int64]polestar.QuestRow, e map[int64]eglink.QuestRow) []int64 {
	set := make(map[int64]bool)
	for k := range q {
		set[k] = true
	}
	for k := range p {
		set[k] = true
	}
	for k := range e {
		set[k] = true
	}
	return sortedSetKeys(set)
}

func sortedUnionNPCs(q map[int64]questie.NPCRow, p map[int64]polestar.NPCRow, ec map[int64]eglink.CreatureRow, en map[int64]eglink.NPCRow, c map[int64]string) []int64 {
	set := make(map[int64]bool)
	for k := range q {
		set[k] = true
	}
	for k := range p {
		set[k] = true
	}
	for k := range ec {
		set[k] = true
	}
	for k := range en {
		set[k] = true
	}
	for k := range c {
		set[k] = true
	}
	return sortedSetKeys(set)
}

func sortedUnionObjects(q map[int64]questie.ObjectRow, p map[int64]polestar.ObjectRow, e map[int64]eglink.ObjectRow, c map[int64]string) []int64 {
	set := make(map[int64]bool)
	for k := range q {
		set[k] = true
	}
	for k := range p {
		set[k] = true
	}
	for k := range e {
		set[k] = true
	}
	for k := range c {
		set[k] = true
	}
	return sortedSetKeys(set)
}

func sortedUnionItems(sp map[int64]client.ItemSparseRow, icons map[int64]int64, q map[int64]questie.ItemRow, p map[int64]polestar.ItemRow) []int64 {
	set := make(map[int64]bool)
	for k := range sp {
		set[k] = true
	}
	for k := range icons {
		set[k] = true
	}
	for k := range q {
		set[k] = true
	}
	for k := range p {
		set[k] = true
	}
	return sortedSetKeys(set)
}

type pyFloat float64

func (f pyFloat) MarshalJSON() ([]byte, error) {
	v := float64(f)
	if v == math.Trunc(v) && !math.IsInf(v, 0) && !math.IsNaN(v) {
		return []byte(fmt.Sprintf("%.1f", v)), nil
	}
	return json.Marshal(v)
}

func addItemSourceConflicts(b *builder, pSources []polestar.ItemSourceRow, eLoot []eglink.LootSourceRow) error {
	type key struct {
		item int64
		kind string
		sid  int64
	}
	pMap := make(map[key]*float64)
	for _, ps := range pSources {
		k := key{item: ps.Item, kind: ps.Kind, sid: ps.ID}
		if ps.Chance != nil {
			pMap[k] = ps.Chance
		}
	}

	type egEntry struct {
		SourceKey string  `json:"source_key"`
		SourceID  int64   `json:"source_id"`
		Kind      string  `json:"source_kind"`
		Windows   int64   `json:"windows"`
		Chance    float64 `json:"chance"`
	}
	eMap := make(map[key][]egEntry)
	for _, ls := range eLoot {
		for itemIDStr, li := range ls.Items {
			iid, err := strconv.ParseInt(itemIDStr, 10, 64)
			if err != nil {
				continue
			}
			ch := math.Round(li.Chance*100*1e6) / 1e6
			k := key{item: iid, kind: ls.Kind, sid: ls.SourceID}
			eMap[k] = append(eMap[k], egEntry{
				SourceKey: ls.SourceKey,
				SourceID:  ls.SourceID,
				Kind:      ls.Kind,
				Windows:   ls.Windows,
				Chance:    ch,
			})
		}
	}

	var keys []key
	for k := range pMap {
		if _, ok := eMap[k]; ok {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].item != keys[j].item {
			return keys[i].item < keys[j].item
		}
		if keys[i].kind != keys[j].kind {
			return keys[i].kind < keys[j].kind
		}
		return keys[i].sid < keys[j].sid
	})

	baseSeen := make(map[int64]bool)
	for _, k := range keys {
		pCh := *pMap[k]
		entries := eMap[k]
		sort.Slice(entries, func(i, j int) bool {
			if entries[i].Windows != entries[j].Windows {
				return entries[i].Windows > entries[j].Windows
			}
			return entries[i].SourceKey < entries[j].SourceKey
		})
		eCh := entries[0].Chance
		var sumWindows int64
		for _, e := range entries {
			sumWindows += e.Windows
		}
		if math.Abs(pCh-eCh) > 1e-6 {
			payload := map[string]any{
				"chance":      pyFloat(eCh),
				"source_id":   k.sid,
				"source_kind": k.kind,
				"windows":     sumWindows,
			}
			if err := b.addConflict("item_source", k.item, "chance", polestar.Layer, eglink.Layer, payload); err != nil {
				return err
			}
			// The winning (polestar) chance statement is the rank-data base
			// row for the same entity; emit it once per item (first source).
			if !baseSeen[k.item] {
				baseSeen[k.item] = true
				chosen := map[string]any{
					"chance":      pyFloat(pCh),
					"source_id":   k.sid,
					"source_kind": k.kind,
				}
				if err := b.addBase("item_source", k.item, "chance", chosen, polestar.Layer); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func addZoneLevelConflicts(b *builder, cl *client.Data, cData *cjber.Data, questZoneMap map[int64][]int64, qNPCs map[int64]questie.NPCRow, pNPCs map[int64]polestar.NPCRow, eNPCs map[int64]eglink.NPCRow, foreverMaps ...map[int64]foreverAnchor) error {
	// Build AreaTable children map
	children := make(map[int64][]int64)
	for id, parent := range cl.AreaParents {
		children[parent] = append(children[parent], id)
	}
	subtree := func(root int64) []int64 {
		var out []int64
		seen := map[int64]bool{root: true}
		q := []int64{root}
		for len(q) > 0 {
			cur := q[0]
			q = q[1:]
			out = append(out, cur)
			for _, ch := range children[cur] {
				if !seen[ch] {
					seen[ch] = true
					q = append(q, ch)
				}
			}
		}
		return out
	}

	// Synthesized NPC levels by zone (Q -> P -> client CreatureDifficulty -> EG npcs.levels)
	npcZoneMins := make(map[int64][]int64)
	npcZoneMaxs := make(map[int64][]int64)
	for nid, qn := range qNPCs {
		if qn.Zone == nil || *qn.Zone <= 0 {
			continue
		}
		var mn, mx int64
		var ok bool
		if qn.Level != "" {
			mn, mx, ok = parseLevelRange(qn.Level)
		}
		if !ok {
			if pn, hasP := pNPCs[nid]; hasP && pn.LevelMin != nil && pn.LevelMax != nil {
				mn, mx, ok = *pn.LevelMin, *pn.LevelMax, true
			}
		}
		if !ok {
			if cd, hasCD := cl.CreatureDiff[nid]; hasCD {
				mn, mx, ok = cd[0], cd[1], true
			}
		}
		if !ok {
			if en, hasEN := eNPCs[nid]; hasEN && len(en.Levels) > 0 {
				mn, mx = en.Levels[0], en.Levels[0]
				for _, l := range en.Levels[1:] {
					if l < mn {
						mn = l
					}
					if l > mx {
						mx = l
					}
				}
				ok = true
			}
		}
		if ok && mn > 0 && mx > 0 {
			npcZoneMins[*qn.Zone] = append(npcZoneMins[*qn.Zone], mn)
			npcZoneMaxs[*qn.Zone] = append(npcZoneMaxs[*qn.Zone], mx)
		}
	}

	// Map cjber anchors ui_map_id -> AreaID
	type anchor struct {
		minL, maxL int64
		layer      string
	}
	anchors := make(map[int64]anchor)
	for _, zl := range cData.ZoneLevels {
		if aid, ok := cl.UIMapToArea[zl.UIMapID]; ok {
			lyr := "anchor_client"
			if zl.Attribution == "wiki_fact" {
				lyr = "anchor_wiki"
			}
			anchors[aid] = anchor{minL: zl.MinLevel, maxL: zl.MaxLevel, layer: lyr}
		}
	}

	foreverAnchors := make(map[int64]foreverAnchor)
	if len(foreverMaps) > 0 && foreverMaps[0] != nil {
		for aid, fa := range foreverMaps[0] {
			foreverAnchors[aid] = fa
		}
	}

	allAreas := make(map[int64]bool, len(cl.AreaIDs)+len(anchors)+len(foreverAnchors))
	for aid := range cl.AreaIDs {
		allAreas[aid] = true
	}
	for aid := range anchors {
		allAreas[aid] = true
	}
	for aid := range foreverAnchors {
		allAreas[aid] = true
	}

	type cand struct {
		layer   string
		minL    int64
		maxL    int64
		n       int
		tier1   bool
		tieRank int // higher = preferred: expl(3) > quest(2) > npc(1)
	}

	for _, aid := range sortedSetKeys(allAreas) {
		sub := subtree(aid)
		var explVals, qVals, nMins, nMaxs []int64
		for _, sa := range sub {
			if el, ok := cl.AreaExplLvl[sa]; ok && el > 0 {
				explVals = append(explVals, el)
			}
			qVals = append(qVals, questZoneMap[sa]...)
			nMins = append(nMins, npcZoneMins[sa]...)
			nMaxs = append(nMaxs, npcZoneMaxs[sa]...)
		}

		var cands []cand
		// v1.5: derived_client_exploration is open-world only (Map.InstanceType == 0).
		// AreaMapInstanceType is populated for every AreaTable row by client.Load
		// (-1 when no Map row); an explicit non-zero value excludes exploration.
		if it, hasIT := cl.AreaMapInstanceType[aid]; !hasIT || it == 0 {
			if len(explVals) >= 3 {
				sort.Slice(explVals, func(i, j int) bool { return explVals[i] < explVals[j] })
				cands = append(cands, cand{"derived_client_exploration", percentile(explVals, 0.10), percentile(explVals, 0.90), len(explVals), true, 3})
			} else if len(explVals) > 0 {
				sort.Slice(explVals, func(i, j int) bool { return explVals[i] < explVals[j] })
				cands = append(cands, cand{"derived_client_exploration", explVals[0], explVals[len(explVals)-1], len(explVals), false, 3})
			}
		}
		if len(qVals) >= 5 {
			sort.Slice(qVals, func(i, j int) bool { return qVals[i] < qVals[j] })
			cands = append(cands, cand{"derived_quest_levels", percentile(qVals, 0.15), percentile(qVals, 0.85), len(qVals), true, 2})
		} else if len(qVals) > 0 {
			sort.Slice(qVals, func(i, j int) bool { return qVals[i] < qVals[j] })
			cands = append(cands, cand{"derived_quest_levels", qVals[0], qVals[len(qVals)-1], len(qVals), false, 2})
		}
		if len(nMins) >= 5 {
			sort.Slice(nMins, func(i, j int) bool { return nMins[i] < nMins[j] })
			sort.Slice(nMaxs, func(i, j int) bool { return nMaxs[i] < nMaxs[j] })
			cands = append(cands, cand{"derived_npc_levels", percentile(nMins, 0.20), percentile(nMaxs, 0.80), len(nMins), true, 1})
		} else if len(nMins) > 0 {
			sort.Slice(nMins, func(i, j int) bool { return nMins[i] < nMins[j] })
			sort.Slice(nMaxs, func(i, j int) bool { return nMaxs[i] < nMaxs[j] })
			cands = append(cands, cand{"derived_npc_levels", nMins[0], nMaxs[len(nMaxs)-1], len(nMins), false, 1})
		}

		var chosenMethod string
		var chosenMin, chosenMax int64
		lr := zone.LevelRange{
			SourceBuild:  b.targetBuild,
			RulesVersion: RulesVersion,
		}
		if fa, hasF := foreverAnchors[aid]; hasF {
			chosenMethod = fa.method
			if chosenMethod == "" {
				chosenMethod = "anchor_forever"
			}
			chosenMin, chosenMax = fa.minL, fa.maxL
			lr.Derivation = "reference_fact"
			lr.Label = "forever_reference_anchor"
			lr.Tier = "anchor"
			lr.Formula = "anchor"
			lr.SampleN = 0
			lr.Attribution = fa.attribution
		} else if anc, hasAnc := anchors[aid]; hasAnc {
			chosenMethod = anc.layer
			chosenMin, chosenMax = anc.minL, anc.maxL
			lr.Tier = "anchor"
			lr.Formula = "anchor"
			lr.SampleN = 0
			if anc.layer == "anchor_wiki" {
				lr.Derivation = "wiki_fact"
				lr.Label = "warcraft_wiki_curated"
				lr.Attribution = "Warcraft Wiki CC BY-SA 4.0 (facts only) — https://warcraft.wiki.gg/wiki/Zones_by_level_(original)"
			} else {
				lr.Derivation = "extracted_client"
				lr.Label = "client_derived_exploration_levels"
				lr.Attribution = "AreaTable.ExplorationLevel min/max over subzones (annot:cjber exact_client)"
			}
		} else if len(cands) > 0 {
			best := cands[0]
			for _, c := range cands[1:] {
				if c.tier1 != best.tier1 {
					if c.tier1 {
						best = c
					}
					continue
				}
				if c.tier1 {
					if c.tieRank > best.tieRank {
						best = c
					}
				} else {
					if c.n > best.n || (c.n == best.n && c.tieRank > best.tieRank) {
						best = c
					}
				}
			}
			chosenMethod = best.layer
			chosenMin = best.minL
			chosenMax = best.maxL
			lr.SampleN = int64(best.n)
			if best.tier1 {
				lr.Tier = "tier1"
			} else {
				lr.Tier = "tier2"
			}
			switch best.layer {
			case "derived_client_exploration":
				lr.Derivation = "derived_client_exploration"
				lr.Label = "client_exploration_subtree"
				if best.tier1 {
					lr.Formula = "p10-p90"
				}
			case "derived_quest_levels":
				lr.Derivation = "derived_quest_aggregation"
				lr.Label = "quest_levels_subtree"
				if best.tier1 {
					lr.Formula = "p15-p85"
				}
			case "derived_npc_levels":
				lr.Derivation = "derived_npc_aggregation"
				lr.Label = "npc_levels_subtree"
				if best.tier1 {
					lr.Formula = "p20-p80"
				}
			}
			if lr.Formula == "" {
				lr.Formula = "min-max"
			}
			lr.Attribution = fmt.Sprintf("Derived: %s over zone subtree (oracle rules %s)", best.layer, RulesVersion)
		} else {
			continue
		}
		lr.Min, lr.Max, lr.Method = chosenMin, chosenMax, chosenMethod

		var conflicts []cand
		for _, c := range cands {
			if c.layer == chosenMethod {
				continue
			}
			if c.minL != chosenMin || c.maxL != chosenMax {
				conflicts = append(conflicts, c)
			}
		}
		// Unified single writer (rules v1.5): emit BOTH zone.level_range object
		// and zone_level.level_range compact string from the same chosen values,
		// before the conflict guard so conflict-free areas get both rows too.
		if err := b.addBaseLayer("zone", aid, "level_range", lr,
			"oracle:zone_levels", "oracle:zone_levels."+chosenMethod); err != nil {
			return err
		}
		if err := b.addBaseLayer("zone_level", aid, "level_range",
			fmt.Sprintf("%d-%d", chosenMin, chosenMax), "oracle:zone_levels",
			"oracle:zone_levels."+chosenMethod); err != nil {
			return err
		}
		if len(conflicts) == 0 {
			continue
		}
		for _, c := range conflicts {
			_ = b.addConflict("zone_level", aid, "level_range", chosenMethod, c.layer, fmt.Sprintf("%d-%d", c.minL, c.maxL))
		}
	}
	return nil
}

// prereqOut is the shared JSON element shape of quest.prereq base and conflict values.
type prereqOut struct {
	Breadcrumb bool   `json:"breadcrumb"`
	Mode       string `json:"mode"`
	Quest      int64  `json:"quest"`
}

// emitNPCSubname applies rules v1.5.1 npc.subname precedence: non-blank EG
// creature_details.title (world:eglink) -> non-blank Polestar subname
// (world:polestar). Blank/empty strings are never emitted. When both are
// non-blank and differ after rstrip, the Polestar loser value is recorded on
// the conflict ledger with layer=world:polestar and conflict_with_layer=
// world:eglink (same convention as npc.name conflicts).
func emitNPCSubname(b *builder, nid int64, ec eglink.CreatureRow, hasEC bool, pn polestar.NPCRow, hasP bool) {
	egOK := hasEC && ec.Title != nil && strings.TrimSpace(*ec.Title) != ""
	pOK := hasP && pn.Subname != nil && strings.TrimSpace(*pn.Subname) != ""
	if egOK {
		_ = b.addBase("npc", nid, "subname", rstrip(*ec.Title), eglink.Layer)
		if pOK && rstrip(*ec.Title) != rstrip(*pn.Subname) {
			_ = b.addConflict("npc", nid, "subname", eglink.Layer, polestar.Layer, rstrip(*pn.Subname))
		}
		return
	}
	if pOK {
		_ = b.addBase("npc", nid, "subname", rstrip(*pn.Subname), polestar.Layer)
	}
}

// indexQuestiePreQuests collects Questie pre_quest_single and pre_quest_group
// edges per quest from already-loaded QuestRelations (breadcrumb and other
// relation kinds excluded). Non-positive related IDs (id <= 0, e.g. the
// -4962/-4963 encoding artifacts found by fry t_791e441b) are excluded.
// Edges are deduped by quest ID preferring pre_quest_single when an ID appears
// in both kinds, and sorted by quest ID ascending. Mode carries the exact
// Questie relation kind string (never Polestar's guessed "any"/"all").
func indexQuestiePreQuests(rels []questie.QuestRelation) map[int64][]prereqOut {
	byQuest := make(map[int64]map[int64]prereqOut)
	for _, rel := range rels {
		if rel.Relation != "pre_quest_single" && rel.Relation != "pre_quest_group" {
			continue
		}
		if rel.Related <= 0 {
			continue
		}
		if byQuest[rel.QuestID] == nil {
			byQuest[rel.QuestID] = make(map[int64]prereqOut)
		}
		m := byQuest[rel.QuestID]
		existing, ok := m[rel.Related]
		if !ok || (rel.Relation == "pre_quest_single" && existing.Mode != "pre_quest_single") {
			m[rel.Related] = prereqOut{Breadcrumb: false, Mode: rel.Relation, Quest: rel.Related}
		}
	}
	out := make(map[int64][]prereqOut, len(byQuest))
	for qid, m := range byQuest {
		arr := make([]prereqOut, 0, len(m))
		for _, e := range m {
			arr = append(arr, e)
		}
		sort.Slice(arr, func(i, j int) bool { return arr[i].Quest < arr[j].Quest })
		out[qid] = arr
	}
	return out
}

// emitQuestPrereq emits the unchanged Polestar-only prereq base winner and, when
// Questie's positive pre-quest ID set differs from Polestar's prereq ID set,
// logs the Questie set as a conflict-ledger row (never base or fill). Mode and
// breadcrumb flag differences alone do not trigger a conflict.
func emitQuestPrereq(b *builder, qid int64, prs []polestar.QuestPrereqRow, qEdges []prereqOut) {
	if len(prs) == 0 {
		return
	}
	sorted := append([]polestar.QuestPrereqRow(nil), prs...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Pre < sorted[j].Pre })
	arr := make([]prereqOut, len(sorted))
	pSet := make(map[int64]bool, len(sorted))
	for i, pr := range sorted {
		bc := false
		if pr.Breadcrumb != nil {
			bc = *pr.Breadcrumb
		}
		arr[i] = prereqOut{Breadcrumb: bc, Mode: pr.Mode, Quest: pr.Pre}
		pSet[pr.Pre] = true
	}
	_ = b.addBase("quest", qid, "prereq", arr, polestar.Layer)

	qSet := make(map[int64]bool, len(qEdges))
	for _, e := range qEdges {
		if e.Quest > 0 {
			qSet[e.Quest] = true
		}
	}
	same := len(pSet) == len(qSet)
	if same {
		for id := range pSet {
			if !qSet[id] {
				same = false
				break
			}
		}
	}
	// Q-empty positive pre-ID set is absent/missing, not a conflict.
	if len(prs) > 0 && len(qSet) > 0 && !same {
		qVal := make([]prereqOut, len(qEdges))
		copy(qVal, qEdges)
		_ = b.addConflict("quest", qid, "prereq", polestar.Layer, questie.Layer, qVal)
	}
}

// emitQuestLevel applies rules v1.5 quest.level precedence E (>0) -> Q -> P and
// emits symmetric typed numeric conflicts against every other present layer.
// Pool evidence (LEVEL-POOL-VALIDATION-2026-12-26.md): E->Q->P 13/13 vs Q->P->E
// 3/13 (E->P->Q 10/13); E<=0 treated as absent sentinel (quest 91736 E=0 vs ??).
// Returns the chosen winner level pointer (or nil when no layer supplies one).
func emitQuestLevel(b *builder, qid int64, hasQ bool, qq questie.QuestRow, hasP bool, pq polestar.QuestRow, hasE bool, eq eglink.QuestRow) (*int64, error) {
	type cand struct {
		layer string
		lvl   *int64
	}
	cands := make([]cand, 0, 3)
	if hasE && eq.Level != nil && *eq.Level > 0 {
		cands = append(cands, cand{eglink.Layer, eq.Level})
	}
	if hasQ && qq.Level != nil {
		cands = append(cands, cand{questie.Layer, qq.Level})
	}
	if hasP && pq.Level != nil {
		cands = append(cands, cand{polestar.Layer, pq.Level})
	}
	if len(cands) == 0 {
		return nil, nil
	}
	winner := cands[0]
	if err := b.addBase("quest", qid, "level", *winner.lvl, winner.layer); err != nil {
		return nil, err
	}
	for _, c := range cands[1:] {
		if *c.lvl != *winner.lvl {
			if err := b.addConflict("quest", qid, "level", winner.layer, c.layer, *c.lvl); err != nil {
				return nil, err
			}
		}
	}
	return winner.lvl, nil
}

// emitNPCLevel writes the npc.level winner from chooseNPCLevel plus symmetric
// Q-vs-P conflict rows regardless of whether Q or P won. Evidence: 4/8 vs 2/8
// on the 8-sample purposive NPC pool (8/360 samples; modest sample caveat).
func emitNPCLevel(b *builder, nid int64, qRange, pRange []int64, cdiff map[int64][2]int64, eRange []int64) {
	lvl, lvlSrc := chooseNPCLevel(qRange, pRange, cdiff, nid, eRange)
	if lvl == nil {
		return
	}
	_ = b.addBase("npc", nid, "level", lvl, lvlSrc)
	if len(qRange) == 2 && len(pRange) == 2 && (qRange[0] != pRange[0] || qRange[1] != pRange[1]) {
		switch lvlSrc {
		case questie.Layer:
			_ = b.addConflict("npc", nid, "level", questie.Layer, polestar.Layer, pRange)
		case polestar.Layer:
			_ = b.addConflict("npc", nid, "level", polestar.Layer, questie.Layer, qRange)
		}
	}
}

type foreverAnchor struct {
	minL        int64
	maxL        int64
	method      string
	attribution string
}

type zoneAnchorsJSON struct {
	Anchors []struct {
		AreaID      int64  `json:"area_id"`
		Min         int64  `json:"min"`
		Max         int64  `json:"max"`
		SourceURL   string `json:"source_url"`
		Attribution string `json:"attribution"`
	} `json:"anchors"`
}

// loadForeverZoneAnchors loads the Forever reference anchor JSON. A missing file
// yields an empty map (keeps CI/hermetic callers independent); malformed JSON or
// non-positive/invalid bounds return a loud error.
func loadForeverZoneAnchors(path string) (map[int64]foreverAnchor, error) {
	out := make(map[int64]foreverAnchor)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return nil, err
	}
	var f zoneAnchorsJSON
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("parse zone anchors %s: %w", path, err)
	}
	for _, a := range f.Anchors {
		if a.AreaID <= 0 || a.Min <= 0 || a.Max < a.Min {
			return nil, fmt.Errorf("invalid zone anchor area_id=%d min=%d max=%d in %s", a.AreaID, a.Min, a.Max, path)
		}
		out[a.AreaID] = foreverAnchor{
			minL:        a.Min,
			maxL:        a.Max,
			method:      "anchor_forever",
			attribution: a.Attribution + " — " + a.SourceURL,
		}
	}
	return out, nil
}

func percentile(sorted []int64, p float64) int64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n == 1 {
		return sorted[0]
	}
	pos := p * float64(n-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	val := float64(sorted[lo]) + (pos-float64(lo))*float64(sorted[hi]-sorted[lo])
	return int64(math.Floor(val + 0.5))
}

// Keep json import used
var _ = json.Marshal
