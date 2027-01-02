package itemsets

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func cssRuleBody(t *testing.T, css, selector string) string {
	t.Helper()
	idx := strings.Index(css, selector+" {")
	if idx < 0 {
		t.Fatalf("CSS rule for %s not found in rendered style block", selector)
	}
	rest := css[idx+len(selector)+2:]
	end := strings.Index(rest, "}")
	if end < 0 {
		t.Fatalf("CSS rule for %s is unclosed", selector)
	}
	return rest[:end]
}

func TestOvernightWave2BrowsePlainIconTiles(t *testing.T) {
	q := &stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rows: []oracle2.ItemSetBrowseRow{
			{ID: "2101", Name: "Named Icon Set", MemberCount: 2, IconID: int64Ptr(132724)},
			{ID: "2102", Name: "Iconless Set", MemberCount: 3, IconID: nil},
			{ID: "2103", Name: "Zero Icon Set", MemberCount: 4, IconID: int64Ptr(0)},
		},
		total: 3,
	}

	for _, tc := range []struct {
		name string
		hx   bool
	}{
		{name: "full page", hx: false},
		{name: "htmx fragment", hx: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/item-sets", nil)
			if tc.hx {
				req.Header.Set("HX-Request", "true")
			}
			req = req.WithContext(WithQuerier(req.Context(), q))
			rec := httptest.NewRecorder()
			handleBrowse(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET /item-sets status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
			}
			body := rec.Body.String()
			doc := semtest.ParseHTML(t, body)

			css := strings.Join(doc.Find("style").Map(func(_ int, s *goquery.Selection) string { return s.Text() }), "\n")
			if !tc.hx {
				rule := cssRuleBody(t, css, ".w4b-itemsets .w4b-icon-plain")
				for _, want := range []string{"width:22px", "height:22px", "border-radius:3px", "border:1px dashed var(--rule-2)", "background:transparent", "box-sizing:border-box"} {
					if !strings.Contains(strings.ReplaceAll(rule, " ", ""), strings.ReplaceAll(want, " ", "")) {
						t.Errorf(".w4b-icon-plain rule %q missing %q", rule, want)
					}
				}
			}

			rows := doc.Find("#browse-results table.browse-table tbody tr.w4b-row")
			if rows.Length() != len(q.rows) {
				t.Fatalf("browse row count = %d, want %d", rows.Length(), len(q.rows))
			}
			imgTotal, plainTotal := 0, 0
			rows.Each(func(i int, row *goquery.Selection) {
				icell := row.Find(".w4b-icell")
				if icell.Length() != 1 {
					t.Errorf("row %d .w4b-icell count = %d, want 1", i, icell.Length())
					return
				}
				imgN := icell.Find("img").Length()
				plainSel := icell.Find(".w4b-icon-plain")
				plainN := plainSel.Length()
				imgTotal += imgN
				plainTotal += plainN
				if imgN+plainN != 1 {
					t.Errorf("row %d img count (%d) + plain tile count (%d) != 1 (empty or duplicate icon slot)", i, imgN, plainN)
				}
				if plainN > 0 {
					if strings.TrimSpace(plainSel.Text()) != "" {
						t.Errorf("row %d .w4b-icon-plain contains text %q, want empty tile", i, plainSel.Text())
					}
					if plainSel.AttrOr("aria-hidden", "") != "true" {
						t.Errorf("row %d .w4b-icon-plain missing aria-hidden=\"true\"", i)
					}
				}
			})
			if imgTotal+plainTotal != rows.Length() {
				t.Errorf("img_count (%d) + plain_tile_count (%d) != row_count (%d)", imgTotal, plainTotal, rows.Length())
			}
			if imgTotal != 1 || plainTotal != 2 {
				t.Errorf("icon/plain split = %d img / %d plain, want 1 img / 2 plain", imgTotal, plainTotal)
			}
			if rows.Eq(0).Find(".w4b-icell img[src='/icons/132724.png']").Length() != 1 {
				t.Error("icon_id > 0 row missing its /icons/132724.png icon")
			}
			for _, idx := range []int{1, 2} {
				ic := rows.Eq(idx).Find(".w4b-icell")
				if ic.Find("img").Length() != 0 || ic.Find(".w4b-icon-plain").Length() != 1 {
					t.Errorf("missing-icon row %d did not render exactly one plain tile and zero imgs", idx)
				}
			}
		})
	}
}

func TestOvernightWave2DetailItemFallbackLinks(t *testing.T) {
	membersRaw := `[{"id": 211506, "name": null}, {"id": 211507, "name": ""}, {"id": 16802, "name": "Arcanist Belt"}]`
	rec := &oracle2.ItemSetRecord{
		ID:     "1704",
		Name:   "Fallback Fixture Set",
		IconID: int64Ptr(132724),
		Members: []oracle2.ItemSetMember{
			{ID: 211506, Name: nil},
			{ID: 211507, Name: strPtr("")},
			{ID: 16802, Name: strPtr("Arcanist Belt")},
		},
		Bonuses: []oracle2.ItemSetBonus{
			{Threshold: 2, Spells: []oracle2.ItemSetBonusSpell{
				{ID: 26175, Name: nil},
				{ID: 9346, Name: strPtr("Arcanist's Focus")},
			}},
		},
		Fields: []oracle2.FieldRow{
			{Kind: "item_set", EntityID: "1704", Property: "members", ValueJSON: membersRaw, Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
			{Kind: "item_set", EntityID: "1704", Property: "icon_id", ValueJSON: "132724", Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		},
	}
	q := &stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 863001},
		rec:  rec,
	}

	res := newDetailReq(t, "/item-sets/1704", q)
	if res.Code != http.StatusOK {
		t.Fatalf("detail status = %d, want 200 (body: %s)", res.Code, res.Body.String())
	}
	body := res.Body.String()
	if strings.Contains(body, "(name not available)") || strings.Contains(body, "name not available") {
		t.Errorf("rendered detail HTML still contains '(name not available)'")
	}
	if !strings.Contains(body, "[Item #211506]") {
		t.Errorf("rendered detail HTML missing literal [Item #211506]")
	}

	doc := semtest.ParseHTML(t, body)
	clone := doc.Clone()
	clone.Find("script, style").Remove()
	if vis := clone.Text(); strings.Contains(vis, "name not available") {
		t.Errorf("visible detail HTML text contains 'name not available': %q", vis)
	}

	for _, tc := range []struct {
		href     string
		dn       string
		wantText string
	}{
		{href: "/items/211506", dn: "item:211506", wantText: "[Item #211506]"},
		{href: "/items/211507", dn: "item:211507", wantText: "[Item #211507]"},
		{href: "/items/16802", dn: "item:16802", wantText: "[Arcanist Belt]"},
		{href: "/spells/26175", dn: "spell:26175", wantText: "[Spell #26175]"},
		{href: "/spells/9346", dn: "spell:9346", wantText: "[Arcanist's Focus]"},
	} {
		sel := doc.Find(`a[href="` + tc.href + `"]`)
		if sel.Length() != 1 {
			t.Fatalf("link %s count = %d, want 1", tc.href, sel.Length())
		}
		if got := strings.TrimSpace(sel.Text()); got != tc.wantText {
			t.Errorf("link %s text = %q, want %q", tc.href, got, tc.wantText)
		}
		if got := sel.AttrOr("data-notthott", ""); got != tc.dn {
			t.Errorf("link %s data-notthott = %q, want %q", tc.href, got, tc.dn)
		}
	}
}
