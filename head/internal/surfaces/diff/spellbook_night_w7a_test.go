package diff

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestSpellbookNightW7aDiffHouseColumnsAndClasses(t *testing.T) {
	vm := designTestVM()
	vm.Kind = "item"
	vm.KindView = true
	vm.Total = 2
	vm.RecordStart = 1
	vm.RecordEnd = 2
	vm.Records = []oracle2.DiffEntityRow{
		{Kind: "item", EntityID: "18", Verdict: "changed", ChangedFields: []string{"name"}},
		{Kind: "item", EntityID: "40", Verdict: "only_era", ChangedFields: []string{"quality"}},
	}
	body := renderDiffPageForTest(t, vm)
	doc := semtest.ParseHTML(t, body)

	// W1 shell and untouched app.css stylesheet link.
	if doc.Find(`head link[rel="stylesheet"][href="/static/app.css"]`).Length() != 1 {
		t.Fatalf("expected exactly one /static/app.css link in shell head")
	}
	main := doc.Find("main#main-content")
	if main.Length() != 1 || main.Closest(".sp").Length() != 1 {
		t.Fatalf("DiffPage must render inside W1 .sp sheet's main#main-content")
	}
	if got := strings.TrimSpace(doc.Find("h1").First().Text()); got != "Diff" {
		t.Errorf("h1 = %q, want exact Diff", got)
	}
	if strings.Contains(strings.Join(doc.Find("h1").Map(func(_ int, s *goquery.Selection) string { return s.PrevAll().Text() }), " "), "Build comparison") {
		t.Errorf("subtitle/eyebrow copy must not sit above h1")
	}
	if !strings.Contains(body, `<hr class="rule"`) && doc.Find("hr.rule").Length() == 0 {
		t.Errorf("house gold rule hr.rule missing under hero block")
	}

	// Kind summary: Unchanged and Only in Era carry hide classes on BOTH th and td,
	// and all numeric th/td keep the num class. The td cells remain in DOM.
	sumTable := doc.Find("table.d-kind-sum-tbl").First()
	if sumTable.Length() != 1 || !sumTable.HasClass("grid") {
		t.Fatalf("kind summary table with d-kind-sum-tbl + grid missing")
	}
	thIndex := map[string]int{}
	sumTable.Find("thead tr th").Each(func(i int, th *goquery.Selection) {
		switch strings.TrimSpace(th.Text()) {
		case "Unchanged":
			thIndex["unchanged"] = i
			if !th.HasClass("col-unchanged") {
				t.Errorf("Unchanged th missing col-unchanged class")
			}
		case "Only in Era":
			thIndex["onlyera"] = i
			if !th.HasClass("col-onlyera") {
				t.Errorf("Only in Era th missing col-onlyera class")
			}
		}
		if i > 0 && !th.HasClass("num") {
			t.Errorf("numeric summary th %q missing num class", strings.TrimSpace(th.Text()))
		}
	})
	if _, ok := thIndex["unchanged"]; !ok {
		t.Fatal("Unchanged summary header not found")
	}
	if _, ok := thIndex["onlyera"]; !ok {
		t.Fatal("Only in Era summary header not found")
	}
	rows := sumTable.Find("tbody tr")
	if rows.Length() == 0 {
		t.Fatal("kind summary rendered no rows")
	}
	rows.Each(func(_ int, tr *goquery.Selection) {
		tds := tr.Find("td")
		if got := tds.Eq(thIndex["unchanged"]); !got.HasClass("col-unchanged") || !got.HasClass("num") {
			t.Errorf("Unchanged td must carry col-unchanged and num classes in DOM, class=%q", got.AttrOr("class", ""))
		}
		if got := tds.Eq(thIndex["onlyera"]); !got.HasClass("col-onlyera") || !got.HasClass("num") {
			t.Errorf("Only in Era td must carry col-onlyera and num classes in DOM, class=%q", got.AttrOr("class", ""))
		}
		tds.Each(func(j int, td *goquery.Selection) {
			if j > 0 && !td.HasClass("num") {
				t.Errorf("summary td col %d missing num class", j)
			}
		})
	})

	// Records tables: Changed fields col-changedfields on th + td, verdict column untouched
	// and carrying non-empty text on every row.
	recTables := doc.Find("table.d-rec-table").FilterFunction(func(_ int, s *goquery.Selection) bool {
		return strings.Contains(s.Find("thead").Text(), "Changed fields")
	})
	if recTables.Length() == 0 {
		t.Fatal("expected at least one records table with Changed fields column")
	}
	recTables.Each(func(_ int, tbl *goquery.Selection) {
		idx := -1
		tbl.Find("thead tr th").Each(func(i int, th *goquery.Selection) {
			if strings.TrimSpace(th.Text()) == "Changed fields" {
				idx = i
				if !th.HasClass("col-changedfields") {
					t.Errorf("Changed fields th missing col-changedfields")
				}
			}
		})
		if idx < 0 {
			t.Fatal("Changed fields header missing")
		}
		tbl.Find("tbody tr").Each(func(_ int, tr *goquery.Selection) {
			cf := tr.Find("td").Eq(idx)
			if cf.Length() != 1 || !cf.HasClass("col-changedfields") {
				t.Errorf("Changed fields td must remain in DOM with col-changedfields class")
			}
			verdict := tr.Find("td.d-verdict")
			if verdict.Length() != 1 || strings.TrimSpace(verdict.Text()) == "" {
				t.Errorf("verdict cell must carry non-empty verdict text")
			}
			if verdict.HasClass("col-changedfields") || verdict.HasClass("col-onlyera") || verdict.HasClass("col-unchanged") {
				t.Errorf("verdict cell must never be in a 390px hidden column")
			}
		})
	})

	// Scoped 390px hide rule placed after base summary-table rules and never hides link/verdict columns.
	styleText := doc.Find("style").Map(func(_ int, s *goquery.Selection) string { return s.Text() })
	joinedCSS := strings.Join(styleText, "\n")
	mediaIdx := strings.LastIndex(joinedCSS, "@media (max-width: 767px)")
	if mediaIdx < 0 {
		t.Fatal("390px media block missing in scoped stylesheet")
	}
	tail := joinedCSS[mediaIdx:]
	for _, cls := range []string{".col-unchanged", ".col-onlyera", ".col-changedfields"} {
		pos := strings.Index(tail, cls)
		if pos < 0 || !strings.Contains(tail[pos:], "display: none") {
			t.Errorf("390px media block must set display:none for %s", cls)
		}
	}
	baseIdx := strings.Index(joinedCSS, "table.d-kind-sum-tbl")
	if baseIdx < 0 || mediaIdx < baseIdx {
		t.Errorf("390px column-hide media block must appear after base table rules")
	}
}
