package dungeons

import (
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func deadminesStubRec() *oracle2.DungeonRecord {
	return &oracle2.DungeonRecord{
		ID:           36,
		Name:         "Deadmines",
		InstanceType: "dungeon",
		Entrance:     &oracle2.DungeonEntrance{UIMap: 1436, X: 0.382, Y: 0.775},
		Encounters: []oracle2.DungeonEncounter{
			{ID: 2741, Name: "Rhahk'Zor"},
			{ID: 2742, Name: "Sneed", Match: "derived_name_match", BossNPC: &oracle2.DungeonBossNPC{ID: 643, Name: "Sneed"}},
			{ID: 3676, Name: "Miner Johnson", Match: "derived_name_match", BossNPC: &oracle2.DungeonBossNPC{ID: 3586, Name: "Miner Johnson"}},
			{ID: 2743, Name: "Gilnid", Match: "derived_name_match", BossNPC: &oracle2.DungeonBossNPC{ID: 1763, Name: "Gilnid"}},
			{ID: 2744, Name: "Captain Greenskin", Match: "derived_name_match", BossNPC: &oracle2.DungeonBossNPC{ID: 647, Name: "Captain Greenskin"}},
			{ID: 2745, Name: "Mr. Smite", Match: "derived_name_match", BossNPC: &oracle2.DungeonBossNPC{ID: 646, Name: "Mr. Smite"}},
			{ID: 2746, Name: "Cookie", Match: "derived_name_match", BossNPC: &oracle2.DungeonBossNPC{ID: 645, Name: "Cookie"}},
			{ID: 2747, Name: "Edwin VanCleef", Match: "derived_name_match", BossNPC: &oracle2.DungeonBossNPC{ID: 639, Name: "Edwin VanCleef"}},
		},
		Fields: []oracle2.FieldRow{
			{Kind: "dungeon", EntityID: "36", Property: "encounters", ValueJSON: "[]", Rank: "normal", Layer: "client", Source: "client:DungeonEncounter", TargetBuild: "1.60.1.71619", StatementCount: 1},
			{Kind: "dungeon", EntityID: "36", Property: "entrance", ValueJSON: `{"x":0.382,"y":0.775,"ui_map":1436}`, Rank: "normal", Layer: "annot:cjber", Source: "cjber/tweaks-forever", TargetBuild: "1.60.1.71542", StatementCount: 1},
		},
	}
}

func sectionText(t *testing.T, body, headingID string) string {
	t.Helper()
	doc := semtest.ParseHTML(t, body)
	sec := doc.Find(`section[aria-labelledby="` + headingID + `"]`)
	if sec.Length() != 1 {
		t.Fatalf("section %s count = %d, want 1", headingID, sec.Length())
	}
	return strings.Join(strings.Fields(sec.Text()), " ")
}

func TestDetailBossLinksAndDerivedNameMatch(t *testing.T) {
	q := &stubQuerier{
		meta:      oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 713466},
		rec:       deadminesStubRec(),
		uimapZones: map[int64]uimapZoneStub{1436: {id: 40, name: "Westfall"}},
	}
	rec := newDetailReq(t, "/dungeons/36", q)
	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, "Sneed Sneed") {
		t.Error("page still renders plain duplicated 'Sneed Sneed'")
	}
	encSection := sectionText(t, body, "encounters-heading")
	if !strings.Contains(encSection, "derived_name_match") {
		t.Error("encounters section missing derived_name_match provenance")
	}
	doc := semtest.ParseHTML(t, body)
	enc := doc.Find(`section[aria-labelledby="encounters-heading"]`)
	wantLinks := map[string]string{
		"/npcs/643":  "[Sneed]",
		"/npcs/3586": "[Miner Johnson]",
		"/npcs/1763": "[Gilnid]",
		"/npcs/647":  "[Captain Greenskin]",
		"/npcs/646":  "[Mr. Smite]",
		"/npcs/645":  "[Cookie]",
		"/npcs/639":  "[Edwin VanCleef]",
	}
	totalNPCLinks := 0
	for href, text := range wantLinks {
		a := enc.Find(`a[href="` + href + `"]`)
		if a.Length() != 1 || a.Text() != text {
			t.Errorf("boss link %s: count=%d text=%q, want 1 %q", href, a.Length(), a.Text(), text)
		}
	}
	totalNPCLinks = enc.Find(`a[href^="/npcs/"]`).Length()
	if totalNPCLinks != 7 {
		t.Errorf("encounters /npcs/ link count = %d, want 7", totalNPCLinks)
	}
	// Unmatched Rhahk'Zor: never wrapped in an /npcs/ link, plain name + note present.
	if strings.Contains(enc.Find(`a[href^="/npcs/"]`).Text(), "Rhahk") {
		t.Error("Rhahk'Zor must not have a fake NPC link")
	}
	if !strings.Contains(encSection, "Rhahk'Zor") || !strings.Contains(encSection, "no exact-name NPC match") {
		t.Errorf("unmatched Rhahk'Zor plain name + no-match note missing: %s", encSection)
	}
	if got := semtest.MeasureHTML(body).Reading; got > 800 {
		t.Errorf("reading words = %d, want <= 800", got)
	}
}

func TestDetailGettingThereDerivedCopy(t *testing.T) {
	q := &stubQuerier{
		meta:      oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 713466},
		rec:       deadminesStubRec(),
		uimapZones: map[int64]uimapZoneStub{1436: {id: 40, name: "Westfall"}},
	}
	body := newDetailReq(t, "/dungeons/36", q).Body.String()
	gt := sectionText(t, body, "getting-there-heading")
	wantVisible := "Entrance: [Westfall] (38.2, 77.5)"
	wantProv := "derived from entrance UiMap (annot:cjber, build 1.60.1.71542); zone not recorded in client dungeon data."
	if !strings.Contains(gt, wantVisible) {
		t.Errorf("Getting there visible text mismatch:\n got: %s\nwant substring: %s", gt, wantVisible)
	}
	if !strings.Contains(gt, wantProv) {
		t.Errorf("Getting there provenance detail missing:\n got: %s\nwant substring: %s", gt, wantProv)
	}
	gtSecAll := semtest.ParseHTML(t, body).Find(`section[aria-labelledby="getting-there-heading"]`)
	gtVisible := gtSecAll.Clone()
	gtVisible.Find("details").Remove()
	gtVisibleText := gtVisible.Text()
	if strings.Contains(gtVisibleText, "annot:cjber") || strings.Contains(gtVisibleText, "1.60.1") {
		t.Errorf("Getting there visible text still carries provenance outside <details>: %s", gtVisibleText)
	}
	if strings.Contains(gtVisibleText, "UiMap") || strings.Contains(gtVisibleText, "zone_not_recorded") || strings.Contains(gtVisibleText, "gaps:") {
		t.Errorf("Getting there visible text still leaks UiMap/gap tokens outside <details>: %s", gtVisibleText)
	}
	if !strings.Contains(gt, "Entrance: [Westfall] (38.2, 77.5)") {
		t.Error("derived case must use the clean 'Entrance: [Westfall] (38.2, 77.5)' line")
	}
	if !strings.Contains(gt, "on UiMap 1436") || !strings.Contains(gt, "gaps: zone_not_recorded") {
		t.Errorf("UiMap id and gap token must remain inside the provenance drawer: %s", gt)
	}
	if !strings.Contains(body, "1.60.1.71542") || !strings.Contains(body, "1.60.1.71619") {
		t.Error("entrance build 1.60.1.71542 and client build 1.60.1.71619 must both appear, distinct")
	}
	doc := semtest.ParseHTML(t, body)
	gtSec := doc.Find(`section[aria-labelledby="getting-there-heading"]`)
	zl := gtSec.Find(`a[href="/zones/40"]`)
	if zl.Length() != 1 || zl.Text() != "[Westfall]" {
		t.Errorf("derived zone link = count %d text %q, want 1 [Westfall]", zl.Length(), zl.Text())
	}
}

func TestDetailGettingThereDerivedNonUniqueNoZoneLink(t *testing.T) {
	q := &stubQuerier{
		meta:       oracle2.BuildMeta{TargetBuild: "1.60.1.71619"},
		rec:        deadminesStubRec(),
		uimapZones: map[int64]uimapZoneStub{1436: {id: 0, name: ""}},
	}
	body := newDetailReq(t, "/dungeons/36", q).Body.String()
	doc := semtest.ParseHTML(t, body)
	gtSec := doc.Find(`section[aria-labelledby="getting-there-heading"]`)
	if gtSec.Find(`a[href^="/zones/"]`).Length() != 0 {
		t.Error("non-unique derived match must not render a zone link")
	}
	gt := sectionText(t, body, "getting-there-heading")
	if !strings.Contains(gt, "Entrance: (38.2, 77.5)") {
		t.Errorf("clean coords-only visible line missing, got: %s", gt)
	}
	if !strings.Contains(gt, "on UiMap 1436") || !strings.Contains(gt, "gaps: zone_not_recorded") {
		t.Errorf("coords + UiMap + gap token expected inside details without link, got: %s", gt)
	}
	gtVisible := gtSec.Clone()
	gtVisible.Find("details").Remove()
	if strings.Contains(gtVisible.Text(), "UiMap") || strings.Contains(gtVisible.Text(), "zone_not_recorded") || strings.Contains(gtVisible.Text(), "gaps:") {
		t.Errorf("coords-only visible text leaks UiMap/gap tokens outside details: %s", gtVisible.Text())
	}
}

func TestDetailGettingThereClientZoneWins(t *testing.T) {
	r := deadminesStubRec()
	r.ID = 70
	r.Name = "Uldaman"
	zid := int64(1337)
	r.ZoneID = &zid
	r.ZoneName = "Uldaman"
	r.Entrance = &oracle2.DungeonEntrance{UIMap: 1418, X: 0.352, Y: 0.103}
	// Deliberately map the entrance uimap to a different derived zone; client must win and skip lookup.
	q := &stubQuerier{
		meta:      oracle2.BuildMeta{TargetBuild: "1.60.1.71619"},
		rec:       r,
		uimapZones: map[int64]uimapZoneStub{1418: {id: 40, name: "Westfall"}},
	}
	body := newDetailReq(t, "/dungeons/70", q).Body.String()
	if len(q.uimapCalls) != 0 {
		t.Errorf("client zone statement present: ZoneByUIMap should not be called, calls=%v", q.uimapCalls)
	}
	gt := sectionText(t, body, "getting-there-heading")
	want := "Entrance: [Uldaman] (35.2, 10.3)"
	if !strings.Contains(gt, want) {
		t.Errorf("client Getting there mismatch:\n got: %s\nwant: %s", gt, want)
	}
	gtVisible := semtest.ParseHTML(t, body).Find(`section[aria-labelledby="getting-there-heading"]`).Clone()
	gtVisible.Find("details").Remove()
	if strings.Contains(gtVisible.Text(), "UiMap") || strings.Contains(gtVisible.Text(), "zone from client dungeon data") {
		t.Errorf("client visible Getting there leaks UiMap/zone provenance outside details: %s", gtVisible.Text())
	}
	if !strings.Contains(gt, "on UiMap 1418") || !strings.Contains(gt, "zone from client dungeon data") {
		t.Errorf("client UiMap/provenance note missing inside details: %s", gt)
	}
	if strings.Contains(gt, "Entrance map:") || strings.Contains(gt, "derived from entrance UiMap") {
		t.Errorf("client case leaked derived label: %s", gt)
	}
	doc := semtest.ParseHTML(t, body)
	zl := doc.Find(`section[aria-labelledby="getting-there-heading"]`).Find(`a[href="/zones/1337"]`)
	if zl.Length() != 1 || zl.Text() != "[Uldaman]" {
		t.Errorf("client zone link count=%d text=%q, want 1 [Uldaman]", zl.Length(), zl.Text())
	}
}

func TestDetailGettingThereNeitherRecorded(t *testing.T) {
	r := deadminesStubRec()
	r.ID = 2720
	r.Name = "The Searing Basin"
	r.Entrance = nil
	q := &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}, rec: r}
	body := newDetailReq(t, "/dungeons/2720", q).Body.String()
	gt := sectionText(t, body, "getting-there-heading")
	if !strings.Contains(gt, "No entrance or zone recorded in this build.") {
		t.Errorf("missing exact honest missing note: %s", gt)
	}
	if !strings.Contains(gt, "zone_not_recorded") {
		t.Errorf("zone_not_recorded expected for neither case: %s", gt)
	}
	doc := semtest.ParseHTML(t, body)
	if doc.Find(`section[aria-labelledby="getting-there-heading"] a`).Length() != 0 {
		t.Error("neither case must not render fake links")
	}
}

func TestDetailGettingThereClientZoneWithoutEntrance(t *testing.T) {
	r := deadminesStubRec()
	r.ZoneID = int64Ptr(3456)
	r.ZoneName = "Eastern Plaguelands"
	r.Entrance = nil
	q := &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}, rec: r}
	body := newDetailReq(t, "/dungeons/36", q).Body.String()
	gt := sectionText(t, body, "getting-there-heading")
	if !strings.Contains(gt, "Zone: [Eastern Plaguelands]") {
		t.Errorf("client zone-only visible line missing: %s", gt)
	}
	if !strings.Contains(gt, "zone from client dungeon data (no entrance coordinates recorded in this build).") {
		t.Errorf("client zone-only provenance note missing inside details: %s", gt)
	}
	if strings.Contains(gt, "on UiMap") {
		t.Errorf("client zone without entrance must not invent coords/UiMap: %s", gt)
	}
	gtVisible := semtest.ParseHTML(t, body).Find(`section[aria-labelledby="getting-there-heading"]`).Clone()
	gtVisible.Find("details").Remove()
	if strings.Contains(gtVisible.Text(), "zone from client dungeon data") {
		t.Errorf("client zone-only visible line leaks provenance outside details: %s", gtVisible.Text())
	}
}
