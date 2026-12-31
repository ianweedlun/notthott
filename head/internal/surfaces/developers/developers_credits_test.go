package developers

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func outsideDetailsTextDev(t *testing.T, body string) string {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	doc.Find("script, style, noscript, template, details, svg").Remove()
	if m := doc.Find("main"); m.Length() > 0 {
		return m.Text()
	}
	return doc.Text()
}

func TestDevelopersAdditionalSourceCredits(t *testing.T) {
	body := renderDevelopersHTML(t)

	if strings.Contains(strings.ToLower(body), "wowhead") {
		t.Fatalf("rendered /developers must contain zero wowhead occurrences")
	}
	if strings.Contains(body, `href="#"`) {
		t.Fatalf("rendered /developers must contain no placeholder hrefs")
	}

	for _, want := range []string{
		"Additional data sources &amp; licenses",
		"Client database (DB2)",
		"item effect spell links and pet food labels",
		"https://github.com/cmangos/classic-db",
		"https://github.com/shagu/pfQuest",
		"https://github.com/SokratisV/WhatItDrops",
		"https://github.com/smoergi/OneForAll_Forever",
		"GPL-3.0-or-later",
		"Used for Camping object and crafting station data only.",
		"CMaNGOS classic-db",
		"pfQuest",
		"WhatItDrops",
		"OneForAll - Forever",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("rendered page missing %q", want)
		}
	}

	// Section 7(b) credit must be visible outside any drawer.
	visible := outsideDetailsTextDev(t, body)
	if !strings.Contains(visible, "Data from ForeverDB.net (https://foreverdb.net)") {
		t.Errorf("ForeverDB 7(b) credit missing outside <details>:\n%s", visible)
	}
	if !strings.Contains(visible, "Used for Camping object and crafting station data only.") {
		t.Errorf("OneForAll scope note missing outside <details>")
	}
	// No raw layer tags outside drawers.
	for _, bad := range []string{"annot:", "world:", "client:", "pet_food_mask"} {
		if strings.Contains(visible, bad) {
			t.Errorf("raw tag %q visible outside <details>", bad)
		}
	}

	// Verbatim blocks live inside closed details drawers.
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	detailsText := ""
	doc.Find("details").Each(func(_ int, s *goquery.Selection) {
		if _, open := s.Attr("open"); open {
			t.Errorf("credit details drawer must be closed by default")
		}
		detailsText += s.Text() + "\n"
	})
	for _, want := range []string{
		"WoW: Forever data in WhatItDrops: credits and licences",
		"Copyright (c) 2026 Blackthornes",
		"Forever Drop Tables contributors",
		"Data from Efficient Games (https://efficient.games)",
		"LibForeverLoot",
		"Copyright (c) 2017-2021 Eric Mauser (Shagu)",
		"Copyright (c) 2026 Pimptasty",
		"ProfessionDB",
		"Data: ForeverDB.net (https://foreverdb.net), build 1.60.1.71619",
		cmangosPinnedCommit,
		pfQuestPinnedCommit,
		whatItDropsPinnedCommit,
	} {
		if !strings.Contains(detailsText, want) {
			t.Errorf("verbatim credit %q missing inside <details> drawers", want)
		}
	}
	// The full LICENSE-DATA block is embedded verbatim (modulo HTML escaping
	// of &, <, > which templ applies to text nodes).
	needle := "Permission is hereby granted, free of charge, to any person obtaining a copy"
	if !strings.Contains(detailsText, needle) {
		t.Errorf("Blackthornes MIT body missing inside drawer")
	}
	if !strings.Contains(whatItDropsLicenseData, "WoW: Forever data in WhatItDrops") {
		t.Fatalf("embedded whatItDropsLicenseData constant lost its heading")
	}
	if !strings.Contains(pfQuestMITLicense, "Eric Mauser (Shagu)") {
		t.Fatalf("embedded pfQuest MIT constant lost its copyright line")
	}
	if !strings.Contains(foreverDBCreditBlock, "Data from ForeverDB.net (https://foreverdb.net)") {
		t.Fatalf("embedded ForeverDB credit block lost the required credit string")
	}
	if !strings.Contains(professionDBMIT, "Pimptasty") {
		t.Fatalf("embedded ProfessionDB MIT constant lost its copyright line")
	}
}
