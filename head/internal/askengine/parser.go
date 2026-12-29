package askengine

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	itemIDRe  = regexp.MustCompile(`(?i)\bitem\s*#?(\d+)\b`)
	spellIDRe = regexp.MustCompile(`(?i)\bspell\s*#?(\d+)\b`)
	questIDRe = regexp.MustCompile(`(?i)\bquest\s*#?(\d+)\b`)
	npcIDRe   = regexp.MustCompile(`(?i)\bnpc\s*#?(\d+)\b`)
	objIDRe   = regexp.MustCompile(`(?i)\bobject\s*#?(\d+)\b`)
	bareIDRe  = regexp.MustCompile(`(?i)^(?:item\s+|spell\s+|quest\s+|npc\s+|object\s+)?#?(\d+)$`)

	deprecatedRe            = regexp.MustCompile(`(?i)\bdeprecated\b`)
	parenQualRe             = regexp.MustCompile(`\s*\([^()]*\)\s*$`)
	spellRankRe             = regexp.MustCompile(`(?i)^(.+?)\s+(?:rank\s+|r)(\d+)$`)
	bareRankRe              = regexp.MustCompile(`(?i)^\s*rank\s+(\d+)\s*$`)
	rankUnsupportedFilterRe = regexp.MustCompile(`(?i)\b(?:swords?|axes|axe|maces?|daggers?|bows?|staves|staff|guns?|polearms?|fists?|wands?|crossbows?|thrown|two[-\s]hand(?:ed)?|one[-\s]hand(?:ed)?)\b`)
	correctionRe            = regexp.MustCompile(`(?i)\b(?:actually|instead|wait|sorry|correction)\b`)
	correctionLead          = regexp.MustCompile(`(?i)^(?:actually|instead|wait|sorry|correction)[,:\s]+`)
	fragStripRe             = regexp.MustCompile(`(?i)^(?:the|its|their|his|her|that|this|for|of|about|is|are|was|were)\s+`)

	howMuchCostRe = regexp.MustCompile(`(?i)^how\s+much\s+(?:mana|rage|energy|focus|power)\s+(?:does|do)\s+`)
	trailingDoRe  = regexp.MustCompile(`(?i)\s+(?:do|does|doing|please)$`)
	leadingTypeRe = regexp.MustCompile(`(?i)^(?:the|item|items|spell|spells|quest|quests|npc|npcs|object|objects)\s+`)

	itemFieldTailRe = regexp.MustCompile(
		`(?i)^(?P<name>.+?)\s+(?P<field>` +
			`item\s+level|ilvl|itemlevel|required\s+level|req(?:uired)?\s+level|` +
			`quality(?:\s+id)?|inventory\s+type|class(?:\s+id)?|subclass(?:\s+id)?|` +
			`material|icon(?:\s+id)?|description|details|flavor|name|stats?|type` +
			`)$`,
	)
	spellFieldTailRe = regexp.MustCompile(
		`(?i)^(?P<name>.+?)\s+(?P<field>` +
			`description|details|effects?|aura(?:\s+description)?|subtext|name|` +
			`(?:mana|rage|energy|focus|power)?\s*cost` +
			`)$`,
	)
	fieldOnlyRe = regexp.MustCompile(
		`(?i)^(?:item\s+level|ilvl|itemlevel|required\s+level|req(?:uired)?\s+level|` +
			`quality(?:\s+id)?|inventory\s+type|class(?:\s+id)?|subclass(?:\s+id)?|` +
			`material|icon(?:\s+id)?|description|details|flavor|name|stats?|type|` +
			`subtext|effects?|aura(?:\s+description)?|` +
			`(?:mana|rage|energy|focus|power)?\s*cost|` +
			`level|zone(?:\s+name)?|title|givers?|finishers?|money|rewards?|subname|objectives?)$`,
	)

	// Intent patterns
	diffPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^diff\s+(.+)$`),
		regexp.MustCompile(`(?i)^what(?:'s|\s+is)\s+new\s+in\s+(.+)$`),
		regexp.MustCompile(`(?i)^what\s+changed\s+(?:in|for|between)\s+(.+)$`),
		regexp.MustCompile(`(?i)\bdiff\b.*\bvs\b`),
	}
	routePatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^(?:flight\s+path|flight|fly|route|how\s+do\s+i\s+(?:get|fly)|how\s+to\s+fly|how\s+much\s+is\s+(?:the\s+)?flight)\s+from\s+(.+?)\s+to\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^(?:flight\s+path|flight|fly|route|how\s+do\s+i\s+(?:get|fly))\s+from\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^(?:flight\s+path|flight|fly)\s+to\s+(.+?)\s*[?.!]*$`),
	}
	chainPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^what(?:'s|\s+is)?\s+(?:next|after)\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^what\s+(?:comes\s+)?(?:before|after)\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^what\s+chain\s+leads\s+to\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^(?:prereq(?:uisite)?s?|previous\s+quest)\s+(?:for|of)\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^(?:quest\s+)?chain\s+(?:for|of)\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^(.+?)\s+(?:quest\s+)?chain\s*[?.!]*$`),
	}
	// Crafting-recipe phrasings (routed to item.sources with crafted_by data).
	// Anchored to explicit crafting wording with zero collisions against the
	// frozen eval CSV set; never shadows drop/vendor/spell intents.
	itemCraftPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^how\s+do\s+i\s+craft\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^how\s+can\s+i\s+(?:make|craft)\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^how\s+(?:do\s+i|to)\s+make\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^what\s+recipe\s+(?:makes?|crafts?|for)\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^what\s+is\s+the\s+recipe\s+for\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^recipe\s+(?:for|of)\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^what\s+makes\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^what\s+(?:is|are)\s+(?:the\s+)?reagents\s+(?:for|needed\s+for|to\s+make|to\s+craft)\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^what\s+reagents\s+do\s+i\s+need\s+(?:for|to\s+make|to\s+craft)\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^reagents\s+(?:for|of)\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^what\s+(?:is|are)\s+(.+?)\s+crafted\s+(?:by|from)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^(.+?)\s+reagents\s*[?.!]*$`),
	}
	itemSourcesPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^where\s+(?:does|do)\s+(.+?)\s+drop\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^who\s+drops?\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^what\s+drops\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^what\s+drops?\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^drop\s+sources?\s+(?:for|of)\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^where\s+to\s+get\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^where\s+can\s+i\s+get\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^sources?\s+for\s+(.+?)\s*[?.!]*$`),
	}
	locatePatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^what\s+do\s+i\s+(?:kill|need|collect|do)\s+for\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^where\s+(?:is|are)\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^locate\s+(.+?)\s*[?.!]*$`),
	}
	rarePatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^(?:rare\s+(?:mobs?|npcs?|spawns?|elites?)|rares?)\s+in\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^(?:rare\s+(?:mobs?|npcs?|spawns?|elites?)|rares?)\s*[?.!]*$`),
	}
	dungeonLevelPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^what\s+level\s+(?:should\s+i\s+be\s+for|is|for)\s+(?:the\s+)?(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^(?:level\s+range|recommended\s+level)\s+(?:for|of)\s+(?:the\s+)?(.+?)\s*[?.!]*$`),
	}
	// Explicit-cue-only dungeon topics (D3 ruling): bare names never match these.
	dungeonBossesPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^bosses\s+in\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^(?:who\s+are\s+the\s+bosses\s+in|what\s+bosses\s+are\s+in|what\s+are\s+the\s+bosses\s+in)\s+(.+?)\s*[?.!]*$`),
	}
	dungeonEntrancePatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^entrance\s+to\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^where\s+(?:is|are)\s+(?:the\s+)?entrance\s+to\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^what(?:'s|\s+is)\s+the\s+entrance\s+to\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^how\s+do\s+i\s+(?:find|get\s+to)\s+the\s+entrance\s+to\s+(.+?)\s*[?.!]*$`),
	}
	dungeonOverviewPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^dungeon\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^tell\s+me\s+about\s+(?:the\s+)?dungeon\s+(.+?)\s*[?.!]*$`),
	}
	itemSetPatterns = []*regexp.Regexp{
		// "what is in set 201 and what are the bonuses?" — a combined set+bonus
		// question anchors on the numeric set id and ignores the bonus clause.
		regexp.MustCompile(`(?i)^what(?:'s|\s+is)\s+in\s+(?:the\s+)?(?:item\s+)?set\s+(\d+)\b.*$`),
		regexp.MustCompile(`(?i)^what(?:'s|\s+is)\s+in\s+(?:the\s+)?(?:item\s+)?(.+?)\s+set\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^what(?:'s|\s+is)\s+in\s+(?:item\s+)?set\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^what\s+are\s+the\s+bonuses\s+for\s+(?:item\s+)?set\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^(?:item\s+)?set\s+(.+?)(?:\s+bonuses?)?\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^(.+?)\s+set\s+bonuses?\s*[?.!]*$`),
	}
	vendorSoldByPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^who\s+sells\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^where\s+(?:can\s+i|do\s+i|to)\s+buy\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^vendors?\s+(?:selling|for)\s+(.+?)\s*[?.!]*$`),
	}
	trainerTaughtByPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^who\s+teaches\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^where\s+(?:can\s+i|do\s+i|to)\s+(?:learn|train)\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^trainers?\s+(?:teaching|for)\s+(.+?)\s*[?.!]*$`),
	}
	reputationPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^(?:reputation|rep)\s+(?:with|for)\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^(.+?)\s+(?:reputation|rep)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^faction\s+#?(\d+)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^what\s+rewards\s+does\s+(.+?)\s+give\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^(?:reputation|rep|which\s+faction(?:\s+and\s+what\s+rewards)?)\s*[?.!]*$`),
	}
	areaPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^(?:what\s+)?(?:quests?\s+(?:are|start)\s+in|which\s+quests?\s+(?:start\s+)?in|how\s+many\s+quests?\s+(?:are\s+)?in)\s+(.+?)(?:\s+at\s+levels?\s+(\d+)\s*[-–]\s*(\d+)|\s+at\s+level\s+(\d+))?\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^what\s+(?:can\s+i\s+do|is\s+here)\s+at\s+(?:level\s+)?(\d+)(?:\s*[-–]\s*(\d+))?\s+in\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^what(?:'s|\s+is)\s+in\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^(?:level\s+(\d+)\s*[-–]\s*(\d+)\s+)?quests?\s+in\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^(?:level\s+(\d+)\s+)?quests?\s+in\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^quests?\s+for\s+(.+?)\s*[?.!]*$`),
	}

	rankLevelRe = regexp.MustCompile(`(?i)\b(?:level|lvl)\s+(\d+)\b`)
	worldGiveRe = regexp.MustCompile(`(?i)\bwho\s+(?:gives|starts|finishes|turns?\s+in)\s+quest\b`)
)

type fieldSpec struct {
	name string
	re   *regexp.Regexp
}

var itemFieldSpecs = []fieldSpec{
	{"name", regexp.MustCompile(`(?i)\bname\b`)},
	{"item_level", regexp.MustCompile(`(?i)\bitem\s+level\b|\bilvl\b|\bitemlevel\b`)},
	{"required_level", regexp.MustCompile(`(?i)\brequired\s+level\b|\breq(?:uired)?\s+level\b`)},
	{"quality_id", regexp.MustCompile(`(?i)\bquality(?:\s+id)?\b`)},
	{"inventory_type", regexp.MustCompile(`(?i)\binventory\s+type\b|\btype\b`)},
	{"class_id", regexp.MustCompile(`(?i)\bclass\b`)},
	{"subclass_id", regexp.MustCompile(`(?i)\bsubclass\b`)},
	{"material", regexp.MustCompile(`(?i)\bmaterial\b`)},
	{"icon_id", regexp.MustCompile(`(?i)\bicon\b`)},
	{"description", regexp.MustCompile(`(?i)\bdescription\b|\bdetails\b|\bflavor\b`)},
}

var spellFieldSpecs = []fieldSpec{
	{"name", regexp.MustCompile(`(?i)\bname\b`)},
	{"subtext", regexp.MustCompile(`(?i)\bsubtext\b|\bsub-?text\b`)},
	{"description", regexp.MustCompile(`(?i)\bdescription\b|\bdetails\b|\beffects?\b`)},
	{"aura_description", regexp.MustCompile(`(?i)\baura(?:\s+description)?\b`)},
	{"power_cost", regexp.MustCompile(`(?i)\b(?:mana|rage|energy|focus|power)?\s*cost\b|\bhow\s+much\s+(?:mana|rage|energy|focus|power)\b`)},
}

var questFieldSpecs = []fieldSpec{
	{"title", regexp.MustCompile(`(?i)\btitle\b|\bname\b`)},
	{"level", regexp.MustCompile(`(?i)\blevel\b`)},
	{"min_level", regexp.MustCompile(`(?i)\bmin(?:imum)?\s+level\b|\brequired\s+level\b`)},
	{"zone_name", regexp.MustCompile(`(?i)\bzone(?:\s+name)?\b|\bwhere\b`)},
	{"description", regexp.MustCompile(`(?i)\bdescription\b|\bdetails\b`)},
	{"objective_text", regexp.MustCompile(`(?i)\bobjectives?\b`)},
	{"givers", regexp.MustCompile(`(?i)\bgivers?\b|\bwho\s+gives\b`)},
	{"finishers", regexp.MustCompile(`(?i)\bfinishers?\b|\bwho\s+finishes\b`)},
}

var npcFieldSpecs = []fieldSpec{
	{"name", regexp.MustCompile(`(?i)\bname\b`)},
	{"level", regexp.MustCompile(`(?i)\blevel\b`)},
	{"zone_name", regexp.MustCompile(`(?i)\bzone(?:\s+name)?\b|\bwhere\b`)},
	{"subname", regexp.MustCompile(`(?i)\bsubname\b|\btitle\b`)},
}

var objectFieldSpecs = []fieldSpec{
	{"name", regexp.MustCompile(`(?i)\bname\b`)},
	{"zone_name", regexp.MustCompile(`(?i)\bzone(?:\s+name)?\b|\bwhere\b`)},
	{"type", regexp.MustCompile(`(?i)\btype\b`)},
}

var (
	defaultItemFields       = []string{"name", "item_level", "quality_id", "required_level"}
	defaultSpellAboutFields = []string{"name", "subtext", "description", "aura_description"}
	defaultSpellDoFields    = []string{"description", "aura_description"}
	defaultCompareFields    = []string{"name", "item_level", "quality_id", "required_level", "inventory_type"}
	defaultSpellCompare     = []string{"name", "subtext", "description", "aura_description"}
	defaultQuestFields      = []string{"title", "level", "zone_name", "givers", "objective_text"}
	defaultNPCFields        = []string{"name", "level", "zone_name", "subname"}
	defaultObjectFields     = []string{"name", "zone_id", "zone_name", "type"}
)

var followupCues = []string{
	"what about ",
	"how about ",
	"and ",
	"also ",
	"what is ",
	"what's ",
}

func isDeprecatedName(name string) bool {
	return name != "" && deprecatedRe.MatchString(name)
}

func bareID(text string) (int64, bool) {
	clean := strings.TrimRight(strings.TrimSpace(text), ".?")
	m := bareIDRe.FindStringSubmatch(clean)
	if m == nil {
		return 0, false
	}
	v, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func extractIDs(query, kind string) []int64 {
	var re *regexp.Regexp
	switch kind {
	case "item":
		re = itemIDRe
	case "spell":
		re = spellIDRe
	case "quest":
		re = questIDRe
	case "npc":
		re = npcIDRe
	case "object":
		re = objIDRe
	default:
		return nil
	}
	matches := re.FindAllStringSubmatch(query, -1)
	out := make([]int64, 0, len(matches))
	for _, m := range matches {
		if v, err := strconv.ParseInt(m[1], 10, 64); err == nil {
			out = append(out, v)
		}
	}
	return out
}

func nameFragment(query string) string {
	text := strings.TrimRight(strings.TrimSpace(query), "?.")
	lowered := strings.ToLower(text)
	prefixes := []string{
		"what does ",
		"what is ",
		"what's ",
		"what are ",
		"what zone is ",
		"what level is ",
		"tell me about ",
		"tell me about the ",
		"show me ",
		"details on ",
		"details about ",
		"info on ",
		"info about ",
		"about ",
	}
	strippedPrefix := false
	for _, p := range prefixes {
		if strings.HasPrefix(lowered, p) {
			text = text[len(p):]
			strippedPrefix = p == "tell me about " || p == "tell me about the " || p == "about " ||
				p == "show me " || p == "details on " || p == "details about " || p == "info on " || p == "info about "
			break
		}
	}
	if hm := howMuchCostRe.ReplaceAllString(text, ""); hm != text {
		text = regexp.MustCompile(`(?i)\s+cost$`).ReplaceAllString(hm, "")
	}
	text = trailingDoRe.ReplaceAllString(text, "")
	text = regexp.MustCompile(`(?i)\s+in$`).ReplaceAllString(text, "")
	if !strippedPrefix {
		if idx := strings.LastIndex(text, " of "); idx >= 0 {
			text = text[idx+4:]
		}
	}
	if idx := strings.LastIndex(text, " about "); idx >= 0 {
		text = text[idx+7:]
	}
	strippedType := regexp.MustCompile(`(?i)^(?:item|items|spell|spells|quest|quests|npc|npcs|object|objects)\s+`).ReplaceAllString(text, "")
	if strippedType != text {
		text = strippedType
	} else {
		text = regexp.MustCompile(`(?i)^the\s+`).ReplaceAllString(text, "")
	}
	return strings.Trim(text, " ?.\"")
}

func splitLeadingField(fragment, kind string) (string, bool) {
	var m []string
	if kind == "item" {
		m = itemFieldTailRe.FindStringSubmatch(strings.TrimSpace(fragment))
	} else if kind == "spell" {
		m = spellFieldTailRe.FindStringSubmatch(strings.TrimSpace(fragment))
	}
	if m == nil {
		return "", false
	}
	return strings.TrimSpace(m[1]), true
}

func parseSpellRank(fragment string) (string, int, bool) {
	m := spellRankRe.FindStringSubmatch(strings.TrimSpace(fragment))
	if m == nil {
		return "", 0, false
	}
	rank, err := strconv.Atoi(m[2])
	if err != nil {
		return "", 0, false
	}
	return strings.TrimSpace(m[1]), rank, true
}

func selectFields(query, kind string) []string {
	var specs []fieldSpec
	switch kind {
	case "item":
		specs = itemFieldSpecs
	case "spell":
		specs = spellFieldSpecs
	case "quest":
		specs = questFieldSpecs
	case "npc":
		specs = npcFieldSpecs
	case "object":
		specs = objectFieldSpecs
	}
	var matched []string
	for _, sp := range specs {
		if sp.re.MatchString(query) {
			matched = append(matched, sp.name)
		}
	}
	if len(matched) > 0 {
		if kind == "quest" {
			hasTitle := false
			for _, m := range matched {
				if m == "title" {
					hasTitle = true
					break
				}
			}
			if !hasTitle && worldGiveRe.MatchString(query) {
				matched = append([]string{"title"}, matched...)
			}
		}
		return matched
	}
	switch kind {
	case "item":
		return defaultItemFields
	case "spell":
		lowered := strings.ToLower(query)
		if strings.Contains(lowered, "what does") || strings.Contains(lowered, "do?") || strings.HasSuffix(strings.TrimSpace(lowered), " do") {
			return defaultSpellDoFields
		}
		return defaultSpellAboutFields
	case "quest":
		return defaultQuestFields
	case "npc":
		return defaultNPCFields
	case "object":
		return defaultObjectFields
	default:
		return []string{"name"}
	}
}

func worldCues(text string) []string {
	lowered := strings.ToLower(text)
	var cues []string
	if regexp.MustCompile(`\bquests?\b`).MatchString(lowered) || worldGiveRe.MatchString(lowered) {
		cues = append(cues, "quest")
	}
	if regexp.MustCompile(`\bnpcs?\b`).MatchString(lowered) {
		cues = append(cues, "npc")
	}
	if regexp.MustCompile(`\bobjects?\b`).MatchString(lowered) {
		cues = append(cues, "object")
	}
	return cues
}

func isCompareQuery(text string) bool {
	lowered := strings.ToLower(text)
	return strings.HasPrefix(lowered, "compare ") ||
		strings.Contains(lowered, " compare ") ||
		strings.Contains(lowered, " versus ") ||
		strings.Contains(lowered, " vs ")
}

func splitCompare(query string) (string, string, bool) {
	clean := strings.TrimSpace(strings.TrimRight(query, "?."))
	if strings.HasPrefix(strings.ToLower(clean), "compare ") {
		clean = strings.TrimSpace(clean[8:])
	}
	for _, sep := range []string{" and ", " versus ", " vs. ", " vs "} {
		if idx := strings.Index(strings.ToLower(clean), sep); idx >= 0 {
			left := strings.TrimSpace(clean[:idx])
			right := strings.TrimSpace(clean[idx+len(sep):])
			return left, right, true
		}
	}
	return "", "", false
}

func isRankQuery(text string) bool {
	lowered := strings.ToLower(strings.TrimSpace(text))
	return strings.HasPrefix(lowered, "best ") ||
		strings.HasPrefix(lowered, "highest ") ||
		strings.HasPrefix(lowered, "top ")
}

func parseRankRequest(text string) RankRequest {
	lowered := strings.ToLower(text)
	req := RankRequest{RawQuery: text, Limit: 5}
	if strings.Contains(lowered, "spell") {
		req.Unsupported = "rank_spells_not_supported"
		return req
	}
	if strings.Contains(lowered, "dps") || strings.Contains(lowered, "armor") && !strings.Contains(lowered, "chest") && !strings.Contains(lowered, "plate") {
		if strings.Contains(lowered, "dps") {
			req.Unsupported = "rank_metric_not_available"
			return req
		}
	}
	if m := rankLevelRe.FindStringSubmatch(lowered); m != nil {
		if lv, err := strconv.Atoi(m[1]); err == nil {
			req.MaxReqLevel = &lv
		}
	}
	// Weapon/armor class filters. "weapons" is ClassID 2; "armor" is ClassID 4
	// with no subclass (the caller may narrow further with plate/mail/leather/cloth).
	if req.ClassID == nil && strings.Contains(lowered, "weapon") {
		c := 2
		req.ClassID = &c
	}
	if req.ClassID == nil && strings.Contains(lowered, "armor") {
		c := 4
		req.ClassID = &c
	}
	// Armor subclass & slot mapping
	if strings.Contains(lowered, "plate") {
		c, sc := 4, 4
		req.ClassID = &c
		req.SubclassID = &sc
	} else if strings.Contains(lowered, "mail") {
		c, sc := 4, 3
		req.ClassID = &c
		req.SubclassID = &sc
	} else if strings.Contains(lowered, "leather") {
		c, sc := 4, 2
		req.ClassID = &c
		req.SubclassID = &sc
	} else if strings.Contains(lowered, "cloth") {
		c, sc := 4, 1
		req.ClassID = &c
		req.SubclassID = &sc
	}
	if strings.Contains(lowered, "chest") {
		inv := 5
		req.InventoryType = &inv
	} else if strings.Contains(lowered, "helm") || strings.Contains(lowered, "head") {
		inv := 1
		req.InventoryType = &inv
	} else if strings.Contains(lowered, "ring") {
		inv := 11
		req.InventoryType = &inv
	} else if strings.Contains(lowered, "trinket") {
		inv := 12
		req.InventoryType = &inv
	} else if strings.Contains(lowered, "cloak") {
		inv := 16
		req.InventoryType = &inv
	} else if strings.Contains(lowered, "offhand") || strings.Contains(lowered, "shield") {
		inv := 14
		req.InventoryType = &inv
	}
	// Weapon-type filters (swords, axes, daggers, bows, ...) are not part of
	// the rank query vocabulary: clarify with a named reason instead of
	// silently falling back to a class filter.
	if rankUnsupportedFilterRe.MatchString(lowered) {
		req.Unsupported = "rank_filter_not_supported"
	}
	if strings.Contains(lowered, "fire resistance") || strings.Contains(lowered, "healing power") {
		req.Unsupported = "rank_filter_not_supported"
	}
	return req
}

func cleanFollowupFragment(fragment string) string {
	text := strings.Trim(fragment, " ?.")
	for range 3 {
		cleaned := strings.TrimSpace(fragStripRe.ReplaceAllString(text, ""))
		if cleaned == text {
			break
		}
		text = cleaned
	}
	return text
}

func followupFragment(text string, session *SessionState) (string, bool) {
	if session == nil || session.Entity == nil || session.Entity.ID == 0 {
		return "", false
	}
	working := strings.TrimSpace(correctionLead.ReplaceAllString(text, ""))
	if len(extractIDs(working, "item")) > 0 || len(extractIDs(working, "spell")) > 0 {
		return "", false
	}
	if isCompareQuery(working) {
		return "", false
	}
	lowered := strings.ToLower(working)
	if lowered == "the other one" || lowered == "other one" || lowered == "and the other one" {
		return "the other one", true
	}
	matchedCue := ""
	for _, cue := range followupCues {
		if strings.HasPrefix(lowered, cue) {
			matchedCue = cue
			break
		}
	}
	if matchedCue == "" {
		frag := cleanFollowupFragment(lowered)
		if fieldOnlyRe.MatchString(frag) {
			return frag, true
		}
		return "", false
	}
	frag := cleanFollowupFragment(lowered[len(matchedCue):])
	switch frag {
	case "it", "that one", "this one", "same", "more", "there":
		return frag, true
	}
	if fieldOnlyRe.MatchString(frag) {
		return frag, true
	}
	return "", false
}

// editDistanceWithin returns the Levenshtein distance between a and b if <= maxDist, else maxDist+1.
func editDistanceWithin(a, b string, maxDist int) int {
	ra := []rune(strings.ToLower(a))
	rb := []rune(strings.ToLower(b))
	if len(ra)-len(rb) > maxDist || len(rb)-len(ra) > maxDist {
		return maxDist + 1
	}
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		curr := make([]int, len(rb)+1)
		curr[0] = i
		rowMin := curr[0]
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			del := prev[j] + 1
			ins := curr[j-1] + 1
			sub := prev[j-1] + cost
			m := del
			if ins < m {
				m = ins
			}
			if sub < m {
				m = sub
			}
			curr[j] = m
			if m < rowMin {
				rowMin = m
			}
		}
		if rowMin > maxDist {
			return maxDist + 1
		}
		prev = curr
	}
	return prev[len(rb)]
}
