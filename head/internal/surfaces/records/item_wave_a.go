package records

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pipeline/recipes"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Wave A item detail additions: human item-stat block from the item_stats
// sidecar and item-set membership from item_set statements. Raw stat
// provenance (stat_type_id, source_field) stays inside <details> drawers.

// ItemStatRaw is one item_stats sidecar row for an item.
type ItemStatRaw struct {
	StatTypeID  int
	ValueInt    int
	SourceField string
}

// ItemStatRowVM is one human-readable stat line, e.g. "+26 Stamina".
type ItemStatRowVM struct {
	Label       string
	Value       int
	Text        string
	StatTypeID  int
	SourceField string
}

// ItemStatsVM holds visible mapped stat rows plus aggregated provenance rows
// (all stat types, rendered inside the section provenance drawer only).
type ItemStatsVM struct {
	Rows       []ItemStatRowVM
	Provenance []ItemStatRaw
}

// ItemSetRaw is one item_set statements row (members JSON) plus its name.
type ItemSetRaw struct {
	ID          string
	Name        string
	MembersJSON string
}

// ItemSetMemberVM is one member link in an item-set block.
type ItemSetMemberVM struct {
	ID      string
	Name    string
	Href    string
	Current bool
}

// ItemSetVM is one set block on an item detail page.
type ItemSetVM struct {
	ID      string
	Name    string
	Href    string
	Members []ItemSetMemberVM
}

type itemWaveAFixture struct {
	Stats []ItemStatRaw
	Sets  []ItemSetRaw
}

type itemWaveAFixtureCtxKey struct{}

// WithItemWaveAForTest injects fixture stats/sets for hermetic tests.
func WithItemWaveAForTest(ctx context.Context, stats []ItemStatRaw, sets []ItemSetRaw) context.Context {
	return context.WithValue(ctx, itemWaveAFixtureCtxKey{}, itemWaveAFixture{Stats: stats, Sets: sets})
}

// itemStatsQuerier is an optional Querier extension for hermetic tests.
type itemStatsQuerier interface {
	QueryItemStats(ctx context.Context, itemID string) ([]ItemStatRaw, error)
}

// itemSetsQuerier is an optional Querier extension for hermetic tests.
type itemSetsQuerier interface {
	QueryItemSetsForItem(ctx context.Context, itemID string) ([]ItemSetRaw, error)
}

func itemStatFilterLabelByID() map[int]string {
	out := map[int]string{}
	for _, opt := range recipes.FilterOptions() {
		for _, id := range recipes.StatFilterTokens()[opt.Token] {
			if _, dup := out[id]; !dup {
				out[id] = opt.Label
			}
		}
	}
	return out
}

func itemStatDisplayLabel(id int, filterLabels map[int]string) (string, bool) {
	if lbl, ok := filterLabels[id]; ok {
		return lbl, true
	}
	name := recipes.StatTypeName(id)
	if strings.HasPrefix(name, "Stat type ") {
		return "", false
	}
	return name, true
}

var itemStatCoreOrder = map[int]int{7: 0, 4: 1, 3: 2, 5: 3, 6: 4}

// buildItemStatRows aggregates raw sidecar rows by stat type (summing
// value_int), keeps only positive mapped stats for display, and returns
// aggregated provenance for every stat type. Display order is the core
// attribute order first, then alphabetical by label.
func buildItemStatRows(raw []ItemStatRaw) *ItemStatsVM {
	if len(raw) == 0 {
		return nil
	}
	sums := map[int]int{}
	sources := map[int]map[string]bool{}
	for _, r := range raw {
		sums[r.StatTypeID] += r.ValueInt
		if sources[r.StatTypeID] == nil {
			sources[r.StatTypeID] = map[string]bool{}
		}
		if r.SourceField != "" {
			sources[r.StatTypeID][r.SourceField] = true
		}
	}
	ids := make([]int, 0, len(sums))
	for id := range sums {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	vm := &ItemStatsVM{}
	for _, id := range ids {
		srcs := make([]string, 0, len(sources[id]))
		for s := range sources[id] {
			srcs = append(srcs, s)
		}
		sort.Strings(srcs)
		vm.Provenance = append(vm.Provenance, ItemStatRaw{StatTypeID: id, ValueInt: sums[id], SourceField: strings.Join(srcs, ", ")})
	}
	filterLabels := itemStatFilterLabelByID()
	for _, id := range ids {
		v := sums[id]
		if v <= 0 {
			continue
		}
		lbl, ok := itemStatDisplayLabel(id, filterLabels)
		if !ok {
			continue
		}
		vm.Rows = append(vm.Rows, ItemStatRowVM{
			Label: lbl, Value: v, Text: fmt.Sprintf("+%d %s", v, lbl),
			StatTypeID: id, SourceField: strings.Join(sortedKeys(sources[id]), ", "),
		})
	}
	sort.SliceStable(vm.Rows, func(i, j int) bool {
		ri, iok := itemStatCoreOrder[vm.Rows[i].StatTypeID]
		rj, jok := itemStatCoreOrder[vm.Rows[j].StatTypeID]
		if iok && jok {
			return ri < rj
		}
		if iok != jok {
			return iok
		}
		if vm.Rows[i].Label != vm.Rows[j].Label {
			return vm.Rows[i].Label < vm.Rows[j].Label
		}
		return vm.Rows[i].StatTypeID < vm.Rows[j].StatTypeID
	})
	if len(vm.Rows) == 0 {
		return nil
	}
	return vm
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

type itemSetMemberRaw struct {
	ID   int64   `json:"id"`
	Name *string `json:"name"`
}

func parseItemSetMembers(raw string) ([]itemSetMemberRaw, bool) {
	return decodeJSONArray[itemSetMemberRaw](raw)
}

func numericIDLess(a, b string) bool {
	ai, aerr := strconv.ParseInt(a, 10, 64)
	bi, berr := strconv.ParseInt(b, 10, 64)
	if aerr == nil && berr == nil {
		return ai < bi
	}
	return a < b
}

// buildItemSetBlocks builds set blocks (sorted by numeric set id) for sets
// containing currentID. Member/set names come from names when present, else
// from the raw set row, else a neutral "Item <id>"/"Item set <id>" label.
func buildItemSetBlocks(currentID string, sets []ItemSetRaw, names map[oracle2.EntityRef]string) []ItemSetVM {
	var out []ItemSetVM
	for _, s := range sets {
		members, ok := parseItemSetMembers(s.MembersJSON)
		if !ok || len(members) == 0 {
			continue
		}
		contains := false
		for _, m := range members {
			if strconv.FormatInt(m.ID, 10) == currentID {
				contains = true
				break
			}
		}
		if !contains {
			continue
		}
		name := s.Name
		if n := names[oracle2.EntityRef{Kind: "item_set", ID: s.ID}]; n != "" {
			name = n
		}
		if name == "" {
			name = "Item set " + s.ID
		}
		vm := ItemSetVM{ID: s.ID, Name: name, Href: "/item-sets/" + s.ID}
		for _, m := range members {
			if m.ID <= 0 {
				continue
			}
			mid := strconv.FormatInt(m.ID, 10)
			mname := names[oracle2.EntityRef{Kind: "item", ID: mid}]
			if mname == "" && m.Name != nil {
				mname = *m.Name
			}
			if mname == "" {
				mname = "Item " + mid
			}
			vm.Members = append(vm.Members, ItemSetMemberVM{ID: mid, Name: mname, Href: "/items/" + mid, Current: mid == currentID})
		}
		if len(vm.Members) > 0 {
			out = append(out, vm)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return numericIDLess(out[i].ID, out[j].ID) })
	return out
}

func loadItemStatsPG(ctx context.Context, pool *pgxpool.Pool, itemID int64) ([]ItemStatRaw, error) {
	var has bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('item_stats') IS NOT NULL`).Scan(&has); err != nil {
		return nil, err
	}
	if !has {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `SELECT stat_type_id, COALESCE(value_int, 0), COALESCE(source_field, '') FROM item_stats WHERE item_id = $1 ORDER BY stat_type_id, source_field`, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ItemStatRaw
	for rows.Next() {
		var r ItemStatRaw
		if err := rows.Scan(&r.StatTypeID, &r.ValueInt, &r.SourceField); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func decodeStatementJSONString(s string) string {
	var str string
	if err := json.Unmarshal([]byte(s), &str); err == nil {
		return str
	}
	return strings.TrimSpace(s)
}

// loadItemSetsPG finds item sets containing itemID via one indexed members
// scan, then resolves set and member names with two batched ANY queries.
func loadItemSetsPG(ctx context.Context, pool *pgxpool.Pool, currentID string, itemID int64) ([]ItemSetVM, error) {
	patSpaced := `%"id": ` + strconv.FormatInt(itemID, 10) + `%`
	patTight := `%"id":` + strconv.FormatInt(itemID, 10) + `%`
	rows, err := pool.Query(ctx, `
SELECT DISTINCT entity_id, value_json::text FROM public.statements
WHERE kind = 'item_set' AND property = 'members' AND (value_json::text LIKE $1 OR value_json::text LIKE $2)`,
		patSpaced, patTight)
	if err != nil {
		return nil, err
	}
	var raws []ItemSetRaw
	for rows.Next() {
		var r ItemSetRaw
		if err := rows.Scan(&r.ID, &r.MembersJSON); err != nil {
			rows.Close()
			return nil, err
		}
		raws = append(raws, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	// Keep only sets actually containing this item (LIKE may prefix-match).
	var kept []ItemSetRaw
	memberIDSet := map[string]bool{}
	for _, s := range raws {
		members, ok := parseItemSetMembers(s.MembersJSON)
		if !ok {
			continue
		}
		found := false
		for _, m := range members {
			if m.ID == itemID {
				found = true
			}
			if m.ID > 0 {
				memberIDSet[strconv.FormatInt(m.ID, 10)] = true
			}
		}
		if found {
			kept = append(kept, s)
		}
	}
	if len(kept) == 0 {
		return nil, nil
	}
	names := map[oracle2.EntityRef]string{}
	setIDs := make([]string, 0, len(kept))
	for _, s := range kept {
		setIDs = append(setIDs, s.ID)
	}
	if err := queryStatementNames(ctx, pool, "item_set", setIDs, names); err != nil {
		return nil, err
	}
	memberIDs := make([]string, 0, len(memberIDSet))
	for id := range memberIDSet {
		memberIDs = append(memberIDs, id)
	}
	sort.Slice(memberIDs, func(i, j int) bool { return numericIDLess(memberIDs[i], memberIDs[j]) })
	if err := queryStatementNames(ctx, pool, "item", memberIDs, names); err != nil {
		return nil, err
	}
	for i := range kept {
		kept[i].Name = names[oracle2.EntityRef{Kind: "item_set", ID: kept[i].ID}]
	}
	return buildItemSetBlocks(currentID, kept, names), nil
}

func queryStatementNames(ctx context.Context, pool *pgxpool.Pool, kind string, ids []string, names map[oracle2.EntityRef]string) error {
	if len(ids) == 0 {
		return nil
	}
	rows, err := pool.Query(ctx, `SELECT entity_id, value_json::text FROM public.statements WHERE kind = $1 AND property = 'name' AND entity_id = ANY($2::text[]) ORDER BY entity_id`, kind, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, raw string
		if err := rows.Scan(&id, &raw); err != nil {
			return err
		}
		key := oracle2.EntityRef{Kind: kind, ID: id}
		if _, dup := names[key]; !dup {
			names[key] = decodeStatementJSONString(raw)
		}
	}
	return rows.Err()
}

func attachItemWaveA(ctx context.Context, vm *DetailViewModel, pool *pgxpool.Pool, q Querier, resolveNames func(context.Context, []oracle2.EntityRef) (map[oracle2.EntityRef]string, error)) {
	if vm == nil || vm.Meta.Kind != "item" {
		return
	}
	fixture, hasFixture := ctx.Value(itemWaveAFixtureCtxKey{}).(itemWaveAFixture)

	// Stats.
	var raws []ItemStatRaw
	haveStats := false
	if hasFixture {
		raws, haveStats = fixture.Stats, true
	} else if iq, ok := q.(itemStatsQuerier); ok && iq != nil {
		if r, err := iq.QueryItemStats(ctx, vm.ID); err == nil {
			raws, haveStats = r, true
		}
	} else if pool != nil {
		if idNum, err := strconv.ParseInt(strings.TrimSpace(vm.ID), 10, 64); err == nil {
			if r, err := loadItemStatsPG(ctx, pool, idNum); err == nil {
				raws, haveStats = r, true
			}
		}
	}
	if haveStats {
		vm.ItemStats = buildItemStatRows(raws)
	}

	// Sets.
	var sets []ItemSetRaw
	haveSets := false
	if hasFixture {
		sets, haveSets = fixture.Sets, true
	} else if iq, ok := q.(itemSetsQuerier); ok && iq != nil {
		if r, err := iq.QueryItemSetsForItem(ctx, vm.ID); err == nil {
			sets, haveSets = r, true
		}
	} else if pool != nil {
		if idNum, err := strconv.ParseInt(strings.TrimSpace(vm.ID), 10, 64); err == nil {
			if blocks, err := loadItemSetsPG(ctx, pool, vm.ID, idNum); err == nil {
				vm.ItemSets = blocks
				return
			}
		}
	}
	if !haveSets {
		return
	}
	names := map[oracle2.EntityRef]string{}
	if resolveNames != nil {
		var refs []oracle2.EntityRef
		seen := map[oracle2.EntityRef]bool{}
		add := func(kind, id string) {
			k := oracle2.EntityRef{Kind: kind, ID: id}
			if !seen[k] {
				seen[k] = true
				refs = append(refs, k)
			}
		}
		for _, s := range sets {
			add("item_set", s.ID)
			if members, ok := parseItemSetMembers(s.MembersJSON); ok {
				for _, m := range members {
					if m.ID > 0 {
						add("item", strconv.FormatInt(m.ID, 10))
					}
				}
			}
		}
		if got, err := resolveNames(ctx, refs); err == nil {
			for k, v := range got {
				names[k] = v
			}
		}
	}
	vm.ItemSets = buildItemSetBlocks(vm.ID, sets, names)
}
