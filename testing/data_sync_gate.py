#!/usr/bin/env python3
"""The data-sync drift gate: one client build, every reference moving with it.

The oracle chain is CDN/forge extraction -> pinned store -> world-DB build
-> read model -> render -> gates. A client-data sync is pin-and-refuse by
design; what was missing is the machine check that everything moved
together. This gate is that check. The store's `source.json` — quoted
in-tree by the committed pin record `data/importer/client-oracle/
manifest.json` — is the single build + row-count truth, and every
downstream reference is compared against it:

1. `pin-record`             the committed manifest parses and pins a build
2. `store-vs-manifest`      the staged store's source.json mirrors the
                             committed record (host runs; by-reference
                             tables are exempt by their own build field)
3. `world-db-build-constant` BUILD in wow_world_db_build.py
4. `assembler-build-default` cdn_assembler.py's --build default
5. `census-manifest-build`   the tracked per-build census files under
                             data/importer/client-oracle/ (files-<build>.json,
                             manifest-keys-<build>.json, census-<full>.json)
6. `count-pins`              the known row-count pins in testing/ (today the
                             wago cross-check gate's ItemSparse and Item pins)
7. `testing-count-literals`  every count-shaped literal in testing/*.py is a
                             current store row count or a registered exception,
                             and a registered exception whose literal is gone
                             is itself a failure (a stale reason silences the
                             next literal of that value in that file)
8. `client-data-index`       docs/client-data-index.md counts, once it exists
                             in the tree (its own rule, now enforced)
9. `docs-build-strings`      data/AGENTS.md and docs/wdb-harvest.md build
                             strings (live state is the board, outside CI)

Host store vs CI: `wow-sync/` is host-local (gitignored). When the staged
store's source.json is present the gate uses its values as the truth and
verifies the committed manifest mirrors them (rule 2); in CI the committed
manifest is the truth. Tables pinned by reference at another build (the
spell-family nine at the recipes corpus' own build) are never relabelled
and are exempt from the mirror comparison by construction: their per-table
`build` field names their own build.

`docs/client-data-index.md` is enforced the moment it exists in the tree;
absence is a printed note, never a green. `docs/HISTORY.md` is never
checked: append-only history legitimately names old builds.

The count scan reads *.py under testing/ only — the known pin class lives
in gates, not data files — and skips `testing/fixtures/` (synthetic
self-test fixtures construct their own stores) and this file. A match
preceded by `%` is a URL-encoded space followed by digits (the ask routes
carry `%20...`), not a decimal literal.

Every rule has a planted defect in --self-test mode that must turn the
gate red BY NAME — a rule that cannot fail is not a gate.

Usage:
  data_sync_gate.py [--self-test]

Exits 0 green; non-zero names every stale spot on stdout, one per line.
"""

import json
import re
import subprocess
import sys
from pathlib import Path

import gates_common
from gates_common import REPO_ROOT as REPO

GATE = "DATA_SYNC_GATE"

MANIFEST_REL = "data/importer/client-oracle/manifest.json"
ORACLE_DIR_REL = "data/importer/client-oracle"
STORE_REL = "wow-sync/databases/polestar/data/sources/client-tables"
WORLD_DB_REL = "data/importer/scripts/wow_world_db_build.py"
ASSEMBLER_REL = "data/importer/scripts/cdn_assembler.py"
WAGO_GATE_REL = "testing/max_durability_wago_gate.py"
INDEX_REL = "docs/client-data-index.md"
AGENTS_REL = "data/AGENTS.md"
HARVEST_REL = "docs/wdb-harvest.md"

# Known row-count pins outside the store itself: a file that must still
# carry the live rows of the named table as a decimal literal. Seeded by
# `grep -rnoE '\b(19|20)[0-9]{3}\b' testing/` (2026-12-15): the only hits
# outside fixtures/ are the wago cross-check gate's ItemSparse 19377 (the
# card's named pin) and, in the same file and the same class, Item 31984.
# A build bump that moves these rows must regenerate the crosscheck
# fixture and its pins (docs/data-sync.md) — the gate names the file.
KNOWN_COUNT_PINS = [
    (WAGO_GATE_REL, "ItemSparse"),
    (WAGO_GATE_REL, "Item"),
]

# A count-shaped literal in testing/*.py that is deliberately NOT a store
# row count, with the reason. (ask_serve_smoke.py's "%20100" is a
# URL-encoded space followed by "100", excluded structurally by the %
# guard, not listed here.)
NOT_ROW_PINS = {
    ("testing/item_page_gate.py", 19019):
        "an item id quoted in the hide-when-empty docstring (the Thunderfury "
        "reference item), not a store row count",
    ("testing/item_name_overlay_gate.py", 19019):
        "the Thunderfury reference item id in prose ('19019 shape'), not a "
        "store row count",
    ("testing/item_name_overlay_gate.py", 20281):
        "sell_price_copper for item 16687 from the pinned pre-#623 rendered "
        "tree, not a store row count",
}

# The count scan never looks inside synthetic self-test fixtures (they
# construct their own stores), nor at this gate's own source.
COUNT_SCAN_EXCLUDED = ("testing/fixtures/", "testing/data_sync_gate.py")

COUNT_LITERAL = re.compile(r"\b(19|20)\d{3}\b")
FULL_BUILD = re.compile(r"\b1\.\d+\.\d+\.(\d{5})\b")
SHORT_BUILD = re.compile(r"\b(7\d{4})\b")


class Store:
    """The single build + rows truth the whole gate compares against."""

    def __init__(self, build, tables, rows_source, source=None):
        self.build = build                    # full build, "1.60.1.71427"
        self.short = build.rsplit(".", 1)[-1]  # "71427"
        self.tables = tables                  # name -> rows (int) or None
        self.rows_source = rows_source        # "source.json" | "manifest.json"
        self.source = source                  # parsed source.json (host mode)


def load_pin_record(tree):
    """(manifest, failure-detail). The committed record is required: every
    other rule reads the store through it."""
    path = Path(tree) / MANIFEST_REL
    try:
        manifest = json.loads(path.read_text())
    except FileNotFoundError:
        return None, f"the committed pin record {MANIFEST_REL} is missing"
    except (json.JSONDecodeError, UnicodeDecodeError) as exc:
        return None, f"the committed pin record {MANIFEST_REL} does not parse: {exc}"
    build = manifest.get("build")
    if not isinstance(build, str) or not re.fullmatch(r"1\.\d+\.\d+\.\d{5}", build):
        return None, f"the committed pin record has no usable build field: {build!r}"
    if not isinstance(manifest.get("tables"), dict) or not manifest["tables"]:
        return None, f"the committed pin record {MANIFEST_REL} carries no tables"
    return manifest, None


def build_store(tree, manifest):
    """(Store, notes). Host mode: the staged source.json is the truth. CI
    mode: the committed record is the truth. Every pinned table is carried
    either way; by-reference tables carry rows only in host mode (the
    record pins them at their own build and never mirrors their rows)."""
    build = manifest["build"]
    notes = []
    spath = Path(tree) / STORE_REL / build / "source.json"
    if spath.exists():
        source = json.loads(spath.read_text())
        tables = {name: rec.get("rows")
                  for name, rec in source.get("tables", {}).items()}
        return Store(build, tables, "source.json", source), notes
    tables = {name: rec.get("rows")
              for name, rec in manifest["tables"].items()}
    notes.append(
        f"host store not staged under {STORE_REL}/{build}/ (wow-sync/ is "
        "gitignored; CI is manifest-only) — the committed pin record is "
        "the store truth; by-reference row counts are unverifiable here")
    return Store(build, tables, "manifest.json"), notes


def read_or_missing(tree, rel):
    path = Path(tree) / rel
    if not path.exists():
        return None, f"{rel} is missing"
    return path.read_text(), None


# --------------------------------------------------------------------------
# rules: each returns (fail_details, notes); green is ([], anything)
# --------------------------------------------------------------------------

def rule_pin_record(tree, store):
    _, detail = load_pin_record(tree)
    return ([detail] if detail else []), []


def rule_store_vs_manifest(tree, store):
    if store.rows_source != "source.json":
        return [], []  # nothing staged: this rule is a host-run rule
    if store.source.get("build") != store.build:
        return ([f"staged source.json build {store.source.get('build')!r} "
                 f"!= pin record build {store.build!r}"], [])
    manifest, detail = load_pin_record(tree)
    if detail:
        return [detail], []
    bad = []
    for name, rec in sorted(manifest["tables"].items()):
        if rec.get("build") != manifest["build"]:
            continue  # pinned by reference at its own build — never relabelled
        srec = store.source.get("tables", {}).get(name)
        if srec is None:
            bad.append(f"{name}: pinned in the record, absent from source.json")
            continue
        for field in ("rows", "sha256", "bytes"):
            if rec.get(field) != srec.get(field):
                bad.append(f"{name}.{field}: record says {rec.get(field)!r}, "
                           f"staged store says {srec.get(field)!r}")
    return ([f"the committed pin record does not mirror the staged store: "
             + "; ".join(bad)] if bad else []), []


def rule_world_db_build_constant(tree, store):
    text, miss = read_or_missing(tree, WORLD_DB_REL)
    if miss:
        return [miss], []
    match = re.search(r'^BUILD\s*=\s*"([^"]+)"', text, re.M)
    if match is None:
        return [f"{WORLD_DB_REL}: no BUILD constant found (the pin moved shape)"], []
    if match.group(1) != store.build:
        return ([f"{WORLD_DB_REL}: BUILD = {match.group(1)!r} but the store "
                 f"is pinned at {store.build!r}"], [])
    return [], []


def rule_assembler_build_default(tree, store):
    text, miss = read_or_missing(tree, ASSEMBLER_REL)
    if miss:
        return [miss], []
    defaults = re.findall(
        r'add_argument\(\s*"--build",\s*default="(\d+)"', text)
    if not defaults:
        return [f"{ASSEMBLER_REL}: no --build default found (the pin moved shape)"], []
    bad = [d for d in defaults if d != store.short]
    if bad:
        return ([f"{ASSEMBLER_REL}: --build default {bad!r} but the store's "
                 f"short build is {store.short!r}"], [])
    return [], []


def rule_census_manifest_build(tree, store):
    odir = Path(tree) / ORACLE_DIR_REL
    if not odir.is_dir():
        return [f"{ORACLE_DIR_REL}/ is missing"], []
    bad = []
    for pattern, key, want in (
        ("files-*.json", "build", store.short),
        ("manifest-keys-*.json", "build", store.short),
    ):
        found = sorted(odir.glob(pattern))
        if len(found) != 1:
            bad.append(f"{pattern}: {len(found)} tracked census manifests "
                        f"({[f.name for f in found]}), expected exactly one")
            continue
        stem = found[0].stem.rsplit("-", 1)[-1]
        if stem != want:
            bad.append(f"{found[0].name}: filename build {stem!r} != store "
                      f"build {want!r}")
        try:
            data = json.loads(found[0].read_text())
        except (json.JSONDecodeError, UnicodeDecodeError) as exc:
            bad.append(f"{found[0].name}: does not parse: {exc}")
            continue
        if data.get(key) != want:
            bad.append(f"{found[0].name}: build field {data.get(key)!r} != "
                       f"store build {want!r}")
    census = sorted(odir.glob("census-*.json"))
    if len(census) != 1:
        bad.append(f"census-*.json: {len(census)} census files "
                   f"({[f.name for f in census]}), expected exactly one")
    else:
        stem = census[0].stem.split("-", 1)[-1]
        if stem != store.build:
            bad.append(f"{census[0].name}: filename build {stem!r} != store "
                       f"build {store.build!r}")
        data = json.loads(census[0].read_text())
        if data.get("build") != store.build:
            bad.append(f"{census[0].name}: build field {data.get('build')!r} "
                       f"!= store build {store.build!r}")
    return ([f"the tracked census manifests are stale: " + "; ".join(bad)]
            if bad else []), []


def rule_count_pins(tree, store):
    bad = []
    for rel, table in KNOWN_COUNT_PINS:
        text, miss = read_or_missing(tree, rel)
        if miss:
            bad.append(f"{rel} (the known {table} count pin) is missing")
            continue
        rows = store.tables.get(table)
        if rows is None:
            bad.append(f"{rel}: cannot verify the {table} pin — the store "
                        f"truth carries no rows for {table} (unmirrored or "
                        "by-reference; a pin the record cannot see is a pin "
                        "that has drifted)")
            continue
        if not re.search(rf"(?<![\w.]){rows}(?![\w.])", text):
            stale = sorted({m.group(0)
                            for m in COUNT_LITERAL.finditer(text)} - {str(rows)})
            hint = (f" (count-shaped literals there now: {stale})"
                    if stale else "")
            bad.append(f"{rel}: no longer pins {table} rows ({rows}) — the "
                       f"pin is stale{hint}; regenerate the crosscheck "
                       "fixture and its pins (docs/data-sync.md)")
    return ([f"known count pins drifted: " + "; ".join(bad)] if bad else []), []


def rule_testing_count_literals(tree, store, files=None):
    known = {r for r in store.tables.values() if isinstance(r, int)}
    tracked = files is None
    if files is None:  # plain call: tracked .py files only, like the
        # data-policy gate — untracked scratch in testing/ is not a pin
        out = subprocess.run(
            ["git", "-C", str(tree), "ls-files", "testing/*.py"],
            capture_output=True, text=True)
        files = [f for f in out.stdout.splitlines() if f]
    bad = []
    used = set()
    for rel in files:
        posix = Path(rel).as_posix()
        if any(posix == ex or posix.startswith(ex) for ex in COUNT_SCAN_EXCLUDED):
            continue
        path = Path(tree) / rel
        if not path.exists():
            continue
        text = path.read_text()
        for m in COUNT_LITERAL.finditer(text):
            if m.start() > 0 and text[m.start() - 1] == "%":
                continue  # "%20" + digits: a URL-encoded space, not a literal
            value = int(m.group(0))
            if value in known:
                continue
            if (posix, value) in NOT_ROW_PINS:
                used.add((posix, value))
                continue
            bad.append(f"{posix}:{text.count(chr(10), 0, m.start()) + 1}: "
                       f"{value} matches no store table rows — either the pin "
                       "is stale (see docs/data-sync.md) or it is not a row "
                       "count and belongs in data_sync_gate.py's NOT_ROW_PINS "
                       "with a reason")
    # A registered exception whose literal is gone is a hole, not a pass:
    # the reason is the only thing keeping the scan silent on that number,
    # so a stale reason would hide the next genuine count literal added to
    # the same file. Registered exceptions have to keep earning their keep.
    for rel, value in sorted(set(NOT_ROW_PINS) - used):
        path = Path(tree) / rel
        if not path.exists():
            if tracked:
                bad.append(f"{rel}: NOT_ROW_PINS registers {value} but the "
                           "file is not in the tree — drop the stale exception")
            continue
        bad.append(f"{rel}: NOT_ROW_PINS registers {value} as "
                   f"{NOT_ROW_PINS[(rel, value)]!r}, but no such literal is in "
                   "the file any more (it was removed, or it is now a store "
                   "row count) — drop the stale exception")
    return ([f"count-shaped literals in testing/ that no store table has: "
             + "; ".join(bad)] if bad else []), []


def parse_index_counts(text):
    """[(table, count)] from the index's table rows: backticked table names
    in the first cell paired positionally with the comma-formatted counts
    in the second. Rows with placeholders ('small ref tables', '—',
    'Recipe-derived') or a name/count mismatch are skipped — the index's
    own rule is counts regenerated from source.json, so a verifiable pair
    must equal the store."""
    pairs = []
    for line in text.splitlines():
        if not line.lstrip().startswith("|"):
            continue
        cells = line.split("|")
        if len(cells) < 3:
            continue
        names = re.findall(r"`([A-Za-z0-9]+)`", cells[1])
        numbers = [int(n.replace(",", ""))
                   for n in re.findall(r"\d[\d,]*", cells[2])]
        if not names or not numbers or len(names) != len(numbers):
            continue
        pairs.extend(zip(names, numbers))
    return pairs


def rule_client_data_index(tree, store):
    path = Path(tree) / INDEX_REL
    if not path.exists():
        return [], ["docs/client-data-index.md is not in this tree — its "
                    "count rule is enforced the moment it lands"]
    text = path.read_text()
    bad, notes = [], []
    builds = re.findall(r"\bBuild:\s*(1\.\d+\.\d+\.\d{5})", text)
    for b in builds:
        if b != store.build:
            bad.append(f"index names build {b!r}, the store is pinned at "
                       f"{store.build!r}")
    for header in re.findall(r"Rows \((\d{5})\)", text):
        if header != store.short:
            bad.append(f"index column header 'Rows ({header})' != store "
                       f"short build {store.short!r}")
    for name, count in parse_index_counts(text):
        rows = store.tables.get(name)
        if name not in store.tables:
            notes.append(f"index names `{name}` ({count}), which the store "
                         "does not carry as a table — count not verifiable "
                         "against source.json")
        elif rows is None:
            notes.append(f"index count for `{name}` ({count}) is not "
                         "verifiable in manifest-only mode (by-reference "
                         "table, pinned at its own build; the host run "
                         "verifies it)")
        elif rows != count:
            bad.append(f"index says `{name}` has {count:,} rows, source.json "
                       f"says {rows:,}")
    return ([f"docs/client-data-index.md counts drifted: " + "; ".join(bad)]
            if bad else []), notes


def rule_docs_build_strings(tree, store):
    bad = []
    for rel, patterns in (
        (AGENTS_REL, ((FULL_BUILD, store.build),)),
        (HARVEST_REL, ((SHORT_BUILD, store.short), (FULL_BUILD, store.build))),
    ):
        text, miss = read_or_missing(tree, rel)
        if miss:
            bad.append(miss)
            continue
        for pattern, want in patterns:
            stale = sorted({m.group(0) for m in pattern.finditer(text)}
                           - {want})
            if stale:
                bad.append(f"{rel}: build string(s) {stale} != the store's "
                           f"{want!r}")
    return ([f"docs prose drifted from the store build: " + "; ".join(bad)]
            if bad else []), []


# --------------------------------------------------------------------------
# runner
# --------------------------------------------------------------------------

def run_all(tree, files=None, manifest=None, quiet=False):
    """(failures [(rule, detail)], notes [str]) over the whole tree."""
    failures, notes = [], []
    if manifest is None:
        manifest, detail = load_pin_record(tree)
    else:
        detail = None
    if detail:
        return [("pin-record", detail)], notes
    store, store_notes = build_store(tree, manifest)
    notes.extend(store_notes)
    checks = (
        ("pin-record", lambda: rule_pin_record(tree, store)),
        ("store-vs-manifest", lambda: rule_store_vs_manifest(tree, store)),
        ("world-db-build-constant",
         lambda: rule_world_db_build_constant(tree, store)),
        ("assembler-build-default",
         lambda: rule_assembler_build_default(tree, store)),
        ("census-manifest-build",
         lambda: rule_census_manifest_build(tree, store)),
        ("count-pins", lambda: rule_count_pins(tree, store)),
        ("testing-count-literals",
         lambda: rule_testing_count_literals(tree, store, files=files)),
        ("client-data-index", lambda: rule_client_data_index(tree, store)),
        ("docs-build-strings", lambda: rule_docs_build_strings(tree, store)),
    )
    for name, rule in checks:
        details, rule_notes = rule()
        notes.extend(rule_notes)
        failures.extend((name, d) for d in details)
    return failures, notes


def main():
    if "--self-test" in sys.argv:
        self_test()
        print(f"{GATE} OK self-test green")
        return
    failures, notes = run_all(REPO)
    for note in notes:
        print(f"{GATE} note: {note}")
    for rule, detail in failures:
        print(f"{GATE} FAIL {rule}: {detail}")
    if failures:
        print(f"{GATE} FAIL {len(failures)} stale reference(s) named above — "
              "fix them in the same change (docs/data-sync.md)",
              file=sys.stderr)
        sys.exit(1)
    print(f"{GATE} OK every downstream reference moved with the store")


# --------------------------------------------------------------------------
# self-test: a synthetic mini-tree, planted defects, death by name
# --------------------------------------------------------------------------

MINI_BUILD = "1.60.1.77777"
MINI_SHORT = "77777"


def mini_manifest(item_sha=None):
    return json.dumps({
        "build": MINI_BUILD,
        "tables": {
            "ItemSparse": {"build": MINI_BUILD, "rows": 19377,
                           "sha256": item_sha or "aa" * 32, "bytes": 100},
            "Item": {"build": MINI_BUILD, "rows": 31984,
                     "sha256": "bb" * 32, "bytes": 200},
            "Spell": {"build": "1.60.1.71346", "sha256": "cc" * 32,
                      "bytes": 300},
        },
    }, indent=1)


MINI_SOURCE = json.dumps({
    "build": MINI_BUILD,
    "tables": {
        "ItemSparse": {"rows": 19377, "sha256": "aa" * 32, "bytes": 100},
        "Item": {"rows": 31984, "sha256": "bb" * 32, "bytes": 200},
        "Spell": {"rows": 32197, "sha256": "dd" * 32, "bytes": 400},
    },
}, indent=1)


def mini_tree():
    """The green baseline: every reference moving with a 1.60.1.77777
    store. Formats mirror the real files; contents are synthetic."""
    index = (
        "# Client-data index\n\n"
        f"Build: {MINI_BUILD}.\n\n"
        f"| Exported table | Rows ({MINI_SHORT}) | Feeds |\n"
        "|---|---|---|\n"
        "| `Item` / `ItemSparse` | 31,984 / **19,377 named** | the corpus |\n"
        "| `icons/` (BLP) | — | icons |\n"
    )
    return {
        MANIFEST_REL: mini_manifest(),
        f"{STORE_REL}/{MINI_BUILD}/source.json": MINI_SOURCE,
        WORLD_DB_REL: f'BUILD = "{MINI_BUILD}"\n',
        ASSEMBLER_REL: f'p.add_argument("--build", default="{MINI_SHORT}")\n',
        f"{ORACLE_DIR_REL}/files-{MINI_SHORT}.json":
            json.dumps({"build": MINI_SHORT}),
        f"{ORACLE_DIR_REL}/manifest-keys-{MINI_SHORT}.json":
            json.dumps({"build": MINI_SHORT}),
        f"{ORACLE_DIR_REL}/census-{MINI_BUILD}.json":
            json.dumps({"build": MINI_BUILD}),
        WAGO_GATE_REL: ("need(cx['sparse']['common'] == 19377 and "
                        "cx['sparse']['field_diffs'] == 0)\n"
                        "need(cx['item']['common'] == 31984 and "
                        "cx['item']['wago_only'] == 27)\n"),
        "testing/clean_probe.py": "PIN = 19377  # a store row count\n",
        INDEX_REL: index,
        AGENTS_REL: f"census pinned at {MINI_BUILD} under importer/\n",
        HARVEST_REL: f"--build {MINI_SHORT} --expect-build {MINI_SHORT}\n",
    }


def plants():
    """Each planted lie: (target rule, mutated files, deleted files).
    The stale constant, stale count and stale doc the card names are
    plants 1, 6 and 8."""
    index_bad_build = (
        "# Client-data index\n\n"
        f"Build: 1.60.1.77776.\n\n"                       # stale doc build
        f"| Exported table | Rows ({MINI_SHORT}) | Feeds |\n"
        "|---|---|---|\n"
        "| `Item` / `ItemSparse` | 31,984 / **19,377 named** | the corpus |\n"
    )
    index_bad_count = (
        "# Client-data index\n\n"
        f"Build: {MINI_BUILD}.\n\n"
        f"| Exported table | Rows ({MINI_SHORT}) | Feeds |\n"
        "|---|---|---|\n"
        "| `Item` / `ItemSparse` | 31,984 / **19,378 named** | the corpus |\n"
    )
    return [
        ("pin-record", {MANIFEST_REL: "{\"build"}, []),
        ("store-vs-manifest", {MANIFEST_REL: mini_manifest(item_sha="ee" * 32)}, []),
        ("world-db-build-constant",
         {WORLD_DB_REL: 'BUILD = "1.60.1.77776"\n'}, []),
        ("assembler-build-default",
         {ASSEMBLER_REL: 'p.add_argument("--build", default="77776")\n'}, []),
        ("census-manifest-build",
         {f"{ORACLE_DIR_REL}/files-77776.json": json.dumps({"build": "77776"})},
          [f"{ORACLE_DIR_REL}/files-{MINI_SHORT}.json"]),
        ("census-manifest-build",
         {f"{ORACLE_DIR_REL}/census-{MINI_BUILD}.json":
          json.dumps({"build": "1.60.1.77776"})}, []),
        ("count-pins",
         {WAGO_GATE_REL: ("need(cx['sparse']['common'] == 19378 and "
                           "cx['sparse']['field_diffs'] == 0)\n"
                           "need(cx['item']['common'] == 31984 and "
                           "cx['item']['wago_only'] == 27)\n")}, []),
        ("testing-count-literals",
         {"testing/stray_probe.py": "BUDGET = 19999\n"}, []),
        ("client-data-index", {INDEX_REL: index_bad_build}, []),
        ("client-data-index", {INDEX_REL: index_bad_count}, []),
        ("docs-build-strings",
         {AGENTS_REL: "census pinned at 1.60.1.77776 under importer/\n"}, []),
        ("docs-build-strings",
         {HARVEST_REL: "--build 77776 --expect-build 77776\n"}, []),
    ]


def write_mini(root, files):
    for rel, content in files.items():
        path = Path(root) / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content)


def self_test():
    import tempfile
    # the count scan of a synthetic tree takes the tree's own .py files
    # (no git there); the real run scans tracked files only
    def tree_files(root):
        return [p.relative_to(root).as_posix()
                for p in sorted(Path(root).rglob("*.py"))]

    # 1. baseline green in BOTH modes (host store staged, and CI manifest-only)
    with tempfile.TemporaryDirectory() as tmp:
        write_mini(tmp, mini_tree())
        manifest, detail = load_pin_record(tmp)
        assert detail is None, f"baseline pin-record failed: {detail}"
        for label, drops in (("host mode", []),
                             ("CI mode (manifest-only)",
                              [f"{STORE_REL}/{MINI_BUILD}/source.json"])):
            with tempfile.TemporaryDirectory() as root:
                files = dict(mini_tree())
                for d in drops:
                    files.pop(d, None)
                write_mini(root, files)
                failures, notes = run_all(root, files=tree_files(root),
                                          manifest=manifest)
            assert not failures, \
                f"baseline must be green ({label}): {failures}"
            if "CI" in label:
                assert any("manifest-only" in n for n in notes), \
                    "CI mode must say the committed record is the truth"
            print(f"baseline green in {label}")

    # 2. every plant dies by name — and only its target rule fires
    #    (one designed exception: a stale count pin in the wago gate file
    #    is also a stray count literal, so the scan fires with it — two
    #    nets, one fish; every other rule must stay silent)
    for target, mutated, dropped in plants():
        with tempfile.TemporaryDirectory() as tmp:
            files = dict(mini_tree())
            for rel, content in mutated.items():
                files[rel] = content
            for rel in dropped:
                files.pop(rel, None)
            write_mini(tmp, files)
            if target == "pin-record":
                _, detail = load_pin_record(tmp)
                assert detail, "planted pin-record was NOT refused"
                print("planted pin-record: refused by name")
                continue
            manifest, detail = load_pin_record(tmp)
            assert detail is None, \
                f"plant {target} broke the pin record itself: {detail}"
            failures, _notes = run_all(tmp, files=tree_files(tmp),
                                      manifest=manifest)
            fired = {rule for rule, _ in failures}
            if target == "count-pins":
                assert fired == {"count-pins", "testing-count-literals"}, \
                    f"planted {target}: fired {fired}, expected the pin " \
                    "rule and the literal scan both"
            else:
                assert fired == {target}, \
                    f"planted {target}: fired {fired} (false positives: " \
                    f"{fired - {target}})"
            print(f"planted {target}: refused by name")

    # 3. NOT_ROW_PINS earns its keep: a registered non-row literal passes,
    # and a registration whose literal is gone fails by name (a stale
    # exception silences every future literal of that value in that file)
    with tempfile.TemporaryDirectory() as root:
        write_mini(root, mini_tree())
        probe = Path(root) / "testing/probe_budget.py"
        probe.parent.mkdir(parents=True, exist_ok=True)
        probe.write_text("BUDGET = 19999\n")
        manifest, detail = load_pin_record(root)
        assert detail is None, f"NOT_ROW_PINS fixture broke the pin record: {detail}"
        store, _ = build_store(root, manifest)
        saved = dict(NOT_ROW_PINS)
        try:
            NOT_ROW_PINS[("testing/probe_budget.py", 19999)] = "a byte budget"
            failures, _ = rule_testing_count_literals(
                root, store, files=["testing/probe_budget.py"])
            assert not failures, \
                f"a registered non-row literal must pass: {failures}"
            NOT_ROW_PINS[("testing/probe_budget.py", 12345)] = "gone"
            probe.write_text("BUDGET = 19999\n")
            failures, _ = rule_testing_count_literals(
                root, store, files=["testing/probe_budget.py"])
            assert any("12345" in d for d in failures), \
                f"a stale NOT_ROW_PINS entry must fail by name: {failures}"
            print("NOT_ROW_PINS: registered literal passes; stale entry "
                  "refused by name")
        finally:
            NOT_ROW_PINS.clear()
            NOT_ROW_PINS.update(saved)
    print(f"self-test: all {len(plants())} planted defects died by name; "
          "both modes of the baseline stayed green")


if __name__ == "__main__":
    main()
