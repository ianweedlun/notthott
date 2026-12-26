#!/usr/bin/env bash
# verify_chain_checklist.sh — Verify browser-local Chain checklist section on
# /quests/{id} (shared localStorage schema notthott.questcheck.v1, honest SSR
# fallback, unique numeric IDs, matching links, quest-chain link coverage).
# Pure GET-only HTTP checks against a running Notthott Go server.
#
# Usage: BASE (optional positional arg 1 or env BASE, default http://127.0.0.1:8124)
# Prints one PASS|FAIL <criterion> <measured> <threshold> line per criterion and
# exits 0 only when every criterion passes. Never starts or touches a server.
set -uo pipefail

BASE="${1:-${BASE:-http://127.0.0.1:8124}}"
BASE="${BASE%/}"

python3 - "$BASE" <<'PY'
import json
import re
import sys
import urllib.error
import urllib.request
from html.parser import HTMLParser

base = sys.argv[1]
sys.stdout.reconfigure(encoding="utf-8")
failures = 0

def report(ok, name, measured, threshold):
    global failures
    tag = "PASS" if ok else "FAIL"
    if not ok:
        failures += 1
    m = json.dumps(measured, ensure_ascii=False, separators=(",", ":")) if isinstance(measured, (list, dict)) else str(measured)
    t = json.dumps(threshold, ensure_ascii=False, separators=(",", ":")) if isinstance(threshold, (list, dict)) else str(threshold)
    m = m.replace(" ", "_")
    t = t.replace(" ", "_")
    print(f"{tag} {name} {m} {t}")

def fetch(path):
    try:
        with urllib.request.urlopen(base + path, timeout=20) as r:
            return r.status, r.read().decode("utf-8")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", errors="replace")
    except Exception as e:
        return 0, str(e)

VOID = {"area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "param", "source", "track", "wbr"}

class Node:
    def __init__(self, tag, attrs, parent):
        self.tag = tag
        self.attrs = dict(attrs or [])
        self.parent = parent
        self.children = []
        self.texts = []

    def text(self):
        return "".join(self.texts)

    def walk(self):
        yield self
        for c in self.children:
            yield from c.walk()

class Tree(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.root = Node("#root", {}, None)
        self.cur = self.root

    def handle_starttag(self, tag, attrs):
        n = Node(tag, attrs, self.cur)
        self.cur.children.append(n)
        if tag not in VOID:
            self.cur = n

    def handle_startendtag(self, tag, attrs):
        self.cur.children.append(Node(tag, attrs, self.cur))

    def handle_endtag(self, tag):
        p = self.cur
        while p is not self.root and p.tag != tag:
            p = p.parent
        if p is not self.root:
            self.cur = p.parent

    def handle_data(self, data):
        p = self.cur
        while p is not None:
            p.texts.append(data)
            p = p.parent

def parse_html(h):
    t = Tree()
    t.feed(h)
    return t.root

def find_all(root, pred):
    return [n for n in root.walk() if pred(n)]

def section(root, ds):
    found = find_all(root, lambda n: n.tag == "section" and n.attrs.get("data-section") == ds)
    return found[0] if found else None

# Rich-chain quest 7 is reused verbatim from W4-B scripts/verify_quest_chain_steps.sh
# ("Quest 7 SQL-verified on oracle_v2_2b1030a5: next_in_chain -> 15, pre_quest_single -> 783").
# Bonus isolated-quest probe verifies the honest 1-row self-only caption.
PROBES = [5, 65, 7]
pages = {}

for qid in PROBES:
    st, h = fetch(f"/quests/{qid}")
    pages[qid] = (st, h)
    report(st == 200, f"quest{qid}_http_200", st, 200)
    if st != 200:
        continue
    root = parse_html(h)
    sec = section(root, "chain-quest-checklist")
    boxes = find_all(sec, lambda n: n.tag == "input" and "data-chain-quest-check" in n.attrs) if sec is not None else []
    scripts = find_all(sec, lambda n: n.tag == "script" and "notthott.questcheck.v1" in n.text()) if sec is not None else []
    noscripts = find_all(sec, lambda n: n.tag == "noscript") if sec is not None else []
    clear_btns = find_all(sec, lambda n: n.tag == "button" and n.attrs.get("id") == "guide-clear" and n.attrs.get("type") == "button") if sec is not None else []
    struct_ok = (
        sec is not None
        and "stored on this device only" in sec.text()
        and len(clear_btns) == 1
        and len(noscripts) == 1
        and len(scripts) == 1
        and len(boxes) >= 1
        and h.find('data-section="chain-quest-checklist"') > h.find('data-section="quest-chain"')
    )
    report(struct_ok, f"quest{qid}_section_contract_markup", {
        "section": sec is not None,
        "device_copy": bool(sec is not None and "stored on this device only" in sec.text()),
        "clear_btn": len(clear_btns),
        "noscript": len(noscripts),
        "script": len(scripts),
        "boxes": len(boxes),
    }, "section+device_copy+clear_btn+noscript+script+boxes>=1")

    ids = [b.attrs.get("data-chain-quest-check", "") for b in boxes]
    unique_ok = (
        len(ids) >= 1
        and len(set(ids)) == len(ids)
        and all(re.fullmatch(r"[0-9]+", i or "") for i in ids)
    )
    report(unique_ok, f"quest{qid}_checkbox_ids_unique_digits", {"count": len(ids), "unique": len(set(ids)), "ids": ids}, "all_unique_digits")

    # Row link parity: each <tr data-chain-check-row="<id>"> holds <a href="/quests/<id>">.
    m_sec = re.search(r'<section data-section="chain-quest-checklist".*?</section>', h, re.S)
    raw_sec = m_sec.group(0) if m_sec else ""
    row_link_bad = []
    for i in ids:
        rows = find_all(sec, lambda n, x=i: n.tag == "tr" and n.attrs.get("data-chain-check-row") == x) if sec is not None else []
        links = find_all(rows[0], lambda n, x=i: n.tag == "a" and n.attrs.get("href") == f"/quests/{x}") if rows else []
        m_row = re.search(r'<tr[^>]*data-chain-check-row="' + re.escape(i) + r'".*?</tr>', raw_sec, re.S)
        raw_row = m_row.group(0) if m_row else ""
        raw_a_ok = f'<a href="/quests/{i}"' in raw_row or f"<a href='/quests/{i}'" in raw_row
        if len(rows) != 1 or len(links) != 1 or not raw_a_ok:
            row_link_bad.append(i)
    report(not row_link_bad, f"quest{qid}_row_matching_quest_links", row_link_bad, [])

    counters = find_all(sec, lambda n: "data-chain-check-count" in n.attrs) if sec is not None else []
    counter_txt = " ".join(counters[0].text().split()) if counters else ""
    want_counter = f"0 of {len(boxes)} ticked"
    report(len(counters) == 1 and counter_txt == want_counter, f"quest{qid}_ssr_counter_text", counter_txt, want_counter)

    chain_sec = section(root, "quest-chain")
    chain_ids = set()
    if chain_sec is not None:
        for a in find_all(chain_sec, lambda n: n.tag == "a"):
            m = re.fullmatch(r"/quests/(\d+)", a.attrs.get("href", ""))
            if m:
                chain_ids.add(str(int(m.group(1))))
    id_set = set(ids)
    if qid == 5:
        report("5" in id_set, "quest5_current_quest_in_checklist", sorted(id_set, key=int), "contains_5")
    # Where chain fits under the 40-row cap, every quest-chain link ID must be in the checklist.
    if len(chain_ids) < 40 or len(id_set) < 40:
        missing_chain = sorted(chain_ids - id_set, key=int)
        report(not missing_chain, f"quest{qid}_quest_chain_links_covered", missing_chain, [])

    hrefs = list(dict.fromkeys(a.attrs.get("href") for a in find_all(sec, lambda n: n.tag == "a") if re.fullmatch(r"/quests/\d+", a.attrs.get("href", ""))))[:15]
    ok_hrefs = sum(1 for href in hrefs if fetch(href)[0] == 200)
    report(len(hrefs) > 0 and ok_hrefs == len(hrefs), f"quest{qid}_checklist_hrefs_http_200", f"{ok_hrefs}/{len(hrefs)}", "all")

# Isolated quest (0 chain links) renders current quest alone with honest caption.
iso_ok = False
iso_detail = "no_candidate"
for cand in (1, 9, 16, 20, 22):
    st, h = fetch(f"/quests/{cand}")
    if st != 200:
        continue
    root = parse_html(h)
    csec = section(root, "quest-chain")
    clinks = find_all(csec, lambda n: n.tag == "a" and n.attrs.get("href", "").startswith("/quests/")) if csec is not None else []
    if clinks:
        continue
    sec = section(root, "chain-quest-checklist")
    boxes = find_all(sec, lambda n: n.tag == "input" and "data-chain-quest-check" in n.attrs) if sec is not None else []
    has_caption = bool(sec is not None and "Checklist covers this quest (no chain links in held layers)" in sec.text())
    iso_ok = sec is not None and len(boxes) == 1 and boxes[0].attrs.get("data-chain-quest-check") == str(cand) and has_caption
    iso_detail = {"quest": cand, "boxes": len(boxes), "caption": has_caption}
    break
report(iso_ok, "isolated_quest_self_only_honest_caption", iso_detail, "1_row_current_quest+caption")

sys.exit(1 if failures else 0)
PY
