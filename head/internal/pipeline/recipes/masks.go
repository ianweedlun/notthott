package recipes

import "sort"

// DecodeClassMask decodes a class bitmask into class names sorted by ascending
// class ID. Bit (c - 1) corresponds to class ID c; only IDs present in
// classesByID (caller-built from client ChrClasses.ID / ChrClasses.Name_lang)
// are emitted, and only for 1 <= c <= 32 so shifts are never negative or out
// of range. Bits for absent class IDs (such as ID 6 Death Knight, absent from
// Forever ChrClasses, bit value 32) produce no label.
func DecodeClassMask(mask uint32, classesByID map[int]string) []string {
	ids := make([]int, 0, len(classesByID))
	for id := range classesByID {
		if id >= 1 && id <= 32 {
			ids = append(ids, id)
		}
	}
	sort.Ints(ids)

	names := make([]string, 0, len(ids))
	for _, id := range ids {
		if mask&(uint32(1)<<uint(id-1)) != 0 {
			names = append(names, classesByID[id])
		}
	}
	return names
}

// DecodeRaceMask decodes the low 32-bit race mask (mask & 0xFFFFFFFF) into race
// names sorted by ascending race ID. Bit (raceID - 1) corresponds to a ChrRaces
// row (ChrRaces.ID / ChrRaces.Name_lang). Guard: only race IDs in [1, 32] are
// checked so shifts stay inside bits 0..31 of the low-32 mask; bits above bit 31
// are ignored cleanly. High 32 bits of 64-bit raceMask strings are excluded
// deliberately: they correlate with Alliance/Horde faction side tags, not race
// names, and an open observation remains on their exact semantics. Names are
// never invented for IDs absent from raceNamesByID.
func DecodeRaceMask(mask uint64, raceNamesByID map[int]string) []string {
	low := uint32(mask & 0xFFFFFFFF)
	ids := make([]int, 0, len(raceNamesByID))
	for id := range raceNamesByID {
		if id >= 1 && id <= 32 {
			ids = append(ids, id)
		}
	}
	sort.Ints(ids)

	names := make([]string, 0, len(ids))
	for _, id := range ids {
		if low&(uint32(1)<<uint(id-1)) != 0 {
			names = append(names, raceNamesByID[id])
		}
	}
	return names
}
