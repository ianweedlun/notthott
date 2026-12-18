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
import calendar
import os
import shutil
import subprocess
import sys
import tempfile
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


def is_update_branch_merge(parents, verified_head, mainline_is_ancestor_of_base):
    """True only for the genuine update-branch merge.

    `parents` are the commit's parent SHAs, oldest first (not including the
    commit itself). The genuine update-branch merge is two-parent: first
    parent the previously verified head, second mainline (an ancestor of base).
    Any other two-parent head is a crafted push — merging a branch with
    unverified content into the PR head — and must reset verify/pass and
    disarm rather than be skipped.
    """
    return (len(parents) == 2
            and parents[0] == verified_head
            and mainline_is_ancestor_of_base)


def blobs_unchanged(files, blobs_verified, blobs_new):
    """Every file the PR owns must keep the same blob across the carry-forward.
    A file absent from one side (deleted) and present on the other is changed."""
    for path in files:
        if blobs_verified.get(path) != blobs_new.get(path):
            return False
    return True


def carry_decision(*, update_branch_ok, files, blobs_verified, blobs_new,
                  shape_ok=True):
    """Decide carry-forward vs reset. Returns one of
    'forward', 'conflict', 'drift' (blobs changed or the head is not the
    update-branch merge without an update-branch error).

    A carry is only safe when new_head is the update-branch merge of
    verified_head with mainline: any other head means a commit landed after
    the verify, so the pass no longer covers the tree.
    """
    if not update_branch_ok:
        return "conflict"
    if not shape_ok:
        return "drift"
    if not blobs_unchanged(files, blobs_verified, blobs_new):
        return "drift"
    return "forward"


def carry_skips(pr):
    """A fork PR is never carried: it can never be armed and must never be
    merged with the main job's token."""
    return bool(pr.get("isCrossRepository"))


def carry_allows(pr, verified_head):
    """True when a verify/pass PR may be carried by a main push.

    The same guards as `arm_decision`: OPEN, not draft, not a fork,
    verify/pass on the head being carried, a `wave/*` label, no hold, no cull.
    The PR's live head must equal `verified_head`; otherwise the pass may be
    stale and the PR must not be carried. A PR that fails any of these must
    never be auto-merged by the carry path, even when it already carries
    verify/pass.
    """
    labels = {label["name"] for label in pr.get("labels", [])}
    return arm_decision(
        labels=labels,
        state=pr.get("state", "OPEN"),
        is_draft=pr.get("isDraft", False),
        event_head=pr.get("headRefOid", verified_head),
        current_head=verified_head,
        is_cross_repository=bool(pr.get("isCrossRepository")),
    )


HEAL_SETTLE_S_DEFAULT = 2700


def heal_skips(pr):
    """Reason to leave an open PR out of the heal-behind sweep, or None.

    The heal never touches a PR that carries verify/pass (the carry pass owns
    those), a fork, a draft, a held or superseded PR, or a release branch —
    release-branch mutations stay an owner decision, and the labels mark PRs
    a person or the owner must act on. Everything else open is a candidate:
    update-branch is safe on an already-current PR (it no-ops) and refuses
    with a conflict error on a conflicted one, both of which the sweep logs
    without touching any label.
    """
    labels = {label["name"] for label in pr.get("labels", [])}
    if "verify/pass" in labels:
        return "verify/pass is on the PR (carry pass owns it)"
    if pr.get("state", "OPEN") != "OPEN":
        return f"PR is {pr.get('state')}, not OPEN"
    if bool(pr.get("isCrossRepository")):
        return "PR is from a fork (cross-repository)"
    if bool(pr.get("isDraft")):
        return "PR is a draft"
    if "hold/owner-decision" in labels:
        return "PR is held (hold/owner-decision)"
    if "cull/superseded" in labels:
        return "PR is superseded (cull/superseded)"
    if str(pr.get("headRefName", "")).startswith("release/"):
        return "PR is from a release branch (owner word required)"
    return None


def head_is_settled(commit_date_epoch, now_epoch, settle_s):
    """True when the head commit is at least `settle_s` old.

    An implementer worker can be mid-merge on a branch right now: it fetched,
    resolved, and is about to push. Update-branch racing that push manufactures
    a second merge the worker's clone does not have. The head commit's own
    committer date is the item's own timestamp: a branch whose tip is older
    than the settle window has no live worker on it (worker runs are minutes,
    the dispatcher serializes by card), while a hot branch waits for the next
    main advance.
    """
    return (now_epoch - commit_date_epoch) >= settle_s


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


def _parent_shas(commit):
    """Normalize the parents field from GitHub's REST commit object.

    /commits/{sha} returns parents as objects ({sha, url, html_url}), not
    bare strings, so passing them straight to git crashes with a TypeError.
    """
    return [p["sha"] if isinstance(p, dict) else p
            for p in commit.get("parents", [])]


def _git_ok(*args, cwd=None):
    return subprocess.run(["git", *args], capture_output=True, text=True,
                          cwd=cwd).returncode == 0


def cmd_sync():
    number = os.environ["PR_NUMBER"]
    head = os.environ["HEAD_SHA"]
    commit = json.loads(gh("api", f"repos/{repo()}/commits/{head}"))
    parents = _parent_shas(commit)
    # A genuine update-branch merge has two parents: the previously verified
    # head and mainline. Check the second parent is on origin/main before
    # skipping disarm; any other two-parent head is a crafted push (a branch
    # with unverified content merged into the PR head) and must reset.
    genuine = False
    verified_head = None
    if len(parents) == 2:
        verified_head = parents[0]
        mainline_on_base = False
        if _git_ok("fetch", "-q", "origin", "main"):
            mainline_on_base = _git_ok("merge-base", "--is-ancestor",
                                      parents[1], "origin/main")
        genuine = is_update_branch_merge(parents, verified_head,
                                        mainline_on_base)
    if genuine:
        print(f"SKIP: head {head[:12]} is the update-branch merge of "
              f"{verified_head[:12]} with mainline; not disarming")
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


def _git(*args, cwd=None):
    p = subprocess.run(["git", *args], capture_output=True, text=True, cwd=cwd)
    if p.returncode != 0:
        raise SystemExit(f"git {' '.join(args)} failed: {p.stderr.strip()}")
    return p.stdout


def _blob(ref, path, cwd=None):
    p = subprocess.run(["git", "rev-parse", f"{ref}:{path}"],
                       capture_output=True, text=True, cwd=cwd)
    return p.stdout.strip() if p.returncode == 0 else None


def owned_files(base, verified_head, cwd=None):
    """The files the PR itself owns: its commits since the merge base with base.

    The merge base is taken with the *verified* head and mainline, never with
    the new head. After an update-branch merge the merge base is main's tip, so
    diffing against the new head would list mainline-only files as PR-owned and
    report drift for unchanged PR content.
    """
    merge_base = _git("merge-base", base, verified_head, cwd=cwd).strip()
    return _git("diff", "--name-only", merge_base, verified_head,
                cwd=cwd).splitlines()


def _compare_blobs(verified_head, new_head, base="HEAD", cwd=None):
    files = owned_files(base, verified_head, cwd=cwd)
    verified = {f: _blob(verified_head, f, cwd=cwd) for f in files}
    new = {f: _blob(new_head, f, cwd=cwd) for f in files}
    return files, verified, new


def update_branch_shape_ok(verified_head, new_head, base="HEAD", cwd=None):
    """True when new_head is the update-branch merge of verified_head.

    GitHub's update-branch creates a two-parent merge: the PR head as first
    parent and mainline as second. Any other head — a post-verify push, a
    rebase, a force-move — means the tree is not the verified content, so the
    pass must not carry it. Checking the second parent is mainline (an
    ancestor of base) keeps a crafted merge from passing as an update-branch.
    """
    line = _git("rev-list", "--parents", "-n", "1", new_head, cwd=cwd).split()
    if len(line) != 3:
        return False
    parents = line[1:]
    if parents[0] != verified_head:
        return False
    check = subprocess.run(
        ["git", "merge-base", "--is-ancestor", parents[1], base],
        capture_output=True, text=True, cwd=cwd)
    return check.returncode == 0


def cmd_carry_forward():
    prs = json.loads(gh("pr", "list", "--state", "open", "--label", "verify/pass",
                        "--json", "number,headRefOid,isCrossRepository"))
    # The update-branch merge can be based on a mainline newer than the
    # checkout (we wait for the head to move), so compare against the fetched
    # tip rather than the checked-out HEAD.
    _git("fetch", "-q", "origin", "main")
    base = "origin/main"
    for pr in prs:
        number = str(pr["number"])
        if carry_skips(pr):
            print(f"SKIP: PR #{number} is from a fork (cross-repository) — never carried")
            continue
        verified_head = pr["headRefOid"]
        # Re-read the live PR: the list is a snapshot, and a push between the
        # two means verify/pass may no longer describe the current head.
        live = pr_json(number, "state", "isDraft", "headRefOid", "labels")
        if live["headRefOid"] != verified_head:
            print(f"REFUSE: PR #{number} head moved from {verified_head[:12]} "
                  f"to {live['headRefOid'][:12]} before the guard — verify/pass may be stale")
            _reset_to_pending(number)
            continue
        # A PR that already carries verify/pass is not automatically
        # carryable: run the same guards as arm_decision before either the
        # head-moved or head-unchanged branch. A held/superseded/no-wave PR
        # must never be auto-merged by the carry path.
        armed, reason = carry_allows(live, verified_head)
        if not armed:
            print(f"REFUSE: PR #{number} not carried — {reason}")
            _reset_to_pending(number)
            continue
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
        shape_ok = update_branch_shape_ok(verified_head, new_head, base=base)
        files, verified, new = _compare_blobs(verified_head, new_head, base=base)
        decision = carry_decision(
            update_branch_ok=True,
            files=files,
            blobs_verified=verified,
            blobs_new=new,
            shape_ok=shape_ok,
        )
        if decision == "forward":
            print(f"  FORWARD: {len(files)} owned file(s) unchanged at {new_head[:12]}")
            gh("pr", "edit", number, "--add-label", "carry/forward")
            gh("pr", "merge", number, "--auto", "--squash",
               "--match-head-commit", new_head)
        elif decision == "drift" and not shape_ok:
            print(f"  HEAD MOVED: {new_head[:12]} is not the update-branch merge of "
                  f"the verified head {verified_head[:12]} — verify no longer holds")
            _reset_to_pending(number)
        else:
            print(f"  DRIFT: owned file(s) changed; verify no longer holds")
            _reset_to_pending(number)


def cmd_heal_behind():
    """Sweep open, label-less PRs that fell behind main back into the lane.

    A reset PR (no verify/pass) is invisible to `carry-forward`, so after a
    main advance it strands BEHIND forever until a person clicks update
    branch — the manual step this sweep removes. The sweep runs update-branch
    and nothing else: no arming, no labels. The resulting push runs the
    ordinary disarm/sync path, CI re-runs on the new head, and the verify
    lane decides from there — exactly the safety bar the manual click had.
    """
    settle_s = int(os.environ.get("HEAL_SETTLE_S", HEAL_SETTLE_S_DEFAULT))
    now = time.time()
    prs = json.loads(gh("pr", "list", "--state", "open", "--json",
                        "number,headRefOid,headRefName,isDraft,isCrossRepository,state,labels"))
    for pr in prs:
        number = str(pr["number"])
        reason = heal_skips(pr)
        if reason:
            print(f"SKIP: PR #{number} — {reason}")
            continue
        commit = json.loads(gh("api", f"repos/{repo()}/commits/{pr['headRefOid']}"))
        commit_date = commit.get("committer", {}).get("date") \
            or commit.get("author", {}).get("date")
        if not commit_date:
            print(f"SKIP: PR #{number} — head commit has no date; refusing to race")
            continue
        date_epoch = _rfc3339_epoch(commit_date)
        if date_epoch is None or not head_is_settled(date_epoch, now, settle_s):
            print(f"SKIP: PR #{number} — head is younger than the settle window "
                  f"({settle_s}s); a worker may be mid-merge")
            continue
        ok, resp = _update_branch(number)
        if ok:
            print(f"HEALED: PR #{number} update-branch dispatched "
                  f"(head {pr['headRefOid'][:12]})")
        else:
            print(f"  update-branch refused for PR #{number}: "
                  f"{resp.stderr.strip() or resp.stdout.strip()} (left for a person)")


def _rfc3339_epoch(date_str):
    """Parse GitHub's RFC 3339 commit date to epoch seconds; None on garbage."""
    try:
        from datetime import datetime, timezone
        return datetime.fromisoformat(
            date_str.replace("Z", "+00:00")).timestamp()
    except (ValueError, AttributeError):
        return None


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

def _carry_fixture():
    """Real-git fixture for carry-forward regressions.

    The PR owns a.txt; mainline later changes README.md; new_head is the
    update-branch merge of the verified PR head with mainline. Returns
    (dir, verified_head, new_head, main_tip, git_helper).
    """
    d = tempfile.mkdtemp(prefix="auto-merge-self-test-")

    def g(*args):
        p = subprocess.run(["git", *args], cwd=d, capture_output=True, text=True)
        if p.returncode != 0:
            raise RuntimeError(f"git {' '.join(args)}: {p.stderr.strip()}")
        return p.stdout.strip()

    g("init", "-q")
    g("branch", "-M", "main")
    g("config", "user.name", "Self-Test")
    g("config", "user.email", "self-test@example.invalid")
    g("config", "commit.gpgsign", "false")

    def commit(msg, a=None, readme=None):
        if a is not None:
            with open(os.path.join(d, "a.txt"), "w") as f:
                f.write(a)
        if readme is not None:
            with open(os.path.join(d, "README.md"), "w") as f:
                f.write(readme)
        g("add", "-A")
        g("commit", "-q", "-m", msg)

    commit("base", "a-base\n", "readme-base\n")
    g("checkout", "-q", "-b", "feature")
    commit("pr change", "a-pr\n", None)
    verified = g("rev-parse", "HEAD")
    g("checkout", "-q", "main")
    commit("main change", None, "readme-main\n")
    main_tip = g("rev-parse", "HEAD")
    g("checkout", "-q", "feature")
    g("merge", "-q", "--no-edit", "main")
    new_head = g("rev-parse", "HEAD")
    return d, verified, new_head, main_tip, g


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

    def pr_with(labels, head="abc", cross=False):
        return {"state": "OPEN", "isDraft": False, "headRefOid": head,
                "isCrossRepository": cross,
                "labels": [{"name": label} for label in labels]}

    check("carry allows a clean verify/pass PR",
          carry_allows(pr_with(good), "abc")[0])
    check("carry refuses a held PR",
          not carry_allows(pr_with(good | {"hold/owner-decision"}), "abc")[0])
    check("carry refuses a superseded PR",
          not carry_allows(pr_with(good | {"cull/superseded"}), "abc")[0])
    check("carry refuses a no-wave PR",
          not carry_allows(pr_with({"verify/pass", "scope/code"}), "abc")[0])
    check("carry refuses a stale head",
          not carry_allows(pr_with(good), "def")[0])
    check("carry refuses a fork PR",
          not carry_allows(pr_with(good, cross=True), "abc")[0])
    check("carry refuses a draft PR",
          not carry_allows({**pr_with(good), "isDraft": True}, "abc")[0])
    check("carry refuses a closed PR",
          not carry_allows({**pr_with(good), "state": "CLOSED"}, "abc")[0])

    # --- heal-behind sweep guards: the sweep widens the write lane to
    # update-branch only, so its skip matrix must refuse every class a
    # person or a live worker owns, and its settle gate must age by the
    # head commit's own date, not an aggregate.
    def heal_pr(**kw):
        base = {"state": "OPEN", "isDraft": False,
                "isCrossRepository": False, "headRefName": "fix/x",
                "labels": []}
        base.update(kw)
        return base

    check("heal takes a plain open PR", heal_skips(heal_pr()) is None)
    check("heal skips a verify/pass PR (carry owns it)",
          heal_skips(heal_pr(labels=[{"name": "verify/pass"}]))
          == "verify/pass is on the PR (carry pass owns it)")
    check("heal skips a fork PR",
          heal_skips(heal_pr(isCrossRepository=True))
          == "PR is from a fork (cross-repository)")
    check("heal skips a draft PR", heal_skips(heal_pr(isDraft=True)) == "PR is a draft")
    check("heal skips a closed PR",
          heal_skips(heal_pr(state="CLOSED")) == "PR is CLOSED, not OPEN")
    check("heal skips a held PR",
          heal_skips(heal_pr(labels=[{"name": "hold/owner-decision"}]))
          == "PR is held (hold/owner-decision)")
    check("heal skips a superseded PR",
          heal_skips(heal_pr(labels=[{"name": "cull/superseded"}]))
          == "PR is superseded (cull/superseded)")
    check("heal skips a release branch (owner word)",
          heal_skips(heal_pr(headRefName="release/beta-1.0"))
          == "PR is from a release branch (owner word required)")
    check("heal does not skip a wave-labelled lane PR",
          heal_skips(heal_pr(labels=[{"name": "wave/B"}])) is None)

    now = 1000000
    check("settle accepts a head older than the window",
          head_is_settled(now - 2700, now, 2700))
    check("settle refuses a head younger than the window",
          not head_is_settled(now - 60, now, 2700))
    check("settle boundary is inclusive",
          head_is_settled(now - 2700, now, 2700))
    check("rfc3339 parses GitHub's Z-suffixed commit date",
          abs(_rfc3339_epoch("2026-12-18T21:36:15Z")
              - calendar.timegm((2026, 12, 18, 21, 36, 15, 0, 0, 0))) < 1.0)
    check("rfc3339 treats Z and offsets as the same instant",
          abs(_rfc3339_epoch("2026-12-18T21:36:15Z")
              - _rfc3339_epoch("2026-12-18T16:36:15-05:00")) < 1.0)
    check("rfc3339 returns None on garbage", _rfc3339_epoch("not-a-date") is None)
    check("rfc3339 returns None on None", _rfc3339_epoch(None) is None)

    check("single-parent push is not update-branch",
          is_update_branch_merge(["p"], None, False) is False)
    check("genuine update-branch merge is update-branch",
          is_update_branch_merge(["p", "main"], "p", True) is True)
    check("crafted non-mainline second parent is not update-branch",
          is_update_branch_merge(["p", "side"], "p", False) is False)
    check("crafted first parent is not the verified head",
          is_update_branch_merge(["x", "main"], "p", True) is False)
    check("commit parents are normalised from REST objects",
          _parent_shas({"parents": [{"sha": "a"}, {"sha": "b"}]}) == ["a", "b"])
    check("commit parents pass through as strings",
          _parent_shas({"parents": ["a", "b"]}) == ["a", "b"])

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

    # Real-git regressions for the carry-forward decision. The PR owns a.txt;
    # mainline moves README.md; new_head is GitHub's update-branch merge (two
    # parents, first == verified, second == main).
    d, verified, new_head, main_tip, g = _carry_fixture()
    try:
        files, verified_blobs, new_blobs = _compare_blobs(
            verified, new_head, base="main", cwd=d)
        shape_ok = update_branch_shape_ok(verified, new_head, base="main", cwd=d)
        parents = g("rev-list", "--parents", "-n", "1", new_head).split()
        check("carry forward when PR-owned blob unchanged but mainline file moved",
              files == ["a.txt"]
              and blobs_unchanged(files, verified_blobs, new_blobs)
              and len(parents) == 3 and parents[1] == verified
              and parents[2] == main_tip
              and carry_decision(update_branch_ok=True, files=files,
                                 blobs_verified=verified_blobs,
                                 blobs_new=new_blobs, shape_ok=shape_ok) == "forward")

        # Harness D: a new commit on top of the verified head is not the
        # update-branch merge, even when the PR-owned blobs are unchanged. The
        # merge-base fix alone would forward these; the shape guard must reset.
        with open(os.path.join(d, "c.txt"), "w") as f:
            f.write("new\n")
        g("add", "c.txt")
        g("commit", "-q", "-m", "post-verify new file")
        moved_new = g("rev-parse", "HEAD")
        files_d, verified_d, new_d = _compare_blobs(
            verified, moved_new, base="main", cwd=d)
        shape_d = update_branch_shape_ok(verified, moved_new, base="main", cwd=d)
        check("reset when a new file lands after verify",
              files_d == ["a.txt"]
              and not shape_d
              and carry_decision(update_branch_ok=True, files=files_d,
                                 blobs_verified=verified_d, blobs_new=new_d,
                                 shape_ok=shape_d) == "drift")

        with open(os.path.join(d, "README.md"), "w") as f:
            f.write("readme-post-verify\n")
        g("add", "README.md")
        g("commit", "-q", "-m", "post-verify unrelated edit")
        moved_edit = g("rev-parse", "HEAD")
        files_e, verified_e, new_e = _compare_blobs(
            verified, moved_edit, base="main", cwd=d)
        shape_e = update_branch_shape_ok(verified, moved_edit, base="main", cwd=d)
        check("reset when an unrelated post-verify edit lands",
              files_e == ["a.txt"]
              and not shape_e
              and carry_decision(update_branch_ok=True, files=files_e,
                                 blobs_verified=verified_e, blobs_new=new_e,
                                 shape_ok=shape_e) == "drift")

        # A merge with a non-mainline second parent is not an update-branch
        # merge, even with the verified head as first parent.
        g("checkout", "-q", "-b", "side", "main~1")
        with open(os.path.join(d, "side.txt"), "w") as f:
            f.write("side\n")
        g("add", "side.txt")
        g("commit", "-q", "-m", "side commit")
        g("checkout", "-q", "-b", "crafted", verified)
        g("merge", "-q", "--no-edit", "side")
        crafted = g("rev-parse", "HEAD")
        shape_c = update_branch_shape_ok(verified, crafted, base="main", cwd=d)
        check("reset when the merge's second parent is not mainline",
              not shape_c
              and carry_decision(
                  update_branch_ok=True, files=["a.txt"],
                  blobs_verified={"a.txt": "1"}, blobs_new={"a.txt": "1"},
                  shape_ok=shape_c) == "drift")

        # A PR-owned blob that changed must drift. Call with shape_ok=True to
        # prove the owned-blob comparison itself catches it, independent of
        # the head shape.
        with open(os.path.join(d, "a.txt"), "w") as f:
            f.write("a-pr-later\n")
        g("add", "a.txt")
        g("commit", "-q", "-m", "post-verify PR change")
        moved_blob = g("rev-parse", "HEAD")
        files_f, verified_f, new_f = _compare_blobs(
            verified, moved_blob, base="main", cwd=d)
        check("drift when a PR-owned blob changed",
              files_f == ["a.txt"]
              and not blobs_unchanged(files_f, verified_f, new_f)
              and carry_decision(update_branch_ok=True, files=files_f,
                                 blobs_verified=verified_f, blobs_new=new_f,
                                 shape_ok=True) == "drift")
    finally:
        shutil.rmtree(d, ignore_errors=True)

    # End-to-end stub-gh fixture: a held/superseded/no-wave PR carrying
    # verify/pass must not be carried or disarmed-skipped, while a genuine
    # update-branch merge still carries forward and still skips disarm.
    fixture = os.path.join(os.path.dirname(os.path.abspath(__file__)),
                           "fixtures", "carry_guards.sh")
    if shutil.which("bash") and os.path.exists(fixture):
        p = subprocess.run(["bash", fixture], capture_output=True, text=True)
        check("carry/disarm fixture passes", p.returncode == 0)
        if p.returncode != 0:
            print(p.stdout)
            print(p.stderr, file=sys.stderr)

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
    elif command == "heal-behind":
        cmd_heal_behind()
    else:
        print(f"unknown command: {command}")
        sys.exit(2)


if __name__ == "__main__":
    main(sys.argv[1:])
