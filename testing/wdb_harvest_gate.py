#!/usr/bin/env python3
"""The WDB harvest stamper gate.

`data/importer/scripts/wdb_harvest.py` stamps a capture: it takes the
client's live `Cache/WDB/<locale>/*.wdb` files, copies them into a
pinned capture dir and writes a sha256 meta.json. This gate holds the
stamper's contract — the claims the parser gate cannot see:

1. `stamp-moves-source`: after `--stamp`, every `*.wdb` the source dir
   held is STILL THERE. The contract everywhere (the docstring, the
   harvest procedure, the changelog) says copy; a stamper that moves
   the live cache destroys the client's cross-session accumulator and
   the capture's own evidence chain with it. This is the defect class
   both review rounds of t_79ba32fe asked to close with a gate case —
   the stamper had none, so the gates stayed green while the contract
   was broken on main (85fe129a54).
2. `stamp-dest-contract`: the capture dir holds the stamped copies plus
   meta.json, and the meta's per-file sha256/bytes match the files on
   disk; `--verify` confirms the same bytes clean.
3. `stamp-overwrite-refusal`: an existing capture id is refused by
   name — a capture is never overwritten.
4. Determinism: the same bytes and arguments stamp a byte-identical
   meta.json (the docstring's claim, held here).

Everything is hermetic — plants in throwaway dirs, no clock, no
random. Exits 0 green; non-zero names the first failing case on
stderr.

Usage:
  wdb_harvest_gate.py
"""
import hashlib
import json
import struct
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
HARVEST = ROOT / "data/importer/scripts/wdb_harvest.py"

failures = []
passed = 0
CASES = []


def case(name):
    """Register a case; a raised/falsely-failed case turns the gate red
    by name."""
    def wrap(fn):
        CASES.append((name, fn))
        return fn
    return wrap


# ---------------------------------------------------------------------------
# Plants. The stamper only checks the suffix, so a minimal well-formed
# questcache header is enough to stand for real cache bytes.
# ---------------------------------------------------------------------------

def fake_wdb(build=71427):
    return struct.pack("<4sI4sIII", b"TSQW", build,
                       b"SUne"[::-1], 4096, 12, 99) + b"\x00" * 8


STAMP_COMMON = ["--build", "71427", "--locale", "enUS",
                "--session-date", "2026-12-15", "--origin", "supervised",
                "--now", "2026-12-15T14:30:00Z"]


def run_harvest(*args):
    return subprocess.run(
        [sys.executable, str(HARVEST), *[str(a) for a in args]],
        capture_output=True, text=True)


def make_source(tmp, names=("questcache.wdb", "creaturecache.wdb")):
    source = Path(tmp) / "live-cache"
    source.mkdir(parents=True)
    for name in names:
        (source / name).write_bytes(fake_wdb())
    return source


def expect_refusal(name, proc, code):
    assert proc.returncode == 1, (
        f"{name}: rc={proc.returncode}, want 1; "
        f"stderr={proc.stderr.strip()[:200]!r}")
    assert proc.stderr.startswith(f"wdb_harvest: refused {code}"), (
        f"{name}: stderr does not name {code}: "
        f"{proc.stderr.strip()[:200]!r}")


# ---------------------------------------------------------------------------
# The cases.
# ---------------------------------------------------------------------------

@case("stamp-moves-source: every source *.wdb survives --stamp")
def stamp_moves_source():
    with tempfile.TemporaryDirectory() as tmp:
        source = make_source(tmp)
        dest = Path(tmp) / "capture-2026-12-15-a"
        before = sorted(p.name for p in source.glob("*.wdb"))
        proc = run_harvest("--stamp", source, dest, *STAMP_COMMON)
        assert proc.returncode == 0, (
            f"rc={proc.returncode}: {proc.stderr.strip()[:200]}")
        missing = [name for name in before
                   if not (source / name).is_file()]
        assert not missing, (
            f"--stamp moved (not copied) live cache files out of the "
            f"source dir: gone {missing}")


@case("stamp-dest-contract: capture dir, meta digests, --verify clean")
def stamp_dest_contract():
    with tempfile.TemporaryDirectory() as tmp:
        source = make_source(tmp)
        dest = Path(tmp) / "capture-2026-12-15-b"
        proc = run_harvest("--stamp", source, dest, *STAMP_COMMON)
        assert proc.returncode == 0, f"rc={proc.returncode}: {proc.stderr}"
        names = sorted(p.name for p in dest.glob("*.wdb"))
        assert names == ["creaturecache.wdb", "questcache.wdb"], (
            f"capture holds {names}, want both stamped copies")
        meta = json.loads((dest / "meta.json").read_text(encoding="utf-8"))
        assert meta["capture_id"] == dest.name
        assert meta["build"] == 71427 and meta["locale"] == "enUS"
        assert meta["session_date"] == "2026-12-15"
        assert meta["fetched_at"] == "2026-12-15T14:30:00Z"
        for name, pinned in sorted(meta["files"].items()):
            data = (dest / name).read_bytes()
            sha = hashlib.sha256(data).hexdigest()
            assert sha == pinned["sha256"], f"{name}: sha256 drift"
            assert len(data) == pinned["bytes"], f"{name}: byte drift"
        proc = run_harvest("--verify", dest)
        assert proc.returncode == 0, (
            f"--verify rc={proc.returncode}: {proc.stderr.strip()[:200]}")


@case("stamp-overwrite-refusal: an existing capture id is refused")
def stamp_overwrite_refusal():
    with tempfile.TemporaryDirectory() as tmp:
        source = make_source(tmp)
        dest = Path(tmp) / "capture-2026-12-15-c"
        proc = run_harvest("--stamp", source, dest, *STAMP_COMMON)
        assert proc.returncode == 0, f"rc={proc.returncode}: {proc.stderr}"
        proc = run_harvest("--stamp", source, dest, *STAMP_COMMON)
        expect_refusal("overwrite", proc, "capture-exists")
        # The refusal is not silent damage: the first capture's meta is
        # untouched after the second stamp died.
        meta = json.loads((dest / "meta.json").read_text(encoding="utf-8"))
        assert meta["capture_id"] == dest.name


@case("determinism: the same bytes + arguments stamp a byte-identical meta")
def stamp_determinism():
    with tempfile.TemporaryDirectory() as tmp_a, \
            tempfile.TemporaryDirectory() as tmp_b:
        metas = []
        for tmp in (tmp_a, tmp_b):
            source = make_source(tmp)
            dest = Path(tmp) / "capture-same-id"
            proc = run_harvest("--stamp", source, dest, *STAMP_COMMON)
            assert proc.returncode == 0, f"rc={proc.returncode}: {proc.stderr}"
            metas.append((dest / "meta.json").read_bytes())
        assert metas[0] == metas[1], "meta.json is not byte-identical"


def run_all():
    global passed
    for name, fn in CASES:
        try:
            fn()
        except AssertionError as exc:
            failures.append(f"{name}: {exc}")
        except Exception as exc:  # noqa: BLE001 — name every crash too
            failures.append(f"{name}: crashed {type(exc).__name__}: {exc}")
        else:
            passed += 1


def main():
    run_all()
    if failures:
        for failure in failures:
            print(f"wdb_harvest_gate: FAIL {failure}", file=sys.stderr)
        sys.exit(1)
    print(f"wdb_harvest_gate: green ({passed} cases, stamper holds the "
          "copy contract)")


if __name__ == "__main__":
    main()
