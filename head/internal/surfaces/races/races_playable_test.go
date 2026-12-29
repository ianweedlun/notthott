package races

import (
	"strings"
	"testing"
)

// races_playable_test.go — R12 playable-default coverage (2026-12-29 ruling
// C1=A): the default /races view lists the playable races (held
// character-creation class rows); every all-client-races (58 live) contract
// lives under ?all=1 via the visible toggle link.

func TestPlayableDefaultAndAllToggle(t *testing.T) {
	q := sampleFixtures(t)

	// Default view: only the playable fixtures (Human 1, Orc 2); Fel Orc (12,
	// no class rows) is not shown.
	_, doc := serveTest(t, q, "/races")
	if got := doc.Find("[data-race-card]").Length(); got != 2 {
		t.Fatalf("default race cards = %d, want 2 (playable fixtures)", got)
	}
	if doc.Find(`[data-race-card="12"]`).Length() != 0 {
		t.Fatalf("non-playable Fel Orc must not render in the default view")
	}
	if got := doc.Find("tr[data-matrix-race]").Length(); got != 2 {
		t.Fatalf("default matrix rows = %d, want 2 (matrix always draws every race with held class rows)", got)
	}
	shown := strings.TrimSpace(doc.Find("[data-race-shown]").AttrOr("data-race-shown", ""))
	if shown != "2" {
		t.Fatalf("data-race-shown = %q, want 2", shown)
	}
	if total := doc.Find("p[data-race-shown] strong").Last().Text(); total != "3" {
		t.Fatalf("total race cards = %q, want 3 (the toggle never deletes held data)", total)
	}

	// Visible toggle link: Show all client races, preserving no params.
	toggle := doc.Find("a[data-races-toggle]")
	if toggle.Length() != 1 {
		t.Fatalf("toggle link count = %d, want 1", toggle.Length())
	}
	if got := toggle.AttrOr("data-races-toggle", ""); got != "false" {
		t.Fatalf("toggle state = %q, want false in the default view", got)
	}
	if got := strings.TrimSpace(toggle.Text()); got != "Show all client races" {
		t.Fatalf("toggle label = %q, want 'Show all client races'", got)
	}
	if href, _ := toggle.Attr("href"); href != "/races?all=1" {
		t.Fatalf("toggle href = %q, want /races?all=1", href)
	}

	// All-client view via ?all=1: every fixture race renders, including the
	// non-playable Fel Orc, with the same card behavior (bracketed links,
	// honest placeholder crests, lore drawer).
	_, docAll := serveTest(t, q, "/races?all=1")
	if got := docAll.Find("[data-race-card]").Length(); got != 3 {
		t.Fatalf("?all=1 race cards = %d, want 3", got)
	}
	if docAll.Find(`[data-race-card="12"]`).Length() != 1 {
		t.Fatalf("?all=1 must show the non-playable Fel Orc")
	}
	felOrc := docAll.Find(`[data-race-card="12"]`)
	if got := strings.TrimSpace(felOrc.Find("a").First().Text()); got != "[Fel Orc]" {
		t.Fatalf("?all=1 Fel Orc link = %q, want [Fel Orc]", got)
	}
	toggleAll := docAll.Find("a[data-races-toggle]")
	if toggleAll.Length() != 1 || toggleAll.AttrOr("data-races-toggle", "") != "true" {
		t.Fatalf("?all=1 toggle state wrong: %v", toggleAll.Length())
	}
	if got := strings.TrimSpace(toggleAll.Text()); got != "Playable races only" {
		t.Fatalf("?all=1 toggle label = %q, want 'Playable races only'", got)
	}
	if href, _ := toggleAll.Attr("href"); href != "/races" {
		t.Fatalf("?all=1 toggle href = %q, want /races", href)
	}
	if got := docAll.Find("tr[data-matrix-race]").Length(); got != 2 {
		t.Fatalf("?all=1 matrix rows = %d, want 2 (matrix unchanged by the toggle)", got)
	}
}

func TestPlayableTogglePreservesFilters(t *testing.T) {
	q := sampleFixtures(t)

	// faction + classes filters are preserved by the toggle in both directions.
	_, doc := serveTest(t, q, "/races?faction=neutral")
	toggle := doc.Find("a[data-races-toggle]")
	href, _ := toggle.Attr("href")
	if !strings.Contains(href, "faction=neutral") || !strings.Contains(href, "all=1") {
		t.Fatalf("toggle href = %q, want faction=neutral and all=1 preserved", href)
	}
	// Default view + faction=neutral intersects the playable set to zero
	// (Fel Orc is neutral but not playable): honest empty state.
	if got := doc.Find("[data-race-card]").Length(); got != 0 {
		t.Fatalf("faction=neutral default cards = %d, want 0 (honest empty)", got)
	}
	if doc.Find("[data-empty-results]").Length() != 1 {
		t.Fatalf("faction=neutral default must render the honest empty state")
	}

	// Same filter with all=1 shows the neutral Fel Orc.
	_, docAll := serveTest(t, q, "/races?faction=neutral&all=1")
	if got := docAll.Find("[data-race-card]").Length(); got != 1 {
		t.Fatalf("faction=neutral&all=1 cards = %d, want 1 (Fel Orc)", got)
	}

	// classes=none under ?all=1 keeps the no-class-rows contract.
	_, docNone := serveTest(t, q, "/races?classes=none&all=1")
	if got := docNone.Find("[data-race-card]").Length(); got != 1 {
		t.Fatalf("classes=none&all=1 cards = %d, want 1 (only Fel Orc lacks classes)", got)
	}
	if docNone.Find(`[data-race-card="12"]`).Length() != 1 {
		t.Fatalf("classes=none&all=1 must show Fel Orc")
	}
}

func TestPlayableAllParamValidation(t *testing.T) {
	q := sampleFixtures(t)
	for _, bad := range []string{"/races?all=2", "/races?all=yes", "/races?all=-1"} {
		if rec, _ := serveTest(t, q, bad); rec.Code != 400 {
			t.Fatalf("%s status = %d, want 400", bad, rec.Code)
		}
	}
	// ?all=0 is an explicit off and behaves like the default playable view.
	_, doc := serveTest(t, q, "/races?all=0")
	if got := doc.Find("[data-race-card]").Length(); got != 2 {
		t.Fatalf("?all=0 cards = %d, want 2 (explicit playable default)", got)
	}
	if _, ok := doc.Find("a[data-races-toggle]").Attr("href"); !ok {
		t.Fatalf("?all=0 must still render the toggle link")
	}
}
