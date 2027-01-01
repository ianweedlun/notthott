package pgsidecarbuilddiff

import "github.com/ianweedlun/notthott/head/internal/pgkeys"

// OriginKey is the fixed sidecar origin for the 71542 vs 71619 build pair.
const OriginKey = pgkeys.BuildDiffOriginKey

// ParserVersion is stored on source_snapshots rows written by this producer.
const ParserVersion = "pgbuilddiff-v1"

// Default source paths (pinned client DB2 extractions).
const (
	DefaultPathA = "/home/ian/notthott-data/wowf-1.60.1.71542.sqlite"
	DefaultPathB = "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite"
)

// FieldChange is one changed column value between builds.
type FieldChange struct {
	Field string `json:"field"`
	From  string `json:"from"`
	To    string `json:"to"`
}

// AddedEntry is one added (or removed) row ID with its display label.
type AddedEntry struct {
	ID    int64  `json:"id"`
	Label string `json:"label"`
}

// ModifiedSampleRow is one row of the capped modified sample (first 25 rows,
// changes capped to first 4).
type ModifiedSampleRow struct {
	RowID   int64         `json:"row_id"`
	Label   string        `json:"label"`
	Changes []FieldChange `json:"changes"`
}

// ModifiedAllRow is one fully-uncapped modified row, populated only for
// SpellEffect and SpellMisc.
type ModifiedAllRow struct {
	RowID      int64         `json:"row_id"`
	Label      string        `json:"label"`
	SpellID    int64         `json:"spell_id"`
	Effect     int64         `json:"effect"`
	EffectAura int64         `json:"effect_aura"`
	SpellName  string        `json:"spell_name"`
	Changes    []FieldChange `json:"changes"`
}

// TableSummary mirrors the legacy builddiff table summary shape.
type TableSummary struct {
	Name     string `json:"name"`
	RowsA    int64  `json:"rows_a"`
	RowsB    int64  `json:"rows_b"`
	NetDelta int64  `json:"net_delta"`
	Added    int    `json:"added"`
	Removed  int    `json:"removed"`
	Modified int    `json:"modified"`
	LabelCol string `json:"label_col,omitempty"`
}

// TablePayload is the Vault source_records payload for one common table.
type TablePayload struct {
	Name           string              `json:"name"`
	SkipReason     string              `json:"skip_reason"`
	RowsA          int64               `json:"rows_a,omitempty"`
	RowsB          int64               `json:"rows_b,omitempty"`
	NetDelta       int64               `json:"net_delta,omitempty"`
	Added          int                 `json:"added,omitempty"`
	Removed        int                 `json:"removed,omitempty"`
	Modified       int                 `json:"modified,omitempty"`
	LabelCol       string              `json:"label_col,omitempty"`
	AddedList      []AddedEntry        `json:"added_list"`
	RemovedList    []AddedEntry        `json:"removed_list"`
	ModifiedSample []ModifiedSampleRow `json:"modified_sample"`
	ModifiedAll    []ModifiedAllRow    `json:"modified_all"`
}

// MetaPayload is the Vault source_records payload for the pair meta record.
type MetaPayload struct {
	OriginKey         string `json:"origin_key"`
	SnapshotAID       int64  `json:"snapshot_a_id"`
	SnapshotBID       int64  `json:"snapshot_b_id"`
	BuildA            string `json:"build_a"`
	BuildB            string `json:"build_b"`
	FileNameA         string `json:"file_name_a"`
	FileNameB         string `json:"file_name_b"`
	SHA256A           string `json:"sha256_a"`
	SHA256B           string `json:"sha256_b"`
	BuildKeyA         string `json:"build_key_a"`
	BuildKeyB         string `json:"build_key_b"`
	TotalClientTables int    `json:"total_client_tables"`
	TablesChanged     int    `json:"tables_changed"`
	TablesUnchanged   int    `json:"tables_unchanged"`
	ComputeMS         int64  `json:"compute_ms"`
}

// Result is the full offline comparison result for one build pair.
type Result struct {
	BuildA            string
	BuildB            string
	FileNameA         string
	FileNameB         string
	SHA256A           string
	SHA256B           string
	BuildKeyA         string
	BuildKeyB         string
	TotalClientTables int
	TablesChanged     int
	TablesUnchanged   int
	ComputeMS         int64
	Tables            []TablePayload
}
