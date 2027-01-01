package itemsets

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/gatekit"
	"io"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/semtest"
	"github.com/jackc/pgx/v5/pgxpool"
)

// seedClassicDiffTestData installs the exact sample rows / metadata from the
// former classic_diff.json fixture (545-set partition counts 64/78/403) via
// the test-only provider hook. Values are the real artifact values.
func seedClassicDiffTestData(t *testing.T) func() {
	t.Helper()
	restore := SetClassicDiffTestDataForTest(&ClassicDiffTestData{
		Sets: []SetDiffInfo{
			{ID: 1968, Status: "new_in_forever", NameChanged: false, MembersChanged: false, BonusIDsChanged: false},
			{ID: 1, Status: "changed_vs_classic", NameChanged: false, MembersChanged: true, BonusIDsChanged: true},
			{ID: 241, Status: "changed_vs_classic", NameChanged: true, MembersChanged: true, BonusIDsChanged: true},
			{ID: 201, Status: "unchanged", NameChanged: false, MembersChanged: false, BonusIDsChanged: false},
		},
		Counts: map[string]int{"new_in_forever": 64, "changed_vs_classic": 78, "unchanged": 403, "total": 545},
		Meta: map[string]any{
			"live_build":         "1.60.1.71619",
			"era_build":          "1.15.9.71313",
			"live_sqlite_sha256": "88f9458ad57135b689a16581726707691df3765c88746840cf9923c7ee2314ad",
			"era_sqlite_sha256":  "5b30a7a688b51c736455f7c8b2cdf99ec10eb20f5330ce0209c0f158ff3fd595",
		},
	})
	t.Cleanup(restore)
	return restore
}

func TestEmbeddedClassicDiffPartitionAndDataBoundary(t *testing.T) {
	seedClassicDiffTestData(t)
	s := SetClassicDiffSummary()
	if s.NewInForever != 64 || s.ChangedVsClassic != 78 || s.Unchanged != 403 || s.Total != 545 {
		t.Fatalf("summary counts = %+v, want 64/78/403/545", s)
	}
	if s.NewInForever+s.ChangedVsClassic+s.Unchanged != s.Total {
		t.Fatalf("partition does not sum to total: %+v", s)
	}
	if s.LiveBuild != "1.60.1.71619" || s.EraBuild != "1.15.9.71313" {
		t.Fatalf("build pins = %q / %q", s.LiveBuild, s.EraBuild)
	}
	if len(s.LiveSQLiteSHA256) != 64 || len(s.EraSQLiteSHA256) != 64 {
		t.Fatalf("sha256 pin lengths = %d / %d", len(s.LiveSQLiteSHA256), len(s.EraSQLiteSHA256))
	}
	// Data-boundary check on the served summary + seeded rows: no Blizzard
	// text leaks into the classic-diff payload (full 545-row shape is
	// verified against PG in TestClassicDiffPGSidecar).
	summaryJSON, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{[]byte("Blessed Plate"), []byte("Arcanist"), []byte("Name_lang"), []byte("name_lang"), []byte("Gladiator")} {
		if bytes.Contains(summaryJSON, bad) {
			t.Errorf("classic diff summary contains forbidden text %q", bad)
		}
	}
	seeded := currentClassicDiffTestData()
	if seeded == nil {
		t.Fatal("classic diff test data not seeded")
	}
	for _, entry := range seeded.Sets {
		entryJSON, err := json.Marshal(entry)
		if err != nil {
			t.Fatal(err)
		}
		for _, bad := range [][]byte{[]byte("Blessed Plate"), []byte("Arcanist"), []byte("Name_lang"), []byte("name_lang"), []byte("Gladiator")} {
			if bytes.Contains(entryJSON, bad) {
				t.Errorf("classic diff summary contains forbidden text %q", bad)
			}
		}
		if entry.Status != "new_in_forever" && entry.Status != "changed_vs_classic" && entry.Status != "unchanged" {
			t.Errorf("unexpected status string %q", entry.Status)
		}
	}
}

func TestLookupSetClassicDiffSamples(t *testing.T) {
	seedClassicDiffTestData(t)
	if info, ok := LookupSetClassicDiff(1968); !ok || info.Status != "new_in_forever" || info.NameChanged || info.MembersChanged || info.BonusIDsChanged {
		t.Errorf("1968 = %+v ok=%v", info, ok)
	}
	if info, ok := LookupSetClassicDiff(1); !ok || info.Status != "changed_vs_classic" || !info.MembersChanged || !info.BonusIDsChanged || info.NameChanged {
		t.Errorf("1 = %+v ok=%v", info, ok)
	}
	if info, ok := LookupSetClassicDiff(241); !ok || info.Status != "changed_vs_classic" || !info.NameChanged {
		t.Errorf("241 = %+v ok=%v", info, ok)
	}
	if info, ok := LookupSetClassicDiff(201); !ok || info.Status != "unchanged" || info.NameChanged || info.MembersChanged || info.BonusIDsChanged {
		t.Errorf("201 = %+v ok=%v", info, ok)
	}
	if _, ok := LookupSetClassicDiff(999999999); ok {
		t.Error("unknown set ID should return ok=false")
	}
}

func TestSetDiffHTMLIndexAndDetailHermetic(t *testing.T) {
	seedClassicDiffTestData(t)
	rows := []oracle2.ItemSetBrowseRow{
		{ID: "1", Name: "The Gladiator", MemberCount: 5},
		{ID: "1968", Name: "Blessed Plate", MemberCount: 8},
		{ID: "201", Name: "Arcanist Regalia", MemberCount: 8},
	}
	q := &stubQuerier{
		meta:  oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 10},
		rows:  rows,
		total: int64(len(rows)),
	}
	do := func(target string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, target, nil).WithContext(WithQuerier(t.Context(), q))
		rec := httptest.NewRecorder()
		handleBrowse(rec, req)
		return rec
	}
	rec := do("/item-sets")
	if rec.Code != http.StatusOK {
		t.Fatalf("/item-sets status = %d", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	if got := doc.Find("select[name='set_diff'] option").Length(); got != 4 {
		t.Errorf("set_diff select options = %d, want 4", got)
	}
	if got := doc.Find(".set-diff-badge").Length(); got != 2 {
		t.Errorf("index .set-diff-badge count = %d, want 2 (new + changed, none on unchanged)", got)
	}
	if !strings.Contains(doc.Text(), "New in Forever (64)") || !strings.Contains(doc.Text(), "Changed vs Classic (78)") || !strings.Contains(doc.Text(), "Unchanged (403)") {
		t.Errorf("filter options missing exact partition counts: %s", doc.Find("form.bfilters").Text())
	}

	recF := do("/item-sets?set_diff=new_in_forever")
	if recF.Code != http.StatusOK {
		t.Fatalf("filtered status = %d body=%s", recF.Code, recF.Body.String())
	}
	docF := semtest.ParseHTML(t, recF.Body.String())
	if docF.Find("table tbody tr").Length() != 1 || docF.Find("a[href='/item-sets/1968']").Length() == 0 {
		t.Errorf("stub filtered rows wrong: %s", docF.Find("table tbody").Text())
	}
	if !strings.Contains(docF.Find(".rmeta").Text(), "of 1 results") {
		t.Errorf("filtered rmeta = %q", docF.Find(".rmeta").Text())
	}
	if bad := do("/item-sets?set_diff=bogus"); bad.Code != http.StatusBadRequest {
		t.Errorf("invalid set_diff HTML status = %d, want 400", bad.Code)
	}

	// Detail cards outside closed provenance drawers.
	for _, tc := range []struct {
		id     string
		status string
		want   string
	}{
		{"1968", "new_in_forever", "New in Forever"},
		{"1", "changed_vs_classic", "member items changed, bonus spell IDs changed"},
		{"201", "unchanged", "Same member items and bonus spell IDs as Classic Era (text-only bonus wording not compared)"},
	} {
		idNum, _ := strconv.Atoi(tc.id)
		recCopy := *newTestRec()
		recCopy.ID = tc.id
		dq := &stubQuerier{meta: q.meta, rec: &recCopy}
		drec := newDetailReq(t, "/item-sets/"+tc.id, dq)
		if drec.Code != http.StatusOK {
			t.Fatalf("detail %d status = %d", idNum, drec.Code)
		}
		ddoc := semtest.ParseHTML(t, drec.Body.String())
		card := ddoc.Find(".classic-diff-card")
		if card.Length() != 1 {
			t.Fatalf("detail %s .classic-diff-card count = %d", tc.id, card.Length())
		}
		if card.Closest("details").Length() != 0 {
			t.Errorf("detail %s comparison card inside closed drawer", tc.id)
		}
		if card.AttrOr("data-set-diff-status", "") != tc.status {
			t.Errorf("detail %s data-set-diff-status = %q", tc.id, card.AttrOr("data-set-diff-status", ""))
		}
		if !strings.Contains(card.Text(), tc.want) || !strings.Contains(card.Text(), "1.60.1.71619") || !strings.Contains(card.Text(), "1.15.9.71313") || !strings.Contains(card.Text(), "text-only bonus wording") {
			t.Errorf("detail %s card text missing expected copy: %s", tc.id, card.Text())
		}
	}
}

// TestItemSetClassicDiffLivePG exercises the full preview binary over live PG.
// Runs with NOTTHOTT_DSN set (skips cleanly when no DSN is configured).
func TestItemSetClassicDiffLivePG(t *testing.T) {
	if gatekit.LiveDSN() == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live item-set diff gate")
	}
	pool, err := pgxpool.New(context.Background(), gatekit.LiveDSN())
	if err != nil {
		t.Fatalf("live pool: %v", err)
	}
	prevPool := platform.DefaultPool()
	platform.SetDefaultPool(pool)
	t.Cleanup(func() {
		platform.SetDefaultPool(prevPool)
		pool.Close()
	})
	base := gatekit.StartServer(t)

	// Unfiltered API total must still be 545.
	st, unfiltered := gatekit.GetJSONStatus(t, base, "/api/v1/item-sets?page_size=50")
	if st != http.StatusOK {
		t.Fatalf("unfiltered API status = %d", st)
	}
	if got := int(unfiltered["total"].(float64)); got != 545 {
		t.Fatalf("unfiltered API total = %d, want 545", got)
	}
	urows := unfiltered["results"].([]any)
	if _, ok := urows[0].(map[string]any)["set_diff"]; !ok {
		t.Fatal("unfiltered API list row missing set_diff field")
	}

	// Filter totals & 100% page-ID membership checks against generator's own set.
	for _, tc := range []struct {
		status string
		want   int
	}{
		{"new_in_forever", 64},
		{"changed_vs_classic", 78},
		{"unchanged", 403},
	} {
		wantIDs := map[string]bool{}
		rawIDs, ok := SetClassicDiffIDs(tc.status)
		if !ok || len(rawIDs) != tc.want {
			t.Fatalf("SetClassicDiffIDs(%s) = %d ok=%v, want %d", tc.status, len(rawIDs), ok, tc.want)
		}
		for _, id := range rawIDs {
			wantIDs[id] = true
		}
		seen := map[string]bool{}
		pages := 1
		for p := 1; p <= pages; p++ {
			code, m := gatekit.GetJSONStatus(t, base, fmt.Sprintf("/api/v1/item-sets?set_diff=%s&page_size=100&page=%d", tc.status, p))
			if code != http.StatusOK {
				t.Fatalf("API ?set_diff=%s page=%d status = %d", tc.status, p, code)
			}
			if got := int(m["total"].(float64)); got != tc.want {
				t.Fatalf("API ?set_diff=%s total = %d, want %d", tc.status, got, tc.want)
			}
			if p == 1 {
				pages = int(m["pages"].(float64))
			}
			filters := m["filters"].(map[string]any)
			if filters["set_diff"] != tc.status {
				t.Errorf("filters echo = %#v, want set_diff=%s", filters, tc.status)
			}
			rows := m["results"].([]any)
			for _, raw := range rows {
				r := raw.(map[string]any)
				idStr := strconv.Itoa(int(r["id"].(float64)))
				if !wantIDs[idStr] {
					t.Fatalf("row ID %s not in %s set!", idStr, tc.status)
				}
				sd := r["set_diff"].(map[string]any)
				if sd["status"] != tc.status {
					t.Fatalf("row %s set_diff.status = %v", idStr, sd["status"])
				}
				seen[idStr] = true
			}
		}
		if len(seen) != tc.want {
			t.Errorf("collected unique IDs for %s = %d, want %d", tc.status, len(seen), tc.want)
		}

		// HTML parity: Showing ... of N total and page-1 count consistent.
		hcode, htmlBody := gatekit.RawGet(t, base, "/item-sets?set_diff="+tc.status)
		if hcode != http.StatusOK {
			t.Fatalf("HTML ?set_diff=%s status = %d", tc.status, hcode)
		}
		hdoc := semtest.ParseHTML(t, htmlBody)
		rmeta := hdoc.Find(".rmeta").Text()
		if !strings.Contains(rmeta, fmt.Sprintf("of %d results", tc.want)) {
			t.Errorf("HTML ?set_diff=%s rmeta = %q, want total %d", tc.status, rmeta, tc.want)
		}
	}

	// Page-1 HTML for new_in_forever: 50 rows and all 50 carry the badge.
	_, html64 := gatekit.RawGet(t, base, "/item-sets?set_diff=new_in_forever")
	d64 := semtest.ParseHTML(t, html64)
	if got := d64.Find("table tbody tr").Length(); got != 50 {
		t.Errorf("HTML ?set_diff=new_in_forever page 1 rows = %d, want 50", got)
	}
	if got := d64.Find(".set-diff-badge[data-set-diff='new_in_forever']").Length(); got != 50 {
		t.Errorf("HTML ?set_diff=new_in_forever badges = %d, want 50", got)
	}
	// Unfiltered index renders badges where status differs (set 1 is on page via q=Gladiator).
	_, htmlG := gatekit.RawGet(t, base, "/item-sets?q=Gladiator")
	dG := semtest.ParseHTML(t, htmlG)
	if dG.Find(".set-diff-badge").Length() == 0 || !strings.Contains(htmlG, "Changed vs Classic") {
		t.Error("unfiltered search index does not render Changed vs Classic badge")
	}
	// Select carries All sets + counts.
	if got := dG.Find("select[name='set_diff']").Length(); got != 1 {
		t.Errorf("set_diff select count = %d, want 1", got)
	}
	// Invalid set_diff -> 400 on both HTML and API.
	if code, _ := gatekit.RawGet(t, base, "/item-sets?set_diff=bogus"); code != http.StatusBadRequest {
		t.Errorf("HTML invalid set_diff status = %d, want 400", code)
	}
	if code, _ := gatekit.GetJSONStatus(t, base, "/api/v1/item-sets?set_diff=bogus"); code != http.StatusBadRequest {
		t.Errorf("API invalid set_diff status = %d, want 400", code)
	}

	// Six-set detail parity (522 = name_changed case; pure rename-only count is 0).
	summary := SetClassicDiffSummary()
	itemLinks := make(map[string]bool)
	for _, tc := range []struct {
		id     int64
		status string
	}{
		{1968, "new_in_forever"},
		{1969, "new_in_forever"},
		{1, "changed_vs_classic"},
		{241, "changed_vs_classic"},
		{201, "unchanged"},
		{522, "changed_vs_classic"},
	} {
		code, m := gatekit.GetJSONStatus(t, base, fmt.Sprintf("/api/v1/item-sets/%d", tc.id))
		if code != http.StatusOK {
			t.Fatalf("detail API %d status = %d", tc.id, code)
		}
		sd, ok := m["set_diff"].(map[string]any)
		if !ok {
			t.Fatalf("detail API %d missing set_diff object", tc.id)
		}
		info, _ := LookupSetClassicDiff(tc.id)
		if sd["status"] != info.Status || sd["status"] != tc.status ||
			sd["name_changed"] != info.NameChanged ||
			sd["members_changed"] != info.MembersChanged ||
			sd["bonus_ids_changed"] != info.BonusIDsChanged ||
			sd["live_build"] != summary.LiveBuild || sd["era_build"] != summary.EraBuild {
			t.Errorf("detail API %d set_diff mismatch: %#v vs %+v", tc.id, sd, info)
		}
		fields, ok := m["fields"].(map[string]any)
		if !ok {
			t.Fatalf("detail API %d missing fields", tc.id)
		}
		if _, ok := fields["members"]; !ok {
			t.Errorf("detail API %d missing fields.members", tc.id)
		}

		hcode, body := gatekit.RawGet(t, base, fmt.Sprintf("/item-sets/%d", tc.id))
		if hcode != http.StatusOK {
			t.Fatalf("detail HTML %d status = %d", tc.id, hcode)
		}
		doc := semtest.ParseHTML(t, body)
		card := doc.Find(".classic-diff-card")
		if card.Length() != 1 || card.AttrOr("data-set-diff-status", "") != info.Status {
			t.Fatalf("detail HTML %d card status mismatch", tc.id)
		}
		if card.Closest("details").Length() != 0 {
			t.Errorf("detail %d card is inside a closed details drawer", tc.id)
		}
		cardText := card.Text()
		summaryText := card.Find(".set-diff-summary").Text()
		switch info.Status {
		case "new_in_forever":
			if !strings.Contains(summaryText, "New in Forever") {
				t.Errorf("set %d summary = %q", tc.id, summaryText)
			}
		case "changed_vs_classic":
			var parts []string
			if info.MembersChanged {
				parts = append(parts, "member items changed")
			}
			if info.BonusIDsChanged {
				parts = append(parts, "bonus spell IDs changed")
			}
			if info.NameChanged {
				parts = append(parts, "name changed")
			}
			wantLine := "Changed vs Classic — " + strings.Join(parts, ", ")
			if summaryText != wantLine {
				t.Errorf("set %d summary = %q, want %q", tc.id, summaryText, wantLine)
			}
		case "unchanged":
			wantLine := "Same member items and bonus spell IDs as Classic Era (text-only bonus wording not compared)"
			if summaryText != wantLine {
				t.Errorf("set %d summary = %q, want %q", tc.id, summaryText, wantLine)
			}
		}
		for _, pin := range []string{summary.LiveBuild, summary.EraBuild, summary.LiveSQLiteSHA256, summary.EraSQLiteSHA256, "text-only bonus wording"} {
			if !strings.Contains(cardText, pin) {
				t.Errorf("set %d card missing pin/note %q", tc.id, pin)
			}
		}
		doc.Find("ul.results a[href^='/items/']").Each(func(_ int, s *goquery.Selection) {
			href, _ := s.Attr("href")
			if href != "" {
				itemLinks[href] = true
			}
		})
	}
	// Verify >=5 member /items/{id} links return 200.
	if len(itemLinks) < 5 {
		t.Fatalf("collected only %d member item links", len(itemLinks))
	}
	checked := 0
	for href := range itemLinks {
		code, _ := gatekit.RawGet(t, base, href)
		if code != http.StatusOK {
			t.Errorf("member link %s status = %d, want 200", href, code)
		}
		checked++
		if checked >= 5 {
			break
		}
	}

	// Warm latency p95 over >=40 measured requests (<100ms budget).
	measureP95 := func(path string) float64 {
		client := &http.Client{Timeout: 5 * time.Second}
		for i := 0; i < 5; i++ {
			resp, err := client.Get(base + path)
			if err != nil {
				t.Fatalf("warmup %s: %v", path, err)
			}
			resp.Body.Close()
		}
		var samples []float64
		for i := 0; i < 50; i++ {
			start := time.Now()
			resp, err := client.Get(base + path)
			if err != nil {
				t.Fatalf("measure %s: %v", path, err)
			}
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			samples = append(samples, float64(time.Since(start).Nanoseconds())/1e6)
		}
		sort.Float64s(samples)
		p95 := samples[int(math.Ceil(0.95*float64(len(samples))))-1]
		return p95
	}
	htmlP95 := measureP95("/item-sets")
	apiP95 := measureP95("/api/v1/item-sets")
	t.Logf("warm p95: /item-sets HTML = %.2f ms, /api/v1/item-sets = %.2f ms", htmlP95, apiP95)
	if htmlP95 >= 100 || apiP95 >= 100 {
		t.Errorf("p95 budget exceeded: HTML=%.2f ms API=%.2f ms (want both <100 ms)", htmlP95, apiP95)
	}
}
