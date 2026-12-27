#!/usr/bin/env bash
# Verify docs/evidence/SELF-HOST.md against the real compiled notthott-go CLI,
# schema/sidecar safety invariants, relative links, and doc_lint.py.
#
# Env options:
#   DOC_FILE              Override path to SELF-HOST.md (default: $REPO_ROOT/docs/evidence/SELF-HOST.md)
#   PRE_FIX_DOC_FROM_GIT  Optional git ref; when set, extract <ref>:docs/evidence/SELF-HOST.md
#                         into a temp file and verify against that (sabotage check).
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

TMPD="$(mktemp -d)"
trap 'rm -rf "$TMPD"' EXIT INT TERM

DOC_FILE="${DOC_FILE:-$REPO_ROOT/docs/evidence/SELF-HOST.md}"
if [[ -n "${PRE_FIX_DOC_FROM_GIT:-}" ]]; then
  git -C "$REPO_ROOT" show "${PRE_FIX_DOC_FROM_GIT}:docs/evidence/SELF-HOST.md" > "$TMPD/self_host_base.md"
  DOC_FILE="$TMPD/self_host_base.md"
fi

if [[ ! -f "$DOC_FILE" ]]; then
  echo "FAIL missing DOC_FILE: $DOC_FILE" >&2
  exit 1
fi

BIN="$TMPD/notthott-go"
(cd "$REPO_ROOT/head" && GOFLAGS=-mod=readonly go build -o "$BIN" ./cmd/notthott)

"$BIN" --help > "$TMPD/help_root.txt" 2>&1
"$BIN" serve --help > "$TMPD/help_serve.txt" 2>&1
"$BIN" oracle build --help > "$TMPD/help_oracle_build.txt" 2>&1
"$BIN" oracle2load --help > "$TMPD/help_oracle2load.txt" 2>&1
"$BIN" reprohash --help > "$TMPD/help_reprohash.txt" 2>&1
"$BIN" manifest --help > "$TMPD/help_manifest.txt" 2>&1

export REPO_ROOT DOC_FILE TMPD
PYTHONDONTWRITEBYTECODE=1 python3 - <<'PY'
import os
import re
import subprocess
import sys
from pathlib import Path

repo_root = Path(os.environ["REPO_ROOT"])
doc_file = Path(os.environ["DOC_FILE"])
tmpd = Path(os.environ["TMPD"])

text = doc_file.read_text(encoding="utf-8")
lines = text.splitlines()

pass_count = 0
fail_count = 0


def ok(name: str, detail: str = "") -> None:
    global pass_count
    pass_count += 1
    suffix = f" ({detail})" if detail else ""
    print(f"PASS {name}{suffix}")


def fail(name: str, reason: str) -> None:
    global fail_count
    fail_count += 1
    print(f"FAIL {name}: {reason}")


# 1. grep -ci postgres >= 10
pg_lines = sum(1 for l in lines if "postgres" in l.lower())
grep_res = subprocess.run(
    ["grep", "-ci", "postgres", str(doc_file)],
    capture_output=True,
    text=True,
    check=False,
)
grep_ci_val = int(grep_res.stdout.strip() or "0") if grep_res.returncode in (0, 1) else 0
if pg_lines >= 10 and grep_ci_val >= 10:
    ok("postgres_mentions", f"grep -ci postgres={grep_ci_val}")
else:
    fail("postgres_mentions", f"expected >= 10, got pg_lines={pg_lines} grep_ci={grep_ci_val}")

# 2. Primary production PostgreSQL sections & legacy appendix separation
lower_text = text.lower()
appendix_idx = lower_text.find("## appendix")
if appendix_idx == -1:
    fail("legacy_appendix", "missing '## Appendix' heading")
    primary_text = text
else:
    primary_text = text[:appendix_idx]
    appendix_text = text[appendix_idx:]
    if "legacy" in appendix_text.lower() and ("python" in appendix_text.lower() or "sqlite" in appendix_text.lower()):
        ok("legacy_appendix", "explicitly labelled legacy Python/SQLite")
    else:
        fail("legacy_appendix", "appendix missing legacy Python/SQLite label")

primary_lower = primary_text.lower()
required_primary = [
    ("go_build", "go build" in primary_lower),
    ("db_create", ("create database" in primary_lower) or ("createdb" in primary_lower)),
    ("oracle_build", "oracle build" in primary_lower),
    ("reprohash", "reprohash" in primary_lower),
    ("serve_dsn_addr", ("serve" in primary_lower) and ("--dsn" in primary_text) and ("--addr" in primary_text)),
    ("pg_dump", "pg_dump" in primary_lower),
    ("upgrade_rollback", ("upgrade" in primary_lower) and ("rollback" in primary_lower)),
]
for check_name, cond in required_primary:
    if cond:
        ok(f"primary_{check_name}")
    else:
        fail(f"primary_{check_name}", "missing from primary runbook")

if ("pip install" not in primary_lower) and ("serve --db" not in primary_lower):
    ok("primary_no_legacy_sqlite")
else:
    fail("primary_no_legacy_sqlite", "legacy pip install or serve --db found before Appendix")

for legacy_cmd in ("pip install -e ./toolkit", "notthott serve --db", "smoke_install.sh"):
    if legacy_cmd in text:
        ok(f"legacy_cmd_{legacy_cmd.split()[0]}")
    else:
        fail(f"legacy_cmd_{legacy_cmd.split()[0]}", f"missing legacy command: {legacy_cmd}")

# 3. Destructive schema.sql DROP TABLE warning & maintainer path override warning
schema_path = "head/internal/oracle2/schema.sql"
has_schema_path = schema_path in text
has_drop_table = "DROP TABLE" in text
near_warning = False
start = 0
while True:
    idx = text.find(schema_path, start)
    if idx == -1:
        break
    window = text[max(0, idx - 250) : min(len(text), idx + len(schema_path) + 250)].lower()
    if any(w in window for w in ("never", "warning", "destructive", "drop table")):
        near_warning = True
        break
    start = idx + 1

if has_schema_path and has_drop_table and near_warning:
    ok("schema_drop_warning")
else:
    fail(
        "schema_drop_warning",
        f"has_schema_path={has_schema_path} has_drop_table={has_drop_table} near_warning={near_warning}",
    )

if "/home/ian" in text and any(w in lower_text for w in ("override", "default", "maintainer")):
    ok("maintainer_defaults_warning")
else:
    fail("maintainer_defaults_warning", "missing warning to override /home/ian maintainer defaults")

# 4. Real CLI flag verification against captured binary --help
help_root = (tmpd / "help_root.txt").read_text(encoding="utf-8")
help_map = {
    "serve": (tmpd / "help_serve.txt").read_text(encoding="utf-8"),
    "oracle build": (tmpd / "help_oracle_build.txt").read_text(encoding="utf-8"),
    "oracle2load": (tmpd / "help_oracle2load.txt").read_text(encoding="utf-8"),
    "reprohash": (tmpd / "help_reprohash.txt").read_text(encoding="utf-8"),
    "manifest": (tmpd / "help_manifest.txt").read_text(encoding="utf-8"),
}

# Extract root commands from help_root COMMANDS section
root_cmds = set()
in_cmds = False
for hl in help_root.splitlines():
    if hl.strip() == "COMMANDS:":
        in_cmds = True
        continue
    if in_cmds:
        if hl.strip() == "" or not hl.startswith("   "):
            if hl.strip() and not hl.startswith("   "):
                in_cmds = False
            continue
        tok = hl.strip().split()[0]
        root_cmds.add(tok)

fences = []
in_fence = False
fence_lang = ""
fence_lines = []
for raw_l in text.splitlines():
    stripped = raw_l.strip()
    if stripped.startswith("```"):
        if not in_fence:
            in_fence = True
            fence_lang = stripped[3:].strip().lower()
            fence_lines = []
        else:
            fences.append((fence_lang, "\n".join(fence_lines)))
            in_fence = False
            fence_lang = ""
            fence_lines = []
    elif in_fence:
        fence_lines.append(raw_l)

invoked_subs = set()
checked_flags = 0

for lang, block in fences:
    if lang not in ("", "sh", "bash"):
        continue
    joined = re.sub(r"\\\n\s*", " ", block)
    for raw_line in joined.splitlines():
        line = raw_line.strip()
        if not line or line.startswith("#"):
            continue
        # Match notthott-go only at command position (start of line, or after ; & | ( )
        for m in re.finditer(r"(?:^|(?:&&|\|\||[;&|(]))\s*(?:\S*/)?notthott-go\s+([^;&|\n)]+)", line):
            rest = m.group(1).strip()
            parts = rest.split()
            if not parts:
                continue
            first = parts[0]
            if first in ("--help", "-h"):
                continue
            if first not in root_cmds:
                fail("cli_subcommand_valid", f"unknown notthott-go subcommand: {first}")
                continue
            if first == "oracle" and len(parts) >= 2 and parts[1] == "build":
                sub = "oracle build"
                after = " ".join(parts[2:])
            else:
                sub = first
                after = " ".join(parts[1:])
            if sub not in help_map:
                fail("cli_subcommand_help", f"unverified subcommand in docs: {sub}")
                continue
            invoked_subs.add(sub)
            flags = re.findall(r"--([a-z0-9][a-z0-9-]*)", after)
            for fl in flags:
                checked_flags += 1
                if f"--{fl}" not in help_map[sub]:
                    fail("cli_flag_valid", f"flag --{fl} not found in '{sub} --help'")

required_subs = {"serve", "oracle build", "reprohash"}
has_manifest_or_load = bool({"manifest", "oracle2load"} & invoked_subs)
if len(invoked_subs) >= 4 and required_subs.issubset(invoked_subs) and has_manifest_or_load:
    ok("cli_subcommands_covered", f"subs={sorted(invoked_subs)}")
else:
    fail("cli_subcommands_covered", f"got subs={sorted(invoked_subs)}")

if checked_flags >= 10:
    ok("cli_flags_verified", f"checked_flags={checked_flags}")
else:
    fail("cli_flags_verified", f"expected >= 10 flags checked, got {checked_flags}")

# 5. Relative Markdown links & backtick repo paths + balanced fences
fence_count = len(re.findall(r"^```", text, flags=re.MULTILINE))
if fence_count % 2 == 0 and fence_count > 0:
    ok("markdown_fences_balanced", f"fences={fence_count}")
else:
    fail("markdown_fences_balanced", f"unbalanced or zero fences: {fence_count}")

doc_dir = repo_root / "docs" / "evidence"
rel_links_checked = 0
for lm in re.finditer(r"\[[^\]]+\]\(([^)]+)\)", text):
    target = lm.group(1).strip()
    if target.startswith(("http://", "https://", "#", "mailto:")):
        continue
    rel_path = target.split("#", 1)[0]
    if not rel_path:
        continue
    rel_links_checked += 1
    if not (doc_dir / rel_path).exists():
        fail("relative_link", f"missing target for {target} under {doc_dir}")
ok("relative_links", f"checked={rel_links_checked}")

repo_paths_checked = 0
for pm in re.finditer(r"`((?:head|toolkit|scripts|docs)/[^`\s]+)`", text):
    rp = pm.group(1)
    if any(ch in rp for ch in ("<", ">", "*", "{", "}")):
        continue
    repo_paths_checked += 1
    if not (repo_root / rp).exists():
        fail("repo_path_exists", f"missing repo path: {rp}")
ok("repo_paths", f"checked={repo_paths_checked}")

# 6. No production DB name or maintainer-only secrets
forbidden_tokens = ("oracle_v2_b1_prod_02a730c3", "c739c0ab")
found_forbidden = [tok for tok in forbidden_tokens if tok in text]
if not found_forbidden:
    ok("no_prod_db_tokens")
else:
    fail("no_prod_db_tokens", f"found forbidden tokens: {found_forbidden}")

# 7. Run test_doc_lint.py and any SELF-HOST tests in toolkit/tests
lint_proc = subprocess.run(
    [sys.executable, "-m", "unittest", "discover", "-s", "tests", "-p", "test_doc_lint.py", "-v"],
    cwd=str(repo_root / "toolkit"),
    env={**os.environ, "PYTHONDONTWRITEBYTECODE": "1"},
    capture_output=True,
    text=True,
    check=False,
)
if lint_proc.returncode == 0:
    ok("test_doc_lint")
else:
    fail("test_doc_lint", f"exit={lint_proc.returncode}\n{lint_proc.stdout}\n{lint_proc.stderr}")

selfhost_test_files = []
tests_dir = repo_root / "toolkit" / "tests"
for tf in sorted(tests_dir.rglob("*.py")):
    if "SELF-HOST" in tf.read_text(encoding="utf-8", errors="ignore"):
        selfhost_test_files.append(tf)

for tf in selfhost_test_files:
    rel_mod = tf.relative_to(repo_root / "toolkit").with_suffix("").as_posix().replace("/", ".")
    tp = subprocess.run(
        [sys.executable, "-m", "unittest", rel_mod, "-v"],
        cwd=str(repo_root / "toolkit"),
        env={**os.environ, "PYTHONDONTWRITEBYTECODE": "1"},
        capture_output=True,
        text=True,
        check=False,
    )
    if tp.returncode == 0:
        ok(f"selfhost_test_{tf.name}")
    else:
        fail(f"selfhost_test_{tf.name}", f"exit={tp.returncode}\n{tp.stderr}")

print(
    f"SUMMARY pass_count={pass_count} fail_count={fail_count} "
    f"checked_flags={checked_flags} postgres_grep_ci={grep_ci_val} "
    f"selfhost_test_files={len(selfhost_test_files)}"
)
sys.exit(1 if fail_count else 0)
PY
