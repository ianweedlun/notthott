# Constitution

One page. The need-to-knows. **This file is the sole home of current law.**
Git history is the archive of decisions; no decisions directory is kept in
the tree. When an old document and this file disagree, this file wins — a
decision document beats nothing.

## The receipts contract (what we promise a visitor)

1. **Every number carries its source and its age.** A value that cannot name
   where it came from and when does not render. Provenance is a type in
   `data/`, not a comment.
2. **Every page can be recomputed by anyone.** A rendered corpus is a pure
   function of two inputs — the data and the design version. Same inputs,
   same bytes. Run the render twice and `cmp`: any diff is a bug, not a
   flake. This is what makes our receipts worth something: they are
   verifiable independent of the agent's say-so.
3. **When we don't know, the page says so — by name, with the reason.**
   Named refusals, never guesses. A missing value renders as a named
   absence, never a blank dressed up as an answer.
4. **No model in the loop.** Nothing between a source and a rendered answer
   may be an LLM's judgment. Models may draft prose that is committed and
   reviewed like any other source; they never fill a data gap.
5. **Attribution is a deliverable.** Every third-party artefact is credited
   before it lands (`vendor/MANIFEST.json` + NOTICE discipline). Every upstream
   tool a cookbook runs is credited in that cookbook.

This is the moat: Wowhead can copy features overnight; it cannot cheaply
copy reproducible, first-party-sourced, community-verifiable answers.

## Terminology (owner ruling 2026-12-15)

The word "determinism" retires from crew vocabulary — it lost its meaning
through misuse (see law 5). The contract above is **the receipts contract**.
Old term → new term:

| retired | current |
|---|---|
| the determinism contract | the receipts contract |
| determinism check (render twice, cmp) | reproducibility check |
| deterministic 404 | receipted 404 |
| deterministic build/output | reproducible build/output |

The tests did not change — only the name. "Provenance," "receipts," and
"reproducible" are the working words.

## Current law, in order

Each law states its own rule; the `Source:` line is the authority, never the
framing. Rationale and measurements live in git history, not in side
documents.

1. **Reboot founding intent — contracts, not code (owner decision, 2026-12-13).**
   The proof of concept is terminal; its constraints (stdlib-only Python,
   `http.server`, the nine-module agent-boundary tree, the inherited gate
   suite, the server-rendered view layer) die with the retired harness. What
   survives: the receipts contract above; `CAPABILITIES.md` as the row-level
   capability truth (every row answers a class of visitor questions,
   `not-yet` rows carry card ids, nothing chat-only); the data layer's
   provenance rules and the addon; the honesty gates as a principle (law 18);
   and the 2006 visual identity, rebuilt not ported. There is **one repo**,
   ianweedlun/notthott; the predecessor's history is preserved under the
   archive/poc-mirror and archive/poc-final tags, and its tree is archive,
   not a standing twin. **Never import code, databases, gate scripts or
   fixtures from the predecessor tree except by explicit owner decision**;
   re-implementing a procedure read there in this tree's own modules is the
   expected pattern. The product is a static-generated site over 2–3 modules
   (`site/`, `data/`, `addon/` — the module table in `AGENTS.md` is the
   contract), with search via a client-side index and a 1.0 feature spine of
   item database, quest database and leveling guides. A new root module is a
   founding-intent-level owner decision.
   `Source: recorded owner decision, 2026-12-13.`

2. **The read-model seam contract (owner decision, 2026-12-13).** Any consumer
   of the databases reads the contract, not a re-derived guess. It is
   language-neutral and path-free; `docs/data-precedence.md` owns which tier
   owns which field. A conforming consumer:
   (a) opens the read model read-only, by a path resolved from configuration,
   never a literal, and never writes it (R1);
   (b) reads `read_model_meta.built_at` for the build age, never the file's
   mtime, and identifies the file by content (R2);
   (c) assumes no WAL and no half model — the builder writes a temp file and
   renames it atomically, so a reader holds the whole old or whole new model
   (R3);
   (d) never reads FTS5's own storage (`*_fts_config`, `*_fts_data`,
   `*_fts_docsize`, `*_fts_idx`) (R4);
   (e) joins every FTS hit to its `r_*` table on `rowid` and never shows a
   bare FTS row — the indexes are contentless, so a column selected from one is
   `NULL` (R5, R6);
   (f) proves FTS5 is enabled once at start-up
   (`SELECT sqlite_compileoption_used('ENABLE_FTS5')` is `1`) and fails loudly
   if not (R7);
   (g) refuses search terms shorter than 3 characters (trigram floor) rather
   than answering "nothing found" (R8);
   (h) wraps a user term in a quoted phrase with doubled embedded quotes and
   survives a parse error as an empty result, never a 500 (R9);
   (i) attributes each `r_items`/`r_quests`/`r_npcs` number to its row's
   `source_db`/`source_table`/`source_id`/`built_at`, and each `built_at`-only
   table's number to `read_model_meta.build`, never inventing a per-row source
   (R10);
   (j) maps `item_source_overlay.source_kind` to a page route, never the
   reverse, and renders an unrecognised `source_kind` as an absence with a
   name (R11);
   (k) never renders an empty `r_quest_detail.client_build` as a build claim
   (R12);
   (l) treats a NULL value as an absence to name, never as `0`;
   (m) refuses to render when `built_at` is missing or empty and names the
   file it opened; renders an implausible stamp verbatim and names the
   mismatch rather than substituting a known-good value; treats a file whose
   row stamp columns are empty where (i) says they are populated as untrusted
   as a whole (R13);
   (n) treats `counts` as a build-time summary, not a census — count the
   tables it needs (R14);
   (o) renders a row's age from that row's own `built_at`, never from
   `read_model_meta.built_at`, and reads `rebuilt_tables` before trusting
   `counts`; an empty overlay is the named absence, never zero sources
   (R15a–c);
   (p) probes `sqlite_master` for the tables, columns and contentless-FTS
   shape it needs, and reads `schema_version` before using them;
   (q) parses importer stdout as JSON and only stdout, treats non-JSON `0` as
   unchanged, `1` as per-character (`characters[].mode`/`error`, never delete
   a folder on `ok: false`) and `2` as a named refusal on stderr (R16, R17);
   (r) reads wow-character/STATE-CONTRACT.md before asserting what a folder
   file means (R18);
   (s) verifies the vault ledger before treating a capture as evidence, and
   names a half-run when a stale ledger sits beside a newer `built_at` (R19,
   R20);
   (t) claims none of the things the seam does not own: per-character numbers
   as product facts, auction-house freshness, which tier owns a field, page
   shape, rendering, goldens, search ranking, or the retired harness-era
   gates.
   `Source: recorded owner decision, 2026-12-13.`

3. **Standing owner pre-approvals (owner decision, 2026-12-14).** Every
   recurring owner-decision point is converted into a standing rule; agents
   act on it without a per-instance ask. A decision not listed here remains
   the owner's; the owner may retract any ruling in one sentence, and this
   file is then amended by PR.
   - **R1 — Data sourcing and the KB rebuild:** the sourcing ladder runs
     top-down without per-rung owner asks. Rung 1 (client files / CDN client
     build dump) pre-approved; rung 2 (Battle.net API) pre-approved when rung
     1 leaves a gap the API can lawfully fill; rung 3 (volunteer opt-in via
     `addon/`) pre-approved once the addon ships; rung 4 (Wowhead)
     **forever citation-only** — the data-policy gate's bright lines are
     permanent, no escalation to crawling exists in any future. Rebuilt data
     enters the read model with its own provenance (source and age); the
     client build used is recorded as the source of client-file data.
   - **R2 — CAPABILITIES flips:** a row may be flipped from `not-yet` by an
     agent when its enforcing gate proves visitor-reachability on the real
     corpus at a real URL; the owner's own visit is welcome evidence but not
     a precondition. The flip PR cites the gate output.
   - **R3 — Merge authority:** the discovery seat's verified verdict (or
     equivalent independent verification named in the PR), checks green on
     the exact head, evidence in the PR body, squash merge — when those hold,
     merge without waiting for the owner.
   - **R4 — Serving infrastructure:** `site/serve` as a systemd **user** unit
     (survives reboot, no root) is pre-approved; no reverse proxy ever, the
     owner's NPM fronts :8765, LAN-only stands.
   - **R5 — Battle.net API credentials:** when R1 rung 2 is needed the owner
     stages the API key through the agent's vault, never chat, never a
     committed file; agents request staging once and proceed, and the key's
     absence never blocks rung 1 work.
   - **R6 — Modules and the addon:** a new directory at the repository root
     stays a founding-intent-level owner decision (the module table is the
     contract). One exception is pre-approved: `addon/` begins when the
     real-corpus item and spell pages are live (CAPABILITIES rows 1–2 flipped
     under R2); its provenance and consent rules are defined then, in a card.
   - **Not covered:** spend beyond free tiers, security surfaces, credentials
     themselves, retracting these rulings, and any new recurring owner-decision
     class the march discovers — those surface to the owner as before.
   `Source: recorded owner decision, 2026-12-14.`

4. **Strategy enters through this file (owner order, 2026-12-19; supersedes
   the 2026-12-14 strategy-queue rule).** Chat is ephemeral and a tender
   manual on one machine is invisible to every other seat; neither is the
   contract layer. Any owner directive that changes what the project should
   build, prioritize or refuse — heard in chat, Telegram, or a card comment —
   is edited into this file as a numbered law with a one-line `Source:`
   receipt the same day it is given; no new decision document is written.
   The board and the tender read this file, not a directory of stubs; the
   pipeline's manual routes new laws (card the work, update the manual, or
   both) before acting on anything else. When the board is empty and no
   unrouted ruling remains, the tender does not improvise: it sends the owner
   one short message — "board dry, rulings exhausted, here is what I would
   card next and why" — and waits; the owner's one-sentence answer becomes a
   law here. The tender never originates strategy; it routes it.
   `Source: recorded owner decision, 2026-12-14; amended by owner order, 2026-12-19.`

5. **The artifact boundary (owner ruling, 2026-12-15).** The receipts contract
   binds outputs, not implementation styles. A rendered corpus is a pure
   function of two inputs — the data (read model) and the design version;
   same inputs, same bytes. Within that boundary the data layer and the design
   layer iterate independently: a design change is a change to the
   design-version input, a data change to the data input, neither requires the
   other to move. Externalized, content-hashed design assets may be swapped
   without re-rendering a single HTML byte. "Deterministic" was conflated with
   "self-contained": byte-comparable outputs never required monolithic pages.
   Never invoke the receipts contract to argue against a framework, a
   template engine, or a design asset — argue those on size, fit and build-step
   cost. Design iteration happens on the fixture and on asset swaps, not on
   corpus re-renders. Unchanged: no clock, no random, no set iteration in
   anything that renders or verifies; no model in the loop; every number
   carries a source and an age; the double render → diff → gate → swap deploy
   recipe.
   `Source: recorded owner decision, 2026-12-15.`

6. **Source laws (owner decisions, 2026-12-14/15).** The source-tier rulings,
   with their operative content:
   (a) **The client oracle is our own extraction.** The ultimate oracle is the
       game data itself; our own forge extraction from Blizzard's CDN
       (`us.cdn.blizzard.com/tpr/wow/...`, discovered via the `wowf` versions
       endpoint) is **tier 1**, and wago demotes to a pinned, hash-verified
       cross-check (`cross_check.wago`). Pins and hashes are how a source
       becomes oracle-grade: the census-pin gate proves the committed census
       agrees with the pin, so a build bump is red in CI the same day; a newer
       live build is a re-pin decision. In-build corrections ride the CDN
       patch channel; the per-row hotfix stream is absent (tier 2's
       authority). Encrypted sections are skipped with a named note, never
       guessed; exports are pure functions of the forge output (no clock,
       sorted, keyed). Attribution: forge-gamedata is GPLv3 (AGPLv3
       compatible), WoWDBDefs definitions are CC BY-SA 4.0, DB2 data ©
       Blizzard Entertainment; the repo commits pins and records, never game
       bytes.
       `Source: recorded owner decision, 2026-12-14.`
   (b) **The tier that owns a field is the oracle.** For max durability that
       is tier 2 (server), owned by the CMaNGOS classic-db
       `item_template.MaxDurability` extract; the client build cannot return
       the authoritative stored value (it can derive a base for
       formula-following items), so the receipt names the current tier-2
       extract's build/sha, not the client build. A live-server attestation is
       the exception, not the default. B15's invariant is "nothing that
       reaches off-page for rendering": non-network `data:` URIs are inline
       self-contained bytes and must not be refused. Every derived
       formula/field must have all four or it does not ship: provenance (a
       documented source, its domain and its exceptions), derivation from
       client data, independent validation against wago.tools' CSV export for
       the same build (agreement rate + every disagreement enumerated and
       classified), and an automated gate + hand-checked fixtures enforced in
       CI. **Reproducible work is law:** tooling (scripts, harness, gates,
       helpers) committed to the repo; data local but PINNED (census/manifest
       sha256 + build key), not in git; procedure documented so anyone can
       re-run from repo tooling + local pinned data.
       `Source: recorded owner decision, 2026-12-15.`
   (c) **Client data is Blizzard source only.** Both the unauthenticated CDN
       assembly and the Battle.net installer (including the owner's installed
       client) qualify; the mechanism is chosen by least resistance, not
       doctrine. Provenance is mechanism-independent: pin the build config,
       hash-verify extracted content against the content keys we hold. No
       brute force against Blizzard — an owner-directed install through the
       official launcher is normal player traffic, but agent-driven retry
       loops, install-flag probes and auth-flow automation remain banned.
       The "331 GB client data" figure is struck as made-up: the measured
       number is 99 GB (owner's installed client, 2026-12-15); measure before
       claiming size. `client_build_watch.py` and the census pin apply
       whichever source feeds the oracle.
       `Source: recorded owner decision, 2026-12-15.`
   (d) **Lab-only REA; published work is reproducible.** Reverse-engineering
       work (dynamic unpack, any future REA on Wow.exe) runs in the lab only
       on the host-local Wine/lab store — never the owner's installed client;
       the owner's machine is not an instrument of the pipeline. A published
       artifact may depend only on sources anyone can obtain and verify the
       same way — the pinned CDN oracle and documented client-file extracts.
       The client's runtime Cache/WDB captures are **not a publishable
       source**: they are a private validation tier that checks oracle-derived
       data against live server answers, and they feed nothing to the public
       site unless independently re-derivable. In-game exports inherit the
       same constraint.
       `Source: recorded owner decision, 2026-12-15.`
   (e) **Market data answers from the Battle.net API.** The disenchant EV
       calculator and market pages are not blocked on a missing source: the
       Battle.net Game Data API is the ruled source for auction/market data
       (standing authority R1 rung 2). The discovery card answers whether the
       API exposes a WoW: Forever namespace before any schema assumption.
       Credentials follow R5. Every market number carries source and age —
       API as source, fetch timestamp as age, on the same provenance stamps.
       `Source: recorded owner decision, 2026-12-14.`
   (f) **Ask engine and the vendoring doctrine.** `/ask` and `/chat` are
       deterministic surfaces: no model anywhere in the path. The engine is
       **hassil** (OHF-Voice/pipline, Apache-2.0), a template-sentence
       intent matcher: free text → `(intent, slots)`, pure Python, zero
       inference; the 63-probe question corpus is the acceptance bar.
       "Attribution is a deliverable" implies the vendor discipline:
       `vendor/` + `vendor/MANIFEST.json` pin every third-party file the
       project ships with version, licence, upstream and sha256 per file
       (a `python_module` allowance makes a package importable); a vendor
       gate in CI fails a missing file, a bad hash, an unversioned entry or a
       licence the AGPL tree cannot carry; nothing is installed, so a clone
       runs with no package manager, no lockfile, no network. A new vendoring
       opportunity follows the inventory: one PR that adds the pinned copy,
       the manifest entry and the gate coverage at once. Vendored copies are
       re-fetched from upstream and pinned here, never imported from the
       predecessor snapshot.
       `Source: recorded owner decision, 2026-12-14.`
   (g) **B15 is "no external resources", not "no styling".** The invariant is
       that a page is self-contained bytes: no `<link>`, no `<script src>`,
       no `<img src>`, no `<iframe>` — nothing that reaches off-page for
       rendering — over item pages **and** the landing. An inline `<style>`
       block in a single page is not an SSG choice and stays; styling is
       wanted, external fetches are not. Non-network `data:` URIs are allowed
       (law 6b). The gate, not the prose, is the enforced form; it plants an
       off-page `<script src>` on an item page and on the landing and both
       must die by name.
       `Source: recorded owner decision, 2026-12-14.`
   (h) **The predecessor snapshot is a consult-only reference.** The
       predecessor public snapshot (host-local git backup, single commit
       `612ed6d`) may be read freely by agents, crew seats and cron tender,
       and **must be consulted before any `needs_input` block citing missing
       knowledge**; a block the snapshot answers is a bug in the block. The
       import ban stands (law 1). Before any owner ask citing missing
       knowledge, consult the reference first; block only on decisions that
       are genuinely the owner's (which data source to sanction, which ladder
       rung, spend, security). Provenance is unaffected: data rebuilt from
       client files via the snapshot's procedures enters the read model with
       its own source and age.
       `Source: recorded owner decision, 2026-12-14.`
   (i) **Owner directives of 2026-12-14 (late).** The wow-client data is the
       **highest source of truth** — a client tier sits above kb and server in
       the precedence ladder. **No Wowhead citations**: item pages do not
       render citations to wowhead.com; provenance stamps (source, sha,
       licence, upstream, age, tier) carry the site's legitimacy alone. The
       addon is a **character-state export**: a user exports their character
       from in-game and asks the site for help; the exported state lives
       client-side (cookies where feasible, localStorage as the realistic
       store), **no user data is kept server-side**; drop-rate telemetry via a
       volunteer client is low priority (small install base yields
       statistically meaningless rates). **The board runs unattended**: never
       ask whether to keep it running; only spend, security and credentials
       decisions reach the owner.
       `Source: recorded owner decision, 2026-12-14.`
   (j) **Forever parity URLs are always under /forever/.** Every Wowhead
       page used as Forever parity — for a QA comparison, a coverage sweep, a
       probe or a citation — must be under
       `https://www.wowhead.com/forever/...`; a bare
       `https://www.wowhead.com/items`, /item=NNN or any other path outside
       /forever/ is **retail data** and must never be cited, screenshotted
       or compared as Forever parity. A retail comparison produces a wrong
       answer that looks like a measured one; if the Forever counterpart is
       unreachable, report the absence, do not substitute the retail page.
       Wowhead remains citation-only, no crawler ever; a parity check is a QA
       input, not a published citation. Evidence routes (~/bin/parity-shot,
       the desktop preview pane) are crew mechanics, not law.
       `Source: recorded owner decision, 2026-12-15.`

7. **Cookbooks over vendoring — upstream tools are cloned and driven (owner
   decision, 2026-12-16).**
   - **R1 — The oracle is built by cookbooks.** One cookbook per data step
     (a table, a file family, an icon batch), each driving a pre-existing
     upstream tool. The project owns the recipe, the pins, the expected receipt
     and the gate, not a reimplementation of the tool's work. A cookbook names
     the upstream project, its licence and a credit line; the pinned commit and
     the sha256 of a source tarball archived at that commit (a pin alone is not
     enough); the patch series and each patch's sha256; the runtime it needs
     and whether it is optional; the exact command and its inputs; the receipt
     it must produce and the gate that checks it.
   - **R2 — Two lanes: link or run.** **Link:** a library compiled into our
     own code (e.g. the warcraft-rs `wow-blp` crate linked into
     `data/blp-decode`) is vendored under `vendor/` with a MANIFEST entry and
     NOTICE, governed by the ask-engine vendor gate. **Run:** a tool executed
     as a separate program (e.g. a DB2 extractor, a .NET reader) is cloned at
     a pinned commit on the host and driven by a cookbook; its code never
     lands in this tree, so it needs no MANIFEST entry, but its licence gets a
     credit line in the cookbook. The lane is decided by what the code does,
     not by how much of it we use. The run lane is the default for a tool that
     is not a library, such as a program run as a subprocess.
   - **R3 — Patches are a series, never an edit in place.** A fix is a patch
     file in the repo applied to the pinned commit at fetch time; the fix goes
     upstream as a PR first and the local patch is removed once the upstream
     release contains it; a receipt built from a patched tool names the pin and
     every patch hash and must not say "upstream" alone; licence follows the
     code (a patch to an MIT or Apache tool stays MIT or Apache with
     attribution, a patch to a GPL tool stays GPL; copyleft code lands only in
     a crate declaring AGPL-3.0, see law 9).
   - **R4 — Receipts record what happened.** A cookbook's output carries the
     tool, pin, patch hashes and output hashes; gates verify the receipt
     against the pins. The project never claims a receipt the tool did not
     produce. Format: [`docs/cookbooks/`](docs/cookbooks/). Worked boundary:
     the DB2 (WDC5) step can name wowdev/DBCD (MIT, C#) as the reader — run
     lane, needs .NET, optional; the cookbook records whichever reader
     produced the receipt, nothing is vendored, and no runtime is required of
     a contributor who does not run that step.
   `Source: recorded owner decision, 2026-12-16.`

8. **Prior art screen (owner decision, 2026-12-18; supersedes the 2026-12-16
   five-rule screen).**
   - **R1 — Search before build.** Before writing new code, look for existing
     art; name what was found (or "none found") in the PR body, one line.
     Vendoring, forking and pinning an upstream crate are the preferred
     outcomes, not the exception. Everything else from the 2026-12-16 screen
     (mandatory candidate tables for every build, register rows for ordinary
     Cargo dependencies, the clean-room prose) is retired — ceremony that
     taxed the thing it was meant to encourage.
   - **R2 — Licence check for third-party artefacts that land in the tree.**
     When a new file lands under `vendor/`, or third-party data is ingested,
     read the upstream `LICENSE` (not the README) and record one row in the
     candidate register below, in the same PR. Permissive (MIT, BSD, ISC,
     Apache-2.0) and GPL-family carry in the AGPL tree; CC BY is data-only,
     with attribution; **CC BY-SA is blocked** (law 17 decides the WoWDBDefs
     question: no in-tree copy, cookbook lane only). Upstream tools we run
     stay in the cookbook lane (law 7). A new Cargo dependency is **not** a
     gate event: adding `serde` does not require a row, adding
     `vendor/hassil` does. `testing/premise_check.py` enforces exactly this
     split, self-tested, planting both directions.

   Candidate register (consulted; new rows only for `vendor/` additions and
   third-party data ingestion):

   | candidate | licence | verdict |
   |---|---|---|
   | warcraft-rs `wow-m2` (crate 0.7.0, commit `8b73333`) | MIT OR Apache-2.0 | adopt, MD20 path — the MD21 chunk parser is an upstream stub; `data/m2-geometry` reads the raw 16-byte texture record and scans TXID instead; the crate does no render batch/shader selection, which stays a port |
   | `rayon` 1.12.0 (transitives `rayon-core`, `crossbeam-deque`, `crossbeam-epoch`, `crossbeam-utils`, `either`) | MIT OR Apache-2.0 | adopt — `par_iter().map_init()` for the item/spell/quest render loops, one ReadModel connection per worker |
   | wowdev/DBCD (C#, WDC5 reader) | MIT | prior art for the DB2 reader — reference |
   | forge-gamedata | GPL-3.0-or-later | linkable in the AGPL tree; its licence exceptions (guide packs, skin addons) do not cover its own code |

   `Source: recorded owner decision, 2026-12-18.`

9. **Licence declarations (owner choice, 2026-12-16).** `notthott-data`
   (`data/`) and `notthott-site` (`site/render/`) declare
   `AGPL-3.0-or-later`, matching the repository `LICENSE` (AGPL-3.0).
   Consequence: GPL-3.0 and GPL-3.0-or-later code may be linked into these
   crates (forge-gamedata is the first candidate), and the vendor gate's
   `ALLOWED_LICENCES` admits `GPL-3.0-or-later` and `AGPL-3.0-or-later`.
   `Cargo.lock` is unchanged; both crates pass `cargo metadata --locked`.
   `Source: recorded owner decision, 2026-12-16.`

10. **PR labelling policy (owner decision, 2026-12-16).** The labels carry the
    merge decision, not the PR title; a label is a state, and the state gates
    the merge.
    - **R1 — Wave labels set merge order.** wave/A through wave/D order
      the merge so each wave lands on a head the next wave depends on, never
      the reverse. A later wave merged before its dependency is a stale-head
      defect.
    - **R2 — Verify labels carry the cold-verify result per head.**
      verify/pending is the default on any new head and blocks auto-merge;
      verify/pass is set only by a cold verify PASS at the exact head and is
      the only verify state that may proceed; verify/fail blocks. A push
      resets verify/pass to verify/pending. Verify evidence is pinned to a
      head SHA, never a PR number; two verifies of the same head, or a verify
      that survives a push, are defects.
    - **R3 — Only a verified head may arm auto-merge.** A PR arms auto-merge
      only with verify/pass **and** green required checks (`contract`,
      `importer`); the two move together or the merge does not move.
    - **R4 — Scope labels decide the docs gate.** scope/docs touches docs,
      the constitution, AGENTS or the capabilities manifest and the docs gate
      applies; scope/code is code only and the docs gate does not apply. A
      PR that changes both carries scope/docs and passes the docs gate.
    - **R5 — hold/owner-decision freezes a PR**: nobody merges or verifies
      it until the owner clears the label; a hold outranks every other label.
    - **R6 — cull/superseded closes, never merges**: close it with a
      pointer to the replacement; leaving it open is a defect.
    - **R7 — Every crew PR is labelled before it leaves draft**: a wave
      label, a scope label and a verify label; a PR that reaches review
      without all three has not finished being opened.
    - **R8 — The workflow is the only arming path.** Auto-merge is armed by
      the workflow, never by hand: a crew seat sets verify/pass at a
      cold-verified head and stops; the label change triggers
      `.github/workflows/auto-merge-trigger.yml` (read-only, PR merge commit),
      which hands off to `.github/workflows/auto-merge-arm.yml` — a
      `workflow_run` job running default-branch code with a write token that
      refuses to arm unless verify/pass is on the current head (no push
      between verify and arm) and a `wave/*` label is present, then arms
      squash auto-merge pinned to that head SHA. The arm job never checks out
      or executes PR code. `disarm-on-push` and `carry-forward-on-main` remain
      in `.github/workflows/auto-merge.yml`; a held or superseded PR is never
      armed. A real push resets verify/pass and disarms; the workflow's own
      `update-branch` merge is the one exception that carries verify/pass
      forward (marked carry/forward) only where every file the PR owns is
      unchanged at the new head. `gh pr merge --auto` directly is an arming
      defect, not an agent action.
    - **R9 — Premises are named and re-checked by machine.** A PR that relies
      on current law names it in a `## Premises` block in its body, one
      premise per line, as `CONSTITUTION.md@<blob sha at the time the PR was
      cut>` (`.github/PULL_REQUEST_TEMPLATE.md` carries the block; get the sha
      with `git rev-parse main:CONSTITUTION.md`). The `premise-check` workflow
      runs on every pull_request and every push to main: a premise is
      **stale** when the constitution's blob no longer matches the recorded
      sha — stale sets premise/stale and removes the auto-merge arm. A PR
      that adds a file under `vendor/` must record its prior-art row in the
      same PR (law 8 R2); a missing row sets premise/review. A new Cargo
      dependency is not a gate event. A PR with no `## Premises` block is
      **ok**: the block is required when premises exist; the prior-art screen
      applies regardless (owner amendment 2026-12-17). premise/review
      means the owner (or a proxy) judges whether the PR still fits the
      project; premise/stale means it cites something that moved out from
      under it; both block auto-merge.
    - **R10 — A reset PR is healed back into the lane, not stranded.** On
      every push to main, after the carry pass, `carry-forward-on-main` sweeps
      open PRs with no verify/pass and runs `update-branch` on them
      (`testing/auto_merge.py heal-behind`). Its only operation is the
      update-branch REST call: no arming, no labels, no PR code checked out
      or executed; the merge still waits for a cold verify at the new head. It
      skips a head younger than the 45-minute settle window, never touches a
      PR carrying verify/pass, a fork, a draft, a held or superseded PR, or
      a `release/*` branch; a conflict is logged and left for a person.
    `Source: recorded owner decision, 2026-12-16; amended 2026-12-17, 2026-12-18 and 2026-12-19.`

11. **Release stage names (owner decision, 2026-12-17).** **Alpha** means
    features are still unfinished (missing in-scope capabilities are expected;
    the test goal is discovering what is missing). **Beta** means feature
    complete and still discovering bugs; "polished" is part of the bar.
    Nothing is presented to the owner labelled beta unless (1) the beta's
    in-scope feature set is complete — each item shipped or explicitly
    accepted out of scope in the release card's scope section; the owner named
    the ask feature (/ask/, `/chat`, the hassil engine) in-scope for the
    beta; (2) a QA coverage sweep has passed at the exact candidate head
    (like-for-like comparison against the reference site for every in-scope
    entity type, ranked gaps, comparative verdicts with side-by-side evidence);
    and (3) the owner's pass/fail test — the ship card cannot complete on
    gates alone. An unfinished build is presented, named and version-labelled
    as an alpha; calling it a beta to sound further along is a contract
    violation. Accepted limitations (data we structurally cannot have) remain
    legitimate beta scope when the release card names them out of scope;
    missing known and buildable features is not an accepted limitation. The
    ship card's control structure (one release card, one release PR, one
    deploy, one human test, no auto-merge) is unchanged.
    `Source: recorded owner decision, 2026-12-17.`

12. **Exact-head CI enforcement (owner order, 2026-12-18).** No PR can be
    called green unless every check-run's `head_sha` equals the PR head: a
    check-run green on a parent sha is evidence for a commit that is no longer
    the head, and a check-run that does not exist at the head is not evidence
    either. This is the receipts contract applied to CI itself. A required CI
    job (`exact-head` in `.github/workflows/ci.yml`, logic
    `testing/exact_head_gate.py`) grades the head on every pull_request and
    push to main: it reads the PR's `headRefOid` and its whole check-run
    rollup through the GitHub API, refuses `stale-head-check` when any
    check-run's `head_sha` differs from the head or `headRefOid` has moved,
    refuses `expected-run-missing` when a check-run the checked-out tree's
    workflows declare for this event does not exist at the head, and refuses
    `check-runs-api-failed` when the API cannot be read (an unreadable API is
    a refusal, never an absent run). The job is head-pinned by construction;
    nothing floats to a branch name or "latest". It grades which head the
    evidence describes and that the evidence exists, never conclusions. The
    expected set is event- and action-aware (workflows not declaring this
    event, `labeled`-only handoffs, and `workflow_run` graders owe no run);
    a triggered workflow owes every one of its jobs, a SKIPPED but completed
    check-run is fine, and extra or in-progress runs at the same sha are
    tolerated. The required scope group (`contract`, `importer`, `exact-head`)
    must remain in the tree-derived expected set or `expected-scope-incomplete`
    is refused. The gate's `--self-test` plants both defect classes and asserts
    each dies by name; the PR body carries the unedited self-test output.
    `Source: recorded owner decision, 2026-12-18.`

13. **Quality tiers are marked by brackets (owner decision, 2026-12-18).** An
    item mention on any page is marked as an item — and its tier signalled —
    primarily by the in-game bracket syntax `[Item Name]`, rendered as a
    `class="item-link"` anchor whose text carries the tier's quality class;
    colour is the secondary signal, not the only one. The "every tier colour
    must hold ≥3:1 separation from the default ink" criterion is **retired**:
    it was written as if colour alone carried the tier signal. The night
    default ink dims from `#e8e8ee` to `#8a8f9e`; the paper shell is
    untouched, and tier hexes stay canonical (the `quality.rs` 8-tier table).
    Retiring a criterion is not deleting the check: `page_gate` / `design_gate`
    assert the bracket-plus-tier-class contract instead, with their plants
    updated to die by name.
    `Source: recorded owner decision, 2026-12-18.`

14. **The Kanban 1.0 contract (owner order, 2026-12-18).** The board drives
    all work; machines enforce the contract; agents are hands.
    - **R1 — Cards drive the work.** All implementation enters through cards;
      a verifier REFUSE becomes exactly one fix card cut from the refusal's
      file:line evidence, never a re-litigated verify. One verify card per open
      PR, cut at the PR's exact head unless a cold bless at that head already
      exists. A verify card is cold, exact-head and verdict-only: real CI on
      that sha, claims re-derived against rendered output, never a merge;
      CI evidence is valid only when check-runs carry the PR head (a rerun or
      heal-dispatch at the exact head qualifies).
    - **R2 — PR completion contracts bind cards to the repo.** Every PR-bound
      card is created with `completion_contract: ianweedlun/notthott` (the
      canonical owner; other spellings are redirects and must not appear
      where anything binds or matches). The kanban kernel gates completion on
      branch-protection rulesets, required contexts and exact-head check-runs,
      refusing missing, pending, failed, stale, skipped or zero-run evidence;
      workers pass `metadata.published_pr` and the first matching URL binds
      permanently. Acceptance reads the assignee agent's own `gh` login from
      its `.env`.
    - **R3 — Merges are label-armed, never manual.** A cold verify PASS arms
      the PR (verify/pass at the current head, or `gh pr merge --auto
      --squash` at the blessed head in a user-initiated turn when the label
      lane is down); workflows arm squash auto-merge pinned to that head,
      disarm on any real push and carry verify/pass forward across a main
      advance. No agent merges directly.
    - **R4 — CI is honest or it is refused.** The exact-head ruleset job
      refuses `stale-head-check` and `expected-run-missing` by name (law 12);
      the premise check re-verifies every cited premise against main (law 10
      R9); the event-heal lane dispatches CI at any same-repo head with zero
      check-runs past the event-delay lag — a bridge for dropped events, never
      a path around them (law 15). The manual fallback (rerun or dispatch at
      the exact head) remains for a host without the timer, never as a
      relaxation of the evidence bar.
    - **R5 — The served tree proves every merge.** A merge is live when the
      deploy stamp (~/.hermes/cache/notthott-deploy/served.json) equals the
      new main head; the deploy lane is deterministic and stamp-gated: it
      renders, gates, then swaps, refuses with a named refusal on any red,
      and never touches the serve unit.
    - **R6 — Determinism of the drivers.** No LLM cron drives the board;
      recurring duties are deterministic scripts on systemd timers
      (`notthott-deploy.timer`, `notthott-ci-heal.timer`); arming and
      card-cutting belong to the orchestrating session in user-initiated
      turns. The shared checkout (~/projects/notthott) belongs to the deploy
      lane: in-session work commits before the next timer tick or lives in a
      worktree, the tree stays clean. Cards never pin `skills` the assignee's
      profile lacks.
    `Source: recorded owner decision, 2026-12-18.`

15. **CI event-heal lane (owner decision, 2026-12-18).** The merge lane
    requires real CI at the PR head (law 12); GitHub's event routing for this
    repo can drop push and pull_request events while run execution stays
    healthy, which strands every open PR. The bridge is mechanical, not
    manual: `.github/workflows/ci.yml` carries a `workflow_dispatch` trigger
    (dispatch creates runs through the API, independent of flapping webhook
    routing); `testing/ci_event_heal.py` (deterministic, no model,
    self-tested) sweeps every open PR head and origin/main once per timer
    tick, and a same-repo head with zero check-runs at its sha whose head
    commit is older than ten minutes gets `gh workflow run ci.yml --ref
    <branch>` — fresh pushes wait out the lag, healthy heads and fork PRs are
    skipped, and a missing dispatch trigger refuses by name
    (`no-dispatch-trigger`); a systemd user timer (10-minute cadence; units
    ship under `testing/systemd/`, install is a host-side step after the PR
    merges) wakes the sweep. Honesty properties: a dispatched run is real CI
    at the exact head (check-runs carry the head sha); the heal never fires
    within the normal event-delay window; `gh run rerun` of an existing run at
    a PR head is the same class of evidence and needs no heal.
    `Source: recorded owner decision, 2026-12-18.`

16. Community tooling doctrine (owner decision, 2026-12-19). Community
    efforts and tooling are the first-choice build input: run, fork, pin,
    patch upstream first — never rebuild what the community maintains in
    the open, and search for existing art at work-scoping time, not just
    code-writing time. The forbidden shortcut is a third-party database
    (Wowhead and peers), never third-party tooling: a card reaching for
    community tooling needs no extra justification; a card reaching for a
    scraped database always does. Verification replaces trust — content
    keys, hashes and census counts check a community artefact's output, so
    borrowing it costs nothing epistemically. The bar is "run it forever":
    pinned commits, patch series, reproducible stores, receipts naming
    every input; a capability hanging off an unpinned community endpoint is
    on borrowed time, not done.

17. WoWDBDefs share-alike (owner decision, 2026-12-19). WoWDBDefs
    (CC BY-SA 4.0) stays out of the tree: cookbook lane only, cloned
    outside the repo at a pinned commit, driving the DB2 path as run-time
    tool input. No copy under `vendor/`, no definition content in exports,
    manifests, or build artefacts — the owner treats share-alike as
    reaching derived data, and this keeps the client oracle and every
    export free of it. An in-tree copy is a new, explicit owner decision
    that accepts share-alike on derived data.

18. **Gates (owner directive, 2026-12-15; founding intent, 2026-12-13).** A
    gate exists where a visitor-facing claim needs enforcing, and only there —
    re-derived from product needs as capabilities ship, never inherited as a
    count promised up front. A gate names its unblock path. Gates catch what
    is measured; a recurring defect class becomes a gate assertion with a
    budget, not vigilance in review. A gate that cannot fail (no planted
    defect with a named refusal) is not a gate.
    `Source: recorded owner decision, 2026-12-15.`

19. **Decisions retired as law (owner order, 2026-12-19).** The constitution
    is the **sole home of current law**: rules are edited here directly with a
    one-line provenance receipt; no new decision documents are written and no
    decisions directory is kept in the tree. Git history is the archive of
    decisions — consulted, never re-litigated — and rationale lives inline in
    the rule and in git history, not in side documents. The docs gate enforces
    the shape: it refuses a decisions directory or a decision-document index,
    and the constitution links no decision document as current law.
    `Source: recorded owner order, 2026-12-19.`

## Amending this file

Owner edits only. A rule change edits this file and nowhere else: the rule
is the body, stated so it stands on its own; the authority is a one-line
provenance receipt (`Source: recorded owner decision, <date>`). The
constitution is the **sole home of current law** — no new decision documents
are written, and nothing in the retired decisions directory is promoted from there; that
directory is retired, git history is the archive (owner order 2026-12-19).
Rationale lives inline in the rule and in git history, not in side documents.
