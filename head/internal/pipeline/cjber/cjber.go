// Package cjber imports the pinned CJBEr Lua annotation layers (annot:cjber) using gopher-lua.
package cjber

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pipeline"
	"github.com/jackc/pgx/v5/pgxpool"
	lua "github.com/yuin/gopher-lua"
)

const (
	DefaultSrcDir       = "/home/ian/notthott-external/cjber"
	Layer               = "annot:cjber"
	SourceBuild         = "1.60.1.71542"
	SkillupCommit       = "feecf5ed6a482a13654ef7246588465832d4ce9a"
	TweaksCommit        = "109698d4c5ecee59986edc5d12827778ea29ffdb"
)

type FilePin struct {
	RelPath      string
	SourceName   string
	SourceCommit string
	SHA256       string
}

var FilePins = []FilePin{
	{"skillup-forever/Data/Thresholds.lua", "cjber/skillup-forever", SkillupCommit, "dc230d431df67c52c93f2ab01da487c03db7dfb6a754e36d36d383233c0d21d4"},
	{"skillup-forever/Data/Trainer.lua", "cjber/skillup-forever", SkillupCommit, "f358c3d8e6d93abdf037458516cf76e492d5911ea6fab42c5f190344d36d2cb0"},
	{"tweaks-forever/Data/ClassSpells.lua", "cjber/tweaks-forever", TweaksCommit, "470b039e1c97294b74c1ba5b478a80e48737968574aa3fe33ef52c36eb9ce9ec"},
	{"tweaks-forever/Data/ZoneLevels.lua", "cjber/tweaks-forever", TweaksCommit, "f34c748d1efe57c9c7082b923ba6d9b06ea2961f62fe4a7777272b4de46f5c95"},
	{"tweaks-forever/Data/DungeonEntrances.lua", "cjber/tweaks-forever", TweaksCommit, "382f53efe4fb6faf0b02303c9375f9d36d27ec434f80a3b6390562f1b052d76e"},
}

var wikiZoneIDs = map[int64]bool{
	1411: true, 1412: true, 1413: true, 1416: true, 1417: true, 1418: true, 1419: true, 1420: true,
	1421: true, 1422: true, 1423: true, 1424: true, 1425: true, 1426: true, 1427: true, 1428: true,
	1429: true, 1430: true, 1431: true, 1432: true, 1433: true, 1434: true, 1435: true, 1436: true,
	1437: true, 1438: true, 1439: true, 1440: true, 1441: true, 1442: true, 1443: true, 1444: true,
	1445: true, 1446: true, 1447: true, 1448: true, 1449: true, 1450: true, 1451: true, 1452: true,
}

// Options configures a CJBEr import run.
type Options struct {
	SrcDir      string
	RetrievedAt string
	SkipPinHash bool
}

// ZoneLevelRow represents one zone level range from ZoneLevels.lua.
type ZoneLevelRow struct {
	UIMapID     int64
	MinLevel    int64
	MaxLevel    int64
	Attribution string // "wiki_fact" or "exact_client"
}

// Data holds parsed CJBEr tables.
type Data struct {
	Layer       string
	SourceBuild string
	RetrievedAt string
	SHA256s     map[string]string
	Namespaces  map[string]map[string]any
	ZoneLevels  []ZoneLevelRow
	Counts      map[string]int
}

// Report summarizes a CJBEr import.
type Report struct {
	Layer            string            `json:"layer"`
	SourceBuild      string            `json:"source_build"`
	RetrievedAt      string            `json:"retrieved_at"`
	SrcDir           string            `json:"src_dir"`
	SHA256s          map[string]string `json:"sha256s"`
	Counts           map[string]int    `json:"counts"`
	StatementsLoaded int64             `json:"statements_loaded,omitempty"`
}

func evalChunkNS(path string) (map[string]any, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	L := pipeline.NewRestrictedLuaVM()
	defer L.Close()

	fn, err := L.LoadString(string(src))
	if err != nil {
		return nil, fmt.Errorf("lua compile %s: %w", path, err)
	}
	ns := L.NewTable()
	L.Push(fn)
	L.Push(lua.LNil)
	L.Push(ns)
	if err := L.PCall(2, 0, nil); err != nil {
		return nil, fmt.Errorf("lua exec %s: %w", path, err)
	}
	goVal := pipeline.LuaToGo(ns)
	m, ok := goVal.(map[string]any)
	if !ok {
		return map[string]any{}, nil
	}
	return m, nil
}

// Load verifies file pins and evaluates the 5 CJBEr Lua files in gopher-lua.
func Load(opts Options) (*Data, *Report, error) {
	srcDir := opts.SrcDir
	if srcDir == "" {
		srcDir = DefaultSrcDir
	}
	ret := opts.RetrievedAt
	if ret == "" {
		ret = pipeline.NowUTC()
	}

	d := &Data{
		Layer:       Layer,
		SourceBuild: SourceBuild,
		RetrievedAt: ret,
		SHA256s:     make(map[string]string, len(FilePins)),
		Namespaces:  make(map[string]map[string]any, len(FilePins)),
		Counts:      make(map[string]int),
	}

	for _, pin := range FilePins {
		full := filepath.Join(srcDir, pin.RelPath)
		gotSHA, _, err := pipeline.SHA256File(full)
		if err != nil {
			return nil, nil, fmt.Errorf("cjber file %s: %w", pin.RelPath, err)
		}
		if !opts.SkipPinHash && gotSHA != pin.SHA256 {
			return nil, nil, fmt.Errorf("cjber %s sha256 %s != pinned %s", pin.RelPath, gotSHA, pin.SHA256)
		}
		d.SHA256s[pin.RelPath] = gotSHA

		ns, err := evalChunkNS(full)
		if err != nil {
			return nil, nil, err
		}
		d.Namespaces[pin.RelPath] = ns
	}

	// Extract counts & zone_levels
	if thr, ok := d.Namespaces["skillup-forever/Data/Thresholds.lua"]["Thresholds"].(map[string]any); ok {
		d.Counts["thresholds"] = len(thr)
	}
	if tr, ok := d.Namespaces["skillup-forever/Data/Trainer.lua"]["TrainerFees"].(map[string]any); ok {
		d.Counts["trainer_fees"] = len(tr)
	}
	if rts, ok := d.Namespaces["skillup-forever/Data/Trainer.lua"]["RecipeTrainerSets"].(map[string]any); ok {
		d.Counts["recipe_trainer_sets"] = len(rts)
	}
	if ts, ok := d.Namespaces["skillup-forever/Data/Trainer.lua"]["TrainerSets"].(map[string]any); ok {
		d.Counts["trainer_sets"] = len(ts)
	}
	if cs, ok := d.Namespaces["tweaks-forever/Data/ClassSpells.lua"]["ClassSpells"].(map[string]any); ok {
		d.Counts["class_spells_classes"] = len(cs)
	}
	if de, ok := d.Namespaces["tweaks-forever/Data/DungeonEntrances.lua"]["InstanceEntrances"].(map[string]any); ok {
		d.Counts["dungeon_entrances"] = len(de)
	}
	if zr, ok := d.Namespaces["tweaks-forever/Data/ZoneLevels.lua"]["ZoneRanges"].(map[string]any); ok {
		d.Counts["zone_levels"] = len(zr)
		for k, v := range zr {
			id, err := strconv.ParseInt(k, 10, 64)
			if err != nil {
				continue
			}
			arr, ok := v.([]any)
			if !ok || len(arr) < 2 {
				continue
			}
			minL, _ := arr[0].(int64)
			maxL, _ := arr[1].(int64)
			attr := "exact_client"
			if wikiZoneIDs[id] {
				attr = "wiki_fact"
			}
			d.ZoneLevels = append(d.ZoneLevels, ZoneLevelRow{
				UIMapID:     id,
				MinLevel:    minL,
				MaxLevel:    maxL,
				Attribution: attr,
			})
		}
		sort.Slice(d.ZoneLevels, func(i, j int) bool { return d.ZoneLevels[i].UIMapID < d.ZoneLevels[j].UIMapID })
	}

	rep := &Report{
		Layer:       Layer,
		SourceBuild: SourceBuild,
		RetrievedAt: ret,
		SrcDir:      srcDir,
		SHA256s:     d.SHA256s,
		Counts:      d.Counts,
	}
	return d, rep, nil
}

// ToStatements converts CJBEr zone_levels into layer statements for direct PG loading.
func (d *Data) ToStatements() ([]oracle2.StatementInput, error) {
	var out []oracle2.StatementInput
	for _, zl := range d.ZoneLevels {
		vj, err := pipeline.CanonJSON([]int64{zl.MinLevel, zl.MaxLevel})
		if err != nil {
			return nil, err
		}
		eid := strconv.FormatInt(zl.UIMapID, 10)
		out = append(out, oracle2.StatementInput{
			GUID:         fmt.Sprintf("zone_level:%s:level_range:%s", eid, Layer),
			Kind:         "zone_level",
			EntityID:     eid,
			Property:     "level_range",
			ValueJSON:    vj,
			Rank:         "normal",
			Layer:        Layer,
			Source:       zl.Attribution,
			SourceCommit: TweaksCommit,
			TargetBuild:  SourceBuild,
			RetrievedAt:  d.RetrievedAt,
		})
	}
	return out, nil
}

// ImportToPG loads CJBEr annotations and writes them straight to PostgreSQL.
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
