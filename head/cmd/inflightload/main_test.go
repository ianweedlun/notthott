package main

import (
	"os"
	"reflect"
	"testing"
)

const fixtureLua = `
local global_classic = {
  ["Horde"] = {
    [10] = {
      ["name"] = "The Sepulcher",
      [11] = 112,
      [13] = 95,
      [79] = 100,
    },
    [79] = {
      [80] = 443,
    },
    ["Nighthaven"] = {   -- Flightpath started by gossip option.
      ["Thunder Bluff"] = 543,
    },
  },
  ["Alliance"] = {
    [2] = {
      ["name"] = "Stormwind",
      [4] = 82,
      [80] = 100,
    },
    [80] = {
      [79] = 366,
    },
    [79] = {
      [80] = 364,
    },
  },
}

local global_tbc = {
}

local global_forever = {
  ["Horde"] = {
    [10] = {
      [13] = 74,
      [11] = 70,
      [11] = 65,
    },
    [3203] = {
      ["name"] = "Rog'mar",
      [11] = 582,
    },
  },
  ["Alliance"] = {
    [2] = {
      [3276] = 245,
    },
  },
}

-- Make these available for export.
`

func TestParseAndMergeFixture(t *testing.T) {
	cb, err := extractLuaTableBlock(fixtureLua, "local global_classic = {")
	if err != nil {
		t.Fatalf("extract classic: %v", err)
	}
	fb, err := extractLuaTableBlock(fixtureLua, "local global_forever = {")
	if err != nil {
		t.Fatalf("extract forever: %v", err)
	}
	classic, err := parseSection(cb)
	if err != nil {
		t.Fatalf("parse classic: %v", err)
	}
	forever, err := parseSection(fb)
	if err != nil {
		t.Fatalf("parse forever: %v", err)
	}

	if got := len(classic.pairsByFaction["Horde"]); got != 4 {
		t.Errorf("classic Horde distinct pairs = %d, want 4", got)
	}
	if classic.stringSourceTables != 1 || classic.stringDurationEntries != 1 {
		t.Errorf("string skips = tables %d durations %d, want 1/1", classic.stringSourceTables, classic.stringDurationEntries)
	}
	if classic.duplicateCollisions != 0 {
		t.Errorf("classic collisions = %d, want 0", classic.duplicateCollisions)
	}
	// Forever Horde has duplicate [11] -> min(70,65)=65 with 1 collision.
	if forever.duplicateCollisions != 1 {
		t.Errorf("forever collisions = %d, want 1", forever.duplicateCollisions)
	}
	if forever.pairsByFaction["Horde"][pairKey{Src: 10, Dst: 11}] != 65 {
		t.Errorf("duplicate intra-table key must take min = 65")
	}
	if forever.stringDurationEntries != 0 {
		t.Errorf("name label must not count as string duration")
	}

	m := mergeEras(classic, forever)
	if got := countForeverOverwrites(classic, forever); got != 2 {
		// classic Horde [10] has [11]=112 and [13]=95; forever overwrites both = 2.
		t.Errorf("forever overwrites = %d, want 2", got)
	}
	// (10,11): forever overwrite to 65; (10,13): overwrite to 74; (3203,11): new 582.
	want := map[pairKey]int{
		{Src: 2, Dst: 4}:     82,
		{Src: 2, Dst: 3276}:  245,
		{Src: 10, Dst: 11}:   65,
		{Src: 10, Dst: 13}:   74,
		{Src: 10, Dst: 79}:   100,
		{Src: 2, Dst: 80}:    100,
		{Src: 79, Dst: 80}:   364, // cross-faction min(443, 364)
		{Src: 80, Dst: 79}:   366, // Alliance only
		{Src: 3203, Dst: 11}: 582,
	}
	if !reflect.DeepEqual(m.pairs, want) {
		t.Errorf("merged pairs mismatch:\n got=%v\nwant=%v", m.pairs, want)
	}
	if len(m.conflicts) != 1 || m.conflicts[0].From != 79 || m.conflicts[0].To != 80 || m.conflicts[0].ChosenSeconds != 364 {
		t.Errorf("cross-faction conflicts = %+v, want one (79,80)->364", m.conflicts)
	}

	// Determinism across repeated runs (Go map iteration randomized).
	for i := 0; i < 10; i++ {
		again := mergeEras(classic, forever)
		if !reflect.DeepEqual(again.pairs, m.pairs) {
			t.Fatal("non-deterministic merge across runs")
		}
	}
}

func TestParseSectionRejectsBadInput(t *testing.T) {
	if _, err := extractLuaTableBlock("nothing here", "local global_classic = {"); err == nil {
		t.Fatal("expected missing marker error")
	}
	badZeroML := "{\n  [\"Horde\"] = {\n    [10] = {\n      [11] = 0,\n    },\n  },\n}\n"
	if _, err := parseSection(badZeroML); err == nil {
		t.Fatalf("expected non-positive seconds error for %s", badZeroML)
	}
}

func TestPinnedInputParsesExpectedCounts(t *testing.T) {
	p := defaultInputPath
	if _, err := os.Stat(p); err != nil {
		t.Skipf("pinned local input %s not present: %v", p, err)
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if got := sha256Hex(raw); got != pinnedInputSHA256 {
		t.Fatalf("pinned sha mismatch: got %s want %s", got, pinnedInputSHA256)
	}
	cb, err := extractLuaTableBlock(string(raw), "local global_classic = {")
	if err != nil {
		t.Fatal(err)
	}
	fb, err := extractLuaTableBlock(string(raw), "local global_forever = {")
	if err != nil {
		t.Fatal(err)
	}
	c, err := parseSection(cb)
	if err != nil {
		t.Fatal(err)
	}
	f, err := parseSection(fb)
	if err != nil {
		t.Fatal(err)
	}
	m := mergeEras(c, f)
	if len(c.pairsByFaction["Horde"]) != 459 || len(c.pairsByFaction["Alliance"]) != 423 {
		t.Fatalf("classic faction pairs = %d/%d, want 459/423", len(c.pairsByFaction["Horde"]), len(c.pairsByFaction["Alliance"]))
	}
	if m.stats.ClassicUnionPairs != 880 {
		t.Fatalf("classic union = %d, want 880", m.stats.ClassicUnionPairs)
	}
	if m.stats.ForeverRawPairs != 71 || m.stats.ForeverOverwrites != 26 {
		t.Fatalf("forever raw/overwrites = %d/%d, want 71/26", m.stats.ForeverRawPairs, m.stats.ForeverOverwrites)
	}
	if m.stats.MergedPairs != 924 {
		t.Fatalf("merged pairs = %d, want 924", m.stats.MergedPairs)
	}
	if len(m.conflicts) != 2 || m.stats.CrossFactionShared != 3 {
		t.Fatalf("conflicts/shared = %d/%d, want 2/3", len(m.conflicts), m.stats.CrossFactionShared)
	}
	if c.stringSourceTables+f.stringSourceTables != 2 || c.stringDurationEntries+f.stringDurationEntries != 2 {
		t.Fatalf("string skips = %d tables / %d durations, want 2/2",
			c.stringSourceTables+f.stringSourceTables, c.stringDurationEntries+f.stringDurationEntries)
	}
}
