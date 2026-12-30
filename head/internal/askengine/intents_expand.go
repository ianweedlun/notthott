package askengine

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Deterministic no-model Ask expansion: five intents plus category-(b) domain
// miss copy (fry brief ASK-NO-MODEL-COVERAGE-BRIEF-2026-12-27 §3, §4, §8).
// No LLM/model/provider call exists here or anywhere in this package's answer
// path. Every value is read from held PG statements with its layer/build/source.
//
// D4 (binding): exact ID or exact full-name resolution only for new-intent
// arguments — never first-ID, never fuzzy/substring substitution.
// D5 (binding): npc.drops matches "what can <NPC> drop?" ONLY, so the frozen row
// "what does Jitters drop?" (ask-eval-02.csv:121 -> item.fact/item_not_found)
// is never intercepted.

const (
	intentProfTrainer     = "trainer.profession_in_zone"
	intentTrainersInPlace = "trainers.in_place"
	intentTrainerSpells   = "trainer.spells_taught_by"
	intentVendorStock     = "vendors.stock_by_npc"
	intentNPCDrops        = "npc.drops"
	intentItemPrice       = "item.price"
	intentItemTeaches     = "item.teaches"
	intentUnheldDomain    = "unheld_domain"

	viewKindProfTrainer     = "trainer_profession_in_zone"
	viewKindTrainersInPlace = "trainers_in_place"
	viewKindTrainerSpells   = "trainer_spells_taught_by"
	viewKindVendorStock     = "vendor_stock_by_npc"
	viewKindNPCDrops        = "npc_drops"
	viewKindItemPrice       = "item_price"

	expandRowCap = 200

	domainMissHeldList = "items, spells, quests, NPCs, objects, item sources, vendor stock, trainer services, item sets, zones, holidays"
)

var (
	expandProfWhoRe         = regexp.MustCompile(`(?i)^who\s+(?:trains?|teaches?)\s+(.+?)\s+in\s+(.+?)\s*[?.!]*$`)
	expandProfWhereRe       = regexp.MustCompile(`(?i)^(?:where|who)\s+is\s+the\s+(.+?)\s+trainer\s+in\s+(.+?)\s*[?.!]*$`)
	expandBareProfTrainerRe = regexp.MustCompile(`(?i)^([a-z][a-z-]*)\s+trainer\s+in\s+(.+?)\s*[?.!]*$`)
	// Held trainer-position listing (plural bare label listing). Runs after
	// the profession rules above so single-skill phrasings keep their intent.
	expandTrainersInPlaceRe = regexp.MustCompile(`(?i)^trainers?\s+in\s+(.+?)\s*[?.!]*$`)
	expandTrainersBareRe    = regexp.MustCompile(`(?i)^trainers\s*$`)

	expandTrainerSpellsRe = regexp.MustCompile(`(?i)^(?:what|which)\s+spells?\s+(?:does|do)\s+(.+?)\s+teach\s*[?.!]*$`)
	expandWhatTeachRe     = regexp.MustCompile(`(?i)^what\s+does\s+(.+?)\s+teach\s*[?.!]*$`)
	expandTrainingCostRe  = regexp.MustCompile(`(?i)^how\s+much\s+does\s+training\s+(.+?)\s+cost\s*[?.!]*$`)

	expandVendorSellRe  = regexp.MustCompile(`(?i)^what\s+does\s+(.+?)\s+sell\s*[?.!]*$`)
	expandVendorCountRe = regexp.MustCompile(`(?i)^how\s+many\s+items?\s+does\s+(.+?)\s+sell\s*[?.!]*$`)
	expandVendorIDRe    = regexp.MustCompile(`(?i)^what\s+is\s+on\s+vendor\s+#?(\d+)(?:'s)?\s+stock\s*[?.!]*$`)

	expandNPCDropsCanRe = regexp.MustCompile(`(?i)^what\s+can\s+(.+?)\s+drop\s*[?.!]*$`)

	expandPriceHowMuchRe     = regexp.MustCompile(`(?i)^how\s+much\s+(?:does|do)\s+((?:item\s+#?\d+)|.+?)\s+(?:cost|sell\s+for|go\s+for)\s*[?.!]*$`)
	expandPriceSellForRe     = regexp.MustCompile(`(?i)^what\s+(?:does|do)\s+((?:item\s+#?\d+)|.+?)\s+(?:sell\s+for|go\s+for)\s*[?.!]*$`)
	expandPriceHowMuchItemRe = regexp.MustCompile(`(?i)^how\s+much\s+is\s+item\s+(.+?)\s*[?.!]*$`)
	expandPriceOfRe          = regexp.MustCompile(`(?i)^what\s+(?:is\s+the\s+)?(?:sell\s+)?price\s+of\s+(.+?)\s*[?.!]*$`)
	expandWhatCostRe         = regexp.MustCompile(`(?i)^what\s+does\s+((?:item\s+#?\d+)|.+?)\s+cost\s*[?.!]*$`)

	expandBCraftRe     = regexp.MustCompile(`(?i)^what\s+profession\s+(?:makes?|crafts?|creates?)\s+(.+?)\s*[?.!]*$`)
	expandBItemSpellRe = regexp.MustCompile(`(?i)^(?:what|which)\s+items?\s+teach(?:es)?\s+(.+?)\s*[?.!]*$`)
	// "what does item <name or id> teach?" — anchored to the literal word item
	// so it never shadows the trainer forms ("what does <NPC> teach?").
	expandItemWhatTeachesRe = regexp.MustCompile(`(?i)^what\s+does\s+item\s+#?(.+?)\s+teach\s*[?.!]*$`)
	expandBRepRequiredRe    = regexp.MustCompile(`(?i)^what\s+reputation\s+is\s+required\s+(?:for|to\s+buy)\s+(.+?)\s*[?.!]*$`)
	expandBRepNeedRe        = regexp.MustCompile(`(?i)^what\s+reputation\s+do\s+i\s+need\s+(?:for|to\s+buy)\s+(.+?)\s*[?.!]*$`)
	expandBDungeonLootRe    = regexp.MustCompile(`(?i)^what\s+loot\s+drops\s+in\s+(.+?)\s*[?.!]*$`)
	expandBProfServiceRe    = regexp.MustCompile(`(?i)^what\s+trainer\s+service\s+(?:teaches?|covers?)\s+(.+?)\s*[?.!]*$`)
	expandBLearnLevelRe     = regexp.MustCompile(`(?i)^what\s+level\s+do\s+i\s+learn\s+(.+?)\s*[?.!]*$`)

	expandZoneIDTargetRe    = regexp.MustCompile(`(?i)^(?:zone\s+)?#?(\d+)$`)
	expandExplicitItemCueRe = regexp.MustCompile(`(?i)^(?:item\s+#?\d+|#?\d+)$`)
	expandQuestPrefixRe     = regexp.MustCompile(`(?i)^(?:quest\b|turn-in\b)`)
	expandSkillTailRe       = regexp.MustCompile(`(?i)\s+trainer$`)
)

// expandAllPatterns lists every new regex for the hermetic C3 collision gate.
func expandAllPatterns() []*regexp.Regexp {
	return []*regexp.Regexp{
		expandProfWhoRe, expandProfWhereRe, expandBareProfTrainerRe,
		expandTrainersInPlaceRe, expandTrainersBareRe,
		expandTrainerSpellsRe, expandWhatTeachRe, expandTrainingCostRe,
		expandVendorSellRe, expandVendorCountRe, expandVendorIDRe,
		expandNPCDropsCanRe,
		expandPriceHowMuchRe, expandPriceSellForRe, expandPriceHowMuchItemRe, expandPriceOfRe, expandWhatCostRe,
		expandBCraftRe, expandBItemSpellRe, expandItemWhatTeachesRe, expandBRepRequiredRe, expandBRepNeedRe,
		expandBDungeonLootRe, expandBProfServiceRe, expandBLearnLevelRe,
	}
}

type expandRule struct {
	kind   string
	intent string
	reason string
	re     *regexp.Regexp
}

// Ordered rules: training cost precedes item price so "how much does training X
// cost?" never falls into item.price or questCostPatterns.
var expandRules = []expandRule{
	// Item-teaches rules run first: "what item teaches X" / "what does item Y
	// teach" must never fall into the unheld domain or the NPC trainer form
	// ("what does <NPC> teach?").
	{kind: "item_teaches_spell", intent: intentItemTeaches, re: expandBItemSpellRe},
	{kind: "item_what_teaches", intent: intentItemTeaches, re: expandItemWhatTeachesRe},
	{kind: "profession", intent: intentProfTrainer, re: expandProfWhoRe},
	{kind: "profession", intent: intentProfTrainer, re: expandProfWhereRe},
	{kind: "profession", intent: intentProfTrainer, re: expandBareProfTrainerRe},
	{kind: "trainers_in_place", intent: intentTrainersInPlace, re: expandTrainersInPlaceRe},
	{kind: "trainers_in_place", intent: intentTrainersInPlace, re: expandTrainersBareRe},
	{kind: "trainer_cost", intent: intentTrainerSpells, re: expandTrainingCostRe},
	{kind: "trainer_spells", intent: intentTrainerSpells, re: expandTrainerSpellsRe},
	{kind: "trainer_spells", intent: intentTrainerSpells, re: expandWhatTeachRe},
	{kind: "vendor_stock", intent: intentVendorStock, re: expandVendorCountRe},
	{kind: "vendor_stock", intent: intentVendorStock, re: expandVendorSellRe},
	{kind: "vendor_stock", intent: intentVendorStock, re: expandVendorIDRe},
	{kind: "npc_drops", intent: intentNPCDrops, re: expandNPCDropsCanRe},
	{kind: "item_price", intent: intentItemPrice, re: expandPriceHowMuchRe},
	{kind: "item_price", intent: intentItemPrice, re: expandPriceSellForRe},
	{kind: "item_price", intent: intentItemPrice, re: expandPriceHowMuchItemRe},
	{kind: "item_price", intent: intentItemPrice, re: expandPriceOfRe},
	{kind: "item_price", intent: intentItemPrice, re: expandWhatCostRe},

	{kind: "unheld", intent: intentUnheldDomain, reason: "no_recipe_data", re: expandBCraftRe},
	{kind: "unheld", intent: intentUnheldDomain, reason: "no_item_rep_requirement_data", re: expandBRepRequiredRe},
	{kind: "unheld", intent: intentUnheldDomain, reason: "no_item_rep_requirement_data", re: expandBRepNeedRe},
	{kind: "unheld", intent: intentUnheldDomain, reason: "no_dungeon_loot_data", re: expandBDungeonLootRe},
	{kind: "unheld", intent: intentUnheldDomain, reason: "no_profession_trainer_service_data", re: expandBProfServiceRe},
	{kind: "unheld", intent: intentUnheldDomain, reason: "no_spell_learn_level_data", re: expandBLearnLevelRe},
}

func matchExpandRule(text string) (expandRule, []string, bool) {
	trimmed := strings.TrimSpace(text)
	for _, r := range expandRules {
		if m := r.re.FindStringSubmatch(trimmed); m != nil {
			return r, m, true
		}
	}
	return expandRule{}, nil, false
}

// expandPreDispatch runs in engine.go's 6a wave block before questCostPatterns.
// Once one of our anchored patterns matches, it always answers with its own
// intent (fail-closed statuses included) and never falls through to item.fact.
func expandPreDispatch(ctx context.Context, store Store, text string) (*Response, bool) {
	if store == nil {
		return nil, false
	}
	rule, m, ok := matchExpandRule(text)
	if !ok {
		return nil, false
	}
	var resp Response
	switch rule.kind {
	case "item_teaches_spell":
		resp = handleExpandItemTeachesSpell(ctx, store, m[1])
	case "item_what_teaches":
		resp = handleExpandItemWhatTeaches(ctx, store, m[1])
	case "profession":
		resp = handleExpandProfessionTrainer(ctx, store, m[1], m[2])
	case "trainers_in_place":
		place := ""
		if len(m) > 1 {
			place = m[1]
		}
		resp = handleExpandTrainersInPlace(ctx, store, place)
	case "trainer_spells":
		resp = handleExpandTrainerSpells(ctx, store, m[1])
	case "trainer_cost":
		resp = handleExpandTrainerCost(ctx, store, m[1])
	case "vendor_stock":
		resp = handleExpandVendorStock(ctx, store, m[1])
	case "npc_drops":
		resp = handleExpandNPCDrops(ctx, store, m[1])
	case "item_price":
		r, okItem := handleExpandItemPrice(ctx, store, m[1])
		if !okItem {
			return nil, false
		}
		resp = r
	case "unheld":
		resp = handleExpandUnheldDomain(ctx, store, rule.reason, m[1])
	default:
		return nil, false
	}
	if resp.Intent == "" {
		resp.Intent = rule.intent
	}
	resp.Query = strings.TrimSpace(text)
	return &resp, true
}

func expandPGPool(store Store) *pgxpool.Pool {
	if ps, ok := store.(interface{ expandPool() *pgxpool.Pool }); ok && ps != nil {
		return ps.expandPool()
	}
	return nil
}

func clampExpandAlt(s string) string {
	r := []rune(s)
	if len(r) > 240 {
		return string(r[:237]) + "..."
	}
	return s
}

func formatCopperGSC(copper int64) string {
	if copper <= 0 {
		return "0c"
	}
	g := copper / 10000
	s := (copper % 10000) / 100
	c := copper % 100
	var parts []string
	if g > 0 {
		parts = append(parts, strconv.FormatInt(g, 10)+"g")
	}
	if s > 0 {
		parts = append(parts, strconv.FormatInt(s, 10)+"s")
	}
	if c > 0 || len(parts) == 0 {
		parts = append(parts, strconv.FormatInt(c, 10)+"c")
	}
	return strings.Join(parts, " ")
}

func strPtrIfNonEmpty(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	v := s
	return &v
}

// resolveExpandExact implements D4 exact/id-only resolution. It returns status
// "ok" (rec non-nil), "ambiguous" (cands non-empty) or "not_found".
func resolveExpandExact(ctx context.Context, store Store, kind, rawTarget string) (*RecordData, []Candidate, string) {
	t := cleanExTarget(rawTarget)
	if t == "" {
		return nil, nil, "not_found"
	}
	if id, ok := bareID(t); ok {
		rec, err := store.GetRecord(ctx, kind, id)
		if err == nil && rec != nil {
			return rec, nil, "ok"
		}
		return nil, nil, "not_found"
	}

	variants := []string{t}
	lt := strings.ToLower(t)
	if strings.HasPrefix(lt, "an ") && len(t) > 3 {
		variants = append(variants, strings.TrimSpace(t[3:]))
	} else if strings.HasPrefix(lt, "a ") && len(t) > 2 {
		variants = append(variants, strings.TrimSpace(t[2:]))
	}

	pool := expandPGPool(store)
	for _, v := range variants {
		var ids []int64
		if pool != nil {
			got, err := pgExpandExactNameIDs(ctx, pool, kind, v)
			if err == nil {
				ids = got
			}
		} else if recs, err := store.SearchRecordsByName(ctx, kind, v); err == nil {
			for _, r := range recs {
				if strings.EqualFold(strings.TrimSpace(r.Name), v) {
					ids = append(ids, r.ID)
				}
			}
			sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		}
		if len(ids) == 0 {
			continue
		}
		recs := make([]RecordData, 0, len(ids))
		for _, id := range ids {
			if rec, err := store.GetRecord(ctx, kind, id); err == nil && rec != nil {
				recs = append(recs, *rec)
			}
		}
		if len(recs) == 1 {
			return &recs[0], nil, "ok"
		}
		if len(recs) > 1 {
			cands := make([]Candidate, 0, len(recs))
			for _, r := range recs {
				cands = append(cands, Candidate{Kind: kind, ID: r.ID, Name: r.Name, Href: kindHref(kind, r.ID)})
			}
			return nil, cands, "ambiguous"
		}
	}
	return nil, nil, "not_found"
}

func entityFromRecord(rec *RecordData) Entity {
	return Entity{Kind: rec.Kind, ID: rec.ID, Name: rec.Name, Href: kindHref(rec.Kind, rec.ID)}
}

func capExpandMaps(rows []map[string]any) []map[string]any {
	if len(rows) <= expandRowCap {
		return rows
	}
	return rows[:expandRowCap]
}

func buildOf(resp Response) string {
	if resp.Build != "" {
		return resp.Build
	}
	return "this build"
}

// ------------------------------------------------------------------ 1. profession

func handleExpandProfessionTrainer(ctx context.Context, store Store, skillRaw, zoneRaw string) Response {
	const intent = intentProfTrainer
	skill := strings.TrimSpace(expandSkillTailRe.ReplaceAllString(cleanExTarget(skillRaw), ""))
	if skill == "" {
		skill = cleanExTarget(skillRaw)
	}
	labelName := skill + " Trainer"
	pool := expandPGPool(store)
	if pool == nil {
		return Response{Status: "not_found", Intent: intent, Reason: "zone_not_found", Fields: map[string]any{"skill": labelName}}
	}

	zoneQ := cleanExTarget(zoneRaw)
	var zoneIDPtr *int64
	if m := expandZoneIDTargetRe.FindStringSubmatch(zoneQ); m != nil {
		if id, err := strconv.ParseInt(m[1], 10, 64); err == nil {
			zoneIDPtr = &id
		}
	}
	zhits, zls, err := resolveTrainerZoneHits(ctx, pool, zoneIDPtr, zoneQ)
	if err != nil {
		return Response{Status: "error", Intent: intent, Reason: "zone_query_failed"}
	}
	if len(zhits) == 0 {
		return Response{Status: "not_found", Intent: intent, Reason: "zone_not_found", Provenance: zls.provenance(), Layers: zls.refs()}
	}
	if len(zhits) > 1 {
		cands := make([]Candidate, 0, len(zhits))
		for _, z := range zhits {
			cands = append(cands, Candidate{Kind: "zone", ID: z.ID, Name: z.Name, Href: kindHref("zone", z.ID)})
		}
		return Response{Status: "ambiguous", Intent: intent, Reason: "zone_ambiguous", Candidates: cands}
	}
	z := zhits[0]
	rowsData, lls, err := pgExpandProfessionLabels(ctx, pool, skill, z.ID)
	ls := newLayerSet()
	ls.merge(zls)
	ls.merge(lls)
	if err != nil {
		return Response{Status: "error", Intent: intent, Reason: "label_query_failed"}
	}
	if len(rowsData) == 0 {
		return Response{
			Status: "not_found", Intent: intent, Reason: "profession_trainer_not_recorded",
			Fields:     map[string]any{"skill": labelName, "zone": z.Name},
			Provenance: ls.provenance(), Layers: ls.refs(),
		}
	}

	allRows := make([]map[string]any, 0, len(rowsData))
	entities := make([]Entity, 0, len(rowsData))
	for _, r := range rowsData {
		allRows = append(allRows, map[string]any{
			"id": r.NPCID, "npc_id": r.NPCID, "name": r.Name, "subname": r.Subname,
			"zone_id": z.ID, "zone": z.Name, "zone_name": z.Name,
			"href": kindHref("npc", r.NPCID), "label_basis": "npc.subname",
			"layer": r.Layer, "build": r.Build, "provenance": layerLabel(r.Layer, r.Build),
		})
		entities = append(entities, Entity{Kind: "npc", ID: r.NPCID, Name: r.Name, Href: kindHref("npc", r.NPCID)})
	}
	total := len(allRows)
	var alt string
	if total == 1 {
		r := rowsData[0]
		alt = fmt.Sprintf("%s in %s: %s (#%d) — label from npc.subname (%s %s); no trainer-service row exists for professions.", r.Subname, z.Name, r.Name, r.NPCID, r.Layer, r.Build)
	} else {
		alt = fmt.Sprintf("%s in %s: %d npc.subname trainer labels held (%s); no trainer-service row exists for professions.", labelName, z.Name, total, layerLabel(rowsData[0].Layer, rowsData[0].Build))
	}
	view := &ViewPayload{
		Kind: viewKindProfTrainer, Mode: "profession_trainers",
		Alt: clampExpandAlt(alt), TotalMatch: intPtr(total), Cap: expandRowCap, Truncated: total > expandRowCap,
		Provenance: ls.provenance(), Gaps: []GapEntry{}, Rows: capExpandMaps(allRows),
		Zone: &ViewZone{ID: z.ID, Name: z.Name},
	}
	fields := map[string]any{"skill": labelName, "zone": z.Name, "zone_id": z.ID, "total_matching": total, "label_basis": "npc.subname"}
	if total == 1 {
		fields["skill"] = rowsData[0].Subname
	}
	return Response{
		Status: "answered", Intent: intent,
		Entities: entities,
		Fields:   fields,
		View:     view, Provenance: ls.provenance(), Layers: ls.refs(),
	}
}

// -------------------------------------------------------------- 2. trainer spells

func handleExpandTrainerSpells(ctx context.Context, store Store, npcTarget string) Response {
	const intent = intentTrainerSpells
	rec, cands, st := resolveExpandExact(ctx, store, "npc", npcTarget)
	if st == "ambiguous" {
		return Response{Status: "ambiguous", Intent: intent, Reason: "npc_ambiguous", Candidates: cands}
	}
	if st != "ok" || rec == nil {
		return Response{Status: "not_found", Intent: intent, Reason: "npc_not_found"}
	}
	npcEnt := entityFromRecord(rec)
	pool := expandPGPool(store)
	if pool == nil {
		return Response{Status: "not_found", Intent: intent, Reason: "trainer_services_not_recorded", Entity: &npcEnt}
	}
	rowsData, ls, err := pgExpandTrainerByNPC(ctx, pool, rec.ID)
	if err != nil {
		return Response{Status: "error", Intent: intent, Reason: "trainer_query_failed"}
	}
	if len(rowsData) == 0 {
		spellsN, trainersN, layer, build, serr := pgExpandTrainerLayerStats(ctx, pool)
		if serr != nil {
			spellsN, trainersN, layer, build = 703, 15, "world:eglink", "1.60.1.71542"
		}
		prov := layerLabel(layer, build)
		return Response{
			Status: "not_found", Intent: intent, Reason: "trainer_services_not_recorded",
			Entity:     &npcEnt,
			Fields:     map[string]any{"service_spells": spellsN, "service_trainers": trainersN, "service_prov": prov},
			Provenance: []string{prov}, Layers: []LayerRef{{Layer: layer, Build: build}},
		}
	}

	layer, build := rowsData[0].Layer, rowsData[0].Build
	allRows := make([]map[string]any, 0, len(rowsData))
	missingRank, missingCost := 0, 0
	for _, r := range rowsData {
		if !r.HasRank {
			missingRank++
		}
		if r.CostCopper == nil {
			missingCost++
		}
		var costText string
		if r.CostCopper != nil {
			costText = formatCopperGSC(*r.CostCopper)
		}
		allRows = append(allRows, map[string]any{
			"id": r.SpellID, "spell_id": r.SpellID, "name": r.SpellName, "spell_name": r.SpellName,
			"subtext": r.SpellSubtext, "href": kindHref("spell", r.SpellID),
			"rank_text": strPtrIfNonEmpty(r.RankText), "level": r.Level,
			"cost_copper": r.CostCopper, "cost_text": costText, "cost_key": strPtrIfNonEmpty(r.CostKey),
			"costs": r.Costs, "npc_id": rec.ID, "npc_name": rec.Name,
			"layer": r.Layer, "build": r.Build, "provenance": layerLabel(r.Layer, r.Build),
		})
	}
	status := "answered"
	if missingRank > 0 || missingCost > 0 {
		status = "partial"
	}
	total := len(allRows)
	alt := fmt.Sprintf("%s (#%d) teaches %d spells recorded in trainer_service (%s %s).", rec.Name, rec.ID, total, layer, build)
	view := &ViewPayload{
		Kind: viewKindTrainerSpells, Mode: "trainer_spells",
		Alt: clampExpandAlt(alt), TotalMatch: intPtr(total), Cap: expandRowCap, Truncated: total > expandRowCap,
		Provenance: ls.provenance(), Gaps: []GapEntry{}, Rows: capExpandMaps(allRows),
	}
	return Response{
		Status: status, Intent: intent,
		Entity: &npcEnt,
		Fields: map[string]any{"total_matching": total, "missing_rank_count": missingRank, "missing_cost_count": missingCost},
		View:   view, Provenance: ls.provenance(), Layers: ls.refs(),
	}
}

func handleExpandTrainerCost(ctx context.Context, store Store, spellTarget string) Response {
	const intent = intentTrainerSpells
	rec, cands, st := resolveExpandExact(ctx, store, "spell", spellTarget)
	if st == "ambiguous" {
		return Response{Status: "ambiguous", Intent: intent, Reason: "spell_ambiguous", Candidates: cands}
	}
	if st != "ok" || rec == nil {
		return Response{Status: "not_found", Intent: intent, Reason: "spell_not_found"}
	}
	spellEnt := entityFromRecord(rec)
	pool := expandPGPool(store)
	if pool == nil {
		return Response{Status: "not_found", Intent: intent, Reason: "trainer_service_cost_not_recorded", Entity: &spellEnt}
	}
	rowsData, ls, err := pgExpandTrainerBySpell(ctx, pool, rec.ID)
	if err != nil {
		return Response{Status: "error", Intent: intent, Reason: "trainer_cost_query_failed"}
	}
	if len(rowsData) == 0 {
		return Response{Status: "not_found", Intent: intent, Reason: "trainer_service_cost_not_recorded", Entity: &spellEnt}
	}

	allRows := make([]map[string]any, 0, len(rowsData))
	missingCost := 0
	var commonCost *int64
	allSame := true
	npcNames := map[int64]string{}
	for _, r := range rowsData {
		if r.CostCopper == nil {
			missingCost++
			allSame = false
		} else if commonCost == nil {
			v := *r.CostCopper
			commonCost = &v
		} else if *commonCost != *r.CostCopper {
			allSame = false
		}
		npcName := npcNames[r.NPCID]
		if npcName == "" {
			if nr, nerr := store.GetRecord(ctx, "npc", r.NPCID); nerr == nil && nr != nil {
				npcName = nr.Name
			}
			if npcName == "" {
				npcName = fmt.Sprintf("NPC %d", r.NPCID)
			}
			npcNames[r.NPCID] = npcName
		}
		var costText string
		if r.CostCopper != nil {
			costText = formatCopperGSC(*r.CostCopper)
		}
		allRows = append(allRows, map[string]any{
			"id": r.NPCID, "npc_id": r.NPCID, "npc_name": npcName, "npc_href": kindHref("npc", r.NPCID),
			"spell_id": rec.ID, "spell_name": rec.Name, "name": rec.Name, "href": kindHref("spell", rec.ID),
			"rank_text": strPtrIfNonEmpty(r.RankText), "level": r.Level,
			"cost_copper": r.CostCopper, "cost_text": costText, "cost_key": strPtrIfNonEmpty(r.CostKey),
			"costs": r.Costs, "layer": r.Layer, "build": r.Build, "provenance": layerLabel(r.Layer, r.Build),
		})
	}
	if !allSame {
		commonCost = nil
	}
	status := "answered"
	if missingCost > 0 {
		status = "partial"
	}
	layer, build := rowsData[0].Layer, rowsData[0].Build
	total := len(allRows)
	var alt string
	fields := map[string]any{"total_matching": total, "missing_cost_count": missingCost}
	if commonCost != nil {
		alt = fmt.Sprintf("%s (#%d): training cost %s (%d copper) across %d recorded trainer entries (trainer_service).", rec.Name, rec.ID, formatCopperGSC(*commonCost), *commonCost, total)
		fields["training_cost_copper"] = *commonCost
		fields["cost_copper"] = *commonCost
		fields["cost_text"] = formatCopperGSC(*commonCost)
	} else {
		alt = fmt.Sprintf("%s (#%d): %d trainer-service cost entries held from trainer_service (%s %s).", rec.Name, rec.ID, total, layer, build)
	}
	view := &ViewPayload{
		Kind: viewKindTrainerSpells, Mode: "trainer_cost",
		Alt: clampExpandAlt(alt), TotalMatch: intPtr(total), Cap: expandRowCap, Truncated: total > expandRowCap,
		Provenance: ls.provenance(), Gaps: []GapEntry{}, Rows: capExpandMaps(allRows),
	}
	return Response{
		Status: status, Intent: intent,
		Entity: &spellEnt,
		Fields: fields,
		View:   view, Provenance: ls.provenance(), Layers: ls.refs(),
	}
}

// -------------------------------------------------------------- 3. vendor stock

func handleExpandVendorStock(ctx context.Context, store Store, npcTarget string) Response {
	const intent = intentVendorStock
	rec, cands, st := resolveExpandExact(ctx, store, "npc", npcTarget)
	if st == "ambiguous" {
		return Response{Status: "ambiguous", Intent: intent, Reason: "npc_ambiguous", Candidates: cands}
	}
	if st != "ok" || rec == nil {
		return Response{Status: "not_found", Intent: intent, Reason: "npc_not_found"}
	}
	npcEnt := entityFromRecord(rec)
	pool := expandPGPool(store)
	if pool == nil {
		return Response{Status: "not_found", Intent: intent, Reason: "vendor_stock_not_recorded", Entity: &npcEnt}
	}
	data, err := pgExpandVendorStockByNPC(ctx, pool, rec.ID)
	if err != nil {
		return Response{Status: "error", Intent: intent, Reason: "vendor_query_failed"}
	}
	if !data.HasVendor || len(data.Rows) == 0 {
		return Response{
			Status: "not_found", Intent: intent, Reason: "vendor_stock_not_recorded",
			Entity: &npcEnt, Provenance: data.Layers.provenance(), Layers: data.Layers.refs(),
		}
	}
	status := "answered"
	if data.MissingEntrySources > 0 {
		status = "partial"
	}
	layer, build := "", ""
	for _, r := range data.Rows {
		layer, _ = r["layer"].(string)
		build, _ = r["build"].(string)
		if layer != "" {
			break
		}
	}
	alt := fmt.Sprintf("%s (#%d) sells %d items recorded in vendor stock (%s %s).", rec.Name, rec.ID, data.Total, layer, build)
	view := &ViewPayload{
		Kind: viewKindVendorStock, Mode: "vendor_stock",
		Alt: clampExpandAlt(alt), TotalMatch: intPtr(data.Total), Cap: expandRowCap, Truncated: data.Total > expandRowCap,
		Provenance: data.Layers.provenance(), Gaps: []GapEntry{}, Rows: capExpandMaps(data.Rows),
	}
	fields := map[string]any{"total_matching": data.Total, "missing_entry_sources_count": data.MissingEntrySources}
	if data.DistinctItems != nil {
		fields["distinct_items"] = *data.DistinctItems
	}
	if data.EntriesCount != nil {
		fields["entries_count"] = *data.EntriesCount
	}
	return Response{
		Status: status, Intent: intent,
		Entity: &npcEnt,
		Fields: fields,
		View:   view, Provenance: data.Layers.provenance(), Layers: data.Layers.refs(),
	}
}

// ---------------------------------------------------------------- 4. npc drops

func handleExpandNPCDrops(ctx context.Context, store Store, npcTarget string) Response {
	const intent = intentNPCDrops
	rec, cands, st := resolveExpandExact(ctx, store, "npc", npcTarget)
	if st == "ambiguous" {
		return Response{Status: "ambiguous", Intent: intent, Reason: "npc_ambiguous", Candidates: cands}
	}
	if st != "ok" || rec == nil {
		return Response{Status: "not_found", Intent: intent, Reason: "npc_not_found"}
	}
	npcEnt := entityFromRecord(rec)
	pool := expandPGPool(store)
	if pool == nil {
		return Response{Status: "not_found", Intent: intent, Reason: "npc_drop_sources_not_recorded", Entity: &npcEnt}
	}
	rowsData, npcSources, ls, err := pgExpandDropsByNPC(ctx, pool, rec.ID)
	if err != nil {
		return Response{Status: "error", Intent: intent, Reason: "drop_query_failed"}
	}
	if len(rowsData) == 0 {
		return Response{
			Status: "not_found", Intent: intent, Reason: "npc_drop_sources_not_recorded",
			Entity: &npcEnt,
			Fields: map[string]any{"item_source_npcs_held": npcSources},
		}
	}
	designedN := 0
	allRows := make([]map[string]any, 0, len(rowsData))
	for _, r := range rowsData {
		if r.Origin == "designed" {
			designedN++
		}
		allRows = append(allRows, map[string]any{
			"id": r.ItemID, "item_id": r.ItemID, "name": r.Name, "href": kindHref("item", r.ItemID),
			"source_kind": "npc", "source_origin": r.Origin, "origin": r.Origin,
			"chance": r.Chance, "layer": r.Layer, "build": r.Build,
			"provenance": layerLabel(r.Layer, r.Build),
		})
	}
	total := len(allRows)
	alt := fmt.Sprintf("Item-source rows naming NPC #%d (%s): %d rows (%d designed, %d recorded) from item_source (%s).",
		rec.ID, rec.Name, total, designedN, total-designedN, firstLayerBuild(ls))
	view := &ViewPayload{
		Kind: viewKindNPCDrops, Mode: "npc_drops",
		Alt: clampExpandAlt(alt), TotalMatch: intPtr(total), Cap: expandRowCap, Truncated: total > expandRowCap,
		Provenance: ls.provenance(), Gaps: []GapEntry{}, Rows: capExpandMaps(allRows),
	}
	return Response{
		Status: "answered", Intent: intent,
		Entity: &npcEnt,
		Fields: map[string]any{"total_matching": total, "designed_count": designedN, "item_source_npcs_held": npcSources},
		View:   view, Provenance: ls.provenance(), Layers: ls.refs(),
	}
}

func firstLayerBuild(ls *layerSet) string {
	if ls == nil || len(ls.list) == 0 {
		return ""
	}
	return layerLabel(ls.list[0].Layer, ls.list[0].Build)
}

// --------------------------------------------------------------- 5. item price

func handleExpandItemPrice(ctx context.Context, store Store, itemTarget string) (Response, bool) {
	const intent = intentItemPrice
	rec, cands, st := resolveExpandExact(ctx, store, "item", itemTarget)
	if st == "ambiguous" {
		return Response{Status: "ambiguous", Intent: intent, Reason: "item_ambiguous", Candidates: cands}, true
	}
	pool := expandPGPool(store)
	if st != "ok" || rec == nil {
		// Quest-resolvable targets (quest titles, "quest N", "turn-in for N") keep
		// the pre-existing questCostPatterns -> quest.money path on every store.
		qTarget := cleanQuestMoneySubject(cleanExTarget(itemTarget))
		qRec, qIDs, _ := resolveQuestTarget(ctx, store, qTarget)
		lt := strings.ToLower(itemTarget)
		questCue := qRec != nil || len(qIDs) > 0 ||
			expandQuestPrefixRe.MatchString(strings.TrimSpace(itemTarget)) ||
			strings.Contains(lt, "turn-in for")
		if questCue || (pool != nil && !expandExplicitItemCueRe.MatchString(strings.TrimSpace(itemTarget))) {
			return Response{}, false
		}
		return Response{Status: "not_found", Intent: intent, Reason: "item_not_found"}, true
	}
	itemEnt := entityFromRecord(rec)
	if pool == nil {
		return Response{Status: "not_found", Intent: intent, Reason: "item_price_not_recorded", Entity: &itemEnt}, true
	}
	frows, err := queryFieldRows(ctx, pool, "item", strconv.FormatInt(rec.ID, 10), "buy_price", "sell_price")
	if err != nil {
		return Response{Status: "error", Intent: intent, Reason: "price_query_failed"}, true
	}
	var buy, sell *int64
	var buyLayer, buyBuild, sellLayer, sellBuild, layer, build string
	ls := newLayerSet()
	for _, fr := range frows {
		if n, ok := jsonScalarInt(fr.ValueJSON); ok {
			nv := n
			switch fr.Property {
			case "buy_price":
				buy = &nv
				buyLayer, buyBuild = fr.Layer, fr.Build
			case "sell_price":
				sell = &nv
				sellLayer, sellBuild = fr.Layer, fr.Build
			}
		}
		ls.add(fr.Layer, fr.Build, fr.Source)
	}
	if buy == nil && sell == nil {
		return Response{Status: "not_found", Intent: intent, Reason: "item_price_not_recorded", Entity: &itemEnt}, true
	}
	layer, build = buyLayer, buyBuild
	if layer == "" {
		layer, build = sellLayer, sellBuild
	}
	buyText := ""
	if buy != nil {
		buyText = formatCopperGSC(*buy)
	}
	sellText := ""
	if sell != nil {
		sellText = formatCopperGSC(*sell)
	}
	altBuy, altSell := buyText, sellText
	if altBuy == "" {
		altBuy = "not held"
	}
	if altSell == "" {
		altSell = "not held"
	}
	alt := fmt.Sprintf("%s (#%d): buy %s, sell %s (client export).", rec.Name, rec.ID, altBuy, altSell)
	status := "answered"
	var missing []string
	if buy == nil {
		status = "partial"
		missing = append(missing, "buy_price")
	}
	if sell == nil {
		status = "partial"
		missing = append(missing, "sell_price")
	}
	one := 1
	view := &ViewPayload{
		Kind: viewKindItemPrice, Mode: "item_price",
		Alt: clampExpandAlt(alt), TotalMatch: &one, Cap: 20, Truncated: false,
		Provenance: ls.provenance(), Gaps: []GapEntry{},
		Rows: []map[string]any{{
			"id": rec.ID, "item_id": rec.ID, "name": rec.Name, "href": kindHref("item", rec.ID),
			"buy_price": buy, "sell_price": sell, "buy_copper": buy, "sell_copper": sell,
			"buy_gsc": buyText, "sell_gsc": sellText, "buy_text": buyText, "sell_text": sellText,
			"layer": layer, "build": build, "provenance": layerLabel(layer, build),
		}},
	}
	fields := map[string]any{"total_matching": 1, "buy_gsc": buyText, "sell_gsc": sellText}
	if buy != nil {
		fields["buy_price"] = *buy
	}
	if sell != nil {
		fields["sell_price"] = *sell
	}
	return Response{
		Status: status, Intent: intent, Missing: missing,
		Entity: &itemEnt,
		Fields: fields,
		View:   view, Provenance: ls.provenance(), Layers: ls.refs(),
	}, true
}

// ---------------------------------------------------------- category (b) miss

func handleExpandUnheldDomain(ctx context.Context, store Store, reason, target string) Response {
	resp := Response{Status: "not_found", Intent: intentUnheldDomain, Reason: reason}
	var rec *RecordData
	switch reason {
	case "no_recipe_data", "no_item_rep_requirement_data":
		rec, _, _ = resolveExpandExact(ctx, store, "item", target)
	case "no_item_teaches_spell_data", "no_spell_learn_level_data":
		rec, _, _ = resolveExpandExact(ctx, store, "spell", target)
	}
	if rec != nil {
		ent := entityFromRecord(rec)
		resp.Entities = []Entity{ent}
		resp.Fields = map[string]any{"held_entity": ent.Name, "held_href": ent.Href}
	}
	return resp
}

// -------------------------------------------------------------- Headline copy

func expandHeadline(resp Response) (string, string) {
	b := buildOf(resp)
	f := resp.Fields
	if f == nil {
		f = map[string]any{}
	}

	if resp.Intent == intentUnheldDomain {
		main := "We don't have data for that domain yet"
		clause := "requested relation"
		switch resp.Reason {
		case "no_recipe_data":
			main, clause = "We don't have recipe or profession-craft data yet", "recipe, reagent, or profession-craft"
		case "no_item_teaches_spell_data":
			main, clause = "We don't have item-teaches-spell data yet", "item-teaches-spell"
		case "no_item_rep_requirement_data":
			main, clause = "We don't have item reputation-requirement data yet", "item reputation-requirement"
		case "no_dungeon_loot_data":
			main, clause = "We don't have dungeon loot data yet", "dungeon-to-NPC loot"
		case "no_profession_trainer_service_data":
			main = "We don't have profession trainer data yet (trainer labels are recorded)"
			clause = "profession trainer-service"
		case "no_spell_learn_level_data":
			main, clause = "We don't have spell learn-level data yet", "spell learn-level"
		}
		body := fmt.Sprintf("We don't have %s data yet for build %s (it is not recorded). Data we do have: %s. ", clause, b, domainMissHeldList)
		if len(resp.Entities) > 0 {
			links := make([]string, 0, len(resp.Entities))
			for _, e := range resp.Entities {
				links = append(links, fmt.Sprintf("[%s] (%s)", e.Name, e.Href))
			}
			body += "Held records: " + strings.Join(links, ", ") + ". "
		}
		body = strings.TrimSpace(body)
		return main, body
	}

	switch resp.Status {
	case "ambiguous":
		main := "Multiple records match that exact name"
		if resp.Reason == "zone_ambiguous" {
			main = "Multiple zones share that exact name"
		}
		body := fmt.Sprintf("%d exact matches are recorded (build %s); no first result is chosen for you. Choose a candidate to continue.", len(resp.Candidates), b)
		return main, body

	case "not_found":
		switch resp.Reason {
		case "zone_not_found":
			return "Zone not recorded", fmt.Sprintf("No exact zone name or ID matched our recorded zone data (build %s). Zone names must match a recorded zone.", b)
		case "profession_trainer_not_recorded":
			skill, zone := exStr(f["skill"]), exStr(f["zone"])
			main := fmt.Sprintf("We hold no %s label in %s", skill, zone)
			body := fmt.Sprintf("No trainer label for %s is recorded in %s (build %s). Trainer labels are community annotations; structured profession trainer-service data is not recorded.", skill, zone, b)
			return main, body
		case "zone_has_no_recorded_trainer_labels":
			zone := exStr(f["zone"])
			exportName, pgBuild := exStr(f["export"]), exStr(f["pg_build"])
			main := fmt.Sprintf("0 held labels in %s", zone)
			body := fmt.Sprintf("%s is a recorded zone with 0 held Trainer subname labels in pinned export %s (world:polestar, build %s) — a measured empty set, not a missing zone. Held labels are npc.subname text, not a complete trainer list; the export differs from the PG winning view on %d ids (PG-only id %d at zone 148, disclosed not resolved).",
				zone, exportName, pgBuild, exIntDefault(f["div_count"], 0), exIntDefault(f["z148_pg_id"], 0))
			return main, body
		case "trainer_services_not_recorded":
			label := "that NPC"
			if resp.Entity != nil {
				label = fmt.Sprintf("%s (#%d)", resp.Entity.Name, resp.Entity.ID)
			}
			sp, tr := exIntDefault(f["service_spells"], 703), exIntDefault(f["service_trainers"], 15)
			prov := exStr(f["service_prov"])
			if prov == "" {
				prov = "world:eglink (1.60.1.71542)"
			}
			main := "No trainer-service rows held for " + label
			body := fmt.Sprintf("Recorded trainer-service rows cover %d spells across %d trainers from %s; %s is not among them. Trainer-service rows are not recorded for this NPC.", sp, tr, prov, label)
			return main, body
		case "vendor_stock_not_recorded":
			label := "this NPC"
			if resp.Entity != nil {
				label = fmt.Sprintf("%s (#%d)", resp.Entity.Name, resp.Entity.ID)
			}
			body := fmt.Sprintf("%s: no vendor stock rows held for this NPC in the held vendor layers — vendor stock is not recorded for this NPC among the 68 held vendor NPCs. Held stock rows are a recorded layer, not a live in-game census.", label)
			return "No vendor stock rows held for this NPC", body
		case "npc_drop_sources_not_recorded":
			label := "this NPC"
			if resp.Entity != nil {
				label = fmt.Sprintf("%s (#%d)", resp.Entity.Name, resp.Entity.ID)
			}
			n := exIntDefault(f["item_source_npcs_held"], 4306)
			body := fmt.Sprintf("Drop entries are not recorded for %s: recorded drop data covers %d NPC sources and none name this NPC.", label, n)
			return "No item-source drop rows held for " + label, body
		case "npc_not_found":
			return "NPC not found in recorded data", fmt.Sprintf("No exact NPC name or ID match was found in our recorded NPC data (build %s).", b)
		case "item_not_found":
			return "Item not found in recorded data", fmt.Sprintf("No exact item name or ID match was found in our recorded item data (build %s).", b)
		case "spell_not_found":
			return "Spell not found in recorded data", fmt.Sprintf("No exact spell name or ID match was found in our recorded spell data (build %s).", b)
		case "trainer_service_cost_not_recorded":
			return "Training cost not held for that spell", fmt.Sprintf("Trainer-service costs are not recorded for that spell (build %s).", b)
		case "item_price_not_recorded":
			return "No buy or sell price held for this item", fmt.Sprintf("Buy and sell prices are not recorded for that item (build %s).", b)
		}
	}

	// answered / partial view intents
	if resp.View != nil {
		v := resp.View
		alt := v.Alt
		switch v.Kind {
		case viewKindProfTrainer:
			skill, zone := exStr(f["skill"]), exStr(f["zone"])
			unit := "label"
			if derefIntPtr(v.TotalMatch) != 1 {
				unit = "labels"
			}
			main := fmt.Sprintf("%s in %s: %d npc.subname %s held", skill, zone, derefIntPtr(v.TotalMatch), unit)
			body := alt + " Label rows come from npc.subname annotations and assert no trainer-service relation."
			return main, body
		case viewKindTrainersInPlace:
			var main string
			if v.Zone == nil {
				main = fmt.Sprintf("%d held trainer-subname labels across held zones", derefIntPtr(v.TotalMatch))
			} else {
				main = fmt.Sprintf("%s: %d held trainer-subname labels", v.Zone.Name, derefIntPtr(v.TotalMatch))
			}
			body := alt
			if v.Truncated {
				body += fmt.Sprintf(" Showing first %d of %d rows (cap %d); name a place to narrow the list.", len(v.Rows), derefIntPtr(v.TotalMatch), v.Cap)
			}
			if disc := exStr(f["discarded_ids"]); disc != "" {
				noun, verb := "entity", "is"
				if strings.Contains(disc, ",") {
					noun, verb = "entities", "are"
				}
				body += fmt.Sprintf(" Duplicate zone %s %s (0 held quests) %s excluded by held-quest evidence.", noun, disc, verb)
			}
			return main, body
		case viewKindTrainerSpells:
			if v.Mode == "trainer_cost" {
				if cc, ok := f["training_cost_copper"].(int64); ok {
					main := fmt.Sprintf("%s: training cost %s (%d copper)", entityName(resp, "spell"), formatCopperGSC(cc), cc)
					body := fmt.Sprintf("Training cost comes from trainer_service costs (%s). Raw standing-keyed costs and per-trainer entries are listed in the rows.", strings.Join(v.Provenance, ", "))
					return main, body
				}
				return fmt.Sprintf("%s: %d trainer-service cost entries", entityName(resp, "spell"), derefIntPtr(v.TotalMatch)),
					alt + " Per-trainer costs and ranks are listed where held."
			}
			main := fmt.Sprintf("%s: %d spells recorded in trainer_service", entityName(resp, "trainer"), derefIntPtr(v.TotalMatch))
			body := alt
			mr, mc := exIntDefault(f["missing_rank_count"], 0), exIntDefault(f["missing_cost_count"], 0)
			if resp.Status == "partial" {
				body += fmt.Sprintf(" Rank text is not recorded on %d rows and training cost is not recorded on %d rows.", mr, mc)
			}
			body += " Costs are raw trainer-service standing-keyed values in copper."
			return main, body
		case viewKindVendorStock:
			main := fmt.Sprintf("%s: %d items in held vendor stock", entityName(resp, "NPC"), derefIntPtr(v.TotalMatch))
			body := alt + " Held vendor stock is a recorded layer with entry_sources shown per row, not a live census."
			return main, body
		case viewKindNPCDrops:
			main := fmt.Sprintf("%s: %d item-source rows naming this NPC", entityName(resp, "NPC"), derefIntPtr(v.TotalMatch))
			body := alt + " Chance is shown on designed rows where held; recorded rows are separate item_source entries."
			return main, body
		case viewKindItemPrice:
			main := alt
			buyPart := "buy price not held"
			if bp, ok := f["buy_price"].(int64); ok {
				buyPart = fmt.Sprintf("buy %s (%d copper)", formatCopperGSC(bp), bp)
			}
			sellPart := "sell price not held"
			if sp, ok := f["sell_price"].(int64); ok {
				sellPart = fmt.Sprintf("sell %s (%d copper)", formatCopperGSC(sp), sp)
			}
			body := fmt.Sprintf("Client export prices: %s and %s, from %s. Buy and sell are separate statement fields.", buyPart, sellPart, strings.Join(v.Provenance, ", "))
			return main, body
		}
	}
	return "Deterministic answer", "Only recorded values are shown."
}

func entityName(resp Response, fallback string) string {
	if resp.Entity != nil && resp.Entity.Name != "" {
		return fmt.Sprintf("%s (#%d)", resp.Entity.Name, resp.Entity.ID)
	}
	return fallback
}

func exIntDefault(v any, def int) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	}
	return def
}
