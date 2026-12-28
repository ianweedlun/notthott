package layerindex

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
)

// InPlaceCount composes the results line from separate nodes so the template
// never interpolates pre-built HTML.
type InPlaceCount struct {
	Zero    string // "0 held labels" / "0 rows" when the page is empty
	Showing string // "1–20 of 32"
	Context string // zone descriptor (empty for the unfiltered case)
	Split   string // "298 zoned / 118 zone 0 / 86 NULL"
	Across  string // "502"
}

// InPlaceRow is one rendered row of the /trainers/in_place listing.
type InPlaceRow struct {
	ID          int64
	Href        string
	Name        string
	Label       string
	ZoneID      *int64
	ZoneState   string
	ZoneName    string
	ZoneIDLabel string
	Source      string
	PGNote      string
}

// InPlaceVM is the data for the /trainers/in_place listing page.
type InPlaceVM struct {
	Meta            render.PageMeta
	Title           string
	Lead            string
	MetaLine        string
	Counts          oracle2.TrainerInPlaceCounts
	PG              oracle2.TrainerInPlacePGSummary
	Divergence      oracle2.TrainerInPlaceDivergence
	DivergenceIDs   string
	DivergencePGIDs string
	Provenance      oracle2.TrainerInPlaceProvenance
	Disclosure      string
	Rows            []InPlaceRow
	Total           int64
	Page            int
	PageSize        int
	Start, End      int64
	ZoneLabel       string
	Count           InPlaceCount
	LastPage        int
	PrevHref        string
	NextHref        string
	NameQuery       string
	Zone            string
	Label           string
	ZoneOptions     []FilterOption
	LabelOptions    []FilterOption
	HasFilters      bool
	EmptyKind       string // zero | filtered | out-of-range
	EmptyReason     string
}

// trainersInPlaceStore is the optional capability an IndexStore must expose to
// serve the in-place listing. Production poolIndexStore implements it with the
// pinned export and the PG statement model; a stub without it answers an
// honest 503 rather than silently dropping the surface.
type trainersInPlaceStore interface {
	TrainersInPlaceExport(page, pageSize int, f oracle2.TrainerInPlaceFilters) (oracle2.TrainerInPlaceIndex, error)
	TrainersInPlaceFacets() (map[string]int64, map[int64]int64, error)
	TrainersInPlacePG(ctx context.Context) (oracle2.TrainerInPlacePG, error)
	ZoneNamesFor(ctx context.Context, ids []int64) (map[int64]string, error)
}

func (s poolIndexStore) TrainersInPlaceExport(page, pageSize int, f oracle2.TrainerInPlaceFilters) (oracle2.TrainerInPlaceIndex, error) {
	return oracle2.QueryTrainersInPlaceExport(page, pageSize, f)
}

func (s poolIndexStore) TrainersInPlaceFacets() (map[string]int64, map[int64]int64, error) {
	return oracle2.QueryTrainersInPlaceFacets()
}

func (s poolIndexStore) TrainersInPlacePG(ctx context.Context) (oracle2.TrainerInPlacePG, error) {
	return oracle2.QueryTrainersInPlacePG(ctx, s.pool)
}

func (s poolIndexStore) ZoneNamesFor(ctx context.Context, ids []int64) (map[int64]string, error) {
	return oracle2.QueryZoneNamesFor(ctx, s.pool, ids)
}

func parseInPlacePage(r *http.Request) (page, pageSize int) {
	page, pageSize = 1, 20
	if raw := strings.TrimSpace(r.URL.Query().Get("page")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 {
			page = v
		}
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("page_size")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 && v <= 60 {
			pageSize = v
		}
	}
	return page, pageSize
}

func inPlaceHref(page, pageSize int, name, zone, label string) string {
	v := url.Values{}
	v.Set("page", strconv.Itoa(page))
	v.Set("page_size", strconv.Itoa(pageSize))
	if name != "" {
		v.Set("name", name)
	}
	if zone != "" {
		v.Set("zone", zone)
	}
	if label != "" {
		v.Set("label", label)
	}
	return "/trainers/in_place?" + v.Encode()
}

func inPlaceLastPage(total int64, pageSize int) int {
	if pageSize < 1 {
		pageSize = 1
	}
	if total <= 0 {
		return 1
	}
	return int((total + int64(pageSize) - 1) / int64(pageSize))
}

func inPlaceZoneDescriptor(zone string, names map[int64]string) string {
	switch zone {
	case "":
		return "all held labels"
	case "unknown":
		return "Unmapped positions (NULL)"
	case "0":
		return "Zone #0 (unpositioned)"
	}
	id, err := strconv.ParseInt(zone, 10, 64)
	if err != nil {
		return zone
	}
	if name := names[id]; name != "" {
		return fmt.Sprintf("%s (#%d)", name, id)
	}
	return fmt.Sprintf("Zone #%d", id)
}

func writeInvalidInPlaceZone(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusBadRequest)
	_, _ = w.Write([]byte(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>Invalid filter</title></head>
<body><main><h1>Invalid filter</h1><p><b>invalid_filter</b> — zone must be a whole number, "unknown", or empty.</p>
<p><a href="/trainers/in_place">Back to in-place trainers</a></p></main></body></html>`))
}

func writeInPlaceUnavailable(w http.ResponseWriter, r *http.Request, code, msg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = fmt.Fprintf(w, `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>In-place trainers unavailable</title></head>
<body><main><h1>In-place trainers unavailable</h1><p><b>%s</b> — %s</p>
<p><a href="/trainers">Back to trainers</a></p></main></body></html>`, code, msg)
}

// handleTrainersInPlace serves /trainers/in_place: the held trainer-subname
// export listing with PG zone names, the explicit NULL/0 zone buckets, the
// export-vs-PG divergence disclosure, and an honest zero for measured-empty
// zones such as Westfall (#40).
func handleTrainersInPlace(w http.ResponseWriter, r *http.Request) {
	store, ok := getIndexStore(r.Context())
	if !ok {
		if pool := platform.PoolFromContext(r.Context()); pool != nil {
			store = poolIndexStore{pool: pool}
		} else {
			writeInPlaceUnavailable(w, r, "trainer_layer_unavailable",
				"the pinned held oracle export carries no trainer layer in this build and no database pool is configured.")
			return
		}
	}
	ips, ok := store.(trainersInPlaceStore)
	if !ok {
		if pool := platform.PoolFromContext(r.Context()); pool != nil {
			ips = poolIndexStore{pool: pool}
		} else {
			writeInPlaceUnavailable(w, r, "trainer_layer_unavailable",
				"the in-place listing is unavailable in this build's store.")
			return
		}
	}
	page, pageSize := parseInPlacePage(r)
	q := strings.TrimSpace(r.URL.Query().Get("name"))
	zoneRaw := strings.TrimSpace(r.URL.Query().Get("zone"))
	label := strings.TrimSpace(r.URL.Query().Get("label"))
	if _, err := oracle2.ParseTrainerInPlaceZone(zoneRaw); err != nil {
		writeInvalidInPlaceZone(w)
		return
	}
	idx, err := ips.TrainersInPlaceExport(page, pageSize, oracle2.TrainerInPlaceFilters{Name: q, Zone: zoneRaw, Label: label})
	if err != nil {
		writeInPlaceUnavailable(w, r, "trainer_layer_unavailable",
			"the pinned held oracle export could not be read (trainer_layer_unavailable).")
		return
	}
	pg, err := ips.TrainersInPlacePG(r.Context())
	if err != nil {
		writeInPlaceUnavailable(w, r, "trainer_pg_unavailable",
			"the PG statement model could not be read for zone resolution (trainer_pg_unavailable).")
		return
	}
	labelCounts, zoneCounts, err := ips.TrainersInPlaceFacets()
	if err != nil {
		writeInPlaceUnavailable(w, r, "trainer_facets_unavailable",
			"the held export facet lists could not be read (trainer_facets_unavailable).")
		return
	}
	zoneIDs := make([]int64, 0, len(zoneCounts)+2)
	for z := range zoneCounts {
		zoneIDs = append(zoneIDs, z)
	}
	zoneIDs = append(zoneIDs, 0, 40)
	sort.Slice(zoneIDs, func(i, j int) bool { return zoneIDs[i] < zoneIDs[j] })
	zoneNames, err := ips.ZoneNamesFor(r.Context(), zoneIDs)
	if err != nil {
		writeInPlaceUnavailable(w, r, "trainer_zone_names_unavailable",
			"PG zone names could not be read (trainer_zone_names_unavailable).")
		return
	}
	divergence := oracle2.TrainersInPlaceDivergenceFromIndex(idx, pg)
	divText := func(ids []int64) string {
		parts := make([]string, 0, len(ids))
		for _, id := range ids {
			parts = append(parts, strconv.FormatInt(id, 10))
		}
		return strings.Join(parts, ", ")
	}
	prov, disclosure := oracle2.TrainersInPlaceProvenance(divergence)

	vm := InPlaceVM{
		Meta:            render.PageMeta{Title: "In-place trainers", Build: prov.PGBuild},
		Title:           "In-place trainers",
		Counts:          idx.Counts,
		PG:              pg.Summary(),
		Divergence:      divergence,
		DivergenceIDs:   divText(divergence.ExportOnlyIDs),
		DivergencePGIDs: divText(divergence.PGOnlyIDs),
		Provenance:      prov,
		Disclosure:      disclosure,
		Total:           idx.Total,
		Page:            idx.Page,
		PageSize:        idx.PageSize,
		NameQuery:       q,
		Zone:            zoneRaw,
		Label:           label,
		HasFilters:      q != "" || zoneRaw != "" || label != "",
		EmptyReason:     "zone_has_no_recorded_trainer_labels",
	}
	vm.Lead = "The held trainer-subname labels for NPCs whose npcs.subname contains “Trainer”, joined to PG zone names and aliases. This is a held label set, not a complete trainer list."
	vm.MetaLine = fmt.Sprintf("Rows: held export %s (npcs.subname, layer %s) + PG zone names/aliases (build %s). %d held labels: %d zoned / %d zone 0 / %d NULL (NULL). The PG winning view is %d = %d/%d/%d (%d no row). %d NPCs carry a conflicting eglink subname; id %d is PG-only at zone 148 (export 0, PG 1).",
		prov.Export, prov.ExportLayer, prov.PGBuild,
		idx.Counts.Total, idx.Counts.ZonedGT0, idx.Counts.ZoneZero, idx.Counts.ZoneNull,
		pg.Total, pg.ZonedGT0, pg.ZoneZero, pg.NoZoneRow, pg.NoZoneRow,
		divergence.Count, divergence.Zone148PGOnlyID)
	vm.ZoneLabel = inPlaceZoneDescriptor(zoneRaw, zoneNames)
	vm.LastPage = inPlaceLastPage(idx.Total, idx.PageSize)
	vm.Count.Split = fmt.Sprintf("%s zoned / %s zone 0 / %s NULL",
		render.FormatInt(idx.Counts.ZonedGT0), render.FormatInt(idx.Counts.ZoneZero), render.FormatInt(idx.Counts.ZoneNull))
	vm.Count.Across = render.FormatInt(idx.Counts.Total)
	vm.Count.Context = vm.ZoneLabel
	if idx.Total > 0 {
		vm.Count.Showing = fmt.Sprintf("%s–%s of %s",
			render.FormatInt(int64((idx.Page-1)*idx.PageSize)+1),
			render.FormatInt(int64((idx.Page-1)*idx.PageSize)+int64(len(idx.Rows))),
			render.FormatInt(idx.Total))
	} else if zoneRaw != "" && q == "" && label == "" {
		vm.Count.Zero = "0 held labels"
	} else {
		vm.Count.Zero = "0 rows"
	}
	vm.Start, vm.End = 0, 0
	if len(idx.Rows) > 0 {
		vm.Start = int64((idx.Page-1)*idx.PageSize) + 1
		vm.End = vm.Start + int64(len(idx.Rows)) - 1
		if vm.End > idx.Total {
			vm.End = idx.Total
		}
	}
	vm.PrevHref, vm.NextHref = "", ""
	if idx.Page > 1 {
		vm.PrevHref = inPlaceHref(idx.Page-1, idx.PageSize, q, zoneRaw, label)
	}
	if int64(idx.Page*idx.PageSize) < idx.Total {
		vm.NextHref = inPlaceHref(idx.Page+1, idx.PageSize, q, zoneRaw, label)
	}

	// Facets: every distinct non-zero zone with a held label, plus the two
	// explicit NULL/0 buckets and Westfall (#40) so its honest zero is
	// reachable. Names come from PG; a missing name renders "Zone #<id>".
	vm.ZoneOptions = []FilterOption{{Value: "", Label: "Any zone"}}
	vm.ZoneOptions = append(vm.ZoneOptions, FilterOption{Value: "unknown", Label: "Unmapped positions (NULL)"})
	vm.ZoneOptions = append(vm.ZoneOptions, FilterOption{Value: "0", Label: "Zone #0 (unpositioned)"})
	facetZones := append([]int64{40}, func() []int64 {
		out := make([]int64, 0, len(zoneCounts))
		for z := range zoneCounts {
			if z != 40 {
				out = append(out, z)
			}
		}
		return out
	}()...)
	sort.Slice(facetZones, func(i, j int) bool { return facetZones[i] < facetZones[j] })
	for _, z := range facetZones {
		name := zoneNames[z]
		if name == "" {
			name = fmt.Sprintf("Zone #%d", z)
		}
		vm.ZoneOptions = append(vm.ZoneOptions, FilterOption{Value: strconv.FormatInt(z, 10), Label: fmt.Sprintf("%s (#%d)", name, z)})
	}
	vm.LabelOptions = make([]FilterOption, 0, len(labelCounts))
	for lab := range labelCounts {
		vm.LabelOptions = append(vm.LabelOptions, FilterOption{Value: lab, Label: fmt.Sprintf("%s (%s)", lab, render.FormatInt(labelCounts[lab]))})
	}
	sort.Slice(vm.LabelOptions, func(i, j int) bool { return vm.LabelOptions[i].Value < vm.LabelOptions[j].Value })

	for _, row := range idx.Rows {
		ir := InPlaceRow{
			ID:        row.NPCID,
			Href:      "/npcs/" + strconv.FormatInt(row.NPCID, 10),
			Name:      nameOr(derefString(row.Name), row.NPCID),
			Label:     derefString(row.Label),
			ZoneID:    row.ZoneID,
			ZoneState: row.ZoneState,
			Source:    row.Source,
			PGNote:    row.PGNote,
		}
		switch {
		case row.ZoneID == nil:
			ir.ZoneName = "Unmapped positions"
		case *row.ZoneID == 0:
			ir.ZoneName = "Zone #0"
		default:
			ir.ZoneName = zoneNames[*row.ZoneID]
			if ir.ZoneName == "" {
				ir.ZoneName = fmt.Sprintf("Zone #%d", *row.ZoneID)
			}
			ir.ZoneIDLabel = fmt.Sprintf("#%d", *row.ZoneID)
		}
		if note, ok := trainerInPlacePGNoteFor(row, pg); ok {
			ir.PGNote = note
		}
		vm.Rows = append(vm.Rows, ir)
	}

	lastPage := inPlaceLastPage(idx.Total, idx.PageSize)
	if idx.Page > lastPage {
		writeInPlaceOutOfRange(w, r, vm.Meta, idx.Page, lastPage, inPlaceHref(lastPage, idx.PageSize, q, zoneRaw, label), idx.Total > 0)
		return
	}
	switch {
	case idx.Total == 0 && zoneRaw != "" && q == "" && label == "":
		vm.EmptyKind = "zero"
	case idx.Total == 0:
		vm.EmptyKind = "filtered"
	}
	renderInPlace(w, r, vm)
}

// trainerInPlacePGNoteFor is the HTML note for a row whose PG winner differs.
func trainerInPlacePGNoteFor(row oracle2.TrainerInPlaceRow, pg oracle2.TrainerInPlacePG) (string, bool) {
	pgLabel, ok := pg.Labels[row.NPCID]
	if !ok {
		return "", false
	}
	if row.Label != nil && *row.Label == pgLabel {
		if row.ZoneID == nil && pg.Zones[row.NPCID] == nil {
			return "", false
		}
		if row.ZoneID != nil && pg.Zones[row.NPCID] != nil && *row.ZoneID == *pg.Zones[row.NPCID] {
			return "", false
		}
	}
	pgZone := "no zone row"
	if z, ok := pg.Zones[row.NPCID]; ok && z != nil {
		pgZone = fmt.Sprintf("zone %d", *z)
	}
	layer := pg.Layers[row.NPCID]
	if layer == "" {
		layer = "world:eglink"
	}
	return fmt.Sprintf("PG winner: %s / %s / %s — 14-id divergence, not resolved here.", pgLabel, pgZone, layer), true
}

func writeInPlaceOutOfRange(w http.ResponseWriter, r *http.Request, meta render.PageMeta, page, lastPage int, validHref string, hasRecords bool) {
	meta.Title = "In-place trainers"
	meta.FullTitle = false
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	_ = InPlacePage(InPlaceVM{
		Meta:      meta,
		Title:     "In-place trainers",
		Total:     0,
		Page:      page,
		PageSize:  20,
		EmptyKind: "out-of-range",
		LastPage:  lastPage,
	}).Render(r.Context(), w)
	_ = validHref
	_ = hasRecords
}

func renderInPlace(w http.ResponseWriter, r *http.Request, vm InPlaceVM) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Header.Get("HX-Request") == "true" {
		_ = InPlaceResults(vm).Render(r.Context(), w)
		return
	}
	_ = InPlacePage(vm).Render(r.Context(), w)
}
