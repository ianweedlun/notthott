package main

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

const prodDBName = "oracle_v3_gqfill_f882c777"

// allowWriteToDatabase is the prod interlock predicate (unit-tested).
// Writes are allowed only with --apply; on the prod database they additionally
// require BOTH --allow-prod-rebaseline and --confirm-db=<prod db name>.
func allowWriteToDatabase(dbName string, apply, allowFlag bool, confirmFlag string) bool {
	if !apply {
		return false
	}
	if dbName == prodDBName {
		return allowFlag && confirmFlag == prodDBName
	}
	return true
}

type registryRow struct {
	OriginKey, Family, Name, License, Attribution, RepoURL, Trust, Notes string
}

const cmangosAttribution = "Map NPC spawn positions: data from CMaNGOS classic-db (https://github.com/cmangos/classic-db, GPL-3.0), commit c68b2b7a3a97381fc28310549fcd1949fffc32a9."

var registryClientTrigger = registryRow{
	OriginKey: "client-db2-item-trigger", Family: "client-db2",
	Name:        "Client DB2 Item Spell Triggers",
	License:     "Blizzard client data (extracted DB2 rows; game names and text remain Blizzard Entertainment's and are not covered by upstream data licenses)",
	Attribution: "In-house extracted client DB2 rows (ItemXItemEffect + ItemEffect), pinned to client build 1.60.1.71619.",
	Trust:       "client_verified",
	Notes:       "TriggerType 0=Use, 1=Equip, 2=Chance on hit; source='client:ItemXItemEffect+ItemEffect'.",
}
var registryClientPetFood = registryRow{
	OriginKey: "client-db2-item-pet-food", Family: "client-db2",
	Name:        "Client DB2 ItemPetFood",
	License:     registryClientTrigger.License,
	Attribution: "In-house extracted client DB2 rows (ItemPetFood), pinned to client build 1.60.1.71619.",
	Trust:       "client_verified",
	Notes:       "Pet food label dictionary; canonical diet uses creature_family.pet_food_mask.",
}
var registryCMaNGOS = registryRow{
	OriginKey: "cmangos-classic-db", Family: "cmangos",
	Name:        "CMaNGOS Classic DB",
	License:     "GPL-3.0",
	Attribution: cmangosAttribution,
	RepoURL:     "https://github.com/cmangos/classic-db",
	Trust:       "community_designed",
	Notes:       "Interior floor bounds from pfQuest (MIT, Copyright (c) 2017-2021 Eric Mauser (Shagu)), commit 104f35678ca39ab1fb78b655f815cc7016f5e0c8, toolbox/client-data.sql WorldMapArea_vanilla; dungeon_floor_maps source='client:CASC WorldMap BLP'.",
}
var registryWIDMeasured = registryRow{
	OriginKey: "whatitdrops-drop-tables", Family: "drop-tables",
	Name:        "WhatItDrops Drop Tables (measured)",
	License:     "CC-BY-SA-4.0",
	Attribution: "Forever Drop Tables contributors, https://github.com/valcheffnet/DropTables: kill, loot and skinning counts recorded by players on WoW: Forever, licensed CC BY-SA 4.0 (https://creativecommons.org/licenses/by-sa/4.0/), laid over CMaNGOS by WhatItDrops (GPL-3.0).",
	RepoURL:     "https://github.com/valcheffnet/DropTables",
	Trust:       "community_measured",
	Notes:       "Basis drop_tables_measured: NPC in WhatItDrops m[] table (sample_count = looted corpses).",
}
var registryWIDEarly = registryRow{
	OriginKey: "whatitdrops-early", Family: "libforeverloot",
	Name:        "WhatItDrops LibForeverLoot (early)",
	License:     "MIT",
	Attribution: "LibForeverLoot (MIT licence, Copyright (c) 2026 Danpiel; https://github.com/Danpiel/LibForeverLoot), including data from Efficient Games (https://efficient.games), licensed under CC BY 4.0, via WhatItDrops (GPL-3.0).",
	RepoURL:     "https://github.com/Danpiel/LibForeverLoot",
	Trust:       "community_measured",
	Notes:       "Basis libforeverloot_early: item in WhatItDrops e[] early table (sample_count = e[npc][0]).",
}
var registryWIDCMaNGOS = registryRow{
	OriginKey: "whatitdrops-cmangos", Family: "cmangos",
	Name:        "WhatItDrops CMaNGOS Baseline",
	License:     "GPL-3.0",
	Attribution: cmangosAttribution + " Resolved into drop chances by WhatItDrops (GPL-3.0).",
	RepoURL:     "https://github.com/cmangos/classic-db",
	Trust:       "community_designed",
	Notes:       "Basis cmangos_baseline: specific drops with no measured or early overlay.",
}
var registryForeverDBRates = registryRow{
	OriginKey: "foreverdb-quest-rates", Family: "foreverdb",
	Name:        "ForeverDB Quest_Rates (via dondata)",
	License:     "GPL-3.0",
	Attribution: "Data from ForeverDB.net (https://foreverdb.net)",
	RepoURL:     "https://foreverdb.net",
	Trust:       "community_measured",
	Notes:       "GPL-3.0 section 7(b) credit; collected via dondata pinned commit a80770af74df65d792ba428e3476adfd2f9839db. origin_family='foreverdb' (never split across mirror labels).",
}
var registryOneForAll = registryRow{
	OriginKey: "oneforall-camping", Family: "oneforall",
	Name:        "OneForAll Camping & Recipe Stations",
	License:     "GPL-3.0-or-later",
	Attribution: "Camping data: OneForAll - Forever (GPL-3.0-or-later, Copyright (C) 2026 Smoergi). Recipe-station mapping derived from ProfessionDB / LibProfessionDB (MIT, Copyright (c) 2026 Pimptasty).",
	RepoURL:     "https://github.com/smoergi/OneForAll_Forever",
	Trust:       "third_party",
	Notes:       "Scope: FLT.CAMPING_PROFESSIONS objects and FLT.RECIPE_STATION mapping only; all other OneForAll tables excluded.",
}

const (
	whatitdropsAttribution = "WhatItDrops (GPL-3.0): CMaNGOS classic-db (GPL-3.0), Forever Drop Tables contributors (CC BY-SA 4.0), LibForeverLoot (MIT / Efficient Games CC BY 4.0), ForeverDB (GPL-3.0)"
	dondataAttribution     = "Data from ForeverDB.net (https://foreverdb.net)"
)

// canonSets is the canonical (kind,id) membership loaded from public.entities.
type canonSets struct {
	Items          map[int64]bool
	NPCs           map[int64]bool
	Spells         map[int64]bool
	NPCSpawns      map[int64]bool
	ItemSources    map[int64]bool
	All            map[string]bool  // "kind:id" for every entity row
	ItemNames      map[string]int64 // exact item name -> item id
	ItemNamesLower map[string]int64
}

func loadCanonSets(ctx context.Context, pool *pgxpool.Pool) (*canonSets, error) {
	cs := &canonSets{
		Items: map[int64]bool{}, NPCs: map[int64]bool{}, Spells: map[int64]bool{},
		NPCSpawns: map[int64]bool{}, ItemSources: map[int64]bool{}, All: map[string]bool{},
		ItemNames: map[string]int64{}, ItemNamesLower: map[string]int64{},
	}
	rows, err := pool.Query(ctx, `SELECT kind, id FROM public.entities WHERE kind IN ('item','npc','spell','npc_spawn','item_source')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, id string
		if err := rows.Scan(&kind, &id); err != nil {
			return nil, err
		}
		n, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			continue
		}
		cs.All[kind+":"+id] = true
		switch kind {
		case "item":
			cs.Items[n] = true
		case "npc":
			cs.NPCs[n] = true
		case "spell":
			cs.Spells[n] = true
		case "npc_spawn":
			cs.NPCSpawns[n] = true
		case "item_source":
			cs.ItemSources[n] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	nrows, err := pool.Query(ctx, `SELECT entity_id, value_json FROM public.statements WHERE kind='item' AND property='name'`)
	if err != nil {
		return nil, err
	}
	defer nrows.Close()
	for nrows.Next() {
		var entityID, val string
		if err := nrows.Scan(&entityID, &val); err != nil {
			return nil, err
		}
		id, err := strconv.ParseInt(entityID, 10, 64)
		if err != nil {
			continue
		}
		var name string
		if err := json.Unmarshal([]byte(val), &name); err != nil {
			continue
		}
		if _, taken := cs.ItemNames[name]; !taken {
			cs.ItemNames[name] = id
		}
		lower := strings.ToLower(name)
		if _, taken := cs.ItemNamesLower[lower]; !taken {
			cs.ItemNamesLower[lower] = id
		}
	}
	return cs, nrows.Err()
}

func (cs *canonSets) reagentItemID(name string) *int64 {
	if id, ok := cs.ItemNames[name]; ok {
		return &id
	}
	if id, ok := cs.ItemNamesLower[strings.ToLower(name)]; ok {
		return &id
	}
	return nil
}

// Legacy -1 npc_spawn coverage: distinct covered NPCs whose legacy
// kind='npc_spawn' property='points' rows are all {-1,-1} points.
func countMinus1Covered(ctx context.Context, pool *pgxpool.Pool, npcIDs []int64) (int, error) {
	if len(npcIDs) == 0 {
		return 0, nil
	}
	rows, err := pool.Query(ctx, `SELECT entity_id, value_json FROM public.statements
		WHERE kind='npc_spawn' AND property='points' AND entity_id = ANY($1)`,
		int64SliceToStrings(npcIDs))
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	seen := map[int64]bool{}
	for rows.Next() {
		var entityID, val string
		if err := rows.Scan(&entityID, &val); err != nil {
			return 0, err
		}
		id, _ := strconv.ParseInt(entityID, 10, 64)
		var pts []struct {
			X any `json:"x"`
			Y any `json:"y"`
		}
		if err := json.Unmarshal([]byte(val), &pts); err != nil || len(pts) == 0 {
			continue
		}
		allMinus1 := true
		for _, p := range pts {
			if !isMinusOne(p.X) || !isMinusOne(p.Y) {
				allMinus1 = false
				break
			}
		}
		if allMinus1 {
			seen[id] = true
		}
	}
	return len(seen), rows.Err()
}

func isMinusOne(v any) bool {
	switch n := v.(type) {
	case float64:
		return n == -1
	case json.Number:
		return n.String() == "-1"
	}
	return false
}

func int64SliceToStrings(ids []int64) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = strconv.FormatInt(id, 10)
	}
	return out
}

// dondataZeroPrior counts canonical dondata items with zero pre-existing
// non-lifted item_source statements.
func dondataZeroPrior(ctx context.Context, pool *pgxpool.Pool, itemIDs []int64) (int, error) {
	if len(itemIDs) == 0 {
		return 0, nil
	}
	var n int
	err := pool.QueryRow(ctx, `SELECT count(*) FROM (
		SELECT DISTINCT s.entity_id FROM public.statements s
		 WHERE s.kind='item_source' AND s.guid NOT LIKE 'lifted:%'
		   AND s.entity_id = ANY($1)) z`, int64SliceToStrings(itemIDs)).Scan(&n)
	if err != nil {
		return 0, err
	}
	return len(itemIDs) - n, nil
}

// ---------- vault write helpers ----------

type assertionSpec struct {
	OriginKey    string
	SnapshotID   int64
	Kind         string
	EntityID     string
	Property     string
	ValueJSON    string
	Rank         string
	Layer        string
	Source       string
	SourceCommit string // "" -> NULL
	TargetBuild  string
	Qualifiers   map[string]any
	RefURL       string
	RefNote      string
}

func upsertRegistry(ctx context.Context, tx pgx.Tx, rows []registryRow) error {
	for _, r := range rows {
		_, err := tx.Exec(ctx, `INSERT INTO public.source_registry
			(origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
			ON CONFLICT (origin_key) DO UPDATE SET origin_family=EXCLUDED.origin_family,
				name=EXCLUDED.name, license_spdx=EXCLUDED.license_spdx,
				attribution_text=EXCLUDED.attribution_text, repo_url=EXCLUDED.repo_url,
				trust_tier=EXCLUDED.trust_tier, notes=EXCLUDED.notes`,
			r.OriginKey, r.Family, r.Name, r.License, r.Attribution, r.RepoURL, r.Trust, r.Notes)
		if err != nil {
			return fmt.Errorf("upsert registry %s: %w", r.OriginKey, err)
		}
	}
	return nil
}

// resetSnapshot deletes prior snapshots for the origin (FK ON DELETE CASCADE
// wipes source_records/statement_assertions) and inserts a fresh snapshot.
func resetSnapshot(ctx context.Context, tx pgx.Tx, originKey, filePath, fileSHA, sourceCommit string, rowCount int64) (int64, error) {
	if _, err := tx.Exec(ctx, `DELETE FROM public.source_snapshots WHERE origin_key=$1`, originKey); err != nil {
		return 0, fmt.Errorf("delete prior snapshots %s: %w", originKey, err)
	}
	var id int64
	err := tx.QueryRow(ctx, `INSERT INTO public.source_snapshots
		(origin_key, source_commit, client_build, file_path, file_sha256, parser_version, row_count)
		VALUES ($1,$2,$3,$4,$5,'v1',$6) RETURNING snapshot_id`,
		originKey, sourceCommit, targetBuild, filePath, fileSHA, rowCount).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("insert snapshot %s: %w", originKey, err)
	}
	return id, nil
}

func insertRecords(ctx context.Context, tx pgx.Tx, snapshotID int64, recs []rawRecord) error {
	if len(recs) == 0 {
		return nil
	}
	rows := make([][]any, 0, len(recs))
	for _, r := range recs {
		payload := jsonString(r.Payload)
		rows = append(rows, []any{snapshotID, r.Kind, r.Key, payload, sha256Hex([]byte(payload))})
	}
	n, err := tx.CopyFrom(ctx, pgx.Identifier{"public", "source_records"},
		[]string{"snapshot_id", "record_kind", "record_key", "payload", "sha256"}, pgx.CopyFromRows(rows))
	if err != nil {
		return fmt.Errorf("copy source_records: %w", err)
	}
	if n != int64(len(rows)) {
		return fmt.Errorf("source_records copied %d, want %d", n, len(rows))
	}
	return nil
}

func insertAssertions(ctx context.Context, tx pgx.Tx, specs []assertionSpec) error {
	if len(specs) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for _, s := range specs {
		var commit any
		if s.SourceCommit != "" {
			commit = s.SourceCommit
		}
		batch.Queue(`INSERT INTO public.statement_assertions
			(kind, entity_id, property, value_json, rank, origin_key, snapshot_id, layer, source, source_commit, target_build)
			VALUES ($1,$2,$3,$4::jsonb,$5,$6,$7,$8,$9,$10,$11) RETURNING assertion_id`,
			s.Kind, s.EntityID, s.Property, s.ValueJSON, s.Rank, s.OriginKey, s.SnapshotID,
			s.Layer, nullIfEmpty(s.Source), commit, nullIfEmpty(s.TargetBuild))
	}
	br := tx.SendBatch(ctx, batch)
	defer br.Close()
	ids := make([]int64, len(specs))
	for i := range specs {
		if err := br.QueryRow().Scan(&ids[i]); err != nil {
			return fmt.Errorf("insert assertion %d: %w", i, err)
		}
	}
	if err := br.Close(); err != nil {
		return err
	}
	var qrows, rrows [][]any
	for i, s := range specs {
		keys := make([]string, 0, len(s.Qualifiers))
		for q := range s.Qualifiers {
			keys = append(keys, q)
		}
		sort.Strings(keys)
		for pos, q := range keys {
			qrows = append(qrows, []any{ids[i], q, jsonString(s.Qualifiers[q]), pos})
		}
		refHash := sha256Hex([]byte(strings.Join([]string{s.RefURL, s.RefNote, s.SourceCommit, s.TargetBuild}, "|")))
		rrows = append(rrows, []any{ids[i], refHash, nullIfEmpty(s.RefURL), s.RefNote, nullIfEmpty(s.SourceCommit), nullIfEmpty(s.TargetBuild)})
	}
	if len(qrows) > 0 {
		n, err := tx.CopyFrom(ctx, pgx.Identifier{"public", "assertion_qualifiers"},
			[]string{"assertion_id", "qualifier", "value_json", "position"}, pgx.CopyFromRows(qrows))
		if err != nil {
			return fmt.Errorf("copy assertion_qualifiers: %w", err)
		}
		if n != int64(len(qrows)) {
			return fmt.Errorf("qualifiers copied %d, want %d", n, len(qrows))
		}
	}
	if len(rrows) > 0 {
		n, err := tx.CopyFrom(ctx, pgx.Identifier{"public", "assertion_references"},
			[]string{"assertion_id", "ref_hash", "ref_url", "ref_note", "source_commit", "target_build"}, pgx.CopyFromRows(rrows))
		if err != nil {
			return fmt.Errorf("copy assertion_references: %w", err)
		}
		if n != int64(len(rrows)) {
			return fmt.Errorf("references copied %d, want %d", n, len(rrows))
		}
	}
	return nil
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func upsertMetric(ctx context.Context, tx pgx.Tx, metric string, value int64, details any) error {
	_, err := tx.Exec(ctx, `INSERT INTO public.source_domain_stats (metric, value_num, details)
		VALUES ($1,$2,$3::jsonb)
		ON CONFLICT (metric) DO UPDATE SET value_num=EXCLUDED.value_num,
			details=EXCLUDED.details, updated_at=now()`,
		metric, value, jsonString(details))
	if err != nil {
		return fmt.Errorf("metric %s: %w", metric, err)
	}
	return nil
}

// ---------- canonical statement builders ----------

type spellTriggerVal struct {
	SpellID      int64  `json:"spell_id"`
	TriggerType  int64  `json:"trigger_type"`
	TriggerLabel string `json:"trigger_label"`
	CooldownMS   int64  `json:"cooldown_ms"`
}

type droppedByNpc struct {
	NPCID  int64 `json:"npc_id"`
	Chance int64 `json:"chance_per_10000"`
}

type droppedByVal struct {
	NPCs         []droppedByNpc `json:"npcs"`
	Count        int            `json:"count"`
	Source       string         `json:"source"`
	SourceCommit string         `json:"source_commit"`
	Attribution  string         `json:"attribution"`
}

type dropRateVal struct {
	NPCID  int64  `json:"npc_id"`
	Chance *int64 `json:"chance_per_10000"`
}

func groupEdgesByItem(edges []dropEdge) map[int64][]dropEdge {
	byItem := map[int64][]dropEdge{}
	for _, e := range edges {
		byItem[e.ItemID] = append(byItem[e.ItemID], e)
	}
	for id := range byItem {
		es := byItem[id]
		sort.Slice(es, func(i, j int) bool { return es[i].NPCID < es[j].NPCID })
		byItem[id] = es
	}
	return byItem
}

func droppedByStatement(itemID int64, edges []dropEdge, layer, source, commit, attribution, guidSuffix string) oracle2.StatementInput {
	npcs := make([]droppedByNpc, 0, len(edges))
	for _, e := range edges {
		npcs = append(npcs, droppedByNpc{NPCID: e.NPCID, Chance: e.Chance})
	}
	val := droppedByVal{NPCs: npcs, Count: len(npcs), Source: source, SourceCommit: commit, Attribution: attribution}
	return oracle2.StatementInput{
		GUID:         "lifted:item_source:" + strconv.FormatInt(itemID, 10) + ":dropped_by:" + guidSuffix,
		Kind:         "item_source",
		EntityID:     strconv.FormatInt(itemID, 10),
		Property:     "dropped_by",
		ValueJSON:    jsonString(val),
		Rank:         "normal",
		Layer:        layer,
		Source:       source,
		SourceCommit: commit,
		TargetBuild:  targetBuild,
	}
}

// ---------- per-source loads ----------

type loadResult struct {
	Statements []oracle2.StatementInput // canonical projection for this source's layer (nil for camping)
	Layer      string
	Metrics    map[string]int64
	Counts     map[string]int64
}

func loadClient(ctx context.Context, pool *pgxpool.Pool, cs *canonSets, data *clientData) (*loadResult, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err := upsertRegistry(ctx, tx, []registryRow{registryClientTrigger, registryClientPetFood}); err != nil {
		return nil, err
	}
	clientDigest, err := fileDigest([]string{clientSQLitePath})
	if err != nil {
		return nil, err
	}
	trigSnap, err := resetSnapshot(ctx, tx, "client-db2-item-trigger",
		"ItemXItemEffect+ItemEffect (wowf-1.60.1.71619.sqlite)", clientDigest, "", int64(len(data.Triggers)))
	if err != nil {
		return nil, err
	}
	foodSnap, err := resetSnapshot(ctx, tx, "client-db2-item-pet-food",
		"ItemPetFood (wowf-1.60.1.71619.sqlite)", clientDigest, "", int64(len(data.PetFood)))
	if err != nil {
		return nil, err
	}
	var trecs, frecs []rawRecord
	for _, t := range data.Triggers {
		trecs = append(trecs, rawRecord{Kind: "db2_item_spell_trigger",
			Key: fmt.Sprintf("%d:%d:%d", t.ItemID, t.SpellID, t.Trigger),
			Payload: map[string]any{"item_id": t.ItemID, "spell_id": t.SpellID,
				"trigger_type": t.Trigger, "trigger_label": t.Label,
				"cooldown_ms": t.Cooldown, "charges": t.Charges}})
	}
	for _, f := range data.PetFood {
		frecs = append(frecs, rawRecord{Kind: "db2_item_pet_food",
			Key:     strconv.FormatInt(f.ID, 10),
			Payload: map[string]any{"id": f.ID, "name": f.Name}})
	}
	if err := insertRecords(ctx, tx, trigSnap, trecs); err != nil {
		return nil, err
	}
	if err := insertRecords(ctx, tx, foodSnap, frecs); err != nil {
		return nil, err
	}
	var specs []assertionSpec
	var stmts []oracle2.StatementInput
	for _, t := range data.Triggers {
		if !cs.Items[t.ItemID] || !cs.Spells[t.SpellID] {
			continue
		}
		val := spellTriggerVal{SpellID: t.SpellID, TriggerType: t.Trigger, TriggerLabel: t.Label, CooldownMS: t.Cooldown}
		entity := strconv.FormatInt(t.ItemID, 10)
		specs = append(specs, assertionSpec{
			OriginKey: "client-db2-item-trigger", SnapshotID: trigSnap,
			Kind: "item", EntityID: entity, Property: "spell_trigger",
			ValueJSON: jsonString(val), Rank: "preferred", Layer: "client:item-spell-trigger",
			Source: "client:ItemXItemEffect+ItemEffect", TargetBuild: targetBuild,
			Qualifiers: map[string]any{"trigger_type": t.Trigger, "cooldown_ms": t.Cooldown, "charges": t.Charges},
			RefURL:     "", RefNote: "client DB2 ItemXItemEffect+ItemEffect (build " + targetBuild + ")",
		})
		stmts = append(stmts, oracle2.StatementInput{
			GUID: fmt.Sprintf("lifted:item:%d:spell_trigger:%d:%d", t.ItemID, t.SpellID, t.Trigger),
			Kind: "item", EntityID: entity, Property: "spell_trigger",
			ValueJSON: jsonString(val), Rank: "normal", Layer: "client:item-spell-trigger",
			Source: "client:ItemXItemEffect+ItemEffect", TargetBuild: targetBuild,
		})
	}
	if err := insertAssertions(ctx, tx, specs); err != nil {
		return nil, err
	}
	res := &loadResult{Statements: stmts, Layer: "client:item-spell-trigger", Metrics: map[string]int64{
		"spell_trigger_canonical_count": int64(len(stmts)),
		"spell_trigger_source_count":    int64(len(data.Triggers)),
		"pet_food_source_count":         int64(len(data.PetFood)),
	}}
	for name, v := range res.Metrics {
		if err := upsertMetric(ctx, tx, name, v, map[string]any{"source": "client-db2-item-trigger"}); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	res.Counts = map[string]int64{"source_join_rows": int64(data.JoinRows), "canonical_triggers": int64(len(stmts))}
	return res, nil
}

func loadCMaNGOS(ctx context.Context, pool *pgxpool.Pool, cs *canonSets, data *cmangosData, minus1 int) (*loadResult, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err := upsertRegistry(ctx, tx, []registryRow{registryCMaNGOS}); err != nil {
		return nil, err
	}
	specDigest, err := fileDigest([]string{dungeonSpecPath})
	if err != nil {
		return nil, err
	}
	creaDigest, err := fileDigest([]string{cmangosSQLite})
	if err != nil {
		return nil, err
	}
	snap, err := resetSnapshot(ctx, tx, "cmangos-classic-db",
		"creature_1_12_1.sqlite+dungeon_floor_spec.json", creaDigest+"+"+specDigest, cmangosCommit, int64(data.TotalPoints))
	if err != nil {
		return nil, err
	}
	// dungeon_floor_maps: full replace with the 24 spec rows.
	if _, err := tx.Exec(ctx, `TRUNCATE public.dungeon_floor_maps`); err != nil {
		return nil, fmt.Errorf("truncate dungeon_floor_maps: %w", err)
	}
	var floorRows [][]any
	for _, f := range data.Floors {
		floorRows = append(floorRows, []any{f.MapID, f.AreaID, f.FloorIndex, f.ImageFile, f.URL,
			f.xMin, f.xMax, f.yMin, f.yMax, floatPtr(f.ZMin), floatPtr(f.ZMax), f.StitchedSHA,
			"client:CASC WorldMap BLP", targetBuild})
	}
	n, err := tx.CopyFrom(ctx, pgx.Identifier{"public", "dungeon_floor_maps"},
		[]string{"map_id", "area_id", "floor_index", "image_file", "url", "x_min", "x_max", "y_min", "y_max",
			"z_min", "z_max", "stitched_sha256", "source", "source_build"}, pgx.CopyFromRows(floorRows))
	if err != nil {
		return nil, fmt.Errorf("copy dungeon_floor_maps: %w", err)
	}
	if n != 24 {
		return nil, fmt.Errorf("dungeon_floor_maps copied %d, want 24", n)
	}
	var recs []rawRecord
	var specs []assertionSpec
	var stmts []oracle2.StatementInput
	canonicalPoints := 0
	keys := make([]string, 0, len(data.PointsByNPCMap))
	for k := range data.PointsByNPCMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		parts := strings.Split(k, "|")
		npcID, _ := strconv.ParseInt(parts[0], 10, 64)
		mapID, _ := strconv.ParseInt(parts[1], 10, 64)
		pts := data.PointsByNPCMap[k]
		for _, pt := range pts {
			recs = append(recs, rawRecord{Kind: "cmangos_interior_spawn",
				Key:     fmt.Sprintf("%d:%d:%d:%.2f:%.2f", npcID, mapID, pt.FloorIndex, pt.UPct, pt.VPct),
				Payload: pt})
		}
		if !cs.NPCs[npcID] || !cs.NPCSpawns[npcID] {
			continue
		}
		canonicalPoints += len(pts)
		for _, pt := range pts {
			specs = append(specs, assertionSpec{
				OriginKey: "cmangos-classic-db", SnapshotID: snap,
				Kind: "npc_spawn", EntityID: strconv.FormatInt(npcID, 10), Property: "interior_point",
				ValueJSON: jsonString(pt), Rank: "preferred", Layer: "world:cmangos",
				Source: "world:cmangos creature_1_12_1", SourceCommit: cmangosCommit, TargetBuild: targetBuild,
				Qualifiers: map[string]any{"map_id": pt.MapID, "area_id": pt.AreaID, "floor_index": pt.FloorIndex},
				RefURL:     registryCMaNGOS.RepoURL, RefNote: "CMaNGOS classic-db creature_1_12_1 interior projection",
			})
		}
		stmts = append(stmts, oracle2.StatementInput{
			GUID: fmt.Sprintf("lifted:npc_spawn:%d:interior:%d", npcID, mapID),
			Kind: "npc_spawn", EntityID: strconv.FormatInt(npcID, 10), Property: "interior_points",
			ValueJSON: jsonString(pts), Rank: "normal", Layer: "world:cmangos",
			Source: "world:cmangos creature_1_12_1", SourceCommit: cmangosCommit, TargetBuild: targetBuild,
		})
	}
	if err := insertRecords(ctx, tx, snap, recs); err != nil {
		return nil, err
	}
	if err := insertAssertions(ctx, tx, specs); err != nil {
		return nil, err
	}
	res := &loadResult{Statements: stmts, Layer: "world:cmangos", Metrics: map[string]int64{
		"interior_floor_count":                      24,
		"interior_spawn_point_count":                int64(canonicalPoints),
		"interior_points_canonical_statement_count": int64(len(stmts)),
		"cmangos_interior_minus1_npc_covered":       int64(minus1),
	}}
	for name, v := range res.Metrics {
		if err := upsertMetric(ctx, tx, name, v, map[string]any{"source": "cmangos-classic-db"}); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	res.Counts = map[string]int64{"source_points": int64(data.TotalPoints), "canonical_statements": int64(len(stmts)), "canonical_points": int64(canonicalPoints)}
	return res, nil
}

func floatPtr(f *float64) any {
	if f == nil {
		return nil
	}
	return *f
}

func loadWhatItDrops(ctx context.Context, pool *pgxpool.Pool, cs *canonSets, data *whatitdropsData) (*loadResult, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err := upsertRegistry(ctx, tx, []registryRow{registryWIDMeasured, registryWIDEarly, registryWIDCMaNGOS}); err != nil {
		return nil, err
	}
	paths := make([]string, len(whatitdropsFiles))
	for i, rel := range whatitdropsFiles {
		paths[i] = whatitdropsRepo + "/" + rel
	}
	digest, err := fileDigest(paths)
	if err != nil {
		return nil, err
	}
	filePath := strings.Join(whatitdropsFiles, ",")
	// filter canonical
	var edges []dropEdge
	npcsSeen := map[int64]bool{}
	itemsSeen := map[int64]bool{}
	for _, e := range data.Edges {
		if !cs.Items[e.ItemID] || !cs.NPCs[e.NPCID] {
			continue
		}
		edges = append(edges, e)
		npcsSeen[e.NPCID] = true
		itemsSeen[e.ItemID] = true
	}
	originByBasis := map[string]string{
		"drop_tables_measured": "whatitdrops-drop-tables",
		"libforeverloot_early": "whatitdrops-early",
		"cmangos_baseline":     "whatitdrops-cmangos",
	}
	repoByOrigin := map[string]string{
		"whatitdrops-drop-tables": registryWIDMeasured.RepoURL,
		"whatitdrops-early":       registryWIDEarly.RepoURL,
		"whatitdrops-cmangos":     registryWIDCMaNGOS.RepoURL,
	}
	countsByOrigin := map[string]int64{}
	for _, e := range edges {
		countsByOrigin[originByBasis[e.Basis]]++
	}
	snaps := map[string]int64{}
	for origin, reg := range map[string]registryRow{
		"whatitdrops-drop-tables": registryWIDMeasured,
		"whatitdrops-early":       registryWIDEarly,
		"whatitdrops-cmangos":     registryWIDCMaNGOS,
	} {
		rc := countsByOrigin[origin]
		if origin == "whatitdrops-cmangos" {
			rc = int64(len(data.RawRecords))
		}
		id, err := resetSnapshot(ctx, tx, origin, filePath, digest, whatitdropsHead, rc)
		if err != nil {
			return nil, err
		}
		_ = reg
		snaps[origin] = id
	}
	if err := insertRecords(ctx, tx, snaps["whatitdrops-cmangos"], data.RawRecords); err != nil {
		return nil, err
	}
	var specs []assertionSpec
	for _, e := range edges {
		origin := originByBasis[e.Basis]
		var chance *int64
		if !e.Unknown {
			c := e.Chance
			chance = &c
		}
		quals := map[string]any{"basis": e.Basis}
		if e.Sample != nil {
			quals["sample_count"] = *e.Sample
		}
		specs = append(specs, assertionSpec{
			OriginKey: origin, SnapshotID: snaps[origin],
			Kind: "item_source", EntityID: strconv.FormatInt(e.ItemID, 10), Property: "drop_rate",
			ValueJSON: jsonString(dropRateVal{NPCID: e.NPCID, Chance: chance}), Rank: "preferred",
			Layer: "annot:whatitdrops", Source: "annot:whatitdrops Forever Vanilla",
			SourceCommit: whatitdropsHead, TargetBuild: targetBuild,
			Qualifiers: quals, RefURL: repoByOrigin[origin],
			RefNote: "WhatItDrops basis " + e.Basis,
		})
	}
	if err := insertAssertions(ctx, tx, specs); err != nil {
		return nil, err
	}
	byItem := groupEdgesByItem(edges)
	var stmts []oracle2.StatementInput
	projEdges, projItems, projNPCs := 0, map[int64]bool{}, map[int64]bool{}
	for itemID, es := range byItem {
		// Canonical projection invariant: only (kind, entity_id) pairs already
		// in public.entities may be projected (zero new entities). Ledger
		// assertions above still cover every canonical item/npc edge.
		if !cs.ItemSources[itemID] {
			continue
		}
		projEdges += len(es)
		projItems[itemID] = true
		for _, e := range es {
			projNPCs[e.NPCID] = true
		}
		stmts = append(stmts, droppedByStatement(itemID, es,
			"annot:whatitdrops", "annot:whatitdrops Forever Vanilla", whatitdropsHead,
			whatitdropsAttribution, "whatitdrops"))
	}
	sort.Slice(stmts, func(i, j int) bool { return stmts[i].EntityID < stmts[j].EntityID })
	res := &loadResult{Statements: stmts, Layer: "annot:whatitdrops", Metrics: map[string]int64{
		"loot_whatitdrops_canonical_edges": int64(projEdges),
		"loot_whatitdrops_distinct_items":  int64(len(projItems)),
		"loot_whatitdrops_distinct_npcs":   int64(len(projNPCs)),
		"loot_whatitdrops_ledger_edges":    int64(len(edges)),
		"loot_whatitdrops_source_edges":    int64(len(data.Edges)),
	}}
	for name, v := range res.Metrics {
		if err := upsertMetric(ctx, tx, name, v, map[string]any{"source_commit": whatitdropsHead}); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	res.Counts = map[string]int64{"canonical_edges": int64(projEdges), "canonical_items": int64(len(projItems)), "canonical_npcs": int64(len(projNPCs)), "ledger_edges": int64(len(edges)), "ledger_items": int64(len(itemsSeen)), "ledger_npcs": int64(len(npcsSeen))}
	return res, nil
}

func loadDondata(ctx context.Context, pool *pgxpool.Pool, cs *canonSets, data *dondataData, zeroPrior int) (*loadResult, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err := upsertRegistry(ctx, tx, []registryRow{registryForeverDBRates}); err != nil {
		return nil, err
	}
	digest, err := fileDigest([]string{dondataRepo + "/Data/Quest_Rates.lua"})
	if err != nil {
		return nil, err
	}
	var edges []dropEdge
	itemsSeen := map[int64]bool{}
	for _, e := range data.Edges {
		if !cs.Items[e.ItemID] || !cs.NPCs[e.NPCID] {
			continue
		}
		edges = append(edges, e)
		itemsSeen[e.ItemID] = true
	}
	snap, err := resetSnapshot(ctx, tx, "foreverdb-quest-rates", "Data/Quest_Rates.lua", digest, dondataHead, int64(len(data.Raw)))
	if err != nil {
		return nil, err
	}
	if err := insertRecords(ctx, tx, snap, data.Raw); err != nil {
		return nil, err
	}
	var specs []assertionSpec
	for _, e := range edges {
		c := e.Chance
		quals := map[string]any{"basis": "foreverdb_quest_rates", "origin_family": "foreverdb"}
		if e.Sample != nil {
			quals["sample_count"] = *e.Sample
		}
		specs = append(specs, assertionSpec{
			OriginKey: "foreverdb-quest-rates", SnapshotID: snap,
			Kind: "item_source", EntityID: strconv.FormatInt(e.ItemID, 10), Property: "drop_rate",
			ValueJSON: jsonString(dropRateVal{NPCID: e.NPCID, Chance: &c}), Rank: "preferred",
			Layer: "annot:dondata-quest-rates", Source: "annot:dondata-quest-rates ForeverDB QuestRates",
			SourceCommit: dondataHead, TargetBuild: targetBuild,
			Qualifiers: quals, RefURL: registryForeverDBRates.RepoURL,
			RefNote: dondataAttribution,
		})
	}
	if err := insertAssertions(ctx, tx, specs); err != nil {
		return nil, err
	}
	byItem := groupEdgesByItem(edges)
	var stmts []oracle2.StatementInput
	projEdges, projItems := 0, map[int64]bool{}
	for itemID, es := range byItem {
		// Projection invariant (see loadWhatItDrops): pre-existing
		// (item_source, item) entity required; ledger keeps every edge.
		if !cs.ItemSources[itemID] {
			continue
		}
		projEdges += len(es)
		projItems[itemID] = true
		stmts = append(stmts, droppedByStatement(itemID, es,
			"annot:dondata-quest-rates", "annot:dondata-quest-rates ForeverDB QuestRates", dondataHead,
			dondataAttribution, "dondata"))
	}
	sort.Slice(stmts, func(i, j int) bool { return stmts[i].EntityID < stmts[j].EntityID })
	res := &loadResult{Statements: stmts, Layer: "annot:dondata-quest-rates", Metrics: map[string]int64{
		"dondata_quest_rate_items_canonical":   int64(len(projItems)),
		"dondata_canonical_edges":              int64(projEdges),
		"dondata_ledger_items":                 int64(len(itemsSeen)),
		"dondata_ledger_edges":                 int64(len(edges)),
		"dondata_zero_prior_item_source_items": int64(zeroPrior),
		"dondata_source_items":                 int64(data.Items),
	}}
	for name, v := range res.Metrics {
		if err := upsertMetric(ctx, tx, name, v, map[string]any{"origin_family": "foreverdb", "source_commit": dondataHead}); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	res.Counts = map[string]int64{"canonical_edges": int64(projEdges), "canonical_items": int64(len(projItems)), "ledger_edges": int64(len(edges)), "ledger_items": int64(len(itemsSeen))}
	return res, nil
}

type campingClaim struct {
	Profession    string `json:"profession"`
	SkillRequired *int64 `json:"skill_required"`
	EffectText    string `json:"effect_text"`
}

func loadCamping(ctx context.Context, pool *pgxpool.Pool, cs *canonSets, data *campingData) (*loadResult, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err := upsertRegistry(ctx, tx, []registryRow{registryOneForAll}); err != nil {
		return nil, err
	}
	digest, err := fileDigest([]string{
		oneforallRepo + "/OneForAll/ExtraData.lua",
		oneforallRepo + "/OneForAll/Data/ProfessionTools.lua",
	})
	if err != nil {
		return nil, err
	}
	snap, err := resetSnapshot(ctx, tx, "oneforall-camping",
		"OneForAll/ExtraData.lua,OneForAll/Data/ProfessionTools.lua", digest, oneforallHead,
		int64(len(data.Objects)+len(data.Stations)))
	if err != nil {
		return nil, err
	}
	var recs []rawRecord
	for _, o := range data.Objects {
		key := o.Name
		if o.ItemID != nil {
			key = strconv.FormatInt(*o.ItemID, 10)
		}
		recs = append(recs, rawRecord{Kind: "oneforall_camping_object", Key: key,
			Payload: map[string]any{"profession": o.Profession, "reagents_raw": o.ReagentsRaw, "entry": o.Raw}})
	}
	for _, s := range data.Stations {
		recs = append(recs, rawRecord{Kind: "oneforall_recipe_station",
			Key:     strconv.FormatInt(s.RecipeSpellID, 10),
			Payload: map[string]any{"recipe_spell_id": s.RecipeSpellID, "station_name": s.StationName}})
	}
	if err := insertRecords(ctx, tx, snap, recs); err != nil {
		return nil, err
	}
	// camping_objects: id-bearing canonical items only (3 spell-only campfire
	// entries have no item id and live in source_records only).
	if _, err := tx.Exec(ctx, `TRUNCATE public.camping_objects`); err != nil {
		return nil, fmt.Errorf("truncate camping_objects: %w", err)
	}
	if _, err := tx.Exec(ctx, `TRUNCATE public.crafting_station_links`); err != nil {
		return nil, fmt.Errorf("truncate crafting_station_links: %w", err)
	}
	var specs []assertionSpec
	var orows [][]any
	tableRows := 0
	for _, o := range data.Objects {
		if o.ItemID == nil || !cs.Items[*o.ItemID] {
			continue
		}
		reagents := make([]reagent, len(o.Reagents))
		copy(reagents, o.Reagents)
		for i := range reagents {
			reagents[i].ItemID = cs.reagentItemID(reagents[i].Name)
		}
		orows = append(orows, []any{*o.ItemID, nil, o.Profession, int64Ptr(o.Skill), o.Effect,
			jsonString(reagents), "annot:oneforall-camping", oneforallHead, "GPL-3.0-or-later"})
		tableRows++
		specs = append(specs, assertionSpec{
			OriginKey: "oneforall-camping", SnapshotID: snap,
			Kind: "item", EntityID: strconv.FormatInt(*o.ItemID, 10), Property: "camping_object",
			ValueJSON: jsonString(campingClaim{Profession: o.Profession, SkillRequired: o.Skill, EffectText: o.Effect}),
			Rank:      "preferred", Layer: "annot:oneforall-camping",
			Source: "annot:oneforall-camping", SourceCommit: oneforallHead, TargetBuild: targetBuild,
			Qualifiers: map[string]any{"profession": o.Profession},
			RefURL:     registryOneForAll.RepoURL, RefNote: "OneForAll FLT.CAMPING_PROFESSIONS",
		})
	}
	if len(orows) > 0 {
		n, err := tx.CopyFrom(ctx, pgx.Identifier{"public", "camping_objects"},
			[]string{"item_id", "spell_id", "profession", "skill_required", "effect_text", "reagents", "source", "source_commit", "source_license"},
			pgx.CopyFromRows(orows))
		if err != nil {
			return nil, fmt.Errorf("copy camping_objects: %w", err)
		}
		if n != int64(len(orows)) {
			return nil, fmt.Errorf("camping_objects copied %d, want %d", n, len(orows))
		}
	}
	var srows [][]any
	canonicalStations := 0
	for _, s := range data.Stations {
		if !cs.Spells[s.RecipeSpellID] {
			continue
		}
		srows = append(srows, []any{s.RecipeSpellID, s.StationName, nil, "annot:oneforall-camping", oneforallHead})
		canonicalStations++
	}
	if len(srows) > 0 {
		n, err := tx.CopyFrom(ctx, pgx.Identifier{"public", "crafting_station_links"},
			[]string{"recipe_spell_id", "station_name", "station_spell_id", "source", "source_commit"},
			pgx.CopyFromRows(srows))
		if err != nil {
			return nil, fmt.Errorf("copy crafting_station_links: %w", err)
		}
		if n != int64(len(srows)) {
			return nil, fmt.Errorf("crafting_station_links copied %d, want %d", n, len(srows))
		}
	}
	if err := insertAssertions(ctx, tx, specs); err != nil {
		return nil, err
	}
	res := &loadResult{Layer: "", Metrics: map[string]int64{
		"camping_objects_count":                  int64(tableRows),
		"camping_source_objects":                 int64(len(data.Objects)),
		"camping_professions":                    int64(data.Professions),
		"crafting_station_links_count":           int64(canonicalStations),
		"crafting_station_links_source_total":    int64(len(data.Stations)),
		"crafting_station_links_canonical_spell": int64(canonicalStations),
	}}
	for name, v := range res.Metrics {
		if err := upsertMetric(ctx, tx, name, v, map[string]any{"source_commit": oneforallHead}); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	res.Counts = map[string]int64{"camping_table_rows": int64(tableRows), "station_links": int64(canonicalStations)}
	return res, nil
}

func int64Ptr(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}
