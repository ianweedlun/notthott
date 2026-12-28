package oracle2

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// FlightLayer is the provenance layer label for InFlight flight durations.
	FlightLayer = "world:inflight"
	// FlightSourceName is the upstream project label for leg provenance.
	FlightSourceName = "InFlight"
	// FlightLicense is the SPDX identifier of the InFlight dataset.
	FlightLicense = "MIT"
)

//go:embed migrations/002_flight_durations.sql
var FlightDurationsMigrationSQL string

// FlightDurationLeg is one measured direct flight duration from flight_durations.
type FlightDurationLeg struct {
	FromNode     int
	FromName     string
	ToNode       int
	ToName       string
	Seconds      int
	Estimated    bool
	Layer        string
	SourceCommit string
}

// FlightDurationsMeta is the source pin row from flight_duration_sources.
type FlightDurationsMeta struct {
	Layer           string
	SourceURL       string
	SourceCommit    string
	License         string
	InputSHA256     string
	PairCount       int
	TargetBuildNote string
}

// FlightDurationsQuery filters the sidecar table. Nil From/To mean unbounded on
// that endpoint; Limit is clamped to [1, 200] (default 50 when <= 0).
type FlightDurationsQuery struct {
	From   *int
	To     *int
	Limit  int
	Offset int
}

// FlightDurationsResult carries query output. Available=false means the sidecar
// table or its loaded source metadata is absent (honest unavailable, not an error).
type FlightDurationsResult struct {
	Available bool
	Reason    string
	Meta      FlightDurationsMeta
	Legs      []FlightDurationLeg
	Total     int64
}

func isUndefinedTableErr(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "42P01"
}

// QueryFlightDurations reads measured InFlight durations using the caller's pool
// (never opens a new pool). Missing table (42P01 / to_regclass NULL) or missing
// source metadata returns Available=false with a nil error rather than failing 500.
func QueryFlightDurations(ctx context.Context, pool *pgxpool.Pool, q FlightDurationsQuery) (FlightDurationsResult, error) {
	out := FlightDurationsResult{Legs: []FlightDurationLeg{}}
	if pool == nil {
		out.Reason = "database_pool_unavailable"
		return out, nil
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	offset := q.Offset
	if offset < 0 {
		offset = 0
	}

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	var tablesExist bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('public.flight_durations') IS NOT NULL AND to_regclass('public.flight_duration_sources') IS NOT NULL`).Scan(&tablesExist); err != nil {
		if isUndefinedTableErr(err) {
			out.Reason = "flight_durations_table_missing"
			return out, nil
		}
		return out, fmt.Errorf("check flight_durations regclass: %w", err)
	}
	if !tablesExist {
		out.Reason = "flight_durations_table_missing"
		return out, nil
	}

	err := pool.QueryRow(ctx, `
SELECT layer, source_url, source_commit, license, input_sha256, pair_count, target_build_note
  FROM public.flight_duration_sources
 WHERE layer = $1`, FlightLayer).Scan(
		&out.Meta.Layer, &out.Meta.SourceURL, &out.Meta.SourceCommit, &out.Meta.License,
		&out.Meta.InputSHA256, &out.Meta.PairCount, &out.Meta.TargetBuildNote)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || isUndefinedTableErr(err) {
			out.Reason = "flight_durations_not_loaded"
			return out, nil
		}
		return out, fmt.Errorf("read flight_duration_sources: %w", err)
	}

	var fromArg, toArg any
	if q.From != nil {
		fromArg = *q.From
	}
	if q.To != nil {
		toArg = *q.To
	}

	err = pool.QueryRow(ctx, `
SELECT count(*)
  FROM public.flight_durations
 WHERE ($1::int IS NULL OR from_node = $1)
   AND ($2::int IS NULL OR to_node = $2)`, fromArg, toArg).Scan(&out.Total)
	if err != nil {
		if isUndefinedTableErr(err) {
			out.Available = false
			out.Reason = "flight_durations_table_missing"
			return out, nil
		}
		return out, fmt.Errorf("count flight_durations: %w", err)
	}

	rows, err := pool.Query(ctx, `
SELECT from_node, from_name, to_node, to_name, seconds, estimated, layer, source_commit
  FROM public.flight_durations
 WHERE ($1::int IS NULL OR from_node = $1)
   AND ($2::int IS NULL OR to_node = $2)
 ORDER BY from_node ASC, to_node ASC
 LIMIT $3 OFFSET $4`, fromArg, toArg, limit, offset)
	if err != nil {
		if isUndefinedTableErr(err) {
			out.Available = false
			out.Reason = "flight_durations_table_missing"
			return out, nil
		}
		return out, fmt.Errorf("query flight_durations: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var leg FlightDurationLeg
		if err := rows.Scan(&leg.FromNode, &leg.FromName, &leg.ToNode, &leg.ToName, &leg.Seconds, &leg.Estimated, &leg.Layer, &leg.SourceCommit); err != nil {
			return out, fmt.Errorf("scan flight_durations row: %w", err)
		}
		out.Legs = append(out.Legs, leg)
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("iterate flight_durations: %w", err)
	}

	out.Available = true
	return out, nil
}
