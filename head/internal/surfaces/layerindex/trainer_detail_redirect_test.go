package layerindex

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func trainerDetailRequestWithID(id string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/trainers/"+id, nil)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", id)
	// Deliberately attach NO database pool: the 301 redirect must be pure HTTP.
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}

func TestTrainerDetailHandlerRedirects301ToNPCWithoutDB(t *testing.T) {
	for _, tc := range []struct {
		id       string
		wantLoc  string
		wantName string
	}{
		{"460", "/npcs/460", "Alamar Grimm"},
		{"1430", "/npcs/1430", ""},
		{"11031", "/npcs/11031", ""},
	} {
		t.Run("redirect_"+tc.id+"_"+tc.wantName, func(t *testing.T) {
			req := trainerDetailRequestWithID(tc.id)
			if pool := platform.PoolFromContext(req.Context()); pool != nil {
				t.Fatalf("test request unexpectedly carries a DB pool: %v", pool)
			}
			rec := httptest.NewRecorder()
			handleTrainerDetail(rec, req)
			if rec.Code != http.StatusMovedPermanently {
				t.Fatalf("GET /trainers/%s status = %d, want 301; body=%s", tc.id, rec.Code, rec.Body.String())
			}
			if got := rec.Header().Get("Location"); got != tc.wantLoc {
				t.Errorf("GET /trainers/%s Location = %q, want %q", tc.id, got, tc.wantLoc)
			}
		})
	}

	for _, badID := range []string{"abc", "0", "-1"} {
		t.Run("invalid_"+badID, func(t *testing.T) {
			req := trainerDetailRequestWithID(badID)
			if pool := platform.PoolFromContext(req.Context()); pool != nil {
				t.Fatalf("test request unexpectedly carries a DB pool: %v", pool)
			}
			rec := httptest.NewRecorder()
			handleTrainerDetail(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("GET /trainers/%s status = %d, want 400 (must not redirect)", badID, rec.Code)
			}
			if loc := rec.Header().Get("Location"); loc != "" {
				t.Errorf("GET /trainers/%s unexpected redirect Location %q on 400", badID, loc)
			}
			if !strings.Contains(rec.Body.String(), "Invalid trainer ID.") {
				t.Errorf("GET /trainers/%s 400 body = %q, want Invalid trainer ID.", badID, rec.Body.String())
			}
		})
	}

	patterns := map[string]bool{}
	for _, rt := range Routes() {
		patterns[rt.Method+" "+rt.Pattern] = true
		if strings.HasPrefix(rt.Pattern, "/vendors/") {
			t.Errorf("layerindex must not register a /vendors/ detail route: %s %s", rt.Method, rt.Pattern)
		}
	}
	for _, want := range []string{"GET /trainers/{id}", "GET /trainers", "GET /trainers/in_place"} {
		if !patterns[want] {
			t.Errorf("Routes() missing %s", want)
		}
	}
}

func TestTrainerBrowseRowsAndCanonicalTargetsUseNPCPages(t *testing.T) {
	rows := []oracle2.TrainerIndexAPIRow{
		{NPCID: 198, Name: strp("Alamar Grimm")},
		{NPCID: 223, Name: strp("Tomas")},
		{NPCID: 927, Name: strp("Brother Wilhelm")},
	}
	vm := newVM("trainers", "Trainers", "Trainer", []string{"Class", "Sets", "Last seen"}, nil, "", "", int64(len(rows)), 1, 60)
	appendTrainerRows(&vm, rows)

	if len(vm.Rows) != len(rows) {
		t.Fatalf("appendTrainerRows produced %d rows, want %d", len(vm.Rows), len(rows))
	}
	for i, r := range rows {
		wantHref := "/npcs/" + strconv.FormatInt(r.NPCID, 10)
		if vm.Rows[i].Href != wantHref {
			t.Errorf("row %d Href = %q, want %q", i, vm.Rows[i].Href, wantHref)
		}
	}

	var fullBuf strings.Builder
	if err := LayerPage(vm).Render(context.Background(), &fullBuf); err != nil {
		t.Fatalf("render LayerPage: %v", err)
	}
	fullDoc := semtest.ParseHTML(t, fullBuf.String())
	fullRows := fullDoc.Find("table.sources-table tbody tr")
	if fullRows.Length() != len(rows) {
		t.Fatalf("full page tbody rows = %d, want %d", fullRows.Length(), len(rows))
	}
	for i, r := range rows {
		firstCell := fullRows.Eq(i).Find("td").First()
		links := firstCell.Find("a")
		if links.Length() != 1 {
			t.Fatalf("row %d first cell links = %d, want 1", i, links.Length())
		}
		wantHref := "/npcs/" + strconv.FormatInt(r.NPCID, 10)
		if got := links.AttrOr("href", ""); got != wantHref {
			t.Errorf("row %d first cell link href = %q, want %q", i, got, wantHref)
		}
		wantText := "[" + *r.Name + "]"
		if got := links.Text(); got != wantText {
			t.Errorf("row %d first cell link text = %q, want bracketed %q", i, got, wantText)
		}
		if got := links.AttrOr("data-notthott", ""); got != "npc:"+strconv.FormatInt(r.NPCID, 10) {
			t.Errorf("row %d npc link data-notthott = %q, want npc:%d", i, got, r.NPCID)
		}
	}

	if got := fullRows.Eq(0).Find(`a[href="/npcs/198"]`).Length(); got != 1 {
		t.Errorf(`a[href="/npcs/198"] count = %d, want 1`, got)
	}
}
