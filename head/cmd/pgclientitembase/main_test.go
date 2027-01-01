package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRunRejectsSQLiteFlag(t *testing.T) {
	if code := runMain([]string{"run", "--dsn", "postgres://x", "--sqlite", "y"}); code == 0 {
		t.Fatal("run --sqlite should exit non-zero")
	}
}

func TestIngestSHA2MismatchRefusedBeforeDB(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bad.sqlite")
	if err := os.WriteFile(p, []byte("corrupt"), 0644); err != nil {
		t.Fatal(err)
	}
	// Bogus DSN: SHA check happens before DB open, so still non-zero (and not panic).
	if code := runMain([]string{"ingest", "--dsn", "postgres://invalid.invalid/x", "--sqlite", p}); code == 0 {
		t.Fatal("ingest with corrupt sqlite should exit non-zero")
	}
}

func TestUnknownSubcommand(t *testing.T) {
	if code := runMain([]string{"bogus"}); code == 0 {
		t.Fatal("unknown subcommand should fail")
	}
	if code := runMain(nil); code == 0 {
		t.Fatal("no subcommand should fail")
	}
}
