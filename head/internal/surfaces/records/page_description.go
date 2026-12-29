package records

import (
	"strings"
	"unicode/utf8"
)

const maxMetaDescriptionRunes = 240

type descFieldSpec struct {
	prop     string
	mode     string // "value", "label_value", "label_colon_value", "link_value"
	maxRunes int
}

var excludedDescriptionProps = map[string]bool{
	"description":      true,
	"aura_description": true,
	"objective_text":   true,
	"bonuses":          true,
	"members":          true,
	"icon_id":          true,
	"name":             true,
	"title":            true,
}

func descSpecsForKind(kind string) []descFieldSpec {
	switch kind {
	case "item":
		return []descFieldSpec{
			{prop: "item_level", mode: "label_value", maxRunes: 60},
			{prop: "quality", mode: "value", maxRunes: 40},
			{prop: "inventory_type", mode: "value", maxRunes: 40},
			{prop: "required_level", mode: "label_value", maxRunes: 60},
			{prop: "allowable_class", mode: "value", maxRunes: 80},
		}
	case "spell":
		return []descFieldSpec{
			{prop: "power_cost", mode: "value", maxRunes: 60},
			{prop: "subtext", mode: "value", maxRunes: 40},
			{prop: "cast_time_ms", mode: "label_colon_value", maxRunes: 60},
			{prop: "cooldown_ms", mode: "label_colon_value", maxRunes: 60},
			{prop: "duration_ms", mode: "label_colon_value", maxRunes: 60},
		}
	case "quest":
		return []descFieldSpec{
			{prop: "level", mode: "label_value", maxRunes: 40},
			{prop: "min_level", mode: "label_value", maxRunes: 60},
			{prop: "side", mode: "value", maxRunes: 40},
			{prop: "zone_name", mode: "value", maxRunes: 60},
			{prop: "zone", mode: "link_value", maxRunes: 60},
		}
	case "npc":
		return []descFieldSpec{
			{prop: "level", mode: "label_value", maxRunes: 40},
			{prop: "subname", mode: "value", maxRunes: 60},
			{prop: "zone", mode: "link_value", maxRunes: 60},
			{prop: "zone_name", mode: "value", maxRunes: 60},
		}
	default:
		return []descFieldSpec{
			{prop: "level", mode: "label_value", maxRunes: 40},
			{prop: "type", mode: "value", maxRunes: 40},
			{prop: "zone", mode: "link_value", maxRunes: 60},
			{prop: "zone_name", mode: "value", maxRunes: 60},
		}
	}
}

// cleanDescriptionValue normalizes whitespace and rejects raw client tokens,
// JSON fragments, HTML markup, and overlong strings.
func cleanDescriptionValue(s string, maxRunes int) string {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return ""
	}
	if strings.ContainsAny(s, "${}<>") || strings.HasPrefix(s, "[") || strings.HasPrefix(s, `{"`) {
		return ""
	}
	if maxRunes > 0 && utf8.RuneCountInString(s) > maxRunes {
		return ""
	}
	return s
}

// recordMetaDescription builds a short plain-text share summary from formatted
// detail fields, or "" when no clean values exist (Shell then uses the default).
func recordMetaDescription(vm DetailViewModel) string {
	byProp := make(map[string]DetailField, len(vm.Fields))
	for _, f := range vm.Fields {
		if _, seen := byProp[f.Property]; !seen {
			byProp[f.Property] = f
		}
	}

	var parts []string
	seen := map[string]bool{}
	for _, spec := range descSpecsForKind(vm.Meta.Kind) {
		if len(parts) >= 4 {
			break
		}
		if excludedDescriptionProps[spec.prop] {
			continue
		}
		f, ok := byProp[spec.prop]
		if !ok || (f.Status != "" && f.Status != "present") {
			continue
		}
		raw := f.Text
		if spec.mode == "link_value" && len(f.Links) > 0 {
			raw = f.Links[0].Name
		}
		val := cleanDescriptionValue(raw, spec.maxRunes)
		if val == "" {
			continue
		}
		var piece string
		switch spec.mode {
		case "label_value":
			lbl := cleanDescriptionValue(f.Label, 40)
			if lbl == "" {
				piece = val
			} else {
				piece = lbl + " " + val
			}
		case "label_colon_value":
			lbl := cleanDescriptionValue(f.Label, 40)
			if lbl == "" {
				piece = val
			} else {
				piece = lbl + ": " + val
			}
		default:
			piece = val
		}
		key := strings.ToLower(piece)
		if seen[key] {
			continue
		}
		seen[key] = true
		parts = append(parts, piece)
	}

	if len(parts) == 0 {
		return ""
	}

	suffix := " · Notthott WoW: Forever"
	provParts := recordVersionLabels(
		cleanDescriptionValue(vm.TargetBuild, 64),
		cleanDescriptionValue(vm.SiteBuild, 64),
	)
	if len(provParts) > 0 {
		suffix = " · " + strings.Join(provParts, " · ") + suffix
	}

	out := strings.Join(parts, " · ") + suffix
	if utf8.RuneCountInString(out) <= maxMetaDescriptionRunes {
		return out
	}

	budget := maxMetaDescriptionRunes - utf8.RuneCountInString(suffix)
	var words []string
	used := 0
	for _, w := range strings.Fields(strings.Join(parts, " · ")) {
		wLen := utf8.RuneCountInString(w)
		need := wLen
		if len(words) > 0 {
			need++
		}
		if used+need > budget {
			break
		}
		words = append(words, w)
		used += need
	}
	trimmed := strings.TrimRight(strings.Join(words, " "), " ·")
	if trimmed == "" {
		return ""
	}
	return trimmed + suffix
}
