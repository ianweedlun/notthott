# Forever parity URLs are always under `/forever/`

**Date:** 2026-12-15
**Source:** recorded owner decision, 2026-12-15 — recorded as "STRICT" in
the private crew runbook; no verbatim chat quote survives in the record.
**Recorded under:** the source laws and the receipts contract.
**Status:** current project rule.

## R1 — The URL rule

Every Wowhead page used as **Forever parity** — for a QA comparison, a
coverage sweep, a probe, or a citation — must be under
`https://www.wowhead.com/forever/...` (root `wowhead.com/forever`).

A bare `https://www.wowhead.com/items`, `/item=NNN`, or any other path
outside `/forever/` is **retail data**. It describes a different game. It
must never be cited, screenshotted, or compared as Forever parity.

## R2 — Why this is a rule and not a preference

A retail comparison produces a wrong answer that looks like a measured one:
row counts, drop lists and prices that are correct for retail and false for
Forever. The receipts contract forbids a number without its source, and a
wrong-game source is no source. Name the refusal instead of guessing — if
the Forever counterpart is unreachable, report the absence; do not
substitute the retail page.

## R3 — Evidence route is mechanics, not law

Wowhead CDN-blocks the agent host's datacenter IP. The working routes
(desktop preview pane on the owner's machine; `~/bin/parity-shot`) are crew
mechanics and live in the private crew runbook, with provenance cited as
live-by-owner-relay and the date. This document owns only the URL rule.

## What this does not change

- `docs/data-policy.md` — Wowhead remains citation-only; no crawler, ever.
- The no-Wowhead-citations directive
  (`2026-12-14-owner-directives-late.md`, §2) — item pages do not render
  citations to wowhead.com. A parity check is a QA input, not a published
  citation.
- The pre-ship QA gate and the comparative probe bar — they still require a
  like-for-like comparison against the reference site. R1 names which
  reference is real.
