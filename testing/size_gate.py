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
# is honest about who owns the fix.
REGISTERED_SPANS: tuple[tuple[re.Pattern[bytes], str], ...] = (
    # The search-index JSON is inlined on the landing and the search page
    # for first-paint search with no second request. It is a data payload,
    # not design system: externalizing it to a cacheable asset is the
    # search lane's card, not this CSS card. Registered 2026-12-15;
    # the follow-up card tracks the externalization.
    (re.compile(rb'^var INDEX = \{.*\};$', re.M),
     "landing/search inline search-index JSON (first-paint search; "
     "externalization owned by the search-lane card)"),
)

# Per-kind page-size budgets, bytes (the kind is the page's directory under
# the render root; "root" is the landing). Derived 2026-12-15 from the
# fixture's first post-externalization green run: max observed per kind,
# rounded up with headroom for one honest page-growth round. The design
# layer moves these numbers WITH INTENT (a budget change names why in the
# changelog entry); a silent breach is a defect, not a new normal.
PAGE_BUDGETS = {
    "root": 16_000,
    "item": 24_000,
    "spell": 12_000,
    "quest": 24_000,
    "search": 40_000,
    "character": 64_000,
    "prove-it": 16_000,
}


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
    """Per-kind page-size budgets (bytes)."""
    maxes: dict[str, int] = defaultdict(int)
    for page in pages(dist):
        kind = page_kind(page.relative_to(dist))
        size = page.stat().st_size
        maxes[kind] = max(maxes[kind], size)
        budget = PAGE_BUDGETS.get(kind)
        if budget is None:
            fail("page-size-budget",
                 f"{page.relative_to(dist)}: page kind {kind!r} has no "
                 f"budget — add it to PAGE_BUDGETS with intent, do not "
                 f"invent kinds silently")
        elif size > budget:
            fail("page-size-budget",
                 f"{page.relative_to(dist)} is {size} bytes, kind {kind!r} "
                 f"budgets {budget} — if the growth is intended, move the "
                 f"budget with a recorded reason")
    return dict(sorted(maxes.items()))


def check_duplication(dist: Path) -> int:
    """No contiguous block > THRESHOLD bytes repeats across two distinct
    pages (WINDOW = THRESHOLD+1-byte windows at stride 1 — exact at both
    edges: a block over the threshold must contain a sampled window, a
    block of exactly the threshold contains none), unless the overlapping
    span is registered with a reason."""
    seen: dict[str, tuple[Path, int]] = {}
    offenders: dict[tuple[str, str], int] = {}
    registered_hits: set[str] = set()
    for page in pages(dist):
        rel = str(page.relative_to(dist))
        data = page.read_bytes()
        spans = [(m.start(), m.end(), reason)
                 for pattern, reason in REGISTERED_SPANS
                 for m in pattern.finditer(data)]
        for off in range(0, max(0, len(data) - WINDOW) + 1, STRIDE):
            window = data[off:off + WINDOW]
            overlap = next((r for s, e, r in spans
                            if s < off + WINDOW and e > off), None)
            if overlap is not None:
                registered_hits.add(overlap)
                continue
            digest = hashlib.sha256(window).hexdigest()
            first = seen.get(digest)
            if first is None:
                seen[digest] = (page, off)
            elif first[0] != page:
                # Hash collisions are astronomically unlikely; name bytes
                # anyway, so a hit is never a digest accident.
                if first[0].read_bytes()[first[1]:first[1] + WINDOW] != window:
                    continue
                pair = (str(first[0].relative_to(dist)), rel)
                offenders.setdefault(pair, first[1])
    if offenders:
        (a, b), off = next(iter(offenders.items()))
        fail("cross-page-duplication",
             f"{a} and {b} share a contiguous block >{THRESHOLD} bytes "
             f"(first at offset {off}; {len(offenders)} page pair(s) "
             f"affected) — externalize it or register the block in "
             f"REGISTERED_SPANS with a reason")
    for reason in sorted(registered_hits):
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
    with 200 and text/css, each byte-matching its pinned hash."""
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


def self_test(dist: Path, hashes: dict[str, str], render_out: str) -> None:
    """Every plant must die by the rule that exists to catch it."""
    clean = Path(tempfile.mkdtemp(prefix="size-gate-clean-")) / "clean"
    shutil.copytree(dist, clean)

    # The positive checks first: the clean tree must pass everything.
    check_css_assets(clean)
    check_links(clean, hashes)
    check_count_line(render_out, hashes)
    check_budgets(clean)
    check_duplication(clean)
    check_serve_mime(clean, hashes)

    specs = [
        ("no-inline-style", lambda tmp: plant_inline_style(clean, tmp)),
        ("css-asset-exists", lambda tmp: plant_missing_css(clean, tmp)),
        ("css-asset-exists", lambda tmp: plant_missing_ask_css(clean, tmp)),
        ("css-hash-pin", lambda tmp: plant_stale_hash(clean, tmp)),
        ("css-link", lambda tmp: plant_missing_link(clean, tmp)),
        ("css-link-order", lambda tmp: plant_link_order(clean, tmp)),
        ("page-size-budget", lambda tmp: plant_over_budget(clean, tmp)),
        ("cross-page-duplication", lambda tmp: plant_duplication(clean, tmp)),
        ("cross-page-duplication", lambda tmp: plant_duplication_boundary(clean, tmp)),
        ("cross-page-duplication",
         lambda tmp: plant_shared_block(clean, tmp, THRESHOLD + 1, 2222)),
        ("cross-page-duplication",
         lambda tmp: plant_shared_block(clean, tmp, THRESHOLD + 2, 1)),
    ]
    for name, plant in specs:
        with tempfile.TemporaryDirectory(prefix="size-gate-plant-") as tmp:
            root = plant(Path(tmp))
            died_as = _first_refusal(root)
            if died_as != name:
                fail("self-test",
                     f"{name}: died as {died_as or 'nothing'}, expected {name}")
        print(f"planted {name}: refused by name")

    # The threshold's ALLOWED edge, asserted in both directions: a shared
    # block of exactly THRESHOLD bytes is legal — the scan must let it
    # pass. Boundary plants here are the proof the refusal is exact, not
    # just an over-eager net.
    for offset in (1, 2222):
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
          f"per-kind max bytes {maxes}; no cross-page block repeats")
    if not args.dist:
        shutil.rmtree(root, ignore_errors=True)
    return 0


if __name__ == "__main__":
    sys.exit(main())
