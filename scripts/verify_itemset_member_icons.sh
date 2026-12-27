#!/usr/bin/env bash
# verify_itemset_member_icons.sh — Verify item-set member list item icons (icon_id sidecar) + hover tooltips.
#
# Env:
#   PORT          loopback preview port (default 18907; any free loopback port in
#                 1024..65535 except 8123; port 8123 production is always refused)
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset). Always forced read-only
#                 via PGOPTIONS='-c default_transaction_read_only=on' and DSN options.
#   EXTERNAL_BASE optional e.g. http://127.0.0.1:8123 — read-only HTTP GET-only probe
#                 mode against an already-running server (no build, no preview spawn,
#                 no non-GET HTTP requests). Intended for pre-fix sabotage runs against
#                 production :8123 (GET only; production is never restarted or written).
#
# Self-start mode builds ./cmd/notthott into a mktemp dir outside the worktree, serves
# on 127.0.0.1:$PORT (1024..65535 except 8123) against oracle_v2_b1_prod_02a730c3 read-only,
# checks 5 item-set pages (201, 1577, 1576, plus 2 sets with >=4 members from SQL),
# cross-checks every rendered member-item-icon <img> against SQL v_field_provenance icon_id,
# verifies HTTP 200 on every referenced /icons/<id>.png, checks data-notthott="item:<id>" on
# all member links, preserves [(name not available)] on 1577, checks <script src="/embed/tooltips.js" defer> == 1,
# runs Playwright DOM + naturalWidth + hover tooltip checks at 1440x900 and 390x844,
# trap-kills its preview PID and confirms the port is free. Inline python only
# (PYTHONDONTWRITEBYTECODE=1, no .py files created). Prints PASS|FAIL lines then
# SUMMARY pass_count=N fail_count=M.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-18907}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"

export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

if [[ "$PORT" == "8123" ]]; then
  echo "FAIL refused_port_range port=$PORT (production port 8123 is never used by this script)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

TMP_WORK="$(mktemp -d /tmp/verify-itemset-member-icons.XXXXXX)"
SERVER_PID=""
P_COUNT=0
F_COUNT=1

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

if [[ -n "$EXTERNAL_BASE" ]]; then
  BASE_URL="${EXTERNAL_BASE%/}"
  echo "Using EXTERNAL_BASE=$BASE_URL in read-only GET-only mode (no preview started)"
else
  PORT_NUM=$((PORT))
  if ! [[ "$PORT_NUM" =~ ^[0-9]+$ ]] || [ "$PORT_NUM" -lt 1024 ] || [ "$PORT_NUM" -gt 65535 ] || [ "$PORT_NUM" -eq 8123 ]; then
    echo "FAIL refused_port_range port=$PORT (allowed integer 1024-65535 except 8123)"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi
  if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT}$"; then
    echo "FAIL port_already_in_use port=$PORT"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi

  BASE_URL="http://127.0.0.1:${PORT}"
  echo "Building preview binary from $ROOT/head ..."
  if ! (cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott); then
    echo "FAIL build_preview exit_nonzero"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi

  PGOPTIONS='-c default_transaction_read_only=on' "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT}" \
    --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!

  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/item-sets/201" 2>/dev/null || true)"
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
fi

python3 - "$BASE_URL" "$DSN_RO" "$TMP_WORK" "$TMP_WORK/result.json" <<'PY'
import glob
import html.parser
import json
import os
import re
import subprocess
import sys
import urllib.error
import urllib.request

BASE = sys.argv[1].rstrip("/")
DSN = sys.argv[2]
TMP_WORK = sys.argv[3]
RESULT_FILE = sys.argv[4]

pass_count = 0
fail_count = 0


def report(ok, name, detail=""):
    global pass_count, fail_count
    detail = str(detail).replace("\n", " ")
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""))
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""))


def fetch_bytes(path):
    try:
        req = urllib.request.Request(BASE + path, method="GET")
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.status, r.read()
    except urllib.error.HTTPError as e:
        return e.code, e.read()
    except Exception as e:
        return 0, str(e).encode("utf-8", errors="replace")


def fetch(path):
    code, raw = fetch_bytes(path)
    return code, raw.decode("utf-8", errors="replace")


def sql_rows(query):
    r = subprocess.run(
        ["psql", "-X", "-q", "-At", DSN, "-c", query],
        env=dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on"),
        capture_output=True, text=True, timeout=60,
    )
    if r.returncode != 0:
        raise RuntimeError(f"psql failed: {r.stderr[:400]}")
    return [json.loads(line) for line in r.stdout.splitlines() if line.strip()]


class MembersParser(html.parser.HTMLParser):
    def __init__(self):
        super().__init__()
        self.in_members_sec = False
        self.sec_depth = 0
        self.in_li = False
        self.cur_li = None
        self.in_a = False
        self.cur_a_text = []
        self.rows = []
        self.tooltips_scripts = 0

    def handle_starttag(self, tag, attrs):
        attr = dict(attrs)
        if tag == "script":
            src = attr.get("src", "")
            if src == "/embed/tooltips.js" and "defer" in attr:
                self.tooltips_scripts += 1
        if tag == "section":
            if attr.get("aria-labelledby") == "members-heading":
                self.in_members_sec = True
                self.sec_depth = 1
            elif self.in_members_sec:
                self.sec_depth += 1
        elif self.in_members_sec:
            if tag == "li":
                self.in_li = True
                self.cur_li = {"imgs": [], "links": []}
            elif self.in_li and tag == "img":
                cls = attr.get("class", "")
                if "member-item-icon" in cls.split():
                    self.cur_li["imgs"].append({
                        "src": attr.get("src", ""),
                        "alt": attr.get("alt"),
                        "class": cls,
                    })
            elif self.in_li and tag == "a":
                self.in_a = True
                self.cur_a_text = []
                self.cur_li["links"].append({
                    "href": attr.get("href", ""),
                    "data_notthott": attr.get("data-notthott"),
                    "title": attr.get("title"),
                    "text": "",
                })

    def handle_data(self, data):
        if self.in_a:
            self.cur_a_text.append(data)

    def handle_endtag(self, tag):
        if self.in_members_sec:
            if tag == "a" and self.in_a:
                self.in_a = False
                if self.cur_li and self.cur_li["links"]:
                    self.cur_li["links"][-1]["text"] = "".join(self.cur_a_text).strip()
            elif tag == "li" and self.in_li:
                self.in_li = False
                self.rows.append(self.cur_li)
                self.cur_li = None
            elif tag == "section":
                self.sec_depth -= 1
                if self.sec_depth <= 0:
                    self.in_members_sec = False


# --- 1. Select 5 item sets: 201, 1577, 1576 + 2 sets from SQL LIMIT 10 OFFSET 20 with >= 4 members ---
extra_sets_raw = sql_rows(
    "WITH cand AS ("
    "  SELECT entity_id FROM public.v_field_provenance "
    "  WHERE kind='item_set' AND property='name' LIMIT 10 OFFSET 20"
    ") "
    "SELECT json_build_object('id', c.entity_id, 'n', jsonb_array_length(m.value_json))::text "
    "FROM cand c "
    "JOIN public.v_field_provenance m ON m.kind='item_set' AND m.entity_id=c.entity_id "
    "AND m.property='members' AND jsonb_typeof(m.value_json)='array' "
    "WHERE jsonb_array_length(m.value_json) >= 4 "
    "ORDER BY c.entity_id LIMIT 2"
)
extra_ids = [str(r["id"]) for r in extra_sets_raw]
report(len(extra_ids) == 2, "sql_pick_2_extra_sets_ge4_members", f"picked={extra_ids}")
test_sets = ["201", "1577", "1576"] + extra_ids

# Query SQL members + icon_ids for all 5 sets
all_member_ids = set()
set_member_ids = {}
for sid in test_sets:
    mrows = sql_rows(
        f"SELECT value_json::text FROM public.v_field_provenance "
        f"WHERE kind='item_set' AND property='members' AND entity_id='{sid}'"
    )
    mids = []
    if mrows and isinstance(mrows[0], list):
        for m in mrows[0]:
            if isinstance(m, dict) and "id" in m:
                mid = str(m["id"])
                mids.append(mid)
                all_member_ids.add(mid)
    set_member_ids[sid] = mids

sql_icon_map = {mid: 0 for mid in all_member_ids}
if all_member_ids:
    in_list = ",".join(f"'{mid}'" for mid in sorted(all_member_ids))
    irows = sql_rows(
        f"SELECT json_build_object('entity_id', entity_id, 'val', value_json)::text "
        f"FROM public.v_field_provenance "
        f"WHERE kind='item' AND property='icon_id' AND entity_id IN ({in_list})"
    )
    for r in irows:
        eid = str(r["entity_id"])
        val = r["val"]
        if isinstance(val, int) and val > 0:
            sql_icon_map[eid] = val

distinct_icon_urls = set()

for sid in test_sets:
    code, body = fetch(f"/item-sets/{sid}")
    parser = MembersParser()
    parser.feed(body)
    expected_mids = set_member_ids[sid]

    report(code == 200, f"set_{sid}_http_200", f"code={code}")
    report(parser.tooltips_scripts == 1, f"set_{sid}_tooltips_script_once", f"count={parser.tooltips_scripts}")

    if sid == "1576" and len(expected_mids) == 0:
        img_count = sum(len(r["imgs"]) for r in parser.rows)
        report(len(parser.rows) == 0 and img_count == 0, f"set_{sid}_empty_members_0_icons", f"rows={len(parser.rows)} imgs={img_count}")
        continue

    row_ok = True
    row_errs = []
    rendered_imgs = 0
    for r in parser.rows:
        item_links = [lk for lk in r["links"] if lk["href"].startswith("/items/")]
        if len(item_links) != 1:
            row_ok = False
            row_errs.append(f"expected 1 item link in li, got {len(item_links)}")
            continue
        lk = item_links[0]
        mid = lk["href"][len("/items/"):]
        if lk["data_notthott"] != f"item:{mid}":
            row_ok = False
            row_errs.append(f"item {mid} data-notthott={lk['data_notthott']!r}")
        if lk["title"] is not None:
            row_ok = False
            row_errs.append(f"item {mid} unexpected title={lk['title']!r}")

        want_icon = sql_icon_map.get(mid, 0)
        if want_icon > 0:
            if len(r["imgs"]) != 1:
                row_ok = False
                row_errs.append(f"item {mid} want 1 member-item-icon, got {len(r['imgs'])}")
            else:
                src = r["imgs"][0]["src"]
                m = re.match(r"^/icons/(\d+)\.png$", src)
                if not m or int(m.group(1)) != want_icon:
                    row_ok = False
                    row_errs.append(f"item {mid} src={src!r} want /icons/{want_icon}.png")
                else:
                    distinct_icon_urls.add(src)
                if r["imgs"][0]["alt"] != "":
                    row_ok = False
                    row_errs.append(f"item {mid} alt={r['imgs'][0]['alt']!r} want ''")
                rendered_imgs += 1
        else:
            if len(r["imgs"]) != 0:
                row_ok = False
                row_errs.append(f"item {mid} sql_icon=0 but got {len(r['imgs'])} imgs")

    if len(parser.rows) != len(expected_mids):
        row_ok = False
        row_errs.append(f"li count={len(parser.rows)} != sql members={len(expected_mids)}")

    if sid in ("201", "1577"):
        want_ge1 = any(sql_icon_map.get(m, 0) > 0 for m in expected_mids)
        if want_ge1 and rendered_imgs < 1:
            row_ok = False
            row_errs.append(f"expected >=1 rendered_imgs, got {rendered_imgs}")

    report(row_ok, f"set_{sid}_members_icons_and_notthott_vs_sql",
           f"rows={len(parser.rows)} imgs={rendered_imgs} errs={row_errs[:3]}")

    if sid == "1577":
        cnt_missing_name = body.count("[(name not available)]")
        report(cnt_missing_name >= 1, "set_1577_missing_name_preserved", f"count={cnt_missing_name}")

# Check HTTP 200 on every distinct /icons/<id>.png
icon_ok = 0
icon_bad = []
for u in sorted(distinct_icon_urls):
    ic, _ = fetch_bytes(u)
    if ic == 200:
        icon_ok += 1
    else:
        icon_bad.append((u, ic))
report(len(distinct_icon_urls) > 0 and not icon_bad, "all_rendered_icons_http_200",
       f"ok={icon_ok}/{len(distinct_icon_urls)} bad={icon_bad[:3]}")

# --- 2. Playwright verification on /item-sets/201 and /item-sets/1577 at 1440x900 and 390x844 ---
js_code = r'''
const { chromium } = require('playwright');
const base = process.argv[2];
const out = { results: [] };
(async () => {
  const browser = await chromium.launch({ headless: true });
  const vps = [{ width: 1440, height: 900 }, { width: 390, height: 844 }];
  for (const vp of vps) {
    for (const sid of ['201', '1577']) {
      const ctx = await browser.newContext({ viewport: vp });
      const page = await ctx.newPage();
      const pageErrors = [];
      page.on('pageerror', err => pageErrors.push(String(err)));
      await page.goto(base + '/item-sets/' + sid, { waitUntil: 'networkidle', timeout: 30000 });
      const overflow = await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1);

      // Force eager load on member-item-icon images and wait for complete
      const imgCount = await page.evaluate(() => {
        const imgs = Array.from(document.querySelectorAll('img.member-item-icon'));
        imgs.forEach(i => { i.loading = 'eager'; });
        return imgs.length;
      });
      await page.waitForFunction(() => {
        const imgs = Array.from(document.querySelectorAll('img.member-item-icon'));
        return imgs.every(i => i.complete);
      }, { timeout: 15000 });
      const imgCheck = await page.evaluate(() => {
        const imgs = Array.from(document.querySelectorAll('img.member-item-icon'));
        const bad = imgs.filter(i => !i.complete || i.naturalWidth <= 0).map(i => i.src);
        return { total: imgs.length, bad };
      });

      // Hover first item link and check tooltip
      let hoverOk = false;
      let hoverText = '';
      let escapeHid = false;
      const firstSel = sid === '1577'
        ? 'a[data-notthott="item:211506"]'
        : 'a[data-notthott^="item:"]';
      const anchor = page.locator(firstSel).first();
      if (await anchor.count() > 0) {
        await anchor.scrollIntoViewIfNeeded();
        await anchor.hover();
        try {
          await page.waitForSelector('#notthott-tip:not([hidden])', { timeout: 10000 });
          hoverText = await page.locator('#notthott-tip').innerText();
          if (sid === '201') {
            hoverOk = hoverText.trim().length > 0 && !hoverText.includes('404') && hoverText.includes('Arcanist');
          } else {
            hoverOk = hoverText.trim().length > 0;
          }
          await page.keyboard.press('Escape');
          await page.waitForTimeout(150);
          escapeHid = await page.evaluate(() => {
            const t = document.getElementById('notthott-tip');
            return !!(t && t.hidden);
          });
        } catch (e) {
          hoverText = 'ERR:' + String(e);
        }
      }

      out.results.push({
        sid, width: vp.width, pageErrors, overflow, imgCount, imgCheck, hoverOk, escapeHid, hoverText: hoverText.slice(0, 120)
      });
      await ctx.close();
    }
  }
  await browser.close();
  console.log(JSON.stringify(out));
})().catch(e => { console.error(String(e)); process.exit(2); });
'''
js_path = os.path.join(TMP_WORK, "pw_check.js")
with open(js_path, "w") as f:
    f.write(js_code)

node_env = dict(os.environ, PYTHONDONTWRITEBYTECODE="1")
candidates = sorted(glob.glob("/home/ian/.npm/_npx/*/node_modules")) + ["/home/ian/.hermes/hermes-agent/.build/webapp-workspace/node_modules"]
for c in candidates:
    if os.path.isdir(os.path.join(c, "playwright")):
        cur = node_env.get("NODE_PATH") or ""
        node_env["NODE_PATH"] = c + ((":" + cur) if cur else "")
        break

try:
    np = subprocess.run(["node", js_path, BASE], env=node_env, capture_output=True, text=True, timeout=180)
    if np.returncode != 0:
        report(False, "playwright_run", f"rc={np.returncode} stderr={np.stderr[:300]}")
    else:
        pw_data = json.loads(np.stdout.strip().splitlines()[-1])
        for res in pw_data.get("results", []):
            tag = f"pw_set_{res['sid']}_{res['width']}"
            ok = (
                len(res["pageErrors"]) == 0
                and not res["overflow"]
                and res["imgCount"] >= 1
                and len(res["imgCheck"]["bad"]) == 0
                and res["hoverOk"]
                and res["escapeHid"]
            )
            report(ok, tag,
                   f"errs={len(res['pageErrors'])} overflow={res['overflow']} imgs={res['imgCount']} bad_imgs={res['imgCheck']['bad']} hover={res['hoverOk']} esc={res['escapeHid']} tip={res['hoverText']!r}")
except Exception as e:
    report(False, "playwright_run", f"err={e}")

with open(RESULT_FILE, "w") as f:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, f)
PY
PY_RC=$?
if [[ -f "$TMP_WORK/result.json" ]]; then
  P_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["pass_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 0)"
  F_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["fail_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 1)"
elif [[ "$PY_RC" -ne 0 ]]; then
  echo "FAIL python_harness_crashed rc=$PY_RC"
  F_COUNT=$((F_COUNT + 1))
fi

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

if [[ -z "$EXTERNAL_BASE" ]]; then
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
    echo "PASS cleanup_port_released port=$PORT"
  else
    echo "FAIL cleanup_port_released port=$PORT still bound"
    F_COUNT=$((F_COUNT + 1))
  fi
fi

rm -rf "$TMP_WORK"
trap - EXIT INT TERM
echo "SUMMARY pass_count=${P_COUNT} fail_count=${F_COUNT}"
if [[ "$F_COUNT" -eq 0 ]]; then
  exit 0
fi
exit 1
