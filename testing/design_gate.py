#!/usr/bin/env python3
"""design_gate — the 390px ship bar for the trust surface (t_d7b36279).

Runs the rendered site in a real browser at 390x844 and asserts the bar
the discovery seat wrote down:

- axe-core zero serious/critical on the five surfaces and every named page;
- zero page errors (a thrown script is a page error, not a console note);
- the search query states render (prompt, results, qualified zero, any);
- every refusal/menu/floor/zero state carries at least one actionable
  next step (an internal link);
- the Prove-It ladder is keyboard focusable with a visible focus station
  (tabindex/role/label), not just a scrollable div;
- the /search/ wiring executes after <input id="q"> exists (DOM order);
- on the server-rendered /ask/ routes, one real '/' keystroke focuses the
  ask input, so the route proves it ships the shell's script;
- click depth from a recorded door is <= 2, and the recorded paths really
  land where they say;
- a typed match (`<mark>`) carries its row's tier class and computes to the
  same colour as the rest of the name (real getComputedStyle);
- a 390px phone renders every page at 390 with no document-level sideways
  scroll, and no `.table-wrap` scrolls inside itself (a table wider than
  the wrap leaves the document at 390 and clips its own rows).

The gate builds the fixture tree (the same tree the page gate builds in
CI) and serves it with the strict site server, which also dispatches the
/ask/ route. --base-url tests an already-served tree instead.

--self-test plants each defect and requires the gate to refuse BY NAME —
a plant that dies as a generic failure proves nothing about the rule that
was supposed to catch it. The plants are restored before exit; no residue
in the tree.

Determinism: no clock, no random, no set iteration in anything asserted.
The only wall-clock use is the HTTP server's own socket, never rendered or
compared.

Requirements: playwright (`python3 -m pip install playwright`) and a
Chromium (`playwright install chromium`). The axe-core copy in
vendor/ is pinned by sha256 and checked before use.

Usage:
    python3 testing/design_gate.py             # build, serve, audit
    python3 testing/design_gate.py --self-test  # plants must die by name
    python3 testing/design_gate.py --dist DIR   # audit an existing tree
"""

import argparse
import json
import re
import shutil
import socket
import subprocess
import sys
import tempfile
import time
from urllib.parse import urlsplit
from pathlib import Path
from urllib.parse import quote

import gates_common
from gates_common import REPO_ROOT as REPO, sha256_file
AXE_PATH = Path(__file__).resolve().parent / "design_gate" / "vendor" / "axe.min.js"
AXE_SHA256 = "b511cd9dec01c76f4b2ad1723b66b6db37d4c2eb4ed199076e1829d9ee7b75e3"
SERVER = REPO / "site" / "serve" / "notthott_site_server.py"

# The five surfaces plus the item/quest pages the acceptance names.
ROUTES = [
    "/",
    "/search/",
    "/search/?q=th",
    "/search/?q=the",
    "/search/?q=zzzzzz",
    "/search/?q=thunder",
    "/ask/?q=zzzzzz",
    "/prove-it/",
    "/prove-it/items/",
    "/prove-it/ask/",
    "/prove-it/search/",
    "/item/100/",
    "/item/869/",
    "/quest/700/",
    # The npc page's two shapes: the full page (a six-column spawns table,
    # the widest thing the site renders) and the nameless, mostly-absent page.
    "/npc/1/",
    "/npc/6110000/",
]

# Pages that must also hold up on a phone. Checked in a separate
# `is_mobile` context, because a viewport-only context plays back the page
# at the requested width no matter what meta it carries — which is why a
# missing viewport tag (the NPC page laid out at 980px on a 390px phone)
# was invisible to every gate for months.
# Every fixture NPC shape, not just the two ROUTES names: the identity
# table's min-content differs per page (receipts, vendor rows, spawns), and
# the pre-fix 524px table shipped on three of these four (t_d376bd8b D3).
MOBILE_ROUTES = [
    "/item/100/",
    "/npc/1/",
    "/npc/2/",
    "/npc/214954/",
    "/npc/6110000/",
    "/zone/14/",
]

# Prove-It subpages with a scroll ladder that must be keyboard focusable.
LADDER_PAGES = ["/prove-it/items/", "/prove-it/ask/", "/prove-it/search/"]

# The recorded door definition. A door is a rendered page; an action is one
# click (or one click on the first result). Typing is not a click and is
# not used for depth: the depth bar is about navigation, not keystrokes.
PATHS = [
    # The masthead's Search/Ask anchors are gone — the omnibar owns search,
    # and the footer keeps the two doors. The recorded path follows the
    # surviving door (t_9bd162ea); an exact-name "Search" link no longer
    # exists on any page, and one that reappears is refused by page_gate's
    # shell-nav-links rule.
    {"name": "prove-it landing to search", "door": "/prove-it/",
     "actions": [{"link": "Search the KB"}], "expect": "/search/"},
    {"name": "prove-it landing to items", "door": "/prove-it/",
     "actions": [{"link": "Item claims"}], "expect": "/prove-it/items/"},
    {"name": "search to item", "door": "/search/?q=100",
     "actions": [{"first_result": True}], "expect": re.compile(r".*/item/100/$")},
    {"name": "prove-it landing to a claim", "door": "/prove-it/",
     "actions": [{"link": "Item claims"}, {"link": "Link to this claim"}],
     "expect": "/prove-it/items/"},
]


def fail(rule, detail):
    gates_common.fail("DESIGN_GATE", rule, detail)


def check_axe_asset():
    if not AXE_PATH.is_file():
        fail("design-gate-deps", f"missing vendored axe: {AXE_PATH}")
    got = sha256_file(AXE_PATH)
    if got != AXE_SHA256:
        fail("axe-pin", f"axe.min.js sha256 {got} != pinned {AXE_SHA256}")


def build_fixture(root):
    root.mkdir(parents=True, exist_ok=True)
    out = root / "kbroot"
    for cmd in (
        ["python3", "testing/fixtures/item-slice/make_kb.py", "--out", str(out)],
        ["python3", "testing/read_model_fixture.py", "--out", str(out)],
    ):
        proc = subprocess.run(cmd, cwd=REPO, capture_output=True, text=True)
        if proc.returncode != 0:
            fail("fixture-build", f"{' '.join(cmd)}: {proc.stderr.strip()}")
    model = out / "wow-sync/databases/recipes/wow-forever-db/wow_read.db"
    proc = subprocess.run(
        ["cargo", "run", "--quiet", "--locked", "--",
         "--read-model", str(model), "--out", str(root / "dist"),
         "--professions-map", str(REPO / "testing/fixtures/professions/SkillLine-fixture.csv")],
        cwd=REPO / "site/render", capture_output=True, text=True)
    if proc.returncode != 0:
        fail("render", proc.stderr.strip()[-2000:])
    return root / "dist"


def free_port():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def serve(root):
    port = free_port()
    proc = subprocess.Popen(
        [sys.executable, str(SERVER), "--root", str(root), "--port", str(port)],
        cwd=REPO, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)
    deadline = time.time() + 10
    while time.time() < deadline:
        try:
            import urllib.request
            urllib.request.urlopen(f"http://127.0.0.1:{port}/", timeout=1).read()
            return proc, port
        except Exception:
            time.sleep(0.1)
    proc.terminate()
    fail("serve", proc.stderr.read().decode()[-2000:])


def matched_item_name(dist):
    """A real fixture item name, so the ask answer is a real answer."""
    names = json.loads((dist / "item-names.json").read_text())
    # The join carries {name, quality, class, tier} per id (the character
    # page builds a coloured mention from it); the ask check only needs the
    # name. A bare string here would mean a build that predates the mention
    # component, so refuse it rather than guess.
    for _id, entry in names.items():
        name = entry.get("name") if isinstance(entry, dict) else None
        if re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9' ]{2,40}", name or ""):
            return name
    fail("fixture-names", "no usable item name in item-names.json")


def internal_links(page):
    return page.evaluate(
        """() => Array.from(document.querySelectorAll('a[href]'))
            .map(a => a.getAttribute('href'))
            .filter(h => h && h.startsWith('/') && !h.startsWith('//'))""")


class Audit:
    def __init__(self, base_url):
        from playwright.sync_api import sync_playwright
        self._pw = sync_playwright().start()
        self.browser = self._pw.chromium.launch()
        self.base = base_url
        self.ask_route = None

    def close(self):
        self.browser.close()
        self._pw.stop()

    def page(self, route_handler=None):
        ctx = self.browser.new_context(viewport={"width": 390, "height": 844})
        page = ctx.new_page()
        if route_handler is not None:
            page.route("**/ask/?q=zzzzzz", route_handler)
        elif self.ask_route is not None:
            page.route("**/ask/?q=zzzzzz", self.ask_route)
        errors = []
        page.on("pageerror", lambda e: errors.append(f"pageerror: {e}"))
        page.on("console", lambda m: errors.append(f"console: {m.text}")
                if m.type == "error" else None)
        page.errors = errors
        return ctx, page

    def mobile(self, path):
        """The phone bar: does the page lay out at the device width?

        A viewport-only context lays the page out at whatever width it was
        given, whatever the page's meta says — it cannot tell a page that
        declares `width=device-width` from one that declares nothing. The
        emulated phone is the only context where the difference shows, and
        the difference is the whole page zoomed out to a 980px desktop
        canvas, which is how the NPC pages shipped before the shell.
        """
        ctx = self.browser.new_context(
            viewport={"width": 390, "height": 844},
            is_mobile=True,
            has_touch=True,
            device_scale_factor=3,
        )
        failures = []
        try:
            page = ctx.new_page()
            resp = page.goto(self.base + path, wait_until="networkidle", timeout=15000)
            if resp is None or resp.status != 200:
                failures.append(("http-status", f"{path} -> {getattr(resp, 'status', None)}"))
                return failures
            width, scroll = page.evaluate(
                "() => [document.documentElement.clientWidth,"
                " document.documentElement.scrollWidth]")
            if width != 390:
                failures.append((
                    "mobile-layout-viewport",
                    f"{path}: an emulated 390px phone lays this page out at "
                    f"{width}px — the page declares no width=device-width "
                    f"viewport meta"))
            if scroll > width:
                failures.append((
                    "mobile-no-overflow",
                    f"{path}: the page scrolls sideways on a 390px phone "
                    f"(scrollWidth {scroll} > clientWidth {width}) — a table "
                    f"is not inside a .table-wrap scroll container"))
            # The container bar, not the document bar. A `.table-wrap` is
            # `overflow-x: auto`, so a table wider than the phone scrolls
            # INSIDE the wrap and the document still measures 390 — the
            # document check above cannot see it. That is exactly how the
            # NPC identity table shipped 524px wide inside a 366px shell on
            # three of four pages while this gate was green (t_d376bd8b D3).
            overflowing = page.evaluate(
                "() => Array.from(document.querySelectorAll('.table-wrap'))"
                ".filter(el => el.scrollWidth > el.clientWidth)"
                ".map(el => [el.getAttribute('aria-label') || '(no label)',"
                " el.clientWidth, el.scrollWidth])")
            if overflowing:
                failures.append((
                    "table-wrap-overflow",
                    f"{path}: a .table-wrap scrolls inside itself on a "
                    f"390px phone — [label, clientWidth, scrollWidth] "
                    f"{overflowing}"))
        finally:
            ctx.close()
        return failures

    def audit(self, path, expect=None, matched=None):
        """Return a list of (rule, detail) failures for one URL."""
        ctx, page = self.page()
        failures = []
        try:
            resp = page.goto(self.base + path, wait_until="networkidle", timeout=15000)
            if resp is None or resp.status != 200:
                failures.append(("http-status", f"{path} -> {getattr(resp, 'status', None)}"))
            page.wait_for_timeout(350)  # the fetch/update tick, not a clock
            if page.errors:
                failures.append(("page-error", "; ".join(page.errors[:3])))

            # axe-core, pinned copy, serious/critical only.
            page.add_script_tag(path=str(AXE_PATH))
            violations = page.evaluate("""async () => {
                const r = await axe.run(document, {resultTypes: ['violations']});
                return r.violations
                    .filter(v => v.impact === 'serious' || v.impact === 'critical')
                    .map(v => ({id: v.id, nodes: v.nodes.slice(0, 3).map(
                        n => n.target.join(' '))}));
            }""")
            for v in violations:
                failures.append(("axe-" + v["id"],
                                 f"{path}: {v['id']} on {v['nodes']}"))

            # The ladder: a scroll container is not a focus stop by default.
            if path in LADDER_PAGES:
                bad = page.evaluate("""() => Array.from(document.querySelectorAll('.table-wrap'))
                    .filter(el => !(el.hasAttribute('tabindex') && el.getAttribute('role')
                        && el.getAttribute('aria-label')))
                    .map(el => el.className)""")
                if bad:
                    failures.append(("table-wrap-focusable",
                                     f"{path}: unfocusable .table-wrap {bad}"))

            # /search/ wiring must run after the input exists.
            if path == "/search/":
                order = page.evaluate("""() => {
                    const q = document.getElementById('q');
                    const apps = Array.from(document.scripts)
                        .filter(s => s.textContent.includes('qInput.addEventListener'));
                    if (!q || !apps.length) return 'missing';
                    // An app copy ahead of the input is the original bug, including a
                    // duplicated head copy. PRECEDING here would mean the app
                    // follows the input; FOLLOWING is the bug.
                    return apps.some(s => s.compareDocumentPosition(q)
                        & Node.DOCUMENT_POSITION_FOLLOWING) ? 'before' : 'after';
                }""")
                if order != "after":
                    failures.append(("search-script-order",
                                     f"{path}: app script {order} the #q input"))

            links = internal_links(page)
            body = page.locator("body").inner_text()

            if expect == "prompt":
                if not page.locator("#q").count() or not page.locator("#chips").count():
                    failures.append(("search-prompt", f"{path}: no query input/chips"))
            elif expect == "results":
                text = page.locator("#results").inner_text()
                if not re.search(r"\b\d+ matches?\b", text) and \
                        not re.search(r"\b\d+ match for\b", text):
                    failures.append(("search-results", f"{path}: no result count: {text[:120]!r}"))
                if "0 matches" in text:
                    failures.append(("search-results", f"{path}: zero results for a matching query"))
                term = path.split("q=")[-1] if "q=" in path else ""
                chips = page.locator("#chips").inner_text() or ""
                # The chips row carries a remove control; the term itself is
                # what the results heading echoes. The ask-eval owns the
                # strict parseQuery-vs-chips parity; this gate only needs the
                # query reflected on the page.
                if term and term.lower() not in (chips + " " + body).lower():
                    failures.append(("search-chips", f"{path}: chips do not carry {term!r}"))
            elif expect == "zero":
                if "not in the KB" not in body:
                    failures.append(("search-zero-qualified",
                                     f"{path}: zero state is not a full-index absence"))
                if not links:
                    failures.append(("refusal-next-step",
                                     f"{path}: zero state has no actionable next step"))
            elif expect == "floor":
                if "At least 3 characters" not in body:
                    failures.append(("search-floor",
                                     f"{path}: floor state missing: {body[:160]!r}"))
                if not links:
                    failures.append(("refusal-next-step",
                                     f"{path}: floor has no next step"))
            elif expect == "menu":
                kind = page.get_attribute("main", "data-ask-kind")
                if kind != "menu":
                    failures.append(("ask-state", f"{path}: data-ask-kind={kind!r}"))
                if not links:
                    failures.append(("refusal-next-step",
                                     f"{path}: menu has no actionable next step"))
            elif expect == "answer":
                kind = page.get_attribute("main", "data-ask-kind")
                route = page.get_attribute("main", "data-ask-route") or ""
                if kind != "answer" or not re.match(r"^/(item|quest|spell)/\d+/$", route):
                    failures.append(("ask-answer",
                                     f"{path}: kind={kind!r} route={route!r}"))
                elif route not in links:
                    failures.append(("ask-answer-link",
                                     f"{path}: no link to the answer route {route}"))
            elif expect == "any":
                if not re.search(r"\b\d+ matches?\b", body) and "not in the KB" not in body:
                    failures.append(("search-state",
                                     f"{path}: no rendered result or qualified zero"))
                if "not in the KB" in body and not links:
                    failures.append(("refusal-next-step",
                                     f"{path}: zero state has no next step"))

            # The '/' contract on /ask/ (t_a008caf4): the route is
            # server-rendered, so the static-tree scan cannot see it. Focus
            # is put on BODY first — the visitor's state on arrival — then
            # one real '/' keystroke must land in the ask input. The page's
            # only way to pass is to serve the pinned /js/omnibar.js.
            if path.startswith("/ask/"):
                page.evaluate(
                    "() => { const el = document.activeElement;"
                    " if (el && el.blur) el.blur(); }")
                page.keyboard.press("/")
                focused = page.evaluate(
                    "() => { const el = document.activeElement;"
                    " return el ? (el.id || el.tagName) : null; }")
                if focused != "omnibar":
                    failures.append((
                        "ask-slash-focus",
                        f"{path}: pressing '/' left focus on {focused!r}, "
                        f"expected the ask input — the server-rendered "
                        f"route must carry the pinned /js/omnibar.js"))
            return failures
        finally:
            ctx.close()


def run_paths(audit):
    failures = []
    for spec in PATHS:
        depth = len(spec["actions"])
        if depth > 2:
            failures.append(("click-depth", f"{spec['name']}: depth {depth} > 2"))
            continue
        ctx, page = audit.page()
        try:
            page.goto(audit.base + spec["door"], wait_until="networkidle", timeout=15000)
            page.wait_for_timeout(250)
            landed = True
            for action in spec["actions"]:
                try:
                    if "link" in action:
                        page.get_by_role("link", name=action["link"],
                                        exact=True).first.click(timeout=5000)
                    elif "first_result" in action:
                        loc = page.locator("#results a").first
                        if loc.count() == 0:
                            failures.append(("click-depth", f"{spec['name']}: no result link"))
                            landed = False
                            break
                        loc.click(timeout=5000)
                    else:
                        failures.append(("click-depth", f"{spec['name']}: unknown action"))
                        landed = False
                        break
                except Exception as exc:
                    # A dead link or a hung click is a click-depth failure:
                    # the path must land, and it did not.
                    failures.append(("click-depth",
                                     f"{spec['name']}: action did not land: {exc}"[:300]))
                    landed = False
                    break
            if landed:
                path = urlsplit(page.url).path
                if not path.endswith("/"):
                    path += "/"
                expect = spec["expect"]
                ok = path == expect if isinstance(expect, str) else bool(expect.match(path))
                if not ok:
                    failures.append(("click-depth",
                                     f"{spec['name']}: landed {path}, expected {expect}"))
        finally:
            ctx.close()
    return failures


def mutate_copy(dist, tmp):
    copy = tmp / "dist"
    shutil.copytree(dist, copy)
    return copy


def strip_cell_wrap(copy):
    """A plant that re-widens a table has to beat both halves of the wrap
    fix. The inline `style="overflow-wrap:anywhere"` the table carries is
    one half; the other is design.css's blanket cell rule
    `td, .shell-main p, .shell-main li { overflow-wrap: anywhere; }`, which
    wraps every table cell from the shared stylesheet and would silently
    re-wrap a token the plant just un-wrapped. Strip the rule from the
    served stylesheet so the pre-fix token is unbreakable again."""
    css = copy / "css" / "site.css"
    raw = css.read_text()
    new, n = re.subn(
        r"td, \.shell-main p, \.shell-main li \{ overflow-wrap: anywhere; \}\n",
        "", raw, count=1)
    if n != 1:
        fail("plant", "css/site.css carries no td wrap rule to strip")
    css.write_text(new)
    return copy


def plant_search_order(dist, tmp):
    """Add the /search/ app script to <head>: the original bug, duplicated
    so the order check sees the head copy before the input while the page
    still throws."""
    copy = mutate_copy(dist, tmp)
    page = copy / "search/index.html"
    raw = page.read_text()
    m = re.search(r"<script>(?:(?!</script>).)*?qInput\.addEventListener.*?(?:</script>)",
                  raw, re.S)
    if not m:
        fail("plant", "search app script not found for the plant")
    script = m.group(0)
    raw = raw.replace("</head>", script + "</head>", 1)
    page.write_text(raw)
    return copy


def plant_landing_css(dist, tmp):
    copy = mutate_copy(dist, tmp)
    page = copy / "index.html"
    raw = page.read_text()
    # The landing page's hint is styled by `body.night .hint` in the shared
    # stylesheet; a bare `.hint` rule injected here loses on specificity
    # (0,1,0 vs 0,2,1), so the planted low-contrast colour never wins and
    # axe stays silent. Match the real selector and let source order — the
    # injected style sits after the stylesheet link — break the tie.
    page.write_text(raw.replace(
        "</head>", "<style>body.night .hint { color: #6b7186; }</style></head>", 1))
    return copy


def plant_ladder(dist, tmp):
    copy = mutate_copy(dist, tmp)
    page = copy / "prove-it/items/index.html"
    raw = page.read_text()
    new, n = re.subn(r'(<div class="table-wrap"[^>]*?)tabindex="0"', r"\1", raw, count=1)
    if n != 1:
        fail("plant", "table-wrap tabindex not found for the plant")
    page.write_text(new)
    return copy


def plant_click_path(dist, tmp):
    copy = mutate_copy(dist, tmp)
    page = copy / "prove-it/index.html"
    raw = page.read_text()
    new, n = re.subn(r'href="(/prove-it/items/)"[^>]*>\s*Item claims',
                    'href="/prove-it/nope/">Item claims', raw, count=1)
    if n != 1:
        fail("plant", "Prove-It Item claims link not found for the plant")
    page.write_text(new)
    return copy


def plant_page_error(dist, tmp):
    copy = mutate_copy(dist, tmp)
    page = copy / "index.html"
    raw = page.read_text()
    page.write_text(raw.replace("</head>",
                               "<script>window.__boom = null; __boom.x;</script></head>", 1))
    return copy


def plant_npc_viewport(dist, tmp):
    """The pre-shell head: no viewport meta. axe cannot see this — its
    meta-viewport rule only fires on a *present* meta that blocks zoom, so
    an absent one is silent; the emulated phone is the only context that
    sees the 980px desktop canvas it produces."""
    copy = mutate_copy(dist, tmp)
    page = copy / "npc/1/index.html"
    raw = page.read_text()
    meta = '<meta name="viewport" content="width=device-width, initial-scale=1">\n'
    if meta not in raw:
        fail("plant", "npc/1 carries no viewport meta to strip")
    page.write_text(raw.replace(meta, "", 1))
    return copy


def plant_npc_table_overflow(dist, tmp):
    """The wide table with no scroll container — the pre-fix shape: the
    `.table-wrap` wrappers gone AND the long-token rules gone, so the
    identity table's 64-char sha256 puts its natural 524px width back into
    the document on a phone. Unwrapping alone stopped widening the page
    once the identity table learned to break its own tokens from the shared
    stylesheet, so the plant has to strip the inline rule, the stylesheet's
    `td` rule, and the wrapper to stay a plant."""
    copy = mutate_copy(dist, tmp)
    page = copy / "npc/1/index.html"
    raw = page.read_text()
    new, n = re.subn(r'<div class="table-wrap"[^>]*>', "<div>", raw)
    if n < 1:
        fail("plant", "npc/1 carries no .table-wrap to unwrap")
    new, n = re.subn(r' style="overflow-wrap:anywhere"', "", new)
    if n < 1:
        fail("plant", "npc/1 carries no overflow-wrap rule to strip")
    page.write_text(new)
    strip_cell_wrap(copy)
    return copy


def plant_npc_table_wrap_overflow(dist, tmp):
    """A table wider than the .table-wrap it sits in — the pre-fix NPC
    markup. The document stays 390 (the wrap absorbs the width with its own
    scrollbar), so only the container-level rule can see it. Stripping the
    tbody's inline wrap is not enough: design.css's `td` rule still wraps
    every cell, so the stylesheet rule comes out of the served copy too."""
    copy = mutate_copy(dist, tmp)
    page = copy / "npc/1/index.html"
    raw = page.read_text()
    new, n = re.subn(r'<tbody style="overflow-wrap:anywhere">', "<tbody>", raw)
    if n < 1:
        fail("plant", "npc/1 carries no overflow-wrapped tbody to strip")
    page.write_text(new)
    strip_cell_wrap(copy)
    return copy


def strip_links(html):
    return re.sub(r"<a\b[^>]*>", "<a>", html)


def plant_mark_hex(dist, tmp):
    """Shipped D1: the night mark rule regains its hardcoded accent blue,
    which beats the parent's q-* class by specificity."""
    copy = mutate_copy(dist, tmp)
    css = copy / "css" / "site.css"
    raw = css.read_text()
    new, n = re.subn(
        r"(body\.night #suggest li mark, body\.night ul\.results li mark "
        r"\{ background: none; color: )inherit(; font-weight: 600; \})",
        r"\g<1>#7c8cf8\g<2>", raw, count=1)
    if n != 1:
        fail("plant", "css/site.css carries no inheriting night mark rule")
    css.write_text(new)
    return copy


def check_mark_colours(audit):
    """D1 in the browser: the substring a visitor typed is the same colour
    as the rest of the name. `getComputedStyle(mark)` is compared to the
    parent `.name.q-*` span's computed colour, so no hex is copied into the
    gate and an owner §8 ruling can move the palette freely. The `<mark>`
    must also carry that span's tier class — the mechanism, not just the
    resulting pixels."""
    failures = []
    for query in ("item", "Filler Item 100"):
        ctx, page = audit.page()
        try:
            page.goto(audit.base + "/", wait_until="networkidle", timeout=15000)
            page.wait_for_timeout(350)
            page.fill("#omnibar", query)
            page.wait_for_timeout(350)
            rows = page.evaluate(
                """() => Array.from(document.querySelectorAll('#suggest li mark'))
                    .map(m => ({cls: m.className, parent: m.parentElement.className,
                                mark: getComputedStyle(m).color,
                                name: getComputedStyle(m.parentElement).color}))""")
            if not rows:
                failures.append((
                    "search-quality-mark",
                    f"typing {query!r} into the omnibar produced no <mark> on "
                    "the landing — a typed match cannot be graded"))
                continue
            tiered = [r for r in rows if re.search(r"\bq-[a-z]+\b", r["parent"])]
            if not tiered:
                failures.append((
                    "search-quality-mark",
                    f"typing {query!r} produced no <mark> inside a tier-classed "
                    "name span — the quality colour is unmeasurable"))
            for r in rows:
                q = re.search(r"\bq-[a-z]+\b", r["parent"])
                if q and r["cls"] != q.group(0):
                    failures.append((
                        "search-quality-mark",
                        f"typing {query!r}: <mark> carries {r['cls']!r}, its "
                        f"name span carries {q.group(0)!r} — the match does not "
                        "derive its colour from the row's tier class"))
                if r["mark"] != r["name"]:
                    failures.append((
                        "search-quality-mark",
                        f"typing {query!r}: <mark> computes to {r['mark']}, its "
                        f"name span to {r['name']} ({r['parent']}) — the part "
                        "you typed is not the item's quality colour"))
        finally:
            ctx.close()
    return failures


def self_test(clean):
    """Every plant must die by the rule that exists to catch it."""
    check_specs = [
        ("search-script-order", "search-script-order",
         lambda tmp: plant_search_order(clean, tmp),
         lambda a: a.audit("/search/", "prompt")),
        ("axe-color-contrast", "axe-color-contrast",
         lambda tmp: plant_landing_css(clean, tmp),
         lambda a: a.audit("/")),
        # D1's browser half: the shipped accent-blue rule must die by name
        # on a real getComputedStyle(mark) comparison, not just a CSS lint.
        ("search-quality-mark", "search-quality-mark",
         lambda tmp: plant_mark_hex(clean, tmp),
         lambda a: check_mark_colours(a)),
        ("table-wrap-focusable", "table-wrap-focusable",
         lambda tmp: plant_ladder(clean, tmp),
         lambda a: a.audit("/prove-it/items/")),
        ("click-depth", "click-depth",
         lambda tmp: plant_click_path(clean, tmp),
         lambda a: run_paths(a)),
        ("page-error", "page-error",
         lambda tmp: plant_page_error(clean, tmp),
         lambda a: a.audit("/")),
        # The phone bar (t_aae33b29): the two ways a page stops laying out at
        # the device width, neither of which the desktop-width audit or axe
        # can see.
        ("mobile-layout-viewport", "mobile-layout-viewport",
         lambda tmp: plant_npc_viewport(clean, tmp),
         lambda a: a.mobile("/npc/1/")),
        ("mobile-no-overflow", "mobile-no-overflow",
         lambda tmp: plant_npc_table_overflow(clean, tmp),
         lambda a: a.mobile("/npc/1/")),
        # The container bar: a table that overflows its own .table-wrap
        # without widening the document. The plant is the pre-fix markup —
        # the same bytes that shipped on three of four NPC pages.
        ("table-wrap-overflow", "table-wrap-overflow",
         lambda tmp: plant_npc_table_wrap_overflow(clean, tmp),
         lambda a: a.mobile("/npc/1/")),
    ]
    plants = 0
    wrong = []
    for name, expected, plant, run in check_specs:
        with tempfile.TemporaryDirectory(prefix="design-gate-plant-") as tmp:
            root = plant(Path(tmp))
            proc, port = serve(root)
            try:
                audit = Audit(f"http://127.0.0.1:{port}")
                try:
                    failures = run(audit)
                finally:
                    audit.close()
            finally:
                proc.terminate()
            rules = {rule for rule, _ in failures}
            if expected not in rules:
                # Every plant runs even when one dies wrong: the pre-existing
                # axe-color-contrast red sits third in this list, and an
                # early exit on it hid every plant after it (including the
                # table-wrap-overflow plant this rule exists to prove).
                print(f"  FAIL planted {name}: died as "
                      f"{sorted(rules) or 'nothing'}, expected {expected}")
                wrong.append(name)
                continue
            print(f"  planted {name}: refused by name ({expected})")
            plants += 1

    # The dynamic /ask/ menu: strip the anchors and the next-step rule must
    # catch it, because the menu is server-rendered, not a static file.
    with tempfile.TemporaryDirectory(prefix="design-gate-ask-") as tmp:
        proc, port = serve(clean)
        try:
            audit = Audit(f"http://127.0.0.1:{port}")
            probe = audit.browser.new_page()
            response = probe.request.get(f"http://127.0.0.1:{port}/ask/?q=zzzzzz")
            original = response.text()
            probe.close()
            audit.ask_route = lambda route: route.fulfill(
                body=strip_links(original),
                content_type="text/html")
            try:
                failures = audit.audit("/ask/?q=zzzzzz", "menu")
            finally:
                audit.close()
        finally:
            proc.terminate()
        if "refusal-next-step" not in {r for r, _ in failures}:
            print("  FAIL planted refusal-next-step: died as "
                  f"{sorted({r for r, _ in failures})}")
            wrong.append("refusal-next-step")
        else:
            print("  planted refusal-next-step: refused by name (refusal-next-step)")
            plants += 1

    # The '/' contract on /ask/ (t_a008caf4): strip the pinned asset from
    # the served ask page — the shape the route shipped with before this
    # fix — and the focus rule must catch it, not pass on the page's markup.
    with tempfile.TemporaryDirectory(prefix="design-gate-ask-slash-") as tmp:
        proc, port = serve(clean)
        try:
            audit = Audit(f"http://127.0.0.1:{port}")
            probe = audit.browser.new_page()
            response = probe.request.get(f"http://127.0.0.1:{port}/ask/?q=zzzzzz")
            original = response.text()
            probe.close()
            audit.ask_route = lambda route: route.fulfill(
                body=re.sub(r'<script src="/js/omnibar\.js\?v=[0-9a-f]+"></script>\n?',
                            "", original),
                content_type="text/html")
            try:
                failures = audit.audit("/ask/?q=zzzzzz", "menu")
            finally:
                audit.close()
        finally:
            proc.terminate()
        if "ask-slash-focus" not in {r for r, _ in failures}:
            print("  FAIL planted ask-slash-focus: died as "
                  f"{sorted({r for r, _ in failures})}")
            wrong.append("ask-slash-focus")
        else:
            print("  planted ask-slash-focus: refused by name (ask-slash-focus)")
            plants += 1

    if wrong:
        fail("self-test",
             f"{len(wrong)} plant(s) died as the wrong rule: {wrong}")
    print(f"DESIGN_GATE self-test: {plants} plants died by name")
    return plants


def main():
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--dist", type=Path, help="audit an existing rendered tree")
    ap.add_argument("--self-test", action="store_true", help="plants must die by name")
    args = ap.parse_args()

    check_axe_asset()
    try:
        import playwright  # noqa: F401
    except ImportError:
        fail("design-gate-deps",
             "playwright not installed: python3 -m pip install playwright "
             "and playwright install chromium")

    tmp = Path(tempfile.mkdtemp(prefix="design-gate-"))
    clean = None
    proc = None
    try:
        if args.dist:
            clean = args.dist.resolve()
        else:
            clean = build_fixture(tmp)
        proc, port = serve(clean)
        if args.self_test:
            self_test(clean)
        else:
            audit = Audit(f"http://127.0.0.1:{port}")
            try:
                failures = []
                for route in ROUTES:
                    expect = None
                    if route == "/search/":
                        expect = "prompt"
                    elif route == "/search/?q=th":
                        expect = "floor"
                    elif route == "/search/?q=zzzzzz":
                        expect = "zero"
                    elif route == "/search/?q=thunder":
                        expect = "any"
                    elif route == "/ask/?q=zzzzzz":
                        expect = "menu"
                    elif route == "/ask/?q=" + quote(matched_item_name(clean)) + " quest page":
                        expect = "answer"
                    failures.extend(audit.audit(route, expect))
                for route in MOBILE_ROUTES:
                    failures.extend(audit.mobile(route))
                failures.extend(run_paths(audit))
                failures.extend(check_mark_colours(audit))
                if failures:
                    for rule, detail in failures:
                        print(f"  FAIL {rule}: {detail}")
                    fail("assertions", f"{len(failures)} check(s) failed")
                print(f"DESIGN_GATE OK {len(ROUTES)} routes zero serious/critical, "
                      f"zero page errors, states/next-steps/ladder/order clean, "
                      f"{len(MOBILE_ROUTES)} routes lay out at 390px on an "
                      f"emulated phone, "
                      f"{len(PATHS)} click paths <= 2")
            finally:
                audit.close()
    finally:
        if proc is not None:
            proc.terminate()
        shutil.rmtree(tmp, ignore_errors=True)


if __name__ == "__main__":
    main()