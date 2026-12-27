package reputation

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/go-chi/chi/v5"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

type factionDetailQuerier struct {
	*stubRepQuerier
	detail *oracle2.FactionDetail
}

func (q *factionDetailQuerier) QueryFactionDetail(context.Context, string) (*oracle2.FactionDetail, error) {
	return q.detail, nil
}

func runFactionReq(q Querier, id string) *httptest.ResponseRecorder {
	router := chi.NewRouter()
	router.Get("/factions/{id}", handleFaction)
	req := httptest.NewRequest(http.MethodGet, "/factions/"+id, nil)
	req = req.WithContext(WithQuerier(req.Context(), q))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestFactionPageTooltipAttrsAndScript(t *testing.T) {
	itemName := "Thunderfury, Blessed Blade of the Windseeker"
	lvl := int64(12)
	q := &factionDetailQuerier{
		stubRepQuerier: &stubRepQuerier{
			meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 863001},
		},
		detail: &oracle2.FactionDetail{
			ID:           72,
			Name:         "Stormwind",
			ParentID:     469,
			ParentName:   "Alliance",
			ParentExists: true,
			Fields: []oracle2.FieldRow{
				{Property: "name", ValueJSON: `"Stormwind"`, Layer: "client_db2"},
				{Property: "parent_name", ValueJSON: `"Alliance"`, Layer: "client_db2"},
			},
			Quests: []oracle2.RepQuestRow{
				{ID: 61, Title: "Shipment to Stormwind", Level: &lvl, Amount: 250, InClient: true},
				{ID: 167, Title: "Oh Brother. . .", Level: &lvl, Amount: 150, InClient: true},
			},
			ItemLinks: []oracle2.FactionItemLink{
				{ID: 19019, Name: &itemName},
			},
			RepQuestCount: 2,
			RepPairCount:  2,
		},
	}

	rec := runFactionReq(q, "72")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /factions/72 status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()

	const wantScript = `<script src="/embed/tooltips.js" defer>`
	if got := strings.Count(body, wantScript); got != 1 {
		t.Errorf("count(%q) = %d, want 1", wantScript, got)
	}

	doc := semtest.ParseHTML(t, body)
	if got := doc.Find(`script[src="/embed/tooltips.js"]`).Length(); got != 1 {
		t.Errorf(`script[src="/embed/tooltips.js"] count = %d, want 1`, got)
	}

	supportedRe := regexp.MustCompile(`^/(npcs|quests|objects|spells|items)/(\d+)$`)
	kindMap := map[string]string{
		"npcs":    "npc",
		"quests":  "quest",
		"objects": "object",
		"spells":  "spell",
		"items":   "item",
	}

	seenSupported := make(map[string]string)
	sawFactionLink := false
	doc.Find("main a[href]").Each(func(_ int, a *goquery.Selection) {
		href, _ := a.Attr("href")
		dn, hasDN := a.Attr("data-notthott")
		if m := supportedRe.FindStringSubmatch(href); m != nil {
			want := kindMap[m[1]] + ":" + m[2]
			if !hasDN || dn != want {
				t.Errorf("supported link %q has data-notthott=(%v, %q), want %q", href, hasDN, dn, want)
			}
			if _, hasTitle := a.Attr("title"); hasTitle {
				t.Errorf("supported link %q must not have native title= alongside data-notthott", href)
			}
			seenSupported[href] = dn
		} else {
			if hasDN {
				t.Errorf("unsupported link %q must not have data-notthott (got %q)", href, dn)
			}
			if strings.HasPrefix(href, "/factions/") {
				sawFactionLink = true
			}
		}
	})

	if !sawFactionLink {
		t.Error("expected /factions/469 parent link in <main> to verify unsupported link exclusion")
	}
	wantSupported := map[string]string{
		"/quests/61":   "quest:61",
		"/quests/167":  "quest:167",
		"/items/19019": "item:19019",
	}
	if len(seenSupported) != len(wantSupported) {
		t.Fatalf("seenSupported = %v, want %v", seenSupported, wantSupported)
	}
	for href, want := range wantSupported {
		if seenSupported[href] != want {
			t.Errorf("seenSupported[%q] = %q, want %q", href, seenSupported[href], want)
		}
	}
}

func TestFactionHTMXPartialsHaveNoTooltipScript(t *testing.T) {
	q := &stubRepQuerier{
		meta:    oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 863001},
		faction: oracle2.FactionRow{ID: 72, Name: "Stormwind", RepQuestCount: 700},
		total:   120,
	}

	for _, tc := range []struct {
		target   string
		wantCode int
	}{
		{"/reputation", http.StatusOK},
		{"/reputation?page=99999", http.StatusNotFound},
	} {
		rec := repRun(q, tc.target, true)
		if rec.Code != tc.wantCode {
			t.Fatalf("HX GET %s status = %d, want %d", tc.target, rec.Code, tc.wantCode)
		}
		body := rec.Body.String()
		if strings.Contains(body, "/embed/tooltips.js") || strings.Contains(body, "<script") {
			t.Errorf("HX partial %s must not contain <script> or /embed/tooltips.js", tc.target)
		}
		doc := semtest.ParseHTML(t, body)
		if got := doc.Find("[data-notthott]").Length(); got != 0 {
			t.Errorf("HX partial %s [data-notthott] count = %d, want 0 (faction links are unsupported)", tc.target, got)
		}
	}
}

func TestTooltipSpecFromHref(t *testing.T) {
	cases := []struct {
		href string
		want string
	}{
		{"/quests/61", "quest:61"},
		{"/items/19019", "item:19019"},
		{"/npcs/643", "npc:643"},
		{"/spells/133", "spell:133"},
		{"/objects/1234", "object:1234"},
		{"/factions/72", ""},
		{"/zones/12", ""},
		{"/quests/", ""},
		{"/quests/abc", ""},
		{"", ""},
	}
	for _, tc := range cases {
		if got := tooltipSpecFromHref(tc.href); got != tc.want {
			t.Errorf("tooltipSpecFromHref(%q) = %q, want %q", tc.href, got, tc.want)
		}
	}
}
