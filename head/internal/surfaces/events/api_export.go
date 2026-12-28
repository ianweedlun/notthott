package events

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// APIFieldProv carries the per-property provenance columns for an event field.
type APIFieldProv struct {
	Layer          string
	Source         string
	TargetBuild    string
	Rank           string
	StatementCount int64
}

// APIEventRow is the plain data export of one world event (holiday statement
// kind) for read-only API consumers (GET /api/v1/events and /api/v1/events/{id}).
// It reuses the exact Querier data path and decode helpers as the HTML pages.
type APIEventRow struct {
	ID           string
	Name         string
	NameRecorded bool
	DisplayName  string
	Duration     int64
	DurationSet  bool
	Flags        int64
	FlagsSet     bool
	FlagsText    string
	DurationText string
	Layer        string
	Source       string
	Build        string
	Fields       map[string]any
	Provenance   map[string]APIFieldProv
}

func buildAPIEventRow(rec *EventRecord) APIEventRow {
	row := APIEventRow{
		ID:           rec.ID,
		Name:         rec.Name,
		NameRecorded: rec.Name != "",
		DisplayName:  displayName(rec.Name),
		FlagsSet:     rec.FlagsSet,
		Flags:        rec.Flags,
		FlagsText:    "No flags",
		DurationText: "Duration not recorded",
		Fields:       make(map[string]any, len(rec.Fields)),
		Provenance:   make(map[string]APIFieldProv, len(rec.Fields)),
	}
	if rec.DurationSet {
		if v, err := strconv.ParseInt(rec.Duration, 10, 64); err == nil {
			row.Duration = v
			row.DurationSet = true
		}
	}
	if dur := durationText(*rec); dur != "" {
		row.DurationText = "Duration " + dur
	}
	if rec.FlagsSet {
		row.FlagsText = decodeHolidayFlags(rec.Flags)
	}
	for _, f := range rec.Fields {
		var val any
		if err := json.Unmarshal([]byte(f.ValueJSON), &val); err == nil {
			row.Fields[f.Property] = val
		} else {
			row.Fields[f.Property] = f.ValueJSON
		}
		row.Provenance[f.Property] = APIFieldProv{
			Layer: f.Layer, Source: f.Source, TargetBuild: f.TargetBuild,
			Rank: f.Rank, StatementCount: f.StatementCount,
		}
	}
	layer, source, build := "", "", ""
	picked := false
	for _, f := range rec.Fields {
		if f.Property == "name" {
			layer, source, build = f.Layer, f.Source, f.TargetBuild
			picked = true
			break
		}
	}
	if !picked && len(rec.Fields) > 0 {
		layer, source, build = rec.Fields[0].Layer, rec.Fields[0].Source, rec.Fields[0].TargetBuild
	}
	row.Layer, row.Source, row.Build = layer, source, build
	return row
}

// LoadEventsForAPI loads all world events via the package's resolved Querier,
// using the same BuildMeta and Events calls as handleBrowse on /events.
func LoadEventsForAPI(ctx context.Context) ([]APIEventRow, oracle2.BuildMeta, error) {
	q, err := resolve(ctx)
	if err != nil {
		return nil, oracle2.BuildMeta{}, err
	}
	meta, err := q.BuildMeta(ctx)
	if err != nil {
		return nil, oracle2.BuildMeta{}, err
	}
	recs, err := q.Events(ctx)
	if err != nil {
		return nil, oracle2.BuildMeta{}, err
	}
	rows := make([]APIEventRow, 0, len(recs))
	for i := range recs {
		rows = append(rows, buildAPIEventRow(&recs[i]))
	}
	return rows, meta, nil
}

// LoadEventForAPI loads one world event by ID via the same Querier calls as
// handleDetail on /events/{id}. A missing event returns (nil, meta, nil).
func LoadEventForAPI(ctx context.Context, id string) (*APIEventRow, oracle2.BuildMeta, error) {
	q, err := resolve(ctx)
	if err != nil {
		return nil, oracle2.BuildMeta{}, err
	}
	meta, err := q.BuildMeta(ctx)
	if err != nil {
		return nil, oracle2.BuildMeta{}, err
	}
	rec, err := q.Event(ctx, id)
	if err != nil {
		return nil, meta, err
	}
	if rec == nil {
		return nil, meta, nil
	}
	row := buildAPIEventRow(rec)
	return &row, meta, nil
}
