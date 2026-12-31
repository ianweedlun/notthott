package main

import (
	"context"
	"testing"
)

func TestCLIAppSubcommands(t *testing.T) {
	app := buildApp()
	if len(app.Commands) != 17 {
		t.Fatalf("expected 17 subcommands, got %d", len(app.Commands))
	}
	want := map[string]bool{
		"serve": true, "world-import": true, "import-polestar": true, "import-eglink": true,
		"import-cjber": true, "import-foreverdb": true, "import-blizzardapi": true,
		"oracle": true, "oracle2load": true, "reprohash": true, "manifest": true,
		"item": true, "spell": true, "ask": true, "search": true, "gaps": true, "cookbook": true,
	}
	for _, c := range app.Commands {
		if !want[c.Name] {
			t.Errorf("unexpected subcommand %q", c.Name)
		}
		delete(want, c.Name)
	}
	for k := range want {
		t.Errorf("missing expected subcommand %q", k)
	}
}

func TestCLIGapsOffline(t *testing.T) {
	app := buildApp()
	if err := app.Run(context.Background(), []string{"notthott", "gaps"}); err != nil {
		t.Fatalf("gaps command failed: %v", err)
	}
}
