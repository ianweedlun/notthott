#!/usr/bin/env python3
"""Fetch and pin the client oracle: wago.tools DB2 exports at the pinned build.

Owner decision (t_1c332ad4, 2026-12-14): the wow-client data is the oracle —
the highest source of truth in the precedence ladder (client tier above kb and
server). The local client install and its crawlable exports were deleted; the
export path decision is (a): wago.tools at the exact build is the client
oracle for every table it serves. wago.tools serves Blizzard's own DB2 tables
extracted from the product's CASC storage, so a pinned export at the pinned
build is client data, not a third-party opinion. The gap inventory
(`data/importer/client-oracle/manifest.json`) records the one table the
oracle needs that wago does not serve at this build (QuestPOI: absent at
build — the real tables are QuestPOIBlob/QuestPOIPoint) and the spell-family
nine already pinned in the recipes cache.

Two steps, split at the network boundary (the wow_corpus_build.py pattern):

  # 1. Fetch (network; records per-table Last-Modified + sha256):
  python3 client_oracle_fetch.py --download <cache-dir>

  # 2. Verify (offline; re-hashes every file against the cache's inputs.json):
  python3 client_oracle_fetch.py --verify <cache-dir>
  python3 client_oracle_fetch.py --self-test

The cache is a host-local staged artifact (wow-sync/ is not committed). The
committed pin is `data/importer/client-oracle/manifest.json`, written by
`--emit-manifest`; it carries, per table: sha256, byte count, row count, the
HTTP Last-Modified and the exact URL — so any host can re-fetch the bytes and
hash-verify them. No client data lands un-pinned.

Attribution: DB2 table data © Blizzard Entertainment; extracted and served by
wago.tools (https://wago.tools). Bytes stay host-local; the repository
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

ATTRIBUTION = (
    "DB2 table data (c) Blizzard Entertainment; extracted and served by "
    "wago.tools (https://wago.tools). The repository commits pins, never "
    "game data: bytes are host-local staged artifacts, hash-verified on read."
)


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


def self_test() -> int:
    """Two plants, both of which --verify must name: a pin for a table the
    oracle does not own, and a tampered byte under a valid pin."""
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


def emit_manifest(cache: Path, recipes_cache: Path, repo_root: Path) -> int:
    """Write the committed pin: per-table sha256/rows/Last-Modified/url for
    every oracle table — this cache's and the recipes cache's by reference —
    plus the watcher's fixture pin and the attribution."""
    inputs = json.loads((cache / "inputs.json").read_text(encoding="utf-8"))
    tables = {}
    for table in TABLES:
        rec = dict(inputs[table])
        rec["home"] = f"wow-sync/databases/client-oracle/wago-cache/{BUILD}/{table}.csv"
        tables[table] = rec
    for table in RECIPES_CACHE_TABLES:
        path = recipes_cache / f"{table}.csv"
        data = path.read_bytes()
        tables[table] = {
            "home": f"wow-sync/databases/recipes/wago-cache/{RECIPES_BUILD}/{table}.csv",
            "bytes": len(data),
            "sha256": hashlib.sha256(data).hexdigest(),
            "url": f"https://wago.tools/db2/{table}/csv?build={RECIPES_BUILD}",
            "build": RECIPES_BUILD,
            "note": "pinned by the recipes corpus cache (host-local) at its "
                    f"own build {RECIPES_BUILD} — the KB's build, a pin this "
                    "cache does not own; see also its inputs.json",
        }
    fixture = repo_root / FIXTURE_REL
    fixture_text = fixture.read_text(encoding="utf-8")
    manifest = {
        "about": "The client oracle's pin (t_1c332ad4, re-pinned by "
                 "t_ddf52eff, 2026-12-14): wago.tools DB2 exports at the "
                 "live `wowf` product's build are the game client's own "
                 "tables — the precedence ladder's tier 1. The bytes are "
                 "host-local staged artifacts (never committed); this manifest "
                 "is the committed record any host re-fetches and "
                 "hash-verifies against.",
        "attribution": ATTRIBUTION,
        "export_path_decision": "(a) wago.tools at the exact build is the "
                                "client oracle for every table it serves; no "
                                "local client install is required",
        "build": BUILD,
        "upstream": "https://wago.tools",
        "product": {
            "name": "wowf",
            "versions_url": VERSIONS_URL,
            "pin_build": BUILD,
            "live_build_at_recording": LIVE_BUILD_AT_RECORDING,
            "note": f"re-pinned on 2026-12-14 (t_ddf52eff) from the KB's "
                    f"1.60.1.71346 to the live product's "
                    f"1.60.1.{LIVE_BUILD_AT_RECORDING} on a measured diff of "
                    f"all 26 oracle tables (7 moved; the disagreement list is "
                    f"data/importer/client-oracle/re-pin-2026-12-14-71427.md)"
                    f". From here the pin tracks the live product; "
                    f"testing/client_build_watch.py flags any further "
                    f"movement. A newer build is a re-pin decision, never a "
                    f"silent upgrade.",
        },
        "watcher": {
            "script": "testing/client_build_watch.py",
            "fixture": str(FIXTURE_REL),
            "fixture_sha256": hashlib.sha256(
                fixture_text.encode("utf-8")).hexdigest(),
        },
        "cache": f"wow-sync/databases/client-oracle/wago-cache/{BUILD}",
        "reproducible": "two independent --download runs over the same build "
                        "hash identical (verified 2026-12-14); re-fetch any "
                        "table from its url and compare sha256",
        "tables": tables,
        "assembler": {
            "tool": "data/importer/scripts/cdn_assembler.py",
            "self_test": "python3 data/importer/scripts/cdn_assembler.py self-test",
            "plan": "python3 data/importer/scripts/cdn_assembler.py tables --raw <raw> --store <store> --plan",
            "constraints": "price before fetch; parallelism <= 2; no clock/random/set iteration; "
                           "unpriced/missing slot is a named refusal, never a silent skip; "
                           "disk footprint reported",
        },
        "absent_at_build": {
            "QuestPOI": {
                "http": 400,
                "note": "not a table at this build; the client's map-pin data "
                        "is QuestPOIBlob (57 rows) and QuestPOIPoint (121 "
                        "rows), both pinned above — the census verdict at "
                        "1.60.1.71139 re-probed at 1.60.1.71346 and again at "
                        "the 71427 re-pin, same answer",
            },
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
    print(f"manifest written: {out} ({len(tables)} tables pinned)")
    return 0


def main(argv=None) -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    g = ap.add_mutually_exclusive_group(required=True)
    g.add_argument("--download", metavar="CACHE_DIR", type=Path)
    g.add_argument("--verify", metavar="CACHE_DIR", type=Path)
    g.add_argument("--emit-manifest", metavar="CACHE_DIR", type=Path)
    g.add_argument("--self-test", action="store_true")
    ap.add_argument("--recipes-cache", type=Path,
                    default=Path("wow-sync/databases/recipes/wago-cache")
                    / RECIPES_BUILD,
                    help="the recipes corpus cache holding the spell-family "
                         "nine at their own build (recorded by reference)")
    ap.add_argument("--repo-root", type=Path, default=Path.cwd(),
                    help="the tree the manifest is written into")
    args = ap.parse_args(argv)
    if args.self_test:
        return self_test()
    if args.download:
        return download(args.download)
    if args.emit_manifest:
        return emit_manifest(args.emit_manifest, args.recipes_cache,
                             args.repo_root.resolve())
    return run_verify(args.verify)


if __name__ == "__main__":
    sys.exit(main())
