# #425 — Rare-pin verifier statement count

The verifier now compares the read-only SQL `COUNT(*)` to the count published by `/api/v1/manifest` on the same target it probes for rare pins. A rebuild can change the total without breaking the verifier, but mismatched database and HTTP counts still fail. The SQL count must be a positive integer; the manifest must return HTTP 200 and a JSON integer at `export.statement_count`. Transport errors, other HTTP statuses, invalid JSON, missing values, and non-integers (including booleans) fail rather than skip the check. The ten functional assertions and port handling are unchanged.

## Exact change

Before:

```python
stmt_cnt = sql_rows("SELECT count(*)::bigint FROM public.statements")[0]
report(stmt_cnt == 863001, "db_statements_count_863001", f"count={stmt_cnt}")
```

After:

```python
stmt_cnt = sql_rows("SELECT count(*)::bigint FROM public.statements")[0]
manifest_cnt = None
manifest_error = ""
try:
    response = subprocess.run(
        ["curl", "--silent", "--show-error", "--max-time", "5",
         "--write-out", "\n%{http_code}", BASE + "/api/v1/manifest"],
        check=True, capture_output=True, timeout=6,
    )
    body, status = response.stdout.rsplit(b"\n", 1)
    if status != b"200":
        raise ValueError(f"HTTP {status.decode('ascii')}")
    manifest_cnt = json.loads(body)["export"]["statement_count"]
except (OSError, subprocess.SubprocessError, ValueError, KeyError, TypeError) as exc:
    manifest_error = f" error={exc}"
report(type(stmt_cnt) is int and stmt_cnt > 0 and type(manifest_cnt) is int and manifest_cnt == stmt_cnt,
       "db_statements_count_matches_manifest", f"sql={stmt_cnt!r} manifest={manifest_cnt!r}{manifest_error}")
```

## Read-only live verification

A preliminary GET confirmed the manifest field and type:

```bash
curl -fsS --max-time 5 http://127.0.0.1:8123/api/v1/manifest |
  python3 -c 'import json,sys; d=json.load(sys.stdin); v=d["export"]["statement_count"]; print(f"export.statement_count={v!r} ({type(v).__name__})"); assert type(v) is int'
```

Output: `export.statement_count=870588 (int)`.

Commands from the worktree root:

```bash
export PGOPTIONS='-c default_transaction_read_only=on'
export DSN="dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql options='-c default_transaction_read_only=on'"
EXTERNAL_BASE=http://127.0.0.1:8123 PORT=19340 bash scripts/verify_zone_rare_pins.sh
EXTERNAL_BASE= PORT=19341 bash scripts/verify_zone_rare_pins.sh
EXTERNAL_BASE= PORT=19340 bash scripts/verify_zone_rare_pins.sh
ss -tln '( sport >= :19340 and sport <= :19349 )'
```

Before the fix, external mode exited 1:

```text
FAIL db_statements_count_863001 count=870588
SUMMARY pass_count=10 fail_count=1
```

After the fix, both external and self-start mode exited 0:

```text
PASS db_statements_count_matches_manifest sql=870588 manifest=870588
SUMMARY pass_count=11 fail_count=0
```

Self-start additionally printed `PASS cleanup_port_released port=19341` and, on the second run, `PASS cleanup_port_released port=19340`. `ss` showed no listeners in the assigned range afterward. Production received only GET requests and read-only SQL queries; it was not restarted.

## Negative proof

From the worktree root, `python3 ../probe_manifest.py` ran the unmodified candidate script in external mode with a temporary `curl` shim on `PATH`. The shim intercepted only the manifest URL and returned the fixture body plus the status trailer that `curl --write-out` normally appends. SQL and the ten functional checks still used live read-only sources. The shim and harness are not part of the commit.

For HTTP 200 with `{"export":{"statement_count":1}}`, the script printed:

```text
FAIL db_statements_count_matches_manifest sql=870588 manifest=1
SUMMARY pass_count=10 fail_count=1
```

The script exited 1. HTTP 302 (even with a matching integer body), invalid JSON, a missing key, null, a numeric string, a float, a boolean, and curl exit 7 each also produced `SUMMARY pass_count=10 fail_count=1` and exit 1.

## Local gates

- `bash -n scripts/verify_zone_rare_pins.sh` and `git diff --check` exited 0. `git diff --summary` shows no mode change; the script remains `100755`.
- `cd toolkit && PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s tests -p 'test_doc_lint.py' -v`: 9 tests, `OK`, exit 0.
- `cd head && NOTTHOTT_DSN= go test -mod=readonly -count=1 ./...`: 51 packages passed, four had no tests, exit 0.
- `cd toolkit && PYTHONDONTWRITEBYTECODE=1 /usr/bin/python3 -m unittest discover -s tests -t . -v`: 1,012 tests, `OK`, exit 0. The first interpreter lacked PyYAML; the system interpreter had the test extras already installed. No toolkit files changed between bases.
