# Notthott — Phase 4 vertical-slice spec

**Status:** drafted 2026-12-21; private/local build only. No public deployment in this phase.
**Build:** `wowf` `1.60.1.71542`, `enUS`, DBCache hotfix applied.
**Launch wedge:** item/spell search + detail. No guides, comments, NPC/quest content, bulk data, or asset packs.

## 1. Scope

**In scope**

- Single-record item/spell read model, reused from `toolkit/`.
- Search by name/ID with a hard result limit; detail pages for items and spells.
- Build/locale/hotfix banner and field-level provenance on every record.
- Explicit availability: `available`, `partial`, `not_available`, `stale`, `conflicting`.
- Structured correction intake with an immutable audit log; corrections never override oracles.
- CLI, OpenAPI stub, tests, and self-host docs.

**Out of scope**

- Guides, comments, forums, user-generated content beyond corrections.
- NPC/quest reference (QuestV2 is an ID/flags stub; use a labeled world layer later).
- Bulk export, data dumps, asset packs; client art optional display-only under owner risk acceptance, outside repo/build/source.
- Private-server functionality, modded clients, or anything that changes the game.
- Public deployment. A public launch needs a separate explicit owner go-ahead.

## 2. Data reuse and the empty-vs-NULL fix

Reuse `toolkit/schema.py`, `data/gaps.json`, `manifest.py`, `cli.py`, and the OpenAPI stub. Read the SQLite export read-only; every lookup is single-record; there is deliberately no bulk/export command.

**Rule:** `NULL` means missing data. An empty string `""` is an explicit no-text value, not a gap. This fixes item 25: its `Description_lang` is `""`, so the item must be `available`, with `description: ""`, `missing: []`, and `gaps: []`. The previous `_clean` collapsed `""` to `None`, making a valid empty description look like missing data.

**Core vs optional fields**

| Entity | Core fields | Optional fields | Missing-data behavior |
|---|---|---|---|
| Item | `class_id`, `subclass_id`, `name`, `item_level`, `required_level`, `quality_id` | `material`, `icon_id`, `inventory_type`, `description` | NULL/None is missing; `""` is a valid empty value. Any core missing → `partial`; optional NULL → `partial` with the field in `missing`. |
| Spell | `name` | `subtext`, `description`, `aura_description` | NULL/None is missing; `""` is valid empty text. Missing name → `not_available`; missing text → `partial` with `spell_text_missing`. |

Implementation already updated: `_clean` preserves `""`, and item `missing` now includes `class_id`/`subclass_id` as core fields while `description` is optional. The fixture now covers item 25 with an empty description, item 18 with a non-empty description, spell 1 with empty text, and spell 3 with NULL text.

## 3. Availability and provenance

**States**

- `available`: all core fields present; optional fields may be empty.
- `partial`: a core field is missing, or an optional field is NULL (not empty). `missing` names the fields; `gaps` carries the registry ID.
- `not_available`: no record, or no usable name. Exit code 3 from the CLI; HTTP 404 with an explicit JSON body.
- `stale`: the build/locale/hotfix snapshot is older than the current reference snapshot; show the build banner and do not present the data as current.
- `conflicting`: two sources disagree (e.g., client DB2 vs official API). Show both values and sources; do not silently pick one.

**Provenance:** every field carries layer, source (`client:ItemSparse.Description_lang`), build, locale, tool, exported_at, and status. Missing fields show their source with `status: not_available`; never invent a value. The build/locale/hotfix banner reads `_meta`: build version/key, locale, DBCache status/SHA-256, exported_at, tool version. A stale/conflicting banner is part of the page, not a footer afterthought.

## 4. API/CLI surface

**CLI (read-only, single record)**

```sh
notthott item --db export.sqlite 25
notthott spell --db export.sqlite 1
notthott gaps [--status open]
notthott manifest --db export.sqlite [--summary summary.json]
```

No `export`, `bulk`, `dump`, or asset-pack subcommand. Exit codes: 0 success, 2 usage/DB error, 3 `not_available`.

**HTTP read API (single-record reads only)**

- `GET /v1/items/{id}` → item object.
- `GET /v1/spells/{id}` → spell object.
- `GET /v1/search?q=...&limit=20` → at most 20 results, with a `limit` error above the cap.
- `GET /v1/manifest` → build/locale/hotfix/tool counters.
- No bulk/export/download paths. Search is a capped query, not a dataset endpoint.
- Errors: 404 `not_available` with explicit JSON; 429 rate limit; 503 unavailable.

**If using the official API:** a registered, compliant Application only. The 2019-10-01 ToU allows 36,000 calls/hour, a 30-day maximum TTL, dynamically available data, and no premium/charges/monetization, selling/licensing, physical-product integration, or data mining. It requires a privacy policy, 24-hour breach notice, attribution, no Blizzard trademark in the title/URL, and deletion of all copies on termination. The client DB2 spike is a separate source; do not mix API data and client data silently or present one as the other.

**OpenAPI:** update the stub to match the read-only paths and error contracts; keep it free of bulk paths.

## 5. Correction flow and audit log

- Intake: record ID, kind, field, current value, proposed value, evidence URL/quote, notes, and an optional contact/token. Validate that the ID/field exists and the proposed value is not an oracle override.
- Status: `open`, `in_review`, `approved`, `rejected`, `duplicate`. Approved changes become a patch/queue entry with provenance; they do not silently overwrite the oracle or the audit trail.
- Audit log: immutable entries with ID, timestamp, submitter/role, record/field, old/new values, evidence, status, reviewer, and source/hash. Original values remain visible.
- Corrections are reviewed; community annotations never override oracles. Rate-limit and spam-control intake; no public comment thread.
- If the API is public, corrections use a separate authenticated write path; the read API stays read-only. For the private build, CLI/admin intake is sufficient.

## 6. Self-host docs

- Requirements: Python 3.10+, standard library only for the toolkit; a local SQLite export with `_meta`, `Item`/`ItemSparse`, `Spell`/`SpellName`, and `_hotfixes`.
- Commands: `item`, `spell`, `gaps`, `manifest`; show the exact exit codes and JSON fields.
- Data boundary: the self-hoster needs their own licensed/permissioned data. Do not distribute the DB/export or a bulk dump. Code/schema can be self-hosted; data is separate.
- Rebuild/upgrade: pin build/locale/hotfix/DBCache hash, regenerate the export, run `manifest`, and compare the new manifest with the previous one. Report changed counts and gaps explicitly.
- Packaging/serve stack: choose a minimal read-only server in implementation; document how to point it at the export and how to stop/rotate it. Do not ship a bulk endpoint.

## 7. Acceptance criteria

1. `notthott item 25` on the hotfix DB returns `availability: available`, `description: ""`, `missing: []`, `gaps: []`, and `provenance.description.status: available`.
2. Item 18 with a non-empty description is available; item 17 without an `ItemSparse` row is `partial` with `item_sparse_missing` and explicit missing fields.
3. Spell 1 with empty text is `available`; spell 3 with NULL text is `partial` with `spell_text_missing`; a missing ID is `not_available` and exits 3.
4. Every returned field has provenance; missing fields are explicit; no fabricated/null-as-empty substitutions.
5. The build/locale/hotfix banner is populated from `_meta`; the manifest matches the export summary counters; the gap registry still contains all 13 IDs.
6. The CLI has no export/bulk subcommand; the OpenAPI stub has no bulk/download path; search caps at 20 results.
7. Correction intake validates record/field, writes an audit entry, and supports `approved`/`rejected`/`duplicate` without altering the oracle silently.
8. A new operator can run `manifest` and the read paths against their own export using the self-host docs, without the spike DB.
9. All tests pass, including the new empty-vs-NULL, class/subclass core, item 25, spell 1/3, and no-bulk tests.
10. No public deployment in this phase; any public launch requires a separate explicit owner go-ahead.

## 8. Implementation backlog

**P0**

1. Empty-vs-NULL semantics and core-field checks — done in this spike; keep tests.
2. Capped search (name/ID, max 20) with explicit no-results behavior.
3. Read API + OpenAPI update; error contracts for 404/429/503.
4. Server-rendered detail pages with build/locale/hotfix banner, provenance, gaps, and availability states.
5. Correction intake schema, validation, audit log, and admin review queue.
6. CLI polish: exit codes, `--status` gap filters, manifest summary handling.

**P1**

7. Self-host docs, packaging, and a minimal read-only server; stop/rotate instructions.
8. `stale`/`conflicting` logic: build/locale comparison; thin API adapter if/when used.
9. Error handling and observability: structured logs, rate limits, no data dumps in logs.
10. Data-boundary checks: no bulk/export paths, no asset endpoints, client art outside repo/build/source; no downloads/asset packs.

**P2**

11. Validation harness for 50–100 known entities against official sources (phase 5).
12. Performance/indexing for capped search; load test without bulk behavior.

## 9. Open decisions

- Code license: repo is AGPL-3.0; MIT/Apache-2.0 is proposed. Decide before shipping.
- Annotation license: CC BY 4.0 proposed; contributor agreement required.
- Public API: registered app vs internal-only; client data vs official API vs original data.
- Correction auth: anonymous token vs account; spam/rate policy.
- Self-host data boundary: what an operator may run with their own export.

## 10. First implementation slice (2026-12-21)

Built:

- `toolkit/notthott/server.py` and `notthott serve`: local read-only slice on 127.0.0.1 by default.
- Capped search (≤20) across items/spells, detail pages with build/locale/hotfix banner,
  field provenance, missing/gaps, and availability badges; JSON API with 404/400 contracts.
- Correction intake with validation (kind/ID/field/current/evidence), append-only JSONL
  audit log, and an admin review queue that appends approved/rejected entries without
  modifying originals.
- 20 tests pass, including item 25 with an empty description, spell empty-vs-NULL states,
  search cap, correction validation, audit, and review. Smoke-tested against the real
  hotfix export: item 25 available, search capped, detail page served.

Remaining from the backlog: P1 self-host packaging/docs cleanup, `stale`/`conflicting`
logic, observability/data-boundary checks; P2 validation harness (phase 5).

## 11. Definition of done for phase 4

- This spec, acceptance criteria, and backlog are committed.
- `PLAN.md` updated with phase 4 status and the item 25 fix.
- 20/20 toolkit tests pass; item 25 returns `available` on the real hotfix export; the
  first local slice runs with `notthott serve`.
- Implementation backlog is explicit; no public deployment.