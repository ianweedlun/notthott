package embed

import (
	"strings"
	"testing"
)

// TestTooltipsTouchGuardInvariants guards the #287 touch first-tap state machine
// in the served JS. Live CDP verification lives in scripts/verify_embed_touch.sh.
func TestTooltipsTouchGuardInvariants(t *testing.T) {
	// Touch origin timestamp updated by touchstart and touch pointerdown in capture phase.
	for _, want := range []string{
		"var lastTouchTs = 0;",
		"document.addEventListener('touchstart', function () {",
		"lastTouchTs = Date.now();",
		"document.addEventListener('pointerdown', function (ev) {",
		"if (ev.pointerType === 'touch') lastTouchTs = Date.now();",
		"}, true);",
	} {
		if !strings.Contains(tooltipsJS, want) {
			t.Errorf("tooltips.js missing touch-origin tracking %q", want)
		}
	}

	// mouseover must ignore compatibility hover before showing the tooltip.
	mouseoverIdx := strings.Index(tooltipsJS, "document.addEventListener('mouseover', function (ev) {")
	if mouseoverIdx < 0 {
		t.Fatal("mouseover listener missing")
	}
	rest := tooltipsJS[mouseoverIdx:]
	endIdx := strings.Index(rest, "});")
	if endIdx < 0 {
		t.Fatal("mouseover listener unterminated")
	}
	mouseoverBody := rest[:endIdx]
	guardIdx := strings.Index(mouseoverBody, "if (Date.now() - lastTouchTs < 1000) return;")
	showIdx := strings.Index(mouseoverBody, "show(anchor);")
	if guardIdx < 0 || showIdx < 0 || guardIdx > showIdx {
		t.Errorf("mouseover must return on recent touch before show(anchor): body=%q", mouseoverBody)
	}

	// click guard: only coarse-pointer non-keyboard clicks when current !== anchor.
	clickWant := "if (coarse && ev.detail !== 0 && current !== anchor) { ev.preventDefault(); show(anchor); }"
	if !strings.Contains(tooltipsJS, clickWant) {
		t.Errorf("tooltips.js missing coarse touch click guard %q", clickWant)
	}

	// focusin also guards tap-induced focus (Chromium focuses a tapped link before click)
	// while leaving ordinary keyboard focus and Escape dismissal intact.
	focusIdx := strings.Index(tooltipsJS, "document.addEventListener('focusin', function (ev) {")
	if focusIdx < 0 {
		t.Fatal("focusin listener missing")
	}
	frest := tooltipsJS[focusIdx:]
	fend := strings.Index(frest, "});")
	if fend < 0 {
		t.Fatal("focusin listener unterminated")
	}
	fbody := frest[:fend]
	fGuard := strings.Index(fbody, "if (Date.now() - lastTouchTs < 1000) return;")
	fShow := strings.Index(fbody, "show(anchor);")
	if fGuard < 0 || fShow < 0 || fGuard > fShow {
		t.Errorf("focusin must ignore tap-induced focus before show(anchor): body=%q", fbody)
	}

	// Existing hover/focus/Escape dismissal paths remain intact.
	for _, want := range []string{
		"document.addEventListener('mouseout', function (ev) {",
		"document.addEventListener('focusout', function (ev) {",
		"if (ev.key === 'Escape') hide();",
	} {
		if !strings.Contains(tooltipsJS, want) {
			t.Errorf("tooltips.js missing existing dismissal/hover handler %q", want)
		}
	}
}
