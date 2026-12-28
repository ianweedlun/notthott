package apiv1

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/gatekit"
)

func gateGetStatusBody(t *testing.T, base, path string) (int, []byte) {
	t.Helper()
	code, raw := gatekit.RawGet(t, base, path)
	return code, []byte(raw)
}

func gateGetJSONMap(t *testing.T, base, path string, wantStatus int) (map[string]any, []byte) {
	t.Helper()
	code, raw := gateGetStatusBody(t, base, path)
	if code != wantStatus {
		t.Fatalf("GET %s -> %d, want %d (body: %.400s)", path, code, wantStatus, raw)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return m, raw
}

func jsonNormEqual(a, b any) bool {
	ab, _ := json.Marshal(a)
	bb, _ := json.Marshal(b)
	var av, bv any
	if json.Unmarshal(ab, &av) != nil || json.Unmarshal(bb, &bv) != nil {
		return false
	}
	return reflectDeepEqualJSON(av, bv)
}

func reflectDeepEqualJSON(a, b any) bool {
	aj, _ := json.Marshal(a)
	bj, _ := json.Marshal(b)
	return bytes.Equal(aj, bj)
}

func checkCompareAgainstRecordAPI(t *testing.T, base string, body map[string]any, aRec, bRec map[string]any, apiPrefix string) {
	t.Helper()
	lFields := aRec["fields"].(map[string]any)
	rFields := bRec["fields"].(map[string]any)
	for _, rv := range body["rows"].([]any) {
		rm := rv.(map[string]any)
		key := rm["field"].(string)
		if rm["missing_left"].(bool) {
			if rm["left"] != nil || rm["left_provenance"] != nil {
				t.Fatalf("%s field %s marked missing_left but has value/prov: %v", key, key, rm)
			}
		} else {
			want := lFields[key]
			if key == "piece_count" {
				want = float64(len(lFields["members"].([]any)))
			}
			if !jsonNormEqual(rm["left"], want) {
				t.Fatalf("%s field %s left=%v want record API %v", apiPrefix, key, rm["left"], want)
			}
			prov, ok := rm["left_provenance"].(map[string]any)
			if !ok || prov["layer"] == nil || prov["build"] == nil {
				t.Fatalf("%s field %s missing provenance on left: %v", apiPrefix, key, rm["left_provenance"])
			}
		}
		if rm["missing_right"].(bool) {
			if rm["right"] != nil || rm["right_provenance"] != nil {
				t.Fatalf("%s field %s marked missing_right but has value/prov: %v", apiPrefix, key, rm)
			}
		} else {
			want := rFields[key]
			if key == "piece_count" {
				want = float64(len(rFields["members"].([]any)))
			}
			if !jsonNormEqual(rm["right"], want) {
				t.Fatalf("%s field %s right=%v want record API %v", apiPrefix, key, rm["right"], want)
			}
		}
	}
}

func TestCompareGeneralizedGateLive(t *testing.T) {
	base := gatekit.StartServer(t)

	oaCode, oaRaw := gateGetStatusBody(t, base, "/api/v1/openapi.json")
	if oaCode != 200 || !bytes.Equal(oaRaw, openapiSpecJSON) {
		t.Fatalf("served openapi.json status %d or mismatch with embedded spec", oaCode)
	}

	t.Run("eval CSV rows all pass", func(t *testing.T) {
		recs := readCompareEvalCSV(t)
		for _, r := range recs[1:] {
			caseID, path, kind, a, b, wantHTTP, wantStatus, wantKind, check := r[0], r[1], r[2], r[3], r[4], r[5], r[6], r[7], r[8]
			q := url.Values{"a": {a}, "b": {b}}
			if kind != "" {
				q.Set("kind", kind)
			}
			target := path + "?" + q.Encode()
			wantCode, _ := strconv.Atoi(wantHTTP)
			body, raw := gateGetJSONMap(t, base, target, wantCode)
			if wantCode == 400 {
				if check == "invalid_kind" && body["error"] != "invalid_kind" {
					t.Fatalf("%s: error = %v, want invalid_kind (%s)", caseID, body["error"], raw)
				}
				continue
			}
			validateSchema(t, body, "CompareResult")
			if body["status"] != wantStatus || body["kind"] != wantKind {
				t.Fatalf("%s: status/kind = %v/%v, want %s/%s", caseID, body["status"], body["kind"], wantStatus, wantKind)
			}
			rows := body["rows"].([]any)
			switch check {
			case "all_present":
				for _, rv := range rows {
					rm := rv.(map[string]any)
					if rm["missing_left"] != false || rm["missing_right"] != false || rm["left"] == nil || rm["right"] == nil {
						t.Fatalf("%s: unexpected missing row: %v", caseID, rm)
					}
				}
			case "right_missing_subname":
				found := false
				for _, rv := range rows {
					rm := rv.(map[string]any)
					if rm["field"] == "subname" {
						found = true
						if rm["missing_left"] != false || rm["missing_right"] != true || rm["right"] != nil || rm["right_text"] != "not recorded" {
							t.Fatalf("%s: subname row missing handling wrong: %v", caseID, rm)
						}
					}
				}
				if !found {
					t.Fatalf("%s: subname row absent", caseID)
				}
			case "right_not_found":
				right := body["right"].(map[string]any)
				left := body["left"].(map[string]any)
				if left["found"] != true || right["found"] != false || len(right["missing"].([]any)) != len(rows) {
					t.Fatalf("%s: not_found per-side summary wrong: %v / %v", caseID, left, right)
				}
			default:
				t.Fatalf("%s: unknown check token %q", caseID, check)
			}
		}
	})

	t.Run("10 sampled pairs record/HTML parity", func(t *testing.T) {
		type pairSpec struct {
			kind, apiPrefix, a, b string
			askQuery              string // non-empty when HTML/Ask compare_records exists
			askIntent             string
		}
		pairs := []pairSpec{
			{"quest", "/api/v1/quests/", "5", "6", "Compare quest 5 and quest 6", "compare.quests"},
			{"npc", "/api/v1/npcs/", "66", "288", "Compare npc 66 and npc 288", "compare.npcs"},
			{"object", "/api/v1/objects/", "1731", "1732", "", ""},
			{"zone", "/api/v1/zones/", "12", "15", "Compare zones 12 and 15", "compare.zones"},
			{"item-set", "/api/v1/item-sets/", "1", "121", "Compare sets 1 and 121", "compare.sets"},
			{"item", "/api/v1/items/", "25", "44", "Compare item 25 and item 44", "compare.items"},
			{"item", "/api/v1/items/", "44", "121", "Compare item 44 and item 121", "compare.items"},
			{"item", "/api/v1/items/", "25", "121", "Compare item 25 and item 121", "compare.items"},
			{"spell", "/api/v1/spells/", "116", "143", "Compare spell 116 and spell 143", "compare.spells"},
			{"spell", "/api/v1/spells/", "56", "67", "Compare spell 56 and spell 67", "compare.spells"},
		}
		for _, ps := range pairs {
			q := url.Values{"kind": {ps.kind}, "a": {ps.a}, "b": {ps.b}}
			body, _ := gateGetJSONMap(t, base, "/api/v1/compare?"+q.Encode(), 200)
			validateSchema(t, body, "CompareResult")
			aRec, _ := gateGetJSONMap(t, base, ps.apiPrefix+ps.a, 200)
			bRec, _ := gateGetJSONMap(t, base, ps.apiPrefix+ps.b, 200)
			checkCompareAgainstRecordAPI(t, base, body, aRec, bRec, ps.apiPrefix)

			if ps.askQuery == "" {
				continue
			}
			askQ := url.Values{"q": {ps.askQuery}}
			askBody, _ := gateGetJSONMap(t, base, "/api/v1/ask?"+askQ.Encode(), 200)
			if askBody["intent"] != ps.askIntent {
				t.Fatalf("Ask %q intent=%v, want %s", ps.askQuery, askBody["intent"], ps.askIntent)
			}
			if ps.kind == "item" || ps.kind == "spell" {
				// Frozen Ask compare projection is text-based (main/body, view nil).
				if askBody["main"] == "" || askBody["body"] == "" {
					t.Fatalf("Ask %q missing main/body: %v", ps.askQuery, askBody)
				}
				continue
			}
			view, ok := askBody["view"].(map[string]any)
			if !ok {
				t.Fatalf("Ask %q missing view: %v", ps.askQuery, askBody)
			}
			askRows := map[string]map[string]any{}
			for _, rv := range view["rows"].([]any) {
				rm := rv.(map[string]any)
				askRows[rm["field"].(string)] = rm
			}
			// Parse HTML /ask table into label -> [left, right].
			htmlResp, err := http.Get(base + "/ask?" + askQ.Encode())
			if err != nil {
				t.Fatalf("GET HTML /ask: %v", err)
			}
			htmlBytes, _ := io.ReadAll(htmlResp.Body)
			htmlResp.Body.Close()
			doc, err := goquery.NewDocumentFromReader(bytes.NewReader(htmlBytes))
			if err != nil {
				t.Fatalf("parse HTML /ask: %v", err)
			}
			htmlCells := map[string][2]string{}
			doc.Find("table tr").Each(func(_ int, tr *goquery.Selection) {
				cells := tr.Find("th, td")
				if cells.Length() != 3 {
					return
				}
				txt := make([]string, 3)
				cells.Each(func(i int, c *goquery.Selection) { txt[i] = strings.TrimSpace(c.Text()) })
				htmlCells[txt[0]] = [2]string{txt[1], txt[2]}
			})
			matchedLabels := 0
			for _, rv := range body["rows"].([]any) {
				rm := rv.(map[string]any)
				key := rm["field"].(string)
				ar, exists := askRows[key]
				if !exists || (ps.kind == "npc" && key == "level") {
					// Ask genericCompare renders NPC level via min-level scalar;
					// compare API keeps record API's full [min,max] field value
					// (asserted above against the record API).
					continue
				}
				matchedLabels++
				label := ar["label"].(string)
				if rm["label"] != label {
					t.Fatalf("kind %s field %s label %v != Ask/HTML label %s", ps.kind, key, rm["label"], label)
				}
				if !jsonNormEqual(rm["left"], ar["left"]) || !jsonNormEqual(rm["right"], ar["right"]) || rm["left_text"] != ar["left_text"] || rm["right_text"] != ar["right_text"] {
					t.Fatalf("kind %s field %s values/text mismatch Ask view: ours=%v ask=%v", ps.kind, key, rm, ar)
				}
				hc, ok := htmlCells[label]
				if !ok || hc[0] != rm["left_text"] || hc[1] != rm["right_text"] {
					t.Fatalf("kind %s label %q HTML cells=%v present=%v, want [%v %v]", ps.kind, label, hc, ok, rm["left_text"], rm["right_text"])
				}
			}
			if matchedLabels == 0 {
				t.Fatalf("kind %s: 0 shared labels matched with Ask/HTML compare", ps.kind)
			}
		}
	})

	t.Run("items and spells Ask/API compare byte-identical vs base deployment", func(t *testing.T) {
		baseSrv := "http://127.0.0.1:8123"
		_, manRaw := gateGetJSONMap(t, baseSrv, "/api/v1/manifest", 200)
		var man struct {
			Code struct {
				SHA string `json:"sha"`
			} `json:"code"`
		}
		if json.Unmarshal(manRaw, &man) != nil || man.Code.SHA != "9b9fa5d3a39f8579547ac36489cf7cf938981c846ae4a79e3bb1db07ed68732b" {
			t.Skipf("deployed :8123 is not our base 9b9fa5d (sha=%s); base byte-identity probe skipped", man.Code.SHA)
		}
		for _, q := range []string{
			"Compare item 25 and item 44",
			"Compare item 44 and item 121",
			"Compare spell 116 and spell 143",
			"Compare spell 56 and spell 67",
		} {
			p := "/api/v1/ask?" + url.Values{"q": {q}}.Encode()
			_, cand := gateGetStatusBody(t, base, p)
			_, baseB := gateGetStatusBody(t, baseSrv, p)
			if !bytes.Equal(cand, baseB) {
				t.Fatalf("Ask compare response changed for %q:\nbase: %s\ncand: %s", q, baseB, cand)
			}
		}
		for _, p := range []string{"/api/v1/items/25", "/api/v1/items/44", "/api/v1/spells/116", "/api/v1/spells/143"} {
			_, cand := gateGetStatusBody(t, base, p)
			_, baseB := gateGetStatusBody(t, baseSrv, p)
			if !bytes.Equal(cand, baseB) {
				t.Fatalf("Record API changed for %s", p)
			}
		}
	})

	t.Run("perf p95 and indexed plan", func(t *testing.T) {
		pool := gatekit.ReadOnlyPool(t)
		rows, err := pool.Query(t.Context(), `EXPLAIN (COSTS OFF)
SELECT property FROM public.v_field_provenance WHERE kind = $1 AND entity_id = $2 ORDER BY property`, "quest", "5")
		if err != nil {
			t.Fatalf("EXPLAIN: %v", err)
		}
		var plan strings.Builder
		for rows.Next() {
			var line string
			_ = rows.Scan(&line)
			plan.WriteString(line)
			plan.WriteByte('\n')
		}
		rows.Close()
		if strings.Contains(plan.String(), "Seq Scan") || !strings.Contains(plan.String(), "Index") {
			t.Fatalf("v_field_provenance entity lookup not index-backed:\n%s", plan.String())
		}
		t.Logf("plan: %s", strings.TrimSpace(plan.String()))

		targets := map[string]string{
			"item":     "/api/v1/compare?kind=item&a=25&b=44",
			"spell":    "/api/v1/compare?kind=spell&a=116&b=143",
			"quest":    "/api/v1/compare?kind=quest&a=5&b=6",
			"npc":      "/api/v1/compare?kind=npc&a=66&b=288",
			"object":   "/api/v1/compare?kind=object&a=1731&b=1732",
			"zone":     "/api/v1/compare?kind=zone&a=12&b=15",
			"item-set": "/api/v1/compare?kind=item-set&a=1&b=121",
		}
		client := &http.Client{Timeout: 10 * time.Second}
		keys := make([]string, 0, len(targets))
		for k := range targets {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			path := targets[k]
			fetchOnce := func() time.Duration {
				start := time.Now()
				resp, err := client.Get(base + path)
				if err != nil {
					t.Fatalf("perf GET %s: %v", path, err)
				}
				_, _ = io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
				if resp.StatusCode != 200 {
					t.Fatalf("perf GET %s status %d", path, resp.StatusCode)
				}
				return time.Since(start)
			}
			for i := 0; i < 10; i++ {
				fetchOnce()
			}
			n := 40
			samples := make([]time.Duration, n)
			for i := 0; i < n; i++ {
				samples[i] = fetchOnce()
			}
			sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
			p95 := samples[int(math.Ceil(0.95*float64(n)))-1]
			t.Logf("PERF kind=%s n=%d p95=%.2fms max=%.2fms", k, n, float64(p95.Nanoseconds())/1e6, float64(samples[n-1].Nanoseconds())/1e6)
			if p95 >= 100*time.Millisecond {
				t.Errorf("kind %s p95 %.2fms exceeds 100ms target", k, float64(p95.Nanoseconds())/1e6)
			}
		}
	})
}
