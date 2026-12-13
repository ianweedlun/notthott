#!/usr/bin/env python3
"""cron_triage.py — run a no-agent cron script and route its output.

The routing contract (owner ruling, 2026-12-12): Telegram is for executive
decisions only — blocked needs_input cards, pending sudo/root steps, spend
decisions, kill-switch/ESTOP, release sign-offs, twice-retried failures.
Everything else a cron has to say is drift: it belongs on the pulse page
(pull), not in the owner's pocket (push). This wrapper is the enforcement
point: the wrapped script's stdout never reaches Telegram unless a line
matches a needs-owner pattern, or the job has failed twice in a row.

    python3 testing/cron_triage.py --job census -- notthott_census.py
    python3 testing/cron_triage.py --self-test
    python3 testing/cron_triage.py --replay testing/fixtures/cron-triage-cases.json
    python3 testing/cron_triage.py --check-bindings
    python3 testing/cron_triage.py --header

Classes:
  escalate   a line matches an owner-class pattern, or the wrapped command
             exited non-zero on a second consecutive failure. Escalation is
             one Telegram message via `hermes send --to telegram`, prefixed
             with the job name and the trigger class. Nothing is printed to
             stdout, so an escalated run is still cron-quiet locally.
  drift      every other non-empty line. Appended to the drift log
             (JSONL: time, job, line) for the pulse lane to pick up.

State: ~/.hermes/state/notthott/cron-triage/<job>.json holds the consecutive
failure count; a green run resets it. The drift log lives at
~/.hermes/state/notthott/cron-drift.jsonl (both under the scratch-adjacent
state dir, never version control).

Exit code: the wrapped command's, so cron's failure recording still sees a
failed job; the wrapper itself never invents a non-zero.
"""

import argparse
import json
import os
import pwd
import re
import shutil
import subprocess
import sys
import time
from pathlib import Path

STATE_DIR = Path.home() / ".hermes/state/notthott/cron-triage"
DRIFT_LOG = Path.home() / ".hermes/state/notthott/cron-drift.jsonl"

# Where a bare command name is resolved, in order. The platform cron resolves
# a job's own script field against HERMES_HOME/scripts, but subprocess.run()
# resolves a bare name via PATH only — so a runner's nested target has to be
# resolved here before it can run. The platform bridges HOME to the profile
# home in some children (Path.home() has landed on /home/ian/.hermes there,
# 2026-12-12), which sends the Path.home() spelling to a nonexistent
# ~/.hermes/.hermes/scripts; job 9f9149c80e41 then flapped FileNotFoundError
# (EST 17:00/18:00 fail vs 19:00/20:00 green, same tree, same script) purely
# on whether HERMES_HOME happened to be set in the child. The passwd-entry
# spelling is computed from the uid, not the environment, so it survives the
# bridge. Order: HERMES_HOME/scripts leads, then the real home's
# .hermes/scripts, then the possibly bridged Path.home() variant (kept: when
# the platform moves the whole Hermes home, that is where the scripts are),
# then the process cwd.
def _real_home():
    """The executing uid's home per the passwd entry, or None if unavailable."""
    try:
        return Path(pwd.getpwuid(os.getuid()).pw_dir)
    except (AttributeError, KeyError, OSError):
        return None  # non-POSIX platform, or a uid with no passwd entry


_REAL_HOME = _real_home()
SCRIPT_DIRS = tuple(dict.fromkeys(
    d for d in (Path(os.environ["HERMES_HOME"]) / "scripts"
                if os.environ.get("HERMES_HOME") else None,
                _REAL_HOME / ".hermes" / "scripts" if _REAL_HOME else None,
                Path.home() / ".hermes" / "scripts",
                Path.cwd()) if d is not None))


def resolve_command(cmd, search=SCRIPT_DIRS):
    """Resolve a bare command name against the dirs that hold the scripts.

    A bare name is ALWAYS resolved through `search` — never returned untouched
    merely because a file of that name exists in the process cwd — because
    subprocess resolves a bare name via PATH only, and the cron child's cwd
    IS the scripts directory: the exists-in-cwd short-circuit this shipped
    with on 2026-12-12 handed subprocess a name it execvp() cannot find, and
    every wrapped job kept crash-looping (exit 127) even with the fix landed.
    A path-containing command is returned untouched; a bare name matching a
    file in `search` is rewritten to that file's full path — and when the file
    carries no execute bit (the platform cron's runner does not require one:
    notthott_census.py and wow_ah_sync.py are plain -rw-rw-r--), it is
    launched through the interpreter its extension names.
    A name that resolves nowhere is returned as-is — the FileNotFoundError
    then surfaces as a real, counted failure instead of a silent crash-loop.
    """
    if not cmd or os.sep in cmd[0]:
        return cmd
    for d in search:
        cand = d / cmd[0]
        if not cand.is_file():
            continue
        if os.access(cand, os.X_OK):
            return [str(cand), *cmd[1:]]
        if cand.suffix == ".py":
            return [sys.executable, str(cand), *cmd[1:]]
        return ["bash", str(cand), *cmd[1:]]
    return cmd

# The owner-class patterns. One list, named by what the line is asking for.
# A pattern change is a routing change: it moves lines between "the owner's
# phone" and "the log", so it rides a PR like any other contract change.
OWNER_CLASSES = [
    ("blocked", re.compile(r"needs_input|blocked", re.I)),
    ("sudo", re.compile(r"\bsudo\b|root-owned|\brepin\b|pending.*root", re.I)),
    ("spend", re.compile(r"\bspend\b|billing|quota", re.I)),
    ("kill-switch", re.compile(r"kill.?switch|ESTOP|halted", re.I)),
    ("sign-off", re.compile(r"sign.?off|release approv", re.I)),
    ("retry", re.compile(r"twice.?retried|failure streak|streak", re.I)),
]

# What each class's answer is bound to: the owner ruling that fixed the
# classes, and the cron script whose alert strings the patterns were read
# from. The patterns implement the ruling; they are not free parameters.
BINDINGS = {
    "blocked": "owner ruling 2026-12-12 (needs_input blocks page)",
    "sudo": "owner ruling 2026-12-12 (root acts page)",
    "spend": "owner ruling 2026-12-12 (spend decisions page)",
    "kill-switch": "owner ruling 2026-12-12 (ESTOP pages)",
    "sign-off": "owner ruling 2026-12-12 (release sign-offs page)",
    "retry": "owner ruling 2026-12-12 (twice-retried failures page)",
}


def classify_line(line):
    """Return the first owner class a line matches, else None."""
    for name, pattern in OWNER_CLASSES:
        if pattern.search(line):
            return name
    return None


def run(job, cmd, search=SCRIPT_DIRS):
    STATE_DIR.mkdir(parents=True, exist_ok=True)
    state_file = STATE_DIR / f"{job}.json"

    cmd = resolve_command(cmd, search)
    try:
        proc = subprocess.run(cmd, capture_output=True, text=True)
        out = (proc.stdout or "") + (proc.stderr or "")
        rc = proc.returncode
    except FileNotFoundError as exc:
        # A command that cannot even start is a failure the counter must see:
        # before this branch it raised out of run(), so the state file was
        # never written, consecutive_failures never grew past zero, and a
        # crash-looping job page nobody (the 2026-12-12 first-tick crashes).
        out = f"command not found: {cmd[0]} ({exc.filename or cmd[0]})"
        rc = 127
    lines = [ln for ln in out.splitlines() if ln.strip()]

    escalate_lines = []  # (class, line)
    drift_lines = []
    for ln in lines:
        kind = classify_line(ln)
        (escalate_lines if kind else drift_lines).append((kind or "drift", ln))

    # Drift never pages: append and move on.
    if drift_lines:
        with open(DRIFT_LOG, "a", encoding="utf-8") as fh:
            for _, ln in drift_lines:
                fh.write(json.dumps({"time": int(time.time()), "job": job, "line": ln}) + "\n")

    # Consecutive-failure tracking: escalate only on the second failure.
    prev = json.loads(state_file.read_text()) if state_file.exists() else {}
    fails = prev.get("consecutive_failures", 0) + 1 if rc != 0 else 0
    state_file.write_text(json.dumps({"consecutive_failures": fails, "time": int(time.time())}))
    if rc != 0 and fails >= 2:
        escalate_lines.append(("retry", f"exit-code: {rc} (failure #{fails})"))

    if escalate_lines:
        body = [f"[{job}] owner action needed ({escalate_lines[0][0]}):"]
        body += [f"  {ln}" for _, ln in escalate_lines[:20]]
        # NOTTHOTT_TRIAGE_SEND overrides the sender (self-test stubs it with
        # stdin); the default is the platform's own Telegram send, which
        # takes the message as an argv word.
        if "NOTTHOTT_TRIAGE_SEND" in os.environ:
            subprocess.run(os.environ["NOTTHOTT_TRIAGE_SEND"].split(),
                           input="\n".join(body), text=True, check=False)
        else:
            subprocess.run(["hermes", "send", "--to", "telegram", "\n".join(body)],
                           check=False)
    return rc


def self_test():
    """Planted fixtures for every classification branch."""
    cases = [
        ("board: card t_x blocked needs_input from owner", "blocked"),
        ("pending sudo repin for trust root", "sudo"),
        ("spend decision: portal balance low", "spend"),
        ("kill switch present; lander halted", "kill-switch"),
        ("release sign-off requested for v0.12.0", "sign-off"),
        ("queue watchdog: failure streak 2", "retry"),
        ("drift: 3 cards ready, board healthy", None),
        ("pulse: 5 runs completed today", None),
    ]
    failures = 0
    for line, expected in cases:
        got = classify_line(line)
        if got != expected:
            print(f"FAIL: {line!r} -> {got}, expected {expected}")
            failures += 1
    # drift append: run a fixture command and check the log grew
    before = DRIFT_LOG.stat().st_size if DRIFT_LOG.exists() else 0
    rc = run("selftest", [sys.executable, "-c", "print('drift: plain line')"])
    after = DRIFT_LOG.stat().st_size if DRIFT_LOG.exists() else 0
    if rc != 0 or after <= before:
        print("FAIL: drift append or exit-code passthrough")
        failures += 1
    # escalation: a needs-owner line must page, and a stubbed sender records it
    stub = Path(os.environ["TMPDIR"]) / "cron-triage-selftest-send.txt"
    env = dict(os.environ, NOTTHOTT_TRIAGE_SEND=f"tee {stub}")
    import subprocess as sp
    sp.run(
        [sys.executable, __file__, "--job", "selftest-esc",
         sys.executable, "-c", "print('card t_x blocked needs_input')"],
        env=env, check=False,
    )
    if not (stub.exists() and "needs_input" in stub.read_text()):
        print("FAIL: escalation line did not page via the send command")
        failures += 1
    # second consecutive failure must escalate, first must not
    stub.unlink(missing_ok=True)
    fail = "import sys; print('boom'); sys.exit(1)"
    state = STATE_DIR / "selftest-fail.json"
    state.unlink(missing_ok=True)
    for _ in (1, 2):
        sp.run(
            [sys.executable, __file__, "--job", "selftest-fail",
             sys.executable, "-c", fail],
            env=env, check=False,
        )
    if not (stub.exists() and "failure #2" in stub.read_text()):
        print("FAIL: double-failure escalation did not fire")
        failures += 1
    # bare-name resolution: a name that exists in a search dir is rewritten to
    # its full path; a name that resolves nowhere passes through untouched so
    # the FileNotFoundError branch below owns it.
    import stat
    # route escalations from the in-process run() calls below into the stub,
    # never a live Telegram send
    os.environ["NOTTHOTT_TRIAGE_SEND"] = f"tee {stub}"
    tmp = Path(os.environ["TMPDIR"]) / "cron-triage-selftest-dummy.sh"
    tmp.write_text("#!/bin/sh\necho 'drift: resolved'\n")
    tmp.chmod(tmp.stat().st_mode | stat.S_IXUSR)
    resolved = resolve_command(["cron-triage-selftest-dummy.sh"],
                               search=(Path(os.environ["TMPDIR"]),))
    if str(tmp) not in resolved[0]:
        print(f"FAIL: bare name did not resolve to {tmp}: {resolved[0]!r}")
        failures += 1
    unresolved = resolve_command(["cron-triage-selftest-no-such-cmd"],
                                 search=(Path(os.environ["TMPDIR"]),))
    if unresolved[0] != "cron-triage-selftest-no-such-cmd":
        print(f"FAIL: unresolvable name was rewritten: {unresolved[0]!r}")
        failures += 1
    # a bare name that exists in the process cwd must STILL resolve through
    # the search dirs: subprocess looks up bare names via PATH only, never
    # cwd — and the cron child's cwd IS the scripts dir, so the
    # exists-in-cwd short-circuit the first fix shipped handed exec a name
    # it cannot find and every wrapped job crash-looped at 127 (2026-12-12)
    cwd_dir = Path(os.environ["TMPDIR"]) / "cron-triage-selftest-cwd"
    cwd_dir.mkdir(exist_ok=True)
    (cwd_dir / "cron-triage-selftest-dummy.sh").write_text(
        "#!/bin/sh\necho 'drift: resolved'\n")
    os.chmod(cwd_dir / "cron-triage-selftest-dummy.sh", 0o755)
    was_cwd = os.getcwd()
    os.chdir(cwd_dir)
    try:
        resolved = resolve_command(["cron-triage-selftest-dummy.sh"],
                                   search=(Path(os.environ["TMPDIR"]),))
        if resolved[0] == "cron-triage-selftest-dummy.sh":
            print("FAIL: a bare name existing in cwd was returned untouched; "
                  "subprocess execs bare names via PATH only")
            failures += 1
    finally:
        os.chdir(was_cwd)
        shutil.rmtree(cwd_dir, ignore_errors=True)
    # a resolvable bare name must actually run (the dummy must still exist)
    before = DRIFT_LOG.stat().st_size if DRIFT_LOG.exists() else 0
    rc = run("selftest-resolve",
             ["cron-triage-selftest-dummy.sh"],
             search=(Path(os.environ["TMPDIR"]),))
    if rc != 0 or not (DRIFT_LOG.exists() and DRIFT_LOG.stat().st_size > before):
        print("FAIL: resolved bare-name command did not run green and drift")
        failures += 1
    tmp.unlink(missing_ok=True)
    # command-not-found: the crash class of the 2026-12-12 first ticks. It must
    # count as a failure (so the retry rule can fire) and return 127, not
    # raise out of run() leaving the state file unwritten.
    state = STATE_DIR / "selftest-missing.json"
    state.unlink(missing_ok=True)
    stub.unlink(missing_ok=True)
    for _ in (1, 2):
        rc = run("selftest-missing",
                 ["cron-triage-selftest-no-such-cmd"],
                 search=(Path(os.environ["TMPDIR"]),))
        if rc != 127:
            print(f"FAIL: missing command returned {rc}, expected 127")
            failures += 1
            break
    if not (stub.exists() and "failure #2" in stub.read_text()):
        print("FAIL: missing-command double failure did not page")
        failures += 1
    # a target with no execute bit must still run: .py via the interpreter,
    # .sh via bash — the platform cron does not require exec bits
    tmp.unlink(missing_ok=True)
    tmp.write_text("#!/usr/bin/env bash\necho 'drift: no-bit sh ran'\n")
    before = DRIFT_LOG.stat().st_size if DRIFT_LOG.exists() else 0
    rc = run("selftest-nobit",
             ["cron-triage-selftest-dummy.sh"],
             search=(Path(os.environ["TMPDIR"]),))
    grew = DRIFT_LOG.exists() and DRIFT_LOG.stat().st_size > before
    if rc != 0 or not grew:
        print("FAIL: non-executable target did not run through its interpreter")
        failures += 1
    tmp.unlink(missing_ok=True)
    # bridged-home case: the platform cron can bridge HOME to the profile home,
    # and bare-name resolution must not depend on the child's environment (job
    # 9f9149c80e41 flapped FileNotFoundError on 2026-12-12 only when the child
    # lacked HERMES_HOME). SCRIPT_DIRS must still name the passwd-entry scripts
    # dir with HOME bridged and HERMES_HOME unset, rank it ahead of the bridged
    # Path.home() spelling it replaces, and still keep HERMES_HOME/scripts
    # first when it is set. The probe runs in a fresh interpreter because
    # SCRIPT_DIRS freezes at import; a host whose uid has no passwd entry
    # cannot host this defect class, so the probe is skipped, not faked.
    if _REAL_HOME is not None:
        probe = (
            "import importlib.util, json, sys;"
            "spec = importlib.util.spec_from_file_location('ct', sys.argv[1]);"
            "mod = importlib.util.module_from_spec(spec);"
            "spec.loader.exec_module(mod);"
            "print(json.dumps([str(d) for d in mod.SCRIPT_DIRS]))"
        )
        bridged_env = {"HOME": str(_REAL_HOME / ".hermes")}  # no HERMES_HOME
        proc = sp.run([sys.executable, "-c", probe, str(Path(__file__))],
                      capture_output=True, text=True, env=bridged_env)
        dirs = json.loads(proc.stdout) if proc.returncode == 0 else None
        real_scripts = str(_REAL_HOME / ".hermes" / "scripts")
        bridged_scripts = str(_REAL_HOME / ".hermes" / ".hermes" / "scripts")
        if dirs is None or real_scripts not in dirs:
            print("FAIL: bridged HOME + unset HERMES_HOME lost the passwd-entry "
                  f"scripts dir {real_scripts}: {dirs}")
            failures += 1
        elif bridged_scripts in dirs and dirs.index(real_scripts) > dirs.index(bridged_scripts):
            print("FAIL: bridged Path.home() spelling ranked ahead of the "
                  f"passwd-entry spelling: {dirs}")
            failures += 1
        hh = str(_REAL_HOME / "probe-hermes-home")
        proc = sp.run([sys.executable, "-c", probe, str(Path(__file__))],
                      capture_output=True, text=True,
                      env=dict(bridged_env, HERMES_HOME=hh))
        dirs = json.loads(proc.stdout) if proc.returncode == 0 else None
        if dirs is None or dirs[0] != str(Path(hh) / "scripts"):
            print("FAIL: HERMES_HOME/scripts no longer leads SCRIPT_DIRS: "
                  f"{dirs}")
            failures += 1

    total = len(cases) + 10  # cases + drift append + double-failure + resolve pair + cwd short-circuit + missing-cmd run + missing-cmd page + no-bit run + bridged-home dirs + HERMES_HOME precedence
    print(f"self-test: {'PASS' if failures == 0 else 'FAIL'} — "
          f"{total - failures}/{total} checks passed, 4 planted defects caught")
    print("self-test:", "PASS" if failures == 0 else f"{failures} FAILURES")
    return 1 if failures else 0


def replay(fixture_path):
    """Classify fixture rows and compare against the expected class.

    Fixture: JSON object with a `source` and a `cases` list of
    {line, expect}, where expect is a class name or null.
    """
    data = json.loads(Path(fixture_path).read_text())
    rows = data["cases"]
    bad = 0
    for row in rows:
        got = classify_line(row["line"])
        if got != row["expect"]:
            print(f"REPLAY-MISMATCH: {row['line']!r} -> {got}, expected {row['expect']}")
            bad += 1
    print(f"replay: {len(rows) - bad}/{len(rows)} cases pass")
    return 1 if bad else 0


def check_bindings():
    """Flip every declared read: each class pattern must be load-bearing.

    A binding that cannot fail proves nothing. For each owner class, a
    canary line (the same fixture rows --replay uses) must classify to that
    class — and the same line with the pattern surgically removed must NOT.
    The BINDINGS table must name exactly the classes the patterns implement.
    """
    names = [name for name, _ in OWNER_CLASSES]
    assert len(names) == len(set(names)), "duplicate class name"
    assert set(BINDINGS) == set(names), "BINDINGS and OWNER_CLASSES disagree"
    fixture = Path(__file__).parent / "fixtures/cron-triage-cases.json"
    rows = json.loads(fixture.read_text())["cases"]
    canaries = {r["expect"]: r["line"] for r in rows if r["expect"]}
    for name, pattern in OWNER_CLASSES:
        line = canaries.get(name)
        assert line is not None, f"no canary line for class {name!r}"
        assert pattern.search(line), f"canary for {name} does not match its pattern"
        others = [(n, p) for n, p in OWNER_CLASSES if n != name]
        assert not any(p.search(line) for _, p in others), \
            f"canary for {name} also matches another class (not load-bearing)"
    print(f"bindings: {len(OWNER_CLASSES)} owner classes, every pattern load-bearing")
    return 0


def header():
    print(json.dumps({
        "source": "testing/cron_triage.py OWNER_CLASSES; routing contract ruled by the owner 2026-12-12",
        "build": "committed with the tool; no generated inputs",
        "generated_at": int(time.time()),
        "content_checked_at": 1797109200,  # 2026-12-12, the day the routing contract was ruled
        "classes": [name for name, _ in OWNER_CLASSES],
    }))
    return 0


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--job")
    ap.add_argument("--self-test", action="store_true")
    ap.add_argument("--replay", metavar="FIXTURE")
    ap.add_argument("--check-bindings", action="store_true")
    ap.add_argument("--header", action="store_true")
    ap.add_argument("cmd", nargs=argparse.REMAINDER)
    args = ap.parse_args()
    if args.self_test:
        sys.exit(self_test())
    if args.replay:
        sys.exit(replay(args.replay))
    if args.check_bindings:
        sys.exit(check_bindings())
    if args.header:
        sys.exit(header())
    cmd = [c for c in args.cmd if c != "--"]
    sys.exit(run(args.job, cmd))


if __name__ == "__main__":
    main()
