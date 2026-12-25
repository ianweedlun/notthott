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
type Candidate struct {
	Kind string `json:"kind"`
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Href string `json:"href,omitempty"`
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
	Count *int   `json:"count,omitempty"`
}

// ViewPayload carries typed view data for structured intents (area, route, chain, map, rare, etc.).
type ViewPayload struct {
	Kind         string           `json:"kind"`
	Mode         string           `json:"mode,omitempty"`
	Availability string           `json:"availability,omitempty"`
	Zone         *Entity          `json:"zone,omitempty"`
	UIMapID      *int64           `json:"uimap_id,omitempty"`
	FocusKind    string           `json:"focus_kind,omitempty"`
	FocusID      *int64           `json:"focus_id,omitempty"`
	PinCount     *int             `json:"pin_count,omitempty"`
	PathID       string           `json:"path_id,omitempty"`
	PathPoints   *int             `json:"path_points,omitempty"`
	NodeCount    *int             `json:"node_count,omitempty"`
	EdgeCount    *int             `json:"edge_count,omitempty"`
	TotalMatch   *int             `json:"total_matching,omitempty"`
	Truncated    bool             `json:"truncated,omitempty"`
	GapCodes     []string         `json:"gap_codes,omitempty"`
	Gaps         []GapEntry       `json:"gaps,omitempty"`
	QuestIDs     []int64          `json:"quest_ids,omitempty"`
	LevelMin     *int             `json:"level_min,omitempty"`
	LevelMax     *int             `json:"level_max,omitempty"`
	SuggestZones []int64          `json:"suggestion_zone_ids,omitempty"`
	CandZones    []int64          `json:"candidate_zone_ids,omitempty"`
	RareIDs      []int64          `json:"rare_ids,omitempty"`
	RareListed   *int             `json:"rare_listed,omitempty"`
	RareDrawn    *int             `json:"rare_drawn,omitempty"`
	RareNoSpawn  *int             `json:"rare_no_spawn,omitempty"`
	Rows         []map[string]any `json:"rows,omitempty"`
	Provenance   []string         `json:"provenance,omitempty"`
	Alt          string           `json:"alt,omitempty"`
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
	Build         string           `json:"build,omitempty"`
	Session       *SessionState    `json:"session,omitempty"`
	SessionEvent  string           `json:"session_event,omitempty"`
	TotalMatching int              `json:"-"`
}
