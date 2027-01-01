package runtimecmd

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/urfave/cli/v3"
)

func commandNames(cmds []*cli.Command) []string {
	var out []string
	for _, c := range cmds {
		out = append(out, c.Name)
	}
	return out
}

func findFlag(cmd *cli.Command, name string) cli.Flag {
	for _, f := range cmd.Flags {
		for _, n := range f.Names() {
			if n == name {
				return f
			}
		}
	}
	return nil
}

func TestRuntimeCommandsShape(t *testing.T) {
	if got := ServeCommand().Name; got != "serve" {
		t.Fatalf("ServeCommand name %q", got)
	}
	if got := AskCommand().Name; got != "ask" {
		t.Fatalf("AskCommand name %q", got)
	}
	if got := AskCommand().ArgsUsage; got != "<query>" {
		t.Fatalf("AskCommand ArgsUsage %q", got)
	}
	if got := ReprohashCommand().Name; got != "reprohash" {
		t.Fatalf("ReprohashCommand name %q", got)
	}
	if got := ManifestCommand().Name; got != "manifest" {
		t.Fatalf("ManifestCommand name %q", got)
	}
	// serve flags exact names/defaults.
	serve := ServeCommand()
	wantFlags := map[string]string{
		"addr":        ":8124",
		"icons-dir":   "/home/ian/notthott-icons",
		"map-art-dir": "",
		"models-dir":  "",
	}
	for name, wantVal := range wantFlags {
		f := findFlag(serve, name)
		if f == nil {
			t.Fatalf("serve missing flag %q", name)
		}
		sf, ok := f.(*cli.StringFlag)
		if !ok {
			t.Fatalf("serve flag %q type %T", name, f)
		}
		if sf.Value != wantVal {
			t.Errorf("serve flag %q default %q, want %q", name, sf.Value, wantVal)
		}
	}
	if findFlag(serve, "dsn") == nil {
		t.Fatal("serve missing dsn flag")
	}
	// Helpers.
	if _, err := OpenPool(context.Background(), ""); err == nil {
		t.Fatal("OpenPool empty dsn should error")
	}
	if f := DSNFlag(); f == nil {
		t.Fatal("DSNFlag nil")
	}
}

// TestServeWiringMovedVerbatim asserts the mount test strings that used to
// live in cmd/notthott/main.go now live in runtimecmd/commands.go.
func TestServeWiringMovedVerbatim(t *testing.T) {
	raw, err := os.ReadFile("commands.go")
	if err != nil {
		t.Fatalf("read commands.go: %v", err)
	}
	body := string(raw)
	for _, want := range []string{"camping.Routes(),", "sources.Routes(),", `camping.SetIconDir(cmd.String("icons-dir"))`} {
		if !strings.Contains(body, want) {
			t.Errorf("commands.go missing %q", want)
		}
	}
	if strings.Count(body, "camping.Routes(),") != 1 || strings.Count(body, "sources.Routes(),") != 1 {
		t.Errorf("commands.go must mount camping/sources exactly once each")
	}
}
