// Package eglink imports the pinned Efficient Games Link snapshot JSON files (world:eglink).
package eglink

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pipeline"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	DefaultSrcDir  = "/home/ian/notthott-external/eglink"
	Layer          = "world:eglink"
	SourceVersion  = "36695d33"
	SourceCommit   = "36695d3301cdd49d4787ae2cca20547ae95e7a7e"
	TargetBuild    = "1.60.1.71542"
	ManifestSHA256 = "b839a1336833f99dbce9d8a3f11b662d22509cb0eafc8b9fd30af9c8716956dc"
	Attribution    = "Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0."
)

var datasetFiles = map[string]string{
	"broadcast_text.enUS":   "broadcast_text.enUS.json",
	"character_stats":       "character_stats.json",
	"creature_details.enUS": "creature_details.enUS.json",
	"creatures":             "creatures.json",
	"durability":            "durability.json",
	"encounters":            "encounters.json",
	"flights":               "flights.json",
	"game_rules":            "game_rules.json",
	"hotfixes.enUS":         "hotfixes.enUS.json",
	"item_hotfixes.enUS":    "item_hotfixes.enUS.json",
	"item_uses":             "item_uses.json",
	"loot":                  "loot.json",
	"npcs":                  "npcs.json",
	"object_details.enUS":   "object_details.enUS.json",
	"objectives":            "objectives.json",
	"probes":                "probes.json",
	"quest_prerequisites":   "quest_prerequisites.json",
	"quest_scan":            "quest_scan.json",
	"quests.enUS":           "quests.enUS.json",
	"rank_scan.enUS":        "rank_scan.enUS.json",
	"stat_scan.enUS":        "stat_scan.enUS.json",
	"talent_scan.enUS":      "talent_scan.enUS.json",
	"texts.enUS":            "texts.enUS.json",
	"tooltip_scan.enUS":     "tooltip_scan.enUS.json",
	"trainers":              "trainers.json",
	"turn_ins":              "turn_ins.json",
	"vendors":               "vendors.json",
}

// Options configures an EG Link import run.
type Options struct {
	SrcDir         string
	SourceCommit   string
	ManifestSHA256 string
	RetrievedAt    string
}

// QuestRow holds one quest from quests.enUS.json.
type QuestRow struct {
	QuestID        int64
	Title          *string
	Level          *int64
	MinLevel       *int64
	QuestType      *int64
	RaceMask       *string
	ZoneAreaID     *int64
	Description    *string
	ObjectivesText *string
	Objectives     []QuestObjective
	Rewards        *QuestRewards
}

// QuestObjective is one entry in quests[id].objectives.
type QuestObjective struct {
	Amount   int64  `json:"amount"`
	ObjectID int64  `json:"objectId"`
	Type     string `json:"type"`
}

// QuestRewards holds rewards in quests[id].rewards.
type QuestRewards struct {
	Money *int64 `json:"money"`
}

// CreatureRow holds one creature from creature_details.enUS.json.
type CreatureRow struct {
	CreatureID int64
	Name       *string
	// Title is the optional plain-text creature title/subtitle ("title" key in
	// creature_details.enUS.json, e.g. "Weaponsmith"), without <> brackets.
	Title *string
}

// ObjectRow holds one object from object_details.enUS.json.
type ObjectRow struct {
	ObjectID int64
	Name     *string
	Type     *int64
}

// NPCRow holds one entry from npcs.json (npcs map).
type NPCRow struct {
	ID     int64
	Name   *string
	Levels []int64
}

// LootItem holds one item entry inside loot.json sources[key].items.
type LootItem struct {
	Chance   float64 `json:"chance"`
	Drops    int64   `json:"drops"`
	Quantity int64   `json:"quantity"`
}

// LootSourceRow holds one entry from loot.json sources.
type LootSourceRow struct {
	SourceKey string
	Kind      string
	SourceID  int64
	Windows   int64
	Sources   int64
	Items     map[string]LootItem
}

// TrainerServiceRow holds one trainer service (spell) for a trainer NPC.
type TrainerServiceRow struct {
	SpellID      int64
	RankText     *string
	Level        *int64
	Skill        any
	SkillRank    *int64
	Costs        map[string]any
	EntrySources *int64
}

// TrainerRow holds one EG Link trainer NPC and its services (sorted by spell id).
type TrainerRow struct {
	NPCID    int64
	Name     *string
	LastSeen *string
	Services []TrainerServiceRow
}

// TrainerService is one entry in trainers.json services for the SQL payload.
type TrainerService struct {
	NPCID        int64          `json:"npc_id"`
	SpellID      int64          `json:"spell_id"`
	RankText     *string        `json:"rank_text,omitempty"`
	Level        *int64         `json:"level,omitempty"`
	Skill        any            `json:"skill,omitempty"`
	SkillRank    *int64         `json:"skill_rank,omitempty"`
	Costs        map[string]any `json:"costs,omitempty"`
	EntrySources *int64         `json:"entry_sources,omitempty"`
}

// Data holds parsed EG Link tables and provenance.
type Data struct {
	Layer          string
	SourceVersion  string
	SourceCommit   string
	TargetBuild    string
	RetrievedAt    string
	ManifestSHA256 string
	Quests         []QuestRow
	Creatures      []CreatureRow
	Objects        []ObjectRow
	NPCs           []NPCRow
	LootSources    []LootSourceRow
	Trainers       []TrainerRow
}

// Report summarizes an EG Link import.
type Report struct {
	Source           string           `json:"source"`
	SourceVersion    string           `json:"source_version"`
	SourceCommit     string           `json:"source_commit"`
	TargetBuild      string           `json:"target_build"`
	RetrievedAt      string           `json:"retrieved_at"`
	SrcDir           string           `json:"src_dir"`
	ManifestSHA256   string           `json:"manifest_sha256"`
	DatasetsPresent  int              `json:"datasets_present"`
	Counts           map[string]int64 `json:"counts"`
	StatementsLoaded int64            `json:"statements_loaded,omitempty"`
}

// Load reads, verifies the 27-file manifest SHA-256, and parses EG Link JSON files.
func Load(opts Options) (*Data, *Report, error) {
	srcDir := opts.SrcDir
	if srcDir == "" {
		srcDir = DefaultSrcDir
	}
	commit := opts.SourceCommit
	if commit == "" {
		commit = SourceCommit
	}
	expManifest := opts.ManifestSHA256
	if expManifest == "" {
		expManifest = ManifestSHA256
	}
	ret := opts.RetrievedAt
	if ret == "" {
		ret = pipeline.NowUTC()
	}

	// Verify all 27 files and compute manifest sha256.
	filenames := make([]string, 0, len(datasetFiles))
	for _, fn := range datasetFiles {
		filenames = append(filenames, fn)
	}
	sort.Strings(filenames)

	lines := make([]string, 0, len(filenames))
	for _, fn := range filenames {
		full := filepath.Join(srcDir, fn)
		h, sz, err := pipeline.SHA256File(full)
		if err != nil {
			return nil, nil, fmt.Errorf("missing or unreadable %s: %w", fn, err)
		}
		lines = append(lines, fmt.Sprintf("%s %d %s", fn, sz, h))
	}
	mh := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	gotManifest := hex.EncodeToString(mh[:])
	if gotManifest != expManifest {
		return nil, nil, fmt.Errorf("eglink manifest sha256 %s != expected %s", gotManifest, expManifest)
	}

	d := &Data{
		Layer:          Layer,
		SourceVersion:  SourceVersion,
		SourceCommit:   commit,
		TargetBuild:    TargetBuild,
		RetrievedAt:    ret,
		ManifestSHA256: gotManifest,
	}

	// 1. quests.enUS.json
	if err := loadQuests(filepath.Join(srcDir, "quests.enUS.json"), d); err != nil {
		return nil, nil, err
	}
	// 2. creature_details.enUS.json
	if err := loadCreatures(filepath.Join(srcDir, "creature_details.enUS.json"), d); err != nil {
		return nil, nil, err
	}
	// 3. object_details.enUS.json
	if err := loadObjects(filepath.Join(srcDir, "object_details.enUS.json"), d); err != nil {
		return nil, nil, err
	}
	// 4. npcs.json
	if err := loadNPCs(filepath.Join(srcDir, "npcs.json"), d); err != nil {
		return nil, nil, err
	}
	// 5. loot.json
	if err := loadLoot(filepath.Join(srcDir, "loot.json"), d); err != nil {
		return nil, nil, err
	}
	// 6. trainers.json
	if err := loadTrainers(filepath.Join(srcDir, "trainers.json"), d); err != nil {
		return nil, nil, err
	}

	counts := map[string]int64{
		"quests":           int64(len(d.Quests)),
		"creature_details": int64(len(d.Creatures)),
		"object_details":   int64(len(d.Objects)),
		"npcs":             int64(len(d.NPCs)),
		"loot_sources":     int64(len(d.LootSources)),
		"trainers":         int64(len(d.Trainers)),
	}
	rep := &Report{
		Source:          Layer,
		SourceVersion:   SourceVersion,
		SourceCommit:    commit,
		TargetBuild:     TargetBuild,
		RetrievedAt:     ret,
		SrcDir:          srcDir,
		ManifestSHA256:  gotManifest,
		DatasetsPresent: len(filenames),
		Counts:          counts,
	}
	return d, rep, nil
}

func loadQuests(path string, d *Data) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read quests.enUS.json: %w", err)
	}
	var doc struct {
		Quests map[string]struct {
			Title          *string          `json:"title"`
			Level          *int64           `json:"level"`
			MinLevel       *int64           `json:"minLevel"`
			QuestType      *int64           `json:"questType"`
			RaceMask       *string          `json:"raceMask"`
			ZoneAreaID     *int64           `json:"zoneAreaId"`
			Description    *string          `json:"description"`
			ObjectivesText *string          `json:"objectivesText"`
			Objectives     []QuestObjective `json:"objectives"`
			Rewards        *QuestRewards    `json:"rewards"`
		} `json:"quests"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("parse quests.enUS.json: %w", err)
	}
	d.Quests = make([]QuestRow, 0, len(doc.Quests))
	for k, q := range doc.Quests {
		id, err := strconv.ParseInt(k, 10, 64)
		if err != nil {
			return fmt.Errorf("quests.enUS.json bad id %q: %w", k, err)
		}
		d.Quests = append(d.Quests, QuestRow{
			QuestID:        id,
			Title:          q.Title,
			Level:          q.Level,
			MinLevel:       q.MinLevel,
			QuestType:      q.QuestType,
			RaceMask:       q.RaceMask,
			ZoneAreaID:     q.ZoneAreaID,
			Description:    q.Description,
			ObjectivesText: q.ObjectivesText,
			Objectives:     q.Objectives,
			Rewards:        q.Rewards,
		})
	}
	sort.Slice(d.Quests, func(i, j int) bool { return d.Quests[i].QuestID < d.Quests[j].QuestID })
	return nil
}

func loadCreatures(path string, d *Data) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read creature_details.enUS.json: %w", err)
	}
	var doc struct {
		Creatures map[string]struct {
			Name  *string `json:"name"`
			Title *string `json:"title"`
		} `json:"creatures"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("parse creature_details.enUS.json: %w", err)
	}
	d.Creatures = make([]CreatureRow, 0, len(doc.Creatures))
	for k, c := range doc.Creatures {
		id, err := strconv.ParseInt(k, 10, 64)
		if err != nil {
			return fmt.Errorf("creature_details.enUS.json bad id %q: %w", k, err)
		}
		d.Creatures = append(d.Creatures, CreatureRow{CreatureID: id, Name: c.Name, Title: c.Title})
	}
	sort.Slice(d.Creatures, func(i, j int) bool { return d.Creatures[i].CreatureID < d.Creatures[j].CreatureID })
	return nil
}

func loadObjects(path string, d *Data) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read object_details.enUS.json: %w", err)
	}
	var doc struct {
		Objects map[string]struct {
			Name *string `json:"name"`
			Type *int64  `json:"type"`
		} `json:"objects"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("parse object_details.enUS.json: %w", err)
	}
	d.Objects = make([]ObjectRow, 0, len(doc.Objects))
	for k, o := range doc.Objects {
		id, err := strconv.ParseInt(k, 10, 64)
		if err != nil {
			return fmt.Errorf("object_details.enUS.json bad id %q: %w", k, err)
		}
		d.Objects = append(d.Objects, ObjectRow{ObjectID: id, Name: o.Name, Type: o.Type})
	}
	sort.Slice(d.Objects, func(i, j int) bool { return d.Objects[i].ObjectID < d.Objects[j].ObjectID })
	return nil
}

func loadNPCs(path string, d *Data) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read npcs.json: %w", err)
	}
	type npcEntry struct {
		Name   *string `json:"name"`
		Levels []int64 `json:"levels"`
	}
	var doc struct {
		NPCs       map[string]npcEntry `json:"npcs"`
		Objects    map[string]npcEntry `json:"objects"`
		Approached map[string]npcEntry `json:"approached"`
		Hidden     map[string]npcEntry `json:"hidden"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("parse npcs.json: %w", err)
	}
	byID := make(map[int64]NPCRow)
	for _, m := range []map[string]npcEntry{doc.NPCs, doc.Objects, doc.Approached, doc.Hidden} {
		for k, n := range m {
			id, err := strconv.ParseInt(k, 10, 64)
			if err != nil {
				return fmt.Errorf("npcs.json bad id %q: %w", k, err)
			}
			byID[id] = NPCRow{ID: id, Name: n.Name, Levels: n.Levels}
		}
	}
	d.NPCs = make([]NPCRow, 0, len(byID))
	for _, row := range byID {
		d.NPCs = append(d.NPCs, row)
	}
	sort.Slice(d.NPCs, func(i, j int) bool { return d.NPCs[i].ID < d.NPCs[j].ID })
	return nil
}

func loadLoot(path string, d *Data) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read loot.json: %w", err)
	}
	var doc struct {
		Sources map[string]struct {
			Windows int64               `json:"windows"`
			Sources int64               `json:"sources"`
			Items   map[string]LootItem `json:"items"`
		} `json:"sources"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("parse loot.json: %w", err)
	}
	d.LootSources = make([]LootSourceRow, 0, len(doc.Sources))
	for k, s := range doc.Sources {
		base := strings.SplitN(k, "|", 2)[0]
		parts := strings.SplitN(base, ":", 2)
		if len(parts) != 2 {
			continue
		}
		sid, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil {
			continue
		}
		d.LootSources = append(d.LootSources, LootSourceRow{
			SourceKey: k,
			Kind:      parts[0],
			SourceID:  sid,
			Windows:   s.Windows,
			Sources:   s.Sources,
			Items:     s.Items,
		})
	}
	sort.Slice(d.LootSources, func(i, j int) bool { return d.LootSources[i].SourceKey < d.LootSources[j].SourceKey })
	return nil
}

// ToStatements converts EG Link entities into layer statements for direct PG loading.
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
		if q.Title != nil {
			if err := add("quest", q.QuestID, "title", *q.Title); err != nil {
				return nil, err
			}
		}
		if q.Level != nil {
			if err := add("quest", q.QuestID, "level", *q.Level); err != nil {
				return nil, err
			}
		}
	}
	for _, c := range d.Creatures {
		if c.Name != nil {
			if err := add("npc", c.CreatureID, "name", *c.Name); err != nil {
				return nil, err
			}
		}
	}
	for _, o := range d.Objects {
		if o.Name != nil {
			if err := add("object", o.ObjectID, "name", *o.Name); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// ImportToPG loads EG Link and writes its layer statements straight to PostgreSQL.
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

func loadTrainers(path string, d *Data) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read trainers.json: %w", err)
	}
	type rawSvc struct {
		SpellID   *int64         `json:"spellId"`
		RankText  *string        `json:"rankText"`
		Level     *int64         `json:"level"`
		Skill     any            `json:"skill"`
		SkillRank *int64         `json:"skillRank"`
		Costs     map[string]any `json:"costs"`
		Sources   *int64         `json:"sources"`
	}
	type rawTrainer struct {
		Name     *string           `json:"name"`
		LastSeen *string           `json:"lastSeen"`
		Services map[string]rawSvc `json:"services"`
	}
	var doc struct {
		Trainers map[string]rawTrainer `json:"trainers"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("parse trainers.json: %w", err)
	}
	d.Trainers = make([]TrainerRow, 0, len(doc.Trainers))
	for k, tr := range doc.Trainers {
		nid, err := strconv.ParseInt(k, 10, 64)
		if err != nil {
			return fmt.Errorf("trainers.json bad npc id %q: %w", k, err)
		}
		row := TrainerRow{NPCID: nid, Name: tr.Name, LastSeen: tr.LastSeen}
		type svcPair struct {
			spell int64
			svc   rawSvc
		}
		pairs := make([]svcPair, 0, len(tr.Services))
		for sk, svc := range tr.Services {
			sid := int64(0)
			if svc.SpellID != nil {
				sid = *svc.SpellID
			} else if v, err := strconv.ParseInt(sk, 10, 64); err == nil {
				sid = v
			} else {
				continue
			}
			pairs = append(pairs, svcPair{spell: sid, svc: svc})
		}
		sort.Slice(pairs, func(i, j int) bool { return pairs[i].spell < pairs[j].spell })
		seen := make(map[int64]bool, len(pairs))
		for _, p := range pairs {
			if seen[p.spell] {
				continue
			}
			seen[p.spell] = true
			row.Services = append(row.Services, TrainerServiceRow{
				SpellID:      p.spell,
				RankText:     p.svc.RankText,
				Level:        p.svc.Level,
				Skill:        p.svc.Skill,
				SkillRank:    p.svc.SkillRank,
				Costs:        p.svc.Costs,
				EntrySources: p.svc.Sources,
			})
		}
		d.Trainers = append(d.Trainers, row)
	}
	sort.Slice(d.Trainers, func(i, j int) bool { return d.Trainers[i].NPCID < d.Trainers[j].NPCID })
	return nil
}
