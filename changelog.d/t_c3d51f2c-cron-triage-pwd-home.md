### Fixed

- `testing/cron_triage.py` resolves a wrapped job's bare script name from the
  executing uid's passwd entry, not the environment. When the platform cron
  bridges `HOME` to the profile home, `Path.home()/.hermes/scripts` points at
  a nonexistent nesting and resolution survived only if `HERMES_HOME` happened
  to be set in the child — job `9f9149c80e41` flapped FileNotFoundError at
  17:00/18:00 and ran green at 19:00/20:00 on 2026-12-12 with the same tree
  and the same script. The passwd-entry spelling now leads `SCRIPT_DIRS` ahead
  of the bridged `Path.home()` variant (kept for moved homes), and the
  self-test plants a bridged-home case: with `HOME` bridged and `HERMES_HOME`
  unset the real scripts dir must still resolve, and `HERMES_HOME/scripts`
  must still lead when set.
