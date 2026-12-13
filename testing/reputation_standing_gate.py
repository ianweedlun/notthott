#!/usr/bin/env python3
"""reputation_standing_gate.py — the named consumer of the faction-standing capability.

TELEMETRY.md's rule: a field ships only when a named gate consumes it and a
finding is written from it. `reputation_standing.py --json` prints every
(character, faction) standing, the tiers and the derived distances; this gate
runs that document and asserts EVERY field a player reads, so an unconsumed
field cannot ship. CI runs it from `testing/capability_gate.py` (its
CONSUMING_GATES list), not from a `ci.yml` step: `ci.yml` is pinned by
`testing/trust_root.py`, and a pull request cannot re-pin the root manifest a
gate is measured against.

The finding it produces: `reputation:<assertion>` — an invented age, a row
dropping any of its ten fields, a derived value that disagrees with
ceiling/value/floor, a value outside its tier bounds, a fabricated standing on
an unobserved faction, unsorted rows, or counts drifting from the committed
FIXTURE captures under `testing/fixtures/reputation-standing/state/`.
Character state is local-only sample data (owner decision, 2026-12-12,
STATE-CONTRACT.md): a checkout and CI carry no captures, so hand-pinned
numbers can only live beside hand-written fixture captures that never drift.
When the local vault (`wow-character/`) does hold real captures, this gate
also runs the structural assertions over them as the richer oracle; when it
does not, it prints a named skip saying exactly what went unverified (the vault serves as
oracle only under the importer's stamp — an unstamped or drifted capture is a named refusal) — a
silent skip is indistinguishable from work. Over the vault the unknown-path
coverage probe (`no-coverage-row`) is a property of live play, not a data
defect: a fully-observed vault is named host-unverified on that check, never
red — the fixture pass owns the entry point's always-runs guarantee. `--self-test` plants defects in a
hand-constructed document (never borrowing a row that happens to exist in the
live data) and requires the fixture assertions to go red, so a blinded gate
cannot pass. The check is hermetic: it re-runs the reader by subprocess, never
imports a neighbour's `router/`.

    python3 testing/reputation_standing_gate.py
    python3 testing/reputation_standing_gate.py --self-test
    python3 testing/reputation_standing_gate.py --attack dropped-field
    python3 testing/reputation_standing_gate.py --state-root DIR   # oracle root

Exit 0 clean (or a self-test/attack that passed), 1 a finding, 2 usage/harness error.
"""
from __future__ import annotations

import argparse
import json
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
READER = ROOT / "wow-leveling" / "router" / "scripts" / "reputation_standing.py"
# The oracle this gate always runs: hand-written fixture captures, committed,
# immune to play. The local vault (`wow-character/`) is the richer oracle when
# a host carries it; character state is local-only and never repo-tracked.
FIXTURE_STATE = ROOT / "testing" / "fixtures" / "reputation-standing" / "state"
VAULT_STATE = ROOT / "wow-character"
CAPTURE_GLOB = "*/*-reputations.json"

# Every field the reader prints travels beside the field it came from. This is
# the consuming contract, held here independently of the reader's declaration.
ROW_FIELDS = ("dataset", "faction", "standing", "value", "ceiling", "floor",
              "to_next", "into_tier", "tier_span", "observed")
NUMERIC_FIELDS = ("value", "ceiling", "floor", "to_next", "into_tier", "tier_span")
UNOBSERVED = "not observed on this dump"

# Hand-checked against the two fixture captures on 2026-12-12, re-read from
# the raw JSON by eye: atlas-hunter (five factions, two negative tiers, an
# Honored city, a Darkspear Neutral) and boreas-mage (three factions, a Hated
# Darkspear, a Friendly Stormwind). These numbers cannot drift: the captures
# they describe are committed fixture bytes.
FIXTURE_COUNTS = {
    "captures": 2, "faction_union": 6, "rows": 12,
    "observed": 8, "unobserved": 4, "negative_value": 3,
    "at_tier_ceiling": 0,
}
FIXTURE_UNION = [
    "Argent Dawn", "Bloodsail Buccaneers", "Darkspear Trolls",
    "Stormwind", "Timbermaw Hold", "Undercity",
]
FIXTURE_STANDINGS = ["Friendly", "Hated", "Honored", "Neutral", "Unfriendly"]
FIXTURE_BY_STANDING = {"Friendly": 2, "Hated": 2, "Honored": 1,
                       "Neutral": 2, "Unfriendly": 1}
PINNED_DERIVATIONS = {
    "to_next": "ceiling - value (points until the next standing tier)",
    "into_tier": "value - floor (points into the current tier)",
    "tier_span": "ceiling - floor (the tier's width)",
}


def _row(ds, faction, standing, value, ceiling, floor):
    return {"dataset": ds, "faction": faction, "standing": standing,
            "value": value, "ceiling": ceiling, "floor": floor,
            "to_next": ceiling - value, "into_tier": value - floor,
            "tier_span": ceiling - floor, "observed": True}


def _unobserved(ds, faction):
    return {"dataset": ds, "faction": faction, "standing": UNOBSERVED,
            "value": None, "ceiling": None, "floor": None,
            "to_next": None, "into_tier": None, "tier_span": None,
            "observed": False}


# Rows read by hand from the fixture captures: two negative tiers, an Honored
# city, an unobserved faction, a Darkspear that is Hated on one character and
# Neutral on the other, and two characters' Stormwind at different standings.
SPOT_CHECKS = (
    _row("atlas-hunter", "Argent Dawn", "Friendly", 3140, 9000, 3000),
    _row("atlas-hunter", "Bloodsail Buccaneers", "Hated", -7250, -6000, -42000),
    _row("atlas-hunter", "Stormwind", "Honored", 20048, 21000, 9000),
    _row("atlas-hunter", "Timbermaw Hold", "Unfriendly", -2670, 0, -3000),
    _row("atlas-hunter", "Darkspear Trolls", "Neutral", 250, 3000, 0),
    _unobserved("atlas-hunter", "Undercity"),
    _row("boreas-mage", "Darkspear Trolls", "Hated", -7250, -6000, -42000),
    _row("boreas-mage", "Stormwind", "Friendly", 3225, 9000, 3000),
    _unobserved("boreas-mage", "Argent Dawn"),
    _row("boreas-mage", "Undercity", "Neutral", 500, 3000, 0),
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
    if header.get("build") != "reputation-standing/1":
        findings.append("reputation:header-build: header.build != reputation-standing/1")
    age = str(header.get("age_basis") or "")
    if "unrecorded" not in age or "clock" not in age:
        findings.append("reputation:age-basis: age must be unrecorded and disown a clock")
    if header.get("capture_age") != "unrecorded":
        findings.append("reputation:invented-age: the capture age was invented, not unrecorded")
    if header.get("derivations") != PINNED_DERIVATIONS:
        findings.append("reputation:derivations: a derived field lost its basis")
    rows = doc.get("standing_rows") or []
    if not rows:
        findings.append("reputation:empty: no standing rows to consume")
        return findings

    # Every printed value travels beside the field it came from. A row that
    # loses any of its ten fields is a finding, not a number the site draws.
    for r in rows:
        missing = [f for f in ROW_FIELDS if f not in r]
        if missing:
            findings.append(f"reputation:unlabelled: {r.get('dataset')}/"
                            f"{r.get('faction')} dropped {','.join(missing)}")
            break
    # An observed row must sit inside its tier and every derived value must be
    # the arithmetic of the fields it names. An unobserved row must claim no
    # standing and no number: a missing capture is unknown, never "no standing".
    for r in rows:
        if r.get("observed") is True:
            v, c, f = r.get("value"), r.get("ceiling"), r.get("floor")
            if not all(isinstance(x, int) for x in (v, c, f)):
                findings.append(f"reputation:unlabelled: observed {r.get('faction')} "
                                "has non-numeric tier fields")
                break
            if not (f <= v <= c):
                findings.append(f"reputation:tier-inconsistent: {r.get('faction')} "
                                f"value {v} is outside [{f},{c}]")
                break
            if (r.get("to_next") != c - v or r.get("into_tier") != v - f
                    or r.get("tier_span") != c - f):
                findings.append(f"reputation:derivation: {r.get('faction')} derived "
                                "value disagrees with ceiling/value/floor")
                break
        else:
            if (r.get("standing") != UNOBSERVED or r.get("observed") is not False
                    or any(r.get(k) is not None for k in NUMERIC_FIELDS)):
                findings.append(f"reputation:fabricated-standing: {r.get('faction')} "
                                "claims a standing or a number without a capture")
                break
    # Deterministic ordering: exact dataset, then casefolded faction, then name.
    keys = [(r.get("dataset"), (r.get("faction") or "").casefold(),
             r.get("faction") or "") for r in rows]
    if keys != sorted(keys):
        findings.append("reputation:unordered: standing rows are not in dataset/faction order")
    if not any(r.get("observed") is False for r in rows):
        findings.append("reputation:no-coverage-row: no unobserved row, so the unknown is invisible")

    if pinned:
        if header.get("counts") != FIXTURE_COUNTS:
            findings.append(f"reputation:counts: {header.get('counts')} != "
                            f"hand-checked {FIXTURE_COUNTS}")
        if header.get("faction_union") != FIXTURE_UNION:
            findings.append("reputation:union: faction union drifted from the fixture captures")
        if header.get("standings_observed") != FIXTURE_STANDINGS:
            findings.append("reputation:standings: standing labels drifted")
        if header.get("by_standing") != FIXTURE_BY_STANDING:
            findings.append("reputation:by-standing: the standing mix drifted")
        by_key = {(r.get("dataset"), r.get("faction")): r for r in rows}
        for want in SPOT_CHECKS:
            got = by_key.get((want["dataset"], want["faction"]))
            if got != want:
                findings.append(f"reputation:spot-{want['faction']}: "
                                "drifted from the raw dump")
                break
    return findings


def _base_doc() -> dict:
    """A correct, hand-constructed document; each defect mutates a fresh copy."""
    return {
        "header": {
            "build": "reputation-standing/1",
            "age_basis": "captured_from; the capture age is unrecorded, never a clock",
            "capture_age": "unrecorded",
            "counts": {"captures": 1, "faction_union": 2, "rows": 2,
                       "observed": 1, "unobserved": 1, "negative_value": 0,
                       "at_tier_ceiling": 0},
            "by_standing": {"Honored": 1},
            "derivations": dict(PINNED_DERIVATIONS),
            "faction_union": ["Darkspear Trolls", "Stormwind"],
            "standings_observed": ["Honored"],
        },
        "standing_rows": [
            _unobserved("subject-one", "Darkspear Trolls"),
            _row("subject-one", "Stormwind", "Honored", 18441, 21000, 9000),
        ],
    }


def self_test() -> int:
    checks = 0
    defects = 0
    fixture = evaluate(read_document(FIXTURE_STATE), pinned=True)
    assert not fixture, f"fixture captures should be clean: {fixture}"
    checks += 1
    # The local vault, when this host carries one, is the richer oracle here
    # too: structural assertions only (its numbers are nobody's pin). Absent
    # is a named skip, never a silent pass.
    vault = vault_captures(VAULT_STATE)
    if vault:
        stamp_problems = vault_stamp_problems(VAULT_STATE)
        assert not stamp_problems, ("the vault stamp refuses the oracle: "
                                    + "; ".join(stamp_problems))
        live = evaluate(read_document(None), pinned=False)
        # `no-coverage-row` over the vault is a fact about live data, not a
        # defect: a character whose every tracked faction was observed
        # cannot exercise the unknown row. It is named-unverified on the vault
        # pass (the fixture pass below keeps proving the entry point always
        # runs); every other vault finding is a data defect and stays red.
        live_defects = [f for f in live if "no-coverage-row" not in f]
        assert not live_defects, \
            f"live vault capture should be structurally clean: {live_defects}"
        note = ("" if len(live_defects) == len(live) else
                " — vault carries no unobserved row: the unknown-labelling "
                "check is fixture-proved, host-unverified on live data")
        print(f"self-test: local vault oracle ran over {len(vault)} capture(s) "
              f"under a verified import stamp{note}")
    else:
        print("self-test: local vault oracle SKIPPED — no "
              f"{CAPTURE_GLOB} under {VAULT_STATE.name}/; structural assertions "
              "over live captures unverified on this checkout (character state "
              "is local-only, by design)")
    # Every planted defect is synthetic, so the self-test keeps working when
    # the fixture data changes. The clean synthetic doc must itself be clean.
    assert not evaluate(_base_doc(), pinned=False), "clean synthetic doc raised a finding"
    checks += 1

    # Defect 1: a row loses a consumed field, named by the finding.
    d = _base_doc()
    d["standing_rows"][1].pop("to_next")
    planted = evaluate(d, pinned=False)
    assert any("to_next" in f for f in planted), \
        f"a dropped to_next field passed the gate: {planted}"
    checks += 1; defects += 1
    # Defect 2: an unobserved faction is given a standing it never captured.
    d = _base_doc()
    d["standing_rows"][0]["standing"] = "Neutral"
    planted = evaluate(d, pinned=False)
    assert any("fabricated-standing" in f for f in planted), \
        f"a fabricated standing passed the gate: {planted}"
    checks += 1; defects += 1
    # Defect 3: a wrong schema build.
    d = _base_doc()
    d["header"]["build"] = "wrong/1"
    planted = evaluate(d, pinned=False)
    assert any("header-build" in f for f in planted), \
        f"a wrong build passed the gate: {planted}"
    checks += 1; defects += 1
    # Defect 4: an invented age (the reader must never read a clock).
    d = _base_doc()
    d["header"]["capture_age"] = "2026-12-07T16:43:00+00:00"
    planted = evaluate(d, pinned=False)
    assert any("invented-age" in f for f in planted), \
        f"an invented capture age passed the gate: {planted}"
    checks += 1; defects += 1
    # Defect 5: a derived number drifts from its basis fields.
    d = _base_doc()
    d["standing_rows"][1]["to_next"] = 999
    planted = evaluate(d, pinned=False)
    assert any("derivation" in f for f in planted), \
        f"a wrong derived value passed the gate: {planted}"
    checks += 1; defects += 1
    # Defect 6: a value outside its tier bounds.
    d = _base_doc()
    d["standing_rows"][1]["value"] = 99999
    planted = evaluate(d, pinned=False)
    assert any("tier-inconsistent" in f for f in planted), \
        f"a value outside its tier passed the gate: {planted}"
    checks += 1; defects += 1
    # Defect 7: rows out of order.
    d = _base_doc()
    d["standing_rows"].reverse()
    planted = evaluate(d, pinned=False)
    assert any("unordered" in f for f in planted), \
        f"unsorted rows passed the gate: {planted}"
    checks += 1; defects += 1
    # Defect 8: the fixture count drifts on a copy of the fixture document.
    drift = read_document(FIXTURE_STATE)
    drift["header"]["counts"]["rows"] = 999
    planted = evaluate(drift, pinned=True)
    assert any("counts" in f for f in planted), \
        f"a drifted pinned count passed the gate: {planted}"
    checks += 1; defects += 1
    print(f"reputation_standing_gate --self-test: {checks} checks passed; "
          f"{defects} planted defects died (dropped field, fabricated standing, "
          f"wrong build, invented age, wrong derivation, tier escape, unordered, "
          f"drifted count)")
    return 0


def attack(kind: str) -> int:
    """Plant a named defect in a synthetic document and print the finding."""
    doc = _base_doc()
    if kind == "dropped-field":
        doc["standing_rows"][1].pop("to_next")
    elif kind == "fabricated-standing":
        doc["standing_rows"][0]["standing"] = "Neutral"
    elif kind == "invented-age":
        doc["header"]["capture_age"] = "2026-12-01T00:00:00Z"
    elif kind == "bad-derivation":
        doc["standing_rows"][1]["to_next"] = 999
    elif kind == "unordered":
        doc["standing_rows"].reverse()
    else:
        print(f"unknown attack: {kind}", file=sys.stderr)
        return 2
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
        print(f"reputation_standing_gate: fixture harness error: {exc}", file=sys.stderr)
        return 2
    findings = evaluate(fixture_doc, pinned=True)
    # Pass 2 — the local vault oracle where this host carries one: structural
    # assertions over the real captures, no numbers pinned (state is
    # local-only and drifts by design). Absent is named, never silent.
    oracle_root = Path(args.state_root) if args.state_root else VAULT_STATE
    vault = vault_captures(oracle_root)
    vault_unverified: list[str] = []
    try:
        if vault:
            stamp_problems = vault_stamp_problems(oracle_root)
            if stamp_problems:
                findings += [f"reputation:vault-stamp: {p}" for p in stamp_problems]
            else:
                vault_findings = evaluate(read_document(oracle_root), pinned=False)
                # The unknown-path coverage probe is a property of live play,
                # not of the data's integrity: a fully-observed vault cannot
                # exercise the unobserved row. Name it as unverified instead
                # of turning the gate red — the fixture pass owns the always-
                # runs guarantee. Every other vault finding is a real defect.
                vault_unverified = [f for f in vault_findings
                                    if "no-coverage-row" in f]
                findings += [f.replace("reputation:", "reputation:vault:")
                             for f in vault_findings
                             if "no-coverage-row" not in f]
    except (RuntimeError, ValueError, OSError) as exc:
        findings.append(f"reputation:vault: the reader refused the local vault: {exc}")
    for f in findings:
        print(f, file=sys.stderr)
    if findings:
        print(f"reputation_standing_gate: {len(findings)} finding(s)", file=sys.stderr)
        return 1
    c = fixture_doc["header"]["counts"]
    if vault:
        unverified_note = (
            "; host-unverified: the vault holds no unobserved row, so the "
            "unknown-labelling check ran fixture-only this run"
            if vault_unverified else "")
        print(f"reputation_standing_gate: PASS — fixture oracle consumed "
              f"{c['rows']} standing row(s) over {c['captures']} fixture capture(s) "
              f"({c['observed']} observed, {c['unobserved']} not observed on this "
              f"dump); local vault oracle ran over {len(vault)} live capture(s) under a verified import stamp, "
              f"structural checks clean, its counts unpinned{unverified_note}; every derived value "
              f"checked against ceiling/value/floor; capture age unrecorded, "
              f"never a clock")
    else:
        print(f"reputation_standing_gate: PASS — fixture oracle consumed "
              f"{c['rows']} standing row(s) over {c['captures']} fixture capture(s) "
              f"({c['observed']} observed, {c['unobserved']} not observed on this "
              f"dump); local-vault-oracle: SKIPPED — no {CAPTURE_GLOB} under "
              f"{oracle_root}/ on this checkout (character state is local-only, "
              f"never repo-tracked); unverified this run: the derivation, tier-"
              f"bounds and unknown-labelling checks over live captures")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
