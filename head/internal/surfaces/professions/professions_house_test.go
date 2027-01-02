package professions

import (
	"strings"
	"testing"
)

func TestProfessionsHouseStyleMarkup(t *testing.T) {
	code, body, doc := serveTest(t, tailoringLikeFake(), "/professions/999")
	if code != 200 {
		t.Fatalf("detail status = %d, want 200", code)
	}
	if got := doc.Find("main.sp-main .prof-house").Length(); got != 1 {
		t.Errorf("detail .prof-house inside main.sp-main count = %d, want 1", got)
	}
	if got := doc.Find(`table.recipe-table.grid`).Length(); got != 1 {
		t.Errorf("table.recipe-table.grid count = %d, want 1", got)
	}
	if got := doc.Find("thead th").Length(); got != 6 {
		t.Errorf("thead th count = %d, want 6", got)
	}
	r0 := doc.Find("tr.profession-recipe-row").First()
	if got := r0.Find("td").Length(); got != 6 {
		t.Errorf("row td count = %d, want 6", got)
	}
	if n := doc.Find(`script[src="/embed/tooltips.js"][defer]`).Length(); n != 1 {
		t.Errorf("tooltips script count = %d, want 1", n)
	}
	if n := doc.Find(`.btn-xs, .btn-outline, .bg-base-200, .border-neutral, .table-zebra, [class~="prov-drawer"]`).Length(); n != 0 {
		t.Errorf("legacy DaisyUI/drawer elements count = %d, want 0", n)
	}
	for _, cls := range []string{"col-item", "col-skill", "col-yellow", "col-grey", "col-spell", "col-reagents"} {
		if doc.Find("th."+cls).Length() != 1 || r0.Find("td."+cls).Length() != 1 {
			t.Errorf("column class %s not symmetric on th and td", cls)
		}
	}
	for _, numSel := range []string{"th.col-skill", "td.col-skill"} {
		if !strings.Contains(doc.Find(numSel).First().AttrOr("class", ""), "num") {
			t.Errorf("%s missing num class", numSel)
		}
	}
	if !strings.Contains(body, ".sp .prof-house table.recipe-table") {
		t.Errorf("detail missing scoped Night table style rules")
	}

	bcode, bbody, bdoc := serveTest(t, &fakeQuerier{summaries: []ProfessionSummary{
		{SkillLine: 1, Name: "Alpha", ItemCount: 2, SampleItemID: 10},
	}, meta: EntityMeta{Icons: map[int64]int64{10: 555}}}, "/professions")
	if bcode != 200 {
		t.Fatalf("browse status = %d, want 200", bcode)
	}
	if !strings.Contains(bbody, "<h1>Professions</h1>") {
		t.Errorf("browse missing exact bare <h1>Professions</h1>")
	}
	if n := bdoc.Find(`script[src="/embed/tooltips.js"][defer]`).Length(); n != 1 {
		t.Errorf("browse tooltips script count = %d, want 1", n)
	}
	if n := bdoc.Find(".bg-base-200, .border-neutral, [class~='prov-drawer']").Length(); n != 0 {
		t.Errorf("browse legacy classes count = %d, want 0", n)
	}

	ncode, _, ndoc := serveTest(t, tailoringLikeFake(), "/professions/0")
	if ncode != 404 {
		t.Fatalf("notfound status = %d, want 404", ncode)
	}
	if got := ndoc.Find(".sp .prof-house.prof-wrap").Length(); got != 1 {
		t.Errorf("404 Night wrapper inside .sp count = %d, want 1", got)
	}
	if ndoc.Find("h1").First().Text() == "" || ndoc.Find("nav.site-nav").Length() != 1 {
		t.Errorf("404 missing h1 or Night shell nav")
	}
	if n := ndoc.Find(".btn-xs, .bg-base-200, .border-neutral").Length(); n != 0 {
		t.Errorf("404 legacy DaisyUI classes count = %d, want 0", n)
	}
}
