#!/usr/bin/env bash
# verify_d4a_api_conflicts.sh — probes Q1 RED-7 (D4a) on a live head + PG DB.
#
# Usage:
#   BASE=http://127.0.0.1:8123 \
#   DSN="dbname=oracle_v2 user=notthott host=/var/run/postgresql" \
#   scripts/verify_d4a_api_conflicts.sh
#
# Checks:
#   C1 /api/v1/quests/5 layers == DB distinct statement layers (incl. losing
#      conflict layer world:polestar) and conflicts[] carries the exact
#      winner vs losing values from the conflict ledger; page drawer agrees.
#   C2 /api/v1/npcs/11560 exposes the conflict layer world:polestar,
#      fields.name_conflict true, conflicts[] with both names; page shows both.
#   C3 Conflict ledger parity: /api/v1/coverage conflict_count == 5,560; every
#      one of the 14 record-addressable (kind,property) conflict classes has a
#      sampled entity whose API conflicts[] equals the DB ledger rows exactly
#      (count + field + winner value + losing value); the 2 internal kinds
#      (item_source, zone_level) reconcile to the 4,851 / 5,560 totals.
#   C4 No client-only layer omissions: sampled records across every /api/v1
#      record kind (and vendors) report every statement layer in `layers`
#      with raw names equal to v_field_provenance / the page drawer.
set -euo pipefail

BASE="${BASE:-http://127.0.0.1:8123}"
DSN="${DSN:-dbname=oracle_v2 user=notthott host=/var/run/postgresql}"
OVERALL=0

fail() { echo "FAIL $1"; OVERALL=1; }
pass() { echo "PASS $1"; }

RESULT=$(BASE="$BASE" DSN="$DSN" python3 - <<'PY'
import json, os, subprocess, sys, urllib.request

BASE = os.environ["BASE"]
DSN = os.environ["DSN"]
PLURAL = {"item": "items", "quest": "quests", "npc": "npcs", "object": "objects",
          "spell": "spells", "zone": "zones", "faction": "factions",
          "dungeon": "dungeons", "item_set": "item-sets"}

def sql_json(q):
    r = subprocess.run(["psql", DSN, "-At", "-c", q], capture_output=True, text=True)
    if r.returncode != 0:
        raise SystemExit("psql failed: " + r.stderr)
    out = r.stdout.strip()
    return json.loads(out) if out else None

def get_json(path):
    return json.load(urllib.request.urlopen(BASE + path, timeout=60))

def get_text(path):
    return urllib.request.urlopen(BASE + path, timeout=60).read().decode("utf-8", "replace")

def canon(v):
    return json.dumps(v, sort_keys=True, separators=(",", ":"))

def db_layers(kind, eid):
    rows = sql_json(f"""select coalesce(json_agg(distinct layer order by layer), '[]'::json)
      from statements where kind='{kind}' and entity_id='{eid}'""")
    return set(rows)

def db_conflicts(kind, eid):
    return sql_json(f"""select coalesce(json_agg(json_build_object(
        'field', s.property, 'client', w.value_json, 'secondary', s.value_json)
        order by s.property, s.guid), '[]'::json)
      from statements s
      join qualifiers q on q.guid = s.guid and q.qualifier = 'conflict_with_layer'
      join v_field_provenance w on w.kind = s.kind and w.entity_id = s.entity_id
        and w.property = s.property
      where s.kind = '{kind}' and s.entity_id = '{eid}'""")

def check_layers(tag, kind, eid, api):
    exp = db_layers(kind, eid)
    got = set(api["layers"].keys())
    if exp == got:
        return True, f"{tag} layers={sorted(got)}"
    return False, f"{tag} layers={sorted(got)} want={sorted(exp)}"

# --- C1: quest 5 -----------------------------------------------------------
q5 = get_json("/api/v1/quests/5")
q5_db = db_conflicts("quest", "5")
q5_conf = [{"field": c["field"], "client": c["client"], "secondary": c["secondary"]}
           for c in q5.get("conflicts", [])]
q5_ok = (set(q5["layers"].keys()) == db_layers("quest", "5")
         and "world:polestar" in q5["layers"]
         and canon(q5_conf) == canon(q5_db)
         and any(c["field"] == "reputation_rewards" for c in q5_conf))
q5_page = get_text("/quests/5")
q5_page_ok = ("world:polestar" in q5_page and "conflict (2)" in q5_page
              and "[[72, 25]]" in q5_page and "world:questie" in q5_page)
print(("PASS" if q5_ok else "FAIL") + " C1.1 quests/5 layers+conflicts "
      f"layers={sorted(q5['layers'])} conflicts={[c['field'] for c in q5_conf]}")
print(("PASS" if q5_page_ok else "FAIL") + " C1.2 quests/5 page_drawer_both_values")

# --- C2: npc 11560 ---------------------------------------------------------
n = get_json("/api/v1/npcs/11560")
n_db = db_conflicts("npc", "11560")
n_conf = [{"field": c["field"], "client": c["client"], "secondary": c["secondary"]}
          for c in n.get("conflicts", [])]
n_ok = (set(n["layers"].keys()) == db_layers("npc", "11560")
        and "world:polestar" in n["layers"]
        and n["fields"].get("name_conflict") is True
        and canon(n_conf) == canon(n_db)
        and any(c["field"] == "name" for c in n_conf))
n_page = get_text("/npcs/11560")
n_page_ok = ("Centaur Spectre" in n_page and "Magrami Spectre" in n_page
             and "world:polestar" in n_page)
print(("PASS" if n_ok else "FAIL") + " C2.1 npcs/11560 layers+name_conflict+conflicts "
      f"layers={sorted(n['layers'])} name_conflict={n['fields'].get('name_conflict')} "
      f"conflicts={n_conf}")
print(("PASS" if n_page_ok else "FAIL") + " C2.2 npcs/11560 page_drawer_both_names")

# --- C3: ledger parity -----------------------------------------------------
totals = sql_json("""select json_build_object(
  'conflicts', (select count(*) from qualifiers where qualifier='conflict_with_layer'),
  'ents', (select count(distinct s.kind||':'||s.entity_id) from qualifiers q
           join statements s on s.guid=q.guid where q.qualifier='conflict_with_layer'),
  'classes', (select count(*) from (select distinct s.kind, s.property from qualifiers q
           join statements s on s.guid=q.guid where q.qualifier='conflict_with_layer') t),
  'record_conflicts', (select count(*) from qualifiers q join statements s on s.guid=q.guid
           where q.qualifier='conflict_with_layer' and s.kind in ('item','quest','npc','object')),
  'record_ents', (select count(distinct s.kind||':'||s.entity_id) from qualifiers q
           join statements s on s.guid=q.guid where q.qualifier='conflict_with_layer'
           and s.kind in ('item','quest','npc','object')),
  'internal_conflicts', (select count(*) from qualifiers q join statements s on s.guid=q.guid
           where q.qualifier='conflict_with_layer' and s.kind in ('item_source','zone_level')),
  'internal_ents', (select count(distinct s.kind||':'||s.entity_id) from qualifiers q
           join statements s on s.guid=q.guid where q.qualifier='conflict_with_layer'
           and s.kind in ('item_source','zone_level')))""")
cov = get_json("/api/v1/coverage")
led_ok = (totals["conflicts"] == 5560 and totals["ents"] == 4851
          and totals["classes"] == 16 and cov.get("conflict_count") == 5560
          and totals["record_conflicts"] + totals["internal_conflicts"] == totals["conflicts"]
          and totals["record_ents"] + totals["internal_ents"] == totals["ents"])
print(("PASS" if led_ok else "FAIL") + " C3.1 ledger totals "
      f"conflicts={totals['conflicts']} ents={totals['ents']} classes={totals['classes']} "
      f"coverage_conflict_count={cov.get('conflict_count')} "
      f"record={totals['record_conflicts']}/{totals['record_ents']} "
      f"internal={totals['internal_conflicts']}/{totals['internal_ents']}")

classes = sql_json("""select json_agg(json_build_object('kind', kind, 'property', property)) from (
  select distinct s.kind, s.property from qualifiers q join statements s on s.guid=q.guid
  where q.qualifier='conflict_with_layer' and s.kind in ('item','quest','npc','object')
  order by 1,2) t""")
class_bad = []
for cl in classes:
    kind, prop = cl["kind"], cl["property"]
    eid = sql_json(f"""select to_json(min(s.entity_id::bigint))::text from statements s
      join qualifiers q on q.guid=s.guid where q.qualifier='conflict_with_layer'
      and s.kind='{kind}' and s.property='{prop}'""")
    eid = str(int(eid))
    api = get_json(f"/api/v1/{PLURAL[kind]}/{eid}")
    got = [{"field": c["field"], "client": c["client"], "secondary": c["secondary"]}
           for c in api.get("conflicts", [])]
    exp = db_conflicts(kind, eid)
    if canon(got) != canon(exp):
        class_bad.append(f"{kind}.{prop}#{eid}: api={canon(got)} db={canon(exp)}")
        continue
    layers_ok, msg = check_layers(f"{kind}.{prop}#{eid}", kind, eid, api)
    if not layers_ok:
        class_bad.append(msg)
    if kind in ("npc", "object"):
        exp_nc = any(c["field"] == "name" for c in exp)
        if api["fields"].get("name_conflict") is not exp_nc:
            class_bad.append(f"{kind}.{prop}#{eid}: name_conflict={api['fields'].get('name_conflict')} want {exp_nc}")
if class_bad:
    for b in class_bad:
        print("FAIL C3.2 " + b)
else:
    print(f"PASS C3.2 record_conflict_classes={len(classes)} exact_api_db_ledger_parity")

# --- C4: layers across every record kind + vendors -------------------------
layer_bad = []
sampled = 0
for kind, plural in PLURAL.items():
    rows = sql_json(f"""select coalesce(json_agg(entity_id), '[]'::json) from (
      select entity_id from statements where kind='{kind}' group by entity_id
      order by (case when entity_id ~ '^[0-9]+$' then entity_id::bigint else 0 end), entity_id
      limit 3) t""")
    for eid in rows:
        api = get_json(f"/api/v1/{plural}/{eid}")
        ok, msg = check_layers(f"{plural}/{eid}", kind, eid, api)
        sampled += 1
        if not ok:
            layer_bad.append(msg)
vendor_ids = sql_json("""select coalesce(json_agg(entity_id), '[]'::json) from (
  select entity_id from statements where kind='vendor' group by entity_id
  order by entity_id::bigint limit 2) t""")
for eid in vendor_ids:
    api = get_json(f"/api/v1/vendors/{eid}")
    ok, msg = check_layers(f"vendors/{eid}", "vendor", eid, api)
    sampled += 1
    if not ok:
        layer_bad.append(msg)
if layer_bad:
    for b in layer_bad:
        print("FAIL C4 " + b)
else:
    print(f"PASS C4 sampled_layers_exact={sampled} raw_layer_names_match_v_field_provenance")

bad = (not q5_ok) or (not q5_page_ok) or (not n_ok) or (not n_page_ok) or (not led_ok) or class_bad or layer_bad
sys.exit(1 if bad else 0)
PY
) || OVERALL=1

printf '%s\n' "$RESULT"
exit "$OVERALL"
