package askengine

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Hermetic checks for the Phase 1 SQL prefilter pattern extraction.
func TestPhase1FragLikePatterns(t *testing.T) {
	cases := []struct {
		frag string
		want []string
	}{
		{"Rhahk'Zor", []string{"rhahk", "zor"}},
		{"VanCleef", []string{"vancleef"}},
		{"Defias Miner", []string{"defias", "miner"}},
		{"The Missing Diplomat", []string{"diplomat", "missing"}},
		{"vAnClEeF", []string{"vancleef"}},
		{"Jo", []string{"jo"}},
		{"Ab", []string{"ab"}},
	}
	for _, tc := range cases {
		got, ok := fragLikePatterns(tc.frag)
		if !ok {
			t.Fatalf("fragLikePatterns(%q): ok=false", tc.frag)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("fragLikePatterns(%q) = %v, want %v", tc.frag, got, tc.want)
		}
	}
	if _, ok := fragLikePatterns(""); ok {
		t.Errorf("fragLikePatterns(\"\") ok=true, want false")
	}
	if got := escapeLike(`100%_x\y`); got != `100\%\_x\\y` {
		t.Errorf("escapeLike = %q", got)
	}
}

// legacy slices for parity reference (old v_field_provenance bulk queries
// copied verbatim; test-only, never in production code).
type phase1Legacy struct {
	titles    []questTitleRow
	world     map[int64]bool
	worldNPC  []npcNameRow
	locateNPC []npcNameRow
	items     []itemNameRow
}

func phase1LoadLegacy(t *testing.T, ctx context.Context, pool *pgxpool.Pool) phase1Legacy {
	t.Helper()
	leg := phase1Legacy{world: map[int64]bool{}}
	// pgWorldQuestIDs equivalent.
	rows, err := pool.Query(ctx, `SELECT DISTINCT entity_id FROM public.statements WHERE kind = 'quest' AND property = 'title' AND layer = 'world:questie'`)
	if err != nil {
		t.Fatalf("legacy world quest ids: %v", err)
	}
	for rows.Next() {
		var eid string
		if err := rows.Scan(&eid); err != nil {
			t.Fatalf("scan world quest id: %v", err)
		}
		if id, err := strconv.ParseInt(eid, 10, 64); err == nil {
			leg.world[id] = true
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatalf("legacy world quest ids: %v", err)
	}
	// Titles (old pgQuestTitles SQL).
	trows, err := pool.Query(ctx, `
SELECT entity_id, value_json #>> '{}', layer, COALESCE(target_build, '')
  FROM public.v_field_provenance
 WHERE kind = 'quest' AND property = 'title'
 ORDER BY (CASE WHEN entity_id ~ '^[0-9]+$' THEN entity_id::bigint ELSE 0 END) ASC`)
	if err != nil {
		t.Fatalf("legacy titles: %v", err)
	}
	for trows.Next() {
		var eid, title, layer, build string
		if err := trows.Scan(&eid, &title, &layer, &build); err != nil {
			t.Fatalf("scan title: %v", err)
		}
		id, err := strconv.ParseInt(eid, 10, 64)
		if err != nil {
			continue
		}
		leg.titles = append(leg.titles, questTitleRow{ID: id, Title: title, Layer: layer, Build: build, WorldExport: leg.world[id]})
	}
	trows.Close()
	npcLoad := func(layer string) []npcNameRow {
		q := `
SELECT entity_id, value_json #>> '{}', layer, COALESCE(target_build, '')
  FROM public.v_field_provenance
 WHERE kind = 'npc' AND property = 'name'`
		if layer != "" {
			q += " AND layer = 'world:questie'"
		}
		q += `
 ORDER BY (CASE WHEN entity_id ~ '^[0-9]+$' THEN entity_id::bigint ELSE 0 END) ASC`
		rr, err := pool.Query(ctx, q)
		if err != nil {
			t.Fatalf("legacy npc names: %v", err)
		}
		defer rr.Close()
		var out []npcNameRow
		for rr.Next() {
			var eid, name, lay, build string
			if err := rr.Scan(&eid, &name, &lay, &build); err != nil {
				t.Fatalf("scan npc name: %v", err)
			}
			id, err := strconv.ParseInt(eid, 10, 64)
			if err != nil {
				continue
			}
			out = append(out, npcNameRow{ID: id, Name: name, Layer: lay, Build: build})
		}
		return out
	}
	leg.worldNPC = npcLoad("world:questie")
	leg.locateNPC = npcLoad("")
	// Items (old pgClientItemNames SQL).
	irows, err := pool.Query(ctx, `
SELECT entity_id, value_json #>> '{}', layer, COALESCE(target_build, '')
  FROM public.v_field_provenance
 WHERE kind = 'item' AND property = 'name' AND layer = 'client'
 ORDER BY (CASE WHEN entity_id ~ '^[0-9]+$' THEN entity_id::bigint ELSE 0 END) ASC`)
	if err != nil {
		t.Fatalf("legacy items: %v", err)
	}
	for irows.Next() {
		var eid, name, layer, build string
		if err := irows.Scan(&eid, &name, &layer, &build); err != nil {
			t.Fatalf("scan item: %v", err)
		}
		id, err := strconv.ParseInt(eid, 10, 64)
		if err != nil {
			continue
		}
		leg.items = append(leg.items, itemNameRow{ID: id, Name: name, Layer: layer, Build: build})
	}
	irows.Close()
	return leg
}

func (l phase1Legacy) refResolveQuestByTitle(frag string) (int64, bool) {
	want := areaKey(frag)
	if want == "" {
		return 0, false
	}
	var matches []int64
	for _, q := range l.titles {
		if !q.WorldExport {
			continue
		}
		if areaKey(q.Title) == want {
			matches = append(matches, q.ID)
		}
	}
	if len(matches) == 0 {
		return 0, false
	}
	sort.Slice(matches, func(i, j int) bool { return matches[i] < matches[j] })
	return matches[0], true
}

func (l phase1Legacy) refExactNPC(frag string, allLayers bool) (int64, string, bool) {
	key := areaKey(frag)
	if key == "" {
		return 0, "", false
	}
	names := l.worldNPC
	if allLayers {
		names = l.locateNPC
	}
	var found []npcNameRow
	for _, n := range names {
		if areaKey(n.Name) == key {
			found = append(found, n)
		}
	}
	if len(found) == 1 {
		return found[0].ID, found[0].Name, true
	}
	return 0, "", false
}

// refResolveChainFocus replicates the pre-refactor resolveChainFocus
// classification on the legacy slices.
func (l phase1Legacy) refResolveChainFocus(ctx context.Context, pool *pgxpool.Pool, fragment string) (chainFocus, string) {
	if id, ok := parseQuestID(fragment); ok {
		if worldQuestExists(ctx, pool, id) {
			return chainFocus{id: id}, "ok"
		}
		return chainFocus{}, "not_found"
	}
	key := areaKey(fragment)
	if key == "" {
		return chainFocus{}, "not_found"
	}
	cleaned := regexpMustCompile(`(?i)^quest\s+`).ReplaceAllString(strings.TrimSpace(fragment), "")
	key = areaKey(cleaned)
	type qhit struct {
		id    int64
		title string
	}
	var qhits []qhit
	for _, q := range l.titles {
		if q.WorldExport {
			qhits = append(qhits, qhit{id: q.ID, title: q.Title})
		}
	}
	var exactQ, subQ []qhit
	for _, q := range qhits {
		switch {
		case areaKey(q.title) == key:
			exactQ = append(exactQ, q)
		case strings.Contains(areaKey(q.title), key):
			subQ = append(subQ, q)
		}
	}
	var itemHits, exactItems []mapCandidate
	for _, it := range l.items {
		if areaKey(it.Name) == key || strings.Contains(areaKey(it.Name), key) {
			cand := mapCandidate{Kind: "item", ID: it.ID, Name: it.Name}
			itemHits = append(itemHits, cand)
			if areaKey(it.Name) == key {
				exactItems = append(exactItems, cand)
			}
		}
	}
	if len(exactItems) > 0 && len(exactQ) > 0 {
		sort.Slice(exactQ, func(i, j int) bool { return exactQ[i].id < exactQ[j].id })
		cands := []mapCandidate{{Kind: "quest", ID: exactQ[0].id, Name: exactQ[0].title}}
		cands = append(cands, exactItems...)
		return chainFocus{cands: cands}, "ambiguous"
	}
	if len(exactQ) > 0 {
		sort.Slice(exactQ, func(i, j int) bool { return exactQ[i].id < exactQ[j].id })
		return chainFocus{id: exactQ[0].id, series: len(exactQ) > 1}, "ok"
	}
	if len(subQ) > 0 && len(itemHits) > 0 {
		sort.Slice(subQ, func(i, j int) bool { return subQ[i].id < subQ[j].id })
		cands := []mapCandidate{{Kind: "quest", ID: subQ[0].id, Name: subQ[0].title}, itemHits[0]}
		return chainFocus{cands: cands}, "ambiguous"
	}
	if len(subQ) > 0 {
		sort.Slice(subQ, func(i, j int) bool { return subQ[i].id < subQ[j].id })
		titlesSeen := map[string]bool{}
		for _, q := range subQ {
			titlesSeen[areaKey(q.title)] = true
		}
		if len(subQ) == 1 || len(titlesSeen) == 1 {
			return chainFocus{id: subQ[0].id, series: len(titlesSeen) == 1 && len(subQ) > 1}, "ok"
		}
		cands := make([]mapCandidate, 0, len(subQ))
		for _, q := range subQ {
			cands = append(cands, mapCandidate{Kind: "quest", ID: q.id, Name: q.title})
		}
		return chainFocus{cands: cands}, "ambiguous"
	}
	if len(itemHits) > 0 {
		return chainFocus{cands: itemHits}, "ambiguous"
	}
	return chainFocus{}, "not_found"
}

func phase1RespKey(r *Response) string {
	if r == nil {
		return "nil"
	}
	viewJSON, _ := json.Marshal(r.View)
	return fmt.Sprintf("%s|%s|%s|%+v|%s", r.Status, r.Intent, r.Reason, r.Entity, viewJSON)
}

// TestPhase1LiveParityPrefilter compares the new SQL-prefilter production
// paths against reference results computed from the legacy full slices
// over many diverse fragments. Runs only with NOTTHOTT_DSN set.
func TestPhase1LiveParityPrefilter(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("NOTTHOTT_DSN"))
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG parity test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect pg: %v", err)
	}
	defer pool.Close()

	leg := phase1LoadLegacy(t, ctx, pool)
	prodDeps := pgMapLocateDeps(pool)

	frags := []string{
		"VanCleef", "Defias Miner", "Gorishi Hive Guard", "Jitters",
		"Linen Cloth", "Melon Juice", "Head of VanCleef",
		"Call of Earth", "The Missing Diplomat", "Missing Diplomat",
		"Rhahk'Zor", "Ribbly's Crony", "Gwennyth Bly'Leggonde",
		"Xao'tsu", "Ug'thok", "Rak'shiri",
		"Jo", "Ab", "a", "vAnClEeF", "VANCLEEF", "defias miner",
		"Defias", "Miner", "Murloc", "Cloth", "Linen",
		"Nonexistent Gibberish Xyzzy", "Zzqqx Wormhole Deluxe",
		"The", "Quest 93", "Groundskeeper Lomar", "Lomar",
		"Edwin VanCleef", "van cleef", "Gorishi", "Hive Guard",
		"Melon", "Juice", "Diplomat", "Earth", "Call of",
		"Succubus", "Magrami Spectre", "Centaur Spectre",
		"quest Call of Earth", "  VanCleef  ", "VanCleef?",
	}
	// Generated real names from the legacy slices (stride picks).
	for i := 0; i < len(leg.locateNPC); i += 337 {
		frags = append(frags, leg.locateNPC[i].Name)
	}
	for i := 0; i < len(leg.titles); i += 211 {
		frags = append(frags, leg.titles[i].Title)
	}
	for i := 0; i < len(leg.items); i += 613 {
		frags = append(frags, leg.items[i].Name)
	}
	// Apostrophe-bearing real NPC names found in the data.
	apos := 0
	for _, n := range leg.locateNPC {
		if strings.Contains(n.Name, "'") && apos < 8 {
			frags = append(frags, n.Name)
			apos++
		}
	}
	if len(frags) < 80 {
		t.Fatalf("only %d fragments generated", len(frags))
	}

	cases := 0
	for _, frag := range frags {
		// Quest by title.
		gotID, gotOK := resolveQuestByTitle(ctx, pool, frag)
		wantID, wantOK := leg.refResolveQuestByTitle(frag)
		if gotID != wantID || gotOK != wantOK {
			t.Errorf("resolveQuestByTitle(%q) = (%d,%v), want (%d,%v)", frag, gotID, gotOK, wantID, wantOK)
		}
		// Exact NPC, both pools.
		for _, allLayers := range []bool{false, true} {
			gID, gName, gOK := exactNPCDeps(ctx, frag, prodDeps, allLayers)
			wID, wName, wOK := leg.refExactNPC(frag, allLayers)
			if gID != wID || gName != wName || gOK != wOK {
				t.Errorf("exactNPCDeps(%q, allLayers=%v) = (%d,%q,%v), want (%d,%q,%v)", frag, allLayers, gID, gName, gOK, wID, wName, wOK)
			}
		}
		// Chain focus.
		gFocus, gOutcome := resolveChainFocus(ctx, pool, frag)
		wFocus, wOutcome := leg.refResolveChainFocus(ctx, pool, frag)
		if gOutcome != wOutcome || gFocus.id != wFocus.id || gFocus.series != wFocus.series || fmt.Sprintf("%+v", gFocus.cands) != fmt.Sprintf("%+v", wFocus.cands) {
			t.Errorf("resolveChainFocus(%q) = (%+v,%q), want (%+v,%q)", frag, gFocus, gOutcome, wFocus, wOutcome)
		}
		cases++
	}

	// Map-locate parity on a subset: legacy fixture deps vs production deps.
	refDeps := pgMapLocateDeps(pool)
	refDeps.npcRowsForFrag = nil
	refDeps.worldNPCNames = func(ctx context.Context) ([]npcNameRow, error) { return leg.worldNPC, nil }
	refDeps.anyNPCNames = func(ctx context.Context) ([]npcNameRow, error) { return leg.locateNPC, nil }
	locateN := 40
	if len(frags) < locateN {
		locateN = len(frags)
	}
	for _, frag := range frags[:locateN] {
		text := "where is " + frag
		gotResp, err := queryMapLocate(ctx, pool, text)
		if err != nil {
			t.Fatalf("queryMapLocate(%q): %v", text, err)
		}
		wantResp, err := queryMapLocateWithDeps(ctx, pool, text, refDeps)
		if err != nil {
			t.Fatalf("queryMapLocateWithDeps(%q): %v", text, err)
		}
		if phase1RespKey(gotResp) != phase1RespKey(wantResp) {
			t.Errorf("map_locate parity(%q):\n got %s\nwant %s", text, phase1RespKey(gotResp), phase1RespKey(wantResp))
		}
		cases++
	}

	// By-IDs helpers vs legacy slices.
	{
		var ids []int64
		wantWorld := map[int64]npcNameRow{}
		for i := 0; i < len(leg.worldNPC) && i < 200; i += 7 {
			ids = append(ids, leg.worldNPC[i].ID)
			wantWorld[leg.worldNPC[i].ID] = leg.worldNPC[i]
		}
		for i := 0; i < len(leg.locateNPC) && i < 500; i += 101 {
			ids = append(ids, leg.locateNPC[i].ID) // may be non-world winners
		}
		ids = append(ids, 999999999)
		got, err := pgWorldNPCNamesByIDs(ctx, pool, ids)
		if err != nil {
			t.Fatalf("pgWorldNPCNamesByIDs: %v", err)
		}
		gotMap := map[int64]npcNameRow{}
		for _, r := range got {
			gotMap[r.ID] = r
		}
		for _, id := range ids {
			w, wok := wantWorld[id]
			g, gok := gotMap[id]
			if wok && (!gok || g.Name != w.Name || g.Layer != w.Layer) {
				t.Errorf("pgWorldNPCNamesByIDs id %d = (%+v,%v), want %+v", id, g, gok, w)
			}
			if !wok {
				// Ids sampled from locateNPC beyond the world sample must
				// match the legacy world slice exactly.
				if _, inWorld := indexNPC(leg.worldNPC, id); !inWorld && gok {
					t.Errorf("pgWorldNPCNamesByIDs id %d present, legacy world slice absent", id)
				}
			}
		}
		var qids []int64
		wantQ := map[int64]questTitleRow{}
		for i := 0; i < len(leg.titles) && i < 200; i += 9 {
			qids = append(qids, leg.titles[i].ID)
			wantQ[leg.titles[i].ID] = leg.titles[i]
		}
		qids = append(qids, 999999999)
		gotQ, err := pgQuestTitlesByIDs(ctx, pool, qids)
		if err != nil {
			t.Fatalf("pgQuestTitlesByIDs: %v", err)
		}
		if len(gotQ) != len(wantQ) {
			t.Errorf("pgQuestTitlesByIDs returned %d rows, want %d", len(gotQ), len(wantQ))
		}
		for _, r := range gotQ {
			w, ok := wantQ[r.ID]
			if !ok || r.Title != w.Title || r.WorldExport != w.WorldExport {
				t.Errorf("pgQuestTitlesByIDs id %d = %+v, want %+v", r.ID, r, w)
			}
		}
		cases += 2
	}

	if cases < 80 {
		t.Fatalf("only %d parity cases ran", cases)
	}
	t.Logf("phase1 live parity: frags=%d cases=%d mismatches=0", len(frags), cases)
}

func indexNPC(rows []npcNameRow, id int64) (npcNameRow, bool) {
	for _, r := range rows {
		if r.ID == id {
			return r, true
		}
	}
	return npcNameRow{}, false
}
