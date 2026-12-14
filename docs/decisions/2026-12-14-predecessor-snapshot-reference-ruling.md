# Predecessor snapshot as consult-only reference — owner ruling

**Date:** 2026-12-14
**Ruling by:** the owner (Ian), stated in conversation this date.
**Status:** proposed — merges as the recorded owner decision.

## The decision

The predecessor public snapshot at
`~/backups/notthott-public-snapshot-20261205.git` (single commit
`612ed6d`, "Public snapshot of notthott at 2026-12-05T06:03Z") is
designated a **consult-only reference** for the reboot.

Agents working in this tree (session, crew seats, cron tender) may read it
freely and are expected to consult it **before** blocking on any
"where does this come from / how did the old tree do it" question:
procedures, schemas, data inventory, sync tooling behaviour, docs, and
prior refutations all live there.

## What this ruling does NOT lift

The import ban stands. Nothing from the snapshot — code, databases, gate
scripts, fixtures — is copied into this tree by this ruling. The
founding intent is unchanged: the contracts survive, the code does not.
Re-implementing a procedure read from the snapshot in this tree's own
modules is permitted and is the expected pattern; wholesale code import
still requires a per-instance owner decision.

## Why this exists

The first real blocker hit by the march (M2, staging the real KB) was
blocked as "owner data, not an agent's to guess" — while the snapshot
carried the entire `wow-sync/` scaffolding, the client-build CDN
configs (`1.60.1.71139`), the sync scripts, and the documented
data-sourcing ladder. The KB itself (`wow_forever.db`) is absent
(gitignored out of the snapshot; `~/src/wow-tools` is gone from this
host), but the **procedure to rebuild it** is present. The owner's goal
is that agents get past such blockers on their own: consult the
reference first, block only on decisions that are genuinely the
owner's (which data source to sanction, which ladder rung, spend,
security).

## Standing defaults this ruling sets

- Before any `needs_input` block citing missing knowledge, the blocking
  agent checks the snapshot. A block that the snapshot answers is a bug
  in the block.
- The ladder in `2026-12-14-idea-inventory.md` remains the sourcing
  order; the data-policy gate's bright lines (no Wowhead fetcher)
  bind any rebuild performed under this ruling.
- Provenance is unaffected: data rebuilt from client files via the
  snapshot's procedures enters the read model with its own source and
  age, the same as any other data.
