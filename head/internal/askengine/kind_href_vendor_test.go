package askengine

import "testing"

// TestKindHrefVendorMapsToVendorStockRecord pins dwight F2: the
// vendors.sold_by rows (store_c.go) call kindHref("vendor", npcID), which had
// no case, so the hero example "who sells coarse thread?" rendered an empty
// Record column (view.rows[*].href == "") on live prod. The vendor rows must
// link the NPC's /vendors/{id} stock record (world:eglink), e.g. /vendors/66.
func TestKindHrefVendorMapsToVendorStockRecord(t *testing.T) {
	for _, tc := range []struct {
		id   int64
		want string
	}{
		{66, "/vendors/66"},
		{2118, "/vendors/2118"},
	} {
		if got := kindHref("vendor", tc.id); got != tc.want {
			t.Errorf("kindHref(\"vendor\", %d) = %q, want %q", tc.id, got, tc.want)
		}
	}
}

// TestKindHrefKnownKindsNonEmpty pins the class check: every kind the engine
// feeds into kindHref must resolve to a non-empty href, so no other advertised
// kind can ship a blank Record column the way vendor did.
func TestKindHrefKnownKindsNonEmpty(t *testing.T) {
	for _, kind := range []string{
		"item", "quest", "npc", "object", "spell", "faction", "reputation",
		"item_set", "dungeon", "zone", "vendor",
	} {
		if got := kindHref(kind, 66); got == "" {
			t.Errorf("kindHref(%q, 66) = \"\", want a non-empty record href", kind)
		}
	}
}
