package records

import (
	"bytes"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/render"
)

func renderDetailFieldsDoc(t *testing.T, vm DetailViewModel) *goquery.Document {
	t.Helper()
	var buf bytes.Buffer
	if err := DetailPage(render.PageMeta{Title: "Test"}, vm).Render(t.Context(), &buf); err != nil {
		t.Fatalf("render DetailPage: %v", err)
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("parse DetailPage HTML: %v", err)
	}
	return doc
}

func TestFriendLabelsQuestRowsSuppressZeroAndDecodeRaces(t *testing.T) {
	rows := []oracle2.FieldRow{
		{Kind: "quest", Property: "title", ValueJSON: `"Some Quest"`},
		{Kind: "quest", Property: "level", ValueJSON: `10`},
		{Kind: "quest", Property: "classes", ValueJSON: `0`},
		{Kind: "quest", Property: "races", ValueJSON: `4294967373`},
	}
	vm := buildDetailViewModel("quest", "5", rows, nil, nil)

	byProp := map[string]DetailField{}
	for _, f := range vm.Fields {
		byProp[f.Property] = f
	}
	// classes=0 (unrestricted) is omitted from the assembled visible field list
	// and DOM entirely; formatRow still yields Status "empty" for it internally.
	if f, ok := byProp["classes"]; ok {
		t.Errorf("classes field for mask 0 should be omitted from vm.Fields, got (%#v, %v)", f, ok)
	}
	raceField, ok := byProp["races"]
	if !ok || raceField.Text != "Human, Dwarf, Night Elf, Gnome" || raceField.Status != "present" {
		t.Fatalf("races field = (%#v, %v), want Text 'Human, Dwarf, Night Elf, Gnome' status present", raceField, ok)
	}

	doc := renderDetailFieldsDoc(t, vm)
	if n := doc.Find(`tr[data-field="classes"]`).Length(); n != 0 {
		t.Errorf("DOM tr[data-field=classes] count for mask 0 = %d, want 0", n)
	}
	raceVal := strings.TrimSpace(doc.Find(`tr[data-field="races"]`).Find("td").First().Text())
	if raceVal != "Human, Dwarf, Night Elf, Gnome" {
		t.Errorf("DOM visible races cell = %q, want %q", raceVal, "Human, Dwarf, Night Elf, Gnome")
	}
}

func TestFriendLabelsClassQuestAndNPCLevels(t *testing.T) {
	questVM := buildDetailViewModel("quest", "1470", []oracle2.FieldRow{
		{Kind: "quest", Property: "title", ValueJSON: `"Warlock Quest"`},
		{Kind: "quest", Property: "level", ValueJSON: `10`},
		{Kind: "quest", Property: "classes", ValueJSON: `256`},
	}, nil, nil)
	doc := renderDetailFieldsDoc(t, questVM)
	clsVal := strings.TrimSpace(doc.Find(`tr[data-field="classes"]`).Find("td").First().Text())
	if clsVal != "Warlock" {
		t.Errorf("DOM visible classes cell = %q, want Warlock", clsVal)
	}
	foundClass := false
	for _, f := range questVM.Fields {
		if f.Property == "classes" {
			foundClass = true
			if f.Text != "Warlock" || f.Status != "present" {
				t.Errorf("assembled classes field for mask 256 = (%q, %q), want (Warlock, present)", f.Text, f.Status)
			}
		}
	}
	if !foundClass {
		t.Errorf("classes field for mask 256 missing from assembled vm.Fields")
	}
	// Quest level rows are untouched by NPC level formatting.
	if got := strings.TrimSpace(doc.Find(`tr[data-field="level"]`).Find("td").First().Text()); got != "10" {
		t.Errorf("quest level cell = %q, want 10", got)
	}

	for _, tc := range []struct {
		valueJSON string
		want      string
	}{
		{`[8,12]`, "8-12"},
		{`[55,55]`, "55"},
		{`60`, "60"},
		{`"not-a-level"`, "not-a-level"}, // non-array fallback keeps existing text
	} {
		npcVM := buildDetailViewModel("npc", "1252", []oracle2.FieldRow{
			{Kind: "npc", Property: "name", ValueJSON: `"Kobold"`},
			{Kind: "npc", Property: "level", ValueJSON: tc.valueJSON},
		}, nil, nil)
		var found bool
		for _, f := range npcVM.Fields {
			if f.Property == "level" {
				found = true
				if f.Text != tc.want || f.Status != "present" {
					t.Errorf("npc level %s field Text=%q Status=%q, want (%q, present)", tc.valueJSON, f.Text, f.Status, tc.want)
				}
			}
		}
		if !found {
			t.Fatalf("npc level field missing for %s", tc.valueJSON)
		}
		npcDoc := renderDetailFieldsDoc(t, npcVM)
		got := strings.TrimSpace(npcDoc.Find(`tr[data-field="level"]`).Find("td").First().Text())
		if got != tc.want {
			t.Errorf("DOM npc level %s cell = %q, want %q", tc.valueJSON, got, tc.want)
		}
	}
}
