"""Slice 2 CI-gate tests (MODEL-VIEWER-BRIEF §5): manifest integrity,
stratified sample selection, and the corrupted-GLB positive control.

The validator runner is injected: real ``npx @gltf-transform/cli``
execution is exercised by running ``scripts/validate_model_assets.py``
against the artifacts store, not inside the unit suite (no network in
CI unit tests beyond the script's own self-test step).
"""

from __future__ import annotations

import hashlib
import importlib.util
import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

_SCRIPT = Path(__file__).resolve().parents[1] / "scripts" / "validate_model_assets.py"
_spec = importlib.util.spec_from_file_location("validate_model_assets", _SCRIPT)
assert _spec is not None and _spec.loader is not None
vm = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(vm)


def _sha(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def _row(fdid: int, kind: str, size: int, name: str | None = None) -> dict:
    return {
        "fdid": fdid, "status": "exported", "kind": kind,
        "file": name or f"{fdid}.glb", "bytes": size,
        "sha256": _sha(str(fdid).encode()),
    }


class IntegrityTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name)

    def tearDown(self):
        self.tmp.cleanup()

    def _store(self, files: dict[str, bytes], entries: list[dict]) -> list[dict]:
        for name, data in files.items():
            (self.root / name).write_bytes(data)
        row = {"fdid": 1, "status": "exported", "kind": "m2",
               "file": "1.glb", "files": entries}
        return [row]

    def test_matching_store_passes(self):
        files = {"1.glb": b"glb-bytes", "1.bin": b"bin"}
        entries = [{"name": n, "bytes": len(d), "sha256": _sha(d)}
                   for n, d in files.items()]
        rows = self._store(files, entries)
        self.assertEqual(vm.check_integrity(self.root, rows), [])

    def test_missing_mismatch_and_size_failures_reported(self):
        files = {"1.glb": b"tampered"}
        entries = [
            {"name": "1.glb", "bytes": 99, "sha256": _sha(b"original")},
            {"name": "gone.glb", "bytes": 1, "sha256": _sha(b"x")},
        ]
        rows = self._store(files, entries)
        failures = vm.check_integrity(self.root, rows)
        joined = "\n".join(failures)
        self.assertIn("1.glb: bytes", joined)
        self.assertIn("1.glb: sha256 mismatch", joined)
        self.assertIn("gone.glb: registered file missing", joined)

    def test_non_exported_rows_excluded_from_manifest_rows(self):
        manifest = {"models": {
            "1": _row(1, "m2", 10),
            "2": {**_row(2, "m2", 10), "status": "no-model-in-export"},
            "3": {"fdid": 3, "kind": "wmo", "file": "3.gltf", "files": []},
        }}
        fdids = [r["fdid"] for r in vm.manifest_rows(manifest)]
        self.assertEqual(fdids, [1, 3])  # spike-style status-less row kept


class SampleSelectionTests(unittest.TestCase):
    def test_spike_first_then_stratified_fill_capped(self):
        rows = [_row(202316, "m2", 100), _row(113750, "wmo", 200, "113750.gltf")]
        rows += [_row(1000 + i, "m2" if i % 2 else "wmo", (i + 1) * 1000)
                 for i in range(30)]
        sample = vm.select_sample(rows, 22)
        self.assertEqual(len(sample), 22)
        self.assertEqual([r["fdid"] for r in sample[:2]], [202316, 113750])
        kinds = {r["kind"] for r in sample}
        self.assertEqual(kinds, {"m2", "wmo"})

    def test_short_store_returns_everything_available(self):
        rows = [_row(202316, "m2", 100), _row(148234, "m2", 200)]
        sample = vm.select_sample(rows, 22)
        self.assertEqual([r["fdid"] for r in sample], [202316, 148234])

    def test_deterministic(self):
        rows = [_row(5000 - i, "m2", i * 7) for i in range(10)]
        self.assertEqual(vm.select_sample(rows, 5), vm.select_sample(rows, 5))


class _Result:
    def __init__(self, rc: int):
        self.returncode = rc


def _magic_runner(path: Path) -> _Result:
    """Fake validator: passes only a GLB with glTF magic + version 2.0."""
    data = Path(path).read_bytes()
    ok = data[:4] == b"glTF" and b'"version": "2.0"' in data
    return _Result(0 if ok else 1)


class PositiveControlTests(unittest.TestCase):
    def test_corrupt_control_passes_with_working_validator(self):
        self.assertEqual(vm.self_test_corrupt(runner=_magic_runner), [])

    def test_corrupt_control_fails_when_validator_always_passes(self):
        failures = vm.self_test_corrupt(runner=lambda p: _Result(0))
        self.assertTrue(any("corrupted GLB passed" in f for f in failures))

    def test_corrupt_control_fails_when_validator_always_fails(self):
        failures = vm.self_test_corrupt(runner=lambda p: _Result(1))
        self.assertTrue(any("clean synthetic GLB failed" in f for f in failures))

    def test_make_glb_round_trip_shape(self):
        data = vm.make_glb("2.0")
        self.assertEqual(data[:4], b"glTF")
        self.assertIn(b'"version": "2.0"', data)


if __name__ == "__main__":
    unittest.main()
