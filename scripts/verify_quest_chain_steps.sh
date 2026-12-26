#!/usr/bin/env bash
# verify_quest_chain_steps.sh — Verify Quest steps and Quest chain HTML sections
# on /quests/{id} and matching additive fields.steps / fields.chain on
# /api/v1/quests/{id} (page<->API exact parity, zero 404 chain links, honest
# empty-chain state) against a running Notthott Go server. Pure HTTP only.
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

def fetch_json(path):
    st, txt = fetch(path)
    if st != 200:
        return st, None
    try:
        return st, json.loads(txt)
    except Exception:
        return st, None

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

def chain_links_in(group_node):
    out = []
    for a in find_all(group_node, lambda n: n.tag == "a"):
        href = a.attrs.get("href", "")
        m = re.fullmatch(r"/quests/(\d+)", href)
        if m:
            out.append((int(m.group(1)), href, " ".join(a.text().split())))
    return out

# --- 1. /quests/5 Quest steps structure and chain link presence + HTTP 200 ---
st5, h5 = fetch("/quests/5")
root5 = parse_html(h5) if st5 == 200 else None
steps5 = section(root5, "quest-steps") if root5 else None
step_lis = []
if steps5 is not None:
    ols = find_all(steps5, lambda n: n.tag == "ol")
    if ols:
        step_lis = [c for c in ols[0].children if c.tag == "li"]
step_heads = [" ".join(li.text().split())[:40] for li in step_lis]
steps_ok = (
    steps5 is not None and len(step_lis) == 3
    and "Pick up" in step_lis[0].text()
    and "Objectives" in step_lis[1].text()
    and "Turn in" in step_lis[2].text()
)
report(steps_ok, "quest5_steps_three_li_steps", len(step_lis), 3)

chain5 = section(root5, "quest-chain") if root5 else None
links5 = chain_links_in(chain5) if chain5 is not None else []
l93 = [l for l in links5 if l[0] == 93]
bracket_ok = bool(l93) and all(l[2].startswith("[") and l[2].endswith("]") and len(l[2]) > 2 for l in l93)
report(chain5 is not None and bracket_ok, "quest5_chain_next_93_bracket_link", bool(l93 and bracket_ok), True)

# Batch unique /quests/<id> hrefs in quest-chain section return HTTP 200 (up to 20).
uniq5 = list(dict.fromkeys(l[1] for l in links5))[:20]
ok5 = sum(1 for href in uniq5 if fetch(href)[0] == 200)
report(len(uniq5) > 0 and ok5 == len(uniq5), "quest5_chain_hrefs_http_200", f"{ok5}/{len(uniq5)}", "all")

# --- 2. Page<->API exact parity on 5, 65, rich-chain 7, and item-objective 46 ---
# Quest 7 SQL-verified on oracle_v2_2b1030a5: next_in_chain -> 15, pre_quest_single -> 783,
# prereq -> 783, typed_objectives kill target 6 count 10 (world:polestar).
# Quest 46 SQL-verified item objective: kind=item count=8 target=780 (Torn Murloc Fin).
QUESTS = [5, 65, 7, 46]
for qid in QUESTS:
    st_h, h = fetch(f"/quests/{qid}")
    st_a, j = fetch_json(f"/api/v1/quests/{qid}")
    if st_h != 200 or st_a != 200 or j is None:
        report(False, f"quest{qid}_fetch_html_and_api", f"{st_h}/{st_a}", "200/200")
        continue
    root = parse_html(h)
    fields = j.get("fields") or {}
    chain = fields.get("chain")
    steps = fields.get("steps")
    report(isinstance(chain, dict) and isinstance(steps, dict), f"quest{qid}_api_has_steps_and_chain", isinstance(chain, dict) and isinstance(steps, dict), True)
    if not isinstance(chain, dict) or not isinstance(steps, dict):
        continue

    csec = section(root, "quest-chain")
    groups_ok = csec is not None
    group_detail = {}
    all_ids = []
    for gkey in ("previous", "next", "breadcrumbs", "group"):
        gdivs = find_all(csec, lambda n, k=gkey: n.tag == "div" and n.attrs.get("data-chain-group") == k) if csec else []
        gnode = gdivs[0] if gdivs else None
        html_ids = [x[0] for x in chain_links_in(gnode)] if gnode is not None else []
        api_entries = chain.get(gkey) or []
        api_ids = [int(e["id"]) for e in api_entries]
        all_ids.extend(api_ids)
        total = chain.get(gkey + "_total")
        cap_ok = isinstance(total, int) and total >= len(api_ids)
        if cap_ok and gnode is not None and total > len(api_ids):
            cap_ok = f"Showing {len(api_ids)} of {total}" in gnode.text()
        match = (html_ids == api_ids) and cap_ok and (gnode is not None or len(api_ids) == 0)
        group_detail[gkey] = {"html": html_ids, "api": api_ids, "total": total, "ok": match}
        groups_ok = groups_ok and match
    report(groups_ok, f"quest{qid}_chain_groups_exact_api_order", group_detail, "exact_match_and_totals")

    uniq = list(dict.fromkeys(all_ids))[:20]
    ok_cnt = sum(1 for cid in uniq if fetch(f"/quests/{cid}")[0] == 200)
    report(len(uniq) > 0 and ok_cnt == len(uniq), f"quest{qid}_chain_api_ids_http_200", f"{ok_cnt}/{len(uniq)}", "all")

    ssec = section(root, "quest-steps")
    obj_lis = find_all(ssec, lambda n: n.tag == "li" and "data-objective-item" in n.attrs) if ssec is not None else []
    html_labels = [li.attrs.get("data-label", "") for li in obj_lis]
    html_visible = [" ".join(li.text().split()) for li in obj_lis]
    api_labels = [o.get("label") for o in (steps.get("objectives") or [])]
    labels_ok = html_labels == api_labels and html_visible == api_labels
    report(labels_ok, f"quest{qid}_objective_labels_equal_api", html_labels, api_labels)

    fg = fields.get("givers") or []
    ff = fields.get("finishers") or []
    fg_ids = [int(g["id"]) for g in fg if isinstance(g, dict) and "id" in g] if isinstance(fg, list) else []
    ff_ids = [int(g["id"]) for g in ff if isinstance(g, dict) and "id" in g] if isinstance(ff, list) else []
    sg_ids = [int(g["id"]) for g in (steps.get("givers") or [])]
    sf_ids = [int(g["id"]) for g in (steps.get("finishers") or [])]
    report(sg_ids == fg_ids and sf_ids == ff_ids, f"quest{qid}_steps_givers_finishers_match_fields", {"givers": sg_ids, "finishers": sf_ids}, {"givers": fg_ids, "finishers": ff_ids})

# Item-objective non-vacuous check on quest 46 (has item typed_objective).
_, j46 = fetch_json("/api/v1/quests/46")
o46 = ((j46 or {}).get("fields", {}).get("steps", {}).get("objectives")) or []
report(len(o46) > 0 and any(o.get("kind") == "item" for o in o46), "quest46_item_objective_nonvacuous", len(o46), ">0")

# --- 3. Negative control: quest with empty chain lists renders honest note and 0 links ---
neg_id = None
for cand in (1, 9, 16, 20, 22):
    st_c, jc = fetch_json(f"/api/v1/quests/{cand}")
    if st_c == 200 and jc:
        c = jc.get("fields", {}).get("chain") or {}
        if c and all(len(c.get(k) or []) == 0 for k in ("previous", "next", "breadcrumbs", "group")):
            neg_id = cand
            break
if neg_id is not None:
    st_n, hn = fetch(f"/quests/{neg_id}")
    nsec = section(parse_html(hn), "quest-chain") if st_n == 200 else None
    nlinks = find_all(nsec, lambda n: n.tag == "a" and n.attrs.get("href", "").startswith("/quests/")) if nsec is not None else []
    neg_ok = nsec is not None and "No chain" in nsec.text() and len(nlinks) == 0
    report(neg_ok, f"quest{neg_id}_empty_chain_honest_no_links", {"no_chain_text": bool(nsec and "No chain" in nsec.text()), "links": len(nlinks)}, {"no_chain_text": True, "links": 0})
else:
    report(False, "empty_chain_candidate_found", 0, 1)

# --- #302 regression: SQL null count/target and unidentified/event never fabricate 0/#0 ---
SUPPORTED_OBJ_KINDS = {"item", "kill", "talk", "object", "npc"}
ISSUE_302 = [1099, 1249, 1144, 1086, 1265, 1036]
PARITY_302 = ISSUE_302 + [5, 65, 7, 46, 2859]
j302 = {}

for qid in ISSUE_302:
    st_h, h = fetch(f"/quests/{qid}")
    st_a, j = fetch_json(f"/api/v1/quests/{qid}")
    j302[qid] = j
    ok_fetch = st_h == 200 and st_a == 200 and j is not None
    report(ok_fetch, f"issue302_q{qid}_fetch_html_api", f"{st_h}/{st_a}", "200/200")
    if not ok_fetch:
        continue
    fields = j.get("fields") or {}
    objs = ((fields.get("steps") or {}).get("objectives")) or []
    raw_typed = fields.get("typed_objectives") or []
    null_counts = [e.get("count") for e in raw_typed if isinstance(e, dict)]
    bad_count = any(o.get("target") in (None, 0) or "count" not in o for o in objs)
    # Never fabricate count 0 when SQL count was null (null counts either stay null or are unquantified non-null ints).
    for o in objs:
        if o.get("count") == 0 and any(e.get("count") is None for e in raw_typed if isinstance(e, dict) and e.get("target") == o.get("target")):
            bad_count = True
    bad_label = any(
        ("0 ×" in (o.get("label") or ""))
        or ("target #0" in (o.get("label") or ""))
        or re.search(r"-\d+\s*×", o.get("label") or "") is not None
        or o.get("kind") not in SUPPORTED_OBJ_KINDS
        for o in objs
    )
    root = parse_html(h)
    ssec = section(root, "quest-steps")
    obj_lis = find_all(ssec, lambda n: n.tag == "li" and "data-objective-item" in n.attrs) if ssec is not None else []
    html_labels = [li.attrs.get("data-label", "") for li in obj_lis]
    api_labels = [o.get("label") for o in objs]
    clean_ok = not bad_count and not bad_label and html_labels == api_labels and len(obj_lis) == len(objs)
    report(clean_ok, f"issue302_q{qid}_clean_labels_and_html_parity", {"api_labels": api_labels, "html_labels": html_labels}, "exact_match_no_fabrication")

j1099 = j302.get(1099) or {}
f1099 = j1099.get("fields") or {}
raw1099 = f1099.get("typed_objectives") or []
o1099_5769 = [o for o in (((f1099.get("steps") or {}).get("objectives")) or []) if o.get("target") == 5769]
spot1099_ok = (
    isinstance(raw1099, list) and len(raw1099) > 0 and isinstance(raw1099[0], dict) and raw1099[0].get("count") is None
    and len(o1099_5769) == 1 and o1099_5769[0].get("count") is None
    and o1099_5769[0].get("label") == "Collect [Goblin Race Ticket]" and "0 ×" not in o1099_5769[0].get("label", "")
)
report(spot1099_ok, "issue302_q1099_spot_check", o1099_5769, [{"count": None, "target": 5769, "label": "Collect [Goblin Race Ticket]"}])

o1144 = (((j302.get(1144) or {}).get("fields") or {}).get("steps") or {}).get("objectives") or []
ok1144 = all(o.get("kind") != "event" and "#0" not in (o.get("label") or "") for o in o1144)
report(ok1144, "issue302_q1144_no_event_or_0_target", o1144, "no event and no #0")

o1036 = (((j302.get(1036) or {}).get("fields") or {}).get("steps") or {}).get("objectives") or []
ok1036 = all(o.get("kind") != "unidentified" and "-6001" not in (o.get("label") or "") for o in o1036)
report(ok1036, "issue302_q1036_no_unidentified_or_neg6001", o1036, "no unidentified and no -6001")

for qid in PARITY_302:
    j = j302.get(qid)
    if j is None:
        _, j = fetch_json(f"/api/v1/quests/{qid}")
    fields = (j or {}).get("fields") or {}
    raw_typed = [e for e in (fields.get("typed_objectives") or []) if isinstance(e, dict)] if isinstance(fields.get("typed_objectives"), list) else []
    objs = ((fields.get("steps") or {}).get("objectives")) or []
    missing = [o for o in objs if not any(e.get("kind") == o.get("kind") and e.get("target") == o.get("target") and e.get("count") == o.get("count") for e in raw_typed)]
    report(len(missing) == 0, f"issue302_q{qid}_sql_json_null_parity", missing, [])

sys.exit(1 if failures else 0)
PY
