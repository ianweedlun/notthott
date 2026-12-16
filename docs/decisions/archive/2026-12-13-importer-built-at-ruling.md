# Ruling: who owns input-derived stamps under the determinism constitution

Date: 2026-12-13
Status: binding on the data engine. A ruling, not a fix — the fix gets its own
PR with the byte-equality harness re-run.
Card: `t_9fcba5df`. Finding surfaced by `t_f07ea401` (PR #501,
`data/importer-move @ c6b7172`). Governing texts:
`docs/decisions/2026-12-13-reboot-founding-intent.md` §"Determinism everywhere"
("No clock, no random, no set iteration in anything that renders or verifies.
Byte-comparable outputs.") and
`docs/decisions/2026-12-13-read-model-seam-contract.md` §4.1, §5.3, §10.

Line references are against the moved producer at PR #501's head
(`data/importer-move @ c6b7172`, files under `data/importer/scripts/`).

## The question

The moved producers stamp outputs with the wall clock:

- `wow_read_build.py:1490` — `built = time.strftime('%Y-%m-%dT%H:%M:%SZ',
  time.gmtime())`, sampled once per build and written to
  `read_model_meta.built_at` and every restamped row.
- `wow_character_sync.py` — `datetime.now(utc)` for `imported_at`, the
  manifest's `finished`, and the state-report filename stamps.

Two real builds are therefore byte-equal only within a shared clock second —
which is how PR #501's `testing/byte_equality.py` had to prove the move
(concurrent same-second runs). The seam contract documents `built_at` as the
build clock (§4.1: "a build clock, not the age of the fact"), so the producer
conforms to its contract and violates the constitution. That conflict is the
design question this card rules on:

1. should `built_at` be derived from the inputs instead of the clock?
2. or does the future Rust engine own stamping, with Python frozen until
   absorption?
3. and contract §10 open question 1 — a `schema_version` meta key — touches
   the same meta table and is ruled here too.

## Ruling 1 — the producer owns the stamp, and the stamp is input-derived

`built_at` in `wow_read.db` becomes **input-derived**: the max mtime over the
build group's declared inputs, formatted ISO-8601 UTC with a `Z` — the exact
shape the builder already produces elsewhere. This is not a new pattern in
this code; it is the established one being generalized:

- `objectives_checked_at` is already derived from `quests.json`'s mtime
  (`wow_read_build.py:869`).
- `_content_age_iso` (`wow_read_build.py:439`) already computes exactly this
  value — max mtime over a list of paths — for the durability manifest.

The line the constitution is read to draw: **the producer may not sample the
clock; it may inherit the input's own recorded time.** Reading an input's
mtime is reading input data — provenance of the input's state, not a call to
the clock at build time. What was forbidden is `time.gmtime()` at `:1490`:
a sample of the build moment that no input carries.

Why mtime and not a content hash: the stamp must stay a timestamp, because
consumers render an age from it ("every number carries a source and an age",
founding intent) and R15a sends them to the row's own `built_at` for that age.
A hash-derived pseudo-timestamp is a lie in that column. Input identity is
already owned by `source_sha256` / `source_mtime` in `read_model_meta` and by
the freshness gate (sha checks to `:1477`, mtime checks `:1478-1483`, skip
at `:1484-1485`); `built_at` is the age display, and it
inherits the inputs' own clock instead of the build's.

Named caveat, accepted: a content-identical rewrite of an input (an KB
rebuild, a re-checkout) moves the stamp with identical content. That churn
already exists today in strictly worse form — today every build churns the
stamp, inputs or not. The comparison class the golden discipline needs —
two builds over the same unchanged tree — is fully deterministic under this
rule, where under the wall clock it requires clock coordination.

Consequence for consumers: `built_at`'s meaning shifts from "when the
pipeline last wrote this row" to "as of when the input state was last
produced". For an unchanged input set, a forced rebuild now restamps rows
with the value they already carry — the R15a failure shape ("meta moved, data
didn't") collapses to a no-op instead of a fresh-looking lie. That is a
consumer-visible semantic change, and the fix PR must amend the contract's
own words: §4.1 ("a build clock, not the age of the fact") and §5's
`built_at` row change meaning under this ruling, and the traveling contract
is amended in the same PR that changes the code. A contract that documents a
violation is how the archaeology this reboot exists to end gets preserved.

## Ruling 2 — `schema_version` joins the meta table now

Contract §10 open question 1 is answered **yes**, in the same fix PR: the
builder writes `schema_version = "1"` into `read_model_meta`, and bumps it
when a table or the FTS shape changes. §5.4 called the key's absence "the
single biggest gap in the seam"; it is a one-line producer change and it
rides with the only other change to that table. From that build on, the
contract's §5.4 finding is historical and its two weaker probes become the
backup checks, not the only ones.

## Ruling 3 — the character vault keeps its event clocks

`wow_character_sync.py`'s wall clocks stay. `imported_at`, the manifest's
`finished`, and the state-report filename stamps are provenance of an
*event* — "an import happened at this moment" — not a derived value, and they
sit on local-only sample data that the product never renders (seam contract
§7). They are commit-time, not build-time: a record that the event occurred,
the same class of fact as the vault stamp's purpose in §6.3. The founding
intent scopes determinism to "anything that renders or verifies"; the vault
renders nowhere, and a clock-free import ledger would be able to say *when*
nothing happened. Byte equality for the character side remains a
same-inputs-plus-normalization property, which is what the fixture mode of
the harness already asserts.

## Ruling 4 — the fix happens now, in the Python producer, not at absorption

The obvious deferral — "the Rust engine will own stamping; freeze Python" —
is rejected, for two reasons.

1. **The violation propagates.** The Python producer is the working producer
   until the Rust data module exists (the founding intent absorbs the
   importer *early*, and the data module is a Cargo skeleton today). Every
   golden comparison in that window inherits the clock: either every test
   coordinates seconds the way `byte_equality.py` had to, or normalization
   widens from "the three path parameters" to include the stamp — the exact
   weakening a byte-comparison discipline exists to refuse.
2. **Folding it into absorption muddies the move proof.** PR #501's proof
   worked because the move changed the address and nothing else. If the
   stamp semantics change in the same breath as the language, no one can
   again say "byte-identical, therefore moved". The change is small now,
   with a harness purpose-built to prove it; it is unprovable later, buried
   inside a rewrite.

The absorption then moves a producer whose stamps are already
constitution-conformant, and the Rust engine inherits the rule — input
mtimes over group-declared input lists, never a sampled clock — as part of
the move, not as a second redesign.

## What the fix PR must do

One PR, own branch, harness re-run. Checkpoint list, so the ruling is
checkable:

1. `wow_read_build.py`: replace the `time.gmtime()` sample at `:1490` with
   per-group input-derived stamps (max mtime over the group's declared
   inputs; the input lists must be named constants in the builder so the
   harness can audit coverage against the builder's actual reads).
2. `read_model_meta` gains `schema_version = "1"` (Ruling 2).
3. The seam contract's §4.1, §5 (`built_at` semantics) and §5.4 are amended
   in the same PR — the contract travels with the code and must not
   document a rule the code no longer follows.
4. `testing/byte_equality.py` re-run **without** same-second coordination:
   two sequential real builds over an unchanged tree must be byte-identical
   beyond the three path parameters. The proof class is the point: the
   harness's clock choreography is what this ruling retires. Fixture mode
   23-file identity must also still hold.
5. `testing/importer_suite.py` (8 cases) green; character-vault behaviour
   untouched (Ruling 3) — `import_stress.py` and the vault-stamp verify
   flow must pass unchanged.

Non-goals, unchanged by this ruling: `hotfix_stale`,
`objectives_checked_at` and `built_at` remain the three keys a content pin
drops (`docs/data-contract.md`); the freshness gate's sha+mtime logic is not
touched; cross-host byte equality is still not a claim — `source_db` in meta
remains a host-local fingerprint of the write (§0), and this ruling does not
change that.
