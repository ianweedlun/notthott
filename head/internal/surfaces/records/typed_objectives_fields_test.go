package records_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// qcTypedField builds a v_field_provenance typed_objectives row whose ValueJSON
// matches the served shape (a JSON-encoded string holding the objectives array).
func qcTypedField(id, rawArray, layer string) oracle2.FieldRow {
	b, err := json.Marshal(rawArray)
	if err != nil {
		panic(err)
	}
	return qcField(id, "typed_objectives", string(b), layer)
}

func normalizeRowText(s *goquery.Selection) string {
	return strings.Join(strings.Fields(s.Text()), " ")
}

// TestTypedObjectivesFieldsRowRendersStepsLabelsNotRawTokens is the QA-91 RED-4
// regression gate on the Fields & provenance typed_objectives row specifically
// (not the Quest steps section): null target/count must never render as "#0" or
// "×0", non-countable kinds must never fall back to raw "kind #target ×count"
// tokens, resolvable objectives keep their step labels/links, and a quest with
// no countable objective renders an honest "not recorded" note.
func TestTypedObjectivesFieldsRowRendersStepsLabelsNotRawTokens(t *testing.T) {
	cases := []struct {
		name        string
		id          string
		typed       string
		wantText    []string
		wantAbsent  []string
		wantHref    string
		wantNoLinks bool
	}{
		{
			name:        "event null target (quest 62 shape)",
			id:          "62",
			typed:       `[{"n":1,"kind":"event","count":1,"target":null}]`,
			wantText:    []string{"not recorded"},
			wantAbsent:  []string{"event #0", "#0", "×0", "×1", "event"},
			wantNoLinks: true,
		},
		{
			name:        "event null target and null count",
			id:          "1144",
			typed:       `[{"n":1,"kind":"event","count":null,"target":null}]`,
			wantText:    []string{"not recorded"},
			wantAbsent:  []string{"event #", "#0", "×0"},
			wantNoLinks: true,
		},
		{
			name:       "item null count keeps resolved label and link",
			id:         "1099",
			typed:      `[{"n":1,"kind":"item","count":null,"target":5412}]`,
			wantText:   []string{"Collect [Copper Ore]"},
			wantAbsent: []string{"×0", "#0", "×1"},
			wantHref:   "/items/5412",
		},
		{
			name:       "kill null count keeps resolved label and link",
			id:         "1249",
			typed:      `[{"n":1,"kind":"kill","count":null,"target":4962}]`,
			wantText:   []string{`Kill [Tapoke "Slim" Jahn]`},
			wantAbsent: []string{"×0", "#0"},
			wantHref:   "/npcs/4962",
		},
		{
			name:       "kill zero count renders unquantified label, no ×0",
			id:         "2744",
			typed:      `[{"n":1,"kind":"kill","count":0,"target":4962}]`,
			wantText:   []string{`Kill [Tapoke "Slim" Jahn]`},
			wantAbsent: []string{"×0", "×"},
			wantHref:   "/npcs/4962",
		},
		{
			name:       "item count 3 renders quantified steps label",
			id:         "236",
			typed:      `[{"n":1,"kind":"item","count":3,"target":5412}]`,
			wantText:   []string{"Collect 3 × [Copper Ore]"},
			wantAbsent: []string{"×0", "#0"},
			wantHref:   "/items/5412",
		},
		{
			name:       "mixed item and null-target talk drops only the raw token",
			id:         "2951",
			typed:      `[{"n":1,"kind":"item","count":1,"target":5412},{"n":2,"kind":"talk","count":300,"target":0}]`,
			wantText:   []string{"Collect 1 × [Copper Ore]"},
			wantAbsent: []string{"talk", "#0", "×0", "event"},
			wantHref:   "/items/5412",
		},
		{
			name:        "event with positive target is still not a countable step",
			id:          "97074",
			typed:       `[{"n":1,"kind":"event","count":1,"target":231896}]`,
			wantText:    []string{"not recorded"},
			wantAbsent:  []string{"event", "#231896", "×1"},
			wantNoLinks: true,
		},
		{
			name:        "unresolved target renders honest fallback label with no link",
			id:          "237",
			typed:       `[{"n":1,"kind":"talk","count":null,"target":999999}]`,
			wantText:    []string{"Talk to NPC #999999"},
			wantAbsent:  []string{"×0", "#0"},
			wantNoLinks: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q := buildQuestChainFixtureQuerier()
			q.rows["quest/"+tc.id] = []oracle2.FieldRow{
				qcField(tc.id, "title", `"Fixture Quest"`, "world:questie"),
				qcTypedField(tc.id, tc.typed, "world:polestar"),
			}
			q.names[oracle2.EntityRef{Kind: "npc", ID: "4962"}] = `Tapoke "Slim" Jahn`
			q.stmts = append(q.stmts, qcStmt("npc", "4962", "name", `"Tapoke \"Slim\" Jahn"`, "world:eglink"))
			code, doc := doQuestChainHTML(t, q, tc.id)
			if code != http.StatusOK {
				t.Fatalf("status = %d, want 200", code)
			}
			row := doc.Find("tr[data-field='typed_objectives']")
			if row.Length() != 1 {
				t.Fatalf("Fields & provenance typed_objectives row count = %d, want 1", row.Length())
			}
			cell := row.Find("td").First()
			text := normalizeRowText(cell)
			cellHTML, _ := cell.Html()
			for _, want := range tc.wantText {
				if !strings.Contains(text, want) {
					t.Errorf("typed_objectives row text = %q, want substring %q", text, want)
				}
			}
			for _, bad := range tc.wantAbsent {
				if strings.Contains(text, bad) {
					t.Errorf("typed_objectives row text = %q, must not contain %q", text, bad)
				}
			}
			if tc.wantHref != "" {
				link := cell.Find("a[href='" + tc.wantHref + "']")
				if link.Length() != 1 {
					t.Errorf("typed_objectives row missing link %s; cell html = %s", tc.wantHref, cellHTML)
				} else if !strings.Contains(text, link.Text()) {
					t.Errorf("typed_objectives row text %q missing link text %q", text, link.Text())
				}
			}
			if tc.wantNoLinks && cell.Find("a").Length() != 0 {
				t.Errorf("typed_objectives row must have no links; cell html = %s", cellHTML)
			}
			// The quest steps section must agree with the Fields row: neither may
			// contain a raw token or fabricated zero.
			steps := normalizeRowText(doc.Find(`[data-step="objectives"]`))
			for _, bad := range tc.wantAbsent {
				if strings.HasPrefix(bad, "#") || strings.HasPrefix(bad, "×") {
					if strings.Contains(steps, bad) {
						t.Errorf("quest steps section = %q, must not contain %q", steps, bad)
					}
				}
			}
		})
	}
}
