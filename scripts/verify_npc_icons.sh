#!/usr/bin/env bash
# verify_npc_icons.sh — NPC icon Slice A (t_f70bb185).
#
# Proves the generated npc_icons.json (540 ids: 34 portrait / 506 family) is
# wired end to end:
#   C1 regeneration: scripts/gen_npc_icons.py reproduces the committed artifact
#     byte-for-byte from the pinned read-only exports (counts + id-list hashes).
#   C2 /npcs full sweep (all 317 pages, 15,817 rows): exactly 540 rows carry an
#     icon tile, 15,277 carry none, 0 broken images (every /icons/<fdid>.png is
#     200 image/png with a decodable PNG), and the 540 tile ids equal the
#     artifact ids.
#   C3 /api/v1/npcs/{id} parity for all 540 (media.icon_id/tier/url/source exact,
#     exact key set) plus the honest zero state for a no-icon NPC (1213):
#     icon_id 0, tier none, no icon_url.
#   C4 10 sampled NPCs (5 portrait / 3 family / 2 none): the HTML list tile and
#     the API media block agree exactly (src/alt/tier), and vs the base build the
#     only JSON difference is the added "media" key (additive-only).
#   C5 the 12-record /npcs list exclusion is named, not assumed: the 12 oracle
#     ids missing from the list all have a NULL/empty oracle name and none is in
#     the 540.
#   C6 density: /npcs?page=300 (a page that has icons) keeps the base reading
#     and DOM, and the untouched record route /npcs/2671 keeps its base reading.
#
# Env:
#   PORT              self-start preview port (default 19071; 1024-65535, != 8123)
#   DSN               PostgreSQL DSN (default oracle_v3_f1_b777b9da; read-only forced)
#   EXTERNAL_BASE     GET-only probe against an already-running server (no build/start)
#   BASE_BASE_URL     base build for the additive/density diff (default http://127.0.0.1:8123)
#   ICONS_DIR         icon sidecar (default /home/ian/notthott-icons)
#   ORACLE_DB         pinned oracle sqlite for the 12-id exclusion (default v1.3)
#   WORK              scratch dir (default mktemp -d; set it to an ext4 path on
#                     machines where /tmp is a full tmpfs)
# Exits 0 only when every check passes; one `PASS|FAIL <id> ...` line per check.
set -euo pipefail

ROOT="$(git rev-parse --show-toplevel)"
PORT="${PORT:-19071}"
DSN="${DSN:-dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
BASE_BASE_URL="${BASE_BASE_URL:-http://127.0.0.1:8123}"
ICONS_DIR="${ICONS_DIR:-/home/ian/notthott-icons}"
MAP_ART_DIR="${MAP_ART_DIR:-/home/ian/notthott-maps/zone/art}"
MODELS_DIR="${MODELS_DIR:-/home/ian/notthott-artifacts/models-71542}"
ORACLE_DB="${ORACLE_DB:-/home/ian/notthott-data/oracle-v1.3-2026-12-23.sqlite}"
ARTIFACT="$ROOT/head/internal/surfaces/records/npc_icons.json"
GEN="$ROOT/scripts/gen_npc_icons.py"
export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

if [[ -z "${WORK:-}" ]]; then
  WORK="$(mktemp -d "${TMPDIR:-/tmp}/verify-npc-icons.XXXXXX")"
fi
mkdir -p "$WORK"
SERVER_PID=""

cleanup() {
  if [[ -n "$SERVER_PID" ]] && kill -0 "$SERVER_PID" 2>/dev/null; then
    kill "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  if [[ -z "${KEEP_WORK:-}" ]]; then
    rm -rf "$WORK"
  fi
}
trap cleanup EXIT INT TERM

if [[ "$PORT" == "8123" ]]; then
  echo "FAIL refused_port_range port=$PORT (production port 8123 is never used)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi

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
  if ! (cd "$ROOT/head" && go build -o "$WORK/notthott" ./cmd/notthott); then
    echo "FAIL build_preview exit_nonzero"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi
  DSN_RO="$DSN"
  case "$DSN_RO" in
    *"options="*) ;;
    *) DSN_RO="$DSN_RO options='-c default_transaction_read_only=on'" ;;
  esac
  EXTRA_ARGS=()
  if [[ -d "$MAP_ART_DIR" ]]; then EXTRA_ARGS+=(--map-art-dir "$MAP_ART_DIR"); fi
  if [[ -d "$MODELS_DIR" ]]; then EXTRA_ARGS+=(--models-dir "$MODELS_DIR"); fi
  NOTTHOTT_ICONS_DIR="$ICONS_DIR" "$WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT}" \
    --icons-dir "$ICONS_DIR" "${EXTRA_ARGS[@]}" >"$WORK/server.log" 2>&1 &
  SERVER_PID=$!
  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/npcs" 2>/dev/null || true)"
    if [[ "$CODE" == "200" ]]; then READY=1; break; fi
    if ! kill -0 "$SERVER_PID" 2>/dev/null; then
      echo "FAIL server_process_exited_early"
      tail -20 "$WORK/server.log" || true
      echo "SUMMARY pass_count=0 fail_count=1"
      exit 1
    fi
    sleep 0.2
  done
  if [[ "$READY" != "1" ]]; then
    echo "FAIL server_ready_timeout port=$PORT"
    tail -20 "$WORK/server.log" || true
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi
fi

python3 - "$BASE_URL" "$BASE_BASE_URL" "$ARTIFACT" "$GEN" "$ICONS_DIR" "$ORACLE_DB" "$WORK" "$ROOT" <<'PY' || exit 1
import json
import os
import re
import sqlite3
import subprocess
import sys
import urllib.error
import urllib.request
import zlib

BASE = sys.argv[1].rstrip("/")
BASE_BASE = sys.argv[2].rstrip("/")
ARTIFACT = sys.argv[3]
GEN = sys.argv[4]
ICONS_DIR = sys.argv[5]
ORACLE_DB = sys.argv[6]
WORK = sys.argv[7]
ROOT = sys.argv[8]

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


def fetch(path, base=BASE, timeout=60):
    try:
        req = urllib.request.Request(base + path, method="GET")
        with urllib.request.urlopen(req, timeout=timeout) as r:
            return r.status, dict(r.headers), r.read()
    except urllib.error.HTTPError as e:
        return e.code, dict(e.headers), e.read()
    except Exception as e:  # noqa: BLE001
        return 0, {}, str(e).encode("utf-8", "replace")


def fetch_text(path, base=BASE):
    code, _hdr, raw = fetch(path, base)
    return code, raw.decode("utf-8", "replace")


def png_decodes(raw: bytes) -> bool:
    """Stdlib PNG structure/decode check (equivalent to naturalWidth > 0)."""
    if raw[:8] != b"\x89PNG\r\n\x1a\n":
        return False
    i = 8
    width = height = None
    idat = b""
    while i + 8 <= len(raw):
        ln = int.from_bytes(raw[i : i + 4], "big")
        typ = raw[i + 4 : i + 8]
        data = raw[i + 8 : i + 8 + ln]
        if typ == b"IHDR":
            width = int.from_bytes(data[0:4], "big")
            height = int.from_bytes(data[4:8], "big")
        elif typ == b"IDAT":
            idat += data
        elif typ == b"IEND":
            break
        i += 12 + ln
    if not width or not height:
        return False
    try:
        zlib.decompress(idat)
    except Exception:  # noqa: BLE001
        return False
    return True


# ---- C1: regeneration is byte-identical and carries the pinned counts -------
regen = os.path.join(WORK, "npc_icons.generated.json")
r = subprocess.run(
    [sys.executable, GEN, "--out", regen],
    capture_output=True, text=True, timeout=300,
)
if r.returncode != 0:
    report(False, "C1_regen", r.stderr[-500:])
else:
    committed = open(ARTIFACT, encoding="utf-8").read()
    regenerated = open(regen, encoding="utf-8").read()
    report(committed == regenerated, "C1_regen", "byte-identical to committed artifact")
    doc = json.loads(regenerated)
    c = doc.get("counts", {})
    report(
        c.get("portrait") == 34 and c.get("family") == 506 and c.get("union") == 540,
        "C1_counts",
        f"portrait={c.get('portrait')} family={c.get('family')} union={c.get('union')}",
    )
    report(
        doc.get("id_list_sha256", {}).get("union")
        == "93474b79af057491e6bdb0b3d7aaa59f6178f153cd07a351331c9f8a279d14d9",
        "C1_union_hash",
        "union id-list sha256 matches the brief pin",
    )
    entries = doc.get("entries", [])
    report(len(entries) == 540, "C1_entries", f"entries={len(entries)}")
    report(
        all(e.get("fdid", 0) > 0 for e in entries)
        and all(e.get("tier") in ("portrait", "family") for e in entries)
        and all(set(e) == {"npc_id", "tier", "fdid", "sha256"} for e in entries),
        "C1_shape",
        "every entry {npc_id,tier,fdid,sha256}, fdid>0, tier in portrait/family (no names/art)",
    )
    expected = {e["npc_id"]: e for e in entries}

# ---- C2: full /npcs sweep ---------------------------------------------------
page = 1
seen_ids = {}
icon_rows = 0
no_icon_rows = 0
icon_fds = set()
total_claimed = None
page_icons = {}
sweep_ok = True
while True:
    code, body = fetch_text(f"/npcs?page={page}")
    if code != 200:
        report(False, "C2_sweep_status", f"page {page} HTTP {code}")
        sweep_ok = False
        break
    m = re.search(r"Showing <strong>(\d+)–(\d+)</strong> of <strong>([\d,]+)</strong>", body)
    if m:
        total_claimed = int(m.group(3).replace(",", ""))
    rows = re.findall(r'<li class="px-4 py-2\.5.*?</li>', body, re.DOTALL)
    if not rows:
        break
    for li in rows:
        mid = re.search(r'href="/npcs/(\d+)"', li)
        if not mid:
            continue
        nid = int(mid.group(1))
        if nid in seen_ids:
            report(False, "C2_duplicate_id", f"npc {nid} rendered on multiple pages")
            sweep_ok = False
            continue
        seen_ids[nid] = page
        imgs = re.findall(r'src="/icons/(\d+)\.png"', li)
        tiers = re.findall(r'data-icon-tier="(portrait|family)"', li)
        if imgs:
            icon_rows += 1
            icon_fds.update(imgs)
            alt = re.search(r'alt="([^"]*)"', li)
            page_icons[nid] = {
                "src": f"/icons/{imgs[0]}.png",
                "tier": tiers[0] if tiers else "",
                "alt": alt.group(1) if alt else "",
            }
        else:
            no_icon_rows += 1
    if total_claimed is not None and page * 50 >= total_claimed:
        break
    page += 1
    if page > 1000:
        report(False, "C2_sweep_cap", "page cap exceeded")
        sweep_ok = False
        break

report(sweep_ok, "C2_sweep_completed", f"pages={page}")
report(total_claimed == 15817, "C2_total_rows", f"served={total_claimed} want=15817")
report(len(seen_ids) == 15817, "C2_unique_ids", f"unique={len(seen_ids)} want=15817")
report(icon_rows == 540, "C2_icon_rows", f"icon_rows={icon_rows} want=540")
report(no_icon_rows == 15277, "C2_no_icon_rows", f"no_icon_rows={no_icon_rows} want=15277")
report(len(page_icons) == 540, "C2_unique_icon_ids", f"unique={len(page_icons)} want=540")
report(set(page_icons) == set(expected), "C2_ids_equal_artifact", "540 tile ids == artifact ids")
report(len(icon_fds) == 36, "C2_unique_fdids", f"unique_fdids={len(icon_fds)} want=36")

# every icon URL: 200 image/png and decodable; no /icons/0.png
broken = []
bad_type = []
for fdid in sorted(icon_fds, key=int):
    if int(fdid) == 0:
        broken.append(fdid)
        continue
    code, hdr, raw = fetch(f"/icons/{fdid}.png")
    ctype = hdr.get("Content-Type", "")
    if code != 200 or not ctype.startswith("image/png"):
        bad_type.append((fdid, code, ctype))
        continue
    if not png_decodes(raw):
        broken.append(fdid)
report(not broken and not bad_type, "C2_icons_fetchable",
       f"broken={len(broken)} bad_type={len(bad_type)} unique_checked={len(icon_fds)}")
if bad_type:
    report(False, "C2_icon_types", str(bad_type[:5]))

# ---- C3: API parity for all 540 + honest zero state -------------------------
api_errors = []
for nid, e in sorted(expected.items()):
    code, body = fetch_text(f"/api/v1/npcs/{nid}")
    if code != 200:
        api_errors.append((nid, "http", code))
        continue
    try:
        media = json.loads(body).get("media")
    except Exception:  # noqa: BLE001
        api_errors.append((nid, "json", None))
        continue
    want_url = f"/icons/{e['fdid']}.png"
    if not isinstance(media, dict):
        api_errors.append((nid, "no_media", None))
        continue
    if media.get("icon_id") != e["fdid"] or media.get("icon_tier") != e["tier"]:
        api_errors.append((nid, "mismatch", media))
        continue
    if media.get("icon_url") != want_url or media.get("icon_source") != "world:eglink":
        api_errors.append((nid, "url/source", media))
        continue
    if set(media) != {"icon_id", "icon_tier", "icon_source", "icon_url"}:
        api_errors.append((nid, "keys", sorted(media)))
report(not api_errors, "C3_api_parity_540",
       f"errors={len(api_errors)} " + (str(api_errors[:3]) if api_errors else ""))

# zero state for a no-icon NPC (1213 per the brief)
code, body = fetch_text("/api/v1/npcs/1213")
zero_ok = False
zero_media = None
if code == 200:
    zero_media = json.loads(body).get("media", {})
    zero_ok = (
        zero_media.get("icon_id") == 0
        and zero_media.get("icon_tier") == "none"
        and "icon_url" not in zero_media
        and zero_media.get("icon_source") == "world:eglink"
    )
report(zero_ok, "C3_zero_state_1213", f"media={zero_media if code == 200 else 'http ' + str(code)}")

# ---- C4: 10 sampled NPCs: HTML tile == API media; additive vs base ----------
portrait_ids = sorted(nid for nid, e in expected.items() if e["tier"] == "portrait")
family_ids = sorted(nid for nid, e in expected.items() if e["tier"] == "family")
none_ids = sorted(nid for nid in seen_ids if nid not in expected)[:2]
sample_ids = (
    [228771, 250783, 250819]
    + [n for n in portrait_ids if n not in (228771, 250783, 250819)][:2]
    + [30, 272386]
    + [n for n in family_ids if n not in (30, 272386)][:1]
    + none_ids
)
seen_sample = set()
sample_ids = [n for n in sample_ids if not (n in seen_sample or seen_sample.add(n))]
sample_ids = sample_ids[:10]

parity_errors = []
for nid in sample_ids:
    if nid in page_icons:
        tile = page_icons[nid]
        media = json.loads(fetch_text(f"/api/v1/npcs/{nid}")[1]).get("media", {})
        if tile["src"] != media.get("icon_url") or tile["tier"] != media.get("icon_tier"):
            parity_errors.append((nid, "html_vs_api", tile, media))
        if not tile["alt"]:
            parity_errors.append((nid, "empty_alt", None, None))
    else:
        media = json.loads(fetch_text(f"/api/v1/npcs/{nid}")[1]).get("media", {})
        if media.get("icon_id") != 0 or media.get("icon_tier") != "none" or "icon_url" in media:
            parity_errors.append((nid, "none_api", media, None))
report(not parity_errors, "C4_sample_parity_10",
       f"samples={len(sample_ids)} errors={len(parity_errors)} " + str(parity_errors[:2]))

# additive-only: candidate JSON == base JSON + exactly the "media" key
additive_errors = []
checked_additive = 0
for nid in sample_ids:
    code_b, body_b = fetch_text(f"/api/v1/npcs/{nid}", base=BASE_BASE)
    code_c, body_c = fetch_text(f"/api/v1/npcs/{nid}")
    if code_b != 200 or code_c != 200:
        continue
    checked_additive += 1
    try:
        jb, jc = json.loads(body_b), json.loads(body_c)
    except Exception:  # noqa: BLE001
        additive_errors.append((nid, "json"))
        continue
    if set(jc) - set(jb) != {"media"}:
        additive_errors.append((nid, "extra_keys", sorted(set(jc) - set(jb))))
        continue
    if any(jc[k] != jb[k] for k in jb):
        additive_errors.append((nid, "changed_key", None, None))
report(checked_additive > 0 and not additive_errors, "C4_additive_vs_base",
       f"compared={checked_additive} errors={len(additive_errors)} " + str(additive_errors[:2]))

# ---- C5: the 12-record /npcs exclusion is named, not assumed ----------------
oracle_ids = set()
oracle_names = {}
con = sqlite3.connect(f"file:{ORACLE_DB}?mode=ro", uri=True)
try:
    for oid, name in con.execute("SELECT id, name FROM npcs"):
        oid = int(oid)
        oracle_ids.add(oid)
        oracle_names[oid] = name
finally:
    con.close()
excluded = sorted(oracle_ids - set(seen_ids))
named = [
    nid for nid in excluded
    if oracle_names.get(nid) is None or str(oracle_names.get(nid) or "").strip() == ""
]
report(
    len(excluded) == 12 and len(named) == 12 and set(excluded) == set(named),
    "C5_twelve_exclusion",
    f"excluded={len(excluded)} all_null_name={len(named)} ids={excluded}",
)
report(not (set(excluded) & set(expected)), "C5_exclusion_outside_540",
       f"overlap={len(set(excluded) & set(expected))}")

# ---- C6: density unchanged (page 300 has icons; /npcs/2671 untouched) --------
try:
    sys.path.insert(0, os.path.join(ROOT, "toolkit", "scripts"))
    from density_budget import measure_html  # type: ignore

    def reading(base, path):
        code, body = fetch_text(path, base=base)
        return measure_html(body) if code == 200 else None

    cand300 = reading(BASE, "/npcs?page=300")
    base300 = reading(BASE_BASE, "/npcs?page=300")
    cand300_body = fetch_text("/npcs?page=300")[1]
    cand300_icon_rows = len(
        re.findall(r'<li class="px-4 py-2\.5.*?src="/icons/\d+\.png".*?</li>', cand300_body, re.DOTALL)
    )
    report(
        cand300 is not None and base300 is not None
        and cand300["reading"] == base300["reading"]
        and cand300["dom"] == base300["dom"]
        and cand300_icon_rows > 0,
        "C6_density_page300",
        f"cand={cand300 and (cand300['reading'], cand300['dom'])} "
        f"base={base300 and (base300['reading'], base300['dom'])} "
        f"icon_rows={cand300_icon_rows}",
    )

    cand_rec = reading(BASE, "/npcs/2671")
    base_rec = reading(BASE_BASE, "/npcs/2671")
    report(
        cand_rec is not None and base_rec is not None
        and cand_rec["reading"] == base_rec["reading"] and cand_rec["dom"] == base_rec["dom"],
        "C6_density_record_unchanged",
        f"cand={cand_rec and (cand_rec['reading'], cand_rec['dom'])} "
        f"base={base_rec and (base_rec['reading'], base_rec['dom'])}",
    )
except Exception as exc:  # noqa: BLE001
    report(False, "C6_density", f"error: {exc}")

print(
    f"SUMMARY icons_rendered={icon_rows} unique_ids={len(page_icons)} "
    f"broken_imgs={len(broken)} api_parity_errors={len(api_errors)} "
    f"no_tile_rows={no_icon_rows} served_rows={total_claimed} "
    f"pass_count={pass_count} fail_count={fail_count}"
)
sys.exit(0 if fail_count == 0 else 1)
PY