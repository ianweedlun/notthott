package oracle2

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Attribution and confidence constants mirrored from the Python trainer
// surface (toolkit/notthott/trainers_surface.py) so the Go API payload and
// the Python payload carry the same provenance strings.
const (
	trainerCJBERConfidence  = "server-derived, low confidence"
	trainerEGAttribution    = "Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0."
	trainerCJBERAttribution = "Data from cjber SkillUp Forever & Tweaks Forever (GPL-3.0-or-later; CMaNGOS classic-db server-derived, low confidence)."
)

// TrainerIndexAPIRow is one union trainer row for the /api/v1/trainers index:
// the EG Link layer plus the cjber annotation layer, flattened to the
// TrainerIndexRow schema in toolkit/openapi.yaml (additionalProperties false,
// all thirteen keys required, nulls where the Python emits null).
type TrainerIndexAPIRow struct {
	NPCID             int64    `json:"npc_id"`
	Name              *string  `json:"name"`
	EGRecorded        bool     `json:"eg_recorded"`
	ServicesCount     *int64   `json:"services_count"`
	SourcesPlayers    *int64   `json:"sources_players"`
	LastSeen          *string  `json:"last_seen"`
	TrainerType       *int64   `json:"trainer_type"`
	Tradeskill        *bool    `json:"tradeskill"`
	CjberClass        *string  `json:"cjber_class"`
	CjberTrainerIndex *int64   `json:"cjber_trainer_index"`
	CjberSetIDs       []int64  `json:"cjber_set_ids"`
	CjberConfidence   *string  `json:"cjber_confidence"`
	Layers            []string `json:"layers"`
}

// TrainerIndexGroups is the groups object of the trainer index.
type TrainerIndexGroups struct {
	Recorded      int64 `json:"recorded"`
	ClassTrainers int64 `json:"class_trainers"`
	TrainerSets   struct {
		Sets int64 `json:"sets"`
		NPCs int64 `json:"npcs"`
	} `json:"trainer_sets"`
	CjberUnion     int64 `json:"cjber_union"`
	Union          int64 `json:"union"`
	Overlap        int64 `json:"overlap"`
	EgCjberOverlap int64 `json:"eg_cjber_overlap"`
}

// TrainerIndexAPI is the /api/v1/trainers 200 payload (TrainerIndexResponse).
type TrainerIndexAPI struct {
	Kind        string               `json:"kind"`
	Total       int64                `json:"total"`
	Page        int                  `json:"page"`
	PageSize    int                  `json:"page_size"`
	Rows        []TrainerIndexAPIRow `json:"rows"`
	Groups      TrainerIndexGroups   `json:"groups"`
	Layers      map[string]string    `json:"layers"`
	Attribution map[string]string    `json:"attribution"`
}

// trainerLayerPins mirrors the Python _layer_pins: the build/retrieval stamps
// and per-surface availability recorded in the held export's _meta table. A
// missing _meta (older exports) yields empty pins, which the callers treat as
// "available, counted by the data" — the same fallback the Python has.
type trainerLayerPins struct {
	egBuild       string
	egRetrievedAt string
	surfaceStates map[string]string
}

func readTrainerLayerPins(ctx context.Context, pool *pgxpool.Pool) trainerLayerPins {
	pins := trainerLayerPins{surfaceStates: map[string]string{}}
	if pool == nil {
		return pins
	}
	rows, err := pool.Query(ctx, `SELECT meta_key, meta_value FROM public.pg_held_oracle_meta WHERE origin_key = $1 AND `+heldSnapshotFilter("pg_held_oracle_meta"), heldOracleOriginKey)
	if err != nil {
		return pins
	}
	defer rows.Close()
	meta := map[string]string{}
	for rows.Next() {
		var k string
		var v *string
		if err := rows.Scan(&k, &v); err != nil {
			continue
		}
		meta[k] = stringOrEmpty(v)
	}
	if inputs, ok := parseJSONMap(meta["inputs_json"]); ok {
		if eg, ok := asJSONMap(inputs["eglink"]); ok {
			pins.egBuild, _ = eg["build"].(string)
			pins.egRetrievedAt, _ = eg["retrieved_at"].(string)
		}
	}
	if states, ok := parseJSONMap(meta["surface_states_json"]); ok {
		for k, v := range states {
			if s, ok := v.(string); ok {
				pins.surfaceStates[k] = s
			}
		}
	}
	return pins
}

func layerAvailability(states map[string]string, key string, counted int64) string {
	if states[key] == "unavailable" {
		return "unavailable"
	}
	if counted > 0 {
		return "available"
	}
	return "empty"
}

// ComputeTrainerGroups recomputes the trainer index group counters over a row
// set. Filtered views call it with the filtered rows so the payload's groups
// describe exactly the rows it returns; the unfiltered path calls it with the
// full layer and produces the same counters as the previous incremental scan.
func ComputeTrainerGroups(rows []TrainerIndexAPIRow, trainerSets int64) TrainerIndexGroups {
	var groups TrainerIndexGroups
	for _, row := range rows {
		hasCJBER := row.CjberClass != nil || len(row.CjberSetIDs) > 0
		if row.EGRecorded {
			groups.Recorded++
		}
		if row.CjberClass != nil {
			groups.ClassTrainers++
		}
		if len(row.CjberSetIDs) > 0 {
			groups.TrainerSets.NPCs++
		}
		if hasCJBER {
			groups.CjberUnion++
		}
		if row.CjberClass != nil && len(row.CjberSetIDs) > 0 {
			groups.Overlap++
		}
		if row.EGRecorded && hasCJBER {
			groups.EgCjberOverlap++
		}
	}
	groups.Union = int64(len(rows))
	groups.TrainerSets.Sets = trainerSets
	return groups
}

// QueryTrainersIndexAPI returns the /api/v1/trainers 200 payload: the union of
// the EG Link and cjber annotation layers, with the same counts and availability
// semantics as the Python query_trainers_index, page-aligned.
func QueryTrainersIndexAPI(page, pageSize int) (*TrainerIndexAPI, error) {
	return queryTrainersIndexAPI(page, pageSize, TrainerZone{Kind: trainerZoneNone})
}

// QueryTrainersIndexAPIZone returns the /api/v1/trainers 200 payload under a
// zone filter: the row set, total and groups describe only trainers matching the
// zone (or with no position mapped to any area for "unknown"), page-aligned with
// the /trainers HTML view for the same page/page_size. A zero-value zone is the
// unfiltered query.
func QueryTrainersIndexAPIZone(page, pageSize int, zone TrainerZone) (*TrainerIndexAPI, error) {
	return queryTrainersIndexAPI(page, pageSize, zone)
}

// queryTrainersIndexAPI is the zone-aware implementation behind
// QueryTrainersIndexAPI and QueryTrainersIndexAPIZone; a zero-value zone is the
// unfiltered query.
func queryTrainersIndexAPI(page, pageSize int, zone TrainerZone) (*TrainerIndexAPI, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 50
	}
	pool, ctx, cancel, err := heldPoolOrErr()
	if err != nil {
		return nil, err
	}
	defer cancel()

	pins := readTrainerLayerPins(ctx, pool)

	rows, err := pool.Query(ctx, `
SELECT npc_id, name_oracle, eg_present, trainer_type, tradeskill, services_count,
       sources_players, last_seen, cjber_class, cjber_trainer_index, cjber_sets_json
FROM public.pg_held_oracle_trainers
WHERE origin_key = $1 AND `+heldSnapshotFilter("pg_held_oracle_trainers")+`
ORDER BY npc_id ASC`, heldOracleOriginKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	all := make([]TrainerIndexAPIRow, 0, 256)
	for rows.Next() {
		var (
			npcID        int64
			name         *string
			egPresent    *int64
			trainerType  *int64
			tradeskill   *int64
			services     *int64
			players      *int64
			lastSeen     *string
			cjberClass   *string
			cjberIndex   *int64
			cjberSetsRaw *string
		)
		if err := rows.Scan(&npcID, &name, &egPresent, &trainerType, &tradeskill,
			&services, &players, &lastSeen, &cjberClass, &cjberIndex,
			&cjberSetsRaw); err != nil {
			return nil, err
		}
		row := TrainerIndexAPIRow{NPCID: npcID, CjberSetIDs: []int64{}}
		row.Name = name
		row.EGRecorded = int64OrZero(egPresent) != 0
		if row.EGRecorded {
			row.ServicesCount = services
			row.SourcesPlayers = players
			row.LastSeen = lastSeen
			row.TrainerType = trainerType
			if tradeskill != nil {
				v := *tradeskill != 0
				row.Tradeskill = &v
			}
		}
		row.CjberClass = cjberClass
		row.CjberTrainerIndex = cjberIndex
		row.CjberSetIDs = parseIDList(stringOrEmpty(cjberSetsRaw))
		hasCJBER := row.CjberClass != nil || len(row.CjberSetIDs) > 0
		layers := make([]string, 0, 2)
		if row.EGRecorded {
			layers = append(layers, "world:eglink")
		}
		if hasCJBER {
			layers = append(layers, "annot:cjber")
		}
		row.Layers = layers
		if hasCJBER {
			v := trainerCJBERConfidence
			row.CjberConfidence = &v
		}

		all = append(all, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var setCount int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM public.pg_held_oracle_trainer_annotations WHERE origin_key = $1 AND `+heldSnapshotFilter("pg_held_oracle_trainer_annotations")+` AND kind = 'trainer_set'`, heldOracleOriginKey).Scan(&setCount); err != nil {
		return nil, err
	}
	fullGroups := ComputeTrainerGroups(all, setCount)
	groups := fullGroups
	scope := all
	if zone.Kind != trainerZoneNone {
		membership, err := QueryTrainerZoneMembership()
		if err != nil {
			return nil, err
		}
		scope = make([]TrainerIndexAPIRow, 0, len(all))
		for _, row := range all {
			if TrainerInZone(row.NPCID, zone, membership) {
				scope = append(scope, row)
			}
		}
		groups = ComputeTrainerGroups(scope, setCount)
	}

	start := (page - 1) * pageSize
	if start > len(scope) {
		start = len(scope)
	}
	end := start + pageSize
	if end > len(scope) {
		end = len(scope)
	}
	pageRows := make([]TrainerIndexAPIRow, 0, end-start)
	if start < len(scope) {
		pageRows = append(pageRows, scope[start:end]...)
	}

	return &TrainerIndexAPI{
		Kind:     "trainer_index",
		Total:    int64(len(scope)),
		Page:     page,
		PageSize: pageSize,
		Rows:     pageRows,
		Groups:   groups,
		Layers: map[string]string{
			"world:eglink": layerAvailability(pins.surfaceStates, "trainers_eg", fullGroups.Recorded),
			"annot:cjber":  layerAvailability(pins.surfaceStates, "trainers_annot", fullGroups.CjberUnion),
		},
		Attribution: map[string]string{
			"world:eglink": trainerEGAttribution,
			"annot:cjber":  trainerCJBERAttribution,
		},
	}, nil
}

// TrainerRecordCore is the oracle-derived half of the /api/v1/trainers/{npcId}
// 200 payload. Build/hotfix/exported_at come from the statement store and are
// merged by the handler; this core carries the trainer data.
type TrainerRecordCore struct {
	Availability string
	Fields       map[string]any
	Missing      []string
	Gaps         []string
	Provenance   map[string]any
	Recorded     map[string]any
	ClassTrainer map[string]any
	TrainerSets  []map[string]any
	Annotations  map[string]any
	Layers       map[string]string
	Attribution  map[string]string
}

// SpellNameResolver resolves spell ids to names from the client DB. It is
// optional: a nil resolver yields null names (the shape still conforms).
type SpellNameResolver func(ids []int64) (map[int64]string, error)

// QueryTrainerRecordCore returns the full trainer record for npcID, or nil when
// the npc is not in the held trainer layer.
func QueryTrainerRecordCore(npcID int64, resolve SpellNameResolver) (*TrainerRecordCore, error) {
	pool, ctx, cancel, err := heldPoolOrErr()
	if err != nil {
		return nil, err
	}
	defer cancel()

	pins := readTrainerLayerPins(ctx, pool)

	var (
		rowNPCID     int64
		name         *string
		egPresent    *int64
		trainerType  *int64
		tradeskill   *int64
		services     *int64
		players      *int64
		lastSeen     *string
		positionsRaw *string
		cjberClass   *string
		cjberIndex   *int64
		cjberSetsRaw *string
	)
	err = pool.QueryRow(ctx, `
SELECT npc_id, name_oracle, eg_present, trainer_type, tradeskill, services_count,
       sources_players, last_seen, positions_json, cjber_class, cjber_trainer_index,
       cjber_sets_json
FROM public.pg_held_oracle_trainers WHERE origin_key = $1 AND `+heldSnapshotFilter("pg_held_oracle_trainers")+` AND npc_id = $2`, heldOracleOriginKey, npcID).
		Scan(&rowNPCID, &name, &egPresent, &trainerType, &tradeskill, &services,
			&players, &lastSeen, &positionsRaw, &cjberClass, &cjberIndex, &cjberSetsRaw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	_ = rowNPCID
	_ = services

	egRecorded := int64OrZero(egPresent) != 0
	cjSetIDs := parseIDList(stringOrEmpty(cjberSetsRaw))

	// Abilities first: the annot layer presence test includes them.
	abilities, err := queryTrainerAbilities(ctx, pool, npcID, resolve)
	if err != nil {
		return nil, err
	}
	hasCJBER := cjberClass != nil || len(cjSetIDs) > 0 || len(abilities) > 0

	missing := make([]string, 0, 2)
	gaps := make([]string, 0, 2)
	if !egRecorded {
		missing = append(missing, "recorded_services")
		gaps = append(gaps, "eglink_trainer_not_recorded")
	}
	if cjberClass == nil && len(cjSetIDs) == 0 && len(abilities) == 0 {
		missing = append(missing, "cjber_annotation")
		gaps = append(gaps, "cjber_trainer_not_recorded")
	}

	core := &TrainerRecordCore{
		Availability: "partial",
		Fields: map[string]any{
			"npc_id":        npcID,
			"name":          nullableSQLString(name),
			"eg_recorded":   egRecorded,
			"cjber_class":   nullableSQLString(cjberClass),
			"cjber_set_ids": cjSetIDs,
		},
		Missing:     missing,
		Gaps:        gaps,
		Provenance:  trainerProvenance(egRecorded, hasCJBER),
		TrainerSets: []map[string]any{},
		Annotations: map[string]any{"abilities": abilities},
		Layers: map[string]string{
			"world:eglink": layerState(egRecorded, pins.surfaceStates["trainers_eg"]),
			"annot:cjber":  layerState(hasCJBER, pins.surfaceStates["trainers_annot"]),
		},
		Attribution: map[string]string{
			"world:eglink": trainerEGAttribution,
			"annot:cjber":  trainerCJBERAttribution,
		},
	}

	// 1. EG recorded block.
	if egRecorded {
		servicesList, err := queryTrainerServices(ctx, pool, npcID, resolve)
		if err != nil {
			return nil, err
		}
		availability := "empty"
		if len(servicesList) > 0 {
			availability = "available"
		}
		core.Recorded = map[string]any{
			"availability":    availability,
			"services_count":  len(servicesList),
			"trainer_type":    nullableInt64(trainerType),
			"tradeskill":      nullableBool(tradeskill),
			"sources_players": nullableInt64(players),
			"last_seen":       nullableSQLString(lastSeen),
			"positions":       formatPositionsWithZonesPG(ctx, pool, stringOrEmpty(positionsRaw)),
			"services":        servicesList,
			"eg_pin": map[string]any{
				"build":        pins.egBuild,
				"retrieved_at": pins.egRetrievedAt,
				"attribution":  trainerEGAttribution,
			},
		}
		if availability == "available" {
			core.Availability = "available"
		}
	}

	// 2. cjber class trainer block.
	if cjberClass != nil {
		classBlock, err := queryClassTrainer(ctx, pool, *cjberClass, cjberIndex, resolve)
		if err != nil {
			return nil, err
		}
		core.ClassTrainer = classBlock
	}

	// 3. cjber trainer sets.
	if len(cjSetIDs) > 0 {
		sets, err := queryTrainerSets(ctx, pool, cjSetIDs, resolve)
		if err != nil {
			return nil, err
		}
		core.TrainerSets = sets
	}

	// 4. cjber trainer abilities.
	if len(abilities) > 0 {
		core.Annotations = map[string]any{"abilities": abilities}
	}

	return core, nil
}

// layerState mirrors the Python record-layer semantics: present layers report
// "available", absent layers report "unavailable" when the export marks the
// layer unavailable and "missing" otherwise.
func layerState(present bool, state string) string {
	if present {
		return "available"
	}
	if state == "unavailable" {
		return "unavailable"
	}
	return "missing"
}

// trainerProvenance builds the schema-legal Provenance objects (layer/source/
// status) for the record's provenance map. The Python shape carries the same
// three keys with layer names; the schema requires each value to be a Provenance
// object, and preserves the true annot:cjber layer name.
func trainerProvenance(egRecorded, hasCJBER bool) map[string]any {
	prov := map[string]any{
		"name": map[string]any{
			"layer":  "oracle",
			"source": "oracle:npcs",
			"status": "available",
		},
	}
	if egRecorded {
		prov["recorded"] = map[string]any{
			"layer":  "world:eglink",
			"source": "oracle:trainers",
			"status": "available",
		}
	}
	if hasCJBER {
		prov["annotation"] = map[string]any{
			"layer":  "annot:cjber",
			"source": "oracle:trainers",
			"status": "available",
		}
	}
	return prov
}

// queryTrainerServices reads the EG service rows for one npc.
func queryTrainerServices(ctx context.Context, pool *pgxpool.Pool, npcID int64, resolve SpellNameResolver) ([]map[string]any, error) {
	rows, err := pool.Query(ctx, `
SELECT spell_id, rank_text, level, skill, skill_rank, costs_json, entry_sources
FROM public.pg_held_oracle_trainer_services WHERE origin_key = $1 AND `+heldSnapshotFilter("pg_held_oracle_trainer_services")+` AND npc_id = $2 ORDER BY spell_id ASC`, heldOracleOriginKey, npcID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type serviceRow struct {
		spellID      int64
		rankText     *string
		level        *int64
		skill        *string
		skillRank    *int64
		costsRaw     *string
		entrySources *int64
	}
	raw := make([]serviceRow, 0, 16)
	ids := make([]int64, 0, 16)
	for rows.Next() {
		var r serviceRow
		if err := rows.Scan(&r.spellID, &r.rankText, &r.level, &r.skill, &r.skillRank,
			&r.costsRaw, &r.entrySources); err != nil {
			return nil, err
		}
		raw = append(raw, r)
		ids = append(ids, r.spellID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	names := resolveSpellIDs(resolve, ids)

	services := make([]map[string]any, 0, len(raw))
	for _, r := range raw {
		costsRaw := parseJSONObject(stringOrEmpty(r.costsRaw))
		services = append(services, map[string]any{
			"spell_id":      r.spellID,
			"name":          resolvedName(names, r.spellID),
			"rank_text":     nullableSQLString(r.rankText),
			"level":         nullableInt64(r.level),
			"skill":         parseTextOrInt64(r.skill),
			"skill_rank":    nullableInt64(r.skillRank),
			"costs_raw":     costsRaw,
			"costs_decoded": decodeCosts(costsRaw),
			"entry_sources": nullableInt64(r.entrySources),
		})
	}
	return services, nil
}

// parseTextOrInt64 parses a text-tolerantly scanned sidecar column into int64
// when it represents an integer, preserves non-numeric text as a string
// (never faking a number), and returns nil when NULL or empty.
func parseTextOrInt64(ns *string) any {
	if ns == nil {
		return nil
	}
	s := strings.TrimSpace(*ns)
	if s == "" {
		return nil
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return n
	}
	return s
}

// queryClassTrainer builds the cjber class-level trainer block for one class.
func queryClassTrainer(ctx context.Context, pool *pgxpool.Pool, class string, index *int64, resolve SpellNameResolver) (map[string]any, error) {
	rows, err := pool.Query(ctx, `
SELECT key_b, payload_json FROM public.pg_held_oracle_trainer_annotations
WHERE origin_key = $1 AND `+heldSnapshotFilter("pg_held_oracle_trainer_annotations")+` AND kind = 'class_spell' AND key_a = $2 ORDER BY key_b ASC`, heldOracleOriginKey, class)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type classSpell struct {
		spellID int64
		payload map[string]any
	}
	raw := make([]classSpell, 0, 64)
	ids := make([]int64, 0, 64)
	for rows.Next() {
		var spellID int64
		var payloadRaw *string
		if err := rows.Scan(&spellID, &payloadRaw); err != nil {
			return nil, err
		}
		payload, _ := parseJSONMap(stringOrEmpty(payloadRaw))
		raw = append(raw, classSpell{spellID: spellID, payload: payload})
		ids = append(ids, spellID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	names := resolveSpellIDs(resolve, ids)

	spells := make([]map[string]any, 0, len(raw))
	for _, r := range raw {
		spells = append(spells, map[string]any{
			"spell_id":   r.spellID,
			"name":       resolvedName(names, r.spellID),
			"level":      ptrInt64(jsonInt(r.payload, "level")),
			"fee_copper": ptrInt64(jsonInt(r.payload, "fee_copper")),
			"skill_line": ptrInt64(jsonInt(r.payload, "skill_line")),
		})
	}
	return map[string]any{
		"class":             class,
		"trainer_index":     nullableInt64(index),
		"class_spell_count": len(spells),
		"confidence":        trainerCJBERConfidence,
		"label":             "server_derived_cmangos_client_verified_ids",
		"caveat":            "Class-level list: cjber records the class spell list and trainer NPC IDs, not which spells each individual NPC teaches.",
		"spells":            spells,
	}, nil
}

// queryTrainerSets builds the cjber trainer-set blocks for the npc's set ids.
func queryTrainerSets(ctx context.Context, pool *pgxpool.Pool, setIDs []int64, resolve SpellNameResolver) ([]map[string]any, error) {
	setRows, err := pool.Query(ctx, `
SELECT key_b, payload_json FROM public.pg_held_oracle_trainer_annotations
WHERE origin_key = $1 AND `+heldSnapshotFilter("pg_held_oracle_trainer_annotations")+` AND kind = 'trainer_set' AND key_b = ANY($2::bigint[])`, heldOracleOriginKey, setIDs)
	if err != nil {
		return nil, err
	}
	type setRow struct {
		id      int64
		payload map[string]any
	}
	sets := make([]setRow, 0, len(setIDs))
	for setRows.Next() {
		var id int64
		var raw *string
		if err := setRows.Scan(&id, &raw); err != nil {
			setRows.Close()
			return nil, err
		}
		payload, _ := parseJSONMap(stringOrEmpty(raw))
		sets = append(sets, setRow{id: id, payload: payload})
	}
	if err := setRows.Err(); err != nil {
		setRows.Close()
		return nil, err
	}
	setRows.Close()

	recipeRows, err := pool.Query(ctx, `
SELECT key_b, key_c FROM public.pg_held_oracle_trainer_annotations
WHERE origin_key = $1 AND `+heldSnapshotFilter("pg_held_oracle_trainer_annotations")+` AND kind = 'recipe_trainer_set' AND key_c = ANY($2::bigint[]) ORDER BY key_b ASC`, heldOracleOriginKey, setIDs)
	if err != nil {
		return nil, err
	}
	recipesBySet := map[int64][]int64{}
	recipeSpellIDs := map[int64]bool{}
	for recipeRows.Next() {
		var spellID, setID int64
		if err := recipeRows.Scan(&spellID, &setID); err != nil {
			recipeRows.Close()
			return nil, err
		}
		recipesBySet[setID] = append(recipesBySet[setID], spellID)
		recipeSpellIDs[spellID] = true
	}
	if err := recipeRows.Err(); err != nil {
		recipeRows.Close()
		return nil, err
	}
	recipeRows.Close()

	feeIDs := make([]int64, 0, len(recipeSpellIDs))
	for id := range recipeSpellIDs {
		feeIDs = append(feeIDs, id)
	}
	fees := queryAnnotationPayloads(ctx, pool, "trainer_fee", feeIDs)
	levels := queryAnnotationPayloads(ctx, pool, "trainer_level", feeIDs)
	names := resolveSpellIDs(resolve, feeIDs)

	coIDs := map[int64]bool{}
	for _, s := range sets {
		for _, nid := range intSlice(s.payload["npc_ids"]) {
			coIDs[nid] = true
		}
	}
	coNames := resolveNPCNames(ctx, pool, coIDs)

	out := make([]map[string]any, 0, len(sets))
	for _, s := range sets {
		npcIDs := intSlice(s.payload["npc_ids"])
		npcs := make([]map[string]any, 0, len(npcIDs))
		for _, nid := range npcIDs {
			name := coNames[nid]
			if name == "" {
				name = fmt.Sprintf("NPC #%d", nid)
			}
			npcs = append(npcs, map[string]any{"npc_id": nid, "name": name})
		}
		recipes := make([]map[string]any, 0, len(recipesBySet[s.id]))
		for _, spellID := range recipesBySet[s.id] {
			fee := fees[spellID]
			level := levels[spellID]
			requiredLevel := jsonInt(fee, "required_level")
			if requiredLevel == nil {
				requiredLevel = jsonInt(level, "required_level")
			}
			recipes = append(recipes, map[string]any{
				"spell_id":            spellID,
				"name":                resolvedName(names, spellID),
				"resolved":            names[spellID] != "",
				"fee_copper":          ptrInt64(jsonInt(fee, "fee_copper")),
				"required_base_skill": ptrInt64(jsonInt(fee, "required_base_skill")),
				"required_level":      requiredLevel,
				"confidence":          trainerCJBERConfidence,
			})
		}
		out = append(out, map[string]any{
			"set_id":     s.id,
			"npc_ids":    npcIDs,
			"npcs":       npcs,
			"recipes":    recipes,
			"confidence": trainerCJBERConfidence,
			"label":      "server_derived_cmangos_forever_adjusted",
		})
	}
	return out, nil
}

// queryTrainerAbilities reads the trainer_ability annotations for one npc.
func queryTrainerAbilities(ctx context.Context, pool *pgxpool.Pool, npcID int64, resolve SpellNameResolver) ([]map[string]any, error) {
	rows, err := pool.Query(ctx, `
SELECT key_c, derivation, confidence, label FROM public.pg_held_oracle_trainer_annotations
WHERE origin_key = $1 AND `+heldSnapshotFilter("pg_held_oracle_trainer_annotations")+` AND kind = 'trainer_ability' AND key_b = $2 ORDER BY key_c ASC`, heldOracleOriginKey, npcID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type abilityRow struct {
		spellID    int64
		derivation *string
		confidence *string
		label      *string
	}
	raw := make([]abilityRow, 0, 8)
	ids := make([]int64, 0, 8)
	for rows.Next() {
		var r abilityRow
		if err := rows.Scan(&r.spellID, &r.derivation, &r.confidence, &r.label); err != nil {
			return nil, err
		}
		raw = append(raw, r)
		ids = append(ids, r.spellID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	names := resolveSpellIDs(resolve, ids)

	abilities := make([]map[string]any, 0, len(raw))
	for _, r := range raw {
		abilities = append(abilities, map[string]any{
			"required_spell_id": r.spellID,
			"name":              resolvedName(names, r.spellID),
			"derivation":        stringOrEmpty(r.derivation),
			"confidence":        trainerCJBERConfidence,
			"raw_confidence":    stringOrEmpty(r.confidence),
			"label":             stringOrEmpty(r.label),
		})
	}
	return abilities, nil
}

// queryAnnotationPayloads fetches trainer_fee/trainer_level payloads by key_b.
func queryAnnotationPayloads(ctx context.Context, pool *pgxpool.Pool, kind string, ids []int64) map[int64]map[string]any {
	out := map[int64]map[string]any{}
	if len(ids) == 0 || pool == nil {
		return out
	}
	uniq := dedupeIDs(ids)
	rows, err := pool.Query(ctx, `
SELECT key_b, payload_json FROM public.pg_held_oracle_trainer_annotations
WHERE origin_key = $1 AND `+heldSnapshotFilter("pg_held_oracle_trainer_annotations")+` AND kind = $2 AND key_b = ANY($3::bigint[])`, heldOracleOriginKey, kind, uniq)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var raw *string
		if err := rows.Scan(&id, &raw); err != nil {
			continue
		}
		payload, _ := parseJSONMap(stringOrEmpty(raw))
		out[id] = payload
	}
	return out
}

// resolveSpellIDs resolves a batch of spell ids through the optional resolver.
func resolveSpellIDs(resolve SpellNameResolver, ids []int64) map[int64]string {
	if resolve == nil || len(ids) == 0 {
		return map[int64]string{}
	}
	names, err := resolve(dedupeIDs(ids))
	if err != nil {
		return map[int64]string{}
	}
	return names
}

// resolvedName returns the resolved name or null when the resolver has no row,
// matching the Python dict.get behavior (JSON null).
func resolvedName(names map[int64]string, id int64) any {
	if v, ok := names[id]; ok && v != "" {
		return v
	}
	return nil
}

// resolveNPCNames resolves npc ids from the held oracle's trainer table.
func resolveNPCNames(ctx context.Context, pool *pgxpool.Pool, ids map[int64]bool) map[int64]string {
	out := map[int64]string{}
	if len(ids) == 0 || pool == nil {
		return out
	}
	list := make([]int64, 0, len(ids))
	for id := range ids {
		list = append(list, id)
	}
	rows, err := pool.Query(ctx, `SELECT npc_id, name_oracle FROM public.pg_held_oracle_trainers WHERE origin_key = $1 AND `+heldSnapshotFilter("pg_held_oracle_trainers")+` AND npc_id = ANY($2::bigint[])`, heldOracleOriginKey, list)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var name *string
		if err := rows.Scan(&id, &name); err != nil {
			continue
		}
		if name != nil {
			out[id] = *name
		}
	}
	return out
}

// QuerySpellNames resolves spell ids to names through the statement store's
// v_field_provenance view (the client DB analog of SpellName).
func QuerySpellNames(ctx context.Context, pool *pgxpool.Pool, ids []int64) (map[int64]string, error) {
	out := map[int64]string{}
	if pool == nil || len(ids) == 0 {
		return out, nil
	}
	for _, chunk := range chunkIDs(ids, 400) {
		// pgx uses positional $n parameters (unlike the SQLite driver's ?).
		placeholders := make([]string, len(chunk))
		args := make([]any, len(chunk))
		for i, id := range chunk {
			placeholders[i] = "$" + strconv.Itoa(i+1)
			args[i] = strconv.FormatInt(id, 10)
		}
		rows, err := pool.Query(ctx, `
SELECT entity_id, value_json #>> '{}' AS name
  FROM public.v_field_provenance
 WHERE kind = 'spell' AND property = 'name' AND entity_id IN (`+strings.Join(placeholders, ",")+`)`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var entityID string
			var name string
			if err := rows.Scan(&entityID, &name); err != nil {
				rows.Close()
				return nil, err
			}
			id, err := strconv.ParseInt(entityID, 10, 64)
			if err != nil {
				continue
			}
			out[id] = name
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return out, nil
}

// --- small decoding helpers -------------------------------------------------

// parseIDList parses a JSON array of ids; malformed or empty input yields an
// empty (non-nil) list, matching the Python _json_loads(..., []) behavior. The
// non-nil guarantee matters because the schema requires cjber_set_ids to be an
// array, and a nil slice would marshal as null.
func parseIDList(raw string) []int64 {
	ids := make([]int64, 0, 4)
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "null" {
		return ids
	}
	var rawIDs []json.RawMessage
	if err := json.Unmarshal([]byte(trimmed), &rawIDs); err != nil {
		return ids
	}
	for _, item := range rawIDs {
		var id int64
		if err := json.Unmarshal(item, &id); err != nil {
			return ids
		}
		ids = append(ids, id)
	}
	return ids
}

func parseJSONObject(raw string) map[string]any {
	payload, ok := parseJSONMap(raw)
	if !ok {
		return map[string]any{}
	}
	return payload
}

func parseJSONMap(raw string) (map[string]any, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "null" {
		return map[string]any{}, true
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(trimmed), &out); err != nil {
		return nil, false
	}
	if out == nil {
		return map[string]any{}, true
	}
	return out, true
}

func asJSONMap(v any) (map[string]any, bool) {
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, false
	}
	return obj, true
}

// ptrInt64 renders an optional json-int pointer as a JSON value (null when nil).
func ptrInt64(v *int64) any {
	if v == nil {
		return nil
	}
	return *v
}

func jsonInt(payload map[string]any, key string) *int64 {
	if payload == nil {
		return nil
	}
	v, ok := payload[key]
	if !ok || v == nil {
		return nil
	}
	switch n := v.(type) {
	case float64:
		id := int64(n)
		return &id
	case int64:
		return &n
	case string:
		id, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
		if err != nil {
			return nil
		}
		return &id
	}
	return nil
}

func jsonFloat(payload map[string]any, key string) any {
	if payload == nil {
		return nil
	}
	v, ok := payload[key]
	if !ok || v == nil {
		return nil
	}
	switch n := v.(type) {
	case float64:
		return n
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		if err != nil {
			return nil
		}
		return f
	}
	return nil
}

func intSlice(v any) []int64 {
	arr, ok := v.([]any)
	if !ok {
		return []int64{}
	}
	out := make([]int64, 0, len(arr))
	for _, item := range arr {
		switch n := item.(type) {
		case float64:
			out = append(out, int64(n))
		case string:
			if id, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64); err == nil {
				out = append(out, id)
			}
		}
	}
	return out
}

// decodeCosts mirrors vendors_surface.decode_costs with an empty standing map:
// standing null and provenance "raw_unmapped", in the Python's key order
// (numeric keys numerically, then strings).
func decodeCosts(costsRaw map[string]any) []map[string]any {
	if len(costsRaw) == 0 {
		return []map[string]any{}
	}
	keys := make([]string, 0, len(costsRaw))
	for k := range costsRaw {
		keys = append(keys, k)
	}
	sortCostKeys(keys)
	out := make([]map[string]any, 0, len(keys))
	for _, k := range keys {
		copper, ok := costCopper(costsRaw[k])
		if !ok {
			continue
		}
		out = append(out, map[string]any{
			"key":        k,
			"standing":   nil,
			"copper":     copper,
			"provenance": "raw_unmapped",
		})
	}
	return out
}

func costCopper(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case string:
		copper, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
		if err != nil {
			return 0, false
		}
		return copper, true
	}
	return 0, false
}

func sortCostKeys(keys []string) {
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0; j-- {
			a, b := keys[j-1], keys[j]
			aNum, aOK := numericKey(a)
			bNum, bOK := numericKey(b)
			less := false
			if aOK && bOK {
				less = aNum < bNum
			} else if aOK != bOK {
				less = aOK
			} else {
				less = a < b
			}
			if !less {
				break
			}
			keys[j-1], keys[j] = keys[j], keys[j-1]
		}
	}
}

func numericKey(s string) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return 0, false
	}
	return id, true
}

// formatPositions mirrors the Python _format_positions field names; zone
// resolution needs the client world DB, so zone_id/zone_name stay null here
// (the recorded block's inner shape is not schema-constrained, and the index
// and the 542 record carry no positions).
func formatPositions(raw string) []map[string]any {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "null" {
		return []map[string]any{}
	}
	var items []any
	if err := json.Unmarshal([]byte(trimmed), &items); err != nil {
		return []map[string]any{}
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		obj, ok := item.(map[string]any)
		if !ok {
			continue
		}
		out = append(out, map[string]any{
			"ui_map":    jsonInt(obj, "uiMap"),
			"zone_id":   nil,
			"zone_name": nil,
			"map_x":     jsonFloat(obj, "mapX"),
			"map_y":     jsonFloat(obj, "mapY"),
			"world_x":   jsonFloat(obj, "worldX"),
			"world_y":   jsonFloat(obj, "worldY"),
		})
	}
	return out
}

func nullableSQLString(v *string) any {
	if v == nil {
		return nil
	}
	return *v
}

func nullableInt64(v *int64) any {
	if v == nil {
		return nil
	}
	return *v
}

func nullableBool(v *int64) any {
	if v == nil {
		return nil
	}
	return *v != 0
}

// formatPositionsWithZonesPG is the PG sidecar form of
// formatPositionsWithZones: one bounded zone_levels lookup for the record's
// ui_maps, then the same pure enrichment. Any failure keeps the null zones.
func formatPositionsWithZonesPG(ctx context.Context, pool *pgxpool.Pool, raw string) []map[string]any {
	base := formatPositions(raw)
	if pool == nil {
		return base
	}
	uiMaps := positionUIMaps(base)
	if len(uiMaps) == 0 {
		return base
	}
	rows, err := pool.Query(ctx, `SELECT ui_map_id, area_id FROM public.pg_held_oracle_zone_levels WHERE origin_key = $1 AND `+heldSnapshotFilter("pg_held_oracle_zone_levels")+` AND ui_map_id = ANY($2::bigint[]) AND area_id > 0`, heldOracleOriginKey, uiMaps)
	if err != nil {
		return base
	}
	defer rows.Close()
	zones := map[int64]int64{}
	for rows.Next() {
		var uiMap *int64
		var areaID *int64
		if err := rows.Scan(&uiMap, &areaID); err != nil {
			continue
		}
		if uiMap != nil && areaID != nil && *uiMap > 0 && *areaID > 0 {
			zones[*uiMap] = *areaID
		}
	}
	if rows.Err() != nil {
		return base
	}
	return formatPositionsWithZonesMap(base, zones)
}

func dedupeIDs(ids []int64) []int64 {
	seen := make(map[int64]bool, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func chunkIDs(ids []int64, size int) [][]int64 {
	if size < 1 {
		size = 1
	}
	out := make([][]int64, 0, (len(ids)+size-1)/size)
	for len(ids) > 0 {
		end := size
		if end > len(ids) {
			end = len(ids)
		}
		out = append(out, ids[:end])
		ids = ids[end:]
	}
	return out
}
