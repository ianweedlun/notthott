#!/usr/bin/env bash
# verify_annot_vendor_layer2.sh — acceptance criteria for t_43c39d8f
# (shared annotation reader R1 + vendor-depth layer-2 pilot on /vendors/{id}).
#
# Prints one PASS|FAIL line per criterion and exits 0 only when every
# criterion passes. Uses the full route response for density (Method M in
# toolkit/scripts/density_budget.py), the live server for page<->API parity,
# and independent SQL scans for the annotation counts.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CLIENT_DB="${CLIENT_DB:-/home/ian/notthott-data/wowf-1.60.1.71619.sqlite}"
ORACLE_DB="${ORACLE_DB:-/home/ian/notthott-data/oracle-v1.4-2026-12-23.sqlite}"
ANNOT_DB="${ANNOT_DB:-/home/ian/notthott-data/annot-foreverdb-c739c0ab.sqlite}"
VENV_PY="${VENV_PY:-/home/ian/projects/notthott/toolkit/.venv/bin/python}"
if [[ ! -x "$VENV_PY" ]]; then
  if [[ -x "$REPO_ROOT/toolkit/.venv/bin/python" ]]; then
    VENV_PY="$REPO_ROOT/toolkit/.venv/bin/python"
  else
    VENV_PY="$(command -v python3)"
  fi
fi

TMPDIR_WORK="$(mktemp -d /tmp/verify-annot-layer2.XXXXXX)"
SRV_PID=""; SRV_NOFLAG_PID=""
cleanup() {
  if [[ -n "$SRV_PID" ]]; then kill "$SRV_PID" 2>/dev/null || true; fi
  if [[ -n "$SRV_NOFLAG_PID" ]]; then kill "$SRV_NOFLAG_PID" 2>/dev/null || true; fi
  rm -rf "$TMPDIR_WORK"
}
trap cleanup EXIT

OVERALL=0
pass() { echo "PASS $1 $2 $3"; }
fail() { echo "FAIL $1 $2 $3"; OVERALL=1; }

echo "HOST $(hostname) BRANCH $(git -C "$REPO_ROOT" rev-parse --abbrev-ref HEAD) SHA $(git -C "$REPO_ROOT" rev-parse HEAD) DATE $(date -u +%Y-%m-%dT%H:%M:%SZ)"

# ---------------------------------------------------------------- C1 focused unit tests
C1_LOG="$TMPDIR_WORK/focused.log"
if (cd "$REPO_ROOT/toolkit" && "$VENV_PY" -m unittest tests.test_annot_store tests.test_annot_vendor_layer2) >"$C1_LOG" 2>&1; then
  C1_RAN="$(grep -E '^Ran [0-9]+ tests' "$C1_LOG" | tail -n 1 | sed -E 's/^Ran ([0-9]+) tests.*/\1/')"
  pass C1_unit_tests_focused "tests=${C1_RAN:-?} failures=0" "failures=0"
else
  C1_RAN="$(grep -E '^Ran [0-9]+ tests' "$C1_LOG" | tail -n 1 || echo 'Ran ? tests')"
  fail C1_unit_tests_focused "tests=${C1_RAN} failures>0" "failures=0"
  tail -n 20 "$C1_LOG" >&2
fi

# ---------------------------------------------------------------- live servers
PORT="$("$VENV_PY" -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')"
PORT2="$("$VENV_PY" -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')"
RATE_JSON='{"default":100000,"search":100000,"ask":100000}'

PYTHONPATH="$REPO_ROOT/toolkit" "$VENV_PY" -m notthott serve \
  --db "$CLIENT_DB" --oracle "$ORACLE_DB" --annot-foreverdb-db "$ANNOT_DB" \
  --host 127.0.0.1 --port "$PORT" --rate-limits "$RATE_JSON" \
  --audit "$TMPDIR_WORK/audit1.jsonl" --log "$TMPDIR_WORK/access1.log" >/dev/null 2>&1 &
SRV_PID=$!
PYTHONPATH="$REPO_ROOT/toolkit" "$VENV_PY" -m notthott serve \
  --db "$CLIENT_DB" --oracle "$ORACLE_DB" \
  --host 127.0.0.1 --port "$PORT2" --rate-limits "$RATE_JSON" \
  --audit "$TMPDIR_WORK/audit2.jsonl" --log "$TMPDIR_WORK/access2.log" >/dev/null 2>&1 &
SRV_NOFLAG_PID=$!

for _ in $(seq 1 80); do
  if curl -sf "http://127.0.0.1:${PORT}/api/v1/manifest" >/dev/null 2>&1 && \
     curl -sf "http://127.0.0.1:${PORT2}/api/v1/manifest" >/dev/null 2>&1; then
    break
  fi
  sleep 0.25
done

export REPO_ROOT CLIENT_DB ORACLE_DB ANNOT_DB PORT PORT2 VENV_PY

if ! "$VENV_PY" - <<'PY'
import html
import json
import os
import sqlite3
import subprocess
import sys
import urllib.error
import urllib.request
from pathlib import Path

ROOT = Path(os.environ["REPO_ROOT"])
sys.path.insert(0, str(ROOT / "toolkit"))
sys.path.insert(0, str(ROOT / "toolkit" / "scripts"))
from notthott import annot_store, vendors_surface  # noqa: E402
import density_budget  # noqa: E402

PORT = int(os.environ["PORT"])
PORT2 = int(os.environ["PORT2"])
ANNOT_DB = Path(os.environ["ANNOT_DB"])
ORACLE_DB = Path(os.environ["ORACLE_DB"])
CLIENT_DB = Path(os.environ["CLIENT_DB"])
COMMIT = "c739c0abd6a98f0e31c386e0c980b3390ca6abd8"
TAG = "v2026.12.22.302"
RETRIEVED = "2026-12-22T19:46:03.431911+00:00"
HEADING = "annot:foreverdb-addon (server-derived + recorded, source not recorded per field)"

overall = 0


def report(name: str, ok: bool, measured: str, threshold: str) -> None:
    global overall
    print(f"{'PASS' if ok else 'FAIL'} {name} {measured} {threshold}")
    if not ok:
        overall = 1


def get(port: int, path: str) -> tuple[int, str]:
    url = f"http://127.0.0.1:{port}{path}"
    try:
        with urllib.request.urlopen(url, timeout=30) as r:
            return r.status, r.read().decode("utf-8")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8")


def sql_annotation_counts(db: Path, npc_id: int) -> dict:
    conn = sqlite3.connect(f"file:{db}?mode=ro", uri=True)
    try:
        def scan(table: str):
            npcs = entries = 0
            items: set[str] = set()
            for (vj,) in conn.execute(f'SELECT value_json FROM "{table}"').fetchall():
                npcs += 1
                d = json.loads(vj)
                entries += len(d)
                items.update(d.keys())
            return npcs, entries, len(items)

        def vendor(table: str):
            row = conn.execute(
                f'SELECT value_json FROM "{table}" WHERE entity_key = ?', (str(npc_id),)
            ).fetchone()
            return json.loads(row[0]) if row else {}

        vp_npcs, vp_entries, vp_items = scan("vp")
        vlim_npcs, vlim_entries, vlim_items = scan("vlim")
        vp_v, vlim_v = vendor("vp"), vendor("vlim")
        return {
            "vp_entries": len(vp_v),
            "vp_items": len({str(k) for k in vp_v}),
            "vp_unknown_price_entries": sum(
                1 for val in vp_v.values() if isinstance(val, list) and val and val[0] == 0
            ),
            "vlim_entries": len(vlim_v),
            "vlim_items": len({str(k) for k in vlim_v}),
            "store_vp_npcs": vp_npcs,
            "store_vp_entries": vp_entries,
            "store_vp_items": vp_items,
            "store_vlim_npcs": vlim_npcs,
            "store_vlim_entries": vlim_entries,
            "store_vlim_items": vlim_items,
        }
    finally:
        conn.close()


def counts_html(c: dict) -> str:
    return (
        f'<p class="sources-sample-lead">This vendor: vp {c["vp_entries"]:,} entries / '
        f'{c["vp_items"]:,} items ({c["vp_unknown_price_entries"]:,} unknown price) · '
        f'vlim {c["vlim_entries"]:,} entries / {c["vlim_items"]:,} items.</p>'
        f'<p class="sources-sample-lead">Store totals: vp {c["store_vp_npcs"]:,} NPCs / '
        f'{c["store_vp_entries"]:,} entries / {c["store_vp_items"]:,} items · '
        f'vlim {c["store_vlim_npcs"]:,} NPCs / {c["store_vlim_entries"]:,} entries / '
        f'{c["store_vlim_items"]:,} items.</p>'
    )


# ------------------------------------------------------------------ C2 provenance pins
conn = annot_store.open_store(ANNOT_DB)
prov = annot_store.provenance(conn) if conn is not None else None
c2_ok = (
    prov is not None
    and prov.get("name") == "annot:foreverdb-addon"
    and prov.get("source_commit") == COMMIT
    and prov.get("release_tag") == TAG
    and prov.get("source_build") == "1.60.1.71542"
    and prov.get("retrieved_at") == RETRIEVED
    and prov.get("honesty") == "server-derived + recorded; source not recorded per field"
)
report(
    "C2_provenance_pins",
    c2_ok,
    f"layer={prov and prov.get('name')} build={prov and prov.get('source_build')} "
    f"commit={(prov and prov.get('source_commit') or '')[:8]} tag={prov and prov.get('release_tag')}",
    "annot:foreverdb-addon/1.60.1.71542/c739c0ab/v2026.12.22.302",
)

# ------------------------------------------------------------------ C3 store counts SQL exact
counts = annot_store.store_counts(conn if conn is not None else None)
sql66 = sql_annotation_counts(ANNOT_DB, 66)
sql_store = {k: sql66[k] for k in sql66 if k.startswith("store_")}
c3_ok = (
    counts == {"vp_npcs": 615, "vp_entries": 9207, "vp_items": 1754,
               "vlim_npcs": 296, "vlim_entries": 1038, "vlim_items": 341}
    and sql_store == {"store_vp_npcs": counts["vp_npcs"],
                      "store_vp_entries": counts["vp_entries"],
                      "store_vp_items": counts["vp_items"],
                      "store_vlim_npcs": counts["vlim_npcs"],
                      "store_vlim_entries": counts["vlim_entries"],
                      "store_vlim_items": counts["vlim_items"]}
)
report(
    "C3_store_counts_sql_exact",
    c3_ok,
    f"vp={counts['vp_npcs']}/{counts['vp_entries']}/{counts['vp_items']} "
    f"vlim={counts['vlim_npcs']}/{counts['vlim_entries']}/{counts['vlim_items']}",
    "vp=615/9207/1754 vlim=296/1038/341",
)

# ------------------------------------------------------------------ C4 read-only assertion
write_refused = 0
if conn is not None:
    try:
        conn.execute("INSERT INTO vp (entity_key, value_json) VALUES ('x', '{}')")
    except sqlite3.OperationalError:
        write_refused = 1
report("C4_reader_read_only", write_refused == 1, f"writes_allowed={1 - write_refused}", "writes_allowed=0")
if conn is not None:
    conn.close()

# ------------------------------------------------------------------ C5 API annotation block (vendor 66)
st66, raw66 = get(PORT, "/api/v1/vendors/66")
api66 = json.loads(raw66) if st66 == 200 else {}
ann66 = api66.get("annotation", {})
sql_66 = sql_annotation_counts(ANNOT_DB, 66)
c5_ok = (
    st66 == 200
    and ann66.get("availability") == "available"
    and ann66.get("layer", {}).get("name") == "annot:foreverdb-addon"
    and ann66.get("layer", {}).get("source_build") == "1.60.1.71542"
    and ann66.get("counts") == sql_66
    and ann66.get("counts", {}).get("vp_entries") == 21
    and ann66.get("counts", {}).get("vlim_entries") == 1
    and ann66.get("not_imported_tables") == ["vend", "fvend", "nsvc"]
)
report(
    "C5_api_annotation_block_66",
    c5_ok,
    f"status={st66} availability={ann66.get('availability')} "
    f"vp={ann66.get('counts', {}).get('vp_entries')}/{ann66.get('counts', {}).get('vp_items')} "
    f"vlim={ann66.get('counts', {}).get('vlim_entries')}",
    "status=200 availability=available vp=21/21 vlim=1",
)

# ------------------------------------------------------------------ C6 EG index count unchanged
sti, rawi = get(PORT, "/api/v1/vendors")
apii = json.loads(rawi) if sti == 200 else {}
oc = sqlite3.connect(f"file:{ORACLE_DB}?mode=ro", uri=True)
ora_vendors = oc.execute("SELECT COUNT(*) FROM oracle_vendors").fetchone()[0]
ora_stock = oc.execute("SELECT COUNT(*) FROM oracle_vendor_stock").fetchone()[0]
oc.close()
c6_ok = (
    sti == 200
    and apii.get("counts", {}).get("vendors") == 68
    and apii.get("counts", {}).get("stock_entries") == 1062
    and apii.get("counts", {}).get("vendors") == ora_vendors
    and apii.get("counts", {}).get("stock_entries") == ora_stock
    and "annotation" not in apii
)
report(
    "C6_eg_index_unchanged",
    c6_ok,
    f"vendors={apii.get('counts', {}).get('vendors')}/{ora_vendors} "
    f"stock_entries={apii.get('counts', {}).get('stock_entries')}/{ora_stock}",
    "vendors=68 stock_entries=1062 sql_equal=yes",
)

# ------------------------------------------------------------------ C7 price conflict visible (real sample)
st12, raw12 = get(PORT, "/api/v1/vendors/12793")
api12 = json.loads(raw12) if st12 == 200 else {}
h12st, html12 = get(PORT, "/vendors/12793")
vp12 = {r["item_id"]: r for r in api12.get("annotation", {}).get("vp", [])}
conflict = (vp12.get(18607) or {}).get("conflict") or {}
stock12 = {s["item_id"]: s for s in api12.get("stock", [])}
c7_ok = (
    st12 == 200
    and h12st == 200
    and conflict.get("annotation_copper") == 45000
    and conflict.get("eg_costs_copper") == [50000]
    and stock12.get(18607, {}).get("costs_raw") == {"5": 50000}
    and "annotation 4g 50s vs EG recorded 5g" in html12
    and "both shown; no layer preferred" in html12
)
report(
    "C7_price_conflict_visible",
    c7_ok,
    f"annotation={conflict.get('annotation_copper')} eg_costs={conflict.get('eg_costs_copper')} "
    f"html_conflict={'annotation 4g 50s vs EG recorded 5g' in html12}",
    "annotation=45000 eg_costs=[50000] html_conflict=True",
)

# ------------------------------------------------------------------ C8 annotation-only vendor (5193)
st51, raw51 = get(PORT, "/api/v1/vendors/5193")
api51 = json.loads(raw51) if st51 == 200 else {}
ann51 = api51.get("annotation", {})
sql_51 = sql_annotation_counts(ANNOT_DB, 5193)
h51st, html51 = get(PORT, "/vendors/5193")
c8_ok = (
    st51 == 200
    and h51st == 200
    and api51.get("eg_present") is False
    and ann51.get("availability") == "available"
    and ann51.get("counts") == sql_51
    and ann51.get("counts", {}).get("vp_entries") == 1
    and ann51.get("counts", {}).get("vlim_entries") == 0
    and f"<h2>{HEADING}</h2>" in html51
    and counts_html(ann51["counts"]) in html51
    and "Guild Tabard" in html51
    and "<th>vp entry (positional)</th>" in html51
    and "Not in the EG Link recorded-vendor sample" in html51
)
report(
    "C8_annotation_only_vendor_5193",
    c8_ok,
    f"api_status={st51} page_status={h51st} eg_present={api51.get('eg_present')} "
    f"vp={ann51.get('counts', {}).get('vp_entries')} heading={f'<h2>{HEADING}</h2>' in html51}",
    "status=200/200 eg_present=False vp=1 heading=True",
)

# ------------------------------------------------------------------ C9 page<->API parity (/vendors/66, JS-off raw HTML)
h66st, html66 = get(PORT, "/vendors/66")
ann66_vp = ann66.get("vp", [])
ann66_vlim = ann66.get("vlim", [])
has_unknown = any(r.get("price", {}).get("state") == "unknown" for r in ann66_vp)
has_conflict = any(r.get("conflict") for r in ann66_vp)
price_cells_ok = all(
    (
        vendors_surface.format_copper_amount(int(r["price"]["copper"])) in html66
        if r.get("price", {}).get("state") == "recorded"
        else "unknown (not free)" in html66
    )
    for r in ann66_vp
)
parity_ok = (
    h66st == 200
    and f"<h2>{HEADING}</h2>" in html66
    and counts_html(ann66["counts"]) in html66
    and all(
        html.escape(r.get("name") or f"item #{r['item_id']}") in html66
        and html.escape(json.dumps(r["values"], ensure_ascii=False, separators=(", ", ": "))) in html66
        for r in ann66_vp
    )
    and all(
        html.escape(r.get("name") or f"item #{r['item_id']}") in html66
        for r in ann66_vlim
    )
    and price_cells_ok
    and (("unknown (not free)" in html66) == has_unknown)
    and (("both shown; no layer preferred" in html66) == has_conflict)
    and "Not imported: vend, fvend, nsvc" in html66
)
report(
    "C9_page_api_parity_66",
    parity_ok,
    f"page_status={h66st} vp_rows={len(ann66_vp)} vlim_rows={len(ann66_vlim)} "
    f"unknown={has_unknown} conflicts={has_conflict} matched={parity_ok}",
    "page_status=200 vp_rows=21 vlim_rows=1 matched=True",
)

# ------------------------------------------------------------------ C10 missing flag honest state
st66n, raw66n = get(PORT2, "/api/v1/vendors/66")
api66n = json.loads(raw66n) if st66n == 200 else {}
ann66n = api66n.get("annotation", {})
h66nst, html66n = get(PORT2, "/vendors/66")
st51n, _ = get(PORT2, "/api/v1/vendors/5193")
c10_ok = (
    st66n == 200
    and h66nst == 200
    and ann66n.get("availability") == "unavailable"
    and ann66n.get("reason") == "annotation_layer_not_configured"
    and ann66n.get("layer") is None
    and ann66n.get("vp") == []
    and "Annotation layer not configured" in html66n
    and "No annotation data is claimed" in html66n
    and st51n == 404
)
report(
    "C10_missing_flag_honest_state",
    c10_ok,
    f"status={st66n} availability={ann66n.get('availability')} reason={ann66n.get('reason')} "
    f"annotation_only_status={st51n}",
    "status=200 availability=unavailable reason=annotation_layer_not_configured annotation_only=404",
)

# ------------------------------------------------------------------ C11 density gate (full response)
d66 = density_budget.measure_html(html66)
d51 = density_budget.measure_html(html51)
budget = json.loads((ROOT / "toolkit" / "density-budget.json").read_text("utf-8"))
b66 = next(r for r in budget["routes"] if r["route"] == "/vendors/66")
c11_ok = (
    d66["reading"] == b66["now"]["reading"] == b66["max_reading"]
    and d66["reading"] <= 800
    and d66["hidden_in_closed_details"] == b66["now"]["hidden_in_closed_details"]
    and d66["dom"] == b66["now"]["dom"]
    and d51["reading"] <= 800
)
report(
    "C11_density_vendors_66",
    c11_ok,
    f"reading={d66['reading']} budget_now={b66['now']['reading']} cap=800 "
    f"hidden={d66['hidden_in_closed_details']} dom={d66['dom']} vendors5193_reading={d51['reading']}",
    f"reading={b66['now']['reading']} cap=800 vendors5193_reading<=800",
)

# ------------------------------------------------------------------ C12 detector gate both widths
env = dict(os.environ)
env["TMPDIR"] = "/tmp/imp-tmp"
Path("/tmp/imp-tmp").mkdir(parents=True, exist_ok=True)
det_results = []
det_ok = True
for route in ("/vendors/66", "/vendors/5193"):
    for vp in ("1440x900", "390x844"):
        try:
            proc = subprocess.run(
                ["npx", "--yes", "impeccable@latest", "detect",
                 f"http://127.0.0.1:{PORT}{route}", "--json", "--viewport", vp],
                capture_output=True, text=True, timeout=240, env=env,
            )
            findings = json.loads(proc.stdout or "[]")
            n = len(findings)
        except Exception as exc:  # noqa: BLE001
            n = -1
            findings = [{"error": str(exc)}]
        det_results.append(f"{route}@{vp}={n}")
        if n != 0:
            det_ok = False
report(
    "C12_detector_both_widths",
    det_ok,
    " ".join(det_results),
    "findings=0 all four route/width checks",
)

# ------------------------------------------------------------------ C13 OpenAPI regenerated
proc = subprocess.run(
    [sys.executable, str(ROOT / "toolkit" / "scripts" / "generate_openapi_json.py")],
    capture_output=True, text=True, timeout=120,
)
diff = subprocess.run(
    ["git", "-C", str(ROOT), "diff", "--exit-code", "--", "toolkit/notthott/data/openapi.json"],
    capture_output=True, text=True,
)
spec = json.loads((ROOT / "toolkit" / "notthott" / "data" / "openapi.json").read_text("utf-8"))
has_ann = "VendorAnnotation" in spec["components"]["schemas"]
c13_ok = proc.returncode == 0 and diff.returncode == 0 and len(spec["paths"]) == 30 and has_ann
report(
    "C13_openapi_regenerated",
    c13_ok,
    f"generator_exit={proc.returncode} diff_exit={diff.returncode} paths={len(spec['paths'])} "
    f"VendorAnnotation={has_ann}",
    "generator_exit=0 diff_exit=0 paths=30 VendorAnnotation=True",
)

# ------------------------------------------------------------------ C14 scope: no private data in diff
base = subprocess.run(
    ["git", "-C", str(ROOT), "merge-base", "origin/main", "HEAD"],
    capture_output=True, text=True,
)
base_ref = base.stdout.strip() or "HEAD~1"
names = subprocess.run(
    ["git", "-C", str(ROOT), "diff", "--name-only", f"{base_ref}..HEAD"],
    capture_output=True, text=True,
)
changed = [n for n in names.stdout.splitlines() if n.strip()]
forbidden_suffix = (".sqlite", ".db", ".sqlite3", ".gz", ".zip", ".png", ".webp", ".csv", ".jsonl")
data_like = [n for n in changed if n.lower().endswith(forbidden_suffix)]
allowed = {
    "toolkit/notthott/annot_store.py",
    "toolkit/notthott/vendors_surface.py",
    "toolkit/notthott/server.py",
    "toolkit/notthott/cli.py",
    "toolkit/openapi.yaml",
    "toolkit/notthott/data/openapi.json",
    "toolkit/density-budget.json",
    "toolkit/tests/test_annot_store.py",
    "toolkit/tests/test_annot_vendor_layer2.py",
    "toolkit/tests/test_density_budget.py",
    "scripts/verify_annot_vendor_layer2.sh",
}
outside = sorted(set(changed) - allowed)
c14_ok = not data_like and not outside
report(
    "C14_scope_no_private_data",
    c14_ok,
    f"changed_files={len(changed)} data_like={len(data_like)} outside_allowed={len(outside)}",
    "data_like=0 outside_allowed=0",
)
if outside:
    print(f"FAIL C14_scope_detail outside={outside}")

sys.exit(overall)
PY
then
  OVERALL=1
fi

# ---------------------------------------------------------------- C15 full test suite
C15_LOG="$TMPDIR_WORK/fullsuite.log"
if (cd "$REPO_ROOT/toolkit" && "$VENV_PY" -m unittest discover -s tests) >"$C15_LOG" 2>&1; then
  C15_RAN="$(grep -E '^Ran [0-9]+ tests' "$C15_LOG" | tail -n 1 | sed -E 's/^Ran ([0-9]+) tests.*/\1/')"
  pass C15_full_suite "tests=${C15_RAN:-?} failures=0" "exit=0 failures=0"
else
  C15_RAN="$(grep -E '^Ran [0-9]+ tests' "$C15_LOG" | tail -n 1 || echo 'Ran ? tests')"
  fail C15_full_suite "${C15_RAN} failures>0" "exit=0 failures=0"
  tail -n 30 "$C15_LOG" >&2
fi

exit "$OVERALL"
