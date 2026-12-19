#!/usr/bin/env python3
"""Self-test for the deploy lane's exact-head/stamp preflight and assertions.

Run: python3 testing/deploy_lane_gate.py --self-test

This tests the pure helper paths in site/serve/deploy_bleeding_edge.py with
fake git/read_stamp seams; it does not touch the shared checkout or the
live serve unit.
"""
from __future__ import annotations

import importlib.util
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parents[1]
DEPLOY = ROOT / "site" / "serve" / "deploy_bleeding_edge.py"


def load_deploy():
    spec = importlib.util.spec_from_file_location("deploy_bleeding_edge", DEPLOY)
    assert spec and spec.loader
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


def check(name, fn):
    try:
        fn()
    except Exception as exc:  # noqa: BLE001 - self-test reports by name
        print(f"FAIL {name}: {exc}")
        return False
    print(f"ok {name}")
    return True


def expect_refuse(mod, fn, label):
    try:
        fn()
    except mod.Refuse:
        return
    raise AssertionError(f"{label}: expected Refuse")


def main():
    mod = load_deploy()
    sha = "a" * 40
    old = "b" * 40
    results = []

    def stamp_ok():
        p = mod.stamp_payload(sha, "main")
        assert p["sha"] == sha
        assert p["lane"] == mod.LANE_VERSION
        assert p["target"] == "main"
        assert p["read_model_build"] == mod.BUILD

    def stamp_accept():
        mod.read_stamp = lambda: {"sha": sha, "lane": mod.LANE_VERSION,
                                 "target": "main"}
        mod.assert_stamp(sha, "main")

    def stamp_bad_sha():
        mod.read_stamp = lambda: {"sha": old, "lane": mod.LANE_VERSION,
                                 "target": "main"}
        expect_refuse(mod, lambda: mod.assert_stamp(sha, "main"), "stamp sha")

    def stamp_bad_lane():
        mod.read_stamp = lambda: {"sha": sha, "lane": "old-lane",
                                 "target": "main"}
        expect_refuse(mod, lambda: mod.assert_stamp(sha, "main"), "stamp lane")

    def stamp_bad_target():
        mod.read_stamp = lambda: {"sha": sha, "lane": mod.LANE_VERSION,
                                 "target": "pr-head"}
        expect_refuse(mod, lambda: mod.assert_stamp(sha, "main"), "stamp target")

    def stamp_missing():
        mod.read_stamp = lambda: None
        expect_refuse(mod, lambda: mod.assert_stamp(sha, "main"), "missing stamp")

    def head_ok():
        calls = []

        def git(*args):
            calls.append(args)
            if args[:2] == ("rev-parse", "HEAD"):
                return sha + "\n"
            return ""

        mod.git = git
        mod.assert_head(sha)

    def head_mismatch():
        calls = []

        def git(*args):
            calls.append(args)
            if args[:2] == ("rev-parse", "HEAD"):
                return old + "\n"
            return ""

        mod.git = git
        expect_refuse(mod, lambda: mod.assert_head(sha), "head mismatch")

    def checkout_dirty():
        calls = []

        def git(*args):
            calls.append(args)
            if args[:3] == ("status", "--porcelain", "--untracked-files=normal"):
                return " M site/serve/deploy_bleeding_edge.py\n"
            if args[:2] == ("checkout", "--detach"):
                calls.append("UNEXPECTED-CHECKOUT")
                return ""
            return ""

        mod.git = git
        expect_refuse(mod, lambda: mod.checkout(sha), "dirty checkout")
        assert "UNEXPECTED-CHECKOUT" not in calls

    def checkout_untracked_bad():
        calls = []

        def git(*args):
            calls.append(args)
            if args[:3] == ("status", "--porcelain", "--untracked-files=normal"):
                return "?? stray/file.txt\n"
            if args[:2] == ("checkout", "--detach"):
                calls.append("UNEXPECTED-CHECKOUT")
                return ""
            return ""

        mod.git = git
        expect_refuse(mod, lambda: mod.checkout(sha), "untracked input")
        assert "UNEXPECTED-CHECKOUT" not in calls

    def checkout_untracked_allowed():
        calls = []

        def git(*args):
            calls.append(args)
            if args[:3] == ("status", "--porcelain", "--untracked-files=normal"):
                return "?? changelog.d/t_ab95f30c-test.md\n"
            if args[:2] == ("checkout", "--detach"):
                return ""
            if args[:2] == ("rev-parse", "HEAD"):
                return sha + "\n"
            return ""

        mod.git = git
        mod.checkout(sha)
        assert any(a[:2] == ("checkout", "--detach") for a in calls)

    def checkout_head_mismatch():
        def git(*args):
            if args[:2] == ("status", "--porcelain"):
                return ""
            if args[:2] == ("checkout", "--detach"):
                return ""
            if args[:2] == ("rev-parse", "HEAD"):
                return old + "\n"
            return ""

        mod.git = git
        expect_refuse(mod, lambda: mod.checkout(sha), "checkout head mismatch")

    def checkout_ok():
        calls = []

        def git(*args):
            calls.append(args)
            if args[:2] == ("status", "--porcelain"):
                return ""
            if args[:2] == ("checkout", "--detach"):
                return ""
            if args[:2] == ("rev-parse", "HEAD"):
                return sha + "\n"
            return ""

        mod.git = git
        mod.checkout(sha)
        assert any(a[:2] == ("checkout", "--detach") for a in calls)

    def verify_live_stale_before_work():
        mod.read_stamp = lambda: {"sha": old, "lane": mod.LANE_VERSION,
                                 "target": "main"}

        def run(*args, **kwargs):
            raise AssertionError("verify_live ran before stamp check")

        mod.run = run
        expect_refuse(mod, lambda: mod.verify_live(sha, "main"),
                      "verify_live stale stamp")

    results.append(check("stamp carries lane/target/build", stamp_ok))
    results.append(check("assert_stamp accepts matching sha/lane/target", stamp_accept))
    results.append(check("assert_stamp refuses stale sha", stamp_bad_sha))
    results.append(check("assert_stamp refuses old lane", stamp_bad_lane))
    results.append(check("assert_stamp refuses wrong target", stamp_bad_target))
    results.append(check("assert_stamp refuses missing stamp", stamp_missing))
    results.append(check("verify_live refuses stale stamp before work",
                         verify_live_stale_before_work))
    results.append(check("assert_head accepts matching HEAD", head_ok))
    results.append(check("assert_head refuses HEAD mismatch", head_mismatch))
    results.append(check("checkout accepts clean checkout at target", checkout_ok))
    results.append(check("checkout refuses untracked input", checkout_untracked_bad))
    results.append(check("checkout allows lane-allowed changelog fragment",
                         checkout_untracked_allowed))
    results.append(check("checkout refuses dirty tracked without checkout", checkout_dirty))
    results.append(check("checkout refuses head mismatch after checkout", checkout_head_mismatch))

    if not all(results):
        print("DEPLOY_LANE_GATE FAIL")
        return 1
    print("DEPLOY_LANE_GATE OK")
    return 0


if __name__ == "__main__":
    sys.exit(main())