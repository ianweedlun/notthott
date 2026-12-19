#!/usr/bin/env python3
"""Deterministic bleeding-edge redeploy for notthott (no model in the loop).

Woken by notthott-deploy.timer. This is a watchdog: it compares the served
tree's provenance stamp to origin/main and exits silently when they match.
On a landing it rebuilds the read model and renderer from origin/main,
renders a candidate, gates it, then swaps. Any failure leaves the previous
tree serving and emits a named REFUSE.

The renderer (site/render/src/main.rs) owns its own staging swap; this script
gates the candidate BEFORE swapping into site/dist, so a red gate never
reaches a visitor. The post-swap live verify includes the /ask/ live smoke
(testing/ask_live_smoke.py): it pins the served route's bytes to render_ask()
at the checked-out sha and the serve process's start time to the stamp. The
lane restarts the serve unit once after the swap, because the process loads
/ask/ once at start and only reloads itself on a new stamp if it already
carries that reload code (first boot of it); the unit's own stamp reload
remains for swaps this lane does not perform. No model, no clock in rendered
output, no random.
"""

import argparse
import json
import os
import pathlib
import shutil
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
CANDIDATE = CACHE / "candidate"
STAGING = CACHE / "candidate.staging"
PREVIOUS = CACHE / "previous"
STAMP = CACHE / "served.json"
LOCK = CACHE / "deploy.lock"
READ_MODEL = REPO / "wow-sync" / "databases" / "recipes" / "wow-forever-db" / "wow_read.db"
MARKET_BOOK = REPO / "data" / "market" / "us-house-111"
TABLES = (REPO / "wow-sync" / "databases" / "polestar" / "data" / "sources"
          / "client-tables" / "1.60.1.71427")
SKILL_LINE = TABLES / "SkillLine.csv"
ICONS = TABLES / "icons"
RENDERER = REPO / "site" / "render" / "target" / "release" / "notthott-site"
BUILD = "1.60.1.71427"
LANE_VERSION = "deploy-lane-hardening-1"
# Untracked paths the lane is allowed to see on the shared checkout: the
# operator's own changelog fragment and host outputs/caches. Everything
# else is treated as an accidental input and refuses before HEAD moves.
UNTRACKED_ALLOWED = (
    "changelog.d/",
    "site/dist/",
    "wow-sync/router/data/asset-renders.json",
    "wow-sync/databases/recipes/wow-forever-db/",
    "site/render/target/",
)
FRONT_DOOR = "http://127.0.0.1:8765"


class Refuse(Exception):
    """A named refusal: the reason is the output, not a traceback."""


def run(cmd, cwd=None):
    proc = subprocess.run(cmd, cwd=str(cwd or REPO), capture_output=True, text=True)
    if proc.returncode != 0:
        tail = ((proc.stdout or "")[-700:] + (proc.stderr or "")[-700:]).strip()
        raise Refuse("{} failed (exit {}): {}".format(
            " ".join(str(x) for x in cmd), proc.returncode, tail))
    return proc.stdout


def git(*args):
    return run(["git", *args])


def read_stamp():
    try:
        return json.loads(STAMP.read_text())
    except (OSError, ValueError):
        return None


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


def assert_head(sha):
    """The lane must build exactly the sha it was asked to build."""
    head = git("rev-parse", "HEAD").strip()
    if head != sha:
        raise Refuse("checked-out HEAD {} != target {}".format(
            head[:12], sha[:12]))


def _untracked_allowed(path):
    return any(path == p.rstrip("/") or path.startswith(p) for p in UNTRACKED_ALLOWED)


def checkout(sha):
    lines = git("status", "--porcelain", "--untracked-files=normal").splitlines()
    tracked = [line for line in lines if not line.startswith("??")]
    if tracked:
        raise Refuse("checkout has tracked changes; refusing to move HEAD: "
                     + "\n".join(tracked)[:400])
    untracked = [line[3:] for line in lines if line.startswith("??")]
    bad = [path for path in untracked if not _untracked_allowed(path)]
    if bad:
        raise Refuse("untracked files outside lane-allowed host outputs: "
                     + "\n".join(bad)[:400])
    git("checkout", "--detach", sha)
    assert_head(sha)


def build_model(sha):
    backup = READ_MODEL.with_name("wow_read.db.{}.bak".format(sha[:9]))
    if not backup.exists():
        shutil.copy2(str(READ_MODEL), str(backup))
    run(["python3", "data/importer/scripts/wow_read_build.py", "--force"])


def build_renderer():
    run(["cargo", "build", "--release", "--locked",
         "--manifest-path", "site/render/Cargo.toml"])


def render():
    shutil.rmtree(str(CANDIDATE), ignore_errors=True)
    shutil.rmtree(str(STAGING), ignore_errors=True)
    command = [str(RENDERER), "--read-model", str(READ_MODEL), "--out", str(CANDIDATE),
               "--professions-map", str(SKILL_LINE), "--icons", str(ICONS)]
    if MARKET_BOOK.is_dir():
        # The market pages are a capability, not a default: a deploy without
        # the pinned book still renders the named absence, and the gate
        # below refuses a tree that claims a snapshot it does not carry.
        command += ["--market", str(MARKET_BOOK)]
    run(command)


def gates():
    _fixture_gate_cold()
    # real_model_gate runs item_page_gate, page_gate (with the report when
    # one is present), and precedence_gate on the candidate; market is
    # separate and only when the pinned book exists. A red gate here never
    # reaches swap().
    run(["python3", "testing/real_model_gate.py", "--model", str(READ_MODEL),
         "--dist", str(CANDIDATE), "--professions-map", str(SKILL_LINE)])
    if MARKET_BOOK.is_dir():
        run(["python3", "testing/market_page_gate.py",
             "--dist", str(CANDIDATE), "--market", str(MARKET_BOOK),
             "--model", str(READ_MODEL)])


def _fixture_gate_cold() -> None:
    """Run the fixture pin in a clean checkout of the same sha.

    The fixture baseline is a cold build. The renderer reads the bake
    report/cache by fixed path under the repo, and the deploy host's served
    tree carries the published corpus under site/dist/renders, so checking
    the fixture in the deploy tree would go warm and fail on absence
    sentences that are not drift. A temporary worktree of the same sha has
    neither the host outputs nor the served corpus; the check runs there
    and the worktree is removed.
    """
    tmp = pathlib.Path(tempfile.mkdtemp(prefix="notthott-fixture-gate-"))
    clean = tmp / "repo"
    added = False
    try:
        run(["git", "worktree", "add", "--detach", str(clean), "HEAD"])
        added = True
        run(["python3", "testing/make_fixture_golden.py", "--check"], cwd=clean)
    finally:
        if added:
            run(["git", "worktree", "remove", "--force", str(clean)], cwd=REPO)
        shutil.rmtree(str(tmp), ignore_errors=True)


def _fixture_gate_cold() -> None:
    """Run the fixture pin in a clean checkout of the same sha.

    The fixture baseline is a cold build. The renderer reads the bake
    report/cache by fixed path under the repo, and the deploy host's served
    tree carries the published corpus under site/dist/renders, so checking
    the fixture in the deploy tree would go warm and fail on absence
    sentences that are not drift. A temporary worktree of the same sha has
    neither the host outputs nor the served corpus; the check runs there
    and the worktree is removed.
    """
    tmp = pathlib.Path(tempfile.mkdtemp(prefix="notthott-fixture-gate-"))
    clean = tmp / "repo"
    added = False
    try:
        run(["git", "worktree", "add", "--detach", str(clean), "HEAD"])
        added = True
        run(["python3", "testing/make_fixture_golden.py", "--check"], cwd=clean)
    finally:
        if added:
            run(["git", "worktree", "remove", "--force", str(clean)], cwd=REPO)
        shutil.rmtree(str(tmp), ignore_errors=True)


def stamp_payload(sha, target, rendered_at=None):
    return {
        "sha": sha,
        "lane": LANE_VERSION,
        "target": target,
        "read_model_build": BUILD,
        "rendered_at": rendered_at or time.strftime(
            "%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
        "dist": str(DIST),
    }


def swap(sha, target):
    shutil.rmtree(str(PREVIOUS), ignore_errors=True)
    if DIST.exists():
        os.rename(str(DIST), str(PREVIOUS))
    try:
        os.rename(str(CANDIDATE), str(DIST))
    except OSError as exc:
        if PREVIOUS.exists():
            os.rename(str(PREVIOUS), str(DIST))
        raise Refuse("swap failed, previous tree restored: " + str(exc))
    STAMP.write_text(json.dumps(
        stamp_payload(sha, target), sort_keys=True) + "\n")


def assert_stamp(sha, target=None):
    stamp = read_stamp()
    if not stamp or stamp.get("sha") != sha:
        got = (stamp or {}).get("sha", "NO-STAMP")
        raise Refuse("served stamp sha {} != target {}".format(
            str(got)[:12], sha[:12]))
    if stamp.get("lane") != LANE_VERSION:
        raise Refuse("served lane {} != deployed lane {}".format(
            stamp.get("lane"), LANE_VERSION))
    if target is not None and stamp.get("target") != target:
        raise Refuse("served target {} != requested target {}".format(
            stamp.get("target"), target))


def verify_live(sha, target=None):
    assert_stamp(sha, target)
    # The /ask/ surface is loaded once at process start. The unit reloads
    # itself on a new stamp only when the running process already carries
    # that reload code; on the first boot of it (and after a deploy that
    # lands new server/engine code) the old process would keep serving the
    # old head and the smoke would refuse. Restart the unit after the swap
    # so the process is on the checked-out head and the new stamp before
    # grading; the unit's own stamp reload remains for swaps this lane does
    # not perform.
    run(["systemctl", "--user", "restart", "notthott-site"])
    # First, and with a bounded wait: the restart lands the process on the
    # new stamp, and the /ask/ live smoke grades what the SERVING process
    # answers at this sha — render_ask()'s bytes, the viewport meta, the
    # pinned omnibar tag, and a process start time after served.json's
    # rendered_at. ask_serve_smoke.py spawns its own server and can never
    # see this process (2nd stale-serve occurrence, t_b5ddd39c).
    run(["python3", "testing/ask_live_smoke.py", "--sha", sha,
         "--base-url", FRONT_DOOR, "--wait-seconds", "30"])
    for path in ("/", "/about/"):
        code = run(["curl", "-s", "-o", "/dev/null", "-w", "%{http_code}",
                    "--max-time", "10", FRONT_DOOR + path]).strip()
        if code != "200":
            raise Refuse("live {} answers {} (want 200)".format(path, code))
    index = (DIST / "index.html").read_text()
    if BUILD not in index:
        raise Refuse("build chip {} absent from the served /".format(BUILD))
    run(["python3", "testing/zone_live_smoke.py"])
    assert_stamp(sha, target)


def rollback(sha, stamp_before):
    failed = CACHE / ("failed-" + sha[:9])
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
        STAMP.write_text(json.dumps(stamp_before, sort_keys=True) + "\n")


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--check", action="store_true",
                    help="print served stamp vs origin/main; do nothing")
    ap.add_argument("--force", action="store_true",
                    help="redeploy even when the stamp matches main")
    ap.add_argument("--sha", default="",
                    help="deploy this commit instead of origin/main "
                         "(QA of a PR head without merging)")
    args = ap.parse_args()

    git("fetch", "-q", "origin")
    sha = args.sha or git("rev-parse", "origin/main").strip()
    sha = git("rev-parse", sha).strip()
    stamp = read_stamp()
    served = (stamp or {}).get("sha", "NO-STAMP")

    if args.check:
        print("served={} main={} stale={}".format(served[:9], sha[:9], served != sha))
        return 0

    if stamp and served == sha and DIST.exists() and not args.force:
        return 0  # silent watchdog: nothing landed

    if not acquire_lock():
        return 0  # a live deploy already owns this pass

    target = "pr-head" if args.sha else "main"
    print("REDEPLOY {} -> {} ({})".format(served[:9], sha[:9], target), flush=True)
    try:
        checkout(sha)
        build_model(sha)
        build_renderer()
        render()
        gates()
        swap(sha, target)
        try:
            verify_live(sha, target)
        except Refuse as exc:
            rollback(sha, stamp)
            raise Refuse("post-swap live verify failed, previous tree restored: " + str(exc))
    except Refuse as exc:
        print("REFUSE: " + str(exc), flush=True)
        return 1
    finally:
        release_lock()

    print("LANDED {} served from {}; build {}; lane {}; target {}; dist mtime {}".format(
        sha, DIST, BUILD, LANE_VERSION, target, time.strftime(
            "%Y-%m-%dT%H:%M:%SZ", time.gmtime(DIST.stat().st_mtime))), flush=True)
    return 0


if __name__ == "__main__":
    sys.exit(main())
