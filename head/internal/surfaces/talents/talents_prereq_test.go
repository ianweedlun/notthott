package talents

import (
	"net/http"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// prereqDruidStub builds a hermetic Druid model with real pinned IDs and DBC
// prereq_talents ranks: Overgrowth 921 has PrereqRank 0 in Nature's Grasp 761
// (max rank 1), i.e. 1 required point.
func prereqDruidStub() *stubQuerier {
	q := newTestStub()
	q.tabs = []TabRecord{
		{ID: "283", Name: "Balance", ClassName: "Druid", ClassMask: 1024, OrderIndex: 0, TalentCount: 2},
		{ID: "284", Name: "Feral", ClassName: "Druid", ClassMask: 1024, OrderIndex: 1, TalentCount: 0},
		{ID: "285", Name: "Restoration", ClassName: "Druid", ClassMask: 1024, OrderIndex: 2, TalentCount: 0},
	}
	q.talents = map[string][]TalentRecord{
		"283": {
			plannerTalentRecord("761", "283", 0, 1, 1),
			plannerTalentRecord("921", "283", 0, 2, 4, PrereqRef{TalentID: "761", Rank: 0}),
		},
		"284": nil,
		"285": nil,
	}
	q.talents["283"][0].Name = "Nature's Grasp"
	q.talents["283"][1].Name = "Overgrowth"
	q.talents["283"][1].PrereqNames = map[string]string{"761": "Nature's Grasp"}
	return q
}

func TestPrereqZeroBasedOvergrowthSpendAndRemoval(t *testing.T) {
	q := prereqDruidStub()
	recs := q.talents["283"]

	m := newPlannerModel(recs)
	if m.prereqsMet(m.byID["921"]) {
		t.Fatal("prereqsMet(921) true with Nature's Grasp 761 at 0 points")
	}
	if m.canAdd(m.byID["921"]) {
		t.Fatal("canAdd(921) true with Nature's Grasp 761 at 0 points")
	}
	if !m.canAdd(m.byID["761"]) {
		t.Fatal("canAdd(761) false on fresh model")
	}
	m.add(m.byID["761"])
	if !m.prereqsMet(m.byID["921"]) || !m.canAdd(m.byID["921"]) {
		t.Fatal("Overgrowth 921 should be addable once Nature's Grasp 761 has 1 point")
	}

	// Removal of the last prerequisite point that would strand 921 is blocked.
	m2 := newPlannerModel(recs)
	if dropped := m2.evaluate([]BuildPair{{TalentID: 921, Rank: 1}}); dropped != 1 || m2.ranks["921"] != 0 {
		t.Fatalf("evaluate 921:1 without prereq dropped=%d rank921=%d, want 1/0", dropped, m2.ranks["921"])
	}
	m3 := newPlannerModel(recs)
	if dropped := m3.evaluate([]BuildPair{{TalentID: 761, Rank: 1}, {TalentID: 921, Rank: 1}}); dropped != 0 {
		t.Fatalf("legal (761:1,921:1) dropped=%d, want 0", dropped)
	}
	if m3.removePoint("761") {
		t.Fatal("removePoint(761) allowed, stranding dependent 921 at rank 1")
	}
	if m3.ranks["761"] != 1 || m3.ranks["921"] != 1 {
		t.Fatalf("after blocked remove ranks=(%d,%d), want (1,1)", m3.ranks["761"], m3.ranks["921"])
	}
	// Removing the dependent first, then the prerequisite is legal.
	if !m3.removePoint("921") || !m3.removePoint("761") {
		t.Fatal("removing dependent 921 then prereq 761 should be legal")
	}
	if m3.ranks["761"] != 0 || m3.ranks["921"] != 0 {
		t.Fatalf("after sequential removals ranks=(%d,%d), want (0,0)", m3.ranks["761"], m3.ranks["921"])
	}
}

func TestPrereqZeroBasedArcanePowerNeedsThreePoints(t *testing.T) {
	// Arcane Power 87 has DBC PrereqRank=2 on Arcane Instability 421 (max rank 3):
	// required points = 2 + 1 = 3, not 2 and not 0.
	ap := plannerTalentRecord("87", "81", 6, 1, 1, PrereqRef{TalentID: "421", Rank: 2})
	ai := plannerTalentRecord("421", "81", 5, 1, 3)
	m := newPlannerModel([]TalentRecord{ap, ai})
	for _, spent := range []int{0, 1, 2} {
		m.ranks["421"] = spent
		if m.prereqsMet(m.byID["87"]) {
			t.Errorf("prereqsMet(87) true with Arcane Instability at %d points, want false (needs 3)", spent)
		}
		apVal := m.byID["87"]
		apVal.Tier = 0 // isolate prereq rule from tier-6 budget in canAdd
		if m.canAdd(apVal) {
			t.Errorf("canAdd(87) true with Arcane Instability at %d points, want false", spent)
		}
	}
	m.ranks["421"] = 3
	if !m.prereqsMet(m.byID["87"]) {
		t.Error("prereqsMet(87) false with Arcane Instability at 3/3 points, want true")
	}
}

func TestPrereqTextPointsAndPluralization(t *testing.T) {
	got1 := prereqText([]PrereqRef{{TalentID: "761", Rank: 0}}, map[string]string{"761": "Nature's Grasp"})
	if got1 != "Requires 1 point in [Nature's Grasp]" {
		t.Errorf("prereqText rank index 0 = %q, want %q", got1, "Requires 1 point in [Nature's Grasp]")
	}
	got3 := prereqText([]PrereqRef{{TalentID: "421", Rank: 2}}, map[string]string{"421": "Arcane Instability"})
	if got3 != "Requires 3 points in [Arcane Instability]" {
		t.Errorf("prereqText rank index 2 = %q, want %q", got3, "Requires 3 points in [Arcane Instability]")
	}
}

func TestSSRPrereqBuildValidationDruid(t *testing.T) {
	q := prereqDruidStub()

	t.Run("illegal 921 without 761 dropped with notice", func(t *testing.T) {
		rec := doSlug(t, "/talents/druid?b=921:1", q)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		doc := semtest.ParseHTML(t, body)
		if v, _ := doc.Find(`article[data-talent-id="921"]`).Attr("data-rank"); v != "0" {
			t.Errorf("921 data-rank = %q, want 0 (prereq-illegal ?b=921:1 must drop 921)", v)
		}
		if v, _ := doc.Find(`article[data-talent-id="761"]`).Attr("data-rank"); v != "0" {
			t.Errorf("761 data-rank = %q, want 0", v)
		}
		if doc.Find("[data-planner-notice]").Length() != 1 || !strings.Contains(body, buildNoticeText) {
			t.Errorf("missing planner notice for prereq-illegal ?b=921:1")
		}
	})

	t.Run("legal 761 plus 921 both kept", func(t *testing.T) {
		rec := doSlug(t, "/talents/druid?b=761:1,921:1", q)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		doc := semtest.ParseHTML(t, body)
		for _, id := range []string{"761", "921"} {
			if v, _ := doc.Find(`article[data-talent-id="`+id+`"]`).Attr("data-rank"); v != "1" {
				t.Errorf("%s data-rank = %q, want 1", id, v)
			}
		}
		if strings.Contains(body, buildNoticeText) {
			t.Errorf("legal build rendered invalid-build notice")
		}
		arrow := doc.Find(`.talent-arrow[data-from="761"][data-to="921"]`)
		if v, _ := arrow.Attr("data-req-rank"); v != "1" {
			t.Errorf("761->921 data-req-rank = %q, want 1 point", v)
		}
		if v, _ := arrow.Attr("data-met"); v != "1" {
			t.Errorf("761->921 SSR data-met = %q, want 1 when prereq 761 has 1 point", v)
		}
		// Also verify SSR data-met is 0 when only prereq-illegal link omits prereq? (covered by fresh below).
	})
}

func TestMageFreshSSRArrowMetStates(t *testing.T) {
	q := newTestStub()
	q.tabs = []TabRecord{
		{ID: "81", Name: "Arcane", ClassName: "Mage", ClassMask: 128, OrderIndex: 0, TalentCount: 4},
		{ID: "41", Name: "Fire", ClassName: "Mage", ClassMask: 128, OrderIndex: 1, TalentCount: 2},
		{ID: "61", Name: "Frost", ClassName: "Mage", ClassMask: 128, OrderIndex: 2, TalentCount: 2},
	}
	q.talents = map[string][]TalentRecord{
		"81": {
			plannerTalentRecord("85", "81", 2, 2, 1),
			plannerTalentRecord("77", "81", 4, 2, 5, PrereqRef{TalentID: "85", Rank: 0}),
			plannerTalentRecord("86", "81", 4, 1, 1),
			plannerTalentRecord("421", "81", 5, 1, 3, PrereqRef{TalentID: "86", Rank: 0}),
		},
		"41": {
			plannerTalentRecord("29", "41", 2, 2, 1),
			plannerTalentRecord("32", "41", 4, 2, 1, PrereqRef{TalentID: "29", Rank: 0}),
		},
		"61": {
			plannerTalentRecord("72", "61", 4, 1, 1),
			plannerTalentRecord("71", "61", 6, 1, 1, PrereqRef{TalentID: "72", Rank: 0}),
		},
	}
	rec := doSlug(t, "/talents/mage", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /talents/mage status = %d, want 200", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	if got := doc.Find(`.talent-arrow[data-met="1"]`).Length(); got != 0 {
		t.Errorf("fresh /talents/mage arrows with data-met=1: got %d, want 0", got)
	}
	for _, pair := range [][2]string{{"85", "77"}, {"86", "421"}, {"29", "32"}, {"72", "71"}} {
		sel := `.talent-arrow[data-from="` + pair[0] + `"][data-to="` + pair[1] + `"]`
		a := doc.Find(sel)
		if a.Length() != 1 {
			t.Errorf("arrow %s->%s count = %d, want 1", pair[0], pair[1], a.Length())
			continue
		}
		if v, _ := a.Attr("data-met"); v != "0" {
			t.Errorf("arrow %s->%s data-met = %q, want 0 at 0 spent points", pair[0], pair[1], v)
		}
		req, _ := a.Attr("data-req-rank")
		if req != "1" {
			t.Errorf("arrow %s->%s data-req-rank = %q, want 1 (>=1 point required)", pair[0], pair[1], req)
		}
	}
	doc.Find(`.talent-arrow`).Each(func(_ int, s *goquery.Selection) {
		req, _ := s.Attr("data-req-rank")
		if req == "" || req == "0" {
			t.Errorf("prereq arrow has data-req-rank=%q, want >= 1", req)
		}
	})
}
