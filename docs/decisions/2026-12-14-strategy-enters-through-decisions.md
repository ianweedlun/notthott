# Strategy enters through this directory — the standing rule

**Date:** 2026-12-14
**Ruling by:** the owner, in chat
**Status:** standing rule, effective immediately

## The gap this closes

The pipeline's machinery (cron tender, dispatcher, verify seats) runs
unattended and correctly executes whatever its manual says. But the manual
was updated by a human-adjacent session noticing a strategy change in chat
— the client-oracle pivot of 2026-12-14 reached the tender only because
a live session happened to be listening. Chat is ephemeral; a tender
manual on one machine is invisible to every other seat; neither is the
contract layer.

## The rule

1. **`docs/decisions/` is the strategy queue.** Any owner directive that
   changes what the project should build, prioritize, or refuse — heard
   in chat, Telegram, or a card comment — is committed as a decision doc
   in this directory the same day it is given, even as a one-paragraph
   stub. A stub with the verbatim directive and its date beats a
   polished doc a week later.

2. **The tender folds new rulings each run.** The pipeline tender's
   manual instructs it to list this directory for docs newer than the
   manual's own last-update marker and to route them (card the work,
   update its manual, or both) before acting on anything else. Strategy
   changes thus propagate from repo → tender → board with no human
   session in the loop.

3. **The dry-board escalation.** When the board is empty AND no
   unrouted decision docs remain, the tender does not improvise: it
   sends the owner one short message — "board dry, rulings exhausted,
   here is what I would card next and why" — and waits. The owner's
   one-sentence answer becomes a decision doc (rule 1), and the machine
   runs on it. The tender never originates strategy; it routes it.

## Why this and not a smarter tender

A board that invents its own goals drifts into impressive irrelevance.
The owner's strategic call costs one sentence once; this rule makes
that sentence durable, inspectable in git, and visible to every seat
and session that follows.
