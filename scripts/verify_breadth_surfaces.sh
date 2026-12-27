#!/usr/bin/env bash
# verify_breadth_surfaces.sh — Verify the /mounts, /titles and /events surfaces.
#
# Env:
#   PORT          loopback preview port (default 19063; any integer 1024..65535
#                 except 8123 is accepted; port 8123 production is always refused;
#                 the port must not be bound per `ss -tln`). NOTE: concurrent work
#                 occupies 19053-19064 and amy's lane is 19340-19349; the card's
#                 tested ports are 19063 and 19342 (script only checks the gate).
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v3_mega_2dbf92d8 user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset). Always forced read-only
#                 via PGOPTIONS='-c default_transaction_read_only=on' and DSN options.
#   EXTERNAL_BASE optional e.g. http://127.0.0.1:8123 — read-only GET-only probe mode
#                 against an already-running server (no build, no preview spawn, no
#                 non-GET HTTP requests). Pre-fix prod has no /mounts /titles /events
#                 routes and fails cleanly with 404s.
#   ICONS_DIR     icon sidecar directory for the self-start preview (default
#                 /home/ian/notthott-icons); also exported as NOTTHOTT_ICONS_DIR.
#   CLIENT_DB     pinned client export SQLite (read-only; default
#                 /home/ian/notthott-data/wowf-1.60.1.71619.sqlite) used to recompute
#                 the mount speed derivation + icons join against SQL.
#
# Self-start mode builds ./cmd/notthott into a mktemp dir outside the worktree, serves
# on 127.0.0.1:$PORT read-only against the statement model, and checks:
#   - /mounts: total == SQL 144; pages of <= 50; full pagination sweep covers the exact
#     144 SQL ids; 10 sampled rows name/icon/source SQL-exact; derived speed text matches
#     the pinned export capability join for all rows; every rendered <img> sidecar GET
#     200; missing icons render the honest placeholder; sponsor spell link attrs; 0
#     snake_case in visible <main> text; tooltips script once.
#   - /mounts/6: all 9 SQL statements render with human labels and per-row drawers whose
#     raw JSON equals SQL exactly; /spells/458 link carries data-notthott="spell:458"
#     and GET 200; speed +60% derived; honest empty source_text/description states.
#   - /titles: 41 rows; every "%s" rendered verbatim in a code/mono span; no quest links
#     fabricated (SQL holds 0 title quest/unlock properties); honest how-to-earn gap on
#     every row + page; detail 144/1017/1312 statements + drawers.
#   - /events: 23 rows; 5 honest empty names; flags/calendar-flags/region decoded from
#     the pinned export's WoWDBDefs and compared to SQL; duration SQL-exact; detail 62
#     statements + drawers (raw values) and detail 1 honest empty name.
#   - 404 on /mounts/99999, /titles/99999, /events/99999.
#   - Playwright 1440x900 + 390x844 on /mounts,/titles,/events: 0 pageerrors,
#     scrollWidth <= innerWidth+1, computed 12px floor inside <main>, tooltips script
#     initialized; hover tooltip works on /mounts/6 spell link (fetch 200 + Escape).
#   - official density CLI clean (breaches: []) + measure_html readings for the 3
#     index pages <= 800.
#   - trap-kills the preview and confirms the port is released.
# Inline python only (PYTHONDONTWRITEBYTECODE=1, no .py files created). Prints PASS|FAIL
# lines then SUMMARY pass_count=N fail_count=M; exits 0 iff fail_count == 0.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19063}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v3_mega_2dbf92d8 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
ICONS_DIR="${ICONS_DIR:-/home/ian/notthott-icons}"
CLIENT_DB="${CLIENT_DB:-/home/ian/notthott-data/wowf-1.60.1.71619.sqlite}"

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

TMP_WORK="$(mktemp -d /tmp/verify-breadth-surfaces.XXXXXX)"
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

  NOTTHOTT_ICONS_DIR="$ICONS_DIR" PGOPTIONS='-c default_transaction_read_only=on' "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT}" \
    --icons-dir "$ICONS_DIR" >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!

  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/mounts" 2>/dev/null || true)"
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

python3 - "$BASE_URL" "$DSN_RO" "$TMP_WORK" "$TMP_WORK/result.json" "$ROOT" "$ICONS_DIR" "$CLIENT_DB" <<'PY'
import glob
import html
import json
import os
import re
import sqlite3
import subprocess
import sys
import urllib.error
import urllib.parse
import urllib.request

BASE = sys.argv[1].rstrip("/")
DSN = sys.argv[2]
TMP_WORK = sys.argv[3]
RESULT_FILE = sys.argv[4]
ROOT = sys.argv[5]
ICONS_DIR = sys.argv[6]
CLIENT_DB = sys.argv[7]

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
            return r.status, dict(r.headers), r.read()
    except urllib.error.HTTPError as e:
        return e.code, dict(e.headers), e.read()
    except Exception as e:
        return 0, {}, str(e).encode("utf-8", "replace")


def fetch(path):
    code, _hdr, raw = fetch_bytes(path)
    return code, raw.decode("utf-8", "replace")


def sql_rows(query):
    r = subprocess.run(
        ["psql", "-X", "-q", "-At", DSN, "-c", query],
        env=dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on"),
        capture_output=True, text=True, timeout=120,
    )
    if r.returncode != 0:
        raise RuntimeError("psql failed: " + r.stderr[:400])
    return [json.loads(line) for line in r.stdout.splitlines() if line.strip()]


def load_kind(kind):
    rows = sql_rows(
        "SELECT json_build_object('id', entity_id, 'prop', property, 'val', value_json::text)::text "
        "FROM public.v_field_provenance WHERE kind = '%s' ORDER BY entity_id, property" % kind
    )
    vals, raws = {}, {}
    for r in rows:
        vals.setdefault(r["id"], {})[r["prop"]] = json.loads(r["val"])
        raws.setdefault(r["id"], {})[r["prop"]] = r["val"]
    return vals, raws


def parse_attrs(tag):
    return {m.group(1): html.unescape(m.group(2)) for m in re.finditer(r'([a-zA-Z_:][-a-zA-Z0-9_:.]*)="([^"]*)"', tag)}


def strip_tags(s):
    return html.unescape(re.sub(r"<[^>]+>", "", s))


def anchors(body):
    out = []
    for m in re.finditer(r"<a\b([^>]*)>(.*?)</a>", body, re.S):
        a = parse_attrs(m.group(1))
        out.append({"href": a.get("href", ""), "data-notthott": a.get("data-notthott", ""), "text": strip_tags(m.group(2)).strip(), "inner": m.group(2)})
    return out


def visible_main_text(body):
    m = re.search(r"<main\b[^>]*>(.*?)</main>", body, re.S)
    if not m:
        return ""
    text = m.group(1)
    text = re.sub(r"<details\b[^>]*>.*?</details>", " ", text, flags=re.S)
    text = re.sub(r"<(script|style|noscript|template|svg)\b[^>]*>.*?</\1>", " ", text, flags=re.S)
    return strip_tags(text)


def check_link_attrs(body):
    bad = []
    for a in anchors(body):
        href = a["href"]
        m = re.fullmatch(r"/(spells|quests|mounts|titles|events)/([0-9]+)", href)
        if not m:
            continue
        kind = m.group(1)
        want_prefix = {"spells": "spell", "quests": "quest", "mounts": "mount", "titles": "title", "events": "holiday"}[kind]
        want = want_prefix + ":" + m.group(2)
        if a["data-notthott"] != want:
            bad.append((href, a["data-notthott"], want))
    return bad


def parse_detail_rows(body):
    rows = []
    for m in re.finditer(r'<tr data-field="([^"]+)"[^>]*>(.*?)</tr>', body, re.S):
        prop, inner = m.group(1), m.group(2)
        tds = re.findall(r"<td\b[^>]*>(.*?)</td>", inner, re.S)
        label = strip_tags(tds[0]).strip() if tds else ""
        val_inner = tds[1] if len(tds) > 1 else ""
        value = strip_tags(val_inner).strip()
        dm = re.search(r"<details\b[^>]*class=\"[^\"]*prov-drawer[^\"]*\"[^>]*>(.*?)</details>", inner, re.S)
        drawer = dm.group(1) if dm else ""
        codes = [html.unescape(c) for c in re.findall(r"<code\b[^>]*>(.*?)</code>", drawer, re.S)]
        rows.append({"prop": prop, "label": label, "value": value, "value_inner": val_inner, "has_drawer": bool(dm), "codes": codes})
    return rows


def check_detail_rows(rows, sql_vals, sql_raws, tag):
    want = sql_vals
    seen = {r["prop"] for r in rows}
    ok = len(rows) == len(want) and seen == set(want.keys())
    errs = []
    if not ok:
        errs.append(f"rows={len(rows)} sql={len(want)} missing={sorted(set(want) - seen)[:3]} extra={sorted(seen - set(want))[:3]}")
    for r in rows:
        p = r["prop"]
        if not r["label"] or "_" in r["label"]:
            ok = False
            errs.append(f"{p} label={r['label']!r}")
        if not r["value"]:
            ok = False
            errs.append(f"{p} empty value cell")
        if not r["has_drawer"]:
            ok = False
            errs.append(f"{p} no drawer")
        elif sql_raws.get(p) is not None:
            if sql_raws[p] not in r["codes"]:
                ok = False
                errs.append(f"{p} raw={sql_raws[p]!r} not in drawer codes={r['codes'][:2]}")
    report(ok, f"{tag}_statements_human_labels_and_drawers_raw_sql", f"rows={len(rows)} errs={errs[:3]}")


def decode_holiday_flags(v):
    if v == 0:
        return "No flags"
    bits = [(1, "Is regionwide"), (2, "Don't show in calendar"), (4, "Don't display end"), (8, "Don't display banner"), (16, "Not available client-side")]
    parts, known = [], 0
    for mask, label in bits:
        if v & mask:
            parts.append(label)
            known |= mask
    rest = v & ~known
    if rest:
        parts.append(f"Unknown flag bits {rest}")
    return " · ".join(parts)


def decode_calendar_flags(v):
    if v == 0:
        return "No calendar flags"
    parts, known = [], 0
    if v & 1:
        parts.append("Alliance")
        known |= 1
    if v & 2:
        parts.append("Horde")
        known |= 2
    rest = v & ~known
    if rest:
        parts.append(f"Unknown bits {rest}")
    return " · ".join(parts)


def decode_region(v):
    if v == 0:
        return "No region bits set"
    bits = [(0x001, "US"), (0x002, "KR"), (0x004, "EU"), (0x008, "TW"), (0x010, "CN"), (0x020, "PV"), (0x040, "AT"), (0x080, "XX"), (0x100, "QA"), (0x200, "Other QA"), (0x400, "BL")]
    parts, known = [], 0
    for mask, label in bits:
        if v & mask:
            parts.append(label)
            known |= mask
    rest = v & ~known
    if rest:
        parts.append(f"Unknown region bits {rest}")
    return " · ".join(parts)


def decode_title_flags(v):
    if v == 0:
        return "No flags"
    parts = []
    if v & 1:
        parts.append("NPC only")
    if v & 4:
        parts.append("Earned/lost chat message suppressed")
    rest = v & ~(1 | 4)
    if rest:
        parts.append(f"Unknown flag bits {rest}")
    return " · ".join(parts) if parts else "No flags"


def expected_speed_text(p0, p1):
    if p0 is None:
        return ""
    p0 = int(round(p0))
    p1i = int(round(p1)) if p1 is not None else 0
    if p1i and p1i != p0:
        return f"+{p0}% (or +{p1i}%)"
    return f"+{p0}%"


# --- SQL ground truth ---
try:
    mount_vals, mount_raws = load_kind("mount")
    title_vals, title_raws = load_kind("title")
    holiday_vals, holiday_raws = load_kind("holiday")
    spell_icon_rows = sql_rows(
        "SELECT json_build_object('sid', entity_id, 'icon', value_json::text)::text "
        "FROM public.v_field_provenance WHERE kind = 'spell' AND property = 'icon_id' "
        "AND entity_id IN (SELECT DISTINCT (value_json #>> '{}') FROM public.v_field_provenance "
        "WHERE kind = 'mount' AND property = 'source_spell_id')"
    )
    spell_icons = {r["sid"]: int(json.loads(r["icon"])) for r in spell_icon_rows if r.get("icon")}
    quest_props_rows = sql_rows(
        "SELECT json_build_object('n', count(*))::text FROM public.v_field_provenance "
        "WHERE kind = 'title' AND (property ILIKE '%quest%' OR property ILIKE '%unlock%')"
    )
    title_quest_props = int(quest_props_rows[0]["n"]) if quest_props_rows else -1
except Exception as e:
    report(False, "sql_ground_truth", f"err={e}")
    mount_vals, mount_raws, title_vals, title_raws, holiday_vals, holiday_raws = {}, {}, {}, {}, {}, {}
    spell_icons, title_quest_props = {}, -1

report(len(mount_vals) == 144, "sql_mount_entities_144", f"sql={len(mount_vals)}")
report(len(title_vals) == 41, "sql_title_entities_41", f"sql={len(title_vals)}")
report(len(holiday_vals) == 23, "sql_holiday_entities_23", f"sql={len(holiday_vals)}")
report(title_quest_props == 0, "sql_title_no_quest_or_unlock_property", f"count={title_quest_props}")

# Expected mount speeds + icon state recomputed from the pinned export / sidecar.
speeds_expected = {}
try:
    con = sqlite3.connect("file:" + CLIENT_DB + "?mode=ro", uri=True)
    cur = con.cursor()
    q = """
        SELECT m.ID, mt.Capability_0, mt.Capability_1,
          (SELECT se.EffectBasePointsF FROM SpellEffect se WHERE se.SpellID = c0.ModSpellAuraID AND se.EffectAura = 32 LIMIT 1),
          (SELECT se.EffectBasePointsF FROM SpellEffect se WHERE se.SpellID = c1.ModSpellAuraID AND se.EffectAura = 32 LIMIT 1)
        FROM Mount m
        JOIN MountType mt ON mt.ID = m.MountTypeID
        LEFT JOIN MountCapability c0 ON c0.ID = mt.Capability_0
        LEFT JOIN MountCapability c1 ON c1.ID = mt.Capability_1
    """
    for mid, c0, c1, p0, p1 in cur.execute(q):
        speeds_expected[str(mid)] = expected_speed_text(p0, p1)
    con.close()
except Exception as e:
    report(False, "client_export_speed_join", f"err={e}")
report(len(speeds_expected) == 144 and all(v for v in speeds_expected.values()), "client_export_mount_speed_derived_144",
       f"derived={sum(1 for v in speeds_expected.values() if v)}/{len(speeds_expected)}")


def expected_icon(mid):
    sid = str(mount_vals.get(mid, {}).get("source_spell_id", ""))
    fdid = spell_icons.get(sid, 0)
    exists = fdid > 0 and os.path.exists(os.path.join(ICONS_DIR, f"{fdid}.png"))
    return fdid, exists


# --- 1. /mounts index ---
code, body = fetch("/mounts")
report(code == 200, "mounts_http_200", f"code={code}")
m_title = re.search(r"<title>(.*?)</title>", body, re.S)
m_h1 = re.search(r"<h1[^>]*>(.*?)</h1>", body, re.S)
report(bool(m_title and "Mounts" in strip_tags(m_title.group(1))) and bool(m_h1 and strip_tags(m_h1.group(1)).strip() == "Mounts"),
       "mounts_title_h1", f"title={strip_tags(m_title.group(1)) if m_title else ''!r} h1={strip_tags(m_h1.group(1)).strip() if m_h1 else ''!r}")
report(body.count('<script src="/embed/tooltips.js" defer></script>') == 1, "mounts_tooltips_script_once",
       f"count={body.count('<script src=\"/embed/tooltips.js\" defer></script>')}")

m_total = re.search(r"(\d+) mounts · ", strip_tags(body))
rendered_total = int(m_total.group(1)) if m_total else -1
report(rendered_total == len(mount_vals) == 144, "mounts_total_matches_sql_144",
       f"rendered={rendered_total} sql={len(mount_vals)}")


def parse_mount_rows(body):
    rows = []
    for m in re.finditer(r'<li class="mount-row[^"]*"([^>]*)>(.*?)</li>', body, re.S):
        attrs = parse_attrs(m.group(1))
        inner = m.group(2)
        row = {
            "id": attrs.get("data-mount-id", ""),
            "speed": attrs.get("data-speed", ""),
            "source_attr": attrs.get("data-source-text", ""),
            "icon_fdid_attr": attrs.get("data-icon-fdid", ""),
            "img": "",
            "image_state": "data-icon-state=\"image\"" in inner,
            "placeholder": 'data-icon-state="placeholder"' in inner,
            "link": None,
            "speed_text": "",
            "source_text": "",
        }
        for a in anchors(inner):
            if a["href"].startswith("/mounts/"):
                row["link"] = a
        im = re.search(r'<img\b([^>]*)>', inner)
        if im:
            row["img"] = parse_attrs(im.group(1)).get("src", "")
        sp = re.search(r'<span class="mount-speed[^"]*">(.*?)</span>', inner, re.S)
        if sp:
            row["speed_text"] = strip_tags(sp.group(1)).strip()
        sr = re.search(r'<span class="mount-source[^"]*">(.*?)</span>', inner, re.S)
        if sr:
            row["source_text"] = strip_tags(sr.group(1)).strip()
        rows.append(row)
    return rows


all_rows = []
pages = []
page_no = 1
seen_ids = []
dups = 0
while page_no <= 10:
    path = "/mounts" if page_no == 1 else f"/mounts?page={page_no}"
    pg_code, pg_body = fetch(path)
    if page_no == 1:
        page1_body = pg_body
    if pg_code != 200:
        break
    rows = parse_mount_rows(pg_body)
    pages.append({"page": page_no, "code": pg_code, "rows": rows, "body": pg_body})
    for r in rows:
        if r["id"] in seen_ids:
            dups += 1
        seen_ids.append(r["id"])
        all_rows.append(r)
    if "<" not in pg_body or f'href="/mounts?page={page_no + 1}"' not in pg_body:
        break
    page_no += 1
    if len(seen_ids) >= len(mount_vals) and len(mount_vals) > 0:
        break

page_rows_ok = len(pages) > 0 and all(len(p["rows"]) <= 50 for p in pages) and len(pages[0]["rows"]) == 50
report(page_rows_ok, "mounts_page_rows_le_50", f"pages={len(pages)} counts={[len(p['rows']) for p in pages]}")
sweep_ok = len(seen_ids) == len(set(seen_ids)) and set(seen_ids) == set(mount_vals.keys()) and dups == 0
report(sweep_ok, "mounts_full_sweep_ids_match_sql",
       f"pages={len(pages)} collected={len(seen_ids)} unique={len(set(seen_ids))} dups={dups} sql={len(mount_vals)} missing={sorted(set(mount_vals) - set(seen_ids))[:3]}")

# 10 sampled rows: name/icon/source SQL-exact.
sample = all_rows[:10]
sample_ok, sample_errs = True, []
if len(sample) < 10:
    sample_ok = False
    sample_errs.append(f"only {len(sample)} rows available")
for r in sample:
    mid = r["id"]
    props = mount_vals.get(mid, {})
    raw_name = props.get("name", "")
    disp = raw_name if raw_name else "(name not available)"
    want_link_text = "[" + disp + "]"
    if r["link"] is None:
        sample_ok = False
        sample_errs.append(f"{mid} missing mount link")
        continue
    if r["link"]["text"] != want_link_text or r["link"]["href"] != f"/mounts/{mid}" or r["link"]["data-notthott"] != f"mount:{mid}":
        sample_ok = False
        sample_errs.append(f"{mid} link={r['link']['text']!r} href={r['link']['href']!r} attr={r['link']['data-notthott']!r}")
    fdid, exists = expected_icon(mid)
    if r["icon_fdid_attr"] != str(fdid):
        sample_ok = False
        sample_errs.append(f"{mid} icon fdid attr={r['icon_fdid_attr']!r} want {fdid}")
    if exists:
        if r["img"] != f"/icons/{fdid}.png" or not r["image_state"]:
            sample_ok = False
            sample_errs.append(f"{mid} icon img={r['img']!r} want /icons/{fdid}.png")
    else:
        if r["img"] or not r["placeholder"]:
            sample_ok = False
            sample_errs.append(f"{mid} expected placeholder, got img={r['img']!r}")
    want_src = props.get("source_text", "")
    if r["source_attr"] != want_src:
        sample_ok = False
        sample_errs.append(f"{mid} source attr={r['source_attr']!r} want {want_src!r}")
    if want_src == "" and r["source_text"] != "":
        sample_ok = False
        sample_errs.append(f"{mid} fabricated source text {r['source_text']!r}")
    if want_src != "" and r["source_text"] != want_src:
        sample_ok = False
        sample_errs.append(f"{mid} source text={r['source_text']!r} want {want_src!r}")
report(sample_ok and len(sample) == 10, "mounts_sample_10_name_icon_source_sql_exact", f"errs={sample_errs[:3]}")

# All-row icon + speed correctness.
icon_ok, speed_ok = True, True
icon_errs, speed_errs = [], []
rendered_srcs = set()
placeholder_rows = 0
for r in all_rows:
    mid = r["id"]
    fdid, exists = expected_icon(mid)
    if exists:
        if r["img"] and r["img"].startswith("/icons/"):
            rendered_srcs.add(r["img"])
        if r["img"] != f"/icons/{fdid}.png" or not r["image_state"] or r["placeholder"]:
            icon_ok = False
            icon_errs.append(f"{mid} img={r['img']!r} placeholder={r['placeholder']} want image /icons/{fdid}.png")
    else:
        placeholder_rows += 1
        if r["img"] or not r["placeholder"]:
            icon_ok = False
            icon_errs.append(f"{mid} want placeholder got img={r['img']!r}")
    exp_speed = speeds_expected.get(mid, "")
    if r["speed"] != exp_speed or r["speed_text"] != (f"Speed {exp_speed}" if exp_speed else "Speed not derived"):
        speed_ok = False
        speed_errs.append(f"{mid} speed={r['speed']!r} text={r['speed_text']!r} want {exp_speed!r}")
report(icon_ok, "mounts_icons_match_sql_and_sidecar", f"rendered={len(rendered_srcs)} placeholders={placeholder_rows} errs={icon_errs[:3]}")
report(speed_ok, "mounts_speeds_match_client_export_join", f"rows={len(all_rows)} errs={speed_errs[:3]}")

icon_http_ok = len(rendered_srcs) > 0
icon_bad = []
for src in sorted(rendered_srcs):
    ic, hdr, _ = fetch_bytes(src)
    if ic != 200:
        icon_http_ok = False
        icon_bad.append((src, ic))
report(icon_http_ok, "mounts_rendered_icons_get_200", f"checked={len(rendered_srcs)} bad={icon_bad[:3]}")

link_ok, link_errs = True, []
for p in pages:
    bad = check_link_attrs(p["body"])
    if bad:
        link_ok = False
        link_errs.extend(bad[:2])
report(link_ok, "mounts_links_data_notthott", f"errs={link_errs[:3]}")

snake_ok = len(pages) > 0 and all("_" not in visible_main_text(p["body"]) for p in pages)
report(snake_ok, "mounts_visible_no_snake_case", f"pages={len(pages)}")

# Static JS-off pagination: page 1 carries next, page 2 carries prev+next (if any) and differs.
p1_ids = [r["id"] for r in pages[0]["rows"]] if pages else []
p2_ids = [r["id"] for r in pages[1]["rows"]] if len(pages) > 1 else []
pag_ok = (len(pages) >= 3 and 'rel="next" href="/mounts?page=2"' in pages[0]["body"]
          and 'rel="prev" href="/mounts"' in pages[1]["body"]
          and set(p1_ids).isdisjoint(set(p2_ids)) and len(p2_ids) > 0)
report(pag_ok, "mounts_js_off_pagination", f"pages={len(pages)} p1={len(p1_ids)} p2={len(p2_ids)}")

code_oor, body_oor = fetch("/mounts?page=99")
report(code_oor == 404 and "Out of range" in body_oor and "mount-row" not in body_oor, "mounts_out_of_range_honest_404", f"code={code_oor}")

# --- 2. /mounts/6 detail ---
code, body = fetch("/mounts/6")
report(code == 200, "mount6_http_200", f"code={code}")
m_h1 = re.search(r"<h1[^>]*>(.*?)</h1>", body, re.S)
report(bool(m_h1 and strip_tags(m_h1.group(1)).strip() == "Brown Horse") and "<title>Brown Horse — Notthott</title>" in body,
       "mount6_title_h1", f"h1={strip_tags(m_h1.group(1)).strip() if m_h1 else ''!r}")
rows6 = parse_detail_rows(body)
check_detail_rows(rows6, mount_vals.get("6", {}), mount_raws.get("6", {}), "mount6")

spell_links = [a for a in anchors(body) if a["href"] == "/spells/458"]
spell_ok = len(spell_links) == 1 and spell_links[0]["data-notthott"] == "spell:458" and spell_links[0]["text"] == "[Brown Horse]"
scode, _sh, _sb = fetch_bytes("/spells/458") if len(spell_links) else (0, {}, b"")
report(spell_ok and scode == 200, "mount6_spell_link_458_works",
       f"links={len(spell_links)} attr={spell_links[0]['data-notthott'] if spell_links else ''!r} text={spell_links[0]['text'] if spell_links else ''!r} spell_http={scode}")
link_bad = check_link_attrs(body)
report(not link_bad, "mount6_links_data_notthott", f"errs={link_bad[:3]}")

exp6 = speeds_expected.get("6", "")
report(bool(exp6) and f"Speed {exp6}" in strip_tags(body), "mount6_speed_derived_from_mount_type",
       f"want={exp6!r}")
empty_ok = True
for prop, needle in [("source_text", "empty — no acquisition text in client"), ("description", "empty — no description in client")]:
    r = next((x for x in rows6 if x["prop"] == prop), None)
    if r is None or needle not in r["value"]:
        empty_ok = False
report(empty_ok, "mount6_honest_empty_source_text_description", "source_text/description empty states rendered")

# --- 3. /titles ---
code, body = fetch("/titles")
report(code == 200, "titles_http_200", f"code={code}")
m_title = re.search(r"<title>(.*?)</title>", body, re.S)
m_h1 = re.search(r"<h1[^>]*>(.*?)</h1>", body, re.S)
report(bool(m_title and "Titles" in strip_tags(m_title.group(1))) and bool(m_h1 and strip_tags(m_h1.group(1)).strip() == "Titles"),
       "titles_title_h1", f"h1={strip_tags(m_h1.group(1)).strip() if m_h1 else ''!r}")
report(body.count('<script src="/embed/tooltips.js" defer></script>') == 1, "titles_tooltips_script_once",
       f"count={body.count('<script src=\"/embed/tooltips.js\" defer></script>')}")


def parse_title_rows(body):
    rows = []
    for m in re.finditer(r'<li class="title-row[^"]*"([^>]*)>(.*?)</li>', body, re.S):
        attrs = parse_attrs(m.group(1))
        inner = m.group(2)
        row = {"id": attrs.get("data-title-id", ""), "link": None, "how": "", "inner": inner}
        for a in anchors(inner):
            if a["href"].startswith("/titles/"):
                row["link"] = a
        hm = re.search(r'<span class="how-earn[^"]*">(.*?)</span>', inner, re.S)
        if hm:
            row["how"] = strip_tags(hm.group(1)).strip()
        rows.append(row)
    return rows


trows = parse_title_rows(body)
report(len(trows) == len(title_vals) == 41, "titles_rows_41", f"rendered={len(trows)} sql={len(title_vals)}")
percent_ok, percent_errs = True, []
for r in trows:
    tid = r["id"]
    raw = title_vals.get(tid, {}).get("name", "")
    if r["link"] is None:
        percent_ok = False
        percent_errs.append(f"{tid} no link")
        continue
    if r["link"]["href"] != f"/titles/{tid}" or r["link"]["data-notthott"] != f"title:{tid}":
        percent_ok = False
        percent_errs.append(f"{tid} href/attr wrong")
    if r["link"]["text"] != "[" + raw + "]":
        percent_ok = False
        percent_errs.append(f"{tid} text={r['link']['text']!r} want [{raw}]")
    if raw.count("%s") > 0 and '<code class="font-mono text-xs">%s</code>' not in r["link"]["inner"]:
        percent_ok = False
        percent_errs.append(f"{tid} %s not in code span")
    if r["how"] != "How to earn: not recorded":
        percent_ok = False
        percent_errs.append(f"{tid} how-earn={r['how']!r}")
report(percent_ok and len(trows) == 41, "titles_percent_placeholder_client_text_code_span", f"rows={len(trows)} errs={percent_errs[:3]}")
report(set(r["id"] for r in trows) == set(title_vals.keys()) and all(r["link"] and r["link"]["text"] == "[" + title_vals[r["id"]].get("name", "") + "]" for r in trows),
       "titles_all_rows_match_sql_names", f"rows={len(trows)}")

quest_links = [a for a in anchors(body) if a["href"].startswith("/quests/")]
gap_ok = (len(quest_links) == 0 and title_quest_props == 0 and "no quest link can be shown" in strip_tags(body)
          and "How to earn: not recorded" in body)
report(gap_ok, "titles_quest_links_sql_exact", f"gathered={len(quest_links)} sql_quest_props={title_quest_props}")
link_bad = check_link_attrs(body)
report(not link_bad, "titles_links_data_notthott", f"errs={link_bad[:3]}")
report("_" not in visible_main_text(body), "titles_visible_no_snake_case", "visible main text clean")

# Title detail pages: a base title (144), one carrying flags (dynamic from SQL),
# and the one carrying name_alt (dynamic from SQL).
flags_tid = next((tid for tid in sorted(title_vals, key=lambda x: int(x)) if "flags" in title_vals[tid]), None)
alt_tid = next((tid for tid in sorted(title_vals, key=lambda x: int(x)) if "name_alt" in title_vals[tid]), None)
detail_ids = [tid for tid in ("144", flags_tid, alt_tid) if tid in title_vals]
td_ok, td_errs = True, []
for tid in detail_ids:
    dcode, dbody = fetch(f"/titles/{tid}")
    if dcode != 200:
        td_ok = False
        td_errs.append(f"{tid} http={dcode}")
        continue
    drow = parse_detail_rows(dbody)
    if len(drow) != len(title_vals.get(tid, {})):
        td_ok = False
        td_errs.append(f"{tid} rows={len(drow)} sql={len(title_vals.get(tid, {}))}")
    seen = {r["prop"] for r in drow}
    if seen != set(title_vals.get(tid, {}).keys()):
        td_ok = False
        td_errs.append(f"{tid} props={sorted(seen)}")
    for r in drow:
        p = r["prop"]
        if not r["label"] or "_" in r["label"]:
            td_ok = False
            td_errs.append(f"{tid}/{p} label={r['label']!r}")
        if not r["has_drawer"]:
            td_ok = False
            td_errs.append(f"{tid}/{p} no drawer")
        elif title_raws.get(tid, {}).get(p) is not None and title_raws[tid][p] not in r["codes"]:
            td_ok = False
            td_errs.append(f"{tid}/{p} raw missing in drawer")
    if tid == "144":
        name_row = next((r for r in drow if r["prop"] == "name"), None)
        if not name_row or "%s" not in name_row["value"] or '<code class="font-mono text-xs">%s</code>' not in name_row["value_inner"]:
            td_ok = False
            td_errs.append("144 name %s not code span")
    if tid == flags_tid:
        fr = next((r for r in drow if r["prop"] == "flags"), None)
        want_flags = decode_title_flags(int(title_vals[tid]["flags"]))
        if not fr or fr["value"] != want_flags:
            td_ok = False
            td_errs.append(f"{tid} flags value={fr['value'] if fr else None!r} want={want_flags!r}")
    if tid == alt_tid:
        ar = next((r for r in drow if r["prop"] == "name_alt"), None)
        if not ar or ar["value"] != title_vals[tid]["name_alt"]:
            td_ok = False
            td_errs.append(f"{tid} name_alt={ar['value'] if ar else None!r}")
    ql = [a for a in anchors(dbody) if a["href"].startswith("/quests/")]
    if ql:
        td_ok = False
        td_errs.append(f"{tid} fabricated quest links")
    lb = check_link_attrs(dbody)
    if lb:
        td_ok = False
        td_errs.append(f"{tid} link attrs {lb[:1]}")
report(td_ok and flags_tid is not None and alt_tid is not None, "titles_detail_statements_drawers_and_honest_gap",
       f"ids={detail_ids} flags_tid={flags_tid} alt_tid={alt_tid} errs={td_errs[:3]}")

# --- 4. /events ---
code, body = fetch("/events")
report(code == 200, "events_http_200", f"code={code}")
m_title = re.search(r"<title>(.*?)</title>", body, re.S)
m_h1 = re.search(r"<h1[^>]*>(.*?)</h1>", body, re.S)
report(bool(m_title and "World events" in strip_tags(m_title.group(1))) and bool(m_h1 and strip_tags(m_h1.group(1)).strip() == "World events"),
       "events_title_h1", f"h1={strip_tags(m_h1.group(1)).strip() if m_h1 else ''!r}")
report(body.count('<script src="/embed/tooltips.js" defer></script>') == 1, "events_tooltips_script_once",
       f"count={body.count('<script src=\"/embed/tooltips.js\" defer></script>')}")


def parse_event_rows(body):
    rows = []
    for m in re.finditer(r'<li class="event-row[^"]*"([^>]*)>(.*?)</li>', body, re.S):
        attrs = parse_attrs(m.group(1))
        inner = m.group(2)
        row = {"id": attrs.get("data-event-id", ""), "duration_attr": attrs.get("data-duration", ""), "link": None, "duration": "", "flags": ""}
        for a in anchors(inner):
            if a["href"].startswith("/events/"):
                row["link"] = a
        dm = re.search(r'<span class="event-duration[^"]*">(.*?)</span>', inner, re.S)
        if dm:
            row["duration"] = strip_tags(dm.group(1)).strip()
        fm = re.search(r'<span class="event-flags[^"]*">(.*?)</span>', inner, re.S)
        if fm:
            row["flags"] = strip_tags(fm.group(1)).strip()
        rows.append(row)
    return rows


erows = parse_event_rows(body)
report(len(erows) == len(holiday_vals) == 23, "events_rows_23", f"rendered={len(erows)} sql={len(holiday_vals)}")
empty_ids = ["1", "161", "281", "1879", "1896"]
empty_rows = [r for r in erows if r["link"] and r["link"]["text"] == "[(name not available)]"]
empty_ok = len(empty_rows) == 5 and set(r["id"] for r in empty_rows) == set(empty_ids) and all(
    r["id"] in holiday_vals and holiday_vals[r["id"]].get("name", None) == "" for r in empty_rows)
report(empty_ok, "events_honest_empty_names_5", f"rendered={len(empty_rows)} ids={sorted(r['id'] for r in empty_rows)}")
flags_ok, dur_ok = True, True
flags_errs, dur_errs = [], []
for r in erows:
    eid = r["id"]
    props = holiday_vals.get(eid, {})
    exp_flags = "Flags: " + decode_holiday_flags(int(props.get("flags", 0)))
    if r["flags"] != exp_flags:
        flags_ok = False
        flags_errs.append(f"{eid} got={r['flags']!r} want={exp_flags!r}")
    dur = str(props.get("duration", ""))
    exp_dur = "Duration " + dur
    if r["duration"] != exp_dur or r["duration_attr"] != dur:
        dur_ok = False
        dur_errs.append(f"{eid} got={r['duration']!r} attr={r['duration_attr']!r} want={exp_dur!r}")
    if r["link"] and (r["link"]["href"] != f"/events/{eid}" or r["link"]["data-notthott"] != f"holiday:{eid}"):
        flags_ok = False
        flags_errs.append(f"{eid} link attrs {r['link']['href']}/{r['link']['data-notthott']}")
report(flags_ok, "events_flags_decoded_vs_sql_enum", f"rows={len(erows)} errs={flags_errs[:3]}")
report(dur_ok, "events_durations_vs_sql", f"rows={len(erows)} errs={dur_errs[:3]}")
link_bad = check_link_attrs(body)
report(not link_bad, "events_links_data_notthott", f"errs={link_bad[:3]}")
report("_" not in visible_main_text(body), "events_visible_no_snake_case", "visible main text clean")

# Event detail 62 + empty-name detail 1.
code, body = fetch("/events/62")
report(code == 200, "event62_http_200", f"code={code}")
rows62 = parse_detail_rows(body)
check_detail_rows(rows62, holiday_vals.get("62", {}), holiday_raws.get("62", {}), "event62")
det_ok, det_errs = True, []
byprop = {r["prop"]: r for r in rows62}
want_vals = {
    "flags": decode_holiday_flags(1),
    "region": decode_region(1),
    "duration": "18",
    "priority": "4",
    "holiday_name_id": "12",
    "holiday_description_id": "11",
}
for p, w in want_vals.items():
    if byprop.get(p, {}).get("value") != w:
        det_ok = False
        det_errs.append(f"{p}={byprop.get(p, {}).get('value')!r} want {w!r}")
cf = byprop.get("calendar_flags", {}).get("value", "")
if "Alliance" not in cf or "Horde" not in cf:
    det_ok = False
    det_errs.append(f"calendar_flags={cf!r}")
if "1 recorded calendar value" not in byprop.get("dates", {}).get("value", ""):
    det_ok = False
    det_errs.append(f"dates={byprop.get('dates', {}).get('value')!r}")
if "1 texture file ID" not in byprop.get("texture_file_data_ids", {}).get("value", ""):
    det_ok = False
    det_errs.append(f"textures={byprop.get('texture_file_data_ids', {}).get('value')!r}")
if byprop.get("calendar_filter_type", {}).get("value", "") != "Enum code — raw value in provenance":
    det_ok = False
    det_errs.append("calendar_filter_type not neutral")
report(det_ok, "event62_decoded_values_match_export_definition", f"errs={det_errs[:3]}")
report("_" not in visible_main_text(body), "event62_visible_no_snake_case", "visible main text clean")

code, body = fetch("/events/1")
e1_name = next((r for r in parse_detail_rows(body) if r["prop"] == "name"), None) if code == 200 else None
report(code == 200 and e1_name is not None and "empty — no HolidayNames row" in e1_name["value"],
       "event1_honest_empty_name_detail", f"code={code} name={e1_name['value'] if e1_name else None!r}")

# --- 5. 404s ---
for route in ("/mounts/99999", "/titles/99999", "/events/99999"):
    c, b = fetch(route)
    ok = c == 404 and "does not fabricate a record" in b
    report(ok, "bad_id_404_" + route.strip("/").replace("/", "_"), f"code={c}")

# --- 6. Playwright 1440 + 390 layout/tooltip on all 3 index pages + /mounts/6 hover ---
js_code = r'''
const { chromium } = require('playwright');
const base = process.argv[2];
const out = { results: [] };
(async () => {
  const browser = await chromium.launch({ headless: true });
  const vps = [{ width: 1440, height: 900 }, { width: 390, height: 844 }];
  const routes = ['/mounts', '/titles', '/events', '/mounts/6'];
  for (const vp of vps) {
    for (const route of routes) {
      const ctx = await browser.newContext({ viewport: vp });
      const page = await ctx.newPage();
      const pageErrors = [];
      const spellFetches = [];
      page.on('pageerror', err => pageErrors.push(String(err)));
      page.on('response', r => {
        if (r.url().includes('/api/v1/spells/')) spellFetches.push(r.status());
      });
      await page.goto(base + route, { waitUntil: 'networkidle', timeout: 30000 });
      const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
      const fontCheck = await page.evaluate(() => {
        const main = document.querySelector('main');
        if (!main) return { noMain: true, min: 0, bad: [], totalBad: 0 };
        const bad = [];
        let min = 999;
        for (const el of main.querySelectorAll('*')) {
          const style = getComputedStyle(el);
          if (style.display === 'none' || style.visibility === 'hidden') continue;
          if (el.getClientRects().length === 0) continue;
          const hasText = Array.from(el.childNodes).some(n => n.nodeType === 3 && n.textContent.trim().length > 0);
          if (!hasText) continue;
          const fs = parseFloat(style.fontSize);
          if (fs < min) min = fs;
          if (fs < 12) bad.push({ tag: el.tagName, cls: String(el.className), fs });
        }
        return { noMain: false, min, bad: bad.slice(0, 10), totalBad: bad.length };
      });
      const tipReady = await page.evaluate(() => !!document.getElementById('notthott-tip'));
      const imgCheck = await page.evaluate(() => {
        const imgs = Array.from(document.querySelectorAll('main img[src^="/icons/"]'));
        return { count: imgs.length, broken: imgs.filter(i => !(i.complete && i.naturalWidth > 0)).map(i => i.getAttribute('src')) };
      });
      let hoverOk = false, tipVisible = false, tipText = '', escapeHid = false, fetchStatus = 0, hoverNote = 'n/a';
      if (route === '/mounts/6') {
        const anchor = page.locator('a[data-notthott^="spell:"]').first();
        if (await anchor.count() > 0) {
          await anchor.evaluate(el => el.scrollIntoView({ block: 'center' }));
          await page.waitForTimeout(300);
          const box = await anchor.boundingBox();
          if (box) {
            // The link can wrap to two lines at 390px; aim inside the first line.
            const hx = box.x + Math.min(box.width / 2, 12);
            const hy = box.y + Math.min(box.height / 2, 9);
            await page.mouse.move(1, 1);
            await page.mouse.move(hx, hy);
          }
          try {
            await page.waitForSelector('#notthott-tip:not([hidden])', { timeout: 10000 });
            await page.waitForTimeout(500);
            tipVisible = await page.evaluate(() => {
              const t = document.getElementById('notthott-tip');
              return !!(t && !t.hidden && getComputedStyle(t).display !== 'none' && t.innerText.trim().length > 0);
            });
            tipText = await page.locator('#notthott-tip').innerText();
            hoverOk = tipVisible && !tipText.includes('Not available in this build');
            await page.keyboard.press('Escape');
            await page.waitForTimeout(200);
            escapeHid = await page.evaluate(() => {
              const t = document.getElementById('notthott-tip');
              return !!(t && t.hidden);
            });
          } catch (e) {
            hoverNote = 'ERR:' + String(e);
          }
          fetchStatus = spellFetches.length ? spellFetches[spellFetches.length - 1] : 0;
        } else {
          hoverNote = 'no spell link';
        }
      }
      out.results.push({
        route, width: vp.width, pageErrors, overflow, fontCheck, tipReady, imgCheck,
        hoverOk, tipVisible, escapeHid, fetchStatus, hoverNote, tipText: tipText.slice(0, 120),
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
    np = subprocess.run(["node", js_path, BASE], env=node_env, capture_output=True, text=True, timeout=300)
    if np.returncode != 0:
        report(False, "playwright_run", f"rc={np.returncode} stderr={np.stderr[:300]}")
    else:
        pw_data = json.loads(np.stdout.strip().splitlines()[-1])
        for res in pw_data.get("results", []):
            route = res["route"]
            tag = "pw_" + route.strip("/").replace("/", "_") + "_" + str(res["width"])
            if route in ("/mounts", "/titles", "/events"):
                layout_ok = (
                    len(res["pageErrors"]) == 0
                    and res["overflow"] <= 1
                    and not res["fontCheck"].get("noMain")
                    and res["fontCheck"]["totalBad"] == 0
                    and res["fontCheck"]["min"] >= 12
                )
                report(layout_ok, tag + "_layout",
                       f"errs={len(res['pageErrors'])} overflow={res['overflow']} font_min={res['fontCheck'].get('min')} font_bad={res['fontCheck'].get('totalBad')}")
                report(bool(res["tipReady"]), tag + "_tooltip_script_initialized", f"tip_ready={res['tipReady']}")
                if route == "/mounts":
                    ic = res["imgCheck"]
                    report(ic["count"] > 0 and len(ic["broken"]) == 0, tag + "_icons_naturalwidth_gt0",
                           f"imgs={ic['count']} broken={ic['broken'][:3]}")
            if route == "/mounts/6":
                tip_ok = (res["hoverOk"] and res["tipVisible"] and res["escapeHid"]
                          and res["fetchStatus"] == 200 and len(res["pageErrors"]) == 0)
                report(tip_ok, tag + "_tooltip_hover",
                       f"visible={res['tipVisible']} fetch={res['fetchStatus']} escape_hid={res['escapeHid']} note={res['hoverNote']} tip={res['tipText']!r}")
except Exception as e:
    report(False, "playwright_run", f"err={e}")

# --- 7. Density: official CLI clean + new index pages within the 800-reading cap ---
try:
    env = dict(os.environ, PYTHONDONTWRITEBYTECODE="1")
    dp = subprocess.run(
        [sys.executable, os.path.join(ROOT, "toolkit", "scripts", "density_budget.py"),
         "--base", BASE, "--budget", os.path.join(ROOT, "toolkit", "density-budget.json"), "--json"],
        cwd=ROOT, env=env, capture_output=True, text=True, timeout=180,
    )
    dj = {}
    try:
        dj = json.loads(dp.stdout)
    except Exception:
        dj = {}
    rows = dj.get("rows", [])
    statuses_ok = bool(rows) and all(r.get("status") == "ok" for r in rows)
    report(dp.returncode == 0 and dj.get("ok") is True and dj.get("breaches") == [] and statuses_ok,
           "density_cli_clean", f"rc={dp.returncode} ok={dj.get('ok')} breaches={dj.get('breaches')} rows={len(rows)}")
except Exception as e:
    report(False, "density_cli_clean", f"err={e}")

try:
    sys.path.insert(0, os.path.join(ROOT, "toolkit", "scripts"))
    import density_budget as dbmod
    readings = {}
    ok = True
    for route in ("/mounts", "/titles", "/events"):
        c, b = fetch(route)
        if c != 200:
            ok = False
            readings[route] = f"http={c}"
            continue
        m = dbmod.measure_html(b)
        readings[route] = m["reading"]
        if m["reading"] > 800:
            ok = False
    report(ok, "density_new_routes_within_800_reading_cap", f"readings={readings}")
except Exception as e:
    report(False, "density_new_routes_within_800_reading_cap", f"err={e}")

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
