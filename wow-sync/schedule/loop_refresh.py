#!/usr/bin/env python3
"""loop_refresh.py — refresh the committed pulse artefact into a PR, not a branch.

The bug this unit replaces (#345): the old host-local
`~/.hermes/scripts/notthott-loop-refresh.sh` ran `git commit` inside the shared
checkout with no branch selection, so the rebuilt `wow-site/data/loop.json`
landed on whatever branch that checkout happened to hold (the last such commit,
`19a5591`, sits on `t_b7dc3d8a/legacy-points-spec` and never reached main), and
it opened no PR under a claim that `testing/merge_pr.py UI_FENCE` fenced
`wow-site/` — a fence removed by owner ruling 2026-12-08 (`merge_pr.py:740`,
"no fences"). With no cron entry either, main's artefact crossed the 24-hour
bound `testing/site_gates.py`'s `pulse-page` case refuses, and every lane went
red until a human rebuilt the file (#344).

One tick, idempotent, in this order:

  1. fetch `origin`; read `origin/main:wow-site/data/loop.json` and its age.
  2. younger than `--if-due-hours` (18, the old script's threshold) -> one
     receipt line, exit 0. The cadence is this script's, not the cron's: the
     job may wake hourly and rebuilds only once the artefact has aged.
     `--force` skips only this test, never a refusal below.
  3. a halted lane gets no new PR from this job: if the repo's autonomy
     KILL-SWITCH is present on `origin/main` (the file
     `testing/board_health.py` checks), or either host latch
     `notthott-land.sh` reads exists, name it, exit 1 — a halt is a finding,
     not a silent skip.
  4. dedup: with an open `lane/repair-pulse-*` PR, the tick pends unless main
     is already past the 24-hour bound and every open one is older than
     `--grace-hours` (6) — then a fresher rebuild goes in beside it and the
     land tick (oldest open first, red named and skipped, never waited on)
     takes the newest head that passes.
  5. cut a worktree from `origin/main` under the host scratch dir. Nothing
     here ever commits in the shared checkout — the branch-agnostic commit was
     the root cause, and this is the shape the land wrapper uses for the same
     reason: "the lander must use the exact, clean origin/main tree … not the
     shared checkout, which workers leave on arbitrary branches."
  6. rebuild with the worktree's `testing/loop_export.py`, re-check with
     `--verify`, then run `testing/site_gates.py --only pulse-page` against
     the new bytes. A failure at any of the three is a named refusal and
     nothing is pushed.
  7. rebuilt bytes equal to origin/main's -> `no-drift`, receipt, exit 0.
  8. commit `data(pulse): …`, push `lane/repair-pulse-<utc-stamp>`, preflight
     the body with `testing/pr_preflight.py` (before CI can refuse it for a
     body line), and open the PR with `gh`. The merge is left to the land
     tick — `testing/land.py` merges one green `lane/repair-*` PR per
     15-minute run; arming a second merge path from here would be a second
     control plane over the same head.

Freshness the loop cannot silently miss, after this lands: the artefact only
moves to main through a PR with the required checks; the cron job's status
feeds `testing/loop_watchdog.py` (`job-failed` on a non-ok tick); and one
receipt line per successful tick lives in
`~/.hermes/cron/output/loop-refresh/receipts.jsonl`, so a job that quietly
stopped is visible in that file's last stamp.

Exit codes: 0 nothing to do, PR pending, no drift, lock held, or PR opened;
1 a named refusal (kill switch, export, verify, gate, preflight, push, gh);
2 cannot operate (no repo, no fetch, no origin/main, unparsable artefact,
no gh).

`--dry-run` stops after the local commit and prints the branch, base and
stamps it would push — no push, no PR. The adapter installed into
`~/.hermes/scripts/` is `wow-sync/schedule/notthott-loop-refresh.sh`; the
tests are `wow-sync/schedule/test_loop_refresh.py`:

    python3 wow-sync/schedule/test_loop_refresh.py

Standard library only.
"""
from __future__ import annotations

import argparse
import fcntl
import json
import os
import shutil
import subprocess
import sys
import tempfile
from datetime import datetime, timezone
from pathlib import Path

ARTEFACT = "wow-site/data/loop.json"
BRANCH_PREFIX = "lane/repair-pulse-"
DUE_HOURS = 18.0
BOUND_HOURS = 24.0
GRACE_HOURS = 6.0
TITLE = "data(pulse): rebuild the loop artefact from host sources"
# The repo's own autonomy latch, as it stands on the branch a rebuild would
# target. Checked in origin/main, not in the shared checkout: the checkout may
# hold any branch, which is the very defect this unit does not inherit.
KILL_SWITCH_IN_REPO = "docs/qa/autonomy/KILL-SWITCH"

STAMP = "%Y-%m-%dT%H:%M:%SZ"


def now_utc() -> datetime:
    return datetime.now(timezone.utc)


def iso(ts: datetime) -> str:
    return ts.strftime(STAMP)


def age_hours(generated_at: str, now: datetime) -> float:
    """Hours between the artefact's stamp and `now`. A naive stamp is a
    refusal: the pulse-page case fails one too, and a silent zero here would
    hide the rot behind an artefact the site already refuses."""
    stamp = datetime.fromisoformat(generated_at.replace("Z", "+00:00"))
    if stamp.tzinfo is None:
        raise ValueError(f"generated_at has no timezone: {generated_at!r}")
    return (now - stamp).total_seconds() / 3600.0


def branch_name(ts: datetime) -> str:
    return BRANCH_PREFIX + ts.strftime("%Y%m%dT%H%M%SZ")


def open_pulse_prs(prs: list[dict]) -> list[dict]:
    return [pr for pr in prs
            if str(pr.get("headRefName") or "").startswith(BRANCH_PREFIX)]


def pr_is_older_than(pr: dict, hours: float, now: datetime) -> bool:
    """True when the PR's `createdAt` is at least `hours` before `now`. An
    unparsable stamp counts as old: a pending rule that fails open would let
    a stack of pulse PRs pile up uncounted."""
    created = str(pr.get("createdAt") or "")
    try:
        opened = datetime.fromisoformat(created.replace("Z", "+00:00"))
    except ValueError:
        return True
    return (now - opened).total_seconds() / 3600.0 >= hours


def pick_action(age: float, open_prs: list[dict], due: float = DUE_HOURS,
                bound: float = BOUND_HOURS, grace: float = GRACE_HOURS,
                now: datetime | None = None) -> str:
    """The tick's decision, by name, for assertions in the test file.

    `ok` below the due age; `rebuild` when due and nothing pulse-shaped is
    open; `pending` while a pulse PR stands and main is still inside the gate
    bound; past the bound, a pulse PR younger than the grace window still
    pends (the land tick works oldest-first and needs its cycle), an older one
    means the lane is not clearing pulse PRs, so a fresh rebuild goes in.
    """
    if age < due:
        return "ok"
    if not open_prs:
        return "rebuild"
    if age >= bound and now is not None and all(
            pr_is_older_than(pr, grace, now) for pr in open_prs):
        return "rebuild"
    return "pending"


def last_line(text: str) -> str:
    lines = [ln.strip() for ln in (text or "").splitlines() if ln.strip()]
    return lines[-1] if lines else ""


def pr_body(old_stamp: str, new_stamp: str, age: float, base_sha: str,
            evidence: list[str]) -> str:
    """The PR body. It must pass the repo's own body gate (process_watchdog,
    run inside `pipeline` and re-run by merge_pr): the `Skill-use:` line is
    one physical line — the parser truncates fields after a blank — and its
    reason reaches the not-applicable minimum. No blank line inside a block."""
    ev = "\n".join(f"    {line}" for line in evidence if line)
    skill_use = ("Skill-use: not-applicable — the diff is one regenerated data "
                 "artefact, `wow-site/data/loop.json`, rebuilt by the committed "
                 "`testing/loop_export.py`; no capability script, gate, or "
                 "contract file is touched.")
    return (
        "One file: `wow-site/data/loop.json`, rebuilt from host sources by\n"
        "`testing/loop_export.py`. Its committed `generated_at` was\n"
        f"`{old_stamp}` ({age:.1f} h old); the rebuild carries `{new_stamp}`.\n"
        f"Cut from `origin/main` `{base_sha[:12]}`.\n"
        "\n"
        "Opened by the `notthott loop refresh` cron job: the adapter\n"
        "`~/.hermes/scripts/notthott-loop-refresh.sh` runs\n"
        "`wow-sync/schedule/loop_refresh.py`, which never commits in the shared\n"
        "checkout (the defect #345 records) and lands every rebuild as a\n"
        "`lane/repair-pulse-*` PR for `testing/land.py` to merge when its\n"
        "required checks are green. Refs #345 (card t_1bda0fc0). The merge is\n"
        "the land tick's, not this tick's.\n"
        "\n"
        "Gates run in the refresh worktree before the push:\n"
        "\n"
        f"{ev}\n"
        "\n"
        f"{skill_use}\n")


class Tick:
    """One tick. The subprocess surface lives here so the decisions above are
    testable without git, gh or a board."""

    def __init__(self, a: argparse.Namespace, log=print):
        self.a = a
        self.log = log

    # -- plumbing ----------------------------------------------------------
    def git(self, *args, cwd: Path | None = None, timeout: float = 120.0):
        try:
            return subprocess.run(
                ["git", *(str(x) for x in args)], cwd=str(cwd or self.a.repo),
                text=True, capture_output=True, timeout=timeout)
        except subprocess.TimeoutExpired:
            return subprocess.CompletedProcess(
                ["git", *args], 124, "", f"git {args[0] if args else ''} timed out")

    def run_step(self, argv: list[str], cwd: Path, timeout: float):
        try:
            return subprocess.run(
                argv, cwd=str(cwd), text=True, capture_output=True,
                timeout=timeout,
                env=dict(os.environ, NOTTHOTT_HOME=str(self.a.repo)))
        except subprocess.TimeoutExpired:
            return subprocess.CompletedProcess(
                argv, 124, "", f"{Path(argv[1]).name if len(argv) > 1 else argv[0]} timed out")

    def receipts_path(self) -> Path:
        d = Path(self.a.receipts).expanduser()
        d.mkdir(parents=True, exist_ok=True)
        return d / "receipts.jsonl"

    def finish(self, ts: datetime, status: str, detail: str = "") -> int:
        """The one output line of a tick, mirrored into receipts.jsonl. Cron
        delivers stdout; the file is the durable stamp the pulse story reads."""
        line = f"loop-refresh: {iso(ts)} {status}"
        if detail:
            line += f" {detail}"
        self.log(line)
        with open(self.receipts_path(), "a", encoding="utf-8") as fh:
            fh.write(line + "\n")
        return 0

    def refuse(self, name: str, output: str, rc: int = 1) -> int:
        self.log(f"loop-refresh: {name} — nothing was pushed")
        tail = "\n".join((output or "").strip().splitlines()[-8:])
        if tail:
            self.log(f"loop-refresh: {name} output:\n{tail}")
        return rc

    def gh_pr_list(self):
        """Open PRs as GitHub lists them; None means the read could not be made,
        which is a cannot-operate (2), never a silently empty list — a pulse
        tick that could not see the pending PRs would pile up behind itself."""
        try:
            done = subprocess.run(
                ["gh", "pr", "list", "--state", "open", "--json",
                 "number,headRefName,createdAt"],
                cwd=str(Path(self.a.repo).expanduser()), text=True,
                capture_output=True, timeout=120)
        except (FileNotFoundError, subprocess.TimeoutExpired):
            return None
        if done.returncode:
            return None
        try:
            return json.loads(done.stdout or "[]")
        except json.JSONDecodeError:
            return None

    # -- the tick ----------------------------------------------------------
    def execute(self) -> int:
        a = self.a
        now = now_utc()
        repo = Path(a.repo).expanduser()
        if not (repo / ".git").exists() and not (repo / "HEAD").exists():
            self.log(f"loop-refresh: no git repo at {repo}")
            return 2
        if self.git("fetch", "--quiet", "origin").returncode:
            self.log("loop-refresh: HALTED — could not fetch origin")
            return 2
        head = self.git("rev-parse", "origin/main")
        if head.returncode:
            self.log("loop-refresh: no origin/main to build on")
            return 2
        base_sha = head.stdout.strip()
        blob = self.git("show", f"origin/main:{ARTEFACT}")
        if blob.returncode:
            self.log(f"loop-refresh: no {ARTEFACT} on origin/main — cannot age it")
            return 2
        try:
            old_stamp = json.loads(blob.stdout)["generated_at"]
            age = age_hours(old_stamp, now)
        except (ValueError, KeyError) as err:
            self.log(f"loop-refresh: artefact unreadable: {err}")
            return 2

        # 2. the age test (the only one --force may skip)
        if age < a.if_due_hours and not a.force:
            return self.finish(now, "unchanged", f"age={age:.1f}h")

        # 3. a halted lane does not accept new PRs from this job either
        latches = []
        if self.git("cat-file", "-e",
                    f"origin/main:{KILL_SWITCH_IN_REPO}").returncode == 0:
            latches.append(f"origin/main:{KILL_SWITCH_IN_REPO}")
        for cand in (a.latch, a.latch_fallback):
            path = Path(cand).expanduser()
            if path.exists():
                latches.append(str(path))
        if latches:
            self.log("loop-refresh: HALTED kill=" + ",".join(latches))
            return 1

        # 4. dedup: no pile-up of pulse PRs while one is being landed
        prs = self.gh_pr_list()
        if prs is None:
            self.log("loop-refresh: cannot-operate no gh, or `gh pr list` refused")
            return 2
        pulse = open_pulse_prs(prs)
        effective = age if not a.force else max(age, a.if_due_hours + 0.1)
        action = pick_action(effective, pulse, due=a.if_due_hours,
                             bound=a.bound_hours, grace=a.grace_hours, now=now)
        # The PRs a successful re-issue supersedes: an open pulse PR whose own
        # artefact has crossed the bound can never go green (CI runs the
        # pulse-page case against its head), so the land tick skips it every
        # time and it would squat in the queue. Closing them when the fresh
        # rebuild opens keeps the lane's queue honest about what can land.
        superseded = ([int(p["number"]) for p in pulse if "number" in p]
                      if action == "rebuild" and pulse else [])
        if action == "ok":  # reachable only with --force off an unreadable age
            return self.finish(now, "unchanged", f"age={age:.1f}h")
        if action == "pending":
            nums = ",".join(f"#{int(p['number'])}" for p in pulse)
            return self.finish(now, "pending", f"age={age:.1f}h prs={nums}")

        # 5. worktree from origin/main; the shared checkout holds no commit here
        scratch = Path(tempfile.mkdtemp(prefix="notthott-loop-refresh.",
                                        dir=str(Path(a.scratch).expanduser())))
        wt = scratch / "tree"
        br = branch_name(now)
        committed = False
        push_ok = False
        try:
            add = self.git("worktree", "add", "--quiet", "-B", br, str(wt),
                           "origin/main")
            if add.returncode:
                self.log("loop-refresh: cannot-operate could not cut an "
                         "origin/main worktree: "
                         + (add.stderr or add.stdout).strip())
                return 2

            # 6. rebuild, verify, gate — all inside the worktree
            py = sys.executable
            export = self.run_step([py, "testing/loop_export.py"], wt, a.timeout)
            if export.returncode:
                return self.refuse("export refused",
                                   (export.stdout or "") + (export.stderr or ""))
            verify = self.run_step([py, "testing/loop_export.py", "--verify"],
                                   wt, a.timeout)
            if verify.returncode:
                return self.refuse("verify refused",
                                   (verify.stdout or "") + (verify.stderr or ""))
            gate = self.run_step([py, "testing/site_gates.py", "--only",
                                  "pulse-page"], wt, a.timeout)
            if gate.returncode:
                return self.refuse("pulse-page refused at the new bytes",
                                   (gate.stdout or "") + (gate.stderr or ""))
            evidence = [ln for ln in (
                last_line(export.stdout),
                "python3 testing/loop_export.py --verify — "
                + (last_line(verify.stdout) or "PASS"),
                "python3 testing/site_gates.py --only pulse-page — "
                + (last_line(gate.stdout) or "PASS")) if ln]

            # 7. a rebuild that moves nothing is not a change
            new_bytes = (wt / ARTEFACT).read_bytes()
            if new_bytes == blob.stdout.encode():
                return self.finish(now, "no-drift", f"age={age:.1f}h")
            try:
                new_stamp = json.loads(new_bytes)["generated_at"]
            except (ValueError, KeyError) as err:
                return self.refuse(f"rebuilt artefact unreadable: {err}", "")

            # 8. commit, push, preflight, PR — in that order
            staged = self.git("add", "--", ARTEFACT, cwd=wt)
            commit = self.git("commit", "-q", "-m", TITLE, cwd=wt)
            if staged.returncode or commit.returncode:
                return self.refuse("commit refused",
                                   (staged.stderr or "") + (commit.stderr or ""))
            committed = True
            if a.dry_run:
                return self.finish(
                    now, "dry-run",
                    f"branch={br} base={base_sha[:12]} would-push {old_stamp}->{new_stamp}")
            push = self.git("push", "--quiet", "origin", br, timeout=180)
            if push.returncode:
                return self.refuse("push refused",
                                   (push.stderr or "") + (push.stdout or ""))
            push_ok = True
            body = pr_body(old_stamp, new_stamp, age, base_sha, evidence)
            body_path = scratch / "pr-body.md"
            body_path.write_text(body, encoding="utf-8")
            pre = self.run_step([py, "testing/pr_preflight.py",
                                 "--body-file", str(body_path),
                                 "--base", "origin/main",
                                 "--changed", ARTEFACT,
                                 "--claim", "rebuild the pulse artefact to keep "
                                 "main inside the 24h artefact bound"],
                                wt, min(a.timeout, 600.0))
            if pre.returncode:
                return self.refuse("body preflight refused",
                                   (pre.stdout or "") + (pre.stderr or ""))
            try:
                created = subprocess.run(
                    ["gh", "pr", "create", "--base", "main", "--head", br,
                     "--title", TITLE, "--body-file", str(body_path)],
                    cwd=str(repo), text=True, capture_output=True, timeout=180)
            except (FileNotFoundError, subprocess.TimeoutExpired) as err:
                return self.refuse(f"gh pr create failed: {err}", "")
            if created.returncode:
                return self.refuse("gh pr create refused",
                                   (created.stderr or "") + (created.stdout or ""))
            url = last_line(created.stdout)
            for number in superseded:
                closed = subprocess.run(
                    ["gh", "pr", "close", str(number), "--comment",
                     f"superseded by {url or br}: the loop-refresh tick rebuilt "
                     "the artefact (card t_1bda0fc0, #345). This head's copy "
                     "had crossed the 24h pulse-page bound, so its checks could "
                     "no longer go green on it."],
                    cwd=str(repo), text=True, capture_output=True, timeout=120)
                note = ("closed" if closed.returncode == 0
                        else f"close-failed #{number}: "
                        + last_line(closed.stderr))
                self.log(f"loop-refresh: supersede #{number} {note}")
            extra = f" superseded={len(superseded)}" if superseded else ""
            return self.finish(now, "rebuilt",
                               f"branch={br} pr={url or 'opened'} at={new_stamp}"
                               + extra)
        finally:
            # The branch's whole life is one tick: the worktree goes; the local
            # ref goes once the remote holds the commit (push succeeded) or the
            # tick never got to commit anything. A dry-run keeps its ref — the
            # commit parent is the evidence the tests read. A refusal between
            # commit and a successful push keeps it too, for the next human.
            self.git("worktree", "remove", "--force", str(wt), timeout=60)
            if push_ok or not committed:
                self.git("branch", "-D", br)
            shutil.rmtree(scratch, ignore_errors=True)


def build_parser() -> argparse.ArgumentParser:
    home = Path.home()
    p = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    p.add_argument("--repo", type=Path,
                   default=Path(os.environ.get("NOTTHOTT_REPO")
                                or home / "notthott").expanduser(),
                   help="the git checkout whose .git is used for fetch/"
                        "worktree/push; this unit never commits in it")
    p.add_argument("--scratch", type=Path,
                   default=Path(os.environ.get("LOOP_REFRESH_SCRATCH")
                                or home / ".hermes" / "cache" / "scratch"),
                   help="where the run's worktree is cut")
    p.add_argument("--receipts", type=Path,
                   default=Path(os.environ.get("LOOP_REFRESH_OUT")
                                or home / ".hermes" / "cron" / "output" /
                                "loop-refresh"),
                   help="where receipts.jsonl accumulates")
    p.add_argument("--if-due-hours", dest="if_due_hours", type=float,
                   default=DUE_HOURS, help="artefact age before a rebuild")
    p.add_argument("--bound-hours", dest="bound_hours", type=float,
                   default=BOUND_HOURS,
                   help="the pulse-page case's 24h bound (pending rule)")
    p.add_argument("--grace-hours", dest="grace_hours", type=float,
                   default=GRACE_HOURS,
                   help="how long one open pulse PR may hold off a re-issue "
                        "once main is past the bound")
    p.add_argument("--latch", default="/var/lib/notthott/kill-switch")
    p.add_argument("--latch-fallback", dest="latch_fallback",
                   default=str(home / ".hermes" / "state" /
                               "notthott-kill-switch"))
    p.add_argument("--timeout", type=float, default=600.0,
                   help="bound for one build/gate command")
    p.add_argument("--force", action="store_true",
                   help="rebuild even when the artefact is young (evidence "
                        "ticks); every refusal below still applies")
    p.add_argument("--dry-run", dest="dry_run", action="store_true",
                   help="everything up to the local commit; no push, no PR")
    return p


def main(argv=None) -> int:
    a = build_parser().parse_args(argv)
    a.repo = Path(a.repo).expanduser()
    a.scratch = Path(a.scratch).expanduser()
    a.scratch.mkdir(parents=True, exist_ok=True)
    lock_path = a.scratch / "notthott-loop-refresh.lock"
    with open(lock_path, "w", encoding="utf-8") as lock:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except OSError:
            print("loop-refresh: lock-held another tick is running; nothing to do")
            return 0
        return Tick(a).execute()


if __name__ == "__main__":
    sys.exit(main())
