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
	if code := runMain([]string{"run", "--dsn", "postgres://x", "--eglink-sqlite", "y"}); code == 0 {
		t.Fatal("run --eglink-sqlite should exit non-zero")
	}
	if code := runMain([]string{"run", "--dsn", "postgres://x", "--ff-sqlite", "y"}); code == 0 {
		t.Fatal("run --ff-sqlite should exit non-zero")
	}
}

func TestIngestSHA2MismatchRefusedBeforeDB(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bad.sqlite")
	if err := os.WriteFile(p, []byte("corrupt"), 0644); err != nil {
		t.Fatal(err)
	}
	if code := runMain([]string{"ingest", "--dsn", "postgres://invalid.invalid/x", "--eglink-sqlite", p}); code == 0 {
		t.Fatal("ingest with corrupt eglink sqlite should exit non-zero")
	}
	if code := runMain([]string{"ingest", "--dsn", "postgres://invalid.invalid/x", "--ff-sqlite", p}); code == 0 {
		t.Fatal("ingest with corrupt ff sqlite should exit non-zero")
	}
	// Bad FF source dir (missing LICENSE-DATA.txt etc.) must refuse before DB.
	if code := runMain([]string{"ingest", "--dsn", "postgres://invalid.invalid/x", "--ff-source-dir", t.TempDir()}); code == 0 {
		t.Fatal("ingest with bad ff source dir should exit non-zero")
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
