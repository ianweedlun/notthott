package pgguard

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// syncOnceInSource returns true when src uses sync.Once* via its "sync"
// import binding (default or aliased).
func syncOnceInSource(src string) bool {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "x.go", src, 0)
	if err != nil {
		return false
	}
	return syncOnceInFile(f)
}

func syncOnceInFile(f *ast.File) bool {
	names := map[string]bool{}
	for _, imp := range f.Imports {
		path := strings.Trim(imp.Path.Value, `"`)
		if path != "sync" {
			continue
		}
		if imp.Name != nil {
			names[imp.Name.Name] = true
		} else {
			names["sync"] = true
		}
	}
	if len(names) == 0 {
		return false
	}
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok || !names[id.Name] {
			return true
		}
		if strings.HasPrefix(sel.Sel.Name, "Once") {
			found = true
			return false
		}
		return true
	})
	return found
}

func TestNoDatasetSyncOnceInInternal(t *testing.T) {
	root := filepath.Join("..") // head/internal
	var found []string
	counts := map[string]int{}
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		f, perr := parser.ParseFile(fset, path, nil, 0)
		if perr != nil {
			return perr
		}
		if syncOnceInFile(f) {
			rel, rerr := filepath.Rel(root, path)
			if rerr != nil {
				rel = path
			}
			rel = filepath.ToSlash(rel)
			found = append(found, rel)
			counts[rel]++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(found)
	want := []string{"platform/fastcgi.go"}
	if len(found) != len(want) || found[0] != want[0] {
		t.Fatalf("sync.Once files = %v, want %v", found, want)
	}
	if counts["platform/fastcgi.go"] < 1 {
		t.Fatalf("fastcgi.go must contain sync.Once (blind-pass guard), counts=%v", counts)
	}
}

func TestNoDatasetSyncOnceLogicSelfTest(t *testing.T) {
	cases := []struct {
		src  string
		want bool
	}{
		{"package p\nimport \"sync\"\nvar x sync.Once\n", true},
		{"package p\nimport \"sync\"\nvar f = sync.OnceFunc(func(){})\n", true},
		{"package p\nimport s \"sync\"\nvar x s.OnceValue[int]\n", true},
		{"package p\nimport \"sync\"\nvar m sync.Map\n", false},
		{"package p\nvar x other.Once\n", false},
	}
	for i, c := range cases {
		if got := syncOnceInSource(c.src); got != c.want {
			t.Fatalf("case %d: got %v want %v", i, got, c.want)
		}
	}
}
