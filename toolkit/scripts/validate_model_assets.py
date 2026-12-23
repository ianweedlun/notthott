#!/usr/bin/env python3
"""CI gate for the model sidecar (MODEL-VIEWER-BRIEF §5, Slice 2).

Two checks, both driven by the store manifest (never a hardcoded list):

1. Integrity — every file the manifest registers (primary ``file`` plus
   each ``files[]`` entry, for ``exported`` rows and the pre-schema spike
   rows) exists under ``--models-dir``, its byte count matches when the
   manifest records one, and its sha256 matches the recorded sha256.
   A registered file that is missing or altered fails the build; the
   serving layer independently refuses anything not registered here
   ("no row, no serve", ``server._model_file_index``).

2. Validator sample — the two spike fixtures (FDID 202316 GLB, FDID
   113750 GLTF) when present, plus a stratified fill (by kind, then size
   bucket, deterministic by FDID) up to ``--sample-size`` exported models
   in total (default 22 = 2 spike + 20 exported, brief §5). Each sampled
   ``.glb``/``.gltf`` is checked with ``npx -y @gltf-transform/cli
   validate``; any error-severity result (non-zero exit) fails the build.

Plus a positive control: a minimal synthetic GLB is built in a temp dir,
validated clean, then corrupted (bad asset version) and required to FAIL
validation. If the corrupt control ever passes, this script exits 1 —
the gate itself is proven wired, with no real asset bytes needed.

The artifacts store lives outside git (no model bytes in the repo), so on
a machine without the store this script prints ``SKIP`` for the store
checks and still runs the positive control. Point ``--models-dir`` (or
``NOTTHOTT_MODELS_DIR``) at a real store to run the full gate.

Usage: python3 scripts/validate_model_assets.py [--models-dir PATH]
           [--sample-size N] [--skip-self-test]
Exit codes: 0 = pass/skip-with-control, 1 = gate failure, 2 = usage/io.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import os
import shutil
import struct
import subprocess
import sys
import tempfile
from pathlib import Path

DEFAULT_MODELS_DIR = "/home/ian/notthott-artifacts/models-71542"
SPIKE_FDIDS = (202316, 113750)
DEFAULT_SAMPLE_SIZE = 22  # 2 spike fixtures + >=20 exported (brief §5)


def load_manifest(models_dir: Path) -> dict | None:
    path = models_dir / "manifest.json"
    if not path.is_file():
        return None
    return json.loads(path.read_text(encoding="utf-8"))


def manifest_rows(manifest: dict) -> list[dict]:
    """Exported asset rows: schema rows plus pre-schema spike rows."""
    rows = []
    models = manifest.get("models") or manifest.get("assets") or []
    items = models.values() if isinstance(models, dict) else models
    for row in items:
        if isinstance(row, dict) and row.get("status") in (None, "exported"):
            rows.append(row)
    return rows


def registered_files(row: dict) -> list[dict]:
    """Every file a manifest row registers, de-duplicated by name."""
    out: dict[str, dict] = {}
    entries = list(row.get("files") or [])
    if row.get("file") and not any(e.get("name") == row["file"] for e in entries if isinstance(e, dict)):
        entries.insert(0, {"name": row["file"], "sha256": row.get("sha256"),
                           "bytes": row.get("bytes")})
    for entry in entries:
        if isinstance(entry, dict) and entry.get("name"):
            out[str(entry["name"])] = entry
    return list(out.values())


def check_integrity(models_dir: Path, rows: list[dict]) -> list[str]:
    """Existence + byte-count + sha256 for every registered file."""
    failures: list[str] = []
    for row in rows:
        for entry in registered_files(row):
            name = str(entry["name"])
            path = models_dir / name
            if ".." in name or Path(name).name != name:
                failures.append(f"{name}: unsafe registered name")
                continue
            if not path.is_file():
                failures.append(f"{name}: registered file missing")
                continue
            data = path.read_bytes()
            if entry.get("bytes") is not None and len(data) != int(entry["bytes"]):
                failures.append(f"{name}: bytes {len(data)} != manifest {entry['bytes']}")
            expected = entry.get("sha256")
            if expected and hashlib.sha256(data).hexdigest() != str(expected):
                failures.append(f"{name}: sha256 mismatch")
    return failures


def _size_bucket(size: int, cuts: tuple[int, ...]) -> int:
    for i, cut in enumerate(cuts):
        if size <= cut:
            return i
    return len(cuts)


def select_sample(rows: list[dict], sample_size: int) -> list[dict]:
    """Spike fixtures first, then a stratified deterministic fill.

    Strata are (kind, size bucket); size tercile cuts come from the
    available rows' primary-file bytes. Within a stratum, FDID order.
    Round-robin across strata so small kinds/sizes are represented
    before large ones fill the sample.
    """
    def fdid(row: dict) -> int:
        try:
            return int(row.get("fdid") or 0)
        except (TypeError, ValueError):
            return 0

    def primary_bytes(row: dict) -> int:
        size = row.get("bytes")
        if isinstance(size, int):
            return size
        for entry in registered_files(row):
            if isinstance(entry.get("bytes"), int):
                return int(entry["bytes"])
        return 0

    ordered = sorted(rows, key=fdid)
    selected: list[dict] = []
    seen: set[int] = set()
    for spike in SPIKE_FDIDS:
        for row in ordered:
            if fdid(row) == spike and fdid(row) not in seen:
                selected.append(row)
                seen.add(fdid(row))
    sizes = sorted(primary_bytes(r) for r in ordered)
    if len(sizes) >= 3:
        cuts = (sizes[len(sizes) // 3], sizes[2 * len(sizes) // 3])
    else:
        cuts = ()
    strata: dict[tuple[str, int], list[dict]] = {}
    for row in ordered:
        if fdid(row) in seen:
            continue
        key = (str(row.get("kind") or "?"), _size_bucket(primary_bytes(row), cuts))
        strata.setdefault(key, []).append(row)
    queues = [strata[k] for k in sorted(strata)]
    while len(selected) < sample_size and any(queues):
        for queue in queues:
            if queue and len(selected) < sample_size:
                row = queue.pop(0)
                selected.append(row)
                seen.add(fdid(row))
    return selected


def validator_cmd(path: Path) -> list[str]:
    return ["npx", "-y", "@gltf-transform/cli", "validate", str(path)]


def run_validator(path: Path, runner=None) -> int:
    runner = runner or (lambda p: subprocess.run(
        validator_cmd(p), capture_output=True, text=True, timeout=600))
    result = runner(path)
    return int(getattr(result, "returncode", 1))


def make_glb(version: str) -> bytes:
    """Minimal valid glTF 2.0 binary (empty scene) for the control."""
    doc = {"asset": {"version": version}, "scenes": [{"nodes": [0]}], "nodes": [{}]}
    payload = json.dumps(doc).encode("utf-8")
    payload += b" " * ((-len(payload)) % 4)
    total = 12 + 8 + len(payload)
    return b"glTF" + struct.pack("<II", 2, total) + struct.pack("<I", len(payload)) + b"JSON" + payload


def self_test_corrupt(runner=None) -> list[str]:
    """Positive control: clean synthetic GLB passes, corrupted one fails."""
    failures: list[str] = []
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        (root / "clean.glb").write_bytes(make_glb("2.0"))
        (root / "corrupt.glb").write_bytes(make_glb("9.9"))
        if runner is None and shutil.which("npx") is None:
            return ["positive control: npx not available to run validator"]
        if run_validator(root / "clean.glb", runner) != 0:
            failures.append("positive control: clean synthetic GLB failed validation")
        if run_validator(root / "corrupt.glb", runner) == 0:
            failures.append("positive control: corrupted GLB passed validation (gate not wired)")
    return failures


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--models-dir", default=os.environ.get("NOTTHOTT_MODELS_DIR", DEFAULT_MODELS_DIR))
    parser.add_argument("--sample-size", type=int, default=DEFAULT_SAMPLE_SIZE)
    parser.add_argument("--skip-self-test", action="store_true",
                        help="skip the corrupted-GLB positive control")
    args = parser.parse_args(argv)

    failures: list[str] = []
    models_dir = Path(args.models_dir)
    manifest = load_manifest(models_dir) if models_dir.is_dir() else None
    if manifest is None:
        print(f"SKIP store checks: no manifest under {models_dir} "
              "(artifacts store is outside git; run where the store exists for the full gate)")
    else:
        rows = manifest_rows(manifest)
        integrity = check_integrity(models_dir, rows)
        checked = sum(len(registered_files(r)) for r in rows)
        print(f"integrity: {checked} registered files across {len(rows)} rows, "
              f"{len(integrity)} failure(s)")
        failures.extend(integrity)

        sample = select_sample(rows, args.sample_size)
        validatable = [r for r in sample
                       if str(r.get("file") or "").endswith((".glb", ".gltf"))]
        if len(rows) < args.sample_size:
            print(f"WARNING sample shortfall: {len(rows)} exported rows available, "
                  f"requested sample {args.sample_size} (2 spike + >=20 exported needs a larger store)")
        if shutil.which("npx") is None:
            failures.append("validator sample: npx not available")
        else:
            for row in validatable:
                target = models_dir / str(row["file"])
                rc = run_validator(target)
                print(f"validate {row['file']}: exit {rc}")
                if rc != 0:
                    failures.append(f"{row['file']}: @gltf-transform validate failed (exit {rc})")
        print(f"validator sample: {len(validatable)} file(s) from {len(rows)} exported rows")

    if not args.skip_self_test:
        control = self_test_corrupt()
        for failure in control:
            print(f"positive control: FAIL {failure}")
        if control:
            failures.extend(control)
        else:
            print("positive control: clean GLB passes, corrupted GLB fails — gate wired")

    if failures:
        print(f"FAIL ({len(failures)}):")
        for failure in failures:
            print(f"  - {failure}")
        return 1
    print("OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
