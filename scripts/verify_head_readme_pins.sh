#!/usr/bin/env bash
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO="$(git -C "$SCRIPT_DIR/.." rev-parse --show-toplevel)"
TARGET_README="${README_PATH:-$REPO/head/README.md}"
BASE_REF="${BASE_REF:-b535b06950067c6c51dc700d2ab699ca1ad49b2f90baf2a9449dbc5a732d8fb9}"
CANON_FILE="/home/ian/notthott-serve/canon-reprohash"
DSN="dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql"
MANIFEST_URL="http://127.0.0.1:8123/api/v1/manifest"

pass_count=0
fail_count=0

pass() {
  echo "PASS: $1"
  pass_count=$((pass_count + 1))
}

fail() {
  echo "FAIL: $1"
  fail_count=$((fail_count + 1))
}

if [[ ! -f "$TARGET_README" ]]; then
  echo "FAIL: target README not found: $TARGET_README"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 1
fi

# 1. Production pin string vs /home/ian/notthott-serve/canon-reprohash
if [[ -f "$CANON_FILE" ]]; then
  canon_hash="$(tr -d '[:space:]' < "$CANON_FILE")"
  if [[ "$canon_hash" =~ ^[0-9a-f]{64}$ ]] && grep -Fq "$canon_hash" "$TARGET_README" && grep -Eiq "Live production.*$canon_hash" "$TARGET_README"; then
    pass "production pin $canon_hash matches canon-reprohash and is labelled as live production in README"
  else
    fail "production pin missing or not labelled as live production in $TARGET_README (canon=$canon_hash)"
  fi
else
  fail "canon-reprohash file missing: $CANON_FILE"
fi

# 2 & 3. Live read-only SQL counts (statements, entities, qualifiers) in README
sql_row="$(PGOPTIONS='-c default_transaction_read_only=on' psql -X -A -t -F '|' "$DSN" -c "SELECT (SELECT count(*) FROM public.statements), (SELECT count(*) FROM public.entities), (SELECT count(*) FROM public.qualifiers);" 2>/dev/null || true)"
if [[ "$sql_row" =~ ^([0-9]+)\|([0-9]+)\|([0-9]+)$ ]]; then
  sql_stmts="${BASH_REMATCH[1]}"
  sql_ents="${BASH_REMATCH[2]}"
  sql_quals="${BASH_REMATCH[3]}"
  fmt_stmts="$(PYTHONDONTWRITEBYTECODE=1 python3 -c 'import sys; print(f"{int(sys.argv[1]):,}")' "$sql_stmts")"
  fmt_ents="$(PYTHONDONTWRITEBYTECODE=1 python3 -c 'import sys; print(f"{int(sys.argv[1]):,}")' "$sql_ents")"
  fmt_quals="$(PYTHONDONTWRITEBYTECODE=1 python3 -c 'import sys; print(f"{int(sys.argv[1]):,}")' "$sql_quals")"

  if grep -Fq "$fmt_stmts" "$TARGET_README"; then
    pass "live SQL statements count ($fmt_stmts) present in README"
  else
    fail "live SQL statements count ($fmt_stmts) missing from README"
  fi

  if grep -Fq "$fmt_ents" "$TARGET_README" && grep -Fq "$fmt_quals" "$TARGET_README"; then
    pass "live SQL entities ($fmt_ents) and qualifiers ($fmt_quals) counts present in README"
  else
    fail "live SQL entities ($fmt_ents) or qualifiers ($fmt_quals) count missing from README"
  fi
else
  fail "failed to query live read-only SQL counts from $DSN"
  sql_stmts=""
fi

# 4. Live /api/v1/manifest read-only GET + release v2026.12.6 in README
manifest_json="$(curl -fsS "$MANIFEST_URL" 2>/dev/null || true)"
if [[ -n "$manifest_json" && -n "${sql_stmts:-}" ]]; then
  manifest_ok="$(PYTHONDONTWRITEBYTECODE=1 python3 -c '
import json, sys
data = json.loads(sys.argv[1])
expected_stmts = int(sys.argv[2])
rel = data.get("release", {})
exp = data.get("export", {})
ok = (
    rel.get("id") == "v2026.12.6"
    and rel.get("matches_served") is True
    and rel.get("mismatched") == []
    and exp.get("statement_count") == expected_stmts
)
print("ok" if ok else "bad")
' "$manifest_json" "$sql_stmts" 2>/dev/null || echo "bad")"
  if [[ "$manifest_ok" == "ok" ]] && grep -Fq "v2026.12.6" "$TARGET_README"; then
    pass "live /api/v1/manifest release v2026.12.6 (matches_served=true, count=$sql_stmts) matches README"
  else
    fail "manifest check failed or v2026.12.6 missing from README"
  fi
else
  fail "failed to fetch $MANIFEST_URL or missing SQL statement count"
fi

# 5. D3 rebuild baseline clarity (f3d30488... clearly scoped, old unqualified heading removed)
d3_hash="f3d30488ec06a3cc1fb3e2c4db43767b257b8130c12b0653d3d5243344e1ae10"
d3_check="$(PYTHONDONTWRITEBYTECODE=1 python3 -c '
import pathlib, sys
text = pathlib.Path(sys.argv[1]).read_text(encoding="utf-8")
d3 = sys.argv[2]
old_hdr = "**Canonical reprohash (D3 ask typed-view geometry rebuild, 2026-12-25):**"
if d3 not in text:
    print("missing_d3")
    sys.exit(0)
if old_hdr in text:
    print("old_heading_present")
    sys.exit(0)
if "D3 cookbook rebuild expected counts" not in text:
    print("missing_d3_counts_label")
    sys.exit(0)
idx = text.find(d3)
window = text[max(0, idx - 200): idx + len(d3) + 200].lower()
if "rebuild baseline" in window or "pre-batch-1" in window:
    print("ok")
else:
    print("missing_baseline_label")
' "$TARGET_README" "$d3_hash" 2>/dev/null || echo "error")"
if [[ "$d3_check" == "ok" ]]; then
  pass "D3 rebuild baseline ($d3_hash) clearly labelled and old unqualified heading removed"
else
  fail "D3 rebuild baseline clarity check failed: $d3_check"
fi

# 6. All *Dated note ( lines preserved byte-for-byte vs BASE_REF
if diff -u <(git -C "$REPO" show "$BASE_REF:head/README.md" | grep 'Dated note (') <(grep 'Dated note (' "$TARGET_README") >/dev/null 2>&1; then
  pass "all Dated note lines preserved byte-for-byte vs $BASE_REF"
else
  fail "Dated note lines differ from $BASE_REF"
fi

# 7. Official doc-lint unittest
if (cd "$REPO/toolkit" && PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s tests -p 'test_doc_lint.py') >/dev/null 2>&1; then
  pass "official doc-lint unittest passed"
else
  fail "official doc-lint unittest failed"
fi

echo "SUMMARY pass_count=$pass_count fail_count=$fail_count"
if [[ "$fail_count" -eq 0 && "$pass_count" -ge 6 ]]; then
  exit 0
fi
exit 1
