package askengine

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// ---------------------------------------------------------------- PG-backed layers
//
// Every held-table value the Python head read is rebuilt into the PG statement
// model by the Go cookbook; the helpers here read those statement kinds.

// ---------------------------------------------------------------- trainers
type trainerExportCoverage struct {
	Trainers int    `json:"trainers"`
	Spells   int    `json:"spells"`
	Layer    string `json:"layer,omitempty"`
	Build    string `json:"build,omitempty"`
}

// (trainerExportCoverage.description was retired 2026-12-29 under rules v1.6 /
// orchestrator amendment grant t_63ed5b39: relation scope stats are structured
// metadata fields only and never user-facing prose.)

// QueryTrainersTaughtBy answers "who teaches / where do I train <spell>".
//
// It reads the single Oracle-synthesized trainer_service relation (rules
// v1.6.1): exact per-NPC rows from annot:foreverfraddons unioned with
// world:eglink observed rows (observed fields stay primary when both hold a
// pair). Class-level curriculum inference is not part of trainer_service.
// Client item-taught learn sources (`learned_from_items`) are already gated at
// build time to source-backed, non-obsolete items; a source-less DB2 edge is
// never presented as a primary learn source.
//
// `annot:foreverdb-addon` trainer.s keys are NOT merged here (raw keys are
// Classic-Era spell ids, not Forever spell ids — deferred to the B5 crosswalk).
func (s *Oracle2Store) QueryTrainersTaughtBy(ctx context.Context, rec *RecordData) (*Response, error) {
	if rec == nil {
		return nil, nil
	}
	rows, layers, err := pgTrainerServiceRowsAll(ctx, s.pool, rec.ID)
	if err != nil {
		return nil, err
	}
	itemRows, itemLayers, err := pgSpellLearnedFromItems(ctx, s.pool, rec.ID)
	if err != nil {
		return nil, err
	}
	layers.merge(itemLayers)
	// Held recipe-book learn sources: reverse of the client-corroborated
	// annot:foreverfraddons item.recipe_teaches layer (Slice 13). Every pair
	// was hard-gated at oracle build time on client ItemEffect TriggerType=6.
	recipeLinks, _ := oracle2.RecipeBooksForSpell(ctx, s.pool, rec.ID)
	if recipeLinks == nil {
		recipeLinks = []oracle2.RecipeBookLink{}
	}
	recipeRows := trainerRecipeBookRows(recipeLinks)
	if len(recipeLinks) > 0 {
		layers.add(oracle2.RecipeBookLayer, oracle2.RecipeBookBuild, oracle2.RecipeBookSource)
	}
	synth, synthLayers, err := pgTrainerSynthesisForSpell(ctx, s.pool, rec.ID)
	if err != nil {
		return nil, err
	}
	layers.merge(synthLayers)
	for _, r := range rows {
		for _, src := range r.Sources {
			layers.add(src.Layer, src.Build, src.Provenance)
		}
		if r.SourceLayer != "" {
			layers.add(r.SourceLayer, r.SourceBuild, r.Source)
		}
	}
	spells, trainers, covLayer, covBuild, err := pgExpandTrainerLayerStats(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	entity := &Entity{Kind: "spell", ID: rec.ID, Name: rec.Name, Href: kindHref("spell", rec.ID)}
	fields := map[string]any{
		"trainer_export_scope":     trainerExportCoverage{Trainers: trainers, Spells: spells, Layer: covLayer, Build: covBuild},
		"learned_from_items":       itemRows,
		"learned_from_items_total": len(itemRows),
		"recipe_book_items":        recipeRows,
		"recipe_book_items_total":  len(recipeRows),
	}
	if len(synth) > 0 {
		fields["trainer_synthesis"] = synth
	}
	ids := trainerNPCIDs(rows)
	if !trainerAnswerHasLearnSource(len(ids), itemRows, recipeRows) {
		return &Response{Status: "not_found", Intent: "trainers.taught_by", Reason: "trainer_not_found", Entity: entity, Fields: fields}, nil
	}
	entities := make([]Entity, 0, len(ids)+len(itemRows)+len(recipeRows))
	for _, ir := range itemRows {
		iid, _ := ir["item_id"].(int64)
		nm := fmt.Sprintf("Item %d", iid)
		if n, ok := ir["name"].(string); ok && n != "" {
			nm = n
		}
		entities = append(entities, Entity{Kind: "item", ID: iid, Name: nm, Href: fmt.Sprintf("/items/%d", iid)})
	}
	for _, rb := range recipeLinks {
		if rb.ItemID <= 0 {
			continue
		}
		nm := strings.TrimSpace(rb.Name)
		if nm == "" {
			nm = fmt.Sprintf("Item %d", rb.ItemID)
		}
		href := rb.Href
		if href == "" {
			href = fmt.Sprintf("/items/%d", rb.ItemID)
		}
		entities = append(entities, Entity{Kind: "item", ID: rb.ItemID, Name: nm, Href: href})
	}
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

	// Group all layer rows by NPC: dedupe (npc_id, spell_id) keeping the primary
	// row and keeping every layer's cost/level/rank as per-source provenance.
	byNPC := map[int64][]expandTrainerRow{}
	for _, r := range rows {
		if r.NPCID > 0 {
			byNPC[r.NPCID] = append(byNPC[r.NPCID], r)
		}
	}
	classSet := map[string]bool{}
	derivationMix := map[string]int{}
	egObservedSet := map[int64]bool{}
	for _, r := range rows {
		if r.ClassName != "" {
			classSet[r.ClassName] = true
		}
		if r.Derivation != "" {
			derivationMix[r.Derivation]++
		}
		if r.EGPObserved {
			egObservedSet[r.NPCID] = true
		}
	}
	if len(classSet) > 0 {
		classes := make([]string, 0, len(classSet))
		for c := range classSet {
			classes = append(classes, c)
		}
		sort.Strings(classes)
		fields["trainer_classes"] = classes
	}
	if len(derivationMix) > 0 {
		fields["trainer_derivations"] = derivationMix
	}
	if len(egObservedSet) > 0 {
		fields["eg_observed_count"] = len(egObservedSet)
	}
	trainerRows := make([]map[string]any, 0, len(ids))
	for i, id := range ids {
		name := ""
		if i < len(names) {
			name = names[i]
		}
		srcRows := byNPC[id]
		row := map[string]any{
			"npc_id": id, "name": name, "href": fmt.Sprintf("/npcs/%d", id),
		}
		if len(srcRows) > 0 {
			prim := srcRows[0]
			row["statement_layer"] = prim.Layer
			row["statement_build"] = prim.Build
			srcLayer := prim.SourceLayer
			if srcLayer == "" {
				srcLayer = prim.Layer
			}
			srcBuild := prim.SourceBuild
			if srcBuild == "" {
				srcBuild = prim.Build
			}
			row["source_layer"] = srcLayer
			row["source_build"] = srcBuild
			row["source"] = prim.Source
			if prim.Derivation != "" {
				row["derivation"] = prim.Derivation
			}
			if prim.EGPObserved {
				row["eg_observed"] = true
			}
			if prim.Attribution != "" {
				row["attribution"] = prim.Attribution
			}
			if prim.ClassName != "" {
				row["class_name"] = prim.ClassName
			}
			if prim.Level != nil {
				row["level"] = *prim.Level
			}
			if prim.RankText != "" {
				row["rank_text"] = prim.RankText
			}
			if prim.CostCopper != nil {
				row["cost_copper"] = *prim.CostCopper
				row["cost_text"] = formatCopperGSC(*prim.CostCopper)
			}
			sources := make([]map[string]any, 0, len(srcRows)+len(prim.Sources))
			if len(prim.Sources) > 0 {
				for _, es := range prim.Sources {
					sm := map[string]any{
						"layer": es.Layer, "build": es.Build, "source": es.Provenance,
					}
					if es.Provenance != "" {
						sm["provenance"] = es.Provenance
					}
					if es.URL != "" {
						sm["url"] = es.URL
					}
					if es.Attribution != "" {
						sm["attribution"] = es.Attribution
					}
					sources = append(sources, sm)
				}
			} else {
				for _, sr := range srcRows {
					sm := map[string]any{
						"layer": sr.Layer, "build": sr.Build, "source": sr.Source,
					}
					if sr.Level != nil {
						sm["level"] = *sr.Level
					}
					if sr.RankText != "" {
						sm["rank_text"] = sr.RankText
					}
					if sr.CostCopper != nil {
						sm["cost_copper"] = *sr.CostCopper
						sm["cost_text"] = formatCopperGSC(*sr.CostCopper)
					}
					if len(sr.Costs) > 0 {
						sm["costs"] = sr.Costs
					}
					sources = append(sources, sm)
				}
			}
			row["sources"] = sources
			row["provenance"] = trainerRowProvenance(prim)
		}
		loc, lls, lerr := pgTrainerLocation(ctx, s.pool, id)
		if lerr == nil {
			layers.merge(lls)
			held := false
			if loc.ZoneName != "" {
				row["zone_id"] = loc.ZoneID
				row["zone_name"] = loc.ZoneName
				row["zone_href"] = fmt.Sprintf("/zones/%d", loc.ZoneID)
				held = true
			}
			if loc.HasCoords {
				row["x_pct"] = loc.X
				row["y_pct"] = loc.Y
				row["coords_text"] = fmt.Sprintf("%.1f%%, %.1f%%", loc.X, loc.Y)
				held = true
			}
			if held {
				row["location_status"] = "held"
			} else {
				row["location_status"] = "not_held"
			}
		}
		trainerRows = append(trainerRows, row)
	}
	alt := trainerTaughtByAlt(rec, len(ids), len(itemRows), len(recipeRows), synth, fields)
	view := &ViewPayload{
		Kind: "trainers_taught_by", Alt: alt,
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

// trainerRowProvenance renders one row's provenance line: source layers/builds
// plus the synthesis derivation (and EG observed corroboration when present).
func trainerRowProvenance(r expandTrainerRow) string {
	parts := make([]string, 0, 5)
	if len(r.Sources) > 0 {
		for _, s := range r.Sources {
			lbl := strings.TrimSpace(s.Layer)
			if s.Build != "" {
				lbl += " (build " + s.Build + ")"
			}
			if lbl != "" {
				parts = append(parts, lbl)
			}
		}
	} else {
		lbl := strings.TrimSpace(r.Source)
		if r.Build != "" {
			lbl += " (build " + r.Build + ")"
		}
		if lbl != "" {
			parts = append(parts, lbl)
		}
	}
	if r.Derivation != "" {
		parts = append(parts, "derivation "+r.Derivation)
	}
	if r.EGPObserved {
		parts = append(parts, "EG observed")
	}
	return strings.Join(parts, "; ")
}

// trainerRecipeBookRows builds the recipe_book_items field rows from held
// recipe-book links using the shared API/Ask row shape.
func trainerRecipeBookRows(links []oracle2.RecipeBookLink) []map[string]any {
	rows := make([]map[string]any, 0, len(links))
	seen := map[int64]bool{}
	for _, l := range links {
		if l.ItemID <= 0 || seen[l.ItemID] {
			continue
		}
		seen[l.ItemID] = true
		rows = append(rows, l.APIRow())
	}
	return rows
}

// trainerAnswerHasLearnSource reports whether a spell has at least one held
// learn source (trainer NPCs, source-backed client item edges, or recipe-book
// items). A spell with recipe books but zero trainers answers as answered, not
// not_found.
func trainerAnswerHasLearnSource(trainerCount int, itemRows, recipeRows []map[string]any) bool {
	return trainerCount > 0 || len(itemRows) > 0 || len(recipeRows) > 0
}

// trainerTaughtByAlt builds the view's alt summary line from the synthesized
// relation or source-backed items. Sources and attribution live in the
// response provenance/layers/sources fields; the headline carries the count.
func trainerTaughtByAlt(rec *RecordData, trainerCount, itemCount, recipeCount int, synth map[string]any, fields map[string]any) string {
	switch {
	case itemCount > 0 && trainerCount > 0:
		return fmt.Sprintf("%d source-backed client item(s) and %d recorded trainer(s) teach %s (#%d)", itemCount, trainerCount, rec.Name, rec.ID)
	case itemCount > 0:
		return fmt.Sprintf("%d source-backed client item(s) teach %s (#%d)", itemCount, rec.Name, rec.ID)
	case trainerCount > 0:
		return fmt.Sprintf("%d recorded trainers teach %s (#%d)", trainerCount, rec.Name, rec.ID)
	case recipeCount > 0:
		return fmt.Sprintf("%d recipe-book item(s) teach %s (#%d)", recipeCount, rec.Name, rec.ID)
	default:
		return fmt.Sprintf("%d trainer(s) teach %s (#%d)", trainerCount, rec.Name, rec.ID)
	}
}

// trainerClassLabel returns a display prefix like "Mage " from the first
// cjber class name (e.g. "MAGE" -> "Mage "), or "" when unknown.
func trainerClassLabel(fields map[string]any) string {
	if fields == nil {
		return ""
	}
	var raw []string
	switch v := fields["trainer_classes"].(type) {
	case []string:
		raw = v
	case []any:
		for _, el := range v {
			if s, ok := el.(string); ok {
				raw = append(raw, s)
			}
		}
	}
	if len(raw) == 0 {
		return ""
	}
	return titleClassWord(raw[0]) + " "
}

func titleClassWord(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:]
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
