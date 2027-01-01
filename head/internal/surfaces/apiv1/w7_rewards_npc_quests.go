package apiv1

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

// Additive API fields.quest_rewards (quest only) and fields.npc_quests (npc only),
// mirroring records W7QuestRewardsVM / W7NPCQuestsVM 1:1: identical label
// helpers, identical deterministic ordering, identical cap, identical layers.
// Best-effort: subquery failure omits only the additive key and never fails 200.

const w7APINPCQuestCap = 50

type w7APIRewardItemOut struct {
	ID    int64  `json:"id"`
	Count int64  `json:"count"`
	Label string `json:"label"`
}

type w7APIRepOut struct {
	FactionID int64   `json:"faction_id"`
	Amount    float64 `json:"amount"`
	Label     string  `json:"label"`
}

type w7APIQuestRewardsOut struct {
	Received    []w7APIRewardItemOut `json:"received"`
	Choices     []w7APIRewardItemOut `json:"choices"`
	MoneyCopper *int64               `json:"money_copper"`
	MoneyText   string               `json:"money_text"`
	Reputation  []w7APIRepOut        `json:"reputation"`
	Layers      []string             `json:"layers"`
}

type w7APINPCQuestItemOut struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

type w7APINPCQuestsOut struct {
	Given         []w7APINPCQuestItemOut `json:"given"`
	GivenTotal    int                    `json:"given_total"`
	Finished      []w7APINPCQuestItemOut `json:"finished"`
	FinishedTotal int                    `json:"finished_total"`
	Layers        []string               `json:"layers"`
}

type w7APIRawItem struct {
	ID    int64
	Count int64
	Kind  string
}

type w7APIRawRep struct {
	Faction int64
	Amount  float64
}

type w7APINPCRawRow struct {
	Property string
	EntityID string
	Layer    string
}

func w7APIRewardFormatCopper(c int64) string {
	if c <= 0 {
		return "0 copper"
	}
	gold := c / 10000
	silver := (c % 10000) / 100
	copper := c % 100
	parts := make([]string, 0, 3)
	if gold > 0 {
		parts = append(parts, fmt.Sprintf("%d gold", gold))
	}
	if silver > 0 {
		parts = append(parts, fmt.Sprintf("%d silver", silver))
	}
	if copper > 0 {
		parts = append(parts, fmt.Sprintf("%d copper", copper))
	}
	return strings.Join(parts, ", ")
}

func w7APIRewardCommaInt(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		if neg {
			return "-" + s
		}
		return s
	}
	var b strings.Builder
	lead := len(s) % 3
	if lead == 0 {
		lead = 3
	}
	b.WriteString(s[:lead])
	for i := lead; i < len(s); i += 3 {
		b.WriteByte(',')
		b.WriteString(s[i : i+3])
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

func w7APIRewardMoneyText(m int64) string {
	if m > 0 {
		return "Money reward: " + w7APIRewardFormatCopper(m)
	}
	if m < 0 {
		abs := -m
		return "Turn-in cost: " + w7APIRewardFormatCopper(abs) + " (" + w7APIRewardCommaInt(abs) + " copper)"
	}
	return ""
}

func w7APIRewardFormatAmount(amount float64) string {
	s := strconv.FormatFloat(amount, 'f', -1, 64)
	if amount >= 0 {
		return "+" + s
	}
	return s
}

func w7APIRewardUnmarshalArray(raw string, out any) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "null" {
		return false
	}
	if err := json.Unmarshal([]byte(trimmed), out); err == nil {
		return true
	}
	var inner string
	if err := json.Unmarshal([]byte(trimmed), &inner); err == nil {
		if err := json.Unmarshal([]byte(strings.TrimSpace(inner)), out); err == nil {
			return true
		}
	}
	return false
}

func w7APIRewardJSONInt64(raw json.RawMessage) (int64, bool) {
	var n int64
	if err := json.Unmarshal(raw, &n); err == nil {
		return n, true
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil {
		return int64(f), true
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		v, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		return v, err == nil
	}
	return 0, false
}

func w7APIRewardJSONFloat64(raw json.RawMessage) (float64, bool) {
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil {
		return f, true
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		return v, err == nil
	}
	return 0, false
}

func w7APIRewardDecodeItems(raw string) (received, choices []w7APIRawItem) {
	received = make([]w7APIRawItem, 0)
	choices = make([]w7APIRawItem, 0)
	var elems []json.RawMessage
	if !w7APIRewardUnmarshalArray(raw, &elems) {
		return received, choices
	}
	for _, el := range elems {
		var obj struct {
			ID    *int64 `json:"id"`
			Kind  string `json:"kind"`
			Count *int64 `json:"count"`
		}
		if err := json.Unmarshal(el, &obj); err != nil || obj.ID == nil || *obj.ID <= 0 {
			continue
		}
		count := int64(1)
		if obj.Count != nil {
			count = *obj.Count
		}
		entry := w7APIRawItem{ID: *obj.ID, Count: count, Kind: obj.Kind}
		if entry.Kind == "choice" {
			choices = append(choices, entry)
		} else {
			received = append(received, entry)
		}
	}
	return received, choices
}

func w7APIRewardDecodeRep(raw string) []w7APIRawRep {
	out := make([]w7APIRawRep, 0)
	var elems []json.RawMessage
	if !w7APIRewardUnmarshalArray(raw, &elems) {
		return out
	}
	for _, el := range elems {
		var m map[string]json.RawMessage
		if err := json.Unmarshal(el, &m); err == nil && m != nil {
			fRaw, fOK := m["faction"]
			aRaw, aOK := m["amount"]
			if !fOK || !aOK {
				continue
			}
			fid, ok1 := w7APIRewardJSONInt64(fRaw)
			amt, ok2 := w7APIRewardJSONFloat64(aRaw)
			if ok1 && ok2 && fid > 0 {
				out = append(out, w7APIRawRep{Faction: fid, Amount: amt})
			}
			continue
		}
		var pair []json.RawMessage
		if err := json.Unmarshal(el, &pair); err == nil && len(pair) >= 2 {
			fid, ok1 := w7APIRewardJSONInt64(pair[0])
			amt, ok2 := w7APIRewardJSONFloat64(pair[1])
			if ok1 && ok2 && fid > 0 {
				out = append(out, w7APIRawRep{Faction: fid, Amount: amt})
			}
		}
	}
	return out
}

func w7APIRewardItemLabel(id, count int64, name string, linkOK bool) string {
	suffix := ""
	if count > 1 {
		suffix = fmt.Sprintf(" × %d", count)
	}
	if linkOK && strings.TrimSpace(name) != "" {
		return "[" + strings.TrimSpace(name) + "]" + suffix
	}
	return "Item #" + strconv.FormatInt(id, 10) + suffix
}

func w7APIRepLabel(fid int64, amount float64, name string, linkOK bool) string {
	prefix := w7APIRewardFormatAmount(amount) + " "
	if linkOK && strings.TrimSpace(name) != "" {
		return prefix + "[" + strings.TrimSpace(name) + "]"
	}
	return strings.TrimSpace(prefix) + " Faction #" + strconv.FormatInt(fid, 10)
}

func w7APIBuildQuestRewardsFromData(byProp map[string]oracle2.FieldRow, itemNames map[string]string, itemExists map[string]bool, facNames map[string]string, facExists map[string]bool) w7APIQuestRewardsOut {
	out := w7APIQuestRewardsOut{
		Received:    make([]w7APIRewardItemOut, 0),
		Choices:     make([]w7APIRewardItemOut, 0),
		MoneyText:   "",
		Reputation:  make([]w7APIRepOut, 0),
		Layers:      make([]string, 0),
	}
	layerSet := make(map[string]bool)
	addLayer := func(l string) {
		l = strings.TrimSpace(l)
		if l != "" && !layerSet[l] {
			layerSet[l] = true
			out.Layers = append(out.Layers, l)
		}
	}

	if r, ok := byProp["item_rewards"]; ok {
		addLayer(r.Layer)
		rec, ch := w7APIRewardDecodeItems(r.ValueJSON)
		for _, it := range rec {
			idStr := strconv.FormatInt(it.ID, 10)
			out.Received = append(out.Received, w7APIRewardItemOut{
				ID:    it.ID,
				Count: it.Count,
				Label: w7APIRewardItemLabel(it.ID, it.Count, itemNames[idStr], itemExists[idStr]),
			})
		}
		for _, it := range ch {
			idStr := strconv.FormatInt(it.ID, 10)
			out.Choices = append(out.Choices, w7APIRewardItemOut{
				ID:    it.ID,
				Count: it.Count,
				Label: w7APIRewardItemLabel(it.ID, it.Count, itemNames[idStr], itemExists[idStr]),
			})
		}
	}
	if r, ok := byProp["money"]; ok {
		raw, okStr := oracle2.DecodeJSONString(strings.TrimSpace(r.ValueJSON))
		if okStr {
			if m, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); err == nil {
				mc := m
				out.MoneyCopper = &mc
				out.MoneyText = w7APIRewardMoneyText(m)
				if out.MoneyText != "" {
					addLayer(r.Layer)
				}
			}
		}
	}
	if r, ok := byProp["reputation_rewards"]; ok {
		addLayer(r.Layer)
		for _, rr := range w7APIRewardDecodeRep(r.ValueJSON) {
			fidStr := strconv.FormatInt(rr.Faction, 10)
			out.Reputation = append(out.Reputation, w7APIRepOut{
				FactionID: rr.Faction,
				Amount:    rr.Amount,
				Label:     w7APIRepLabel(rr.Faction, rr.Amount, facNames[fidStr], facExists[fidStr]),
			})
		}
	}
	sort.Strings(out.Layers)
	return out
}

func w7APIFetchRewardNamesAndExists(ctx context.Context, pool *pgxpool.Pool, itemIDs, facIDs []string) (itemNames map[string]string, itemExists map[string]bool, facNames map[string]string, facExists map[string]bool, err error) {
	itemNames = make(map[string]string)
	itemExists = make(map[string]bool)
	facNames = make(map[string]string)
	facExists = make(map[string]bool)
	if pool == nil || (len(itemIDs) == 0 && len(facIDs) == 0) {
		return itemNames, itemExists, facNames, facExists, nil
	}
	if itemIDs == nil {
		itemIDs = []string{}
	}
	if facIDs == nil {
		facIDs = []string{}
	}
	rows, err := pool.Query(ctx, `
SELECT e.kind, e.id, COALESCE(v.value_json #>> '{}', '')
  FROM public.entities e
  LEFT JOIN public.v_field_provenance v
    ON v.kind = e.kind AND v.entity_id = e.id
   AND ((e.kind = 'item' AND v.property = 'name') OR (e.kind = 'faction' AND v.property = 'name'))
 WHERE (e.kind = 'item' AND e.id = ANY($1))
    OR (e.kind = 'faction' AND e.id = ANY($2))`, itemIDs, facIDs)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, id, name string
		if err := rows.Scan(&kind, &id, &name); err != nil {
			return nil, nil, nil, nil, err
		}
		switch kind {
		case "item":
			itemExists[id] = true
			itemNames[id] = name
		case "faction":
			facExists[id] = true
			facNames[id] = name
		}
	}
	return itemNames, itemExists, facNames, facExists, rows.Err()
}

func w7APIBuildQuestRewards(ctx context.Context, pool *pgxpool.Pool, byProp map[string]oracle2.FieldRow) (w7APIQuestRewardsOut, error) {
	itemSet := make(map[string]bool)
	facSet := make(map[string]bool)
	if r, ok := byProp["item_rewards"]; ok {
		rec, ch := w7APIRewardDecodeItems(r.ValueJSON)
		for _, it := range append(append([]w7APIRawItem{}, rec...), ch...) {
			itemSet[strconv.FormatInt(it.ID, 10)] = true
		}
	}
	if r, ok := byProp["reputation_rewards"]; ok {
		for _, rr := range w7APIRewardDecodeRep(r.ValueJSON) {
			facSet[strconv.FormatInt(rr.Faction, 10)] = true
		}
	}
	itemIDs := make([]string, 0, len(itemSet))
	for id := range itemSet {
		itemIDs = append(itemIDs, id)
	}
	facIDs := make([]string, 0, len(facSet))
	for id := range facSet {
		facIDs = append(facIDs, id)
	}
	itemNames, itemExists, facNames, facExists, err := w7APIFetchRewardNamesAndExists(ctx, pool, itemIDs, facIDs)
	if err != nil {
		return w7APIQuestRewardsOut{}, err
	}
	return w7APIBuildQuestRewardsFromData(byProp, itemNames, itemExists, facNames, facExists), nil
}

func w7APINPCQuestSelectIDs(allIDs []string, limit int) (shown []int64, total int) {
	nums := make([]int64, 0, len(allIDs))
	seen := make(map[int64]bool, len(allIDs))
	for _, s := range allIDs {
		n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		if err != nil || seen[n] {
			continue
		}
		seen[n] = true
		nums = append(nums, n)
	}
	sort.Slice(nums, func(i, j int) bool { return nums[i] < nums[j] })
	total = len(nums)
	if limit > 0 && len(nums) > limit {
		nums = nums[:limit]
	}
	return nums, total
}

func w7APINPCQuestBuildFromRows(rows []w7APINPCRawRow, titles map[string]string) w7APINPCQuestsOut {
	givenRaw := make([]string, 0)
	finRaw := make([]string, 0)
	layerSet := make(map[string]bool)
	for _, r := range rows {
		switch r.Property {
		case "givers":
			givenRaw = append(givenRaw, r.EntityID)
		case "finishers":
			finRaw = append(finRaw, r.EntityID)
		}
		if l := strings.TrimSpace(r.Layer); l != "" {
			layerSet[l] = true
		}
	}
	layers := make([]string, 0, len(layerSet))
	for l := range layerSet {
		layers = append(layers, l)
	}
	sort.Strings(layers)

	givenIDs, givenTotal := w7APINPCQuestSelectIDs(givenRaw, w7APINPCQuestCap)
	finIDs, finTotal := w7APINPCQuestSelectIDs(finRaw, w7APINPCQuestCap)

	buildItems := func(ids []int64) []w7APINPCQuestItemOut {
		out := make([]w7APINPCQuestItemOut, 0, len(ids))
		for _, id := range ids {
			idStr := strconv.FormatInt(id, 10)
			title := titles[idStr]
			if title == "" {
				title = fmt.Sprintf("Quest #%d", id)
			}
			out = append(out, w7APINPCQuestItemOut{ID: id, Title: title})
		}
		return out
	}
	return w7APINPCQuestsOut{
		Given:         buildItems(givenIDs),
		GivenTotal:    givenTotal,
		Finished:      buildItems(finIDs),
		FinishedTotal: finTotal,
		Layers:        layers,
	}
}

func w7APINPCQuestTitleIDs(rows []w7APINPCRawRow) []string {
	givenRaw := make([]string, 0)
	finRaw := make([]string, 0)
	for _, r := range rows {
		if r.Property == "givers" {
			givenRaw = append(givenRaw, r.EntityID)
		} else if r.Property == "finishers" {
			finRaw = append(finRaw, r.EntityID)
		}
	}
	gIDs, _ := w7APINPCQuestSelectIDs(givenRaw, w7APINPCQuestCap)
	fIDs, _ := w7APINPCQuestSelectIDs(finRaw, w7APINPCQuestCap)
	set := make(map[string]bool)
	for _, id := range append(append([]int64{}, gIDs...), fIDs...) {
		set[strconv.FormatInt(id, 10)] = true
	}
	out := make([]string, 0, len(set))
	for s := range set {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func w7APINPCQuestFetch(ctx context.Context, pool *pgxpool.Pool, npcIDStr string) (w7APINPCQuestsOut, error) {
	out := w7APINPCQuestsOut{
		Given:    make([]w7APINPCQuestItemOut, 0),
		Finished: make([]w7APINPCQuestItemOut, 0),
		Layers:   make([]string, 0),
	}
	npcID, err := strconv.ParseInt(npcIDStr, 10, 64)
	if err != nil || npcID < 0 {
		return out, nil
	}
	if pool == nil {
		return out, nil
	}
	paramJSON, err := json.Marshal([]map[string]any{{"id": npcID, "kind": "npc"}})
	if err != nil {
		return out, err
	}
	rows, err := pool.Query(ctx, `
SELECT property, entity_id, COALESCE(layer, '')
  FROM public.v_field_provenance
 WHERE kind = 'quest' AND property = ANY($1) AND value_json @> $2::jsonb`,
		[]string{"givers", "finishers"}, string(paramJSON))
	if err != nil {
		return out, err
	}
	rawRows := make([]w7APINPCRawRow, 0)
	for rows.Next() {
		var r w7APINPCRawRow
		if err := rows.Scan(&r.Property, &r.EntityID, &r.Layer); err != nil {
			rows.Close()
			return out, err
		}
		rawRows = append(rawRows, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}
	titleIDs := w7APINPCQuestTitleIDs(rawRows)
	titles := make(map[string]string, len(titleIDs))
	if len(titleIDs) > 0 {
		tRows, err := pool.Query(ctx, `
SELECT entity_id, COALESCE(value_json #>> '{}', '')
  FROM public.v_field_provenance
 WHERE kind = 'quest' AND property = 'title' AND entity_id = ANY($1)`, titleIDs)
		if err != nil {
			return out, err
		}
		defer tRows.Close()
		for tRows.Next() {
			var id, title string
			if err := tRows.Scan(&id, &title); err != nil {
				return out, err
			}
			titles[id] = title
		}
		if err := tRows.Err(); err != nil {
			return out, err
		}
	}
	return w7APINPCQuestBuildFromRows(rawRows, titles), nil
}

func w7APILivePool(ctx context.Context, store Store) *pgxpool.Pool {
	switch s := store.(type) {
	case livePGStore:
		if s.pool != nil {
			return s.pool
		}
	case *livePGStore:
		if s != nil && s.pool != nil {
			return s.pool
		}
	}
	return platform.PoolFromContext(ctx)
}

func w7APIAttachQuestOrNPCFields(ctx context.Context, store Store, kind, id string, rows []oracle2.FieldRow, fields map[string]any) {
	if fields == nil {
		return
	}
	pool := w7APILivePool(ctx, store)
	switch kind {
	case "quest":
		byProp := make(map[string]oracle2.FieldRow, len(rows))
		for _, r := range rows {
			byProp[r.Property] = r
		}
		if pool != nil {
			if lr, lm, lerr := oracle2.QueryLedgerQuestRewards(ctx, pool, id); lerr == nil && (len(lr) > 0 || lm != nil) {
				byProp = oracle2.MergeLedgerQuestRewardsByProp(byProp, lr, lm)
			}
		}
		qr, err := w7APIBuildQuestRewards(ctx, pool, byProp)
		if err != nil {
			return
		}
		fields["quest_rewards"] = qr
	case "npc":
		nq, err := w7APINPCQuestFetch(ctx, pool, id)
		if err != nil {
			return
		}
		fields["npc_quests"] = nq
	}
}
