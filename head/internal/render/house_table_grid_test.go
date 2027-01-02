package render

import (
	"context"
	"regexp"
	"strings"
	"testing"
)

type fix1CSSRule struct {
	pos  int
	sels []string
	body map[string]string
}

func fix1HouseCSSRules(t *testing.T, html string) []fix1CSSRule {
	t.Helper()
	start := strings.Index(html, "<style")
	if start < 0 {
		t.Fatalf("HouseStyle output missing <style> tag: %q", html)
	}
	gt := strings.Index(html[start:], ">")
	end := strings.LastIndex(html, "</style>")
	if gt < 0 || end < start+gt {
		t.Fatalf("HouseStyle <style> tag malformed")
	}
	css := html[start+gt+1 : end]
	css = regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css, "")
	re := regexp.MustCompile(`(?s)([^{}]+)\{([^{}]*)\}`)
	var out []fix1CSSRule
	for _, m := range re.FindAllStringSubmatchIndex(css, -1) {
		selText := css[m[2]:m[3]]
		if strings.HasPrefix(strings.TrimSpace(selText), "@") {
			continue
		}
		var sels []string
		for _, s := range strings.Split(selText, ",") {
			sels = append(sels, strings.TrimSpace(s))
		}
		body := map[string]string{}
		for _, d := range strings.Split(css[m[4]:m[5]], ";") {
			if k, v, ok := strings.Cut(d, ":"); ok {
				body[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
		}
		out = append(out, fix1CSSRule{pos: m[0], sels: sels, body: body})
	}
	return out
}

func fix1RuleHasSel(r fix1CSSRule, want string) bool {
	for _, s := range r.sels {
		if s == want {
			return true
		}
	}
	return false
}

func TestHouseStyleTableGridDisplayTable(t *testing.T) {
	var b strings.Builder
	if err := HouseStyle().Render(context.Background(), &b); err != nil {
		t.Fatalf("render HouseStyle: %v", err)
	}
	hsOut := b.String()
	rules := fix1HouseCSSRules(t, hsOut)
	if len(rules) == 0 {
		t.Fatal("no CSS rules parsed from HouseStyle output")
	}

	// Locate the base house .grid rule and the later table.grid display:table reset.
	baseIdx := -1
	tableRuleIdx := -1
	theadOK, tbodyOK, trOK, cellOK := false, false, false, false
	for i, r := range rules {
		if baseIdx == -1 && fix1RuleHasSel(r, ".sp .grid") {
			baseIdx = i
		}
		if (fix1RuleHasSel(r, ".sp table.grid") || fix1RuleHasSel(r, ".sp .grid:is(table)")) &&
			r.body["display"] == "table" && r.body["width"] == "100%" {
			if tableRuleIdx == -1 || i < tableRuleIdx {
				tableRuleIdx = i
			}
		}
		for _, s := range r.sels {
			switch s {
			case ".sp table.grid > thead":
				if r.body["display"] == "table-header-group" {
					theadOK = true
				}
			case ".sp table.grid > tbody":
				if r.body["display"] == "table-row-group" {
					tbodyOK = true
				}
			case ".sp table.grid tr":
				if r.body["display"] == "table-row" {
					trOK = true
				}
			case ".sp table.grid th", ".sp table.grid td":
				if r.body["display"] == "table-cell" {
					if s == ".sp table.grid th" {
						cellOK = cellOK || strings.Contains(strings.Join(r.sels, ","), ".sp table.grid td")
					}
				}
			}
		}
	}
	// Verify th/td rule jointly covers both.
	for _, r := range rules {
		if fix1RuleHasSel(r, ".sp table.grid th") && fix1RuleHasSel(r, ".sp table.grid td") && r.body["display"] == "table-cell" {
			cellOK = true
		}
	}

	if baseIdx == -1 {
		t.Fatal("HouseStyle missing base .sp .grid rule")
	}
	if tableRuleIdx == -1 {
		t.Fatal("HouseStyle missing .sp table.grid rule with display: table and width: 100%")
	}
	if tableRuleIdx <= baseIdx {
		t.Errorf("table.grid display:table rule index %d not after base .grid rule index %d", tableRuleIdx, baseIdx)
	}
	if !theadOK || !tbodyOK || !trOK || !cellOK {
		t.Errorf("table internal display pins missing: thead=%v tbody=%v tr=%v th/td=%v", theadOK, tbodyOK, trOK, cellOK)
	}

	// Non-table .grid containers keep display:grid from base/app.css: our reset must not set display on bare .sp .grid.
	for _, r := range rules {
		if fix1RuleHasSel(r, ".sp .grid") && r.body["display"] != "" {
			t.Errorf("bare .sp .grid rule must not pin display, got %q", r.body["display"])
		}
	}

	// Shell renders HouseStyle after /static/app.css so .sp table.grid beats legacy .grid{display:grid}.
	var sb strings.Builder
	if err := Shell(PageMeta{Title: "Items"}).Render(context.Background(), &sb); err != nil {
		t.Fatalf("render Shell: %v", err)
	}
	shellHTML := sb.String()
	appIdx := strings.Index(shellHTML, `href="/static/app.css"`)
	ruleIdx := strings.Index(shellHTML, ".sp table.grid, .sp .grid:is(table)")
	if appIdx < 0 || ruleIdx < 0 || ruleIdx <= appIdx {
		t.Errorf("Shell ordering wrong: app.css idx=%d table.grid rule idx=%d", appIdx, ruleIdx)
	}
}
