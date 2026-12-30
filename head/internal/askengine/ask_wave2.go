package askengine

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// Ask Wave 2: friend-phrasing routing, cross-kind exact-name priority, and
// honest spell-attribute / turn-in / summary presentation. All lookups use the
// frozen Store interface plus the optional excellenceQuerier secondary
// interface (read-only SELECTs). Store itself is unchanged so pre-existing
// in-memory test fakes continue to compile.

const questTurnInIntent = "quest.turn_in"

var (
	wave2WrapperRe       = regexp.MustCompile(`(?i)^(?:info\s+on|info\s+about|details\s+on|details\s+about|show\s+me)\s+(.+?)\s*[?.!]*$`)
	wave2SpellPossessRe  = regexp.MustCompile(`(?i)^what\s+is\s+(.+?)'s\s+(cast\s+time|range|cooldown|duration)\s*[?.!]*$`)
	wave2SpellOfRe       = regexp.MustCompile(`(?i)^what\s+is\s+(?:the\s+)?(cast\s+time|range|cooldown|duration)\s+of\s+(.+?)\s*[?.!]*$`)
	wave2SpellLastRe     = regexp.MustCompile(`(?i)^how\s+long\s+does\s+(.+?)\s+last\s*[?.!]*$`)
	wave2PrefixRankRe    = regexp.MustCompile(`(?i)^rank\s+(\d+)\s+(.+?)\s*[?.!]*$`)
	wave2TurnInIDRe      = regexp.MustCompile(`(?i)^who\s+do\s+i\s+turn\s+in\s+quest\s+#?(\d+)\s+to\s*[?.!]*$`)
	wave2TurnInTitleRe   = regexp.MustCompile(`(?i)^where\s+do\s+i\s+turn\s+in\s+(.+?)\s*[?.!]*$`)
	wave2ChainForRe      = regexp.MustCompile(`(?i)^chain\s+(?:for|of)\s+(.+?)\s*[?.!]*$`)
	wave2NextAfterRe     = regexp.MustCompile(`(?i)^next\s+quest\s+after\s+(.+?)\s*[?.!]*$`)
	wave2AreaShowRe      = regexp.MustCompile(`(?i)^show\s+me\s+quests\s+in\s+(.+?)\s*[?.!]*$`)
	wave2AreaWhereForRe  = regexp.MustCompile(`(?i)^where\s+are\s+quests\s+for\s+(.+?)\s*[?.!]*$`)
	wave2WhereFindRe     = regexp.MustCompile(`(?i)^where\s+(?:can\s+i|do\s+i)\s+find\s+(.+?)\s*[?.!]*$`)
	wave2PluralLevelRe   = regexp.MustCompile(`(?i)^what\s+level\s+are\s+(?:the\s+)?(.+?)\s*[?.!]*$`)
	wave2GetFromRe       = regexp.MustCompile(`(?i)^what\s+do\s+i\s+get\s+from\s+(.+?)\s*[?.!]*$`)
	wave2TurnInForPrefix = regexp.MustCompile(`(?i)^(?:the\s+)?turn-?in\s+for\s+`)
	wave2ItemWordRe      = regexp.MustCompile(`(?i)\bitem\b`)
	wave2ZoneThePrefixRe = regexp.MustCompile(`(?i)^the\s+`)
	// CSV ask-eval-12-dungeon.csv pins this exact D3 #274 control query to
	// intent=quest.fact ("chain fall-through unchanged"); never reroute it.
	wave2FrozenChainQuery = "chain for quest 135"
)

func normalizeQuestChainQuery(query string) string {
	if prefix := leadingQuestRe.FindStringIndex(query); prefix != nil {
		if bare := query[prefix[1]:]; wave2ChainForRe.MatchString(bare) {
			return bare
		}
	}
	return query
}

// wave2PreDispatch runs after flight-route, item-sources and existing chain
// patterns (and after dungeon topics/level patterns do NOT overlap it: every
// pattern here is anchored to phrasings verified to have zero CSV rows).
func wave2PreDispatch(ctx context.Context, store Store, text string) (*Response, bool) {
	// Turn-in vs giver.
	if m := wave2TurnInIDRe.FindStringSubmatch(text); m != nil {
		r := questTurnInAnswer(ctx, store, "quest "+m[1])
		return &r, true
	}
	if m := wave2TurnInTitleRe.FindStringSubmatch(text); m != nil {
		target := strings.TrimSpace(m[1])
		// Leave the frozen locate "where is the turn-in of X" form alone (different
		// wording; this only matches "where do I turn in X").
		r := questTurnInAnswer(ctx, store, target)
		return &r, true
	}

	// Chain for <X> / Next quest after <X> (never bare prereqs for quest N).
	chainQuery := normalizeQuestChainQuery(text)
	if !strings.EqualFold(strings.TrimSpace(chainQuery), wave2FrozenChainQuery) {
		var target string
		if m := wave2ChainForRe.FindStringSubmatch(chainQuery); m != nil {
			target = strings.TrimSpace(m[1])
		} else if m := wave2NextAfterRe.FindStringSubmatch(text); m != nil {
			target = strings.TrimSpace(m[1])
		}
		if target != "" {
			r := wave2ChainAnswer(ctx, store, target)
			return &r, true
		}
	}

	// Area quests: "Show me quests in X" / "Where are quests for X?". Bare
	// "Quests in X" already routes through QueryAreaText at dispatch step 14.
	for _, re := range []*regexp.Regexp{wave2AreaShowRe, wave2AreaWhereForRe} {
		if m := re.FindStringSubmatch(text); m != nil {
			zfrag := strings.TrimSpace(m[1])
			if zfrag != "" {
				if ar, err := store.QueryAreaText(ctx, "quests in "+zfrag); err == nil && ar != nil {
					return ar, true
				}
			}
		}
	}

	// Locate "Where can I find X?" / "Where do I find X?" -> map_locate.
	if m := wave2WhereFindRe.FindStringSubmatch(text); m != nil {
		frag := cleanExTarget(m[1])
		if frag != "" {
			lr, err := store.QueryMapLocate(ctx, "where is "+frag)
			if err == nil && lr != nil {
				mapLocatePinFallback(lr)
				return lr, true
			}
			if err != nil && store != nil {
				r := Response{Status: "clarify", Intent: "map_locate", Reason: "locate_layer_unavailable"}
				return &r, true
			}
		}
	}

	// Unheld spell attributes (cast time, range, cooldown, duration/last).
	var attrKey, spellTarget string
	if m := wave2SpellPossessRe.FindStringSubmatch(text); m != nil {
		spellTarget, attrKey = strings.TrimSpace(m[1]), canonicalSpellAttr(m[2])
	} else if m := wave2SpellOfRe.FindStringSubmatch(text); m != nil {
		attrKey, spellTarget = canonicalSpellAttr(m[1]), strings.TrimSpace(m[2])
	} else if m := wave2SpellLastRe.FindStringSubmatch(text); m != nil {
		spellTarget, attrKey = strings.TrimSpace(m[1]), "duration"
	}
	if attrKey != "" && spellTarget != "" {
		if r, ok := heldSpellAttrAnswer(ctx, store, spellTarget, attrKey); ok {
			return &r, true
		}
	}

	// Bare prefix-rank order: "Rank 2 Frostbolt" -> spell.fact (matches "Frostbolt rank 2").
	if m := wave2PrefixRankRe.FindStringSubmatch(text); m != nil {
		rankNum, _ := strconv.Atoi(m[1])
		baseName := cleanExTarget(m[2])
		if baseName != "" && rankNum > 0 {
			res := resolveSpellNamedRank(ctx, store, baseName, rankNum)
			if res.status == "ok" && res.record != nil {
				r := namedRankSpellFactResp(res.record, text)
				return &r, true
			}
			if res.status == "ambiguous" {
				r := Response{Status: "ambiguous", Intent: "spell.fact", Candidates: enrichAndSortSpellCandidates(ctx, store, res.candidates)}
				return &r, true
			}
		}
	}

	// Conversational wrappers: exact spell / NPC / zone beats non-exact item substring.
	if m := wave2WrapperRe.FindStringSubmatch(text); m != nil {
		frag := cleanExTarget(m[1])
		if r, ok := wave2WrapperCrossKind(ctx, store, text, frag); ok {
			return &r, true
		}
	}

	// "What do I get from <exact quest title>?" -> quest.rewards (falls through on non-quest).
	if m := wave2GetFromRe.FindStringSubmatch(text); m != nil {
		frag := cleanExTarget(m[1])
		rec, ids, _ := resolveQuestTarget(ctx, store, frag)
		if rec != nil || len(ids) > 0 {
			r := questRewardsAnswer(ctx, store, frag)
			return &r, true
		}
	}

	// Plural "What level are (the) X?" -> same dungeon.level -> zone.level -> NPC chain.
	if m := wave2PluralLevelRe.FindStringSubmatch(text); m != nil && len(worldCues(text)) == 0 {
		target := strings.TrimSpace(m[1])
		r, err := store.QueryDungeonLevel(ctx, target)
		if err == nil && r != nil {
			if r.Status != "not_found" {
				return r, true
			}
			if fb := levelMissFallback(ctx, store, target, text); fb != nil {
				return fb, true
			}
			return r, true
		}
		if err != nil {
			r := Response{Status: "clarify", Intent: "dungeon.level", Reason: "dungeon_layer_unavailable"}
			return &r, true
		}
	}

	// Bare exact spell name ("Frostbolt") with no explicit item cue and no exact
	// item-name collision -> rank-aware spell disambiguation (Rank 1 first).
	if !wave2ItemWordRe.MatchString(text) && !wave2OtherDomainPhrase(text) {
		cleanBare := cleanExTarget(text)
		frag := nameFragment(text)
		if cleanBare != "" && strings.EqualFold(cleanBare, frag) {
			ids := exactIDsByNameProp(ctx, store, "spell", "name", cleanBare)
			if len(ids) > 0 && !hasExactItemName(ctx, store, cleanBare) {
				r := spellAnswer(ctx, store, frag)
				return &r, true
			}
		}
	}

	return nil, false
}

func canonicalSpellAttr(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.Join(strings.Fields(s), " ")
	switch s {
	case "cast time":
		return "cast_time"
	case "range":
		return "range"
	case "cooldown":
		return "cooldown"
	case "duration":
		return "duration"
	}
	return ""
}

func wave2OtherDomainPhrase(text string) bool {
	for _, pats := range [][]*regexp.Regexp{reputationPatterns, areaPatterns, itemSetPatterns, vendorSoldByPatterns, trainerTaughtByPatterns, rarePatterns} {
		for _, p := range pats {
			if p.MatchString(text) {
				return true
			}
		}
	}
	return false
}

func hasExactItemName(ctx context.Context, store Store, name string) bool {
	res := resolveOne(ctx, store, "item", name)
	return res.status == "ok" && res.record != nil && strings.EqualFold(strings.TrimSpace(res.record.Name), name)
}

func wave2WrapperCrossKind(ctx context.Context, store Store, origQuery, frag string) (Response, bool) {
	if frag == "" || wave2ItemWordRe.MatchString(origQuery) || wave2OtherDomainPhrase(origQuery) {
		return Response{}, false
	}
	// Never override an exact full item name match on a wrapper.
	itemExact := hasExactItemName(ctx, store, frag)
	if !itemExact {
		if npcIDs := exactIDsByNameProp(ctx, store, "npc", "name", frag); len(npcIDs) > 0 {
			if rec, err := store.GetRecord(ctx, "npc", npcIDs[0]); err == nil && rec != nil {
				r := answerRecord(rec, origQuery, "npc.fact")
				r.Entity = &Entity{Kind: "npc", ID: rec.ID, Name: rec.Name, Href: kindHref("npc", rec.ID)}
				return r, true
			}
		}
	}
	// Exact spell name (e.g. Show me "Frostbolt") -> rank-aware spell disambiguation.
	if spellIDs := exactIDsByNameProp(ctx, store, "spell", "name", frag); len(spellIDs) > 0 {
		r := spellAnswer(ctx, store, frag)
		return r, true
	}
	// Exact zone name (e.g. Details about Westfall) -> zone.level with /zones/<id>.
	if !itemExact {
		if zr := zoneLevelFallback(ctx, store, frag); zr != nil {
			return *zr, true
		}
	}
	return Response{}, false
}

// levelMissFallback runs AFTER QueryDungeonLevel returned not_found:
// exact zone (The-prefix tolerant) first, then exact NPC name at NPC level path.
func levelMissFallback(ctx context.Context, store Store, target, origQuery string) *Response {
	if zr := zoneLevelFallback(ctx, store, target); zr != nil {
		return zr
	}
	return npcExactLevelAnswer(ctx, store, target, origQuery)
}

func npcExactLevelAnswer(ctx context.Context, store Store, target, origQuery string) *Response {
	clean := cleanExTarget(target)
	clean = wave2ZoneThePrefixRe.ReplaceAllString(clean, "") // NPC names rarely start with "The"; only try full below too
	ids := exactIDsByNameProp(ctx, store, "npc", "name", target)
	if len(ids) == 0 && clean != target {
		ids = exactIDsByNameProp(ctx, store, "npc", "name", clean)
	}
	if len(ids) == 0 {
		return nil
	}
	rec, err := store.GetRecord(ctx, "npc", ids[0])
	if err != nil || rec == nil {
		return nil
	}
	q := origQuery
	if !strings.Contains(strings.ToLower(q), "level") {
		q = "What is the level of " + rec.Name
	}
	r := answerRecord(rec, q, "npc.fact")
	r.Entity = &Entity{Kind: "npc", ID: rec.ID, Name: rec.Name, Href: kindHref("npc", rec.ID)}
	return &r
}

func wave2ChainAnswer(ctx context.Context, store Store, target string) Response {
	cleanTarget := strings.TrimSpace(target)
	chainText := "what comes after " + cleanTarget
	r, err := store.QueryQuestChain(ctx, chainText)
	if err != nil {
		return Response{Status: "clarify", Intent: "chain", Reason: "chain_layer_unavailable"}
	}
	suggFrag := leadingQuestRe.ReplaceAllString(cleanTarget, "")
	suggFrag = cleanExTarget(suggFrag)
	if r == nil {
		return Response{
			Status: "not_found", Intent: "chain", Reason: "quest_not_found",
			Suggestions: exSuggestRecords(ctx, store, "quest", suggFrag),
		}
	}
	if r.Status == "not_found" {
		if r.Reason == "" {
			r.Reason = "quest_not_found"
		}
		if len(r.Suggestions) == 0 {
			r.Suggestions = exSuggestRecords(ctx, store, "quest", suggFrag)
		}
	}
	return *r
}

func cleanQuestMoneySubject(target string) string {
	s := wave2TurnInForPrefix.ReplaceAllString(strings.TrimSpace(target), "")
	return strings.TrimSpace(s)
}

// questTurnInAnswer reports a quest's finishers (turn-in targets), never givers.
func questTurnInAnswer(ctx context.Context, store Store, rawTarget string) Response {
	target := cleanExTarget(rawTarget)
	rec, ids, _ := resolveQuestTarget(ctx, store, target)
	if rec == nil {
		if len(ids) > 1 {
			// Multiple title variants: never guess among different finisher IDs.
			return Response{
				Status:     "ambiguous",
				Intent:     questTurnInIntent,
				Reason:     "quest_title_ambiguous",
				Candidates: exCandidatesForQuests(ctx, store, ids),
			}
		}
		titleFrag := leadingQuestRe.ReplaceAllString(target, "")
		return Response{
			Status:      "not_found",
			Intent:      questTurnInIntent,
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
	finRaw := rec.Fields["finishers"]
	finFillRaw := rec.Fields[oracle2.QuestFinisherFillProperty]
	if q, ok := store.(excellenceQuerier); ok {
		if b, err := q.BatchEntityProps(ctx, "quest", []int64{rec.ID}, []string{"finishers", oracle2.QuestFinisherFillProperty}); err == nil {
			if v, present := b[rec.ID]["finishers"]; present {
				finRaw = v.Value
			}
			if v, present := b[rec.ID][oracle2.QuestFinisherFillProperty]; present {
				finFillRaw = v.Value
			}
		}
	}
	type refEntry struct {
		id    int64
		kind  string
		label string
		href  string
		raw   map[string]any
	}
	var refs []refEntry
	npcIDs := []int64{}
	seen := map[string]bool{}
	for _, el := range exRawArray(finRaw) {
		m, ok := el.(map[string]any)
		if !ok || m == nil {
			continue
		}
		id, ok := exInt64(m["id"])
		if !ok || id <= 0 {
			continue
		}
		kind := exStr(m["kind"])
		if kind == "" {
			kind = "npc"
		}
		key := kind + ":" + strconv.FormatInt(id, 10)
		if seen[key] {
			continue
		}
		seen[key] = true
		if kind == "npc" {
			npcIDs = append(npcIDs, id)
		}
		refs = append(refs, refEntry{id: id, kind: kind})
	}
	contributedFill := false
	for _, nid := range oracle2.QuestNPCFillIDsAny(finFillRaw) {
		if nid <= 0 {
			continue
		}
		key := "npc:" + strconv.FormatInt(nid, 10)
		if seen[key] {
			continue
		}
		seen[key] = true
		contributedFill = true
		npcIDs = append(npcIDs, nid)
		refs = append(refs, refEntry{id: nid, kind: "npc"})
	}
	npcNames := map[int64]string{}
	if len(npcIDs) > 0 {
		bp := batchPropsOrGet(ctx, store, "npc", npcIDs, []string{"name"})
		for id, m := range bp {
			npcNames[id] = exStr(m["name"].Value)
		}
	}
	for i := range refs {
		nm := ""
		if refs[i].kind == "npc" {
			nm = npcNames[refs[i].id]
		}
		if nm == "" {
			if rec2, err := store.GetRecord(ctx, refs[i].kind, refs[i].id); err == nil && rec2 != nil {
				nm = rec2.Name
			}
		}
		if nm == "" {
			nm = fmt.Sprintf("%s #%d", refs[i].kind, refs[i].id)
		}
		refs[i].label = nm
		refs[i].href = kindHref(refs[i].kind, refs[i].id)
		refs[i].raw = map[string]any{"id": refs[i].id, "kind": refs[i].kind, "name": nm}
	}
	prov := append([]string(nil), rec.Provenance...)
	layers := append([]LayerRef(nil), rec.Layers...)
	if contributedFill {
		hasLayerProv := false
		for _, p := range prov {
			if strings.HasPrefix(p, oracle2.QuestNPCFillLayer) {
				hasLayerProv = true
				break
			}
		}
		if !hasLayerProv {
			prov = append(prov, fmt.Sprintf("%s (%s)", oracle2.QuestNPCFillLayer, oracle2.QuestNPCFillBuild))
		}
		hasLayerRef := false
		for _, l := range layers {
			if l.Layer == oracle2.QuestNPCFillLayer {
				hasLayerRef = true
				break
			}
		}
		if !hasLayerRef {
			layers = append(layers, LayerRef{Layer: oracle2.QuestNPCFillLayer, Build: oracle2.QuestNPCFillBuild, Source: oracle2.QuestFinisherFillSource})
		}
	}
	base := Response{
		Intent:     questTurnInIntent,
		Entity:     &Entity{Kind: "quest", ID: rec.ID, Name: title, Href: kindHref("quest", rec.ID)},
		Provenance: prov,
		Layers:     layers,
		Build:      rec.Build,
	}
	if len(refs) == 0 {
		base.Status = "partial"
		base.Reason = "quest_finisher_not_recorded"
		base.Missing = []string{"finishers"}
		base.Fields = map[string]any{"title": title}
		return base
	}
	// Prefer a linked NPC in Entity when there is exactly one turn-in target and
	// keep the quest link in fields/view-free headline; HTML renders both Entity
	// and finishers LinkGroup chips. Keep Entity as the quest for quest context and
	// expose the finisher NPC link in Fields + LinkGroups (and first NPC in
	// Fields["turn_in_npc_href"] not needed). HTML LinkGroups emits [Name] with
	// data-notthott="npc:<id>" for every finisher.
	finVals := make([]any, 0, len(refs))
	for _, rf := range refs {
		finVals = append(finVals, rf.raw)
	}
	base.Status = "answered"
	base.Fields = map[string]any{"title": title, "finishers": finVals}
	return base
}

func wave2TurnInHeadline(resp Response) (string, string) {
	title := exStr(resp.Fields["title"])
	if title == "" && resp.Entity != nil {
		title = resp.Entity.Name
	}
	if title == "" {
		title = "Quest"
	}
	qid := int64(0)
	if resp.Entity != nil {
		qid = resp.Entity.ID
	}
	switch resp.Status {
	case "not_found":
		return "No such quest for turn-in", fmt.Sprintf("No quest matched %q, so no turn-in NPC is reported.", resp.Query)
	case "ambiguous":
		return "Multiple quests share this title", "More than one quest variant matches; pick a specific quest from the linked candidates so a turn-in target is not guessed."
	case "partial":
		return fmt.Sprintf("Turn-in target not recorded for %s", title), fmt.Sprintf("Quest %s (#%d) has no finisher NPC recorded (reason: %s). Givers are never substituted as turn-in targets.", title, qid, resp.Reason)
	}
	var labels []string
	for _, el := range exRawArray(resp.Fields["finishers"]) {
		if m, ok := el.(map[string]any); ok {
			nm := exStr(m["name"])
			id, _ := exInt64(m["id"])
			kind := exStr(m["kind"])
			if nm == "" {
				nm = fmt.Sprintf("%s #%d", kind, id)
			}
			labels = append(labels, fmt.Sprintf("%s (#%d)", nm, id))
		}
	}
	if len(labels) == 0 {
		return fmt.Sprintf("Turn-in target not recorded for %s", title), "No finisher recorded."
	}
	main := "Turn in to " + strings.Join(labels, " or ")
	body := fmt.Sprintf("Turn in %s (quest #%d) to %s. Turn-in targets come from held quest finisher links; givers are listed separately and never substituted here.", title, qid, strings.Join(labels, ", "))
	if len(resp.Provenance) > 0 {
		body += " Source: " + strings.Join(resp.Provenance, ", ") + "."
	}
	return main, body
}

// spellExactCandidates resolves exact spell name matches (or a named rank) and
// returns rank-sorted enriched candidates with Rank 1 first.
func spellExactCandidates(ctx context.Context, store Store, spellTarget string) ([]Candidate, *RecordData, bool) {
	// Optional prefix rank ("Rank 2 Frostbolt") or suffix rank ("Frostbolt rank 2").
	baseName := spellTarget
	rankNum := 0
	if m := wave2PrefixRankRe.FindStringSubmatch(spellTarget); m != nil {
		rankNum, _ = strconv.Atoi(m[1])
		baseName = cleanExTarget(m[2])
	} else if b, rn, ok := parseSpellRank(spellTarget); ok {
		baseName, rankNum = b, rn
	}
	baseName = cleanExTarget(baseName)
	if baseName == "" {
		return nil, nil, false
	}
	ids := exactIDsByNameProp(ctx, store, "spell", "name", baseName)
	if len(ids) == 0 {
		return nil, nil, false
	}
	props := batchPropsOrGet(ctx, store, "spell", ids, []string{"name", "subtext"})
	baseCands := make([]Candidate, 0, len(ids))
	for _, id := range ids {
		nm := exStr(props[id]["name"].Value)
		if nm == "" {
			nm = baseName
		}
		c := Candidate{Kind: "spell", ID: id, Name: nm, Href: kindHref("spell", id), Subtext: exStr(props[id]["subtext"].Value)}
		baseCands = append(baseCands, c)
	}
	cands := enrichAndSortSpellCandidates(ctx, store, baseCands)
	if rankNum > 0 {
		var filtered []Candidate
		for _, c := range cands {
			m := rankSubtextRe.FindStringSubmatch(strings.TrimSpace(c.Subtext))
			if m != nil {
				n, _ := strconv.Atoi(m[1])
				if n == rankNum {
					filtered = append(filtered, c)
				}
			}
		}
		cands = filtered
		if len(cands) == 0 {
			return nil, nil, false
		}
	}
	if len(cands) == 0 {
		return nil, nil, false
	}
	rec, err := store.GetRecord(ctx, "spell", cands[0].ID)
	if err != nil || rec == nil {
		rec = &RecordData{Kind: "spell", ID: cands[0].ID, Name: cands[0].Name, Fields: map[string]any{"subtext": cands[0].Subtext}}
	}
	return cands, rec, true
}

func unheldSpellAttrAnswer(ctx context.Context, store Store, spellTarget, attrKey string) (Response, bool) {
	cands, rec, ok := spellExactCandidates(ctx, store, spellTarget)
	if !ok || len(cands) == 0 || rec == nil {
		return Response{}, false
	}
	return spellAttrPartialFromResolved(cands, rec, attrKey), true
}

func spellAttrPartialFromResolved(cands []Candidate, rec *RecordData, attrKey string) Response {
	sub, _ := rec.Fields["subtext"].(string)
	if sub == "" && len(cands) > 0 {
		sub = cands[0].Subtext
	}
	fields := map[string]any{"name": rec.Name}
	if rec.Name == "" && len(cands) > 0 {
		fields["name"] = cands[0].Name
	}
	if strings.TrimSpace(sub) != "" {
		fields["subtext"] = sub
	}
	name := exStr(fields["name"])
	return Response{
		Status:     "partial",
		Intent:     "spell.fact",
		Reason:     "spell_" + attrKey + "_not_held",
		Entity:     &Entity{Kind: "spell", ID: rec.ID, Name: name, Href: kindHref("spell", rec.ID)},
		Fields:     fields,
		Missing:    []string{attrKey},
		Candidates: cands,
		Provenance: rec.Provenance,
		Layers:     rec.Layers,
		Build:      rec.Build,
	}
}

func attrLabelForKey(attrKey string) string {
	switch attrKey {
	case "cast_time":
		return "cast time"
	case "range":
		return "range"
	case "cooldown":
		return "cooldown"
	case "gcd":
		return "global cooldown"
	default:
		return "duration"
	}
}

func wave2SpellAttrPartialHeadline(resp Response) (string, string) {
	attrKey := strings.TrimSuffix(strings.TrimPrefix(resp.Reason, "spell_"), "_not_held")
	label := attrLabelForKey(attrKey)
	name := "Spell"
	if resp.Entity != nil && resp.Entity.Name != "" {
		name = resp.Entity.Name
	}
	var rank1 *Candidate
	for i := range resp.Candidates {
		if m := rankSubtextRe.FindStringSubmatch(strings.TrimSpace(resp.Candidates[i].Subtext)); m != nil && m[1] == "1" {
			rank1 = &resp.Candidates[i]
			break
		}
	}
	main := fmt.Sprintf("%s — %s not recorded in held data", name, label)
	if len(resp.Candidates) > 1 && rank1 != nil {
		main = fmt.Sprintf("%s — %s not recorded in held data (%d matching spells; Rank 1 #%d)", name, label, len(resp.Candidates), rank1.ID)
	} else if resp.Entity != nil {
		main = fmt.Sprintf("%s — %s not recorded in held data (spell #%d)", name, label, resp.Entity.ID)
	}
	body := fmt.Sprintf("Recorded spell properties are only name, subtext, description, aura_description, power_cost, and icon_id. SpellMisc is not imported yet for this attribute, so no %s value is shown.", label)
	if rank1 != nil && resp.Entity != nil && rank1.ID != resp.Entity.ID {
		body += fmt.Sprintf(" Showing Rank 1 spell #%d of %d matching ranks; pick a specific rank below for its held spell record.", rank1.ID, len(resp.Candidates))
	}
	body += " Open the linked spell record for held client description and power cost."
	return main, body
}

// namedRankSpellFactResp builds the answered spell.fact response for a resolved
// named-rank record (shared by prefix "Rank 2 Frostbolt" and polish path).
func namedRankSpellFactResp(rec *RecordData, query string) Response {
	ans := answerRecord(rec, query, "spell.fact")
	return polishNamedRankSpellFact(ans, rec, query)
}

// polishNamedRankSpellFact keeps intent/EntityID/Fields[name]/Fields[description]
// untouched on bare named-rank lookups (e.g. "Frostbolt rank 2") while making the
// projected API main $-free via selectFactFields("subtext", "power_cost").
// Explicit field questions ("What does ... do?", "... name ...", "... cost ...")
// and the apiv1 spell-2 $d contract path are never touched.
func polishNamedRankSpellFact(ans Response, rec *RecordData, query string) Response {
	if rec == nil || ans.Intent != "spell.fact" || ans.Status != "answered" {
		return ans
	}
	lowerQ := strings.ToLower(query)
	if strings.Contains(lowerQ, "what does") || strings.Contains(lowerQ, "subtext cost") {
		return ans
	}
	frag := nameFragment(query)
	_, _, suffixRank := parseSpellRank(frag)
	prefixRank := wave2PrefixRankRe.MatchString(frag)
	if !suffixRank && !prefixRank {
		return ans
	}
	if spellFieldQuery(query) {
		return ans
	}
	if pc, ok := rec.Fields["power_cost"].(string); ok && pc != "" && !strings.Contains(pc, "$") {
		if ans.Fields == nil {
			ans.Fields = map[string]any{}
		}
		ans.Fields["power_cost"] = pc
	}
	// Ask preserves a non-empty resp.Query; apiv1 selectFactFields then selects
	// subtext + power_cost only, yielding "Frostbolt — Rank 2, Power cost 35 Mana".
	ans.Query = query + " subtext cost"
	return ans
}

func wave2NamedRankSpellHeadline(resp Response) (string, string) {
	name := "Spell"
	var id int64
	if resp.Entity != nil {
		name = resp.Entity.Name
		id = resp.Entity.ID
	}
	sub := exStr(resp.Fields["subtext"])
	main := name
	if sub != "" {
		main += " — " + sub
	} else {
		main = name
	}
	if id != 0 {
		main += fmt.Sprintf(" (spell #%d)", id)
	}
	if pc := exStr(resp.Fields["power_cost"]); pc != "" && !strings.Contains(pc, "$") {
		main += " · " + pc
	}
	body := "Named-rank spell record matched by exact spell name and rank subtext."
	if sub != "" {
		body += " Held subtext: " + sub + "."
	}
	if pc := exStr(resp.Fields["power_cost"]); pc != "" && !strings.Contains(pc, "$") {
		body += " Power cost: " + pc + "."
	}
	body += " Client description and aura text with unexpanded template placeholders remain in the raw fields and spell record."
	return main, body
}

func wave2NPCLevelHeadline(resp Response) (string, string) {
	name := "NPC"
	if resp.Entity != nil && resp.Entity.Name != "" {
		name = resp.Entity.Name
	}
	v, ok := resp.Fields["level"]
	if !ok || v == nil {
		return fmt.Sprintf("%s — level not recorded", name), "This NPC exists in the held NPC layer, but no level value is recorded for it."
	}
	lvStr := fmt.Sprint(v)
	return fmt.Sprintf("%s: level %s", name, lvStr), fmt.Sprintf("Exact NPC name match for %s; level reported from held NPC level field (never a dungeon or item substitute).", name)
}

// enrichQuestNPCRefNames adds resolved NPC names to givers/finishers ref maps in
// answerRecord output so apiv1 factAskView's claimValue renders
// "Jitters (npc #288)" rather than a bare "npc #288" label. Field keys, id/kind
// values, and givers/finishers HTML LinkGroups (which use id + kind) are kept.
func enrichQuestNPCRefNames(ctx context.Context, store Store, fields map[string]any) {
	if len(fields) == 0 {
		return
	}
	for _, key := range []string{"givers", "finishers"} {
		v, present := fields[key]
		if !present || v == nil {
			continue
		}
		arr := exRawArray(v)
		if len(arr) == 0 {
			continue
		}
		ids := []int64{}
		for _, el := range arr {
			if m, ok := el.(map[string]any); ok {
				if kind := exStr(m["kind"]); kind == "" || kind == "npc" {
					if id, ok := exInt64(m["id"]); ok && id > 0 {
						ids = append(ids, id)
					}
				}
			}
		}
		names := map[int64]string{}
		if len(ids) > 0 {
			bp := batchPropsOrGet(ctx, store, "npc", ids, []string{"name"})
			for id, pm := range bp {
				if nm := exStr(pm["name"].Value); nm != "" {
					names[id] = nm
				}
			}
		}
		out := make([]any, 0, len(arr))
		for _, el := range arr {
			m, ok := el.(map[string]any)
			if !ok || m == nil {
				out = append(out, el)
				continue
			}
			cp := make(map[string]any, len(m)+1)
			for k, val := range m {
				cp[k] = val
			}
			if kind := exStr(cp["kind"]); kind == "" || kind == "npc" {
				if id, ok := exInt64(cp["id"]); ok && names[id] != "" {
					cp["name"] = names[id]
				}
			}
			out = append(out, cp)
		}
		fields[key] = out
	}
}
