package render

import "testing"

func TestFormatClassMaskDisplay(t *testing.T) {
	cases := []struct {
		raw      string
		wantText string
		wantShow bool
	}{
		{"0", "", false},
		{"256", "Warlock", true},
		{"1024", "Druid", true},
		{"1535", "Warrior, Paladin, Hunter, Rogue, Priest, Shaman, Mage, Warlock, Druid", true},
		{`"256"`, "Warlock", true},
		{" 256 ", "Warlock", true},
		{"32", "", false}, // ID 6 (Death Knight) absent from Forever ChrClasses
		{"", "", false},
		{"abc", "", false},
	}
	for _, tc := range cases {
		gotText, gotShow := FormatClassMaskDisplay(tc.raw)
		if gotText != tc.wantText || gotShow != tc.wantShow {
			t.Errorf("FormatClassMaskDisplay(%q) = (%q, %v), want (%q, %v)", tc.raw, gotText, gotShow, tc.wantText, tc.wantShow)
		}
	}
}

func TestFormatRaceMaskDisplay(t *testing.T) {
	cases := []struct {
		raw      string
		wantText string
		wantShow bool
	}{
		{"4294967373", "Human, Dwarf, Night Elf, Gnome", true},
		{"8589934770", "Orc, Undead, Tauren, Troll", true},
		{"18446744073709551615", "All races", true},
		{"4294967295", "All races", true},
		{"0", "", false},
		{`"4294967373"`, "Human, Dwarf, Night Elf, Gnome", true},
		{"not-a-number", "", false},
	}
	for _, tc := range cases {
		gotText, gotShow := FormatRaceMaskDisplay(tc.raw)
		if gotText != tc.wantText || gotShow != tc.wantShow {
			t.Errorf("FormatRaceMaskDisplay(%q) = (%q, %v), want (%q, %v)", tc.raw, gotText, gotShow, tc.wantText, tc.wantShow)
		}
	}
	// Low32 mask covering every playable race ID 1..11 (0x7FF).
	if got, ok := FormatRaceMaskDisplay("2047"); got != "All races" || !ok {
		t.Errorf("FormatRaceMaskDisplay(all playable races) = (%q, %v), want (All races, true)", got, ok)
	}
}

func TestFormatNPCLevelDisplay(t *testing.T) {
	cases := []struct {
		raw    string
		want   string
		wantOK bool
	}{
		{"[8, 12]", "8-12", true},
		{"[55, 55]", "55", true},
		{"60", "60", true},
		{`"abc"`, "", false},
		{"[0, 10]", "", false},
		{"[12, 8]", "8-12", true},
		{"[8]", "", false},
		{"null", "", false},
	}
	for _, tc := range cases {
		got, ok := FormatNPCLevelDisplay(tc.raw)
		if got != tc.want || ok != tc.wantOK {
			t.Errorf("FormatNPCLevelDisplay(%q) = (%q, %v), want (%q, %v)", tc.raw, got, ok, tc.want, tc.wantOK)
		}
	}
}
