package oracle2

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// S4-C data layer: the held diff sidecars, the data-release index and the
// served-pin checks. Decision (documented in head/README.md): the diff pages
// and data-release pages read the held, pinned artifacts read-only as a
// pinned display layer (option b). No live-vs-era diff is recomputed from
// PostgreSQL: the statement store only carries the served build, so the held
// diff PG sidecars (hashes + pins, never raw values) are the authoritative source.

const (
	// DefaultDiffOriginKey is the held Forever-vs-Classic-Era diff origin.
	DefaultDiffOriginKey = "artifact-diff-forever-vs-era"
	// DefaultReleaseIndexPath is the held data-release metadata index.
	DefaultReleaseIndexPath = "/home/ian/notthott-data/release-index-2026-12-23.json"
	// DefaultAuditLogPath is the Python head's default correction audit log.
	DefaultAuditLogPath = "corrections.jsonl"
)

// DiffPolicyLiveOnly / DiffPolicyLiveVsEra are the two publication policies
// (owner ruling D1, 2026-12-23). PTR artifacts never publish under any policy.
const (
	DiffPolicyLiveOnly  = "live_only"
	DiffPolicyLiveVsEra = "live_vs_era"
)

// DiffPolicies lists the accepted publication-policy values.
var DiffPolicies = []string{DiffPolicyLiveOnly, DiffPolicyLiveVsEra}

// DiffKinds is the canonical display order for the five diffed kinds.
var DiffKinds = []string{"item", "spell", "quest", "npc", "object"}

// DiffVerdicts lists the verdict filter values accepted on /diff.
var DiffVerdicts = []string{"all", "only_live", "only_era", "changed", "unchanged"}

const (
	// DiffPageSize is the HTML per-record page size (Python parity constant).
	DiffPageSize = 50
	// DiffMaxPageSize is the API page_size upper bound.
	DiffMaxPageSize = 100
)

var (
	releaseIDRe   = regexp.MustCompile(`^v\d{4}\.\d{1,2}\.\d{1,4}$`)
	ptrBuildRe    = regexp.MustCompile(`^1\.60\.2\.`)
	diffRequired  = []string{"pg_diff_meta", "pg_diff_table", "pg_diff_entity", "pg_diff_kind_summary", "pg_diff_field_status"}
	repinTriggers = []string{"build-pin-change", "layer-reimport", "rules-version-change", "other"}
)

// ResolveDiffDBPath returns the configured diff origin (or source file path
// accepted by OpenDiffStorePG). An explicitly set NOTTHOTT_DIFF_DB wins
// (empty means "unattached"); otherwise the held default origin is used.
func ResolveDiffDBPath() string {
	if v, ok := os.LookupEnv("NOTTHOTT_DIFF_DB"); ok {
		return v
	}
	return DefaultDiffOriginKey
}

// ResolveReleaseIndexPath returns the configured release index JSON path. An
// explicitly set NOTTHOTT_RELEASE_INDEX wins (empty means "unattached");
// otherwise the held default path is used.
func ResolveReleaseIndexPath() string {
	if v, ok := os.LookupEnv("NOTTHOTT_RELEASE_INDEX"); ok {
		return v
	}
	return DefaultReleaseIndexPath
}

// ResolveDiffPolicy returns the operator override policy, if any. An
// unconfigured policy falls back to the current release's recorded policy.
func ResolveDiffPolicy() string {
	return strings.TrimSpace(os.Getenv("NOTTHOTT_DIFF_POLICY"))
}

// ResolveAuditLogPath returns the append-only corrections audit log path.
func ResolveAuditLogPath() string {
	if v, ok := os.LookupEnv("NOTTHOTT_AUDIT_LOG"); ok && v != "" {
		return v
	}
	return DefaultAuditLogPath
}

// ---------------------------------------------------------------------------
// Diff artifact (preloaded PG sidecars)
// ---------------------------------------------------------------------------

// DiffSide holds one side's pin metadata from the diff artifact.
type DiffSide struct {
	Product             string
	Version             string
	BuildKey            string
	Locale              string
	Source              string
	DbcacheStatus       string
	DbcacheSHA256       string
	ExportedAt          string
	FileName            string
	DefsWOWDBDefsCommit string
}

// DiffStore is a read-only view of one pinned diff artifact (schema v1),
// served from the preloaded PostgreSQL pg_diff_* sidecars.
type DiffStore struct {
	pool       *pgxpool.Pool
	ctx        context.Context
	originKey  string
	snapshotID int64
	filePath   string
	fileSHA    string
	meta       map[string]string
	// Kinds is the artifact's own recorded kind list (JSON diff.kinds).
	Kinds []string
}

func (s *DiffStore) queryCtx() context.Context {
	if s != nil && s.ctx != nil {
		return s.ctx
	}
	return context.Background()
}

// ArtifactSHA256 returns the source file SHA-256 recorded in source_snapshots.
func (s *DiffStore) ArtifactSHA256() string {
	if s == nil {
		return ""
	}
	return s.fileSHA
}

// ArtifactFilePath returns the source file path recorded in source_snapshots.
func (s *DiffStore) ArtifactFilePath() string {
	if s == nil {
		return ""
	}
	return s.filePath
}

// DiffStoreError reports a missing, unreadable or unsupported diff artifact.
type DiffStoreError struct{ msg string }

func (e *DiffStoreError) Error() string { return e.msg }

// OpenDiffStorePG opens the diff sidecars for originOrPath (an origin_key or
// a recorded source file_path) and validates the pinned metadata.
func OpenDiffStorePG(ctx context.Context, pool *pgxpool.Pool, originOrPath string) (*DiffStore, error) {
	if pool == nil {
		return nil, &DiffStoreError{msg: "diff artifact unavailable in PostgreSQL"}
	}
	if strings.TrimSpace(originOrPath) == "" {
		return nil, &DiffStoreError{msg: "diff artifact path is empty"}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	s := &DiffStore{pool: pool, ctx: ctx}
	err := pool.QueryRow(ctx, `SELECT origin_key, snapshot_id, COALESCE(file_path, ''), COALESCE(file_sha256, '') FROM public.source_snapshots WHERE file_path = $1 OR origin_key = $2 ORDER BY CASE WHEN origin_key = $2 THEN 0 ELSE 1 END LIMIT 1`, originOrPath, originOrPath).Scan(&s.originKey, &s.snapshotID, &s.filePath, &s.fileSHA)
	if err != nil {
		return nil, &DiffStoreError{msg: "diff artifact unavailable in PostgreSQL"}
	}
	if err := s.validate(); err != nil {
		return nil, err
	}
	return s, nil
}

// Close is a no-op: the DiffStore borrows the shared server pool and must
// never close it.
func (s *DiffStore) Close() error { return nil }

func (s *DiffStore) validate() error {
	if s.pool == nil {
		return &DiffStoreError{msg: "diff artifact unavailable in PostgreSQL"}
	}
	var missing []string
	for _, tbl := range diffRequired {
		var reg *string
		if err := s.pool.QueryRow(s.queryCtx(), `SELECT to_regclass($1)::text`, "public."+tbl).Scan(&reg); err != nil {
			return &DiffStoreError{msg: fmt.Sprintf("diff artifact unreadable: %v", err)}
		}
		if reg == nil {
			missing = append(missing, tbl)
		}
	}
	if len(missing) > 0 {
		return &DiffStoreError{msg: "not a diff artifact: missing tables " + strings.Join(missing, ", ")}
	}
	s.meta = map[string]string{}
	mrows, err := s.pool.Query(s.queryCtx(), `SELECT meta_key, COALESCE(meta_value, '') FROM public.pg_diff_meta WHERE origin_key = $1`, s.originKey)
	if err != nil {
		return &DiffStoreError{msg: fmt.Sprintf("diff artifact unreadable: %v", err)}
	}
	for mrows.Next() {
		var k, v string
		if err := mrows.Scan(&k, &v); err != nil {
			mrows.Close()
			return &DiffStoreError{msg: fmt.Sprintf("diff artifact unreadable: %v", err)}
		}
		s.meta[k] = v
	}
	if err := mrows.Err(); err != nil {
		mrows.Close()
		return &DiffStoreError{msg: fmt.Sprintf("diff artifact unreadable: %v", err)}
	}
	mrows.Close()
	for _, key := range []string{
		"diff.tool_version", "diff.schema_version", "diff.kinds",
		"live._meta.build_version", "era._meta.build_version",
	} {
		if _, ok := s.meta[key]; !ok {
			return &DiffStoreError{msg: "diff artifact lacks " + key}
		}
	}
	if s.meta["diff.schema_version"] != "1" {
		return &DiffStoreError{msg: fmt.Sprintf("unsupported diff schema version %s (expected 1)", s.meta["diff.schema_version"])}
	}
	if err := json.Unmarshal([]byte(s.meta["diff.kinds"]), &s.Kinds); err != nil {
		return &DiffStoreError{msg: "diff.kinds meta is not valid JSON"}
	}
	if len(s.Kinds) == 0 {
		return &DiffStoreError{msg: "diff.kinds meta is empty"}
	}
	return nil
}

func (s *DiffStore) side(prefix string) DiffSide {
	m := s.meta
	get := func(k string) string { return m[prefix+k] }
	dbcache := get("._meta.dbcache_status")
	if dbcache == "" {
		dbcache = "missing"
	}
	buildKey := get("._meta.build_key")
	dbcacheSHA := get("._meta.dbcache_sha256")
	return DiffSide{
		Product:             get("._meta.product"),
		Version:             get("._meta.build_version"),
		BuildKey:            buildKey,
		Locale:              get("._meta.locale"),
		Source:              get("._meta.source"),
		DbcacheStatus:       dbcache,
		DbcacheSHA256:       dbcacheSHA,
		ExportedAt:          get("._meta.exported_at"),
		FileName:            get(".file_name"),
		DefsWOWDBDefsCommit: get("._meta.defs_wowdbdefs_commit"),
	}
}

// LivePin returns the live-side pin from diff_meta.
func (s *DiffStore) LivePin() DiffSide { return s.side("live") }

// EraPin returns the other-side pin from diff_meta.
func (s *DiffStore) EraPin() DiffSide { return s.side("era") }

// ToolVersion returns the artifact's recorded diff tool version.
func (s *DiffStore) ToolVersion() string { return s.meta["diff.tool_version"] }

// SchemaVersion returns the artifact's recorded schema version string.
func (s *DiffStore) SchemaVersion() string { return s.meta["diff.schema_version"] }

// ArtifactClass classifies the artifact from its own pins:
// live_to_live | cross_product | ptr_internal.
func (s *DiffStore) ArtifactClass() string {
	live := s.LivePin()
	era := s.EraPin()
	if ptrBuildRe.MatchString(live.Version) || ptrBuildRe.MatchString(era.Version) {
		return "ptr_internal"
	}
	if live.Product == era.Product {
		return "live_to_live"
	}
	return "cross_product"
}

// StaleVsManifest reports whether the artifact's live pin differs from the
// served build. An unknown served build is stale (pin cannot be confirmed).
func (s *DiffStore) StaleVsManifest(servedBuild string) bool {
	return servedBuild == "" || servedBuild != s.LivePin().Version
}

// HasKind reports whether the artifact covers kind.
func (s *DiffStore) HasKind(kind string) bool {
	for _, k := range s.Kinds {
		if k == kind {
			return true
		}
	}
	return false
}

// DiffKindCount is one row of the kind summary (counts from the artifact).
type DiffKindCount struct {
	Kind      string
	OnlyLive  int64
	OnlyEra   int64
	Changed   int64
	Unchanged int64
	Total     int64
}

// KindSummary returns per-kind verdict counts in the artifact's kind order.
func (s *DiffStore) KindSummary() ([]DiffKindCount, error) {
	type counts struct{ onlyLive, onlyEra, changed, unchanged int64 }
	byKind := map[string]*counts{}
	if s.pool == nil {
		return nil, fmt.Errorf("query diff_kind_summary: diff store pool is nil")
	}
	rows, err := s.pool.Query(s.queryCtx(), `SELECT kind, verdict, COALESCE("count", 0) FROM public.pg_diff_kind_summary WHERE origin_key = $1`, s.originKey)
	if err != nil {
		return nil, fmt.Errorf("query diff_kind_summary: %w", err)
	}
	for rows.Next() {
		var kind, verdict string
		var n int64
		if err := rows.Scan(&kind, &verdict, &n); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan diff_kind_summary: %w", err)
		}
		c := byKind[kind]
		if c == nil {
			c = &counts{}
			byKind[kind] = c
		}
		switch verdict {
		case "only_live":
			c.onlyLive = n
		case "only_era":
			c.onlyEra = n
		case "changed":
			c.changed = n
		case "unchanged":
			c.unchanged = n
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("iterate diff_kind_summary: %w", err)
	}
	rows.Close()
	out := make([]DiffKindCount, 0, len(s.Kinds))
	for _, kind := range s.Kinds {
		c := byKind[kind]
		if c == nil {
			c = &counts{}
		}
		out = append(out, DiffKindCount{
			Kind: kind, OnlyLive: c.onlyLive, OnlyEra: c.onlyEra,
			Changed: c.changed, Unchanged: c.unchanged,
			Total: c.onlyLive + c.onlyEra + c.changed + c.unchanged,
		})
	}
	return out, nil
}

// DiffFieldRow is one raw diff_field_status row.
type DiffFieldRow struct {
	Kind   string `json:"kind"`
	Field  string `json:"field"`
	Status string `json:"status"`
	Count  int64  `json:"count"`
}

// FieldRows returns the raw diff_field_status rows ordered deterministically.
func (s *DiffStore) FieldRows() ([]DiffFieldRow, error) {
	if s.pool == nil {
		return nil, fmt.Errorf("query diff_field_status: diff store pool is nil")
	}
	rows, err := s.pool.Query(s.queryCtx(), `SELECT kind, field, status, COALESCE("count", 0) FROM public.pg_diff_field_status WHERE origin_key = $1 ORDER BY kind, field, status`, s.originKey)
	if err != nil {
		return nil, fmt.Errorf("query diff_field_status: %w", err)
	}
	defer rows.Close()
	var out []DiffFieldRow
	for rows.Next() {
		var r DiffFieldRow
		if err := rows.Scan(&r.Kind, &r.Field, &r.Status, &r.Count); err != nil {
			return nil, fmt.Errorf("scan diff_field_status: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate diff_field_status: %w", err)
	}
	return out, nil
}

type diffFieldSpec struct {
	field   string
	options []diffFieldOption
}

type diffFieldOption struct {
	srcIdx     int
	candidates []string
}

type diffKindSpec struct {
	sourceCandidates [][]string
	fields           []diffFieldSpec
}

// diffKindSpecs mirrors diff_exports.KIND_SPECS (versioned engine spec): the
// field roster and per-side column resolution used to classify a field as
// compared / one-side-only / not-compared.
var diffKindSpecs = map[string]diffKindSpec{
	"item": {
		sourceCandidates: [][]string{{"ItemSparse"}, {"Item"}},
		fields: []diffFieldSpec{
			{"name", []diffFieldOption{{0, []string{"Display_lang", "Name_lang", "Display1_lang"}}}},
			{"quality", []diffFieldOption{{0, []string{"OverallQualityID", "QualityID", "Quality"}}}},
			{"item_level", []diffFieldOption{{0, []string{"ItemLevel"}}}},
			{"required_level", []diffFieldOption{{0, []string{"RequiredLevel"}}}},
			{"class", []diffFieldOption{{0, []string{"ClassID", "Class_Id", "Class"}}, {1, []string{"ClassID", "Class_Id", "Class"}}}},
			{"subclass", []diffFieldOption{{0, []string{"SubclassID", "Subclass_Id", "Subclass"}}, {1, []string{"SubclassID", "Subclass_Id", "Subclass"}}}},
		},
	},
	"spell": {
		sourceCandidates: [][]string{{"SpellName"}, {"Spell"}, {"SpellLevels"}},
		fields: []diffFieldSpec{
			{"name", []diffFieldOption{{0, []string{"Name_lang", "Name"}}}},
			{"rank", []diffFieldOption{{1, []string{"NameSubtext_lang", "Rank_lang", "Rank"}}, {0, []string{"Rank_lang", "Rank"}}}},
			{"base_level", []diffFieldOption{{2, []string{"BaseLevel"}}}},
			{"spell_level", []diffFieldOption{{2, []string{"SpellLevel"}}}},
		},
	},
	"quest": {
		sourceCandidates: [][]string{{"QuestV2", "Quest"}},
		fields: []diffFieldSpec{
			{"title", []diffFieldOption{{0, []string{"Title_lang", "Title", "QuestTitle_lang", "Name_lang"}}}},
			{"level", []diffFieldOption{{0, []string{"Level", "QuestLevel", "MinLevel"}}}},
			{"zone", []diffFieldOption{{0, []string{"ZoneID", "ZoneId", "AreaID", "AreaId", "QuestSortID"}}}},
			{"objectives_text", []diffFieldOption{{0, []string{"Objectives_lang", "ObjectivesText_lang", "ObjectiveText_lang", "Description_lang"}}}},
			{"unique_bit_flag", []diffFieldOption{{0, []string{"UniqueBitFlag"}}}},
		},
	},
	"npc": {
		sourceCandidates: [][]string{{"Creature"}},
		fields: []diffFieldSpec{
			{"name", []diffFieldOption{{0, []string{"Name_lang", "Name"}}}},
			{"level_min", []diffFieldOption{{0, []string{"MinLevel", "LevelMin", "MinLevelID"}}}},
			{"level_max", []diffFieldOption{{0, []string{"MaxLevel", "LevelMax", "MaxLevelID"}}}},
			{"faction", []diffFieldOption{{0, []string{"FactionID", "FactionId", "Faction"}}}},
			{"zone", []diffFieldOption{{0, []string{"ZoneID", "ZoneId", "AreaID", "AreaId"}}}},
		},
	},
	"object": {
		sourceCandidates: [][]string{{"GameObjects", "GameObject"}},
		fields: []diffFieldSpec{
			{"name", []diffFieldOption{{0, []string{"Name_lang", "Name"}}}},
			{"type", []diffFieldOption{{0, []string{"TypeID", "TypeId", "Type"}}}},
		},
	},
}

// DiffFieldBreakdownRow is one per-kind/spec-field comparison state.
type DiffFieldBreakdownRow struct {
	Kind     string
	Field    string
	State    string // compared | live_only_side | other_only_side | not_compared
	Changed  int64
	OnlyLive int64
	OnlyEra  int64
}

func (s *DiffStore) tablesOnSide(side string) (map[string][]string, error) {
	rowsCol := "live_rows"
	colsCol := "live_column_names_json"
	if side != "live" {
		rowsCol = "era_rows"
		colsCol = "era_column_names_json"
	}
	if s.pool == nil {
		return nil, fmt.Errorf("query diff_table: diff store pool is nil")
	}
	rows, err := s.pool.Query(s.queryCtx(), fmt.Sprintf(`SELECT table_name, %s, %s FROM public.pg_diff_table WHERE origin_key = $1`, rowsCol, colsCol), s.originKey)
	if err != nil {
		return nil, fmt.Errorf("query diff_table: %w", err)
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var name string
		var rowCount sql.NullInt64
		var cols sql.NullString
		if err := rows.Scan(&name, &rowCount, &cols); err != nil {
			return nil, fmt.Errorf("scan diff_table: %w", err)
		}
		if !rowCount.Valid {
			continue
		}
		var list []string
		if cols.Valid && cols.String != "" {
			if err := json.Unmarshal([]byte(cols.String), &list); err != nil {
				list = nil
			}
		}
		out[name] = list
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate diff_table: %w", err)
	}
	return out, nil
}

func diffFieldResolved(field string, spec diffKindSpec, tables map[string][]string) bool {
	resolved := make([]string, len(spec.sourceCandidates))
	for i, candidates := range spec.sourceCandidates {
		found := ""
		for _, c := range candidates {
			if _, ok := tables[c]; ok {
				found = c
				break
			}
		}
		resolved[i] = found
	}
	for _, fs := range spec.fields {
		if fs.field != field {
			continue
		}
		for _, opt := range fs.options {
			if opt.srcIdx < 0 || opt.srcIdx >= len(resolved) {
				continue
			}
			table := resolved[opt.srcIdx]
			if table == "" {
				continue
			}
			cols := map[string]bool{}
			for _, c := range tables[table] {
				cols[strings.ToLower(c)] = true
			}
			for _, cand := range opt.candidates {
				if cols[strings.ToLower(cand)] {
					return true
				}
			}
		}
		return false
	}
	return false
}

// FieldBreakdown mirrors the Python head's per-kind/spec-field status view.
func (s *DiffStore) FieldBreakdown() ([]DiffFieldBreakdownRow, error) {
	type key struct{ kind, field string }
	statusRows := map[key]map[string]int64{}
	frows, err := s.FieldRows()
	if err != nil {
		return nil, err
	}
	for _, r := range frows {
		k := key{r.Kind, r.Field}
		if statusRows[k] == nil {
			statusRows[k] = map[string]int64{}
		}
		statusRows[k][r.Status] = r.Count
	}
	liveTables, err := s.tablesOnSide("live")
	if err != nil {
		return nil, err
	}
	eraTables, err := s.tablesOnSide("era")
	if err != nil {
		return nil, err
	}
	var out []DiffFieldBreakdownRow
	for _, kind := range s.Kinds {
		spec, ok := diffKindSpecs[kind]
		if !ok {
			continue
		}
		for _, fs := range spec.fields {
			resLive := diffFieldResolved(fs.field, spec, liveTables)
			resEra := diffFieldResolved(fs.field, spec, eraTables)
			state := "not_compared"
			switch {
			case resLive && resEra:
				state = "compared"
			case resLive:
				state = "live_only_side"
			case resEra:
				state = "other_only_side"
			}
			c := statusRows[key{kind, fs.field}]
			out = append(out, DiffFieldBreakdownRow{
				Kind: kind, Field: fs.field, State: state,
				Changed: c["changed"], OnlyLive: c["only-live"], OnlyEra: c["only-era"],
			})
		}
	}
	return out, nil
}

// DiffCensusTable is one table delta row in the census.
type DiffCensusTable struct {
	Table    string
	Both     int64
	Changed  int64
	OnlyLive int64
	OnlyEra  int64
}

// DiffCensusSkipped is a skipped shared table and its reason.
type DiffCensusSkipped struct {
	Table  string
	Reason string
}

// DiffCensus summarizes the artifact's diff_table census.
type DiffCensus struct {
	Shared    int
	LiveOnly  int
	EraOnly   int
	Skipped   []DiffCensusSkipped
	TopDeltas []DiffCensusTable
}

// Census returns the table census (status counts, skipped tables, top deltas).
func (s *DiffStore) Census() (DiffCensus, error) {
	var out DiffCensus
	if s.pool == nil {
		return out, fmt.Errorf("query diff_table census: diff store pool is nil")
	}
	rows, err := s.pool.Query(s.queryCtx(), `SELECT table_name, status, both_rows, only_live, only_era, changed, id_column_live, id_column_era FROM public.pg_diff_table WHERE origin_key = $1`, s.originKey)
	if err != nil {
		return out, fmt.Errorf("query diff_table census: %w", err)
	}
	defer rows.Close()
	var deltas []DiffCensusTable
	for rows.Next() {
		var table, status string
		var both, onlyLive, onlyEra, changed sql.NullInt64
		var idLive, idEra sql.NullString
		if err := rows.Scan(&table, &status, &both, &onlyLive, &onlyEra, &changed, &idLive, &idEra); err != nil {
			return out, fmt.Errorf("scan diff_table census: %w", err)
		}
		switch status {
		case "shared":
			out.Shared++
		case "live_only":
			out.LiveOnly++
		case "era_only":
			out.EraOnly++
		}
		if status == "shared" && !both.Valid {
			reason := "ID columns differ beyond case"
			if strings.TrimSpace(idLive.String) == "" || strings.TrimSpace(idEra.String) == "" {
				reason = "no ID column on one side"
			}
			out.Skipped = append(out.Skipped, DiffCensusSkipped{Table: table, Reason: reason})
		}
		if both.Valid {
			deltas = append(deltas, DiffCensusTable{
				Table: table, Both: both.Int64, Changed: changed.Int64,
				OnlyLive: onlyLive.Int64, OnlyEra: onlyEra.Int64,
			})
		}
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("iterate diff_table census: %w", err)
	}
	sort.SliceStable(deltas, func(i, j int) bool {
		di := deltas[i].Changed + deltas[i].OnlyLive + deltas[i].OnlyEra
		dj := deltas[j].Changed + deltas[j].OnlyLive + deltas[j].OnlyEra
		if di != dj {
			return di > dj
		}
		return deltas[i].Table < deltas[j].Table
	})
	if len(deltas) > 10 {
		deltas = deltas[:10]
	}
	out.TopDeltas = deltas
	return out, nil
}

// SharedColumnMismatchCount counts shared tables whose column lists differ.
func (s *DiffStore) SharedColumnMismatchCount() (int, error) {
	var n int
	if s.pool == nil {
		return 0, fmt.Errorf("query shared column mismatch: diff store pool is nil")
	}
	err := s.pool.QueryRow(s.queryCtx(), `SELECT count(*) FROM public.pg_diff_table WHERE origin_key = $1 AND status = 'shared' AND (COALESCE(only_live_columns, 0) > 0 OR COALESCE(only_era_columns, 0) > 0)`, s.originKey).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("query shared column mismatch: %w", err)
	}
	return n, nil
}

// DiffEntityRow is one per-record diff verdict row (field names only).
type DiffEntityRow struct {
	Kind          string   `json:"kind"`
	EntityID      string   `json:"entity_id"`
	Verdict       string   `json:"verdict"`
	ChangedFields []string `json:"changed_fields"`
}

// Entities returns one page of per-record verdicts ordered by numeric
// entity_id (matching the artifact's deterministic insert order), plus the
// total matching count.
func (s *DiffStore) Entities(kind, verdict string, page, pageSize int) ([]DiffEntityRow, int, error) {
	if page < 1 {
		page = 1
	}
	if s.pool == nil {
		return nil, 0, fmt.Errorf("count diff_entity: diff store pool is nil")
	}
	args := []any{s.snapshotID, kind}
	where := "WHERE snapshot_id = $1 AND kind = $2"
	if verdict != "all" {
		args = append(args, verdict)
		where += fmt.Sprintf(" AND verdict = $%d", len(args))
	}
	var total int64
	if err := s.pool.QueryRow(s.queryCtx(), "SELECT count(*) FROM public.pg_diff_entity "+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count diff_entity: %w", err)
	}
	rows := []DiffEntityRow{}
	if pageSize > 0 && (page-1)*pageSize < int(total) {
		qargs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
		limitArg := len(args) + 1
		offsetArg := len(args) + 2
		r, err := s.pool.Query(s.queryCtx(), fmt.Sprintf(`SELECT entity_id, verdict, changed_fields_json FROM public.pg_diff_entity %s ORDER BY entity_id::bigint LIMIT $%d OFFSET $%d`, where, limitArg, offsetArg), qargs...)
		if err != nil {
			return nil, 0, fmt.Errorf("query diff_entity: %w", err)
		}
		for r.Next() {
			var eid, verdictStr, fieldsJSON sql.NullString
			if err := r.Scan(&eid, &verdictStr, &fieldsJSON); err != nil {
				r.Close()
				return nil, 0, fmt.Errorf("scan diff_entity: %w", err)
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
			rows = append(rows, DiffEntityRow{
				Kind: kind, EntityID: eid.String, Verdict: verdictStr.String, ChangedFields: names,
			})
		}
		if err := r.Err(); err != nil {
			r.Close()
			return nil, 0, fmt.Errorf("iterate diff_entity: %w", err)
		}
		r.Close()
	}
	return rows, int(total), nil
}

// Caveats returns the deterministic honesty caveats that ride with every value.
func (s *DiffStore) Caveats() []string {
	var out []string
	live := s.LivePin()
	era := s.EraPin()
	if s.ArtifactClass() == "cross_product" {
		out = append(out, fmt.Sprintf(
			"Different product/branch — this is not a like-for-like build delta (%s vs %s).",
			live.Product, era.Product))
	}
	if live.DbcacheStatus != era.DbcacheStatus {
		out = append(out, fmt.Sprintf(
			"Hotfix boundary: the live side carries dbcache %s, the other side %s — some 'changed' rows may reflect the hotfix layer, not branch differences.",
			live.DbcacheStatus, era.DbcacheStatus))
	}
	if n, err := s.SharedColumnMismatchCount(); err == nil && n > 0 {
		out = append(out, fmt.Sprintf(
			"%d shared tables differ in column lists; comparison uses the intersection of column names, keyed by id.", n))
	}
	out = append(out, "Quest/NPC field coverage is partial by construction: a field whose columns are absent on one side is reported as not-compared or one-side-only, never as zero.")
	return out
}

// DiffPolicyDecision applies the explicit publication gate. Returns
// (publishable, code, message); code is "" when the diff may be served.
func DiffPolicyDecision(store *DiffStore, policy string) (bool, string, string) {
	if policy == "" {
		return false, "policy_unconfigured", "Diff publish policy is not configured; no diff is served until an operator records one (live_only or live_vs_era)."
	}
	if policy != DiffPolicyLiveOnly && policy != DiffPolicyLiveVsEra {
		return false, "policy_invalid", fmt.Sprintf("Unknown diff publish policy '%s'.", policy)
	}
	cls := store.ArtifactClass()
	if cls == "ptr_internal" {
		return false, "ptr_internal_only", "The attached artifact involves a PTR-namespace build; PTR diffs stay internal-only under every policy."
	}
	if policy == DiffPolicyLiveOnly && cls != "live_to_live" {
		return false, "policy_live_only", "No publishable live-to-live diff is attached; the attached artifact is a cross-product (Forever-vs-Era) diff, which the live_only policy does not publish."
	}
	return true, "", ""
}

// ---------------------------------------------------------------------------
// Data-release index (private JSON artifact, strict loader)
// ---------------------------------------------------------------------------

// ReleaseIndexError reports a malformed release index; the loader rejects the
// whole index (routes never show a partial index).
type ReleaseIndexError struct{ msg string }

func (e *ReleaseIndexError) Error() string { return e.msg }

// ReleaseHotfix is the hotfix block inside a release build pin.
type ReleaseHotfix struct {
	Status        string `json:"status"`
	DbcacheSHA256 string `json:"dbcache_sha256"`
}

// ReleaseBuild is a release's build pin.
type ReleaseBuild struct {
	Product  string         `json:"product"`
	Version  string         `json:"version"`
	BuildKey string         `json:"build_key"`
	Locale   string         `json:"locale"`
	Hotfix   *ReleaseHotfix `json:"hotfix"`
}

// ReleaseLayer is one pinned input layer.
type ReleaseLayer struct {
	Artifact     string  `json:"artifact"`
	Layer        string  `json:"layer"`
	SourceType   string  `json:"source_type"`
	Commit       *string `json:"commit"`
	Release      *string `json:"release"`
	Namespace    string  `json:"namespace"`
	TargetBuild  string  `json:"target_build"`
	RetrievedAt  *string `json:"retrieved_at"`
	SHA256       string  `json:"sha256"`
	RulesVersion *string `json:"rules_version"`
}

// ReleaseDiffSide is one side pin inside a release's diff block.
type ReleaseDiffSide struct {
	Product  string `json:"product"`
	Version  string `json:"version"`
	BuildKey string `json:"build_key"`
}

// ReleaseDiff is a release's diff pin.
type ReleaseDiff struct {
	ID            string          `json:"id"`
	SchemaVersion string          `json:"schema_version"`
	Live          ReleaseDiffSide `json:"live"`
	Era           ReleaseDiffSide `json:"era"`
	SHA256        string          `json:"sha256"`
	Policy        string          `json:"policy"`
}

// ReleasePolicy is a release's publication policy.
type ReleasePolicy struct {
	DiffPublish string `json:"diff_publish"`
}

// Release is one vYYYY.M.P data release record.
type Release struct {
	ID           string         `json:"id"`
	CreatedAt    string         `json:"created_at"`
	Build        ReleaseBuild   `json:"build"`
	Layers       []ReleaseLayer `json:"layers"`
	Diff         *ReleaseDiff   `json:"diff"`
	RepinTrigger string         `json:"repin_trigger"`
	Policy       ReleasePolicy  `json:"policy"`
	// raw is the verbatim record (for API passthrough if ever needed).
	raw json.RawMessage
}

// Raw returns the verbatim JSON record.
func (r Release) Raw() json.RawMessage { return r.raw }

// ReleaseIndex is the parsed release metadata index in recorded order.
type ReleaseIndex struct {
	SchemaVersion int       `json:"schema_version"`
	Releases      []Release `json:"releases"`
}

// ValidReleaseID reports whether rid matches vYYYY.M.P with month 1-12.
func ValidReleaseID(rid string) bool {
	if !releaseIDRe.MatchString(rid) {
		return false
	}
	parts := strings.Split(rid, ".")
	month, err := strconv.Atoi(parts[1])
	if err != nil {
		return false
	}
	return month >= 1 && month <= 12
}

func parseISO8601(value string) (time.Time, error) {
	text := strings.TrimSpace(value)
	if text == "" {
		return time.Time{}, errors.New("empty timestamp")
	}
	if strings.HasSuffix(text, "z") {
		text = text[:len(text)-1] + "Z"
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02T15:04:05.999999999",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, text); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("not ISO-8601: %q", value)
}

func containsString(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

// LoadReleaseIndex loads and strictly validates the private release index.
func LoadReleaseIndex(path string) ([]Release, error) {
	if strings.TrimSpace(path) == "" {
		return nil, &ReleaseIndexError{msg: "release index path is empty"}
	}
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, &ReleaseIndexError{msg: fmt.Sprintf("release index unreadable (%T)", err)}
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, &ReleaseIndexError{msg: fmt.Sprintf("release index is not valid JSON: %v", err)}
	}
	relRaw, ok := doc["releases"]
	if !ok {
		return nil, &ReleaseIndexError{msg: "release index must be an object with a 'releases' array"}
	}
	var items []json.RawMessage
	if err := json.Unmarshal(relRaw, &items); err != nil {
		return nil, &ReleaseIndexError{msg: "release index must be an object with a 'releases' array"}
	}
	releases := make([]Release, 0, len(items))
	seen := map[string]bool{}
	var lastDT time.Time
	hasLast := false
	requiredKeys := []string{"id", "created_at", "build", "layers", "diff", "repin_trigger", "policy"}
	for i, item := range items {
		where := fmt.Sprintf("release #%d", i+1)
		var rec map[string]json.RawMessage
		if err := json.Unmarshal(item, &rec); err != nil {
			return nil, &ReleaseIndexError{msg: where + ": not an object"}
		}
		var missing []string
		for _, k := range requiredKeys {
			if _, ok := rec[k]; !ok {
				missing = append(missing, k)
			}
		}
		if len(missing) > 0 {
			return nil, &ReleaseIndexError{msg: where + ": missing keys " + strings.Join(missing, ", ")}
		}
		var rel Release
		if err := json.Unmarshal(item, &rel); err != nil {
			return nil, &ReleaseIndexError{msg: fmt.Sprintf("%s: %v", where, err)}
		}
		rel.raw = append(json.RawMessage(nil), item...)
		if !ValidReleaseID(rel.ID) {
			return nil, &ReleaseIndexError{msg: fmt.Sprintf("%s: id %q does not match vYYYY.M.P", where, rel.ID)}
		}
		if seen[rel.ID] {
			return nil, &ReleaseIndexError{msg: where + ": duplicate release id " + rel.ID}
		}
		seen[rel.ID] = true
		dt, err := parseISO8601(rel.CreatedAt)
		if err != nil {
			return nil, &ReleaseIndexError{msg: fmt.Sprintf("%s: created_at %q is not ISO-8601", where, rel.CreatedAt)}
		}
		if hasLast && dt.Before(lastDT) {
			return nil, &ReleaseIndexError{msg: where + ": created_at goes backwards (releases are monotonic)"}
		}
		lastDT = dt
		hasLast = true
		// build must be an object carrying product and version
		var build map[string]json.RawMessage
		if err := json.Unmarshal(rec["build"], &build); err != nil || build == nil {
			return nil, &ReleaseIndexError{msg: where + ": build must be an object carrying product and version"}
		}
		if rel.Build.Product == "" || rel.Build.Version == "" {
			return nil, &ReleaseIndexError{msg: where + ": build must be an object carrying product and version"}
		}
		// layers must be a list of objects
		var layers []json.RawMessage
		if err := json.Unmarshal(rec["layers"], &layers); err != nil || layers == nil {
			return nil, &ReleaseIndexError{msg: where + ": layers must be a list"}
		}
		for _, lr := range layers {
			var obj map[string]json.RawMessage
			if err := json.Unmarshal(lr, &obj); err != nil || obj == nil {
				return nil, &ReleaseIndexError{msg: where + ": every layer must be an object"}
			}
		}
		if string(rec["diff"]) != "null" {
			var obj map[string]json.RawMessage
			if err := json.Unmarshal(rec["diff"], &obj); err != nil || obj == nil {
				return nil, &ReleaseIndexError{msg: where + ": diff must be an object or null"}
			}
		}
		if !containsString(repinTriggers, rel.RepinTrigger) {
			return nil, &ReleaseIndexError{msg: fmt.Sprintf("%s: repin_trigger %q unknown (expected one of %s)", where, rel.RepinTrigger, strings.Join(repinTriggers, ", "))}
		}
		if rel.Policy.DiffPublish != DiffPolicyLiveOnly && rel.Policy.DiffPublish != DiffPolicyLiveVsEra {
			return nil, &ReleaseIndexError{msg: fmt.Sprintf("%s: policy.diff_publish must be one of %s", where, strings.Join(DiffPolicies, ", "))}
		}
		releases = append(releases, rel)
	}
	return releases, nil
}

// CurrentRelease returns the last recorded release (the current one), or nil.
func CurrentRelease(releases []Release) *Release {
	if len(releases) == 0 {
		return nil
	}
	return &releases[len(releases)-1]
}

// EffectiveDiffPolicy returns the explicit override policy, else the current
// release's recorded diff_publish. Empty when nothing is recorded.
func EffectiveDiffPolicy(override string, releases []Release) string {
	if override != "" {
		return override
	}
	if cur := CurrentRelease(releases); cur != nil {
		if cur.Policy.DiffPublish == DiffPolicyLiveOnly || cur.Policy.DiffPublish == DiffPolicyLiveVsEra {
			return cur.Policy.DiffPublish
		}
	}
	return ""
}

// ---------------------------------------------------------------------------
// Served-pin checks (self-verifying release pins)
// ---------------------------------------------------------------------------

// ServedBuild is the build this Go head serves (from PostgreSQL).
type ServedBuild struct {
	Version  string
	BuildKey string
}

// ServedCheckEntry is one pin-vs-served comparison.
type ServedCheckEntry struct {
	Pin           string `json:"pin"`
	Label         string `json:"label"`
	Status        string `json:"status"`
	Release       string `json:"release"`
	Served        string `json:"served"`
	ReleaseSHA256 string `json:"release_sha256,omitempty"`
	ServedSHA256  string `json:"served_sha256,omitempty"`
}

// ServedCheck is the per-release pin-vs-served evaluation.
type ServedCheck struct {
	ReleaseCurrent bool               `json:"release_current"`
	OK             *bool              `json:"ok"`
	Matched        *int               `json:"matched"`
	Total          *int               `json:"total"`
	Checks         []ServedCheckEntry `json:"checks"`
}

// FileSHA256 computes the hex sha256 of a file in 1 MiB chunks.
func FileSHA256(path string) (string, error) {
	fh, err := os.Open(filepath.Clean(path))
	if err != nil {
		return "", err
	}
	defer fh.Close()
	h := sha256.New()
	if _, err := io.CopyBuffer(h, fh, make([]byte, 1<<20)); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// CheckDiffPin compares a release's diff pin against the attached artifact.
func CheckDiffPin(relDiff *ReleaseDiff, diffDB, diffSHA, diffStatState string) ServedCheckEntry {
	stem := ""
	if diffDB != "" {
		stem = strings.TrimSuffix(filepath.Base(diffDB), filepath.Ext(diffDB))
	}
	if relDiff == nil {
		return ServedCheckEntry{Pin: "diff", Label: "diff", Status: "not_recorded", Release: "", Served: stem}
	}
	relID := relDiff.ID
	relSHA := relDiff.SHA256
	if diffDB == "" {
		e := ServedCheckEntry{Pin: "diff", Label: "diff", Status: "not_checked", Release: relID, Served: ""}
		if relSHA != "" {
			e.ReleaseSHA256 = relSHA
		}
		return e
	}
	var status string
	switch {
	case diffStatState == "changed" || diffStatState == "unreadable":
		status = "unverified"
	case relSHA != "" && diffSHA != "":
		if relSHA == diffSHA {
			status = "match"
		} else {
			status = "mismatch"
		}
	case relID != "":
		if relID == stem {
			status = "match"
		} else {
			status = "mismatch"
		}
	default:
		status = "not_recorded"
	}
	e := ServedCheckEntry{Pin: "diff", Label: "diff", Status: status, Release: relID, Served: stem}
	if relSHA != "" {
		e.ReleaseSHA256 = relSHA
	}
	if diffSHA != "" {
		e.ServedSHA256 = diffSHA
	}
	return e
}

// ServedChecks computes pin-vs-served checks for a release. The Go head
// serves the PostgreSQL statement store, not per-layer SQLite files: layer
// pins therefore render `not_checked` ("this server does not serve this
// layer") — never a fabricated match. The build pin is compared on version
// and build_key when both are known; the diff pin is compared by sha256
// against the attached held diff artifact.
func ServedChecks(rel Release, current *Release, servedBuild ServedBuild, diffDB, diffSHA, diffStatState string) ServedCheck {
	if current == nil || rel.ID != current.ID {
		return ServedCheck{ReleaseCurrent: false, OK: nil, Matched: nil, Total: nil, Checks: []ServedCheckEntry{}}
	}
	checks := []ServedCheckEntry{}
	relVer := rel.Build.Version
	relKey := rel.Build.BuildKey
	var bStatus string
	switch {
	case relVer == "" || relKey == "":
		bStatus = "not_recorded"
	case servedBuild.Version == "" || servedBuild.BuildKey == "":
		bStatus = "unverified"
	case relVer == servedBuild.Version && relKey == servedBuild.BuildKey:
		bStatus = "match"
	default:
		bStatus = "mismatch"
	}
	checks = append(checks, ServedCheckEntry{
		Pin: "build", Label: "build", Status: bStatus,
		Release: relVer, Served: servedBuild.Version,
	})
	for _, layer := range rel.Layers {
		label := layer.Layer
		entry := ServedCheckEntry{
			Pin: "layer", Label: label, Status: "not_checked",
			Release: layer.Artifact, Served: "",
			ReleaseSHA256: layer.SHA256,
		}
		// The Go head does not serve per-layer SQLite artifacts; the served
		// store is PostgreSQL. Layers are honestly not checked here.
		checks = append(checks, entry)
	}
	if rel.Diff != nil {
		checks = append(checks, CheckDiffPin(rel.Diff, diffDB, diffSHA, diffStatState))
	}
	total := len(checks)
	matched := 0
	for _, c := range checks {
		if c.Status == "match" {
			matched++
		}
	}
	ok := matched == total
	return ServedCheck{ReleaseCurrent: true, OK: &ok, Matched: &matched, Total: &total, Checks: checks}
}

// ServedMismatchText renders one mismatch clause: "release pins X; this
// server serves Y" (with short sha256s / build-key prefixes when both exist).
func ServedMismatchText(check ServedCheckEntry, rel Release, servedBuild ServedBuild) string {
	relVal := check.Release
	srvVal := check.Served
	if check.Pin == "build" {
		relKey := rel.Build.BuildKey
		srvKey := servedBuild.BuildKey
		if relVal == srvVal && relKey != "" && srvKey != "" {
			return fmt.Sprintf("release pins %s (key %s…); this server serves %s (key %s…)",
				relVal, shortHex(relKey), srvVal, shortHex(srvKey))
		}
		return fmt.Sprintf("release pins %s; this server serves %s", relVal, srvVal)
	}
	if relVal == srvVal && check.ReleaseSHA256 != "" && check.ServedSHA256 != "" {
		return fmt.Sprintf("release pins %s sha256 %s…; this server serves %s sha256 %s…",
			relVal, shortHex(check.ReleaseSHA256), srvVal, shortHex(check.ServedSHA256))
	}
	return fmt.Sprintf("release pins %s; this server serves %s", relVal, srvVal)
}

func shortHex(s string) string {
	if len(s) > 8 {
		return s[:8]
	}
	return s
}
