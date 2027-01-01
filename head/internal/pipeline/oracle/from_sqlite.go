package oracle

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	oracle2 "github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "modernc.org/sqlite"
)

var importEntityTables = []struct{ table, kind string }{
	{"items", "item"},
	{"npcs", "npc"},
	{"objects", "object"},
	{"quests", "quest"},
}

type importColPair struct {
	valIdx int
	srcIdx int
	prop   string
}

func importMarshalJSON(v any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}

func importAnyToString(v any) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	default:
		return fmt.Sprint(x)
	}
}

func importNullableString(v any) any {
	if v == nil {
		return nil
	}
	s := importAnyToString(v)
	if s == "" {
		return nil
	}
	return s
}

func importReadTargetBuild(sq *sql.DB) string {
	var v sql.NullString
	if err := sq.QueryRow("SELECT value FROM oracle_meta WHERE key = 'rare_target_build'").Scan(&v); err == nil && v.Valid && v.String != "" {
		return v.String
	}
	if err := sq.QueryRow("SELECT value FROM oracle_meta WHERE key = 'build'").Scan(&v); err == nil && v.Valid && v.String != "" {
		return v.String
	}
	return ""
}

// LoadFromSQLite extracts base and conflict statements from the staging
// SQLite database at sqlitePath and bulk-loads them into PostgreSQL via
// oracle2.LoadFromSQLiteRows.
func LoadFromSQLite(ctx context.Context, pool *pgxpool.Pool, sqlitePath string) (oracle2.LoadStats, error) {
	var stats oracle2.LoadStats

	sq, err := sql.Open("sqlite", sqlitePath+"?mode=ro")
	if err != nil {
		return stats, fmt.Errorf("open sqlite: %w", err)
	}
	defer sq.Close()

	targetBuild := importReadTargetBuild(sq)
	stats.TargetBuild = targetBuild

	stmtRows := make([][]any, 0, 350000)
	qualRows := make([][]any, 0, 6000)

	// 1. Base statement per (table column, non-null value)
	for _, et := range importEntityTables {
		rows, err := sq.Query(fmt.Sprintf("SELECT * FROM %s ORDER BY id", et.table))
		if err != nil {
			return stats, fmt.Errorf("query %s: %w", et.table, err)
		}
		cols, err := rows.Columns()
		if err != nil {
			rows.Close()
			return stats, fmt.Errorf("columns %s: %w", et.table, err)
		}
		colIdx := make(map[string]int, len(cols))
		for i, c := range cols {
			colIdx[c] = i
		}
		idIdx, ok := colIdx["id"]
		if !ok {
			rows.Close()
			return stats, fmt.Errorf("table %s missing id column", et.table)
		}
		var pairs []importColPair
		for i, c := range cols {
			if srcI, hasSrc := colIdx[c+"_src"]; hasSrc {
				pairs = append(pairs, importColPair{valIdx: i, srcIdx: srcI, prop: c})
			} else if c == "icon_id" {
				if srcI, hasSrc := colIdx["icon_src"]; hasSrc {
					pairs = append(pairs, importColPair{valIdx: i, srcIdx: srcI, prop: c})
				}
			}
		}

		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}

		for rows.Next() {
			if err := rows.Scan(ptrs...); err != nil {
				rows.Close()
				return stats, fmt.Errorf("scan %s: %w", et.table, err)
			}
			eid := importAnyToString(vals[idIdx])
			for _, p := range pairs {
				if vals[p.valIdx] == nil {
					continue
				}
				vj, err := importMarshalJSON(vals[p.valIdx])
				if err != nil {
					rows.Close()
					return stats, fmt.Errorf("marshal %s.%s: %w", et.table, p.prop, err)
				}
				guid := fmt.Sprintf("%s:%s:%s:1", et.kind, eid, p.prop)
				stmtRows = append(stmtRows, []any{
					guid,
					et.kind,
					eid,
					p.prop,
					vj,
					"normal",
					"client",
					importNullableString(vals[p.srcIdx]),
					nil,
					targetBuild,
					nil,
				})
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return stats, fmt.Errorf("iterate %s: %w", et.table, err)
		}
		rows.Close()
	}

	// 2. Canonical conflict mapping per oracle_conflicts row:
	//    guid = <kind>:<id>:<property>:c<N>
	//    value_json = other_value (canonical JSON)
	//    layer = other_layer
	//    rank = normal
	//    source / source_commit / retrieved_at = NULL
	//    target_build = oracle_meta build
	//    qualifier: conflict_with_layer = chosen_layer (JSON string)
	type conflictKey struct {
		kind string
		eid  string
		prop string
	}
	conflictSeq := make(map[conflictKey]int)
	cRows, err := sq.Query(`
SELECT kind, entity_id, field, chosen_layer, other_layer, other_value
  FROM oracle_conflicts
 ORDER BY rowid`)
	if err != nil {
		return stats, fmt.Errorf("query oracle_conflicts: %w", err)
	}
	for cRows.Next() {
		var kind, prop, chosenLayer, otherLayer string
		var eidInt int64
		var otherVal sql.NullString
		if err := cRows.Scan(&kind, &eidInt, &prop, &chosenLayer, &otherLayer, &otherVal); err != nil {
			cRows.Close()
			return stats, fmt.Errorf("scan oracle_conflicts: %w", err)
		}
		eid := fmt.Sprint(eidInt)
		k := conflictKey{kind: kind, eid: eid, prop: prop}
		conflictSeq[k]++
		guid := fmt.Sprintf("%s:%s:%s:c%d", kind, eid, prop, conflictSeq[k])

		var ov any
		if otherVal.Valid {
			ov = otherVal.String
		}
		vj, err := importMarshalJSON(ov)
		if err != nil {
			cRows.Close()
			return stats, fmt.Errorf("marshal other_value: %w", err)
		}
		stmtRows = append(stmtRows, []any{
			guid,
			kind,
			eid,
			prop,
			vj,
			"normal",
			otherLayer,
			nil,
			nil,
			targetBuild,
			nil,
		})

		qvj, err := importMarshalJSON(chosenLayer)
		if err != nil {
			cRows.Close()
			return stats, fmt.Errorf("marshal chosen_layer: %w", err)
		}
		qualRows = append(qualRows, []any{
			guid,
			"conflict_with_layer",
			qvj,
		})
	}
	if err := cRows.Err(); err != nil {
		cRows.Close()
		return stats, fmt.Errorf("iterate oracle_conflicts: %w", err)
	}
	cRows.Close()

	return oracle2.LoadFromSQLiteRows(ctx, pool, targetBuild, stmtRows, qualRows)
}
