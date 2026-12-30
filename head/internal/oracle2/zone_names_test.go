package oracle2

import "testing"

func TestMergeMissingZoneNames(t *testing.T) {
	dst := map[int]string{
		331: "Ashenvale",
		41:  "Quest Label Deadwind",
	}
	rows := map[int]string{
		41:    "Deadwind Pass",  // overlap with different string: must NOT overwrite
		491:   "Razorfen Kraul", // missing positive id: must fill
		1337:  "Uldaman",        // missing positive id: must fill
		0:     "Zero Zone",      // non-positive id: must skip
		-1:    "Epic",           // negative id: must skip
		-676:  "Night Elf",      // negative id: must skip
		1585:  "",               // empty name: must skip
		10073: "",               // empty name: must skip
	}

	mergeMissingZoneNames(dst, rows)

	if dst[41] != "Quest Label Deadwind" {
		t.Errorf("existing key 41 overwritten: got %q, want %q", dst[41], "Quest Label Deadwind")
	}
	if dst[331] != "Ashenvale" {
		t.Errorf("existing key 331 changed: got %q, want %q", dst[331], "Ashenvale")
	}
	if got, ok := dst[491]; !ok || got != "Razorfen Kraul" {
		t.Errorf("missing key 491 not filled: got %q (present=%v), want %q", got, ok, "Razorfen Kraul")
	}
	if got, ok := dst[1337]; !ok || got != "Uldaman" {
		t.Errorf("missing key 1337 not filled: got %q (present=%v), want %q", got, ok, "Uldaman")
	}
	for _, skipped := range []int{0, -1, -676, 1585, 10073} {
		if v, ok := dst[skipped]; ok {
			t.Errorf("skipped id %d was added with %q", skipped, v)
		}
	}
	if len(dst) != 4 {
		t.Errorf("dst has %d keys, want 4: %v", len(dst), dst)
	}
}
