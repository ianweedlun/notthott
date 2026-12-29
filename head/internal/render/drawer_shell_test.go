package render_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/gatekit"
	render "github.com/ianweedlun/notthott/head/internal/render"
)

// TestDetailsDrawerViewportGate pins F1: the shared Details/Build drawer must
// open fully on-screen and right-aligned at the mobile widths where the chip
// sits alone on its flex line (390x844, 767x900), stay aligned at the
// breakpoint boundary (768x900), and match desktop (1440x900). Pre-fix the
// mobile CSS zeroed margin-left, left-aligned the chip, and the absolute
// right-0 panel ran off the left edge (x -204..84 at 390).
func TestDetailsDrawerViewportGate(t *testing.T) {
	if err := exec.Command("/usr/bin/python3", "-B", "-c", "import playwright").Run(); err != nil {
		t.Skip("Playwright unavailable in /usr/bin/python3")
	}
	html := renderDetailsDrawerShell(t)
	root, err := repoRoot()
	if err != nil {
		t.Fatal(err)
	}
	staticDir := filepath.Join(root, "head", "static")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, html)
		case "/static/app.css":
			http.ServeFile(w, r, filepath.Join(staticDir, "app.css"))
		case "/static/htmx.min.js":
			http.ServeFile(w, r, filepath.Join(staticDir, "htmx.min.js"))
		case "/favicon.ico", "/static/favicon.svg":
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	for _, viewport := range []string{"390x844", "767x900", "768x900", "1440x900"} {
		probe := gatekit.BrowserProbe(t, srv.URL, "--drawer-gate", "--viewport", viewport, "--check-overflow")
		if probe["ok"] != true {
			t.Errorf("Details drawer gate failed at %s: %v", viewport, probe["failures"])
		}
	}
}

func renderDetailsDrawerShell(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	if err := render.Shell(render.PageMeta{Title: "Drawer gate", Build: "1.60.1.71619"}).Render(context.Background(), &b); err != nil {
		t.Fatalf("render Shell: %v", err)
	}
	return b.String()
}

func repoRoot() (string, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "", fmt.Errorf("cannot locate drawer_shell_test.go")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
	if _, err := os.Stat(filepath.Join(root, "head", "go.mod")); err != nil {
		return "", fmt.Errorf("repo root %s: %w", root, err)
	}
	return root, nil
}
