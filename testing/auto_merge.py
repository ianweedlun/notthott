#!/usr/bin/env python3
"""Label-driven auto-merge: decision logic + CLI driver.

The decision functions are pure (no I/O) so the unit test can assert them.
The CLI subcommands (`arm`, `sync`, `carry-forward`) gather the PR state from
`gh`/`git`, run the decisions, and apply the result. Agents never arm
auto-merge by hand: they set labels, and `.github/workflows/auto-merge.yml`
runs this outside the approval gate.

Policy: docs/decisions/2026-12-16-pr-labelling-policy.md (R8).
"""

from __future__ import annotations

import json
import os
import subprocess
import sys
import time


# --- pure decision functions (unit-tested) -------------------------------

def arm_decision(*, labels, state, is_draft, event_head, current_head,
                 is_cross_repository):
    """Decide whether verify/pass may arm auto-merge. Returns (armed, reason).

    `is_cross_repository` must come from the PR's live state; a fork PR never
    arms, whatever labels it carries.
    """
    if state != "OPEN":
        return False, f"PR is {state}, not OPEN"
    if is_cross_repository:
        return False, "PR is from a fork (cross-repository)"
    if is_draft:
        return False, "PR is a draft"
    if "verify/pass" not in labels:
        return False, "verify/pass is not on the PR"
    if not any(label.startswith("wave/") for label in labels):
        return False, "no wave label on the PR"
    if "premise/stale" in labels:
        return False, "PR is stale (premise/stale)"
    if "premise/review" in labels:
        return False, "PR needs premise review (premise/review)"
    if "hold/owner-decision" in labels:
        return False, "PR is held (hold/owner-decision)"
    if "cull/superseded" in labels:
        return False, "PR is superseded (cull/superseded)"
    if event_head != current_head:
        return False, "verify/pass is stale: head moved"
    return True, ""


def is_update_branch_merge(parent_count):
    """A pushed head with two parents is the update-branch merge (never rebase):
    the synchronize handler must not disarm it. An agent push is single-parent."""
    return parent_count == 2


def blobs_unchanged(files, blobs_verified, blobs_new):
    """Every file the PR owns must keep the same blob across the carry-forward.
    A file absent from one side (deleted) and present on the other is changed."""
    for path in files:
        if blobs_verified.get(path) != blobs_new.get(path):
            return False
    return True


def carry_decision(*, update_branch_ok, files, blobs_verified, blobs_new):
    """Decide carry-forward vs reset. Returns one of
    'forward', 'conflict', 'drift' (blobs changed without an update-branch error)."""
    if not update_branch_ok:
        return "conflict"
    if not blobs_unchanged(files, blobs_verified, blobs_new):
        return "drift"
    return "forward"


def carry_skips(pr):
    """A fork PR is never carried: it can never be armed and must never be
    merged with the main job's token."""
    return bool(pr.get("isCrossRepository"))


# --- gh / git plumbing ---------------------------------------------------

def _run(argv):
    return subprocess.run(argv, capture_output=True, text=True)


def gh(*args):
    p = _run(["gh", *args])
    if p.returncode != 0:
        raise SystemExit(f"gh {' '.join(args)} failed: {p.stderr.strip()}")
    return p.stdout


def repo():
    return os.environ["GH_REPO"]


def pr_json(number, *fields):
    return json.loads(gh("pr", "view", str(number), "--json", ",".join(fields)))


# --- subcommands ---------------------------------------------------------

def cmd_arm():
    number = os.environ["PR_NUMBER"]
    event_head = os.environ["EVENT_HEAD"]
    pr = pr_json(number, "state", "isDraft", "headRefOid", "labels",
                 "isCrossRepository")
    labels = {label["name"] for label in pr["labels"]}
    armed, reason = arm_decision(
        labels=labels,
        state=pr["state"],
        is_draft=pr["isDraft"],
        event_head=event_head,
        current_head=pr["headRefOid"],
        is_cross_repository=pr["isCrossRepository"],
    )
    if not armed:
        print(f"REFUSE: {reason}")
        sys.exit(1)
    head = pr["headRefOid"]
    print(f"ARM: PR #{number} verify/pass on head {head[:12]}")
    print(gh("pr", "merge", str(number), "--auto", "--squash",
             "--match-head-commit", head))


def cmd_sync():
    number = os.environ["PR_NUMBER"]
    head = os.environ["HEAD_SHA"]
    commit = json.loads(gh("api", f"repos/{repo()}/commits/{head}"))
    parent_count = len(commit.get("parents", []))
    if is_update_branch_merge(parent_count):
        print(f"SKIP: head {head[:12]} is the update-branch merge; not disarming")
        return
    pr = pr_json(number, "labels")
    labels = {label["name"] for label in pr["labels"]}
    if "verify/pass" in labels:
        print(f"RESET: push to #{number} — verify/pass -> verify/pending")
        gh("pr", "edit", str(number), "--remove-label", "verify/pass",
           "--add-label", "verify/pending")
    else:
        gh("pr", "edit", str(number), "--add-label", "verify/pending")
    auto = pr_json(number, "autoMergeRequest")
    if auto.get("autoMergeRequest"):
        print(f"DISARM: push to #{number} — disabling auto-merge")
        gh("pr", "merge", str(number), "--disable-auto")
    else:
        print(f"DISARM: push to #{number} — no auto-merge arm to disable")


def _update_branch(number):
    p = _run(["gh", "api", "-X", "PUT",
              f"repos/{repo()}/pulls/{number}/update-branch"])
    return p.returncode == 0, p


def _git(*args):
    p = _run(["git", *args])
    if p.returncode != 0:
        raise SystemExit(f"git {' '.join(args)} failed: {p.stderr.strip()}")
    return p.stdout


def _blob(ref, path):
    p = _run(["git", "rev-parse", f"{ref}:{path}"])
    return p.stdout.strip() if p.returncode == 0 else None


def _compare_blobs(verified_head, new_head):
    merge_base = _git("merge-base", "HEAD", new_head).strip()
    files = _git("diff", "--name-only", merge_base, verified_head).splitlines()
    verified = {f: _blob(verified_head, f) for f in files}
    new = {f: _blob(new_head, f) for f in files}
    return files, verified, new


def cmd_carry_forward():
    prs = json.loads(gh("pr", "list", "--state", "open", "--label", "verify/pass",
                        "--json", "number,headRefOid,isCrossRepository"))
    for pr in prs:
        number = str(pr["number"])
        if carry_skips(pr):
            print(f"SKIP: PR #{number} is from a fork (cross-repository) — never carried")
            continue
        verified_head = pr["headRefOid"]
        print(f"CARRY-FORWARD: PR #{number} (verified head {verified_head[:12]})")
        ok, resp = _update_branch(number)
        if not ok:
            print(f"  update-branch failed: {resp.stderr.strip() or resp.stdout.strip()}")
            _reset_to_pending(number)
            continue
        # update-branch is asynchronous; wait for the head to move (or give up).
        new_head = _wait_for_new_head(number, verified_head)
        if new_head is None or new_head == verified_head:
            print(f"  head unchanged; arming PR #{number} at {verified_head[:12]}")
            gh("pr", "merge", number, "--auto", "--squash",
               "--match-head-commit", verified_head)
            continue
        _git("fetch", "-q", "origin", f"refs/pull/{number}/head")
        files, verified, new = _compare_blobs(verified_head, new_head)
        decision = carry_decision(
            update_branch_ok=True,
            files=files,
            blobs_verified=verified,
            blobs_new=new,
        )
        if decision == "forward":
            print(f"  FORWARD: {len(files)} owned file(s) unchanged at {new_head[:12]}")
            gh("pr", "edit", number, "--add-label", "carry/forward")
            gh("pr", "merge", number, "--auto", "--squash",
               "--match-head-commit", new_head)
        else:
            print(f"  {decision.upper()}: owned file(s) changed; verify no longer holds")
            _reset_to_pending(number)


def _reset_to_pending(number):
    pr = pr_json(number, "labels")
    labels = {label["name"] for label in pr["labels"]}
    if "verify/pass" in labels:
        gh("pr", "edit", number, "--remove-label", "verify/pass",
           "--add-label", "verify/pending")
    else:
        gh("pr", "edit", number, "--add-label", "verify/pending")
    auto = pr_json(number, "autoMergeRequest")
    if auto.get("autoMergeRequest"):
        gh("pr", "merge", number, "--disable-auto")


def _wait_for_new_head(number, old_head, timeout=180, step=5):
    deadline = time.time() + timeout
    while time.time() < deadline:
        new_head = pr_json(number, "headRefOid")["headRefOid"]
        if new_head != old_head:
            return new_head
        time.sleep(step)
    return None


# --- self-test -----------------------------------------------------------

def _self_test():
    failures = []

    def check(name, condition):
        if not condition:
            failures.append(name)

    good = {"verify/pass", "wave/B", "scope/code"}
    cross_repo = False

    armed, reason = arm_decision(labels=good, state="OPEN", is_draft=False,
                                 event_head="abc", current_head="abc",
                                 is_cross_repository=cross_repo)
    check("arm happy path", armed and reason == "")

    _, r = arm_decision(labels=good, state="MERGED", is_draft=False,
                        event_head="abc", current_head="abc",
                        is_cross_repository=cross_repo)
    check("arm refuses non-open", r.startswith("PR is MERGED"))

    _, r = arm_decision(labels=good, state="OPEN", is_draft=True,
                        event_head="abc", current_head="abc",
                        is_cross_repository=cross_repo)
    check("arm refuses draft", r == "PR is a draft")

    _, r = arm_decision(labels={"wave/B", "scope/code"}, state="OPEN",
                        is_draft=False, event_head="abc", current_head="abc",
                        is_cross_repository=cross_repo)
    check("arm refuses missing verify/pass", r == "verify/pass is not on the PR")

    _, r = arm_decision(labels={"verify/pass", "scope/code"}, state="OPEN",
                        is_draft=False, event_head="abc", current_head="abc",
                        is_cross_repository=cross_repo)
    check("arm refuses missing wave", r == "no wave label on the PR")

    _, r = arm_decision(labels=good | {"hold/owner-decision"}, state="OPEN",
                        is_draft=False, event_head="abc", current_head="abc",
                        is_cross_repository=cross_repo)
    check("arm refuses hold", r == "PR is held (hold/owner-decision)")

    _, r = arm_decision(labels=good | {"cull/superseded"}, state="OPEN",
                        is_draft=False, event_head="abc", current_head="abc",
                        is_cross_repository=cross_repo)
    check("arm refuses cull", r == "PR is superseded (cull/superseded)")

    # premise/stale and premise/review both block auto-merge per the label
    # descriptions; arm_decision must honor them even with verify/pass set.
    _, r = arm_decision(labels=good | {"premise/stale"}, state="OPEN",
                        is_draft=False, event_head="abc", current_head="abc",
                        is_cross_repository=cross_repo)
    check("arm refuses premise/stale", r == "PR is stale (premise/stale)")
    _, r = arm_decision(labels=good | {"premise/review"}, state="OPEN",
                        is_draft=False, event_head="abc", current_head="abc",
                        is_cross_repository=cross_repo)
    check("arm refuses premise/review",
          r == "PR needs premise review (premise/review)")

    _, r = arm_decision(labels=good, state="OPEN", is_draft=False,
                        event_head="abc", current_head="def",
                        is_cross_repository=cross_repo)
    check("arm refuses moved head", r == "verify/pass is stale: head moved")

    _, r = arm_decision(labels=good, state="OPEN", is_draft=False,
                        event_head="abc", current_head="abc",
                        is_cross_repository=True)
    check("arm refuses fork PR", r == "PR is from a fork (cross-repository)")

    check("carry skips a fork PR",
          carry_skips({"number": 1, "isCrossRepository": True}))
    check("carry does not skip a same-repo PR",
          not carry_skips({"number": 2, "isCrossRepository": False}))

    check("single-parent push is not update-branch",
          is_update_branch_merge(1) is False)
    check("two-parent merge is update-branch",
          is_update_branch_merge(2) is True)

    files = ["a.txt", "b.txt"]
    check("blobs unchanged when all match",
          blobs_unchanged(files, {"a.txt": "1", "b.txt": "2"},
                          {"a.txt": "1", "b.txt": "2"}))
    check("blobs changed on one file",
          not blobs_unchanged(files, {"a.txt": "1", "b.txt": "2"},
                              {"a.txt": "1", "b.txt": "3"}))
    check("deleted-vs-present is a change",
          not blobs_unchanged(files, {"a.txt": "1", "b.txt": "2"},
                              {"a.txt": "1", "b.txt": None}))
    check("deleted-on-both is unchanged",
          blobs_unchanged(files, {"a.txt": "1", "b.txt": None},
                          {"a.txt": "1", "b.txt": None}))

    check("carry forward on clean update",
          carry_decision(update_branch_ok=True, files=files,
                         blobs_verified={"a.txt": "1", "b.txt": "2"},
                         blobs_new={"a.txt": "1", "b.txt": "2"}) == "forward")
    check("carry conflict on update-branch failure",
          carry_decision(update_branch_ok=False, files=files,
                         blobs_verified={"a.txt": "1"}, blobs_new={"a.txt": "1"})
          == "conflict")
    check("carry drift on blob change",
          carry_decision(update_branch_ok=True, files=files,
                         blobs_verified={"a.txt": "1", "b.txt": "2"},
                         blobs_new={"a.txt": "1", "b.txt": "3"}) == "drift")

    if failures:
        print(f"SELF-TEST FAIL: {len(failures)} case(s):")
        for name in failures:
            print(f"  - {name}")
        sys.exit(1)
    print("SELF-TEST PASS")


def main(argv):
    if not argv:
        print(__doc__)
        sys.exit(2)
    command = argv[0]
    if command == "--self-test":
        _self_test()
    elif command == "arm":
        cmd_arm()
    elif command == "sync":
        cmd_sync()
    elif command == "carry-forward":
        cmd_carry_forward()
    else:
        print(f"unknown command: {command}")
        sys.exit(2)


if __name__ == "__main__":
    main(sys.argv[1:])
