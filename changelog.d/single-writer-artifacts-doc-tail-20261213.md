### Changed

- **The pulse and projection artefacts are single-writer now.**
  `roadmap_snapshot._emit` — the one write both the census's post-create
  refresh and a manual `--write` go through — takes a cross-writer flock under
  `<root>/.git/` and writes atomically (tmp + replace); `loop_export.write`
  writes atomically and its docstring names the writer pair with
  `loop_refresh.py` and the guard that serialises them (the lander's clean-tree
  requirement). Named unlocked writers by the second blind audit
  (2026-12-13).
- **The docs tail is de-canonized.** The eleven remaining pages that taught
  the deleted cron fleet as current procedure (`WATCHDOG.md`, `CEILING.md`,
  `ITERATIONS.md`, `torture/LEDGER.md`, `TELEMETRY.md`, `TRIAGE.md`,
  `DIGEST-2026-12-05.md`, `wow-sync/schedule/README.md`, `testing/README.md`,
  `AGENTS.md`, the smoke-models recipe) now carry 2026-12-13 scheduler
  notes; the present-tense tick passages in `serving.md`, `branching.md` and
  `data.md` read as past.
