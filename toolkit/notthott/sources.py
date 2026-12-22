"""Source-adapter seam for client-vs-secondary conflicts.

The slice is client-only by default. A secondary source (for example an official
API export, or a separately licensed export) can be supplied read-only and
reconciled per record. Disagreements are surfaced as `conflicting` or `stale`;
client values remain primary and no value is invented or silently preferred.

Adapters must return real records from a real source. There is no fallback that
fabricates a value when a source is unavailable.
"""

from __future__ import annotations

import copy
from typing import Any, Protocol

from . import schema


class SourceAdapter(Protocol):
    layer: str

    def get(self, conn: schema.sqlite3.Connection, kind: str, ident: int) -> dict[str, Any] | None:
        ...


class ClientSource:
    layer = "client"

    def get(self, conn: schema.sqlite3.Connection, kind: str, ident: int) -> dict[str, Any] | None:
        return schema.item(conn, ident) if kind == "item" else schema.spell(conn, ident)


class NullSource:
    layer = "none"

    def get(self, conn: schema.sqlite3.Connection, kind: str, ident: int) -> dict[str, Any] | None:
        return None


class SecondarySource:
    """Read-only adapter over a second SQLite export.

    The caller is responsible for ensuring this export is licensed/permissioned
    for the intended comparison. The adapter never writes and never invents rows.
    """

    layer = "secondary"

    def __init__(self, path: str | schema.sqlite3.Connection):
        self.path = str(path)

    def get(self, conn: schema.sqlite3.Connection, kind: str, ident: int) -> dict[str, Any] | None:
        del conn  # the secondary export is read separately
        secondary_conn = schema.connect(self.path)
        try:
            return schema.item(secondary_conn, ident) if kind == "item" else schema.spell(secondary_conn, ident)
        finally:
            secondary_conn.close()


def _secondary_meta(rec: dict[str, Any]) -> dict[str, Any]:
    return {
        "build": rec.get("build"),
        "hotfix": rec.get("hotfix"),
        "exported_at": rec.get("exported_at"),
    }


def _meta_diffs(primary: dict[str, Any], secondary: dict[str, Any]) -> list[str]:
    diffs: list[str] = []
    p_build, s_build = primary.get("build", {}), secondary.get("build", {})
    for field in ("version", "build_key", "locale"):
        if p_build.get(field) != s_build.get(field):
            diffs.append(f"build.{field}: {p_build.get(field)!r} vs {s_build.get(field)!r}")
    p_hotfix, s_hotfix = primary.get("hotfix", {}), secondary.get("hotfix", {})
    for field in ("status", "dbcache_sha256"):
        if p_hotfix.get(field) != s_hotfix.get(field):
            diffs.append(f"hotfix.{field}: {p_hotfix.get(field)!r} vs {s_hotfix.get(field)!r}")
    return diffs


def merge_records(primary: dict[str, Any], secondary: dict[str, Any] | None) -> dict[str, Any]:
    """Reconcile a client record with an optional secondary record.

    Field-level disagreements become `conflicts` and set availability to
    `conflicting`. Build/locale/hotfix disagreements with matching values set
    `stale`. The primary record's fields and provenance are never overwritten.
    """
    if secondary is None:
        return primary
    if primary["availability"] == "not_available" and secondary["availability"] == "not_available":
        return primary

    rec = copy.deepcopy(primary)

    if primary["availability"] == "not_available":
        rec["availability"] = "conflicting"
        rec["conflicts"] = [{"field": "record", "client": None, "secondary": "available"}]
        rec["secondary_fields"] = dict(secondary.get("fields") or {})
        rec["secondary"] = _secondary_meta(secondary)
        return rec

    if secondary["availability"] == "not_available":
        rec["availability"] = "conflicting"
        rec["conflicts"] = [{"field": "record", "client": "available", "secondary": None}]
        rec["secondary"] = _secondary_meta(secondary)
        return rec

    conflicts = []
    for field in sorted(set(primary.get("fields") or {}) & set(secondary.get("fields") or {})):
        client_value = primary["fields"].get(field)
        secondary_value = secondary["fields"].get(field)
        if client_value != secondary_value:
            conflicts.append(
                {
                    "field": field,
                    "client": client_value,
                    "secondary": secondary_value,
                }
            )

    meta_diffs = _meta_diffs(primary, secondary)
    if conflicts:
        rec["availability"] = "conflicting"
        rec["conflicts"] = conflicts
        rec["secondary_fields"] = dict(secondary.get("fields") or {})
    elif meta_diffs:
        rec["availability"] = "stale"
        rec["stale"] = {"reasons": meta_diffs}
    else:
        # Same build/locale/hotfix and same values: the secondary agrees.
        rec["secondary_agreement"] = True

    rec["secondary"] = _secondary_meta(secondary)
    return rec
