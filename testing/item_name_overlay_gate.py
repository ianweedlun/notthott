#!/usr/bin/env python3
"""The named-item overlay gate: the backfill reaches r_items AND a page.

The discovery brief for `Items missing from database` (kanban comment 1234)
named the cheapest real test: render ONE candidate r_items row into a scratch
model and gate the tree in supplied mode — no 569 MB render, no re-blessed
goldens. This gate is that test, over the whole eight-row Magister's Regalia
overlay, with a second tree as the no-regression control:

  * build the committed fixture KB, then the read model WITHOUT the overlay;
  * render that tree (baseline);
  * drop the COMMITTED pinned overlay into the same fixture home, rebuild, and
    render again (overlay tree);
  * assert the eight r_items rows carry every declared column and honest
    stamps, assert the eight pages render with the 19019 shape, assert both
    indices gained exactly those rows, and assert every other item page is
    byte-identical between the two trees;
  * field-level: every sell_price_copper receipt names the historical tree
    its value is pinned to (build + date) and never says "same build", and
    the max_durability receipt keeps its stale-extract standing;
  * run `item_page_gate.py --model ... --dist ...` in supplied mode over the
    overlay tree, the gate that gates the real corpus.

`--self-test` plants two defects — the 16682 row removed from the overlay
(with its manifest re-declared honestly) and the eight sell-price receipts
put back to "same build" — and proves the gate dies by name on each. Usage:

  item_name_overlay_gate.py
  item_name_overlay_gate.py --self-test
"""

import base64
import json
import os
import re
import shutil
import sqlite3
import subprocess
import sys
import tempfile
from pathlib import Path

import gates_common
from gates_common import REPO_ROOT as REPO

OVERLAY_DIR = REPO / "data" / "importer" / "item-name-overlay"
OVERLAY_FILE = OVERLAY_DIR / "magisters-regalia.json"
OVERLAY_MANIFEST = OVERLAY_DIR / "source.json"
DATASET = "magisters-regalia-overlay"
# The acceptance expectations, hand-pinned from the brief and the Wowhead
# reference — never read back from the dataset the build consumes (a gate that
# trusts the code it gates is not a gate).
BOOT = {
    "id": 16682, "name": "Magister's Boots", "item_class": "Armor",
    "quality": "Rare", "quality_id": 3, "sell_price_copper": 14582,
    "starts_quest": None, "wowhead": None, "source_db": DATASET,
    "source_table": "items", "source_id": 16682, "max_durability": 40,
}
NAMES = {
    16682: "Magister's Boots", 16683: "Magister's Bindings",
    16684: "Magister's Gloves", 16685: "Magister's Belt",
    16686: "Magister's Crown", 16687: "Magister's Leggings",
    16688: "Magister's Robes", 16689: "Magister's Mantle",
}
PRICES = {16682: 14582, 16683: 8765, 16684: 9093, 16685: 8694,
          16686: 15912, 16687: 20281, 16688: 22445, 16689: 14597}
ICONS = {16682: 132536, 16683: 133365, 16684: 132951, 16685: 132497,
         16686: 132768, 16687: 134586, 16688: 132666, 16689: 135054}
DURABILITY = {16682: 40, 16683: 30, 16684: 30, 16685: 30,
              16686: 50, 16687: 65, 16688: 80, 16689: 50}
COLUMNS = ["id", "name", "item_class", "quality", "quality_id",
           "sell_price_copper", "starts_quest", "wowhead", "source_db",
           "source_table", "source_id", "built_at", "max_durability"]
CLAIM_FIELDS = ("sell_price_copper", "item_class", "quality",
                "starts_quest", "max_durability")
FIXTURE_EPOCH = 1795000000
PLANT_ENV = "NOTTHOTT_ITEM_NAME_OVERLAY_PLANT"
AGE_PLANT_ENV = "NOTTHOTT_ITEM_NAME_OVERLAY_AGE_PLANT"
# The ONE historical tree the sell prices are pinned to (declared by the
# overlay's source.json and its dataset's sell_price_source sentence). These
# expectations are hand-pinned here, never read back from the model the gate
# verifies: a gate that trusts the code it gates is not a gate.
SELL_PRICE_BUILD = "1.60.1.71346"
SELL_PRICE_BUILT_AT = "2026-12-14T15:30:03Z"
SELL_PRICE_AGE = (f"pinned to KB {SELL_PRICE_BUILD} · built "
                 f"{SELL_PRICE_BUILT_AT[:10]}")
# A one-pixel PNG: the icon bytes the render ships, and nothing more.
PNG = base64.b64decode(
    "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8DwHwAF"
    "AAH/q842iQAAAABJRU5ErkJggg==")


def fail(rule, detail):
    gates_common.fail("ITEM_NAME_OVERLAY_GATE", rule, detail)


def run(cmd, cwd=REPO, env=None):
    proc = subprocess.run(cmd, cwd=cwd, capture_output=True, text=True,
                          env={**os.environ, **(env or {})})
    if proc.returncode != 0:
        fail("build", f"{' '.join(str(c) for c in cmd)} failed: "
             f"{proc.stdout.strip()} {proc.stderr.strip()}")
    return proc.stdout.strip()


def fixture_home(root):
    home = root / "home"
    run(["python3", "testing/fixtures/item-slice/make_kb.py",
         "--out", str(home)])
    # The committed fixture extract names only item 872. The REAL pinned
    # extract already names all eight Magister's ids (16682 = 40), so mirror
    # those rows into this fixture home BEFORE either tree is built: both
    # renders then carry the same durability sha, the eight new pages get the
    # real values, and the existing pages stay byte-comparable. The fixture
    # KB itself and site/golden are untouched — this is scratch input state.
    extract = (home / "wow-sync/databases/polestar/data/sources"
               / "cmangos-item-durability-1.12.1"
               / "item_template_durability.csv")
    manifest = extract.parent / "source.json"
    with extract.open("a", encoding="utf-8", newline="") as handle:
        for ident, durability in sorted(DURABILITY.items()):
            handle.write(f"{ident},{durability}\n")
    declared = gates_common.sha256_file(extract)
    document = json.loads(manifest.read_text(encoding="utf-8"))
    document["sha256"] = declared
    manifest.write_text(json.dumps(document, indent=2) + "\n",
                        encoding="utf-8")
    os.utime(extract, (FIXTURE_EPOCH, FIXTURE_EPOCH))
    os.utime(manifest, (FIXTURE_EPOCH, FIXTURE_EPOCH))
    return home


def rebuild(home):
    return run(["python3", "testing/read_model_fixture.py",
                "--out", str(home)])


def model_path(home):
    return (home / "wow-sync/databases/recipes/wow-forever-db"
            / "wow_read.db")


def icons(root):
    """A client icon index naming exactly the eight backfilled ids."""
    directory = root / "icons"
    directory.mkdir(parents=True, exist_ok=True)
    lines = ["build\t1.60.1.71427"]
    for ident, fdid in sorted(ICONS.items()):
        lines.append(f"item\t{ident}\t{fdid}")
        (directory / f"{fdid}.png").write_bytes(PNG)
    (directory / "index.tsv").write_text("\n".join(lines) + "\n",
                                         encoding="utf-8")
    return directory


def render(root, model, icon_dir):
    dist = root / ("dist-" + model.stem)
    run(["cargo", "run", "--quiet", "--locked", "--",
         "--read-model", str(model), "--out", str(dist),
         "--professions-map",
         str(REPO / "testing/fixtures/professions/SkillLine-fixture.csv"),
         "--icons", str(icon_dir)], cwd=REPO / "site/render")
    return dist


def install_overlay(home, plant=False):
    """Copy the COMMITTED dataset into the fixture home, pinning its age.

    `NOTTHOTT_HOME` is the fixture home for this build, so the producer
    resolves the overlay there; its mtime must not outrun the fixture's own
    pinned epoch or the items group's built_at stamp moves and the two trees
    stop being comparable.
    """
    target = home / "data" / "importer" / "item-name-overlay"
    target.mkdir(parents=True, exist_ok=True)
    shutil.copy2(OVERLAY_FILE, target / OVERLAY_FILE.name)
    shutil.copy2(OVERLAY_MANIFEST, target / OVERLAY_MANIFEST.name)
    if plant:
        document = json.loads(
            (target / OVERLAY_FILE.name).read_text(encoding="utf-8"))
        document["items"] = [row for row in document["items"]
                             if row["id"] != 16682]
        (target / OVERLAY_FILE.name).write_text(
            json.dumps(document, sort_keys=True, indent=2) + "\n",
            encoding="utf-8")
        declared = gates_common.sha256_file(target / OVERLAY_FILE.name)
        manifest = json.loads(
            (target / OVERLAY_MANIFEST.name).read_text(encoding="utf-8"))
        manifest["sha256"] = declared
        manifest["rows"] = len(document["items"])
        (target / OVERLAY_MANIFEST.name).write_text(
            json.dumps(manifest, sort_keys=True, indent=2) + "\n",
            encoding="utf-8")
    for path in (target / OVERLAY_FILE.name, target / OVERLAY_MANIFEST.name):
        os.utime(path, (FIXTURE_EPOCH, FIXTURE_EPOCH))


def rows_of(model):
    conn = sqlite3.connect(f"file:{model}?mode=ro", uri=True)
    try:
        columns = [row[1] for row in
                   conn.execute("pragma table_info(r_items)")]
        rows = [dict(zip(columns, row)) for row in
                conn.execute("select * from r_items")]
        meta = dict(conn.execute(
            "select key, value from read_model_meta"))
    finally:
        conn.close()
    return columns, rows, meta


def check_model(model, present):
    columns, rows, meta = rows_of(model)
    if columns != COLUMNS:
        fail("model-shape", f"r_items columns {columns!r} != {COLUMNS!r}")
    by_id = {row["id"]: row for row in rows}
    backfilled = [ident for ident in NAMES if ident in by_id]
    if present:
        if backfilled != sorted(NAMES):
            fail("overlay-row", f"the model carries {backfilled}, not "
                 f"all {sorted(NAMES)}")
        for ident, row in sorted(by_id.items()):
            if ident not in NAMES:
                continue
            want = dict(BOOT, id=ident, name=NAMES[ident],
                        sell_price_copper=PRICES[ident],
                        source_id=ident,
                        max_durability=DURABILITY[ident])
            for field, value in want.items():
                if row[field] != value:
                    fail("overlay-row", f"item {ident}: {field} is "
                         f"{row[field]!r}, expected {value!r}")
            if not row["built_at"]:
                fail("overlay-row", f"item {ident}: no built_at stamp")
        declared = gates_common.sha256_file(OVERLAY_FILE)
        for key, want in (("item_name_overlay_sha256", declared),
                          ("item_name_overlay_rows", "8"),
                          ("item_name_overlay_version", "1"),
                          ("item_name_overlay_dataset", DATASET),
                          ("item_name_overlay_sell_price_build",
                           SELL_PRICE_BUILD),
                          ("item_name_overlay_sell_price_built_at",
                           SELL_PRICE_BUILT_AT)):
            if meta.get(key) != want:
                fail("overlay-pin", f"read_model_meta[{key}] is "
                     f"{meta.get(key)!r}, expected {want!r}")
        if meta.get("item_name_overlay_absent"):
            fail("overlay-pin", "a present overlay is recorded as absent")
    elif backfilled:
        fail("overlay-absence", f"the baseline model already carries "
             f"{backfilled}")


def check_page(raw):
    """The 19019 shape, for the brief's named example 16682."""
    expectations = (
        ('<div class="item-card q-rare">', "quality-coloured"),
        ('<h1 data-entity-id="16682">Magister&#39;s Boots</h1>', "heading"),
        ('/icon/132536.png', "icon"),
        ('data-icon="132536" data-tier="client" '
         'data-build="1.60.1.71427"', "icon-pin"),
        ("<p>Item 16682. ", "provenance"),
        ('data-source="magisters-regalia-overlay/items/16682"',
         "overlay-source"),
        ('source: magisters-regalia-overlay/items/16682', "visible-source"),
        ('data-field="max_durability" data-value="40"', "durability"),
    )
    for needle, rule in expectations:
        if needle not in raw:
            fail("overlay-page", f"item 16682: missing {rule}: {needle!r}")
    if "wowhead.com" in raw:
        fail("no-wowhead-citations", "item 16682 carries a Wowhead citation")
    for field in CLAIM_FIELDS:
        cell = f'<tr id="claim-{field}"'
        if cell not in raw:
            fail("claim-rows", f"item 16682: no claim row for {field}")
    if raw.count('<p class="receipt"') < 4 \
            or '<small class="src">' not in raw:
        fail("claim-rows", "item 16682: claim rows lack receipts and sources")


def claim_cell(raw, field):
    """The `<td ...>` opening tag and inner HTML of one claim row."""
    match = re.search(
        rf'(<td\b[^>]*data-field="{re.escape(field)}"[^>]*>)(.*?)</td>',
        raw, re.DOTALL)
    return (match.group(1), match.group(2)) if match else ("", "")


def check_receipt_ages(overlay):
    """Field-level receipt-age rule (the check that would have caught D1).

    Each of the eight sell prices is pinned to the pre-#623 tree, not to
    this build. Its receipt must name that tree's KB build and date in the
    age slot, carry that tree's stamp in `data-built-at`, and never claim
    "same build". The hatch is field-scoped: the max_durability receipt
    keeps its own stale-extract standing, and no other claim row gains the
    pinned wording.
    """
    for ident in sorted(NAMES):
        raw = (overlay / "item" / str(ident)
               / "index.html").read_text(encoding="utf-8")
        opening, inner = claim_cell(raw, "sell_price_copper")
        if not opening:
            fail("receipt-age", f"item {ident}: no sell_price_copper cell")
        if f'data-built-at="{SELL_PRICE_BUILT_AT}"' not in opening:
            fail("receipt-age", f"item {ident}: the sell price does not "
                 f"carry the pinned tree's stamp {SELL_PRICE_BUILT_AT!r}")
        receipt = re.search(r'<p class="receipt"([^>]*)>', inner)
        if not receipt:
            fail("receipt-age", f"item {ident}: no sell-price receipt")
        attrs = receipt.group(1)
        age = re.search(r'data-age="([^"]*)"', attrs)
        built = re.search(r'data-built-at="([^"]*)"', attrs)
        if not age or age.group(1) != SELL_PRICE_AGE:
            fail("receipt-age", f"item {ident}: the sell-price receipt age "
                 f"is {age.group(1) if age else None!r}, expected "
                 f"{SELL_PRICE_AGE!r}")
        if not built or built.group(1) != SELL_PRICE_BUILT_AT:
            fail("receipt-age", f"item {ident}: the receipt's own "
                 f"data-built-at lies about the pinned tree")
        span = re.search(r'<span class="receipt-age">(.*?)</span>', inner,
                         re.DOTALL)
        if not span or span.group(1) != SELL_PRICE_AGE:
            fail("receipt-age", f"item {ident}: the visible receipt age "
                 f"does not name the pinned historical source and date")
        if "same build" in inner:
            fail("receipt-age", f"item {ident}: a value from the pinned "
                 f"historical tree still says 'same build'")
        if raw.count(SELL_PRICE_AGE) != 2:
            fail("receipt-age", f"item {ident}: the pinned standing leaked "
                 f"onto another claim row or disappeared from the receipt")
        durability = claim_cell(raw, "max_durability")[1]
        if ('data-verb="The-extract-is-stale"' not in durability
                or 'data-age="replacement pending"' not in durability):
            fail("receipt-age", f"item {ident}: the max_durability receipt "
                 f"lost its stale-extract standing")


def plant_receipt_age(dist):
    """Re-plant D1: sell-price receipts lie about their age again."""
    for ident in sorted(NAMES):
        path = dist / "item" / str(ident) / "index.html"
        raw = path.read_text(encoding="utf-8")
        planted = raw.replace(f'data-age="{SELL_PRICE_AGE}"',
                              'data-age="same build"')
        planted = planted.replace(
            f'<span class="receipt-age">{SELL_PRICE_AGE}</span>',
            '<span class="receipt-age">same build</span>')
        assert planted != raw, \
            f"item {ident}: the receipt-age plant did not bite"
        path.write_text(planted, encoding="utf-8")


def check_indices(baseline, overlay):
    for name in ("item-names.json", "search.json"):
        old = (baseline / name).read_text(encoding="utf-8")
        new = (overlay / name).read_text(encoding="utf-8")
        old_doc, new_doc = json.loads(old), json.loads(new)
        if name == "item-names.json":
            for ident, want in NAMES.items():
                entry = new_doc.get(str(ident))
                if entry != {"name": want, "quality": 3,
                             "class": "q-rare", "tier": "Rare"}:
                    fail("index", f"item-names.json[{ident}] is "
                         f"{entry!r}, not the q-rare Magister's row")
                if str(ident) in old_doc:
                    fail("index", f"baseline item-names.json already "
                         f"carries {ident}")
            # Every pre-existing entry is untouched.
            for key, value in old_doc.items():
                if new_doc.get(key) != value:
                    fail("index", f"item-names.json[{key}] regressed")
        else:
            old_items = [e for e in old_doc
                         if e.get("kind") == "item"]
            new_items = [e for e in new_doc
                         if e.get("kind") == "item"]
            for ident, want in NAMES.items():
                row = {"kind": "item", "id": ident, "name": want,
                       "url": f"/item/{ident}/", "quality": 3}
                if row not in new_items:
                    fail("index", f"search.json has no item row {row!r}")
            if [e for e in new_items if e not in old_items] != [
                    {"kind": "item", "id": i, "name": NAMES[i],
                     "url": f"/item/{i}/", "quality": 3}
                    for i in sorted(NAMES)]:
                fail("index", "search.json gained rows beyond the 8 items")
            if [e for e in new_doc if e.get("kind") != "item"] != [
                    e for e in old_doc if e.get("kind") != "item"]:
                fail("index", "search.json non-item rows regressed")


def check_trees(baseline, overlay):
    old_pages = sorted((baseline / "item").iterdir())
    new_pages = sorted((overlay / "item").iterdir())
    extra = sorted(int(p.name) for p in new_pages
                   if not (baseline / "item" / p.name).is_dir())
    if extra != sorted(NAMES):
        fail("page-count", f"the overlay tree adds pages {extra}, not "
             f"exactly {sorted(NAMES)}")
    for directory in old_pages:
        before = (directory / "index.html").read_bytes()
        after = (overlay / "item" / directory.name
                 / "index.html").read_bytes()
        if before != after:
            fail("no-regressions", f"item {directory.name} changed")
    for ident in NAMES:
        path = overlay / "item" / str(ident) / "index.html"
        if not path.is_file():
            fail("overlay-page", f"item {ident}: no page rendered")
    check_page((overlay / "item/16682/index.html").read_text(
        encoding="utf-8"))
    check_indices(baseline, overlay)


def run_gate(root, plant=False):
    home = fixture_home(root)
    icon_dir = icons(root)
    rebuild(home)
    model0 = model_path(home)
    baseline_model = root / "baseline.db"
    shutil.copy2(model0, baseline_model)
    baseline = render(root, baseline_model, icon_dir)
    install_overlay(home, plant=plant)
    rebuild(home)
    model1 = model_path(home)
    overlay_model = root / "overlay.db"
    shutil.copy2(model1, overlay_model)
    overlay = render(root, overlay_model, icon_dir)
    if AGE_PLANT_ENV in os.environ:
        plant_receipt_age(overlay)
    check_model(baseline_model, present=False)
    check_model(overlay_model, present=True)
    check_trees(baseline, overlay)
    check_receipt_ages(overlay)
    # The supplied-mode gate is the one that gates the real corpus: rules over
    # the tree it was rendered from, expectations read from that model.
    run(["python3", "testing/item_page_gate.py", "--model",
         str(overlay_model), "--dist", str(overlay)])
    print("ITEM_NAME_OVERLAY_GATE OK: 8 backfilled r_items rows, 8 new "
          "pages with the 19019 shape, both indices, truthful sell-price "
          "receipt ages, no changed existing page, supplied item_page_gate "
          "green")


def self_test():
    """The plant removes 16682 from the overlay; the gate must die by name."""
    with tempfile.TemporaryDirectory(
            prefix="notthott-named-item-overlay-self-test-") as tmp:
        root = Path(tmp)
        env = {**os.environ, PLANT_ENV: "1"}
        proc = subprocess.run(
            [sys.executable, "testing/item_name_overlay_gate.py",
             "--from-self-test"], cwd=REPO, capture_output=True,
            text=True, env=env)
        if proc.returncode == 0 or "ITEM_NAME_OVERLAY_GATE FAIL " \
                not in proc.stdout + proc.stderr:
            print("ITEM_NAME_OVERLAY_GATE SELF-TEST FAIL: the planted "
                  "missing-16682 overlay passed the gate")
            print(proc.stdout + proc.stderr)
            return 1
        print("planted missing-16682-overlay-row: refused by name")
    # The receipt-age plant: D1 itself, on all eight pages. The gate must
    # die by the FIELD rule's name, not just any refusal.
    with tempfile.TemporaryDirectory(
            prefix="notthott-named-item-overlay-age-self-test-") as tmp:
        env = {**os.environ, AGE_PLANT_ENV: "1"}
        proc = subprocess.run(
            [sys.executable, "testing/item_name_overlay_gate.py",
             "--from-self-test"], cwd=REPO, capture_output=True,
            text=True, env=env)
        output = proc.stdout + proc.stderr
        if proc.returncode == 0 \
                or "ITEM_NAME_OVERLAY_GATE FAIL receipt-age" not in output:
            print("ITEM_NAME_OVERLAY_GATE SELF-TEST FAIL: the planted "
                  "same-build sell-price receipts passed the gate")
            print(output)
            return 1
        print("planted same-build-sell-price-receipt: refused by name")
    print("ITEM_NAME_OVERLAY_GATE OK self-test green")
    return 0


def main():
    if "--from-self-test" in sys.argv:
        with tempfile.TemporaryDirectory(
                prefix="notthott-named-item-overlay-") as tmp:
            run_gate(Path(tmp), plant=PLANT_ENV in os.environ)
        return 0
    if "--self-test" in sys.argv:
        return self_test()
    with tempfile.TemporaryDirectory(
            prefix="notthott-named-item-overlay-") as tmp:
        run_gate(Path(tmp))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
