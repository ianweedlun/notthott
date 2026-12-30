package askengine

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	maxEditDistance        = 2
	minTypedFragmentLength = 6
	sessionVersion         = 1
)

func kindHref(kind string, id int64) string {
	switch kind {
	case "item":
		return fmt.Sprintf("/items/%d", id)
	case "quest":
		return fmt.Sprintf("/quests/%d", id)
	case "npc":
		return fmt.Sprintf("/npcs/%d", id)
	case "object":
		return fmt.Sprintf("/objects/%d", id)
	case "spell":
		return fmt.Sprintf("/spells/%d", id)
	case "faction", "reputation":
		return fmt.Sprintf("/factions/%d", id)
	case "item_set":
		return fmt.Sprintf("/item-sets/%d", id)
	case "dungeon":
		return fmt.Sprintf("/dungeons/%d", id)
	case "zone":
		return fmt.Sprintf("/zones/%d", id)
	case "vendor":
		// The vendors.sold_by rows link the vendor NPC's /vendors/{id} stock
		// record (world:eglink community sample), not the /npcs/{id} page.
		return fmt.Sprintf("/vendors/%d", id)
	// No "trainer_service" case on purpose: trainer rows link the NPC record
	// surface (/npcs/{id}) directly at their call sites (intents_held.go),
	// because a trainer_service statement has no dedicated record page.
	default:
		return ""
	}
}

// Ask answers one deterministic query, optionally updating a SessionState.
// Never guesses, never uses an LLM, and surfaces missing vs empty_text explicitly.
func Ask(ctx context.Context, store Store, query string, state *SessionState) Response {
	text := strings.TrimSpace(query)
	if text == "" {
		return Response{Status: "error", Intent: "unknown", Query: query, Reason: "empty_query"}
	}
	if state == nil {
		resp := dispatch(ctx, store, text, nil)
		resp = crossKindQuestTitleFallback(ctx, store, text, resp)
		if resp.Query == "" {
			resp.Query = text
		}
		if resp.Build == "" && store != nil {
			resp.Build = store.BuildMeta(ctx)
		}
		normalizeView(resp.View)
		return resp
	}

	sess := cloneSession(state)
	var resp Response
	var event string
	if frag, ok := followupFragment(text, sess); ok {
		if correctionRe.MatchString(text) {
			event = "correction"
		} else {
			event = "followup"
		}
		resp = followupAnswer(ctx, store, text, frag, sess)
	} else {
		resp = dispatch(ctx, store, text, sess)
		resp = crossKindQuestTitleFallback(ctx, store, text, resp)
		switch resp.Status {
		case "answered", "partial":
			usesSessionSide := isCompareQuery(text) &&
				(len(extractIDs(text, "item"))+len(extractIDs(text, "spell"))) == 1 &&
				sess.Entity != nil && sess.Entity.Kind == "item"
			if correctionRe.MatchString(text) {
				event = "correction"
			} else if usesSessionSide {
				event = "followup"
			} else {
				event = "new"
			}
		case "ambiguous", "clarify":
			event = "clarify"
		default:
			event = "not_found"
		}
	}

	commit := resp.Status == "answered" || resp.Status == "partial"
	sess = touchSession(sess, event, &resp, text, commit)
	resp.Session = sess
	resp.SessionEvent = event
	if resp.Query == "" {
		resp.Query = text
	}
	if resp.Build == "" && store != nil {
		resp.Build = store.BuildMeta(ctx)
	}
	normalizeView(resp.View)
	return resp
}

func dispatch(ctx context.Context, store Store, text string, sess *SessionState) Response {
	// 1. Diff
	for _, pat := range diffPatterns {
		if pat.MatchString(text) {
			r, err := store.QueryDiff(ctx, text)
			if err != nil {
				if errors.Is(err, ErrLayerUnavailable) {
					// The diff layer is not attached in this build: say so
					// honestly and point at the /diff page instead of
					// clarifying in circles.
					return Response{
						Status:  "partial",
						Intent:  "diff",
						Reason:  "diff_layer_unavailable",
						Fields:  map[string]any{"url": "/diff"},
						Missing: []string{"diff_layer"},
						View:    diffView(),
					}
				}
				return Response{Status: "error", Intent: "diff", Reason: err.Error()}
			}
			if r != nil {
				return *r
			}
		}
	}

	// 2. Rank
	if isRankQuery(text) {
		return rankAnswer(ctx, store, text)
	}

	// 3. Compare
	if isCompareQuery(text) {
		return compareAnswer(ctx, store, text, sess)
	}

	// 4. Flight route / measured flight duration
	if fromQ, toQ, ok := parseTravelFlight(text); ok {
		return travelFlightAnswer(ctx, store, fromQ, toQ)
	}
	if place := flightDeparturePlace(text); place != "" {
		return flightDeparturesAnswer(ctx, store, place)
	}
	for i, pat := range routePatterns {
		if m := pat.FindStringSubmatch(text); m != nil {
			var fromQ, toQ string
			switch i {
			case 0:
				fromQ, toQ = strings.TrimSpace(m[1]), strings.TrimSpace(m[2])
			case 1:
				fromQ = strings.TrimSpace(m[1])
			case 2:
				toQ = strings.TrimSpace(m[1])
			}
			if toQ == "" {
				return Response{Status: "clarify", Intent: "route_flight", Reason: "route_missing_destination"}
			}
			r, err := store.QueryFlightRoute(ctx, fromQ, toQ)
			if err != nil {
				if errors.Is(err, ErrLayerUnavailable) {
					return Response{Status: "clarify", Intent: "route_flight", Reason: "route_layer_unavailable"}
				}
				return Response{Status: "error", Intent: "route_flight", Reason: err.Error()}
			}
			if r != nil {
				return *r
			}
		}
	}

	// 5. Quest chain
	for _, pat := range chainPatterns {
		if pat.MatchString(text) {
			r, err := store.QueryQuestChain(ctx, text)
			if err != nil {
				if errors.Is(err, ErrLayerUnavailable) {
					return Response{Status: "clarify", Intent: "chain", Reason: "chain_layer_unavailable"}
				}
				return Response{Status: "error", Intent: "chain", Reason: err.Error()}
			}
			if r != nil {
				return *r
			}
		}
	}

	// 6. Item crafting recipes (explicit craft phrasings; same item.sources data).
	for _, pat := range itemCraftPatterns {
		if m := pat.FindStringSubmatch(text); m != nil {
			target := strings.Trim(m[1], " ?.")
			if target != "" {
				return itemCraftAnswer(ctx, store, target)
			}
		}
	}

	// 6-ck. Item crafting skill-up breakpoints ("at what skill does item <id>
	// turn grey/yellow?", "at what skill does item <id> go grey?", "when does
	// item <id> turn grey?"). Narrow and collision-free; unresolved targets and
	// non-craftable "when does" targets fall through unchanged.
	if r, ok := craftBreakpointsPreDispatch(ctx, store, text); ok {
		return *r
	}

	// 6-ls. Item limited-stock restock-interval questions ("what is the
	// restock interval for item <id>?", "is item <id> limited stock?", "is
	// <item> limited stock?"). Narrow and collision-free; unresolved /
	// non-item targets fall through unchanged.
	if r, ok := limitedStockPreDispatch(ctx, store, text); ok {
		return *r
	}

	// 6-oq. Object quest-starter questions ("what quests does object <x>
	// start?", "which quests start from object <x>?", "quests started by
	// object <x>"): resolves an object target and answers from the shared
	// object.quest_ids ∪ reverse quest.object_givers union. Runs before the
	// NPC quest-giver phrasings so object targets never misroute to
	// npc.quests_given; unresolved/non-object targets fall through unchanged.
	if r, ok := objectQuestsPreDispatch(ctx, store, text); ok {
		return *r
	}

	// 6. NPC loot-drop natural phrasings ("what does <NPC> drop?", "what drops
	// from <NPC>?", "loot from <NPC>?"): NPC-target-only, runs BEFORE item
	// drop sources so "what drops from <NPC>?" is not swallowed by
	// itemSourcesPatterns and item targets ("what drops item 100?") still fall
	// through to item.sources untouched.
	if r, ok := npcLootPreDispatch(ctx, store, text); ok {
		return *r
	}

	// 6-qg. Quest giver / pickup phrasings ("who gives quest <x>?", "where do I
	// pick up quest <x>?", "where can I get quest <x>?"): explicit quest-token
	// patterns must run BEFORE itemSourcesPatterns so "where can I get quest
	// 10?" never misroutes to item.sources; bare phrasings only intercept when
	// the target resolves to a held quest. Turn-in phrasings stay quest.turn_in.
	if r, ok := wave2QuestGiversPreDispatch(ctx, store, text); ok {
		return *r
	}

	// 6. Item drop sources
	for _, pat := range itemSourcesPatterns {
		if m := pat.FindStringSubmatch(text); m != nil {
			target := strings.Trim(m[1], " ?.")
			if target != "" {
				return itemSourcesAnswer(ctx, store, target)
			}
		}
	}

	// 6a-nsvc. Anchored specific-NPC service-flag questions (is <npc> a
	// vendor? / what services does <npc> offer?); narrow and collision-free,
	// runs before the broader NPC pre-dispatch waves.
	if r, ok := npcServicesPreDispatch(ctx, store, text); ok {
		return *r
	}

	// 6a-prank. Anchored profession-learning questions ("where can I learn X?",
	// "where do I learn Expert X?", "who teaches X?") intercepted ONLY when X
	// matches a held skill_line_name from skill_line.rank_trainers; every other
	// learning query falls through to trainers.taught_by unchanged.
	if r, ok := professionRankTrainersPreDispatch(ctx, store, text); ok {
		return *r
	}

	// 6a-recipebook. "how do I learn spell <id>" phrasing goes to the
	// learn-sources handler ONLY when the resolved spell carries held
	// recipe-book items (item.recipe_teaches reverse links). Every other
	// target keeps its previous spell.fact behavior.
	if r, ok := spellLearnHowPreDispatch(ctx, store, text); ok {
		return *r
	}

	// 6a-w4. Ask Wave 4 entrance/rare/locate/level/chain/prereq/zone-npcs aliases
	// (anchored phrasings verified to match 0 CSV rows; runs before Wave 2's broad
	// "Where do I find X" locate matcher and before map_locate/world-cue steps).
	if r, ok := wave4PreDispatch(ctx, store, text); ok {
		return *r
	}

	// 6a-s2. Held trainer-position listing (trainers.in_place): anchored phrasings
	// verified to match 0 pre-existing eval CSV queries; runs before Wave 2
	// pre-dispatch (which otherwise spends ~80 ms on store probes returning false
	// for these phrasings).
	if r, ok := trainersInPlacePreDispatch(ctx, store, text); ok {
		return *r
	}

	// 6a-w2. Ask Wave 2 friend-phrasing routing (patterns verified against CSV).
	if r, ok := wave2PreDispatch(ctx, store, text); ok {
		return *r
	}

	// 6a-w3. Ask Wave 3 Batch-1 PG field answers (item class mask, GCD, level variant).
	if r, ok := wave3PreDispatch(ctx, store, text); ok {
		return *r
	}

	// 6a-expand. Deterministic no-model expansion: 5 intents + category-(b) domain
	// miss copy. Patterns verified against the 323 frozen CSV queries (0 collisions);
	// runs before questCostPatterns so item/training costs never misroute to quest.money.
	if r, ok := expandPreDispatch(ctx, store, text); ok {
		return *r
	}

	// 6a-expand2. Phase-2 deterministic expansion: alias batch + holiday.schedule.
	// Patterns verified against 323 frozen + 21 phase-1 queries (0 collisions).
	if r, ok := expand2PreDispatch(ctx, store, text); ok {
		return *r
	}

	// 6a-w1. Ask Excellence Wave 1 natural reward / cost / NPC-quest intents.
	// Anchored phrasings verified not to collide with frozen eval patterns.
	for _, pat := range questRewardsPatterns {
		if m := pat.FindStringSubmatch(text); m != nil {
			if target := strings.TrimSpace(m[1]); target != "" {
				return questRewardsAnswer(ctx, store, target)
			}
		}
	}
	for _, pat := range questCostPatterns {
		if m := pat.FindStringSubmatch(text); m != nil {
			if target := strings.TrimSpace(m[1]); target != "" {
				return questMoneyAnswer(ctx, store, target)
			}
		}
	}
	for _, pat := range npcQuestsGivenPatterns {
		if m := pat.FindStringSubmatch(text); m != nil {
			if target := strings.TrimSpace(m[1]); target != "" {
				return npcQuestsGivenAnswer(ctx, store, target)
			}
		}
	}
	for _, pat := range npcQuestsTurnInPatterns {
		if m := pat.FindStringSubmatch(text); m != nil {
			target := cleanExTarget(leadingNPCWordRe.ReplaceAllString(cleanExTarget(m[1]), ""))
			if target != "" && !strings.EqualFold(target, "npc") {
				return npcQuestsTurnInNaturalAnswer(ctx, store, target)
			}
		}
	}
	for _, pat := range itemGetPatterns {
		if m := pat.FindStringSubmatch(text); m != nil {
			if target := strings.TrimSpace(m[1]); target != "" {
				if r, ok := tryExactItemAcquisition(ctx, store, target); ok {
					return r
				}
			}
		}
	}
	for _, pat := range itemGetIDPatterns {
		if m := pat.FindStringSubmatch(text); m != nil {
			if r, ok := tryExactItemAcquisition(ctx, store, "item "+m[1]); ok {
				return r
			}
		}
	}
	if m := spellOverviewRe.FindStringSubmatch(text); m != nil {
		if id, err := strconv.ParseInt(m[1], 10, 64); err == nil {
			return spellOverviewAnswer(ctx, store, id)
		}
	}

	// 6b. Explicit-cue dungeon topics (bosses / entrance / overview).
	// Entrance must run BEFORE step 7 map_locate so "where is the entrance to X"
	// never falls into generic place_not_found. Never steals level-range or
	// chain phrasings, and bare names (Tell me about X) stay item.fact.
	if len(worldCues(text)) == 0 {
		dungeonTopics := []struct {
			intent   string
			patterns []*regexp.Regexp
		}{
			{dungeonBossesIntent, dungeonBossesPatterns},
			{dungeonEntranceIntent, dungeonEntrancePatterns},
			{dungeonOverviewIntent, dungeonOverviewPatterns},
		}
		for _, dt := range dungeonTopics {
			for _, pat := range dt.patterns {
				if m := pat.FindStringSubmatch(text); m != nil {
					target := strings.TrimSpace(m[1])
					if target == "" || isDungeonLevelQuery(text) || strings.Contains(strings.ToLower(target), "level") {
						break
					}
					r, err := store.QueryDungeonTopic(ctx, dt.intent, target)
					if err != nil {
						if errors.Is(err, ErrLayerUnavailable) {
							return Response{Status: "clarify", Intent: dt.intent, Reason: "dungeon_layer_unavailable"}
						}
						return Response{Status: "error", Intent: dt.intent, Reason: err.Error()}
					}
					if r != nil {
						return *r
					}
				}
			}
		}
	}

	// 6c. "where are the quests in <zone>" -> existing area quests intent.
	// Runs before step 7 map_locate so map_locate never returns place_not_found
	// for an explicit zone-quest list phrasing. Only matches "where are the
	// quests in X", never "where is X" or "where is the entrance to X".
	if m := areaWhereQuestsRe.FindStringSubmatch(text); m != nil {
		if areaResp, err := store.QueryAreaText(ctx, "quests in "+strings.TrimSpace(m[1])); err == nil && areaResp != nil {
			return *areaResp
		}
	}
	// Explicit zone-fact / zone level-range questions stay on area before
	// map_locate (step 7) and dungeonLevelPatterns (step 9) claim them.
	if matchesAreaFactsPreDispatch(text) {
		areaResp, err := store.QueryAreaText(ctx, text)
		if err == nil && areaResp != nil {
			return *areaResp
		}
		if err == nil && areaFactsAnchoredIDRe.MatchString(strings.TrimSpace(text)) {
			return Response{Status: "clarify", Intent: "area", Reason: "area_layer_unavailable"}
		}
	}

	// 7. Map locate
	for _, pat := range locatePatterns {
		if pat.MatchString(text) {
			r, err := store.QueryMapLocate(ctx, text)
			if err != nil {
				if errors.Is(err, ErrLayerUnavailable) {
					return Response{Status: "clarify", Intent: "map_locate", Reason: "locate_layer_unavailable"}
				}
				return Response{Status: "error", Intent: "map_locate", Reason: err.Error()}
			}
			if r != nil {
				mapLocatePinFallback(r)
				return *r
			}
		}
	}

	// 8. Rare NPCs
	for i, pat := range rarePatterns {
		if m := pat.FindStringSubmatch(text); m != nil {
			if i == 1 {
				return Response{Status: "clarify", Intent: "npc.rare", Reason: "rare_zone_required", View: rareClarifyView("rare_zone_required")}
			}
			zoneQ := strings.TrimSpace(m[1])
			r, err := store.QueryRareNPCs(ctx, zoneQ)
			if err != nil {
				if errors.Is(err, ErrLayerUnavailable) {
					return Response{Status: "clarify", Intent: "npc.rare", Reason: "rare_layer_unavailable"}
				}
				return Response{Status: "error", Intent: "npc.rare", Reason: err.Error()}
			}
			if r != nil {
				return *r
			}
		}
	}

	// 9. Dungeon level (skip if explicit world cue like NPC/quest/object)
	if len(worldCues(text)) == 0 {
		for _, pat := range dungeonLevelPatterns {
			if m := pat.FindStringSubmatch(text); m != nil {
				target := strings.TrimSpace(m[1])
				r, err := store.QueryDungeonLevel(ctx, target)
				if err != nil {
					if errors.Is(err, ErrLayerUnavailable) {
						return Response{Status: "clarify", Intent: "dungeon.level", Reason: "dungeon_layer_unavailable"}
					}
					return Response{Status: "error", Intent: "dungeon.level", Reason: err.Error()}
				}
				if r != nil {
					if r.Status == "not_found" {
						if fb := levelMissFallback(ctx, store, target, text); fb != nil {
							return *fb
						}
					}
					return *r
				}
			}
		}
	}

	// 10. Item set
	for _, pat := range itemSetPatterns {
		if m := pat.FindStringSubmatch(text); m != nil {
			target := strings.TrimSpace(m[1])
			r, err := store.QueryItemSet(ctx, target)
			if err != nil {
				if errors.Is(err, ErrLayerUnavailable) {
					return Response{Status: "clarify", Intent: "item_set", Reason: "item_set_layer_unavailable"}
				}
				return Response{Status: "error", Intent: "item_set", Reason: err.Error()}
			}
			if r != nil {
				return *r
			}
		}
	}

	// 11. Vendor sold by
	for _, pat := range vendorSoldByPatterns {
		if m := pat.FindStringSubmatch(text); m != nil {
			frag := strings.TrimSpace(m[1])
			frag = regexp.MustCompile(`(?i)\s+from$`).ReplaceAllString(frag, "")
			if frag != "" {
				return vendorSoldByAnswer(ctx, store, frag)
			}
		}
	}

	// 12. Trainer taught by
	for _, pat := range trainerTaughtByPatterns {
		if m := pat.FindStringSubmatch(text); m != nil {
			frag := strings.TrimSpace(m[1])
			if frag != "" {
				return trainerTaughtByAnswer(ctx, store, frag)
			}
		}
	}

	// 13. Reputation
	for i, pat := range reputationPatterns {
		if m := pat.FindStringSubmatch(text); m != nil {
			if i == 4 {
				return Response{Status: "clarify", Intent: "reputation", Reason: "faction_not_specified"}
			}
			target := strings.TrimSpace(m[1])
			r, err := store.QueryReputation(ctx, target)
			if err != nil {
				if errors.Is(err, ErrLayerUnavailable) {
					return Response{Status: "clarify", Intent: "reputation", Reason: "reputation_layer_unavailable"}
				}
				return Response{Status: "error", Intent: "reputation", Reason: err.Error()}
			}
			if r != nil {
				return *r
			}
		}
	}

	// 14. Area quests (before world_cues so "Quests in Duskwood" does not match quest.fact)
	if resp, err := store.QueryAreaText(ctx, text); err == nil && resp != nil {
		return *resp
	}
	if areaReq, ok := parseAreaRequest(text); ok {
		view, status, reason, err := store.QueryArea(ctx, areaReq)
		if err != nil {
			if errors.Is(err, ErrLayerUnavailable) {
				return Response{Status: "clarify", Intent: "area", Reason: "area_layer_unavailable"}
			}
			return Response{Status: "error", Intent: "area", Reason: err.Error()}
		}
		return Response{Status: status, Intent: "area", Reason: reason, View: view}
	}

	// 15. World cues (quest / npc / object)
	cues := worldCues(text)
	if len(cues) > 1 {
		return Response{Status: "clarify", Intent: "unknown", Reason: "kind_ambiguous"}
	}
	if len(cues) == 1 {
		kind := cues[0]
		return worldAnswer(ctx, store, kind, text)
	}

	// 16. Spell / Item fallback
	lowered := strings.ToLower(text)
	if regexp.MustCompile(`\bspell\b`).MatchString(lowered) {
		return spellAnswer(ctx, store, text)
	}
	if regexp.MustCompile(`\bitem\b`).MatchString(lowered) {
		return itemAnswer(ctx, store, text)
	}
	if spellFieldSpecs[4].re.MatchString(lowered) {
		return spellAnswer(ctx, store, text)
	}
	frag := nameFragment(text)
	if _, _, ok := parseSpellRank(frag); ok {
		return spellAnswer(ctx, store, text)
	}
	if leading, ok := splitLeadingField(frag, "spell"); ok {
		if _, _, ok := parseSpellRank(leading); ok {
			return spellAnswer(ctx, store, text)
		}
	}
	if regexp.MustCompile(`(?i)\bwhat does\b.*\bdo\b`).MatchString(lowered) {
		sp := spellAnswer(ctx, store, text)
		if sp.Status != "not_found" {
			return sp
		}
		res := resolveOne(ctx, store, "item", text)
		if res.status == "ok" {
			return answerRecord(res.record, text, "item.fact")
		}
		if res.status == "ambiguous" {
			return Response{Status: "ambiguous", Intent: "item.fact", Candidates: res.candidates}
		}
		return sp
	}
	return itemAnswer(ctx, store, text)
}

func isDungeonLevelQuery(text string) bool {
	for _, pat := range dungeonLevelPatterns {
		if pat.MatchString(text) {
			return true
		}
	}
	return false
}

var areaWhereQuestsRe = regexp.MustCompile(`(?i)^where\s+are\s+the\s+quests\s+in\s+(.+?)\s*[?.!]*$`)

func parseAreaRequest(text string) (AreaRequest, bool) {
	if m := areaPatterns[0].FindStringSubmatch(text); m != nil {
		req := AreaRequest{ZoneQuery: strings.TrimSpace(m[1])}
		if m[2] != "" && m[3] != "" {
			lo, _ := strconv.Atoi(m[2])
			hi, _ := strconv.Atoi(m[3])
			req.LevelMin = &lo
			req.LevelMax = &hi
		} else if m[4] != "" {
			lv, _ := strconv.Atoi(m[4])
			req.ExactLvl = &lv
		}
		return req, true
	}
	if m := areaPatterns[1].FindStringSubmatch(text); m != nil {
		req := AreaRequest{ZoneQuery: strings.TrimSpace(m[3])}
		lo, _ := strconv.Atoi(m[1])
		if m[2] != "" {
			hi, _ := strconv.Atoi(m[2])
			req.LevelMin = &lo
			req.LevelMax = &hi
		} else {
			req.ExactLvl = &lo
		}
		return req, true
	}
	if m := areaPatterns[2].FindStringSubmatch(text); m != nil {
		return AreaRequest{ZoneQuery: strings.TrimSpace(m[1])}, true
	}
	if m := areaPatterns[3].FindStringSubmatch(text); m != nil {
		req := AreaRequest{ZoneQuery: strings.TrimSpace(m[3])}
		if m[1] != "" && m[2] != "" {
			lo, _ := strconv.Atoi(m[1])
			hi, _ := strconv.Atoi(m[2])
			req.LevelMin = &lo
			req.LevelMax = &hi
		}
		return req, true
	}
	if m := areaPatterns[4].FindStringSubmatch(text); m != nil {
		req := AreaRequest{ZoneQuery: strings.TrimSpace(m[2])}
		if m[1] != "" {
			lv, _ := strconv.Atoi(m[1])
			req.ExactLvl = &lv
		}
		return req, true
	}
	if m := areaPatterns[5].FindStringSubmatch(text); m != nil {
		return AreaRequest{ZoneQuery: strings.TrimSpace(m[1])}, true
	}
	return AreaRequest{}, false
}

type resolveResult struct {
	status     string // ok | ambiguous | not_found | clarify
	reason     string
	record     *RecordData
	candidates []Candidate
}

func resolveOne(ctx context.Context, store Store, kind, query string) resolveResult {
	ids := extractIDs(query, kind)
	if len(ids) > 0 {
		rec, err := store.GetRecord(ctx, kind, ids[0])
		if err != nil {
			if errors.Is(err, ErrLayerUnavailable) {
				return resolveResult{status: "clarify", reason: kind + "_layer_unavailable"}
			}
			return resolveResult{status: "not_found", reason: kind + "_not_found"}
		}
		if rec == nil {
			return resolveResult{status: "not_found", reason: kind + "_not_found"}
		}
		return resolveResult{status: "ok", record: rec}
	}

	if bid, ok := bareID(query); ok {
		rec, err := store.GetRecord(ctx, kind, bid)
		if err != nil {
			if errors.Is(err, ErrLayerUnavailable) {
				return resolveResult{status: "clarify", reason: kind + "_layer_unavailable"}
			}
			return resolveResult{status: "not_found", reason: kind + "_not_found"}
		}
		if rec == nil {
			return resolveResult{status: "not_found", reason: kind + "_not_found"}
		}
		return resolveResult{status: "ok", record: rec}
	}

	frag := nameFragment(query)
	if frag == "" {
		return resolveResult{status: "not_found", reason: kind + "_not_found"}
	}
	if bid, ok := bareID(frag); ok {
		rec, err := store.GetRecord(ctx, kind, bid)
		if err != nil {
			if errors.Is(err, ErrLayerUnavailable) {
				return resolveResult{status: "clarify", reason: kind + "_layer_unavailable"}
			}
			return resolveResult{status: "not_found", reason: kind + "_not_found"}
		}
		if rec == nil {
			return resolveResult{status: "not_found", reason: kind + "_not_found"}
		}
		return resolveResult{status: "ok", record: rec}
	}

	// Check named spell rank ("Frostbolt rank 1")
	if kind == "spell" {
		if baseName, rankNum, ok := parseSpellRank(frag); ok {
			if r := resolveSpellNamedRank(ctx, store, baseName, rankNum); r.status != "" {
				return r
			}
		}
	}

	res := resolveByName(ctx, store, kind, frag)
	if res.status == "not_found" && (kind == "item" || kind == "spell") {
		if lead, ok := splitLeadingField(frag, kind); ok {
			if kind == "spell" {
				if baseName, rankNum, ok := parseSpellRank(lead); ok {
					if r := resolveSpellNamedRank(ctx, store, baseName, rankNum); r.status != "" {
						return r
					}
				}
			}
			res = resolveByName(ctx, store, kind, lead)
		}
	}
	return res
}

func resolveSpellNamedRank(ctx context.Context, store Store, baseName string, rankNum int) resolveResult {
	recs, err := store.SearchRecordsByName(ctx, "spell", baseName)
	if err != nil {
		if errors.Is(err, ErrLayerUnavailable) {
			return resolveResult{status: "clarify", reason: "spell_layer_unavailable"}
		}
		return resolveResult{}
	}
	wantSubtext := fmt.Sprintf("rank %d", rankNum)
	var exact []RecordData
	for _, r := range recs {
		if !strings.EqualFold(r.Name, baseName) {
			continue
		}
		sub, _ := r.Fields["subtext"].(string)
		if strings.EqualFold(strings.TrimSpace(sub), wantSubtext) {
			exact = append(exact, r)
		}
	}
	if len(exact) == 1 {
		rec := exact[0]
		return resolveResult{status: "ok", record: &rec}
	}
	if len(exact) > 1 {
		cands := make([]Candidate, 0, len(exact))
		for _, r := range exact {
			cands = append(cands, Candidate{Kind: "spell", ID: r.ID, Name: r.Name, Href: kindHref("spell", r.ID)})
		}
		return resolveResult{status: "ambiguous", candidates: cands}
	}
	return resolveResult{}
}

func resolveByName(ctx context.Context, store Store, kind, frag string) resolveResult {
	recs, err := store.SearchRecordsByName(ctx, kind, frag)
	if err != nil {
		if errors.Is(err, ErrLayerUnavailable) {
			return resolveResult{status: "clarify", reason: kind + "_layer_unavailable"}
		}
		return resolveResult{status: "not_found", reason: kind + "_not_found"}
	}

	sort.SliceStable(recs, func(i, j int) bool {
		di := isDeprecatedName(recs[i].Name)
		dj := isDeprecatedName(recs[j].Name)
		if di != dj {
			return !di
		}
		return recs[i].ID < recs[j].ID
	})

	var exact []RecordData
	for _, r := range recs {
		if strings.EqualFold(r.Name, frag) || ((kind == "item" || kind == "spell") && strings.EqualFold(parenQualRe.ReplaceAllString(r.Name, ""), frag)) {
			exact = append(exact, r)
		}
	}
	if len(exact) == 1 {
		rec := exact[0]
		if len(recs) > 1 {
			// A deprecated clone of the same name is a superseded candidate,
			// never a silent replacement: report ambiguity with both.
			var extra []RecordData
			for _, r := range recs {
				if r.ID == rec.ID {
					continue
				}
				if isDeprecatedName(r.Name) && sameBaseName(r.Name, rec.Name) {
					extra = append(extra, r)
				}
			}
			if len(extra) > 0 {
				all := append([]RecordData{rec}, extra...)
				return resolveResult{status: "ambiguous", candidates: toCandidates(kind, all)}
			}
		}
		return resolveResult{status: "ok", record: &rec}
	}
	if len(exact) > 1 {
		return resolveResult{status: "ambiguous", candidates: toCandidates(kind, exact)}
	}
	if len(recs) == 1 {
		rec := recs[0]
		return resolveResult{status: "ok", record: &rec}
	}
	if len(recs) > 1 {
		return resolveResult{status: "ambiguous", candidates: toCandidates(kind, recs)}
	}

	// Fuzzy edit-distance fallback for item/spell fragments >= 6 chars
	if (kind == "item" || kind == "spell") && len([]rune(frag)) >= minTypedFragmentLength {
		all, err := store.AllNames(ctx, kind)
		if err == nil && len(all) > 0 {
			bestDist := maxEditDistance + 1
			var best []Candidate
			normKey := func(s string) string {
				s = parenQualRe.ReplaceAllString(s, "")
				s = strings.ReplaceAll(s, "'", "")
				return strings.TrimSpace(s)
			}
			fragKey := normKey(frag)
			for _, c := range all {
				candKey := normKey(c.Name)
				d := editDistanceWithin(frag, candKey, maxEditDistance)
				if d2 := editDistanceWithin(fragKey, candKey, maxEditDistance); d2 < d {
					d = d2
				}
				if d < bestDist {
					bestDist = d
					best = []Candidate{c}
				} else if d == bestDist && d <= maxEditDistance {
					best = append(best, c)
				}
			}
			if len(best) == 1 {
				rec, err := store.GetRecord(ctx, kind, best[0].ID)
				if err == nil && rec != nil {
					return resolveResult{status: "ok", record: rec}
				}
			}
			if len(best) > 1 {
				return resolveResult{status: "ambiguous", candidates: best}
			}
		}
	}

	return resolveResult{status: "not_found", reason: kind + "_not_found"}
}

func sameBaseName(a, b string) bool {
	norm := func(s string) string {
		s = parenQualRe.ReplaceAllString(s, "")
		s = strings.TrimSpace(strings.TrimSuffix(s, " DEPRECATED"))
		s = strings.TrimSpace(strings.TrimSuffix(s, "deprecated"))
		return strings.ToLower(s)
	}
	return norm(a) == norm(b)
}

func toCandidates(kind string, recs []RecordData) []Candidate {
	out := make([]Candidate, 0, len(recs))
	for _, r := range recs {
		out = append(out, Candidate{
			Kind: kind,
			ID:   r.ID,
			Name: r.Name,
			Href: kindHref(kind, r.ID),
		})
	}
	return out
}

// optionalRecordFields are fields a record may legitimately lack without
// making the fact partial: NPC level/subname are optional attributes in the
// export (an NPC without a level or subname is still fully answerable), so
// they are omitted rather than reported missing. Everything else missing
// stays a partial, per the honest-gap rule.
var optionalRecordFields = map[string]map[string]bool{
	"npc": {"level": true, "subname": true},
}

func answerRecord(rec *RecordData, query, intent string) Response {
	fields := selectFields(query, rec.Kind)
	vals := make(map[string]any, len(fields))
	var missing []string
	var emptyText []string

	for _, f := range fields {
		v, ok := rec.Fields[f]
		if !ok || v == nil {
			if optionalRecordFields[rec.Kind][f] {
				continue
			}
			missing = append(missing, f)
			continue
		}
		if s, isStr := v.(string); isStr && s == "" {
			emptyText = append(emptyText, f)
			continue
		}
		vals[f] = v
	}

	status := "answered"
	if len(vals) == 0 || len(missing) > 0 {
		status = "partial"
	}
	if len(vals) == 0 && len(emptyText) > 0 {
		status = "partial"
	}
	// A spell with no description/aura/subtext content at all is partial:
	// the world gap is recorded, never presented as content.
	if rec.Kind == "spell" && spellTextEmpty(rec) {
		status = "partial"
		if len(emptyText) == 0 {
			emptyText = []string{"description"}
		}
	}

	return Response{
		Status: status,
		Intent: intent,
		Entity: &Entity{
			Kind: rec.Kind,
			ID:   rec.ID,
			Name: rec.Name,
			Href: kindHref(rec.Kind, rec.ID),
		},
		Fields:     vals,
		Missing:    missing,
		EmptyText:  emptyText,
		Provenance: rec.Provenance,
		Layers:     rec.Layers,
		Build:      rec.Build,
	}
}

func itemAnswer(ctx context.Context, store Store, query string) Response {
	res := resolveOne(ctx, store, "item", query)
	if res.status != "ok" {
		return Response{Status: res.status, Intent: "item.fact", Reason: res.reason, Candidates: res.candidates}
	}
	return answerRecord(res.record, query, "item.fact")
}

func spellAnswer(ctx context.Context, store Store, query string) Response {
	res := resolveOne(ctx, store, "spell", query)
	// A field-anchored spell question ("what is the mana cost of Frostbolt?")
	// disambiguates across every name variant (Frostbolt / Improved Frostbolt /
	// Frostbolt Volley / ...), not just the exact-name rows. Numeric-id and
	// single-entity resolutions keep their own answer; only a candidate set
	// that the field query widens is replaced by the full name-variant set.
	if len(res.candidates) > 0 && len(extractIDs(query, "spell")) == 0 && spellFieldQuery(query) {
		if frag := nameFragment(query); frag != "" {
			if recs, err := store.SearchRecordsByName(ctx, "spell", frag); err == nil && len(recs) > len(res.candidates) {
				cands := enrichAndSortSpellCandidates(ctx, store, toCandidates("spell", recs))
				return Response{Status: "ambiguous", Intent: "spell.fact", Candidates: cands}
			}
		}
	}
	if res.status != "ok" {
		cands := res.candidates
		if res.status == "ambiguous" {
			cands = enrichAndSortSpellCandidates(ctx, store, cands)
		}
		return Response{Status: res.status, Intent: "spell.fact", Reason: res.reason, Candidates: cands}
	}
	return polishNamedRankSpellFact(answerRecord(res.record, query, "spell.fact"), res.record, query)
}

// spellFieldQuery reports whether the query asks for a named spell field
// (cost, description, aura, subtext, name) rather than a bare entity lookup.
func spellFieldQuery(query string) bool {
	for _, sp := range spellFieldSpecs {
		if sp.re.MatchString(query) {
			return true
		}
	}
	return false
}

func worldAnswer(ctx context.Context, store Store, kind, query string) Response {
	intent := kind + ".fact"
	res := resolveOne(ctx, store, kind, query)
	if res.status != "ok" {
		return Response{Status: res.status, Intent: intent, Reason: res.reason, Candidates: res.candidates}
	}
	ans := answerRecord(res.record, query, intent)
	if kind == "quest" {
		enrichQuestNPCRefNames(ctx, store, ans.Fields)
	}
	return ans
}

func compareAnswer(ctx context.Context, store Store, query string, sess *SessionState) Response {
	// Additive branch for generic compare.quests / compare.npcs / compare.sets.
	// Returns handled=false for every item/spell compare so the frozen logic
	// below is untouched.
	if r, ok := compareGenericBranch(ctx, store, query); ok {
		return *r
	}
	itemIDs := extractIDs(query, "item")
	spellIDs := extractIDs(query, "spell")
	if len(itemIDs) > 0 && len(spellIDs) > 0 {
		return Response{Status: "clarify", Intent: "compare.items", Reason: "mixed_entity_types_not_supported"}
	}

	kind := "item"
	intent := "compare.items"
	fields := defaultCompareFields
	if len(spellIDs) > 0 || regexp.MustCompile(`(?i)\bspell\b`).MatchString(query) || regexp.MustCompile(`(?i)\brank\s+\d+\b`).MatchString(query) {
		kind = "spell"
		intent = "compare.spells"
		fields = defaultSpellCompare
	}
	if len(itemIDs) > 2 || len(spellIDs) > 2 {
		ids := itemIDs
		if len(spellIDs) > 2 {
			ids = spellIDs
		}
		var cands []Candidate
		for _, id := range ids[1:] {
			if rec, err := store.GetRecord(ctx, kind, id); err == nil && rec != nil {
				cands = append(cands, Candidate{Kind: kind, ID: rec.ID, Name: rec.Name, Href: kindHref(kind, rec.ID)})
			} else {
				cands = append(cands, Candidate{Kind: kind, ID: id, Href: kindHref(kind, id)})
			}
		}
		return Response{Status: "ambiguous", Intent: intent, Reason: "too_many_compare_entities", Candidates: cands}
	}

	leftQ, rightQ, hasPair := splitCompare(query)
	var recs []*RecordData

	if hasPair {
		// Rank pairs: "Frostbolt rank 1 and rank 2" anchors a bare "rank N"
		// side to the named base instead of failing to resolve it.
		if kind == "spell" {
			if lBase, lRank, lOK := parseSpellRank(leftQ); lOK {
				if rRank, rOK := bareRankNum(rightQ); rOK {
					leftQ = fmt.Sprintf("%s rank %d", lBase, lRank)
					rightQ = fmt.Sprintf("%s rank %d", lBase, rRank)
				}
			} else if rBase, rRank, rOK := parseSpellRank(rightQ); rOK {
				if lRank, lOK := bareRankNum(leftQ); lOK {
					leftQ = fmt.Sprintf("%s rank %d", rBase, lRank)
					rightQ = fmt.Sprintf("%s rank %d", rBase, rRank)
				}
			}
		}
		r1 := resolveOne(ctx, store, kind, leftQ)
		r2 := resolveOne(ctx, store, kind, rightQ)
		if r1.status == "ambiguous" || r2.status == "ambiguous" {
			cands := make([]Candidate, 0, len(r1.candidates)+len(r2.candidates))
			cands = append(cands, r1.candidates...)
			cands = append(cands, r2.candidates...)
			return Response{Status: "ambiguous", Intent: intent, Reason: "compare_entity_not_resolved", Candidates: cands}
		}
		if r1.status != "ok" || r2.status != "ok" {
			entities := make([]Entity, 0, 2)
			for _, rr := range []struct {
				res resolveResult
				q   string
			}{{r1, leftQ}, {r2, rightQ}} {
				if rr.res.record != nil {
					entities = append(entities, Entity{
						Kind: rr.res.record.Kind,
						ID:   rr.res.record.ID,
						Name: rr.res.record.Name,
						Href: kindHref(rr.res.record.Kind, rr.res.record.ID),
					})
					continue
				}
				if id, ok := compareRequestedID(kind, rr.q); ok {
					entities = append(entities, Entity{Kind: kind, ID: id, Href: kindHref(kind, id)})
				}
			}
			return Response{Status: "not_found", Intent: intent, Reason: "compare_entity_not_resolved", Entities: entities}
		}
		recs = []*RecordData{r1.record, r2.record}
	} else {
		// Single-side compare with session entity
		if sess == nil || sess.Entity == nil || sess.Entity.Kind != kind {
			return Response{Status: "clarify", Intent: intent, Reason: "compare_entity_not_resolved"}
		}
		leftRec, err := store.GetRecord(ctx, kind, sess.Entity.ID)
		if err != nil || leftRec == nil {
			return Response{Status: "not_found", Intent: intent, Reason: kind + "_not_found"}
		}
		rightRes := resolveOne(ctx, store, kind, query)
		if rightRes.status != "ok" {
			return Response{Status: rightRes.status, Intent: intent, Reason: rightRes.reason, Candidates: rightRes.candidates}
		}
		recs = []*RecordData{leftRec, rightRes.record}
	}

	entities := make([]Entity, 0, len(recs))
	comp := make([]map[string]any, 0, len(recs))
	missingSet := make(map[string]bool)
	var missing []string

	for _, rec := range recs {
		entities = append(entities, Entity{
			Kind: rec.Kind,
			ID:   rec.ID,
			Name: rec.Name,
			Href: kindHref(rec.Kind, rec.ID),
		})
		row := make(map[string]any, len(fields))
		for _, f := range fields {
			v, ok := rec.Fields[f]
			if !ok || v == nil {
				if !missingSet[f] {
					missingSet[f] = true
					missing = append(missing, f)
				}
				continue
			}
			row[f] = v
		}
		comp = append(comp, row)
	}

	status := "answered"
	if len(missing) > 0 {
		status = "partial"
	}
	// A spell whose text fields are all empty is partial, with the empty side
	// recorded rather than presented as content.
	// The left-hand spell with empty text is the recorded empty side: the
	// comparison is partial and names it, rather than presenting content.
	if len(recs) > 0 && recs[0].Kind == "spell" && spellTextEmpty(recs[0]) {
		status = "partial"
		if len(comp) > 0 {
			comp[0]["all_shared"] = ""
		}
	}

	return Response{
		Status:     status,
		Intent:     intent,
		Entities:   entities,
		Comparison: comp,
		Missing:    missing,
	}
}

// bareRankNum reports whether text is a bare "rank N" fragment.
func bareRankNum(text string) (int, bool) {
	m := bareRankRe.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, false
	}
	return n, true
}

// compareRequestedID extracts the entity a compare side names, either by id or
// by the first number in the fragment, so a not_found side still records which
// id could not be resolved.
func compareRequestedID(kind, query string) (int64, bool) {
	if ids := extractIDs(query, kind); len(ids) > 0 {
		return ids[0], true
	}
	if id, ok := bareID(query); ok {
		return id, true
	}
	if id, ok := firstNumber(query); ok {
		return id, true
	}
	return 0, false
}

// spellTextEmpty reports whether a spell carries no description, aura or
// subtext content at all (empty strings count as empty).
func spellTextEmpty(rec *RecordData) bool {
	if rec == nil {
		return false
	}
	any := false
	for _, f := range []string{"description", "aura_description", "subtext"} {
		if v, ok := rec.Fields[f].(string); ok && strings.TrimSpace(v) != "" {
			any = true
			break
		}
	}
	return !any
}

// firstNumber returns the first integer in text.
func firstNumber(text string) (int64, bool) {
	re := regexp.MustCompile(`\d+`)
	m := re.FindString(text)
	if m == "" {
		return 0, false
	}
	n, err := strconv.ParseInt(m, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

func rankAnswer(ctx context.Context, store Store, query string) Response {
	req := parseRankRequest(query)
	if req.Unsupported != "" {
		return Response{Status: "clarify", Intent: "rank.items", Reason: req.Unsupported}
	}
	res, err := store.RankItems(ctx, req)
	if err != nil {
		if errors.Is(err, ErrLayerUnavailable) {
			return Response{Status: "clarify", Intent: "rank.items", Reason: "rank_layer_unavailable"}
		}
		return Response{Status: "error", Intent: "rank.items", Reason: err.Error()}
	}
	if res == nil || len(res.Rows) == 0 {
		return Response{Status: "not_found", Intent: "rank.items", Reason: "rank_no_matches"}
	}

	entities := make([]Entity, 0, len(res.Rows))
	rows := make([]map[string]any, 0, len(res.Rows))
	for _, r := range res.Rows {
		entities = append(entities, Entity{
			Kind: "item",
			ID:   r.ID,
			Name: r.Name,
			Href: kindHref("item", r.ID),
		})
		row := make(map[string]any, len(r.Fields)+2)
		for k, v := range r.Fields {
			row[k] = v
		}
		row["id"] = r.ID
		row["name"] = r.Name
		rows = append(rows, row)
	}
	fields := map[string]any{}
	if len(res.Rows) > 0 {
		for k, v := range res.Rows[0].Fields {
			fields[k] = v
		}
		fields["id"] = res.Rows[0].ID
		fields["name"] = res.Rows[0].Name
	}
	return Response{
		Status:        "answered",
		Intent:        "rank.items",
		Entities:      entities,
		RankRows:      rows,
		Fields:        fields,
		TotalMatching: res.TotalMatching,
	}
}

// resolveItemSourcesTarget resolves an item target for the item.sources and
// crafting answers with the shared exact-name ambiguity rules. Returns either
// the resolved record or a ready-made failure response.
func resolveItemSourcesTarget(ctx context.Context, store Store, target string) (*RecordData, *Response) {
	res := resolveOne(ctx, store, "item", target)
	if res.status != "ok" {
		return nil, &Response{Status: res.status, Intent: "item.sources", Reason: res.reason, Candidates: res.candidates}
	}
	// A name target that matched several item hits is only ambiguous when the
	// exact-name matches are themselves ambiguous (or there is no exact match
	// and the substring hits are multiple). Unique exact names resolve to the
	// exact item even when substring hits exist (e.g. "Bolt of Silk Cloth").
	// Numeric ids are exact and skip this.
	if len(extractIDs(target, "item")) == 0 {
		if recs, err := store.SearchRecordsByName(ctx, "item", target); err == nil {
			exact := exactNamedItemRecords(recs, target)
			if len(exact) == 1 {
				res.record = &exact[0]
			} else if len(exact) > 1 {
				return nil, &Response{
					Status:     "ambiguous",
					Intent:     "item.sources",
					Reason:     "item_ambiguous",
					Candidates: toCandidates("item", exact),
				}
			} else if len(recs) > 1 {
				return nil, &Response{
					Status:     "ambiguous",
					Intent:     "item.sources",
					Reason:     "item_ambiguous",
					Candidates: toCandidates("item", recs),
				}
			}
		}
	}
	return res.record, nil
}

func itemSourcesAnswer(ctx context.Context, store Store, target string) Response {
	rec, fail := resolveItemSourcesTarget(ctx, store, target)
	if fail != nil {
		return *fail
	}
	r, err := store.QueryItemSources(ctx, rec)
	if err != nil {
		if errors.Is(err, ErrLayerUnavailable) {
			return Response{
				Status:  "partial",
				Intent:  "item.sources",
				Reason:  "drop_sources_unavailable",
				Entity:  &Entity{Kind: "item", ID: rec.ID, Name: rec.Name, Href: kindHref("item", rec.ID)},
				Missing: []string{"drop_sources"},
			}
		}
		return Response{Status: "error", Intent: "item.sources", Reason: err.Error()}
	}
	return *r
}

// itemCraftAnswer answers explicit crafting-phrasing queries from the same
// item.sources payload (fields.crafted_by). A craftable item is answered with
// its profession, required skill, recipe spell, trainers/recipe items and exact
// reagent quantities; an item with no held recipe returns an honest partial
// answer naming the gap (never a fabricated recipe) while still exposing any
// held vendor/drop sources.
func itemCraftAnswer(ctx context.Context, store Store, target string) Response {
	rec, fail := resolveItemSourcesTarget(ctx, store, target)
	if fail != nil {
		return *fail
	}
	r, err := store.QueryItemSources(ctx, rec)
	if err != nil {
		if errors.Is(err, ErrLayerUnavailable) {
			return Response{
				Status:  "partial",
				Intent:  "item.sources",
				Reason:  "drop_sources_unavailable",
				Entity:  &Entity{Kind: "item", ID: rec.ID, Name: rec.Name, Href: kindHref("item", rec.ID)},
				Missing: []string{"drop_sources"},
			}
		}
		return Response{Status: "error", Intent: "item.sources", Reason: err.Error()}
	}
	out := *r
	if out.Fields == nil {
		out.Fields = map[string]any{}
	}
	out.Fields["craft_focus"] = true
	crafted := 0
	if n, ok := exInt64(out.Fields["crafted_by_total"]); ok {
		crafted = int(n)
	}
	if crafted > 0 {
		out.Status = "answered"
		out.Reason = ""
		out.Missing = nil
		return out
	}
	out.Status = "partial"
	out.Reason = "no_crafting_recipe"
	hasMissing := false
	for _, m := range out.Missing {
		if m == "crafting_recipe" {
			hasMissing = true
			break
		}
	}
	if !hasMissing {
		out.Missing = append(out.Missing, "crafting_recipe")
	}
	out.Fields["crafting_recipe_message"] = "no held crafting recipe"
	return out
}

func vendorSoldByAnswer(ctx context.Context, store Store, frag string) Response {
	res := resolveOne(ctx, store, "item", frag)
	if res.status != "ok" {
		return Response{Status: res.status, Intent: "vendors.sold_by", Reason: res.reason, Candidates: res.candidates}
	}
	r, err := store.QueryVendorsSoldBy(ctx, res.record)
	if err != nil {
		if errors.Is(err, ErrLayerUnavailable) {
			return Response{
				Status: "clarify",
				Intent: "vendors.sold_by",
				Reason: "vendor_layer_unavailable",
				Entity: &Entity{Kind: "item", ID: res.record.ID, Name: res.record.Name, Href: kindHref("item", res.record.ID)},
			}
		}
		return Response{Status: "error", Intent: "vendors.sold_by", Reason: err.Error()}
	}
	return *r
}

func trainerTaughtByAnswer(ctx context.Context, store Store, frag string) Response {
	var res resolveResult
	if name, rank, ok := parseSpellRank(frag); ok && len(extractIDs(frag, "spell")) == 0 {
		// The trainer patterns already extracted the name; generic cleanup can split it at "of".
		res = resolveSpellNamedRank(ctx, store, name, rank)
		if res.status == "" {
			res = resolveResult{status: "not_found", reason: "spell_not_found"}
		}
	} else {
		res = resolveOne(ctx, store, "spell", frag)
	}
	if res.status != "ok" {
		return Response{Status: res.status, Intent: "trainers.taught_by", Reason: res.reason, Candidates: res.candidates}
	}
	r, err := store.QueryTrainersTaughtBy(ctx, res.record)
	if err != nil {
		if errors.Is(err, ErrLayerUnavailable) {
			return Response{
				Status: "clarify",
				Intent: "trainers.taught_by",
				Reason: "trainer_layer_unavailable",
				Entity: &Entity{Kind: "spell", ID: res.record.ID, Name: res.record.Name, Href: kindHref("spell", res.record.ID)},
			}
		}
		return Response{Status: "error", Intent: "trainers.taught_by", Reason: err.Error()}
	}
	return *r
}

func followupAnswer(ctx context.Context, store Store, text, frag string, sess *SessionState) Response {
	if frag == "the other one" && len(sess.ComparePair) >= 2 {
		lastID := int64(0)
		if sess.LastEntityID != nil {
			lastID = *sess.LastEntityID
		}
		otherID := sess.ComparePair[1]
		if lastID == sess.ComparePair[1] {
			otherID = sess.ComparePair[0]
		}
		otherKind := "item"
		if sess.Entity != nil && sess.Entity.Kind != "" {
			otherKind = sess.Entity.Kind
		}
		rec, err := store.GetRecord(ctx, otherKind, otherID)
		if err != nil || rec == nil {
			return Response{Status: "not_found", Intent: otherKind + ".fact", Reason: fmt.Sprintf("%s_%d_not_found", otherKind, otherID)}
		}
		return answerRecord(rec, text, otherKind+".fact")
	}
	if sess.Entity == nil || sess.Entity.ID == 0 {
		return Response{Status: "clarify", Intent: "unknown", Reason: "session_entity_missing"}
	}
	kind := sess.Entity.Kind
	rec, err := store.GetRecord(ctx, kind, sess.Entity.ID)
	if err != nil || rec == nil {
		return Response{Status: "not_found", Intent: kind + ".fact", Reason: fmt.Sprintf("%s_%d_not_found", kind, sess.Entity.ID)}
	}
	return answerRecord(rec, text, kind+".fact")
}

func cloneSession(s *SessionState) *SessionState {
	if s == nil {
		return &SessionState{Version: sessionVersion}
	}
	cp := *s
	if s.Entity != nil {
		e := *s.Entity
		cp.Entity = &e
	}
	if s.LastEntityID != nil {
		id := *s.LastEntityID
		cp.LastEntityID = &id
	}
	cp.Fields = append([]string(nil), s.Fields...)
	cp.ComparePair = append([]int64(nil), s.ComparePair...)
	cp.History = append([]SessionHistoryEntry(nil), s.History...)
	return &cp
}

func touchSession(sess *SessionState, event string, resp *Response, query string, commit bool) *SessionState {
	st := cloneSession(sess)
	st.Version = sessionVersion
	st.Turns++
	st.LastQuery = query
	if resp.Status == "ambiguous" || resp.Status == "clarify" {
		st.Clarifications++
	}
	if commit && resp.Intent != "rank.items" {
		if resp.Entity != nil && resp.Entity.ID != 0 {
			e := *resp.Entity
			st.Entity = &e
			id := e.ID
			st.LastEntityID = &id
		}
		if len(resp.Entities) > 0 {
			pair := make([]int64, 0, len(resp.Entities))
			for _, e := range resp.Entities {
				if e.ID != 0 {
					pair = append(pair, e.ID)
				}
			}
			st.ComparePair = pair
			last := resp.Entities[len(resp.Entities)-1]
			st.Entity = &last
			id := last.ID
			st.LastEntityID = &id
		}
		if resp.Intent != "" {
			st.Intent = resp.Intent
		}
		if len(resp.Fields) > 0 {
			keys := make([]string, 0, len(resp.Fields))
			for k := range resp.Fields {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			st.Fields = keys
		}
	}
	var eid *int64
	if resp.Entity != nil && resp.Entity.ID != 0 {
		id := resp.Entity.ID
		eid = &id
	}
	cids := make([]int64, 0, len(resp.Candidates))
	for i, c := range resp.Candidates {
		if i >= 20 {
			break
		}
		cids = append(cids, c.ID)
	}
	st.History = append(st.History, SessionHistoryEntry{
		Query:        query,
		Status:       resp.Status,
		Intent:       resp.Intent,
		Event:        event,
		EntityID:     eid,
		CandidateIDs: cids,
	})
	if len(st.History) > 20 {
		st.History = st.History[len(st.History)-20:]
	}
	return st
}

// diffView is the minimal typed view for the /diff pointer intent.
func diffView() *ViewPayload {
	v := &ViewPayload{
		Kind: "diff", Alt: "Build diff", TotalMatch: intPtr(1), Cap: 1,
		Rows: []map[string]any{{"url": "/diff"}}, Provenance: []string{}, Gaps: []GapEntry{},
	}
	normalizeView(v)
	v.Zone = nil
	v.ZoneCandidates = []ViewZone{}
	v.Filters = nil
	v.ByLevelBand = []ViewAreaBand{}
	v.Suggestions = []ViewAreaSuggestion{}
	return v
}

// rareClarifyView is the typed rare view carried by clarify exits (the engine
// view keeps its kind so eval can assert it; the HTTP envelope nulls it off
// answered/partial).
func rareClarifyView(gapCode string) *ViewPayload {
	v := &ViewPayload{
		Kind: "rare", Cap: viewCapRare, Provenance: []string{}, Rows: []map[string]any{},
		ZoneCandidates: []ViewZone{}, ByLevelBand: []ViewAreaBand{}, Suggestions: []ViewAreaSuggestion{},
		Alt: "",
	}
	if gapCode != "" {
		v.Gaps = []GapEntry{{Code: gapCode, Count: nil}}
	} else {
		v.Gaps = []GapEntry{}
	}
	normalizeView(v)
	v.Filters = &ViewAreaFilters{}
	return v
}
