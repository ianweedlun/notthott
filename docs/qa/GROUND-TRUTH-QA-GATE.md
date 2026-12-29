# Ground-truth QA accuracy gate

Owner ruling (2026-12-29): **"We need way better QA, this stuff can be easily proven wrong."**
Earlier gates tested consistency and caveat text, so a 2-Horde-trainer answer plus a
source-less Tome headline passed repeatedly. This gate makes player-facing facts
*falsifiable*: wrong trainer membership, wrong counts, or a claimed learn source that the
external record does not support FAILS the gate even when provenance labels and disclaimers
look clean.

## What ships

| Path | Purpose |
| --- | --- |
| `toolkit/validation/qa-ground-truth-v1.json` | Versioned fact pack (`version: 1`, `build: 1.60.1.71619`, `checks[]`; 9 checks). Every fact carries `source_url` (Wowhead Forever where applicable) and `retrieved_at`. |
| `toolkit/scripts/qa_truth_probe.py` | Deterministic live/preview HTTP probe reading that JSON. Stdlib only (`urllib.request`); no browser, no LLM, no DB access. |
| `toolkit/tests/test_qa_truth_probe.py` | Offline hermetic unit tests: local HTTP handler serves correct vs production-style bad payloads and proves exit 0 on good / exit 1 on bad. |
| `docs/qa/GROUND-TRUTH-QA-GATE.md` | This procedure (dwight QA rounds, binding amy verifies, orchestrator). |

## Run it

```bash
# 1) existing deploy-SHA gate FIRST (never skip; see notthott QA conventions)
/home/ian/notthott-serve/check-sha.sh <target-sha>

# 2) accuracy gate against the deployed site
python3 toolkit/scripts/qa_truth_probe.py --base https://notthott.bot --expect-sha <deployed-sha>
# optional: --json-out <path> --fixture <path> --timeout 15 --spacing 0.5 --max-requests 25
```

Output contract:

- one line per check: `PASS <id>` or `FAIL <id>: <measured vs expected>`
- final line: `truth_gate total=N passed=X failed=Y`
- exit `0` only when `failed=0`; exit `1` on any FAIL; exit `2` on fixture/usage error.
- per-request timeout ≤ 15 s, one retry on network / 5xx / 429, `0.5 s` spacing between
  distinct requests, ≤ 25 HTTP requests per run (responses cached per URL within a run).

## Disclaimers never pass

A response that says **"not a complete list"**, "partial crowd-sourced slice",
"annotation, not a client-verified complete census", or carries any provenance caveat is
evaluated exactly as served: every expected NPC ID, minimum trainer count, cross-surface
count and forbidden-substring check still runs. The probe strips nothing, skips no check,
and grants no exemption because the body hedges. A 2-trainer Frostbolt answer with an
honest disclaimer is a **FAIL**, not a caveated pass.

The same rule binds human QA: a disclaimer, a provenance label, or a previously-signed
`FEATURES.md` row is never a downgrade path for a factually wrong answer.

## Procedure — every QA round and every binding amy verify of trainer / learning / source changes

### 1. Deploy-SHA gate, then truth probe — any FAIL is GAP-RED

1. Run `/home/ian/notthott-serve/check-sha.sh <target-sha>` and quote its header block in the
   QA report. `MISMATCH` / `UNKNOWN` → stop, comment both SHAs on the card and
   `kanban_block(kind='needs_input')`: `DEPLOY DRIFT — live <have> ≠ target <want>`. Never
   file accuracy defects or sign a round against stale code.
2. Run `python3 toolkit/scripts/qa_truth_probe.py --base https://notthott.bot --expect-sha <deployed-sha>`
   and paste the verbatim `PASS`/`FAIL` lines and the final `truth_gate …` summary into the
   QA report.
3. **Any `FAIL` is a GAP-RED QA failure.** It cannot be downgraded to YELLOW because of
   disclaimers, honest labels/provenance text, or a previously-signed `FEATURES.md` row.
   It blocks the round/sign-off and is routed as a fix card (or an ops/data fix card when
   the cause is a stale pinned layer / release id).

### 2. ≥ 3 fresh external cross-checks per QA round

Each QA round adds at least **three** fresh targeted external cross-checks on a domain not
already covered by v1, on a rotating sample:

- NPC loot / drop tables
- item vendor source
- quest giver
- spell rank / cost

Rules:

- Record the source URL and retrieval date for each fact.
- Preferred tool: Wowhead Forever via Firecrawl, reusing the pattern in
  `/home/ian/.hermes/profiles/orchestrator/scripts/wowhead_lookup.py`. The OAuth token lives
  in `/home/ian/.hermes/mcp-tokens/firecrawl.json` — read-only; **never print the token**.
- ≤ 5 external URLs per QA round.
- Cache raw markdown **outside git** under `/home/ian/notthott-data/qa-truth-cache/`.
- Client-side alternative: a client DB2 cross-recount, naming build pin, query and counts.
- Land findings as **appended** checks (small additive updates to the fixture's `checks[]`).
  Existing rows are immutable. A correction to an existing row requires cited evidence and a
  new dated note in this file; bump the fixture `version` only on a breaking schema change.
  Never delete or relax a failing check to make the gate green.

### 3. Cross-surface consistency law

For the same spell, a fact served on `/trainers`, `/api/v1/trainers`, `/spells/{id}`,
`/api/v1/spells/{id}`, and `/ask` must not silently disagree in trainer membership or
count. Any disagreement without an explicit reason visible on the page is RED.

The probe currently enforces:

- Ask trainer count == `/api/v1/spells/{id}` `fields.taught_by_total` (fallback: locate the
  renamed count / `taught_by` list field and record its resolved name in results);
- `/spells/116` trainer table row count == `/api/v1/spells/116` trainer count.

QA rounds spot-check the remaining surfaces (`/trainers`, `/api/v1/trainers`) for the same
spell.

## Fixture schema (v1)

Top level: `version` (`1`), `created_at`, `product`, `build`, `description`, `checks[]`,
plus default field-name candidates (`trainer_count_field_candidates`,
`trainer_list_field_candidates`).

Each check: `id`, `kind`, `query` or `path`, optional `spell_id` / `spell_name` / `rank`,
`source_url` (Wowhead Forever URL where applicable), `retrieved_at` (`YYYY-MM-DD`),
`expect`, optional `cross_surface`.

| Kind | Surface | Expectation keys |
| --- | --- | --- |
| `ask_trainers` | `GET /api/v1/ask?q=…` | `expected_status`, `expected_spell_id` (trace `spell · <id>`), `must_include_npc_ids`, `min_trainer_count`, optional `forbid_npc_ids`, `forbid_main_or_body_substrings`, `forbid_source_substrings` (scans source/layer/provenance/attribution strings); optional `cross_surface` (API count parity). |
| `page_or_api` | record page / API | JSON: `json_field_equals`, `json_forbid_item_id`, `json_regex_absent`. HTML: `html_forbidden_substrings`, `html_trainer_row_count_equals_api`. |
| `ask_fact` | `GET /api/v1/ask?q=…` (non-trainer) | `expected_status`, `expected_spell_id`, `must_contain_substrings`, optional `expected_intent`. |
| `ask_no_trainers` | innate/start-only honesty | `expected_spell_id`, `max_trainer_count` (0), `forbid_main_or_body_regex` (rejects positive trainer-claim phrasing). |
| `manifest` | `GET /api/v1/manifest` | `code_sha_nonempty` (`code.sha`), `build_version`; `--expect-sha` asserts exact (or prefix) match. |

### Adding a check

1. Fetch the external source (Wowhead Forever or client recount); save raw cache under
   `/home/ian/notthott-data/qa-truth-cache/`; record URL + retrieval date.
2. Append a new check object to `checks[]` in `toolkit/validation/qa-ground-truth-v1.json`
   (do not edit existing rows in place).
3. Run `python3 -m unittest toolkit/tests/test_qa_truth_probe.py` (extend the synthetic site
   builder when a new surface is added) and confirm the new check passes on a known-good
   preview if one exists; on prod confirm any FAIL is a real factual mismatch, not a
   selector/parse artifact.
4. Extend `toolkit/tests/test_qa_truth_probe.py` if the new check introduces a new path or
   expectation key, then land via PR.

## Negative control (recorded 2026-12-29)

Against current prod (`https://notthott.bot`, deployed `990188d…`, build `1.60.1.71619`,
`check-sha.sh` → MATCH) the v1 gate **must fail**: the live Frostbolt answer is the
2-trainer / Tome-headline answer and both `/api/v1/spells/116` and `/spells/116` present
item `3090` as a learn source. Measured on 2026-12-29:

```
truth_gate total=9 passed=3 failed=6
exit 1
```

The only passes are the two non-trainer sanity checks (`ask-fact-frostbolt-rank-1-mana-cost`,
`ask-innate-attack-6603-no-trainers`) and the manifest code-SHA/build check. When the
trainer / item-learn-source fix lands and deploys, the probe's 9 checks must all pass for
this gate to go green; a fixture correction or new check is a dated additive change, never
a silent edit.


## v1.6.1 truth-expectation amendment (2026-12-29)

ORACLE v1.6.1 retired `reference:wowhead-forever` from serving after owner review of the live
`/ask?q=who teaches Frostbolt rank 1?` answer. The 4 trainer `ask_trainers` checks now assert
the independent per-NPC exact sets from the pinned snapshot `foreverfraddons/forever-db`
commit `4d1999f` (`tspell.learn`, sqlite sha256 pinned in ORACLE.md, `slice_build=2026-12-29`,
`target_client_build=1.60.1.71542`): 116 = 26, 205 = 22, 5143 = 22, 591 = 31. Each check
carries a `reference` field naming that snapshot and a `qa_context` string for the external
cross-check count (QA context only — never asserted as an ID set). Same 9 check IDs remain so
dashboards stay comparable.

**Regression rule:** a Wowhead string (`wowhead`, `reference:wowhead`, etc.) must never
appear in served provenance, layer labels, source attribution, page HTML, or Ask prose/body.
The fixture enforces this with `forbid_main_or_body_substrings: ["wowhead"]`,
`forbid_source_substrings: ["wowhead"]` (source/layer/provenance/attribution values), and the
HTML check's `html_forbidden_substrings` now includes `reference:wowhead`. Any FAIL on these
is a provenance-red, not a disclaimer question.
