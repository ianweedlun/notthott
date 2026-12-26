package spell

import (
	"database/sql"
	"fmt"
)

// baseFacts holds optional client lookup values for one spell. Nil means the
// corresponding index/row was absent (or the source table/column was absent in
// a minimal fixture) and must NOT be emitted as an invented 0.
type baseFacts struct {
	castTimeMS    *int64
	rangeMinYards *float64
	rangeMaxYards *float64
	durationMS    *int64
	cooldownMS    *int64
	gcdMS         *int64
}

func hasColumn(db *sql.DB, table, col string) bool {
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notNull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
			return false
		}
		if name == col {
			return true
		}
	}
	return false
}

// loadBaseFacts joins SpellMisc (DifficultyID = 0 only) to SpellCastTimes,
// SpellRange and SpellDuration, and joins SpellCooldowns (DifficultyID = 0) by
// SpellID. It never creates new spell IDs: callers only copy entries onto
// SpellRows already present in the Spell/SpellName universe.
func loadBaseFacts(db *sql.DB) (map[int64]baseFacts, error) {
	out := make(map[int64]baseFacts)

	if hasTable(db, "SpellMisc") &&
		hasColumn(db, "SpellMisc", "DifficultyID") &&
		hasColumn(db, "SpellMisc", "CastingTimeIndex") &&
		hasColumn(db, "SpellMisc", "DurationIndex") &&
		hasColumn(db, "SpellMisc", "RangeIndex") {
		castTimes := make(map[int64]int64)
		if hasTable(db, "SpellCastTimes") {
			rows, err := db.Query(`SELECT ID, Base FROM SpellCastTimes`)
			if err != nil {
				return nil, fmt.Errorf("query SpellCastTimes: %w", err)
			}
			for rows.Next() {
				var id, base sql.NullInt64
				if err := rows.Scan(&id, &base); err != nil {
					rows.Close()
					return nil, fmt.Errorf("scan SpellCastTimes: %w", err)
				}
				if id.Valid && base.Valid {
					castTimes[id.Int64] = base.Int64
				}
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return nil, err
			}
			rows.Close()
		}

		type rngPair struct {
			min, max sql.NullFloat64
		}
		ranges := make(map[int64]rngPair)
		if hasTable(db, "SpellRange") {
			rows, err := db.Query(`SELECT ID, RangeMin_0, RangeMax_0 FROM SpellRange`)
			if err != nil {
				return nil, fmt.Errorf("query SpellRange: %w", err)
			}
			for rows.Next() {
				var id sql.NullInt64
				var mn, mx sql.NullFloat64
				if err := rows.Scan(&id, &mn, &mx); err != nil {
					rows.Close()
					return nil, fmt.Errorf("scan SpellRange: %w", err)
				}
				if id.Valid {
					ranges[id.Int64] = rngPair{min: mn, max: mx}
				}
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return nil, err
			}
			rows.Close()
		}

		durations := make(map[int64]int64)
		if hasTable(db, "SpellDuration") {
			rows, err := db.Query(`SELECT ID, Duration FROM SpellDuration`)
			if err != nil {
				return nil, fmt.Errorf("query SpellDuration: %w", err)
			}
			for rows.Next() {
				var id, dur sql.NullInt64
				if err := rows.Scan(&id, &dur); err != nil {
					rows.Close()
					return nil, fmt.Errorf("scan SpellDuration: %w", err)
				}
				if id.Valid && dur.Valid {
					durations[id.Int64] = dur.Int64
				}
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return nil, err
			}
			rows.Close()
		}

		rows, err := db.Query(`SELECT SpellID, CastingTimeIndex, DurationIndex, RangeIndex FROM SpellMisc WHERE DifficultyID = 0 ORDER BY SpellID, ID`)
		if err != nil {
			return nil, fmt.Errorf("query SpellMisc base facts: %w", err)
		}
		seen := make(map[int64]bool)
		for rows.Next() {
			var sid sql.NullInt64
			var ctIdx, durIdx, rngIdx sql.NullInt64
			if err := rows.Scan(&sid, &ctIdx, &durIdx, &rngIdx); err != nil {
				rows.Close()
				return nil, fmt.Errorf("scan SpellMisc base facts: %w", err)
			}
			if !sid.Valid || seen[sid.Int64] {
				continue
			}
			seen[sid.Int64] = true
			bf := out[sid.Int64]
			if ctIdx.Valid && ctIdx.Int64 != 0 {
				if base, ok := castTimes[ctIdx.Int64]; ok {
					v := base
					bf.castTimeMS = &v
				}
			}
			if durIdx.Valid && durIdx.Int64 != 0 {
				if dur, ok := durations[durIdx.Int64]; ok {
					// Emit SpellDuration.Duration verbatim: for the 3 export rows
					// pointing at SpellDuration ID 187 the client value is 0.
					v := dur
					bf.durationMS = &v
				}
			}
			if rngIdx.Valid && rngIdx.Int64 != 0 {
				if rp, ok := ranges[rngIdx.Int64]; ok {
					if rp.min.Valid {
						v := rp.min.Float64
						bf.rangeMinYards = &v
					}
					if rp.max.Valid {
						v := rp.max.Float64
						bf.rangeMaxYards = &v
					}
				}
			}
			out[sid.Int64] = bf
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}

	if hasTable(db, "SpellCooldowns") &&
		hasColumn(db, "SpellCooldowns", "DifficultyID") &&
		hasColumn(db, "SpellCooldowns", "SpellID") &&
		hasColumn(db, "SpellCooldowns", "RecoveryTime") &&
		hasColumn(db, "SpellCooldowns", "StartRecoveryTime") {
		rows, err := db.Query(`SELECT SpellID, RecoveryTime, StartRecoveryTime FROM SpellCooldowns WHERE DifficultyID = 0 ORDER BY SpellID, ID`)
		if err != nil {
			return nil, fmt.Errorf("query SpellCooldowns: %w", err)
		}
		seen := make(map[int64]bool)
		for rows.Next() {
			var sid, rec, gcd sql.NullInt64
			if err := rows.Scan(&sid, &rec, &gcd); err != nil {
				rows.Close()
				return nil, fmt.Errorf("scan SpellCooldowns: %w", err)
			}
			if !sid.Valid || seen[sid.Int64] {
				continue
			}
			seen[sid.Int64] = true
			bf := out[sid.Int64]
			if rec.Valid {
				v := rec.Int64
				bf.cooldownMS = &v
			}
			if gcd.Valid {
				v := gcd.Int64
				bf.gcdMS = &v
			}
			out[sid.Int64] = bf
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}

	return out, nil
}
