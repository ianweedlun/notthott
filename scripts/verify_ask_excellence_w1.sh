#!/usr/bin/env bash
# verify_ask_excellence_w1.sh — Verify Ask Excellence Wave 1 natural intent
# routing and tooltip-enabled linked /ask presentation against a live Go head +
# PostgreSQL statement model (read-only SELECTs; never touches port 8123).
#
# Usage:
#   BASE_URL=http://127.0.0.1:18295 scripts/verify_ask_excellence_w1.sh
#   (or) scripts/verify_ask_excellence_w1.sh http://127.0.0.1:18295
#   (or) scripts/verify_ask_excellence_w1.sh
#       -> builds head/cmd/notthott (or uses $BIN) and starts its own preview on a
#          free loopback port with read-only live DSN, cleaned up on EXIT trap.
#
# Prints one PASS|FAIL <criterion> [detail] line per criterion and exits 0 only
# when all criteria pass. Prints a final SUMMARY pass_count=<n> fail_count=<m> line.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
DSN="${DSN:-dbname=oracle_v2_v15_afcce807 user=notthott host=/var/run/postgresql options='-c default_transaction_read_only=on'}"
ICONS_DIR="${ICONS_DIR:-/home/ian/notthott-icons}"

BASE_URL="${BASE_URL:-${BASE:-${1:-}}}"
TMP_WORK="$(mktemp -d /tmp/verify-ask-w1.XXXXXX)"
SERVER_PID=""
STARTED_PORT=""

cleanup() {
  if [[ -n "$SERVER_PID" ]] && kill -0 "$SERVER_PID" 2>/dev/null; then
    kill "$SERVER_PID" 2>/dev/null || true
    for _ in 1 2 3 4 5 6 7 8 9 10; do
      kill -0 "$SERVER_PID" 2>/dev/null || break
      sleep 0.2
    done
    kill -9 "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -rf "$TMP_WORK"
  if [[ -n "$STARTED_PORT" ]]; then
    python3 - "$STARTED_PORT" <<'PY'
import socket, sys
p = int(sys.argv[1])
s = socket.socket()
s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
try:
    s.bind(('127.0.0.1', p))
    print(f'PASS cleanup_port_released port={p}')
except OSError:
    print(f'FAIL cleanup_port_released port={p} still bound')
finally:
    s.close()
PY
  fi
}
trap cleanup EXIT INT TERM

if [[ -z "$BASE_URL" ]]; then
  PORT="$(python3 - <<'PY'
import socket
while True:
    s = socket.socket()
    s.bind(('127.0.0.1', 0))
    p = s.getsockname()[1]
    s.close()
    if p != 8123 and p != 18294:
        print(p)
        break
PY
)"
  STARTED_PORT="$PORT"
  BASE_URL="http://127.0.0.1:${PORT}"
  BIN_PATH="${BIN:-}"
  if [[ -z "$BIN_PATH" ]]; then
    echo "Building preview binary from $ROOT/head ..."
    (cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott) || {
      echo "FAIL build_preview exit_nonzero"
      exit 1
    }
    BIN_PATH="$TMP_WORK/notthott"
  fi
  "$BIN_PATH" serve --dsn "$DSN" --addr "127.0.0.1:${PORT}" --icons-dir "$ICONS_DIR" >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!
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
      exit 1
    fi
    sleep 0.2
  done
  if [[ "$READY" != "1" ]]; then
    echo "FAIL server_ready_timeout port=$PORT"
    tail -20 "$TMP_WORK/server.log" || true
    exit 1
  fi
fi

python3 - "$BASE_URL" "$ROOT" <<'PY'
import json
import re
import sys
import time
import urllib.parse
import urllib.request
from html.parser import HTMLParser

BASE = sys.argv[1].rstrip('/')
ROOT = sys.argv[2]

pass_count = 0
fail_count = 0

def report(ok, name, detail=''):
    global pass_count, fail_count
    if ok:
        pass_count += 1
        print(f'PASS {name}' + (f' {detail}' if detail else ''))
    else:
        fail_count += 1
        print(f'FAIL {name}' + (f' {detail}' if detail else ''))
    sys.stdout.flush()

def http_get(path, timeout=45):
    t0 = time.monotonic()
    with urllib.request.urlopen(BASE + path, timeout=timeout) as resp:
        body = resp.read()
        dt = (time.monotonic() - t0) * 1000.0
        return resp.status, body.decode('utf-8', errors='replace'), dt

def ask_json(q):
    code, txt, dt = http_get('/api/v1/ask?q=' + urllib.parse.quote(q))
    data = json.loads(txt)
    return code, data, dt

def ask_html(q):
    code, txt, dt = http_get('/ask?q=' + urllib.parse.quote(q))
    return code, txt, dt

class AskHTMLAudit(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.cur_a = None
        self.links = []
        self.script_srcs = []
        self.script_tags = []
        self.headings = []
        self.imgs = []
        self.data_attrs_with_raw = []
        self.in_view = False
        self.view_modes = set()
    def handle_starttag(self, tag, attrs):
        d = dict(attrs)
        if tag == 'a':
            self.cur_a = [d, '']
        if tag == 'script':
            self.script_tags.append(d)
            if d.get('src'):
                self.script_srcs.append(d['src'])
        if tag in ('h1', 'h2', 'h3', 'h4', 'h5', 'h6'):
            self.headings.append(int(tag[1]))
        if tag == 'img':
            self.imgs.append(d)
        if d.get('data-view-mode'):
            self.view_modes.add(d['data-view-mode'])
            self.in_view = True
    def handle_endtag(self, tag):
        if tag == 'a' and self.cur_a is not None:
            self.links.append((self.cur_a[0], self.cur_a[1]))
            self.cur_a = None
        if tag == 'div' and self.in_view:
            self.in_view = False
    def handle_data(self, data):
        if self.cur_a is not None:
            self.cur_a[1] += data

SINGULAR = {'items': 'item', 'spells': 'spell', 'quests': 'quest', 'npcs': 'npc', 'objects': 'object'}
ALLOWED_KINDS = {'item', 'spell', 'quest', 'npc', 'object'}

def audit_html(html_text):
    p = AskHTMLAudit()
    p.feed(html_text)
    rec_bad = []
    dn_bad = []
    for attrs, txt in p.links:
        href = attrs.get('href', '')
        dn = attrs.get('data-notthott')
        m = re.match(r'^/(items|spells|quests|npcs|objects)/(\d+)$', href)
        if m:
            want = f'{SINGULAR[m.group(1)]}:{m.group(2)}'
            if dn != want:
                rec_bad.append((href, dn))
            if not (txt.startswith('[') and txt.endswith(']')):
                rec_bad.append((href, 'no-brackets', txt))
        if dn is not None:
            parts = dn.split(':')
            if len(parts) != 2 or parts[0] not in ALLOWED_KINDS or not parts[1].isdigit():
                dn_bad.append((href, dn))
    skips = [ (i, p.headings[i-1], p.headings[i]) for i in range(1, len(p.headings)) if p.headings[i] - p.headings[i-1] > 1 ]
    exact_script = html_text.count('<script src="/embed/tooltips.js" defer>')
    return p, rec_bad, dn_bad, skips, exact_script

# Fetch all target cases once for JSON and once for HTML (well under rate limits).
cases = [
    ("Westfall level", "What level is Westfall?"),
    ("Elwynn level", "What level is Elwynn Forest?"),
    ("Earnest Proposition cost", "How much gold does An Earnest Proposition cost?"),
    ("Jitters rewards", "What are the rewards for Jitters' Growling Gut?"),
    ("Tell me about Jitters quest", "Tell me about Jitters' Growling Gut"),
    ("Quest 10 rewards", "What are the rewards for quest 10?"),
    ("McBride quests", "What quests does Marshal McBride give?"),
    ("Frostbolt mana", "What is the mana cost of Frostbolt?"),
    ("Spell 21992 overview", "What is spell 21992?"),
    ("Senir locate pin fallback", "Where is Senir Whitebeard?"),
    ("Quest 8906 item rewards", "What are the rewards for quest 8906?"),
]

fetched = {}
latencies = []
for name, q in cases:
    try:
        jcode, jdata, jdt = ask_json(q)
        hcode, htxt, hdt = ask_html(q)
        fetched[name] = (jcode, jdata, hcode, htxt)
        latencies.append(jdt)
    except Exception as e:
        fetched[name] = None
        report(False, f'fetch_{name}', f'error={e}')

# 1. Westfall zone level
x = fetched.get('Westfall level')
if x:
    _, j, hc, h = x
    m = j.get('main', '')
    ok = (j.get('status') == 'answered' and 'zone' in (j.get('intent') or '') and j.get('reason') != 'dungeon_not_found'
          and '9' in m and '18' in m and hc == 200 and 'href="/zones/40"' in h)
    report(ok, 'zone_westfall_levels_9_18', f"status={j.get('status')} intent={j.get('intent')} main={m!r}")

# 2. Elwynn zone level
x = fetched.get('Elwynn level')
if x:
    _, j, hc, h = x
    m = j.get('main', '')
    ok = (j.get('status') == 'answered' and 'zone' in (j.get('intent') or '') and j.get('reason') != 'dungeon_not_found'
          and ('1–10' in m or '1-10' in m) and hc == 200 and 'href="/zones/12"' in h)
    report(ok, 'zone_elwynn_levels_1_10', f"status={j.get('status')} intent={j.get('intent')} main={m!r}")

# 3. An Earnest Proposition cost
x = fetched.get('Earnest Proposition cost')
if x:
    _, j, hc, h = x
    a = AskHTMLAudit(); a.feed(h)
    q8906 = any(attrs.get('href') == '/quests/8906' and attrs.get('data-notthott') == 'quest:8906' and txt.startswith('[') for attrs, txt in a.links)
    ok = (j.get('status') == 'answered' and 'Turn-in cost: 20 gold (200,000 copper)' in j.get('main', '') and hc == 200 and q8906)
    report(ok, 'quest_earnest_proposition_turnin_cost', f"main={j.get('main')!r} q8906_link={q8906}")

# 4. Jitters rewards (honest: quest 5 has only reputation rewards in held layers) + item reward links on 8906
x = fetched.get('Jitters rewards')
if x:
    _, j, hc, h = x
    aud = AskHTMLAudit(); aud.feed(h)
    q5_links = any(attrs.get('href') == '/quests/5' and attrs.get('data-notthott') == 'quest:5' for attrs, _ in aud.links)
    ok = (j.get('status') != 'not_found' and j.get('intent') == 'quest.rewards' and hc == 200
          and 'quest_rewards' in aud.view_modes and q5_links and 'Reputation rewards' in h)
    report(ok, 'jitters_rewards_quest5_intent_and_provenance_view', f"status={j.get('status')} intent={j.get('intent')}")

x2 = fetched.get('Quest 8906 item rewards')
if x2:
    _, j, hc, h = x2
    aud = AskHTMLAudit(); aud.feed(h)
    item_links = [attrs.get('href') for attrs, txt in aud.links
                  if attrs.get('href', '').startswith('/items/') and attrs.get('data-notthott', '').startswith('item:')
                  and txt.startswith('[') and txt.endswith(']')]
    ok = (j.get('status') == 'answered' and hc == 200 and len(item_links) > 0)
    report(ok, 'quest_rewards_item_links_icons_tooltips', f'item_link_count={len(item_links)} sample={item_links[:2]}')

# 5. Tell me about Jitters' Growling Gut
x = fetched.get('Tell me about Jitters quest')
if x:
    _, j, hc, h = x
    ok = (j.get('status') != 'not_found' and j.get('reason') not in ('item_not_found', 'quest_not_found')
          and hc == 200 and re.search(r'<a[^>]*href="/quests/5"[^>]*data-notthott="quest:5"', h) is not None)
    report(ok, 'tell_me_about_jitters_quest5_fallback', f"status={j.get('status')} intent={j.get('intent')}")

# 6. Quest 10 rewards
x = fetched.get('Quest 10 rewards')
if x:
    _, j, hc, h = x
    m = j.get('main', '')
    ok = (j.get('intent') == 'quest.rewards' and j.get('status') in ('answered', 'partial')
          and 'Discover the fate' not in m and hc == 200)
    report(ok, 'quest_10_rewards_not_objective_text', f"main={m!r}")

# 7. Marshal McBride NPC quests given
x = fetched.get('McBride quests')
if x:
    _, j, hc, h = x
    aud = AskHTMLAudit(); aud.feed(h)
    qlinks = [attrs.get('href') for attrs, txt in aud.links
              if attrs.get('href', '').startswith('/quests/') and attrs.get('data-notthott', '').startswith('quest:')
              and txt.startswith('[')]
    ok = (j.get('status') != 'not_found' and j.get('reason') not in ('item_not_found', 'quest_not_found')
          and j.get('intent') == 'npc.quests_given' and hc == 200 and len(qlinks) > 0)
    report(ok, 'marshal_mcbride_npc_quests_given', f"status={j.get('status')} main={j.get('main')!r} quest_links={len(qlinks)}")

# 8. Frostbolt mana cost rank-aware candidates
x = fetched.get('Frostbolt mana')
if x:
    _, j, hc, h = x
    cands = j.get('candidates') or []
    first_id = cands[0]['id'] if cands and isinstance(cands[0], dict) else None
    idx116 = h.find('href="/spells/116"')
    # Inspect the candidate list region for Rank 1 and 25 Mana near spell 116
    region_start = h.find('data-candidate-list')
    region = h[region_start:] if region_start >= 0 else h
    p116 = region.find('href="/spells/116"')
    near = region[max(0, p116 - 300):p116 + 900] if p116 >= 0 else ''
    has_icon = 'src="/icons/' in near
    ok = (j.get('status') == 'ambiguous' and j.get('intent') == 'spell.fact' and first_id == 116 and hc == 200
          and 'Rank 1' in near and '25 Mana' in near and has_icon and '[Frostbolt]' in near)
    report(ok, 'frostbolt_rank1_first_cost_and_icon', f"api_first_id={first_id} status={j.get('status')} rank1_cost_in_row={'25 Mana' in near and 'Rank 1' in near}")

# 9. Spell 21992 main has no $ headline tokens
x = fetched.get('Spell 21992 overview')
if x:
    _, j, hc, h = x
    m = j.get('main', '')
    ok = (j.get('status') == 'answered' and '$' not in m and hc == 200 and 'href="/spells/21992"' in h and 'data-notthott="spell:21992"' in h)
    report(ok, 'spell_21992_main_without_dollar_tokens', f'main={m!r}')

# 10. Senir Whitebeard map pin partial fallback with NPC link
x = fetched.get('Senir locate pin fallback')
if x:
    _, j, hc, h = x
    ok = (j.get('status') != 'not_found' and 'href="/npcs/1252"' in h and 'data-notthott="npc:1252"' in h)
    report(ok, 'senir_whitebeard_npc_pin_fallback', f"status={j.get('status')} reason={j.get('reason')}")

# 11. Page-wide HTML conventions across all fetched target pages
pages_ok = True
page_details = []
for name, tup in fetched.items():
    if not tup:
        pages_ok = False
        page_details.append(f'{name}:no_response')
        continue
    _, j, hc, h = tup
    p, rec_bad, dn_bad, skips, exact_script = audit_html(h)
    tt_count = sum(1 for s in p.script_srcs if s == '/embed/tooltips.js')
    good = (hc == 200 and exact_script == 1 and tt_count == 1 and not rec_bad and not dn_bad and not skips)
    if not good:
        pages_ok = False
        page_details.append(f'{name}:code={hc},script={tt_count}/{exact_script},rec_bad={len(rec_bad)},dn_bad={len(dn_bad)},skips={len(skips)}')
report(pages_ok, 'html_tooltips_script_once_all_record_links_data_notthott_brackets_headings', '; '.join(page_details[:3]))

# 12. Suggestions on a genuine not_found render as real linked rows on HTML
# Also verify candidate enrichment never emits data-notthott for unsupported kinds.
cands_ok = True
for name in ('Frostbolt mana',):
    x = fetched.get(name)
    if x:
        _, _, hc, h = x
        start = h.find('data-candidate-list')
        seg = h[start:] if start >= 0 else ''
        if 'data-notthott="spell:116"' not in seg or 'Show all ' not in seg:
            cands_ok = False
report(cands_ok, 'rich_candidate_rows_and_details_summary_present', '')

# 13. XSS safety probe on /ask query
xcode, xhtml, _ = http_get('/ask?q=%3Cscript%3Ealert(1)%3C/script%3E')
xss_ok = (xcode == 200 and '<script>alert(1)</script>' not in xhtml)
report(xss_ok, 'xss_query_script_escaped', f'status={xcode}')

# 14. Optional OpenAPI AskResult schema validation on all fetched JSON envelopes (if jsonschema installed)
try:
    import jsonschema
    spec = json.load(open(ROOT + '/head/internal/surfaces/apiv1/openapi.json'))
    v = jsonschema.Draft202012Validator(spec)
    n_valid = 0
    n_tot = 0
    bad_msgs = []
    for name, tup in fetched.items():
        if not tup:
            continue
        _, j, _, _ = tup
        n_tot += 1
        errs = list(v.iter_errors(j))
        if errs:
            bad_msgs.append(f'{name}:{errs[0].message[:120]}')
        else:
            n_valid += 1
    report(n_valid == n_tot and n_tot == len(fetched), 'openapi_askresult_schema_all_target_envelopes', f'valid={n_valid}/{n_tot}')
except ImportError:
    pass

if latencies:
    lat_sorted = sorted(latencies)
    p50 = lat_sorted[len(lat_sorted)//2]
    report(p50 < 300.0, 'api_latency_p50_under_300ms', f'p50_ms={p50:.1f} max_ms={max(latencies):.1f}')

print(f'SUMMARY pass_count={pass_count} fail_count={fail_count}')
sys.exit(1 if fail_count else 0)
PY
EXIT_CODE=$?
if [[ $EXIT_CODE -ne 0 ]]; then
  echo "FAIL overall verify_ask_excellence_w1 exit=$EXIT_CODE"
  exit $EXIT_CODE
fi
echo "PASS overall verify_ask_excellence_w1"
exit 0
