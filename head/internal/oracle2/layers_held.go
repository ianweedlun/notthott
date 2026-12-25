package oracle2

import (
	"database/sql"
	"encoding/json"
	"os"
	"strconv"
	"strings"

	_ "modernc.org/sqlite"
)

const defaultHeldOraclePath = "/home/ian/notthott-data/oracle-v1.4-2026-12-23.sqlite"

// OpenHeldOracle opens the pinned held oracle export read-only. The path follows
// NOTTHOTT_HELD_SQLITE when set, else the pinned default. A missing or
// unreadable file is returned as an error so callers can render an honest
// unavailable note rather than an empty page.
func OpenHeldOracle() (*sql.DB, error) {
	path := strings.TrimSpace(os.Getenv("NOTTHOTT_HELD_SQLITE"))
	if path == "" {
		path = defaultHeldOraclePath
	}
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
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

// TrainerIndexRow is one EG Link trainer row for the /trainers index. The
// trainer layer lives in the held oracle export (oracle_trainers /
// oracle_trainer_services), not in the statement model, so the index reads the
// held file directly and reports trainer_layer_unavailable when it is absent.
type TrainerIndexRow struct {
	NPCID         int64  `json:"npc_id"`
	Name          string `json:"name"`
	TrainerType   string `json:"trainer_type"`
	Tradeskill    bool   `json:"tradeskill"`
	ServicesCount int64  `json:"services_count"`
	PositionsCnt  int64  `json:"positions_count"`
	Players       *int64 `json:"players"`
	LastSeen      string `json:"last_seen"`
	Layer         string `json:"layer"`
}

// QueryTrainersIndex returns one page of the EG Link trainer index and the full
// total. It reports an error when the held oracle is missing or the layer
// tables are unreadable (the caller renders trainer_layer_unavailable).
func QueryTrainersIndex(page, pageSize int) ([]TrainerIndexRow, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 50
	}
	db, err := OpenHeldOracle()
	if err != nil {
		return nil, 0, err
	}
	defer db.Close()

	var total int64
	if err := db.QueryRow(`SELECT count(*) FROM oracle_trainers`).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return nil, 0, nil
	}

	// positions per npc from the held JSON column; the layer is small, so one
	// extra pass keeps the page query simple and the count honest.
	posCounts := map[int64]int64{}
	if prows, err := db.Query(`SELECT npc_id, positions_json FROM oracle_trainers`); err == nil {
		for prows.Next() {
			var id int64
			var raw sql.NullString
			if err := prows.Scan(&id, &raw); err == nil {
				if n := countJSONArray(raw.String); n > 0 {
					posCounts[id] = n
				}
			}
		}
		prows.Close()
	}

	rows, err := db.Query(`
SELECT npc_id,
       COALESCE(name_oracle, ''),
       COALESCE(trainer_type, -1),
       COALESCE(tradeskill, 0),
       COALESCE(services_count, 0),
       COALESCE(sources_players, -1),
       COALESCE(last_seen, '')
FROM oracle_trainers
ORDER BY npc_id
LIMIT ? OFFSET ?`, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]TrainerIndexRow, 0, pageSize)
	for rows.Next() {
		var (
			id          int64
			name        string
			trainerType int64
			tradeskill  int64
			services    int64
			players     int64
			lastSeen    string
		)
		if err := rows.Scan(&id, &name, &trainerType, &tradeskill, &services, &players, &lastSeen); err != nil {
			return nil, 0, err
		}
		row := TrainerIndexRow{
			NPCID:         id,
			Name:          name,
			ServicesCount: services,
			PositionsCnt:  posCounts[id],
			LastSeen:      lastSeen,
			Layer:         "world:eglink",
		}
		if trainerType >= 0 {
			row.TrainerType = strconv.FormatInt(trainerType, 10)
		}
		row.Tradeskill = tradeskill != 0
		if players >= 0 {
			v := players
			row.Players = &v
		}
		out = append(out, row)
	}
	return out, total, rows.Err()
}

// countJSONArray returns len(arr) for a JSON array text, else 0. It never
// panics on malformed or empty input.
func countJSONArray(raw string) int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return 0
	}
	var arr []json.RawMessage
	if err := json.Unmarshal([]byte(raw), &arr); err != nil {
		return 0
	}
	return int64(len(arr))
}

// QueryTrainerRecord returns one held-oracle trainer row by npc_id (or nil
// when the npc is not in the layer). It mirrors QueryTrainersIndex's projection
// so the API detail route and the index agree.
func QueryTrainerRecord(npcID int64) (*TrainerIndexRow, error) {
	db, err := OpenHeldOracle()
	if err != nil {
		return nil, err
	}
	defer db.Close()

	posCounts := map[int64]int64{}
	if prows, err := db.Query(`SELECT npc_id, positions_json FROM oracle_trainers`); err == nil {
		for prows.Next() {
			var id int64
			var raw sql.NullString
			if err := prows.Scan(&id, &raw); err == nil {
				if n := countJSONArray(raw.String); n > 0 {
					posCounts[id] = n
				}
			}
		}
		prows.Close()
	}

	var (
		id          int64
		name        string
		trainerType int64
		tradeskill  int64
		services    int64
		players     int64
		lastSeen    sql.NullString
	)
	err = db.QueryRow(`SELECT npc_id,
       COALESCE(name_oracle, ''),
       COALESCE(trainer_type, -1),
       COALESCE(tradeskill, 0),
       COALESCE(services_count, 0),
       COALESCE(sources_players, -1),
       COALESCE(last_seen, '')
	FROM oracle_trainers WHERE npc_id = ?`, npcID).
		Scan(&id, &name, &trainerType, &tradeskill, &services, &players, &lastSeen)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	row := TrainerIndexRow{
		NPCID:         id,
		Name:          name,
		ServicesCount: services,
		PositionsCnt:  posCounts[id],
		Layer:         "world:eglink",
	}
	if trainerType >= 0 {
		row.TrainerType = strconv.FormatInt(trainerType, 10)
	}
	row.Tradeskill = tradeskill != 0
	if players >= 0 {
		v := players
		row.Players = &v
	}
	if lastSeen.Valid {
		row.LastSeen = lastSeen.String
	}
	return &row, nil
}
