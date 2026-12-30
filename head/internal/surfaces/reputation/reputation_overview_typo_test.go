package reputation

import (
	"net/http"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func normalizeWS(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func TestReputationOverviewLeadPrettyStyle(t *testing.T) {
	q := &stubRepQuerier{
		meta:    oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 863001},
		faction: oracle2.FactionRow{ID: 72, Name: "Stormwind", RepQuestCount: 700},
		total:   120,
	}

	rec := repRun(q, "/reputation", false)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /reputation status = %d, want 200", rec.Code)
	}

	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	prettyNodes := doc.Find("p[data-rep-overview-pretty]")
	if prettyNodes.Length() != 1 {
		t.Fatalf("p[data-rep-overview-pretty] count = %d, want 1", prettyNodes.Length())
	}

	marker, exists := prettyNodes.First().Attr("data-rep-overview-pretty")
	if !exists || marker != "1" {
		t.Errorf("data-rep-overview-pretty = %q (exists=%v), want %q", marker, exists, "1")
	}

	styleAttr, hasStyle := prettyNodes.First().Attr("style")
	if !hasStyle || !strings.Contains(styleAttr, "text-wrap: pretty") {
		t.Errorf("lead <p> style = %q (exists=%v), want to contain %q", styleAttr, hasStyle, "text-wrap: pretty")
	}

	leadText := normalizeWS(prettyNodes.First().Text())
	wantLead := "120 factions · 700 quests carry a reputation-reward list."
	if leadText != wantLead {
		t.Errorf("lead <p> text = %q, want %q", leadText, wantLead)
	}
}

func TestReputationOverviewTextContentUnchanged(t *testing.T) {
	q := &stubRepQuerier{
		meta:    oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 863001},
		faction: oracle2.FactionRow{ID: 72, Name: "Stormwind", RepQuestCount: 700},
		total:   120,
	}

	rec := repRun(q, "/reputation", false)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /reputation status = %d, want 200", rec.Code)
	}

	doc := semtest.ParseHTML(t, rec.Body.String())
	mainText := normalizeWS(doc.Find("main").Text())
	wantMain := "HomeReputationReputation120 factions · 700 quests carry a reputation-reward list.Conflicting rows = quest reward rows where data sources disagree (layer details in provenance drawer).Name Filter Showing 1–1 of 120 resultsPlayable factions by default (system/internal groups hidden) · Show all 120 factions FactionQuestsConflicting rows [Stormwind]#727000Next › Page 1"
	if mainText != wantMain {
		t.Errorf("main normalized text = %q, want %q", mainText, wantMain)
	}
	if doc.Find(`p[data-rep-view-note="curated"] a[href="/reputation?all=1"]`).Length() != 1 {
		t.Errorf("missing curated-default note link to /reputation?all=1, got %d", doc.Find(`p[data-rep-view-note="curated"] a[href="/reputation?all=1"]`).Length())
	}
	var headers []string
	doc.Find("table thead th").Each(func(_ int, s *goquery.Selection) {
		headers = append(headers, strings.TrimSpace(s.Text()))
	})
	if strings.Join(headers, "|") != "Faction|Quests|Conflicting rows" {
		t.Errorf("overview table headers = %v, want [Faction Quests Conflicting rows]", headers)
	}
	if doc.Find(`p[data-rep-conflicts-note="1"]`).Length() != 1 {
		t.Errorf("missing plain Conflicting rows subtitle")
	}
	// Outside-details surface never leaks raw layer tags.
	visible := normalizeWS(doc.Find("main").Text())
	for _, banned := range []string{"annot:", "world:"} {
		if strings.Contains(visible, banned) {
			t.Errorf("visible main text contains raw layer tag %q", banned)
		}
	}
	rows := doc.Find("table tbody tr")
	if rows.Length() != 1 {
		t.Fatalf("overview table rows = %d, want 1", rows.Length())
	}
	cells := rows.First().Find("td")
	if cells.Length() != 3 {
		t.Fatalf("overview row cells = %d, want 3", cells.Length())
	}
	if got := strings.TrimSpace(cells.Eq(1).Text()); got != "700" {
		t.Errorf("overview row Quests cell = %q, want %q", got, "700")
	}
	if got := strings.TrimSpace(cells.Eq(2).Text()); got != "0" {
		t.Errorf("overview row Conflicts cell = %q, want %q for zero conflicts", got, "0")
	}

	if doc.Find(`main a[href="/factions/72"]`).Length() != 1 {
		t.Errorf("expected 1 link to /factions/72 in <main>, got %d", doc.Find(`main a[href="/factions/72"]`).Length())
	}
}

func TestReputationOverviewHXPartialNoTooltipScript(t *testing.T) {
	q := &stubRepQuerier{
		meta:    oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 863001},
		faction: oracle2.FactionRow{ID: 72, Name: "Stormwind", RepQuestCount: 700},
		total:   120,
	}

	rec := repRun(q, "/reputation", true)
	if rec.Code != http.StatusOK {
		t.Fatalf("HX GET /reputation status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, `/embed/tooltips.js`) {
		t.Error("overview HX partial unexpectedly included /embed/tooltips.js")
	}
	if !strings.Contains(body, "[Stormwind]") {
		t.Error("overview HX partial missing [Stormwind] row")
	}
}
