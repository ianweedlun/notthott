package apiv1

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/jackc/pgx/v5/pgxpool"
)

var flightDigitsRe = regexp.MustCompile(`^[0-9]{1,9}$`)

type flightTravelQuerier interface {
	QueryFlightDurations(ctx context.Context, q oracle2.FlightDurationsQuery) (oracle2.FlightDurationsResult, error)
}

type poolFlightQuerier struct {
	pool *pgxpool.Pool
}

func (p poolFlightQuerier) QueryFlightDurations(ctx context.Context, q oracle2.FlightDurationsQuery) (oracle2.FlightDurationsResult, error) {
	return oracle2.QueryFlightDurations(ctx, p.pool, q)
}

type flightTravelStoreKey struct{}

// WithFlightTravelStore attaches a hermetic flight durations querier (tests).
func WithFlightTravelStore(ctx context.Context, q flightTravelQuerier) context.Context {
	return context.WithValue(ctx, flightTravelStoreKey{}, q)
}

func resolveFlightTravelQuerier(ctx context.Context) flightTravelQuerier {
	if q, ok := ctx.Value(flightTravelStoreKey{}).(flightTravelQuerier); ok && q != nil {
		return q
	}
	pool := platform.PoolFromContext(ctx)
	if pool == nil {
		return nil
	}
	return poolFlightQuerier{pool: pool}
}

// flightDurationLabel renders seconds as e.g. "1m 18s" (or "45s", "1h 2m 3s").
func flightDurationLabel(seconds int) string {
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

func parseFlightNodeParam(raw string) (*int, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, true
	}
	if !flightDigitsRe.MatchString(s) {
		return nil, false
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < 1 {
		return nil, false
	}
	return &v, true
}

// handleFlightTravel serves GET /api/v1/travel/flights from the sidecar table
// using the server's existing pgx pool (injected via platform router context).
func handleFlightTravel(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	fromID, okFrom := parseFlightNodeParam(firstQuery(q, "from"))
	toID, okTo := parseFlightNodeParam(firstQuery(q, "to"))
	if !okFrom || !okTo {
		writeError(w, http.StatusBadRequest, "invalid_param", "from and to must be positive integer TaxiNode IDs (>= 1)")
		return
	}
	limit := 50
	if raw := strings.TrimSpace(firstQuery(q, "limit")); raw != "" {
		if !flightDigitsRe.MatchString(raw) {
			writeError(w, http.StatusBadRequest, "invalid_param", "limit must be an integer between 1 and 200")
			return
		}
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 200 {
			writeError(w, http.StatusBadRequest, "invalid_param", "limit must be an integer between 1 and 200")
			return
		}
		limit = v
	}
	offset := 0
	if raw := strings.TrimSpace(firstQuery(q, "offset")); raw != "" {
		if !flightDigitsRe.MatchString(raw) {
			writeError(w, http.StatusBadRequest, "invalid_param", "offset must be a non-negative integer")
			return
		}
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 {
			writeError(w, http.StatusBadRequest, "invalid_param", "offset must be a non-negative integer")
			return
		}
		offset = v
	}

	querier := resolveFlightTravelQuerier(r.Context())
	var res oracle2.FlightDurationsResult
	var err error
	if querier == nil {
		res = oracle2.FlightDurationsResult{Available: false, Reason: "database_pool_unavailable", Legs: []oracle2.FlightDurationLeg{}}
	} else {
		res, err = querier.QueryFlightDurations(r.Context(), oracle2.FlightDurationsQuery{
			From: fromID, To: toID, Limit: limit, Offset: offset,
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "query_failed", "flight duration lookup failed")
			return
		}
	}

	legs := make([]map[string]any, 0, len(res.Legs))
	for _, leg := range res.Legs {
		commit := leg.SourceCommit
		if commit == "" {
			commit = res.Meta.SourceCommit
		}
		layer := leg.Layer
		if layer == "" {
			layer = oracle2.FlightLayer
		}
		legs = append(legs, map[string]any{
			"from_node":      leg.FromNode,
			"from_name":      leg.FromName,
			"to_node":        leg.ToNode,
			"to_name":        leg.ToName,
			"seconds":        leg.Seconds,
			"duration_label": flightDurationLabel(leg.Seconds),
			"estimated":      leg.Estimated,
			"layer":          layer,
			"source":         oracle2.FlightSourceName,
			"source_commit":  commit,
			"license":        oracle2.FlightLicense,
			"from_url":       fmt.Sprintf("/travel/nodes/%d", leg.FromNode),
			"to_url":         fmt.Sprintf("/travel/nodes/%d", leg.ToNode),
		})
	}

	queryInfo := map[string]any{}
	if fromID != nil {
		queryInfo["from"] = *fromID
	}
	if toID != nil {
		queryInfo["to"] = *toID
	}

	payload := map[string]any{
		"available":     res.Available,
		"layer":         oracle2.FlightLayer,
		"source":        oracle2.FlightSourceName,
		"license":       oracle2.FlightLicense,
		"source_commit": res.Meta.SourceCommit,
		"source_url":    res.Meta.SourceURL,
		"input_sha256":  res.Meta.InputSHA256,
		"provenance": map[string]any{
			"layer":             oracle2.FlightLayer,
			"source":            oracle2.FlightSourceName,
			"license":           oracle2.FlightLicense,
			"source_commit":     res.Meta.SourceCommit,
			"source_url":        res.Meta.SourceURL,
			"input_sha256":      res.Meta.InputSHA256,
			"estimated":         false,
			"target_build_note": res.Meta.TargetBuildNote,
		},
		"query":  queryInfo,
		"count":  len(legs),
		"total":  res.Total,
		"limit":  limit,
		"offset": offset,
		"legs":   legs,
	}

	if !res.Available {
		reason := res.Reason
		if reason == "" {
			reason = "flight_durations_unavailable"
		}
		payload["status"] = "unavailable"
		payload["reason"] = reason
	} else if fromID != nil && toID != nil && len(legs) == 0 {
		// Honest direct-leg miss: never invent a non-stop flight time.
		payload["status"] = "not_found"
		payload["reason"] = "no_measured_flight_time"
	} else {
		payload["status"] = "ok"
	}

	writeJSON(w, http.StatusOK, payload)
}
