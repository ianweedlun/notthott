"""Black-box tests for the toolkit CI test runner."""

import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time
import unittest

RUNNER = Path(__file__).with_name("run_unittest_parallel.py").resolve()


class ParallelRunnerTest(unittest.TestCase):
    def setUp(self):
        self.root = Path(self.enterContext(tempfile.TemporaryDirectory()))
        self.tests = self.root / "tests"
        self.tests.mkdir()
        (self.tests / "__init__.py").touch()

    def module(self, name, count=1, body="pass"):
        methods = "".join(f"    def test_{i}(self):\n        {body}\n" for i in range(count))
        (self.tests / f"test_{name}.py").write_text(
            "import time\nimport unittest\n\nclass Sample(unittest.TestCase):\n" + methods,
            encoding="utf-8",
        )

    def run_runner(self, *args):
        return subprocess.run(
            [sys.executable, str(RUNNER), "--root", str(self.root), *args],
            env=dict(os.environ, PYTHONDONTWRITEBYTECODE="1"),
            capture_output=True, text=True, timeout=14,
        )

    def test_all_modules_pass_in_sorted_order(self):
        for name, count in zip("edcba", (2, 3, 1, 4, 1)):
            self.module(name, count)
        result = self.run_runner("--jobs", "4")
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("modules=5/5 tests=11 failed_modules=0", result.stdout)
        self.assertEqual([line.split()[0] for line in result.stdout.splitlines()[:-1]],
                         [f"test_{name}" for name in "abcde"])

    def test_failure_does_not_stop_other_modules(self):
        for name in "bcde":
            self.module(name)
        self.module("a_failure", body="self.fail('deliberate')")
        result = self.run_runner("--jobs", "1")
        self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
        self.assertIn("test_a_failure rc=1 tests=1", result.stdout)
        self.assertIn("AssertionError: deliberate", result.stdout)
        self.assertIn("modules=5/5 tests=5 failed_modules=1", result.stdout)

    def test_timeout_reaps_module_and_cleans_tmpdir(self):
        (self.tests / "test_timeout.py").write_text(
            "import os, tempfile, time, unittest\n"
            "from pathlib import Path\n"
            "class Sample(unittest.TestCase):\n"
            "    def test_wait(self):\n"
            "        Path('child').write_text(f'{os.getpid()}\\n{tempfile.gettempdir()}')\n"
            "        print('started sleeping', flush=True)\n"
            "        time.sleep(3)\n",
            encoding="utf-8",
        )
        result = self.run_runner("--timeout", "1")
        self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("test_timeout rc=", result.stdout)
        self.assertIn("timeout after 1s", result.stdout)
        self.assertIn("started sleeping", result.stdout)
        self.assertIn("modules=1/1 tests=0 failed_modules=1", result.stdout)
        pid, tmpdir = (self.root / "child").read_text().splitlines()
        self.assertFalse(Path(tmpdir).exists())
        with self.assertRaises(ProcessLookupError):
            os.kill(int(pid), 0)

    def test_no_matching_modules_fails_closed(self):
        result = self.run_runner()
        self.assertEqual(result.returncode, 2, result.stdout + result.stderr)
        self.assertIn("no test modules", result.stderr)

    def test_modules_run_in_parallel(self):
        for name in "abcd":
            self.module(name, body="time.sleep(0.4)")
        started = time.monotonic()
        result = self.run_runner("--jobs", "4")
        elapsed = time.monotonic() - started
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("modules=4/4 tests=4 failed_modules=0", result.stdout)
        self.assertLess(elapsed, 1.3)

    def test_exit_zero_without_unittest_summary_is_failure(self):
        self.module("pass")
        (self.tests / "test_silent.py").write_text("raise SystemExit(0)\n", encoding="utf-8")
        result = self.run_runner()
        self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
        self.assertIn("modules=2/2 tests=1 failed_modules=1", result.stdout)
        self.assertIn("missing successful unittest summary", result.stdout)

    def test_pattern_ignores_outside_symlink_and_accepts_skips(self):
        self.module("selected", body="self.skipTest('allowed')")
        self.module("other", body="self.fail('not selected')")
        outside = self.root / "outside.py"
        outside.touch()
        (self.tests / "test_selected_external.py").symlink_to(outside)
        result = self.run_runner("--pattern", "test_selected*.py")
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("modules=1/1 tests=1 failed_modules=0", result.stdout)


if __name__ == "__main__":
    unittest.main()
