#!/usr/bin/env bash
# verify_quest_rewards_npc_quests.sh — Verify W7-A Quest Rewards panel on
# /quests/{id} and NPC Quests given / turn-ins section on /npcs/{id}, plus exact
# HTML<->API fields.quest_rewards / fields.npc_quests parity, link HTTP 200
# checks (zero 404 links), and kind scoping.
#
# Usage: scripts/verify_quest_rewards_npc_quests.sh [BASE]
#        BASE defaults to positional arg 1, $BASE env, or http://127.0.0.1:8124.
# Prints one PASS|FAIL <criterion> <measured> <threshold> line per criterion and
# exits 0 only when every criterion passes. GET-only; never starts a server.
set -uo pipefail

BASE="${1:-${BASE:-http://127.0.0.1:8124}}"
BASE="${BASE%/}"

python3 - "$BASE" <<'PY'
import json
import sys
import urllib.request
from html.parser import HTMLParser

base = sys.argv[1]
failures = 0


def report(ok, name, measured, threshold):
    global failures
    tag = "PASS" if ok else "FAIL"
    if not ok:
        failures += 1
    m = str(measured).replace("\n", " ").replace(" ", "_")
    t = str(threshold).replace("\n", " ").replace(" ", "_")
    print(f"{tag} {name} {m} {t}")


class Node:
    def __init__(self, tag, attrs, parent):
        self.tag = tag
        self.attrs = dict(attrs)
        self.parent = parent
        self.children = []

    def text(self):
        out = []
        for c in self.children:
            if isinstance(c, str):
                out.append(c)
            else:
                out.append(c.text())
        return "".join(out).strip()

    def walk(self):
        yield self
        for c in self.children:
            if isinstance(c, Node):
                yield from c.walk()

    def find_all(self, pred):
        return [n for n in self.walk() if pred(n)]


class DOMParser(HTMLParser):
    VOID = {"area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "param", "source", "track", "wbr"}

    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.root = Node("document", {}, None)
        self.stack = [self.root]

    def handle_starttag(self, tag, attrs):
        n = Node(tag, attrs, self.stack[-1])
        self.stack[-1].children.append(n)
        if tag not in self.VOID:
            self.stack.append(n)

    def handle_startendtag(self, tag, attrs):
        n = Node(tag, attrs, self.stack[-1])
        self.stack[-1].children.append(n)

    def handle_endtag(self, tag):
        for i in range(len(self.stack) - 1, 0, -1):
            if self.stack[i].tag == tag:
                del self.stack[i:]
                break

    def handle_data(self, data):
        self.stack[-1].children.append(data)


def fetch(path):
    try:
        req = urllib.request.Request(base + path, method="GET")
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.status, r.read().decode("utf-8", "replace")
    except Exception as e:
        return 0, str(e)


def fetch_json(path):
    code, body = fetch(path)
    if code != 200:
        return None
    return json.loads(body)


def html_section(html_text, section_name):
    p = DOMParser()
    p.feed(html_text)
    secs = p.root.find_all(lambda n: n.attrs.get("data-section") == section_name)
    if len(secs) != 1:
        return None
    return secs[0]


# SQL-measured quest IDs on oracle_v2_2b1030a5 (public.v_field_provenance):
# quest 223 item_rewards = [{id:1547,kind:choice},{id:2902,kind:choice},{id:5244,kind:item}] (both kinds!).
# quest 10 money = 6600 (world:eglink) and reputation_rewards on world:questie.
QUEST_PROBES = [223, 10]
item_links = []
faction_links = []

for qid in QUEST_PROBES:
    code, body = fetch(f"/quests/{qid}")
    sec = html_section(body, "quest-rewards") if code == 200 else None
    report(sec is not None, f"quest_{qid}_rewards_section_present", "present" if sec is not None else f"http_{code}", "1")

    api = fetch_json(f"/api/v1/quests/{qid}")
    qr = (api or {}).get("fields", {}).get("quest_rewards")
    report(isinstance(qr, dict), f"quest_{qid}_api_quest_rewards_present", type(qr).__name__, "dict")
    if sec is None or qr is None:
        continue

    rec_lis = sec.find_all(lambda n: n.tag == "li" and n.attrs.get("data-reward-item") == "received")
    rec_labels = [x["label"] for x in qr.get("received", [])]
    report([li.text() for li in rec_lis] == rec_labels,
           f"quest_{qid}_received_labels_parity", len(rec_lis), len(rec_labels))

    ch_lis = sec.find_all(lambda n: n.tag == "li" and n.attrs.get("data-reward-item") == "choice")
    ch_labels = [x["label"] for x in qr.get("choices", [])]
    report([li.text() for li in ch_lis] == ch_labels,
           f"quest_{qid}_choice_labels_parity", len(ch_lis), len(ch_labels))

    money_els = sec.find_all(lambda n: n.attrs.get("data-reward-money") is not None)
    mt = qr.get("money_text", "")
    if money_els:
        m_ok = len(money_els) == 1 and money_els[0].text() == mt and mt != ""
    else:
        m_ok = (mt == "")
    report(m_ok, f"quest_{qid}_money_text_parity", money_els[0].text() if money_els else "absent", mt or "absent")

    rep_lis = sec.find_all(lambda n: n.tag == "li" and n.attrs.get("data-reputation-reward") is not None)
    rep_labels = [r["label"] for r in qr.get("reputation", [])]
    report([li.text() for li in rep_lis] == rep_labels,
           f"quest_{qid}_reputation_labels_parity", len(rep_lis), len(rep_labels))

    for arr_key in ("received", "choices", "reputation", "layers"):
        v = qr.get(arr_key)
        report(isinstance(v, list), f"quest_{qid}_array_nonnull_{arr_key}", type(v).__name__, "list")

    # Pre-existing item_rewards field preserved and still a list (quest 223 carries item_rewards).
    fields = (api or {}).get("fields", {})
    if qid == 223:
        report(isinstance(fields.get("item_rewards"), list),
               f"quest_{qid}_preexisting_item_rewards_preserved", type(fields.get("item_rewards")).__name__, "list")

    if qid == 223:
        both = len(rec_lis) >= 1 and len(ch_lis) >= 1
        report(both, "quest_223_has_both_received_and_choice", f"{len(rec_lis)}_{len(ch_lis)}", ">=1_each")

    for n in sec.walk():
        if n.tag == "a":
            href = n.attrs.get("href", "")
            if href.startswith("/items/") and href[7:].isdigit():
                item_links.append(href)
            elif href.startswith("/factions/") and href[10:].isdigit():
                faction_links.append(href)

# Negative money quest 8906 (-200000 copper on world:eglink): turn-in cost, never Money reward.
ncode, nbody = fetch("/quests/8906")
nsec = html_section(nbody, "quest-rewards") if ncode == 200 else None
napi = fetch_json("/api/v1/quests/8906")
nqr = (napi or {}).get("fields", {}).get("quest_rewards")
if nsec is not None and nqr is not None:
    mels = nsec.find_all(lambda n: n.attrs.get("data-reward-money") is not None)
    expected_cost = "Turn-in cost: 20 gold (200,000 copper)"
    n_ok = (
        nqr.get("money_copper") == -200000
        and nqr.get("money_text") == expected_cost
        and len(mels) == 1
        and mels[0].text() == expected_cost
        and mels[0].attrs.get("data-money-kind") == "cost"
        and "Money reward" not in mels[0].text()
    )
    report(n_ok, "quest_8906_negative_money_turnin_cost", mels[0].text() if mels else "none", expected_cost)
else:
    report(False, "quest_8906_negative_money_turnin_cost", "missing_section_or_json", "present")

# Item and faction link HTTP 200 checks (sample up to 15 unique items / 10 unique factions).
uniq_items = list(dict.fromkeys(item_links))[:15]
item_bad = []
for href in uniq_items:
    code, _ = fetch(href)
    if code != 200:
        item_bad.append(f"{href}:{code}")
report(len(item_bad) == 0 and len(uniq_items) > 0, "quest_reward_item_links_http_200", len(item_bad) if item_bad else len(uniq_items), "0_bad_and_gt0_sampled")

uniq_facs = list(dict.fromkeys(faction_links))[:10]
fac_bad = []
for href in uniq_facs:
    code, _ = fetch(href)
    if code != 200:
        fac_bad.append(f"{href}:{code}")
report(len(fac_bad) == 0 and len(uniq_facs) > 0, "quest_reward_faction_links_http_200", len(fac_bad) if fac_bad else len(uniq_facs), "0_bad_and_gt0_sampled")

# NPC quests given / turn-ins on /npcs/663 and /npcs/289.
npc_sample_links = []
for nid in (663, 289):
    code, body = fetch(f"/npcs/{nid}")
    sec = html_section(body, "npc-quests") if code == 200 else None
    report(sec is not None, f"npc_{nid}_quests_section_present", "present" if sec is not None else f"http_{code}", "1")
    api = fetch_json(f"/api/v1/npcs/{nid}")
    nq = (api or {}).get("fields", {}).get("npc_quests")
    report(isinstance(nq, dict), f"npc_{nid}_api_npc_quests_present", type(nq).__name__, "dict")
    if sec is None or nq is None:
        continue
    for grp, jkey, tkey in (("given", "given", "given_total"), ("finished", "finished", "finished_total")):
        uls = sec.find_all(lambda n: n.attrs.get("data-npc-quests-list") == grp)
        links = uls[0].find_all(lambda n: n.tag == "a" and n.attrs.get("href", "").startswith("/quests/")) if uls else []
        got_ids = [int(a.attrs["href"].split("/")[-1]) for a in links]
        exp_items = nq.get(jkey, [])
        exp_ids = [o["id"] for o in exp_items]
        text_ok = all(a.text() == "[" + o["title"] + "]" for a, o in zip(links, exp_items)) and len(links) == len(exp_items)
        report(got_ids == exp_ids and text_ok, f"npc_{nid}_{grp}_html_api_ids_and_titles_parity", f"{len(got_ids)}/{len(exp_ids)}", "equal_ordered")
        if grp == "given":
            report(nq.get(tkey, -1) >= len(exp_ids), f"npc_{nid}_given_total_gte_shown", nq.get(tkey), f">={len(exp_ids)}")
        else:
            report(nq.get(tkey, -1) >= len(exp_ids), f"npc_{nid}_finished_total_gte_shown", nq.get(tkey), f">={len(exp_ids)}")
        npc_sample_links.extend(a.attrs["href"] for a in links)
        if grp == "given" and nid == 663:
            allowed = {173, 221, 222, 223}
            report(len(got_ids) > 0 and all(i in allowed for i in got_ids) and nq.get(tkey) == 4,
                   "npc_663_given_matches_sql_truth", got_ids, sorted(allowed))

    all_sec_links = [n.attrs["href"] for n in sec.walk() if n.tag == "a" and n.attrs.get("href", "").startswith("/quests/")]
    npc_sample_links.extend(all_sec_links)

uniq_q_links = list(dict.fromkeys(npc_sample_links))[:10]
q_bad = []
for href in uniq_q_links:
    code, _ = fetch(href)
    if code != 200:
        q_bad.append(f"{href}:{code}")
report(len(q_bad) == 0 and len(uniq_q_links) > 0, "npc_quest_links_http_200", len(q_bad) if q_bad else len(uniq_q_links), "0_bad_and_gt0_sampled")

# Kind scoping: items never get quest_rewards or npc_quests; npc never quest_rewards; quest never npc_quests.
item_api = fetch_json("/api/v1/items/2589")
ifields = (item_api or {}).get("fields", {})
report("quest_rewards" not in ifields and "npc_quests" not in ifields,
       "item_api_scoped_no_quest_fields", sorted(k for k in ifields if k in ("quest_rewards", "npc_quests")), "empty")

npc_api_fields = (fetch_json("/api/v1/npcs/663") or {}).get("fields", {})
report("quest_rewards" not in npc_api_fields, "npc_api_scoped_no_quest_rewards", "quest_rewards" in npc_api_fields, False)

q5_api_fields = (fetch_json("/api/v1/quests/5") or {}).get("fields", {})
report("npc_quests" not in q5_api_fields, "quest_api_scoped_no_npc_quests", "npc_quests" in q5_api_fields, False)

print(f"SUMMARY pass={0 if failures else 'all'} fail={failures}")
sys.exit(1 if failures else 0)
PY
