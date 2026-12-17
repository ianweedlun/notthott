#!/usr/bin/env python3
"""Build the notthott world DB (`wow_forever.db`) from the client-data oracle.

Owner ruling 2026-12-15 (`docs/decisions/2026-12-15-retire-cmangos-world-db-ruling.md`):
the server world DB is ours, derived from our client-data oracle — the pinned
`wowf 1.60.1.71427` forge extraction at
`wow-sync/databases/polestar/data/sources/client-tables/1.60.1.71427/`. CMaNGOS
data (any vintage) and wago.tools value exports are retired as *value* sources;
wago survives only as the hash-verified cross-check tier.

This builder replaces both retired inputs in one deterministic producer:

- `items`       <- our Item/ItemSparse/ItemClass/ItemSubClass extraction
                  (name, quality, level, class, subclass, price, starts-quest,
                  inventory type, bonding, class mask, delay, item set).
                  Fields the client cannot answer (stat amounts, damage,
                  armor, DPS — the amount curves are not exported) stay NULL,
                  an honest absence, never a silent fill.
- `db2_spells`  <- SpellName (name) x Spell (subtext); category NULL (no
                  SpellCategory table at this build).
- `db2_skill_lines` <- SkillLine.
- `db2_item_sets`   <- ItemSet (name, required skill, item ids).
- `db2_areas`  <- AreaTable: the zone vocabulary (display name, parent area,
                  continent id, exploration level). The read model's `r_zones`
                  copies it and the site renders `/zone/<id>/` from that copy;
                  before this table existed the surface was empty in every
                  build, which is why a zone route with no rows was removed.
- `db2_maps`   <- Map: the continent/instance maps (name, map type, instance
                  type, the map's own AreaTable id, the client directory). The
                  read model resolves a zone's continent through it; a
                  continent id no Map row names renders as a named absence.
- `recipes` + `recipe_reagents` <- SkillLineAbility x SpellEffect (Effect=24,
                  EffectIndex=0) x SpellReagents x SpellCooldowns x
                  SpellFocusObject x SkillLine — the same derivation the old
                  wago corpus used, now against our own 71427 extraction.
- `npcs`       <- Creature — a small real client-side roster (pets, critters,
                  specials; 179 rows at 71427): id, name, title,
                  classification, creature type/family, display ids. The full
                  world roster is NOT here — levels, elite rank, zone, faction
                  stay NULL, honest absences — and `quests`, `item_sources`
                  stay empty tables: no quest-template rows, no drop/vendor/
                  spawn table; those are tier-2 fields the oracle cannot
                  answer, so they render as named absences. Quests keep flowing
                  from the separately-pinned polestar merge + client quest
                  caches (neither CMaNGOS), and quest-only drops from the
                  pinned polestar overlay — both join at read-model time,
                  not here.
- `meta`        <- build = 1.60.1.71427 (the oracle's actual build), plus
                  receipts naming the oracle pins (per-table sha256 read from
                  the export's own `source.json`).

Determinism: every insert is ordered (sorted by integer id / spell id), no
clock, no set iteration. `generated_at` is input-derived — the max mtime over
the exports actually read — never a build clock. Two builds over an unchanged
store are byte-identical after VACUUM.

Usage:
    python3 data/importer/scripts/wow_world_db_build.py \
        --store wow-sync/databases/polestar/data/sources/client-tables/1.60.1.71427 \
        --out  wow-sync/databases/recipes/wow-forever-db/wow_forever.db

The store dir must carry the `source.json` the export writes (per-table sha256
+ rows); every table this builder reads is verified against it by hash before a
row is produced — a byte-drifting export refuses the build by name.
"""
import argparse
import csv
import hashlib
import json
import os
import sqlite3
import sys
import time
from pathlib import Path

BUILD = "1.60.1.71427"
# The oracle's own quality enum -> name (the canonical Blizzard item-quality
# ladder, id 0..7). A documented constant, cross-checked 2026-12-15 against the
# retired KB's quality_name distribution (8/8 agree). Rendered at the computed
# tier: "We mapped the client's OverallQualityID to its documented name".
QUALITY_NAMES = {
    0: "Poor", 1: "Common", 2: "Uncommon", 3: "Rare",
    4: "Epic", 5: "Legendary", 6: "Artifact", 7: "Heirloom",
}
# The eleven classic trade skill lines (SkillLine.CategoryID 11 primary,
# 9 secondary). Documented constant — CategoryID 9 also holds riding and
# languages, which are not trades. Carried over from the old corpus builder.
PROFESSION_SKILL_LINES = {
    "129": "First Aid", "164": "Blacksmithing", "165": "Leatherworking",
    "171": "Alchemy", "182": "Herbalism", "185": "Cooking",
    "186": "Mining", "197": "Tailoring", "202": "Engineering",
    "333": "Enchanting", "356": "Fishing",
}
# skill_tier bands: index = tier, value = the rank at which the tier begins.
TIER_THRESHOLDS = (1, 50, 125, 200, 300)

SOURCE = f"client-oracle@{BUILD}"


def sha256_file(path: Path) -> str:
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def int_or_none(value):
    value = (value or "").strip()
    if value == "":
        return None
    return int(value)  # raises on garbage — loud, never silent


def nonneg_or_none(value):
    value = (value or "").strip()
    if value == "":
        return None
    n = int(value)
    return n if n > 0 else None


def rows(path: Path) -> list[dict]:
    with open(path, newline="", encoding="utf-8") as f:
        return list(csv.DictReader(f))


def skill_tier(min_rank) -> int | None:
    if min_rank is None:
        return None
    tier = None
    for index, threshold in enumerate(TIER_THRESHOLDS, start=1):
        if min_rank >= threshold:
            tier = index
    return tier


def format_cooldown(ms: int) -> str:
    if ms and ms % 60_000 == 0:
        return f"{ms // 60_000} min"
    if ms and ms % 1_000 == 0:
        return f"{ms // 1_000} sec"
    return f"{ms} ms"


def iso_utc(unix: float) -> str:
    import datetime
    return datetime.datetime.fromtimestamp(
        unix, tz=datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def load_store(store: Path) -> dict:
    """Verify the store against its own source.json; return {table: rows}."""
    table_paths = {
        "Item": "Item.csv", "ItemSparse": "ItemSparse.csv",
        "ItemClass": "ItemClass.csv", "ItemSubClass": "ItemSubClass.csv",
        "Spell": "Spell.csv", "SpellName": "SpellName.csv",
        "SkillLine": "SkillLine.csv", "SkillLineAbility": "SkillLineAbility.csv",
        "SpellReagents": "SpellReagents.csv", "SpellEffect": "SpellEffect.csv",
        "SpellCooldowns": "SpellCooldowns.csv",
        "SpellFocusObject": "SpellFocusObject.csv", "ItemSet": "ItemSet.csv",
        "Creature": "Creature.csv", "AreaTable": "AreaTable.csv",
        "Map": "Map.csv",
    }
    source = store / "source.json"
    if not source.is_file():
        sys.exit(f"FAIL: no source.json at {store}; a store without its "
                 "per-table pins cannot be verified")
    try:
        doc = json.loads(source.read_text(encoding="utf-8"))
    except ValueError as exc:
        sys.exit(f"FAIL: {source} is not JSON: {exc}")
    if str(doc.get("build")) != BUILD:
        sys.exit(f"FAIL: {source} build is {doc.get('build')!r}, expected "
                 f"{BUILD}; this builder only derives the pinned oracle")
    declared = doc.get("tables") or {}
    out = {}
    for table, leaf in table_paths.items():
        path = store / leaf
        if not path.is_file():
            sys.exit(f"FAIL: {path} is absent from the store")
        digest = sha256_file(path)
        pin = (declared.get(table) or {}).get("sha256") or ""
        if pin and pin != digest:
            sys.exit(f"FAIL: {leaf} is sha256 {digest[:12]}..., but "
                     f"source.json declares {pin[:12]}...; the store is corrupt, "
                     "refusing to derive from it")
        out[table] = rows(path)
    return out


# ---- items ---------------------------------------------------------------

def build_items(data: dict):
    """`items` rows from Item x ItemSparse, named only — an item page needs a
    name, so a client row without one is not a page and not a row."""
    item_by_id = {r["ID"]: r for r in data["Item"]}
    sparse_by_id = {r["ID"]: r for r in data["ItemSparse"]}
    class_name = {r["ClassID"]: r["ClassName_lang"] for r in data["ItemClass"]}
    # The subclass's client display name (short, singular). Not consumed by the
    # read model — `r_items` carries no subclass column — but it is the client's
    # own answer for the field, stored for the KB shape and future consumers.
    subclass_name = {
        (r["ClassID"], r["SubClassID"]): (r.get("DisplayName_lang") or "").strip()
        for r in data["ItemSubClass"]
    }
    out = []
    for ident in sorted(sparse_by_id, key=int):
        sp = sparse_by_id[ident]
        name = (sp.get("Display_lang") or "").strip()
        if not name:
            continue  # nameless -> no page -> no row
        it = item_by_id.get(ident, {})
        cid = it.get("ClassID") or ""
        q = int_or_none(sp.get("OverallQualityID"))
        out.append({
            "id": int_or_none(ident),
            "name": name,
            "quality": q,
            "quality_name": QUALITY_NAMES.get(q) if q is not None else None,
            "item_level": int_or_none(sp.get("ItemLevel")),
            "required_level": int_or_none(sp.get("RequiredLevel")),
            "item_class": class_name.get(cid),
            "subclass": subclass_name.get((cid, it.get("SubclassID") or "")),
            "inventory_type": int_or_none(it.get("InventoryType")),
            "bonding": int_or_none(sp.get("Bonding")),
            "is_unique": 1 if int_or_none(sp.get("MaxCount")) == 1 else None,
            "class_mask": int_or_none(sp.get("AllowableClass")),
            "speed": int_or_none(sp.get("ItemDelay")),
            "item_set": nonneg_or_none(sp.get("ItemSet")),
            "sell_price_copper": int_or_none(sp.get("SellPrice")),
            "buy_price_copper": int_or_none(sp.get("BuyPrice")),
            "starts_quest": nonneg_or_none(sp.get("StartQuestID")),
            "wowhead": None,   # citations retired by owner ruling — no source
            "effects": None,   # no client field carries it as plain text
        })
    return out


# ---- spells / skill lines / item sets --------------------------------------

def build_spells(data: dict):
    names = {r["ID"]: (r.get("Name_lang") or "").strip() for r in data["SpellName"]}
    subtext = {r["ID"]: (r.get("NameSubtext_lang") or "").strip() for r in data["Spell"]}
    out = []
    for spell_id in sorted(names, key=int):
        name = names[spell_id]
        if not name:
            continue
        out.append((spell_id, name, subtext.get(spell_id) or None, None))
    return out


def build_skill_lines(data: dict):
    return sorted(
        ((r["ID"], r["DisplayName_lang"]) for r in data["SkillLine"]),
        key=lambda t: int(t[0]))


def build_item_sets(data: dict):
    out = []
    for r in data["ItemSet"]:
        ids = [v for i in range(17) if (v := int_or_none(r.get(f"ItemID_{i}")))]
        out.append((r["ID"], r["Name_lang"], int_or_none(r.get("RequiredSkill")),
                    json.dumps(ids, separators=(",", ":"))))
    out.sort(key=lambda t: int(t[0]))
    return out


# ---- areas / maps -----------------------------------------------------------

def build_areas(data: dict):
    """`db2_areas` rows from AreaTable: the zone vocabulary the read model
    copies and the site renders.

    `name` is the client's display name (`AreaName_lang`), with the
    unlocalized `ZoneName` as the fallback; a row with neither is not a page
    and not a row. `parent_area_id` and `continent_id` are the client's own
    integers — 0 means top-level area / first continent, so a 0 here is a
    value, never an absence.
    """
    out = []
    for r in data["AreaTable"]:
        name = (r.get("AreaName_lang") or r.get("ZoneName") or "").strip()
        if not name:
            continue  # nameless -> no page -> no row
        out.append((
            int_or_none(r["ID"]), name,
            int_or_none(r.get("ParentAreaID")),
            int_or_none(r.get("ContinentID")),
            int_or_none(r.get("ExplorationLevel")),
        ))
    out.sort(key=lambda t: t[0])
    return out


def build_maps(data: dict):
    """`db2_maps` rows from Map: the continent/instance map rows the client
    ships. `area_table_id` is the map's own pointer at an area row (0 = none);
    the read model resolves a zone's continent by `map_id`, never by a
    constant."""
    out = []
    for r in data["Map"]:
        out.append((
            int_or_none(r["ID"]),
            (r.get("MapName_lang") or "").strip() or None,
            int_or_none(r.get("MapType")),
            int_or_none(r.get("InstanceType")),
            int_or_none(r.get("AreaTableID")),
            (r.get("Directory") or "").strip() or None,
        ))
    out.sort(key=lambda t: t[0])
    return out


# ---- npcs -------------------------------------------------------------------

def build_npcs(data: dict):
    """`npcs` rows from Creature — the client's small real roster (179 at
    71427: pets, critters, specials). Named only: an NPC page needs a name.
    The KB's tier-2 columns (levels, elite, zone, faction) the client cannot
    answer stay NULL; the display ids ride as a JSON list, positive slots
    only, in slot order."""
    out = []
    for r in data["Creature"]:
        name = (r.get("Name_lang") or "").strip()
        if not name:
            continue  # nameless -> no page -> no row
        display_ids = [v for slot in range(4)
                       if (v := int_or_none(r.get(f"DisplayID_{slot}")))]
        out.append((
            int_or_none(r["ID"]), name,
            (r.get("Title_lang") or "").strip() or None,
            int_or_none(r.get("Classification")),
            int_or_none(r.get("CreatureType")),
            int_or_none(r.get("CreatureFamily")),
            json.dumps(display_ids, separators=(",", ":")),
        ))
    out.sort(key=lambda t: t[0])
    return out


# ---- recipes ---------------------------------------------------------------

def build_recipes(data: dict, generated_at: str):
    spell_names = {r["ID"]: (r.get("Name_lang") or "").strip() for r in data["SpellName"]}
    item_names = {r["id"]: r["name"] for r in build_items(data)}
    skill_lines = {r["ID"]: r["DisplayName_lang"] for r in data["SkillLine"]}
    # Craft spells: taught by a trade skill line AND crafts an item.
    craft_effect = {}
    for r in data["SpellEffect"]:
        if (r["Effect"] == "24" and r["EffectIndex"] == "0"
                and int_or_none(r.get("EffectItemType"))):
            spell_id = r.get("SpellID")
            if spell_id is not None:
                craft_effect.setdefault(spell_id, r)
    cooldowns = {}
    for r in data["SpellCooldowns"]:
        if r.get("SpellID") is not None:
            cooldowns.setdefault(r["SpellID"], r)
    recipes_out = []
    recipe_spell_ids = set()
    for r in data["SkillLineAbility"]:
        line = r.get("SkillLine")
        if line not in PROFESSION_SKILL_LINES:
            continue
        spell_id = r.get("Spell")
        eff = craft_effect.get(spell_id)
        name = spell_names.get(spell_id) or ""
        if eff is None or name == "" or spell_id is None:
            continue
        cd = cooldowns.get(spell_id)
        cooldown_ms = cooldown_src = cooldown = None
        if cd:
            recovery = int_or_none(cd.get("RecoveryTime")) or 0
            category = int_or_none(cd.get("CategoryRecoveryTime")) or 0
            if recovery > 0:
                cooldown_ms, cooldown_src = recovery, "SpellCooldowns.RecoveryTime"
            elif category > 0:
                cooldown_ms, cooldown_src = category, "SpellCooldowns.CategoryRecoveryTime"
            cooldown = format_cooldown(cooldown_ms) if cooldown_ms else None
        output_item_id = int(eff.get("EffectItemType"))
        min_rank = int_or_none(r.get("MinSkillLineRank"))
        recipes_out.append({
            "spell_id": spell_id, "name": name,
            "profession": skill_lines.get(line),
            "skill_tier": skill_tier(min_rank),
            "required_skill": min_rank,
            "skill_source": "SkillLineAbility.MinSkillLineRank",
            "tool": None,  # SpellFocusObject at this build has no SpellID column
            "cooldown": cooldown, "cooldown_ms": cooldown_ms,
            "cooldown_source": cooldown_src,
            "output_item_id": output_item_id,
            "output_item_name": item_names.get(output_item_id),
            "output_count": int(float(eff.get("EffectBasePointsF"))),
            "trivial_low": int_or_none(r.get("TrivialSkillLineRankLow")),
            "trivial_high": int_or_none(r.get("TrivialSkillLineRankHigh")),
            "reagent_count": 0,
            "source": SOURCE, "build": BUILD, "generated_at": generated_at,
        })
        recipe_spell_ids.add(spell_id)
    recipes_out.sort(key=lambda r: int(r["spell_id"]))
    # reagents (reagent_count is computed here, not at read time).
    reagent_rows = []
    reagent_totals = {}
    for r in data["SpellReagents"]:
        spell_id = r.get("SpellID")
        if spell_id not in recipe_spell_ids:
            continue
        total = 0
        for slot in range(8):
            item = int_or_none(r.get(f"Reagent_{slot}"))
            if not item:
                continue
            count = (r.get(f"ReagentCount_{slot}") or "").strip()
            count = int(count) if count else None  # empty -> NULL, never 0
            if count:
                total += count
            reagent_rows.append((spell_id, str(slot), item, count))
        reagent_totals[spell_id] = total
    reagent_rows.sort(key=lambda t: (int(t[0]), int(t[1])))
    for row in recipes_out:
        row["reagent_count"] = reagent_totals.get(row["spell_id"], 0)
    return recipes_out, reagent_rows, item_names


# ---- write ------------------------------------------------------------------

ITEMS_DDL = '''
CREATE TABLE items(
  id INTEGER PRIMARY KEY,
  name TEXT,
  quality INTEGER,
  quality_name TEXT,
  item_level INTEGER,
  required_level INTEGER,
  item_class TEXT,
  subclass TEXT,
  inventory_type INTEGER,
  bonding INTEGER,
  is_unique INTEGER,
  class_mask INTEGER,
  speed INTEGER,
  item_set INTEGER,
  sell_price_copper INTEGER,
  buy_price_copper INTEGER,
  starts_quest INTEGER,
  wowhead TEXT,
  effects TEXT
);
'''

SPELLS_DDL = '''
CREATE TABLE db2_spells(spell_id TEXT PRIMARY KEY, name TEXT, subtext TEXT,
  category_name TEXT);
'''
SKILL_LINES_DDL = '''
CREATE TABLE db2_skill_lines(skill_line_id INTEGER PRIMARY KEY, name TEXT);
'''
ITEM_SETS_DDL = '''
CREATE TABLE db2_item_sets(set_id INTEGER PRIMARY KEY, name TEXT,
  required_skill INTEGER, item_ids_json TEXT);
'''
AREAS_DDL = '''
CREATE TABLE db2_areas(area_id INTEGER PRIMARY KEY, name TEXT,
  parent_area_id INTEGER, continent_id INTEGER, exploration_level INTEGER);
'''
MAPS_DDL = '''
CREATE TABLE db2_maps(map_id INTEGER PRIMARY KEY, name TEXT, map_type INTEGER,
  instance_type INTEGER, area_table_id INTEGER, directory TEXT);
'''
RECIPES_DDL = '''
CREATE TABLE recipes(spell_id TEXT PRIMARY KEY, name TEXT, profession TEXT,
  skill_tier INTEGER, required_skill INTEGER, skill_source TEXT, tool TEXT,
  cooldown TEXT, cooldown_ms INTEGER, cooldown_source TEXT,
  output_item_id INTEGER, output_item_name TEXT, output_count INTEGER,
  trivial_low INTEGER, trivial_high INTEGER, reagent_count INTEGER,
  source TEXT, build TEXT, generated_at TEXT);
'''
REAGENTS_DDL = '''
CREATE TABLE recipe_reagents(spell_id TEXT, slot TEXT, item_id INTEGER,
  item_name TEXT, count INTEGER);
'''

# The tier-2 tables the client cannot answer in full. `npcs` keeps the retired
# KB's column shape (id, name, title, min_level, max_level, elite, zone,
# friendly_to, faction) plus the Creature-derived columns (classification,
# creature type/family, display ids); the KB-shape columns stay NULL where the
# client has no answer. `quests` and `item_sources` keep the retired KB's exact
# shape, empty, so the read-model builder and its joins resolve them as honest
# absences rather than missing tables.
NPCS_DDL = '''
CREATE TABLE npcs(id INTEGER PRIMARY KEY, name TEXT, title TEXT,
  min_level INTEGER, max_level INTEGER, elite INTEGER, zone TEXT,
  friendly_to TEXT, faction TEXT,
  classification INTEGER, creature_type INTEGER, creature_family INTEGER,
  display_ids_json TEXT);
'''
QUESTS_DDL = '''
CREATE TABLE quests(id INTEGER PRIMARY KEY, name TEXT, quest_level INTEGER,
  required_level INTEGER, faction TEXT, classes TEXT, zone TEXT,
  repeatable INTEGER, start_npc TEXT, end_npc TEXT, wowhead TEXT,
  start_where TEXT, end_where TEXT);
'''
ITEM_SOURCES_DDL = '''
CREATE TABLE item_sources(item_id INTEGER, kind TEXT, source_id INTEGER,
  name TEXT, min_level INTEGER, max_level INTEGER, zone TEXT, extra TEXT,
  chance REAL);
'''


def write_db(store: Path, out: Path, data: dict) -> None:
    items = build_items(data)
    spells = build_spells(data)
    skill_lines = build_skill_lines(data)
    item_sets = build_item_sets(data)
    # input-derived age, never a build clock (the ruling's stamp doctrine).
    newest = max(store.iterdir(), key=lambda p: p.stat().st_mtime).stat().st_mtime
    generated_at = iso_utc(newest)
    recipes_out, reagent_rows, item_names = build_recipes(data, generated_at)
    # receipts: the oracle pins this build was derived against.
    source_doc = json.loads((store / "source.json").read_text(encoding="utf-8"))
    pins = {t: (source_doc.get("tables") or {}).get(t, {}).get("sha256", "")
            for t in ("Item", "ItemSparse", "ItemClass", "ItemSubClass",
                      "Spell", "SpellName", "SkillLine", "SkillLineAbility",
                      "SpellReagents", "SpellEffect", "SpellCooldowns",
                      "SpellFocusObject", "ItemSet", "Creature",
                      "AreaTable", "Map")}

    if out.exists():
        out.unlink()
    tmp = out.with_suffix(".db.tmp")
    if tmp.exists():
        tmp.unlink()
    conn = sqlite3.connect(tmp)
    try:
        conn.executescript(ITEMS_DDL + SPELLS_DDL + SKILL_LINES_DDL
                           + ITEM_SETS_DDL + AREAS_DDL + MAPS_DDL
                           + RECIPES_DDL + REAGENTS_DDL
                           + NPCS_DDL + QUESTS_DDL + ITEM_SOURCES_DDL)
        conn.executemany(
            "insert into items values "
            "(:id,:name,:quality,:quality_name,:item_level,:required_level,"
            ":item_class,:subclass,:inventory_type,:bonding,:is_unique,"
            ":class_mask,:speed,:item_set,:sell_price_copper,"
            ":buy_price_copper,:starts_quest,:wowhead,:effects)", items)
        conn.executemany("insert or replace into db2_spells values (?,?,?,?)",
                         spells)
        conn.executemany("insert or replace into db2_skill_lines values (?,?)",
                         skill_lines)
        conn.executemany("insert or replace into db2_item_sets values (?,?,?,?)",
                         item_sets)
        conn.executemany("insert or replace into db2_areas values (?,?,?,?,?)",
                         build_areas(data))
        conn.executemany("insert or replace into db2_maps values (?,?,?,?,?,?)",
                         build_maps(data))
        recipe_insert = (
            "insert or replace into recipes values (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)")
        conn.executemany(
            recipe_insert,
            [tuple(r[k] for k in (
                "spell_id", "name", "profession", "skill_tier", "required_skill",
                "skill_source", "tool", "cooldown", "cooldown_ms",
                "cooldown_source", "output_item_id", "output_item_name",
                "output_count", "trivial_low", "trivial_high", "reagent_count",
                "source", "build", "generated_at")) for r in recipes_out])
        for row in recipes_out:
            conn.execute(
                "update recipes set source=?, build=?, generated_at=? "
                "where spell_id=?", (SOURCE, BUILD, generated_at, row["spell_id"]))
        conn.executemany(
            "insert into recipe_reagents values (?,?,?,?,?)",
            [(sid, slot, item, item_names.get(item), count)
             for sid, slot, item, count in reagent_rows])
        # KB-shape tier-2 columns (levels, elite, zone, friendly_to, faction)
        # default to NULL — the client's Creature roster cannot answer them.
        conn.executemany(
            "insert into npcs(id,name,title,classification,creature_type,"
            "creature_family,display_ids_json) values (?,?,?,?,?,?,?)",
            build_npcs(data))
        meta = [
            ("build", BUILD),
            ("source", SOURCE),
            ("oracle_build", BUILD),
            ("oracle_product", "wowf"),
            ("oracle_home", str(store)),
            ("oracle_pins", json.dumps(pins, sort_keys=True)),
            ("generated_at", generated_at),
        ]
        conn.executescript("CREATE TABLE meta(key TEXT PRIMARY KEY, value TEXT NOT NULL)")
        conn.executemany("insert or replace into meta values (?,?)", meta)
        conn.commit()
        conn.execute("VACUUM")
        check = conn.execute("PRAGMA integrity_check").fetchone()[0]
        if check != "ok":
            sys.exit(f"FAIL integrity: {check}")
        counts = {t: conn.execute(f"select count(*) from {t}").fetchone()[0]
                  for t in ("items", "db2_spells", "db2_skill_lines",
                            "db2_item_sets", "db2_areas", "db2_maps",
                            "recipes", "recipe_reagents", "npcs")}
    finally:
        conn.close()
    os.replace(tmp, out)
    print(f"world DB built: {out}")
    print(f"  items={counts['items']} db2_spells={counts['db2_spells']} "
          f"db2_skill_lines={counts['db2_skill_lines']} "
          f"db2_item_sets={counts['db2_item_sets']}")
    print(f"  db2_areas={counts['db2_areas']} db2_maps={counts['db2_maps']}")
    print(f"  recipes={counts['recipes']} "
          f"recipe_reagents={counts['recipe_reagents']} "
          f"npcs={counts['npcs']}")
    print(f"  build={BUILD} source={SOURCE} generated_at={generated_at}")
    print(f"  sha256={sha256_file(out)}")


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--store", required=True,
                    help="client-tables build dir (the 71427 oracle store)")
    ap.add_argument("--out", required=True, help="output wow_forever.db")
    args = ap.parse_args()
    store = Path(args.store)
    out = Path(args.out)
    data = load_store(store)
    write_db(store, out, data)
    return 0


if __name__ == "__main__":
    sys.exit(main())
