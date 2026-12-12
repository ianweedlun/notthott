# cron triage — how a no-agent cron script's output reaches the owner

Source of truth: `testing/cron_triage.py`. It exists because the owner ruled
(2026-12-12) that Telegram is for executive decisions only: blocked
needs_input cards, pending sudo/root steps, spend decisions, kill-switch/ESTOP,
release sign-offs, and twice-retried failures. Everything else a cron prints
is drift — it belongs on the pulse page, pulled when wanted, not pushed.

## What the wrapper does

    python3 testing/cron_triage.py --job <name> -- <original command>

- Resolves a bare command name against the working directory and
  `~/.hermes/scripts/` (the platform cron resolves a job's own script field
  that way; `subprocess` does not). A target with no execute bit runs through
  the interpreter its extension names — the cron runner never required the
  bit. A command that cannot even start is a counted failure (exit 127, the
  line lands in the drift log), so a crash-looping job still reaches the
  two-failure page instead of dying before its counter is written — the
  first-tick crashes of 2026-12-12 did exactly that.
- Classifies each stdout/stderr line against owner-class patterns
  (`OWNER_CLASSES` in the source — changing them is a routing change and rides
  a PR).
- Owner-class lines, or a second consecutive non-zero exit, are escalated as
  one Telegram message via `hermes send --to telegram`.
- Every other non-empty line is appended, JSONL, to
  `~/.hermes/state/notthott/cron-drift.jsonl` — the pool the pulse lane draws
  from. Nothing is printed to stdout, so local delivery is always silent when
  healthy.
- The wrapped command's exit code passes through unchanged.

## Wiring (host side, owner-applied)

The cron job's script field is a bare filename under `~/.hermes/scripts/`, so
each wrapped job needs a thin runner installed there:

    #!/usr/bin/env bash
    exec python3 /home/ian/notthott/testing/cron_triage.py \
        --job <name> -- <original script> "$@"

Each of the five no-agent paging jobs (`census`, `torture tick`, `queue
watchdog`, `hygiene tick`, `AH snapshot sync`) is then edited to
`--deliver local` with the runner as its script. The sixth paging job, the
`board worker`, is an agent job, not a script job: its script field stays
empty and only its `--deliver` is set to `local` — its routine report is
drift, and the needs-owner facts it finds (blocked cards) are paged by the
wrapped queue watchdog. Until the runners are installed and the edits
applied, the jobs keep their current delivery.

## Self-test

`python3 testing/cron_triage.py --self-test` plants a fixture per branch:
line classification for all six owner classes, drift append, escalation via a
stubbed sender (`NOTTHOTT_TRIAGE_SEND`), the two-failure retry rule, bare-name
resolution (with and without the execute bit), and the command-not-found path
(a missing command must return 127 and page on its second failure, never
crash-loop silently). A green `--self-test` is the gate for any change to this
file.
