#!/usr/bin/env python3
"""The exact-head gate: no PR is green on a check-run pinned to another sha.

Why this exists (card t_773415aa, owner order 2026-12-18 improvement pick
#1): a CI rollup can be green on a sha that is not the PR head. PR #669
shipped a "Verified" receipt backed by check-runs green on a stale head, and
cold verifies kept finding ``premise-run-missing`` on heads whose evidence was
quoted from a parent commit. This gate closes the category: **every check-run
attached to the PR must carry ``head_sha`` equal to the checked-out head, and
every check-run the checked-out tree's workflows owe at that head must exist.**

Refusals (all named, all exit 1):

- ``stale-head-check``       a check-run's ``head_sha`` is not the PR head,
                             or the PR's ``headRefOid`` has moved away from
                             the checked-out sha;
- ``expected-run-missing``   a check-run the tree's workflows declare for this
                             event does not exist at the head — the
                             ``premise-run-missing`` lie in machine form;
- ``expected-scope-incomplete`` the tree no longer declares the required CI
                             scope-group jobs, so the gate cannot grade a head;
- ``check-runs-api-failed``  the check-runs API could not be read. An
                             unreadable API is a refusal, never an absent run.

A **SKIPPED but completed** check-run is fine: the run exists, so its head is
proven. The ``rescan`` / ``carry-forward-on-main`` SKIPPED patterns on PR #676
are exactly this shape. A **non-existent** run is not fine. Conclusions are
never graded here — required status checks grade their own conclusions; this
gate grades only *which head the evidence describes* and *that the evidence
exists*. Grading conclusions as well would make the job wait on itself.

Head-pinned by construction: the expected head is ``git rev-parse HEAD`` of
the checked-out tree (the CI job checks out the PR head sha explicitly), the
expected check-run set is derived from ``.github/workflows/*.yml`` **in that
same tree**, and the PR's ``headRefOid`` is read from the API and refused if
it disagrees with the checkout. Nothing floats to a branch name or "latest".

Usage:
  exact_head_gate.py [--head SHA] [--pr N] [--repo OWNER/REPO]
                     [--root DIR] [--event NAME] [--action NAME]
  exact_head_gate.py --self-test
"""
from __future__ import annotations

import argparse
import json
import os
import re
import subprocess
import sys
import tempfile
from pathlib import Path

import gates_common
from gates_common import REPO_ROOT, fail

GATE = "exact_head_gate"
WORKFLOW_DIR = ".github/workflows"
PAGE = 100
DEFAULT_PR_TYPES = frozenset(("opened", "synchronize", "reopened"))
# The CI site/data scope group of required status checks. Derived expected
# jobs must always contain these: a tree that drops one has removed the very
# enforcement the gate grades, so there is nothing left to call green.
REQUIRED_JOBS = frozenset(("contract", "importer", "exact-head"))

_ON_RE = re.compile(r"(?m)^on:[ \t]*(.*)$")
# Only two-space-indented keys are events directly under `on:`; four-space
# keys (`types:`, `branches:`, `workflows:`) are inside an event's block.
_EVENT_KEY_RE = re.compile(r"^ {2}([a-z_]+):")
_JOB_KEY_RE = re.compile(r"^  ([A-Za-z0-9_-]+):[ \t]*$")
_TYPES_RE = re.compile(r"^\s+types:[ \t]*\[([^\]]*)\]", re.MULTILINE)

GRAPHQL = """query {
  repository(owner: "%(owner)s", name: "%(name)s") {
    pullRequest(number: %(number)d) {
      headRefOid
      commits(last: 1) {
        nodes {
          commit {
            statusCheckRollup {
              contexts(first: %(page)d) {
                pageInfo { hasNextPage }
                nodes {
                  __typename
                  ... on CheckRun {
                    name
                    status
                    conclusion
                    checkSuite { commit { oid } }
                  }
                }
              }
            }
          }
        }
      }
    }
  }
}"""


def fail_here(rule: str, detail: str) -> None:
    """Bind the gate's name to the shared named-refusal convention."""
    fail(GATE, rule, detail)


def declared_events(text: str) -> set[str]:
    """The event names a workflow's ``on:`` key declares.

    Handles the block form (``on:`` then indented ``pull_request:``) and the
    inline list (``on: [pull_request, push]``). Comments and nested keys are
    ignored; a missing ``on:`` is the empty set.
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


def declared_types(text: str, event: str) -> set[str] | None:
    """The ``types:`` of one event block, or None for GitHub's defaults.

    Only the ``types:`` inside the requested event's own ``on:`` block is
    read; another event's types (``push`` has none, ``pull_request`` does)
    must not leak into the answer.
    """
    m = _ON_RE.search(text)
    if not m or m.group(1).strip().startswith("["):
        return None
    block: list[str] = []
    for line in text[m.end():].splitlines():
        if line.strip() and line[0] not in " \t":
            break
        block.append(line)
    joined = "\n".join(block)
    em = re.search(r"(?m)^  " + re.escape(event) + r":[ \t]*$", joined)
    if not em:
        return None
    tail = joined[em.end():]
    nxt = re.search(r"(?m)^  [a-z_]+:", tail)
    if nxt:
        tail = tail[:nxt.start()]
    tm = _TYPES_RE.search(tail)
    if not tm:
        return None
    return {p.strip().strip("'\"") for p in tm.group(1).split(",") if p.strip()}


def declared_jobs(text: str) -> set[str]:
    """Job ids declared under a workflow's top-level ``jobs:`` key."""
    jobs: set[str] = set()
    in_jobs = False
    for line in text.splitlines():
        if line.rstrip() == "jobs:":
            in_jobs = True
            continue
        if not in_jobs:
            continue
        if line.strip() and line[0] not in " \t":
            break  # the next top-level key ends the jobs: block
        m = _JOB_KEY_RE.match(line)
        if m:
            jobs.add(m.group(1))
    return jobs


def expected_jobs(root: Path, event: str, action: str | None) -> set[str]:
    """Check-runs the checked-out tree's workflows owe at this event.

    Head-pinned by construction: read only from ``root``. Workflows whose
    ``on:`` does not declare this event, or whose ``pull_request`` types do
    not include this action (``labeled``-only handoffs, ``workflow_run``
    graders), produce no check-run on this head and are not expected. A
    workflow that is triggered still owes every one of its jobs — GitHub
    creates a SKIPPED check-run for a job whose ``if:`` refuses it.
    """
    # Check-runs on a PR head / push head come only from these two events.
    # `workflow_run` graders run default-branch code on their own suites and
    # never create a run on the head being graded.
    if event not in ("pull_request", "push"):
        return set()
    expected: set[str] = set()
    wf_dir = root / WORKFLOW_DIR
    for path in sorted(wf_dir.glob("*.yml")) if wf_dir.is_dir() else ():
        try:
            text = path.read_text()
        except (OSError, UnicodeDecodeError) as exc:
            fail_here("check-runs-api-failed",
                      f"the checked-out tree's {path.relative_to(root)} is "
                      f"unreadable ({exc}): the expected check-run set cannot "
                      f"be derived from this head")
        events = declared_events(text)
        if event not in events:
            continue
        if event == "pull_request" and action:
            types = declared_types(text, event) or DEFAULT_PR_TYPES
            if action not in types:
                continue
        expected |= declared_jobs(text)
    return expected


def normalize(run: dict) -> dict:
    """One check-run, in the shape ``decide`` grades, lower-cased."""
    conclusion = run.get("conclusion")
    status = run.get("status")
    return {
        "name": run.get("name") or "",
        "head_sha": run.get("head_sha") or "",
        "status": (status or "").lower(),
        "conclusion": (conclusion or "").lower(),
    }


def decide(head: str, head_oid: str | None, runs: list[dict],
           expected: set[str]) -> tuple[bool, str, str]:
    """Return ``(ok, rule, detail)``. Pure — the plants grade this function."""
    if head_oid is not None and head_oid != head:
        return False, "stale-head-check", (
            f"the PR's headRefOid is {head_oid} but the checked-out sha is "
            f"{head}: the PR head moved under this checkout, so no check-run "
            f"read from it can be evidence for this head")

    stale = [r for r in runs if r["head_sha"] != head]
    if stale:
        names = ", ".join(
            f"{r['name']} (head_sha={r['head_sha']})" for r in stale)
        return False, "stale-head-check", (
            f"check-run(s) {names} at PR head {head} are pinned to a "
            f"parent/older sha: the rollup is green on a head that is not "
            f"the PR head, so this head has no verified evidence")

    present = {r["name"] for r in runs}
    missing = sorted(expected - present)
    if missing:
        return False, "expected-run-missing", (
            f"expected check-run(s) {', '.join(missing)} do not exist at "
            f"{head}: the checked-out tree's workflows declare them for this "
            f"event but the API has no run for them — a missing run is the "
            f"premise-run-missing lie in machine form, not a green head")

    # A SKIPPED conclusion is fine: the run exists, so its head is proven.
    # Only a non-existent run is a refusal (graded above). This is the
    # rescan / carry-forward-on-main shape on PR #676.
    skipped = sorted({r["name"] for r in runs
                      if r["conclusion"] == "skipped"
                      and r["status"] == "completed"})
    receipt = (f"head={head} check_runs={len(runs)} "
               f"expected={len(expected)}")
    if skipped:
        receipt += f" skipped_completed={','.join(skipped)}"
    return True, "", receipt


def head_sha(root: Path) -> str:
    p = subprocess.run(["git", "rev-parse", "HEAD"], cwd=root,
                       capture_output=True, text=True)
    if p.returncode != 0:
        fail_here("head-unreadable",
                  f"`git rev-parse HEAD` failed in {root} (rc "
                  f"{p.returncode}): {p.stderr.strip()}")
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
        fail_here("repo-unresolved",
                  f"no GITHUB_REPOSITORY and no origin remote in {root}: "
                  f"the check-runs API needs a repository")
    return m.group(1)


def _gh(*args: str) -> str:
    """Run ``gh api`` and return stdout, or refuse loudly."""
    p = subprocess.run(["gh", "api", *args], capture_output=True, text=True)
    if p.returncode != 0:
        fail_here("check-runs-api-failed",
                  f"`gh api {' '.join(args)}` failed (rc {p.returncode}): "
                  f"{p.stderr.strip() or p.stdout.strip()} — an unreadable "
                  f"check-runs API is a refusal, never an absent run")
    return p.stdout


def _json(stdout: str, what: str) -> dict:
    try:
        return json.loads(stdout)
    except json.JSONDecodeError as exc:
        fail_here("check-runs-api-failed",
                  f"{what} returned non-JSON: {exc}")
    raise AssertionError("unreachable")


def fetch_pr(repo: str, number: int) -> tuple[str | None, list[dict]]:
    """``(headRefOid, check-runs)`` for the PR's status-check rollup.

    GraphQL's ``checkSuite.commit.oid`` is the check-run's ``head_sha``: the
    REST ``commits/{ref}/check-runs`` endpoint filters by head_sha and so
    could never report a stale-head run. Reading the PR's own rollup is what
    makes a green-on-a-parent receipt visible by name.
    """
    owner, _, name = repo.partition("/")
    if not owner or not name or not re.fullmatch(r"[A-Za-z0-9_.-]+", owner) \
            or not re.fullmatch(r"[A-Za-z0-9_.-]+", name):
        fail_here("repo-unresolved", f"malformed repository slug {repo!r}")
    query = GRAPHQL % {"owner": owner, "name": name,
                       "number": number, "page": PAGE}
    doc = _json(_gh("graphql", "-f", f"query={query}"),
                "the PR status-check rollup query")
    try:
        pr = doc["data"]["repository"]["pullRequest"]
        nodes = pr["commits"]["nodes"]
        contexts = nodes[0]["commit"]["statusCheckRollup"]["contexts"]
    except (KeyError, IndexError, TypeError) as exc:
        fail_here("check-runs-api-failed",
                  f"the PR status-check rollup is malformed ({exc}): "
                  f"{json.dumps(doc)[:400]}")
    if contexts.get("pageInfo", {}).get("hasNextPage"):
        fail_here("check-runs-api-failed",
                  f"the PR rollup has more than {PAGE} contexts: refusing "
                  f"to grade a truncated check-run set")
    runs = []
    for node in contexts.get("nodes") or []:
        if node.get("__typename") != "CheckRun":
            continue  # StatusContext has no check suite / head_sha
        suite = node.get("checkSuite") or {}
        commit = suite.get("commit") or {}
        runs.append(normalize({
            "name": node.get("name"),
            "head_sha": commit.get("oid"),
            "status": node.get("status"),
            "conclusion": node.get("conclusion"),
        }))
    return pr.get("headRefOid"), runs


def fetch_push(repo: str, head: str) -> tuple[None, list[dict]]:
    """Check-runs for a push's checked-out sha, paginated."""
    runs: list[dict] = []
    page = 1
    while True:
        path = (f"repos/{repo}/commits/{head}/check-runs"
                f"?per_page={PAGE}&page={page}")
        doc = _json(_gh(path), f"`gh api {path}`")
        batch = doc.get("check_runs") or []
        runs.extend(normalize(r) for r in batch)
        if len(batch) < PAGE:
            return None, runs
        page += 1


def _self_test() -> None:
    plants = 0
    head = "a" * 40
    parent = "b" * 40

    def run(name: str, sha: str = head, status: str = "completed",
            conclusion: str | None = "success") -> dict:
        return normalize({"name": name, "head_sha": sha,
                          "status": status, "conclusion": conclusion})

    def check(label: str, runs: list[dict], expected: set[str],
              want_ok: bool, want_rule: str,
              head_oid: str | None = None) -> str:
        nonlocal plants
        plants += 1
        ok, rule, detail = decide(head, head_oid, runs, expected)
        if ok != want_ok or rule != want_rule:
            fail_here(f"plant-{label}",
                      f"decide() returned ok={ok} rule={rule!r}, want "
                      f"ok={want_ok} rule={want_rule!r}")
        if want_ok and want_rule:
            fail_here(f"plant-{label}", "a green verdict named a rule")
        if rule:
            # Print the named refusal the plant died on: the PR body quotes
            # these lines verbatim as evidence, and CI's self-test log keeps
            # the same receipt.
            print(f"  plant/{label}: {GATE} FAIL {rule}: {detail}")
        return detail

    # The shipped shape of PR #676 plus this card's own job: a green head,
    # two SKIPPED-but-completed patterns and five completed checks.
    expected = {"contract", "importer", "exact-head", "handoff", "rescan",
                "disarm-on-push", "carry-forward-on-main"}
    green = [
        run("contract"), run("importer"), run("exact-head"),
        run("handoff"),
        run("rescan", conclusion="skipped"),
        run("disarm-on-push"),
        run("carry-forward-on-main", conclusion="skipped"),
    ]
    detail = check("green", green, expected, True, "")
    if "skipped_completed=carry-forward-on-main,rescan" not in detail:
        fail_here("plant-green-receipt",
                  f"the receipt must name the tolerated SKIPPED runs; "
                  f"detail={detail!r}")

    # PLANT (a): a check-run green on a parent/older sha.
    check("stale-head-check",
          [r if r["name"] != "contract" else run("contract", parent)
           for r in green], expected, False, "stale-head-check")
    # A stale head on the API's own headRefOid is the same lie.
    check("headrefoid-moved", green, expected, False, "stale-head-check",
          head_oid=parent)

    # PLANT (b): an expected check-run is absent.
    check("expected-run-missing",
          [r for r in green if r["name"] != "importer"], expected,
          False, "expected-run-missing")
    # The premise-run-missing lie specifically: the premise handoff run is
    # absent, and the SKIPPED rescan is too.
    check("premise-run-missing",
          [r for r in green if r["name"] not in ("handoff", "rescan")],
          expected, False, "expected-run-missing")

    # Repo hygiene: a SKIPPED conclusion is fine, a non-existent run is not.
    # Dropping a SKIPPED run (and only a SKIPPED run) must still refuse.
    check("skipped-run-absent",
          [r for r in green if r["name"] != "rescan"], expected,
          False, "expected-run-missing")
    # A SKIPPED run that is still in progress has not concluded, but it
    # exists, so its head is proven and the set is complete.
    check("skipped-in-progress",
          [r if r["name"] != "rescan"
           else run("rescan", status="in_progress", conclusion=None)
           for r in green], expected, True, "")
    # An extra, un-expected check-run at the head is not a refusal: the
    # labelled handoff can add one at the same sha.
    check("extra-run", green + [run("trigger")], expected, True, "")
    # An in-progress required check-run is fine: this job grades heads and
    # existence, not conclusions; the required checks grade their own.
    check("in-progress",
          [r if r["name"] != "contract"
           else run("contract", status="in_progress", conclusion=None)
           for r in green], expected, True, "")
    # No runs at all is a missing set, never a green head.
    check("no-runs", [], expected, False, "expected-run-missing")
    # A stale head on a head with no expected runs is still a stale head:
    # the head assertion is not scoped away by an empty expected set.
    check("stale-with-no-expected", [run("contract", parent)], set(),
          False, "stale-head-check")

    # The tree-derived expected set: event/action-aware, head-pinned.
    ci = ("name: ci\non:\n  push:\n    branches: [main]\n"
          "  pull_request:\njobs:\n  contract:\n    runs-on: x\n"
          "  importer:\n    runs-on: x\n  exact-head:\n    runs-on: x\n")
    premise = ("name: premise-check\non:\n  push:\n    branches: [main]\n"
               "  pull_request:\n    types: [opened, reopened, synchronize, "
               "edited, ready_for_review, labeled]\njobs:\n  handoff:\n"
               "  rescan:\n")
    automerge = ("name: auto-merge\non:\n  push:\n    branches: [main]\n"
                 "  pull_request:\n    types: [synchronize]\njobs:\n"
                 "  disarm-on-push:\n  carry-forward-on-main:\n")
    trigger = ("name: auto-merge-trigger\non:\n  pull_request:\n"
               "    types: [labeled]\njobs:\n  trigger:\n")
    grader = ("name: premise-arm\non:\n  workflow_run:\n"
              "    workflows: [premise-check]\njobs:\n  premise:\n")
    inline = ("name: inline\non: [pull_request, push]\njobs:\n  solo:\n")

    with tempfile.TemporaryDirectory() as td:
        root = Path(td)
        wf = root / WORKFLOW_DIR
        wf.mkdir(parents=True)
        for name, text in (("ci.yml", ci), ("premise-gate.yml", premise),
                           ("auto-merge.yml", automerge),
                           ("auto-merge-trigger.yml", trigger),
                           ("premise-arm.yml", grader),
                           ("inline.yml", inline)):
            (wf / name).write_text(text)

        def tree_check(label: str, event: str, action: str | None,
                       want: set[str]) -> None:
            nonlocal plants
            plants += 1
            got = expected_jobs(root, event, action)
            if got != want:
                fail_here(f"plant-tree-{label}",
                          f"expected_jobs -> {sorted(got)}, want {sorted(want)}")

        tree_check("pr-synchronize", "pull_request", "synchronize",
                   {"contract", "importer", "exact-head", "handoff", "rescan",
                    "disarm-on-push", "carry-forward-on-main", "solo"})
        tree_check("pr-opened", "pull_request", "opened",
                   {"contract", "importer", "exact-head", "handoff", "rescan",
                    "solo"})
        # `labeled` is not in ci.yml's / inline.yml's default pull_request
        # types, so those workflows owe nothing at this action; the two
        # workflows that do declare `labeled` owe their three jobs. Extra
        # check-runs left at the same sha by earlier events are tolerated by
        # decide(), so a narrower expected set here is the honest one.
        tree_check("pr-labeled", "pull_request", "labeled",
                   {"handoff", "rescan", "trigger"})
        tree_check("push", "push", None,
                   {"contract", "importer", "exact-head", "handoff", "rescan",
                    "disarm-on-push", "carry-forward-on-main", "solo"})
        tree_check("workflow_run", "workflow_run", None, set())
        # The event/type readers on the real shapes.
        plants += 1
        if declared_events(grader) != {"workflow_run"}:
            fail_here("plant-events", "workflow_run events misread")
        plants += 1
        if declared_types(automerge, "pull_request") != {"synchronize"}:
            fail_here("plant-types", "auto-merge's synchronize-only types "
                      "misread")
        plants += 1
        if declared_types(ci, "pull_request") is not None:
            fail_here("plant-default-types",
                      "ci.yml declares no types; the default set must apply")

    # The shipped tree is the real fixture, not a whiteboard: it must declare
    # the required CI scope group and owe the seven check-runs at a
    # synchronize. A tree that drops the exact-head job fails here.
    for event, action in (("pull_request", "synchronize"), ("push", None)):
        plants += 1
        shipped = expected_jobs(REPO_ROOT, event, action)
        if not REQUIRED_JOBS <= shipped:
            fail_here("plant-shipped-scope",
                      f"the checked-out tree's {event} expected jobs "
                      f"{sorted(shipped)} omit the required CI scope group "
                      f"{sorted(REQUIRED_JOBS)}")
    plants += 1
    if expected_jobs(REPO_ROOT, "pull_request", "synchronize") != expected:
        fail_here("plant-shipped-tree",
                  f"the shipped tree owes "
                  f"{sorted(expected_jobs(REPO_ROOT, 'pull_request', 'synchronize'))}, "
                  f"want {sorted(expected)}")

    # Fail-loud: an unreadable API must exit non-zero, never read as "no runs".
    real_run = subprocess.run
    plants += 1

    def broken(cmd, **kwargs):
        return subprocess.CompletedProcess(cmd, 3, "", "gh: Not Found (HTTP 404)")

    subprocess.run = broken
    try:
        fetch_push("O/R", head)
    except SystemExit as e:
        if e.code != 1:
            fail_here("plant-api-fail-loud",
                      f"an unreadable API exited {e.code}, want 1")
    else:
        fail_here("plant-api-fail-loud",
                  "fetch_push returned on a failing API instead of refusing")
    finally:
        subprocess.run = real_run

    print(f"exact_head_gate OK: {plants} planted defects die by name "
          f"(a stale-head check-run, a moved headRefOid, a missing expected "
          f"run, the premise-run-missing shape, an absent SKIPPED run, no "
          f"runs, and a stale head with no expected runs) + the SKIPPED "
          f"rescan/carry-forward-on-main patterns, extra and in-progress "
          f"runs, event/action-aware tree derivation, the shipped tree's "
          f"required scope group, and a failed check-runs API all hold; "
          f"the receipt names the head and the tolerated SKIPPED runs")


def main(argv: list[str]) -> int:
    ap = argparse.ArgumentParser(
        description="every check-run's head_sha is the checked-out head")
    ap.add_argument("--head", help="expected head sha (default: tree's HEAD)")
    ap.add_argument("--pr", type=int, help="PR number (pull_request events)")
    ap.add_argument("--repo", help="OWNER/REPO (default: GITHUB_REPOSITORY/origin)")
    ap.add_argument("--root", default=str(REPO_ROOT),
                    help="the checked-out tree (default: this repository)")
    ap.add_argument("--event", default="pull_request",
                    help="github.event_name (default: pull_request)")
    ap.add_argument("--action", help="github.event.action")
    ap.add_argument("--self-test", action="store_true")
    args = ap.parse_args(argv)

    if args.self_test:
        _self_test()
        return 0

    root = Path(args.root)
    head = args.head or head_sha(root)
    repo = args.repo or repo_slug(root)
    expected = expected_jobs(root, args.event, args.action)
    if not REQUIRED_JOBS <= expected:
        fail_here("expected-scope-incomplete",
                  f"the checked-out tree's {args.event} workflows declare "
                  f"{sorted(expected)}, which omits the required CI scope "
                  f"group {sorted(REQUIRED_JOBS)}: this tree cannot grade "
                  f"its own head")

    if args.pr:
        head_oid, runs = fetch_pr(repo, args.pr)
    else:
        head_oid, runs = fetch_push(repo, head)
    ok, rule, detail = decide(head, head_oid, runs, expected)
    if not ok:
        fail_here(rule, detail)
    print(f"exact_head_gate: {detail}")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
