package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAllowWriteCmd(t *testing.T) {
	if err := AllowWrite("oracle_v3_gqfill_f882c777", false, false, ""); err != nil {
		t.Fatal(err)
	}
	if err := AllowWrite("oracle_v3_gqfill_f882c777", true, false, ""); err == nil {
		t.Fatal("prod apply without flags accepted")
	}
	if err := AllowWrite("oracle_v3_gqfill_f882c777", true, true, "oracle_v3_gqfill_f882c777"); err != nil {
		t.Fatal(err)
	}
	if err := AllowWrite("somelocaldb", true, false, ""); err != nil {
		t.Fatal(err)
	}
}

func TestValidateFlags(t *testing.T) {
	if _, err := validateFlags("world:cmangos", false, "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := validateFlags("world:cmangos", false, "0000000000000000000000000000000000000000000000000000000000000000", false); err == nil {
		t.Fatal("expect-reprohash with dry-run accepted")
	}
	if _, err := validateFlags("world:cmangos", false, "", true); err == nil {
		t.Fatal("expect-unchanged with dry-run accepted")
	}
	if _, err := validateFlags("world:cmangos", true, "nothex", false); err == nil {
		t.Fatal("non-hex expect-reprohash accepted")
	}
	if _, err := validateFlags("bogus-layer", true, "", false); err == nil {
		t.Fatal("unregistered layer accepted")
	}
	if _, err := validateFlags("world:cmangos,annot:whatitdrops", true, "1ebb912efe4db3f65935ef1259280dcbf85e8767ab89314d60ff7c9c91a07341", true); err != nil {
		t.Fatal(err)
	}
}

func TestDefaultDSNEnvPrecedence(t *testing.T) {
	t.Setenv("NOTTHOTT_DSN", "postgres://example/notthott_dsn")
	t.Setenv("DATABASE_URL", "postgres://example/database_url")
	if got := defaultDSN(); got != "postgres://example/notthott_dsn" {
		t.Fatalf("defaultDSN=%q", got)
	}
	t.Setenv("NOTTHOTT_DSN", "")
	if got := defaultDSN(); got != "postgres://example/database_url" {
		t.Fatalf("defaultDSN fallback=%q", got)
	}
}

func headDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("no go.mod at or above %q", dir)
		}
		dir = parent
	}
}

func TestGoDepsNoSQLite(t *testing.T) {
	head := headDir(t)
	cmd := exec.Command("go", "list", "-deps", "./cmd/pgcanonpromote")
	cmd.Dir = head
	cmd.Env = append(os.Environ(), "TMPDIR=/home/ian/notthott-backups/go-tmp", "GOTMPDIR=/home/ian/notthott-backups/go-tmp")
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			t.Fatalf("go list: %v\n%s", err, string(ee.Stderr))
		}
		t.Fatalf("go list: %v", err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "modernc.org/sqlite") || strings.Contains(line, "modernc.org/sqlite") {
			t.Fatalf("sqlite dep in go list: %s", line)
		}
	}
}
