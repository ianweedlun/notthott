package askengine

import (
	"database/sql"
	"encoding/json"
	"os"
	"strings"
	"sync"

	_ "modernc.org/sqlite"
)

// Held layers.
//
// The 13-kind PostgreSQL statement model carries the canonical client/world
// statements, but a few layers the Python ask engine reads from the pinned held
// exports are not carried as statements (NPC spawn points and rarity, trainer
// services, item drop sources, taxi/flight path geometry, item descriptions).
// The Python head reads those same pinned files (world_conn/oracle_conn and the
// client export), so the Go ask engine reads them read-only as a fallback when
// the PG statement model does not carry the value. Paths are pinned inputs, not
// repo data; overrides are for tests.
const (
	defaultHeldOraclePath = "/home/ian/notthott-data/oracle-v1.4-2026-12-23.sqlite"
	defaultWorldPath      = "/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite"
	defaultRarePath       = "/home/ian/notthott-data/rare-annotation-c739c0ab.sqlite"
	defaultClientPath     = "/home/ian/notthott-data/wowf-1.60.1.71542.sqlite"
)

// spawnPoint is one projected NPC/object spawn (map, x, y, z).
type spawnPoint struct {
	Map int64   `json:"map"`
	X   float64 `json:"x"`
	Y   float64 `json:"y"`
	Z   float64 `json:"z"`
}

type heldLayers struct {
	oraclePath string
	worldPath  string
	rarePath   string
	clientPath string

	once  sync.Once
	orl   *sql.DB
	world *sql.DB
	rare  *sql.DB
	cli   *sql.DB
	err   error
}

func openHeldLayers() *heldLayers {
	hl := &heldLayers{
		oraclePath: os.Getenv("NOTTHOTT_HELD_SQLITE"),
		worldPath:  os.Getenv("NOTTHOTT_WORLD_SQLITE"),
		rarePath:   os.Getenv("NOTTHOTT_RARE_SQLITE"),
		clientPath: os.Getenv("NOTTHOTT_CLIENT_SQLITE"),
	}
	if hl.oraclePath == "" {
		hl.oraclePath = defaultHeldOraclePath
	}
	if hl.worldPath == "" {
		hl.worldPath = defaultWorldPath
	}
	if hl.rarePath == "" {
		hl.rarePath = defaultRarePath
	}
	if hl.clientPath == "" {
		hl.clientPath = defaultClientPath
	}
	hl.once.Do(func() {
		hl.orl, hl.err = openReadOnlySQLite(hl.oraclePath)
		if hl.err == nil {
			hl.world, hl.err = openReadOnlySQLite(hl.worldPath)
		}
		if hl.err == nil {
			hl.rare, hl.err = openReadOnlySQLite(hl.rarePath)
		}
		if hl.err == nil {
			hl.cli, hl.err = openReadOnlySQLite(hl.clientPath)
		}
	})
	return hl
}

func openReadOnlySQLite(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path+"?mode=ro")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// oracleDB returns the pinned held oracle export (npcs/objects/quests/items,
// oracle_trainer_services, oracle_item_sources, oracle_zone_levels, ...).
// nil when the file is unavailable.
func (hl *heldLayers) oracleDB() *sql.DB {
	_ = openHeldLayers()
	if hl.err != nil {
		return nil
	}
	return hl.orl
}

// clientDB returns the pinned client export (ItemSparse descriptions, AreaTable,
// UiMap/UiMapAssignment, TaxiNodes/TaxiPath/TaxiPathNode). nil when absent.
func (hl *heldLayers) clientDB() *sql.DB {
	_ = openHeldLayers()
	if hl.err != nil {
		return nil
	}
	return hl.cli
}

// parseSpawnsJSON decodes the held spawns JSON ("[{map,x,y,z},...]").
func parseSpawnsJSON(raw string) []spawnPoint {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return nil
	}
	var rawSpans []struct {
		Map *int64   `json:"map"`
		X   *float64 `json:"x"`
		Y   *float64 `json:"y"`
		Z   *float64 `json:"z"`
	}
	if err := json.Unmarshal([]byte(raw), &rawSpans); err != nil {
		return nil
	}
	out := make([]spawnPoint, 0, len(rawSpans))
	for _, s := range rawSpans {
		if s.Map == nil {
			continue
		}
		sp := spawnPoint{Map: *s.Map}
		if s.X != nil {
			sp.X = *s.X
		}
		if s.Y != nil {
			sp.Y = *s.Y
		}
		if s.Z != nil {
			sp.Z = *s.Z
		}
		out = append(out, sp)
	}
	return out
}

// npcSpawnsFromHeld returns the held spawn points for an NPC (empty when the
// NPC has no spawns or the held layer is unavailable).
func npcSpawnsFromHeld(id int64) []spawnPoint {
	hl := openHeldLayers()
	db := hl.oracleDB()
	if db == nil {
		return nil
	}
	var spawns string
	err := db.QueryRow(`SELECT spawns FROM npcs WHERE id = ?`, id).Scan(&spawns)
	if err != nil {
		return nil
	}
	return parseSpawnsJSON(spawns)
}

// npcLevelFromHeld returns the held NPC level text (level_min, falling back to
// level_max) and whether the held layer carries one.
func npcLevelFromHeld(id int64) (string, bool) {
	hl := openHeldLayers()
	db := hl.oracleDB()
	if db == nil {
		return "", false
	}
	var lo, hi sql.NullString
	err := db.QueryRow(`SELECT level_min, level_max FROM npcs WHERE id = ?`, id).Scan(&lo, &hi)
	if err != nil {
		return "", false
	}
	if lo.Valid && strings.TrimSpace(lo.String) != "" {
		return strings.TrimSpace(lo.String), true
	}
	if hi.Valid && strings.TrimSpace(hi.String) != "" {
		return strings.TrimSpace(hi.String), true
	}
	return "", false
}

// zoneNameFromHeld returns the held zone name for a zone id (client AreaTable).
func zoneNameFromHeld(zoneID int64) (string, bool) {
	hl := openHeldLayers()
	db := hl.clientDB()
	if db == nil {
		return "", false
	}
	var name string
	err := db.QueryRow(`SELECT ZoneName FROM AreaTable WHERE ID = ?`, zoneID).Scan(&name)
	if err != nil {
		return "", false
	}
	return name, true
}

// itemDescriptionFromHeld returns the client ItemSparse description for an item.
func itemDescriptionFromHeld(itemID int64) (string, bool) {
	hl := openHeldLayers()
	db := hl.clientDB()
	if db == nil {
		return "", false
	}
	var desc string
	err := db.QueryRow(`SELECT Description_lang FROM ItemSparse WHERE ID = ?`, itemID).Scan(&desc)
	if err != nil {
		return "", false
	}
	return desc, true
}

// worldDB returns the pinned world export (npcs/objects/quests/items and
// quest_relations). nil when unavailable.
func (hl *heldLayers) worldDB() *sql.DB {
	_ = openHeldLayers()
	if hl.err != nil {
		return nil
	}
	return hl.world
}

// rareDB returns the pinned rare annotation export (npc_rare_status,
// rare_npc, rare_manifest). nil when unavailable.
func (hl *heldLayers) rareDB() *sql.DB {
	_ = openHeldLayers()
	if hl.err != nil {
		return nil
	}
	return hl.rare
}

// worldNPC is a held world NPC row (name, zone, level text, spawn points).
type worldNPC struct {
	ID     int64
	Name   string
	Zone   int64
	Level  string
	Spawns []spawnPoint
}

// worldQuest is a held world quest row.
type worldQuest struct {
	ID         int64
	Title      string
	Level      int64
	Zone       int64
	Givers     []int64
	Finishers  []int64
	Objectives string
}

// parseIDList decodes a JSON array of integers (quest giver/finisher fields).
func parseIDList(raw string) []int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return nil
	}
	var ids []int64
	if err := json.Unmarshal([]byte(raw), &ids); err != nil {
		var wrapped []struct {
			ID   int64  `json:"id"`
			Kind string `json:"kind"`
		}
		if err2 := json.Unmarshal([]byte(raw), &wrapped); err2 != nil {
			return nil
		}
		for _, w := range wrapped {
			ids = append(ids, w.ID)
		}
		return ids
	}
	return ids
}

// worldNPCFromHeld returns the held NPC row (spawns included).
func worldNPCFromHeld(id int64) (worldNPC, bool) {
	hl := openHeldLayers()
	db := hl.worldDB()
	if db == nil {
		return worldNPC{}, false
	}
	var n worldNPC
	var spawns string
	err := db.QueryRow(`SELECT id, name, zone, level, spawns FROM npcs WHERE id = ?`, id).
		Scan(&n.ID, &n.Name, &n.Zone, &n.Level, &spawns)
	if err != nil {
		return worldNPC{}, false
	}
	n.Spawns = parseSpawnsJSON(spawns)
	return n, true
}

// worldQuestFromHeld returns the held quest row.
func worldQuestFromHeld(id int64) (worldQuest, bool) {
	hl := openHeldLayers()
	db := hl.worldDB()
	if db == nil {
		return worldQuest{}, false
	}
	var q worldQuest
	var givers, finishers, objectives sql.NullString
	err := db.QueryRow(`SELECT id, title, COALESCE(level,0), zone, giver_npcs, finisher_npcs, objectives
		FROM quests WHERE id = ?`, id).Scan(&q.ID, &q.Title, &q.Level, &q.Zone, &givers, &finishers, &objectives)
	if err != nil {
		return worldQuest{}, false
	}
	if givers.Valid {
		q.Givers = parseIDList(givers.String)
	}
	if finishers.Valid {
		q.Finishers = parseIDList(finishers.String)
	}
	if objectives.Valid {
		q.Objectives = objectives.String
	}
	return q, true
}

// worldObjectFromHeld returns the held object row (spawns + quest ids).
type worldObject struct {
	ID       int64
	Name     string
	Zone     int64
	Spawns   []spawnPoint
	QuestIDs []int64
}

func worldObjectFromHeld(id int64) (worldObject, bool) {
	hl := openHeldLayers()
	db := hl.worldDB()
	if db == nil {
		return worldObject{}, false
	}
	var o worldObject
	var spawns, questIDs string
	err := db.QueryRow(`SELECT id, name, zone, spawns, quest_ids FROM objects WHERE id = ?`, id).
		Scan(&o.ID, &o.Name, &o.Zone, &spawns, &questIDs)
	if err != nil {
		return worldObject{}, false
	}
	o.Spawns = parseSpawnsJSON(spawns)
	o.QuestIDs = parseIDList(questIDs)
	return o, true
}

// worldRelations returns the oriented quest edges from the held world export.
type worldEdge struct {
	From     int64
	To       int64
	Relation string
}

func worldRelations() ([]worldEdge, bool) {
	hl := openHeldLayers()
	db := hl.worldDB()
	if db == nil {
		return nil, false
	}
	rows, err := db.Query(`SELECT quest_id, relation_type, related_quest_id FROM quest_relations`)
	if err != nil {
		return nil, false
	}
	defer rows.Close()
	var out []worldEdge
	for rows.Next() {
		var frm, to int64
		var rel string
		if err := rows.Scan(&frm, &rel, &to); err != nil {
			return nil, false
		}
		out = append(out, worldEdge{From: frm, To: to, Relation: rel})
	}
	return out, true
}
