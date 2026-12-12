Card: t_79a6a7cd — second repair of the triaged-runner capability (#479's fix had a
short-circuit that defeated itself in the real cron environment).

The cron child's working directory is the scripts directory itself. The first
fix's resolve_command returned an "existing" command untouched — and since
the bare name exists relative to that cwd, every wrapped job skipped
resolution entirely and handed subprocess a bare name, which execvp() looks
up via PATH only, never cwd. All five triaged jobs (census, torture tick,
queue watchdog, AH snapshot, hygiene tick) kept failing at exit 127 with the
fix live in the tree; my shell repros passed because my cwd was the scripts
PARENT, where the exists() check was false.

testing/cron_triage.py now resolves every bare name through the search dirs
and drops the exists-in-cwd short-circuit; the search dirs gain
HERMES_HOME/scripts ahead of the real-home spelling, because the platform
bridges HOME to the profile home in cron children (Path.home() observed at
/home/ian/.hermes there — drift/state files were splitting across two homes
until this ordering landed). Self-test grows from 15 to 16 checks with the
cwd short-circuit canary planted. Verified live through the real platform
launcher, all five triaged jobs: "Ran now: succeeded." (queue watchdog job
b4e8b077e495 plus census, torture tick, AH snapshot and hygiene tick), and
the drift log carries the pre-fix verbatim line "command not found:
notthott-queue-watchdog.sh" from the 18:45 tick on the origin/main bytes.
Determinism ratchet untouched: the frozen missing list for cron_triage.py is
unchanged.

Script: testing/cron_triage.py
Self-test: python3 testing/cron_triage.py --self-test
Self-test output: self-test: PASS — 16/16 checks passed, 3 planted defects caught
Replay: python3 testing/cron_triage.py --replay testing/fixtures/cron-triage-cases.json
Replay output: replay: 10/10 cases pass
Fixture source: testing/fixtures/cron-triage-cases.json, unchanged from #477; the new canary plants an in-cwd dummy in the scratch dir and requires resolution through the search dirs anyway
Bindings: python3 testing/cron_triage.py --check-bindings
Bindings output: bindings: 6 owner classes, every pattern load-bearing
Header: python3 testing/cron_triage.py --header
Header output: {"source": "testing/cron_triage.py OWNER_CLASSES; routing contract ruled by the owner 2026-12-12", "build": "committed with the tool; no generated inputs", "content_checked_at": 1797109200, "classes": ["blocked", "sudo", "spend", "kill-switch", "sign-off", "retry"]}

Attack: the exact class — a bare target name that exists in the process cwd, run on both byte versions, cwd being where the cron child actually runs
Attack command: cd testing/fixtures/land && python3 "$(git rev-parse --show-toplevel)/testing/cron_triage.py" --job qrw-cwd-new2 -- cwd-dummy.sh
Attack output: origin/main bytes: exit 127, drift line "command not found: cwd-dummy.sh (cwd-dummy.sh)" — the exists-in-cwd short-circuit returned the bare name and execvp() found nothing. This branch: exit 0, drift line "drift: cwd-resolved" — the same name resolved through SCRIPT_DIRS and ran. (A neutral target name matters: an owner-class word in a script name, like "repin", makes the run's own lines classify into a Telegram page instead of the drift log — discovered live tonight.)
Forced change: the exists-in-cwd short-circuit is removed — a bare name always resolves through SCRIPT_DIRS (HERMES_HOME/scripts, the real-home scripts dir, cwd) — and the 16th canary plants the class: a bare name that exists in the process cwd must still resolve through the search dirs, because subprocess execs bare names via PATH only.

## Not-applicable: no data table touched, no gate besides the wrapper's own is changed
