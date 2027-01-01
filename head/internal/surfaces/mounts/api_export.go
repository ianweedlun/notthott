package mounts

import (
	"context"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// APIMountRow is the plain data export of one mount record for read-only API
// consumers (GET /api/v1/mounts). It reuses the exact Querier data path and icon
// sidecar/speed derivation helpers as the /mounts HTML pages.
type APIMountRow struct {
	ID            string
	Name          string
	NameRecorded  bool
	SourceSpellID string
	MountTypeID   string
	SourceText    string
	IconID        int64
	HasIcon       bool
	HasSpeed      bool
	SpeedPrimary  int
	SpeedAlt      int
	SpeedText     string
	Layer         string
	Source        string
	Build         string
}

// LoadForAPI loads all mount records via the package's resolved Querier (the
// same pool/store dependency used by handleBrowse), without a new pool.
func LoadForAPI(ctx context.Context) ([]APIMountRow, string, error) {
	q, err := resolve(ctx)
	if err != nil {
		return nil, "", err
	}
	recs, err := q.Mounts(ctx)
	if err != nil {
		return nil, "", err
	}
	spellIDs := make([]string, 0, len(recs))
	for _, rec := range recs {
		if rec.SourceSpellID != "" {
			spellIDs = append(spellIDs, rec.SourceSpellID)
		}
	}
	icons, err := q.SpellIcons(ctx, spellIDs)
	if err != nil {
		// Matches handleBrowse: icons are display-only; lookup failure yields
		// placeholder (has_icon=false) rather than failing the list.
		icons = nil
	}
	speeds := resolveMountSpeeds(ctx, q)
	rows := make([]APIMountRow, 0, len(recs))
	build := ""
	for _, rec := range recs {
		iconID := icons[rec.SourceSpellID]
		sp, hasSpeed := speeds[rec.MountTypeID]
		row := APIMountRow{
			ID:            rec.ID,
			Name:          rec.Name,
			NameRecorded:  rec.Name != "",
			SourceSpellID: rec.SourceSpellID,
			MountTypeID:   rec.MountTypeID,
			SourceText:    rec.SourceText,
			IconID:        iconID,
			HasIcon:       iconSidecarPresent(iconID),
			HasSpeed:      hasSpeed,
			SpeedText:     speedTextFrom(speeds, rec.MountTypeID),
		}
		if hasSpeed {
			row.SpeedPrimary = sp.Primary
			row.SpeedAlt = sp.Alt
		}
		layer, source, b := mountNameProv(rec.Fields)
		row.Layer = layer
		row.Source = source
		row.Build = b
		if build == "" && b != "" {
			build = b
		}
		rows = append(rows, row)
	}
	if build == "" {
		var meta oracle2.BuildMeta
		if meta, err = q.BuildMeta(ctx); err == nil {
			build = meta.TargetBuild
		}
	}
	return rows, build, nil
}

func mountNameProv(fields []oracle2.FieldRow) (layer, source, build string) {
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
