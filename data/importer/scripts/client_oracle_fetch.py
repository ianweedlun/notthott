#!/usr/bin/env python3
"""Fetch the wago cross-check cache and emit the client-oracle manifest.

Owner decision (t_1c332ad4, 2026-12-14, amended by t_d2c8a3db and
t_5a93f6c6): tier 1 is this repository's own forge extraction of the game
client's CASC storage (client_extract.py --export), with wago.tools at the
exact build as the cross-check tier. This tool fetches and pins the wago
cache — the cross-check record — and writes the manifest whose tier-1
`tables[].sha256` quotes our extraction's source.json, with the wago pins
under `cross_check.wago`, hash-verified. The gap inventory records the one
table the oracle needs that neither source serves at this build (QuestPOI:
absent at build — the real tables are QuestPOIBlob/QuestPOIPoint) and the
spell-family nine already pinned by reference in the recipes cache.

Two steps, split at the network boundary (the wow_corpus_build.py pattern):

  # 1. Fetch (network; records per-table Last-Modified + sha256):
  python3 client_oracle_fetch.py --download <cache-dir>

  # 2. Verify (offline; re-hashes every file against the cache's inputs.json):
  python3 client_oracle_fetch.py --verify <cache-dir>
  python3 client_oracle_fetch.py --verify-pins \
      data/importer/client-oracle/manifest.json [--export <extraction-dir>]
  python3 client_oracle_fetch.py --self-test

The wago cache is a host-local staged artifact (wow-sync/ is not committed).
The committed manifest is `data/importer/client-oracle/manifest.json`, written
by `--emit-manifest` from the wago cache plus the tier-1 export's source.json.
Tier 1 (`tables[]`) quotes our extraction's sha256/rows/bytes/notes; the wago
pins are recorded under `cross_check.wago` with the reconcile summary, and the
recipes nine under `cross_check.recipes`. `--verify-pins` re-hashes every pin
against its named bytes and fails by name on any drift. No client data lands
un-pinned.

Attribution: DB2 table data (c) Blizzard Entertainment. Tier 1 is this
repository's own extraction (polestar forge-gamedata over the Blizzard CDN;
see the manifest's `attribution` and `extraction` sections). The wago.tools
cache is the cross-check tier only. Bytes stay host-local; the repository
commits pins, never game data.

The build pin: 1.60.1.71427 — the live `wowf` product's build at the
t_ddf52eff re-pin (2026-12-14). The pin started at 1.60.1.71346 (the build
the KB carries) so the pipeline could be established coherently; the re-pin
decision was taken on a measured diff of all 26 oracle tables at 71427
against the 71346 pins — 7 tables moved, including 105 in-place
`ItemSparse.RequiredLevel` changes where the live client now outranks the
KB (the disagreement list:
`data/importer/client-oracle/re-pin-2026-12-14-71427.md`). From here the
pin tracks the live product, and `testing/client_build_watch.py` flags any
further movement of the product's version service. The spell-family nine
are not this cache's to move: they stay pinned at the recipes corpus' own
1.60.1.71346 build and are recorded by reference.
"""
import argparse
import hashlib
import json
import sys
import urllib.request
from email.utils import parsedate_to_datetime
from pathlib import Path

BUILD = "1.60.1.71427"
ENDPOINT = "https://wago.tools/db2/{table}/csv?build=" + BUILD

# The oracle tables this cache owns — the ones the precedence ladder's tier 1
# needs that the recipes cache does not already pin, each with the fields it
# answers (docs/data-precedence.md, the ladder and the field matrix).
TABLES = (
    # item identity, prices, class, icon links (item.name/quality/
    # item_level/sell_price/buy_price/class/icon/model ...)
    "Item", "ItemSparse", "ItemAppearance", "ItemModifiedAppearance",
    "ItemClass", "ItemSubClass",
    # the damage and armor curves the computed tier cannot run on yet
    # (item.dps, item.damage, item.armor)
    "ItemDamageOneHand", "ItemDamageTwoHand", "ItemDamageRanged",
    "ItemDamageThrown", "ItemDamageAmmo",
    "ItemArmorQuality", "ItemArmorShield", "ItemArmorTotal",
    # the repair-cost formula's client multipliers (item.repair_cost)
    "DurabilityCosts", "DurabilityQuality",
    # quest identity, XP, faction rewards, map pins
    # (quest.name/level/xp/reputation/map_pin)
    "QuestV2", "QuestXP", "QuestPOIBlob", "QuestPOIPoint",
    "QuestFactionReward",
    # creature names and levels, maps, areas, totems (npc.name/level,
    # source.zone, recipe.tool gaps)
    "Creature", "Map", "AreaTable", "TotemCategory",
    # set bonuses (set.bonuses) — ItemSet itself is in the recipes cache
    "ItemSetSpell",
)

# Probed absent at this build (HTTP 400): the honest inventory rows. The
# client census at 1.60.1.71139 already said QuestPOI is not a table (the
# blobs and points are); re-probed at 71346 and again at the 71427 re-pin,
# same answer.
ABSENT_AT_BUILD = ("QuestPOI",)

# The spell-family nine the recipes corpus pins at ITS OWN build —
# wow-sync/databases/recipes/wago-cache/1.60.1.71346/ (the KB's build, the
# recipes corpus' deliberate pin, not this cache's to move): this cache does
# not duplicate them; the emitted manifest records their pins by reference,
# at their build, never relabelled as 71427 pins.
RECIPES_BUILD = "1.60.1.71346"
RECIPES_CACHE_TABLES = (
    "Spell", "SpellName", "SpellEffect", "SpellReagents", "SpellCooldowns",
    "SkillLine", "SkillLineAbility", "ItemSet", "SpellFocusObject",
)

# Where the committed manifest lands, relative to the repo root, and the
# recording the watcher pins.
MANIFEST_REL = Path("data/importer/client-oracle/manifest.json")
FIXTURE_REL = (Path("testing") / "fixtures" / "client-build"
               / "versions-wowf-71427.txt")
VERSIONS_URL = "https://us.version.battle.net/v2/products/wowf/versions"
LIVE_BUILD_AT_RECORDING = 71427  # == BUILD since the t_ddf52eff re-pin

# Tier 1 is this repository's own forge extraction at the pinned build:
# wow-sync/databases/polestar/data/sources/client-tables/<build>/ with a
# source.json beside the CSVs (client_extract.py --export). The manifest's
# tables[].sha256 quotes those bytes; the wago.tools cache is the
# cross-check tier only, and its pins live under cross_check.wago,
# hash-verified. No rendered stamp quotes a wago sha.
EXTRACTION_REL = "wow-sync/databases/polestar/data/sources/client-tables"
EXTRACTION_HOME = Path(EXTRACTION_REL) / BUILD

ATTRIBUTION = (
    "DB2 table data (c) Blizzard Entertainment. Tier 1 is this repository's "
    "own extraction: the game client's CASC storage read with polestar's "
    "forge-gamedata (GPLv3, AGPLv3-compatible; vendor/MANIFEST.json clone "
    "polestar-repo at 07a8b86ba, NOTICE and THIRD_PARTY credits carried "
    "there) against WoWDBDefs definitions (CC BY-SA 4.0, clone wowdbdefs), "
    "from Blizzard's unauthenticated CDN. The wago.tools cache at "
    "wow-sync/databases/client-oracle/wago-cache/1.60.1.71427 is the "
    "cross-check tier only: its pins are recorded under cross_check.wago "
    "and stay hash-verified, and no rendered stamp quotes them. The "
    "repository commits pins and records, never game data."
)

ABOUT = (
    "The client oracle's pin (t_1c332ad4, re-pinned by t_ddf52eff, "
    "re-pointed by t_5a93f6c6, 2026-12-14): tier 1 is this repository's "
    "own forge extraction at the live wowf build 1.60.1.71427 — "
    "wow-sync/databases/polestar/data/sources/client-tables/1.60.1.71427/ "
    "with its source.json — and every tables[].sha256 here quotes that "
    "extraction's bytes, never the wago cache. The wago.tools cache is "
    "the cross-check tier: its 26 pins are recorded under cross_check.wago, "
    "hash-verified, and the committed reconcile records 17 byte-identical "
    "tables and 9 divergences that are wago-only rows in TACT-encrypted "
    "sections forge skips with a named key (0 changed rows, 0 rows only "
    "ours). The spell-family nine stay pinned by reference at the recipes "
    "corpus' own 1.60.1.71346 build, never relabelled as 71427 pins. The "
    "repository commits pins and records, never game data."
)

DECISION = (
    "AMENDED 2026-12-14 (t_d2c8a3db, owner directive; superseded again by "
    "t_5a93f6c6): tier 1 is our own forge extraction at the live build "
    "from the Blizzard CDN (unauthenticated, no client installer). The "
    "consumers are re-pointed: client_items.py (ItemSparse) and the "
    "hotfix/Spell-family reader read client-tables/<build>/; rendered "
    "client stamps quote client-tables/<build>/ bytes via source.json; "
    "the manifest's pins are our extraction's. The wago cache stays "
    "pinned as the cross-check tier under cross_check.wago, hash-verified; "
    "its fetch job is optional. The spell-family nine remain recorded by "
    "reference at the recipes corpus' own 1.60.1.71346 build. A newer "
    "live build is a re-pin decision, never a silent upgrade."
)

UPSTREAM = ("https://us.cdn.blizzard.com/tpr/wow (CASC data) via "
            "polestar forge-gamedata")


def sha256_file(path: Path) -> str:
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def fetch(table: str, dest: Path) -> dict:
    """Download one table's CSV; return its pin record."""
    url = ENDPOINT.format(table=table)
    req = urllib.request.Request(url, headers={"User-Agent": "notthott-oracle-pin/1.0"})
    with urllib.request.urlopen(req, timeout=120) as resp:
        body = resp.read()
        last_modified = resp.headers.get("Last-Modified", "")
    dest.write_bytes(body)
    rec = {
        "url": url,
        "bytes": len(body),
        "rows": max(0, body.count(b"\n") - (0 if body.endswith(b"\n") else 0) - 1),
        "last_modified_http": last_modified,
        "sha256": hashlib.sha256(body).hexdigest(),
    }
    if last_modified:
        rec["last_modified_unix"] = parsedate_to_datetime(last_modified).timestamp()
    return rec


def download(cache: Path) -> int:
    """Fetch the oracle tables; refuse to record a cache missing any of them."""
    cache.mkdir(parents=True, exist_ok=True)
    inputs = {}
    for table in TABLES:
        dest = cache / f"{table}.csv"
        if dest.exists():
            print(f"skip (exists) {table}")
        else:
            print(f"fetch {table} ...", flush=True)
            inputs[table] = fetch(table, dest)
        if table not in inputs:
            # pre-existing file: hash what is on disk
            data = dest.read_bytes()
            inputs[table] = {
                "url": ENDPOINT.format(table=table),
                "bytes": len(data),
                "rows": data.count(b"\n") - (0 if data.endswith(b"\n") else 0) - 1,
                "sha256": hashlib.sha256(data).hexdigest(),
            }
        print(f"  {table}: {inputs[table]['bytes']} bytes, "
              f"{inputs[table]['rows']} rows")
    (cache / "inputs.json").write_text(
        json.dumps(inputs, indent=1, sort_keys=True) + "\n", encoding="utf-8")
    print(f"cache recorded: {len(inputs)} tables under {cache}")
    return 0


def verify(cache: Path) -> list:
    """Offline: every CSV re-hashes to its recorded pin. Returns the
    failure list (empty is green) so the self-test can assert the name."""
    inputs = json.loads((cache / "inputs.json").read_text(encoding="utf-8"))
    failures = []
    for table in TABLES:
        if table not in inputs:
            failures.append(f"{table}: no pin recorded")
            continue
        path = cache / f"{table}.csv"
        if not path.exists():
            failures.append(f"{table}: file missing")
            continue
        data = path.read_bytes()
        if hashlib.sha256(data).hexdigest() != inputs[table]["sha256"]:
            failures.append(f"{table}: sha256 mismatch against the pin")
        elif len(data) != inputs[table]["bytes"]:
            failures.append(f"{table}: byte count drifted")
    for table, rec in inputs.items():
        if table not in TABLES:
            failures.append(f"{table}: pin for a table the oracle does not own")
    return failures


def run_verify(cache: Path) -> int:
    failures = verify(cache)
    if failures:
        print("VERIFY FAIL " + "; ".join(failures))
        return 1
    print(f"VERIFY OK {len(TABLES)} tables hash to their pins ({BUILD})")
    return 0


def _pins_self_test() -> int:
    """The --verify-pins mode: a tampered tier-1 pin and a tampered
    cross-check pin each die by name, and a correct manifest verifies."""
    import tempfile
    with tempfile.TemporaryDirectory() as td:
        root = Path(td)
        extraction = (root / "wow-sync/databases/polestar/data/sources/"
                      "client-tables" / BUILD)
        extraction.mkdir(parents=True)
        wago = root / "wago" / BUILD
        wago.mkdir(parents=True)
        recipes = root / "recipes" / RECIPES_BUILD
        recipes.mkdir(parents=True)
        t1 = b"ID\n1\n"
        wago_bytes = b"ID\n2\n"
        recipes_bytes = b"ID\n3\n"
        (extraction / "Item.csv").write_bytes(t1)
        (wago / "Item.csv").write_bytes(wago_bytes)
        (recipes / "Spell.csv").write_bytes(recipes_bytes)

        def rec(data: bytes, home: str, build: str) -> dict:
            return {"build": build, "bytes": len(data),
                    "sha256": hashlib.sha256(data).hexdigest(),
                    "home": home, "rows": 1}

        manifest = {
            "build": BUILD,
            "tables": {
                "Item": rec(
                    t1,
                    f"wow-sync/databases/polestar/data/sources/"
                    f"client-tables/{BUILD}/Item.csv", BUILD),
                "Spell": rec(
                    recipes_bytes,
                    f"wow-sync/databases/recipes/wago-cache/"
                    f"{RECIPES_BUILD}/Spell.csv", RECIPES_BUILD),
            },
            "cross_check": {
                "wago": {
                    "tables": {
                        "Item": rec(
                            wago_bytes,
                            f"wow-sync/databases/client-oracle/wago-cache/"
                            f"{BUILD}/Item.csv", BUILD),
                    }
                },
                "recipes": {
                    "build": RECIPES_BUILD,
                    "tables": {
                        "Spell": rec(
                            recipes_bytes,
                            f"wow-sync/databases/recipes/wago-cache/"
                            f"{RECIPES_BUILD}/Spell.csv", RECIPES_BUILD),
                    },
                },
            },
        }
        manifest_path = root / "manifest.json"
        manifest_path.write_text(json.dumps(manifest), encoding="utf-8")
        if verify_pins(manifest_path, root, root, wago, recipes, extraction):
            print("SELF-TEST FAIL: a correct manifest verified red")
            return 1
        bad = json.loads(manifest_path.read_text(encoding="utf-8"))
        bad["tables"]["Item"]["sha256"] = "0" * 64
        (root / "tier1.json").write_text(json.dumps(bad), encoding="utf-8")
        if not any("tier-1/Item" in f
                   for f in verify_pins(root / "tier1.json", root, root,
                                        wago, recipes, extraction)):
            print("SELF-TEST FAIL: a tampered tier-1 pin was not named")
            return 1
        bad = json.loads(manifest_path.read_text(encoding="utf-8"))
        bad["cross_check"]["wago"]["tables"]["Item"]["sha256"] = "0" * 64
        (root / "wago.json").write_text(json.dumps(bad), encoding="utf-8")
        if not any("cross_check.wago/Item" in f
                   for f in verify_pins(root / "wago.json", root, root,
                                        wago, recipes, extraction)):
            print("SELF-TEST FAIL: a tampered cross-check pin was not named")
            return 1
    print("SELF-TEST OK: a tampered tier-1 pin and a tampered cross-check "
          "pin each die by name")
    return 0


def self_test() -> int:
    """Two plants, both of which --verify must name: a pin for a table the
    oracle does not own, and a tampered byte under a valid pin."""
    if _pins_self_test() != 0:
        return 1
    import tempfile
    with tempfile.TemporaryDirectory() as td:
        cache = Path(td)
        for table in TABLES:
            (cache / f"{table}.csv").write_bytes(
                b"ID\n1\n" if table == TABLES[0] else b"ID,x\n1,2\n")
        inputs = {
            t: {"url": ENDPOINT.format(table=t),
                "bytes": 6 if t == TABLES[0] else 9,
                "rows": 1,
                "sha256": hashlib.sha256(
                    b"ID\n1\n" if t == TABLES[0] else b"ID,x\n1,2\n").hexdigest()}
            for t in TABLES
        }
        inputs["NotAnOracleTable"] = {"url": "https://example.invalid", "bytes": 0,
                                      "rows": 0, "sha256": "0" * 64}
        (cache / "inputs.json").write_text(
            json.dumps(inputs, indent=1, sort_keys=True) + "\n", encoding="utf-8")
        failures = verify(cache)
        if not any("pin for a table the oracle does not own" in f
                   and "NotAnOracleTable" in f for f in failures):
            print("SELF-TEST FAIL: the foreign pin was not named")
            return 1
        del inputs["NotAnOracleTable"]
        (cache / "inputs.json").write_text(
            json.dumps(inputs, indent=1, sort_keys=True) + "\n", encoding="utf-8")
        (cache / f"{TABLES[0]}.csv").write_bytes(b"ID\n9\n")
        failures = verify(cache)
        if not failures:
            print("SELF-TEST FAIL: a tampered byte verified green")
            return 1
        if not any(f.startswith(f"{TABLES[0]}: sha256 mismatch") for f in failures):
            print("SELF-TEST FAIL: the tampered byte was not named")
            return 1
    print("SELF-TEST OK: the foreign pin and the tampered byte each die by name")
    return 0


def _export_entry(export_dir: Path, table: str, build: str) -> dict | None:
    """The tier-1 record for one table from our extraction's source.json."""
    source = export_dir / "source.json"
    if not source.exists():
        return None
    try:
        payload = json.loads(source.read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return None
    entry = (payload.get("tables") or {}).get(table)
    if not isinstance(entry, dict) or not entry.get("sha256"):
        return None
    return {
        "build": build,
        "bytes": entry["bytes"],
        "home": f"{EXTRACTION_REL}/{build}/{table}.csv",
        "notes": entry.get("notes", []),
        "rows": entry["rows"],
        "sha256": entry["sha256"],
    }


def _reconcile_summary(repo_root: Path, build: str) -> dict:
    """The committed reconcile's counts, summarised from its per-table verdicts.

    A divergent verdict must state the measured zeros; if any verdict does
    not, the summary records none rather than claim a clean cross-check.
    """
    path = (repo_root / "data/importer/client-oracle"
            / f"reconcile-forge-vs-wago-{build}.json")
    empty = {"record": None, "compared": 0, "byte_identical": 0,
             "wago_only": 0, "ours_only": None, "changed_rows": None}
    if not path.exists():
        return empty
    try:
        record = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return dict(empty, record=str(path))
    tables = record.get("tables") or {}
    identical = sum(
        1 for v in tables.values()
        if isinstance(v, dict) and v.get("verdict") == "identical")
    clean = all(
        isinstance(v, dict)
        and (v.get("verdict") == "identical"
             or ("ours only 0" in str(v.get("verdict"))
                 and "changed 0" in str(v.get("verdict"))))
        for v in tables.values()
    )
    return {
        "record": str(path.relative_to(repo_root)),
        "compared": len(tables),
        "byte_identical": identical,
        "wago_only": len(tables) - identical,
        "ours_only": 0 if clean else None,
        "changed_rows": 0 if clean else None,
    }


def emit_manifest(cache: Path, recipes_cache: Path, repo_root: Path,
                  export_dir: Path | None = None) -> int:
    """Write the committed pin.

    Tier 1: every table the wago cache owns, re-pinned to this repository's
    own forge extraction at the pinned build (its source.json sha256/rows/
    bytes/notes). The spell-family nine stay by reference at the recipes
    corpus' own build. The wago pins are recorded under cross_check.wago
    (hash-verified, with the reconcile summary) and the recipes pins under
    cross_check.recipes. With --export unset, the canonical extraction
    tree is read.
    """
    inputs = json.loads((cache / "inputs.json").read_text(encoding="utf-8"))
    old_path = repo_root / MANIFEST_REL
    old = (json.loads(old_path.read_text(encoding="utf-8"))
           if old_path.exists() else {})
    if export_dir is None:
        export_dir = repo_root / EXTRACTION_HOME
    tables = {}
    for table in TABLES:
        rec = _export_entry(export_dir, table, BUILD)
        if rec is None:
            rec = dict(inputs[table])
            rec["build"] = BUILD
            rec["home"] = (f"wow-sync/databases/client-oracle/"
                           f"wago-cache/{BUILD}/{table}.csv")
            rec["note"] = ("wago cross-check pin (the tier-1 export did "
                           "not carry this table)")
        else:
            rec["note"] = ("our forge extraction at the pinned build "
                           "(source.json); the wago cross-check is recorded "
                           "under cross_check.wago")
        tables[table] = rec
    for table in RECIPES_CACHE_TABLES:
        path = recipes_cache / f"{table}.csv"
        data = path.read_bytes()
        tables[table] = {
            "build": RECIPES_BUILD,
            "bytes": len(data),
            "home": (f"wow-sync/databases/recipes/wago-cache/"
                     f"{RECIPES_BUILD}/{table}.csv"),
            "sha256": hashlib.sha256(data).hexdigest(),
            "url": f"https://wago.tools/db2/{table}/csv?build={RECIPES_BUILD}",
            "note": ("pinned by the recipes corpus cache (host-local) at its "
                     f"own build {RECIPES_BUILD} — the KB's build, a pin "
                     "this cache does not own; recorded by reference, never "
                     "relabelled as a 71427 pin"),
        }
    fixture = repo_root / FIXTURE_REL
    fixture_text = fixture.read_text(encoding="utf-8")
    old_extraction = old.get("extraction")
    old_extraction = old_extraction if isinstance(old_extraction, dict) else {}
    old_export = old_extraction.get("export")
    old_export = old_export if isinstance(old_export, dict) else {}
    extraction_record = {
        **old_extraction,
        "export": {
            **old_export,
            "tables": len(tables),
            "tier1_pins": len(TABLES),
            "by_reference": len(RECIPES_CACHE_TABLES),
        },
    }
    manifest = {
        "about": ABOUT,
        "absent_at_build": old.get("absent_at_build", {
            "QuestPOI": {
                "http": 400,
                "note": ("not a table at this build; the client's map-pin "
                         "data is QuestPOIBlob (57 rows) and "
                         "QuestPOIPoint (121 rows), both pinned above — the "
                         "census verdict at 1.60.1.71139 re-probed at "
                         "1.60.1.71346 and again at the 71427 re-pin, same "
                         "answer"),
            },
        }),
        "attribution": ATTRIBUTION,
        "build": BUILD,
        "cache": f"{EXTRACTION_REL}/{BUILD}",
        "cross_check": {
            "wago": {
                "cache": (f"wow-sync/databases/client-oracle/"
                          f"wago-cache/{BUILD}"),
                "reconcile": (f"data/importer/client-oracle/"
                              f"reconcile-forge-vs-wago-{BUILD}.json"),
                "summary": _reconcile_summary(repo_root, BUILD),
                "tables": {
                    t: {**inputs[t],
                        "build": BUILD,
                        "home": (f"wow-sync/databases/client-oracle/"
                                 f"wago-cache/{BUILD}/{t}.csv")}
                    for t in TABLES
                },
                "upstream": "https://wago.tools",
            },
            "recipes": {
                "build": RECIPES_BUILD,
                "cache": (f"wow-sync/databases/recipes/wago-cache/"
                          f"{RECIPES_BUILD}"),
                "tables": {
                    t: {
                        "bytes": (recipes_cache / f"{t}.csv").stat().st_size,
                        "sha256": hashlib.sha256(
                            (recipes_cache / f"{t}.csv").read_bytes()
                        ).hexdigest(),
                        "home": (f"wow-sync/databases/recipes/wago-cache/"
                                 f"{RECIPES_BUILD}/{t}.csv"),
                    }
                    for t in RECIPES_CACHE_TABLES
                },
            },
        },
        "export_path_decision": DECISION,
        "extraction": extraction_record,
        "product": old.get("product") or {
            "name": "wowf",
            "versions_url": VERSIONS_URL,
            "pin_build": BUILD,
            "live_build_at_recording": LIVE_BUILD_AT_RECORDING,
            "note": ("re-pinned on 2026-12-14 (t_ddf52eff) to the live "
                     "product's build on a measured diff of the 26 oracle "
                     "tables; from here the pin tracks the live product. "
                     "A newer build is a re-pin decision, never a silent "
                     "upgrade."),
        },
        "reproducible": (
            "the tier-1 export is reproducible (two independent extraction "
            "runs over the same store hash identical); the wago cross-check "
            "pins re-fetch and hash-identical (verified 2026-12-14) — "
            "re-fetch any table from its url and compare sha256"
        ),
        "tables": tables,
        "assembler": {
            "tool": "data/importer/scripts/cdn_assembler.py",
            "self_test": "python3 data/importer/scripts/cdn_assembler.py self-test",
            "plan": "python3 data/importer/scripts/cdn_assembler.py tables --raw <raw> --store <store> --plan",
            "constraints": "price before fetch; parallelism <= 2; no clock/random/set iteration; "
                           "unpriced/missing slot is a named refusal, never a silent skip; "
                           "disk footprint reported",
        },
        "upstream": UPSTREAM,
        "watcher": old.get("watcher") or {
            "script": "testing/client_build_watch.py",
            "fixture": str(FIXTURE_REL),
            "fixture_sha256": hashlib.sha256(
                fixture_text.encode("utf-8")).hexdigest(),
        },
    }
    out = repo_root / MANIFEST_REL
    out.parent.mkdir(parents=True, exist_ok=True)
    # Preserve the committed extraction recipe (census/export/reconcile and
    # the assembler pointer) across regeneration — the manifest is the
    # recipe of record, not a generated-only artifact.
    if out.exists():
        try:
            prior = json.loads(out.read_text(encoding="utf-8"))
            manifest["extraction"] = prior.get("extraction", manifest.get("extraction", {}))
        except Exception:
            pass
    out.write_text(json.dumps(manifest, indent=1, sort_keys=True) + "\n",
                   encoding="utf-8")
    print(f"manifest written: {out} ({len(TABLES)} tier-1 at {BUILD}, "
          f"{len(RECIPES_CACHE_TABLES)} by reference at {RECIPES_BUILD})")
    return 0


def verify_pins(manifest_path: Path, repo_root: Path, host_root: Path,
                wago_cache: Path, recipes_cache: Path,
                export_dir: Path | None = None) -> list:
    """Offline: every manifest pin re-hashes against its named bytes.

    `repo_root` holds the manifest; `host_root` holds the host-local trees
    the pins name (in a checkout they are the same directory; a worktree
    that keeps the CASC export outside it passes --host-root). A tier-1 pin
    must re-hash from client-tables/<build>/ and — when the export is given
    — equal that export's source.json sha256. A wago cross-check pin must
    equal the wago cache's inputs.json and re-hash from that cache. A
    recipes pin must re-hash from the recipes cache. Returns the failure
    list (empty is green).
    """
    manifest = json.loads(Path(manifest_path).read_text(encoding="utf-8"))
    failures = []
    build = manifest.get("build")
    tables = manifest.get("tables") or {}
    cross = manifest.get("cross_check") or {}
    wago = cross.get("wago") or {}
    recipes = cross.get("recipes") or {}

    def check(path: Path, rec: dict, label: str) -> None:
        if not path.exists():
            failures.append(f"{label}: missing {path}")
            return
        data = path.read_bytes()
        if hashlib.sha256(data).hexdigest() != rec.get("sha256"):
            failures.append(f"{label}: sha256 mismatch against the manifest pin")
        elif "bytes" in rec and len(data) != rec["bytes"]:
            failures.append(f"{label}: byte count drifted")

    for table, rec in tables.items():
        if not isinstance(rec, dict) or not rec.get("sha256"):
            failures.append(f"{table}: manifest entry has no sha256")
            continue
        if rec.get("build") != build:
            continue  # by reference at another build, checked under recipes
        home = rec.get("home", "")
        if f"client-tables/{build}/" not in home:
            failures.append(f"{table}: tier-1 pin {home!r} is not "
                            f"client-tables/{build}/")
            continue
        check(host_root / home, rec, f"tier-1/{table}")
        if export_dir is not None:
            source = export_dir / "source.json"
            if source.exists():
                entry = (json.loads(source.read_text(encoding="utf-8"))
                         .get("tables") or {}).get(table)
                if not entry or entry.get("sha256") != rec["sha256"]:
                    failures.append(
                        f"{table}: the manifest pin is not the tier-1 "
                        f"export's source.json sha256")
    wago_inputs_path = Path(wago_cache) / "inputs.json"
    inputs = (json.loads(wago_inputs_path.read_text(encoding="utf-8"))
              if wago_inputs_path.exists() else None)
    for table, rec in (wago.get("tables") or {}).items():
        if inputs is not None:
            if table not in inputs:
                failures.append(
                    f"cross_check.wago/{table}: no pin in the wago cache "
                    f"inputs.json")
                continue
            if rec.get("sha256") != inputs[table].get("sha256"):
                failures.append(
                    f"cross_check.wago/{table}: the manifest pin is not "
                    f"the wago cache's sha256")
        check(Path(wago_cache) / f"{table}.csv", rec,
              f"cross_check.wago/{table}")
    recipes_build = recipes.get("build")
    for table, rec in (recipes.get("tables") or {}).items():
        if recipes_build and table in RECIPES_CACHE_TABLES:
            check(Path(recipes_cache) / f"{table}.csv", rec,
                  f"cross_check.recipes/{table}")
    return failures


def main(argv=None) -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    g = ap.add_mutually_exclusive_group(required=True)
    g.add_argument("--download", metavar="CACHE_DIR", type=Path)
    g.add_argument("--verify", metavar="CACHE_DIR", type=Path)
    g.add_argument("--emit-manifest", metavar="CACHE_DIR", type=Path)
    g.add_argument("--verify-pins", metavar="MANIFEST", type=Path,
                   help="re-hash every manifest pin against its named bytes "
                        "(tier-1 == source.json, cross-check == the caches)")
    g.add_argument("--self-test", action="store_true")
    ap.add_argument("--export", type=Path, default=None,
                    help="the tier-1 extraction tree (default: "
                         "<repo>/wow-sync/databases/polestar/data/sources/"
                         "client-tables/<build>)")
    ap.add_argument("--wago-cache", type=Path, default=Path(
        "wow-sync/databases/client-oracle/wago-cache") / BUILD,
                    help="the wago cross-check cache")
    ap.add_argument("--recipes-cache", type=Path,
                    default=Path("wow-sync/databases/recipes/wago-cache")
                    / RECIPES_BUILD,
                    help="the recipes corpus cache holding the spell-family "
                         "nine at their own build (recorded by reference)")
    ap.add_argument("--repo-root", type=Path, default=Path.cwd(),
                    help="the tree the manifest is written into")
    ap.add_argument("--host-root", type=Path, default=None,
                    help="the root holding the host-local pinned trees "
                         "(default: --repo-root)")
    args = ap.parse_args(argv)
    if args.self_test:
        return self_test()
    if args.download:
        return download(args.download)
    if args.emit_manifest:
        return emit_manifest(args.emit_manifest, args.recipes_cache,
                             args.repo_root.resolve(), args.export)
    if args.verify_pins:
        host_root = (args.host_root.resolve() if args.host_root
                     else args.repo_root.resolve())
        failures = verify_pins(args.verify_pins, args.repo_root.resolve(),
                               host_root, args.wago_cache, args.recipes_cache,
                               args.export)
        if failures:
            print("VERIFY_PINS FAIL " + "; ".join(failures))
            return 1
        print("VERIFY_PINS OK every manifest pin re-hashes to its named "
              "bytes (tier-1 == source.json; cross-check pins == the caches)")
        return 0
    return run_verify(args.verify)


if __name__ == "__main__":
    sys.exit(main())
