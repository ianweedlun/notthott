// Package apiv1 implements the authored /api/v1 read contract (toolkit/openapi.yaml)
// over the PostgreSQL statement model. Every response shape matches the authored
// OpenAPI schemas; SQL lives in internal/oracle2/apiv1_queries.go.
package apiv1

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"
	"github.com/ianweedlun/notthott/head/internal/askengine"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed openapi.json
var openapiSpecJSON []byte

// BuildInfo is the build/hotfix pin block read from the statement store.
type BuildInfo struct {
	Version        string
	BuildKey       string
	Locale         string
	Source         string
	HotfixStatus   string
	HotfixSHA      string
	ExportedAt     string
	StatementCount int64
}

// SearchHitRow is one decorated search hit (display fields included).
type SearchHitRow struct {
	Kind      string
	ID        string
	Name      string
	QualityID *int
	IconID    *int64
}

// SearchPage carries the capped hits and the honest corpus total.
type SearchPage struct {
	Hits  []SearchHitRow
	Total int64
}

// Store abstracts every data access the /api/v1 surface needs. The live
// implementation reads PostgreSQL; tests inject an in-memory fixture store.
type Store interface {
	BuildInfo(ctx context.Context) (BuildInfo, error)
	EntityExists(ctx context.Context, kind, entityID string) (bool, error)
	FieldProvenance(ctx context.Context, kind, entityID string) ([]oracle2.FieldRow, error)
	// EntityStatements returns every statement row for an entity, including
	// losing conflict rows (which carry the conflict_with_layer qualifier).
	EntityStatements(ctx context.Context, kind, entityID string) ([]oracle2.StatementRow, error)
	Search(ctx context.Context, query string, limit int) (SearchPage, error)
	Browse(ctx context.Context, kind string, f oracle2.BrowseFilter) (oracle2.BrowseResult, error)
	AskStore(ctx context.Context) askengine.Store
	SpellEffectValues(ctx context.Context, spellID int64) (map[string]string, error)
	Coverage(ctx context.Context) (oracle2.CoverageData, error)
	ReputationFactions(ctx context.Context) ([]oracle2.ReputationFactionRow, error)
	QuestReputationRows(ctx context.Context) ([]oracle2.QuestReputationRow, error)
	FactionQuests(ctx context.Context, factionID int64) ([]oracle2.FactionQuestRow, error)
	VendorsIndex(ctx context.Context, page, pageSize int) ([]oracle2.VendorIndexRow, int64, error)
	VendorRecord(ctx context.Context, npcID int64) (*oracle2.VendorRecord, error)
	// AskCandidateFields returns the statement fields behind an ambiguous
	// candidate so the envelope can carry item level/quality/deprecated.
	AskCandidateFields(ctx context.Context, kind string, id int64) (map[string]any, error)
	// AskSuggestions returns deterministic near-match suggestions for a miss.
	AskSuggestions(ctx context.Context, query string) ([]askengine.Candidate, error)
}

type livePGStore struct {
	pool *pgxpool.Pool
}

func (l livePGStore) BuildInfo(ctx context.Context) (BuildInfo, error) {
	meta, err := oracle2.QueryBuildMeta(ctx, l.pool)
	if err != nil {
		return BuildInfo{}, err
	}
	return BuildInfo{
		Version:        meta.TargetBuild,
		BuildKey:       servedBuildKeyFor(meta.TargetBuild),
		Locale:         "enUS",
		Source:         "statement-model",
		HotfixStatus:   "not_recorded",
		StatementCount: meta.StatementCount,
	}, nil
}

// servedBuildKeyFor resolves the pinned client build_key for the served build
// from the attached data-release index (the same metadata the /data-releases
// surface reads). It returns "" when no release matches the served version.
func servedBuildKeyFor(version string) string {
	if version == "" {
		return ""
	}
	rels, err := oracle2.LoadReleaseIndex(oracle2.ResolveReleaseIndexPath())
	if err != nil {
		return ""
	}
	key := ""
	for _, r := range rels {
		if r.Build.Version == version && r.Build.BuildKey != "" {
			key = r.Build.BuildKey
		}
	}
	return key
}

func (l livePGStore) EntityExists(ctx context.Context, kind, entityID string) (bool, error) {
	return oracle2.QueryEntityExists(ctx, l.pool, kind, entityID)
}

func (l livePGStore) FieldProvenance(ctx context.Context, kind, entityID string) ([]oracle2.FieldRow, error) {
	return oracle2.QueryFieldProvenance(ctx, l.pool, kind, entityID)
}

func (l livePGStore) EntityStatements(ctx context.Context, kind, entityID string) ([]oracle2.StatementRow, error) {
	return oracle2.QueryEntityStatements(ctx, l.pool, kind, entityID)
}

func (l livePGStore) Search(ctx context.Context, query string, limit int) (SearchPage, error) {
	resp, err := oracle2.SearchEntities(ctx, l.pool, query, "", limit)
	if err != nil {
		return SearchPage{}, err
	}
	total, err := oracle2.QuerySearchAPIV1Total(ctx, l.pool, query)
	if err != nil {
		return SearchPage{}, err
	}
	allowed := map[string]bool{}
	for _, k := range oracle2.SearchAPIV1Kinds {
		allowed[k] = true
	}
	hits := make([]SearchHitRow, 0, len(resp.Hits))
	for _, h := range resp.Hits {
		if !allowed[h.Kind] {
			continue
		}
		row := SearchHitRow{Kind: h.Kind, ID: h.ID, Name: h.Name}
		if h.Kind == "item" {
			if h.Quality != nil {
				q := *h.Quality
				row.QualityID = &q
			}
			if h.IconID > 0 {
				ic := h.IconID
				row.IconID = &ic
			}
		}
		hits = append(hits, row)
	}
	return SearchPage{Hits: hits, Total: total}, nil
}

func (l livePGStore) Browse(ctx context.Context, kind string, f oracle2.BrowseFilter) (oracle2.BrowseResult, error) {
	return oracle2.QueryBrowseRecords(ctx, l.pool, kind, f)
}

func (l livePGStore) AskStore(_ context.Context) askengine.Store {
	return askengine.NewOracle2Store(l.pool)
}

func (l livePGStore) SpellEffectValues(_ context.Context, _ int64) (map[string]string, error) {
	// SpellEffect values are not part of the statement model yet; placeholders
	// stay unresolved and are reported honestly.
	return nil, nil
}

func (l livePGStore) Coverage(ctx context.Context) (oracle2.CoverageData, error) {
	return oracle2.QueryCoverageData(ctx, l.pool)
}

func (l livePGStore) ReputationFactions(ctx context.Context) ([]oracle2.ReputationFactionRow, error) {
	return oracle2.QueryReputationFactions(ctx, l.pool)
}

func (l livePGStore) QuestReputationRows(ctx context.Context) ([]oracle2.QuestReputationRow, error) {
	return oracle2.QueryQuestReputationRows(ctx, l.pool)
}

func (l livePGStore) FactionQuests(ctx context.Context, factionID int64) ([]oracle2.FactionQuestRow, error) {
	return oracle2.QueryFactionQuests(ctx, l.pool, factionID)
}

func (l livePGStore) VendorsIndex(ctx context.Context, page, pageSize int) ([]oracle2.VendorIndexRow, int64, error) {
	return oracle2.QueryVendorsIndex(ctx, l.pool, page, pageSize)
}

func (l livePGStore) VendorRecord(ctx context.Context, npcID int64) (*oracle2.VendorRecord, error) {
	return oracle2.QueryVendorRecord(ctx, l.pool, npcID)
}

func (l livePGStore) AskCandidateFields(ctx context.Context, kind string, id int64) (map[string]any, error) {
	rows, err := oracle2.QueryFieldProvenance(ctx, l.pool, kind, strconv.FormatInt(id, 10))
	if err != nil {
		return nil, err
	}
	fields, _, _ := normalizeRecordFields(kind, rows)
	return fields, nil
}

// AskSuggestions returns up to three non-DEPRECATED near matches for a miss.
// Live uses a case-insensitive name match on the longest trailing fragment of
// the query; the SQLite export's edit-distance suggestion table is not part of
// the statement model, so a miss with no name hit returns no suggestions
// rather than guessing.
func (l livePGStore) AskSuggestions(ctx context.Context, query string) ([]askengine.Candidate, error) {
	frag := suggestionFragment(query)
	if frag == "" {
		return nil, nil
	}
	rows, err := l.pool.Query(ctx, `
SELECT DISTINCT kind, entity_id, value_json #>> '{}' AS name
  FROM public.v_field_provenance
 WHERE kind IN ('item','spell','quest','npc','object')
   AND property IN ('name','title')
   AND (value_json #>> '{}') ILIKE '%' || $1 || '%'
   AND lower(value_json #>> '{}') NOT LIKE '%deprecated%'
 ORDER BY kind, entity_id
 LIMIT 20`, frag)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]askengine.Candidate, 0, 3)
	for rows.Next() {
		var kind, idStr, name string
		if err := rows.Scan(&kind, &idStr, &name); err != nil {
			return nil, err
		}
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			continue
		}
		out = append(out, askengine.Candidate{Kind: kind, ID: id, Name: name, Href: oracle2.KindHref(kind, idStr)})
		if len(out) == 3 {
			break
		}
	}
	return out, rows.Err()
}

// RateLimiter tracks per-bucket request counts for 429 enforcement.
type RateLimiter struct {
	mu     sync.Mutex
	counts map[string]int
}

// NewRateLimiter creates an empty RateLimiter.
func NewRateLimiter() *RateLimiter {
	return &RateLimiter{counts: make(map[string]int)}
}

func (rl *RateLimiter) allow(bucket string, limit int) bool {
	if rl == nil || limit <= 0 {
		return true
	}
	rl.mu.Lock()
	defer rl.mu.Unlock()
	rl.counts[bucket]++
	return rl.counts[bucket] <= limit
}

// Config overrides environment-derived knobs (rate limits, release index, code sha).
type Config struct {
	SearchRateLimit  int
	AskRateLimit     int
	Limiter          *RateLimiter
	ReleaseIndexPath string
	ArtifactPaths    map[string]string
	CodeSHA          string
	CodeSource       string
	BuildKey         string
	DiffPath         string
}

// codeSHARe matches a full 40- or 64-hex commit id, mirroring manifest.py.
var codeSHARe = regexp.MustCompile(`^[0-9a-f]{40}(?:[0-9a-f]{24})?$`)

func getConfig(ctx context.Context) Config {
	if c, ok := ctx.Value(configContextKey{}).(Config); ok {
		if c.Limiter == nil {
			c.Limiter = NewRateLimiter()
		}
		if c.SearchRateLimit <= 0 {
			c.SearchRateLimit = defaultSearchRateLimit
		}
		if c.AskRateLimit <= 0 {
			c.AskRateLimit = defaultAskRateLimit
		}
		return c
	}
	return Config{
		ReleaseIndexPath: os.Getenv("NOTTHOTT_RELEASE_INDEX"),
		DiffPath:         os.Getenv("NOTTHOTT_DIFF_PATH"),
		CodeSHA:          os.Getenv("NOTTHOTT_CODE_SHA"),
		CodeSource:       os.Getenv("NOTTHOTT_CODE_SOURCE"),
		Limiter:          NewRateLimiter(),
		SearchRateLimit:  defaultSearchRateLimit,
		AskRateLimit:     defaultAskRateLimit,
	}
}

// resolveReleaseIndexPath returns the configured release index path, falling
// back to the pinned held index when the process was started without one. The
// 503-when-unattached contract still applies to a Config built without a path
// (the contract test constructs Config{} directly); the server config resolves
// the artifact default here.
func resolveReleaseIndexPath(configured string) string {
	if strings.TrimSpace(configured) != "" {
		return configured
	}
	return oracle2.ResolveReleaseIndexPath()
}

// DefaultServerConfig is the config the real server injects: the release
// index falls back to the pinned held artifact when the process was started
// without an explicit path. The contract test's bare Config{} is not injected
// and stays unattached (503), preserving the 503-when-unattached contract.
func DefaultServerConfig() Config {
	indexPath := resolveReleaseIndexPath("")
	return Config{
		ReleaseIndexPath: indexPath,
		ArtifactPaths:    resolveArtifactPaths(indexPath),
		BuildKey:         resolveArtifactBuildKey(indexPath),
		DiffPath:         os.Getenv("NOTTHOTT_DIFF_PATH"),
		CodeSHA:          os.Getenv("NOTTHOTT_CODE_SHA"),
		CodeSource:       os.Getenv("NOTTHOTT_CODE_SOURCE"),
	}
}

// WithServerConfig injects DefaultServerConfig into requests that do not carry
// a config, wiring the release artifact for the deployed server while leaving
// explicit/unattached configs untouched.
func WithServerConfig(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := r.Context().Value(configContextKey{}).(Config); !ok {
			r = r.WithContext(WithConfig(r.Context(), DefaultServerConfig()))
		}
		h.ServeHTTP(w, r)
	})
}

type storeContextKey struct{}
type configContextKey struct{}

// WithStore attaches a custom Store to ctx (for unit tests).
func WithStore(ctx context.Context, s Store) context.Context {
	return context.WithValue(ctx, storeContextKey{}, s)
}

// WithConfig attaches a Config to ctx (for unit tests).
func WithConfig(ctx context.Context, cfg Config) context.Context {
	return context.WithValue(ctx, configContextKey{}, cfg)
}

func resolveStore(ctx context.Context) (Store, bool) {
	if s, ok := ctx.Value(storeContextKey{}).(Store); ok {
		return s, s != nil
	}
	pool := platform.PoolFromContext(ctx)
	if pool == nil {
		return nil, false
	}
	return livePGStore{pool: pool}, true
}

// Routes exports every /api/v1 path declared in toolkit/openapi.yaml (26 paths).
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/api/v1/openapi.json", Handler: handleOpenAPI},
		{Method: http.MethodHead, Pattern: "/api/v1/openapi.json", Handler: handleOpenAPI},
		{Method: http.MethodGet, Pattern: "/api/v1/compare", Handler: handleCompare("")},
		{Method: http.MethodGet, Pattern: "/api/v1/items/compare", Handler: handleCompare("item")},
		{Method: http.MethodGet, Pattern: "/api/v1/items/{itemId}", Handler: handleRecord("item", "itemId", 1)},
		{Method: http.MethodGet, Pattern: "/api/v1/spells/{spellId}", Handler: handleRecord("spell", "spellId", 1)},
		{Method: http.MethodGet, Pattern: "/api/v1/quests/{questId}", Handler: handleRecord("quest", "questId", 1)},
		{Method: http.MethodGet, Pattern: "/api/v1/npcs/{npcId}", Handler: handleRecord("npc", "npcId", 1)},
		{Method: http.MethodGet, Pattern: "/api/v1/objects/{objectId}", Handler: handleRecord("object", "objectId", 1)},
		{Method: http.MethodGet, Pattern: "/api/v1/dungeons/{mapId}", Handler: handleRecord("dungeon", "mapId", 0)},
		{Method: http.MethodGet, Pattern: "/api/v1/item-sets/{itemSetId}", Handler: handleRecord("item_set", "itemSetId", 1)},
		{Method: http.MethodGet, Pattern: "/api/v1/zones/{zoneId}", Handler: handleZone},
		{Method: http.MethodGet, Pattern: "/api/v1/factions/{factionId}", Handler: handleFaction},
		{Method: http.MethodGet, Pattern: "/api/v1/factions/{factionId}/quests", Handler: handleFactionQuests},
		{Method: http.MethodGet, Pattern: "/api/v1/reputation", Handler: handleReputation},
		{Method: http.MethodGet, Pattern: "/api/v1/vendors", Handler: handleVendorsIndex},
		{Method: http.MethodGet, Pattern: "/api/v1/vendors/{npcId}", Handler: handleVendorRecord},
		{Method: http.MethodGet, Pattern: "/api/v1/trainers/in_place", Handler: handleTrainersInPlaceIndex},
		{Method: http.MethodGet, Pattern: "/api/v1/trainers", Handler: handleTrainersIndex},
		{Method: http.MethodGet, Pattern: "/api/v1/trainers/{npcId}", Handler: handleTrainerRecord},
		{Method: http.MethodGet, Pattern: "/api/v1/quests", Handler: handleBrowseList("quest")},
		{Method: http.MethodGet, Pattern: "/api/v1/items", Handler: handleBrowseList("item")},
		{Method: http.MethodGet, Pattern: "/api/v1/spells", Handler: handleBrowseList("spell")},
		{Method: http.MethodGet, Pattern: "/api/v1/item-sets", Handler: handleItemSetBrowseList()},
		{Method: http.MethodGet, Pattern: "/api/v1/events", Handler: handleEventsList},
		{Method: http.MethodGet, Pattern: "/api/v1/events/{eventId}", Handler: handleEventDetailAPI},
		{Method: http.MethodGet, Pattern: "/api/v1/search", Handler: handleSearch},
		{Method: http.MethodGet, Pattern: "/api/v1/ask", Handler: handleAsk},
		{Method: http.MethodGet, Pattern: "/api/v1/manifest", Handler: handleManifest},
		{Method: http.MethodGet, Pattern: "/api/v1/coverage", Handler: handleCoverage},
		{Method: http.MethodGet, Pattern: "/api/v1/corrections", Handler: handleCorrectionsPublicAPI},
		{Method: http.MethodGet, Pattern: "/api/v1/diff", Handler: handleDiff},
		{Method: http.MethodGet, Pattern: "/api/v1/diff/{kind}", Handler: handleDiffKind},
		{Method: http.MethodGet, Pattern: "/api/v1/data-releases", Handler: handleDataReleases},
		{Method: http.MethodGet, Pattern: "/api/v1/data-releases/{releaseId}", Handler: handleDataReleaseDetail},
		{Method: http.MethodGet, Pattern: "/api/v1/travel/flights", Handler: handleFlightTravel},
		{Method: http.MethodGet, Pattern: "/api/v1/mounts", Handler: handleMountsAPI},
		{Method: http.MethodGet, Pattern: "/api/v1/mounts/{mountId}", Handler: handleMountRecord},
		{Method: http.MethodGet, Pattern: "/api/v1/titles", Handler: handleTitlesAPI},
		{Method: http.MethodGet, Pattern: "/api/v1/titles/{titleId}", Handler: handleTitleRecord},
		{Method: http.MethodGet, Pattern: "/api/v1/pet-families", Handler: handlePetFamiliesAPI},
	}
}

func setAPICORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD")
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	setAPICORS(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, detail string) {
	body := map[string]any{"error": code}
	if detail != "" {
		body["detail"] = detail
	}
	writeJSON(w, status, body)
}

func handleOpenAPI(w http.ResponseWriter, r *http.Request) {
	setAPICORS(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(openapiSpecJSON)
}

// decodeFieldValue turns a statement value_json into a JSON value. Inner JSON
// strings (arrays/objects serialized as strings) are decoded so clients get
// structured values.
func decodeFieldValue(raw string) any {
	if raw == "" || raw == "null" {
		return nil
	}
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return raw
	}
	if s, ok := v.(string); ok {
		trimmed := strings.TrimSpace(s)
		if strings.HasPrefix(trimmed, "[") || strings.HasPrefix(trimmed, "{") {
			var inner any
			if json.Unmarshal([]byte(trimmed), &inner) == nil {
				return inner
			}
		}
	}
	return v
}

func asInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case int:
		return int64(x), true
	case float64:
		if x == float64(int64(x)) {
			return int64(x), true
		}
	case json.Number:
		n, err := x.Int64()
		return n, err == nil
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n, err == nil
	}
	return 0, false
}

func provLayer(layer string) string {
	if layer == "" {
		return "derived"
	}
	return layer
}

func buildBlock(info BuildInfo) map[string]any {
	version := info.Version
	if version == "" {
		version = "1.60.1.71619"
	}
	locale := info.Locale
	if locale == "" {
		locale = "enUS"
	}
	source := info.Source
	if source == "" {
		source = "client"
	}
	var buildKey any
	if info.BuildKey != "" {
		buildKey = info.BuildKey
	}
	return map[string]any{
		"version":   version,
		"build_key": buildKey,
		"locale":    locale,
		"source":    source,
	}
}

func hotfixBlock(info BuildInfo) map[string]any {
	status := info.HotfixStatus
	if status == "" {
		status = "not_recorded"
	}
	var sha any
	if info.HotfixSHA != "" {
		sha = info.HotfixSHA
	}
	return map[string]any{
		"status":         status,
		"dbcache_sha256": sha,
	}
}

func exportedAtValue(info BuildInfo) any {
	if info.ExportedAt == "" {
		return nil
	}
	return info.ExportedAt
}

func provenanceMap(rows []oracle2.FieldRow, info BuildInfo) map[string]any {
	prov := make(map[string]any, len(rows))
	for _, r := range rows {
		build := r.TargetBuild
		if build == "" {
			build = info.Version
		}
		entry := map[string]any{
			"layer":  provLayer(r.Layer),
			"source": r.Source,
			"build":  build,
			"locale": info.Locale,
			"status": "available",
		}
		prov[r.Property] = entry
	}
	return prov
}

// observedLayers derives the API layers map from v_field_provenance rows using
// the raw layer names the record-page drawer and v_field_provenance show.
func observedLayers(rows []oracle2.FieldRow) map[string]string {
	layers := map[string]string{}
	for _, r := range rows {
		if r.Layer != "" {
			layers[r.Layer] = "available"
		}
	}
	if len(layers) == 0 {
		layers["client"] = "available"
	}
	return layers
}

// observedLayersFromStatements derives the API layers map from ALL statement
// rows for an entity, including losing conflict rows that never win a field
// in v_field_provenance. Keys are the raw statement layer names.
func observedLayersFromStatements(stmts []oracle2.StatementRow) map[string]string {
	layers := map[string]string{}
	for _, s := range stmts {
		if s.Layer != "" {
			layers[s.Layer] = "available"
		}
	}
	if len(layers) == 0 {
		layers["client"] = "available"
	}
	return layers
}

// recordConflicts maps every conflict statement (a statement carrying the
// conflict_with_layer qualifier) to the OpenAPI Conflict shape:
// field + the winning (chosen) value as `client` + the losing value as
// `secondary`. The conflict statement's own value_json is the losing value;
// the winner comes from v_field_provenance for the same (entity, property).
// Entries are sorted by field then GUID so the payload is deterministic.
func recordConflicts(rows []oracle2.FieldRow, stmts []oracle2.StatementRow) (conflicts []map[string]any, conflictedFields map[string]bool) {
	conflictedFields = map[string]bool{}
	winners := make(map[string]oracle2.FieldRow, len(rows))
	for _, r := range rows {
		winners[r.Property] = r
	}
	losing := make([]oracle2.StatementRow, 0)
	for _, s := range stmts {
		if strings.TrimSpace(s.ConflictValue) != "" {
			losing = append(losing, s)
		}
	}
	sort.SliceStable(losing, func(i, j int) bool {
		if losing[i].Property != losing[j].Property {
			return losing[i].Property < losing[j].Property
		}
		return losing[i].GUID < losing[j].GUID
	})
	conflicts = make([]map[string]any, 0, len(losing))
	for _, s := range losing {
		var primary any
		if w, ok := winners[s.Property]; ok {
			primary = decodeFieldValue(w.ValueJSON)
		}
		conflicts = append(conflicts, map[string]any{
			"field":     s.Property,
			"client":    primary,
			"secondary": decodeFieldValue(s.ValueJSON),
		})
		conflictedFields[s.Property] = true
	}
	return conflicts, conflictedFields
}

// applyNameConflict exposes the OpenAPI name_conflict field for npc/object
// records when a name statement is contested, with a derived provenance entry
// (the provenance is computed from statement rows, not a stored statement).
func applyNameConflict(kind string, rec map[string]any, info BuildInfo, conflictedFields map[string]bool) {
	if kind != "npc" && kind != "object" {
		return
	}
	fields, _ := rec["fields"].(map[string]any)
	if fields == nil {
		return
	}
	conflict := conflictedFields["name"]
	fields["name_conflict"] = conflict
	prov, _ := rec["provenance"].(map[string]any)
	if prov == nil {
		prov = map[string]any{}
		rec["provenance"] = prov
	}
	build := info.Version
	if build == "" {
		build = "1.60.1.71619"
	}
	prov["name_conflict"] = map[string]any{
		"layer":  "derived",
		"source": "derived: statement conflict_with_layer on name",
		"build":  build,
		"locale": info.Locale,
		"status": "available",
	}
}

func baseRecord(kind string, id int64, info BuildInfo) map[string]any {
	return map[string]any{
		"kind":         kind,
		"id":           id,
		"build":        buildBlock(info),
		"hotfix":       hotfixBlock(info),
		"exported_at":  exportedAtValue(info),
		"layers":       map[string]string{"client": "available"},
		"availability": "available",
		"fields":       map[string]any{},
		"missing":      []string{},
		"provenance":   map[string]any{},
		"gaps":         []string{},
	}
}

func notFoundRecord(kind string, id int64, info BuildInfo) map[string]any {
	rec := baseRecord(kind, id, info)
	rec["availability"] = "not_available"
	rec["missing"] = []string{"record"}
	rec["gaps"] = []string{kind + "_not_found"}
	rec["layers"] = map[string]string{"client": "available"}
	return rec
}

// recordNotFoundFor writes the explicit 404 record for a missing entity.
func recordNotFoundFor(kind string, id int64, info BuildInfo) map[string]any {
	if kind == "item_set" {
		return notFoundRecord("item_set", id, info)
	}
	return notFoundRecord(kind, id, info)
}

func parsePathID(raw string, minID int) (int64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < int64(minID) {
		return 0, false
	}
	return id, true
}

func urlParam(r *http.Request, key string) string {
	if v := chi.URLParam(r, key); v != "" {
		return v
	}
	return platform.URLParam(r, key)
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// normalizeRecordFields maps raw statement properties to the API field names
// declared by openapi.yaml and fills honest nulls for required field keys.
func normalizeRecordFields(kind string, rows []oracle2.FieldRow) (fields map[string]any, missing []string, gaps []string) {
	fields = make(map[string]any, len(rows)+8)
	for _, r := range rows {
		v := decodeFieldValue(r.ValueJSON)
		switch {
		case kind == "item" && r.Property == "quality":
			fields["quality_id"] = v
		default:
			fields[r.Property] = v
		}
	}
	addNull := func(key string) {
		if _, ok := fields[key]; !ok {
			fields[key] = nil
		}
	}
	addGap := func(g string) {
		for _, existing := range gaps {
			if existing == g {
				return
			}
		}
		gaps = append(gaps, g)
	}
	switch kind {
	case "item":
		for _, key := range []string{"name", "description", "item_level", "required_level", "quality_id", "icon_id"} {
			if _, ok := fields[key]; !ok {
				addNull(key)
			}
		}
		// description is not carried by the statement model; it is an honest
		// null, not a sparse-row gap. name/item_level/required_level/quality_id
		// are the ItemSparse fields whose absence marks a partial record.
		for _, key := range []string{"name", "item_level", "required_level", "quality_id"} {
			if fields[key] == nil {
				missing = append(missing, key)
			}
		}
		if len(missing) > 0 {
			addGap("item_sparse_missing")
		}
	case "spell":
		for _, key := range []string{"name", "subtext", "description", "aura_description", "icon_id"} {
			addNull(key)
		}
		for _, key := range []string{"subtext", "description", "aura_description"} {
			if _, ok := fields[key]; !ok || fields[key] == nil {
				missing = append(missing, key)
			}
		}
		if len(missing) > 0 {
			addGap("spell_text_missing")
		}
	case "quest", "npc", "object":
		if zv, ok := fields["zone"]; ok {
			fields["zone_id"] = zv
		} else {
			addNull("zone_id")
		}
		addNull("zone_name")
		addNull("zone_name_source")
	case "dungeon":
		dungeonKeys := []string{"name", "instance_type", "instance_type_id", "zone_id", "zone_name",
			"zone_name_source", "encounters", "encounter_count", "group_finder_activities",
			"min_level", "max_level_suggestion", "max_players", "entrance", "dungeon_zones"}
		for _, key := range dungeonKeys {
			addNull(key)
		}
		if v, ok := fields["zone_name"]; ok && v != nil {
			if _, has := fields["zone_name_source"]; !has || fields["zone_name_source"] == nil {
				fields["zone_name_source"] = "client:AreaTable.AreaName_lang"
			}
		}
		if fields["zone_id"] == nil || fields["zone_name"] == nil || fields["zone_name_source"] == nil {
			addGap("zone_not_recorded")
		}
		if fields["min_level"] == nil || fields["max_level_suggestion"] == nil || fields["max_players"] == nil {
			addGap("group_finder_not_recorded")
		}
		for _, key := range dungeonKeys {
			if fields[key] == nil {
				missing = append(missing, key)
				if key != "zone_id" && key != "zone_name" && key != "zone_name_source" &&
					key != "min_level" && key != "max_level_suggestion" && key != "max_players" {
					addGap("field_not_recorded:" + key)
				}
			}
		}
	case "item_set":
		for _, key := range []string{"name", "members", "bonuses", "required_skill", "required_skill_rank", "icon_id"} {
			addNull(key)
		}
	case "zone":
		for _, key := range []string{"name", "state", "uimap_id", "uimap_name", "assignment_area_id"} {
			addNull(key)
		}
	}

	// Additive display strings only: raw fields and missing/gaps stay untouched.
	// Optional keys are omitted when the mask is zero/unmapped (absent == no restriction).
	maskString := func(v any) (string, bool) {
		switch x := v.(type) {
		case string:
			return x, true
		case json.Number:
			return x.String(), true
		case float64:
			return strconv.FormatFloat(x, 'f', -1, 64), true
		case int64:
			return strconv.FormatInt(x, 10), true
		case int:
			return strconv.Itoa(x), true
		}
		return "", false
	}
	switch kind {
	case "quest":
		if v, ok := fields["classes"]; ok && v != nil {
			if raw, ok := maskString(v); ok {
				if text, show := render.FormatClassMaskDisplay(raw); show {
					fields["classes_text"] = text
				}
			}
		}
		if v, ok := fields["races"]; ok && v != nil {
			if raw, ok := maskString(v); ok {
				if text, show := render.FormatRaceMaskDisplay(raw); show {
					fields["races_text"] = text
				}
			}
		}
	case "npc":
		if v, ok := fields["level"]; ok && v != nil {
			for _, r := range rows {
				if r.Property == "level" {
					if text, ok := render.FormatNPCLevelDisplay(r.ValueJSON); ok {
						fields["level_display"] = text
					}
					break
				}
			}
		}
	}
	return fields, missing, gaps
}

// unused guard to keep fmt imported for error details in sibling files.
var _ = fmt.Sprintf

type dungeonFieldSource struct {
	layer  string
	source string
}

var dungeonFieldSources = map[string]dungeonFieldSource{
	"name":                    {"client", "client:Map.MapName_lang"},
	"instance_type":           {"client", "client:Map.InstanceType"},
	"instance_type_id":        {"client", "client:Map.InstanceType"},
	"zone_id":                 {"client", "client:Map.AreaTableID"},
	"zone_name":               {"client", "client:AreaTable.AreaName_lang"},
	"zone_name_source":        {"derived", "derived:client:AreaTable.AreaName_lang"},
	"encounters":              {"client", "client:DungeonEncounter"},
	"encounter_count":         {"client", "client:DungeonEncounter"},
	"group_finder_activities": {"client", "client:GroupFinderActivity"},
	"min_level":               {"client", "client:GroupFinderActivity.MinLevel"},
	"max_level_suggestion":    {"client", "client:GroupFinderActivity.MaxLevelSuggestion"},
	"max_players":             {"client", "client:GroupFinderActivity.MaxPlayers"},
	"entrance":                {"annot:cjber", "cjber/tweaks-forever"},
	"dungeon_zones":           {"annot:cjber", "cjber/tweaks-forever"},
}

// completeDungeonProvenance adds an explicit provenance entry for every
// normalized dungeon field that has no statement-backed row. Derived fields
// (zone_name_source when a zone is present) are marked derived/available;
// null placeholders are marked not_available with a stable reason code, so no
// field is returned without provenance.
func completeDungeonProvenance(fields, prov map[string]any, info BuildInfo) {
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if _, ok := prov[key]; ok {
			continue
		}
		src, ok := dungeonFieldSources[key]
		if !ok {
			src = dungeonFieldSource{"client", "client:" + key}
		}
		entry := map[string]any{
			"layer":  src.layer,
			"source": src.source,
			"build":  info.Version,
			"locale": info.Locale,
			"status": "available",
		}
		if fields[key] == nil {
			if key == "zone_name_source" {
				entry["layer"] = "client"
				entry["source"] = "client:AreaTable.AreaName_lang"
			}
			entry["status"] = "not_available"
			switch key {
			case "zone_id", "zone_name", "zone_name_source":
				entry["reason_code"] = "zone_not_recorded"
				entry["reason"] = "No zone statement is recorded for this map in the pinned build."
			case "min_level", "max_level_suggestion", "max_players":
				entry["reason_code"] = "group_finder_not_recorded"
				entry["reason"] = "No GroupFinderActivity statement carries this field for this map in the pinned build."
			default:
				entry["reason_code"] = "field_not_recorded"
				entry["reason"] = "No statement carries this field for this map in the pinned build."
			}
		}
		prov[key] = entry
	}
}
