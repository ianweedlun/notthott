package askengine

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Oracle2Store implements Store over PostgreSQL (oracle2 statement model).
// Live kinds in PG today: item, npc, object, quest, item_source, zone_level.
// Kinds/layers pending D7 (spell, vendor, trainer, faction/reputation, item_set,
// dungeon, route, chain, map_locate, rare, diff) return ErrLayerUnavailable.
type Oracle2Store struct {
	pool *pgxpool.Pool
}

// NewOracle2Store constructs a PostgreSQL-backed Store.
func NewOracle2Store(pool *pgxpool.Pool) *Oracle2Store {
	return &Oracle2Store{pool: pool}
}

// ItemTeachItemIDsForSpellPG returns the sorted union of recipe-book and
// kept learned_from_items item ids teaching one spell, from the PG
// sidecars. avail=false (with nil ids/error) when sidecars are absent.
func (s *Oracle2Store) ItemTeachItemIDsForSpellPG(ctx context.Context, spellID int64) ([]int64, bool, error) {
	if s == nil || s.pool == nil {
		return nil, false, nil
	}
	if !oracle2.ItemTeachSidecarsAvailable(ctx, s.pool) {
		return nil, false, nil
	}
	ids, err := oracle2.ItemTeachItemIDsForSpellPG(ctx, s.pool, spellID)
	if err != nil {
		return nil, false, err
	}
	if ids == nil {
		ids = []int64{}
	}
	return ids, true, nil
}

// ItemTeachSpellIDsForItemPG returns the sorted union of spell ids taught by
// one item, from the PG sidecars. avail=false when sidecars are absent.
func (s *Oracle2Store) ItemTeachSpellIDsForItemPG(ctx context.Context, itemID int64) ([]int64, bool, error) {
	if s == nil || s.pool == nil {
		return nil, false, nil
	}
	if !oracle2.ItemTeachSidecarsAvailable(ctx, s.pool) {
		return nil, false, nil
	}
	ids, err := oracle2.ItemTeachSpellIDsForItemPG(ctx, s.pool, itemID)
	if err != nil {
		return nil, false, err
	}
	if ids == nil {
		ids = []int64{}
	}
	return ids, true, nil
}

func (s *Oracle2Store) BuildMeta(ctx context.Context) string {
	meta, err := oracle2.QueryBuildMeta(ctx, s.pool)
	if err != nil {
		return ""
	}
	return meta.TargetBuild
}

func isLivePGKind(kind string) bool {
	switch kind {
	case "item", "npc", "object", "quest", "item_source", "zone_level", "spell", "item_set":
		return true
	default:
		return false
	}
}

func (s *Oracle2Store) GetRecord(ctx context.Context, kind string, id int64) (*RecordData, error) {
	if kind != "zone" && !isLivePGKind(kind) {
		return nil, ErrLayerUnavailable
	}
	idStr := strconv.FormatInt(id, 10)
	exists, err := oracle2.QueryEntityExists(ctx, s.pool, kind, idStr)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, nil
	}
	rows, err := oracle2.QueryFieldProvenance(ctx, s.pool, kind, idStr)
	if err != nil {
		return nil, err
	}
	return s.buildRecordFromRows(ctx, kind, id, rows)
}

func (s *Oracle2Store) buildRecordFromRows(ctx context.Context, kind string, id int64, rows []oracle2.FieldRow) (*RecordData, error) {
	rec := &RecordData{
		Kind:   kind,
		ID:     id,
		Fields: make(map[string]any, len(rows)),
	}
	provSeen := make(map[string]bool)
	addProv := func(layer, build, source string) {
		if layer == "" {
			return
		}
		key := layer + "\x00" + build
		if provSeen[key] {
			return
		}
		provSeen[key] = true
		if build != "" {
			rec.Provenance = append(rec.Provenance, fmt.Sprintf("%s (%s)", layer, build))
		} else {
			rec.Provenance = append(rec.Provenance, layer)
		}
		rec.Layers = append(rec.Layers, LayerRef{Layer: layer, Build: build, Source: source})
	}
	for _, row := range rows {
		if rec.Build == "" && row.TargetBuild != "" {
			rec.Build = row.TargetBuild
		}
		if rec.Layer == "" && row.Layer != "" {
			rec.Layer = row.Layer
		}
		addProv(row.Layer, row.TargetBuild, row.Source)

		val := decodeJSONAny(row.ValueJSON)
		// NPC level ranges are [min, max]; single-level NPCs answer as the
		// scalar level and ranges as "min-max" (matching the world text form).
		if kind == "npc" && row.Property == "level" {
			if arr, ok := val.([]any); ok && len(arr) == 2 {
				lo, ok1 := toInt(arr[0])
				hi, ok2 := toInt(arr[1])
				if ok1 && ok2 {
					if lo == hi {
						val = int64(lo)
					} else {
						val = fmt.Sprintf("%d-%d", lo, hi)
					}
				}
			}
		}
		rec.Fields[row.Property] = val
		if kind == "item" && row.Property == "quality" {
			rec.Fields["quality_id"] = val
		}
		if (kind == "quest" || kind == "npc" || kind == "object") && row.Property == "zone" {
			rec.Fields["zone_id"] = val
		}
		if (kind == "quest" && row.Property == "title") || (kind != "quest" && row.Property == "name") {
			if str, ok := val.(string); ok {
				rec.Name = str
			}
		}
	}

	// Item ask-support client fields (description, class_id, subclass_id) live in
	// kind item_detail; overlay them without touching the display item record.
	if kind == "item" {
		if details, ls, err := pgItemDetailValues(ctx, s.pool, id, "description", "class_id", "subclass_id"); err == nil {
			for _, prop := range []string{"description", "class_id", "subclass_id"} {
				v, ok := details[prop]
				if !ok {
					continue
				}
				if existing, exists := rec.Fields[prop]; !exists || existing == nil {
					rec.Fields[prop] = v
				}
			}
			if ls != nil {
				for _, r := range ls.refs() {
					addProv(r.Layer, r.Build, r.Source)
				}
			}
		}
	}

	// Derive zone_name from zone ID if not directly present on npc/object
	if (kind == "npc" || kind == "object") && rec.Fields["zone_name"] == nil {
		if zRaw, ok := rec.Fields["zone"]; ok && zRaw != nil {
			if zid, ok := toInt(zRaw); ok {
				if zNames, err := oracle2.QueryZoneNames(ctx, s.pool); err == nil {
					if zn, ok := zNames[zid]; ok {
						rec.Fields["zone_name"] = zn
					}
				}
			}
		}
	}

	return rec, nil
}

func decodeJSONAny(raw string) any {
	if raw == "" || raw == "null" {
		return nil
	}
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err == nil {
		if f, ok := v.(float64); ok && f == float64(int64(f)) {
			return int64(f)
		}
		return v
	}
	return raw
}

func toInt(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case int64:
		return int(x), true
	case float64:
		return int(x), true
	case string:
		n, err := strconv.Atoi(x)
		return n, err == nil
	default:
		return 0, false
	}
}

func (s *Oracle2Store) SearchRecordsByName(ctx context.Context, kind, name string) ([]RecordData, error) {
	if !isLivePGKind(kind) {
		return nil, ErrLayerUnavailable
	}
	frag := strings.TrimSpace(name)
	if frag == "" {
		return nil, nil
	}
	prop := "name"
	if kind == "quest" {
		prop = "title"
	}
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(frag)
	pat := "%" + escaped + "%"
	rows, err := s.pool.Query(ctx, `
SELECT DISTINCT ON (s.entity_id) s.entity_id
  FROM public.statements s
 WHERE s.kind = $1
   AND s.property = $2
   AND (s.value_json #>> '{}') ILIKE $3 ESCAPE '\'
 ORDER BY s.entity_id, s.rank DESC, s.guid ASC
 LIMIT 100`, kind, prop, pat)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var eid string
		if err := rows.Scan(&eid); err != nil {
			rows.Close()
			return nil, err
		}
		if id, err := strconv.ParseInt(eid, 10, 64); err == nil {
			ids = append(ids, id)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	out := make([]RecordData, 0, len(ids))
	for _, id := range ids {
		rec, err := s.GetRecord(ctx, kind, id)
		if err != nil || rec == nil {
			continue
		}
		out = append(out, *rec)
	}
	return out, nil
}

func (s *Oracle2Store) AllNames(ctx context.Context, kind string) ([]Candidate, error) {
	if !isLivePGKind(kind) {
		return nil, ErrLayerUnavailable
	}
	prop := "name"
	if kind == "quest" {
		prop = "title"
	}
	rows, err := s.pool.Query(ctx, `
SELECT DISTINCT ON (entity_id) entity_id, value_json #>> '{}'
  FROM public.statements
 WHERE kind = $1 AND property = $2
 ORDER BY entity_id, rank DESC, guid ASC`, kind, prop)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Candidate
	for rows.Next() {
		var eid, name string
		if err := rows.Scan(&eid, &name); err != nil {
			return nil, err
		}
		id, err := strconv.ParseInt(eid, 10, 64)
		if err != nil {
			continue
		}
		out = append(out, Candidate{
			Kind: kind,
			ID:   id,
			Name: name,
			Href: kindHref(kind, id),
		})
	}
	return out, rows.Err()
}

func (s *Oracle2Store) QueryAreaText(ctx context.Context, text string) (*Response, error) {
	return queryAreaText(ctx, s.pool, text)
}

func (s *Oracle2Store) QueryArea(ctx context.Context, req AreaRequest) (*ViewPayload, string, string, error) {
	text := "quests in " + strings.TrimSpace(req.ZoneQuery)
	if req.ZoneQuery != "" && isAllDigits(strings.TrimSpace(req.ZoneQuery)) {
		text = "quests in zone " + strings.TrimSpace(req.ZoneQuery)
	}
	if req.LevelMin != nil && req.LevelMax != nil {
		text += fmt.Sprintf(" at levels %d-%d", *req.LevelMin, *req.LevelMax)
	} else if req.ExactLvl != nil {
		text += fmt.Sprintf(" at level %d", *req.ExactLvl)
	}
	resp, err := queryAreaText(ctx, s.pool, text)
	if err != nil {
		return nil, "error", err.Error(), err
	}
	if resp == nil {
		return &ViewPayload{Kind: "area"}, "not_found", "area_zone_not_found", nil
	}
	return resp.View, resp.Status, resp.Reason, nil
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func (s *Oracle2Store) QueryDungeonLevel(ctx context.Context, target string) (*Response, error) {
	return s.queryDungeonLevelC(ctx, target)
}

func (s *Oracle2Store) QueryDungeonTopic(ctx context.Context, intent, target string) (*Response, error) {
	return s.queryDungeonTopic(ctx, intent, target)
}

func (s *Oracle2Store) QueryItemSet(ctx context.Context, target string) (*Response, error) {
	q := strings.TrimSpace(strings.TrimPrefix(target, "#"))
	if q == "" {
		return &Response{Status: "not_found", Intent: "item_set", Reason: "item_set_not_found"}, nil
	}
	isNumeric := true
	for _, r := range q {
		if r < '0' || r > '9' {
			isNumeric = false
			break
		}
	}

	var idStr string
	if isNumeric {
		idStr = q
	} else {
		hits, err := oracle2.QueryKindASearchRows(ctx, s.pool, "item_set", q, 25)
		if err != nil {
			return nil, err
		}
		if len(hits) == 0 {
			return &Response{Status: "not_found", Intent: "item_set", Reason: "item_set_not_found"}, nil
		}
		var exact []oracle2.SearchHit
		for _, h := range hits {
			if strings.EqualFold(h.Name, q) {
				exact = append(exact, h)
			}
		}
		if len(exact) == 1 {
			idStr = exact[0].ID
		} else if len(exact) > 1 {
			cands := make([]Candidate, 0, len(exact))
			for _, h := range exact {
				cid, _ := strconv.ParseInt(h.ID, 10, 64)
				cands = append(cands, Candidate{Kind: "item_set", ID: cid, Name: h.Name, Href: h.Href})
			}
			return &Response{Status: "ambiguous", Intent: "item_set", Reason: "item_set_ambiguous", Candidates: cands}, nil
		} else if len(hits) == 1 {
			idStr = hits[0].ID
		} else {
			cands := make([]Candidate, 0, len(hits))
			for _, h := range hits {
				cid, _ := strconv.ParseInt(h.ID, 10, 64)
				cands = append(cands, Candidate{Kind: "item_set", ID: cid, Name: h.Name, Href: h.Href})
			}
			return &Response{Status: "ambiguous", Intent: "item_set", Reason: "item_set_ambiguous", Candidates: cands}, nil
		}
	}

	rec, err := oracle2.QueryItemSetRecord(ctx, s.pool, idStr)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return &Response{Status: "not_found", Intent: "item_set", Reason: "item_set_not_found"}, nil
	}

	idNum, _ := strconv.ParseInt(rec.ID, 10, 64)
	var missing []string
	if len(rec.Members) == 0 {
		missing = append(missing, "members")
	} else {
		for _, m := range rec.Members {
			if m.Name == nil {
				missing = append(missing, "members")
				break
			}
		}
	}
	if len(rec.Bonuses) == 0 {
		missing = append(missing, "bonuses")
	} else {
		for _, b := range rec.Bonuses {
			hasMissing := false
			for _, sp := range b.Spells {
				if sp.Name == nil {
					hasMissing = true
					break
				}
			}
			if hasMissing {
				missing = append(missing, "bonuses")
				break
			}
		}
	}
	// Item sets defined in the client layer only are rendered as partial: the
	// members are carried by the client annotation, not by the world item-set
	// layer, so the answer names the set but does not claim world-verified
	// membership. (Mirrors the reference item-set layer.)
	if len(rec.Members) > 0 && clientOnlyItemSet(rec) && !containsString(missing, "members") {
		missing = append(missing, "members")
	}

	status := "answered"
	if len(missing) > 0 {
		status = "partial"
	}
	fields := map[string]any{
		"name":                rec.Name,
		"members":             rec.Members,
		"bonuses":             rec.Bonuses,
		"required_skill":      rec.RequiredSkill,
		"required_skill_rank": rec.RequiredSkillRank,
	}
	view := &ViewPayload{
		Kind: "item_set", Alt: rec.Name, TotalMatch: intPtr(len(rec.Members)), Cap: 100,
		Rows: []map[string]any{fields}, Provenance: []string{}, Gaps: []GapEntry{},
	}
	normalizeView(view)
	view.Zone = nil
	view.ZoneCandidates = []ViewZone{}
	view.Filters = nil
	view.ByLevelBand = []ViewAreaBand{}
	view.Suggestions = []ViewAreaSuggestion{}
	return &Response{
		Status:  status,
		Intent:  "item_set",
		Entity:  &Entity{Kind: "item_set", ID: idNum, Name: rec.Name, Href: kindHref("item_set", idNum)},
		Missing: missing,
		Fields:  fields,
		View:    view,
	}, nil
}

func containsString(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}

// clientOnlyItemSet reports whether every field provenance row for the item
// set comes from the client layer (no world-layer definition).
func clientOnlyItemSet(rec *oracle2.ItemSetRecord) bool {
	if rec == nil || len(rec.Fields) == 0 {
		return false
	}
	for _, f := range rec.Fields {
		if f.Layer != "client" {
			return false
		}
	}
	return true
}

func (s *Oracle2Store) QueryItemSources(ctx context.Context, item *RecordData) (*Response, error) {
	counts, ls, err := pgItemSourceCounts(ctx, s.pool, item.ID)
	if err != nil {
		return nil, err
	}
	// Shared held vendor union: the same reader the item API/page use, so the
	// item.sources sold_by count matches the vendors.sold_by answer.
	if hv, verr := oracle2.QueryHeldVendorsForItem(ctx, s.pool, item.ID); verr == nil && hv != nil {
		counts.SoldByVendors = len(hv.Rows)
		if hv.HasSoldBy {
			ls.add(hv.SoldByLayer, hv.SoldByBuild, hv.SoldBySource)
		}
		if hv.EGObservedTotal > 0 {
			egLayer := hv.EGLayer
			if egLayer == "" {
				egLayer = "world:eglink"
			}
			ls.add(egLayer, hv.EGBuild, hv.EGSource)
		}
	}
	// Resolve names for the displayed dropped_by sample rows.
	if len(counts.DroppedBy) > 0 {
		sampleN := droppedBySampleCap
		if len(counts.DroppedBy) < sampleN {
			sampleN = len(counts.DroppedBy)
		}
		ids := make([]int64, 0, sampleN)
		for i := 0; i < sampleN; i++ {
			ids = append(ids, counts.DroppedBy[i].NPCID)
		}
		if names, nerr := pgNPCNamesByIDs(ctx, s.pool, ids); nerr == nil {
			for i := 0; i < sampleN; i++ {
				if nm := names[counts.DroppedBy[i].NPCID]; nm != "" {
					counts.DroppedBy[i].Name = nm
				}
			}
		}
	}
	// Hydrate the annot:foreverfraddons crafted_by recipe rows with resolved
	// spell/NPC/item names (same shape as the record API fields.crafted_by).
	if counts.CraftedBy != nil && len(counts.CraftedBy.Recipes) > 0 {
		spellSet, npcSet, itemSet := map[int64]bool{}, map[int64]bool{}, map[int64]bool{}
		var spellIDs, npcIDs []int64
		var itemIDStrs []string
		for _, rec := range counts.CraftedBy.Recipes {
			if rec.RecipeSpellID > 0 && !spellSet[rec.RecipeSpellID] {
				spellSet[rec.RecipeSpellID] = true
				spellIDs = append(spellIDs, rec.RecipeSpellID)
			}
			for _, nid := range rec.TrainerNPCIDs {
				if nid > 0 && !npcSet[nid] {
					npcSet[nid] = true
					npcIDs = append(npcIDs, nid)
				}
			}
			for _, iid := range rec.RecipeItemIDs {
				if iid > 0 && !itemSet[iid] {
					itemSet[iid] = true
					itemIDStrs = append(itemIDStrs, strconv.FormatInt(iid, 10))
				}
			}
			for _, rg := range rec.Reagents {
				if rg.ItemID > 0 && !itemSet[rg.ItemID] {
					itemSet[rg.ItemID] = true
					itemIDStrs = append(itemIDStrs, strconv.FormatInt(rg.ItemID, 10))
				}
			}
		}
		spellNames, _ := pgSpellNamesByIDs(ctx, s.pool, spellIDs)
		npcNames, _ := pgNPCNamesByIDs(ctx, s.pool, npcIDs)
		itemNames, _ := pgItemNamesByIDs(ctx, s.pool, itemIDStrs)
		fallbackName := func(names map[int64]string, id int64, label string) string {
			if nm := names[id]; nm != "" {
				return nm
			}
			return fmt.Sprintf("%s %d", label, id)
		}
		rows := make([]map[string]any, 0, len(counts.CraftedBy.Recipes))
		for _, rec := range counts.CraftedBy.Recipes {
			trainers := make([]map[string]any, 0, len(rec.TrainerNPCIDs))
			for _, nid := range rec.TrainerNPCIDs {
				trainers = append(trainers, map[string]any{
					"npc_id": nid,
					"name":   fallbackName(npcNames, nid, "NPC"),
					"href":   fmt.Sprintf("/npcs/%d", nid),
				})
			}
			recipeItems := make([]map[string]any, 0, len(rec.RecipeItemIDs))
			for _, iid := range rec.RecipeItemIDs {
				recipeItems = append(recipeItems, map[string]any{
					"item_id": iid,
					"name":    fallbackName(itemNames, iid, "Item"),
					"href":    fmt.Sprintf("/items/%d", iid),
				})
			}
			reagents := make([]map[string]any, 0, len(rec.Reagents))
			for _, rg := range rec.Reagents {
				reagents = append(reagents, map[string]any{
					"item_id": rg.ItemID,
					"name":    fallbackName(itemNames, rg.ItemID, "Item"),
					"count":   rg.Count,
				})
			}
			rows = append(rows, map[string]any{
				"recipe_spell_id":        rec.RecipeSpellID,
				"recipe_spell_name":      fallbackName(spellNames, rec.RecipeSpellID, "Spell"),
				"recipe_spell_href":      fmt.Sprintf("/spells/%d", rec.RecipeSpellID),
				"skill_line":             rec.SkillLine,
				"skill_line_name":        rec.SkillLineName,
				"learnable_skill":        rec.LearnableSkill,
				"yellow_skill":           rec.YellowSkill,
				"grey_skill":             rec.GreySkill,
				"skill_threshold_source": rec.SkillThresholdSource,
				"learnable_skill_source": rec.LearnableSkillSource,
				"trainer_npcs":           trainers,
				"recipe_items":           recipeItems,
				"reagents":               reagents,
			})
		}
		counts.CraftedByRows = rows
		counts.CraftedByAttribution = counts.CraftedBy.Attribution
		counts.CraftedBySource = counts.CraftedBy.Source
		counts.CraftedByBuild = counts.CraftedBy.TargetBuild
		counts.CraftedBySkillLineNameSource = counts.CraftedBy.SkillLineNameSource
	}
	resp := itemSourcesResponse(item, counts)
	prov := ls.provenance()
	if len(prov) == 0 {
		prov = []string{"statement-model"}
	}
	if resp.View != nil {
		// Keep the display cap note on the view; the envelope provenance stays
		// limited to real source layers.
		resp.View.Provenance = append(append([]string{}, prov...), resp.View.Provenance...)
	}
	resp.Provenance = prov
	resp.Layers = ls.refs()
	return resp, nil
}

func (s *Oracle2Store) QueryVendorsSoldBy(ctx context.Context, item *RecordData) (*Response, error) {
	return s.queryVendorsSoldByC(ctx, item)
}

func (s *Oracle2Store) QueryRareNPCs(ctx context.Context, zoneQuery string) (*Response, error) {
	return queryRareNPCs(ctx, s.pool, zoneQuery)
}

func (s *Oracle2Store) QueryFlightRoute(ctx context.Context, fromQ, toQ string) (*Response, error) {
	return queryFlightRoute(ctx, s.pool, fromQ, toQ)
}

func (s *Oracle2Store) QueryQuestChain(ctx context.Context, query string) (*Response, error) {
	return queryQuestChain(ctx, s.pool, query)
}

func (s *Oracle2Store) QueryMapLocate(ctx context.Context, query string) (*Response, error) {
	return queryMapLocate(ctx, s.pool, query)
}

func (s *Oracle2Store) QueryDiff(_ context.Context, _ string) (*Response, error) {
	return nil, ErrLayerUnavailable
}
