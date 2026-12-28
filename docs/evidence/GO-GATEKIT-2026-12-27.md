# Go gatekit and shared browser probe — 2026-12-27

## API and operating boundaries

- Import `github.com/ianweedlun/notthott/head/internal/gatekit` from Go tests. CI's existing Go test job discovers the hermetic tests; no workflow or module dependency changes are needed.
- `LiveDSN()` uses the first nonempty value of `NOTTHOTT_DSN`, `DATABASE_URL`, and `DSN`, in that order. With all three unset or empty, both `StartServer` and `ReadOnlyPool` skip with `NOTTHOTT_DSN / DATABASE_URL / DSN not set; skipping live gate`. Run against the approved pin, with credentials supplied privately; do not log the DSN. `Redact` is available for diagnostics from caller-owned code.
- `BuildReadOnlyServerDSN` replaces conflicting `options` with startup defaults `default_transaction_read_only=on` and `statement_timeout=15000`; direct startup parameters that could conflict with those options are rejected. URL escaping uses `%20` for spaces because pgx treats `+` literally. `ReadOnlyPool` sets the same startup defaults on every connection, pings with a five-second deadline, and closes on cleanup. These defaults are safeguards for trusted read-only tests, not a substitute for DB permissions. Keep queries parameterized and bounded.
- `StartServer` builds in test-owned scratch (reusing the Go cache), binds an ephemeral loopback port, excludes port 8123, and polls the manifest. A reported nonempty `code.sha` must match the checkout's HEAD. From `/home/ian/notthott-serve/deploy.env` it imports only `NOTTHOTT_DIFF_PATH`, `NOTTHOTT_DIFF_POLICY`, `NOTTHOTT_RELEASE_INDEX`, and `NOTTHOTT_CODE_SOURCE`, without shell evaluation. It sets `NOTTHOTT_CODE_SHA` to checkout HEAD and `NOTTHOTT_AUDIT_LOG` to an absolute path in `t.TempDir()`, overriding inherited values and never importing the production SHA or audit path. The unit test covers both the allowlist and overrides.
- A preview runs in its own process group. Cleanup runs even on `t.Fatal`: it sends group `SIGTERM`, gives the leader up to three seconds, sends group `SIGKILL` for any remaining members, waits for the leader once, and closes the scratch log. The live test checks that the listener is gone after cleanup. Startup diagnostics are bounded to the log tail and redacted.
- `GetJSON`, `GetJSONStatus`, `GetHTML`, and `RawGet` handle HTTP GETs; `GetJSON`/`GetHTML` require 200, while the status variants preserve 404 and other status codes. `AssertDensity` applies `semtest.MeasureHTML` and `CheckBudget` to the **full** HTML. For `/vendors`, the existing exact 149-word change detector becomes a 200-word ceiling; the exact lead and row-cell assertions remain unchanged.
- `BrowserProbe` invokes `/usr/bin/python3` with an argument vector and a 60-second outer deadline; nonzero exit fails the Go test with redacted stderr. Use `BrowserProbeErr` for intentional failure checks: it returns decoded measurements (when available), an error (including `*exec.ExitError` for a nonzero exit), and redacted stderr. Install Playwright and Chromium for the local live gate. The hermetic browser test skips when `/usr/bin/python3` cannot import Playwright; other hermetic checks still run. Use a short ext4 `TMPDIR`: a nested ext4 path can still exceed Chromium's Unix socket limit.

## Browser CLI and output

```sh
/usr/bin/python3 scripts/browser_probe.py --url "http://127.0.0.1:$PORT/" \
  --viewport 1440x900 --viewport 390x844 --expect-count main=1 \
  --min-font-px 'main=14' --check-overflow
```

Stdout is one JSON object with `ok` (boolean), `failures` (array of strings), and `viewports` (object keyed by `WxH`, default `1440x900`). Each viewport has its own `ok`, `failures`, and `checks` array. The check kinds are `count` (`selector`, `count`, `expected`), `text` (`text`, `present`, `expected`) and `font` (`selector`, `min_px`, `expected`); each has `ok`. Font checks fail when no match is visible (`min_px: null`). With `--check-overflow`, `overflow` contains `scroll_width`, `inner_width`, and `ok`. For one viewport, `checks` and any `overflow` also appear at the top level. Exit status is 0 for pass, 1 for failed checks or browser errors, and 2 for invalid arguments/non-loopback URLs. Failures are echoed to stderr.

## Side by side: bespoke verifier vs. a Go gate

`wc -l scripts/verify_layerindex_counters_filters.sh` returned **206**. That script shells out to Python, implements an `HTMLParser` for form/counter/table extraction (lines 23–88), wraps HTTP and reports (91–104), then drives its route assertions (118–205). The shared helpers replace that plumbing. Below is a representative **30-line** Go gate for the form, first-page row counter, non-200 handling and mobile overflow (place in a Go test file under `head/`). It is not a port of the legacy filter/pagination and HTMX-fragment assertions; those remain in the unchanged legacy script.

| Bespoke Bash/Python | Go gate |
| --- | --- |
| Set `BASE` manually and run a preview separately | `StartServer(t)` with readiness, read-only startup and cleanup |
| `HTMLParser` subclass with row/cell/form state | `GetHTML(t, ...)` and goquery selectors |
| HTTP exception and result-reporting plumbing | `RawGet` for status; use `t.Fatalf`/`t.Errorf` for assertions |
| Separate Playwright script for layout | `BrowserProbe` with the same argument format as the CLI |

```go
package layerindex

import (
    "fmt"
    "net/http"
    "regexp"
    "strings"
    "testing"

    "github.com/ianweedlun/notthott/head/internal/gatekit"
)

func TestLiveBrowse(t *testing.T) {
    base := gatekit.StartServer(t)
    counter := regexp.MustCompile(`Showing\s+([\d,]+)\s*[–-]\s*([\d,]+)`)
    for _, path := range []string{"/vendors", "/trainers"} {
        doc := gatekit.GetHTML(t, base, path)
        if doc.Find(`form.bfilters[method="get"] input[type="search"][name="q"]`).Length() != 1 {
            t.Fatalf("%s: expected one search box", path)
        }
        var first, last int
        text := strings.TrimSpace(doc.Find(".rmeta").First().Text())
        if m := counter.FindStringSubmatch(text); len(m) == 3 {
            fmt.Sscan(strings.ReplaceAll(m[1], ",", ""), &first)
            fmt.Sscan(strings.ReplaceAll(m[2], ",", ""), &last)
        }
        if rows := doc.Find("#browse-results tbody tr").Length(); first != 1 || last != rows || rows == 0 {
            t.Errorf("%s: counter %q, rendered rows %d", path, text, rows)
        }
        status, _ := gatekit.RawGet(t, base, path)
        if status != http.StatusOK { t.Errorf("%s: HTTP %d", path, status) }
        gatekit.BrowserProbe(t, base+path, "--viewport", "390x844", "--check-overflow")
    }
}
```

## Local verification

Gatekit tests were written before the helpers. Initially the new package could not link the required API; with the first Go implementation, the URL DSN options and both browser tests still failed. The URL tests caught the actual pgx startup string difference (`+` vs `%20`); the browser tests required real Playwright output, including exit 1 for a deliberately wrong count and exit 2 for a non-loopback URL.

```text
# DSN variables explicitly unset
--- PASS: TestBrowserProbeRejectsExternalURL (0.04s)
--- PASS: TestBrowserProbeHermetic (2.97s)
--- SKIP: TestGatekitLiveSmoke (0.00s)
PASS
ok  github.com/ianweedlun/notthott/head/internal/gatekit  3.015s

# Approved live DSN [REDACTED]; PGOPTIONS unset for this run
SHOW transaction_read_only = on
SHOW statement_timeout = 15s
--- PASS: TestGatekitLiveSmoke (3.74s)
PASS
ok  github.com/ianweedlun/notthott/head/internal/gatekit  6.678s
```

The live smoke also checked the exact worktree manifest SHA, homepage `main`, `SELECT $1::int + 1` returning 42, mobile overflow and listener cleanup. `go build ./...` and `go vet ./...` exited 0; `go tool templ generate` reported `updates=0`; `go test -count=1 ./internal/surfaces/layerindex/...` passed. The doc-lint unit suite passed 9 tests. `AGENTS.md` is unchanged; this card provides the tools but does not change policy.
