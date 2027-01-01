package pgderivedprov

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var forbiddenTables = []string{
	"statement_assertions",
	"assertion_references",
	"assertion_qualifiers",
	"statements",
	"qualifiers",
	"entities",
	"field_provenance_mat",
	"source_domain_stats",
}

var allowedWriteTargets = map[string]bool{
	"public.source_registry":         true,
	"public.source_snapshots":        true,
	"public.source_records":          true,
	"public.source_license_evidence": true,
}

var (
	reForbiddenDML = regexp.MustCompile(`(?i)\b(?:INSERT\s+INTO|UPDATE|DELETE\s+FROM|TRUNCATE(?:\s+TABLE)?|MERGE\s+INTO|COPY)\s+(?:ONLY\s+)?(?:public\.)?"?(statement_assertions|assertion_references|assertion_qualifiers|statements|qualifiers|entities|field_provenance_mat|source_domain_stats)\b`)
	reWriteTarget  = regexp.MustCompile(`(?i)\b(INSERT\s+INTO|UPDATE|DELETE\s+FROM)\s+([a-zA-Z0-9_."]+)`)
)

func scanNonTestSource(fileLabel, src string, extraAllowedImports map[string]bool) []string {
	var problems []string
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, fileLabel, src, 0)
	if err != nil {
		return []string{fileLabel + ": parse error: " + err.Error()}
	}
	for _, imp := range f.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			problems = append(problems, fileLabel+": bad import "+imp.Path.Value)
			continue
		}
		if p == "os/exec" {
			problems = append(problems, fileLabel+": forbidden os/exec import")
		}
		first := strings.Split(p, "/")[0]
		isStdlib := !strings.Contains(first, ".")
		allowedExt := map[string]bool{
			"github.com/jackc/pgx/v5/pgxpool": true,
			"modernc.org/sqlite":              true,
		}
		for k, v := range extraAllowedImports {
			allowedExt[k] = v
		}
		if !isStdlib && !allowedExt[p] {
			problems = append(problems, fileLabel+": forbidden non-test import "+p)
		}
	}
	norm := strings.Join(strings.Fields(src), " ")
	if m := reForbiddenDML.FindStringSubmatch(norm); m != nil {
		problems = append(problems, fileLabel+": forbidden DML on "+m[1])
	}
	upperNorm := strings.ToUpper(norm)
	for _, tbl := range forbiddenTables {
		tu := strings.ToUpper(tbl)
		for _, prefix := range []string{"INSERT INTO PUBLIC." + tu, "INSERT INTO " + tu, "DELETE FROM PUBLIC." + tu, "DELETE FROM " + tu, "UPDATE PUBLIC." + tu, "UPDATE " + tu} {
			if strings.Contains(upperNorm, prefix) {
				problems = append(problems, fileLabel+": forbidden DML pattern "+prefix)
			}
		}
	}
	for _, m := range reWriteTarget.FindAllStringSubmatch(norm, -1) {
		verb := strings.ToUpper(m[1])
		target := strings.Trim(strings.ToLower(m[2]), `"`)
		if !strings.HasPrefix(target, "public.") {
			target = "public." + target
		}
		if verb == "UPDATE" {
			problems = append(problems, fileLabel+": UPDATE not allowed (insert-only / delete-stale design): "+target)
		}
		if !allowedWriteTargets[target] {
			problems = append(problems, fileLabel+": write target not allowed: "+target)
		}
	}
	return problems
}

func TestSourceScanVaultOnlyAndImports(t *testing.T) {
	dirs := []struct {
		dir     string
		allowed map[string]bool
	}{
		{".", map[string]bool{}},
		{filepath.Join("..", "..", "cmd", "pgderivedprov"), map[string]bool{
			"github.com/ianweedlun/notthott/head/internal/pgderivedprov": true,
		}},
	}
	scanned := 0
	for _, d := range dirs {
		entries, err := os.ReadDir(d.dir)
		if err != nil {
			t.Fatalf("readdir %s: %v", d.dir, err)
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			p := filepath.Join(d.dir, name)
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			scanned++
			for _, prob := range scanNonTestSource(p, string(b), d.allowed) {
				t.Error(prob)
			}
			// Explicit pin-note grep requirement: zero INSERT INTO public.statement_assertions etc.
			upper := strings.ToUpper(string(b))
			for _, tbl := range forbiddenTables {
				ins := "INSERT INTO PUBLIC." + strings.ToUpper(tbl)
				if strings.Contains(upper, ins) {
					t.Errorf("grep %s found in %s", ins, p)
				}
			}
		}
	}
	if scanned < 3 {
		t.Fatalf("scanned only %d non-test files (expected constants, records, pg + cmd main)", scanned)
	}
}

func TestSourceScanSelfTestCatchesViolations(t *testing.T) {
	badSources := []string{
		"package x\nvar q = `INSERT INTO public.statement_assertions (kind) VALUES ($1)`\n",
		"package x\nvar q = `INSERT INTO statement_assertions (kind) VALUES ($1)`\n",
		"package x\nvar q = `DELETE FROM public.assertion_references WHERE assertion_id=1`\n",
		"package x\nvar q = `DELETE FROM public.statements WHERE id=1`\n",
		"package x\nvar q = `UPDATE public.entities SET name='x'`\n",
		"package x\nvar q = `UPDATE public.qualifiers SET value=1`\n",
		"package x\nvar q = `INSERT INTO public.field_provenance_mat VALUES (1)`\n",
		"package x\nvar q = `TRUNCATE public.source_domain_stats`\n",
		"package x\nimport \"os/exec\"\n",
		"package x\nimport \"github.com/jackc/pgx/v5\"\n",
	}
	// Real code strings with forbidden DML or imports must all fail.
	for i, s := range badSources {
		if probs := scanNonTestSource("bad.go", s, nil); len(probs) == 0 {
			t.Errorf("bad source #%d not flagged: %s", i, s)
		}
	}
	good := "package x\nimport (\"context\"; \"github.com/jackc/pgx/v5/pgxpool\")\nvar _ = context.Background\nvar _ = pgxpool.New\nvar q = `INSERT INTO public.source_records (snapshot_id) VALUES ($1) ON CONFLICT DO NOTHING`\nvar q2 = `DELETE FROM public.source_snapshots WHERE snapshot_id=$1`\nvar q3 = `SELECT count(*) FROM public.statement_assertions`\n"
	// Note: SELECT on statement_assertions is allowed by DML scan; our non-test
	// code does not even contain that SELECT, asserted separately below.
	if probs := scanNonTestSource("good.go", good, nil); len(probs) != 0 {
		t.Errorf("clean source flagged: %v", probs)
	}

	// Our non-test source never even names statement_assertions outside the
	// mandated registry notes literal.
	for _, fn := range []string{"pg.go", "records.go"} {
		b, err := os.ReadFile(fn)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "statement_assertions") || strings.Contains(string(b), "assertion_") {
			t.Errorf("%s references assertion tables", fn)
		}
	}
}
