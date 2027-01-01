"""Shared subprocess, psql (env-based DSN), systemd, and Kanban helpers for CD scripts.

Usage:
    from common import run, psql_ro, psql_exec, dwight_running, systemctl_user, psql_env

Security invariants:
- Every external command runs via subprocess.run(..., capture_output=True, text=True)
  (or an injected runner seam with the same contract). Raw child stdout/stderr is NEVER
  streamed straight to the console; only redacted text is returned or put in exceptions.
- DSNs are NEVER placed on psql argv: `psql_env(dsn)` converts a postgres URL or keyword
  conninfo string into libpq PG* environment variables (PGHOST, PGPORT, PGUSER,
  PGPASSWORD, PGDATABASE, PGSSLMODE, ...). `psql_ro` additionally sets
  PGOPTIONS='-c statement_timeout=60000' and passes -v ON_ERROR_STOP=1 -X -t -A.
"""
from __future__ import annotations

import hashlib
import os
import shlex
import sqlite3
import subprocess
from urllib.parse import unquote, urlsplit, parse_qs

import redact
from redact import redact as redact_text

RO_DSN_PATH = "/home/ian/notthott-serve/agent-ro-dsn"
KANBAN_DB = "/home/ian/.hermes/kanban/boards/notthott/kanban.db"
KANBAN_BOARD = "notthott"
GOTMP = "/home/ian/notthott-backups/go-tmp"
PROD_DB = "oracle_v3_gqfill_f882c777"
RO_STATEMENT_TIMEOUT_MS = 60000

# Keyword/libpq keys mapped to PG* env vars when parsing keyword conninfo strings.
_KW_TO_PG = {
    "host": "PGHOST",
    "hostaddr": "PGHOSTADDR",
    "port": "PGPORT",
    "user": "PGUSER",
    "password": "PGPASSWORD",
    "dbname": "PGDATABASE",
    "sslmode": "PGSSLMODE",
    "connect_timeout": "PGCONNECT_TIMEOUT",
    "options": "PGOPTIONS",
    "application_name": "PGAPPNAME",
}


def clean_base_env(extra: dict | None = None) -> dict:
    """Return os.environ copy with inherited DSN/PG* vars removed and safe CD defaults set."""
    env = {k: v for k, v in os.environ.items() if k not in ("NOTTHOTT_DSN", "DATABASE_URL") and not k.startswith("PG")}
    env["GIT_TERMINAL_PROMPT"] = "0"
    env.setdefault("GH_CONFIG_DIR", "/home/ian/.config/gh")
    env.setdefault("TMPDIR", GOTMP)
    env.setdefault("GOTMPDIR", GOTMP)
    if extra:
        env.update(extra)
    return env


def _default_runner(cmd, timeout=180, cwd=None, env=None, input_text=None):
    """Hermetic-seam default: capture subprocess output, never stream to console."""
    proc = subprocess.run(
        list(cmd),
        capture_output=True,
        text=True,
        timeout=timeout,
        cwd=cwd,
        env=env,
        input=input_text,
        shell=False,
    )
    return proc.returncode, proc.stdout or "", proc.stderr or ""


def _invoke(runner, cmd, timeout, cwd, env, input_text=None):
    fn = runner or _default_runner
    res = fn(list(cmd), timeout=timeout, cwd=cwd, env=env, input_text=input_text)
    if isinstance(res, subprocess.CompletedProcess):
        return res.returncode, res.stdout or "", res.stderr or ""
    rc, out, err = res
    return int(rc), out or "", err or ""


def run(cmd, check: bool = True, timeout: int = 180, cwd=None, env: dict | None = None,
        runner=None, input_text: str | None = None):
    """Run argv `cmd` capturing output; return (rc, redacted_out, redacted_err).

    Raises RuntimeError with a redacted tail on non-zero exit when check=True.
    Always redacts stdout, stderr, and argv text before formatting errors.
    """
    argv = [str(a) for a in cmd]
    merged_env = clean_base_env(env)
    rc, out, err = _invoke(runner, argv, timeout, cwd, merged_env, input_text=input_text)
    r_out, r_err = redact_text(out), redact_text(err)
    if check and rc != 0:
        label = redact_text(" ".join(argv[:4]))
        tail = (r_err or r_out)[-600:]
        raise RuntimeError(f"command failed rc={rc} ({label}): {tail}")
    return rc, r_out, r_err


def read_ro_dsn(path: str = RO_DSN_PATH) -> str:
    with open(path, "r", encoding="utf-8") as f:
        dsn = f.read().strip()
    redact.register_secret(dsn)
    return dsn


def psql_env(dsn: str) -> dict:
    """Convert a postgres URL or keyword conninfo DSN into libpq PG* env vars (never argv)."""
    dsn = (dsn or "").strip()
    out: dict[str, str] = {}
    if dsn.startswith(("postgres://", "postgresql://")):
        u = urlsplit(dsn)
        if u.hostname:
            out["PGHOST"] = u.hostname
        if u.port:
            out["PGPORT"] = str(u.port)
        if u.username:
            out["PGUSER"] = unquote(u.username)
        if u.password is not None:
            out["PGPASSWORD"] = unquote(u.password)
        db = unquote(u.path.lstrip("/"))
        if db:
            out["PGDATABASE"] = db
        qs = parse_qs(u.query)
        for qkey, pgkey in (("sslmode", "PGSSLMODE"), ("connect_timeout", "PGCONNECT_TIMEOUT"),
                            ("options", "PGOPTIONS"), ("application_name", "PGAPPNAME")):
            if qkey in qs and qs[qkey]:
                out[pgkey] = qs[qkey][-1]
        return out
    # Keyword conninfo: key=value tokens (values may be single-quoted with spaces).
    lexer = shlex.shlex(dsn, posix=True)
    lexer.whitespace_split = True
    lexer.commenters = ""
    for tok in lexer:
        if "=" not in tok:
            continue
        k, v = tok.split("=", 1)
        pgkey = _KW_TO_PG.get(k.strip().lower())
        if pgkey:
            out[pgkey] = v
    return out


def _psql_args(sql: str) -> list[str]:
    return ["psql", "-X", "-t", "-A", "-v", "ON_ERROR_STOP=1", "-c", sql]


def psql_ro(sql: str, dsn: str | None = None, timeout: int = 120, runner=None) -> str:
    """Run read-only SQL via psql with DSN only in env (never argv or -d) and 60s timeout."""
    dsn_val = dsn if dsn is not None else read_ro_dsn(RO_DSN_PATH)
    redact.register_secret(dsn_val)
    env = psql_env(dsn_val)
    env["PGOPTIONS"] = f"-c statement_timeout={RO_STATEMENT_TIMEOUT_MS}"
    rc, out, err = run(_psql_args(sql), check=False, timeout=timeout, env=env, runner=runner)
    if rc != 0:
        raise RuntimeError(f"psql_ro failed rc={rc}: {redact_text((err or out)[-600:])}")
    return out.strip()


def psql_exec(sql: str, dsn: str, timeout: int = 600, runner=None) -> str:
    """Run maintenance/write SQL (e.g. ANALYZE) on SVC DSN via libpq env vars only."""
    redact.register_secret(dsn)
    env = psql_env(dsn)
    env["PGOPTIONS"] = "-c statement_timeout=600000"
    rc, out, err = run(_psql_args(sql), check=False, timeout=timeout, env=env, runner=runner)
    if rc != 0:
        raise RuntimeError(f"psql_exec failed rc={rc}: {redact_text((err or out)[-600:])}")
    return out.strip()


def dwight_running(kanban_db: str = KANBAN_DB) -> int:
    """Return count of currently running Dwight tasks via read-only kanban.db connection."""
    uri = f"file:{kanban_db}?mode=ro"
    con = sqlite3.connect(uri, uri=True)
    try:
        row = con.execute(
            "SELECT count(*) FROM tasks WHERE assignee='dwight' AND status='running'"
        ).fetchone()
        return int(row[0] if row else 0)
    finally:
        con.close()


def systemctl_user(*args: str, check: bool = True, timeout: int = 120, runner=None):
    return run(["systemctl", "--user", *[str(a) for a in args]], check=check, timeout=timeout, runner=runner)


def svc_dsn_from_proc(service: str = "notthott-go.service", runner=None, proc_root: str = "/proc") -> str:
    """Read MainPID from user systemd unit and extract --dsn from /proc/<pid>/cmdline (never logged)."""
    _, out, _ = systemctl_user("show", service, "-p", "MainPID", "--value", runner=runner)
    pid_s = out.strip().splitlines()[-1] if out.strip() else "0"
    pid = int(pid_s.strip())
    if pid <= 0:
        raise RuntimeError(f"{service} MainPID is not active (pid={pid})")
    with open(os.path.join(proc_root, str(pid), "cmdline"), "rb") as f:
        parts = f.read().decode("utf-8", "replace").split("\x00")
    dsn = None
    for i, a in enumerate(parts):
        if a == "--dsn" and i + 1 < len(parts):
            dsn = parts[i + 1]
            break
        if a.startswith("--dsn="):
            dsn = a[len("--dsn="):]
            break
    if not dsn or PROD_DB not in dsn:
        raise RuntimeError(f"could not read expected prod --dsn ({PROD_DB}) from {service} cmdline")
    redact.register_secret(dsn)
    return dsn


def sha256_file(path: str) -> str:
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1024 * 1024), b""):
            h.update(chunk)
    return h.hexdigest()


def write_step_summary(text: str, summary_path: str | None = None) -> None:
    """Append redacted text to $GITHUB_STEP_SUMMARY if set (or explicit path)."""
    p = summary_path or os.environ.get("GITHUB_STEP_SUMMARY")
    if p:
        with open(p, "a", encoding="utf-8") as f:
            f.write(redact_text(text))
            if not text.endswith("\n"):
                f.write("\n")
