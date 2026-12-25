package oracle2

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// SpellRecord is the statement-backed record view for kind="spell".
type SpellRecord struct {
	ID              string
	Name            string
	Subtext         *string
	Description     *string
	AuraDescription *string
	PowerCost       *string
	IconID          *int64
	Fields          []FieldRow
}

// ItemSetMember represents one member item slot of an item_set record.
type ItemSetMember struct {
	ID         int64   `json:"id"`
	Name       *string `json:"name"`
	NameSource *string `json:"name_source"`
}

// ItemSetBonusSpell represents a spell granted at a set-bonus threshold.
type ItemSetBonusSpell struct {
	ID         int64   `json:"id"`
	Name       *string `json:"name"`
	NameSource *string `json:"name_source"`
}

// ItemSetBonus represents a threshold group of set-bonus spells.
type ItemSetBonus struct {
	Threshold int64               `json:"threshold"`
	Spells    []ItemSetBonusSpell `json:"spells"`
}

// ItemSetRecord is the statement-backed record view for kind="item_set".
type ItemSetRecord struct {
	ID                string
	Name              string
	RequiredSkill     *int64
	RequiredSkillRank *int64
	IconID            *int64
	Members           []ItemSetMember
	Bonuses           []ItemSetBonus
	Fields            []FieldRow
}

// QueryKindASearchRows returns search hits (name, id, icon_id) for spell or item_set
// from public.entities + public.v_field_provenance.
func QueryKindASearchRows(ctx context.Context, pool *pgxpool.Pool, kind, rawQuery string, limit int) ([]SearchHit, error) {
	if kind != "spell" && kind != "item_set" {
		return nil, fmt.Errorf("unsupported kind for QueryKindASearchRows: %q", kind)
	}
	q := strings.TrimSpace(rawQuery)
	if q == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 50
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

	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
	pat := "%" + escaped + "%"

	var sqlStr string
	var args []any
	if isNumeric {
		sqlStr = `
SELECT e.id,
       COALESCE(n.value_json #>> '{}', '') AS name,
       COALESCE(ic.value_json #>> '{}', '') AS icon_id,
       COALESCE(n.layer, '') AS layer
  FROM public.entities e
  LEFT JOIN public.v_field_provenance n
    ON n.kind = e.kind AND n.entity_id = e.id AND n.property = 'name'
  LEFT JOIN public.v_field_provenance ic
    ON ic.kind = e.kind AND ic.entity_id = e.id AND ic.property = 'icon_id'
 WHERE e.kind = $1
   AND (e.id = $2 OR COALESCE(n.value_json #>> '{}', '') ILIKE $3 ESCAPE '\')
 ORDER BY (CASE WHEN e.id = $2 THEN 0 ELSE 1 END),
          (CASE WHEN e.id ~ '^[0-9]+$' THEN e.id::bigint ELSE 0 END) ASC
 LIMIT $4`
		args = []any{kind, idQuery, pat, limit}
	} else {
		sqlStr = `
SELECT e.id,
       COALESCE(n.value_json #>> '{}', '') AS name,
       COALESCE(ic.value_json #>> '{}', '') AS icon_id,
       COALESCE(n.layer, '') AS layer
  FROM public.entities e
  JOIN public.v_field_provenance n
    ON n.kind = e.kind AND n.entity_id = e.id AND n.property = 'name'
  LEFT JOIN public.v_field_provenance ic
    ON ic.kind = e.kind AND ic.entity_id = e.id AND ic.property = 'icon_id'
 WHERE e.kind = $1
   AND (n.value_json #>> '{}') ILIKE $2 ESCAPE '\'
 ORDER BY (CASE WHEN lower(n.value_json #>> '{}') = lower($3) THEN 0
                WHEN lower(n.value_json #>> '{}') LIKE lower($4) ESCAPE '\' THEN 1
                ELSE 2 END),
          (CASE WHEN e.id ~ '^[0-9]+$' THEN e.id::bigint ELSE 0 END) ASC
 LIMIT $5`
		prefixPat := escaped + "%"
		args = []any{kind, pat, q, prefixPat, limit}
	}

	rows, err := pool.Query(ctx, sqlStr, args...)
	if err != nil {
		return nil, fmt.Errorf("query %s search rows: %w", kind, err)
	}
	defer rows.Close()

	var hits []SearchHit
	for rows.Next() {
		var eid, name, iconStr, layer string
		if err := rows.Scan(&eid, &name, &iconStr, &layer); err != nil {
			return nil, fmt.Errorf("scan %s search row: %w", kind, err)
		}
		var iconID int64
		if iconStr != "" {
			iconID, _ = strconv.ParseInt(iconStr, 10, 64)
		}
		hits = append(hits, SearchHit{
			Kind:   kind,
			ID:     eid,
			Name:   name,
			IconID: iconID,
			Tier:   scoreHit(name, eid, q, 0),
			Layer:  layer,
			Href:   KindHref(kind, eid),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate %s search rows: %w", kind, err)
	}
	return hits, nil
}

// QuerySpellRecord loads a spell record view from v_field_provenance.
// Returns (nil, nil) when the spell entity does not exist.
func QuerySpellRecord(ctx context.Context, pool *pgxpool.Pool, id string) (*SpellRecord, error) {
	exists, err := QueryEntityExists(ctx, pool, "spell", id)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, nil
	}
	rows, err := QueryFieldProvenance(ctx, pool, "spell", id)
	if err != nil {
		return nil, err
	}
	rec := &SpellRecord{
		ID:     id,
		Fields: rows,
	}
	for _, r := range rows {
		switch r.Property {
		case "name":
			var s string
			if json.Unmarshal([]byte(r.ValueJSON), &s) == nil {
				rec.Name = s
			}
		case "subtext":
			var s string
			if json.Unmarshal([]byte(r.ValueJSON), &s) == nil {
				rec.Subtext = &s
			}
		case "description":
			var s string
			if json.Unmarshal([]byte(r.ValueJSON), &s) == nil {
				rec.Description = &s
			}
		case "aura_description":
			var s string
			if json.Unmarshal([]byte(r.ValueJSON), &s) == nil {
				rec.AuraDescription = &s
			}
		case "power_cost":
			var s string
			if json.Unmarshal([]byte(r.ValueJSON), &s) == nil {
				rec.PowerCost = &s
			}
		case "icon_id":
			var n int64
			if json.Unmarshal([]byte(r.ValueJSON), &n) == nil {
				rec.IconID = &n
			}
		}
	}
	return rec, nil
}

// QueryItemSetRecord loads an item_set record view from v_field_provenance.
// Returns (nil, nil) when the item_set entity does not exist.
func QueryItemSetRecord(ctx context.Context, pool *pgxpool.Pool, id string) (*ItemSetRecord, error) {
	exists, err := QueryEntityExists(ctx, pool, "item_set", id)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, nil
	}
	rows, err := QueryFieldProvenance(ctx, pool, "item_set", id)
	if err != nil {
		return nil, err
	}
	rec := &ItemSetRecord{
		ID:     id,
		Fields: rows,
	}
	for _, r := range rows {
		switch r.Property {
		case "name":
			var s string
			if json.Unmarshal([]byte(r.ValueJSON), &s) == nil {
				rec.Name = s
			}
		case "required_skill":
			var n int64
			if json.Unmarshal([]byte(r.ValueJSON), &n) == nil {
				rec.RequiredSkill = &n
			}
		case "required_skill_rank":
			var n int64
			if json.Unmarshal([]byte(r.ValueJSON), &n) == nil {
				rec.RequiredSkillRank = &n
			}
		case "icon_id":
			var n int64
			if json.Unmarshal([]byte(r.ValueJSON), &n) == nil {
				rec.IconID = &n
			}
		case "members":
			var members []ItemSetMember
			if json.Unmarshal([]byte(r.ValueJSON), &members) == nil {
				rec.Members = members
			}
		case "bonuses":
			var bonuses []ItemSetBonus
			if json.Unmarshal([]byte(r.ValueJSON), &bonuses) == nil {
				rec.Bonuses = bonuses
			}
		}
	}
	return rec, nil
}
