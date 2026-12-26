#!/usr/bin/env bash
# verify_trainers_index_union.sh — issue #276 / D-T1 /trainers union index check.
# Usage: BASE=http://127.0.0.1:<port> bash scripts/verify_trainers_index_union.sh
# (or pass BASE as $1; defaults to http://127.0.0.1:8123).
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BASE="${BASE:-${1:-http://127.0.0.1:8123}}"
export BASE REPO_ROOT

python3 - <<'PY'
import json
import os
import sys
import urllib.request
from html.parser import HTMLParser

sys.path.insert(0, os.path.join(os.environ["REPO_ROOT"], "toolkit", "scripts"))
from density_budget import measure_html  # noqa: E402

BASE = os.environ["BASE"].rstrip("/")


def get(path):
    req = urllib.request.Request(BASE + path, headers={"User-Agent": "verify-trainers-union/1.0"})
    with urllib.request.urlopen(req, timeout=30) as resp:
        return resp.status, resp.read().decode("utf-8")


class IndexParser(HTMLParser):
    def __init__(self):
        super().__init__()
        self.in_sources_table = False
        self.in_thead = False
        self.in_tr = False
        self.cur_tag = None
        self.cur_text = []
        self.headers = []
        self.rows = []          # list of list of td texts
        self.row_hrefs = []     # first-td link hrefs per row
        self.cur_row = None
        self.cur_hrefs = None
        self.cur_links = []
        self.in_lead = False
        self.lead_parts = []

    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        if tag == "table" and "sources-table" in a.get("class", "").split():
            self.in_sources_table = True
        elif tag == "thead" and self.in_sources_table:
            self.in_thead = True
        elif tag == "tr" and self.in_sources_table and not self.in_thead:
            self.in_tr = True
            self.cur_row = []
            self.cur_hrefs = []
        elif self.in_tr and tag == "td":
            self.cur_tag = tag
            self.cur_text = []
            self.cur_links = []
        elif self.in_thead and tag == "th":
            self.cur_tag = tag
            self.cur_text = []
            self.cur_links = []
        elif tag == "a" and self.cur_tag == "td":
            self.cur_links.append(a.get("href", ""))
        if tag == "p" and "sources-lead" in a.get("class", "").split():
            self.in_lead = True

    def handle_data(self, data):
        if self.cur_tag:
            self.cur_text.append(data)
        if self.in_lead:
            self.lead_parts.append(data)

    def handle_endtag(self, tag):
        if tag == "table" and self.in_sources_table:
            self.in_sources_table = False
            self.in_thead = False
        elif tag == "thead" and self.in_sources_table:
            self.in_thead = False
        elif self.cur_tag and tag == self.cur_tag:
            txt = " ".join("".join(self.cur_text).split())
            if self.cur_tag == "th":
                self.headers.append(txt)
            elif self.cur_row is not None:
                self.cur_row.append(txt)
                if len(self.cur_row) == 1:
                    self.cur_hrefs.append(self.cur_links[0] if self.cur_links else "")
            self.cur_tag = None
        elif tag == "tr" and self.in_tr:
            self.rows.append(self.cur_row)
            self.row_hrefs.append(self.cur_hrefs[0] if self.cur_hrefs else "")
            self.in_tr = False
        if tag == "p" and self.in_lead:
            self.in_lead = False


failures = []


def check(name, cond, detail=""):
    print(f"{'PASS' if cond else 'FAIL'} {name} {detail}")
    if not cond:
        failures.append(name)


st, body = get("/trainers")
check("trainers_status_200", st == 200, f"status={st}")
p = IndexParser()
p.feed(body)
lead = " ".join("".join(p.lead_parts).split())

_, api_body = get("/api/v1/trainers?page=1&page_size=60")
api = json.loads(api_body)
groups = api["groups"]

check("headers_exact", p.headers == ["Trainer", "Class", "Sets", "EG services", "Last seen", "Tier"], f"headers={p.headers}")
aligned = bool(p.rows) and all(len(r) == len(p.headers) for r in p.rows)
check("header_cell_alignment", aligned, f"headers={len(p.headers)} rows={len(p.rows)} cell_counts={sorted({len(r) for r in p.rows})}")

no_world_eglink_cell = all("world:eglink" not in c for r in p.rows for c in r)
check("no_world_eglink_cell", no_world_eglink_cell)

tiers = [r[-1] for r in p.rows] if aligned else []
check("tiers_valid", bool(tiers) and all(t in ("EG", "cjber", "EG+cjber") for t in tiers), f"tier_values={sorted(set(tiers))}")

page_rows = api["rows"]
order_ok = len(tiers) == len(page_rows) and all(
    href == f"/trainers/{ar['npc_id']}" and tier == (
        "EG+cjber" if (ar["eg_recorded"] and ("annot:cjber" in ar["layers"] or ar.get("cjber_class") or ar.get("cjber_set_ids")))
        else "EG" if ar["eg_recorded"]
        else "cjber"
    )
    for href, tier, ar in zip((p.row_hrefs[i] for i in range(len(tiers))), tiers, page_rows)
)
check("api_npc_id_order_and_tier_parity", order_ok)

eg = groups["recorded"]
ct = groups["class_trainers"]
sets_n = groups["trainer_sets"]["sets"]
sets_npcs = groups["trainer_sets"]["npcs"]
union_n = groups["union"]
overlap_n = groups["overlap"]
counts_ok = all(str(n) in lead for n in (eg, ct, sets_npcs, sets_n, union_n, overlap_n))
check("lead_group_counts", counts_ok, f"lead={lead!r}")
check(
    "lead_caveats",
    "class-level, not per-NPC" in lead and "server-derived, low confidence" in lead,
)
check(
    "forbidden_strings_absent",
    "423 trainers recorded by players through EG Link" not in body and "not part of this thin index" not in body,
)

check("trainer_links_bracketed", f"/trainers/{page_rows[0]['npc_id']}" in body and f"[{page_rows[0]['name']}]" in body)

vst, vbody = get("/vendors")
vp = IndexParser()
vp.feed(vbody)
v_aligned = bool(vp.rows) and all(len(r) == len(vp.headers) for r in vp.rows)
check("vendors_200_and_unchanged_aligned", vst == 200 and vp.headers == ["Vendor", "Stock entries", "Distinct items", "Visits / players", "Last seen", "world:eglink"] and v_aligned, f"status={vst} headers={vp.headers}")

reading = measure_html(body)["reading"]
check("density_reading_le_800", reading <= 800, f"reading_words={reading}")

if failures:
    print("RESULT FAIL", failures)
    sys.exit(1)
print(f"RESULT PASS reading_words={reading}")
PY
