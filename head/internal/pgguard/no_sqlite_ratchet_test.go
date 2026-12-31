package pgguard

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Single-PG ratchet (Wave 0): forbid NEW runtime SQLite references and NEW
// embedded dataset JSON in the scanned runtime packages. The known lists
// below are the exact legacy offenders on the base commit; cleanup waves
// remove entries as they delete the underlying references, until the lists
// are empty. File-path keys (no line numbers) so unrelated edits never
// perturb the ratchet.

var knownLegacySQLiteFiles = []string{
	"internal/oracle2/layers_held.go",
	"internal/oracle2/loader.go",
	"internal/oracle2/queries.go",
	"internal/oracle2/surfaces_c.go",
	"internal/oracle2/trainer_api.go",
	"internal/oracle2/trainers_in_place.go",
	"internal/surfaces/diff/builddiff.go",
	"internal/surfaces/records/browse_columns.go",
	"internal/surfaces/records/browse_curation.go",
	"internal/surfaces/records/item_diff_badges.go",
	"internal/surfaces/records/records_templ.go",
	"internal/surfaces/records/spell_base_values.go",
	"internal/surfaces/records/spell_extra_fields.go",
	"internal/surfaces/records/spell_rank_classic.go",
	"internal/surfaces/releases/releases.go",
	"internal/surfaces/reputation/standing_items.go",
}

var knownLegacyJSONEmbeds = []string{
	"internal/surfaces/coverage/coverage.go -> gaps.json",
	"internal/surfaces/itemsets/classic_diff.go -> classic_diff.json",
	"internal/surfaces/records/npc_icons.go -> npc_icons.json",
}

var scanRoots = []string{
	"internal/surfaces",
	"internal/oracle2",
	"internal/askengine",
	"internal/render",
}

var sqliteDriverImports = map[string]bool{
	"modernc.org/sqlite":          true,
	"github.com/mattn/go-sqlite3": true,
	"modernc.org/sqlite/lib":      true,
}

func headDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs("..")
	if err != nil {
		t.Fatalf("locate head dir: %v", err)
	}
	// Test cwd is head/internal/pgguard; head/ (with go.mod) is two levels up.
	// Walk up to the first ancestor containing go.mod for robustness.
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("no go.mod found at or above %q", dir)
		}
		dir = parent
	}
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err != nil {
		t.Fatalf("head dir %q lacks go.mod: %v", dir, err)
	}
	return dir
}

func runtimeGoFiles(head string) ([]string, error) {
	var rels []string
	for _, root := range scanRoots {
		base := filepath.Join(head, filepath.FromSlash(root))
		err := filepath.WalkDir(base, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			name := d.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				return nil
			}
			rel, err := filepath.Rel(head, p)
			if err != nil {
				return err
			}
			rels = append(rels, filepath.ToSlash(rel))
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(rels)
	return rels, nil
}

func unquoteLit(s string) string {
	if v, err := strconv.Unquote(s); err == nil {
		return v
	}
	return strings.Trim(s, "`\"")
}

// sourceIsSQLiteOffender reports whether Go source triggers any SQLite rule:
// a sqlite driver import, a ".sqlite" string literal, or sql.Open with a
// first string argument containing "sqlite". Comments are never inspected
// (AST nodes only), so comment text cannot false-positive.
func sourceIsSQLiteOffender(filename string, src []byte) (bool, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filename, src, parser.SkipObjectResolution)
	if err != nil {
		return false, err
	}
	for _, imp := range f.Imports {
		if sqliteDriverImports[unquoteLit(imp.Path.Value)] {
			return true, nil
		}
	}
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.BasicLit:
			if x.Kind == token.STRING && strings.Contains(unquoteLit(x.Value), ".sqlite") {
				found = true
				return false
			}
		case *ast.CallExpr:
			sel, ok := x.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel == nil || sel.Sel.Name != "Open" {
				return true
			}
			id, ok := sel.X.(*ast.Ident)
			if !ok || id.Name != "sql" {
				return true
			}
			if len(x.Args) > 0 {
				if lit, ok := x.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
					if strings.Contains(strings.ToLower(unquoteLit(lit.Value)), "sqlite") {
						found = true
						return false
					}
				}
			}
		}
		return true
	})
	return found, nil
}

func scanSQLiteFiles(head string) ([]string, error) {
	files, err := runtimeGoFiles(head)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, rel := range files {
		src, err := os.ReadFile(filepath.Join(head, filepath.FromSlash(rel)))
		if err != nil {
			return nil, err
		}
		off, err := sourceIsSQLiteOffender(rel, src)
		if err != nil {
			return nil, err
		}
		if off {
			out = append(out, rel)
		}
	}
	sort.Strings(out)
	return out, nil
}

// scanJSONEmbedsInSource returns "<file> -> <pattern>" keys for every
// //go:embed pattern ending in .json, excluding the permanent API contract
// openapi.json.
func scanJSONEmbedsInSource(rel string, src []byte) []string {
	var out []string
	for _, line := range strings.Split(string(src), "\n") {
		i := strings.Index(line, "//go:embed")
		if i < 0 {
			continue
		}
		rest := line[i+len("//go:embed"):]
		for _, pat := range strings.Fields(rest) {
			pat = strings.Trim(pat, "\"")
			if !strings.HasSuffix(pat, ".json") {
				continue
			}
			if path.Base(pat) == "openapi.json" {
				continue
			}
			out = append(out, rel+" -> "+pat)
		}
	}
	return out
}

func scanJSONEmbeds(head string) ([]string, error) {
	files, err := runtimeGoFiles(head)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, rel := range files {
		src, err := os.ReadFile(filepath.Join(head, filepath.FromSlash(rel)))
		if err != nil {
			return nil, err
		}
		out = append(out, scanJSONEmbedsInSource(rel, src)...)
	}
	sort.Strings(out)
	return out, nil
}

// checkRatchet returns one problem string per set difference: entries found
// but not allowed ("new ...") and entries allowed but not found ("stale ...").
func checkRatchet(found, allowed []string) []string {
	news, stale := diffSets(found, allowed)
	var out []string
	for _, f := range news {
		out = append(out, "new: "+f)
	}
	for _, f := range stale {
		out = append(out, "stale: "+f)
	}
	return out
}

func diffSets(found, allowed []string) (news, stale []string) {
	foundSet := map[string]bool{}
	for _, f := range found {
		foundSet[f] = true
	}
	allowedSet := map[string]bool{}
	for _, f := range allowed {
		allowedSet[f] = true
	}
	for _, f := range found {
		if !allowedSet[f] {
			news = append(news, f)
		}
	}
	for _, f := range allowed {
		if !foundSet[f] {
			stale = append(stale, f)
		}
	}
	sort.Strings(news)
	sort.Strings(stale)
	return news, stale
}

func TestNoNewSQLiteInRuntime(t *testing.T) {
	head := headDir(t)
	if !slices.IsSorted(knownLegacySQLiteFiles) {
		t.Fatalf("knownLegacySQLiteFiles is not sorted")
	}
	found, err := scanSQLiteFiles(head)
	if err != nil {
		t.Fatalf("scan SQLite files: %v", err)
	}
	news, stale := diffSets(found, knownLegacySQLiteFiles)
	for _, f := range news {
		t.Errorf("new SQLite reference in runtime package %q — single-PG ruling forbids new SQLite; read from PG instead", f)
	}
	for _, f := range stale {
		t.Errorf("stale ratchet entry %q is now SQLite-free — remove it from knownLegacySQLiteFiles so the ratchet shrinks to zero", f)
	}
}

func mustJSON(t *testing.T, head string) []string {
	t.Helper()
	out, err := scanJSONEmbeds(head)
	if err != nil {
		t.Fatalf("scan JSON embeds: %v", err)
	}
	return out
}

func TestNoNewDatasetJSONEmbedInRuntime(t *testing.T) {
	head := headDir(t)
	if !slices.IsSorted(knownLegacyJSONEmbeds) {
		t.Fatalf("knownLegacyJSONEmbeds is not sorted")
	}
	found := mustJSON(t, head)
	news, stale := diffSets(found, knownLegacyJSONEmbeds)
	for _, f := range news {
		t.Errorf("new dataset JSON embed %q — single-PG ruling forbids new embedded dataset JSON; read from PG instead", f)
	}
	for _, f := range stale {
		t.Errorf("stale ratchet entry %q is no longer embedded — remove it from knownLegacyJSONEmbeds so the ratchet shrinks to zero", f)
	}
}

func TestRatchetLogicSelfTest(t *testing.T) {
	// Pure ratchet logic in both directions.
	probs := checkRatchet([]string{"a", "b"}, []string{"a"})
	if len(probs) != 1 || !strings.Contains(probs[0], "new: b") {
		t.Fatalf("checkRatchet new offender = %v, want [new: b]", probs)
	}
	probs = checkRatchet([]string{"a"}, []string{"a", "b"})
	if len(probs) != 1 || !strings.Contains(probs[0], "stale: b") {
		t.Fatalf("checkRatchet stale entry = %v, want [stale: b]", probs)
	}
	if probs = checkRatchet([]string{"a"}, []string{"a"}); len(probs) != 0 {
		t.Fatalf("checkRatchet equal sets = %v, want none", probs)
	}

	// Scanner self-test on synthetic sources in t.TempDir (repo untouched).
	dir := t.TempDir()
	cases := []struct {
		name string
		src  string
		want bool
	}{
		{"driver", "package x\nimport _ \"modernc.org/sqlite\"\nimport \"database/sql\"\nvar _ = sql.Open\n", true},
		{"sqlopen", "package x\nimport \"database/sql\"\nfunc f() { _, _ = sql.Open(\"sqlite\", \":memory:\") }\n", true},
		{"dotsqlite", "package x\nvar p = \"data.sqlite\"\n", true},
		{"commentonly", "package x\n// sql.Open(\"sqlite\") in a comment\nvar s = \"sqlite\"\n", false},
		{"benignword", "package x\nvar s = \"the sqlite word in prose\"\n", false},
	}
	for _, c := range cases {
		p := filepath.Join(dir, c.name+".go")
		if err := os.WriteFile(p, []byte(c.src), 0o644); err != nil {
			t.Fatal(err)
		}
		src, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		got, err := sourceIsSQLiteOffender(p, src)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got != c.want {
			t.Errorf("%s: offender=%v want %v", c.name, got, c.want)
		}
	}

	embeds := scanJSONEmbedsInSource("internal/surfaces/coverage/coverage.go", []byte("package x\n//go:embed gaps.json\nvar b []byte\n"))
	if len(embeds) != 1 || embeds[0] != "internal/surfaces/coverage/coverage.go -> gaps.json" {
		t.Errorf("gaps.json embed = %v", embeds)
	}
	embeds = scanJSONEmbedsInSource("internal/surfaces/apiv1/apiv1.go", []byte("package x\n//go:embed openapi.json\nvar b []byte\n"))
	if len(embeds) != 0 {
		t.Errorf("openapi.json must be allowed, got %v", embeds)
	}
}
