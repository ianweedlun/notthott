#!/usr/bin/env bash
# verify_data_releases_html_pins.sh — Verify /data-releases HTML pins agree with
# /api/v1 served_check (S7).
#
# Usage: scripts/verify_data_releases_html_pins.sh [BASE]
#   BASE defaults to ${BASE:-http://127.0.0.1:8124}.
#
# Prints PASS|FAIL <criterion> <measured> <threshold> lines and exits 0 only when
# every criterion passes.
set -euo pipefail

BASE="${1:-${BASE:-http://127.0.0.1:8124}}"
BASE="${BASE%/}"
export VERIFY_BASE="$BASE"

python3 - <<'PY'
import json
import os
import re
import sys
import urllib.request
from html.parser import HTMLParser

base = os.environ["VERIFY_BASE"]
failures = 0


def emit(ok, criterion, measured, threshold):
    global failures
    if not ok:
        failures += 1
    print(f"{'PASS' if ok else 'FAIL'} {criterion} {measured} {threshold}")


def get(url):
    with urllib.request.urlopen(url, timeout=30) as resp:
        return resp.status, resp.read().decode("utf-8")


class DetailPinParser(HTMLParser):
    """Extract label -> status from detail-page pin tables via data-status."""

    def __init__(self):
        super().__init__()
        self.section = None
        self.in_h2 = False
        self.h2_text = []
        self.in_table = False
        self.table_status = None
        self.in_cell = False
        self.cell_header = False
        self.cell_text = []
        self.cur_label = None
        self.rows = {}
        self.layer_label = None
        self.result = {}

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        if tag == "section":
            self.section = "other"
        elif tag == "h2":
            self.in_h2 = True
            self.h2_text = []
        elif tag == "table" and self.section in ("build", "layers", "diff"):
            self.in_table = True
            self.table_status = None
            self.layer_label = None
            self.rows = {}
        elif self.in_table and tag == "tr":
            self.cur_label = None
        elif self.in_table and tag == "th":
            self.in_cell = True
            self.cell_header = True
            self.cell_text = []
        elif self.in_table and tag == "td":
            self.in_cell = True
            self.cell_header = False
            self.cell_text = []
        if self.in_table and "data-status" in attrs and self.table_status is None:
            self.table_status = attrs["data-status"]

    def handle_endtag(self, tag):
        if tag == "h2":
            self.in_h2 = False
            heading = "".join(self.h2_text).strip().lower()
            if heading.startswith("build pin"):
                self.section = "build"
            elif heading.startswith("layer pins"):
                self.section = "layers"
            elif heading.startswith("diff artifact"):
                self.section = "diff"
        elif self.in_cell and tag in ("th", "td"):
            self.in_cell = False
            txt = "".join(self.cell_text).strip()
            if self.cell_header:
                self.cur_label = txt
            else:
                self.rows[self.cur_label or ""] = txt
        elif tag == "table" and self.in_table:
            self.in_table = False
            status = self.table_status or self._status_from_text(self.rows.get("Matches served", ""))
            if self.section == "build":
                self.result["build"] = status
            elif self.section == "diff":
                self.result["diff"] = status
            elif self.section == "layers" and self.rows.get("Layer"):
                self.result[self.rows["Layer"]] = status

    def handle_data(self, data):
        if self.in_h2:
            self.h2_text.append(data)
        if self.in_cell:
            self.cell_text.append(data)

    @staticmethod
    def _status_from_text(text):
        t = text.strip().lower()
        if t.startswith("match") or t == "yes":
            return "match"
        if t.startswith("mismatch") or t.startswith("no"):
            return "mismatch"
        if t.startswith("not recorded"):
            return "not_recorded"
        if t.startswith("not checked"):
            return "not_checked"
        if t.startswith("unverified"):
            return "unverified"
        return t or "unknown"


try:
    hstatus, index_html = get(base + "/data-releases")
    no_6 = "6 could not be verified" not in index_html
    no_1of7 = "1 of 7 match" not in index_html
    emit(hstatus == 200 and no_6, "html_index_no_6_unverified",
         f"http={hstatus},has_6_unverified={int(not no_6)}", "http=200,has_6_unverified=0")
    emit(hstatus == 200 and no_1of7, "html_index_no_1_of_7_banner",
         f"http={hstatus},has_1of7={int(not no_1of7)}", "http=200,has_1of7=0")

    rid = ""
    try:
        _, mbody = get(base + "/api/v1/manifest")
        rid = (json.loads(mbody).get("release") or {}).get("id") or ""
    except Exception:
        pass
    if not rid:
        m = re.search(r'href="/data-releases/(v[0-9]+\.[0-9]+\.[0-9]+)"', index_html)
        rid = m.group(1) if m else ""
    emit(bool(rid), "current_release_id", rid or "missing", "nonempty")
    if not rid:
        sys.exit(1)

    ds, dbody = get(base + f"/api/v1/data-releases/{rid}")
    payload = json.loads(dbody)
    sc = payload.get("served_check") or {}
    api_status = {c.get("label"): c.get("status") for c in (sc.get("checks") or [])}

    hs, html = get(base + f"/data-releases/{rid}")
    parser = DetailPinParser()
    parser.feed(html)
    html_status = parser.result

    expected_labels = set(api_status)
    emit(hs == 200 and set(html_status) == expected_labels and len(expected_labels) == 7,
         "html_api_pin_label_parity",
         f"html_count={len(html_status)},api_count={len(expected_labels)},missing={','.join(sorted(expected_labels - set(html_status))) or 'none'}",
         "labels_equal,7_pins")
    for label in sorted(expected_labels):
        hval = html_status.get(label, "missing")
        aval = api_status[label]
        emit(hval == aval, f"pin_status_parity[{label}]",
             f"html={hval},api={aval}", "html_eq_api")
except Exception as exc:
    emit(False, "html_api_parity_probe", f"error={type(exc).__name__}:{exc}", "no_error")

sys.exit(1 if failures else 0)
PY
