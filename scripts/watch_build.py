#!/usr/bin/env python3
"""Watch the WoW: Forever live build advertised by Blizzard's NGDP service.

Source: Blizzard's NGDP version metadata, BPSV table over TLS at
``https://us.version.battle.net/v2/products/wowf/versions`` (fallback
``https://eu.version.battle.net/v2/products/wowf/versions``). Fail-closed TLS
only — plaintext legacy patch hosts are not used on the wake path (ruling D4).

Stdlib only. Stateless in both modes (no watermark JSON file; the Hermes cron
monitor's stdout hash is the sole change detector per rulings D1–D3):

* ``--monitor`` (Hermes cron monitor source; does not read the pin):
  prints one stable line ``BUILD-CURRENT <live>`` on stdout, exit 0.
* ``--status`` (operator CLI; compares live to the served pin manifest):
  prints ``BUILD-UNCHANGED <live>`` when ``(version, build_config)`` match
  ``_meta.(build_version, build_key)``, or
  ``BUILD-CHANGED <live> (served <pin>, build_config <hex>)`` when they differ,
  exit 0.
* any fetch/parse/baseline error in either mode:
  prints ``BUILD-UNKNOWN <reason>`` on stderr (nothing on stdout), exit 2.

Default baseline manifest: ``/home/ian/notthott-data/wowf-1.60.1.71619.sqlite``.
"""

from __future__ import annotations

import argparse
import re
import sqlite3
import sys
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

DEFAULT_DATA_DIR = Path("/home/ian/notthott-data")
DEFAULT_MANIFEST_NAME = "wowf-1.60.1.71619.sqlite"
PRODUCT = "wowf"  # live WoW: Forever; PTR (wow_classic_beta) is not watched

# TLS-only wake sources (fail closed on error; no plaintext fallback).
VERSION_URLS = (
    "https://us.version.battle.net/v2/products/{product}/versions",
    "https://eu.version.battle.net/v2/products/{product}/versions",
)
DEFAULT_TIMEOUT = 10.0
USER_AGENT = "notthott-build-watch/2 (+https://github.com/ianweedlun/notthott)"

BUILD_RE = re.compile(r"^\d+\.\d+\.\d+\.\d+$")
HEX32_RE = re.compile(r"^[0-9a-fA-F]{32}$")
REQUIRED_COLUMNS = frozenset(
    {"Region", "BuildConfig", "CDNConfig", "BuildId", "VersionsName", "ProductConfig"}
)


class WatchError(RuntimeError):
    """Expected operational failure: one BUILD-UNKNOWN stderr line, exit 2."""


def source_urls(product: str = PRODUCT) -> tuple[str, ...]:
    return tuple(u.format(product=product) for u in VERSION_URLS)


def parse_versions(text: str) -> dict:
    """Parse an NGDP ``<product>/versions`` table into the ``us`` row.

    The table is pipe-delimited with a ``Name!TYPE:size|...`` header, optional
    ``## seqn = N`` comment lines, then region rows. Field order is read from
    the header rather than hard-coded. Keys only on ``VersionsName``,
    ``BuildId``, and ``BuildConfig`` (ignores ``seqn`` and ``CDNConfig``).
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
    missing = REQUIRED_COLUMNS - set(header)
    if missing:
        raise WatchError(
            "versions response missing column(s): " + ", ".join(sorted(missing))
        )

    row = next((r for r in rows if r["Region"].lower() == "us"), rows[0])
    version = row["VersionsName"].strip()
    if not BUILD_RE.match(version):
        raise WatchError(f"unexpected VersionsName value: {version!r}")
    try:
        build_id = int(row["BuildId"])
    except ValueError as exc:
        raise WatchError(f"unexpected BuildId value: {row['BuildId']!r}") from exc
    build_config = row["BuildConfig"].strip()
    if not HEX32_RE.match(build_config):
        raise WatchError(f"unexpected BuildConfig value: {build_config!r}")
    return {
        "region": row["Region"].strip(),
        "version": version,
        "build_id": build_id,
        "build_config": build_config,
        "product_config": row["ProductConfig"].strip(),
    }


def fetch_live_build(
    timeout: float, urls: tuple[str, ...] | None = None
) -> tuple[dict, str]:
    """Fetch the current live build, trying each TLS source URL in order."""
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


def read_served_pin(manifest: Path) -> tuple[str, str]:
    """Return ``(build_version, build_key)`` from the served export manifest.

    Opened read-only. Missing, unreadable, wrong-product, or malformed
    manifests fail closed with ``WatchError`` (never fall back to a guess).
    """
    if not manifest.is_file():
        raise WatchError(f"baseline unreadable ({manifest}): file not found")
    uri = "file:" + urllib.parse.quote(str(manifest.resolve())) + "?mode=ro"
    try:
        con = sqlite3.connect(uri, uri=True)
        try:
            meta = dict(con.execute("SELECT key, value FROM _meta").fetchall())
        finally:
            con.close()
    except sqlite3.Error as exc:
        raise WatchError(f"baseline unreadable ({manifest}): {exc}") from exc

    meta_product = str(meta.get("product", "")).strip()
    if meta_product and meta_product != PRODUCT:
        raise WatchError(
            f"baseline unreadable ({manifest}): product {meta_product!r}, expected {PRODUCT!r}"
        )
    version = str(meta.get("build_version", "")).strip()
    build_key = str(meta.get("build_key", "")).strip()
    if not BUILD_RE.match(version) or not HEX32_RE.match(build_key):
        raise WatchError(
            f"baseline unreadable ({manifest}): invalid _meta build_version/build_key"
        )
    return version, build_key


def emit_line(line: str, stream) -> None:
    """Write exactly one UTF-8 line to the target binary stream."""
    stream.write((line + "\n").encode("utf-8", errors="replace"))
    stream.flush()


def parse_args(argv: list[str] | None = None) -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description=(
            "Watch the WoW: Forever live build (NGDP product wowf) on Blizzard's "
            "TLS version service. Stateless; PTR (wow_classic_beta) is not watched."
        )
    )
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument(
        "--status",
        action="store_true",
        help="Compare live build against the served pin manifest and print BUILD-UNCHANGED or BUILD-CHANGED.",
    )
    mode.add_argument(
        "--monitor",
        action="store_true",
        help="Print stable BUILD-CURRENT <version> every tick for Hermes cron monitor hashing.",
    )
    parser.add_argument(
        "--manifest",
        default=None,
        help=(
            "Pinned export sqlite to read _meta.build_version and _meta.build_key from "
            f"in --status mode (default: {DEFAULT_DATA_DIR / DEFAULT_MANIFEST_NAME})"
        ),
    )
    parser.add_argument(
        "--timeout",
        type=float,
        default=DEFAULT_TIMEOUT,
        help=f"Per-URL HTTP timeout in seconds (default: {DEFAULT_TIMEOUT:g})",
    )
    parser.add_argument(
        "--url",
        action="append",
        default=None,
        help="Override source URL(s) (repeatable; primarily for local drill/testing).",
    )
    return parser.parse_args(argv)


def main(argv: list[str] | None = None) -> int:
    args = parse_args(argv)
    urls = tuple(args.url) if args.url else None
    live, _url = fetch_live_build(args.timeout, urls=urls)

    if args.monitor:
        emit_line(f"BUILD-CURRENT {live['version']}", sys.stdout.buffer)
        return 0

    manifest = (
        Path(args.manifest).expanduser()
        if args.manifest is not None
        else DEFAULT_DATA_DIR / DEFAULT_MANIFEST_NAME
    )
    pin_ver, pin_key = read_served_pin(manifest)
    if live["version"] == pin_ver and live["build_config"] == pin_key:
        emit_line(f"BUILD-UNCHANGED {live['version']}", sys.stdout.buffer)
    else:
        emit_line(
            f"BUILD-CHANGED {live['version']} (served {pin_ver}, build_config {live['build_config']})",
            sys.stdout.buffer,
        )
    return 0


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except WatchError as exc:
        try:
            emit_line(f"BUILD-UNKNOWN {exc}", sys.stderr.buffer)
        except Exception:
            pass
        raise SystemExit(2)
