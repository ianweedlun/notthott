package askengine

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

const (
	dungeonOverviewIntent = "dungeon.overview"
	dungeonBossesIntent   = "dungeon.bosses"
	dungeonEntranceIntent = "dungeon.entrance"
)

// queryDungeonTopic resolves an explicit-cue dungeon target (name or ID) and
// builds the requested dungeon.* response over QueryDungeonRecord data.
func (s *Oracle2Store) queryDungeonTopic(ctx context.Context, intent, target string) (*Response, error) {
	var dungeonCount int64
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM public.entities WHERE kind = 'dungeon'`).Scan(&dungeonCount); err != nil {
		return nil, err
	}
	if dungeonCount == 0 {
		return nil, ErrLayerUnavailable
	}

	frag := cleanDungeonTarget(target)
	var dungeonID int64
	if m := dungeonIDArgRe.FindStringSubmatch(frag); m != nil {
		if id, err := strconv.ParseInt(m[1], 10, 64); err == nil {
			dungeonID = id
		}
	}

	if dungeonID == 0 {
		matches, err := oracle2.QueryDungeonsMatching(ctx, s.pool, frag)
		if err != nil {
			return nil, err
		}
		if len(matches) == 0 {
			return &Response{
				Status: "not_found",
				Intent: intent,
				Reason: "dungeon_not_found",
			}, nil
		}
		if len(matches) > 1 {
			cands := make([]Candidate, 0, len(matches))
			for _, m := range matches {
				cands = append(cands, Candidate{
					Kind: "dungeon",
					ID:   m.ID,
					Name: m.Name,
					Href: kindHref("dungeon", m.ID),
				})
			}
			return &Response{
				Status:     "ambiguous",
				Intent:     intent,
				Reason:     "dungeon_ambiguous",
				Candidates: cands,
			}, nil
		}
		dungeonID = matches[0].ID
	}

	rec, err := oracle2.QueryDungeonRecord(ctx, s.pool, dungeonID)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return &Response{
			Status: "not_found",
			Intent: intent,
			Reason: "dungeon_not_found",
		}, nil
	}
	return buildDungeonTopicResponse(intent, rec), nil
}

// fieldPin returns the last-written provenance pin (layer, target_build, source)
// for a property on a DungeonRecord, matching QueryDungeonRecord's fold order.
func fieldPin(rec *oracle2.DungeonRecord, property string) (layer, build, source string, ok bool) {
	if rec == nil {
		return "", "", "", false
	}
	for _, f := range rec.Fields {
		if f.Property == property {
			layer, build, source, ok = f.Layer, f.TargetBuild, f.Source, true
		}
	}
	return
}

func layerRefsForProps(rec *oracle2.DungeonRecord, props ...string) ([]LayerRef, []string) {
	var layers []LayerRef
	var prov []string
	seen := map[string]bool{}
	for _, p := range props {
		layer, build, source, ok := fieldPin(rec, p)
		if !ok || layer == "" {
			continue
		}
		key := layer + "\x00" + build
		if seen[key] {
			continue
		}
		seen[key] = true
		layers = append(layers, LayerRef{Layer: layer, Build: build, Source: source})
		label := layer
		if build != "" {
			label += " (" + build + ")"
		}
		prov = append(prov, label)
	}
	if layers == nil {
		layers = []LayerRef{}
	}
	if prov == nil {
		prov = []string{}
	}
	return layers, prov
}

func cleanDungeonTarget(target string) string {
	t := strings.TrimSpace(strings.Trim(target, " ?.\""))
	t = strings.TrimSpace(strings.TrimSuffix(t, "'"))
	lower := strings.ToLower(t)
	for _, art := range []string{"the ", "a ", "an "} {
		if strings.HasPrefix(lower, art) {
			t = strings.TrimSpace(t[len(art):])
			break
		}
	}
	return t
}

func pctOfCoord(v float64) float64 {
	return math.Round(v*10000) / 100
}

func fmtCoord(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func buildDungeonBossRows(rec *oracle2.DungeonRecord) (rows []map[string]any, derivedCount, noMatchCount int) {
	rows = make([]map[string]any, 0, len(rec.Encounters))
	for _, e := range rec.Encounters {
		derived := e.Match == "derived_name_match"
		if derived {
			derivedCount++
		} else {
			noMatchCount++
		}
		row := map[string]any{
			"encounter_id": e.ID,
			"name":         e.Name,
			"match":        e.Match,
			"derived":      derived,
		}
		if e.BossNPC != nil {
			row["boss_npc_id"] = e.BossNPC.ID
			row["boss_npc_name"] = e.BossNPC.Name
			row["npc_href"] = kindHref("npc", e.BossNPC.ID)
		} else {
			row["boss_npc_id"] = nil
			row["boss_npc_name"] = nil
			row["npc_href"] = ""
		}
		if derived {
			row["note"] = "derived name match"
		} else {
			row["note"] = "client DungeonEncounter name; no NPC match recorded"
		}
		rows = append(rows, row)
	}
	return rows, derivedCount, noMatchCount
}

func zoneNotRecorded(rec *oracle2.DungeonRecord) bool {
	return rec.ZoneID == nil && strings.TrimSpace(rec.ZoneName) == ""
}

// buildDungeonTopicResponse builds a deterministic typed response for one of
// the explicit-cue dungeon.* intents from an already-loaded DungeonRecord.
func buildDungeonTopicResponse(intent string, rec *oracle2.DungeonRecord) *Response {
	entity := &Entity{Kind: "dungeon", ID: rec.ID, Name: rec.Name, Href: kindHref("dungeon", rec.ID)}
	switch intent {
	case dungeonBossesIntent:
		bossRows, derivedCount, noMatchCount := buildDungeonBossRows(rec)
		layers, prov := layerRefsForProps(rec, "encounters")
		total := len(bossRows)
		fields := map[string]any{
			"name":                rec.Name,
			"encounter_count":     int64(total),
			"derived_match_count": int64(derivedCount),
			"no_npc_match_count":  int64(noMatchCount),
		}
		status := "answered"
		var missing []string
		if total == 0 {
			status = "partial"
			missing = []string{"encounters"}
		}
		view := &ViewPayload{
			Kind:       "dungeon_bosses",
			Alt:        rec.Name + " bosses",
			TotalMatch: intPtr(total),
			Cap:        100,
			Rows:       bossRows,
			Provenance: prov,
			Gaps:       []GapEntry{},
		}
		return &Response{
			Status:  status,
			Intent:  intent,
			Entity:  entity,
			Fields:  fields,
			Missing: missing,
			View:    view,
			Layers:  layers,
		}

	case dungeonEntranceIntent:
		layers, prov := layerRefsForProps(rec, "entrance", "encounters", "min_level")
		gaps := []GapEntry{}
		fields := map[string]any{
			"name": rec.Name,
		}
		status := "answered"
		reason := ""
		var missing []string
		if zoneNotRecorded(rec) {
			fields["zone_name"] = nil
			fields["zone_status"] = "zone_not_recorded"
			gaps = append(gaps, GapEntry{Code: "zone_not_recorded"})
		} else {
			fields["zone_name"] = rec.ZoneName
		}
		if rec.MinLevel != nil {
			fields["min_level"] = *rec.MinLevel
		}
		if rec.MaxLevelSuggestion != nil {
			fields["max_level_suggestion"] = *rec.MaxLevelSuggestion
		}
		if rec.Entrance != nil {
			xp, yp := pctOfCoord(rec.Entrance.X), pctOfCoord(rec.Entrance.Y)
			fields["ui_map"] = rec.Entrance.UIMap
			fields["x"] = rec.Entrance.X
			fields["y"] = rec.Entrance.Y
			fields["x_percent"] = xp
			fields["y_percent"] = yp
			_, _, src, _ := fieldPin(rec, "entrance")
			if src != "" {
				fields["entrance_source"] = src
			}
		} else {
			status = "partial"
			reason = "entrance_not_recorded"
			missing = append(missing, "entrance")
		}
		row := map[string]any{}
		for k, v := range fields {
			row[k] = v
		}
		view := &ViewPayload{
			Kind:       "dungeon_entrance",
			Alt:        rec.Name + " entrance",
			TotalMatch: intPtr(1),
			Cap:        1,
			Rows:       []map[string]any{row},
			Provenance: prov,
			Gaps:       gaps,
		}
		return &Response{
			Status:  status,
			Intent:  intent,
			Reason:  reason,
			Entity:  entity,
			Fields:  fields,
			Missing: missing,
			View:    view,
			Layers:  layers,
		}

	default: // dungeon.overview
		layers, prov := layerRefsForProps(rec, "entrance", "encounters", "min_level", "instance_type")
		gaps := []GapEntry{}
		_, derivedCount, noMatchCount := buildDungeonBossRows(rec)
		fields := map[string]any{
			"name":                rec.Name,
			"instance_type":       rec.InstanceType,
			"encounter_count":     int64(len(rec.Encounters)),
			"derived_match_count": int64(derivedCount),
			"no_npc_match_count":  int64(noMatchCount),
		}
		if rec.MinLevel != nil {
			fields["min_level"] = *rec.MinLevel
		}
		if rec.MaxLevelSuggestion != nil {
			fields["max_level_suggestion"] = *rec.MaxLevelSuggestion
		}
		if rec.MaxPlayers != nil {
			fields["max_players"] = *rec.MaxPlayers
		}
		if zoneNotRecorded(rec) {
			fields["zone_name"] = nil
			fields["zone_status"] = "zone_not_recorded"
			gaps = append(gaps, GapEntry{Code: "zone_not_recorded"})
		} else {
			fields["zone_name"] = rec.ZoneName
		}
		if rec.Entrance != nil {
			fields["entrance_ui_map"] = rec.Entrance.UIMap
			fields["entrance_x"] = rec.Entrance.X
			fields["entrance_y"] = rec.Entrance.Y
		}
		overviewRow := map[string]any{}
		for k, v := range fields {
			overviewRow[k] = v
		}
		view := &ViewPayload{
			Kind:       "dungeon_overview",
			Alt:        rec.Name + " overview",
			TotalMatch: intPtr(1),
			Cap:        1,
			Rows:       []map[string]any{overviewRow},
			Provenance: prov,
			Gaps:       gaps,
		}
		return &Response{
			Status: "answered",
			Intent: intent,
			Entity: entity,
			Fields: fields,
			View:   view,
			Layers: layers,
		}
	}
}

func dungeonTopicHeadline(resp Response) (string, string) {
	name := ""
	if resp.Entity != nil {
		name = resp.Entity.Name
	}
	switch resp.Intent {
	case dungeonBossesIntent:
		switch resp.Status {
		case "ambiguous":
			return dungeonHeadline(resp)
		case "not_found":
			return "No such dungeon", fmt.Sprintf("No dungeon matches %q in the client tables. Reported, not guessed.", resp.Query)
		case "clarify":
			return "Dungeon layer unavailable", "The dungeon layer is not available in this build. Reason: " + resp.Reason + "."
		}
		total := valStr(resp.Fields, "encounter_count")
		derived := valStr(resp.Fields, "derived_match_count")
		noMatch := valStr(resp.Fields, "no_npc_match_count")
		main := fmt.Sprintf("%s: %s encounters (%s derived name matches, %s with no NPC match)", name, total, derived, noMatch)
		body := "Client DungeonEncounter names in client order; match basis labelled per row."
		if first, ok := firstUnmatchedBoss(resp); ok {
			body = fmt.Sprintf("Client order; %s has no NPC match recorded (name shown, not linked).", first)
		}
		return main, body

	case dungeonEntranceIntent:
		if resp.Status == "not_found" {
			return "No such dungeon", fmt.Sprintf("No dungeon matches %q in the client tables. Reported, not guessed.", resp.Query)
		}
		if resp.Status == "clarify" {
			return "Dungeon layer unavailable", "The dungeon layer is not available in this build. Reason: " + resp.Reason + "."
		}
		if resp.Fields["ui_map"] == nil {
			return name + ": entrance not recorded", "Entrance coordinates are not recorded in our data for this dungeon (missing: entrance). Reported, not guessed."
		}
		uiMap := valStr(resp.Fields, "ui_map")
		xp := valStr(resp.Fields, "x_percent")
		yp := valStr(resp.Fields, "y_percent")
		main := fmt.Sprintf("%s entrance: %s, %s (percent) on ui_map %s", name, xp, yp, uiMap)
		body := "Coordinates labelled percent; entrance layer pinned separately from client facts."
		if resp.Fields["zone_status"] == "zone_not_recorded" {
			body = "Zone not recorded in our data (zone_not_recorded; zone_name null)."
		}
		return main, body

	default: // dungeon.overview
		if resp.Status == "not_found" {
			return "No such dungeon", fmt.Sprintf("No dungeon matches %q in the client tables. Reported, not guessed.", resp.Query)
		}
		if resp.Status == "clarify" {
			return "Dungeon layer unavailable", "The dungeon layer is not available in this build. Reason: " + resp.Reason + "."
		}
		main := fmt.Sprintf("%s (%s): level %s–%s, %s encounters", name, valStr(resp.Fields, "instance_type"), valStr(resp.Fields, "min_level"), valStr(resp.Fields, "max_level_suggestion"), valStr(resp.Fields, "encounter_count"))
		body := fmt.Sprintf("%s derived boss matches, %s without NPC match.", valStr(resp.Fields, "derived_match_count"), valStr(resp.Fields, "no_npc_match_count"))
		if resp.Fields["zone_status"] == "zone_not_recorded" {
			body = fmt.Sprintf("%s derived, %s unmatched; zone_not_recorded.", valStr(resp.Fields, "derived_match_count"), valStr(resp.Fields, "no_npc_match_count"))
		}
		return main, body
	}
}

func provenanceSummary(resp Response) string {
	if len(resp.Provenance) > 0 {
		return strings.Join(resp.Provenance, "; ")
	}
	var parts []string
	for _, l := range resp.Layers {
		parts = append(parts, l.Layer+" ("+l.Build+")")
	}
	return strings.Join(parts, "; ")
}

func valStr(m map[string]any, k string) string {
	if m == nil || m[k] == nil {
		return "not recorded"
	}
	return fmt.Sprintf("%v", m[k])
}

func firstUnmatchedBoss(resp Response) (string, bool) {
	if resp.View == nil {
		return "", false
	}
	for _, r := range resp.View.Rows {
		if d, ok := r["derived"].(bool); ok && !d {
			if n, ok := r["name"].(string); ok {
				return n, true
			}
		}
	}
	return "", false
}
