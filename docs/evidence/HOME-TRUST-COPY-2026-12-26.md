# Homepage verified trust promise line — 2026-12-26

Scope: home surface only (`head/internal/surfaces/home/home.templ` + regenerated `home_templ.go`, new `home_trust_test.go`, `scripts/verify_home_trust.sh`, and this record). Base at cut time: `048b42ba91871d0185dfcee544b8408cd0094c6176a44a57ac7a150aebc8c391`. Local commit only; `toolkit/` and `toolkit/density-budget.json` untouched.

## 1. Change and exact copy

Added exactly one `<p>` immediately after `<p class="srchint …">…</p>` and before `<section class="kinds …">` in `home.templ` (zero other `.templ` lines changed):

```html
<p class="home-trust text-center text-xs text-base-content/70 mt-2 max-w-xl mx-auto">
    No ads, no third-party scripts, no trackers, no news feed. Deterministic answers — never written by an AI — with layer and build provenance.
</p>
```

Classes `text-xs`, `text-center`, `text-base-content/70` (`.text-base-content\/70` in compiled `app.css`), `mt-2`, `max-w-xl`, and `mx-auto` are all present in served `/static/app.css`. `p.home-trust` uses `text-xs` (12px computed, never `text-[11px]`).

Regeneration note: `go tool templ generate -path internal/surfaces/home/home.templ` treats `-path` as a directory in templ v0.3.1118 (`failed to stat go.mod … home.templ/go.mod: not a directory`, `updates=0`). Single-file regeneration was run with `go tool templ generate -f internal/surfaces/home/home.templ` from `head/`. Only `home_templ.go` changed among `_templ.go` files, and re-running either command after commit leaves `git status --porcelain` unchanged.

## 2. Community feedback rationale (cited reports)

- **Wowhead leg** — `/home/ian/notthott-artifacts/COMMUNITY-FEEDBACK-WOWHEAD-2026-12-26.md`:
  - C1 (ads/popups/mobile breakage, 11 distinct threads): *"The site has become basically unusable on mobile now. Their pop up ads now just freeze it right up."* — 21 likes, thread `2195404` (`https://us.forums.blizzard.com/en/wow/t/whats-going-on-over-at-wowhead/2195404`).
  - C2 (malicious / adware ads): *"Wowhead has been a virus delivery system masquerading as a website for like 7 years now."* — 33 likes, thread `2195404`; *"WoWHead has been Adware for years now. UBlock blocks 14 addons from rendering immediately on loading the site lol."* — 7 likes, thread `1852040` (`https://us.forums.blizzard.com/en/wow/t/whats-up-with-wowhead-with-so-many-ads-and-popups/1852040`).
  - C3/C4 (clickbait/editorial drift vs reference database): *"Wowhead is a good reference site or database, as long as that's what you use it for."* — 26 likes, Grundle-544752 (`2195404` p2).
- **ForeverDB leg** — `/home/ian/notthott-artifacts/COMMUNITY-FEEDBACK-FOREVERDB-2026-12-26.md` C1–C5: distrust of AI-generated database slop (*"AI database slop … AI-head 2"*, C1), garbage AI parsing (C3), and sim/tier-list output (*"this is what looks like an AI generated Reddit opinion based off an AI generated tier list with incorrect information"*, C5). Notthott's Ask engine is deterministic Go SQL code — `head/internal/askengine/engine.go:45`: `Never guesses, never uses an LLM, and surfaces missing vs empty_text explicitly.`

## 3. Claim-truth verification on preview (`oracle_v2_b1_prod_02a730c3`, read-only)

Measured via `scripts/verify_home_trust.sh` on `127.0.0.1:18413` (`PGOPTIONS='-c default_transaction_read_only=on'`, DSN options read-only). Result: `SUMMARY pass_count=12 fail_count=0`, exit `0`, port `18413` verified free afterwards.

| Route | `<script>` total | `<script src="/…">` first-party loads | First-party inline shell `<script>` blocks | Non-first-party `<script src>` | `http(s)://` or `//` `src=`/`href=` |
| --- | ---: | ---: | ---: | ---: | ---: |
| `/` | 2 | 1 | 1 | 0 | 0 |
| `/items/19019` | 2 | 1 | 1 | 0 | 0 |
| `/spells/116` | 2 | 1 | 1 | 0 | 0 |
| `/ask?q=Frostbolt` | 3 | 2 | 1 | 0 | 0 |

Precision note on script counting: `render.Shell` ships one small first-party inline `<script>` block (omnibar routing helper code written and served by Notthott itself — it makes no third-party network requests). A literal check treating *missing* `src` as third-party would falsely count that first-party inline block as non-first-party (live prod also has 1–2 such inline blocks per page). The probe therefore asserts **0** `<script>` elements with a non-local `src` (`src` present and not starting with `/`) and requires at least one first-party `/…` script load per page, while reporting inline counts transparently above. Every external script load is first-party (`/static/htmx.min.js`, `/embed/tooltips.js`), and external `src`/`href` count is **0** on all 4 routes — so "no third-party scripts", "no ads", and "no trackers" hold. Deterministic answers "never written by an AI" are backed by `askengine/engine.go` (`Never guesses, never uses an LLM`); layer and build provenance are rendered on every page.

Served DB `statements` count verified read-only via `psql` (`SET default_transaction_read_only = on`): **863,001** (unchanged).

## 4. Density (Method M, `toolkit/scripts/density_budget.py`)

- Budget file `toolkit/density-budget.json` unmodified (`0` diff; `/` row `max_reading` = 235, `guard`).
- Official CLI run `--base http://127.0.0.1:18413 --budget /tmp/wt-home-trust-copy/toolkit/density-budget.json --json`: all **13** rows evaluated, `rows=13`, `ok=true`, `breaches=[]`, exit `0`.
- `/` reading words: **199** before (baseline GET on `http://127.0.0.1:8123`) → **223** after (preview `18413`), delta **+24**, within `235` (`<= 235` with 12 words headroom). Also `before=199 after=199` when `EXTERNAL_BASE` ran against live prod (confirming prod lacked the line).
- Mock-fixture unit test `TestHomeSemanticAndDensity` and `TestHomeTrustCopy`: `semtest.CheckBudget(semtest.MeasureHTML(body), 235, 0)` returns `nil` (`Reading: 223, DOM: 235` on mock).

## 5. Build, tests, pre-fix sabotage, and visual gates

- `gofmt -l` clean; `go build ./...` exit `0`; `go vet ./internal/surfaces/home/...` exit `0`.
- `go test -count=1 ./...` exit `0` (all pre-existing tests unmodified and passing, including `TestHomeSemanticAndDensity` and `TestHomeOmnibarBothBars`). New `TestHomeTrustCopy` (`-run 'Trust' -v`) `PASS` (1 test, 1 pass, 0 fail).
- `scripts/verify_home_trust.sh` (mode `100755`): defaults `PORT=18413` and `DSN=dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql`; honors `PORT` override for detached verifier lanes and `EXTERNAL_BASE` read-only GET mode. Trap-kills only its own preview and verifies the port is free; inline Python runs under `PYTHONDONTWRITEBYTECODE=1` (zero `.py` files or `__pycache__` written).
- Pre-fix live check: `PYTHONDONTWRITEBYTECODE=1 EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_home_trust.sh` exited **`1`** with **`fail_count=1`** (`pass_count=11`): `FAIL home_trust_copy status=200 count=0` — bites on pre-change prod.

### Impeccable and mobile layout

`TMPDIR=/tmp/imp-tmp ~/.hermes/skills/creative/impeccable/scripts/impeccable detect <preview>/ --viewport=<WxH> --json` on preview `/` (port `18414`), compared against live prod `/`:

| Viewport | Preview findings | Non-advisory findings from this change | Live prod baseline (`:8123`) comparison |
| --- | --- | ---: | --- |
| 1440×900 | 1 total (`italic-serif-display`, `severity=warning`, selector `h1.hero-h.text-4xl`) | 0 new (`h1.hero-h` untouched) | Identical 1 finding (`rc=2`, `italic-serif-display` on `h1`) |
| 390×844 | 1 total (`straggler`, `severity=advisory`, `advisory=true`, selector `p.disclaimer.leading-relaxed`) | 0 non-advisory | Identical 1 advisory (`rc=0`, same `straggler` footer advisory) |

Triage of the single 1440×900 `italic-serif-display` warning: pre-existing on base and live prod and mandated by the owner-locked design language in `DESIGN.md` (`serif (Georgia) only for the hero headline ("Don't search. *Ask.*" with Ask. in mint italic)`). Out of scope to alter (`h1` and `DESIGN.md` untouched). Our added `p.home-trust` triggers **zero** impeccable findings.

Chromium CDP check (`/home/ian/.hermes/tools/chromium-1254/chrome-linux64/chrome`, headless `--no-sandbox`, fresh `--user-data-dir` removed after run):

- 390×844: `scrollWidth=390 <= innerWidth=390`, `p.home-trust` computed `fontSize = 12px`.
- 1440×900: `scrollWidth=1425 <= innerWidth=1440` (scrollbar allowance), `fontSize = 12px`.

## 6. Deploy / base drift note (no prod mutation by this card)

Base `048b42ba91871d0185dfcee544b8408cd0094c6176a44a57ac7a150aebc8c391` was verified equal to `origin/main` at cut time. During the session `origin/main` and live prod advanced to `f68cd3f689298f358dcd4d91435b72c62ba4c8f459253bd27e5595014191186f` (PR #331, quest maps — zero file overlap with this card's 5 paths). `check-sha.sh 048b42ba…` therefore reports `verdict MISMATCH` (deployed `f68cd3f…` is newer than cut base), while `check-sha.sh "$(cat /home/ian/notthott-serve/deploy.commit)"` reports `verdict MATCH`. Prod was never restarted, written, or deployed by this card; `:8123` received HTTP GETs only.
