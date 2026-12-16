#!/usr/bin/env python3
"""base_css_probe — the base layer must not regress the authored theme.

Renders the same probe doc twice in headless Chromium — theme only vs the
vendored modern-normalize base linked before the theme — and asserts the
invariant that decides the pick: the base layer must not alter any property
the 2006 theme *authors* (the regression class that killed the hard-reset
runner-up: h1 weight, table-cell gutters, list markers, summary marker,
search-input text alignment). Form-control font inheritance and the code/pre
monospace stack are the base layer's job — those are normalizations, reported
as such, never a failure.

Fry's discovery brief (t_dce65143) measured "0 deltas" against the
*reference* theme-2006.css; this probe runs against the *shipped* design.css,
which leaves bare form controls and code/pre to UA defaults, so the base layer
legitimately normalizes them. A delta is a failure only when it flips an
authored style.

Usage: python3 testing/base_css_probe.py [--design-css PATH]
"""
import argparse
import base64
import sys
from pathlib import Path

from playwright.sync_api import sync_playwright

REPO = Path(__file__).resolve().parent.parent
DESIGN_CSS = REPO / "site" / "render" / "src" / "design.css"
BASE_CSS = REPO / "vendor" / "css" / "modern-normalize" / "modern-normalize.css"

# The probe doc — the element shapes fry probed: masthead, tables, lists,
# details, code, a search input, a submit button.
PROBE_DOC = """<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8">{css}</head><body>
<header class="masthead"><input id="q" type="text" value="thunder">
<button type="submit">Search</button></header>
<main><table class="results"><thead><tr><th data-x="1">Name</th><th>Kind</th></tr></thead>
<tbody><tr><td>Thunderfury</td><td>item</td></tr></tbody></table>
<table class="stats"><thead><tr><th>Stat</th><th>Value</th></tr></thead>
<tbody><tr><td>Speed</td><td>1</td></tr></tbody></table>
<h1 class="title">Thunderfury</h1>
<h2>Stats</h2>
<ul><li>one</li><li>two</li></ul>
<ol><li>first</li><li>second</li></ol>
<details><summary>Sources</summary><p>body</p></details>
<pre><code>if x { run(); }</code></pre>
</main></body></html>
"""

# (selector, property) pairs the 2006 theme authors — a delta on any of
# these is a regression, because it flips a style the theme set on purpose.
# This is fry's §3 regression surface, stated as the invariant it actually
# guards: the base layer must not re-vote a property the theme already votes.
AUTHORED = [
    ("h1.title", "font-weight"),
    ("h1.title", "font-family"),
    ("table.results th", "text-transform"),
    ("table.results th", "padding-top"),
    ("table.stats th", "font-weight"),
    ("table.stats th", "padding-top"),
    ("table.stats th", "padding-left"),
    ("ul", "list-style-type"),
    ("ul", "padding-left"),
    ("ol", "list-style-type"),
    ("ol", "padding-left"),
    ("details > summary", "list-style-type"),
    ("details > summary", "display"),
    ("header input", "text-align"),
]

# The one authored property that must survive even a monospace restyle:
# code must still compute to a monospace family (the runner-up dropped it to
# system-ui; modern-normalize may swap one mono stack for another).
MONO_PROPS = ["font-family"]


def computed(page, css: str):
    html = PROBE_DOC.replace("{css}", css)
    page.set_content(html, wait_until="load")
    page.wait_for_load_state("load")
    out = {}
    for sel in set(s for s, _ in AUTHORED) | {"pre > code"}:
        out[sel] = {}
        for prop in {
            "font-weight", "font-size", "font-family", "text-align",
            "text-transform", "list-style-type", "padding-top",
            "padding-left", "margin-top", "border-top-width", "appearance",
            "box-sizing", "line-height", "display",
        }:
            out[sel][prop] = page.evaluate(
                "([s, p]) => getComputedStyle(document.querySelector(s))[p]",
                [sel, prop])
    return out


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--design-css", type=Path, default=DESIGN_CSS)
    args = ap.parse_args()
    theme = args.design_css.read_text()
    base = BASE_CSS.read_text()
    import base64 as _b64
    theme_only = f"<style>{theme}</style>"
    base_theme = (
        f'<link rel="stylesheet" href="data:text/css;base64,'
        f'{_b64.b64encode(base.encode()).decode()}">'
        f"<style>{theme}</style>")

    with sync_playwright() as p:
        browser = p.chromium.launch()
        page = browser.new_page()
        a = computed(page, theme_only)
        b = computed(page, base_theme)
        browser.close()

    regressions = []
    for sel, prop in AUTHORED:
        if a[sel][prop] != b[sel][prop]:
            regressions.append(f"{sel} {prop}: {a[sel][prop]!r} -> {b[sel][prop]!r}")
    for prop in MONO_PROPS:
        # code must remain monospace (no system-ui regression).
        if "mono" not in b["pre > code"][prop].lower():
            regressions.append(
                f"pre > code {prop}: {a['pre > code'][prop]!r} -> "
                f"{b['pre > code'][prop]!r} (lost monospace)")

    normalizations = []
    for sel in a:
        for prop in a[sel]:
            if a[sel][prop] != b[sel][prop]:
                normalizations.append(
                    f"{sel} {prop}: {a[sel][prop]!r} -> {b[sel][prop]!r}")

    if regressions:
        print("BASE_CSS_PROBE FAIL: the base layer flipped authored theme styles:")
        for r in regressions:
            print(f"  {r}")
        return 1
    print("BASE_CSS_PROBE OK: zero regressions on the authored theme surface "
          f"({len(AUTHORED) + len(MONO_PROPS)} authored guards, "
          f"{len(a) * len(next(iter(a.values()))) - len(normalizations)} "
          f"properties unchanged)")
    if normalizations:
        print(f"  {len(normalizations)} benign normalizations (UA defaults the "
              f"theme left unset — form font inheritance, mono stack):")
        for n in normalizations:
            print(f"    {n}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
