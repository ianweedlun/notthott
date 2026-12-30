package dungeons

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/gatekit"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

type qa87SpyQuerier struct {
	*stubQuerier
	detailCalls int
	metaCalls   int
}

func (s *qa87SpyQuerier) BuildMeta(ctx context.Context) (oracle2.BuildMeta, error) {
	s.metaCalls++
	return s.stubQuerier.BuildMeta(ctx)
}

func (s *qa87SpyQuerier) Detail(ctx context.Context, id string) (*oracle2.DungeonRecord, error) {
	s.detailCalls++
	return s.stubQuerier.Detail(ctx, id)
}

func TestQADungeon87HeroLevelLabelBranches(t *testing.T) {
	cases := []struct {
		name           string
		min, max, maxP *int64
		wantRange      string
		wantGroupSize  bool
	}{
		{name: "min and max", min: int64Ptr(17), max: int64Ptr(26), maxP: int64Ptr(5), wantRange: "Level 17–26", wantGroupSize: true},
		{name: "equal min max", min: int64Ptr(20), max: int64Ptr(20), maxP: int64Ptr(10), wantRange: "Level 20", wantGroupSize: true},
		{name: "min only", min: int64Ptr(15), max: nil, maxP: int64Ptr(5), wantRange: "Level 15+", wantGroupSize: true},
		{name: "null min with suggested max", min: nil, max: int64Ptr(32), maxP: nil, wantRange: "Suggested level up to 32 (minimum level not recorded)", wantGroupSize: false},
		{name: "null min with suggested max and group size", min: nil, max: int64Ptr(60), maxP: int64Ptr(5), wantRange: "Suggested level up to 60 (minimum level not recorded)", wantGroupSize: true},
		{name: "both levels null with group size", min: nil, max: nil, maxP: int64Ptr(5), wantRange: "Level range not recorded", wantGroupSize: true},
		{name: "all null", min: nil, max: nil, maxP: nil, wantRange: "Level range not recorded", wantGroupSize: false},
	}
	bareLevelUpTo := regexp.MustCompile(`(?i)level up to(\s*·|\s*$)`)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := &oracle2.DungeonRecord{
				ID: 48, Name: "Blackfathom Deeps",
				MinLevel: tc.min, MaxLevelSuggestion: tc.max, MaxPlayers: tc.maxP,
			}
			q := &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}, rec: rec}
			res := newDetailReq(t, "/dungeons/48", q)
			if res.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", res.Code)
			}
			doc := semtest.ParseHTML(t, res.Body.String())
			lr := doc.Find(".level-range")
			if lr.Length() != 1 {
				t.Fatalf(".level-range count = %d, want 1", lr.Length())
			}
			got := strings.TrimSpace(lr.Text())
			if got != tc.wantRange {
				t.Errorf(".level-range text = %q, want %q", got, tc.wantRange)
			}
			if bareLevelUpTo.MatchString(got) {
				t.Errorf(".level-range text has bare/misleading 'Level up to': %q", got)
			}
			heroP := lr.Parent()
			heroText := heroP.Text()
			if strings.Contains(heroText, "Level up to ·") || strings.Contains(heroText, "max  player") || strings.Contains(heroText, "max player") || strings.Contains(heroText, "player(s)") {
				t.Errorf("hero text has dangling level or group-size text: %q", heroText)
			}
			wantSize := "max " + strconv.FormatInt(derefInt64(tc.maxP), 10) + " players"
			if derefInt64(tc.maxP) == 1 {
				wantSize = "max 1 player"
			}
			hasGroupSize := strings.Contains(heroText, wantSize)
			if hasGroupSize != tc.wantGroupSize {
				t.Errorf("group size present = %v, want %v (hero: %q)", hasGroupSize, tc.wantGroupSize, heroText)
			}
		})
	}
}

func TestQADungeon87InvalidIDReturns404WithoutDB(t *testing.T) {
	for _, target := range []string{"/dungeons/deadmines", "/dungeons/abc", "/dungeons/0", "/dungeons/-3", "/dungeons/999999999999999999999999"} {
		spy := &qa87SpyQuerier{stubQuerier: &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}}}
		res := newDetailReq(t, target, spy)
		if res.Code != http.StatusNotFound {
			t.Errorf("GET %s status = %d, want 404 (body: %.120s)", target, res.Code, res.Body.String())
		}
		if ct := res.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
			t.Errorf("GET %s Content-Type = %q, want text/html", target, ct)
		}
		if !strings.Contains(res.Body.String(), "Dungeon not available") {
			t.Errorf("GET %s body missing clean not-found message", target)
		}
		if strings.Contains(res.Body.String(), "database error") || strings.Contains(res.Body.String(), "invalid dungeon id") {
			t.Errorf("GET %s leaked database error text", target)
		}
		if spy.detailCalls != 0 || spy.metaCalls != 0 {
			t.Errorf("GET %s reached querier (detail=%d, meta=%d), want 0 calls", target, spy.detailCalls, spy.metaCalls)
		}
	}
}

func TestQADungeon87LivePreview(t *testing.T) {
	if gatekit.LiveDSN() == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live QA-87 dungeon preview gate")
	}
	base := gatekit.StartServer(t)
	pool := gatekit.ReadOnlyPool(t)

	rows, err := pool.Query(t.Context(), `
		SELECT entity_id,
		       max(CASE WHEN property='min_level' THEN value_json::text END) AS min_level,
		       max(CASE WHEN property='max_level_suggestion' THEN value_json::text END) AS max_sugg,
		       max(CASE WHEN property='max_players' THEN value_json::text END) AS max_players
		FROM public.v_field_provenance
		WHERE kind='dungeon'
		GROUP BY entity_id
		ORDER BY entity_id::bigint`)
	if err != nil {
		t.Fatalf("query dungeon levels: %v", err)
	}
	defer rows.Close()

	type levelRow struct {
		id             string
		min, max, maxP *int64
	}
	var nullMin []levelRow
	var knownMinMax []levelRow
	for rows.Next() {
		var id string
		var mn, mx, mp *string
		if err := rows.Scan(&id, &mn, &mx, &mp); err != nil {
			t.Fatalf("scan dungeon levels: %v", err)
		}
		lr := levelRow{id: id, min: parsePGInt(t, mn), max: parsePGInt(t, mx), maxP: parsePGInt(t, mp)}
		if lr.min == nil {
			nullMin = append(nullMin, lr)
		} else if lr.max != nil && len(knownMinMax) < 5 {
			knownMinMax = append(knownMinMax, lr)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows err: %v", err)
	}
	if len(knownMinMax) < 3 {
		t.Fatalf("expected at least 3 dungeons with recorded min/max, found %d", len(knownMinMax))
	}

	bareLevelUpTo := regexp.MustCompile(`(?i)level up to(\s*·|\s*$)`)
	for _, lr := range nullMin {
		status, body := gatekit.RawGet(t, base, "/dungeons/"+lr.id)
		if status != http.StatusOK {
			t.Errorf("null-min /dungeons/%s status = %d, want 200", lr.id, status)
			continue
		}
		doc := semtest.ParseHTML(t, body)
		el := doc.Find(".level-range")
		if el.Length() != 1 {
			t.Errorf("/dungeons/%s .level-range count = %d, want 1", lr.id, el.Length())
			continue
		}
		txt := strings.TrimSpace(el.Text())
		heroTxt := el.Parent().Text()
		if bareLevelUpTo.MatchString(txt) || strings.Contains(heroTxt, "Level up to ·") {
			t.Errorf("/dungeons/%s misleading level label %q (hero %q)", lr.id, txt, heroTxt)
		}
		if lr.max != nil {
			if !strings.Contains(txt, "minimum level not recorded") && !strings.Contains(txt, "level range not recorded") {
				t.Errorf("/dungeons/%s min-null label %q does not state minimum/level range not recorded", lr.id, txt)
			}
			if !strings.Contains(txt, fmt.Sprintf("up to %d", *lr.max)) {
				t.Errorf("/dungeons/%s label %q missing labelled suggested max %d", lr.id, txt, *lr.max)
			}
		} else if !strings.Contains(txt, "Level range not recorded") {
			t.Errorf("/dungeons/%s both-null label = %q, want Level range not recorded", lr.id, txt)
		}
		if lr.maxP == nil && strings.Contains(heroTxt, "player") {
			t.Errorf("/dungeons/%s renders player count with null max_players: %q", lr.id, heroTxt)
		}
		if strings.Contains(heroTxt, "max player") || strings.Contains(heroTxt, "max  player") || strings.Contains(heroTxt, "player(s)") {
			t.Errorf("/dungeons/%s renders dangling max player text: %q", lr.id, heroTxt)
		}
	}

	for _, lr := range knownMinMax {
		status, body := gatekit.RawGet(t, base, "/dungeons/"+lr.id)
		if status != http.StatusOK {
			t.Errorf("recorded min/max /dungeons/%s status = %d, want 200", lr.id, status)
			continue
		}
		doc := semtest.ParseHTML(t, body)
		got := strings.TrimSpace(doc.Find(".level-range").Text())
		want := fmt.Sprintf("Level %d–%d", *lr.min, *lr.max)
		if *lr.min == *lr.max {
			want = fmt.Sprintf("Level %d", *lr.min)
		}
		if got != want {
			t.Errorf("/dungeons/%s recorded label = %q, want %q", lr.id, got, want)
		}
	}

	invalidStatuses := map[string]int{}
	for _, p := range []string{"/dungeons/deadmines", "/dungeons/abc", "/dungeons/0", "/dungeons/-1", "/dungeons/999999"} {
		status, body := gatekit.RawGet(t, base, p)
		invalidStatuses[p] = status
		if status != http.StatusNotFound {
			t.Errorf("GET %s status = %d, want 404", p, status)
		}
		if strings.Contains(body, "database error") || strings.Contains(body, "invalid dungeon id") {
			t.Errorf("GET %s leaked DB error text", p)
		}
	}
	t.Logf("invalid/missing ID statuses: %v; null-min pages verified: %d", invalidStatuses, len(nullMin))

	for _, p := range []string{"/dungeons/36", "/dungeons/429"} {
		status, body := gatekit.RawGet(t, base, p)
		if status != http.StatusOK {
			t.Errorf("GET %s status = %d, want 200", p, status)
		}
		if !strings.Contains(body, `id="encounters-heading"`) || !strings.Contains(body, "Fields &amp; provenance") && !strings.Contains(body, "Fields") {
			t.Errorf("GET %s missing expected detail sections", p)
		}
	}
}

func parsePGInt(t *testing.T, s *string) *int64 {
	t.Helper()
	if s == nil || *s == "null" {
		return nil
	}
	v, err := strconv.ParseInt(*s, 10, 64)
	if err != nil {
		t.Fatalf("parse %q: %v", *s, err)
	}
	return &v
}
