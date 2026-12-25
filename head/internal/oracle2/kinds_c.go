package oracle2

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// VendorStockItem represents one stock entry decoded from a vendor's stock statement.
type VendorStockItem struct {
	ItemID         int64            `json:"item_id"`
	Name           string           `json:"name,omitempty"`
	Stack          *int64           `json:"stack,omitempty"`
	Costs          map[string]int64 `json:"costs,omitempty"`
	EntrySources   *int64           `json:"entry_sources,omitempty"`
	ClientBuyPrice *int64           `json:"client_buy_price,omitempty"`
	PriceKey5Match *bool            `json:"price_key5_match,omitempty"`
}

// VendorPosition represents a vendor world/UI-map coordinate.
type VendorPosition struct {
	UIMap  *int64   `json:"ui_map,omitempty"`
	MapX   *float64 `json:"map_x,omitempty"`
	MapY   *float64 `json:"map_y,omitempty"`
	WorldX *float64 `json:"world_x,omitempty"`
	WorldY *float64 `json:"world_y,omitempty"`
	ZoneID *int64   `json:"zone_id,omitempty"`
}

// VendorRecord holds the statement-backed view of a vendor entity.
type VendorRecord struct {
	ID            int64
	Name          string
	EntriesCount  int64
	DistinctItems int64
	Visits        *int64
	Sources       *int64
	LastSeen      string
	Repairs       bool
	Positions     []VendorPosition
	Stock         []VendorStockItem
	Fields        []FieldRow
}

// DungeonBossNPC is a derived exact-name match against world NPCs.
type DungeonBossNPC struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// DungeonEncounter is one encounter row on a dungeon record.
type DungeonEncounter struct {
	ID      int64           `json:"id"`
	Name    string          `json:"name,omitempty"`
	BossNPC *DungeonBossNPC `json:"boss_npc,omitempty"`
	Match   string          `json:"match,omitempty"`
}

// DungeonActivity is one GroupFinderActivity row on a dungeon record.
type DungeonActivity struct {
	ID                 int64  `json:"id"`
	DifficultyID       *int64 `json:"difficulty_id,omitempty"`
	DifficultyName     string `json:"difficulty_name,omitempty"`
	MinLevel           *int64 `json:"min_level,omitempty"`
	MaxLevelSuggestion *int64 `json:"max_level_suggestion,omitempty"`
	MaxPlayers         *int64 `json:"max_players,omitempty"`
}

// DungeonEntrance is a CJBEr entrance coordinate for a dungeon.
type DungeonEntrance struct {
	UIMap int64   `json:"ui_map"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
}

// DungeonRecord holds the statement-backed view of a dungeon entity.
type DungeonRecord struct {
	ID                    int64
	Name                  string
	InstanceType          string
	InstanceTypeID        *int64
	ZoneID                *int64
	ZoneName              string
	Encounters            []DungeonEncounter
	EncounterCount        int64
	GroupFinderActivities []DungeonActivity
	MinLevel              *int64
	MaxLevelSuggestion    *int64
	MaxPlayers            *int64
	Entrance              *DungeonEntrance
	DungeonZones          []int64
	Fields                []FieldRow
}

// VendorSoldByRow is one vendor selling a queried item.
type VendorSoldByRow struct {
	NPCID          int64            `json:"npc_id"`
	Name           string           `json:"name"`
	Stack          *int64           `json:"stack,omitempty"`
	Costs          map[string]int64 `json:"costs,omitempty"`
	ClientBuyPrice *int64           `json:"client_buy_price,omitempty"`
	PriceKey5Match *bool            `json:"price_key5_match,omitempty"`
	Layer          string           `json:"layer"`
	Source         string           `json:"source"`
	TargetBuild    string           `json:"target_build"`
}

// DungeonMatch is a candidate dungeon matched by name or ID.
type DungeonMatch struct {
	ID           int64
	Name         string
	InstanceType string
}

// QueryVendorSearchRows returns search hits for kind="vendor".
func QueryVendorSearchRows(ctx context.Context, pool *pgxpool.Pool, query string, limit int) ([]SearchHit, error) {
	return queryKindCSearchRows(ctx, pool, "vendor", query, limit)
}

// QueryDungeonSearchRows returns search hits for kind="dungeon".
func QueryDungeonSearchRows(ctx context.Context, pool *pgxpool.Pool, query string, limit int) ([]SearchHit, error) {
	return queryKindCSearchRows(ctx, pool, "dungeon", query, limit)
}

func queryKindCSearchRows(ctx context.Context, pool *pgxpool.Pool, kind, query string, limit int) ([]SearchHit, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 50
	}
	rows, err := pool.Query(ctx, `
SELECT e.id,
       COALESCE(n.value_json #>> '{}', ''),
       COALESCE(n.layer, '')
  FROM public.entities e
  LEFT JOIN public.v_field_provenance n
    ON n.kind = e.kind AND n.entity_id = e.id AND n.property = 'name'
 WHERE e.kind = $1
   AND (e.id = $2 OR (n.value_json #>> '{}') ILIKE '%' || $2 || '%')
 ORDER BY (e.id = $2) DESC,
          (lower(COALESCE(n.value_json #>> '{}', '')) = lower($2)) DESC,
          (lower(COALESCE(n.value_json #>> '{}', '')) LIKE lower($2) || '%') DESC,
          (CASE WHEN e.id ~ '^[0-9]+$' THEN e.id::bigint ELSE 0 END) ASC
 LIMIT $3`, kind, q, limit)
	if err != nil {
		return nil, fmt.Errorf("query %s search rows: %w", kind, err)
	}
	defer rows.Close()

	var out []SearchHit
	for rows.Next() {
		var id, name, layer string
		if err := rows.Scan(&id, &name, &layer); err != nil {
			return nil, fmt.Errorf("scan %s search row: %w", kind, err)
		}
		out = append(out, SearchHit{
			Kind:  kind,
			ID:    id,
			Name:  name,
			Layer: layer,
			Href:  KindHref(kind, id),
		})
	}
	return out, rows.Err()
}

// QueryVendorRecord loads a vendor record from v_field_provenance.
func QueryVendorRecord(ctx context.Context, pool *pgxpool.Pool, npcID int64) (*VendorRecord, error) {
	eid := strconv.FormatInt(npcID, 10)
	fields, err := QueryFieldProvenance(ctx, pool, "vendor", eid)
	if err != nil {
		return nil, err
	}
	if len(fields) == 0 {
		return nil, nil
	}
	rec := &VendorRecord{
		ID:     npcID,
		Fields: fields,
	}
	for _, f := range fields {
		switch f.Property {
		case "name":
			_ = json.Unmarshal([]byte(f.ValueJSON), &rec.Name)
		case "entries_count":
			_ = json.Unmarshal([]byte(f.ValueJSON), &rec.EntriesCount)
		case "distinct_items":
			_ = json.Unmarshal([]byte(f.ValueJSON), &rec.DistinctItems)
		case "visits":
			var v int64
			if json.Unmarshal([]byte(f.ValueJSON), &v) == nil {
				rec.Visits = &v
			}
		case "sources":
			var v int64
			if json.Unmarshal([]byte(f.ValueJSON), &v) == nil {
				rec.Sources = &v
			}
		case "last_seen":
			_ = json.Unmarshal([]byte(f.ValueJSON), &rec.LastSeen)
		case "repairs":
			_ = json.Unmarshal([]byte(f.ValueJSON), &rec.Repairs)
		case "positions":
			_ = json.Unmarshal([]byte(f.ValueJSON), &rec.Positions)
		case "stock":
			_ = json.Unmarshal([]byte(f.ValueJSON), &rec.Stock)
		}
	}
	return rec, nil
}

// QueryDungeonRecord loads a dungeon record from v_field_provenance.
func QueryDungeonRecord(ctx context.Context, pool *pgxpool.Pool, mapID int64) (*DungeonRecord, error) {
	eid := strconv.FormatInt(mapID, 10)
	fields, err := QueryFieldProvenance(ctx, pool, "dungeon", eid)
	if err != nil {
		return nil, err
	}
	if len(fields) == 0 {
		return nil, nil
	}
	rec := &DungeonRecord{
		ID:     mapID,
		Fields: fields,
	}
	for _, f := range fields {
		switch f.Property {
		case "name":
			_ = json.Unmarshal([]byte(f.ValueJSON), &rec.Name)
		case "instance_type":
			_ = json.Unmarshal([]byte(f.ValueJSON), &rec.InstanceType)
		case "instance_type_id":
			var v int64
			if json.Unmarshal([]byte(f.ValueJSON), &v) == nil {
				rec.InstanceTypeID = &v
			}
		case "zone_id":
			var v int64
			if json.Unmarshal([]byte(f.ValueJSON), &v) == nil {
				rec.ZoneID = &v
			}
		case "zone_name":
			_ = json.Unmarshal([]byte(f.ValueJSON), &rec.ZoneName)
		case "encounters":
			_ = json.Unmarshal([]byte(f.ValueJSON), &rec.Encounters)
		case "encounter_count":
			_ = json.Unmarshal([]byte(f.ValueJSON), &rec.EncounterCount)
		case "group_finder_activities":
			_ = json.Unmarshal([]byte(f.ValueJSON), &rec.GroupFinderActivities)
		case "min_level":
			var v int64
			if json.Unmarshal([]byte(f.ValueJSON), &v) == nil {
				rec.MinLevel = &v
			}
		case "max_level_suggestion":
			var v int64
			if json.Unmarshal([]byte(f.ValueJSON), &v) == nil {
				rec.MaxLevelSuggestion = &v
			}
		case "max_players":
			var v int64
			if json.Unmarshal([]byte(f.ValueJSON), &v) == nil {
				rec.MaxPlayers = &v
			}
		case "entrance":
			var e DungeonEntrance
			if json.Unmarshal([]byte(f.ValueJSON), &e) == nil {
				rec.Entrance = &e
			}
		case "dungeon_zones":
			_ = json.Unmarshal([]byte(f.ValueJSON), &rec.DungeonZones)
		}
	}
	return rec, nil
}

// QueryVendorsSoldBy returns all vendors whose stock contains itemID, ordered by npc_id.
func QueryVendorsSoldBy(ctx context.Context, pool *pgxpool.Pool, itemID int64) ([]VendorSoldByRow, error) {
	// Check if vendor layer is populated at all.
	var vendorCount int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.entities WHERE kind = 'vendor'`).Scan(&vendorCount); err != nil {
		return nil, fmt.Errorf("check vendor entities: %w", err)
	}
	if vendorCount == 0 {
		return nil, fmt.Errorf("vendor layer empty")
	}

	rows, err := pool.Query(ctx, `
SELECT s.entity_id,
       COALESCE(n.value_json #>> '{}', ''),
       COALESCE(`+jsonbArrayExpr("s.value_json")+`::text, '[]'),
       s.layer,
       COALESCE(s.source, ''),
       COALESCE(s.target_build, '')
  FROM public.v_field_provenance s
  LEFT JOIN public.v_field_provenance n
    ON n.kind = 'vendor' AND n.entity_id = s.entity_id AND n.property = 'name'
 WHERE s.kind = 'vendor'
   AND s.property = 'stock'
   AND `+jsonbArrayExpr("s.value_json")+` @> jsonb_build_array(jsonb_build_object('item_id', $1::bigint))
 ORDER BY (CASE WHEN s.entity_id ~ '^[0-9]+$' THEN s.entity_id::bigint ELSE 0 END) ASC`, itemID)
	if err != nil {
		return nil, fmt.Errorf("query vendors sold_by: %w", err)
	}
	defer rows.Close()

	var out []VendorSoldByRow
	for rows.Next() {
		var eid, name, stockJSON, layer, src, build string
		if err := rows.Scan(&eid, &name, &stockJSON, &layer, &src, &build); err != nil {
			return nil, fmt.Errorf("scan vendor sold_by: %w", err)
		}
		nid, _ := strconv.ParseInt(eid, 10, 64)
		var stock []VendorStockItem
		if err := json.Unmarshal([]byte(stockJSON), &stock); err != nil {
			return nil, fmt.Errorf("decode vendor %s stock: %w", eid, err)
		}
		for _, it := range stock {
			if it.ItemID != itemID {
				continue
			}
			out = append(out, VendorSoldByRow{
				NPCID:          nid,
				Name:           name,
				Stack:          it.Stack,
				Costs:          it.Costs,
				ClientBuyPrice: it.ClientBuyPrice,
				PriceKey5Match: it.PriceKey5Match,
				Layer:          layer,
				Source:         src,
				TargetBuild:    build,
			})
			break
		}
	}
	return out, rows.Err()
}

var cleanArticleRe = regexp.MustCompile(`^(?i)(?:the|a|an)\s+`)

func cleanDungeonName(s string) string {
	s = strings.TrimSpace(strings.Trim(s, " ?.\"'"))
	s = cleanArticleRe.ReplaceAllString(s, "")
	return strings.ToLower(strings.TrimSpace(strings.Trim(s, " ?.\"'")))
}

// QueryDungeonsMatching returns all dungeons whose cleaned name matches fragment.
func QueryDungeonsMatching(ctx context.Context, pool *pgxpool.Pool, fragment string) ([]DungeonMatch, error) {
	key := cleanDungeonName(fragment)
	if key == "" {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
SELECT n.entity_id,
       n.value_json #>> '{}',
       COALESCE(t.value_json #>> '{}', '')
  FROM public.v_field_provenance n
  LEFT JOIN public.v_field_provenance t
    ON t.kind = 'dungeon' AND t.entity_id = n.entity_id AND t.property = 'instance_type'
 WHERE n.kind = 'dungeon' AND n.property = 'name'
 ORDER BY (CASE WHEN n.entity_id ~ '^[0-9]+$' THEN n.entity_id::bigint ELSE 0 END) ASC`)
	if err != nil {
		return nil, fmt.Errorf("query dungeons: %w", err)
	}
	defer rows.Close()

	var out []DungeonMatch
	for rows.Next() {
		var eid, name, itype string
		if err := rows.Scan(&eid, &name, &itype); err != nil {
			return nil, fmt.Errorf("scan dungeon: %w", err)
		}
		if strings.ToLower(strings.TrimSpace(name)) == key || cleanDungeonName(name) == key {
			id, _ := strconv.ParseInt(eid, 10, 64)
			out = append(out, DungeonMatch{
				ID:           id,
				Name:         name,
				InstanceType: itype,
			})
		}
	}
	return out, rows.Err()
}
