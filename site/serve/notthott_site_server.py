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

Deterministic by construction: the same root serves the same bytes.

Usage: notthott_site_server.py --root <dir> [--bind 0.0.0.0] [--port 8765]
"""

import argparse
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path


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


class Handler(BaseHTTPRequestHandler):
    server_version = "notthott-site"
    root: Path

    def do_HEAD(self):
        self.serve(head_only=True)

    def do_GET(self):
        self.serve(head_only=False)

    def serve(self, head_only: bool):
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
        self.send_header("Content-Type", "text/html; charset=utf-8"
                         if path.suffix in (".html", "") else "application/json")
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
    Handler.root = root
    ThreadingHTTPServer((args.bind, args.port), Handler).serve_forever()


if __name__ == "__main__":
    main()
