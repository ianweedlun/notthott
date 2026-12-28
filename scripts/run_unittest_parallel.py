#!/usr/bin/env python3
"""Run toolkit unittest modules in isolated processes and report their totals."""

import argparse
import concurrent.futures
import glob
import os
import re
import subprocess
import sys
import tempfile
import time


SUMMARY = re.compile(
    r"^-{70}\nRan (\d+) tests? in [^\n]+\n\n"
    r"(OK|FAILED)(?: \([^\n]*\))?$",
    re.MULTILINE,
)


def run_module(root, module, timeout):
    started = time.monotonic()
    pythonpath = os.environ.get("PYTHONPATH")
    env = dict(os.environ, PYTHONPATH=root + (os.pathsep + pythonpath if pythonpath else ""),
               PYTHONDONTWRITEBYTECODE="1")
    tests = 0
    detail = ""
    try:
        # TemporaryDirectory removes the module's entire scratch tree on exit.
        with tempfile.TemporaryDirectory(prefix="unit-") as env["TMPDIR"]:
            result = subprocess.run(
                [sys.executable, "-m", "unittest", f"tests.{module}"],
                cwd=root, env=env, capture_output=True, text=True, timeout=timeout,
                errors="replace",
            )
        summary = SUMMARY.search(result.stderr) or SUMMARY.search(result.stdout)
        if summary:
            tests = int(summary[1])
        rc = result.returncode
        if rc:
            detail = result.stderr or result.stdout
        elif not summary or summary[2] != "OK":
            rc = 1
            detail = "missing successful unittest summary\n" + (result.stderr or result.stdout)
    except subprocess.TimeoutExpired as exc:
        # subprocess.run has already killed and waited for the direct child.
        rc = 124
        partial = (exc.stderr or b"") + b"\n" + (exc.stdout or b"")
        detail = f"timeout after {timeout}s\n" + partial.decode(errors="replace").strip()
    except OSError as exc:
        rc = 1
        detail = str(exc)
    return rc, tests, time.monotonic() - started, detail


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", default="toolkit")
    parser.add_argument("--jobs", type=int, default=min(8, os.cpu_count() or 4))
    parser.add_argument("--timeout", type=int, default=240)
    parser.add_argument("--pattern", default="test_*.py")
    args = parser.parse_args(argv)
    if args.jobs < 1 or args.timeout < 1:
        parser.error("--jobs and --timeout must be positive")
    if os.path.basename(args.pattern) != args.pattern:
        parser.error("--pattern must match filenames in tests/")

    root = os.path.abspath(args.root)
    tests_dir = os.path.realpath(os.path.join(root, "tests"))
    modules = sorted(
        os.path.basename(path)[:-3]
        for path in glob.glob(os.path.join(glob.escape(tests_dir), args.pattern))
        if path.endswith(".py") and os.path.isfile(path)
        and os.path.commonpath((tests_dir, os.path.realpath(path))) == tests_dir
    )
    if not modules:
        print(f"no test modules match {args.pattern!r} in {tests_dir}", file=sys.stderr)
        return 2

    started = time.monotonic()
    completed = total_tests = failed = 0
    with concurrent.futures.ThreadPoolExecutor(max_workers=args.jobs) as executor:
        futures = {module: executor.submit(run_module, root, module, args.timeout)
                   for module in modules}
        for module, future in futures.items():
            rc, tests, seconds, detail = future.result()
            completed += 1
            total_tests += tests
            print(f"{module} rc={rc} tests={tests} seconds={seconds:.2f}")
            if rc:
                failed += 1
                lines = detail.splitlines()
                if len(lines) > 15:
                    lines = lines[:1] + lines[-14:]
                for line in lines:
                    print(f"  {line}")

    print(f"UNIT_PARALLEL_SUMMARY modules={completed}/{len(modules)} tests={total_tests} "
          f"failed_modules={failed} wall_seconds={time.monotonic() - started:.2f}")
    if completed != len(modules) or total_tests == 0:
        return 2
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
