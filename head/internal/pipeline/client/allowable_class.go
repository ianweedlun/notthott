package client

import (
	"database/sql"
	"fmt"
)

// loadAllowableClass reads ItemSparse.AllowableClass as raw signed int32 values
// (-1 stays -1). Decoding into class names happens at consumer/render time via
// recipes.DecodeClassMask, never here. When an older/minimal fixture ItemSparse
// table lacks AllowableClass, an empty map is returned so Load stays compatible.
func loadAllowableClass(db *sql.DB) (map[int64]int64, error) {
	out := make(map[int64]int64)
	if !hasColumn(db, "ItemSparse", "AllowableClass") {
		return out, nil
	}
	rows, err := db.Query(`SELECT ID, AllowableClass FROM ItemSparse WHERE AllowableClass IS NOT NULL`)
	if err != nil {
		return nil, fmt.Errorf("query ItemSparse.AllowableClass: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, mask int64
		if err := rows.Scan(&id, &mask); err != nil {
			return nil, fmt.Errorf("scan ItemSparse.AllowableClass: %w", err)
		}
		out[id] = mask
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ItemSparse.AllowableClass: %w", err)
	}
	return out, nil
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
