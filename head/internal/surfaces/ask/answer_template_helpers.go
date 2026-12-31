package ask

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/askengine"
)

// Plain-text presentation helpers for Ask answer templates.
// Helpers in this file NEVER build or return HTML markup; templ components in
// answer_templates.templ own all element structure and escaping.

var fieldLabelOverrides = map[string]string{
	"power_cost":            "Power cost",
	"cast_time_ms":          "Cast time",
	"range_max":             "Max range",
	"range_min":             "Min range",
	"duration_ms":           "Duration",
	"cooldown_ms":           "Cooldown",
	"instance_type":         "Instance type",
	"min_level":             "Min level",
	"max_level":             "Max level",
	"max_level_suggestion":  "Max level suggestion",
	"max_players":           "Max players",
	"allowable_class":       "Allowable class mask",
	"allowed_classes":       "Allowed classes",
	"queried_class":         "Queried class",
	"mask_allows_class":     "Allows queried class",
	"item_level":            "Item level",
	"required_level":        "Required level",
	"level":                 "Level",
	"name":                  "Name",
	"title":                 "Title",
	"subtext":               "Subtext",
	"money_text":            "Money",
	"method_label":          "Method",
	"zone_name":             "Zone",
	"both_count":            "In both sources",
	"item_source_npcs_held": "NPCs with recorded loot data",
}

// fieldDisplayLabel converts a raw field key to a human Title Case-ish label
// with no underscores. Unknown keys are humanized by splitting on '_'.
func fieldDisplayLabel(k string) string {
	if label, ok := fieldLabelOverrides[k]; ok {
		return label
	}
	words := strings.Fields(strings.ReplaceAll(k, "_", " "))
	if len(words) == 0 {
		return "Field"
	}
	var out []string
	for _, w := range words {
		r := []rune(w)
		r[0] = []rune(strings.ToUpper(string(r[0])))[0]
		out = append(out, string(r))
	}
	label := strings.Join(out, " ")
	if k == "power_cost" || k == "cast_time_ms" {
		return fieldLabelOverrides[k]
	}
	// Sentence-style capitalization after first word for readability.
	if len(out) > 1 {
		parts := strings.Split(label, " ")
		for i := 1; i < len(parts); i++ {
			parts[i] = strings.ToLower(parts[i])
		}
		label = strings.Join(parts, " ")
	}
	return label
}

// internalFieldKeys are machine/mode/flag keys moved into DetailFieldPairs
// inside the provenance disclosure rather than the primary fact list.
var internalFieldKeys = map[string]bool{
	"spell_attr":      true,
	"class_mask_mode": true,
	"prereq_ids":      true,
	"item_id":         true,
	"quest_id":        true,
	"npc_id":          true,
	"zone_id":         true,
	"mode":            true,
	"intent":          true,
	"status":          true,
	"reason":          true,
	"givers":          true,
	"finishers":       true,
	"entrance_source": true,
}

func isInternalFieldKey(k string) bool { return internalFieldKeys[k] }

// isRawJSONValue reports JSON object/array encodings that should never render
// raw in the primary fact rows.
func isRawJSONValue(v string) bool {
	t := strings.TrimSpace(v)
	if strings.HasPrefix(t, "{") {
		return true
	}
	if strings.HasPrefix(t, "[") && (strings.Contains(t, "{") || strings.Contains(t, "\"")) {
		return true
	}
	return false
}

// cleanPrimaryValue renders plain scalar values and joins scalar string/number
// lists into a readable comma-separated phrase (never raw JSON for lists of scalars).
func cleanPrimaryValue(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case []string:
		return strings.Join(x, ", ")
	case []any:
		parts := make([]string, 0, len(x))
		for _, el := range x {
			switch e := el.(type) {
			case map[string]any, []any:
				return formatFieldVal(v)
			case nil:
				continue
			default:
				parts = append(parts, strOf(e))
			}
		}
		return strings.Join(parts, ", ")
	default:
		return formatFieldVal(v)
	}
}

// formatDetailVal formats values for the collapsed provenance table. JSON
// arrays/objects are indented so no literal "[{" or '["' token is emitted.
func formatDetailVal(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	if v == nil {
		return ""
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return formatFieldVal(v)
	}
	return string(b)
}

// partitionFieldPairs splits resp.Fields into clean primary pairs and
// provenance-only detail pairs. linkKeys are keys already rendered as link groups.
func partitionFieldPairs(fields map[string]any, linkKeys map[string]bool) (primary, detail []FieldPair) {
	if len(fields) == 0 {
		return nil, nil
	}
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	// Deterministic sorted order without importing sort twice elsewhere.
	for i := 0; i < len(keys); i++ {
		for j := i + 1; j < len(keys); j++ {
			if keys[j] < keys[i] {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}
	for _, k := range keys {
		val := cleanPrimaryValue(fields[k])
		dval := formatDetailVal(fields[k])
		if isInternalFieldKey(k) || (linkKeys != nil && linkKeys[k]) || isRawJSONValue(formatFieldVal(fields[k])) || val == "" || strings.Contains(val, "v_field_provenance") {
			detail = append(detail, FieldPair{Key: k, Value: dval})
			continue
		}
		primary = append(primary, FieldPair{Key: k, Value: val})
	}
	return primary, detail
}

// fieldDisplayLabel never emits an underscore — defensive normalization helper.
func cleanHumanLabel(label string) string {
	return strings.ReplaceAll(label, "_", " ")
}

func linkGroupDisplayLabel(label string) string {
	switch label {
	case "givers":
		return "Given by"
	case "quest_starters":
		return "Started by"
	case "finishers":
		return "Turn-in quests"
	case "learned_from_items":
		return "Learned from (client item source)"
	case "teaches_items":
		return "Recipe-book items that teach this spell"
	case "teaches_spells":
		return "Spells taught by this item"
	default:
		return fieldDisplayLabel(label)
	}
}

func statusHumanLabel(status string) string {
	switch status {
	case "partial":
		return "Partial answer"
	case "ambiguous":
		return "Multiple matches"
	case "clarify":
		return "Needs clarification"
	case "not_found":
		return "No match found"
	case "error":
		return "Error"
	default:
		return fieldDisplayLabel(status)
	}
}

var (
	reMoneyEqParen         = regexp.MustCompile(`\s*\([^)]*money\s*=\s*-?\d+[^)]*\)`)
	reProvParen            = regexp.MustCompile(`\s*\([^)]*v_field_provenance[^)]*\)`)
	reReasonParen          = regexp.MustCompile(`\s*\(reason:\s*[^)]+\)`)
	reLearnableSourceParen = regexp.MustCompile(`\s*\(learnable skill source: [^)]*\)`)
	reUiMapToken           = regexp.MustCompile(`,?\s*UiMap\s+\d+`)
)

// stripLayerParens removes parenthetical clauses that start with "(layer ",
// honoring nested parentheses (attribution text such as
// "(GPL-3.0; CC BY-SA 4.0 parts)" nests inside the clause) so no dangling ")"
// or truncated build number is left behind.
func stripLayerParens(s string) string {
	const marker = "(layer "
	for {
		idx := strings.Index(s, marker)
		if idx < 0 {
			return s
		}
		depth := 0
		end := -1
		for i := idx; i < len(s); i++ {
			switch s[i] {
			case '(':
				depth++
			case ')':
				depth--
				if depth == 0 {
					end = i
				}
			}
			if end >= 0 {
				break
			}
		}
		if end < 0 {
			return s
		}
		start := idx
		for start > 0 && (s[start-1] == ' ' || s[start-1] == '	') {
			start--
		}
		s = s[:start] + s[end+1:]
	}
}

// stripMachineSentences removes whole machine/source sentences by splitting on
// ". " so decimal build numbers like 1.60.1.71619 are never split mid-version.
func stripMachineSentences(s string) string {
	var kept []string
	for _, part := range strings.Split(s, ". ") {
		trimmed := strings.TrimSpace(part)
		if strings.HasPrefix(trimmed, "Gaps:") ||
			strings.HasPrefix(trimmed, "Source:") ||
			strings.HasPrefix(trimmed, "Source layers:") ||
			strings.HasPrefix(trimmed, "Reason:") ||
			strings.HasPrefix(trimmed, "Recipe/reagent data:") ||
			strings.HasPrefix(trimmed, "Skill-line names:") ||
			strings.HasPrefix(trimmed, "Resolved exact zone name to zone") ||
			strings.Contains(part, "quest.prereq") ||
			strings.Contains(part, "breadcrumb: true") ||
			strings.Contains(part, "class_mask_mode") {
			continue
		}
		kept = append(kept, part)
	}
	return strings.Join(kept, ". ")
}

// redundantBodyWithView reports whether the engine body only repeats what the
// typed rows view already lists (example names/samples or a source-layer
// roster). The HTML answer omits the body (the handler keeps the raw text in
// the provenance drawer); the JSON API body is never touched.
func redundantBodyWithView(vm AskViewModel) bool {
	if vm.Resp.Intent == "quest.givers" {
		switch g := vm.Resp.Fields["givers"].(type) {
		case []any:
			if len(g) > 0 {
				return true
			}
		case []map[string]any:
			if len(g) > 0 {
				return true
			}
		}
	}
	v := vm.Resp.View
	if v == nil {
		return false
	}
	switch v.Kind {
	case "trainers_taught_by", "vendors_sold_by":
		return len(v.Rows) > 0
	case "item_sources":
		return len(v.DroppedBy) > 0
	case "map", "travel_flight", "dungeon_entrance":
		return true
	case "reputation":
		return len(v.Rows) > 0
	}
	switch vm.Resp.Intent {
	case "holiday.schedule", "item.teaches", "npc.services", "npc.service_flag":
		return vm.Resp.Status == "answered" || vm.Resp.Status == "partial"
	}
	return false
}

// isAskMachineFieldKey reports aggregate/helper field keys that restate what a
// typed rows view already shows (counts, layer/build mirrors, flags) or repeat
// the headline entity name. They render only inside the provenance drawer.
func isAskMachineFieldKey(k string) bool {
	switch k {
	case "availability", "craft_focus", "total_rows", "name", "title", "subtext",
		"amount_disagreement_count", "conflict_count", "rep_quest_count",
		"ui_map", "x", "y", "x_percent", "y_percent", "zone_status":
		return true
	}
	for _, p := range []string{
		"crafted_by", "designed", "dropped_by", "sold_by", "recorded",
		"recipe_book", "eg_observed", "in_sold_by", "object_givers", "entrance",
	} {
		if k == p || strings.HasPrefix(k, p+"_") {
			return true
		}
	}
	return false
}

// isProvenanceDisplayValue reports field values that carry layer/build/source
// provenance rather than player-facing facts. They render only inside the
// provenance drawer, never in the primary fact rows.
func isProvenanceDisplayValue(v string) bool {
	l := strings.ToLower(strings.TrimSpace(v))
	if l == "" {
		return false
	}
	for _, tok := range []string{
		"annot:", "world:", "oracle:", "community:", "ui_map", "uimap ",
		"foreverfraddons", "foreverdb", "eglink", "polestar", "questie",
		"data from ", "1.60.",
	} {
		if strings.Contains(l, tok) {
			return true
		}
	}
	return false
}

// stripProvenanceSentences drops whole sentences that carry layer/build
// provenance tokens from the visible supporting copy (the raw body stays in
// the provenance drawer). Splitting on ". " keeps decimal build numbers whole.
func stripProvenanceSentences(s string) string {
	var kept []string
	for _, part := range strings.Split(s, ". ") {
		if isProvenanceDisplayValue(part) || strings.Contains(part, "WoWDBDefs") || strings.Contains(part, "v_field_provenance") {
			continue
		}
		kept = append(kept, part)
	}
	return strings.TrimSpace(strings.Join(kept, ". "))
}

// filterAskMachinePairs moves machine/aggregate primary pairs into the detail
// drawer for the HTML view model ONLY (resp.Fields / API JSON untouched).
// partitionFieldPairs and internalFieldKeys stay untouched.
func filterAskMachinePairs(primary, detail []FieldPair) ([]FieldPair, []FieldPair) {
	if len(primary) == 0 {
		return primary, detail
	}
	var kept, moved []FieldPair
	for _, fp := range primary {
		mv := strings.TrimSpace(fp.Value)
		if isAskMachineFieldKey(fp.Key) || isProvenanceDisplayValue(mv) || mv == "[]" || mv == "{}" {
			moved = append(moved, fp)
			continue
		}
		kept = append(kept, fp)
	}
	if len(moved) == 0 {
		return primary, detail
	}
	return kept, append(append([]FieldPair(nil), detail...), moved...)
}

// areaViewProvenanceNotes collects the layer labels an area view's zone facts
// and dungeon stats carried so the provenance drawer discloses them once.
func areaViewProvenanceNotes(v *askengine.ViewPayload) []string {
	if v == nil || v.Kind != "area" {
		return nil
	}
	var notes []string
	if zf := v.ZoneFacts; zf != nil {
		if zf.LevelLabel != "" || zf.LevelLayer != "" {
			notes = append(notes, fmt.Sprintf("Zone level range: %s · layer %s", zf.LevelLabel, zf.LevelLayer))
		}
		if zf.QuestCountLayer != "" {
			notes = append(notes, "Zone counts layer: "+zf.QuestCountLayer)
		}
	}
	if ds := v.DungeonStats; ds != nil && len(ds.Provenance) > 0 {
		notes = append(notes, "Dungeon stats layers: "+strings.Join(ds.Provenance, ", "))
	}
	return notes
}

func mapViewProvenanceNotes(v *askengine.ViewPayload) []string {
	if v == nil || v.Kind != "map" {
		return nil
	}
	var notes []string
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s != "" {
			notes = append(notes, s)
		}
	}
	if v.Zone != nil {
		uimap := int64(0)
		if v.Zone.UIMapID != nil {
			uimap = *v.Zone.UIMapID
		}
		if uimap > 0 {
			precLabel := "Spawn — client precision"
			if len(v.Layers) > 0 && v.Layers[0].Precision == "approx" {
				precLabel = "Spawn — approximate"
			}
			add("Legend: pin = spawn (" + precLabel + ") · layer detail and pin sources below.")
			if _, hasArt := findSidecarArt(uimap); hasArt {
				add(fmt.Sprintf("Client sidecar map art, UiMap %d (build %s); pin sources: %s.", uimap, clientMapBuild, mapCoordinateSources(v.Layers)))
			} else {
				add(fmt.Sprintf("Map art unavailable for UiMap %d — schematic grid, not client art.", uimap))
			}
		}
	}
	for _, lay := range v.Layers {
		precision := "client precision"
		if lay.Precision == "approx" {
			precision = "approximate"
		}
		add(fmt.Sprintf("%s: %s · %s · %d of %d pins", lay.Label, lay.Provenance, precision, lay.Shown, lay.Total))
	}
	for _, r := range v.Rows {
		x, _ := floatOf(r["x"])
		y, _ := floatOf(r["y"])
		prec := "client precision"
		if strOf(r["precision"]) == "approx" {
			prec = "approximate"
		}
		add(fmt.Sprintf("%s: %.1f, %.1f · %s · source %s", strOf(r["label"]), x, y, prec, strOf(r["source"])))
	}
	if v.Note != "" {
		add(v.Note)
	}
	return notes
}

// viewRowProvenanceNotes collects the distinct per-row provenance labels a
// rows view carried (layer · build), derivation rule codes, and EG
// corroboration so the page discloses them once inside the provenance drawer
// instead of on every row.
func viewRowProvenanceNotes(v *askengine.ViewPayload) []string {
	if v == nil || len(v.Rows) == 0 || v.Kind != "trainers_taught_by" {
		return nil
	}
	var notes []string
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		notes = append(notes, s)
	}
	addSource := func(layer, build string) {
		layer = strings.TrimSpace(layer)
		build = strings.TrimSpace(build)
		switch {
		case layer != "" && build != "":
			add("Row source: " + layer + " · build " + build)
		case layer != "":
			add("Row source: " + layer)
		case build != "":
			add("Row source: build " + build)
		}
	}
	egObserved := false
	for _, r := range v.Rows {
		addSource(strOf(r["source_layer"]), strOf(r["source_build"]))
		addSource(strOf(r["statement_layer"]), strOf(r["statement_build"]))
		for _, m := range viewRowMapSlice(r["sources"]) {
			addSource(strOf(m["layer"]), strOf(m["build"]))
		}
		if deriv := strings.TrimSpace(strOf(r["derivation"])); deriv != "" {
			add("Row derivation: " + deriv)
		}
		if eg, ok := r["eg_observed"].(bool); ok && eg {
			egObserved = true
		}
	}
	if egObserved {
		add("Row corroboration: EG observed")
	}
	return notes
}

func viewRowMapSlice(raw any) []map[string]any {
	switch t := raw.(type) {
	case []map[string]any:
		return t
	case []any:
		out := make([]map[string]any, 0, len(t))
		for _, el := range t {
			if m, ok := el.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	}
	return nil
}

// filterRedundantPrimaryPairs moves raw unit-less / headline-duplicate fields out
// of the visible primary fact rows into detail for intents whose headline or
// typed view already states them cleanly. partitionFieldPairs stays untouched.
func filterRedundantPrimaryPairs(intent string, primary, detail []FieldPair) ([]FieldPair, []FieldPair) {
	if intent != "spell.attr" && intent != "item.class_mask" {
		return primary, detail
	}
	redundant := map[string]bool{
		"name": true, "subtext": true, "cast_time_ms": true,
		"cooldown_ms": true, "duration_ms": true, "gcd_ms": true,
		"range_min_yards": true, "range_max_yards": true,
		"allowable_class": true, "allowed_classes": true,
	}
	seen := make(map[string]bool, len(detail))
	for _, fp := range detail {
		seen[fp.Key] = true
	}
	var newPrimary, moved []FieldPair
	for _, fp := range primary {
		if redundant[fp.Key] {
			if !seen[fp.Key] {
				moved = append(moved, fp)
				seen[fp.Key] = true
			}
			continue
		}
		newPrimary = append(newPrimary, fp)
	}
	return newPrimary, append(append([]FieldPair(nil), detail...), moved...)
}

// tidyNPCDropPrimaryPairs cleans the npc_drops summary chips in the HTML
// view model only (resp.Fields / API JSON untouched): the corpus-wide
// item_source_npcs_held count and a zero both_count move from primary into
// the provenance drawer, where fieldLabelOverrides gives them clean labels.
// A non-zero both_count stays primary. Idempotent: pairs already in detail
// are never duplicated. partitionFieldPairs stays untouched.
func tidyNPCDropPrimaryPairs(mode string, primary, detail []FieldPair) ([]FieldPair, []FieldPair) {
	if mode != "npc_drops" {
		return primary, detail
	}
	seen := make(map[string]bool, len(detail))
	for _, fp := range detail {
		seen[fp.Key] = true
	}
	newPrimary := make([]FieldPair, 0, len(primary))
	var moved []FieldPair
	for _, fp := range primary {
		switch fp.Key {
		case "item_source_npcs_held":
			if !seen[fp.Key] {
				moved = append(moved, fp)
				seen[fp.Key] = true
			}
			continue
		case "both_count":
			v := strings.TrimSpace(fp.Value)
			isZero := v == "0"
			if !isZero {
				if n, err := strconv.ParseFloat(v, 64); err == nil && n == 0 {
					isZero = true
				}
			}
			if isZero {
				if !seen[fp.Key] {
					moved = append(moved, fp)
					seen[fp.Key] = true
				}
				continue
			}
		}
		newPrimary = append(newPrimary, fp)
	}
	if len(moved) == 0 {
		return primary, detail
	}
	return newPrimary, append(append([]FieldPair(nil), detail...), moved...)
}

// cleanDisplayBody strips machine equations, v_field_provenance DB view names,
// raw reason codes and near-duplicate text from the visible supporting sentence.
// It never mutates vm.Body (API JSON stays byte-identical).
func cleanDisplayBody(vm AskViewModel) string {
	b := strings.TrimSpace(vm.Body)
	if b == "" {
		return ""
	}
	if vm.Resp.View != nil && bespokeViewMode(vm.Resp.View.Mode) {
		return ""
	}
	if redundantBodyWithView(vm) {
		return ""
	}
	if vm.Resp.Intent == "spell.attr" && strings.Contains(vm.Main, "Cast time:") {
		return ""
	}
	b = reMoneyEqParen.ReplaceAllString(b, "")
	b = reProvParen.ReplaceAllString(b, "")
	b = reReasonParen.ReplaceAllString(b, "")
	b = reLearnableSourceParen.ReplaceAllString(b, "")
	b = stripLayerParens(b)
	b = stripMachineSentences(b)
	b = reUiMapToken.ReplaceAllString(b, "")
	b = stripProvenanceSentences(b)
	// Strip any remaining clause mentioning the DB view or machine money equation.
	if strings.Contains(b, "v_field_provenance") || strings.Contains(b, "money =") || strings.Contains(b, "money=") {
		var kept []string
		for _, s := range strings.Split(b, ". ") {
			if strings.Contains(s, "v_field_provenance") || strings.Contains(s, "money =") || strings.Contains(s, "money=") {
				continue
			}
			kept = append(kept, s)
		}
		b = strings.Join(kept, ". ")
	}
	b = strings.TrimSpace(b)
	b = strings.TrimLeft(b, ",; ")
	if b != "" && !strings.HasSuffix(b, ".") && !strings.HasSuffix(b, "!") && !strings.HasSuffix(b, "?") {
		b += "."
	}
	if b == "" || b == "." {
		return ""
	}
	nb := normDupText(b)
	nm := normDupText(vm.Main)
	if nb == nm || (len(nb) < 120 && strings.Contains(nm, nb)) {
		return ""
	}
	return b
}

func normDupText(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// convertedPresentation reports whether this VM renders through typed templates
// / clean human fact rows rather than raw ViewHTML injection.
func convertedPresentation(vm AskViewModel) bool {
	if vm.Resp.View != nil {
		if bespokeViewMode(vm.Resp.View.Mode) {
			return true
		}
		if vm.Resp.View.Kind == "dungeon_level" && vm.Resp.View.Mode == "" {
			return true
		}
		if vm.Resp.View.Kind == "reputation" || vm.Resp.View.Kind == "area" ||
			vm.Resp.View.Kind == "item_sources" || vm.Resp.View.Kind == "vendors_sold_by" ||
			vm.Resp.View.Kind == "trainers_taught_by" || vm.Resp.View.Kind == "dungeon_bosses" ||
			vm.Resp.View.Kind == "dungeon_entrance" || vm.Resp.View.Kind == "dungeon_overview" ||
			vm.Resp.View.Kind == "map" {
			return true
		}
	}
	switch vm.Resp.Intent {
	case "spell.attr", "item.class_mask", "quest.prereq", "zone.npcs", "dungeon.level", "reputation", "area",
		"item_sources", "vendors_sold_by", "trainers_taught_by",
		"dungeon.bosses", "dungeon.entrance", "dungeon.overview", "map_locate":
		return true
	}
	return false
}

// rawViewAllowed gates the legacy @templ.Raw fallback in AskResult so converted
// modes NEVER bypass typed templates even if ViewHTML is populated.
func rawViewAllowed(vm AskViewModel) bool {
	return vm.ViewHTML != "" && !convertedPresentation(vm)
}

type viewLinkItem struct {
	Href        string
	Spec        string
	Name        string
	CountSuffix string
	MetaText    string
	IconID      int64
}

type rewardMoneyRow struct {
	Text string
	Kind string
}

type rewardRepRow struct {
	Prefix string
	Href   string
	Name   string
}

func iconSrcForID(iconID int64) string {
	if iconID <= 0 {
		return ""
	}
	return fmt.Sprintf("/icons/%d.png", iconID)
}

func linkItemFromRow(r map[string]any, idKey, nameKey string) viewLinkItem {
	id, _ := intOf(r[idKey])
	href := strOf(r["href"])
	if href == "" && id > 0 {
		switch idKey {
		case "item_id":
			href = fmt.Sprintf("/items/%d", id)
		case "quest_id":
			href = fmt.Sprintf("/quests/%d", id)
		case "id":
			href = fmt.Sprintf("/npcs/%d", id)
		}
	}
	name := strOf(r[nameKey])
	if name == "" {
		if id > 0 {
			name = fmt.Sprintf("Record %d", id)
		} else {
			name = "Unnamed"
		}
	}
	suffix := ""
	if cnt, ok := intOf(r["count"]); ok && cnt > 1 {
		suffix = fmt.Sprintf("× %d", cnt)
	}
	iconID, _ := intOf(r["icon_id"])
	return viewLinkItem{
		Href:        href,
		Spec:        tooltipSpecFromHref(href),
		Name:        name,
		CountSuffix: suffix,
		IconID:      iconID,
	}
}

type rewardViewData struct {
	Fixed  []viewLinkItem
	Choice []viewLinkItem
	Money  []rewardMoneyRow
	Reps   []rewardRepRow
}

func questRewardsData(v *askengine.ViewPayload) rewardViewData {
	fixed, choice, money, reps := questRewardsBuckets(v)
	return rewardViewData{Fixed: fixed, Choice: choice, Money: money, Reps: reps}
}

func questRewardsBuckets(v *askengine.ViewPayload) (fixed, choice []viewLinkItem, money []rewardMoneyRow, reps []rewardRepRow) {
	if v == nil {
		return nil, nil, nil, nil
	}
	for _, r := range v.Rows {
		switch strOf(r["row_type"]) {
		case "item":
			it := linkItemFromRow(r, "item_id", "name")
			if strOf(r["group"]) == "choice" {
				choice = append(choice, it)
			} else {
				fixed = append(fixed, it)
			}
		case "money":
			if mt := strOf(r["money_text"]); mt != "" {
				money = append(money, rewardMoneyRow{Text: mt, Kind: strOf(r["money_kind"])})
			}
		case "reputation":
			fid, _ := intOf(r["faction_id"])
			fname := strOf(r["faction_name"])
			if fname == "" {
				fname = fmt.Sprintf("Faction %d", fid)
			}
			href := strOf(r["href"])
			if href == "" && fid > 0 {
				href = fmt.Sprintf("/factions/%d", fid)
			}
			reps = append(reps, rewardRepRow{Prefix: strOf(r["prefix"]), Href: href, Name: fname})
		}
	}
	return
}

func viewProvenanceText(prov []string) string {
	if len(prov) == 0 {
		return "recorded data"
	}
	return strings.Join(prov, ", ")
}

type questMoneyViewData struct {
	Money []rewardMoneyRow
	All   []viewLinkItem
	First []viewLinkItem
	Rest  []viewLinkItem
}

func questMoneyData(v *askengine.ViewPayload) questMoneyViewData {
	money, all, first, rest := questMoneyParts(v)
	return questMoneyViewData{Money: money, All: all, First: first, Rest: rest}
}

func questMoneyParts(v *askengine.ViewPayload) (money []rewardMoneyRow, quests []viewLinkItem, first []viewLinkItem, rest []viewLinkItem) {
	if v == nil {
		return nil, nil, nil, nil
	}
	seenMoney := map[string]bool{}
	for _, r := range v.Rows {
		switch strOf(r["row_type"]) {
		case "money":
			if mt := strOf(r["money_text"]); mt != "" {
				mk := strOf(r["money_kind"])
				seenMoney[mt+"\x00"+mk] = true
				money = append(money, rewardMoneyRow{Text: mt, Kind: mk})
			}
		case "quest":
			quests = append(quests, linkItemFromRow(r, "quest_id", "title"))
			if mt := strOf(r["money_text"]); mt != "" {
				mk := strOf(r["money_kind"])
				if mk == "" {
					if strings.Contains(strings.ToLower(mt), "cost") {
						mk = "cost"
					} else {
						mk = "reward"
					}
				}
				key := mt + "\x00" + mk
				if !seenMoney[key] {
					seenMoney[key] = true
					money = append(money, rewardMoneyRow{Text: mt, Kind: mk})
				}
			}
		}
	}
	if len(quests) <= 8 {
		return money, quests, quests, nil
	}
	return money, quests, quests[:8], quests[8:]
}

type zoneLevelData struct {
	Line   string
	Method string
	OK     bool
}

func zoneLevelInfo(v *askengine.ViewPayload) zoneLevelData {
	line, method, ok := zoneLevelParts(v)
	return zoneLevelData{Line: line, Method: method, OK: ok}
}

func zoneLevelParts(v *askengine.ViewPayload) (line string, method string, ok bool) {
	if v == nil || len(v.Rows) == 0 {
		return "", "", false
	}
	r := v.Rows[0]
	mn, ok1 := intOf(r["min_level"])
	mx, ok2 := intOf(r["max_level"])
	if ok1 && ok2 {
		line = fmt.Sprintf("Levels %d–%d", mn, mx)
		ok = true
	}
	method = strOf(r["method_label"])
	return line, method, ok
}

type npcQuestGroupsData struct {
	Given         []viewLinkItem
	TurnIn        []viewLinkItem
	GivenTotal    int
	TurnInTotal   int
	GivenEmptyMsg string
}

func npcQuestLevelText(r map[string]any) string {
	if lv, ok := intOf(r["level"]); ok {
		return fmt.Sprintf("Level %d", lv)
	}
	return "Level not recorded"
}

func npcQuestGroups(v *askengine.ViewPayload) npcQuestGroupsData {
	var d npcQuestGroupsData
	d.GivenEmptyMsg = "No quests given recorded for this NPC."
	if v == nil {
		return d
	}
	var givenRaw, finRaw []map[string]any
	for _, r := range v.Rows {
		switch strOf(r["row_type"]) {
		case "given":
			givenRaw = append(givenRaw, r)
		case "finished":
			finRaw = append(finRaw, r)
		}
	}
	d.GivenTotal, d.TurnInTotal = len(givenRaw), len(finRaw)
	if len(givenRaw) > 0 {
		if n, ok := intOf(givenRaw[0]["given_total"]); ok {
			d.GivenTotal = int(n)
		}
	}
	if len(finRaw) > 0 {
		if n, ok := intOf(finRaw[0]["finished_total"]); ok {
			d.TurnInTotal = int(n)
		}
	}
	for _, r := range givenRaw {
		it := linkItemFromRow(r, "quest_id", "title")
		it.MetaText = npcQuestLevelText(r)
		d.Given = append(d.Given, it)
	}
	for _, r := range finRaw {
		it := linkItemFromRow(r, "quest_id", "title")
		it.MetaText = npcQuestLevelText(r)
		d.TurnIn = append(d.TurnIn, it)
	}
	return d
}

func prereqLinkItems(v *askengine.ViewPayload) []viewLinkItem {
	if v == nil {
		return nil
	}
	var out []viewLinkItem
	seen := map[int64]bool{}
	for _, r := range v.Rows {
		id, _ := intOf(r["id"])
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		it := linkItemFromRow(r, "id", "name")
		if it.Href == "" {
			it.Href = fmt.Sprintf("/quests/%d", id)
		}
		it.Spec = tooltipSpecFromHref(it.Href)
		if it.Name == "" {
			it.Name = fmt.Sprintf("#%d", id)
		}
		bc, _ := r["breadcrumb"].(bool)
		md := strOf(r["mode"])
		var bits []string
		if bc {
			bits = append(bits, "lead-in (breadcrumb)")
		}
		if md == "all" {
			bits = append(bits, "all required")
		} else if md == "any" && !bc {
			bits = append(bits, "any of these")
		} else if md != "" && md != "all" && md != "any" {
			bits = append(bits, "mode "+cleanHumanLabel(md))
		}
		it.MetaText = strings.Join(bits, " · ")
		out = append(out, it)
	}
	return out
}

func zoneNPCItems(v *askengine.ViewPayload) []viewLinkItem {
	if v == nil {
		return nil
	}
	var out []viewLinkItem
	for _, r := range v.Rows {
		id, _ := intOf(r["id"])
		if id <= 0 {
			continue
		}
		it := linkItemFromRow(r, "id", "name")
		if it.Href == "" {
			it.Href = fmt.Sprintf("/npcs/%d", id)
		}
		it.Spec = tooltipSpecFromHref(it.Href)
		lv := strOf(r["level"])
		if lv != "" && lv != "not recorded" {
			it.MetaText = "Level " + lv
		} else {
			it.MetaText = "Level not recorded"
		}
		out = append(out, it)
	}
	return out
}

func candidateSubtextText(c askengine.Candidate) string {
	s := strings.TrimSpace(c.Subtext)
	if s != "" {
		return s
	}
	return ""
}

func candidateStatText(c askengine.Candidate) string {
	if pc := strings.TrimSpace(c.PowerCost); pc != "" {
		return pc
	}
	if c.ItemLevel != nil {
		if c.Kind == "item" {
			return fmt.Sprintf("Item level %d", *c.ItemLevel)
		}
		return fmt.Sprintf("Level %d", *c.ItemLevel)
	}
	return ""
}

func entityMetaLine(e *askengine.Entity) string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf("%s #%s", e.Kind, strconv.FormatInt(e.ID, 10))
}

func idString(id int64) string { return strconv.FormatInt(id, 10) }
