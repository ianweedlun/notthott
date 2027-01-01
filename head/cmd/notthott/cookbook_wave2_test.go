package main

import (
	"testing"

	"github.com/urfave/cli/v3"
)

func findSubcommand(cmd *cli.Command, name string) *cli.Command {
	for _, c := range cmd.Commands {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func hasFlag(cmd *cli.Command, name string) bool {
	for _, f := range cmd.Flags {
		for _, n := range f.Names() {
			if n == name {
				return true
			}
		}
	}
	return false
}

func TestWave2CommandsRegistered(t *testing.T) {
	cb := cookbookCommand()
	ingest := findSubcommand(cb, "wave2-ingest")
	if ingest == nil {
		t.Fatal("wave2-ingest not registered under cookbook")
	}
	run := findSubcommand(cb, "wave2-run")
	if run == nil {
		t.Fatal("wave2-run not registered under cookbook")
	}
	for _, f := range []string{"dsn", "client-sqlite", "classic-sqlite", "apply"} {
		if !hasFlag(ingest, f) {
			t.Fatalf("wave2-ingest missing flag %s", f)
		}
	}
	for _, f := range []string{"dsn", "apply"} {
		if !hasFlag(run, f) {
			t.Fatalf("wave2-run missing flag %s", f)
		}
	}
	if hasFlag(run, "client-sqlite") {
		t.Fatal("wave2-run must not have client-sqlite flag")
	}
	if hasFlag(run, "classic-sqlite") {
		t.Fatal("wave2-run must not have classic-sqlite flag")
	}
	// Top-level count unchanged (main.go 0-byte guard relies on this).
	if len(buildApp().Commands) != 17 {
		t.Fatalf("top-level commands = %d want 17", len(buildApp().Commands))
	}
}
