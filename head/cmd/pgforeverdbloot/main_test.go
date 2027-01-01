package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/pgforeverdbloot"
)

func TestRunMainDispatchAndFlagGuards(t *testing.T) {
	if rc := runMain(nil); rc != 2 {
		t.Fatalf("empty args rc = %d, want 2", rc)
	}
	if rc := runMain([]string{"bogus"}); rc != 2 {
		t.Fatalf("unknown subcommand rc = %d, want 2", rc)
	}
	if rc := runMain([]string{"run", "--artifact", "x", "--dsn", "postgres://127.0.0.1:1/nope"}); rc != 2 {
		t.Fatalf("run with --artifact rc = %d, want 2", rc)
	}
	if rc := runMain([]string{"run", "--sha256", "x", "--dsn", "postgres://127.0.0.1:1/nope"}); rc != 2 {
		t.Fatalf("run with --sha256 rc = %d, want 2", rc)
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

func TestPinnedConstantsMatchCoreArtifact(t *testing.T) {
	if pgforeverdbloot.PinnedSHA256 != "939f51a1ed5f7631f6b1d846d6a086f279ff295ff356447a597c4ba79632efee" {
		t.Fatalf("PinnedSHA256 = %s", pgforeverdbloot.PinnedSHA256)
	}
}
