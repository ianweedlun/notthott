package records_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
)

type questChainFixtureQuerier struct {
	rows  map[string][]oracle2.FieldRow
	stmts []oracle2.StatementRow
	names map[oracle2.EntityRef]string
}

func (q *questChainFixtureQuerier) QueryBuildMeta(context.Context) (oracle2.BuildMeta, error) {
	return oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 1000}, nil
}
func (q *questChainFixtureQuerier) QueryBrowseOptions(context.Context, string) (oracle2.BrowseOptions, error) {
	return oracle2.BrowseOptions{}, nil
}
func (q *questChainFixtureQuerier) QueryBrowseRecords(context.Context, string, oracle2.BrowseFilter) (oracle2.BrowseResult, error) {
	return oracle2.BrowseResult{}, nil
}
func (q *questChainFixtureQuerier) QueryEntityExists(_ context.Context, kind, id string) (bool, error) {
	_, ok := q.rows[kind+"/"+id]
	return ok, nil
}
func (q *questChainFixtureQuerier) QueryFieldProvenance(_ context.Context, kind, id string) ([]oracle2.FieldRow, error) {
	return q.rows[kind+"/"+id], nil
}
func (q *questChainFixtureQuerier) QueryEntityStatements(_ context.Context, kind, id string) ([]oracle2.StatementRow, error) {
	var out []oracle2.StatementRow
	for _, st := range q.stmts {
		if st.Kind == kind && st.EntityID == id {
			out = append(out, st)
		}
	}
	return out, nil
}
func (q *questChainFixtureQuerier) ResolveEntityNames(_ context.Context, refs []oracle2.EntityRef) (map[oracle2.EntityRef]string, error) {
	out := make(map[oracle2.EntityRef]string)
	for _, r := range refs {
		if n, ok := q.names[r]; ok {
			out[r] = n
		}
	}
	return out, nil
}
func (q *questChainFixtureQuerier) QueryStatementsByKinds(_ context.Context, kinds, entityIDs []string) ([]oracle2.StatementRow, error) {
	km := map[string]bool{}
	im := map[string]bool{}
	for _, k := range kinds {
		km[k] = true
	}
	for _, id := range entityIDs {
		im[id] = true
	}
	var out []oracle2.StatementRow
	for _, st := range q.stmts {
		if km[st.Kind] && im[st.EntityID] {
			out = append(out, st)
		}
	}
	return out, nil
}

func qcField(id, prop, val, layer string) oracle2.FieldRow {
	return oracle2.FieldRow{Kind: "quest", EntityID: id, Property: prop, ValueJSON: val, Rank: "normal", Layer: layer, TargetBuild: "1.60.1.71619"}
}
func qcStmt(kind, id, prop, val, layer string) oracle2.StatementRow {
	return oracle2.StatementRow{Kind: kind, EntityID: id, Property: prop, ValueJSON: val, Rank: "normal", Layer: layer}
}

func buildQuestChainFixtureQuerier() *questChainFixtureQuerier {
	return &questChainFixtureQuerier{
		rows: map[string][]oracle2.FieldRow{
			"quest/4242": {
				qcField("4242", "title", `"Chain Test Quest"`, "world:questie"),
				qcField("4242", "givers", `[{"id":234,"kind":"npc"}]`, "world:questie"),
				qcField("4242", "finishers", `[{"id":266,"kind":"npc"}]`, "world:questie"),
				qcField("4242", "objective_text", `"Gather some ore."`, "world:eglink"),
				qcField("4242", "typed_objectives", `[{"n":1,"kind":"item","count":3,"target":5412},{"n":2,"kind":"item","count":2,"target":777777}]`, "world:polestar"),
				qcField("4242", "prereq", `[{"mode":"all","quest":163}]`, "world:polestar"),
			},
			"quest/4243": {
				qcField("4243", "title", `"Isolated Quest"`, "world:questie"),
				qcField("4243", "givers", `[{"id":234,"kind":"npc"}]`, "world:questie"),
			},
		},
		names: map[oracle2.EntityRef]string{
			{Kind: "npc", ID: "234"}:   "Gryan Stoutmantle",
			{Kind: "npc", ID: "266"}:   "Marshal Dughan",
			{Kind: "item", ID: "5412"}: "Copper Ore",
		},
		stmts: []oracle2.StatementRow{
			qcStmt("quest_relation", "4242", "relations", `[{"relation_type":"next_in_chain","related_quest_id":93},{"relation_type":"next_in_chain","related_quest_id":999999},{"relation_type":"pre_quest_single","related_quest_id":164},{"relation_type":"breadcrumb","related_quest_id":163},{"relation_type":"in_group_with","related_quest_id":201}]`, "world:questie"),
			qcStmt("quest", "93", "title", `"Next Quest Title"`, "world:questie"),
			qcStmt("quest", "164", "title", `"Prev Quest Title"`, "world:questie"),
			qcStmt("quest", "163", "title", `"Breadcrumb Quest Title"`, "world:questie"),
			qcStmt("quest", "201", "title", `"Group Quest Title"`, "world:questie"),
			// 999999 intentionally has NO kind="quest" statements (404 target).
			qcStmt("item", "5412", "name", `"Copper Ore"`, "world:questie"),
			qcStmt("npc", "234", "name", `"Gryan Stoutmantle"`, "world:questie"),
			qcStmt("npc", "266", "name", `"Marshal Dughan"`, "world:questie"),
		},
	}
}

func doQuestChainHTML(t *testing.T, q *questChainFixtureQuerier, id string) (int, *goquery.Document) {
	t.Helper()
	base := platform.NewRouter(nil, records.Routes())
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base.ServeHTTP(w, r.WithContext(records.WithQuerier(r.Context(), q)))
	})
	req := httptest.NewRequest(http.MethodGet, "/quests/"+id, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	doc, err := goquery.NewDocumentFromReader(rec.Body)
	if err != nil {
		t.Fatalf("parse html: %v", err)
	}
	return rec.Code, doc
}

func TestQuestStepsAndChainHTMLSections(t *testing.T) {
	code, doc := doQuestChainHTML(t, buildQuestChainFixtureQuerier(), "4242")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}

	steps := doc.Find(`section[data-section="quest-steps"]`)
	if steps.Length() != 1 {
		t.Fatalf("quest-steps section count = %d, want 1", steps.Length())
	}
	lis := steps.Find("ol > li[data-step]")
	if lis.Length() != 3 {
		t.Fatalf("direct step li count = %d, want 3", lis.Length())
	}
	for i, want := range []struct{ attr, head string }{
		{"pickup", "Pick up"}, {"objectives", "Objectives"}, {"turnin", "Turn in"},
	} {
		li := lis.Eq(i)
		if li.AttrOr("data-step", "") != want.attr || !strings.Contains(li.Text(), want.head) {
			t.Errorf("step %d mismatch: attr=%q text=%q", i, li.AttrOr("data-step", ""), li.Text())
		}
	}
	if got := strings.TrimSpace(steps.Find(`a[href="/npcs/234"]`).First().Text()); got != "[Gryan Stoutmantle]" {
		t.Errorf("giver link text = %q, want [Gryan Stoutmantle]", got)
	}
	if got := strings.TrimSpace(steps.Find(`a[href="/npcs/266"]`).First().Text()); got != "[Marshal Dughan]" {
		t.Errorf("finisher link text = %q, want [Marshal Dughan]", got)
	}

	var labels []string
	steps.Find("li[data-objective-item]").Each(func(_ int, s *goquery.Selection) {
		lbl := s.AttrOr("data-label", "")
		labels = append(labels, lbl)
		spanTxt := strings.Join(strings.Fields(s.Find("span[data-label]").First().Text()), " ")
		if spanTxt != lbl {
			t.Errorf("objective visible label %q != data-label %q", spanTxt, lbl)
		}
	})
	wantLabels := []string{"Collect 3 × [Copper Ore]", "Collect 2 × Item #777777"}
	if strings.Join(labels, "|") != strings.Join(wantLabels, "|") {
		t.Errorf("objective labels = %q, want %q", labels, wantLabels)
	}
	if steps.Find(`a[href="/items/5412"]`).Length() != 1 {
		t.Errorf("expected one item link /items/5412 in steps")
	}
	if steps.Find(`a[href="/items/777777"]`).Length() != 0 {
		t.Errorf("unverified item 777777 must not be linked")
	}
	// Clean single-winner UI: provenance chrome is intentionally removed. The
	// steps section stays free of raw layer tokens and no footer drawer renders.
	if got := doc.Find("footer details.prov-drawer").Length(); got != 0 {
		t.Errorf("clean UI: footer provenance drawer count = %d, want 0", got)
	}
	if strings.Contains(steps.Text(), "world:polestar") || strings.Contains(steps.Text(), "world:questie") {
		t.Errorf("visible quest steps leaked raw source layer tokens: %q", steps.Text())
	}

	chain := doc.Find(`section[data-section="quest-chain"]`)
	if chain.Length() != 1 {
		t.Fatalf("quest-chain section count = %d, want 1", chain.Length())
	}
	wantGroupHrefs := map[string][]string{
		"previous":    {"/quests/163", "/quests/164"},
		"next":        {"/quests/93"},
		"breadcrumbs": {"/quests/163"},
		"group":       {"/quests/201"},
	}
	for group, want := range wantGroupHrefs {
		var got []string
		chain.Find(fmt.Sprintf(`div[data-chain-group="%s"] a[href^="/quests/"]`, group)).Each(func(_ int, a *goquery.Selection) {
			href, _ := a.Attr("href")
			got = append(got, href)
			txt := strings.TrimSpace(a.Text())
			if !strings.HasPrefix(txt, "[") || !strings.HasSuffix(txt, "]") {
				t.Errorf("chain link %s text %q missing [Name] brackets", href, txt)
			}
		})
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("group %s hrefs = %v, want %v", group, got, want)
		}
	}
	if chain.Find(`a[href="/quests/999999"]`).Length() != 0 {
		t.Errorf("missing related quest 999999 must not render an <a> link")
	}
	if !strings.Contains(chain.Text(), "Quest #999999") {
		t.Errorf("missing related quest 999999 should render plain Quest #999999 text")
	}
}

func TestQuestChainEmptyStateHTML(t *testing.T) {
	code, doc := doQuestChainHTML(t, buildQuestChainFixtureQuerier(), "4243")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	chain := doc.Find(`section[data-section="quest-chain"]`)
	if chain.Length() != 1 {
		t.Fatalf("quest-chain section must always be present on quests, count=%d", chain.Length())
	}
	if !strings.Contains(chain.Text(), "No chain or prerequisite links recorded.") {
		t.Errorf("empty chain note missing, text = %q", chain.Text())
	}
	if n := chain.Find(`a[href^="/quests/"]`).Length(); n != 0 {
		t.Errorf("empty chain section rendered %d quest links, want 0", n)
	}
}
