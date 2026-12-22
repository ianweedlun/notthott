"""Local read-only vertical slice: search, detail, correction intake, audit.

Runs against a private SQLite export. Binds to localhost by default; no bulk
export and no asset serving.
"""

from __future__ import annotations

import json
import sqlite3
import sys
import uuid
import argparse
from datetime import datetime, timezone
from html import escape
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import parse_qs, urlparse

from . import manifest, schema

MAX_RESULTS = 20
ITEM_FIELDS = (
    "class_id",
    "subclass_id",
    "material",
    "icon_id",
    "inventory_type",
    "name",
    "description",
    "item_level",
    "required_level",
    "quality_id",
)
SPELL_FIELDS = ("name", "subtext", "description", "aura_description")


def _now() -> str:
    return datetime.now(timezone.utc).isoformat(timespec="seconds")


def _fmt(value: object) -> str:
    if value is None:
        return '<span class="missing">— not available</span>'
    if value == "":
        return '<span class="empty">(empty)</span>'
    return escape(str(value))


def _badge(status: str) -> str:
    tone = {
        "available": "good",
        "partial": "warn",
        "not_available": "bad",
        "stale": "info",
        "conflicting": "info",
    }.get(status, "info")
    return f'<p class="badge {tone}">{escape(status.upper())}</p>'


def _html_page(title: str, body: str) -> str:
    return f"""<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{escape(title)} — Notthott</title>
<style>
  :root {{ color-scheme: light dark; }}
  body {{ font: 16px/1.5 system-ui, sans-serif; margin: 0; padding: 0 1rem 3rem; }}
  header {{ display: flex; gap: 1rem; align-items: baseline; padding: 1rem 0; border-bottom: 1px solid #8884; }}
  header a {{ font-weight: 700; text-decoration: none; }}
  header span {{ color: #666; }}
  main {{ max-width: 62rem; margin: 1rem auto; }}
  footer {{ margin-top: 3rem; border-top: 1px solid #8884; padding-top: 1rem; color: #666; font-size: .9rem; }}
  table {{ border-collapse: collapse; width: 100%; margin: .5rem 0 1rem; }}
  th, td {{ border-bottom: 1px solid #8884; padding: .45rem .5rem; text-align: left; vertical-align: top; }}
  th {{ width: 12rem; font-weight: 600; }}
  .banner {{ border: 1px solid #8884; border-radius: .4rem; padding: .75rem; margin: 1rem 0; display: flex; flex-wrap: wrap; gap: .5rem 1rem; }}
  .badge {{ display: inline-block; padding: .15rem .5rem; border-radius: 999px; font-weight: 700; font-size: .85rem; }}
  .good {{ background: #1a7f3722; color: #1a7f37; }}
  .warn {{ background: #9a670022; color: #9a6700; }}
  .bad {{ background: #cf222e22; color: #cf222e; }}
  .info {{ background: #0969da22; color: #0969da; }}
  .missing {{ color: #cf222e; }}
  .empty {{ color: #666; font-style: italic; }}
  form {{ display: grid; gap: .6rem; max-width: 40rem; }}
  label {{ display: grid; gap: .25rem; font-weight: 600; }}
  input, select, textarea {{ font: inherit; padding: .4rem; }}
  textarea {{ min-height: 5rem; }}
  button {{ font: inherit; padding: .5rem .9rem; cursor: pointer; }}
  .muted {{ color: #666; }}
  .error {{ color: #cf222e; }}
</style>
</head>
<body>
<header><a href="/">Notthott</a> <span>vertical slice · local read-only</span></header>
<main>
{body}
</main>
<footer>Single-record reads. No bulk export. Build/locale/hotfix provenance is shown per record.</footer>
</body>
</html>"""


def _banner_html(conn: sqlite3.Connection) -> str:
    m = schema.meta(conn)
    build = m.get("build_version") or "unknown"
    key = m.get("build_key") or "—"
    locale = m.get("locale") or "—"
    status = m.get("dbcache_status") or "missing"
    sha = m.get("dbcache_sha256") or ""
    sha = f"{sha[:12]}…" if sha else "—"
    exported = m.get("exported_at") or "—"
    tool = f"forever-db {m.get('tool_version')}" if m.get("tool_version") else "—"
    return (
        '<section class="banner"><strong>Build banner</strong>'
        f"<span>{build}</span><span>{escape(key)}</span><span>{escape(locale)}</span>"
        f"<span>DBCache: {escape(status)} {sha}</span>"
        f"<span>exported {escape(exported)}</span><span>{escape(tool)}</span>"
        "</section>"
    )


def _search_rows(
    conn: sqlite3.Connection, query: str, limit: int = MAX_RESULTS
) -> list[tuple[str, int, str | None]]:
    query = query.strip()
    if not query:
        return []
    limit = max(1, min(int(limit), MAX_RESULTS))
    like = f"%{query}%"
    rows: list[tuple[str, int, str | None]] = []

    for row in conn.execute(
        """
        SELECT i.ID AS id, s.Display_lang AS name
        FROM Item i JOIN ItemSparse s ON s.ID = i.ID
        WHERE s.Display_lang LIKE ? OR CAST(i.ID AS TEXT) = ?
        ORDER BY (s.Display_lang = ?) DESC, (s.Display_lang LIKE ?) DESC, i.ID
        LIMIT ?
        """,
        (like, query, query, like, limit),
    ).fetchall():
        rows.append(("item", int(row["id"]), row["name"]))

    if len(rows) >= limit:
        return rows[:limit]

    for row in conn.execute(
        """
        SELECT s.ID AS id, n.Name_lang AS name
        FROM Spell s JOIN SpellName n ON n.ID = s.ID
        WHERE n.Name_lang LIKE ? OR CAST(s.ID AS TEXT) = ?
        ORDER BY (n.Name_lang = ?) DESC, (n.Name_lang LIKE ?) DESC, s.ID
        LIMIT ?
        """,
        (like, query, query, like, limit - len(rows)),
    ).fetchall():
        rows.append(("spell", int(row["id"]), row["name"]))
        if len(rows) >= limit:
            break

    return rows[:limit]


def _search_html(conn: sqlite3.Connection, query: str) -> str:
    form = (
        '<form method="get" action="/search">'
        "<label>Search items/spells"
        f'<input name="q" value="{escape(query)}" placeholder="name or ID" autofocus>'
        "</label><button type=\"submit\">Search</button></form>"
    )
    if not query.strip():
        return form + '<p class="muted">Search by name or ID. Results are capped at 20; there is no bulk export.</p>'

    rows = _search_rows(conn, query)
    if not rows:
        return form + "<p>No matches.</p>"

    items = []
    for kind, ident, name in rows:
        url = f"/{kind}s/{ident}"
        items.append(f'<li><a href="{url}">{escape(kind.title())} {ident} — {escape(name or "—")}</a></li>')
    return form + f"<p><strong>{len(rows)}</strong> result(s), cap {MAX_RESULTS}.</p><ul>{''.join(items)}</ul>"


def _detail_html(conn: sqlite3.Connection, kind: str, ident: int) -> tuple[int, str]:
    rec = schema.item(conn, ident) if kind == "item" else schema.spell(conn, ident)
    banner = _banner_html(conn)
    if rec["availability"] == "not_available":
        body = f"<h1>Not available</h1><p>No {escape(kind)} record with ID {ident}.</p>{banner}"
        return 404, _html_page(f"{kind} {ident} not available", body)

    fields = ITEM_FIELDS if kind == "item" else SPELL_FIELDS
    field_rows = "".join(
        f"<tr><th>{escape(f)}</th><td>{_fmt(rec['fields'].get(f))}</td></tr>" for f in fields
    )
    prov_rows = "".join(
        "<tr>"
        f"<th>{escape(f)}</th>"
        f"<td>{escape(p.get('source') or '—')}</td>"
        f"<td>{escape(p.get('status') or '—')}</td>"
        f"<td>{escape(p.get('build') or '—')}</td>"
        f"<td>{escape(p.get('locale') or '—')}</td>"
        "</tr>"
        for f, p in rec["provenance"].items()
    )
    missing = ", ".join(rec.get("missing") or []) or "—"
    gaps = ", ".join(rec.get("gaps") or []) or "—"
    name = rec["fields"].get("name") or "not available"
    body = f"""
<h1>{escape(kind.title())} {ident} — {escape(name)}</h1>
{_badge(rec['availability'])}
{banner}
<section><h2>Fields</h2><table>{field_rows}</table></section>
<section><h2>Missing / gaps</h2><p><strong>Missing:</strong> {escape(missing)}<br><strong>Gaps:</strong> {escape(gaps)}</p></section>
<section><h2>Provenance</h2><table><tr><th>Field</th><th>Source</th><th>Status</th><th>Build</th><th>Locale</th></tr>{prov_rows}</table></section>
<p><a href="/">Search</a> · <a href="/api/v1/{kind}s/{ident}">JSON</a></p>
"""
    return 200, _html_page(f"{kind} {ident}", body)


def _read_audit(audit_path: Path) -> list[dict]:
    if not audit_path.exists():
        return []
    entries: list[dict] = []
    for line in audit_path.read_text(encoding="utf-8").splitlines():
        try:
            entries.append(json.loads(line))
        except json.JSONDecodeError:
            continue
    return entries


def _admin_html(audit_path: Path) -> str:
    entries = _read_audit(audit_path)
    corrections = [e for e in entries if "review" not in e]
    reviews = {e.get("audit_id"): e.get("review", {}) for e in entries if "review" in e}
    if not corrections:
        return "<h1>Corrections</h1><p class=\"muted\">No corrections yet.</p>"

    rows = []
    for e in corrections:
        audit_id = str(e.get("audit_id", "—"))
        review = reviews.get(audit_id, {})
        status = review.get("status", e.get("status", "open"))
        current = "" if e.get("current") is None else str(e.get("current"))
        proposed = "" if e.get("proposed") is None else str(e.get("proposed"))
        rows.append(
            "<tr>"
            f"<td>{escape(audit_id)}</td>"
            f"<td>{escape(str(e.get('kind', '—')))} {escape(str(e.get('id', '—')))} / {escape(str(e.get('field', '—')))}</td>"
            f"<td>{escape(current or '—')} → {escape(proposed or '—')}</td>"
            f"<td>{escape(status)}</td>"
            f"<td>{escape(str(e.get('evidence', '—')))}</td>"
            "<td>"
            f"<form method=\"post\" action=\"/admin/corrections/{escape(audit_id)}/review\" class=\"inline\">"
            f"<input type=\"hidden\" name=\"audit_id\" value=\"{escape(audit_id)}\">"
            "<select name=\"status\"><option value=\"approved\">approved</option>"
            "<option value=\"rejected\">rejected</option></select>"
            "<input name=\"note\" placeholder=\"note\"><button>Apply</button></form>"
            "</td>"
            "</tr>"
        )
    return (
        "<h1>Corrections</h1>"
        f"<p class=\"muted\">{len(corrections)} correction(s); latest review status shown. "
        "Audit entries are append-only.</p>"
        "<table><tr><th>Audit ID</th><th>Record / field</th><th>Current → proposed</th>"
        "<th>Status</th><th>Evidence</th><th>Review</th></tr>"
        + "".join(rows)
        + "</table>"
    )


class SliceHandler(BaseHTTPRequestHandler):
    db_path = ""
    audit_path = ""

    def log_message(self, format: str, *args: object) -> None:
        sys.stderr.write("%s - %s\n" % (self.address_string(), format % args))

    def _send_json(self, obj: object, status: int = 200) -> None:
        body = json.dumps(obj, indent=2, ensure_ascii=False).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def _send_html(self, status: int, body: str) -> None:
        data = body.encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "text/html; charset=utf-8")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def _form(self) -> dict[str, list[str]]:
        try:
            length = int(self.headers.get("Content-Length") or 0)
        except ValueError:
            return {}
        if length <= 0 or length > 10_000:
            return {}
        raw = self.rfile.read(length).decode("utf-8", errors="replace")
        return parse_qs(raw, keep_blank_values=True)

    @staticmethod
    def _one(qs: dict[str, list[str]], key: str, default: str = "") -> str:
        values = qs.get(key)
        return values[0] if values else default

    def do_GET(self) -> None:
        parsed = urlparse(self.path)
        path = parsed.path
        qs = parse_qs(parsed.query)
        try:
            conn = schema.connect(self.db_path)
        except sqlite3.Error as exc:
            self._send_html(500, _html_page("Server error", f"<p>Cannot open database: {escape(str(exc))}</p>"))
            return

        try:
            if path == "/":
                body = (
                    "<h1>Notthott vertical slice</h1>"
                    "<p>Read-only item/spell reference for one pinned build. "
                    "Search by name or ID; detail pages show provenance and explicit gaps.</p>"
                    + _search_html(conn, "")
                )
                self._send_html(200, _html_page("Notthott", body))
                return

            if path == "/search":
                query = self._one(qs, "q")
                self._send_html(200, _html_page("Search", _search_html(conn, query)))
                return

            if path.startswith("/api/v1/search"):
                query = self._one(qs, "q")
                try:
                    limit = int(self._one(qs, "limit", "20"))
                except ValueError:
                    self._send_json({"error": "invalid_limit"}, 400)
                    return
                if limit < 1 or limit > MAX_RESULTS:
                    self._send_json({"error": "limit_exceeds_max", "max": MAX_RESULTS}, 400)
                    return
                rows = _search_rows(conn, query, limit)
                self._send_json(
                    {
                        "query": query,
                        "limit": limit,
                        "count": len(rows),
                        "results": [
                            {"kind": kind, "id": ident, "name": name}
                            for kind, ident, name in rows
                        ],
                    }
                )
                return

            if path == "/api/v1/manifest":
                self._send_json(manifest.build_manifest(conn))
                return

            if path.startswith("/api/v1/items/"):
                try:
                    ident = int(path.rsplit("/", 1)[1])
                except ValueError:
                    self._send_json({"error": "invalid_id"}, 400)
                    return
                rec = schema.item(conn, ident)
                status = 404 if rec["availability"] == "not_available" else 200
                self._send_json(rec, status)
                return

            if path.startswith("/api/v1/spells/"):
                try:
                    ident = int(path.rsplit("/", 1)[1])
                except ValueError:
                    self._send_json({"error": "invalid_id"}, 400)
                    return
                rec = schema.spell(conn, ident)
                status = 404 if rec["availability"] == "not_available" else 200
                self._send_json(rec, status)
                return

            if path.startswith("/items/") or path.startswith("/spells/"):
                kind = "item" if path.startswith("/items/") else "spell"
                try:
                    ident = int(path.rstrip("/").rsplit("/", 1)[1])
                except ValueError:
                    self._send_html(404, _html_page("Not found", "<p>Not found.</p>"))
                    return
                status, body = _detail_html(conn, kind, ident)
                self._send_html(status, body)
                return

            if path == "/corrections":
                body = (
                    "<h1>Corrections</h1>"
                    "<p class=\"muted\">Submit a correction proposal. It is recorded as open; "
                    "it does not change the source database or an oracle.</p>"
                    '<form method="post" action="/corrections">'
                    "<label>Kind<select name=\"kind\"><option value=\"item\">Item</option>"
                    "<option value=\"spell\">Spell</option></select></label>"
                    "<label>Record ID<input name=\"id\" type=\"number\" min=\"1\" required></label>"
                    "<label>Field<input name=\"field\" required "
                    "placeholder=\"item: description / spell: description\"></label>"
                    "<label>Current value (optional)<input name=\"current\"></label>"
                    "<label>Proposed value<textarea name=\"proposed\" required></textarea></label>"
                    "<label>Evidence (URL or quote)<textarea name=\"evidence\" required></textarea></label>"
                    "<label>Notes<textarea name=\"notes\"></textarea></label>"
                    "<button type=\"submit\">Submit correction</button></form>"
                )
                self._send_html(200, _html_page("Corrections", body))
                return

            if path == "/admin/corrections":
                self._send_html(200, _html_page("Corrections", _admin_html(Path(self.audit_path))))
                return

            self._send_html(404, _html_page("Not found", "<p>Not found.</p>"))
        finally:
            conn.close()

    def do_POST(self) -> None:
        parsed = urlparse(self.path)
        path = parsed.path
        qs = self._form()

        if path == "/corrections":
            kind = self._one(qs, "kind", "item")
            if kind not in ("item", "spell"):
                self._send_html(400, _html_page("Bad request", "<p class=\"error\">Kind must be item or spell.</p>"))
                return
            try:
                ident = int(self._one(qs, "id"))
            except ValueError:
                self._send_html(400, _html_page("Bad request", "<p class=\"error\">Record ID must be an integer.</p>"))
                return
            field = self._one(qs, "field").strip()
            fields = ITEM_FIELDS if kind == "item" else SPELL_FIELDS
            if field not in fields:
                self._send_html(400, _html_page("Bad request", "<p class=\"error\">Unknown field for this record kind.</p>"))
                return

            proposed = self._one(qs, "proposed")
            evidence = self._one(qs, "evidence").strip()
            notes = self._one(qs, "notes").strip()
            current_raw = self._one(qs, "current")
            if not proposed:
                self._send_html(400, _html_page("Bad request", "<p class=\"error\">Proposed value is required.</p>"))
                return
            if not evidence:
                self._send_html(400, _html_page("Bad request", "<p class=\"error\">Evidence is required.</p>"))
                return

            try:
                conn = schema.connect(self.db_path)
            except sqlite3.Error as exc:
                self._send_html(500, _html_page("Server error", f"<p>Cannot open database: {escape(str(exc))}</p>"))
                return
            try:
                rec = schema.item(conn, ident) if kind == "item" else schema.spell(conn, ident)
                if rec["availability"] == "not_available":
                    self._send_html(
                        404,
                        _html_page("Not available", f"<p>No {escape(kind)} record with ID {ident}.</p>"),
                    )
                    return
                current = rec["fields"].get(field)
                current_norm = "" if current is None else str(current)
                if current_raw and current_norm != current_raw:
                    self._send_html(
                        400,
                        _html_page(
                            "Bad request",
                            f"<p class=\"error\">Current value does not match the record (current: {escape(current_norm)}).</p>",
                        ),
                    )
                    return
                if not current_raw and current_norm == proposed:
                    self._send_html(
                        400,
                        _html_page("Bad request", "<p class=\"error\">Proposed value equals the current value.</p>"),
                    )
                    return

                entry = {
                    "audit_id": f"{datetime.now(timezone.utc).strftime('%Y%m%dT%H%M%SZ')}-{uuid.uuid4().hex[:8]}",
                    "timestamp": _now(),
                    "kind": kind,
                    "id": ident,
                    "field": field,
                    "current": current_norm,
                    "proposed": proposed,
                    "evidence": evidence,
                    "notes": notes,
                    "status": "open",
                    "submitter": "local",
                }
                audit_path = Path(self.audit_path)
                audit_path.parent.mkdir(parents=True, exist_ok=True)
                with audit_path.open("a", encoding="utf-8") as fh:
                    fh.write(json.dumps(entry, ensure_ascii=False, sort_keys=True) + "\n")

                body = (
                    "<h1>Correction recorded</h1>"
                    f"<p><strong>Audit ID:</strong> {escape(entry['audit_id'])}</p>"
                    f"<p>{escape(kind)} {ident} / {escape(field)}: "
                    f"{escape(current_norm or '—')} → <strong>{escape(proposed)}</strong></p>"
                    f"<p class=\"muted\">Status: open. It does not change the source database or an oracle.</p>"
                    f"<p><a href=\"/admin/corrections\">Review queue</a> · <a href=\"/\">Search</a></p>"
                )
                self._send_html(200, _html_page("Correction recorded", body))
            finally:
                conn.close()
            return

        review_prefix = "/admin/corrections/"
        if path.startswith(review_prefix) and path.endswith("/review"):
            audit_id = path[len(review_prefix) : -len("/review")]
            existing = {
                e.get("audit_id")
                for e in _read_audit(Path(self.audit_path))
                if "review" not in e
            }
            if audit_id not in existing:
                self._send_html(404, _html_page("Not found", "<p>Correction not found.</p>"))
                return
            status = self._one(qs, "status")
            if status not in ("approved", "rejected"):
                self._send_html(400, _html_page("Bad request", "<p class=\"error\">Status must be approved or rejected.</p>"))
                return
            entry = {
                "audit_id": audit_id,
                "review": {
                    "status": status,
                    "reviewer": "local",
                    "timestamp": _now(),
                    "note": self._one(qs, "note"),
                },
            }
            audit_path = Path(self.audit_path)
            audit_path.parent.mkdir(parents=True, exist_ok=True)
            with audit_path.open("a", encoding="utf-8") as fh:
                fh.write(json.dumps(entry, ensure_ascii=False, sort_keys=True) + "\n")
            self.send_response(303)
            self.send_header("Location", "/admin/corrections")
            self.end_headers()
            return

        self._send_html(404, _html_page("Not found", "<p>Not found.</p>"))


def make_server(
    db_path: str | Path,
    audit_path: str | Path,
    host: str = "127.0.0.1",
    port: int = 8000,
) -> ThreadingHTTPServer:
    handler = type(
        "SliceHandler",
        (SliceHandler,),
        {"db_path": str(db_path), "audit_path": str(audit_path)},
    )
    return ThreadingHTTPServer((host, port), handler)


def serve(args: argparse.Namespace) -> int:
    httpd = make_server(args.db, args.audit, args.host, args.port)
    print(f"Notthott slice listening on http://{args.host}:{args.port} (db={args.db})")
    try:
        httpd.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        httpd.server_close()
    return 0