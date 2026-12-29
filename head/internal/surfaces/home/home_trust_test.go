package home

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestHomeTrustCopy(t *testing.T) {
	q := mockQuerier{
		counts: map[string]int64{
			"quest":  6362,
			"item":   27165,
			"npc":    15816,
			"object": 14716,
			"talent": 432,
		},
		talentCount: derivedTalentCount,
		meta: oracle2.BuildMeta{
			TargetBuild:    "1.60.1.71619",
			StatementCount: 348239,
		},
	}

	mw := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(WithQuerier(r.Context(), q)))
		})
	}

	h := platform.NewRouterWithPinger(okPinger{}, mw, Routes())

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}

	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	trust := doc.Find("p.home-trust")
	if trust.Length() != 1 {
		t.Fatalf("p.home-trust count = %d, want exactly 1", trust.Length())
	}

	text := strings.Join(strings.Fields(trust.Text()), " ")
	wantTrust := "No ads, no third-party scripts, no trackers, no news feed. Deterministic answers — never written by an AI. Data from the pinned WoW Forever client build."
	if text != wantTrust {
		t.Errorf("p.home-trust text = %q, want exact %q", text, wantTrust)
	}

	cls, _ := trust.Attr("class")
	if !strings.Contains(cls, "text-xs") {
		t.Errorf("p.home-trust class %q missing text-xs", cls)
	}
	if strings.Contains(cls, "11px") {
		t.Errorf("p.home-trust class %q must not contain 11px", cls)
	}

	// Position: immediately after p.srchint and before section.kinds.
	srchintIdx := strings.Index(body, `class="srchint`)
	trustIdx := strings.Index(body, `class="home-trust`)
	kindsIdx := strings.Index(body, `<section class="kinds`)
	if srchintIdx < 0 || trustIdx < 0 || kindsIdx < 0 || !(srchintIdx < trustIdx && trustIdx < kindsIdx) {
		t.Errorf("p.home-trust position order invalid: srchint=%d trust=%d kinds=%d", srchintIdx, trustIdx, kindsIdx)
	}

	// Global text-[11px] count unchanged vs baseline without p.home-trust.
	baseCount := strings.Count(body, "text-[11px]")
	start := strings.Index(body, `<p class="home-trust`)
	endRel := strings.Index(body[start:], "</p>")
	if start < 0 || endRel < 0 {
		t.Fatalf("could not isolate p.home-trust element in body")
	}
	withoutTrust := body[:start] + body[start+endRel+len("</p>"):]
	if got := strings.Count(withoutTrust, "text-[11px]"); got != baseCount {
		t.Errorf("text-[11px] count changed by p.home-trust: with=%d without=%d", baseCount, got)
	}

	counts := semtest.MeasureHTML(body)
	if err := semtest.CheckBudget(counts, 235, 0); err != nil {
		t.Fatalf("home density budget failed: %v (counts=%+v)", err, counts)
	}
	t.Logf("trust copy verified; home density counts: %+v; text-[11px] count=%d", counts, baseCount)
}
