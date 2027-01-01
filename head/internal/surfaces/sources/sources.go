// Package sources serves the /sources provenance ledger page: every upstream
// source behind Notthott's facts, with its license, pinned version, and
// coverage, read from the source-vault tables populated by the loader.
package sources

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/jackc/pgx/v5/pgxpool"
)

// buildVersion mirrors the developers page pattern: the served page carries
// the pinned builds; StatementCount is left at the shell default.
const buildVersion = "1.60.1.71619"

// Routes exports the /sources ledger route. Wave 2 wiring mounts this group
// in main.go; the pattern string is exactly "/sources".
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/sources", Handler: handleSources},
	}
}

// SourceRow is one row of public.source_registry.
type SourceRow struct {
	OriginKey       string
	OriginFamily    string
	Name            string
	LicenseSPDX     string
	AttributionText string
	RepoURL         string
	TrustTier       string
	Notes           string
}

// SnapshotRow is one row of public.source_snapshots.
type SnapshotRow struct {
	OriginKey    string
	SourceCommit string
	ClientBuild  string
	FilePath     string
	FileSHA256   string
	RowCount     int64
}

// StatRow is one row of public.source_domain_stats.
type StatRow struct {
	Metric   string
	ValueNum int64
	Details  string
}

// ConflictRow is one competing non-deprecated assertion on a conflicted
// (kind, entity_id, property) triple (from statement_assertions joined to
// source_registry).
type ConflictRow struct {
	Kind         string
	EntityID     string
	Property     string
	ValueJSON    string
	OriginKey    string
	OriginFamily string
	Rank         string
}

// Querier is the read seam for the ledger tables (stubbed in tests).
type Querier interface {
	TablesPresent(ctx context.Context) (bool, error)
	Sources(ctx context.Context) ([]SourceRow, error)
	Snapshots(ctx context.Context) ([]SnapshotRow, error)
	Stats(ctx context.Context) ([]StatRow, error)
	ConflictCount(ctx context.Context) (count int64, present bool, err error)
	ConflictDetails(ctx context.Context) ([]ConflictRow, error)
}

type querierContextKey struct{}

// WithQuerier attaches a Querier to ctx (for hermetic tests).
func WithQuerier(ctx context.Context, q Querier) context.Context {
	return context.WithValue(ctx, querierContextKey{}, q)
}

func resolveQuerier(ctx context.Context) Querier {
	if q, ok := ctx.Value(querierContextKey{}).(Querier); ok && q != nil {
		return q
	}
	if pool := platform.PoolFromContext(ctx); pool != nil {
		return poolQuerier{pool: pool}
	}
	return nil
}

type poolQuerier struct{ pool *pgxpool.Pool }

// conflictCacheTTL bounds how long poolQuerier serves conflict count/details
// from memory instead of re-running the expensive conflict queries.
const conflictCacheTTL = 15 * time.Second

// ttlCache is a single-flight TTL cache: the mutex is held across load, so
// concurrent callers on a miss coalesce into exactly one load. Errors are
// never cached: a failed load clears ok so the next caller retries.
type ttlCache[T any] struct {
	mu         sync.Mutex
	at         time.Time
	val        T
	ok         bool
	refreshing bool
}

func (c *ttlCache[T]) get(ttl time.Duration, load func() (T, error)) (T, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ok && time.Since(c.at) < ttl {
		return c.val, nil
	}
	val, err := load()
	if err != nil {
		var zero T
		c.val = zero
		c.ok = false
		return zero, err
	}
	c.val = val
	c.at = time.Now()
	c.ok = true
	return val, nil
}

// getSWR serves stale-while-revalidate: the first-ever load runs synchronously
// (errors are never cached), fresh hits return immediately, and expired hits
// return the last good value immediately while triggering at most one detached
// background refresh. Background refreshes run with context.Background() and a
// 30s timeout — never a caller's request context, which cancels once the HTTP
// response finishes. Failed background refreshes keep the last good value.
func (c *ttlCache[T]) getSWR(ttl time.Duration, load func(ctx context.Context) (T, error)) (T, error) {
	c.mu.Lock()
	if !c.ok {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		val, err := load(ctx)
		if err != nil {
			c.mu.Unlock()
			var zero T
			return zero, err
		}
		c.val = val
		c.at = time.Now()
		c.ok = true
		c.mu.Unlock()
		return val, nil
	}
	if time.Since(c.at) < ttl {
		val := c.val
		c.mu.Unlock()
		return val, nil
	}
	val := c.val
	if !c.refreshing {
		c.refreshing = true
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			fresh, err := load(ctx)
			c.mu.Lock()
			c.refreshing = false
			if err == nil {
				c.val = fresh
				c.at = time.Now()
				c.ok = true
			}
			c.mu.Unlock()
		}()
	}
	c.mu.Unlock()
	return val, nil
}

type conflictCountVal struct {
	count   int64
	present bool
}

type poolConflictCaches struct {
	count   ttlCache[conflictCountVal]
	details ttlCache[[]ConflictRow]
	rate    ttlCache[conflictCountVal]
}

// poolConflictCachesByPool keys caches by *pgxpool.Pool pointer so distinct
// pools never share cached conflict results.
var poolConflictCachesByPool sync.Map // *pgxpool.Pool -> *poolConflictCaches

func cachesForPool(pool *pgxpool.Pool) *poolConflictCaches {
	if pool == nil {
		return &poolConflictCaches{}
	}
	if v, ok := poolConflictCachesByPool.Load(pool); ok {
		return v.(*poolConflictCaches)
	}
	fresh := &poolConflictCaches{}
	actual, _ := poolConflictCachesByPool.LoadOrStore(pool, fresh)
	return actual.(*poolConflictCaches)
}

func resetPoolConflictCachesForTest() {
	poolConflictCachesByPool.Range(func(key, _ any) bool {
		poolConflictCachesByPool.Delete(key)
		return true
	})
}

func copyConflictRows(rows []ConflictRow) []ConflictRow {
	if rows == nil {
		return nil
	}
	return append([]ConflictRow(nil), rows...)
}

func (q poolQuerier) TablesPresent(ctx context.Context) (bool, error) {
	var present bool
	err := q.pool.QueryRow(ctx, `SELECT to_regclass('public.source_registry') IS NOT NULL
		AND to_regclass('public.source_snapshots') IS NOT NULL
		AND to_regclass('public.source_domain_stats') IS NOT NULL`).Scan(&present)
	return present, err
}

func (q poolQuerier) Sources(ctx context.Context) ([]SourceRow, error) {
	rows, err := q.pool.Query(ctx, `SELECT origin_key, origin_family, name, license_spdx,
		attribution_text, repo_url, trust_tier, notes
		FROM public.source_registry ORDER BY origin_family, origin_key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SourceRow
	for rows.Next() {
		var r SourceRow
		if err := rows.Scan(&r.OriginKey, &r.OriginFamily, &r.Name, &r.LicenseSPDX,
			&r.AttributionText, &r.RepoURL, &r.TrustTier, &r.Notes); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (q poolQuerier) Snapshots(ctx context.Context) ([]SnapshotRow, error) {
	rows, err := q.pool.Query(ctx, `SELECT origin_key, source_commit, client_build,
		file_path, file_sha256, row_count
		FROM public.source_snapshots ORDER BY origin_key, file_path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SnapshotRow
	for rows.Next() {
		var r SnapshotRow
		if err := rows.Scan(&r.OriginKey, &r.SourceCommit, &r.ClientBuild,
			&r.FilePath, &r.FileSHA256, &r.RowCount); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (q poolQuerier) Stats(ctx context.Context) ([]StatRow, error) {
	rows, err := q.pool.Query(ctx, `SELECT metric, value_num, details::text
		FROM public.source_domain_stats ORDER BY metric`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StatRow
	for rows.Next() {
		var r StatRow
		if err := rows.Scan(&r.Metric, &r.ValueNum, &r.Details); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// conflictQueryTimeout bounds one conflict count / preview / rate-count SQL
// run (cold v_fact_conflicts scans measured ~1.6s on prod, so 10s gives ample
// headroom while still failing cleanly rather than hanging).
const conflictQueryTimeout = 10 * time.Second

func (q poolQuerier) ConflictCount(ctx context.Context) (int64, bool, error) {
	v, err := cachesForPool(q.pool).count.getSWR(conflictCacheTTL, func(lctx context.Context) (conflictCountVal, error) {
		qctx, cancel := context.WithTimeout(lctx, conflictQueryTimeout)
		defer cancel()
		n, present, err := q.conflictCountUncached(qctx)
		return conflictCountVal{count: n, present: present}, err
	})
	if err != nil {
		return 0, false, err
	}
	return v.count, v.present, nil
}

// rateConflictQuerier is an optional Querier capability for the separate
// drop-rate disagreement metric (implemented by poolQuerier; test stubs that
// do not implement it simply omit the extra line).
type rateConflictQuerier interface {
	RateConflictCount(ctx context.Context) (int, bool, error)
}

// RateConflictCount counts (item_id, npc_id) drop-rate disagreements between
// at least two independent origin families from public.v_rate_conflicts.
func (q poolQuerier) RateConflictCount(ctx context.Context) (int, bool, error) {
	v, err := cachesForPool(q.pool).rate.getSWR(conflictCacheTTL, func(lctx context.Context) (conflictCountVal, error) {
		qctx, cancel := context.WithTimeout(lctx, conflictQueryTimeout)
		defer cancel()
		n, present, err := q.rateConflictCountUncached(qctx)
		return conflictCountVal{count: n, present: present}, err
	})
	if err != nil {
		return 0, false, err
	}
	return int(v.count), v.present, nil
}

func (q poolQuerier) rateConflictCountUncached(ctx context.Context) (int64, bool, error) {
	var present bool
	if err := q.pool.QueryRow(ctx, `SELECT to_regclass('public.v_rate_conflicts') IS NOT NULL`).Scan(&present); err != nil {
		return 0, false, err
	}
	if !present {
		return 0, false, nil
	}
	var n int64
	if err := q.pool.QueryRow(ctx, `SELECT count(*) FROM public.v_rate_conflicts`).Scan(&n); err != nil {
		return 0, false, err
	}
	return n, true, nil
}

func (q poolQuerier) conflictCountUncached(ctx context.Context) (int64, bool, error) {
	var present bool
	if err := q.pool.QueryRow(ctx, `SELECT to_regclass('public.v_fact_conflicts') IS NOT NULL`).Scan(&present); err != nil {
		return 0, false, err
	}
	if !present {
		return 0, false, nil
	}
	var n int64
	if err := q.pool.QueryRow(ctx, `SELECT count(*) FROM public.v_fact_conflicts`).Scan(&n); err != nil {
		return 0, false, err
	}
	return n, true, nil
}

// conflictCandidateSQL picks the first 15 cross-source conflicts directly
// from public.v_fact_conflicts — the exact same fixed view ConflictCount
// counts — in deterministic (kind, entity_id, property) order so the count
// and the preview candidates cannot disagree.
const conflictCandidateSQL = `SELECT kind, entity_id, property
	FROM public.v_fact_conflicts
	ORDER BY kind, entity_id, property
	LIMIT 15`

// conflictDetailSQL batch-fetches ALL competing non-deprecated assertions
// for the <=15 candidate (kind, entity_id, property) triples via indexed
// point lookups on idx_assertions_ent_prop, joined to source_registry for
// origin_family, ordered by candidate order then origin_key/value_json.
const conflictDetailSQL = `SELECT a.kind, a.entity_id, a.property, a.value_json::text, a.origin_key, r.origin_family, a.rank
	FROM unnest($1::text[], $2::text[], $3::text[]) WITH ORDINALITY AS c(kind, entity_id, property, ord)
	JOIN public.statement_assertions a
		ON a.kind = c.kind AND a.entity_id = c.entity_id AND a.property = c.property
	JOIN public.source_registry r ON r.origin_key = a.origin_key
	WHERE a.rank <> 'deprecated'
	ORDER BY c.ord, a.origin_key, a.value_json::text`

// itemNamer is an optional Querier capability: batched canonical item
// names for conflict rows. poolQuerier implements it; test stubs that do
// not implement it fall back to bare #id record links.
type itemNamer interface {
	ItemNames(ctx context.Context, ids []string) (map[string]string, error)
}

func (q poolQuerier) ItemNames(ctx context.Context, ids []string) (map[string]string, error) {
	out := map[string]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.pool.Query(ctx, `SELECT entity_id, value_json #>> '{}' FROM public.statements WHERE kind = 'item' AND property = 'name' AND entity_id = ANY($1)`, ids)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var entity, val string
		if err := rows.Scan(&entity, &val); err != nil {
			return out, err
		}
		if name := parseItemName(val); name != "" {
			out[entity] = name
		}
	}
	return out, rows.Err()
}

// parseItemName decodes a statements.name value_json text form (a JSON
// string such as `"Tough Jerky"`), falling back to the raw text.
func parseItemName(raw string) string {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "\"") {
		var s string
		if err := json.Unmarshal([]byte(raw), &s); err == nil {
			return strings.TrimSpace(s)
		}
	}
	return raw
}

// formatCount renders a non-negative count with thousands separators.
func formatCount(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// conflictCaption is the visible preview caption, e.g.
// "Showing first 15 of 3,158 differences".
func conflictCaption(shown int, total int64) string {
	return fmt.Sprintf("Showing first %d of %s differences", shown, formatCount(total))
}

func (q poolQuerier) ConflictDetails(ctx context.Context) ([]ConflictRow, error) {
	rows, err := cachesForPool(q.pool).details.getSWR(conflictCacheTTL, func(lctx context.Context) ([]ConflictRow, error) {
		qctx, cancel := context.WithTimeout(lctx, conflictQueryTimeout)
		defer cancel()
		return q.conflictDetailsUncached(qctx)
	})
	if err != nil {
		return nil, err
	}
	return copyConflictRows(rows), nil
}

func (q poolQuerier) conflictDetailsUncached(ctx context.Context) ([]ConflictRow, error) {
	var present bool
	if err := q.pool.QueryRow(ctx, `SELECT to_regclass('public.statement_assertions') IS NOT NULL AND to_regclass('public.v_fact_conflicts') IS NOT NULL`).Scan(&present); err != nil {
		return nil, err
	}
	if !present {
		return nil, nil
	}
	rows, err := q.pool.Query(ctx, conflictCandidateSQL)
	if err != nil {
		return nil, err
	}
	var kinds, entities, props []string
	for rows.Next() {
		var k, e, p string
		if err := rows.Scan(&k, &e, &p); err != nil {
			rows.Close()
			return nil, err
		}
		kinds = append(kinds, k)
		entities = append(entities, e)
		props = append(props, p)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	if len(kinds) == 0 {
		return nil, nil
	}
	drows, err := q.pool.Query(ctx, conflictDetailSQL, kinds, entities, props)
	if err != nil {
		return nil, err
	}
	defer drows.Close()
	var out []ConflictRow
	for drows.Next() {
		var r ConflictRow
		if err := drows.Scan(&r.Kind, &r.EntityID, &r.Property, &r.ValueJSON, &r.OriginKey, &r.OriginFamily, &r.Rank); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, drows.Err()
}

// SourceCardVM is one visible source card plus its provenance drawer data.
type SourceCardVM struct {
	Name            string
	License         string
	CreditSummary   string
	RepoURL         string
	FileCount       int
	RecordCount     int64
	OriginKey       string
	OriginFamily    string
	AttributionText string
	TrustTier       string
	Notes           string
	Snapshots       []SnapshotRow
}

// StatVM is one known coverage metric with its clean label.
type StatVM struct {
	Label string
	Value int64
}

// RawStatVM is one unknown metric kept only inside the raw-metrics drawer.
type RawStatVM struct {
	Metric string
	Value  int64
}

// ConflictVM is one preview row of the cross-source differences table.
type ConflictVM struct {
	RecordHref string
	RecordText string
	// RecordName is the canonical item name for item/item_source rows
	// when resolved in one batched lookup; empty falls back to #id.
	RecordName string
	Field      string
	// SummaryText is the human-readable comparison shown above <details>
	// (never contains raw origin_key strings).
	SummaryText string
	DetailText  string
}

// PageVM carries everything /sources renders.
type PageVM struct {
	Populated       bool
	Sources         []SourceCardVM
	Stats           []StatVM
	RawStats        []RawStatVM
	ConflictKnown   bool
	ConflictUnknown bool
	ConflictCount   int64
	Conflicts       []ConflictVM

	RateConflictCount int
	RateConflictKnown bool
}

var statLabels = map[string]string{
	"interior_floor_count":                      "Dungeon floor maps",
	"interior_spawn_point_count":                "Dungeon interior spawn positions",
	"interior_points_canonical_statement_count": "Dungeon NPC interior position sets",
	"loot_whatitdrops_canonical_items":          "Items with added drop sources",
	"loot_whatitdrops_distinct_items":           "Items with added drop sources",
	"loot_whatitdrops_canonical_edges":          "NPC loot links added",
	"loot_whatitdrops_distinct_npcs":            "NPCs with loot data",
	"dondata_quest_rate_items_canonical":        "Quest items with ForeverDB drop rates",
	"dondata_zero_prior_items":                  "Quest items gaining their first drop source",
	"dondata_zero_prior_item_source_items":      "Quest items gaining their first drop source",
	"spell_trigger_canonical_count":             "Item spell effect links",
	"camping_objects_count":                     "Camping objects",
	"crafting_station_links_count":              "Crafting station links",
	"cmangos_interior_minus1_npc_covered":       "Dungeon NPCs given interior positions",
	"assertions_count":                          "Source assertions recorded",
	"statement_assertions_count":                "Source assertions recorded",
	"statement_assertions":                      "Source assertions recorded",
}

// cleanDisplayName strips a leading raw tag token (e.g. "annot:foo Bar" -> "Bar").
func cleanDisplayName(name string) string {
	name = strings.TrimSpace(name)
	if idx := strings.Index(name, " "); idx > 0 {
		first := name[:idx]
		if strings.Contains(first, ":") && !strings.Contains(first, "://") {
			return strings.TrimSpace(name[idx+1:])
		}
	}
	return name
}

// cleanRepoURL keeps external repo links only for clean https URLs.
func cleanRepoURL(u string) string {
	u = strings.TrimSpace(u)
	if !strings.HasPrefix(u, "https://") {
		return ""
	}
	if strings.Contains(strings.ToLower(u), "wowhead") {
		return ""
	}
	if strings.ContainsAny(u, " \t\n\"'<>") {
		return ""
	}
	return u
}

// creditSummary returns the clean visible credit line for a source. The full
// verbatim attribution_text stays in the card's details drawer.
func creditSummary(r SourceRow) string {
	key := strings.ToLower(r.OriginKey + " " + r.OriginFamily + " " + r.Name)
	attr := strings.ToLower(r.AttributionText)
	switch {
	case strings.Contains(key, "foreverdb") || strings.Contains(key, "dondata") || strings.Contains(attr, "foreverdb.net"):
		return "Data from ForeverDB.net (https://foreverdb.net)"
	case strings.Contains(key, "oneforall"):
		return "Camping data: OneForAll - Forever (GPL-3.0-or-later, Copyright (C) 2026 Smoergi)."
	case strings.Contains(key, "cmangos"):
		return "Interior NPC spawn positions from CMaNGOS classic-db (GPL-3.0)."
	case strings.Contains(key, "pfquest"):
		return "Classic interior map bounds from pfQuest (MIT)."
	case strings.Contains(key, "whatitdrops"):
		return "Forever NPC loot compilation (GPL-3.0), with its upstream data credits in the details."
	case strings.Contains(key, "drop-tables") || strings.Contains(key, "drop tables"):
		return "Player-recorded Forever drop counts (CC BY-SA 4.0)."
	case strings.Contains(key, "libforeverloot"):
		return "Boss loot sightings from LibForeverLoot (MIT)."
	case strings.Contains(key, "client-db2") || strings.Contains(key, "db2") || strings.Contains(key, "client"):
		return "Client database tables, pinned to the served client build."
	default:
		return "Attribution and license details are kept in the source details below."
	}
}

func pluralCount(n int, singular, plural string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, singular)
	}
	return fmt.Sprintf("%d %s", n, plural)
}

func humanizeField(prop string) string {
	s := strings.TrimSpace(strings.ReplaceAll(prop, "_", " "))
	s = strings.ReplaceAll(s, "-", " ")
	if s == "" {
		return "Field"
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// formatValueSummary renders one competing value_json in compact, human-readable
// form: JSON strings unquoted, scalars compact, and complex JSON compacted and
// capped at 100 characters (ellipsis-terminated when truncated).
func formatValueSummary(rawJSON string) string {
	raw := strings.TrimSpace(rawJSON)
	if raw == "" {
		return raw
	}
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err == nil {
		if s, ok := v.(string); ok {
			return s
		}
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, []byte(raw)); err == nil {
		raw = buf.String()
	}
	runes := []rune(raw)
	if len(runes) > 100 {
		return string(runes[:99]) + "…"
	}
	return raw
}

func formatSummaryText(rows []ConflictRow) string {
	valSet := map[string]bool{}
	famSet := map[string]bool{}
	for _, r := range rows {
		valSet[formatValueSummary(r.ValueJSON)] = true
		fam := r.OriginFamily
		if fam == "" {
			fam = r.OriginKey
		}
		if fam != "" {
			famSet[fam] = true
		}
	}
	vals := make([]string, 0, len(valSet))
	for v := range valSet {
		vals = append(vals, v)
	}
	sort.Strings(vals)
	shown := vals
	suffix := ""
	if len(vals) > 3 {
		shown = vals[:3]
		suffix = ", …"
	}
	return fmt.Sprintf("%s (%s%s) from %s",
		pluralCount(len(vals), "value", "values"),
		strings.Join(shown, ", "), suffix,
		pluralCount(len(famSet), "source family", "source families"))
}

type conflictGroupKey struct {
	kind, entity, prop string
}

func buildConflictDetailText(rows []ConflictRow) string {
	lines := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.OriginFamily != "" {
			lines = append(lines, fmt.Sprintf("origin: %s (family: %s, rank: %s) value: %s", r.OriginKey, r.OriginFamily, r.Rank, r.ValueJSON))
		} else {
			lines = append(lines, fmt.Sprintf("origin: %s (rank: %s) value: %s", r.OriginKey, r.Rank, r.ValueJSON))
		}
	}
	return strings.Join(lines, "\n")
}

// recordRef identifies one non-item record for optional batched name lookup.
type recordRef struct{ kind, id string }

// recordNamer is an optional Querier capability (separate from itemNamer so
// existing stubs implementing only ItemNames are unaffected).
type recordNamer interface {
	RecordNames(ctx context.Context, refs []recordRef) (map[string]string, error)
}

func (q poolQuerier) RecordNames(ctx context.Context, refs []recordRef) (map[string]string, error) {
	out := map[string]string{}
	if len(refs) == 0 {
		return out, nil
	}
	kinds := make([]string, 0, len(refs))
	ids := make([]string, 0, len(refs))
	seen := map[string]bool{}
	for _, rf := range refs {
		key := rf.kind + ":" + rf.id
		if !seen[key] {
			seen[key] = true
			kinds = append(kinds, rf.kind)
			ids = append(ids, rf.id)
		}
	}
	rows, err := q.pool.Query(ctx, `SELECT f.kind, f.entity_id, f.property, f.value_json::text
		FROM public.v_field_provenance f
		JOIN unnest($1::text[], $2::text[]) AS r(kind, entity_id) ON r.kind = f.kind AND r.entity_id = f.entity_id
		WHERE f.property IN ('name', 'title')`, kinds, ids)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, id, prop, val string
		if err := rows.Scan(&kind, &id, &prop, &val); err != nil {
			return out, err
		}
		key := kind + ":" + id
		if _, exists := out[key]; !exists || prop == "name" {
			out[key] = parseItemName(val)
		}
	}
	return out, rows.Err()
}

func recordHref(kind, entityID string) string {
	var base string
	switch kind {
	case "item", "item_source":
		// item_source entity_id is the item id (e.g. drop_rate rows).
		base = "/items/"
	case "npc":
		base = "/npcs/"
	case "quest":
		base = "/quests/"
	case "spell":
		base = "/spells/"
	default:
		return ""
	}
	if _, err := strconv.ParseInt(strings.TrimSpace(entityID), 10, 64); err != nil {
		return ""
	}
	return base + strings.TrimSpace(entityID)
}

func buildPageVM(q Querier, ctx context.Context) PageVM {
	if q == nil {
		return PageVM{}
	}
	present, err := q.TablesPresent(ctx)
	if err != nil || !present {
		return PageVM{}
	}
	srcs, err := q.Sources(ctx)
	if err != nil || len(srcs) == 0 {
		return PageVM{}
	}
	snaps, _ := q.Snapshots(ctx)
	byOrigin := map[string][]SnapshotRow{}
	filesByOrigin := map[string]int{}
	recordsByOrigin := map[string]int64{}
	for _, s := range snaps {
		byOrigin[s.OriginKey] = append(byOrigin[s.OriginKey], s)
		filesByOrigin[s.OriginKey]++
		recordsByOrigin[s.OriginKey] += s.RowCount
	}
	vm := PageVM{Populated: true}
	for _, r := range srcs {
		vm.Sources = append(vm.Sources, SourceCardVM{
			Name:            cleanDisplayName(r.Name),
			License:         r.LicenseSPDX,
			CreditSummary:   creditSummary(r),
			RepoURL:         cleanRepoURL(r.RepoURL),
			FileCount:       filesByOrigin[r.OriginKey],
			RecordCount:     recordsByOrigin[r.OriginKey],
			OriginKey:       r.OriginKey,
			OriginFamily:    r.OriginFamily,
			AttributionText: r.AttributionText,
			TrustTier:       r.TrustTier,
			Notes:           r.Notes,
			Snapshots:       byOrigin[r.OriginKey],
		})
	}
	if stats, err := q.Stats(ctx); err == nil {
		for _, s := range stats {
			if label, ok := statLabels[s.Metric]; ok {
				vm.Stats = append(vm.Stats, StatVM{Label: label, Value: s.ValueNum})
			} else {
				vm.RawStats = append(vm.RawStats, RawStatVM{Metric: s.Metric, Value: s.ValueNum})
			}
		}
	}
	if rq, ok := q.(rateConflictQuerier); ok {
		if rn, rknown, rerr := rq.RateConflictCount(ctx); rerr == nil && rknown {
			vm.RateConflictCount = rn
			vm.RateConflictKnown = true
		}
	}
	count, known, err := q.ConflictCount(ctx)
	if err != nil || !known {
		vm.ConflictUnknown = true
	} else {
		vm.ConflictKnown = true
		vm.ConflictCount = count
		if rows, err := q.ConflictDetails(ctx); err == nil {
			// Group all competing claims per (kind, entity_id, property) so
			// each candidate renders ONE preview row showing every competing
			// value, preserving the deterministic candidate order.
			groupIdx := map[conflictGroupKey]int{}
			var groups [][]ConflictRow
			for _, r := range rows {
				gk := conflictGroupKey{r.Kind, r.EntityID, r.Property}
				idx, ok := groupIdx[gk]
				if !ok {
					idx = len(groups)
					groupIdx[gk] = idx
					groups = append(groups, nil)
				}
				groups[idx] = append(groups[idx], r)
			}
			// One batched item-name lookup (no N+1) for the preview rows
			// that address an item (kind item or item_source).
			names := map[string]string{}
			if namer, ok := q.(itemNamer); ok {
				seen := map[string]bool{}
				var ids []string
				for _, g := range groups {
					kind, eid := g[0].Kind, g[0].EntityID
					if (kind == "item" || kind == "item_source") && !seen[eid] {
						if _, perr := strconv.ParseInt(strings.TrimSpace(eid), 10, 64); perr == nil {
							seen[eid] = true
							ids = append(ids, eid)
						}
					}
				}
				if len(ids) > 0 {
					if m, nerr := namer.ItemNames(ctx, ids); nerr == nil && m != nil {
						names = m
					}
				}
			}
			recNames := map[string]string{}
			if rnamer, ok := q.(recordNamer); ok {
				var refs []recordRef
				for _, g := range groups {
					kind, eid := g[0].Kind, g[0].EntityID
					if kind != "item" && kind != "item_source" && recordHref(kind, eid) != "" {
						refs = append(refs, recordRef{kind: kind, id: eid})
					}
				}
				if len(refs) > 0 {
					if m, nerr := rnamer.RecordNames(ctx, refs); nerr == nil && m != nil {
						recNames = m
					}
				}
			}
			for _, g := range groups {
				kind, eid, prop := g[0].Kind, g[0].EntityID, g[0].Property
				recName := recNames[kind+":"+eid]
				if kind == "item" || kind == "item_source" {
					recName = names[eid]
				}
				vm.Conflicts = append(vm.Conflicts, ConflictVM{
					RecordHref:  recordHref(kind, eid),
					RecordText:  eid,
					RecordName:  recName,
					Field:       humanizeField(prop),
					SummaryText: formatSummaryText(g),
					DetailText:  buildConflictDetailText(g),
				})
			}
		}
	}
	return vm
}

func handleSources(w http.ResponseWriter, r *http.Request) {
	vm := buildPageVM(resolveQuerier(r.Context()), r.Context())
	meta := render.PageMeta{
		Title:       "Sources & provenance",
		Description: "Every upstream source behind Notthott's facts, with its license, pinned version, and coverage.",
		Build:       buildVersion,
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := SourcesPage(meta, vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}
