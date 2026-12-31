package embed

import (
	"strings"
	"testing"
)

// TestTooltipsNPCLevelDisplay guards the NPC level fact rendering: the API
// exposes level as an array (e.g. [63,63]) plus an authoritative level_display
// string, so the tooltip must prefer level_display and never string-concat the
// raw array into "Level 63,63".
func TestTooltipsNPCLevelDisplay(t *testing.T) {
	if !strings.Contains(tooltipsJS, "f.level_display") {
		t.Error("tooltips.js must use f.level_display for the NPC level fact")
	}
	if strings.Contains(tooltipsJS, "line('Level ' + f.level);") {
		t.Error("tooltips.js still has the unguarded NPC line('Level ' + f.level); array concat")
	}
	// Quest level line is untouched.
	if !strings.Contains(tooltipsJS, "line('Level ' + f.level + ' quest');") {
		t.Error("tooltips.js lost the quest level fact line")
	}

	npcIdx := strings.Index(tooltipsJS, "} else if (kind === 'npc') {")
	if npcIdx < 0 {
		t.Fatal("npc branch missing")
	}
	rest := tooltipsJS[npcIdx:]
	end := strings.Index(rest, "} else if (kind === 'object') {")
	if end < 0 {
		t.Fatal("npc branch unterminated")
	}
	npcBody := rest[:end]
	dispIdx := strings.Index(npcBody, "f.level_display")
	arrIdx := strings.Index(npcBody, "Array.isArray(f.level)")
	if dispIdx < 0 || arrIdx < 0 {
		t.Errorf("npc branch must prefer level_display with an array-safe fallback: body=%q", npcBody)
	}
	if dispIdx >= 0 && arrIdx >= 0 && dispIdx > arrIdx {
		t.Error("npc branch must check level_display before the raw level fallback")
	}
	if !strings.Contains(npcBody, "'–'") {
		t.Error("npc branch array fallback must render differing level bands with an en dash, not a comma")
	}
}

// TestTooltipsTooltipLinkKeepAlive guards the pointer/focus keep-alive between
// the hovered anchor and the tooltip box (which is appended to <body>, outside
// the anchor) so the tooltip's own "Notthott" link is hoverable and clickable,
// while leaving clean mouseout/focusout dismissal when leaving both in place.
func TestTooltipsTooltipLinkKeepAlive(t *testing.T) {
	for _, tc := range []struct {
		name   string
		header string
	}{
		{"mouseout", "document.addEventListener('mouseout', function (ev) {"},
		{"focusout", "document.addEventListener('focusout', function (ev) {"},
	} {
		idx := strings.Index(tooltipsJS, tc.header)
		if idx < 0 {
			t.Fatalf("%s listener missing", tc.name)
		}
		rest := tooltipsJS[idx:]
		end := strings.Index(rest, "});")
		if end < 0 {
			t.Fatalf("%s listener unterminated", tc.name)
		}
		body := rest[:end]

		guard := "if (ev.relatedTarget && tip.contains(ev.relatedTarget)) return;"
		guardIdx := strings.Index(body, guard)
		hideIdx := strings.Index(body, "hide();")
		if guardIdx < 0 {
			t.Errorf("%s missing tooltip-into keep-alive guard %q: body=%q", tc.name, guard, body)
		}
		if hideIdx < 0 {
			t.Errorf("%s missing hide() dismissal: body=%q", tc.name, body)
		}
		if guardIdx >= 0 && hideIdx >= 0 && guardIdx > hideIdx {
			t.Errorf("%s keep-alive guard must precede hide(): body=%q", tc.name, body)
		}
		if !strings.Contains(body, "tip.contains(ev.target)") {
			t.Errorf("%s must handle pointer/focus leaving the tooltip itself: body=%q", tc.name, body)
		}
	}
}

// TestTooltipsPointerGapBridge guards the invisible hover bridges on .notthott-tip
// that span the 8px position() gap between the anchor and the tooltip box. Without
// them, slow pointer movement from the anchor to the tooltip's own link crosses
// bare body and fires mouseout with relatedTarget outside the tip, hiding it.
func TestTooltipsPointerGapBridge(t *testing.T) {
	for _, want := range []string{
		".notthott-tip::before,.notthott-tip::after{content:\"\";position:absolute;left:0;right:0;height:10px}",
		".notthott-tip::before{top:-10px}",
		".notthott-tip::after{bottom:-10px}",
	} {
		if !strings.Contains(tooltipsJS, want) {
			t.Errorf("tooltips.js missing hover gap bridge rule %q", want)
		}
	}
}
