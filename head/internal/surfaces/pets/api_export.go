package pets

import (
	"context"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// APIFamilyRow is the plain data export of one creature_family record for
// read-only API consumers (GET /api/v1/pet-families), reusing the exact Querier
// data path and icon sidecar presence check of the /pets HTML surface.
type APIFamilyRow struct {
	ID          string
	Name        string
	DietMask    int64
	IconFDID    int64
	HasIconStmt bool
	HasIcon     bool
	Layer       string
	Source      string
	Build       string
}

// LoadForAPI loads all creature families via the package's resolved Querier
// (the same pool/store dependency used by handleBrowse), without a new pool.
func LoadForAPI(ctx context.Context) ([]APIFamilyRow, string, error) {
	q, err := resolve(ctx)
	if err != nil {
		return nil, "", err
	}
	recs, err := q.Families(ctx)
	if err != nil {
		return nil, "", err
	}
	rows := make([]APIFamilyRow, 0, len(recs))
	build := ""
	for _, rec := range recs {
		layer, source, b := familyNameProv(rec.Fields)
		rows = append(rows, APIFamilyRow{
			ID:          rec.ID,
			Name:        rec.Name,
			DietMask:    rec.PetFoodMask,
			IconFDID:    rec.IconFDID,
			HasIconStmt: rec.HasIcon,
			HasIcon:     iconSidecarPresent(rec.IconFDID),
			Layer:       layer,
			Source:      source,
			Build:       b,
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

func familyNameProv(fields []oracle2.FieldRow) (layer, source, build string) {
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
	if !found {
		for _, f := range fields {
			if strings.TrimSpace(f.Layer) != "" || strings.TrimSpace(f.Source) != "" {
				pick(f)
				found = true
				break
			}
		}
	}
	if !found && len(fields) > 0 {
		pick(fields[0])
	}
	return
}
