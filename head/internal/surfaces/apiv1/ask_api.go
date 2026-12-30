package apiv1

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/ianweedlun/notthott/head/internal/askengine"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
)

const (
	defaultSearchRateLimit = 120
	defaultAskRateLimit    = 60
)

// handleAsk serves the deterministic single-turn ask projection as JSON.
// A miss is data (HTTP 200 with status not_found); 400 is a blank query,
// 429 the per-route limit, 503 an unavailable database.
func handleAsk(w http.ResponseWriter, r *http.Request) {
	cfg := getConfig(r.Context())
	if !cfg.Limiter.allow("ask", cfg.AskRateLimit) {
		w.Header().Set("Retry-After", "1")
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"error":       "rate_limited",
			"retry_after": 1,
		})
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeError(w, http.StatusBadRequest, "query_required", "")
		return
	}
	store, ok := resolveStore(r.Context())
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	astore := store.AskStore(r.Context())
	if astore == nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	resp := askengine.Ask(r.Context(), astore, q, nil)
	info, err := store.BuildInfo(r.Context())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	writeJSON(w, http.StatusOK, buildAskEnvelope(r.Context(), q, resp, info, store))
}

type askBuild struct {
	Version  *string `json:"version"`
	BuildKey *string `json:"build_key"`
	Locale   *string `json:"locale"`
	Source   *string `json:"source"`
}

type askHotfix struct {
	Status        string  `json:"status"`
	DBCacheSHA256 *string `json:"dbcache_sha256"`
}

type askCandidate struct {
	Kind       string  `json:"kind"`
	ID         int64   `json:"id"`
	Name       string  `json:"name"`
	ItemLevel  *int64  `json:"item_level"`
	QualityID  *int64  `json:"quality_id"`
	Quality    *string `json:"quality"`
	Deprecated bool    `json:"deprecated"`
}

type askSuggestion struct {
	Kind string `json:"kind"`
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type askRankRow struct {
	Rank          int    `json:"rank"`
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	ItemLevel     int64  `json:"item_level"`
	RequiredLevel *int64 `json:"required_level"`
	QualityID     *int64 `json:"quality_id"`
}

type askRankFilters struct {
	ClassID          *int64 `json:"class_id"`
	SubclassID       *int64 `json:"subclass_id"`
	InventoryType    *int64 `json:"inventory_type"`
	MaxRequiredLevel *int64 `json:"max_required_level"`
}

type askRank struct {
	Metric         string         `json:"metric"`
	MetricLabel    string         `json:"metric_label"`
	Direction      string         `json:"direction"`
	Cap            int            `json:"cap"`
	TieBreak       string         `json:"tie_break"`
	Filters        askRankFilters `json:"filters"`
	TotalMatching  int            `json:"total_matching"`
	TiedAtBoundary bool           `json:"tied_at_boundary"`
	Rows           []askRankRow   `json:"rows"`
}

type askLayer struct {
	Layer  string  `json:"layer"`
	Build  *string `json:"build,omitempty"`
	Source *string `json:"source,omitempty"`
}

type askEnvelope struct {
	Query       string          `json:"query"`
	Status      string          `json:"status"`
	Intent      *string         `json:"intent"`
	Reason      *string         `json:"reason"`
	Main        string          `json:"main"`
	Body        string          `json:"body"`
	Trace       []string        `json:"trace"`
	Candidates  []askCandidate  `json:"candidates"`
	Suggestions []askSuggestion `json:"suggestions"`
	Rank        *askRank        `json:"rank"`
	View        any             `json:"view"`
	SessionMode string          `json:"session_mode"`
	SessionNote string          `json:"session_note"`
	Build       askBuild        `json:"build"`
	Hotfix      askHotfix       `json:"hotfix"`
	Provenance  []string        `json:"provenance"`
	Layers      []askLayer      `json:"layers"`
	ExportedAt  any             `json:"exported_at"`
}

var qualityNames = map[int64]string{
	0: "poor", 1: "common", 2: "uncommon", 3: "rare",
	4: "epic", 5: "legendary", 6: "artifact", 7: "heirloom",
}

var (
	reItemLevel     = regexp.MustCompile(`\bitem\s+level\b|\bilvl\b|\bitemlevel\b`)
	reRequiredLevel = regexp.MustCompile(`\brequired\s+level\b|\breq(?:uired)?\s+level\b`)
	reQualityID     = regexp.MustCompile(`\bquality(?:\s+id)?\b`)
	reInventoryType = regexp.MustCompile(`\binventory\s+type\b|\btype\b`)
	reClassID       = regexp.MustCompile(`\bclass\b`)
	reSubclassID    = regexp.MustCompile(`\bsubclass\b`)
	reMaterial      = regexp.MustCompile(`\bmaterial\b`)
	reIconID        = regexp.MustCompile(`\bicon\b`)
	reDescription   = regexp.MustCompile(`\bdescription\b|\bdetails\b|\bflavor\b`)
	reSubtext       = regexp.MustCompile(`\bsubtext\b|\bsub-?text\b`)
	reSpellDesc     = regexp.MustCompile(`\bdescription\b|\bdetails\b|\beffects?\b`)
	reAura          = regexp.MustCompile(`\baura(?:\s+description)?\b`)
	rePowerCost     = regexp.MustCompile(`\b(?:mana|rage|energy|focus|power)?\s*cost\b|\bhow\s+much\s+(?:mana|rage|energy|focus|power)\b`)
	reSpellDo       = regexp.MustCompile(`\bdoes\b.*\bdo\b|\bwhat does\b`)
	reTellDescribe  = regexp.MustCompile(`\b(?:tell|describe|about)\b`)
	reTitle         = regexp.MustCompile(`\btitle\b|\bname\b`)
	reLevel         = regexp.MustCompile(`\blevel\b`)
	reMinLevel      = regexp.MustCompile(`\bmin(?:imum)?\s+level\b|\brequired\s+level\b`)
	reZoneName      = regexp.MustCompile(`\bzone(?:\s+name)?\b|\bwhere\b`)
	reQuestDesc     = regexp.MustCompile(`\bdescription\b|\bdetails\b`)
	reObjectiveText = regexp.MustCompile(`\bobjectives?\b`)
	reGivers        = regexp.MustCompile(`\bgivers?\b|\bwho\s+gives\b`)
	reFinishers     = regexp.MustCompile(`\bfinishers?\b|\bwho\s+finishes\b`)
	reQuestGive     = regexp.MustCompile(`\bwho\s+gives\b|\bgives\b`)
	reName          = regexp.MustCompile(`\bname\b`)
	reSubname       = regexp.MustCompile(`\bsubname\b|\btitle\b`)
	reObjectType    = regexp.MustCompile(`\btype\b`)
)

func selectFactFields(query, kind string) []string {
	lowered := strings.ToLower(query)
	selected := map[string]bool{}
	add := func(fields ...string) {
		for _, f := range fields {
			selected[f] = true
		}
	}
	switch kind {
	case "item":
		if reItemLevel.MatchString(lowered) {
			add("item_level")
		}
		if reRequiredLevel.MatchString(lowered) {
			add("required_level")
		}
		if reQualityID.MatchString(lowered) {
			add("quality_id")
		}
		if reInventoryType.MatchString(lowered) {
			add("inventory_type")
		}
		if reClassID.MatchString(lowered) {
			add("class_id")
		}
		if reSubclassID.MatchString(lowered) {
			add("subclass_id")
		}
		if reMaterial.MatchString(lowered) {
			add("material")
		}
		if reIconID.MatchString(lowered) {
			add("icon_id")
		}
		if reDescription.MatchString(lowered) {
			add("description")
		}
		if len(selected) == 0 {
			add("name", "item_level", "quality_id", "required_level")
		}
	case "quest":
		if reTitle.MatchString(lowered) {
			add("title")
		}
		if reLevel.MatchString(lowered) {
			add("level")
		}
		if reMinLevel.MatchString(lowered) {
			add("min_level")
		}
		if reZoneName.MatchString(lowered) {
			add("zone_name")
		}
		if reQuestDesc.MatchString(lowered) {
			add("description")
		}
		if reObjectiveText.MatchString(lowered) {
			add("objective_text")
		}
		if reGivers.MatchString(lowered) {
			add("givers")
		}
		if reFinishers.MatchString(lowered) {
			add("finishers")
		}
		if len(selected) > 0 && !selected["title"] && reQuestGive.MatchString(lowered) {
			add("title")
		}
		if len(selected) == 0 {
			add("title", "level", "zone_name", "givers", "objective_text")
		}
	case "npc":
		if reName.MatchString(lowered) {
			add("name")
		}
		if reLevel.MatchString(lowered) {
			add("level")
		}
		if reZoneName.MatchString(lowered) {
			add("zone_name")
		}
		if reSubname.MatchString(lowered) {
			add("subname")
		}
		if len(selected) == 0 {
			add("name", "level", "zone_name", "subname")
		}
	case "object":
		if reName.MatchString(lowered) {
			add("name")
		}
		if reZoneName.MatchString(lowered) {
			add("zone_name")
		}
		if reObjectType.MatchString(lowered) {
			add("type")
		}
		if len(selected) == 0 {
			add("name", "zone_id", "zone_name", "type")
		}
	default: // spell
		if reSubtext.MatchString(lowered) {
			add("subtext")
		}
		if reSpellDesc.MatchString(lowered) {
			add("description")
		}
		if reAura.MatchString(lowered) {
			add("aura_description")
		}
		if rePowerCost.MatchString(lowered) {
			add("power_cost")
		}
		if reSpellDo.MatchString(lowered) && !reTellDescribe.MatchString(lowered) {
			clear(selected)
			add("description", "aura_description")
		}
		if len(selected) == 0 {
			add("name", "subtext", "description", "aura_description")
		}
	}
	out := make([]string, 0, len(selected))
	for f := range selected {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return fieldOrder(out[i]) < fieldOrder(out[j]) })
	return out
}

func fieldOrder(f string) int {
	order := map[string]int{
		"name": 0, "title": 0, "subtext": 1, "subname": 1,
		"description": 2, "aura_description": 3, "objective_text": 3,
		"item_level": 4, "level": 4, "required_level": 5, "min_level": 5,
		"quality_id": 6, "zone_name": 6,
		"inventory_type": 7, "zone_id": 7, "class_id": 8, "type": 8,
		"subclass_id": 9, "material": 10, "icon_id": 11, "power_cost": 12,
		"givers": 13, "finishers": 14,
	}
	if v, ok := order[f]; ok {
		return v
	}
	return 100 + len(f)
}

func filteredFields(all map[string]any, fields []string) map[string]any {
	out := make(map[string]any, len(fields))
	for _, f := range fields {
		if v, ok := all[f]; ok {
			out[f] = v
		}
	}
	return out
}

func filteredList(values []string, fields []string) []string {
	keep := make(map[string]bool, len(fields))
	for _, f := range fields {
		keep[f] = true
	}
	out := make([]string, 0, len(values))
	for _, v := range values {
		if keep[v] {
			out = append(out, v)
		}
	}
	return out
}

func buildAskEnvelope(ctx context.Context, query string, resp askengine.Response, info BuildInfo, store Store) askEnvelope {
	intent := resp.Intent
	var intentPtr *string
	if intent != "" {
		intentPtr = &intent
	}
	var reasonPtr *string
	if resp.Reason != "" {
		reasonPtr = &resp.Reason
	}

	env := askEnvelope{
		Query:       query,
		Status:      resp.Status,
		Intent:      intentPtr,
		Reason:      reasonPtr,
		Candidates:  []askCandidate{},
		Suggestions: []askSuggestion{},
		View:        nil,
		SessionMode: "stateless",
		SessionNote: "HTTP ask is single-turn; follow-up/correction resolution is CLI-only (--session). No LLM or freeform generation is used.",
		Build:       buildFromInfo(info, resp.Build),
		Hotfix:      hotfixFromInfo(info),
		Provenance:  []string{},
		Layers:      []askLayer{},
		ExportedAt:  exportedAtValue(info),
	}

	kind := ""
	if resp.Entity != nil {
		kind = resp.Entity.Kind
	}
	name := ""
	if resp.Entity != nil {
		name = resp.Entity.Name
	}
	if name == "" && resp.Entity != nil {
		name = fmt.Sprintf("%s %d", kind, resp.Entity.ID)
	}

	if resp.Status == "ambiguous" {
		// Keep env.Candidates non-nil ([]askCandidate{} from initialization):
		// AskResult types candidates as array, never null, even on ties whose
		// options are only in copy (e.g. item_set compare name ties).
		if len(resp.Candidates) > 0 {
			for _, c := range resp.Candidates {
				fields, err := store.AskCandidateFields(ctx, c.Kind, c.ID)
				if err != nil {
					fields = nil
				}
				env.Candidates = append(env.Candidates, makeAskCandidate(c, fields))
			}
		}
	}

	handled := false
	switch resp.Intent {
	case "flight.departures":
		env.Main, env.Body = askengine.Headline(resp)
		env.Trace = intentTrace(resp, info)
		// Departures are projected as text; AskResult only accepts registered view kinds.
		resp.View = nil
		handled = true
	case "travel.flight":
		env.Main, env.Body = askengine.Headline(resp)
		env.Trace = intentTrace(resp, info)
		if v := resp.View; v != nil && v.Seconds != nil {
			env.Trace = append(env.Trace, "Measured flight time", fmt.Sprintf("duration · %s (%d s)", v.DurationLabel, *v.Seconds))
			if v.SourceCommit != "" || v.License != "" {
				env.Trace = append(env.Trace, fmt.Sprintf("source · InFlight pin %s (%s)", v.SourceCommit, v.License))
			}
		}
		handled = true
	case "area", "map_locate", "chain", "route_flight", "npc.rare",
		"dungeon.level", "item_set", "diff", "item.sources",
		"vendors.sold_by", "trainers.taught_by", "reputation",
		"trainer.profession_in_zone", "trainers.in_place", "trainer.spells_taught_by", "vendors.stock_by_npc",
		"npc.drops", "item.price", "item.teaches", "npc.service_flag", "npc.services", "unheld_domain",
		"item.craft_breakpoints", "item.limited_stock", "object.quests",
		"profession.rank_trainers",
		"compare.quests", "compare.npcs", "compare.sets", "compare.zones", "holiday.schedule":
		env.Main, env.Body = askengine.Headline(resp)
		env.Trace = intentTrace(resp, info)
		handled = true
		if resp.Status == "not_found" && resp.Intent == "unheld_domain" {
			for _, e := range resp.Entities {
				if len(env.Suggestions) >= 3 {
					break
				}
				env.Suggestions = append(env.Suggestions, askSuggestion{Kind: e.Kind, ID: e.ID, Name: e.Name})
			}
		}
	}
	if !handled {
		switch resp.Status {
		case "not_found":
			suggestions := resp.Suggestions
			if len(suggestions) == 0 {
				if got, err := store.AskSuggestions(ctx, query); err == nil {
					suggestions = got
				}
			}
			env.Main, env.Body = notFoundAskView(query, resp, info, suggestions)
			for _, s := range suggestions {
				if len(env.Suggestions) >= 3 {
					break
				}
				env.Suggestions = append(env.Suggestions, askSuggestion{Kind: s.Kind, ID: s.ID, Name: s.Name})
			}
			env.Trace = notFoundTrace(query, resp, info)
		case "ambiguous":
			env.Main, env.Body = ambiguousAskView(env.Candidates, info)
			env.Trace = ambiguousTrace(resp, info)
		case "clarify":
			env.Main, env.Body = clarifyAskView(resp)
			env.Trace = clarifyTrace(resp, info)
		case "answered", "partial":
			switch resp.Intent {
			case "compare.items", "compare.spells":
				env.Main, env.Body = compareAskView(resp)
				env.Trace = compareTrace(resp, info)
			case "rank.items":
				env.Main, env.Body, env.Rank = rankAskView(resp)
				env.Trace = rankTrace(resp, info)
			case "item.fact", "spell.fact", "quest.fact", "npc.fact", "object.fact":
				env.Main, env.Body = factAskView(ctx, resp, info, store)
				env.Trace = factTrace(resp, info)
			default:
				env.Main, env.Body = askengine.Headline(resp)
				env.Trace = intentTrace(resp, info)
			}
		default:
			env.Main, env.Body = clarifyAskView(resp)
			env.Trace = clarifyTrace(resp, info)
		}
	}
	if (resp.Status == "answered" || resp.Status == "partial") && resp.View != nil {
		env.View = viewForAPIEnvelope(resp.View)
	} else {
		env.View = nil
	}
	if env.Trace == nil {
		env.Trace = []string{}
	}
	env.Provenance, env.Layers = envelopeProvenance(resp, info)
	if len(env.Provenance) > 0 {
		env.Trace = append(env.Trace, "layers · "+strings.Join(env.Provenance, " · "))
	}
	return env
}

type askChainViewJSON struct {
	*askengine.ViewPayload
	Nodes      []askengine.ViewChainNode `json:"nodes"`
	Edges      []askengine.ViewChainEdge `json:"edges"`
	Rows       []map[string]any          `json:"rows"`
	Gaps       []askengine.GapEntry      `json:"gaps"`
	Provenance []string                  `json:"provenance"`
}

func viewForAPIEnvelope(v *askengine.ViewPayload) any {
	if v == nil {
		return nil
	}
	if v.Kind == "chain" {
		nodes := v.Nodes
		if nodes == nil {
			nodes = []askengine.ViewChainNode{}
		}
		edges := v.Edges
		if edges == nil {
			edges = []askengine.ViewChainEdge{}
		}
		rows := v.Rows
		if rows == nil {
			rows = []map[string]any{}
		}
		gaps := v.Gaps
		if gaps == nil {
			gaps = []askengine.GapEntry{}
		}
		prov := v.Provenance
		if prov == nil {
			prov = []string{}
		}
		return askChainViewJSON{
			ViewPayload: v,
			Nodes:       nodes,
			Edges:       edges,
			Rows:        rows,
			Gaps:        gaps,
			Provenance:  prov,
		}
	}
	return v
}

// envelopeProvenance surfaces the source layers and pinned builds that backed
// an answer: the engine's structured Layer refs first, then any provenance
// strings, with the statement-model build as the baseline when a response
// carries no row-level layers.
func envelopeProvenance(resp askengine.Response, info BuildInfo) ([]string, []askLayer) {
	prov := []string{}
	layers := []askLayer{}
	seen := map[string]bool{}
	add := func(layer, build, source string) {
		if layer == "" {
			return
		}
		label := layer
		if build != "" {
			label = layer + " (" + build + ")"
		}
		if seen[label] {
			return
		}
		seen[label] = true
		prov = append(prov, label)
		l := askLayer{Layer: layer}
		if build != "" {
			b := build
			l.Build = &b
		}
		if source != "" {
			s := source
			l.Source = &s
		}
		layers = append(layers, l)
	}
	for _, l := range resp.Layers {
		add(l.Layer, l.Build, l.Source)
	}
	for _, p := range resp.Provenance {
		layer, build := parseProvenanceLabel(p)
		add(layer, build, "")
	}
	if len(prov) == 0 {
		add("statement-model", info.Version, "")
	}
	return prov, layers
}

// parseProvenanceLabel splits "layer (build)" provenance strings.
func parseProvenanceLabel(s string) (string, string) {
	s = strings.TrimSpace(s)
	if i := strings.LastIndex(s, " ("); i > 0 && strings.HasSuffix(s, ")") {
		return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+2 : len(s)-1])
	}
	return s, ""
}

func buildFromInfo(info BuildInfo, engineBuild string) askBuild {
	b := askBuild{}
	if v := info.Version; v != "" {
		b.Version = &v
	} else if engineBuild != "" {
		b.Version = &engineBuild
	}
	if info.BuildKey != "" {
		v := info.BuildKey
		b.BuildKey = &v
	}
	if info.Locale != "" {
		v := info.Locale
		b.Locale = &v
	}
	if info.Source != "" {
		v := info.Source
		b.Source = &v
	}
	return b
}

func hotfixFromInfo(info BuildInfo) askHotfix {
	h := askHotfix{Status: info.HotfixStatus}
	if h.Status == "" {
		h.Status = "missing"
	}
	if info.HotfixSHA != "" {
		s := info.HotfixSHA
		h.DBCacheSHA256 = &s
	}
	return h
}

func factAskView(ctx context.Context, resp askengine.Response, info BuildInfo, store Store) (string, string) {
	kind := ""
	if resp.Entity != nil {
		kind = resp.Entity.Kind
	}
	selected := selectFactFields(resp.Query, kind)
	fields := filteredFields(resp.Fields, selected)
	missing := filteredList(resp.Missing, selected)
	empty := filteredList(resp.EmptyText, selected)
	effects := map[string]string{}
	if kind == "spell" && resp.Entity != nil {
		if vals, err := store.SpellEffectValues(ctx, resp.Entity.ID); err == nil {
			effects = vals
		}
		fields = spellFactDisplayFields(fields, effects)
	}
	name := resp.Entity.Name
	if name == "" {
		name = fmt.Sprintf("%s %d", kind, resp.Entity.ID)
	}
	body := fmt.Sprintf("%s — %s %d.", name, kind, resp.Entity.ID)
	if len(missing) > 0 {
		body += fmt.Sprintf(" Not present in this build: %s.", strings.Join(missing, ", "))
	}
	if len(empty) > 0 {
		body += fmt.Sprintf(" Present but empty: %s.", strings.Join(empty, ", "))
	}
	if len(fields) == 1 && len(missing) == 0 && len(empty) == 0 {
		for f, v := range fields {
			if !isTextField(f) {
				return fieldLabel(f) + " " + claimValue(f, v), body
			}
		}
	}
	main := buildClaim(name, fields, effects, missing, empty)
	return main, body
}

// spellFactDisplayFields formats spell description/aura_description text through
// the shared /spells/<id> token-free formatter whenever formula tokens remain
// after held effect-value substitution, so no raw $ formula tokens leak into
// user-facing claim text. Raw templates stay available via factTrace provenance.
func spellFactDisplayFields(fields map[string]any, effects map[string]string) map[string]any {
	out := make(map[string]any, len(fields))
	for k, v := range fields {
		out[k] = v
	}
	for _, f := range []string{"description", "aura_description"} {
		raw, ok := fields[f].(string)
		if !ok || strings.TrimSpace(raw) == "" {
			continue
		}
		rendered, _ := renderPlaceholders(raw, effects)
		if strings.Contains(rendered, "$") {
			out[f] = records.FormatSpellDescriptionDisplay(raw)
		} else {
			out[f] = rendered
		}
	}
	return out
}

func buildClaim(name string, fields map[string]any, effects map[string]string, missing, empty []string) string {
	textFields := map[string]bool{
		"subtext": true, "description": true, "aura_description": true, "objective_text": true,
	}
	keys := make([]string, 0, len(fields))
	for f := range fields {
		if f != "name" && !(f == "title" && asString(fields[f]) == name) {
			keys = append(keys, f)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		oi, oj := fieldOrder(keys[i]), fieldOrder(keys[j])
		if oi != oj {
			return oi < oj
		}
		return keys[i] < keys[j]
	})
	clauses := make([]string, 0, len(keys))
	seen := map[string]bool{}
	for _, f := range keys {
		v, ok := fields[f]
		if !ok || v == nil {
			continue // reported via missing
		}
		if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
			continue // reported via empty
		}
		if textFields[f] {
			rendered, unresolved := renderPlaceholders(asString(v), effects)
			clause := claimClause(rendered)
			if unresolved != "" {
				clause += " (unresolved: " + unresolved + ")"
			}
			key := strings.ToLower(clause)
			if seen[key] {
				continue
			}
			seen[key] = true
			clauses = append(clauses, clause)
			continue
		}
		clauses = append(clauses, fieldLabel(f)+" "+claimValue(f, v))
	}
	if len(missing) > 0 {
		clauses = append(clauses, strings.Join(missing, ", ")+" not present in this build")
	}
	if len(clauses) == 0 {
		if len(empty) > 0 {
			return name + " — " + strings.Join(empty, ", ") + " present but empty in this build"
		}
		return name + " — no content for the requested fields in this build"
	}
	return name + " — " + strings.Join(clauses, ", ")
}

var placeholderRe = regexp.MustCompile(`\$(?:(\d+))?([A-Za-z])(\d+)|\$([A-Za-z])`)

var suggestionLeadRe = regexp.MustCompile(`(?i)^(?:how do i get|how do i obtain|how do i buy|what is|what are|tell me about|about|who is|where is|find|look up)\s+`)

// suggestionFragment returns the longest trailing name-like fragment of a
// miss query (2–6 words, at least 6 runes) that suggestion matching can use.
func suggestionFragment(query string) string {
	s := suggestionLeadRe.ReplaceAllString(strings.TrimSpace(query), "")
	words := strings.Fields(s)
	for n := len(words); n >= 2 && n <= 6; n-- {
		frag := strings.Join(words[len(words)-n:], " ")
		if len([]rune(frag)) >= 6 {
			return frag
		}
	}
	if len(words) == 1 && len([]rune(words[0])) >= 6 {
		return words[0]
	}
	return ""
}

// editDistanceWithin reports the Levenshtein distance when it is <= max, else
// max+1. Used by fixture suggestion matching; the live path uses ILIKE.
func editDistanceWithin(a, b string, max int) int {
	ar, br := []rune(a), []rune(b)
	if abs(len(ar)-len(br)) > max {
		return max + 1
	}
	prev := make([]int, len(br)+1)
	curr := make([]int, len(br)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ar); i++ {
		curr[0] = i
		for j := 1; j <= len(br); j++ {
			cost := 1
			if ar[i-1] == br[j-1] {
				cost = 0
			}
			m := prev[j-1] + cost
			if prev[j]+1 < m {
				m = prev[j] + 1
			}
			if curr[j-1]+1 < m {
				m = curr[j-1] + 1
			}
			curr[j] = m
		}
		prev, curr = curr, prev
	}
	if prev[len(br)] <= max {
		return prev[len(br)]
	}
	return max + 1
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func renderPlaceholders(text string, values map[string]string) (string, string) {
	var unresolved []string
	out := placeholderRe.ReplaceAllStringFunc(text, func(token string) string {
		m := placeholderRe.FindStringSubmatch(token)
		key := ""
		if m[2] == "s" && m[1] == "" && m[3] != "" {
			key = "$s" + m[3]
		} else if m[4] != "" {
			key = "$" + m[4]
		} else {
			key = token
		}
		if v, ok := values[key]; ok {
			return v
		}
		unresolved = append(unresolved, token)
		return token
	})
	return out, strings.Join(uniqueSorted(unresolved), ", ")
}

func uniqueSorted(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	sort.Strings(out)
	return out
}

func claimClause(text string) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r", "\n"), "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		if line = strings.TrimSpace(line); line != "" {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, ", ")
}

func fieldLabel(f string) string {
	labels := map[string]string{
		"name": "name", "subtext": "subtext", "description": "description",
		"aura_description": "aura description", "item_level": "item level",
		"required_level": "required level", "quality_id": "quality",
		"inventory_type": "inventory type", "class_id": "class",
		"subclass_id": "subclass", "material": "material", "icon_id": "icon",
		"power_cost": "power cost",
	}
	label, ok := labels[f]
	if !ok {
		label = strings.ReplaceAll(f, "_", " ")
	}
	return capitalizeFirst(label)
}

func capitalizeFirst(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

func claimValue(f string, v any) string {
	if f == "quality_id" {
		if id, ok := asInt64(v); ok {
			if q, ok := qualityNames[id]; ok {
				return q
			}
			return fmt.Sprintf("id %d", id)
		}
	}
	switch x := v.(type) {
	case nil:
		return "not available"
	case string:
		if x == "" {
			return "(empty)"
		}
		return x
	case []any:
		if s, ok := formatClaimSlice(f, x); ok {
			return s
		}
		return fmt.Sprint(x)
	case []map[string]any:
		anySlice := make([]any, len(x))
		for i, item := range x {
			anySlice[i] = item
		}
		if s, ok := formatClaimSlice(f, anySlice); ok {
			return s
		}
		return fmt.Sprint(x)
	case []int64:
		anySlice := make([]any, len(x))
		for i, item := range x {
			anySlice[i] = item
		}
		if s, ok := formatClaimSlice(f, anySlice); ok {
			return s
		}
		return fmt.Sprint(x)
	default:
		if n, ok := asInt64(v); ok {
			return strconv.FormatInt(n, 10)
		}
		return fmt.Sprint(x)
	}
}

func formatClaimSlice(field string, items []any) (string, bool) {
	if len(items) == 0 {
		return "(none)", true
	}
	if field == "level" {
		nums := make([]int64, 0, len(items))
		allNums := true
		for _, item := range items {
			if n, ok := asInt64(item); ok {
				nums = append(nums, n)
			} else {
				allNums = false
				break
			}
		}
		if allNums {
			if len(nums) == 2 {
				if nums[0] == nums[1] {
					return strconv.FormatInt(nums[0], 10), true
				}
				return fmt.Sprintf("%d–%d", nums[0], nums[1]), true
			}
			parts := make([]string, len(nums))
			for i, n := range nums {
				parts[i] = strconv.FormatInt(n, 10)
			}
			return strings.Join(parts, ", "), true
		}
	}
	parts := make([]string, 0, len(items))
	for _, item := range items {
		switch m := item.(type) {
		case map[string]any:
			name, _ := m["name"].(string)
			kind, _ := m["kind"].(string)
			id, hasID := asInt64(m["id"])
			switch {
			case name != "" && kind != "" && hasID:
				parts = append(parts, fmt.Sprintf("%s (%s #%d)", name, kind, id))
			case name != "":
				parts = append(parts, name)
			case kind != "" && hasID:
				parts = append(parts, fmt.Sprintf("%s #%d", kind, id))
			case hasID:
				parts = append(parts, fmt.Sprintf("#%d", id))
			default:
				return "", false
			}
		case string:
			if m != "" {
				parts = append(parts, m)
			}
		default:
			if n, ok := asInt64(item); ok {
				parts = append(parts, strconv.FormatInt(n, 10))
			} else {
				return "", false
			}
		}
	}
	if len(parts) == 0 {
		return "(none)", true
	}
	return strings.Join(parts, ", "), true
}

func asString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

func keysOf(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func compareAskView(resp askengine.Response) (string, string) {
	names := make([]string, 0, len(resp.Entities))
	for _, e := range resp.Entities {
		names = append(names, e.Name)
	}
	if len(names) != 2 {
		return "Compare", "The comparison could not be resolved to two items."
	}
	main := "Compare " + names[0] + " vs " + names[1]
	fields := []string{}
	for _, row := range resp.Comparison {
		for f := range row {
			fields = append(fields, f)
		}
		break
	}
	sort.Strings(fields)
	pairs := make([]string, 0, len(fields))
	cleanSpellText := func(v any, side int) any {
		if resp.Intent != "compare.spells" || side < 0 || side >= len(resp.Entities) {
			return v
		}
		raw, ok := v.(string)
		if !ok || raw == "" {
			return v
		}
		res := records.ComputeSpellDescriptionForID(strconv.FormatInt(resp.Entities[side].ID, 10), raw)
		if res.Text != "" {
			return res.Text
		}
		return v
	}
	for _, f := range fields {
		var left, right any
		if len(resp.Comparison) > 0 {
			left = resp.Comparison[0][f]
		}
		if len(resp.Comparison) > 1 {
			right = resp.Comparison[1][f]
		}
		if f == "description" || f == "aura_description" {
			left = cleanSpellText(left, 0)
			right = cleanSpellText(right, 1)
		}
		pairs = append(pairs, strings.ToLower(fieldLabel(f))+": "+claimValue(f, left)+" vs "+claimValue(f, right))
	}
	body := strings.Join(pairs, "; ")
	if body == "" {
		body = main
	}
	if len(resp.Missing) > 0 {
		body += ". Missing fields: " + strings.Join(resp.Missing, ", ") + "."
	}
	return main, body
}

func rankAskView(resp askengine.Response) (string, string, *askRank) {
	rows := make([]askRankRow, 0, len(resp.RankRows))
	for i, row := range resp.RankRows {
		rr := askRankRow{Rank: i + 1}
		if v, ok := row["id"]; ok {
			rr.ID, _ = asInt64(v)
		} else {
			rr.ID = int64(i + 1)
		}
		rr.Name, _ = row["name"].(string)
		if lv, ok := asInt64(row["item_level"]); ok {
			rr.ItemLevel = lv
		}
		if v, ok := row["required_level"]; ok && v != nil {
			if n, ok := asInt64(v); ok {
				rr.RequiredLevel = &n
			}
		}
		if v, ok := row["quality_id"]; ok && v != nil {
			if n, ok := asInt64(v); ok {
				rr.QualityID = &n
			}
		}
		rows = append(rows, rr)
	}
	totalMatching := len(resp.RankRows)
	if resp.TotalMatching > 0 {
		totalMatching = resp.TotalMatching
	}
	tied := totalMatching > len(rows)
	rank := &askRank{
		Metric:         "item_level",
		MetricLabel:    "Item level",
		Direction:      "desc",
		Cap:            len(rows),
		TieBreak:       "id asc",
		Filters:        askRankFilters{},
		TotalMatching:  totalMatching,
		TiedAtBoundary: tied,
		Rows:           rows,
	}
	if len(rows) == 0 {
		return "No matches", "No items match those filters in this build. Reported, not guessed.", rank
	}
	main := "Top item level: " + rows[0].Name
	entries := make([]string, 0, len(rows))
	for _, r := range rows {
		entries = append(entries, fmt.Sprintf("%d. %s (item level %d, required level %v)", r.Rank, r.Name, r.ItemLevel, derefInt64(r.RequiredLevel)))
	}
	body := fmt.Sprintf("Highest item level first, ties by ID, showing %d of %d matches. %s.", len(rows), totalMatching, strings.Join(entries, "; "))
	if tied {
		body += " More records tie at the last shown item level."
	}
	return main, body, rank
}

func derefInt64(p *int64) string {
	if p == nil {
		return "null"
	}
	return strconv.FormatInt(*p, 10)
}

func notFoundAskView(query string, resp askengine.Response, info BuildInfo, suggestions []askengine.Candidate) (string, string) {
	version := info.Version
	if version == "" {
		version = resp.Build
	}
	if version == "" {
		version = "this build"
	}
	noun := "item or spell"
	switch resp.Intent {
	case "quest.fact":
		noun = "quest"
	case "npc.fact":
		noun = "NPC"
	case "object.fact":
		noun = "object"
	}
	main := "No match in build " + version
	body := fmt.Sprintf("No %s matched %q in build %s. Reported, not guessed.", noun, query, version)
	if len(suggestions) > 0 {
		labels := make([]string, 0, len(suggestions))
		for _, s := range suggestions {
			labels = append(labels, fmt.Sprintf("%s (%s %d)", s.Name, s.Kind, s.ID))
		}
		body += " Did you mean: " + strings.Join(labels, "; ") + ". Suggestions only — not an answer."
	}
	return main, body
}

func ambiguousAskView(rows []askCandidate, info BuildInfo) (string, string) {
	version := info.Version
	if version == "" {
		version = "this build"
	}
	main := fmt.Sprintf("%d possible matches", len(rows))
	labels := make([]string, 0, len(rows))
	for _, c := range rows {
		details := []string{fmt.Sprintf("#%d", c.ID)}
		if c.ItemLevel != nil {
			details = append(details, fmt.Sprintf("item level %d", *c.ItemLevel))
		}
		if c.Quality != nil {
			details = append(details, "quality "+*c.Quality)
		} else if c.QualityID != nil {
			details = append(details, fmt.Sprintf("quality id %d", *c.QualityID))
		}
		if c.Deprecated {
			details = append(details, "DEPRECATED")
		}
		labels = append(labels, fmt.Sprintf("%s (%s)", c.Name, strings.Join(details, ", ")))
	}
	body := "Ambiguous name; candidates: " + strings.Join(labels, "; ") + fmt.Sprintf(". In build %s.", version)
	if len(rows) > 0 {
		body += " DEPRECATED records are superseded rows and are listed last."
	}
	return main, body
}

func respBuildFallback(rows []askCandidate) string {
	_ = rows
	return ""
}

func isTextField(f string) bool {
	switch f {
	case "subtext", "description", "aura_description", "objective_text":
		return true
	}
	return false
}

func clarifyAskView(resp askengine.Response) (string, string) {
	reason := resp.Reason
	main := "More detail needed"
	body := "The query could not be answered as asked; rephrase with a clearer entity or comparison."
	if reason != "" {
		body += " Reason: " + reason + "."
	}
	return main, body
}

func notFoundTrace(query string, resp askengine.Response, info BuildInfo) []string {
	version := info.Version
	if version == "" {
		version = resp.Build
	}
	trace := []string{
		"query · " + query,
		"build · " + version,
		"hotfix · " + hotfixFromInfo(info).Status,
	}
	for _, s := range resp.Suggestions {
		trace = append(trace, fmt.Sprintf("suggestion · %s %d — %s", s.Kind, s.ID, s.Name))
	}
	if resp.Reason != "" {
		trace = append(trace, "reason · "+resp.Reason)
	}
	return trace
}

func ambiguousTrace(resp askengine.Response, info BuildInfo) []string {
	version := info.Version
	if version == "" {
		version = resp.Build
	}
	trace := make([]string, 0, len(resp.Candidates)+2)
	for _, c := range resp.Candidates {
		trace = append(trace, fmt.Sprintf("candidate · %s (#%d)", c.Name, c.ID))
	}
	trace = append(trace, "build · "+version, "hotfix · "+hotfixFromInfo(info).Status)
	return trace
}

func clarifyTrace(resp askengine.Response, info BuildInfo) []string {
	trace := []string{"build · " + buildVersion(info, resp.Build), "hotfix · " + hotfixFromInfo(info).Status}
	if resp.Reason != "" {
		trace = append(trace, "reason · "+resp.Reason)
	}
	return trace
}

func factTrace(resp askengine.Response, info BuildInfo) []string {
	trace := []string{}
	if resp.Entity != nil {
		trace = append(trace, fmt.Sprintf("%s · %d", resp.Entity.Kind, resp.Entity.ID))
	}
	for _, p := range resp.Provenance {
		trace = append(trace, "field · "+p)
	}
	if resp.Entity != nil {
		fields := filteredFields(resp.Fields, selectFactFields(resp.Query, resp.Entity.Kind))
		if len(fields) > 0 {
			names := make([]string, 0, len(fields))
			for f := range fields {
				names = append(names, f)
			}
			sort.Strings(names)
			trace = append(trace, "fields · "+strings.Join(names, ", "))
		}
		if resp.Entity.Kind == "spell" {
			for _, f := range []string{"description", "aura_description"} {
				if raw, ok := fields[f].(string); ok && strings.Contains(raw, "$") {
					trace = append(trace, fmt.Sprintf("raw template provenance · %s (verbatim, uncomputed formula tokens) · %s", f, raw))
				}
			}
		}
	}
	trace = append(trace, "build · "+buildVersion(info, resp.Build), "hotfix · "+hotfixFromInfo(info).Status)
	return trace
}

func compareTrace(resp askengine.Response, info BuildInfo) []string {
	trace := make([]string, 0, len(resp.Entities)+2)
	for _, e := range resp.Entities {
		trace = append(trace, fmt.Sprintf("%s · %d", e.Kind, e.ID))
	}
	trace = append(trace, "build · "+buildVersion(info, resp.Build), "hotfix · "+hotfixFromInfo(info).Status)
	return trace
}

func rankTrace(resp askengine.Response, info BuildInfo) []string {
	total := len(resp.RankRows)
	if resp.TotalMatching > 0 {
		total = resp.TotalMatching
	}
	trace := []string{"rank · item_level", fmt.Sprintf("total · %d matching, cap %d", total, len(resp.RankRows))}
	trace = append(trace, "build · "+buildVersion(info, resp.Build), "hotfix · "+hotfixFromInfo(info).Status)
	return trace
}

func buildVersion(info BuildInfo, engineBuild string) string {
	if info.Version != "" {
		return info.Version
	}
	return engineBuild
}

func makeAskCandidate(c askengine.Candidate, fields map[string]any) askCandidate {
	row := askCandidate{Kind: c.Kind, ID: c.ID, Name: c.Name, Deprecated: strings.Contains(strings.ToLower(c.Name), "deprecated")}
	if v, ok := fields["name"]; ok {
		if s, ok := v.(string); ok && s != "" {
			row.Name = s
		}
	}
	if v, ok := fields["item_level"]; ok {
		if n, ok := asInt64(v); ok {
			row.ItemLevel = &n
		}
	}
	if v, ok := fields["quality_id"]; ok {
		if n, ok := asInt64(v); ok {
			row.QualityID = &n
			if q, ok := qualityNames[n]; ok {
				qcopy := q
				row.Quality = &qcopy
			}
		}
	}
	return row
}

func intentTrace(resp askengine.Response, info BuildInfo) []string {
	trace := []string{}
	if resp.Entity != nil {
		trace = append(trace, fmt.Sprintf("%s · %d", resp.Entity.Kind, resp.Entity.ID))
	}
	if resp.View != nil {
		if resp.View.TotalMatch != nil {
			trace = append(trace, fmt.Sprintf("count · %d", *resp.View.TotalMatch))
		}
		for _, g := range resp.View.Gaps {
			if g.Count != nil {
				trace = append(trace, fmt.Sprintf("gap · %s (%d)", g.Code, *g.Count))
			} else {
				trace = append(trace, "gap · "+g.Code)
			}
		}
		if resp.View.DungeonStats != nil {
			for _, g := range resp.View.DungeonStats.Gaps {
				trace = append(trace, "gap · "+g)
			}
		}
	}
	if resp.Reason != "" {
		trace = append(trace, "reason · "+resp.Reason)
	}
	trace = append(trace, "build · "+buildVersion(info, resp.Build), "hotfix · "+hotfixFromInfo(info).Status)
	return trace
}
