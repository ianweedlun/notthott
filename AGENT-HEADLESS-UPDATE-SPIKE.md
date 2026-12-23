# AGENT-HEADLESS-UPDATE-SPIKE — wowf 1.60.1.71542 → 1.60.1.71619 with no Battle.net login

- **Date:** 2026-12-23 (UTC 14:20–14:50 / EST 09:20–09:50)
- **Author:** fry (kanban t_70f55347)
- **Status:** spike complete — build update applied and data verified; one Agent-side flag does not converge (see §3)
- **Scope:** unattended update of the local WoW: Forever install from build 71542 to 71619 by driving Blizzard's own `Agent.exe` under the existing Wine prefix, with no Battle.net sign-in.
- **Deliverable artifacts:** this doc; the updated install (in place, at `/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft`); a read-only 71619 export taken from the install at `/home/ian/notthott-data/agent-verify-71619-20261223T1440/` (new namespace, never into git); a pre-mutation full copy of the install at `/home/ian/notthott-backups/wowf-71542-pre-agent-update-20261223T0930/`.

---

## 1. Verdict

**PARTIAL SUCCESS — the unattended build update works and the installed 71619 data is verified complete; the Agent's own progress flags do not converge.**

| Claim | Result | Confidence |
|---|---|---|
| The Agent API can be driven headlessly (no Battle.net login, no Battle.net app) from inside the Wine prefix | **Yes** — token obtained from an in-prefix `cscript`, update POSTed, Agent kept alive by a 2 s poller | Verified (logs + HTTP responses) |
| The wowf build was updated 71542 → 71619 by the Agent | **Yes** — `.build.info` now 1.60.1.71619 with Build Key `2544a6cbf19971cf97258bcc87b3285c`; `Wow.exe` hash changed; `.idx` set re-numbered; `Data/data/data.047` grew by 365,752,569 bytes | Verified |
| The installed 71619 data is complete and matches the official 71619 CDN base | **Yes** — a fresh `forever-db export` from the install produced 1,165/1,165 tables with **0 row-count differences** against the CDN 71619 base export (1,997,473 rows on both sides) | Verified |
| `forever-db status` against the install | **Yes** — `up to date (1.60.1.71619)` | Verified |
| The Agent reports the download/patch as complete (`download_complete=true`, `patch_application_complete=true`) | **No** — both stay `false`, `update_progress` 0, while `OP_UPDATE for 'wowf'` is reported "completed" ~15 s after it starts, with warnings about the `bdko` dependency | Verified (Agent logs + `/game/wowf`) |
| A new 71619 `DBCache.bin` is produced by this spike | **No / not expected** — the existing 71542 DBCache is untouched (`5408a3ff…`). A DBCache needs a game-server login (owner-side, out of scope) | Verified (file hash unchanged); the "not expected" part is per the task brief, not measured |

**Interpretation (inference, clearly labelled):** the data write finished during the first `OP_UPDATE` (that is when `data.047` reached its final size and the index set was re-numbered), but the Agent's completion bookkeeping never flipped the flags, and every later `POST /update` was rejected/duplicated as a no-op. The install on disk is a coherent, fully-exported 71619 base; the Agent's state machine is the thing that is stuck, not the files. This distinction matters: "Agent says complete" and "files are complete" are different claims, and only the second is verified here.

**Residual risk:** the install is verified as a *base* export (`dbcache_status=build_mismatch` in the export `_meta`). The client-side hotfix/DBCache layer is not refreshed by this spike (out of scope per the brief). Whether the game client will behave normally with a stale/absent 71619 DBCache was **not** tested — launching the game is out of scope for this spike.

---

## 2. What exists today (pre-mutation baseline, recorded before any change)

| Item | Value |
|---|---|
| Prefix | `/home/ian/Games/battlenet` (the card said `/home/ian/Games/bnet`; that path does not exist — `bnet2` is an empty prefix) |
| Wine | wine-10.0 (Ubuntu 10.0~repack), `WINE_SIMULATE_WRITECOPY=1`, `ShowCrashDialog=0` already set in the prefix |
| Install | `.../World of Warcraft`, `_forever_`, build **1.60.1.71542**, Build Key `8974db196b2e67b4609f41ce1a88f552`, CDN Key `923911cd4be5bfb5bda70fb7d1faef6d` |
| `.build.info` sha256 (pre) | `5ffa7c246ef42f89496acf8200c51231f2ae7973e4a503695b6129778c582bd6` |
| `.product.db` sha256 (pre) | `bdb6371395d6bc50f9082f6379315c1860bf2b1cdb8352f60e19ce894028ab76` |
| Agent | `C:\ProgramData\Battle.net\Agent\Agent.exe`, version **2.42.2.9922**, key `808c9bfbd04069f2e6d933cd01d21dfd`, port **43563** (from `Agent.dat`; the wiki default 1120 was not in use) |
| 71542 DBCache | `_forever_/Cache/ADB/enUS/DBCache.bin`, sha256 `5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf` — **preserved, not modified** |
| Install size | `Data` 48 GB, `_forever_` 570 MB, 2,555 files |
| Free disk | 256 GB at start (207 GB after the 49 GB backup) |

**Safety snapshot taken before mutating** (09:30 EST, before the first `POST /update`): full copy of the install to `/home/ian/notthott-backups/wowf-71542-pre-agent-update-20261223T0930/install/` (49 GB, reflink where supported) plus `.build.info` and `.product.db` at the top of that directory. The backup's `.build.info` sha equals the pre-mutation sha above, confirming the copy predates the change.

**Walkback (recorded before mutating, as required):**
1. Preferred: the Agent's own repair/downgrade path — `POST /repair/wowf` (attempted mid-spike; returned **405**, so this path is *not* proven available in this build).
2. Deterministic walkback: restore the pre-mutation copy — replace the install contents with `/home/ian/notthott-backups/wowf-71542-pre-agent-update-20261223T0930/install/` and restore `.build.info`/`.product.db` from the same directory. The backup includes `Data` (48 GB), `_forever_` (570 MB) and the root files, so this is a complete restore, not a partial one.
3. `71542` is no longer listed by `us.version.battle.net/v2/products/wowf/versions` (only 71619 is), so "re-run the update at the 71542 config" is **not** a reliable walkback; the file-level restore is the one that works. (Verified against the versions endpoint per the earlier re-pin assessment.)

---

## 3. Method actually used (and what failed)

The card's method was close but several specifics were wrong for this build; the working path is below. Everything here ran with `WINEPREFIX=/home/ian/Games/battlenet`, `DISPLAY=:99` (Xvfb, not gamescope — Xvfb worked and is what the logs reflect), and a 2-second polling helper.

1. **Xvfb** — `Xvfb :99 -screen 0 1280x720x24 -nolisten tcp`. Verified with `xdpyinfo`. (No display at all was not tried; the card said Xvfb and gamescope were candidates. Xvfb is the one that worked here.)
2. **Agent standalone** — `wine 'C:\ProgramData\Battle.net\Agent\Agent.exe' --internalclienttools --autoclosedelay=600000 --skipupdate`.
   - `--autoclosedelay` was **required**: without it the Agent logged `No Connected Clients detected: Initiating Shutdown Timer` / `Shutting Down` and exited ~10–22 s after start. With 600000 ms it stayed up for the whole spike.
   - `--skipupdate` avoided the Agent trying to self-update its own helper during the test.
   - It listened on **127.0.0.1:43563** (the port in `Agent.dat`), not 1120.
3. **Token — in-prefix `cscript`, not host-side.** Host-side `curl` to `/agent` returned **401** (as the card predicted). An in-prefix `wine cscript //nologo helper.js` with `User-Agent: phoenix-agent/1.0` returned **200** with an `authorization` value.
   - The auth header is the **raw token**, i.e. `Authorization: <token>` — **not** `Bearer <token>` (Bearer gave 401; raw gave 200 on `/game/wowf`).
   - The token **rotates on every `/agent` call**; a token captured once is rejected by later requests (401). The poller therefore re-reads `/agent` every 2 s and uses the fresh token.
   - The 5 authorization callbacks accept an in-prefix Windows process (cscript); a host Linux process is rejected. This is why the helper must run under `wine`, not from the shell.
4. **Endpoint shape (two corrections to the card):**
   - `POST /update/<uid>` returns **405 Method Not Allowed**. The working call is **`POST /update`** with a JSON body `{"uid":"wowf","priority":{"insert_at_head":true,"value":699}}`, returning `200 {"response_uri":"/update/wowf","result_uri":"/game/wowf"}`.
   - The product uid is **`wowf`**, not `wow_forever`. `/game/wow_forever` returns 404; `/game/wowf` returns the product (local 71542 → target 71619, `current_version` 71619).
   - `POST /install/<uid>` and `/repair/<uid>` also return **405**; `/install` (no uid) returns 201 with a form, `/install` with a body returns 400 error 2310.
5. **Missing dependency `bdko` (found by failure, not by reading docs).** The wowf update's `component_dependencies` includes `bdko`, but `C:\ProgramData\Battle.net\bdko` did not exist (the real files were under `...\bdk/.battle.net/bdko`). Every wowf `OP_UPDATE` terminated with `Attempting to change OpState (1004) for 'bdko' after OP_UPDATE has terminated. Requested State = 1000/1003`.
   - Fixed through the same Agent API, still no login: `POST /install` with `{"uid":"bdko","instructions_product":"NGDP","instructions_patch_url":"http://us.patch.battle.net:1119/bdko"}` → **201** with a form (`game_dir` dirname `bdk`, `required_space` 170,000,000); then `POST /install/bdko` with `{"game_dir":"C:\\ProgramData\\Battle.net\\bdk","language":["enUS"],"selected_locale":"enUS","selected_asset_locale":"enUS","finalized":true,"shortcut":"none","account_country":"USA","geo_ip_country":"US"}` → **200** (`/game/bdko`). After that `/game/bdko` reports installed, "Battle.net Development Kit 1.6.1", playable.
   - The bdko `OP_UPDATE` then returned immediately (0.04 s, no-op) — so bdko was already satisfied for the update's purposes.
6. **Update + poll.** After the bdko fix, `POST /update` (uid wowf) was accepted. The first `OP_UPDATE` (14:30:11→14:30:47, 36 s) performed the actual write: `Wow.exe` swapped, `.build.info`/`.product.db` rewritten, `.idx` set re-numbered, `data.047` grown to its final size. Later `POST /update` calls were answered `200` with `response_uri` but the ops log showed `Duplicate POST /update completed in 0.2100 ms` / immediate `OP_UPDATE ... completed` (0.04–15 s) — i.e. no further work.
7. **Keeping the client alive.** The poller must poll at least every 2 s (the card's note is correct). A poller that dies lets the Agent auto-shutdown after the `--autoclosedelay` only if that is short; with 600000 ms it lingers, but the update still needs the client connected to be driven. The working poller re-reads `/agent` and `/game/wowf` every 2 s and logs on change.

### Environment/tooling findings that cost time (worth recording for the next run)

These are properties of the headless Wine + cscript stack, not of the Agent:

- This `cscript` is **JScript with no `JSON` object** (`typeof JSON === "undefined"`), no `JSON.parse`/`JSON.stringify`, no `Date.now()` (calls throw "Object doesn't support this property or method"), no `print` (only `WScript.Echo`), and `WScript.Arguments` must be read with `.Item(i)` (`args[0]` is `undefined`). A minimal recursive-descent JSON parser and index-based field extraction were written for the helper.
- `WScript.Shell.Exec(...)` in an early helper version threw and silently aborted the script; the first debug attempts produced empty output because of that plus the missing `print`.

---

## 4. Evidence (counts, hashes, URLs, verified vs inferred)

### 4.1 Agent-side observations

| Observation | Value | Source | Confidence |
|---|---|---|---|
| Agent version / port / pid | 2.42.2.9922 / 43563 / 292 (Windows pid) | `/agent` response; `Agent.dat`; `Agent-*.log` | Verified |
| `/agent` from host | 401 | `curl` | Verified |
| `/agent` from in-prefix cscript | 200, `authorization=<digits>`, `session=11642597602587018256` (example), `region=us`, `type=retail` | `cscript` helper log | Verified |
| `/game/wowf` before | local 1.60.1.71542, current 71619, playable false, `update_progress` 1, dl/patch true (stale) | `/game/wowf` | Verified |
| `/game/wowf` after | local 1.60.1.71619, current 71619, playable true, `update_progress` 0, dl **false**, patch **false**, `active_config_key` 2544a6cb… | `/game/wowf` dump | Verified |
| `POST /update/wowf` | 405 | HTTP | Verified |
| `POST /update` (body uid=wowf) | 200 `{"response_uri":"/update/wowf","result_uri":"/game/wowf"}` | HTTP | Verified |
| `POST /update` duplicate | 200 but `Duplicate POST /update completed in 0.2100 ms` | Agent log | Verified |
| `OP_UPDATE for 'wowf'` first run | 14:30:11.0689 queued → 14:30:47.0707 finished (36.0 s), "completed" | Operations log | Verified |
| `OP_UPDATE for 'wowf'` later runs | start → finish 14–15 s, same "completed", with bdko OpState warnings | Operations log | Verified |
| bdko dependency error | `Attempting to change OpState (1004) for 'bdko' after OP_UPDATE has terminated. Requested State = 1000/1003` | Operations log | Verified |
| `/game/bdko` before | 404 | HTTP | Verified |
| `/game/bdko` after install | 200, "Battle.net Development Kit 1.6.1", playable | `/game/bdko` | Verified |
| `/install` bdko form | 201, `game_dir.dirname=bdk`, `required_space=170000000`, `finalized=false` | HTTP body | Verified |
| `/install/bdko` finalize | 200 `/game/bdko` | HTTP | Verified |
| Agent log: no-client shutdown | `No Connected Clients detected: Initiating Shutdown Timer` → `Shutting Down` ~10–22 s | Agent log | Verified |

### 4.2 On-disk change (install)

| Path / item | Before (71542) | After (71619) | Note |
|---|---|---|---|
| `.build.info` sha256 | `5ffa7c246ef42f89496acf8200c51231f2ae7973e4a503695b6129778c582bd6` | `68cb4b6d8cdfd6627e8ac497843f97797b456ca4e9e31e1117fe5ae89b38e01d` | Version field 1.60.1.71542 → 1.60.1.71619; Build Key 8974db19… → 2544a6cb…; CDN Key 923911cd… → 3a7c581f9d4f0c94f5a827e378f3dfc1 (matches the 71619 CDNConfig recorded in the earlier re-pin assessment) |
| `_forever_/Wow.exe` sha256 | `65d972641a7705338dd034834d046c73e25d0b38113472ad6cac7e03feaed130` | `5cda28855d7bed2f5668f3b40e2c201aa4a725b764b2f3f16189a2316c9fcb59` | Binary replaced |
| `Data/data` entry count | 65 | 69 | Two entries added |
| `Data/data/data.047` | 271,984,030 B | 637,736,599 B | **+365,752,569 B**; mtime 2026-12-23 09:30:46 EST (the first OP's write) |
| `Data/data/*.idx` | 16 files, ids …25/…29/…23/…2a/…28/…25/…23/…26/…23/…26/…27/…25/…25/…26/…25/…27 | 18 idx files, ids re-numbered (…27/…2b/…24/…2c/…2d/…2a/…27/…25/…28/…25/…28/…29/…2a/…26/…27/…28/…26/…28) | Index set re-generated; old ids removed |
| `_forever_/Cache/ADB/enUS/DBCache.bin` | sha256 `5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf` | **unchanged (same sha)** | Per the brief: not to be deleted/overwritten; no new DBCache expected |

### 4.3 Export verification (install → SQLite)

- Command: `forever-db export --dir "<install>" --out /home/ian/notthott-data/agent-verify-71619-20261223T1440` (fresh namespace; nothing written to git).
- Result: `wowf-1.60.1.71619.sqlite`, **147,992,576 B**, **1,165 tables**, `tables_failed=0`, `_meta`: `build_version=1.60.1.71619`, `build_key=2544a6cbf19971cf97258bcc87b3285c`, `source=local`, `dbcache_status=build_mismatch`, `exported_at=2026-12-23T14:39:17Z`.
- Comparison vs the CDN 71619 base export (`/home/ian/notthott-data/repin-71619/base/wowf-1.60.1.71619-cdn.sqlite`, 147,988,480 B, 1,165 tables): **0 tables with differing row counts**, identical total rows **1,997,473** on both sides.
- `forever-db status --dir "<install>" --out <export dir>` → **`up to date (1.60.1.71619)`**.

**Reading:** the installed client's CASC content exports to a table-for-table match with the official 71619 CDN base. The build update is complete at the base-data level; the Agent's `download_complete=false` flag does not reflect the files on disk.

**Inference (labelled):** the first `OP_UPDATE` wrote all data (that is when `data.047` reached its final size and the idx set was replaced), and the later OPs were duplicate/no-op completions. The exact internal reason the flags never flipped was not determined; the repeated `bdko` OpState warnings are the only error text in the log, and bdko was missing before the `/install` fix.

---

## 5. ToS / risk note (recorded once, not re-argued)

Driving the Agent with third-party helpers is client automation that Blizzard's terms do not authorize. This is the same risk family as the recorded owner client-tooling acceptance; it is noted here once for the record and not re-litigated. The spike was run on a private prefix with no account sign-in and no network authentication beyond the local Agent API.

---

## 6. Fallbacks (not attempted; recorded as the next step if the Agent route must be replaced)

The card's fallbacks were not needed for the build update and were **not** run:

- **(a) openbnet** (GloriousEggroll, Rust) — license to be verified before running; never vendored. Not attempted.
- **(b) own TACT updater** per wowdev.wiki/TACT + NGDP (C-key/E-key, encoding table, ZBSDIFF1 patch) — last resort, scoped separately. Not attempted.

Neither was needed to prove the unattended build update, and neither should be introduced into the AGPL toolkit without a separate license/attribution review (the DroidDeck recipe is GPL-3.0 and was used as a method reference only; no code was copied).

---

## 7. Out of scope (this spike explicitly does not do)

- Producing a new 71619 `DBCache.bin` (requires a game-server login — owner-side, out of scope).
- Exporting to any pinned name; the 71542 pin files are read-only and untouched. Any export goes to a new namespace under `/home/ian/notthott-data/`, never into git.
- Launching the game / verifying playability in-client, or the world layer (map/NPC/spawn data) — the export comparison is DB2-table-only, consistent with the repo's counts-only rule for the world layer.
- The openbnet and TACT fallbacks, and any re-pin of the site's data namespace to a 71619 source (that is a separate gated decision; see the earlier re-pin assessment).
- Modifying the 71542 DBCache or the 71542 backup.

---

## 8. Open decisions (owner)

1. **Accept the install as 71619-base-complete** given that the export matches the CDN 71619 base exactly, while the Agent's `download_complete`/`patch_application_complete` flags stay false? If yes, the residual work is flag/state reconciliation, not more downloading.
2. **Is a clean Agent-reported completion required** for the automation to be considered "proven", or is file-level verification sufficient for this spike? If clean reporting is required, the next experiment is to keep the *same* cscript process that issued `POST /update` polling (the first attempts used a separate poller, and the stale-token problem prevented a single-process status/poll loop from working cleanly).
3. **Whether to pursue a fresh DBCache** for 71619 (owner-side, game-server login) before serving 71619 data, given the export is `dbcache_status=build_mismatch`.
4. **Whether to re-pin the data namespace** to an install-derived 71619 export or keep the CDN/DBCache-sourced exports, and under what gate (this is the earlier re-pin decision, not this spike's to make).

---

## 9. Smallest first slice (what one card could deliver as a proof)

**Slice 1 — prove file-level 71619 completeness and make the Agent state catch up or be explicitly declared stale.**
- Card: "Reconcile Agent 71619 update state with verified files."
- Acceptance: (a) `forever-db export` from the install equals the CDN 71619 base on 1,165/1,165 tables (already demonstrated here — reuse as the baseline); (b) one more attempt at a *single-process* driver that POSTs `/update` and polls with a fresh token every 2 s, logging whether `download_complete && patch_application_complete` ever becomes true; (c) if it never does, record the Agent's state as stale with the exact log lines and keep the file-level verification as the acceptance signal.
- This is small because the hard part (unattended build update without login) is already proven; the slice is about closing the reporting gap or formally accepting it.

---

## 10. Reproduction (working recipe)

Environment: `WINEPREFIX=/home/ian/Games/battlenet`, `DISPLAY=:99` (Xvfb), wine-10.0.

```bash
# 1. display + Agent (stay alive: --autoclosedelay is required, else it exits ~10 s idle)
Xvfb :99 -screen 0 1280x720x24 -nolisten tcp &
WINEPREFIX=/home/ian/Games/battlenet DISPLAY=:99 WINEDEBUG=-all \
  wine 'C:\ProgramData\Battle.net\Agent\Agent.exe' --internalclienttools --autoclosedelay=600000 --skipupdate
# port: cat "$WINEPREFIX/drive_c/ProgramData/Battle.net/Agent/Agent.dat"   # -> 43563 here

# 2. token + update, from INSIDE the prefix (host-side gets 401).
#    Auth header is the RAW token (no "Bearer"); token rotates per /agent call.
wine cscript //nologo agent_helper.js update Z:\tmp\agent.log wowf
#    POST /update  body {"uid":"wowf","priority":{"insert_at_head":true,"value":699}}
#    (NOT /update/wowf -> 405; uid is "wowf", not "wow_forever")

# 3. poller: every 2 s, GET /agent (fresh token) + GET /game/wowf, log changes, exit on complete.
wine cscript //nologo poller.js
```

Working helper requirements (JScript/cscript constraints): no `JSON` object (write a parser or use index extraction), no `Date.now()` (use `new Date().getTime()`), no `print` (use `WScript.Echo`), `WScript.Arguments.Item(i)` for args, and write-through logging or rely on stdout redirection (the `Scripting.FileSystemObject` handle did not flush in this setup).

If `POST /update` for wowf terminates with `bdko` OpState warnings and `/game/bdko` is 404, install the dependency first (§3.5) — that was the difference between a no-op OP and the run that wrote the data.

---

## 11. Artifacts and paths

| Path | What | Note |
|---|---|---|
| `/home/ian/notthott-backups/wowf-71542-pre-agent-update-20261223T0930/` | Full pre-mutation copy of the install (49 GB) + `.build.info`/`.product.db` | Walkback; read-only in practice |
| `/home/ian/notthott-data/agent-verify-71619-20261223T1440/` | 71619 export read back from the install (`wowf-1.60.1.71619.sqlite`, 147,992,576 B, 1,165 tables) | New namespace, outside git |
| `/home/ian/notthott-data/repin-71619/base/` | CDN 71619 base export used for the diff (earlier card) | Reference for the comparison |
| Install | `.../World of Warcraft` now 1.60.1.71619 | Updated in place; 71542 DBCache preserved |
| Helper scripts used | `/tmp/agent_run.js`, `/tmp/poller2.js`, `/tmp/start_update.js`, `/tmp/query.js`, `/tmp/dump.js` | Ephemeral; the working logic is reproduced in §10 |

*End of spike doc.*