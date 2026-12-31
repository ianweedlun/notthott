package layerindex

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// designStore extends the hermetic filter store with the optional trainer zone
// membership and batched zone-name capabilities the S4 A trainer index reads.
type designStore struct {
	*filterFakeStore
	membership map[int64]map[int64]struct{}
	zoneNames  map[int64]string
	askedNames []int64
}

func (s *designStore) TrainerZoneMembership() (map[int64]map[int64]struct{}, error) {
	return s.membership, nil
}

func (s *designStore) ZoneNamesFor(_ context.Context, ids []int64) (map[int64]string, error) {
	s.askedNames = append([]int64(nil), ids...)
	out := map[int64]string{}
	for _, id := range ids {
		if name, ok := s.zoneNames[id]; ok {
			out[id] = name
		}
	}
	return out, nil
}

func newDesignTrainerStore() *designStore {
	name := func(s string) *string { return &s }
	rows := []oracle2.TrainerIndexAPIRow{
		{NPCID: 198, Name: name("Trainer Alpha"), EGRecorded: false, CjberClass: name("MAGE"), CjberSetIDs: []int64{1, 3}, Layers: []string{"annot:cjber"}},
		{NPCID: 223, Name: name("Trainer Beta"), EGRecorded: true, ServicesCount: int64ptr(4), LastSeen: name("2026-12-20"), Layers: []string{"world:eglink"}},
		{NPCID: 927, Name: name("Trainer Gamma"), EGRecorded: true, CjberClass: name("WARLOCK"), CjberSetIDs: []int64{2}, Layers: []string{"world:eglink", "annot:cjber"}},
	}
	membership := map[int64]map[int64]struct{}{
		198: {12: {}},
		223: {85: {}, 1519: {}},
		927: {1497: {}},
	}
	return &designStore{
		filterFakeStore: &filterFakeStore{trainers: rows},
		membership:      membership,
		zoneNames:       map[int64]string{12: "Elwynn Forest", 85: "Synthetic Zone 85"},
	}
}

// TestS4AIndexSharedUnframedStructure pins the owner-locked shared unframed
// index pattern on /vendors and /trainers: .idx-wrap without an outer card,
// one .bfilters-clean filter card with label-above-control fields, the mint
// Filter button, a muted Counts & scope drawer, the id-inline mono span
// separate from the record link, and no mockup preview switcher.
func TestS4AIndexSharedUnframedStructure(t *testing.T) {
	vendors := &filterFakeStore{vendors: makeVendors(5)}
	design := newDesignTrainerStore()

	cases := []struct {
		name    string
		handler http.HandlerFunc
		store   IndexStore
		target  string
		kind    string
	}{
		{"vendors", handleVendors, vendors, "/vendors", "vendors"},
		{"trainers", handleTrainers, design, "/trainers", "trainers"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := layerGet(tc.handler, tc.store, tc.target)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			body := rec.Body.String()
			doc := semtest.ParseHTML(t, body)

			if n := doc.Find("div.idx-wrap").Length(); n != 1 {
				t.Errorf("div.idx-wrap count = %d, want 1", n)
			}
			// The filter card must not sit inside a second bordered card.
			form := doc.Find("form.bfilters.bfilters-clean").First()
			if form.Length() != 1 {
				t.Fatalf("form.bfilters.bfilters-clean count = %d, want 1", doc.Find("form.bfilters.bfilters-clean").Length())
			}
			if x := form.ParentsFiltered(".space-y-4.rounded-box, .sec-card, .bg-base-200").Length(); x != 0 {
				t.Errorf("filter card is nested in %d outer card(s) (box-in-box)", x)
			}
			if n := doc.Find("div.idx-wrap form.bfilters-clean").Length(); n != 1 {
				t.Errorf("filter card inside .idx-wrap count = %d, want 1", n)
			}
			// Label above control (.fg-col span + input/select).
			labels := form.Find("label.fg-col")
			if labels.Length() == 0 {
				t.Error("bfilters has no label.fg-col field wrappers")
			}
			labels.Each(func(_ int, s *goquery.Selection) {
				if s.Find("span").Length() != 1 {
					t.Errorf("fg-col missing its label span: %q", s.Text())
				}
				if s.Find("input, select").Length() != 1 {
					t.Errorf("fg-col missing its input/select control: %q", s.Text())
				}
			})
			if btn := form.Find("button.bf-btn"); btn.Length() != 1 || strings.TrimSpace(btn.Text()) != "Filter" {
				t.Errorf("mint Filter button count = %d text = %q", btn.Length(), strings.TrimSpace(btn.Text()))
			}
			// Muted Counts & scope drawer.
			if n := doc.Find("details.scope-det summary").FilterFunction(func(_ int, s *goquery.Selection) bool {
				return strings.TrimSpace(s.Text()) == "Counts & scope"
			}).Length(); n != 1 {
				t.Errorf("Counts & scope details summary count = %d, want 1", n)
			}
			// Results counter keeps its class and "Showing ... results" wording.
			rmeta := doc.Find("p.rmeta").First()
			if rmeta.Length() != 1 || !strings.HasPrefix(strings.Join(strings.Fields(rmeta.Text()), " "), "Showing ") {
				t.Errorf("p.rmeta missing or malformed: %q", rmeta.Text())
			}
			// Clean hairline table + id-inline mono span separate from the link.
			tbl := doc.Find("table.sources-table.res-t").First()
			if tbl.Length() != 1 {
				t.Fatalf("table.sources-table.res-t count = %d, want 1", doc.Find("table.sources-table.res-t").Length())
			}
			if n := tbl.Find("tbody tr td.li-name span.id-inline").Length(); n == 0 {
				t.Error("rows missing the separate span.id-inline id")
			}
			tbl.Find("tbody tr").Each(func(_ int, tr *goquery.Selection) {
				cell := tr.Find("td.li-name").First()
				if a := cell.Find("a").First(); a.Length() != 1 || !strings.HasPrefix(a.Text(), "[") {
					t.Errorf("name cell missing bracketed record link: %q", cell.Text())
				}
				if id := cell.Find("span.id-inline").First(); id.Length() != 1 || !strings.HasPrefix(id.Text(), "#") {
					t.Errorf("name cell id-inline span malformed: %q", id.Text())
				}
				if strings.Contains(cell.Text(), "(#") {
					t.Errorf("name cell still renders a glued (#id): %q", cell.Text())
				}
			})
			// The mockup preview switcher must never ship.
			for _, banned := range []string{"preview-bar", "data-view-panel", "data-v="} {
				if strings.Contains(body, banned) {
					t.Errorf("mockup preview switcher marker %q shipped in production HTML", banned)
				}
			}
			// Scoped S4 CSS carries the locked tokens.
			for _, css := range []string{
				".idx-wrap { min-width: 0; }",
				"form.bfilters-clean { margin: 12px 0 14px; padding: 12px 14px; background-color: #14161a; border: 1px solid #23262c; border-radius: 12px; display: flex; flex-wrap: wrap; gap: 12px; align-items: flex-end; }",
				"height: 34px;",
				"background-color: #5eb98a;",
				"table.res-t th.items-h, table.res-t td.items-h { text-align: right; }",
			} {
				if !strings.Contains(body, css) {
					t.Errorf("%s page missing scoped S4 CSS %q", tc.name, css)
				}
			}
		})
	}
}

// TestS4AVendorsItemsRightAligned pins the /vendors Items header and cell
// right-alignment hooks (computed textAlign === 'right' in the browser).
func TestS4AVendorsItemsRightAligned(t *testing.T) {
	store := &stubIndexStore{
		meta:        oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		vendorTotal: 1,
		vendorRows: []oracle2.VendorIndexRow{
			{NPCID: 66, Name: strp("Vendor Alpha"), EntriesCount: 4, DistinctItems: 21, Layer: "world:eglink"},
		},
	}
	rec := layerGet(handleVendors, store, "/vendors")
	if rec.Code != http.StatusOK {
		t.Fatalf("/vendors status = %d, want 200", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	th := doc.Find("table.sources-table thead th").Eq(1)
	if strings.TrimSpace(th.Text()) != "Items" {
		t.Fatalf("second header = %q, want Items", strings.TrimSpace(th.Text()))
	}
	if cls, _ := th.Attr("class"); !strings.Contains(cls, "items-h") {
		t.Errorf("Items <th> class = %q, want items-h", cls)
	}
	td := doc.Find("table.sources-table tbody tr").First().Find("td").Eq(1)
	if cls, _ := td.Attr("class"); !strings.Contains(cls, "items-h") || !strings.Contains(cls, "num-c") {
		t.Errorf("Items <td> class = %q, want items-h and num-c", cls)
	}
	if got := strings.TrimSpace(td.Text()); got != "21" {
		t.Errorf("Items <td> text = %q, want 21", got)
	}
	// The vendor link still points at the records-owned vendor detail route.
	if got := doc.Find("table.sources-table tbody tr a").First().AttrOr("href", ""); got != "/vendors/66" {
		t.Errorf("vendor link href = %q, want /vendors/66", got)
	}
}

// TestS4ATrainersColumnsClassAndPlaceholders pins the four exact headers, the
// Title-Case class cell, the plain-English empty placeholders, and that the
// hidden Last seen cell stays in the DOM (4 <td>s per row).
func TestS4ATrainersColumnsClassAndPlaceholders(t *testing.T) {
	store := newDesignTrainerStore()
	rec := layerGet(handleTrainers, store, "/trainers")
	if rec.Code != http.StatusOK {
		t.Fatalf("/trainers status = %d, want 200", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	var heads []string
	doc.Find("table.sources-table thead th").Each(func(_ int, s *goquery.Selection) {
		heads = append(heads, strings.TrimSpace(s.Text()))
	})
	if got := strings.Join(heads, "|"); got != "Trainer|Class|Sets|Last seen" {
		t.Fatalf("headers = %q, want Trainer|Class|Sets|Last seen", got)
	}
	seenTh := doc.Find("table.sources-table thead th").Eq(3)
	if cls, _ := seenTh.Attr("class"); !strings.Contains(cls, "col-seen") {
		t.Errorf("Last seen <th> class = %q, want col-seen", cls)
	}
	rows := doc.Find("table.sources-table tbody tr")
	if rows.Length() != 3 {
		t.Fatalf("rows = %d, want 3", rows.Length())
	}
	wantClass := []string{"Mage", "Not recorded", "Warlock"}
	wantSeen := []string{"Not observed", "2026-12-20", "Not observed"}
	for i := 0; i < rows.Length(); i++ {
		cells := rows.Eq(i).Find("td")
		if cells.Length() != 4 {
			t.Errorf("row %d td count = %d, want 4 (Last seen stays in DOM)", i, cells.Length())
		}
		if got := strings.TrimSpace(cells.Eq(1).Text()); got != wantClass[i] {
			t.Errorf("row %d Class = %q, want %q", i, got, wantClass[i])
		}
		if got := strings.TrimSpace(cells.Eq(3).Text()); got != wantSeen[i] {
			t.Errorf("row %d Last seen = %q, want %q", i, got, wantSeen[i])
		}
		if cls, _ := cells.Eq(3).Attr("class"); !strings.Contains(cls, "col-seen") {
			t.Errorf("row %d Last seen <td> class = %q, want col-seen", i, cls)
		}
		if cls, _ := cells.Eq(2).Attr("class"); !strings.Contains(cls, "num-c") {
			t.Errorf("row %d Sets <td> class = %q, want num-c", i, cls)
		}
	}
	if strings.Contains(rec.Body.String(), ">MAGE<") || strings.Contains(rec.Body.String(), ">WARLOCK<") {
		t.Error("/trainers still renders an all-caps class cell")
	}
	// The literal em dash remains available inside the counting drawer.
	if !strings.Contains(rec.Body.String(), "—") {
		t.Error("/trainers lost every em dash (drawer placeholder/empty EG services must stay)")
	}
	for _, css := range []string{
		".res-t .col-seen, .res-t .col-zone { display: none; }",
		".res-t .miss-txt { font-size: 12px; font-style: italic; color: #9aa0a8; }",
		".res-t .id-inline { font-family: ui-monospace",
	} {
		if !strings.Contains(rec.Body.String(), css) {
			t.Errorf("/trainers missing scoped CSS %q", css)
		}
	}
}

// TestS4ATrainersFilterOptionContract pins the exact option VALUE arrays (tier
// and zone, unchanged from the live index) and that numeric zone labels come
// from the held zone names (falling back to "Zone <id>" without a #).
func TestS4ATrainersFilterOptionContract(t *testing.T) {
	store := newDesignTrainerStore()
	// One extra trainer carries the exact live facet ids so the option list
	// matches production while area 12 stays the named label test.
	facet := map[int64]struct{}{}
	for _, id := range []int64{12, 85, 1497, 1519, 1537, 1637, 1638, 16593} {
		facet[id] = struct{}{}
	}
	store.membership[555] = facet
	rec := layerGet(handleTrainers, store, "/trainers")
	if rec.Code != http.StatusOK {
		t.Fatalf("/trainers status = %d, want 200", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())

	tierVals, tierLabels := []string{}, []string{}
	doc.Find(`form.bfilters select[name="tier"] option`).Each(func(_ int, o *goquery.Selection) {
		v, _ := o.Attr("value")
		tierVals = append(tierVals, v)
		tierLabels = append(tierLabels, strings.TrimSpace(o.Text()))
	})
	if got := strings.Join(tierVals, "|"); got != "|EG|EG+cjber|cjber" {
		t.Errorf("tier option values = %q, want |EG|EG+cjber|cjber", got)
	}
	for i, lab := range tierLabels {
		low := strings.ToLower(lab)
		if strings.Contains(low, "cjber") || strings.Contains(low, "eg ") || low == "eg" || strings.Contains(lab, "EG") {
			t.Errorf("tier option %d label leaks the internal tier token: %q", i, lab)
		}
	}
	if tierLabels[0] != "Any" {
		t.Errorf("tier Any label = %q, want Any", tierLabels[0])
	}
	for _, want := range []string{"Recorded services", "Both", "Class / profession lists"} {
		found := false
		for _, lab := range tierLabels {
			if strings.HasPrefix(lab, want) {
				found = true
			}
		}
		if !found {
			t.Errorf("tier labels missing %q: %v", want, tierLabels)
		}
	}

	zoneVals := []string{}
	zoneLabels := map[string]string{}
	doc.Find(`form.bfilters select[name="zone"] option`).Each(func(_ int, o *goquery.Selection) {
		v, _ := o.Attr("value")
		zoneVals = append(zoneVals, v)
		zoneLabels[v] = strings.TrimSpace(o.Text())
	})
	wantZones := "|unknown|12|85|1497|1519|1537|1637|1638|16593"
	if got := strings.Join(zoneVals, "|"); got != wantZones {
		t.Errorf("zone option values = %q, want %q", got, wantZones)
	}
	if zoneLabels[""] != "Any zone" {
		t.Errorf("zone empty option label = %q, want Any zone", zoneLabels[""])
	}
	if zoneLabels["unknown"] != "Unmapped positions" {
		t.Errorf("zone unknown option label = %q, want Unmapped positions", zoneLabels["unknown"])
	}
	if got := zoneLabels["12"]; got != "Elwynn Forest" {
		t.Errorf("zone 12 label = %q, want Elwynn Forest", got)
	}
	if got := zoneLabels["85"]; got != "Synthetic Zone 85" {
		t.Errorf("zone 85 label = %q, want Synthetic Zone 85", got)
	}
	// Areas with no held name fall back to "Zone <id>" (no hash).
	if got := zoneLabels["1497"]; got != "Zone 1497" {
		t.Errorf("zone 1497 fallback label = %q, want Zone 1497", got)
	}
	for v, lab := range zoneLabels {
		if strings.Contains(lab, "#") {
			t.Errorf("zone option value %q still renders a hash label: %q", v, lab)
		}
	}
	// ONE batched name lookup covering every facet id.
	if len(store.askedNames) != len(zoneVals)-2 {
		t.Errorf("zone name lookup asked for %d ids, want %d (one batched query)", len(store.askedNames), len(zoneVals)-2)
	}
	if len(store.askedNames) != 0 {
		seen := map[int64]bool{}
		for _, id := range store.askedNames {
			if seen[id] {
				t.Errorf("zone name lookup asked for id %d twice", id)
			}
			seen[id] = true
		}
	}
}

// TestS4ARaresIndexStructure pins the /rares index: exact four headers, the
// id-inline span, the unframed filter card, the mobile hide classes, and the
// untouched zone option values.
func TestS4ARaresIndexStructure(t *testing.T) {
	store := rareTestQuerier()
	store.zones = []RareZoneOption{{ID: "17", Name: "Durotar", Count: 60}, {ID: "215", Name: "Synthetic Zone 215", Count: 2}}
	rec := rareGet(store, "/rares")
	if rec.Code != http.StatusOK {
		t.Fatalf("/rares status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	var heads []string
	doc.Find("table.rare-index-table thead th").Each(func(_ int, s *goquery.Selection) {
		heads = append(heads, strings.TrimSpace(s.Text()))
	})
	if got := strings.Join(heads, "|"); got != "Name|Level|Zone|Spawn points" {
		t.Fatalf("rares headers = %q, want Name|Level|Zone|Spawn points", got)
	}
	if n := doc.Find("table.rare-index-table thead th.col-spawn").Length(); n != 1 {
		t.Errorf("Spawn points <th>.col-spawn count = %d, want 1", n)
	}
	if n := doc.Find("table.rare-index-table thead th.col-zone").Length(); n != 1 {
		t.Errorf("Zone <th>.col-zone count = %d, want 1", n)
	}
	if n := doc.Find("table.rare-index-table tbody tr td.col-spawn").Length(); n == 0 {
		t.Error("Spawn points <td>.col-spawn missing (must stay in DOM for mobile hide)")
	}
	if n := doc.Find("div.idx-wrap form.bfilters.bfilters-clean").Length(); n != 1 {
		t.Errorf("/rares filter card inside .idx-wrap count = %d, want 1", n)
	}
	row := doc.Find("table.rare-index-table tbody tr").First()
	cell := row.Find("td.li-name").First()
	if a := cell.Find("a").First(); a.Length() != 1 || !strings.HasPrefix(a.Text(), "[") {
		t.Errorf("/rares name cell link malformed: %q", cell.Text())
	}
	if got := strings.TrimSpace(cell.Find("span.id-inline").Text()); !strings.HasPrefix(got, "#") {
		t.Errorf("/rares id-inline span = %q, want #<id>", got)
	}
	var zoneVals []string
	doc.Find(`form.bfilters select[name="zone"] option`).Each(func(_ int, o *goquery.Selection) {
		v, _ := o.Attr("value")
		zoneVals = append(zoneVals, v)
	})
	if got := strings.Join(zoneVals, "|"); got != "|17|215" {
		t.Errorf("/rares zone option values = %q, want |17|215", got)
	}
	for _, css := range []string{
		".res-t .col-spawn { display: none; }",
		".res-t .spawn-c { text-align: right;",
	} {
		if !strings.Contains(body, css) {
			t.Errorf("/rares missing scoped CSS %q", css)
		}
	}
}

func TestTitleCaseClass(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"MAGE", "Mage"},
		{"WARLOCK", "Warlock"},
		{"  SHAMAN ", "Shaman"},
		{"Mage", "Mage"},
		{"Mage Trainer", "Mage Trainer"},
		{"M4GE", "M4GE"},
		{"", ""},
		{"   ", ""},
		{"ÉVOQUE", "ÉVOQUE"}, // non-ASCII is never rewritten
	} {
		if got := titleCaseClass(tc.in); got != tc.want {
			t.Errorf("titleCaseClass(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
