#!/usr/bin/env python3
"""Deterministic bleeding-edge redeploy for notthott (no model in the loop).

Woken by notthott-deploy.timer. This is a watchdog: it compares the served
tree's provenance stamp to origin/main and exits silently when they match.
On a landing it builds a candidate from the exact target, gates it in a
fixed order, then swaps. Any failure leaves the previous tree serving and
emits a named REFUSE.

Hardening (t_ab95f30c):

* Preflight fetches origin, resolves the target (origin/main, or `--sha`
  for QA), refuses a target that is not a fetched commit, refuses a normal
  deploy whose target is not origin/main, and refuses a shared checkout
  with tracked changes or untracked inputs outside the lane allowlist
  *before* moving HEAD. Untracked host output never enters a candidate:
  the candidate is a fresh renderer output in the lane cache.
* The lane logic is pinned to origin/main. The running lane script must
  byte-match the lane script at origin/main, and the page/real/market gates
  run from a separate worktree at origin/main (`LANE_TREE`). App code/target
  may be a PR head via `--sha`; the lane script and the gates are not.
* The cold fixture pin runs in a clean worktree of the target with the
  fixture gate scripts asserted byte-identical to origin/main (a PR head
  cannot replace its own gate).
* The stamp records the exact target sha, the lane version (lane-script
  blob at origin/main), the read-model build, and the target class
  (`main` vs `pr-head`). It is written atomically and read back; after
  swap and again after live verify the lane refuses to leave a stamp that
  does not name the target it just served.
* Gate order: cold fixture pin -> page_gate (when the #709 rule is landed
  in the pinned lane) -> real_model_gate (skipping its internal page gate
  when the lane already ran it) -> market gate (only when the target
  carries the pinned book). A red gate never swaps.
* Post-swap live verify restarts the serve unit, runs the /ask/ live smoke
  (bytes/process/stamp), checks `/`, `/about/`, the build chip in the
  served body, and the zone smoke, then re-reads the stamp. Any mismatch
  rolls the tree and stamp back to the previous deploy and restarts the
  serve unit.

No model, no clock in rendered output, no random.
"""

import argparse
import fnmatch
import hashlib
import json
import os
import pathlib
import shutil
import sqlite3
import subprocess
import sys
import tempfile
import time

# NOTTHOTT_REPO lets the shipped script be dogfooded from a worktree against
# the real serving checkout; by default it uses the repo it lives in.
REPO = pathlib.Path(os.environ.get(
    "NOTTHOTT_REPO", str(pathlib.Path(__file__).resolve().parents[2])))
DIST = REPO / "site" / "dist"
CACHE = pathlib.Path.home() / ".hermes" / "cache" / "notthott-deploy"
LANE_TREE = CACHE / "lane"
CANDIDATE = CACHE / "candidate"
STAGING = CACHE / "candidate.staging"
PREVIOUS = CACHE / "previous"
STAMP = CACHE / "served.json"
LOCK = CACHE / "deploy.lock"
CARGO_TARGET = CACHE / "cargo-target"
READ_MODEL = REPO / "wow-sync" / "databases" / "recipes" / "wow-forever-db" / "wow_read.db"
REPORT = REPO / "wow-sync" / "router" / "data" / "asset-renders.json"
PUBLISHED_REPORT = REPO / "wow-sync" / "router" / "data" / "asset-renders.published.json"
MARKET_BOOK = REPO / "data" / "market" / "us-house-111"
TABLES = (REPO / "wow-sync" / "databases" / "polestar" / "data" / "sources"
          / "client-tables" / "1.60.1.71427")
SKILL_LINE = TABLES / "SkillLine.csv"
ICONS = TABLES / "icons"
RENDERER = CARGO_TARGET / "release" / "notthott-site"
BUILD = "1.60.1.71427"
FRONT_DOOR = "http://127.0.0.1:8765"

LANE_REL = "site/serve/deploy_bleeding_edge.py"
# Gate scripts that decide the cold fixture pin. They are lane logic: a PR
# head may change app code, not the gate that judges the cold baseline.
COLD_GATE_SCRIPTS = (
    "testing/make_fixture_golden.py",
    "testing/item_page_gate.py",
    "testing/gates_common.py",
)
# The #709 page-gate rule (figure-plus-absence) marker. When the pinned
# lane carries it, the lane runs page_gate explicitly and asks
# real_model_gate to skip its internal copy; otherwise real_model_gate
# runs page_gate itself (the older rule set). Either way a page gate runs.
PAGE_GATE_709_MARKER = "render-absence-and-figure"

# Untracked paths the lane is allowed to see on the shared checkout: the
# operator's own changelog fragment, the live serve root, build outputs,
# and host-local caches. Everything else is treated as an accidental input
# and refuses before HEAD moves. The lane never copies these into a
# candidate; the candidate is rendered into the lane cache.
UNTRACKED_ALLOWED = (
    "changelog.d/",
    "site/dist/",
    "wow-sync/router/data/asset-renders.json",
    "wow-sync/databases/recipes/wow-forever-db/",
    "site/render/target/",
    "target/",
    "__pycache__/",
    ".pytest_cache/",
    ".mypy_cache/",
    ".ruff_cache/",
    "*.pyc",
    ".cargo/",
)


class Refuse(Exception):
    """A named refusal: the reason is the output, not a traceback."""


def run(cmd, cwd=None, env=None):
    proc = subprocess.run(cmd, cwd=str(cwd or REPO), capture_output=True,
                          text=True, env=env or os.environ)
    if proc.returncode != 0:
        tail = ((proc.stdout or "")[-700:] + (proc.stderr or "")[-700:]).strip()
        raise Refuse("{} failed (exit {}): {}".format(
            " ".join(str(x) for x in cmd), proc.returncode, tail))
    return proc.stdout


def git(*args, cwd=None):
    return run(["git", *args], cwd=cwd or REPO)


def read_stamp():
    try:
        return json.loads(STAMP.read_text())
    except (OSError, ValueError):
        return None


def write_stamp(payload):
    tmp = STAMP.with_name(STAMP.name + ".tmp")
    tmp.write_text(json.dumps(payload, sort_keys=True) + "\n")
    os.replace(str(tmp), str(STAMP))


def acquire_lock():
    CACHE.mkdir(parents=True, exist_ok=True)
    for _ in range(2):
        try:
            fd = os.open(str(LOCK), os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o644)
        except FileExistsError:
            try:
                pid = int(LOCK.read_text().strip() or "0")
                os.kill(pid, 0)
                return False  # a live deploy owns this pass; stay silent
            except (ValueError, OSError):
                try:
                    LOCK.unlink()
                except OSError:
                    pass
                continue
        else:
            os.write(fd, str(os.getpid()).encode())
            os.close(fd)
            return True
    raise Refuse("deploy lock contended")


def release_lock():
    try:
        LOCK.unlink()
    except OSError:
        pass


def sha256_file(path):
    h = hashlib.sha256()
    with open(path, "rb") as fh:
        for chunk in iter(lambda: fh.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def read_model_build(model):
    """The build recorded by the read model itself, not the lane constant."""
    try:
        conn = sqlite3.connect("file:{}?mode=ro".format(model), uri=True)
        try:
            meta = dict(conn.execute("select key, value from read_model_meta").fetchall())
        finally:
            conn.close()
        return meta.get("build") or BUILD
    except (OSError, sqlite3.Error, ValueError):
        return BUILD


def _untracked_allowed(path):
    for pattern in UNTRACKED_ALLOWED:
        stem = pattern.rstrip("/")
        if fnmatch.fnmatch(path, stem) or path.startswith(stem + "/"):
            return True
    return False


def _tree_problems():
    """Tracked changes and untracked inputs outside the lane allowlist."""
    lines = git("status", "--porcelain", "--untracked-files=all").splitlines()
    tracked = [line for line in lines if not line.startswith("??")]
    untracked = [line[3:] for line in lines if line.startswith("??")]
    bad = [path for path in untracked if not _untracked_allowed(path)]
    return tracked, bad


def assert_head(sha):
    """The lane must build exactly the sha it was asked to build."""
    head = git("rev-parse", "HEAD").strip()
    if head != sha:
        raise Refuse("checked-out HEAD {} != target {}".format(
            head[:12], sha[:12]))


def resolve_target(sha_arg=""):
    git("fetch", "-q", "origin")
    main = git("rev-parse", "origin/main").strip()
    if not main:
        raise Refuse("origin/main is missing after fetch")
    if sha_arg:
        target = git("rev-parse", "--verify", "--quiet",
                     sha_arg + "^{commit}").strip()
        if not target:
            raise Refuse("target {!r} is not fetched/resolved after fetch; "
                        "fetch it or pass a committed sha".format(sha_arg))
    else:
        target = main
    if not sha_arg and target != main:
        raise Refuse("target {} != origin/main {} for a normal deploy".format(
            target[:12], main[:12]))
    return target, main


def lane_version():
    """The lane logic version: the lane script blob at origin/main."""
    return git("rev-parse", "origin/main:" + LANE_REL).strip()


def own_lane_version():
    return git("hash-object", str(pathlib.Path(__file__).resolve())).strip()


def page_gate_709():
    """Does the pinned lane carry the #709 figure-plus-absence rule?"""
    try:
        text = (LANE_TREE / "testing" / "page_gate.py").read_text()
    except OSError:
        return False
    return PAGE_GATE_709_MARKER in text


def ensure_lane_tree(main):
    """A worktree at origin/main that owns the lane's gate scripts."""
    lane = LANE_TREE
    if lane.exists():
        try:
            head = git("rev-parse", "HEAD", cwd=lane).strip()
        except Refuse:
            head = ""
        if head != main:
            try:
                git("worktree", "remove", "--force", str(lane), cwd=REPO)
            except Refuse:
                shutil.rmtree(str(lane), ignore_errors=True)
            git("worktree", "add", "--detach", str(lane), main, cwd=REPO)
    else:
        git("worktree", "add", "--detach", str(lane), main, cwd=REPO)
    head = git("rev-parse", "HEAD", cwd=lane).strip()
    if head != main:
        raise Refuse("pinned lane tree HEAD {} != origin/main {}".format(
            head[:12], main[:12]))


def preflight(sha_arg=""):
    """Fetch, resolve, pin, and inspect the shared checkout before any move."""
    target, main = resolve_target(sha_arg)
    if own_lane_version() != lane_version():
        raise Refuse(
            "lane script {} is not the pinned origin/main lane ({!r} != {!r}); "
            "refusing to run PR-head lane logic. Restore the shared checkout "
            "to origin/main or run the pinned lane.".format(
                pathlib.Path(__file__).resolve(), own_lane_version()[:12],
                lane_version()[:12]))
    tracked, bad = _tree_problems()
    if tracked:
        raise Refuse("shared checkout has tracked changes; refusing to move "
                    "or use it: " + "\n".join(tracked)[:400])
    if bad:
        raise Refuse("untracked paths outside the lane allowlist (host outputs "
                    "and changelog fragments only): " + "\n".join(bad)[:400])
    ensure_lane_tree(main)
    return {
        "target": target,
        "main": main,
        "target_class": "main" if target == main else "pr-head",
        "lane_version": lane_version(),
        "page_gate_709": page_gate_709(),
    }


def checkout(sha):
    """Move the shared checkout to `sha`, but only from a clean tree."""
    tracked, bad = _tree_problems()
    if tracked:
        raise Refuse("shared checkout has tracked changes; refusing to move "
                    "HEAD: " + "\n".join(tracked)[:400])
    if bad:
        raise Refuse("untracked paths outside the lane allowlist: "
                    + "\n".join(bad)[:400])
    git("checkout", "--detach", sha)
    assert_head(sha)


def restore_head(sha):
    """Put the shared checkout back (a failed deploy must not leave it at a
    target whose gates never swapped). The live process is only restarted
    by rollback/verify, which happens after the tree/stamp decision."""
    head = git("rev-parse", "HEAD").strip()
    if head != sha:
        git("checkout", "--detach", sha)
        assert_head(sha)


def cold_fixture_gate(target):
    """Cold fixture pin in a clean worktree of the target.

    The fixture baseline is a cold build, and the renderer reads the bake
    report/cache by fixed path under the repo. A clean worktree of the
    target has neither the host outputs nor the served corpus. The fixture
    gate scripts are asserted byte-identical to origin/main: a PR head may
    change app code, not the gate that judges the cold baseline.
    """
    tmp = pathlib.Path(tempfile.mkdtemp(prefix="notthott-fixture-gate-"))
    clean = tmp / "repo"
    added = False
    try:
        git("worktree", "add", "--detach", str(clean), target, cwd=REPO)
        added = True
        for rel in COLD_GATE_SCRIPTS:
            want = git("rev-parse", "origin/main:" + rel, cwd=REPO).strip()
            got = git("rev-parse", "HEAD:" + rel, cwd=clean).strip()
            if got != want:
                raise Refuse(
                    "cold-gate script {} in the target differs from the pinned "
                    "origin/main lane; refusing to run PR-head gate logic".format(rel))
        run([sys.executable, str(clean / "testing/make_fixture_golden.py"),
             "--check"], cwd=clean,
            env={**os.environ, "CARGO_TARGET_DIR": str(CARGO_TARGET)})
    finally:
        if added:
            git("worktree", "remove", "--force", str(clean), cwd=REPO)
        shutil.rmtree(str(tmp), ignore_errors=True)


def build_model(sha):
    backup = CACHE / ("wow_read.db." + sha[:9] + ".bak")
    if READ_MODEL.exists() and not backup.exists():
        shutil.copy2(str(READ_MODEL), str(backup))
    run([sys.executable, "data/importer/scripts/wow_read_build.py", "--force"],
        cwd=REPO)


def build_renderer():
    run(["cargo", "build", "--release", "--locked",
         "--manifest-path", "site/render/Cargo.toml"], cwd=REPO,
        env={**os.environ, "CARGO_TARGET_DIR": str(CARGO_TARGET)})


def render():
    if PUBLISHED_REPORT.is_file():
        # Ship the committed bake artifact, not a host-local report that
        # vanishes on the next deploy (t_db09d251 / the #704 re-bake).
        shutil.copy2(str(PUBLISHED_REPORT), str(REPORT))
    shutil.rmtree(str(CANDIDATE), ignore_errors=True)
    shutil.rmtree(str(STAGING), ignore_errors=True)
    command = [str(RENDERER), "--read-model", str(READ_MODEL),
               "--out", str(CANDIDATE),
               "--professions-map", str(SKILL_LINE), "--icons", str(ICONS)]
    if MARKET_BOOK.is_dir():
        # Market pages are a capability, not a default: a deploy without
        # the pinned book renders the named absence, and the market gate
        # below only runs when the book is present.
        command += ["--market", str(MARKET_BOOK)]
    run(command, cwd=REPO)


def gates(page_gate_709_enabled):
    """Cold -> page (#709 when landed) -> real model -> market (book present).

    Every page/real/market gate runs from the pinned lane tree at
    origin/main with absolute model/dist paths, so app/target code cannot
    replace the gate. The cold fixture pin already ran in a clean target
    worktree with its gate scripts pinned.
    """
    if page_gate_709_enabled:
        run([sys.executable, str(LANE_TREE / "testing/page_gate.py"),
             "--model", str(READ_MODEL), "--dist", str(CANDIDATE)],
            cwd=LANE_TREE)
        run([sys.executable, str(LANE_TREE / "testing/real_model_gate.py"),
             "--model", str(READ_MODEL), "--dist", str(CANDIDATE),
             "--skip-page-gate"], cwd=LANE_TREE)
    else:
        # real_model_gate carries item_page_gate, page_gate (with the
        # report when present), and precedence_gate on the candidate.
        run([sys.executable, str(LANE_TREE / "testing/real_model_gate.py"),
             "--model", str(READ_MODEL), "--dist", str(CANDIDATE)],
            cwd=LANE_TREE)
    if MARKET_BOOK.is_dir():
        run([sys.executable, str(LANE_TREE / "testing/market_page_gate.py"),
             "--dist", str(CANDIDATE), "--market", str(MARKET_BOOK),
             "--model", str(READ_MODEL)], cwd=LANE_TREE)


def stamp_payload(target, target_class, lane, build, rendered_at=None):
    payload = {
        "sha": target,
        "lane_version": lane,
        "target_class": target_class,
        "read_model_build": build,
        "rendered_at": rendered_at or time.strftime(
            "%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
        "dist": str(DIST),
    }
    if READ_MODEL.is_file():
        payload["read_model_sha256"] = sha256_file(str(READ_MODEL))
    if REPORT.is_file():
        payload["report_sha256"] = sha256_file(str(REPORT))
    return payload


def assert_stamp(target, target_class, lane, build=None):
    stamp = read_stamp()
    if not stamp:
        raise Refuse("no served stamp; refusing to claim a live tree")
    for key, want in (("sha", target), ("lane_version", lane),
                      ("target_class", target_class)):
        if stamp.get(key) != want:
            raise Refuse("served stamp {} {!r} != expected {!r}".format(
                key, stamp.get(key), want))
    if build is not None and stamp.get("read_model_build") != build:
        raise Refuse("served stamp read_model_build {!r} != built {!r}".format(
            stamp.get("read_model_build"), build))


def _restore_tree(stamp_before):
    failed = CACHE / ("failed-" + (stamp_before or {}).get("sha", "swap")[:9])
    shutil.rmtree(str(failed), ignore_errors=True)
    if DIST.exists():
        os.rename(str(DIST), str(failed))
    if PREVIOUS.exists():
        os.rename(str(PREVIOUS), str(DIST))
    if stamp_before is None:
        try:
            STAMP.unlink()
        except OSError:
            pass
    else:
        write_stamp(stamp_before)


def swap(target, target_class, lane, build, stamp_before):
    try:
        shutil.rmtree(str(PREVIOUS), ignore_errors=True)
        if DIST.exists():
            os.rename(str(DIST), str(PREVIOUS))
        os.rename(str(CANDIDATE), str(DIST))
        write_stamp(stamp_payload(target, target_class, lane, build))
        assert_stamp(target, target_class, lane, build)
    except Exception as exc:
        _restore_tree(stamp_before)
        raise Refuse("swap failed, previous tree restored: " + str(exc))


def rollback(target, stamp_before):
    """Restore the previous tree and stamp, restart the unit, verify it."""
    _restore_tree(stamp_before)
    run(["systemctl", "--user", "restart", "notthott-site"])
    if stamp_before is None:
        if read_stamp() is not None:
            raise Refuse("rollback left a stamp behind with no previous stamp")
    elif read_stamp() != stamp_before:
        raise Refuse("rollback restored a different stamp than the previous one")
    print("ROLLED BACK to {} (tree and stamp restored; serve unit restarted)".format(
        (stamp_before or {}).get("sha", "none")[:12]), flush=True)


def http_get(path):
    out = run(["curl", "-s", "--max-time", "10", "-w", "\n%{http_code}",
               FRONT_DOOR + path])
    if "\n" not in out:
        raise Refuse("live {} returned no HTTP status".format(path))
    body, code = out.rsplit("\n", 1)
    return code.strip(), body


def verify_live(target, target_class, lane, build):
    # Re-read the stamp before doing anything: a stale/mismatched stamp must
    # not restart the unit or spend live-verify time.
    assert_stamp(target, target_class, lane, build)
    # The /ask/ surface loads once at process start. Restart so the process
    # is on the target head and the new stamp before grading; the unit's own
    # stamp reload remains for swaps this lane does not perform.
    run(["systemctl", "--user", "restart", "notthott-site"])
    # The live /ask/ smoke grades what the SERVING process answers at this
    # sha: render_ask() bytes, viewport meta, pinned omnibar, and a process
    # start after the stamp's rendered_at. It runs against the serving
    # checkout (REPO), whose server/engine code is the target's.
    run([sys.executable, str(REPO / "testing/ask_live_smoke.py"),
         "--sha", target, "--base-url", FRONT_DOOR, "--wait-seconds", "30"],
        cwd=REPO)
    code, body = http_get("/")
    if code != "200":
        raise Refuse("live / answers {} (want 200)".format(code))
    if BUILD not in body:
        raise Refuse("build chip {} absent from the served / body".format(BUILD))
    code, _ = http_get("/about/")
    if code != "200":
        raise Refuse("live /about/ answers {} (want 200)".format(code))
    run([sys.executable, str(REPO / "testing/zone_live_smoke.py")], cwd=REPO)
    # Re-read after live verify: a stamp changed under us (or a stale serve
    # process that rewrote it) must roll the deploy back, not ship it.
    assert_stamp(target, target_class, lane, build)


def deploy(sha_arg="", force=False):
    checked_out = False
    previous_head = None
    try:
        pf = preflight(sha_arg)
        stamp_before = read_stamp()
        served = (stamp_before or {}).get("sha", "NO-STAMP")
        if stamp_before and served == pf["target"] and DIST.exists() and not force:
            return 0  # silent watchdog: nothing landed
        if not acquire_lock():
            return 0  # a live deploy owns this pass
        print("REDEPLOY {} -> {} ({}), lane {}".format(
            served[:12] if served != "NO-STAMP" else "none",
            pf["target"][:12], pf["target_class"], pf["lane_version"][:12]),
            flush=True)
        previous_head = git("rev-parse", "HEAD").strip()
        try:
            checkout(pf["target"])
            checked_out = True
            cold_fixture_gate(pf["target"])
            build_model(pf["target"])
            build_renderer()
            render()
            gates(pf["page_gate_709"])
            build = read_model_build(READ_MODEL)
            swap(pf["target"], pf["target_class"], pf["lane_version"], build, stamp_before)
            try:
                verify_live(pf["target"], pf["target_class"], pf["lane_version"], build)
            except Refuse as exc:
                # Put the checkout back before the rollback restart so the
                # serve process comes up on the previous code, not the
                # failed target.
                if checked_out:
                    try:
                        restore_head(previous_head)
                    except Refuse as rx:
                        print("WARN: could not restore shared checkout: "
                              + str(rx), flush=True)
                try:
                    rollback(pf["target"], stamp_before)
                except Refuse as rx:
                    print("REFUSE: post-swap live verify failed ({}) AND ROLLBACK "
                          "FAILED: {}".format(exc, rx), flush=True)
                    return 1
                raise Refuse("post-swap live verify failed, previous tree restored: "
                             + str(exc))
        finally:
            release_lock()
    except Refuse as exc:
        if checked_out:
            try:
                restore_head(previous_head)
            except Refuse as rx:
                print("WARN: could not restore shared checkout: "
                      + str(rx), flush=True)
        print("REFUSE: " + str(exc), flush=True)
        return 1
    print("LANDED {} served from {}; build {}; lane {}; target {}; dist {}".format(
        pf["target"], DIST, build, pf["lane_version"], pf["target_class"], DIST),
        flush=True)
    return 0


def check(sha_arg=""):
    target, main = resolve_target(sha_arg)
    stamp = read_stamp()
    served = (stamp or {}).get("sha", "NO-STAMP")
    print("served={} main={} target={} stale={}".format(
        served[:12], main[:12], target[:12], served != target))
    return 0


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--check", action="store_true",
                    help="print served stamp vs target; do nothing")
    ap.add_argument("--force", action="store_true",
                    help="redeploy even when the stamp matches the target")
    ap.add_argument("--sha", default="",
                    help="deploy this commit instead of origin/main "
                         "(QA of a PR head without merging)")
    args = ap.parse_args(argv)
    if args.check:
        return check(args.sha)
    return deploy(args.sha, args.force)


if __name__ == "__main__":
    sys.exit(main())