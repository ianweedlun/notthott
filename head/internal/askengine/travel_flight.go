package askengine

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	travelFlightIntent        = "travel.flight"
	travelFlightViewKind      = "travel_flight"
	travelFlightMeasuredLabel = "Measured flight time"
)

var (
	travelFlightPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^how\s+long\s+is\s+(?:the\s+|a\s+)?flight\s+from\s+(.+?)\s+to\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^how\s+long\s+does\s+it\s+take\s+to\s+fly\s+from\s+(.+?)\s+to\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^flight\s+(?:time|duration)\s+from\s+(.+?)\s+to\s+(.+?)\s*[?.!]*$`),
		regexp.MustCompile(`(?i)^flight\s+from\s+(.+?)\s+to\s+(.+?)\s*[?.!]*$`),
	}
	flightNodeNumRe = regexpMustCompile(`(?i)^(?:node\s+|#)?([0-9]{1,9})$`)
)

func parseTravelFlight(text string) (string, string, bool) {
	text = strings.TrimSpace(text)
	for _, pat := range travelFlightPatterns {
		if m := pat.FindStringSubmatch(text); m != nil {
			fromQ := strings.TrimRight(strings.TrimSpace(m[1]), "?.!")
			toQ := strings.TrimRight(strings.TrimSpace(m[2]), "?.!")
			if fromQ != "" && toQ != "" {
				return fromQ, toQ, true
			}
		}
	}
	return "", "", false
}

type flightNodeEntry struct {
	ID   int64
	Name string
}

func travelFlightDurationLabel(seconds int) string {
	if seconds < 0 {
		seconds = 0
	}
	h := seconds / 3600
	m := (seconds % 3600) / 60
	s := seconds % 60
	if h > 0 {
		return fmt.Sprintf("%dh %dm %ds", h, m, s)
	}
	if m > 0 {
		return fmt.Sprintf("%dm %ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}

func flightNodeHead(name string) string {
	return strings.TrimSpace(strings.SplitN(name, ",", 2)[0])
}

// resolveTravelFlightNode resolves a town/node name or numeric node id against
// distinct nodes present in flight_durations. Returns status "found",
// "ambiguous", or "unknown"; ambiguous candidates are sorted by node ID.
func resolveTravelFlightNode(nodes []flightNodeEntry, frag string) (flightNodeEntry, string, []flightNodeEntry) {
	frag = strings.TrimRight(strings.TrimSpace(frag), "?.!")
	if frag == "" {
		return flightNodeEntry{}, "unknown", nil
	}
	sorted := append([]flightNodeEntry(nil), nodes...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].ID != sorted[j].ID {
			return sorted[i].ID < sorted[j].ID
		}
		return sorted[i].Name < sorted[j].Name
	})

	pick := func(match func(flightNodeEntry) bool) (flightNodeEntry, string, []flightNodeEntry) {
		byID := map[int64]flightNodeEntry{}
		for _, n := range sorted {
			if match(n) {
				if _, ok := byID[n.ID]; !ok {
					byID[n.ID] = n
				}
			}
		}
		var ids []int64
		for id := range byID {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		if len(ids) == 1 {
			return byID[ids[0]], "found", nil
		}
		if len(ids) > 1 {
			out := make([]flightNodeEntry, 0, len(ids))
			for _, id := range ids {
				out = append(out, byID[id])
			}
			return flightNodeEntry{}, "ambiguous", out
		}
		return flightNodeEntry{}, "", nil
	}

	if m := flightNodeNumRe.FindStringSubmatch(frag); m != nil {
		want, err := strconv.ParseInt(m[1], 10, 64)
		if err == nil && want > 0 {
			if entry, st, _ := pick(func(n flightNodeEntry) bool { return n.ID == want }); st == "found" {
				return entry, "found", nil
			}
		}
		return flightNodeEntry{}, "unknown", nil
	}

	key := strings.ToLower(frag)
	tiers := []func(flightNodeEntry) bool{
		func(n flightNodeEntry) bool { return strings.ToLower(n.Name) == key },
		func(n flightNodeEntry) bool { return strings.ToLower(flightNodeHead(n.Name)) == key },
	}
	if len(key) >= 2 {
		tiers = append(tiers, func(n flightNodeEntry) bool { return strings.HasPrefix(strings.ToLower(flightNodeHead(n.Name)), key) })
	}
	for _, match := range tiers {
		if entry, st, cands := pick(match); st != "" {
			return entry, st, cands
		}
	}
	return flightNodeEntry{}, "unknown", nil
}

type travelFlightDeps struct {
	nodes func(ctx context.Context) ([]flightNodeEntry, error)
	leg   func(ctx context.Context, fromID, toID int) (oracle2.FlightDurationsResult, error)
}

var errTravelFlightTableMissing = errors.New("flight_durations table missing")

func defaultTravelFlightDeps(pool *pgxpool.Pool) travelFlightDeps {
	return travelFlightDeps{
		nodes: func(ctx context.Context) ([]flightNodeEntry, error) {
			rows, err := pool.Query(ctx, `
SELECT from_node AS node_id, from_name AS node_name FROM public.flight_durations
UNION
SELECT to_node AS node_id, to_name AS node_name FROM public.flight_durations`)
			if err != nil {
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) && pgErr.Code == "42P01" {
					return nil, errTravelFlightTableMissing
				}
				return nil, err
			}
			defer rows.Close()
			var out []flightNodeEntry
			for rows.Next() {
				var e flightNodeEntry
				if err := rows.Scan(&e.ID, &e.Name); err != nil {
					return nil, err
				}
				out = append(out, e)
			}
			if err := rows.Err(); err != nil {
				return nil, err
			}
			return out, nil
		},
		leg: func(ctx context.Context, fromID, toID int) (oracle2.FlightDurationsResult, error) {
			return oracle2.QueryFlightDurations(ctx, pool, oracle2.FlightDurationsQuery{From: &fromID, To: &toID, Limit: 1})
		},
	}
}

func travelFlightLayerRefs() (*layerSet, []string) {
	ls := newLayerSet()
	ls.add(oracle2.FlightLayer, "", oracle2.FlightSourceName)
	return ls, ls.provenance()
}

func travelFlightAnswer(ctx context.Context, store Store, fromQ, toQ string) Response {
	s, ok := store.(*Oracle2Store)
	if !ok || s.pool == nil {
		return travelFlightUnavailableResponse()
	}
	resp := travelFlightAnswerWithDeps(ctx, fromQ, toQ, defaultTravelFlightDeps(s.pool))
	// Populate Build from a briefly memoized QueryBuildMeta read so Ask skips its
	// own uncached MAX/COUNT statements scan (byte-identical resp.Build string).
	if b := flightTargetBuild(ctx, s.pool); b != "" {
		resp.Build = b
	}
	return resp
}

var travelFlightBuildMemo struct {
	sync.Mutex
	pool   *pgxpool.Pool
	target string
	at     time.Time
}

func flightTargetBuild(ctx context.Context, pool *pgxpool.Pool) string {
	travelFlightBuildMemo.Lock()
	defer travelFlightBuildMemo.Unlock()
	if travelFlightBuildMemo.pool == pool && time.Since(travelFlightBuildMemo.at) < 5*time.Second {
		return travelFlightBuildMemo.target
	}
	meta, err := oracle2.QueryBuildMeta(ctx, pool)
	if err != nil {
		return ""
	}
	travelFlightBuildMemo.pool = pool
	travelFlightBuildMemo.target = meta.TargetBuild
	travelFlightBuildMemo.at = time.Now()
	return meta.TargetBuild
}

func travelFlightUnavailableResponse() Response {
	ls, prov := travelFlightLayerRefs()
	return Response{
		Intent: travelFlightIntent, Status: "clarify", Reason: "flight_duration_layer_unavailable",
		Layers: ls.refs(), Provenance: prov,
	}
}

func travelFlightAnswerWithDeps(ctx context.Context, fromQ, toQ string, deps travelFlightDeps) Response {
	ls, prov := travelFlightLayerRefs()
	nodes, err := deps.nodes(ctx)
	if err != nil {
		if errors.Is(err, errTravelFlightTableMissing) {
			return travelFlightUnavailableResponse()
		}
		return Response{Intent: travelFlightIntent, Status: "error", Reason: err.Error(), Layers: ls.refs(), Provenance: prov}
	}
	if len(nodes) == 0 {
		return travelFlightUnavailableResponse()
	}

	fromNode, fromSt, fromCands := resolveTravelFlightNode(nodes, fromQ)
	toNode, toSt, toCands := resolveTravelFlightNode(nodes, toQ)
	for _, c := range []struct {
		st    string
		cands []flightNodeEntry
	}{{fromSt, fromCands}, {toSt, toCands}} {
		if c.st == "ambiguous" {
			mcs := make([]mapCandidate, 0, len(c.cands))
			for _, n := range c.cands {
				mcs = append(mcs, mapCandidate{Kind: "taxi_node", ID: n.ID, Name: n.Name})
			}
			resp := *candidatesResponse(travelFlightIntent, "flight_node_ambiguous", mcs)
			for i, n := range c.cands {
				href := fmt.Sprintf("/travel/nodes/%d", n.ID)
				resp.Candidates[i].Href = href
				resp.Entities[i].Href = href
			}
			resp.Layers, resp.Provenance = ls.refs(), prov
			return resp
		}
	}
	if fromSt != "found" || toSt != "found" {
		return Response{
			Intent: travelFlightIntent, Status: "not_found", Reason: "unknown_flight_node",
			Layers: ls.refs(), Provenance: prov,
		}
	}

	res, err := deps.leg(ctx, int(fromNode.ID), int(toNode.ID))
	if err != nil {
		return Response{Intent: travelFlightIntent, Status: "error", Reason: err.Error(), Layers: ls.refs(), Provenance: prov}
	}
	if !res.Available {
		return travelFlightUnavailableResponse()
	}
	var found *oracle2.FlightDurationLeg
	for i := range res.Legs {
		leg := &res.Legs[i]
		if leg.FromNode == int(fromNode.ID) && leg.ToNode == int(toNode.ID) && !leg.Estimated && leg.Layer == oracle2.FlightLayer {
			found = leg
			break
		}
	}
	if found == nil {
		return Response{
			Intent: travelFlightIntent, Status: "not_found", Reason: "flight_time_not_recorded",
			Layers: ls.refs(), Provenance: prov,
		}
	}

	label := travelFlightDurationLabel(found.Seconds)
	shortCommit := res.Meta.SourceCommit
	if shortCommit == "" {
		shortCommit = found.SourceCommit
	}
	if len(shortCommit) > 7 {
		shortCommit = shortCommit[:7]
	}
	license := res.Meta.License
	if license == "" {
		license = oracle2.FlightLicense
	}
	fromName, toName := found.FromName, found.ToName
	if fromName == "" {
		fromName = fromNode.Name
	}
	if toName == "" {
		toName = toNode.Name
	}
	secCopy, fromIDCopy, toIDCopy, estCopy := found.Seconds, int(fromNode.ID), int(toNode.ID), false
	capN, total := 1, 1
	viewProv := []string{oracle2.FlightLayer, fmt.Sprintf("InFlight %s (%s)", shortCommit, license)}

	ls.add(found.Layer, "", fmt.Sprintf("%s %s (%s)", oracle2.FlightSourceName, shortCommit, license))
	return Response{
		Intent: travelFlightIntent,
		Status: "answered",
		Fields: map[string]any{
			"seconds":        found.Seconds,
			"duration_label": label,
			"from_node":      fromIDCopy,
			"to_node":        toIDCopy,
		},
		View: &ViewPayload{
			Kind:       travelFlightViewKind,
			Alt:        fmt.Sprintf("%s %s: %s to %s", travelFlightMeasuredLabel, label, fromName, toName),
			TotalMatch: &total,
			Cap:        capN,
			Provenance: viewProv,
			Rows: []map[string]any{{
				"from_node": fromIDCopy, "to_node": toIDCopy,
				"from_name": fromName, "to_name": toName,
				"seconds": found.Seconds, "duration_label": label,
				"estimated": false, "label": travelFlightMeasuredLabel,
			}},
			Seconds:       &secCopy,
			DurationLabel: label,
			FromNodeID:    &fromIDCopy,
			ToNodeID:      &toIDCopy,
			FromName:      fromName,
			ToName:        toName,
			Estimated:     &estCopy,
			Layer:         found.Layer,
			SourceCommit:  shortCommit,
			License:       license,
		},
		Layers:     ls.refs(),
		Provenance: []string{oracle2.FlightLayer},
	}
}

func travelFlightHeadline(resp Response) (string, string) {
	switch resp.Status {
	case "answered":
		if v := resp.View; v != nil && v.Seconds != nil {
			return fmt.Sprintf("%s: %s from %s to %s", travelFlightMeasuredLabel, v.DurationLabel, v.FromName, v.ToName),
				fmt.Sprintf("Direct flight from %s to %s takes %s (%d seconds); %s, layer %s (InFlight pin %s, %s).",
					v.FromName, v.ToName, v.DurationLabel, *v.Seconds, travelFlightMeasuredLabel, v.Layer, v.SourceCommit, v.License)
		}
	case "not_found":
		switch resp.Reason {
		case "flight_time_not_recorded":
			return "No measured flight time held for that leg",
				"No measured flight time held for that leg in the direct InFlight records; estimated or multi-hop times are not substituted."
		case "unknown_flight_node":
			return "No measured flight time held for that leg",
				"No measured flight time held for that leg because a flight point is not in the recorded node list; check the town or node name."
		}
	case "ambiguous":
		return "More than one flight node matches that name.", "Choose a specific flight point from the matching nodes below."
	case "clarify":
		return "Measured flight times are not available.", "The InFlight flight-duration layer is not loaded for this database."
	case "error":
		return "Flight duration could not be loaded.", "Try again later."
	}
	return fallbackHeadline(resp)
}
