package apiv1

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

type overflowGuardStore struct {
	*fixtureStore
}

func (s *overflowGuardStore) Browse(ctx context.Context, kind string, f oracle2.BrowseFilter) (oracle2.BrowseResult, error) {
	if platform.PageOffsetOverflows(f.Page, f.PageSize) {
		return oracle2.BrowseResult{}, errors.New("ERROR: OFFSET must not be negative (SQLSTATE 2201X)")
	}
	return s.fixtureStore.Browse(ctx, kind, f)
}

func (s *overflowGuardStore) VendorsIndex(ctx context.Context, page, pageSize int) ([]oracle2.VendorIndexRow, int64, error) {
	if platform.PageOffsetOverflows(page, pageSize) {
		return nil, 0, errors.New("ERROR: OFFSET must not be negative (SQLSTATE 2201X)")
	}
	return []oracle2.VendorIndexRow{
		{NPCID: 10, EntriesCount: 4, DistinctItems: 3, Layer: "world:eglink"},
	}, 68, nil
}

func (s *overflowGuardStore) EntityExists(ctx context.Context, kind, entityID string) (bool, error) {
	if kind == "faction" && entityID == "72" {
		return true, nil
	}
	return s.fixtureStore.EntityExists(ctx, kind, entityID)
}

func (s *overflowGuardStore) FactionQuests(ctx context.Context, factionID int64) ([]oracle2.FactionQuestRow, error) {
	if factionID == 72 {
		title := "Test Quest"
		return []oracle2.FactionQuestRow{{ID: 5, Title: &title}}, nil
	}
	return s.fixtureStore.FactionQuests(ctx, factionID)
}

func (s *overflowGuardStore) ReputationFactions(ctx context.Context) ([]oracle2.ReputationFactionRow, error) {
	name := "Stormwind"
	return []oracle2.ReputationFactionRow{{ID: 72, Name: &name, RepQuestCount: 1}}, nil
}

func (s *overflowGuardStore) QuestReputationRows(ctx context.Context) ([]oracle2.QuestReputationRow, error) {
	title := "Test Rep Quest"
	return []oracle2.QuestReputationRow{{ID: 5, Title: &title}}, nil
}

func TestAPIV1MaxInt64PaginationSafe(t *testing.T) {
	store := &overflowGuardStore{fixtureStore: newFixtureStore()}
	router := platform.NewRouter(nil, Routes())
	serve := func(target string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req = req.WithContext(WithStore(req.Context(), store))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	maxStr := "9223372036854775807"
	for _, ep := range []string{"/api/v1/items?page=" + maxStr, "/api/v1/quests?page=" + maxStr} {
		rec := serve(ep)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("GET %s status = %d, want 404 (body: %s)", ep, rec.Code, rec.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("GET %s invalid JSON: %v", ep, err)
		}
		if body["error"] != "page_not_found" {
			t.Errorf("GET %s error = %v, want page_not_found", ep, body["error"])
		}
	}

	// /api/v1/vendors?page=MaxInt64 preserves 200 empty-rows contract instead of 503 database unavailable.
	vrec := serve("/api/v1/vendors?page=" + maxStr)
	if vrec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/vendors?page=MaxInt64 status = %d, want 200 (body: %s)", vrec.Code, vrec.Body.String())
	}
	var vbody map[string]any
	if err := json.Unmarshal(vrec.Body.Bytes(), &vbody); err != nil {
		t.Fatalf("vendors invalid JSON: %v", err)
	}
	if rows, _ := vbody["rows"].([]any); len(rows) != 0 {
		t.Errorf("vendors MaxInt64 rows len = %d, want 0", len(rows))
	}
	if got := int64(vbody["total"].(float64)); got != 68 {
		t.Errorf("vendors MaxInt64 total = %d, want 68", got)
	}

	// /api/v1/factions/72/quests?page=MaxInt64 does not panic on negative slice index.
	fqrec := serve("/api/v1/factions/72/quests?page=" + maxStr)
	if fqrec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/factions/72/quests?page=MaxInt64 status = %d, want 200 (body: %s)", fqrec.Code, fqrec.Body.String())
	}
	var fqbody map[string]any
	if err := json.Unmarshal(fqrec.Body.Bytes(), &fqbody); err != nil {
		t.Fatalf("faction quests invalid JSON: %v", err)
	}
	if rows, _ := fqbody["rows"].([]any); len(rows) != 0 {
		t.Errorf("faction quests MaxInt64 rows len = %d, want 0", len(rows))
	}

	// /api/v1/trainers?page=MaxInt64 never panics (returns 200 with empty rows when layer present, or 503 unavailable when absent).
	trec := serve("/api/v1/trainers?page=" + maxStr)
	if trec.Code != http.StatusOK && trec.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /api/v1/trainers?page=MaxInt64 status = %d, want 200 or 503 (body: %s)", trec.Code, trec.Body.String())
	}
	if trec.Code == http.StatusOK {
		var tbody map[string]any
		dec := json.NewDecoder(bytes.NewReader(trec.Body.Bytes()))
		dec.UseNumber()
		if err := dec.Decode(&tbody); err != nil {
			t.Fatalf("trainers invalid JSON: %v", err)
		}
		if rows, _ := tbody["rows"].([]any); len(rows) != 0 {
			t.Errorf("trainers MaxInt64 rows len = %d, want 0", len(rows))
		}
		if got, ok := tbody["page"].(json.Number); !ok || got.String() != maxStr {
			t.Errorf("trainers MaxInt64 page = %v, want %s", tbody["page"], maxStr)
		}
	}

	// /api/v1/reputation (both view=factions and view=quests) preserves 200 empty-rows + page echo at page=99999 and MaxInt64.
	for _, repCase := range []struct {
		target string
		wantP  string
	}{
		{"/api/v1/reputation?page=99999", "99999"},
		{"/api/v1/reputation?view=quests&page=99999", "99999"},
		{"/api/v1/reputation?page=" + maxStr, maxStr},
		{"/api/v1/reputation?view=quests&page=" + maxStr, maxStr},
	} {
		rrec := serve(repCase.target)
		if rrec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200 (body: %s)", repCase.target, rrec.Code, rrec.Body.String())
		}
		var rbody map[string]any
		dec := json.NewDecoder(bytes.NewReader(rrec.Body.Bytes()))
		dec.UseNumber()
		if err := dec.Decode(&rbody); err != nil {
			t.Fatalf("GET %s invalid JSON: %v", repCase.target, err)
		}
		if rows, _ := rbody["rows"].([]any); len(rows) != 0 {
			t.Errorf("GET %s rows len = %d, want 0", repCase.target, len(rows))
		}
		if got, ok := rbody["page"].(json.Number); !ok || got.String() != repCase.wantP {
			t.Errorf("GET %s page = %v, want %s", repCase.target, rbody["page"], repCase.wantP)
		}
	}
}
