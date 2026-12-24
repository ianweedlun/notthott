# BUILD-WATCH-RECIPE-2026-12-23 — login-free "new Forever build shipped" detection + standing poller spec

- **Date:** 2026-12-23 (EST; all probes run 2026-12-24T01:57Z–02:08Z = 2026-12-23 20:57–21:08 EST)
- **Author:** fry (kanban `t_6027ccbe`)
- **Status:** research brief — docs only. No code, cron, server, or deploy change was made. No Battle.net login, no game launch, no credentials.
- **Deliverable:** this file only, committed by explicit path; no push.
- **Request (owner-approved 2026-12-23):** GOAL.md done-when #3 — each new Forever build is re-pinned and Diff/data-release updated within one week of the build-watch wake. The missing piece named by the card is **detection**: know within hours that build 71620+ shipped, without a Battle.net login and without manual discovery.
- **Evidence convention:** every number/URL/body below is a real probe output from this run unless tagged `[inference]` or `[doc]`. Probe artifacts are in the task workspace `evidence/` (`probe*.log`, `probe*.body`, `final_facts.txt`).

---

## 1. Verdict — what actually exists today

**Short version: the detection surface is already measured and working, and both a watcher and a wake path already exist. The card's premise ("the missing piece is detection") is stale — the real missing piece is that the wired wake is half-fitted to its monitor and can miss the very change it watches.**

| Claim | State | Evidence |
|---|---|---|
| A login-free, public, exact "live wowf build" signal exists | **Yes** — Blizzard NGDP `wowf` versions table, HTTPS, anonymous GET, 752 B | §2.1: `200`, 752 B, sha256 `737c6097…`, `1.60.1.71619` |
| The live build can be read without an install, Agent, token, or account | **Yes** — one GET, no auth | §2; the `t_70f55347` Agent route is not needed (§3.3) |
| A poller exists in the repo | **Yes** — `scripts/watch_build.py` (319 lines, stdlib, pin 71619, silent-when-unchanged, state watermark) | §1.2, §3.2 |
| A wake path exists | **Yes** — Hermes cron `notthott-build-watch`, monitor mode, default profile, cuts the re-pin chain prompt | §1.3, §4.4 |
| The wake path is correct today | **No — five defects (§1.4)**: print-once monitor contract (double wake), shared state watermark with an unread system-crontab poller (missed wake), stale 71542 monitor copy, 6 h cadence, stale docs/state | §1.4 |
| Current live == served pin (no change) | **Yes, measured** — `1.60.1.71619` / `2544a6cb…` both sides | §3.1 |
| Latency from build-ship to signal | **Bounded measurement only**: version flip happened in `(2026-12-22T20:15:16Z, 22:02:28Z]`; configs were staged ~2 h 30 m earlier. Detection latency after flip = poll cadence | §2.9 |

### 1.1 What the card got right / stale

- **Right:** register (NGDP) vs. AGENT API was the unresolved question; the pipeline downstream of detection is proven (71542→71619 landed, Gate X, `docs/evidence/BUILD-REPIN-71542-TO-71619.md`).
- **Stale:** the card says "the missing piece is detection." In fact `scripts/watch_build.py` (committed `669f048`, 2026-12-23) and the Hermes cron job `notthott-build-watch` (created 2026-12-23 09:13:36 EST) already do detection + wake. What is missing is **one honest, single-poller, change-only wake path** (§4, §9).
- **Also stale in-repo:** `toolkit/validation/BUILD-WATCH.md` still titles itself "(pinned 1.60.1.71542)" and says "No cron job was registered from this card"; the script's default pin was switched to 71619 in `669f048` but the doc was not updated, and both a system crontab line and a Hermes cron job now exist (§1.4 D5).

### 1.2 Watcher inventory (measured)

| Artifact | Path | sha256 | State |
|---|---|---|---|
| Watcher (repo, current) | `/home/ian/projects/notthott/scripts/watch_build.py` | `c517ca0ebd8da8839f6a089ad25412105d5af1dc2bea39f82874b8d0667f69d9` | 319 lines, stdlib, defaults: pin `wowf-1.60.1.71619.sqlite`, state `build-watch.json`, 4 URLs (2 TLS + 2 plaintext) |
| Watcher copy (cron, **stale**) | `/home/ian/.hermes/scripts/notthott-watch-build.py` | `c4bd8ff46e5456dda742ce5ac145a34ea30f91b0736174f095254c4ec02ca223` | Byte-identical to the **pre-switch 71542** script (diff: `DEFAULT_MANIFEST_NAME`, `PINNED_BUILD_FALLBACK`, docstring = 71542) — this is the script the Hermes monitor job actually runs |
| Watermark state | `/home/ian/notthott-data/build-watch.json` | `f0d2b429690884906c1468866b9335fb6051334afae7d4867bfedf2a4dad8274` | `build=1.60.1.71619`, `build_id=71619`, `build_config=2544a6cb…`, `observed_at=2026-12-23T14:13:29Z`, `pinned_build=1.60.1.71542` (**stale field**), `pinned_source=manifest:wowf-1.60.1.71542.sqlite` |
| System crontab | `5 */6 * * * /usr/bin/python3 …/scripts/watch_build.py >> /home/ian/notthott-data/build-watch-cron.log 2>&1` | — | Installed ~12:01:55 EST (log mtime); `build-watch-cron.log` is 0 bytes (sha e3b0…, nothing written since install) |
| Hermes cron job | default profile, id `1a2f567f19fa`, `notthott-build-watch` | — | monitor mode over `notthott-watch-build.py`, every 360 m, deliver `inbox`, 1 execution on record (§1.3) |
| Validation doc | `toolkit/validation/BUILD-WATCH.md` | — | 2026-12-22, pinned-71542 text, "cron not registered" — stale (D5) |

### 1.3 Wake path inventory (measured — `~/.hermes/cron/jobs.json` + `hermes -p default cron list`)

- **Job:** `1a2f567f19fa`, name `notthott-build-watch`, **default** profile (not orchestrator), created `2026-12-23T09:13:36-05:00`.
- **Schedule:** `every 360m`. Next run `2026-12-23T21:15:03-05:00`.
- **Mode:** agent + **monitor source** `notthott-watch-build.py` (`~/.hermes/scripts/notthott-watch-build.py`). Monitor mode = source runs first; exact-bytes hash of stdout suppresses the agent run when unchanged (`cron/monitor.py:155-197`); changed/first run injects `## MONITOR CHANGE DETECTED` and wakes the agent; source failure (non-zero exit/timeout/missing) is an ERROR alert, never a change (`cron/scheduler.py:1505-1516`).
- **Prompt (verbatim, abbreviated here; full text in jobs.json):** "WoW: Forever live-build watcher fired … 1) DEDUPE FIRST — list the kanban board; if a re-pin assessment/gate/re-pin card already covers this new build … do nothing … 2) If NOT covered, cut ONE fry re-pin assessment card for the new build (same shape as `t_dc67811b` → `docs/evidence/BUILD-REPIN-71542-TO-71619.md` …), then the Gate X validation card gated on it, then the pre-authorized re-pin card gated on the gate (owner pre-authorization 2026-12-23: re-pin per §9 once gate PASSes, no second ask). Never mix build namespaces; 71542 stays read-only for rollback. Report what you cut."
- **Monitor state:** `last_output_hash = e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855` (SHA-256 of the **empty string**), `last_changed_at = 2026-12-23T15:14:14.745112-05:00`.
- **Executions (all, measured in `~/.hermes/cron/executions.db`):** one — id `6b08e8e27d874d45bbc7468a51e1dad4`, scheduled `15:13:36`, claimed `15:14:12`, started `15:14:14`, finished `15:15:03`, status `completed`, delivery `delivered`; the output doc (`~/.hermes/cron/output/1a2f567f19fa/2026-12-23_15-15-03.md`) records a **first-run monitor baseline** (empty output, 0-byte `monitor_last_output.txt`). The agent's own response: "Dedupe result: **already covered — nothing cut**" and it flagged the stale 71542 copy itself. This is a benign first-run wake, not a change alert.
- **Also present:** `~/.hermes/scripts/notthott-board-monitor.sh` ("for the orchestration cron" digest) and the orchestrator profile's `notthott-board-health` job (every 120 m); neither is wired as a monitor currently. `hermes cron status`: gateway running (PID 1634163), ticker heartbeat 37 s ago, scheduler serves `default, amy, bender, dwight, fry, orchestrator`.

### 1.4 The five defects the wake path has today (all measured; this is the work)

| # | Defect | Evidence | Consequence |
|---|---|---|---|
| **D1** | **Monitor script contract mismatch → double wake.** `watch_build.py` prints **only on change** (empty when unchanged). The Hermes monitor hashes stdout and wakes when the hash differs. Run N: `line` (hash changes → wake); run N+1: `""` (hash changes **again** → second wake with an empty diff). | `cron/monitor.py:167-197` (hash compare, no suppression of return-to-empty); script contract lines 11-18; monitor hash today = sha256("") | One spurious second agent wake (and a confusing empty `MONITOR CHANGE DETECTED` block) per real build change. The monitor wants **stable output every run**, not silence. |
| **D2** | **Two pollers share one watermark; the unread one can eat the alert.** System crontab (`5 */6 * * *`) runs the repo script; Hermes monitor runs the `~/.hermes/scripts` copy; **both** read/write `build-watch.json` and both print only on change. If the system-cron run fires first after a build flips, it prints into the 0-byte log and advances the watermark → the Hermes monitor's run sees `live == state` → prints nothing → **no wake at all**. | crontab line + same `DEFAULT_STATE_NAME` default in both scripts (`build-watch.json`); script writes state on change (`save_state`, lines 302-306); cron log has no reader | Missed wake (silent) for any build that lands in the system cron's window and is consumed first. Probability is non-trivial because the two schedules are independent (6 h at :05 vs every 360 m from :13:36). |
| **D3** | **Stale 71542 copy is the live monitor script.** `~/.hermes/scripts/notthott-watch-build.py` predates the pin switch (`shasum c4bd8ff4…` = the 2026-12-22 tested script; repo `c517ca0e…`). | `diff` shows `DEFAULT_MANIFEST_NAME`/`PINNED_BUILD_FALLBACK` = `1.60.1.71542` in the copy vs `…71619` in the repo; the 15:15 run flagged it too | If `build-watch.json` is deleted/corrupt, the copy's baseline falls back to the 71542 manifest and it emits a false "71542 → 71619" change for the current build (prompt dedupe catches it, but the alert is wrong). Silent drift whenever the repo script changes. |
| **D4** | **Cadence 6 h (both pollers).** Job `every 360m`; crontab `5 */6 * * *`. | §1.2/§1.3 | Worst-case delay after the version flip = ~6 h + tick lateness (measured lateness on the one dispatch: 36 s). Card asks "within hours"; 15 min is free in monitor mode (no LLM on unchanged ticks). |
| **D5** | **Docs and state fields stale.** `toolkit/validation/BUILD-WATCH.md` says pinned 71542 and "no cron job registered"; `build-watch.json` `pinned_build=1.60.1.71542`; the repo script docstring comment was updated but the validation doc was not. | doc lines 1-7, 148-156; state JSON; commit `669f048` diff touches only the script | Next reader trusts a false picture of what is wired; a stale `pinned_build` is provenance noise. |

Defect **D2** is the one that defeats the goal silently; **D1** is the one that produces a noisy duplicate. The recipe in §4 fixes all five by **removing the state watermark and making the monitor output state-bearing and stable** (§4.4, §5).

---

## 2. Detection surface survey (all measured 2026-12-24T01:57Z–02:08Z)

All probes: `curl -sS -m 20/25 -A 'notthott-build-watch-probe/1'`, no cookies, no auth headers, no account. Sizes = response bytes; timings = `curl %{time_total}` single sample.

### 2.1 Primary — NGDP versions table (HTTPS)

```
GET https://us.version.battle.net/v2/products/wowf/versions
```

- **Result:** `HTTP/2 200`, **752 B**, sha256 `737c609731c7f60e28ee173b2fa141bb8eea5c4237fd3f34feac90ff12776ae6`, 0.296 s, HTTP/2.
- **Headers:** `content-type: text/plain; charset=utf-8`, `content-length: 752`, `content-id: 4207362`, `server: version.battle.net 2.24.87`, `cache-control: max-age=1, stale-if-error=86400`, `date: Thu, 24 Dec 2026 01:57:05 GMT`. No `etag`, no `last-modified`.
- **Body (complete, 5 region rows, all identical):**

```
Region!STRING:0|BuildConfig!HEX:16|CDNConfig!HEX:16|KeyRing!HEX:16|BuildId!DEC:4|VersionsName!String:0|ProductConfig!HEX:16
## seqn = 4207362
us|2544a6cbf19971cf97258bcc87b3285c|3a7c581f9d4f0c94f5a827e378f3dfc1||71619|1.60.1.71619|0d21f2f209a32c57f8c9b838cb35fd0a
eu|2544a6cbf19971cf97258bcc87b3285c|3a7c581f9d4f0c94f5a827e378f3dfc1||71619|1.60.1.71619|0d21f2f209a32c57f8c9b838cb35fd0a
cn|2544a6cbf19971cf97258bcc87b3285c|3a7c581f9d4f0c94f5a827e378f3dfc1||71619|1.60.1.71619|0d21f2f209a32c57f8c9b838cb35fd0a
kr|2544a6cbf19971cf97258bcc87b3285c|3a7c581f9d4f0c94f5a827e378f3dfc1||71619|1.60.1.71619|0d21f2f209a32c57f8c9b838cb35fd0a
tw|2544a6cbf19971cf97258bcc87b3285c|3a7c581f9d4f0c94f5a827e378f3dfc1||71619|1.60.1.71619|0d21f2f209a32c57f8c9b838cb35fd0a
```

- **What it is:** the exact table the Battle.net launcher/Agent uses to decide what is live for product `wowf` (the Forever live product). Fields: `BuildId` (int), `VersionsName` (string, `<major>.<minor>.<patch>.<build>`), `BuildConfig` (hex = the export's `_meta.build_key`), `CDNConfig`, `ProductConfig`, `KeyRing` (empty for wowf), one row per region.
- **Auth:** none — anonymous GET; observed today and in the 2026-12-22/23 evidence (`docs/evidence/DEEP-SPIKE-CASCETTE-RS.md` §3, `BUILD-WATCH.md`).
- **Reliability:** first-party (Blizzard), 5 regions, TLS, tiny, `max-age=1` (effectively always fresh). They publish it for launchers; 96 GET/day is well within its design envelope.
- **Verdict:** **primary and sufficient** for detection.

### 2.2 Mirrors and legacy fallbacks (same datum)

| URL | HTTP | Bytes | Note |
|---|---|---:|---|
| `https://eu.version.battle.net/v2/products/wowf/versions` | 200 | 752 | Same sha256 `737c6097…`; `server 2.24.86`; 0.381 s — independent host |
| `http://us.patch.battle.net:1119/wowf/versions` | 200 | 752 | Same sha256; HTTP/1.1 plaintext; 0.189 s — legacy host still serves the identical table |
| `http://us.patch.battle.net:1119/v1/products/wowf/versions` | **404** | 14 | `/v1/...` path does not exist; only `v2`/bare path |
| `https://…:1119/…` | fail | — | TLS on port 1119 fails (plaintext only) — `BUILD-WATCH.md` note |

**Use:** `us` TLS primary → `eu` TLS fallback. **Recommend TLS-only in the wake path** (fail closed with `BUILD-UNKNOWN` rather than trust a plaintext answer that could be spoofed into a false re-pin chain; see §8 D4). The plaintext table is valid corroboration for a human.

### 2.3 Summary and CDN-metadata endpoints (not detectors)

| URL | HTTP | Bytes | sha256 | Returns | Why not the detector |
|---|---|---:|---|---|---|
| `https://us.version.battle.net/v2/summary` | 200 | 26,840 | `3dc12040…` | BPSV `Product!STRING:0\|Seqn!DEC:4\|Flags!STRING:0`, `## seqn = 4208900`, 1,328 rows; `wowf\|4019540\|cdn` and `wowf\|4207362\|` | 35× larger, 1,328-product noise, no version string — needs a second call |
| `https://us.version.battle.net/v2/products/wowf/cdns` | 200 | 1,338 | `9c1daa68…` | BPSV 5 region rows: `Path=tpr/wow`, hosts, `ConfigPath=tpr/configs/data`; `seqn=4019540` (static) | static topology; not build-versioned |

### 2.4 CDN config objects (`level3.blizzard.com`) — content-addressed, confirm-only

The `BuildConfig`/`CDNConfig`/`ProductConfig` hashes from §2.1 resolve to config files on the CDN. They are **content-addressed**: you cannot discover a new build from them (you need the hash first), but they give (a) a **readiness check** after the versions flip and (b) an **upload timestamp** (`Last-Modified` on S3) that predates the flip.

| Object | URL pattern | HTTP | Bytes | sha256 | `Last-Modified` | Content |
|---|---|---|---:|---|---|---|
| BuildConfig (71619) | `https://level3.blizzard.com/tpr/wow/config/25/44/2544a6cbf19971cf97258bcc87b3285c` | 200 | 59,604 | `146dc19a…` | **Tue, 22 Dec 2026 19:30:28 GMT** | `# Build Configuration`; `build-name = WOW-71619patch1.60.1_Retail`, `build-uid = wowf`, `client-version = 3.12.0`, `root`, `install`, `download`, vfs lines |
| CDNConfig (71619) | `https://level3.blizzard.com/tpr/wow/config/3a/7c/3a7c581f9d4f0c94f5a827e378f3dfc1` | 200 | 59,499 | `190bdb7b…` | **Tue, 22 Dec 2026 19:43:38 GMT** | `# CDN Configuration`, archives/patches |
| ProductConfig | `https://level3.blizzard.com/tpr/configs/data/0d/21/0d21f2f209a32c57f8c9b838cb35fd0a` | 200 | 4,361 | `951fd86c…` | **Fri, 23 Oct 2026 15:43:59 GMT** | JSON: `product: wowf`, `shared_container_default_subfolder: _forever_`, locales, `update_method: ngdp` — **unchanged across builds** (same hash for 71542 and 71619), not a detector |

Object path rule: `{ConfigPath}/{first2}/{next2}/{hash}` for `tpr/wow/config/…`; `…/tpr/configs/data/{first2}/{next2}/{hash}` for ProductConfig. `etag` equals the hash, `content-type: binary/octet-stream`, `x-amz-server-side-encryption: AES256`.

### 2.5 PTR product (separate; not watched)

`GET https://us.version.battle.net/v2/products/wow_classic_beta/versions` → `200`, 630 B, sha `06e3e4a3…`, 0.152 s, `seqn 4207056`; us row `1.60.2.71567`, BuildConfig `9014e1bae2db2fbab584501f1ad5e600`. This is the **Forever PTR** channel (`docs/evidence/DEEP-SPIKE-CASCETTE-RS.md` §3). It is a different NGDP product (`wowf_beta`/`wowf_ptr` → 404). Trap remains: a PTR export's `_meta.product` still reads `wowf` (`BUILD-WATCH.md` Limits), so never select a baseline by `_meta.product` alone — the product id lives in the endpoint.

### 2.6 Community trackers (corroboration + history only)

| Surface | Probe | Result | Value |
|---|---|---|---|
| **wago.tools** | `GET https://wago.tools/api/builds` | 200, **567,892 B**, sha `d26898d9…`, 1.13 s, Cloudflare, `cache-control: no-cache, private`; JSON map of 15 products; **23 `wowf` builds**; fields `product, version, created_at, build_config, product_config, cdn_config, is_bgdl`. Newest `wowf` = `1.60.1.71619`, `created_at 2026-12-22 22:01:07`, build_config matches; previous `1.60.1.71542`, `created_at 2026-12-18 00:58:07` | History + key corroboration. `?product=wowf` returns the **identical whole map** (same sha) — the filter is ignored. `/api/builds/wowf` → 404. Too big (~0.57 MB, 1.1 s) and third-party for the hot path |
| **BlizzTrack** | `GET https://blizztrack.com/api/manifest/wowf/versions` | 200, **1,397 B** JSON, sha `8d23dab0…`, 0.281 s, Cloudflare; `seqn 4207362`, `created_at: 2026-12-22T22:02:28.790777Z`, 5 regions, `build_id 71619`, `build_config` matches (`encrypted: true` is a manifest flag, not auth) | Small, machine-readable independent mirror; `/api/manifest/wowf/seqn?file=versions&limit=10` returns a paginated change history with `created_at` per seqn (86 total): see §2.9 |
| **wow.tools** | `https://wow.tools/api.php?request=versions`, `https://wow.tools/api/builds` | **404** (162 B nginx HTML) both | No verified unauthenticated API endpoint found in these probes — not a settled "does not exist", just not usable as tested |
| **BlizzTrack guessed paths** | `/api/versions/wowf`, `/api/version/wowf`, `/api/product/wowf` | 404 JSON `{"success":false,…}` | Docs (blizztrack.com/docs) give the real routes: `/api/manifest/{tact}/versions`, `/api/manifest/{tact}/seqn`, `/api/summary` (API base `blizztrack.com/api/`) |

### 2.7 Local Agent API (the `t_70f55347` endpoint family) — login-free but install-local

| Probe | Result |
|---|---|
| `ss -tln` | `LISTEN 127.0.0.1:43563` (the Agent from the spike is running in the Wine prefix) |
| `GET http://127.0.0.1:43563/agent` (host) | **401** |
| `GET http://127.0.0.1:43563/game/wowf` (host) | **401** |
| In-prefix helper (`wine cscript`, `User-Agent: phoenix-agent/1.0`) | 200 with a rotating `authorization` token; `Authorization: <token>` raw, not Bearer — per `docs/evidence/AGENT-HEADLESS-UPDATE-SPIKE.md` §3.3–4.1 |
| `/game/wowf` content (spike §4.1) | `local_version`, `current_version` (target), `playable`, `update_progress`, `active_config_key` — the same target build the public versions endpoint reports |

**Verdict:** the Agent endpoint set is **not** a standing-detection surface for a server-side watch: it requires a running Windows Agent under Wine, a display, and an in-prefix JScript helper to mint a rotating token (client automation, with the risk note already recorded once in the spike §5). It is the right tool for **updating** the install, not for **detecting** the build; `/game/wowf`'s `current_version` is the same datum as §2.1. Host-side 401 is re-verified today.

### 2.8 Local install state (grounding only)

- `/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft/.build.info` → `us|1|2544a6cbf19971cf97258bcc87b3285c|3a7c581f9d4f0c94f5a827e378f3dfc1|…|1.60.1.71619||wowf` (Version `1.60.1.71619`, Build Key `2544a6cb…`, CDN Key `3a7c581f…`).
- Pinned export `/home/ian/notthott-data/wowf-1.60.1.71619.sqlite` `_meta`: `product=wowf`, `build_version=1.60.1.71619`, `build_key=2544a6cbf19971cf97258bcc87b3285c`, `locale=enUS`, `source=cdn`, `dbcache_status=applied`, `dbcache_sha256=0f6e676b…`, `exported_at=2026-12-23T16:05:06Z`, `tables_ok=1161`, `tables_failed=0`, `tool_version=v0.2.0`.
- Served manifest API `http://127.0.0.1:8123/api/v1/manifest`: `build.version=1.60.1.71619`, `build_key=2544a6cb…`, `release.id=v2026.12.2` (created `2026-12-24T01:38:45Z`), `code.sha=a9d32c7…`.
- All three agree: **live = install = pin = served = 1.60.1.71619**.

### 2.9 Observed latency (bounded, with what is measured vs inferred)

Measured timestamps around the 71542 → 71619 flip (UTC, 2026-12-22):

| Time (UTC) | Event | Source | Kind |
|---|---|---|---|
| 19:30:28 | BuildConfig object (71619) uploaded to S3 | `Last-Modified` on §2.4 BuildConfig | measured |
| 19:42:42 | direct `/wowf/versions` probe → still `1.60.1.71542` | `BUILD-WATCH.md` T1 (same run's state row) | measured |
| 19:43:38 | CDNConfig object (71619) uploaded to S3 | `Last-Modified` on §2.4 CDNConfig | measured |
| 20:15:16 | BlizzTrack ingests wowf versions `seqn 4207043`: **still `1.60.1.71542`**, but `cdn_config` is already `3a7c581f…` (= 71619's) | `/api/manifest/wowf/seqn` + `?seqn=4207043` | measured |
| 22:01:07 | wago `created_at` for `1.60.1.71619` | wago `/api/builds` | measured (field semantics `[inference]`: the publish time it recorded) |
| 22:02:28.79 | BlizzTrack ingests `seqn 4207362`: `1.60.1.71619` | BlizzTrack `versions` + `seqn` history | measured (ingest time) |
| 2026-12-23 14:13:29 | watcher state first records `1.60.1.71619` | `build-watch.json` | measured (too late to bound) |

**Derived latency facts:**
- The **version flip** (what a poller keys on) happened in the window **(20:15:16Z, 22:02:28Z]**; the 19:42:42Z probe pins the earlier bound at still-71542 and wago's 22:01:07 sits inside it. It was **not** at 20:15Z even though the versions file changed at 20:15Z — that change was a CDN-config-only rewrite (§2.9, the row above). `[inference]` the flip is ~22:01Z (wago) / ≤22:02:28Z (BlizzTrack ingest, ~81 s behind wago's stamp; for 71542 the gap was 23 s: wago `00:58:07` vs BlizzTrack `00:58:30`).
- **Configs exist ~2 h 18 m–2 h 30 m before the version advertises.** So "a new BuildConfig object appeared on the CDN" is *not* a ship signal — the advertise moment is the versions table flip. Do not wake on S3 timestamps.
- **Detection latency after the flip = poll cadence** (plus tick lateness). A 15-minute poller → ≤15 min; the current 6-hour jobs → up to ~6 h. The measured `seqn` history shows community copies land within ~1.5 min of the flip, so a 15-min polls sees the change at the first tick after it.
- **What cannot be measured from this side:** the true launch/approval moment behind Blizzard's flip. Bounded measurement only; a first-seen timestamp per change (state or cron execution log) is how future builds get measured exactly — `monitor_state.last_changed_at` and BlizzTrack's `seqn.created_at` give both sides.

---

## 3. Proven-recipe check (`t_70f55347` endpoint set + an honest "no change" poll)

### 3.1 Live vs pin (measured 2026-12-24T01:57Z–01:58Z)

| Side | Value | Source |
|---|---|---|
| Live `wowf` | `1.60.1.71619`, BuildId `71619`, BuildConfig `2544a6cbf19971cf97258bcc87b3285c`, CDNConfig `3a7c581f…`, ProductConfig `0d21f2f2…`; 752 B, sha `737c6097…`, seqn 4207362 | §2.1 |
| Pinned export `_meta` | `build_version=1.60.1.71619`, `build_key=2544a6cbf19971cf97258bcc87b3285c`, product `wowf` | §2.8 |
| Served manifest `/api/v1/manifest` | `build.version=1.60.1.71619`, `build_key=2544a6cb…` | §2.8 |
| Install `.build.info` | `1.60.1.71619`, Build Key `2544a6cb…`, CDN Key `3a7c581f…` | §2.8 |

**Result: no change — all four agree.**

### 3.2 Watcher run against the current pin (the honest "no change" measurement)

```
$ sha_before=$(sha256sum /home/ian/notthott-data/build-watch.json | cut -d' ' -f1)
$ python3 scripts/watch_build.py >/tmp/wb.out 2>/tmp/wb.err; rc=$?
rc=0  stdout_bytes=0  stderr_bytes=0
state_sha_before = state_sha_after = f0d2b429690884906c1468866b9335fb6051334afae7d4867bfedf2a4dad8274

# change path, temp state seeded 1.60.1.71542 (does not touch the real watermark):
$ printf '{"product":"wowf","build":"1.60.1.71542"}\n' > /tmp/wb-tmp-state.json
$ python3 scripts/watch_build.py --state /tmp/wb-tmp-state.json
wowf live build changed: 1.60.1.71542 → 1.60.1.71619     (rc 0; state updated to build 71619, pinned_build 71619)
$ python3 scripts/watch_build.py --state /tmp/wb-tmp-state.json   # silent, rc 0
# temp state seeded 1.60.1.71619: silent, rc 0

# failure path:
$ python3 scripts/watch_build.py --manifest /nonexistent/nope.sqlite
watch_build: manifest not found: /nonexistent/nope.sqlite
rc=2
```

- **Unchanged is silent, exit 0, state byte-identical** — that is an honest "no change" for a log-mode tool.
- **Changed prints one line and advances the watermark** — at-least-once, prints before saving.
- **Failure exits 2 with one stderr line and leaves the state untouched** — never "unchanged".
- **Same-day stability:** today's 752-byte response has sha `737c6097…`, identical to the `source_response_sha256` recorded in `/home/ian/notthott-data/build-pin-2026-12-23.json` (checked 2026-12-23T13:10:00Z). The body has been byte-stable across ~13 h while live == 71619.

### 3.3 Is the `t_70f55347` endpoint set sufficient for detection alone?

- **For the update:** yes — the spike proves Agent drive without login (`POST /update`, `/game/wowf`), and the install is at 71619.
- **For detection:** **not sufficient *by itself* on a server**, and **not needed**:
  1. `/agent` and `/game/wowf` returned **401** from the host today (Agent listens on `127.0.0.1:43563`); a token can only be minted by an in-prefix `wine cscript` helper, with a token that rotates on every `/agent` call (`docs/evidence/AGENT-HEADLESS-UPDATE-SPIKE.md` §3.3). That ties detection to a Wine prefix, a display, and client automation.
  2. The public NGDP versions endpoint (§2.1) returns the same target build (`current_version`) with **one anonymous GET** — no install, no Agent, no token, no risk note.
  3. Where an Agent *is* running, `/game/wowf` is a useful **local cross-check** (local vs current) — an optional third opinion, not the detector.
- **Recommendation:** detection = public NGDP versions table only; Agent stays the install-update tool (`t_70f55347` path) on the re-pin card, behind its own approval as before.

---

## 4. Proposed standing recipe

### 4.1 Poll targets

| Role | Target | Notes |
|---|---|---|
| **Primary** | `https://us.version.battle.net/v2/products/wowf/versions` | 752 B, ~0.2–0.3 s, anonymous, `max-age=1` |
| **Fallback** | `https://eu.version.battle.net/v2/products/wowf/versions` | Same bytes/sha today; independent host |
| **Not in the hot path** | `https://blizztrack.com/api/manifest/wowf/versions` (+ `/seqn?file=versions`) | Independent small JSON mirror with `created_at`; for post-hoc latency and manual corroboration |
| **Not in the hot path** | `https://wago.tools/api/builds` | 568 KB, 1.1 s, whole map; history only |
| **Retired from the wake path** | plaintext `http://us.patch.battle.net:1119/…` | Keep for a human; the poller should fail closed (TLS only) — see §8 D4 |
| **Never** | CDN config object URLs, S3 timestamps, Agent `/game/wowf`, `.build.info` | Confirm/locally-read only; not discovery |

### 4.2 Comparison key and baseline

- **Key (the only fields that decide change):** `BuildId` (int) and `VersionsName` (string). `BuildConfig` is validated equal to the pin's `_meta.build_key` on every tick; **do not key on the raw response hash, the `seqn`, or `CDNConfig`** — measured: the versions file changed at `seqn 4207043` (2026-12-22 20:15:16Z) while the build stayed `1.60.1.71542` (only `CDNConfig` moved). A response-hash watcher would have false-alerted ~1 h 45 m before the real flip.
- **Baseline (the pin):** `(_meta.build_version, _meta.build_key)` of the served export manifest (`/home/ian/notthott-data/wowf-1.60.1.71619.sqlite` today), opened read-only. The re-pin card moves the path constant (`669f048` is the precedent). Cross-check against the served manifest's `build` block when reachable — today both say `1.60.1.71619 / 2544a6cb…`; a disagreement is a separate defect (self-verifying release pins brief), not a build change.
- **Change predicate:** `live.build_id > pin.build_id` (or any inequality — a rollback also alerts honestly) **or** `live.build_config != pin.build_key` (a same-number rebuild). Ignore everything else.
- **Provenance in the alert line:** always include both builds and the build key: `BUILD-CHANGED 1.60.1.71620 (served 1.60.1.71619, build_config <new>)`.

### 4.3 Cadence

**Recommended: every 15 minutes** (the brief's polite floor; monitor mode costs no LLM on unchanged ticks).

- 96 GETs/day × 752 B ≈ 72 KB/day; measured wall time 0.15–0.38 s per GET; endpoint `cache-control: max-age=1` and designed for launcher traffic. No retries inside a tick beyond the one mirror.
- Detection latency after the version flip: ≤15 min + tick lateness (observed lateness for the 15:14 dispatch: 36 s).
- If the owner wants a quieter schedule, **60 min** still meets "within hours" (≤1 h); 6 h (today) is the weakest and also the one with the D2 race. Not recommended.
- Keep one poller only: **retire the system crontab line** (§1.4 D2). Two schedules on one watermark is what breaks the wake.

### 4.4 Wake path — what fires, and the pre-authorized chain

**What fires today (measured):** Hermes cron job `1a2f567f19fa` (`notthott-build-watch`, **default** profile) in **monitor mode** over `~/.hermes/scripts/notthott-watch-build.py`, every 360 m, deliver `inbox`. On an output-hash change it runs an agent turn (prompt in §1.3); on an unchanged tick the agent is suppressed; on a source failure it delivers a `⚠ Cron monitor '…' source failed` alert and leaves the stored hash untouched (`cron/scheduler.py:1505-1516`). The first ever tick is a baseline that runs the agent once (cost: one turn; measured 2026-12-23 15:14, it deduped and cut nothing).

**Proposed (minimal change to what exists):**

1. **One poller, one contract.** Replace the monitor script with a **stable-output** script (no state file, no watermark): it prints `BUILD-CURRENT 1.60.1.71619` every tick when the endpoint answers; exits non-zero on any fetch/parse failure. The job's `monitor_state` hash becomes the only watermark; unchanged ticks cost zero LLM. This kills D1 (one wake per change, not two) and D2 (no shared state with a crontab job).
2. **Schedule 15 m** (D4); **deliver `inbox`** as today. Keep the job in the default profile this cycle (it demonstrably reads the board and follows the dedupe prompt); migrating it to `orchestrator` is an owner option (§8 D2).
3. **Prompt/chain unchanged** (text in §1.3): dedupe → fry assessment → Gate X → pre-authorized re-pin. The pre-authorization is `PLAN.md` §17 ("Build re-pin, pre-authorized") extended by `GOAL.md` done-when #3 ("each new Forever build is re-pinned and the Diff/data-release page updated within one week of the build-watch wake"). Concretely, on `BUILD-CHANGED <new>`:
   - **Dedupe first:** list the notthott board; if any assessment/gate/re-pin cards already cover `<new>`, do nothing and say so.
   - **Card A — fry, research:** `Build re-pin assessment: wowf <old> → <new>` → `BUILD-REPIN-<old>-TO-<new>.md` with the shape of `docs/evidence/BUILD-REPIN-71542-TO-71619.md`: live pins from versions + wago + BlizzTrack, CDN base export + DBCache receipts (Raidbots pattern `https://storage.googleapis.com/raidbots-static/wow/<build>/enUS/DBCache.bin`, HEAD 200 today for 71619), base-source check, blast radius, Gate X gate definition, §9-style acceptance criteria. Pickled pins only; old pin read-only.
   - **Card B — dwight (gated on A):** Gate X validation — DBCache diff gate, base-source resolution, blast-radius re-check, world-layer risk note; PASS/FAIL record. If Gate X finds a new large/unexplained op cluster, that one item comes to the owner for acceptance (as 71619's 28,352 EXPLICIT operations did — see `docs/evidence/BUILD-REPIN-GATE-2026-12-23.md`); otherwise no owner ask.
   - **Card C — bender (gated on B PASS):** pre-authorized re-pin per §9: export new base + DBCache replay → new pin manifest; switch served labels + release index (mint `vYYYY.M.P`), `/data-releases` + `/diff` updated, deploy + QA round; deadline within one week of the wake. Namespaces never mix; prior pin stays read-only.
   - **Card D — dwight/amy:** QA round on the deployed SHA after the re-pin (existing convention), then `/data-releases` and `GOAL.md` done-when #3 is satisfied.
   - **Idempotency:** the monitor's hash already wakes once per change; the prompt's dedupe is the second guard. If the agent cuts cards via CLI, `hermes kanban create --idempotency-key build-watch-<build_id>` prevents duplicates.
4. **Retire:** the system crontab build-watch line and the `build-watch.json` watermark; keep `scripts/watch_build.py` as the operator CLI (status mode, stateless against the pin) and fix the stale copy (D3) by replacing `~/.hermes/scripts/notthott-watch-build.py` with a 3-line shim that `exec`s the repo script in monitor mode — or symlink it; either way a test must assert the copy is not a stale fork.
5. **Refresh docs** (D5): `toolkit/validation/BUILD-WATCH.md` → pin 71619, describe the single poller + Hermes cron wake + failure semantics; drop "no cron job registered"; fix `build-watch.json`'s stale `pinned_build` or retire the file.

**What the wake is owned by:** today the `default` profile's cron agent (it has board access — the 15:15 turn listed cards and read `/api/v1/manifest`). The orchestrator profile currently owns board health only. This is recorded as a decision (§8 D2), not changed by this brief.

### 4.5 Failure modes — honest "unknown", never a false "up to date"

| # | Failure | What happens in the proposed recipe | Notes |
|---|---|---|---|
| F1 | Endpoint 5xx / DNS / TLS / timeout (both hosts) | Script exits **2** with one stderr line `BUILD-UNKNOWN <reason>`; monitor mode raises `⚠ Cron monitor 'notthott-build-watch' source failed`; stored hash untouched; next tick retries | Verified path: `cron/scheduler.py:1505-1516` + `scheduler_script.py:552-557` (non-zero → `ok=False`); never prints UNCHANGED on error |
| F2 | HTTP 200 but schema changed (missing/renamed column, non-int BuildId, bad VersionsName, empty body) | Parse error → exit 2 → same source-failed alert | Never guess/partial-parse |
| F3 | `stale-if-error=86400` edge cache during a Blizzard fault | An edge may serve the last versions table for up to 24 h → a tick can say "unchanged" while a flip is hidden. "Unchanged" is therefore defined as **"the version service still advertises `<pin>`"**, not "no build exists" | Cross-check BlizzTrack `seqn.created_at`/wago when the versions endpoint errors or after a long silence; do not put third-party feeds in the hot path |
| F4 | Config-only versions-file rewrite (measured `seqn 4207043` at 2026-12-22 20:15:16Z) | No alert: keyed on `BuildId`/`VersionsName`, not response bytes/seqn/CDNConfig | This is why the comparison key is not a hash |
| F5 | Monitor prints only on change (today's script) | Fixed by the stable-output contract: **one** wake per change | D1 |
| F6 | Two pollers, one watermark (today) | Fixed by one poller; system crontab line retired | D2; the system cron can consume the change into an unread log |
| F7 | Stale monitor copy defaults to 71542 (today) | Fixed by shim/symlink + test; no state file to lose in the first place | D3 |
| F8 | Baseline manifest unreadable/missing | Read error → exit 2 (`BUILD-UNKNOWN baseline`) → source-failed alert; never fall back to a guess | Current script's `PINNED_BUILD_FALLBACK` constant is a weak fallback; the proposed `--monitor` mode does not need the pin at all (it keys live-change only) and `--status` mode fails closed |
| F9 | PTR vs live confusion | Poller reads only `/v2/products/wowf/versions`; PTR is `wow_classic_beta` (1.60.2.71567 today); never select baselines by `_meta.product` | §2.5 |
| F10 | Region split (e.g. cn lags) | Poller reads the `us` row (as today); all 5 rows equal today. If rows ever disagree, log them; alert on us | `BUILD-WATCH.md` §Limits |
| F11 | Rollback (live moves down) | Any `live != pin` alerts; the prompt's dedupe/assessment decides whether it is a rollback rather than a new build | Current prompt assumes "new build"; add one line in the assessment card convention |
| F12 | First-run baseline / tick lateness | First tick runs the agent once (benign, dedupe); lateness measured 36 s | §1.3; not a defect |

---

## 5. Script proposal (spec + pseudocode only — implementation card afterwards)

### 5.1 Contract

Single stdlib script, no third-party deps. Two modes over the same fetch/parse:

| Mode | Invocation | stdout | exit |
|---|---|---|---|
| **status** (log/CLI) | `python3 scripts/watch_build.py --status` | exactly one line: `BUILD-UNCHANGED 1.60.1.71619` **or** `BUILD-CHANGED 1.60.1.71620 (served 1.60.1.71619, build_config <hex>)` **or** (stderr) `BUILD-UNKNOWN <reason>` | 0 / 2 |
| **monitor** (Hermes cron monitor source) | `python3 scripts/watch_build.py --monitor` | exactly one **stable** line every tick: `BUILD-CURRENT 1.60.1.71619`; stderr `BUILD-UNKNOWN <reason>` | 0 / 2 |

- **No state file in either mode.** `--monitor`'s hash (in `jobs.json` `monitor_state`) is the change detector; `--status` compares live to the served pin each run. This removes `build-watch.json` and the D2 race.
- **Baseline (status mode):** `_meta.build_version` + `_meta.build_key` from the served pin manifest (default `/home/ian/notthott-data/wowf-1.60.1.71619.sqlite`, moved by the re-pin card), opened read-only; missing/corrupt → `BUILD-UNKNOWN`.
- **Monitor mode does not read the pin** — it only needs the live build string. The wake prompt does the pin comparison (and dedupe). This keeps the monitor source immune to a pin-file move during a re-pin.
- **Do not key on `seqn`, response bytes, `CDNConfig`.** Validate the 7-column header, the 5 region rows, `BuildId` int, `VersionsName` regex `^\d+\.\d+\.\d+\.\d+$`; use the `Region == us` row (else first).
- **Transport:** `us` TLS primary, `eu` TLS fallback, 10 s timeout, UA `notthott-build-watch/2`, single GET per host, 64 KiB read cap; **no plaintext fallback** in the wake path.
- **Alert-once:** monitor hash handles it; status-mode repeated `BUILD-CHANGED` is truthful while `live != pin` (it returns to UNCHANGED after the re-pin, which is the desired signal).

### 5.2 Pseudocode (~100 lines)

```python
#!/usr/bin/env python3
# build-watch poller — stdlib only. Modes: --status | --monitor
import re, sqlite3, sys, urllib.request

PRODUCT = "wowf"
URLS = ("https://us.version.battle.net/v2/products/{p}/versions",
        "https://eu.version.battle.net/v2/products/{p}/versions")
MANIFEST = "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite"  # moved by the re-pin card
BUILD_RE = re.compile(r"^\d+\.\d+\.\d+\.\d+$")
NEED = {"Region", "BuildConfig", "BuildId", "VersionsName", "ProductConfig"}

class Unknown(Exception): pass

def fetch(timeout=10):
    errs = []
    for tmpl in URLS:
        try:
            req = urllib.request.Request(tmpl.format(p=PRODUCT),
                                         headers={"User-Agent": "notthott-build-watch/2"})
            with urllib.request.urlopen(req, timeout=timeout) as r:
                if r.status != 200:
                    errs.append(f"{tmpl}: HTTP {r.status}"); continue
                return parse(r.read(65536).decode("utf-8", "replace"))
        except Exception as e:
            errs.append(f"{tmpl}: {e}")
    raise Unknown("fetch failed: " + "; ".join(errs))

def parse(text):
    hdr, rows = None, []
    for line in text.splitlines():
        if not line or line.startswith("##"): continue
        parts = line.split("|")
        if hdr is None:
            hdr = [c.split("!", 1)[0].strip() for c in parts]; continue
        if len(parts) != len(hdr): raise Unknown("malformed versions row")
        rows.append(dict(zip(hdr, parts)))
    if hdr is None or not rows or not NEED <= set(hdr):
        raise Unknown("unexpected versions schema")
    us = next((r for r in rows if r["Region"].lower() == "us"), rows[0])
    name = us["VersionsName"].strip()
    if not BUILD_RE.match(name): raise Unknown(f"bad VersionsName {name!r}")
    try: bid = int(us["BuildId"])
    except ValueError: raise Unknown(f"bad BuildId {us['BuildId']!r}")
    return {"build": name, "build_id": bid,
            "build_config": us["BuildConfig"].strip(),
            "product_config": us["ProductConfig"].strip()}

def served_pin():
    try:
        con = sqlite3.connect(f"file:{MANIFEST}?mode=ro", uri=True)
        meta = dict(con.execute("SELECT key, value FROM _meta").fetchall())
        con.close()
        ver, key = meta.get("build_version", ""), meta.get("build_key", "")
        if not BUILD_RE.match(ver) or len(key) != 32: raise ValueError("bad _meta")
        return ver, key
    except Exception as e:
        raise Unknown(f"baseline unreadable ({MANIFEST}): {e}")

def main(mode):
    try:
        live = fetch()
        if mode == "monitor":
            # stable bytes every tick; hash is the wake detector
            print(f"BUILD-CURRENT {live['build']}", flush=True)
            return 0
        pin, pin_key = served_pin()
        if live["build"] == pin and live["build_config"] == pin_key:
            print(f"BUILD-UNCHANGED {live['build']}", flush=True)
        else:
            print(f"BUILD-CHANGED {live['build']} (served {pin}, "
                  f"build_config {live['build_config']})", flush=True)
        return 0
    except Unknown as e:
        print(f"BUILD-UNKNOWN {e}", file=sys.stderr, flush=True)
        return 2

if __name__ == "__main__":
    sys.exit(main("monitor" if "--monitor" in sys.argv else "status"))
```

- **Net-new code ≈ 100 lines** (fetch/parse/compare already exists in `scripts/watch_build.py` at 319 lines — the implementation card should *add* the modes rather than fork a second watcher; the ~100-line figure is the isolated spec, not a licence to duplicate).
- **Monitor shim** `~/.hermes/scripts/notthott-watch-build.sh` (3 lines, outside git):
  `#!/bin/sh` / `exec /usr/bin/python3 /home/ian/projects/notthott/scripts/watch_build.py --monitor`
  and the cron job's `monitor_script` points at it. (`.sh` runs via bash per the cron script rules; a relative name resolves under `~/.hermes/scripts/`.)
- **Scheduling:** `hermes -p default cron edit 1a2f567f19fa --schedule "every 15m"` (or recreate with the same prompt/monitor). Remove the system crontab `5 */6 * * *` line; keep the now-static `build-watch-cron.log` or delete it with a note.

### 5.3 Tests the implementation card must pass

| T | Scenario | Expect |
|---|---|---|
| T1 | Live `--monitor`, real endpoint, current build | one line `BUILD-CURRENT 1.60.1.71619`; exit 0; byte-stable across 2 runs (same sha256) |
| T2 | Live `--status`, current pin | `BUILD-UNCHANGED 1.60.1.71619`; exit 0 |
| T3 | Stub fetch returning `1.60.1.71620` (monkeypatch/injected URL or temp module) | `--monitor` output changes to `BUILD-CURRENT 1.60.1.71620` → exactly **one** monitor change; `--status` prints `BUILD-CHANGED 1.60.1.71620 (served 1.60.1.71619, build_config …)` |
| T4 | Stub fetch returns junk / missing column / non-int BuildId | exit 2; stderr `BUILD-UNKNOWN …`; no stdout |
| T5 | Both URLs unreachable | exit 2; stderr `BUILD-UNKNOWN fetch failed: …` |
| T6 | Baseline manifest missing | `--status` exit 2 `BUILD-UNKNOWN baseline unreadable`; `--monitor` still exit 0 (does not read pin) |
| T7 | Versions body with `CDNConfig` changed, same `BuildId` (the 4207043 case) | NO change line/output change |
| T8 | `~/.hermes/scripts/notthott-watch-build.sh` is a shim (not a fork) | `sha256`/grep check; `diff` against repo script must not show a 71542 copy |
| T9 | Cron config after edit | `hermes -p default cron list` shows `notthott-build-watch`, monitor `notthott-watch-build.sh`, every 15m; `crontab -l` has no build-watch line |

---

## 6. What this brief deliberately did not do

No code, cron, systemd, state-file, server, or deploy change; the only write is this file (plus the probe artifacts in the task workspace). No Battle.net login, no game launch, no credentials, no account data. No bulk downloads, no Blizzard data in git. No re-litigation of owner risk decisions (`OWNER-RISK-*`); the Agent-automation risk is cited from `docs/evidence/AGENT-HEADLESS-UPDATE-SPIKE.md` §5 and not re-argued. No card was created — the script/poller implementation card is cut after triage.

## 7. Out of scope

- Implementing any of §4/§5 (that is the implementation card after triage).
- Observing a real build flip (cannot be scheduled); latency is bounded retroactively from recorded evidence (§2.9) and future flips are measured from `monitor_state.last_changed_at` + BlizzTrack `seqn.created_at`.
- PTR (`wow_classic_beta`, 1.60.2.71567) and Classic Era — separate namespaces, not watched.
- The install-update path (`t_70f55347`, Agent/Wine), DBCache replay, base export, diff computation, release minting, deploy, QA — owned by the re-pin chain cards.
- Content diff ("what changed"): the watcher reports the build id only; the assessment/diff cards do the rest.
- Any legal/ToS analysis beyond the recorded risk notes.
- Fixing the `pinned_build`/validation-doc drift beyond naming it (comes with the implementation card).

## 8. Open decisions (owner)

1. **D1 — Cadence:** **recommend 15 min** (96 GETs/day × 752 B, ~0.2–0.3 s each, no LLM on unchanged ticks, ≤15 min detection) vs 60 min (≤1 h) vs keep 360 min (≤6 h). The brief's floor is 15 min; all options are polite.
2. **D2 — Who owns the wake:** keep the existing `default`-profile job `1a2f567f19fa` (proven to read the board and cut nothing on the 15:15 baseline run) or migrate the job to the `orchestrator` profile (board router) with the same prompt. Recommend **keep** this cycle; the prompt already opens with dedupe and cuts the chain directly.
3. **D3 — Retire the system crontab poller + `build-watch.json` watermark** (recommend **yes**): one poller only, monitor hash as the single watermark. Alternative: keep the crontab line as a state-less health log (would need its own non-writing mode and no shared state).
4. **D4 — Plaintext legacy fallback:** keep it as a last-resort fallback (current script) vs **fail closed TLS-only** on the wake path. Recommend **fail closed**: a forged plaintext answer could trigger a false re-pin chain; the honest state when both TLS hosts fail is `BUILD-UNKNOWN`, which the monitor surfaces as a source-failed alert.
5. **D5 — Gate X owner touchpoint for future builds:** for 71619, Gate X's 28,352 EXPLICIT operations were enumerated "for owner acceptance". Is owner acceptance of an anomaly cluster standing policy for every build, or only when churn exceeds the prior build (otherwise the gate is fully automatable)? Recommend the latter (threshold against prior build; anomalies still escalate).
6. **D6 — Should the wake also pull wago/BlizzTrack before cutting?** Recommend **no** in the hot path: the versions table is authoritative; the fry assessment card does the cross-checks (wago `created_at`, BlizzTrack `seqn`) with the rest of its receipts.

## 9. Smallest first slice (one card could deliver the proof)

**Card: "build-watch wake: honest single-poller + 15-min monitor" (bender / implementation; QA by dwight):**

1. Add `--status` / `--monitor` modes + `BUILD-UNKNOWN` exit-2 path to `scripts/watch_build.py` per §5 (stateless; no `build-watch.json` in either mode); keep the old default behaviour available or remove it cleanly with the doc update.
2. Replace `~/.hermes/scripts/notthott-watch-build.py` with a shim to `scripts/watch_build.py --monitor`; add the T8 check.
3. Edit Hermes cron job `1a2f567f19fa`: `hermes -p default cron edit 1a2f567f19fa --schedule "every 15m" --monitor-script notthott-watch-build.sh`; keep the prompt; verify `hermes -p default cron list` / `hermes cron status`.
4. Remove the system crontab `5 */6 * * *` build-watch line; retire `build-watch.json` (or update its stale `pinned_build`); leave a dated note in `toolkit/validation/BUILD-WATCH.md` with the new pin, the single-poller design, the wake path, and the §4.5 failure semantics.
5. Run T1–T9; record the real outputs (monitor line at 71619; synthetic change to 71620; synthetic failure; cron list/crontab snapshots).

**Acceptance (checkable):** `python3 scripts/watch_build.py --monitor` prints exactly `BUILD-CURRENT 1.60.1.71619` with exit 0 and is byte-identical over two consecutive runs; `--status` prints `BUILD-UNCHANGED 1.60.1.71619`; a synthetic `1.60.1.71620` produces `BUILD-CHANGED 1.60.1.71620 (served 1.60.1.71619, build_config …)` and one monitor-hash change; an unreachable endpoint exits 2 with `BUILD-UNKNOWN` on stderr and produces the cron `source failed` notice; `hermes -p default cron list` shows the 15-min monitor job on the shim; `crontab -l` has no build-watch line; `~/.hermes/scripts/notthott-watch-build.py` is gone (shim only); `toolkit/validation/BUILD-WATCH.md` states pin 71619 and the new wiring. No data export, no re-pin, no deploy.

## 10. Evidence index (all paths on this host; probes re-runnable)

| Evidence | Path / command |
|---|---|
| Probe transcript (versions us/eu/legacy, summary, cdns, wago, wow.tools, ptr) | workspace `evidence/probe.log` + `probe*.body`/`probe*.hdr` |
| Probe transcript (CDN configs, BlizzTrack, PTR, guessed paths) | workspace `evidence/probe2.log`, `evidence/probe3.log` |
| Final facts (hashes, crontab, failure path, timestamps) | workspace `evidence/final_facts.txt` |
| Current watcher | `scripts/watch_build.py` sha256 `c517ca0e…` (repo), copy `c4bd8ff4…` (`~/.hermes/scripts/notthott-watch-build.py`) |
| State | `/home/ian/notthott-data/build-watch.json` sha256 `f0d2b429…`; `build-watch-cron.log` 0 B sha `e3b0…` |
| Hermes cron job | `~/.hermes/cron/jobs.json` id `1a2f567f19fa`; `hermes -p default cron list`; `~/.hermes/cron/output/1a2f567f19fa/2026-12-23_15-15-03.md` |
| Pin / served | `/home/ian/notthott-data/wowf-1.60.1.71619.sqlite` `_meta`; `http://127.0.0.1:8123/api/v1/manifest`; `/home/ian/notthott-data/build-pin-2026-12-23.json`; `release-index-2026-12-23.json` (v2026.12.1) |
| Prior evidence read | `docs/evidence/AGENT-HEADLESS-UPDATE-SPIKE.md`, `docs/evidence/BUILD-REPIN-71542-TO-71619.md`, `docs/evidence/BUILD-REPIN-GATE-2026-12-23.md` (commit message), `toolkit/validation/BUILD-WATCH.md`, `docs/evidence/DEEP-SPIKE-CASCETTE-RS.md` §3, `PLAN.md` §17, `GOAL.md` |

*End of brief.*
