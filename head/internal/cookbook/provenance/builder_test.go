package provenance

import (
	"strings"
	"testing"
)

const syntheticQuestie = `# Licensing

## QuestieDB's licensing

### All rights reserved disclaimer

Because QuestieDB historically never had a proper license, consider
content not covered above as "all rights reserved".

That being said, the team is alright with copying under GPLv3 terms.

This does NOT extend to the Questie name and logo!

### GPLv3

Later section text.
`

const syntheticForever = `WoW Forever database (forever-db / ForeverDB)

Sources and their licences:

- QuestieDB (https://github.com/Questie/QuestieDB) - offered under GPL v3;
  older contributions were never formally licensed.
- VMaNGOS world database (https://github.com/vmangos/core) - GNU GPL v2 or (at your option)
  any later version, used here under GPL v3.
- cMaNGOS classic-db (https://github.com/cmangos/classic-db) - GNU GPL v3.
- AllTheThings (https://github.com/ATTWoWAddon/AllTheThings) - MIT licence, copyright (c) 2026
  AllTheThings WoW Addon.
- LegacyForever (https://github.com/cjber/legacy-forever) - GNU GPL v3 or later.
- Shortest Path Forever (https://github.com/cjber/shortest-path-forever) - GNU GPL v3 or later.
- pfQuest database (https://github.com/shagu/pfQuest) - MIT licence, copyright (c)
  2017-2021 Eric Mauser (Shagu).
- Drop Tables (https://github.com/valcheffnet/DropTables) - data under CC BY-SA 4.0, credited as
  "Drop Tables contributors"; the Drop Tables data itself stays under CC BY-SA 4.0.
- Kovarel (https://kovarel.com) - reputation reference, used with
  Kovarel's permission (December 2026) and credited with this link back.
- Zone borders are worked out from the client's own terrain files.
- Translations: game data texts.
`

const syntheticPolestarLicense = `Polestar
Copyright (c) 2026 The Polestar authors

Polestar is free software: you can redistribute it and/or modify it under the
terms of the GNU General Public License as published by the Free Software
Foundation, version 3.
`

const syntheticPolestarException = `# Additional permissions

Polestar is licensed under the GNU General Public License version 3
([LICENSE](LICENSE)), with these additional permissions.

## Guide packs

> Additional permission text.
`

func syntheticInput() PlanInput {
	return PlanInput{
		QuestieLicenseText: syntheticQuestie, QuestieLicensePath: "/synthetic/questie/LICENSE.md",
		QuestieRepoURL: "https://github.com/Questie/QuestieDB.git", QuestieGitCommit: strings.Repeat("a", 40),
		ForeverLicenseText: syntheticForever, ForeverLicensePath: "/synthetic/forever/LICENSE-DATA.txt",
		ForeverRepoURL: "https://github.com/foreverfraddons/forever-db", ForeverGitCommit: strings.Repeat("b", 40),
		PolestarLicenseText: syntheticPolestarLicense, PolestarLicensePath: "/synthetic/polestar/LICENSE",
		PolestarExceptionText: syntheticPolestarException, PolestarExceptionPath: "/synthetic/polestar/LICENSE-EXCEPTION.md",
		PolestarRepoURL: "https://github.com/Polestar-Guides/polestar.git", PolestarGitCommit: strings.Repeat("c", 40),
		PolestarDatapackageVersion: "2026.12.1", PolestarDatapackageProducerCommit: strings.Repeat("d", 40),
		Snapshots: []SnapshotInput{
			{OriginKey: "client-db2", ArtifactLabel: "Client DB2 SQLite snapshot", SourceFilePath: "/synthetic/wowf.sqlite", ArtifactSHA256: strings.Repeat("1", 64), BuildPin: "1.60.1.71619"},
			{OriginKey: "classic-era-client", ArtifactLabel: "classicera-1.15.9.71313.sqlite", SourceFilePath: "/synthetic/classic.sqlite", ArtifactSHA256: strings.Repeat("2", 64), BuildPin: "1.15.9.71313"},
		},
	}
}

func TestBuildPlanRegistryAndComponents(t *testing.T) {
	plan, err := BuildPlan(syntheticInput())
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Registry) != 2 {
		t.Fatalf("registry rows = %d, want 2", len(plan.Registry))
	}
	byKey := map[string]RegistryRow{}
	for _, r := range plan.Registry {
		byKey[r.OriginKey] = r
	}
	q := byKey["questiedb"]
	if q.LicenseSPDX != "LicenseRef-QuestieDB-Mixed" {
		t.Fatalf("questiedb license_spdx = %q", q.LicenseSPDX)
	}
	if !strings.Contains(syntheticQuestie, q.Notes) {
		t.Fatalf("questiedb notes not verbatim substring of synthetic questie license")
	}
	if !strings.Contains(q.Notes, "All rights reserved disclaimer") {
		t.Fatalf("questiedb notes missing disclaimer heading: %q", q.Notes)
	}
	p := byKey["polestar"]
	// Preamble grants version 3 only (no or-later) => GPL-3.0.
	if p.LicenseSPDX != "GPL-3.0" {
		t.Fatalf("polestar license_spdx = %q, want GPL-3.0", p.LicenseSPDX)
	}
	if !strings.Contains(p.Notes, "Polestar is licensed under the GNU General Public License version 3") {
		t.Fatalf("polestar notes missing verbatim exception first paragraph: %q", p.Notes)
	}
	if !strings.Contains(p.Notes, "datapackage version 2026.12.1") {
		t.Fatalf("polestar notes missing datapackage pin: %q", p.Notes)
	}

	wantKeys := []string{"questiedb", "vmangos", "cmangos-classic-db", "allthethings", "legacyforever", "shortest-path-forever", "pfquest", "drop-tables", "kovarel", "client-terrain"}
	if len(plan.Components) != len(wantKeys) {
		t.Fatalf("components = %d, want %d", len(plan.Components), len(wantKeys))
	}
	for i, want := range wantKeys {
		c := plan.Components[i]
		if c.ComponentKey != want {
			t.Fatalf("component[%d] = %q, want %q", i, c.ComponentKey, want)
		}
		if c.ParentOriginKey != "foreverdb-quest-rates" {
			t.Fatalf("component %s parent = %q", want, c.ParentOriginKey)
		}
		if !strings.Contains(syntheticForever, c.LicenseTermsSummary) {
			t.Fatalf("component %s terms not verbatim substring", want)
		}
	}
	compByKey := map[string]ComponentRow{}
	for _, c := range plan.Components {
		compByKey[c.ComponentKey] = c
	}
	if compByKey["drop-tables"].ComponentLicense != "CC-BY-SA-4.0" {
		t.Fatalf("drop-tables license = %q", compByKey["drop-tables"].ComponentLicense)
	}
	if !strings.Contains(compByKey["drop-tables"].LicenseTermsSummary, "stays under CC BY-SA 4.0") {
		t.Fatalf("drop-tables terms missing CC BY-SA retention sentence")
	}
	if compByKey["kovarel"].ComponentLicense == "" || !strings.Contains(compByKey["kovarel"].LicenseTermsSummary, "permission (December 2026)") {
		t.Fatalf("kovarel component wrong: %+v", compByKey["kovarel"])
	}
	if compByKey["vmangos"].ComponentLicense != "GPL-2.0-or-later (incorporated into GPLv3 work per upstream note)" {
		t.Fatalf("vmangos license = %q", compByKey["vmangos"].ComponentLicense)
	}
	// Evidence: 4 license texts + 2 snapshots.
	if len(plan.Evidence) != 6 {
		t.Fatalf("evidence rows = %d, want 6", len(plan.Evidence))
	}
	foundSnap := false
	for _, e := range plan.Evidence {
		if e.ArtifactKind == "source_snapshot" && e.ArtifactLabel == "Client DB2 SQLite snapshot" && e.BuildPin == "1.60.1.71619" {
			foundSnap = true
		}
		if e.ArtifactKind == "license_text" && !strings.Contains(e.FullText, e.Excerpt[:min(20, len(e.Excerpt))]) {
			t.Fatalf("evidence %s excerpt not prefix of full_text", e.ArtifactLabel)
		}
	}
	if !foundSnap {
		t.Fatalf("client snapshot evidence missing")
	}
	// Digest stable and non-empty.
	if plan.ContentDigest == "" || len(plan.ContentDigest) != 64 {
		t.Fatalf("digest = %q", plan.ContentDigest)
	}
	if plan.ContentDigest != plan.Digest() {
		t.Fatalf("stored digest %s != recomputed %s", plan.ContentDigest, plan.Digest())
	}
}

func TestBuildPlanDeterministicUnderSnapshotShuffle(t *testing.T) {
	a, err := BuildPlan(syntheticInput())
	if err != nil {
		t.Fatal(err)
	}
	in := syntheticInput()
	in.Snapshots[0], in.Snapshots[1] = in.Snapshots[1], in.Snapshots[0]
	b, err := BuildPlan(in)
	if err != nil {
		t.Fatal(err)
	}
	if a.ContentDigest != b.ContentDigest {
		t.Fatalf("digest differs under shuffle: %s vs %s", a.ContentDigest, b.ContentDigest)
	}
}

func TestBuildPlanFailsClosed(t *testing.T) {
	// Missing ForeverDB component bullet.
	in := syntheticInput()
	in.ForeverLicenseText = strings.Replace(in.ForeverLicenseText, "- Kovarel", "- SomeoneElse", 1)
	if _, err := BuildPlan(in); err == nil {
		t.Fatal("expected error when kovarel bullet missing")
	}
	// Missing Questie disclaimer.
	in = syntheticInput()
	in.QuestieLicenseText = strings.Replace(in.QuestieLicenseText, "All rights reserved disclaimer", "Removed heading", 1)
	if _, err := BuildPlan(in); err == nil {
		t.Fatal("expected error when disclaimer heading missing")
	}
	// Supplied hash mismatch.
	in = syntheticInput()
	in.QuestieLicenseSHA256 = strings.Repeat("0", 64)
	if _, err := BuildPlan(in); err == nil {
		t.Fatal("expected error on questie sha mismatch")
	}
	// Bad snapshot hash.
	in = syntheticInput()
	in.Snapshots[0].ArtifactSHA256 = "not-hex-64"
	if _, err := BuildPlan(in); err == nil {
		t.Fatal("expected error on short snapshot sha")
	}
	// Empty license text.
	in = syntheticInput()
	in.ForeverLicenseText = ""
	if _, err := BuildPlan(in); err == nil {
		t.Fatal("expected error on empty forever license")
	}
}

func TestPolestarSPDXOrLaterBranch(t *testing.T) {
	in := syntheticInput()
	in.PolestarLicenseText = "Licensed under GPL version 3 or (at your option) any later version.\n"
	plan, err := BuildPlan(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range plan.Registry {
		if r.OriginKey == "polestar" && r.LicenseSPDX != "GPL-3.0-or-later" {
			t.Fatalf("polestar spdx = %q, want GPL-3.0-or-later", r.LicenseSPDX)
		}
	}
	// A third-party "Portions" or-later notice must not flip the main license.
	in = syntheticInput()
	in.PolestarLicenseText = syntheticPolestarLicense +
		"\nPortions Copyright X, licensed under version 3 or (at your option) any later version.\n"
	plan, err = BuildPlan(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range plan.Registry {
		if r.OriginKey == "polestar" && r.LicenseSPDX != "GPL-3.0" {
			t.Fatalf("polestar spdx with portions = %q, want GPL-3.0", r.LicenseSPDX)
		}
	}
}
