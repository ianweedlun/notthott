package records

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/render"
)

// reFieldEnumCode matches a single trailing " (<non-negative integer>)" enum
// code. It is only applied together with a whitelist check against the
// client enum decoder for the field, so free-form values and spell rank names
// like "(Rank 1)" are never touched.
var reFieldEnumCode = regexp.MustCompile(`^(.*) \(([0-9]+)\)$`)

// reSpellMsDisplay matches the exact "N sec (N ms)" display shape produced by
// formatSpellMsDuration for spell duration fields.
var reSpellMsDisplay = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)? sec) \([0-9]+(?:\.[0-9]+)? ms\)$`)

// isComplexSerializedValue reports whether a field's display value is a
// serialized JSON/dict/list blob (e.g. recipe_teaches, limited_stock,
// learned_from_items_unconfirmed). Such values are never rendered as a table
// cell outside <details>; the HTML view model moves them into the collapsed
// provenance/raw drawer while the raw value stays in the served HTML.
func isComplexSerializedValue(s string) bool {
	t := strings.TrimSpace(s)
	if t == "" {
		return false
	}
	if strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[{") {
		return true
	}
	if strings.Contains(t, `{"`) || strings.Contains(t, `{'`) {
		return true
	}
	return false
}

// stripKnownEnumCode removes a trailing " (<id>)" code only when the prefix
// exactly matches the client decoder label for that id (whitelist, never a
// generic parenthetical-stripping regex).
func stripKnownEnumCode(text string, decode func(int) string) string {
	m := reFieldEnumCode.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil {
		return text
	}
	n, err := strconv.Atoi(m[2])
	if err != nil {
		return text
	}
	lbl := strings.TrimSpace(decode(n))
	if lbl == "" || !strings.EqualFold(strings.TrimSpace(m[1]), lbl) {
		return text
	}
	return strings.TrimSpace(m[1])
}

func decodeQuestTypeLabel(id int) string {
	lbl, ok := render.DecodeQuestType(id)
	if !ok {
		return ""
	}
	return lbl
}

// fieldVisibleText returns the narrow HTML-only display string for a field
// outside <details>. It never mutates DetailField.Text (which drives the meta
// description and the raw/stored value rendering), and only applies explicit
// whitelisted transforms:
//   - known enum code suffixes: "Uncommon (2)" -> "Uncommon", "Elite (1)" -> "Elite"
//   - required_level 0: "0 (no minimum level)" -> "None"
//   - spell duration ms suffix: "1.5 sec (1500 ms)" -> "1.5 sec"
func fieldVisibleText(f DetailField) string {
	if f.Status != "present" || len(f.Links) > 0 {
		return f.Text
	}
	switch f.Property {
	case "quality":
		return stripKnownEnumCode(f.Text, render.DecodeQuality)
	case "inventory_type":
		return stripKnownEnumCode(f.Text, render.DecodeInventoryType)
	case "type":
		return stripKnownEnumCode(f.Text, decodeQuestTypeLabel)
	case "required_level":
		if strings.TrimSpace(f.Text) == "0 (no minimum level)" {
			return "None"
		}
	case "cast_time_ms", "duration_ms", "cooldown_ms", "gcd_ms":
		if m := reSpellMsDisplay.FindStringSubmatch(strings.TrimSpace(f.Text)); m != nil {
			return m[1]
		}
	}
	return f.Text
}

// isHiddenField reports whether a field row moves from the primary Fields
// table into the collapsed provenance/raw fields drawer. Hero-restating rows
// (name/title/id/icon_id), missing "not in export" rows, unlabelled quest type
// rows, all-classes defaults, duplicate zone_name when the zone link row is
// present, the quest objective_text row (rendered as the page lead prose), and
// serialized JSON/dict values are all hidden outside <details> — but still
// rendered in the page HTML inside the details drawer so whole-page checks and
// DOM parity keep working.
func isHiddenField(kind string, f DetailField, hasZone bool) bool {
	switch f.Property {
	case "id", "name", "title", "icon_id":
		return true
	case "zone_name":
		if hasZone {
			return true
		}
	case "objective_text":
		if kind == "quest" {
			return true
		}
	case "class_restriction":
		if strings.TrimSpace(f.Text) == "All classes" {
			return true
		}
	case "service_flags":
		// The Services section (and the provenance drawer raw row) is the
		// human view; the raw flag string with its derivation suffix is noise
		// in the primary Fields table.
		if kind == "npc" {
			return true
		}
	case "type":
		if strings.HasPrefix(f.Text, "Type ") && strings.HasSuffix(f.Text, "(label not recorded)") {
			return true
		}
	case "ffdb_giver_npcs", "ffdb_finisher_npcs":
		// Raw additive fill rows (provenance/raw) stay inside the collapsed
		// provenance drawer; the visible Given by / Finished by fields carry
		// the read-time union.
		if kind == "quest" {
			return true
		}
	}
	if f.Status == "missing" {
		return true
	}
	if f.Status == "present" && len(f.Links) == 0 && isComplexSerializedValue(f.Text) {
		return true
	}
	return false
}

// classifyDetailFields splits vm.Fields into the rows shown in the primary
// Fields table and the rows moved inside the provenance/raw <details> block.
func classifyDetailFields(kind string, fields []DetailField) (visible, hidden []DetailField) {
	hasZone := false
	for _, f := range fields {
		if f.Property == "zone" && f.Status == "present" {
			hasZone = true
		}
	}
	for _, f := range fields {
		if isHiddenField(kind, f, hasZone) {
			hidden = append(hidden, f)
		} else {
			visible = append(visible, f)
		}
	}
	return visible, hidden
}

// questObjectiveText returns the quest objective prose (already decoded from
// the field row) for the quest lead block; empty when none held.
func questObjectiveText(fields []DetailField) string {
	for _, f := range fields {
		if f.Property == "objective_text" && f.Status == "present" {
			if t := strings.TrimSpace(f.Text); t != "" {
				return f.Text
			}
		}
	}
	return ""
}

// uniformLocationLayerString returns the shared spawn layer when every
// Locations row carries the same layer (so the constant Source layer column can
// be dropped from the visible table), else "".
func uniformLocationLayerString(rows []LocationRowVM) string {
	keys := make([]string, 0, len(rows))
	for _, r := range rows {
		keys = append(keys, r.Layer)
	}
	if k, ok := uniformSourceKey(keys); ok {
		return k
	}
	return ""
}

// lootUniformSourceKey returns the shared source key when every Loot row has
// the same source value, else "".
func lootUniformSourceKey(rows []NPCLootRowVM) string {
	keys := make([]string, 0, len(rows))
	for _, r := range rows {
		keys = append(keys, r.SourceKey)
	}
	if k, ok := uniformSourceKey(keys); ok {
		return k
	}
	return ""
}

// pluralCount renders an honest human count ("1 recipe", "2 recipes").
func pluralCount(n int, singular, plural string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", singular)
	}
	return fmt.Sprintf("%d %s", n, plural)
}

// trainerCountLabel is the single short human count line for the trainer table.
func trainerCountLabel(t SpellTrainersVM) string {
	if t.Total > len(t.Rows) {
		return fmt.Sprintf("Showing %d of %d trainers", len(t.Rows), t.Total)
	}
	return fmt.Sprintf("%d trainers known", len(t.Rows))
}

// itemSourceBasisLabel maps raw item_source basis values to the plain label
// shown outside the provenance drawer. Unknown values fall through unchanged.
func itemSourceBasisLabel(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "designed":
		return "Recorded drop table"
	case "drop_rate":
		return "Drop table"
	}
	return raw
}

// itemSourceChanceLabel maps the raw unmeasured chance placeholder to one
// consistent player-facing label. Raw values stay inside the provenance drawer.
func itemSourceChanceLabel(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "not recorded", "rate unknown", "no held drop rate":
		return "unknown"
	}
	return raw
}

// npcLootSourceLabel maps raw internal source keys to the plain label shown
// in the visible Source column outside the provenance drawer. Raw keys stay
// in data-source/data-source-flag attributes and inside <details> drawers.
// Unknown non-empty keys fall back to a clean generic label so raw snake_case
// keys never render as visible player-facing text. Vendor stock keys
// (vend/eg) share this map because the sells table uses the same column.
func npcLootSourceLabel(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return ""
	case "dropped_by":
		return "Drop table"
	case "dropped_by+designed":
		return "Drop table and game data"
	case "designed":
		return "Game data"
	case "recorded":
		return "Recorded loot"
	case "vend":
		return "Vendor stock"
	case "vend+eg":
		return "Vendor stock and observed stock"
	case "eg":
		return "Observed stock"
	}
	return "Game data"
}

// npcLootRateLabel rewrites the internal "held" rate wording (and the
// dropped_by-only placeholder) to one plain label so no "no held drop rate"
// string leaks outside the provenance drawer on NPC pages.
func npcLootRateLabel(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "no held drop rate", "rate unknown":
		return "drop rate unknown"
	}
	return raw
}

// uniformSourceKey reports whether every row shares the same source key, and
// returns it. Used to drop a constant Source column from large loot/stock
// tables while keeping the label in the provenance drawer.
func uniformSourceKey(keys []string) (string, bool) {
	if len(keys) == 0 {
		return "", false
	}
	first := keys[0]
	if first == "" {
		return "", false
	}
	for _, k := range keys[1:] {
		if k != first {
			return "", false
		}
	}
	return first, true
}
