"""Self-hosted binary cutover for notthott-go.service (slim ./cmd/notthott-serve).

Usage:
    python3 scripts/cd/cd_binary.py --sha <64hex> [--force] [--dry-run]

Behavior:
- Validates <sha> is full 64-hex, verifies commit exists, fetches origin in
  /home/ian/projects/notthott and requires `git merge-base --is-ancestor <sha> origin/main`.
- ALREADY_DEPLOYED (exit 0): deploy.commit == sha AND check-sha.sh <sha> contains MATCH.
- OFFLINE_ONLY_NO_DEPLOY (exit 0): changed files vs deploy.commit lie outside the
  `go list -deps` import closure dirs of ./cmd/notthott-serve, `head/static/`, and
  head/go.mod|go.sum, and --force was not passed (no build, no restart).
- Refuses (exit non-zero) when dwight_running() > 0 so binary restarts never happen
  during a live Dwight QA review.
- Build & cutover: checkout --detach in /home/ian/notthott-serve/deploy, go mod verify,
  slim build (GOFLAGS=-mod=readonly, GOTMPDIR/TMPDIR on /home/ian/notthott-backups/go-tmp),
  assert no modernc.org/sqlite in `go version -m`, preflight `reprohash` twice against
  canon-reprohash pin using the SVC DSN read in-memory from /proc/<MainPID>/cmdline,
  timestamped backups, static diff -rq guard, ONLY NOTTHOTT_CODE_SHA updated in deploy.env,
  atomic binary install (`install -m 0755` to .new then `mv`), sha256 + deploy.commit,
  systemctl --user restart + curl health retry, then check-sha MATCH, qa_truth_probe.py
  from candidate worktree (passed=9 failed=0), nginx active, socket present, no :18123
  listener, and clean journal (no panic / SQLSTATE). On ANY failure restores backup
  binary + deploy.commit + deploy.env, restarts, verifies old sha MATCH, and exits 1.

All subprocesses go through common.run (captured, redacted output). `runner` and
`dwight_fn` are injectable seams so unit tests run hermetically offline.
"""
from __future__ import annotations

import argparse
import datetime
import json
import os
import re
import shutil
import sys
import tempfile
import time

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

import common  # noqa: E402
from common import (  # noqa: E402
    GOTMP,
    PROD_DB,
    clean_base_env,
    dwight_running,
    run,
    sha256_file,
    svc_dsn_from_proc,
    systemctl_user,
    write_step_summary,
)
from redact import redact  # noqa: E402

REPO = "/home/ian/projects/notthott"
SERVE = "/home/ian/notthott-serve"
SHA_RE = re.compile(r"^[0-9a-fA-F]{64}$")
STATIC_FILES = ("app.css", "favicon.svg", "htmx.min.js", "model-viewer.js", "talents.js", "vendor", "zonemap.js")
BUILD_EXTRA_PATHS = ("head/go.mod", "head/go.sum")


def validate_sha(sha: str) -> str:
    if not sha or not SHA_RE.fullmatch(sha):
        raise ValueError(f"sha must be a full 64-hex commit SHA (got {len(sha or '')} chars)")
    return sha.lower()


def filter_repo_dirs(go_list_stdout: str, worktree: str) -> list[str]:
    """Keep only repo-local dirs from `go list -deps -f {{.Dir}}` (ignore GOROOT/module cache)."""
    base = os.path.realpath(worktree)
    out: set[str] = set()
    for line in go_list_stdout.splitlines():
        d = line.strip()
        if not d:
            continue
        rd = os.path.realpath(d)
        if rd == base or rd.startswith(base + os.sep):
            rel = os.path.relpath(rd, base).replace(os.sep, "/")
            out.add(rel)
    return sorted(out)


def is_server_affecting(changed_paths, server_dirs) -> list[str]:
    """Return changed paths that affect the notthott-serve binary or served static assets."""
    dirs = [d.rstrip("/") for d in server_dirs]
    hits = []
    for p in changed_paths:
        p = p.strip().replace("\\", "/")
        if not p:
            continue
        if p.startswith("head/static/") or p in BUILD_EXTRA_PATHS:
            hits.append(p)
            continue
        if any(p == d or p.startswith(d + "/") for d in dirs):
            hits.append(p)
    return hits


def update_deploy_env_text(text: str, sha: str) -> str:
    """Update ONLY the NOTTHOTT_CODE_SHA line, preserving every other env entry."""
    lines = text.splitlines()
    found = False
    new_lines = []
    for l in lines:
        if l.startswith("NOTTHOTT_CODE_SHA="):
            new_lines.append(f"NOTTHOTT_CODE_SHA={sha}")
            found = True
        else:
            new_lines.append(l)
    if not found:
        new_lines.append(f"NOTTHOTT_CODE_SHA={sha}")
    return "\n".join(new_lines) + "\n"


def parse_reprohash(stdout: str) -> str:
    for line in reversed(stdout.splitlines()):
        line = line.strip()
        if line.startswith("{"):
            try:
                obj = json.loads(line)
            except json.JSONDecodeError:
                continue
            if isinstance(obj, dict) and isinstance(obj.get("reprohash"), str):
                return obj["reprohash"].strip()
    obj = json.loads(stdout)
    return str(obj["reprohash"]).strip()


def binary_reprohash(binary: str, dsn: str, runner=None, cwd: str | None = None) -> str:
    common_redact_register(dsn)
    _, out, _ = run([binary, "reprohash", "--dsn", dsn], check=True, timeout=180, runner=runner, cwd=cwd)
    return parse_reprohash(out)


def common_redact_register(dsn: str) -> None:
    from redact import register_secret
    register_secret(dsn)


def build_plan(sha: str) -> list[str]:
    return [
        f"git -C {REPO} fetch origin && verify {sha} ancestor of origin/main",
        f"ALREADY_DEPLOYED check via deploy.commit + check-sha.sh",
        "create temp detached worktree for go list closure + qa_truth_probe.py",
        "compute go list -deps closure for ./cmd/notthott-serve; OFFLINE_ONLY_NO_DEPLOY skip if applicable",
        "refuse if dwight_running() > 0",
        f"git checkout --detach {sha} in {SERVE}/deploy; go mod verify; build ./cmd/notthott-serve",
        "assert no modernc.org/sqlite; preflight reprohash twice == canon-reprohash",
        "backup binary/env/commit/pin; static diff guard; update NOTTHOTT_CODE_SHA; atomic install + restart",
        "verify check-sha MATCH, qa_truth_probe 9/9, nginx active, socket, no :18123, clean journal",
    ]


def _read_small(path: str) -> str:
    with open(path, "r", encoding="utf-8") as f:
        return f.read().strip()


def _write_small(path: str, text: str) -> None:
    tmp = path + ".tmp-cd"
    with open(tmp, "w", encoding="utf-8") as f:
        f.write(text)
    os.chmod(tmp, 0o644)
    os.replace(tmp, path)


def deploy_candidate(sha: str, old_sha: str, wt: str, serve_dir: str = SERVE, gotmp: str = GOTMP,
                     probe_base: str = "https://notthott.weedlun.me", runner=None) -> dict:
    deploy_dir = os.path.join(serve_dir, "deploy")
    go_bin_dir = os.path.join(serve_dir, "go-bin")
    prod_bin = os.path.join(go_bin_dir, "notthott-go")
    next_bin = os.path.join(go_bin_dir, "notthott-go.next")
    tmp_install = prod_bin + ".cd-new"
    env_path = os.path.join(serve_dir, "deploy.env")
    commit_path = os.path.join(serve_dir, "deploy.commit")
    pin_path = os.path.join(serve_dir, "canon-reprohash")

    run(["git", "-C", deploy_dir, "fetch", "--quiet", "origin"], runner=runner, timeout=180)
    run(["git", "-C", deploy_dir, "checkout", "--quiet", "--detach", sha], runner=runner, timeout=120)
    head_dir = os.path.join(deploy_dir, "head")
    run(["go", "mod", "verify"], cwd=head_dir, runner=runner, timeout=180)
    go_env = clean_base_env({"GOFLAGS": "-mod=readonly", "TMPDIR": gotmp, "GOTMPDIR": gotmp})
    run(["go", "build", "-ldflags=-s -w", "-o", next_bin, "./cmd/notthott-serve"],
        cwd=head_dir, env=go_env, runner=runner, timeout=600)
    _, mod_out, _ = run(["go", "version", "-m", next_bin], runner=runner, timeout=60)
    if "modernc.org/sqlite" in mod_out:
        raise RuntimeError("built notthott-serve binary unexpectedly links modernc.org/sqlite")

    svc_dsn = svc_dsn_from_proc(runner=runner)
    if PROD_DB not in svc_dsn:
        raise RuntimeError("SVC DSN does not point at expected prod DB")
    pin = _read_small(pin_path)
    if len(pin) != 64:
        raise RuntimeError("canon-reprohash pin missing or invalid")
    for attempt in (1, 2):
        rh = binary_reprohash(next_bin, svc_dsn, runner=runner)
        if rh != pin:
            raise RuntimeError(f"reprohash preflight #{attempt} {rh} != canon-reprohash {pin}")

    ts = datetime.datetime.now(datetime.UTC).strftime("%Y%m%dT%H%M%SZ")
    bk = os.path.join(serve_dir, "backups", f"cutover-{ts}")
    os.makedirs(bk, exist_ok=True)
    for src, dst in (
        (prod_bin, "notthott-go.prev"),
        (commit_path, "deploy.commit.prev"),
        (env_path, "deploy.env.prev"),
        (pin_path, "canon-reprohash.prev"),
    ):
        run(["cp", "-p", src, os.path.join(bk, dst)], runner=runner, timeout=60)
    restart_iso = time.strftime("%Y-%m-%d %H:%M:%S UTC", time.gmtime())

    try:
        for entry in STATIC_FILES:
            run(["diff", "-rq", os.path.join(serve_dir, "static", entry),
                 os.path.join(deploy_dir, "head/static", entry)], check=True, runner=runner, timeout=60)

        with open(env_path, "r", encoding="utf-8") as f:
            _write_small(env_path, update_deploy_env_text(f.read(), sha))

        run(["install", "-m", "0755", next_bin, tmp_install], runner=runner, timeout=60)
        run(["mv", "-f", tmp_install, prod_bin], runner=runner, timeout=60)
        _, sum_out, _ = run(["sha256sum", prod_bin], runner=runner, timeout=60)
        digest = (sum_out.split()[0] if sum_out.split() else "") or sha256_file(prod_bin)
        _write_small(prod_bin + ".sha256", digest + "\n")
        _write_small(commit_path, sha + "\n")

        systemctl_user("restart", "notthott-go.service", runner=runner)
        run(["curl", "--retry", "40", "--retry-connrefused", "--retry-all-errors", "--retry-delay", "1",
             "-sf", "-o", "/dev/null", "http://127.0.0.1:8123/api/v1/manifest"], timeout=90, runner=runner)

        _, cs_out, _ = run(["bash", os.path.join(serve_dir, "check-sha.sh"), sha], runner=runner, timeout=60)
        if "MATCH" not in cs_out:
            raise RuntimeError(f"check-sha.sh post-check failed: {cs_out[-300:]}")

        probe_script = os.path.join(wt, "scripts", "qa_truth_probe.py")
        _, qp_out, _ = run(["python3", probe_script, "--base", probe_base, "--expect-sha", sha],
                           runner=runner, timeout=240)
        if "passed=9 failed=0" not in qp_out:
            raise RuntimeError(f"qa_truth_probe failed: {qp_out[-300:]}")

        _, act, _ = systemctl_user("is-active", "notthott-nginx.service", runner=runner)
        if act.strip() != "active":
            raise RuntimeError(f"notthott-nginx.service not active: {act.strip()}")
        if not os.path.exists("/home/ian/notthott-nginx/run/notthott-go.sock") and serve_dir == SERVE:
            raise RuntimeError("FastCGI socket missing: /home/ian/notthott-nginx/run/notthott-go.sock")
        _, ss_out, _ = run(["ss", "-ltn"], runner=runner, timeout=30)
        if ":18123" in ss_out:
            raise RuntimeError("unexpected :18123 TCP listener found in ss -ltn")
        _, j_out, _ = run(["journalctl", "--user", "-u", "notthott-go.service", "--since", restart_iso,
                           "--no-pager", "--output=cat"], runner=runner, timeout=60)
        if "panic" in j_out or "SQLSTATE" in j_out:
            raise RuntimeError("journalctl since restart contains panic or SQLSTATE")

        return {
            "status": "CUTOVER_OK",
            "sha": sha,
            "old_sha": old_sha,
            "backup_dir": bk,
            "check_sha": "MATCH",
            "truth_probe": "passed=9 failed=0",
        }
    except Exception as e:  # noqa: BLE001
        rollback_notes = []
        try:
            rb_tmp = prod_bin + ".cd-rollback"
            run(["install", "-m", "0755", os.path.join(bk, "notthott-go.prev"), rb_tmp], check=False, runner=runner, timeout=60)
            run(["mv", "-f", rb_tmp, prod_bin], check=False, runner=runner, timeout=60)
            for src_name, dst in (
                ("deploy.commit.prev", commit_path),
                ("deploy.env.prev", env_path),
                ("canon-reprohash.prev", pin_path),
            ):
                run(["cp", "-p", os.path.join(bk, src_name), dst], check=False, runner=runner, timeout=60)
            systemctl_user("restart", "notthott-go.service", check=False, runner=runner)
            run(["curl", "--retry", "40", "--retry-connrefused", "--retry-all-errors", "--retry-delay", "1",
                 "-sf", "-o", "/dev/null", "http://127.0.0.1:8123/api/v1/manifest"], check=False, timeout=90, runner=runner)
            rc, rb_cs, rb_err = run(["bash", os.path.join(serve_dir, "check-sha.sh"), old_sha],
                                    check=False, runner=runner, timeout=60)
            rollback_notes.append(f"rollback check-sha rc={rc} match={'MATCH' in rb_cs} tail={rb_cs[-200:]} {rb_err[-200:]}")
        except Exception as rb_e:  # noqa: BLE001
            rollback_notes.append(f"rollback error: {redact(str(rb_e))}")
        msg = redact(f"CUTOVER FAILED — rolled back to {old_sha}: {e} | " + "; ".join(rollback_notes))
        raise RuntimeError(msg) from None
    finally:
        for leftover in (tmp_install, next_bin):
            try:
                if os.path.exists(leftover):
                    os.remove(leftover)
            except OSError:
                pass


def run_cutover(sha: str, force: bool = False, dry_run: bool = False, runner=None,
                serve_dir: str = SERVE, repo: str = REPO, gotmp: str = GOTMP, dwight_fn=None) -> dict:
    sha = validate_sha(sha)
    if dry_run:
        return {"status": "DRY_RUN", "sha": sha, "force": force, "plan": build_plan(sha)}

    dwight_fn = dwight_fn or (lambda: dwight_running())
    run(["git", "-C", repo, "fetch", "origin"], runner=runner, timeout=180)
    _, rev, _ = run(["git", "-C", repo, "rev-parse", "--verify", f"{sha}^{{commit}}"], runner=runner, timeout=60)
    if rev.strip().lower() != sha:
        raise RuntimeError(f"git rev-parse resolved {rev.strip()} != expected {sha}")
    rc, _, _ = run(["git", "-C", repo, "merge-base", "--is-ancestor", sha, "origin/main"],
                   check=False, runner=runner, timeout=60)
    if rc != 0:
        raise RuntimeError(f"commit {sha} is not an ancestor of origin/main — refusing deploy")

    commit_path = os.path.join(serve_dir, "deploy.commit")
    old_sha = _read_small(commit_path) if os.path.exists(commit_path) else ""
    if old_sha == sha:
        rc_cs, cs_out, _ = run(["bash", os.path.join(serve_dir, "check-sha.sh"), sha], check=False, runner=runner, timeout=60)
        if rc_cs == 0 and "MATCH" in cs_out:
            return {"status": "ALREADY_DEPLOYED", "sha": sha}
    if not old_sha:
        raise RuntimeError(f"current deploy.commit is missing/empty at {commit_path}")

    os.makedirs(gotmp, exist_ok=True)
    wt = tempfile.mkdtemp(prefix=f"cd-bin-{os.getpid()}-", dir=gotmp)
    try:
        run(["git", "-C", repo, "worktree", "add", "--detach", wt, sha], runner=runner, timeout=180)
        head_dir = os.path.join(wt, "head")
        _, gl_out, _ = run(["go", "list", "-deps", "-f", "{{.Dir}}", "./cmd/notthott-serve"],
                           cwd=head_dir, runner=runner, timeout=180)
        server_dirs = filter_repo_dirs(gl_out, wt)
        _, diff_out, _ = run(["git", "-C", repo, "diff", "--name-only", old_sha, sha], runner=runner, timeout=60)
        changed = [p for p in diff_out.splitlines() if p.strip()]
        hits = is_server_affecting(changed, server_dirs)
        if not force and not hits:
            return {"status": "OFFLINE_ONLY_NO_DEPLOY", "sha": sha, "old_sha": old_sha, "changed_count": len(changed)}

        n_dwight = int(dwight_fn())
        if n_dwight > 0:
            raise RuntimeError(f"refusing binary cutover: {n_dwight} Dwight QA task(s) running — retry after Dwight finishes")

        return deploy_candidate(sha, old_sha, wt, serve_dir=serve_dir, gotmp=gotmp, runner=runner)
    finally:
        run(["git", "-C", repo, "worktree", "remove", "--force", wt], check=False, runner=runner, timeout=60)
        shutil.rmtree(wt, ignore_errors=True)


def main(argv=None) -> int:
    ap = argparse.ArgumentParser(description="Deploy notthott-go.service at a validated origin/main commit SHA.")
    ap.add_argument("--sha", required=True, help="Full 64-hex commit SHA (default supplied by workflow)")
    ap.add_argument("--force", action="store_true", help="Bypass offline-only diff skip")
    ap.add_argument("--dry-run", action="store_true", help="Print cutover plan without side effects")
    args = ap.parse_args(argv)
    try:
        res = run_cutover(args.sha, force=args.force, dry_run=args.dry_run)
    except Exception as e:  # noqa: BLE001
        msg = redact(f"cd_binary FAILED: {e}")
        print(msg, file=sys.stderr)
        write_step_summary("```\n" + msg + "\n```\n")
        return 1
    out = redact(json.dumps(res, indent=2))
    print(out, flush=True)
    write_step_summary("```json\n" + out + "\n```\n")
    return 0


if __name__ == "__main__":
    sys.exit(main())
