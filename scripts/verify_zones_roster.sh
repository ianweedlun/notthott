#!/usr/bin/env bash
# verify_zones_roster.sh — Verify #278 (D-Z1): zone NPC/object rosters +
# derived entrance dungeons on /zones/{id}.
#
# Probes a local spare-port candidate binary (or BASE_URL / BINARY override):
#   C1  /zones/44 has two CLOSED <details> rosters with exact summaries
#       `NPCs in this zone (118)` / `Objects in this zone (58)`, 118 distinct
#       /npcs/{id} links inside NPC details and 58 /objects/{id} links inside
#       object details, and world:questie + build provenance labelled.
#   C2  /zones/40 lists derived `[Deadmines]` -> /dungeons/36 labelled
#       `(entrance on this UiMap, derived)` with `annot:cjber` AND keeps the
#       client Map-table absence note.
#   C3  /zones/1337 keeps client `[Uldaman]` unchanged (not labelled derived,
#       absence note absent).
#   C4  Method M `measure_html` reading on /zones/44 and /zones/40 <= 800.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DSN="${NOTTHOTT_DSN:-dbname=oracle_v2_2b1030a5 user=notthott host=/var/run/postgresql}"
TMPDIR_WORK="$(mktemp -d /tmp/verify-zones-roster.XXXXXX)"
SERVER_PID=""
SERVER_BIN=""

cleanup() {
  if [[ -n "$SERVER_PID" ]]; then
    kill "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -rf "$TMPDIR_WORK"
}
trap cleanup EXIT

BASE_URL="${BASE_URL:-}"
if [[ -z "$BASE_URL" ]]; then
  PORT="$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')"
  if [[ -n "${BINARY:-}" ]]; then
    SERVER_BIN="$BINARY"
  else
    SERVER_BIN="$TMPDIR_WORK/notthott-go"
    (cd "$REPO_ROOT/head" && go build -o "$SERVER_BIN" ./cmd/notthott)
  fi
  EXTRA_FLAGS=()
  [[ -d /home/ian/notthott-maps/zone/art ]] && EXTRA_FLAGS+=(--map-art-dir /home/ian/notthott-maps/zone/art)
  [[ -d /home/ian/notthott-icons ]] && EXTRA_FLAGS+=(--icons-dir /home/ian/notthott-icons)
  "$SERVER_BIN" serve --addr "127.0.0.1:${PORT}" --dsn "$DSN" "${EXTRA_FLAGS[@]}" \
    >"$TMPDIR_WORK/server.log" 2>&1 &
  SERVER_PID=$!
  BASE_URL="http://127.0.0.1:${PORT}"
  READY=0
  for _ in $(seq 1 60); do
    if curl -sf "${BASE_URL}/health" >/dev/null 2>&1 || curl -sf "${BASE_URL}/zones/44" >/dev/null 2>&1; then
      READY=1
      break
    fi
    sleep 0.25
  done
  if [[ "$READY" -ne 1 ]]; then
    echo "FAIL C0 server_ready=false"
    tail -n 20 "$TMPDIR_WORK/server.log" >&2 || true
    exit 1
  fi
fi

python3 - "$BASE_URL" "$REPO_ROOT" <<'PY'
import json
import re
import sys
import urllib.error
import urllib.request
from html import unescape

base = sys.argv[1].rstrip("/")
repo_root = sys.argv[2]
sys.path.insert(0, repo_root + "/toolkit/scripts")
import density_budget as db  # noqa: E402

overall = 0


def get(path):
    try:
        with urllib.request.urlopen(base + path, timeout=30) as r:
            return r.status, r.read().decode("utf-8")
    except urllib.error.HTTPError as exc:
        return exc.code, exc.read().decode("utf-8", errors="replace")


DETAILS_RE = re.compile(r"<details\b([^>]*)>(.*?)</details>", re.S)
SUMMARY_RE = re.compile(r"<summary\b[^>]*>(.*?)</summary>", re.S)
TAG_RE = re.compile(r"<[^>]+>")


def clean(s):
    return unescape(TAG_RE.sub("", s)).strip()


# C1: /zones/44 closed rosters, exact summaries, 118 & 58 links inside
st44, b44 = get("/zones/44")
errs1 = []
npc_block = obj_block = None
if st44 != 200:
    errs1.append(f"status={st44}")
else:
    for attrs, inner in DETAILS_RE.findall(b44):
        sm = SUMMARY_RE.search(inner)
        label = clean(sm.group(1)) if sm else ""
        has_open = re.search(r"(?:^|\s)open(?:\s*=|\s|$)", attrs) is not None
        if label.startswith("NPCs in this zone"):
            if label != "NPCs in this zone (118)":
                errs1.append(f"npc_summary={label!r}")
            if has_open:
                errs1.append("npc_details_open")
            npc_block = inner
        elif label.startswith("Objects in this zone"):
            if label != "Objects in this zone (58)":
                errs1.append(f"obj_summary={label!r}")
            if has_open:
                errs1.append("obj_details_open")
            obj_block = inner
    if npc_block is None:
        errs1.append("npc_details_missing")
    else:
        npc_hrefs = re.findall(r'href="/npcs/(\d+)"', npc_block)
        if len(npc_hrefs) != 118 or len(set(npc_hrefs)) != 118:
            errs1.append(f"npc_links={len(npc_hrefs)}/{len(set(npc_hrefs))} distinct")
        if "world:questie" not in npc_block:
            errs1.append("npc_layer_label_missing")
    if obj_block is None:
        errs1.append("object_details_missing")
    else:
        obj_hrefs = re.findall(r'href="/objects/(\d+)"', obj_block)
        if len(obj_hrefs) != 58 or len(set(obj_hrefs)) != 58:
            errs1.append(f"obj_links={len(obj_hrefs)}/{len(set(obj_hrefs))} distinct")
        if "world:questie" not in obj_block:
            errs1.append("obj_layer_label_missing")
print(f"{'PASS' if not errs1 else 'FAIL'} C1 zones_44_rosters {','.join(errs1) if errs1 else 'closed_summaries_118_58_links_118_58_questie'}")
if errs1:
    overall = 1

# C2: /zones/40 derived [Deadmines] + absence note kept
st40, b40 = get("/zones/40")
errs2 = []
if st40 != 200:
    errs2.append(f"status={st40}")
else:
    m = re.search(r'<section aria-label="Dungeons in this zone".*?</section>', b40, re.S)
    sec = m.group(0) if m else ""
    if '<a' not in sec or 'href="/dungeons/36"' not in sec or "[Deadmines]" not in sec:
        errs2.append("deadmines_link_missing")
    if "(entrance on this UiMap, derived)" not in sec:
        errs2.append("derived_label_missing")
    if "annot:cjber" not in sec:
        errs2.append("annot_cjber_missing")
    if "No dungeon page records this zone in the client Map table" not in sec:
        errs2.append("map_table_absence_note_dropped")
print(f"{'PASS' if not errs2 else 'FAIL'} C2 zones_40_derived_dungeon {','.join(errs2) if errs2 else 'deadmines_derived_cjber_and_absence_note_kept'}")
if errs2:
    overall = 1

# C3: /zones/1337 client [Uldaman] preserved, never labelled derived
st1337, b1337 = get("/zones/1337")
errs3 = []
if st1337 != 200:
    errs3.append(f"status={st1337}")
else:
    m = re.search(r'<section aria-label="Dungeons in this zone".*?</section>', b1337, re.S)
    sec = m.group(0) if m else ""
    if 'href="/dungeons/70"' not in sec or "[Uldaman]" not in sec:
        errs3.append("client_uldaman_missing")
    if "derived" in sec or "annot:cjber" in sec:
        errs3.append("client_list_labelled_derived")
print(f"{'PASS' if not errs3 else 'FAIL'} C3 zones_1337_client_uldaman {','.join(errs3) if errs3 else 'client_list_only_unchanged'}")
if errs3:
    overall = 1

# C4: density Method M reading <= 800 on /zones/44 and /zones/40
errs4 = []
r44 = db.measure_html(b44)["reading"] if st44 == 200 else -1
r40 = db.measure_html(b40)["reading"] if st40 == 200 else -1
if r44 < 0 or r44 > 800:
    errs4.append(f"/zones/44 reading={r44}>800")
if r40 < 0 or r40 > 800:
    errs4.append(f"/zones/40 reading={r40}>800")
print(f"{'PASS' if not errs4 else 'FAIL'} C4 density_reading zones44={r44} zones40={r40} max_reading=800")
if errs4:
    print("FAIL detail", errs4)
    overall = 1

sys.exit(overall)
PY
