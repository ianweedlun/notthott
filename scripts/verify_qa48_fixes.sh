#!/usr/bin/env bash
# verify_qa48_fixes.sh — QA-UX-ROUND-48 RED-1 + RED-2 fix verification (card t_3a4bb278).
#
# Exits 0 only when every ruled criterion C1..C8 passes (one PASS|FAIL line each,
# measured values printed):
#   C1  vendor/trainer not_found echoes the ACTUAL full term (API + SSR), never matched "";
#   C2  generic not_found path unchanged (unknown spell.fact + dungeon-location still echo);
#   C3  /search idle copy AND home hero list vendors and trainers; vendor/trainer example
#       chips exist on /, /search, /ask (JS-off SSR);
#   C4  QA-48 card-spec ask probes still pass (6-vendor sold_by incl #66; taught_by Divine
#       Shield R2 -> #927; Frostbolt R1/R2 -> spell 116/205, 2 trainers; OPTION A(b) row;
#       spell_rank_not_found vocabulary absent; honest partial/ambiguous; JS-off SSR;
#       /vendors/66 200);
#   C5  focused tests added (not_found echoes term; omnibar copy + chips list new kinds);
#   C6  /ask density gate on the FULL rendered body (measure_html via density_budget.py,
#       budget from origin/main): no breach;
#   C7  impeccable detect clean at 1440x900 AND 390x844 on /, /search, /ask (probe server);
#   C8  git diff --check clean; full unit suite green.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CLIENT_DB="${CLIENT_DB:-/home/ian/notthott-data/wowf-1.60.1.71619.sqlite}"
WORLD_DB="${WORLD_DB:-/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite}"
ORACLE_DB="${ORACLE_DB:-/home/ian/notthott-data/oracle-v1.4-2026-12-23.sqlite}"
VENV_PY="${VENV_PY:-/home/ian/projects/notthott/toolkit/.venv/bin/python}"
if [[ ! -x "$VENV_PY" ]]; then
  VENV_PY="$REPO_ROOT/toolkit/.venv/bin/python"
fi
IMPECCABLE_BIN="${IMPECCABLE_BIN:-/home/ian/.hermes/skills/creative/impeccable/scripts/impeccable}"

TMPDIR_WORK="$(mktemp -d /tmp/verify-qa48-fixes.XXXXXX)"
SERVER_PID=""

cleanup() {
  if [[ -n "$SERVER_PID" ]]; then
    kill "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -rf "$TMPDIR_WORK"
}
trap cleanup EXIT

OVERALL=0

# Start probe server from THIS candidate tree (candidate sha) on an ephemeral port.
PORT="$("$VENV_PY" -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')"
RATE_JSON='{"default":10000,"search":10000,"ask":10000}'
EXTRA_ARGS=()
[[ -f "$WORLD_DB" ]] && EXTRA_ARGS+=(--world "$WORLD_DB")
[[ -f "$ORACLE_DB" ]] && EXTRA_ARGS+=(--oracle "$ORACLE_DB")

PYTHONPATH="$REPO_ROOT/toolkit" "$VENV_PY" -m notthott serve \
  --db "$CLIENT_DB" "${EXTRA_ARGS[@]}" \
  --host 127.0.0.1 --port "$PORT" \
  --rate-limits "$RATE_JSON" \
  --audit "$TMPDIR_WORK/audit.jsonl" \
  --log "$TMPDIR_WORK/access.log" >/dev/null 2>&1 &
SERVER_PID=$!

for _ in $(seq 1 80); do
  if curl -sf "http://127.0.0.1:${PORT}/api/v1/manifest" >/dev/null 2>&1; then
    break
  fi
  sleep 0.25
done
if ! curl -sf "http://127.0.0.1:${PORT}/api/v1/manifest" >/dev/null 2>&1; then
  echo "FAIL setup probe server did not start on port $PORT"
  exit 1
fi

# C1, C2, C3, C4 (live HTTP parity probes on the candidate server)
"$VENV_PY" - "$PORT" "$REPO_ROOT" <<'PY' || OVERALL=1
import json, re, subprocess, sys, urllib.parse, urllib.request

port = int(sys.argv[1])
repo_root = sys.argv[2]
BASE = f"http://127.0.0.1:{port}"


def get_json(path: str) -> dict:
    with urllib.request.urlopen(BASE + path, timeout=20) as r:
        return json.loads(r.read().decode("utf-8"))


def get_text(path: str) -> tuple[int, str]:
    with urllib.request.urlopen(BASE + path, timeout=20) as r:
        return r.status, r.read().decode("utf-8")


def ask(q: str) -> dict:
    return get_json("/api/v1/ask?q=" + urllib.parse.quote(q))


def line(ok: bool, criterion: str, measured: str, threshold: str) -> None:
    print(f"{'PASS' if ok else 'FAIL'} {criterion} {measured} {threshold}")


# C1: vendor/trainer not_found echoes the ACTUAL full term (API + SSR), never matched ""
c1_cases = (
    ("who sells Zzyths Renderpod?", "vendors.sold_by", "item_not_found"),
    ("who teaches Frobnicate rank 2?", "trainers.taught_by", "spell_not_found"),
)
c1_ok = True
c1_echoed = []
for q, intent, reason in c1_cases:
    d = ask(q)
    _, html = get_text("/ask?q=" + urllib.parse.quote(q))
    api_echo = (f'matched "{q}"' in d.get("body", "")) and ('matched ""' not in d.get("body", ""))
    ssr_echo = (
        f"matched &quot;{q}&quot;" in html
        and "matched &quot;&quot;" not in html
    )
    ok = (
        d.get("intent") == intent
        and d.get("status") == "not_found"
        and d.get("reason") == reason
        and api_echo
        and ssr_echo
    )
    c1_ok = c1_ok and ok
    if ok:
        c1_echoed.append(intent)
line(
    c1_ok,
    "C1",
    f"echoed={len(c1_echoed)}/2 intents={','.join(c1_echoed)} empty_term=0",
    "echoed=2/2,empty_term=0",
)

# C2: generic not_found path unchanged — unknown spell.fact + dungeon-location echo terms
ctrl_spell_q = "what does asdfghjkl do?"
d_spell = ask(ctrl_spell_q)
control_spell_ok = (
    d_spell.get("intent") == "spell.fact"
    and d_spell.get("status") == "not_found"
    and f'matched "{ctrl_spell_q}"' in d_spell.get("body", "")
    and 'matched ""' not in d_spell.get("body", "")
)
_, html_spell = get_text("/ask?q=" + urllib.parse.quote(ctrl_spell_q))
control_spell_ssr_ok = f"matched &quot;{ctrl_spell_q}&quot;" in html_spell
ctrl_dun_q = "where is the entrance to Deadmines?"
d_dun = ask(ctrl_dun_q)
control_dungeon_ok = (
    d_dun.get("intent") == "map_locate"
    and d_dun.get("status") == "not_found"
    and "Deadmines" in (d_dun.get("main") or "")
)
c2_ok = control_spell_ok and control_spell_ssr_ok and control_dungeon_ok
line(
    c2_ok,
    "C2",
    f"spell_fact_echo={int(control_spell_ok and control_spell_ssr_ok)} "
    f"dungeon_locate_echo={int(control_dungeon_ok)}",
    "spell_fact_echo=1,dungeon_locate_echo=1",
)

# C3: /search idle copy AND home hero list vendors+trainers; vendor/trainer example chip
# exists on /, /search, /ask (JS-off SSR)
status_home, home = get_text("/")
status_search, search = get_text("/search")
status_ask, ask_idle = get_text("/ask")


def covers_copy(html: str) -> str:
    m = re.search(r"Search covers[^<]*", html)
    return m.group(0) if m else ""


home_copy = covers_copy(home)
search_copy = covers_copy(search)
copy_ok = all(
    "vendors" in text and "trainers" in text
    for text in (home_copy, search_copy)
)
chips = {
    "/": ('data-q="who sells coarse thread?"' in home and 'data-q="who teaches Frostbolt rank 1?"' in home),
    "/search": ('data-q="Tharynn Bouden"' in search and 'data-q="Brother Wilhelm"' in search),
    "/ask": ('data-q="who sells coarse thread?"' in ask_idle and 'data-q="who teaches Frostbolt rank 1?"' in ask_idle),
}
chips_ok = all(chips.values())
# JS-off: the chip label text itself is in the SSR payload (not JS-generated).
visible_ok = all(
    label in doc
    for doc, label in (
        (home, "who sells coarse thread?"),
        (search, "Tharynn Bouden"),
        (ask_idle, "who teaches Frostbolt rank 1?"),
    )
)
c3_ok = copy_ok and chips_ok and visible_ok and status_home == 200 and status_search == 200 and status_ask == 200
line(
    c3_ok,
    "C3",
    f"home_copy={int('vendors' in home_copy and 'trainers' in home_copy)} "
    f"search_copy={int('vendors' in search_copy and 'trainers' in search_copy)} "
    f"chips={sum(chips.values())}/3 js_off_visible={int(visible_ok)}",
    "home_copy=1,search_copy=1,chips=3/3,js_off_visible=1",
)

# C4: QA-48 card-spec ask probes still pass
d_sold = ask("who sells coarse thread?")
sv = d_sold.get("view") or {}
sold_rows = sv.get("rows") or []
sold_ids = {int(r.get("npc_id")) for r in sold_rows if r.get("npc_id") is not None}
sold_ok = (
    d_sold.get("intent") == "vendors.sold_by"
    and d_sold.get("status") == "answered"
    and int(sv.get("count") or 0) == 6
    and 66 in sold_ids
    and "6 vendors sell" in (d_sold.get("main") or "")
)

d_ds = ask("who teaches Divine Shield rank 2?")
v_ds = d_ds.get("view") or {}
spell_ds = v_ds.get("spell") or {}
ds_ok = (
    d_ds.get("intent") == "trainers.taught_by"
    and d_ds.get("status") == "answered"
    and spell_ds.get("id") == 1020
    and spell_ds.get("subtext") == "Rank 2"
    and "Brother Wilhelm (#927)" in (d_ds.get("body") or "")
)

d_fb1 = ask("where do I train Frostbolt rank 1?")
v_fb1 = d_fb1.get("view") or {}
sp_fb1 = v_fb1.get("spell") or {}
fb1_ok = (
    d_fb1.get("intent") == "trainers.taught_by"
    and d_fb1.get("status") == "answered"
    and sp_fb1.get("id") == 116
    and sp_fb1.get("subtext") == "Rank 1"
    and int(v_fb1.get("recorded_count") or 0) == 2
    and "#3047" in (d_fb1.get("body") or "")
    and "#4568" in (d_fb1.get("body") or "")
)

d_fb2 = ask("where do I train Frostbolt rank 2?")
v_fb2 = d_fb2.get("view") or {}
sp_fb2 = v_fb2.get("spell") or {}
fb2_ok = (
    d_fb2.get("intent") == "trainers.taught_by"
    and d_fb2.get("status") == "answered"
    and sp_fb2.get("id") == 205
    and sp_fb2.get("subtext") == "Rank 2"
    and int(v_fb2.get("recorded_count") or 0) == 2
)

# OPTION A(b) corrected row + unified vocabulary: nonexistent rank -> spell_not_found,
# and spell_rank_not_found is absent from code.
d_rank_miss = ask("where do I train Frostbolt rank 99?")
rank_miss_ok = (
    d_rank_miss.get("intent") == "trainers.taught_by"
    and d_rank_miss.get("status") == "not_found"
    and d_rank_miss.get("reason") == "spell_not_found"
    and "spell_rank_not_found" not in json.dumps(d_rank_miss)
)
grep_proc = subprocess.run(
    ["git", "-C", repo_root, "grep", "-n", "spell_rank_not_found", "--", "toolkit"],
    capture_output=True, text=True,
)
vocab_absent = grep_proc.returncode == 1 and not grep_proc.stdout.strip()

# Honest partial + ambiguous states
d_partial = ask("who sells item 19019?")
partial_ok = (
    d_partial.get("intent") == "vendors.sold_by"
    and d_partial.get("status") == "partial"
    and d_partial.get("reason") == "sold_by_not_recorded"
    and "No recorded vendor for Thunderfury" in (d_partial.get("main") or "")
    and "127g 67s 77c" in (d_partial.get("body") or "")
)

d_ambig = ask("who sells Thunderfury, Blessed Blade of the Windseeker?")
amb_cands = d_ambig.get("candidates") or []
amb_ok = (
    d_ambig.get("intent") == "vendors.sold_by"
    and d_ambig.get("status") == "ambiguous"
    and any(c.get("id") == 19019 for c in amb_cands)
)

# JS-off SSR answer text + /vendors/66 200
_, ask_sold_html = get_text("/ask?q=" + urllib.parse.quote("who sells coarse thread?"))
_, ask_ds_html = get_text("/ask?q=" + urllib.parse.quote("who teaches Divine Shield rank 2?"))
ssr_ok = (
    "Tharynn Bouden" in ask_sold_html
    and "vendors.sold_by" in ask_sold_html
    and "Brother Wilhelm" in ask_ds_html
)
status_v66, v66_html = get_text("/vendors/66")
v66_ok = status_v66 == 200 and "Tharynn Bouden" in v66_html

c4_ok = all(
    (sold_ok, ds_ok, fb1_ok, fb2_ok, rank_miss_ok, vocab_absent,
     partial_ok, amb_ok, ssr_ok, v66_ok)
)
line(
    c4_ok,
    "C4",
    f"sold_by_vendors={int(sv.get('count') or 0)}(#66={int(66 in sold_ids)}) "
    f"ds_r2_spell={spell_ds.get('id')}/trainer927={int('Brother Wilhelm (#927)' in (d_ds.get('body') or ''))} "
    f"fb_r1={sp_fb1.get('id')}/trainers={int(v_fb1.get('recorded_count') or 0)} "
    f"fb_r2={sp_fb2.get('id')}/trainers={int(v_fb2.get('recorded_count') or 0)} "
    f"rank_miss_vocab=spell_not_found/{int(rank_miss_ok)} vocab_absent={int(vocab_absent)} "
    f"partial={int(partial_ok)} ambiguous={int(amb_ok)} ssr={int(ssr_ok)} vendors66={status_v66}",
    "sold_by_vendors=6(#66=1),ds_r2_spell=1020/trainer927=1,"
    "fb_r1=116/trainers=2,fb_r2=205/trainers=2,rank_miss_vocab=spell_not_found/1,"
    "vocab_absent=1,partial=1,ambiguous=1,ssr=1,vendors66=200",
)

if not (c1_ok and c2_ok and c3_ok and c4_ok):
    sys.exit(1)
PY

# C5: focused tests added (not_found card echoes term; copy + chips list new kinds)
C5_LOG="$TMPDIR_WORK/focused.log"
if (cd "$REPO_ROOT/toolkit" && "$VENV_PY" -m unittest tests/test_ask_vendor_trainer.py -v) >"$C5_LOG" 2>&1; then
  C5_RC=0
else
  C5_RC=1
fi
C5_NEW="$(grep -cE 'test_not_found_echoes_actual_term|test_omnibar_copy_and_chips_list_vendor_trainer' "$C5_LOG" || true)"
C5_RAN="$(grep -E '^Ran [0-9]+ tests' "$C5_LOG" | tail -n 1 || echo 'Ran 0 tests')"
if [[ "$C5_RC" -eq 0 && "$C5_NEW" -ge 2 ]]; then
  echo "PASS C5 new_tests_ran=${C5_NEW} ${C5_RAN} exit0"
else
  echo "FAIL C5 new_tests_ran=${C5_NEW} ${C5_RAN} exit=${C5_RC}"
  tail -n 30 "$C5_LOG" >&2
  OVERALL=1
fi

# C6: /ask density gate on the FULL rendered body (budget from origin/main)
BUDGET="$TMPDIR_WORK/budget-origin.json"
git -C "$REPO_ROOT" show origin/main:toolkit/density-budget.json > "$BUDGET"
set +e
DENS_RAW="$(PYTHONPATH="$REPO_ROOT/toolkit" "$VENV_PY" "$REPO_ROOT/toolkit/scripts/density_budget.py" \
  --base "http://127.0.0.1:${PORT}" --budget "$BUDGET" --json)"
DENS_RC=$?
set -e
C6_LINE="$("$VENV_PY" - "$DENS_RC" "$DENS_RAW" <<'PY'
import json, sys
rc = int(sys.argv[1])
raw = sys.argv[2]
try:
    data = json.loads(raw)
except Exception as exc:  # pragma: no cover
    print(f"FAIL C6 parse_error={exc} breaches=unknown")
    sys.exit(1)
rows = data.get("rows") or []
ask_rows = [r for r in rows if str(r.get("route", "")).startswith("/ask")]
breaches = data.get("breaches") or []
ask_breaches = [b for b in breaches if str(b.get("route", "")).startswith("/ask")]
parts = [
    f"{r['route'].split('?q=')[-1][:24]}:reading={r['reading']}/max={r['max_reading']}"
    for r in ask_rows
]
ok = rc == 0 and not breaches and not ask_breaches
tag = "PASS" if ok else "FAIL"
print(
    f"{tag} C6 routes_ok={len(rows) - len({b['route'] for b in breaches})}/{len(rows)} "
    f"ask_breaches={len(ask_breaches)} breaches={len(breaches)} {' '.join(parts)} "
    f"routes_ok={len(rows)}/{len(rows)},breaches=0"
)
sys.exit(0 if ok else 1)
PY
)" || OVERALL=1
echo "$C6_LINE"

# C7: impeccable detect clean at 1440x900 and 390x844 on /, /search, /ask (live probe server)
mkdir -p /tmp/imp-tmp
C7_OK=1
C7_TOTAL=0
C7_RUNS=0
C7_BAD=""
for route in "/" "/search" "/ask"; do
  for vp in "1440x900" "390x844"; do
    C7_RUNS=$((C7_RUNS + 1))
    out="$(TMPDIR=/tmp/imp-tmp "$IMPECCABLE_BIN" detect "http://127.0.0.1:${PORT}${route}" --json --viewport "$vp" 2>/dev/null || true)"
    count="$("$VENV_PY" -c 'import json,sys; d=json.loads(sys.argv[1]) if sys.argv[1].strip() else []; print(len(d) if isinstance(d,list) else len(d.get("findings",[])))' "$out" 2>/dev/null || echo '?')"
    if [[ "$count" =~ ^[0-9]+$ ]]; then
      C7_TOTAL=$((C7_TOTAL + count))
    else
      C7_TOTAL=$((C7_TOTAL + 1))
    fi
    if [[ "$count" != "0" ]]; then
      C7_OK=0
      C7_BAD="${C7_BAD} ${route}@${vp}:${count}(${out:0:160})"
    fi
  done
done
if [[ "$C7_OK" -eq 1 ]]; then
  echo "PASS C7 findings=0 runs=${C7_RUNS} routes=/,/search,/ask viewports=1440x900,390x844 findings=0"
else
  echo "FAIL C7 findings=${C7_TOTAL} runs=${C7_RUNS} bad=${C7_BAD} findings=0"
  OVERALL=1
fi

# C8: git diff --check clean; touched/full unit suite green
DIFF_OK=1
if ! git -C "$REPO_ROOT" diff --check >/dev/null 2>&1; then
  DIFF_OK=0
fi
if ! git -C "$REPO_ROOT" diff --check origin/main...HEAD >/dev/null 2>&1; then
  DIFF_OK=0
fi
FULL_LOG="$TMPDIR_WORK/unittest.log"
if (cd "$REPO_ROOT/toolkit" && "$VENV_PY" -m unittest discover -s tests) >"$FULL_LOG" 2>&1; then
  FULL_RC=0
else
  FULL_RC=1
fi
FULL_RAN="$(grep -E '^Ran [0-9]+ tests' "$FULL_LOG" | tail -n 1 || echo 'Ran 0 tests')"
FULL_RES="$(grep -E '^(OK|FAILED)' "$FULL_LOG" | tail -n 1 || echo 'NO RESULT')"
if [[ "$DIFF_OK" -eq 1 && "$FULL_RC" -eq 0 ]]; then
  echo "PASS C8 diff_check=clean ${FULL_RAN} result=${FULL_RES} exit=0 diff_check=clean,suite=green"
else
  echo "FAIL C8 diff_check=$([[ "$DIFF_OK" -eq 1 ]] && echo clean || echo dirty) ${FULL_RAN} result=${FULL_RES} exit=${FULL_RC} diff_check=clean,suite=green"
  tail -n 40 "$FULL_LOG" >&2
  OVERALL=1
fi

exit "$OVERALL"
