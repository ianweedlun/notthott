#!/usr/bin/env python3
"""Self-test for the hardened deploy lane (t_ab95f30c).

Run: python3 testing/deploy_lane_gate.py --self-test

The lane is exercised with a fake `git`/runner against temporary directories:
no shared checkout, no live serve unit, no network. It covers the preflight
pin/dirty/target rules, exact-head assertions, the stamp fields and read-back,
gate order (cold -> page -> real -> market, with the #709 conditional),
red-gate no-swap, and stamp-mismatch rollback.
"""
from __future__ import annotations

import importlib.util
import json
import pathlib
import shutil
import sqlite3
import sys
import tempfile

ROOT = pathlib.Path(__file__).resolve().parents[1]
DEPLOY = ROOT / "site" / "serve" / "deploy_bleeding_edge.py"


def load_deploy():
    spec = importlib.util.spec_from_file_location("deploy_bleeding_edge", DEPLOY)
    assert spec and spec.loader
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


mod = load_deploy()

MAIN = "a" * 40
OTHER = "b" * 40
OLD = "c" * 40
LANE_BLOB = "d" * 40
OWN_BLOB = "d" * 40
BUILD = "1.60.1.71427-test"


class FakeRunner:
    """Canned git/runner. Records every command; failures raise Refuse."""

    def __init__(self, *, target=MAIN, status="", tracked="", lane_blob=LANE_BLOB,
                 own_blob=OWN_BLOB, gate_fail=(), mutate_on_ask=False,
                 build_build=BUILD, head_after_checkout=None,
                 cold_mismatch=None, resolvable=()):
        self.calls = []
        self.main = MAIN
        self.target = target
        self.status = status
        self.tracked = tracked
        self.lane_blob = lane_blob
        self.own_blob = own_blob
        self.gate_fail = set(gate_fail)
        self.mutate_on_ask = mutate_on_ask
        self.build_build = build_build
        self.head_after_checkout = head_after_checkout
        self.cold_mismatch = set(cold_mismatch or ())
        self.resolvable = set(resolvable) or {MAIN, self.target}
        self.heads = {}

    def __call__(self, cmd, cwd=None, env=None):
        cmd = [str(x) for x in cmd]
        cwd = str(cwd or mod.REPO)
        self.calls.append((cmd, cwd))
        if cmd and cmd[0] == "git":
            return self._git(cmd[1:], cwd)
        return self._other(cmd)

    def _git(self, args, cwd):
        if args[:1] == ["fetch"]:
            return ""
        if args[:2] == ["rev-parse", "origin/main"]:
            return self.main + "\n"
        if args[:2] == ["rev-parse", "--verify"]:
            spec = args[-1]
            sha = spec[:-len("^{commit}")] if spec.endswith("^{commit}") else spec
            return (sha + "\n") if sha in self.resolvable else ""
        if args[:2] == ["rev-parse", "HEAD"]:
            return self.heads.get(cwd, self.main) + "\n"
        if args and args[0] == "rev-parse" and len(args) > 1:
            spec = args[1]
            if spec.startswith("HEAD:"):
                rel = spec[5:]
                if rel in self.cold_mismatch:
                    return "f" * 40 + "\n"
                return "b" * 40 + "\n"
            if spec.startswith("origin/main:"):
                rel = spec[len("origin/main:"):]
                if rel == mod.LANE_REL:
                    return self.lane_blob + "\n"
                return "b" * 40 + "\n"
            return ""
        if args[:1] == ["hash-object"]:
            return self.own_blob + "\n"
        if args[:2] == ["checkout", "--detach"]:
            sha = args[2]
            if self.head_after_checkout is not None and cwd == str(mod.REPO):
                self.heads[cwd] = self.head_after_checkout
            else:
                self.heads[cwd] = sha
            return ""
        if args[:2] == ["worktree", "add"]:
            # add --detach <path> <rev>
            path, rev = args[2], args[3]
            pathlib.Path(path).mkdir(parents=True, exist_ok=True)
            self.heads[path] = rev
            return ""
        if args[:2] == ["worktree", "remove"]:
            shutil.rmtree(args[2], ignore_errors=True)
            return ""
        if args[:2] == ["status", "--porcelain"]:
            if "--untracked-files=no" in args:
                return self.tracked
            return self.status
        return ""

    def _other(self, cmd):
        joined = " ".join(cmd)
        if cmd[0] == "cargo":
            return ""
        if "wow_read_build.py" in joined:
            path = mod.READ_MODEL
            path.parent.mkdir(parents=True, exist_ok=True)
            conn = sqlite3.connect(str(path))
            try:
                conn.execute("create table if not exists read_model_meta"
                             "(key text, value text)")
                conn.execute("insert or replace into read_model_meta values('build', ?)",
                             (self.build_build,))
                conn.commit()
            finally:
                conn.close()
            return ""
        if cmd[0] == str(mod.RENDERER) or (
                len(cmd) > 1 and cmd[0].endswith("notthott-site")):
            out = None
            for i, arg in enumerate(cmd):
                if arg == "--out":
                    out = cmd[i + 1]
            if out:
                pathlib.Path(out).mkdir(parents=True, exist_ok=True)
                (pathlib.Path(out) / "index.html").write_text(
                    "<html>{} {}</html>".format(mod.BUILD, cmd[0]))
            return ""
        if "testing/make_fixture_golden.py" in joined:
            if "cold" in self.gate_fail:
                raise mod.Refuse("fixture gate failed")
            return ""
        if "testing/market_page_gate.py" in joined:
            if "market" in self.gate_fail:
                raise mod.Refuse("market gate failed")
            return ""
        if "testing/real_model_gate.py" in joined:
            if "real" in self.gate_fail:
                raise mod.Refuse("real gate failed")
            return ""
        if "testing/page_gate.py" in joined:
            if "page" in self.gate_fail:
                raise mod.Refuse("page gate failed")
            return ""
        if "ask_live_smoke.py" in joined:
            if self.mutate_on_ask:
                stamp = json.loads(mod.STAMP.read_text())
                stamp["sha"] = "f" * 40
                mod.STAMP.write_text(json.dumps(stamp, sort_keys=True) + "\n")
            return ""
        if "zone_live_smoke.py" in joined:
            return ""
        if cmd[0] == "systemctl":
            return ""
        if cmd[0] == "curl":
            return "<html>{}</html>\n200".format(mod.BUILD)
        return ""


class Env:
    def __init__(self, tmp: pathlib.Path, *, market=True, page709=True,
                 **runner_kw):
        self.tmp = tmp
        mod.REPO = tmp / "repo"
        mod.DIST = mod.REPO / "site" / "dist"
        mod.CACHE = tmp / "cache"
        mod.LANE_TREE = mod.CACHE / "lane"
        mod.CANDIDATE = mod.CACHE / "candidate"
        mod.STAGING = mod.CACHE / "candidate.staging"
        mod.PREVIOUS = mod.CACHE / "previous"
        mod.STAMP = mod.CACHE / "served.json"
        mod.LOCK = mod.CACHE / "deploy.lock"
        mod.CARGO_TARGET = mod.CACHE / "cargo-target"
        mod.READ_MODEL = (mod.REPO / "wow-sync/databases/recipes/wow-forever-db"
                          / "wow_read.db")
        mod.REPORT = mod.REPO / "wow-sync/router/data/asset-renders.json"
        mod.PUBLISHED_REPORT = (mod.REPO / "wow-sync/router/data"
                               / "asset-renders.published.json")
        mod.MARKET_BOOK = mod.REPO / "data/market/us-house-111"
        mod.TABLES = (mod.REPO / "wow-sync/databases/polestar/data/sources"
                      / "client-tables/1.60.1.71427")
        mod.SKILL_LINE = mod.TABLES / "SkillLine.csv"
        mod.ICONS = mod.TABLES / "icons"
        mod.RENDERER = mod.CARGO_TARGET / "release/notthott-site"
        mod.BUILD = BUILD
        mod.FRONT_DOOR = "http://127.0.0.1:8765"

        mod.DIST.mkdir(parents=True)
        (mod.DIST / "index.html").write_text("OLD")
        mod.CANDIDATE.mkdir(parents=True)
        (mod.CANDIDATE / "index.html").write_text("NEW")
        # A previous successful deploy: old tree/stamp, same lane/version.
        mod.write_stamp({
            "sha": OLD, "lane_version": LANE_BLOB, "target_class": "main",
            "read_model_build": BUILD, "rendered_at": "2026-12-19T00:00:00Z",
            "dist": str(mod.DIST),
        })
        (mod.LANE_TREE / "testing").mkdir(parents=True)
        (mod.LANE_TREE / "testing/page_gate.py").write_text(
            "render-absence-and-figure" if page709 else "# older page gate")
        if market:
            mod.MARKET_BOOK.mkdir(parents=True)
        self.runner = FakeRunner(**runner_kw)
        self.runner.heads[str(mod.LANE_TREE)] = MAIN
        self.runner.heads[str(mod.REPO)] = OLD
        mod.run = self.runner

    def commands(self, needle):
        return [cmd for cmd, _ in self.runner.calls if needle in " ".join(cmd)]


def check(name, fn):
    try:
        fn()
    except Exception as exc:  # noqa: BLE001 - self-test reports by name
        print(f"FAIL {name}: {exc}")
        return False
    print(f"ok {name}")
    return True


def expect_refuse(fn, label):
    try:
        fn()
    except mod.Refuse:
        return
    raise AssertionError(f"{label}: expected Refuse")


def expect(cond, label):
    if not cond:
        raise AssertionError(label)


def main():
    results = []

    def stamp_fields():
        with tempfile.TemporaryDirectory() as td:
            Env(pathlib.Path(td), page709=False)
            p = mod.stamp_payload(MAIN, "main", LANE_BLOB, BUILD)
            expect(p["sha"] == MAIN, "sha")
            expect(p["lane_version"] == LANE_BLOB, "lane_version")
            expect(p["target_class"] == "main", "target_class")
            expect(p["read_model_build"] == BUILD, "read_model_build")
            expect("rendered_at" in p and p["dist"] == str(mod.DIST),
                   "rendered_at/dist")

    def stamp_accept():
        with tempfile.TemporaryDirectory() as td:
            Env(pathlib.Path(td), page709=False)
            mod.write_stamp(mod.stamp_payload(MAIN, "pr-head", LANE_BLOB, BUILD))
            mod.assert_stamp(MAIN, "pr-head", LANE_BLOB, BUILD)

    def stamp_bad_sha():
        with tempfile.TemporaryDirectory() as td:
            Env(pathlib.Path(td), page709=False)
            mod.write_stamp(mod.stamp_payload(OTHER, "main", LANE_BLOB, BUILD))
            expect_refuse(lambda: mod.assert_stamp(MAIN, "main", LANE_BLOB, BUILD),
                          "stamp sha")

    def stamp_bad_lane():
        with tempfile.TemporaryDirectory() as td:
            Env(pathlib.Path(td), page709=False)
            mod.write_stamp(mod.stamp_payload(MAIN, "main", "f" * 40, BUILD))
            expect_refuse(lambda: mod.assert_stamp(MAIN, "main", LANE_BLOB, BUILD),
                          "stamp lane")

    def stamp_bad_class():
        with tempfile.TemporaryDirectory() as td:
            Env(pathlib.Path(td), page709=False)
            mod.write_stamp(mod.stamp_payload(MAIN, "pr-head", LANE_BLOB, BUILD))
            expect_refuse(lambda: mod.assert_stamp(MAIN, "main", LANE_BLOB, BUILD),
                          "stamp target class")

    def stamp_bad_build():
        with tempfile.TemporaryDirectory() as td:
            Env(pathlib.Path(td), page709=False)
            mod.write_stamp(mod.stamp_payload(MAIN, "main", LANE_BLOB, "old-build"))
            expect_refuse(lambda: mod.assert_stamp(MAIN, "main", LANE_BLOB, BUILD),
                          "stamp build")

    def stamp_missing():
        with tempfile.TemporaryDirectory() as td:
            Env(pathlib.Path(td), page709=False)
            mod.STAMP.unlink()
            expect_refuse(lambda: mod.assert_stamp(MAIN, "main", LANE_BLOB, BUILD),
                          "missing stamp")

    def exact_head_ok():
        with tempfile.TemporaryDirectory() as td:
            env = Env(pathlib.Path(td), page709=False)
            env.runner.heads[str(mod.REPO)] = MAIN
            mod.assert_head(MAIN)

    def exact_head_bad():
        with tempfile.TemporaryDirectory() as td:
            Env(pathlib.Path(td), page709=False)
            expect_refuse(lambda: mod.assert_head(OTHER), "head mismatch")

    def dirty_tracked_refuses():
        with tempfile.TemporaryDirectory() as td:
            env = Env(pathlib.Path(td), page709=False,
                      status=" M site/serve/x.py\n")
            rc = mod.deploy()
            expect(rc == 1, "dirty tracked should refuse")
            expect(not env.commands("checkout --detach"), "dirty checkout moved HEAD")
            expect((mod.DIST / "index.html").read_text() == "OLD",
                   "dist changed on dirty")

    def untracked_input_refuses():
        with tempfile.TemporaryDirectory() as td:
            env = Env(pathlib.Path(td), page709=False,
                      status="?? stray/input.rs\n")
            rc = mod.deploy()
            expect(rc == 1, "untracked input should refuse")
            expect(not env.commands("checkout --detach"),
                   "untracked checkout moved HEAD")

    def untracked_allowed_proceeds():
        with tempfile.TemporaryDirectory() as td:
            env = Env(pathlib.Path(td), page709=False,
                      status="?? changelog.d/t_test.md\n?? site/dist/\n")
            rc = mod.deploy()
            expect(rc == 0, "allowed untracked should proceed")
            expect(bool(env.commands("checkout --detach")),
                   "allowed checkout missing")

    def lane_pin_mismatch():
        with tempfile.TemporaryDirectory() as td:
            env = Env(pathlib.Path(td), page709=False, own_blob="9" * 40)
            rc = mod.deploy()
            expect(rc == 1, "lane pin mismatch should refuse")
            expect(not env.commands("checkout --detach"),
                   "pin mismatch moved HEAD")

    def unresolved_sha():
        with tempfile.TemporaryDirectory() as td:
            env = Env(pathlib.Path(td), page709=False)
            rc = mod.deploy("deadbeef" * 5)
            expect(rc == 1, "unresolved sha should refuse")
            expect(not env.commands("checkout --detach"),
                   "unresolved sha checked out")

    def pr_head_allowed():
        with tempfile.TemporaryDirectory() as td:
            env = Env(pathlib.Path(td), page709=False, target=OTHER,
                      resolvable={MAIN, OTHER})
            rc = mod.deploy(OTHER)
            expect(rc == 0, "pr-head deploy should succeed")
            stamp = json.loads(mod.STAMP.read_text())
            expect(stamp["sha"] == OTHER, "pr sha stamp")
            expect(stamp["target_class"] == "pr-head", "pr class stamp")

    def head_mismatch_after_checkout():
        with tempfile.TemporaryDirectory() as td:
            env = Env(pathlib.Path(td), page709=False,
                      head_after_checkout=OLD)
            rc = mod.deploy()
            expect(rc == 1, "head mismatch should refuse")
            expect(not env.commands("cargo build"), "head mismatch built")
            expect(not env.commands("notthott-site"), "head mismatch rendered")

    def cold_gate_pinned():
        with tempfile.TemporaryDirectory() as td:
            env = Env(pathlib.Path(td), page709=False,
                      cold_mismatch={"testing/item_page_gate.py"})
            rc = mod.deploy()
            expect(rc == 1, "cold gate pin mismatch should refuse")
            expect(not env.commands("cargo build"),
                   "cold pin mismatch built")
            expect(not env.commands("notthott-site"),
                   "cold pin mismatch rendered")

    def red_real_gate_no_swap():
        with tempfile.TemporaryDirectory() as td:
            env = Env(pathlib.Path(td), page709=False, gate_fail={"real"})
            rc = mod.deploy()
            expect(rc == 1, "red real gate should refuse")
            expect((mod.DIST / "index.html").read_text() == "OLD",
                   "red gate swapped dist")
            expect(json.loads(mod.STAMP.read_text())["sha"] == OLD,
                   "red gate moved stamp")
            expect(not mod.PREVIOUS.exists(), "red gate left a previous tree")
            expect(not env.commands("systemctl --user restart"),
                   "red gate restarted serve")
            expect(env.runner.heads.get(str(mod.REPO)) == OLD,
                   "red gate left the shared checkout at the target")

    def red_market_gate_no_swap():
        with tempfile.TemporaryDirectory() as td:
            env = Env(pathlib.Path(td), page709=False, gate_fail={"market"})
            rc = mod.deploy()
            expect(rc == 1, "red market gate should refuse")
            expect((mod.DIST / "index.html").read_text() == "OLD",
                   "red market swapped dist")
            expect(json.loads(mod.STAMP.read_text())["sha"] == OLD,
                   "red market moved stamp")

    def swap_stamp_fields_and_readback():
        with tempfile.TemporaryDirectory() as td:
            env = Env(pathlib.Path(td), page709=False)
            rc = mod.deploy()
            expect(rc == 0, "success deploy")
            stamp = json.loads(mod.STAMP.read_text())
            expect(stamp["sha"] == MAIN, "landed sha")
            expect(stamp["lane_version"] == LANE_BLOB, "landed lane version")
            expect(stamp["target_class"] == "main", "landed class")
            expect(stamp["read_model_build"] == BUILD, "landed build")
            expect(BUILD in (mod.DIST / "index.html").read_text(),
                   "served candidate not swapped")
            expect((mod.PREVIOUS / "index.html").read_text() == "OLD",
                   "previous tree not preserved")

    def swap_stamp_mismatch_restores():
        with tempfile.TemporaryDirectory() as td:
            env = Env(pathlib.Path(td), page709=False)
            original = mod.stamp_payload

            def wrong(*a, **k):
                p = original(*a, **k)
                p["lane_version"] = "bad" * 12
                return p

            mod.stamp_payload = wrong
            try:
                rc = mod.deploy()
            finally:
                mod.stamp_payload = original
            expect(rc == 1, "stamp mismatch should refuse")
            expect((mod.DIST / "index.html").read_text() == "OLD",
                   "stamp mismatch did not restore dist")
            expect(json.loads(mod.STAMP.read_text())["sha"] == OLD,
                   "stamp mismatch did not restore stamp")
            expect(not env.commands("systemctl --user restart"),
                   "stamp mismatch restarted serve")
            expect(env.runner.heads.get(str(mod.REPO)) == OLD,
                   "stamp mismatch left the shared checkout at the target")

    def verify_mutation_rolls_back():
        with tempfile.TemporaryDirectory() as td:
            env = Env(pathlib.Path(td), page709=False, mutate_on_ask=True)
            rc = mod.deploy()
            expect(rc == 1, "live stamp mutation should refuse")
            expect((mod.DIST / "index.html").read_text() == "OLD",
                   "live mutation did not restore dist")
            expect(json.loads(mod.STAMP.read_text())["sha"] == OLD,
                   "live mutation did not restore stamp")
            restarts = env.commands("systemctl --user restart notthott-site")
            expect(len(restarts) >= 2, "expected verify + rollback restarts")

    def verify_stale_before_work():
        with tempfile.TemporaryDirectory() as td:
            env = Env(pathlib.Path(td), page709=False)
            mod.write_stamp(mod.stamp_payload(OTHER, "main", LANE_BLOB, BUILD))
            expect_refuse(lambda: mod.verify_live(MAIN, "main", LANE_BLOB, BUILD),
                          "stale stamp at verify start")
            expect(not env.commands("systemctl --user restart"),
                   "stale verify restarted serve")

    def rollback_restores_and_restarts():
        with tempfile.TemporaryDirectory() as td:
            env = Env(pathlib.Path(td), page709=False)
            old = json.loads(mod.STAMP.read_text())
            # Current tree is a bad new deploy; previous holds the old tree.
            mod.PREVIOUS.mkdir(parents=True, exist_ok=True)
            (mod.PREVIOUS / "index.html").write_text("OLD")
            (mod.DIST / "index.html").write_text("NEW")
            mod.write_stamp(mod.stamp_payload(MAIN, "main", LANE_BLOB, BUILD))
            mod.rollback(MAIN, old)
            expect((mod.DIST / "index.html").read_text() == "OLD",
                   "rollback did not restore tree")
            expect(json.loads(mod.STAMP.read_text()) == old,
                   "rollback did not restore stamp")
            expect(bool(env.commands("systemctl --user restart notthott-site")),
                   "rollback did not restart serve")

    def gate_order_page709_and_market():
        with tempfile.TemporaryDirectory() as td:
            env = Env(pathlib.Path(td), page709=True, market=True)
            rc = mod.deploy()
            expect(rc == 0, "gate order deploy")
            order = []
            for cmd, _ in env.runner.calls:
                if cmd and cmd[0] == "git":
                    continue
                joined = " ".join(cmd)
                if "testing/make_fixture_golden.py" in joined:
                    order.append("fixture")
                elif "testing/page_gate.py" in joined:
                    order.append("page")
                elif "testing/real_model_gate.py" in joined:
                    order.append("real")
                elif "testing/market_page_gate.py" in joined:
                    order.append("market")
            expect(order[:4] == ["fixture", "page", "real", "market"],
                   f"gate order wrong: {order}")
            real = next(c for c in env.commands("real_model_gate.py")
                        if "--skip-page-gate" in " ".join(c))
            expect("--skip-page-gate" in real, "real gate did not skip page gate")

    def gate_order_page_always_no_market():
        with tempfile.TemporaryDirectory() as td:
            env = Env(pathlib.Path(td), page709=False, market=False)
            rc = mod.deploy()
            expect(rc == 0, "page/no-market deploy")
            order = []
            for cmd, _ in env.runner.calls:
                if cmd and cmd[0] == "git":
                    continue
                joined = " ".join(cmd)
                if "testing/make_fixture_golden.py" in joined:
                    order.append("fixture")
                elif "testing/page_gate.py" in joined:
                    order.append("page")
                elif "testing/real_model_gate.py" in joined:
                    order.append("real")
                elif "testing/market_page_gate.py" in joined:
                    order.append("market")
            expect(order == ["fixture", "page", "real"],
                   f"order wrong: {order}")
            real = env.commands("real_model_gate.py")[0]
            expect("--skip-page-gate" in " ".join(real),
                   "real gate did not skip page gate when the lane ran it")

    def gate_page_report_and_target_copy():
        # PR head: the page gate is the target's own copy, with the report.
        with tempfile.TemporaryDirectory() as td:
            env = Env(pathlib.Path(td), target=OTHER, market=False,
                      resolvable={MAIN, OTHER})
            rc = mod.deploy(OTHER)
            expect(rc == 0, "pr-head deploy")
            page = " ".join(next(c for c in env.commands("testing/page_gate.py")))
            expect("--report" in page, "pr-head page gate did not get the report")
            expect(str(mod.REPO / "testing/page_gate.py") in page,
                   "pr-head page gate did not use the target copy")
        # main: the page gate is the pinned lane copy, with the report.
        with tempfile.TemporaryDirectory() as td:
            env = Env(pathlib.Path(td), market=False)
            rc = mod.deploy()
            expect(rc == 0, "main deploy")
            page = " ".join(next(c for c in env.commands("testing/page_gate.py")))
            expect("--report" in page, "main page gate did not get the report")
            expect(str(mod.LANE_TREE / "testing/page_gate.py") in page,
                   "main page gate did not use the pinned lane copy")

    results.extend([
        check("stamp records sha/lane/target class/build", stamp_fields),
        check("stamp read-back accepts exact fields", stamp_accept),
        check("stamp refuses stale sha", stamp_bad_sha),
        check("stamp refuses stale lane", stamp_bad_lane),
        check("stamp refuses stale target class", stamp_bad_class),
        check("stamp refuses stale build", stamp_bad_build),
        check("stamp refuses missing", stamp_missing),
        check("exact head accepts", exact_head_ok),
        check("exact head refuses mismatch", exact_head_bad),
        check("dirty tracked refuses without checkout", dirty_tracked_refuses),
        check("untracked input refuses without checkout", untracked_input_refuses),
        check("allowed untracked host outputs proceed", untracked_allowed_proceeds),
        check("lane pin mismatch refuses", lane_pin_mismatch),
        check("unresolved --sha refuses", unresolved_sha),
        check("QA pr-head deploys and records pr-head", pr_head_allowed),
        check("exact head enforced after checkout", head_mismatch_after_checkout),
        check("cold gate scripts pinned to origin/main", cold_gate_pinned),
        check("red real gate never swaps", red_real_gate_no_swap),
        check("red market gate never swaps", red_market_gate_no_swap),
        check("swap stamp records exact fields/read-back",
              swap_stamp_fields_and_readback),
        check("stamp mismatch on swap restores tree/stamp",
              swap_stamp_mismatch_restores),
        check("live stamp mutation rolls back and restarts",
              verify_mutation_rolls_back),
        check("verify refuses stale stamp before work", verify_stale_before_work),
        check("rollback restores tree/stamp and restarts",
              rollback_restores_and_restarts),
        check("gate order with #709 + market", gate_order_page709_and_market),
        check("gate order page always + no market", gate_order_page_always_no_market),
        check("page gate gets report and uses the target copy on pr-head",
              gate_page_report_and_target_copy),
    ])

    if not all(results):
        print("DEPLOY_LANE_GATE FAIL")
        return 1
    print("DEPLOY_LANE_GATE OK")
    return 0


if __name__ == "__main__":
    sys.exit(main())