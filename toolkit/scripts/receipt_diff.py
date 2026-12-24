#!/usr/bin/env python3
"""Receipt diff — "no receipt lost" gate (docs/evidence/PAGE-DENSITY-BRIEF.md §3 S0 / §4.2).

Snapshots the normalized full-DOM text per route (closed disclosures and
SVG labels included; script/style/noscript/template excluded) into a
private QA directory OUTSIDE the repo, then later asserts that every
baseline receipt string still appears on the live page.

Snapshot format (``<dir>/receipt-snapshot.json``)::

    {"version": 1, "base": "...", "method": "M-full-DOM",
     "routes": {route: {"text": <normalized full text>,
                         "sha256": <hex of text>,
                         "receipts": [<normalized text-node strings>],
                         "counts": <Method M counters>}}}

A *receipt string* is one normalized DOM text node.  Assert passes a
receipt when the normalized string is a substring of the post-change
page's normalized full-DOM text (whitespace collapsed, entities decoded,
no case folding — labels and values are case-sensitive, brief §3 S0).
Text-node granularity means inserting/removing markup around a value
does not false-alarm, while deleting the value itself fails.

Usage:
  python3 toolkit/scripts/receipt_diff.py --snapshot <dir> [--base URL]
                                          [--budget PATH] [--route ROUTE ...]
  python3 toolkit/scripts/receipt_diff.py --assert <dir>   [--base URL]

Exit codes: 0 = snapshot written / 0 missing, 1 = at least one receipt
missing (route and string printed), 2 = fetch/parse/snapshot error.
Stdlib only.  Shares Method M parsing with density_budget.py.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import sys
from pathlib import Path

_HERE = Path(__file__).resolve().parent
if str(_HERE) not in sys.path:
    sys.path.insert(0, str(_HERE))

import density_budget  # noqa: E402  (sibling script, stdlib only)

SNAPSHOT_NAME = "receipt-snapshot.json"


def _routes_from_budget(budget_path, only=None) -> list[str]:
    entries = density_budget.load_budget(budget_path)
    if only:
        wanted = set(only)
        entries = [e for e in entries if e["route"] in wanted]
        if not entries:
            raise ValueError(f"no budget route matches {sorted(wanted)}")
    return [e["route"] for e in entries]


def snapshot(base: str, routes: list[str], fetch=density_budget.fetch_html) -> dict:
    snap_routes = {}
    for route in routes:
        html_text = fetch(base, route)
        parsed = density_budget.parse_html(html_text)
        text = " ".join(" ".join(parsed.dom_parts).split())
        receipts = [" ".join(node.split()) for node in parsed.dom_text_nodes
                    if " ".join(node.split())]
        snap_routes[route] = {
            "text": text,
            "sha256": hashlib.sha256(text.encode("utf-8")).hexdigest(),
            "receipts": receipts,
            "counts": density_budget.measure_html(html_text),
        }
    return {"version": 1, "base": base, "method": "M-full-DOM",
            "routes": snap_routes}


def write_snapshot(directory, snap: dict) -> Path:
    directory = Path(directory)
    directory.mkdir(parents=True, exist_ok=True)
    path = directory / SNAPSHOT_NAME
    path.write_text(json.dumps(snap, indent=2, sort_keys=True) + "\n",
                    encoding="utf-8")
    return path


def load_snapshot(directory) -> dict:
    path = Path(directory) / SNAPSHOT_NAME
    snap = json.loads(path.read_text(encoding="utf-8"))
    if "routes" not in snap:
        raise ValueError(f"{path} is not a receipt snapshot (no 'routes')")
    return snap


def missing_receipts(snap: dict, texts_by_route: dict) -> list[dict]:
    """Receipts in the snapshot absent from the given per-route texts."""
    missing = []
    for route, entry in snap["routes"].items():
        current = texts_by_route.get(route)
        if current is None:
            missing.append({"route": route, "receipt": "<route not measured>"})
            continue
        for receipt in entry.get("receipts", []):
            if receipt not in current:
                missing.append({"route": route, "receipt": receipt})
    return missing


def assert_snapshot(snap: dict, base: str,
                    fetch=density_budget.fetch_html) -> list[dict]:
    texts = {}
    for route in snap["routes"]:
        texts[route] = density_budget.full_dom_text(fetch(base, route))
    return missing_receipts(snap, texts)


def main(argv=None) -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    mode = ap.add_mutually_exclusive_group(required=True)
    mode.add_argument("--snapshot", metavar="DIR",
                      help="write a snapshot of the current build into DIR")
    mode.add_argument("--assert", dest="assert_dir", metavar="DIR",
                      help="assert DIR's snapshot still holds against --base")
    ap.add_argument("--base", default="http://127.0.0.1:8123")
    ap.add_argument("--budget",
                    default=str(_HERE.parent / "density-budget.json"),
                    help="budget whose route list drives --snapshot")
    ap.add_argument("--route", action="append", dest="routes",
                    help="only snapshot this route (repeatable)")
    args = ap.parse_args(argv)

    try:
        if args.snapshot:
            routes = _routes_from_budget(args.budget, args.routes)
            snap = snapshot(args.base, routes)
            path = write_snapshot(args.snapshot, snap)
            total = sum(len(r["receipts"]) for r in snap["routes"].values())
            print(f"snapshot: {path} ({len(snap['routes'])} routes, "
                  f"{total} receipt strings)")
            return 0
        snap = load_snapshot(args.assert_dir)
        missing = assert_snapshot(snap, args.base)
    except Exception as exc:
        print(f"ERROR: {exc}", file=sys.stderr)
        return 2

    for item in missing:
        print(f"MISSING {item['route']} {item['receipt'][:120]!r}")
    if missing:
        print(f"receipt-diff: {len(missing)} missing receipt string(s)")
        return 1
    total = sum(len(r.get("receipts", [])) for r in snap["routes"].values())
    print(f"receipt-diff: 0 missing ({total} receipt strings checked)")
    return 0


if __name__ == "__main__":
    sys.exit(main())
