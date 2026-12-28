package askengine

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/ianweedlun/notthott/head/internal/gatekit"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func areaGateGetJSON(t *testing.T, base, path string) map[string]any {
	t.Helper()
	m := map[string]any{}
	gatekit.GetJSON(t, base, path, &m)
	return m
}

func areaGateAsk(t *testing.T, base, q string) map[string]any {
	t.Helper()
	return areaGateGetJSON(t, base, "/api/v1/ask?"+url.Values{"q": {q}}.Encode())
}

func areaGateView(t *testing.T, m map[string]any) map[string]any {
	t.Helper()
	v, ok := m["view"].(map[string]any)
	if !ok {
		t.Fatalf("view missing/null: intent=%v status=%v reason=%v", m["intent"], m["status"], m["reason"])
	}
	return v
}

func areaGateSubMap(t *testing.T, m map[string]any, key string) map[string]any {
	t.Helper()
	v, ok := m[key].(map[string]any)
	if !ok {
		t.Fatalf("expected map key %q, got %T (%v)", key, m[key], m[key])
	}
	return v
}

func areaGateDeepEqualJSON(a, b any) bool {
	aj, _ := json.Marshal(a)
	bj, _ := json.Marshal(b)
	var av, bv any
	_ = json.Unmarshal(aj, &av)
	_ = json.Unmarshal(bj, &bv)
	return reflect.DeepEqual(av, bv)
}

func areaGateInt(m map[string]any, k string) int64 {
	switch v := m[k].(type) {
	case float64:
		return int64(v)
	case int64:
		return v
	}
	return -1
}

// TestAreaFactsGateLive is the binding live gatekit gate for area zone facts and
// dungeon stats on `area` (opt-in on NOTTHOTT_DSN, read-only pool + preview).
func TestAreaFactsGateLive(t *testing.T) {
	pool := gatekit.ReadOnlyPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	base := gatekit.StartServer(t)

	// 1. Zone 44 by ID: level_range 1:1 with /api/v1/zones/44; counts equal SQL.
	z44 := areaGateAsk(t, base, "what is zone 44")
	if z44["intent"] != "area" || z44["status"] != "answered" {
		t.Fatalf("what is zone 44: intent=%v status=%v main=%v", z44["intent"], z44["status"], z44["main"])
	}
	v44 := areaGateView(t, z44)
	zf44 := areaGateSubMap(t, v44, "zone_facts")
	zapi44 := areaGateGetJSON(t, base, "/api/v1/zones/44")
	if zf44["name"] != areaGateSubMap(t, zapi44, "fields")["name"] || zf44["name"] != "Redridge Mountains" {
		t.Errorf("zone 44 name mismatch: zf=%v api=%v", zf44["name"], zapi44["fields"])
	}
	if !areaGateDeepEqualJSON(zf44["level_range"], zapi44["level_range"]) {
		t.Errorf("zone 44 level_range != /api/v1/zones/44 level_range")
	}
	lr44 := areaGateSubMap(t, zapi44, "level_range")
	if zf44["level_min"] != lr44["min"] || zf44["level_max"] != lr44["max"] || zf44["level_label"] != lr44["label"] {
		t.Errorf("zone 44 level min/max/label mismatch: zf=%v api=%v", zf44, lr44)
	}
	// Independent SQL count oracle (not using production memo/helpers).
	wantCounts := map[string]int64{}
	cRows, err := pool.Query(ctx, `SELECT kind, count(*)::bigint FROM public.v_field_provenance
		WHERE kind IN ('quest','npc','object') AND property = 'zone' AND layer = 'world:questie'
		  AND (value_json #>> '{}') = '44' GROUP BY kind`)
	if err != nil {
		t.Fatal(err)
	}
	for cRows.Next() {
		var k string
		var n int64
		if err := cRows.Scan(&k, &n); err != nil {
			cRows.Close()
			t.Fatal(err)
		}
		wantCounts[k] = n
	}
	cRows.Close()
	if err := cRows.Err(); err != nil {
		t.Fatal(err)
	}
	if areaGateInt(zf44, "quest_count") != wantCounts["quest"] ||
		areaGateInt(zf44, "npc_count") != wantCounts["npc"] ||
		areaGateInt(zf44, "object_count") != wantCounts["object"] {
		t.Errorf("zone 44 counts zf=(%v,%v,%v) != SQL=(%v,%v,%v)",
			zf44["quest_count"], zf44["npc_count"], zf44["object_count"],
			wantCounts["quest"], wantCounts["npc"], wantCounts["object"])
	}
	for _, lk := range []string{"quest_count_layer", "npc_count_layer", "object_count_layer"} {
		if zf44[lk] != "world:questie" {
			t.Errorf("zone 44 %s = %v, want world:questie layer label", lk, zf44[lk])
		}
	}

	// Named zone phrasing and zone level-range phrasing route to area, never item.fact.
	named := areaGateAsk(t, base, "what is Elwynn Forest")
	if named["intent"] != "area" || named["status"] != "answered" {
		t.Fatalf("what is Elwynn Forest: intent=%v status=%v main=%v", named["intent"], named["status"], named["main"])
	}
	if areaGateSubMap(t, areaGateView(t, named), "zone_facts")["name"] != "Elwynn Forest" {
		t.Errorf("Elwynn Forest facts name wrong: %v", named["main"])
	}
	lr12q := areaGateAsk(t, base, "level range of zone 12")
	if lr12q["intent"] != "area" || lr12q["status"] != "answered" {
		t.Fatalf("level range of zone 12: intent=%v status=%v main=%v", lr12q["intent"], lr12q["status"], lr12q["main"])
	}
	zapi12 := areaGateGetJSON(t, base, "/api/v1/zones/12")
	if !areaGateDeepEqualJSON(areaGateSubMap(t, areaGateView(t, lr12q), "zone_facts")["level_range"], zapi12["level_range"]) {
		t.Errorf("zone 12 level_range != /api/v1/zones/12 level_range")
	}

	// 2. what's in Deadmines: dungeon fields match /api/v1/dungeons/36, 5 quests remain, gaps visible.
	dead := areaGateAsk(t, base, "what's in Deadmines")
	if dead["intent"] != "area" || dead["status"] != "answered" {
		t.Fatalf("what's in Deadmines: intent=%v status=%v", dead["intent"], dead["status"])
	}
	vd := areaGateView(t, dead)
	ds := areaGateSubMap(t, vd, "dungeon_stats")
	dapi := areaGateGetJSON(t, base, "/api/v1/dungeons/36")
	dfields := areaGateSubMap(t, dapi, "fields")
	for _, k := range []string{"encounter_count", "min_level", "max_level_suggestion", "max_players", "entrance", "loot_sources_total"} {
		if !areaGateDeepEqualJSON(ds[k], dfields[k]) {
			t.Errorf("dungeon_stats.%s = %v != /api/v1/dungeons/36 fields.%s = %v", k, ds[k], k, dfields[k])
		}
	}
	// Label honesty: loot_sources_total matches entry count, distinct item count labelled separately.
	lootList, _ := dfields["loot_sources"].([]any)
	if ds["loot_sources_total"] != float64(len(lootList)) || len(lootList) == 0 {
		t.Errorf("Deadmines loot_sources_total %v != len(loot_sources) %d", ds["loot_sources_total"], len(lootList))
	}
	if areaGateInt(ds, "loot_item_count") == areaGateInt(ds, "loot_sources_total") {
		t.Errorf("expected distinct item count to differ from source-entry count for Deadmines")
	}
	// Pre-existing 5 quests identical to plain area quest list for the same zone.
	plainQ := areaGateAsk(t, base, "quests in zone 1581")
	plainRows, _ := areaGateView(t, plainQ)["rows"].([]any)
	deadRows, _ := vd["rows"].([]any)
	if len(deadRows) != 5 || areaGateInt(vd, "total_matching") != 5 || len(plainRows) != len(deadRows) {
		t.Fatalf("Deadmines quest rows count=%d total=%v plain=%d, want 5", len(deadRows), vd["total_matching"], len(plainRows))
	}
	for i := range deadRows {
		dr, pr := deadRows[i].(map[string]any), plainRows[i].(map[string]any)
		if dr["id"] != pr["id"] || dr["title"] != pr["title"] {
			t.Errorf("Deadmines quest row %d changed: got %v plain %v", i, dr, pr)
		}
	}
	gapCodes := map[string]bool{}
	for _, g := range vd["gaps"].([]any) {
		gapCodes[g.(map[string]any)["code"].(string)] = true
	}
	if !gapCodes["side_not_recorded"] {
		t.Errorf("expected gap side_not_recorded visible in view.gaps, got %v", vd["gaps"])
	}
	dsGapVisible := strings.Contains(fmt.Sprint(ds["gaps"]), "zone_not_recorded") && strings.Contains(fmt.Sprint(dead["body"]), "zone_not_recorded")
	if !dsGapVisible {
		t.Errorf("expected zone_not_recorded visible in dungeon_stats.gaps and body: ds.gaps=%v body=%v", ds["gaps"], dead["body"])
	}
	dapiGaps := map[string]bool{}
	for _, g := range dapi["gaps"].([]any) {
		dapiGaps[g.(string)] = true
	}
	if !dapiGaps["zone_not_recorded"] {
		t.Fatalf("expected /api/v1/dungeons/36 to carry zone_not_recorded gap, got %v", dapi["gaps"])
	}

	stDH, htmlDH := gatekit.RawGet(t, base, "/ask?"+url.Values{"q": {"what's in Deadmines"}}.Encode())
	if stDH != 200 || !strings.Contains(htmlDH, "zone_not_recorded") || !strings.Contains(htmlDH, "side") {
		t.Errorf("Deadmines HTML missing zone_not_recorded or gap labels: status=%d", stDH)
	}

	// Unknown zone/dungeon IDs: explicit not_found, never fabricated facts.
	for _, uq := range []string{"what is zone 999999", "what's in dungeon 999999", "what's in zone 999999"} {
		um := areaGateAsk(t, base, uq)
		if um["status"] != "not_found" || um["intent"] != "area" {
			t.Errorf("%q: status=%v intent=%v, want not_found/area", uq, um["status"], um["intent"])
		}
		if um["view"] != nil {
			t.Errorf("%q: not_found envelope view must be null, got %v", uq, um["view"])
		}
	}
	west := areaGateAsk(t, base, "quests in Westfall")
	if west["intent"] != "area" || west["status"] != "answered" || west["main"] != "35 quests in Westfall" {
		t.Errorf("existing Westfall quest query changed: %v %v %v", west["intent"], west["status"], west["main"])
	}

	// 3. 10/10 sampled answers cross-checked equal to record APIs + HTML no-JS parity + density.
	zoneIDs := []int64{44, 12, 40, 3, 1519}
	for _, zid := range zoneIDs {
		q := fmt.Sprintf("what is zone %d", zid)
		m := areaGateAsk(t, base, q)
		zv := areaGateSubMap(t, areaGateView(t, m), "zone_facts")
		zr := areaGateGetJSON(t, base, fmt.Sprintf("/api/v1/zones/%d", zid))
		if m["status"] != "answered" || m["intent"] != "area" {
			t.Errorf("sample zone %d status=%v intent=%v", zid, m["status"], m["intent"])
		}
		if !areaGateDeepEqualJSON(zv["level_range"], zr["level_range"]) || zv["name"] != areaGateSubMap(t, zr, "fields")["name"] {
			t.Errorf("sample zone %d level_range/name mismatch vs /api/v1/zones/%d", zid, zid)
		}
		areaGateCheckHTMLParityAndDensity(t, base, q, m, fmt.Sprintf("%d", zid))
	}
	dungeonIDs := []int64{36, 33, 34, 70, 90}
	for _, did := range dungeonIDs {
		q := fmt.Sprintf("what's in dungeon %d", did)
		m := areaGateAsk(t, base, q)
		dv := areaGateSubMap(t, areaGateView(t, m), "dungeon_stats")
		dr := areaGateGetJSON(t, base, fmt.Sprintf("/api/v1/dungeons/%d", did))
		df := areaGateSubMap(t, dr, "fields")
		if m["status"] != "answered" || m["intent"] != "area" {
			t.Errorf("sample dungeon %d status=%v intent=%v", did, m["status"], m["intent"])
		}
		for _, k := range []string{"encounter_count", "min_level", "max_level_suggestion", "max_players", "entrance", "loot_sources_total"} {
			if !areaGateDeepEqualJSON(dv[k], df[k]) {
				t.Errorf("sample dungeon %d %s mismatch: ask=%v api=%v", did, k, dv[k], df[k])
			}
		}
		areaGateCheckHTMLParityAndDensity(t, base, q, m, fmt.Sprintf("%d", did))
	}

	// Provenance layer labels present in API provenance and HTML provenance drawer.
	provStr := fmt.Sprint(z44["provenance"])
	for _, want := range []string{"world:questie", "client", "oracle:zone_levels"} {
		if !strings.Contains(provStr, want) {
			t.Errorf("zone 44 API provenance missing layer %q: %v", want, z44["provenance"])
		}
	}
	stH, h44 := gatekit.RawGet(t, base, "/ask?"+url.Values{"q": {"what is zone 44"}}.Encode())
	if stH != 200 || !strings.Contains(h44, "Where this came from") || !strings.Contains(h44, "warcraft_wiki_curated") {
		t.Errorf("zone 44 HTML missing provenance drawer or level label: status=%d", stH)
	}

	// Fold parity: zone-scoped loader matches full loadAreaQuests fold on 2 zones.
	allQ, err := loadAreaQuests(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	for _, zid := range []int64{44, 1581} {
		fastQ, err := loadAreaQuestsForZone(ctx, pool, zid)
		if err != nil {
			t.Fatal(err)
		}
		var fullIDs []int64
		for _, q := range allQ {
			if q.hasZone && q.zone == zid {
				fullIDs = append(fullIDs, q.id)
			}
		}
		sort.Slice(fullIDs, func(i, j int) bool { return fullIDs[i] < fullIDs[j] })
		var fastIDs []int64
		for _, q := range fastQ {
			fastIDs = append(fastIDs, q.id)
		}
		sort.Slice(fastIDs, func(i, j int) bool { return fastIDs[i] < fastIDs[j] })
		if !reflect.DeepEqual(fastIDs, fullIDs) {
			t.Errorf("zone %d fast quest IDs != full loadAreaQuests IDs (%d vs %d)", zid, len(fastIDs), len(fullIDs))
		}
	}

	// 4. Warm p95 < 100 ms over 60 measured requests (10 warmup) on read-only prod DSN.
	for _, q := range []string{"what is zone 44", "what's in Deadmines"} {
		p := "/api/v1/ask?" + url.Values{"q": {q}}.Encode()
		for i := 0; i < 10; i++ {
			_ = areaGateGetJSON(t, base, p)
		}
		times := make([]float64, 0, 60)
		for i := 0; i < 60; i++ {
			t0 := time.Now()
			m := areaGateGetJSON(t, base, p)
			dt := float64(time.Since(t0).Nanoseconds()) / 1e6
			if m["status"] != "answered" {
				t.Fatalf("perf probe %q non-answered status %v", q, m["status"])
			}
			times = append(times, dt)
		}
		sort.Float64s(times)
		p95 := times[int(math.Ceil(0.95*float64(len(times))))-1]
		t.Logf("PERF %q n=60 p50=%.2fms p95=%.2fms max=%.2fms", q, times[len(times)/2], p95, times[len(times)-1])
		if p95 >= 100.0 {
			t.Errorf("perf p95 for %q = %.2f ms, want < 100 ms", q, p95)
		}
	}
}

func areaGateCheckHTMLParityAndDensity(t *testing.T, base, q string, m map[string]any, label string) {
	t.Helper()
	st, html := gatekit.RawGet(t, base, "/ask?"+url.Values{"q": {q}}.Encode())
	if st != 200 {
		t.Errorf("%s: /ask HTML status %d", label, st)
		return
	}
	mainTxt, _ := m["main"].(string)
	if mainTxt != "" && !strings.Contains(html, mainTxt) {
		t.Errorf("%s: HTML missing API main %q", label, mainTxt)
	}
	v := areaGateView(t, m)
	rows, _ := v["rows"].([]any)
	gotQuestRows := strings.Count(html, `data-area-quest-row="1"`)
	if gotQuestRows != len(rows) {
		t.Errorf("%s: HTML quest row count %d != API rows %d (fallback list broken)", label, gotQuestRows, len(rows))
	}
	hasFactsDiv := strings.Contains(html, `data-area-zone-facts="1"`) || strings.Contains(html, `data-area-dungeon-stats="1"`)
	if !hasFactsDiv {
		t.Errorf("%s: HTML missing area facts block", label)
	}
	dc := semtest.MeasureHTML(html)
	t.Logf("DENSITY %s reading=%d map_label=%d", label, dc.Reading, dc.MapLabelWords)
	if dc.Reading > 800 {
		t.Errorf("%s: /ask reading words %d > 800 cap", label, dc.Reading)
	}
}
