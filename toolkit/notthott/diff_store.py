"""Read-only loader for the private diff SQLite + publication-policy gate.

The diff artifact is produced by ``diff_exports.py`` (docs/evidence/DIFF-V0.md schema v1,
``PRAGMA user_version=1``) and stays private outside git. This module serves
*derived* aggregates and rows only — field names, verdicts, counts, pins —
never raw client values (the artifact stores hashes only) and never a bulk
export path.

Publication policy (owner ruling D1, 2026-12-23, `PLAN.md` §17,
`docs/evidence/DIFF-PAGE-BRIEF.md` §1.3/§6):

- ``live_only``   — only live-build-to-live-build diffs publishable.
- ``live_vs_era`` — live-to-live **and** the pinned Forever-vs-Era diff
  publishable, each with explicit cross-product labels (Option B).

PTR namespaces (``1.60.2.x`` dry-run artifacts) are never publishable under
any policy: the gate rejects them defensively, and no policy value exists
for them. The gate is explicit — an unconfigured policy never serves a diff.

No number on a page/API built from this module is hard-coded: pins, counts,
caveats and the field roster are all read from the artifact (the field
roster comes from the versioned engine spec ``diff_exports.KIND_SPECS``,
resolved against the artifact's own recorded column lists).
"""

from __future__ import annotations

import json
import re
import sqlite3
from pathlib import Path
from typing import Any

from .diff_exports import KIND_SPECS

POLICY_LIVE_ONLY = "live_only"
POLICY_LIVE_VS_ERA = "live_vs_era"
POLICIES = (POLICY_LIVE_ONLY, POLICY_LIVE_VS_ERA)

# Canonical display order for the five diffed kinds.
KINDS = ("item", "spell", "quest", "npc", "object")

# Verdict filter values accepted on /diff and /api/v1/diff/{kind}.
VERDICTS = ("all", "only_live", "only_era", "changed", "unchanged")

# HTML per-record page size (implementation constant; recorded in tests).
PAGE_SIZE = 50
# API page_size bounds (same rules as the browse list endpoints).
MAX_PAGE_SIZE = 100

_REQUIRED_TABLES = (
    "diff_meta", "diff_table", "diff_entity",
    "diff_kind_summary", "diff_field_status",
)

# PTR dry-run builds (1.60.2.x) are internal-only under every policy.
_PTR_BUILD_RE = re.compile(r"\A1\.60\.2\.")


class DiffStoreError(ValueError):
    """The attached artifact is missing, unreadable, or not a diff v1."""


class DiffStore:
    """Read-only view of one pinned diff artifact.

    Open per request (``with DiffStore(path) as store:``) — the artifact is
    never written here. All queries are served from the artifact's own
    aggregates; nothing is recomputed from client exports.
    """

    def __init__(self, path: str | Path) -> None:
        self.path = Path(path)
        try:
            self._conn = sqlite3.connect(
                f"{self.path.resolve().as_uri()}?mode=ro", uri=True)
        except sqlite3.Error as exc:
            raise DiffStoreError(f"diff artifact unreadable: {exc}") from exc
        self._conn.row_factory = sqlite3.Row
        try:
            self._validate()
        except Exception:
            self._conn.close()
            raise

    # -- lifecycle ---------------------------------------------------------
    def close(self) -> None:
        try:
            self._conn.close()
        except sqlite3.Error:
            pass

    def __enter__(self) -> "DiffStore":
        return self

    def __exit__(self, *exc: object) -> None:
        self.close()

    def _validate(self) -> None:
        tables = {r[0] for r in self._conn.execute(
            "SELECT name FROM sqlite_master WHERE type='table'")}
        missing = [t for t in _REQUIRED_TABLES if t not in tables]
        if missing:
            raise DiffStoreError(
                "not a diff artifact: missing tables " + ", ".join(missing))
        user_version = self._conn.execute("PRAGMA user_version").fetchone()[0]
        if user_version != 1:
            raise DiffStoreError(
                f"unsupported diff schema version {user_version} (expected 1)")
        self.meta = {r["key"]: r["value"] for r in self._conn.execute(
            "SELECT key, value FROM diff_meta")}
        for key in ("diff.tool_version", "diff.schema_version", "diff.kinds",
                    "live._meta.build_version", "era._meta.build_version"):
            if key not in self.meta:
                raise DiffStoreError(f"diff artifact lacks {key}")
        try:
            self.kinds_meta = json.loads(self.meta["diff.kinds"])
        except json.JSONDecodeError as exc:
            raise DiffStoreError("diff.kinds meta is not valid JSON") from exc
        if not isinstance(self.kinds_meta, list) or not self.kinds_meta:
            raise DiffStoreError("diff.kinds meta is empty")

    # -- pins --------------------------------------------------------------
    def _side(self, prefix: str) -> dict[str, Any]:
        m = self.meta
        return {
            "product": m.get(f"{prefix}._meta.product"),
            "version": m.get(f"{prefix}._meta.build_version"),
            "build_key": m.get(f"{prefix}._meta.build_key") or None,
            "locale": m.get(f"{prefix}._meta.locale"),
            "source": m.get(f"{prefix}._meta.source"),
            "dbcache_status": m.get(f"{prefix}._meta.dbcache_status") or "missing",
            "dbcache_sha256": m.get(f"{prefix}._meta.dbcache_sha256") or None,
            "exported_at": m.get(f"{prefix}._meta.exported_at"),
            "file_name": m.get(f"{prefix}.file_name"),
            "defs_wowdbdefs_commit": m.get(f"{prefix}._meta.defs_wowdbdefs_commit"),
        }

    @property
    def live_pin(self) -> dict[str, Any]:
        return self._side("live")

    @property
    def era_pin(self) -> dict[str, Any]:
        return self._side("era")

    @property
    def tool_version(self) -> str:
        return self.meta["diff.tool_version"]

    @property
    def schema_version(self) -> str:
        return self.meta["diff.schema_version"]

    def artifact_class(self) -> str:
        """``live_to_live`` | ``cross_product`` | ``ptr_internal``.

        Classified from the artifact's own pins. A PTR-namespace build on
        either side is ``ptr_internal`` (never publishable); differing
        products are ``cross_product`` (the Forever-vs-Era class).
        """
        live_v = self.live_pin["version"] or ""
        era_v = self.era_pin["version"] or ""
        if _PTR_BUILD_RE.match(live_v) or _PTR_BUILD_RE.match(era_v):
            return "ptr_internal"
        if self.live_pin["product"] == self.era_pin["product"]:
            return "live_to_live"
        return "cross_product"

    def stale_vs_manifest(self, served_build: str | None) -> bool:
        """True when the artifact's live pin is not the served manifest build.

        An unknown served build counts as stale: the pin cannot be confirmed,
        and an unconfirmed pin must never render as current.
        """
        live_v = self.live_pin["version"]
        return not served_build or served_build != live_v

    # -- aggregates ----------------------------------------------------------
    def kind_summary(self) -> list[dict[str, Any]]:
        """Per-kind verdict counts, in canonical display order."""
        rows: dict[str, dict[str, int]] = {}
        for r in self._conn.execute(
                "SELECT kind, verdict, count FROM diff_kind_summary"):
            rows.setdefault(r["kind"], {})[r["verdict"]] = r["count"]
        out = []
        for kind in self.kinds_meta:
            counts = rows.get(kind, {})
            ol = counts.get("only_live", 0)
            oe = counts.get("only_era", 0)
            ch = counts.get("changed", 0)
            un = counts.get("unchanged", 0)
            out.append({
                "kind": kind, "only_live": ol, "only_era": oe,
                "changed": ch, "unchanged": un,
                "total": ol + oe + ch + un,
            })
        return out

    def field_rows(self) -> list[dict[str, Any]]:
        """Raw ``diff_field_status`` rows (the API passthrough)."""
        return [
            {"kind": r["kind"], "field": r["field"],
             "status": r["status"], "count": r["count"]}
            for r in self._conn.execute(
                "SELECT kind, field, status, count FROM diff_field_status "
                "ORDER BY kind, field, status")
        ]

    def _tables_on_side(self, side: str) -> dict[str, list[str]]:
        """{table: column names} for tables present on ``side`` (live/era)."""
        out: dict[str, list[str]] = {}
        rows_col = "live_rows" if side == "live" else "era_rows"
        cols_col = ("live_column_names_json" if side == "live"
                    else "era_column_names_json")
        for r in self._conn.execute(
                f"SELECT table_name, {rows_col} AS rows_n, {cols_col} AS cols "
                "FROM diff_table"):
            if r["rows_n"] is not None:
                try:
                    out[r["table_name"]] = json.loads(r["cols"])
                except (json.JSONDecodeError, TypeError):
                    out[r["table_name"]] = []
        return out

    def field_breakdown(self) -> list[dict[str, Any]]:
        """Per kind/spec-field comparison status, resolved from the artifact.

        A field whose columns are absent on both sides is reported
        ``not_compared`` ("column absent on both sides") — never as zero.
        Resolution mirrors the engine: first candidate column found on the
        resolved source table (case-insensitive), per side.
        """
        status_rows: dict[tuple[str, str], dict[str, int]] = {}
        for r in self._conn.execute(
                "SELECT kind, field, status, count FROM diff_field_status"):
            status_rows.setdefault((r["kind"], r["field"]), {})[r["status"]] = r["count"]
        live_tables = self._tables_on_side("live")
        era_tables = self._tables_on_side("era")
        out: list[dict[str, Any]] = []
        for kind in self.kinds_meta:
            spec = KIND_SPECS.get(kind)
            if spec is None:
                continue
            for field, _options in spec["fields"]:
                resolved_live = _field_resolved(field, spec, live_tables, "live")
                resolved_era = _field_resolved(field, spec, era_tables, "era")
                counts = status_rows.get((kind, field), {})
                if not resolved_live and not resolved_era:
                    state = "not_compared"
                elif resolved_live and resolved_era:
                    state = "compared"
                elif resolved_live:
                    state = "live_only_side"
                else:
                    state = "other_only_side"
                out.append({
                    "kind": kind, "field": field, "state": state,
                    "changed": counts.get("changed", 0),
                    "only_live": counts.get("only-live", 0),
                    "only_era": counts.get("only-era", 0),
                })
        return out

    def census(self) -> dict[str, Any]:
        """Table census: status counts, skipped tables + reasons, top deltas."""
        shared = live_only = era_only = 0
        skipped: list[dict[str, str]] = []
        deltas: list[dict[str, Any]] = []
        for r in self._conn.execute(
                "SELECT table_name, status, both, only_live, only_era, changed, "
                "id_column_live, id_column_era FROM diff_table"):
            status = r["status"]
            if status == "shared":
                shared += 1
            elif status == "live_only":
                live_only += 1
            elif status == "era_only":
                era_only += 1
            if status == "shared" and r["both"] is None:
                if not r["id_column_live"] or not r["id_column_era"]:
                    reason = "no ID column on one side"
                else:
                    reason = "ID columns differ beyond case"
                skipped.append({"table": r["table_name"], "reason": reason})
            if r["both"] is not None:
                deltas.append({
                    "table": r["table_name"], "both": r["both"],
                    "changed": r["changed"], "only_live": r["only_live"],
                    "only_era": r["only_era"],
                })
        deltas.sort(key=lambda d: (
            -(d["changed"] + d["only_live"] + d["only_era"]), d["table"]))
        return {
            "shared": shared, "live_only": live_only, "era_only": era_only,
            "skipped": skipped, "top_deltas": deltas[:10],
        }

    def shared_column_mismatch_count(self) -> int:
        """Shared tables whose column lists differ between the two sides."""
        n = 0
        for r in self._conn.execute(
                "SELECT only_live_columns, only_era_columns FROM diff_table "
                "WHERE status = 'shared'"):
            if (r["only_live_columns"] or 0) > 0 or (r["only_era_columns"] or 0) > 0:
                n += 1
        return n

    # -- per-record rows -----------------------------------------------------
    def has_kind(self, kind: str) -> bool:
        return kind in self.kinds_meta

    def entities(self, kind: str, verdict: str, page: int,
                 page_size: int) -> tuple[list[dict[str, Any]], int]:
        """One page of per-record verdicts, ordered by the artifact's own
        deterministic insert order (rowid), which is the engine's id sort.

        Returns ``(rows, total)``. Rows carry field *names* only — the
        artifact stores hashes, never values, and this never reaches back
        into the client exports.
        """
        where = "WHERE kind = ?"
        args: list[Any] = [kind]
        if verdict != "all":
            where += " AND verdict = ?"
            args.append(verdict)
        total = self._conn.execute(
            f"SELECT count(*) FROM diff_entity {where}", args).fetchone()[0]
        rows: list[dict[str, Any]] = []
        if page * page_size > 0 and (page - 1) * page_size < total:
            cur = self._conn.execute(
                f"SELECT entity_id, verdict, changed_fields_json FROM diff_entity "
                f"{where} ORDER BY rowid LIMIT ? OFFSET ?",
                (*args, page_size, (page - 1) * page_size))
            for r in cur:
                try:
                    fields = json.loads(r["changed_fields_json"])
                except json.JSONDecodeError:
                    fields = {}
                rows.append({
                    "kind": kind,
                    "entity_id": r["entity_id"],
                    "verdict": r["verdict"],
                    "changed_fields": sorted(fields),
                })
        return rows, total

    # -- caveats ---------------------------------------------------------------
    def caveats(self) -> list[str]:
        """Deterministic honesty caveats that ride along with every value."""
        out: list[str] = []
        cls = self.artifact_class()
        live, era = self.live_pin, self.era_pin
        if cls == "cross_product":
            out.append(
                f"Different product/branch — this is not a like-for-like build "
                f"delta ({live['product']} vs {era['product']}).")
        if live["dbcache_status"] != era["dbcache_status"]:
            out.append(
                f"Hotfix boundary: the live side carries dbcache "
                f"{live['dbcache_status']}, the other side {era['dbcache_status']} "
                f"— some 'changed' rows may reflect the hotfix layer, not "
                f"branch differences.")
        mismatch = self.shared_column_mismatch_count()
        if mismatch:
            out.append(
                f"{mismatch} shared tables differ in column lists; comparison "
                f"uses the intersection of column names, keyed by id.")
        out.append(
            "Quest/NPC field coverage is partial by construction: a field whose "
            "columns are absent on one side is reported as not-compared or "
            "one-side-only, never as zero.")
        return out


def _field_resolved(field: str, spec: dict[str, Any],
                    tables: dict[str, list[str]], side: str) -> bool:
    """Whether ``field`` resolves on ``side`` — mirrors the engine's
    per-side source/field resolution against the artifact's recorded tables.
    """
    resolved_sources: list[str | None] = []
    for candidates, _join in spec["sources"]:
        resolved_sources.append(next(
            (c for c in candidates if c in tables), None))
    for _field, options in spec["fields"]:
        if _field != field:
            continue
        for src_idx, candidates in options:
            table = resolved_sources[src_idx]
            if table is None:
                continue
            cols = {c.lower() for c in tables.get(table, [])}
            if any(cand.lower() in cols for cand in candidates):
                return True
        return False
    return False


def policy_decision(store: DiffStore, policy: str | None
                    ) -> tuple[bool, str, str]:
    """The publication gate — explicit, never a silent fallback.

    Returns ``(publishable, code, message)``. ``code`` is "" when the diff
    may be served; otherwise an honest machine code for the 503 body/page.
    """
    if not policy:
        return False, "policy_unconfigured", (
            "Diff publish policy is not configured; no diff is served until "
            "an operator records one (live_only or live_vs_era).")
    if policy not in POLICIES:
        return False, "policy_invalid", (
            f"Unknown diff publish policy '{policy}'.")
    cls = store.artifact_class()
    if cls == "ptr_internal":
        return False, "ptr_internal_only", (
            "The attached artifact involves a PTR-namespace build; PTR diffs "
            "stay internal-only under every policy.")
    if policy == POLICY_LIVE_ONLY and cls != "live_to_live":
        return False, "policy_live_only", (
            "No publishable live-to-live diff is attached; the attached "
            "artifact is a cross-product (Forever-vs-Era) diff, which the "
            "live_only policy does not publish.")
    return True, "", ""