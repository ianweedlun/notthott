package recipes

import (
	"reflect"
	"testing"
)

// Fixture provenance (client DB2, build 1.60.1.71619, DBCache hotfixes applied):
// /home/ian/notthott-data/wowf-1.60.1.71619.sqlite
// (_meta.dbcache_status='applied', _meta.dbcache_sha256=0f6e676b...,
// _meta.defs_wowdbdefs_commit=3a7954cfb8ee4f1132c83cd1859753294ee8964b),
// table ChrClasses columns (ID, Name_lang):
// SELECT ID, Name_lang FROM ChrClasses ORDER BY ID -> these exact 9 rows.
// ID 6 (Death Knight) is absent from Forever ChrClasses; bit 5 (value 32)
// therefore has no mapped class. Fixtures are embedded so tests run hermetically
// on CI with no game data or PostgreSQL.

var fixtureClassesByID = map[int]string{
	1:  "Warrior", // ChrClasses.ID=1,  Name_lang='Warrior'
	2:  "Paladin", // ChrClasses.ID=2,  Name_lang='Paladin'
	3:  "Hunter",  // ChrClasses.ID=3,  Name_lang='Hunter'
	4:  "Rogue",   // ChrClasses.ID=4,  Name_lang='Rogue'
	5:  "Priest",  // ChrClasses.ID=5,  Name_lang='Priest'
	7:  "Shaman",  // ChrClasses.ID=7,  Name_lang='Shaman'
	8:  "Mage",    // ChrClasses.ID=8,  Name_lang='Mage'
	9:  "Warlock", // ChrClasses.ID=9,  Name_lang='Warlock'
	11: "Druid",   // ChrClasses.ID=11, Name_lang='Druid'
}

func TestDecodeClassMask(t *testing.T) {
	allNine := []string{"Warrior", "Paladin", "Hunter", "Rogue", "Priest", "Shaman", "Mage", "Warlock", "Druid"}
	cases := []struct {
		name string
		mask uint32
		want []string
	}{
		{"warrior bit 0", 1, []string{"Warrior"}},
		// Verified on Shaman mail PvP ItemSparse.AllowableClass=64 rows, e.g.
		// ItemSparse.ID 16518 Blood Guard's Mail Walkers (1 << (7-1) = 64).
		{"shaman bit 6", 64, []string{"Shaman"}},
		{"druid bit 10", 1024, []string{"Druid"}},
		// Quest classes=256 on world:oracle quests 1471 The Binding and
		// 1473 Creature of the Void (classes_src world:polestar/eglink).
		{"warlock bit 8", 256, []string{"Warlock"}},
		{"zero mask", 0, []string{}},
		// 0x5FF sets bits 0..4,6..10 plus bit 5 (32 = absent ID 6); bit 5 skipped.
		{"all nine forever classes plus absent bit 5", 1535, allNine},
		{"0x5FF hex literal", 0x5FF, allNine},
		// 1<<4 (Priest) + 1<<5 (absent ID 6) -> only Priest returned.
		{"priest plus absent death knight bit", 1<<4 + 1<<5, []string{"Priest"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := DecodeClassMask(tc.mask, fixtureClassesByID)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("DecodeClassMask(%d) = %v, want %v", tc.mask, got, tc.want)
			}
		})
	}
}

func TestDecodeClassMaskIgnoresInvalidAndUnmappedIDs(t *testing.T) {
	m := map[int]string{
		0:  "ZeroID",
		-1: "NegativeID",
		33: "AboveUint32",
		6:  "MappedSixIfPresent",
	}
	// ID 6 present in map -> bit 5 = 32 matches ID 6 when caller supplies it;
	// IDs 0, -1 and 33 never cause invalid shifts.
	got := DecodeClassMask(0xFFFFFFFF, m)
	if !reflect.DeepEqual(got, []string{"MappedSixIfPresent"}) {
		t.Fatalf("unexpected decode with partial map: %v", got)
	}
}

// Fixture provenance: ChrRaces (ID, Name_lang) from the same pinned 71619
// hotfix-applied SQLite export:
// SELECT ID, Name_lang FROM ChrRaces WHERE ID BETWEEN 1 AND 8 ORDER BY ID.

var fixtureRaceNamesByID = map[int]string{
	1: "Human",
	2: "Orc",
	3: "Dwarf",
	4: "Night Elf",
	5: "Undead",
	6: "Tauren",
	7: "Gnome",
	8: "Troll",
}

func TestDecodeRaceMask(t *testing.T) {
	cases := []struct {
		name string
		mask uint64
		want []string
	}{
		// 0x10000004D = 4294967373 (EG Link 64-bit raceMask 000000010000004d;
		// world:polestar quest.races=4294967373 side=1, oracle /quests/5 raw
		// Races 4294967373). Low32 0x4D = bits 0,2,3,6 -> IDs 1,3,4,7.
		{"alliance low32 with faction high32", uint64(0x10000004D), []string{"Human", "Dwarf", "Night Elf", "Gnome"}},
		// 0x2000000B2 = 8589934770 (world:polestar quest.races=8589934770
		// side=2). Low32 0xB2 = bits 1,4,5,7 -> IDs 2,5,6,8.
		{"horde low32 with faction high32", uint64(0x00000002000000B2), []string{"Orc", "Undead", "Tauren", "Troll"}},
		// Low32 all bits set + high32 set -> only IDs 1..8 present in map.
		{"all ones ignores bits beyond map and high32", 0xFFFFFFFFFFFFFFFF, []string{"Human", "Orc", "Dwarf", "Night Elf", "Undead", "Tauren", "Gnome", "Troll"}},
		{"unknown bits absent from map ignored", 1<<8 | 1<<10 | 1<<31, []string{}},
		{"only high32 set decodes to nothing", uint64(0xFFFFFFFF00000000), []string{}},
		{"zero mask", 0, []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := DecodeRaceMask(tc.mask, fixtureRaceNamesByID)
			if len(tc.want) == 0 {
				if len(got) != 0 {
					t.Fatalf("DecodeRaceMask(%#x) = %v, want empty", tc.mask, got)
				}
				return
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("DecodeRaceMask(%#x) = %v, want %v", tc.mask, got, tc.want)
			}
		})
	}
}
