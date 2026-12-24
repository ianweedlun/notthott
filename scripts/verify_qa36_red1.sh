#!/usr/bin/env bash
# verify_qa36_red1.sh — QA-36 RED-1 fix verification (card t_aa04d9b4).
#
# Exits 0 only when every criterion holds (one PASS|FAIL line each):
#   (a) v2026.12.1 in the live index is byte-identical to its QA-36 state
#       (raw-text compare against the pre-fix snapshot) and the live index
#       is exactly [v2026.12.1, v2026.12.2] and the strict loader accepts it;
#   (b) v2026.12.2's oracle layer sha256 == sha256 of the artifact the
#       serving unit's effective ExecStart names via --oracle;
#   (c) every v2026.12.2 layer sha256 verifies against the on-disk
#       artifact, and the diff pin sha256 matches the unit's --diff-db;
#   (d) the annot layer's retrieved_at is present-with-source (equal to the
#       retrieved_at the unit's oracle artifact itself records for that
#       sha256-matched input in oracle_meta.inputs_json) OR the repo
#       renderer emits the amber "not recorded" state — and no rendered
#       release page contains a bare em-dash "Retrieved at" row;
#   (e) the served manifest's oracle rules_version == the index v2026.12.2
#       oracle layer rules_version;
#   C3   the unit's --release-index still points at this index path and the
#       v2026.12.2 oracle pin path equals the unit's --oracle artifact path.
#
# The release index is a PRIVATE artifact outside git — this script only
# reads it (plus the pinned data artifacts it references).
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
INDEX="${RELEASE_INDEX:-/home/ian/notthott-data/release-index-2026-12-23.json}"
QA36_SNAPSHOT="${QA36_SNAPSHOT:-/home/ian/notthott-data/release-index-2026-12-23.qa36.json}"
UNIT="${NOTTHOTT_UNIT:-notthott-serve}"
VENV_PY="${VENV_PY:-$([ -x "$REPO_ROOT/toolkit/.venv/bin/python" ] && echo "$REPO_ROOT/toolkit/.venv/bin/python" || echo python3)}"

export INDEX QA36_SNAPSHOT UNIT
export PYTHONPATH="$REPO_ROOT/toolkit"

OVERALL=0
"$VENV_PY" <<'PY' || OVERALL=1
import hashlib
import json
import os
import re
import sqlite3
import subprocess
import sys
import urllib.request
from datetime import datetime

import notthott.diff_surface as diff_surface
import notthott.releases as releases

INDEX = os.environ["INDEX"]
SNAPSHOT = os.environ["QA36_SNAPSHOT"]
UNIT = os.environ["UNIT"]

EMDASH_ROW = '<div class="fl">Retrieved at</div><div class="fv">\u2014</div>'
NOT_RECORDED_ROW = (
    '<div class="fl">Retrieved at</div>'
    '<div class="fv"><span class="b warn">not recorded</span></div>'
)


def line(pas, criterion, measured, threshold):
    print(f"{'PASS' if pas else 'FAIL'} {criterion} {measured} {threshold}")


def sha256_file(path):
    h = hashlib.sha256()
    with open(path, "rb") as fh:
        for chunk in iter(lambda: fh.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def first_release_text(path):
    """Raw JSON text of releases[0] (byte-exact, string-aware scan)."""
    text = open(path, encoding="utf-8").read()
    doc = json.loads(text)
    start = text.index('"releases": [')
    i = text.index("{", start)
    depth, j, in_str, esc = 0, i, False, False
    while j < len(text):
        ch = text[j]
        if in_str:
            if esc:
                esc = False
            elif ch == "\\":
                esc = True
            elif ch == '"':
                in_str = False
        else:
            if ch == '"':
                in_str = True
            elif ch == "{":
                depth += 1
            elif ch == "}":
                depth -= 1
                if depth == 0:
                    return doc, text[i:j + 1]
        j += 1
    raise ValueError(f"{path}: unbalanced releases[0] object")


def instant(value):
    return datetime.fromisoformat(str(value).replace("Z", "+00:00"))


live = json.loads(open(INDEX, encoding="utf-8").read())
snap = json.loads(open(SNAPSHOT, encoding="utf-8").read())
live_ids = [r["id"] for r in live["releases"]]
snap_ids = [r["id"] for r in snap["releases"]]
live_first_raw = first_release_text(INDEX)[1]
snap_first_raw = first_release_text(SNAPSHOT)[1]

# --- (a) v2026.12.1 byte-identical to its QA-36 state; append-only -------------
try:
    releases.load_release_index(INDEX)
    loader = "accepted"
except releases.ReleaseIndexError as exc:
    loader = f"rejected({exc})"
a_ok = (
    live_first_raw == snap_first_raw
    and snap_ids == ["v2026.12.1"]
    and live_ids == ["v2026.12.1", "v2026.12.2"]
    and loader == "accepted"
)
line(a_ok, "a",
     f"v2026.12.1_raw_bytes={'same' if live_first_raw == snap_first_raw else 'DIFFER'},"
     f"snapshot_ids={'+'.join(snap_ids)},live_ids={'+'.join(live_ids)},"
     f"loader={loader},snapshot_sha256={sha256_file(SNAPSHOT)}",
     "v2026.12.1_byte_identical+append_only+loader_accepts")

rel2 = live["releases"][1]
oracle_layer = next(l for l in rel2["layers"] if l.get("layer") == "oracle")
annot_layer = next(l for l in rel2["layers"] if l.get("layer") == "annot")

# --- effective ExecStart of the serving unit -----------------------------------
show = subprocess.run(
    ["systemctl", "--user", "show", UNIT, "-p", "ExecStart"],
    capture_output=True, text=True, check=True,
).stdout
m = re.search(r"argv\[\]=(.*?) ; ignore_errors", show)
if not m:
    raise SystemExit(f"cannot parse ExecStart argv for unit {UNIT}: {show!r}")
argv = m.group(1).split()


def flag(name):
    return argv[argv.index(name) + 1] if name in argv else None


oracle_flag = flag("--oracle")
diff_flag = flag("--diff-db")
ri_flag = flag("--release-index")
port = flag("--port") or "8123"

# --- (b) v2026.12.2 oracle pin == the artifact the unit serves ----------------
if oracle_flag and os.path.isfile(oracle_flag):
    unit_oracle_sha = sha256_file(oracle_flag)
    b_ok = oracle_layer.get("sha256") == unit_oracle_sha
else:
    unit_oracle_sha = "missing"
    b_ok = False
line(b_ok, "b",
     f"index_oracle_sha={str(oracle_layer.get('sha256'))[:16]}\u2026,"
     f"unit_oracle={oracle_flag or 'none'},unit_oracle_sha={str(unit_oracle_sha)[:16]}\u2026",
     "index_oracle_sha==sha256(unit_execstart_oracle)")

# --- (c) every v2026.12.2 layer pin verifies on disk ---------------------------
data_dir = os.path.dirname(os.path.abspath(INDEX))
verified, missing = 0, []
for layer in rel2["layers"]:
    path = os.path.join(data_dir, str(layer.get("artifact")))
    if not os.path.isfile(path) or sha256_file(path) != layer.get("sha256"):
        missing.append(str(layer.get("artifact")))
    else:
        verified += 1
diff_state = "unverified"
if diff_flag and os.path.isfile(diff_flag) and (rel2.get("diff") or {}).get("sha256"):
    diff_state = ("match" if sha256_file(diff_flag) == rel2["diff"]["sha256"]
                  else "MISMATCH")
c_ok = verified == len(rel2["layers"]) and not missing and diff_state == "match"
line(c_ok, "c",
     f"layers_verified={verified}/{len(rel2['layers'])},missing={missing or 'none'},"
     f"diff_pin={diff_state}",
     f"{len(rel2['layers'])}/{len(rel2['layers'])}+diff_match")

# --- (d) annot retrieved_at honesty --------------------------------------------
html_new = diff_surface._data_release_detail_html(rel2)
html_old = diff_surface._data_release_detail_html(live["releases"][0])
no_emdash_rows = EMDASH_ROW not in html_new and EMDASH_ROW not in html_old
old_annot_not_recorded = NOT_RECORDED_ROW in html_old
if annot_layer.get("retrieved_at"):
    conn = sqlite3.connect(f"file:{oracle_flag}?mode=ro", uri=True)
    meta = dict(conn.execute("SELECT key, value FROM oracle_meta").fetchall())
    annot_in = (json.loads(meta.get("inputs_json") or "{}")).get("annot") or {}
    src_ts = annot_in.get("retrieved_at")
    present_with_source = bool(
        src_ts
        and instant(src_ts) == instant(annot_layer["retrieved_at"])
        and annot_in.get("sha256") == annot_layer.get("sha256")
    )
    d_desc = (f"annot_retrieved_at={annot_layer['retrieved_at']},"
             f"source=oracle_meta.inputs_json.annot@{os.path.basename(oracle_flag)}:"
             f"{src_ts},sha_matched={annot_in.get('sha256') == annot_layer.get('sha256')}")
else:
    present_with_source = False
    d_desc = (f"annot_retrieved_at=absent,"
             f"renderer_not_recorded={NOT_RECORDED_ROW in html_new}")
d_ok = (
    (present_with_source or NOT_RECORDED_ROW in html_new)
    and no_emdash_rows
    and old_annot_not_recorded
)
line(d_ok, "d",
     f"{d_desc},emdash_retrieved_at_rows={0 if no_emdash_rows else 'PRESENT'},"
     f"v2026.12.1_annot_renders_not_recorded={old_annot_not_recorded}",
     "present-with-source_or_not_recorded,no_bare_emdash")

# --- (e) served manifest rules_version == index oracle rules_version -----------
try:
    manifest = json.load(urllib.request.urlopen(
        f"http://127.0.0.1:{port}/api/v1/manifest", timeout=15))
    served_rv = (manifest.get("oracle") or {}).get("rules_version")
except Exception as exc:  # noqa: BLE001 — report, don't crash
    served_rv = f"unreachable({exc.__class__.__name__})"
e_ok = served_rv == oracle_layer.get("rules_version")
line(e_ok, "e",
     f"manifest_rules_version={served_rv},index_oracle_rules_version={oracle_layer.get('rules_version')}",
     "manifest_rules_version==index_rules_version")

# --- C3 unit flags still point at this index / this oracle ---------------------
pin_path = os.path.join(data_dir, str(oracle_layer.get("artifact")))
c3_ok = (
    ri_flag == os.path.abspath(INDEX)
    and pin_path == (os.path.abspath(oracle_flag) if oracle_flag else None)
    and b_ok
)
line(c3_ok, "C3",
     f"release_index_flag={ri_flag},index={os.path.abspath(INDEX)},"
     f"oracle_pin={pin_path},unit_oracle={oracle_flag}",
     "release_index_same_path,oracle_pin==unit_oracle")

sys.exit(0 if (a_ok and b_ok and c_ok and d_ok and e_ok and c3_ok) else 1)
PY

exit "$OVERALL"
