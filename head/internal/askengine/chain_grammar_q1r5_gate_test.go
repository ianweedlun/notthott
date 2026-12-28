package askengine

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/gatekit"
)

// TestQ1R5ChainAndMobileGateLive is the opt-in live gatekit check (NOTTHOTT_DSN)
// for issue #258 / #253 chain grammar, cookbook label, and @390 layout gates.
func TestQ1R5ChainAndMobileGateLive(t *testing.T) {
	base := gatekit.StartServer(t)

	ask := func(q string) map[string]any {
		m := map[string]any{}
		gatekit.GetJSON(t, base, "/api/v1/ask?"+url.Values{"q": {q}}.Encode(), &m)
		return m
	}
	viewOf := func(m map[string]any) map[string]any {
		v, ok := m["view"].(map[string]any)
		if !ok || v == nil {
			t.Fatalf("missing view: intent=%v status=%v reason=%v", m["intent"], m["status"], m["reason"])
		}
		return v
	}

	t.Run("chain_grammar", func(t *testing.T) {
		for _, tc := range []struct {
			q    string
			id   float64
			name string
		}{
			{"chain for The Forgotten Heirloom", 64, "The Forgotten Heirloom"},
			{"chain of The Forgotten Heirloom", 64, "The Forgotten Heirloom"},
			{"chain for Jitters' Growling Gut", 5, "Jitters' Growling Gut"},
			{"chain for A Threat Within", 783, "A Threat Within"},
		} {
			m := ask(tc.q)
			if m["intent"] != "chain" || m["status"] != "answered" {
				t.Fatalf("%q: intent=%v status=%v main=%v", tc.q, m["intent"], m["status"], m["main"])
			}
			v := viewOf(m)
			if v["kind"] != "chain" {
				t.Fatalf("%q: view.kind=%v, want chain", tc.q, v["kind"])
			}
			fq, ok := v["focus_quest"].(map[string]any)
			if !ok || fq["id"] != tc.id {
				t.Fatalf("%q: focus_quest=%v, want id %v", tc.q, v["focus_quest"], tc.id)
			}
			main, _ := m["main"].(string)
			if !strings.Contains(main, fmt.Sprintf("#%.0f", tc.id)) || strings.Contains(main, "No match in build") {
				t.Fatalf("%q: main=%q missing quest #%v", tc.q, main, tc.id)
			}
			_ = tc.name
		}

		rp := ask("prereqs for Jitters' Growling Gut")
		if rp["intent"] != "quest.prereq" || rp["status"] != "answered" {
			t.Fatalf("prereqs for Jitters' Growling Gut: intent=%v status=%v", rp["intent"], rp["status"])
		}
		vp := viewOf(rp)
		rows, _ := vp["rows"].([]any)
		found163 := false
		for _, r := range rows {
			if rm, ok := r.(map[string]any); ok && rm["id"] == float64(163) {
				found163 = true
			}
		}
		if !found163 {
			t.Fatalf("prereqs rows missing #163: %v", rows)
		}

		// Quest #64 has no prereq statements in held data: honest prereq_not_recorded
		// partial on quest.prereq, never item.fact / item_not_found (documented in
		// docs/evidence/CHAIN-GRAMMAR-STRAGGLERS-2026-12-27.md).
		r64 := ask("prereqs for The Forgotten Heirloom")
		if r64["intent"] != "quest.prereq" || r64["status"] != "partial" || r64["reason"] != "prereq_not_recorded" {
			t.Fatalf("prereqs for The Forgotten Heirloom: got intent=%v status=%v reason=%v", r64["intent"], r64["status"], r64["reason"])
		}

		// Neighbouring / negative / frozen controls keep pre-change routing.
		for _, tc := range []struct{ q, intent, status, reason string }{
			{"prereqs for Frostbolt", "item.fact", "not_found", "item_not_found"},
			{"chain for ZxqwNonexistentQuest999", "chain", "not_found", "quest_not_found"},
			{"chain for quest 135", "quest.fact", "answered", ""},
			{"prereqs for quest 135", "quest.fact", "answered", ""},
		} {
			m := ask(tc.q)
			if m["intent"] != tc.intent || m["status"] != tc.status || (tc.reason != "" && m["reason"] != tc.reason) {
				t.Errorf("control %q: got (%v,%v,%v), want (%s,%s,%s)", tc.q, m["intent"], m["status"], m["reason"], tc.intent, tc.status, tc.reason)
			}
		}
		drop := ask("where does Copper Bar drop")
		if drop["intent"] != "item.sources" {
			t.Errorf("item drop neighbour rerouted: intent=%v", drop["intent"])
		}

		for _, q := range []string{"chain for The Forgotten Heirloom", "prereqs for Jitters' Growling Gut"} {
			st, htmlText := gatekit.RawGet(t, base, "/ask?"+url.Values{"q": {q}}.Encode())
			if st != 200 || strings.Contains(htmlText, "No match in build") {
				t.Errorf("HTML /ask?q=%s: status=%d or item miss rendered", q, st)
			}
		}
	})

	t.Run("cookbook_label_not_stale", func(t *testing.T) {
		st, body := gatekit.RawGet(t, base, "/data-releases/cookbook")
		if st != 200 {
			t.Fatalf("cookbook status=%d", st)
		}
		if strings.Contains(body, "D2 ask-engine rebuild") {
			t.Error("stale 'D2 ask-engine rebuild' label still rendered")
		}
		if !strings.Contains(body, "D3") {
			t.Error("D3 baseline label missing from cookbook page")
		}
	})

	t.Run("browse_390_no_overflow_and_trainer_font_floor", func(t *testing.T) {
		for _, route := range []string{"/", "/items", "/zones", "/reputation", "/trainers"} {
			res := gatekit.BrowserProbe(t, base+route, "--viewport", "390x844", "--check-overflow")
			if res["ok"] != true {
				t.Fatalf("%s @390 browser probe failed: %v", route, res)
			}
			if ov, ok := res["overflow"].(map[string]any); ok {
				if ov["ok"] != true {
					t.Fatalf("%s @390 overflow: %v", route, ov)
				}
				t.Logf("%s @390 scroll_width=%v inner_width=%v", route, ov["scroll_width"], ov["inner_width"])
			}
		}
		for _, route := range []string{"/trainers/1430", "/trainers/11031"} {
			res := gatekit.BrowserProbe(t, base+route,
				"--viewport", "1440x900", "--viewport", "390x844",
				"--check-overflow",
				"--min-font-px", "main p, main td, main th, main li=12")
			if res["ok"] != true {
				t.Fatalf("%s font/overflow probe failed: %v", route, res)
			}
		}
	})
}
