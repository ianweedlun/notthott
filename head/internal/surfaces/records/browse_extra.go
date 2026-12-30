package records

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Extra browse filters for /items and /spells. All predicates are backed by
// held statements on public.v_field_provenance (measured read-only at base):
//   - /items: class (item_detail.class_id), subclass (item_detail.subclass_id),
//     required_level_min / required_level_max (item.required_level).
//   - /spells: power (primary resource token of spell.power_cost) and rank
//     (spell.subtext "Rank N"). School and player class are NOT held on spell
//     statements and are deliberately NOT offered.

type extraBrowseParams struct {
	Class    string
	Subclass string
	ReqMin   *int
	ReqMax   *int
	Power    string
	Rank     string
	// ShowAll is the curated-default opt-out (?all=1) for spell/object browse:
	// it selects the raw unfiltered listing and is preserved on pagination
	// links. It is not a filter predicate (active() ignores it).
	ShowAll bool
}

func (e extraBrowseParams) active() bool {
	return e.Class != "" || e.Subclass != "" || e.ReqMin != nil || e.ReqMax != nil || e.Power != "" || e.Rank != ""
}

type extraBrowseOptions struct {
	Classes    []int
	Subclasses []int
	Ranks      []int
}

var spellPowerValues = []string{"Mana", "Energy", "Rage", "Focus", "Health"}

func parseNonNegStringParam(q url.Values, name string) (string, error) {
	raw := strings.TrimSpace(q.Get(name))
	if raw == "" {
		return "", nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 0 {
		return "", fmt.Errorf("invalid %s %q", name, raw)
	}
	return strconv.Itoa(v), nil
}

func parseExtraBrowse(kind string, r *http.Request) (extraBrowseParams, error) {
	q := r.URL.Query()
	var ex extraBrowseParams
	var err error
	switch kind {
	case "item":
		if ex.Class, err = parseNonNegStringParam(q, "class"); err != nil {
			return ex, err
		}
		if ex.Subclass, err = parseNonNegStringParam(q, "subclass"); err != nil {
			return ex, err
		}
		parseLvl := func(name string) (*int, error) {
			raw := strings.TrimSpace(q.Get(name))
			if raw == "" {
				return nil, nil
			}
			v, err := strconv.Atoi(raw)
			if err != nil || v < 0 {
				return nil, fmt.Errorf("invalid %s %q", name, raw)
			}
			return &v, nil
		}
		if ex.ReqMin, err = parseLvl("required_level_min"); err != nil {
			return ex, err
		}
		if ex.ReqMax, err = parseLvl("required_level_max"); err != nil {
			return ex, err
		}
	case "spell":
		ex.Power = strings.TrimSpace(q.Get("power"))
		if ex.Power != "" {
			ok := false
			for _, p := range spellPowerValues {
				if p == ex.Power {
					ok = true
					break
				}
			}
			if !ok {
				return ex, fmt.Errorf("invalid power %q", ex.Power)
			}
		}
		if ex.Rank, err = parseNonNegStringParam(q, "rank"); err != nil {
			return ex, err
		}
	}
	return ex, nil
}

func appendExtraControls(kind string, controls []FilterControl, eo extraBrowseOptions, ex extraBrowseParams, optsNotes []string) ([]FilterControl, []string) {
	switch kind {
	case "item":
		if len(eo.Classes) > 0 {
			var sel []oracle2.SelectOption
			for _, c := range eo.Classes {
				sel = append(sel, oracle2.SelectOption{Value: strconv.Itoa(c), Label: render.DecodeItemClass(c)})
			}
			controls = append(controls, FilterControl{Param: "class", Label: "Item class", Type: "select", Value: ex.Class, Options: sel})
		}
		if len(eo.Subclasses) > 0 {
			var sel []oracle2.SelectOption
			for _, s := range eo.Subclasses {
				sel = append(sel, oracle2.SelectOption{Value: strconv.Itoa(s), Label: "Subclass " + strconv.Itoa(s)})
			}
			controls = append(controls, FilterControl{Param: "subclass", Label: "Item subclass", Type: "select", Value: ex.Subclass, Options: sel})
		}
		minVal, maxVal := "", ""
		if ex.ReqMin != nil {
			minVal = strconv.Itoa(*ex.ReqMin)
		}
		if ex.ReqMax != nil {
			maxVal = strconv.Itoa(*ex.ReqMax)
		}
		controls = append(controls,
			FilterControl{Param: "required_level_min", Label: "Required level at least", Type: "number", Value: minVal},
			FilterControl{Param: "required_level_max", Label: "Required level at most", Type: "number", Value: maxVal},
		)
		optsNotes = append(optsNotes, "Item class and subclass filters match items with held item_detail statements; items without item_detail rows do not match those filters.")
	case "spell":
		var sel []oracle2.SelectOption
		for _, p := range spellPowerValues {
			sel = append(sel, oracle2.SelectOption{Value: p, Label: p})
		}
		controls = append(controls, FilterControl{Param: "power", Label: "Primary cost", Type: "select", Value: ex.Power, Options: sel})
		if len(eo.Ranks) > 0 {
			var rsel []oracle2.SelectOption
			for _, r := range eo.Ranks {
				rsel = append(rsel, oracle2.SelectOption{Value: strconv.Itoa(r), Label: "Rank " + strconv.Itoa(r)})
			}
			controls = append(controls, FilterControl{Param: "rank", Label: "Rank", Type: "select", Value: ex.Rank, Options: rsel})
		}
	}
	return controls, optsNotes
}

func queryExtraBrowseOptions(ctx context.Context, pool *pgxpool.Pool, kind string) (extraBrowseOptions, error) {
	var eo extraBrowseOptions
	distinctInts := func(kindArg, prop string, sqlExtra string) ([]int, error) {
		q := `SELECT DISTINCT (value_json #>> '{}')::int
		  FROM public.v_field_provenance
		 WHERE kind = $1 AND property = $2 AND (value_json #>> '{}') ~ '^[0-9]+$'` + sqlExtra + ` ORDER BY 1`
		rows, err := pool.Query(ctx, q, kindArg, prop)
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
	switch kind {
	case "item":
		var err error
		if eo.Classes, err = distinctInts("item_detail", "class_id", ""); err != nil {
			return eo, err
		}
		if eo.Subclasses, err = distinctInts("item_detail", "subclass_id", ""); err != nil {
			return eo, err
		}
	case "spell":
		rows, err := pool.Query(ctx, `SELECT DISTINCT substring(value_json #>> '{}' from '^Rank ([0-9]+)$')::int
		  FROM public.v_field_provenance
		 WHERE kind = 'spell' AND property = 'subtext' AND (value_json #>> '{}') ~ '^Rank [0-9]+$'
		 ORDER BY 1`)
		if err != nil {
			return eo, err
		}
		defer rows.Close()
		for rows.Next() {
			var v int
			if err := rows.Scan(&v); err != nil {
				return eo, err
			}
			eo.Ranks = append(eo.Ranks, v)
		}
		if err := rows.Err(); err != nil {
			return eo, err
		}
	}
	return eo, nil
}

// queryExtraBrowseRecords mirrors oracle2.QueryBrowseRecords's row shape and
// combines each active predicate via PostgreSQL INTERSECT of simple
// per-property entity_id sets (each ~0.1s index/view scan) before fetching one
// page. Multi-alias joins on v_field_provenance with correlated extra WHERE
// conditions cause nested-loop view re-scans (>60s); INTERSECT avoids that
// planner trap and makes page Total == exact SQL count of the intersection.
func queryExtraBrowseRecords(ctx context.Context, pool *pgxpool.Pool, kind string, f oracle2.BrowseFilter, ex extraBrowseParams) (oracle2.BrowseResult, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 {
		f.PageSize = 50
	}
	if f.PageSize > 100 {
		f.PageSize = 100
	}
	if kind != "item" && kind != "spell" {
		return oracle2.BrowseResult{}, fmt.Errorf("unsupported extra browse kind %q", kind)
	}

	nameProp := "name"
	var branches []string
	var args []any
	addArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	if f.Query != "" {
		ph := addArg("%" + f.Query + "%")
		branches = append(branches, fmt.Sprintf("SELECT entity_id FROM public.v_field_provenance WHERE kind = '%s' AND property = '%s' AND (value_json #>> '{}') ILIKE %s", kind, nameProp, ph))
	}

	if kind == "item" {
		if f.Quality == "unknown" {
			branches = append(branches, "SELECT entity_id FROM public.entities e WHERE e.kind = 'item' AND NOT EXISTS (SELECT 1 FROM public.v_field_provenance v WHERE v.kind = 'item' AND v.entity_id = e.id AND v.property = 'quality')")
		} else if f.Quality != "" {
			ph := addArg(f.Quality)
			branches = append(branches, "SELECT entity_id FROM public.v_field_provenance WHERE kind = 'item' AND property = 'quality' AND (value_json #>> '{}') = "+ph)
		}
		if f.Slot != "" {
			ph := addArg(f.Slot)
			branches = append(branches, "SELECT entity_id FROM public.v_field_provenance WHERE kind = 'item' AND property = 'inventory_type' AND (value_json #>> '{}') = "+ph)
		}
		if f.LevelMin != nil {
			ph := addArg(*f.LevelMin)
			branches = append(branches, "SELECT entity_id FROM public.v_field_provenance WHERE kind = 'item' AND property = 'item_level' AND (value_json #>> '{}') ~ '^-?[0-9]+$' AND (value_json #>> '{}')::int >= "+ph)
		}
		if f.LevelMax != nil {
			ph := addArg(*f.LevelMax)
			branches = append(branches, "SELECT entity_id FROM public.v_field_provenance WHERE kind = 'item' AND property = 'item_level' AND (value_json #>> '{}') ~ '^-?[0-9]+$' AND (value_json #>> '{}')::int <= "+ph)
		}
		if ex.Class != "" {
			cv, _ := strconv.Atoi(ex.Class)
			ph := addArg(cv)
			branches = append(branches, "SELECT entity_id FROM public.v_field_provenance WHERE kind = 'item_detail' AND property = 'class_id' AND (value_json #>> '{}')::int = "+ph)
		}
		if ex.Subclass != "" {
			sv, _ := strconv.Atoi(ex.Subclass)
			ph := addArg(sv)
			branches = append(branches, "SELECT entity_id FROM public.v_field_provenance WHERE kind = 'item_detail' AND property = 'subclass_id' AND (value_json #>> '{}')::int = "+ph)
		}
		if ex.ReqMin != nil {
			ph := addArg(*ex.ReqMin)
			branches = append(branches, "SELECT entity_id FROM public.v_field_provenance WHERE kind = 'item' AND property = 'required_level' AND (value_json #>> '{}') ~ '^-?[0-9]+$' AND (value_json #>> '{}')::int >= "+ph)
		}
		if ex.ReqMax != nil {
			ph := addArg(*ex.ReqMax)
			branches = append(branches, "SELECT entity_id FROM public.v_field_provenance WHERE kind = 'item' AND property = 'required_level' AND (value_json #>> '{}') ~ '^-?[0-9]+$' AND (value_json #>> '{}')::int <= "+ph)
		}
	} else {
		if ex.Power != "" {
			ph := addArg(ex.Power)
			branches = append(branches, "SELECT entity_id FROM public.v_field_provenance WHERE kind = 'spell' AND property = 'power_cost' AND substring(value_json #>> '{}' from '^[0-9]+%? ([A-Za-z]+)') = "+ph)
		}
		if ex.Rank != "" {
			ph := addArg("Rank " + ex.Rank)
			branches = append(branches, "SELECT entity_id FROM public.v_field_provenance WHERE kind = 'spell' AND property = 'subtext' AND (value_json #>> '{}') = "+ph)
		}
	}

	if len(branches) == 0 {
		// Callers only invoke this helper when at least one extra filter is
		// active; keep a safe fallback rather than an empty list.
		branches = append(branches, "SELECT id FROM public.entities WHERE kind = '"+kind+"'")
	}
	var ids []string
	idSQL := "(" + strings.Join(branches, ") INTERSECT (") + ")"
	rows, err := pool.Query(ctx, idSQL, args...)
	if err != nil {
		return oracle2.BrowseResult{}, fmt.Errorf("intersect browse ids (%s): %w", kind, err)
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return oracle2.BrowseResult{}, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return oracle2.BrowseResult{}, err
	}
	total := int64(len(ids))
	if total == 0 {
		return oracle2.BrowseResult{Rows: []oracle2.BrowseRow{}, Total: 0, Page: f.Page, PageSize: f.PageSize}, nil
	}

	// Fetch display columns for the requested page of matching IDs with a
	// small id array so joins only touch candidate entities.
	pageArgs := []any{kind, ids}
	pkind := "$1"
	pids := "$2"

	joins := []string{"LEFT JOIN public.v_field_provenance n ON n.kind = e.kind AND n.entity_id = e.id AND n.property = 'name'"}
	selectCols := []string{"e.id", "COALESCE(n.value_json #>> '{}', '') AS name"}
	if kind == "item" {
		joins = append(joins,
			"LEFT JOIN public.v_field_provenance q ON q.kind = e.kind AND q.entity_id = e.id AND q.property = 'quality'",
			"LEFT JOIN public.v_field_provenance il ON il.kind = e.kind AND il.entity_id = e.id AND il.property = 'item_level'",
			"LEFT JOIN public.v_field_provenance sl ON sl.kind = e.kind AND sl.entity_id = e.id AND sl.property = 'inventory_type'",
			"LEFT JOIN public.v_field_provenance ic ON ic.kind = e.kind AND ic.entity_id = e.id AND ic.property = 'icon_id'",
		)
		selectCols = append(selectCols,
			"q.value_json #>> '{}' AS quality",
			"il.value_json #>> '{}' AS level",
			"NULL::text AS zone_id",
			"sl.value_json #>> '{}' AS slot",
			"NULL::text AS side",
			"'' AS subname",
			"ic.value_json #>> '{}' AS icon_id",
		)
	} else {
		joins = append(joins, "LEFT JOIN public.v_field_provenance ic ON ic.kind = e.kind AND ic.entity_id = e.id AND ic.property = 'icon_id'")
		selectCols = append(selectCols,
			"NULL::text AS quality",
			"NULL::text AS level",
			"NULL::text AS zone_id",
			"NULL::text AS slot",
			"NULL::text AS side",
			"'' AS subname",
			"ic.value_json #>> '{}' AS icon_id",
		)
	}
	limitPH := "$3"
	offsetPH := "$4"
	pageArgs = append(pageArgs, f.PageSize, (f.Page-1)*f.PageSize)
	nameExpr := "COALESCE(n.value_json #>> '{}', '')"
	idOrder := "(CASE WHEN e.id ~ '^[0-9]+$' THEN e.id::bigint ELSE 0 END) ASC, e.id ASC"
	orderClause := "ORDER BY (" + nameExpr + " = '') ASC, lower(" + nameExpr + ") ASC, " + idOrder
	if oracle2.BrowseCuratedKind(kind) {
		// QA-91 RED-2: same real-first curation as the unfiltered default path.
		orderClause = "ORDER BY (" + nameExpr + " = '') ASC, " + oracle2.BrowseNameDeprioritizedSQL(kind, nameExpr) + " ASC, (" + oracle2.BrowseNameOccurrenceNumberSQL(nameExpr, "e.id") + " > 1) ASC, lower(" + nameExpr + ") ASC, " + idOrder
	}
	listSQL := fmt.Sprintf(
		"SELECT %s FROM public.entities e %s WHERE e.kind = %s AND e.id = ANY(%s::text[]) %s LIMIT %s OFFSET %s",
		strings.Join(selectCols, ", "),
		strings.Join(joins, " "),
		pkind,
		pids,
		orderClause,
		limitPH,
		offsetPH,
	)

	rows, err = pool.Query(ctx, listSQL, pageArgs...)
	if err != nil {
		return oracle2.BrowseResult{}, fmt.Errorf("query browse records (%s): %w", kind, err)
	}
	defer rows.Close()

	parseOptInt := func(s *string) *int {
		if s == nil || *s == "" {
			return nil
		}
		v, err := strconv.Atoi(*s)
		if err != nil {
			return nil
		}
		return &v
	}

	out := []oracle2.BrowseRow{}
	for rows.Next() {
		var id, name, subname string
		var qStr, lvStr, zStr, slStr, sdStr, icStr *string
		if err := rows.Scan(&id, &name, &qStr, &lvStr, &zStr, &slStr, &sdStr, &subname, &icStr); err != nil {
			return oracle2.BrowseResult{}, fmt.Errorf("scan browse row: %w", err)
		}
		var iconID int64
		if icPtr := parseOptInt(icStr); icPtr != nil && *icPtr > 0 {
			iconID = int64(*icPtr)
		}
		out = append(out, oracle2.BrowseRow{
			ID:      id,
			Name:    name,
			Quality: parseOptInt(qStr),
			Level:   parseOptInt(lvStr),
			ZoneID:  parseOptInt(zStr),
			Slot:    parseOptInt(slStr),
			Side:    parseOptInt(sdStr),
			Subname: subname,
			IconID:  iconID,
		})
	}
	if err := rows.Err(); err != nil {
		return oracle2.BrowseResult{}, fmt.Errorf("iterate browse rows: %w", err)
	}
	return oracle2.BrowseResult{Rows: out, Total: total, Page: f.Page, PageSize: f.PageSize}, nil
}

func browsePageHrefExtra(plural string, f oracle2.BrowseFilter, ex extraBrowseParams, page int) string {
	v := url.Values{}
	if f.Query != "" {
		v.Set("q", f.Query)
	}
	if f.Quality != "" {
		v.Set("quality", f.Quality)
	}
	if f.Slot != "" {
		v.Set("slot", f.Slot)
	}
	if f.Zone != "" {
		v.Set("zone", f.Zone)
	}
	if f.Side != "" {
		v.Set("side", f.Side)
	}
	if f.LevelMin != nil {
		v.Set("level_min", strconv.Itoa(*f.LevelMin))
	}
	if f.LevelMax != nil {
		v.Set("level_max", strconv.Itoa(*f.LevelMax))
	}
	if f.LevelUnknown {
		v.Set("level_unknown", "unknown")
	}
	if ex.Class != "" {
		v.Set("class", ex.Class)
	}
	if ex.Subclass != "" {
		v.Set("subclass", ex.Subclass)
	}
	if ex.ReqMin != nil {
		v.Set("required_level_min", strconv.Itoa(*ex.ReqMin))
	}
	if ex.ReqMax != nil {
		v.Set("required_level_max", strconv.Itoa(*ex.ReqMax))
	}
	if ex.Power != "" {
		v.Set("power", ex.Power)
	}
	if ex.Rank != "" {
		v.Set("rank", ex.Rank)
	}
	if ex.ShowAll {
		v.Set(BrowseShowAllParam, "1")
	}
	v.Set("page", strconv.Itoa(page))
	if f.PageSize != 50 {
		v.Set("page_size", strconv.Itoa(f.PageSize))
	}
	return "/" + plural + "?" + v.Encode()
}
