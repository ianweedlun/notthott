package askengine

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/pipeline/recipes"
)

// Ask Wave 3A: wire Batch-1 PG fields (spell cast_time_ms / range_*_yards /
// cooldown_ms / duration_ms / gcd_ms and item allowable_class) into real Ask
// answers, plus the "How many levels is X?" level-chain variant. Store remains
// frozen; lookups use Store.GetRecord plus the optional excellenceQuerier
// batch/exact helpers with graceful fallback on simple in-memory fakes.

const (
	itemMaskClassesMode = "classes"
	itemMaskCanUseMode  = "can_use"
)

// wave3ForeverClassesByID is the 9 Forever client ChrClasses (build
// 1.60.1.71619). ID 6 (Death Knight) is absent: its bit (1<<5 = 32) is never
// decoded into a class label by recipes.DecodeClassMask.
var wave3ForeverClassesByID = map[int]string{
	1: "Warrior", 2: "Paladin", 3: "Hunter", 4: "Rogue", 5: "Priest",
	7: "Shaman", 8: "Mage", 9: "Warlock", 11: "Druid",
}

var wave3ClassNameToID map[string]int

func init() {
	wave3ClassNameToID = make(map[string]int, len(wave3ForeverClassesByID))
	for id, name := range wave3ForeverClassesByID {
		wave3ClassNameToID[strings.ToLower(name)] = id
	}
}

var (
	wave3HowManyLevelsRe  = regexp.MustCompile(`(?i)^how\s+many\s+levels\s+(?:is|are)\s+(.+?)\s*[?.!]*$`)
	wave3ClassesCanRe     = regexp.MustCompile(`(?i)^(?:which|what)\s+classes\s+can\s+(?:use|equip)\s+(.+?)\s*[?.!]*$`)
	wave3CanClassUseRe    = regexp.MustCompile(`(?i)^can\s+(?:a|an)\s+([a-z][a-z\s-]*?)\s+use\s+(.+?)\s*[?.!]*$`)
	wave3SpellGCDPossRe   = regexp.MustCompile(`(?i)^what\s+is\s+(.+?)'s\s+(?:gcd|global\s+cooldown)\s*[?.!]*$`)
	wave3SpellGCDOfRe     = regexp.MustCompile(`(?i)^what\s+is\s+(?:the\s+)?(?:gcd|global\s+cooldown)\s+of\s+(.+?)\s*[?.!]*$`)
	wave3LeadingArticleRe = regexp.MustCompile(`(?i)^a\s+`)
	wave3ItemIDTargetRe   = regexp.MustCompile(`(?i)^item\s+#?(\d+)$`)
)

// wave3PreDispatch runs immediately after wave2PreDispatch (step 6a-w3). Every
// pattern below was verified to match 0 rows in toolkit/validation/ask-eval-*.csv.
func wave3PreDispatch(ctx context.Context, store Store, text string) (*Response, bool) {
	// "How many levels is Westfall?" -> same Wave 2 level chain as
	// "What level is X?" / "What level are X?" (dungeon -> zone -> exact NPC).
	if m := wave3HowManyLevelsRe.FindStringSubmatch(text); m != nil && len(worldCues(text)) == 0 {
		target := strings.TrimSpace(m[1])
		r, err := store.QueryDungeonLevel(ctx, target)
		if err == nil && r != nil {
			if r.Status != "not_found" {
				return r, true
			}
			if fb := levelMissFallback(ctx, store, target, "What is the level of "+target); fb != nil {
				return fb, true
			}
			return r, true
		}
		if err != nil {
			rr := Response{Status: "clarify", Intent: "dungeon.level", Reason: "dungeon_layer_unavailable"}
			return &rr, true
		}
	}

	// Bonus GCD phrasings (0 CSV rows; 0 pre-existing test assertions).
	var gcdTarget string
	if m := wave3SpellGCDPossRe.FindStringSubmatch(text); m != nil {
		gcdTarget = strings.TrimSpace(m[1])
	} else if m := wave3SpellGCDOfRe.FindStringSubmatch(text); m != nil {
		gcdTarget = strings.TrimSpace(m[1])
	}
	if gcdTarget != "" {
		if r, ok := heldSpellAttrAnswer(ctx, store, gcdTarget, "gcd"); ok {
			return &r, true
		}
	}

	// Item AllowableClass class-list questions.
	if m := wave3ClassesCanRe.FindStringSubmatch(text); m != nil {
		r := itemClassMaskListAnswer(ctx, store, strings.TrimSpace(m[1]))
		return &r, true
	}
	// "Can a <class> use <item>?" (and "Can an <class> use ...").
	if m := wave3CanClassUseRe.FindStringSubmatch(text); m != nil {
		clsRaw := strings.ToLower(strings.Join(strings.Fields(m[1]), " "))
		target := strings.TrimSpace(m[2])
		clsID, ok := wave3ClassNameToID[clsRaw]
		if !ok {
			parts := strings.Fields(clsRaw)
			for i, w := range parts {
				if w != "" {
					parts[i] = strings.ToUpper(w[:1]) + w[1:]
				}
			}
			clsTitle := strings.Join(parts, " ")
			r := Response{
				Status: "clarify",
				Intent: "item.fact",
				Reason: "unsupported_class_for_forever",
				Fields: map[string]any{
					"class_mask_mode":   "unsupported_class",
					"unsupported_class": clsTitle,
				},
			}
			return &r, true
		}
		r := itemClassMaskCanUseAnswer(ctx, store, target, clsID, wave3ForeverClassesByID[clsID])
		return &r, true
	}

	return nil, false
}

// ---------------------------------------------------------------------------
// Spell attributes (Batch-1 PG spell fields)
// ---------------------------------------------------------------------------

func heldSpellAttrAnswer(ctx context.Context, store Store, spellTarget, attrKey string) (Response, bool) {
	cands, rec, ok := spellExactCandidates(ctx, store, spellTarget)
	if !ok || len(cands) == 0 || rec == nil {
		return Response{}, false
	}
	// Read from resolved record Fields, supplementing via BatchEntityProps for
	// stores that expose provenance props separately from GetRecord.
	need := []string{}
	switch attrKey {
	case "cast_time":
		need = []string{"cast_time_ms"}
	case "range":
		need = []string{"range_min_yards", "range_max_yards"}
	case "cooldown":
		need = []string{"cooldown_ms"}
	case "duration":
		need = []string{"duration_ms"}
	case "gcd":
		need = []string{"gcd_ms"}
	default:
		return spellAttrPartialFromResolved(cands, rec, attrKey), true
	}
	vals := map[string]int64{}
	missing := map[string]bool{}
	for _, k := range need {
		v, present := rec.Fields[k]
		if n, ok := exInt64(v); ok && present {
			vals[k] = n
		} else {
			missing[k] = true
		}
	}
	if len(missing) > 0 {
		bp := batchPropsOrGet(ctx, store, "spell", []int64{rec.ID}, need)
		for k := range missing {
			if row, ok := bp[rec.ID][k]; ok {
				if n, ok := exInt64(row.Value); ok {
					vals[k] = n
					delete(missing, k)
				}
			}
		}
	}
	// Required PG field(s) absent or non-numeric -> exact Wave 2 partial fallback
	// (keeps hermetic Wave 2 tests that omit these fields green, unmodified).
	if len(missing) > 0 {
		return spellAttrPartialFromResolved(cands, rec, attrKey), true
	}

	sub := exStr(rec.Fields["subtext"])
	if sub == "" {
		sub = cands[0].Subtext
	}
	name := rec.Name
	if name == "" {
		name = cands[0].Name
	}
	fields := map[string]any{
		"name":       name,
		"spell_attr": attrKey,
	}
	if strings.TrimSpace(sub) != "" {
		fields["subtext"] = sub
	}
	for _, k := range need {
		fields[k] = vals[k]
	}
	r := Response{
		Status:     "answered",
		Intent:     "spell.attr",
		Entity:     &Entity{Kind: "spell", ID: rec.ID, Name: name, Href: kindHref("spell", rec.ID)},
		Fields:     fields,
		Provenance: rec.Provenance,
		Layers:     rec.Layers,
		Build:      rec.Build,
	}
	return r, true
}

// formatMSDuration renders millisecond durations deterministically:
// 1500 -> "1.5 sec", 1800 -> "1.8 sec", 5000 -> "5 sec", 60000 -> "1 min".
func formatMSDuration(ms int64) string {
	if ms >= 60000 && ms%60000 == 0 {
		return fmt.Sprintf("%d min", ms/60000)
	}
	sec := strconv.FormatFloat(float64(ms)/1000.0, 'f', -1, 64)
	return sec + " sec"
}

func wave3SpellLabel(name, sub string) string {
	sub = strings.TrimSpace(sub)
	if sub != "" {
		return fmt.Sprintf("%s (%s)", name, sub)
	}
	return name
}

func wave3SpellAttrHeadline(resp Response) (string, string) {
	attrKey := exStr(resp.Fields["spell_attr"])
	name, sub := "Spell", ""
	if resp.Entity != nil && resp.Entity.Name != "" {
		name = resp.Entity.Name
	}
	if resp.Entity == nil || name == "Spell" {
		if n := exStr(resp.Fields["name"]); n != "" {
			name = n
		}
	}
	sub = exStr(resp.Fields["subtext"])
	label := wave3SpellLabel(name, sub)
	id := int64(0)
	if resp.Entity != nil {
		id = resp.Entity.ID
	}

	var main, body string
	switch attrKey {
	case "cast_time":
		ms, _ := exInt64(resp.Fields["cast_time_ms"])
		main = fmt.Sprintf("%s — Cast time: %s (%d ms)", label, formatMSDuration(ms), ms)
		body = fmt.Sprintf("Cast time %d ms (%s) from held client SpellCastTimes.Base (cast_time_ms) for spell #%d; no template estimate.", ms, formatMSDuration(ms), id)
	case "range":
		rmin, _ := exInt64(resp.Fields["range_min_yards"])
		rmax, _ := exInt64(resp.Fields["range_max_yards"])
		main = fmt.Sprintf("%s — Range: %d–%d yd", label, rmin, rmax)
		body = fmt.Sprintf("Range min %d yd, max %d yd (range_min_yards=%d, range_max_yards=%d) from held client SpellRange for spell #%d.", rmin, rmax, rmin, rmax, id)
	case "cooldown":
		ms, _ := exInt64(resp.Fields["cooldown_ms"])
		if ms == 0 {
			main = fmt.Sprintf("%s — Cooldown: none", label)
			body = fmt.Sprintf("Held client cooldown_ms = 0 ms, meaning no spell-specific cooldown for %s (spell #%d); global cooldown rules are separate.", name, id)
		} else {
			main = fmt.Sprintf("%s — Cooldown: %s (%d ms)", label, formatMSDuration(ms), ms)
			body = fmt.Sprintf("Cooldown %d ms (%s) from held client SpellCooldowns.RecoveryTime (cooldown_ms) for spell #%d.", ms, formatMSDuration(ms), id)
		}
	case "duration":
		ms, _ := exInt64(resp.Fields["duration_ms"])
		main = fmt.Sprintf("%s — Duration: %s (%d ms)", label, formatMSDuration(ms), ms)
		body = fmt.Sprintf("Duration %d ms (%s) from held client SpellDuration.Duration (duration_ms) for spell #%d.", ms, formatMSDuration(ms), id)
	case "gcd":
		ms, _ := exInt64(resp.Fields["gcd_ms"])
		main = fmt.Sprintf("%s — Global cooldown (GCD): %s (%d ms)", label, formatMSDuration(ms), ms)
		body = fmt.Sprintf("Global cooldown %d ms (%s) from held client SpellCooldowns.StartRecoveryTime (gcd_ms) for spell #%d.", ms, formatMSDuration(ms), id)
	default:
		return fallbackHeadline(resp)
	}
	if len(resp.Provenance) > 0 {
		body += " Source: " + strings.Join(resp.Provenance, ", ") + "."
	}
	return main, body
}

// ---------------------------------------------------------------------------
// Item AllowableClass usability (Batch-1 PG item.allowable_class)
// ---------------------------------------------------------------------------

type wave3ItemMaskEntry struct {
	id      int64
	name    string
	mask    int64
	hasMask bool
}

func wave3ResolveItemName(itemTarget string) string {
	return cleanExTarget(strings.TrimSpace(itemTarget))
}

func wave3LoadItemEntries(ctx context.Context, store Store, rawTarget string) []wave3ItemMaskEntry {
	target := wave3ResolveItemName(rawTarget)
	tryTargets := []string{target}
	if stripped := wave3LeadingArticleRe.ReplaceAllString(target, ""); stripped != "" && !strings.EqualFold(stripped, target) {
		tryTargets = append(tryTargets, strings.TrimSpace(stripped))
	}
	var ids []int64
	if m := wave3ItemIDTargetRe.FindStringSubmatch(target); m != nil {
		id, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil || id <= 0 {
			return nil
		}
		rec, err := store.GetRecord(ctx, "item", id)
		if err != nil || rec == nil {
			return nil
		}
		ids = []int64{id}
	} else {
		for _, t := range tryTargets {
			if t == "" {
				continue
			}
			ids = exactIDsByNameProp(ctx, store, "item", "name", t)
			if len(ids) > 0 {
				break
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	const maxExactItemIDs = 64
	if len(ids) > maxExactItemIDs {
		ids = ids[:maxExactItemIDs]
	}
	bp := batchPropsOrGet(ctx, store, "item", ids, []string{"name", "allowable_class"})
	out := make([]wave3ItemMaskEntry, 0, len(ids))
	for _, id := range ids {
		nm := exStr(bp[id]["name"].Value)
		var mask int64
		hasMask := false
		if v := bp[id]["allowable_class"].Value; v != nil {
			if m, ok := exInt64(v); ok {
				mask, hasMask = m, true
			}
		}
		// Fall back to GetRecord().Fields when batch props omitted a value (or
		// when provenance record is needed for display/provenance strings).
		if !hasMask || nm == "" {
			if rec, err := store.GetRecord(ctx, "item", id); err == nil && rec != nil {
				if nm == "" {
					nm = rec.Name
				}
				if !hasMask {
					if v, present := rec.Fields["allowable_class"]; present && v != nil {
						if m, ok := exInt64(v); ok {
							mask, hasMask = m, true
						}
					}
				}
			}
		}
		if nm == "" {
			nm = fmt.Sprintf("Item %d", id)
		}
		out = append(out, wave3ItemMaskEntry{id: id, name: nm, mask: mask, hasMask: hasMask})
	}
	return out
}

func wave3ItemCandidates(entries []wave3ItemMaskEntry) []Candidate {
	out := make([]Candidate, 0, len(entries))
	for _, e := range entries {
		out = append(out, Candidate{Kind: "item", ID: e.id, Name: e.name, Href: kindHref("item", e.id)})
	}
	return out
}

func wave3ItemBaseFromRecord(ctx context.Context, store Store, e wave3ItemMaskEntry) Response {
	r := Response{
		Intent: "item.fact",
		Entity: &Entity{Kind: "item", ID: e.id, Name: e.name, Href: kindHref("item", e.id)},
	}
	if rec, err := store.GetRecord(ctx, "item", e.id); err == nil && rec != nil {
		r.Provenance = rec.Provenance
		r.Layers = rec.Layers
		r.Build = rec.Build
	}
	return r
}

func itemClassMaskListAnswer(ctx context.Context, store Store, rawTarget string) Response {
	entries := wave3LoadItemEntries(ctx, store, rawTarget)
	if len(entries) == 0 {
		return Response{
			Status:      "not_found",
			Intent:      "item.fact",
			Reason:      "item_not_found",
			Fields:      map[string]any{"class_mask_mode": "classes"},
			Suggestions: exSuggestRecords(ctx, store, "item", wave3ResolveItemName(rawTarget)),
		}
	}
	// Conflict check across exact-name items that carry allowable_class.
	maskIDs := map[int64][]int64{}
	for _, e := range entries {
		if e.hasMask {
			maskIDs[e.mask] = append(maskIDs[e.mask], e.id)
		}
	}
	if len(maskIDs) > 1 {
		r := wave3ItemBaseFromRecord(ctx, store, entries[0])
		r.Status = "ambiguous"
		r.Reason = "allowable_class_conflict"
		r.Candidates = wave3ItemCandidates(entries)
		r.Entity = nil
		r.Fields = map[string]any{"class_mask_mode": itemMaskClassesMode}
		return r
	}
	chosen := entries[0]
	// Prefer an entry that actually holds allowable_class when some duplicates miss it.
	if !chosen.hasMask {
		for _, e := range entries {
			if e.hasMask {
				chosen = e
				break
			}
		}
	}
	r := wave3ItemBaseFromRecord(ctx, store, chosen)
	if !chosen.hasMask {
		r.Status = "partial"
		r.Reason = "allowable_class_not_held"
		r.Missing = []string{"allowable_class"}
		r.Fields = map[string]any{"name": chosen.name, "class_mask_mode": itemMaskClassesMode}
		return r
	}
	allowed := recipes.DecodeClassMask(uint32(int32(chosen.mask)), wave3ForeverClassesByID)
	if allowed == nil {
		allowed = []string{}
	}
	r.Status = "answered"
	r.Intent = "item.class_mask"
	r.Fields = map[string]any{
		"name":            chosen.name,
		"allowable_class": chosen.mask,
		"allowed_classes": allowed,
		"class_mask_mode": itemMaskClassesMode,
	}
	return r
}

func itemClassMaskCanUseAnswer(ctx context.Context, store Store, rawTarget string, classID int, className string) Response {
	entries := wave3LoadItemEntries(ctx, store, rawTarget)
	baseFields := map[string]any{
		"class_mask_mode": itemMaskCanUseMode,
		"queried_class":   className,
	}
	if len(entries) == 0 {
		r := Response{
			Status:      "not_found",
			Intent:      "item.fact",
			Reason:      "item_not_found",
			Fields:      baseFields,
			Suggestions: exSuggestRecords(ctx, store, "item", wave3ResolveItemName(rawTarget)),
		}
		return r
	}
	maskIDs := map[int64]bool{}
	for _, e := range entries {
		if e.hasMask {
			maskIDs[e.mask] = true
		}
	}
	if len(maskIDs) > 1 {
		r := wave3ItemBaseFromRecord(ctx, store, entries[0])
		r.Status = "ambiguous"
		r.Reason = "allowable_class_conflict"
		r.Candidates = wave3ItemCandidates(entries)
		r.Entity = nil
		r.Fields = map[string]any{
			"class_mask_mode": itemMaskCanUseMode,
			"queried_class":   className,
		}
		return r
	}
	chosen := entries[0]
	if !chosen.hasMask {
		for _, e := range entries {
			if e.hasMask {
				chosen = e
				break
			}
		}
	}
	r := wave3ItemBaseFromRecord(ctx, store, chosen)
	if !chosen.hasMask {
		r.Status = "partial"
		r.Reason = "allowable_class_not_held"
		r.Missing = []string{"allowable_class"}
		r.Fields = map[string]any{
			"name":            chosen.name,
			"class_mask_mode": itemMaskCanUseMode,
			"queried_class":   className,
		}
		return r
	}
	allowed := wave3MaskAllowsClass(chosen.mask, classID)
	allowedNames := recipes.DecodeClassMask(uint32(int32(chosen.mask)), wave3ForeverClassesByID)
	if allowedNames == nil {
		allowedNames = []string{}
	}
	r.Status = "answered"
	r.Intent = "item.class_mask"
	r.Fields = map[string]any{
		"name":              chosen.name,
		"allowable_class":   chosen.mask,
		"allowed_classes":   allowedNames,
		"queried_class":     className,
		"mask_allows_class": allowed,
		"class_mask_mode":   itemMaskCanUseMode,
	}
	return r
}

func wave3MaskAllowsClass(mask int64, classID int) bool {
	if mask == -1 {
		return true
	}
	if classID < 1 || classID > 32 {
		return false
	}
	return uint32(int32(mask))&(uint32(1)<<uint(classID-1)) != 0
}

func wave3StrSlice(v any) []string {
	switch x := v.(type) {
	case []string:
		return x
	case []any:
		out := make([]string, 0, len(x))
		for _, el := range x {
			if s, ok := el.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func wave3ItemMaskHeadline(resp Response) (string, string, bool) {
	mode := exStr(resp.Fields["class_mask_mode"])
	if mode == "" {
		return "", "", false
	}
	if mode == "unsupported_class" || resp.Reason == "unsupported_class_for_forever" {
		m, b := wave3UnsupportedClassHeadline(resp)
		return m, b, true
	}
	if resp.Status == "not_found" {
		return "No such item in this build",
			fmt.Sprintf("No item with that exact name matched %q, so no AllowableClass answer is reported. Reported, not guessed.", resp.Query), true
	}
	if resp.Status == "ambiguous" {
		return "Multiple matching items disagree on class mask",
			"Exact-name item records carry different client AllowableClass masks; linked candidates are listed so no single class answer is guessed.", true
	}
	itemName := "Item"
	if resp.Entity != nil && resp.Entity.Name != "" {
		itemName = resp.Entity.Name
	} else if n := exStr(resp.Fields["name"]); n != "" {
		itemName = n
	}
	provSuffix := ""
	if len(resp.Provenance) > 0 {
		provSuffix = " Source: " + strings.Join(resp.Provenance, ", ") + "."
	}
	switch {
	case resp.Reason == "allowable_class_not_held":
		return fmt.Sprintf("%s — AllowableClass not recorded in held item data", itemName),
			"Client AllowableClass property is absent on this item record in the held layer; class usability is reported as not recorded, never guessed." + provSuffix, true
	case mode == "classes":
		mask, _ := exInt64(resp.Fields["allowable_class"])
		if mask == -1 {
			return fmt.Sprintf("%s — No explicit class restriction (client mask)", itemName),
				"Client AllowableClass = -1 (all class bits); armor/skill proficiency rules are separate." + provSuffix, true
		}
		names := wave3StrSlice(resp.Fields["allowed_classes"])
		namesStr := strings.Join(names, ", ")
		if namesStr == "" {
			namesStr = "none of the 9 Forever client classes"
		}
		body := fmt.Sprintf("From client AllowableClass mask (%d); armor/skill proficiency rules are separate. Decoded bits: %s (AllowableClass is a class bitmask, not an armor-proficiency list).", mask, strings.Join(names, ", ")) + provSuffix
		// Card-mandated concise provenance line kept verbatim at start of body.
		body = "From client AllowableClass mask; armor/skill proficiency rules are separate. " +
			fmt.Sprintf("Mask %d decodes to: %s (layer client).", mask, namesStr) + provSuffix
		return fmt.Sprintf("%s — Classes (client mask): %s", itemName, namesStr), body, true
	case mode == "can_use":
		mask, _ := exInt64(resp.Fields["allowable_class"])
		cls := exStr(resp.Fields["queried_class"])
		if cls == "" {
			cls = "Class"
		}
		clsID := wave3ClassNameToID[strings.ToLower(cls)]
		allowed := wave3MaskAllowsClass(mask, clsID)
		if mask == -1 && allowed {
			return fmt.Sprintf("%s — Allowed by client class mask: no class restriction recorded", itemName),
				"Client AllowableClass = -1 (all class bits). Scoped to client AllowableClass mask; armor/skill proficiency rules are separate." + provSuffix, true
		}
		if allowed {
			return fmt.Sprintf("%s — Allowed by client class mask: %s", itemName, cls),
				fmt.Sprintf("Allowed by client AllowableClass mask %d (bit %d set). Scoped to client AllowableClass mask; armor/skill proficiency rules are separate.", mask, clsID-1) + provSuffix, true
		}
		names := wave3StrSlice(resp.Fields["allowed_classes"])
		namesStr := strings.Join(names, ", ")
		if namesStr == "" {
			namesStr = "none of the 9 Forever client classes"
		}
		return fmt.Sprintf("%s — Not allowed by client class mask: %s", itemName, cls),
			fmt.Sprintf("Client AllowableClass mask %d does not include %s. Allowed classes on this mask: %s. Scoped to client AllowableClass mask; armor/skill proficiency rules are separate.", mask, cls, namesStr) + provSuffix, true
	}
	return "", "", false
}

func wave3UnsupportedClassHeadline(resp Response) (string, string) {
	cls := exStr(resp.Fields["unsupported_class"])
	if cls == "" {
		cls = "That class"
	}
	return cls + " is not a Forever client class",
		cls + " is not one of the 9 Forever client classes (Warrior, Paladin, Hunter, Rogue, Priest, Shaman, Mage, Warlock, Druid). No class-mask usability answer is invented for an unsupported class."
}
