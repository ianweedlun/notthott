package askengine

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ianweedlun/notthott/head/internal/gatekit"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

var inPlaceAskHTMLNPCRe = regexp.MustCompile(`href="/npcs/(\d+)"[^>]*>\[([^\]]*)\]`)

func inPlaceAskGetMap(t *testing.T, base, path string) map[string]any {
	t.Helper()
	var m map[string]any
	gatekit.GetJSON(t, base, path, &m)
	return m
}

func inPlaceAskViewMap(t *testing.T, m map[string]any) map[string]any {
	t.Helper()
	v, ok := m["view"].(map[string]any)
	if !ok {
		t.Fatalf("view missing or null in %v (status=%v reason=%v)", m["intent"], m["status"], m["reason"])
	}
	return v
}

func inPlaceAskRowNPCIDs(t *testing.T, rowsAny any) []int64 {
	t.Helper()
	arr, ok := rowsAny.([]any)
	if !ok {
		t.Fatalf("rows not a list: %T", rowsAny)
	}
	out := make([]int64, 0, len(arr))
	for _, r := range arr {
		m, ok := r.(map[string]any)
		if !ok {
			t.Fatalf("row not an object: %T", r)
		}
		idf, ok := m["npc_id"].(float64)
		if !ok {
			t.Fatalf("row npc_id missing/not number: %v", m["npc_id"])
		}
		out = append(out, int64(idf))
	}
	return out
}

func equalInt64Slices(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestTrainersInPlaceResolverParityLivePG(t *testing.T) {
	pool := gatekit.ReadOnlyPool(t)
	ctx := context.Background()
	places := []string{"stormwind", "Stormwind City", "Elwynn Forest", "westfall", "ironforge", "storm_ind", "#1519", "zone 1519"}
	for _, place := range places {
		var zoneIDPtr *int64
		if m := expandZoneIDTargetRe.FindStringSubmatch(place); m != nil {
			id, _ := strconv.ParseInt(m[1], 10, 64)
			zoneIDPtr = &id
		}
		want, _, err := resolveTrainerZoneHits(ctx, pool, zoneIDPtr, place)
		if err != nil {
			t.Fatalf("resolveTrainerZoneHits(%q): %v", place, err)
		}
		got, discarded, _, err := resolveTrainersInPlaceZone(ctx, pool, place)
		if err != nil {
			t.Fatalf("resolveTrainersInPlaceZone(%q): %v", place, err)
		}
		if len(got) != len(want) {
			t.Fatalf("%q hit count %d != reference %d", place, len(got), len(want))
		}
		for i := range got {
			if got[i].ID != want[i].ID {
				t.Errorf("%q hit[%d] id %d != reference %d", place, i, got[i].ID, want[i].ID)
			}
			for _, d := range discarded {
				if d == got[i].ID {
					t.Errorf("%q discarded id %d is also a surviving hit", place, d)
				}
			}
		}
		switch place {
		case "Stormwind City":
			if len(got) != 1 || got[0].ID != 1519 || !slicesContainsInt64(discarded, 16509) {
				t.Errorf("Stormwind City: got=%+v discarded=%v, want [1519] discarding 16509", got, discarded)
			}
		case "Elwynn Forest":
			if len(got) != 1 || got[0].ID != 12 || !slicesContainsInt64(discarded, 16118) || !slicesContainsInt64(discarded, 16147) || !slicesContainsInt64(discarded, 16510) {
				t.Errorf("Elwynn Forest: got=%+v discarded=%v, want [12] discarding 16118/16147/16510", got, discarded)
			}
		case "westfall":
			if len(got) != 1 || got[0].ID != 40 {
				t.Errorf("westfall resolved to %+v, want zone 40", got)
			}
		case "storm_ind":
			if len(got) != 0 {
				t.Errorf("storm_ind matched zones %+v, want literal non-match", got)
			}
		}
	}
}

func slicesContainsInt64(s []int64, v int64) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// TestTrainersInPlaceAskLiveGate is the live spare-port gatekit gate for the
// trainers.in_place Ask intent (opt-in on NOTTHOTT_DSN, never port 8123).
func TestTrainersInPlaceAskLiveGate(t *testing.T) {
	pool := gatekit.ReadOnlyPool(t) // checks LiveDSN before starting server
	var one int
	if err := pool.QueryRow(context.Background(), "SELECT 1").Scan(&one); err != nil || one != 1 {
		t.Fatalf("read-only pool probe failed: one=%d err=%v", one, err)
	}
	base := gatekit.StartServer(t)

	// 1. Zone resolution, row ids/totals/fields parity with both slice-1 surfaces.
	cases := []struct {
		q         string
		zone      string
		zoneID    int64
		wantTotal int
	}{
		{"trainers in stormwind", "1519", 1519, 32},
		{"trainers in ironforge", "1537", 1537, 32},
		{"trainers in orgrimmar", "1637", 1637, 30},
		{"trainers in elwynn forest", "12", 12, 15},
		{"trainers in stormwind city", "1519", 1519, 32},
		{"trainers in thunder bluff", "1638", 1638, 26},
		{"trainers in undercity", "1497", 1497, 24},
		{"trainers in darnassus", "1657", 1657, 24},
		{"trainers in #1519", "1519", 1519, 32},
		{"trainers in zone 1519", "1519", 1519, 32},
	}
	for _, tc := range cases {
		m := inPlaceAskGetMap(t, base, "/api/v1/ask?"+url.Values{"q": {tc.q}}.Encode())
		if m["status"] != "answered" || m["intent"] != "trainers.in_place" {
			t.Fatalf("%q: status=%v intent=%v", tc.q, m["status"], m["intent"])
		}
		mainTxt, _ := m["main"].(string)
		if mainTxt == "" || !strings.Contains(mainTxt, strconv.Itoa(tc.wantTotal)) {
			t.Errorf("%q: main = %q, want total %d", tc.q, mainTxt, tc.wantTotal)
		}
		v := inPlaceAskViewMap(t, m)
		if v["kind"] != "trainers_in_place" || v["mode"] != "trainers_in_place" || v["total_matching"] != float64(tc.wantTotal) {
			t.Fatalf("%q: view meta wrong: kind=%v mode=%v total=%v", tc.q, v["kind"], v["mode"], v["total_matching"])
		}
		if tc.zoneID != 0 {
			vz, ok := v["zone"].(map[string]any)
			if !ok || vz["id"] != float64(tc.zoneID) {
				t.Errorf("%q: view.zone = %v, want id %d", tc.q, v["zone"], tc.zoneID)
			}
		}
		askIDs := inPlaceAskRowNPCIDs(t, v["rows"])
		if len(askIDs) != tc.wantTotal {
			t.Fatalf("%q: ask rows=%d, want %d", tc.q, len(askIDs), tc.wantTotal)
		}
		// Row field contract + provenance labels on first row.
		r0 := v["rows"].([]any)[0].(map[string]any)
		for _, k := range []string{"npc_id", "name", "label", "subname", "zone_id", "zone_state", "zone_name", "href", "label_basis", "provenance", "layer", "build"} {
			if _, ok := r0[k]; !ok {
				t.Errorf("%q: view row missing field %q", tc.q, k)
			}
		}
		if r0["label_basis"] != "npc.subname" || !strings.Contains(fmt.Sprint(r0["provenance"]), "world:polestar") {
			t.Errorf("%q: row provenance/label_basis wrong: %v / %v", tc.q, r0["label_basis"], r0["provenance"])
		}

		// API listing parity: exact ordered npc_ids and row fields.
		api := inPlaceAskGetMap(t, base, "/api/v1/trainers/in_place?"+url.Values{"zone": {tc.zone}, "page_size": {"200"}}.Encode())
		if api["total"] != float64(tc.wantTotal) {
			t.Fatalf("%q: /api/v1/trainers/in_place total=%v, want %d", tc.q, api["total"], tc.wantTotal)
		}
		apiIDs := inPlaceAskRowNPCIDs(t, api["rows"])
		if !equalInt64Slices(askIDs, apiIDs) {
			t.Errorf("%q: ask npc_ids != /api/v1/trainers/in_place npc_ids (%v vs %v)", tc.q, askIDs, apiIDs)
		}
		apiRows := api["rows"].([]any)
		askRows := v["rows"].([]any)
		for i := range askRows {
			ar := apiRows[i].(map[string]any)
			qr := askRows[i].(map[string]any)
			if ar["label"] != qr["label"] || ar["zone_id"] != qr["zone_id"] || ar["zone_state"] != qr["zone_state"] || ar["zone_name"] != qr["zone_name"] {
				t.Fatalf("%q row %d field parity mismatch", tc.q, i)
			}
		}

		// HTML browse listing parity (page_size=60 covers these zone totals).
		browseStatus, browseHTML := gatekit.RawGet(t, base, "/trainers/in_place?"+url.Values{"zone": {tc.zone}, "page_size": {"60"}}.Encode())
		if browseStatus != 200 {
			t.Fatalf("%q: browse HTML status %d", tc.q, browseStatus)
		}
		matches := inPlaceAskHTMLNPCRe.FindAllStringSubmatch(browseHTML, -1)
		htmlIDs := make([]int64, 0, len(matches))
		seenHTML := map[int64]bool{}
		for _, mm := range matches {
			id, _ := strconv.ParseInt(mm[1], 10, 64)
			if !seenHTML[id] {
				seenHTML[id] = true
				htmlIDs = append(htmlIDs, id)
			}
		}
		if !equalInt64Slices(askIDs, htmlIDs) {
			t.Errorf("%q: ask npc_ids != /trainers/in_place HTML npc_ids (%d vs %d ids)", tc.q, len(askIDs), len(htmlIDs))
		}

		// Ask SSR HTML (/ask?q=...): main + bracket links + provenance drawer sibling + JS-off rows.
		askPath := "/ask?" + url.Values{"q": {tc.q}}.Encode()
		askHTML := inPlaceAskHTMLGet(t, base, askPath)
		if !strings.Contains(askHTML, `data-view-kind="trainers_in_place"`) || !strings.Contains(askHTML, mainTxt) {
			t.Errorf("%q: /ask HTML missing view or main (%q)", tc.q, mainTxt)
		}
		if gotRows := strings.Count(askHTML, `data-rows-view-row="1"`); gotRows != tc.wantTotal {
			t.Errorf("%q: /ask SSR data-rows-view-row count=%d, want %d", tc.q, gotRows, tc.wantTotal)
		}
		if strings.Count(askHTML, "[") == 0 || !strings.Contains(askHTML, "Where this came from") {
			t.Errorf("%q: /ask HTML missing bracket links or provenance summary", tc.q)
		}
		provIdx := strings.Index(askHTML, "Where this came from")
		if provIdx > 0 && !strings.Contains(askHTML[:provIdx], "</section>") {
			t.Errorf("%q: provenance disclosure is not sibling after answer section", tc.q)
		}
		if provIdx > 0 && !strings.Contains(askHTML[provIdx:], "world:polestar (1.60.1.71619)") {
			t.Errorf("%q: provenance drawer missing PG/export build label", tc.q)
		}
	}

	// 2. Provenance literals + 14-id divergence on JSON and HTML.
	mSW := inPlaceAskGetMap(t, base, "/api/v1/ask?q=trainers+in+stormwind")
	mj, _ := json.Marshal(mSW)
	for _, lit := range []string{"oracle-v1.4-2026-12-23", "world:polestar", "1.60.1.71619", "differ on 14 ids", "3702", "zone 148"} {
		if !strings.Contains(string(mj), lit) {
			t.Errorf("ask JSON missing provenance/divergence literal %q", lit)
		}
	}
	// Duplicate discarded IDs disclosed in Stormwind City / Elwynn Forest answers.
	for q, disc := range map[string]string{"trainers in stormwind city": "16509", "trainers in elwynn forest": "16118"} {
		mm := inPlaceAskGetMap(t, base, "/api/v1/ask?"+url.Values{"q": {q}}.Encode())
		if !strings.Contains(fmt.Sprint(mm["body"]), disc) {
			t.Errorf("%q body must disclose discarded zone id %s: %v", q, disc, mm["body"])
		}
	}

	// 3. Honest zero vs unknown zone + bare cap/truncation + zone 148 source dependence.
	zm := inPlaceAskGetMap(t, base, "/api/v1/ask?q=trainers+in+westfall")
	if zm["status"] != "not_found" || zm["reason"] != "zone_has_no_recorded_trainer_labels" || zm["intent"] != "trainers.in_place" || zm["view"] != nil {
		t.Fatalf("westfall zero wrong: status=%v reason=%v view=%v", zm["status"], zm["reason"], zm["view"])
	}
	if !strings.Contains(fmt.Sprint(zm["main"]), "0 held labels") || !strings.Contains(fmt.Sprint(zm["body"]), "measured empty set") {
		t.Errorf("westfall copy missing 0-held-labels / measured empty set: %v / %v", zm["main"], zm["body"])
	}
	zHTML := inPlaceAskHTMLGet(t, base, "/ask?q=trainers+in+westfall")
	if !strings.Contains(zHTML, "0 held labels in Westfall") || !strings.Contains(zHTML, "measured empty set") {
		t.Errorf("/ask westfall HTML missing honest zero copy")
	}
	nm := inPlaceAskGetMap(t, base, "/api/v1/ask?q=trainers+in+storm_ind")
	if nm["status"] != "not_found" || nm["reason"] != "zone_not_found" {
		t.Errorf("storm_ind: status=%v reason=%v, want not_found/zone_not_found (distinct from measured zero)", nm["status"], nm["reason"])
	}

	bare := inPlaceAskGetMap(t, base, "/api/v1/ask?q=trainers")
	bv := inPlaceAskViewMap(t, bare)
	if bare["status"] != "answered" || bv["total_matching"] != float64(502) || bv["truncated"] != true || bv["cap"] != float64(200) {
		t.Fatalf("bare trainers metadata: status=%v total=%v trunc=%v cap=%v", bare["status"], bv["total_matching"], bv["truncated"], bv["cap"])
	}
	if len(inPlaceAskRowNPCIDs(t, bv["rows"])) != 200 {
		t.Fatalf("bare trainers rows != 200 cap")
	}
	fullAPI := inPlaceAskGetMap(t, base, "/api/v1/trainers/in_place?page_size=200")
	if fullAPI["total"] != bv["total_matching"] {
		t.Errorf("bare ask total %v != API total %v", bv["total_matching"], fullAPI["total"])
	}
	// NULL (unknown) and 0 zone buckets stay distinct and equal browse totals.
	counts := fullAPI["counts"].(map[string]any)
	zeroAPI := inPlaceAskGetMap(t, base, "/api/v1/trainers/in_place?zone=0&page_size=1")
	nullAPI := inPlaceAskGetMap(t, base, "/api/v1/trainers/in_place?zone=unknown&page_size=1")
	if zeroAPI["total"] != counts["zone_zero"] || nullAPI["total"] != counts["zone_null"] || zeroAPI["total"] == nullAPI["total"] {
		t.Errorf("NULL vs zone-0 totals mismatch: zero=%v null=%v counts=%v", zeroAPI["total"], nullAPI["total"], counts)
	}

	z148 := inPlaceAskGetMap(t, base, "/api/v1/ask?q=trainers+in+zone+148")
	v148 := inPlaceAskViewMap(t, z148)
	if v148["total_matching"] != float64(1) || v148["zone"].(map[string]any)["id"] != float64(148) {
		t.Errorf("zone 148 export ask: total=%v zone=%v, want export total 1 at zone 148", v148["total_matching"], v148["zone"])
	}
	if !strings.Contains(fmt.Sprint(z148["body"]), "3702") {
		t.Errorf("zone 148 body must disclose PG-only 3702 source dependence")
	}

	// 4. Served OpenAPI registers trainers.in_place view branch and intent handling.
	spec := inPlaceAskGetMap(t, base, "/api/v1/openapi.json")
	comps := spec["components"].(map[string]any)["schemas"].(map[string]any)
	askResult := comps["AskResult"].(map[string]any)
	anyOf := askResult["properties"].(map[string]any)["view"].(map[string]any)["anyOf"].([]any)
	foundRef := false
	for _, b := range anyOf {
		if b.(map[string]any)["$ref"] == "#/components/schemas/AskTrainersInPlaceView" {
			foundRef = true
		}
	}
	if !foundRef {
		t.Error("served AskResult.view.anyOf missing AskTrainersInPlaceView $ref")
	}
	atv := comps["AskTrainersInPlaceView"].(map[string]any)
	enumVals := atv["properties"].(map[string]any)["kind"].(map[string]any)["enum"].([]any)
	if len(enumVals) != 1 || enumVals[0] != "trainers_in_place" {
		t.Errorf("AskTrainersInPlaceView kind enum = %v", enumVals)
	}

	// 5. Neighbouring intents regression controls.
	neigh := []struct {
		q, wantIntent, wantMode string
		wantStatus              string
	}{
		{"fishing trainer in stormwind", "trainer.profession_in_zone", "profession_trainers", "answered"},
		{"who trains Mining in Stormwind", "trainer.profession_in_zone", "profession_trainers", "answered"},
		{"where is the mining trainer in Orgrimmar?", "trainer.profession_in_zone", "profession_trainers", "answered"},
		{"quests in stormwind", "area", "", "answered"},
		{"where can i learn Frostbolt", "trainers.taught_by", "", ""},
	}
	for _, n := range neigh {
		m := inPlaceAskGetMap(t, base, "/api/v1/ask?"+url.Values{"q": {n.q}}.Encode())
		if m["intent"] != n.wantIntent {
			t.Errorf("neighbour %q intent = %v, want %s (hijacked by listing?)", n.q, m["intent"], n.wantIntent)
		}
		if n.wantStatus != "" && m["status"] != n.wantStatus {
			t.Errorf("neighbour %q status = %v, want %s", n.q, m["status"], n.wantStatus)
		}
		vm, _ := m["view"].(map[string]any)
		if n.wantMode != "" && (vm == nil || vm["mode"] != n.wantMode) {
			t.Errorf("neighbour %q view mode = %v, want %s", n.q, m["view"], n.wantMode)
		}
	}

	// 6. Density budget on budgeted /ask routes (unmodified budget file) + new-state readings.
	budgetRaw, err := os.ReadFile(filepath.Join("..", "..", "..", "toolkit", "density-budget.json"))
	if err != nil {
		t.Fatal(err)
	}
	var budgetDoc struct {
		Routes []struct {
			Route            string `json:"route"`
			MaxReading       int    `json:"max_reading"`
			MaxMapLabelWords int    `json:"max_map_label_words"`
		} `json:"routes"`
	}
	if err := json.Unmarshal(budgetRaw, &budgetDoc); err != nil {
		t.Fatal(err)
	}
	askBudgetChecked := 0
	for _, r := range budgetDoc.Routes {
		if !strings.HasPrefix(r.Route, "/ask") {
			continue
		}
		html := inPlaceAskHTMLGet(t, base, r.Route)
		gatekit.AssertDensity(t, html, r.MaxReading, r.MaxMapLabelWords)
		askBudgetChecked++
	}
	if askBudgetChecked == 0 {
		t.Fatal("no budgeted /ask routes checked")
	}
	for _, p := range []string{"/ask?q=trainers+in+stormwind", "/ask?q=trainers+in+westfall", "/ask?q=trainers", "/trainers/in_place?zone=1519"} {
		html := inPlaceAskHTMLGet(t, base, p)
		c := semtest.MeasureHTML(html)
		t.Logf("density %s: reading=%d map_label=%d hidden=%d dom=%d closed_details=%d", p, c.Reading, c.MapLabelWords, c.HiddenInClosedDetails, c.DOM, c.ClosedDetails)
		if c.MapLabelWords != 0 || c.ClosedDetails < 1 {
			t.Errorf("density %s unexpected map labels or missing closed drawer: %+v", p, c)
		}
	}

	// 7. p95 < 100 ms: (a) direct intent projection/handler with live PG pool
	// (isolates intent query cost from shared BuildInfo COUNT(*) load) and
	// (b) end-to-end HTTP on the spare loopback preview over 5 sequential rounds
	// (median round p95 < 100 ms; host runs shared load so single-round tail
	// bursts are reported, not hidden). Per-request zn join would put (a) >250 ms.
	ctx := context.Background()
	store := NewOracle2Store(pool)
	for i := 0; i < 5; i++ {
		_ = handleExpandTrainersInPlace(ctx, store, "stormwind")
	}
	hd := make([]time.Duration, 0, 200)
	for i := 0; i < 200; i++ {
		st := time.Now()
		r := handleExpandTrainersInPlace(ctx, store, "stormwind")
		hd = append(hd, time.Since(st))
		if r.Status != "answered" {
			t.Fatalf("handler bench status=%s", r.Status)
		}
	}
	sort.Slice(hd, func(i, j int) bool { return hd[i] < hd[j] })
	hp95 := hd[int(math.Ceil(0.95*float64(len(hd))))-1]
	t.Logf("direct handleExpandTrainersInPlace(stormwind) n=200 p95=%.2fms", float64(hp95.Microseconds())/1000)
	if hp95 >= 100*time.Millisecond {
		t.Errorf("direct handler p95 %v >= 100ms", hp95)
	}

	tr := &http.Transport{MaxIdleConns: 8, MaxIdleConnsPerHost: 8}
	defer tr.CloseIdleConnections()
	client := &http.Client{Timeout: 3 * time.Second, Transport: tr}
	for _, ep := range []string{
		"/api/v1/ask?q=trainers+in+stormwind",
		"/api/v1/ask?q=trainers",
		"/ask?q=trainers+in+stormwind",
		"/api/v1/trainers/in_place?zone=1519&page_size=200",
	} {
		for i := 0; i < 10; i++ {
			inPlaceBenchOnce(t, client, base+ep)
		}
		roundP95 := make([]time.Duration, 0, 5)
		var maxSeen time.Duration
		for r := 0; r < 5; r++ {
			const n = 60
			durs := make([]time.Duration, 0, n)
			for i := 0; i < n; i++ {
				start := time.Now()
				inPlaceBenchOnce(t, client, base+ep)
				durs = append(durs, time.Since(start))
			}
			sort.Slice(durs, func(i, j int) bool { return durs[i] < durs[j] })
			rp95 := durs[int(math.Ceil(0.95*float64(n)))-1]
			roundP95 = append(roundP95, rp95)
			if durs[n-1] > maxSeen {
				maxSeen = durs[n-1]
			}
		}
		sort.Slice(roundP95, func(i, j int) bool { return roundP95[i] < roundP95[j] })
		medP95 := roundP95[len(roundP95)/2]
		t.Logf("latency %s seq median-of-5-rounds p95=%.2fms (round p95s: %v, max=%.2fms)", ep, float64(medP95.Microseconds())/1000, msList(roundP95), float64(maxSeen.Microseconds())/1000)
		if medP95 >= 100*time.Millisecond {
			t.Errorf("median seq p95 %s = %v, want <100ms", ep, medP95)
		}
	}
}

func msList(ds []time.Duration) string {
	parts := make([]string, len(ds))
	for i, d := range ds {
		parts[i] = fmt.Sprintf("%.1f", float64(d.Microseconds())/1000)
	}
	return strings.Join(parts, ", ")
}

func inPlaceBenchOnce(t *testing.T, client *http.Client, target string) {
	t.Helper()
	resp, err := client.Get(target)
	if err != nil {
		t.Fatalf("bench GET %s: %v", target, err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("bench GET %s status %d", target, resp.StatusCode)
	}
}

func inPlaceAskHTMLGet(t *testing.T, base, path string) string {
	t.Helper()
	code, body := gatekit.RawGet(t, base, path)
	if code != 200 {
		t.Fatalf("GET %s: HTTP %d: %.200s", path, code, body)
	}
	return body
}
