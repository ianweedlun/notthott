# Owner directives of 2026-12-14 (late): client oracle, citations, addon purpose

**Date:** 2026-12-14
**Ruling by:** the owner, in chat
**Recorded under:** the strategy-queue standing rule (same date)

Four directives given in chat on the evening of 2026-12-14, recorded
here so every seat and session holds them without a human relaying.

## 1. The client data is the oracle

The wow-client data is the **highest source of truth** — a client tier
sits above kb and server in the precedence ladder. The deleted
wow-client folder and export pipeline are to be re-established; the
wago.tools pinned cache (build 1.60.1.71346) is already client data and
counts as oracle-grade for the tables it serves. Tracked as the client
oracle lane on the board.

## 2. No Wowhead citations

Item pages do not render citations to wowhead.com. The owner's words:
"If we're using Wowhead citations, then we're not producing our own
work." Provenance stamps (source, sha, licence, upstream, age, tier)
carry the site's legitimacy alone. The citation-liveness work on the
F1 branch is superseded by full removal.

## 3. The addon's purpose is character state, not telemetry

The addon module (empty on purpose) is a **character-state export**:
a user exports their character from in-game and asks the site for
help. The exported state lives client-side (browser cookies where
feasible, localStorage as the realistic store) — **no user data is
kept server-side**. Drop-rate telemetry via a volunteer client is low
priority: a small install base yields statistically meaningless rates,
and shipping them without visible denominators is the dishonesty this
site exists to beat.

## 4. The board runs unattended

Repeatedly given, now recorded: the project proceeds without owner
input. Never ask whether to keep the board running; only spend,
security, and credentials decisions reach the owner.
