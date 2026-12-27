package askengine

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

const flightDeparturesIntent = "flight.departures"

var flightDeparturesPattern = regexpMustCompile(`(?i)^(?:where can (?:i|we) fly from|flights from|flight paths from)\s+(.+?)\??$`)

func flightDeparturePlace(text string) string {
	if m := flightDeparturesPattern.FindStringSubmatch(strings.TrimSpace(text)); m != nil {
		return strings.TrimSpace(m[1])
	}
	return ""
}

func flightDeparturesAnswer(ctx context.Context, store Store, place string) Response {
	resp := Response{Intent: flightDeparturesIntent, Status: "clarify", Reason: "route_layer_unavailable"}
	s, ok := store.(*Oracle2Store)
	if !ok || s.pool == nil {
		return resp
	}
	// Use the same node names as pgTaxiGraph, without reading the geometry.
	rows, err := s.pool.Query(ctx, `
SELECT entity_id, value_json #>> '{}', layer, COALESCE(target_build, ''), COALESCE(source, '')
  FROM public.v_field_provenance
 WHERE kind = 'taxi_node' AND property = 'node_name'
 ORDER BY entity_id, layer, source`)
	if err != nil {
		return Response{Intent: flightDeparturesIntent, Status: "error", Reason: err.Error()}
	}
	defer rows.Close()
	layers := newLayerSet()
	nodes := map[int64]taxiNode{}
	for rows.Next() {
		var id string
		var name *string
		var layer, build, source string
		if err := rows.Scan(&id, &name, &layer, &build, &source); err != nil {
			return Response{Intent: flightDeparturesIntent, Status: "error", Reason: err.Error()}
		}
		if n, err := strconv.ParseInt(id, 10, 64); err == nil && name != nil {
			nodes[n] = taxiNode{ID: n, Name: *name}
			layers.add(layer, build, source)
		}
	}
	if err := rows.Err(); err != nil {
		return Response{Intent: flightDeparturesIntent, Status: "error", Reason: err.Error()}
	}
	rows.Close()
	if len(nodes) == 0 {
		return resp
	}

	origin, hits, found := resolveTaxiPlace(nodes, place)
	if !found {
		if len(hits) > 1 {
			cands := make([]mapCandidate, 0, len(hits))
			for _, n := range hits {
				cands = append(cands, mapCandidate{Kind: "taxi_node", ID: n.ID, Name: n.Name})
			}
			resp = *candidatesResponse(flightDeparturesIntent, "route_place_ambiguous", cands)
			for i, n := range hits {
				href := fmt.Sprintf("/travel/nodes/%d", n.ID)
				resp.Candidates[i].Href = href
				resp.Entities[i].Href = href
			}
		} else {
			resp.Status, resp.Reason = "not_found", "route_place_not_found"
		}
		resp.Layers = layers.refs()
		return resp
	}

	// Count recorded paths like /travel/nodes/{id}, not just the subset with
	// geometry that route_flight can draw. A missing fare is not zero copper.
	paths, err := s.pool.Query(ctx, `
SELECT f.entity_id::bigint, (t.value_json #>> '{}')::bigint, (c.value_json #>> '{}')::bigint,
       f.layer, COALESCE(f.target_build, ''), COALESCE(f.source, ''),
       COALESCE(t.layer, ''), COALESCE(t.target_build, ''), COALESCE(t.source, ''),
       COALESCE(c.layer, ''), COALESCE(c.target_build, ''), COALESCE(c.source, '')
  FROM public.v_field_provenance f
  LEFT JOIN public.v_field_provenance t ON t.kind = f.kind AND t.entity_id = f.entity_id AND t.property = 'to_node'
  LEFT JOIN public.v_field_provenance c ON c.kind = f.kind AND c.entity_id = f.entity_id AND c.property = 'cost'
 WHERE f.kind = 'taxi_path' AND f.property = 'from_node' AND f.value_json #>> '{}' = $1
 ORDER BY f.entity_id::bigint`, strconv.FormatInt(origin.ID, 10))
	if err != nil {
		return Response{Intent: flightDeparturesIntent, Status: "error", Reason: err.Error()}
	}
	defer paths.Close()
	view := &ViewPayload{Kind: flightDeparturesIntent}
	for paths.Next() {
		var id int64
		var to, fare *int64
		var fLayer, fBuild, fSource, tLayer, tBuild, tSource, cLayer, cBuild, cSource string
		if err := paths.Scan(&id, &to, &fare, &fLayer, &fBuild, &fSource, &tLayer, &tBuild, &tSource, &cLayer, &cBuild, &cSource); err != nil {
			return Response{Intent: flightDeparturesIntent, Status: "error", Reason: err.Error()}
		}
		layers.add(fLayer, fBuild, fSource)
		layers.add(tLayer, tBuild, tSource)
		layers.add(cLayer, cBuild, cSource)
		name := "Destination not recorded"
		if to != nil && nodes[*to].Name != "" {
			name = nodes[*to].Name
		}
		view.Rows = append(view.Rows, map[string]any{"path_id": id, "destination_id": to, "destination": name, "cost_copper": fare})
	}
	if err := paths.Err(); err != nil {
		return Response{Intent: flightDeparturesIntent, Status: "error", Reason: err.Error()}
	}
	count := len(view.Rows)
	view.TotalMatch, view.Cap = intPtr(count), count
	view.Provenance = layers.provenance()
	view.From = &ViewRouteEndpoint{TaxiNode: origin.ID, Name: origin.Name}
	return Response{
		Intent: flightDeparturesIntent, Status: "answered", View: view, Layers: layers.refs(), Provenance: view.Provenance,
		Entity: &Entity{Kind: "taxi_node", ID: origin.ID, Name: origin.Name},
	}
}

func flightDeparturesHeadline(resp Response) (string, string) {
	switch resp.Status {
	case "answered":
		if resp.View == nil || resp.View.From == nil {
			break
		}
		var names []string
		for _, row := range resp.View.Rows {
			names = append(names, exStr(row["destination"]))
		}
		sort.Strings(names)
		origin := resp.View.From
		main := fmt.Sprintf("%d outgoing routes from %s (flight point %d)", len(names), origin.Name, origin.TaxiNode)
		if len(names) == 0 {
			return main + ".", "No departures are recorded for this flight point."
		}
		return main + ": " + strings.Join(names, "; ") + ".", "These are direct routes listed for this flight point."
	case "not_found":
		return "No matching flight point is recorded.", "Try the flight point’s full name."
	case "ambiguous":
		return "More than one flight point matches.", "Try one of the full names below."
	case "clarify":
		return "Flight departures are not available.", "Flight point data is not available in this build."
	case "error":
		return "Flight departures could not be loaded.", "Try again later."
	}
	return fallbackHeadline(resp)
}
