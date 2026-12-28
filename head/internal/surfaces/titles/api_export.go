package titles

import (
	"context"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// APITitleRow is the plain data export of one title record for read-only API
// consumers (GET /api/v1/titles). Name is verbatim CharTitles.Name_lang (with
// the client "%s" placeholder preserved).
type APITitleRow struct {
	ID     string
	Name   string
	Layer  string
	Source string
	Build  string
}

// LoadForAPI loads all title records via the package's resolved Querier (the
// same pool/store dependency used by handleBrowse), without a new pool.
func LoadForAPI(ctx context.Context) ([]APITitleRow, string, error) {
	q, err := resolve(ctx)
	if err != nil {
		return nil, "", err
	}
	recs, err := q.Titles(ctx)
	if err != nil {
		return nil, "", err
	}
	rows := make([]APITitleRow, 0, len(recs))
	build := ""
	for _, rec := range recs {
		layer, source, b := titleNameProv(rec.Fields)
		rows = append(rows, APITitleRow{
			ID:     rec.ID,
			Name:   rec.Name,
			Layer:  layer,
			Source: source,
			Build:  b,
		})
		if build == "" && b != "" {
			build = b
		}
	}
	if build == "" {
		var meta oracle2.BuildMeta
		if meta, err = q.BuildMeta(ctx); err == nil {
			build = meta.TargetBuild
		}
	}
	return rows, build, nil
}

func titleNameProv(fields []oracle2.FieldRow) (layer, source, build string) {
	pick := func(f oracle2.FieldRow) {
		layer, source, build = f.Layer, f.Source, f.TargetBuild
	}
	found := false
	for _, f := range fields {
		if f.Property == "name" {
			pick(f)
			found = true
			break
		}
	}
	if !found && len(fields) > 0 {
		pick(fields[0])
	}
	return
}
