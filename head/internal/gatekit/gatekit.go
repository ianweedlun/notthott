// Package gatekit provides hermetic and opt-in live test helpers for Notthott.
package gatekit

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/semtest"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	readOnlyOptions = "-c default_transaction_read_only=on -c statement_timeout=15000"
	skipLive        = "NOTTHOTT_DSN / DATABASE_URL / DSN not set; skipping live gate"
	manifestPath    = "/api/v1/manifest"
)

var dsnKeys = [...]string{"NOTTHOTT_DSN", "DATABASE_URL", "DSN"}

// LiveDSN returns the first configured live test DSN, or empty for hermetic runs.
func LiveDSN() string {
	for _, key := range dsnKeys {
		if value := os.Getenv(key); value != "" {
			return value
		}
	}
	return ""
}

var (
	urlCredentials  = regexp.MustCompile(`(?i)(postgres(?:ql)?://)[^\s/?#@]*@`)
	keywordPassword = regexp.MustCompile(`(?i)(\b(?:password|sslpassword)\s*=\s*)(?:'(?:\\.|[^'\\])*(?:'|$)|"(?:\\.|[^"\\])*(?:"|$)|(?:\\.|[^\s])+|$)`)
)

func redactDSN(s string) string {
	s = urlCredentials.ReplaceAllString(s, `${1}[REDACTED]@`)
	return keywordPassword.ReplaceAllString(s, `${1}[REDACTED]`)
}

// Redact removes configured DSNs and PostgreSQL credentials from diagnostics.
func Redact(s string) string {
	// Replace configured strings in a single pass so a shorter DSN cannot mask
	// a longer one before its remaining characters can be removed.
	var pairs []string
	for _, key := range dsnKeys {
		if dsn := os.Getenv(key); dsn != "" {
			pairs = append(pairs, dsn, "[REDACTED]")
		}
	}
	for i := 0; i < len(pairs); i += 2 {
		for j := i + 2; j < len(pairs); j += 2 {
			if len(pairs[j]) > len(pairs[i]) {
				pairs[i], pairs[j] = pairs[j], pairs[i]
			}
		}
	}
	return redactDSN(strings.NewReplacer(pairs...).Replace(s))
}

// BuildReadOnlyServerDSN sets the PostgreSQL startup options for a preview.
// Existing options are replaced rather than allowing them to override the guards.
func BuildReadOnlyServerDSN(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("empty PostgreSQL DSN")
	}
	dsn := raw + " options='" + readOnlyOptions + "'"
	if scheme, _, ok := strings.Cut(raw, "://"); ok && !strings.ContainsAny(scheme, "= \t\n\r") {
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
			return "", errors.New("invalid PostgreSQL DSN URL")
		}
		// pgx follows libpq: + in a connection URI means literal plus.
		q, err := url.ParseQuery(strings.ReplaceAll(u.RawQuery, "+", "%2B"))
		if err != nil {
			return "", errors.New("invalid PostgreSQL DSN query parameters")
		}
		q.Set("options", readOnlyOptions)
		u.RawQuery = strings.ReplaceAll(q.Encode(), "+", "%20")
		dsn = u.String()
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return "", errors.New("invalid PostgreSQL DSN")
	}
	params := cfg.ConnConfig.RuntimeParams
	if params["options"] != readOnlyOptions {
		return "", errors.New("PostgreSQL DSN conflicts with preview startup guards")
	}
	for key := range params {
		switch strings.ToLower(key) {
		case "default_transaction_read_only", "statement_timeout":
			return "", errors.New("PostgreSQL DSN conflicts with preview startup guards")
		}
	}
	return dsn, nil
}

func findRepoRoot(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		if info, err := os.Stat(filepath.Join(dir, "head", "go.mod")); err == nil && info.Mode().IsRegular() {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if dir == parent {
			return "", errors.New("could not find worktree containing head/go.mod")
		}
		dir = parent
	}
}

func readDeployPolicy(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	policy := make(map[string]string)
	scan := bufio.NewScanner(f)
	for scan.Scan() {
		line := strings.TrimSpace(scan.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		switch key {
		case "NOTTHOTT_DIFF_PATH", "NOTTHOTT_DIFF_POLICY", "NOTTHOTT_RELEASE_INDEX", "NOTTHOTT_CODE_SOURCE":
			if n := len(value); n >= 2 && (value[0] == '\'' || value[0] == '"') && value[0] == value[n-1] {
				value = value[1 : n-1]
			}
			policy[key] = value
		}
	}
	return policy, scan.Err()
}

func previewEnv(policy map[string]string, sha, audit string) []string {
	// os/exec keeps the last value when env keys repeat.
	env := os.Environ()
	for key, value := range policy {
		env = append(env, key+"="+value)
	}
	return append(env, "NOTTHOTT_CODE_SHA="+sha, "NOTTHOTT_AUDIT_LOG="+audit)
}

func previewAddr() (string, error) {
	for {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return "", err
		}
		addr := ln.Addr().(*net.TCPAddr)
		ln.Close()
		if addr.Port >= 1024 && addr.Port != 8123 {
			return addr.String(), nil
		}
	}
}

func manifestSHA(data string) (string, error) {
	var manifest struct{ Code struct{ SHA string } }
	err := json.Unmarshal([]byte(data), &manifest)
	return manifest.Code.SHA, err
}

// StartServer starts a read-only loopback preview of the current worktree.
// Each call builds into test-owned scratch using Go's shared build cache.
func StartServer(t *testing.T) string {
	t.Helper()
	raw := LiveDSN()
	if raw == "" {
		t.Skip(skipLive)
	}
	dsn, err := BuildReadOnlyServerDSN(raw)
	if err != nil {
		t.Fatal(err)
	}
	root, err := findRepoRoot(".")
	if err != nil {
		t.Fatal(Redact(err.Error()))
	}
	shaOut, err := exec.CommandContext(t.Context(), "git", "-C", root, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatalf("git rev-parse HEAD: %s", Redact(err.Error()))
	}
	sha := strings.TrimSpace(string(shaOut))
	scratch := t.TempDir()
	bin := filepath.Join(scratch, "gatekit-bin-notthott")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "./cmd/notthott")
	build.Dir = filepath.Join(root, "head")
	build.Env = append(build.Environ(), "TMPDIR="+scratch)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building preview: %s\n%s", Redact(err.Error()), Redact(string(out)))
	}
	policy, err := readDeployPolicy("/home/ian/notthott-serve/deploy.env")
	if err != nil {
		t.Fatalf("read deploy policy: %s", Redact(err.Error()))
	}
	sockPath := filepath.Join(scratch, "go.sock")
	if len(sockPath) >= 100 {
		t.Fatalf("preview socket path too long: %q", sockPath)
	}
	ts := httptest.NewServer(newFastCGIHTTPHandler(sockPath))
	icons := os.Getenv("ICONS_DIR")
	if icons == "" {
		icons = "/home/ian/notthott-icons"
	}
	cmd := exec.Command(bin, "serve", "--dsn", dsn, "--addr", "unix:"+sockPath, "--icons-dir", icons)
	cmd.Dir = root
	cmd.Env = previewEnv(policy, sha, filepath.Join(scratch, "audit.jsonl"))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	logFile, err := os.OpenFile(filepath.Join(scratch, "preview.log"), os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(Redact(err.Error()))
	}
	t.Cleanup(func() { logFile.Close() })
	cmd.Stdout, cmd.Stderr = logFile, logFile
	if err := cmd.Start(); err != nil {
		ts.Close()
		t.Fatalf("start preview: %s", Redact(err.Error()))
	}
	done := make(chan struct{})
	var waitErr error
	go func() { waitErr = cmd.Wait(); close(done) }()
	t.Cleanup(func() {
		ts.Close()
		group := -cmd.Process.Pid
		_ = syscall.Kill(group, syscall.SIGTERM)
		timer := time.NewTimer(3 * time.Second)
		defer timer.Stop()
		select {
		case <-done:
		case <-timer.C:
		}
		// Also remove any remaining group member if the parent exited first.
		_ = syscall.Kill(group, syscall.SIGKILL)
		<-done
	})

	base := ts.URL
	// Poll the manifest, not just the listening socket or liveness endpoint.
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	client := &http.Client{Timeout: 2 * time.Second, CheckRedirect: refuseRedirect}
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		status, body, err := fetch(ctx, client, base+manifestPath)
		if err == nil && status == http.StatusOK {
			if served, err := manifestSHA(body); err == nil {
				if served != "" && served != sha {
					t.Fatal("preview manifest SHA differs from worktree HEAD")
				}
				select {
				case <-done:
				default:
					return base
				}
			}
		}
		select {
		case <-done:
			t.Fatalf("preview exited: %s\n%s", Redact(fmt.Sprint(waitErr)), previewLogTail(logFile.Name(), dsn))
		case <-ctx.Done():
			t.Fatalf("preview manifest not ready: %s\n%s", ctx.Err(), previewLogTail(logFile.Name(), dsn))
		case <-ticker.C:
		}
	}
}

func previewLogTail(path, dsn string) string {
	f, err := os.Open(path)
	if err != nil {
		return "(preview log unavailable)"
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "(preview log unavailable)"
	}
	const limit = 64 << 10
	start := max(info.Size()-limit, 0)
	data, _ := io.ReadAll(io.NewSectionReader(f, start, limit))
	text := string(data)
	if start > 0 {
		_, text, _ = strings.Cut(text, "\n")
	} // Drop any partly read line.
	text = Redact(strings.ReplaceAll(text, dsn, "[REDACTED]"))
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	return strings.Join(lines[max(len(lines)-30, 0):], "\n")
}

func refuseRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

func fetch(ctx context.Context, client *http.Client, target string) (int, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return 0, "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body), err
}

// RawGet fetches an unparsed response and returns its status and body.
func RawGet(t *testing.T, baseURL, path string) (int, string) {
	t.Helper()
	client := &http.Client{Timeout: 15 * time.Second, CheckRedirect: refuseRedirect}
	status, body, err := fetch(t.Context(), client, baseURL+path)
	if err != nil {
		t.Fatalf("GET: %s", Redact(err.Error()))
	}
	return status, body
}

func getOK(t *testing.T, baseURL, path string) string {
	t.Helper()
	status, body := RawGet(t, baseURL, path)
	if status != http.StatusOK {
		clean := []rune(Redact(body))
		t.Fatalf("GET %s: HTTP %d: %s", Redact(path), status, string(clean[:min(len(clean), 300)]))
	}
	return body
}

// GetJSON requires HTTP 200 and decodes the JSON response into out.
func GetJSON(t *testing.T, baseURL, path string, out any) {
	t.Helper()
	if err := json.Unmarshal([]byte(getOK(t, baseURL, path)), out); err != nil {
		t.Fatalf("decode JSON: %s", Redact(err.Error()))
	}
}

// GetJSONStatus decodes a JSON object regardless of HTTP status.
func GetJSONStatus(t *testing.T, baseURL, path string) (int, map[string]any) {
	t.Helper()
	status, body := RawGet(t, baseURL, path)
	var out map[string]any
	if err := json.Unmarshal([]byte(body), &out); err != nil || out == nil {
		t.Fatalf("HTTP %d: expected JSON object: %s", status, Redact(fmt.Sprint(err)))
	}
	return status, out
}

// GetHTML requires HTTP 200 and parses the response into a queryable document.
func GetHTML(t *testing.T, baseURL, path string) *goquery.Document {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(getOK(t, baseURL, path)))
	if err != nil {
		t.Fatalf("parse HTML: %s", Redact(err.Error()))
	}
	return doc
}

func checkDensity(htmlText string, maxReading, maxMapLabelWords int) error {
	counts := semtest.MeasureHTML(htmlText)
	if err := semtest.CheckBudget(counts, maxReading, maxMapLabelWords); err != nil {
		return fmt.Errorf("reading=%d map_label=%d: %w", counts.Reading, counts.MapLabelWords, err)
	}
	return nil
}

// AssertDensity checks full rendered HTML against the supplied word budgets.
func AssertDensity(t *testing.T, htmlText string, maxReading, maxMapLabelWords int) {
	t.Helper()
	if err := checkDensity(htmlText, maxReading, maxMapLabelWords); err != nil {
		t.Fatal(err)
	}
}

// ReadOnlyPool connects to the configured live database with read-only startup
// defaults and a 15-second statement timeout on every connection.
func ReadOnlyPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	raw := LiveDSN()
	if raw == "" {
		t.Skip(skipLive)
	}
	cfg, err := pgxpool.ParseConfig(raw)
	if err != nil {
		t.Fatal("invalid live PostgreSQL DSN")
	}
	for key := range cfg.ConnConfig.RuntimeParams {
		switch strings.ToLower(key) {
		case "default_transaction_read_only", "statement_timeout":
			delete(cfg.ConnConfig.RuntimeParams, key)
		}
	}
	cfg.ConnConfig.RuntimeParams["options"] = readOnlyOptions
	cfg.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "15000"
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("create read-only pool: %s", Redact(err.Error()))
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		message := Redact(err.Error())
		if secret := cfg.ConnConfig.Password; secret != "" {
			message = strings.ReplaceAll(message, secret, "[REDACTED]")
		}
		t.Fatalf("ping read-only pool: %s", message)
	}
	return pool
}

// BrowserProbe runs the shared loopback browser probe and fails on any failed check.
func BrowserProbe(t *testing.T, target string, extraArgs ...string) map[string]any {
	t.Helper()
	result, err, stderr := BrowserProbeErr(t, target, extraArgs...)
	if err != nil {
		t.Fatalf("browser probe: %s\n%s", Redact(err.Error()), stderr)
	}
	return result
}

// BrowserProbeErr returns the decoded measurements (even for failed checks),
// the command or JSON error, and redacted stderr for diagnostics.
func BrowserProbeErr(t *testing.T, target string, extraArgs ...string) (map[string]any, error, string) {
	t.Helper()
	root, err := findRepoRoot(".")
	if err != nil {
		return nil, errors.New(Redact(err.Error())), ""
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	args := append([]string{filepath.Join(root, "scripts", "browser_probe.py"), "--url", target}, extraArgs...)
	cmd := exec.CommandContext(ctx, "/usr/bin/python3", args...)
	cmd.Env = append(cmd.Environ(), "PYTHONDONTWRITEBYTECODE=1")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, runErr := cmd.Output()
	var result map[string]any
	decodeErr := json.Unmarshal(out, &result)
	if ctx.Err() != nil {
		runErr = ctx.Err()
	}
	if runErr == nil {
		if decodeErr != nil {
			runErr = fmt.Errorf("decode browser JSON: %s", Redact(decodeErr.Error()))
		} else if result["ok"] != true {
			runErr = errors.New("browser probe did not report success")
		}
	}
	return result, runErr, Redact(stderr.String())
}
