# Recipe tree — the absence ruling a repair overtook

Date: 2026-12-13
Status: record of a collision between an owner ruling and a concurrent
repair. The repair's world is the true one; this record supersedes the
same-day decision record landed as PR #498 (`2026-12-13-recipe-db-absence.md`,
deleted here), which asserted an absence that no longer existed when it
merged.

## Sequence (all times ET, 2026-12-13)

1. Card `t_40bcb433` opened: three staged-recipe-tree DB symlinks dangle at
   the deleted `/home/ian/src/wow-tools/` checkout; the owner is asked to
   pick **rebuild** or **accept absence**.
2. **16:22 — the card's own dispatch found the premise false.** The
   2026-11-30 db cutover had already moved all three databases into the
   in-tree `wow-sync/databases/recipes/wow-forever-db/` namespace, fresher
   than the dead checkout ever was. What actually killed the recipe commands
   was a second dead root: nine staged scripts hardcoded
   `sys.path.insert(0, '/home/ian/notthott/...')` — the pre-rename workspace
   path, gone entirely — so every command died
   `ModuleNotFoundError: db_paths` before touching a database. The worker
   repaired the staged tree (repointed the three symlinks relative into the
   live namespace, rewired the nine resolvers to `__file__`-relative paths,
   rebuilt the derived `api_*` index, gave `sniper.py`/`flips.py` named
   `missing_dependency` refusals for the retired HUD `tsm_prices.py`),
   completed the card with verified runs, and triaged `xcheck --strict`'s
   185 api-vs-db2 mismatches as API build drift in `t_154fba29`.
3. **~16:35 — the owner ruled "accept absence"**, asked rebuild-vs-accept
   from the stale premise in a separate session that could not see the
   repair in flight.
4. **16:47 — PR #498 landed that ruling** as a decision record asserting the
   three DBs "dangle ... with no copy of the targets anywhere on the host".
   Every one of those claims was measured-false at merge time; the
   contradiction alert posted on the card at 16:44 was not read before the
   merge. That is the process failure this record exists to name.

## The world that is true

Verified on the host after the merge, by re-run:

- `recipes.db -> ../wow-forever-db/verified_recipes.db`,
  `vendor/ah_cache.db` and `vendor/wow_forever.db` resolve (relative links
  into the live namespace).
- `python3 recipe_tool.py list` shows 5 verified recipes;
  `python3 recipe_tool.py audit` reports `5 recipes + 34 claims, 0 failures`.
- `xcheck_blizzard_api.py --strict` runs end-to-end; its drift rule lives in
  `t_154fba29`.

The owner's accept-absence ruling was made on a false premise and is moot:
there was no absence to accept, and none took effect — the repair is the
record. The unavailable-by-name register is unchanged (the HUD scripts
remain the only entry, per `AGENTS.md`), and `AGENTS.md`'s staged-tree
doctrine needed no edit: "where it is absent the recipe commands are
unavailable by name, not broken" describes a world where they are present
and working.

## Lessons

- A document recording host-state must be re-verified against the host at
  merge time, not at ask time. The evidence went stale between the question
  and the merge, and the merge proceeded on the stale answer.
- One decision card, two workers, is a race the owner's answer cannot win:
  whoever holds the card owns the owner question. Until the board enforces
  that, an orchestrator contradiction alert on a card is a stop-merge signal,
  not an FYI.
