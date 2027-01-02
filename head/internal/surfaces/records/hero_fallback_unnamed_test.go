package records

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/render"
)

func TestHeroFallbackForUnnamedRecords(t *testing.T) {
	cases := []struct {
		kind, id string
		name     string
		want     string
	}{
		{"object", "524050", "", "Object #524050"},
		{"object", "524050", "   ", "Object #524050"},
		{"spell", "116", "\t\n", "Spell #116"},
		{"npc", "89", "", "NPC #89"},
		{"mount", "7", "", "Mount #7"},
		{"holiday", "23", "  ", "Holiday #23"},
		{"item", "77", "", "Item #77"},
		{"quest", "5001", "", "Quest #5001"},
	}
	for _, tc := range cases {
		vm := DetailViewModel{Meta: kindMeta{Kind: tc.kind, Label: kindMetas[tc.kind].Label}, ID: tc.id, Name: tc.name, NameStatus: "empty"}
		if got := heroName(vm); got != tc.want {
			t.Errorf("heroName(kind=%s id=%s name=%q) = %q, want %q", tc.kind, tc.id, tc.name, got, tc.want)
		}
	}

	// Non-blank names remain byte-for-byte identical (including surrounding spaces).
	for _, name := range []string{"Crystal Kettle", "  Spaced Name  ", "0"} {
		vm := DetailViewModel{Meta: kindMetas["object"], ID: "1", Name: name, NameStatus: "present"}
		if got := heroName(vm); got != name {
			t.Errorf("non-blank heroName changed: got %q want %q", got, name)
		}
	}

	// End-to-end buildDetailViewModel on an unnamed object fieldRow: <h1> renders
	// the clean label, and fieldRows / API-style fields map stay verbatim.
	rows := []oracle2.FieldRow{
		{Kind: "object", EntityID: "524050", Property: "name", ValueJSON: `""`, Rank: "normal", Layer: "client", TargetBuild: "1.60.1.71619"},
	}
	snapshot := append([]oracle2.FieldRow(nil), rows...)
	vm := buildDetailViewModel("object", "524050", rows, nil, nil)
	if !reflect.DeepEqual(rows, snapshot) {
		t.Fatalf("buildDetailViewModel mutated fieldRows: got %+v want %+v", rows, snapshot)
	}
	var html strings.Builder
	if err := DetailPage(render.PageMeta{Title: "Object #524050", Build: "1.60.1.71619"}, vm).Render(context.Background(), &html); err != nil {
		t.Fatalf("render DetailPage: %v", err)
	}
	if !strings.Contains(html.String(), `rec-gen-title">Object #524050</h1>`) {
		t.Errorf("rendered <h1> missing clean fallback label Object #524050")
	}
	if strings.Contains(html.String(), `rec-gen-title">OBJECT #`) {
		t.Errorf("rendered <h1> used all-caps OBJECT label")
	}

	// API JSON fields map decoded from fieldRows is untouched by hero fallback.
	fieldsMap := map[string]any{}
	for _, r := range rows {
		var v any
		if err := json.Unmarshal([]byte(r.ValueJSON), &v); err != nil {
			t.Fatalf("unmarshal raw value_json: %v", err)
		}
		fieldsMap[r.Property] = v
	}
	if got, ok := fieldsMap["name"].(string); !ok || got != "" || rows[0].ValueJSON != `""` {
		t.Fatalf("API fields['name'] was altered by hero fallback: %#v raw=%s", fieldsMap["name"], rows[0].ValueJSON)
	}

	// Non-blank DetailViewModel renders non-blank name verbatim in <h1>.
	namedVM := buildDetailViewModel("object", "182098", []oracle2.FieldRow{
		{Kind: "object", EntityID: "182098", Property: "name", ValueJSON: `"Amanita Basin"`, Rank: "normal", Layer: "client"},
	}, nil, nil)
	if got := heroName(namedVM); got != "Amanita Basin" {
		t.Fatalf("named hero changed: %q", got)
	}
}

func TestRecordLinkFallbackForUnnamedTargets(t *testing.T) {
	renderLink := func(href, name string) string {
		var b strings.Builder
		if err := detailRecordLink(href, name, nil).Render(context.Background(), &b); err != nil {
			t.Fatalf("render detailRecordLink: %v", err)
		}
		return b.String()
	}
	gotBlank := renderLink("/objects/524050", "  ")
	if !strings.Contains(gotBlank, `>[Object #524050]</a>`) {
		t.Errorf("unnamed record link = %q, want [Object #524050]", gotBlank)
	}
	gotNamed := renderLink("/objects/182098", "Amanita Basin")
	if !strings.Contains(gotNamed, `>[Amanita Basin]</a>`) {
		t.Errorf("named record link changed: %q", gotNamed)
	}
}
