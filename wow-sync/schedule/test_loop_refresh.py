#!/usr/bin/env python3
"""Tests for the loop-refresh unit: the branch-agnostic commit must not return.

The contract under test is the one #345 records. The old host-local script ran
`git commit` in the shared checkout with no branch selection, so the rebuilt
artefact landed on whatever branch the checkout held — and it opened no PR
under a fence claim that had been removed. The unit under test,
`loop_refresh.py`, must therefore:

  * never commit on the checkout's current branch, even a dirty one;
  * cut its commit's parent at origin/main and push `lane/repair-pulse-*`;
  * leave main alone unless a PR stands on the remote;
  * exit 0 on every healthy path (quiet, pending, no-drift, PR opened) and
    name every refusal with a non-zero code — the #418 lesson: a healthy tick
    that pages is a job that will be silenced;
  * write one receipt line per healthy tick, and supersede (close) open pulse
    PRs whose own artefact crossed the bound the pulse-page case enforces.

The runner is driven end to end against a fixture repository: a bare origin
holding `main` with a stale `wow-site/data/loop.json`, a clone parked on
`feature/untouched` with uncommitted work, stub `testing/` scripts that act
out each scenario, and a stub `gh` on PATH that answers `pr list` from an env
var and records every call's argv (and the PR body). No network, no GitHub,
no board, no real artefact.

Run: python3 wow-sync/schedule/test_loop_refresh.py
"""

from __future__ import annotations

import fcntl
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
import unittest
from datetime import datetime, timedelta, timezone
from pathlib import Path

SCHEDULE = Path(__file__).resolve().parent
RUNNER = SCHEDULE / "loop_refresh.py"

# Below this the suite is silently testing nothing.
MINIMUM_TESTS = 20

FUTURE = "2099-01-01T00:00:00Z"

EXPORT_STUB = '''#!/usr/bin/env python3
import json, os, sys
mode = os.environ.get("STUB_EXPORT", "fresh")
if "--verify" in sys.argv:
    print("loop-export verify: artefact agrees with its sources")
    sys.exit(1 if mode == "verify-fail" else 0)
if mode == "export-fail":
    print("FAIL stub ledger source missing — nothing was written",
          file=sys.stderr)
    sys.exit(2)
if mode == "nodrift":
    sys.exit(0)  # leaves the checked-out artefact exactly as origin/main has it
with open(os.path.join("wow-site", "data", "loop.json"), "w",
          encoding="utf-8") as fh:
    fh.write(json.dumps({"generated_at": os.environ.get("STUB_STAMP",
                                                        "2099-01-01T00:00:00Z"),
                         "sha256": "stub"}) + "\\n")
print("wrote wow-site/data/loop.json — 63 probes, stub")
'''

GATES_STUB = '''#!/usr/bin/env python3
import os, sys
if os.environ.get("STUB_GATE", "ok") != "ok":
    print("FAIL pulse-page an artefact younger than 24 hours — refused",
          file=sys.stderr)
    sys.exit(1)
print("PASS pulse-page")
print("PASS — all chat gates green")
'''

PREFLIGHT_STUB = '''#!/usr/bin/env python3
import os, sys
if os.environ.get("STUB_PREFLIGHT", "ok") != "ok":
    print("REFUSED body: no Skill-use line", file=sys.stderr)
    sys.exit(1)
print("pass")
'''

GH_STUB = '''#!/usr/bin/env python3
import json, os, sys
from pathlib import Path
args = sys.argv[1:]
log = os.environ.get("GH_LOG")
if log:
    with open(log, "a", encoding="utf-8") as fh:
        fh.write(json.dumps(args) + "\\n")
if args[:2] == ["pr", "list"]:
    print(os.environ.get("STUB_PRS", "[]"))
    sys.exit(0)
if args[:2] == ["pr", "create"]:
    body = args[args.index("--body-file") + 1]
    copy = os.environ.get("GH_BODY_COPY")
    if copy:
        with open(copy, "w", encoding="utf-8") as fh:
            fh.write(Path(body).read_text(encoding="utf-8"))
    print("https://github.com/fake/repo/pull/99")
    sys.exit(0)
sys.exit(0)
'''

BRANCH_RE = re.compile(r"lane/repair-pulse-\d{8}T\d{6}Z")


def run(argv, cwd=None, env=None, timeout=60):
    return subprocess.run(argv, cwd=(str(cwd) if cwd is not None else None),
                          env=env, text=True, capture_output=True,
                          timeout=timeout)


def iso_z(ts: datetime) -> str:
    return ts.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


class Fixture(unittest.TestCase):
    """A fixture repo per test: bare origin, dirty clone on a side branch."""

    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory(
            prefix="loop-refresh-test.",
            dir=os.environ.get("TMPDIR", None))
        self.tmp = Path(self._tmp.name)
        (self.tmp / "bin").mkdir()
        gh = self.tmp / "bin" / "gh"
        gh.write_text(GH_STUB, encoding="utf-8")
        gh.chmod(0o755)

    def tearDown(self):
        self._tmp.cleanup()

    def make_repo(self, age_hours: float, kill_switch: bool = False):
        """Bare origin with main (artefact stamped `age_hours` ago), a clone
        left on feature/untouched holding an uncommitted edit."""
        origin = self.tmp / "origin.git"
        run(["git", "init", "--bare", "--initial-branch=main", str(origin)])
        tree = self.tmp / "tree"
        run(["git", "clone", "--quiet", str(origin), str(tree)])
        stamp = iso_z(datetime.now(timezone.utc) - timedelta(hours=age_hours))
        (tree / "wow-site" / "data").mkdir(parents=True)
        (tree / "wow-site" / "data" / "loop.json").write_text(
            json.dumps({"generated_at": stamp, "sha256": "old"}) + "\n",
            encoding="utf-8")
        (tree / "testing").mkdir()
        for name, body in (("loop_export.py", EXPORT_STUB),
                           ("site_gates.py", GATES_STUB),
                           ("pr_preflight.py", PREFLIGHT_STUB)):
            (tree / "testing" / name).write_text(body, encoding="utf-8")
        # the real runner, so the adapter test drives adapter -> runner -> stubs
        (tree / "wow-sync" / "schedule").mkdir(parents=True, exist_ok=True)
        shutil.copyfile(RUNNER, tree / "wow-sync" / "schedule" /
                        "loop_refresh.py")
        if kill_switch:
            (tree / "docs" / "qa" / "autonomy").mkdir(parents=True)
            (tree / "docs" / "qa" / "autonomy" / "KILL-SWITCH").write_text(
                "halted\n", encoding="utf-8")
        run(["git", "config", "user.name", "Fixture Bot"], cwd=tree)
        run(["git", "config", "user.email", "fixture@example.invalid"], cwd=tree)
        run(["git", "config", "commit.gpgsign", "false"], cwd=tree)
        run(["git", "config", "core.hooksPath", ""], cwd=tree)
        run(["git", "add", "-A"], cwd=tree)
        run(["git", "commit", "-q", "-m", "seed main"], cwd=tree)
        run(["git", "push", "--quiet", "origin", "main"], cwd=tree)
        run(["git", "checkout", "-q", "-b", "feature/untouched"], cwd=tree)
        (tree / "notes.txt").write_text("uncommitted work\n", encoding="utf-8")
        self.stamp = stamp
        return tree, origin

    def origin_refs(self, origin):
        done = run(["git", "--git-dir", str(origin), "for-each-ref",
                    "--format=%(refname:short)", "refs/heads/"])
        return done.stdout.split()

    def gh_calls(self, *prefix):
        """Recorded stub-`gh` invocations whose argv starts with `prefix`."""
        log = self.tmp / "gh.log"
        if not log.exists():
            return []
        return [json.loads(line) for line in log.read_text().splitlines()
                if json.loads(line)[:len(prefix)] == list(prefix)]

    def tick(self, tree, origin=None, extra=(), prs="[]", stub_env=None,
             receipts=None, latch_exists=False, scratch=None):
        env = dict(os.environ)
        env["PATH"] = f"{self.tmp / 'bin'}{os.pathsep}{env['PATH']}"
        env["GH_LOG"] = str(self.tmp / "gh.log")
        env["GH_BODY_COPY"] = str(self.tmp / "pr-body.md")
        env["STUB_PRS"] = prs
        for k, v in (stub_env or {}).items():
            env[k] = v
        scratch = Path(scratch or (self.tmp / "scratch"))
        scratch.mkdir(parents=True, exist_ok=True)
        latch = self.tmp / ("latch-present" if latch_exists else "latch-absent")
        if latch_exists:
            latch.write_text("", encoding="utf-8")
        argv = [sys.executable, str(RUNNER),
                "--repo", str(tree), "--scratch", str(scratch),
                "--receipts", str(receipts or (self.tmp / "receipts")),
                "--latch", str(latch), "--latch-fallback",
                str(self.tmp / "no-such-latch"), "--timeout", "45", *extra]
        done = run(argv, env=env, timeout=120)
        return done


class PureLogicTests(unittest.TestCase):
    """The decision functions, pinned before the plumbing runs anywhere."""

    @classmethod
    def setUpClass(cls):
        sys.path.insert(0, str(SCHEDULE))
        import loop_refresh  # noqa: E402
        cls.lr = loop_refresh

    def test_age_hours_parses_z_stamp(self):
        now = datetime(2026, 1, 2, 0, 0, 0, tzinfo=timezone.utc)
        self.assertAlmostEqual(
            self.lr.age_hours("2026-01-01T00:00:00Z", now), 24.0, places=6)

    def test_age_hours_refuses_naive_stamp(self):
        now = datetime(2026, 1, 2, 0, 0, 0, tzinfo=timezone.utc)
        with self.assertRaises(ValueError):
            self.lr.age_hours("2026-01-01T00:00:00", now)

    def test_branch_name_shape(self):
        ts = datetime(2026, 1, 1, 12, 30, 5, tzinfo=timezone.utc)
        self.assertEqual(self.lr.branch_name(ts),
                         "lane/repair-pulse-20260101T123005Z")

    def test_action_ok_below_due(self):
        self.assertEqual(self.lr.pick_action(6.0, []), "ok")

    def test_action_rebuild_when_due_and_nothing_open(self):
        self.assertEqual(self.lr.pick_action(19.0, []), "rebuild")

    def test_action_pending_while_a_pr_is_open_inside_bound(self):
        now = datetime(2026, 1, 2, 0, 0, tzinfo=timezone.utc)
        prs = [{"number": 7, "createdAt": iso_z(now - timedelta(hours=1))}]
        self.assertEqual(self.lr.pick_action(20.0, prs, now=now), "pending")

    def test_action_rebuild_past_bound_once_pending_pr_is_stale(self):
        now = datetime(2026, 1, 2, 0, 0, tzinfo=timezone.utc)
        prs = [{"number": 7, "createdAt": iso_z(now - timedelta(hours=10))}]
        self.assertEqual(self.lr.pick_action(26.0, prs, now=now), "rebuild")

    def test_action_no_reissue_while_a_fresh_pr_stands(self):
        now = datetime(2026, 1, 2, 0, 0, tzinfo=timezone.utc)
        prs = [{"number": 8, "createdAt": iso_z(now - timedelta(hours=1))},
               {"number": 7, "createdAt": iso_z(now - timedelta(hours=10))}]
        self.assertEqual(self.lr.pick_action(26.0, prs, now=now), "pending")

    def test_unparsable_created_stamp_counts_as_stale(self):
        now = datetime(2026, 1, 2, 0, 0, tzinfo=timezone.utc)
        self.assertTrue(self.lr.pr_is_older_than({"createdAt": "nonsense"},
                                                 6.0, now))
        self.assertFalse(self.lr.pr_is_older_than(
            {"createdAt": iso_z(now - timedelta(hours=1))}, 6.0, now))

    def test_body_skill_use_is_one_physical_line(self):
        body = self.lr.pr_body("old", "new", 20.0, "0" * 40,
                               ["python3 testing/loop_export.py — wrote …"])
        lines = [ln for ln in body.splitlines() if ln.startswith("Skill-use:")]
        self.assertEqual(len(lines), 1,
                         "process_watchdog parses the body line by line; a "
                         "wrapped Skill-use line truncates to absence")
        self.assertTrue(lines[0].startswith("Skill-use: not-applicable — "))
        self.assertGreaterEqual(len(lines[0]), len("Skill-use: not-applicable — x" * 2))

    def test_body_names_the_mechanism_and_the_card(self):
        body = self.lr.pr_body("2026-12-10T00:00:00Z", "2026-12-11T00:00:00Z",
                               26.0, "a" * 40, ["python3 x — PASS"])
        for needle in ("wow-site/data/loop.json", "lane/repair-pulse-*",
                       "#345", "t_1bda0fc0", "2026-12-10T00:00:00Z",
                       "2026-12-11T00:00:00Z"):
            self.assertIn(needle, body)
        self.assertNotIn("UI_FENCE", body)


class TickTests(Fixture):

    def test_young_artefact_is_a_quiet_unchanged_tick(self):
        tree, origin = self.make_repo(age_hours=6)
        done = self.tick(tree)
        self.assertEqual(done.returncode, 0, done.stdout + done.stderr)
        self.assertIn("unchanged", done.stdout)
        self.assertEqual(self.origin_refs(origin), ["main"])
        receipts = (self.tmp / "receipts" / "receipts.jsonl")
        self.assertEqual(receipts.read_text().count("\n"), 1)

    def test_stale_artefact_pushes_a_pulse_branch_and_opens_a_pr(self):
        tree, origin = self.make_repo(age_hours=26)
        before_feature = run(["git", "rev-parse", "HEAD"],
                             cwd=tree).stdout.strip()
        done = self.tick(tree)
        self.assertEqual(done.returncode, 0, done.stdout + done.stderr)
        self.assertIn("rebuilt", done.stdout)
        self.assertIn("pr=https://github.com/fake/repo/pull/99", done.stdout)
        branches = [r for r in self.origin_refs(origin) if r != "main"]
        self.assertEqual(len(branches), 1, self.origin_refs(origin))
        self.assertRegex(branches[0], BRANCH_RE)
        # the commit's parent is origin/main — never the held branch
        main_sha = run(["git", "--git-dir", str(origin), "rev-parse",
                        "main"]).stdout.strip()
        parent = run(["git", "--git-dir", str(origin), "rev-parse",
                      f"{branches[0]}^"]).stdout.strip()
        self.assertEqual(parent, main_sha)
        # the shared checkout is exactly as found
        after_feature = run(["git", "rev-parse", "HEAD"],
                            cwd=tree).stdout.strip()
        self.assertEqual(after_feature, before_feature)
        self.assertEqual(run(["git", "branch", "--show-current"],
                             cwd=tree).stdout.strip(), "feature/untouched")
        self.assertIn("uncommitted", (tree / "notes.txt").read_text())
        # no local debris: the ref went once the remote took it
        self.assertEqual(run(["git", "rev-parse", "--verify", branches[0]],
                             cwd=tree).returncode, 128)
        body = (self.tmp / "pr-body.md").read_text(encoding="utf-8")
        self.assertIn("Skill-use:", body)
        self.assertIn(self.stamp, body)

    def test_checkout_branch_survives_even_a_full_tick(self):
        """#345's headline: the old script committed on feature/untouched."""
        tree, origin = self.make_repo(age_hours=26)
        head_before = run(["git", "rev-parse", "HEAD"], cwd=tree).stdout
        self.tick(tree)
        self.assertEqual(run(["git", "rev-parse", "HEAD"],
                             cwd=tree).stdout, head_before)
        log = run(["git", "log", "--format=%s", "-3"], cwd=tree).stdout
        self.assertNotIn("rebuild the loop artefact", log)

    def test_export_refusal_names_itself_and_pushes_nothing(self):
        tree, origin = self.make_repo(age_hours=26)
        done = self.tick(tree, stub_env={"STUB_EXPORT": "export-fail"})
        self.assertEqual(done.returncode, 1, done.stdout + done.stderr)
        self.assertIn("export refused", done.stdout)
        self.assertEqual(self.origin_refs(origin), ["main"])
        self.assertFalse(self.gh_calls("pr", "create"))

    def test_verify_refusal_pushes_nothing(self):
        tree, origin = self.make_repo(age_hours=26)
        done = self.tick(tree, stub_env={"STUB_EXPORT": "verify-fail"})
        self.assertEqual(done.returncode, 1, done.stdout + done.stderr)
        self.assertIn("verify refused", done.stdout)
        self.assertEqual(self.origin_refs(origin), ["main"])

    def test_gate_refusal_names_pulse_page_and_pushes_nothing(self):
        tree, origin = self.make_repo(age_hours=26)
        done = self.tick(tree, stub_env={"STUB_GATE": "fail"})
        self.assertEqual(done.returncode, 1, done.stdout + done.stderr)
        self.assertIn("pulse-page refused at the new bytes", done.stdout)
        self.assertEqual(self.origin_refs(origin), ["main"])

    def test_no_drift_exits_zero_without_a_push(self):
        tree, origin = self.make_repo(age_hours=26)
        done = self.tick(tree, stub_env={"STUB_EXPORT": "nodrift"})
        self.assertEqual(done.returncode, 0, done.stdout + done.stderr)
        self.assertIn("no-drift", done.stdout)
        self.assertEqual(self.origin_refs(origin), ["main"])

    def test_pending_pr_inside_bound_suppresses_a_second_pr(self):
        tree, origin = self.make_repo(age_hours=20)
        prs = json.dumps([{"number": 7, "headRefName":
                           "lane/repair-pulse-20260101T000000Z",
                           "createdAt": iso_z(datetime.now(timezone.utc)
                                              - timedelta(hours=1))}])
        done = self.tick(tree, prs=prs)
        self.assertEqual(done.returncode, 0, done.stdout + done.stderr)
        self.assertIn("pending", done.stdout)
        self.assertIn("prs=#7", done.stdout)
        self.assertEqual(self.origin_refs(origin), ["main"])

    def test_past_bound_a_stale_pulse_pr_is_superseded_and_closed(self):
        tree, origin = self.make_repo(age_hours=26)
        prs = json.dumps([{"number": 7, "headRefName":
                           "lane/repair-pulse-20260101T000000Z",
                           "createdAt": iso_z(datetime.now(timezone.utc)
                                              - timedelta(hours=10))}])
        done = self.tick(tree, prs=prs)
        self.assertEqual(done.returncode, 0, done.stdout + done.stderr)
        self.assertIn("superseded=1", done.stdout)
        log = (self.tmp / "gh.log").read_text(encoding="utf-8")
        self.assertIn('"pr", "close", "7"', log)
        self.assertNotEqual(self.origin_refs(origin), ["main"])

    def test_non_pulse_prs_never_hold_the_tick(self):
        tree, origin = self.make_repo(age_hours=26)
        prs = json.dumps([{"number": 3, "headRefName": "lane/repair-drop-zone",
                           "createdAt": iso_z(datetime.now(timezone.utc))}])
        done = self.tick(tree, prs=prs)
        self.assertEqual(done.returncode, 0, done.stdout + done.stderr)
        self.assertIn("rebuilt", done.stdout)

    def test_repo_kill_switch_halts_before_any_rebuild(self):
        tree, origin = self.make_repo(age_hours=26, kill_switch=True)
        done = self.tick(tree)
        self.assertEqual(done.returncode, 1, done.stdout + done.stderr)
        self.assertIn("HALTED", done.stdout)
        self.assertIn("KILL-SWITCH", done.stdout)
        self.assertEqual(self.origin_refs(origin), ["main"])
        self.assertFalse((self.tmp / "gh.log").exists())

    def test_host_latch_halts_too(self):
        tree, origin = self.make_repo(age_hours=26)
        done = self.tick(tree, latch_exists=True)
        self.assertEqual(done.returncode, 1, done.stdout + done.stderr)
        self.assertIn("HALTED", done.stdout)
        self.assertEqual(self.origin_refs(origin), ["main"])

    def test_dry_run_commits_locally_on_main_base_without_pushing(self):
        tree, origin = self.make_repo(age_hours=26)
        done = self.tick(tree, extra=("--dry-run",))
        self.assertEqual(done.returncode, 0, done.stdout + done.stderr)
        self.assertIn("dry-run", done.stdout)
        branch = re.search(BRANCH_RE.pattern, done.stdout)
        self.assertIsNotNone(branch, done.stdout)
        self.assertEqual(self.origin_refs(origin), ["main"])
        main_sha = run(["git", "rev-parse", "origin/main"],
                       cwd=tree).stdout.strip()
        parent = run(["git", "rev-parse", f"{branch.group(0)}^"],
                     cwd=tree).stdout.strip()
        self.assertEqual(parent, main_sha)

    def test_missing_repo_is_a_named_cannot_operate(self):
        tree, _ = self.make_repo(age_hours=6)
        done = run([sys.executable, str(RUNNER),
                    "--repo", str(self.tmp / "nowhere"),
                    "--scratch", str(self.tmp / "scratch"),
                    "--receipts", str(self.tmp / "receipts"),
                    "--latch", str(self.tmp / "no-latch-a"),
                    "--latch-fallback", str(self.tmp / "no-latch-b")],
                   timeout=60)
        self.assertEqual(done.returncode, 2, done.stdout + done.stderr)
        self.assertIn("no git repo", done.stdout)

    def test_lock_held_is_quiet_success_not_a_failure(self):
        tree, origin = self.make_repo(age_hours=26)
        scratch = self.tmp / "scratch"
        scratch.mkdir(parents=True, exist_ok=True)
        lock = open(scratch / "notthott-loop-refresh.lock", "w")
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        try:
            done = self.tick(tree, scratch=scratch)
        finally:
            fcntl.flock(lock, fcntl.LOCK_UN)
            lock.close()
        self.assertEqual(done.returncode, 0, done.stdout + done.stderr)
        self.assertIn("lock-held", done.stdout)
        self.assertEqual(self.origin_refs(origin), ["main"])

    def test_force_rebuilds_a_young_artefact(self):
        tree, origin = self.make_repo(age_hours=6)
        done = self.tick(tree, extra=("--force",))
        self.assertEqual(done.returncode, 0, done.stdout + done.stderr)
        self.assertIn("rebuilt", done.stdout)
        self.assertNotEqual(self.origin_refs(origin), ["main"])

    def test_receipt_line_records_the_final_status(self):
        tree, _ = self.make_repo(age_hours=26)
        self.tick(tree)
        lines = (self.tmp / "receipts" / "receipts.jsonl").read_text(
            encoding="utf-8").strip().splitlines()
        self.assertEqual(len(lines), 1)
        self.assertRegex(
            lines[0],
            r"^loop-refresh: \d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z rebuilt "
            r"branch=lane/repair-pulse-\d{8}T\d{6}Z "
            r"pr=https://github.com/fake/repo/pull/99 at=")


class AdapterTests(Fixture):
    """The installed cron adapter: bare exec, no policy, exits pass through."""

    ADAPTER = SCHEDULE / "notthott-loop-refresh.sh"

    def test_adapter_source_exists_and_names_the_runner(self):
        text = self.ADAPTER.read_text(encoding="utf-8")
        self.assertIn("loop_refresh.py", text)
        self.assertIn("no fences", text)  # the corrected history, #345
        self.assertIn("lane/repair-pulse-*", text)  # it opens PRs now

    def test_adapter_forwards_exit_codes(self):
        tree, _ = self.make_repo(age_hours=6)
        env = dict(os.environ, NOTTHOTT_REPO=str(tree),
                   LOOP_REFRESH_SCRATCH=str(self.tmp / "adapter-scratch"),
                   PATH=f"{self.tmp / 'bin'}{os.pathsep}{os.environ['PATH']}",
                   STUB_PRS="[]")
        done = run(["bash", str(self.ADAPTER),
                    "--scratch", str(self.tmp / "scratch"),
                    "--receipts", str(self.tmp / "receipts"),
                    "--latch", str(self.tmp / "no-latch-a"),
                    "--latch-fallback", str(self.tmp / "no-latch-b")],
                   env=env, timeout=120)
        self.assertEqual(done.returncode, 0, done.stdout + done.stderr)
        self.assertIn("unchanged", done.stdout)
        # and it wrote only into the fixture, never the real ~/.hermes
        self.assertEqual(self.origin_refs(self.tmp / "origin.git"), ["main"])

    def test_adapter_without_repo_is_a_named_two(self):
        env = dict(os.environ, NOTTHOTT_REPO=str(self.tmp / "gone"))
        done = run(["bash", str(self.ADAPTER)], env=env, timeout=30)
        self.assertEqual(done.returncode, 2, done.stdout + done.stderr)
        self.assertIn("no git repo", done.stderr + done.stdout)

    def test_adapter_runs_origin_main_not_the_held_branch(self):
        """#345, applied to the adapter: the tick must not inherit the shared
        checkout's branch. Seed origin/main with the artefact, then delete the
        runner from the checked-out branch — an adapter that execs the
        checkout's copy would exit 2; this one takes origin/main."""
        tree, origin = self.make_repo(age_hours=6)
        (tree / "wow-sync" / "schedule" / "loop_refresh.py").unlink()
        done = run(["bash", str(self.ADAPTER),
                    "--scratch", str(self.tmp / "scratch"),
                    "--receipts", str(self.tmp / "receipts"),
                    "--latch", str(self.tmp / "no-latch-a"),
                    "--latch-fallback", str(self.tmp / "no-latch-b")],
                   env=dict(os.environ, NOTTHOTT_REPO=str(tree),
                            LOOP_REFRESH_SCRATCH=str(self.tmp / "adapter-scratch"),
                            PATH=f"{self.tmp / 'bin'}{os.pathsep}{os.environ['PATH']}",
                            STUB_PRS="[]"),
                   timeout=120)
        self.assertEqual(done.returncode, 0, done.stdout + done.stderr)
        self.assertIn("unchanged", done.stdout)


class SuiteIntegrity(unittest.TestCase):
    def test_the_suite_actually_runs_its_minimum(self):
        n = len(getattr(SuiteIntegrity, "__test__", []) or [])
        loader_suite = unittest.defaultTestLoader.loadTestsFromModule(
            sys.modules[__name__])
        total = loader_suite.countTestCases()
        self.assertGreaterEqual(total, MINIMUM_TESTS,
                                "a suite that shrinks silently tests nothing")


if __name__ == "__main__":
    unittest.main(verbosity=2)
