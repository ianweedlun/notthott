package records

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pipeline/recipes"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/surfaces/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Querier abstracts record browse and detail DB lookups for unit tests.
type Querier interface {
	QueryBuildMeta(ctx context.Context) (oracle2.BuildMeta, error)
	QueryBrowseOptions(ctx context.Context, kind string) (oracle2.BrowseOptions, error)
	QueryBrowseRecords(ctx context.Context, kind string, f oracle2.BrowseFilter) (oracle2.BrowseResult, error)
	QueryEntityExists(ctx context.Context, kind, entityID string) (bool, error)
	QueryFieldProvenance(ctx context.Context, kind, entityID string) ([]oracle2.FieldRow, error)
	QueryEntityStatements(ctx context.Context, kind, entityID string) ([]oracle2.StatementRow, error)
	ResolveEntityNames(ctx context.Context, refs []oracle2.EntityRef) (map[oracle2.EntityRef]string, error)
}

type querierContextKey struct{}

// WithQuerier attaches a custom Querier to ctx (for unit tests).
func WithQuerier(ctx context.Context, q Querier) context.Context {
	return context.WithValue(ctx, querierContextKey{}, q)
}

func getQuerier(ctx context.Context) (Querier, bool) {
	if q, ok := ctx.Value(querierContextKey{}).(Querier); ok && q != nil {
		return q, true
	}
	return nil, false
}

// Routes exports the records surface's HTTP routes (items, quests, npcs, objects).
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/items", Handler: handleBrowse("item")},
		{Method: http.MethodGet, Pattern: "/spells", Handler: handleBrowse("spell")},
		{Method: http.MethodGet, Pattern: "/quests", Handler: handleBrowse("quest")},
		{Method: http.MethodGet, Pattern: "/npcs", Handler: handleBrowse("npc")},
		{Method: http.MethodGet, Pattern: "/objects", Handler: handleBrowse("object")},
		{Method: http.MethodGet, Pattern: "/items/{id}", Handler: handleDetail("item")},
		{Method: http.MethodGet, Pattern: "/spells/{id}", Handler: handleDetail("spell")},
		{Method: http.MethodGet, Pattern: "/quests/{id}", Handler: handleDetail("quest")},
		{Method: http.MethodGet, Pattern: "/npcs/{id}", Handler: handleDetail("npc")},
		{Method: http.MethodGet, Pattern: "/objects/{id}", Handler: handleDetail("object")},
		{Method: http.MethodGet, Pattern: "/vendors/{id}", Handler: handleDetail("vendor")},
	}
}

type kindMeta struct {
	Kind      string
	Label     string
	Upper     string
	Plural    string
	APIPrefix string
}

var kindMetas = map[string]kindMeta{
	"item":   {Kind: "item", Label: "Items", Upper: "ITEM", Plural: "items", APIPrefix: "/api/v1/items"},
	"spell":  {Kind: "spell", Label: "Spells", Upper: "SPELL", Plural: "spells", APIPrefix: "/api/v1/spells"},
	"quest":  {Kind: "quest", Label: "Quests", Upper: "QUEST", Plural: "quests", APIPrefix: "/api/v1/quests"},
	"npc":    {Kind: "npc", Label: "NPCs", Upper: "NPC", Plural: "npcs", APIPrefix: "/api/v1/npcs"},
	"object": {Kind: "object", Label: "Objects", Upper: "OBJECT", Plural: "objects", APIPrefix: "/api/v1/objects"},
	"vendor": {Kind: "vendor", Label: "Vendors", Upper: "VENDOR", Plural: "vendors", APIPrefix: "/api/v1/vendors"},
}

// FilterControl represents one control in the house bfilters form.
type FilterControl struct {
	Param      string
	Label      string
	Type       string // "text" | "select" | "number"
	Value      string
	EmptyLabel string
	Options    []oracle2.SelectOption
}

// BrowseItem is a single row in a browse list.
type BrowseItem struct {
	ID          string
	Name        string
	Href        string
	Quality     *int
	Detail      string
	IconID      int64
	IconTier    string // npc: "portrait" | "family" (empty for non-npc / no held icon)
	DiffVerdict string
	DiffBadge   *ItemDiffBadgeVM
	// Structured cell text for the /items and /quests reference tables. A
	// missing value renders as an em dash; the sentence Detail string is kept
	// for the list-style kinds (spells, NPCs, objects).
	LevelText string
	SlotText  string
	SideText  string
	ZoneText  string
	// Structured cell text for the /npcs and /spells reference tables.
	SubnameText string
}

// BrowseFilterField is one grid cell in the primary or "More filters" filter
// area: a single control, or a min/max pair rendered side by side with each
// input explicitly labeled.
type BrowseFilterField struct {
	Controls []FilterControl
	Wide     bool
}

// BrowseViewModel holds all data needed to render a browse page or htmx results fragment.
type BrowseViewModel struct {
	Meta        kindMeta
	Controls    []FilterControl
	HasFilters  bool
	Notes       []string
	Items       []BrowseItem
	Total       int64
	Page        int
	PageSize    int
	Start       int
	End         int
	PrevHref    string
	NextHref    string
	DiffPinNote string
	// PrimaryFields / MoreFields are the shared S2 primary filter grid + More
	// filters split, populated for all five browse kinds (item, spell, quest,
	// npc, object).
	PrimaryFields []BrowseFilterField
	MoreFields    []BrowseFilterField
	// Curated default view state for /spells and /objects: RawTotal is the raw
	// matching entity count shown in the "of N results" line (RmetaTotal),
	// CuratedTotal is the unique curated name count, ShowAllHref links to the
	// raw ?all=1 view, and AllEntries/CuratedHref drive the ?all=1 banner.
	RawTotal       int64
	CuratedDefault bool
	CuratedTotal   int64
	AllEntries     bool
	ShowAllHref    string
	CuratedHref    string
}

func parseBrowseFilter(kind string, r *http.Request) (oracle2.BrowseFilter, error) {
	q := r.URL.Query()
	var f oracle2.BrowseFilter
	if rawQ := q.Get("q"); strings.ContainsRune(rawQ, 0) || !utf8.ValidString(rawQ) {
		return f, fmt.Errorf("invalid search query text")
	}
	f.Query = strings.TrimSpace(q.Get("q"))
	f.Page = 1
	// The house 800-reading cap: the spell index at the default page size must
	// fit the cap, so its default and maximum page size are 40 (other kinds
	// keep 50/100). Pagination remains available for deeper browsing.
	defaultPageSize, maxPageSize := 50, 100
	if kind == "spell" {
		defaultPageSize, maxPageSize = 40, 40
	}
	f.PageSize = defaultPageSize

	if raw := strings.TrimSpace(q.Get("page")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 {
			return f, fmt.Errorf("invalid page %q", raw)
		}
		f.Page = v
	}
	if raw := strings.TrimSpace(q.Get("page_size")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > maxPageSize {
			return f, fmt.Errorf("invalid page_size %q", raw)
		}
		f.PageSize = v
	}

	parseSelect := func(param string) (string, error) {
		raw := strings.TrimSpace(q.Get(param))
		if raw == "" || raw == "unknown" {
			return raw, nil
		}
		if _, err := strconv.Atoi(raw); err != nil {
			return "", fmt.Errorf("invalid %s %q", param, raw)
		}
		return raw, nil
	}

	var err error
	if f.Quality, err = parseSelect("quality"); err != nil {
		return f, err
	}
	if f.Slot, err = parseSelect("slot"); err != nil {
		return f, err
	}
	if f.Zone, err = parseSelect("zone"); err != nil {
		return f, err
	}
	if f.Side, err = parseSelect("side"); err != nil {
		return f, err
	}
	if strings.TrimSpace(q.Get("level_unknown")) == "unknown" {
		f.LevelUnknown = true
	}

	parseLevel := func(param string) (*int, error) {
		raw := strings.TrimSpace(q.Get(param))
		if raw == "" {
			return nil, nil
		}
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 {
			return nil, fmt.Errorf("invalid %s %q", param, raw)
		}
		if kind == "quest" && v > 60 {
			v = 60
		}
		return &v, nil
	}

	if f.LevelMin, err = parseLevel("level_min"); err != nil {
		return f, err
	}
	if f.LevelMax, err = parseLevel("level_max"); err != nil {
		return f, err
	}
	if kind == "quest" {
		bit, _, _, err := ParseQuestClassFilter(q)
		if err != nil {
			return f, err
		}
		f.ClassBit = bit
	}
	if kind == "item" {
		rawStat := strings.TrimSpace(q.Get("stat"))
		rawMin := strings.TrimSpace(q.Get("stat_min"))
		if rawStat == "" && rawMin != "" {
			return f, fmt.Errorf("stat_min requires stat")
		}
		if rawStat != "" {
			canon, typeID, ok := recipes.ResolveStatToken(rawStat)
			if !ok {
				return f, fmt.Errorf("invalid stat %q (allowed: %s)", rawStat, recipes.AllowedStatTokensText())
			}
			minVal := 1
			if rawMin != "" {
				v, err := strconv.Atoi(rawMin)
				if err != nil || v < 1 {
					return f, fmt.Errorf("invalid stat_min %q (must be a positive whole number)", rawMin)
				}
				minVal = v
			}
			f.StatToken = canon
			f.StatTypeID = typeID
			f.StatMin = minVal
		}
	}
	return f, nil
}

func buildControls(kind string, opts oracle2.BrowseOptions, f oracle2.BrowseFilter) ([]FilterControl, bool, []string) {
	var controls []FilterControl
	var notes []string

	controls = append(controls, FilterControl{
		Param: "q",
		Label: "Name",
		Type:  "text",
		Value: f.Query,
	})

	switch kind {
	case "item":
		if len(opts.Qualities) > 0 {
			var sel []oracle2.SelectOption
			for _, qid := range opts.Qualities {
				sel = append(sel, oracle2.SelectOption{
					Value: strconv.Itoa(qid),
					Label: browseQualityLabel(qid),
				})
			}
			controls = append(controls, FilterControl{
				Param: "quality", Label: "Quality", Type: "select", Value: f.Quality, Options: sel,
			})
		}
		if len(opts.Slots) > 0 {
			var sel []oracle2.SelectOption
			for _, sid := range opts.Slots {
				sel = append(sel, oracle2.SelectOption{
					Value: strconv.Itoa(sid),
					Label: render.DecodeInventoryType(sid),
				})
			}
			controls = append(controls, FilterControl{
				Param: "slot", Label: "Slot", Type: "select", Value: f.Slot, Options: sel,
			})
		}
		minVal, maxVal := "", ""
		if f.LevelMin != nil {
			minVal = strconv.Itoa(*f.LevelMin)
		}
		if f.LevelMax != nil {
			maxVal = strconv.Itoa(*f.LevelMax)
		}
		controls = append(controls,
			FilterControl{Param: "level_min", Label: "Item level at least", Type: "number", Value: minVal},
			FilterControl{Param: "level_max", Label: "Item level at most", Type: "number", Value: maxVal},
		)

	case "quest":
		if len(opts.Zones) > 0 || opts.HasNullZone {
			var sel []oracle2.SelectOption
			for _, zid := range opts.Zones {
				if zid == 0 {
					continue
				}
				lbl := fmt.Sprintf("Zone %d", zid)
				if zn := opts.ZoneNames[zid]; zn != "" {
					if zid > 0 {
						lbl = fmt.Sprintf("%s (ID %d)", zn, zid)
					} else {
						lbl = zn
					}
				}
				sel = append(sel, oracle2.SelectOption{Value: strconv.Itoa(zid), Label: lbl})
			}
			if opts.HasNullZone {
				sel = append(sel, oracle2.SelectOption{Value: "unknown", Label: "Unknown zone (no zone recorded)"})
				notes = append(notes, "“Unknown …” options match records with no value recorded for that filter.")
			}
			controls = append(controls, FilterControl{
				Param: "zone", Label: "Zone", Type: "select", Value: f.Zone, Options: sel,
			})
		}
		if len(opts.Sides) > 0 || opts.HasNullSide {
			var sel []oracle2.SelectOption
			for _, sid := range opts.Sides {
				if sid == 0 {
					// Value stays "0"; the browse Side column renders em-dash for
					// the default both-factions case and the "Both factions"
					// explanation lives once in the Filter notes drawer.
					sel = append(sel, oracle2.SelectOption{Value: "0", Label: "Both"})
					continue
				}
				if lbl, ok := render.DecodeQuestSide(sid); ok {
					sel = append(sel, oracle2.SelectOption{Value: strconv.Itoa(sid), Label: lbl})
				}
			}
			if opts.HasNullSide {
				sel = append(sel, oracle2.SelectOption{Value: "unknown", Label: "Unknown side (no side recorded)"})
			}
			controls = append(controls, FilterControl{
				Param: "side", Label: "Side", Type: "select", Value: f.Side, Options: sel,
			})
		}
		minVal, maxVal := "", ""
		if f.LevelMin != nil {
			minVal = strconv.Itoa(*f.LevelMin)
		}
		if f.LevelMax != nil {
			maxVal = strconv.Itoa(*f.LevelMax)
		}
		controls = append(controls,
			FilterControl{Param: "level_min", Label: "Quest level at least", Type: "number", Value: minVal},
			FilterControl{Param: "level_max", Label: "Quest level at most", Type: "number", Value: maxVal},
			FilterControl{Param: "class", Label: "Class quest", Type: "select", Value: QuestClassName(f.ClassBit), EmptyLabel: "All classes (any)", Options: QuestClassSelectOptions()},
		)
		notes = append(notes, "Quest levels above 60 count as 60 in a level band.")
		notes = append(notes, "“Both factions” quests show an em dash in the Side column.")

	case "npc":
		if len(opts.Zones) > 0 || opts.HasNullZone {
			var sel []oracle2.SelectOption
			for _, zid := range opts.Zones {
				if zid == 0 {
					continue
				}
				lbl := fmt.Sprintf("Zone %d", zid)
				if zn := opts.ZoneNames[zid]; zn != "" {
					if zid > 0 {
						lbl = fmt.Sprintf("%s (ID %d)", zn, zid)
					} else {
						lbl = zn
					}
				}
				sel = append(sel, oracle2.SelectOption{Value: strconv.Itoa(zid), Label: lbl})
			}
			if opts.HasNullZone {
				sel = append(sel, oracle2.SelectOption{Value: "unknown", Label: "Unknown zone (no zone recorded)"})
				notes = append(notes, "“Unknown …” options match records with no value recorded for that filter.")
			}
			controls = append(controls, FilterControl{
				Param: "zone", Label: "Zone", Type: "select", Value: f.Zone, Options: sel,
			})
		}
		minVal, maxVal := "", ""
		if f.LevelMin != nil {
			minVal = strconv.Itoa(*f.LevelMin)
		}
		if f.LevelMax != nil {
			maxVal = strconv.Itoa(*f.LevelMax)
		}
		controls = append(controls,
			FilterControl{Param: "level_min", Label: "NPC level at least", Type: "number", Value: minVal},
			FilterControl{Param: "level_max", Label: "NPC level at most", Type: "number", Value: maxVal},
		)

	case "object":
		if len(opts.Zones) > 0 || opts.HasNullZone {
			var sel []oracle2.SelectOption
			for _, zid := range opts.Zones {
				if zid == 0 {
					continue
				}
				lbl := fmt.Sprintf("Zone %d", zid)
				if zn := opts.ZoneNames[zid]; zn != "" {
					if zid > 0 {
						lbl = fmt.Sprintf("%s (ID %d)", zn, zid)
					} else {
						lbl = zn
					}
				}
				sel = append(sel, oracle2.SelectOption{Value: strconv.Itoa(zid), Label: lbl})
			}
			if opts.HasNullZone {
				sel = append(sel, oracle2.SelectOption{Value: "unknown", Label: "Unknown zone (no zone recorded)"})
				notes = append(notes, "“Unknown …” options match records with no value recorded for that filter.")
			}
			controls = append(controls, FilterControl{
				Param: "zone", Label: "Zone", Type: "select", Value: f.Zone, Options: sel,
			})
		}
	}

	hasFilters := false
	for _, c := range controls {
		if c.Value != "" {
			hasFilters = true
			break
		}
	}
	return controls, hasFilters, notes
}

// queryItemFacetInts runs the same DISTINCT facet query as
// oracle2.QueryBrowseOptions for one item property (quality / inventory_type).
func queryItemFacetInts(ctx context.Context, pool *pgxpool.Pool, prop string) ([]int, error) {
	rows, err := pool.Query(ctx, `
SELECT DISTINCT (value_json #>> '{}')::int
  FROM public.v_field_provenance
 WHERE kind = $1 AND property = $2
   AND (value_json #>> '{}') ~ '^-?[0-9]+$'
 ORDER BY 1`, "item", prop)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// browseLastPage is the number of the last page for a total/page-size pair.
// An empty index still has a valid page 1, matching the API page_not_found
// contract (last_page is never below 1).
func browseLastPage(total int64, pageSize int) int {
	if pageSize < 1 {
		pageSize = 1
	}
	if total <= 0 {
		return 1
	}
	return int((total + int64(pageSize) - 1) / int64(pageSize))
}

// browsePageHref wraps browsePageHref keeping the optional spell class_set filter.
func browsePageHref(plural string, f oracle2.BrowseFilter, page int) string {
	return browsePageHrefWithClass(plural, f, extraBrowseParams{}, page)
}

func browsePageHrefWithClass(plural string, f oracle2.BrowseFilter, ex extraBrowseParams, page int) string {
	href := browsePageHrefExtra(plural, f, ex, page)
	if f.ClassSet == "" && f.ClassBit == 0 && f.StatToken == "" {
		return href
	}
	u, err := url.Parse(href)
	if err != nil {
		return href
	}
	q := u.Query()
	if f.ClassSet != "" {
		q.Set("class_set", f.ClassSet)
	}
	if f.ClassBit != 0 {
		q.Set("class", QuestClassName(f.ClassBit))
		q.Del("class_bit")
	}
	if f.StatToken != "" {
		q.Set("stat", f.StatToken)
		if f.StatMin > 0 {
			q.Set("stat_min", strconv.Itoa(f.StatMin))
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// browseDashClass marks an empty structured table cell; CSS renders the em
// dash placeholder for default/missing values (kept out of the text copy so
// repeated default placeholders are not read out as prose).
func browseDashClass(s string) string {
	if strings.TrimSpace(s) == "" {
		return "bt-dashcell"
	}
	return ""
}

// browseFilterLabel returns the visible label for a filter control. Paired
// min/max inputs get compact, explicit labels; single controls keep the
// builder's label unchanged.
func browseFilterLabel(kind string, ctrl FilterControl, paired bool) string {
	if !paired {
		return ctrl.Label
	}
	switch ctrl.Param {
	case "level_min":
		switch kind {
		case "quest":
			return "Quest level ≥"
		case "npc":
			return "NPC level ≥"
		}
		return "Item level ≥"
	case "level_max":
		switch kind {
		case "quest":
			return "Quest level ≤"
		case "npc":
			return "NPC level ≤"
		}
		return "Item level ≤"
	case "required_level_min":
		return "Req. level ≥"
	case "required_level_max":
		return "Req. level ≤"
	}
	return ctrl.Label
}

// splitBrowseFilterFields splits the assembled browse controls into the shared
// S2 primary filter grid and the "More filters" disclosure cells for all five
// browse kinds. A two-param cell renders a labeled min/max pair; any control
// the explicit layout did not name is appended to More filters so no control
// is ever lost.
func splitBrowseFilterFields(kind string, controls []FilterControl) (primary, more []BrowseFilterField) {
	byParam := make(map[string]FilterControl, len(controls))
	for _, c := range controls {
		byParam[c.Param] = c
	}
	used := map[string]bool{}
	add := func(dst *[]BrowseFilterField, params ...string) {
		var f BrowseFilterField
		for _, p := range params {
			if c, ok := byParam[p]; ok && !used[p] {
				f.Controls = append(f.Controls, c)
				used[p] = true
			}
		}
		if len(f.Controls) > 0 {
			if len(params) > 0 {
				f.Wide = browseFilterFieldWide(kind, params[0])
			}
			*dst = append(*dst, f)
		}
	}
	switch kind {
	case "item":
		for _, p := range []string{"q", "quality", "slot"} {
			add(&primary, p)
		}
		add(&primary, "level_min", "level_max")
		for _, p := range []string{"class", "subclass"} {
			add(&more, p)
		}
		add(&more, "required_level_min", "required_level_max")
		add(&more, "stat")
	case "quest":
		for _, p := range []string{"q", "side"} {
			add(&primary, p)
		}
		add(&primary, "level_min", "level_max")
		for _, p := range []string{"zone", "class"} {
			add(&more, p)
		}
	case "spell":
		for _, p := range []string{"q", "power"} {
			add(&primary, p)
		}
		for _, p := range []string{"rank", "class_set"} {
			add(&more, p)
		}
	case "npc":
		for _, p := range []string{"q", "zone"} {
			add(&primary, p)
		}
		add(&primary, "level_min", "level_max")
	case "object":
		for _, p := range []string{"q", "zone"} {
			add(&primary, p)
		}
	default:
		return nil, nil
	}
	for _, c := range controls {
		if !used[c.Param] {
			add(&more, c.Param)
		}
	}
	return primary, more
}

func formatBrowseDetail(kind string, row oracle2.BrowseRow, zoneNames map[int]string) string {
	var parts []string
	switch kind {
	case "item":
		if row.Level != nil {
			parts = append(parts, fmt.Sprintf("iLvl %d", *row.Level))
		}
		if row.Slot != nil {
			parts = append(parts, render.DecodeInventoryType(*row.Slot))
		}
	case "quest":
		if row.Level != nil {
			parts = append(parts, fmt.Sprintf("Lvl %d", *row.Level))
		}
		if row.Side != nil {
			if lbl, ok := render.DecodeQuestSide(*row.Side); ok {
				parts = append(parts, lbl)
			}
		}
		if row.ZoneID != nil && *row.ZoneID != 0 {
			if zn := zoneNames[*row.ZoneID]; zn != "" {
				parts = append(parts, zn)
			} else {
				parts = append(parts, fmt.Sprintf("Zone %d", *row.ZoneID))
			}
		}
	case "npc":
		if row.Subname != "" {
			parts = append(parts, "<"+row.Subname+">")
		}
		if row.Level != nil {
			parts = append(parts, fmt.Sprintf("Lvl %d", *row.Level))
		}
		if row.ZoneID != nil && *row.ZoneID != 0 {
			if zn := zoneNames[*row.ZoneID]; zn != "" {
				parts = append(parts, zn)
			} else {
				parts = append(parts, fmt.Sprintf("Zone %d", *row.ZoneID))
			}
		}
	case "object":
		if row.ZoneID != nil && *row.ZoneID != 0 {
			if zn := zoneNames[*row.ZoneID]; zn != "" {
				parts = append(parts, zn)
			} else {
				parts = append(parts, fmt.Sprintf("Zone %d", *row.ZoneID))
			}
		}
	}
	return strings.Join(parts, " · ")
}

// setBrowseVaryHXRequest marks browse HTML responses as varying on HX-Request
// (preserving any existing Vary tokens, never duplicating HX-Request) so caches
// never serve a fragment cached under a URL for a full-document navigation.
func setBrowseVaryHXRequest(w http.ResponseWriter) {
	h := w.Header()
	for _, v := range h.Values("Vary") {
		for _, token := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(token), "HX-Request") {
				return
			}
		}
	}
	h.Add("Vary", "HX-Request")
}

func handleBrowse(kind string) http.HandlerFunc {
	km := kindMetas[kind]
	return func(w http.ResponseWriter, r *http.Request) {
		filter, err := parseBrowseFilter(kind, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		ex, err := parseExtraBrowse(kind, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if browseCuratedKind(kind) && browseShowAllEnabled(r.URL.Query()) {
			ex.ShowAll = true
		}
		if kind == "spell" {
			filter.ClassSet, err = ParseSpellClassFilterValues(r.URL.Query())
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		}
		requestedPage := filter.Page
		queryFilter := filter
		if kind == "spell" && filter.ClassSet != "" {
			// QueryBrowseRecords handles power/rank EXISTS alongside ClassSet.
			queryFilter.Power = ex.Power
			queryFilter.Rank = ex.Rank
		}
		useExtra := ex.active()
		if kind == "item" && queryFilter.StatTypeID > 0 {
			// queryItemBrowseRecords natively applies Class, Subclass, RequiredLevelMin/Max,
			// Quality, Slot, LevelMin/Max and Query alongside the item_stats semi-join.
			queryFilter.Class = ex.Class
			queryFilter.Subclass = ex.Subclass
			queryFilter.RequiredLevelMin = ex.ReqMin
			queryFilter.RequiredLevelMax = ex.ReqMax
			useExtra = false
		}
		if platform.PageOffsetOverflows(requestedPage, filter.PageSize) {
			queryFilter.Page = 1
		}
		curatedDefault := browseCuratedKind(kind) && !ex.ShowAll
		curatedFilter := queryFilter
		if curatedDefault && kind == "spell" {
			// The unified curated query applies power/rank predicates itself.
			curatedFilter.Power = ex.Power
			curatedFilter.Rank = ex.Rank
		}
		var rawBrowseTotal int64
		curatedRan := false

		pool := platform.PoolFromContext(r.Context())
		var (
			meta     oracle2.BuildMeta
			opts     oracle2.BrowseOptions
			extraOpt extraBrowseOptions
			res      oracle2.BrowseResult
		)

		if q, ok := getQuerier(r.Context()); ok {
			meta, err = q.QueryBuildMeta(r.Context())
			if err == nil {
				opts, err = q.QueryBrowseOptions(r.Context(), kind)
			}
			if err == nil && curatedDefault && pool != nil {
				res, rawBrowseTotal, err = queryCuratedBrowseRecords(r.Context(), pool, kind, curatedFilter)
				curatedRan = err == nil
			} else if err == nil && useExtra && pool != nil {
				res, err = queryExtraBrowseRecords(r.Context(), pool, kind, queryFilter, ex)
			} else if err == nil {
				res, err = q.QueryBrowseRecords(r.Context(), kind, queryFilter)
			}
			if err == nil && pool != nil && (kind == "item" || kind == "spell") {
				extraOpt, err = queryExtraBrowseOptions(r.Context(), pool, kind)
			}
		} else {
			if pool == nil {
				http.Error(w, "database pool not configured", http.StatusServiceUnavailable)
				return
			}
			if kind == "item" {
				// Item browse issues independent read-only queries; run them
				// concurrently on separate pool connections so page p95 reflects
				// the slowest single query rather than their sum. Item browse never
				// reads opts.ZoneNames (quest-only), so skip that heavy zone join and
				// run the two item facet DISTINCT queries in parallel. SQL for rows
				// and facet values is identical to QueryBrowseOptions / Browse.
				ctx := r.Context()
				var metaErr, qualErr, slotErr, resErr, extraOptErr error
				var wg sync.WaitGroup
				wg.Add(5)
				go func() { defer wg.Done(); meta, metaErr = oracle2.QueryBuildMeta(ctx, pool) }()
				go func() { defer wg.Done(); opts.Qualities, qualErr = queryItemFacetInts(ctx, pool, "quality") }()
				go func() { defer wg.Done(); opts.Slots, slotErr = queryItemFacetInts(ctx, pool, "inventory_type") }()
				go func() {
					defer wg.Done()
					if useExtra {
						res, resErr = queryExtraBrowseRecords(ctx, pool, kind, queryFilter, ex)
					} else {
						res, resErr = oracle2.QueryBrowseRecords(ctx, pool, kind, queryFilter)
					}
				}()
				go func() { defer wg.Done(); extraOpt, extraOptErr = queryExtraBrowseOptions(ctx, pool, kind) }()
				wg.Wait()
				for _, e := range []error{metaErr, qualErr, slotErr, resErr, extraOptErr} {
					if e != nil {
						err = e
						break
					}
				}
			} else if kind == "spell" || kind == "quest" {
				// Run independent read-only queries concurrently so page p95 is the
				// slowest single query rather than meta + facets + rows summed (D1).
				// Spell controls/formatters never read BrowseOptions, so skip its
				// heavy zone-name self-join for spell browse entirely.
				ctx := r.Context()
				var metaErr, optsErr, resErr, extraOptErr error
				var wg sync.WaitGroup
				wg.Add(3)
				go func() { defer wg.Done(); meta, metaErr = oracle2.QueryBuildMeta(ctx, pool) }()
				go func() {
					defer wg.Done()
					if kind == "quest" {
						opts, optsErr = oracle2.QueryBrowseOptions(ctx, pool, kind)
						return
					}
					extraOpt, extraOptErr = queryExtraBrowseOptions(ctx, pool, kind)
				}()
				go func() {
					defer wg.Done()
					if curatedDefault {
						res, rawBrowseTotal, resErr = queryCuratedBrowseRecords(ctx, pool, kind, curatedFilter)
						if resErr == nil {
							curatedRan = true
						}
						return
					}
					if kind == "spell" && ex.active() && filter.ClassSet == "" {
						res, resErr = queryExtraBrowseRecords(ctx, pool, kind, queryFilter, ex)
						return
					}
					res, resErr = oracle2.QueryBrowseRecords(ctx, pool, kind, queryFilter)
				}()
				wg.Wait()
				for _, e := range []error{metaErr, optsErr, extraOptErr, resErr} {
					if e != nil {
						err = e
						break
					}
				}
			} else {
				meta, err = oracle2.QueryBuildMeta(r.Context(), pool)
				if err == nil {
					opts, err = oracle2.QueryBrowseOptions(r.Context(), pool, kind)
				}
				if err == nil {
					if curatedDefault {
						res, rawBrowseTotal, err = queryCuratedBrowseRecords(r.Context(), pool, kind, curatedFilter)
						curatedRan = err == nil
					} else {
						res, err = oracle2.QueryBrowseRecords(r.Context(), pool, kind, queryFilter)
					}
				}
			}
		}
		if err != nil {
			if errors.Is(err, oracle2.ErrItemStatsSidecarMissing) {
				http.Error(w, "item_stats sidecar not loaded", http.StatusServiceUnavailable)
				return
			}
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}

		// Out-of-range pages must not fall through to the ordinary zero-results
		// empty state: that would claim the pinned export holds none of this
		// kind. Match the API's page_not_found policy with an honest 404.
		lastPage := browseLastPage(res.Total, res.PageSize)
		if requestedPage > lastPage {
			hasFilters := filter.Query != "" || filter.Quality != "" || filter.Slot != "" ||
				filter.Zone != "" || filter.Side != "" ||
				filter.LevelMin != nil || filter.LevelMax != nil || filter.LevelUnknown || ex.active() || filter.ClassSet != "" || filter.ClassBit != 0 || filter.StatTypeID > 0
			validHref := browsePageHrefWithClass(km.Plural, filter, ex, lastPage)
			pageMeta := render.PageMeta{
				Title:          km.Label,
				Build:          meta.TargetBuild,
				StatementCount: meta.StatementCount,
			}
			setBrowseVaryHXRequest(w)
			if r.Header.Get("HX-Request") == "true" {
				w.Header().Set("Cache-Control", "no-store")
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusNotFound)
			if r.Header.Get("HX-Request") == "true" {
				_ = OutOfRangeResults(km, requestedPage, lastPage, validHref, res.Total > 0, hasFilters).Render(r.Context(), w)
				return
			}
			_ = OutOfRangePage(pageMeta, km, requestedPage, lastPage, validHref, res.Total > 0, hasFilters).Render(r.Context(), w)
			return
		}

		controls, hasFilters, notes := buildControls(kind, opts, filter)
		controls, notes = appendExtraControls(kind, controls, extraOpt, ex, notes)
		if kind == "item" {
			// Compact core-stat select keeps full /items page within the 800-reading house cap
			// (all curated tokens remain accepted via the stat query param and /api/v1/items).
			coreStatOptions := []struct{ token, label string }{
				{"stamina", "Stamina"}, {"strength", "Strength"}, {"agility", "Agility"},
				{"intellect", "Intellect"}, {"spirit", "Spirit"}, {"crit", "Crit"}, {"hit", "Hit"},
				{"haste", "Haste"}, {"spell_power", "Spell power"}, {"attack_power", "Attack power"},
				{"mp5", "MP5"}, {"fire_resist", "Fire resist"}, {"nature_resist", "Nature resist"},
			}
			statOpts := make([]oracle2.SelectOption, 0, len(coreStatOptions))
			for _, so := range coreStatOptions {
				statOpts = append(statOpts, oracle2.SelectOption{Value: so.token, Label: so.label})
			}
			controls = append(controls,
				FilterControl{Param: "stat", Label: "Stat", Type: "select", Value: filter.StatToken, EmptyLabel: "All stats", Options: statOpts},
			)
		}
		if kind == "spell" {
			controls = append(controls, FilterControl{
				Param:   "class_set",
				Label:   "Class",
				Type:    "select",
				Value:   filter.ClassSet,
				Options: SpellClassSelectOptions(),
			})
		}
		hasFilters = hasFilters || ex.active() || filter.ClassSet != "" || filter.StatTypeID > 0
		items := make([]BrowseItem, 0, len(res.Rows))
		for _, row := range res.Rows {
			item := BrowseItem{
				ID:      row.ID,
				Name:    row.Name,
				Href:    fmt.Sprintf("/%s/%s", km.Plural, row.ID),
				Quality: row.Quality,
				Detail:  formatBrowseDetail(kind, row, opts.ZoneNames),
				IconID:  row.IconID,
			}
			switch kind {
			case "item":
				if row.Level != nil {
					item.LevelText = strconv.Itoa(*row.Level)
				}
				if row.Slot != nil {
					item.SlotText = render.DecodeInventoryType(*row.Slot)
				}
			case "quest":
				if row.Level != nil {
					item.LevelText = strconv.Itoa(*row.Level)
				}
				if row.Side != nil && *row.Side != 0 {
					if lbl, ok := render.DecodeQuestSide(*row.Side); ok {
						item.SideText = lbl
					}
				}
				if row.ZoneID != nil && *row.ZoneID != 0 {
					if zn := opts.ZoneNames[*row.ZoneID]; zn != "" {
						item.ZoneText = zn
					} else {
						item.ZoneText = fmt.Sprintf("Zone %d", *row.ZoneID)
					}
				}
			}
			if kind == "npc" {
				// Slice A: the generated artifact holds the NPC's held portrait/family
				// FDID; rows without one keep IconID 0 and render no tile (OD-3).
				if ic, ok := lookupNPCIconIDWithPool(r.Context(), pool, row.ID); ok {
					item.IconID = ic.FDID
					item.IconTier = ic.Tier
				}
				if row.Level != nil {
					item.LevelText = strconv.Itoa(*row.Level)
				}
				item.SubnameText = row.Subname
				if row.ZoneID != nil && *row.ZoneID != 0 {
					if zn := opts.ZoneNames[*row.ZoneID]; zn != "" {
						item.ZoneText = zn
					} else {
						item.ZoneText = fmt.Sprintf("Zone %d", *row.ZoneID)
					}
				}
			}
			items = append(items, item)
		}
		// W2-1 browse tables: NPC levels are array-shaped in the oracle
		// (QueryBrowseRecords leaves Level nil) and spell levels live in the
		// pinned client SpellLevels table — fill both before rendering.
		if kind == "npc" {
			fillNPCBrowseLevels(r.Context(), pool, items)
		}
		if kind == "spell" {
			fillSpellBrowseLevels(r.Context(), items)
		}

		start, end := 0, 0
		if len(items) > 0 {
			start = (res.Page-1)*res.PageSize + 1
			end = start + len(items) - 1
		}
		var prevHref, nextHref string
		if res.Page > 1 {
			prevHref = browsePageHrefWithClass(km.Plural, filter, ex, res.Page-1)
		}
		if int64(res.Page*res.PageSize) < res.Total {
			nextHref = browsePageHrefWithClass(km.Plural, filter, ex, res.Page+1)
		}

		var diffPinNote string
		if kind == "item" || kind == "spell" || kind == "quest" {
			ids := make([]string, 0, len(items))
			for _, it := range items {
				ids = append(ids, it.ID)
			}
			dr := LookupKindDiffs(r.Context(), kind, meta.TargetBuild, "", ids)
			if dr.Status == ItemDiffStatusOK {
				for i := range items {
					v := dr.VerdictFor(items[i].ID)
					items[i].DiffVerdict = v.Verdict
					b := BuildItemBadge(v, dr.Pair, dr.Cross)
					if kind != "item" && v.Verdict == ItemVerdictNoVerdict {
						// Spell/quest rows without a diff_entity verdict show no note/badge.
						b.ShowNoVerdict = false
					}
					items[i].DiffBadge = &b
				}
			} else if dr.Status == ItemDiffStatusPinMismatch {
				diffPinNote = dr.PinNote
			}
		}

		vm := BrowseViewModel{
			Meta:        km,
			Controls:    controls,
			HasFilters:  hasFilters,
			Notes:       notes,
			Items:       items,
			Total:       res.Total,
			Page:        res.Page,
			PageSize:    res.PageSize,
			Start:       start,
			End:         end,
			PrevHref:    prevHref,
			NextHref:    nextHref,
			DiffPinNote: diffPinNote,
		}
		if curatedRan && curatedDefault {
			vm.CuratedDefault = true
			vm.RawTotal = rawBrowseTotal
			vm.CuratedTotal = res.Total
			vm.ShowAllHref = browseToggleHref(km.Plural, r.URL.Query(), true)
		}
		if browseCuratedKind(kind) && ex.ShowAll {
			vm.AllEntries = true
			vm.CuratedHref = browseToggleHref(km.Plural, r.URL.Query(), false)
		}
		vm.PrimaryFields, vm.MoreFields = splitBrowseFilterFields(kind, controls)

		setBrowseVaryHXRequest(w)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.Header.Get("HX-Request") == "true" {
			w.Header().Set("Cache-Control", "no-store")
			if err := BrowseResultsPartial(vm).Render(r.Context(), w); err != nil {
				http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
			}
			return
		}
		pageMeta := render.PageMeta{
			Title:          km.Label,
			Build:          meta.TargetBuild,
			StatementCount: meta.StatementCount,
		}
		if err := BrowsePage(pageMeta, vm).Render(r.Context(), w); err != nil {
			http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
		}
	}
}

// LinkedEntity represents a resolved [Name] link inside a detail field.
type LinkedEntity struct {
	Href    string
	Name    string
	Prefix  string
	Quality *int
	Suffix  string
}

// DetailField represents one row in a record detail page's field grid.
type DetailField struct {
	Property   string
	Label      string
	Status     string // "present" | "empty" | "missing"
	Text       string
	ClientText bool
	Links      []LinkedEntity
	HasProv    bool
	ProvRow    oracle2.FieldRow
	Statements []oracle2.StatementRow
}

// SpellHeroLine is one text line in the spell record-page tooltip hero card.
// It carries the same display text as the Fields table row (provenance stays
// in the drawer), so the hero never invents or re-formats values.
type SpellHeroLine struct {
	Property string
	Class    string
	Text     string
}

// spellHeroLines returns the deduped description/subtext/aura_description
// lines rendered in the spell tooltip hero card.
func spellHeroLines(vm DetailViewModel) []SpellHeroLine {
	var out []SpellHeroLine
	seen := map[string]bool{}
	for _, spec := range []struct{ prop, cls string }{
		{"description", "text-sm text-base-content/90 whitespace-pre-line break-words"},
		{"subtext", "text-xs text-base-content/75 whitespace-pre-line break-words"},
		{"aura_description", "text-xs text-base-content/80 whitespace-pre-line break-words"},
	} {
		for _, f := range vm.Fields {
			if f.Property != spec.prop || f.Status != "present" {
				continue
			}
			txt := strings.TrimSpace(f.Text)
			if txt == "" || seen[txt] {
				continue
			}
			seen[txt] = true
			out = append(out, SpellHeroLine{Property: spec.prop, Class: spec.cls, Text: txt})
		}
	}
	return out
}

// DetailViewModel holds all data needed to render a record detail page.
type DetailViewModel struct {
	Meta        kindMeta
	ID          string
	Name        string
	NameStatus  string // "present" | "empty" | "missing"
	Quality     *int
	TypeLine    string
	SummaryLine string
	ItemLevel   string
	ReqLevel    string
	TargetBuild string
	// SiteBuild is the statement-layer build shown in the Details drawer (the
	// build the site serves). TargetBuild is the build of the provenance layer
	// that supplies the record's leading fields; the hero version chip labels
	// both so the two numbers are never confused.
	SiteBuild string
	IconID    int64
	Fields    []DetailField
	Model     *models.RecordModelView

	Locations         *LocationsSectionVM
	QuestLocations    *QuestLocationsVM
	Vendor            *VendorExtrasVM
	ItemSources       *ItemSourcesVM
	ItemSourceMap     *ItemSourceMapVM
	ItemSoldBy        *ItemSoldByVM
	ItemDroppedBy     *ItemDroppedByVM
	ItemCraftedBy     *ItemCraftedByVM
	Trainers          *SpellTrainersVM
	TrainerMap        *SpellTrainerMapVM
	QuestSteps        *QuestStepsVM
	QuestChain        *QuestChainVM
	QuestStarterItems *QuestStarterItemsVM
	// QuestObjectStarters is the additive Object starters block for quests
	// carrying an annot:foreverfraddons quest.object_givers statement (gameobject
	// quest starters, separate from NPC givers).
	QuestObjectStarters *QuestObjectStartersVM
	// ObjectStarterExtraQuests is the additive Additional object-started quests
	// block for objects whose reverse quest.object_givers index adds quests not
	// already in the object's existing quest_ids field.
	ObjectStarterExtraQuests *ObjectStarterExtraQuestsVM
	QuestRewards             *W7QuestRewardsVM
	// NPCQuests is the additive quest giver/turn-in list for NPC records.
	NPCQuests *W7NPCQuestsVM
	// NPCServices is the additive server npcflag-derived Services block for
	// NPCs carrying an annot:foreverfraddons npc.service_flags statement.
	NPCServices *NPCServicesVM
	// NPCProfessionRanks is the additive Profession training block for NPCs
	// listed as profession-rank trainers in annot:foreverfraddons
	// skill_line.rank_trainers statements.
	NPCProfessionRanks *NPCProfessionRanksVM
	// NPCVendorStock is the additive Sells block for NPCs holding union
	// vendor-stock rows (annot:foreverfraddons item_source.sold_by +
	// world:eglink observed vendor stock).
	NPCVendorStock *NPCVendorStockVM
	// NPCLoot is the additive Loot block for NPCs holding union loot-drop rows
	// (annot:foreverfraddons item_source.dropped_by + designed/recorded
	// item_source rows naming the NPC).
	NPCLoot *NPCLootVM
	// NPCTaughtSpells is the additive Spells taught block for NPCs holding
	// canonical trainer_service.trainers entries in PostgreSQL (nil otherwise).
	NPCTaughtSpells *NPCTaughtSpellsVM

	DiffVerdict   string
	ItemDiffBadge *ItemDiffBadgeVM
	DiffProvText  string
	DiffPinNote   string
	SpellExtra    *SpellClientExtra
	// RankFamily is the "All ranks vs Classic Era" comparison for ranked spells
	// (pinned client exports; nil when the spell is not a ranked family).
	RankFamily *SpellRankFamily
	// ItemTeaches is the source-backed "Teaches" block for items whose client
	// teach-spell edge survived the rules-v1.6 availability gate (nil otherwise;
	// zero-source DB2 links like item 3090 never render here).
	ItemTeaches *ItemTeachesResult
	// ItemStats is the Wave A human stat block from item_stats (nil when the
	// item has no mapped positive stats); raw provenance stays in its drawer.
	ItemStats *ItemStatsVM
	// ItemSets is the Wave A item-set membership block (empty when the item
	// belongs to no set).
	ItemSets []ItemSetVM
	// ItemSpellEffects is the lifted item spell_trigger effects block (nil
	// when the item holds no spell_trigger statements).
	ItemSpellEffects *ItemSpellEffectsVM
}

type jsonEntityLink struct {
	ID   int64  `json:"id"`
	Kind string `json:"kind"`
}

type jsonPrereq struct {
	Quest int64  `json:"quest"`
	Mode  string `json:"mode"`
}

type jsonItemReward struct {
	Item  int64 `json:"id"`
	Count int64 `json:"count"`
}

type jsonRepReward struct {
	Faction int64   `json:"faction"`
	Amount  float64 `json:"amount"`
}

func formatRepAmount(amt float64) string {
	s := strconv.FormatFloat(amt, 'f', -1, 64)
	if amt >= 0 {
		return "+" + s
	}
	return s
}

// questObjectiveFieldLinks renders typed_objectives for the Fields & provenance
// row using the same countable filter and label rules as the Quest steps
// section. Non-countable kinds (event/unidentified) and null/non-positive
// targets/counts are omitted instead of fabricating "#0 ×0" tokens.
func questObjectiveFieldLinks(objs []questStepTypedObjRaw, names map[oracle2.EntityRef]string) []LinkedEntity {
	var out []LinkedEntity
	for _, o := range objs {
		if !questKeepObjective(o) {
			continue
		}
		lkKind := ""
		switch o.Kind {
		case "item":
			lkKind = "item"
		case "kill", "talk", "npc":
			lkKind = "npc"
		case "object":
			lkKind = "object"
		}
		tid := strconv.FormatInt(*o.Target, 10)
		nm := ""
		if lkKind != "" {
			nm = names[oracle2.EntityRef{Kind: lkKind, ID: tid}]
		}
		label, prefix, href, linkName := questObjectiveParts(o.Kind, o.Count, *o.Target, nm != "", nm)
		if href != "" {
			out = append(out, LinkedEntity{Href: href, Name: linkName, Prefix: prefix})
		} else if label != "" {
			out = append(out, LinkedEntity{Name: label})
		}
	}
	return out
}

// applyQuestTypedObjectivesField replaces the Fields & provenance
// typed_objectives row with the resolved Quest steps labels (same source as
// the Quest steps section) so the row never renders raw "kind #target ×count"
// tokens. When no countable objective resolves, the row says "not recorded";
// empty/missing provenance rows are left untouched.
func applyQuestTypedObjectivesField(vm *DetailViewModel, steps *QuestStepsVM) {
	if vm == nil || steps == nil {
		return
	}
	links := make([]LinkedEntity, 0, len(steps.Objectives))
	for _, o := range steps.Objectives {
		if o.LinkHref != "" {
			links = append(links, LinkedEntity{Href: o.LinkHref, Name: o.LinkName, Prefix: o.Prefix})
		} else if o.Label != "" {
			links = append(links, LinkedEntity{Name: o.Label})
		}
	}
	for i := range vm.Fields {
		f := &vm.Fields[i]
		if f.Property != "typed_objectives" || f.Status != "present" {
			continue
		}
		if len(links) == 0 {
			f.Links = nil
			f.Text = "not recorded"
		} else {
			f.Text = ""
			f.Links = links
		}
		return
	}
}

func decodeJSONArray[T any](raw string) ([]T, bool) {
	if raw == "" || raw == "null" {
		return nil, false
	}
	var direct []T
	if err := json.Unmarshal([]byte(raw), &direct); err == nil {
		return direct, true
	}
	var inner string
	if err := json.Unmarshal([]byte(raw), &inner); err == nil {
		if err := json.Unmarshal([]byte(inner), &direct); err == nil {
			return direct, true
		}
	}
	return nil, false
}

func collectLinkedRefs(kind string, byProp map[string]oracle2.FieldRow) []oracle2.EntityRef {
	var refs []oracle2.EntityRef
	if kind == "quest" {
		for _, prop := range []string{"givers", "finishers", "starter_items"} {
			if r, ok := byProp[prop]; ok {
				if links, ok := decodeJSONArray[jsonEntityLink](r.ValueJSON); ok {
					for _, l := range links {
						refs = append(refs, oracle2.EntityRef{Kind: l.Kind, ID: strconv.FormatInt(l.ID, 10)})
					}
				}
			}
		}
		if r, ok := byProp["object_givers"]; ok {
			if parsed, ok := oracle2.ParseObjectGiversValue(r.ValueJSON); ok {
				for _, oid := range parsed.ObjectIDs {
					refs = append(refs, oracle2.EntityRef{Kind: "object", ID: strconv.FormatInt(oid, 10)})
				}
			}
		}
		for _, prop := range []string{"giver_npcs", "finisher_npcs"} {
			if r, ok := byProp[prop]; ok {
				if ids, ok := decodeJSONArray[int64](r.ValueJSON); ok {
					for _, nid := range ids {
						refs = append(refs, oracle2.EntityRef{Kind: "npc", ID: strconv.FormatInt(nid, 10)})
					}
				}
			}
		}
		if r, ok := byProp["prereq"]; ok {
			if links, ok := decodeJSONArray[jsonPrereq](r.ValueJSON); ok {
				for _, l := range links {
					refs = append(refs, oracle2.EntityRef{Kind: "quest", ID: strconv.FormatInt(l.Quest, 10)})
				}
			}
		}
		if r, ok := byProp["item_rewards"]; ok {
			if links, ok := decodeJSONArray[jsonItemReward](r.ValueJSON); ok {
				for _, l := range links {
					refs = append(refs, oracle2.EntityRef{Kind: "item", ID: strconv.FormatInt(l.Item, 10)})
				}
			}
		}
		if r, ok := byProp["typed_objectives"]; ok {
			if objs, ok := decodeJSONArray[questStepTypedObjRaw](r.ValueJSON); ok {
				for _, o := range objs {
					if o.Target == nil || *o.Target <= 0 {
						continue
					}
					tid := strconv.FormatInt(*o.Target, 10)
					switch o.Kind {
					case "item", "npc", "object":
						refs = append(refs, oracle2.EntityRef{Kind: o.Kind, ID: tid})
					case "kill", "talk":
						refs = append(refs, oracle2.EntityRef{Kind: "npc", ID: tid})
					}
				}
			}
		}
		if r, ok := byProp["reputation_rewards"]; ok {
			if arr, ok := decodeJSONArray[jsonRepReward](r.ValueJSON); ok {
				for _, rr := range arr {
					refs = append(refs, oracle2.EntityRef{Kind: "faction", ID: strconv.FormatInt(rr.Faction, 10)})
				}
			}
		}
	} else if kind == "object" {
		for _, prop := range []string{"quest_ids", "quest_links"} {
			if r, ok := byProp[prop]; ok {
				if ids, ok := decodeJSONArray[int64](r.ValueJSON); ok {
					for _, qid := range ids {
						refs = append(refs, oracle2.EntityRef{Kind: "quest", ID: strconv.FormatInt(qid, 10)})
					}
				}
			}
		}
	} else if kind == "spell" {
		if r, ok := byProp["learned_from_items"]; ok {
			if items, ok := oracle2.DecodeLearnedFromItems(r.ValueJSON); ok {
				for _, it := range items {
					refs = append(refs, oracle2.EntityRef{Kind: "item", ID: strconv.FormatInt(it.ItemID, 10)})
				}
			}
		}
	}
	if r, ok := byProp["zone"]; ok {
		if s, ok := oracle2.DecodeJSONString(r.ValueJSON); ok {
			if zid, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err == nil && zid > 0 {
				refs = append(refs, oracle2.EntityRef{Kind: "zone", ID: strconv.FormatInt(zid, 10)})
			}
		}
	}
	return refs
}

func entityHref(kind, id string) string {
	if km, ok := kindMetas[kind]; ok {
		return "/" + km.Plural + "/" + id
	}
	return "/" + kind + "s/" + id
}

var propertyLabels = map[string]string{
	"name":               "Name",
	"title":              "Title",
	"quality":            "Quality",
	"item_level":         "Item level",
	"required_level":     "Required level",
	"inventory_type":     "Slot",
	"buy_price":          "Buy price",
	"sell_price":         "Sell price",
	"icon_id":            "Icon ID",
	"level":              "Level",
	"min_level":          "Minimum level",
	"side":               "Side",
	"zone":               "Zone",
	"zone_name":          "Zone name",
	"type":               "Type",
	"classes":            "Classes",
	"races":              "Races",
	"objective_text":     "Objective",
	"description":        "Completion text",
	"typed_objectives":   "Typed objectives",
	"givers":             "Given by",
	"finishers":          "Finished by",
	"giver_npcs":         "Giver NPCs",
	"finisher_npcs":      "Finisher NPCs",
	"ffdb_giver_npcs":    "Given by — foreverfraddons NPC fill",
	"ffdb_finisher_npcs": "Finished by — foreverfraddons NPC fill",
	"starter_items":      "Starter items",
	"object_givers":      "Object starters",
	"prereq":             "Prerequisites",
	"item_rewards":       "Item rewards",
	"money":              "Money reward",
	"reputation_rewards": "Reputation rewards",
	"subname":            "Subname",
	"quest_ids":          "Linked quests",
	"quest_links":        "Quest links",
	"subtext":            "Subtext",
	"stock":              "Stock",
	"positions":          "Positions",
	"service_flags":      "Service flags",
	"learned_from_items":             "Learned from",
	"learned_from_items_unconfirmed": "Item learn links (unconfirmed)",
	"recipe_teaches":                 "Recipe teaches",
	"limited_stock":                  "Limited stock",
	"power_cost":                     "Power cost",
	"aura_description":   "Aura description",
	"distinct_items":     "Distinct items",
	"entries_count":      "Entries",
	"last_seen":          "Last seen",
}

var (
	reAuraVarToken   = regexp.MustCompile(`\$[A-Za-z]+\d*%?`)
	reSpellBraceExpr = regexp.MustCompile(`\$\{[^}]*\}`)
	reSpellDurPct    = regexp.MustCompile(`\$d%`)
	reSpellDuration  = regexp.MustCompile(`\$d\b`)
	reSpellVarPct    = regexp.MustCompile(`\$[A-Za-z]+\d*%`)
	reSpellVar       = regexp.MustCompile(`\$[A-Za-z]+\d*`)
	reSpellAngleRef  = regexp.MustCompile(`\$<[^>]*>`)
	// WoW client text color escape tags rendered as the client renders them:
	// |cAARRGGBB / |C……, |cnNAME_COLOR: / |Cn…, and the |r / |R reset.
	reClientHexColorTag   = regexp.MustCompile(`\|[cC][0-9a-fA-F]{8}`)
	reClientNamedColorTag = regexp.MustCompile(`\|[cC][nN][A-Za-z0-9_]+:`)
	reClientColorResetTag = regexp.MustCompile(`\|[rR]`)
)

// stripClientColorEscapes removes WoW client color escape tags from visible
// display text. Strings without a pipe (or with a pipe that is not a color or
// reset tag) are returned byte-identically so plain client text is never
// re-formatted. Raw client strings stay verbatim in provenance drawers because
// they render ValueJSON, not this display text.
func stripClientColorEscapes(s string) string {
	if !strings.Contains(s, "|") {
		return s
	}
	if !strings.Contains(s, "|c") && !strings.Contains(s, "|C") && !strings.Contains(s, "|r") && !strings.Contains(s, "|R") {
		return s
	}
	out := reClientNamedColorTag.ReplaceAllString(s, "")
	out = reClientHexColorTag.ReplaceAllString(out, "")
	out = reClientColorResetTag.ReplaceAllString(out, "")
	return strings.TrimSpace(out)
}

// stripSpellDisplayColorEscapes cleans the visible spell description, subtext,
// and aura text after applySpellBaseDescriptionToView re-renders it from the
// raw template (the hero lines and Fields table read vm.Fields Text, while the
// provenance drawer keeps the untouched raw ValueJSON).
func stripSpellDisplayColorEscapes(vm *DetailViewModel) {
	for i := range vm.Fields {
		switch vm.Fields[i].Property {
		case "description", "subtext", "aura_description":
			vm.Fields[i].Text = stripClientColorEscapes(vm.Fields[i].Text)
		}
	}
}

func formatAuraDisplay(s string) string {
	clean := strings.Join(render.DecodeClientText(s), " ")
	clean = strings.Join(strings.Fields(clean), " ")
	if strings.Contains(clean, "$?") || strings.Contains(clean, "${") {
		return "Client aura template with conditional expressions (variable values not computed; full template in provenance)"
	}
	out := reAuraVarToken.ReplaceAllString(clean, "[value]")
	out = strings.TrimSpace(strings.ReplaceAll(out, "[value] .", "[value]."))
	return stripClientColorEscapes(strings.Join(strings.Fields(out), " "))
}

func formatSpellDescriptionDisplay(s string) string {
	return stripClientColorEscapes(ComputeSpellBaseTokens(s, nil).Text)
}

func labelForProperty(kind, prop string) string {
	if (kind == "spell" || kind == "quest") && prop == "description" {
		return "Description"
	}
	if lbl, ok := propertyLabels[prop]; ok {
		return lbl
	}
	return prop
}

var preferredPropOrder = map[string][]string{
	"item":   {"name", "quality", "item_level", "required_level", "inventory_type", "buy_price", "sell_price", "icon_id"},
	"quest":  {"title", "level", "min_level", "side", "zone", "zone_name", "type", "classes", "races", "objective_text", "description", "typed_objectives", "givers", "finishers", "giver_npcs", "finisher_npcs", "starter_items", "object_givers", "prereq", "item_rewards", "money", "reputation_rewards"},
	"npc":    {"name", "subname", "level", "zone"},
	"object": {"name", "type", "zone", "quest_ids", "quest_links"},
	"spell":  {"name", "description", "icon_id", "power_cost", "subtext", "aura_description"},
}

var coreMissingProps = map[string]map[string]bool{
	"item":   {"name": true, "quality": true, "item_level": true, "required_level": true, "inventory_type": true, "buy_price": true, "sell_price": true},
	"quest":  {"title": true, "level": true, "zone": true, "objective_text": true, "givers": true, "finishers": true},
	"npc":    {"name": true, "subname": true, "level": true, "zone": true},
	"object": {"name": true, "zone": true},
}

// recordVersionLabels returns the labelled build pieces used by both the record
// hero version chip and the meta/og description suffix. layerBuild is the
// build of the provenance layer that supplies the record's leading fields (not
// the site build); siteBuild is the statement-layer build shown in Details.
func recordVersionLabels(layerBuild, siteBuild string) []string {
	layerBuild = strings.TrimSpace(layerBuild)
	siteBuild = strings.TrimSpace(siteBuild)
	switch {
	case layerBuild != "":
		return []string{"Build " + layerBuild}
	case siteBuild != "":
		return []string{"Build " + siteBuild}
	}
	return nil
}

// versionSiteBuild prefers the PageMeta site build (Details drawer) and falls
// back to the view model's SiteBuild for direct template renders.
func versionSiteBuild(metaBuild, vmSiteBuild string) string {
	if strings.TrimSpace(metaBuild) != "" {
		return metaBuild
	}
	return vmSiteBuild
}

func buildDetailViewModel(kind, id string, fieldRows []oracle2.FieldRow, stmts []oracle2.StatementRow, names map[oracle2.EntityRef]string) DetailViewModel {
	km := kindMetas[kind]
	byProp := make(map[string]oracle2.FieldRow, len(fieldRows))
	var targetBuild string
	for _, r := range fieldRows {
		byProp[r.Property] = r
		if targetBuild == "" && r.TargetBuild != "" {
			targetBuild = r.TargetBuild
		}
	}
	stmtsByProp := make(map[string][]oracle2.StatementRow)
	for _, st := range stmts {
		stmtsByProp[st.Property] = append(stmtsByProp[st.Property], st)
	}

	vm := DetailViewModel{
		Meta:        km,
		ID:          id,
		TargetBuild: targetBuild,
	}

	getStr := func(prop string) (string, string, bool) {
		r, ok := byProp[prop]
		if !ok {
			return "", "missing", false
		}
		s, ok := oracle2.DecodeJSONString(r.ValueJSON)
		if !ok {
			return "", "missing", true
		}
		if s == "" {
			return "", "empty", true
		}
		return s, "present", true
	}

	getInt := func(prop string) (int, bool) {
		s, status, _ := getStr(prop)
		if status != "present" {
			return 0, false
		}
		v, err := strconv.Atoi(s)
		if err != nil {
			return 0, false
		}
		return v, true
	}

	// Populate hero metadata per kind
	switch kind {
	case "item":
		name, nameStatus, _ := getStr("name")
		vm.Name = name
		vm.NameStatus = nameStatus
		if q, ok := getInt("quality"); ok {
			vm.Quality = &q
		}
		if il, ok := getInt("item_level"); ok {
			vm.ItemLevel = strconv.Itoa(il)
		}
		if rl, ok := getInt("required_level"); ok && rl > 0 {
			vm.ReqLevel = strconv.Itoa(rl)
		}
		if sl, ok := getInt("inventory_type"); ok {
			vm.TypeLine = render.DecodeInventoryType(sl)
		} else {
			vm.TypeLine = "Item"
		}
		if ic, ok := getInt("icon_id"); ok && ic > 0 {
			vm.IconID = int64(ic)
		}
	case "quest":
		title, titleStatus, _ := getStr("title")
		vm.Name = title
		vm.NameStatus = titleStatus
		lvl, hasLvl := getInt("level")
		zoneName, zoneNameStatus, _ := getStr("zone_name")
		var summaryBits []string
		if hasLvl {
			summaryBits = append(summaryBits, fmt.Sprintf("Level %d quest", lvl))
		} else {
			summaryBits = append(summaryBits, "Quest")
		}
		if zoneNameStatus == "present" {
			summaryBits = append(summaryBits, "in "+zoneName)
		}
		vm.SummaryLine = strings.Join(summaryBits, " ") + "."
	case "npc":
		name, nameStatus, _ := getStr("name")
		vm.Name = name
		vm.NameStatus = nameStatus
		subj := name
		if subj == "" {
			subj = "This NPC"
		}
		if lvl, ok := getInt("level"); ok {
			vm.SummaryLine = fmt.Sprintf("%s is a level %d NPC.", subj, lvl)
		} else {
			vm.SummaryLine = fmt.Sprintf("%s is an NPC.", subj)
		}
	case "object":
		name, nameStatus, _ := getStr("name")
		vm.Name = name
		vm.NameStatus = nameStatus
		subj := name
		if subj == "" {
			subj = "This object"
		}
		vm.SummaryLine = fmt.Sprintf("%s is an object.", subj)
	case "spell":
		name, nameStatus, _ := getStr("name")
		vm.Name = name
		vm.NameStatus = nameStatus
		if ic, ok := getInt("icon_id"); ok && ic > 0 {
			vm.IconID = int64(ic)
		}
		subj := name
		if subj == "" {
			subj = "This spell"
		}
		vm.SummaryLine = fmt.Sprintf("%s is a spell.", subj)
	case "vendor":
		name, nameStatus, _ := getStr("name")
		vm.Name = name
		vm.NameStatus = nameStatus
	}

	makeField := func(prop, label, text, status string, clientText bool, links []LinkedEntity) DetailField {
		r, hasProv := byProp[prop]
		return DetailField{
			Property:   prop,
			Label:      label,
			Status:     status,
			Text:       text,
			ClientText: clientText,
			Links:      links,
			HasProv:    hasProv,
			ProvRow:    r,
			Statements: stmtsByProp[prop],
		}
	}

	formatRow := func(r oracle2.FieldRow) DetailField {
		prop := r.Property
		lbl := labelForProperty(kind, prop)
		s, status, _ := getStr(prop)
		if status != "present" {
			return makeField(prop, lbl, "", status, false, nil)
		}

		switch prop {
		case "aura_description":
			return makeField(prop, lbl, formatAuraDisplay(s), "present", true, nil)
		case "objective_text", "description":
			if kind == "spell" && prop == "description" {
				return makeField(prop, lbl, formatSpellDescriptionDisplay(s), "present", true, nil)
			}
			return makeField(prop, lbl, s, "present", true, nil)
		case "quality":
			if q, err := strconv.Atoi(s); err == nil {
				return makeField(prop, lbl, fmt.Sprintf("%s (%d)", render.DecodeQuality(q), q), "present", false, nil)
			}
		case "inventory_type":
			if sl, err := strconv.Atoi(s); err == nil {
				return makeField(prop, lbl, fmt.Sprintf("%s (%d)", render.DecodeInventoryType(sl), sl), "present", false, nil)
			}
		case "required_level":
			if rl, err := strconv.Atoi(s); err == nil {
				txt := strconv.Itoa(rl)
				if rl == 0 {
					txt = "0 (no minimum level)"
				}
				return makeField(prop, lbl, txt, "present", false, nil)
			}
		case "buy_price", "sell_price", "money":
			if m, err := strconv.ParseInt(s, 10, 64); err == nil {
				return makeField(prop, lbl, render.FormatMoney(m), "present", false, nil)
			}
		case "side":
			if sd, err := strconv.Atoi(s); err == nil {
				if sideLbl, known := render.DecodeQuestSide(sd); known {
					return makeField(prop, lbl, sideLbl, "present", false, nil)
				}
			}
		case "type":
			if kind == "quest" {
				if tid, err := strconv.Atoi(s); err == nil {
					if typeLbl, known := render.DecodeQuestType(tid); known {
						return makeField(prop, lbl, fmt.Sprintf("%s (%d)", typeLbl, tid), "present", false, nil)
					}
					return makeField(prop, lbl, fmt.Sprintf("Type %d (label not recorded)", tid), "present", false, nil)
				}
			}
		case "allowable_class":
			if kind == "item" {
				if text, ok := formatItemAllowableClass(s); ok {
					return makeField(prop, itemAllowableCleanLabel, itemAllowableCleanText(text), "present", false, nil)
				}
			}
		case "cast_time_ms":
			if kind == "spell" {
				if lbl, txt, ok := formatSpellBaseFact(prop, s); ok {
					return makeField(prop, lbl, txt, "present", false, nil)
				}
			}
		case "duration_ms":
			if kind == "spell" {
				if lbl, txt, ok := formatSpellBaseFact(prop, s); ok {
					return makeField(prop, lbl, txt, "present", false, nil)
				}
			}
		case "cooldown_ms":
			if kind == "spell" {
				if lbl, txt, ok := formatSpellBaseFact(prop, s); ok {
					return makeField(prop, lbl, txt, "present", false, nil)
				}
			}
		case "gcd_ms":
			if kind == "spell" {
				if lbl, txt, ok := formatSpellBaseFact(prop, s); ok {
					return makeField(prop, lbl, txt, "present", false, nil)
				}
			}
		case "range_min_yards":
			if kind == "spell" {
				if lbl, txt, ok := formatSpellBaseFact(prop, s); ok {
					return makeField(prop, lbl, txt, "present", false, nil)
				}
			}
		case "range_max_yards":
			if kind == "spell" {
				if lbl, txt, ok := formatSpellBaseFact(prop, s); ok {
					return makeField(prop, lbl, txt, "present", false, nil)
				}
			}
		case "classes":
			if text, show := render.FormatClassMaskDisplay(s); show {
				return makeField(prop, lbl, text, "present", false, nil)
			}
			return makeField(prop, lbl, "", "empty", false, nil)
		case "races":
			if text, show := render.FormatRaceMaskDisplay(s); show {
				return makeField(prop, lbl, text, "present", false, nil)
			}
			return makeField(prop, lbl, "", "empty", false, nil)
		case "level":
			if kind == "npc" {
				if text, ok := render.FormatNPCLevelDisplay(r.ValueJSON); ok {
					return makeField(prop, lbl, text, "present", false, nil)
				}
			}
		case "zone":
			if zid, err := strconv.Atoi(s); err == nil {
				if zid > 0 {
					zi := strconv.Itoa(zid)
					zName := names[oracle2.EntityRef{Kind: "zone", ID: zi}]
					if zName == "" {
						if zn, znStatus, _ := getStr("zone_name"); znStatus == "present" {
							zName = zn
						}
					}
					if zName != "" {
						return makeField(prop, lbl, "", "present", false, []LinkedEntity{{Href: "/zones/" + zi, Name: zName}})
					}
				}
				zText := fmt.Sprintf("Zone %d", zid)
				if zn, znStatus, _ := getStr("zone_name"); znStatus == "present" {
					if zid > 0 {
						zText = fmt.Sprintf("%s (ID %d)", zn, zid)
					} else {
						zText = zn
					}
				}
				return makeField(prop, lbl, zText, "present", false, nil)
			}
		case "givers", "finishers", "starter_items":
			if arr, ok := decodeJSONArray[jsonEntityLink](r.ValueJSON); ok {
				if len(arr) == 0 {
					return makeField(prop, lbl, "", "empty", false, nil)
				}
				var links []LinkedEntity
				for _, el := range arr {
					eid := strconv.FormatInt(el.ID, 10)
					nm := names[oracle2.EntityRef{Kind: el.Kind, ID: eid}]
					if strings.TrimSpace(nm) == "" {
						nm = recordKindFallbackLabel(el.Kind, kindMetas[el.Kind], eid)
					}
					links = append(links, LinkedEntity{
						Href: entityHref(el.Kind, eid),
						Name: nm,
					})
				}
				return makeField(prop, lbl, "", "present", false, links)
			}
		case "object_givers":
			if kind == "quest" {
				if parsed, ok := oracle2.ParseObjectGiversValue(r.ValueJSON); ok {
					ids := append([]int64(nil), parsed.ObjectIDs...)
					sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
					links := make([]LinkedEntity, 0, len(ids))
					for _, oid := range ids {
						os := strconv.FormatInt(oid, 10)
						nm := names[oracle2.EntityRef{Kind: "object", ID: os}]
						if nm == "" {
							nm = "Object " + os
						}
						links = append(links, LinkedEntity{
							Href: "/objects/" + os,
							Name: nm,
						})
					}
					return makeField(prop, lbl, "", "present", false, links)
				}
			}
		case "giver_npcs", "finisher_npcs":
			if ids, ok := decodeJSONArray[int64](r.ValueJSON); ok {
				if len(ids) == 0 {
					return makeField(prop, lbl, "", "empty", false, nil)
				}
				var links []LinkedEntity
				for _, nid := range ids {
					ns := strconv.FormatInt(nid, 10)
					nm := names[oracle2.EntityRef{Kind: "npc", ID: ns}]
					if nm == "" {
						nm = "NPC " + ns
					}
					links = append(links, LinkedEntity{
						Href: entityHref("npc", ns),
						Name: nm,
					})
				}
				return makeField(prop, lbl, "", "present", false, links)
			}
		case "ffdb_giver_npcs", "ffdb_finisher_npcs":
			if kind == "quest" {
				if parsed, ok := oracle2.ParseQuestNPCFillValue(r.ValueJSON); ok && parsed != nil && len(parsed.NPCIDs) > 0 {
					links := make([]LinkedEntity, 0, len(parsed.NPCIDs))
					for _, nid := range parsed.NPCIDs {
						ns := strconv.FormatInt(nid, 10)
						nm := names[oracle2.EntityRef{Kind: "npc", ID: ns}]
						if nm == "" {
							nm = "NPC " + ns
						}
						links = append(links, LinkedEntity{
							Href: entityHref("npc", ns),
							Name: nm,
						})
					}
					return makeField(prop, lbl, "", "present", false, links)
				}
			}
		case "prereq":
			if arr, ok := decodeJSONArray[jsonPrereq](r.ValueJSON); ok {
				if len(arr) == 0 {
					return makeField(prop, lbl, "", "empty", false, nil)
				}
				var links []LinkedEntity
				for _, pr := range arr {
					qid := strconv.FormatInt(pr.Quest, 10)
					nm := names[oracle2.EntityRef{Kind: "quest", ID: qid}]
					if nm == "" {
						nm = "Quest " + qid
					}
					links = append(links, LinkedEntity{
						Href: entityHref("quest", qid),
						Name: nm,
					})
				}
				return makeField(prop, lbl, "", "present", false, links)
			}
		case "item_rewards":
			if arr, ok := decodeJSONArray[jsonItemReward](r.ValueJSON); ok {
				if len(arr) == 0 {
					return makeField(prop, lbl, "", "empty", false, nil)
				}
				var links []LinkedEntity
				for _, ir := range arr {
					iid := strconv.FormatInt(ir.Item, 10)
					nm := names[oracle2.EntityRef{Kind: "item", ID: iid}]
					if nm == "" {
						nm = "Item " + iid
					}
					sfx := ""
					if ir.Count > 1 {
						sfx = fmt.Sprintf("×%d", ir.Count)
					}
					links = append(links, LinkedEntity{
						Href:   entityHref("item", iid),
						Name:   nm,
						Suffix: sfx,
					})
				}
				return makeField(prop, lbl, "", "present", false, links)
			}
		case "quest_ids", "quest_links":
			if ids, ok := decodeJSONArray[int64](r.ValueJSON); ok {
				if len(ids) == 0 {
					return makeField(prop, lbl, "", "empty", false, nil)
				}
				var links []LinkedEntity
				for _, qid := range ids {
					qs := strconv.FormatInt(qid, 10)
					nm := names[oracle2.EntityRef{Kind: "quest", ID: qs}]
					if nm == "" {
						nm = "Quest " + qs
					}
					links = append(links, LinkedEntity{
						Href: entityHref("quest", qs),
						Name: nm,
					})
				}
				return makeField(prop, lbl, "", "present", false, links)
			}
		case "typed_objectives":
			if objs, ok := decodeJSONArray[questStepTypedObjRaw](r.ValueJSON); ok {
				if len(objs) == 0 {
					return makeField(prop, lbl, "", "empty", false, nil)
				}
				if links := questObjectiveFieldLinks(objs, names); len(links) > 0 {
					return makeField(prop, lbl, "", "present", false, links)
				}
				return makeField(prop, lbl, "not recorded", "present", false, nil)
			}
		case "reputation_rewards":
			if arr, ok := decodeJSONArray[jsonRepReward](r.ValueJSON); ok {
				if len(arr) == 0 {
					return makeField(prop, lbl, "", "empty", false, nil)
				}
				links := make([]LinkedEntity, 0, len(arr))
				for _, rr := range arr {
					fid := strconv.FormatInt(rr.Faction, 10)
					nm := names[oracle2.EntityRef{Kind: "faction", ID: fid}]
					if nm == "" {
						nm = "Faction " + fid
					}
					links = append(links, LinkedEntity{
						Href:   "/factions/" + fid,
						Name:   nm,
						Suffix: formatRepAmount(rr.Amount),
					})
				}
				return makeField(prop, lbl, "", "present", false, links)
			}
		case "service_flags":
			if kind == "npc" {
				if svc, ok := oracle2.ParseNPCServicesValue(r.ValueJSON); ok {
					labels := make([]string, 0, len(svc.Services))
					for _, code := range svc.Services {
						labels = append(labels, oracle2.NPCServiceLabel(code))
					}
					return makeField(prop, lbl, strings.Join(labels, ", ")+" — server-derived npcflag flags, not player-observed", "present", false, nil)
				}
			}
		case "stock":
			if kind == "vendor" {
				if arr, ok := decodeJSONArray[json.RawMessage](r.ValueJSON); ok {
					return makeField(prop, lbl, fmt.Sprintf("%d items (Stock table below)", len(arr)), "present", false, nil)
				}
			}
		case "positions":
			if kind == "vendor" {
				if arr, ok := decodeJSONArray[json.RawMessage](r.ValueJSON); ok {
					return makeField(prop, lbl, fmt.Sprintf("%d positions (listed below)", len(arr)), "present", false, nil)
				}
			}
		case "learned_from_items":
			if kind == "spell" {
				if arr, ok := oracle2.DecodeLearnedFromItems(r.ValueJSON); ok {
					if len(arr) == 0 {
						return makeField(prop, lbl, "", "empty", false, nil)
					}
					links := make([]LinkedEntity, 0, len(arr))
					for _, it := range arr {
						iid := strconv.FormatInt(it.ItemID, 10)
						nm := names[oracle2.EntityRef{Kind: "item", ID: iid}]
						if nm == "" {
							nm = "Item " + iid
						}
						sfx := ""
						if it.RequiredLevel > 0 {
							sfx = fmt.Sprintf("required level %d", it.RequiredLevel)
						}
						links = append(links, LinkedEntity{
							Href:   entityHref("item", iid),
							Name:   nm,
							Suffix: sfx,
						})
					}
					return makeField(prop, lbl, "", "present", false, links)
				}
			}
		}

		return makeField(prop, lbl, s, "present", false, nil)
	}

	vm.Fields = append(vm.Fields, DetailField{
		Property: "id",
		Label:    "ID",
		Status:   "present",
		Text:     id,
	})

	// Unrestricted class/race masks omit the visible row entirely (other "empty"
	// properties keep their explicit empty — present, no text placeholder).
	appendRow := func(r oracle2.FieldRow) {
		f := formatRow(r)
		if (f.Property == "classes" || f.Property == "races") && f.Status == "empty" {
			return
		}
		vm.Fields = append(vm.Fields, f)
	}

	rendered := make(map[string]bool, len(fieldRows))
	for _, prop := range preferredPropOrder[kind] {
		if r, ok := byProp[prop]; ok {
			appendRow(r)
			rendered[prop] = true
		} else if coreMissingProps[kind][prop] {
			vm.Fields = append(vm.Fields, makeField(prop, labelForProperty(kind, prop), "", "missing", false, nil))
			rendered[prop] = true
		}
	}

	// Generic loop: emit every remaining v_field_provenance row (never drop a view row)
	for _, r := range fieldRows {
		if rendered[r.Property] {
			continue
		}
		appendRow(r)
		rendered[r.Property] = true
	}

	return vm
}

func handleDetail(kind string) http.HandlerFunc {
	km := kindMetas[kind]
	return func(w http.ResponseWriter, r *http.Request) {
		rawID := strings.TrimSpace(chi.URLParam(r, "id"))
		if rawID == "" {
			http.Error(w, fmt.Sprintf("Invalid %s ID.", kind), http.StatusBadRequest)
			return
		}
		if idVal, err := strconv.ParseInt(rawID, 10, 64); err != nil || idVal < 0 {
			http.Error(w, fmt.Sprintf("Invalid %s ID.", kind), http.StatusBadRequest)
			return
		}

		var (
			meta           oracle2.BuildMeta
			exists         bool
			fieldRows      []oracle2.FieldRow
			stmts          []oracle2.StatementRow
			names          map[oracle2.EntityRef]string
			err            error
			stmtSrc        StatementQuerier
			resolveNamesFn func(context.Context, []oracle2.EntityRef) (map[oracle2.EntityRef]string, error)
		)

		if q, ok := getQuerier(r.Context()); ok {
			resolveNamesFn = q.ResolveEntityNames
			if sq, ok := q.(StatementQuerier); ok {
				stmtSrc = sq
			}
			meta, err = q.QueryBuildMeta(r.Context())
			if err == nil {
				exists, err = q.QueryEntityExists(r.Context(), kind, rawID)
			}
			if err == nil && exists {
				fieldRows, err = q.QueryFieldProvenance(r.Context(), kind, rawID)
				if err == nil && exists {
					fieldRows = mergeQuestNPCFillFieldRows(kind, fieldRows)
				}
			}
			if err == nil && exists {
				stmts, err = q.QueryEntityStatements(r.Context(), kind, rawID)
			}
			if err == nil && exists {
				byProp := make(map[string]oracle2.FieldRow, len(fieldRows))
				for _, fr := range fieldRows {
					byProp[fr.Property] = fr
				}
				refs := collectLinkedRefs(kind, byProp)
				names, err = q.ResolveEntityNames(r.Context(), refs)
			}
		} else {
			pool := platform.PoolFromContext(r.Context())
			if pool == nil {
				http.Error(w, "database pool not configured", http.StatusServiceUnavailable)
				return
			}
			stmtSrc = pgStatementQuerier{pool: pool}
			resolveNamesFn = func(c context.Context, refs []oracle2.EntityRef) (map[oracle2.EntityRef]string, error) {
				return oracle2.ResolveEntityNames(c, pool, refs)
			}
			meta, err = oracle2.QueryBuildMeta(r.Context(), pool)
			if err == nil {
				exists, err = oracle2.QueryEntityExists(r.Context(), pool, kind, rawID)
			}
			if err == nil && exists {
				fieldRows, err = oracle2.QueryFieldProvenance(r.Context(), pool, kind, rawID)
				if err == nil && exists {
					fieldRows = mergeQuestNPCFillFieldRows(kind, fieldRows)
				}
			}
			if err == nil && exists {
				stmts, err = oracle2.QueryEntityStatements(r.Context(), pool, kind, rawID)
			}
			if err == nil && exists {
				byProp := make(map[string]oracle2.FieldRow, len(fieldRows))
				for _, fr := range fieldRows {
					byProp[fr.Property] = fr
				}
				refs := collectLinkedRefs(kind, byProp)
				names, err = oracle2.ResolveEntityNames(r.Context(), pool, refs)
			}
		}

		if err != nil {
			http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
			return
		}

		if !exists && len(fieldRows) == 0 {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusNotFound)
			pageMeta := render.PageMeta{
				Title:          fmt.Sprintf("%s %s not available", kind, rawID),
				Build:          meta.TargetBuild,
				StatementCount: meta.StatementCount,
			}
			_ = NotFoundPage(pageMeta, km, rawID).Render(r.Context(), w)
			return
		}

		// Merge non-canonical Ledger assertions only into drawer statements;
		// fieldRows and canonical stmts (hero values, non-drawer sections) stay intact.
		drawerStmts := stmts
		if exists {
			var ledgerRows []oracle2.StatementRow
			var ledgerErr error
			if q, ok := getQuerier(r.Context()); ok {
				if lq, ok := q.(LedgerStatementQuerier); ok {
					ledgerRows, ledgerErr = lq.QueryLedgerStatements(r.Context(), kind, rawID)
				}
			} else if pool := platform.PoolFromContext(r.Context()); pool != nil {
				ledgerRows, ledgerErr = oracle2.QueryLedgerStatements(r.Context(), pool, kind, rawID)
			}
			if ledgerErr == nil && len(ledgerRows) > 0 {
				drawerStmts = mergeLedgerStatements(stmts, ledgerRows)
			}
		}

		vm := buildDetailViewModel(kind, rawID, fieldRows, drawerStmts, names)
		vm.SiteBuild = meta.TargetBuild
		if kind == "spell" {
			applySpellBaseDescriptionToView(r.Context(), &vm, rawID)
			stripSpellDisplayColorEscapes(&vm)
			vm.RankFamily = LookupSpellRankFamilyForDetail(r.Context(), rawID)
			spEx := LookupSpellClientExtra(r.Context(), rawID)
			if spEx.Available {
				vm.SpellExtra = &spEx
				if lv := spEx.Levels; lv != nil {
					vm.Fields = append(vm.Fields, DetailField{
						Property: "client_learn_level",
						Label:    "Learn level",
						Status:   "present",
						Text:     strconv.Itoa(lv.SpellLevel),
					})
				}
				if cl := spEx.Class; cl != nil {
					vm.Fields = append(vm.Fields, DetailField{
						Property: "client_class",
						Label:    "Class",
						Status:   "present",
						Text:     SpellClassSetDisplay(cl.ClassSet),
					})
				}
			}
		}
		if err := attachDetailExtras(r.Context(), &vm, fieldRows, names, meta.TargetBuild, stmtSrc, resolveNamesFn); err != nil {
			http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
			return
		}
		if kind == "item" {
			vm.ItemTeaches = ItemTeachesForDetail(r.Context(), rawID, stmtSrc)
			var waveQ Querier
			if v, ok := getQuerier(r.Context()); ok {
				waveQ = v
			}
			attachItemWaveA(r.Context(), &vm, platform.PoolFromContext(r.Context()), waveQ, resolveNamesFn)
			attachItemSpellEffects(r.Context(), &vm, stmtSrc)
			if vm.ItemSources != nil {
				vm.ItemSources.GapNote = itemDataGapNote(vm)
			}
		}
		if kind == "npc" {
			attachNpcRareDisplay(r.Context(), &vm, rawID, stmts, stmtSrc, meta.TargetBuild)
			attachNPCServicesDisplay(&vm, rawID, stmts)
			attachNPCProfessionRanksDisplay(r.Context(), &vm, rawID, stmtSrc)
			attachNPCVendorStockDisplay(r.Context(), &vm, rawID, stmtSrc)
			attachNPCLootDisplay(r.Context(), &vm, rawID, stmtSrc)
			attachNPCInteriorDisplay(r.Context(), &vm, stmtSrc)
			attachNPCTaughtSpellsDisplay(r.Context(), &vm, rawID, stmtSrc)
		}
		if kind == "quest" {
			byProp := make(map[string]oracle2.FieldRow, len(fieldRows))
			for _, fr := range fieldRows {
				byProp[fr.Property] = fr
			}
			if cf, ok := QuestClassDetailField(fieldRows); ok {
				insertAt := len(vm.Fields)
				for i, f := range vm.Fields {
					if f.Property == "side" || f.Property == "level" {
						insertAt = i + 1
					}
				}
				vm.Fields = append(vm.Fields, DetailField{})
				copy(vm.Fields[insertAt+1:], vm.Fields[insertAt:])
				vm.Fields[insertAt] = cf
			}
			vm.QuestSteps, vm.QuestChain = buildQuestStepsAndChain(r.Context(), rawID, byProp, names, stmtSrc)
			applyQuestTypedObjectivesField(&vm, vm.QuestSteps)
		}
		if kind == "quest" || kind == "npc" {
			pool := platform.PoolFromContext(r.Context())
			switch kind {
			case "quest":
				byPropW7 := make(map[string]oracle2.FieldRow, len(fieldRows))
				for _, fr := range fieldRows {
					byPropW7[fr.Property] = fr
				}
				lr, lm := fetchLedgerQuestRewards(r.Context(), stmtSrc, rawID)
				byPropMerged := oracle2.MergeLedgerQuestRewardsByProp(byPropW7, lr, lm)
				vm.QuestRewards = w7BuildQuestRewardsVM(r.Context(), byPropMerged, pool)
			case "npc":
				if npcVM, err := w7FetchNPCQuestVM(r.Context(), pool, rawID); err == nil {
					vm.NPCQuests = npcVM
				}
			}
		}
		vm.Model = models.LookupRecord(kind, rawID)
		if kind == "item" || kind == "spell" || kind == "quest" {
			dr := LookupKindDiffsForDetail(r.Context(), kind, meta.TargetBuild, "", []string{rawID})
			if dr.Status == ItemDiffStatusOK {
				v := dr.VerdictFor(rawID)
				vm.DiffVerdict = v.Verdict
				b := BuildItemBadge(v, dr.Pair, dr.Cross)
				vm.ItemDiffBadge = &b
				vm.DiffProvText = b.ProvText
			} else if dr.Status == ItemDiffStatusPinMismatch {
				vm.DiffPinNote = dr.PinNote
			}
		}
		title := vm.Name
		if title == "" {
			title = fmt.Sprintf("%s #%s", km.Upper, rawID)
		} else if kind == "vendor" {
			title = vm.Name + " — Vendor"
		}
		pageMeta := render.PageMeta{
			Title:          title,
			Description:    recordMetaDescription(vm),
			Build:          meta.TargetBuild,
			StatementCount: meta.StatementCount,
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := DetailPage(pageMeta, vm).Render(r.Context(), w); err != nil {
			http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
		}
	}
}

func recordDisplayName(name string) string {
	if name == "" {
		return "(name not available)"
	}
	return name
}

// recordKindFallbackLabel renders a clean human singular label for unnamed
// records (e.g. "Object #524050", "NPC #89") — never all-caps "OBJECT #".
func recordKindFallbackLabel(kind string, km kindMeta, id string) string {
	label := ""
	switch kind {
	case "npc":
		label = "NPC"
	case "item", "spell", "quest", "object", "vendor", "mount", "holiday":
		label = strings.ToUpper(kind[:1]) + kind[1:]
	default:
		if km.Label != "" {
			label = strings.TrimSuffix(km.Label, "s")
		} else if kind != "" {
			label = strings.ToUpper(kind[:1]) + kind[1:]
		}
	}
	if label == "" {
		label = "Record"
	}
	return fmt.Sprintf("%s #%s", label, id)
}

// recordLinkDisplayName supplies a non-blank link label only when name is blank;
// non-blank link names are returned byte-for-byte unchanged ([Name] format).
func recordLinkDisplayName(href, name string) string {
	if strings.TrimSpace(name) != "" {
		return name
	}
	prefixes := []struct{ prefix, kind string }{
		{"/items/", "item"}, {"/spells/", "spell"}, {"/quests/", "quest"},
		{"/npcs/", "npc"}, {"/objects/", "object"}, {"/vendors/", "vendor"},
	}
	for _, p := range prefixes {
		if rest, ok := strings.CutPrefix(href, p.prefix); ok && rest != "" && !strings.Contains(rest, "/") {
			return recordKindFallbackLabel(p.kind, kindMetas[p.kind], rest)
		}
	}
	return recordDisplayName(name)
}

func dataNotthottForHref(href string) string {
	prefixes := []struct {
		prefix string
		kind   string
	}{
		{"/items/", "item:"},
		{"/spells/", "spell:"},
		{"/quests/", "quest:"},
		{"/npcs/", "npc:"},
		{"/objects/", "object:"},
	}
	for _, p := range prefixes {
		if id, ok := strings.CutPrefix(href, p.prefix); ok && len(id) > 0 {
			for i := 0; i < len(id); i++ {
				if id[i] < '0' || id[i] > '9' {
					return ""
				}
			}
			return p.kind + id
		}
	}
	return ""
}
