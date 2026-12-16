#!/usr/bin/env python3
"""The moved importer's test suite: self-tests plus the seam contract's
process-contract scenarios, run against the producers under
`data/importer/scripts/`.

The scenarios are `docs/decisions/2026-12-13-read-model-seam-contract.md`
section 9 verbatim (truncated-dump refusal, fixture import, vault-stamp
verify, tamper detection) — the contract is binding on the moved code, so
the moved tree re-runs its reproduction recipes rather than trusting the
archive's green.

Hermetic: every case writes inside a throwaway root and reads only the
committed fixture. The real read-model build over the staged KB dataset is
host-local and is `byte_equality.py --mode read-model`'s business.
"""
import json
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

from gates_common import REPO_ROOT as ROOT
SCRIPTS = ROOT / "data/importer/scripts"
READ_BUILD = SCRIPTS / "wow_read_build.py"
CHAR_SYNC = SCRIPTS / "wow_character_sync.py"
FIXTURE_DUMP = ROOT / "testing/fixtures/dumps/Notthott-fixture.lua"

failures = []
passed = 0


def run_case(label, argv, want_rc, stdout_contains=None,
             stderr_starts=None, stdout_empty=False, json_check=None):
    """Run one case; a JSON check is a callable over the parsed stdout."""
    global passed
    p = subprocess.run([sys.executable] + [str(a) for a in argv],
                       capture_output=True, text=True)
    problems = []
    if p.returncode != want_rc:
        problems.append(f"rc={p.returncode}, want {want_rc}; "
                        f"stderr={p.stderr.strip()[:200]!r}")
    if stdout_empty and p.stdout:
        problems.append(f"stdout not empty: {p.stdout[:120]!r}")
    if stdout_contains and stdout_contains not in p.stdout:
        problems.append(f"stdout lacks {stdout_contains!r}: "
                        f"{p.stdout[:160]!r}")
    if stderr_starts and not p.stderr.startswith(stderr_starts):
        problems.append(f"stderr does not start with {stderr_starts!r}: "
                        f"{p.stderr[:160]!r}")
    doc = None
    if json_check is not None:
        try:
            doc = json.loads(p.stdout)
        except ValueError as exc:
            problems.append(f"stdout is not JSON: {exc}")
        else:
            try:
                json_check(doc)
            except AssertionError as exc:
                problems.append(f"json: {exc}")
    if problems:
        failures.append((label, problems))
        print(f"FAIL {label}")
        for problem in problems:
            print(f"     {problem}")
    else:
        passed += 1
        print(f"ok   {label}")


def main() -> int:
    if not FIXTURE_DUMP.is_file():
        print(f"FAIL fixture dump absent: {FIXTURE_DUMP}", file=sys.stderr)
        return 2
    sb = Path(tempfile.mkdtemp(prefix="importer-suite-"))
    try:
        # -- the producers' own hermetic self-tests ------------------------
        run_case("wow_read_build --self-test", [READ_BUILD, "--self-test"],
                 0, stdout_contains="checks passed")
        run_case("wow_read_build --check-bindings",
                 [READ_BUILD, "--check-bindings"], 0,
                 stdout_contains="PASS declared r_items shape")
        run_case("wow_read_build --header parses", [READ_BUILD, "--header"],
                 0, json_check=lambda d: d["header"]["provenance"])
        run_case("wow_character_sync --self-test", [CHAR_SYNC, "--self-test"],
                 0, stdout_contains="checks passed")

        # -- the market pin (t_b7dd6e2e): capture self-test + byte truth ---
        # The capture job's own hermetic self-test runs offline over the
        # committed fixture; the verify case holds the committed pin's meta
        # against the snapshot's bytes, so CI refuses a drifted pair.
        MARKET_CAPTURE = SCRIPTS / "market_capture.py"
        run_case("market_capture --self-test", [MARKET_CAPTURE, "--self-test"],
                 0, stdout_contains="self-test: all 7 checks green")
        run_case("market_capture --verify over the committed pin",
                 [MARKET_CAPTURE, "--verify", "--dir",
                  ROOT / "data/market/us-house-111"], 0,
                 stdout_contains="byte-identical")

        # -- seam contract section 9: the process contract -----------------
        trunc = sb / "trunc.lua"
        trunc.write_text('NotthottDB = {["characters"] = {',
                         encoding="utf-8")
        run_case("truncated dump refused", [CHAR_SYNC, "--dump", trunc,
                 "--root", sb / "probe", "--no-render"], 2,
                 stdout_empty=True, stderr_starts="ERROR dump_unparseable")

        ok_root = sb / "ok"
        manifest = {}
        run_case("fixture import writes the state root",
                 [CHAR_SYNC, "--dump", FIXTURE_DUMP, "--root", ok_root,
                  "--no-render"], 0,
                 json_check=lambda d: (
                     manifest.update(d),
                     assert_(d["ok"] is True, "manifest ok is not true"),
                     assert_(d["vault_stamp"]["path"]
                             == "wow-character/.vault-manifest.json",
                             "vault stamp path moved"),
                     assert_(d["vault_stamp"]["captures"] == 6,
                             f"captures={d['vault_stamp']['captures']}, "
                             "want 6"),
                     assert_(d["roster"]["ok"] is True, "roster not ok")))
        run_case("vault stamp verifies over a fresh import",
                 [CHAR_SYNC, "--verify-vault-stamp",
                  "--vault", ok_root / "wow-character"], 0,
                 json_check=lambda d: (
                     assert_(d["ok"] is True, "verify not ok"),
                     assert_(d["captures"] == 6, "wrong capture count"),
                     assert_(d["problems"] == [], "unexpected problems")))

        capture = (ok_root / "wow-character/douglas-falcon/"
                   "douglas-reputations.json")
        doc = json.loads(capture.read_text(encoding="utf-8"))
        doc["__tamper__"] = 1
        capture.write_text(json.dumps(doc), encoding="utf-8")

        def one_named_problem(d):
            assert_(d["ok"] is False, "tampered vault verified ok")
            assert_(len(d["problems"]) == 1,
                    f"want one problem, got {len(d['problems'])}")
            assert_("is not the stamped" in d["problems"][0],
                    f"problem does not name the write: {d['problems'][0]!r}")
        run_case("tampered capture detected", [CHAR_SYNC,
                 "--verify-vault-stamp", "--vault",
                 ok_root / "wow-character"], 1, json_check=one_named_problem)
    finally:
        shutil.rmtree(sb, ignore_errors=True)

    print(f"\n{passed} passed, {len(failures)} failed")
    return 1 if failures else 0


def assert_(cond, message):
    if not cond:
        raise AssertionError(message)


if __name__ == "__main__":
    sys.exit(main())
