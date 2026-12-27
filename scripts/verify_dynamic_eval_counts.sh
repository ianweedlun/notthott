#!/usr/bin/env bash
# Verify dynamic Ask eval gates against a read-only database and loopback preview.
set -u -o pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd) || exit 1
PORT=${PORT:-19480}
CHILD_PORT=${CHILD_PORT:-$PORT}
DSN=${DSN:-${NOTTHOTT_DSN:-}}
export DSN PGOPTIONS='-c default_transaction_read_only=on'

pass_count=0
fail_count=0
report() {
  if [[ $1 == 0 ]]; then
    printf 'PASS %s\n' "$2"
    ((pass_count += 1))
  else
    printf 'FAIL %s\n' "$2"
    ((fail_count += 1))
  fi
}
summary() {
  printf 'SUMMARY pass_count=%d fail_count=%d\n' "$pass_count" "$fail_count"
  ((fail_count == 0))
}
valid_port() {
  [[ $1 =~ ^[1-9][0-9]{3,4}$ ]] && (( $1 >= 1024 && $1 <= 65535 && $1 != 8123 ))
}
port_free() {
  local listeners
  listeners=$(ss -H -ltn "sport = :$1") && [[ -z $listeners ]]
}

scripts=(verify_ask_expand2.sh verify_ask_quest_chain.sh verify_trainer_disease_sweep.sh
         verify_ux_copy.sh verify_compare_zones_sets.sh)
for script in "${scripts[@]}"; do
  file="$ROOT/scripts/$script"
  bash -n "$file"
  report "$?" "syntax $script"
  # Match count literals directly inside a grep argument, not comments or log copy.
  pins=$(grep -nE "^([[:blank:]]*|[[:blank:]]*[^#[:blank:]].*[^[:alnum:]_])grep[[:blank:]]+(-[^[:blank:]]+[[:blank:]]+)*['\"]total=[0-9]+ pass=[0-9]+" "$file")
  rc=$?
  if ((rc == 1)); then
    report 0 "no executable count pin $script"
  else
    printf '%s\n' "$pins"
    report 1 "no executable count pin $script"
  fi
done

eval_file="$ROOT/head/internal/askengine/eval_test.go"
grep -Eq 'len\(rows\)[[:blank:]]*!=[[:blank:]]*[0-9]+' "$eval_file"
rc=$?
[[ $rc == 1 ]] && grep -Fq 'if len(rows) < 323 {' "$eval_file"
report "$?" 'eval test uses the frozen floor, not an exact count'

pattern='total=\([0-9]\+\) pass=\1 fail=0'
grep -q "$pattern" <<< 'total=365 pass=365 fail=0'
report "$?" 'backreference: MATCH (equal counts, zero failures)'
grep -q "$pattern" <<< 'total=365 pass=364 fail=0'
[[ $? == 1 ]]
report "$?" 'backreference: REJECTED (unequal counts)'
grep -q "$pattern" <<< 'total=365 pass=365 fail=1'
[[ $? == 1 ]]
report "$?" 'backreference: REJECTED (nonzero failures)'

if ! valid_port "$PORT" || ! valid_port "$CHILD_PORT" ||
   ! port_free "$PORT" || ! port_free "$CHILD_PORT"; then
  report 1 'PORT and CHILD_PORT must be valid, unused and not 8123'
  summary; exit 1
fi
DSN_RO="$DSN options='-c default_transaction_read_only=on'"
if [[ -z $DSN || $DSN == *://* ]] ||
   [[ $(psql "$DSN_RO" -XAt -v ON_ERROR_STOP=1 -c 'SHOW transaction_read_only') != on ]]; then
  report 1 'live read-only keyword/value DSN required'
  summary; exit 1
fi
work=$(mktemp -d "${TMPDIR:-/var/tmp}/notthott-dynamic-eval.XXXXXXXX") || {
  report 1 'create temporary work directory'; summary; exit 1;
}
preview_pid=
stop_preview() {
  if [[ -n $preview_pid ]]; then
    kill "$preview_pid" 2>/dev/null || true
    wait "$preview_pid" 2>/dev/null || true
    preview_pid=
  fi
}
trap 'stop_preview; rm -rf -- "$work"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

PORT="$CHILD_PORT" DSN="$DSN_RO" bash "$ROOT/scripts/verify_ask_expand2.sh" >"$work/child.log" 2>&1
rc=$?
if ((rc == 0)) && grep -q '^SUMMARY pass=[0-9]\+ fail=0 .*port_released=1$' "$work/child.log" &&
   grep -q '^PASS C1_frozen_manifest:' "$work/child.log" &&
   grep -q '^PASS C2_additive_csv:' "$work/child.log" &&
   grep -q '^PASS C2_live_eval:' "$work/child.log"; then
  grep -E '^PASS C(1_frozen_manifest|2_additive_csv|2_live_eval):|^SUMMARY ' "$work/child.log"
  report 0 "expand2 child on $CHILD_PORT"
else
  cat "$work/child.log"
  report 1 "expand2 child on $CHILD_PORT (exit $rc)"
fi

(cd "$ROOT/head" && NOTTHOTT_DSN="$DSN_RO" go test -count=1 ./internal/askengine -run 'TestAskEval' -v) >"$work/eval.log" 2>&1
rc=$?
if ((rc == 0)) && grep "ASK EVAL ALL .* $pattern\$" "$work/eval.log" &&
   ! grep -q -- '--- SKIP' "$work/eval.log"; then
  report 0 'live Ask eval: exit 0, all rows passed, zero skips'
else
  tail -n 40 "$work/eval.log"
  report 1 "live Ask eval (exit $rc)"
fi

if port_free "$PORT" && (cd "$ROOT/head" && go build -o "$work/notthott" ./cmd/notthott); then
  args=(serve --addr "127.0.0.1:$PORT" --dsn "$DSN_RO" --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}")
  map_art=${MAP_ART_DIR:-/home/ian/notthott-maps/zone/art}
  [[ ! -d $map_art ]] || args+=(--map-art-dir "$map_art")
  "$work/notthott" "${args[@]}" >"$work/preview.log" 2>&1 &
  preview_pid=$!
  base="http://127.0.0.1:$PORT"
  for ((i = 0; i < 60; i++)); do
    kill -0 "$preview_pid" 2>/dev/null || break
    curl -fsS --max-time 2 -o /dev/null "$base/healthz" 2>/dev/null && break
    sleep .25
  done
  for path in / /api/v1/manifest; do
    code=unavailable
    if kill -0 "$preview_pid" 2>/dev/null; then
      code=$(curl -sS --max-time 10 -o /dev/null -w '%{http_code}' "$base$path") || code=unavailable
    fi
    [[ $code == 200 ]]
    report "$?" "GET $path HTTP $code on $PORT"
  done
  stop_preview
else
  report 1 "could not build/start candidate preview on $PORT"
fi
port_free "$PORT" && port_free "$CHILD_PORT"
report "$?" "ports $PORT and $CHILD_PORT released"
summary
