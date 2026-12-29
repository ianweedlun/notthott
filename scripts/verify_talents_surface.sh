#!/usr/bin/env bash
# verify_talents_surface.sh — Verify the /talents overview + /talents/{tabID} tree pages.
#
# Env:
#   PORT          loopback preview port (default 19051; any integer 1024..65535
#                 except 8123 is accepted; port 8123 production is always refused)
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v3_f1_a083a63d user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset). Always forced read-only
#                 via PGOPTIONS='-c default_transaction_read_only=on' and DSN options.
#   EXTERNAL_BASE optional e.g. http://127.0.0.1:8123 — read-only GET-only probe mode
#                 against an already-running server (no build, no preview spawn, no
#                 non-GET HTTP requests). Intended for pre-fix sabotage runs against
#                 production :8123 (GET only; production is never restarted or written).
#   ICONS_DIR     icon sidecar directory for the self-start preview (default
#                 /home/ian/notthott-icons)
#
# Self-start mode builds ./cmd/notthott into a mktemp dir outside the worktree, serves
# on 127.0.0.1:$PORT read-only against the statement model, and checks:
#   - /talents 200: 9 class groups each with 3 trees, 27 tree links, per-tree talent count
#     text == SQL count, class/tree pairs == SQL exactly, <title> + <h1>, 0 snake_case in
#     visible text, tooltips script once.
#   - /talents/41, /talents/61, /talents/81 200: every SQL talent of the tab renders
#     (cell count == SQL count), each cell's name matches the SQL `name` statement (exact,
#     honest [(name not available)] for empty), max-rank pips == len(spell_ranks), every
#     /spells/{id} link carries data-notthott="spell:<id>" matching href, one page-level
#     provenance footer holds raw statement values with human labels (no per-cell drawers),
#     tooltips script count == 1, 0 `_` in visible cell text, derivable spell icons match
#     SQL icon_id (and their /icons/<id>.png sidecars are HTTP 200), prereq text matches
#     SQL pairs (rank+1, singular/plural) + prereq names (sample 5 reported).
#   - 404 on /talents/9999; /talents/abc mirrors /zones/abc (400).
#   - 467-entity Trait* layer invariants and coverage: 467 talents, 0 empty names,
#     0 empty descriptions, 0 missing spell ids/icons; all 27 tabs render exactly their
#     SQL talent ids (cell count + per-cell icon) totaling 467.
#   - Playwright 1440x900 + 390x844 on /talents + /talents/41: 0 pageerrors,
#     scrollWidth <= innerWidth + 1, computed font floor >= 12px inside <main> for visible
#     text-bearing elements, hover a talent cell -> #talent-tooltip visible with its
#     matching /spells/<id> link + spell API 200 + Escape hides.
#   - trap-kills the preview and confirms the port is released.
# Inline python only (PYTHONDONTWRITEBYTECODE=1, no .py files created). Prints PASS|FAIL
# lines then SUMMARY pass_count=N fail_count=M; exits 0 iff fail_count == 0.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19051}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v3_f1_a083a63d user=notthott host=/var/run/postgresql}}"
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

TMP_WORK="$(mktemp -d /tmp/verify-talents-surface.XXXXXX)"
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
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/talents" 2>/dev/null || true)"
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
        return 0, str(e).encode("utf-8", "replace")


def fetch(path):
    code, raw = fetch_bytes(path)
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


def sql_tabs():
    rows = sql_rows(
        "SELECT json_build_object('id', entity_id, 'property', property, 'value', value_json)::text "
        "FROM public.v_field_provenance WHERE kind='talent_tab' ORDER BY entity_id, property"
    )
    tabs = {}
    for r in rows:
        tabs.setdefault(r["id"], {})[r["property"]] = r["value"]
    return tabs


def sql_tab_counts():
    rows = sql_rows(
        "SELECT json_build_object('tab_id', tid, 'n', cnt)::text FROM ("
        "SELECT (value_json #>> '{}') AS tid, count(*)::bigint AS cnt "
        "FROM public.v_field_provenance WHERE kind='talent' AND property='tab_id' GROUP BY 1) s"
    )
    return {r["tab_id"]: int(r["n"]) for r in rows}


def sql_talent_rows(tab_id):
    if not re.fullmatch(r"[0-9]+", tab_id):
        raise RuntimeError("unexpected tab id " + repr(tab_id))
    rows = sql_rows(
        "SELECT json_build_object('id', t.entity_id, 'property', t.property, 'value', t.value_json)::text "
        "FROM public.v_field_provenance t "
        "WHERE t.kind='talent' AND t.entity_id IN ("
        "SELECT entity_id FROM public.v_field_provenance "
        "WHERE kind='talent' AND property='tab_id' AND (value_json #>> '{}') = '%s') "
        "ORDER BY t.entity_id, t.property" % tab_id
    )
    out = {}
    for r in rows:
        out.setdefault(r["id"], {})[r["property"]] = r["value"]
    return out


def sql_talent_names():
    rows = sql_rows(
        "SELECT json_build_object('id', entity_id, 'name', value_json)::text "
        "FROM public.v_field_provenance WHERE kind='talent' AND property='name'"
    )
    return {r["id"]: r["name"] for r in rows}


def sql_spell_icons_for_talents(tab_id):
    if not re.fullmatch(r"[0-9]+", tab_id):
        raise RuntimeError("unexpected tab id " + repr(tab_id))
    rows = sql_rows(
        "SELECT json_build_object('talent_id', t.entity_id, 'icon_id', s.value_json)::text "
        "FROM public.v_field_provenance t "
        "JOIN public.v_field_provenance s ON s.kind='spell' AND s.property='icon_id' "
        "AND s.entity_id = (t.value_json #>> '{}') "
        "WHERE t.kind='talent' AND t.property='spell_id' AND t.entity_id IN ("
        "SELECT entity_id FROM public.v_field_provenance "
        "WHERE kind='talent' AND property='tab_id' AND (value_json #>> '{}') = '%s')" % tab_id
    )
    return {r["talent_id"]: int(r["icon_id"]) for r in rows if r.get("icon_id")}


def count_text(n):
    return f"{n:,} talent" + ("" if n == 1 else "s")


class OverviewParser(html.parser.HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.title = ""
        self.h1 = ""
        self.tooltips_scripts = 0
        self.groups = []
        self._in_title = False
        self._in_h1 = False
        self._in_main = False
        self._skip_depth = 0
        self._details_depth = 0
        self._cur_group = None
        self._cur_tab = None
        self._in_a = False
        self._a_text = []
        self._a_href = ""
        self._other = []
        self.visible_texts = []

    def handle_startendtag(self, tag, attrs):
        self.handle_starttag(tag, attrs)
        if tag not in ("img", "br", "hr", "input", "meta", "link"):
            self.handle_endtag(tag)

    def handle_starttag(self, tag, attrs):
        attr = dict(attrs)
        if tag in ("script", "style", "noscript", "template"):
            self._skip_depth += 1
            if tag == "script" and attr.get("src") == "/embed/tooltips.js" and "defer" in attr:
                self.tooltips_scripts += 1
            return
        if self._skip_depth:
            return
        if tag == "title":
            self._in_title = True
        elif tag == "h1":
            self._in_h1 = True
        elif tag == "main":
            self._in_main = True
        elif tag == "details":
            self._details_depth += 1
        elif tag == "section" and attr.get("data-class") is not None:
            self._cur_group = {"class": attr.get("data-class", ""), "tabs": []}
            self.groups.append(self._cur_group)
        elif tag == "li" and attr.get("data-tab-id") is not None:
            self._cur_tab = {"id": attr.get("data-tab-id", ""), "href": "", "text": "", "count_text": ""}
            self._other = []
            if self._cur_group is not None:
                self._cur_group["tabs"].append(self._cur_tab)
        elif tag == "a" and self._cur_tab is not None and not self._details_depth:
            self._in_a = True
            self._a_text = []
            self._a_href = attr.get("href", "")

    def handle_data(self, data):
        if self._skip_depth:
            return
        if self._in_title:
            self.title += data
        if self._in_h1:
            self.h1 += data
        if self._in_main and not self._details_depth:
            self.visible_texts.append(data)
        if self._cur_tab is not None and not self._details_depth:
            if self._in_a:
                self._a_text.append(data)
            else:
                self._other.append(data)

    def handle_endtag(self, tag):
        if tag in ("script", "style", "noscript", "template"):
            if self._skip_depth:
                self._skip_depth -= 1
            return
        if self._skip_depth:
            return
        if tag == "title":
            self._in_title = False
        elif tag == "h1":
            self._in_h1 = False
        elif tag == "main":
            self._in_main = False
        elif tag == "details":
            if self._details_depth:
                self._details_depth -= 1
        elif tag == "a" and self._in_a:
            self._in_a = False
            if self._cur_tab is not None:
                self._cur_tab["href"] = self._a_href
                self._cur_tab["text"] = "".join(self._a_text).strip()
        elif tag == "li" and self._cur_tab is not None:
            self._cur_tab["count_text"] = "".join(self._other).strip()
            self._cur_tab = None
            self._other = []


class TreeParser(html.parser.HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.title = ""
        self.h1 = ""
        self.tooltips_scripts = 0
        self.cells = []
        self._in_title = False
        self._in_h1 = False
        self._skip_depth = 0
        self._details_depth = 0
        self._cur = None
        self._bufs = None
        self._in_pips = False
        self._in_prereq = False
        self._in_a = False
        self._a_text = []
        self._a_attrs = None
        self._in_code = False
        self._code_text = []
        self._field = None
        self._field_depth = 0
        self._field_label_done = False

    def handle_startendtag(self, tag, attrs):
        self.handle_starttag(tag, attrs)
        if tag not in ("img", "br", "hr", "input", "meta", "link"):
            self.handle_endtag(tag)

    def handle_starttag(self, tag, attrs):
        attr = dict(attrs)
        if tag in ("script", "style", "noscript", "template"):
            self._skip_depth += 1
            if tag == "script" and attr.get("src") == "/embed/tooltips.js" and "defer" in attr:
                self.tooltips_scripts += 1
            return
        if self._skip_depth:
            return
        cls = attr.get("class", "")
        if tag == "title":
            self._in_title = True
        elif tag == "h1":
            self._in_h1 = True
        elif tag == "article" and "talent-cell" in cls.split():
            self._cur = {
                "id": attr.get("data-talent-id", ""),
                "links": [],
                "pips": "",
                "prereq": "",
                "imgs": [],
                "visible_text": "",
                "drawers": 0,
                "drawer_codes": [],
                "drawer_fields": [],
            }
            self.cells.append(self._cur)
            self._bufs = {"pips": [], "prereq": [], "visible": []}
        elif self._cur is not None:
            if tag == "details":
                self._details_depth += 1
                if self._details_depth == 1:
                    self._cur["drawers"] += 1
            elif self._details_depth:
                if tag == "code":
                    self._in_code = True
                    self._code_text = []
                elif tag == "div" and "data-field" in attr:
                    self._field = {"label": "", "property": attr.get("data-field", "")}
                    self._cur["drawer_fields"].append(self._field)
                    self._field_depth = 1
                    self._field_label_done = False
                elif tag == "div" and self._field is not None:
                    self._field_depth += 1
            elif tag == "a":
                self._in_a = True
                self._a_text = []
                self._a_attrs = attr
            elif tag == "span" and "talent-pips" in cls.split():
                self._in_pips = True
            elif tag == "p" and "talent-prereq" in cls.split():
                self._in_prereq = True
            elif tag == "img" and "talent-icon" in cls.split():
                self._cur["imgs"].append(attr.get("src", ""))

    def handle_data(self, data):
        if self._skip_depth:
            return
        if self._in_title:
            self.title += data
        if self._in_h1:
            self.h1 += data
        if self._cur is None:
            return
        if self._details_depth:
            if self._in_code:
                self._code_text.append(data)
            if self._field is not None and self._field_depth == 2 and not self._field_label_done:
                self._field["label"] += data
            return
        self._bufs["visible"].append(data)
        if self._in_pips:
            self._bufs["pips"].append(data)
        if self._in_prereq:
            self._bufs["prereq"].append(data)
        if self._in_a:
            self._a_text.append(data)

    def handle_endtag(self, tag):
        if tag in ("script", "style", "noscript", "template"):
            if self._skip_depth:
                self._skip_depth -= 1
            return
        if self._skip_depth:
            return
        if tag == "title":
            self._in_title = False
        elif tag == "h1":
            self._in_h1 = False
        if self._cur is None:
            return
        if tag == "details":
            if self._details_depth:
                self._details_depth -= 1
        elif self._details_depth:
            if tag == "code" and self._in_code:
                self._in_code = False
                self._cur["drawer_codes"].append("".join(self._code_text).strip())
            elif tag == "div" and self._field is not None:
                self._field_depth -= 1
                if self._field_depth == 1 and not self._field_label_done:
                    self._field_label_done = True
                elif self._field_depth <= 0:
                    self._field["label"] = self._field["label"].strip()
                    self._field = None
                    self._field_depth = 0
        elif tag == "a" and self._in_a:
            self._in_a = False
            self._cur["links"].append({
                "href": self._a_attrs.get("href", ""),
                "data_notthott": self._a_attrs.get("data-notthott"),
                "text": "".join(self._a_text).strip(),
            })
        elif tag == "span" and self._in_pips:
            self._in_pips = False
        elif tag == "p" and self._in_prereq:
            self._in_prereq = False
        elif tag == "article":
            self._cur["pips"] = "".join(self._bufs["pips"]).strip()
            self._cur["prereq"] = "".join(self._bufs["prereq"]).strip()
            self._cur["visible_text"] = "".join(self._bufs["visible"]).strip()
            self._cur = None
            self._bufs = None


# --- SQL ground truth ---
try:
    tabs = sql_tabs()
    tab_counts = sql_tab_counts()
    talent_names = sql_talent_names()
except Exception as e:
    report(False, "sql_ground_truth", f"err={e}")
    tabs, tab_counts, talent_names = {}, {}, {}

# --- 1. /talents overview ---
code, body = fetch("/talents")
report(code == 200, "talents_http_200", f"code={code}")
op = OverviewParser()
op.feed(body)
report(bool(op.title.strip()) and bool(op.h1.strip()), "talents_title_h1",
       f"title={op.title.strip()!r} h1={op.h1.strip()!r}")
report(op.tooltips_scripts == 1, "talents_tooltips_script_once", f"count={op.tooltips_scripts}")

expected_by_class = {}
for tid, props in tabs.items():
    cls = props.get("class_name", "")
    mask = int(props.get("class_mask", 0) or 0)
    g = expected_by_class.setdefault(cls, {"class": cls, "mask": mask, "tabs": []})
    g["tabs"].append({
        "id": tid,
        "name": props.get("name", ""),
        "order": int(props.get("order_index", 0) or 0),
        "count": int(tab_counts.get(tid, 0)),
    })
expected_groups = sorted(expected_by_class.values(), key=lambda g: (g["mask"], g["class"]))
for g in expected_groups:
    g["tabs"].sort(key=lambda t: (t["order"], int(t["id"])))

report(len(expected_groups) == 9 and len(op.groups) == 9, "talents_class_groups_9",
       f"rendered={len(op.groups)} sql={len(expected_groups)}")
three_ok = len(op.groups) > 0 and all(len(g["tabs"]) == 3 for g in op.groups)
report(three_ok, "talents_each_group_3_trees",
       f"group_tree_counts={[len(g['tabs']) for g in op.groups]}")
total_links = sum(len(g["tabs"]) for g in op.groups)
report(total_links == 27, "talents_tree_links_27", f"links={total_links}")

# Class/tree (class_name, tree name) pairs cross-check.
sql_pairs = set()
for tid, props in tabs.items():
    sql_pairs.add((props.get("class_name", ""), props.get("name", "")))
rendered_pairs = set()
for g in op.groups:
    for t in g["tabs"]:
        nm = t["text"].strip()
        if nm.startswith("[") and nm.endswith("]"):
            nm = nm[1:-1]
        rendered_pairs.add((g["class"], nm))
report(rendered_pairs == sql_pairs and len(sql_pairs) == 27, "talents_class_tree_pairs_match_sql",
       f"rendered={len(rendered_pairs)} sql={len(sql_pairs)} missing={sorted(sql_pairs - rendered_pairs)[:3]} extra={sorted(rendered_pairs - sql_pairs)[:3]}")

# Structure / order / count text per tree vs SQL.
struct_ok = True
struct_errs = []
if [g["class"] for g in op.groups] != [g["class"] for g in expected_groups]:
    struct_ok = False
    struct_errs.append(f"class_order={[g['class'] for g in op.groups]}")
for eg, rg in zip(expected_groups, op.groups):
    if eg["class"] != rg["class"]:
        continue
    if [t["id"] for t in eg["tabs"]] != [t["id"] for t in rg["tabs"]]:
        struct_ok = False
        struct_errs.append(f"{eg['class']} tree_order={[t['id'] for t in rg['tabs']]}")
    for et, rt in zip(eg["tabs"], rg["tabs"]):
        want_name = et["name"] if et["name"] else "(name not available)"
        if rt["text"] != "[" + want_name + "]":
            struct_ok = False
            struct_errs.append(f"tab {et['id']} link={rt['text']!r} want [{want_name}]")
        if rt["href"] != "/talents/" + et["id"]:
            struct_ok = False
            struct_errs.append(f"tab {et['id']} href={rt['href']!r}")
        if rt["count_text"] != count_text(et["count"]):
            struct_ok = False
            struct_errs.append(f"tab {et['id']} count={rt['count_text']!r} want {count_text(et['count'])!r}")
report(struct_ok, "talents_trees_order_and_counts_vs_sql",
       f"groups={len(op.groups)} errs={struct_errs[:3]}")

total_talents = sum(tab_counts.values())
want_totals = f"{len(expected_groups)} classes · {sum(len(g['tabs']) for g in expected_groups)} talent trees · {count_text(total_talents)}"
totals_ok = want_totals in body
report(totals_ok, "talents_totals_line",
       f"want={want_totals!r} rendered={str('9 classes · 27 talent trees') in body}")

visible_main = "".join(op.visible_texts)
snake_ok = len(visible_main.strip()) > 0 and "_" not in visible_main
report(snake_ok, "talents_visible_no_snake",
       f"underscores={visible_main.count('_')} sample={visible_main[:80]!r}")

# --- 2. Tree pages 41, 61, 81 ---
rendered_icons = set()
prereq_samples = []
for tid in ("41", "61", "81"):
    tprops = tabs.get(tid, {})
    talent_map = sql_talent_rows(tid)
    icons = sql_spell_icons_for_talents(tid)
    code, body = fetch(f"/talents/{tid}")
    tp = TreeParser()
    tp.feed(body)
    report(code == 200, f"tab_{tid}_http_200", f"code={code}")
    report(tp.tooltips_scripts == 1, f"tab_{tid}_tooltips_script_once", f"count={tp.tooltips_scripts}")
    cells = tp.cells
    by_id = {c["id"]: c for c in cells}
    count_ok = len(cells) == len(talent_map) and len(cells) > 0 and set(by_id) == set(talent_map)
    report(count_ok, f"tab_{tid}_cell_count_vs_sql",
           f"rendered={len(cells)} sql={len(talent_map)}")

    name_ok, pips_ok, link_ok, icon_ok, snake_ok2, drawer_ok = True, True, True, True, True, True
    name_errs, pips_errs, link_errs, icon_errs, snake_errs, drawer_errs = [], [], [], [], [], []
    prereq_ok = True
    prereq_errs = []
    for talent_id, props in talent_map.items():
        c = by_id.get(talent_id)
        if c is None:
            name_ok = False
            name_errs.append(f"missing cell {talent_id}")
            continue
        raw_name = props.get("name", "")
        disp = raw_name if raw_name else "(name not available)"
        want_text = "[" + disp + "]"
        sid = str(props.get("spell_id", ""))
        spells = [l for l in c["links"] if l["href"].startswith("/spells/")]
        if len(spells) != 1:
            link_ok = False
            link_errs.append(f"{talent_id} spell links={len(spells)}")
            if not any(l["text"] == want_text for l in c["links"]):
                name_ok = False
                name_errs.append(f"{talent_id} no link text {want_text!r}")
        else:
            lk = spells[0]
            if lk["text"] != want_text:
                name_ok = False
                name_errs.append(f"{talent_id} text={lk['text']!r} want={want_text!r}")
            if lk["href"] != f"/spells/{sid}":
                link_ok = False
                link_errs.append(f"{talent_id} href={lk['href']!r} want /spells/{sid}")
            if lk["data_notthott"] != f"spell:{sid}":
                link_ok = False
                link_errs.append(f"{talent_id} data-notthott={lk['data_notthott']!r} want spell:{sid}")
        ranks = props.get("spell_ranks") or []
        rank_n = len([r for r in ranks if r])
        pip_n = c["pips"].count("●")
        if pip_n != rank_n or len(c["pips"]) != rank_n:
            pips_ok = False
            pips_errs.append(f"{talent_id} pips={pip_n} want={rank_n}")
        want_icon = int(icons.get(talent_id, 0) or 0)
        if want_icon:
            want_src = f"/icons/{want_icon}.png"
            if c["imgs"] != [want_src]:
                icon_ok = False
                icon_errs.append(f"{talent_id} imgs={c['imgs']} want [{want_src}]")
            else:
                rendered_icons.add(want_src)
        elif c["imgs"]:
            icon_ok = False
            icon_errs.append(f"{talent_id} unexpected imgs={c['imgs']}")
        if "_" in c["visible_text"]:
            snake_ok2 = False
            snake_errs.append(f"{talent_id} visible={c['visible_text'][:60]!r}")
        if c["drawers"] != 0 or c["drawer_codes"]:
            drawer_ok = False
            drawer_errs.append(f"{talent_id} drawers={c['drawers']} codes={len(c['drawer_codes'])} want 0")
        if talent_id == next(iter(talent_map)):
            footer = re.search(r"<footer\b[^>]*>(.*?)</footer>", body, re.S)
            openings = re.findall(r'<details\b[^>]*class="[^"<>]*\bprov-drawer\b[^"<>]*"[^>]*>', body)
            exact = '<details class="prov-drawer text-xs">'
            fd = re.search(re.escape(exact) + r"(.*?)</details>", footer.group(1), re.S) if footer else None
            if openings != [exact] or fd is None or "<code>" not in fd.group(1):
                drawer_ok = False
                drawer_errs.append("expected one closed footer provenance drawer with raw values")
            else:
                labels = re.findall(r'<div data-field="[^"]+"[^>]*>\s*<div[^>]*>(.*?)</div>', fd.group(1), re.S)
                if not labels or any(not label.strip() or "_" in label for label in labels):
                    drawer_ok = False
                    drawer_errs.append(f"missing or raw footer labels: {labels!r}")
        # prerequisite text resolved from SQL pairs + prerequisite names
        prq = props.get("prereq_talents") or []
        exp_parts = []
        for p in prq:
            pid = str(p.get("talent_id"))
            rank = p.get("rank")
            pname = talent_names.get(pid, "")
            pdisp = pname if pname else "(name not available)"
            req = rank + 1
            noun = "point" if req == 1 else "points"
            exp_parts.append(f"Requires {req} {noun} in [{pdisp}]")
        expected_text = " · ".join(exp_parts)
        got = c["prereq"]
        if got != expected_text:
            prereq_ok = False
            prereq_errs.append(f"{talent_id} got={got!r} want={expected_text!r}")
        elif expected_text and len(prereq_samples) < 5:
            prereq_samples.append(f"{tid}/{talent_id}:{expected_text}")

    report(name_ok and len(cells) > 0, f"tab_{tid}_names_match_sql", f"cells={len(cells)} errs={name_errs[:3]}")
    report(pips_ok and len(cells) > 0, f"tab_{tid}_pips_match_spell_ranks", f"cells={len(cells)} errs={pips_errs[:3]}")
    report(link_ok and len(cells) > 0, f"tab_{tid}_spell_links_data_notthott", f"cells={len(cells)} errs={link_errs[:3]}")
    report(icon_ok and len(cells) > 0, f"tab_{tid}_icons_vs_sql", f"derivable={len(icons)} errs={icon_errs[:3]}")
    report(drawer_ok and len(cells) > 0, f"tab_{tid}_provenance_drawer", f"cells={len(cells)} errs={drawer_errs[:3]}")
    report(snake_ok2 and len(cells) > 0, f"tab_{tid}_visible_no_underscore", f"errs={snake_errs[:3]}")
    report(prereq_ok and len(cells) > 0, f"tab_{tid}_prereq_resolved", f"errs={prereq_errs[:3]}")
    # h1 + title sanity per tree page
    report(bool(tp.title.strip()) and bool(tp.h1.strip()), f"tab_{tid}_title_h1",
           f"title={tp.title.strip()!r} h1={tp.h1.strip()!r}")

report(len(prereq_samples) >= 5, "prereq_sample_5",
       f"n={len(prereq_samples)} samples={' | '.join(prereq_samples[:5])}")

icon_http_ok = len(rendered_icons) > 0
icon_bad = []
for src in sorted(rendered_icons):
    ic, _ = fetch_bytes(src)
    if ic != 200:
        icon_http_ok = False
        icon_bad.append((src, ic))
report(icon_http_ok, "rendered_icon_sidecars_http_200",
       f"ok={len(rendered_icons) - len(icon_bad)}/{len(rendered_icons)} bad={icon_bad[:3]}")

# --- 3. 404 / invalid id mirrors /zones/abc ---
code9999, _ = fetch("/talents/9999")
report(code9999 == 404, "talents_9999_404", f"code={code9999}")
code_abc, _ = fetch("/talents/abc")
code_zones_abc, _ = fetch("/zones/abc")
report(code_abc == 400 and code_zones_abc == 400 and code_abc == code_zones_abc,
       "talents_abc_400_mirrors_zones",
       f"talents_abc={code_abc} zones_abc={code_zones_abc}")

# --- 4. 467-entity Trait* layer invariants + full 27-tab coverage ---
def sql_layer_invariants():
    rows = sql_rows(
        "WITH t AS ("
        " SELECT entity_id,"
        "  (array_agg(value_json ORDER BY property) FILTER (WHERE property='spell_id'))[1] AS spell_id"
        " FROM public.v_field_provenance WHERE kind='talent' GROUP BY entity_id)"
        " SELECT json_build_object("
        "  'talents', (SELECT count(*) FROM t),"
        "  'empty_names', (SELECT count(*) FROM public.v_field_provenance"
        "                 WHERE kind='talent' AND property='name' AND value_json::text='\"\"'),"
        "  'empty_descriptions', (SELECT count(*) FROM public.v_field_provenance"
        "                 WHERE kind='talent' AND property='description' AND value_json::text='\"\"'),"
        "  'no_spell_id', (SELECT count(*) FROM t WHERE coalesce(spell_id::text,'\"\"') = '\"\"'),"
        "  'no_icon', (SELECT count(*) FROM t LEFT JOIN public.v_field_provenance s"
        "    ON s.kind='spell' AND s.property='icon_id'"
        "   AND s.entity_id = replace(t.spell_id::text,'\"','')"
        "   WHERE s.entity_id IS NULL OR s.value_json = '0')"
        " )::text"
    )
    return rows[0] if rows else {}

try:
    inv = sql_layer_invariants()
    report(
        inv.get("talents") == 467
        and inv.get("empty_names") == 0
        and inv.get("empty_descriptions") == 0
        and inv.get("no_spell_id") == 0
        and inv.get("no_icon") == 0,
        "talent_layer_invariants_467",
        "talents={} empty_names={} empty_descriptions={} no_spell_id={} no_icon={}".format(
            inv.get("talents"), inv.get("empty_names"), inv.get("empty_descriptions"),
            inv.get("no_spell_id"), inv.get("no_icon")),
    )
except Exception as e:
    report(False, "talent_layer_invariants_467", f"err={e}")

# Every one of the 27 tabs must render exactly its SQL talent ids, each with the
# SQL-derived icon; the union must be all 467 (the old layer's empty-name spot
# check is replaced by this full-layer coverage invariant).
coverage_ok = True
coverage_errs = []
icon_mismatch = []
total_rendered = 0
for tid in sorted(tabs, key=lambda x: int(x)):
    tmap = sql_talent_rows(tid)
    icons = sql_spell_icons_for_talents(tid)
    c, body = fetch(f"/talents/{tid}")
    tp = TreeParser()
    tp.feed(body)
    by_id = {cell["id"]: cell for cell in tp.cells}
    if c != 200:
        coverage_ok = False
        coverage_errs.append(f"tab {tid} http={c}")
        continue
    if len(tp.cells) != len(tmap) or set(by_id) != set(tmap):
        coverage_ok = False
        coverage_errs.append(
            f"tab {tid} cells={len(tp.cells)} sql={len(tmap)} "
            f"missing={len(set(tmap) - set(by_id))} extra={len(set(by_id) - set(tmap))}"
        )
    for talent_id in tmap:
        cell = by_id.get(talent_id)
        if cell is None:
            continue
        want_icon = icons.get(talent_id)
        want_src = f"/icons/{want_icon}.png" if want_icon else None
        if want_src is None or cell["imgs"] != [want_src]:
            icon_mismatch.append(f"{tid}/{talent_id} imgs={cell['imgs']} want=[{want_src}]")
    total_rendered += len(tp.cells)

report(
    coverage_ok and not icon_mismatch and total_rendered == 467 and len(tabs) == 27,
    "talent_layer_coverage_467",
    "tabs={} rendered={} icon_mismatches={} errs={} icon_errs={}".format(
        len(tabs), total_rendered, len(icon_mismatch), coverage_errs[:3], icon_mismatch[:3]),
)

# --- 5. Playwright 1440 + 390 on /talents and /talents/41 ---
js_code = r'''
const { chromium } = require('playwright');
const base = process.argv[2];
const out = { results: [] };
(async () => {
  const browser = await chromium.launch({ headless: true });
  const vps = [{ width: 1440, height: 900 }, { width: 390, height: 844 }];
  for (const vp of vps) {
    for (const route of ['/talents', '/talents/41']) {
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
      let hoverOk = false, tipVisible = false, tipText = '', escapeHid = false, fetchStatus = 0, hoverNote = 'n/a';
      if (route === '/talents/41') {
        // Talent cells carry their own tooltip (#talent-tooltip, head/static/talents.js)
        // which intercepts mouseover inside article.talent-cell, so the generic
        // #notthott-tip spell tooltip never shows on this page. Hover the first
        // cell and assert the talent tooltip, its matching spell link, a live
        // spell API 200, and Escape-to-hide.
        const cell = page.locator('article.talent-cell[data-talent-id]').first();
        if (await cell.count() > 0) {
          const spellID = (await cell.getAttribute('data-spell-id')) || '';
          await cell.evaluate(el => el.scrollIntoView({ block: 'center' }));
          await page.waitForTimeout(300);
          const box = await cell.boundingBox();
          if (box) {
            await page.mouse.move(1, 1);
            await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
          }
          try {
            await page.waitForSelector('#talent-tooltip:not([hidden])', { timeout: 10000 });
            await page.waitForTimeout(400);
            tipVisible = await page.evaluate(() => {
              const t = document.getElementById('talent-tooltip');
              return !!(t && !t.hidden && getComputedStyle(t).display !== 'none' && (t.innerText || '').trim().length > 0);
            });
            tipText = await page.locator('#talent-tooltip').innerText();
            const tipLink = page.locator('#talent-tooltip a[href^="/spells/"]').first();
            const tipLinkHref = tipLink.count() ? await tipLink.getAttribute('href') : '';
            hoverOk = tipVisible && tipLinkHref === '/spells/' + spellID;
            fetchStatus = await page.evaluate(async (sid) => {
              try {
                const r = await fetch('/api/v1/spells/' + encodeURIComponent(sid), { credentials: 'omit' });
                return r.status;
              } catch (e) { return 0; }
            }, spellID);
            await page.keyboard.press('Escape');
            await page.waitForTimeout(200);
            escapeHid = await page.evaluate(() => {
              const t = document.getElementById('talent-tooltip');
              return !!(t && t.hidden);
            });
          } catch (e) {
            hoverNote = 'ERR:' + String(e);
          }
        } else {
          hoverNote = 'no talent cell';
        }
      }
      out.results.push({
        route, width: vp.width, pageErrors, overflow, fontCheck,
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
    np = subprocess.run(["node", js_path, BASE], env=node_env, capture_output=True, text=True, timeout=200)
    if np.returncode != 0:
        report(False, "playwright_run", f"rc={np.returncode} stderr={np.stderr[:300]}")
    else:
        pw_data = json.loads(np.stdout.strip().splitlines()[-1])
        for res in pw_data.get("results", []):
            tag = f"pw_{res['route'].strip('/').replace('/', '_')}_{res['width']}"
            layout_ok = (
                len(res["pageErrors"]) == 0
                and res["overflow"] <= 1
                and not res["fontCheck"].get("noMain")
                and res["fontCheck"]["totalBad"] == 0
                and res["fontCheck"]["min"] >= 12
            )
            report(layout_ok, tag + "_layout",
                   f"errs={len(res['pageErrors'])} overflow={res['overflow']} font_min={res['fontCheck'].get('min')} font_bad={res['fontCheck'].get('totalBad')}")
            if res["route"] == "/talents/41":
                tip_ok = res["hoverOk"] and res["tipVisible"] and res["escapeHid"] and res["fetchStatus"] == 200
                report(tip_ok, tag + "_tooltip",
                       f"visible={res['tipVisible']} fetch={res['fetchStatus']} escape_hid={res['escapeHid']} note={res['hoverNote']} tip={res['tipText']!r}")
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
