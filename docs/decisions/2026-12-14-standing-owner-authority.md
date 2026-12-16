# Standing owner authority — pre-cleared decisions

**Date:** 2026-12-14
**Ruling by:** the owner (Ian), stated in conversation this date:
*"let's clear as many explicit owner decisions now as we can … my goal
is to make it near impossible for me to be the blocker."*
**Status:** recorded owner decision; merges on green checks.

This document converts every recurring owner-decision point into a
standing rule. Each ruling below is pre-approved; agents act on it
without a per-instance ask. A decision NOT listed here remains the
owner's. Revocation: the owner may retract any ruling in one sentence;
this document is then amended by PR.

## R1 — Data sourcing and the KB rebuild

The data-sourcing ladder (`archive/2026-12-14-idea-inventory.md`) runs top-down
**without per-rung owner asks**:

- Rung 1 (client files / CDN client build dump): pre-approved. This is
  the M2 KB rebuild path; proceed on it now.
- Rung 2 (Battle.net API): pre-approved when rung 1 leaves a gap the
  API can lawfully fill. Credentials: see R5.
- Rung 3 (volunteer opt-in via `addon/`): pre-approved once the addon
  ships; the addon itself is governed by R6.
- Rung 4 (Wowhead): **forever citation-only** — the data-policy gate's
  bright lines are permanent; no escalation to crawling exists in any
  future.

Rebuilt data enters the read model with its own provenance (source and
age); the client build used is recorded as the source of client-file
data.

## R2 — CAPABILITIES flips

A capability row may be flipped from `not-yet` by an agent when its
enforcing gate proves visitor-reachability on the real corpus at a real
URL (e.g. the page gate green against pages built from real read-model
data and served). The owner's own visit is welcome evidence but is not
a precondition. The flip PR cites the gate output.

## R3 — Merge authority

The merge gate is: the discovery seat's verified verdict (or equivalent independent
verification named in the PR), checks green on the exact head, evidence
in the PR body, squash merge. When those hold, **merge without waiting
for the owner**. This codifies existing practice so no future seat
asks.

## R4 — Serving infrastructure

- `site/serve` as a systemd **user** unit (survives reboot, no root) is
  pre-approved; the current bare `python3` on :8765 should be replaced
  by it.
- No reverse proxy ever; the owner's NPM fronts :8765. LAN-only stands.

## R5 — Battle.net API credentials

When R1's rung 2 is needed, the owner stages the API key through the
agent's vault (`browser_vault`), never chat, never committed files.
Agents request the staging once and proceed; the key's absence never
blocks rung 1 work.

## R6 — Modules and the addon

A new directory at the repository root stays a founding-intent-level
owner decision (the module table is the contract). One exception is
pre-approved: **`addon/` begins when the real-corpus item and spell
pages are live** (CAPABILITIES rows 1–2 flipped under R2) — the ladder's
rung 3 needs the collector. Its provenance and consent rules are
defined then, in a card, not by this ruling.

## What is NOT covered

Spend beyond free tiers, security surfaces, credentials themselves,
retracting this document, and any new recurring owner-decision class
the march discovers — those surface to the owner as before.
