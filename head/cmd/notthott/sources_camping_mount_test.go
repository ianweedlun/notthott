package main

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/surfaces/camping"
	"github.com/ianweedlun/notthott/head/internal/surfaces/sources"
)

func TestCampingAndSourcesRoutesMounted(t *testing.T) {
	camp := camping.Routes()
	if len(camp) != 1 || camp[0].Method != http.MethodGet || camp[0].Pattern != "/camping" || camp[0].Handler == nil {
		t.Fatalf("camping.Routes() = %+v, want one GET /camping with handler", camp)
	}
	src := sources.Routes()
	if len(src) != 1 || src[0].Method != http.MethodGet || src[0].Pattern != "/sources" || src[0].Handler == nil {
		t.Fatalf("sources.Routes() = %+v, want one GET /sources with handler", src)
	}
	if camp[0].Pattern == src[0].Pattern {
		t.Fatalf("camping and sources patterns collide: %q", camp[0].Pattern)
	}

	// The mount itself: main.go must pass both route sets to the router and
	// wire camping's icon dir with the same expression as sibling packages.
	raw, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatalf("read main.go: %v", err)
	}
	body := string(raw)
	for _, want := range []string{
		"camping.Routes(),",
		"sources.Routes(),",
		`camping.SetIconDir(cmd.String("icons-dir"))`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("main.go missing %q (route/icon mount not wired)", want)
		}
	}
	if strings.Count(body, "camping.Routes(),") != 1 || strings.Count(body, "sources.Routes(),") != 1 {
		t.Errorf("main.go must mount camping.Routes() and sources.Routes() exactly once each")
	}
}
