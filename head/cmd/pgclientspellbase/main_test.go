package main

import "testing"

func TestRunFlagSetRejectsSQLiteFlag(t *testing.T) {
	var f runFlags
	fs := newRunFlagSet(&f)
	if err := fs.Parse([]string{"--sqlite", "/tmp/x.sqlite"}); err == nil {
		t.Fatal("--sqlite accepted on run subcommand")
	}
}

func TestRunFlagSetAcceptsApply(t *testing.T) {
	var f runFlags
	fs := newRunFlagSet(&f)
	if err := fs.Parse([]string{"--apply", "--dsn", "postgres://example/db"}); err != nil {
		t.Fatal(err)
	}
	if !f.apply || f.dsn == "" {
		t.Errorf("flags=%+v", f)
	}
}

func TestIngestFlagSetDefaults(t *testing.T) {
	var f ingestFlags
	fs := newIngestFlagSet(&f)
	if err := fs.Parse([]string{}); err != nil {
		t.Fatal(err)
	}
	if f.apply {
		t.Error("ingest default apply=true")
	}
	if f.sqlite == "" {
		t.Error("ingest default sqlite empty")
	}
}

func TestUnknownSubcommand(t *testing.T) {
	if code := run([]string{"bogus"}); code == 0 {
		t.Fatal("unknown subcommand accepted")
	}
	if code := run([]string{}); code == 0 {
		t.Fatal("missing subcommand accepted")
	}
}
