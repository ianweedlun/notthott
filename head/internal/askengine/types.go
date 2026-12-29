package askengine

import "errors"

// ErrLayerUnavailable indicates a requested data layer or entity kind is not loaded
// in the current store (for example, pending D7 kind coverage in PostgreSQL).
var ErrLayerUnavailable = errors.New("layer unavailable")

// Entity identifies a resolved record.
type Entity struct {
	Kind string `json:"kind"`
	ID   int64  `json:"id"`
	Name string `json:"name,omitempty"`
	Href string `json:"href,omitempty"`
}

// Candidate represents one ambiguous match returned for disambiguation.
// Subtext/PowerCost/IconID/QualityID/ItemLevel are optional additive hints used
// by the /ask HTML candidate rows; /api/v1/ask projects candidates through its
// own askCandidate envelope struct, so its JSON shape is unchanged.
type Candidate struct {
	Kind      string `json:"kind"`
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Href      string `json:"href,omitempty"`
	Subtext   string `json:"subtext,omitempty"`
	PowerCost string `json:"power_cost,omitempty"`
	IconID    *int64 `json:"icon_id,omitempty"`
	QualityID *int64 `json:"quality_id,omitempty"`
	ItemLevel *int64 `json:"item_level,omitempty"`
}

// SessionHistoryEntry records one turn in SessionState.History.
type SessionHistoryEntry struct {
	Query        string  `json:"query"`
	Status       string  `json:"status"`
	Intent       string  `json:"intent"`
	Event        string  `json:"event"`
	EntityID     *int64  `json:"entity_id,omitempty"`
	CandidateIDs []int64 `json:"candidate_ids,omitempty"`
}

// SessionState carries deterministic multi-turn conversation state.
type SessionState struct {
	Version        int                   `json:"version"`
	Entity         *Entity               `json:"entity,omitempty"`
	Intent         string                `json:"intent,omitempty"`
	Fields         []string              `json:"fields,omitempty"`
	ComparePair    []int64               `json:"compare_pair,omitempty"`
	LastEntityID   *int64                `json:"last_entity_id,omitempty"`
	LastQuery      string                `json:"last_query,omitempty"`
	Turns          int                   `json:"turns"`
	Clarifications int                   `json:"clarifications"`
	History        []SessionHistoryEntry `json:"history,omitempty"`
}

// GapEntry records an explicit data gap in a typed view.
type GapEntry struct {
	Code  string `json:"code"`
	Count *int   `json:"count"`
}

// ViewZone carries the zone/Candidate fields a typed view frames on.
// It matches both AskAreaZone and AskMapZone (map kinds populate the UiMap
// fields; area kinds leave them null).
type ViewZone struct {
	ID               int64    `json:"id"`
	Name             string   `json:"name"`
	ContinentID      *int64   `json:"continent_id"`
	ParentAreaID     *int64   `json:"parent_area_id"`
	FactionGroupMask *int64   `json:"faction_group_mask"`
	UIMapID          *int64   `json:"uimap_id"`
	UIMapName        *string  `json:"uimap_name"`
	ParentUIMapID    *int64   `json:"parent_uimap_id"`
	Art              *ViewArt `json:"art"`
	QuestCount       *int     `json:"quest_count,omitempty"`
}

// ViewArt describes the map-art sidecar geometry for a UiMap.
type ViewArt struct {
	Kind       string  `json:"kind"`
	Key        int64   `json:"key"`
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	Build      *string `json:"build"`
	Provenance string  `json:"provenance"`
}

// ViewAreaFilters records the resolved zone and level band of an area query.
type ViewAreaFilters struct {
	ZoneID   *int64 `json:"zone_id"`
	Level    *int64 `json:"level"`
	LevelMin *int64 `json:"level_min"`
	LevelMax *int64 `json:"level_max"`
}

// ViewAreaBand is one 5-level bucket of area quests.
type ViewAreaBand struct {
	Min   int64 `json:"min"`
	Max   int64 `json:"max"`
	Count int   `json:"count"`
}

// ViewAreaSuggestion is a neighbouring zone chip on a zero-match area query.
type ViewAreaSuggestion struct {
	ZoneID      int64  `json:"zone_id"`
	Name        string `json:"name"`
	CountInBand int    `json:"count_in_band"`
}

// ViewAreaZoneFacts carries held zone record facts for the area intent so a
// zone question answers name, level range and world counts with layer labels.
// LevelRange is the exact object served as /api/v1/zones/{id}.level_range.
type ViewAreaZoneFacts struct {
	ZoneID           int64          `json:"zone_id"`
	Name             string         `json:"name"`
	LevelMin         *int64         `json:"level_min"`
	LevelMax         *int64         `json:"level_max"`
	LevelLabel       string         `json:"level_label,omitempty"`
	LevelLayer       string         `json:"level_layer,omitempty"`
	LevelRange       map[string]any `json:"level_range"`
	QuestCount       int            `json:"quest_count"`
	QuestCountLayer  string         `json:"quest_count_layer"`
	NPCCount         int            `json:"npc_count"`
	NPCCountLayer    string         `json:"npc_count_layer"`
	ObjectCount      int            `json:"object_count"`
	ObjectCountLayer string         `json:"object_count_layer"`
	Provenance       []string       `json:"provenance"`
}

// ViewAreaDungeonEntrance mirrors /api/v1/dungeons/{id} fields.entrance.
type ViewAreaDungeonEntrance struct {
	UIMap int64   `json:"ui_map"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
}

// ViewAreaDungeonStats carries held /api/v1/dungeons/{id} fields on an area
// answer. LootSourcesTotal equals loot_sources_total (loot source entries, not
// distinct item count); LootItemCount reports distinct item IDs separately.
type ViewAreaDungeonStats struct {
	DungeonID          int64                    `json:"dungeon_id"`
	Name               string                   `json:"name"`
	InstanceType       string                   `json:"instance_type,omitempty"`
	EncounterCount     int64                    `json:"encounter_count"`
	MinLevel           *int64                   `json:"min_level"`
	MaxLevelSuggestion *int64                   `json:"max_level_suggestion"`
	MaxPlayers         *int64                   `json:"max_players"`
	Entrance           *ViewAreaDungeonEntrance `json:"entrance"`
	LootSourcesTotal   int                      `json:"loot_sources_total"`
	LootItemCount      int                      `json:"loot_item_count"`
	Gaps               []string                 `json:"gaps"`
	Provenance         []string                 `json:"provenance"`
}

// ViewEntityRef addresses one record inside a typed view.
type ViewEntityRef struct {
	Kind string `json:"kind"`
	ID   int64  `json:"id"`
}

// ViewMapFocus is the focus record of a map view.
type ViewMapFocus struct {
	Entity ViewEntityRef `json:"entity"`
	Label  string        `json:"label"`
}

// ViewMapPoint is one projected pin (UiMap percent coordinates).
type ViewMapPoint struct {
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	Precision string  `json:"precision"`
	Source    string  `json:"source"`
}

// ViewMapLayer is one pin layer of a map view.
type ViewMapLayer struct {
	ID         string         `json:"id"`
	Kind       string         `json:"kind"`
	Label      string         `json:"label"`
	Entity     ViewEntityRef  `json:"entity"`
	Roles      []string       `json:"roles"`
	Provenance string         `json:"provenance"`
	Precision  string         `json:"precision"`
	Points     []ViewMapPoint `json:"points"`
	Shown      int            `json:"shown"`
	Total      int            `json:"total"`
	Truncated  bool           `json:"truncated"`
}

// ViewRoutePoint is one projected taxi path point [x%, y%].
type ViewRoutePoint struct {
	X float64
	Y float64
}

// ViewRouteLeg is one flight leg with its projected path points.
type ViewRouteLeg struct {
	PathID        int64       `json:"path_id"`
	FromNode      int64       `json:"from_node"`
	ToNode        int64       `json:"to_node"`
	Cost          *int64      `json:"cost"`
	NodeCount     int         `json:"node_count"`
	LengthYards3D float64     `json:"length_yards_3d"`
	Points        [][]float64 `json:"points"`
}

// ViewRouteEndpoint is one flight endpoint projected onto the UiMap.
type ViewRouteEndpoint struct {
	TaxiNode int64   `json:"taxi_node"`
	Name     string  `json:"name"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
}

// ViewUiMap is the continent UiMap a route is projected onto.
type ViewUiMap struct {
	ID   int64    `json:"id"`
	Name string   `json:"name"`
	Art  *ViewArt `json:"art"`
}

// ViewChainQuest is the focus/reference quest of a chain view.
type ViewChainQuest struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Level *int64 `json:"level"`
	Zone  *int64 `json:"zone"`
}

// ViewChainNode is one layered node of a chain DAG.
type ViewChainNode struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Level *int64 `json:"level"`
	Zone  *int64 `json:"zone"`
	Col   int    `json:"col"`
	Row   int    `json:"row"`
}

// ViewChainEdge is one oriented quest-relation edge.
type ViewChainEdge struct {
	From     int64  `json:"from"`
	To       int64  `json:"to"`
	Relation string `json:"relation"`
	Style    string `json:"style"`
}

// ViewItemRef names the item a sources view is about.
type ViewItemRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// ViewRepFaction carries the faction metadata block of a reputation view.
type ViewRepFaction struct {
	ID               int64            `json:"id"`
	Name             string           `json:"name"`
	Description      *string          `json:"description"`
	DescriptionState string           `json:"description_state"`
	ReputationIndex  *int64           `json:"reputation_index"`
	ParentID         int64            `json:"parent_id"`
	ParentName       *string          `json:"parent_name"`
	TemplateRows     int              `json:"template_rows"`
	ItemLinkRows     int              `json:"item_link_rows"`
	ItemLinks        []map[string]any `json:"item_links"`
}

// ViewPayload carries typed view data for structured intents (area, route, chain,
// map, rare, reputation, item_sources, ...). JSON field names follow the
// authored OpenAPI Ask*View schemas.
type ViewPayload struct {
	Kind           string               `json:"kind"`
	Mode           string               `json:"mode,omitempty"`
	Alt            string               `json:"alt"`
	TotalMatch     *int                 `json:"total_matching"`
	Cap            int                  `json:"cap"`
	Truncated      bool                 `json:"truncated"`
	Provenance     []string             `json:"provenance"`
	Gaps           []GapEntry           `json:"gaps"`
	Rows           []map[string]any     `json:"rows"`
	Zone           *ViewZone            `json:"zone"`
	ZoneCandidates []ViewZone           `json:"zone_candidates"`
	Filters        *ViewAreaFilters     `json:"filters"`
	ByLevelBand    []ViewAreaBand       `json:"by_level_band"`
	Suggestions    []ViewAreaSuggestion `json:"suggestions"`
	SourceFragment *string              `json:"source_fragment"`

	// map locate
	Focus      *ViewMapFocus  `json:"focus,omitempty"`
	Projection string         `json:"projection,omitempty"`
	Layers     []ViewMapLayer `json:"layers,omitempty"`

	// route
	UIMap *ViewUiMap         `json:"uimap,omitempty"`
	From  *ViewRouteEndpoint `json:"from,omitempty"`
	To    *ViewRouteEndpoint `json:"to,omitempty"`
	Legs  []ViewRouteLeg     `json:"legs,omitempty"`

	// chain
	FocusQuest *ViewChainQuest `json:"focus_quest,omitempty"`
	Nodes      []ViewChainNode `json:"nodes,omitempty"`
	Edges      []ViewChainEdge `json:"edges,omitempty"`
	HasCycle   bool            `json:"has_cycle"`

	// rare
	Listed     *int   `json:"listed,omitempty"`
	Drawn      *int   `json:"drawn,omitempty"`
	NoSpawn    *int   `json:"no_spawn,omitempty"`
	RareSrc    string `json:"rare_src,omitempty"`
	RareBuild  string `json:"rare_build,omitempty"`
	RareCommit string `json:"rare_commit,omitempty"`
	Note       string `json:"note,omitempty"`

	// reputation / item_sources availability
	Availability       string           `json:"availability,omitempty"`
	ServedLayer        string           `json:"served_layer,omitempty"`
	Faction            *ViewRepFaction  `json:"faction"`
	CapConflict        int              `json:"conflict_cap"`
	Conflicts          []map[string]any `json:"conflicts"`
	ConflictsTotal     *int             `json:"conflicts_total"`
	ConflictsTruncated bool             `json:"conflicts_truncated"`
	Item               *ViewItemRef     `json:"item,omitempty"`
	Designed           []map[string]any `json:"designed,omitempty"`
	Recorded           []map[string]any `json:"recorded,omitempty"`
	// item_sources community loot-drop sample (annot:foreverfraddons
	// item_source.dropped_by) and the shared held vendor union count
	// (same count the item API/page report).
	DroppedBy            []map[string]any `json:"dropped_by,omitempty"`
	DroppedByTotal       *int             `json:"dropped_by_total,omitempty"`
	DroppedByAttribution string           `json:"dropped_by_attribution,omitempty"`
	SoldByTotal          *int             `json:"sold_by_total,omitempty"`

	// area zone/dungeon facts (additive; omitted on plain quest-list area views)
	ZoneFacts    *ViewAreaZoneFacts    `json:"zone_facts,omitempty"`
	DungeonStats *ViewAreaDungeonStats `json:"dungeon_stats,omitempty"`

	// travel.flight measured flight duration (additive; omitted on other views)
	Seconds       *int   `json:"seconds,omitempty"`
	DurationLabel string `json:"duration_label,omitempty"`
	FromNodeID    *int   `json:"from_node,omitempty"`
	ToNodeID      *int   `json:"to_node,omitempty"`
	FromName      string `json:"from_name,omitempty"`
	ToName        string `json:"to_name,omitempty"`
	Estimated     *bool  `json:"estimated,omitempty"`
	Layer         string `json:"layer,omitempty"`
	SourceCommit  string `json:"source_commit,omitempty"`
	License       string `json:"license,omitempty"`
}

// LayerRef names one source layer and its pinned build that contributed to an
// answer (surfaced in the API envelope's provenance/layers blocks).
type LayerRef struct {
	Layer  string `json:"layer"`
	Build  string `json:"build,omitempty"`
	Source string `json:"source,omitempty"`
}

// Response is the deterministic typed answer returned by Ask.
type Response struct {
	Status        string           `json:"status"` // answered | partial | ambiguous | clarify | not_found | error
	Intent        string           `json:"intent"`
	Query         string           `json:"query,omitempty"`
	Reason        string           `json:"reason,omitempty"`
	Entity        *Entity          `json:"entity,omitempty"`
	Entities      []Entity         `json:"entities,omitempty"`
	Fields        map[string]any   `json:"fields,omitempty"`
	Comparison    []map[string]any `json:"comparison,omitempty"`
	RankRows      []map[string]any `json:"rank_rows,omitempty"`
	Missing       []string         `json:"missing,omitempty"`
	EmptyText     []string         `json:"empty_text,omitempty"`
	Candidates    []Candidate      `json:"candidates,omitempty"`
	Suggestions   []Candidate      `json:"suggestions,omitempty"`
	View          *ViewPayload     `json:"view,omitempty"`
	Provenance    []string         `json:"provenance,omitempty"`
	Layers        []LayerRef       `json:"layers,omitempty"`
	Build         string           `json:"build,omitempty"`
	Session       *SessionState    `json:"session,omitempty"`
	SessionEvent  string           `json:"session_event,omitempty"`
	TotalMatching int              `json:"-"`
}
