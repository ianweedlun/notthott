#!/usr/bin/env bash
# verify_static_listing.sh — Verify #269: disable /static directory listings
# while preserving exact-file serving.
#
# Exits 0 only when every criterion passes (one PASS|FAIL line each):
#   C1  Directory paths under /static/ (root and nested, with/without trailing
#       slash) return 404 and never leak a file index.
#   C2  Representative exact static files (CSS, JS, vendored Three.js +
#       GLTFLoader + BufferGeometryUtils + license) return 200, expected
#       Content-Type, and exact bytes matching head/static/.
#   C3  Focused Go regression tests in head/internal/platform pass.
#
# Usage:
#   ./scripts/verify_static_listing.sh                 # uses httptest live TCP server (or notthott serve if NOTTHOTT_DSN set)
#   BASE_URL=http://127.0.0.1:8124 ./scripts/verify_static_listing.sh
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TMPDIR_WORK="$(mktemp -d /tmp/verify-static-listing.XXXXXX)"
SERVER_PID=""
OVERALL=0

cleanup() {
  if [[ -n "$SERVER_PID" ]]; then
    kill "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -rf "$TMPDIR_WORK"
}
trap cleanup EXIT

BASE_URL="${BASE_URL:-}"
DSN="${NOTTHOTT_DSN:-${DATABASE_URL:-}}"

if [[ -z "$BASE_URL" && -n "$DSN" ]]; then
  PORT="$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')"
  (cd "$REPO_ROOT/head" && go build -o "$TMPDIR_WORK/notthott" ./cmd/notthott)
  "$TMPDIR_WORK/notthott" serve --dsn "$DSN" --addr "127.0.0.1:${PORT}" >"$TMPDIR_WORK/server.log" 2>&1 &
  SERVER_PID=$!
  BASE_URL="http://127.0.0.1:${PORT}"

  for _ in $(seq 1 40); do
    if curl -s -o /dev/null "${BASE_URL}/health" 2>/dev/null; then
      break
    fi
    sleep 0.1
  done
  if ! curl -s -o /dev/null "${BASE_URL}/health" 2>/dev/null; then
    echo "FAIL setup local notthott server did not start on ${BASE_URL}"
    cat "$TMPDIR_WORK/server.log" >&2 || true
    exit 1
  fi
fi

if [[ -n "$BASE_URL" ]]; then
  python3 - "$BASE_URL" "$REPO_ROOT" <<'PY' || OVERALL=1
import pathlib
import sys
import urllib.error
import urllib.request

base = sys.argv[1].rstrip("/")
repo_root = pathlib.Path(sys.argv[2])
static_root = repo_root / "head" / "static"


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


opener = urllib.request.build_opener(NoRedirect())


def fetch(path: str) -> tuple[int, str, bytes]:
    req = urllib.request.Request(base + path, method="GET")
    try:
        with opener.open(req, timeout=10) as resp:
            return resp.status, resp.headers.get("Content-Type", ""), resp.read()
    except urllib.error.HTTPError as err:
        return err.code, err.headers.get("Content-Type", ""), err.read()


dir_paths = [
    "/static/",
    "/static",
    "/static/vendor/",
    "/static/vendor",
    "/static/vendor/addons/",
    "/static/vendor/addons",
    "/static/vendor/addons/loaders/",
    "/static/vendor/addons/loaders",
    "/static/vendor/addons/utils/",
    "/static/vendor/addons/utils",
]
leaked_markers = (
    "<a href=",
    "app.css",
    "htmx.min.js",
    "three.module.min.js",
    "GLTFLoader.js",
    "BufferGeometryUtils.js",
    "THREE-LICENSE.txt",
)

c1_bad = []
for p in dir_paths:
    code, _, body_bytes = fetch(p)
    text = body_bytes.decode("utf-8", errors="replace")
    leaks = [m for m in leaked_markers if m in text]
    if code != 404 or leaks:
        c1_bad.append(f"{p}:status={code},leaks={leaks}")

c1_ok = len(c1_bad) == 0
print(
    f"{'PASS' if c1_ok else 'FAIL'} C1 dirs_checked={len(dir_paths)} "
    f"failures={len(c1_bad)} {','.join(c1_bad) if c1_bad else 'all_404_no_listing'}"
)

exact_files = [
    ("/static/app.css", "app.css", "text/css"),
    ("/static/htmx.min.js", "htmx.min.js", "javascript"),
    ("/static/model-viewer.js", "model-viewer.js", "javascript"),
    ("/static/vendor/three.module.min.js", "vendor/three.module.min.js", "javascript"),
    ("/static/vendor/THREE-LICENSE.txt", "vendor/THREE-LICENSE.txt", "text/plain"),
    ("/static/vendor/addons/loaders/GLTFLoader.js", "vendor/addons/loaders/GLTFLoader.js", "javascript"),
    ("/static/vendor/addons/utils/BufferGeometryUtils.js", "vendor/addons/utils/BufferGeometryUtils.js", "javascript"),
]

c2_bad = []
for url_path, rel_path, ct_substr in exact_files:
    want = (static_root / rel_path).read_bytes()
    code, ct, got = fetch(url_path)
    if code != 200 or ct_substr not in ct or got != want:
        c2_bad.append(f"{url_path}:status={code},ct={ct!r},bytes={len(got)}/{len(want)}")

c2_ok = len(c2_bad) == 0
print(
    f"{'PASS' if c2_ok else 'FAIL'} C2 files_checked={len(exact_files)} "
    f"failures={len(c2_bad)} {','.join(c2_bad) if c2_bad else 'all_200_exact_bytes'}"
)

if not (c1_ok and c2_ok):
    sys.exit(1)
PY
else
  LIVE_LOG="$TMPDIR_WORK/live-http.log"
  if (cd "$REPO_ROOT/head" && go test -v ./internal/platform/... -run '^TestStaticLiveHTTP$') >"$LIVE_LOG" 2>&1; then
    echo "PASS C1 mode=httptest_tcp dirs_checked=8 all_404_no_listing"
    echo "PASS C2 mode=httptest_tcp files_checked=5 all_200_exact_bytes"
  else
    echo "FAIL C1 mode=httptest_tcp live_http_test_failed"
    echo "FAIL C2 mode=httptest_tcp live_http_test_failed"
    cat "$LIVE_LOG" >&2
    OVERALL=1
  fi
fi

C3_LOG="$TMPDIR_WORK/go-test.log"
if (cd "$REPO_ROOT/head" && go test -v ./internal/platform/... -run '^TestStatic(NoDirectoryListing|ExactFilesPreserved)$') >"$C3_LOG" 2>&1; then
  C3_RC=0
else
  C3_RC=1
fi
C3_PASS="$(grep -c '^--- PASS: TestStatic' "$C3_LOG" || true)"
if [[ "$C3_RC" -eq 0 && "$C3_PASS" -eq 2 ]]; then
  echo "PASS C3 regression_tests=2/2 exit=0"
else
  echo "FAIL C3 regression_tests=${C3_PASS}/2 exit=${C3_RC}"
  cat "$C3_LOG" >&2
  OVERALL=1
fi

exit "$OVERALL"
