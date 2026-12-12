#!/usr/bin/env python3
"""quest_log_coverage_gate.py — the named consumer of the quest-log capability.

TELEMETRY.md's rule: a field ships only when a named gate consumes it and a
finding is written from it. `quest_log_coverage.py --json` prints the on-hand
quest log and the ids the read model could not name; this gate runs that
document and asserts EVERY field a player reads, so an unconsumed field cannot
ship. CI runs it from `testing/capability_gate.py` (its CONSUMING_GATES list),
not from a `ci.yml` step: `ci.yml` is pinned by `testing/trust_root.py`, and a
pull request cannot re-pin the root manifest a gate is measured against.

The finding it produces: `quest-log:<assertion>` — an invented age, an
unresolved id counted instead of named as a row, a row dropping any of its ten
fields, an unsorted log, or counts drifting from the committed FIXTURE captures
under `testing/fixtures/quest-log-coverage/state/`. Character state is
local-only sample data (owner decision, 2026-12-12, STATE-CONTRACT.md): a
checkout and CI carry no captures, so the hand-pinned numbers can only live
beside hand-written fixture captures that never drift. When the local vault
(`wow-character/`) does hold real captures, this gate also runs the structural
assertions over them as the richer oracle; when it does not, it prints a named
skip saying exactly what went unverified (the vault serves as
oracle only under the importer's stamp — an unstamped or drifted capture is a
named refusal) — a silent skip is indistinguishable
from work. `--self-test` plants defects in a hand-constructed document (never
borrowing a row that happens to exist in the live data) and requires the fixture
assertions to go red, so a blinded gate cannot pass. The check is hermetic: it
re-runs the reader by subprocess, never imports a neighbour's `router/`.

    python3 testing/quest_log_coverage_gate.py
    python3 testing/quest_log_coverage_gate.py --self-test
    python3 testing/quest_log_coverage_gate.py --attack dropped-field
    python3 testing/quest_log_coverage_gate.py --state-root DIR   # oracle root

Exit 0 clean (or a self-test/attack that passed), 1 a finding, 2 usage/harness error.
"""
from __future__ import annotations

import argparse
import json
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
READER = ROOT / "wow-leveling" / "router" / "scripts" / "quest_log_coverage.py"
# The oracle this gate always runs: hand-written fixture captures, committed,
# immune to play. The local vault (`wow-character/`) is the richer oracle when
# a host carries it; character state is local-only and never repo-tracked.
FIXTURE_STATE = ROOT / "testing" / "fixtures" / "quest-log-coverage" / "state"
VAULT_STATE = ROOT / "wow-character"
CAPTURE_GLOB = "*/*-completed-quests.json"

# Every field the reader prints travels beside the field it came from. This is
# the consuming contract, held here independently of the reader's BINDINGS.
ON_HAND_FIELDS = ("dataset", "id", "name", "level", "zone", "complete",
                  "objective_count", "objectives_done", "objective_progress",
                  "captured_from")
UNRESOLVED_FIELDS = ("dataset", "id", "reason")

# Hand-checked against the two fixture captures on 2026-12-12, independent of
# quest_log_coverage.py: atlas-hunter (3 log rows, 3 resolved + 1 unresolved
# over completed_count 4) and boreas-mage (2 log rows, 1 resolved + 2
# unresolved over completed_count 2). These numbers cannot drift: the captures
# they describe are committed fixture bytes.
FIXTURE_COUNTS = {
    "on_hand": 5, "completed": 6, "resolved": 4, "unresolved": 3,
    "ignored_values": 0, "log_dropped": 0, "complete": 3, "incomplete": 2,
    "with_objectives": 3, "total_objectives": 5,
}
FIXTURE_UNRESOLVED_IDS = [900101, 900102]
# (id, dataset, name, level, zone, objective_progress) hand-read from the
# fixture log: the incomplete single-objective row, the three-objective row
# with partial counts, and the complete row that carries no objectives.
SPOT_CHECKS = (
    (7, "atlas-hunter", "Kobold Camp Cleanup", 2, "Westfall", "0/10"),
    (4201, "boreas-mage", "The Love Potion", 54, "Blackrock Depths", "0/1,0/10,1/4"),
    (4241, "atlas-hunter", "Marshal Windsor", 54, "Blackrock Depths", ""),
)


def vault_captures(state_root: Path) -> list[Path]:
    """The live captures this host carries, discovered the way the reader does."""
    if not state_root.is_dir():
        return []
    return sorted((p for p in state_root.glob(CAPTURE_GLOB) if p.is_file()),
                  key=lambda p: str(p))


IMPORTER = ROOT / "wow-sync" / "router" / "scripts" / "wow_character_sync.py"


def vault_stamp_problems(vault_root: Path) -> list[str]:
    """Refusals from the importer's vault stamp for the captures in this root.

    Character state is local-only, so the vault may only serve as an oracle
    if its bytes are the bytes a clean import stamped (t_231ee396): verify
    first. A non-importer write — a partial dump, a tool bug, an agent
    editing data it should not — is a named refusal, never a silent skip.
    [] means the stamp vouches for every capture this root holds.
    """
    try:
        done = subprocess.run(
            [sys.executable, str(IMPORTER), "--verify-vault-stamp",
             "--vault", str(vault_root)],
            capture_output=True, text=True, timeout=120)
        verdict = json.loads(done.stdout)
    except (OSError, ValueError) as exc:
        return [f"the vault-stamp verifier could not run: {exc}"]
    if done.returncode not in (0, 1):
        return [f"the vault-stamp verifier exited {done.returncode}: "
                f"{(done.stderr or done.stdout).strip()[-160:]}"]
    return list(verdict.get("problems") or [])


def read_document(state_root: Path | None) -> dict:
    cmd = [sys.executable, str(READER), "--json"]
    if state_root is not None:
        cmd += ["--state-root", str(state_root)]
    done = subprocess.run(cmd, cwd=str(ROOT), capture_output=True, text=True,
                          timeout=120)
    if done.returncode != 0:
        raise RuntimeError(f"reader exited {done.returncode}: "
                           f"{(done.stdout + done.stderr).strip()[-240:]}")
    return json.loads(done.stdout)


def evaluate(doc: dict, pinned: bool) -> list[str]:
    """Findings for one document. Empty list == every field consumed and true."""
    findings: list[str] = []
    header = doc.get("header") or {}
    if header.get("build") != "quest-log-coverage/1":
        findings.append("quest-log:header-build: header.build != quest-log-coverage/1")
    age = str(header.get("age_basis") or "")
    if "unrecorded" not in age or "clock" not in age:
        findings.append("quest-log:age-basis: age must be unrecorded and disown a clock")
    if header.get("capture_age") != "unrecorded":
        findings.append("quest-log:invented-age: the capture age was invented, not reported unrecorded")
    header_ids = header.get("unresolved_ids") or []
    on_hand = doc.get("on_hand_rows") or []
    unresolved = doc.get("unresolved_rows") or []
    # An unresolved id must be NAMED as a row, never collapsed into a skip
    # count: the header's id set and the row ids must agree exactly.
    if set(header_ids) != {r.get("id") for r in unresolved}:
        findings.append("quest-log:named-ids: header.unresolved_ids and the "
                        "unresolved rows disagree — an id is counted but not named")
    for r in unresolved:
        missing = [f for f in UNRESOLVED_FIELDS if f not in r]
        if missing:
            findings.append(f"quest-log:unresolved-unlabelled: id {r.get('id')} "
                            f"dropped {','.join(missing)}")
            break
    # Every printed value travels beside the field it came from. A row that
    # loses any of its ten fields is a finding, not a number the site draws.
    for r in on_hand:
        missing = [f for f in ON_HAND_FIELDS if f not in r]
        if missing:
            findings.append(f"quest-log:unlabelled: quest {r.get('id')} "
                            f"dropped {','.join(missing)}")
            break
    # Deterministic ordering: quest ids must be non-decreasing.
    ids = [r.get("id") for r in on_hand]
    if any(isinstance(i, int) and isinstance(j, int) and i > j
           for i, j in zip(ids, ids[1:])):
        findings.append("quest-log:unordered: on-hand rows are not in exact quest-id order")
    if pinned:
        counts = header.get("counts") or {}
        if counts != FIXTURE_COUNTS:
            findings.append(f"quest-log:counts: {counts} != hand-checked {FIXTURE_COUNTS}")
        if header_ids != FIXTURE_UNRESOLVED_IDS:
            findings.append(f"quest-log:unresolved-ids: {header_ids} != {FIXTURE_UNRESOLVED_IDS}")
        by_key = {(r.get("id"), r.get("dataset")): r for r in on_hand}
        for qid, ds, name, level, zone, prog in SPOT_CHECKS:
            row = by_key.get((qid, ds))
            if not row or row.get("name") != name or row.get("level") != level \
                    or row.get("zone") != zone or row.get("objective_progress") != prog:
                findings.append(f"quest-log:quest-{qid}: {name}/{level}/{zone}/"
                                f"{prog} drifted from the raw dump")
        # A complete row and a multi-objective row must both be present, so a
        # reader that flattens the log shape cannot pass.
        if not any(r.get("complete") is True for r in on_hand):
            findings.append("quest-log:no-complete: no complete on-hand quest is rendered")
        if not any((r.get("objective_count") or 0) > 1 for r in on_hand):
            findings.append("quest-log:no-multi-objective: no multi-objective quest is rendered")
    return findings


def _base_doc() -> dict:
    """A correct, hand-constructed document; each defect mutates a fresh copy."""
    return {
        "header": {
            "build": "quest-log-coverage/1",
            "age_basis": "captured_from; the capture age is unrecorded, never a clock",
            "capture_age": "unrecorded",
            "counts": dict(FIXTURE_COUNTS),
            "unresolved_ids": [98289],
        },
        "on_hand_rows": [{
            "dataset": "douglas-falcon", "id": 3372, "name": "Release Them",
            "level": 52, "zone": "Searing Gorge", "complete": False,
            "objective_count": 1, "objectives_done": 0,
            "objective_progress": "0/1", "captured_from": "HermesAddon.lua dump",
        }],
        "unresolved_rows": [{
            "dataset": "douglas-falcon", "id": 98289,
            "reason": "not resolved to a quest in this build",
        }],
    }


def self_test() -> int:
    checks = 0
    fixture = evaluate(read_document(FIXTURE_STATE), pinned=True)
    assert not fixture, f"fixture captures should be clean: {fixture}"
    checks += 1
    # The local vault, when this host carries one, is the richer oracle here too:
    # structural assertions only (its numbers are nobody's pin). Absent is a
    # named skip, never a silent pass.
    vault = vault_captures(VAULT_STATE)
    if vault:
        stamp_problems = vault_stamp_problems(VAULT_STATE)
        assert not stamp_problems, ("the vault stamp refuses the oracle: "
                                    + "; ".join(stamp_problems))
        live = evaluate(read_document(None), pinned=False)
        assert not live, f"live vault capture should be structurally clean: {live}"
        print(f"self-test: local vault oracle ran over {len(vault)} capture(s) "
              f"under a verified import stamp")
    else:
        print("self-test: local vault oracle SKIPPED — no "
              f"{CAPTURE_GLOB} under {VAULT_STATE.name}/; structural assertions "
              "over live captures unverified on this checkout (character state "
              "is local-only, by design)")
    # Every planted defect is synthetic, so the self-test keeps working when
    # the fixture data changes. The clean synthetic doc must itself be clean.
    assert not evaluate(_base_doc(), pinned=False), "clean synthetic doc raised a finding"
    checks += 1
    # Defect 1: an unresolved id is counted but its row is dropped.
    d = _base_doc()
    d["unresolved_rows"] = []
    planted = evaluate(d, pinned=False)
    assert any("named-ids" in f for f in planted), \
        f"a dropped unresolved row passed the gate (blinded): {planted}"
    checks += 1
    # Defect 2: a row loses a consumed field, named by the finding.
    d = _base_doc()
    d["on_hand_rows"][0].pop("objective_progress")
    planted = evaluate(d, pinned=False)
    assert any("objective_progress" in f for f in planted), \
        f"a dropped objective_progress field passed the gate: {planted}"
    checks += 1
    # Defect 3: a wrong schema build.
    d = _base_doc()
    d["header"]["build"] = "wrong/1"
    planted = evaluate(d, pinned=False)
    assert any("header-build" in f for f in planted), \
        f"a wrong build passed the gate: {planted}"
    checks += 1
    # Defect 4: an invented age (the reader must never read a clock).
    d = _base_doc()
    d["header"]["capture_age"] = "2026-12-07T15:13:00+00:00"
    planted = evaluate(d, pinned=False)
    assert any("invented-age" in f for f in planted), \
        f"an invented capture age passed the gate: {planted}"
    checks += 1
    # Defect 5: the fixture count drifts on a copy of the fixture document.
    drift = read_document(FIXTURE_STATE)
    drift["header"]["counts"]["on_hand"] = 999
    planted = evaluate(drift, pinned=True)
    assert any("counts" in f for f in planted), \
        f"a drifted pinned count passed the gate: {planted}"
    checks += 1
    print(f"quest_log_coverage_gate --self-test: {checks} checks passed; "
          f"5 planted defects died (dropped unresolved row, dropped field, "
          f"wrong build, invented age, drifted count)")
    return 0


def attack(kind: str) -> int:
    """Plant a named defect in a synthetic document and print the finding."""
    aliases = {
        "dropped-field": ("on_hand_rows", 0, "objective_progress"),
        "dropped-unresolved": ("unresolved_rows", None, None),
        "invented-age": ("header", "capture_age", "2026-12-01T00:00:00Z"),
    }
    if kind not in aliases:
        print(f"unknown attack: {kind}", file=sys.stderr)
        return 2
    doc = _base_doc()
    section, key, value = aliases[kind]
    if kind == "dropped-field":
        doc[section][key].pop(value)
    elif kind == "dropped-unresolved":
        doc[section] = []
    else:
        doc[section][key] = value
    findings = evaluate(doc, pinned=False)
    for f in findings:
        print(f)
    if not findings:
        print("attack: BLIND - the gate produced no finding for the planted defect")
        return 1
    print(f"attack: refused - {len(findings)} finding(s) named")
    return 0


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0] if __doc__ else "gate")
    ap.add_argument("--self-test", action="store_true")
    ap.add_argument("--state-root", help="override the local-vault oracle root (default: wow-character/)")
    ap.add_argument("--attack", help="plant a defect and show the finding")
    args = ap.parse_args()
    if args.self_test:
        return self_test()
    if args.attack:
        return attack(args.attack)
    # Pass 1 — the fixture oracle, run everywhere: the shipped entry point's
    # hand-checked numbers, immune to play. A checkout that carries no
    # captures still has to prove it consumes the reader's fields.
    try:
        fixture_doc = read_document(FIXTURE_STATE)
    except (RuntimeError, ValueError, OSError) as exc:
        print(f"quest_log_coverage_gate: fixture harness error: {exc}", file=sys.stderr)
        return 2
    findings = evaluate(fixture_doc, pinned=True)
    # Pass 2 — the local vault oracle where this host carries one: structural
    # assertions over the real captures, no numbers pinned (state is
    # local-only and drifts by design). Absent is named, never silent.
    oracle_root = Path(args.state_root) if args.state_root else VAULT_STATE
    vault = vault_captures(oracle_root)
    try:
        if vault:
            stamp_problems = vault_stamp_problems(oracle_root)
            if stamp_problems:
                findings += [f"quest-log:vault-stamp: {p}" for p in stamp_problems]
            else:
                vault_findings = evaluate(read_document(oracle_root), pinned=False)
                findings += [f.replace("quest-log:", "quest-log:vault:")
                             for f in vault_findings]
    except (RuntimeError, ValueError, OSError) as exc:
        findings.append(f"quest-log:vault: the reader refused the local vault: {exc}")
    for f in findings:
        print(f, file=sys.stderr)
    if findings:
        print(f"quest_log_coverage_gate: {len(findings)} finding(s)", file=sys.stderr)
        return 1
    c = fixture_doc["header"]["counts"]
    if vault:
        print(f"quest_log_coverage_gate: PASS — fixture oracle consumed "
              f"{c['on_hand']} on-hand quest(s) over 2 committed fixture captures "
              f"({c['unresolved']} unresolved id(s) named as rows); local vault "
              f"oracle ran over {len(vault)} live capture(s) under a verified import stamp, structural checks "
              f"clean, its counts unpinned; capture age unrecorded, never a clock")
    else:
        print(f"quest_log_coverage_gate: PASS — fixture oracle consumed "
              f"{c['on_hand']} on-hand quest(s) over 2 committed fixture captures "
              f"({c['unresolved']} unresolved id(s) named as rows); "
              f"local-vault-oracle: SKIPPED — no {CAPTURE_GLOB} under "
              f"{oracle_root}/ on this checkout (character state is local-only, "
              f"never repo-tracked); unverified this run: the structural field-"
              f"travelling and ordering checks over live captures")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
