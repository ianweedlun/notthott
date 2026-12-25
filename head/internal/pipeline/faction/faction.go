// Package faction synthesizes canonical faction entities and statements from
// the pinned client export (Faction, FactionTemplate, FactionGroup, ItemSparse)
// and quest reputation_rewards statements.
package faction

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

// factionBuildForLayer pins world:questie aggregate rows to the QuestieDB
// source build; client and derived rows use the model target build.
func factionBuildForLayer(layer, fallback string) string {
	if layer == LayerWorldQ {
		return questie.TargetBuild
	}
	return fallback
}

// internalTemplateIDs matches server.py REP_INTERNAL_IDS.
var internalTemplateIDs = map[int64]bool{
	1: true, 2: true, 3: true, 4: true, 5: true, 6: true, 7: true, 8: true, 9: true,
	14: true, 2794: true, 2795: true,
}

// Options configures faction statement synthesis.
type Options struct {
	ClientDB    string
	TargetBuild string
}

// TemplateGroup represents one FactionTemplate row's group resolution.
type TemplateGroup struct {
	TemplateID   *int64  `json:"template_id"`
	FactionGroup int64   `json:"faction_group"`
	GroupName    *string `json:"group_name"`
	Resolved     bool    `json:"resolved"`
}

// ItemLink represents an ItemSparse row with MinFactionID pointing to this faction.
type ItemLink struct {
	ID   int64   `json:"id"`
	Name *string `json:"name"`
}

// RepQuestAgg holds per-faction quest reputation aggregates.
type RepQuestAgg struct {
	QuestCount    int64
	PairCount     int64
	ConflictCount int64
}

type factionRow struct {
	ID               int64
	Name             *string
	Description      *string
	DescriptionState string
	ReputationIndex  *int64
	ParentID         int64
	Expansion        *int64
	FriendshipRepID  *int64
	RenownFactionID  *int64
	ParagonFactionID *int64
}

type repPair struct {
	Faction int64   `json:"faction"`
	Amount  float64 `json:"amount"`
}

// AggregateQuestRep computes per-faction reputation quest counts from quest statements.
func AggregateQuestRep(stmts []oracle2.StatementInput) map[int64]RepQuestAgg {
	conflictQuests := make(map[string]bool)
	for _, s := range stmts {
		if s.Kind == "quest" && s.Property == "reputation_rewards" && strings.Contains(s.GUID, ":c") {
			conflictQuests[s.EntityID] = true
		}
	}

	out := make(map[int64]RepQuestAgg)
	for _, s := range stmts {
		if s.Kind != "quest" || s.Property != "reputation_rewards" || !strings.HasSuffix(s.GUID, ":1") {
			continue
		}
		pairs := parseRepPairs(s.ValueJSON)
		if len(pairs) == 0 {
			continue
		}
		isConflict := conflictQuests[s.EntityID]
		seenFaction := make(map[int64]bool, len(pairs))
		for _, p := range pairs {
			agg := out[p.Faction]
			agg.PairCount++
			if !seenFaction[p.Faction] {
				seenFaction[p.Faction] = true
				agg.QuestCount++
				if isConflict {
					agg.ConflictCount++
				}
			}
			out[p.Faction] = agg
		}
	}
	return out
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

// BuildStatements reads the pinned client SQLite and quest statements and returns
// canonical Wikibase statements for kind='faction'.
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

	// 1. Faction
	var factions []factionRow
	factionNames := make(map[int64]string)
	rows, err := cdb.Query(`
		SELECT ID, Name_lang, Description_lang, ReputationIndex, ParentFactionID,
		       Expansion, FriendshipRepID, RenownFactionID, ParagonFactionID
		FROM Faction
		ORDER BY ID ASC`)
	if err != nil {
		return nil, fmt.Errorf("query Faction: %w", err)
	}
	for rows.Next() {
		var r factionRow
		var name, desc sql.NullString
		var repIdx, parent, exp, friend, renown, paragon sql.NullInt64
		if err := rows.Scan(&r.ID, &name, &desc, &repIdx, &parent, &exp, &friend, &renown, &paragon); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan Faction: %w", err)
		}
		if name.Valid && name.String != "" {
			s := name.String
			r.Name = &s
			factionNames[r.ID] = s
		}
		if !desc.Valid {
			r.DescriptionState = "missing"
		} else if desc.String == "" {
			s := ""
			r.Description = &s
			r.DescriptionState = "empty"
		} else {
			s := desc.String
			r.Description = &s
			r.DescriptionState = "present"
		}
		if repIdx.Valid {
			v := repIdx.Int64
			r.ReputationIndex = &v
		}
		if parent.Valid {
			r.ParentID = parent.Int64
		}
		if exp.Valid {
			v := exp.Int64
			r.Expansion = &v
		}
		if friend.Valid {
			v := friend.Int64
			r.FriendshipRepID = &v
		}
		if renown.Valid {
			v := renown.Int64
			r.RenownFactionID = &v
		}
		if paragon.Valid {
			v := paragon.Int64
			r.ParagonFactionID = &v
		}
		factions = append(factions, r)
	}
	rows.Close()

	// 2. FactionGroup
	groupNames := make(map[int64]string)
	if gRows, err := cdb.Query(`SELECT ID, Name_lang, InternalName FROM FactionGroup`); err == nil {
		for gRows.Next() {
			var gid int64
			var n1, n2 sql.NullString
			if err := gRows.Scan(&gid, &n1, &n2); err == nil {
				if n1.Valid && n1.String != "" {
					groupNames[gid] = n1.String
				} else if n2.Valid && n2.String != "" {
					groupNames[gid] = n2.String
				}
			}
		}
		gRows.Close()
	}

	// 3. FactionTemplate
	templateCounts := make(map[int64]int64)
	templateGroups := make(map[int64][]TemplateGroup)
	if tRows, err := cdb.Query(`SELECT ID, Faction, FactionGroup FROM FactionTemplate WHERE Faction > 0 ORDER BY ID ASC`); err == nil {
		for tRows.Next() {
			var tid, fid, gid int64
			if err := tRows.Scan(&tid, &fid, &gid); err == nil {
				templateCounts[fid]++
				_, hasName := groupNames[gid]
				resolved := hasName && gid >= 1 && gid <= 4
				var gn *string
				if resolved {
					s := groupNames[gid]
					gn = &s
				}
				t := tid
				templateGroups[fid] = append(templateGroups[fid], TemplateGroup{
					TemplateID:   &t,
					FactionGroup: gid,
					GroupName:    gn,
					Resolved:     resolved,
				})
			}
		}
		tRows.Close()
	}

	// 4. ItemSparse.MinFactionID
	itemLinkCounts := make(map[int64]int64)
	itemLinks := make(map[int64][]ItemLink)
	if iRows, err := cdb.Query(`SELECT ID, MinFactionID, Display_lang FROM ItemSparse WHERE MinFactionID > 0 ORDER BY ID ASC`); err == nil {
		for iRows.Next() {
			var iid, fid int64
			var disp sql.NullString
			if err := iRows.Scan(&iid, &fid, &disp); err == nil {
				itemLinkCounts[fid]++
				var dn *string
				if disp.Valid && disp.String != "" {
					s := disp.String
					dn = &s
				}
				itemLinks[fid] = append(itemLinks[fid], ItemLink{ID: iid, Name: dn})
			}
		}
		iRows.Close()
	}

	repAgg := AggregateQuestRep(questStmts)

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
			GUID:        fmt.Sprintf("faction:%s:%s:1", eid, prop),
			Kind:        "faction",
			EntityID:    eid,
			Property:    prop,
			ValueJSON:   vj,
			Rank:        "normal",
			Layer:       layer,
			Source:      srcArg,
			TargetBuild: factionBuildForLayer(layer, targetBuild),
		})
		return nil
	}

	sort.Slice(factions, func(i, j int) bool { return factions[i].ID < factions[j].ID })
	for _, f := range factions {
		if f.Name != nil {
			_ = addStmt(f.ID, "name", *f.Name, LayerClient, "client:Faction.Name_lang")
		}
		if f.Description != nil {
			_ = addStmt(f.ID, "description", *f.Description, LayerClient, "client:Faction.Description_lang")
		}
		_ = addStmt(f.ID, "description_state", f.DescriptionState, LayerClient, "client:Faction.Description_lang")
		if f.ReputationIndex != nil {
			_ = addStmt(f.ID, "reputation_index", *f.ReputationIndex, LayerClient, "client:Faction.ReputationIndex")
		}
		_ = addStmt(f.ID, "parent_id", f.ParentID, LayerClient, "client:Faction.ParentFactionID")
		if f.ParentID > 0 {
			if pname, ok := factionNames[f.ParentID]; ok {
				_ = addStmt(f.ID, "parent_name", pname, LayerDerived, "derived: client Faction.Name_lang names for ParentFactionID")
			}
		}
		_ = addStmt(f.ID, "template_rows", templateCounts[f.ID], LayerClient, "client:FactionTemplate.Faction")
		_ = addStmt(f.ID, "item_link_rows", itemLinkCounts[f.ID], LayerClient, "client:ItemSparse.MinFactionID")
		agg := repAgg[f.ID]
		_ = addStmt(f.ID, "rep_quest_count", agg.QuestCount, LayerWorldQ, "oracle:quests.reputation_rewards")
		_ = addStmt(f.ID, "rep_pair_count", agg.PairCount, LayerWorldQ, "oracle:quests.reputation_rewards")
		_ = addStmt(f.ID, "conflict_quest_count", agg.ConflictCount, LayerDerived, "derived: oracle_conflicts (field=reputation_rewards) grouped by faction")
		_ = addStmt(f.ID, "internal_template", internalTemplateIDs[f.ID], LayerDerived, "derived: internal template id set")
		if f.Expansion != nil {
			_ = addStmt(f.ID, "expansion", *f.Expansion, LayerClient, "client:Faction.Expansion")
		}
		if f.FriendshipRepID != nil {
			_ = addStmt(f.ID, "friendship_rep_id", *f.FriendshipRepID, LayerClient, "client:Faction.FriendshipRepID")
		}
		if f.RenownFactionID != nil {
			_ = addStmt(f.ID, "renown_faction_id", *f.RenownFactionID, LayerClient, "client:Faction.RenownFactionID")
		}
		if f.ParagonFactionID != nil {
			_ = addStmt(f.ID, "paragon_faction_id", *f.ParagonFactionID, LayerClient, "client:Faction.ParagonFactionID")
		}
		if tgs := templateGroups[f.ID]; len(tgs) > 0 {
			_ = addStmt(f.ID, "template_groups", tgs, LayerClient, "client:FactionTemplate.FactionGroup")
		}
		if ils := itemLinks[f.ID]; len(ils) > 0 {
			_ = addStmt(f.ID, "item_links", ils, LayerClient, "client:ItemSparse.MinFactionID")
		}
	}

	return stmts, nil
}

// ImportPG builds faction statements and upserts them directly into PostgreSQL.
func ImportPG(ctx context.Context, pool *pgxpool.Pool, opts Options, questStmts []oracle2.StatementInput) (int64, error) {
	stmts, err := BuildStatements(opts, questStmts)
	if err != nil {
		return 0, err
	}
	return oracle2.UpsertLayerStatements(ctx, pool, LayerClient, stmts)
}
