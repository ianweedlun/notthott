package askengine

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Ask Excellence Wave 1: natural intent routing and structured views.
// All lookups are deterministic and read-only over winning v_field_provenance
// rows (via Store.GetRecord and the optional excellenceQuerier interface).
// Optional secondary interface keeps the frozen Store interface untouched so
// pre-existing fake stores in tests continue to compile.

const (
	questRewardsIntent    = "quest.rewards"
	questMoneyIntent      = "quest.money"
	zoneLevelIntent       = "zone.level"
	npcQuestsGivenIntent  = "npc.quests_given"
	spellOverviewIntent   = "spell.overview"
	questOverviewIntent   = "quest.overview"
	npcQuestLinkCapW1     = 50
	maxTitleVariantsForQR = 40
)

type fieldPropRow struct {
	Value  any
	Layer  string
	Build  string
	Source string
}

type zoneLevelRow struct {
	ID         int64
	Name       string
	LevelRange map[string]any
	Layer      string
	Build      string
}

type excellenceQuerier interface {
	BatchEntityProps(ctx context.Context, kind string, ids []int64, props []string) (map[int64]map[string]fieldPropRow, error)
	ExactNameEntityIDs(ctx context.Context, kind, prop, name string) ([]int64, error)
	NPCQuestRefIDs(ctx context.Context, npcID int64, property string) ([]int64, error)
	ZoneLevelRowsByName(ctx context.Context, name string) ([]zoneLevelRow, error)
}

var (
	questRewardsPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^what\s+are\s+the\s+rewards?\s+(?:for|from)\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^rewards?\s+(?:for|of)\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^what\s+do\s+i\s+get\s+(?:from|for)\s+quest\s+(.+?)\s*[?.!]*$`),
		// Wave 2: explicit quest ID / quest-rewards phrasings only (never bare
		// faction names like "Hydraxian Waterlords", which stay reputation).
		regexp.MustCompile(`(?i)^what\s+rewards\s+does\s+quest\s+#?(\d+)\s+give\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^what\s+rewards\s+do\s+i\s+get\s+from\s+(quest\s+#?\d+)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^what\s+do\s+i\s+get\s+for\s+completing\s+(.+?)\s*[?.!]*$`),
	}
	questCostPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^how\s+much\s+(?:gold|money)\s+(?:does|do)\s+(.+?)\s+cost\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^what\s+does\s+(.+?)\s+cost\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^how\s+much\s+does\s+it\s+cost\s+to\s+(?:turn\s+in\s+)?(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^cost\s+of\s+quest\s+(.+?)\s*[?.!]*$`),
		// Wave 2: cost phrasings with no mana/rage/flight travel cue (routePatterns
		// already ran at step 4). Target `turn-in for 8906` cleaned in questMoneyAnswer.
		regexp.MustCompile(`(?i)^how\s+much\s+does\s+(.+?)\s+cost\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^how\s+much\s+gold\s+do\s+i\s+need\s+for\s+(.+?)\s*[?.!]*$`),
	}
	npcQuestsGivenPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^what\s+quests?\s+(?:does|do)\s+(.+?)\s+give\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^quests?\s+given\s+by\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^quests?\s+from\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^what\s+quests?\s+(?:does|do)\s+(.+?)\s+(?:starts?|offers?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^quests?\s+by\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^quests?\s+(.+?)\s+(?:gives?|offers?)\s*[?.!]*$`),
	}
	itemGetPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^where\s+can\s+i\s+get\s+(.+?)\s*[?.!]*$`),
	}
	itemGetIDPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^how\s+do\s+i\s+get\s+item\s+#?(\d+)\s*\??$`),
	}
	spellOverviewRe = regexp.MustCompile(`(?i)^what\s+is\s+spell\s+#?(\d+)\s*\??$`)
	rankSubtextRe   = regexp.MustCompile(`(?i)^rank\s+(\d+)$`)
	leadingQuestRe  = regexp.MustCompile(`(?i)^quest\s+`)
	questOrItemIDRe = regexp.MustCompile(`(?i)\b(?:item|spell|quest|npc|object)\s*#?\d+\b`)
)

func exInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case int:
		return int64(x), true
	case int8:
		return int64(x), true
	case int16:
		return int64(x), true
	case int32:
		return int64(x), true
	case int64:
		return x, true
	case uint64:
		return int64(x), true
	case float64:
		return int64(x), true
	case float32:
		return int64(x), true
	case json.Number:
		n, err := x.Int64()
		return n, err == nil
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n, err == nil
	default:
		return 0, false
	}
}

func exFloat64(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	default:
		if n, ok := exInt64(v); ok {
			return float64(n), true
		}
		return 0, false
	}
}

func exStr(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// exRawArray accepts a decoded []any, a JSON-encoded string, or a double-encoded
// JSON string (the world:questie statement encoder sometimes double-encodes).
func exRawArray(v any) []any {
	if v == nil {
		return nil
	}
	switch x := v.(type) {
	case []any:
		return x
	case string:
		trim := strings.TrimSpace(x)
		if trim == "" || trim == "null" {
			return nil
		}
		var arr []any
		if err := json.Unmarshal([]byte(trim), &arr); err == nil {
			return arr
		}
		var inner string
		if err := json.Unmarshal([]byte(trim), &inner); err == nil {
			if err := json.Unmarshal([]byte(strings.TrimSpace(inner)), &arr); err == nil {
				return arr
			}
		}
		return nil
	case []map[string]any:
		out := make([]any, len(x))
		for i, m := range x {
			out[i] = m
		}
		return out
	default:
		return nil
	}
}

// Money formatting ported byte-for-byte from W7-A records/apiv1 formatters so
// Ask strings match /quests/{id} and /api/v1/quests/{id} 100%.
func exFormatCopper(c int64) string {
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

func exCommaInt(n int64) string {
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

func exQuestMoneyText(m int64) string {
	if m > 0 {
		return "Money reward: " + exFormatCopper(m)
	}
	if m < 0 {
		abs := -m
		return "Turn-in cost: " + exFormatCopper(abs) + " (" + exCommaInt(abs) + " copper)"
	}
	return ""
}

func exRepAmount(amount float64) string {
	s := strconv.FormatFloat(amount, 'f', -1, 64)
	if amount >= 0 {
		return "+" + s
	}
	return s
}

type exRawRewardItem struct {
	ID    int64
	Kind  string
	Count *int64
}

func exParseItemRewards(raw any) []exRawRewardItem {
	arr := exRawArray(raw)
	out := make([]exRawRewardItem, 0, len(arr))
	for _, el := range arr {
		m, ok := el.(map[string]any)
		if !ok || m == nil {
			continue
		}
		id, ok := exInt64(m["id"])
		if !ok || id <= 0 {
			continue
		}
		kind := exStr(m["kind"])
		var count *int64
		if cRaw, present := m["count"]; present && cRaw != nil {
			if c, ok := exInt64(cRaw); ok {
				cCopy := c
				count = &cCopy
			}
		}
		out = append(out, exRawRewardItem{ID: id, Kind: kind, Count: count})
	}
	return out
}

type exRawRepReward struct {
	FactionID int64
	Amount    float64
}

func exParseRepRewards(raw any) []exRawRepReward {
	arr := exRawArray(raw)
	out := make([]exRawRepReward, 0, len(arr))
	for _, el := range arr {
		switch m := el.(type) {
		case map[string]any:
			fid, ok1 := exInt64(m["faction"])
			amt, ok2 := exFloat64(m["amount"])
			if ok1 && ok2 && fid > 0 {
				out = append(out, exRawRepReward{FactionID: fid, Amount: amt})
			}
		case []any:
			if len(m) >= 2 {
				fid, ok1 := exInt64(m[0])
				amt, ok2 := exFloat64(m[1])
				if ok1 && ok2 && fid > 0 {
					out = append(out, exRawRepReward{FactionID: fid, Amount: amt})
				}
			}
		}
	}
	return out
}

func batchPropsOrGet(ctx context.Context, store Store, kind string, ids []int64, props []string) map[int64]map[string]fieldPropRow {
	if len(ids) == 0 {
		return map[int64]map[string]fieldPropRow{}
	}
	if q, ok := store.(excellenceQuerier); ok {
		if res, err := q.BatchEntityProps(ctx, kind, ids, props); err == nil {
			return res
		}
	}
	// Fallback for simple in-memory fakes that only implement Store.
	out := make(map[int64]map[string]fieldPropRow, len(ids))
	for _, id := range ids {
		rec, err := store.GetRecord(ctx, kind, id)
		if err != nil || rec == nil {
			continue
		}
		m := make(map[string]fieldPropRow, len(props))
		for _, p := range props {
			if v, exists := rec.Fields[p]; exists {
				m[p] = fieldPropRow{Value: v, Layer: rec.Layer, Build: rec.Build}
			}
		}
		out[id] = m
	}
	return out
}

func exactIDsByNameProp(ctx context.Context, store Store, kind, prop, name string) []int64 {
	name = cleanExTarget(name)
	if name == "" {
		return nil
	}
	if q, ok := store.(excellenceQuerier); ok {
		if ids, err := q.ExactNameEntityIDs(ctx, kind, prop, name); err == nil {
			return dedupeSortedIDs(ids)
		}
	}
	recs, err := store.SearchRecordsByName(ctx, kind, name)
	if err != nil {
		return nil
	}
	var ids []int64
	for _, r := range recs {
		rn := r.Name
		if v, ok := r.Fields[prop].(string); ok && v != "" {
			rn = v
		}
		if strings.EqualFold(strings.TrimSpace(rn), name) {
			ids = append(ids, r.ID)
		}
	}
	return dedupeSortedIDs(ids)
}

func dedupeSortedIDs(ids []int64) []int64 {
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if len(out) == 0 || out[len(out)-1] != id {
			out = append(out, id)
		}
	}
	return out
}

func cleanExTarget(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "\"“”")
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, "?!.")
	return strings.TrimSpace(s)
}

func exCandidatesForQuests(ctx context.Context, store Store, ids []int64) []Candidate {
	ids = dedupeSortedIDs(ids)
	if len(ids) > maxTitleVariantsForQR*3 {
		ids = ids[:maxTitleVariantsForQR*3]
	}
	props := batchPropsOrGet(ctx, store, "quest", ids, []string{"title", "level"})
	out := make([]Candidate, 0, len(ids))
	for _, id := range ids {
		p := props[id]
		name := exStr(p["title"].Value)
		if name == "" {
			name = fmt.Sprintf("Quest %d", id)
		}
		c := Candidate{Kind: "quest", ID: id, Name: name, Href: kindHref("quest", id)}
		if lv, ok := exInt64(p["level"].Value); ok {
			lvCopy := lv
			c.ItemLevel = &lvCopy
		}
		out = append(out, c)
	}
	return out
}

func exSuggestRecords(ctx context.Context, store Store, kind, frag string) []Candidate {
	frag = cleanExTarget(frag)
	if frag == "" || len([]rune(frag)) < 3 {
		return nil
	}
	recs, err := store.SearchRecordsByName(ctx, kind, frag)
	if err != nil || len(recs) == 0 {
		return nil
	}
	sort.SliceStable(recs, func(i, j int) bool {
		di, dj := isDeprecatedName(recs[i].Name), isDeprecatedName(recs[j].Name)
		if di != dj {
			return !di
		}
		return recs[i].ID < recs[j].ID
	})
	out := make([]Candidate, 0, 3)
	for _, r := range recs {
		if isDeprecatedName(r.Name) {
			continue
		}
		out = append(out, Candidate{Kind: kind, ID: r.ID, Name: r.Name, Href: kindHref(kind, r.ID)})
		if len(out) == 3 {
			break
		}
	}
	return out
}

// resolveQuestTarget resolves a numeric quest reference or exact quest title.
// Returns (singleRec, allExactTitleIDs, hasExplicitID). When allExactTitleIDs
// has >1 entries, the title names multiple quest variants.
func resolveQuestTarget(ctx context.Context, store Store, raw string) (*RecordData, []int64, bool) {
	clean := cleanExTarget(raw)
	if clean == "" {
		return nil, nil, false
	}
	if ids := extractIDs(clean, "quest"); len(ids) > 0 {
		rec, _ := store.GetRecord(ctx, "quest", ids[0])
		return rec, nil, true
	}
	if bid, ok := bareID(clean); ok {
		rec, _ := store.GetRecord(ctx, "quest", bid)
		return rec, nil, true
	}
	title := leadingQuestRe.ReplaceAllString(clean, "")
	title = cleanExTarget(title)
	ids := exactIDsByNameProp(ctx, store, "quest", "title", title)
	if len(ids) == 1 {
		rec, _ := store.GetRecord(ctx, "quest", ids[0])
		if rec != nil {
			return rec, ids, false
		}
	}
	return nil, ids, false
}

func newExView(mode, alt, provLayer string, rows []map[string]any, capN int) *ViewPayload {
	if rows == nil {
		rows = []map[string]any{}
	}
	if capN < len(rows) {
		capN = len(rows)
	}
	if capN == 0 {
		capN = 50
	}
	prov := []string{}
	if provLayer != "" {
		prov = []string{provLayer}
	}
	v := &ViewPayload{
		Kind:       "dungeon_level", // existing OpenAPI AskDungeonView kind; Mode refines shape
		Mode:       mode,
		Alt:        alt,
		TotalMatch: intPtr(len(rows)),
		Cap:        capN,
		Rows:       rows,
		Provenance: prov,
		Gaps:       []GapEntry{},
	}
	normalizeView(v)
	return v
}

func firstNonEmptyLayer(rec *RecordData) string {
	if rec == nil {
		return ""
	}
	if len(rec.Layers) > 0 && rec.Layers[0].Layer != "" {
		l := rec.Layers[0].Layer
		if rec.Layers[0].Build != "" {
			return l + " (" + rec.Layers[0].Build + ")"
		}
		return l
	}
	if len(rec.Provenance) > 0 {
		return rec.Provenance[0]
	}
	return ""
}

// ---------------------------------------------------------------- quest.rewards

func questRewardsAnswer(ctx context.Context, store Store, rawTarget string) Response {
	target := cleanExTarget(rawTarget)
	rec, ids, _ := resolveQuestTarget(ctx, store, target)
	if rec == nil {
		if len(ids) > 1 {
			cands := exCandidatesForQuests(ctx, store, ids)
			return Response{
				Status:     "ambiguous",
				Intent:     questRewardsIntent,
				Reason:     "quest_title_ambiguous",
				Candidates: cands,
			}
		}
		titleFrag := leadingQuestRe.ReplaceAllString(target, "")
		return Response{
			Status:      "not_found",
			Intent:      questRewardsIntent,
			Reason:      "quest_not_found",
			Suggestions: exSuggestRecords(ctx, store, "quest", titleFrag),
		}
	}

	title := rec.Name
	if title == "" {
		title = exStr(rec.Fields["title"])
	}
	if title == "" {
		title = fmt.Sprintf("Quest %d", rec.ID)
	}
	itemRaw := rec.Fields["item_rewards"]
	moneyRaw := rec.Fields["money"]
	repRaw := rec.Fields["reputation_rewards"]
	if q, ok := store.(excellenceQuerier); ok {
		if b, err := q.BatchEntityProps(ctx, "quest", []int64{rec.ID}, []string{"item_rewards", "money", "reputation_rewards"}); err == nil && len(b[rec.ID]) > 0 {
			if v, present := b[rec.ID]["item_rewards"]; present {
				itemRaw = v.Value
			}
			if v, present := b[rec.ID]["money"]; present {
				moneyRaw = v.Value
			}
			if v, present := b[rec.ID]["reputation_rewards"]; present {
				repRaw = v.Value
			}
		}
	}

	rawItems := exParseItemRewards(itemRaw)
	money, hasMoneyVal := exInt64(moneyRaw)
	moneyText := ""
	moneyKind := ""
	if hasMoneyVal {
		moneyText = exQuestMoneyText(money)
		if money < 0 {
			moneyKind = "cost"
		} else if money > 0 {
			moneyKind = "reward"
		}
	}
	rawReps := exParseRepRewards(repRaw)

	// ONE batch query for all reward item metadata, ONE for faction names.
	itemIDs := make([]int64, 0, len(rawItems))
	for _, ri := range rawItems {
		itemIDs = append(itemIDs, ri.ID)
	}
	itemProps := batchPropsOrGet(ctx, store, "item", itemIDs, []string{"name", "icon_id", "quality", "quality_id"})
	factionIDs := make([]int64, 0, len(rawReps))
	for _, rr := range rawReps {
		factionIDs = append(factionIDs, rr.FactionID)
	}
	facProps := batchPropsOrGet(ctx, store, "faction", factionIDs, []string{"name"})

	rows := make([]map[string]any, 0, len(rawItems)+len(rawReps)+1)
	fixedCount, choiceCount := 0, 0
	headlineItems := make([]string, 0, 3)
	for _, ri := range rawItems {
		grp, grpLabel, kindLabel := "received", "You receive", "fixed"
		if ri.Kind == "choice" {
			grp, grpLabel, kindLabel = "choice", "Choose one", "choice"
			choiceCount++
		} else {
			fixedCount++
		}
		ip := itemProps[ri.ID]
		iname := exStr(ip["name"].Value)
		var iconID *int64
		if ic, ok := exInt64(ip["icon_id"].Value); ok && ic > 0 {
			icCopy := ic
			iconID = &icCopy
		}
		var qualID *int64
		if qv, ok := exInt64(ip["quality"].Value); ok {
			qc := qv
			qualID = &qc
		} else if qv, ok := exInt64(ip["quality_id"].Value); ok {
			qc := qv
			qualID = &qc
		}
		labelBase := iname
		if labelBase == "" {
			labelBase = fmt.Sprintf("Item #%d", ri.ID)
		}
		displayCount := ""
		if ri.Count != nil && *ri.Count > 1 {
			displayCount = fmt.Sprintf(" × %d", *ri.Count)
		}
		if len(headlineItems) < 3 && ri.Kind != "choice" {
			headlineItems = append(headlineItems, labelBase+displayCount)
		}
		var hrefVal any
		if iname != "" {
			hrefVal = kindHref("item", ri.ID)
		}
		var countVal any
		if ri.Count != nil {
			countVal = *ri.Count
		}
		rows = append(rows, map[string]any{
			"row_type":    "item",
			"group":       grp,
			"group_label": grpLabel,
			"item_id":     ri.ID,
			"id":          ri.ID,
			"name":        iname,
			"kind":        kindLabel,
			"count":       countVal,
			"icon_id":     i64PtrAny(iconID),
			"quality_id":  i64PtrAny(qualID),
			"href":        hrefVal,
		})
	}
	if moneyText != "" {
		rows = append(rows, map[string]any{
			"row_type":     "money",
			"money_text":   moneyText,
			"money_kind":   moneyKind,
			"money_copper": money,
		})
	}
	for _, rr := range rawReps {
		fn := exStr(facProps[rr.FactionID]["name"].Value)
		fLabel := fmt.Sprintf("Faction #%d", rr.FactionID)
		if fn != "" {
			fLabel = fn
		}
		prefix := exRepAmount(rr.Amount)
		rows = append(rows, map[string]any{
			"row_type":     "reputation",
			"faction_id":   rr.FactionID,
			"faction_name": fn,
			"amount":       rr.Amount,
			"prefix":       prefix,
			"label":        prefix + " [" + fLabel + "]",
			"href":         kindHref("faction", rr.FactionID),
		})
	}

	var headline string
	switch {
	case len(headlineItems) > 0:
		headline = strings.Join(headlineItems, ", ")
		if moneyText != "" {
			headline += "; " + moneyText
		}
	case moneyText != "":
		headline = moneyText
	case len(rawReps) > 0:
		headline = "reputation: " + exRepAmount(rawReps[0].Amount) + " on faction #" + strconv.FormatInt(rawReps[0].FactionID, 10)
		if fn := exStr(facProps[rawReps[0].FactionID]["name"].Value); fn != "" {
			headline = "reputation: " + exRepAmount(rawReps[0].Amount) + " " + fn
		}
	default:
		headline = "no item or money rewards recorded"
	}

	fields := map[string]any{
		"title":          title,
		"fixed_count":    fixedCount,
		"choice_count":   choiceCount,
		"rep_count":      len(rawReps),
		"reward_summary": headline,
	}
	if lv, ok := exInt64(rec.Fields["level"]); ok {
		fields["level"] = lv
	}
	if moneyText != "" {
		fields["money_text"] = moneyText
		if moneyKind != "" {
			fields["money_kind"] = moneyKind
		}
	}

	provLayer := firstNonEmptyLayer(rec)
	alt := "Rewards for " + title
	if len(alt) > 220 {
		alt = alt[:220]
	}
	view := newExView("quest_rewards", alt, provLayer, rows, 100)
	view.Provenance = append([]string(nil), rec.Provenance...)

	return Response{
		Status:     "answered",
		Intent:     questRewardsIntent,
		Entity:     &Entity{Kind: "quest", ID: rec.ID, Name: title, Href: kindHref("quest", rec.ID)},
		Fields:     fields,
		View:       view,
		Provenance: rec.Provenance,
		Layers:     rec.Layers,
		Build:      rec.Build,
	}
}

func questRewardsHeadline(resp Response) (string, string) {
	title := "Quest"
	if resp.Entity != nil && resp.Entity.Name != "" {
		title = resp.Entity.Name
	} else if s := exStr(resp.Fields["title"]); s != "" {
		title = s
	}
	summary := exStr(resp.Fields["reward_summary"])
	if summary == "" {
		summary = "see recorded reward rows"
	}
	main := "Rewards for " + title + ": " + summary
	fc := int(exInt64OrZero(resp.Fields["fixed_count"]))
	cc := int(exInt64OrZero(resp.Fields["choice_count"]))
	rc := int(exInt64OrZero(resp.Fields["rep_count"]))
	body := fmt.Sprintf("%d fixed item reward(s), %d choice item reward(s), %d reputation reward entr(y/ies).", fc, cc, rc)
	if mt := exStr(resp.Fields["money_text"]); mt != "" {
		body += " " + mt + "."
	}
	if fc+cc == 0 {
		body += " No item rewards are recorded for this quest; only recorded rewards are listed."
	}
	if mt := exStr(resp.Fields["money_text"]); fc+cc == 0 && mt == "" {
		body += " No money reward or turn-in cost is recorded either."
	}
	if len(resp.Provenance) > 0 {
		body += " Source layers: " + strings.Join(resp.Provenance, ", ") + "."
	}
	return main, body
}

func i64PtrAny(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}

func exInt64OrZero(v any) int64 {
	n, _ := exInt64(v)
	return n
}

// ---------------------------------------------------------------- quest.money

func questMoneyAnswer(ctx context.Context, store Store, rawTarget string) Response {
	target := cleanQuestMoneySubject(cleanExTarget(rawTarget))
	rec, ids, _ := resolveQuestTarget(ctx, store, target)
	if rec == nil && len(ids) == 0 {
		titleFrag := leadingQuestRe.ReplaceAllString(target, "")
		return Response{
			Status:      "not_found",
			Intent:      questMoneyIntent,
			Reason:      "quest_not_found",
			Suggestions: exSuggestRecords(ctx, store, "quest", titleFrag),
		}
	}
	if rec != nil && (len(ids) <= 1) {
		return questMoneySingle(ctx, store, rec)
	}
	// Multiple quest IDs share the exact title: aggregate by money value in one batch.
	if len(ids) == 1 {
		if r2, err := store.GetRecord(ctx, "quest", ids[0]); err == nil && r2 != nil {
			return questMoneySingle(ctx, store, r2)
		}
	}
	if len(ids) > 60 {
		ids = ids[:60]
	}
	props := batchPropsOrGet(ctx, store, "quest", ids, []string{"title", "level", "money"})
	// Group by money value (non-zero only).
	countsByMoney := make(map[int64]int)
	moneyByID := make(map[int64]int64)
	for _, id := range ids {
		m, ok := exInt64(props[id]["money"].Value)
		if !ok || m == 0 {
			continue
		}
		moneyByID[id] = m
		countsByMoney[m]++
	}
	// Pick dominant negative money first, else dominant positive.
	negBest, posBest := int64(0), int64(0)
	negN, posN := 0, 0
	for m, n := range countsByMoney {
		if m < 0 && (n > negN || (n == negN && (negBest == 0 || m < negBest))) {
			negBest, negN = m, n
		}
		if m > 0 && (n > posN || (n == posN && (posBest == 0 || m < posBest))) {
			posBest, posN = m, n
		}
	}
	chosenMoney := negBest
	status, reason := "answered", ""
	if chosenMoney == 0 {
		chosenMoney = posBest
		status = "partial"
		reason = "quest_money_reward_not_cost"
	}
	title := exStr(props[ids[0]]["title"].Value)
	if title == "" {
		title = "Quest"
	}
	rows := make([]map[string]any, 0, len(ids))
	matched := 0
	for _, id := range ids {
		m := moneyByID[id]
		include := false
		if chosenMoney < 0 && m == chosenMoney {
			include = true
		} else if chosenMoney > 0 && status == "partial" && m == chosenMoney {
			include = true
		} else if chosenMoney == 0 && m == 0 {
			include = true
		}
		if !include {
			continue
		}
		matched++
		var mText any
		if mt := exQuestMoneyText(m); mt != "" {
			mText = mt
		}
		var lvVal any
		if lv, ok := exInt64(props[id]["level"].Value); ok {
			lvVal = lv
		}
		rows = append(rows, map[string]any{
			"row_type":   "quest",
			"quest_id":   id,
			"id":         id,
			"title":      title,
			"level":      lvVal,
			"href":       kindHref("quest", id),
			"money_text": mText,
		})
	}
	fields := map[string]any{
		"title":       title,
		"match_count": matched,
		"cost_status": status,
	}
	if chosenMoney != 0 {
		fields["money"] = chosenMoney
		fields["money_text"] = exQuestMoneyText(chosenMoney)
	}
	prov := ""
	layersSeen := map[string]bool{}
	for _, id := range ids {
		if l := props[id]["money"].Layer; l != "" && !layersSeen[l] {
			layersSeen[l] = true
			if prov != "" {
				prov += ", "
			}
			prov += l
		}
	}
	if prov == "" {
		prov = firstNonEmptyLayer(rec)
	}
	alt := "Money details for " + title
	if len(alt) > 220 {
		alt = alt[:220]
	}
	view := newExView("quest_money", alt, prov, rows, maxIntW1(50, len(rows)))
	resp := Response{
		Status: status,
		Intent: questMoneyIntent,
		Reason: reason,
		Fields: fields,
		View:   view,
	}
	if matched == 1 && len(rows) == 1 {
		qid, _ := exInt64(rows[0]["quest_id"])
		resp.Entity = &Entity{Kind: "quest", ID: qid, Name: title, Href: kindHref("quest", qid)}
	}
	return resp
}

func maxIntW1(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func questMoneySingle(ctx context.Context, store Store, rec *RecordData) Response {
	title := rec.Name
	if title == "" {
		title = exStr(rec.Fields["title"])
	}
	if title == "" {
		title = fmt.Sprintf("Quest %d", rec.ID)
	}
	m, _ := exInt64(rec.Fields["money"])
	moneyText := exQuestMoneyText(m)
	provLayer := firstNonEmptyLayer(rec)
	fields := map[string]any{"title": title, "money": m, "match_count": 1}
	row := map[string]any{
		"row_type":     "money",
		"quest_id":     rec.ID,
		"title":        title,
		"href":         kindHref("quest", rec.ID),
		"money_copper": m,
	}
	resp := Response{
		Intent:     questMoneyIntent,
		Entity:     &Entity{Kind: "quest", ID: rec.ID, Name: title, Href: kindHref("quest", rec.ID)},
		Provenance: rec.Provenance,
		Layers:     rec.Layers,
		Build:      rec.Build,
	}
	switch {
	case m < 0:
		resp.Status = "answered"
		fields["money_text"] = moneyText
		fields["money_kind"] = "cost"
		row["money_text"] = moneyText
		row["money_kind"] = "cost"
	case m > 0:
		resp.Status = "partial"
		resp.Reason = "quest_money_reward_not_cost"
		fields["money_text"] = moneyText
		fields["money_kind"] = "reward"
		row["money_text"] = moneyText
		row["money_kind"] = "reward"
	default:
		resp.Status = "partial"
		resp.Reason = "quest_money_not_recorded"
	}
	fieldsList := []map[string]any{row}
	resp.Fields = fields
	resp.View = newExView("quest_money", "Money details for "+title, provLayer, fieldsList, 10)
	return resp
}

func questMoneyHeadline(resp Response) (string, string) {
	title := exStr(resp.Fields["title"])
	if title == "" && resp.Entity != nil {
		title = resp.Entity.Name
	}
	if title == "" {
		title = "Quest"
	}
	m := exInt64OrZero(resp.Fields["money"])
	mt := exStr(resp.Fields["money_text"])
	matches := int(exInt64OrZero(resp.Fields["match_count"]))
	switch {
	case m < 0:
		main := mt
		body := fmt.Sprintf("%s (quest #%d", title, firstMoneyQuestID(resp))
		if matches > 1 {
			body += fmt.Sprintf(" and %d matching quest variants sharing this cost", matches-1)
		}
		body += ") requires this turn-in cost (money = " + strconv.FormatInt(m, 10) + " copper)."
		return main, body
	case m > 0:
		main := "No turn-in cost recorded (money reward: " + exFormatCopper(m) + ")"
		body := fmt.Sprintf("%s pays %s as a completion money reward rather than requiring a turn-in payment.", title, exFormatCopper(m))
		if matches > 1 {
			body += fmt.Sprintf(" Applies to %d matching quest variants with this reward.", matches)
		}
		return main, body
	default:
		main := "No turn-in cost or money reward recorded for " + title
		body := "No money value is recorded for this quest; missing data is never treated as zero cost."
		return main, body
	}
}

func firstMoneyQuestID(resp Response) int64 {
	if resp.Entity != nil && resp.Entity.ID != 0 {
		return resp.Entity.ID
	}
	if resp.View != nil {
		for _, r := range resp.View.Rows {
			if id, ok := exInt64(r["quest_id"]); ok {
				return id
			}
		}
	}
	return 0
}

func moneyLayerSummary(resp Response) string {
	if resp.View != nil && len(resp.View.Provenance) > 0 {
		return strings.Join(resp.View.Provenance, ", ")
	}
	if len(resp.Provenance) > 0 {
		return strings.Join(resp.Provenance, ", ")
	}
	return ""
}

// ---------------------------------------------------------------- zone.level

func zoneLevelFallback(ctx context.Context, store Store, target string) *Response {
	q, ok := store.(excellenceQuerier)
	if !ok {
		return nil
	}
	target = cleanExTarget(target)
	if target == "" {
		return nil
	}
	// Wave 2: optional leading "The " is tolerated on BOTH sides so a stripped
	// pattern capture ("Barrens") still matches zone.name "The Barrens" (and
	// never substring zones like "Southern Barrens").
	normKey := func(s string) string {
		s = strings.ToLower(strings.TrimSpace(s))
		s = strings.TrimSpace(wave2ZoneThePrefixRe.ReplaceAllString(s, ""))
		return s
	}
	wantNorm := normKey(target)
	tryNames := []string{target}
	if strings.HasPrefix(strings.ToLower(target), "the ") {
		tryNames = append(tryNames, wave2ZoneThePrefixRe.ReplaceAllString(target, ""))
	} else {
		tryNames = append(tryNames, "The "+target)
	}
	var zrows []zoneLevelRow
	for _, nm := range tryNames {
		rows, err := q.ZoneLevelRowsByName(ctx, nm)
		if err != nil {
			continue
		}
		for _, zr := range rows {
			if normKey(zr.Name) == wantNorm {
				zrows = append(zrows, zr)
			}
		}
		if len(zrows) > 0 {
			break
		}
	}
	if len(zrows) == 0 {
		return nil
	}
	type enrichedZone struct {
		row        zoneLevelRow
		min, max   int64
		hasBand    bool
		method     string
		methodName string
	}
	enriched := make([]enrichedZone, 0, len(zrows))
	for _, zr := range zrows {
		ez := enrichedZone{row: zr}
		if zr.LevelRange != nil {
			mn, ok1 := exInt64(zr.LevelRange["min"])
			mx, ok2 := exInt64(zr.LevelRange["max"])
			if ok1 && ok2 && mn > 0 && mx >= mn {
				ez.min, ez.max, ez.hasBand = mn, mx, true
			}
			ez.method = exStr(zr.LevelRange["method"])
		}
		ez.methodName = exZoneMethodLabel(ez.method)
		enriched = append(enriched, ez)
	}
	sort.SliceStable(enriched, func(i, j int) bool {
		if enriched[i].hasBand != enriched[j].hasBand {
			return enriched[i].hasBand
		}
		return enriched[i].row.ID < enriched[j].row.ID
	})
	ch := enriched[0]
	name := ch.row.Name
	if name == "" {
		name = target
	}
	provStr := ch.row.Layer
	if provStr != "" && ch.row.Build != "" {
		provStr = provStr + " (" + ch.row.Build + ")"
	}
	ent := &Entity{Kind: "zone", ID: ch.row.ID, Name: name, Href: kindHref("zone", ch.row.ID)}
	rowMap := map[string]any{
		"row_type":     "zone_level",
		"zone_id":      ch.row.ID,
		"id":           ch.row.ID,
		"name":         name,
		"method":       ch.method,
		"method_label": ch.methodName,
		"layer":        ch.row.Layer,
		"href":         kindHref("zone", ch.row.ID),
	}
	fields := map[string]any{
		"zone_name":    name,
		"zone_id":      ch.row.ID,
		"method":       ch.method,
		"method_label": ch.methodName,
	}
	if ch.hasBand {
		rowMap["min_level"] = ch.min
		rowMap["max_level"] = ch.max
		rowMap["level_range"] = fmt.Sprintf("%d-%d", ch.min, ch.max)
		fields["min_level"] = ch.min
		fields["max_level"] = ch.max
		fields["level_range_text"] = fmt.Sprintf("%d-%d", ch.min, ch.max)
	}
	view := newExView("zone_level", fmt.Sprintf("%s level range", name), provStr, []map[string]any{rowMap}, 10)
	resp := &Response{
		Status: "answered",
		Intent: zoneLevelIntent,
		Entity: ent,
		Fields: fields,
		View:   view,
	}
	if provStr != "" {
		resp.Provenance = []string{provStr}
	}
	if !ch.hasBand {
		resp.Status = "partial"
		resp.Reason = "zone_level_not_recorded"
	}
	return resp
}

func exZoneMethodLabel(method string) string {
	switch method {
	case "anchor_forever":
		return "Forever zone anchor"
	case "anchor_wiki":
		return "Warcraft Wiki level anchor"
	case "derived_quest_levels":
		return "Derived quest levels"
	case "":
		return "method not recorded"
	default:
		return strings.ReplaceAll(method, "_", " ")
	}
}

func zoneLevelHeadline(resp Response) (string, string) {
	name := "Zone"
	var zid int64
	if resp.Entity != nil {
		name = resp.Entity.Name
		zid = resp.Entity.ID
	} else if s := exStr(resp.Fields["zone_name"]); s != "" {
		name = s
	}
	mn, hasMin := exInt64(resp.Fields["min_level"])
	mx, hasMax := exInt64(resp.Fields["max_level"])
	ml := exStr(resp.Fields["method_label"])
	m := exStr(resp.Fields["method"])
	if hasMin && hasMax {
		main := fmt.Sprintf("%s: levels %d–%d", name, mn, mx)
		body := fmt.Sprintf("%s (zone %d) level range %d-%d (levels %d–%d); method: %s (%s).", name, zid, mn, mx, mn, mx, ml, m)
		return main, body
	}
	main := name + " — level range not recorded"
	body := fmt.Sprintf("Zone %d (%s) exists in the held zone layer, but no positive level_range band is recorded for it (reason: zone_level_not_recorded). No dungeon level was substituted.", zid, name)
	return main, body
}

// ---------------------------------------------------------------- npc.quests_given

func npcQuestsGivenAnswer(ctx context.Context, store Store, rawTarget string) Response {
	q, ok := store.(excellenceQuerier)
	target := cleanExTarget(rawTarget)
	target = leadingNPCWordRe.ReplaceAllString(target, "")
	target = cleanExTarget(target)
	npcIDs := exactIDsByNameProp(ctx, store, "npc", "name", target)
	if len(npcIDs) == 0 {
		return Response{
			Status:      "not_found",
			Intent:      npcQuestsGivenIntent,
			Reason:      "npc_not_found",
			Suggestions: exSuggestRecords(ctx, store, "npc", target),
		}
	}
	if !ok {
		return Response{
			Status: "partial",
			Intent: npcQuestsGivenIntent,
			Reason: "npc_quests_layer_unavailable",
			Entity: &Entity{Kind: "npc", ID: npcIDs[0], Name: target, Href: kindHref("npc", npcIDs[0])},
			Fields: map[string]any{"npc_name": target, "given_total": 0, "finished_total": 0, "layer_note": "givers/finishers batch lookup not available on this store"},
		}
	}
	type npcPick struct {
		id     int64
		givers []int64
		finish []int64
	}
	limitNPCs := len(npcIDs)
	if limitNPCs > 8 {
		limitNPCs = 8
	}
	picks := make([]npcPick, 0, limitNPCs)
	for i := 0; i < limitNPCs; i++ {
		g, err1 := q.NPCQuestRefIDs(ctx, npcIDs[i], "givers")
		f, err2 := q.NPCQuestRefIDs(ctx, npcIDs[i], "finishers")
		if err1 != nil || err2 != nil {
			continue
		}
		picks = append(picks, npcPick{id: npcIDs[i], givers: dedupeSortedIDs(g), finish: dedupeSortedIDs(f)})
	}
	if len(picks) == 0 {
		return Response{
			Status: "partial",
			Intent: npcQuestsGivenIntent,
			Reason: "npc_quests_layer_unavailable",
			Entity: &Entity{Kind: "npc", ID: npcIDs[0], Name: target, Href: kindHref("npc", npcIDs[0])},
			Fields: map[string]any{"npc_name": target, "given_total": 0, "finished_total": 0, "layer_note": "givers/finishers lookup failed"},
		}
	}
	sort.SliceStable(picks, func(i, j int) bool {
		if len(picks[i].givers) != len(picks[j].givers) {
			return len(picks[i].givers) > len(picks[j].givers)
		}
		if len(picks[i].finish) != len(picks[j].finish) {
			return len(picks[i].finish) > len(picks[j].finish)
		}
		return picks[i].id < picks[j].id
	})
	pick := picks[0]
	npcName := target
	if rec, err := store.GetRecord(ctx, "npc", pick.id); err == nil && rec != nil {
		if rec.Name != "" {
			npcName = rec.Name
		}
	}

	allIDs := append(append([]int64{}, pick.givers...), pick.finish...)
	qProps := batchPropsOrGet(ctx, store, "quest", dedupeSortedIDs(allIDs), []string{"title", "level", "givers", "finishers"})
	rows := make([]map[string]any, 0, minW1(len(pick.givers), npcQuestLinkCapW1)+minW1(len(pick.finish), npcQuestLinkCapW1))
	givenTotal := len(pick.givers)
	finishTotal := len(pick.finish)
	addRows := func(list []int64, rowType string) {
		shown := list
		if len(shown) > npcQuestLinkCapW1 {
			shown = shown[:npcQuestLinkCapW1]
		}
		for _, qid := range shown {
			p := qProps[qid]
			title := exStr(p["title"].Value)
			dispTitle := title
			if dispTitle == "" {
				dispTitle = fmt.Sprintf("Quest %d", qid)
			}
			var lvVal any
			if lv, ok := exInt64(p["level"].Value); ok {
				lvVal = lv
			}
			rows = append(rows, map[string]any{
				"row_type":       rowType,
				"quest_id":       qid,
				"id":             qid,
				"title":          dispTitle,
				"level":          lvVal,
				"href":           kindHref("quest", qid),
				"given_total":    givenTotal,
				"finished_total": finishTotal,
			})
		}
	}
	addRows(pick.givers, "given")
	addRows(pick.finish, "finished")

	relLabelSet := map[string]bool{}
	relNameSet := map[string]bool{}
	qidSeen := map[int64]bool{}
	for _, r := range rows {
		qid, ok := exInt64(r["id"])
		if !ok || qidSeen[qid] {
			continue
		}
		qidSeen[qid] = true
		qp := qProps[qid]
		for _, prop := range []string{"givers", "finishers"} {
			fp := qp[prop]
			if fp.Layer == "" {
				continue
			}
			label := fp.Layer
			if fp.Build != "" {
				label = fmt.Sprintf("%s (%s)", fp.Layer, fp.Build)
			}
			relLabelSet[label] = true
			relNameSet[fp.Layer] = true
		}
	}
	labels := []string{}
	for l := range relLabelSet {
		labels = append(labels, l)
	}
	sort.Strings(labels)
	layerNames := []string{}
	for n := range relNameSet {
		layerNames = append(layerNames, n)
	}
	sort.Strings(layerNames)
	fields := map[string]any{
		"npc_name":              npcName,
		"npc_id":                pick.id,
		"given_total":           givenTotal,
		"finished_total":        finishTotal,
		"matched_npc_records":   len(npcIDs),
		"quest_relation_layers": layerNames,
	}
	view := newExView("npc_quests", npcName+" quests", "", rows, 100)
	view.Provenance = labels
	status, reason := "answered", ""
	if givenTotal == 0 {
		status = "partial"
		reason = "npc_quests_none_recorded"
	}
	return Response{
		Status: status,
		Intent: npcQuestsGivenIntent,
		Reason: reason,
		Entity: &Entity{Kind: "npc", ID: pick.id, Name: npcName, Href: kindHref("npc", pick.id)},
		Fields: fields,
		View:   view,
	}
}

func minW1(a, b int) int {
	if a < b {
		return a
	}
	return b
}

var leadingNPCWordRe = regexp.MustCompile(`(?i)^npc\s+`)

func npcQuestsGivenHeadline(resp Response) (string, string) {
	npcName := exStr(resp.Fields["npc_name"])
	if npcName == "" && resp.Entity != nil {
		npcName = resp.Entity.Name
	}
	given := int(exInt64OrZero(resp.Fields["given_total"]))
	fin := int(exInt64OrZero(resp.Fields["finished_total"]))
	matched := int(exInt64OrZero(resp.Fields["matched_npc_records"]))
	turnIn := ""
	if exStr(resp.Fields["mode"]) == "turn_in" {
		switch {
		case resp.Reason == "npc_quests_layer_unavailable":
			turnIn = "Quest turn-in data unavailable for " + npcName
		case fin == 1:
			turnIn = npcName + ": 1 quest turn-in"
		default:
			turnIn = fmt.Sprintf("%s: %d quest turn-ins", npcName, fin)
		}
	}
	if given == 0 {
		main := "No quests given recorded for " + npcName
		if turnIn != "" {
			main = turnIn
		}
		body := fmt.Sprintf("No quests record %s as a giver; %d turn-in quest(s) recorded.", npcName, fin)
		if note := exStr(resp.Fields["layer_note"]); note != "" {
			body = note + "."
		}
		return main, body
	}
	main := fmt.Sprintf("%s gives %d quests", npcName, given)
	if turnIn != "" {
		main = turnIn
	} else if given == 1 {
		main = npcName + " gives 1 quest"
	}
	npcRelationLayerText := func(v any) string {
		var names []string
		switch lv := v.(type) {
		case []string:
			names = append(names, lv...)
		case []any:
			for _, item := range lv {
				if s, ok := item.(string); ok && s != "" {
					names = append(names, s)
				}
			}
		}
		if len(names) == 0 {
			return "held quest giver/finisher fields"
		}
		sort.Strings(names)
		return "givers/finishers layers: " + strings.Join(names, ", ")
	}
	relSrc := npcRelationLayerText(resp.Fields["quest_relation_layers"])
	body := fmt.Sprintf("%s is recorded as a giver on %d quests and as a turn-in NPC on %d quests (%s).", npcName, given, fin, relSrc)
	if given > npcQuestLinkCapW1 {
		body += fmt.Sprintf(" Showing first %d of %d given quests.", npcQuestLinkCapW1, given)
	}
	if matched > 1 {
		body += fmt.Sprintf(" %d NPC records share the name %s; the record with the most given quests (lowest NPC ID on ties) is shown.", matched, npcName)
	}
	return main, body
}

// ---------------------------------------------------------------- spell.overview & spell candidates

func spellOverviewAnswer(ctx context.Context, store Store, id int64) Response {
	rec, err := store.GetRecord(ctx, "spell", id)
	if err != nil || rec == nil {
		return spellAnswer(ctx, store, fmt.Sprintf("spell %d", id))
	}
	fields := map[string]any{}
	for _, k := range []string{"name", "subtext", "power_cost", "description"} {
		if v, ok := rec.Fields[k]; ok {
			if s, isS := v.(string); isS {
				if s != "" || k != "description" {
					fields[k] = s
				}
			} else if v != nil {
				fields[k] = fmt.Sprint(v)
			}
		}
	}
	name := rec.Name
	if name == "" {
		name = exStr(rec.Fields["name"])
	}
	fields["name"] = name
	return Response{
		Status:     "answered",
		Intent:     spellOverviewIntent,
		Entity:     &Entity{Kind: "spell", ID: rec.ID, Name: name, Href: kindHref("spell", rec.ID)},
		Fields:     fields,
		Provenance: rec.Provenance,
		Layers:     rec.Layers,
		Build:      rec.Build,
	}
}

func spellOverviewHeadline(resp Response) (string, string) {
	name := "Spell"
	var id int64
	if resp.Entity != nil {
		name = resp.Entity.Name
		id = resp.Entity.ID
	}
	main := fmt.Sprintf("%s (spell #%d)", name, id)
	if pc := exStr(resp.Fields["power_cost"]); pc != "" && !strings.Contains(pc, "$") {
		main += " — power cost: " + pc
	}
	if strings.Contains(main, "$") {
		main = fmt.Sprintf("%s (spell #%d)", name, id)
	}
	sub := exStr(resp.Fields["subtext"])
	if sub == "" {
		sub = "not recorded"
	}
	body := fmt.Sprintf("%s (spell #%d), subtext: %s. Client description and other held fields are listed below as labeled client text; unresolved template tokens are not evaluated in the headline.", name, id, sub)
	return main, body
}

func enrichAndSortSpellCandidates(ctx context.Context, store Store, cands []Candidate) []Candidate {
	if len(cands) == 0 {
		return cands
	}
	out := make([]Candidate, len(cands))
	copy(out, cands)
	ids := make([]int64, 0, len(out))
	for _, c := range out {
		ids = append(ids, c.ID)
	}
	if q, ok := store.(excellenceQuerier); ok {
		if props, err := q.BatchEntityProps(ctx, "spell", ids, []string{"subtext", "power_cost", "icon_id"}); err == nil {
			for i := range out {
				p := props[out[i].ID]
				if s := exStr(p["subtext"].Value); s != "" {
					out[i].Subtext = s
				}
				if s := exStr(p["power_cost"].Value); s != "" {
					out[i].PowerCost = s
				}
				if ic, ok := exInt64(p["icon_id"].Value); ok && ic > 0 {
					icCopy := ic
					out[i].IconID = &icCopy
				}
			}
		}
	}
	rankOf := func(c Candidate) (int, bool) {
		m := rankSubtextRe.FindStringSubmatch(strings.TrimSpace(c.Subtext))
		if m == nil {
			return 0, false
		}
		n, err := strconv.Atoi(m[1])
		if err != nil || n <= 0 {
			return 0, false
		}
		return n, true
	}
	groupOf := func(c Candidate) (int, int) {
		dep := isDeprecatedName(c.Name)
		r, ok := rankOf(c)
		if dep {
			if ok {
				return 5, r
			}
			return 6, 0
		}
		if !ok {
			return 4, 0
		}
		if r == 1 {
			return 1, r
		}
		return 2, r
	}
	sort.SliceStable(out, func(i, j int) bool {
		gi, ri := groupOf(out[i])
		gj, rj := groupOf(out[j])
		if gi != gj {
			return gi < gj
		}
		if ri != rj {
			return ri < rj
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func spellAmbiguousHeadline(resp Response) (string, string) {
	n := len(resp.Candidates)
	if n == 0 {
		return fallbackHeadline(resp)
	}
	rank1Idx := -1
	for i, c := range resp.Candidates {
		if m := rankSubtextRe.FindStringSubmatch(strings.TrimSpace(c.Subtext)); m != nil && m[1] == "1" && !isDeprecatedName(c.Name) {
			rank1Idx = i
			break
		}
	}
	if rank1Idx == -1 {
		return fallbackHeadline(resp)
	}
	r1 := resp.Candidates[rank1Idx]
	baseName := strings.TrimSpace(parenQualRe.ReplaceAllString(r1.Name, ""))
	baseName = strings.TrimSpace(strings.TrimSuffix(baseName, " DEPRECATED"))
	if r1.PowerCost != "" {
		main := fmt.Sprintf("%s — %d possible matches; Rank 1 (#%d) costs %s", baseName, n, r1.ID, r1.PowerCost)
		body := fmt.Sprintf("Spell costs differ by rank and variant. Rank 1 (#%d, %s) is listed first; %d candidate ranks/variants are listed below with rank and power cost per row so each rank can be compared explicitly.", r1.ID, r1.PowerCost, n)
		return main, body
	}
	return fmt.Sprintf("%s — %d possible matches (Rank 1: #%d)", baseName, n, r1.ID), "Candidates are ordered by rank with Rank 1 first and DEPRECATED variants last; per-rank details are shown on each row."
}

// ---------------------------------------------------------------- wrappers, item get, cross-kind, locate pin fallback

var leadingItemWordRe = regexp.MustCompile(`(?i)^item\s+`)

// tryExactItemAcquisition handles "How do I get X?" / "Where can I get X?" ONLY
// when an exact item (by numeric item ID or exact full item name) exists; on a
// non-exact name it returns ok=false so existing item.fact fallbacks (and frozen
// eval expectations) run unchanged.
func tryExactItemAcquisition(ctx context.Context, store Store, rawTarget string) (Response, bool) {
	target := cleanExTarget(rawTarget)
	if target == "" || strings.HasPrefix(strings.ToLower(target), "from ") {
		return Response{}, false
	}
	var chosen *RecordData
	if ids := extractIDs(target, "item"); len(ids) > 0 {
		if rec, err := store.GetRecord(ctx, "item", ids[0]); err == nil && rec != nil {
			chosen = rec
		}
	} else if bid, ok := bareID(target); ok {
		if rec, err := store.GetRecord(ctx, "item", bid); err == nil && rec != nil {
			chosen = rec
		}
	} else {
		name := leadingItemWordRe.ReplaceAllString(target, "")
		name = cleanExTarget(name)
		recs, err := store.SearchRecordsByName(ctx, "item", name)
		if err == nil {
			var exact []RecordData
			for _, r := range recs {
				if strings.EqualFold(strings.TrimSpace(r.Name), name) {
					exact = append(exact, r)
				}
			}
			sort.SliceStable(exact, func(i, j int) bool {
				di, dj := isDeprecatedName(exact[i].Name), isDeprecatedName(exact[j].Name)
				if di != dj {
					return !di
				}
				return exact[i].ID < exact[j].ID
			})
			if len(exact) > 0 {
				chosen = &exact[0]
			}
		}
	}
	if chosen == nil {
		return Response{}, false
	}
	// Anchor on canonical item ID so itemSourcesAnswer never fails name lookup.
	r := itemSourcesAnswer(ctx, store, fmt.Sprintf("item %d", chosen.ID))
	if r.Status == "not_found" {
		// Exact item exists: never return a generic item_not_found; surface an
		// honest item card with partial sources note instead.
		ar := answerRecord(chosen, "Tell me about item "+strconv.FormatInt(chosen.ID, 10), "item.fact")
		ar.Status = "partial"
		ar.Reason = "sources_not_recorded"
		return ar, true
	}
	return r, true
}

func crossKindQuestTitleFallback(ctx context.Context, store Store, query string, resp Response) Response {
	if resp.Status != "not_found" {
		return resp
	}
	if resp.Intent != "item.fact" && resp.Intent != "spell.fact" {
		return resp
	}
	if resp.Reason != "item_not_found" && resp.Reason != "spell_not_found" {
		return resp
	}
	lower := strings.ToLower(query)
	if questOrItemIDRe.MatchString(query) {
		return resp
	}
	if _, hasBare := bareID(query); hasBare {
		return resp
	}
	// Do not override explicit item/spell-anchored phrasings unless the query is
	// a pure conversational overview wrapper around a full exact title.
	wrapperLead := strings.HasPrefix(lower, "tell me about ") || strings.HasPrefix(lower, "show me ") ||
		strings.HasPrefix(lower, "details on ") || strings.HasPrefix(lower, "info on ") ||
		strings.HasPrefix(lower, "details about ") || strings.HasPrefix(lower, "info about ")
	if !wrapperLead && (strings.Contains(lower, "item") || strings.Contains(lower, "spell") || strings.Contains(lower, "drop")) {
		return resp
	}
	frag := cleanExTarget(nameFragment(query))
	if frag == "" || len([]rune(frag)) < 3 {
		return resp
	}
	ids := exactIDsByNameProp(ctx, store, "quest", "title", frag)
	if len(ids) != 1 {
		return resp
	}
	rec, err := store.GetRecord(ctx, "quest", ids[0])
	if err != nil || rec == nil {
		return resp
	}
	out := answerRecord(rec, query, questOverviewIntent)
	out.Entity = &Entity{Kind: "quest", ID: rec.ID, Name: rec.Name, Href: kindHref("quest", rec.ID)}
	return out
}

func questOverviewHeadline(resp Response) (string, string) {
	title := exStr(resp.Fields["title"])
	if title == "" && resp.Entity != nil {
		title = resp.Entity.Name
	}
	if title == "" {
		title = "Quest"
	}
	idStr := ""
	if resp.Entity != nil {
		idStr = fmt.Sprintf("#%d", resp.Entity.ID)
	}
	var bits []string
	if lv, ok := exInt64(resp.Fields["level"]); ok {
		bits = append(bits, fmt.Sprintf("level %d quest", lv))
	} else {
		bits = append(bits, "quest")
	}
	if zn := exStr(resp.Fields["zone_name"]); zn != "" {
		bits = append(bits, "in "+zn)
	}
	main := title + " — " + strings.Join(bits, " ")
	if idStr != "" {
		main += " (" + idStr + ")"
	}
	body := "Quest overview matched the exact quest title."
	if obj := exStr(resp.Fields["objective_text"]); obj != "" {
		obj = strings.ReplaceAll(obj, "$b", " ")
		body += " Objective: " + obj
	}
	return main, body
}

// mapLocatePinFallback converts a map_zone_not_found NPC miss (NPC exists, but no
// projected pin in held map layers) into an honest partial with the NPC record
// link. Only called from dispatch AFTER store.QueryMapLocate returns, leaving
// queryMapLocateWithDeps unit contracts untouched.
func mapLocatePinFallback(r *Response) bool {
	if r == nil || r.Status != "not_found" || r.Reason != "map_zone_not_found" {
		return false
	}
	if r.Entity == nil || r.Entity.Kind != "npc" || r.Entity.ID <= 0 {
		return false
	}
	r.Status = "partial"
	r.Reason = "map_pin_not_held"
	r.View = nil
	if r.Fields == nil {
		r.Fields = map[string]any{}
	}
	r.Fields["map_pin_status"] = "not_held"
	return true
}

func mapLocatePinPartialHeadline(resp Response) (string, string) {
	name := "NPC"
	if resp.Entity != nil && resp.Entity.Name != "" {
		name = resp.Entity.Name
	}
	main := name + " — map pin not held"
	body := fmt.Sprintf("%s exists in the NPC layer, but no projected map pin is held in the current map projection layers (reason: map_pin_not_held). Open the NPC record for its full held facts and spawn sources.", name)
	if wn := exStr(resp.Fields["withheld_note"]); wn != "" {
		body += " " + wn
	}
	return main, body
}
