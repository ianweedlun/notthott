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

// ---------------------------------------------------------------- PG-backed layers
//
// Every held-table value the Python head read is rebuilt into the PG statement
// model by the Go cookbook; the helpers here read those statement kinds.

// ---------------------------------------------------------------- trainers
type trainerExportCoverage struct {
	Trainers int `json:"trainers"`
	Spells   int `json:"spells"`
}

func (c trainerExportCoverage) description() string {
	return fmt.Sprintf("The held trainer export records services for %d trainers and %d spells; it is not a complete trainer list.", c.Trainers, c.Spells)
}

// QueryTrainersTaughtBy answers "who teaches / where do I train <spell>".
func (s *Oracle2Store) QueryTrainersTaughtBy(ctx context.Context, rec *RecordData) (*Response, error) {
	if rec == nil {
		return nil, nil
	}
	rows, layers, err := pgTrainerServiceRows(ctx, s.pool, false, rec.ID)
	if err != nil {
		return nil, err
	}
	spells, trainers, _, _, err := pgExpandTrainerLayerStats(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	entity := &Entity{Kind: "spell", ID: rec.ID, Name: rec.Name, Href: kindHref("spell", rec.ID)}
	fields := map[string]any{"trainer_export_scope": trainerExportCoverage{Trainers: trainers, Spells: spells}}
	ids := trainerNPCIDs(rows)
	if len(ids) == 0 {
		return &Response{Status: "not_found", Intent: "trainers.taught_by", Reason: "trainer_not_found", Entity: entity, Fields: fields}, nil
	}
	entities := make([]Entity, 0, len(ids))
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		name := ""
		if n, nls, nerr := pgNPCNameAny(ctx, s.pool, id); nerr == nil {
			name = n
			layers.merge(nls)
		}
		if name == "" {
			name = fmt.Sprintf("NPC %d", id)
		}
		names = append(names, name)
		entities = append(entities, Entity{Kind: "npc", ID: id, Name: name, Href: fmt.Sprintf("/npcs/%d", id)})
	}
	fields["recorded_count"] = len(ids)
	fields["trainers"] = names
	trainerRows := make([]map[string]any, 0, len(ids))
	for i, id := range ids {
		name := ""
		if i < len(names) {
			name = names[i]
		}
		trainerRows = append(trainerRows, map[string]any{
			"npc_id": id, "name": name, "href": fmt.Sprintf("/npcs/%d", id),
		})
	}
	view := &ViewPayload{
		Kind: "trainers_taught_by", Alt: fmt.Sprintf("%d recorded trainer(s) teach %s (#%d)", len(ids), rec.Name, rec.ID),
		TotalMatch: intPtr(len(ids)), Cap: 200, Rows: trainerRows,
		Provenance: layers.provenance(), Gaps: []GapEntry{},
	}
	normalizeView(view)
	view.Zone = nil
	view.ZoneCandidates = []ViewZone{}
	view.Filters = nil
	view.ByLevelBand = []ViewAreaBand{}
	view.Suggestions = []ViewAreaSuggestion{}
	return &Response{
		Status:     "answered",
		Intent:     "trainers.taught_by",
		Entity:     entity,
		Entities:   entities,
		Fields:     fields,
		View:       view,
		Provenance: layers.provenance(),
		Layers:     layers.refs(),
	}, nil
}

// ---------------------------------------------------------------- reputation
//
// Reputation facts combine the PG reputation entities with the oracle quest
// reputation_rewards and conflict records.

type reputationCounts struct {
	QuestCount              int
	ConflictCount           int
	AmountDisagreementCount int
}

// oracleReputationCounts reads the faction's statement-model counts (the same
// rows /api/v1/factions/{id} serves): rep_quest_count + conflict_quest_count.
func (s *Oracle2Store) oracleReputationCounts(ctx context.Context, faction int64) (reputationCounts, *layerSet, error) {
	return pgReputationCounts(ctx, s.pool, faction)
}

// reputationArrayHasFaction reports whether a stored reputation_rewards JSON
// array contains the faction (object or [faction, amount] pair form).
func reputationArrayHasFaction(raw string, faction int64) bool {
	var arr []json.RawMessage
	if err := json.Unmarshal([]byte(raw), &arr); err != nil {
		return false
	}
	for _, el := range arr {
		var obj map[string]any
		if json.Unmarshal(el, &obj) == nil {
			if f, ok := obj["faction"].(float64); ok && int64(f) == faction {
				return true
			}
			continue
		}
		var pair []json.RawMessage
		if json.Unmarshal(el, &pair) == nil && len(pair) >= 2 {
			var f int64
			if json.Unmarshal(pair[0], &f) == nil && f == faction {
				return true
			}
		}
	}
	return false
}

func factionAmountDiffers(chosen, other string, faction int64) bool {
	a := reputationArrayAmount(chosen, faction)
	b := reputationArrayAmount(other, faction)
	if a == nil && b == nil {
		return false
	}
	// A faction present in one layer and absent in the other is a conflict:
	// the chosen and other layers disagree about whether the quest rewards it.
	if a == nil || b == nil {
		return true
	}
	return *a != *b
}

func reputationArrayAmount(raw string, faction int64) *float64 {
	var arr []json.RawMessage
	if err := json.Unmarshal([]byte(raw), &arr); err != nil {
		return nil
	}
	for _, el := range arr {
		var obj map[string]any
		if json.Unmarshal(el, &obj) == nil {
			if f, ok := obj["faction"].(float64); ok && int64(f) == faction {
				if a, ok := obj["amount"].(float64); ok {
					return &a
				}
			}
			continue
		}
		var pair []json.RawMessage
		if json.Unmarshal(el, &pair) == nil && len(pair) >= 2 {
			var f int64
			if json.Unmarshal(pair[0], &f) == nil && f == faction {
				var a float64
				if json.Unmarshal(pair[1], &a) == nil {
					return &a
				}
			}
		}
	}
	return nil
}

var reputationEntityRe = regexp.MustCompile(`(?i)^faction\s+#?(\d+)$`)

var reputationLeadRe = regexp.MustCompile(`(?i)^(?:which\s+)?(?:quests?|quest\s+lines?)\s+(?:give|rewards?|award|grants?|grant)\s+(?:for\s+)?(?:the\s+)?(?:faction\s+)?(?:of\s+)?`)

// normalizeReputationQuery strips a leading "which quests give ..." lead-in so a
// quest-oriented reputation question still resolves the faction by name.
func normalizeReputationQuery(target string) string {
	t := strings.TrimSpace(target)
	for {
		next := strings.TrimSpace(reputationLeadRe.ReplaceAllString(t, ""))
		if next == t {
			return t
		}
		t = next
	}
}

// QueryReputation answers a reputation query from the PG reputation entities
// plus the oracle quest/conflict counts.
func (s *Oracle2Store) QueryReputation(ctx context.Context, target string) (*Response, error) {
	target = strings.TrimSpace(target)
	if idOnly, err := strconv.ParseInt(target, 10, 64); err == nil && idOnly > 0 && idOnly < 100000 {
		target = "faction " + target
	}
	if m := reputationEntityRe.FindStringSubmatch(target); m != nil {
		if id, err := strconv.ParseInt(m[1], 10, 64); err == nil {
			name := ""
			_ = s.pool.QueryRow(ctx, `SELECT value_json::text FROM statements
				WHERE kind='reputation' AND property='name' AND entity_id::bigint = $1 LIMIT 1`, id).Scan(&name)
			name = strings.Trim(name, "\"")
			rec := &RecordData{Kind: "reputation", ID: id, Name: name, Fields: map[string]any{"name": name}}
			return s.buildReputationResponse(ctx, rec)
		}
	}
	// Resolve by name among PG reputation entities.
	type repCandidate struct {
		id   int64
		name string
	}
	lookup := func(pattern string) ([]repCandidate, error) {
		rows, err := s.pool.Query(ctx, `SELECT DISTINCT ON (entity_id::bigint) entity_id::bigint, COALESCE(value_json #>> '{}', '')
			FROM statements
			WHERE kind='reputation' AND property='name' AND lower(replace(value_json::text, '"', '')) LIKE $1
			ORDER BY entity_id::bigint ASC`,
			pattern)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []repCandidate
		for rows.Next() {
			var c repCandidate
			if err := rows.Scan(&c.id, &c.name); err == nil {
				out = append(out, c)
			}
		}
		return out, rows.Err()
	}
	cands, err := lookup("%" + strings.ToLower(target) + "%")
	if err != nil {
		return nil, err
	}
	if len(cands) == 0 {
		// "which quests give Wildhammer Clan reputation?" captures the lead-in
		// with the faction; strip it before the name lookup so the faction
		// resolves instead of falling through to faction_not_found.
		if norm := normalizeReputationQuery(target); norm != target {
			cands, err = lookup("%" + strings.ToLower(norm) + "%")
			if err != nil {
				return nil, err
			}
		}
	}
	if len(cands) == 0 {
		// Fall back to the leading token so "Wildhammer Clan" resolves to the
		// faction whose canonical name drops the clan suffix.
		if parts := strings.Fields(target); len(parts) > 1 {
			cands, err = lookup("%" + strings.ToLower(parts[0]) + "%")
			if err != nil {
				return nil, err
			}
		}
	}
	if len(cands) == 0 {
		return &Response{Status: "not_found", Intent: "reputation", Reason: "faction_not_found"}, nil
	}
	if len(cands) > 1 {
		out := make([]Candidate, 0, len(cands))
		for _, c := range cands {
			name := c.name
			if name == "" {
				name = fmt.Sprintf("Faction #%d", c.id)
			}
			out = append(out, Candidate{
				Kind: "reputation",
				ID:   c.id,
				Name: name,
				Href: fmt.Sprintf("/factions/%d", c.id),
			})
		}
		return &Response{Status: "ambiguous", Intent: "reputation", Reason: "faction_ambiguous", Candidates: out}, nil
	}
	name := cands[0].name
	if name == "" {
		if nerr := s.pool.QueryRow(ctx, `SELECT value_json::text FROM statements
			WHERE kind='reputation' AND property='name' AND entity_id::bigint = $1 LIMIT 1`, cands[0].id).Scan(&name); nerr == nil {
			name = strings.Trim(name, "\"")
		}
	}
	rec := &RecordData{Kind: "reputation", ID: cands[0].id, Name: name, Fields: map[string]any{"name": name}}
	return s.buildReputationResponse(ctx, rec)
}

func reputationCandidates(ids []int64, names map[int64]string) []Candidate {
	out := make([]Candidate, 0, len(ids))
	for _, id := range ids {
		name := names[id]
		if name == "" {
			name = fmt.Sprintf("Faction #%d", id)
		}
		out = append(out, Candidate{Kind: "reputation", ID: id, Name: name, Href: fmt.Sprintf("/factions/%d", id)})
	}
	return out
}

func (s *Oracle2Store) buildReputationResponse(ctx context.Context, rec *RecordData) (*Response, error) {
	counts, layers, err := s.oracleReputationCounts(ctx, rec.ID)
	if err != nil {
		return nil, err
	}
	view := buildReputationView(ctx, s.pool, rec.ID, rec.Name, counts, layers)
	disagreeCount := 0
	if view != nil && view.ConflictsTotal != nil {
		disagreeCount = *view.ConflictsTotal
	}
	status := "answered"
	if counts.ConflictCount > 0 || disagreeCount > 0 {
		status = "partial"
	}
	fields := map[string]any{
		"rep_quest_count":           counts.QuestCount,
		"conflict_count":            counts.ConflictCount,
		"amount_disagreement_count": disagreeCount,
	}
	return &Response{
		Status:     status,
		Intent:     "reputation",
		Entity:     &Entity{Kind: "reputation", ID: rec.ID, Name: rec.Name, Href: kindHref("reputation", rec.ID)},
		Fields:     fields,
		View:       view,
		Provenance: layers.provenance(),
		Layers:     layers.refs(),
	}, nil
}

// ---------------------------------------------------------------- rank
//
// RankItems reads the pinned oracle item table (item level, inventory type,
// required level) and returns the top items by item level.

var rankClassWordRe = regexp.MustCompile(`(?i)\b(?:weapon|weapons|armor|armour|plate|leather|mail|cloth)\b`)

func (s *Oracle2Store) RankItems(ctx context.Context, req RankRequest) (*RankResult, error) {
	if m := regexp.MustCompile(`(?i)level\s+(\d+)`).FindStringSubmatch(req.RawQuery); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil {
			v := n
			req.MaxReqLevel = &v
		}
	}
	if req.InventoryType == nil && regexp.MustCompile(`(?i)\bchest\b`).MatchString(req.RawQuery) {
		v := 5
		req.InventoryType = &v
	}
	// Rank against the statement model (kind item + kind item_detail): the
	// pinned client Item/ItemSparse values are rebuilt as statements (item_level,
	// required_level, inventory_type, name; class_id/subclass_id in item_detail),
	// so the rank query reads PG with the same filters/order the held client
	// export served.
	rows, err := s.pool.Query(ctx, `
SELECT DISTINCT ON (kind, entity_id, property)
       kind, entity_id, property, value_json #>> '{}'
  FROM public.statements
 WHERE (kind = 'item' AND property IN ('name', 'item_level', 'required_level', 'inventory_type'))
    OR (kind = 'item_detail' AND property IN ('class_id', 'subclass_id'))
 ORDER BY kind, entity_id, property, rank DESC, guid ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type itemRank struct {
		id            int64
		name          string
		ilvl, req     *int64
		inv, cls, sub *int64
	}
	items := map[int64]*itemRank{}
	for rows.Next() {
		var kind, eid, prop, val string
		if err := rows.Scan(&kind, &eid, &prop, &val); err != nil {
			return nil, err
		}
		id, err := strconv.ParseInt(eid, 10, 64)
		if err != nil {
			continue
		}
		it := items[id]
		if it == nil {
			it = &itemRank{id: id}
			items[id] = it
		}
		ptr := func() *int64 {
			if n, ok := jsonScalarInt(val); ok {
				return &n
			}
			return nil
		}
		switch prop {
		case "name":
			it.name = jsonScalarString(val)
		case "item_level":
			it.ilvl = ptr()
		case "required_level":
			it.req = ptr()
		case "inventory_type":
			it.inv = ptr()
		case "class_id":
			it.cls = ptr()
		case "subclass_id":
			it.sub = ptr()
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var matched []*itemRank
	for _, it := range items {
		if it.ilvl == nil || it.name == "" || strings.Contains(strings.ToLower(it.name), "deprecated") {
			continue
		}
		if req.ClassID != nil && (it.cls == nil || *it.cls != int64(*req.ClassID)) {
			continue
		}
		if req.SubclassID != nil && (it.sub == nil || *it.sub != int64(*req.SubclassID)) {
			continue
		}
		if req.InventoryType != nil && (it.inv == nil || *it.inv != int64(*req.InventoryType)) {
			continue
		}
		if req.MaxReqLevel != nil && (it.req == nil || *it.req > int64(*req.MaxReqLevel)) {
			continue
		}
		matched = append(matched, it)
	}
	sort.Slice(matched, func(i, j int) bool {
		if *matched[i].ilvl != *matched[j].ilvl {
			return *matched[i].ilvl > *matched[j].ilvl
		}
		return matched[i].id < matched[j].id
	})
	res := &RankResult{TotalMatching: len(matched)}
	limit := req.Limit
	if limit <= 0 {
		limit = 5
	}
	for i, it := range matched {
		if i >= limit {
			break
		}
		fields := map[string]any{"name": it.name, "item_level": *it.ilvl}
		if it.req != nil {
			fields["required_level"] = *it.req
		}
		if it.inv != nil {
			fields["inventory_type"] = *it.inv
		}
		if it.cls != nil {
			fields["class_id"] = *it.cls
		}
		if it.sub != nil {
			fields["subclass_id"] = *it.sub
		}
		res.Rows = append(res.Rows, RecordData{Kind: "item", ID: it.id, Name: it.name, Fields: fields})
	}
	return res, nil
}
