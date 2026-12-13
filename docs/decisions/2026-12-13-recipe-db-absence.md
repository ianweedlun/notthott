# Recipe tree absence — accepted, not rebuilt

Date: 2026-12-13
Status: owner ruling, executed 2026-12-13 (card `t_40bcb433`).
Origin: the seam-contract review's symlink sweep (card `t_4c31f153`, attempt 2)
found the staged recipe tree's three core databases dangling.

## The situation

The staged data tree `wow-sync/databases/recipes/recipe-db/` (gitignored,
~700 MB by design, reproducible from `RELEASES/0.3.md`) holds three symlinks
into `/home/ian/src/wow-tools/wow-forever-db/` — a checkout that no longer
exists anywhere on the host:

- `recipes.db` → `.../verified_recipes.db`
- `vendor/ah_cache.db` → `.../ah_cache.db`
- `vendor/wow_forever.db` → `.../wow_forever.db`

`AGENTS.md` already rules "do not go looking for it", so repointing is
impossible; the only restoration is a rebuild from the `v0.3` release assets.

## The decision

**Accept the absence.** The recipe commands (`recipe_tool.py`, `sniper.py`,
`xcheck_blizzard_api.py`, `blizzard_forever.py`) are unavailable by name on
this host, and the tree is not rebuilt.

Reasons, in the owner's own framing:

1. The tree is on death row: the reboot founding intent
   (`2026-12-13-reboot-founding-intent.md`) retires this implementation once
   the new repo's data module exists, and recipe tooling returns with that
   module when it does.
2. Rebuilding ~700 MB of staged data to serve tooling for a dying tree is
   ceremony, not repair. The repo's own doctrine already treated the staged
   tree as optional: absent, the commands are unavailable by name — not
   broken.

## What this does and does not affect

- No shipped capability row assumes the recipe commands. The capability
  matrix's market rows read the committed `wow-auction/router/scripts/` code,
  not the staged tree.
- `testing/money_contract.py` already classifies the recipe-db formatter
  copies as `OPTIONAL` targets: on a checkout without them the gate reports a
  named skip, never a silent pass. Nothing in the gates goes red from this
  ruling.
- The `Build & test` recipe-db block in `AGENTS.md` remains as the reference
  for a host that stages the tree. When `AGENTS.md` is next edited, fold a
  pointer to this record into the Dev environment bullet — it was left
  untouched here only because the file is owner-gated and the owner was
  away from the keyboard.

## The other dangling links

Three sibling symlinks at the dead `/home/ian/notthott` path
(`quests.json`, `databases/databases`, `icons/node_modules`) were repaired by
the orchestrator during the same sweep; this record covers only the recipe
tree, whose targets no longer exist to point at.
