package ask

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/askengine"
)

func TestReputationViewTemplateConvertedAndRawBypassClosed(t *testing.T) {
	total := 700
	ct := 609
	view := &askengine.ViewPayload{
		Kind:               "reputation",
		ServedLayer:        "world:questie",
		Availability:       "partial",
		TotalMatch:         &total,
		Cap:                500,
		Truncated:          true,
		Faction:            &askengine.ViewRepFaction{ID: 47, Name: "Ironforge"},
		Gaps:               []askengine.GapEntry{{Code: "rep_reward_conflicts", Count: &ct}},
		Rows:               []map[string]any{{"quest_id": int64(5), "quest_title": "Jitters' Growling Gut", "amount": 25, "layer": "world:questie", "agreed": true, "conflict": false}, {"quest_id": int64(6), "quest_title": "Bounty on Garrick Padfoot", "amount": 75, "layer": "world:questie", "agreed": false, "conflict": true}},
		CapConflict:        200,
		ConflictsTotal:     &ct,
		ConflictsTruncated: true,
		Conflicts:          []map[string]any{{"quest_id": int64(6), "quest_title": "Bounty on Garrick Padfoot", "chosen_layer": "world:questie", "chosen_amount": 75, "other_layer": "world:polestar", "other_amount": 150}},
	}
	vm := AskViewModel{
		HasResult: true,
		Query:     "Ironforge reputation",
		Main:      "Ironforge: 700 rep quests",
		Resp: askengine.Response{
			Status:     "partial",
			Intent:     "reputation",
			Build:      "1.60.1.71619",
			Provenance: []string{"world:questie"},
			View:       view,
		},
		ViewHTML: "<script>raw-sentinel-xyz</script>",
	}

	if !convertedPresentation(vm) {
		t.Fatalf("expected convertedPresentation(vm) == true for reputation")
	}
	if rawViewAllowed(vm) {
		t.Fatalf("expected rawViewAllowed(vm) == false for reputation")
	}

	raw, fullDoc, visDoc := renderAskResultForTemplateTest(t, vm)
	if strings.Contains(raw, "raw-sentinel-xyz") {
		t.Fatalf("ViewHTML sentinel leaked into converted reputation AskResult")
	}
	if fullDoc.Find(`[data-rep-view="templ"]`).Length() != 1 {
		t.Fatalf("expected exactly 1 [data-rep-view='templ'] root, got %d", fullDoc.Find(`[data-rep-view="templ"]`).Length())
	}
	if visDoc.Find(`.capnote`).Length() == 0 {
		t.Fatalf("expected .capnote element when Truncated=true")
	}
	if fullDoc.Find(`details.rep-conflicts-drawer`).Length() != 1 {
		t.Fatalf("expected details.rep-conflicts-drawer element")
	}
	if _, hasOpen := fullDoc.Find(`details.rep-conflicts-drawer`).Attr("open"); hasOpen {
		t.Fatalf("rep-conflicts-drawer must be closed by default")
	}
	for _, wantHref := range []string{`/quests/5`, `/quests/6`, `/factions/47`, `/api/v1/factions/47`} {
		if fullDoc.Find(`a[href="`+wantHref+`"]`).Length() == 0 {
			t.Errorf("missing link %q in rendered reputation view", wantHref)
		}
	}
	if fullDoc.Find(`a[href="/quests/5"]`).First().Text() != "[Jitters' Growling Gut]" {
		t.Errorf("expected house bracket link [Jitters' Growling Gut], got %q", fullDoc.Find(`a[href="/quests/5"]`).First().Text())
	}
	visDoc.Find("th").Each(func(_ int, s *goquery.Selection) {
		if strings.Contains(s.Text(), "_") {
			t.Errorf("snake_case <th> outside <details>: %q", s.Text())
		}
	})
	if visDoc.Find("tbody tr").Length() != 2 {
		t.Errorf("expected 2 tbody rows outside details, got %d", visDoc.Find("tbody tr").Length())
	}
}

func TestReputationAnswerViewXSSEscapingAndNoTemplRaw(t *testing.T) {
	src, err := os.ReadFile("answer_reputation.templ")
	if err != nil {
		t.Fatalf("read answer_reputation.templ: %v", err)
	}
	if strings.Contains(string(src), "@templ.Raw") || strings.Contains(string(src), "templ.Raw") {
		t.Fatalf("answer_reputation.templ must not contain templ.Raw")
	}

	view := &askengine.ViewPayload{
		Kind:    "reputation",
		Faction: &askengine.ViewRepFaction{ID: 47, Name: "Ironforge"},
		Rows: []map[string]any{
			{
				"quest_id":    int64(999),
				"quest_title": "<script>alert(1)</script>",
				"amount":      "<img src=x onerror=alert(1)>",
				"layer":       "world:questie",
				"conflict":    false,
			},
		},
	}
	var buf strings.Builder
	if err := ReputationAnswerView(view).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render ReputationAnswerView: %v", err)
	}
	out := buf.String()
	if strings.Contains(out, "<script>alert(1)</script>") {
		t.Fatalf("raw <script> tag leaked into rendered HTML: %s", out)
	}
	if !strings.Contains(out, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Fatalf("expected escaped script text in rendered HTML: %s", out)
	}
	if strings.Contains(out, "<img src=x") {
		t.Fatalf("raw <img> tag leaked into rendered HTML: %s", out)
	}
}

func TestReputationFallbackAndEmptyStateContracts(t *testing.T) {
	// Non-reputation unconverted view kind still falls back to rawViewAllowed.
	legacyVM := AskViewModel{
		HasResult: true,
		Resp: askengine.Response{
			Status: "answered",
			Intent: "route",
			View:   &askengine.ViewPayload{Kind: "route"},
		},
		ViewHTML: "<div>legacy-route</div>",
	}
	if convertedPresentation(legacyVM) {
		t.Fatalf("expected convertedPresentation == false for unconverted route view")
	}
	if !rawViewAllowed(legacyVM) {
		t.Fatalf("expected rawViewAllowed == true for unconverted route view")
	}

	// spell.attr remains converted.
	spellVM := AskViewModel{
		HasResult: true,
		Resp: askengine.Response{
			Status: "answered",
			Intent: "spell.attr",
		},
	}
	if !convertedPresentation(spellVM) {
		t.Fatalf("expected convertedPresentation == true for spell.attr")
	}

	// Empty rows reputation view renders honest empty state and data-rep-view="templ".
	emptyView := &askengine.ViewPayload{
		Kind:    "reputation",
		Faction: &askengine.ViewRepFaction{ID: 47, Name: "Ironforge"},
	}
	var buf strings.Builder
	if err := ReputationAnswerView(emptyView).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render empty ReputationAnswerView: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, `data-rep-view="templ"`) {
		t.Fatalf("missing data-rep-view='templ' on empty view: %s", out)
	}
	if !strings.Contains(out, "No quest reputation rewards recorded") {
		t.Fatalf("missing honest empty-state message: %s", out)
	}
}
