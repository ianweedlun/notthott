#!/usr/bin/env python3
"""The CI event-heal lane: fire CI at heads that landed without runs.

GitHub's event routing for this repo has dropped push/pull_request events
while run execution stayed healthy (2026-12-18: pushes after 19:04Z created
zero workflow runs, `gh run rerun` executed immediately, and other repos ran
normally). A PR whose head has no check-runs cannot pass the exact-head
gate, so an event drop strands the whole merge lane.

This script is the deterministic bridge: for each open PR head AND
origin/main, if the head's own commit is older than HEAL_LAG_MIN minutes
and has no check-runs at that sha, fire `gh workflow run ci.yml --ref
<branch>`. workflow_dispatch creates runs directly through the API — the
same path `gh run rerun` uses — so it does not depend on the flapping
webhook routing.

Ages are the HEAD'S OWN commit timestamp (`commits/<sha>` committer date),
never a repo-wide `pushed_at` (the repo's last push to any branch ages
every head identically and an old orphan waits forever — the verifier
caught that, 2026-12-18).

No model, no clock in any output that gates anything: the lag comparison
uses the commit timestamps GitHub reports, and every action is logged with
its receipts. Refuses by name when the ci workflow lacks a
workflow_dispatch trigger (the heal cannot arm what cannot be dispatched).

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


def head_commit_date(sha: str):
    """The HEAD'S OWN commit timestamp — never a repo-wide pushed_at."""
    data = json.loads(_gh("repos/{}/commits/{}".format(REPO, sha)))
    return _parse(data["commit"]["committer"]["date"])


def collect_heads():
    """The heads that must have CI: every open PR's head and origin/main.

    Returns a list of dicts: branch, sha, pushed_at (the head commit's own
    committer date), pr (None for main), same_repo.
    """
    out = []
    prs = json.loads(_gh("repos/{}/pulls?state=open&per_page=100".format(REPO)))
    for pr in prs:
        same_repo = (pr["head"]["repo"] or {}).get("full_name") == REPO
        sha = pr["head"]["sha"]
        out.append({
            "branch": pr["head"]["ref"],
            "sha": sha,
            "pushed_at": head_commit_date(sha) if same_repo else None,
            "pr": pr["number"],
            "same_repo": same_repo,
        })
    main = json.loads(_gh("repos/{}/branches/main".format(REPO)))
    main_sha = main["commit"]["sha"]
    out.append({
        "branch": "main",
        "sha": main_sha,
        "pushed_at": head_commit_date(main_sha),
        "pr": None,
        "same_repo": True,
    })
    return out


def check_runs_at(sha: str):
    data = json.loads(_gh("repos/{}/commits/{}/check-runs".format(REPO, sha)))
    return data.get("total_count", 0)


def decide(head: dict, runs_at_head: int, now) -> str:
    """Pure: fire, wait, or skip, from one head's state.

    - ``fire``: same-repo head, no check-runs at the sha, its own commit
      older than the lag cutoff (an old-enough orphan).
    - ``wait``: same-repo head, no runs, but pushed within the lag window
      (normal event delay must get its chance first), or no timestamp to
      age-test (never fire blind).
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
    """Dispatch CI at the branch; a receipt line, never a raise that escapes.

    One branch's dispatch failure (pre-merge 422, a deleted ref) must not
    abort the sweep for the other heads. heal() additionally guards every
    fire call, so even a regressed raising fire becomes a per-head receipt
    — the self-test plants exactly that regression and it must not abort
    the sweep (verifier refusals 2026-12-18: the first self-test greped a
    docstring and a mutated raising copy passed it; plants are behavioral).
    """
    proc = subprocess.run(
        ["gh", "workflow", "run", CI_WORKFLOW, "-R", REPO, "--ref", branch],
        capture_output=True, text=True)
    if proc.returncode != 0:
        return "dispatch-failed {} @ {} : {}".format(
            CI_WORKFLOW, branch, (proc.stderr or proc.stdout).strip()[:200])
    return "dispatched {} @ {}".format(CI_WORKFLOW, branch)


def heal(apply: bool, _collect=collect_heads, _check=check_runs_at,
         _fire=fire, _trigger=dispatch_has_trigger, _now_fn=_now):
    """Sweep every head; per-head receipts; failures reach the exit code.

    The injected collaborators exist so --self-test plants behavior, not
    docstrings: a planted raising fire and a planted orphan both run
    through the REAL heal() body.
    """
    if not _trigger():
        raise Refuse("no-dispatch-trigger: ci.yml on main has no workflow_dispatch; "
                     "the heal lane cannot fire. Merge the dispatch PR first.")
    actions = []
    failures = 0
    now = _now_fn()
    for head in _collect():
        runs = _check(head["sha"])
        verdict = decide(head, runs, now)
        line = "{} {} {} runs={} -> {}".format(
            head["branch"], head["sha"][:9],
            "PR#" + str(head["pr"]) if head["pr"] else "main",
            runs, verdict)
        if verdict == "fire" and apply:
            try:
                receipt = _fire(head["branch"])
            except Exception as exc:  # noqa: BLE001 — a raising fire is a per-head defect, never a sweep abort
                receipt = "dispatch-failed {} @ {} : raised {}: {}".format(
                    CI_WORKFLOW, head["branch"], type(exc).__name__, str(exc)[:150])
            if receipt.startswith("dispatch-failed"):
                failures += 1
            line += " | " + receipt
        actions.append(line)
    if failures and apply:
        actions.append("REFUSE: {} dispatch(es) failed; other heads still processed".format(failures))
    return actions, failures


def self_test():
    """Behavioral plants, zero network: every regression the verifier caught
    must die here by name if it returns."""
    from datetime import timedelta
    now = _now()

    def head(branch, pr, ago_min, same_repo=True, pushed=True, sha=None):
        return {
            "branch": branch, "sha": sha or ("s" * 40), "pr": pr,
            "same_repo": same_repo,
            "pushed_at": now - timedelta(minutes=ago_min) if pushed else None,
        }

    # 1. decide(): five truth-table cases.
    cases = [
        (head("b1", 1, 60), 3, "skip", "healthy head: runs exist"),
        (head("b2", 2, 60), 0, "fire", "orphan head past the lag fires"),
        (head("b3", 3, 3), 0, "wait", "fresh push waits out the lag"),
        (head("b4", 4, 60, same_repo=False), 0, "skip", "fork PR never dispatched"),
        (head("b5", 5, 60, pushed=False), 0, "wait", "no timestamp: wait, never blind-fire"),
    ]
    for h, runs, want, why in cases:
        got = decide(h, runs, now)
        if got != want:
            print("SELF-TEST FAIL decide: {} -> {} (want {}): {}".format(h["branch"], got, want, why))
            return 1

    # 2. Plant: a RAISING fire (the 2026-12-18 regression, resurrected)
    #    must not abort the sweep — heal guards every fire call, every head
    #    still processes, failures reach the count. Behavioral, not a
    #    docstring grep.
    heads = [
        head("old-orphan", 1, 60, sha="a" * 40),
        head("old-orphan2", 2, 90, sha="b" * 40),
        head("healthy", 3, 60, sha="c" * 40),
        head("main", None, 60, sha="d" * 40),
    ]
    fired = []

    def raising_fire(branch):
        fired.append(branch)
        raise RuntimeError("planted regression: fire() re-learns to raise")

    class FakeTrigger:
        value = True

    try:
        actions, failures = heal(
            apply=True,
            _collect=lambda: heads,
            _check=lambda sha: 5 if sha == "c" * 40 else 0,
            _fire=raising_fire,
            _trigger=lambda: FakeTrigger.value,
            _now_fn=lambda: now,
        )
    except Exception as exc:  # noqa: BLE001 — an escaping fire is the unguarded-heal mutant
        print("SELF-TEST FAIL sweep-continues: heal() must guard every fire "
              "call; a raising fire escaped as {}".format(type(exc).__name__))
        raise SystemExit(1) from None
    processed = [a.split(" ")[0] for a in actions if "->" in a]
    if processed != ["old-orphan", "old-orphan2", "healthy", "main"]:
        print("SELF-TEST FAIL sweep-continues: processed {} (want all four heads)".format(processed))
        return 1
    if len(fired) != 3:
        print("SELF-TEST FAIL sweep-continues: fired {} (want the two PR orphans and the main orphan)".format(fired))
        return 1
    if failures != 3:
        print("SELF-TEST FAIL sweep-continues: failures={} (want 3 raising fires counted)".format(failures))
        return 1
    if not any("dispatch-failed" in a and "raised RuntimeError" in a for a in actions):
        print("SELF-TEST FAIL sweep-continues: no per-head raised-fire receipt")
        return 1

    # 3. Plant: the no-dispatch-trigger refusal must be reachable (the
    #    first refusal was unreachable through a state==active false-pass).
    try:
        heal(apply=True, _collect=lambda: heads, _check=lambda sha: 0,
             _fire=lambda b: "dispatched", _trigger=lambda: False,
             _now_fn=lambda: now)
        print("SELF-TEST FAIL no-dispatch-trigger: refused to refuse")
        return 1
    except Refuse as exc:
        if "no-dispatch-trigger" not in str(exc):
            print("SELF-TEST FAIL no-dispatch-trigger: wrong name: {}".format(exc))
            return 1

    # 4. Plant: the main entry is swept (collect_heads' contract, decided here
    #    through the shared body: the head with pr=None ages and fires like
    #    any orphan).
    actions, failures = heal(
        apply=True,
        _collect=lambda: [head("main", None, 60, sha="d" * 40)],
        _check=lambda sha: 0,
        _fire=lambda b: "dispatched ci.yml @ " + b,
        _trigger=lambda: True,
        _now_fn=lambda: now,
    )
    if "main" not in actions[0] or "dispatched" not in actions[0] or failures != 0:
        print("SELF-TEST FAIL main-swept: {}".format(actions))
        return 1

    # 5. Real-function plants (mutation-killing, no network): the REAL
    #    fire(), collect_heads() and head_commit_date() run against a
    #    mocked network boundary (_gh / subprocess.run), so a mutant of
    #    any of them must die here by name — the verifier's four mutants
    #    (fire_raises, collect_no_main, head_date_repo_wide, heal_unguarded)
    #    all passed the injected-only plants (2026-12-18, t_9a9253f7).
    # Patch the RUNNING module's globals (sys.modules[__name__]) — a
    # self-import would create a second module object AND a new import
    # root the no-model gate refuses (verifier refusal 2026-12-18).
    import sys as _sys
    me = _sys.modules[__name__]

    def plant(name, fn):
        try:
            fn()
        except Exception as exc:  # noqa: BLE001 — any escape is the plant firing
            print("SELF-TEST FAIL {}: {} ({})".format(name, exc, type(exc).__name__))
            raise SystemExit(1) from None

    real_gh, real_run = me._gh, subprocess.run

    def fake_gh(responses):
        calls = []
        def _fake(*args):
            calls.append(args)
            for pattern, payload in responses:
                if all(p in " ".join(args) for p in pattern.split("|")):
                    return payload
            raise AssertionError("unexpected _gh call: {}".format(args))
        return _fake, calls

    def test_head_commit_date():
        # head_commit_date must read the HEAD'S OWN committer date from
        # commits/<sha>. The repo-wide mutant reads pushed_at (wrong field,
        # absent here) and dies.
        payload = json.dumps({"commit": {"committer": {"date": "2026-12-18T10:00:00Z"}}})
        _fake, _ = fake_gh([("commits/abc|", payload)])
        me._gh = _fake
        try:
            got = me.head_commit_date("abc")
            assert got == _parse("2026-12-18T10:00:00Z"), "wrong date: {}".format(got)
        finally:
            me._gh = real_gh

    def test_collect_heads():
        # collect_heads must return PR entries with head-own dates AND the
        # origin/main entry. The no-main mutant dies on the missing entry.
        prs = json.dumps([
            {"head": {"ref": "b1", "sha": "a" * 40, "repo": {"full_name": REPO}},
             "number": 1},
            {"head": {"ref": "b2", "sha": "b" * 40, "repo": {"full_name": REPO}},
             "number": 2},
        ])
        commit = json.dumps({"commit": {"committer": {"date": "2026-12-18T10:00:00Z"}}})
        mainb = json.dumps({"commit": {"sha": "d" * 40}})
        _fake, _ = fake_gh([
            ("pulls?state=open", prs),
            ("commits/{}".format("a" * 40), commit),
            ("commits/{}".format("b" * 40), commit),
            ("branches/main", mainb),
            ("commits/{}".format("d" * 40), commit),
        ])
        me._gh = _fake
        try:
            heads = me.collect_heads()
            assert [h["branch"] for h in heads] == ["b1", "b2", "main"], \
                "heads: {}".format(heads)
            assert heads[2]["pr"] is None and heads[2]["same_repo"], "main entry malformed"
            assert all(h["pushed_at"] == _parse("2026-12-18T10:00:00Z") for h in heads), \
                "pushed_at is not the head's own commit date"
        finally:
            me._gh = real_gh

    def test_fire():
        # fire() returns a receipt and never lets an exception escape —
        # the raising mutant dies right here.
        def ok_run(cmd, **kw):
            class P: returncode = 0; stdout = ""; stderr = ""
            return P()
        def bad_run(cmd, **kw):
            class P: returncode = 1; stdout = ""; stderr = "HTTP 422"
            return P()
        subprocess.run = ok_run
        try:
            got = me.fire("b1")
            assert got == "dispatched {} @ b1".format(CI_WORKFLOW), "receipt: {}".format(got)
            subprocess.run = bad_run
            got = me.fire("b2")
            assert got.startswith("dispatch-failed"), "receipt: {}".format(got)
        finally:
            subprocess.run = real_run

    plant("head-date-real", test_head_commit_date)
    plant("collect-real", test_collect_heads)
    plant("fire-real", test_fire)

    # mutation-killing check: the harness itself must detect a regressed
    # raising fire — assert the contract on the REAL fire via the guarded
    # heal path with the mocked subprocess (no network).
    def raising_run(cmd, **kw):
        raise RuntimeError("planted: fire's subprocess explodes")
    subprocess.run = raising_run
    try:
        try:
            actions, failures = heal(
                apply=True,
                _collect=lambda: [head("main", None, 60, sha="d" * 40)],
                _check=lambda sha: 0,
                _trigger=lambda: True,
                _now_fn=lambda: now,
            )
        except Exception as exc:  # noqa: BLE001 — an escaping fire is the unguarded-heal mutant
            print("SELF-TEST FAIL heal-guard: a raising real fire escaped heal() "
                  "as {}: heal must guard every fire call".format(type(exc).__name__))
            raise SystemExit(1) from None
        assert failures == 1 and any("dispatch-failed" in a for a in actions), \
            "an exploding real fire must become a receipt, not a crash: {}".format(actions)
    finally:
        subprocess.run = real_run

    print("SELF-TEST OK: 5 decide cases + raising-fire sweep plant + "
          "reachable no-dispatch-trigger plant + main-swept plant + "
          "real-function plants (head-date/collect/fire, mutation-killing)")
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
