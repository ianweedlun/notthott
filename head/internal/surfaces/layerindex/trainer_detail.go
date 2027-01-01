package layerindex

import (
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
)

const trainerDetailCapRows = 500

// TrainerDetailVM is the server-rendered /trainers/{id} view model. The two
// layers (EG Link observed services and cjber server-derived annotations) are
// kept separate and never merged into one row.
type TrainerDetailVM struct {
	ID           int64
	Name         string
	Meta         render.PageMeta
	Availability string
	JSONHref     string

	HasRecorded     bool
	RecordedEmpty   bool
	Services        []TrainerServiceVM
	ServicesShown   int
	ServicesTotal   int
	TrainerType     string
	Tradeskill      string
	SourcesPlayers  string
	LastSeen        string
	Positions       []TrainerPositionVM
	RecordedEGBuild string

	HasClassTrainer  bool
	ClassName        string
	ClassTrainerIdx  string
	ClassSpellCount  int
	ClassConfidence  string
	ClassCaveat      string
	ClassSpells      []TrainerClassSpellVM
	ClassSpellsShown int
	// ClassSkillLineIDs holds the distinct raw class skill_line IDs for the
	// closed provenance drawer only (never visible body text).
	ClassSkillLineIDs string

	TrainerSets []TrainerSetVM
	Abilities   []TrainerAbilityVM

	Layers       []TrainerLayerVM
	Provenance   []TrainerProvVM
	Missing      []string
	Gaps         []string
	Attribution  []string
	TargetBuild  string
	StatementCnt int64
}

type TrainerServiceVM struct {
	SpellID  int64
	Name     string
	Rank     string
	Level    string
	Skill    string
	Costs    string
	Recorded string
}

type TrainerPositionVM struct {
	UIMap  string
	Zone   string
	Coords string
}

type TrainerClassSpellVM struct {
	SpellID   int64
	Name      string
	Level     string
	Fee       string
	SkillLine string
}

type TrainerSetVM struct {
	SetID        int64
	Profession   string
	Confidence   string
	NPCs         []TrainerNPCLinkVM
	Recipes      []TrainerSetRecipeVM
	RecipesTotal int
}

type TrainerNPCLinkVM struct {
	NPCID int64
	Name  string
}

type TrainerSetRecipeVM struct {
	SpellID         int64
	Name            string
	Resolved        bool
	Fee             string
	RequiredSkill   string
	RequiredLevel   string
	Confidence      string
	SkillLineName   string
	CraftedItemID   int64
	CraftedItemName string
	Reagents        []TrainerReagentVM
}

type TrainerAbilityVM struct {
	SpellID    int64
	Name       string
	Derivation string
	Confidence string
}

type TrainerLayerVM struct {
	Layer       string
	Status      string
	Attribution string
}

type TrainerProvVM struct {
	Field  string
	Layer  string
	Source string
	Status string
}

// Router wires the trainer detail surface alongside the layer indexes.
func handleTrainerDetail(w http.ResponseWriter, r *http.Request) {
	rawID := strings.TrimSpace(platform.URLParam(r, "id"))
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil || id < 1 {
		http.Error(w, "Invalid trainer ID.", http.StatusBadRequest)
		return
	}
	pool := platform.PoolFromContext(r.Context())
	if pool == nil {
		http.Error(w, "database pool not configured", http.StatusServiceUnavailable)
		return
	}
	meta, err := oracle2.QueryBuildMeta(r.Context(), pool)
	if err != nil {
		log.Printf("trainer detail %d: QueryBuildMeta: %v", id, err)
		http.Error(w, "database temporarily unavailable", http.StatusInternalServerError)
		return
	}
	pageMeta := render.PageMeta{Title: fmt.Sprintf("Trainer #%d", id), Build: meta.TargetBuild, StatementCount: meta.StatementCount}
	ctx := r.Context()
	resolve := func(ids []int64) (map[int64]string, error) {
		return oracle2.QuerySpellNames(ctx, pool, ids)
	}
	core, err := oracle2.QueryTrainerRecordCore(id, resolve)
	if err != nil {
		writeTrainerLayerUnavailable(w, r, id, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if core == nil {
		w.WriteHeader(http.StatusNotFound)
		_ = TrainerNotFoundPage(render.PageMeta{Title: fmt.Sprintf("Trainer #%d not available", id), Build: meta.TargetBuild, StatementCount: meta.StatementCount}, id).Render(ctx, w)
		return
	}
	vm := buildTrainerDetailVM(id, core, meta, skillNamesForTrainer(ctx, pool, core))
	enrichTrainerDetailCrafted(ctx, pool, &vm)
	if vm.Name != "" {
		pageMeta.Title = vm.Name
	}
	vm.Meta = pageMeta
	if err := TrainerDetailPage(vm).Render(ctx, w); err != nil {
		log.Printf("trainer detail %d: render: %v", id, err)
		http.Error(w, "render error", http.StatusInternalServerError)
	}
}

func writeTrainerLayerUnavailable(w http.ResponseWriter, r *http.Request, id int64, err error) {
	log.Printf("trainer detail %d: QueryTrainerRecordCore: %v", id, err)
	writeUnavailable(w, r, "trainers", fmt.Sprintf("Trainer #%d unavailable", id), "trainer_layer_unavailable",
		fmt.Sprintf("Trainer #%d is temporarily unavailable — the held trainer layer (oracle:trainers) could not be read.", id))
}

func buildTrainerDetailVM(id int64, core *oracle2.TrainerRecordCore, meta oracle2.BuildMeta, skillNames ...map[int64]string) TrainerDetailVM {
	var skillNameMap map[int64]string
	if len(skillNames) > 0 && skillNames[0] != nil {
		skillNameMap = skillNames[0]
	}
	vm := TrainerDetailVM{
		ID:              id,
		Availability:    core.Availability,
		JSONHref:        fmt.Sprintf("/api/v1/trainers/%d", id),
		TargetBuild:     meta.TargetBuild,
		StatementCnt:    meta.StatementCount,
		ClassConfidence: "server-derived, low confidence",
	}
	if core.Fields != nil {
		vm.Name = anyString(core.Fields["name"])
	}
	vm.Missing = append([]string{}, core.Missing...)
	vm.Gaps = append([]string{}, core.Gaps...)

	// Layer + attribution rows (strict two-tier separation).
	layerNames := sortedMapKeys(core.Layers)
	for _, layer := range layerNames {
		vm.Layers = append(vm.Layers, TrainerLayerVM{
			Layer:       layer,
			Status:      core.Layers[layer],
			Attribution: core.Attribution[layer],
		})
	}
	provFields := sortedMapKeys(core.Provenance)
	for _, field := range provFields {
		pm := anyMap(core.Provenance[field])
		vm.Provenance = append(vm.Provenance, TrainerProvVM{
			Field:  field,
			Layer:  anyString(pm["layer"]),
			Source: anyString(pm["source"]),
			Status: anyString(pm["status"]),
		})
	}

	// Tier 1: EG Link recorded services and positions.
	if rec := anyMap(core.Recorded); rec != nil {
		vm.HasRecorded = true
		vm.TrainerType = anyStringOr(rec["trainer_type"], "—")
		vm.Tradeskill = anyStringOr(rec["tradeskill"], "no")
		vm.SourcesPlayers = anyStringOr(rec["sources_players"], "—")
		vm.LastSeen = orDash(anyString(rec["last_seen"]))
		if pin := anyMap(rec["eg_pin"]); pin != nil {
			vm.RecordedEGBuild = anyString(pin["build"])
		}
		services := anyMapSlice(rec["services"])
		vm.ServicesTotal = len(services)
		for i, s := range services {
			if i >= trainerDetailCapRows {
				break
			}
			vm.Services = append(vm.Services, TrainerServiceVM{
				SpellID:  anyInt64(s["spell_id"]),
				Name:     anyString(s["name"]),
				Rank:     strings.TrimSpace(anyString(s["rank_text"])),
				Level:    dashIfEmpty(anyStringOr(s["level"], "")),
				Skill:    formatTrainerSkill(s["skill"], s["skill_rank"]),
				Costs:    formatTrainerCosts(s["costs_decoded"]),
				Recorded: dashIfEmpty(anyStringOr(s["entry_sources"], "")),
			})
		}
		vm.ServicesShown = len(vm.Services)
		vm.RecordedEmpty = len(services) == 0
		for _, p := range anyMapSlice(rec["positions"]) {
			vm.Positions = append(vm.Positions, trainerPositionRow(p))
		}
	}

	// Tier 2a: cjber class trainer list.
	if ct := anyMap(core.ClassTrainer); ct != nil {
		vm.HasClassTrainer = true
		vm.ClassName = anyString(ct["class"])
		vm.ClassTrainerIdx = anyStringOr(ct["trainer_index"], "—")
		vm.ClassSpellCount = int(anyInt64(ct["class_spell_count"]))
		if c := anyString(ct["confidence"]); c != "" {
			vm.ClassConfidence = c
		}
		vm.ClassCaveat = anyString(ct["caveat"])
		rawSkillIDs := map[int64]bool{}
		for i, s := range anyMapSlice(ct["spells"]) {
			if sid, ok := anyInt64OK(s["skill_line"]); ok && sid > 0 {
				rawSkillIDs[sid] = true
			}
			if i >= trainerDetailCapRows {
				break
			}
			sp := TrainerClassSpellVM{
				SpellID:   anyInt64(s["spell_id"]),
				Name:      anyString(s["name"]),
				Level:     dashIfEmpty(anyStringOr(s["level"], "")),
				Fee:       formatCopperAny(s["fee_copper"]),
				SkillLine: trainerSkillLineLabelWithNames(s["skill_line"], skillNameMap),
			}
			vm.ClassSpells = append(vm.ClassSpells, sp)
		}
		if len(rawSkillIDs) > 0 {
			ids := make([]int64, 0, len(rawSkillIDs))
			for sid := range rawSkillIDs {
				ids = append(ids, sid)
			}
			sortInt64s(ids)
			parts := make([]string, 0, len(ids))
			for _, sid := range ids {
				parts = append(parts, strconv.FormatInt(sid, 10))
			}
			vm.ClassSkillLineIDs = strings.Join(parts, ", ")
		}
		vm.ClassSpellsShown = len(vm.ClassSpells)
	}

	// Tier 2b: cjber trainer sets and recipe fees.
	for _, st := range core.TrainerSets {
		ts := TrainerSetVM{
			SetID:        anyInt64(st["set_id"]),
			Confidence:   anyString(st["confidence"]),
			RecipesTotal: len(anyMapSlice(st["recipes"])),
		}
		for _, n := range anyMapSlice(st["npcs"]) {
			ts.NPCs = append(ts.NPCs, TrainerNPCLinkVM{
				NPCID: anyInt64(n["npc_id"]),
				Name:  anyString(n["name"]),
			})
		}
		for i, rc := range anyMapSlice(st["recipes"]) {
			if i >= trainerDetailCapRows {
				break
			}
			ts.Recipes = append(ts.Recipes, TrainerSetRecipeVM{
				SpellID:       anyInt64(rc["spell_id"]),
				Name:          anyString(rc["name"]),
				Resolved:      anyBool(rc["resolved"]),
				Fee:           formatCopperAny(rc["fee_copper"]),
				RequiredSkill: anyStringOr(rc["required_base_skill"], "—"),
				RequiredLevel: anyStringOr(rc["required_level"], "—"),
				Confidence:    anyStringOr(rc["confidence"], vm.ClassConfidence),
			})
		}
		vm.TrainerSets = append(vm.TrainerSets, ts)
	}

	// Tier 2c: cjber trainer ability requirements.
	if ann := anyMap(core.Annotations); ann != nil {
		for _, ab := range anyMapSlice(ann["abilities"]) {
			vm.Abilities = append(vm.Abilities, TrainerAbilityVM{
				SpellID:    anyInt64(ab["required_spell_id"]),
				Name:       anyString(ab["name"]),
				Derivation: anyString(ab["derivation"]),
				Confidence: anyStringOr(ab["confidence"], vm.ClassConfidence),
			})
		}
	}
	return vm
}

// trainerPositionRow renders one recorded trainer position from the API map
// that QueryTrainerRecordCore builds under "positions". A missing or
// non-positive zone is missing data, never a fabricated zone, so it renders
// "—"; a non-empty zone_name is shown alongside the id only when the id is
// present, because a name alone must never invent a zone.
func trainerPositionRow(p map[string]any) TrainerPositionVM {
	zone := "—"
	if zid := anyInt64(p["zone_id"]); zid > 0 {
		zone = fmt.Sprintf("Zone #%d", zid)
		if name := strings.TrimSpace(anyString(p["zone_name"])); name != "" {
			zone += " (" + name + ")"
		}
	}
	coords := "—"
	if mx, okx := anyFloat(p["map_x"]); okx {
		if my, oky := anyFloat(p["map_y"]); oky {
			coords = fmt.Sprintf("(%.4f, %.4f)", mx, my)
		}
	}
	return TrainerPositionVM{
		UIMap:  anyStringOr(p["ui_map"], "—"),
		Zone:   zone,
		Coords: coords,
	}
}

func formatTrainerSkill(skill, rank any) string {
	if sk, ok := anyInt64OK(skill); ok {
		rk, ok := anyInt64OK(rank)
		if !ok {
			rk = 0
		}
		return fmt.Sprintf("%d (%d)", sk, rk)
	}
	if skStr := strings.TrimSpace(anyString(skill)); skStr != "" {
		if rk, ok := anyInt64OK(rank); ok {
			return fmt.Sprintf("%s (%d)", skStr, rk)
		}
		return skStr
	}
	return "—"
}

func formatTrainerCosts(v any) string {
	rows := anyMapSlice(v)
	if len(rows) == 0 {
		return "—"
	}
	parts := make([]string, 0, len(rows))
	for _, rc := range rows {
		copper, ok := anyInt64OK(rc["copper"])
		if !ok {
			continue
		}
		if key := anyString(rc["key"]); key != "" {
			parts = append(parts, fmt.Sprintf("%s: %s", key, render.FormatMoney(copper)))
		} else {
			parts = append(parts, render.FormatMoney(copper))
		}
	}
	if len(parts) == 0 {
		return "—"
	}
	return strings.Join(parts, " · ")
}

func formatCopperAny(v any) string {
	copper, ok := anyInt64OK(v)
	if !ok {
		return "—"
	}
	return render.FormatMoney(copper)
}

// --- small generic map helpers (trainer core carries map[string]any) ---

func anyString(v any) string {
	s, _ := v.(string)
	return s
}

func anyStringOr(v any, fallback string) string {
	if s, ok := v.(string); ok && s != "" {
		return s
	}
	if n, ok := anyInt64OK(v); ok {
		return strconv.FormatInt(n, 10)
	}
	if b, ok := v.(bool); ok {
		if b {
			return "yes"
		}
		return "no"
	}
	return fallback
}

func dashIfEmpty(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

func anyInt64(v any) int64 {
	n, _ := anyInt64OK(v)
	return n
}

func anyInt64OK(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	case int32:
		return int64(n), true
	case float64:
		return int64(n), true
	case *int64:
		if n == nil {
			return 0, false
		}
		return *n, true
	case string:
		parsed, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
		if err != nil {
			return 0, false
		}
		return parsed, true
	}
	return 0, false
}

func anyFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case *float64:
		if n == nil {
			return 0, false
		}
		return *n, true
	case int64:
		return float64(n), true
	}
	return 0, false
}

func anyBool(v any) bool {
	b, _ := v.(bool)
	return b
}

func anyMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func anyMapSlice(v any) []map[string]any {
	switch rows := v.(type) {
	case []map[string]any:
		return rows
	case []any:
		out := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			if m, ok := row.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	}
	return nil
}

func sortInt64s(ids []int64) { sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] }) }

func sortedMapKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	return keys
}
