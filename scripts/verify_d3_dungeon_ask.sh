#!/usr/bin/env bash
# verify_d3_dungeon_ask.sh — D3 explicit-cue dungeon Ask intents (#274).
#
# Probes live HTTP GET receipts (/api/v1/ask JSON and /ask SSR HTML, no JS
# required) for dungeon.bosses, dungeon.entrance, and dungeon.overview on
# explicit dungeon cues, mixed provenance pins (annot:cjber 1.60.1.71542 vs
# client 1.60.1.71619), Rhahk'Zor no-NPC-match honesty, 7 derived labels,
# zone_not_recorded (never Westfall), and unchanged controls:
#   - Tell me about Deadmines            -> item.fact Deadmines Cleaver (1927)
#   - what level is the Deadmines?       -> dungeon.level (Deadmines: level 17–26)
#   - what level should I be for Uldaman? -> dungeon.level (41–51, budget route)
#   - where is Westfall                  -> map_locate (generic place lookup)
#   - quests in Duskwood                 -> area (zone quests control)
#   - chain for quest 135 / prereqs for quest 135 -> quest.fact fall-through
#
# By default builds ./head/cmd/notthott and serves it on a spare 127.0.0.1
# port against oracle_v2_2b1030a5 (production is never restarted or touched).
# Set BASE_URL to probe an already-running deployment instead, or
# NOTTHOTT_DSN to override the DSN.
set -euo pipefail

REPO_ROOT="$(git rev-parse --show-toplevel)"
DSN="${NOTTHOTT_DSN:-dbname=oracle_v2_2b1030a5 user=notthott host=/var/run/postgresql}"
TMP_WORK="$(mktemp -d "${TMPDIR:-/tmp}/verify-d3-dungeon.XXXXXX")"
SERVER_PID=""

cleanup() {
  if [[ -n "$SERVER_PID" ]]; then
    kill "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -rf "$TMP_WORK"
}
trap cleanup EXIT

if [[ -z "${BASE_URL:-}" ]]; then
  BIN="$TMP_WORK/notthott-go"
  (cd "$REPO_ROOT/head" && go build -o "$BIN" ./cmd/notthott)
  PORT="$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')"
  EXTRA=()
  [[ -d /home/ian/notthott-icons ]] && EXTRA+=(--icons-dir /home/ian/notthott-icons)
  [[ -d /home/ian/notthott-maps/zone/art ]] && EXTRA+=(--map-art-dir /home/ian/notthott-maps/zone/art)
  [[ -d /home/ian/notthott-artifacts/models-71542 ]] && EXTRA+=(--models-dir /home/ian/notthott-artifacts/models-71542)
  "$BIN" serve --addr "127.0.0.1:${PORT}" --dsn "$DSN" "${EXTRA[@]}" >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!
  export BASE_URL="http://127.0.0.1:${PORT}"
  for _ in $(seq 1 80); do
    if curl -sf "$BASE_URL/api/v1/manifest" >/dev/null 2>&1; then
      break
    fi
    sleep 0.25
  done
fi

python3 - "$BASE_URL" <<'PY'
import json
import sys
import urllib.parse
import urllib.request

base = sys.argv[1].rstrip("/")

def get_json(path):
    with urllib.request.urlopen(base + path, timeout=20) as r:
        return json.loads(r.read().decode("utf-8"))

def get_text(path):
    with urllib.request.urlopen(base + path, timeout=20) as r:
        return r.read().decode("utf-8")

def ask(q):
    return get_json("/api/v1/ask?q=" + urllib.parse.quote_plus(q))

def ask_html(q):
    return get_text("/ask?q=" + urllib.parse.quote_plus(q))

checks = 0
def check(cond, msg):
    global checks
    checks += 1
    if not cond:
        print("FAIL:", msg)
        sys.exit(1)

want_order = ["Rhahk'Zor", "Sneed", "Miner Johnson", "Gilnid", "Captain Greenskin", "Mr. Smite", "Cookie", "Edwin VanCleef"]

# 1. Positive bosses queries (explicit cues).
for q in ["what bosses are in Deadmines?", "who are the bosses in Deadmines?", "bosses in Deadmines"]:
    d = ask(q)
    check(d["status"] == "answered" and d["intent"] == "dungeon.bosses", f"{q} -> {d['status']}/{d['intent']}")
    v = d.get("view") or {}
    check(v.get("kind") == "dungeon_bosses", f"{q} view.kind={v.get('kind')}")
    rows = v.get("rows") or []
    check([r.get("name") for r in rows] == want_order, f"{q} encounter order/names: {[r.get('name') for r in rows]}")
    derived = [r for r in rows if r.get("match") == "derived_name_match" and r.get("derived") is True]
    check(len(derived) == 7, f"{q} derived count={len(derived)}, want 7")
    for r in derived:
        check(r.get("boss_npc_id") and str(r.get("npc_href", "")).startswith("/npcs/"), f"derived row missing NPC link: {r}")
    rh = rows[0]
    check(rh["name"] == "Rhahk'Zor" and rh.get("encounter_id") == 2741, f"Rhahk'Zor row: {rh}")
    check(rh.get("boss_npc_id") is None and not rh.get("npc_href") and "no NPC match" in rh.get("note", ""), f"Rhahk'Zor must have explicit no-NPC-match note and no NPC link: {rh}")
    check(d.get("trace") and len(d.get("trace", [])) > 0 and d.get("provenance"), f"{q} missing trace/provenance")

bosses_html = ask_html("what bosses are in Deadmines?")
check('dungeon.bosses' in bosses_html and 'badge-success' in bosses_html, "bosses HTML not answered dungeon.bosses")
for href, name in [("/npcs/643", "Sneed"), ("/npcs/639", "Edwin VanCleef"), ("/npcs/645", "Cookie")]:
    check(f'<a href="{href}">[{name}]</a>' in bosses_html, f"bosses HTML missing [{name}] bracket link")
check("derived name match" in bosses_html and "no NPC match recorded" in bosses_html, "bosses HTML missing derived/no-NPC-match labels")
check('Rhahk&#39;Zor</a>' not in bosses_html and "Rhahk'Zor</a>" not in bosses_html, "Rhahk'Zor rendered with a fake link")

# 2. Positive entrance queries — must beat step-7 map_locate place_not_found.
for q in ["where is the entrance to Deadmines?", "entrance to Deadmines"]:
    d = ask(q)
    check(d["status"] == "answered" and d["intent"] == "dungeon.entrance", f"{q} -> {d['status']}/{d['intent']} (must not be map_locate place_not_found)")
    v = d.get("view") or {}
    check(v.get("kind") == "dungeon_entrance", f"{q} view.kind={v.get('kind')}")
    rows = v.get("rows") or [{}]
    r0 = rows[0]
    check(r0.get("ui_map") == 1436 and abs(r0.get("x", 0) - 0.382) < 1e-9 and abs(r0.get("y", 0) - 0.775) < 1e-9, f"{q} coords={r0}")
    check(abs(r0.get("x_percent", 0) - 38.2) < 1e-9 and abs(r0.get("y_percent", 0) - 77.5) < 1e-9, f"{q} percent coords={r0}")
    check("38.2" in d["main"] and "77.5" in d["main"] and "1436" in d["main"], f"{q} main missing coords: {d['main']}")
    gaps = [g.get("code") for g in v.get("gaps", [])]
    check("zone_not_recorded" in gaps and r0.get("zone_name") is None and r0.get("zone_status") == "zone_not_recorded", f"{q} zone gap missing: {gaps} {r0}")
    layers = d.get("layers") or []
    prov = " ".join(d.get("provenance") or [])
    cj = [l for l in layers if l.get("layer") == "annot:cjber" and l.get("build") == "1.60.1.71542"]
    cl = [l for l in layers if l.get("layer") == "client" and l.get("build") == "1.60.1.71619"]
    check(len(cj) == 1 and len(cl) >= 1, f"{q} mixed layers missing: {layers}")
    check(cj[0].get("source") == "cjber/tweaks-forever", f"{q} annot:cjber source={cj[0]}")
    check("annot:cjber (1.60.1.71542)" in prov and "client (1.60.1.71619)" in prov, f"{q} provenance strings: {prov}")
    check("zone_not_recorded" in (d.get("body") or "") or any("zone_not_recorded" in t for t in d.get("trace", [])), f"{q} body/trace must state zone_not_recorded")
    check("Westfall" not in json.dumps(d), f"{q} response asserts Westfall")

ent_html = ask_html("where is the entrance to Deadmines?")
for needle in ["dungeon.entrance", "1436", "38.2", "77.5", "annot:cjber", "1.60.1.71542", "client", "1.60.1.71619", "zone_not_recorded", "<table", "<svg"]:
    check(needle in ent_html, f"entrance HTML missing {needle!r}")
check("Westfall" not in ent_html, "entrance HTML asserts Westfall")

# 3. Positive overview queries (explicit 'dungeon' cue only).
for q in ["dungeon Deadmines", "Tell me about dungeon Deadmines"]:
    d = ask(q)
    check(d["status"] == "answered" and d["intent"] == "dungeon.overview", f"{q} -> {d['status']}/{d['intent']}")
    check(any(t == "dungeon · 36" for t in d.get("trace", [])) and (d.get("view") or {}).get("kind") == "dungeon_overview", f"{q} entity trace/view mismatch: {d.get('trace')}")
    r0 = (d["view"]["rows"] or [{}])[0]
    check(r0.get("derived_match_count") == 7 and r0.get("no_npc_match_count") == 1 and r0.get("zone_status") == "zone_not_recorded", f"{q} overview summary fields: {r0}")

# 4. Unknown explicit dungeon target reports honestly.
d = ask("bosses in Atlantis")
check(d["status"] == "not_found" and d["intent"] == "dungeon.bosses" and d.get("reason") == "dungeon_not_found", f"bosses in Atlantis -> {d['status']}/{d['intent']}/{d.get('reason')}")

# 5. Unchanged negative/positive controls.
d = ask("Tell me about Deadmines")
check(d["status"] == "answered" and d["intent"] == "item.fact" and d["main"].startswith("Deadmines Cleaver") and any(t == "item · 1927" for t in d["trace"]), f"bare-name control changed: {d['status']}/{d['intent']}/{d['main']}")

d = ask("what level is the Deadmines?")
check(d["status"] == "answered" and d["intent"] == "dungeon.level" and d["main"] == "Deadmines: level 17–26", f"Deadmines level control changed: {d['main']}")

d = ask("what level should I be for Uldaman?")
check(d["status"] == "answered" and d["intent"] == "dungeon.level" and d["main"] == "Uldaman: level 41–51", f"Uldaman level control changed: {d['main']}")

d = ask("where is Westfall")
check(d["intent"] == "map_locate", f"generic place lookup intent changed: {d['intent']}")

d = ask("quests in Duskwood")
check(d["status"] == "answered" and d["intent"] == "area", f"zone quests control changed: {d['status']}/{d['intent']}")

for q in ["chain for quest 135", "prereqs for quest 135"]:
    d = ask(q)
    check(d["status"] == "answered" and d["intent"] == "quest.fact" and any(t == "quest · 135" for t in d["trace"]), f"chain fall-through changed for {q}: {d['status']}/{d['intent']}")

print(f"PASS verify_d3_dungeon_ask checks={checks} all green (base_url={base})")
PY
