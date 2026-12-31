// sourcedbload loads the lifted-Wikidata source vault (003_source_vault)
// and its canonical statements projections into PostgreSQL.
//
// Sources: client DB2 item spell triggers, CMaNGOS interior NPC spawns over
// the 24 dungeon floor maps, WhatItDrops Forever loot, dondata ForeverDB
// Quest_Rates, and OneForAll camping objects / recipe stations. Canonical
// statements are written only to brand-new layers (client:item-spell-trigger,
// world:cmangos, annot:whatitdrops, annot:dondata-quest-rates) with lifted:
// guids, and only for (kind, entity_id) pairs already present in
// public.entities. Dry-run (default) parses everything and writes nothing.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

var validOnly = map[string]bool{
	"schema": true, "client": true, "cmangos": true,
	"whatitdrops": true, "dondata": true, "camping": true,
}

func parseOnly(s string) (map[string]bool, error) {
	if strings.TrimSpace(s) == "" || strings.TrimSpace(s) == "all" {
		return map[string]bool{"schema": true, "client": true, "cmangos": true,
			"whatitdrops": true, "dondata": true, "camping": true}, nil
	}
	out := map[string]bool{}
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if !validOnly[part] {
			return nil, fmt.Errorf("unknown --only value %q (valid: schema,client,cmangos,whatitdrops,dondata,camping)", part)
		}
		out[part] = true
	}
	return out, nil
}

type summary struct {
	Mode     string           `json:"mode"`
	Only     []string         `json:"only"`
	Applied  bool             `json:"applied"`
	Sources  map[string]any   `json:"sources"`
	Entities map[string]int64 `json:"entities,omitempty"`
	Layers   map[string]int64 `json:"lifted_layer_counts,omitempty"`
}

func main() {
	dsn := flag.String("dsn", os.Getenv("NOTTHOTT_DSN"), "PostgreSQL DSN (default: NOTTHOTT_DSN env)")
	apply := flag.Bool("apply", false, "write to the database (default: dry-run, zero writes)")
	onlyFlag := flag.String("only", "all", "comma list: schema,client,cmangos,whatitdrops,dondata,camping (default all)")
	allowProd := flag.Bool("allow-prod-rebaseline", false, "allow --apply writes to the prod database (requires --confirm-db too)")
	confirmDB := flag.String("confirm-db", "", "must equal the prod database name when --allow-prod-rebaseline is used on prod")
	flag.Parse()

	only, err := parseOnly(*onlyFlag)
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()

	// ---- Parse all selected sources first (no DB needed). ----
	var client *clientData
	var cmangos *cmangosData
	var wid *whatitdropsData
	var don *dondataData
	var camp *campingData
	if only["client"] {
		client, err = parseClient()
		if err != nil {
			log.Fatalf("parse client: %v", err)
		}
	}
	if only["cmangos"] {
		cmangos, err = parseCMaNGOS()
		if err != nil {
			log.Fatalf("parse cmangos: %v", err)
		}
	}
	if only["whatitdrops"] {
		wid, err = parseWhatItDrops()
		if err != nil {
			log.Fatalf("parse whatitdrops: %v", err)
		}
	}
	if only["dondata"] {
		don, err = parseDondata()
		if err != nil {
			log.Fatalf("parse dondata: %v", err)
		}
	}
	if only["camping"] {
		camp, err = parseOneForAll()
		if err != nil {
			log.Fatalf("parse oneforall: %v", err)
		}
	}

	sum := summary{
		Mode:    "dry-run",
		Only:    sortedKeys(only),
		Sources: map[string]any{},
	}
	if client != nil {
		sum.Sources["client"] = map[string]any{
			"source_join_rows": client.JoinRows, "source_triggers": len(client.Triggers),
			"pet_food_rows": len(client.PetFood),
		}
	}
	if cmangos != nil {
		sum.Sources["cmangos"] = map[string]any{
			"floors": len(cmangos.Floors), "source_points": cmangos.TotalPoints,
			"source_statements": len(cmangos.PointsByNPCMap),
		}
	}
	if wid != nil {
		sum.Sources["whatitdrops"] = map[string]any{
			"files": wid.Files, "d_lines": wid.DLines, "parsed_d_lines": wid.ParsedD,
			"source_edges": len(wid.Edges), "raw_records": len(wid.RawRecords),
		}
	}
	if don != nil {
		sum.Sources["dondata"] = map[string]any{
			"source_items": don.Items, "source_edges": len(don.Edges),
		}
	}
	if camp != nil {
		sum.Sources["camping"] = map[string]any{
			"source_objects": len(camp.Objects), "professions": camp.Professions,
			"source_station_links": len(camp.Stations),
		}
	}

	if !*apply {
		// Dry-run: zero writes. With a DSN, run SELECT-only canonical
		// estimates; without one, source counts above are the summary.
		if *dsn != "" {
			pool, err := openPool(ctx, *dsn)
			if err != nil {
				log.Fatalf("dry-run open pool: %v", err)
			}
			defer pool.Close()
			cs, err := loadCanonSets(ctx, pool)
			if err != nil {
				log.Fatalf("dry-run canon sets: %v", err)
			}
			addCanonicalEstimates(ctx, pool, cs, client, cmangos, wid, don, camp, sum.Sources)
		}
		printSummary(sum)
		return
	}

	// ---- Apply path. ----
	if *dsn == "" {
		log.Fatal("--apply requires --dsn or NOTTHOTT_DSN")
	}
	pool, err := openPool(ctx, *dsn)
	if err != nil {
		log.Fatalf("open pool: %v", err)
	}
	defer pool.Close()

	var dbName string
	if err := pool.QueryRow(ctx, `SELECT current_database()`).Scan(&dbName); err != nil {
		log.Fatalf("current_database: %v", err)
	}
	if !allowWriteToDatabase(dbName, *apply, *allowProd, *confirmDB) {
		log.Fatalf("refusing to write to database %q: prod writes require BOTH --allow-prod-rebaseline and --confirm-db=%s", dbName, prodDBName)
	}
	sum.Mode = "apply"
	sum.Applied = true

	var entitiesBefore int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.entities`).Scan(&entitiesBefore); err != nil {
		log.Fatalf("entities before: %v", err)
	}

	if err := oracle2.ApplySourceVaultSchema(ctx, pool); err != nil {
		log.Fatalf("apply source vault schema: %v", err)
	}

	cs, err := loadCanonSets(ctx, pool)
	if err != nil {
		log.Fatalf("load canon sets: %v", err)
	}

	// Pre-insert diagnostics that must observe pre-existing state.
	minus1 := 0
	if cmangos != nil {
		var ids []int64
		for k := range cmangos.PointsByNPCMap {
			var npc int64
			fmt.Sscanf(k, "%d|", &npc)
			if cs.NPCs[npc] && cs.NPCSpawns[npc] {
				ids = append(ids, npc)
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		minus1, err = countMinus1Covered(ctx, pool, ids)
		if err != nil {
			log.Fatalf("minus1 coverage: %v", err)
		}
	}
	zeroPrior := 0
	if don != nil {
		itemSet := map[int64]bool{}
		for _, e := range don.Edges {
			if cs.Items[e.ItemID] {
				itemSet[e.ItemID] = true
			}
		}
		var ids []int64
		for id := range itemSet {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		zeroPrior, err = dondataZeroPrior(ctx, pool, ids)
		if err != nil {
			log.Fatalf("dondata zero-prior: %v", err)
		}
	}

	var results []*loadResult
	if client != nil {
		r, err := loadClient(ctx, pool, cs, client)
		if err != nil {
			log.Fatalf("load client: %v", err)
		}
		results = append(results, r)
		sum.Sources["client"] = r.Counts
	}
	if cmangos != nil {
		r, err := loadCMaNGOS(ctx, pool, cs, cmangos, minus1)
		if err != nil {
			log.Fatalf("load cmangos: %v", err)
		}
		results = append(results, r)
		sum.Sources["cmangos"] = r.Counts
	}
	if wid != nil {
		r, err := loadWhatItDrops(ctx, pool, cs, wid)
		if err != nil {
			log.Fatalf("load whatitdrops: %v", err)
		}
		results = append(results, r)
		sum.Sources["whatitdrops"] = r.Counts
	}
	if don != nil {
		r, err := loadDondata(ctx, pool, cs, don, zeroPrior)
		if err != nil {
			log.Fatalf("load dondata: %v", err)
		}
		results = append(results, r)
		sum.Sources["dondata"] = r.Counts
	}
	if camp != nil {
		r, err := loadCamping(ctx, pool, cs, camp)
		if err != nil {
			log.Fatalf("load camping: %v", err)
		}
		results = append(results, r)
		sum.Sources["camping"] = r.Counts
	}

	// Canonical statements projection per brand-new layer. Hard invariant:
	// every projected (kind, entity_id) must already exist in public.entities
	// (zero new entities); assert before any upsert backfills rows.
	for _, r := range results {
		for _, s := range r.Statements {
			if !cs.All[s.Kind+":"+s.EntityID] {
				log.Fatalf("projection invariant violated: (%s,%s) not in public.entities (guid %s)", s.Kind, s.EntityID, s.GUID)
			}
		}
	}
	for _, r := range results {
		if r.Layer == "" || len(r.Statements) == 0 {
			continue
		}
		if _, err := oracle2.UpsertLayerStatements(ctx, pool, r.Layer, r.Statements); err != nil {
			log.Fatalf("upsert layer %s: %v", r.Layer, err)
		}
	}

	// references_ refresh for ALL lifted statements currently present
	// (preserves refs for layers not rebuilt in an --only run).
	refs, err := liftedStatementRefs(ctx, pool)
	if err != nil {
		log.Fatalf("lifted refs: %v", err)
	}
	if err := oracle2.ReplaceLiftedReferencesAndRefresh(ctx, pool, refs); err != nil {
		log.Fatalf("replace lifted references: %v", err)
	}

	var entitiesAfter int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.entities`).Scan(&entitiesAfter); err != nil {
		log.Fatalf("entities after: %v", err)
	}
	if entitiesAfter != entitiesBefore {
		log.Fatalf("entities count changed: before=%d after=%d (canonical projection must add ZERO entities)", entitiesBefore, entitiesAfter)
	}
	sum.Entities = map[string]int64{"before": entitiesBefore, "after": entitiesAfter}

	rows, err := pool.Query(ctx, `SELECT layer, count(*) FROM public.statements WHERE guid LIKE 'lifted:%' GROUP BY 1`)
	if err != nil {
		log.Fatalf("lifted layer counts: %v", err)
	}
	defer rows.Close()
	sum.Layers = map[string]int64{}
	for rows.Next() {
		var layer string
		var n int64
		if err := rows.Scan(&layer, &n); err != nil {
			log.Fatalf("lifted layer counts scan: %v", err)
		}
		sum.Layers[layer] = n
	}
	printSummary(sum)
}

func openPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(cctx, dsn)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(cctx); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func printSummary(sum summary) {
	b, err := json.MarshalIndent(sum, "", "  ")
	if err != nil {
		log.Fatalf("marshal summary: %v", err)
	}
	fmt.Println(string(b))
}

var layerRefInfo = map[string][2]string{
	"client:item-spell-trigger": {"", "client DB2 ItemXItemEffect+ItemEffect (build " + targetBuild + ")"},
	"world:cmangos":             {registryCMaNGOS.RepoURL, "CMaNGOS classic-db creature_1_12_1 interior projection"},
	"annot:whatitdrops":         {"https://github.com/SokratisV/WhatItDrops", "WhatItDrops Forever Vanilla loot (GPL-3.0)"},
	"annot:dondata-quest-rates": {registryForeverDBRates.RepoURL, dondataAttribution},
	"annot:oneforall-camping":   {registryOneForAll.RepoURL, "OneForAll camping (GPL-3.0-or-later)"},
}

func liftedStatementRefs(ctx context.Context, pool *pgxpool.Pool) ([]oracle2.ReferenceInput, error) {
	rows, err := pool.Query(ctx, `SELECT guid, layer FROM public.statements WHERE guid LIKE 'lifted:%' ORDER BY guid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var refs []oracle2.ReferenceInput
	for rows.Next() {
		var guid, layer string
		if err := rows.Scan(&guid, &layer); err != nil {
			return nil, err
		}
		info, ok := layerRefInfo[layer]
		url, note := "", "lifted canonical projection"
		if ok {
			url, note = info[0], info[1]
		}
		refs = append(refs, oracle2.ReferenceInput{GUID: guid, RefURL: url, RefNote: note})
	}
	return refs, rows.Err()
}

func addCanonicalEstimates(ctx context.Context, pool *pgxpool.Pool, cs *canonSets,
	client *clientData, cmangos *cmangosData, wid *whatitdropsData, don *dondataData, camp *campingData,
	sources map[string]any) {
	merge := func(name string, kv map[string]any) {
		cur, _ := sources[name].(map[string]any)
		if cur == nil {
			cur = map[string]any{}
			sources[name] = cur
		}
		for k, v := range kv {
			cur[k] = v
		}
	}
	if client != nil {
		n := 0
		for _, t := range client.Triggers {
			if cs.Items[t.ItemID] && cs.Spells[t.SpellID] {
				n++
			}
		}
		merge("client", map[string]any{"canonical_triggers": n})
	}
	if cmangos != nil {
		stmts, pts := 0, 0
		var ids []int64
		for k, p := range cmangos.PointsByNPCMap {
			var npc int64
			fmt.Sscanf(k, "%d|", &npc)
			if cs.NPCs[npc] && cs.NPCSpawns[npc] {
				stmts++
				pts += len(p)
				ids = append(ids, npc)
			}
		}
		merge("cmangos", map[string]any{"canonical_statements": stmts, "canonical_points": pts})
		if m1, err := countMinus1Covered(ctx, pool, ids); err == nil {
			merge("cmangos", map[string]any{"minus1_npc_covered": m1})
		}
	}
	if wid != nil {
		edges, items, npcs := 0, map[int64]bool{}, map[int64]bool{}
		ledgerEdges := 0
		for _, e := range wid.Edges {
			if cs.Items[e.ItemID] && cs.NPCs[e.NPCID] {
				ledgerEdges++
				if cs.ItemSources[e.ItemID] {
					edges++
					items[e.ItemID] = true
					npcs[e.NPCID] = true
				}
			}
		}
		merge("whatitdrops", map[string]any{"canonical_edges": edges, "canonical_items": len(items), "canonical_npcs": len(npcs), "ledger_edges": ledgerEdges})
	}
	if don != nil {
		edges, items := 0, map[int64]bool{}
		ledgerEdges, ledgerItems := 0, map[int64]bool{}
		for _, e := range don.Edges {
			if cs.Items[e.ItemID] && cs.NPCs[e.NPCID] {
				ledgerEdges++
				ledgerItems[e.ItemID] = true
				if cs.ItemSources[e.ItemID] {
					edges++
					items[e.ItemID] = true
				}
			}
		}
		merge("dondata", map[string]any{"canonical_edges": edges, "canonical_items": len(items), "ledger_edges": ledgerEdges, "ledger_items": len(ledgerItems)})
	}
	if camp != nil {
		rowsN, stations := 0, 0
		for _, o := range camp.Objects {
			if o.ItemID != nil && cs.Items[*o.ItemID] {
				rowsN++
			}
		}
		for _, s := range camp.Stations {
			if cs.Spells[s.RecipeSpellID] {
				stations++
			}
		}
		merge("camping", map[string]any{"canonical_table_rows": rowsN, "canonical_station_links": stations})
	}
}
