package ask

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/askengine"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

type stubStore struct{}

func (s stubStore) QueryAreaText(ctx context.Context, text string) (*askengine.Response, error) {
	return nil, nil
}

func (stubStore) BuildMeta(_ context.Context) string { return "1.60.1.71619" }
func (stubStore) GetRecord(_ context.Context, kind string, id int64) (*askengine.RecordData, error) {
	if kind == "item" && id == 19019 {
		return &askengine.RecordData{
			Kind: "item", ID: 19019, Name: "Thunderfury, Blessed Blade of the Windseeker", Build: "1.60.1.71619",
			Provenance: []string{"client (1.60.1.71619)"},
			Fields:     map[string]any{"name": "Thunderfury, Blessed Blade of the Windseeker", "item_level": int64(80)},
		}, nil
	}
	return nil, nil
}
func (stubStore) SearchRecordsByName(_ context.Context, _, _ string) ([]askengine.RecordData, error) {
	return nil, nil
}
func (stubStore) AllNames(_ context.Context, _ string) ([]askengine.Candidate, error) {
	return nil, nil
}
func (stubStore) RankItems(_ context.Context, _ askengine.RankRequest) (*askengine.RankResult, error) {
	return nil, askengine.ErrLayerUnavailable
}
func (stubStore) QueryArea(_ context.Context, _ askengine.AreaRequest) (*askengine.ViewPayload, string, string, error) {
	return nil, "", "", askengine.ErrLayerUnavailable
}
func (stubStore) QueryDungeonLevel(_ context.Context, _ string) (*askengine.Response, error) {
	return nil, askengine.ErrLayerUnavailable
}
func (stubStore) QueryDungeonTopic(_ context.Context, _, _ string) (*askengine.Response, error) {
	return nil, askengine.ErrLayerUnavailable
}
func (stubStore) QueryItemSet(_ context.Context, _ string) (*askengine.Response, error) {
	return nil, askengine.ErrLayerUnavailable
}
func (stubStore) QueryItemSources(_ context.Context, _ *askengine.RecordData) (*askengine.Response, error) {
	return nil, askengine.ErrLayerUnavailable
}
func (stubStore) QueryVendorsSoldBy(_ context.Context, _ *askengine.RecordData) (*askengine.Response, error) {
	return nil, askengine.ErrLayerUnavailable
}
func (stubStore) QueryTrainersTaughtBy(_ context.Context, _ *askengine.RecordData) (*askengine.Response, error) {
	return nil, askengine.ErrLayerUnavailable
}
func (stubStore) QueryReputation(_ context.Context, _ string) (*askengine.Response, error) {
	return nil, askengine.ErrLayerUnavailable
}
func (stubStore) QueryRareNPCs(_ context.Context, _ string) (*askengine.Response, error) {
	return nil, askengine.ErrLayerUnavailable
}
func (stubStore) QueryFlightRoute(_ context.Context, _, _ string) (*askengine.Response, error) {
	return nil, askengine.ErrLayerUnavailable
}
func (stubStore) QueryQuestChain(_ context.Context, _ string) (*askengine.Response, error) {
	return nil, askengine.ErrLayerUnavailable
}
func (stubStore) QueryMapLocate(_ context.Context, _ string) (*askengine.Response, error) {
	return nil, askengine.ErrLayerUnavailable
}
func (stubStore) QueryDiff(_ context.Context, _ string) (*askengine.Response, error) {
	return nil, askengine.ErrLayerUnavailable
}

func TestAskSurfaceOffline(t *testing.T) {
	router := platform.NewRouter(nil, Routes())
	req := httptest.NewRequest(http.MethodGet, "/ask?q=What+is+the+item+level+of+item+19019%3F", nil)
	req = req.WithContext(WithStore(req.Context(), stubStore{}))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(rec.Body.String()))
	if err != nil {
		t.Fatalf("parse html: %v", err)
	}
	if doc.Find("form[action='/ask']").Length() == 0 {
		t.Fatal("missing JS-off GET form")
	}
	if got := doc.Find("a[href='/items/19019']").First().Text(); got != "[Thunderfury, Blessed Blade of the Windseeker]" {
		t.Fatalf("expected bracket link, got %q", got)
	}
	if !strings.Contains(rec.Body.String(), "1.60.1.71619") {
		t.Fatal("expected build provenance trace")
	}

	// HX fragment request
	hxReq := httptest.NewRequest(http.MethodGet, "/ask?q=What+is+the+item+level+of+item+19019%3F", nil)
	hxReq.Header.Set("HX-Request", "true")
	hxReq = hxReq.WithContext(WithStore(hxReq.Context(), stubStore{}))
	hxRec := httptest.NewRecorder()
	router.ServeHTTP(hxRec, hxReq)
	if hxRec.Code != http.StatusOK || strings.Contains(hxRec.Body.String(), "<!DOCTYPE html>") {
		t.Fatalf("unexpected HX fragment response: code=%d", hxRec.Code)
	}
}

func TestAskSurfaceReputationCapnoteAndCandidatesOffline(t *testing.T) {
	// RED-4: renderReputationView must emit .capnote when Truncated or ConflictsTruncated is true.
	total := 700
	ct := 609
	view := &askengine.ViewPayload{
		Kind:               "reputation",
		ServedLayer:        "world:questie",
		Availability:       "partial",
		TotalMatch:         &total,
		Cap:                500,
		Truncated:          true,
		Faction:            &askengine.ViewRepFaction{ID: 72, Name: "Stormwind"},
		Rows:               []map[string]any{{"quest_id": int64(5), "quest_title": "Quest 5", "amount": 25, "layer": "world:questie", "agreed": true, "conflict": false}},
		CapConflict:        200,
		ConflictsTotal:     &ct,
		ConflictsTruncated: true,
		Conflicts:          []map[string]any{{"quest_id": int64(6), "quest_title": "Quest 6", "chosen_layer": "world:questie", "chosen_amount": 75, "other_layer": "world:polestar", "other_amount": 150}},
	}
	htmlOut := renderReputationView(view)
	if !strings.Contains(htmlOut, `<div class="capnote">Showing first 1 of 700 quest rows`) {
		t.Fatalf("missing quest rows capnote in: %s", htmlOut)
	}
	if !strings.Contains(htmlOut, `<div class="capnote">Showing first 1 of 609 per-faction amount disagreements`) {
		t.Fatalf("missing conflicts capnote in: %s", htmlOut)
	}

	// RED-2: AskResult candidate fallback must never render "(name not available)" even if Name is empty.
	vm := AskViewModel{
		HasResult: true,
		Resp: askengine.Response{
			Status: "ambiguous",
			Intent: "reputation",
			Candidates: []askengine.Candidate{
				{Kind: "reputation", ID: 47, Name: "Ironforge", Href: "/factions/47"},
				{Kind: "reputation", ID: 917, Name: "", Href: "/factions/917"},
			},
		},
	}
	var buf strings.Builder
	if err := AskResult(vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render AskResult: %v", err)
	}
	rendered := buf.String()
	if strings.Contains(rendered, "name not available") {
		t.Fatalf("unexpected (name not available) in candidate HTML: %s", rendered)
	}
	if !strings.Contains(rendered, `href="/factions/47"`) || !strings.Contains(rendered, "[Ironforge]") {
		t.Fatalf("expected /factions/47 [Ironforge] link, got: %s", rendered)
	}
}

func TestAskSurfaceLivePG(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG ask surface test")
	}
	ctx := context.Background()
	pool, err := platform.OpenPool(ctx, dsn)
	if err != nil {
		t.Fatalf("connect pg: %v", err)
	}
	defer pool.Close()

	router := platform.NewRouter(pool, Routes())
	req := httptest.NewRequest(http.MethodGet, "/ask?q=Tell+me+about+quest+93.", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "[Dusky Crab Cakes]") {
		t.Fatal("expected [Dusky Crab Cakes] bracket link in live /ask response")
	}
}
