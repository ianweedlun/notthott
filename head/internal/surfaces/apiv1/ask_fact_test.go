package apiv1

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/surfaces/ask"
)

func newAskFactFixtureStore() *fixtureStore {
	d := newFixtureData()
	d.quests[5] = &fixtureRecord{
		kind: "quest",
		id:   5,
		name: "Jitters' Growling Gut",
		fields: map[string]any{
			"title":          "Jitters' Growling Gut",
			"level":          int64(20),
			"zone_name":      "Duskwood",
			"objective_text": "Speak with Chef Grual in Darkshire.",
			"givers": []any{
				map[string]any{"id": float64(288), "kind": "npc"},
			},
		},
	}
	d.quests[93] = &fixtureRecord{
		kind: "quest",
		id:   93,
		name: "Dusky Crab Cakes",
		fields: map[string]any{
			"title":          "Dusky Crab Cakes",
			"level":          int64(20),
			"zone_name":      "Duskwood",
			"objective_text": "Collect 6 Gooey Spider Legs for Chef Grual in Darkshire.",
			"givers": []any{
				map[string]any{"id": float64(272), "kind": "npc"},
			},
		},
	}
	d.npcs[288] = &fixtureRecord{
		kind: "npc",
		id:   288,
		name: "Jitters",
		fields: map[string]any{
			"name":      "Jitters",
			"level":     []any{float64(25), float64(25)},
			"zone_name": "Duskwood",
		},
	}
	d.npcs[272] = &fixtureRecord{
		kind: "npc",
		id:   272,
		name: "Chef Grual",
		fields: map[string]any{
			"name":      "Chef Grual",
			"level":     []any{float64(30), float64(30)},
			"zone_name": "Duskwood",
			"subname":   "Quest Giver",
		},
	}
	d.objects[16398] = &fixtureRecord{
		kind: "object",
		id:   16398,
		name: "Defias Cannon",
		fields: map[string]any{
			"name":      "Defias Cannon",
			"zone_id":   int64(40),
			"zone_name": "Westfall",
			"type":      int64(10),
		},
	}
	return &fixtureStore{d: d}
}

func TestAskFactProjectionQuestNPCObject(t *testing.T) {
	store := newAskFactFixtureStore()

	cases := []struct {
		name       string
		query      string
		wantIntent string
		wantStatus string
		wantMain   []string
		wantBody   []string
		wantTrace  []string
	}{
		{
			name:       "quest 5 giver",
			query:      "who gives quest 5",
			wantIntent: "quest.givers",
			wantStatus: "answered",
			wantMain:   []string{"Pick up Jitters' Growling Gut from Jitters (#288)"},
			wantBody:   []string{"Jitters' Growling Gut", "quest #5", "Jitters (#288)"},
			wantTrace:  []string{"quest · 5", "build · "},
		},
		{
			name:       "quest 93 summary",
			query:      "Tell me about quest 93.",
			wantIntent: "quest.fact",
			wantStatus: "answered",
			wantMain:   []string{"Dusky Crab Cakes", "Level 20", "Duskwood", "npc #272"},
			wantBody:   []string{"Dusky Crab Cakes", "quest 93"},
			wantTrace:  []string{"quest · 93"},
		},
		{
			name:       "quest 5 level",
			query:      "What is the level of quest 5?",
			wantIntent: "quest.fact",
			wantStatus: "answered",
			wantMain:   []string{"Level 20"},
			wantBody:   []string{"Jitters' Growling Gut", "quest 5"},
			wantTrace:  []string{"quest · 5", "fields · level"},
		},
		{
			name:       "npc 272 level",
			query:      "what is the level of NPC 272",
			wantIntent: "npc.fact",
			wantStatus: "answered",
			wantMain:   []string{"Level 30"},
			wantBody:   []string{"Chef Grual", "npc 272"},
			wantTrace:  []string{"npc · 272", "fields · level"},
		},
		{
			name:       "npc 272 summary",
			query:      "Tell me about NPC 272.",
			wantIntent: "npc.fact",
			wantStatus: "answered",
			wantMain:   []string{"Chef Grual", "Level 30", "Duskwood", "Quest Giver"},
			wantBody:   []string{"Chef Grual", "npc 272"},
			wantTrace:  []string{"npc · 272"},
		},
		{
			name:       "object 16398 type",
			query:      "what is the type of object 16398",
			wantIntent: "object.fact",
			wantStatus: "answered",
			wantMain:   []string{"Type 10"},
			wantBody:   []string{"Defias Cannon", "object 16398"},
			wantTrace:  []string{"object · 16398", "fields · type"},
		},
		{
			name:       "object 16398 summary",
			query:      "Tell me about object 16398.",
			wantIntent: "object.fact",
			wantStatus: "answered",
			wantMain:   []string{"Defias Cannon", "Westfall", "Type 10"},
			wantBody:   []string{"Defias Cannon", "object 16398"},
			wantTrace:  []string{"object · 16398"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, body, _ := doRouter(t, store, Config{}, "/api/v1/ask?"+tc.query)
			requireStatus(t, code, http.StatusOK, tc.query)
			validateSchema(t, body, "AskResult")
			requireString(t, body, "status", tc.wantStatus)
			requireString(t, body, "intent", tc.wantIntent)

			mainStr, _ := body["main"].(string)
			if strings.Contains(mainStr, "no content for the requested fields") {
				t.Fatalf("%s: false missing-data answer in main: %q", tc.query, mainStr)
			}
			for _, sub := range tc.wantMain {
				if !strings.Contains(mainStr, sub) {
					t.Errorf("%s: main = %q, want substring %q", tc.query, mainStr, sub)
				}
			}

			bodyStr, _ := body["body"].(string)
			for _, sub := range tc.wantBody {
				if !strings.Contains(bodyStr, sub) {
					t.Errorf("%s: body = %q, want substring %q", tc.query, bodyStr, sub)
				}
			}

			traceRaw, _ := body["trace"].([]any)
			traceJoined := make([]string, 0, len(traceRaw))
			for _, item := range traceRaw {
				if s, ok := item.(string); ok {
					traceJoined = append(traceJoined, s)
				}
			}
			traceText := strings.Join(traceJoined, "\n")
			for _, sub := range tc.wantTrace {
				if !strings.Contains(traceText, sub) {
					t.Errorf("%s: trace %v missing %q", tc.query, traceJoined, sub)
				}
			}
		})
	}
}

func TestAskFactHTMLAndJSONParityForQuestNPCObject(t *testing.T) {
	store := newAskFactFixtureStore()
	htmlHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.WithContext(ask.WithStore(r.Context(), store.AskStore(r.Context())))
		ask.Routes()[0].Handler(w, r)
	})

	for _, tc := range []struct {
		query     string
		wantField string
	}{
		{"who gives quest 5", "givers"},
		{"what is the level of NPC 272", "level"},
		{"what is the type of object 16398", "type"},
	} {
		code, body, _ := doRouter(t, store, Config{}, "/api/v1/ask?"+tc.query)
		requireStatus(t, code, http.StatusOK, tc.query)
		requireString(t, body, "status", "answered")
		mainStr, _ := body["main"].(string)
		if strings.Contains(mainStr, "no content for the requested fields") {
			t.Fatalf("%s: JSON main falsely claims no content: %q", tc.query, mainStr)
		}

		req := httptest.NewRequest(http.MethodGet, "/ask?q="+strings.ReplaceAll(tc.query, " ", "+"), nil)
		req.Header.Set("HX-Request", "true")
		rec := httptest.NewRecorder()
		htmlHandler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: HTML /ask status = %d", tc.query, rec.Code)
		}
		htmlBody := rec.Body.String()
		if !strings.Contains(htmlBody, tc.wantField) {
			t.Errorf("%s: HTML /ask missing field %q", tc.query, tc.wantField)
		}
	}
}
