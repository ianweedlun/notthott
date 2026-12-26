# OG-META-TAGS-2026-12-26 — OpenGraph and description meta tags via PageMeta

Status: local candidate verification record (kanban task `t_56b7d768`, branch `feat/og-page-meta`).

Base: `364f9e0aaf3fa39099720db29e674ff5d538d660df443866ea5fa4e9281b0000` (verified `origin/main` at start). Local commit only; no push, PR, merge, deploy, or service restart. Preview probes used loopback port `18395` against `oracle_v2_b1_prod_02a730c3` with `PGOPTIONS='-c default_transaction_read_only=on'` (served `statements` count verified unchanged at `863001` after previews).

## What changed

- `head/internal/render/render.go`: additive `Description string` field on `PageMeta`, `DefaultMetaDescription` constant (`Provenance-first WoW: Forever reference — values shown with build, locale and source, or reported as missing.`), and `MetaDescription()` returning trimmed `Description` or the default when blank.
- `head/internal/render/shell.templ` (and regenerated `shell_templ.go`, the only `_templ.go` file in the diff): immediately after `<title>` renders `meta name="description"`, `og:title` (`DocumentTitle()`), `og:description`, `og:type` (`website`), and `og:site_name` (`Notthott`) using templ auto-escaped `content={ ... }` interpolation. No `og:image`, no canonical host URL, no `@templ.Raw`.
- `head/internal/surfaces/records/records.go`: single additive `Description: recordMetaDescription(vm)` on the detail-page `render.PageMeta{...}` literal (browse/not-found and other surfaces use `DefaultMetaDescription`).
- NEW `head/internal/surfaces/records/page_description.go`: pure `recordMetaDescription(vm DetailViewModel) string` picking up to 4 clean formatted values by kind priority (item: item level, quality, slot, required level; spell: power cost, subtext, cast/cooldown/duration; quest: level, min level, side, zone; npc: level, subname, plain zone link name). Skips `description`/`aura_description`/`objective_text`/`bonuses`/`members`/`icon_id` and any value containing `$`, `{`, `}`, HTML angle brackets, or leading `[`/`{"`, caps length at `<= 240` runes on a word boundary, and returns `""` when no clean values exist so the shell default applies.
- NEW tests `head/internal/render/og_meta_test.go` and `head/internal/surfaces/records/page_description_test.go` (zero pre-existing test edits), NEW executable `scripts/verify_og_meta.sh` (mode `100755`).

## Measured gates

- `gofmt -l` on all changed `.go` files: empty (clean). Pre-existing unrelated files elsewhere in `head/` untouched.
- `cd head && go build ./... && go vet ./internal/render/... ./internal/surfaces/records/...`: exit 0.
- `cd head && go test -count=1 ./...`: exit 0 (`go_test_exit=0`).
- Targeted `-v` runs: `TestOGMetaTagsDefaultAndCustom` (2 subtests), `TestOGMetaTagsEscaping`, `TestMetaDescriptionTrimAndFallback`, `TestPageDescriptionKinds` (4 subtests), `TestPageDescriptionEmptyAndExcluded`, `TestPageDescriptionRuneTruncation` — all PASS.
- Template reproducibility: `go tool templ generate` from `head/` (reverting pre-existing `ask_templ.go` drift) left `shell_templ.go` byte-identical (sha256 `877d693a086c1cc4db689b20231efe399d3bff3125fecacfbaaec7753b54266f` before and after); `go tool templ generate -path internal/render/shell.templ` performed `updates=0` with clean git status.
- `bash scripts/verify_og_meta.sh` on port `18395` -> exit 0, `SUMMARY pass_count=30 fail_count=0`; port `18395` released afterwards; `18395`–`18397` confirmed free after all probes.

## Sample record descriptions (live preview `og:description`)

- `/items/19019`: `Item level 80 · Legendary (5) · One-Hand (13) · Required level 60 · Build 1.60.1.71619 · Notthott WoW: Forever` (cross-checked against SQL `item_level=80` and `/api/v1/items/19019` `fields.item_level=80`).
- `/spells/116`: `25 Mana · Rank 1 · Cast time: 1.5 sec (1500 ms) · Cooldown: No cooldown · Build 1.60.1.71619 · Notthott WoW: Forever` (matches `/api/v1/spells/116` `power_cost="25 Mana"`, distinct from item description).
- `/quests/5`: `Level 20 · Minimum level 17 · Alliance · Duskwood · Build 1.60.1.71346 · Notthott WoW: Forever`
- `/npcs/288`: `Level 25 · Duskwood · Build 1.60.1.69893 · Notthott WoW: Forever`
- `/item-sets/1577`: `Provenance-first WoW: Forever reference — values shown with build, locale and source, or reported as missing.` (`itemsets` package outside scope uses clean default).

All 8 probed pages (`/items/19019`, `/spells/116`, `/quests/5`, `/npcs/288`, `/item-sets/1577`, `/`, `/zones/40`, `/ask`) had exactly one of each required tag, `og:type` `website`, zero `og:image`, and `og:title` equal to `<title>`. Special-character round-trip verified with Python `html.parser` on `/items/13324` (`Red & Blue Mechanostrider — Notthott`, `&amp;` in raw attribute) and `/items/100` (`Deprecated Dwarven Squire's Pants — Notthott`). Negative IDs `/items/99999999` and `/zones/99999999` both returned HTTP 404 (matching production `:8123` behavior) with valid meta tags and no 500/panic.

## Density and Impeccable

- Official density check: `density_budget.py --base http://127.0.0.1:18395 --budget toolkit/density-budget.json --json` -> exit 0, `ok=True`, `breaches: []`, all 13 rows `status='ok'` (`/items/19019` reading 213/440, `/quests/5` 348/487, `/` 199/235). `<meta>` tags added 0 reading words.
- Impeccable `detect` on `/items/19019` at `1440x900` and `390x844`: exit 0 at both, 0 non-advisory findings. Advisory-only pre-existing findings: `unbalanced-heading` on `h1` at both viewports and `straggler` on footer disclaimer `p.disclaimer` at `390x844`.
- Toolkit doc lint: `python3 -m unittest discover -s tests -p 'test_doc_lint.py' -v` -> Ran 9 tests, OK (exit 0); `references/doc-lint-manifest.json` 0 diff.
