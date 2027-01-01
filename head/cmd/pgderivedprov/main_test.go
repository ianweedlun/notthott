package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func captureStdoutStderr(fn func() int) (int, string, string) {
	oldOut, oldErr := os.Stdout, os.Stderr
	rOut, wOut, _ := os.Pipe()
	rErr, wErr, _ := os.Pipe()
	os.Stdout, os.Stderr = wOut, wErr
	defer func() {
		os.Stdout, os.Stderr = oldOut, oldErr
	}()
	var bOut, bErr bytes.Buffer
	chOut := make(chan struct{})
	chErr := make(chan struct{})
	go func() { _, _ = io.Copy(&bOut, rOut); close(chOut) }()
	go func() { _, _ = io.Copy(&bErr, rErr); close(chErr) }()
	rc := fn()
	wOut.Close()
	wErr.Close()
	<-chOut
	<-chErr
	rOut.Close()
	rErr.Close()
	return rc, bOut.String(), bErr.String()
}

func TestNoRunSubcommandAndHelpListsOnlyIngest(t *testing.T) {
	rc, _, _ := captureStdoutStderr(func() int {
		return runMain([]string{"run", "--dsn", "postgres://127.0.0.1:1/x", "--apply"})
	})
	if rc == 0 {
		t.Fatal("run subcommand must exit non-zero")
	}
	rc, _, _ = captureStdoutStderr(func() int {
		return runMain([]string{"backfill"})
	})
	if rc == 0 {
		t.Fatal("unknown subcommand must exit non-zero")
	}
	rc, _, _ = captureStdoutStderr(func() int { return runMain(nil) })
	if rc == 0 {
		t.Fatal("no subcommand must exit non-zero")
	}

	rc, out, _ := captureStdoutStderr(func() int { return runMain([]string{"--help"}) })
	if rc != 0 {
		t.Fatalf("--help rc = %d, want 0", rc)
	}
	if !strings.Contains(out, "ingest") {
		t.Fatalf("--help output missing ingest: %q", out)
	}
	for _, bad := range []string{"run", "project", "backfill", "sync"} {
		if strings.Contains(out, bad) {
			t.Fatalf("--help output mentions %q: %q", bad, out)
		}
	}

	// Source check: main.go switch has no case "run".
	b, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), `case "run"`) {
		t.Fatal("main.go has case \"run\"")
	}
}

func TestIngestPinMismatchFailsBeforeAnyDBConnection(t *testing.T) {
	dir := t.TempDir()
	badFile := filepath.Join(dir, "corrupt.bin")
	if err := os.WriteFile(badFile, []byte("corrupted content"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Also 1-byte corrupt copy of real pinned files when present on this host.
	corruptCopy := func(real string) string {
		b, err := os.ReadFile(real)
		if err != nil {
			return badFile
		}
		cp := append(append([]byte(nil), b...), byte('!')) // 1 extra byte changes sha256
		p := filepath.Join(dir, filepath.Base(real)+".corrupt")
		if err := os.WriteFile(p, cp, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	baseArgs := []string{
		"ingest", "--dsn", "postgres://127.0.0.1:1/unreachable_db?connect_timeout=1",
		"--apply",
	}
	cases := [][]string{
		append(append([]string{}, baseArgs...), "--anchors-json", corruptCopy("/home/ian/notthott-data/zone-level-anchors-forever-2026-12-26.json")),
		append(append([]string{}, baseArgs...), "--client-sqlite", corruptCopy("/home/ian/notthott-data/wowf-1.60.1.71619.sqlite")),
		append(append([]string{}, baseArgs...), "--ffdb-sqlite", corruptCopy("/home/ian/notthott-data/foreverfraddons-4d1999f.sqlite")),
		append(append([]string{}, baseArgs...), "--notthott-license", corruptCopy("/home/ian/projects/notthott/LICENSE")),
		// Wrong paths also fail pin verification before DB connect.
		append(append([]string{}, baseArgs...), "--anchors-json", filepath.Join(dir, "missing.json")),
	}
	for i, args := range cases {
		rc, _, errOut := captureStdoutStderr(func() int { return runMain(args) })
		if rc == 0 {
			t.Fatalf("case %d: corrupt pin input exited 0", i)
		}
		if !strings.Contains(errOut, "pin") && !strings.Contains(errOut, "sha256") && !strings.Contains(errOut, "no such file") {
			t.Fatalf("case %d: error %q does not look like pre-DB pin failure", i, errOut)
		}
	}
}

func TestIngestRejectsUnknownFlagsAndExtraArgs(t *testing.T) {
	rc, _, _ := captureStdoutStderr(func() int {
		return runMain([]string{"ingest", "--bogus-flag", "1"})
	})
	if rc == 0 {
		t.Fatal("unknown flag should exit non-zero")
	}
	rc, _, _ = captureStdoutStderr(func() int {
		return runMain([]string{"ingest", "extra-positional"})
	})
	if rc == 0 {
		t.Fatal("extra positional arg should exit non-zero")
	}
}
