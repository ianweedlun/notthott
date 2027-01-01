"""Manual GitHub Actions PG provenance apply runner (Vault ingest + Ledger run).

Usage:
    python3 scripts/cd/pg_apply.py --tool <pgforeverdbloot|pgforeverdbcore> --sha <64hex>
        [--kanban_card <task_id>] [--next_wave <wave_key>] [--dry-run]

Called ONLY by .github/workflows/pg-apply.yml (workflow_dispatch on protected
`environment: prod`, job `if` repo+dispatch guard). Never runs on push/PR.

Safety sequence:
1. Validate tool against TOOLS allowlist and sha is full 64-hex; fetch origin and verify
   `git merge-base --is-ancestor <sha> origin/main` (fail closed if not on origin/main).
   Refuse if dwight_running() > 0.
2. Build detached worktree /home/ian/notthott-backups/go-tmp/cd-pg-<pid> at <sha>, run
   `go build -o <tmpbin> ./cmd/<tool>` in `<wt>/head`. Clean worktree in `finally`.
3. Runtime `<bin> ingest --help` and `<bin> run --help` flag verification (fail closed
   before any --apply unless --apply, --allow-prod-vault-ingest / --allow-prod-ledger-run,
   --confirm-db, and --statement-timeout flags all appear in help text).
4. Read SVC DSN in-memory from /proc/<MainPID>/cmdline and RO DSN from agent-ro-dsn.
   psql NEVER receives a DSN on argv: common.psql_env converts DSN to libpq PG* env vars.
5. RO pre-flight dry-runs: `ingest --dsn <RO>` (carries total_records and assertion_count)
   and `run --dsn <RO>` (used for assertion_count when available; missing/failed run
   dry-run handled gracefully via adapter dry_run_subcommand='ingest').
6. Pre/post counts (source_registry, source_snapshots, source_records, statement_assertions,
   statements) plus streaming sha256 digest over non-generated statements columns (COPY ...
   TO STDOUT hashed in 64KiB chunks, never whole table in RAM) and prod binary reprohash.
7. Apply sequence: ingest --apply twice (2nd must be skipped_identical True or delta 0),
   run --apply twice (2nd skipped_identical True or statement_assertions delta 0),
   `ANALYZE public.statement_assertions`, then assert post deltas vs dry-run and adapter
   registry/snapshot expectations:
   - pgforeverdbcore: reg_delta == adapter reg_delta (1 on fresh origin where dry-run
     registry_count==0, else 0), snap_delta == 1 on non-skipped ingest (0 if skipped).
   - pgforeverdbloot: reg_delta allowed in (0, 1) without assuming +1 if reusing an existing
     origin (e.g. shared foreverdb origin family); snap_delta >= 1 on non-skipped ingest.
8. Canonical invariance: post statements count AND digest == pre AND post reprohash ==
   canon-reprohash pin. Any mismatch raises loudly and never tries to modify canonical.
9. Full redacted JSON receipt written to stdout and $GITHUB_STEP_SUMMARY; optional
   redacted comment on --kanban_card. Only after a successful apply, --next_wave releases
   the next wave card via release_wave; if release fails the apply receipt status becomes
   APPLY_OK_RELEASE_FAILED and the process exits non-zero (data apply already succeeded).

`--dry-run` validates local inputs and prints the plan JSON with zero side effects
(no git fetch, PG, systemd, or Kanban calls).
"""
from __future__ import annotations

import argparse
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

import common  # noqa: E402
from common import (  # noqa: E402
    GOTMP,
    KANBAN_BOARD,
    KANBAN_DB,
    PROD_DB,
    RO_DSN_PATH,
    clean_base_env,
    psql_env,
    run,
    systemctl_user,  # noqa: F401  (re-exported for tests/seams)
    write_step_summary,
)
from cd_binary import binary_reprohash, validate_sha  # noqa: E402
from redact import redact, register_secret  # noqa: E402
from release_wave import release_wave  # noqa: E402

REPO = "/home/ian/projects/notthott"
SERVE = "/home/ian/notthott-serve"
PROD_SERVE_BIN = f"{SERVE}/go-bin/notthott-go"
DEFAULT_KANBAN_DB = KANBAN_DB

TOOLS = {
    "pgforeverdbcore": {
        "binary_pkg": "./cmd/pgforeverdbcore",
        "ingest_allow_flag": "--allow-prod-vault-ingest",
        "run_allow_flag": "--allow-prod-ledger-run",
        "statement_timeout": "180s",
        # Ingest dry-run emits total_records (artifact rows) and projected assertion_count.
        "dry_run_subcommand": "ingest",
        "reg_delta": 1,           # +1 source_registry row on a fresh origin
        "reg_delta_on_existing": 0,
        "allow_existing_reg_range": None,  # when set (loot), allowed range instead of strict reg delta
        "snap_delta_min": 1,
    },
    "pgforeverdbloot": {
        "binary_pkg": "./cmd/pgforeverdbloot",
        "ingest_allow_flag": "--allow-prod-vault-ingest",
        "run_allow_flag": "--allow-prod-ledger-run",
        "statement_timeout": "180s",
        "dry_run_subcommand": "ingest",
        # Loot may share/reuse an existing origin; verify 0 or 1 registry delta rather than +1.
        "reg_delta": None,
        "reg_delta_on_existing": 0,
        "allow_existing_reg_range": (0, 1),
        "snap_delta_min": 1,      # snap_delta >= 1 on a non-skipped ingest
    },
}

_COUNTS_SQL = (
    "SELECT (SELECT count(*) FROM public.source_registry), "
    "(SELECT count(*) FROM public.source_snapshots), "
    "(SELECT count(*) FROM public.source_records), "
    "(SELECT count(*) FROM public.statement_assertions), "
    "(SELECT count(*) FROM public.statements);"
)


class ApplyStageError(RuntimeError):
    """Error carrying the redacted-safe partial receipt to write before exiting."""

    def __init__(self, message: str, receipt: dict):
        super().__init__(message)
        self.receipt = receipt


def parse_json_obj(stdout: str) -> dict:
    for line in reversed((stdout or "").splitlines()):
        line = line.strip()
        if line.startswith("{"):
            try:
                obj = json.loads(line)
            except json.JSONDecodeError:
                continue
            if isinstance(obj, dict):
                return obj
    obj = json.loads(stdout)
    if not isinstance(obj, dict):
        raise ValueError("tool output JSON was not an object")
    return obj


def verify_tool_flags(binary: str, adapter: dict, runner=None) -> None:
    """Fail closed unless <bin> <sub> --help advertises every flag we intend to pass."""
    for sub, allow_flag in (("ingest", adapter["ingest_allow_flag"]), ("run", adapter["run_allow_flag"])):
        rc, out, err = run([binary, sub, "--help"], check=False, timeout=60, runner=runner)
        text = f"{out}\n{err}"
        required = ("apply", allow_flag.lstrip("-"), "confirm-db", "statement-timeout")
        missing = []
        for flag_name in required:
            # Go flag package prints single-dash (-apply) while we pass double-dash (--apply).
            pat = rf"(?<![A-Za-z0-9_-])--?{re.escape(flag_name)}(?![A-Za-z0-9_-])"
            if not re.search(pat, text):
                missing.append(flag_name)
        if missing:
            raise RuntimeError(f"{os.path.basename(binary)} {sub} --help (rc={rc}) missing expected flags {missing}; refusing --apply")


def apply_args(sub: str, adapter: dict) -> list[str]:
    allow = adapter["ingest_allow_flag"] if sub == "ingest" else adapter["run_allow_flag"]
    return [
        "--apply",
        allow,
        "--confirm-db", PROD_DB,
        "--statement-timeout", adapter["statement_timeout"],
    ]


def query_counts(psql_ro_fn) -> dict:
    out = psql_ro_fn(_COUNTS_SQL).strip().splitlines()[-1]
    vals = [int(x.strip()) for x in out.split("|")]
    if len(vals) != 5:
        raise RuntimeError(f"unexpected counts row from psql: {out!r}")
    keys = ("source_registry", "source_snapshots", "source_records", "statement_assertions", "statements")
    return dict(zip(keys, vals))


def statements_columns(psql_ro_fn) -> list[str]:
    sql = (
        "SELECT column_name FROM information_schema.columns "
        "WHERE table_schema='public' AND table_name='statements' AND is_generated='NEVER' "
        "ORDER BY ordinal_position;"
    )
    cols = [c.strip() for c in psql_ro_fn(sql).splitlines() if c.strip()]
    if not cols:
        raise RuntimeError("no non-generated columns found for public.statements")
    for c in cols:
        if not re.fullmatch(r"[A-Za-z_][A-Za-z0-9_]*", c):
            raise RuntimeError(f"unexpected column identifier {c!r}")
    return cols


def stream_statements_digest(dsn: str, columns: list[str], popen_factory=None) -> str:
    """Stream `COPY (SELECT <non-gen cols> FROM public.statements ORDER BY <first>) TO STDOUT` to sha256."""
    col_list = ", ".join(f'"{c}"' for c in columns)
    order_col = f'"{columns[0]}"'
    sql = f"COPY (SELECT {col_list} FROM public.statements ORDER BY {order_col}) TO STDOUT"
    argv = ["psql", "-X", "-v", "ON_ERROR_STOP=1", "-t", "-A", "-c", sql]
    env = clean_base_env(psql_env(dsn))
    h = hashlib.sha256()
    rc = None
    err_tmp = tempfile.TemporaryFile()
    try:
        if popen_factory is not None:
            proc = popen_factory(argv, env=env, stderr=err_tmp)
        else:
            proc = subprocess.Popen(argv, env=env, stdout=subprocess.PIPE, stderr=err_tmp)
        try:
            while True:
                chunk = proc.stdout.read(65536)
                if not chunk:
                    break
                h.update(chunk)
            proc.stdout.close()
            rc = proc.wait(timeout=600)
        finally:
            if rc is None:
                try:
                    proc.kill()
                    proc.wait(timeout=10)
                except Exception:  # noqa: BLE001
                    pass
        err_tmp.seek(0)
        err_txt = err_tmp.read().decode("utf-8", "replace")
        if rc != 0:
            raise RuntimeError(f"statements COPY digest failed rc={rc}: {redact(err_txt[-400:])}")
    finally:
        err_tmp.close()
    return h.hexdigest()


def run_tool_json(binary: str, sub: str, extra_args: list[str], dsn: str, runner=None, check: bool = True):
    register_secret(dsn)
    cmd = [binary, sub, *extra_args, "--dsn", dsn]
    rc, out, err = run(cmd, check=check, timeout=900, runner=runner)
    if not check and rc != 0:
        return rc, None, err
    return rc, parse_json_obj(out), err


def execute_apply(tool: str, sha: str, binary: str, wt_dir: str, pin: str,
                  svc_dsn: str, ro_dsn: str, ops: dict | None = None, runner=None) -> dict:
    """Core PG apply state machine given built binary and DSNs (all seams injectable via ops)."""
    adapter = TOOLS[tool]
    ops = ops or {}
    register_secret(svc_dsn)
    register_secret(ro_dsn)
    psql_ro_fn = ops.get("psql_ro") or (lambda sql: common.psql_ro(sql, dsn=ro_dsn, runner=runner))
    psql_exec_fn = ops.get("psql_exec") or (lambda sql, dsn: common.psql_exec(sql, dsn, runner=runner))
    digest_fn = ops.get("digest") or (lambda: stream_statements_digest(ro_dsn, statements_columns(psql_ro_fn)))
    reprohash_fn = ops.get("reprohash") or (lambda: binary_reprohash(PROD_SERVE_BIN, svc_dsn, runner=runner))

    receipt = {
        "status": "APPLY_RUNNING",
        "tool": tool,
        "sha": sha,
        "apply_steps": [],
    }

    verify_tool_flags(binary, adapter, runner=runner)
    receipt["apply_steps"].append("flags_verified")

    # Pre-flight prod RO dry-runs (never --apply).
    _, ing_dry, _ = run_tool_json(binary, "ingest", [], ro_dsn, runner=runner)
    run_dry = None
    run_rc, run_dry_obj, _ = run_tool_json(binary, "run", [], ro_dsn, runner=runner, check=False)
    if run_rc == 0 and isinstance(run_dry_obj, dict):
        run_dry = run_dry_obj
    dry_sub = adapter["dry_run_subcommand"]
    dry_primary = ing_dry if dry_sub == "ingest" else (run_dry or ing_dry)
    total_records = int(dry_primary.get("total_records", 0))
    # Prefer ingest dry-run's projection on the exact artifact rows being applied; fall
    # back to run dry-run's assertion_count if ingest dry-run omits it.
    raw_assert_count = dry_primary.get("assertion_count")
    if raw_assert_count is None and run_dry is not None:
        raw_assert_count = run_dry.get("assertion_count", 0)
    assertion_count = int(raw_assert_count or 0)
    receipt["dry_run"] = {
        "subcommand": dry_sub,
        "run_dry_run_available": run_dry is not None,
        "total_records": total_records,
        "assertion_count": assertion_count,
    }

    pre = query_counts(psql_ro_fn)
    pre_digest = digest_fn()
    pre_rh = reprohash_fn()
    receipt["pre"] = {**pre, "statements_digest": pre_digest, "reprohash": pre_rh}
    if pre_rh != pin:
        receipt["status"] = "PRE_REPROHASH_MISMATCH"
        raise ApplyStageError(f"pre-apply reprohash {pre_rh} != canon-reprohash {pin}", receipt)

    # 1) Vault ingest twice: second must be skipped_identical or have zero row delta.
    ing_flags = apply_args("ingest", adapter)
    _, ing1, _ = run_tool_json(binary, "ingest", ing_flags, svc_dsn, runner=runner)
    receipt["ingest_1"] = {"skipped_identical": bool(ing1.get("skipped_identical", False)), "snapshot_id": ing1.get("snapshot_id")}
    mid_ing = query_counts(psql_ro_fn)
    _, ing2, _ = run_tool_json(binary, "ingest", ing_flags, svc_dsn, runner=runner)
    post_ing2 = query_counts(psql_ro_fn)
    ing2_skipped = bool(ing2.get("skipped_identical", False))
    ing2_rec_delta = post_ing2["source_records"] - mid_ing["source_records"]
    if not (ing2_skipped or ing2_rec_delta == 0):
        receipt["status"] = "INGEST_NOT_IDEMPOTENT"
        raise ApplyStageError(f"second ingest not idempotent: skipped_identical={ing2_skipped} source_records delta={ing2_rec_delta}", receipt)
    receipt["apply_steps"].append("ingest_x2_idempotent")

    # 2) Ledger run twice: second must be skipped_identical or statement_assertions delta 0.
    run_flags = apply_args("run", adapter)
    _, run1, _ = run_tool_json(binary, "run", run_flags, svc_dsn, runner=runner)
    post_run1 = query_counts(psql_ro_fn)
    _, run2, _ = run_tool_json(binary, "run", run_flags, svc_dsn, runner=runner)
    post_run2 = query_counts(psql_ro_fn)
    run2_skipped = bool(run2.get("skipped_identical", False))
    run2_assert_delta = post_run2["statement_assertions"] - post_run1["statement_assertions"]
    if not (run2_skipped or run2_assert_delta == 0):
        receipt["status"] = "LEDGER_RUN_NOT_IDEMPOTENT"
        raise ApplyStageError(f"second run not idempotent: skipped_identical={run2_skipped} statement_assertions delta={run2_assert_delta}", receipt)
    receipt["apply_steps"].append("run_x2_idempotent")

    # 3) ANALYZE Ledger table with SVC DSN passed only through libpq PG* env vars.
    psql_exec_fn("ANALYZE public.statement_assertions;", svc_dsn)
    receipt["apply_steps"].append("analyze_done")

    post = query_counts(psql_ro_fn)
    post_digest = digest_fn()
    post_rh = reprohash_fn()
    deltas = {k: post[k] - pre[k] for k in pre}
    receipt["post"] = {**post, "statements_digest": post_digest, "reprohash": post_rh}
    receipt["deltas"] = deltas

    # Delta checks vs dry-run (idempotent re-run where first pass skipped yields 0 delta).
    exp_rec_delta = 0 if ing1.get("skipped_identical") else total_records
    exp_assert_delta = 0 if run1.get("skipped_identical") else assertion_count
    problems = []
    if deltas["source_records"] != exp_rec_delta:
        problems.append(f"source_records delta {deltas['source_records']} != expected {exp_rec_delta}")
    if deltas["statement_assertions"] != exp_assert_delta:
        problems.append(f"statement_assertions delta {deltas['statement_assertions']} != expected {exp_assert_delta}")

    reg_d = deltas["source_registry"]
    snap_d = deltas["source_snapshots"]
    if adapter["reg_delta"] is not None and adapter["allow_existing_reg_range"] is None:
        exp_reg = adapter["reg_delta"] if int(ing_dry.get("registry_count", 0) or 0) == 0 else adapter["reg_delta_on_existing"]
        if reg_d != exp_reg:
            problems.append(f"source_registry delta {reg_d} != expected {exp_reg}")
    else:
        lo, hi = adapter["allow_existing_reg_range"] or (0, 1)
        if not (lo <= reg_d <= hi):
            problems.append(f"source_registry delta {reg_d} outside expected range [{lo},{hi}]")
    exp_snap_min = 0 if ing1.get("skipped_identical") else adapter["snap_delta_min"]
    if snap_d < exp_snap_min:
        problems.append(f"source_snapshots delta {snap_d} < expected minimum {exp_snap_min}")

    if problems:
        receipt["status"] = "POST_DELTA_MISMATCH"
        raise ApplyStageError("post-apply delta mismatch: " + "; ".join(problems), receipt)

    # Canonical invariance — never attempt to "fix" canonical data here.
    canon_problems = []
    if post["statements"] != pre["statements"]:
        canon_problems.append(f"statements count changed {pre['statements']} -> {post['statements']}")
    if post_digest != pre_digest:
        canon_problems.append("statements streaming digest changed")
    if post_rh != pin or post_rh != pre_rh:
        canon_problems.append(f"reprohash changed/mismatch: pre={pre_rh} post={post_rh} pin={pin}")
    if canon_problems:
        receipt["status"] = "CANONICAL_INVARIANCE_FAILED"
        raise ApplyStageError("CANONICAL INVARIANCE VIOLATED: " + "; ".join(canon_problems), receipt)

    receipt["status"] = "APPLY_OK"
    return receipt


def build_plan(tool: str, sha: str, kanban_card: str, next_wave: str) -> dict:
    ad = TOOLS[tool]
    return {
        "status": "DRY_RUN",
        "tool": tool,
        "sha": sha,
        "kanban_card": kanban_card,
        "next_wave": next_wave,
        "worktree": f"{GOTMP}/cd-pg-<pid>",
        "binary_pkg": ad["binary_pkg"],
        "dry_run_subcommand": ad["dry_run_subcommand"],
        "ingest_apply_flags": apply_args("ingest", ad),
        "run_apply_flags": apply_args("run", ad),
        "psql_dsn_transport": "libpq PG* env vars via psql_env (never psql argv)",
        "canonical_invariance": "statements count + streaming sha256 digest unchanged, reprohash == canon-reprohash",
    }


def run_pg_apply(tool: str, sha: str, kanban_card: str = "", next_wave: str = "", dry_run: bool = False,
                 runner=None, serve_dir: str = SERVE, repo: str = REPO, gotmp: str = GOTMP,
                 dwight_fn=None, ops: dict | None = None) -> dict:
    if tool not in TOOLS:
        raise ValueError(f"unsupported tool {tool!r}; must be one of {sorted(TOOLS)}")
    sha = validate_sha(sha)
    if dry_run:
        return build_plan(tool, sha, kanban_card, next_wave)

    dwight_fn = dwight_fn or common.dwight_running
    ops = ops or {}
    run(["git", "-C", repo, "fetch", "origin"], runner=runner, timeout=180)
    _, rev, _ = run(["git", "-C", repo, "rev-parse", "--verify", f"{sha}^{{commit}}"], runner=runner, timeout=60)
    if rev.strip().lower() != sha:
        raise RuntimeError(f"git rev-parse resolved {rev.strip()} != expected {sha}")
    rc, _, _ = run(["git", "-C", repo, "merge-base", "--is-ancestor", sha, "origin/main"],
                   check=False, runner=runner, timeout=60)
    if rc != 0:
        raise RuntimeError(f"commit {sha} is not an ancestor of origin/main — refusing PG apply (fail closed)")
    n_dwight = int(dwight_fn())
    if n_dwight > 0:
        raise RuntimeError(f"refusing PG apply: {n_dwight} Dwight QA task(s) running")

    os.makedirs(gotmp, exist_ok=True)
    wt = os.path.join(gotmp, f"cd-pg-{os.getpid()}")
    if os.path.exists(wt):
        shutil.rmtree(wt)
    try:
        run(["git", "-C", repo, "worktree", "add", "--detach", wt, sha], runner=runner, timeout=180)
        bindir = os.path.join(wt, "bin")
        os.makedirs(bindir, exist_ok=True)
        binary = os.path.join(bindir, tool)
        go_env = clean_base_env({"GOFLAGS": "-mod=readonly", "TMPDIR": gotmp, "GOTMPDIR": gotmp})
        run(["go", "build", "-o", binary, TOOLS[tool]["binary_pkg"]],
            cwd=os.path.join(wt, "head"), env=go_env, runner=runner, timeout=600)

        svc_dsn_fn = ops.get("svc_dsn") or (lambda: common.svc_dsn_from_proc(runner=runner))
        ro_dsn_fn = ops.get("ro_dsn") or (lambda: common.read_ro_dsn(RO_DSN_PATH))
        svc_dsn = svc_dsn_fn()
        ro_dsn = ro_dsn_fn()
        with open(os.path.join(serve_dir, "canon-reprohash"), encoding="utf-8") as pf:
            pin = pf.read().strip()
        if len(pin) != 64:
            raise RuntimeError("canon-reprohash pin missing or invalid")

        receipt = execute_apply(tool, sha, binary, wt, pin, svc_dsn, ro_dsn, ops=ops, runner=runner)

        # Kanban comment failure must never turn a verified apply into a false failure;
        # record the redacted warning in the receipt instead.
        if kanban_card:
            summary_txt = (
                f"CD PG apply OK: tool={tool} sha={sha} status={receipt['status']} "
                f"source_records+{receipt['deltas']['source_records']} "
                f"statement_assertions+{receipt['deltas']['statement_assertions']} "
                f"canonical_invariant=True"
            )
            try:
                run(["hermes", "kanban", "--board", KANBAN_BOARD, "comment", kanban_card, redact(summary_txt)],
                    check=True, timeout=60, runner=runner)
            except Exception as c_e:  # noqa: BLE001
                receipt["kanban_comment_error"] = redact(str(c_e))

        if next_wave:
            wt_waves = os.path.join(wt, ".github", "waves")
            local_waves = os.path.join(os.getcwd(), ".github", "waves")
            waves_dir = wt_waves if os.path.exists(os.path.join(wt_waves, f"{next_wave}.json")) else local_waves
            rel_fn = ops.get("release_wave") or release_wave
            try:
                rel_res = rel_fn(next_wave, waves_dir=waves_dir, kanban_db_path=DEFAULT_KANBAN_DB)
                receipt["next_wave_release"] = rel_res
            except Exception as rel_e:  # noqa: BLE001
                receipt["status"] = "APPLY_OK_RELEASE_FAILED"
                receipt["release_error"] = redact(str(rel_e))
                raise ApplyStageError(
                    f"APPLY_OK_RELEASE_FAILED: data apply succeeded but next wave {next_wave!r} release failed: {redact(str(rel_e))}",
                    receipt,
                ) from None

        return receipt
    finally:
        run(["git", "-C", repo, "worktree", "remove", "--force", wt], check=False, runner=runner, timeout=60)
        shutil.rmtree(wt, ignore_errors=True)


def main(argv=None) -> int:
    ap = argparse.ArgumentParser(description="Manual PG provenance apply (Vault + Ledger) on validated origin/main SHA.")
    ap.add_argument("--tool", required=True, help="pgforeverdbloot or pgforeverdbcore")
    ap.add_argument("--sha", required=True, help="Full 64-hex commit SHA on origin/main")
    ap.add_argument("--kanban_card", default="", help="Optional Kanban card id for redacted receipt comment")
    ap.add_argument("--next_wave", default="", help="Optional wave key in .github/waves/<wave>.json to release after apply")
    ap.add_argument("--dry-run", action="store_true", help="Print plan JSON without side effects")
    args = ap.parse_args(argv)
    try:
        res = run_pg_apply(args.tool, args.sha, args.kanban_card, args.next_wave, dry_run=args.dry_run)
    except ApplyStageError as e:
        body = redact(json.dumps(e.receipt, indent=2))
        write_step_summary("```json\n" + body + "\n```\n")
        print(f"pg_apply FAILED: {redact(str(e))}\n{body}", file=sys.stderr)
        return 1
    except Exception as e:  # noqa: BLE001
        msg = redact(f"pg_apply FAILED: {e}")
        write_step_summary("```\n" + msg + "\n```\n")
        print(msg, file=sys.stderr)
        return 1
    out = redact(json.dumps(res, indent=2))
    print(out, flush=True)
    write_step_summary("```json\n" + out + "\n```\n")
    return 0


if __name__ == "__main__":
    sys.exit(main())
