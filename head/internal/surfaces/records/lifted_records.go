package records

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// Lifted-wikidata display additions (records package only):
//   - item spell_trigger effects (Use/Equip/Chance on hit spell links)
//   - npc_spawn interior_points dungeon links
//
// Both read through the existing StatementQuerier seam
// (QueryStatementsByKinds) and filter by property in Go, so statement
// fixtures and stubs that never carry these properties render exactly the
// legacy markup (the VMs stay nil/empty and the templates emit nothing).

// ItemSpellEffectRowVM is one deduped item spell_trigger effect row.
type ItemSpellEffectRowVM struct {
	SpellID      int64
	TriggerType  int64
	TriggerLabel string // "Use" | "Equip" | "Chance on hit"
	CooldownMS   int64
	CooldownText string // clean human cooldown, "" when cooldown_ms == 0
	Name         string
	Href         string
	IconID       int64
	Description  string // cleaned spell description, "" when unavailable
	Source       string
	Layer        string
}

// ItemSpellEffectsVM holds the item Effects block rows.
type ItemSpellEffectsVM struct {
	Rows []ItemSpellEffectRowVM
}

// NPCInteriorLinkVM is one distinct dungeon interior for an NPC.
type NPCInteriorLinkVM struct {
	MapID   int64
	AreaIDs []int64
	Name    string
	Href    string
}

// ---- flexible JSON number parsing (accept numbers or numeric strings) ----

func liftedFlexInt64(raw json.RawMessage) (int64, bool) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return 0, false
	}
	if len(s) >= 2 && s[0] == '"' {
		var str string
		if err := json.Unmarshal(raw, &str); err == nil {
			s = strings.TrimSpace(str)
		}
	}
	if v, err := strconv.ParseInt(s, 10, 64); err == nil {
		return v, true
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return int64(f), true
	}
	return 0, false
}

func liftedFlexFloat64(raw json.RawMessage) (float64, bool) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return 0, false
	}
	if len(s) >= 2 && s[0] == '"' {
		var str string
		if err := json.Unmarshal(raw, &str); err == nil {
			s = strings.TrimSpace(str)
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return f, true
}

// liftedDecodeObject decodes a statement ValueJSON into an object map,
// tolerating a double-encoded JSON string wrapping the object.
func liftedDecodeObject(raw string) (map[string]json.RawMessage, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, false
	}
	for len(s) > 0 && s[0] == '"' {
		var inner string
		if err := json.Unmarshal([]byte(s), &inner); err != nil {
			return nil, false
		}
		s = strings.TrimSpace(inner)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(s), &m); err != nil || m == nil {
		return nil, false
	}
	return m, true
}

// formatCooldownMS renders a millisecond cooldown as a clean short string:
// 30000 -> "30s", 120000 -> "2m", 90000 -> "90s", 1500 -> "1.5s", 500 -> "500ms".
func formatCooldownMS(ms int64) string {
	if ms <= 0 {
		return ""
	}
	if ms%60000 == 0 {
		return fmt.Sprintf("%dm", ms/60000)
	}
	if ms%1000 == 0 {
		return fmt.Sprintf("%ds", ms/1000)
	}
	if ms < 1000 {
		return fmt.Sprintf("%dms", ms)
	}
	return strings.TrimSuffix(strconv.FormatFloat(float64(ms)/1000.0, 'f', 1, 64), ".0") + "s"
}

func liftedTriggerOrder(label string) int {
	switch label {
	case "Use":
		return 0
	case "Equip":
		return 1
	case "Chance on hit":
		return 2
	}
	return 3
}

func liftedTriggerLabelForType(t int64) string {
	switch t {
	case 0:
		return "Use"
	case 1:
		return "Equip"
	case 2:
		return "Chance on hit"
	}
	return ""
}

// parseSpellTriggerValue parses one spell_trigger value_json object.
func parseSpellTriggerValue(raw string) (spellID, triggerType, cooldownMS int64, label string, ok bool) {
	m, decOK := liftedDecodeObject(raw)
	if !decOK {
		return 0, 0, 0, "", false
	}
	if v, has := m["spell_id"]; has {
		spellID, ok = liftedFlexInt64(v)
	}
	if spellID <= 0 {
		return 0, 0, 0, "", false
	}
	if v, has := m["trigger_type"]; has {
		triggerType, _ = liftedFlexInt64(v)
	}
	if v, has := m["cooldown_ms"]; has {
		cooldownMS, _ = liftedFlexInt64(v)
		if cooldownMS < 0 {
			cooldownMS = 0
		}
	}
	if v, has := m["trigger_label"]; has {
		var s string
		if err := json.Unmarshal(v, &s); err == nil {
			s = strings.TrimSpace(s)
			// Normalize casing variants to the canonical labels.
			switch {
			case strings.EqualFold(s, "use"):
				label = "Use"
			case strings.EqualFold(s, "equip"):
				label = "Equip"
			case strings.EqualFold(s, "chance on hit") || strings.EqualFold(s, "chance_on_hit"):
				label = "Chance on hit"
			case s != "":
				label = s
			}
		}
	}
	if label == "" {
		label = liftedTriggerLabelForType(triggerType)
	}
	if label == "" {
		return 0, 0, 0, "", false
	}
	// Keep trigger_type aligned with the label when only one was supplied.
	if liftedTriggerLabelForType(triggerType) == "" {
		switch label {
		case "Use":
			triggerType = 0
		case "Equip":
			triggerType = 1
		case "Chance on hit":
			triggerType = 2
		}
	}
	return spellID, triggerType, cooldownMS, label, true
}

// buildItemSpellEffectsVM dedupes item spell_trigger rows by
// (spell_id, trigger_type), resolves spell name/icon/description from spell
// statement rows, and sorts Use, then Equip, then Chance on hit, then name.
// Returns nil when no valid rows remain.
func buildItemSpellEffectsVM(itemStmts, spellStmts []oracle2.StatementRow, itemID string) *ItemSpellEffectsVM {
	type key struct {
		spellID int64
		trigger int64
	}
	best := map[key]*ItemSpellEffectRowVM{}
	var keys []key
	for _, st := range itemStmts {
		if st.Kind != "item" || st.EntityID != itemID || st.Property != "spell_trigger" {
			continue
		}
		spellID, triggerType, cooldownMS, label, ok := parseSpellTriggerValue(st.ValueJSON)
		if !ok {
			continue
		}
		k := key{spellID, triggerType}
		row, dup := best[k]
		if !dup {
			row = &ItemSpellEffectRowVM{
				SpellID:      spellID,
				TriggerType:  triggerType,
				TriggerLabel: label,
				CooldownMS:   cooldownMS,
				CooldownText: formatCooldownMS(cooldownMS),
				Href:         "/spells/" + strconv.FormatInt(spellID, 10),
				Source:       st.Source,
				Layer:        st.Layer,
			}
			best[k] = row
			keys = append(keys, k)
			continue
		}
		// Duplicate (spell_id, trigger_type): keep the smallest positive cooldown.
		if cooldownMS > 0 && (row.CooldownMS == 0 || cooldownMS < row.CooldownMS) {
			row.CooldownMS = cooldownMS
			row.CooldownText = formatCooldownMS(cooldownMS)
		}
		if row.Source == "" {
			row.Source = st.Source
		}
		if row.Layer == "" {
			row.Layer = st.Layer
		}
	}
	if len(keys) == 0 {
		return nil
	}
	names := map[int64]string{}
	descs := map[int64]string{}
	icons := map[int64]int64{}
	for _, st := range spellStmts {
		if st.Kind != "spell" {
			continue
		}
		sid, err := strconv.ParseInt(strings.TrimSpace(st.EntityID), 10, 64)
		if err != nil || sid <= 0 {
			continue
		}
		switch st.Property {
		case "name":
			if names[sid] == "" {
				if s, ok := oracle2.DecodeJSONString(st.ValueJSON); ok {
					names[sid] = strings.TrimSpace(s)
				}
			}
		case "description":
			if descs[sid] == "" {
				if s, ok := oracle2.DecodeJSONString(st.ValueJSON); ok && strings.TrimSpace(s) != "" {
					descs[sid] = formatSpellDescriptionDisplay(s)
				}
			}
		case "icon_id":
			if icons[sid] == 0 {
				if v, ok := liftedFlexInt64(json.RawMessage(st.ValueJSON)); ok && v > 0 {
					icons[sid] = v
				} else if s, ok := oracle2.DecodeJSONString(st.ValueJSON); ok {
					if iv, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err == nil && iv > 0 {
						icons[sid] = iv
					}
				}
			}
		}
	}
	vm := &ItemSpellEffectsVM{}
	for _, k := range keys {
		row := best[k]
		row.Name = names[row.SpellID]
		if row.Name == "" {
			row.Name = "Spell " + strconv.FormatInt(row.SpellID, 10)
		}
		row.Description = descs[row.SpellID]
		row.IconID = icons[row.SpellID]
		vm.Rows = append(vm.Rows, *row)
	}
	sort.SliceStable(vm.Rows, func(i, j int) bool {
		oi, oj := liftedTriggerOrder(vm.Rows[i].TriggerLabel), liftedTriggerOrder(vm.Rows[j].TriggerLabel)
		if oi != oj {
			return oi < oj
		}
		if vm.Rows[i].TriggerLabel != vm.Rows[j].TriggerLabel {
			return vm.Rows[i].TriggerLabel < vm.Rows[j].TriggerLabel
		}
		if vm.Rows[i].Name != vm.Rows[j].Name {
			return vm.Rows[i].Name < vm.Rows[j].Name
		}
		if vm.Rows[i].SpellID != vm.Rows[j].SpellID {
			return vm.Rows[i].SpellID < vm.Rows[j].SpellID
		}
		return vm.Rows[i].TriggerType < vm.Rows[j].TriggerType
	})
	if len(vm.Rows) == 0 {
		return nil
	}
	return vm
}

// attachItemSpellEffects populates vm.ItemSpellEffects from canonical
// item spell_trigger statements via the StatementQuerier seam. Legacy stubs
// without those rows (or without StatementQuerier) leave it nil.
func attachItemSpellEffects(ctx context.Context, vm *DetailViewModel, stmtSrc StatementQuerier) {
	if vm == nil || vm.Meta.Kind != "item" || stmtSrc == nil {
		return
	}
	itemStmts, err := stmtSrc.QueryStatementsByKinds(ctx, []string{"item"}, []string{vm.ID})
	if err != nil || len(itemStmts) == 0 {
		return
	}
	// Collect valid spell ids first so the spell read is one batched query.
	idSet := map[string]bool{}
	for _, st := range itemStmts {
		if st.Kind != "item" || st.EntityID != vm.ID || st.Property != "spell_trigger" {
			continue
		}
		if spellID, _, _, _, ok := parseSpellTriggerValue(st.ValueJSON); ok {
			idSet[strconv.FormatInt(spellID, 10)] = true
		}
	}
	if len(idSet) == 0 {
		return
	}
	ids := make([]string, 0, len(idSet))
	for s := range idSet {
		ids = append(ids, s)
	}
	sort.Strings(ids)
	spellStmts, _ := stmtSrc.QueryStatementsByKinds(ctx, []string{"spell"}, ids)
	vm.ItemSpellEffects = buildItemSpellEffectsVM(itemStmts, spellStmts, vm.ID)
}

// ---- NPC interior_points ----

type liftedInteriorPoint struct {
	MapID  int64
	AreaID int64
}

// parseInteriorPointsValue parses an interior_points value_json: an array of
// point objects (canonical shape), a single point object, or a double-encoded
// JSON string of either. Points without a positive map_id are skipped.
func parseInteriorPointsValue(raw string) []liftedInteriorPoint {
	s := strings.TrimSpace(raw)
	for len(s) > 0 && s[0] == '"' {
		var inner string
		if err := json.Unmarshal([]byte(s), &inner); err != nil {
			return nil
		}
		s = strings.TrimSpace(inner)
	}
	if s == "" {
		return nil
	}
	var objs []map[string]json.RawMessage
	if strings.HasPrefix(s, "[") {
		if err := json.Unmarshal([]byte(s), &objs); err != nil {
			return nil
		}
	} else if strings.HasPrefix(s, "{") {
		var one map[string]json.RawMessage
		if err := json.Unmarshal([]byte(s), &one); err != nil {
			return nil
		}
		objs = []map[string]json.RawMessage{one}
	} else {
		return nil
	}
	var out []liftedInteriorPoint
	for _, o := range objs {
		var p liftedInteriorPoint
		if v, has := o["map_id"]; has {
			p.MapID, _ = liftedFlexInt64(v)
		}
		if v, has := o["area_id"]; has {
			p.AreaID, _ = liftedFlexInt64(v)
		}
		if p.MapID > 0 {
			out = append(out, p)
		}
	}
	return out
}

const npcInteriorLinkCap = 10

// attachNPCInteriorDisplay populates the dungeon-interior links on the NPC
// Location section from npc_spawn interior_points statements via the
// StatementQuerier seam. Absent rows leave the location section untouched.
func attachNPCInteriorDisplay(ctx context.Context, vm *DetailViewModel, stmtSrc StatementQuerier) {
	if vm == nil || vm.Meta.Kind != "npc" || stmtSrc == nil {
		return
	}
	rows, err := stmtSrc.QueryStatementsByKinds(ctx, []string{"npc_spawn"}, []string{vm.ID})
	if err != nil || len(rows) == 0 {
		return
	}
	byMap := map[int64]map[int64]bool{}
	provSeen := map[string]bool{}
	var prov []string
	var ptCount int
	for _, st := range rows {
		if st.Kind != "npc_spawn" || st.EntityID != vm.ID || st.Property != "interior_points" {
			continue
		}
		pts := parseInteriorPointsValue(st.ValueJSON)
		if len(pts) == 0 {
			continue
		}
		ptCount += len(pts)
		for _, p := range pts {
			if byMap[p.MapID] == nil {
				byMap[p.MapID] = map[int64]bool{}
			}
			if p.AreaID > 0 {
				byMap[p.MapID][p.AreaID] = true
			}
		}
		srcLine := strings.TrimSpace(st.Source)
		if srcLine == "" {
			srcLine = strings.TrimSpace(st.Layer)
		}
		if srcLine != "" && !provSeen[srcLine] {
			provSeen[srcLine] = true
			prov = append(prov, srcLine)
		}
	}
	if len(byMap) == 0 {
		return
	}
	mapIDs := make([]int64, 0, len(byMap))
	for m := range byMap {
		mapIDs = append(mapIDs, m)
	}
	sort.Slice(mapIDs, func(i, j int) bool { return mapIDs[i] < mapIDs[j] })

	// Resolve dungeon names in one batched read.
	idStrs := make([]string, 0, len(mapIDs))
	for _, m := range mapIDs {
		idStrs = append(idStrs, strconv.FormatInt(m, 10))
	}
	names := map[int64]string{}
	if drows, derr := stmtSrc.QueryStatementsByKinds(ctx, []string{"dungeon"}, idStrs); derr == nil {
		for _, st := range drows {
			if st.Kind != "dungeon" || st.Property != "name" || names[mustParseInt64(st.EntityID)] != "" {
				continue
			}
			if s, ok := oracle2.DecodeJSONString(st.ValueJSON); ok && strings.TrimSpace(s) != "" {
				names[mustParseInt64(st.EntityID)] = strings.TrimSpace(s)
			}
		}
	}

	links := make([]NPCInteriorLinkVM, 0, len(mapIDs))
	for _, m := range mapIDs {
		name := names[m]
		if name == "" {
			name = fmt.Sprintf("Dungeon %d", m)
		}
		var areas []int64
		for a := range byMap[m] {
			areas = append(areas, a)
		}
		sort.Slice(areas, func(i, j int) bool { return areas[i] < areas[j] })
		links = append(links, NPCInteriorLinkVM{
			MapID:   m,
			AreaIDs: areas,
			Name:    name,
			Href:    "/dungeons/" + strconv.FormatInt(m, 10),
		})
	}
	total := len(links)
	shown := links
	if len(shown) > npcInteriorLinkCap {
		shown = shown[:npcInteriorLinkCap]
	}
	if vm.Locations == nil {
		vm.Locations = &LocationsSectionVM{Kind: "npc", Build: vm.TargetBuild}
	}
	vm.Locations.InteriorLinks = shown
	vm.Locations.InteriorTotal = total
	// Provenance lines (raw tags/numbers) render inside a closed <details> only.
	var provLines []string
	provLines = append(provLines, prov...)
	for _, l := range links {
		areaTxt := "area_id -"
		if len(l.AreaIDs) > 0 {
			parts := make([]string, 0, len(l.AreaIDs))
			for _, a := range l.AreaIDs {
				parts = append(parts, strconv.FormatInt(a, 10))
			}
			areaTxt = "area_id " + strings.Join(parts, ", ")
		}
		provLines = append(provLines, fmt.Sprintf("map_id %d · %s", l.MapID, areaTxt))
	}
	if ptCount > 0 {
		provLines = append(provLines, fmt.Sprintf("interior_points rows: %d point(s)", ptCount))
	}
	vm.Locations.InteriorProv = provLines
}

func mustParseInt64(s string) int64 {
	v, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return v
}
