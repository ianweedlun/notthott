"""Canonical manifest for a local forever-db export."""

from __future__ import annotations

import os
import re
import sqlite3
import subprocess
from pathlib import Path
from typing import Any, Mapping

from . import gaps as gaps_mod

_HEX_SHA_RE = re.compile(r"\A[0-9a-f]{40}(?:[0-9a-f]{24})?\Z")


def _code_block(sha: str, source: str) -> dict[str, str]:
    return {"sha": sha, "short": sha[:7], "source": source}


def resolve_code_sha(
    repo_root: Path | str | None = None,
    environ: Mapping[str, str] | None = None,
) -> dict[str, str]:
    """Resolve the deployed code commit once (at startup / per invocation).

    Precedence: ``NOTTHOTT_CODE_SHA`` env (full 40/64-hex) when valid, else
    ``git rev-parse HEAD`` in the repo root of this package (both the dev
    checkout and the deploy worktree are git worktrees, so this yields the
    deployed commit in production), else an explicit unknown block.
    Every failure is swallowed: callers must start offline/without git.
    """
    env = os.environ if environ is None else environ
    candidate = str(env.get("NOTTHOTT_CODE_SHA") or "").strip().lower()
    if _HEX_SHA_RE.match(candidate):
        return _code_block(candidate, "env")
    root = Path(repo_root) if repo_root is not None else Path(__file__).resolve().parents[2]
    try:
        proc = subprocess.run(
            ["git", "-C", str(root), "rev-parse", "HEAD"],
            capture_output=True,
            text=True,
            timeout=5,
            check=False,
        )
    except Exception:
        return _code_block("", "unknown")
    sha = (proc.stdout or "").strip().lower()
    if proc.returncode == 0 and _HEX_SHA_RE.match(sha):
        return _code_block(sha, "git")
    return _code_block("", "unknown")


def _int(value: Any, default: int = 0) -> int:
    try:
        return int(value)
    except (TypeError, ValueError):
        return default


def _meta(conn: sqlite3.Connection) -> dict[str, str]:
    return {row["key"]: row["value"] for row in conn.execute("SELECT key, value FROM _meta")}


def _count(conn: sqlite3.Connection, table: str) -> int:
    return conn.execute(f'SELECT count(*) FROM "{table}"').fetchone()[0]


def build_manifest(
    conn: sqlite3.Connection,
    summary: dict | None = None,
    code: dict[str, str] | None = None,
    *,
    world_available: bool | None = None,
    api_available: bool | None = None,
    oracle_available: bool | None = None,
    oracle: dict[str, Any] | None = None,
    release: dict[str, Any] | None = None,
) -> dict[str, Any]:
    """Canonical client-export manifest.

    ``world_available``/``api_available`` let the serving process report
    the layers it actually has wired (YELLOW-07-1: the manifest must not
    claim ``not_wired`` while the site serves world-layer data). The CLI
    passes neither, keeping the export-only defaults.
    ``oracle_available``/``oracle`` do the same for the Oracle layer
    (YELLOW-10-1): when the server runs with ``--oracle``, the manifest
    carries an ``oracle`` layer entry plus the ``{rules_version,
    generated_at}`` pin, so manifest layers agree with record layers.
    ``release`` (DIFF-PAGE-BRIEF §6) is the additive data-release block
    the serving process composes from the private release index; the CLI
    passes neither, keeping the export-only manifest byte-unchanged.
    """
    m = _meta(conn)
    summary = summary or {}
    tables = [
        row[0]
        for row in conn.execute("SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'")
    ]
    data_tables = [t for t in tables if t not in ("_meta", "_hotfixes")]
    data_rows = sum(_count(conn, t) for t in data_tables)
    meta_rows = _count(conn, "_meta") if "_meta" in tables else 0
    has_hotfixes = "_hotfixes" in tables
    hotfix_rows = _count(conn, "_hotfixes") if has_hotfixes else 0
    entries: dict[str, int] = {}
    if has_hotfixes:
        for action, n in conn.execute("SELECT action, count(*) FROM _hotfixes GROUP BY action"):
            entries[action] = n

    gaps = gaps_mod.load_gaps()
    export_note = None if summary else "not provided; pass --summary with export counters (runtime, storage, skipped rows, keys, errors)"

    return {
        "schema_version": 1,
        "code": code if code is not None else resolve_code_sha(),
        "product": m.get("product"),
        "build": {
            "version": m.get("build_version"),
            "build_key": m.get("build_key") or None,
            "locale": m.get("locale"),
            "source": m.get("source"),
        },
        "hotfix": {
            "status": m.get("dbcache_status") or "missing",
            "dbcache_sha256": m.get("dbcache_sha256") or None,
            "entries": entries,
            "entries_total": hotfix_rows,
            "errors_reported": summary.get("hotfix_errors"),
        },
        "tool": {
            "name": "forever-db",
            "version": m.get("tool_version"),
            "defs_origin": m.get("defs_origin"),
            "defs_wowdbdefs_commit": m.get("defs_wowdbdefs_commit"),
            "defs_sha256": m.get("defs_sha256"),
            "defs_generated_at": m.get("defs_generated_at"),
        },
        "export": {
            "runtime_s": summary.get("runtime_s"),
            "storage_bytes": summary.get("storage_bytes"),
            "skipped_rows": summary.get("skipped_rows"),
            "missing_keys": summary.get("missing_keys"),
            "client_keys_added": summary.get("client_keys_added"),
            "note": export_note,
        },
        "tables": {
            "ok": _int(m.get("tables_ok")),
            "failed": _int(m.get("tables_failed")),
            "data_rows": data_rows,
            "meta_rows": meta_rows,
            "hotfix_rows": hotfix_rows,
            "all_rows": data_rows + meta_rows + hotfix_rows,
        },
        "layers": {
            "client": "available",
            "api": "available" if api_available else "not_wired",
            "world": "available" if world_available else "not_wired",
            "derived": "available",
            **({"oracle": "available" if oracle_available else "not_wired"}
               if oracle_available is not None else {}),
        },
        **({"oracle": oracle or {}} if oracle_available else {}),
        "gaps": {
            "total": len(gaps),
            "open": sum(1 for g in gaps if g["status"] == "open"),
            "tool_limitation": sum(1 for g in gaps if g["status"] == "tool-limitation"),
            "accepted": sum(1 for g in gaps if g["status"] == "accepted"),
        },
        **({"release": release} if release is not None else {}),
    }