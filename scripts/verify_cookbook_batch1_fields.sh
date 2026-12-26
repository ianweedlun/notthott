#!/usr/bin/env bash
# verify_cookbook_batch1_fields.sh — read-only verification of Cookbook Batch-1
# additive properties (item.allowable_class + 6 spell base-fact properties) in a
# PostgreSQL target database.
#
# Usage:
#   DSN="dbname=oracle_v2_b1_cand1 user=notthott host=/var/run/postgresql" \
#     bash scripts/verify_cookbook_batch1_fields.sh
#
# DSN defaults to staging DB oracle_v2_b1_cand1. All SQL runs inside a read-only
# transaction (SET default_transaction_read_only = on); this script never writes.
set -euo pipefail

DSN="${DSN:-dbname=oracle_v2_b1_cand1 user=notthott host=/var/run/postgresql}"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
ORACLE_GO="${REPO_ROOT}/head/internal/pipeline/oracle/oracle.go"

# 1. RulesVersion constant must still be "1.5.1" (no rules bump).
if ! grep -Eq 'RulesVersion[[:space:]]*=[[:space:]]*"1\.5\.1"' "${ORACLE_GO}"; then
  echo "FAIL: RulesVersion constant in ${ORACLE_GO} is not \"1.5.1\"" >&2
  exit 1
fi
echo "OK: RulesVersion constant = 1.5.1"

# 2. Read-only SQL assertions.
psql -X -v ON_ERROR_STOP=1 -q "${DSN}" <<'SQL'
SET default_transaction_read_only = on;

DO $verify$
DECLARE
  v_cnt bigint;
  v_val text;
  v_mask bigint;
  v_names text;
  k text;
  prop text;
  item_expect CONSTANT jsonb := '{"22011": -1, "2589": 32767, "25": -1}'::jsonb;
  spell_expect CONSTANT jsonb := '{
    "116": {"cast_time_ms": 1500, "range_min_yards": 0, "range_max_yards": 30, "duration_ms": 5000, "cooldown_ms": 0, "gcd_ms": 1500},
    "205": {"cast_time_ms": 1800, "range_min_yards": 0, "range_max_yards": 30, "duration_ms": 6000, "cooldown_ms": 0, "gcd_ms": 1500}
  }'::jsonb;
  expected_sources CONSTANT jsonb := '{
    "allowable_class": "client:ItemSparse.AllowableClass",
    "cast_time_ms": "client:SpellCastTimes.Base",
    "range_min_yards": "client:SpellRange.RangeMin_0",
    "range_max_yards": "client:SpellRange.RangeMax_0",
    "duration_ms": "client:SpellDuration.Duration",
    "cooldown_ms": "client:SpellCooldowns.RecoveryTime",
    "gcd_ms": "client:SpellCooldowns.StartRecoveryTime"
  }'::jsonb;
  -- Single-class masks: bit (c-1) -> Forever ChrClasses ID c name (ID 6 absent).
  class_masks CONSTANT jsonb := '{"1":"Warrior","2":"Paladin","4":"Hunter","8":"Rogue","16":"Priest","64":"Shaman","128":"Mage","256":"Warlock","1024":"Druid"}'::jsonb;
BEGIN
  -- Exact count and kind/layer/source/build/rank discipline for all 7 properties.
  SELECT count(*) INTO v_cnt FROM statements WHERE property = 'allowable_class';
  IF v_cnt <> 25305 THEN
    RAISE EXCEPTION 'allowable_class count = %, want 25305', v_cnt;
  END IF;
  IF EXISTS (SELECT 1 FROM statements WHERE property = 'allowable_class' AND kind <> 'item') THEN
    RAISE EXCEPTION 'allowable_class emitted on a kind other than item (item_detail must not carry it)';
  END IF;
  IF EXISTS (SELECT 1 FROM statements WHERE property = 'allowable_classes') THEN
    RAISE EXCEPTION 'redundant decoded allowable_classes array property found';
  END IF;

  FOR prop, v_val IN SELECT key, value FROM jsonb_each_text(expected_sources) LOOP
    IF EXISTS (
      SELECT 1 FROM statements
      WHERE property = prop
        AND (layer <> 'client' OR target_build <> '1.60.1.71619' OR rank <> 'normal'
             OR source IS DISTINCT FROM v_val)
    ) THEN
      RAISE EXCEPTION 'unexpected layer/source/build/rank on property % (want source %)', prop, v_val;
    END IF;
    IF prop <> 'allowable_class' AND EXISTS (SELECT 1 FROM statements WHERE property = prop AND kind <> 'spell') THEN
      RAISE EXCEPTION 'property % emitted on a kind other than spell', prop;
    END IF;
  END LOOP;

  -- Item spot values: 22011=-1, 2589=32767, 25=-1 (raw signed, never 4294967295 or 0).
  FOR k IN SELECT jsonb_object_keys(item_expect) LOOP
    SELECT value_json::text INTO v_val FROM statements
      WHERE kind = 'item' AND entity_id = k AND property = 'allowable_class';
    IF v_val IS DISTINCT FROM (item_expect->k)::text THEN
      RAISE EXCEPTION 'item % allowable_class = %, want %', k, v_val, item_expect->k;
    END IF;
  END LOOP;

  -- Spell 116 / 205 exact base-fact values.
  FOR k IN SELECT jsonb_object_keys(spell_expect) LOOP
    FOR prop IN SELECT jsonb_object_keys(spell_expect->k) LOOP
      SELECT value_json::text INTO v_val FROM statements
        WHERE kind = 'spell' AND entity_id = k AND property = prop;
      IF v_val IS DISTINCT FROM (spell_expect->k->prop)::text THEN
        RAISE EXCEPTION 'spell % % = %, want %', k, prop, v_val, spell_expect->k->prop;
      END IF;
    END LOOP;
  END LOOP;

  -- Class-restricted item example found by SQL with single-class mask:
  -- decode set bits via explicit ChrClasses bit positions and assert exact name.
  SELECT value_json::bigint INTO v_mask FROM statements
    WHERE kind = 'item' AND property = 'allowable_class'
      AND value_json::text IN ('1','2','4','8','16','64','128','256','1024')
    ORDER BY value_json::bigint, entity_id::bigint LIMIT 1;
  IF v_mask IS NULL THEN
    RAISE EXCEPTION 'no single-class restricted item found in staging DB';
  END IF;
  SELECT string_agg(c.name, ', ' ORDER BY c.id) INTO v_names
    FROM (VALUES
      (1, 1, 'Warrior'), (2, 2, 'Paladin'), (4, 3, 'Hunter'), (8, 4, 'Rogue'),
      (16, 5, 'Priest'), (64, 7, 'Shaman'), (128, 8, 'Mage'), (256, 9, 'Warlock'),
      (1024, 11, 'Druid')
    ) AS c(bit, id, name)
   WHERE (v_mask & c.bit) <> 0;
  IF v_names IS DISTINCT FROM (class_masks->>v_mask::text) THEN
    RAISE EXCEPTION 'decoded class names for mask % = %, want %', v_mask, v_names, class_masks->>v_mask::text;
  END IF;
  RAISE NOTICE 'class-restricted item verified: mask % -> [%] via ChrClasses bit positions (ID 6 excluded)', v_mask, v_names;

  -- RulesVersion embedded in zone level_range payloads is 1.5.1.
  IF EXISTS (
    SELECT 1 FROM statements
    WHERE property = 'level_range'
      AND value_json->>'rules_version' IS NOT NULL
      AND value_json->>'rules_version' <> '1.5.1'
  ) THEN
    RAISE EXCEPTION 'level_range rules_version != 1.5.1 found';
  END IF;

  RAISE NOTICE 'ALL batch-1 SQL assertions passed';
END
$verify$;
SQL

echo "PASS: verify_cookbook_batch1_fields.sh"
