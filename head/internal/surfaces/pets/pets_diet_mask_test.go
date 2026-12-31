package pets

import (
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

var testPetFoodLabels = []string{"Meat", "Fish", "Cheese", "Bread", "Fungus", "Fruit", "Raw Meat", "Raw Fish"}

func TestFormatPetFoodMaskTable(t *testing.T) {
	cases := []struct {
		mask int
		want string
	}{
		{0, ""},
		{1, "Meat"},
		{2, "Fish"},
		{3, "Meat, Fish"},
		{14, "Fish, Cheese, Bread"},
		{63, "Meat, Fish, Cheese, Bread, Fungus, Fruit"},
		{64, "Raw Meat"},
		{128, "Raw Fish"},
		{178, "Fish, Fungus, Fruit, Raw Fish"},
		{255, "Meat, Fish, Cheese, Bread, Fungus, Fruit, Raw Meat, Raw Fish"},
	}
	for _, tc := range cases {
		if got := formatPetFoodMaskLabels(testPetFoodLabels, tc.mask); got != tc.want {
			t.Errorf("formatPetFoodMask(%d) = %q, want %q", tc.mask, got, tc.want)
		}
	}
}

func dietFixtureQuerier(t *testing.T) fakeQuerier {
	t.Helper()
	iconDir = t.TempDir()
	mk := func(id, name, mask string) FamilyRecord {
		rows := []oracle2.FieldRow{
			fr(id, "name", `"`+name+`"`),
			fr(id, "pet_food_mask", mask),
			fr(id, "pet_talent_type", `0`),
			fr(id, "skill_line_0", `208`),
		}
		return buildFamilyRecord(id, rows)
	}
	return fakeQuerier{recs: []FamilyRecord{
		mk("2", "Cat", "3"),
		mk("3", "Bear", "63"),
		mk("28", "Remote Control", "0"),
	}}
}

func TestPetsDietBadgesVisibleAndAbsentForZero(t *testing.T) {
	q := dietFixtureQuerier(t)
	rec, doc := serveTest(t, q, "/pets")
	if rec.Code != 200 {
		t.Fatalf("browse status = %d", rec.Code)
	}
	visible := outsideDetailsText(t, rec.Body.String())
	for _, want := range []string{"Meat, Fish", "Meat, Fish, Cheese, Bread, Fungus, Fruit"} {
		if !strings.Contains(visible, want) {
			t.Errorf("visible diet %q missing outside <details>: %q", want, visible)
		}
	}
	// Mask 0 renders no diet pill on its card.
	rc := doc.Find(`[data-family-card="28"]`)
	if rc.Find("[data-pet-diet]").Length() != 0 {
		t.Errorf("mask 0 card must render no diet badge: %q", rc.Text())
	}
	if strings.Contains(rc.Text(), "Diet: 0") || strings.Contains(rc.Text(), "Diet: none") {
		t.Errorf("mask 0 card must not render a zero diet line: %q", rc.Text())
	}
	cat := doc.Find(`[data-family-card="2"]`)
	if got := strings.TrimSpace(cat.Find("[data-pet-diet]").Text()); got != "Meat, Fish" {
		t.Errorf("cat diet badge = %q, want %q", got, "Meat, Fish")
	}
	// Raw numeric mask stays inside the card drawer.
	if !strings.Contains(cat.Find("details").Text(), "Food mask 3") {
		t.Errorf("raw mask must remain in card drawer: %q", cat.Find("details").Text())
	}

	// Detail page: diet line visible, raw mask only in drawers.
	drec, _ := serveTest(t, q, "/pets/2")
	if drec.Code != 200 {
		t.Fatalf("detail status = %d", drec.Code)
	}
	dvis := outsideDetailsText(t, drec.Body.String())
	if !strings.Contains(dvis, "Diet:") || !strings.Contains(dvis, "Meat, Fish") {
		t.Errorf("detail diet line missing outside <details>: %q", dvis)
	}
	if strings.Contains(strings.ToLower(dvis), "pet_food_mask") {
		t.Errorf("raw property name visible outside <details>: %q", dvis)
	}
	// Detail for mask 0 keeps the plain gap sentence and shows no diet line.
	zrec, _ := serveTest(t, q, "/pets/28")
	zvis := outsideDetailsText(t, zrec.Body.String())
	if !strings.Contains(zvis, "Diet and creature membership details aren't available for this pet family yet.") {
		t.Errorf("mask 0 detail gap sentence missing: %q", zvis)
	}
	if strings.Contains(zvis, "Diet:") {
		t.Errorf("mask 0 detail must show no diet line: %q", zvis)
	}
}
