// Package questie imports QuestieDB Forever Lua tables and static correction layers
// (world:questie) using gopher-lua in a restricted stdlib VM.
package questie

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pipeline"
	"github.com/jackc/pgx/v5/pgxpool"
	lua "github.com/yuin/gopher-lua"
)

const (
	DefaultSourceDir = "/home/ian/notthott-external/questiedb"
	Layer            = "world:questie"
	TargetBuild      = "1.60.1.69893"
)

type correctionLayer struct {
	relPath      string
	funcName     string
	entityTable  string
	noOverwrites bool
}

var correctionLayers = []correctionLayer{
	{"Forever/legacy/classicQuestReputationFixes.lua", "Load", "quests", false},
	{"Forever/legacy/itemStartFixes.lua", "LoadAutomaticQuestStarts", "items", true},
	{"Forever/legacy/classicQuestFixes.lua", "Load", "quests", false},
	{"Forever/legacy/classicNPCFixes.lua", "Load", "npcs", false},
	{"Forever/legacy/classicItemFixes.lua", "Load", "items", false},
	{"Forever/legacy/classicObjectFixes.lua", "Load", "objects", false},
	{"Forever/generated/foreverBaseNpc.lua", "Load", "npcs", false},
	{"Forever/generated/foreverBaseObject.lua", "Load", "objects", false},
	{"Forever/generated/foreverBaseQuest.lua", "Load", "quests", false},
	{"Forever/generated/foreverBaseItem.lua", "Load", "items", false},
	{"Forever/traces/foreverQuestTraces.lua", "Load", "quests", false},
	{"Forever/traces/foreverNpcTraces.lua", "Load", "npcs", false},
	{"Forever/traces/foreverItemTraces.lua", "Load", "items", false},
	{"Forever/traces/foreverObjectTraces.lua", "Load", "objects", false},
	{"Forever/traces/foreverQuestRelationTraces.lua", "Load", "quests", false},
	{"Forever/foreverQuestFixes.lua", "Load", "quests", false},
	{"Forever/foreverNPCFixes.lua", "Load", "npcs", false},
	{"Forever/foreverObjectFixes.lua", "Load", "objects", false},
	{"Forever/foreverItemFixes.lua", "Load", "items", false},
}

var enumFiles = []string{
	"zones.lua",
	"factions.lua",
	"professions.lua",
	"quests.lua",
	"items.lua",
	"icons.lua",
	"phases.lua",
	"npcs.lua",
	"waypoints.lua",
	"expansions.lua",
}

// Options configures a QuestieDB import run.
type Options struct {
	SourceDir    string
	SourceCommit string
	RetrievedAt  string
}

// QuestRow holds synthesized Questie quest fields after corrections.
type QuestRow struct {
	ID               int64
	Title            string
	Level            *int64
	Zone             *int64
	ObjectiveText    *string
	Description      *string
	Starts           any // [npcs, objects, items]
	Ends             any // [npcs, objects]
	GiverNPCs        []int64
	FinisherNPCs     []int64
	ReputationReward any // [[faction, amount], ...]
}

// NPCRow holds synthesized Questie NPC fields after corrections.
type NPCRow struct {
	ID     int64
	Name   string
	Zone   *int64
	Spawns map[string][][]float64
	Level  string
}

// ObjectRow holds synthesized Questie object fields after corrections.
type ObjectRow struct {
	ID       int64
	Name     string
	Zone     *int64
	Spawns   map[string][][]float64
	QuestIDs []int64
}

// ItemRow holds synthesized Questie item fields after corrections.
type ItemRow struct {
	ID           int64
	Name         string
	QuestRewards []int64
}

// QuestRelation is one oriented quest edge (quest_id, relation_type, related_quest_id).
type QuestRelation struct {
	QuestID  int64
	Relation string
	Related  int64
}

// Data holds all parsed QuestieDB tables and provenance.
type Data struct {
	Layer          string
	SourceCommit   string
	TargetBuild    string
	RetrievedAt    string
	Quests         []QuestRow
	QuestRelations []QuestRelation
	NPCs           []NPCRow
	Objects        []ObjectRow
	Items          []ItemRow
}

// quest relation fields mirror toolkit/notthott/world_questie.py (_LIST_RELATIONS,
// _SINGLE_RELATIONS): list-valued fields and single-id fields.
var questListRelationFields = map[string]string{
	"preQuestGroup":  "pre_quest_group",
	"preQuestSingle": "pre_quest_single",
	"childQuests":    "child_quest",
	"inGroupWith":    "in_group_with",
	"exclusiveTo":    "exclusive_to",
	"breadcrumbs":    "breadcrumb",
}

var questSingleRelationFields = map[string]string{
	"nextQuestInChain":        "next_in_chain",
	"parentQuest":             "parent_quest",
	"breadcrumbForQuestId":    "breadcrumb_for",
	"availableUntilCompleted": "available_until_completed",
	"availableStartingWith":   "available_starting_with",
}

// Report summarizes a QuestieDB import.
type Report struct {
	Source             string         `json:"source"`
	SourceCommit       string         `json:"source_commit"`
	TargetBuild        string         `json:"target_build"`
	RetrievedAt        string         `json:"retrieved_at"`
	SourceDir          string         `json:"source_dir"`
	Counts             map[string]int `json:"counts"`
	CorrectionsApplied int            `json:"corrections_applied"`
	StatementsLoaded   int64          `json:"statements_loaded,omitempty"`
}

// ResolveSourceCommit returns override if non-empty, else git HEAD of sourceDir.
func ResolveSourceCommit(sourceDir, override string) (string, error) {
	if override != "" {
		return override, nil
	}
	cmd := exec.Command("git", "-C", sourceDir, "rev-parse", "HEAD")
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git rev-parse HEAD in %s: %w", sourceDir, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// Load evaluates QuestieDB Forever Lua data files and static correction layers using gopher-lua.
func Load(opts Options) (*Data, *Report, error) {
	srcDir := opts.SourceDir
	if srcDir == "" {
		srcDir = DefaultSourceDir
	}
	commit, err := ResolveSourceCommit(srcDir, opts.SourceCommit)
	if err != nil {
		return nil, nil, err
	}
	ret := opts.RetrievedAt
	if ret == "" {
		ret = pipeline.NowUTC()
	}

	L := pipeline.NewRestrictedLuaVM()
	defer L.Close()

	modules := make(map[string]*lua.LTable)
	getOrCreateMod := func(name string) *lua.LTable {
		if m, ok := modules[name]; ok {
			return m
		}
		m := L.NewTable()
		modules[name] = m
		return m
	}

	loader := L.NewTable()
	L.SetField(loader, "ImportModule", L.NewFunction(func(L *lua.LState) int {
		name := L.CheckString(2)
		L.Push(getOrCreateMod(name))
		return 1
	}))
	L.SetField(loader, "CreateModule", L.NewFunction(func(L *lua.LState) int {
		name := L.CheckString(2)
		L.Push(getOrCreateMod(name))
		return 1
	}))
	L.SetGlobal("QuestieLoader", loader)

	// l10n callable table: l10n("foo") -> "foo"
	l10nTbl := getOrCreateMod("l10n")
	l10nMeta := L.NewTable()
	L.SetField(l10nMeta, "__call", L.NewFunction(func(L *lua.LState) int {
		if L.GetTop() >= 2 {
			L.Push(L.Get(2))
		} else {
			L.Push(lua.LString(""))
		}
		return 1
	}))
	L.SetMetatable(l10nTbl, l10nMeta)
	L.SetGlobal("l10n", l10nTbl)

	// Pre-seed QuestieCorrections subtables used at top level by correction files
	qCorr := getOrCreateMod("QuestieCorrections")
	L.SetField(qCorr, "itemObjectiveFirst", L.NewTable())
	L.SetField(qCorr, "killCreditObjectiveFirst", L.NewTable())
	L.SetField(qCorr, "objectObjectiveFirst", L.NewTable())
	L.SetField(qCorr, "creatureObjectiveFirst", L.NewTable())

	// 1. Load the 4 raw Forever DB files (two-phase: file exec -> LoadString(dataStr))
	type dbSpec struct {
		file    string
		keysKey string
		dataKey string
		tblName string
	}
	specs := []dbSpec{
		{"foreverQuestDB.lua", "questKeys", "questData", "quests"},
		{"foreverNpcDB.lua", "npcKeys", "npcData", "npcs"},
		{"foreverObjectDB.lua", "objectKeys", "objectData", "objects"},
		{"foreverItemDB.lua", "itemKeys", "itemData", "items"},
	}

	rawTables := make(map[string]map[int64]map[int64]any, 4)
	entityKeys := make(map[string]map[string]int64, 4)

	questieDB := getOrCreateMod("QuestieDB")

	for _, sp := range specs {
		path := filepath.Join(srcDir, "data", "Forever", sp.file)
		src, err := os.ReadFile(path)
		if err != nil {
			return nil, nil, fmt.Errorf("read %s: %w", path, err)
		}
		if err := L.DoString(string(src)); err != nil {
			return nil, nil, fmt.Errorf("exec %s: %w", sp.file, err)
		}

		// Extract keys map
		keysLV := L.GetField(questieDB, sp.keysKey)
		keysTbl, ok := keysLV.(*lua.LTable)
		if !ok {
			return nil, nil, fmt.Errorf("%s: missing %s", sp.file, sp.keysKey)
		}
		kMap := make(map[string]int64)
		keysTbl.ForEach(func(k, v lua.LValue) {
			if ks, ok := k.(lua.LString); ok {
				if kn, ok := v.(lua.LNumber); ok {
					kMap[string(ks)] = int64(kn)
				}
			}
		})
		entityKeys[sp.tblName] = kMap

		// Add _add (+1000) and _remove (-1000) to the Lua keys table for correction layers
		for name, idx := range kMap {
			L.SetField(keysTbl, name+"_add", lua.LNumber(idx+1000))
			L.SetField(keysTbl, name+"_remove", lua.LNumber(idx-1000))
		}

		// Phase 2: LoadString on QuestieDB.<dataKey>
		dataLV := L.GetField(questieDB, sp.dataKey)
		dataStr, ok := dataLV.(lua.LString)
		if !ok {
			return nil, nil, fmt.Errorf("%s: %s is not a string", sp.file, sp.dataKey)
		}
		fn, err := L.LoadString(string(dataStr))
		if err != nil {
			return nil, nil, fmt.Errorf("compile %s payload: %w", sp.file, err)
		}
		if err := L.CallByParam(lua.P{Fn: fn, NRet: 1, Protect: true}); err != nil {
			return nil, nil, fmt.Errorf("eval %s payload: %w", sp.file, err)
		}
		retTbl, ok := L.Get(-1).(*lua.LTable)
		L.Pop(1)
		if !ok {
			return nil, nil, fmt.Errorf("%s payload did not return a table", sp.file)
		}

		entries := make(map[int64]map[int64]any)
		retTbl.ForEach(func(k, v lua.LValue) {
			kn, ok := k.(lua.LNumber)
			if !ok {
				return
			}
			vt, ok := v.(*lua.LTable)
			if !ok {
				return
			}
			row := make(map[int64]any)
			vt.ForEach(func(fk, fv lua.LValue) {
				if fkn, ok := fk.(lua.LNumber); ok {
					row[int64(fkn)] = pipeline.LuaToGo(fv)
				}
			})
			entries[int64(kn)] = row
		})
		rawTables[sp.tblName] = entries
	}

	// 2. Load enum files from src/corrections/enum/
	libQuestie := L.NewTable()
	enumTbl := L.NewTable()
	L.SetField(libQuestie, "Enum", enumTbl)

	for _, ef := range enumFiles {
		p := filepath.Join(srcDir, "src", "corrections", "enum", ef)
		src, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		fn, err := L.LoadString(string(src))
		if err != nil {
			continue
		}
		L.Push(fn)
		L.Push(lua.LNil)
		L.Push(libQuestie)
		_ = L.PCall(2, 0, nil)
	}

	// Wire enum fields onto ZoneDB / QuestieDB / QuestieProfessions / Questie
	zoneDB := getOrCreateMod("ZoneDB")
	qProf := getOrCreateMod("QuestieProfessions")
	if v := L.GetField(enumTbl, "zoneIDs"); v != lua.LNil {
		L.SetField(zoneDB, "zoneIDs", v)
	}
	if v := L.GetField(enumTbl, "factionIDs"); v != lua.LNil {
		L.SetField(questieDB, "factionIDs", v)
	}
	if v := L.GetField(enumTbl, "sortKeys"); v != lua.LNil {
		L.SetField(questieDB, "sortKeys", v)
	}
	if v := L.GetField(enumTbl, "specialFlags"); v != lua.LNil {
		L.SetField(questieDB, "specialFlags", v)
	}
	if v := L.GetField(enumTbl, "questFlags"); v != lua.LNil {
		L.SetField(questieDB, "questFlags", v)
	}
	if v := L.GetField(enumTbl, "itemClasses"); v != lua.LNil {
		L.SetField(questieDB, "itemClasses", v)
	}
	if v := L.GetField(enumTbl, "npcRanks"); v != lua.LNil {
		L.SetField(questieDB, "npcRanks", v)
	}
	if v := L.GetField(enumTbl, "waypointPresets"); v != lua.LNil {
		L.SetField(questieDB, "waypointPresets", v)
	}
	if v := L.GetField(enumTbl, "phases"); v != lua.LNil {
		L.SetField(getOrCreateMod("Phasing"), "phases", v)
	}
	npcFlags := L.NewTable()
	L.SetField(npcFlags, "NONE", lua.LNumber(0))
	L.SetField(questieDB, "npcFlags", npcFlags)
	if v := L.GetField(enumTbl, "professionKeys"); v != lua.LNil {
		L.SetField(qProf, "professionKeys", v)
	}
	if v := L.GetField(enumTbl, "specializationKeys"); v != lua.LNil {
		L.SetField(qProf, "specializationKeys", v)
	}
	if v := L.GetField(enumTbl, "rankNames"); v != lua.LNil {
		L.SetField(qProf, "rankNames", v)
	}
	if v := L.GetField(enumTbl, "iconTypes"); v != lua.LNil {
		L.SetGlobal("Questie", v)
	}
	// Expansion raceKeys / classKeys / npcFlags: seed Classic first, then overlay Forever
	if byExp, ok := L.GetField(enumTbl, "byExpansion").(*lua.LTable); ok {
		for _, expName := range []string{"Classic", "Forever"} {
			if sub, ok := L.GetField(byExp, expName).(*lua.LTable); ok {
				if rk := L.GetField(sub, "raceKeys"); rk != lua.LNil {
					L.SetField(questieDB, "raceKeys", rk)
				}
				if ck := L.GetField(sub, "classKeys"); ck != lua.LNil {
					L.SetField(questieDB, "classKeys", ck)
				}
				if nf := L.GetField(sub, "npcFlags"); nf != lua.LNil {
					L.SetField(questieDB, "npcFlags", nf)
				}
			}
		}
	}

	// 3. Apply static correction layers in upstream order
	corrApplied := 0
	for _, cl := range correctionLayers {
		p := filepath.Join(srcDir, "src", "corrections", cl.relPath)
		src, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if err := L.DoString(string(src)); err != nil {
			return nil, nil, fmt.Errorf("exec correction %s: %w", cl.relPath, err)
		}
		// Find the module that has cl.funcName
		var modTbl *lua.LTable
		var fnVal lua.LValue = lua.LNil
		for _, m := range modules {
			if f := L.GetField(m, cl.funcName); f != lua.LNil && f.Type() == lua.LTFunction {
				modTbl = m
				fnVal = f
				break
			}
		}
		if fnVal == lua.LNil {
			continue
		}
		L.Push(fnVal)
		L.Push(modTbl)
		if err := L.PCall(1, 1, nil); err != nil {
			return nil, nil, fmt.Errorf("call %s:%s(): %w", cl.relPath, cl.funcName, err)
		}
		patchTbl, ok := L.Get(-1).(*lua.LTable)
		L.Pop(1)
		if !ok {
			continue
		}
		// Clear the method from modTbl so next file with same function name doesn't collide
		L.SetField(modTbl, cl.funcName, lua.LNil)

		targetMap := rawTables[cl.entityTable]
		patchTbl.ForEach(func(idLV, fieldsLV lua.LValue) {
			idNum, ok := idLV.(lua.LNumber)
			if !ok {
				return
			}
			eid := int64(idNum)
			row, exists := targetMap[eid]
			if !exists {
				return
			}
			ft, ok := fieldsLV.(*lua.LTable)
			if !ok {
				return
			}
			ft.ForEach(func(fkLV, fvLV lua.LValue) {
				fkn, ok := fkLV.(lua.LNumber)
				if !ok {
					return
				}
				fk := int64(fkn)
				fv := pipeline.LuaToGo(fvLV)
				if fk >= 1000 {
					baseKey := fk - 1000
					isGrouped := (cl.entityTable == "quests" && (baseKey == entityKeys["quests"]["startedBy"] || baseKey == entityKeys["quests"]["finishedBy"] || baseKey == entityKeys["quests"]["objectives"]))
					row[baseKey] = mergeAdd(row[baseKey], fv, isGrouped)
				} else if fk < 0 {
					baseKey := fk + 1000
					isGrouped := (cl.entityTable == "quests" && (baseKey == entityKeys["quests"]["startedBy"] || baseKey == entityKeys["quests"]["finishedBy"] || baseKey == entityKeys["quests"]["objectives"]))
					row[baseKey] = mergeRemove(row[baseKey], fv, isGrouped)
				} else {
					if cl.noOverwrites {
						if cur, has := row[fk]; has && cur != nil {
							return
						}
					}
					row[fk] = fv
				}
				corrApplied++
			})
		})
	}

	// 4. Materialize typed QuestRow / NPCRow / ObjectRow / ItemRow
	d := &Data{
		Layer:        Layer,
		SourceCommit: commit,
		TargetBuild:  TargetBuild,
		RetrievedAt:  ret,
	}

	qKeys := entityKeys["quests"]
	relSet := make(map[QuestRelation]bool)
	for eid, row := range rawTables["quests"] {
		name, ok := row[qKeys["name"]].(string)
		if !ok {
			continue
		}
		qr := QuestRow{
			ID:               eid,
			Title:            name,
			Starts:           row[qKeys["startedBy"]],
			Ends:             row[qKeys["finishedBy"]],
			ReputationReward: nonEmptyRep(row[qKeys["reputationReward"]]),
		}
		if lvl := int64Ptr(row[qKeys["questLevel"]]); lvl != nil {
			qr.Level = lvl
		} else {
			qr.Level = int64Ptr(row[qKeys["requiredLevel"]])
		}
		qr.Zone = int64Ptr(row[qKeys["zoneOrSort"]])
		switch te := row[qKeys["triggerEnd"]].(type) {
		case []any:
			if len(te) > 0 {
				if s, ok := te[0].(string); ok {
					qr.Description = &s
				}
			}
		case map[string]any:
			if s, ok := te["1"].(string); ok {
				qr.Description = &s
			}
		}
		if ot, ok := row[qKeys["objectivesText"]].([]any); ok && len(ot) > 0 {
			var parts []string
			for _, x := range ot {
				if s, ok := x.(string); ok {
					parts = append(parts, s)
				}
			}
			if len(parts) > 0 {
				joined := strings.Join(parts, "\n")
				qr.ObjectiveText = &joined
			}
		}
		if qr.Description == nil {
			qr.Description = qr.ObjectiveText
		}
		qr.GiverNPCs = firstIntList(qr.Starts)
		qr.FinisherNPCs = firstIntList(qr.Ends)
		d.Quests = append(d.Quests, qr)

		// Oriented quest relations (pre_quest_*, next_in_chain, breadcrumb, ...)
		for fieldName, relType := range questListRelationFields {
			idx, ok := qKeys[fieldName]
			if !ok {
				continue
			}
			for _, rel := range toInt64Slice(row[idx]) {
				relSet[QuestRelation{QuestID: eid, Relation: relType, Related: rel}] = true
			}
		}
		for fieldName, relType := range questSingleRelationFields {
			idx, ok := qKeys[fieldName]
			if !ok {
				continue
			}
			if rel := int64Ptr(row[idx]); rel != nil && *rel > 0 {
				relSet[QuestRelation{QuestID: eid, Relation: relType, Related: *rel}] = true
			}
		}
	}
	sort.Slice(d.Quests, func(i, j int) bool { return d.Quests[i].ID < d.Quests[j].ID })
	for rel := range relSet {
		d.QuestRelations = append(d.QuestRelations, rel)
	}
	sort.Slice(d.QuestRelations, func(i, j int) bool {
		a, b := d.QuestRelations[i], d.QuestRelations[j]
		if a.QuestID != b.QuestID {
			return a.QuestID < b.QuestID
		}
		if a.Relation != b.Relation {
			return a.Relation < b.Relation
		}
		return a.Related < b.Related
	})

	nKeys := entityKeys["npcs"]
	for eid, row := range rawTables["npcs"] {
		name, ok := row[nKeys["name"]].(string)
		if !ok {
			continue
		}
		nr := NPCRow{
			ID:     eid,
			Name:   name,
			Zone:   int64Ptr(row[nKeys["zoneID"]]),
			Spawns: extractSpawns(row[nKeys["spawns"]]),
		}
		minL := int64Ptr(row[nKeys["minLevel"]])
		maxL := int64Ptr(row[nKeys["maxLevel"]])
		if minL != nil && maxL != nil && *minL != *maxL {
			nr.Level = fmt.Sprintf("%d-%d", *minL, *maxL)
		} else if minL != nil {
			nr.Level = fmt.Sprint(*minL)
		}
		d.NPCs = append(d.NPCs, nr)
	}
	sort.Slice(d.NPCs, func(i, j int) bool { return d.NPCs[i].ID < d.NPCs[j].ID })

	oKeys := entityKeys["objects"]
	for eid, row := range rawTables["objects"] {
		name, ok := row[oKeys["name"]].(string)
		if !ok {
			continue
		}
		or := ObjectRow{
			ID:     eid,
			Name:   name,
			Zone:   int64Ptr(row[oKeys["zoneID"]]),
			Spawns: extractSpawns(row[oKeys["spawns"]]),
		}
		qset := make(map[int64]bool)
		for _, id := range toInt64Slice(row[oKeys["questStarts"]]) {
			if id > 0 {
				qset[id] = true
			}
		}
		for _, id := range toInt64Slice(row[oKeys["questEnds"]]) {
			if id > 0 {
				qset[id] = true
			}
		}
		for id := range qset {
			or.QuestIDs = append(or.QuestIDs, id)
		}
		sort.Slice(or.QuestIDs, func(i, j int) bool { return or.QuestIDs[i] < or.QuestIDs[j] })
		d.Objects = append(d.Objects, or)
	}
	sort.Slice(d.Objects, func(i, j int) bool { return d.Objects[i].ID < d.Objects[j].ID })

	iKeys := entityKeys["items"]
	for eid, row := range rawTables["items"] {
		name, ok := row[iKeys["name"]].(string)
		if !ok {
			continue
		}
		ir := ItemRow{
			ID:           eid,
			Name:         name,
			QuestRewards: toInt64Slice(row[iKeys["questRewards"]]),
		}
		d.Items = append(d.Items, ir)
	}
	sort.Slice(d.Items, func(i, j int) bool { return d.Items[i].ID < d.Items[j].ID })

	rep := &Report{
		Source:             Layer,
		SourceCommit:       commit,
		TargetBuild:        TargetBuild,
		RetrievedAt:        ret,
		SourceDir:          srcDir,
		CorrectionsApplied: corrApplied,
		Counts: map[string]int{
			"quests":  len(d.Quests),
			"npcs":    len(d.NPCs),
			"objects": len(d.Objects),
			"items":   len(d.Items),
		},
	}
	return d, rep, nil
}

// ToStatements converts QuestieDB entities into layer statements for direct PG loading.
func (d *Data) ToStatements() ([]oracle2.StatementInput, error) {
	var out []oracle2.StatementInput
	add := func(kind string, id int64, prop string, val any) error {
		vj, err := pipeline.CanonJSON(val)
		if err != nil {
			return err
		}
		eid := strconv.FormatInt(id, 10)
		out = append(out, oracle2.StatementInput{
			GUID:         fmt.Sprintf("%s:%s:%s:%s", kind, eid, prop, Layer),
			Kind:         kind,
			EntityID:     eid,
			Property:     prop,
			ValueJSON:    vj,
			Rank:         "normal",
			Layer:        Layer,
			Source:       Layer,
			SourceCommit: d.SourceCommit,
			TargetBuild:  d.TargetBuild,
			RetrievedAt:  d.RetrievedAt,
		})
		return nil
	}
	for _, q := range d.Quests {
		if err := add("quest", q.ID, "title", q.Title); err != nil {
			return nil, err
		}
		if q.Level != nil {
			if err := add("quest", q.ID, "level", *q.Level); err != nil {
				return nil, err
			}
		}
		if q.Zone != nil && *q.Zone != 0 {
			if err := add("quest", q.ID, "zone", *q.Zone); err != nil {
				return nil, err
			}
		}
	}
	for _, n := range d.NPCs {
		if err := add("npc", n.ID, "name", n.Name); err != nil {
			return nil, err
		}
	}
	for _, o := range d.Objects {
		if err := add("object", o.ID, "name", o.Name); err != nil {
			return nil, err
		}
	}
	for _, it := range d.Items {
		if err := add("item", it.ID, "name", it.Name); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ImportToPG loads QuestieDB and writes its layer statements straight to PostgreSQL.
func ImportToPG(ctx context.Context, pool *pgxpool.Pool, opts Options) (*Report, error) {
	d, rep, err := Load(opts)
	if err != nil {
		return nil, err
	}
	stmts, err := d.ToStatements()
	if err != nil {
		return nil, err
	}
	n, err := oracle2.UpsertLayerStatements(ctx, pool, Layer, stmts)
	if err != nil {
		return nil, err
	}
	rep.StatementsLoaded = n
	return rep, nil
}

func toGroupedSlice(v any) ([]any, bool) {
	switch x := v.(type) {
	case []any:
		return x, true
	case map[string]any:
		maxIdx := 0
		for k := range x {
			if idx, err := strconv.Atoi(k); err == nil && idx > maxIdx {
				maxIdx = idx
			}
		}
		if maxIdx == 0 {
			return nil, false
		}
		out := make([]any, maxIdx)
		for k, val := range x {
			if idx, err := strconv.Atoi(k); err == nil && idx >= 1 && idx <= maxIdx {
				out[idx-1] = val
			}
		}
		return out, true
	default:
		return nil, false
	}
}

func mergeAdd(cur, patch any, grouped bool) any {
	if grouped {
		pa, okP := toGroupedSlice(patch)
		ca, okC := toGroupedSlice(cur)
		if !okP {
			return patch
		}
		if !okC {
			return pa
		}
		out := make([]any, max(len(ca), len(pa)))
		copy(out, ca)
		for i, sub := range pa {
			if sub == nil {
				continue
			}
			sa, okS := sub.([]any)
			if !okS {
				continue
			}
			if curSub, ok := out[i].([]any); ok {
				out[i] = append(curSub, sa...)
			} else {
				out[i] = sa
			}
		}
		return out
	}
	pa, okP := patch.([]any)
	ca, okC := cur.([]any)
	if !okP {
		return patch
	}
	if !okC {
		return patch
	}
	return append(ca, pa...)
}

func mergeRemove(cur, patch any, grouped bool) any {
	if grouped {
		pa, okP := toGroupedSlice(patch)
		ca, okC := toGroupedSlice(cur)
		if !okP || !okC {
			return cur
		}
		out := make([]any, len(ca))
		copy(out, ca)
		for i, sub := range pa {
			if i >= len(out) || sub == nil {
				continue
			}
			remArr, okR := sub.([]any)
			curArr, okCur := out[i].([]any)
			if !okR || !okCur {
				continue
			}
			out[i] = removeElems(curArr, remArr)
		}
		return out
	}
	pa, okP := patch.([]any)
	ca, okC := cur.([]any)
	if !okP || !okC {
		return cur
	}
	return removeElems(ca, pa)
}

func removeElems(cur, rem []any) []any {
	remKeys := make(map[string]bool, len(rem))
	for _, x := range rem {
		if j, err := pipeline.CanonJSON(x); err == nil {
			remKeys[j] = true
		}
	}
	var out []any
	for _, x := range cur {
		if j, err := pipeline.CanonJSON(x); err == nil && remKeys[j] {
			continue
		}
		out = append(out, x)
	}
	return out
}

func nonEmptyRep(v any) any {
	arr, ok := v.([]any)
	if !ok || len(arr) == 0 {
		return nil
	}
	return arr
}

func int64Ptr(v any) *int64 {
	if v == nil {
		return nil
	}
	switch x := v.(type) {
	case int64:
		return &x
	case float64:
		i := int64(x)
		return &i
	default:
		return nil
	}
}

func toInt64Slice(v any) []int64 {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	var out []int64
	for _, x := range arr {
		if p := int64Ptr(x); p != nil {
			out = append(out, *p)
		}
	}
	return out
}

func firstIntList(v any) []int64 {
	arr, ok := v.([]any)
	if !ok || len(arr) == 0 {
		return nil
	}
	return toInt64Slice(arr[0])
}

func extractSpawns(v any) map[string][][]float64 {
	m, ok := v.(map[string]any)
	if !ok || len(m) == 0 {
		return nil
	}
	out := make(map[string][][]float64, len(m))
	for k, ptsAny := range m {
		ptsArr, ok := ptsAny.([]any)
		if !ok {
			continue
		}
		var pts [][]float64
		for _, pAny := range ptsArr {
			pArr, ok := pAny.([]any)
			if !ok || len(pArr) < 2 {
				continue
			}
			x, ok1 := toFloat64(pArr[0])
			y, ok2 := toFloat64(pArr[1])
			if ok1 && ok2 {
				pts = append(pts, []float64{x, y})
			}
		}
		if len(pts) > 0 {
			out[k] = pts
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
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
