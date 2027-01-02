package render

import (
	"context"
	"strings"
	"testing"
)

func TestProfessionsNavigationAndDatabaseHubSeparation(t *testing.T) {
	foundNav := false
	for _, item := range NavLinks() {
		if item.Href == "/professions" {
			foundNav = true
			if item.Label != "Professions" {
				t.Errorf("NavLinks() Professions label = %q, want Professions", item.Label)
			}
		}
	}
	if !foundNav {
		t.Errorf("NavLinks() does not contain /professions")
	}

	headerGroups := HeaderDatabaseGroups()
	headerProf := false
	totalHeaderProf := 0
	for _, g := range headerGroups {
		if g.Key == "professions-services" {
			profIdx, trainerIdx := -1, -1
			for i, l := range g.Links {
				if l.Href == "/professions" {
					profIdx = i
					headerProf = true
					totalHeaderProf++
				}
				if l.Href == "/trainers" {
					trainerIdx = i
				}
			}
			if profIdx < 0 || (trainerIdx >= 0 && profIdx > trainerIdx) {
				t.Errorf("HeaderDatabaseGroups() professions-services order wrong: profIdx=%d trainerIdx=%d", profIdx, trainerIdx)
			}
		}
		for _, l := range g.Links {
			if l.Href == "/professions" && g.Key != "professions-services" {
				t.Errorf("/professions found in unexpected group %q", g.Key)
			}
		}
	}
	if !headerProf {
		t.Errorf("HeaderDatabaseGroups() does not contain /professions")
	}
	if totalHeaderProf != 1 {
		t.Errorf("/professions count in HeaderDatabaseGroups = %d, want 1", totalHeaderProf)
	}

	// DatabaseGroups() stays the 22-card home taxonomy with no /professions.
	dbTotal := 0
	for _, g := range DatabaseGroups() {
		for _, l := range g.Links {
			dbTotal++
			if l.Href == "/professions" {
				t.Errorf("DatabaseGroups() must not contain /professions")
			}
		}
	}
	if dbTotal != 22 {
		t.Errorf("DatabaseGroups() total links = %d, want 22", dbTotal)
	}

	// Non-mutation: calling HeaderDatabaseGroups() again still gives 1 entry and 22 DB links.
	_ = HeaderDatabaseGroups()
	againTotal := 0
	for _, g := range DatabaseGroups() {
		againTotal += len(g.Links)
	}
	if againTotal != 22 {
		t.Errorf("DatabaseGroups() mutated to %d links", againTotal)
	}

	foundFooter := false
	for _, l := range FooterLinks() {
		if l.Href == "/professions" {
			foundFooter = true
		}
	}
	if !foundFooter {
		t.Errorf("FooterLinks() missing /professions")
	}

	// Shared Shell used on `/` renders header dropdown and footer links to /professions.
	var b strings.Builder
	if err := Shell(PageMeta{Title: "Home", Build: "1.60.1.71619"}).Render(context.Background(), &b); err != nil {
		t.Fatalf("render Shell: %v", err)
	}
	if !strings.Contains(b.String(), `href="/professions"`) {
		t.Errorf("rendered Shell HTML missing href=\"/professions\"")
	}
}
