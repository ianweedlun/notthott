package mounts

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func assertW2SCleanMountsHTML(t *testing.T, label, html string) *goquery.Document {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatalf("%s: parse HTML: %v", label, err)
	}
	doc.Find("details").Each(func(_ int, s *goquery.Selection) {
		cls, _ := s.Attr("class")
		for _, tok := range strings.Fields(cls) {
			if tok == "prov-drawer" {
				t.Errorf("%s: details has prov-drawer class token (%q)", label, cls)
			}
		}
	})
	doc.Find("summary").Each(func(_ int, s *goquery.Selection) {
		sum := strings.TrimSpace(s.Text())
		low := strings.ToLower(sum)
		if strings.Contains(low, "provenance") || strings.Contains(low, "map source") ||
			strings.Contains(low, "entrance source") || strings.Contains(low, "pin source") {
			t.Errorf("%s: provenance/source summary rendered: %q", label, sum)
		}
	})
	doc.Find("h2").Each(func(_ int, s *goquery.Selection) {
		if strings.Contains(strings.ToLower(s.Text()), "provenance") {
			t.Errorf("%s: h2 mentions provenance: %q", label, s.Text())
		}
	})
	for _, mode := range []string{"full", "outside-details"} {
		c := doc.Clone()
		c.Find("script, style, noscript, template").Remove()
		if mode == "outside-details" {
			c.Find("details").Remove()
		}
		txt := c.Text()
		low := strings.ToLower(txt)
		for _, bad := range []string{"world:questie", "world:polestar", "world:eglink", "annot:cjber", "annot:foreverfraddons", "source layer"} {
			if strings.Contains(low, bad) {
				t.Errorf("%s (%s text): forbidden provenance string %q present", label, mode, bad)
			}
		}
	}
	doc.Find("details").Each(func(_ int, s *goquery.Selection) {
		c := s.Clone()
		c.Find("summary").First().Remove()
		if strings.TrimSpace(c.Text()) == "" {
			t.Errorf("%s: empty <details> shell rendered (summary=%q)", label, strings.TrimSpace(s.Find("summary").First().Text()))
		}
	})
	return doc
}

func TestCleanUIWave2MountsDetailShapes(t *testing.T) {
	setupIconDir(t)
	// Shape 1: fields + provenance mix with non-empty description and conflicting statements.
	m1 := sampleMount6()
	m1.Fields[0].ValueJSON = `"A swift steed raised on the farms of Elwynn."`
	m1.Fields[0].Layer = "world:polestar"
	m1.Fields[0].StatementCount = 2
	q := newTestStub()
	q.mounts = append([]MountRecord{m1}, q.mounts[1:]...)
	q.stmts = map[string][]oracle2.StatementRow{
		"6": {
			{GUID: "mount:6:description:1", Kind: "mount", EntityID: "6", Property: "description", ValueJSON: `"A swift steed raised on the farms of Elwynn."`, Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619"},
			{GUID: "mount:6:description:c1", Kind: "mount", EntityID: "6", Property: "description", ValueJSON: `"Other text"`, Rank: "normal", Layer: "world:polestar", Source: "world:polestar", TargetBuild: "1.60.1.71619"},
		},
	}
	r1 := doDetail(t, "/mounts/6", q)
	if r1.Code != 200 {
		t.Fatalf("shape 1 status = %d", r1.Code)
	}
	doc1 := assertW2SCleanMountsHTML(t, "mount-fields-prov-mix", r1.Body.String())
	if got := strings.TrimSpace(doc1.Find("h1").First().Text()); got != "Brown Horse" {
		t.Errorf("mount h1 = %q, want Brown Horse", got)
	}
	if !strings.Contains(doc1.Text(), "A swift steed raised on the farms of Elwynn.") {
		t.Error("mount description field value missing")
	}
	foundFields := false
	doc1.Find("summary").Each(func(_ int, s *goquery.Selection) {
		if strings.TrimSpace(s.Text()) == "Fields" {
			foundFields = true
		}
	})
	if !foundFields {
		t.Error("clean Fields summary missing on mount detail")
	}
	if !strings.Contains(doc1.Find("body").Text(), "Speed") {
		t.Error("mount speed field/label missing")
	}

	// Shape 2: mount with missing description / source_text empty (empty game data fields).
	m2 := sampleMountNoName()
	m2.ID = "2923"
	m2.Name = "Silent Strider"
	for i := range m2.Fields {
		m2.Fields[i].ValueJSON = strings.ReplaceAll(m2.Fields[i].ValueJSON, m2.ID, "2923")
	}
	q2 := newTestStub()
	q2.mounts = append([]MountRecord{m2}, q2.mounts...)
	r2 := doDetail(t, "/mounts/2923", q2)
	if r2.Code != 200 {
		t.Fatalf("shape 2 status = %d", r2.Code)
	}
	doc2 := assertW2SCleanMountsHTML(t, "mount-empty-fields", r2.Body.String())
	if got := strings.TrimSpace(doc2.Find("h1").First().Text()); got != "Silent Strider" {
		t.Errorf("shape 2 h1 = %q, want Silent Strider", got)
	}
	if doc2.Find(`tr[data-field="description"]`).Length() != 1 {
		t.Error("description row should remain in clean Fields table")
	}
}
