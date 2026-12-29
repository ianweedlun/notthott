package apiv1

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
)

// Generalized read-only /api/v1/compare (and /api/v1/items/compare alias).
// Values come from the same statement-backed FieldProvenance rows and
// normalizeRecordFields projection as the single-record APIs, looked up by
// (kind, entity_id) on v_field_provenance. Existing Ask compare intents and
// projections are untouched.

const compareInvalidKindDetail = "kind must be one of: item, spell, quest, npc, object, zone, item-set (aliases: set, item_set)"

type compareFieldSpec struct {
	Key     string
	Label   string
	ProvKey string
}

func (f compareFieldSpec) provKey() string {
	if f.ProvKey != "" {
		return f.ProvKey
	}
	return f.Key
}

var compareFieldSpecs = map[string][]compareFieldSpec{
	"item": {
		{Key: "name", Label: "Name"},
		{Key: "item_level", Label: "Item level"},
		{Key: "required_level", Label: "Required level"},
		{Key: "quality_id", Label: "Quality", ProvKey: "quality"},
		{Key: "inventory_type", Label: "Inventory type"},
	},
	"spell": {
		{Key: "name", Label: "Name"},
		{Key: "subtext", Label: "Subtext"},
		{Key: "description", Label: "Description"},
		{Key: "aura_description", Label: "Aura description"},
	},
	"quest": {
		{Key: "title", Label: "Title"},
		{Key: "level", Label: "Level"},
		{Key: "min_level", Label: "Min level"},
		{Key: "side", Label: "Side"},
		{Key: "type", Label: "Type"},
		{Key: "zone_name", Label: "Zone"},
	},
	"npc": {
		{Key: "name", Label: "Name"},
		{Key: "subname", Label: "Subname"},
		{Key: "level", Label: "Level"},
		{Key: "zone_id", Label: "Zone ID", ProvKey: "zone"},
	},
	"object": {
		{Key: "name", Label: "Name"},
		{Key: "type", Label: "Type"},
		{Key: "zone_id", Label: "Zone ID", ProvKey: "zone"},
		{Key: "quest_ids", Label: "Quest IDs"},
	},
	"zone": {
		{Key: "name", Label: "Name"},
		{Key: "continent_uimap_name", Label: "Continent"},
		{Key: "uimap_name", Label: "Map name"},
		{Key: "uimap_id", Label: "UIMap ID"},
	},
	"item_set": {
		{Key: "name", Label: "Name"},
		{Key: "piece_count", Label: "Pieces in set", ProvKey: "members"},
		{Key: "required_skill", Label: "Required skill"},
		{Key: "required_skill_rank", Label: "Required skill rank"},
	},
}

var compareRecordBasePath = map[string]string{
	"item":     "/items/",
	"spell":    "/spells/",
	"quest":    "/quests/",
	"npc":      "/npcs/",
	"object":   "/objects/",
	"zone":     "/zones/",
	"item_set": "/item-sets/",
}

func canonicalCompareKind(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "item":
		return "item", true
	case "spell":
		return "spell", true
	case "quest":
		return "quest", true
	case "npc":
		return "npc", true
	case "object":
		return "object", true
	case "zone":
		return "zone", true
	case "item-set", "item_set", "set":
		return "item_set", true
	}
	return "", false
}

type CompareSide struct {
	ID      int64             `json:"id"`
	Kind    string            `json:"kind"`
	Found   bool              `json:"found"`
	Name    string            `json:"name"`
	Href    string            `json:"href"`
	Missing []string          `json:"missing"`
	Layers  map[string]string `json:"layers"`
}

type CompareRow struct {
	Field           string         `json:"field"`
	Label           string         `json:"label"`
	Left            any            `json:"left"`
	Right           any            `json:"right"`
	LeftText        string         `json:"left_text"`
	RightText       string         `json:"right_text"`
	MissingLeft     bool           `json:"missing_left"`
	MissingRight    bool           `json:"missing_right"`
	Same            bool           `json:"same"`
	LeftProvenance  map[string]any `json:"left_provenance"`
	RightProvenance map[string]any `json:"right_provenance"`
}

type CompareResult struct {
	Kind          string              `json:"kind"`
	RequestedKind string              `json:"requested_kind"`
	Status        string              `json:"status"`
	Error         string              `json:"error,omitempty"`
	A             int64               `json:"a"`
	B             int64               `json:"b"`
	Left          CompareSide         `json:"left"`
	Right         CompareSide         `json:"right"`
	Missing       map[string][]string `json:"missing"`
	Rows          []CompareRow        `json:"rows"`
	Build         map[string]any      `json:"build"`
}

type compareSideData struct {
	side   CompareSide
	fields map[string]any
	prov   map[string]any
}

func compareFieldValue(fields map[string]any, key string) (any, bool) {
	if fields == nil {
		return nil, false
	}
	if key == "piece_count" {
		members, ok := fields["members"]
		if !ok || members == nil {
			return nil, false
		}
		rv := reflect.ValueOf(members)
		if rv.Kind() != reflect.Slice {
			return nil, false
		}
		return rv.Len(), true
	}
	v, ok := fields[key]
	if !ok || v == nil {
		return nil, false
	}
	return v, true
}

func compareDisplayText(v any, present bool) string {
	if !present || v == nil {
		return "not recorded"
	}
	if s, ok := v.(string); ok {
		return s
	}
	if b, err := json.Marshal(v); err == nil {
		s := string(b)
		if len(s) > 160 {
			s = s[:157] + "..."
		}
		return s
	}
	return fmt.Sprint(v)
}

func compareValuesEqual(l, r any) bool {
	lb, lerr := json.Marshal(l)
	rb, rerr := json.Marshal(r)
	if lerr != nil || rerr != nil {
		return reflect.DeepEqual(l, r)
	}
	return string(lb) == string(rb)
}

func buildCompareResponse(kind, requestedKind string, aID, bID int64, leftRows, rightRows []oracle2.FieldRow, leftFound, rightFound bool, info BuildInfo) CompareResult {
	spec := compareFieldSpecs[kind]
	loadSide := func(id int64, rows []oracle2.FieldRow, found bool) compareSideData {
		missing := make([]string, 0, len(spec))
		layers := map[string]string{}
		name := ""
		href := compareRecordBasePath[kind] + strconv.FormatInt(id, 10)
		fields := map[string]any{}
		prov := map[string]any{}
		if found {
			fields, _, _ = normalizeRecordFields(kind, rows)
			prov = provenanceMap(rows, info)
			layers = observedLayers(rows)
			for _, k := range []string{"name", "title"} {
				if s, ok := fields[k].(string); ok && s != "" {
					name = s
					break
				}
			}
		} else {
			// A missing record is missing on every compared field; the lists
			// below are filled by the shared row loop so both lists stay exact.
			layers = map[string]string{}
		}
		return compareSideData{
			side:   CompareSide{ID: id, Kind: kind, Found: found, Name: name, Href: href, Missing: missing, Layers: layers},
			fields: fields,
			prov:   prov,
		}
	}

	l := loadSide(aID, leftRows, leftFound)
	r := loadSide(bID, rightRows, rightFound)
	rows := make([]CompareRow, 0, len(spec))
	anyMissing := false
	for _, f := range spec {
		lv, lok := compareFieldValue(l.fields, f.Key)
		rv, rok := compareFieldValue(r.fields, f.Key)
		if !lok {
			l.side.Missing = append(l.side.Missing, f.Key)
			anyMissing = true
		}
		if !rok {
			r.side.Missing = append(r.side.Missing, f.Key)
			anyMissing = true
		}
		var lp, rp map[string]any
		if lok {
			lp, _ = l.prov[f.provKey()].(map[string]any)
		}
		if rok {
			rp, _ = r.prov[f.provKey()].(map[string]any)
		}
		rows = append(rows, CompareRow{
			Field:           f.Key,
			Label:           f.Label,
			Left:            lv,
			Right:           rv,
			LeftText:        compareDisplayText(lv, lok),
			RightText:       compareDisplayText(rv, rok),
			MissingLeft:     !lok,
			MissingRight:    !rok,
			Same:            lok && rok && compareValuesEqual(lv, rv),
			LeftProvenance:  lp,
			RightProvenance: rp,
		})
	}

	status := "ok"
	httpStatusNotFound := !leftFound || !rightFound
	if httpStatusNotFound {
		status = "not_found"
	} else if anyMissing {
		status = "partial"
	}
	out := CompareResult{
		Kind:          kind,
		RequestedKind: requestedKind,
		Status:        status,
		A:             aID,
		B:             bID,
		Left:          l.side,
		Right:         r.side,
		Missing: map[string][]string{
			"left":  l.side.Missing,
			"right": r.side.Missing,
		},
		Rows:  rows,
		Build: buildBlock(info),
	}
	if httpStatusNotFound {
		out.Error = "record_not_found"
	}
	return out
}

func cleanSpellCompareDescriptionRows(out *CompareResult, aID, bID int64) {
	cleanSpellCompareTextRows(out, aID, bID, "description")
}

// cleanSpellCompareAuraDescriptionRows formats the spell aura_description row
// through the same shipped token pipeline as the record API
// (applySpellRecordBaseDescription now resolves $wN on aura_description), so the
// compare row's left/right values equal /api/v1/spells/{id}
// fields.aura_description. Only the aura_description row is touched.
func cleanSpellCompareAuraDescriptionRows(out *CompareResult, aID, bID int64) {
	cleanSpellCompareTextRows(out, aID, bID, "aura_description")
}

func cleanSpellCompareTextRows(out *CompareResult, aID, bID int64, field string) {
	for i := range out.Rows {
		row := &out.Rows[i]
		if row.Field != field {
			continue
		}
		cleanSide := func(id int64, v any, text *string, prov *map[string]any) any {
			raw, ok := v.(string)
			if !ok || raw == "" {
				return v
			}
			res := records.ComputeSpellDescriptionForID(strconv.FormatInt(id, 10), raw)
			if res.Text == "" {
				return v
			}
			*text = res.Text
			if *prov != nil {
				cp := make(map[string]any, len(*prov)+1)
				for k, pv := range *prov {
					cp[k] = pv
				}
				cp["raw_template"] = raw
				if res.Label != "" {
					cp["label"] = res.Label
					cp["note"] = res.Note
					cp["caveat"] = res.Note
				}
				*prov = cp
			}
			return res.Text
		}
		row.Left = cleanSide(aID, row.Left, &row.LeftText, &row.LeftProvenance)
		row.Right = cleanSide(bID, row.Right, &row.RightText, &row.RightProvenance)
		row.Same = !row.MissingLeft && !row.MissingRight && compareValuesEqual(row.Left, row.Right)
	}
}

func handleCompare(defaultKind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		store, ok := resolveStore(r.Context())
		if !ok {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
			return
		}
		q := r.URL.Query()
		rawKind := strings.TrimSpace(q.Get("kind"))
		if rawKind == "" {
			rawKind = defaultKind
		}
		kind, ok := canonicalCompareKind(rawKind)
		if !ok || rawKind == "" {
			writeError(w, http.StatusBadRequest, "invalid_kind", compareInvalidKindDetail)
			return
		}
		aID, aOK := parsePathID(q.Get("a"), 1)
		bID, bOK := parsePathID(q.Get("b"), 1)
		if !aOK || !bOK {
			writeError(w, http.StatusBadRequest, "invalid_id", "a and b must be integers >= 1")
			return
		}
		ctx := r.Context()
		info, err := store.BuildInfo(ctx)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
			return
		}
		loadRows := func(id int64) ([]oracle2.FieldRow, bool, bool) {
			entityStr := strconv.FormatInt(id, 10)
			exists, err := store.EntityExists(ctx, kind, entityStr)
			if err != nil {
				return nil, false, false
			}
			if !exists {
				return nil, false, true
			}
			rows, err := store.FieldProvenance(ctx, kind, entityStr)
			if err != nil {
				return nil, false, false
			}
			return rows, len(rows) > 0, true
		}
		leftRows, leftFound, lerr := loadRows(aID)
		if !lerr {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
			return
		}
		rightRows, rightFound, rerr := loadRows(bID)
		if !rerr {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
			return
		}
		out := buildCompareResponse(kind, rawKind, aID, bID, leftRows, rightRows, leftFound, rightFound, info)
		// Match applySpellRecordBaseDescription on live spell records so the
		// description and aura_description rows equal /api/v1/spells/{id} fields
		// (ruling 1A + $wN aura token follow-on). Fixture stores and every other
		// row stay untouched.
		if _, isLive := store.(livePGStore); isLive && kind == "spell" {
			cleanSpellCompareDescriptionRows(&out, aID, bID)
			cleanSpellCompareAuraDescriptionRows(&out, aID, bID)
		}
		status := http.StatusOK
		if out.Status == "not_found" {
			status = http.StatusNotFound
		}
		writeJSON(w, status, out)
	}
}
