#!/usr/bin/env python3
"""The live /ask/ smoke: what the SERVING process renders vs render_ask() at the pinned sha.

The ask-engine QA sweep (`t_31ebde8f`) and its predecessor's D4
(`t_6a8e67ac`) found the same class twice: `site/dist` is swapped by the
bleeding-edge deploy, but the :8765 process loaded its `/ask/` surface
(`site/ask/engine.py`, `render_ask`, the search index and the pinned
assets) once at process start. Static routes read their bytes per request,
so they follow the swap; the server-rendered `/ask/` route does not.
`testing/ask_serve_smoke.py` spawns its own server on a fresh port and can
never see this process.

This probe runs after the swap, against the live front door:

  - head-pin / stamp-pin : the checkout and `served.json` name the same sha;
  - ask-bytes            : the live `/ask/` landing and one `?q=` page are
                           byte-identical to `render_ask()` at that sha,
                           over the stamp's own dist;
  - viewport-meta        : the viewport meta is on both live pages;
  - omnibar-pin          : the hash-pinned `/js/omnibar.js` tag is on both;
  - serve-process-stale  : the process listening on the front-door port
                           started AFTER the stamp's `rendered_at`;
  - serve-process-missing: nothing is listening on that port.

A bounded `--wait-seconds` poll absorbs the serve unit's stamp-triggered
reload (the handler exits, `Restart=on-failure` brings it back); the last
named problem is the refusal when the wait expires. Deploy wires this into
`verify_live()` so a stale process rolls the swap back instead of shipping.

    python3 testing/ask_live_smoke.py --sha <sha>
    python3 testing/ask_live_smoke.py --sha <sha> --wait-seconds 30
    python3 testing/ask_live_smoke.py --self-test

Exits 0 green, non-zero names the failing rule. No clock, no random, no
model: the only time read is the /proc start time used for the stale check.
"""

import argparse
import datetime
import importlib.util
import json
import os
import subprocess
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

import gates_common
from gates_common import REPO_ROOT as REPO

STAMP = Path.home() / ".hermes" / "cache" / "notthott-deploy" / "served.json"
SERVER = REPO / "site" / "serve" / "notthott_site_server.py"
VIEWPORT = b'<meta name="viewport" content="width=device-width, initial-scale=1">'
# The landing and one templated question: the two shapes the QA sweep probed.
PROBES = ("/ask/", "/ask/?q=show%20me%20items%20100-200")
QUESTION = "show me items 100-200"


def fail(rule, detail):
    gates_common.fail("ASK_LIVE_SMOKE", rule, detail, err=True)


# --- the checks: each returns (rule, detail) or None -----------------------

def check_head_pin(want_sha, head):
    if head != want_sha:
        return ("head-pin",
                f"checkout HEAD {head} != the pinned sha {want_sha} — "
                "render_ask() would be read from the wrong head")
    return None


def check_stamp_pin(want_sha, stamp):
    if stamp.get("sha") != want_sha:
        return ("stamp-pin",
                f"served.json names {stamp.get('sha')}, want {want_sha} — "
                "the live check would grade bytes from another deploy")
    return None


def check_page(expected, live, probe, omnibar_tag):
    if VIEWPORT not in live:
        return ("viewport-meta",
                f"live {probe} has no viewport meta — the :8765 process "
                "predates render_ask() at the pinned head (stale-serve class)")
    if omnibar_tag.encode() not in live:
        return ("omnibar-pin",
                f"live {probe} carries no {omnibar_tag} — '/' focus and the "
                "question handoff are dead on the live /ask/ route")
    if live != expected:
        return ("ask-bytes-mismatch",
                f"live {probe} is {len(live)} B, render_ask() at the pinned "
                f"sha is {len(expected)} B and differs — the serving "
                "process is not running the code at the pinned head")
    return None


def check_start(start_epoch, rendered_at):
    if start_epoch <= rendered_at:
        return ("serve-process-stale",
                "serve process started {:.2f} <= served.json rendered_at "
                "{:.2f} — the process loaded its /ask/ code before the "
                "swap".format(start_epoch, rendered_at))
    return None


# --- host facts ----------------------------------------------------------

def git_head():
    proc = subprocess.run(["git", "rev-parse", "HEAD"], cwd=REPO,
                          capture_output=True, text=True)
    if proc.returncode != 0:
        fail("head-pin", "git rev-parse HEAD failed: " + proc.stderr.strip())
    return proc.stdout.strip()


def read_stamp(path):
    try:
        return json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError) as error:
        fail("stamp-pin", f"cannot read the served stamp {path}: {error}")


def stamp_time(stamp):
    try:
        return (datetime.datetime.strptime(stamp["rendered_at"],
                                           "%Y-%m-%dT%H:%M:%SZ")
                .replace(tzinfo=datetime.timezone.utc).timestamp())
    except (KeyError, TypeError, ValueError) as error:
        fail("stamp-pin", "served.json rendered_at is not a UTC stamp: "
             + str(error))


def load_server_module():
    """render_ask and AskSurface from the checked-out (head-pinned) tree."""
    spec = importlib.util.spec_from_file_location("ask_live_server", SERVER)
    if spec is None or spec.loader is None:
        fail("ask-bytes-mismatch", f"cannot load {SERVER}")
    assert spec is not None and spec.loader is not None
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def expected_pages(module, dist):
    """(probe -> bytes) exactly as handle_ask renders, at this head."""
    surface = module.AskSurface(dist)
    landing = {
        "kind": "landing", "intent": None, "route": "/",
        "menu": surface.menu_rows({"menu": None}),
    }
    return {
        "/ask/": module.render_ask(landing, None, surface.ask_css_link,
                                  surface.omnibar_script),
        PROBES[1]: module.render_ask(
            surface.outcome(QUESTION, {}), QUESTION,
            surface.ask_css_link, surface.omnibar_script),
    }, surface.omnibar_script


def get(base, path):
    """(status, body); an unreachable front door is a retry condition."""
    url = base.rstrip("/") + path
    try:
        with urllib.request.urlopen(url, timeout=10) as response:
            return response.status, response.read()
    except urllib.error.HTTPError as error:
        return error.code, error.read()
    except (urllib.error.URLError, OSError):
        return None, b""


def port_of(base):
    # http://127.0.0.1:8765 — the deploy's front door is always this shape.
    tail = base.rstrip("/").rsplit(":", 1)[-1]
    try:
        return int(tail)
    except ValueError:
        fail("serve-process-missing", f"no port in base URL {base}")


def listening_pid(port):
    """PID holding the LISTEN socket on port, from /proc (no ps parsing)."""
    inodes = set()
    for proc_file in ("/proc/net/tcp", "/proc/net/tcp6"):
        try:
            lines = Path(proc_file).read_text().splitlines()[1:]
        except OSError:
            continue
        for line in lines:
            fields = line.split()
            if len(fields) < 10 or fields[3] != "0A":  # TCP_LISTEN
                continue
            if int(fields[1].rsplit(":", 1)[1], 16) == port:
                inodes.add(fields[9])
    if not inodes:
        return None
    for entry in sorted(Path("/proc").iterdir()):
        if not entry.name.isdigit():
            continue
        try:
            for fd in (entry / "fd").iterdir():
                try:
                    target = os.readlink(fd)
                except OSError:
                    continue
                if target.startswith("socket:[") and target[8:-1] in inodes:
                    return int(entry.name)
        except OSError:
            continue
    return None


def process_start_epoch(pid):
    """Process start as epoch seconds: /proc/<pid>/stat field 22 + btime."""
    try:
        stat = (Path("/proc") / str(pid) / "stat").read_text()
        fields = stat[stat.rfind(")") + 2:].split()
        starttime = int(fields[19])
        btime = next(int(line.split()[1])
                     for line in Path("/proc/stat").read_text().splitlines()
                     if line.startswith("btime "))
    except (OSError, ValueError, IndexError, StopIteration) as error:
        fail("serve-process-stale", f"cannot read the serve process's start "
             f"time (pid {pid}): {error}")
    return btime + starttime / os.sysconf("SC_CLK_TCK")


def run_checks(base, port, want_sha, stamp, rendered_at, expected, tag):
    """The whole live verdict as one (rule, detail) or None."""
    problem = check_head_pin(want_sha, git_head())
    if problem:
        return problem
    problem = check_stamp_pin(want_sha, stamp)
    if problem:
        return problem
    # The stamp-triggered reload is lazy: the serve unit notices a changed
    # stamp on its NEXT request, then exits for Restart=on-failure. Kick the
    # front door before grading anything, or a stale process would sit
    # untouched for the whole wait and the deploy would REFUSE on a process
    # that only needed one request to reload itself.
    get(base, "/ask/")
    pid = listening_pid(port)
    if pid is None:
        return ("serve-process-missing",
                f"nothing is listening on {base} (port {port})")
    problem = check_start(process_start_epoch(pid), rendered_at)
    if problem:
        return problem
    for probe, body in expected.items():
        status, live = get(base, probe)
        if status != 200:
            return ("ask-bytes-mismatch",
                    f"live {probe} answers {status} (want 200)")
        problem = check_page(body, live, probe, tag)
        if problem:
            return problem
    return None


# --- plants: die by name, no live server needed ---------------------------

def self_test():
    good = b"<!DOCTYPE html>\n" + VIEWPORT + b"\n<script src=\"/js/omnibar.js?v=abc\"></script>\n"
    tag = '<script src="/js/omnibar.js?v=abc"></script>'
    rendered_at = 1700000000.0
    plants = [
        (check_head_pin("abc123", "def456"), "head-pin"),
        (check_stamp_pin("abc123", {"sha": "def456"}), "stamp-pin"),
        (check_page(good, good.replace(VIEWPORT, b""), "/ask/", tag),
         "viewport-meta"),
        (check_page(good, good.replace(tag.encode(), b""), "/ask/", tag),
         "omnibar-pin"),
        (check_page(good, good + b" ", "/ask/", tag), "ask-bytes-mismatch"),
        (check_start(rendered_at - 1, rendered_at), "serve-process-stale"),
        (check_start(rendered_at, rendered_at), "serve-process-stale"),
    ]
    for problem, rule in plants:
        if problem is None or problem[0] != rule:
            fail("self-test", f"plant for {rule} answered {problem!r}")
    controls = [
        check_head_pin("abc123", "abc123"),
        check_stamp_pin("abc123", {"sha": "abc123"}),
        check_page(good, good, "/ask/", tag),
        check_start(rendered_at + 1, rendered_at),
    ]
    if any(control is not None for control in controls):
        fail("self-test", "a green control refused: "
             + repr([c for c in controls if c is not None]))
    print(f"ASK_LIVE_SMOKE SELF-TEST OK {len(plants)} planted refusals die "
          f"by name, {len(controls)} green controls pass")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--base-url", default="http://127.0.0.1:8765")
    parser.add_argument("--sha", default=None,
                        help="pinned head; defaults to the checkout's HEAD")
    parser.add_argument("--stamp", type=Path, default=STAMP)
    parser.add_argument("--wait-seconds", type=int, default=0,
                        help="poll the live verdict this long (deploy uses 30)")
    parser.add_argument("--self-test", action="store_true")
    args = parser.parse_args()
    if args.self_test:
        self_test()
        return

    want_sha = args.sha or git_head()
    stamp = read_stamp(args.stamp)
    rendered_at = stamp_time(stamp)
    dist = Path(stamp.get("dist") or "")
    if not dist.is_dir():
        fail("stamp-pin", f"served.json names no dist directory ({dist})")
    expected, tag = expected_pages(load_server_module(), dist)

    deadline = time.monotonic() + args.wait_seconds
    problem = None
    while True:
        problem = run_checks(args.base_url, port_of(args.base_url), want_sha,
                             read_stamp(args.stamp), rendered_at, expected, tag)
        if problem is None or time.monotonic() >= deadline:
            break
        time.sleep(1)
    if problem is not None:
        fail(*problem)
    print(f"ASK_LIVE_SMOKE OK {args.base_url} at {want_sha[:9]}: "
          f"{len(expected)} /ask/ probes byte-identical to render_ask() at "
          f"HEAD, viewport + {tag}, serve process started after "
          f"{stamp['rendered_at']}")


if __name__ == "__main__":
    main()
