package oracle2

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
)

// EntityByID looks up a single per-record diff verdict row by kind and exact
// entity_id. Returns (nil, nil) when no row matches.
func (s *DiffStore) EntityByID(kind, entityID string) (*DiffEntityRow, error) {
	var eid, verdictStr, fieldsJSON sql.NullString
	err := s.db.QueryRow(
		`SELECT entity_id, verdict, changed_fields_json FROM diff_entity WHERE kind = ? AND entity_id = ? ORDER BY rowid LIMIT 1`,
		kind, entityID,
	).Scan(&eid, &verdictStr, &fieldsJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query diff_entity by id: %w", err)
	}
	var fields map[string]any
	if err := json.Unmarshal([]byte(fieldsJSON.String), &fields); err != nil {
		fields = map[string]any{}
	}
	names := make([]string, 0, len(fields))
	for k := range fields {
		names = append(names, k)
	}
	sort.Strings(names)
	return &DiffEntityRow{
		Kind:          kind,
		EntityID:      eid.String,
		Verdict:       verdictStr.String,
		ChangedFields: names,
	}, nil
}
