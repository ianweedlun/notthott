package askengine

import "context"

// RecordData holds a single entity's field values and provenance from the store.
type RecordData struct {
	Kind       string
	ID         int64
	Name       string
	Build      string
	Layer      string
	Fields     map[string]any // nil value or absent key = missing; "" = present empty text
	Provenance []string
	Layers     []LayerRef
}

// Store abstracts deterministic data access for askengine.
// Implementations include Oracle2Store (PostgreSQL) and test/eval stores.
type Store interface {
	// BuildMeta returns the pinned build string.
	BuildMeta(ctx context.Context) string

	// GetRecord fetches a single entity by (kind, id). Returns (nil, nil) if not found,
	// or (nil, ErrLayerUnavailable) if kind is not loaded in this store.
	GetRecord(ctx context.Context, kind string, id int64) (*RecordData, error)

	// SearchRecordsByName searches entities of kind matching name fragment.
	SearchRecordsByName(ctx context.Context, kind, name string) ([]RecordData, error)

	// AllNames returns (id, name) pairs for fuzzy/edit-distance fallback when exact/LIKE misses.
	AllNames(ctx context.Context, kind string) ([]Candidate, error)

	// RankItems executes a deterministic item ranking query (e.g. "best plate chest for level 45").
	RankItems(ctx context.Context, req RankRequest) (*RankResult, error)

	// QueryArea executes an area quest/level query.
	QueryArea(ctx context.Context, req AreaRequest) (*ViewPayload, string, string, error)

	// QueryAreaText executes an area query from the raw text (zone IDs,
	// level bands and ambiguity rules live with the intent).
	QueryAreaText(ctx context.Context, text string) (*Response, error)

	// QueryDungeonLevel looks up a dungeon's level range.
	QueryDungeonLevel(ctx context.Context, query string) (*Response, error)

	// QueryDungeonTopic looks up an explicit-cue dungeon overview, bosses,
	// or entrance question. intent is one of dungeon.overview, dungeon.bosses,
	// dungeon.entrance; target is the captured dungeon name or ID.
	QueryDungeonTopic(ctx context.Context, intent, target string) (*Response, error)

	// QueryItemSet looks up an item set by ID or name.
	QueryItemSet(ctx context.Context, query string) (*Response, error)

	// QueryItemSources looks up drop/other sources for an item.
	QueryItemSources(ctx context.Context, item *RecordData) (*Response, error)

	// QueryVendorsSoldBy looks up vendors selling an item.
	QueryVendorsSoldBy(ctx context.Context, item *RecordData) (*Response, error)

	// QueryTrainersTaughtBy looks up trainers teaching a spell.
	QueryTrainersTaughtBy(ctx context.Context, spell *RecordData) (*Response, error)

	// QueryReputation looks up reputation overview/rewards for a faction.
	QueryReputation(ctx context.Context, query string) (*Response, error)

	// QueryRareNPCs looks up rare NPCs in a zone.
	QueryRareNPCs(ctx context.Context, zoneQuery string) (*Response, error)

	// QueryFlightRoute looks up a flight path between two hubs.
	QueryFlightRoute(ctx context.Context, fromQuery, toQuery string) (*Response, error)

	// QueryQuestChain looks up a quest chain.
	QueryQuestChain(ctx context.Context, query string) (*Response, error)

	// QueryMapLocate locates an NPC/object/quest objective on a zone map.
	QueryMapLocate(ctx context.Context, query string) (*Response, error)

	// QueryDiff looks up a build-to-build diff query.
	QueryDiff(ctx context.Context, query string) (*Response, error)
}

// RankRequest describes a deterministic item ranking query.
type RankRequest struct {
	RawQuery      string
	InventoryType *int
	ClassID       *int
	SubclassID    *int
	MaxReqLevel   *int
	Limit         int
	Unsupported   string // non-empty if filter/metric/spells is unsupported
}

// RankResult holds ranked item records and total matching count.
type RankResult struct {
	Rows          []RecordData
	TotalMatching int
}

// AreaRequest describes a parsed area quest/level query.
type AreaRequest struct {
	ZoneQuery string
	LevelMin  *int
	LevelMax  *int
	ExactLvl  *int
}
