# HOTFIX-FIRST-PARTY-GAP-2026-12-23

**Ruling: KNOWN-GAP.** First-party (or first-party-equivalent) hotfix DBCache values for
`wowf` without any game login are not available through any channel checked. The gap is
uncloseable by mechanism: the values exist only inside the authenticated realm session that
begins at BnetSRP6v2/BGS login and ends at the world server, and no public, unauthenticated
channel in the five checked carries them. Every public values source that does exist is a
third-party capture of that session traffic (Raidbots) or is derived from such a capture
(wowsims text exports; a self-hosted `hotfixes.db`). None satisfies the first-party
requirement.

**Date:** 2026-12-23 (UTC). **Status:** research only — docs only, no code, no export, no
server change, no account login attempted, no cards created. **Commit:** one new root file,
committed by explicit path; no merge, no push.

**Build under study:** `wowf` `1.60.1.71542`, enUS, interface `16001`, BuildConfig
`8974db196b2e67b4609f41ce1a88f552`, CDNConfig
`923911cd4be5bfb5bda70fb7d1faef6d`. Live build context: `71619` (BuildConfig
`2544a6cb…`, CDNConfig `3a7c581f…`). The API and CDN measurements below are pinned to
`71542` unless stated otherwise.

**Pinned artifacts:**
- client export `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` — `Spell` 33,188 rows,
  `dbcache_status=applied`, `dbcache_sha256 5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf`.
- Raidbots DBCache `71542`: 23,572,638 B, sha256
  `c6a1e743bd7f56c4257090295c48f82225c1dd0262171817f2db9549c7e600a3`, 381,605 entries,
  98,774 distinct record keys, 7,104 pushes, max push 17,069,085.
- local DBCache: 11,194,886 B, sha256 `5408a3ff…`, 172,569 entries, 97,871 keys, 7,080 pushes.

**Legend:** `[V]` = verified/measured this session or cited from a dated repo doc;
`[D]` = quoted from a third-party/community tool doc (documented, not measured here);
`[I]` = inference/implication. Evidence is separated accordingly throughout.

---

## 0. Headline

1. **The official API namespace exists, but it is not a hotfix-values surface.** A live,
   login-free OAuth namespace resolves `static-forever-us` → `static-1.60.1_70399-forever-us`
   (build `1.60.1_70399`), serving first-party static data. The reference has no hotfix,
   DBCache, or DB2-values endpoint; `71542` and `71619` namespaces return 403; the only
   working namespace in the probe is the older `70399`. `[V]`
2. **The CDN/TACT carries base only.** The `71542` CDN `Spell.db2` (FDID 1140089) is a
   `WOWSTATIC_1_60_1_70399`-stamped 1,909,898 B / 32,566-row blob, while the pinned
   `Spell` is 33,188 rows; the DBCache is load-bearing. No hotfix-values payload is
   downloadable. `[V]` (cite `docs/evidence/WOW-DATA-ACQUISITION-SPIKE.md` §2/§3.2 and
   `docs/evidence/BUILD-REPIN-71542-TO-71619.md` §3.2; not re-derived here.)
3. **wago.tools hotfixes are index-only.** The live CSV is 3,311,613 B with header
   `ID,Tablename,Object_ID,Flags,PushID`: 94,580 records, 369 tables, pushes
   112,414–115,155, `SPELL` 2,809 rows. No values. The public API page lists no hotfixes
   endpoint. `[V]`
4. **A third-party values channel exists: Raidbots.** Its `71542` DBCache is a genuine
   enrichment (381,605 entries; 97,710 shared / 1,064 only-there / 161 only-local /
   61 differing payloads / +26 and +2 pushes). For `Spell`: 2,087 → 4,226 entries,
   2,025 → 2,058 winning records, 33 only-there, 0 differing, +7 pushes; replay adds
   8 previously absent spell IDs with 0 value diffs. `[V]` It is third-party provenance,
   not first-party.
5. **Mechanism proof supports the ruling.** Tavern's docs describe the login flow shape
   (BnetSRP6v2/BGS → session key → realm join with `Param_BnetSessionKey` → realm auth
   seeded from that key; the world server is an external integration). Third-party tool docs
   describe `DBCache.bin` as "Blizzard's server-pushed data corrections" that the client
   stores; the repo analysis states hotfixes live in `DBCache.bin`, not CASC. No public
   login-free channel carries the pushed values. `[V]` for the docs, `[I]` for the push
   itself (Tavern stops at the handoff; no live Blizzard capture was made here).
6. **Policy option, not a research finding:** the only first-party route is a live
   authenticated session with a valid `wowf`-entitled account, not necessarily the owner's.
   Whether that is acceptable is an owner policy decision, outside this research.

---

## 1. What was asked; what "closed" means

The owner ask: "either closed or documented as a known gap we cannot close." The question
is not whether *some* hotfix values exist publicly — they do, in Raidbots — but whether
**first-party or first-party-equivalent** values are available **without any game login**.
A third-party capture of the session traffic does not satisfy that requirement, even when it
is richer than the index.

Definitions used here:

- **Hotfix values:** XFTH v9 `DBCache.bin` records — table hash + record ID + data blob +
  push/status. Not the hotfix index (IDs, table names, push IDs).
- **First-party:** Blizzard-owned CDN or official API. **First-party-equivalent:** a live
  official API namespace that serves the data. **Third-party:** a community capture, mirror,
  or derived export.
- **Login-free:** no game account session; client-credentials OAuth for the official API is
  not a game login.
- **Verified vs inferred:** `[V]` is a direct measurement, HTTP result, quoted endpoint list,
  or a dated repo measurement. `[I]` is an inference from those facts. The mechanism push
  itself is not observed live here; it is `[D]` from tool docs plus `[I]` for the gap claim.

---

## 2. Verdict table

| # | Channel | Verdict | What it carries / why |
|---|---|---|---|
| 1 | Official Blizzard Game Data API (`develop.battle.net`) | **NOT-A-VALUES-CHANNEL** for hotfix values; **CLOSED** for first-party base/static data at `70399` only | Live `static-forever-us` → `static-1.60.1_70399-forever-us`; 1,602/1,602 cached 200s; 9 classes; no hotfix/DBCache/DB2-values endpoint in the reference; `71542`/`71619` namespaces 403; base fields only, older build |
| 2 | CDN/TACT | **NOT-A-VALUES-CHANNEL** (base only) | `71542` `Spell.db2` FDID 1140089: 1,909,898 B, sha `c75bb20f…`, 32,566 rows, stamp `WOWSTATIC_1_60_1_70399`; pin 33,188; DBCache load-bearing; no hotfix payload |
| 3 | wago.tools | **NOT-A-VALUES-CHANNEL** | `/db2/hotfixes/csv` index-only: 94,580 records, 369 tables, pushes 112,414–115,155, `SPELL` 2,809; `/apis` lists no hotfixes endpoint; community-tier anyway |
| 4 | Other public captures (Raidbots, wowsims, wow.tools.local, client captures) | **CLOSED** for coverage — **third-party values only**; does not close the first-party gap | Raidbots `71542` DBCache (23,572,638 B, sha `c6a1e743…`, 381,605 entries) is a real values channel; wowsims text exports are derived from it; wow.tools.local needs DBCaches and is not hosted; client captures require a client login |
| 5 | Mechanism proof (not a channel) | **MECHANISM — supports KNOWN-GAP** | Tavern login flow shape + `DBCache.bin` "server-pushed data corrections" + "hotfixes live in DBCache.bin, not CASC"; no public login-free channel |

**Final ruling: KNOWN-GAP.** First-party-without-login hotfix values are uncloseable by
mechanism. The third-party Raidbots channel remains the practical values layer under the
existing diff gate, with third-party provenance stated wherever it is used.

---

## 3. Channel 1 — Official Blizzard Game Data API

### 3.1 What exists

- OAuth `client_credentials` works with no game login: `POST https://oauth.battle.net/token`
  returned HTTP 200, `token_type=bearer`, `expires_in=86399`, no `scope` field. Credentials
  came from the host environment only; no token was printed or committed. `[V]`
- `static-forever-us` resolves to **`static-1.60.1_70399-forever-us`** (build
  `1.60.1_70399`), not to `71542`. Live probe on 2026-12-23:
  `static-1.60.1_71542-forever-us` → HTTP 403, `static-1.60.1_71619-forever-us` → HTTP 403,
  `static-1.60.1_70399-forever-us` → HTTP 200 on `/data/wow/playable-class/index`.
  `[V]`
- Across 1,602 cached 200 responses, every working response carried the `70399` namespace;
  there were 328 distinct `last-modified` values spanning 2026-12-22 15:15:46 → 16:05:42
  GMT, i.e. response-generation time, not a data build date. The API payloads contain no
  `build`/`build_version`/`version`/`patch` field; build is recoverable only from the
  `Battlenet-Namespace` response header and the `?namespace=` link. `[V]`
- Coverage is substantive but partial: `playable-class` 9 classes; `achievement/index` 176
  (retail control 9,195); item sample 224/400 hit; creature 112/190; spell 5/100. These
  are base/static fields at `70399`, not hotfix overlays. `[V]` (from
  `docs/evidence/BLIZZARD-API-COVERAGE.md`; counts only, no world-layer text.)

The namespace itself is **community-reported**, not in Blizzard's public documentation; it
counts only because a live probe confirmed it, per `ORACLE.md` §Principles 1. The data is
first-party; the namespace identity is not documented.

### 3.2 What it does not carry

- The WoW Game Data API reference enumerates the endpoint families (achievement, auction,
  azerite essence, connected realm, covenant, creature, guild crest, heirloom, housing,
  item, item appearance, journal, modified crafting, mount, mythic keystone, neighborhood,
  pet, playable class/race/specialization, power type, profession, PvP season/tier, realm,
  region, reputation, spell, talent, tech talent, title, toy, token). **No hotfix, DBCache,
  or DB2-values endpoint appears.** The rendered reference page contains 0 mentions of
  "hotfix", "DBCache", and "DB2". `[V]`
- Namespaces are per patch/point in time and are build-scoped; the only working Forever
  namespace in the probe is `70399`. A `71542` or `71619` namespace is 403, so even a values
  endpoint would not serve the pin today. `[V]`
- The API is not a hotfix transport: it returns JSON documents for the entities it defines,
  not XFTH `DBCache.bin` records. There is no push, no build-diff payload, and no
  "values for a build" surface beyond the static/dynamic entity endpoints. `[V]`
  `[I]` The mechanism claim follows from the endpoint list plus the namespace/build facts.

**Closure criteria and why they are not met:**

| Closure criterion | Status |
|---|---|
| A first-party endpoint that returns hotfix values for `71542` without login | No such endpoint in the reference |
| Auth that permits the request without a game login | Client-credentials OAuth works — auth is not the blocker; the endpoint surface is |
| Coverage vs the Raidbots replay on 2–3 tables | Cannot be measured: there is no hotfix endpoint to call. The API's base coverage (item 224/400, creature 112/190, spell 5/100) is at `70399` and is not a hotfix overlay |

### 3.3 The 10.0.2 precedent

Blizzard's 10.0.2 patch notes (2022-11-17) say: "These endpoints are currently available
for World of Warcraft; they are not available for Classic versions (WoW Era and Wrath of
the Lich King)." `[V]` The precedent shows the API gates endpoints by product/version and
that a new endpoint is not automatically available to every client line. It does not create
a hotfix surface; the measured wowf namespace is `70399`, below the pin, and the reference
has no hotfix route at all. `[V]` `[I]` The precedent is context, not a finding about
wowf's hotfix access.

### 3.4 Why this does not close the gap

The API could close the gap only if it served hotfix entries for `71542`/`71619`. It serves
static entity JSON at `70399`, with no hotfix overlay and no `71542`/`71619` namespace. A first-party
base-values surface at an older build is useful for the fields it verifiably serves, but it
is not the hotfix DBCache the gap is about. Per `ORACLE.md` §Principles 1, API data at a
different build is flagged and not comparable for contradiction resolution. `[V]` `[I]`

---

## 4. Channel 2 — CDN/TACT

This channel was already measured; per the task it is cited, not re-derived.

- `71542` CDN `Spell.db2` (FDID 1140089, BuildConfig `8974db19…`, CDNConfig
  `923911cd…`): 1,909,898 B, sha256 `c75bb20fb5d065233b428744a34a4ec8bc0a0fa85564e3243679d36a96c8cf5a`,
  32,566 rows, stamp `WOWSTATIC_1_60_1_70399`. `[V]`
- The pinned export's `Spell` is 33,188 rows; its base is a fuller 33,186-row source, the
  base-only export is 32,566 rows, and the DBCache supplies the ~620-row base-source
  difference (net +2 after deletes/reverts). The CDN replay is missing 574 pin IDs; 3
  CSV-only IDs are unrecoverable by either DBCache. The DBCache is load-bearing. `[V]`
  (`docs/evidence/BUILD-REPIN-71542-TO-71619.md` §3.2; `docs/evidence/WOW-DATA-ACQUISITION-SPIKE.md` §3.2–3.3)
- `DBCache.bin` is not in CASC. Hotfixes live in `DBCache.bin`, not in the CDN archive, so
  no CDN-only tool can produce hotfixed values. `[V]`
  (`docs/evidence/RESEARCH-CLIENT-DATA-ACQUISITION.md` §3.5)
- No hotfix-values payload is downloadable from the CDN/TACT surface. The CDN carries the
  base archive; the world server's hotfix push is a separate, authenticated-session
  mechanism. `[V]` `[I]`

---

## 5. Channel 3 — wago.tools

- `/db2/hotfixes/csv?build=1.60.1.71542` returned HTTP 200, 3,311,613 B, sha256
  `d00dca926402a469cb6d96772eeb43dfc2d498cb5fbc7c9ce0676f44feba114d`, header
  `ID,Tablename,Object_ID,Flags,PushID`. Live parse: 94,580 records, 369 distinct tables,
  push min/max 112,414/115,155, `SPELL` 2,809 rows. Values are not included. `[V]`
  (`docs/evidence/WOW-DATA-ACQUISITION-SPIKE.md` §2 item 3; measured again 2026-12-23.)
- `https://wago.tools/apis` lists eight public endpoints: `/api/builds`,
  `/api/builds/latest`, `/api/builds/{product}/latest`, `/api/maps`, `/api/map/{mapID}`,
  `/api/casc/{fdid}`, `/api/info/{fdid}`, `/api/files`. **No hotfixes endpoint.** `[V]`
- The `/db2/hotfixes` page is a JavaScript app; its static shell carries no values payload
  and requires table selection. Even if its UI displayed index rows, the only hotfix payload
  endpoint measured is the index-only CSV. `[V]` `[I]`
- wago.tools is a community service. Even if it exposed a values surface, it would be
  community-tier, not first-party. `[I]`

**Verdict: NOT-A-VALUES-CHANNEL.** The index is useful for predicting which records a diff
will touch; it is not a values channel.

---

## 6. Channel 4 — Other public captures

### 6.1 Raidbots — the values channel that exists

- URL: `https://storage.googleapis.com/raidbots-static/wow/71542/enUS/DBCache.bin`
  (current alias: `/wow/forever/enUS/DBCache.bin`, observed build 71619). HTTP HEAD 200,
  23,572,638 B, `last-modified: Tue, 22 Dec 2026 20:38:49 GMT`, ETag
  `"8b5621e9fd20ab38bad78699e18bcbfb"`. `[V]`
- Header `XFTH`, v9, build `71542`; 381,605 entries; 98,774 distinct record keys; 7,104
  pushes; max push 17,069,085. `[V]` (`docs/evidence/WOW-DATA-ACQUISITION-SPIKE.md` §4.1)
- Cache-level delta vs the local DBCache: 97,710 shared records, 1,064 only-Raidbots,
  161 only-local, 61 differing payloads, +26 pushes only-Raidbots, +2 only-local. The 61
  sit in 10 tables; none in `Spell`. `[V]`
- `Spell`: 2,087 → 4,226 entries; 2,025 → 2,058 winning records; 33 only-there,
  0 differing; +7 pushes. Replay on the same CDN base adds 8 previously absent spell IDs
  with 0 value diffs. `[V]`
- It is a third-party snapshot, not a per-realm client capture; verification status per file
  is unpublished; it "may include pushes newer than the build_id". `[V]` (repo analysis;
  `[I]` for the per-realm implication.)

### 6.2 wowsims/gamedata — derived values, third-party

- A scheduled (every 30 min) export of every class spell, every item, and the other tables
  Forever reads, as text/cards with PRs; each update lists what changed and the source build
  and hotfixes. It uses `wowsims/forever`'s `db2tool` in CDN mode with
  `--carry-hotfixes`, fed by the Raidbots DBCache mirror; records under push 0 or below are
  the client's own lookup cache, not hotfixes, and are left out. `[V]`
- This is a values channel for coverage/cross-checks, but it is derived from Raidbots'
  third-party capture and is not first-party. Data licensing is unclear. `[V]` `[I]`

### 6.3 wow.tools.local — self-hosted, not a public values surface

- `hotfixes.db` is built from DBCache files placed in the install or `caches/`; the latest
  DBCaches can be downloaded from Raidbots through buttons on the hotfixes page. It is not
  hosted by default and requires the caches (and, for the full site, a large local CDN
  copy). `[V]` (`docs/evidence/RESEARCH-CLIENT-DATA-ACQUISITION.md` §3.6; wow.tools.local README)
- It is a community tool that consumes a DBCache; it does not create a login-free values
  channel. `[I]`

### 6.4 Client-capture tools — the only way to get a DBCache is a client

- `wow-casc-dbc` states: "Applying hotfix requires `DBCache.bin` file from the client, and
  it seems the only way to get this is from the client." `[V]` (tool README)
- `wow-scryer` captures the client's hotfix cache into `hotfixes/captures/`; WTL loads every
  `DBCache.bin` under the install plus `caches/*.bin`; a clean exit writes it. `[V]`
  (tool docs; repo analysis)
- These are further evidence that the values are produced by a client session, not served by
  a public endpoint. `[I]`

### 6.5 Coverage comparison (counts only)

| Source | Provenance | What it covers | Hotfix values? | First-party? |
|---|---|---|---|---|
| Raidbots `71542` DBCache | Third-party capture | 381,605 entries / 98,774 keys / 7,104 pushes; `Spell` 4,226 entries | Yes | No |
| wowsims/gamedata text exports | Third-party, derived from Raidbots | Curated spells/items/tables | Yes (via `--carry-hotfixes`) | No |
| wow.tools.local `hotfixes.db` | Self-hosted from DBCaches | Whatever caches are supplied | Yes, if supplied | No |
| Client capture (local) | First-party client, but requires login | The client's own build/hotfix state | Yes | Yes, but not login-free |
| Official API `70399` | First-party, login-free | Static entity fields at `70399` | No (no hotfix overlay; older build) | Yes, but not hotfix values |
| CDN `71542` base | First-party, login-free | Base archive (70399-stamped partial) | No | Yes, but base only |
| wago hotfixes CSV | Community, login-free | Index only | No (index) | No |

**Verdict: CLOSED for coverage (a values channel exists), but third-party only. It does not
close the first-party gap.**

---

## 7. Channel 5 — Mechanism proof and the gap ruling

### 7.1 Login flow shape (Tavern docs)

Tavern is an emulator/reimplementation of the Battle.net account/auth surfaces, not Blizzard's
live server. Its docs describe the flow shape:

- Game client 4.4.x Cata: `HTTP POST /bnetserver/login/` with a `LoginForm` envelope,
  password proof **BnetSRP6v2**. The in-game and browser paths both end in an opaque service
  ticket `ST=<region>-<hex>-<accountId>`, which the OAuth `/authorize` endpoint consumes to
  mint an authorization code. `[D]` (`wowemulation-dev/tavern docs/protocol-overview.md`)
- BGS v1 WSS logins return `session_key`, `sso_secret`, and game-account handles. `[D]`
  (`architecture.md`)
- Realm join: `Command_RealmJoinRequest_v1` is answered with `Param_ServerAddresses`,
  `Param_JoinSecret`, `Param_RealmJoinTicket`, and `Param_BnetSessionKey` (the BGS session
  key); the realm listener address comes from `REALM_ADDRESS`/`REALM_PORT`. `[D]`
  (`architecture.md`)
- Realm auth is uniform: a token+digest handshake (`AUTH_SESSION`/`AUTH_CONTINUED_SESSION`)
  seeded from the bnet login session key; no SRP runs over the realm socket for Classic
  builds, and the legacy 256-bit realm SRP is retail 2.4.3/3.3.5a only. `[D]`
  (`architecture.md`)
- Tavern completes the pre-realm-join handoff and stops there; **the world server is an
  external integration**. `[D]` (`protocol-overview.md` out-of-scope; `architecture.md`)

That is the shape: BnetSRP6v2/BGS → login ticket/session key → realm join with
`Param_BnetSessionKey` → authenticated realm session keyed from the login session key →
world server. `[V]` for the documented shape; `[I]` for the live equivalent.

### 7.2 Where `DBCache.bin` comes from

- `DBCache.bin` is the client's cache of the data rows the server sends as hotfixes.
  `[D]` (`forever-codex.com/sources`: "The cache where a real client stores the data rows
  the server sends as hotfixes (DBCache.bin).")
- `wowsims/forever`'s `db2tool` reads `DBCache.bin` as "Blizzard's server-pushed data
  corrections" and overlays those records onto decoded rows so the output matches the live
  game. `[D]` (`wowsims/forever` tools/db2tool README; pkg.go.dev `wdc` docs)
- The repo analysis states: hotfixes live in `DBCache.bin`, not in CASC, so no CDN-only tool
  can produce hotfixed values. `[V]` (`docs/evidence/RESEARCH-CLIENT-DATA-ACQUISITION.md` §3.5)
- `wow-casc-dbc` states the only way to get a `DBCache.bin` is from the client. `[D]`
- A clean client exit writes `DBCache.bin`; a logout to character select does not. `[V]`
  (`wow-scryer` docs; repo analysis)

### 7.3 The gap, stated precisely

Values are produced by the world server inside the authenticated realm session that begins
at BnetSRP6v2/BGS login and is keyed from the login session key. The client writes them to
`DBCache.bin`. No public, unauthenticated channel in the five checked carries those values:

- The official API serves static entities at `70399`, not hotfix entries, and 403s
  `71542`/`71619`.
- The CDN serves the base archive, which is `70399`-stamped and partial; DBCache is not in
  CASC.
- wago.tools publishes the hotfix index, not the values.
- The hosted values channel is Raidbots, a third-party capture of the session traffic;
  wowsims and wow.tools.local are derived from it; client-capture tools require a client.

Therefore **first-party-without-login is uncloseable by mechanism**. Every public values
source is a third-party capture of that session traffic or is derived from such a capture.
The only first-party route is a live authenticated session with a valid `wowf`-entitled
account. `[V]` for the documents and measurements; `[I]` for the universal negative
("no channel exists") — the negative is scoped to the channels checked here, not a claim
that no future first-party surface could appear.

### 7.4 What would change the ruling

- A first-party endpoint or API namespace that returns XFTH hotfix entries for `71542`/`71619`
  without a game login. (None exists today.)
- A Blizzard-hosted DBCache that is provably a capture of the session and is served
  login-free. (None is documented; Raidbots is third-party.)
- A client that writes `DBCache.bin` without an authenticated realm session. (No such
  mechanism is documented; `DBCache.bin` is client-written from the server push.)
- A change in the realm protocol that exposes hotfix values on a public, unauthenticated
  channel. (Tavern's docs place the world server outside the handoff; no such public channel
  is documented.)

### 7.5 Policy option (not a research finding)

The capture needs a valid account login, not the owner's specifically — any `wowf`-entitled
account works. Whether that is acceptable is an owner policy decision, not a research
finding. This report does not evaluate it, and the removed legal-gate structure is not
re-litigated here.

---

## 8. Provenance labels (wow-dev §3 format)

- `build=1.60.1.71542 locale=enUS layer=base+hotfix source=/home/ian/notthott-data/wowf-1.60.1.71542.sqlite@dbcache_sha256=5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf retrieved=2026-12-22 tool=forever-db export`
- `build=1.60.1.71542 locale=enUS layer=hotfix source=raidbots-static/wow/71542/enUS/DBCache.bin@c6a1e743bd7f56c4257090295c48f82225c1dd0262171817f2db9549c7e600a3 retrieved=2026-12-23 tool=forever-db v0.2.0 / v9 XFTH reader`
- `build=1.60.1.71542 locale=enUS layer=base source=CDN FDID 1140089 (BuildConfig 8974db196b2e67b4609f41ce1a88f552, CDNConfig 923911cd4be5bfb5bda70fb7d1faef6d)@c75bb20fb5d065233b428744a34a4ec8bc0a0fa85564e3243679d36a96c8cf5a retrieved=2026-12-22 tool=forever-db / cascette-py`
- `build=1.60.1.71542 locale=enUS layer=hotfix-index source=wago.tools/db2/hotfixes/csv?build=1.60.1.71542@d00dca926402a469cb6d96772eeb43dfc2d498cb5fbc7c9ce0676f44feba114d retrieved=2026-12-23 tool=curl + python csv`
- `build=1.60.1_70399 locale=enUS layer=base source=us.api.blizzard.com/data/wow/* namespace=static-1.60.1_70399-forever-us retrieved=2026-12-22 tool=OAuth client_credentials probe (per docs/evidence/BLIZZARD-API-COVERAGE.md)`
- `source=github.com/wowemulation-dev/tavern main docs/protocol-overview.md + docs/architecture.md retrieved=2026-12-23 tool=web_extract (Tavern docs, not a Blizzard live capture)`
- `source=github.com/wowsims/forever tools/db2tool README + pkg.go.dev wdc/hotfix.go retrieved=2026-12-23 tool=web_search/web_extract (third-party tool doc)`
- `source=us.forums.blizzard.com patch 10.0.2 notes 2022-11-17 retrieved=2026-12-23 tool=web_extract`
- `source=https://storage.googleapis.com/raidbots-static/wow/71542/enUS/DBCache.bin retrieved=2026-12-23 tool=curl -I (HTTP HEAD; content-length 23,572,638; last-modified 2026-12-22T20:38:49Z)`

All counts in this report are counts of rows/entries/keys/pushes; no item, quest, NPC,
spell, or other world-layer text, stats, or coordinates are reproduced.

---

## 9. ORACLE.md impact (no amendment proposed or adopted)

No ORACLE.md edit is made in this task. The impact is a confirmation, not a change:

- The client export remains tier 0 for every field it stores, including hotfix-applied
  fields (`dbcache_status=applied`).
- The Blizzard API remains tier 0 only for fields a live probe confirms it serves; it serves
  `70399` static entities and has no hotfix/DB2-values route, so it cannot supply the
  hotfix layer.
- The Raidbots DBCache remains a pinned third-party fallback/upgrade behind the existing diff
  gate; it is not first-party and must carry that provenance wherever it is used.
- A future first-party hotfix surface would require a new ORACLE amendment through the
  owner/ruling flow; this report does not propose one because no such surface exists.

---

## 10. Out of scope

- No code, export, server, schema, or page changes; no data committed; no bulk export; no
  asset pack; no Blizzard data in git.
- No game login or account capture was performed; no game/account credentials were used
  or printed. The only OAuth was a client-credentials token from the host environment, and
  no token was printed or committed.
- No evaluation of legal/ToS acceptability of a live capture; the policy option is noted
  only as the task requires.
- No other builds/products beyond `71542` and the `71619` context; no PTR/beta; no
  world-layer text, stats, or coordinates.
- The removed legal-gate structure is not re-argued or re-erected.

## 11. Open decisions (owner)

1. **Live capture:** whether to permit a first-party DBCache capture with a valid
   `wowf`-entitled account (policy option; any account, not necessarily the owner's). If
   yes, this is a new card with a capture/pin/diff plan, not a research finding.
2. **Raidbots adoption level:** whether the `71542` cache remains a pinned fallback/upgrade
   behind the diff gate (current recommendation) or is promoted further. Gate X governs any
   live re-pin.
3. **Documentation:** whether to add a short "hotfix values are not first-party available
   without login" note to `ORACLE.md`/`PLAN.md` through the owner/ruling flow. This report
   proposes text but does not edit either file.

## 12. Smallest first slice

If the owner authorizes a live capture, the smallest first slice is: one `wowf` account login
on `71542`, capture `DBCache.bin` on clean exit, pin sha256/size/entry/key/push counts,
diff it against the Raidbots `71542` cache on `Spell`, `Item`, and `BroadcastText`, and
record the first-party provenance line. That slice would establish whether the local capture
is a strict enrichment or conflicts with the Raidbots snapshot — it would not by itself
change the first-party-without-login ruling, because the capture still requires an account.

## 13. Evidence log / reproduction

- `docs/evidence/WOW-DATA-ACQUISITION-SPIKE.md` §2 (wago endpoints and sizes), §3.2–3.3 (base replay
  residuals), §4.1–4.4 (Raidbots receipt, cache delta, Spell delta, recommendation),
  §6.1–6.2 (hotfix source and upgrade-drift policy).
- `docs/evidence/BUILD-REPIN-71542-TO-71619.md` §3.2 (70399-stamp/base-source gap), §8 Gate X items 1–2
  (DBCache diff gate, base-source resolution).
- `docs/evidence/RESEARCH-CLIENT-DATA-ACQUISITION.md` §3.3 (Raidbots mirror), §3.5 (hotfixes in
  `DBCache.bin`, not CASC), §3.6 (hotfix collections; Raidbots only public build-addressed
  DBCache), §3.7 (pipeline and caveats).
- `docs/evidence/BLIZZARD-API-COVERAGE.md` §0–§1 (OAuth, namespace resolution, 70399 vs 71542/71619
  403), §7 (build/freshness and comparability), and the endpoint matrix.
- `ORACLE.md` §Principles 1 (client/API tier 0; API only where a live probe confirms;
  different-build data flagged and not comparable).
- Live measurements this session:
  - `wago.tools/db2/hotfixes/csv?build=1.60.1.71542` → 200, 3,311,613 B,
    sha256 `d00dca92…`, header `ID,Tablename,Object_ID,Flags,PushID`, 94,580 records,
    369 tables, pushes 112,414–115,155, `SPELL` 2,809.
  - `wago.tools/apis` → eight endpoints, no hotfixes endpoint.
  - `wago.tools/db2/hotfixes` → JS app; static shell has no values payload.
  - `storage.googleapis.com/raidbots-static/wow/71542/enUS/DBCache.bin` → HTTP 200,
    23,572,638 B, `last-modified 2026-12-22T20:38:49Z`, ETag
    `"8b5621e9fd20ab38bad78699e18bcbfb"`.
  - `community.developer.battle.net/documentation/api-reference/world-of-warcraft-game-data-api`
    → rendered reference, 0 mentions of hotfix/DBCache/DB2, 162 `/data/wow/` path
    occurrences across index/detail/media pairs.
  - Live namespace probe, `/data/wow/playable-class/index` with a valid client-credentials
    token: `static-1.60.1_71542-forever-us` → 403; `static-1.60.1_71619-forever-us` → 403;
    `static-1.60.1_70399-forever-us` → 200 with 9 classes.
  - `us.forums.blizzard.com` patch 10.0.2 notes (2022-11-17) → the exact "not available for
    Classic versions" quote.
- Scratch artifacts (outside git, not deliverables): `/tmp/hotfix.csv`, `/tmp/apiref.html`
  (JS shell), browser cache under
  `/home/ian/.hermes/profiles/fry/cache/browser-use/workspace/69ba7c3e-a6a1-4d98-8dff-94d24fc0bd25`.
- No throwaway database or data file was created for this research; the only repo change
  by this task is this document.