// Package polestar imports the pinned Polestar forever-db JSONL package (world:polestar).
package polestar

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pipeline"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	DefaultPackageDir = "/home/ian/notthott-external/polestar-2026.12.1/forever-db"
	Layer             = "world:polestar"
	SourceVersion     = "2026.12.1"
	ReleaseTag        = "data-v2026.12.1"
	SourceCommit      = "ca47a79499df17026c035db02f5f7e173740856e"
	TargetBuild       = "1.60.1.71346"
)

var expectedTables = map[string]bool{
	"quest": true, "quest_start": true, "quest_end": true,
	"quest_objective": true, "quest_prereq": true, "quest_reward": true,
	"npc": true, "object": true, "spawn": true,
	"item": true, "item_source": true, "ui_map": true,
	"mechanic": true, "step": true, "note": true,
}

// Options configures a Polestar import run.
type Options struct {
	PackageDir   string
	SourceCommit string
	RetrievedAt  string
}

type datapackage struct {
	Name           string     `json:"name"`
	Version        string     `json:"version"`
	ClientBuild    string     `json:"clientBuild"`
	ProducerCommit string     `json:"producerCommit"`
	Resources      []resource `json:"resources"`
}

type resource struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Bytes  int64  `json:"bytes"`
	Hash   string `json:"hash"`
	Schema string `json:"schema"`
}

type indexFile struct {
	Dataset     string           `json:"dataset"`
	ClientBuild string           `json:"clientBuild"`
	Version     string           `json:"version"`
	Counts      map[string]int64 `json:"counts"`
}

// QuestRow represents one row from data/quest.jsonl.
type QuestRow struct {
	ID          int64   `json:"id"`
	Title       *string `json:"title"`
	Level       *int64  `json:"level"`
	MinLevel    *int64  `json:"min_level"`
	Races       *int64  `json:"races"`
	Classes     *int64  `json:"classes"`
	Side        *int64  `json:"side"`
	Type        *int64  `json:"type"`
	ZoneArea    *int64  `json:"zone_area"`
	MoneyCopper *int64  `json:"money_copper"`
	XP          *int64  `json:"xp"`
}

// QuestLinkRow represents quest_start or quest_end.
type QuestLinkRow struct {
	Quest int64  `json:"quest"`
	Kind  string `json:"kind"`
	ID    int64  `json:"id"`
}

// QuestObjectiveRow represents quest_objective.
type QuestObjectiveRow struct {
	Quest  int64  `json:"quest"`
	N      int64  `json:"n"`
	Kind   string `json:"kind"`
	Target *int64 `json:"target"`
	Count  *int64 `json:"count"`
}

// QuestPrereqRow represents quest_prereq.
type QuestPrereqRow struct {
	Quest      int64  `json:"quest"`
	Pre        int64  `json:"pre"`
	Mode       string `json:"mode"`
	Breadcrumb *bool  `json:"breadcrumb"`
}

// QuestRewardRow represents quest_reward.
type QuestRewardRow struct {
	Quest int64  `json:"quest"`
	Kind  string `json:"kind"`
	ID    int64  `json:"id"`
	Count *int64 `json:"count"`
}

// NPCRow represents npc.
type NPCRow struct {
	ID       int64   `json:"id"`
	Name     *string `json:"name"`
	Subname  *string `json:"subname"`
	LevelMin *int64  `json:"level_min"`
	LevelMax *int64  `json:"level_max"`
}

// ObjectRow represents object.
type ObjectRow struct {
	ID   int64   `json:"id"`
	Name *string `json:"name"`
	Type *int64  `json:"type"`
}

// ItemRow represents item.
type ItemRow struct {
	ID   int64   `json:"id"`
	Name *string `json:"name"`
}

// SpawnRow represents spawn.
type SpawnRow struct {
	Kind string   `json:"kind"`
	ID   int64    `json:"id"`
	Map  int64    `json:"map"`
	X    float64  `json:"x"`
	Y    float64  `json:"y"`
	Z    *float64 `json:"z"`
}

// ItemSourceRow represents item_source.
type ItemSourceRow struct {
	Item   int64    `json:"item"`
	Kind   string   `json:"kind"`
	ID     int64    `json:"id"`
	Chance *float64 `json:"chance"`
}

// Data holds all parsed Polestar tables plus provenance.
type Data struct {
	Layer          string
	SourceVersion  string
	SourceCommit   string
	TargetBuild    string
	RetrievedAt    string
	Counts         map[string]int64
	Quests         []QuestRow
	QuestStarts    []QuestLinkRow
	QuestEnds      []QuestLinkRow
	QuestObjectives []QuestObjectiveRow
	QuestPrereqs   []QuestPrereqRow
	QuestRewards   []QuestRewardRow
	NPCs           []NPCRow
	Objects        []ObjectRow
	Items          []ItemRow
	Spawns         []SpawnRow
	ItemSources    []ItemSourceRow
}

// Report summarizes a Polestar import.
type Report struct {
	Source           string           `json:"source"`
	SourceVersion    string           `json:"source_version"`
	TargetBuild      string           `json:"target_build"`
	SourceCommit     string           `json:"source_commit"`
	ReleaseTag       string           `json:"release_tag"`
	RetrievedAt      string           `json:"retrieved_at"`
	PackageDir       string           `json:"package_dir"`
	Counts           map[string]int64 `json:"counts"`
	IndexCountsMatch bool             `json:"index_counts_match"`
	StatementsLoaded int64            `json:"statements_loaded,omitempty"`
}

// Load reads, verifies hashes/counts, and parses the pinned Polestar package.
func Load(opts Options) (*Data, *Report, error) {
	pkgDir := opts.PackageDir
	if pkgDir == "" {
		pkgDir = DefaultPackageDir
	}
	commit := opts.SourceCommit
	if commit == "" {
		commit = SourceCommit
	}
	ret := opts.RetrievedAt
	if ret == "" {
		ret = pipeline.NowUTC()
	}

	dpRaw, err := os.ReadFile(filepath.Join(pkgDir, "datapackage.json"))
	if err != nil {
		return nil, nil, fmt.Errorf("read datapackage.json: %w", err)
	}
	var dp datapackage
	if err := json.Unmarshal(dpRaw, &dp); err != nil {
		return nil, nil, fmt.Errorf("parse datapackage.json: %w", err)
	}

	idxRaw, err := os.ReadFile(filepath.Join(pkgDir, "index.json"))
	if err != nil {
		return nil, nil, fmt.Errorf("read index.json: %w", err)
	}
	var idx indexFile
	if err := json.Unmarshal(idxRaw, &idx); err != nil {
		return nil, nil, fmt.Errorf("parse index.json: %w", err)
	}

	targetBuild := idx.ClientBuild
	if targetBuild == "" {
		targetBuild = TargetBuild
	}
	srcVer := idx.Version
	if srcVer == "" {
		srcVer = SourceVersion
	}

	seenTables := make(map[string]bool, len(dp.Resources))
	for _, r := range dp.Resources {
		if !expectedTables[r.Name] {
			return nil, nil, fmt.Errorf("unexpected resource %q in datapackage.json", r.Name)
		}
		seenTables[r.Name] = true
		relPath := r.Path
		if relPath == "" {
			relPath = filepath.Join("data", r.Name+".jsonl")
		}
		fullPath := filepath.Join(pkgDir, relPath)
		gotHash, gotBytes, err := pipeline.SHA256File(fullPath)
		if err != nil {
			return nil, nil, fmt.Errorf("hash %s: %w", relPath, err)
		}
		if r.Bytes > 0 && gotBytes != r.Bytes {
			return nil, nil, fmt.Errorf("%s: byte size %d != expected %d", relPath, gotBytes, r.Bytes)
		}
		if r.Hash != "" {
			exp := strings.TrimPrefix(r.Hash, "sha256:")
			if gotHash != exp {
				return nil, nil, fmt.Errorf("%s: sha256 %s != expected %s", relPath, gotHash, exp)
			}
		}
	}
	for name := range expectedTables {
		if !seenTables[name] {
			return nil, nil, fmt.Errorf("missing expected resource %q in datapackage.json", name)
		}
	}

	d := &Data{
		Layer:         Layer,
		SourceVersion: srcVer,
		SourceCommit:  commit,
		TargetBuild:   targetBuild,
		RetrievedAt:   ret,
		Counts:        make(map[string]int64, len(dp.Resources)),
	}

	for _, r := range dp.Resources {
		relPath := r.Path
		if relPath == "" {
			relPath = filepath.Join("data", r.Name+".jsonl")
		}
		fullPath := filepath.Join(pkgDir, relPath)
		var n int64
		switch r.Name {
		case "quest":
			d.Quests, err = readJSONL[QuestRow](fullPath)
			n = int64(len(d.Quests))
		case "quest_start":
			d.QuestStarts, err = readJSONL[QuestLinkRow](fullPath)
			n = int64(len(d.QuestStarts))
		case "quest_end":
			d.QuestEnds, err = readJSONL[QuestLinkRow](fullPath)
			n = int64(len(d.QuestEnds))
		case "quest_objective":
			d.QuestObjectives, err = readJSONL[QuestObjectiveRow](fullPath)
			n = int64(len(d.QuestObjectives))
		case "quest_prereq":
			d.QuestPrereqs, err = readJSONL[QuestPrereqRow](fullPath)
			n = int64(len(d.QuestPrereqs))
		case "quest_reward":
			d.QuestRewards, err = readJSONL[QuestRewardRow](fullPath)
			n = int64(len(d.QuestRewards))
		case "npc":
			d.NPCs, err = readJSONL[NPCRow](fullPath)
			n = int64(len(d.NPCs))
		case "object":
			d.Objects, err = readJSONL[ObjectRow](fullPath)
			n = int64(len(d.Objects))
		case "item":
			d.Items, err = readJSONL[ItemRow](fullPath)
			n = int64(len(d.Items))
		case "spawn":
			d.Spawns, err = readJSONL[SpawnRow](fullPath)
			n = int64(len(d.Spawns))
		case "item_source":
			d.ItemSources, err = readJSONL[ItemSourceRow](fullPath)
			n = int64(len(d.ItemSources))
		default:
			n, err = countJSONL(fullPath)
		}
		if err != nil {
			return nil, nil, fmt.Errorf("read %s: %w", relPath, err)
		}
		d.Counts[r.Name] = n
	}

	indexMatch := true
	for k, exp := range idx.Counts {
		if d.Counts[k] != exp {
			indexMatch = false
			break
		}
	}

	rep := &Report{
		Source:           Layer,
		SourceVersion:    srcVer,
		TargetBuild:      targetBuild,
		SourceCommit:     commit,
		ReleaseTag:       ReleaseTag,
		RetrievedAt:      ret,
		PackageDir:       pkgDir,
		Counts:           d.Counts,
		IndexCountsMatch: indexMatch,
	}
	return d, rep, nil
}

// ToStatements converts Polestar entities into layer statements for direct PG loading.
func (d *Data) ToStatements() ([]oracle2.StatementInput, error) {
	var out []oracle2.StatementInput
	add := func(kind string, id int64, prop string, val any) error {
		vj, err := pipeline.CanonJSON(val)
		if err != nil {
			return err
		}
		eid := fmt.Sprint(id)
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
			if err := add("quest", q.ID, "title", *q.Title); err != nil {
				return nil, err
			}
		}
		if q.Level != nil {
			if err := add("quest", q.ID, "level", *q.Level); err != nil {
				return nil, err
			}
		}
		if q.ZoneArea != nil && *q.ZoneArea != 0 {
			if err := add("quest", q.ID, "zone", *q.ZoneArea); err != nil {
				return nil, err
			}
		}
	}
	for _, n := range d.NPCs {
		if n.Name != nil {
			if err := add("npc", n.ID, "name", *n.Name); err != nil {
				return nil, err
			}
		}
		if n.Subname != nil {
			if err := add("npc", n.ID, "subname", *n.Subname); err != nil {
				return nil, err
			}
		}
	}
	for _, o := range d.Objects {
		if o.Name != nil {
			if err := add("object", o.ID, "name", *o.Name); err != nil {
				return nil, err
			}
		}
	}
	for _, it := range d.Items {
		if it.Name != nil {
			if err := add("item", it.ID, "name", *it.Name); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// ImportToPG loads the Polestar package and writes its layer statements straight to PostgreSQL.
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

func readJSONL[T any](path string) ([]T, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []T
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var row T
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			return nil, fmt.Errorf("%s:%d: %w", path, lineNo, err)
		}
		out = append(out, row)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func countJSONL(path string) (int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	var n int64
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) != "" {
			n++
		}
	}
	return n, sc.Err()
}
