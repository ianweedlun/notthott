#!/usr/bin/env bash
# verify_271_model_material_qualifier.sh — Verify #271:
#   C1  Go site-layer 0/0 model material/texture qualifier on record pages and /models/coverage
#   C2  Builder per-display creature_model_data_id fix + display-texture counting script tests
#   C3  Pinned 1.60.1.71542 manifest sha256 unchanged (when present on host) + reproducible count
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TMPDIR_WORK="$(mktemp -d /tmp/verify-271-model-qual.XXXXXX)"
trap 'rm -rf "$TMPDIR_WORK"' EXIT
OVERALL=0

C1_LOG="$TMPDIR_WORK/go-test.log"
if (cd "$REPO_ROOT/head" && go test -v ./internal/surfaces/models/... ./internal/surfaces/records/... ./internal/surfaces/coverage/... -run '^(TestModelZeroMaterialQualifierOnRecordPages|TestModelsCoverageZeroMaterialQualifier|TestRealManifest71542WhenPresent)$') >"$C1_LOG" 2>&1; then
  echo "PASS C1 go_qualifier_tests=pass"
else
  echo "FAIL C1 go_qualifier_tests=fail"
  cat "$C1_LOG" >&2
  OVERALL=1
fi

C2_LOG="$TMPDIR_WORK/py-test.log"
if (cd "$REPO_ROOT" && python3 -m unittest toolkit/tests/test_model_slice1b_creature_entities.py) >"$C2_LOG" 2>&1; then
  echo "PASS C2 python_builder_and_counter_tests=pass"
else
  echo "FAIL C2 python_builder_and_counter_tests=fail"
  cat "$C2_LOG" >&2
  OVERALL=1
fi

PIN_MANIFEST="/home/ian/notthott-artifacts/models-71542/manifest.json"
PIN_DB="/home/ian/notthott-data/wowf-1.60.1.71542.sqlite"
WANT_SHA="793d371a1a2e04830dc15142415d2354816e3ff67233da888b243a84fcb91691"
if [[ -f "$PIN_MANIFEST" && -f "$PIN_DB" ]]; then
  GOT_SHA="$(sha256sum "$PIN_MANIFEST" | awk '{print $1}')"
  CNT_JSON="$(python3 "$REPO_ROOT/toolkit/scripts/count_model_display_textures.py" --manifest "$PIN_MANIFEST" --db "$PIN_DB" --json)"
  if [[ "$GOT_SHA" == "$WANT_SHA" ]] && python3 -c '
import json, sys
d = json.loads(sys.stdin.read())
assert d["exported_total"] == 1473
assert d["zero_material_total"] == 1225
assert d["zero_material_items"] == 868
assert d["zero_material_creatures"] == 357
assert d["item_display_texture_file_data_gt0"] == 856
assert d["creature_display_texture_v0_gt0"] == 282
' <<<"$CNT_JSON"; then
    echo "PASS C3 pinned_manifest_sha256=${GOT_SHA} zero=1225/1473 item_tfd=856/868 creature_v0=282/357"
  else
    echo "FAIL C3 pinned_manifest_or_counts_mismatch got_sha=${GOT_SHA}"
    OVERALL=1
  fi
else
  echo "PASS C3 skipped_no_host_pin=true"
fi

exit "$OVERALL"
