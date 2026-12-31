#!/usr/bin/env python3
"""Density budget gate — Method M word counts per docs/evidence/PAGE-DENSITY-BRIEF.md §1/§4.

Method M (brief §1.1), in order:
  1. Remove <script>, <style>, <noscript> and <template> contents.
  2. Remove the content of every closed <details>, keeping its <summary>
     (an open <details> counts as visible).
  3. Remove <svg> content into a separate counter (map_label_words).
  4. Strip remaining tags, decode entities, count whitespace-separated tokens.

Reported per route: reading, map_label_words, hidden_in_closed_details and
dom (= their sum).  ``dom`` is the owner's baseline total; ``reading`` is
what a person reads with every disclosure collapsed.

Nested-disclosure lock-in (measured, not assumed): the §1.2 baselines were
produced with a closed region that ends at the *first* ``</details>`` and
keeps only the first ``<summary>`` in that region.  ``/quests/5`` carries a
``<details>`` nested inside its closed "Where this came from" disclosure;
under proper browser nesting its trailing rows would be hidden (357 reading
/ 576 hidden), while the brief's baselined definition — reproduced here
exactly (471 / 462, verified against :8123 on 2026-12-23) — counts text
after the nested close as reading.  S0 locks the baselined definition so
S1–S4 compare like-for-like against the §4 gates; the nested case is a
documented Method M limit (cf. the brief's CSS-hidden limit): where Method
M and the browser disagree, that disagreement is a finding, not something
this script silently resolves.

Usage:
  python3 scripts/density_budget.py \
      [--base http://127.0.0.1:8123] [--budget toolkit/density-budget.json]
      [--json] [--route ROUTE ...]

Exit codes: 0 = every measured route within gate, 1 = breach (route,
measured, gate and delta printed), 2 = fetch/parse/budget error.
Stdlib only.
"""

from __future__ import annotations

import argparse
import json
import sys
import urllib.error
import urllib.request
from html.parser import HTMLParser
from pathlib import Path

VOID_ELEMENTS = {
    "area", "base", "br", "col", "embed", "hr", "img", "input", "link",
    "meta", "param", "source", "track", "wbr",
}
SKIP_ELEMENTS = {"script", "style", "noscript", "template"}


class _MethodMParser(HTMLParser):
    """Collect text parts by Method M category (see module docstring)."""

    def __init__(self) -> None:
        super().__init__(convert_charrefs=True)
        self.reading_parts: list[str] = []
        self.map_parts: list[str] = []
        self.hidden_parts: list[str] = []
        self.dom_parts: list[str] = []          # all non-skip text (receipts)
        self.dom_text_nodes: list[str] = []     # per-chunk, for receipt_diff
        self.closed_details = 0                 # closed regions (see above)
        self._skip_depth = 0
        self._svg_depth = 0
        self._in_closed = False
        self._kept_summary = False
        self._summary_seen = False

    # -- tag handling -----------------------------------------------------
    def handle_starttag(self, tag, attrs):
        attr = dict(attrs)
        if tag in SKIP_ELEMENTS:
            self._skip_depth += 1
            return
        if self._skip_depth:
            return
        if tag == "svg":
            self._svg_depth += 1
        elif tag == "details":
            if "open" not in attr and not self._in_closed:
                self._in_closed = True
                self._kept_summary = False
                self._summary_seen = False
                self.closed_details += 1
        elif tag == "summary" and self._in_closed and not self._summary_seen:
            self._kept_summary = True
            self._summary_seen = True

    def handle_startendtag(self, tag, attrs):
        # Self-closing tags carry no text; nothing to open or close.
        pass

    def handle_endtag(self, tag):
        if tag in SKIP_ELEMENTS:
            if self._skip_depth:
                self._skip_depth -= 1
            return
        if self._skip_depth:
            return
        if tag == "svg":
            if self._svg_depth:
                self._svg_depth -= 1
        elif tag == "summary":
            self._kept_summary = False
        elif tag == "details":
            # Baselined definition: the first </details> ends the region.
            self._in_closed = False
            self._kept_summary = False

    # -- text handling ----------------------------------------------------
    def handle_data(self, data):
        if self._skip_depth:
            return
        self.dom_parts.append(data)
        if data.strip():
            self.dom_text_nodes.append(data)
        if self._in_closed and not self._kept_summary:
            self.hidden_parts.append(data)
        elif self._svg_depth:
            self.map_parts.append(data)
        else:
            self.reading_parts.append(data)


def _count(parts: list[str]) -> int:
    return len(" ".join(parts).split())


def parse_html(html_text: str) -> _MethodMParser:
    parser = _MethodMParser()
    parser.feed(html_text)
    parser.close()
    return parser


def measure_html(html_text: str) -> dict:
    """Method M counters for one HTML document."""
    parsed = parse_html(html_text)
    reading = _count(parsed.reading_parts)
    map_words = _count(parsed.map_parts)
    hidden = _count(parsed.hidden_parts)
    return {
        "reading": reading,
        "map_label_words": map_words,
        "hidden_in_closed_details": hidden,
        "dom": reading + map_words + hidden,
        "closed_details": parsed.closed_details,
    }


def full_dom_text(html_text: str) -> str:
    """Normalized full-DOM text: whitespace collapsed, entities decoded,
    script/style/noscript/template removed, closed disclosures and SVG
    labels INCLUDED (PAGE-DENSITY-BRIEF §4.2 receipt check)."""
    parsed = parse_html(html_text)
    return " ".join(" ".join(parsed.dom_parts).split())


def dom_text_nodes(html_text: str) -> list[str]:
    """Per-chunk normalized DOM text nodes (receipt strings)."""
    parsed = parse_html(html_text)
    return [" ".join(node.split()) for node in parsed.dom_text_nodes
            if " ".join(node.split())]


# -- budget handling ------------------------------------------------------

def load_budget(path) -> list[dict]:
    data = json.loads(Path(path).read_text(encoding="utf-8"))
    routes = data.get("routes")
    if not isinstance(routes, list) or not routes:
        raise ValueError(f"budget {path} has no 'routes' list")
    for entry in routes:
        if "route" not in entry:
            raise ValueError(f"budget {path}: route entry without 'route'")
    return routes


def check_counts(entry: dict, counts: dict) -> list[dict]:
    """Return breach dicts for one route (empty list = within gate)."""
    breaches = []
    for field, gate_key in (
        ("reading", "max_reading"),
        ("map_label_words", "max_map_label_words"),
        ("dom", "max_dom"),
    ):
        gate = entry.get(gate_key)
        if gate is None:
            continue
        measured = counts[field]
        if measured > gate:
            breaches.append({
                "route": entry["route"],
                "field": field,
                "measured": measured,
                "gate": gate,
                "delta": measured - gate,
            })
    return breaches


def fetch_html(base: str, route: str, timeout: float = 30.0) -> str:
    url = base.rstrip("/") + "/" + route.lstrip("/")
    request = urllib.request.Request(url, headers={"User-Agent": "density_budget/1"})
    with urllib.request.urlopen(request, timeout=timeout) as response:
        if response.status != 200:
            raise urllib.error.HTTPError(
                url, response.status, "non-200 response", response.headers, None)
        charset = response.headers.get_content_charset() or "utf-8"
        return response.read().decode(charset, "replace")


def evaluate(base: str, entries: list[dict], fetch=fetch_html) -> dict:
    """Measure every entry against ``base``; return rows/breaches/exit data."""
    rows, breaches = [], []
    for entry in entries:
        html_text = fetch(base, entry["route"])
        counts = measure_html(html_text)
        route_breaches = check_counts(entry, counts)
        breaches.extend(route_breaches)
        rows.append({
            "route": entry["route"],
            "label": entry.get("label"),
            "gate_type": entry.get("gate_type"),
            **counts,
            "max_reading": entry.get("max_reading"),
            "max_map_label_words": entry.get("max_map_label_words"),
            "max_dom": entry.get("max_dom"),
            "now": entry.get("now"),
            "status": "BREACH" if route_breaches else "ok",
            "breaches": route_breaches,
        })
    return {"rows": rows, "breaches": breaches, "ok": not breaches}


def _fmt_gate(value) -> str:
    return "-" if value is None else str(value)


def print_table(result: dict) -> None:
    print(f"{'route':<58} {'reading':>8} {'labels':>7} {'hidden':>7} "
          f"{'dom':>8} {'max_read':>9}  status")
    for row in result["rows"]:
        print(f"{row['route']:<58} {row['reading']:>8} "
              f"{row['map_label_words']:>7} {row['hidden_in_closed_details']:>7} "
              f"{row['dom']:>8} {_fmt_gate(row['max_reading']):>9}  {row['status']}")
    for breach in result["breaches"]:
        print(f"BREACH {breach['route']} {breach['field']}: "
              f"measured {breach['measured']} > gate {breach['gate']} "
              f"(delta +{breach['delta']})")


def main(argv=None) -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--base", default="http://127.0.0.1:8123")
    ap.add_argument("--budget",
                    default=str(Path(__file__).resolve().parent.parent / "head" / "internal" / "askengine" / "testdata" / "density-budget.json"))
    ap.add_argument("--json", action="store_true", help="emit JSON for QA")
    ap.add_argument("--route", action="append", dest="routes",
                    help="only measure this route (repeatable)")
    args = ap.parse_args(argv)

    try:
        entries = load_budget(args.budget)
        if args.routes:
            wanted = set(args.routes)
            entries = [e for e in entries if e["route"] in wanted]
            if not entries:
                raise ValueError(f"no budget route matches {sorted(wanted)}")
        result = evaluate(args.base, entries)
    except Exception as exc:  # fetch/parse/budget error -> exit 2 (§4.2)
        print(f"ERROR: {exc}", file=sys.stderr)
        return 2

    if args.json:
        print(json.dumps(result, indent=2, sort_keys=True))
    else:
        print_table(result)
    return 0 if result["ok"] else 1


if __name__ == "__main__":
    sys.exit(main())
