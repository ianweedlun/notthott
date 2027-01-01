package pgguard

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const serverBinLocalPrefix = "github.com/ianweedlun/notthott/head/"
const serverBinRecipesPkg = "github.com/ianweedlun/notthott/head/internal/pipeline/recipes"

// serverBinIsSQLiteImport reports whether an import path is a SQLite driver.
func serverBinIsSQLiteImport(p string) bool {
	return strings.Contains(p, "modernc.org/sqlite") ||
		strings.Contains(p, "glebarez/sqlite") ||
		strings.Contains(p, "mattn/go-sqlite3")
}

// serverBinIsForbiddenImport reports whether an import path must never appear
// in the non-test closure of cmd/notthott-serve.
func serverBinIsForbiddenImport(p string) bool {
	if serverBinIsSQLiteImport(p) {
		return true
	}
	if p == "net/http/httptest" {
		return true
	}
	if strings.HasPrefix(p, serverBinLocalPrefix+"internal/pgsidecar") {
		return true
	}
	if p == serverBinLocalPrefix+"internal/gatekit" {
		return true
	}
	if strings.HasPrefix(p, serverBinLocalPrefix+"internal/pipeline/") && p != serverBinRecipesPkg {
		return true
	}
	return false
}

func serverBinViolations(imports []string) []string {
	var out []string
	for _, imp := range imports {
		if serverBinIsForbiddenImport(imp) {
			out = append(out, imp)
		}
	}
	sort.Strings(out)
	return out
}

type serverBinClosure struct {
	packages map[string]bool   // local pkgs visited
	imports  map[string]bool   // every import literal seen
	files    []string          // non-test .go files visited
	fileText map[string]string // path -> contents (for http.Server check)
}

// buildServerBinClosure walks the transitive non-test import closure of
// startPkg (a local module import path) starting under headDir.
func buildServerBinClosure(t *testing.T, head, startPkg string) *serverBinClosure {
	t.Helper()
	closure := &serverBinClosure{
		packages: map[string]bool{},
		imports:  map[string]bool{},
		fileText: map[string]string{},
	}
	queue := []string{startPkg}
	for len(queue) > 0 {
		pkg := queue[0]
		queue = queue[1:]
		if closure.packages[pkg] {
			continue
		}
		closure.packages[pkg] = true
		rel := strings.TrimPrefix(pkg, serverBinLocalPrefix)
		dir := filepath.Join(head, filepath.FromSlash(rel))
		entries, err := os.ReadDir(dir)
		if err != nil {
			// External or missing dirs are not walked; only local pkgs queue.
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			name := e.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			full := filepath.Join(dir, name)
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, full, nil, parser.ImportsOnly|parser.SkipObjectResolution)
			if err != nil {
				t.Fatalf("parse %s: %v", full, err)
			}
			relFile, _ := filepath.Rel(head, full)
			closure.files = append(closure.files, filepath.ToSlash(relFile))
			if data, err := os.ReadFile(full); err == nil {
				closure.fileText[full] = string(data)
			}
			for _, imp := range f.Imports {
				p, err := strconv.Unquote(imp.Path.Value)
				if err != nil {
					p = strings.Trim(imp.Path.Value, "`\"")
				}
				closure.imports[p] = true
				if strings.HasPrefix(p, serverBinLocalPrefix) && !closure.packages[p] {
					queue = append(queue, p)
				}
			}
		}
	}
	return closure
}

func TestServerBinaryHasNoSQLiteOrOfflinePipelineDeps(t *testing.T) {
	head := headDir(t)
	// Verify module line matches the expected local prefix.
	modData, err := os.ReadFile(filepath.Join(head, "go.mod"))
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	if !strings.Contains(string(modData), "module github.com/ianweedlun/notthott/head") {
		t.Fatalf("unexpected module in %s/go.mod", head)
	}

	start := serverBinLocalPrefix + "cmd/notthott-serve"
	closure := buildServerBinClosure(t, head, start)

	var imports []string
	for imp := range closure.imports {
		imports = append(imports, imp)
	}
	if violations := serverBinViolations(imports); len(violations) > 0 {
		t.Fatalf("cmd/notthott-serve non-test closure has %d forbidden imports: %v", len(violations), violations)
	}

	// recipes, if present, must itself be pure: no other pipeline/ or sqlite.
	if closure.packages[serverBinRecipesPkg] {
		recipes := buildServerBinClosure(t, head, serverBinRecipesPkg)
		var rImports []string
		for imp := range recipes.imports {
			rImports = append(rImports, imp)
			if strings.HasPrefix(imp, serverBinLocalPrefix+"internal/pipeline/") {
				t.Fatalf("internal/pipeline/recipes imports other pipeline pkg %q", imp)
			}
			if serverBinIsSQLiteImport(imp) {
				t.Fatalf("internal/pipeline/recipes imports sqlite %q", imp)
			}
		}
		_ = rImports
	}

	// Belt-and-braces: no http.Server{ literal in non-test closure files.
	for _, f := range closure.files {
		text := closure.fileText[filepath.Join(head, filepath.FromSlash(f))]
		if strings.Contains(text, "http.Server{") {
			t.Fatalf("non-test closure file %s contains http.Server{", f)
		}
	}
	if len(closure.files) == 0 {
		t.Fatal("empty server binary closure")
	}
}

func TestServerBinaryDepsLogicSelfTest(t *testing.T) {
	cases := []struct {
		imp       string
		forbidden bool
	}{
		{"modernc.org/sqlite", true},
		{"modernc.org/sqlite/vtab", true},
		{"modernc.org/sqlite/lib", true},
		{"github.com/ianweedlun/notthott/head/internal/pgsidecarbuilddiff", true},
		{"github.com/ianweedlun/notthott/head/internal/pipeline/client", true},
		{"github.com/ianweedlun/notthott/head/internal/pipeline/recipes", false},
		{"net/http/httptest", true},
		{"net/http", false},
		{"github.com/ianweedlun/notthott/head/internal/gatekit", true},
		{"github.com/ianweedlun/notthott/head/internal/platform", false},
		{"github.com/jackc/pgx/v5/pgxpool", false},
	}
	for _, c := range cases {
		if got := serverBinIsForbiddenImport(c.imp); got != c.forbidden {
			t.Errorf("serverBinIsForbiddenImport(%q) = %v, want %v", c.imp, got, c.forbidden)
		}
	}
	if v := serverBinViolations([]string{"net/http", "github.com/ianweedlun/notthott/head/internal/pipeline/recipes"}); len(v) != 0 {
		t.Errorf("clean list flagged: %v", v)
	}
	if v := serverBinViolations([]string{"modernc.org/sqlite/vtab"}); len(v) != 1 {
		t.Errorf("sqlite/vtab not flagged: %v", v)
	}
}
