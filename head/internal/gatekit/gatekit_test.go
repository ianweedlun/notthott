package gatekit

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestLiveDSN(t *testing.T) {
	for _, key := range dsnKeys {
		t.Setenv(key, "")
	}
	if LiveDSN() != "" {
		t.Fatal("expected no implicit DSN")
	}
	for _, key := range []string{"DSN", "DATABASE_URL", "NOTTHOTT_DSN"} {
		t.Setenv(key, key+"-fixture")
		if LiveDSN() != key+"-fixture" {
			t.Fatalf("wrong priority for %s", key)
		}
	}
}

func TestRedact(t *testing.T) {
	for _, tc := range []struct{ input, secret string }{
		{"failed with dbname=db password=secret123", "secret123"},
		{"postgres://u:passw@h/db", "passw"},
		{`could not use password='two words\' more' user=u`, "more"},
		{"postgresql://h/db?password=uriSecret&sslmode=require", "uriSecret"},
		{`password=escaped\ space user=u`, "space"},
		{`password=first&remaining-secret user=u`, "remaining-secret"},
	} {
		for _, redact := range []func(string) string{redactDSN, Redact} {
			out := redact(tc.input)
			if strings.Contains(out, tc.secret) || !strings.Contains(out, "[REDACTED]") {
				t.Fatal("failed to redact credential")
			}
		}
	}
	t.Setenv("NOTTHOTT_DSN", "dbname=fixture host=/some/socket")
	t.Setenv("DATABASE_URL", "postgres://second-fixture/database")
	if Redact("failed: "+os.Getenv("NOTTHOTT_DSN")+" "+os.Getenv("DATABASE_URL")) != "failed: [REDACTED] [REDACTED]" {
		t.Fatal("failed to redact full DSNs")
	}
}

func TestBuildReadOnlyServerDSN(t *testing.T) {
	const want = "-c default_transaction_read_only=on -c statement_timeout=15000"
	for _, tc := range []struct{ name, raw string }{
		{"keyword", "dbname=db user=u password=secret123"},
		{"existing options", "dbname=db user=u options='-c default_transaction_read_only=off'"},
		{"URL", "postgres://u:passw@localhost/db?options=old&application_name=gate"},
		{"alternate URL", "postgresql://u@localhost/db"},
		{"quoted value with scheme", "dbname=db application_name='fixture://gate'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := BuildReadOnlyServerDSN(tc.raw)
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := pgxpool.ParseConfig(got)
			if err != nil || cfg.ConnConfig.RuntimeParams["options"] != want {
				t.Fatal("pgx did not parse the required startup options")
			}
			if strings.HasPrefix(tc.raw, "postgres") {
				u, err := url.Parse(got)
				if err != nil || u.Query().Get("options") != want {
					t.Fatal("bad URL options")
				}
				if tc.name == "URL" && u.Query().Get("application_name") != "gate" {
					t.Fatal("lost unrelated query parameter")
				}
			} else if !strings.HasSuffix(got, " options='"+want+"'") {
				t.Fatal("bad keyword options")
			}
		})
	}
	for _, raw := range []string{"", " ", "https://h/db", "postgres://u:secret123@h/%xx", "postgres://h/db?x=%zz", "password='secret123", "postgres://h/db?default_transaction_read_only=off", "dbname=db statement_timeout=0"} {
		if got, err := BuildReadOnlyServerDSN(raw); err == nil || got != "" || strings.Contains(err.Error(), "secret123") {
			t.Fatal("invalid DSN accepted or leaked")
		}
	}
}

func TestFindRepoRoot(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "head/internal/gatekit")
	if err := os.MkdirAll(nested, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := findRepoRoot(nested); err == nil {
		t.Fatal("found a root before creating go.mod")
	}
	if err := os.WriteFile(filepath.Join(root, "head/go.mod"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, start := range []string{root, filepath.Dir(nested), nested} {
		if got, err := findRepoRoot(start); err != nil || got != root {
			t.Fatalf("root = %q, err = %v", got, err)
		}
	}
}

func TestPreviewEnv(t *testing.T) {
	const fixture = `
 # deploy policy fixture
 NOTTHOTT_DIFF_PATH = '/diff path'
 NOTTHOTT_DIFF_POLICY="policy"
 NOTTHOTT_RELEASE_INDEX=path=with=equals
 NOTTHOTT_CODE_SOURCE='$(not a command)'
 NOTTHOTT_AUDIT_LOG=/prod/audit.jsonl
 NOTTHOTT_CODE_SHA=prod
 PGPASSWORD=no
 garbage line
 `
	path := filepath.Join(t.TempDir(), "deploy.env")
	if err := os.WriteFile(path, []byte(fixture), 0600); err != nil {
		t.Fatal(err)
	}
	policy, err := readDeployPolicy(path)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"NOTTHOTT_DIFF_PATH": "/diff path", "NOTTHOTT_DIFF_POLICY": "policy", "NOTTHOTT_RELEASE_INDEX": "path=with=equals", "NOTTHOTT_CODE_SOURCE": "$(not a command)"}
	if len(policy) != len(want) {
		t.Fatal("unexpected deploy keys imported")
	}
	for key, value := range want {
		if policy[key] != value {
			t.Errorf("wrong value for %s", key)
		}
	}
	t.Setenv("NOTTHOTT_AUDIT_LOG", "/prod/inherited.jsonl")
	t.Setenv("NOTTHOTT_CODE_SHA", "inherited")
	scratch := filepath.Join(t.TempDir(), "audit.jsonl")
	cmd := exec.Command("unused")
	cmd.Env = previewEnv(policy, "candidate", scratch)
	env := cmd.Environ()
	for _, pair := range []string{"NOTTHOTT_AUDIT_LOG=" + scratch, "NOTTHOTT_CODE_SHA=candidate"} {
		found := 0
		key, _, _ := strings.Cut(pair, "=")
		for _, entry := range env {
			if strings.HasPrefix(entry, key+"=") {
				if entry != pair {
					t.Fatalf("incorrect %s", key)
				}
				found++
			}
		}
		if found != 1 {
			t.Fatalf("missing or duplicate %s", key)
		}
	}
}

func TestHTTPAndDensity(t *testing.T) {
	const html = `<html><body><main>Hello gates</main></body></html>`
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, html)
		case "/json":
			fmt.Fprint(w, `{"value":42}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"error":"not_found"}`)
		}
	}))
	defer s.Close()
	selection := GetHTML(t, s.URL, "/").Find("main")
	if selection.Length() != 1 || selection.Text() != "Hello gates" {
		t.Fatal("wrong HTML")
	}
	var payload struct{ Value int }
	GetJSON(t, s.URL, "/json", &payload)
	if payload.Value != 42 {
		t.Fatal("wrong JSON")
	}
	status, body := RawGet(t, s.URL, "/missing")
	if status != 404 || body != `{"error":"not_found"}` {
		t.Fatal("raw GET lost 404 or body")
	}
	status, decoded := GetJSONStatus(t, s.URL, "/missing")
	if status != 404 || decoded["error"] != "not_found" {
		t.Fatal("JSON GET lost 404 or body")
	}
	AssertDensity(t, html, 2, 0)
	if err := checkDensity(html, 1, 0); err == nil || !strings.Contains(err.Error(), "reading=2") || !strings.Contains(err.Error(), "map_label=0") {
		t.Fatal("missing density breach and measurements")
	}
}

func TestBrowserProbeRejectsExternalURL(t *testing.T) {
	result, err, stderr := BrowserProbeErr(t, "https://example.com")
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 2 || result["ok"] != false || !strings.Contains(stderr, "loopback") {
		t.Fatal("expected JSON refusal without launching Chromium")
	}
}

func TestBrowserProbeHermetic(t *testing.T) {
	if err := exec.Command("/usr/bin/python3", "-B", "-c", "import playwright").Run(); err != nil {
		t.Skip("Playwright unavailable in /usr/bin/python3")
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><body><main><div class="t" style="font-size:16px">Hello</div><div class="t" style="display:none;font-size:1px">provenance</div></main></body></html>`)
	}))
	defer s.Close()
	probe := BrowserProbe(t, s.URL, "--viewport", "390x844", "--expect-count", "main=1", "--text-present", "Hello", "--text-absent", "provenance", "--min-font-px", ".t=16", "--check-overflow")
	overflow, _ := probe["overflow"].(map[string]any)
	if probe["ok"] != true || overflow["ok"] != true {
		t.Fatal("expected flat measurements and a successful probe")
	}
	probe, err, stderr := BrowserProbeErr(t, s.URL, "--viewport", "1440x900", "--viewport", "390x844", "--expect-count", "main=5")
	viewports, _ := probe["viewports"].(map[string]any)
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 || probe["ok"] != false || len(viewports) != 2 || !strings.Contains(stderr, "main") {
		t.Fatal("expected measured count failures at both viewports")
	}
}

func TestGatekitLiveSmoke(t *testing.T) {
	var base string
	// Registered first so this runs after StartServer's process cleanup.
	t.Cleanup(func() {
		if base == "" {
			return
		}
		conn, err := net.DialTimeout("tcp", strings.TrimPrefix(base, "http://"), time.Second)
		if err == nil {
			conn.Close()
			t.Errorf("preview listener remains on %s after cleanup", base)
		}
	})
	base = StartServer(t)
	t.Logf("preview %s", base)
	root, err := findRepoRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	git, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	sha := strings.TrimSpace(string(git))
	var manifest struct{ Code struct{ SHA string } }
	GetJSON(t, base, "/api/v1/manifest", &manifest)
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(sha) || manifest.Code.SHA != sha {
		t.Fatal("manifest is not pinned to the full worktree SHA")
	}
	if GetHTML(t, base, "/").Find("main").Length() < 1 {
		t.Fatal("homepage main missing")
	}
	pool := ReadOnlyPool(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var setting string
	for _, query := range []struct{ sql, want string }{{"SHOW transaction_read_only", "on"}, {"SHOW statement_timeout", "15s"}} {
		if err := pool.QueryRow(ctx, query.sql).Scan(&setting); err != nil || setting != query.want {
			t.Fatalf("%s: expected %s; %s", query.sql, query.want, Redact(fmt.Sprint(err)))
		}
		t.Logf("%s = %s", query.sql, setting)
	}
	var answer int
	if err := pool.QueryRow(ctx, "SELECT $1::int + 1", 41).Scan(&answer); err != nil || answer != 42 {
		t.Fatalf("parameterized read failed: %s", Redact(fmt.Sprint(err)))
	}
	if BrowserProbe(t, base+"/", "--viewport", "390x844", "--check-overflow")["ok"] != true {
		t.Fatal("mobile preview probe failed")
	}
}

func TestBrowserProbeLongTmpDir(t *testing.T) {
	if err := exec.Command("/usr/bin/python3", "-B", "-c", "import playwright").Run(); err != nil {
		t.Skip("Playwright unavailable in /usr/bin/python3")
	}
	deep := filepath.Join(t.TempDir(), strings.Repeat("deep-segment-", 8))
	if err := os.MkdirAll(deep, 0755); err != nil {
		t.Fatal(err)
	}
	if len(deep) <= 95 {
		t.Fatalf("expected deep TMPDIR path longer than 95 chars, got %d: %s", len(deep), deep)
	}
	t.Logf("deep TMPDIR path length %d: %s", len(deep), deep)
	t.Setenv("TMPDIR", deep)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><body><main><div class="t" style="font-size:16px">Hello</div></main></body></html>`)
	}))
	defer s.Close()
	probe := BrowserProbe(t, s.URL, "--check-overflow", "--expect-count", "main=1")
	overflow, _ := probe["overflow"].(map[string]any)
	if probe["ok"] != true || overflow["ok"] != true {
		t.Fatal("expected successful probe with deep TMPDIR")
	}
}
