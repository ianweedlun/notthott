#!/usr/bin/env bash
# verify_itemset_bonus_tooltips.sh — Verify item-set bonus spell links carry house hover tooltips.
#
# Env:
#   PORT          loopback preview port (default 19023; any free loopback port in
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
# checks item-set pages 201, 1577 plus 3 random sets from SQL with >= 1 bonus spell
# (<main> outside <details>: every /spells/<id> link carries data-notthott="spell:<id>"
# matching its href, rendered spell IDs equal SQL bonuses, member /items/ links keep
# item: attrs, every data-notthott matches its own href, <script src="/embed/tooltips.js">
# count == 1, link list preserved vs live prod, API fields deep-equal prod, 5 distinct
# spell IDs exist in SQL provenance), runs Playwright real hover/Escape on a bonus spell
# link and a member item link at 1440x900 + 390x844, trap-kills its preview PID and
# confirms the port is free. Inline python only (PYTHONDONTWRITEBYTECODE=1, no .py files).

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19023}"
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

TMP_WORK="$(mktemp -d /tmp/verify-itemset-bonus-tooltips.XXXXXX)"
SERVER_PID=""
SELF_STARTED=0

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
  if ! [[ "$PORT" =~ ^[0-9]+$ ]] || [ "$PORT" -lt 1024 ] || [ "$PORT" -gt 65535 ] || [ "$PORT" -eq 8123 ]; then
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
  SELF_STARTED=1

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

COUNTS_FILE="$TMP_WORK/counts.json"

python3 - "$BASE_URL" "$DSN_RO" "$COUNTS_FILE" "$SELF_STARTED" <<'PY'
import json
import os
import re
import subprocess
import sys
import urllib.error
import urllib.request
from html.parser import HTMLParser

BASE = sys.argv[1].rstrip("/")
DSN = sys.argv[2]
COUNTS_FILE = sys.argv[3]
SELF_STARTED = sys.argv[4] == "1"
PROD_BASE = "http://127.0.0.1:8123" if SELF_STARTED else BASE

HREF_ATTR_RE = re.compile(r"^/(items|spells|quests|npcs|objects)/([0-9]+)$")
ATTR_RE = re.compile(r"^(item|spell|quest|npc|object):[0-9]+$")
KIND_SINGULAR = {"items": "item", "spells": "spell", "quests": "quest", "npcs": "npc", "objects": "object"}
SPELL_HREF_RE = re.compile(r"^/spells/[0-9]+$")
ITEM_HREF_RE = re.compile(r"^/items/[0-9]+$")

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


def save_counts():
    with open(COUNTS_FILE, "w", encoding="utf-8") as fh:
        json.dump({"pass_count": pass_count, "fail_count": fail_count}, fh)


def fetch(base, path):
    try:
        req = urllib.request.Request(base + path, method="GET")
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.status, r.read().decode("utf-8", errors="replace")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", errors="replace")
    except Exception as e:
        return 0, str(e)


def fetch_json(base, path):
    code, body = fetch(base, path)
    if code != 200:
        raise RuntimeError(f"HTTP {code} for {path}")
    return json.loads(body)


def sql_run(query):
    r = subprocess.run(
        ["psql", "-X", "-q", "-At", DSN, "-c", query],
        env=dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on"),
        capture_output=True, text=True, timeout=60,
    )
    if r.returncode != 0:
        raise RuntimeError(f"psql failed: {r.stderr[:300]}")
    return r.stdout.strip()


def sql_scalar(query):
    return sql_run(query)


def sql_lines(query):
    return [ln.strip() for ln in sql_run(query).splitlines() if ln.strip()]


def bonus_spell_ids(sid):
    q = (
        "SELECT COALESCE(string_agg(DISTINCT sp->>'id', ','), '') "
        "FROM public.v_field_provenance b "
        "CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(b.value_json)='array' "
        "  THEN b.value_json ELSE '[]'::jsonb END) th "
        "CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(th->'spells')='array' "
        "  THEN th->'spells' ELSE '[]'::jsonb END) sp "
        f"WHERE b.kind='item_set' AND b.entity_id='{sid}' AND b.property='bonuses'"
    )
    raw = sql_scalar(q)
    return sorted({x for x in raw.split(",") if x})


class MainDetailsParser(HTMLParser):
    def __init__(self):
        super().__init__()
        self.main_depth = 0
        self.details_depth = 0
        self.in_a = False
        self.cur_href = ""
        self.cur_dn = None
        self.cur_text = []
        self.cur_in_main = False
        self.cur_in_main_outside = False
        self.main_all_links = []       # (href, text) for every <a> inside <main>
        self.main_outside_links = []   # (href, text, data-notthott) for <a> in <main> outside <details>
        self.all_notthott = []         # (href, data-notthott) for every <a> on page carrying the attr
        self.tooltip_scripts = 0

    def handle_starttag(self, tag, attrs):
        attr_map = dict(attrs)
        if tag == "main":
            self.main_depth += 1
        elif tag == "details":
            self.details_depth += 1
        elif tag == "script" and attr_map.get("src") == "/embed/tooltips.js":
            self.tooltip_scripts += 1
        elif tag == "a":
            href = attr_map.get("href", "")
            dn = attr_map.get("data-notthott")
            if dn is not None:
                self.all_notthott.append((href, dn))
            self.in_a = True
            self.cur_href = href
            self.cur_dn = dn
            self.cur_text = []
            self.cur_in_main = self.main_depth > 0
            self.cur_in_main_outside = self.main_depth > 0 and self.details_depth == 0

    def handle_data(self, data):
        if self.in_a:
            self.cur_text.append(data)

    def handle_endtag(self, tag):
        if tag == "a" and self.in_a:
            txt = " ".join("".join(self.cur_text).split())
            if self.cur_in_main:
                self.main_all_links.append((self.cur_href, txt))
            if self.cur_in_main_outside:
                self.main_outside_links.append((self.cur_href, txt, self.cur_dn))
            self.in_a = False
        elif tag == "details" and self.details_depth > 0:
            self.details_depth -= 1
        elif tag == "main" and self.main_depth > 0:
            self.main_depth -= 1


def main():
    # 0. /embed/tooltips.js serves the spell-capable tooltip runtime
    code_js, body_js = fetch(BASE, "/embed/tooltips.js")
    report(
        code_js == 200 and len(body_js) > 1000 and "data-notthott" in body_js and "spell" in body_js,
        "embed_tooltips_js",
        f"status={code_js} len={len(body_js)}",
    )

    # 1. Select 3 random sets from the fixed SQL candidate slice (>= 1 bonus spell)
    chosen = []
    try:
        cands = sql_lines(
            "SELECT entity_id FROM public.v_field_provenance "
            "WHERE kind='item_set' AND property='name' ORDER BY entity_id LIMIT 20 OFFSET 100"
        )
        for cid in cands:
            if len(bonus_spell_ids(cid)) >= 1:
                chosen.append(cid)
                if len(chosen) == 3:
                    break
        report(len(chosen) == 3, "sql_pick_3_random_bonus_sets",
               f"candidates={len(cands)} picked={chosen}")
    except Exception as exc:
        report(False, "sql_pick_3_random_bonus_sets", f"err={exc}")

    test_sets = ["201", "1577"] + chosen
    print(f"SETS {','.join(test_sets)}")

    rendered_spell_ids_all = []

    for sid in test_sets:
        try:
            c_html, html = fetch(BASE, f"/item-sets/{sid}")
            if c_html != 200:
                report(False, f"set_{sid}_fetch", f"html_status={c_html}")
                continue
            p = MainDetailsParser()
            p.feed(html)
            sql_ids = bonus_spell_ids(sid)

            spell_links = [
                (h, t, dn)
                for (h, t, dn) in p.main_outside_links
                if SPELL_HREF_RE.fullmatch(h)
            ]
            misses = []
            mismatches = []
            empty = []
            for h, t, dn in spell_links:
                want = "spell:" + h.rsplit("/", 1)[1]
                if dn != want:
                    misses.append((h, dn, want))
                if dn == "":
                    empty.append((h, dn))
                if dn is not None and dn != "" and dn != want:
                    mismatches.append((h, dn, want))
            report(
                len(misses) == 0 and len(mismatches) == 0 and len(empty) == 0,
                f"set_{sid}_bonus_spell_links_covered",
                f"spell_links={len(spell_links)} covered={len(spell_links) - len(misses)} "
                f"misses={len(misses)} mismatches={len(mismatches)} empty={len(empty)} samples={misses[:5]}",
            )

            rendered_ids = sorted({h.rsplit("/", 1)[1] for h, _, _ in spell_links})
            report(
                rendered_ids == sql_ids,
                f"set_{sid}_bonus_spell_ids_equal_sql",
                f"rendered={rendered_ids} sql={sql_ids}",
            )
            rendered_spell_ids_all.extend(rendered_ids)

            item_links = [
                (h, t, dn)
                for (h, t, dn) in p.main_outside_links
                if ITEM_HREF_RE.fullmatch(h)
            ]
            item_misses = [
                (h, dn)
                for h, _, dn in item_links
                if dn != "item:" + h.rsplit("/", 1)[1]
            ]
            report(
                len(item_misses) == 0,
                f"set_{sid}_member_item_links_covered",
                f"item_links={len(item_links)} covered={len(item_links) - len(item_misses)} "
                f"misses={len(item_misses)} samples={item_misses[:3]}",
            )
            if sid == "201":
                report(
                    len(item_links) >= 1 and len(item_misses) == 0,
                    "set_201_member_item_links_present",
                    f"item_links={len(item_links)} covered={len(item_links) - len(item_misses)}",
                )

            attr_mismatches = []
            empty_attrs = 0
            for href, dn in p.all_notthott:
                if dn == "":
                    empty_attrs += 1
                m = HREF_ATTR_RE.fullmatch(href)
                exp = (KIND_SINGULAR[m.group(1)] + ":" + m.group(2)) if m else None
                if not ATTR_RE.fullmatch(dn) or exp is None or dn != exp:
                    attr_mismatches.append((href, dn, exp))
            report(
                len(attr_mismatches) == 0,
                f"set_{sid}_href_kind_mismatches",
                f"total_attrs={len(p.all_notthott)} href_kind_mismatches={len(attr_mismatches)} "
                f"empty={empty_attrs} samples={attr_mismatches[:3]}",
            )

            report(
                p.tooltip_scripts == 1,
                f"set_{sid}_tooltip_script_once",
                f"script_tag_count={p.tooltip_scripts}",
            )

            c_prod, html_prod = fetch(PROD_BASE, f"/item-sets/{sid}")
            if c_prod != 200:
                report(False, f"set_{sid}_link_list_equal_prod", f"prod_status={c_prod}")
            else:
                pp = MainDetailsParser()
                pp.feed(html_prod)
                cand_pairs = p.main_all_links
                prod_pairs = pp.main_all_links
                report(
                    cand_pairs == prod_pairs,
                    f"set_{sid}_link_list_equal_prod",
                    f"cand={len(cand_pairs)} prod={len(prod_pairs)}",
                )

            try:
                cand_api = fetch_json(BASE, f"/api/v1/item-sets/{sid}")
                prod_api = fetch_json(PROD_BASE, f"/api/v1/item-sets/{sid}")
                cand_fields = cand_api.get("fields")
                prod_fields = prod_api.get("fields")
                report(
                    cand_fields == prod_fields,
                    f"set_{sid}_api_fields_equal_prod",
                    f"cand_keys={len(cand_fields or {})} prod_keys={len(prod_fields or {})} "
                    f"equal={cand_fields == prod_fields}",
                )
            except Exception as exc:
                report(False, f"set_{sid}_api_fields_equal_prod", f"err={exc}")
        except Exception as exc:
            report(False, f"set_{sid}_checks", f"err={exc}")

    # 2. SQL provenance: 5 distinct spell IDs from rendered data-notthott="spell:..." exist
    distinct_spell_ids = sorted(set(rendered_spell_ids_all))
    sample5 = distinct_spell_ids[:5]
    if len(sample5) < 5:
        report(False, "sql_spell_provenance_5_distinct",
               f"only_found={len(sample5)} ids={sample5}")
    else:
        try:
            bad = []
            for sid in sample5:
                cnt = sql_scalar(
                    "SELECT count(*) FROM public.v_field_provenance "
                    f"WHERE kind='spell' AND entity_id='{sid}'"
                )
                if int(cnt or "0") < 1:
                    bad.append((sid, cnt))
            report(len(bad) == 0, "sql_spell_provenance_5_distinct",
                   f"checked={len(sample5)} ids={sample5} bad={bad}")
        except Exception as exc:
            report(False, "sql_spell_provenance_5_distinct", f"err={exc}")


try:
    main()
except Exception as exc:
    report(False, "harness_error", f"err={exc}")
finally:
    save_counts()
PY

PY_RC=0
TMPDIR=/tmp uv run --with playwright --no-project python - "$BASE_URL" "$COUNTS_FILE" <<'PY' || PY_RC=$?
import json
import sys

BASE = sys.argv[1].rstrip("/")
COUNTS_FILE = sys.argv[2]

try:
    with open(COUNTS_FILE, "r", encoding="utf-8") as fh:
        counts = json.load(fh)
except Exception:
    counts = {"pass_count": 0, "fail_count": 0}

pass_count = counts.get("pass_count", 0)
fail_count = counts.get("fail_count", 0)


def report(ok, name, detail=""):
    global pass_count, fail_count
    detail = str(detail).replace("\n", " ")
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""))
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""))


def save_counts():
    with open(COUNTS_FILE, "w", encoding="utf-8") as fh:
        json.dump({"pass_count": pass_count, "fail_count": fail_count}, fh)


TIP_SELECTOR = "#notthott-tip"
CHROMIUM_EXECUTABLE = "/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome"


def hover_check(page, selector, kind_plural, tip_responses, label):
    idx = page.evaluate(
        """(sel) => {
            const links = Array.from(document.querySelectorAll(sel));
            return links.findIndex(el => el.closest('details') === null && el.offsetParent !== null);
        }""",
        selector,
    )
    if idx is None or idx < 0:
        report(False, label, f"no visible {selector} outside <details> found")
        return False
    link = page.locator(selector).nth(idx)
    anchor_text = link.inner_text().strip()
    attr = link.get_attribute("data-notthott") or ""
    resp_before = len(tip_responses)
    # Scroll explicitly (not via hover) and let any scroll event settle:
    # tooltips.js hides on window scroll, which would race the mouseover/show
    # pair if it fired after the pointer landed on the link.
    link.evaluate("el => el.scrollIntoView({block: 'center', inline: 'center'})")
    page.wait_for_timeout(250)
    box = link.bounding_box()
    if not box or box["width"] <= 0 or box["height"] <= 0:
        report(False, label, f"zero-size link attr={attr}")
        return False
    page.mouse.move(1, 1)
    page.mouse.move(box["x"] + box["width"] / 2, box["y"] + box["height"] / 2)
    tip = page.locator(TIP_SELECTOR)
    ok = False
    try:
        tip.wait_for(state="visible", timeout=3000)
        tip_text = " ".join(tip.inner_text().split())
        new_resps = tip_responses[resp_before:]
        json_200 = any(
            st == 200 and f"/api/v1/{kind_plural}/" in url
            for url, st in new_resps
        )
        ok = (
            len(tip_text) >= 4
            and "404" not in tip_text
            and "not_available" not in tip_text.lower()
            and json_200
        )
        report(
            ok,
            label,
            f"attr={attr} anchor={anchor_text!r} json_200={json_200} "
            f"fetches={new_resps[-3:]} snippet={tip_text[:100]!r}",
        )
    except Exception as exc:
        report(False, label, f"attr={attr} err={exc}")
    return ok


def escape_check(page, label):
    page.keyboard.press("Escape")
    tip = page.locator(TIP_SELECTOR)
    try:
        tip.wait_for(state="hidden", timeout=2000)
        report(True, label, f"selector={TIP_SELECTOR}")
        return True
    except Exception as exc:
        report(False, label, f"err={exc}")
        return False


def main():
    from playwright.sync_api import sync_playwright

    with sync_playwright() as p:
        browser = p.chromium.launch(executable_path=CHROMIUM_EXECUTABLE, headless=True)
        try:
            spell_hover_all = True
            item_hover_all = True
            for width, height in ((1440, 900), (390, 844)):
                tag = f"pw_{width}x{height}"
                page = browser.new_page(viewport={"width": width, "height": height})
                page_errors = []
                tip_responses = []
                page.on("pageerror", lambda err, pe=page_errors: pe.append(str(err)))
                page.on(
                    "response",
                    lambda res, tr=tip_responses: tr.append((res.url, res.status))
                    if "/api/v1/" in res.url
                    else None,
                )
                page.goto(f"{BASE}/item-sets/201", wait_until="networkidle", timeout=30000)

                dims = page.evaluate("({sw: document.documentElement.scrollWidth, iw: window.innerWidth})")
                report(len(page_errors) == 0, f"{tag}_zero_pageerrors", f"errors={page_errors}")
                report(
                    dims["sw"] <= dims["iw"] + 1,
                    f"{tag}_no_overflow",
                    f"scrollWidth={dims['sw']} innerWidth={dims['iw']}",
                )

                s_ok = hover_check(
                    page,
                    'main a[data-notthott^="spell:"]',
                    "spells",
                    tip_responses,
                    f"{tag}_spell_hover_ok",
                )
                spell_hover_all = spell_hover_all and s_ok
                if s_ok:
                    esc_ok = escape_check(page, f"{tag}_escape_hides_spell_tooltip")
                else:
                    esc_ok = False
                    report(False, f"{tag}_escape_hides_spell_tooltip", "skipped_spell_hover_failed")

                i_ok = hover_check(
                    page,
                    'main a[data-notthott^="item:"]',
                    "items",
                    tip_responses,
                    f"{tag}_item_hover_ok",
                )
                item_hover_all = item_hover_all and i_ok

                print(
                    f"RECORD {tag} spell_hover_ok={str(s_ok).lower()} "
                    f"escape_hides={str(esc_ok).lower()} item_hover_ok={str(i_ok).lower()}"
                )
                page.close()

            print(
                f"RECORD overall spell_hover_ok={str(spell_hover_all).lower()} "
                f"item_hover_ok={str(item_hover_all).lower()}"
            )
        finally:
            browser.close()


try:
    main()
except Exception as exc:
    report(False, "pw_harness_error", f"err={exc}")
finally:
    save_counts()
PY

# Explicitly stop preview before the port-free check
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

P_COUNT=0
F_COUNT=1
if [[ -f "$COUNTS_FILE" ]]; then
  read -r P_COUNT F_COUNT <<<"$(python3 -c 'import json,sys; d=json.load(open(sys.argv[1])); print(d["pass_count"], d["fail_count"])' "$COUNTS_FILE" 2>/dev/null || echo 0 1)"
fi
if [[ "$PY_RC" -ne 0 ]]; then
  echo "FAIL playwright_harness_exit rc=$PY_RC"
  F_COUNT=$((F_COUNT + 1))
fi

if [[ "$SELF_STARTED" == "1" ]]; then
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
    P_COUNT=$((P_COUNT + 1))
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
