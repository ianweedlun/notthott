package apiv1

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/surfaces/mounts"
	"github.com/ianweedlun/notthott/head/internal/surfaces/pets"
	"github.com/ianweedlun/notthott/head/internal/surfaces/titles"
)

const (
	mountSpeedDerivationNote = "Derived from Mount.MountTypeID through MountType.Capability_0 -> MountCapability.ModSpellAuraID -> SpellEffect (EffectAura 32) EffectBasePointsF on the pinned client export; NOT a stored statement."
	mountSourceTextNote      = "Client Mount.SourceText_lang is an explicit empty string for all 144 mounts in build 1.60.1.71619; acquisition source text is not recorded in the export and is never fabricated."
	titleTemplateNote        = "The literal %s is the client CharTitles character-name placeholder in CharTitles.Name_lang, preserved verbatim and never substituted with an invented name."
	titleHowToEarnNote       = "How to earn is not recorded in the pinned client export (CharTitles on build 1.60.1.71619 holds no quest, achievement, or unlock column); no unlock source is invented."
	petFoodLabelsNote        = "Client export records only the raw CreatureFamily.PetFoodMask integer bitmask (diet_mask); food-bit label names are NOT held in the export and are never invented."
)

// collectionWindow parses the shared optional q/limit/offset window. Default
// (no limit) returns the full small list so count == total == unfiltered size.
func collectionWindow(r *http.Request) (q string, limit, offset int, errMsg string) {
	vals := r.URL.Query()
	q = strings.TrimSpace(vals.Get("q"))
	if raw := strings.TrimSpace(vals.Get("limit")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 500 {
			return "", 0, 0, "limit must be an integer between 1 and 500"
		}
		limit = v
	}
	if raw := strings.TrimSpace(vals.Get("offset")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 {
			return "", 0, 0, "offset must be a non-negative integer"
		}
		offset = v
	}
	return q, limit, offset, ""
}

func windowSlice[T any](items []T, limit, offset int) []T {
	if offset > len(items) {
		return items[len(items):]
	}
	items = items[offset:]
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items
}

func intIDOrString(id string) any {
	if v, err := strconv.ParseInt(id, 10, 64); err == nil {
		return v
	}
	return id
}

func orNullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func handleMountsAPI(w http.ResponseWriter, r *http.Request) {
	q, limit, offset, errMsg := collectionWindow(r)
	if errMsg != "" {
		writeError(w, http.StatusBadRequest, "invalid_param", errMsg)
		return
	}
	rows, build, err := mounts.LoadForAPI(r.Context())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "mount records unavailable")
		return
	}
	qLower := strings.ToLower(q)
	filtered := make([]mounts.APIMountRow, 0, len(rows))
	for _, row := range rows {
		if qLower != "" && !strings.Contains(strings.ToLower(row.Name), qLower) {
			continue
		}
		filtered = append(filtered, row)
	}
	windowed := windowSlice(filtered, limit, offset)
	results := make([]map[string]any, 0, len(windowed))
	for _, row := range windowed {
		var iconID any
		if row.IconID > 0 {
			iconID = row.IconID
		}
		var speedPct, speedAltPct any
		if row.HasSpeed {
			speedPct = row.SpeedPrimary
			if row.SpeedAlt > 0 && row.SpeedAlt != row.SpeedPrimary {
				speedAltPct = row.SpeedAlt
			}
		}
		speedNote := mountSpeedDerivationNote
		if !row.HasSpeed {
			speedNote = "No derived speed is available for this mount's MountTypeID; speed is never guessed."
		}
		results = append(results, map[string]any{
			"id":                intIDOrString(row.ID),
			"name":              row.Name,
			"name_recorded":     row.NameRecorded,
			"icon_id":           iconID,
			"has_icon":          row.HasIcon,
			"speed":             orNullString(row.SpeedText),
			"speed_percent":     speedPct,
			"speed_alt_percent": speedAltPct,
			"speed_derived":     true,
			"speed_note":        speedNote,
			"mount_type_id":     row.MountTypeID,
			"source_text":       row.SourceText,
			"layer":             row.Layer,
			"source":            row.Source,
			"build":             row.Build,
		})
	}
	filters := map[string]any{}
	if q != "" {
		filters["q"] = q
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"kind":    "mount",
		"total":   len(filtered),
		"count":   len(results),
		"filters": filters,
		"results": results,
		"mounts":  results,
		"provenance": map[string]any{
			"layer":                  "client",
			"build":                  build,
			"speed_derived":          true,
			"speed_note":             mountSpeedDerivationNote,
			"source_text_note":       mountSourceTextNote,
			"name_empty_count_all":   countMissingMountNames(rows),
			"source_text_empty_note": mountSourceTextNote,
		},
	})
}

func countMissingMountNames(rows []mounts.APIMountRow) int {
	n := 0
	for _, r := range rows {
		if !r.NameRecorded {
			n++
		}
	}
	return n
}

func handleTitlesAPI(w http.ResponseWriter, r *http.Request) {
	q, limit, offset, errMsg := collectionWindow(r)
	if errMsg != "" {
		writeError(w, http.StatusBadRequest, "invalid_param", errMsg)
		return
	}
	rows, build, err := titles.LoadForAPI(r.Context())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "title records unavailable")
		return
	}
	qLower := strings.ToLower(q)
	filtered := make([]titles.APITitleRow, 0, len(rows))
	for _, row := range rows {
		if qLower != "" && !strings.Contains(strings.ToLower(row.Name), qLower) {
			continue
		}
		filtered = append(filtered, row)
	}
	windowed := windowSlice(filtered, limit, offset)
	results := make([]map[string]any, 0, len(windowed))
	for _, row := range windowed {
		results = append(results, map[string]any{
			"id":                   intIDOrString(row.ID),
			"name":                 row.Name,
			"name_template_note":   titleTemplateNote,
			"how_to_earn_recorded": false,
			"how_to_earn_note":     titleHowToEarnNote,
			"layer":                row.Layer,
			"source":               row.Source,
			"build":                row.Build,
		})
	}
	filters := map[string]any{}
	if q != "" {
		filters["q"] = q
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"kind":    "title",
		"total":   len(filtered),
		"count":   len(results),
		"filters": filters,
		"results": results,
		"titles":  results,
		"provenance": map[string]any{
			"layer":                "client",
			"build":                build,
			"placeholder":          "%s",
			"name_template_note":   titleTemplateNote,
			"how_to_earn_recorded": false,
			"how_to_earn_note":     titleHowToEarnNote,
		},
	})
}

func handlePetFamiliesAPI(w http.ResponseWriter, r *http.Request) {
	q, limit, offset, errMsg := collectionWindow(r)
	if errMsg != "" {
		writeError(w, http.StatusBadRequest, "invalid_param", errMsg)
		return
	}
	rows, build, err := pets.LoadForAPI(r.Context())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "pet family records unavailable")
		return
	}
	qLower := strings.ToLower(q)
	filtered := make([]pets.APIFamilyRow, 0, len(rows))
	for _, row := range rows {
		if qLower != "" && !strings.Contains(strings.ToLower(row.Name), qLower) {
			continue
		}
		filtered = append(filtered, row)
	}
	windowed := windowSlice(filtered, limit, offset)
	results := make([]map[string]any, 0, len(windowed))
	for _, row := range windowed {
		var iconID any
		if row.HasIconStmt && row.IconFDID > 0 {
			iconID = row.IconFDID
		}
		results = append(results, map[string]any{
			"id":                   intIDOrString(row.ID),
			"name":                 row.Name,
			"diet_mask":            row.DietMask,
			"food_labels_recorded": false,
			"food_note":            petFoodLabelsNote,
			"icon_id":              iconID,
			"has_icon":             row.HasIcon,
			"layer":                row.Layer,
			"source":               row.Source,
			"build":                row.Build,
		})
	}
	filters := map[string]any{}
	if q != "" {
		filters["q"] = q
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"kind":     "creature_family",
		"total":    len(filtered),
		"count":    len(results),
		"filters":  filters,
		"results":  results,
		"families": results,
		"provenance": map[string]any{
			"layer":                "client",
			"build":                build,
			"food_labels_recorded": false,
			"food_note":            petFoodLabelsNote,
		},
	})
}
