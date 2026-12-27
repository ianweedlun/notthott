package render

import (
	"context"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// floor 12px: shared chrome must not ship sub-12px Tailwind arbitrary sizes.
func TestSharedChromeTypographyFloor(t *testing.T) {
	// 1. Shell header: omnibar submit + build chip use text-xs, never text-[11px].
	var shell strings.Builder
	if err := Shell(PageMeta{Title: "Typography Test", Build: "1.60.1.71619"}).Render(context.Background(), &shell); err != nil {
		t.Fatalf("render Shell: %v", err)
	}
	shellBody := shell.String()
	if strings.Contains(shellBody, "text-[11px]") {
		t.Errorf("Shell output contains text-[11px]")
	}
	shellDoc, err := goquery.NewDocumentFromReader(strings.NewReader(shellBody))
	if err != nil {
		t.Fatalf("parse Shell HTML: %v", err)
	}
	omnibarBtn := shellDoc.Find("button.mode-pill")
	if omnibarBtn.Length() != 1 {
		t.Fatalf("button.mode-pill count = %d, want 1", omnibarBtn.Length())
	}
	if cls, _ := omnibarBtn.Attr("class"); !strings.Contains(cls, "text-xs") {
		t.Errorf("omnibar button class = %q, want text-xs", cls)
	}
	buildChip := shellDoc.Find("summary.build-chip")
	if buildChip.Length() != 1 {
		t.Fatalf("summary.build-chip count = %d, want 1", buildChip.Length())
	}
	if cls, _ := buildChip.Attr("class"); !strings.Contains(cls, "text-xs") {
		t.Errorf("build chip class = %q, want text-xs", cls)
	}

	// 2. Global provenance drawer: summary, conflict badge, and body use text-xs.
	var drawer strings.Builder
	row := oracle2.FieldRow{
		Kind:           "item",
		EntityID:       "10057",
		Property:       "name",
		ValueJSON:      `"Thunderfury, Blessed Blade of the Windseeker"`,
		Rank:           "1",
		Layer:          "world:questie",
		StatementCount: 2,
		AllStatements:  "[]",
	}
	if err := ProvenanceDrawer(row, []oracle2.StatementRow{}).Render(context.Background(), &drawer); err != nil {
		t.Fatalf("render ProvenanceDrawer: %v", err)
	}
	drawerBody := drawer.String()
	if strings.Contains(drawerBody, "text-[11px]") {
		t.Errorf("ProvenanceDrawer output contains text-[11px]")
	}
	drawerDoc, err := goquery.NewDocumentFromReader(strings.NewReader(drawerBody))
	if err != nil {
		t.Fatalf("parse ProvenanceDrawer HTML: %v", err)
	}
	summary := drawerDoc.Find("details.prov-drawer > summary")
	if summary.Length() != 1 {
		t.Fatalf("details.prov-drawer > summary count = %d, want 1", summary.Length())
	}
	if cls, _ := summary.Attr("class"); !strings.Contains(cls, "text-xs") {
		t.Errorf("drawer summary class = %q, want text-xs", cls)
	}
	badge := drawerDoc.Find("details.prov-drawer > summary .badge")
	if badge.Length() != 1 {
		t.Fatalf("conflict badge count = %d, want 1", badge.Length())
	}
	if cls, _ := badge.Attr("class"); !strings.Contains(cls, "text-xs") {
		t.Errorf("conflict badge class = %q, want text-xs", cls)
	}
	body := drawerDoc.Find("details.prov-drawer > div")
	if body.Length() != 1 {
		t.Fatalf("drawer body count = %d, want 1", body.Length())
	}
	if cls, _ := body.Attr("class"); !strings.Contains(cls, "text-xs") {
		t.Errorf("drawer body class = %q, want text-xs", cls)
	}
}
