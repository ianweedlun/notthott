package askengine

import (
	"context"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestDisambiguateExactZonesByQuests(t *testing.T) {
	t.Run("one quest-bearing candidate", func(t *testing.T) {
		chosen, discarded, ok := disambiguateExactZonesByQuests(
			[]int64{12, 16510},
			map[int64]int{12: 36, 16510: 0},
		)
		if !ok || chosen != 12 || !reflect.DeepEqual(discarded, []int64{16510}) {
			t.Fatalf("got chosen=%d discarded=%v ok=%v; want 12 [16510] true", chosen, discarded, ok)
		}
		note := formatDisambiguatedZoneNote(areaZone{ID: 12, Name: "Elwynn Forest"}, 36, discarded)
		if !strings.Contains(note, "zone 12") || !strings.Contains(note, "Elwynn Forest") || !strings.Contains(note, "36 quests") || !strings.Contains(note, "16510") || !strings.Contains(note, "0 quests") {
			t.Fatalf("unexpected note: %q", note)
		}
	})

	t.Run("multiple zero-quest duplicates", func(t *testing.T) {
		chosen, discarded, ok := disambiguateExactZonesByQuests(
			[]int64{12, 16118, 16510},
			map[int64]int{12: 36},
		)
		if !ok || chosen != 12 || !reflect.DeepEqual(discarded, []int64{16118, 16510}) {
			t.Fatalf("got chosen=%d discarded=%v ok=%v; want 12 [16118 16510] true", chosen, discarded, ok)
		}
		note := formatDisambiguatedZoneNote(areaZone{ID: 12, Name: "Elwynn Forest"}, 36, discarded)
		if !strings.Contains(note, "16118, 16510") {
			t.Fatalf("expected both discarded IDs in note, got %q", note)
		}
	})

	t.Run("zero quest-bearing candidates stays ambiguous", func(t *testing.T) {
		chosen, discarded, ok := disambiguateExactZonesByQuests(
			[]int64{18, 16521},
			map[int64]int{18: 0, 16521: 0},
		)
		if ok || chosen != 0 || discarded != nil {
			t.Fatalf("expected ok=false, got chosen=%d discarded=%v ok=%v", chosen, discarded, ok)
		}
	})

	t.Run("multiple quest-bearing candidates stays ambiguous", func(t *testing.T) {
		chosen, discarded, ok := disambiguateExactZonesByQuests(
			[]int64{19, 1977},
			map[int64]int{19: 1, 1977: 85},
		)
		if ok || chosen != 0 || discarded != nil {
			t.Fatalf("expected ok=false, got chosen=%d discarded=%v ok=%v", chosen, discarded, ok)
		}
	})
}

func TestAreaHeadlineDisclosesNote(t *testing.T) {
	total := 36
	resp := Response{
		Status: "answered",
		Intent: "area",
		View: &ViewPayload{
			Kind:       "area",
			Zone:       &ViewZone{ID: 12, Name: "Elwynn Forest"},
			TotalMatch: &total,
			Note:       "Resolved exact zone name to zone 12 (Elwynn Forest, 36 quests); excluded zero-quest duplicate zone 16510 (0 quests)",
		},
	}
	main, body := Headline(resp)
	if main != "36 quests in Elwynn Forest" {
		t.Fatalf("unexpected main: %q", main)
	}
	if !strings.Contains(body, "zone 12") || !strings.Contains(body, "16510") || !strings.Contains(body, "0 quests") {
		t.Fatalf("expected body to disclose chosen zone 12 and excluded zero-quest duplicate 16510, got %q", body)
	}
}

func TestAreaExactZoneDisambiguationLivePG(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG area disambiguation test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect pg: %v", err)
	}
	defer pool.Close()
	store := NewOracle2Store(pool)

	positives := []struct {
		query       string
		ctrlQuery   string
		wantZoneID  int64
		wantCount   int
		excludedIDs []string
	}{
		{
			query:       "which quests start in Elwynn Forest",
			ctrlQuery:   "which quests start in zone 12",
			wantZoneID:  12,
			wantCount:   36,
			excludedIDs: []string{"16510"},
		},
		{
			query:       "which quests start in Westfall",
			ctrlQuery:   "which quests start in zone 40",
			wantZoneID:  40,
			wantCount:   35,
			excludedIDs: []string{"206"},
		},
		{
			query:       "which quests start in Stormwind City",
			ctrlQuery:   "which quests start in zone 1519",
			wantZoneID:  1519,
			wantCount:   77,
			excludedIDs: []string{"16509"},
		},
	}

	for _, tc := range positives {
		resp := Ask(ctx, store, tc.query, nil)
		if resp.Status != "answered" || resp.Intent != "area" {
			t.Fatalf("%q: want answered/area, got %s/%s (reason=%q)", tc.query, resp.Status, resp.Intent, resp.Reason)
		}
		if resp.View == nil || resp.View.Zone == nil || resp.View.Zone.ID != tc.wantZoneID {
			t.Fatalf("%q: want zone %d, got %+v", tc.query, tc.wantZoneID, resp.View)
		}
		if resp.View.TotalMatch == nil || *resp.View.TotalMatch != tc.wantCount {
			t.Fatalf("%q: want total_matching=%d, got %v", tc.query, tc.wantCount, resp.View.TotalMatch)
		}
		if len(resp.View.ZoneCandidates) != 0 {
			t.Fatalf("%q: expected empty zone_candidates on resolved answer, got %+v", tc.query, resp.View.ZoneCandidates)
		}
		for _, ex := range tc.excludedIDs {
			if !strings.Contains(resp.View.Note, ex) {
				t.Fatalf("%q: expected view.note to disclose excluded zone %s, got %q", tc.query, ex, resp.View.Note)
			}
		}
		_, body := Headline(resp)
		for _, ex := range tc.excludedIDs {
			if !strings.Contains(body, ex) {
				t.Fatalf("%q: expected body to disclose excluded zone %s, got %q", tc.query, ex, body)
			}
		}

		ctrl := Ask(ctx, store, tc.ctrlQuery, nil)
		if ctrl.Status != "answered" || ctrl.View == nil || ctrl.View.Zone == nil || ctrl.View.Zone.ID != tc.wantZoneID {
			t.Fatalf("control %q failed: %+v", tc.ctrlQuery, ctrl)
		}
		if ctrl.View.TotalMatch == nil || *ctrl.View.TotalMatch != tc.wantCount {
			t.Fatalf("control %q count mismatch: got %v, want %d", tc.ctrlQuery, ctrl.View.TotalMatch, tc.wantCount)
		}
	}

	negatives := []struct {
		query   string
		wantIDs []int64
	}{
		{
			query:   "which quests start in Zul'Gurub",
			wantIDs: []int64{19, 1977},
		},
		{
			query:   "which quests start in Crystal Lake",
			wantIDs: []int64{18, 16521},
		},
	}

	for _, tc := range negatives {
		resp := Ask(ctx, store, tc.query, nil)
		if resp.Status != "ambiguous" || resp.Reason != "area_zone_ambiguous" {
			t.Fatalf("%q: want ambiguous/area_zone_ambiguous, got %s/%s", tc.query, resp.Status, resp.Reason)
		}
		if resp.View == nil || len(resp.View.ZoneCandidates) != len(tc.wantIDs) {
			t.Fatalf("%q: want %d candidates %v, got %+v", tc.query, len(tc.wantIDs), tc.wantIDs, resp.View)
		}
		for i, id := range tc.wantIDs {
			if resp.View.ZoneCandidates[i].ID != id {
				t.Fatalf("%q: candidate[%d] want %d, got %d", tc.query, i, id, resp.View.ZoneCandidates[i].ID)
			}
		}
	}
}
