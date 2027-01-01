package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRunMainDispatchAndFlagGuards(t *testing.T) {
	if rc := runMain(nil); rc != 2 {
		t.Fatalf("empty args rc = %d, want 2", rc)
	}
	if rc := runMain([]string{"bogus"}); rc != 2 {
		t.Fatalf("unknown subcommand rc = %d, want 2", rc)
	}
	// run must reject input-path flags: Ledger run reads Vault only.
	if rc := runMain([]string{"run", "--artifact", "x", "--dsn", "postgres://127.0.0.1:1/nope"}); rc != 2 {
		t.Fatalf("run with --artifact rc = %d, want 2", rc)
	}
	if rc := runMain([]string{"run", "--rare-gz", "x", "--dsn", "postgres://127.0.0.1:1/nope"}); rc != 2 {
		t.Fatalf("run with --rare-gz rc = %d, want 2", rc)
	}
}

func TestIngestRejectsBadArtifactBeforeConnecting(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "bad.json.gz")
	if err := os.WriteFile(bad, []byte("corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	// DSN points nowhere; pin failure must trigger before any DB dial.
	if rc := runMain([]string{"ingest", "--artifact", bad, "--dsn", "postgres://127.0.0.1:1/nope?connect_timeout=1", "--apply"}); rc != 1 {
		t.Fatalf("corrupt artifact rc = %d, want 1", rc)
	}
}
