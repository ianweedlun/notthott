package talents

import (
	"net/http"
	"strings"
	"testing"
)

func TestTierCountLabel(t *testing.T) {
	cases := []struct {
		n    int
		want string
	}{
		{1, "1 tier"},
		{2, "2 tiers"},
		{7, "7 tiers"},
		{0, "0 tiers"},
	}
	for _, tc := range cases {
		if got := tierCountLabel(tc.n); got != tc.want {
			t.Errorf("tierCountLabel(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}
}

func sevenTierStub() *stubQuerier {
	talents := make([]TalentRecord, 0, 7)
	for tier := 0; tier < 7; tier++ {
		talents = append(talents, TalentRecord{
			ID:          string(rune('a' + tier)),
			Name:        "Tier Talent",
			TabID:       "41",
			Tier:        tier,
			ColumnIndex: 0,
			SpellID:     "11129",
			SpellRanks:  []string{"11129"},
		})
	}
	return &stubQuerier{
		meta: testMeta(),
		tabs: []TabRecord{
			{ID: "41", Name: "Fire", ClassName: "Mage", ClassMask: 128, OrderIndex: 1, TalentCount: 7},
		},
		talents: map[string][]TalentRecord{"41": talents},
	}
}

func TestTreePageHeaderTierPlural(t *testing.T) {
	rec := doTree(t, "/talents/41", sevenTierStub())
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /talents/41 status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	const wantLine = "7 talents · 7 tiers · source details are listed once at the bottom of the page"
	if !strings.Contains(body, wantLine) {
		t.Errorf("header line missing proper tier plural; want %q present", wantLine)
	}
	if strings.Contains(body, "tier(s)") {
		t.Error(`rendered header still contains literal "tier(s)"`)
	}
}

func TestTreePageHeaderZeroTiers(t *testing.T) {
	q := &stubQuerier{
		meta: testMeta(),
		tabs: []TabRecord{
			{ID: "41", Name: "Fire", ClassName: "Mage", ClassMask: 128, OrderIndex: 1, TalentCount: 0},
		},
	}
	rec := doTree(t, "/talents/41", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("empty tab status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "0 talents · 0 tiers · source details are listed once at the bottom of the page") {
		t.Error("empty tab header missing 0 tiers plural")
	}
	if strings.Contains(body, "tier(s)") {
		t.Error(`empty tab header still contains literal "tier(s)"`)
	}
}
