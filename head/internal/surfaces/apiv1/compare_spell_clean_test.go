package apiv1

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/askengine"
	"github.com/ianweedlun/notthott/head/internal/gatekit"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
)

var spellFormulaTokenRE = regexp.MustCompile(`(\$\{|\$[a-zA-Z]\d)`)

func TestCompareSpellCleanHermetic(t *testing.T) {
	t.Run("row cleaner updates only spell description and preserves provenance", func(t *testing.T) {
		rawL := "Stuns target for $d."
		rawR := "Launches a bolt causing ${$m2$*$<frostdamage>} damage."
		auraRaw := "Movement slowed by $w1%."
		out := CompareResult{Rows: []CompareRow{
			{
				Field: "description", Label: "Description",
				Left: rawL, Right: rawR, LeftText: rawL, RightText: rawR,
				LeftProvenance:  map[string]any{"layer": "client", "build": "1.60.1.71619"},
				RightProvenance: map[string]any{"layer": "client", "build": "1.60.1.71619"},
			},
			{
				Field: "aura_description", Label: "Aura description",
				Left: auraRaw, Right: auraRaw, LeftText: auraRaw, RightText: auraRaw,
				LeftProvenance: map[string]any{"layer": "client", "build": "1.60.1.71619"},
			},
		}}
		cleanSpellCompareDescriptionRows(&out, 56, 116)
		d := out.Rows[0]
		for side, got := range map[string]string{"left": d.LeftText, "right": d.RightText} {
			if got == "" || spellFormulaTokenRE.MatchString(got) || strings.Contains(got, "$d") {
				t.Fatalf("%s text still leaks formula tokens: %q", side, got)
			}
		}
		if d.Left != d.LeftText || d.Right != d.RightText {
			t.Fatalf("left/right values differ from text: %+v", d)
		}
		for _, prov := range []map[string]any{d.LeftProvenance, d.RightProvenance} {
			if prov["layer"] != "client" || prov["build"] != "1.60.1.71619" {
				t.Fatalf("provenance layer/build lost: %v", prov)
			}
		}
		if d.LeftProvenance["raw_template"] != rawL || d.RightProvenance["raw_template"] != rawR {
			t.Fatalf("raw_template mismatch: %v / %v", d.LeftProvenance["raw_template"], d.RightProvenance["raw_template"])
		}
		if out.Rows[1].LeftText != auraRaw || out.Rows[1].Left != auraRaw {
			t.Fatalf("aura_description row must stay untouched on compare API: %+v", out.Rows[1])
		}
	})

	t.Run("non-live stub store keeps raw spell description on compare API", func(t *testing.T) {
		st := newCompareStubStore()
		st.exists["spell|56"] = true
		st.exists["spell|67"] = true
		st.rows["spell|56"] = compareFieldRows("spell", "56", "name", `"Polymorph"`, "description", `"Stuns target for $d."`, "aura_description", `"Movement slowed by $w1%."`)
		st.rows["spell|67"] = compareFieldRows("spell", "67", "name", `"Fireball"`, "description", `"Deals $s1 Fire damage."`, "aura_description", `"$s2 Fire damage every $t2 seconds."`)
		code, body := doCompareReq(t, st, "/api/v1/compare?kind=spell&a=56&b=67")
		if code != 200 {
			t.Fatalf("compare status %d: %v", code, body)
		}
		byField := compareRowsByField(t, body)
		if got := byField["description"]["left"]; got != "Stuns target for $d." {
			t.Fatalf("fixture store description changed: %v", got)
		}
	})

	t.Run("compareAskView cleans spell tokens and keeps compare.items byte-identical", func(t *testing.T) {
		resp := askengine.Response{
			Intent:   "compare.spells",
			Entities: []askengine.Entity{{Kind: "spell", ID: 116, Name: "Frostbolt"}, {Kind: "spell", ID: 143, Name: "Fireball"}},
			Comparison: []map[string]any{
				{"aura_description": "Movement slowed by $w1%.", "description": "Deals ${$m2} over $d.", "name": "Frostbolt", "subtext": "Rank 1"},
				{"aura_description": "$s2 Fire damage every $t2 seconds.", "description": "Causes $s1 Fire damage.", "name": "Fireball", "subtext": "Rank 2"},
			},
		}
		main, body := compareAskView(resp)
		if main == "" || body == "" || !strings.Contains(body, "aura description:") {
			t.Fatalf("unexpected main/body: %q / %q", main, body)
		}
		if spellFormulaTokenRE.MatchString(main) || spellFormulaTokenRE.MatchString(body) || strings.Contains(body, "$w") || strings.Contains(body, "$t") {
			t.Fatalf("compare.spells body still leaks formula tokens: %q", body)
		}

		itemResp := askengine.Response{
			Intent:   "compare.items",
			Entities: []askengine.Entity{{Kind: "item", ID: 25, Name: "Sword"}, {Kind: "item", ID: 44, Name: "Shield"}},
			Comparison: []map[string]any{
				{"item_level": 2, "name": "Sword"},
				{"item_level": 5, "name": "Shield"},
			},
		}
		im, ib := compareAskView(itemResp)
		wantMain := "Compare Sword vs Shield"
		wantBody := "item level: 2 vs 5; name: Sword vs Shield"
		if im != wantMain || ib != wantBody {
			t.Fatalf("compare.items bytes changed: got (%q, %q) want (%q, %q)", im, ib, wantMain, wantBody)
		}
	})
}

func TestSpellCompareCleanLive(t *testing.T) {
	if gatekit.LiveDSN() == "" {
		t.Skip("NOTTHOTT_DSN / DATABASE_URL / DSN not set; skipping live gate")
	}
	base := gatekit.StartServer(t)
	getMap := func(path string) map[string]any {
		t.Helper()
		code, raw := gatekit.RawGet(t, base, path)
		if code != 200 {
			t.Fatalf("GET %s -> %d: %s", path, code, gatekit.Redact(raw))
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}
		return m
	}

	t.Run("compare description matches record API and provenance raw_template", func(t *testing.T) {
		for _, pair := range [][2]string{{"116", "143"}, {"56", "67"}} {
			cmp := getMap(fmt.Sprintf("/api/v1/compare?kind=spell&a=%s&b=%s", pair[0], pair[1]))
			la := getMap("/api/v1/spells/" + pair[0] + "?provenance=1")
			lb := getMap("/api/v1/spells/" + pair[1] + "?provenance=1")
			af := la["fields"].(map[string]any)
			bf := lb["fields"].(map[string]any)
			for _, rv := range cmp["rows"].([]any) {
				rm := rv.(map[string]any)
				if rm["field"] != "description" {
					continue
				}
				if rm["left"] != af["description"] || rm["right"] != bf["description"] {
					t.Fatalf("pair %v description mismatch record API: left=%v right=%v", pair, rm["left"], rm["right"])
				}
				for _, k := range []string{"left_text", "right_text"} {
					if s := rm[k].(string); spellFormulaTokenRE.MatchString(s) {
						t.Fatalf("pair %v %s leaks tokens: %q", pair, k, s)
					}
				}
				for _, prov := range []map[string]any{rm["left_provenance"].(map[string]any), rm["right_provenance"].(map[string]any)} {
					if prov["layer"] == nil || prov["build"] == nil {
						t.Fatalf("pair %v provenance missing layer/build: %v", pair, prov)
					}
				}
				wantRawL := la["provenance"].(map[string]any)["description"].(map[string]any)["raw_template"]
				wantRawR := lb["provenance"].(map[string]any)["description"].(map[string]any)["raw_template"]
				if rm["left_provenance"].(map[string]any)["raw_template"] != wantRawL || rm["right_provenance"].(map[string]any)["raw_template"] != wantRawR {
					t.Fatalf("pair %v raw_template mismatch record raw: %v / %v", pair, rm["left_provenance"], wantRawL)
				}
			}
		}
	})

	t.Run("Ask compare.spells clean and compare.items byte-identical to prod", func(t *testing.T) {
		queries := []string{
			"Compare spell 116 and spell 143",
			"Compare spell 56 and spell 67",
			"Compare spell 133 and spell 172",
			"Compare spell 589 and spell 2948",
		}
		for _, q := range queries {
			m := getMap("/api/v1/ask?q=" + strings.ReplaceAll(strings.ReplaceAll(q, " ", "%20"), "?", "%3F"))
			if m["intent"] != "compare.spells" {
				t.Fatalf("%q intent=%v", q, m["intent"])
			}
			mainS, bodyS := m["main"].(string), m["body"].(string)
			if mainS == "" || bodyS == "" || spellFormulaTokenRE.MatchString(mainS) || spellFormulaTokenRE.MatchString(bodyS) {
				t.Fatalf("%q main/body empty or leaking tokens: %q / %q", q, mainS, bodyS)
			}
		}
		for _, q := range []string{"Compare item 25 and item 44", "Compare item 44 and item 121"} {
			path := "/api/v1/ask?q=" + strings.ReplaceAll(q, " ", "%20")
			_, candRaw := gatekit.RawGet(t, base, path)
			_, prodRaw := gatekit.RawGet(t, "http://127.0.0.1:8123", path)
			var cand, prod map[string]any
			_ = json.Unmarshal([]byte(candRaw), &cand)
			_ = json.Unmarshal([]byte(prodRaw), &prod)
			if cand["main"] != prod["main"] || cand["body"] != prod["body"] {
				t.Fatalf("compare.items changed vs prod for %q:\ncand=%v / %v\nprod=%v / %v", q, cand["main"], cand["body"], prod["main"], prod["body"])
			}
		}
	})

	t.Run("10 real spell descriptions and aura templates clean via ComputeSpellBaseTokens", func(t *testing.T) {
		ids := []string{"116", "143", "56", "67", "133", "172", "589", "447", "2948", "853"}
		checkedAuraRaw := 0
		for _, id := range ids {
			rec := getMap("/api/v1/spells/" + id + "?provenance=1")
			f := rec["fields"].(map[string]any)
			if rawAura, ok := f["aura_description"].(string); ok && strings.Contains(rawAura, "$") {
				checkedAuraRaw++
				res := records.ComputeSpellBaseTokens(rawAura, records.SpellBaseEffectsForID(id))
				if res.Text == "" || strings.Contains(res.Text, "$") {
					t.Fatalf("spell %s aura text still has $ after cleaning: %q", id, res.Text)
				}
			}
			if d, ok := f["description"].(string); ok {
				if spellFormulaTokenRE.MatchString(d) {
					t.Fatalf("spell %s record description leaks: %q", id, d)
				}
			}
		}
		t.Logf("verified 10 spell records (%d had raw formula tokens in aura_description)", checkedAuraRaw)
	})
}
