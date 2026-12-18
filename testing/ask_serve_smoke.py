#!/usr/bin/env python3
"""The /ask/ dispatch route's HTTP smoke (ask-engine card 3, t_2f163c7d).

Launches the strict site server over a freshly rendered fixture tree and
fires the acceptance at it over real HTTP:

- landing    : GET /ask/ (and bare /ask) renders the ask page with the
               shipped-rows menu — 200 HTML.
- answer     : a shipped item probe resolves to its concrete page link.
- refusal    : an unmatched-but-templated probe renders the named
               full-rule refusal (missing input + declared route).
- menu       : text no template matches renders the menu (no guess).
- override   : a follow-up URL with a slot override re-runs the last
               intent with the overridden slot; its rendered route equals
               the fresh equivalent's.
- static     : the strict contract is untouched — /item/ bare is 404,
               /item/100/ is 200, POST is 405.
- keyboard   : /ask/ and /ask/?q= carry the hash-pinned /js/omnibar.js,
               the asset that focuses the bar on '/', served as JS.
- refusal-shape: a named refusal declares its route shape with no empty
               `=<slot>` field — every declared placeholder is filled or
               left NAMED as a {slot}, and the unfilled slot is named as
               missing input. No half-formed "It would live at" URL.
- determinism: three GETs of the same URL return byte-identical bodies.
- menu-shape : the "What the site answers today" list names each shipped
               capability (a shipped CAPABILITIES.md row with a route) exactly
               once — no duplicate (capability, route) pairs — on the landing
               and on an unmatched-text menu. Re-derived from the engine's
               ROUTE_TABLE by path, never a snapshot of the menu.
- answer-links: GET every real path href in an ask page over HTTP and
              refuse on any 404, and refuse on any href still carrying an
              unfilled template field (<id>/%3Cid%3E/{slot}); the recipe and
              quest template-pattern probes must give an honest named
              absence, never a dead /spell/<id>/ or /quest/<id>/ link.

The renderer + gates prove the bytes; this proves the route. No clock, no
random, no set iteration in anything asserted. CI wiring is card 4's
scope; this runs in the tender's serve battery and locally.
"""

import html
import hashlib
import http.client
import importlib.util
import json
import re
import socket
import subprocess
import sys
import tempfile
import time
from pathlib import Path

import gates_common
from gates_common import REPO_ROOT as REPO
SERVER = REPO / "site/serve/notthott_site_server.py"

# One rendered menu row: <li>{capability} — <code>{route}</code></li>.
# Both cells are html.escape'd, so neither holds a literal '<'.
MENU_ROW_RE = re.compile(r"<li>([^<]*?) — <code>([^<]*?)</code></li>")


def fail(rule, detail):
    gates_common.fail("ASK_SERVE_SMOKE", rule, detail)


def free_port():
    """An ephemeral localhost port — test scaffolding, never rendered."""
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def render_fixture(root: Path) -> Path:
    """The fixture tree, built and rendered exactly as the page gate does."""
    out = root / "kbroot"
    for cmd in (
        ["python3", "testing/fixtures/item-slice/make_kb.py", "--out", str(out)],
        ["python3", "testing/read_model_fixture.py", "--out", str(out)],
    ):
        proc = subprocess.run(cmd, cwd=REPO, capture_output=True, text=True)
        if proc.returncode != 0:
            fail("fixture-build", f"{' '.join(cmd)}: {proc.stderr.strip()}")
    model = out / "wow-sync/databases/recipes/wow-forever-db/wow_read.db"
    dist = root / "dist"
    proc = subprocess.run(
        ["cargo", "run", "--quiet", "--locked", "--",
         "--read-model", str(model), "--out", str(dist)],
        cwd=REPO / "site/render", capture_output=True, text=True)
    if proc.returncode != 0:
        fail("fixture-render", proc.stderr.strip())
    if not (dist / "search.json").is_file():
        fail("fixture-render", "the renderer wrote no search.json")
    return dist


def get(conn, path, method="GET"):
    conn.request(method, path)
    resp = conn.getresponse()
    body = resp.read()
    return resp.status, dict(resp.getheaders()), body


def attr(body: bytes, name: str) -> str:
    match = re.search(rf'data-ask-{name}="([^"]*)"', body.decode("utf-8"))
    if match is None:
        fail("shape", f"data-ask-{name} absent from the /ask/ page")
    # the attribute as the DOM would parse it (entities unescaped)
    return html.unescape(match.group(1))


def menu_pairs(body):
    """The rendered menu's (capability, route) rows, HTML entities undone."""
    return [(html.unescape(cap), html.unescape(route))
            for cap, route in MENU_ROW_RE.findall(body.decode("utf-8"))]


def expected_menu_pairs():
    """The distinct shipped (capability, route) pairs from the engine register.

    Re-derived from the tree's own ROUTE_TABLE by path (the engine is not a
    package). The cap-drift boot check proves these are shipped
    CAPABILITIES.md rows; the menu-shape rule is that the rendered menu names
    exactly this set, once each — never once per intent.
    """
    spec = importlib.util.spec_from_file_location(
        "ask_engine_menu_shape", REPO / "site/ask/engine.py")
    assert spec is not None and spec.loader is not None  # the engine ships in this tree
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    pairs = []
    seen = set()
    for capability, pattern, shipped, _missing in module.ROUTE_TABLE.values():
        if shipped and capability is not None and (capability, pattern) not in seen:
            seen.add((capability, pattern))
            pairs.append((capability, pattern))
    return pairs


def check_menu_shape(body, label):
    """Each shipped capability appears once in the rendered menu, no dupes."""
    rows = menu_pairs(body)
    if not rows:
        fail("menu-shape", f"{label}: the rendered menu has no <li> rows")
    if len(rows) != len(set(rows)):
        dups = sorted({r for r in rows if rows.count(r) > 1})
        fail("menu-shape",
             f"{label}: duplicate (capability, route) rows in the menu: {dups}")
    want = expected_menu_pairs()
    if set(rows) != set(want):
        fail("menu-shape",
             f"{label}: menu pairs {sorted(rows)} do not equal the shipped "
             f"capabilities {sorted(want)}")


def hrefs(body: bytes):
    """Every href on an /ask/ page, as the DOM would parse it."""
    return [html.unescape(h) for h in
            re.findall(r'href="([^"]*)"', body.decode("utf-8"))]


# Unfilled template fields: /<id>/ as <id> or %3Cid%3E, or a {slot} as
# {..}/%7B..%7D. A rendered href carrying one names a pattern, not a page.
_PLACEHOLDER = re.compile(r"<[^>]*>|\{[^}]*\}|%3C|%3E|%7B|%7D", re.I)


def check_links(conn, body: bytes, where: str):
    """GET every real path href in one /ask/ page over HTTP; refuse on any
    404 (or non-200) and on any href that still carries a template field.

    The check that would have caught the /spell/<id>/ and /quest/<id>/
    dead links: it FOLLOWS the answer's own link instead of trusting the
    markup, so a plausible answer dressed with a 404 dies by name.
    """
    for h in hrefs(body):
        if not h.startswith("/"):
            continue  # the data: favicon and any external URI aren't pages
        if _PLACEHOLDER.search(h):
            fail("answer-link-placeholder",
                 f"{where}: rendered href carries an unfilled template "
                 f"placeholder: {h!r}")
        status, _h, _b = get(conn, h)
        if status != 200:
            fail("answer-link-live",
                 f"{where}: the /ask/ link {h!r} answered {status} "
                 f"(a link that does not resolve is a lie)")


# A declared refusal route is honest: every {slot} placeholder is either
# filled with a value or left NAMED as a {slot}; an empty `=<slot>` field
# (the /route?level=30&faction= half-formed URL) is a lie about a
# destination. The check that would have caught it reads the rendered
# "It would live at" code element, not a constant.
_EMPTY_FIELD = re.compile(r"=(?:&|$)")


def check_refusal_shape(body: bytes, where: str):
    """A refusal declares its route shape with no empty field, shows the
    same route it marks on <main>, and names every unfilled slot as missing
    input. Class-level over the rendered bytes, not one probe's constant."""
    page = body.decode("utf-8")
    route = attr(body, "route")
    shown = re.search(r"It would live at <code>(.*?)</code>", page)
    if shown is None:
        fail("refusal-shape", f"{where}: refusal does not declare a route")
    declared = html.unescape(shown.group(1))
    if declared != route:
        fail("refusal-shape",
             f"{where}: shown route {declared!r} != data-ask-route {route!r}")
    if _EMPTY_FIELD.search(route):
        fail("refusal-shape",
             f"{where}: refusal route has an empty field tail "
             f"(a half-formed URL): {route!r}")
    for slot in re.findall(r"\{(\w+)\}", route):
        if not re.search(rf"\b{re.escape(slot)}\b", page):
            fail("refusal-shape",
                 f"{where}: unfilled {{{slot}}} slot is not named as "
                 "missing input in the refusal")
    if "Not built yet" not in page:
        fail("refusal", f"{where}: refusal does not name the missing input")


def main():
    port = free_port()
    with tempfile.TemporaryDirectory() as tmp:
        dist = render_fixture(Path(tmp))
        server = subprocess.Popen(
            [sys.executable, str(SERVER), "--root", str(dist),
             "--bind", "127.0.0.1", "--port", str(port)],
            cwd=REPO, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        try:
            run_probes(port, server)
        finally:
            server.terminate()
            server.wait(timeout=10)


def run_probes(port, server):
    # --- the strict register loads before the socket does -------------------
    # The boot path is the finding: the server loads the engine at startup
    # and aborts on cap-drift, so a head where CAPABILITIES.md says a
    # capability is shipped but the engine register says not-yet never
    # comes up. Check it by name, not by hoping the first probe notices.
    boot = subprocess.run(
        [sys.executable, "-c",
         "import sys; sys.path.insert(0, 'site/ask'); "
         "import engine; engine.load_engine(); print('engine ok')"],
        cwd=REPO, capture_output=True, text=True)
    if boot.returncode != 0:
        fail("cap-drift",
             f"the ask engine did not load (CAPABILITIES.md vs the register): "
             f"{boot.stderr.strip()[:400]}")

    conn = http.client.HTTPConnection("127.0.0.1", port, timeout=10)
    for _ in range(50):
        try:
            conn.connect()
            break
        except OSError:
            if server.poll() is not None:
                fail("startup", "the server exited before accepting")
            time.sleep(0.1)
    else:
        fail("startup", "the server never accepted a connection")

    # --- static contract untouched ------------------------------------
    status, _h, _b = get(conn, "/item/")
    if status != 404:
        fail("static", f"/item/ bare answered {status}, expected 404")
    status, headers, _b = get(conn, "/item/100/")
    if status != 200:
        fail("static", f"/item/100/ answered {status}, expected 200")
    status, headers, _b = get(conn, "/", method="POST")
    if status != 405:
        fail("static", f"POST / answered {status}, expected 405")

    # --- the landing (no q) -------------------------------------------
    status, headers, body = get(conn, "/ask/")
    if status != 200 or "text/html" not in headers.get("Content-Type", ""):
        fail("landing", f"GET /ask/ answered {status} {headers.get('Content-Type')}")
    if attr(body, "kind") != "landing":
        fail("landing", f"kind is {attr(body, 'kind')!r}, expected 'landing'")
    if "item page" not in body.decode("utf-8"):
        fail("landing", "the menu does not list the shipped rows")
    check_menu_shape(body, "landing")
    status, _h, body_bare = get(conn, "/ask")
    if status != 200 or attr(body_bare, "kind") != "landing":
        fail("landing", "bare /ask is not the same answer as /ask/")
    check_menu_shape(body_bare, "bare /ask landing")

    # --- the ask surface has its own pinned sheet, no inline <style> ------
    # Same discipline as site.css (size_gate): zero inline <style> and the
    # link names the exact bytes served. The /ask/ page is server-rendered,
    # so the static-tree scan can't see it — this asserts the dynamic route.
    if re.search(r"<style\b", body.decode("utf-8"), re.I):
        fail("ask-inline-style", "the /ask/ page carries an inline <style>")
    status, ask_h, ask_body = get(conn, "/css/ask.css")
    if status != 200:
        fail("ask-css", f"GET /css/ask.css answered {status}")
    if "text/css" not in ask_h.get("Content-Type", ""):
        fail("ask-css", f"ask.css served as {ask_h.get('Content-Type')!r}")
    want = hashlib.sha256(ask_body).hexdigest()[:16]
    if f'/css/ask.css?v={want}' not in body.decode("utf-8"):
        fail("ask-css-link",
             "the /ask/ page links /css/ask.css but not with the pin that "
             "names the served bytes — a hash-pinned link that names no "
             "real bytes is a stale promise")

    # --- the keyboard asset, hash-pinned, on the route itself -----------
    # '/' must focus the ask input here exactly as on every shell page. The
    # route is server-rendered, so the static-tree scan cannot see it: the
    # page must carry the shell's one script, pinned to the bytes served.
    status, js_h, js_body = get(conn, "/js/omnibar.js")
    if status != 200:
        fail("ask-omnibar",
             f"GET /js/omnibar.js answered {status} — the /ask/ page's "
             "keyboard contract ('/' focuses the bar) is dead without it")
    if "text/javascript" not in js_h.get("Content-Type", ""):
        fail("ask-omnibar",
             f"/js/omnibar.js served as {js_h.get('Content-Type')!r}, "
             "expected text/javascript")
    js_want = hashlib.sha256(js_body).hexdigest()[:16]
    omnibar_tag = f'<script src="/js/omnibar.js?v={js_want}"></script>'
    if omnibar_tag not in body.decode("utf-8"):
        fail("ask-omnibar-link",
             "the /ask/ page carries no hash-pinned /js/omnibar.js — every "
             "other route focuses the bar on '/', and this one would not")

    # --- a shipped item probe resolves to its page ---------------------
    q = "Filler Item 100 quest page two versions"
    status, _h, body = get(conn, f"/ask/?q={q.replace(' ', '%20')}")
    if status != 200:
        fail("answer", f"the item probe answered {status}")
    if omnibar_tag not in body.decode("utf-8"):
        fail("ask-omnibar-link",
             "the answering /ask/?q= page carries no hash-pinned "
             "/js/omnibar.js — pressing '/' there focuses nothing")
    if attr(body, "kind") != "answer":
        fail("answer", f"kind is {attr(body, 'kind')!r}, expected 'answer'")
    route = attr(body, "route")
    if route != "/item/100/":
        fail("answer", f"route is {route!r}, expected '/item/100/'")
    if 'href="/item/100/"' not in body.decode("utf-8"):
        fail("answer", "the answer does not link its page")
    # the linked page really serves
    status, _h, _b = get(conn, route)
    if status != 200:
        fail("answer", f"the answer's link {route} answered {status}")

    # --- templated probes with no capability: the named refusal --------
    # The refusal-shape gate is class-level: it reads the rendered "It
    # would live at" <code> and refuses any empty `=<slot>` field, so the
    # old gate that ASSERTED the half-formed /route?level=&faction= route
    # (thereby blessing this defect) is gone.
    status, _h, body = get(conn, "/ask/?q=where%20to%20go")
    if status != 200:
        fail("refusal", f"the route probe answered {status}")
    if attr(body, "kind") != "refuse_missing":
        fail("refusal", f"kind is {attr(body, 'kind')!r}, expected 'refuse_missing'")
    check_refusal_shape(body, "/ask/?q=where%20to%20go")
    for url in ("/ask/?q=where%20do%20i%20go%20at%2030%20to%20quest",
                "/ask/?q=stuck%20at%2040%20no%20clue%20where%20to%20go"):
        status, _h, body = get(conn, url)
        if status != 200:
            fail("refusal", f"{url} answered {status}")
        check_refusal_shape(body, url)
    # slot overrides fill the slot: no empty field, no unfilled placeholder
    status, _h, body = get(
        conn, "/ask/?q=where%20should%20i%20level&level=40&faction=alliance")
    if status != 200:
        fail("refusal", f"the faction override probe answered {status}")
    check_refusal_shape(body, "the faction override probe")

    # --- unmatched text: the menu, never a guess ------------------------
    status, _h, body = get(conn, "/ask/?q=why%20is%20the%20moon%20red")
    if status != 200:
        fail("menu", f"the unmatched probe answered {status}")
    if attr(body, "kind") != "menu":
        fail("menu", f"kind is {attr(body, 'kind')!r}, expected 'menu'")
    if "do not guess" not in body.decode("utf-8"):
        fail("menu", "the menu does not name the no-guess rule")
    check_menu_shape(body, "menu")

    # --- a slot-override follow-up equals the fresh equivalent ----------
    follow = "/ask/?q=where%20do%20i%20go%20at%2034%20to%20quest&level=35"
    status, _h, body = get(conn, follow)
    if status != 200:
        fail("override", f"the follow-up answered {status}")
    follow_route = attr(body, "route")
    status, _h, body = get(conn, "/ask/?q=stuck%20at%2035%20no%20clue%20where%20to%20go")
    if status != 200:
        fail("override", f"the fresh equivalent answered {status}")
    fresh_route = attr(body, "route")
    if follow_route != fresh_route or "level=35" not in follow_route:
        fail("override",
             f"the follow-up route {follow_route!r} does not equal the "
             f"fresh equivalent's {fresh_route!r}")
    # an unknown param key is ignored, never guessed into the answer
    status, _h, body = get(conn, follow + "&not-a-slot=1")
    if attr(body, "route") != follow_route:
        fail("override", "an unknown param changed the answer")

    # --- every ask answer's links resolve, no href is a pattern ---------
    # The class, not one instance: every answer outcome whose route is
    # still a template pattern (recipe -> /spell/<id>/, quest ->
    # /quest/<id>/, npc -> /npc/<id>/) used to hand the player a 404 in a
    # "That answer lives at" link. Follow EVERY real path href on each
    # page and refuse on any non-200 or unfilled placeholder; confirm the
    # three player-voice probes now give an honest named absence instead.
    dead_link_probes = [
        "why are campfires needed for crafting",
        "must do quest chains",
        "how to access Elwynn Forest quest hub",
    ]
    for text in dead_link_probes:
        url = "/ask/?q=" + text.replace(" ", "%20")
        status, _h, body = get(conn, url)
        if status != 200:
            fail("answer-link-live", f"{url} answered {status}")
        page = body.decode("utf-8")
        if "That answer lives at" in page or "nothing guessed" not in page:
            fail("answer-link-live",
                 f"{url}: a template-pattern answer is not an honest "
                 "named absence — it still promises a page it cannot serve")
        check_links(conn, body, url)
    # concrete shipped routes and the other shell states link and resolve
    for url in ("/ask/?q=Filler%20Item%20100%20quest%20page%20two%20versions",
                "/ask/?q=worth%20rerunning%20Filler%20Dungeon%20for%20the%20Filler%20Set",
                "/ask/",
                "/ask/?q=where%20to%20go",
                "/ask/?q=why%20is%20the%20moon%20red"):
        status, _h, body = get(conn, url)
        if status != 200:
            fail("answer-link-live", f"{url} answered {status}")
        check_links(conn, body, url)

    # --- determinism: same URL, same bytes, three times -----------------
    url = "/ask/?q=Filler%20Item%20100%20quest%20page%20two%20versions"
    runs = [get(conn, url)[2] for _ in range(3)]
    if len(set(runs)) != 1:
        fail("determinism", "three GETs of the same URL differ")
    runs = [get(conn, "/ask/")[2] for _ in range(3)]
    if len(set(runs)) != 1:
        fail("determinism", "the landing's three GETs differ")

    # --- HEAD works, no body --------------------------------------------
    conn.request("HEAD", "/ask/?q=where%20to%20go")
    resp = conn.getresponse()
    head_body = resp.read()
    if resp.status != 200 or head_body:
        fail("head", f"HEAD answered {resp.status} with {len(head_body)} B")

    conn.close()
    print("ASK_SERVE_SMOKE OK landing, answer, refusal, refusal-shape "
          "(no half-formed URL), menu, menu-shape, slot override, static "
          "contract, HEAD, answer links resolve (no 404, no placeholder "
          "href), 3x byte-identical — all over real HTTP")


if __name__ == "__main__":
    main()
