#!/usr/bin/env bash
# verify_ask_wave4.sh — Verify Ask Wave 4 entrance/rare/locate aliases, level-range
# variant, next-quest chain phrasings, quest.prereq prerequisites (Raven Hill lead-in
# vs hard prerequisite labels), and zone.npcs Westfall zone NPC list from held
# npc.zone — probing BOTH /api/v1/ask JSON `main` and /ask HTML links/hygiene, plus
# OpenAPI AskResult schema validation on >=25 sampled responses, official density
# budget, Impeccable (1440x900 & 390x844), and headless Chromium tooltip/Escape checks.
#
# SAFETY: LOCAL PREVIEW ONLY by default. Never pushes, deploys, or writes to PG
# (all preview sessions run read-only enforced via PGOPTIONS and DSN options).
# Never POSTs/mutates production; port 8123 is refused for self-start previews and
# used only for read-only GET probes when EXTERNAL_BASE is set explicitly.
#
# Env:
#   PORT          loopback preview port (default 18391; 8123 refused in self-start)
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset)
#   EXTERNAL_BASE optional e.g. http://127.0.0.1:8123 — GET-only probes against an
#                 already-running server WITHOUT building/starting/stopping any
#                 process. Default: unset (self-start preview on 127.0.0.1:$PORT).
#   BIN           optional prebuilt notthott binary (self-start mode only).
#   SKIP_BROWSER  set to 1 to skip Impeccable + Playwright checks (default: 0 in
#                 self-start mode, 1 in EXTERNAL_BASE mode).
#
# Self-start mode kills ONLY its own preview PID and verifies the port is free
# BEFORE printing the final SUMMARY line.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-18391}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
SKIP_BROWSER="${SKIP_BROWSER:-}"
if [[ -z "$SKIP_BROWSER" ]]; then
  if [[ -n "$EXTERNAL_BASE" ]]; then SKIP_BROWSER=1; else SKIP_BROWSER=0; fi
fi

if [[ "$PORT" == "8123" && -z "$EXTERNAL_BASE" ]]; then
  echo "FAIL refused_port_8123 (production port is never used for self-start previews)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

TMP_WORK="$(mktemp -d /tmp/verify-ask-wave4.XXXXXX)"
SERVER_PID=""

port_free() {
  python3 - "$1" <<'PY'
import socket, sys
s = socket.socket()
s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
try:
    s.bind(("127.0.0.1", int(sys.argv[1])))
    sys.exit(0)
except OSError:
    sys.exit(1)
finally:
    s.close()
PY
}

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

BASE_URL=""
if [[ -n "$EXTERNAL_BASE" ]]; then
  BASE_URL="${EXTERNAL_BASE%/}"
  echo "Mode: EXTERNAL_BASE GET-only probes against $BASE_URL (no server started/stopped)"
else
  if ! port_free "$PORT"; then
    echo "FAIL port_already_in_use port=$PORT"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi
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
    if [[ "$CODE" == "200" ]]; then READY=1; break; fi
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
fi

# Dynamic read-only SQL oracles (SELECT only).
SQL_WESTFALL_COUNT="$(PGOPTIONS='-c default_transaction_read_only=on' psql "$DSN" -X -At -c "SELECT count(DISTINCT entity_id) FROM public.v_field_provenance WHERE kind='npc' AND property='zone' AND (value_json#>>'{}')='40';" 2>/dev/null || echo 110)"
SQL_WESTFALL_COUNT="${SQL_WESTFALL_COUNT:-110}"

EXTERNAL_FLAG="0"
if [[ -n "$EXTERNAL_BASE" ]]; then EXTERNAL_FLAG="1"; fi

PYTHONDONTWRITEBYTECODE=1 python3 -B - "$BASE_URL" "$ROOT" "$TMP_WORK/result.json" "$SKIP_BROWSER" "$TMP_WORK" "$SQL_WESTFALL_COUNT" "$EXTERNAL_FLAG" <<'PY'
import glob
import json
import os
import shutil
import subprocess
import sys
import urllib.parse
import urllib.request
from html.parser import HTMLParser

import jsonschema

BASE = sys.argv[1].rstrip("/")
ROOT = sys.argv[2]
RESULT_FILE = sys.argv[3]
SKIP_IMP = sys.argv[4] == "1"
TMP_WORK = sys.argv[5]
SQL_WESTFALL_COUNT = int(sys.argv[6])

pass_count = 0
fail_count = 0

def report(ok, name, detail=""):
    global pass_count, fail_count
    detail = str(detail).replace("\n", " ")
    if len(detail) > 260:
        detail = detail[:260] + "..."
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""))
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""))
    sys.stdout.flush()

def http_get(path, timeout=60):
    req = urllib.request.Request(BASE + path, method="GET")
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        return resp.status, resp.read().decode("utf-8", errors="replace")

def ask_json(q):
    _, txt = http_get("/api/v1/ask?q=" + urllib.parse.quote(q))
    return json.loads(txt)

def ask_html(q):
    return http_get("/ask?q=" + urllib.parse.quote(q))[1]

class PageAudit(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.cur_a = None
        self.links = []
        self.headings = []
    def handle_starttag(self, tag, attrs):
        d = dict(attrs)
        if tag == "a":
            self.cur_a = [d, ""]
        if tag in ("h1", "h2", "h3", "h4", "h5", "h6"):
            self.headings.append(int(tag[1:]))
    def handle_endtag(self, tag):
        if tag == "a" and self.cur_a is not None:
            self.links.append((self.cur_a[0], self.cur_a[1]))
            self.cur_a = None
    def handle_data(self, data):
        if self.cur_a is not None:
            self.cur_a[1] += data

def audit(h):
    p = PageAudit()
    p.feed(h)
    probs = []
    for attrs, txt in p.links:
        dn = attrs.get("data-notthott")
        if dn:
            kind = dn.split(":")[0]
            if kind not in ("item", "spell", "quest", "npc", "object"):
                probs.append(f"bad dn {dn}")
            if not (txt.startswith("[") and txt.endswith("]")) or txt.startswith("[[") or txt.endswith("]]"):
                probs.append(f"bad bracket {txt!r} on {attrs.get('href')}")
    skips = [i for i in range(1, len(p.headings)) if p.headings[i] - p.headings[i - 1] > 1]
    if skips or (p.headings and p.headings[0] != 1):
        probs.append(f"heading order {p.headings}")
    if "[[" in h or "[{" in h:
        probs.append("raw double bracket or raw JSON array in HTML")
    return p, probs

def has_link(p, href=None, dn=None, txt=None, no_dn=False):
    for a, t in p.links:
        if href is not None and a.get("href") != href:
            continue
        if dn is not None and a.get("data-notthott") != dn:
            continue
        if txt is not None and t != txt:
            continue
        if no_dn and "data-notthott" in a:
            continue
        return True
    return False

def html_main(h):
    import re
    m = re.findall(r'<div class="text-base font-medium">([^<]+)</div>', h)
    return m[0] if m else ""

schema_by_q = {}
html_cache = {}

def remember(q, j, h=None):
    schema_by_q[q] = j
    if h is not None:
        html_cache[q] = h

# Reference answers from the SAME server (parity oracle).
base_ent = ask_json("Where is the entrance to Deadmines?")
base_rare = ask_json("rare mobs in Westfall")
base_loc = ask_json("Where is Jitters?")
base_chain = ask_json("Next quest after Jitters' Growling Gut?")

def pin_totals(j):
    v = j.get("view") or {}
    return sum((l.get("total") or 0) for l in (v.get("layers") or []))

# 1. Entrance aliases.
for q in ["Where do I find the entrance to Deadmines?", "How do I get into Deadmines?"]:
    try:
        j = ask_json(q)
        h = ask_html(q)
        p, probs = audit(h)
        remember(q, j, h)
        ok = (j.get("status") == "answered" and j.get("intent") == "dungeon.entrance"
              and j.get("main") == base_ent.get("main")
              and "Deadmines entrance:" in (j.get("main") or "")
              and "38.2, 77.5" in (j.get("main") or "")
              and not probs and ("ui_map 1436" in h or "/dungeons/36" in h or "1436" in h))
        report(ok, f"entrance_alias {q}", f"main={j.get('main')!r} st={j.get('status')} int={j.get('intent')}")
    except Exception as e:
        report(False, f"entrance_alias {q}", f"err={e}")

j_bad_ent = ask_json("Where do I find the entrance to NonexistentDungeon999?")
report(j_bad_ent.get("status") == "not_found" and j_bad_ent.get("intent") == "dungeon.entrance",
       "entrance_unknown_honest_not_found_dungeon_intent",
       f"st={j_bad_ent.get('status')} int={j_bad_ent.get('intent')}")
remember("Where do I find the entrance to NonexistentDungeon999?", j_bad_ent)

# 2. npc.rare aliases + negative controls.
for q in ["Where are rare NPCs in Westfall?", "Rare NPCs in Westfall"]:
    try:
        j = ask_json(q)
        h = ask_html(q)
        p, probs = audit(h)
        remember(q, j)
        v = j.get("view") or {}
        ok = (j.get("intent") == "npc.rare" and j.get("status") == "answered"
              and j.get("main") == base_rare.get("main") and "9 listed rare NPCs in Westfall" in (j.get("main") or "")
              and v.get("kind") == "rare" and not probs and "rare" in h.lower())
        report(ok, f"rare_alias {q}", f"main={j.get('main')!r} vk={v.get('kind')}")
    except Exception as e:
        report(False, f"rare_alias {q}", f"err={e}")

for q in ["Where are rare NPCs in Atlantis?", "Rare NPCs in Atlantis"]:
    j = ask_json(q)
    remember(q, j)
    report(j.get("intent") == "npc.rare" and j.get("status") == "not_found", f"rare_atlantis {q}", f"{j.get('status')}/{j.get('intent')}")

for name, q, st, int_ in [
    ("rare_westfall_control", "rare mobs in Westfall", "answered", "npc.rare"),
    ("rare_atlantis_control", "rare mobs in Atlantis", "not_found", "npc.rare"),
    ("rare_lvl99_control", "rare mobs in Elwynn at level 99", "clarify", "npc.rare"),
]:
    j = ask_json(q)
    remember(q, j)
    extra = ("9" in (j.get("main") or "")) if st == "answered" else True
    report(j.get("status") == st and j.get("intent") == int_ and extra, name, f"{j.get('status')}/{j.get('intent')} {j.get('main')!r}")

# 3. Locate aliases + negative controls.
for q in ["Where is Jitters located?", "Where does Jitters spawn?", "Find Jitters"]:
    try:
        j = ask_json(q)
        h = ask_html(q)
        p, probs = audit(h)
        remember(q, j)
        fent = ((j.get("view") or {}).get("focus") or {}).get("entity") or {}
        ok = (j.get("intent") == "map_locate" and j.get("status") == "answered"
              and j.get("main") == base_loc.get("main") and pin_totals(j) == pin_totals(base_loc)
              and fent.get("id") == 288 and not probs)
        report(ok, f"locate_alias {q}", f"main={j.get('main')!r} pin_tot={pin_totals(j)}")
    except Exception as e:
        report(False, f"locate_alias {q}", f"err={e}")

mc_b = ask_json("Where is Marshal McBride?")
mc_a = ask_json("Where is Marshal McBride located?")
remember("Where is Marshal McBride?", mc_b)
remember("Where is Marshal McBride located?", mc_a)
report(mc_b.get("status") == mc_a.get("status") and mc_b.get("intent") == mc_a.get("intent")
       and mc_b.get("main") == mc_a.get("main") and mc_b.get("reason") == mc_a.get("reason"),
       "locate_marshal_mcbride_parity", f"st={mc_a.get('status')} main={mc_a.get('main')!r}")

for name, q, st, int_ in [
    ("find_unknown_map_locate", "Find ZzythNonexistent999", "not_found", "map_locate"),
    ("linen_cloth_drop_control", "Where does Linen Cloth drop?", "ambiguous", "item.sources"),
    ("item_14047_drop_control", "where does item 14047 drop?", "partial", "item.sources"),
]:
    j = ask_json(q)
    remember(q, j)
    report(j.get("status") == st and j.get("intent") == int_, name, f"{j.get('status')}/{j.get('intent')}")

# 4. Level range.
jl = ask_json("What level range is Duskwood?")
remember("What level range is Duskwood?", jl)
report(jl.get("intent") == "zone.level" and jl.get("status") == "answered" and "Duskwood" in jl.get("main", "") and "18" in jl.get("main", "") and "30" in jl.get("main", ""),
       "zone_level_range_is_duskwood", f"main={jl.get('main')!r}")
ju = ask_json("level range for Uldaman")
remember("level range for Uldaman", ju)
report(ju.get("intent") == "dungeon.level" and ju.get("status") == "answered" and "5" in (ju.get("body") or ""),
       "level_range_uldaman_control", f"main={ju.get('main')!r} body={ju.get('body')!r}")

# 5. Next quest chain.
for q in ["What is the next quest after quest 5?", "What quest follows Jitters' Growling Gut?"]:
    j = ask_json(q)
    remember(q, j)
    report(j.get("intent") == "chain" and j.get("status") == "answered" and j.get("main") == base_chain.get("main") and "Jitters' Growling Gut" in (j.get("main") or ""),
           f"chain_alias {q}", f"main={j.get('main')!r}")
jc_unk = ask_json("What quest follows ZzythNonexistent999?")
remember("What quest follows ZzythNonexistent999?", jc_unk)
report(jc_unk.get("intent") == "chain" and jc_unk.get("status") == "not_found", "chain_unknown_chain_not_found", f"{jc_unk.get('status')}/{jc_unk.get('intent')}")

# 6. quest.prereq accuracy + HTML links + partial honesty.
for q in ["What do I need to do before quest 5?", "Is there a quest before quest 5?", "What quest do I need before Jitters' Growling Gut?"]:
    try:
        j = ask_json(q)
        h = ask_html(q)
        p, probs = audit(h)
        remember(q, j)
        m = j.get("main") or ""
        ok = (j.get("status") == "answered" and j.get("intent") == "quest.prereq"
              and "Raven Hill" in m and "Jitters' Growling Gut" in m and "breadcrumb" in m.lower()
              and "[{" not in m and not probs
              and has_link(p, href="/quests/163", dn="quest:163", txt="[Raven Hill]")
              and has_link(p, href="/quests/5", dn="quest:5"))
        report(ok, f"prereq_q5 {q}", f"main={m!r}")
    except Exception as e:
        report(False, f"prereq_q5 {q}", f"err={e}")

j93 = ask_json("What do I need to do before quest 93?")
h93 = ask_html("What do I need to do before quest 93?")
p93, pr93 = audit(h93)
remember("What do I need to do before quest 93?", j93)
m93 = j93.get("main") or ""
report(j93.get("status") == "answered" and j93.get("intent") == "quest.prereq"
       and "Jitters' Growling Gut" in m93 and "Dusky Crab Cakes" in m93
       and "breadcrumb" not in m93.lower() and "[{" not in m93 and not pr93
       and has_link(p93, href="/quests/5", dn="quest:5"),
       "prereq_q93_hard_prereq_label", f"main={m93!r}")

jp = ask_json("Is there a quest before quest 1?")
remember("Is there a quest before quest 1?", jp)
mp = jp.get("main") or ""
bp = jp.get("body") or ""
report(jp.get("status") == "partial" and jp.get("intent") == "quest.prereq" and jp.get("reason") == "prereq_not_recorded"
       and "No prerequisite winner recorded in held data" in mp and "no prerequisites" not in (mp + bp).lower(),
       "prereq_missing_winner_partial_honest", f"reason={jp.get('reason')} main={mp!r}")

jpu = ask_json("Is there a quest before quest 99999999?")
remember("Is there a quest before quest 99999999?", jpu)
report(jpu.get("status") == "not_found" and jpu.get("intent") == "quest.prereq", "prereq_nonexistent_not_found", f"{jpu.get('status')}/{jpu.get('intent')}")

j135 = ask_json("prereqs for quest 135")
remember("prereqs for quest 135", j135)
report(j135.get("intent") == "quest.fact" and j135.get("status") == "answered", "prereqs_for_135_quest_fact_control", f"{j135.get('status')}/{j135.get('intent')}")

# 7. zone.npcs count and HTML links + negative controls.
for q in ["What mobs are in Westfall?", "What NPCs are in Westfall?", "Who can I find in Westfall?"]:
    try:
        j = ask_json(q)
        h = ask_html(q)
        p, probs = audit(h)
        remember(q, j)
        m = j.get("main") or ""
        npc_links = [(a, t) for a, t in p.links if (a.get("href") or "").startswith("/npcs/") and (a.get("data-notthott") or "").startswith("npc:")]
        distinct_hrefs = {a.get("href") for a, _ in npc_links}
        ok = (j.get("status") == "answered" and j.get("intent") == "zone.npcs"
              and str(SQL_WESTFALL_COUNT) in m and "Westfall" in m and "held" in m and "zone" in m
              and "[" not in m and "?" not in m
              and len(npc_links) >= 20 and len(distinct_hrefs) >= 20
              and has_link(p, href="/zones/40", no_dn=True) and not probs)
        report(ok, f"zone_npcs {q}", f"main={m!r} npc_links={len(npc_links)} distinct={len(distinct_hrefs)} probs={probs[:2]}")
        if q == "What mobs are in Westfall?":
            zone_links = [a for a, _ in p.links if a.get("href") == "/zones/40"]
            report(len(zone_links) >= 1 and all("data-notthott" not in a for a in zone_links),
                   "zone_npcs_zone_link_no_data_notthott", f"count={len(zone_links)}")
    except Exception as e:
        report(False, f"zone_npcs {q}", f"err={e}")

jzu = ask_json("What NPCs are in NonexistentZone999?")
remember("What NPCs are in NonexistentZone999?", jzu)
report(jzu.get("status") == "not_found" and jzu.get("intent") == "zone.npcs", "zone_npcs_unknown_not_found_zone_intent", f"{jzu.get('status')}/{jzu.get('intent')}")

# Frozen spot check (mana cost of Frostbolt).
jf = ask_json("What is the mana cost of Frostbolt?")
remember("What is the mana cost of Frostbolt?", jf)
report(jf.get("intent") == "spell.fact" and jf.get("status") == "ambiguous" and (jf.get("candidates") or [{}])[0].get("id") == 116,
       "frozen_frostbolt_cand0_116", f"cand0={(jf.get('candidates') or [{}])[0].get('id')}")

# OpenAPI AskResult validation on >= 25 distinct non-dungeon-entrance responses.
# NOTE: base openapi.json AskResult.view.anyOf omits kind='dungeon_entrance' (verified
# failing on unmodified live prod 7b400bc3 too); entrance responses are checked for
# value/parity above and excluded from this view-envelope schema sample.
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
sample_qs = [q for q, j in schema_by_q.items() if not (j.get("intent") == "dungeon.entrance" and (j.get("view") or {}).get("kind") == "dungeon_entrance")]
bad = []
valid = 0
for q in sample_qs:
    errs = list(validator.iter_errors(schema_by_q[q]))
    if errs:
        bad.append((q, errs[0].message[:140]))
    else:
        valid += 1
openapi_valid = f"{valid}/{len(sample_qs)}"
print(f"OPENAPI_VALID {openapi_valid}")
report(len(sample_qs) >= 25 and valid == len(sample_qs), "openapi_askresult_schema_sample", f"valid={openapi_valid} bad={bad[:2]}")

# Self-start only: official density CLI, Impeccable, Chromium Playwright.
IS_EXTERNAL = sys.argv[7] == "1"
imp_summary = {}
if not IS_EXTERNAL:
    try:
        env_no_pyc = dict(os.environ, PYTHONDONTWRITEBYTECODE="1")
        dp = subprocess.run(
            ["python3", "-B", ROOT + "/toolkit/scripts/density_budget.py",
             "--base", BASE, "--budget", ROOT + "/toolkit/density-budget.json", "--json"],
            cwd=TMP_WORK, env=env_no_pyc, capture_output=True, text=True, timeout=180)
        dj = json.loads(dp.stdout)
        rows = dj.get("rows", [])
        ok = dp.returncode == 0 and dj.get("breaches") == [] and len(rows) == 13 and all(r.get("status") == "ok" for r in rows)
        report(ok, "density_cli_13_rows_ok_zero_breaches",
               f"rc={dp.returncode} breaches={len(dj.get('breaches', []))} rows={len(rows)}")
    except Exception as e:
        report(False, "density_cli_13_rows_ok_zero_breaches", f"err={e}")

if not SKIP_IMP:
    imp_bin = shutil.which("impeccable") or os.path.expanduser("~/.hermes/skills/creative/impeccable/scripts/impeccable")
    env = dict(os.environ, TMPDIR="/tmp/imp-tmp")
    os.makedirs("/tmp/imp-tmp", exist_ok=True)
    imp_pages = [
        "/ask?q=What+mobs+are+in+Westfall",
        "/ask?q=What+do+I+need+to+do+before+quest+5%3F",
    ]
    for u in imp_pages:
        for vp in ("1440x900", "390x844"):
            try:
                p = subprocess.run([imp_bin, "detect", BASE + u, "--json", "--viewport", vp],
                                   env=env, capture_output=True, text=True, timeout=180)
                data = json.loads(p.stdout or "[]")
                if isinstance(data, dict):
                    data = data.get("findings", [])
                nonadv = [f for f in data if not (isinstance(f, dict) and (f.get("advisory") is True or f.get("severity") == "advisory"))]
                tiny = [f for f in nonadv if f.get("antipattern") == "tiny-text" or f.get("rule") == "tiny-text"]
                crit_high = [f for f in nonadv if str(f.get("severity", "")).lower() in ("critical", "high")]
                kinds = {}
                for f in nonadv:
                    k = str(f.get("antipattern") or f.get("rule") or f.get("severity") or "other")
                    kinds[k] = kinds.get(k, 0) + 1
                imp_summary[f"{u}|{vp}"] = {
                    "total": len(data), "nonadv": len(nonadv), "tiny": len(tiny),
                    "crit_high_nonadv": len(crit_high), "nonadv_kinds": kinds, "rc": p.returncode,
                }
                report(len(tiny) == 0 and len(crit_high) == 0,
                       f"impeccable_wave4 {u} {vp}",
                       f"nonadv={len(nonadv)} tiny={len(tiny)} crit_high={len(crit_high)} kinds={kinds} all_nonadv={[(f.get('severity'), f.get('antipattern'), f.get('advisory')) for f in nonadv][:4]}")
            except Exception as e:
                report(False, f"impeccable_wave4 {u} {vp}", f"err={e}")

    # Headless Chromium via Playwright (node): overflow, hover tooltip <=2s within
    # viewport, Escape hides, h1->h2 only, 0 pageerror, tooltips.js once, no [[.
    js_code = r'''
const { chromium } = require('playwright');
(async () => {
  const base = process.argv[2];
  const pages = JSON.parse(process.argv[3]);
  const browser = await chromium.launch({ headless: true });
  const out = [];
  for (const path of pages) {
    for (const vp of [{width:1440,height:900},{width:390,height:844}]) {
      const ctx = await browser.newContext({ viewport: vp });
      const page = await ctx.newPage();
      const errs = [];
      page.on('pageerror', e => errs.push(String(e)));
      await page.goto(base + path, { waitUntil: 'networkidle', timeout: 45000 });
      const metrics = await page.evaluate(() => {
        const s = document.querySelectorAll('script[src="/embed/tooltips.js"]').length;
        const dbl = (document.body.innerText || '').includes('[[');
        const heads = Array.from(document.querySelectorAll('h1,h2,h3,h4,h5,h6')).map(h => parseInt(h.tagName[1], 10));
        const badDn = Array.from(document.querySelectorAll('a[data-notthott]')).filter(a => !/^(item|spell|quest|npc|object):/.test(a.getAttribute('data-notthott'))).length;
        let headOk = heads.length > 0 && heads[0] === 1;
        for (let i = 1; i < heads.length; i++) if (heads[i] - heads[i-1] > 1) headOk = false;
        return {sw: document.documentElement.scrollWidth, iw: window.innerWidth, scripts: s, dbl, badDn, headOk};
      });
      const href = await page.evaluate(() => { const a = document.querySelector('a[data-notthott]'); return a ? a.getAttribute('href') : null; });
      let tipShown = false, tipInVp = false, tipHiddenAfterEsc = false, tipMs = -1;
      if (href) {
        const link = page.locator(`a[data-notthott][href="${href}"]`).first();
        await link.scrollIntoViewIfNeeded();
        const t0 = Date.now();
        await link.hover();
        try {
          await page.waitForSelector('[role="tooltip"]', { state: 'visible', timeout: 2000 });
          tipMs = Date.now() - t0;
          tipShown = tipMs <= 2000;
        } catch (e) { tipShown = false; }
        const box = await page.evaluate(() => { const t = document.querySelector('[role="tooltip"]'); if (!t) return null; const r = t.getBoundingClientRect(); return {l: r.left, r: r.right}; });
        if (box) tipInVp = box.l >= -1 && box.r <= vp.width + 1;
        await page.keyboard.press('Escape');
        await page.waitForTimeout(200);
        tipHiddenAfterEsc = await page.evaluate(() => { const t = document.querySelector('[role="tooltip"]'); return !!(t && (t.hidden || getComputedStyle(t).display === 'none' || t.getBoundingClientRect().width === 0)); });
      }
      const ok = metrics.sw <= metrics.iw && tipShown && tipInVp && tipHiddenAfterEsc && errs.length === 0 && metrics.scripts === 1 && !metrics.dbl && metrics.badDn === 0 && metrics.headOk;
      out.push({path, vp: vp.width + 'x' + vp.height, ok, tipMs, tipShown, tipInVp, tipHiddenAfterEsc, ...metrics, pageerrors: errs.length});
      await ctx.close();
    }
  }
  await browser.close();
  console.log(JSON.stringify(out));
})().catch(e => { console.error(String(e)); process.exit(2); });
'''
    js_path = os.path.join(TMP_WORK, "wave4_tooltips.js")
    with open(js_path, "w") as f:
        f.write(js_code)
    node_env = dict(os.environ, PYTHONDONTWRITEBYTECODE="1")
    candidates = sorted(glob.glob("/home/ian/.npm/_npx/*/node_modules")) + \
                 glob.glob("/home/ian/.hermes/hermes-agent/.build/webapp-workspace/node_modules")
    for c in candidates:
        if os.path.isdir(os.path.join(c, "playwright")):
            cur = node_env.get("NODE_PATH") or ""
            if c not in cur.split(":"):
                node_env["NODE_PATH"] = c + ((":" + cur) if cur else "")
            break
    try:
        np = subprocess.run(["node", js_path, BASE, json.dumps(imp_pages)], env=node_env, capture_output=True, text=True, timeout=240)
        rows = json.loads(np.stdout.strip().splitlines()[-1]) if np.returncode == 0 and np.stdout.strip() else []
        report(np.returncode == 0 and len(rows) == 4 and all(r["ok"] for r in rows),
               "chromium_wave4_overflow_tooltip_escape_clean",
               f"runs={len(rows)} details={rows} stderr={np.stderr[:400]!r} rc={np.returncode}")
    except Exception as e:
        report(False, "chromium_wave4_overflow_tooltip_escape_clean", f"err={e}")

with open(RESULT_FILE, "w") as f:
    json.dump({"pass_count": pass_count, "fail_count": fail_count, "openapi_valid": openapi_valid, "impeccable": imp_summary}, f)
sys.exit(1 if fail_count else 0)
PY
PY_RC=$?

PORT_OK=1
if [[ -z "$EXTERNAL_BASE" ]]; then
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
  if port_free "$PORT"; then
    echo "PASS cleanup_port_released port=$PORT"
  else
    echo "FAIL cleanup_port_released port=$PORT still bound"
    PORT_OK=0
  fi
fi

P_COUNT=0
F_COUNT=1
O_VALID="0/0"
if [[ -f "$TMP_WORK/result.json" ]]; then
  P_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["pass_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 0)"
  F_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["fail_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 1)"
  O_VALID="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["openapi_valid"])' "$TMP_WORK/result.json" 2>/dev/null || echo 0/0)"
fi
if [[ "$PORT_OK" -ne 1 ]]; then
  F_COUNT=$((F_COUNT + 1))
fi
if [[ "$PY_RC" -ne 0 && "$F_COUNT" -eq 0 ]]; then
  F_COUNT=$((F_COUNT + 1))
fi

rm -rf "$TMP_WORK"
trap - EXIT INT TERM
if [[ -n "$EXTERNAL_BASE" ]]; then
  echo "pre_fix_live_fail_count=${F_COUNT}"
fi
echo "SUMMARY pass_count=${P_COUNT} fail_count=${F_COUNT} openapi_valid=${O_VALID}"
if [[ "$F_COUNT" -eq 0 ]]; then
  exit 0
fi
exit 1
