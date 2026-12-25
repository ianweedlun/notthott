package oracle2

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// KindBRecord is a statement-backed record view for zone, faction, or reputation.
type KindBRecord struct {
	Kind       string
	ID         string
	Name       string
	Href       string
	Fields     map[string]FieldRow
	Provenance []FieldRow
}

// IsKindB reports whether kind belongs to sibling B (zone, faction, reputation).
func IsKindB(kind string) bool {
	return kind == "zone" || kind == "faction" || kind == "reputation"
}

// QueryKindBRecord loads a zone, faction, or reputation record from v_field_provenance.
// Returns (nil, nil) if the entity has no statements in v_field_provenance.
func QueryKindBRecord(ctx context.Context, pool *pgxpool.Pool, kind, entityID string) (*KindBRecord, error) {
	if !IsKindB(kind) {
		return nil, fmt.Errorf("unsupported kind_b %q", kind)
	}
	rows, err := QueryFieldProvenance(ctx, pool, kind, entityID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	rec := &KindBRecord{
		Kind:       kind,
		ID:         entityID,
		Href:       KindHref(kind, entityID),
		Fields:     make(map[string]FieldRow, len(rows)),
		Provenance: rows,
	}
	for _, r := range rows {
		rec.Fields[r.Property] = r
		if r.Property == "name" {
			var s string
			if err := json.Unmarshal([]byte(r.ValueJSON), &s); err == nil {
				rec.Name = s
			}
		}
	}
	return rec, nil
}

// SearchKindB returns tiered search rows (name/id/icon_id) for zone, faction, or reputation.
func SearchKindB(ctx context.Context, pool *pgxpool.Pool, kind, rawQuery string, limit int) ([]SearchHit, error) {
	if !IsKindB(kind) {
		return nil, fmt.Errorf("unsupported kind_b %q", kind)
	}
	q := strings.TrimSpace(rawQuery)
	if q == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}

	idQuery := strings.TrimPrefix(q, "#")
	isNumeric := idQuery != ""
	for _, r := range idQuery {
		if r < '0' || r > '9' {
			isNumeric = false
			break
		}
	}

	var candidates []SearchHit
	if isNumeric {
		rows, err := pool.Query(ctx, `
SELECT e.kind, e.id,
       COALESCE((
         SELECT s.value_json #>> '{}'
           FROM public.statements s
          WHERE s.kind = e.kind AND s.entity_id = e.id AND s.property = 'name'
          ORDER BY s.rank DESC, s.guid ASC
          LIMIT 1
       ), ''),
       COALESCE((
         SELECT s.layer
           FROM public.statements s
          WHERE s.kind = e.kind AND s.entity_id = e.id AND s.property = 'name'
          ORDER BY s.rank DESC, s.guid ASC
          LIMIT 1
       ), '')
  FROM public.entities e
 WHERE e.kind = $1 AND e.id = $2`, kind, idQuery)
		if err != nil {
			return nil, fmt.Errorf("search kind_b exact id: %w", err)
		}
		for rows.Next() {
			var h SearchHit
			if err := rows.Scan(&h.Kind, &h.ID, &h.Name, &h.Layer); err != nil {
				rows.Close()
				return nil, fmt.Errorf("scan kind_b exact id: %w", err)
			}
			h.Tier = 4
			h.Href = KindHref(h.Kind, h.ID)
			candidates = append(candidates, h)
		}
		rows.Close()
	}

	like := "%" + q + "%"
	prefix := q + "%"
	rows, err := pool.Query(ctx, `
SELECT s.kind, s.entity_id, s.value_json #>> '{}', s.layer,
       similarity(s.value_json #>> '{}', $2) AS sim
  FROM public.statements s
 WHERE s.kind = $1
   AND s.property = 'name'
   AND s.rank != 'deprecated'
   AND ((s.value_json #>> '{}') ILIKE $3 OR (s.value_json #>> '{}') % $2)
 ORDER BY
   (lower(s.value_json #>> '{}') = lower($2)) DESC,
   ((s.value_json #>> '{}') ILIKE $4) DESC,
   sim DESC,
   s.entity_id ASC
 LIMIT $5`, kind, q, like, prefix, limit)
	if err != nil {
		return nil, fmt.Errorf("search kind_b name: %w", err)
	}
	for rows.Next() {
		var h SearchHit
		if err := rows.Scan(&h.Kind, &h.ID, &h.Name, &h.Layer, &h.Similarity); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan kind_b name: %w", err)
		}
		h.Href = KindHref(h.Kind, h.ID)
		candidates = append(candidates, h)
	}
	rows.Close()

	return MergeSearchHits(candidates, q, limit), nil
}
