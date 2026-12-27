package itemsets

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

// Item-set class filter: /item-sets has no class statement of its own, but
// each set's held `members` array references item entities and item entities
// carry held `allowable_class` bitmasks. A set matches class C iff at least one
// member item's `allowable_class` statement equals C's single-class mask (the
// 9 class masks follow ChrClasses.ID bit positions via recipes.DecodeClassMask:
// 1,2,4,8,16,64,128,256,1024 — never matching the all-classes sentinel -1).

type classOption struct {
	Slug string
	Name string
	Bit  int
}

func classOptions() []classOption {
	// Canonical class names from render.ClassNavItems(), bit order 1,2,4,8,16,64,128,256,1024.
	bits := []int{1, 2, 4, 8, 16, 64, 128, 256, 1024}
	classes := render.ClassNavItems()
	out := make([]classOption, 0, len(classes))
	for i, c := range classes {
		out = append(out, classOption{Slug: c.Slug, Name: c.Name, Bit: bits[i]})
	}
	return out
}

func parseClassParam(r *http.Request) (string, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("class"))
	if raw == "" {
		return "", nil
	}
	for _, o := range classOptions() {
		if o.Slug == raw {
			return raw, nil
		}
	}
	return "", fmt.Errorf("invalid class %q", raw)
}

func classBitForSlug(slug string) int {
	for _, o := range classOptions() {
		if o.Slug == slug {
			return o.Bit
		}
	}
	return 0
}

func classSelectControl(classSlug string) FilterControl {
	opts := make([]oracle2.SelectOption, 0, 9)
	for _, o := range classOptions() {
		opts = append(opts, oracle2.SelectOption{Value: o.Slug, Label: o.Name})
	}
	return FilterControl{Param: "class", Label: "Class (member restriction)", Type: "select", Value: classSlug, Options: opts}
}

func browseHrefClass(f oracle2.ItemSetBrowseFilter, classSlug string, page int) string {
	v := url.Values{}
	if f.Query != "" {
		v.Set("q", f.Query)
	}
	if f.Skill != "" {
		v.Set("skill", f.Skill)
	}
	if classSlug != "" {
		v.Set("class", classSlug)
	}
	v.Set("page", strconv.Itoa(page))
	if f.PageSize != 50 {
		v.Set("page_size", strconv.Itoa(f.PageSize))
	}
	return "/item-sets?" + v.Encode()
}

// itemSetMembersClassSetsSQL is a materialized set of distinct item-set entity
// ids having at least one member item with `allowable_class` == target mask.
// MATERIALIZED keeps PostgreSQL from re-expanding the lateral member join per
// set row (measured ~100ms vs >15s non-materialized correlated subquery).
const itemSetMembersClassCTE = `WITH mi AS MATERIALIZED (
  SELECT s.entity_id AS set_id, (ac.value_json #>> '{}') AS mask
    FROM public.v_field_provenance s
    CROSS JOIN LATERAL jsonb_array_elements(
      CASE WHEN jsonb_typeof(s.value_json) = 'array' THEN s.value_json ELSE '[]'::jsonb END
    ) mem
    JOIN public.v_field_provenance ac
      ON ac.kind = 'item' AND ac.entity_id = (mem #>> '{id}') AND ac.property = 'allowable_class'
   WHERE s.kind = 'item_set' AND s.property = 'members'
), matched AS (
  SELECT DISTINCT set_id FROM mi WHERE mask = $1
)`

func itemSetJSONArrayExpr(col string) string {
	return fmt.Sprintf(`(CASE WHEN jsonb_typeof(%[1]s) = 'array' THEN %[1]s
  WHEN jsonb_typeof(%[1]s) = 'string' AND (%[1]s #>> '{}') IS JSON ARRAY THEN (%[1]s #>> '{}')::jsonb
  ELSE NULL END)`, col)
}

func browseItemSetsWithClass(ctx context.Context, pool *pgxpool.Pool, f oracle2.ItemSetBrowseFilter, classBit int) (oracle2.ItemSetBrowseResult, error) {
	f.Page, f.PageSize = normItemSetPage(f.Page, f.PageSize)
	out := oracle2.ItemSetBrowseResult{Page: f.Page, PageSize: f.PageSize}

	skRows, err := pool.Query(ctx, `
SELECT DISTINCT (value_json #>> '{}')::bigint
  FROM public.v_field_provenance
 WHERE kind = 'item_set' AND property = 'required_skill'
   AND (value_json #>> '{}') ~ '^[0-9]+$'
 ORDER BY 1`)
	if err != nil {
		return out, fmt.Errorf("query item_set skills: %w", err)
	}
	for skRows.Next() {
		var v int64
		if err := skRows.Scan(&v); err != nil {
			skRows.Close()
			return out, fmt.Errorf("scan item_set skill: %w", err)
		}
		out.SkillOptions = append(out.SkillOptions, v)
	}
	skRows.Close()
	if err := skRows.Err(); err != nil {
		return out, err
	}

	maskStr := strconv.Itoa(classBit)
	args := []any{maskStr}
	where := []string{"e.kind = 'item_set'"}
	if q := strings.TrimSpace(f.Query); q != "" {
		args = append(args, "%"+escapeItemSetLike(q)+"%")
		where = append(where, fmt.Sprintf("COALESCE(n.value_json #>> '{}', '') ILIKE $%d ESCAPE '\\'", len(args)))
	}
	if f.Skill != "" {
		args = append(args, f.Skill)
		where = append(where, fmt.Sprintf("COALESCE(sk.value_json #>> '{}', '') = $%d", len(args)))
	}

	fromWhere := `FROM public.entities e
  JOIN matched m ON m.set_id = e.id
  LEFT JOIN public.v_field_provenance n ON n.kind = e.kind AND n.entity_id = e.id AND n.property = 'name'
  LEFT JOIN public.v_field_provenance sk ON sk.kind = e.kind AND sk.entity_id = e.id AND sk.property = 'required_skill'
  LEFT JOIN public.v_field_provenance mem ON mem.kind = e.kind AND mem.entity_id = e.id AND mem.property = 'members'
  LEFT JOIN public.v_field_provenance ic ON ic.kind = e.kind AND ic.entity_id = e.id AND ic.property = 'icon_id'`

	whereTail := " WHERE " + strings.Join(where, " AND ")
	countSQL := itemSetMembersClassCTE + "\nSELECT COUNT(*)::bigint " + fromWhere + whereTail
	if err := pool.QueryRow(ctx, countSQL, args...).Scan(&out.Total); err != nil {
		return out, fmt.Errorf("count item_sets by class: %w", err)
	}

	args = append(args, f.PageSize, (f.Page-1)*f.PageSize)
	limitPH := fmt.Sprintf("$%d", len(args)-1)
	offsetPH := fmt.Sprintf("$%d", len(args))
	listSQL := fmt.Sprintf(`
`+itemSetMembersClassCTE+`
SELECT e.id,
       COALESCE(n.value_json #>> '{}', ''),
       COALESCE(jsonb_array_length(`+itemSetJSONArrayExpr("mem.value_json")+`), 0),
       COALESCE(ic.value_json #>> '{}', ''),
       sk.value_json #>> '{}'
%s

 ORDER BY (COALESCE(n.value_json #>> '{}', '') = '') ASC,
          lower(COALESCE(n.value_json #>> '{}', '')) ASC,
          (CASE WHEN e.id ~ '^[0-9]+$' THEN e.id::bigint ELSE 0 END) ASC
 LIMIT %s OFFSET %s`, fromWhere+whereTail, limitPH, offsetPH)

	rows, err := pool.Query(ctx, listSQL, args...)
	if err != nil {
		return out, fmt.Errorf("query item_sets by class: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, name, icStr, skStr string
		var memberCount int64
		if err := rows.Scan(&id, &name, &memberCount, &icStr, &skStr); err != nil {
			return out, fmt.Errorf("scan item_set row: %w", err)
		}
		out.Rows = append(out.Rows, oracle2.ItemSetBrowseRow{
			ID:            id,
			Name:          name,
			MemberCount:   memberCount,
			IconID:        itemSetOptInt(icStr),
			RequiredSkill: itemSetOptInt(skStr),
		})
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	return out, nil
}

func normItemSetPage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 50
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return page, pageSize
}

func escapeItemSetLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

func itemSetOptInt(s string) *int64 {
	s = strings.TrimSpace(s)
	if s == "" || s == "null" {
		return nil
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return nil
	}
	return &v
}
