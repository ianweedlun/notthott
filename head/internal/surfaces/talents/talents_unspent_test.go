package talents

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestPlannerSSRUnspent(t *testing.T) {
	const fire26 = "26:5,30:5,34:5,27:3,28:2,31:3,29:1,1141:2"
	const frost25 = "37:4,1649:3,70:2,38:3,73:5,63:3,69:1,66:2,64:2"
	for _, route := range []string{"/talents/mage", "/talents/41"} {
		for _, tc := range []struct {
			name, query    string
			spent, unspent int
		}{
			{"fresh", "", 0, 51},
			{"seeded", "?b=" + fire26 + ",37:3", 29, 22},
			{"full", "?b=" + fire26 + "," + frost25, 51, 0},
		} {
			t.Run(route+"/"+tc.name, func(t *testing.T) {
				rec := doSlug(t, route+tc.query, newPlannerStub())
				if rec.Code != http.StatusOK {
					t.Fatalf("GET %s: status = %d, want 200", route+tc.query, rec.Code)
				}
				doc := semtest.ParseHTML(t, rec.Body.String())
				if got := doc.Find("[data-total-spent]").Text(); got != strconv.Itoa(tc.spent) {
					t.Errorf("Points = %q, want %d", got, tc.spent)
				}
				if got := doc.Find("[data-cap-label]").Text(); got != "51" {
					t.Errorf("cap = %q, want 51", got)
				}
				unspent := doc.Find("[data-available-points]")
				if got := unspent.Text(); unspent.Length() != 1 || got != strconv.Itoa(tc.unspent) {
					t.Errorf("[data-available-points] = %q (count %d), want one value %d", got, unspent.Length(), tc.unspent)
				}
				if got := strings.TrimSpace(unspent.Parent().Text()); got != "Unspent: "+strconv.Itoa(tc.unspent) {
					t.Errorf("status label/value = %q, want Unspent: %d", got, tc.unspent)
				}
			})
		}
	}
}

func TestPlannerSSRUnspentClampsOverspend(t *testing.T) {
	// The HTTP validator prevents overspend; exercise the display guard directly.
	var html strings.Builder
	if err := ClassPlannerPanel(ClassViewModel{TotalSpent: 52}).Render(context.Background(), &html); err != nil {
		t.Fatal(err)
	}
	doc := semtest.ParseHTML(t, html.String())
	if got := doc.Find("[data-available-points]").Text(); got != "0" {
		t.Errorf("unspent with 52 spent = %q, want 0", got)
	}
}
