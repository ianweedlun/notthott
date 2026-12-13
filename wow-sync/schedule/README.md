# schedule/ — what owns a cadence here, and what does not

`wow-sync/AGENTS.md` lists this directory as "refresh jobs and their cadence
notes". This file is that note, plus the unit files and the cron adapters that
keep the host-local half of it alive.

## The recurring entry points

| what | how it is scheduled | where to look |
|---|---|---|
| `router/scripts/wow_kb_refresh.py`, with `client_build_promote.py` riding the same run | a Hermes cron job named `wow-kb-refresh`, created by the operator with `hermes cron create` | `hermes cron list` — **not installed on this host** (2026-12-04: *No scheduled jobs*) |
| `router/scripts/hotfix_sweep.py --if-due 3600` | `hotfix-sweep.timer` → `hotfix-sweep.service`, in this directory | `systemctl --user list-timers hotfix-sweep.timer` |
| `testing/census.py --live --file-issues --close-fixed` | the Hermes cron job `notthott census (hourly, live)`, created by the operator with `hermes cron create`; the script is `notthott_census.py` in this directory, installed into `~/.hermes/scripts/` | `hermes cron list` |
| `loop_refresh.py` — rebuild of `wow-site/data/loop.json` | the Hermes cron job `notthott loop refresh` (`7 * * * *`, no-agent), the script `notthott-loop-refresh.sh` in this directory installed into `~/.hermes/scripts/` | `hermes cron list`; `~/.hermes/cron/output/loop-refresh/receipts.jsonl` |

This file used to describe the first two rows as one job with two riders. Both
halves were wrong: the cron job was never installed here, and
`wow_kb_refresh.py` never called `hotfix_sweep.py`. The sweep is not wired into
that job now either — it has its own unit, because the read is host-local (the
client install and its `DBCache.bin`, no network) and a unit file in the repo
is reviewable in a diff, where a `hermes cron` entry lives in `~/.hermes` and
is not.

## Installing the timer

```sh
mkdir -p ~/.config/systemd/user
install -m 0644 wow-sync/schedule/hotfix-sweep.service \
                   wow-sync/schedule/hotfix-sweep.timer ~/.config/systemd/user/
systemctl --user daemon-reload
systemctl --user enable --now hotfix-sweep.timer
systemctl --user list-timers hotfix-sweep.timer
```

A user timer only runs while the user has a session unless lingering is on.
`loginctl enable-linger ian` makes it run without one; this host already has
`Linger=yes`.

## Installing the census adapter

```sh
install -m 0755 wow-sync/schedule/notthott_census.py ~/.hermes/scripts/notthott_census.py
```

`hermes cron create --script` takes a bare filename relative to
`~/.hermes/scripts/` and rejects an absolute path, so the cron job runs the
installed copy; this directory holds the source, and a rebuilt host installs
from here instead of rediscovering why the wrapper exists. The adapter's whole
job is the exit vocabulary: the census exits 1 when a run files findings, and
filing is the census doing its job, but the scheduler records any non-zero
exit as a failed job and `testing/loop_watchdog.py` reads a non-ok status as
`job-failed` — a host that registers the job without the adapter pages the
owner on every hour the census files (#418). The translation is one line
(`0 if done.returncode == 1 else done.returncode`); everything else passes
through, so a usage error (2) or a census that could not run (3) still fails
the job. `test_notthott_census.py` stubs the census's exits to prove it:

```sh
python3 wow-sync/schedule/test_notthott_census.py
```

## Installing the loop-refresh adapter

`wow-site/data/loop.json` is a committed projection, and
`testing/site_gates.py`'s `pulse-page` case refuses it once its
`generated_at` is 24 hours old. A rebuild only helps if it reaches `main`.
The first mechanism for that — `~/.hermes/scripts/notthott-loop-refresh.sh`,
registered in no cron job and running `git commit` in the shared checkout —
landed its rebuilds on whatever branch the checkout happened to hold (the last
such commit, `19a5591`, sits on `t_b7dc3d8a/legacy-points-spec` and never
reached main), and its header excused the absence of a PR by citing
`testing/merge_pr.py UI_FENCE` — a fence removed by owner ruling 2026-12-08
(`merge_pr.py:740`, "no fences"). Issue #345; PR #344 was the human rebuild
that cleared the red the rot caused.

```sh
# Scheduler note 2026-12-13: no clock is registered today — the cron fleet was
# deleted as an unlocked-writer hazard. This is the wiring for the day a clock
# is re-established under the one-clock doctrine (one no-agent job, one
# artefact, never an agent-waking cron):
install -m 0755 wow-sync/schedule/notthott-loop-refresh.sh ~/.hermes/scripts/
hermes cron create "7 * * * *" --name "notthott loop refresh" \
    --script notthott-loop-refresh.sh --no-agent --deliver local \
    --catch-up on
```

`loop_refresh.py` owns the decision, as with the timer above: it wakes hourly
but rebuilds only once `origin/main`'s artefact ages past
`--if-due-hours 18` (the old script's threshold, inside the gate's 24-hour
bound). A rebuild cuts a worktree from `origin/main` — the shared checkout is
used for its `.git` and holds no commit from this job — runs the worktree's
own `testing/loop_export.py` plus `--verify`, and refuses to push unless
`site_gates.py --only pulse-page` is green at the new bytes. The drift goes
up as `lane/repair-pulse-<utc-stamp>`, the body passes
`testing/pr_preflight.py` before `gh pr create`, and the merge is the land
tick's (`testing/land.py`, one green `lane/repair-*` PR per 15-minute run) —
this job opens PRs and never merges them. If main is past the 24-hour bound
and an open pulse PR is older than the 6-hour grace window, its head can no
longer go green (CI runs `pulse-page` against it), so the re-issue closes
that stale PR instead of stacking behind it.

Exit vocabulary is the adapter contract, same lesson as the census row:
0 quiet tick, pending PR, no drift, or PR opened; 1 a named refusal (export,
verify, gate, preflight, push, or a kill switch on the lane); 2 cannot
operate. Every non-zero means look, nothing on the healthy path raises one.
`testing/loop_watchdog.py` reads the job's status for `job-failed`, and one
receipt line per healthy tick lands in
`~/.hermes/cron/output/loop-refresh/receipts.jsonl`, so a job that quietly
stopped is visible in that file's last stamp. `test_loop_refresh.py` drives
the whole tick against a stub tree and asserts the #345 regression directly:
the checkout's current branch and its uncommitted work survive a full run,
and the pushed commit's parent is `origin/main`:

```sh
python3 wow-sync/schedule/test_loop_refresh.py
```

Scope against #418 (flagged on card t_1bda0fc0): this and the census adapter
are two units — distinct files, distinct cadences, distinct exit meanings.
Neither may install under the other's bare name or translate the other's
codes, and this unit files no issues, reads no census, and edits none of the
census's three files.

## The cadence is the script's, not the timer's

The timer wakes the sweep once an hour. `--if-due 3600` and
`wow-sync/state/hotfix-sweep-due.json` decide whether that wake does any work,
so a manual `systemctl --user start hotfix-sweep.service` inside the window
declines out loud and exits 0:

```
hotfix sweep: skipped not-due: last run 3s ago, window 3600s (/…/hotfix-sweep-due.json)
```

One stamped read an hour, never a busy loop.

## What the first run found on this host

**Cache absent.** The sweep looks for
`wow-client/_forever_/Cache/ADB/enUS/DBCache.bin`; the client has no `ADB`
directory at all:

- `wow-client/_forever_/Cache/` holds `WDB/enUS/*.wdb` (quest, creature, npc,
  gameobject, pagetext, petition) and nothing else. That is the client's own
  world cache, not the server's hotfix layer.
- There is no `forge` binary on `PATH` either, so a cache that appeared
  tomorrow would still not be readable until that is installed.

The run says so by name and exits 20:

```
hotfix sweep: skipped cache-absent: no DBCache.bin at …/wow-client/_forever_/Cache/ADB/enUS/DBCache.bin
```

Only a run that actually read something stamps `hotfix-sweep-due.json`, so the
absent-cache run stamps nothing and the next tick retries rather than waiting
out an hour over a cache that is still missing. `wow-sync/databases/hotfix/`
does not exist until a real sweep writes into it.

The unit is therefore *failed*, not green, while the cache is absent — it exits
20, and `SuccessExitStatus=10` covers only a run that wrote findings. That red
is the signal, not a bug to be silenced: it is also the answer to "does Forever
ship a hotfix layer on this install" — not yet, and the journal line names the
path it looked for.

## What has no cadence

- **The about portrait.** `router/scripts/character_render.py` refreshes
  `wow-sync/databases/character-renders/<slug>.png` and its sidecar, and its
  only caller is `router/scripts/wow_character_sync.py` (the `--armory` import).
  It runs when a character is imported, not on a timer. `/about` therefore
  states the sidecar's own `fetched_at` stamp rather than an interval.
- **Character state.** Same command, same trigger: an importer run, a dump
  upload, or an armory import.
- **The read model.** `wow_read_build.py` runs from the promote path and from a
  recipe, never from a clock of its own.

## The rule this file exists for

A sentence that states a cadence has to name the job that keeps it, in this
directory. A cadence claim with no job behind it is a promise to a visitor that
nothing on this host will keep — that is how `/about` came to say the portrait
was "refreshed hourly" while no such job existed anywhere. The same claim about
the hotfix sweep survived in this file for the same reason: it named a rider
that nobody had written.
