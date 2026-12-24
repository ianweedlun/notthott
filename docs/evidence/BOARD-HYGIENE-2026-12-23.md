# Board Hygiene — 2026-12-23 (run 2026-12-22 22:30 EST)

Task: t_3c217019. Scope: measure workspaces/worktrees, prune only reversible parts.
Card rules honored: no `rm -rf` of done-card workspace dirs, no push, no new cards,
`git worktree remove --force` + `git worktree prune` only for done/archived-card
worktrees, never for running/todo/blocked cards or done cards that are parents of
open cards.

## 1. Measured (before)

- `/home/ian/.hermes/kanban/boards/notthott/workspaces`: **1.2G** (after prune: **1.1G**)
- Registered worktrees (`git worktree list`): 28 incl. main repo + deploy worktree.
- Cross-ref method: board DB read-only (`file:...kanban.db?mode=ro`), per-workspace
  dir name → `tasks.status`; `task_links` used to protect done cards that are parents
  of open cards; `git status --porcelain` per worktree for dirt; each worktree HEAD
  checked against `origin/main`/`main` reachability.

## 2. Pruned (18 worktrees, all clean, all done-card work)

Every removed worktree was `git status --porcelain`-clean, and its HEAD is a
pre-squash branch tip whose content already landed on `origin/main` via squash-merge
PRs. For full reversibility each HEAD was pinned to a ref `refs/hygiene/<label>`
before removal (recover with `git worktree add <path> refs/hygiene/<label>`).

| Label | Task | Status | HEAD pinned |
|---|---|---|---|
| t_12e44567 | t_12e44567 | done | 1723cc0 |
| t_2f87f8f2 | t_2f87f8f2 | done | 659c23d |
| t_5dd39ba6 | t_5dd39ba6 | done | 8dbc3b3 |
| t_6248aaa6-qa15 | t_6248aaa6 | done | 2254164 |
| t_67b8144b | t_67b8144b | done | 747ceac |
| t_779ce1ab | t_779ce1ab | done | cb401cd |
| t_7a862520 | t_7a862520 | done | 27e314d |
| t_8e03d6a0 | t_8e03d6a0 | done | b2b6382 |
| t_d2be4f29 | t_d2be4f29 | done | 437bca8 |
| land.Kfv9CM | (orchestrator landing scratch) | — | 4b79336 |
| land.nY5tDx | (orchestrator landing scratch) | — | 8ba63fb |
| dwight-qa10 | (dwight QA round 10 scratch; round 10 done) | — | e18ea4a |
| dwight-qa11 | (dwight QA round 11 scratch; round 11 done) | — | b7cc8f6 |
| qa16-wt (repo root) | QA round 16 (t_06ab22e8 done) | done | 6240fc7 |
| wt-a11y2 (repo root) | a11y polish (t_2b6d4a51/t_6248aaa6 done) | done | 55237ce |
| wt-nav (repo root) | UX P0.1 nav (t_790d6c7d done) | done | e22b9d3 |
| wt-qa13 (repo root) | QA round 13 (t_ea0dc5b0 done) | done | e6d17d7 |
| wt-qa15fix (repo root) | QA-15 REDs fix (t_0f9db083 done) | done | 738585d |

Repo-root leftovers `qa16-wt/`, `wt-a11y2/`, `wt-nav/`, `wt-qa13/`, `wt-qa15fix/`
are gone from the repo root. `git worktree prune` rc=0.

## 3. Deliberately NOT touched

- `t_2dcc274a/wt` (done, 12M) — done card but parent of open cards → protected.
- `t_ebe1cc91/wt` (fry 3D spike, **running**) — protected. (Its HEAD moved during
  the sweep, f34551f, confirming live use.)
- `wt-chainb` (repo root, appeared during sweep @3342224) — belongs to the running
  ask-graphics Card B chain work (t_0e2d7d52) → protected.
- `/home/ian/notthott-serve/deploy` — live deploy worktree, never touched.
- `/tmp/*` (10 worktrees, ~95M total — auto-wiped on reboot; **list only, no action**):
  askgraph 9.0M, brief.0TNDRS 9.6M, filters-brief-wt 9.7M (note: DIRTY untracked
  docs/evidence/SEARCH-FILTERS-BRIEF.md earlier; head now 87bc428, associated with running card
  t_c945de4f — leave alone), p02fix.2114897 12M, plan19 9.1M, qa14-wt 9.1M
  ([qa14-report] branch checked out here), qa17.rXgc 9.4M, skillsaudit 9.0M,
  uxplan-wt 8.9M, uxplan2 9.0M.

## 4. Done-card workspace DIRECTORIES (owner decides — not deleted)

`hermes kanban gc` only prunes task_events/worker logs (retention flags only); there
is no workspace-dir cleanup in gc and no completion/archive hook removes them —
silent accumulation confirmed. These done-card dirs remain under
`/home/ian/.hermes/kanban/boards/notthott/workspaces/`:

| Dir | Size | Task |
|---|---|---|
| t_573ad86e | **1.1G** | t_573ad86e — Map art discovery (fry). The dominant consumer. |
| t_2dcc274a | 12M | Maps v1 Card B — also protected as parent of open cards |
| t_39dae0b6 | 2.6M | QA round 09 |
| t_2b6d4a51 | 276K | A11y polish |
| t_909b7f42 | 24K | Land Oracle layer |

Plus ~30 tiny (4.0K) done-card dirs. Owner call: deleting t_573ad86e (1.1G) recovers
~95% of the workspaces footprint; its deliverable (docs/evidence/MAP-ART-DISCOVERY.md) already
landed via PR.

## 5. Remaining registered worktrees after prune (6)

| Path | Head | Why it stays |
|---|---|---|
| main repo | a1e26b3 [main] | — |
| t_2dcc274a/wt | 5039720 | done but parent of open cards |
| t_ebe1cc91/wt | f34551f | running (3D spike) |
| notthott-serve/deploy | 3342224 | live deploy |
| wt-chainb | 3342224 | running Card B chain |
| 10 × /tmp/* | various | reboot-wiped; listed above |

## 6. Notes / flags

- 18 `refs/hygiene/*` refs now pin the removed worktree HEADs. Once you're satisfied
  nothing is needed, delete with:
  `git for-each-ref refs/hygiene --format='%(refname)' | xargs -n1 git update-ref -d`.
- Local branches (qa/round-11, qa/round-12, wt/qa-round-13, wt/qa-round-14-report,
  qa14-report, DISCOVERY-2, audit/*, backup/*, fry/*, ready/*, spike/*, wip/*) were
  left alone — refs cost ~nothing and deleting them is owner's call. `qa14-report`
  is checked out in /tmp/qa14-wt.
- Local scratch branches from landing (land/*) live on the remote (SHA-256) and were
  not touched.
- Deleted-card workspace dirs do not exist as a problem: every t_* dir in the
  workspaces root maps to a task in the board DB.
