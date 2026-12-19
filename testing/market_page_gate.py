#!/usr/bin/env python3
"""The market-page gate: every rendered market page matches its snapshot.

The market pages are generated from a pinned Battle.net Game Data API
snapshot (`data/market/<key>/`). The gate reads that snapshot and the
rendered tree and refuses by name when either drifts:

  page-set          every item in the snapshot has a page; no page for an
                    item outside the snapshot; the index has one row per
                    distinct item and one row per auction row
  page-stamp        every market page carries the pinned key, sha256 and both
                    captured stamps, and data-tier="api" (never kb/server)
  index-values      the index's lowest ask and listing count equal the
                    snapshot's first row and its listing count
  item-values       the item page's lowest ask and count equal the snapshot
                    and its listing count
  listing-order     the page's listing rows are ascending (unit price, id)
  listing-values    every quantity, unit price and expiry on the page equals
                    the snapshot row for that auction id; the total is the
                    arithmetic of the two, never another source's number
  absence           an item the KB does not name is named absent on the index
                    row and on the item page, not rendered as a blank name
  anti-live         the page says it is a pinned snapshot, not a live feed

Usage:
  market_page_gate.py                     # build the fixture, render, check
  market_page_gate.py --dist TREE --market DIR [--model DB]
  market_page_gate.py --self-test          # each plant dies by name

Exit 0 green; 1 names the first failing rule. The gate reads no network and
no Wowhead: the snapshot is the only price source.
"""

import argparse
import json
import re
import shutil
import sqlite3
import sys
import tempfile
from pathlib import Path

from gates_common import REPO_ROOT as REPO

MARKET_PAGE_GATE = "MARKET_PAGE_GATE"
FIXTURE_MARKET = REPO / "testing" / "fixtures" / "market-page"
FIXTURE_MODEL_BUILD = "1.60.1.71139"


def fail(rule: str, detail: str) -> None:
    print(f"{MARKET_PAGE_GATE} FAIL {rule}: {detail}", file=sys.stderr)
    raise SystemExit(1)


def money(copper: int) -> str:
    return f"{copper:,}"


def load_book(market_dir: Path) -> tuple[dict, dict]:
    meta = json.loads((market_dir / "meta.json").read_text())
    book = json.loads((market_dir / "commodities.json").read_text())
    if meta.get("schema") != "market-capture/1":
        fail("page-set", f"{market_dir}: meta.json schema is not market-capture/1")
    auctions = book.get("auctions")
    if not isinstance(auctions, list):
        fail("page-set", f"{market_dir}: commodities.json has no auctions array")
    if meta.get("entry_count") != len(auctions):
        fail("page-set",
             f"{market_dir}: entry_count {meta.get('entry_count')} != "
             f"{len(auctions)} auction rows")
    distinct = len({a["item"]["id"] for a in auctions})
    if meta.get("distinct_item_ids") != distinct:
        fail("page-set",
             f"{market_dir}: distinct_item_ids {meta.get('distinct_item_ids')} "
             f"!= {distinct}")
    by_item: dict[int, list[dict]] = {}
    for row in auctions:
        by_item.setdefault(int(row["item"]["id"]), []).append(row)
    for listings in by_item.values():
        listings.sort(key=lambda r: (int(r["unit_price"]), int(r["id"])))
    return meta, by_item


def check_tree(dist: Path, market_dir: Path, model: Path | None = None
               ) -> list[tuple[str, str]]:
    """Return every (rule, detail) violation; empty means green.

    Collects rather than exits so the self-test can plant one defect at a
    time and name the rule it expects, while the plain gate reports the
    first refusal by name.
    """
    meta, by_item = load_book(market_dir)
    key = meta["market_key"]
    sha = meta["snapshot_sha256"]
    export = meta["export_last_modified"]
    fetched = meta["fetched_at"]
    failures: list[tuple[str, str]] = []

    index = dist / "market" / "index.html"
    if not index.is_file():
        return [("page-set", "/market/index.html is missing")]
    raw = index.read_text()
    if 'data-source="battle-net-api/' + key + '"' not in raw:
        failures.append(("page-stamp",
                         f"/market/: source is not battle-net-api/{key}"))
    for attr, value in (("data-sha256", sha),
                       ("data-export-last-modified", export),
                       ("data-built-at", fetched)):
        if f'{attr}="{value}"' not in raw:
            failures.append(("page-stamp",
                             f"/market/: missing {attr}={value}"))
    if 'data-tier="api"' not in raw:
        failures.append(("api-tier", "/market/: no api-tier stamp"))
    if "pinned snapshot" not in raw.lower() or "not a live feed" not in raw.lower():
        failures.append(("anti-live",
                         "/market/: the page does not say it is a pinned snapshot, not a live feed"))

    rows = re.findall(r'<tr data-search="[^"]*">(.*?)</tr>', raw, re.S)
    expected_ids = set(by_item)
    seen_ids: set[int] = set()
    for row in rows:
        ids = re.findall(r'/market/item/(\d+)/', row)
        if not ids:
            failures.append(("page-set", "/market/: a row has no item page link"))
            continue
        item_id = int(ids[0])
        seen_ids.add(item_id)
        want_price = by_item[item_id][0]["unit_price"]
        want_count = len(by_item[item_id])
        price = re.search(
            r'data-field="market_unit_price"[^>]*data-value="(\d+)"', row)
        count = re.search(r'<td class="num">(\d+)</td>', row)
        if price is None or int(price.group(1)) != want_price:
            failures.append(("index-values",
                             f"/market/ item {item_id}: price "
                             f"{price.group(1) if price else None} != {want_price}"))
        if count is None or int(count.group(1)) != want_count:
            failures.append(("index-values",
                             f"/market/ item {item_id}: count "
                             f"{count.group(1) if count else None} != {want_count}"))
    if seen_ids != expected_ids:
        missing = sorted(expected_ids - seen_ids)
        extra = sorted(seen_ids - expected_ids)
        failures.append(("page-set",
                         f"/market/: rows {len(rows)} != distinct items "
                         f"{len(expected_ids)}; missing {missing[:5]} extra {extra[:5]}"))

    item_dir = dist / "market" / "item"
    if not item_dir.is_dir():
        failures.append(("page-set", "/market/item/ is missing"))
    else:
        rendered_ids = {int(p.name) for p in item_dir.iterdir() if p.is_dir()}
        if rendered_ids != expected_ids:
            failures.append(("page-set",
                             f"/market/item/: pages {len(rendered_ids)} != "
                             f"distinct items {len(expected_ids)}; "
                             f"missing {sorted(expected_ids - rendered_ids)[:5]} "
                             f"extra {sorted(rendered_ids - expected_ids)[:5]}"))
        for item_id, listings in by_item.items():
            page = item_dir / str(item_id) / "index.html"
            if not page.is_file():
                failures.append(("page-set",
                                 f"/market/item/{item_id}/index.html is missing"))
                continue
            page_raw = page.read_text()
            if 'data-source="battle-net-api/' + key + '"' not in page_raw:
                failures.append(("page-stamp",
                                 f"/market/item/{item_id}/: wrong api source"))
            for attr, value in (("data-sha256", sha),
                               ("data-export-last-modified", export),
                               ("data-built-at", fetched)):
                if f'{attr}="{value}"' not in page_raw:
                    failures.append(("page-stamp",
                                     f"/market/item/{item_id}/: missing "
                                     f"{attr}={value}"))
            if 'data-tier="api"' not in page_raw:
                failures.append(("api-tier",
                                 f"/market/item/{item_id}/: no api-tier stamp"))
            if "pinned snapshot" not in page_raw.lower() or "not a live feed" not in page_raw.lower():
                failures.append(("anti-live",
                                 f"/market/item/{item_id}/: not a pinned snapshot"))

            price = re.search(
                r'data-field="market_unit_price"[^>]*data-value="(\d+)"',
                page_raw)
            if price is None or int(price.group(1)) != listings[0]["unit_price"]:
                failures.append(("item-values",
                                 f"/market/item/{item_id}/: lowest ask "
                                 f"{price.group(1) if price else None} != "
                                 f"{listings[0]['unit_price']}"))
            count = re.search(r"<dt>Listings</dt><dd>(\d+)</dd>", page_raw)
            if count is None or int(count.group(1)) != len(listings):
                failures.append(("item-values",
                                 f"/market/item/{item_id}/: listing count "
                                 f"{count.group(1) if count else None} != "
                                 f"{len(listings)}"))

            # Listing rows: <td>auction</td><td>qty</td><td>unit price</td>
            # <td>time left</td><td>total</td>, each data cell stamped.
            body_match = re.search(r"<tbody>(.*?)</tbody>", page_raw, re.S)
            if body_match is None:
                failures.append(("listing-order",
                                 f"/market/item/{item_id}/: no tbody"))
                continue
            body = body_match.group(1)
            page_rows = re.findall(r"<tr>(.*?)</tr>", body, re.S)
            if len(page_rows) != len(listings):
                failures.append(("listing-values",
                                 f"/market/item/{item_id}/: "
                                 f"{len(page_rows)} rows != "
                                 f"{len(listings)} listings"))
                continue
            for position, (row, listing) in enumerate(zip(page_rows, listings)):
                cells = re.findall(r"<td[^>]*>(.*?)</td>", row, re.S)
                if len(cells) != 5:
                    failures.append(("listing-values",
                                     f"/market/item/{item_id}/ row {position}: "
                                     f"{len(cells)} cells != 5"))
                    continue
                auction = re.search(r"data-value=\"(\d+)\"", cells[0]) or re.search(
                    r"(\d+)", cells[0])
                qty = re.search(r"data-value=\"(\d+)\"", cells[1])
                unit = re.search(r"data-value=\"(\d+)\"", cells[2])
                expiry = re.search(r"data-value=\"([^\"]*)\"", cells[3])
                if auction is None or int(auction.group(1)) != int(listing["id"]):
                    failures.append(("listing-order",
                                     f"/market/item/{item_id}/ row {position}: "
                                     f"auction {auction.group(1) if auction else None} "
                                     f"!= {listing['id']}"))
                if qty is None or int(qty.group(1)) != int(listing["quantity"]):
                    failures.append(("listing-values",
                                     f"/market/item/{item_id}/ row {position}: "
                                     f"quantity {qty.group(1) if qty else None} "
                                     f"!= {listing['quantity']}"))
                if unit is None or int(unit.group(1)) != int(listing["unit_price"]):
                    failures.append(("listing-values",
                                     f"/market/item/{item_id}/ row {position}: "
                                     f"unit price {unit.group(1) if unit else None} "
                                     f"!= {listing['unit_price']}"))
                if expiry is None or expiry.group(1) != listing["time_left"]:
                    failures.append(("listing-values",
                                     f"/market/item/{item_id}/ row {position}: "
                                     f"expiry {expiry.group(1) if expiry else None} "
                                     f"!= {listing['time_left']}"))
                total = re.search(r"([\d,]+)", cells[4])
                if total is None or total.group(1) != money(
                        int(listing["unit_price"]) * int(listing["quantity"])):
                    failures.append(("listing-values",
                                     f"/market/item/{item_id}/ row {position}: "
                                     f"total != "
                                     f"{money(int(listing['unit_price']) * int(listing['quantity']))})"))

            if model is not None:
                named = item_named(model, item_id)
                page_text = page_raw.lower()
                if named:
                    name = item_name(model, item_id)
                    if name and name.lower() not in page_text:
                        failures.append(("absence",
                                         f"/market/item/{item_id}/: KB name "
                                         f"{name!r} not on the page"))
                else:
                    if "the kb has no item row with this id" not in page_text:
                        failures.append(("absence",
                                         f"/market/item/{item_id}/: unnamed by the "
                                         f"KB and the page does not say so"))
    # An index row for an unnamed item must name the absence too.
    if model is not None:
        for item_id in sorted(set(by_item) - {
                int(i) for i in query_named_items(model)}):
            if item_id not in seen_ids:
                continue
            # The row text is checked by the item page; the index row needs
            # the same named absence, not a blank name.
            for row in rows:
                if f"/market/item/{item_id}/" not in row:
                    continue
                if "the kb has no item row with this id" not in row.lower():
                    failures.append(("absence",
                                     f"/market/ item {item_id}: unnamed by the "
                                     f"KB and the index row does not say so"))
                break
    return failures


def query_named_items(model: Path) -> list[int]:
    conn = sqlite3.connect(f"file:{model}?mode=ro", uri=True)
    try:
        return [int(row[0]) for row in conn.execute(
            "select id from r_items where name is not null")]
    finally:
        conn.close()


def item_named(model: Path, item_id: int) -> bool:
    conn = sqlite3.connect(f"file:{model}?mode=ro", uri=True)
    try:
        return conn.execute(
            "select count(*) from r_items where id=? and name is not null",
            (item_id,)).fetchone()[0] > 0
    finally:
        conn.close()


def item_name(model: Path, item_id: int) -> str | None:
    conn = sqlite3.connect(f"file:{model}?mode=ro", uri=True)
    try:
        row = conn.execute(
            "select name from r_items where id=? and name is not null",
            (item_id,)).fetchone()
        return row[0] if row else None
    finally:
        conn.close()


def render_fixture(root: Path) -> tuple[Path, Path, Path]:
    import item_page_gate  # noqa: E402  (test helper in the same directory)

    kb = item_page_gate.build_fixture(root)
    dist = root / "dist"
    item_page_gate.render(kb, dist, market=FIXTURE_MARKET)
    return kb, dist, FIXTURE_MARKET


def _first_failure(dist: Path, market_dir: Path,
                   model: Path | None = None) -> tuple[str, str] | None:
    failures = check_tree(dist, market_dir, model)
    return failures[0] if failures else None


def self_test() -> None:
    root = Path(tempfile.mkdtemp(prefix="market-page-gate-"))
    try:
        kb, dist, book = render_fixture(root)
        book_meta = json.loads((book / "meta.json").read_text())
        base = _first_failure(dist, book, kb)
        if base is not None:
            fail("self-test", f"the clean fixture fails before planting: {base}")
        print("clean fixture green:", base or "no failures")

        plants = {
            "api-sha": lambda tree: (tree / "market/index.html").write_text(
                (tree / "market/index.html").read_text().replace(
                    book_meta["snapshot_sha256"], "0" * 64)),
            "missing-page": lambda tree: shutil.rmtree(
                tree / "market/item/12345", ignore_errors=True),
            "price": lambda tree: (tree / "market/item/12345/index.html").write_text(
                (tree / "market/item/12345/index.html").read_text().replace(
                    'data-value="777"', 'data-value="778"', 1)),
            "count": lambda tree: (tree / "market/item/12345/index.html").write_text(
                (tree / "market/item/12345/index.html").read_text().replace(
                    "<dt>Listings</dt><dd>1</dd>", "<dt>Listings</dt><dd>2</dd>", 1)),
            "api-tier": lambda tree: (tree / "market/index.html").write_text(
                (tree / "market/index.html").read_text().replace(
                    'data-tier="api"', 'data-tier="kb"')),
            "stamp": lambda tree: (tree / "market/index.html").write_text(
                (tree / "market/index.html").read_text().replace(
                    'data-export-last-modified="' + book_meta["export_last_modified"] + '"',
                    "")),
        }
        expected = {
            "api-sha": "page-stamp",
            "missing-page": "page-set",
            "price": "item-values",
            "count": "item-values",
            "api-tier": "api-tier",
            "stamp": "page-stamp",
        }
        for name, plant in plants.items():
            plant_root = root / name
            shutil.copytree(dist, plant_root)
            plant(plant_root)
            got = _first_failure(plant_root, book, kb)
            if got is None:
                fail("self-test", f"{name}: the gate passed a planted defect")
            if got[0] != expected[name]:
                fail("self-test",
                     f"{name}: died as {got[0]} ({got[1]}), expected "
                     f"{expected[name]}")
            print(f"planted {name}: refused as {got[0]}")
    finally:
        shutil.rmtree(root, ignore_errors=True)
    print("MARKET_PAGE_GATE OK self-test: every plant died by name")


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--dist", type=Path,
                    help="check a supplied render instead of building the fixture")
    ap.add_argument("--market", type=Path, default=None,
                    help="snapshot directory (default: the market-page fixture)")
    ap.add_argument("--model", type=Path, default=None,
                    help="optional read model for the named-absence check")
    ap.add_argument("--self-test", action="store_true",
                    help="plants must die by name")
    args = ap.parse_args()

    if args.self_test:
        self_test()
        return 0

    failures: list[tuple[str, str]] | None = None
    if args.dist is None:
        root = Path(tempfile.mkdtemp(prefix="market-page-gate-"))
        try:
            kb, dist, book = render_fixture(root)
            model = kb
            failures = check_tree(dist, book, model)
            row_count = len(json.loads((book / "commodities.json").read_text())["auctions"])
        finally:
            shutil.rmtree(root, ignore_errors=True)
    else:
        if args.market is None:
            fail("supplied-tree", "--dist needs --market: a supplied tree is "
                 "checked against an explicit snapshot, never a default")
        dist = args.dist
        book = args.market
        model = args.model
        row_count = len(json.loads((book / "commodities.json").read_text())["auctions"])
        failures = check_tree(dist, book, model)
    if failures:
        rule, detail = failures[0]
        fail(rule, detail)
    print(f"MARKET_PAGE_GATE OK {dist}: book {book} "
          f"({row_count} auction rows); every index row, every item page "
          f"and every listing matches the pinned snapshot")
    return 0


if __name__ == "__main__":
    main()