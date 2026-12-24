"""Data-release identity: ``vYYYY.M.P`` release records (DIFF-PAGE-BRIEF §6).

The release metadata JSON is a **private artifact outside git** (path passed
to the server via ``--release-index``). The server renders exactly what the
index records — never a fabricated id, never a stale one. The loader is
strict: a malformed id, duplicate id, backwards ``created_at``, unknown
``repin_trigger`` or policy value rejects the whole index (the server fails
fast at startup; routes never show a partial index).

Release record shape (all values operator-recorded at release creation):

``id`` (``vYYYY.M.P``, monotonic, never reused) · ``created_at`` (ISO-8601
UTC) · ``build`` (product/version/build_key/locale/hotfix) · ``layers[]``
(client/world/oracle/rules artifact pins: artifact id, layer, source type,
commit/release/namespace, target build, retrieved_at, sha256) · ``diff``
(``{id, schema_version, live, era, sha256, policy}`` or null) ·
``repin_trigger`` · ``policy`` (``{diff_publish: live_only|live_vs_era}``).

Optional record keys render as ``not recorded`` on the page — distinct from
``present`` and from ``not applicable``.
"""

from __future__ import annotations

import hashlib
import json
import re
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

# vYYYY.M.P — month 1-12, patch 0-9999; padding of M/P is accepted, the
# semantic ranges are enforced.
RELEASE_ID_RE = re.compile(r"\Av\d{4}\.\d{1,2}\.\d{1,4}\Z")

REPIN_TRIGGERS = (
    "build-pin-change",
    "layer-reimport",
    "rules-version-change",
    "other",
)

POLICY_VALUES = ("live_only", "live_vs_era")

_REQUIRED_RELEASE_KEYS = (
    "id", "created_at", "build", "layers", "diff", "repin_trigger", "policy",
)


class ReleaseIndexError(ValueError):
    """The release metadata index is malformed; the loader rejects it whole."""


def valid_release_id(rid: Any) -> bool:
    if not isinstance(rid, str) or not RELEASE_ID_RE.match(rid):
        return False
    parts = rid.split(".")
    month = int(parts[1])
    return 1 <= month <= 12


def _parse_created_at(value: Any) -> datetime | None:
    if not isinstance(value, str):
        return None
    text = value.strip()
    if text.endswith(("Z", "z")):
        text = text[:-1] + "+00:00"
    try:
        dt = datetime.fromisoformat(text)
    except ValueError:
        return None
    if dt.tzinfo is None:
        dt = dt.replace(tzinfo=timezone.utc)
    return dt


def load_release_index(path: str | Path) -> list[dict[str, Any]]:
    """Load + validate the private release index; returns releases in order.

    Raises :class:`ReleaseIndexError` on any malformed input (the message
    names the offending record for the operator; it is never rendered on a
    public page).
    """
    p = Path(path)
    try:
        raw = p.read_text(encoding="utf-8")
    except OSError as exc:
        raise ReleaseIndexError(
            f"release index unreadable ({exc.__class__.__name__})") from exc
    try:
        doc = json.loads(raw)
    except json.JSONDecodeError as exc:
        raise ReleaseIndexError(
            f"release index is not valid JSON: {exc}") from exc
    if not isinstance(doc, dict) or not isinstance(doc.get("releases"), list):
        raise ReleaseIndexError(
            "release index must be an object with a 'releases' array")
    releases: list[dict[str, Any]] = []
    seen_ids: set[str] = set()
    last_dt: datetime | None = None
    for i, rel in enumerate(doc["releases"]):
        where = f"release #{i + 1}"
        if not isinstance(rel, dict):
            raise ReleaseIndexError(f"{where}: not an object")
        missing = [k for k in _REQUIRED_RELEASE_KEYS if k not in rel]
        if missing:
            raise ReleaseIndexError(
                f"{where}: missing keys {', '.join(missing)}")
        rid = rel["id"]
        if not valid_release_id(rid):
            raise ReleaseIndexError(
                f"{where}: id {rid!r} does not match vYYYY.M.P")
        if rid in seen_ids:
            raise ReleaseIndexError(f"{where}: duplicate release id {rid}")
        seen_ids.add(rid)
        dt = _parse_created_at(rel["created_at"])
        if dt is None:
            raise ReleaseIndexError(
                f"{where}: created_at {rel['created_at']!r} is not ISO-8601")
        if last_dt is not None and dt < last_dt:
            raise ReleaseIndexError(
                f"{where}: created_at goes backwards (releases are monotonic)")
        last_dt = dt
        build = rel["build"]
        if (not isinstance(build, dict) or not build.get("product")
                or not build.get("version")):
            raise ReleaseIndexError(
                f"{where}: build must be an object carrying product and version")
        if not isinstance(rel["layers"], list):
            raise ReleaseIndexError(f"{where}: layers must be a list")
        if not all(isinstance(layer, dict) for layer in rel["layers"]):
            raise ReleaseIndexError(f"{where}: every layer must be an object")
        if rel["diff"] is not None and not isinstance(rel["diff"], dict):
            raise ReleaseIndexError(f"{where}: diff must be an object or null")
        if rel["repin_trigger"] not in REPIN_TRIGGERS:
            raise ReleaseIndexError(
                f"{where}: repin_trigger {rel['repin_trigger']!r} unknown "
                f"(expected one of {', '.join(REPIN_TRIGGERS)})")
        policy = rel["policy"]
        if (not isinstance(policy, dict)
                or policy.get("diff_publish") not in POLICY_VALUES):
            raise ReleaseIndexError(
                f"{where}: policy.diff_publish must be one of "
                f"{', '.join(POLICY_VALUES)}")
        releases.append(rel)
    return releases


def current_release(releases: list[dict[str, Any]] | None
                    ) -> dict[str, Any] | None:
    """The release the drawer/manifest/footer show: the last recorded one.

    The loader guarantees ``created_at`` monotonicity, so the last record is
    the current release; ``None`` when no release metadata is attached.
    """
    if not releases:
        return None
    return releases[-1]


LAYER_HANDLER_ATTRS: tuple[tuple[str, str], ...] = (
    ("client", "db_path"),
    ("world", "world_db"),
    ("oracle", "oracle_db"),
    ("eglink", "eglink_db"),
    ("annot", "annot_db"),
)


def hash_file_sha256(path: str | Path) -> str:
    """Compute hex sha256 of a file in 1 MiB chunks."""
    h = hashlib.sha256()
    with open(path, "rb") as fh:
        for chunk in iter(lambda: fh.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def snapshot_served_digests(
    paths: dict[str, str | Path | None],
    precomputed_sha: dict[str, str | None] | None = None,
) -> dict[str, dict[str, Any]]:
    """Snapshot sha256 + (size, mtime_ns) once per server start for served paths."""
    digests: dict[str, dict[str, Any]] = {}
    pre = precomputed_sha or {}
    for layer, raw_path in paths.items():
        if not raw_path:
            continue
        p = Path(raw_path)
        try:
            st = p.stat()
            sha = pre.get(layer)
            if sha is None:
                sha = hash_file_sha256(p)
            digests[layer] = {
                "path": str(p),
                "name": p.name,
                "sha256": sha,
                "size": st.st_size,
                "mtime_ns": st.st_mtime_ns,
            }
        except OSError:
            digests[layer] = {
                "path": str(p),
                "name": p.name,
                "sha256": None,
                "size": None,
                "mtime_ns": None,
            }
    return digests


def check_diff_pin(
    rel_diff: dict[str, Any] | None,
    diff_db: str | Path | None,
    diff_sha: str | None,
    diff_stat_state: str | None = None,
) -> dict[str, Any]:
    """Compare a release's diff pin against the attached diff artifact.

    Shared by ``release_manifest_block`` and ``served_checks`` so
    ``manifest.release.diff_available`` and the detail page use one source.
    """
    if not isinstance(rel_diff, dict) or not rel_diff:
        return {
            "pin": "diff",
            "label": "diff",
            "status": "not_recorded",
            "release": "",
            "served": Path(diff_db).stem if diff_db else "",
        }
    rel_id = str(rel_diff.get("id") or "")
    rel_sha = rel_diff.get("sha256") or None
    if not diff_db:
        entry: dict[str, Any] = {
            "pin": "diff",
            "label": "diff",
            "status": "not_checked",
            "release": rel_id,
            "served": "",
        }
        if rel_sha:
            entry["release_sha256"] = rel_sha
        return entry
    stem = Path(diff_db).stem
    if diff_stat_state in ("changed", "unreadable"):
        status = "unverified"
    elif rel_sha and diff_sha:
        status = "match" if rel_sha == diff_sha else "mismatch"
    elif rel_id:
        status = "match" if rel_id == stem else "mismatch"
    else:
        status = "not_recorded"
    entry = {
        "pin": "diff",
        "label": "diff",
        "status": status,
        "release": rel_id,
        "served": stem,
    }
    if rel_sha:
        entry["release_sha256"] = rel_sha
    if diff_sha:
        entry["served_sha256"] = diff_sha
    return entry


def served_checks(
    rel: dict[str, Any],
    current: dict[str, Any] | None,
    served_build: dict[str, str | None] | None,
    served_layers: dict[str, dict[str, Any] | None],
    diff_db: str | Path | None = None,
    diff_sha: str | None = None,
    diff_stat_state: str | None = None,
) -> dict[str, Any]:
    """Compute pin-vs-served checks for a release (pure; no I/O)."""
    if current is None or rel.get("id") != current.get("id"):
        return {
            "release_current": False,
            "ok": None,
            "matched": None,
            "total": None,
            "checks": [],
        }

    checks: list[dict[str, Any]] = []

    b = rel.get("build") or {}
    rel_ver = str(b.get("version") or "")
    rel_key = b.get("build_key") or None
    srv_ver = str((served_build or {}).get("version") or "")
    srv_key = (served_build or {}).get("build_key") or None
    if not rel_ver or not rel_key:
        b_status = "not_recorded"
    elif not srv_ver or not srv_key:
        b_status = "unverified"
    elif rel_ver == srv_ver and rel_key == srv_key:
        b_status = "match"
    else:
        b_status = "mismatch"
    checks.append({
        "pin": "build",
        "label": "build",
        "status": b_status,
        "release": rel_ver,
        "served": srv_ver,
    })

    for layer in rel.get("layers") or []:
        label = str(layer.get("layer") or "")
        rel_artifact = str(layer.get("artifact") or "")
        rel_sha = layer.get("sha256") or None
        srv = served_layers.get(label)
        srv_sha = None
        if srv is None:
            l_status = "not_checked"
            srv_name = ""
        elif not rel_sha:
            l_status = "not_recorded"
            srv_name = str(srv.get("name") or "")
            srv_sha = srv.get("sha256")
        elif srv.get("status") in ("changed", "unreadable") or not srv.get("sha256"):
            l_status = "unverified"
            srv_name = str(srv.get("name") or "")
        else:
            srv_name = str(srv.get("name") or "")
            srv_sha = srv["sha256"]
            l_status = "match" if rel_sha == srv_sha else "mismatch"
        entry: dict[str, Any] = {
            "pin": "layer",
            "label": label,
            "status": l_status,
            "release": rel_artifact,
            "served": srv_name,
        }
        if rel_sha:
            entry["release_sha256"] = rel_sha
        if srv_sha:
            entry["served_sha256"] = srv_sha
        checks.append(entry)

    rel_diff = rel.get("diff")
    if isinstance(rel_diff, dict) and rel_diff:
        checks.append(check_diff_pin(rel_diff, diff_db, diff_sha, diff_stat_state))

    total = len(checks)
    matched = sum(1 for c in checks if c["status"] == "match")
    return {
        "release_current": True,
        "ok": matched == total,
        "matched": matched,
        "total": total,
        "checks": checks,
    }


class PinCheckError(RuntimeError):
    """Strict boot pin check refused to start on a confirmed mismatch."""


def served_mismatch_text(
    check: dict[str, Any],
    rel: dict[str, Any],
    served_build: dict[str, str | None] | None,
) -> str:
    """One mismatch clause: ``release pins X; this server serves Y``.

    Shared by the boot stderr line, the index banner and the S1 detail
    rows so the same fact cannot drift between surfaces.
    """
    rel_val = check["release"]
    srv_val = check["served"]
    if check["pin"] == "build":
        rel_key = (rel.get("build") or {}).get("build_key") or ""
        srv_key = (served_build or {}).get("build_key") or ""
        if rel_val == srv_val and rel_key and srv_key:
            return (
                f"release pins {rel_val} (key {rel_key[:8]}…); "
                f"this server serves {srv_val} (key {srv_key[:8]}…)"
            )
        return f"release pins {rel_val}; this server serves {srv_val}"
    rel_sha = check.get("release_sha256") or ""
    srv_sha = check.get("served_sha256") or ""
    if rel_val == srv_val and rel_sha and srv_sha:
        return (
            f"release pins {rel_val} sha256 {rel_sha[:8]}…; "
            f"this server serves {srv_val} sha256 {srv_sha[:8]}…"
        )
    return f"release pins {rel_val}; this server serves {srv_val}"


def pin_check_state(served_check: dict[str, Any] | None) -> str:
    """Classify an evaluated current-release served_check.

    ``all_match`` (ok), ``mismatch`` (confirmed contradiction), ``incomplete``
    (not ok, no confirmed contradiction) or ``not_configured``.
    """
    if not served_check or not served_check.get("release_current"):
        return "not_configured"
    checks = served_check.get("checks") or []
    if any(c.get("status") == "mismatch" for c in checks):
        return "mismatch"
    if served_check.get("ok"):
        return "all_match"
    return "incomplete"


def pin_check_line(
    served_check: dict[str, Any],
    rel: dict[str, Any],
    served_build: dict[str, str | None] | None,
) -> str:
    """The one-line boot stderr summary (RELEASE-PIN-PREFLIGHT §3.3/§6.3)."""
    rid = rel["id"]
    matched = served_check["matched"]
    total = served_check["total"]
    checks = served_check.get("checks") or []
    mismatches = [c for c in checks if c.get("status") == "mismatch"]
    if mismatches:
        clauses = ", ".join(
            f"{c['label']}: {served_mismatch_text(c, rel, served_build)}"
            for c in mismatches
        )
        return f"notthott: pins vs served {rid}: {matched} of {total} match — {clauses}."
    others = [c for c in checks if c.get("status") != "match"]
    if others:
        labels = ", ".join(str(c.get("label") or "") for c in others)
        return (
            f"notthott: pins vs served {rid}: {matched} of {total} match; "
            f"{len(others)} could not be verified ({labels})."
        )
    return f"notthott: pins vs served {rid}: {matched} of {total} match."