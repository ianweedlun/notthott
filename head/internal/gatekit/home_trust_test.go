package gatekit

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const homeTrustScriptRel = "scripts/verify_home_trust.sh"

var homeTrustWantAllowlist = []string{
	"https://github.com/ianweedlun/notthott/blob/main/docs/evidence/SELF-HOST.md",
	"https://github.com/ianweedlun/notthott",
}

// homeTrustPyDriver extracts Probe, ALLOWED_EXTERNAL_HREFS and
// unexpected_external_attrs from the embedded Python of verify_home_trust.sh
// (read on stdin) and exercises them against synthetic HTML fixtures.
const homeTrustPyDriver = `
import ast, json, sys
from html.parser import HTMLParser

src = sys.stdin.read()
tree = ast.parse(src)
picked = []
missing = []
found_allow = False
found_probe = False
found_unexpected = False
for node in tree.body:
    if isinstance(node, ast.Assign):
        for t in node.targets:
            if isinstance(t, ast.Name) and t.id == "ALLOWED_EXTERNAL_HREFS":
                picked.append(node)
                found_allow = True
    elif isinstance(node, ast.ClassDef) and node.name == "Probe":
        picked.append(node)
        found_probe = True
    elif isinstance(node, ast.FunctionDef) and node.name == "unexpected_external_attrs":
        picked.append(node)
        found_unexpected = True
for name, ok in [("ALLOWED_EXTERNAL_HREFS", found_allow), ("Probe", found_probe), ("unexpected_external_attrs", found_unexpected)]:
    if not ok:
        missing.append(name)
if missing:
    print(json.dumps({"missing": missing, "allowlist": []}))
    sys.exit(0)

ns = {"HTMLParser": HTMLParser}
exec(compile(ast.Module(body=picked, type_ignores=[]), "<verify_home_trust>", "exec"), ns)

def probe(html):
    p = ns["Probe"]()
    p.feed(html)
    p.close()
    return {
        "unexpected": [list(a) for a in ns["unexpected_external_attrs"](p.external_attrs)],
        "bad_scripts": p.script_src_non_first_party,
    }

self_host = "https://github.com/ianweedlun/notthott/blob/main/docs/evidence/SELF-HOST.md"
repo = "https://github.com/ianweedlun/notthott"
clean_html = "".join('<a href="%s">x</a>' % u for u in (self_host, self_host, self_host, repo)) + '<script src="/static/app.js"></script>'

bad_urls = [
    self_host + "?raw=1",
    "https://github.com/ianweedlun/notthott/blob/main/docs/evidence/OTHER.md",
    repo + "/",
    "https://github.com/ianweedlun/notthott.evil.example",
    "https://github.com/ianweedlun",
    "https://evil.example/x",
    "http://evil.example/x",
    "//evil.example/x",
]
url_cases = []
for u in bad_urls:
    r = probe('<a href="%s">x</a>' % u)
    url_cases.append({"url": u, "unexpected_count": len(r["unexpected"])})

img_r = probe('<img src="https://evil.example/pixel.png">')
script_allowlisted = probe('<script src="%s"></script><script src="/static/app.js"></script>' % self_host)

print(json.dumps({
    "missing": [],
    "allowlist": sorted(ns["ALLOWED_EXTERNAL_HREFS"]),
    "clean": probe(clean_html),
    "url_cases": url_cases,
    "img_unexpected_count": len(img_r["unexpected"]),
    "allowlisted_script_bad_count": len(script_allowlisted["bad_scripts"]),
}))
`

func runHomeTrustPyProbe(t *testing.T, scriptPath string) (string, map[string]any) {
	t.Helper()
	script, err := os.ReadFile(scriptPath)
	if err != nil {
		t.Fatalf("read %s: %v", scriptPath, err)
	}
	// The main check block is the last Python heredoc (port_free uses one earlier).
	idx := strings.LastIndex(string(script), "<<'PY'\n")
	if idx < 0 {
		t.Fatalf("%s: missing python heredoc <<'PY'", scriptPath)
	}
	rest := string(script)[idx+len("<<'PY'\n"):]
	pySrc, _, ok := strings.Cut(rest, "\nPY\n")
	if !ok {
		t.Fatalf("%s: missing closing PY heredoc delimiter", scriptPath)
	}
	cmd := exec.Command("python3", "-B", "-c", homeTrustPyDriver)
	cmd.Stdin = strings.NewReader(pySrc)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("probe %s python: %v\n%s", scriptPath, err, stderr.String())
	}
	var decoded map[string]any
	if err := json.Unmarshal(out, &decoded); err != nil {
		t.Fatalf("decode probe JSON: %v\nraw: %s", err, out)
	}
	return string(script), decoded
}

func TestHomeTrustExternalAllowlistHermetic(t *testing.T) {
	root, err := findRepoRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	scriptPath := filepath.Join(root, homeTrustScriptRel)
	scriptText, res := runHomeTrustPyProbe(t, scriptPath)

	if missing, _ := res["missing"].([]any); len(missing) > 0 {
		t.Fatalf("%s: expected allowlist symbols present (pre-fix script lacks them); missing=%v", scriptPath, missing)
	}
	gotList := []string{}
	for _, v := range res["allowlist"].([]any) {
		gotList = append(gotList, v.(string))
	}
	wantSorted := []string{homeTrustWantAllowlist[1], homeTrustWantAllowlist[0]} // sorted order
	if strings.Join(gotList, "\n") != strings.Join(wantSorted, "\n") {
		t.Fatalf("%s: ALLOWED_EXTERNAL_HREFS mismatch\nexpected: %v\ngot:      %v", scriptPath, wantSorted, gotList)
	}
	// Default DSN must name the current served DB, not the retired oracle_v2 DB.
	for _, line := range strings.Split(scriptText, "\n") {
		if strings.HasPrefix(line, "DSN=") {
			if !strings.Contains(line, "dbname=oracle_v3_f1_b777b9da ") || strings.Contains(line, "oracle_v2_b1_prod_02a730c3") {
				t.Fatalf("%s: default DSN line wrong\nexpected: dbname=oracle_v3_f1_b777b9da\n got: %s", scriptPath, line)
			}
		}
	}

	clean := res["clean"].(map[string]any)
	if n := len(clean["unexpected"].([]any)); n != 0 {
		t.Fatalf("%s: clean fixture (repeated allowlisted URLs) expected 0 unexpected external attrs, got %d: %v", scriptPath, n, clean["unexpected"])
	}
	if n := len(clean["bad_scripts"].([]any)); n != 0 {
		t.Fatalf("%s: clean fixture expected 0 non-first-party scripts, got %d", scriptPath, n)
	}
	for _, c := range res["url_cases"].([]any) {
		m := c.(map[string]any)
		if got := m["unexpected_count"].(float64); got == 0 {
			t.Errorf("%s: negative control FAILED to reject non-allowlisted URL %s (expected unexpected_count>0, got 0)", scriptPath, m["url"])
		}
	}
	if got := res["img_unexpected_count"].(float64); got == 0 {
		t.Errorf("%s: negative control FAILED to reject external <img src> (expected >0, got 0)", scriptPath)
	}
	// Even an allowlisted URL in <script src> must still be flagged by script-src logic.
	if got := res["allowlisted_script_bad_count"].(float64); got != 1 {
		t.Errorf("%s: non_first_party_scripts strictness broken for allowlisted URL in <script src>: expected bad_scripts=1, got %v", scriptPath, got)
	}

	// Port gate: 8123 is refused unchanged.
	portCmd := exec.Command("bash", scriptPath)
	portCmd.Dir = root
	portCmd.Env = append(os.Environ(), "PORT=8123")
	out, err := portCmd.CombinedOutput()
	exitCode := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			exitCode = ee.ExitCode()
		} else {
			t.Fatalf("run PORT=8123 gate: %v", err)
		}
	}
	if exitCode != 2 || !strings.Contains(string(out), "FAIL refused_port_8123") || !strings.Contains(string(out), "SUMMARY pass_count=0 fail_count=1") {
		t.Fatalf("%s: PORT=8123 refusal mismatch: expected exit=2 FAIL refused_port_8123, got exit=%d out=%s", scriptPath, exitCode, out)
	}
	t.Logf("hermetic allowlist OK: %v (exact URLs only, near-misses rejected, script-src strict, 8123 refused)", gotList)
}

func TestHomeTrustScriptLive(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live home_trust script gate")
	}
	root, err := findRepoRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	// Start a read-only preview of the candidate worktree on a free loopback port
	// (!= 8123 via previewAddr) and run the script in read-only EXTERNAL_BASE mode.
	var base string
	// Registered before StartServer so it runs AFTER StartServer's process cleanup (LIFO).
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
	previewPort, err := strconv.Atoi(strings.TrimPrefix(base, "http://127.0.0.1:"))
	if err != nil || previewPort < 1024 || previewPort == 8123 {
		t.Fatalf("unexpected preview address %s (port parse err=%v)", base, err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", filepath.Join(root, homeTrustScriptRel))
	cmd.Dir = root
	env := []string{}
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		switch key {
		case "PORT", "DSN", "NOTTHOTT_DSN", "EXTERNAL_BASE":
			continue
		}
		env = append(env, kv)
	}
	cmd.Env = append(env,
		"PORT=18413",
		"EXTERNAL_BASE="+base,
		"DSN="+dsn,
		"NOTTHOTT_DSN="+dsn,
	)
	out, runErr := cmd.CombinedOutput()
	if runErr != nil {
		t.Fatalf("%s: EXTERNAL_BASE=%s run failed: %v\n%s", homeTrustScriptRel, base, runErr, Redact(string(out)))
	}
	text := string(out)
	for _, want := range []string{
		"SUMMARY pass_count=12 fail_count=0",
		"PASS served_db_statements_count",
		"PASS density_budget_cli_13_rows",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("%s: output missing %q (expected 12/12 pass); got:\n%s", homeTrustScriptRel, want, text)
		}
	}
	for _, route := range []string{"/", "/items/19019", "/spells/116", "/ask?q=Frostbolt"} {
		for _, prefix := range []string{"PASS non_first_party_scripts_", "PASS external_src_href_"} {
			if !strings.Contains(text, prefix+route) {
				t.Fatalf("%s: missing %s%s in script output:\n%s", homeTrustScriptRel, prefix, route, text)
			}
		}
	}
	t.Logf("live EXTERNAL_BASE run on preview %s passed 12/12 on the 4 routes", base)
}
