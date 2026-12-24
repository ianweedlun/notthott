# WoW: Forever server emulation — research report (child deleg_93dba3f0, 2026-12-22)

Verdict: NOT nobody. Several public cores accept 1.60.x Forever builds; one public realm (EverDawn) advertises exactly our build 71542. But working = login/world-entry/vanilla-content layer on PINNED builds; no core names 71542 as target (newest core target: AscEmu 71346, TrinityCore/ForeverCore 70938, ForeverNXTCore 71139).

## Cores
- TrinityCore `forever` / ForeverCore (advocaite/Karrz1): 70938; 70888/70790 keep working. TC master + Forever branch, vanilla world converted from VMaNGOS. 70450 doc: "Login and entering the world … tested successfully … Full protocol compatibility is not verified."
- forever_docker (jibay442): 70450 only; "Another build will not connect".
- AscEmu: README 71346, site 71037. Unified build, ClientVersion in config. Forever ✔ auth/worldsocket/char enum/log-into-world; populated world (672 creatures / 1,809 objects / 358 quests / 539 vendors); roadmap: "Next come quests, gossip and the rest of the game."
- EmuForever (C#/.NET 10 on CypherCore): 1.60.1.x, 7 stars, 0 releases; self-reported ~95/80/85/70% "informal estimates, not tested".
- RustyCore forever: 70170 beta, "not playable yet".
- Realms: Hyjal (71139, beta), EverDawn (71542! beta, no core named).

## Blockers
- Build pinning: realm serves ONE exact gamebuild; bnetserver reads build_info at startup; per-build auth SQL needed; Network.SkipBuildAuthKeyCheck=1 everywhere ("no auth key known for 71037/70450"). Client needs portal hostname (trinity.actual.battle.net), hosts entry, server-trusted CA; launcher injects server key (client carries Blizzard keys). Client auto-updates via Battle.net → pinned realm breaks each new build.
- Opcodes: from 70425 shifted bit layout + surname + trailing byte in CMSG_PARTY_INVITE; CMSG_SEND_CONTACT_LIST is 5 bytes; 360 action-bar slots (16-bit index); 3 UnitData int32s after TaxiNodesID; gates `gamebuild >= 70291` / `>= 70425` in WorldSocket.cpp.
- Since 70790 Forever is its own CASC product `wowf` (_forever_) — extractors must target wowf.
- FOREVER IS NOT 1.12 PROTOCOL: it's the Midnight/retail-family client (interface 16001, WOW_PROJECT_CAMELOT), 1.12-era CONTENT/ruleset (vanilla world converted from VMaNGOS, cap 60). A 1.12 emulator cannot accept it; the work is modern-opcode porting.
- Auth: modern BNet stack (BGS/OAuth, SRP6a 2048-bit, PBKDF2-SHA512), not legacy 256-bit SRP.

## Modern-classic → legacy emulator via proxy
- HermesProxy (Xian55/noisiver): modern clients 1.14.0–1.14.2, 2.5.2–2.5.3, 3.4.3, 4.4.2 → legacy emulators 1.12.x/2.4.3/3.3.5a/4.3.4. 1.15.x NOT listed (open issues). NOT applicable to 1.60 (Forever is its own line).
- wow-patcher (wowemulation-dev): auth/patching half, verified 1.13–1.14, 2.5.x, 3.4.x, 4.4.x, Retail 12.x. Client code encrypted (Arxan); dump-text/dump-sections recover .text from a RUNNING client.
- tavern: BNet auth for retired builds ≤4.4, excludes current 1.15.x.

## Protocol/data mapping
- NO dedicated Forever opcode DB. Mapping scattered in: TC WorldSocket.cpp build gates, the 70450 doc, forever_docker patch set. TC ymir sniffer covers 12.x/1.15.x/3.4.3/5.5/3.80 but NOT 1.60.1. tiamat announced, repo empty.
- Adjacent Forever data projects: GrunzForever (build diffs 71037→71139; 323 DB2 tables/1.5M rows; 612 Lua API systems), iamcal/World-of-MapCraft/forever (CDN/cascette at 71346), MikeKovetsky/thalassian (text mining), ericosg/wow-forever-addons (platform/API research, WOW_PROJECT_CAMELOT/16001), KroolWorldForever (build history), QUI (Forever corpora 70790/70532), pd.zroot.it/forever (quest giver/hand-in changes per build), wowsims/forever (combat DB at 71542 + hotfixes to 19 Dec), Questie/QuestieDB (official Forever release, Interface 16001, built from Classic Era dataset ported to Forever maps).

## CRITICAL data-source fact (two independent projects)
Quest and gossip TEXT is NOT in the Forever client files — the server sends it; questcache.wdb dropped; captures are the ONLY record of Forever's wording. (forever-vo CLAUDE.md; zyaga collector docs.)

## Oracle value for our data project
An emulator is an oracle for THE CORE'S IMPLEMENTATION, not Blizzard's live server (VMaNGOS/AnoCore/Questie-provenance reconstruction). Useful as a controlled testbed: deterministic scenarios, reproducible logs, cheap hypothesis tests, second implementation to diff. CANNOT give live drop rates/spawn timing without differential validation against live/recorded play. Forever-specific rules (Legacy/Camping, realmless, 24h dungeon lockout) may not be modeled.

Provenance rule for any card: label every observation with build + core + commit + table/hotfix + emulator-vs-live/captured. Never present emulator output as Blizzard truth.

## ToS (factual)
Blizzard terms prohibit unauthorized servers and client redirection/emulation; private realms shut down before (Nostalrius 2016). Launcher CA/key injection is against terms regardless of monetization.

## Open decisions (owner)
1. Target build: 71542 (realm claim only) vs 71346/71139 (core-documented) vs 70938 (TC-documented).
2. Core: TC forever (best per-build docs) vs AscEmu (unified, 4 pipeline stages ✔ at 71346).
3. "Oracle" definition: behavioral equivalence to live vs reproducible testbed for a named mechanic.
4. Provenance policy when core tables derive from VMaNGOS/AnoCore/Questie.

## Smallest first slice (if ever funded)
One mechanic with a documented 1.12 analog (quest turn-in state machine / creature respawn) on TC 70938 or AscEmu 71346; scripted scenario; sniffer capture; diff vs live/recorded baseline; log build/core/commit per observation. One proof card.

Sources: ForeverSetup.md (Karrz1/ForeverCore), Classic70450.md (advocaite/TrinityCore), forever_docker patches README, AscEmu README + about.php, EmuForever, rustycore forever branch, everdawn.gg, hyjal.gg, realmpick.com, wow.bestgames.to, HermesProxy README (noisiver), SteveRedka/Hermes issues, wowemulation-dev/wow-patcher + tavern srp.md, forever-vo CLAUDE.md, zyaga collector docs, metammo.com patch notes, foreverdb.net, ascemu clientversions wiki. All read 2026-12-22; builds change every few days — re-verify before citing.
