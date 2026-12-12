## What

Repair of the capability #477 landed (card t_79a6a7cd). The four triaged cron
jobs (census, torture tick, queue watchdog, AH snapshot) crash-looped on
every tick since the merge: the runners pass their target as a bare filename
and `subprocess` resolves bare names via PATH only, which does not include
`~/.hermes/scripts`. Worse, the crash raised out of `run()` before the
consecutive-failure state was written, so the two-failure page never fired —
the crash-loop was silent, and no state, no page, no drift line existed to
say so.

`testing/cron_triage.py` now resolves a bare command name against the
working directory and `~/.hermes/scripts/` (the same resolution the platform
cron applies to a job's script field); a target without an execute bit —
`notthott_census.py` and `wow_ah_sync.py` are plain -rw-rw-r-- — launches
through the interpreter its extension names. A command that cannot start is
caught in `run()`: counted failure, exit 127, line drift-logged, so the
retry escalation owns it instead of a traceback. `--self-test` grows from
10 to 15 checks covering both new branches. `wow-sync/schedule/cron-triage.md`
records the resolution and not-found contract; `changelog.d` carries the
fragment. `.determinism.toml` is untouched: the frozen identity's `missing`
list is unchanged (no debt paid, no retirement), and its trust-root pin is
already stale from #477 — the re-pin after this merge covers both.

## Proof
Script: testing/cron_triage.py
Self-test: python3 testing/cron_triage.py --self-test
Self-test output: self-test: PASS — 15/15 checks passed, 3 planted defects caught
Replay: python3 testing/cron_triage.py --replay testing/fixtures/cron-triage-cases.json
Replay output: replay: 10/10 cases pass
Fixture source: testing/fixtures/cron-triage-cases.json, unchanged from #477 — no routing class moved
Bindings: python3 testing/cron_triage.py --check-bindings
Bindings output: bindings: 6 owner classes, every pattern load-bearing
Header: python3 testing/cron_triage.py --header
Header output: {"source": "testing/cron_triage.py OWNER_CLASSES; routing contract ruled by the owner 2026-12-12", "build": "committed with the tool; no generated inputs", "generated_at": 1797117337, "content_checked_at": 1797109200, "classes": ["blocked", "sudo", "spend", "kill-switch", "sign-off", "retry"]}

Attack: the wrapper without the fix cannot start a bare runner target and dies before the failure counter — the silent crash-loop
Attack command: git show origin/main:testing/cron_triage.py | python3 - --job census-repro -- notthott_census.py
Attack output: Traceback (most recent call last): / File "<stdin>", line 257, in <module> / ... / FileNotFoundError: [Errno 2] No such file or directory: 'notthott_census.py' — exit 1, no drift line appended, and the census-repro state file is never written, so the two-failure page can never fire. The same invocation against this branch's testing/cron_triage.py exits 0 with the census self-test's lines in the drift log.
Forced change: resolve_command() resolves bare names against cwd and ~/.hermes/scripts/ with an interpreter fallback for no-exec-bit targets; run() catches FileNotFoundError as a counted 127 failure so the two-failure page fires.

## Not-applicable: no data table touched

Card: t_79a6a7cd.
