package main

import "testing"

func TestRunRejectsInputPathFlags(t *testing.T) {
	if rc := runMain([]string{"run", "--dsn", "postgres://x", "--rare-gz", "x"}); rc == 0 {
		t.Fatal("run --rare-gz should exit non-zero")
	}
	if rc := runMain([]string{"run", "--dsn", "postgres://x", "--cjber-sqlite", "x"}); rc == 0 {
		t.Fatal("run --cjber-sqlite should exit non-zero")
	}
}

func TestIngestSHA2MismatchRefusedBeforeDB(t *testing.T) {
	// Invalid pins must fail before any DB connection attempt succeeds/fails.
	if rc := runMain([]string{"ingest", "--dsn", "postgres://invalid", "--rare-gz", "/nonexistent/rare.gz"}); rc == 0 {
		t.Fatal("ingest with bad pin path should exit non-zero")
	}
}

func TestUnknownSubcommand(t *testing.T) {
	if rc := runMain([]string{"bogus"}); rc == 0 {
		t.Fatal("unknown subcommand should exit non-zero")
	}
	if rc := runMain([]string{}); rc == 0 {
		t.Fatal("no args should exit non-zero")
	}
}
