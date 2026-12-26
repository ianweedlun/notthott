package records_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
)

func fetchChainQCheckHTML(t *testing.T, q *questChainFixtureQuerier, id string) (int, string) {
	t.Helper()
	base := platform.NewRouter(nil, records.Routes())
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base.ServeHTTP(w, r.WithContext(records.WithQuerier(r.Context(), q)))
	})
	req := httptest.NewRequest(http.MethodGet, "/quests/"+id, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	body, _ := io.ReadAll(rec.Result().Body)
	return rec.Code, string(body)
}

func TestChainQuestChecklistSectionRenderedHTML(t *testing.T) {
	q := buildQuestChainFixtureQuerier()
	// Self-link from 4242 back to 4242 must not duplicate current quest row.
	for i := range q.stmts {
		if q.stmts[i].Kind == "quest_relation" {
			q.stmts[i].ValueJSON = strings.Replace(q.stmts[i].ValueJSON,
				`{"relation_type":"in_group_with","related_quest_id":201}`,
				`{"relation_type":"in_group_with","related_quest_id":201},{"relation_type":"next_in_chain","related_quest_id":4242}`, 1)
		}
	}

	code, html := fetchChainQCheckHTML(t, q, "4242")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatalf("parse html: %v", err)
	}

	sec := doc.Find(`section[data-section="chain-quest-checklist"]`)
	if sec.Length() != 1 {
		t.Fatalf("chain-quest-checklist section count = %d, want 1", sec.Length())
	}
	if strings.Index(html, `data-section="chain-quest-checklist"`) < strings.Index(html, `data-section="quest-chain"`) {
		t.Errorf("checklist section must appear after quest-chain section")
	}
	if !strings.Contains(sec.Text(), "stored on this device only") {
		t.Errorf("missing exact 'stored on this device only' literal")
	}
	if sec.Find("h2").Text() != "Chain checklist" {
		t.Errorf("h2 text = %q", sec.Find("h2").Text())
	}
	if sec.Find(`button#guide-clear`).Length() != 1 {
		t.Errorf("missing button#guide-clear")
	}
	if sec.Find("noscript").Length() != 1 || sec.Find("script").Length() != 1 {
		t.Errorf("expected noscript and inline script inside section")
	}
	if !strings.Contains(html, "notthott.questcheck.v1") || !strings.Contains(html, "__notthottChainCheckBound") {
		t.Errorf("inline script missing shared localStorage key or guard")
	}
	if sec.Find("table tbody").Length() != 1 {
		t.Errorf("missing table/tbody inside section")
	}

	boxes := sec.Find(`input[data-chain-quest-check]`)
	wantIDs := []string{"4242", "93", "163", "164", "201"}
	if boxes.Length() != len(wantIDs) {
		t.Fatalf("checkbox count = %d, want %d", boxes.Length(), len(wantIDs))
	}
	for i, id := range wantIDs {
		b := boxes.Eq(i)
		if b.AttrOr("data-chain-quest-check", "") != id {
			t.Errorf("box[%d] id = %s, want %s", i, b.AttrOr("data-chain-quest-check", ""), id)
		}
		if _, ok := b.Attr("disabled"); !ok {
			t.Errorf("box %s should render SSR disabled", id)
		}
		row := sec.Find(`tr[data-chain-check-row="` + id + `"]`)
		if row.Length() != 1 {
			t.Fatalf("row for %s missing", id)
		}
		a := row.Find(`a[href="/quests/` + id + `"]`)
		if a.Length() != 1 {
			t.Errorf("row %s missing matching /quests link", id)
		}
	}
	if strings.TrimSpace(sec.Find(`[data-chain-check-count]`).Text()) != "0 of 5 ticked" {
		t.Errorf("counter text = %q, want '0 of 5 ticked'", sec.Find(`[data-chain-check-count]`).Text())
	}

	// Pre-existing quest-chain links unchanged (including the 4242 self-link quest-chain itself renders).
	chainLinks := doc.Find(`section[data-section="quest-chain"] a[href^="/quests/"]`)
	if chainLinks.Length() != 5 {
		t.Errorf("quest-chain link count changed: got %d want 5", chainLinks.Length())
	}
}

func TestChainQuestChecklistIsolatedQuestHonestCaption(t *testing.T) {
	code, html := fetchChainQCheckHTML(t, buildQuestChainFixtureQuerier(), "4243")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(html))
	sec := doc.Find(`section[data-section="chain-quest-checklist"]`)
	if sec.Find(`input[data-chain-quest-check]`).Length() != 1 {
		t.Fatalf("isolated quest should list current quest itself once")
	}
	if !strings.Contains(sec.Text(), "Checklist covers this quest (no chain links in held layers)") {
		t.Errorf("missing isolated quest honest caption")
	}
}

func TestChainQuestChecklistEscapesXSSInChainTitle(t *testing.T) {
	q := buildQuestChainFixtureQuerier()
	for i := range q.stmts {
		if q.stmts[i].Kind == "quest" && q.stmts[i].EntityID == "93" && q.stmts[i].Property == "title" {
			q.stmts[i].ValueJSON = `"<script>alert(1)</script>"`
		}
	}
	code, html := fetchChainQCheckHTML(t, q, "4242")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if strings.Contains(html, "<script>alert(1)</script>") {
		t.Fatalf("XSS title rendered unescaped!")
	}
	if !strings.Contains(html, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Errorf("expected escaped XSS title in HTML output")
	}
}
