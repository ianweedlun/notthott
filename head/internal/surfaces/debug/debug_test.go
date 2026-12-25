package debug_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/debug"
)

type stubStore struct {
	pingErr error
	rows    []oracle2.FieldRow
}

func (s *stubStore) Ping(ctx context.Context) error {
	return s.pingErr
}

func (s *stubStore) QueryFieldProvenance(ctx context.Context, kind, entityID string) ([]oracle2.FieldRow, error) {
	return s.rows, nil
}

func newTestRouter(store *stubStore) http.Handler {
	return platform.NewRouterWithPinger(store, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(debug.WithFieldQuerier(r.Context(), store)))
		})
	}, debug.Routes())
}

func TestHealthOKAndMethodNotAllowed(t *testing.T) {
	router := newTestRouter(&stubStore{})
	for _, path := range []string{"/health", "/healthz"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s: expected 200, got %d", path, rec.Code)
		}
		var payload map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("%s: invalid json: %v", path, err)
		}
		if payload["status"] != "ok" || payload["db"] != "ok" {
			t.Fatalf("%s: unexpected payload: %+v", path, payload)
		}
	}

	postReq := httptest.NewRequest(http.MethodPost, "/health", nil)
	postRec := httptest.NewRecorder()
	router.ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /health: expected 405, got %d", postRec.Code)
	}
}

func TestHealthDBError(t *testing.T) {
	router := newTestRouter(&stubStore{pingErr: errors.New("connection refused")})
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", rec.Code)
	}
}

func TestDebugFieldsValidation(t *testing.T) {
	router := newTestRouter(&stubStore{})
	for _, url := range []string{"/debug/fields", "/debug/fields?kind=quest", "/debug/fields?id=5"} {
		req := httptest.NewRequest(http.MethodGet, url, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: expected 400, got %d", url, rec.Code)
		}
	}
}

func TestDebugFieldsRendersRows(t *testing.T) {
	store := &stubStore{
		rows: []oracle2.FieldRow{
			{
				Kind:           "quest",
				EntityID:       "5",
				Property:       "reputation_rewards",
				ValueJSON:      `"[[47,6.25],[54,6.25],[69,6.25],[72,25],[469,6.25]]"`,
				Rank:           "normal",
				Layer:          "client",
				Source:         "world:questie",
				TargetBuild:    "1.60.1.71619",
				StatementCount: 2,
				AllStatements:  `normal:client="[[47,6.25],[54,6.25],[69,6.25],[72,25],[469,6.25]]" | normal:world:polestar="[[72,25]]"`,
			},
			{
				Kind:           "quest",
				EntityID:       "5",
				Property:       "title",
				ValueJSON:      `"Jitters' Growling Gut"`,
				Rank:           "normal",
				Layer:          "client",
				Source:         "world:questie",
				TargetBuild:    "1.60.1.71619",
				StatementCount: 1,
				AllStatements:  `normal:client="Jitters' Growling Gut"`,
			},
		},
	}
	router := newTestRouter(store)
	req := httptest.NewRequest(http.MethodGet, "/debug/fields?kind=quest&id=5", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	doc, err := goquery.NewDocumentFromReader(rec.Body)
	if err != nil {
		t.Fatalf("goquery parse: %v", err)
	}
	if h1 := strings.TrimSpace(doc.Find("h1").Text()); h1 != "Entity quest:5" {
		t.Fatalf("unexpected h1: %q", h1)
	}
	trs := doc.Find("table.debug-fields tbody tr")
	if trs.Length() != 2 {
		t.Fatalf("expected 2 rows, got %d", trs.Length())
	}
	firstAll := strings.TrimSpace(trs.Eq(0).Find("td.all-stmts").Text())
	if !strings.Contains(firstAll, "world:polestar") || !strings.Contains(firstAll, "[[72,25]]") {
		t.Fatalf("expected conflict evidence in all_statements, got %q", firstAll)
	}
	secondProp := strings.TrimSpace(trs.Eq(1).Find("td.prop").Text())
	secondVal := strings.TrimSpace(trs.Eq(1).Find("td.val").Text())
	if secondProp != "title" || !strings.Contains(secondVal, "Jitters' Growling Gut") {
		t.Fatalf("unexpected second row: prop=%q val=%q", secondProp, secondVal)
	}
}

func TestDebugFieldsEmptyState(t *testing.T) {
	router := newTestRouter(&stubStore{rows: nil})
	req := httptest.NewRequest(http.MethodGet, "/debug/fields?kind=quest&id=999999", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	doc, err := goquery.NewDocumentFromReader(rec.Body)
	if err != nil {
		t.Fatalf("goquery parse: %v", err)
	}
	if doc.Find("p.empty-state").Length() != 1 {
		t.Fatalf("expected .empty-state paragraph")
	}
	if doc.Find("table.debug-fields").Length() != 0 {
		t.Fatalf("did not expect table on empty state")
	}
}

func TestLivePGDebugFields(t *testing.T) {
	dsn := platform.DefaultDSN()
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN / DATABASE_URL not set; skipping live PG test")
	}
	ctx := context.Background()
	pool, err := platform.OpenPool(ctx, dsn)
	if err != nil {
		t.Fatalf("OpenPool: %v", err)
	}
	defer pool.Close()

	router := platform.NewRouter(pool, debug.Routes())

	hReq := httptest.NewRequest(http.MethodGet, "/health", nil)
	hRec := httptest.NewRecorder()
	router.ServeHTTP(hRec, hReq)
	if hRec.Code != http.StatusOK {
		t.Fatalf("/health expected 200, got %d: %s", hRec.Code, hRec.Body.String())
	}

	req := httptest.NewRequest(http.MethodGet, "/debug/fields?kind=quest&id=5", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("/debug/fields expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	doc, err := goquery.NewDocumentFromReader(rec.Body)
	if err != nil {
		t.Fatalf("goquery parse: %v", err)
	}
	trs := doc.Find("table.debug-fields tbody tr")
	if trs.Length() < 10 {
		t.Fatalf("expected >= 10 provenance rows for quest 5, got %d", trs.Length())
	}
	bodyText := doc.Find("table.debug-fields").Text()
	if !strings.Contains(bodyText, "Jitters' Growling Gut") {
		t.Fatalf("expected quest 5 title in rendered table")
	}
	if !strings.Contains(bodyText, `normal:world:polestar="[[72,25]]"`) {
		t.Fatalf("expected quest 5 conflict evidence with actual other_value in rendered table")
	}
}
