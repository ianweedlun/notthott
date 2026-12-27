package talents

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

type depthStubQuerier struct {
	*stubQuerier
	trainable     map[string][]TrainableRankRecord
	trainableProv map[string]TrainableRanksProvenance
}

func (d *depthStubQuerier) ClassTrainableRanks(_ context.Context, className string) ([]TrainableRankRecord, TrainableRanksProvenance, error) {
	return d.trainable[className], d.trainableProv[className], nil
}

func depthDruidStub() *depthStubQuerier {
	q := newTestStub()
	q.tabs = []TabRecord{
		{ID: "283", Name: "Balance", ClassName: "Druid", ClassMask: 1024, OrderIndex: 0, TalentCount: 4},
		{ID: "284", Name: "Feral", ClassName: "Druid", ClassMask: 1024, OrderIndex: 1, TalentCount: 0},
		{ID: "285", Name: "Restoration", ClassName: "Druid", ClassMask: 1024, OrderIndex: 2, TalentCount: 0},
	}
	t761 := plannerTalentRecord("761", "283", 0, 0, 1)
	t761.Name = "Nature's Grasp"
	t761.SpellID = "16689"
	t762 := plannerTalentRecord("762", "283", 0, 1, 5)
	t762.Name = "Starlight Wrath"
	t762.SpellID = "16814"
	t921 := plannerTalentRecord("921", "283", 0, 2, 4, PrereqRef{TalentID: "761", Rank: 0})
	t921.Name = "Overgrowth"
	t921.SpellID = "16820"
	t921.PrereqNames = map[string]string{"761": "Nature's Grasp"}
	t763 := plannerTalentRecord("763", "283", 1, 0, 5)
	t763.Name = "Moon and Stars"
	t763.SpellID = "16821"
	q.talents = map[string][]TalentRecord{
		"283": {t761, t762, t921, t763},
		"284": nil,
		"285": nil,
	}
	return &depthStubQuerier{
		stubQuerier: q,
		trainable:   map[string][]TrainableRankRecord{},
		trainableProv: map[string]TrainableRanksProvenance{
			"Druid": {TrainerSubname: "Druid Trainer"},
		},
	}
}

func TestTalentOrderSimulationAndPrefixLegality(t *testing.T) {
	q := depthDruidStub()
	recs := q.talents["283"]

	// Valid multi-tier + prereq + multi-rank build: 761:1, 762:4, 921:2, 763:1 (8 points).
	pairs, err := ParseBuild("761:1,762:4,921:2,763:1")
	if err != nil {
		t.Fatalf("ParseBuild: %v", err)
	}
	model := newPlannerModel(recs)
	if dropped := model.evaluate(pairs); dropped != 0 {
		t.Fatalf("evaluate dropped = %d, want 0", dropped)
	}
	steps := buildTalentOrder(q.tabs, recs, model.ranks)
	if len(steps) != 8 {
		t.Fatalf("talent order len = %d, want 8", len(steps))
	}

	// Verify every 1..N prefix state passes planner legality (canAdd + stateValid)
	// and level follows 10 + (i - 1).
	sim := newPlannerModel(recs)
	seen761At := -1
	seen921FirstAt := -1
	seen763At := -1
	prevRankByTalent := map[string]int{}
	for i, s := range steps {
		wantIdx := i + 1
		if s.PointIndex != wantIdx {
			t.Errorf("step %d PointIndex = %d, want %d", i, s.PointIndex, wantIdx)
		}
		wantLvl := 10 + i
		if s.Level != wantLvl {
			t.Errorf("step %d Level = %d, want %d", i, s.Level, wantLvl)
		}
		pt, ok := sim.byID[s.TalentID]
		if !ok {
			t.Fatalf("step %d unknown talent %s", i, s.TalentID)
		}
		if !sim.canAdd(pt) {
			t.Fatalf("step %d (talent %s) failed canAdd on prefix state", i, s.TalentID)
		}
		sim.add(pt)
		if !sim.stateValid() {
			t.Fatalf("prefix 1..%d failed stateValid()", wantIdx)
		}
		if s.Rank != prevRankByTalent[s.TalentID]+1 {
			t.Errorf("step %d talent %s rank = %d, want %d", i, s.TalentID, s.Rank, prevRankByTalent[s.TalentID]+1)
		}
		prevRankByTalent[s.TalentID] = s.Rank
		if s.TalentID == "761" && seen761At < 0 {
			seen761At = i
		}
		if s.TalentID == "921" && seen921FirstAt < 0 {
			seen921FirstAt = i
		}
		if s.TalentID == "763" && seen763At < 0 {
			seen763At = i
		}
	}
	if seen761At < 0 || seen921FirstAt < 0 || seen761At >= seen921FirstAt {
		t.Errorf("prereq ordering violated: 761 at %d, 921 at %d", seen761At, seen921FirstAt)
	}
	if seen763At < 5 {
		t.Errorf("tier-1 talent 763 taken at step index %d (after %d tier-0 pts), want >= 5", seen763At, seen763At)
	}

	// Empty build produces 0 steps.
	if empty := buildTalentOrder(q.tabs, recs, map[string]int{}); len(empty) != 0 {
		t.Errorf("empty build steps = %d, want 0", len(empty))
	}

	// Prereq-illegal build (?b=921:1 without 761) must yield 0 steps after #401 validation.
	badPairs, _ := ParseBuild("921:1")
	badModel := newPlannerModel(recs)
	if dropped := badModel.evaluate(badPairs); dropped != 1 {
		t.Fatalf("illegal 921:1 dropped = %d, want 1", dropped)
	}
	if badSteps := buildTalentOrder(q.tabs, recs, badModel.ranks); len(badSteps) != 0 {
		t.Errorf("illegal build steps = %d, want 0", len(badSteps))
	}
}

func TestBuildTrainableRankVMsSortOrder(t *testing.T) {
	in := []TrainableRankRecord{
		{SpellID: "100", SpellName: "Frostbolt", Level: 56, RankText: "Rank 10"},
		{SpellID: "200", SpellName: "Arcane Intellect", Level: 56, RankText: "Rank 5"},
		{SpellID: "300", SpellName: "Fireball", Level: 60, RankText: "Rank 11"},
		{SpellID: "400", SpellName: "Blink", Level: 0, RankText: ""},
	}
	got := buildTrainableRankVMs(in)
	if len(got) != 4 {
		t.Fatalf("len = %d, want 4", len(got))
	}
	wantIDs := []string{"300", "200", "100", "400"}
	for i, wid := range wantIDs {
		if got[i].SpellID != wid {
			t.Errorf("pos %d spell_id = %s, want %s (full=%+v)", i, got[i].SpellID, wid, got)
		}
		if got[i].Href != "/spells/"+wid {
			t.Errorf("pos %d href = %q, want /spells/%s", i, got[i].Href, wid)
		}
	}
}

func TestTalentDepthSSRPanelsAndEmptyStates(t *testing.T) {
	t.Run("druid seeded build renders talent order and honest trainable empty state", func(t *testing.T) {
		q := depthDruidStub()
		rec := doSlug(t, "/talents/druid?b=761:1,762:4,921:2,763:1", q)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		doc := semtest.ParseHTML(t, body)

		orderPanel := doc.Find(`[data-talent-order="v1"]`)
		if orderPanel.Length() != 1 {
			t.Fatalf("data-talent-order panel count = %d, want 1", orderPanel.Length())
		}
		items := orderPanel.Find(`ol[data-talent-order-list] li[data-order-step]`)
		if items.Length() != 8 {
			t.Fatalf("talent order row count = %d, want 8", items.Length())
		}
		prevLvl := 0
		items.Each(func(i int, s *goquery.Selection) {
			stepStr, _ := s.Attr("data-order-step")
			lvlStr, _ := s.Attr("data-order-level")
			if stepStr != strconv.Itoa(i+1) {
				t.Errorf("row %d data-order-step = %q, want %d", i, stepStr, i+1)
			}
			lvl, err := strconv.Atoi(lvlStr)
			if err != nil || lvl != 10+i || lvl < prevLvl {
				t.Errorf("row %d data-order-level = %q, want %d", i, lvlStr, 10+i)
			}
			prevLvl = lvl
			a := s.Find("a[href^='/spells/']")
			if a.Length() != 1 {
				t.Errorf("row %d missing /spells/ link", i)
			} else if txt := strings.TrimSpace(a.Text()); !strings.HasPrefix(txt, "[") || !strings.HasSuffix(txt, "]") {
				t.Errorf("row %d link text %q not bracketed [Name]", i, txt)
			}
		})

		ranksPanel := doc.Find(`[data-trainable-ranks="v1"]`)
		if ranksPanel.Length() != 1 {
			t.Fatalf("data-trainable-ranks panel count = %d, want 1", ranksPanel.Length())
		}
		if ranksPanel.Find(`[data-trainable-ranks-empty]`).Length() != 1 {
			t.Error("expected honest empty state for Druid trainable ranks")
		}
		if ranksPanel.Find(`li[data-trainable-spell-id]`).Length() != 0 {
			t.Error("unexpected trainable rank rows for Druid")
		}
	})

	t.Run("empty build renders honest empty state and 0 order rows", func(t *testing.T) {
		q := depthDruidStub()
		rec := doSlug(t, "/talents/druid", q)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		doc := semtest.ParseHTML(t, rec.Body.String())
		orderPanel := doc.Find(`[data-talent-order="v1"]`)
		if orderPanel.Length() != 1 {
			t.Fatalf("data-talent-order panel count = %d, want 1", orderPanel.Length())
		}
		if got := strings.TrimSpace(orderPanel.Find(`[data-talent-order-empty]`).Text()); got != "No points allocated yet — choose talents above to generate a talent order." {
			t.Errorf("empty text = %q", got)
		}
		if orderPanel.Find(`li[data-order-step]`).Length() != 0 {
			t.Error("empty build rendered talent order rows")
		}
	})

	t.Run("prereq-illegal ?b=921:1 still rejected and produces 0 order rows", func(t *testing.T) {
		q := depthDruidStub()
		rec := doSlug(t, "/talents/druid?b=921:1", q)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		doc := semtest.ParseHTML(t, rec.Body.String())
		if doc.Find(`[data-planner-notice]`).Length() != 1 {
			t.Error("missing planner notice for illegal ?b=921:1")
		}
		if doc.Find(`[data-talent-order="v1"] li[data-order-step]`).Length() != 0 {
			t.Error("prereq-illegal build emitted talent order rows")
		}
	})

	t.Run("mage renders highest trainable ranks sorted with bracket links and clean copy", func(t *testing.T) {
		q := &depthStubQuerier{
			stubQuerier: newPlannerStub(),
			trainable: map[string][]TrainableRankRecord{
				"Mage": {
					{SpellID: "10157", SpellName: "Arcane Intellect", Level: 56, RankText: "Rank 5", Layer: "world:eglink", Source: "world:eglink trainers.json", TargetBuild: "1.60.1.71542"},
					{SpellID: "25306", SpellName: "Fireball", Level: 60, RankText: "Rank 12", Layer: "world:eglink", Source: "world:eglink trainers.json", TargetBuild: "1.60.1.71542"},
					{SpellID: "10181", SpellName: "Frostbolt", Level: 56, RankText: "Rank 10", Layer: "world:eglink", Source: "world:eglink trainers.json", TargetBuild: "1.60.1.71542"},
				},
			},
			trainableProv: map[string]TrainableRanksProvenance{
				"Mage": {TrainerSubname: "Mage Trainer", Layer: "world:eglink", Source: "world:eglink trainers.json", TargetBuild: "1.60.1.71542"},
			},
		}
		rec := doSlug(t, "/talents/mage?b=26:3,37:4", q)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		doc := semtest.ParseHTML(t, body)

		if got := doc.Find(`[data-talent-order="v1"] li[data-order-step]`).Length(); got != 7 {
			t.Errorf("mage talent order rows = %d, want 7", got)
		}
		ranksPanel := doc.Find(`[data-trainable-ranks="v1"]`)
		rows := ranksPanel.Find(`ul[data-trainable-ranks-list] li[data-trainable-spell-id]`)
		if rows.Length() != 3 {
			t.Fatalf("mage trainable ranks rows = %d, want 3", rows.Length())
		}
		// Highest level DESC then spell name ASC: Fireball (60), Arcane Intellect (56), Frostbolt (56).
		wantOrder := []string{"25306", "10157", "10181"}
		rows.Each(func(i int, s *goquery.Selection) {
			sid, _ := s.Attr("data-trainable-spell-id")
			if sid != wantOrder[i] {
				t.Errorf("row %d spell_id = %q, want %q", i, sid, wantOrder[i])
			}
			a := s.Find("a[href='/spells/" + sid + "']")
			if a.Length() != 1 {
				t.Errorf("row %d missing /spells/%s link", i, sid)
			} else if txt := strings.TrimSpace(a.Text()); !strings.HasPrefix(txt, "[") || !strings.HasSuffix(txt, "]") {
				t.Errorf("row %d link text %q not bracketed", i, txt)
			}
		})

		// Provenance drawers stay closed; no provenance-brag copy outside <details>;
		// no text-[11px] or badge-xs inside our new panel.
		depthHTML, _ := doc.Find(`[data-talent-depth="v1"]`).Html()
		for _, forbidden := range []string{"text-[11px]", "badge-xs"} {
			if strings.Contains(depthHTML, forbidden) {
				t.Errorf("new panel HTML contains forbidden class %q", forbidden)
			}
		}
		depthClone := doc.Find(`[data-talent-depth="v1"]`).Clone()
		depthClone.Find("details").Remove()
		visibleText := strings.ToLower(depthClone.Text())
		for _, brag := range []string{"statement model", "held layer", "v_field_provenance", "winning statement", "provenance-first", "tweaks-forever"} {
			if strings.Contains(visibleText, brag) {
				t.Errorf("visible panel text outside <details> contains forbidden brag copy %q", brag)
			}
		}
		doc.Find(`[data-talent-depth="v1"] details.prov-drawer`).Each(func(i int, s *goquery.Selection) {
			if _, open := s.Attr("open"); open {
				t.Errorf("prov-drawer %d is unexpectedly open", i)
			}
		})
	})
}
