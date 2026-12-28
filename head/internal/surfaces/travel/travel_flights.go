package travel

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
)

const (
	measuredFlightsUnavailableNote = "Measured flight times data not loaded"
	measuredFlightsEmptyNote       = "No measured flight times held for departures from this node"
	measuredFlightsDefaultURL      = "https://github.com/LudiusMaximus/InFlight"
	measuredFlightsCommitShortLen  = 7
)

// MeasuredFlightRowVM is one measured outgoing InFlight leg rendered on a node page.
type MeasuredFlightRowVM struct {
	ToNode   string
	ToName   string
	Href     string
	LinkText string
	Duration string
	Seconds  string
	Layer    string
}

// MeasuredFlightsVM backs the "Measured flight times" section on node detail pages.
type MeasuredFlightsVM struct {
	Available         bool
	Legs              []MeasuredFlightRowVM
	Layer             string
	SourceURL         string
	License           string
	SourceCommitShort string
}

// formatFlightDuration formats seconds identically to the flight travel API's
// duration_label ("1m 18s", "45s", or "1h 2m 3s") so HTML and JSON never diverge.
func formatFlightDuration(seconds int) string {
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

// buildMeasuredFlightsVM maps queried flight-duration rows into a pure view model.
// Legs are sorted by destination name (case-insensitive, then ToNode ascending);
// estimated rows are excluded so only community-measured times are ever shown.
func buildMeasuredFlightsVM(res oracle2.FlightDurationsResult, nodesByID map[string]NodeRecord) MeasuredFlightsVM {
	vm := MeasuredFlightsVM{
		Available: res.Available,
		Layer:     res.Meta.Layer,
		SourceURL: res.Meta.SourceURL,
		License:   res.Meta.License,
	}
	if vm.Layer == "" {
		vm.Layer = oracle2.FlightLayer
	}
	if vm.SourceURL == "" {
		vm.SourceURL = measuredFlightsDefaultURL
	}
	if vm.License == "" {
		vm.License = oracle2.FlightLicense
	}
	commit := res.Meta.SourceCommit
	if commit == "" {
		for _, leg := range res.Legs {
			if leg.SourceCommit != "" {
				commit = leg.SourceCommit
				break
			}
		}
	}
	if commit != "" {
		if len(commit) > measuredFlightsCommitShortLen {
			vm.SourceCommitShort = commit[:measuredFlightsCommitShortLen]
		} else {
			vm.SourceCommitShort = commit
		}
	}
	if !res.Available {
		return vm
	}

	measured := make([]oracle2.FlightDurationLeg, 0, len(res.Legs))
	for _, leg := range res.Legs {
		if leg.Estimated {
			continue
		}
		measured = append(measured, leg)
	}
	sort.SliceStable(measured, func(i, j int) bool {
		ni := strings.ToLower(measured[i].ToName)
		nj := strings.ToLower(measured[j].ToName)
		if ni != nj {
			return ni < nj
		}
		if measured[i].ToName != measured[j].ToName {
			return measured[i].ToName < measured[j].ToName
		}
		return measured[i].ToNode < measured[j].ToNode
	})
	vm.Legs = make([]MeasuredFlightRowVM, 0, len(measured))
	for _, leg := range measured {
		toID := strconv.Itoa(leg.ToNode)
		name := leg.ToName
		if n, ok := nodesByID[toID]; ok && n.Name != "" {
			name = n.Name
		}
		if name == "" {
			name = "Flight point " + toID
		}
		layer := leg.Layer
		if layer == "" {
			layer = vm.Layer
		}
		vm.Legs = append(vm.Legs, MeasuredFlightRowVM{
			ToNode:   toID,
			ToName:   name,
			Href:     "/travel/nodes/" + toID,
			LinkText: render.BracketName(name),
			Duration: formatFlightDuration(leg.Seconds),
			Seconds:  strconv.Itoa(leg.Seconds),
			Layer:    layer,
		})
	}
	return vm
}

// loadMeasuredFlightsVM queries all measured outgoing legs for one node in a single
// bounded pool call using the request's existing pgx pool. A missing pool, missing
// sidecar table, or query error degrades to the neutral unavailable note and never
// fails the node page.
func loadMeasuredFlightsVM(ctx context.Context, fromNode int64, nodes []NodeRecord) MeasuredFlightsVM {
	nodesByID := make(map[string]NodeRecord, len(nodes))
	for _, n := range nodes {
		nodesByID[n.ID] = n
	}
	pool := platform.PoolFromContext(ctx)
	if pool == nil || fromNode <= 0 || fromNode > math.MaxInt {
		return buildMeasuredFlightsVM(oracle2.FlightDurationsResult{Available: false}, nodesByID)
	}
	from := int(fromNode)
	res, err := oracle2.QueryFlightDurations(ctx, pool, oracle2.FlightDurationsQuery{From: &from, Limit: 200})
	if err != nil {
		return buildMeasuredFlightsVM(oracle2.FlightDurationsResult{Available: false}, nodesByID)
	}
	return buildMeasuredFlightsVM(res, nodesByID)
}
