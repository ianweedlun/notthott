package oracle2

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5"
)

// EntityByID looks up a single per-record diff verdict row by kind and exact
// entity_id. Returns (nil, nil) when no row matches.
func (s *DiffStore) EntityByID(kind, entityID string) (*DiffEntityRow, error) {
	if s.pool == nil {
		return nil, fmt.Errorf("query diff_entity by id: diff store pool is nil")
	}
	var eid, verdictStr, fieldsJSON sql.NullString
	err := s.pool.QueryRow(s.queryCtx(),
		`SELECT entity_id, verdict, changed_fields_json FROM public.pg_diff_entity WHERE snapshot_id = $1 AND kind = $2 AND entity_id = $3 LIMIT 1`,
		s.snapshotID, kind, entityID,
	).Scan(&eid, &verdictStr, &fieldsJSON)
	if errors.Is(err, pgx.ErrNoRows) {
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
