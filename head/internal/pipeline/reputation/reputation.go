// Package reputation synthesizes canonical reputation entities and statements
// (the reputation hub projection over client Faction records and quest
// reputation_rewards).
package reputation

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pipeline"
	"github.com/ianweedlun/notthott/head/internal/pipeline/faction"
	"github.com/ianweedlun/notthott/head/internal/pipeline/questie"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "modernc.org/sqlite"
)

const (
	DefaultClientDB = "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite"
	DefaultBuild    = "1.60.1.71619"
	LayerClient     = "client"
	LayerWorldQ     = "world:questie"
	LayerDerived    = "derived"
)

// reputationBuildForLayer pins world:questie aggregate rows to the QuestieDB
// source build; client and derived rows use the model target build.
func reputationBuildForLayer(layer, fallback string) string {
	if layer == LayerWorldQ {
		return questie.TargetBuild
	}
	return fallback
}

// Options configures reputation statement synthesis.
type Options struct {
	ClientDB    string
	TargetBuild string
}

// RepQuestEntry is one quest granting reputation for a faction.
type RepQuestEntry struct {
	ID       int64   `json:"id"`
	Title    *string `json:"title,omitempty"`
	Level    *int64  `json:"level,omitempty"`
	ZoneID   *int64  `json:"zone_id,omitempty"`
	Amount   float64 `json:"amount"`
	Conflict bool    `json:"conflict"`
	InClient bool    `json:"in_client"`
}

type repPair struct {
	Faction int64   `json:"faction"`
	Amount  float64 `json:"amount"`
}

func parseRepPairs(vj string) []repPair {
	var rawStr string
	if err := json.Unmarshal([]byte(vj), &rawStr); err == nil && rawStr != "" {
		var pairs []repPair
		if err := json.Unmarshal([]byte(rawStr), &pairs); err == nil {
			return pairs
		}
	}
	var pairs []repPair
	if err := json.Unmarshal([]byte(vj), &pairs); err == nil {
		return pairs
	}
	return nil
}

// BuildStatements reads the pinned client SQLite and quest statements and
// returns canonical Wikibase statements for kind='reputation'.
func BuildStatements(opts Options, questStmts []oracle2.StatementInput) ([]oracle2.StatementInput, error) {
	clientPath := opts.ClientDB
	if clientPath == "" {
		clientPath = DefaultClientDB
	}
	targetBuild := opts.TargetBuild
	if targetBuild == "" {
		targetBuild = DefaultBuild
	}

	cdb, err := sql.Open("sqlite", clientPath+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("open client db: %w", err)
	}
	defer cdb.Close()

	type fRow struct {
		ID     int64
		Name   *string
		RepIdx *int64
	}
	var factions []fRow
	rows, err := cdb.Query(`SELECT ID, Name_lang, ReputationIndex FROM Faction ORDER BY ID ASC`)
	if err != nil {
		return nil, fmt.Errorf("query Faction: %w", err)
	}
	for rows.Next() {
		var r fRow
		var name sql.NullString
		var repIdx sql.NullInt64
		if err := rows.Scan(&r.ID, &name, &repIdx); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan Faction: %w", err)
		}
		if name.Valid && name.String != "" {
			s := name.String
			r.Name = &s
		}
		if repIdx.Valid {
			v := repIdx.Int64
			r.RepIdx = &v
		}
		factions = append(factions, r)
	}
	rows.Close()

	questV2 := make(map[int64]bool)
	if qRows, err := cdb.Query(`SELECT ID FROM QuestV2`); err == nil {
		for qRows.Next() {
			var qid int64
			if err := qRows.Scan(&qid); err == nil {
				questV2[qid] = true
			}
		}
		qRows.Close()
	}

	// Index quest metadata & conflicts from questStmts
	questTitles := make(map[int64]string)
	questLevels := make(map[int64]int64)
	questZones := make(map[int64]int64)
	conflictQuests := make(map[int64]bool)
	for _, s := range questStmts {
		if s.Kind != "quest" {
			continue
		}
		qid, err := strconv.ParseInt(s.EntityID, 10, 64)
		if err != nil {
			continue
		}
		if s.Property == "reputation_rewards" && strings.Contains(s.GUID, ":c") {
			conflictQuests[qid] = true
			continue
		}
		if !strings.HasSuffix(s.GUID, ":1") {
			continue
		}
		switch s.Property {
		case "title":
			var t string
			if json.Unmarshal([]byte(s.ValueJSON), &t) == nil && t != "" {
				questTitles[qid] = t
			}
		case "level":
			var lvl int64
			if json.Unmarshal([]byte(s.ValueJSON), &lvl) == nil {
				questLevels[qid] = lvl
			}
		case "zone":
			var z int64
			if json.Unmarshal([]byte(s.ValueJSON), &z) == nil {
				questZones[qid] = z
			}
		}
	}

	repQuestsByFaction := make(map[int64][]RepQuestEntry)
	for _, s := range questStmts {
		if s.Kind != "quest" || s.Property != "reputation_rewards" || !strings.HasSuffix(s.GUID, ":1") {
			continue
		}
		qid, err := strconv.ParseInt(s.EntityID, 10, 64)
		if err != nil {
			continue
		}
		pairs := parseRepPairs(s.ValueJSON)
		for _, p := range pairs {
			var titlePtr *string
			if t, ok := questTitles[qid]; ok {
				tc := t
				titlePtr = &tc
			}
			var lvlPtr *int64
			if l, ok := questLevels[qid]; ok {
				lc := l
				lvlPtr = &lc
			}
			var zonePtr *int64
			if z, ok := questZones[qid]; ok {
				zc := z
				zonePtr = &zc
			}
			repQuestsByFaction[p.Faction] = append(repQuestsByFaction[p.Faction], RepQuestEntry{
				ID:       qid,
				Title:    titlePtr,
				Level:    lvlPtr,
				ZoneID:   zonePtr,
				Amount:   p.Amount,
				Conflict: conflictQuests[qid],
				InClient: questV2[qid],
			})
		}
	}
	for fid, list := range repQuestsByFaction {
		sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
		repQuestsByFaction[fid] = list
	}

	repAgg := faction.AggregateQuestRep(questStmts)

	var stmts []oracle2.StatementInput
	addStmt := func(id int64, prop string, val any, layer, src string) error {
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
		stmts = append(stmts, oracle2.StatementInput{
			GUID:        fmt.Sprintf("reputation:%s:%s:1", eid, prop),
			Kind:        "reputation",
			EntityID:    eid,
			Property:    prop,
			ValueJSON:   vj,
			Rank:        "normal",
			Layer:       layer,
			Source:      srcArg,
			TargetBuild: reputationBuildForLayer(layer, targetBuild),
		})
		return nil
	}

	for _, f := range factions {
		if f.Name != nil {
			_ = addStmt(f.ID, "name", *f.Name, LayerClient, "client:Faction.Name_lang")
		}
		_ = addStmt(f.ID, "faction_id", f.ID, LayerClient, "client:Faction.ID")
		if f.RepIdx != nil {
			_ = addStmt(f.ID, "reputation_index", *f.RepIdx, LayerClient, "client:Faction.ReputationIndex")
		}
		agg := repAgg[f.ID]
		_ = addStmt(f.ID, "rep_quest_count", agg.QuestCount, LayerWorldQ, "oracle:quests.reputation_rewards")
		_ = addStmt(f.ID, "rep_pair_count", agg.PairCount, LayerWorldQ, "oracle:quests.reputation_rewards")
		_ = addStmt(f.ID, "conflict_quest_count", agg.ConflictCount, LayerDerived, "derived: oracle_conflicts (field=reputation_rewards) grouped by faction")
		if rqs := repQuestsByFaction[f.ID]; len(rqs) > 0 {
			_ = addStmt(f.ID, "rep_quests", rqs, LayerWorldQ, "oracle:quests.reputation_rewards")
		}
	}

	return stmts, nil
}

// ImportPG builds reputation statements and upserts them directly into PostgreSQL.
func ImportPG(ctx context.Context, pool *pgxpool.Pool, opts Options, questStmts []oracle2.StatementInput) (int64, error) {
	stmts, err := BuildStatements(opts, questStmts)
	if err != nil {
		return 0, err
	}
	return oracle2.UpsertLayerStatements(ctx, pool, LayerWorldQ, stmts)
}
