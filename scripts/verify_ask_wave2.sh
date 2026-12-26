#!/usr/bin/env bash
# verify_ask_wave2.sh — Verify Ask Wave 2 friend-phrasing routing, cross-kind
# accuracy, held spell-attribute answers (and partial fallback honesty), turn-in finisher chips,
# quest money parity, area/rewards accuracy oracles, OpenAPI AskResult
# conformance, and Impeccable / house HTML conventions against a live Go head +
# PostgreSQL statement model.
#
# SAFETY: LOCAL PREVIEW ONLY. Never touches port 8123, never deploys or pushes.
# All preview DB sessions run read-only enforced BOTH via DSN
# options='-c default_transaction_read_only=on' AND PGOPTIONS.
#
# Env:
#   PORT             loopback preview port (default 18321; 8123 refused)
#   DSN              PostgreSQL DSN (default:
#                    dbname=oracle_v2_v151_84888808 user=notthott host=/var/run/postgresql;
#                    also honors NOTTHOTT_DSN when DSN is unset)
#   BIN              optional prebuilt notthott binary (skips `go build`); pointing
#                    BIN at a pre-fix build makes the routing assertions fail
#                    (script-level regression-sensitivity check).
#   SKIP_IMPECCABLE  set to 1 to skip browser-based impeccable detector checks
#                    (default 0: runs impeccable on the 4 QA-71 URLs and 4 new pages
#                    at 1440x900 and 390x844).
#
# Self-starts a read-only preview on 127.0.0.1:$PORT, runs checks, kills it, and
# verifies the port is released BEFORE printing the final SUMMARY line.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-18321}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_v151_84888808 user=notthott host=/var/run/postgresql}}"
SKIP_IMPECCABLE="${SKIP_IMPECCABLE:-0}"

if [[ "$PORT" == "8123" ]]; then
  echo "FAIL refused_port_8123 (production port is never used by this script)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

TMP_WORK="$(mktemp -d /tmp/verify-ask-wave2.XXXXXX)"
SERVER_PID=""
PORT_OK=0

cleanup() {
  if [[ -n "$SERVER_PID" ]] && kill -0 "$SERVER_PID" 2>/dev/null; then
    kill "$SERVER_PID" 2>/dev/null || true
    for _ in $(seq 1 25); do
      kill -0 "$SERVER_PID" 2>/dev/null || break
      sleep 0.2
    done
    kill -9 "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -rf "$TMP_WORK"
}
trap cleanup EXIT INT TERM

BIN_PATH="${BIN:-}"
if [[ -z "$BIN_PATH" ]]; then
  echo "Building preview binary from $ROOT/head ..."
  if ! (cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott); then
    echo "FAIL build_preview exit_nonzero"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi
  BIN_PATH="$TMP_WORK/notthott"
fi

PGOPTIONS='-c default_transaction_read_only=on' "$BIN_PATH" serve --dsn "$DSN_RO" --addr "127.0.0.1:${PORT}" --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" >"$TMP_WORK/server.log" 2>&1 &
SERVER_PID=$!

BASE_URL="http://127.0.0.1:${PORT}"
READY=0
for _ in $(seq 1 150); do
  CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/ask" 2>/dev/null || true)"
  if [[ "$CODE" == "200" ]]; then
    READY=1
    break
  fi
  if ! kill -0 "$SERVER_PID" 2>/dev/null; then
    echo "FAIL server_process_exited_early"
    tail -20 "$TMP_WORK/server.log" || true
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi
  sleep 0.2
done
if [[ "$READY" != "1" ]]; then
  echo "FAIL server_ready_timeout port=$PORT"
  tail -20 "$TMP_WORK/server.log" || true
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 1
fi

python3 - "$BASE_URL" "$ROOT" "$TMP_WORK/result.json" "$SKIP_IMPECCABLE" <<'PY'
import json
import os
import re
import shutil
import subprocess
import sys
import time
import urllib.parse
import urllib.request
from html.parser import HTMLParser

import jsonschema

BASE = sys.argv[1].rstrip("/")
ROOT = sys.argv[2]
RESULT_FILE = sys.argv[3]
SKIP_IMP = sys.argv[4] == "1"

pass_count = 0
fail_count = 0

def report(ok, name, detail=""):
    global pass_count, fail_count
    detail = str(detail).replace("\n", " ")
    if len(detail) > 240:
        detail = detail[:240] + "..."
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""))
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""))
    sys.stdout.flush()

def http_get(path, htmx=False, timeout=60):
    req = urllib.request.Request(BASE + path)
    if htmx:
        req.add_header("HX-Request", "true")
    t0 = time.monotonic()
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        body = resp.read().decode("utf-8", errors="replace")
        return resp.status, body, (time.monotonic() - t0) * 1000.0

def ask_json(q):
    code, txt, dt = http_get("/api/v1/ask?q=" + urllib.parse.quote(q))
    return code, json.loads(txt), dt

def ask_html(q, htmx=False):
    code, txt, _ = http_get("/ask?q=" + urllib.parse.quote(q), htmx=htmx)
    return code, txt

class PageAudit(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.cur_a = None
        self.links = []
        self.script_srcs = []
        self.headings = []
        self.imgs = []
        self.all_dn = []
    def handle_starttag(self, tag, attrs):
        d = dict(attrs)
        if tag == "a":
            self.cur_a = [d, ""]
        if tag == "script" and d.get("src"):
            self.script_srcs.append(d["src"])
        if tag in ("h1", "h2", "h3", "h4", "h5", "h6"):
            self.headings.append(int(tag[1:]))
        if tag == "img":
            self.imgs.append(d)
        if "data-notthott" in d:
            self.all_dn.append((tag, d.get("data-notthott") or ""))
    def handle_endtag(self, tag):
        if tag == "a" and self.cur_a is not None:
            self.links.append((self.cur_a[0], self.cur_a[1]))
            self.cur_a = None
    def handle_data(self, data):
        if self.cur_a is not None:
            self.cur_a[1] += data

ALLOWED_DN_KINDS = {"item", "spell", "quest", "npc", "object"}
SINGULAR = {"items": "item", "spells": "spell", "quests": "quest", "npcs": "npc", "objects": "object"}

def audit_html_conventions(h):
    p = PageAudit()
    p.feed(h)
    problems = []
    for tag, dn in p.all_dn:
        parts = dn.split(":")
        if len(parts) != 2 or parts[0] not in ALLOWED_DN_KINDS or not parts[1].isdigit():
            problems.append(f"bad data-notthott {tag}={dn}")
    for attrs, txt in p.links:
        href = attrs.get("href", "")
        dn = attrs.get("data-notthott")
        has_dn = dn is not None and dn != ""
        if has_dn:
            parts = dn.split(":")
            if parts[0] not in ALLOWED_DN_KINDS or len(parts) != 2:
                problems.append(f"unsupported data-notthott on link {href}: {dn}")
            if not (txt.startswith("[") and txt.endswith("]")) or txt.startswith("[[") or txt.endswith("]]"):
                problems.append(f"bad bracket text on linked {href}: {txt!r}")
        if href.startswith(("/zones/", "/factions/")) and dn is not None:
            problems.append(f"zone/faction link has data-notthott: {href} {dn}")
        if txt.startswith("[[") or txt.endswith("]]"):
            problems.append(f"double bracket on {href}: {txt!r}")
    for im in p.imgs:
        src = im.get("src", "")
        if src.startswith("/icons/") and not re.match(r"^/icons/[1-9]\d*\.png$", src):
            problems.append(f"bad icon src {src}")
        if src == "":
            problems.append("empty img src")
    skips = [i for i in range(1, len(p.headings)) if p.headings[i] - p.headings[i - 1] > 1]
    if skips:
        problems.append(f"heading skips at {skips} in {p.headings}")
    if p.headings and p.headings[0] != 1:
        problems.append(f"first heading not h1: {p.headings}")
    return p, problems

def has_item_record_link(p):
    return any(re.match(r"^/items/\d+$", a.get("href", "")) for a, _ in p.links)

cases = [
    ("jitters_get_from_rewards_q5", "What do I get from Jitters' Growling Gut?",
     lambda j, p, h: j["status"] == "answered" and j["intent"] == "quest.rewards"
     and any(a.get("href") == "/quests/5" for a, _ in p.links) and not has_item_record_link(p)
     and "No item rewards are recorded" in j["body"] and "No money reward" in j["body"]),

    ("frostbolt_bare_rank_disambiguation", "Frostbolt",
     lambda j, p, h: j["status"] == "ambiguous" and j["intent"] == "spell.fact"
     and len(j.get("candidates") or []) > 0 and j["candidates"][0]["id"] == 116 and j["candidates"][0]["kind"] == "spell"
     and j["candidates"][0]["id"] != 986 and 'href="/spells/116"' in h and 'data-notthott="spell:116"' in h),

    ("show_me_quoted_frostbolt_spell", 'Show me "Frostbolt"',
     lambda j, p, h: j["intent"] == "spell.fact" and j["status"] == "ambiguous"
     and (j.get("candidates") or [{}])[0].get("id") == 116),

    ("info_on_mcbride_exact_npc_197", "Info on Marshal McBride",
     lambda j, p, h: j["status"] == "answered" and j["intent"] == "npc.fact" and j.get("reason") != "item_not_found"
     and any(a.get("href") == "/npcs/197" and a.get("data-notthott") == "npc:197" and t == "[Marshal McBride]" for a, t in p.links)
     and not any(a.get("href") == "/items/745" for a, _ in p.links)),

    ("details_about_westfall_zone_40", "Details about Westfall",
     lambda j, p, h: j["status"] == "answered" and j["intent"] == "zone.level"
     and j["main"] == "Westfall: levels 9–18" and "9-18" in j["body"]
     and any(a.get("href") == "/zones/40" and "data-notthott" not in a for a, _ in p.links)
     and not any("Recipe:" in t for _, t in p.links)),

    ("possessive_cast_time_partial", "What is Frostbolt's cast time?",
     lambda j, p, h: j["intent"] == "spell.attr" and j["status"] == "answered"
     and not j.get("reason") and "$" not in j["main"] and "Cast time: 1.5 sec" in h and "1500 ms" in h
     and "Cast time: 1.5 sec" in j["main"]
     and any(a.get("data-notthott") == "spell:116" and a.get("href") == "/spells/116" and t == "[Frostbolt]" for a, t in p.links)),

    ("cast_time_of_partial", "What is the cast time of Frostbolt?",
     lambda j, p, h: j["intent"] == "spell.attr" and j["status"] == "answered" and not j.get("reason")
     and "Cast time: 1.5 sec" in h and "Tome of Frostbolt" not in j["main"] and "$" not in j["main"]
     and "Cast time: 1.5 sec" in j["main"]),

    ("range_of_partial", "What is the range of Frostbolt?",
     lambda j, p, h: j["intent"] == "spell.attr" and j["status"] == "answered" and not j.get("reason")
     and "Range: 0–30 yd" in h and "$" not in j["main"]
     and "Range: 0–30 yd" in j["main"]
     and any(a.get("data-notthott") == "spell:116" for a, _ in p.links)),

    ("cooldown_of_partial", "What is the cooldown of Frostbolt?",
     lambda j, p, h: j["intent"] == "spell.attr" and j["status"] == "answered" and not j.get("reason")
     and "Cooldown: none" in h and "$" not in j["main"]
     and "none" in j["main"].lower() and "Cooldown" in j["main"]),

    ("how_long_last_partial_duration", "How long does Frostbolt last?",
     lambda j, p, h: j["intent"] == "spell.attr" and j["status"] == "answered" and not j.get("reason")
     and "Duration: 5 sec" in h and "$" not in j["main"]
     and "Duration: 5 sec" in j["main"]),

    ("prefix_rank_2_frostbolt_spell_205", "Rank 2 Frostbolt",
     lambda j, p, h: j["intent"] == "spell.fact" and j["status"] == "answered"
     and "spell · 205" in j.get("trace", []) and "$" not in j["main"]
     and any(a.get("href") == "/spells/205" and a.get("data-notthott") == "spell:205" and t == "[Frostbolt]" for a, t in p.links)),

    ("frostbolt_rank_2_dollar_free_main", "Frostbolt rank 2",
     lambda j, p, h: j["intent"] == "spell.fact" and j["status"] == "answered" and "spell · 205" in j.get("trace", [])
     and "$" not in j["main"] and "Frostbolt" in j["main"] and "Rank 2" in j["main"] and "35 Mana" in j["main"]),

    ("quest_5_rewards_not_npc_reputation", "What rewards does quest 5 give?",
     lambda j, p, h: j["intent"] == "quest.rewards" and j["status"] == "answered"
     and "quest · 5" in j.get("trace", []) and j["intent"] != "reputation"
     and "No item rewards are recorded" in j["body"]
     and any(a.get("href") == "/quests/5" and a.get("data-notthott") == "quest:5" for a, _ in p.links)),

    ("quest_8906_rewards_item_and_turnin_cost", "What rewards do I get from quest 8906?",
     lambda j, p, h: j["intent"] == "quest.rewards" and j["status"] == "answered"
     and "Turn-in cost: 20 gold (200,000 copper)" in (j["main"] + " " + j["body"] + " " + h)
     and any(a.get("href") == "/items/22011" and a.get("data-notthott") == "item:22011" and t.startswith("[") and t.endswith("]") for a, t in p.links)
     and "Beastmaster's Bindings ×" not in h),

    ("quest_12_completing_rewards", "What do I get for completing quest 12?",
     lambda j, p, h: j["intent"] == "quest.rewards" and j["status"] in ("answered", "partial") and "quest · 12" in j.get("trace", [])),

    ("how_much_does_earnest_proposition_cost", "How much does An Earnest Proposition cost?",
     lambda j, p, h: j["intent"] == "quest.money" and j["status"] == "answered"
     and j["main"] == "Turn-in cost: 20 gold (200,000 copper)" and j.get("reason") != "spell_not_found"),

    ("how_much_gold_need_quest_8906", "How much gold do I need for quest 8906?",
     lambda j, p, h: j["intent"] == "quest.money" and j["status"] == "answered"
     and j["main"] == "Turn-in cost: 20 gold (200,000 copper)" and j.get("reason") != "quest_not_found"),

    ("what_does_turnin_for_8906_cost", "What does turn-in for 8906 cost?",
     lambda j, p, h: j["intent"] == "quest.money" and j["status"] == "answered" and j.get("reason") != "quest_not_found"
     and j["main"] == "Turn-in cost: 20 gold (200,000 copper)"),

    ("level_range_the_barrens_zone_17", "Level range for The Barrens",
     lambda j, p, h: j["intent"] == "zone.level" and j["status"] == "answered" and "The Barrens" in j["main"]
     and "10–33" in j["main"] and any(a.get("href") == "/zones/17" and "data-notthott" not in a for a, _ in p.links)),

    ("level_plural_deadmines_dungeon", "What level are the Deadmines?",
     lambda j, p, h: j["intent"] == "dungeon.level" and j["status"] == "answered" and "dungeon · 36" in j.get("trace", []) and "17" in j["main"]),

    ("npc_level_senir_whitebeard", "What level is Senir Whitebeard?",
     lambda j, p, h: j["intent"] == "npc.fact" and j["status"] == "answered" and j.get("reason") != "dungeon_not_found"
     and "npc · 1252" in j.get("trace", []) and ("8-12" in j["main"] or "8–12" in j["main"]) and "No such dungeon" not in j["main"]
     and any(a.get("href") == "/npcs/1252" and a.get("data-notthott") == "npc:1252" and t == "[Senir Whitebeard]" for a, t in p.links)),

    ("npc_level_marshal_mcbride_point_20", "What level is Marshal McBride?",
     lambda j, p, h: j["intent"] == "npc.fact" and j["status"] == "answered" and "npc · 197" in j.get("trace", [])
     and "20" in j["main"] and "[" not in j["main"] and "No such dungeon" not in j["main"]),

    ("who_turn_in_quest_5_finishers_not_givers", "Who do I turn in quest 5 to?",
     lambda j, p, h: "Chef Grual" in j["main"] and "Turn in" in j["main"] and "Givers" not in j["main"]
     and not any(a.get("href") == "/npcs/288" for a, _ in p.links)
     and any(a.get("href") == "/npcs/272" and a.get("data-notthott") == "npc:272" and t == "[Chef Grual]" for a, t in p.links)),

    ("where_turn_in_title_finishers", "Where do I turn in Jitters' Growling Gut?",
     lambda j, p, h: j.get("reason") != "item_not_found" and "Chef Grual" in j["main"]
     and not any(a.get("href") == "/npcs/288" for a, _ in p.links)
     and any(a.get("href") == "/npcs/272" and a.get("data-notthott") == "npc:272" and t == "[Chef Grual]" for a, t in p.links)),

    ("chain_for_quest_12_intent_chain", "Chain for quest 12",
     lambda j, p, h: j["intent"] == "chain" and j["status"] in ("answered", "partial") and "chain" in j["main"].lower()
     and (j.get("view") or {}).get("kind") == "chain"),

    ("chain_for_westfall_chain_intent_no_item", "Chain for Westfall",
     lambda j, p, h: j["intent"] == "chain" and j.get("reason") != "item_not_found" and j["intent"] != "item.fact"),

    ("next_quest_after_jitters_chain", "Next quest after Jitters' Growling Gut?",
     lambda j, p, h: j["intent"] == "chain" and j["status"] != "not_found" and j.get("reason") != "quest_not_found"),

    ("show_me_quests_in_westfall_area_40", "Show me quests in Westfall",
     lambda j, p, h: j["intent"] == "area" and j["status"] == "answered"
     and (j.get("view") or {}).get("zone", {}).get("id") == 40
     and (j.get("view") or {}).get("total_matching") == 35 and j["main"] == "35 quests in Westfall"
     and any(a.get("href") == "/zones/40" for a, _ in p.links) and "Devils in Westfall" not in j["main"]),

    ("where_are_quests_for_westfall_area", "Where are quests for Westfall?",
     lambda j, p, h: j["intent"] == "area" and j["status"] == "answered"
     and (j.get("view") or {}).get("zone", {}).get("id") == 40 and (j.get("view") or {}).get("total_matching") == 35
     and j["main"] == "35 quests in Westfall"),

    ("quests_in_westfall_area_existing_path", "Quests in Westfall",
     lambda j, p, h: j["intent"] == "area" and (j.get("view") or {}).get("zone", {}).get("id") == 40 and j["main"] == "35 quests in Westfall"),

    ("where_can_i_find_mankrik_locate", "Where can I find Mankrik?",
     lambda j, p, h: j["intent"] == "map_locate" and j.get("reason") != "item_not_found"
     and (j.get("reason") == "place_not_found" or "npc · 3432" in j.get("trace", []) or j["status"] == "partial")),

    ("where_do_i_find_mankriks_wife_honest", "Where do I find Mankrik's wife?",
     lambda j, p, h: j["intent"] == "map_locate" and j.get("reason") != "item_not_found"
     and j.get("reason") in ("place_not_found", "quest_not_found", None) and "npc · 3432" not in j.get("trace", [])),
]

fetched = {}
latencies = []
for name, q, pred in cases:
    try:
        jc, j, dt = ask_json(q)
        hc, h = ask_html(q)
        p, html_probs = audit_html_conventions(h)
        ok_pred = bool(pred(j, p, h))
        report(jc == 200 and hc == 200 and ok_pred and not html_probs, f"case_{name}",
               f"st={j.get('status')} intent={j.get('intent')} rs={j.get('reason')} main={j.get('main')!r} html_probs={html_probs[:2]}")
        fetched[name] = (j, h)
        latencies.append(dt)
    except Exception as e:
        report(False, f"case_{name}", f"error={e}")

for nm in ("show_me_quests_in_westfall_area_40", "where_are_quests_for_westfall_area", "quests_in_westfall_area_existing_path"):
    if nm in fetched:
        j, _ = fetched[nm]
        v = j.get("view") or {}
        z = v.get("zone") or {}
        tot = v.get("total_matching")
        mnum = int(j["main"].split(" ", 1)[0]) if j.get("main", "").split(" ", 1)[0].isdigit() else -1
        report(z.get("id") == 40 and tot == mnum, f"area_oracle_{nm}", f"zone={z.get('id')} uimap={z.get('uimap_id')} total={tot} main_count={mnum}")

controls = [
    ("control_mana_cost_frostbolt", "mana cost of Frostbolt", lambda j: j["intent"] == "spell.fact" and (j.get("candidates") or [{}])[0].get("id") == 116),
    ("control_level_range_uldaman_dungeon", "level range for Uldaman", lambda j: j["intent"] == "dungeon.level" and j["status"] == "answered" and "dungeon · 70" in j.get("trace", [])),
    ("control_npc_jitters_level", "What level is NPC Jitters?", lambda j: j["intent"] == "npc.fact" and "npc · 288" in j.get("trace", []) and "25" in j["main"]),
    ("control_who_gives_quest_5_quest_fact", "who gives quest 5?", lambda j: j["intent"] == "quest.fact" and "quest · 5" in j.get("trace", [])),
    ("control_sun_shades_item_not_found", "How do I get Sun Shades?", lambda j: j["intent"] == "item.fact" and j["status"] == "not_found" and j.get("reason") == "item_not_found"),
    ("control_hydraxian_reputation", "What rewards does Hydraxian Waterlords give?", lambda j: j["intent"] == "reputation" and j["status"] == "answered"),
    ("control_stormwind_reputation_not_spell", "Stormwind reputation", lambda j: j["intent"] == "reputation"),
    ("control_prereqs_quest_135_quest_fact", "prereqs for quest 135", lambda j: j["intent"] == "quest.fact" and "quest · 135" in j.get("trace", [])),
    ("control_chain_for_quest_135_csv_frozen", "chain for quest 135", lambda j: j["intent"] == "quest.fact"),
    ("control_flight_cost_route_flight", "how much is the flight from Stormwind to Ironforge", lambda j: j["intent"] == "route_flight" and j["status"] == "answered"),
]
for name, q, pred in controls:
    try:
        _, j, dt = ask_json(q)
        latencies.append(dt)
        report(bool(pred(j)), name, f"st={j.get('status')} int={j.get('intent')} rs={j.get('reason')} main={j.get('main')!r}")
        fetched[name] = (j, "")
    except Exception as e:
        report(False, name, f"error={e}")

_, qj, _ = ask_json("Who gives quest 5?")
report("Jitters" in qj["main"] and "npc #288" in qj["main"] and "Givers npc #" not in qj["main"],
       "quest_fact_givers_summary_resolves_npc_names", qj["main"])

report(all(h.count('<script src="/embed/tooltips.js" defer>') == 1 for _, h in fetched.values() if h),
       "full_pages_tooltips_js_exactly_once", f"pages={sum(1 for _, h in fetched.values() if h)}")

_, frag = ask_html("Frostbolt", htmx=True)
report("/embed/tooltips.js" not in frag and "<!DOCTYPE" not in frag, "htmx_fragment_zero_tooltips_script_no_shell", f"bytes={len(frag)}")

xcode, xhtml, _ = http_get("/ask?q=%3Cscript%3Ealert(1)%3C/script%3E")
report(xcode == 200 and "<script>alert(1)</script>" not in xhtml, "xss_probe_escaped", f"status={xcode}")

spec = json.load(open(ROOT + "/head/internal/surfaces/apiv1/openapi.json"))
def resolve_refs(node):
    if isinstance(node, dict):
        if "$ref" in node and node["$ref"].startswith("#/"):
            cur = spec
            for part in node["$ref"][2:].split("/"):
                cur = cur[part]
            return resolve_refs(cur)
        return {k: resolve_refs(v) for k, v in node.items() if k != "$ref"}
    if isinstance(node, list):
        return [resolve_refs(x) for x in node]
    return node

validator = jsonschema.Draft202012Validator(resolve_refs({"$ref": "#/components/schemas/AskResult"}))
v_ok, v_bad = 0, []
for name, (j, _) in fetched.items():
    errs = list(validator.iter_errors(j))
    if errs:
        v_bad.append((name, errs[0].message[:120]))
    else:
        v_ok += 1
report(v_bad == [] and v_ok == len(fetched), "openapi_askresult_schema_all_fetched_json", f"valid={v_ok}/{len(fetched)} bad={v_bad[:2]}")

if latencies:
    s = sorted(latencies)
    report(s[len(s) // 2] < 400.0, "api_latency_p50_under_400ms", f"p50_ms={s[len(s)//2]:.1f}")

if SKIP_IMP:
    print("SKIP impeccable_checks (SKIP_IMPECCABLE=1)")
else:
    imp_bin = shutil.which("impeccable") or os.path.expanduser("~/.hermes/skills/creative/impeccable/scripts/impeccable")
    env = dict(os.environ, TMPDIR="/tmp/imp-tmp")
    os.makedirs("/tmp/imp-tmp", exist_ok=True)

    def run_imp(path, vp):
        p = subprocess.run([imp_bin, "detect", BASE + path, "--json", "--viewport", vp], env=env, capture_output=True, text=True, timeout=150)
        data = json.loads(p.stdout or "[]")
        nonadv = [f for f in data if not (isinstance(f, dict) and (f.get("advisory") is True or f.get("severity") == "advisory"))]
        sev_hi = [f for f in nonadv if f.get("severity") in ("critical", "high")]
        return p.returncode, data, nonadv, sev_hi

    qa71_urls = [
        "/ask?q=What+level+is+Westfall",
        "/ask?q=What+are+the+rewards+for+quest+8906",
        "/ask?q=How+much+gold+does+An+Earnest+Proposition+cost",
        "/ask?q=What+quests+does+Marshal+McBride+give",
    ]
    for u in qa71_urls:
        for vp in ("1440x900", "390x844"):
            try:
                rc, data, nonadv, sev_hi = run_imp(u, vp)
                report(len(nonadv) == 0 and len(sev_hi) == 0 and rc == 0, f"impeccable_qa71_zero_nonadvisory {u} {vp}",
                       f"rc={rc} total={len(data)} nonadv={len(nonadv)}")
            except Exception as e:
                report(False, f"impeccable_qa71 {u} {vp}", f"error={e}")

    new_paths = [
        ("rewards", "/ask?q=What+rewards+do+I+get+from+quest+8906"),
        ("npc_level", "/ask?q=What+level+is+Senir+Whitebeard%3F"),
        ("area_westfall", "/ask?q=Show+me+quests+in+Westfall"),
        ("frostbolt_disambig", "/ask?q=Frostbolt"),
    ]
    for label, path in new_paths:
        for vp in ("1440x900", "390x844"):
            try:
                rc, data, nonadv, sev_hi = run_imp(path, vp)
                # On area view only the pre-existing baseline renderAreaView
                # line-length warning (verified identical on pre-fix
                # /ask?q=Quests+in+Westfall) is permitted; all other new pages
                # must have 0 non-advisory findings. 0 critical/high everywhere.
                if label == "area_westfall":
                    unexpected = [f for f in nonadv if f.get("antipattern") != "line-length"]
                else:
                    unexpected = nonadv
                report(len(sev_hi) == 0 and not unexpected, f"impeccable_new_page {label} {vp}",
                       f"rc={rc} total={len(data)} nonadv={len(nonadv)} crit_hi={len(sev_hi)} preexisting_only={not unexpected}")
            except Exception as e:
                report(False, f"impeccable_new_page {label} {vp}", f"error={e}")

with open(RESULT_FILE, "w") as f:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, f)
sys.exit(1 if fail_count else 0)
PY
PY_RC=$?

if [[ -n "$SERVER_PID" ]] && kill -0 "$SERVER_PID" 2>/dev/null; then
  kill "$SERVER_PID" 2>/dev/null || true
  for _ in $(seq 1 25); do
    kill -0 "$SERVER_PID" 2>/dev/null || break
    sleep 0.2
  done
  kill -9 "$SERVER_PID" 2>/dev/null || true
  wait "$SERVER_PID" 2>/dev/null || true
fi
SERVER_PID=""

if python3 - "$PORT" <<'PY'
import socket, sys
p = int(sys.argv[1])
s = socket.socket()
s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
try:
    s.bind(("127.0.0.1", p))
    sys.exit(0)
except OSError:
    sys.exit(1)
finally:
    s.close()
PY
then
  PORT_OK=1
  echo "PASS cleanup_port_released port=$PORT"
else
  echo "FAIL cleanup_port_released port=$PORT still bound"
fi

P_COUNT=0
F_COUNT=1
if [[ -f "$TMP_WORK/result.json" ]]; then
  P_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["pass_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 0)"
  F_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["fail_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 1)"
fi
if [[ "$PORT_OK" -ne 1 ]]; then
  F_COUNT=$((F_COUNT + 1))
fi
if [[ "$PY_RC" -ne 0 && "$F_COUNT" -eq 0 ]]; then
  F_COUNT=$((F_COUNT + 1))
fi

rm -rf "$TMP_WORK"
trap - EXIT INT TERM
echo "SUMMARY pass_count=${P_COUNT} fail_count=${F_COUNT}"
if [[ "$F_COUNT" -eq 0 ]]; then
  exit 0
fi
exit 1
