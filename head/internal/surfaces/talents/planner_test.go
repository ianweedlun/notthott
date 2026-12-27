package talents

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// plannerTalentRecord builds a hermetic TalentRecord with maxRank spell ranks.
func plannerTalentRecord(id, tab string, tier, col, maxRank int, prereqs ...PrereqRef) TalentRecord {
	rec := TalentRecord{
		ID:          id,
		Name:        "Talent " + id,
		TabID:       tab,
		Tier:        tier,
		ColumnIndex: col,
		PrereqNames: map[string]string{},
		Prereqs:     prereqs,
	}
	for i := 0; i < maxRank; i++ {
		rec.SpellRanks = append(rec.SpellRanks, fmt.Sprintf("%s%02d", id, i))
	}
	return rec
}

// plannerFireTalents mirrors the pinned build's Fire (tab 41) structure:
// tiers 0..6, max ranks summing to 46, prereq 32->29(0) and 36->33(2).
func plannerFireTalents() []TalentRecord {
	return []TalentRecord{
		plannerTalentRecord("26", "41", 0, 1, 5),
		plannerTalentRecord("30", "41", 0, 2, 5),
		plannerTalentRecord("27", "41", 1, 2, 3),
		plannerTalentRecord("28", "41", 1, 1, 2),
		plannerTalentRecord("34", "41", 1, 0, 5),
		plannerTalentRecord("1141", "41", 2, 0, 2),
		plannerTalentRecord("31", "41", 2, 1, 3),
		plannerTalentRecord("29", "41", 2, 2, 1),
		plannerTalentRecord("23", "41", 2, 3, 2),
		plannerTalentRecord("25", "41", 3, 0, 3),
		plannerTalentRecord("24", "41", 3, 1, 2),
		plannerTalentRecord("1639", "41", 3, 3, 3),
		plannerTalentRecord("33", "41", 4, 1, 3),
		plannerTalentRecord("32", "41", 4, 2, 1, PrereqRef{TalentID: "29", Rank: 0}),
		plannerTalentRecord("35", "41", 5, 2, 5),
		plannerTalentRecord("36", "41", 6, 1, 1, PrereqRef{TalentID: "33", Rank: 2}),
	}
}

// plannerFrostTalents mirrors the pinned build's Frost (tab 61) structure,
// max ranks summing to 25.
func plannerFrostTalents() []TalentRecord {
	return []TalentRecord{
		plannerTalentRecord("70", "61", 0, 0, 2),
		plannerTalentRecord("37", "61", 0, 1, 4),
		plannerTalentRecord("1649", "61", 0, 2, 3),
		plannerTalentRecord("73", "61", 1, 0, 5),
		plannerTalentRecord("38", "61", 1, 1, 3),
		plannerTalentRecord("69", "61", 2, 1, 1),
		plannerTalentRecord("63", "61", 2, 3, 3),
		plannerTalentRecord("66", "61", 3, 1, 2),
		plannerTalentRecord("64", "61", 4, 2, 2),
	}
}

func newPlannerStub() *stubQuerier {
	q := newTestStub()
	q.tabs = []TabRecord{
		{ID: "41", Name: "Fire", ClassName: "Mage", ClassMask: 128, OrderIndex: 1, TalentCount: 16},
		{ID: "61", Name: "Frost", ClassName: "Mage", ClassMask: 128, OrderIndex: 2, TalentCount: 9},
		{ID: "81", Name: "Arcane", ClassName: "Mage", ClassMask: 128, OrderIndex: 0, TalentCount: 0},
	}
	q.talents = map[string][]TalentRecord{
		"41": plannerFireTalents(),
		"61": plannerFrostTalents(),
	}
	return q
}

func TestParseBuild(t *testing.T) {
	pairs, err := ParseBuild("26:5,30:2")
	if err != nil {
		t.Fatalf("ParseBuild legal: %v", err)
	}
	if len(pairs) != 2 || pairs[0].TalentID != 26 || pairs[0].Rank != 5 || pairs[1].TalentID != 30 || pairs[1].Rank != 2 {
		t.Fatalf("ParseBuild legal = %+v, want 26:5 and 30:2", pairs)
	}
	for _, raw := range []string{"", "   "} {
		if ps, err := ParseBuild(raw); err != nil || len(ps) != 0 {
			t.Errorf("ParseBuild(%q) = %v, %v; want empty nil error", raw, ps, err)
		}
	}
	bad := []string{
		"abc", ":", "1:", ":1", "26:3,", "26:3,,30:2", "26:-1", "26:+1",
		"x:1", "1:x", "26:1:2", "99999999999999999999:1", "26:99999999999999999999",
	}
	for _, raw := range bad {
		if _, err := ParseBuild(raw); err == nil {
			t.Errorf("ParseBuild(%q) accepted malformed input", raw)
		}
	}
}

func TestPlannerMaxRankAndTreeCap(t *testing.T) {
	m := newPlannerModel(plannerFireTalents())
	// rank above max rank is ignored.
	if dropped := m.evaluate([]BuildPair{{TalentID: 26, Rank: 6}}); dropped != 1 {
		t.Errorf("over-max rank dropped = %d, want 1", dropped)
	}
	if m.ranks["26"] != 0 {
		t.Errorf("over-max pair applied rank %d, want 0", m.ranks["26"])
	}
	// exact max rank applies and further adds are blocked.
	if dropped := m.evaluate([]BuildPair{{TalentID: 26, Rank: 5}}); dropped != 0 {
		t.Errorf("max rank build dropped = %d, want 0", dropped)
	}
	if m.ranks["26"] != 5 {
		t.Fatalf("26 rank = %d, want 5", m.ranks["26"])
	}
	if m.canAdd(m.byID["26"]) {
		t.Error("canAdd allowed a point above max rank")
	}
	// every Fire talent requested at max rank: tree cap 31 binds, remainder dropped.
	m2 := newPlannerModel(plannerFireTalents())
	var all []BuildPair
	for _, tl := range plannerFireTalents() {
		id, _ := strconv.ParseInt(tl.ID, 10, 64)
		all = append(all, BuildPair{TalentID: id, Rank: len(tl.SpellRanks)})
	}
	dropped := m2.evaluate(all)
	if m2.tabSpent["41"] != plannerTreeCap {
		t.Errorf("tree spent = %d, want %d", m2.tabSpent["41"], plannerTreeCap)
	}
	if m2.total != plannerTreeCap {
		t.Errorf("total = %d, want %d (one tree)", m2.total, plannerTreeCap)
	}
	if dropped == 0 {
		t.Error("over-tree-cap build reported 0 dropped pairs")
	}
	// at the tree cap no further point is addable even if prerequisites allow.
	if m2.canAdd(m2.byID["32"]) || m2.canAdd(m2.byID["36"]) {
		t.Error("canAdd allowed a point past the 31 tree cap")
	}
}

func TestPlannerTierGating(t *testing.T) {
	// Tier 1 locked with <5 points below it.
	m := newPlannerModel(plannerFireTalents())
	if dropped := m.evaluate([]BuildPair{{TalentID: 34, Rank: 5}}); dropped != 1 {
		t.Errorf("locked tier-1 pair dropped = %d, want 1", dropped)
	}
	if m.ranks["34"] != 0 {
		t.Errorf("tier-1 rank = %d, want 0 while locked", m.ranks["34"])
	}
	// 5 points in tier 0 unlocks tier 1.
	if dropped := m.evaluate([]BuildPair{
		{TalentID: 26, Rank: 5}, {TalentID: 34, Rank: 5},
	}); dropped != 0 {
		t.Errorf("tier-1 unlocked build dropped = %d, want 0", dropped)
	}
	if m.ranks["34"] != 5 || m.tabSpent["41"] != 10 {
		t.Errorf("tier-1 ranks = %v spent = %d, want 34:5 spent 10", m.ranks, m.tabSpent["41"])
	}
	// Tier 2 needs 10 points in the rows below it: 9 is not enough.
	m2 := newPlannerModel(plannerFireTalents())
	dropped := m2.evaluate([]BuildPair{
		{TalentID: 26, Rank: 5}, {TalentID: 34, Rank: 4}, {TalentID: 31, Rank: 1},
	})
	if dropped != 1 || m2.ranks["31"] != 0 {
		t.Errorf("tier-2 at 9 below dropped=%d rank=%d, want dropped=1 rank=0", dropped, m2.ranks["31"])
	}
	// A legal link listed out of tier order still resolves via the fixed point.
	m3 := newPlannerModel(plannerFireTalents())
	dropped = m3.evaluate([]BuildPair{
		{TalentID: 31, Rank: 3}, {TalentID: 26, Rank: 5}, {TalentID: 34, Rank: 5},
	})
	if dropped != 0 || m3.ranks["31"] != 3 {
		t.Errorf("out-of-order tier build dropped=%d rank31=%d, want 0/3", dropped, m3.ranks["31"])
	}
}

// fireBuild33One is 30 legal points in Fire with Critical Mass (33) at rank 1:
// tier 6 is unlocked (30 points below it) but 36's prerequisite has DBC
// PrereqRank index 2 (needs 3 points in 33), so 36 is prerequisite-locked.
const fireBuild33One = "26:5,30:5,34:5,27:3,28:2,31:3,1141:2,23:2,29:1,25:1,33:1"

func firePairs33One(t *testing.T) []BuildPair {
	t.Helper()
	ps, err := ParseBuild(fireBuild33One)
	if err != nil {
		t.Fatalf("fixture parse: %v", err)
	}
	return ps
}

func TestPlannerPrereqGatingAndDependents(t *testing.T) {
	m := newPlannerModel(plannerFireTalents())
	if dropped := m.evaluate(firePairs33One(t)); dropped != 0 {
		t.Fatalf("fixture dropped = %d, want 0", dropped)
	}
	if m.total != 30 || m.ranks["33"] != 1 {
		t.Fatalf("fixture total=%d rank33=%d, want 30/1", m.total, m.ranks["33"])
	}
	// Tier 6 is unlocked, but the prerequisite pair {33 rank index 2 -> 3 points} is unmet.
	if !m.tierUnlocked(m.byID["36"]) {
		t.Fatal("36 tier 6 should be unlocked at 30 points below it")
	}
	if m.prereqsMet(m.byID["36"]) {
		t.Fatal("36 prereq should be unmet at 33 rank 1")
	}
	if m.canAdd(m.byID["36"]) {
		t.Fatal("canAdd allowed 36 with prereq 33 at rank 1 (< 3 required points)")
	}
	// Removing a point from 25 (no dependents) and 31 is legal, freeing slots.
	if !m.removePoint("25") {
		t.Fatal("removePoint(25) blocked unexpectedly")
	}
	if !m.removePoint("31") {
		t.Fatal("removePoint(31) blocked unexpectedly")
	}
	if m.total != 28 {
		t.Fatalf("total after removals = %d, want 28", m.total)
	}
	// At 33 rank 2, DBC index 2 still requires 3 points -> prereq unmet.
	if !m.canAdd(m.byID["33"]) {
		t.Fatal("canAdd(33) blocked unexpectedly")
	}
	m.add(m.byID["33"])
	if m.prereqsMet(m.byID["36"]) {
		t.Fatal("36 prereq should still be unmet at 33 rank 2 (needs 3 points)")
	}
	// Raise 33 to rank 3 -> prereq satisfied, total 30.
	if !m.canAdd(m.byID["33"]) {
		t.Fatal("canAdd(33) blocked unexpectedly at rank 2")
	}
	m.add(m.byID["33"])
	if !m.prereqsMet(m.byID["36"]) {
		t.Fatal("36 prereq should be met at 33 rank 3")
	}
	if !m.canAdd(m.byID["36"]) {
		t.Fatal("canAdd(36) should be legal at 30 spent / prereq met")
	}
	m.add(m.byID["36"])
	if m.total != plannerTreeCap || m.ranks["36"] != 1 {
		t.Fatalf("after 36 total=%d rank36=%d, want 31/1", m.total, m.ranks["36"])
	}
	// Stranded-dependent check: removing from 33 would drop it below 36's
	// required 3 points.
	if m.removePoint("33") {
		t.Fatal("removePoint(33) allowed while dependent 36 needs 3 points")
	}
	if m.ranks["33"] != 3 {
		t.Fatalf("rank33 changed to %d after blocked remove", m.ranks["33"])
	}
	// Removing the dependent first, then the prerequisite, works.
	if !m.removePoint("36") {
		t.Fatal("removePoint(36) blocked")
	}
	if !m.removePoint("33") {
		t.Fatal("removePoint(33) blocked after dependent removed")
	}
	if m.ranks["36"] != 0 || m.ranks["33"] != 2 {
		t.Errorf("after removals rank36=%d rank33=%d, want 0/2", m.ranks["36"], m.ranks["33"])
	}
}

func TestPlannerRemoveKeepsTierRowsValid(t *testing.T) {
	// 5 in tier 0 unlocks tier 1; removing one tier-0 point would strand the
	// tier-1 point, so it must be blocked.
	m := newPlannerModel(plannerFireTalents())
	if dropped := m.evaluate([]BuildPair{
		{TalentID: 26, Rank: 5}, {TalentID: 34, Rank: 1},
	}); dropped != 0 {
		t.Fatalf("fixture dropped = %d, want 0", dropped)
	}
	if m.removePoint("26") {
		t.Fatal("removePoint(26) allowed; would strand tier-1 point")
	}
	if !m.removePoint("34") {
		t.Fatal("removePoint(34) blocked")
	}
	if !m.removePoint("26") {
		t.Fatal("removePoint(26) blocked after tier-1 cleared")
	}
}

func TestPlannerTotalCap51(t *testing.T) {
	// Legal 26-point Fire build + legal 25-point Frost build = 51 total.
	fire26 := "26:5,30:5,34:5,27:3,28:2,31:3,29:1,1141:2"
	frost25 := "37:4,1649:3,70:2,38:3,73:5,63:3,69:1,66:2,64:2"
	pairs, err := ParseBuild(fire26 + "," + frost25)
	if err != nil {
		t.Fatalf("fixture parse: %v", err)
	}
	classTalents := append(plannerFireTalents(), plannerFrostTalents()...)
	m := newPlannerModel(classTalents)
	if dropped := m.evaluate(pairs); dropped != 0 {
		t.Fatalf("51-point build dropped = %d, want 0", dropped)
	}
	if m.tabSpent["41"] != 26 || m.tabSpent["61"] != 25 || m.total != plannerTotalCap {
		t.Fatalf("spent 41=%d 61=%d total=%d, want 26/25/51", m.tabSpent["41"], m.tabSpent["61"], m.total)
	}
	// A further Fire point is legal per tree (26 < 31) but blocked by total 51.
	fireNew := m.byID["24"]
	if !m.tierUnlocked(fireNew) {
		t.Fatal("24 tier should be unlocked in the 26-point Fire build")
	}
	if m.canAdd(fireNew) {
		t.Fatal("canAdd allowed a point past the 51 class total cap")
	}
	// Over-total link: Fire maxed (46) + Frost maxed (25) = 71; the validator
	// never exceeds 51 and reports dropped entries.
	m2 := newPlannerModel(classTalents)
	var all []BuildPair
	for _, tl := range append(plannerFireTalents(), plannerFrostTalents()...) {
		id, _ := strconv.ParseInt(tl.ID, 10, 64)
		all = append(all, BuildPair{TalentID: id, Rank: len(tl.SpellRanks)})
	}
	dropped := m2.evaluate(all)
	if dropped == 0 {
		t.Error("71-point build reported 0 dropped entries")
	}
	if m2.total > plannerTotalCap {
		t.Errorf("total = %d, exceeds 51", m2.total)
	}
	if m2.tabSpent["41"] > plannerTreeCap || m2.tabSpent["61"] > plannerTreeCap {
		t.Errorf("tree spend 41=%d 61=%d exceeds 31", m2.tabSpent["41"], m2.tabSpent["61"])
	}
}

func TestPlannerPageAttributesAndScript(t *testing.T) {
	q := newPlannerStub()
	rec := doTree(t, "/talents/41", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /talents/41 status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if got := strings.Count(body, `<script src="/static/talents.js" defer></script>`); got != 1 {
		t.Errorf("talents.js script count = %d, want 1", got)
	}
	doc := semtest.ParseHTML(t, body)
	if doc.Find(`script[src="/static/talents.js"][defer]`).Length() != 1 {
		t.Error("talents.js must be a deferred script tag")
	}
	// Browse page must NOT load the planner script.
	browse := doBrowse(t, q).Body.String()
	if strings.Contains(browse, "talents.js") {
		t.Error("browse page must not load talents.js")
	}

	cells := doc.Find("article.talent-cell")
	if got := cells.Length(); got != 16 {
		t.Fatalf("cell count = %d, want 16", got)
	}
	c26 := doc.Find("article.talent-cell[data-talent-id='26']")
	if v, ok := c26.Attr("data-max-rank"); !ok || v != "5" {
		t.Errorf("26 data-max-rank = %q (present=%v), want 5", v, ok)
	}
	if v, _ := c26.Attr("data-tier"); v != "0" {
		t.Errorf("26 data-tier = %q, want 0", v)
	}
	if v, _ := c26.Attr("data-prereq"); v != "[]" {
		t.Errorf("26 data-prereq = %q, want []", v)
	}
	if v, _ := c26.Attr("data-rank"); v != "0" {
		t.Errorf("26 data-rank = %q, want 0", v)
	}
	if pips := c26.Find(".talent-rank-pips").Text(); pips != "○○○○○" {
		t.Errorf("26 rank pips = %q, want ○○○○○", pips)
	}
	if txt := c26.Find(".talent-rank-text").Text(); txt != "0/5" {
		t.Errorf("26 rank text = %q, want 0/5", txt)
	}
	// T2 max-rank pips are unchanged so the earlier surface contract holds.
	if pips := c26.Find(".talent-pips").Text(); pips != "●●●●●" {
		t.Errorf("26 max-rank pips = %q, want ●●●●●", pips)
	}
	c36 := doc.Find("article.talent-cell[data-talent-id='36']")
	if v, _ := c36.Attr("data-prereq"); v != `[{"id":33,"rank":2}]` {
		t.Errorf("36 data-prereq = %q, want [{\"id\":33,\"rank\":2}]", v)
	}
	if v, _ := c36.Attr("data-tier"); v != "6" {
		t.Errorf("36 data-tier = %q, want 6", v)
	}
	if v, _ := c36.Attr("data-max-rank"); v != "1" {
		t.Errorf("36 data-max-rank = %q, want 1", v)
	}
	// Keyboard affordance: a hidden-until-JS native button per cell.
	btn := c26.Find("button[data-talent-add]")
	if btn.Length() != 1 {
		t.Fatalf("cell 26 add button count = %d, want 1", btn.Length())
	}
	if _, hasHidden := btn.Attr("hidden"); !hasHidden {
		t.Error("cell add button must be hidden in SSR (JS unhides it)")
	}
	if lbl, _ := btn.Attr("aria-label"); !strings.Contains(lbl, "Add a point to") || !strings.Contains(lbl, "[Talent 26]") {
		t.Errorf("add button aria-label = %q", lbl)
	}
	// Planner panel: heading, counters, buttons, disclosure.
	panel := doc.Find("#talent-planner")
	if panel.Length() != 1 {
		t.Fatalf("planner panel count = %d, want 1", panel.Length())
	}
	if h := strings.TrimSpace(panel.Find("h2").Text()); h != "Talent planner" {
		t.Errorf("planner heading = %q, want Talent planner", h)
	}
	if v := strings.TrimSpace(panel.Find("[data-tree-spent]").Text()); v != "0" {
		t.Errorf("initial tree counter = %q, want 0", v)
	}
	if v := strings.TrimSpace(panel.Find("[data-total-spent]").Text()); v != "0" {
		t.Errorf("initial total counter = %q, want 0", v)
	}
	if got := strings.Count(body, plannerDisclosureText); got != 1 {
		t.Errorf("disclosure text count = %d, want 1", got)
	}
	if panel.Find("[data-planner-disclosure]").Length() != 1 {
		t.Error("planner disclosure element missing")
	}
	if panel.Find("[data-planner-notice]").Length() != 0 {
		t.Error("empty build unexpectedly rendered an invalid-build notice")
	}
	for _, sel := range []string{"[data-planner-copy]", "[data-planner-reset]"} {
		b := panel.Find("button" + sel)
		if b.Length() != 1 {
			t.Fatalf("%s button count = %d, want 1", sel, b.Length())
		}
		if _, hasHidden := b.Attr("hidden"); !hasHidden {
			t.Errorf("%s button must be hidden in SSR (JS unhides it)", sel)
		}
	}
}

func TestTreePlannerPanelOnEmptyTab(t *testing.T) {
	q := newPlannerStub()
	rec := doTree(t, "/talents/81", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /talents/81 status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, plannerDisclosureText) {
		t.Error("empty tree page missing planner disclosure")
	}
	if !strings.Contains(body, `<script src="/static/talents.js" defer></script>`) {
		t.Error("empty tree page missing talents.js script tag")
	}
	if strings.Contains(body, "article") && strings.Contains(body, "talent-cell") {
		t.Error("empty tree page rendered talent cells")
	}
}

func TestServerBuildValidation(t *testing.T) {
	q := newPlannerStub()

	t.Run("legal build renders pips and counters", func(t *testing.T) {
		rec := doTree(t, "/talents/41?b=26:3,30:2", q)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		doc := semtest.ParseHTML(t, body)
		c26 := doc.Find("article.talent-cell[data-talent-id='26']")
		if v, _ := c26.Attr("data-rank"); v != "3" {
			t.Errorf("26 data-rank = %q, want 3", v)
		}
		if pips := c26.Find(".talent-rank-pips").Text(); pips != "●●●○○" {
			t.Errorf("26 rank pips = %q, want ●●●○○", pips)
		}
		if txt := c26.Find(".talent-rank-text").Text(); txt != "3/5" {
			t.Errorf("26 rank text = %q, want 3/5", txt)
		}
		c30 := doc.Find("article.talent-cell[data-talent-id='30']")
		if v, _ := c30.Attr("data-rank"); v != "2" {
			t.Errorf("30 data-rank = %q, want 2", v)
		}
		if v := strings.TrimSpace(doc.Find("[data-tree-spent]").Text()); v != "5" {
			t.Errorf("tree counter = %q, want 5", v)
		}
		if v := strings.TrimSpace(doc.Find("[data-total-spent]").Text()); v != "5" {
			t.Errorf("total counter = %q, want 5", v)
		}
		if strings.Contains(body, buildNoticeText) {
			t.Error("legal build rendered the invalid-build notice")
		}
	})

	t.Run("unknown id ignored with legal remainder and notice", func(t *testing.T) {
		rec := doTree(t, "/talents/41?b=99999:5,26:3", q)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		doc := semtest.ParseHTML(t, body)
		if v, _ := doc.Find("article.talent-cell[data-talent-id='26']").Attr("data-rank"); v != "3" {
			t.Errorf("legal remainder 26 data-rank = %q, want 3", v)
		}
		if !strings.Contains(body, buildNoticeText) {
			t.Error("unknown id build missing honest notice")
		}
		if v := strings.TrimSpace(doc.Find("[data-tree-spent]").Text()); v != "3" {
			t.Errorf("tree counter = %q, want 3", v)
		}
	})

	t.Run("rank above max ignored with notice", func(t *testing.T) {
		rec := doTree(t, "/talents/41?b=26:99", q)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		doc := semtest.ParseHTML(t, body)
		if v, _ := doc.Find("article.talent-cell[data-talent-id='26']").Attr("data-rank"); v != "0" {
			t.Errorf("26 data-rank = %q, want 0", v)
		}
		if !strings.Contains(body, buildNoticeText) {
			t.Error("rank>max build missing honest notice")
		}
	})

	t.Run("locked tier ignored with notice", func(t *testing.T) {
		rec := doTree(t, "/talents/41?b=34:5", q)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		doc := semtest.ParseHTML(t, body)
		if v, _ := doc.Find("article.talent-cell[data-talent-id='34']").Attr("data-rank"); v != "0" {
			t.Errorf("34 data-rank = %q, want 0", v)
		}
		if !strings.Contains(body, buildNoticeText) {
			t.Error("locked-tier build missing honest notice")
		}
	})

	t.Run("prereq-locked talent ignored until prereq met", func(t *testing.T) {
		// 36 alone: tier and prereq both unmet.
		rec := doTree(t, "/talents/41?b=36:1", q)
		body := rec.Body.String()
		doc := semtest.ParseHTML(t, body)
		if v, _ := doc.Find("article.talent-cell[data-talent-id='36']").Attr("data-rank"); v != "0" {
			t.Errorf("36 alone data-rank = %q, want 0", v)
		}
		if !strings.Contains(body, buildNoticeText) {
			t.Error("prereq-locked build missing notice")
		}
		// 33 at rank 1 with tier 6 unlocked: still prereq-locked.
		rec = doTree(t, "/talents/41?b="+fireBuild33One+",36:1", q)
		body = rec.Body.String()
		doc = semtest.ParseHTML(t, body)
		if v, _ := doc.Find("article.talent-cell[data-talent-id='36']").Attr("data-rank"); v != "0" {
			t.Errorf("36 at 33 rank 1 data-rank = %q, want 0", v)
		}
		if !strings.Contains(body, buildNoticeText) {
			t.Error("prereq-locked (tier open) build missing notice")
		}
		// 33 at rank 2 is still one point short of the 3 required by DBC index 2.
		rec = doTree(t, "/talents/41?b=26:5,30:5,34:5,27:3,28:2,31:2,1141:2,23:2,29:1,33:2,36:1", q)
		body = rec.Body.String()
		doc = semtest.ParseHTML(t, body)
		if v, _ := doc.Find("article.talent-cell[data-talent-id='36']").Attr("data-rank"); v != "0" {
			t.Errorf("36 at 33 rank 2 data-rank = %q, want 0", v)
		}
		if !strings.Contains(body, buildNoticeText) {
			t.Error("prereq rank 2 of 3 build missing notice")
		}
		// 33 at rank 3: legal 31-point build includes 36.
		legal := "26:5,30:5,34:5,27:3,28:2,31:2,1141:2,23:2,29:1,33:3,36:1"
		rec = doTree(t, "/talents/41?b="+legal, q)
		body = rec.Body.String()
		doc = semtest.ParseHTML(t, body)
		if v, _ := doc.Find("article.talent-cell[data-talent-id='36']").Attr("data-rank"); v != "1" {
			t.Errorf("36 in legal prereq build data-rank = %q, want 1", v)
		}
		if strings.Contains(body, buildNoticeText) {
			t.Error("legal prereq build rendered invalid-build notice")
		}
		if v := strings.TrimSpace(doc.Find("[data-tree-spent]").Text()); v != "31" {
			t.Errorf("legal prereq build tree counter = %q, want 31", v)
		}
	})

	t.Run("over tree cap truncates with notice", func(t *testing.T) {
		var parts []string
		for _, tl := range plannerFireTalents() {
			parts = append(parts, fmt.Sprintf("%s:%d", tl.ID, len(tl.SpellRanks)))
		}
		rec := doTree(t, "/talents/41?b="+strings.Join(parts, ","), q)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		doc := semtest.ParseHTML(t, body)
		if v := strings.TrimSpace(doc.Find("[data-tree-spent]").Text()); v != "31" {
			t.Errorf("over-cap tree counter = %q, want 31", v)
		}
		if !strings.Contains(body, buildNoticeText) {
			t.Error("over-tree-cap build missing notice")
		}
	})

	t.Run("sibling tree build counts toward 51 total", func(t *testing.T) {
		build := "26:5,30:5,34:5,27:3,28:2,31:3,29:1,1141:2,37:4,1649:3,70:2,38:3,73:5,63:3,69:1,66:2,64:2"
		rec := doTree(t, "/talents/41?b="+build, q)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		doc := semtest.ParseHTML(t, body)
		if v := strings.TrimSpace(doc.Find("[data-tree-spent]").Text()); v != "26" {
			t.Errorf("tree counter = %q, want 26", v)
		}
		if v := strings.TrimSpace(doc.Find("[data-total-spent]").Text()); v != "51" {
			t.Errorf("total counter = %q, want 51", v)
		}
		if strings.Contains(body, buildNoticeText) {
			t.Error("legal 51-point build rendered notice")
		}
		panel := doc.Find("#talent-planner")
		if ob, _ := panel.Attr("data-other-build"); ob != "37:4,38:3,63:3,64:2,66:2,69:1,70:2,73:5,1649:3" {
			t.Errorf("data-other-build = %q", ob)
		}
		other := panel.Find("[data-planner-other]")
		if other.Length() != 1 || !strings.Contains(other.Text(), "Frost") || !strings.Contains(other.Text(), "25") {
			t.Errorf("other-build line = %q, want Frost 25", other.Text())
		}
		link := other.Find("a[data-other-tab='61']")
		if link.Length() != 1 {
			t.Fatal("sibling tree link missing")
		}
		if href, _ := link.Attr("href"); !strings.HasPrefix(href, "/talents/61?b=") {
			t.Errorf("sibling href = %q, want /talents/61?b=...", href)
		}
	})

	t.Run("over total cap truncates and warns", func(t *testing.T) {
		var parts []string
		for _, tl := range append(plannerFireTalents(), plannerFrostTalents()...) {
			parts = append(parts, fmt.Sprintf("%s:%d", tl.ID, len(tl.SpellRanks)))
		}
		rec := doTree(t, "/talents/41?b="+strings.Join(parts, ","), q)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		doc := semtest.ParseHTML(t, body)
		total, _ := strconv.Atoi(strings.TrimSpace(doc.Find("[data-total-spent]").Text()))
		if total > plannerTotalCap || total == 0 {
			t.Errorf("total counter = %d, want 1..51", total)
		}
		if !strings.Contains(body, buildNoticeText) {
			t.Error("over-total build missing notice")
		}
	})

	t.Run("duplicate and zero-rank pairs ignored with notice", func(t *testing.T) {
		for _, target := range []string{"/talents/41?b=26:3,26:2", "/talents/41?b=26:0"} {
			rec := doTree(t, target, q)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s status = %d, want 200", target, rec.Code)
			}
			body := rec.Body.String()
			if !strings.Contains(body, buildNoticeText) {
				t.Errorf("%s missing notice", target)
			}
		}
		rec := doTree(t, "/talents/41?b=26:3,26:2", q)
		doc := semtest.ParseHTML(t, rec.Body.String())
		if v, _ := doc.Find("article.talent-cell[data-talent-id='26']").Attr("data-rank"); v != "3" {
			t.Errorf("duplicate pair first-wins rank = %q, want 3", v)
		}
	})

	t.Run("malformed build link is a 400, empty is ignored", func(t *testing.T) {
		for _, raw := range []string{"abc", ":", "1:", ":1", "26:3,", "99999999999999999999:1"} {
			rec := doTree(t, "/talents/41?b="+raw, q)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("?b=%s status = %d, want 400", raw, rec.Code)
			}
			if !strings.Contains(rec.Body.String(), "Invalid build link.") {
				t.Errorf("?b=%s body = %q, want Invalid build link.", raw, rec.Body.String())
			}
		}
		rec := doTree(t, "/talents/41?b=", q)
		if rec.Code != http.StatusOK {
			t.Errorf("?b= status = %d, want 200", rec.Code)
		}
		if strings.Contains(rec.Body.String(), buildNoticeText) {
			t.Error("?b= empty rendered a notice")
		}
	})
}
