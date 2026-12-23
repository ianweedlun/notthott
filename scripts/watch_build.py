#!/usr/bin/env python3
"""Watch the WoW: Forever live build advertised by Blizzard's patch service.

Source: Blizzard's NGDP version metadata, BPSV plaintext table at
``https://us.version.battle.net/v2/products/wowf/versions`` (HTTPS; fallback
``eu.version.battle.net``, then the legacy ``http://{us,eu}.patch.battle.net:1119``
hosts). The ``VersionsName`` column of the ``us`` row is the live build string
(``1.60.1.71619`` today); ``BuildId`` / ``BuildConfig`` match the export
manifest's ``_meta.build_version`` / ``_meta.build_key``.

Stdlib only. Output contract:

* unchanged                -> print nothing, exit 0
* new build (first sight)  -> print one line ``old → new``, exit 0
* same new build again     -> print nothing, exit 0 (watermark in state file)
* fetch/parse/state error  -> one diagnostic line on stderr, exit 2; the state
                              file is left untouched so the next good run can
                              still alert.

The baseline is the ``build`` recorded in the state file; when there is no
state file yet it is the pinned build read from the export manifest's ``_meta``
table (``wowf-1.60.1.71619.sqlite``), or ``PINNED_BUILD_FALLBACK`` if the
manifest is absent. All defaults target this repo's real data:
``/home/ian/notthott-data/wowf-1.60.1.71619.sqlite`` and
``/home/ian/notthott-data/build-watch.json``.

Exit codes: 0 ok (including change), 2 fetch/parse/config/state failure.
"""

from __future__ import annotations

import argparse
import json
import os
import re
import sqlite3
import sys
import tempfile
import urllib.error
import urllib.parse
import urllib.request
from datetime import datetime, timezone
from pathlib import Path

DEFAULT_DATA_DIR = Path("/home/ian/notthott-data")
DEFAULT_MANIFEST_NAME = "wowf-1.60.1.71619.sqlite"
DEFAULT_STATE_NAME = "build-watch.json"
PRODUCT = "wowf"  # live WoW: Forever; PTR is a different NGDP product, not watched
# Used only when the pinned export manifest is not on disk. Keep in sync with
# _meta.build_version of the pinned export.
PINNED_BUILD_FALLBACK = "1.60.1.71619"

PATCH_PORT = 1119
# Tried in order; the first two are TLS (BPSV v2), the last two are the legacy
# plaintext patch hosts kept as a fallback.
VERSION_URLS = (
    "https://us.version.battle.net/v2/products/{product}/versions",
    "https://eu.version.battle.net/v2/products/{product}/versions",
    "http://us.patch.battle.net:{port}/{product}/versions",
    "http://eu.patch.battle.net:{port}/{product}/versions",
)
DEFAULT_TIMEOUT = 15.0
USER_AGENT = "notthott-build-watch/1 (+https://github.com/ianweedlun/notthott)"

BUILD_RE = re.compile(r"^\d+\.\d+\.\d+\.\d+$")


class WatchError(RuntimeError):
    """Expected operational failure: one stderr line, exit 2."""


def source_urls(product: str = PRODUCT) -> tuple[str, ...]:
    return tuple(u.format(product=product, port=PATCH_PORT) for u in VERSION_URLS)


def parse_versions(text: str) -> dict:
    """Parse an NGDP ``<product>/versions`` table into the ``us`` row.

    The table is pipe-delimited with a ``Name!TYPE:size|...`` header, optional
    ``## seqn = N`` comment lines, then region rows. Field order is read from
    the header rather than hard-coded.
    """
    header: list[str] | None = None
    rows: list[dict[str, str]] = []
    for raw in text.splitlines():
        line = raw.strip()
        if not line or line.startswith("##"):
            continue
        parts = line.split("|")
        if header is None:
            header = [col.split("!", 1)[0].strip() for col in parts]
            continue
        if len(parts) != len(header):
            raise WatchError(
                f"malformed versions row ({len(parts)} cols, expected {len(header)})"
            )
        rows.append(dict(zip(header, parts)))

    if header is None or not rows:
        raise WatchError("empty or headerless versions response")
    for required in ("Region", "VersionsName", "BuildId", "BuildConfig", "ProductConfig"):
        if required not in header:
            raise WatchError(f"versions response missing column {required}")

    row = next((r for r in rows if r["Region"].lower() == "us"), rows[0])
    version = row["VersionsName"].strip()
    if not BUILD_RE.match(version):
        raise WatchError(f"unexpected VersionsName value: {version!r}")
    try:
        build_id = int(row["BuildId"])
    except ValueError as exc:
        raise WatchError(f"unexpected BuildId value: {row['BuildId']!r}") from exc
    return {
        "region": row["Region"],
        "version": version,
        "build_id": build_id,
        "build_config": row["BuildConfig"],
        "product_config": row["ProductConfig"],
    }


def fetch_live_build(
    timeout: float, urls: tuple[str, ...] | None = None
) -> tuple[dict, str]:
    """Fetch the current live build, trying each source URL in order."""
    errors: list[str] = []
    for url in urls or source_urls():
        req = urllib.request.Request(url, headers={"User-Agent": USER_AGENT})
        try:
            with urllib.request.urlopen(req, timeout=timeout) as resp:
                if resp.status != 200:
                    errors.append(f"{url}: HTTP {resp.status}")
                    continue
                text = resp.read(65536).decode("utf-8", errors="replace")
            return parse_versions(text), url
        except WatchError as exc:
            errors.append(f"{url}: {exc}")
        except urllib.error.HTTPError as exc:
            errors.append(f"{url}: HTTP {exc.code}")
        except (urllib.error.URLError, TimeoutError, OSError) as exc:
            errors.append(f"{url}: {exc}")
    raise WatchError("fetch failed: " + "; ".join(errors))


def read_pinned_build(manifest: Path, *, explicit: bool) -> tuple[str, str]:
    """Return ``(build, source)`` for the pinned export, or the fallback constant.

    An explicitly requested manifest must exist and must be a ``wowf`` export.
    The default manifest is optional: if it is gone we fall back to the
    compiled-in constant. A manifest for another product (e.g. classic era) is
    never silently accepted as the wowf pin.
    """
    if not manifest.is_file():
        if explicit:
            raise WatchError(f"manifest not found: {manifest}")
        return PINNED_BUILD_FALLBACK, "constant"
    uri = "file:" + urllib.parse.quote(str(manifest.resolve())) + "?mode=ro"
    try:
        con = sqlite3.connect(uri, uri=True)
        try:
            meta = dict(con.execute("SELECT key, value FROM _meta").fetchall())
        finally:
            con.close()
    except sqlite3.Error as exc:
        if explicit:
            raise WatchError(f"cannot read _meta from {manifest}: {exc}") from exc
        return PINNED_BUILD_FALLBACK, "constant"
    meta_product = str(meta.get("product", "")).strip()
    if meta_product and meta_product != PRODUCT:
        raise WatchError(
            f"manifest {manifest.name} is product {meta_product!r}, not {PRODUCT!r}"
        )
    build = str(meta.get("build_version", "")).strip()
    if not BUILD_RE.match(build):
        raise WatchError(f"manifest {manifest.name} has no usable _meta.build_version")
    return build, f"manifest:{manifest.name}"


def load_state(path: Path) -> dict | None:
    """Load the watermark state; ``None`` when absent. Corrupt state is fatal."""
    try:
        raw = path.read_text(encoding="utf-8")
    except FileNotFoundError:
        return None
    except OSError as exc:
        raise WatchError(f"cannot read state {path}: {exc}") from exc
    try:
        state = json.loads(raw)
    except ValueError as exc:
        raise WatchError(f"state file {path} is not valid JSON: {exc}") from exc
    if not isinstance(state, dict) or not BUILD_RE.match(str(state.get("build", ""))):
        raise WatchError(f"state file {path} has no valid 'build' field")
    return state


def save_state(path: Path, state: dict) -> None:
    """Atomically replace the state file (tmpfile in same dir + os.replace)."""
    path.parent.mkdir(parents=True, exist_ok=True)
    fd, tmp_name = tempfile.mkstemp(prefix=f".{path.name}.", dir=str(path.parent))
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as fh:
            json.dump(state, fh, indent=2, sort_keys=True)
            fh.write("\n")
            fh.flush()
            os.fsync(fh.fileno())
        os.replace(tmp_name, path)
    except BaseException:
        try:
            os.unlink(tmp_name)
        except OSError:
            pass
        raise


def now_utc() -> str:
    return datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def emit_alert(line: str) -> None:
    """Write exactly one UTF-8 line to stdout, regardless of locale."""
    data = (line + "\n").encode("utf-8")
    sys.stdout.buffer.write(data)
    sys.stdout.buffer.flush()


def parse_args(argv: list[str] | None = None) -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description=(
            "Watch the WoW: Forever live build (NGDP product wowf) on Blizzard's "
            "version service (HTTPS BPSV v2, legacy patch hosts as fallback). "
            "Silent when unchanged; one 'old → new' line when a new build "
            "appears. PTR (wow_classic_beta) is not watched."
        )
    )
    parser.add_argument(
        "--manifest",
        default=None,
        help=(
            "Pinned export sqlite to read _meta.build_version from "
            f"(default: {DEFAULT_DATA_DIR / DEFAULT_MANIFEST_NAME}; "
            f"falls back to the constant {PINNED_BUILD_FALLBACK} if absent)"
        ),
    )
    parser.add_argument(
        "--state",
        default=None,
        help=f"Watermark JSON file (default: {DEFAULT_DATA_DIR / DEFAULT_STATE_NAME})",
    )
    parser.add_argument(
        "--timeout",
        type=float,
        default=DEFAULT_TIMEOUT,
        help=f"Per-URL HTTP timeout in seconds (default: {DEFAULT_TIMEOUT:g})",
    )
    return parser.parse_args(argv)


def main(argv: list[str] | None = None) -> int:
    args = parse_args(argv)

    if args.manifest is not None:
        manifest = Path(args.manifest).expanduser()
        pinned, pinned_source = read_pinned_build(manifest, explicit=True)
    else:
        manifest = DEFAULT_DATA_DIR / DEFAULT_MANIFEST_NAME
        pinned, pinned_source = read_pinned_build(manifest, explicit=False)

    state_path = (
        Path(args.state).expanduser()
        if args.state
        else DEFAULT_DATA_DIR / DEFAULT_STATE_NAME
    )
    state = load_state(state_path)

    current, url = fetch_live_build(args.timeout)
    version = current["version"]

    have_state = state is not None and state.get("product") == PRODUCT
    baseline = str(state["build"]) if have_state else pinned
    baseline_source = "state" if have_state else pinned_source

    base_state = {
        "product": PRODUCT,
        "build": version,
        "build_id": current["build_id"],
        "build_config": current["build_config"],
        "product_config": current["product_config"],
        "region": current["region"],
        "source_url": url,
        "observed_at": now_utc(),
        "pinned_build": pinned,
        "pinned_source": pinned_source,
    }

    if version == baseline:
        # No change. Write the state only if there was none so the baseline is
        # recorded; otherwise leave it untouched (no mtime churn).
        if not have_state or state.get("build") != version:
            save_state(state_path, base_state)
        return 0

    # Change: print first, then persist. A crash between the two re-alerts
    # (at-least-once) rather than silently dropping a new build.
    emit_alert(f"{PRODUCT} live build changed: {baseline} → {version}")
    save_state(state_path, base_state)
    return 0


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except WatchError as exc:
        line = f"watch_build: {exc}"
        try:
            sys.stderr.buffer.write((line + "\n").encode("utf-8", errors="replace"))
            sys.stderr.buffer.flush()
        except Exception:
            pass
        raise SystemExit(2)
