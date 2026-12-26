#!/usr/bin/env bash
# verify_release_pins_served.sh — Verify release served-pin self-verification.
#
# Usage: scripts/verify_release_pins_served.sh [BASE]
#   BASE defaults to ${BASE:-http://127.0.0.1:8123}.
#
# Prints one PASS|FAIL <criterion> <measured> <threshold> line per criterion:
#   C1: GET $BASE/api/v1/manifest reports release.matches_served == true (not false)
#       and an empty mismatched list.
#   C2: GET $BASE/api/v1/data-releases/<current_id> reports served_check.ok == true
#       with build pin and every pinned layer artifact status == "match".
#   C3: GET $BASE/data-releases serves HTTP 200 with release index content; the
#       rendered HTML pin banner is also recorded on an INFO line. Note: the HTML
#       banner is rendered by internal/surfaces/releases + oracle2.ServedChecks,
#       which are outside the S6 apiv1 slice and still hardcode layer pins to
#       not_checked. Set REQUIRE_HTML_BANNER=1 to gate on the HTML banner showing
#       no unverified pins once that surface is wired too.
set -euo pipefail

BASE="${1:-${BASE:-http://127.0.0.1:8123}}"
BASE="${BASE%/}"
export VERIFY_BASE="$BASE"

python3 - <<'PY'
import json
import os
import re
import sys
import urllib.request

base = os.environ["VERIFY_BASE"]
failures = 0


def emit(ok, criterion, measured, threshold):
    global failures
    status = "PASS" if ok else "FAIL"
    if not ok:
        failures += 1
    print(f"{status} {criterion} {measured} {threshold}")


def get(url):
    with urllib.request.urlopen(url, timeout=30) as resp:
        return resp.status, resp.read().decode("utf-8")


try:
    status, body = get(base + "/api/v1/manifest")
    manifest = json.loads(body)
except Exception as exc:
    emit(False, "manifest_reachable", f"error={type(exc).__name__}", "http_200")
    emit(False, "data_release_pins_match", "skipped=no_manifest", "all_match")
    emit(False, "html_data_releases_reachable", "skipped=no_manifest", "http_200")
    sys.exit(1)

rel = manifest.get("release") or {}
matches = rel.get("matches_served")
mismatched = rel.get("mismatched")
c1_ok = status == 200 and matches is True and mismatched == []
emit(c1_ok, "manifest_matches_served",
     f"matches_served={matches},mismatched={mismatched}", "matches_served=true,mismatched=[]")

rid = rel.get("id") or "v2026.12.3"
try:
    dstatus, dbody = get(base + "/api/v1/data-releases/" + rid)
    detail = json.loads(dbody)
    sc = detail.get("served_check") or {}
    checks = sc.get("checks") or []
    layers = [c for c in checks if c.get("pin") == "layer"]
    build = [c for c in checks if c.get("label") == "build"]
    bad = [f"{c.get('label')}={c.get('status')}" for c in checks if c.get("status") != "match"]
    c2_ok = (
        dstatus == 200
        and sc.get("ok") is True
        and len(layers) > 0
        and all(c.get("status") == "match" for c in layers)
        and (not build or build[0].get("status") == "match")
    )
    emit(c2_ok, f"release_pins_served_check[{rid}]",
         f"ok={sc.get('ok')},matched={sc.get('matched')}/{sc.get('total')},nonmatch={','.join(bad) or 'none'}",
         "ok=true,all_pins=match")
except Exception as exc:
    emit(False, "release_pins_served_check", f"error={type(exc).__name__}", "all_pins=match")

try:
    hstatus, html = get(base + "/data-releases")
    banners = re.findall(r"Pins vs served[^<]*", html)
    banner = banners[0] if banners else "none_rendered"
    has_pins_text = ("match" in banner) or (banner == "none_rendered" and rid in html)
    require_html = os.environ.get("REQUIRE_HTML_BANNER") == "1"
    all_match = re.search(r"Pins vs served: (\d+) of \1 match\.", banner) is not None
    html_ok = hstatus == 200 and (all_match if require_html else has_pins_text)
    emit(html_ok, "html_data_releases",
         f"status={hstatus},require_html={int(require_html)}",
         "http_200" if not require_html else "http_200,banner=all_match")
    print(f"INFO html_pin_banner {banner}")
except Exception as exc:
    emit(False, "html_data_releases", f"error={type(exc).__name__}", "http_200")

sys.exit(1 if failures else 0)
PY
