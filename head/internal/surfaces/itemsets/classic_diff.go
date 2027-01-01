package itemsets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Classic Era item-set comparison rows live in the PostgreSQL sidecars
// pg_itemset_classic_diff / pg_itemset_classic_diff_meta (origin_key
// 'diff-itemsets-classic-vs-live'), projected from the held diff artifact.
// Lookups are indexed per-call queries; no dataset is held in Go memory.

const classicDiffOriginKey = "diff-itemsets-classic-vs-live"

const (
	setDiffNewInForever   = "new_in_forever"
	setDiffChangedClassic = "changed_vs_classic"
	setDiffUnchanged      = "unchanged"
)

type setDiffCountsJSON struct {
	NewInForever     int `json:"new_in_forever"`
	ChangedVsClassic int `json:"changed_vs_classic"`
	Unchanged        int `json:"unchanged"`
	Total            int `json:"total"`
}

// ClassicDiffTestData is the pure test-only provider hook (nil in
// production; production code never populates it). When set, the
// LookupSetClassicDiff / SetClassicDiffIDs / SetClassicDiffSummary
// functions serve from it instead of PostgreSQL.
type ClassicDiffTestData struct {
	Sets   []SetDiffInfo
	Counts map[string]int
	Meta   map[string]any
}

var (
	classicDiffTestMu   sync.Mutex
	classicDiffTestData *ClassicDiffTestData
)

// SetClassicDiffTestDataForTest swaps the test-only classic-diff provider
// and returns a function restoring the previous value.
func SetClassicDiffTestDataForTest(d *ClassicDiffTestData) func() {
	classicDiffTestMu.Lock()
	prev := classicDiffTestData
	classicDiffTestData = d
	classicDiffTestMu.Unlock()
	return func() {
		classicDiffTestMu.Lock()
		classicDiffTestData = prev
		classicDiffTestMu.Unlock()
	}
}

func currentClassicDiffTestData() *ClassicDiffTestData {
	classicDiffTestMu.Lock()
	defer classicDiffTestMu.Unlock()
	return classicDiffTestData
}

func (d *ClassicDiffTestData) metaString(key string) string {
	if d == nil {
		return ""
	}
	if v, ok := d.Meta[key].(string); ok {
		return v
	}
	return ""
}

func (d *ClassicDiffTestData) enrich(info SetDiffInfo) SetDiffInfo {
	if info.LiveBuild == "" {
		info.LiveBuild = d.metaString("live_build")
	}
	if info.EraBuild == "" {
		info.EraBuild = d.metaString("era_build")
	}
	if info.LiveSQLiteSHA256 == "" {
		info.LiveSQLiteSHA256 = d.metaString("live_sqlite_sha256")
	}
	if info.EraSQLiteSHA256 == "" {
		info.EraSQLiteSHA256 = d.metaString("era_sqlite_sha256")
	}
	return info
}

func (d *ClassicDiffTestData) summary() ClassicDiffSummary {
	if d == nil {
		return ClassicDiffSummary{}
	}
	s := ClassicDiffSummary{
		NewInForever:     d.Counts["new_in_forever"],
		ChangedVsClassic: d.Counts["changed_vs_classic"],
		Unchanged:        d.Counts["unchanged"],
		Total:            d.Counts["total"],
		LiveBuild:        d.metaString("live_build"),
		EraBuild:         d.metaString("era_build"),
		LiveSQLiteSHA256: d.metaString("live_sqlite_sha256"),
		EraSQLiteSHA256:  d.metaString("era_sqlite_sha256"),
	}
	if raw, ok := d.Meta["counts"]; ok {
		switch c := raw.(type) {
		case setDiffCountsJSON:
			if s.Total == 0 {
				s.NewInForever, s.ChangedVsClassic, s.Unchanged, s.Total = c.NewInForever, c.ChangedVsClassic, c.Unchanged, c.Total
			}
		case map[string]any:
			if s.Total == 0 {
				if v, ok := c["new_in_forever"].(float64); ok {
					s.NewInForever = int(v)
				}
				if v, ok := c["changed_vs_classic"].(float64); ok {
					s.ChangedVsClassic = int(v)
				}
				if v, ok := c["unchanged"].(float64); ok {
					s.Unchanged = int(v)
				}
				if v, ok := c["total"].(float64); ok {
					s.Total = int(v)
				}
			}
		}
	}
	return s
}

func validSetDiffStatus(status string) bool {
	switch status {
	case setDiffNewInForever, setDiffChangedClassic, setDiffUnchanged:
		return true
	}
	return false
}

// LookupSetClassicDiff returns the Classic Era comparison for a live set ID.
func LookupSetClassicDiff(id int64) (SetDiffInfo, bool) {
	if d := currentClassicDiffTestData(); d != nil {
		for _, s := range d.Sets {
			if s.ID == id {
				return d.enrich(s), true
			}
		}
		return SetDiffInfo{}, false
	}
	pool := platform.DefaultPool()
	if pool == nil {
		return SetDiffInfo{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var info SetDiffInfo
	err := pool.QueryRow(ctx, `
SELECT d.id, d.status, d.name_changed, d.members_changed, d.bonus_ids_changed,
  COALESCE((SELECT m.meta_value_json #>> '{}' FROM public.pg_itemset_classic_diff_meta m WHERE m.origin_key = 'diff-itemsets-classic-vs-live' AND m.meta_key = 'live_build'), ''),
  COALESCE((SELECT m.meta_value_json #>> '{}' FROM public.pg_itemset_classic_diff_meta m WHERE m.origin_key = 'diff-itemsets-classic-vs-live' AND m.meta_key = 'era_build'), ''),
  COALESCE((SELECT m.meta_value_json #>> '{}' FROM public.pg_itemset_classic_diff_meta m WHERE m.origin_key = 'diff-itemsets-classic-vs-live' AND m.meta_key = 'live_sqlite_sha256'), ''),
  COALESCE((SELECT m.meta_value_json #>> '{}' FROM public.pg_itemset_classic_diff_meta m WHERE m.origin_key = 'diff-itemsets-classic-vs-live' AND m.meta_key = 'era_sqlite_sha256'), '')
  FROM public.pg_itemset_classic_diff d
 WHERE d.origin_key = 'diff-itemsets-classic-vs-live' AND d.id = $1`, id).Scan(
		&info.ID, &info.Status, &info.NameChanged, &info.MembersChanged, &info.BonusIDsChanged,
		&info.LiveBuild, &info.EraBuild, &info.LiveSQLiteSHA256, &info.EraSQLiteSHA256)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SetDiffInfo{}, false
		}
		return SetDiffInfo{}, false
	}
	return info, true
}

// SetClassicDiffSummary returns partition totals and pinned build/file sha256s.
func SetClassicDiffSummary() ClassicDiffSummary {
	if d := currentClassicDiffTestData(); d != nil {
		return d.summary()
	}
	pool := platform.DefaultPool()
	if pool == nil {
		return ClassicDiffSummary{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	rows, err := pool.Query(ctx, `
SELECT meta_key, meta_value_json FROM public.pg_itemset_classic_diff_meta
 WHERE origin_key = 'diff-itemsets-classic-vs-live'
   AND meta_key IN ('live_build', 'era_build', 'live_sqlite_sha256', 'era_sqlite_sha256', 'counts')`)
	if err != nil {
		return ClassicDiffSummary{}
	}
	defer rows.Close()
	var s ClassicDiffSummary
	for rows.Next() {
		var key string
		var raw []byte
		if err := rows.Scan(&key, &raw); err != nil {
			return ClassicDiffSummary{}
		}
		switch key {
		case "counts":
			var c setDiffCountsJSON
			if err := json.Unmarshal(raw, &c); err == nil {
				s.NewInForever, s.ChangedVsClassic, s.Unchanged, s.Total = c.NewInForever, c.ChangedVsClassic, c.Unchanged, c.Total
			}
		case "live_build":
			_ = json.Unmarshal(raw, &s.LiveBuild)
		case "era_build":
			_ = json.Unmarshal(raw, &s.EraBuild)
		case "live_sqlite_sha256":
			_ = json.Unmarshal(raw, &s.LiveSQLiteSHA256)
		case "era_sqlite_sha256":
			_ = json.Unmarshal(raw, &s.EraSQLiteSHA256)
		}
	}
	if rows.Err() != nil {
		return ClassicDiffSummary{}
	}
	return s
}

// SetClassicDiffIDs returns the sorted (ascending numeric) string IDs for a valid status.
func SetClassicDiffIDs(status string) ([]string, bool) {
	if !validSetDiffStatus(status) {
		return nil, false
	}
	if d := currentClassicDiffTestData(); d != nil {
		var ids []string
		for _, s := range d.Sets {
			if s.Status == status {
				ids = append(ids, strconv.FormatInt(s.ID, 10))
			}
		}
		sort.Slice(ids, func(i, j int) bool {
			a, _ := strconv.ParseInt(ids[i], 10, 64)
			b, _ := strconv.ParseInt(ids[j], 10, 64)
			return a < b
		})
		return ids, true
	}
	pool := platform.DefaultPool()
	if pool == nil {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	rows, err := pool.Query(ctx, `
SELECT id FROM public.pg_itemset_classic_diff
 WHERE origin_key = 'diff-itemsets-classic-vs-live' AND status = $1
 ORDER BY id ASC`, status)
	if err != nil {
		return nil, false
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, false
		}
		ids = append(ids, strconv.FormatInt(id, 10))
	}
	if rows.Err() != nil {
		return nil, false
	}
	return ids, true
}

// SetDiffInfo describes how one live item set compares with Classic Era.
// Status is one of new_in_forever, changed_vs_classic or unchanged.
type SetDiffInfo struct {
	ID               int64  `json:"id"`
	Status           string `json:"status"`
	NameChanged      bool   `json:"name_changed"`
	MembersChanged   bool   `json:"members_changed"`
	BonusIDsChanged  bool   `json:"bonus_ids_changed"`
	LiveBuild        string `json:"-"`
	EraBuild         string `json:"-"`
	LiveSQLiteSHA256 string `json:"-"`
	EraSQLiteSHA256  string `json:"-"`
}

// ClassicDiffSummary holds sidecar artifact totals and build/file pins.
type ClassicDiffSummary struct {
	NewInForever     int
	ChangedVsClassic int
	Unchanged        int
	Total            int
	LiveBuild        string
	EraBuild         string
	LiveSQLiteSHA256 string
	EraSQLiteSHA256  string
}

// ValidateSetDiffStatus checks set_diff against the three partition statuses
// (plus "" = unfiltered).
func ValidateSetDiffStatus(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	switch raw {
	case "", setDiffNewInForever, setDiffChangedClassic, setDiffUnchanged:
		return raw, nil
	default:
		return "", fmt.Errorf("invalid set_diff %q (want new_in_forever, changed_vs_classic or unchanged)", raw)
	}
}

// SetDiffDetailVM is the view model for the visible Classic Era comparison card
// on /item-sets/{id} (rendered outside closed provenance drawers).
type SetDiffDetailVM struct {
	Status      string
	BadgeLabel  string
	BadgeClass  string
	SummaryText string
	CompareNote string
	LiveBuild   string
	EraBuild    string
	LiveSHA256  string
	EraSHA256   string
}

func setDiffBadge(status string) (label, class string) {
	switch status {
	case setDiffNewInForever:
		return "New in Forever", "badge badge-xs badge-success text-xs set-diff-badge shrink-0 whitespace-nowrap"
	case setDiffChangedClassic:
		return "Changed vs Classic", "badge badge-xs badge-warning text-xs set-diff-badge shrink-0 whitespace-nowrap"
	default:
		return "", ""
	}
}

func buildSetDiffDetailVM(idStr string) *SetDiffDetailVM {
	id, err := strconv.ParseInt(strings.TrimSpace(idStr), 10, 64)
	if err != nil {
		return nil
	}
	info, ok := LookupSetClassicDiff(id)
	if !ok {
		return nil
	}
	vm := &SetDiffDetailVM{
		Status:      info.Status,
		LiveBuild:   info.LiveBuild,
		EraBuild:    info.EraBuild,
		LiveSHA256:  info.LiveSQLiteSHA256,
		EraSHA256:   info.EraSQLiteSHA256,
		CompareNote: fmt.Sprintf("Compared from held ItemSet/ItemSetSpell rows (build %s vs Classic Era %s); text-only bonus wording changes are not computed.", info.LiveBuild, info.EraBuild),
	}
	switch info.Status {
	case setDiffNewInForever:
		vm.BadgeLabel, vm.BadgeClass = setDiffBadge(info.Status)
		vm.SummaryText = "New in Forever — this item set ID is not present in the held Classic Era ItemSet table."
	case setDiffChangedClassic:
		vm.BadgeLabel, vm.BadgeClass = setDiffBadge(info.Status)
		var reasons []string
		if info.MembersChanged {
			reasons = append(reasons, "member items changed")
		}
		if info.BonusIDsChanged {
			reasons = append(reasons, "bonus spell IDs changed")
		}
		if info.NameChanged {
			reasons = append(reasons, "name changed")
		}
		vm.SummaryText = "Changed vs Classic — " + strings.Join(reasons, ", ")
	case setDiffUnchanged:
		vm.BadgeLabel = "Unchanged member & bonus IDs"
		vm.BadgeClass = "badge badge-xs badge-ghost text-xs"
		vm.SummaryText = "Same member items and bonus spell IDs as Classic Era (text-only bonus wording not compared)"
	}
	return vm
}

func setDiffSelectControl(value string) FilterControl {
	s := SetClassicDiffSummary()
	return FilterControl{
		Param:      "set_diff",
		Label:      "Classic comparison",
		Type:       "select",
		Value:      value,
		EmptyLabel: "All sets",
		Options: []oracle2.SelectOption{
			{Value: setDiffNewInForever, Label: fmt.Sprintf("New in Forever (%d)", s.NewInForever)},
			{Value: setDiffChangedClassic, Label: fmt.Sprintf("Changed vs Classic (%d)", s.ChangedVsClassic)},
			{Value: setDiffUnchanged, Label: fmt.Sprintf("Unchanged (%d)", s.Unchanged)},
		},
	}
}

func withSetDiffQuery(href, setDiff string) string {
	if setDiff == "" || href == "" {
		return href
	}
	u, err := url.Parse(href)
	if err != nil {
		return href
	}
	q := u.Query()
	q.Set("set_diff", setDiff)
	u.RawQuery = q.Encode()
	return u.String()
}

func applySetDiffBrowseVM(vm *BrowseViewModel, f oracle2.ItemSetBrowseFilter, classSlug, setDiff string) {
	vm.Controls = append(vm.Controls, setDiffSelectControl(setDiff))
	if setDiff != "" {
		vm.HasFilters = true
	}
	if vm.PrevHref != "" {
		vm.PrevHref = withSetDiffQuery(browseHrefClass(f, classSlug, vm.Page-1), setDiff)
	}
	if vm.NextHref != "" {
		vm.NextHref = withSetDiffQuery(browseHrefClass(f, classSlug, vm.Page+1), setDiff)
	}
}

// filterStubRowsBySetDiff filters an in-memory stub browse page for hermetic
// handler tests (pool == nil). Production always uses SQL via pgxpool.
func filterStubRowsBySetDiff(res oracle2.ItemSetBrowseResult, setDiff string) oracle2.ItemSetBrowseResult {
	rows := make([]oracle2.ItemSetBrowseRow, 0, len(res.Rows))
	for _, r := range res.Rows {
		id, err := strconv.ParseInt(r.ID, 10, 64)
		if err != nil {
			continue
		}
		info, ok := LookupSetClassicDiff(id)
		if ok && info.Status == setDiff {
			rows = append(rows, r)
		}
	}
	res.Rows = rows
	res.Total = int64(len(rows))
	return res
}

// browseItemSetsWithSetDiff runs exact COUNT(*) + LIMIT/OFFSET SQL over the
// sidecar status ID list so HTML pagination totals equal the filter count.
func browseItemSetsWithSetDiff(ctx context.Context, pool *pgxpool.Pool, f oracle2.ItemSetBrowseFilter, setDiff, classSlug string) (oracle2.ItemSetBrowseResult, error) {
	f.Page, f.PageSize = normItemSetPage(f.Page, f.PageSize)
	out := oracle2.ItemSetBrowseResult{Page: f.Page, PageSize: f.PageSize}
	ids, _ := SetClassicDiffIDs(setDiff)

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

	cte := ""
	args := []any{ids}
	where := []string{"e.kind = 'item_set'", "e.id = ANY($1)"}
	if q := strings.TrimSpace(f.Query); q != "" {
		args = append(args, "%"+escapeItemSetLike(q)+"%")
		where = append(where, fmt.Sprintf("COALESCE(n.value_json #>> '{}', '') ILIKE $%d ESCAPE '\\'", len(args)))
	}
	if f.Skill != "" {
		args = append(args, f.Skill)
		where = append(where, fmt.Sprintf("COALESCE(sk.value_json #>> '{}', '') = $%d", len(args)))
	}
	classJoin := ""
	if classSlug != "" {
		classBit := classBitForSlug(classSlug)
		args = append(args, strconv.Itoa(classBit))
		// matched CTE exposes set_id only; placeholder index is position-independent.
		cte = strings.Replace(itemSetMembersClassCTE, "$1", fmt.Sprintf("$%d", len(args)), 1) + "\n"
		classJoin = "JOIN matched m ON m.set_id = e.id\n"
	}

	fromWhere := `FROM public.entities e
  ` + classJoin + `LEFT JOIN public.v_field_provenance n ON n.kind = e.kind AND n.entity_id = e.id AND n.property = 'name'
  LEFT JOIN public.v_field_provenance sk ON sk.kind = e.kind AND sk.entity_id = e.id AND sk.property = 'required_skill'
  LEFT JOIN public.v_field_provenance mem ON mem.kind = e.kind AND mem.entity_id = e.id AND mem.property = 'members'
  LEFT JOIN public.v_field_provenance ic ON ic.kind = e.kind AND ic.entity_id = e.id AND ic.property = 'icon_id'`
	whereTail := " WHERE " + strings.Join(where, " AND ")

	countSQL := cte + "SELECT COUNT(*)::bigint " + fromWhere + whereTail
	if err := pool.QueryRow(ctx, countSQL, args...).Scan(&out.Total); err != nil {
		return out, fmt.Errorf("count item_sets by set_diff: %w", err)
	}

	args = append(args, f.PageSize, (f.Page-1)*f.PageSize)
	limitPH := fmt.Sprintf("$%d", len(args)-1)
	offsetPH := fmt.Sprintf("$%d", len(args))
	listSQL := fmt.Sprintf(`
%sSELECT e.id,
       COALESCE(n.value_json #>> '{}', ''),
       COALESCE(jsonb_array_length(%s), 0),
       COALESCE(ic.value_json #>> '{}', ''),
       sk.value_json #>> '{}'
%s

 ORDER BY (COALESCE(n.value_json #>> '{}', '') = '') ASC,
          lower(COALESCE(n.value_json #>> '{}', '')) ASC,
          (CASE WHEN e.id ~ '^[0-9]+$' THEN e.id::bigint ELSE 0 END) ASC,
          e.id ASC
 LIMIT %s OFFSET %s`, cte, itemSetJSONArrayExpr("mem.value_json"), fromWhere+whereTail, limitPH, offsetPH)

	rows, err := pool.Query(ctx, listSQL, args...)
	if err != nil {
		return out, fmt.Errorf("query item_sets by set_diff: %w", err)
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
	return out, rows.Err()
}
