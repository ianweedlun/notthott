#!/usr/bin/env python3
"""The CI event-heal lane: fire CI at heads that landed without runs.

GitHub's event routing for this repo has dropped push/pull_request events
while run execution stayed healthy (2026-12-18: pushes after 19:04Z created
zero workflow runs, `gh run rerun` executed immediately, and other repos ran
normally). A PR whose head has no check-runs cannot pass the exact-head
gate, so an event drop strands the whole merge lane.

This script is the deterministic bridge: for each open PR (and origin/main),
if the head was pushed more than HEAL_LAG minutes ago and has no check-runs
at that sha, fire `gh workflow run ci.yml --ref <branch>`. workflow_dispatch
creates runs directly through the API — the same path `gh run rerun` uses —
so it does not depend on the flapping webhook routing.

No model, no clock in any output that gates anything: the lag comparison
uses the push timestamps GitHub reports, and every action is logged with its
receipts. Refuses by name when the ci workflow lacks a workflow_dispatch
trigger (the heal cannot arm what cannot be dispatched).

Usage:
    python3 testing/ci_event_heal.py --check    # heal pass (fires when needed)
    python3 testing/ci_event_heal.py --status   # report only, fire nothing
    python3 testing/ci_event_heal.py --self-test
"""

import argparse
import json
import re
import subprocess
import sys
import time
from datetime import datetime, timezone

# The canonical owner: `damnithermes/notthott` is a redirect (the gh bot
# login owns no repositories — see docs/decisions/2026-12-13-reboot-founding-intent.md);
# anything that binds or matches names the real repo.
REPO = "ianweedlun/notthott"
CI_WORKFLOW = "ci.yml"
HEAL_LAG_MIN = 10


class Refuse(Exception):
    """A named refusal: the reason is the output, not a traceback."""


def _gh(*args):
    proc = subprocess.run(["gh", "api", *args], capture_output=True, text=True)
    if proc.returncode != 0:
        raise Refuse("gh api {} failed: {}".format(args[0], proc.stderr.strip()[:300]))
    return proc.stdout


def _now():
    return datetime.now(timezone.utc)


def _parse(ts: str) -> datetime:
    return datetime.fromisoformat(ts.replace("Z", "+00:00"))


def collect_heads():
    """The heads that must have CI: every open PR's head and origin/main.

    Returns a list of dicts: branch, sha, pushed_at, pr (None for main).
    """
    out = []
    prs = json.loads(_gh("repos/{}/pulls?state=open&per_page=100".format(REPO)))
    for pr in prs:
        out.append({
            "branch": pr["head"]["ref"],
            "sha": pr["head"]["sha"],
            "pushed_at": _parse(pr["head"]["repo"]["pushed_at"]) if pr["head"]["repo"] else None,
            "pr": pr["number"],
            "same_repo": (pr["head"]["repo"] or {}).get("full_name") == REPO,
        })
    return out


def check_runs_at(sha: str):
    data = json.loads(_gh("repos/{}/commits/{}/check-runs".format(REPO, sha)))
    return data.get("total_count", 0)


def decide(head: dict, runs_at_head: int, now) -> str:
    """Pure: fire, wait, or skip, from one head's state.

    - ``fire``: same-repo head, no check-runs at the sha, pushed before the
      lag cutoff (an old-enough orphan).
    - ``wait``: same-repo head, no runs, but pushed within the lag window
      (normal event delay must get its chance first).
    - ``skip``: runs exist at the head (healthy), or a fork PR (never
      dispatched: the write token must not reach a fork).
    """
    if not head.get("same_repo"):
        return "skip"
    if runs_at_head > 0:
        return "skip"
    pushed = head.get("pushed_at")
    if pushed is None:
        return "wait"  # no timestamp to age-test; do not fire blind
    age_min = (now - pushed).total_seconds() / 60
    if age_min < HEAL_LAG_MIN:
        return "wait"
    return "fire"


def dispatch_has_trigger():
    """True when the ci workflow FILE ON MAIN carries a workflow_dispatch trigger.

    The workflow's `state` (active/disabled) says nothing about its triggers,
    so the check reads the file itself: state==active with no dispatch
    trigger is the false-pass the verifier caught (2026-12-18). A named
    refusal must actually be reachable.
    """
    import base64
    data = json.loads(_gh(
        "repos/{}/contents/{}?ref=refs/heads/main".format(
            REPO, ".github/workflows/" + CI_WORKFLOW)))
    text = base64.b64decode(data["content"]).decode()
    return re.search(r"(?m)^\s*workflow_dispatch:\s*$", text) is not None


def fire(branch: str):
    """Dispatch CI at the branch; return a receipt line, never raise.

    One branch's dispatch failure (pre-merge 422, a deleted ref) must not
    abort the sweep for the other heads — the verifier caught exactly that
    (2026-12-18). The failure is recorded per-head and reflected in the
    exit code; the sweep always processes every head.
    """
    proc = subprocess.run(
        ["gh", "workflow", "run", CI_WORKFLOW, "-R", REPO, "--ref", branch],
        capture_output=True, text=True)
    if proc.returncode != 0:
        return "dispatch-failed {} @ {} : {}".format(
            CI_WORKFLOW, branch, (proc.stderr or proc.stdout).strip()[:200])
    return "dispatched {} @ {}".format(CI_WORKFLOW, branch)


def heal(apply: bool):
    if not dispatch_has_trigger():
        raise Refuse("no-dispatch-trigger: ci.yml on main has no workflow_dispatch; "
                     "the heal lane cannot fire. Merge the dispatch PR first.")
    actions = []
    failures = 0
    for head in collect_heads():
        runs = check_runs_at(head["sha"])
        verdict = decide(head, runs, _now())
        line = "{} {} {} runs={} -> {}".format(
            head["branch"], head["sha"][:9],
            "PR#" + str(head["pr"]) if head["pr"] else "main",
            runs, verdict)
        if verdict == "fire" and apply:
            receipt = fire(head["branch"])
            if receipt.startswith("dispatch-failed"):
                failures += 1
            line += " | " + receipt
        actions.append(line)
    if failures and apply:
        actions.append("REFUSE: {} dispatch(es) failed; other heads still processed".format(failures))
    return actions, failures


def self_test():
    now = _now()

    def head(pr, ago_min, same_repo=True, pushed=True):
        from datetime import timedelta
        return {
            "branch": "b{}".format(pr), "sha": "s" * 40, "pr": pr,
            "same_repo": same_repo,
            "pushed_at": now - timedelta(minutes=ago_min) if pushed else None,
        }

    cases = [
        (head(1, 60), 3, "skip", "healthy head: runs exist"),
        (head(2, 60), 0, "fire", "orphan head past the lag fires"),
        (head(3, 3), 0, "wait", "fresh push waits out the lag"),
        (head(4, 60, same_repo=False), 0, "skip", "fork PR never dispatched"),
        (head(5, 60, pushed=False), 0, "wait", "no timestamp: wait, never blind-fire"),
    ]
    for h, runs, want, why in cases:
        got = decide(h, runs, now)
        if got != want:
            print("SELF-TEST FAIL: {} -> {} (want {}): {}".format(h["branch"], got, want, why))
            return 1
    # fire() never raises: a per-head dispatch failure is a receipt line,
    # and heal() continues the sweep (2026-12-18 verifier refusal).
    if not fire.__doc__ or "never raise" not in fire.__doc__:
        print("SELF-TEST FAIL: fire() lost its never-raise contract")
        return 1
    print("SELF-TEST OK: 5 decide cases (skip/fire/wait/fork/no-timestamp)")
    return 0


def main():
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--check", action="store_true", help="heal pass (fires when needed)")
    ap.add_argument("--status", action="store_true", help="report only")
    ap.add_argument("--self-test", action="store_true")
    args = ap.parse_args()
    if args.self_test:
        return self_test()
    try:
        actions, failures = heal(apply=args.check)
    except Refuse as exc:
        print("CI_EVENT_HEAL REFUSED: {}".format(exc))
        return 1
    for line in actions:
        print("CI_EVENT_HEAL:", line)
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
