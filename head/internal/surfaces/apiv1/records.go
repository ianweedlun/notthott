package apiv1

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/coverage"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
)

// handleRecord serves a single statement-backed record for item, spell, quest,
// npc, object, dungeon or item_set.
func handleRecord(kind, paramName string, minID int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		store, ok := resolveStore(r.Context())
		if !ok {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
			return
		}
		rawID := urlParam(r, paramName)
		id, valid := parsePathID(rawID, minID)
		if !valid {
			writeError(w, http.StatusBadRequest, "invalid_id", "ID must be an integer")
			return
		}
		ctx := r.Context()
		info, err := store.BuildInfo(ctx)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
			return
		}
		exists, err := store.EntityExists(ctx, kind, rawID)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
			return
		}
		if !exists {
			writeRecordJSON(w, r, http.StatusNotFound, recordNotFoundFor(kind, id, info))
			return
		}
		rows, err := store.FieldProvenance(ctx, kind, rawID)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
			return
		}
		if len(rows) == 0 {
			writeRecordJSON(w, r, http.StatusNotFound, recordNotFoundFor(kind, id, info))
			return
		}
		stmts, err := store.EntityStatements(ctx, kind, rawID)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
			return
		}
		rec := recordPayload(kind, id, rows, info)
		if kind == "npc" {
			// Slice A: additive media object (held portrait/family icon).
			// No existing key is removed or renamed.
			rec["media"] = records.NPCMediaWithPool(ctx, platform.PoolFromContext(ctx), id)
		}
		if kind == "quest" {
			records.AttachQuestClassRestriction(rec, rows)
		}
		if kind == "item_set" {
			attachItemSetClassicDiff(rec, id)
		}
		rec["layers"] = observedLayersFromStatements(stmts)
		conflicts, conflictedFields := recordConflicts(rows, stmts)
		if len(conflicts) > 0 {
			rec["conflicts"] = conflicts
		}
		applyNameConflict(kind, rec, info, conflictedFields)
		_, isLive := store.(livePGStore)
		if kind == "spell" {
			applySpellRecordBaseDescription(store, id, rows, rec)
			attachSpellDetailExtra(ctx, id, rec)
			attachSpellClassicComparison(ctx, id, isLive, rec)
		}
		if kind == "spell" || kind == "quest" {
			// Diff verdicts compare pinned client builds; attach only to live PG
			// records, never synthetic fixture stores (item behavior untouched).
			if isLive {
				attachKindDiffDetailExtra(ctx, kind, id, info, rec)
			}
		}
		if fields, ok := rec["fields"].(map[string]any); ok {
			attachSectionFields(ctx, store, kind, strconv.FormatInt(id, 10), stmts, rows, fields)
			if kind == "quest" {
				questStepsAttach(ctx, store, strconv.FormatInt(id, 10), rows, fields)
			}
			if kind == "quest" || kind == "npc" {
				w7APIAttachQuestOrNPCFields(ctx, store, kind, strconv.FormatInt(id, 10), rows, fields)
			}
		}
		writeRecordJSON(w, r, http.StatusOK, rec)
	}
}

// recordPayload assembles a single record response from its field provenance
// rows. Dungeon records additionally complete provenance for normalized
// derived/null fields so no returned field is left provenance-less.
func recordPayload(kind string, id int64, rows []oracle2.FieldRow, info BuildInfo) map[string]any {
	fields, missing, gaps := normalizeRecordFields(kind, rows)
	if missing == nil {
		missing = []string{}
	}
	if gaps == nil {
		gaps = []string{}
	}
	prov := provenanceMap(rows, info)
	if kind == "dungeon" {
		completeDungeonProvenance(fields, prov, info)
	}
	rec := baseRecord(kind, id, info)
	rec["fields"] = fields
	rec["missing"] = missing
	rec["gaps"] = gaps
	rec["provenance"] = prov
	rec["layers"] = observedLayers(rows)
	if len(missing) > 0 || len(gaps) > 0 {
		rec["availability"] = "partial"
	}
	return rec
}

// applySpellRecordBaseDescription populates computed unscaled base-effect values
// in fields.description and fields.aura_description for live spell records
// (owner ruling 1A, $wN follow-on) while keeping the verbatim raw formula
// template and label/note in provenance.<field>. Fixture/custom stores keep
// their raw record fields unchanged. Effect values come from the once-per-process
// in-memory SpellEffect cache (no per-request SQL).
func applySpellRecordBaseDescription(store Store, id int64, rows []oracle2.FieldRow, rec map[string]any) {
	if _, isLive := store.(livePGStore); !isLive {
		return
	}
	idStr := strconv.FormatInt(id, 10)
	fields, _ := rec["fields"].(map[string]any)
	prov, _ := rec["provenance"].(map[string]any)
	for _, prop := range []string{"description", "aura_description"} {
		var raw string
		for _, r := range rows {
			if r.Property == prop {
				raw, _ = decodeFieldValue(r.ValueJSON).(string)
				break
			}
		}
		if raw == "" {
			continue
		}
		res := records.ComputeSpellDescriptionForID(idStr, raw)
		if fields != nil {
			if _, present := fields[prop]; present && res.Text != "" {
				fields[prop] = res.Text
			}
		}
		if prov != nil {
			if entry, ok := prov[prop].(map[string]any); ok {
				entry["raw_template"] = raw
				if res.Label != "" {
					entry["label"] = res.Label
					entry["note"] = res.Note
					entry["caveat"] = res.Note
				}
			}
		}
	}
}

func parsePageParams(q map[string][]string, defaultSize int) (page, pageSize int, errCode, errDetail string) {
	page, pageSize = 1, defaultSize
	first := func(key string) string {
		vals := q[key]
		if len(vals) == 0 {
			return ""
		}
		return strings.TrimSpace(vals[0])
	}
	if raw := first("page"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 {
			return 0, 0, "invalid_page", "Page must be a positive whole number (got “" + raw + "”)."
		}
		page = v
	}
	if raw := first("page_size"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 100 {
			return 0, 0, "invalid_page_size", "Page size must be between 1 and 100 (got “" + raw + "”)."
		}
		pageSize = v
	}
	return page, pageSize, "", ""
}

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func firstQuery(q map[string][]string, key string) string {
	if vals := q[key]; len(vals) > 0 {
		return vals[0]
	}
	return ""
}

func handleCoverage(w http.ResponseWriter, r *http.Request) {
	store, ok := resolveStore(r.Context())
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	ctx := r.Context()
	info, err := store.BuildInfo(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	cov, err := store.Coverage(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	payload := map[string]any{
		"build":          buildBlock(info),
		"statements":     cov.Statements,
		"qualifiers":     cov.Qualifiers,
		"entities":       cov.Entities,
		"entity_counts":  cov.EntityCounts,
		"layers":         cov.Layers,
		"conflict_count": cov.Conflicts,
	}
	// The same live kind × surface report the /coverage page renders: matrix
	// cells (status/disposition/reason/evidence), definitions, counters, gaps
	// and the current release pin. Built from the same builder as the page so
	// the two surfaces cannot disagree; the existing counter keys above stay
	// for compatibility.
	if pool := platform.PoolFromContext(ctx); pool != nil {
		facts, ferr := oracle2.QueryCoverageFacts(ctx, pool)
		if ferr != nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
			return
		}
		rep := coverage.BuildReportWithPool(ctx, facts, pool)
		jrep := rep.JSONReport()
		for _, k := range []string{
			"release", "retrieved_at", "counts", "matrix", "surfaces",
			"surface_labels", "definitions", "state_counts", "ok_by_surface",
			"missing", "n_a_held", "n_a_by_design", "gaps",
		} {
			payload[k] = jrep[k]
		}
		payload["serving_layers"] = jrep["layers"]
	}
	writeJSON(w, http.StatusOK, payload)
}

var _ = fmt.Sprintf
