// Package sources serves the /sources provenance ledger page: every upstream
// source behind Notthott's facts, with its license, pinned version, and
// coverage, read from the source-vault tables populated by the loader.
package sources

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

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

// ConflictRow is one row of public.v_fact_conflict_details.
type ConflictRow struct {
	Kind      string
	EntityID  string
	Property  string
	ValueJSON string
	OriginKey string
	Rank      string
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

func (q poolQuerier) ConflictCount(ctx context.Context) (int64, bool, error) {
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

func (q poolQuerier) ConflictDetails(ctx context.Context) ([]ConflictRow, error) {
	var present bool
	if err := q.pool.QueryRow(ctx, `SELECT to_regclass('public.v_fact_conflict_details') IS NOT NULL`).Scan(&present); err != nil {
		return nil, err
	}
	if !present {
		return nil, nil
	}
	rows, err := q.pool.Query(ctx, `SELECT kind, entity_id, property, value_json::text, origin_key, rank
		FROM public.v_fact_conflict_details ORDER BY kind, entity_id, property LIMIT 15`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ConflictRow
	for rows.Next() {
		var r ConflictRow
		if err := rows.Scan(&r.Kind, &r.EntityID, &r.Property, &r.ValueJSON, &r.OriginKey, &r.Rank); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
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
	Field      string
	DetailText string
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

func recordHref(kind, entityID string) string {
	var base string
	switch kind {
	case "item":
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
	count, known, err := q.ConflictCount(ctx)
	if err != nil || !known {
		vm.ConflictUnknown = true
	} else {
		vm.ConflictKnown = true
		vm.ConflictCount = count
		if rows, err := q.ConflictDetails(ctx); err == nil {
			for _, r := range rows {
				vm.Conflicts = append(vm.Conflicts, ConflictVM{
					RecordHref: recordHref(r.Kind, r.EntityID),
					RecordText: r.EntityID,
					Field:      humanizeField(r.Property),
					DetailText: fmt.Sprintf("kind: %s\nentity: %s\nproperty: %s\nvalue: %s\norigin: %s\nrank: %s",
						r.Kind, r.EntityID, r.Property, r.ValueJSON, r.OriginKey, r.Rank),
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
