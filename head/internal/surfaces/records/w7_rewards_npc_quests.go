package records

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// W7 additive record sections: Quest rewards on /quests/{id} and Quests given /
// turn-ins on /npcs/{id}. Values come from winning v_field_provenance rows (the
// same rows served by page fields and /api/v1 fields), labels are computed once
// so HTML <li> inner text matches JSON label byte-for-byte, and links are only
// emitted for IDs verified present in public.entities (so they never 404).

const w7NPCQuestLinkCap = 50

type W7RewardItemVM struct {
	ID       int64
	Count    int64
	Label    string
	Href     string
	LinkText string
}

type W7ReputationVM struct {
	FactionID int64
	Amount    float64
	Label     string
	Href      string
	Prefix    string
	LinkText  string
}

type W7QuestRewardsVM struct {
	Received      []W7RewardItemVM
	Choices       []W7RewardItemVM
	HasMoney      bool
	MoneyCopper   int64
	MoneyKind     string
	MoneyText     string
	Reputation    []W7ReputationVM
	HasAnyContent bool
	Caption       string
}

type W7NPCQuestItemVM struct {
	ID    int64
	Title string
}

type W7NPCQuestsVM struct {
	Given             []W7NPCQuestItemVM
	GivenTotal        int
	GivenCountText    string
	Finished          []W7NPCQuestItemVM
	FinishedTotal     int
	FinishedCountText string
	Caption           string
}

type w7RewardRawItem struct {
	ID    int64
	Count int64
	Kind  string
}

type w7RewardRawRep struct {
	Faction int64
	Amount  float64
}

type w7NPCRawRow struct {
	Property string
	EntityID string
	Layer    string
}

// w7FormatCopper formats a non-negative copper amount as WoW currency units,
// omitting zero units (0 -> "0 copper", 6600 -> "66 silver", 10000 -> "1 gold",
// 175 -> "1 silver, 75 copper").
func w7FormatCopper(c int64) string {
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

func w7CommaInt(n int64) string {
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

// w7RewardMoneyText returns the exact money_text shared by HTML and API, or ""
// when money is literal zero (not shown).
func w7RewardMoneyText(m int64) string {
	if m > 0 {
		return "Money reward: " + w7FormatCopper(m)
	}
	if m < 0 {
		abs := -m
		return "Turn-in cost: " + w7FormatCopper(abs) + " (" + w7CommaInt(abs) + " copper)"
	}
	return ""
}

func w7RewardFormatAmount(amount float64) string {
	s := strconv.FormatFloat(amount, 'f', -1, 64)
	if amount >= 0 {
		return "+" + s
	}
	return s
}

func w7RewardUnmarshalArray(raw string, out any) bool {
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

func w7RewardJSONInt64(raw json.RawMessage) (int64, bool) {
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

func w7RewardJSONFloat64(raw json.RawMessage) (float64, bool) {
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

func w7RewardDecodeItems(raw string) (received, choices []w7RewardRawItem) {
	received = make([]w7RewardRawItem, 0)
	choices = make([]w7RewardRawItem, 0)
	var elems []json.RawMessage
	if !w7RewardUnmarshalArray(raw, &elems) {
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
		entry := w7RewardRawItem{ID: *obj.ID, Count: count, Kind: obj.Kind}
		if entry.Kind == "choice" {
			choices = append(choices, entry)
		} else {
			// kind "item" (and any non-choice kind) groups into You receive.
			received = append(received, entry)
		}
	}
	return received, choices
}

func w7RewardDecodeRep(raw string) []w7RewardRawRep {
	out := make([]w7RewardRawRep, 0)
	var elems []json.RawMessage
	if !w7RewardUnmarshalArray(raw, &elems) {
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
			fid, ok1 := w7RewardJSONInt64(fRaw)
			amt, ok2 := w7RewardJSONFloat64(aRaw)
			if ok1 && ok2 && fid > 0 {
				out = append(out, w7RewardRawRep{Faction: fid, Amount: amt})
			}
			continue
		}
		var pair []json.RawMessage
		if err := json.Unmarshal(el, &pair); err == nil && len(pair) >= 2 {
			fid, ok1 := w7RewardJSONInt64(pair[0])
			amt, ok2 := w7RewardJSONFloat64(pair[1])
			if ok1 && ok2 && fid > 0 {
				out = append(out, w7RewardRawRep{Faction: fid, Amount: amt})
			}
		}
	}
	return out
}

func w7RewardItemVMFromRaw(it w7RewardRawItem, names map[string]string, exists map[string]bool) W7RewardItemVM {
	idStr := strconv.FormatInt(it.ID, 10)
	suffix := ""
	if it.Count > 1 {
		suffix = fmt.Sprintf(" × %d", it.Count)
	}
	if exists[idStr] && strings.TrimSpace(names[idStr]) != "" {
		bracket := "[" + strings.TrimSpace(names[idStr]) + "]"
		return W7RewardItemVM{
			ID:       it.ID,
			Count:    it.Count,
			Label:    bracket + suffix,
			Href:     "/items/" + idStr,
			LinkText: bracket,
		}
	}
	return W7RewardItemVM{
		ID:    it.ID,
		Count: it.Count,
		Label: "Item #" + idStr + suffix,
	}
}

func w7ReputationVMFromRaw(r w7RewardRawRep, names map[string]string, exists map[string]bool) W7ReputationVM {
	fidStr := strconv.FormatInt(r.Faction, 10)
	amtPrefix := w7RewardFormatAmount(r.Amount) + " "
	if exists[fidStr] && strings.TrimSpace(names[fidStr]) != "" {
		bracket := "[" + strings.TrimSpace(names[fidStr]) + "]"
		return W7ReputationVM{
			FactionID: r.Faction,
			Amount:    r.Amount,
			Label:     amtPrefix + bracket,
			Href:      "/factions/" + fidStr,
			Prefix:    amtPrefix,
			LinkText:  bracket,
		}
	}
	return W7ReputationVM{
		FactionID: r.Faction,
		Amount:    r.Amount,
		Label:     strings.TrimSpace(amtPrefix) + " Faction #" + fidStr,
	}
}

func w7RewardAddLayer(layers *[]string, set map[string]bool, l string) {
	l = strings.TrimSpace(l)
	if l != "" && !set[l] {
		set[l] = true
		*layers = append(*layers, l)
	}
}

// w7BuildQuestRewardsFromData is the pure builder for Quest rewards shared by
// prod (after batch existence/name lookup) and hermetic unit tests.
func w7BuildQuestRewardsFromData(byProp map[string]oracle2.FieldRow, itemNames map[string]string, itemExists map[string]bool, facNames map[string]string, facExists map[string]bool) *W7QuestRewardsVM {
	vm := &W7QuestRewardsVM{
		Received:   make([]W7RewardItemVM, 0),
		Choices:    make([]W7RewardItemVM, 0),
		Reputation: make([]W7ReputationVM, 0),
	}
	layerSet := make(map[string]bool)
	layers := make([]string, 0)
	captionParts := make([]string, 0, 3)

	if r, ok := byProp["item_rewards"]; ok {
		w7RewardAddLayer(&layers, layerSet, r.Layer)
		captionParts = append(captionParts, "item_rewards "+r.Layer)
		rec, ch := w7RewardDecodeItems(r.ValueJSON)
		for _, it := range rec {
			vm.Received = append(vm.Received, w7RewardItemVMFromRaw(it, itemNames, itemExists))
		}
		for _, it := range ch {
			vm.Choices = append(vm.Choices, w7RewardItemVMFromRaw(it, itemNames, itemExists))
		}
	}
	if r, ok := byProp["money"]; ok {
		raw, okStr := oracle2.DecodeJSONString(strings.TrimSpace(r.ValueJSON))
		if okStr {
			if m, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); err == nil {
				vm.MoneyCopper = m
				vm.MoneyText = w7RewardMoneyText(m)
				if vm.MoneyText != "" {
					vm.HasMoney = true
					if m < 0 {
						vm.MoneyKind = "cost"
					} else {
						vm.MoneyKind = "reward"
					}
					w7RewardAddLayer(&layers, layerSet, r.Layer)
					captionParts = append(captionParts, "money "+r.Layer)
				}
			}
		}
	}
	if r, ok := byProp["reputation_rewards"]; ok {
		repRaw := w7RewardDecodeRep(r.ValueJSON)
		if len(repRaw) > 0 || strings.TrimSpace(r.ValueJSON) != "" {
			w7RewardAddLayer(&layers, layerSet, r.Layer)
			captionParts = append(captionParts, "reputation_rewards "+r.Layer)
		}
		for _, rr := range repRaw {
			vm.Reputation = append(vm.Reputation, w7ReputationVMFromRaw(rr, facNames, facExists))
		}
	}
	vm.HasAnyContent = vm.HasMoney || len(vm.Received) > 0 || len(vm.Choices) > 0 || len(vm.Reputation) > 0
	if len(captionParts) > 0 {
		vm.Caption = "Sources: " + strings.Join(captionParts, " · ")
	}
	return vm
}

func w7RewardCollectLookupIDs(byProp map[string]oracle2.FieldRow) (itemIDs, facIDs []string) {
	itemSet := make(map[string]bool)
	facSet := make(map[string]bool)
	if r, ok := byProp["item_rewards"]; ok {
		rec, ch := w7RewardDecodeItems(r.ValueJSON)
		for _, it := range append(append([]w7RewardRawItem{}, rec...), ch...) {
			itemSet[strconv.FormatInt(it.ID, 10)] = true
		}
	}
	if r, ok := byProp["reputation_rewards"]; ok {
		for _, rr := range w7RewardDecodeRep(r.ValueJSON) {
			facSet[strconv.FormatInt(rr.Faction, 10)] = true
		}
	}
	itemIDs = make([]string, 0, len(itemSet))
	for id := range itemSet {
		itemIDs = append(itemIDs, id)
	}
	facIDs = make([]string, 0, len(facSet))
	for id := range facSet {
		facIDs = append(facIDs, id)
	}
	return itemIDs, facIDs
}

// w7FetchRewardNamesAndExists batch-verifies item/faction existence against
// public.entities (exact table queried by /items/{id} and /factions/{id} routes)
// and reads winning display names from v_field_provenance.
func w7FetchRewardNamesAndExists(ctx context.Context, pool *pgxpool.Pool, itemIDs, facIDs []string) (itemNames map[string]string, itemExists map[string]bool, facNames map[string]string, facExists map[string]bool, err error) {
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

// w7BuildQuestRewardsVM best-effort builds the Quest rewards section VM; a
// failed lookup returns nil so the optional section is omitted (never a 500).
func w7BuildQuestRewardsVM(ctx context.Context, byProp map[string]oracle2.FieldRow, pool *pgxpool.Pool) *W7QuestRewardsVM {
	itemIDs, facIDs := w7RewardCollectLookupIDs(byProp)
	itemNames, itemExists, facNames, facExists, err := w7FetchRewardNamesAndExists(ctx, pool, itemIDs, facIDs)
	if err != nil {
		return nil
	}
	return w7BuildQuestRewardsFromData(byProp, itemNames, itemExists, facNames, facExists)
}

// w7NPCQuestNumericSort returns IDs parsed as int64 sorted ascending and unique
// per property, capped to limit for display, plus the full count.
func w7NPCQuestSelectIDs(allIDs []string, limit int) (shown []int64, total int) {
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

// w7BuildNPCQuestsFromRows is the pure builder for NPC quests given / turn-ins.
func w7BuildNPCQuestsFromRows(rows []w7NPCRawRow, titles map[string]string) *W7NPCQuestsVM {
	givenRaw := make([]string, 0)
	finRaw := make([]string, 0)
	layerSet := make(map[string]bool)
	layers := make([]string, 0)
	givenLayers := make(map[string]bool)
	finLayers := make(map[string]bool)

	for _, r := range rows {
		switch r.Property {
		case "givers":
			givenRaw = append(givenRaw, r.EntityID)
			if l := strings.TrimSpace(r.Layer); l != "" {
				givenLayers[l] = true
			}
		case "finishers":
			finRaw = append(finRaw, r.EntityID)
			if l := strings.TrimSpace(r.Layer); l != "" {
				finLayers[l] = true
			}
		}
	}
	for l := range givenLayers {
		layerSet[l] = true
	}
	for l := range finLayers {
		layerSet[l] = true
	}
	for l := range layerSet {
		layers = append(layers, l)
	}
	sort.Strings(layers)

	givenIDs, givenTotal := w7NPCQuestSelectIDs(givenRaw, w7NPCQuestLinkCap)
	finIDs, finTotal := w7NPCQuestSelectIDs(finRaw, w7NPCQuestLinkCap)

	buildItems := func(ids []int64) []W7NPCQuestItemVM {
		out := make([]W7NPCQuestItemVM, 0, len(ids))
		for _, id := range ids {
			idStr := strconv.FormatInt(id, 10)
			title := titles[idStr]
			if title == "" {
				title = fmt.Sprintf("Quest #%d", id)
			}
			out = append(out, W7NPCQuestItemVM{ID: id, Title: title})
		}
		return out
	}
	givenItems := buildItems(givenIDs)
	finItems := buildItems(finIDs)

	countText := func(shown, total int, noun string) string {
		if total == 0 {
			return ""
		}
		return fmt.Sprintf("Showing %d of %d %s", shown, total, noun)
	}
	captionParts := make([]string, 0, 2)
	if len(givenLayers) > 0 {
		ls := make([]string, 0, len(givenLayers))
		for l := range givenLayers {
			ls = append(ls, l)
		}
		sort.Strings(ls)
		captionParts = append(captionParts, "givers "+strings.Join(ls, ", "))
	}
	if len(finLayers) > 0 {
		ls := make([]string, 0, len(finLayers))
		for l := range finLayers {
			ls = append(ls, l)
		}
		sort.Strings(ls)
		captionParts = append(captionParts, "finishers "+strings.Join(ls, ", "))
	}
	caption := ""
	if len(captionParts) > 0 {
		caption = "Sources: " + strings.Join(captionParts, " · ")
	}

	return &W7NPCQuestsVM{
		Given:             givenItems,
		GivenTotal:        givenTotal,
		GivenCountText:    countText(len(givenItems), givenTotal, "quests given"),
		Finished:          finItems,
		FinishedTotal:     finTotal,
		FinishedCountText: countText(len(finItems), finTotal, "turn-in quests"),
		Caption:           caption,
	}
}

func w7NPCQuestTitleIDs(rows []w7NPCRawRow) []string {
	givenRaw := make([]string, 0)
	finRaw := make([]string, 0)
	for _, r := range rows {
		if r.Property == "givers" {
			givenRaw = append(givenRaw, r.EntityID)
		} else if r.Property == "finishers" {
			finRaw = append(finRaw, r.EntityID)
		}
	}
	gIDs, _ := w7NPCQuestSelectIDs(givenRaw, w7NPCQuestLinkCap)
	fIDs, _ := w7NPCQuestSelectIDs(finRaw, w7NPCQuestLinkCap)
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

func w7FetchNPCQuestVM(ctx context.Context, pool *pgxpool.Pool, npcIDStr string) (*W7NPCQuestsVM, error) {
	vm := &W7NPCQuestsVM{
		Given:    make([]W7NPCQuestItemVM, 0),
		Finished: make([]W7NPCQuestItemVM, 0),
	}
	npcID, err := strconv.ParseInt(npcIDStr, 10, 64)
	if err != nil || npcID < 0 {
		return vm, nil
	}
	if pool == nil {
		return vm, nil
	}
	paramJSON, err := json.Marshal([]map[string]any{{"id": npcID, "kind": "npc"}})
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `
SELECT property, entity_id, COALESCE(layer, '')
  FROM public.v_field_provenance
 WHERE kind = 'quest' AND property = ANY($1) AND value_json @> $2::jsonb`,
		[]string{"givers", "finishers"}, string(paramJSON))
	if err != nil {
		return nil, err
	}
	rawRows := make([]w7NPCRawRow, 0)
	for rows.Next() {
		var r w7NPCRawRow
		if err := rows.Scan(&r.Property, &r.EntityID, &r.Layer); err != nil {
			rows.Close()
			return nil, err
		}
		rawRows = append(rawRows, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	titleIDs := w7NPCQuestTitleIDs(rawRows)
	titles := make(map[string]string, len(titleIDs))
	if len(titleIDs) > 0 {
		tRows, err := pool.Query(ctx, `
SELECT entity_id, COALESCE(value_json #>> '{}', '')
  FROM public.v_field_provenance
 WHERE kind = 'quest' AND property = 'title' AND entity_id = ANY($1)`, titleIDs)
		if err != nil {
			return nil, err
		}
		defer tRows.Close()
		for tRows.Next() {
			var id, title string
			if err := tRows.Scan(&id, &title); err != nil {
				return nil, err
			}
			titles[id] = title
		}
		if err := tRows.Err(); err != nil {
			return nil, err
		}
	}
	return w7BuildNPCQuestsFromRows(rawRows, titles), nil
}
