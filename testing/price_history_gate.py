#!/usr/bin/env python3
"""price_history_gate.py — the named consumer of the price-history capability.

TELEMETRY.md's rule: a field ships only when a named gate consumes it and a
finding is written from it. `ah_history.py --json` prints the price series and
own-sale outcomes; this gate runs that document and asserts EVERY field a
player reads, so an unconsumed field cannot ship. CI runs it from
`testing/capability_gate.py` (its CONSUMING_GATES list), not from a `ci.yml`
step: `ci.yml` is pinned by `testing/trust_root.py`, and a pull request cannot
re-pin the root manifest a gate is measured against.

The finding it produces: `price-history:<assertion>` — e.g. the observed series
for item 4601 drifting from the hand-checked FIXTURE capture under
`testing/fixtures/price-history/state/`, an own-sale outcome losing its `sold`
flag, or a row dropping `listings`, `quantity`, `source` or a timestamp.
Character state is local-only sample data (owner decision, 2026-12-12,
STATE-CONTRACT.md): a checkout and CI carry no captures, so hand-pinned numbers
can only live beside a hand-written fixture capture that never drifts. When the
local vault (`wow-character/`) does hold real auction captures, this gate also
runs the structural assertions over them as the richer oracle; when it does not,
it prints a named skip saying exactly what went unverified (the vault serves as
oracle only under the importer's stamp — an unstamped or drifted capture is a named refusal) — a silent skip is
indistinguishable from work. `--self-test` plants defects (a corrupted price in
a copy of the fixture capture and a dropped field) and requires the assertions
to go red, so a blinded gate cannot pass. The check is hermetic: it re-runs the
reader by subprocess, never imports a neighbour's `router/`.

    python3 testing/price_history_gate.py
    python3 testing/price_history_gate.py --self-test
    python3 testing/price_history_gate.py --attack dropped-field
    python3 testing/price_history_gate.py --state-root DIR   # oracle root

Exit 0 clean (or a self-test/attack that passed), 1 a finding, 2 usage/harness error.
"""
from __future__ import annotations

import argparse
import json
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
READER = ROOT / "wow-auction" / "router" / "scripts" / "ah_history.py"
# The oracle this gate always runs: a hand-written fixture capture, committed,
# immune to play. The local vault (`wow-character/`) is the richer oracle when
# a host carries it; character state is local-only and never repo-tracked.
FIXTURE_STATE = ROOT / "testing" / "fixtures" / "price-history" / "state"
FIXTURE_CAPTURE = FIXTURE_STATE / "atlas-hunter" / "atlas-auctions.json"
VAULT_STATE = ROOT / "wow-character"
CAPTURE_GLOB = "*/*-auctions.json"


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
    """Findings for one document. Empty list == the field is consumed and true."""
    findings: list[str] = []
    header = doc.get("header") or {}
    if header.get("build") != "wow-auction-price-history/1":
        findings.append("price-history:header-build: header.build != wow-auction-price-history/1")
    age = str(header.get("age_basis") or "")
    if "capturedAt" not in age or "clock" not in age:
        findings.append("price-history:age-basis: age must name capturedAt and disown a clock")
    prices = doc.get("price_rows") or []
    outcomes = doc.get("outcome_rows") or []
    if not any(len(r.get("seen") or []) > 1 and r.get("window_seconds", 0) > 0
               for r in prices):
        findings.append("price-history:no-series: no price row carries a measured observation series")
    if not any(r.get("sold") is True for r in outcomes):
        findings.append("price-history:no-sale: no own-sale outcome carries sold=true")
    for r in prices:
        if r.get("age_field") != "capturedAt":
            findings.append(f"price-history:age-field: item {r.get('item_id')} age is not from capturedAt")
            break
    # Every printed value travels beside the field it came from, so the reader
    # must name the raw fields on the row, not just a formatted number.
    for r in prices:
        if "minBuyout_copper" not in r or "seen" not in r:
            findings.append("price-history:unlabelled: a price row dropped minBuyout_copper/seen")
            break
    # Every field the reader prints must be consumed (TELEMETRY.md). A row that
    # loses listings/quantity/source or a timestamp is a finding, not a number
    # the site happens to draw.
    PRICE_FIELDS = ("listings", "quantity", "source", "observed_at",
                    "first_seen_at", "last_seen_at")
    for r in prices:
        missing = [f for f in PRICE_FIELDS if f not in r]
        if missing:
            findings.append(f"price-history:unlabelled: item {r.get('item_id')} dropped {','.join(missing)}")
            break
    OUTCOME_FIELDS = ("count", "timeLeftSeconds")
    for r in outcomes:
        missing = [f for f in OUTCOME_FIELDS if f not in r]
        if missing:
            findings.append(f"price-history:unlabelled: own-sale {r.get('item_id')} dropped {','.join(missing)}")
            break
    if pinned:
        counts = header.get("counts") or {}
        want = {"price_items": 3, "owned_rows": 2, "sold": 1, "multi_seen": 2}
        if counts != want:
            findings.append(f"price-history:counts: {counts} != hand-checked {want}")
        by_id = {r.get("item_id"): r for r in prices}
        row = by_id.get(4601)
        if not row or row.get("minBuyout_copper") != 114 or row.get("window_seconds") != 7072 \
                or [s.get("minBuyout") for s in row.get("seen")] != [115, 114]:
            findings.append("price-history:item-4601: observed series 115 -> 114 over 7072s drifted")
        oby = {r.get("item_id"): r for r in outcomes}
        sale = oby.get(7067)
        if not sale or sale.get("sold") is not True or sale.get("buyout_copper") != 3299:
            findings.append("price-history:item-7067: own-sale outcome sold=true buyout 3299c drifted")
    return findings


def self_test() -> int:
    checks = 0
    fixture = evaluate(read_document(FIXTURE_STATE), pinned=True)
    assert not fixture, f"fixture capture should be clean: {fixture}"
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
        assert not live, f"live vault capture should be structurally clean: {live}"
        print(f"self-test: local vault oracle ran over {len(vault)} capture(s) "
              f"under a verified import stamp")
    else:
        print("self-test: local vault oracle SKIPPED — no "
              f"{CAPTURE_GLOB} under {VAULT_STATE.name}/; structural assertions "
              "over live captures unverified on this checkout (character state "
              "is local-only, by design)")
    # Plant the defect the gate exists to catch: corrupt one observed price in
    # a scratch copy of the FIXTURE capture. The pinned assertion on item 4601
    # must go red.
    with tempfile.TemporaryDirectory() as tmp:
        state = Path(tmp) / "wow-character"
        dest = state / "atlas-hunter" / "atlas-auctions.json"
        dest.parent.mkdir(parents=True, exist_ok=True)
        doc = json.loads(FIXTURE_CAPTURE.read_text(encoding="utf-8"))
        doc["prices"]["Soft Banana Bread"]["minBuyout"] = 999999
        dest.write_text(json.dumps(doc, indent=1) + "\n", encoding="utf-8")
        plated = evaluate(read_document(state), pinned=True)
        assert plated, "a corrupted capture passed the pinned check (blinded gate)"
        assert any("item-4601" in f for f in plated), \
            f"planted defect went red for the wrong reason: {plated}"
        checks += 1
    # Second planted defect: a row loses a consumed field. The field-presence
    # assertion must go red by name, not silently pass a blinded row.
    dropped = read_document(FIXTURE_STATE)
    for r in dropped.get("price_rows") or []:
        r.pop("listings", None)
    blind = evaluate(dropped, pinned=False)
    assert any("listings" in f for f in blind), \
        f"a dropped listings field passed the gate (blinded gate): {blind}"
    checks += 1
    print(f"price_history_gate --self-test: {checks} checks passed; "
          f"2 planted defects died (corrupted item 4601, dropped listings named)")
    return 0


def attack(kind: str) -> int:
    """Plant a defect in the fixture document and report what the gate consumes."""
    if kind != "dropped-field":
        print(f"unknown attack: {kind}", file=sys.stderr)
        return 2
    doc = read_document(FIXTURE_STATE)
    for r in doc.get("price_rows") or []:
        r.pop("listings", None)
    findings = evaluate(doc, pinned=False)
    for f in findings:
        print(f)
    if not findings:
        print("attack: BLIND - the gate produced no finding for the dropped field")
        return 1
    print(f"attack: refused - {len(findings)} finding(s) named")
    return 0


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0] if __doc__ else "gate")
    ap.add_argument("--self-test", action="store_true")
    ap.add_argument("--state-root", help="override the local-vault oracle root (default: wow-character/)")
    ap.add_argument("--attack", help="plant a defect and show the finding (dropped-field)")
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
        print(f"price_history_gate: fixture harness error: {exc}", file=sys.stderr)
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
                findings += [f"price-history:vault-stamp: {p}" for p in stamp_problems]
            else:
                vault_findings = evaluate(read_document(oracle_root), pinned=False)
                findings += [f.replace("price-history:", "price-history:vault:")
                             for f in vault_findings]
    except (RuntimeError, ValueError, OSError) as exc:
        findings.append(f"price-history:vault: the reader refused the local vault: {exc}")
    for f in findings:
        print(f, file=sys.stderr)
    if findings:
        print(f"price_history_gate: {len(findings)} finding(s)", file=sys.stderr)
        return 1
    c = fixture_doc["header"]["counts"]
    if vault:
        print(f"price_history_gate: PASS — fixture oracle consumed "
              f"{c['price_items']} price row(s) ({c['multi_seen']} with a series) "
              f"and {c['owned_rows']} own-sale outcome(s) ({c['sold']} sold) from "
              f"the committed fixture capture; local vault oracle ran over "
              f"{len(vault)} live capture(s) under a verified import stamp, "
              f"structural checks clean, its counts "
              f"unpinned; ages from capturedAt")
    else:
        print(f"price_history_gate: PASS — fixture oracle consumed "
              f"{c['price_items']} price row(s) ({c['multi_seen']} with a series) "
              f"and {c['owned_rows']} own-sale outcome(s) ({c['sold']} sold) from "
              f"the committed fixture capture; local-vault-oracle: SKIPPED — no "
              f"{CAPTURE_GLOB} under {oracle_root}/ on this checkout (character "
              f"state is local-only, never repo-tracked); unverified this run: "
              f"the field-travelling and series-shape checks over live captures")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
