package apiv1

import (
	"net/http"
	"strconv"

	"github.com/ianweedlun/notthott/head/internal/surfaces/mounts"
	"github.com/ianweedlun/notthott/head/internal/surfaces/titles"
)

// collectionRecordProvenance builds the RecordBase-style per-field provenance
// map (`handleFaction`/`handleZone` shape) from the row's name provenance.
func collectionRecordProvenance(layer, source, rowBuild, build string, info BuildInfo) map[string]any {
	if layer == "" {
		layer = "client"
	}
	if rowBuild == "" {
		rowBuild = build
	}
	b := rowBuild
	if b == "" {
		b = info.Version
	}
	return map[string]any{
		"name": map[string]any{
			"layer":  layer,
			"source": source,
			"build":  b,
			"locale": "enUS",
			"status": "available",
		},
	}
}

func handleMountRecord(w http.ResponseWriter, r *http.Request) {
	rawID := urlParam(r, "mountId")
	id, valid := parsePathID(rawID, 1)
	if !valid {
		writeError(w, http.StatusBadRequest, "invalid_id", "mountId must be a positive integer")
		return
	}
	ctx := r.Context()
	rows, build, err := mounts.LoadForAPI(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "mount records unavailable")
		return
	}
	var found *mounts.APIMountRow
	for i := range rows {
		rowID, cerr := strconv.Atoi(rows[i].ID)
		if cerr == nil && int64(rowID) == id {
			found = &rows[i]
			break
		}
	}
	info := BuildInfo{Version: build, Locale: "enUS"}
	if found == nil {
		writeRecordJSON(w, r, http.StatusNotFound, notFoundRecord("mount", id, info))
		return
	}
	row := *found
	if row.Build != "" {
		info.Version = row.Build
	}
	var iconID, speedPct, speedAltPct any
	if row.IconID > 0 {
		iconID = row.IconID
	}
	if row.HasSpeed {
		speedPct = row.SpeedPrimary
		if row.SpeedAlt > 0 && row.SpeedAlt != row.SpeedPrimary {
			speedAltPct = row.SpeedAlt
		}
	}
	speedNote := mountSpeedDerivationNote
	if !row.HasSpeed {
		speedNote = "No derived speed is available for this mount's MountTypeID; speed is never guessed."
	}
	layer := row.Layer
	if layer == "" {
		layer = "client"
	}
	rowBuild := row.Build
	if rowBuild == "" {
		rowBuild = build
	}
	rec := baseRecord("mount", id, info)
	rec["layers"] = map[string]string{layer: "available"}
	rec["fields"] = map[string]any{
		"name":              row.Name,
		"name_recorded":     row.NameRecorded,
		"icon_id":           iconID,
		"has_icon":          row.HasIcon,
		"mount_type_id":     row.MountTypeID,
		"source_text":       row.SourceText,
		"speed":             orNullString(row.SpeedText),
		"speed_percent":     speedPct,
		"speed_alt_percent": speedAltPct,
		"speed_derived":     true,
		"speed_note":        speedNote,
		"layer":             layer,
		"source":            row.Source,
		"build":             rowBuild,
	}
	rec["provenance"] = collectionRecordProvenance(row.Layer, row.Source, row.Build, build, info)
	writeRecordJSON(w, r, http.StatusOK, rec)
}

func handleTitleRecord(w http.ResponseWriter, r *http.Request) {
	rawID := urlParam(r, "titleId")
	id, valid := parsePathID(rawID, 1)
	if !valid {
		writeError(w, http.StatusBadRequest, "invalid_id", "titleId must be a positive integer")
		return
	}
	ctx := r.Context()
	rows, build, err := titles.LoadForAPI(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "title records unavailable")
		return
	}
	var found *titles.APITitleRow
	for i := range rows {
		rowID, cerr := strconv.Atoi(rows[i].ID)
		if cerr == nil && int64(rowID) == id {
			found = &rows[i]
			break
		}
	}
	info := BuildInfo{Version: build, Locale: "enUS"}
	if found == nil {
		writeRecordJSON(w, r, http.StatusNotFound, notFoundRecord("title", id, info))
		return
	}
	row := *found
	if row.Build != "" {
		info.Version = row.Build
	}
	layer := row.Layer
	if layer == "" {
		layer = "client"
	}
	rowBuild := row.Build
	if rowBuild == "" {
		rowBuild = build
	}
	rec := baseRecord("title", id, info)
	rec["layers"] = map[string]string{layer: "available"}
	rec["fields"] = map[string]any{
		"name":                 row.Name,
		"name_template_note":   titleTemplateNote,
		"how_to_earn_recorded": false,
		"how_to_earn_note":     titleHowToEarnNote,
		"layer":                layer,
		"source":               row.Source,
		"build":                rowBuild,
	}
	rec["provenance"] = collectionRecordProvenance(row.Layer, row.Source, row.Build, build, info)
	writeRecordJSON(w, r, http.StatusOK, rec)
}
