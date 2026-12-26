#!/usr/bin/env bash
# verify_corrections_public_log.sh — Public read-only corrections log contract:
#   C1 /corrections renders existing form + public log section + bfilters + privacy text,
#      HTML row count == JSON returned, caption count matches, non-vacuous (count >= 1
#      unless EXPECT_EMPTY=1, which requires the honest empty note).
#   C2 /corrections?format=json envelope (integer count, returned == len(proposals)),
#      no submitter/reviewer keys, data-status DOM-order parity, up to 5 url links 200.
#   C3 open status label honesty (HTML 'Pending review' + JSON status_label).
#   C4 log_kind=spell filter consistency and page=999 non-inverted caption.
#
# Usage: scripts/verify_corrections_public_log.sh [BASE]
#        BASE defaults to positional arg 1, $BASE env, or http://127.0.0.1:8124.
# GET-only. Prints one PASS|FAIL <criterion> <measured> <threshold> line per check
# and exits 0 only when every criterion passes.
set -uo pipefail

BASE="${1:-${BASE:-http://127.0.0.1:8124}}"
BASE="${BASE%/}"

python3 - "$BASE" <<'PY'
import json
import os
import re
import sys
import urllib.error
import urllib.parse
import urllib.request
from html.parser import HTMLParser

base = sys.argv[1]
expect_empty = os.environ.get("EXPECT_EMPTY", "") == "1"
failures = 0


def report(ok, name, measured, threshold):
    global failures
    if not ok:
        failures += 1
    tag = "PASS" if ok else "FAIL"
    m = str(measured).replace("\n", " ").replace(" ", "_")
    t = str(threshold).replace("\n", " ").replace(" ", "_")
    print(f"{tag} {name} {m} {t}")


def fetch(path):
    try:
        req = urllib.request.Request(base + path, method="GET")
        with urllib.request.urlopen(req, timeout=20) as r:
            return r.status, r.headers.get("Content-Type", ""), r.read().decode("utf-8", "replace")
    except urllib.error.HTTPError as e:
        return e.code, e.headers.get("Content-Type", "") if e.headers else "", e.read().decode("utf-8", "replace")
    except Exception as e:
        return 0, "", str(e)


class PageScan(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.rows = []
        self.cur = None
        self.text_all = []
        self.has_form_post = False
        self.has_log_section = False
        self.has_bfilters = False
        self.has_log_kind_select = False
        self.bfilters_depth = None
        self.depth = 0

    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        self.depth += 1
        cls = (a.get("class") or "")
        if tag == "section" and a.get("data-section") == "corrections-public-log":
            self.has_log_section = True
        if tag == "form" and "bfilters" in cls.split():
            self.has_bfilters = True
            self.bfilters_depth = self.depth
        if tag == "select" and a.get("name") == "log_kind":
            self.has_log_kind_select = True
        if tag == "textarea" and a.get("name") == "proposed":
            self.has_form_post = True
        if tag == "tr" and "data-public-proposal" in a:
            self.cur = {"status": a.get("data-status", ""), "audit_id": a.get("data-audit-id", ""), "text": "", "hrefs": []}
        if self.cur is not None and tag == "a":
            self.cur["hrefs"].append(a.get("href", ""))

    def handle_startendtag(self, tag, attrs):
        self.handle_starttag(tag, attrs)
        self.depth -= 1
        if self.bfilters_depth is not None and self.depth < self.bfilters_depth:
            self.bfilters_depth = None

    def handle_endtag(self, tag):
        if tag == "tr" and self.cur is not None:
            self.rows.append(self.cur)
            self.cur = None
        self.depth -= 1
        if self.bfilters_depth is not None and self.depth < self.bfilters_depth:
            self.bfilters_depth = None

    def handle_data(self, data):
        self.text_all.append(data)
        if self.cur is not None:
            self.cur["text"] += data


def parse_html(html):
    p = PageScan()
    p.feed(html)
    p.full_text = " ".join("".join(p.text_all).split())
    return p


def caption_total(text):
    m = re.search(r"of\s+(\d+)\s+proposals", text)
    if m:
        return int(m.group(1))
    if "0 proposals" in text:
        return 0
    return None


def inverted_caption(text):
    for m in re.finditer(r"Showing\s+(\d+)[–-](\d+)", text):
        if int(m.group(1)) > int(m.group(2)):
            return True
    return False


# ---------------------------------------------------------------- C1
st_html, _, html = fetch("/corrections")
st_json, _, jbody = fetch("/corrections?format=json")
scan = parse_html(html)
j = json.loads(jbody) if st_json == 200 and jbody.lstrip().startswith("{") else {}
rows_match_json = st_json == 200 and isinstance(j.get("returned"), int) and len(scan.rows) == j.get("returned")
cap_total = caption_total(scan.full_text)
cap_ok = cap_total == j.get("count") and not inverted_caption(scan.full_text)
if expect_empty:
    nonvac = j.get("count") == 0 and "No public correction proposals recorded yet." in scan.full_text
    nonvac_desc = "count=0_with_empty_note"
else:
    nonvac = isinstance(j.get("count"), int) and j["count"] >= 1
    nonvac_desc = "count>=1"
c1_ok = (
    st_html == 200 and scan.has_form_post and scan.has_log_section and scan.has_bfilters
    and scan.has_log_kind_select and "Submitter and reviewer names are not published" in scan.full_text
    and rows_match_json and cap_ok and nonvac
)
report(
    c1_ok,
    "C1_public_page_and_log_section",
    f"st={st_html},form={scan.has_form_post},section={scan.has_log_section},bfilters={scan.has_bfilters},rows={len(scan.rows)},returned={j.get('returned')},count={j.get('count')}",
    nonvac_desc + "_rows==returned_caption_consistent",
)

# ---------------------------------------------------------------- C2
count_int = type(j.get("count")) is int
ret_ok = count_int and type(j.get("returned")) is int and j.get("returned") == len(j.get("proposals", [])) and j.get("returned") == len(scan.rows)
no_keys = True
status_order_match = True
props = j.get("proposals", []) if isinstance(j.get("proposals"), list) else []
for i, p in enumerate(props):
    if "submitter" in p or "reviewer" in p:
        no_keys = False
    if i < len(scan.rows) and p.get("status") != scan.rows[i]["status"]:
        status_order_match = False
c2_links = []
for p in props:
    u = p.get("url") or ""
    if u and u not in c2_links:
        c2_links.append(u)
    if len(c2_links) >= 5:
        break
link_codes = []
for u in c2_links:
    st_l, _, _ = fetch(u)
    link_codes.append(st_l)
links_ok = all(c == 200 for c in link_codes) and len(link_codes) == len(c2_links)
c2_ok = st_json == 200 and count_int and ret_ok and no_keys and status_order_match and links_ok and (len(c2_links) > 0 or expect_empty)
report(
    c2_ok,
    "C2_json_envelope_privacy_status_link_checks",
    f"st={st_json},count_int={count_int},ret_ok={ret_ok},no_priv_keys={no_keys},status_order={status_order_match},sample_urls={len(c2_links)},codes={link_codes}",
    "valid_int_count_ret==len_no_keys_status_order_links200",
)

# ---------------------------------------------------------------- C3
open_rows = [r for r in scan.rows if r["status"] == "open"]
open_html_ok = all("Pending review" in r["text"] and "(unreviewed — not applied)" in r["text"] for r in open_rows)
open_json = [p for p in props if p.get("status") == "open"]
open_json_ok = all(p.get("status_label") == "Pending review" for p in open_json)
report(
    open_html_ok and open_json_ok,
    "C3_open_status_label_honesty",
    f"open_html_rows={len(open_rows)},open_html_ok={open_html_ok},open_json={len(open_json)},open_json_ok={open_json_ok}",
    "all_open_rows_Pending_review_(unreviewed_not_applied)",
)

# ---------------------------------------------------------------- C4
st_sh, _, sh_html = fetch("/corrections?log_kind=spell")
sscan = parse_html(sh_html)
st_sj, _, sj_body = fetch("/corrections?format=json&log_kind=spell")
try:
    sj = json.loads(sj_body)
except Exception:
    sj = {}
sprops = sj.get("proposals", []) if isinstance(sj, dict) and isinstance(sj.get("proposals"), list) else []
s_all_kind = all(p.get("kind") == "spell" for p in sprops)
s_links = [r["hrefs"][0] for r in sscan.rows if r["hrefs"]]
s_links_ok = len(s_links) == len(sscan.rows) and all(h.startswith("/spells/") for h in s_links)
s_consistent = isinstance(sj.get("returned"), int) and sj["returned"] == len(sprops) and len(sscan.rows) == len(sprops)

st_999, _, h999 = fetch("/corrections?page=999")
scan999 = parse_html(h999)
no_inverted = st_999 == 200 and not inverted_caption(scan999.full_text)
report(
    st_sh == 200 and s_all_kind and s_links_ok and s_consistent and no_inverted,
    "C4_spell_filter_and_out_of_range_caption",
    f"spell_rows={len(sscan.rows)},spell_json_returned={sj.get('returned')},all_kind={s_all_kind},links_ok={s_links_ok},page999_inverted={not no_inverted}",
    "spell_only_links_/spells/row==returned_page999_no_inverted",
)

sys.exit(1 if failures else 0)
PY
