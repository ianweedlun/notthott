"""Hermetic offline unit tests for scripts/cd (redact, common, release_wave, cd_binary, pg_apply).

Run from repo root:
    env -u NOTTHOTT_DSN python3 -m unittest discover -s scripts/cd -v

Every filesystem/SQLite operation uses TemporaryDirectory workspaces cleaned up on exit.
No test touches prod PG, systemctl, git network/worktrees, or real Kanban boards.
"""
from __future__ import annotations

import hashlib
import io
import json
import os
import sqlite3
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
REPO_ROOT = os.path.abspath(os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", ".."))

import common  # noqa: E402
import redact as redact_mod  # noqa: E402
from redact import redact, register_secret  # noqa: E402
import release_wave as rw_mod  # noqa: E402
import cd_binary as cb  # noqa: E402
import pg_apply as pa  # noqa: E402

URL_DSN = "postgresql://notthott:TopSecret123@127.0.0.1:5432/oracle_v3_gqfill_f882c777"
KW_DSN = "host=127.0.0.1 port=5432 user=notthott password=TopSecret123 dbname=oracle_v3_gqfill_f882c777"
GO_HELP_CORE_INGEST = """Usage of ingest:
  -allow-prod-vault-ingest
    	allow --apply on prod DB (requires --confirm-db)
  -apply
    	write to the database (default: dry-run)
  -confirm-db string
    	must equal prod DB name on prod
  -statement-timeout duration
    	PostgreSQL statement_timeout (default 1m0s)
"""
GO_HELP_CORE_RUN = """Usage of run:
  -allow-prod-ledger-run
    	allow --apply on prod DB (requires --confirm-db)
  -apply
    	write to the database (default: dry-run)
  -confirm-db string
    	must equal prod DB name on prod
  -statement-timeout duration
    	PostgreSQL statement_timeout (default 1m0s)
"""


def _rtext(p: str) -> str:
    with open(p, encoding="utf-8") as f:
        return f.read()


def _rbytes(p: str) -> bytes:
    with open(p, "rb") as f:
        return f.read()


class TempDirTestCase(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory(prefix="cd-unit-")
        self.tmp = self._tmp.name
        self.addCleanup(self._tmp.cleanup)
        redact_mod.clear_registered_secrets()
        self.addCleanup(redact_mod.clear_registered_secrets)


def make_kanban_db(path: str) -> None:
    con = sqlite3.connect(path)
    con.execute("CREATE TABLE tasks (id TEXT PRIMARY KEY, body TEXT, status TEXT, assignee TEXT)")
    con.commit()
    con.close()


class TestRedact(TempDirTestCase):
    def test_url_and_keyword_password_masked(self):
        s = f"failed with dsn {URL_DSN} and conninfo {KW_DSN}"
        out = redact(s)
        self.assertNotIn("TopSecret123", out)
        self.assertNotIn("postgresql://", out)
        self.assertIn("[REDACTED_DSN]", out)
        self.assertEqual(redact(out), out)  # idempotent

    def test_dsn_flag_and_registered_secret_masked(self):
        register_secret("custom-secret-connstring-98765")
        s = "run --dsn " + URL_DSN + " or --dsn=postgres://u:p@h/db and custom-secret-connstring-98765"
        out = redact(s)
        for bad in ("TopSecret123", "postgresql://", "postgres://", "custom-secret-connstring-98765"):
            self.assertNotIn(bad, out)
        self.assertIn("--dsn [REDACTED_DSN]", out)


class TestCommon(TempDirTestCase):
    def test_psql_env_url_and_keyword(self):
        e1 = common.psql_env(URL_DSN + "?sslmode=disable")
        self.assertEqual(e1["PGHOST"], "127.0.0.1")
        self.assertEqual(e1["PGPORT"], "5432")
        self.assertEqual(e1["PGUSER"], "notthott")
        self.assertEqual(e1["PGPASSWORD"], "TopSecret123")
        self.assertEqual(e1["PGDATABASE"], "oracle_v3_gqfill_f882c777")
        self.assertEqual(e1["PGSSLMODE"], "disable")

        kw = "host=/var/run/postgresql dbname=oracle_v3_gqfill_f882c777 user=u password='*** pass' sslmode=disable"
        e2 = common.psql_env(kw)
        self.assertEqual(e2["PGPASSWORD"], "*** pass")
        self.assertEqual(e2["PGHOST"], "/var/run/postgresql")
        self.assertEqual(e2["PGDATABASE"], "oracle_v3_gqfill_f882c777")

    def test_psql_ro_never_puts_dsn_on_argv_and_redacts_errors(self):
        calls = []

        def fake_runner(cmd, timeout=None, cwd=None, env=None, input_text=None):
            calls.append((cmd, env))
            if len(calls) == 1:
                return 0, "42\n", ""
            return 1, "", f"FATAL: password authentication failed for {URL_DSN} password=TopSecret123"

        out = common.psql_ro("SELECT 42", dsn=URL_DSN, runner=fake_runner)
        self.assertEqual(out, "42")
        cmd, env = calls[0]
        joined = " ".join(cmd)
        self.assertNotIn("TopSecret123", joined)
        self.assertNotIn("postgresql://", joined)
        self.assertIn("-v", cmd)
        self.assertIn("ON_ERROR_STOP=1", cmd)
        self.assertIn("-X", cmd)
        self.assertIn("-t", cmd)
        self.assertIn("-A", cmd)
        self.assertNotIn("-d", cmd)
        self.assertEqual(env["PGPASSWORD"], "TopSecret123")
        self.assertEqual(env["PGOPTIONS"], "-c statement_timeout=60000")

        with self.assertRaises(RuntimeError) as cm:
            common.psql_ro("SELECT 1", dsn=URL_DSN, runner=fake_runner)
        msg = str(cm.exception)
        self.assertNotIn("TopSecret123", msg)
        self.assertNotIn("postgresql://", msg)

    def test_common_run_redacts_stdout_stderr_and_exception(self):
        def fake_runner(cmd, timeout=None, cwd=None, env=None, input_text=None):
            return 2, f"out {URL_DSN}", f"err --dsn {URL_DSN} password=TopSecret123"

        rc, out, err = common.run(["echo", "--dsn", URL_DSN], check=False, runner=fake_runner)
        self.assertEqual(rc, 2)
        self.assertNotIn("TopSecret123", out + err)
        self.assertNotIn("postgresql://", out + err)
        with self.assertRaises(RuntimeError) as cm:
            common.run(["tool", "--dsn", URL_DSN], check=True, runner=fake_runner)
        self.assertNotIn("TopSecret123", str(cm.exception))
        self.assertNotIn("postgresql://", str(cm.exception))

    def test_dwight_running_readonly_sqlite(self):
        db = os.path.join(self.tmp, "kanban.db")
        make_kanban_db(db)
        con = sqlite3.connect(db)
        con.executemany("INSERT INTO tasks VALUES (?,?,?,?)", [
            ("t_1", "x", "running", "dwight"),
            ("t_2", "y", "done", "dwight"),
            ("t_3", "z", "running", "bender"),
        ])
        con.commit()
        con.close()
        self.assertEqual(common.dwight_running(db), 1)
        missing = os.path.join(self.tmp, "does-not-exist.db")
        with self.assertRaises(sqlite3.OperationalError):
            common.dwight_running(missing)
        self.assertFalse(os.path.exists(missing))  # mode=ro never creates a file


class TestReleaseWave(TempDirTestCase):
    def setUp(self):
        super().setUp()
        self.db = os.path.join(self.tmp, "kanban.db")
        make_kanban_db(self.db)
        self.waves = os.path.join(self.tmp, "waves")
        os.makedirs(self.waves)
        self.wave = {
            "marker": "[cd-wave:1B]",
            "title": "Wave 1B tasks",
            "body": "Do wave 1B work.",
            "assignee": "bender",
            "skills": ["notthott", "github"],
            "parents": ["t_parent1"],
        }
        with open(os.path.join(self.waves, "1B.json"), "w") as f:
            json.dump(self.wave, f)

    def test_validation_rejects_bad_assignee_and_traversal(self):
        for bad_key in ("../1B", "a/b", "", "wave.json"):
            with self.assertRaises(ValueError):
                rw_mod.load_wave(bad_key, self.waves)
        bad = dict(self.wave, assignee="orchestrator")
        with open(os.path.join(self.waves, "bad.json"), "w") as f:
            json.dump(bad, f)
        with self.assertRaises(ValueError):
            rw_mod.load_wave("bad", self.waves)
        with self.assertRaises(FileNotFoundError):
            rw_mod.load_wave("nonexistent", self.waves)

    def test_dry_run_no_side_effects(self):
        res = rw_mod.release_wave("1B", self.waves, self.db, dry_run=True)
        self.assertFalse(res["released"])
        self.assertTrue(res["would_create"])
        con = sqlite3.connect(self.db)
        self.assertEqual(con.execute("SELECT count(*) FROM tasks").fetchone()[0], 0)
        con.close()

    def test_fake_hermes_cli_on_path_idempotent_reuse(self):
        bindir = os.path.join(self.tmp, "bin")
        os.makedirs(bindir)
        fake = os.path.join(bindir, "hermes")
        with open(fake, "w") as f:
            f.write(
                "#!/usr/bin/python3\n"
                "import json, os, sqlite3, sys\n"
                "args = sys.argv[1:]\n"
                "db = os.environ['FAKE_KANBAN_DB']\n"
                "if args[:4] != ['kanban', '--board', 'notthott', 'create']:\n"
                "    sys.stderr.write('unexpected args: ' + repr(args) + '\\n'); sys.exit(2)\n"
                "body = args[args.index('--body') + 1]\n"
                "if '--assignee' not in args or args[args.index('--assignee')+1] != 'bender':\n"
                "    sys.stderr.write('missing assignee\\n'); sys.exit(3)\n"
                "con = sqlite3.connect(db)\n"
                "con.execute(\"INSERT INTO tasks VALUES ('t_fake12345', ?, 'ready', 'bender')\", (body,))\n"
                "con.commit(); con.close()\n"
                "print(json.dumps({'id': 't_fake12345'}))\n"
            )
        os.chmod(fake, 0o755)
        old_path = os.environ.get("PATH", "")
        with mock.patch.dict(os.environ, {"PATH": bindir + os.pathsep + old_path, "FAKE_KANBAN_DB": self.db}):
            r1 = rw_mod.release_wave("1B", self.waves, self.db)  # default real subprocess runner
            r2 = rw_mod.release_wave("1B", self.waves, self.db)
        self.assertTrue(r1["released"])
        self.assertEqual(r1["task_id"], "t_fake12345")
        self.assertFalse(r2["released"])
        self.assertEqual(r2["existing_task_id"], "t_fake12345")
        con = sqlite3.connect(self.db)
        rows = con.execute("SELECT body, status FROM tasks").fetchall()
        con.close()
        self.assertEqual(len(rows), 1)
        self.assertIn("[cd-wave:1B]", rows[0][0])

    def test_archived_marker_does_not_block_and_runner_seam_works(self):
        con = sqlite3.connect(self.db)
        con.execute("INSERT INTO tasks VALUES ('t_old', 'archived [cd-wave:1B]', 'archived', 'bender')")
        con.commit()
        con.close()

        def fake_runner(cmd, timeout=None, cwd=None, env=None, input_text=None):
            self.assertIn("--parent", cmd)
            self.assertIn("t_parent1", cmd)
            self.assertIn("--skill", cmd)
            self.assertIn("github", cmd)
            con2 = sqlite3.connect(self.db)
            con2.execute("INSERT INTO tasks VALUES ('t_new99999', ?, 'ready', 'bender')", (cmd[cmd.index("--body") + 1],))
            con2.commit()
            con2.close()
            return 0, json.dumps({"task_id": "t_new99999"}) + "\n", ""

        r = rw_mod.release_wave("1B", self.waves, self.db, runner=fake_runner)
        self.assertTrue(r["released"])
        self.assertEqual(r["task_id"], "t_new99999")


class LocalFsRunner:
    """Fake runner executing ONLY safe local file ops in temp dirs, mocking everything else."""

    def __init__(self, wt: str, sha: str, old_sha: str, check_sha_new_ok=True, probe_ok=True,
                 dwight_cmds_block=False):
        self.wt = wt
        self.sha = sha
        self.old_sha = old_sha
        self.changed_files = "scripts/some_offline_tool.py\nhead/cmd/pgforeverdbcore/main.go\n"
        self.check_sha_new_ok = check_sha_new_ok
        self.probe_ok = probe_ok
        self.calls = []
        self.local_bins = {"cp", "install", "mv", "sha256sum", "diff"}

    def __call__(self, cmd, timeout=None, cwd=None, env=None, input_text=None):
        self.calls.append(list(cmd))
        exe = os.path.basename(cmd[0])
        joined = " ".join(cmd)
        if exe in self.local_bins:
            p = subprocess.run(cmd, capture_output=True, text=True, cwd=cwd, env=env)
            return p.returncode, p.stdout, p.stderr
        if exe == "git":
            if "rev-parse" in cmd:
                return 0, self.sha + "\n", ""
            if "merge-base" in cmd:
                return 0, "", ""
            if "worktree" in cmd and "add" in cmd:
                target = cmd[cmd.index("add") + 2]
                os.makedirs(os.path.join(target, "head"), exist_ok=True)
                os.makedirs(os.path.join(target, "scripts"), exist_ok=True)
                return 0, "", ""
            if "diff" in cmd:
                return 0, self.changed_files, ""
            return 0, "", ""
        if exe == "go":
            if "list" in cmd:
                return 0, f"{self.wt}/head/cmd/notthott-serve\n{self.wt}/head/internal/surfaces\n/usr/local/go/src/fmt\n", ""
            if "version" in cmd:
                return 0, f"{cmd[-1]}: path github.com/ianweedlun/notthott/head/cmd/notthott-serve\n", ""
            return 0, "", ""
        if exe == "systemctl":
            if "restart" in cmd:
                return 0, "", ""
            if "is-active" in cmd:
                return 0, "active\n", ""
            if "show" in cmd:
                return 0, "1234\n", ""
            return 0, "", ""
        if exe == "bash" and cmd[1].endswith("check-sha.sh"):
            target = cmd[2]
            ok = target == self.old_sha or self.check_sha_new_ok
            return (0 if ok else 1), f"verdict {'MATCH' if ok else 'MISMATCH'}\n", ""
        if exe == "python3" and cmd[1].endswith("qa_truth_probe.py"):
            return 0, "passed=9 failed=0\n" if self.probe_ok else "passed=7 failed=2\n", ""
        if exe == "curl":
            return 0, "", ""
        if exe == "ss":
            return 0, "LISTEN 0 511 127.0.0.1:8123 0.0.0.0:*\n", ""
        if exe == "journalctl":
            return 0, "started ok\n", ""
        if os.path.basename(cmd[0]) == "notthott-go.next" or (len(cmd) > 1 and cmd[1] == "reprohash"):
            return 0, json.dumps({"reprohash": "a" * 64}) + "\n", ""
        raise AssertionError(f"unexpected external command in hermetic test: {cmd}")


class TestCdBinary(TempDirTestCase):
    def setUp(self):
        super().setUp()
        self.sha = "b" * 64
        self.old_sha = "c" * 64
        self.serve = os.path.join(self.tmp, "serve")
        os.makedirs(os.path.join(self.serve, "go-bin"))
        os.makedirs(os.path.join(self.serve, "deploy", "head", "static"))
        os.makedirs(os.path.join(self.serve, "static"))
        os.makedirs(os.path.join(self.serve, "backups"))
        self.repo = os.path.join(self.tmp, "repo")
        os.makedirs(self.repo)
        self.gotmp = os.path.join(self.tmp, "gotmp")
        os.makedirs(self.gotmp)

        # Populate minimal static & deploy state on disk.
        for entry in cb.STATIC_FILES:
            p1 = os.path.join(self.serve, "static", entry)
            p2 = os.path.join(self.serve, "deploy", "head", "static", entry)
            if entry == "vendor":
                os.makedirs(p1, exist_ok=True)
                os.makedirs(p2, exist_ok=True)
            else:
                with open(p1, "w") as f1, open(p2, "w") as f2:
                    f1.write("static-v1")
                    f2.write("static-v1")
        self.bin_path = os.path.join(self.serve, "go-bin", "notthott-go")
        self.next_bin_path = os.path.join(self.serve, "go-bin", "notthott-go.next")
        with open(self.bin_path, "wb") as f:
            f.write(b"OLD_BINARY")
        os.chmod(self.bin_path, 0o755)
        with open(os.path.join(self.serve, "deploy.commit"), "w") as f:
            f.write(self.old_sha + "\n")
        with open(os.path.join(self.serve, "deploy.env"), "w") as f:
            f.write(f"NOTTHOTT_CODE_SHA={self.old_sha}\nNOTTHOTT_RELEASE_INDEX=/path/keep.json\n")
        with open(os.path.join(self.serve, "canon-reprohash"), "w") as f:
            f.write("a" * 64 + "\n")
        with open(os.path.join(self.serve, "check-sha.sh"), "w") as f:
            f.write("#!/bin/bash\n")  # never executed directly; bash cmd mocked by runner

        # Wrap LocalFsRunner to simulate go build output binary and keep static unchanged on checkout.
        self.base_runner = LocalFsRunner("", self.sha, self.old_sha)
        def runner(cmd, timeout=None, cwd=None, env=None, input_text=None):
            exe = os.path.basename(cmd[0])
            if exe == "git" and "worktree" in cmd and "add" in cmd:
                target = cmd[cmd.index("add") + 2]
                os.makedirs(os.path.join(target, "head"), exist_ok=True)
                os.makedirs(os.path.join(target, "scripts"), exist_ok=True)
                self.base_runner.wt = target
                return 0, "", ""
            if exe == "go" and "build" in cmd:
                # Build output is notthott-go.next in deploy dir (next_bin arg after -o).
                out_bin = cmd[cmd.index("-o") + 1]
                with open(out_bin, "wb") as bf:
                    bf.write(b"NEW_BINARY")
                os.chmod(out_bin, 0o755)
                return 0, "", ""
            if exe == "git" and "checkout" in cmd:
                return 0, "", ""
            return self.base_runner(cmd, timeout=timeout, cwd=cwd, env=env, input_text=input_text)
        self.runner = runner

    def test_pure_helpers(self):
        self.assertEqual(cb.validate_sha("A" * 64), "a" * 64)
        for bad in ("abc", "g" * 64, "", "b" * 40):
            with self.assertRaises(ValueError):
                cb.validate_sha(bad)
        wt = self.tmp
        dirs = cb.filter_repo_dirs(f"{wt}/head/cmd/notthott-serve\n{wt}/head/internal/a\n/usr/lib/go/src/net\n", wt)
        self.assertEqual(dirs, ["head/cmd/notthott-serve", "head/internal/a"])
        self.assertEqual(cb.is_server_affecting(["scripts/x.py", "head/cmd/pgforeverdbloot/main.go"], dirs), [])
        self.assertTrue(cb.is_server_affecting(["head/internal/a/x.go"], dirs))
        self.assertTrue(cb.is_server_affecting(["head/static/app.css"], dirs))
        env_txt = cb.update_deploy_env_text("A=1\nNOTTHOTT_CODE_SHA=old\nB=2\n", "d" * 64)
        self.assertEqual(env_txt, f"A=1\nNOTTHOTT_CODE_SHA={'d'*64}\nB=2\n")

    def test_dry_run_and_already_deployed_and_offline_skip(self):
        plan = cb.run_cutover(self.sha, dry_run=True, runner=lambda *a, **k: self.fail("no runner in dry-run"))
        self.assertEqual(plan["status"], "DRY_RUN")

        # ALREADY_DEPLOYED
        with open(os.path.join(self.serve, "deploy.commit"), "w") as f:
            f.write(self.sha + "\n")
        res = cb.run_cutover(self.sha, runner=self.runner, serve_dir=self.serve, repo=self.repo, gotmp=self.gotmp, dwight_fn=lambda: 5)
        self.assertEqual(res["status"], "ALREADY_DEPLOYED")

        # OFFLINE_ONLY_NO_DEPLOY (offline runner diff paths, not server affecting)
        with open(os.path.join(self.serve, "deploy.commit"), "w") as f:
            f.write(self.old_sha + "\n")
        res = cb.run_cutover(self.sha, runner=self.runner, serve_dir=self.serve, repo=self.repo, gotmp=self.gotmp, dwight_fn=lambda: 0)
        self.assertEqual(res["status"], "OFFLINE_ONLY_NO_DEPLOY")
        self.assertFalse(any(c[0] == "systemctl" and "restart" in c for c in self.base_runner.calls))
        self.assertEqual(os.listdir(self.gotmp), [])  # temp worktree cleaned up

    def test_refuses_during_dwight_qa(self):
        def srv_runner(cmd, timeout=None, cwd=None, env=None, input_text=None):
            if cmd[0] == "git" and "diff" in cmd:
                self.base_runner.calls.append(cmd)
                return 0, "head/internal/surfaces/x.go\n", ""
            return self.runner(cmd, timeout=timeout, cwd=cwd, env=env, input_text=input_text)

        with self.assertRaises(RuntimeError) as cm:
            cb.run_cutover(self.sha, runner=srv_runner, serve_dir=self.serve, repo=self.repo, gotmp=self.gotmp, dwight_fn=lambda: 1)
        self.assertIn("Dwight", str(cm.exception))
        self.assertFalse(any(c[0] == "systemctl" and "restart" in c for c in self.base_runner.calls))

    def test_deploy_success_and_rollback_on_postcheck_failure(self):
        with mock.patch.object(cb, "svc_dsn_from_proc", return_value=URL_DSN):
            # 1) Happy path: diff touching server dir so deploy proceeds.
            self.base_runner.changed_files = "head/internal/surfaces/x.go\n"
            res = cb.run_cutover(self.sha, runner=self.runner, serve_dir=self.serve, repo=self.repo,
                                 gotmp=self.gotmp, dwight_fn=lambda: 0)
            self.assertEqual(res["status"], "CUTOVER_OK")
            with open(self.bin_path, "rb") as f:
                self.assertEqual(f.read(), b"NEW_BINARY")
            self.assertEqual(_rtext(os.path.join(self.serve, "deploy.commit")).strip(), self.sha)
            self.assertIn(f"NOTTHOTT_CODE_SHA={self.sha}", _rtext(os.path.join(self.serve, "deploy.env")))
            self.assertIn("NOTTHOTT_RELEASE_INDEX=/path/keep.json", _rtext(os.path.join(self.serve, "deploy.env")))
            self.assertEqual(os.listdir(self.gotmp), [])

            # 2) Reset to OLD state and force check-sha failure on new sha -> full rollback.
            with open(self.bin_path, "wb") as f:
                f.write(b"OLD_BINARY")
            with open(os.path.join(self.serve, "deploy.commit"), "w") as f:
                f.write(self.old_sha + "\n")
            with open(os.path.join(self.serve, "deploy.env"), "w") as f:
                f.write(f"NOTTHOTT_CODE_SHA={self.old_sha}\nNOTTHOTT_RELEASE_INDEX=/path/keep.json\n")
            self.base_runner.check_sha_new_ok = False
            with self.assertRaises(RuntimeError) as cm:
                cb.run_cutover(self.sha, force=True, runner=self.runner, serve_dir=self.serve, repo=self.repo,
                              gotmp=self.gotmp, dwight_fn=lambda: 0)
            err_s = str(cm.exception)
            self.assertIn("rolled back", err_s)
            self.assertNotIn("TopSecret123", err_s)
            self.assertNotIn("postgresql://", err_s)
            self.assertEqual(_rbytes(self.bin_path), b"OLD_BINARY")
            self.assertEqual(_rtext(os.path.join(self.serve, "deploy.commit")).strip(), self.old_sha)
            self.assertIn(f"NOTTHOTT_CODE_SHA={self.old_sha}", _rtext(os.path.join(self.serve, "deploy.env")))
            self.assertEqual(os.listdir(self.gotmp), [])


class FakePgToolRunner:
    """Simulates pgforeverdbcore/pgforeverdbloot CLI and its effect on an in-memory DB state."""

    def __init__(self, tool="pgforeverdbcore", total_records=100, assertion_count=250,
                 registry_count=0, run_dry_ok=True):
        self.tool = tool
        self.total_records = total_records
        self.assertion_count = assertion_count
        self.registry_count = registry_count
        self.run_dry_ok = run_dry_ok
        self.state = {
            "source_registry": registry_count,
            "source_snapshots": 2,
            "source_records": 500,
            "statement_assertions": 1000,
            "statements": 4242,
        }
        self.ingested_once = False
        self.run_once = False
        self.ledger_statement_count_at_last_run = 1000
        self.exec_sqls = []
        self.tool_calls = []
        self.non_idempotent_second_ingest = False
        self.run_dry_missing_count = False
        self.assert_dsn_present = True

    def psql_ro(self, sql):
        if "information_schema.columns" in sql:
            return "guid\nkind\nentity_id\nproperty\nvalue_json\n"
        s = self.state
        return "|".join(str(s[k]) for k in (
            "source_registry", "source_snapshots", "source_records",
            "statement_assertions", "statements")) + "\n"

    def psql_exec(self, sql, dsn):
        self.assert_no_dsn_in_sql(sql)
        self.exec_sqls.append(sql)
        return ""

    @staticmethod
    def assert_no_dsn_in_sql(sql):
        assert "postgresql://" not in sql and "TopSecret" not in sql

    def digest(self):
        return "d" * 64

    def reprohash(self):
        return "a" * 64

    def runner(self, cmd, timeout=None, cwd=None, env=None, input_text=None):
        self.tool_calls.append(list(cmd))
        joined = " ".join(cmd)
        # Verify DSN only ever after --dsn flag for tool invocations (never raw extra args).
        if "--dsn" in cmd:
            di = cmd.index("--dsn")
            self.assert_cmd_dsn(cmd, di)
        if cmd[1:3] and cmd[1] in ("ingest", "run") and "--help" in cmd:
            if cmd[1] == "ingest":
                return 2, GO_HELP_CORE_INGEST.replace("-allow-prod-vault-ingest",
                       "-allow-prod-vault-ingest"), ""
            return 2, GO_HELP_CORE_RUN, ""
        sub = cmd[1]
        is_apply = "--apply" in cmd
        dsn_val = cmd[cmd.index("--dsn") + 1] if "--dsn" in cmd else ""
        assert dsn_val != "", f"missing DSN value in tool call: {cmd}"
        if sub == "ingest":
            base = {
                "command": "ingest", "apply": is_apply,
                "total_records": self.total_records, "assertion_count": self.assertion_count,
                "registry_count": self.registry_count, "skipped_identical": False,
            }
            if not is_apply:
                return 0, json.dumps(base) + "\n", ""
            if not self.ingested_once:
                self.state["source_registry"] += 1
                self.state["source_snapshots"] += 1
                self.state["source_records"] += self.total_records
                self.ingested_once = True
                return 0, json.dumps(dict(base, skipped_identical=False)) + "\n", ""
            if self.non_idempotent_second_ingest:
                self.state["source_records"] += 7
                return 0, json.dumps(dict(base, skipped_identical=False)) + "\n", ""
            return 0, json.dumps(dict(base, skipped_identical=True)) + "\n", ""
        else:
            if not is_apply:
                if not self.run_dry_ok:
                    return 1, "", "run ingest first: missing snapshot\n"
                out = {"command": "run", "apply": False, "total_records": self.total_records,
                       "assertion_count": self.assertion_count}
                if self.run_dry_missing_count:
                    del out["assertion_count"]
                return 0, json.dumps(out) + "\n", ""
            if not self.run_once:
                self.state["statement_assertions"] += self.assertion_count
                self.run_once = True
                return 0, json.dumps({"command": "run", "apply": True, "skipped_identical": False,
                                      "assertion_count": self.assertion_count}) + "\n", ""
            return 0, json.dumps({"command": "run", "apply": True, "skipped_identical": True,
                                  "assertion_count": self.assertion_count}) + "\n", ""

    @staticmethod
    def assert_cmd_dsn(cmd, di):
        assert di + 1 < len(cmd)


class TestPgApply(TempDirTestCase):
    PIN = "a" * 64

    def test_dry_run_and_validation(self):
        bad_runner = lambda *a, **k: self.fail("runner must not run in dry-run")
        res = pa.run_pg_apply("pgforeverdbloot", "b" * 64, next_wave="2B", dry_run=True, runner=bad_runner)
        self.assertEqual(res["status"], "DRY_RUN")
        self.assertIn("--allow-prod-vault-ingest", res["ingest_apply_flags"])
        with self.assertRaises(ValueError):
            pa.run_pg_apply("evil_tool", "b" * 64, dry_run=True)
        with self.assertRaises(ValueError):
            pa.run_pg_apply("pgforeverdbcore", "short", dry_run=True)

    def test_flag_check_fails_closed_on_missing_allow_flag(self):
        def fake_runner(cmd, timeout=None, cwd=None, env=None, input_text=None):
            return 2, GO_HELP_CORE_RUN.replace("-allow-prod-ledger-run", ""), ""
        with self.assertRaises(RuntimeError) as cm:
            pa.verify_tool_flags("/tmp/bin", pa.TOOLS["pgforeverdbcore"], runner=fake_runner)
        self.assertIn("missing expected flags", str(cm.exception))

    def test_stream_digest_chunked_and_dsn_not_in_argv(self):
        payload = b"x" * (70000 + 123)
        captured = {}

        class FakeProc:
            def __init__(self):
                self.stdout = io.BytesIO(payload)
            def wait(self, timeout=None):
                return 0
            def kill(self):
                pass

        def popen_factory(argv, env=None, stderr=None):
            captured["argv"] = argv
            captured["env"] = env
            return FakeProc()

        got = pa.stream_statements_digest(URL_DSN, ["guid", "kind", "property"], popen_factory=popen_factory)
        self.assertEqual(got, hashlib.sha256(payload).hexdigest())
        self.assertNotIn("TopSecret123", " ".join(captured["argv"]))
        self.assertNotIn("postgresql://", " ".join(captured["argv"]))
        self.assertEqual(captured["env"]["PGPASSWORD"], "TopSecret123")
        self.assertIn('ORDER BY "guid"', captured["argv"][-1])

    def test_execute_apply_happy_path_and_canonical_invariance(self):
        sim = FakePgToolRunner("pgforeverdbcore", registry_count=0)
        ops = {
            "psql_ro": sim.psql_ro, "psql_exec": sim.psql_exec,
            "digest": sim.digest, "reprohash": sim.reprohash,
        }
        rcpt = pa.execute_apply("pgforeverdbcore", "b" * 64, "/tmp/fake-bin", self.tmp,
                                self.PIN, URL_DSN, URL_DSN, ops=ops, runner=sim.runner)
        self.assertEqual(rcpt["status"], "APPLY_OK")
        self.assertEqual(rcpt["deltas"]["source_records"], 100)
        self.assertEqual(rcpt["deltas"]["statement_assertions"], 250)
        self.assertEqual(rcpt["deltas"]["source_registry"], 1)
        self.assertIn("ANALYZE public.statement_assertions;", sim.exec_sqls)

        # Canonical drift -> loud failure status, never auto-fix.
        sim2 = FakePgToolRunner("pgforeverdbloot", registry_count=1)
        digest_seq = iter(["d" * 64, "e" * 64])
        ops_bad = {
            "psql_ro": sim2.psql_ro, "psql_exec": sim2.psql_exec,
            "digest": lambda: next(digest_seq), "reprohash": sim2.reprohash,
        }
        with self.assertRaises(pa.ApplyStageError) as cm:
            pa.execute_apply("pgforeverdbloot", "b" * 64, "/tmp/fake-bin", self.tmp,
                             self.PIN, URL_DSN, URL_DSN, ops=ops_bad, runner=sim2.runner)
        self.assertEqual(cm.exception.receipt["status"], "CANONICAL_INVARIANCE_FAILED")

    def test_execute_apply_loot_reuses_origin_reg_delta_zero_and_non_idempotent_guard(self):
        sim = FakePgToolRunner("pgforeverdbloot", registry_count=1, run_dry_ok=False)
        # Loot adapter reg_delta None -> allow 0 registry delta; force ingest to add no new registry row.
        orig_runner = sim.runner
        def loot_runner(cmd, timeout=None, cwd=None, env=None, input_text=None):
            if cmd[1] == "ingest" and "--apply" in cmd and not sim.ingested_once:
                before = sim.state["source_registry"]
                rc, out, err = orig_runner(cmd, timeout=timeout, cwd=cwd, env=env, input_text=input_text)
                sim.state["source_registry"] = before  # reused origin: net 0 registry delta
                return rc, out, err
            return orig_runner(cmd, timeout=timeout, cwd=cwd, env=env, input_text=input_text)
        ops = {"psql_ro": sim.psql_ro, "psql_exec": sim.psql_exec, "digest": sim.digest, "reprohash": sim.reprohash}
        rcpt = pa.execute_apply("pgforeverdbloot", "b" * 64, "/tmp/fake-bin", self.tmp,
                                self.PIN, URL_DSN, URL_DSN, ops=ops, runner=loot_runner)
        self.assertEqual(rcpt["status"], "APPLY_OK")
        self.assertEqual(rcpt["deltas"]["source_registry"], 0)
        self.assertFalse(rcpt["dry_run"]["run_dry_run_available"])  # graceful fallback on run dry-run

        # Non-idempotent second ingest (delta > 0 and skipped_identical False) must fail.
        sim3 = FakePgToolRunner("pgforeverdbloot", registry_count=1)
        sim3.non_idempotent_second_ingest = True
        ops3 = {"psql_ro": sim3.psql_ro, "psql_exec": sim3.psql_exec, "digest": sim3.digest, "reprohash": sim3.reprohash}
        with self.assertRaises(pa.ApplyStageError) as cm3:
            pa.execute_apply("pgforeverdbloot", "b" * 64, "/tmp/fake-bin", self.tmp,
                             self.PIN, URL_DSN, URL_DSN, ops=ops3, runner=sim3.runner)
        self.assertEqual(cm3.exception.receipt["status"], "INGEST_NOT_IDEMPOTENT")

    def test_run_pg_apply_release_failure_writes_summary_and_exits_nonzero(self):
        summary_path = os.path.join(self.tmp, "summary.md")
        serve_dir = os.path.join(self.tmp, "serve")
        os.makedirs(serve_dir)
        with open(os.path.join(serve_dir, "canon-reprohash"), "w") as f:
            f.write(self.PIN + "\n")
        sim = FakePgToolRunner("pgforeverdbloot", registry_count=1)

        def runner(cmd, timeout=None, cwd=None, env=None, input_text=None):
            if cmd[0] == "git":
                if "rev-parse" in cmd:
                    return 0, "b" * 64 + "\n", ""
                if "worktree" in cmd and "add" in cmd:
                    target = cmd[cmd.index("add") + 2]
                    os.makedirs(os.path.join(target, "head"), exist_ok=True)
                    os.makedirs(os.path.join(target, ".github", "waves"), exist_ok=True)
                    return 0, "", ""
                return 0, "", ""
            if cmd[0] == "go":
                with open(cmd[cmd.index("-o") + 1], "wb") as bf:
                    bf.write(b"#!/bin/true\n")
                return 0, "", ""
            return sim.runner(cmd, timeout=timeout, cwd=cwd, env=env, input_text=input_text)

        def bad_release(*a, **k):
            raise RuntimeError(f"kanban create failed for {URL_DSN}")

        ops = {
            "psql_ro": sim.psql_ro, "psql_exec": sim.psql_exec, "digest": sim.digest,
            "reprohash": sim.reprohash, "svc_dsn": lambda: URL_DSN, "ro_dsn": lambda: URL_DSN,
            "release_wave": bad_release,
        }
        import contextlib
        real_fn = pa.run_pg_apply
        def call_real(*a, **k):
            return real_fn(
                "pgforeverdbloot", "b" * 64, next_wave="1B", dry_run=False,
                runner=runner, serve_dir=serve_dir, repo=self.tmp,
                gotmp=os.path.join(self.tmp, "gotmp"), dwight_fn=lambda: 0, ops=ops,
            )

        with mock.patch.dict(os.environ, {"GITHUB_STEP_SUMMARY": summary_path}), \
             mock.patch.object(pa, "run_pg_apply", side_effect=call_real), \
             contextlib.redirect_stderr(io.StringIO()):
            rc = pa.main(["--tool", "pgforeverdbloot", "--sha", "b" * 64, "--next_wave", "1B"])
        self.assertEqual(rc, 1)

        with open(summary_path, encoding="utf-8") as f:
            summary_txt = f.read()
        self.assertIn("APPLY_OK_RELEASE_FAILED", summary_txt)
        self.assertNotIn("TopSecret123", summary_txt)
        self.assertNotIn("postgresql://", summary_txt)

    def test_main_cli_maps_apply_stage_error_to_exit_1_and_writes_summary(self):
        summary_path = os.path.join(self.tmp, "summary-cli.md")
        err = pa.ApplyStageError("boom " + URL_DSN, {"status": "CANONICAL_INVARIANCE_FAILED"})
        import contextlib
        with mock.patch.object(pa, "run_pg_apply", side_effect=err), \
             mock.patch.dict(os.environ, {"GITHUB_STEP_SUMMARY": summary_path}), \
             contextlib.redirect_stderr(io.StringIO()):
            rc = pa.main(["--tool", "pgforeverdbcore", "--sha", "b" * 64])
        self.assertEqual(rc, 1)
        with open(summary_path, encoding="utf-8") as f:
            body = f.read()
        self.assertIn("CANONICAL_INVARIANCE_FAILED", body)
        self.assertNotIn("TopSecret123", body)
        self.assertNotIn("postgresql://", body)

    def test_run_pg_apply_end_to_end_success_and_next_wave_release(self):
        serve_dir = os.path.join(self.tmp, "serve2")
        os.makedirs(os.path.join(serve_dir, ".github"), exist_ok=True)
        waves_dir = os.path.join(self.tmp, "waves")
        os.makedirs(waves_dir)
        with open(os.path.join(waves_dir, "1B.json"), "w") as f:
            json.dump({"marker": "[cd-wave:1B]", "title": "t", "body": "b", "assignee": "bender"}, f)
        with open(os.path.join(serve_dir, "canon-reprohash"), "w") as f:
            f.write(self.PIN + "\n")
        sim = FakePgToolRunner("pgforeverdbloot", registry_count=1)

        def runner(cmd, timeout=None, cwd=None, env=None, input_text=None):
            if cmd[0] == "git":
                if "rev-parse" in cmd:
                    return 0, "b" * 64 + "\n", ""
                if "worktree" in cmd and "add" in cmd:
                    target = cmd[cmd.index("add") + 2]
                    os.makedirs(os.path.join(target, "head"), exist_ok=True)
                    return 0, "", ""
                return 0, "", ""
            if cmd[0] == "go":
                with open(cmd[cmd.index("-o") + 1], "wb") as bf:
                    bf.write(b"bin")
                return 0, "", ""
            if cmd[:4] == ["hermes", "kanban", "--board", "notthott"] and "comment" in cmd:
                return 0, "commented\n", ""
            return sim.runner(cmd, timeout=timeout, cwd=cwd, env=env, input_text=input_text)

        released = []
        ops = {
            "psql_ro": sim.psql_ro, "psql_exec": sim.psql_exec, "digest": sim.digest,
            "reprohash": sim.reprohash, "svc_dsn": lambda: URL_DSN, "ro_dsn": lambda: URL_DSN,
            "release_wave": lambda key, waves_dir=None, kanban_db_path=None: released.append((key, waves_dir)) or {"released": True, "task_id": "t_next1"},
        }
        # Put wave json in the temp worktree path after creation via local waves_dir fallback: run with cwd tmp containing .github/waves
        cwd_waves = os.path.join(self.tmp, "cwd", ".github", "waves")
        os.makedirs(cwd_waves)
        with open(os.path.join(cwd_waves, "1B.json"), "w") as f:
            json.dump({"marker": "[cd-wave:1B]", "title": "t", "body": "b", "assignee": "bender"}, f)
        with mock.patch("os.getcwd", return_value=os.path.join(self.tmp, "cwd")):
            rcpt = pa.run_pg_apply("pgforeverdbloot", "b" * 64, kanban_card="t_card123", next_wave="1B",
                                   runner=runner, serve_dir=serve_dir, repo=self.tmp,
                                   gotmp=os.path.join(self.tmp, "gotmp2"), dwight_fn=lambda: 0, ops=ops)
        self.assertEqual(rcpt["status"], "APPLY_OK")
        self.assertEqual(rcpt["next_wave_release"]["task_id"], "t_next1")
        self.assertEqual(released[0][0], "1B")


class TestWorkflowSecurityStatic(unittest.TestCase):
    def _run_blocks(self, text):
        blocks = []
        lines = text.splitlines()
        for i, line in enumerate(lines):
            if line.strip().startswith("run: |"):
                indent = len(line) - len(line.lstrip())
                chunk = []
                for j in range(i + 1, len(lines)):
                    l2 = lines[j]
                    if l2.strip() and (len(l2) - len(l2.lstrip())) <= indent:
                        break
                    chunk.append(l2)
                blocks.append("\n".join(chunk))
        return blocks

    def test_workflow_guards_and_no_untrusted_interpolation(self):
        for name in ("cd-binary.yml", "pg-apply.yml"):
            path = os.path.join(REPO_ROOT, ".github", "workflows", name)
            with open(path, encoding="utf-8") as f:
                text = f.read()
            # Strip comment lines before searching for forbidden triggers.
            non_comment = "\n".join(l for l in text.splitlines() if not l.lstrip().startswith("#"))
            for bad in ("pull_request:", "pull_request_target", "workflow_run", "pull_request\n"):
                self.assertNotIn(bad, non_comment)
            self.assertIn("runs-on: [self-hosted, notthott-prod]", non_comment)
            self.assertIn("contents: read", non_comment)
            self.assertIn("group: notthott-cd-prod", non_comment)
            self.assertIn("cancel-in-progress: false", non_comment)
            self.assertIn("github.repository == 'ianweedlun/notthott'", non_comment)
            self.assertIn("actions/checkout@11d5960a326750d5838078e36cf38b85af677262 # v4", non_comment)
            self.assertNotIn("env\n", non_comment)  # no bare env dump
            for block in self._run_blocks(non_comment):
                self.assertNotIn("${{", block, f"untrusted interpolation inside run block of {name}")

        with open(os.path.join(REPO_ROOT, ".github", "workflows", "cd-binary.yml"), encoding="utf-8") as f:
            cd = f.read()
        with open(os.path.join(REPO_ROOT, ".github", "workflows", "pg-apply.yml"), encoding="utf-8") as f:
            pg = f.read()
        self.assertIn("refs/heads/main", cd)
        self.assertNotIn("environment: prod", cd)
        self.assertIn("environment: prod", pg)
        self.assertNotIn("push:", pg)

        with open(os.path.join(REPO_ROOT, ".github", "waves", "wave.schema.json"), encoding="utf-8") as f:
            schema = json.load(f)
        self.assertEqual(schema["properties"]["assignee"]["const"], "bender")


if __name__ == "__main__":
    unittest.main()
