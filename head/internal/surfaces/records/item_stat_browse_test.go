package records_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/semtest"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
)

type statBrowseQuerier struct {
	stubQuerier
	lastFilter oracle2.BrowseFilter
	lastKind   string
	calls      int
	err        error
}

func (q *statBrowseQuerier) QueryBrowseRecords(_ context.Context, kind string, f oracle2.BrowseFilter) (oracle2.BrowseResult, error) {
	q.lastKind = kind
	q.lastFilter = f
	q.calls++
	if q.err != nil {
		return oracle2.BrowseResult{}, q.err
	}
	return oracle2.BrowseResult{
		Rows:     []oracle2.BrowseRow{{ID: "19019", Name: "Thunderfury"}, {ID: "821", Name: "Riverpaw Leather Vest"}},
		Total:    6138,
		Page:     f.Page,
		PageSize: f.PageSize,
	}, nil
}

func statHTMLRouter(q records.Querier) http.Handler {
	base := platform.NewRouter(nil, records.Routes())
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base.ServeHTTP(w, r.WithContext(records.WithQuerier(r.Context(), q)))
	})
}

func TestItemStatBrowseHTMLHermetic(t *testing.T) {
	t.Run("unfiltered omits stat filter", func(t *testing.T) {
		q := &statBrowseQuerier{}
		rec := httptest.NewRecorder()
		statHTMLRouter(q).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/items", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if q.lastFilter.StatTypeID != 0 || q.lastFilter.StatToken != "" {
			t.Errorf("unfiltered StatTypeID = %d token %q", q.lastFilter.StatTypeID, q.lastFilter.StatToken)
		}
		doc := semtest.ParseHTML(t, rec.Body.String())
		sel := doc.Find(`form.bfilters select[name="stat"]`)
		if sel.Length() != 1 {
			t.Fatalf("select[name=stat] count = %d, want 1", sel.Length())
		}
		if got := strings.TrimSpace(sel.Find(`option[value=""]`).First().Text()); got != "All stats" {
			t.Errorf("default stat option = %q, want All stats", got)
		}
		if sel.Find(`option[selected]`).Length() != 0 {
			t.Errorf("no specific stat option should be selected on unfiltered /items")
		}
	})

	t.Run("stat token canonicalized selected and preserved in pagination", func(t *testing.T) {
		q := &statBrowseQuerier{}
		rec := httptest.NewRecorder()
		target := "/items?stat=StAmInA&stat_min=5&quality=3&q=thunder&slot=13&class=4&required_level_min=40"
		statHTMLRouter(q).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
		}
		f := q.lastFilter
		if q.lastKind != "item" || f.StatToken != "stamina" || f.StatTypeID != 7 || f.StatMin != 5 {
			t.Fatalf("BrowseFilter stat fields = token %q id %d min %d", f.StatToken, f.StatTypeID, f.StatMin)
		}
		// Combined class/quality/slot/q filters pass through queryItemBrowseRecords fields.
		if f.Quality != "3" || f.Slot != "13" || f.Query != "thunder" || f.Class != "4" || f.RequiredLevelMin == nil || *f.RequiredLevelMin != 40 {
			t.Errorf("combined item filters not forwarded: %+v", f)
		}
		doc := semtest.ParseHTML(t, rec.Body.String())
		sel := doc.Find(`form.bfilters select[name="stat"]`)
		if !sel.Find(`option[value="stamina"]`).Is(`[selected]`) {
			t.Errorf("stamina option should have selected attribute")
		}
		if got := doc.Find(`form.bfilters input[name="stat_min"]`).Length(); got != 0 {
			t.Errorf("stat_min number input count = %d (stat select alone is the form control; stat_min query param still works)", got)
		}
		next := doc.Find(`nav.pager a[rel="next"]`).First().AttrOr("href", "")
		u, err := url.Parse(next)
		if err != nil {
			t.Fatalf("parse next href %q: %v", next, err)
		}
		qv := u.Query()
		for k, want := range map[string]string{
			"stat": "stamina", "stat_min": "5", "quality": "3", "q": "thunder", "slot": "13",
			"class": "4", "required_level_min": "40", "page": "2",
		} {
			if got := qv.Get(k); got != want {
				t.Errorf("next href %q query %s = %q, want %q", next, k, got, want)
			}
		}
	})

	t.Run("default stat_min is 1 when omitted", func(t *testing.T) {
		q := &statBrowseQuerier{}
		rec := httptest.NewRecorder()
		statHTMLRouter(q).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/items?stat=crit", nil))
		if rec.Code != http.StatusOK || q.lastFilter.StatTypeID != 32 || q.lastFilter.StatMin != 1 || q.lastFilter.StatToken != "crit" {
			t.Fatalf("crit status=%d filter=%+v", rec.Code, q.lastFilter)
		}
	})

	t.Run("invalid stat params return 400 before query", func(t *testing.T) {
		for _, bad := range []string{
			"/items?stat=banana",
			"/items?stat_min=5",
			"/items?stat=stamina&stat_min=0",
			"/items?stat=stamina&stat_min=-2",
			"/items?stat=stamina&stat_min=abc",
		} {
			q := &statBrowseQuerier{}
			rec := httptest.NewRecorder()
			statHTMLRouter(q).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, bad, nil))
			if rec.Code != http.StatusBadRequest {
				t.Errorf("GET %s status = %d, want 400", bad, rec.Code)
			}
			if q.calls != 0 {
				t.Errorf("GET %s queried DB on invalid params", bad)
			}
		}
	})

	t.Run("missing sidecar returns clean 503 not 500", func(t *testing.T) {
		q := &statBrowseQuerier{err: oracle2.ErrItemStatsSidecarMissing}
		rec := httptest.NewRecorder()
		statHTMLRouter(q).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/items?stat=stamina", nil))
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "item_stats sidecar not loaded") {
			t.Errorf("503 body = %q", rec.Body.String())
		}
	})
}
