package render

import (
	"context"
	"regexp"
	"strings"
	"testing"
)

// stripCSSAtBlocks removes balanced @<name> ... { ... } blocks (such as @layer)
// and returns the remaining top-level CSS text, with inner rules not promoted.
func stripCSSAtBlocks(css string) string {
	var b strings.Builder
	depth := 0
	inAtBlock := false
	for i := 0; i < len(css); i++ {
		c := css[i]
		if depth == 0 && !inAtBlock && c == '@' {
			inAtBlock = true
		}
		if inAtBlock {
			if c == '{' {
				depth++
			} else if c == '}' && depth > 0 {
				depth--
				if depth == 0 {
					inAtBlock = false
				}
			}
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

func TestHouseStyleTableRolesWhereSpecificity(t *testing.T) {
	var sb strings.Builder
	if err := HouseStyle().Render(context.Background(), &sb); err != nil {
		t.Fatalf("render HouseStyle: %v", err)
	}
	html := sb.String()
	start := strings.Index(html, "<style")
	if start < 0 {
		t.Fatalf("HouseStyle output missing <style>: %q", html)
	}
	gt := strings.Index(html[start:], ">")
	end := strings.LastIndex(html, "</style>")
	if gt < 0 || end < 0 {
		t.Fatalf("malformed HouseStyle <style> block")
	}
	css := html[start+gt+1 : end]
	css = regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css, "")

	// 1. House table element itself keeps display: table and width: 100% unlayered
	// (must keep beating Tailwind .grid{display:grid}).
	topLevel := stripCSSAtBlocks(css)
	if !strings.Contains(topLevel, ".sp table.grid, .sp .grid:is(table)") {
		t.Fatal("missing unlayered .sp table.grid, .sp .grid:is(table) selector list")
	}
	tableRuleIdx := strings.Index(topLevel, ".sp table.grid, .sp .grid:is(table)")
	rest := topLevel[tableRuleIdx:]
	open := strings.Index(rest, "{")
	closeIdx := strings.Index(rest, "}")
	if open < 0 || closeIdx < 0 || closeIdx < open {
		t.Fatal("malformed .sp table.grid display:table rule")
	}
	tableBody := rest[open+1 : closeIdx]
	if !regexp.MustCompile(`display\s*:\s*table\b`).MatchString(tableBody) {
		t.Errorf("table.grid rule body missing display: table: %q", tableBody)
	}
	if !regexp.MustCompile(`width\s*:\s*100%`).MatchString(tableBody) {
		t.Errorf("table.grid rule body missing width: 100%%: %q", tableBody)
	}

	// 2. All four internal-role rules are wrapped in :where(...) (specificity 0,0,0).
	wantWhere := []struct {
		sel  string
		disp string
	}{
		{":where(.sp table.grid > thead)", "table-header-group"},
		{":where(.sp table.grid > tbody)", "table-row-group"},
		{":where(.sp table.grid tr)", "table-row"},
		{":where(.sp table.grid th)", "table-cell"},
		{":where(.sp table.grid td)", "table-cell"},
	}
	for _, w := range wantWhere {
		idx := strings.Index(topLevel, w.sel)
		if idx < 0 {
			t.Errorf("missing :where() rule for %q in unlayered HouseStyle CSS", w.sel)
			continue
		}
		after := topLevel[idx:]
		o := strings.Index(after, "{")
		c := strings.Index(after, "}")
		if o < 0 || c < 0 || c < o {
			t.Errorf("malformed rule after %q", w.sel)
			continue
		}
		body := after[o+1 : c]
		if !strings.Contains(body, "display") || !strings.Contains(body, w.disp) {
			t.Errorf("rule %q body = %q, want display: %s", w.sel, strings.TrimSpace(body), w.disp)
		}
	}

	// 3. Outside low-priority cascade layers, no unwrapped .sp table.grid internal
	// selector may declare display with specificity (0,2,2) after the :where() rules.
	roleSelectors := map[string]bool{
		".sp table.grid > thead": true,
		".sp table.grid > tbody": true,
		".sp table.grid tr":      true,
		".sp table.grid th":      true,
		".sp table.grid td":      true,
	}
	re := regexp.MustCompile(`(?s)([^{}]+)\{([^{}]*)\}`)
	for _, m := range re.FindAllStringSubmatch(topLevel, -1) {
		for _, s := range strings.Split(m[1], ",") {
			sel := strings.TrimSpace(s)
			if roleSelectors[sel] && strings.Contains(m[2], "display") {
				t.Errorf("unlayered unwrapped high-specificity display rule remains: %s {%s}", sel, m[2])
			}
		}
	}

	// 4. Bare .sp .grid container is still never pinned to display: table.
	for _, m := range re.FindAllStringSubmatch(topLevel, -1) {
		for _, s := range strings.Split(m[1], ",") {
			if strings.TrimSpace(s) == ".sp .grid" && strings.Contains(m[2], "display") {
				t.Errorf("bare .sp .grid must not pin display: %q", m[2])
			}
		}
	}
}
