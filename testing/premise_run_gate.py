#!/usr/bin/env python3
"""The premise-run gate: the premise gate must actually have run at the head.

Why this exists (card t_7f99af18): the premise gate startup-failed on every
``pull_request_target`` event from #635 onward — 98 runs, zero jobs — and
nothing noticed for a day. A startup-failed suite creates **no check runs**,
so ``gh pr checks`` omits it entirely: a cold verify that read ``gh pr
checks`` was truthful ("CI green") while the gate was dead. #661/#665 fixed
the gate (workflow re-registration, then the ``pull_request`` ->
``workflow_run`` handoff); this gate is the detector the outage was missing.

Given the head being verified, it reads the Actions runs API for the premise
workflow at that head and refuses when

- ``premise-startup-failure``  a premise run at the head has conclusion
                               ``startup_failure`` (a suite that never
                               started is invisible to check runs, so
                               ``gh pr checks`` cannot be the evidence);
- ``premise-target-blocked``   the head's ``premise-gate.yml`` declares
                               ``pull_request_target`` — the shape GitHub
                               blocks on this public repo, which
                               startup-fails with zero jobs;
- ``premise-run-missing``      the head carries the handoff
                               (``premise-gate.yml`` declares the
                               ``pull_request`` trigger) and a PR event
                               produced no premise run at all;
- ``premise-run-pending``      no premise run at the head has succeeded yet
                               and at least one is queued or running — the
                               verdict does not exist yet;
- ``premise-run-not-success``  every completed run at the head ended
                               without success (D4's red for a stale/review
                               verdict included, and a cancelled run graded
                               nothing);
- ``runs-api-failed``          the runs API could not be read. An
                               unreadable API is a refusal, never an
                               absent run: tolerating it would print a
                               green receipt over a gate nobody checked.

Absence is tolerated only where the branch predates the handoff: a head with
no ``pull_request`` trigger cannot produce a run, and refusing it would
punish every PR cut before #665. The tolerance is printed into the receipt,
never silent — the receipt names the head and either the premise run id +
conclusion or the reason there is none.

A missing run is re-read twice, ten seconds apart, before it is called dead:
the runs list index lags a fresh push by seconds (seen live on this card's
own branch — the premise run was absent from the list endpoint while its
check run was already visible in ``gh pr checks``), and a race must not be
reported as a dead gate.

The shape is read from the verified tree (``--root``, default this
repository), the runs from the API at ``--head`` (default the tree's HEAD),
so the two always describe the same commit.

Usage:
  premise_run_gate.py [--head SHA] [--repo OWNER/REPO] [--root DIR]
  premise_run_gate.py --self-test
"""
from __future__ import annotations

import argparse
import json
import os
import re
import subprocess
import sys
import tempfile
import time
from pathlib import Path

import gates_common
from gates_common import REPO_ROOT, fail

GATE = "premise_run_gate"
GATE_REL = ".github/workflows/premise-gate.yml"
LEGACY_GATE_REL = ".github/workflows/premise-check.yml"
PREMISE_PATHS = frozenset((GATE_REL, LEGACY_GATE_REL))
PREMISE_NAME = "premise-check"
PR_EVENTS = frozenset(("pull_request", "pull_request_target"))
PAGE = 100
# The runs list index lags a fresh push by seconds; a missing run is re-read
# this many times, this many seconds apart, before it is called dead.
MISSING_RETRIES = 2
MISSING_RETRY_SECONDS = 10
_ON_RE = re.compile(r"(?m)^on:[ \t]*(.*)$")
_EVENT_KEY_RE = re.compile(r"^\s+([a-z_]+):")


def declared_events(text: str) -> set[str]:
    """The event names a workflow's ``on:`` key declares.

    Handles the block form (``on:`` then indented ``pull_request:``) and the
    inline list (``on: [pull_request, push]``); comments and nested keys are
    ignored. A missing ``on:`` is the empty set — a workflow that no event
    can start.
    """
    m = _ON_RE.search(text)
    if not m:
        return set()
    inline = m.group(1).strip()
    if inline.startswith("["):
        inner = inline.strip().strip("[]")
        return {p.strip().strip("'\"") for p in inner.split(",") if p.strip()}
    events: set[str] = set()
    for line in text[m.end():].splitlines():
        if not line.strip() or line.lstrip().startswith("#"):
            continue
        if line[0] not in " \t":
            break  # the next top-level key ends the on: block
        key = _EVENT_KEY_RE.match(line)
        if key:
            events.add(key.group(1))
    return events


def classify_tree(root: Path | None) -> tuple[str, str]:
    """Return ``(shape, reason)`` for the verified tree.

    ``handoff``   .github/workflows/premise-gate.yml declares pull_request
    ``target``    it declares pull_request_target (the blocked shape)
    ``predates``  no gate file, or no pull_request trigger to start one
    """
    if root is None:
        return "predates", "no tree was given to read the head's workflows"
    path = root / GATE_REL
    if not path.exists():
        return "predates", f"the head carries no {GATE_REL}"
    try:
        text = path.read_text()
    except (OSError, UnicodeDecodeError) as exc:
        return "predates", f"{GATE_REL} is unreadable at the head ({exc})"
    events = declared_events(text)
    if "pull_request_target" in events:
        return "target", f"{GATE_REL} declares pull_request_target at the head"
    if "pull_request" in events:
        return "handoff", f"{GATE_REL} declares the pull_request trigger"
    return "predates", f"{GATE_REL} declares no pull_request trigger at the head"


def is_premise(run: dict) -> bool:
    """True for a run of the premise workflow, whichever path registered it."""
    path = (run.get("path") or "").lstrip("/")
    return path in PREMISE_PATHS or run.get("name") == PREMISE_NAME


def decide(runs: list[dict], shape: str, reason: str,
           head: str) -> tuple[bool, str, str]:
    """Return ``(ok, rule, detail)`` for the runs at ``head``. Pure."""
    premise = [r for r in runs if is_premise(r)]

    started = [r for r in premise if r.get("conclusion") == "startup_failure"]
    if started:
        ids = ", ".join(f"{r.get('id')} ({r.get('event')})" for r in started)
        return False, "premise-startup-failure", (
            f"premise run(s) {ids} at {head} are startup_failure: the suite "
            f"never started, created zero check runs, and is therefore "
            f"invisible to `gh pr checks` — the gate did not grade this head")

    if shape == "target":
        return False, "premise-target-blocked", (
            f"{reason} — GitHub blocks that event on this public repo, so the "
            f"premise gate startup-fails with zero jobs and no check run; the "
            f"pull_request -> workflow_run handoff is the working shape")

    # A PR event is the graded path; the push leg (main only) is accepted as
    # evidence so a main sha is not refused as if a PR were missing.
    evidence = ([r for r in premise if r.get("event") in PR_EVENTS]
                or [r for r in premise if r.get("event") == "push"])
    if not evidence:
        if shape == "handoff":
            return False, "premise-run-missing", (
                f"no premise run exists at {head} though {reason}: a PR event "
                f"produced none, so the premise verdict for this head is "
                f"missing, not green")
        return True, "", (
            f"premise=none — tolerated: {reason}; no startup_failure run "
            f"exists at this head and no PR event could start one")

    # A head is graded once any completed run at it succeeded. Later runs at
    # the same sha (the `labeled` event when verify/pass is set) are re-checks
    # of the same commit: a success already answers for the head, and an
    # earlier red from a since-edited body is superseded by a later green.
    succeeded = [r for r in evidence
                 if r.get("status") == "completed"
                 and r.get("conclusion") == "success"]
    if succeeded:
        best = max(succeeded, key=lambda r: r.get("id") or 0)
        return True, "", (
            f"premise_run={best.get('id')} event={best.get('event')} "
            f"conclusion={best.get('conclusion')}")

    pending = [r for r in evidence if r.get("status") != "completed"]
    if pending:
        ids = ", ".join(f"{r.get('id')} ({r.get('status')})" for r in pending)
        return False, "premise-run-pending", (
            f"premise run(s) {ids} at {head} have not finished and none "
            f"succeeded: no verdict exists yet, so the head is not verified")

    bad = [r for r in evidence if r.get("conclusion") != "success"]
    ids = ", ".join(f"{r.get('id')} ({r.get('conclusion')})" for r in bad)
    return False, "premise-run-not-success", (
        f"premise run(s) {ids} at {head} completed without success — a "
        f"stale/review verdict is a red run (D4) and a cancelled run graded "
        f"nothing; neither is a verified head")


def choose(repo: str, head: str, shape: str, reason: str,
           fetch=None, sleep=None) -> tuple[bool, str, str]:
    """``decide`` over the runs API, re-reading a missing run once.

    The runs index lags a fresh push by seconds (seen live: the premise run
    for a new head was absent from the list endpoint while its check run was
    already visible), so a single "no run" read would refuse a head that is
    graded. A missing run is re-read after a short wait before it is called
    dead; every other verdict is taken as read.
    """
    fetch = fetch or fetch_runs
    sleep = sleep or time.sleep
    ok, rule, detail = decide(fetch(repo, head), shape, reason, head)
    for _ in range(MISSING_RETRIES):
        if rule != "premise-run-missing":
            break
        sleep(MISSING_RETRY_SECONDS)
        ok, rule, detail = decide(fetch(repo, head), shape, reason, head)
    return ok, rule, detail


def head_sha(root: Path) -> str:
    p = subprocess.run(["git", "rev-parse", "HEAD"], cwd=root,
                       capture_output=True, text=True)
    if p.returncode != 0:
        fail(GATE, "head-unreadable",
             f"`git rev-parse HEAD` failed in {root} (rc {p.returncode}): "
             f"{p.stderr.strip()}")
    return p.stdout.strip()


def repo_slug(root: Path) -> str:
    """``OWNER/REPO`` from the environment or the origin remote."""
    env = os.environ.get("GITHUB_REPOSITORY", "").strip()
    if env:
        return env
    p = subprocess.run(["git", "config", "--get", "remote.origin.url"],
                       cwd=root, capture_output=True, text=True)
    m = re.search(r"[:/]([^/:]+/[^/]+?)(?:\.git)?$", p.stdout.strip())
    if not m:
        fail(GATE, "repo-unresolved",
             f"no GITHUB_REPOSITORY and no origin remote in {root}: the runs "
             f"API needs a repository")
    return m.group(1)


def fetch_runs(repo: str, sha: str) -> list[dict]:
    """Every Actions run at ``sha``, paginated. A failure exits non-zero."""
    runs: list[dict] = []
    page = 1
    while True:
        path = (f"repos/{repo}/actions/runs?head_sha={sha}"
                f"&per_page={PAGE}&page={page}")
        p = subprocess.run(["gh", "api", path], capture_output=True, text=True)
        if p.returncode != 0:
            fail(GATE, "runs-api-failed",
                 f"`gh api {path}` failed (rc {p.returncode}): "
                 f"{p.stderr.strip() or p.stdout.strip()} — an unreadable runs "
                 f"API is a refusal, never an absent run")
        try:
            doc = json.loads(p.stdout)
        except json.JSONDecodeError as exc:
            fail(GATE, "runs-api-failed",
                 f"`gh api {path}` returned non-JSON: {exc}")
        batch = doc.get("workflow_runs") or []
        runs.extend(batch)
        if len(batch) < PAGE:
            return runs
        page += 1


def _self_test() -> None:
    plants = 0

    def run(rid: int, event: str = "pull_request", status: str = "completed",
            conclusion: str | None = "success", path: str = GATE_REL,
            name: str = PREMISE_NAME) -> dict:
        return {"id": rid, "event": event, "status": status,
                "conclusion": conclusion, "path": path, "name": name}

    def check(name: str, runs: list[dict], shape: str, reason: str,
              want_ok: bool, want_rule: str) -> str:
        nonlocal plants
        plants += 1
        ok, rule, detail = decide(runs, shape, reason, "h" * 12)
        if ok != want_ok or rule != want_rule:
            fail(GATE, f"plant-{name}",
                 f"decide() returned ok={ok} rule={rule!r}, want "
                 f"ok={want_ok} rule={want_rule!r}")
        if want_ok and want_rule:
            fail(GATE, f"plant-{name}", "a green verdict named a rule")
        return detail

    handoff = "gate declares pull_request"
    predates = "the head carries no .github/workflows/premise-gate.yml"

    # A completed, successful PR run at the head is the receipt.
    detail = check("handoff-success", [run(101)], "handoff", handoff,
                   True, "")
    if detail != "premise_run=101 event=pull_request conclusion=success":
        fail(GATE, "plant-receipt-shape",
             f"receipt detail is {detail!r}; it must name the run id and "
             f"conclusion")
    # The push leg (main) is evidence too, so a main sha is not refused.
    check("main-push-leg", [run(102, event="push")], "handoff", handoff,
          True, "")
    # The legacy path is the same workflow under its old filename.
    check("legacy-path", [run(103, path=LEGACY_GATE_REL)], "handoff", handoff,
          True, "")

    # Startup failure refuses — and the tolerance never swallows it.
    check("startup-failure",
          [run(104, event="pull_request_target", conclusion="startup_failure",
               path=LEGACY_GATE_REL)], "handoff", handoff,
          False, "premise-startup-failure")
    check("startup-beats-tolerance",
          [run(105, event="pull_request_target", conclusion="startup_failure")],
          "predates", predates, False, "premise-startup-failure")

    # Handoff present but no run at all: the invisible-dead-gate shape.
    check("missing-handoff", [], "handoff", handoff,
          False, "premise-run-missing")
    # No trigger at the head: absence is tolerated and named in the receipt.
    detail = check("missing-predates", [], "predates", predates, True, "")
    if "tolerated" not in detail or predates not in detail:
        fail(GATE, "plant-tolerance-note",
             f"a tolerated absence must name the reason; detail={detail!r}")

    # A run that has not finished has no verdict.
    check("pending", [run(106, status="in_progress", conclusion=None)],
          "handoff", handoff, False, "premise-run-pending")
    check("queued", [run(107, status="queued", conclusion=None)],
          "handoff", handoff, False, "premise-run-pending")
    # Finished without success: D4's red, and a cancelled run.
    check("failed", [run(108, conclusion="failure")], "handoff", handoff,
          False, "premise-run-not-success")
    check("cancelled", [run(109, conclusion="cancelled")], "handoff", handoff,
          False, "premise-run-not-success")
    # Another workflow's run at the head is not premise evidence.
    check("non-premise-run",
          [run(110, name="ci", path=".github/workflows/ci.yml")],
          "handoff", handoff, False, "premise-run-missing")
    # The blocked shape refuses even when a pull_request leg went green.
    check("target-shape", [run(111)], "target",
          "premise-gate.yml declares pull_request_target at the head",
          False, "premise-target-blocked")

    # A success at the head answers for it: the `labeled` re-check (which the
    # verify/pass label starts) must not turn a graded head into a refusal.
    detail = check("success-with-pending",
                   [run(112), run(113, status="in_progress", conclusion=None)],
                   "handoff", handoff, True, "")
    if "premise_run=112" not in detail:
        fail(GATE, "plant-success-with-pending",
             f"the receipt must name the succeeded run; detail={detail!r}")
    # A body edited after a red is re-graded at the same sha: the later green
    # is the verdict.
    detail = check("red-then-green",
                   [run(114, conclusion="failure"), run(115)],
                   "handoff", handoff, True, "")
    if "premise_run=115" not in detail:
        fail(GATE, "plant-red-then-green",
             f"the later green must be the receipt; detail={detail!r}")
    # A red with a re-check still running is pending, not a verdict.
    check("red-then-pending",
          [run(116, conclusion="failure"),
           run(117, status="queued", conclusion=None)],
          "handoff", handoff, False, "premise-run-pending")

    # The runs index lags a fresh push: a missing run is re-read before it is
    # called dead, and the re-read that finds it is the receipt.
    plants += 1
    answers = [[], [run(118)]]
    slept: list[float] = []

    def lagging(_repo, _head):
        return list(answers.pop(0) if len(answers) > 1 else answers[0])

    ok, rule, _detail = choose("O/R", "h" * 12, "handoff", handoff,
                               fetch=lagging, sleep=slept.append)
    if not ok or rule:
        fail(GATE, "plant-index-lag",
             f"a run that appears on the re-read must pass, got ok={ok} "
             f"rule={rule!r}")
    if slept != [MISSING_RETRY_SECONDS]:
        fail(GATE, "plant-index-lag-sleep",
             f"the re-read slept {slept!r}, want [{MISSING_RETRY_SECONDS}]")
    # A run that is really absent still refuses, after the bounded re-reads.
    plants += 1
    slept = []
    ok, rule, _detail = choose("O/R", "h" * 12, "handoff", handoff,
                               fetch=lambda _r, _h: [], sleep=slept.append)
    if ok or rule != "premise-run-missing":
        fail(GATE, "plant-missing-after-retries",
             f"an absent run must still refuse, got ok={ok} rule={rule!r}")
    if slept != [MISSING_RETRY_SECONDS] * MISSING_RETRIES:
        fail(GATE, "plant-missing-retry-count",
             f"slept {slept!r}, want {MISSING_RETRIES} re-reads")

    # The shape reader, on real files: both YAML forms, the blocked shape,
    # and absence.
    with tempfile.TemporaryDirectory() as td:
        for name, (text, want) in _TREE_CASES:
            root = Path(td) / name
            path = root / GATE_REL
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(text)
            plants += 1
            shape, _reason = classify_tree(root)
            if shape != want:
                fail(GATE, f"plant-tree-{name}",
                     f"classify_tree -> {shape!r}, want {want!r}")
        plants += 1
        shape, _reason = classify_tree(Path(td) / "absent")
        if shape != "predates":
            fail(GATE, "plant-tree-absent",
                 f"a tree with no workflow classified {shape!r}, want 'predates'")

    # The shipped workflow is the handoff shape: the fixtures describe this
    # repository, not a whiteboard.
    plants += 1
    shape, _reason = classify_tree(REPO_ROOT)
    if shape != "handoff":
        fail(GATE, "plant-shipped-shape",
             f"{GATE_REL} at this tree classifies {shape!r}, want 'handoff'")

    # Fail-loud: an unreadable runs API must exit non-zero, never read as
    # "no runs at this head".
    real_run = subprocess.run
    plants += 1

    def broken(cmd, **kwargs):
        return subprocess.CompletedProcess(cmd, 3, "", "gh: Not Found (HTTP 404)")

    subprocess.run = broken
    try:
        fetch_runs("O/R", "h" * 12)
    except SystemExit as e:
        if e.code != 1:
            fail(GATE, "plant-api-fail-loud",
                 f"an unreadable API exited {e.code}, want 1")
    else:
        fail(GATE, "plant-api-fail-loud",
             "fetch_runs returned on a failing API instead of refusing")
    finally:
        subprocess.run = real_run

    print(f"premise_run_gate OK: {plants} planted defects die by name "
          f"(startup_failure, target shape, missing run on the handoff, "
          f"tolerated absence pre-handoff, pending, failure, cancelled, "
          f"non-premise run, a success outranking a later re-check and an "
          f"earlier red, a red with a re-check still running, the runs-index "
          f"lag re-read (and its bound), both YAML trigger forms, the shipped "
          f"handoff shape, and a failed runs API) + the receipt names the run "
          f"id and conclusion")


_TREE_CASES = (
    ("block-pull_request", ("on:\n  pull_request:\n    types: [opened]\n",
                            "handoff")),
    ("inline-list", ("on: [pull_request, push]\n", "handoff")),
    ("target", ("on:\n  pull_request_target:\n    types: [opened]\n", "target")),
    ("no-trigger", ("on:\n  workflow_dispatch:\n", "predates")),
)


def main(argv: list[str]) -> int:
    ap = argparse.ArgumentParser(description="the premise gate ran at the head")
    ap.add_argument("--head", help="the verified head sha (default: HEAD)")
    ap.add_argument("--repo", help="OWNER/REPO (default: GITHUB_REPOSITORY or origin)")
    ap.add_argument("--root", default=str(REPO_ROOT),
                    help="the verified tree (default: this repository)")
    ap.add_argument("--self-test", action="store_true")
    args = ap.parse_args(argv)

    if args.self_test:
        _self_test()
        return 0

    root = Path(args.root)
    head = args.head or head_sha(root)
    repo = args.repo or repo_slug(root)
    shape, reason = classify_tree(root)
    ok, rule, detail = choose(repo, head, shape, reason)
    if not ok:
        fail(GATE, rule, detail)
    print(f"premise_run_gate: head={head} {detail}")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
