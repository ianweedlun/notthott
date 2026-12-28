# Browser probe long-TMPDIR fix — 2026-12-28

Base: `d04a118714b9941477e5c407528c3901dd8bd4f67b8130bc8189d19f431f234d` (`origin/main`, PR #446).
Branch: `fix/browser-probe-tmpdir` (local commit only).

## Root cause

`scripts/browser_probe.py` launches Chromium through Playwright. Playwright creates the
temporary Chromium profile under `TMPDIR`, and Chromium places its process-singleton UNIX
socket at `<TMPDIR>/org.chromium.Chromium.XXXXXX/SingletonSocket`. Linux `sun_path` is
capped at 108 bytes, so an ext4 scratch `TMPDIR` deeper than roughly 60 characters makes
Chromium abort at launch with `FATAL chrome/browser/process_singleton_posix.cc:317
Socket path too long` (Playwright surfaces this as `TargetClosedError`, signal SIGTRAP).

GitHub CI and short-`TMPDIR` runs pass because `/tmp` is short; pre-deploy runs with an
ext4 scratch `TMPDIR` failed. The probe is the shared gate helper, so the fix lives inside
the probe (protects Go `gatekit` callers and direct Python callers alike).

## Fix

- `scripts/browser_probe.py`: at the top of the module (before Playwright is imported),
  create a short private dir `_SHORT_TMP = tempfile.mkdtemp(prefix="pw-", dir="/tmp")`,
  set `os.environ["TMPDIR"] = _SHORT_TMP`, and reset `tempfile.tempdir = None` so Python
  re-reads the new `TMPDIR`. Wrap the `__main__` `main()` call in `try/finally` that runs
  `shutil.rmtree(_SHORT_TMP, ignore_errors=True)` on every exit path (success, failed
  checks, refusal, exception, `--help`). Flags, JSON output schema and exit codes are
  unchanged.
- `head/internal/gatekit/gatekit_test.go`: appended `TestBrowserProbeLongTmpDir` (pure
  end-of-file insertion). It builds a local `httptest` page, creates a nested TMPDIR path
  > 95 characters, sets it with `t.Setenv("TMPDIR", deep)`, and asserts `BrowserProbe`
  succeeds with `--check-overflow --expect-count main=1`.

## RED proof on clean base (`d04a1187`)

Command (base worktree, long ext4 TMPDIR of 74 chars):
`TMPDIR=/home/ian/.hermes/profiles/orchestrator/cache/scratch/tmp-repro-long-dir-a go test -count=1 -run '^TestBrowserProbeHermetic$' -v ./internal/gatekit`
→ exit 1. Exact Chromium failure line:

```
[pid=3339477][err] [3339477:3339477:1227/201813.153886:FATAL:chrome/browser/process_singleton_posix.cc:317] Socket path too long: /home/ian/.hermes/profiles/orchestrator/cache/scratch/tmp-repro-long-dir-a/org.chromium.Chromium.xuZ7FS/SingletonSocket.
--- FAIL: TestBrowserProbeHermetic (0.52s)
```

Sabotage proof for the new regression test (candidate `gatekit_test.go` copied into the
clean base worktree, then restored): `go test -count=1 -run '^TestBrowserProbeLongTmpDir$' -v ./internal/gatekit`
→ exit 1, `deep TMPDIR path length 193`, same `Socket path too long` FATAL,
`--- FAIL: TestBrowserProbeLongTmpDir (0.54s)`.

## GREEN proof on candidate with long TMPDIR (74-char path)

- `go test -count=1 -v ./internal/gatekit/...` → exit 0, package ok 3.680s:
  - `--- PASS: TestBrowserProbeHermetic (2.52s)`
  - `deep TMPDIR path length 220: .../tmp-repro-long-dir-a/TestBrowserProbeLongTmpDir1732871204/001/deep-segment-...` (8 segments)
  - `--- PASS: TestBrowserProbeLongTmpDir (1.12s)`
- `go test -count=1 ./...` from `head/` with `TMPDIR` long, no `NOTTHOTT_DSN`/`DATABASE_URL`/`DSN`
  → exit 0, 52 `ok` packages, 0 `FAIL`.
- `go vet ./...` → exit 0; `go build ./...` → exit 0.
- `PYTHONDONTWRITEBYTECODE=1 /usr/bin/python3 -B -m unittest toolkit.tests.test_doc_lint -v`
  → Ran 9 tests, `OK`, exit 0.
- Exit-code / JSON contract matrix on candidate with long TMPDIR: normal probe 0;
  failed check 1 (`"ok": false`); external URL refusal 2 with the unchanged JSON failure
  shape; `--help` 0.

## Chromium singleton socket path length

Observed during a real candidate probe run on the long TMPDIR:

```
SINGLETON_SOCKET_PATH /tmp/pw-d_11n88i/org.chromium.Chromium.L2uYrU/SingletonSocket LEN 61
```

61 bytes, well under Linux `sun_path` (108) and under the 100-byte check target.

## `/tmp` temp-dir leak check

`ls -d /tmp/pw-* | wc -l`:

| Point | Count |
| --- | --- |
| Before gatekit `-v` run | 0 |
| After gatekit `-v` run (both browser tests) | 0 |
| Before full `go test ./...` | 0 |
| After full `go test ./...` (52 packages) | 0 |
| Before/after refusal + failed-check + `--help` matrix | 0 / 0 |
| After standalone socket-path probe | 0 |

`shutil.rmtree(_SHORT_TMP, ignore_errors=True)` in `finally` removes the Playwright
profile and Chromium socket directory recursively; zero `/tmp/pw-*` directories remained
across every exit path.

## Files changed (allowlist)

- `scripts/browser_probe.py`
- `head/internal/gatekit/gatekit_test.go`
- `docs/evidence/BROWSER-PROBE-TMPDIR-FIX-2026-12-28.md`
