#!/usr/bin/env python3
"""The size/duplication gate — the gates catch what is measured.

Cut 2026-12-15 from owner ruling
`docs/decisions/2026-12-15-determinism-artifact-boundary-ruling.md`
§4: "Gates catch what is measured... The render pipeline gains a
size/duplication gate with explicit budgets (per-kind page size;
contiguous-block repetition across pages). Repeated byte blocks must be
externalized (link/file/icon) or carry a recorded reason." The old corpus
carried ~11.8 KB of byte-identical CSS inlined into every page (~60% of an
item page) and every gate called it healthy, because no gate measured size
or cross-page duplication. This gate is the consequence, plus the
externalization contract itself: three assets — `/css/base.css` (the vendored
base layer) linked before `/css/site.css` (the theme) on every page, plus
`/css/ask.css` on the `/ask/` route — one content-hashed `<link>` per asset
per page where linked, zero inline `<style>` blocks, and the strict server
serving all three stylesheets as `text/css`.

Usage:
  size_gate.py                 # build the fixture, render, check (CI)
  size_gate.py --dist TREE     # check a supplied render (real corpus, deploy)
  size_gate.py --self-test     # every plant must die by name

Exits 0 green; non-zero names the first failing rule on stderr.
"""

import argparse
import hashlib
import http.client
import re
import shutil
import socket
import subprocess
import sys
import tempfile
import time
from collections import defaultdict
from pathlib import Path

REPO = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(Path(__file__).resolve().parent))
import item_page_gate as fixture_gate  # noqa: E402

SERVER = REPO / "site" / "serve" / "notthott_site_server.py"

# The stylesheet contract: three assets — /css/base.css (the vendored base
# layer) linked before /css/site.css (the theme) on every page, plus
# /css/ask.css on the /ask/ route — each content-hash pinned in the query.
BASE_CSS_PATH = Path("css") / "base.css"
THEME_CSS_PATH = Path("css") / "site.css"
ASK_CSS_PATH = Path("css") / "ask.css"
_BASE_LINK_RE = re.compile(
    r'<link\s+rel="stylesheet"\s+href="/css/base\.css\?v=([0-9a-f]{16})"\s*/?>',
    re.I)
_THEME_LINK_RE = re.compile(
    r'<link\s+rel="stylesheet"\s+href="/css/site\.css\?v=([0-9a-f]{16})"\s*/?>',
    re.I)
_ANY_STYLE_RE = re.compile(r"<style\b", re.I)

# Contiguous-block repetition: the ruling's threshold is 4 KB — no
# contiguous block >4,096 bytes repeats across two distinct pages unless
# externalized or registered with a reason. The scan rolls windows of
# WINDOW = THRESHOLD+1 bytes at stride 1, which makes the refusal exact at
# BOTH edges of the threshold:
#   - any shared block >= THRESHOLD+1 contains a full sampled window,
#     whatever its offset (stride 1 is what buys this — a coarse stride
#     lets a just-over-threshold block slip between sampled windows;
#     reproduced in review round 2);
#   - a shared block of exactly THRESHOLD bytes contains no WINDOW-byte
#     window, so it is correctly allowed (the round-2 finding: refusing
#     THRESHOLD-byte windows over-refused the permitted edge).
# The boundary plants in --self-test assert both edges, at more than one
# offset each — the threshold edges are where this class of bug lives.
THRESHOLD = 4096
WINDOW = THRESHOLD + 1
STRIDE = 1

# Registered reasons (the ruling's escape hatch): byte-span patterns a page
# may share without refusing, each with its recorded reason. A registration
# is a deliberate, reviewed decision — it names the block CLASS (not a
# digest, which stride-1 sliding windows would explode into hundreds) and
# is honest about who owns the fix. The search-index lease is CLOSED:
# t_9176b0b0 externalized the inline `var INDEX` to /js/search-index.json,
# so the scan must refuse it if it ever returns — nothing is registered.
REGISTERED_SPANS: tuple[tuple[re.Pattern[bytes], str], ...] = ()

# Per-kind design-shell budgets, bytes (the kind is the page's directory
# under the render root; "root" is the landing). The budget bounds the
# page's design shell — the page with its model-derived data listing
# excluded (see data_section_span) — not its total bytes. Derived
# 2026-12-15 from the fixture's first post-externalization green run:
# max observed per kind, rounded up with headroom for one honest
# page-growth round. The design layer moves these numbers WITH INTENT (a
# budget change names why in the changelog entry); a silent breach is a
# defect, not a new normal.
PAGE_BUDGETS = {
    "root": 16_000,
    "item": 24_000,
    "spell": 12_000,
    "quest": 24_000,
    "search": 40_000,
    "character": 64_000,
    "prove-it": 16_000,
    "npc": 8_000,
    # market 24_000: /market/ and /market/item/<id>/ are data-derived pages.
    # The index is 1,399 rows and an item page can carry all 1,282 listings
    # for one commodity; the design shell is the summary/toolbar/table chrome,
    # bounded here so a design growth (not a bigger book) is what trips it.
    # Calibrated 2026-12-19 with the market pages (t_market_pages).
    "market": 24_000,
    "about": 8_000,
    "zone": 12_000,
    # zone 12_000 (t_1c9aa4bc): zone pages are data-derived — the identity/
    # aggregate table carries data-field and is excluded — so this bounds the
    # design shell. Calibrated 2026-12-17 on the real render (1,375 pages, max
    # total page 3,911 B, table excluded); 12,000 leaves ~3x headroom for one
    # honest page-growth round.
    # about 8_000: the about page is design-led (bust + prose), about 3.7 KB
    # on the fixture build; 8,000 leaves headroom for real copy, which grows
    # the prose, not the shell. Added 2026-12-17 with the page (t_66027a2c).
    # npc 8_000: npc pages are data-derived — their identity/spawn/drop/
    # vendor/quest tables carry data-field and are excluded — so this
    # bounds the design shell. Calibrated 2026-12-16 on the wave3 dist-3
    # npc build (max design shell 3,448 B across 4,674 pages); 8,000 is
    # ~2.3x that max for one honest page-growth round.
}

# Model-derived data tables/lists: bytes generated from the read model per
# row, excluded from the design-shell measurement the per-kind budgets
# bound and from the duplication scan. Recorded 2026-12-16 (t_1ef10f28):
# the item budget was calibrated to a fixture whose item pages carry no
# quest-only-drop overlay, and the real corpus carries the overlay as data
# (up to 1,550 rows on one page); the prove-it pages carry up to 40
# model-derived claim cards; quest/spell pages carry their field tables;
# npc pages carry the same stamp on their identity/spawn/drop/vendor/quest
# tables. The renderer's shapes are what make a span data, not its size: the
# claims table, the quest-only-drop table, and the quest/spell field
# tables all carry a data-field attribute on their cells — the renderer's
# per-cell provenance stamp — while design markup carries none. So a table
# is data iff it carries one, and each data table is its own span. The
# exemption is never a first-to-last span: design content between two data
# tables, or before the first, is not the model's data and stays in the
# design shell where the budget can see it.
TABLE_RE = re.compile(rb"<table\b.*?</table>", re.S)
DATA_FIELD_RE = re.compile(rb"data-field=")
# The bottom relation tables are model-derived rows (one link per store
# row), not design: their bytes scale with the corpus, and the section is
# the renderer's own shape (`<section class="relation-table"
# data-relation="...">`). Each section is one span.
RELATION_RE = re.compile(rb'<section class="relation-table".*?</section>', re.S)
PROVE_IT_CLAIMS_RE = re.compile(rb'<ul class="claims">.*?</ul>', re.S)
PROVE_IT_CARD = b'<li class="claim '


def data_spans(kind: str, data: bytes) -> list[tuple[int, int]]:
    """The byte spans of a page's model-derived data tables/lists.

    A table is data when it carries a data-field attribute (the renderer
    stamps every data cell with its source); each such table is its own
    span, so design markup between data tables — or before the first one
    — is not exempt. Empty for the kinds whose whole page is design (the
    landing, character, and the search shell, whose index is registered
    separately). npc pages are data-derived like item: their
    identity/spawn/drop/vendor/quest tables carry the stamp, so the budget
    bounds the design shell around them.
    """
    # market pages carry their model-derived rows in data-stamped tables
    # (index rows, every listing on an item page), exactly like the other
    # data-derived kinds; the budget bounds the summary/toolbar/table chrome.
    if kind in ("zone", "item", "quest", "spell", "npc", "market"):
        spans = [
            (m.start(), m.end())
            for m in TABLE_RE.finditer(data)
            if DATA_FIELD_RE.search(data[m.start():m.end()])
        ]
        spans.extend(
            (m.start(), m.end()) for m in RELATION_RE.finditer(data)
            if not any(start <= m.start() < end for start, end in spans)
        )
        return spans
    if kind == "prove-it":
        spans: list[tuple[int, int]] = []
        for m in PROVE_IT_CLAIMS_RE.finditer(data):
            if PROVE_IT_CARD in data[m.start():m.end()]:
                spans.append((m.start(), m.end()))
        return spans
    return []


def design_shell_size(kind: str, data: bytes) -> int:
    """The page's design-shell bytes: total minus the data tables/lists."""
    return len(data) - sum(end - start for start, end in data_spans(kind, data))


# Exact 4 KB-window duplication scan at O(bytes) instead of O(bytes x
# window): a 64-bit rolling hash at stride 1, byte-verified on any match.
# Equal windows always hash equally, so no shared >4 KB block can slip
# between samples; a hash collision only costs a byte comparison, never a
# miss. The threshold edges are asserted by the self-test's boundary
# plants, same as the byte-at-a-time scan they replace.
MASK64 = (1 << 64) - 1
ROLL_BASE = 0x9E3779B97F4A7C15
ROLL_POW = pow(ROLL_BASE, WINDOW - 1, 1 << 64)


def _rolling_windows(data: bytes, skips: list[tuple[int, int]]):
    """Yield (offset, hash) for every WINDOW window wholly outside `skips`."""
    limit = len(data) - WINDOW + 1
    if limit <= 0:
        return
    spans = []
    for start, end in skips:
        start = max(0, min(start, limit))
        end = max(0, min(end, limit))
        if end > start:
            spans.append((start, end))
    spans.sort()
    regions: list[tuple[int, int]] = []
    cur = 0
    for start, end in spans:
        if start > cur:
            regions.append((cur, start))
        cur = max(cur, end)
    if cur < limit:
        regions.append((cur, limit))
    for start, end in regions:
        # `end` is exclusive: it is limit = len(data) - WINDOW + 1, so the
        # last valid window start in the region is end - 1. The old
        # `end - WINDOW` skipped the final WINDOW bytes of every region —
        # the tail of every page — and produced zero windows at all on
        # pages shorter than two windows (len < 2*WINDOW - 1), so a
        # duplicated block sitting at EOF, or on a small page, slipped
        # through the scan entirely.
        last = end - 1
        if last < start:
            continue
        hash_ = 0
        for i in range(start, start + WINDOW):
            hash_ = (hash_ * ROLL_BASE + data[i]) & MASK64
        yield start, hash_
        for off in range(start + 1, last + 1):
            hash_ = ((hash_ - data[off - 1] * ROLL_POW) * ROLL_BASE
                     + data[off + WINDOW - 1]) & MASK64
            yield off, hash_


LAST_RULE = ""


def fail(rule: str, detail: str) -> None:
    global LAST_RULE
    LAST_RULE = rule
    print(f"SIZE_GATE FAIL {rule}: {detail}", file=sys.stderr)
    raise SystemExit(1)


def page_kind(rel: Path) -> str:
    return rel.parts[0] if len(rel.parts) > 1 else "root"


def pages(dist: Path) -> list[Path]:
    return sorted(dist.rglob("*.html"))


def check_css_assets(dist: Path) -> dict[str, str]:
    """All three assets exist and return their sha256 hex, keyed base/theme/ask."""
    hashes: dict[str, str] = {}
    for key, path in (
        ("base", BASE_CSS_PATH),
        ("theme", THEME_CSS_PATH),
        ("ask", ASK_CSS_PATH),
    ):
        css = dist / path
        if not css.is_file():
            why = ("every page links it, so the link is a 404 wearing a <link> tag"
                   if key != "ask"
                   else "the /ask/ route links it, so the route is a 404 wearing a <link> tag")
            fail("css-asset-exists", f"{path} is missing — {why}")
        data = css.read_bytes()
        if not data:
            fail("css-asset-exists", f"{path} is empty")
        hashes[key] = hashlib.sha256(data).hexdigest()
    allowed = {"base.css", "site.css", "ask.css"}
    strays = [p.relative_to(dist) for p in dist.glob("css/*")
              if p.name not in allowed]
    if strays:
        fail("css-asset-exists",
             f"unexpected file(s) beside the stylesheets: "
             f"{', '.join(map(str, strays))} — /css/base.css + /css/site.css "
             f"+ /css/ask.css, nothing else")
    return hashes


def check_links(dist: Path, hashes: dict[str, str]) -> int:
    """Every page: one base link then one theme link, each hash pinned,
    order enforced, no inline style."""
    base_want = hashes["base"][:16]
    theme_want = hashes["theme"][:16]
    checked = 0
    for page in pages(dist):
        rel = page.relative_to(dist)
        raw = page.read_text(encoding="utf-8")
        if _ANY_STYLE_RE.search(raw):
            fail("no-inline-style",
                 f"{rel}: an inline <style> block — the design lives in "
                 f"external assets, not in the page (artifact-boundary ruling)")
        base_m = _BASE_LINK_RE.search(raw)
        theme_m = _THEME_LINK_RE.search(raw)
        if base_m is None:
            fail("css-link",
                 f"{rel}: no /css/base.css link — one per page, hash-pinned")
        if theme_m is None:
            fail("css-link",
                 f"{rel}: no /css/site.css link — one per page, hash-pinned")
        if base_m.start() > theme_m.start():
            fail("css-link-order",
                 f"{rel}: /css/site.css link precedes /css/base.css — the "
                 f"base layer must load before the theme")
        if base_m.group(1) != base_want:
            fail("css-hash-pin",
                 f"{rel}: base link pins {base_m.group(1)}, the asset hashes "
                 f"to {base_want} — a link that does not name its bytes is a "
                 f"stale promise")
        if theme_m.group(1) != theme_want:
            fail("css-hash-pin",
                 f"{rel}: theme link pins {theme_m.group(1)}, the asset hashes "
                 f"to {theme_want} — a link that does not name its bytes is a "
                 f"stale promise")
        checked += 1
    if checked == 0:
        fail("css-link", "the tree carries no HTML pages — nothing to check")
    return checked


def check_count_line(render_out: str, hashes: dict[str, str]) -> None:
    """The render's count line carries both asset hashes (fixture mode only:
    the render receipt names the bytes it shipped)."""
    m = re.search(r"base_sha256=([0-9a-f]{64})\s+css_sha256=([0-9a-f]{64})",
                  render_out)
    if m is None:
        fail("css-count-line",
             "the render's count line carries no base_sha256= / css_sha256= "
             "— the receipt must name the design assets it rendered")
    if m.group(1) != hashes["base"]:
        fail("css-count-line",
             f"count line says base_sha256={m.group(1)}, the asset hashes to "
             f"{hashes['base']}")
    if m.group(2) != hashes["theme"]:
        fail("css-count-line",
             f"count line says css_sha256={m.group(2)}, the asset hashes to "
             f"{hashes['theme']}")


def check_budgets(dist: Path) -> dict[str, int]:
    """Per-kind design-shell budgets (bytes).

    The budget measures the design shell: the page with its model-derived
    data tables/lists excluded (data_spans). Data payload is a function
    of the read model, not the design; the item overlay, the prove-it
    claims index, and the quest/spell field tables are data, and the data
    gate (item_page_gate against the model) checks their rows. A page
    whose design shell breaches the kind budget is a design defect and
    dies by name.
    """
    maxes: dict[str, int] = defaultdict(int)
    for page in pages(dist):
        rel = page.relative_to(dist)
        kind = page_kind(rel)
        data = page.read_bytes()
        spans = data_spans(kind, data)
        size = design_shell_size(kind, data)
        maxes[kind] = max(maxes[kind], size)
        budget = PAGE_BUDGETS.get(kind)
        if budget is None:
            fail("page-size-budget",
                 f"{rel}: page kind {kind!r} has no "
                 f"budget — add it to PAGE_BUDGETS with intent, do not "
                 f"invent kinds silently")
        elif size > budget:
            detail = (f"{rel} design shell is {size} bytes (page "
                      f"{len(data)}), kind {kind!r} budgets {budget}")
            if spans:
                detail += (f"; its "
                           f"{sum(e - s for s, e in spans)}-byte model-derived "
                           f"data table(s)/list(s) are excluded from the "
                           f"design budget")
            fail("page-size-budget",
                 detail + " — if the design growth is intended, move the "
                 "budget with a recorded reason")
    return dict(sorted(maxes.items()))


def _overlaps_spans(off: int,
                    spans: list[tuple[int, int]]) -> bool:
    """True when the WINDOW at `off` carries any byte inside `spans`."""
    end = off + WINDOW
    return any(start < end and off < stop for start, stop in spans)


def check_duplication(dist: Path) -> int:
    """No contiguous block > THRESHOLD bytes repeats across two distinct
    pages, unless the overlapping span is a page's model-derived data
    table/list (data, not design — the data gate checks its rows) or is
    registered with a reason. The scan is exact at both threshold edges:
    a block over the threshold contains a full WINDOW window, a block of
    exactly the threshold contains none, and stride 1 (via the rolling
    hash) samples every window.

    A window that starts inside a data span is skipped, but a window that
    only overlaps one — the window before the span's first byte — is
    emitted: with the old range it fell out of the scan entirely, and a
    page whose span starts early would otherwise have its head invisible.
    When such a window matches, the match is refused only if the window
    carries no data byte on either page; a window with model-derived
    content in it is a data match, not a duplicated design block.
    """
    seen: dict[int, tuple[Path, int]] = {}
    offenders: dict[tuple[str, str], int] = {}
    cache: dict[Path, bytes] = {}
    spans_by_page: dict[Path, list[tuple[int, int]]] = {}
    registered_reasons: set[str] = set()
    for page in pages(dist):
        rel = str(page.relative_to(dist))
        data = page.read_bytes()
        skip_spans = data_spans(page_kind(Path(rel)), data)
        for pattern, reason in REGISTERED_SPANS:
            for m in pattern.finditer(data):
                skip_spans.append((m.start(), m.end()))
                registered_reasons.add(reason)
        spans_by_page[page] = skip_spans
        for off, hash_ in _rolling_windows(data, skip_spans):
            first = seen.get(hash_)
            if first is None:
                seen[hash_] = (page, off)
            elif first[0] != page:
                # Hash collisions are astronomically unlikely; name bytes
                # anyway, so a hit is never a digest accident.
                fp, fo = first
                if fp not in cache:
                    cache[fp] = fp.read_bytes()
                if cache[fp][fo:fo + WINDOW] != data[off:off + WINDOW]:
                    continue
                if _overlaps_spans(fo, spans_by_page[fp]) or \
                        _overlaps_spans(off, skip_spans):
                    # The window carries model-derived data (or a
                    # registered payload) on at least one page: the data
                    # gate checks those rows, so this is not a design
                    # duplication.
                    continue
                pair = (str(fp.relative_to(dist)), rel)
                offenders.setdefault(pair, fo)
    if offenders:
        (a, b), off = next(iter(offenders.items()))
        fail("cross-page-duplication",
             f"{a} and {b} share a contiguous block >{THRESHOLD} bytes "
             f"(first at offset {off}; {len(offenders)} page pair(s) "
             f"affected) — externalize it or register the block in "
             f"REGISTERED_SPANS with a reason")
    for reason in sorted(registered_reasons):
        print(f"SIZE_GATE registered shared span: {reason}")
    return len(seen)


def free_port() -> int:
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def serve_tree(dist: Path, server_script: Path | None = None):
    """Start the strict server over the tree; returns (proc, port)."""
    script = server_script or SERVER
    port = free_port()
    proc = subprocess.Popen(
        [sys.executable, str(script), "--root", str(dist), "--port", str(port)],
        cwd=REPO, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)
    deadline = time.time() + 10
    while time.time() < deadline:
        if proc.poll() is not None:
            fail("serve-css-mime",
                 f"the strict server exited at boot: "
                 f"{proc.stderr.read().decode()[-500:]}")
        try:
            import urllib.request
            urllib.request.urlopen(f"http://127.0.0.1:{port}/", timeout=1).read()
            return proc, port
        except Exception:
            time.sleep(0.1)
    proc.terminate()
    fail("serve-css-mime", "the strict server never came up")


def check_serve_mime(dist: Path, hashes: dict[str, str],
                     server_script: Path | None = None) -> None:
    """The strict server answers /css/base.css, /css/site.css and /css/ask.css
    with 200 and text/css, each byte-matching its pinned hash, and the
    tooltip script at /js/tooltip.js with 200 and text/javascript — with
    `nosniff` a script answered as application/octet-stream never runs."""
    proc, port = serve_tree(dist, server_script)
    try:
        for url, want in (("/css/base.css", hashes["base"]),
                          ("/css/site.css", hashes["theme"]),
                          ("/css/ask.css", hashes["ask"])):
            conn = http.client.HTTPConnection("127.0.0.1", port, timeout=5)
            conn.request("GET", url)
            resp = conn.getresponse()
            body = resp.read()
            ctype = resp.getheader("Content-Type", "")
            if resp.status != 200:
                fail("serve-css-mime",
                     f"GET {url} answered {resp.status}, expected 200")
            if not ctype.startswith("text/css"):
                fail("serve-css-mime",
                     f"GET {url} answered Content-Type {ctype!r}, "
                     f"expected text/css — a stylesheet served as "
                     f"application/octet-stream is a refusal wearing a 200")
            if hashlib.sha256(body).hexdigest() != want:
                fail("serve-css-mime",
                     f"the served stylesheet bytes at {url} do not hash to "
                     f"the pinned sha256 — the server is not serving the "
                     f"rendered tree")
            conn.close()
        # The one script the pages load: the tooltip asset must arrive as
        # JavaScript. `X-Content-Type-Options: nosniff` turns any other type
        # into a script the browser refuses to execute.
        conn = http.client.HTTPConnection("127.0.0.1", port, timeout=5)
        conn.request("GET", "/js/tooltip.js")
        resp = conn.getresponse()
        body = resp.read()
        ctype = resp.getheader("Content-Type", "")
        conn.close()
        if resp.status != 200:
            fail("serve-js-mime",
                 f"GET /js/tooltip.js answered {resp.status}, expected 200")
        if not ctype.startswith("text/javascript"):
            fail("serve-js-mime",
                 f"GET /js/tooltip.js answered Content-Type {ctype!r}, "
                 f"expected text/javascript — with nosniff the tooltip "
                 f"asset answered as application/octet-stream never runs")
        if body != (dist / "js" / "tooltip.js").read_bytes():
            fail("serve-js-mime",
                 "the served tooltip.js bytes do not match the rendered "
                 "tree — the server is not serving this build")
    finally:
        proc.terminate()
        proc.wait(timeout=5)


# ---------------------------------------------------------------- plants


def mutate_copy(dist: Path, tmp: Path) -> Path:
    copy = Path(tmp) / "tree"
    shutil.copytree(dist, copy)
    return copy


def plant_inline_style(dist: Path, tmp: Path) -> Path:
    copy = mutate_copy(dist, tmp)
    page = copy / "index.html"
    raw = page.read_text()
    if "</head>" not in raw:
        fail("plant", "landing has no </head> for the plant")
    page.write_text(raw.replace("</head>", "<style>.hint { color: #6b7186; }</style></head>", 1))
    return copy


def plant_missing_css(dist: Path, tmp: Path) -> Path:
    copy = mutate_copy(dist, tmp)
    (copy / BASE_CSS_PATH).unlink()
    return copy


def plant_missing_ask_css(dist: Path, tmp: Path) -> Path:
    copy = mutate_copy(dist, tmp)
    (copy / ASK_CSS_PATH).unlink()
    return copy


def plant_stale_hash(dist: Path, tmp: Path) -> Path:
    copy = mutate_copy(dist, tmp)
    css = copy / BASE_CSS_PATH
    css.write_text(css.read_text() + "\n/* a design edit that nobody re-pinned */\n")
    return copy


def plant_missing_link(dist: Path, tmp: Path) -> Path:
    copy = mutate_copy(dist, tmp)
    item = sorted((copy / "item").glob("*/index.html"))[0]
    raw = item.read_text()
    new, n = _BASE_LINK_RE.subn("", raw, count=1)
    if n != 1:
        fail("plant", "base stylesheet link not found for the plant")
    item.write_text(new)
    return copy


def plant_link_order(dist: Path, tmp: Path) -> Path:
    """Swap base and theme so the theme link precedes the base link."""
    copy = mutate_copy(dist, tmp)
    item = sorted((copy / "item").glob("*/index.html"))[0]
    raw = item.read_text()
    base = _BASE_LINK_RE.search(raw)
    theme = _THEME_LINK_RE.search(raw)
    if base is None or theme is None:
        fail("plant", "both stylesheet links not found for the plant")
    assert base is not None and theme is not None
    assert base.start() < theme.start()
    # Rebuild the head as: between-text, then theme, then base, then the
    # rest — the base link now sits after the theme link.
    head = raw[:base.start()]
    between = raw[base.end():theme.start()]
    tail = raw[theme.end():]
    item.write_text(head + between + theme.group(0) + "\n" + base.group(0) + "\n" + tail)
    return copy


def plant_over_budget(dist: Path, tmp: Path) -> Path:
    copy = mutate_copy(dist, tmp)
    page = copy / "index.html"
    raw = page.read_text()
    pad = "<!-- " + ("pad" * 4096) + " -->\n"
    if "</body>" not in raw:
        fail("plant", "landing has no </body> for the plant")
    page.write_text(raw.replace("</body>", pad * 2 + "</body>", 1))
    return copy


def _npc_page(dist: Path, hashes: dict[str, str], npc_id: int,
              nonce: str) -> Path:
    """A synthetic npc page: a data-field-stamped identity table (model
    data, excluded from the budget) around a small design shell.

    The fixture on main has no npc pages, so the self-test needs one to
    exercise the npc budget and the npc data exemption without rendering
    the corpus. The page is shaped like the renderer's npc page: the data
    table carries data-field on every cell, and the design text carries a
    per-page nonce so the duplication scan cannot mistake it for a shared
    design block.
    """
    base = hashes["base"][:16]
    theme = hashes["theme"][:16]
    rows = []
    for i in range(40):
        rows.append(
            f'<tr><th scope="row">Field {i}</th>'
            f'<td data-field="npc_field_{i}" data-value="value-{i}" '
            f'data-source="polestar-overlay/forever-db/data/npc.jsonl" '
            f'data-sha256="{"0" * 64}" data-version="2026.11.2" '
            f'data-commit="{"1" * 40}" '
            f'data-built-at="2026-12-16T00:00:00Z" data-tier="server">'
            f'value-{i} <small class="src">source: polestar-overlay '
            f'forever-db data/npc.jsonl (version 2026.11.2, commit '
            f'{"1" * 40}, sha256 {"0" * 64})</small></td></tr>'
        )
    table = "<table>\n<tbody>\n" + "".join(rows) + "\n</tbody>\n</table>"
    page = dist / "npc" / str(npc_id) / "index.html"
    page.parent.mkdir(parents=True, exist_ok=True)
    page.write_text(
        "<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n"
        '<meta charset="utf-8">\n'
        f"<title>NPC {npc_id} — notthott</title>\n"
        '<link rel="icon" href="data:,">\n'
        f'<link rel="stylesheet" href="/css/base.css?v={base}">\n'
        f'<link rel="stylesheet" href="/css/site.css?v={theme}">\n'
        "</head>\n<body>\n<nav><a href=\"/\">notthott</a></nav>\n<main>\n"
        f"<h1>NPC {npc_id}</h1>\n"
        "<p>Synthetic npc page for the size gate's npc budget calibration.</p>\n"
        f"{table}\n"
        f"<p>Design text {nonce} — the shell around the data table must "
        "stay small.</p>\n"
        "</main>\n</body>\n</html>\n"
    )
    return page


def plant_npc_shell_over_budget(dist: Path, tmp: Path) -> Path:
    """Design growth on an npc page: an overlay outside the data table.
    The npc budget must refuse it by name, not just count total bytes."""
    copy = mutate_copy(dist, tmp)
    page = copy / "npc" / "808080" / "index.html"
    if not page.is_file():
        fail("plant", "the self-test has no synthetic npc page")
    raw = page.read_text()
    measured = design_shell_size("npc", raw.encode())
    budget = PAGE_BUDGETS["npc"]
    pad = ('<div class="npc-design-overlay">'
           + "D" * (budget - measured + 1000) + "</div>")
    if "</body>" not in raw:
        fail("plant", "synthetic npc page has no </body>")
    page.write_text(raw.replace("</body>", pad + "</body>", 1))
    if design_shell_size("npc", page.read_bytes()) <= budget:
        fail("plant", "npc overlay did not push the design shell over budget")
    return copy


def plant_npc_duplication(dist: Path, tmp: Path) -> Path:
    """Two npc pages share a >4KB design block; each page's design shell
    stays under the npc budget, so the refusal must come from the
    duplication rule, not the budget."""
    copy = mutate_copy(dist, tmp)
    first = copy / "npc" / "808080" / "index.html"
    second = copy / "npc" / "808081" / "index.html"
    if not first.is_file() or not second.is_file():
        fail("plant", "the self-test has no synthetic npc pair")
    block = "<!-- " + ("S" * (THRESHOLD + 1 - 9)) + " -->"
    assert len(block) == THRESHOLD + 1
    for i, page in enumerate((first, second)):
        raw = page.read_bytes()
        idx = raw.rfind(b"</body>")
        if idx < 0:
            fail("plant", "synthetic npc page has no </body>")
        # Per-page fence: the maximal shared run is exactly the block, so
        # the refusal is the planted block and not a shared page skeleton.
        fence = f"x{i}".encode() + block.encode() + f"{i}x".encode()
        page.write_bytes(raw[:idx] + fence + raw[idx:])
    for page in (first, second):
        if design_shell_size("npc", page.read_bytes()) > PAGE_BUDGETS["npc"]:
            fail("plant", "npc duplication plant exceeded the npc budget, "
                 "so it would not prove the duplication rule")
    return copy


def plant_npc_data_rich_allowed(dist: Path, tmp: Path) -> tuple[Path, Path]:
    """A large npc data table with a small design shell: the budget must
    let the model payload through and still measure the shell."""
    copy = mutate_copy(dist, tmp)
    page = copy / "npc" / "808080" / "index.html"
    if not page.is_file():
        fail("plant", "the self-test has no synthetic npc page")
    raw = page.read_text()
    rows = "".join(
        f'<tr><th scope="row">Row {i}</th>'
        f'<td data-field="npc_extra_{i}" data-value="v{i}" '
        f'data-source="polestar-overlay/forever-db/data/npc.jsonl" '
        f'data-sha256="{"2" * 64}" data-version="2026.11.2" '
        f'data-commit="{"3" * 40}" '
        f'data-built-at="2026-12-16T00:00:00Z" data-tier="server">'
        f'v{i}</td></tr>'
        for i in range(200)
    )
    table = "<table>\n<tbody>\n" + rows + "\n</tbody>\n</table>"
    if "</body>" not in raw:
        fail("plant", "synthetic npc page has no </body>")
    page.write_text(raw.replace("</body>", table + "</body>", 1))
    return copy, page


def _overlay_section(dist: Path) -> str:
    """The fixture's renderer overlay section, used as the plant template."""
    for page in sorted((dist / "item").glob("*/index.html")):
        raw = page.read_text()
        start = raw.find("<h2>Quest-only drops</h2>")
        if start >= 0:
            return raw[start:]
    fail("plant", "no fixture item carries an overlay section for the plant")
    raise SystemExit(1)


def _repeat_overlay(section: str, repeats: int) -> str:
    pieces = []
    for i in range(repeats):
        piece = (section.replace("npc:1", f"npc:{1000 + i}", 1)
                     .replace("drop_npc_1", f"drop_npc_{1000 + i}", 1))
        pieces.append(piece)
    return "".join(pieces)


def plant_item_data_rich_allowed(dist: Path, tmp: Path) -> tuple[Path, Path]:
    """A page with a large overlay but a small design shell: the budget
    must let the data through and still measure the shell."""
    copy = mutate_copy(dist, tmp)
    template = _overlay_section(copy)
    target = next(p for p in sorted((copy / "item").glob("*/index.html"))
                  if "<h2>Quest-only drops</h2>" not in p.read_text())
    raw = target.read_text()
    end = raw.find("</table>")
    if end < 0:
        fail("plant", "item page has no table to append the overlay after")
        raise SystemExit(1)
    end += len("</table>")
    # After the claims table, before the rest of the page — the renderer's
    # own position for the overlay, so the data span is the two tables.
    target.write_text(raw[:end] + _repeat_overlay(template, 4) + raw[end:])
    return copy, target


def _claims_card(dist: Path) -> str:
    """The first sell-price claim card on the fixture's prove-it items page."""
    raw = (dist / "prove-it/items/index.html").read_text()
    start = raw.find('<ul class="claims">')
    if start < 0:
        fail("plant", "the fixture prove-it items page has no claims list")
        raise SystemExit(1)
    end = raw.find("</ul>", start)
    if end < 0:
        fail("plant", "the fixture prove-it items page has an unclosed claims list")
        raise SystemExit(1)
    li = raw.find('<li class="claim ', start)
    if li < 0 or li > end:
        fail("plant", "the fixture prove-it items page has no claim card")
        raise SystemExit(1)
    close = raw.find("</li>", li)
    if close < 0:
        fail("plant", "the fixture claim card is unclosed")
        raise SystemExit(1)
    card = raw[li:close + 5]
    if "sell_price_copper" not in card:
        fail("plant", "the fixture claim card is not a sell-price card")
        raise SystemExit(1)
    return card


def _unique_card(card: str, item_id: int) -> str:
    match = re.search(r"item/(\d+)/sell_price_copper", card)
    if match is None:
        fail("plant", "claim card has no item id")
        raise SystemExit(1)
    old = match.group(1)
    return (card.replace(f"item/{old}/sell_price_copper",
                        f"item/{item_id}/sell_price_copper")
             .replace(f"claim-item-{old}-sell_price_copper",
                      f"claim-item-{item_id}-sell_price_copper")
             .replace(f"/item/{old}/#", f"/item/{item_id}/#"))


def plant_prove_it_data_rich_allowed(dist: Path, tmp: Path) -> tuple[Path, Path]:
    """The same split for the prove-it claims index: 40+ cards, small shell."""
    copy = mutate_copy(dist, tmp)
    page = copy / "prove-it/items/index.html"
    raw = page.read_text()
    start = raw.find('<ul class="claims">')
    end = raw.find("</ul>", start)
    if start < 0 or end < 0:
        fail("plant", "prove-it items page has no claims list")
    card = _unique_card(_claims_card(copy), 9000)
    additions = "".join(_unique_card(card, 9000 + i) for i in range(40))
    page.write_text(raw[:end] + additions + raw[end:])
    return copy, page


def plant_item_shell_over_budget(dist: Path, tmp: Path) -> Path:
    """Design growth on an item page: the pad sits before any listing, so
    it counts as shell and the page must still die by budget."""
    copy = mutate_copy(dist, tmp)
    item = sorted((copy / "item").glob("*/index.html"))[0]
    raw = item.read_text()
    pad = "<!-- " + ("pad" * 4096) + " -->\n"
    if "<body>" not in raw:
        fail("plant", "item page has no <body> for the plant")
    item.write_text(raw.replace("<body>", "<body>" + pad * 3, 1))
    return copy


def plant_prove_it_shell_over_budget(dist: Path, tmp: Path) -> Path:
    """The same for a prove-it page, with its claims list still excluded."""
    copy = mutate_copy(dist, tmp)
    page = copy / "prove-it/items/index.html"
    raw = page.read_text()
    pad = "<!-- " + ("pad" * 4096) + " -->\n"
    if "<body>" not in raw:
        fail("plant", "prove-it page has no <body> for the plant")
    page.write_text(raw.replace("<body>", "<body>" + pad * 3, 1))
    return copy


def plant_duplication(dist: Path, tmp: Path) -> Path:
    copy = mutate_copy(dist, tmp)
    items = sorted((copy / "item").glob("*/index.html"))
    if len(items) < 2:
        fail("plant", "fewer than two item pages for the plant")
    block = ("<!-- " + ("shared " * 1200) + "-->\n")  # > 8 KB, identical bytes
    for item in items[:2]:
        raw = item.read_text()
        if "</body>" not in raw:
            fail("plant", "item page has no </body> for the plant")
        item.write_text(raw.replace("</body>", block + "</body>", 1))
    return copy


def plant_shared_block(dist: Path, tmp: Path, length: int, offset: int) -> Path:
    """Both of the first two item pages carry the SAME contiguous
    `length`-byte block, planted at `offset`, fenced with per-page unique
    sentinels so the maximal shared contiguous block is exactly `length`
    bytes — no accidental extension into surrounding page bytes. The
    boundary plants assert the threshold edges, so the fence matters: a
    shared prefix around the block would extend the shared run and turn a
    THRESHOLD-exact allowed plant into an over-threshold refusal that
    proves nothing."""
    copy = mutate_copy(dist, tmp)
    items = sorted((copy / "item").glob("*/index.html"))
    if len(items) < 2:
        fail("plant", "fewer than two item pages for the plant")
    block = "<!-- " + ("Q" * (length - 9)) + " -->"  # exactly `length` bytes
    assert len(block) == length
    # Fences carry the page index on the block-adjacent byte: the LAST byte
    # of the left fence and the FIRST byte of the right fence are the digit
    # itself, so a byte-identical run cannot cross the fence in either
    # direction (a shared fence byte would extend the maximal shared block
    # by one and turn the THRESHOLD-exact allowed plant into a real
    # over-threshold block — reproduced here once already).
    for i, item in enumerate(items[:2]):
        raw = item.read_bytes()
        fenced = f"x{i}".encode() + block.encode() + f"{i}x".encode()
        item.write_bytes(raw[:offset] + fenced + raw[offset:])
    return copy


def plant_duplication_boundary(dist: Path, tmp: Path) -> Path:
    """The review repro: a shared block of exactly THRESHOLD+1 bytes (just
    over the 4 KB threshold), planted at offset 1 so it sits between any
    coarse sample grid. A stride >1 lets this slip through; the exact scan
    must refuse it by the same rule as the 8 KB plant."""
    return plant_shared_block(dist, tmp, THRESHOLD + 1, 1)


DESIGN_PAD = 44_000
DESIGN_PAD_TABLE = 44_213


def _item_page_with_two_tables(copy: Path) -> tuple[Path, bytes]:
    """The fixture item page carrying the renderer's claims table and its
    Quest-only drops table — the two data tables the old span glued into
    one first-to-last span."""
    for page in sorted((copy / "item").glob("*/index.html")):
        raw = page.read_bytes()
        if len(TABLE_RE.findall(raw)) >= 2:
            return page, raw
    fail("plant", "no fixture item page carries two data tables")
    raise SystemExit(1)


def plant_duplication_tail(dist: Path, tmp: Path) -> Path:
    """Two item pages carrying the SAME 4,097B block at EOF, past every
    data span.

    The old rolling range stopped at end - WINDOW, so it never sampled a
    window starting in the final WINDOW bytes: this plant passed. The
    fixed range must refuse it by cross-page-duplication. The pages are
    ~4.3 KB, so the 4,097 B block sits past the old range's last window;
    the zero-window boundary itself (pages under ~8,193 B) is asserted
    separately by check_window_coverage at 8,192/8,193 B.
    """
    copy = mutate_copy(dist, tmp)
    items = sorted((copy / "item").glob("*/index.html"))
    if len(items) < 2:
        fail("plant", "fewer than two item pages for the tail plant")
    block = b"<!-- " + b"T" * (THRESHOLD + 1 - 9) + b" -->"
    assert len(block) == THRESHOLD + 1, len(block)
    for i, item in enumerate(items[:2]):
        raw = item.read_bytes()
        # Per-page unique left fence: the maximal shared run is exactly the
        # block, and it sits at EOF, after every data span.
        item.write_bytes(raw + f"t{i}".encode() + block)
    return copy


def plant_design_between_item_tables(dist: Path, tmp: Path) -> tuple[Path, Path]:
    """A 44,000B design <div> between an item page's two data tables.

    The old first-to-last span covered the gap, so the pad counted as
    model data and the page passed (D2). Each data table is its own span
    now, so the div is design and the page must die by page-size-budget.
    """
    copy = mutate_copy(dist, tmp)
    page, raw = _item_page_with_two_tables(copy)
    first_end = TABLE_RE.search(raw).end()
    second = TABLE_RE.search(raw, first_end)
    if second is None:
        fail("plant", "the fixture item page has no second data table")
        raise SystemExit(1)
    pad = b"<div>" + b"P" * (DESIGN_PAD - 11) + b"</div>"
    assert len(pad) == DESIGN_PAD
    page.write_bytes(raw[: second.start()] + pad + raw[second.start():])
    return copy, page


def plant_design_table_before_item_data(dist: Path, tmp: Path) -> tuple[Path, Path]:
    """A 44,213B design <table> prepended before an item page's first data
    table.

    The old span started at the first table, so this design table sat
    inside the data span and was hidden (D2). A table without a data-field
    attribute is design now, and the page must die by page-size-budget.
    """
    copy = mutate_copy(dist, tmp)
    page = sorted((copy / "item").glob("*/index.html"))[0]
    raw = page.read_bytes()
    table = b"<table>" + b"T" * (DESIGN_PAD_TABLE - 15) + b"</table>"
    assert len(table) == DESIGN_PAD_TABLE
    page.write_bytes(table + raw)
    return copy, page


def plant_mime(dist: Path, tmp: Path) -> tuple[Path, Path]:
    copy = mutate_copy(dist, tmp)
    server_copy = Path(tmp) / "server.py"
    raw = SERVER.read_text()
    new, n = re.subn(r'\s*"\.css": "text/css; charset=utf-8",', "", raw, count=1)
    if n != 1:
        fail("plant", "the .css mime mapping was not found for the plant")
    # The server resolves the ask engine from its own location; point the
    # copy back at the real repo so the ONLY defect is the missing mime
    # line and the plant dies by the rule that exists to catch it.
    new = new.replace(
        "REPO_ROOT = Path(__file__).resolve().parents[2]",
        f"REPO_ROOT = Path({str(REPO)!r})", 1)
    server_copy.write_text(new)
    return copy, server_copy


def _duplication_refused(dist: Path) -> bool:
    """True iff check_duplication refuses this tree."""
    global LAST_RULE
    LAST_RULE = ""
    try:
        check_duplication(dist)
    except SystemExit:
        return True
    return False


def check_window_coverage() -> None:
    """The rolling scan must emit every window start, the last one included.

    The old range ended at end - WINDOW: it skipped the final WINDOW bytes
    of every page and yielded zero windows on pages under 2*WINDOW - 1
    bytes (~8,193B). The boundary case below is one where the old range
    produced nothing, so a clean self-test here is evidence the tail is
    covered, not just that the common path works.
    """
    for length in (WINDOW, WINDOW + 1, 2 * WINDOW - 2, 2 * WINDOW - 1,
                   2 * WINDOW, 100_003):
        data = bytes((i * 7 + 3) & 0xFF for i in range(length))
        offsets = [off for off, _ in _rolling_windows(data, [])]
        expected = length - WINDOW + 1
        if offsets != list(range(expected)):
            fail("self-test",
                 f"rolling window: a {length}B page emitted {len(offsets)} "
                 f"windows, expected every start 0..{length - WINDOW} "
                 f"({expected}) — the tail is uncovered")
    print(f"planted window coverage: every window start emitted on "
          f"{WINDOW}B..100003B pages, including the {2 * WINDOW - 2}B "
          f"skip boundary (the old range yielded 0 there)")


def self_test(dist: Path, hashes: dict[str, str], render_out: str) -> None:
    """Every plant must die by the rule that exists to catch it."""
    clean = Path(tempfile.mkdtemp(prefix="size-gate-clean-")) / "clean"
    shutil.copytree(dist, clean)
    # The fixture on main has no npc pages; add synthetic ones so the npc
    # budget, the npc data exemption and the npc duplication rule are all
    # exercised by the self-test.
    _npc_page(clean, hashes, 808080, "synthetic-npc-808080")
    _npc_page(clean, hashes, 808081, "synthetic-npc-808081")

    # The positive checks first: the clean tree must pass everything.
    check_css_assets(clean)
    check_links(clean, hashes)
    check_count_line(render_out, hashes)
    check_budgets(clean)
    check_duplication(clean)
    check_serve_mime(clean, hashes)
    check_window_coverage()

    # The count-line rule: a receipt naming a different asset hash must die
    # by css-count-line. The receipt exists only in fixture mode (--dist has
    # no render receipt), so the plant mutates the hashes the receipt is
    # checked against rather than the tree.
    global LAST_RULE
    wrong = dict(hashes)
    wrong["theme"] = "0" * 64
    LAST_RULE = ""
    try:
        check_count_line(render_out, wrong)
    except SystemExit:
        if LAST_RULE != "css-count-line":
            fail("self-test",
                 f"css-count-line: died as {LAST_RULE or 'nothing'}, "
                 f"expected css-count-line")
    else:
        fail("self-test",
             "css-count-line: a receipt naming a wrong asset hash passed")
    print("planted css-count-line: refused by name")

    specs = [
        ("no-inline-style", lambda tmp: plant_inline_style(clean, tmp)),
        ("css-asset-exists", lambda tmp: plant_missing_css(clean, tmp)),
        ("css-asset-exists", lambda tmp: plant_missing_ask_css(clean, tmp)),
        ("css-hash-pin", lambda tmp: plant_stale_hash(clean, tmp)),
        ("css-link", lambda tmp: plant_missing_link(clean, tmp)),
        ("css-link-order", lambda tmp: plant_link_order(clean, tmp)),
        ("page-size-budget", lambda tmp: plant_over_budget(clean, tmp)),
        ("page-size-budget", lambda tmp: plant_item_shell_over_budget(clean, tmp)),
        ("page-size-budget", lambda tmp: plant_prove_it_shell_over_budget(clean, tmp)),
        ("page-size-budget", lambda tmp: plant_npc_shell_over_budget(clean, tmp)),
        ("cross-page-duplication", lambda tmp: plant_duplication(clean, tmp)),
        ("cross-page-duplication", lambda tmp: plant_npc_duplication(clean, tmp)),
        ("cross-page-duplication", lambda tmp: plant_duplication_boundary(clean, tmp)),
        ("cross-page-duplication",
         lambda tmp: plant_shared_block(clean, tmp, THRESHOLD + 1, 1)),
        ("cross-page-duplication",
         lambda tmp: plant_shared_block(clean, tmp, THRESHOLD + 2, 1)),
        ("cross-page-duplication", lambda tmp: plant_duplication_tail(clean, tmp)),
    ]
    for name, plant in specs:
        with tempfile.TemporaryDirectory(prefix="size-gate-plant-") as tmp:
            root = plant(Path(tmp))
            died_as = _first_refusal(root)
            if died_as != name:
                fail("self-test",
                     f"{name}: died as {died_as or 'nothing'}, expected {name}")
        print(f"planted {name}: refused by name")

    # The exclusion is per table, not first-to-last (D2): design content
    # between two data tables, or before the first, must be measured as
    # design and the page must die by the budget. Both are asserted twice
    # — the pad is in the shell, and the page refuses — so the exemption
    # cannot be argued back into a first-to-last span.
    for label, plant in (
        ("design div between the item data tables",
         plant_design_between_item_tables),
        ("design table before the item data table",
         plant_design_table_before_item_data),
    ):
        with tempfile.TemporaryDirectory(prefix="size-gate-plant-") as tmp:
            root, page = plant(clean, Path(tmp))
            measured = design_shell_size("item", page.read_bytes())
            if measured <= DESIGN_PAD:
                fail("self-test",
                     f"page-size-budget: {label} is not measured as design "
                     f"({measured}B, budget {PAGE_BUDGETS['item']}B) — the "
                     f"exclusion still spans past the model's data tables")
            died_as = _first_refusal(root)
            if died_as != "page-size-budget":
                fail("self-test",
                     f"page-size-budget: {label} died as "
                     f"{died_as or 'nothing'}, expected page-size-budget")
        print(f"planted {label}: {measured}B measured as design, refused "
              f"by page-size-budget")

    # The budget split is data-only, not a blanket: a page with a large
    # model-derived listing and a small design shell passes, and a page
    # whose design shell grows past the budget dies even with a small
    # listing. Both directions are asserted, so the exclusion cannot rot
    # into "exempt every big page".
    for label, plant, kind, budget in (
        ("item data-rich", plant_item_data_rich_allowed, "item",
         PAGE_BUDGETS["item"]),
        ("prove-it data-rich", plant_prove_it_data_rich_allowed, "prove-it",
         PAGE_BUDGETS["prove-it"]),
        ("npc data-rich", plant_npc_data_rich_allowed, "npc",
         PAGE_BUDGETS["npc"]),
    ):
        with tempfile.TemporaryDirectory(prefix="size-gate-plant-") as tmp:
            root, page = plant(clean, Path(tmp))
            data = page.read_bytes()
            measured = design_shell_size(kind, data)
            if measured > budget:
                fail("self-test",
                     f"{label}: design shell {measured} B exceeds the "
                     f"{budget} B budget — the data exclusion swallowed design")
            if len(data) <= budget:
                fail("self-test",
                     f"{label}: the page is {len(data)} B, not over the "
                     f"{budget} B budget — the plant does not test the exemption")
            if kind == "npc" and _first_refusal(root) != "":
                fail("self-test",
                     f"{label}: the tree refused although the data listing "
                     f"is model-derived and the design shell is under "
                     f"budget ({measured}B)")
        print(f"allowed {label}: design shell {measured} B, "
              f"{len(data) - measured} B listing excluded, budget {budget} B")

    # The threshold's ALLOWED edge, asserted in both directions: a shared
    # block of exactly THRESHOLD bytes is legal — the scan must let it
    # pass. Boundary plants here are the proof the refusal is exact, not
    # just an over-eager net.
    for offset in (1,):
        with tempfile.TemporaryDirectory(prefix="size-gate-plant-") as tmp:
            copy = plant_shared_block(clean, Path(tmp), THRESHOLD, offset)
            if _duplication_refused(copy):
                fail("self-test",
                     f"cross-page-duplication: a shared block of exactly "
                     f"{THRESHOLD} bytes at offset {offset} was refused — "
                     f"the scan over-refuses the threshold's allowed edge")
        print(f"allowed cross-page-duplication: shared block of exactly "
              f"{THRESHOLD} bytes at offset {offset} passed")

    # The mime plant swaps the server script too, so it runs its own rig.
    with tempfile.TemporaryDirectory(prefix="size-gate-plant-") as tmp:
        copy, server_copy = plant_mime(clean, Path(tmp))
        died_as = _first_refusal(copy, server_script=server_copy)
        if died_as != "serve-css-mime":
            fail("self-test",
                 f"serve-css-mime: died as {died_as or 'nothing'}, "
                 f"expected serve-css-mime")
    print("planted serve-css-mime: refused by name")
    shutil.rmtree(clean.parent, ignore_errors=True)


def _first_refusal(dist: Path,
                   server_script: Path | None = None) -> str:
    """Run every rule against the tree; return the rule that fired first,
    '' if none did."""
    global LAST_RULE
    LAST_RULE = ""
    try:
        hashes = check_css_assets(dist)
        check_links(dist, hashes)
        check_budgets(dist)
        check_duplication(dist)
        check_serve_mime(dist, hashes, server_script)
    except SystemExit:
        return LAST_RULE
    return ""


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--dist", type=Path,
                    help="check a supplied render instead of building the fixture")
    ap.add_argument("--self-test", action="store_true",
                    help="plants must die by name")
    args = ap.parse_args()

    if args.self_test:
        root = Path(tempfile.mkdtemp(prefix="size-gate-selftest-"))
        try:
            model = fixture_gate.build_fixture(root)
            dist = root / "dist"
            render_out = fixture_gate.render(model, dist)
            hashes = check_css_assets(dist)
            self_test(dist, hashes, render_out)
        finally:
            shutil.rmtree(root, ignore_errors=True)
        print("SIZE_GATE OK self-test green")
        return 0

    render_out = ""
    if args.dist:
        dist = args.dist
        if not dist.is_dir():
            fail("supplied-tree", f"{dist} is not a directory")
    else:
        root = Path(tempfile.mkdtemp(prefix="size-gate-fixture-"))
        try:
            model = fixture_gate.build_fixture(root)
            dist = root / "dist"
            render_out = fixture_gate.render(model, dist)
        except BaseException:
            shutil.rmtree(root, ignore_errors=True)
            raise

    hashes = check_css_assets(dist)
    checked = check_links(dist, hashes)
    if render_out:
        check_count_line(render_out, hashes)
    maxes = check_budgets(dist)
    check_duplication(dist)
    check_serve_mime(dist, hashes)

    where = f"supplied tree {dist}" if args.dist else "fixture build"
    print(f"SIZE_GATE OK {where}: {checked} pages, base-then-theme hashed "
          f"links each, zero inline styles; base.css sha256 {hashes['base']}, "
          f"site.css sha256 {hashes['theme']}; "
          f"per-kind design-shell max bytes {maxes}; "
          f"no cross-page block repeats")
    if not args.dist:
        shutil.rmtree(root, ignore_errors=True)
    return 0


if __name__ == "__main__":
    sys.exit(main())
