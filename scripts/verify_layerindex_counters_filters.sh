#!/usr/bin/env bash
# verify_layerindex_counters_filters.sh — S5 /vendors and /trainers counter and
# house bfilters verification against a running HTTP server.
# Usage: BASE=http://127.0.0.1:<port> scripts/verify_layerindex_counters_filters.sh
#    or  scripts/verify_layerindex_counters_filters.sh http://127.0.0.1:<port>
set -euo pipefail

BASE="${BASE:-${1:-http://127.0.0.1:8123}}"
export BASE

python3 - <<'PY'
import os
import re
import sys
import urllib.parse
import urllib.request
from html.parser import HTMLParser

BASE = os.environ["BASE"].rstrip("/")
failures = []


class PageParser(HTMLParser):
    def __init__(self):
        super().__init__()
        self.forms = []
        self._cur_form = None
        self.in_tbody = False
        self._tbody_depth = 0
        self.in_tr = False
        self.in_td = False
        self.cur_cells = []
        self.cur_td = []
        self.rows = []
        self.rmeta_parts = []
        self._in_rmeta = False
        self.links = []
        self.clears = []
        self.next_hrefs = []

    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        cls = a.get("class", "").split()
        if tag == "form" and "bfilters" in cls:
            self._cur_form = {"attrs": a, "inputs": [], "selects": []}
            self.forms.append(self._cur_form)
        if self._cur_form is not None:
            if tag == "input":
                self._cur_form["inputs"].append(a)
            elif tag == "select":
                self._cur_form["selects"].append(a)
        if tag == "tbody":
            self.in_tbody = True
        elif tag == "tr" and self.in_tbody:
            self.in_tr = True
            self.cur_cells = []
        elif tag == "td" and self.in_tr:
            self.in_td = True
            self.cur_td = []
        if tag == "p" and "rmeta" in cls:
            self._in_rmeta = True
        if tag == "a":
            href = a.get("href", "")
            self.links.append((a.get("class", ""), href, a.get("rel", "")))
            if "bf-clear" in cls:
                self.clears.append(href)
            if a.get("rel") == "next":
                self.next_hrefs.append(href)

    def handle_data(self, data):
        if self.in_td:
            self.cur_td.append(data)
        if self._in_rmeta:
            self.rmeta_parts.append(data)

    def handle_endtag(self, tag):
        if tag == "form" and self._cur_form is not None:
            self._cur_form = None
        elif tag == "td" and self.in_td:
            self.cur_cells.append(" ".join("".join(self.cur_td).split()))
            self.in_td = False
        elif tag == "tr" and self.in_tr:
            self.rows.append(self.cur_cells)
            self.in_tr = False
        elif tag == "tbody":
            self.in_tbody = False
        elif tag == "p" and self._in_rmeta:
            self._in_rmeta = False


def fetch(path, hx=False):
    headers = {"User-Agent": "verify-layerindex-s5/1.0"}
    if hx:
        headers["HX-Request"] = "true"
    req = urllib.request.Request(BASE + path, headers=headers)
    with urllib.request.urlopen(req, timeout=30) as resp:
        return resp.status, resp.read().decode("utf-8")


def report(ok, criterion, measured, threshold):
    status = "PASS" if ok else "FAIL"
    print(f"{status} {criterion} {measured} {threshold}")
    if not ok:
        failures.append(criterion)


def parse_counter(html):
    p = PageParser()
    p.feed(html)
    text = " ".join("".join(p.rmeta_parts).split())
    m = re.search(r"Showing\s+([\d,]+)\s*[–-]\s*([\d,]+)\s+of\s+([\d,]+)", text)
    if not m:
        return p, None
    start, end, total = (int(x.replace(",", "")) for x in m.groups())
    return p, (start, end, total)


for route in ("/vendors", "/trainers"):
    tag = route.strip("/")
    st, html = fetch(route)
    p, cnt = parse_counter(html)
    report(st == 200, f"{tag}_status_200", f"status={st}", "status=200")

    form_ok = False
    form_measured = "missing"
    if p.forms:
        f = p.forms[0]
        fa = f["attrs"]
        method_ok = fa.get("method", "").lower() == "get"
        action_ok = fa.get("action") == route
        hx_ok = fa.get("hx-target") == "#browse-results" and fa.get("hx-get") == route
        no_page_hidden = not any(i.get("name") == "page" for i in f["inputs"])
        q_inputs = [i for i in f["inputs"] if i.get("name") == "q" and i.get("type") == "search"]
        form_ok = method_ok and action_ok and hx_ok and no_page_hidden and len(q_inputs) == 1
        form_measured = f"action={fa.get('action')} method={fa.get('method')} hx-target={fa.get('hx-target')} q_inputs={len(q_inputs)}"
    report(form_ok, f"{tag}_bfilters_form", form_measured, f"action={route} method=get hx-target=#browse-results q_inputs=1")

    if cnt is None:
        report(False, f"{tag}_counter_matches_rows", "counter=unparsed rows=%d" % len(p.rows), "end-start+1==renderedRows")
    else:
        start, end, total = cnt
        rendered = len(p.rows)
        ok = rendered > 0 and (end - start + 1) == rendered and start == 1 and end <= total
        report(ok, f"{tag}_counter_matches_rows", f"counter={start}-{end}_of_{total} rows={rendered}", "end-start+1==renderedRows")

    # q from a page-1 row name: use a distinctive word from the first row name so
    # ILIKE cannot be tripped up by punctuation or multi-name collisions.
    q = ""
    if p.rows and p.rows[0]:
        tokens = re.findall(r"[A-Za-z]{3,}", p.rows[0][0])
        if tokens:
            q = tokens[0]
        else:
            q = p.rows[0][0].strip()
    if not q:
        report(False, f"{tag}_q_sample", "q=empty", "nonempty q from page 1")
        continue
    qs = urllib.parse.urlencode({"q": q})
    qst, qhtml = fetch(f"{route}?{qs}")
    qp, qcnt = parse_counter(qhtml)
    qrows = qp.rows
    nonmatching = [r[0] for r in qrows if not r or q.lower() not in r[0].lower()]
    # Counter total equals filtered total: rendered rows on page 1 is min(page_size, total),
    # and every rendered name matches q case-insensitively. Walk remaining pages if small
    # enough (or check total consistency against rendered count when 1 page).
    total_matches_rows = False
    total_measured = "unparsed"
    if qcnt is not None and qcnt[0] == 1:
        fstart, fend, ftotal = qcnt
        if ftotal == len(qrows) and fend - fstart + 1 == len(qrows):
            total_matches_rows = True
            total_measured = f"total={ftotal} rows={len(qrows)} pages=1"
        else:
            # Sum rendered rows across all filtered pages (bounded walk).
            acc = len(qrows)
            pages = 1
            while acc < ftotal and pages < 200:
                pages += 1
                pst, phtml = fetch(f"{route}?{qs}&page={pages}")
                if pst != 200:
                    break
                _, pc = parse_counter(phtml)
                if pc is None:
                    break
                acc += pc[1] - pc[0] + 1
            total_matches_rows = (acc == ftotal)
            total_measured = f"total={ftotal} summed_rows={acc} pages={pages}"

    report(qst == 200 and len(qrows) > 0 and not nonmatching and total_matches_rows,
           f"{tag}_q_filter_consistent",
           f"q={q!r} status={qst} rows={len(qrows)} nonmatching={len(nonmatching)} {total_measured}",
           "status=200 all_rows_match_q total==filtered_total")
    report(len(qp.clears) > 0 and qp.clears[0] == route,
           f"{tag}_clear_filters_when_q",
           f"clear_hrefs={qp.clears}", f"clear href={route}")

    # HX fragment check for the form target.
    hst, hhtml = fetch(f"{route}?{qs}", hx=True)
    hx_ok = hst == 200 and 'id="browse-results"' in hhtml and "<html" not in hhtml
    report(hx_ok, f"{tag}_hx_fragment", f"status={hst} has_browse_results={'id=\"browse-results\"' in hhtml}", "fragment #browse-results without <html>")

if failures:
    print(f"RESULT FAIL failed={len(failures)}")
    sys.exit(1)
print("RESULT PASS")
PY
