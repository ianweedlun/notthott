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