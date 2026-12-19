#!/usr/bin/env python3
"""notthott's strict static file handler.

Serves the site's committed bytes and nothing else:
  - GET/HEAD only; every other method is a named 405.
  - A file request gets those bytes; anything else is a 404 — no directory
    listings, ever.
  - No redirects: /item/<id> serves item/<id>/index.html directly; the
    trailing slash and the bare path are the same answer.
  - No path escapes: every served path resolves inside the root.
  - No server-side rendering, no templating, no cache: the pre-generated
    pages ARE the product.

The ONE exception, by contract amendment (ask-engine card 3, t_2f163c7d):
a single deterministic dispatch route, /ask/, takes `?q=` and last-turn
slot params and renders the ask engine's outcome — a link to the shipped
page that answers, a named refusal, or the menu. No model, no network, no
clock anywhere in the path: the same URL renders the same bytes, always.
The engine (site/ask/) loads at startup from this repo's tree and refuses
to serve on cap-drift; the name resolver reads the served root's committed
search.json — the same index the suggest bar uses. Every other path keeps
the strict static contract above. When the deploy's served.json stamp
changes, this process exits (Restart=on-failure) so the unit brings it
back on the code at the new head: the stamp is written after the dist
swap, and a process loaded before the swap would otherwise keep emitting
the old head's /ask/ bytes.

Deterministic by construction: the same root serves the same bytes.

Usage: notthott_site_server.py --root <dir> [--bind 0.0.0.0] [--port 8765]
"""

import argparse
import hashlib
import html
import importlib.util
import json
import os
import re
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import quote, urlparse, parse_qsl

REPO_ROOT = Path(__file__).resolve().parents[2]
ENGINE_PATH = REPO_ROOT / "site" / "ask" / "engine.py"
# The deploy lane's provenance stamp: written AFTER it swaps site/dist. The
# /ask/ surface is loaded once at process start, so the stamp is the signal
# that the code and the served tree moved under this process. R5 of the
# Kanban 1.0 contract: the deploy never touches the serve unit — the unit
# owns its own reload.
STAMP_PATH = Path.home() / ".hermes" / "cache" / "notthott-deploy" / "served.json"
RELOAD_EXIT = 75  # EX_TEMPFAIL: Restart=on-failure brings the unit back fresh


def stamp_fingerprint(root: Path) -> str | None:
    """The stamp's bytes when they describe THIS serve root, else None.

    None disables the reload: a fixture/manual server over another root (the
    ask smoke's own server, a worktree dist) must not exit on a deploy.
    """
    try:
        stamp = json.loads(STAMP_PATH.read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return None
    try:
        if Path(stamp["dist"]).resolve() != root.resolve():
            return None
    except (KeyError, TypeError, OSError):
        return None
    return hashlib.sha256(STAMP_PATH.read_bytes()).hexdigest()


def _concrete_id(route: str) -> int | None:
    """The id in a concrete /<kind>/<id>/ route, else None."""
    match = re.fullmatch(r"/(?:item|quest|spell|npc)/(\d+)/", route)
    return int(match.group(1)) if match else None


class AskSurface:
    """The /ask/ dispatch route's dependencies, loaded once at startup.

    Engine by path (stdlib owns the `site` name), capabilities register
    cross-checked at load (cap-drift refuses), and the name resolver over
    the served root's committed search.json: a name resolves to the row of
    the page kind the ask intent asks for, first in index order when the
    kind repeats the name. Cross-kind duplicates no longer hide a row behind
    a generic absence.
    """

    def __init__(self, root: Path):
        spec = importlib.util.spec_from_file_location("ask_engine", ENGINE_PATH)
        assert spec is not None and spec.loader is not None  # the engine ships in this tree
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        self.module = module
        self.pair = module.load_engine()  # raises CapDriftError on drift
        entries = json.loads((root / "search.json").read_text(encoding="utf-8"))
        by_name: dict[str, set[str]] = {}
        by_kind_name: dict[tuple[str, str], list[int]] = {}
        url_ids: dict[str, int] = {}
        for entry in entries:
            by_name.setdefault(entry["name"].casefold(), set()).add(entry["url"])
            by_kind_name.setdefault(
                (entry["kind"], entry["name"].casefold()), []).append(entry["id"])
            url_ids[entry["url"]] = entry["id"]
        self._by_name = by_name
        self._by_kind_name = by_kind_name
        self._url_ids = url_ids
        # The /ask/ sheet ships beside site.css in the served tree (the
        # renderer writes both). The link pins the served bytes' own hash,
        # the same discipline as site.css: a request that names no real
        # bytes is a stale promise.
        ask_bytes = (root / "css" / "ask.css").read_bytes()
        self.ask_css_link = (
            '<link rel="stylesheet" href="/css/ask.css?v=%s">'
            % hashlib.sha256(ask_bytes).hexdigest()[:16]
        )
        # The keyboard contract is the same asset every shell page loads, so
        # /ask/ binds '/' exactly like them. Its URL pins the served bytes'
        # own hash, the same discipline as ask.css: the renderer writes
        # /js/omnibar.js into the served tree, and a pin naming no real bytes
        # is a stale promise.
        omnibar_bytes = (root / "js" / "omnibar.js").read_bytes()
        self.omnibar_script = (
            '<script src="/js/omnibar.js?v=%s"></script>'
            % hashlib.sha256(omnibar_bytes).hexdigest()[:16]
        )

    def resolver(self, name: str, kind: str | None = None):
        """The engine's contract: name + page kind -> page id (never a URL).

        The engine asks for the kind its intent resolves to, so a name that
        several kinds carry (a quest and an NPC, a squirrel and two spells)
        resolves to the asked page instead of collapsing into a generic
        absence. Within the kind, the first row in search.json order is the
        answer — deterministic, so a repeated NPC name still links a shipped
        page rather than a guessed one. A name the kind does not carry is
        None; the renderer turns that into a named absence.
        """
        if kind is not None:
            ids = self._by_kind_name.get((kind, name.casefold()))
            return ids[0] if ids else None
        urls = self._by_name.get(name.casefold())
        if urls and len(urls) == 1:
            return self._url_ids[next(iter(urls))]
        return None

    def outcome(self, q: str, overrides: dict[str, str]):
        outcome = self.module.answer_with_overrides(
            q, overrides, engine=self.pair, resolver=self.resolver)
        # A repeated npc name is not an absence: the page links the first
        # row of that name and lists the siblings, so a sweep over every
        # npc row finds its own id on the name's page. Deterministic,
        # index order, no guessing across kinds.
        if (outcome.get("kind") == "answer" and outcome.get("resolved")
                and outcome.get("intent") == "npc"):
            name = outcome.get("slots", {}).get("item")
            route_id = _concrete_id(outcome.get("route", ""))
            if name is not None and route_id is not None:
                ids = self._by_kind_name.get(("npc", name.casefold()), [])
                alternates = [i for i in ids if i != route_id]
                if alternates:
                    outcome["alternates"] = alternates
        return outcome

    def menu_rows(self, outcome):
        rows = outcome.get("menu")
        if rows is None:
            rows = self.module.shipped_menu()
        return rows


def _href(route: str) -> str:
    """A URL-safe href for a route that may embed captured visitor text."""
    return html.escape(quote(route, safe="/?&=:._-()[]"), quote=True)


def _is_concrete_route(route: str) -> bool:
    """A route is linkable only when no template field is left unfilled.

    ROUTE_TABLE names ids as /<kind>/<id>/ and slots as {slot};
    _format_route fills the {} fields and a resolver rewrites resolved
    kinds into concrete /<kind>/<n>/ URLs. A route still carrying an
    angle-bracket or brace field is a pattern, not a page: linking it
    hands the player a 404, so the renderer names the absence instead.
    """
    return not any(c in route for c in "<>{}")


def render_ask(outcome, q: str | None, css_link: str, script: str) -> bytes:
    """The /ask/ page bytes: deterministic in (q, overrides) alone.

    The three outcome kinds render honestly: an answer links the shipped
    page (or names the absence), a refusal names the missing input and the
    declared route (no link until shipped), and the menu lists the shipped
    rows. No clock, no random; iteration is list order throughout.

    The page carries the shell's one keyboard asset (`script`), so '/' lands
    in its bar exactly as it does on every other route. The pin comes from
    the served bytes, never from a build id.
    """
    kind = outcome["kind"]
    intent = outcome.get("intent")
    route = outcome.get("route", "/")
    parts = [
        "<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n"
        "<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n"
        "<link rel=\"icon\" href=\"data:,\">\n"
        "<title>notthott — ask</title>\n",
        css_link + "\n</head>\n<body>\n",
        "<header><h1><a href=\"/\">notthott</a></h1>",
        "<form id=\"f\" method=\"get\" action=\"/ask/\">",
        "<input id=\"omnibar\" type=\"text\" name=\"q\" autocomplete=\"off\" ",
        "aria-label=\"Ask the site\"",
    ]
    if q is not None:
        parts.append(f" value=\"{html.escape(q, quote=True)}\"")
    parts.append("></form>\n</header>\n")
    attrs = (f" data-ask-kind=\"{html.escape(kind, quote=True)}\""
             f" data-ask-intent=\"{html.escape(str(intent), quote=True)}\""
             f" data-ask-route=\"{html.escape(route, quote=True)}\"")
    parts.append(f"<main{attrs}>\n")
    if q is None:
        parts.append(
            "<p>Ask in plain words — a name, a question. This engine is "
            "templates and slot readers: no model, nothing guessed.</p>\n")
    elif kind == "answer" and outcome.get("resolved"):
        parts.append(
            f"<p>That answer lives at <a href=\"{_href(route)}\">"
            f"{html.escape(route)}</a>.</p>\n"
            "<p class=\"note\">The page carries every number's source and "
            "age.</p>\n")
        alternates = outcome.get("alternates") or []
        if alternates:
            # A repeated npc name: the primary page plus the siblings, so
            # the name's page links every row the index carries under it.
            parts.append("<p>Other pages carry this name: ")
            parts.append(", ".join(
                f'<a href="{_href(f"/npc/{i}/")}">/npc/{i}/</a>'
                for i in alternates))
            parts.append(".</p>\n")
    elif kind == "answer" and outcome.get("resolved") is False:
        name = outcome.get("slots", {}).get(
            _resolve_slot_name(outcome), "")
        parts.append(
            f"<p class=\"absent\">I matched the {html.escape(str(intent))} "
            f"question, but the KB records no row named "
            f"&ldquo;{html.escape(str(name))}&rdquo; — nothing guessed."
            "</p>\n"
            f"<p>Half-remembered it? <a href=\"{_href('/search/?q=' + str(name))}\">"
            f"Search for it</a> instead.</p>\n")
    elif kind == "answer":
        # A shipped capability whose route is still a template pattern
        # names no concrete page: the resolver was not consulted (no
        # captured name slot) or this intent has no resolver path. Only a
        # concrete route — the search shell, /search/?q=... — links; a
        # pattern would hand the player a 404, so name the absence instead.
        # Never a guess. (The old "Only /search/ routes link; nothing else
        # ships" claim was false: recipe/quest/npc patterns reached this
        # branch and were linked raw.)
        if _is_concrete_route(route):
            parts.append(
                f"<p>That answer lives at <a href=\"{_href(route)}\">"
                f"{html.escape(route)}</a>.</p>\n")
        else:
            parts.append(
                f"<p class=\"absent\">I matched the "
                f"{html.escape(str(intent))} question, but it names no "
                "specific page — nothing guessed.</p>\n")
            if q:
                parts.append(
                    f"<p>Half-remembered it? "
                    f"<a href=\"{_href('/search/?q=' + q)}\">"
                    f"Search for &ldquo;{html.escape(q)}&rdquo;</a>.</p>\n")
    elif kind == "refuse_missing":
        capability = outcome.get("capability")
        owner = (f"the &ldquo;{html.escape(str(capability))}&rdquo; row"
                 if capability else "no CAPABILITIES row yet")
        parts.append(
            f"<p class=\"absent\">Not built yet: {html.escape(str(outcome.get('missing')))}."
            f"</p>\n"
            f"<p>It would live at <code>{html.escape(route)}</code>, under "
            f"{owner}. No link until it ships.</p>\n")
        # An unfilled {slot} in the declared route names exactly what the
        # player did not give. Name that absence in prose too: a missing
        # value renders as a named absence with the reason (site/AGENTS.md),
        # never an empty `=<slot>` field dressed as a destination.
        missing_slots = re.findall(r"\{(\w+)\}", route)
        if missing_slots:
            named = ", ".join(html.escape(s) for s in missing_slots)
            parts.append(
                f"<p>The route needs {named} — the unfilled slot names "
                "what you did not give.</p>\n")
    else:  # menu
        parts.append(
            "<p class=\"absent\">I have no template for that — and I do not "
            "guess.</p>\n")
        if q:
            parts.append(
                f"<p>Half-remembered a name? <a href=\"{_href('/search/?q=' + q)}\">"
                f"Search for &ldquo;{html.escape(q)}&rdquo;</a>.</p>\n")
        parts.append("<p>What the site answers today:</p>\n<ul>\n")
        for row in outcome["menu"]:
            parts.append(
                f"<li>{html.escape(row['capability'])} — "
                f"<code>{html.escape(row['route'])}</code></li>\n")
        parts.append("</ul>\n")
    if q is None:
        parts.append("<p>What the site answers today:</p>\n<ul>\n")
        for row in outcome["menu"]:
            parts.append(
                f"<li>{html.escape(row['capability'])} — "
                f"<code>{html.escape(row['route'])}</code></li>\n")
        parts.append("</ul>\n")
    parts.append("</main>\n")
    parts.append(script + "\n")
    parts.append("</body>\n</html>\n")
    return "".join(parts).encode("utf-8")


def _resolve_slot_name(outcome):
    """The slot whose unresolved name the absence names, by intent."""
    module_slot = {"item": "item", "quest": "quest", "recipe": "item"}
    return module_slot.get(outcome.get("intent"), "item")


class _AskHandlerMixin:
    """The /ask/ dispatch, shared by the strict handler."""

    ask: AskSurface | None = None

    def handle_ask(self, head_only: bool):
        assert self.ask is not None  # startup loads the surface or exits
        parsed = urlparse(self.path)
        params = parse_qsl(parsed.query, keep_blank_values=True)
        q = None
        overrides: dict[str, str] = {}
        known = self.ask.module.SLOT_OVERRIDE_KEYS
        for key, value in params:
            if key == "q":
                if q is None:
                    q = value
            elif key in known and key not in overrides:
                overrides[key] = value
        outcome = self.ask.outcome(q, overrides) if q is not None else None
        if outcome is None:
            outcome = {
                "kind": "landing",
                "intent": None,
                "route": "/",
                "menu": self.ask.menu_rows({"menu": None}),
            }
        body = render_ask(outcome, q, self.ask.ask_css_link,
                          self.ask.omnibar_script)
        self.send_response(200)
        self.send_header("Content-Type", "text/html; charset=utf-8")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        if not head_only:
            self.wfile.write(body)


def resolve(root: Path, url_path: str) -> Path | None:
    """Map a URL path to one file inside root, or None (404).

    / -> index.html; /item/<id> and /item/<id>/ -> item/<id>/index.html;
    /search.json -> search.json. A directory without an index is a 404 —
    never a listing.
    """
    clean = url_path.split("?", 1)[0].split("#", 1)[0].strip("/")
    if clean == "":
        candidate = root / "index.html"
    else:
        candidate = root / Path(*clean.split("/"))
        if candidate.name == "index.html":
            pass  # explicit index request
        elif candidate.is_dir():
            candidate = candidate / "index.html"
    try:
        resolved = candidate.resolve()
        resolved.relative_to(root.resolve())
    except (ValueError, OSError):
        return None
    if not resolved.is_file():
        return None
    return resolved


class Handler(_AskHandlerMixin, BaseHTTPRequestHandler):
    server_version = "notthott-site"
    root: Path
    boot_stamp: str | None = None

    def check_reload(self):
        """The stamp moved: get off the stale code, let the unit restart us.

        Static routes would follow a dist swap on their own; the /ask/
        surface was loaded at process start and would keep emitting the old
        head's bytes. A non-zero exit is a failure under Restart=on-failure,
        so the unit brings back a fresh process on the checked-out head.
        """
        if self.boot_stamp is None:
            return  # fixture/manual root: the stamp is not ours
        if stamp_fingerprint(self.root) != self.boot_stamp:
            sys.stderr.write(
                "notthott: served stamp changed; reloading the /ask/ "
                "surface under the pinned head\n")
            sys.stderr.flush()
            os._exit(RELOAD_EXIT)

    def do_HEAD(self):
        self.serve(head_only=True)

    def do_GET(self):
        self.serve(head_only=False)

    def serve(self, head_only: bool):
        self.check_reload()
        if urlparse(self.path).path.strip("/") == "ask":
            self.handle_ask(head_only)
            return
        path = resolve(self.root, self.path)
        if path is None:
            self.send_error(404, "notthott: no such page")
            return
        try:
            body = path.read_bytes()
        except OSError:
            self.send_error(404, "notthott: no such page")
            return
        self.send_response(200)
        # The rendered tree is pages, JSON indexes, the client's icon PNGs
        # and the external stylesheet; the type follows the suffix, nothing
        # is sniffed. (.css joined with the externalization — a stylesheet
        # served as application/octet-stream is a refusal wearing a 200.)
        content_type = {
            ".html": "text/html; charset=utf-8",
            "": "text/html; charset=utf-8",
            ".json": "application/json",
            ".png": "image/png",
            ".css": "text/css; charset=utf-8",
            ".js": "text/javascript; charset=utf-8",
            ".mjs": "text/javascript; charset=utf-8",
        }.get(path.suffix, "application/octet-stream")
        self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        if not head_only:
            self.wfile.write(body)

    def do_POST(self):
        self.send_error(405, "notthott: static site, GET/HEAD only")

    do_PUT = do_POST
    do_DELETE = do_POST

    def log_message(self, format, *args):
        sys.stderr.write("%s - %s\n" % (self.address_string(), format % args))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", required=True, help="the directory to serve (the committed goldens)")
    parser.add_argument("--bind", default="0.0.0.0")
    parser.add_argument("--port", type=int, default=8765)
    args = parser.parse_args()
    root = Path(args.root).resolve()
    if not root.is_dir():
        print(f"notthott: serve root absent: {root}", file=sys.stderr)
        sys.exit(1)
    try:
        Handler.ask = AskSurface(root)
    except Exception as exc:
        print(f"notthott: the /ask/ dispatch route failed to load: "
              f"{type(exc).__name__}: {exc}", file=sys.stderr)
        sys.exit(1)
    Handler.root = root
    Handler.boot_stamp = stamp_fingerprint(root)
    ThreadingHTTPServer((args.bind, args.port), Handler).serve_forever()


if __name__ == "__main__":
    main()
