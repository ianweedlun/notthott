package records_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/gatekit"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/semtest"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestQuestClassFilterParamParsing(t *testing.T) {
	cases := []struct {
		raw      string
		wantBit  int
		wantErr  bool
	}{
		{"class=Mage", 128, false},
		{"class=mage", 128, false},
		{"class=WARRIOR", 1, false},
		{"class=shaman", 64, false},
		{"class_bit=1024", 1024, false},
		{"class=Mage&class_bit=128", 128, false},
		{"", 0, false},
		{"class=banana", 0, true},
		{"class_bit=999999", 0, true},
		{"class_bit=32", 0, true},
		{"class_bit=512", 0, true},
		{"class_bit=abc", 0, true},
		{"class=Mage&class_bit=1", 0, true},
		{"class=9", 0, false},
	}
	for _, tc := range cases {
		vals, _ := url.ParseQuery(tc.raw)
		bit, _, _, err := records.ParseQuestClassFilter(vals)
		if tc.wantErr {
			if err == nil {
				t.Errorf("%q: expected error, got bit=%d", tc.raw, bit)
			}
			continue
		}
		if err != nil || bit != tc.wantBit {
			t.Errorf("%q: got bit=%d err=%v, want bit=%d", tc.raw, bit, err, tc.wantBit)
		}
	}
}

func TestQuestClassRestrictionLabelsAndAttach(t *testing.T) {
	if got, ok := records.QuestClassRestrictionLabel(0); !ok || got != "All classes" {
		t.Fatalf("mask 0 label = %q ok=%v", got, ok)
	}
	for _, mask := range []int64{1, 2, 4, 8, 16, 64, 128, 256, 1024, 3, 68, 400, 1032} {
		got, ok := records.QuestClassRestrictionLabel(mask)
		want, wantShow := render.FormatClassMaskDisplay(strconv.FormatInt(mask, 10))
		if !ok || !wantShow || got != want {
			t.Errorf("mask %d label = %q (%v), render.FormatClassMaskDisplay = %q (%v)", mask, got, ok, want, wantShow)
		}
	}
	if lbl, ok := records.QuestClassRestrictionLabel(3); !ok || lbl != "Warrior, Paladin" {
		t.Fatalf("mask 3 label = %q ok=%v, want Warrior, Paladin", lbl, ok)
	}

	rows := []oracle2.FieldRow{
		{Kind: "quest", EntityID: "7507", Property: "classes", ValueJSON: `3`, Layer: "world:polestar", Source: "world:polestar", TargetBuild: "1.60.1.71346", Rank: "normal", StatementCount: 1},
	}
	rec := map[string]any{"provenance": map[string]any{"classes": map[string]any{"layer": "world:polestar", "source": "world:polestar", "build": "1.60.1.71346"}}}
	records.AttachQuestClassRestriction(rec, rows)
	if rec["class_restriction"] != "Warrior, Paladin" {
		t.Errorf("attached class_restriction = %#v", rec["class_restriction"])
	}
	prov := rec["provenance"].(map[string]any)
	if prov["class_restriction"] == nil {
		t.Errorf("provenance.class_restriction missing: %#v", prov)
	}

	absentRec := map[string]any{"provenance": map[string]any{}}
	records.AttachQuestClassRestriction(absentRec, nil)
	if _, present := absentRec["class_restriction"]; present {
		t.Errorf("class_restriction present for absent classes row: %#v", absentRec)
	}
	if df, ok := records.QuestClassDetailField(nil); ok {
		t.Errorf("QuestClassDetailField returned row for empty fieldRows: %#v", df)
	}
}

type qClassBrowseQuerier struct {
	stubQuerier
}

func (qClassBrowseQuerier) QueryBrowseRecords(_ context.Context, _ string, f oracle2.BrowseFilter) (oracle2.BrowseResult, error) {
	return oracle2.BrowseResult{Rows: []oracle2.BrowseRow{{ID: "7507", Name: "Nostro's Compendium"}}, Total: 200, Page: f.Page, PageSize: f.PageSize}, nil
}

func TestQuestClassBrowseHTMLHermetic(t *testing.T) {
	router := newOfflineRouter()
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/quests?class=mage&zone=331&side=2", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/quests?class=mage status = %d", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	sel := doc.Find(`select[name="class"]`)
	if sel.Length() != 1 {
		t.Fatalf("select[name=class] count = %d", sel.Length())
	}
	if got := strings.TrimSpace(sel.Find(`option[value=""]`).First().Text()); got != "All classes (any)" {
		t.Errorf("default class option label = %q, want 'All classes (any)'", got)
	}
	if n := sel.Find(`option`).Length(); n != 10 {
		t.Errorf("class option count = %d, want 10", n)
	}
	if got := strings.TrimSpace(sel.Find(`option[value="Mage"]`).Text()); !sel.Find(`option[value="Mage"]`).Is(`[selected]`) || got != "Mage" {
		t.Errorf("Mage option not selected: selected=%v text=%q", sel.Find(`option[value="Mage"]`).Is(`[selected]`), got)
	}

	for _, bad := range []string{"/quests?class=banana", "/quests?class_bit=999999", "/quests?class_bit=32"} {
		r := httptest.NewRecorder()
		router.ServeHTTP(r, httptest.NewRequest(http.MethodGet, bad, nil))
		if r.Code != http.StatusBadRequest {
			t.Errorf("GET %s status = %d, want 400", bad, r.Code)
		}
	}

	// Filter preservation on pagination links (custom querier with 200 total rows).
	baseRouter := platform.NewRouter(nil, records.Routes())
	q := qClassBrowseQuerier{}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		baseRouter.ServeHTTP(w, r.WithContext(records.WithQuerier(r.Context(), q)))
	})
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/quests?class=Warrior&zone=331&side=2&q=Nostro", nil))
	if rec2.Code != http.StatusOK {
		t.Fatalf("custom querier status = %d", rec2.Code)
	}
	doc2 := semtest.ParseHTML(t, rec2.Body.String())
	next := doc2.Find(`nav.pager a[rel="next"]`).First().AttrOr("href", "")
	u, err := url.Parse(next)
	if err != nil {
		t.Fatalf("parse next href %q: %v", next, err)
	}
	if u.Query().Get("class") != "Warrior" || u.Query().Get("zone") != "331" || u.Query().Get("side") != "2" || u.Query().Get("q") != "Nostro" {
		t.Errorf("next href %q did not preserve class/zone/side/q filters", next)
	}
}

func qcfSQLTotal(t *testing.T, ctx context.Context, pool *pgxpool.Pool, bit int) int64 {
	t.Helper()
	var n int64
	err := pool.QueryRow(ctx, `
SELECT COUNT(DISTINCT entity_id)::bigint
  FROM public.v_field_provenance
 WHERE kind = 'quest' AND property = 'classes'
   AND (value_json #>> '{}') ~ '^-?[0-9]+$'
   AND (value_json #>> '{}')::int <> 0
   AND ((value_json #>> '{}')::int & $1) <> 0`, bit).Scan(&n)
	if err != nil {
		t.Fatalf("SQL class count bit=%d: %v", bit, err)
	}
	return n
}

var qcfHTMLTotalRe = regexp.MustCompile(`of ([0-9,]+) results`)

func qcfHTMLTotal(t *testing.T, doc *goquery.Document) int64 {
	t.Helper()
	found := ""
	doc.Find("p.rmeta").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		txt := strings.Join(strings.Fields(s.Text()), " ")
		if strings.Contains(txt, "results") {
			found = txt
			return false
		}
		return true
	})
	m := qcfHTMLTotalRe.FindStringSubmatch(found)
	if m == nil {
		t.Fatalf("could not parse HTML total from rmeta %q", found)
	}
	n, err := strconv.ParseInt(strings.ReplaceAll(m[1], ",", ""), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestQuestClassFilterLivePG(t *testing.T) {
	pool := gatekit.ReadOnlyPool(t)
	ctx := t.Context()

	res, err := oracle2.QueryBrowseRecords(ctx, pool, "quest", oracle2.BrowseFilter{Page: 1, PageSize: 50})
	if err != nil || res.Total != 6362 {
		t.Fatalf("unfiltered query total = %d err=%v, want 6362", res.Total, err)
	}

	for _, cls := range []struct {
		name string
		bit  int
	}{{"Mage", 128}, {"Warrior", 1}, {"Shaman", 64}, {"Warlock", 256}} {
		wantSQL := qcfSQLTotal(t, ctx, pool, cls.bit)
		bres, err := oracle2.QueryBrowseRecords(ctx, pool, "quest", oracle2.BrowseFilter{ClassBit: cls.bit, Page: 1, PageSize: 100})
		if err != nil || bres.Total != wantSQL {
			t.Fatalf("ClassBit=%d browse total = %d (err=%v), want SQL %d", cls.bit, bres.Total, err, wantSQL)
		}
		if len(bres.Rows) == 0 {
			t.Fatalf("ClassBit=%d returned 0 rows", cls.bit)
		}
		ids := make([]string, 0, len(bres.Rows))
		for _, r := range bres.Rows {
			ids = append(ids, r.ID)
		}
		var bad int
		if err := pool.QueryRow(ctx, `
SELECT count(*)::int
  FROM unnest($1::text[]) AS u(id)
  LEFT JOIN public.field_provenance_mat m ON m.kind='quest' AND m.entity_id=u.id AND m.property='classes'
 WHERE m.entity_id IS NULL
    OR (m.value_json #>> '{}')::int = 0
    OR ((m.value_json #>> '{}')::int & $2) = 0`, ids, cls.bit).Scan(&bad); err != nil {
			t.Fatalf("row check query: %v", err)
		}
		if bad != 0 {
			t.Errorf("class %s: %d of %d returned rows violate bit/nonzero predicate", cls.name, bad, len(ids))
		}
	}
}

func TestQuestClassLiveHTMLDetailAndLinks(t *testing.T) {
	pool := gatekit.ReadOnlyPool(t)
	base := gatekit.StartServer(t)
	ctx := t.Context()

	htmlTotalFor := func(path string) int64 {
		return qcfHTMLTotal(t, gatekit.GetHTML(t, base, path))
	}
	for _, cls := range []struct {
		name string
		bit  int
	}{{"Mage", 128}, {"Warrior", 1}, {"Shaman", 64}, {"Warlock", 256}} {
		wantSQL := qcfSQLTotal(t, ctx, pool, cls.bit)
		gotHTML := htmlTotalFor("/quests?class=" + cls.name)
		if gotHTML != wantSQL {
			t.Errorf("HTML /quests?class=%s total = %d, want SQL %d", cls.name, gotHTML, wantSQL)
		}
		doc := gatekit.GetHTML(t, base, "/quests?class="+strings.ToLower(cls.name)+"&zone=331")
		sel := doc.Find(`select[name="class"]`)
		if !sel.Find(fmt.Sprintf(`option[value="%s"]`, cls.name)).Is(`[selected]`) {
			t.Errorf("HTML ?class=%s select does not mark %s option selected", cls.name, cls.name)
		}
	}

	// Sample quest links on filtered HTML return 200 (HTML GET, JS-off safe).
	client := &http.Client{Timeout: 10 * time.Second}
	doc := gatekit.GetHTML(t, base, "/quests?class=Mage")
	links := 0
	doc.Find(browseRowsWith(`a[href^="/quests/"]`)).EachWithBreak(func(_ int, s *goquery.Selection) bool {
		href := s.AttrOr("href", "")
		resp, err := client.Get(base + href)
		if err != nil {
			t.Errorf("GET %s: %v", href, err)
			return false
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("GET %s status = %d, want 200", href, resp.StatusCode)
		}
		links++
		return links < 5
	})
	if links < 3 {
		t.Fatalf("filtered HTML returned only %d quest links", links)
	}

	// 5 detail cases: 2 single-class non-zero, 1 multi-bit (classes=3),
	// 1 classes=0 -> All classes, 1 without classes row -> omitted row.
	type detailCase struct {
		id      string
		want    string // exact expected label, or "" to check contains names
		absent  bool
		mustAll []string
	}
	pickSingle := func(bit int) string {
		var id string
		if err := pool.QueryRow(ctx, `SELECT entity_id FROM v_field_provenance WHERE kind='quest' AND property='classes' AND (value_json #>> '{}') = $1 ORDER BY entity_id LIMIT 1`, strconv.Itoa(bit)).Scan(&id); err != nil {
			t.Fatalf("pick single mask %d: %v", bit, err)
		}
		return id
	}
	noClassID := "1"
	cases := []detailCase{
		{id: pickSingle(128), want: "Mage"},
		{id: pickSingle(1), want: "Warrior"},
		{id: "7507", mustAll: []string{"Warrior", "Paladin"}},
		{id: "5", want: "All classes"},
		{id: noClassID, absent: true},
	}
	for _, dc := range cases {
		d := gatekit.GetHTML(t, base, "/quests/"+dc.id)
		rows := d.Find(`tr[data-field="class_restriction"]`)
		if dc.absent {
			if rows.Length() != 0 {
				t.Errorf("quest %s without classes row rendered class_restriction row: %q", dc.id, rows.Text())
			}
			continue
		}
		if rows.Length() != 1 {
			t.Errorf("quest %s class_restriction row count = %d, want 1", dc.id, rows.Length())
			continue
		}
		txt := strings.TrimSpace(rows.Find("td").First().Text())
		if dc.want != "" && txt != dc.want {
			t.Errorf("quest %s class_restriction text = %q, want %q", dc.id, txt, dc.want)
		}
		for _, sub := range dc.mustAll {
			if !strings.Contains(txt, sub) {
				t.Errorf("quest %s class_restriction %q missing %q", dc.id, txt, sub)
			}
		}
		// Plain text, not links; footer provenance cites real held source.
		if n := rows.Find("td a").Length(); n != 0 {
			t.Errorf("quest %s class_restriction rendered %d links, want plain text", dc.id, n)
		}
		footerProv := d.Find(`[data-page-prov-footer] div[data-field="classes"]`).Text()
		if !strings.Contains(footerProv, "world:polestar") || !strings.Contains(footerProv, "1.60.1.71346") {
			t.Errorf("quest %s footer provenance missing world:polestar/1.60.1.71346: %q", dc.id, footerProv)
		}
	}

	// Density budget check on /quests/5 stays within pinned 487 cap.
	d5Resp, err := client.Get(base + "/quests/5")
	if err != nil || d5Resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /quests/5 err=%v status=%v", err, d5Resp)
	}
	d5Body, _ := io.ReadAll(d5Resp.Body)
	d5Resp.Body.Close()
	counts := semtest.MeasureHTML(string(d5Body))
	if err := semtest.CheckBudget(counts, 487, 0); err != nil {
		t.Errorf("/quests/5 density budget failed: %v (counts=%+v)", err, counts)
	}
	t.Logf("density /quests/5 reading=%d (max 487)", counts.Reading)
}
