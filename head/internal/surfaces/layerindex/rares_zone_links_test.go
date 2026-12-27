package layerindex

import (
	"net/http"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestRareDetailZoneLinks(t *testing.T) {
	for _, tc := range []struct {
		name, zoneID, zoneName, zoneText, zoneHref string
	}{
		{"resolved", "12", "Elwynn Forest", "[Elwynn Forest]", "/zones/12"},
		{"empty ID", "", "Elwynn Forest", "Elwynn Forest", ""},
		{"zero ID", "0", "Elwynn Forest", "Elwynn Forest", ""},
		{"missing name", "12", "", "Not recorded", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			points := []RarePoint{{Map: 12, AreaZoneName: "Elwynn Forest"}, {Map: 9999}, {Map: 0}}
			store := &fakeRareQuerier{details: map[int64]*RareDetailData{
				100: {ID: 100, Name: "Test rare", ZoneID: tc.zoneID, ZoneName: tc.zoneName, Points: points},
			}}
			rec := rareGet(store, "/rares/100")
			if rec.Code != http.StatusOK {
				t.Fatalf("/rares/100 status = %d, want 200", rec.Code)
			}
			doc := semtest.ParseHTML(t, rec.Body.String())
			if n := doc.Find(`a[href="/zones/0"], a[href="/zones/"]`).Length(); n != 0 {
				t.Errorf("found %d empty or zero zone links", n)
			}
			zone := doc.Find(`.rare-fields-table tr[data-field="zone"] td`)
			if got := zone.Text(); got != tc.zoneText {
				t.Errorf("Zone text = %q, want %q", got, tc.zoneText)
			}
			if tc.zoneHref == "" {
				if zone.Find("a").Length() != 0 {
					t.Error("Zone fallback contains a link")
				}
			} else if zone.Find("a").Length() != 1 || zone.Find(`a.link.link-hover[data-zone-link]`).AttrOr("href", "") != tc.zoneHref {
				t.Errorf("Zone cell missing marked link to %q", tc.zoneHref)
			}
			rows := doc.Find("table.rare-points-table[data-rare-points] tr.rare-point-row[data-point-row]")
			if rows.Length() != len(points) {
				t.Fatalf("spawn rows = %d, want %d", rows.Length(), len(points))
			}
			for i, want := range []string{"[Elwynn Forest]", "9999", "0"} {
				cells := rows.Eq(i).ChildrenFiltered("td")
				if cells.Length() != 5 {
					t.Fatalf("point %d cells = %d, want 5", i+1, cells.Length())
				}
				area := cells.Eq(4)
				if got := area.Text(); got != want {
					t.Errorf("point %d Area text = %q, want %q", i+1, got, want)
				}
				if i == 0 {
					if area.Find("a").Length() != 1 || area.Find(`a.link.link-hover[data-area-zone-link]`).AttrOr("href", "") != "/zones/12" {
						t.Error("resolved Area cell missing marked link to /zones/12")
					}
				} else if area.Find("a").Length() != 0 {
					t.Errorf("point %d Area fallback contains a link", i+1)
				}
			}
		})
	}
}
