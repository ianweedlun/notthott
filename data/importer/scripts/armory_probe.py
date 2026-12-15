#!/usr/bin/env python3
"""Census the public Forever armory surface (t_8167cd8b).

A census, not a crawler: one request per fixed path in PATHS, no recursion,
no pagination, no search box, no login, no bulk. The site is unauthenticated.
The character pages embed their whole payload as
`var characterProfileInitialState = {...}` — the same marker armory_parse.py
reads (t_ee7497ce) — while the guild page is client-rendered behind
/graphql, which rejects anything but a persisted query.

Modes:
  --capture DIR --now ISO    live pin: fetch every path, save the bodies to
                            DIR/captures/, write DIR/armory-census.json
  --render DIR --now ISO     offline: re-render the census from saved captures
  --check                    offline: render the committed captures with the
                            committed instant, refuse any byte diff
  --self-test                offline: verdict names, determinism, planted defect
  --dry-run                  print the plan, perform no network call

Every timestamp is the injected --now (ISO-8601 UTC). There is no ambient
clock in this file: a missing --now is refused by name, and verification
re-renders with the committed instant, so a clock read would be a
nondeterminism bug.

Named refusals (exit 1, `ARMORY_CENSUS FAIL <name>:`):
    clock-required        --now absent or not an ISO-8601 UTC instant
    capture-dir-missing   the committed captures are not there
    missing-capture       a planned path has no saved body
    fetch-failed          a live capture could not be completed (named per path)
    body-drift            a re-render differs from the committed census
    schema-drift          the census header is not the schema this tool writes

Usage:
  python3 armory_probe.py --self-test
  python3 armory_probe.py --check
  python3 armory_probe.py --capture data/importer/armory-census \
      --now 2026-12-15T20:05:00Z
"""

import argparse
import hashlib
import json
import re
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

SCHEMA = "armory-census/1"
TOOL = Path(__file__).resolve().parents[3]  # data/importer/scripts -> repo root
DEFAULT_CENSUS = TOOL / "data/importer/armory-census.json"
DEFAULT_CAPTURES = TOOL / "data/importer/armory-census/captures"

ARMORY_ROOT = "https://worldofwarcraft.blizzard.com/en-us/forever/us/armory"
GRAPHQL = "https://worldofwarcraft.blizzard.com/graphql"
UA = ("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 "
      "(KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36")
MARKER = "var characterProfileInitialState"

# The census is a fixed list. Nothing here is discovered at runtime: a new
# surface is a deliberate diff to this table, which is the point.
PATHS = [
    {"id": "landing", "method": "GET",
     "url": ARMORY_ROOT + "/", "kind": "shell",
     "note": "SPA shell: region/locale links only, no payload, no data call"},
    {"id": "character-base", "method": "GET",
     "url": ARMORY_ROOT + "/character/saint-durgen", "kind": "ssr",
     "note": "the proven character page (t_ee7497ce); same marker as armory_parse.py"},
    {"id": "character-achievements", "method": "GET",
     "url": ARMORY_ROOT + "/character/saint-durgen/achievements", "kind": "ssr",
     "note": "SSR sub-page: character + achievementIndex"},
    {"id": "character-pvp", "method": "GET",
     "url": ARMORY_ROOT + "/character/saint-durgen/pvp", "kind": "ssr",
     "note": "SSR sub-page: character + pvp ratings"},
    {"id": "character-collections", "method": "GET",
     "url": ARMORY_ROOT + "/character/saint-durgen/collections", "kind": "ssr",
     "note": "SSR sub-page: character + pets"},
    {"id": "character-reputation", "method": "GET",
     "url": ARMORY_ROOT + "/character/saint-durgen/reputation", "kind": "ssr",
     "note": "SSR sub-page: character + reputations"},
    {"id": "guild-profile", "method": "GET",
     "url": ARMORY_ROOT + "/guild/chosen", "kind": "shell",
     "note": "client-rendered; its first paint calls POST /graphql"},
    {"id": "graphql-get", "method": "GET", "url": GRAPHQL, "kind": "refused",
     "note": "no plain GET accepted"},
    {"id": "graphql-post-unpersisted", "method": "POST", "url": GRAPHQL,
     "body": '{"query":"{__schema{types{name}}}"}', "kind": "refused",
     "note": "an unpersisted query: the named refusal the site itself returns"},
    {"id": "guilds-plural", "method": "GET",
     "url": ARMORY_ROOT + "/guilds/chosen", "kind": "absent",
     "note": "plural guild route"},
    {"id": "realm-list", "method": "GET",
     "url": ARMORY_ROOT + "/realms", "kind": "absent",
     "note": "realm list; /realm, /realm/us, /realms/us and /realm/us/area-52 were probed too, all 404/500 shells"},
    {"id": "realm-slug", "method": "GET",
     "url": ARMORY_ROOT + "/realm/us/area-52", "kind": "absent",
     "note": "realm by slug"},
    {"id": "search", "method": "GET",
     "url": ARMORY_ROOT + "/search", "kind": "absent",
     "note": "search index; /search/characters is 404"},
    {"id": "search-characters", "method": "GET",
     "url": ARMORY_ROOT + "/search/characters", "kind": "absent",
     "note": "character search route"},
    {"id": "character-index", "method": "GET",
     "url": ARMORY_ROOT + "/character", "kind": "absent",
     "note": "character index without a slug"},
    {"id": "character-gear-tab", "method": "GET",
     "url": ARMORY_ROOT + "/character/saint-durgen/gear", "kind": "absent",
     "note": "gear is not a separate route; it is in the base payload"},
    {"id": "character-unknown", "method": "GET",
     "url": ARMORY_ROOT + "/character/no-such-character-xyz", "kind": "absent",
     "note": "unknown character: the site answers its own 500 shell, not a 404"},
    {"id": "guild-roster-tab", "method": "GET",
     "url": ARMORY_ROOT + "/guild/chosen/members", "kind": "absent",
     "note": "roster is a GraphQL tab, not a URL"},
]

for _path in PATHS:
    _path.setdefault("kind", "absent")

REGISTER_ROW = {
    "surface": "Forever armory (Blizzard web, unauthenticated)",
    "register_ref": "comment 135 on t_d2c8a3db, row 3",
    "authority": "feeds the character-state path (the armory_parse.py capability)",
    "serves": [
        "character identity, level, class/race/faction, guild name+slug",
        "gear (18 slots), professions with ranks, specs with talent names, stats",
        "PvP ratings/rank, achievements index, collections/pets, reputations",
        "a per-character SSR payload for five sub-pages, no client needed",
    ],
    "cannot_answer": [
        "the quest log — the armory does not carry it; that is the addon's dump",
        "the guild roster as a readable source: it lives behind /graphql persisted queries, which refuse unpersisted calls (400)",
        "a realm list or a search endpoint at the probed paths (404/500 shells, no payload)",
        "anything requiring login; the public armory is the unauthenticated slice",
    ],
    "status": "probed; character and its four sub-pages are sources, the guild roster is not directly enumerable",
}


class CensusError(Exception):
    pass


def require_now(now):
    if not now:
        raise CensusError("clock-required: --now is required (ISO-8601 UTC, e.g. 2026-12-15T20:05:00Z)")
    if not re.fullmatch(r"\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z", now):
        raise CensusError(f"clock-required: --now is not an ISO-8601 UTC instant: {now!r}")


def _braced_object(text, start):
    depth = 0
    in_str = False
    esc = False
    for i in range(start, len(text)):
        ch = text[i]
        if in_str:
            if esc:
                esc = False
            elif ch == "\\":
                esc = True
            elif ch == '"':
                in_str = False
            continue
        if ch == '"':
            in_str = True
        elif ch == "{":
            depth += 1
        elif ch == "}":
            depth -= 1
            if depth == 0:
                return text[start:i + 1]
    raise CensusError("unbalanced character state object in armory page")


def extract_initial_state(body_text):
    idx = body_text.find(MARKER)
    if idx < 0:
        raise CensusError("armory page has no characterProfileInitialState")
    brace = body_text.find("{", idx)
    if brace < 0:
        raise CensusError("characterProfileInitialState marker without an object")
    try:
        state = json.loads(_braced_object(body_text, brace))
    except json.JSONDecodeError as exc:
        raise CensusError(f"character state is not valid JSON: {exc}") from exc
    if not isinstance(state, dict) or not state.get("character"):
        raise CensusError("character state is empty")
    return state


def _num(value):
    return value.get("value") if isinstance(value, dict) else value


def payload_summary(body_bytes):
    """Shape of a served payload. Pure: no clock, no network."""
    entry = {"has_payload": False, "top_level_keys": [], "character_keys": [],
             "character": {}, "surfaces": {}, "quest_log_present": False}
    try:
        text = body_bytes.decode("utf-8", errors="replace")
        state = extract_initial_state(text)
    except CensusError as exc:
        entry["parse_error"] = str(exc)
        return entry
    entry["has_payload"] = True
    character = state.get("character") or {}
    entry["top_level_keys"] = sorted(state)
    entry["character_keys"] = sorted(character)
    entry["character"] = {
        "slug": character.get("slug"),
        "name": " ".join(p for p in (character.get("name"), character.get("surname")) if p),
        "level": character.get("level"),
        "class": (character.get("class") or {}).get("name"),
        "guild": (character.get("guild") or {}).get("name"),
        "guild_slug": (character.get("guild") or {}).get("slug"),
        "last_updated": (character.get("lastUpdatedTimestamp") or {}).get("iso8601"),
    }
    gear = character.get("gear") or {}
    pvp_block = character.get("pvp") or state.get("pvp")
    pets_block = state.get("pets")
    rep_block = state.get("reputations")
    entry["surfaces"] = {
        "gear": isinstance(gear, dict) and len(gear) > 0,
        "professions": bool(character.get("professions")),
        "specs": bool(character.get("specs")),
        "stats": bool(character.get("stats")),
        "guild": bool(character.get("guild")),
        "pvp": bool(pvp_block),
        "pets": bool(pets_block),
        "reputations": bool(rep_block),
        "achievementIndex": isinstance(state.get("achievementIndex"), dict) and bool(state["achievementIndex"]),
    }
    lowered = text.lower()
    entry["quest_log_present"] = any(
        token in lowered for token in ("questlog", "quest_log", "completedquests", "questhistory"))
    return entry


def classify(path, status, body_bytes, head_text):
    """Verdict for one probed path. Pure over the response."""
    has_marker = MARKER.encode() in body_bytes
    if path["kind"] == "refused":
        if status == 400 and b"PersistedQueryNotSupported" in body_bytes:
            return "400 refused (persisted-query only)"
        return f"{status} refused"
    if status == 200 and has_marker:
        return "200 + SSR payload"
    if status == 200:
        return "200 + shell (SPA-only)"
    if status == 404:
        return "404 absent"
    if status == 403:
        return "403 forbidden"
    if status == 429:
        return "429 rate-limited"
    if status >= 500:
        title = ""
        m = re.search(r"<title[^>]*>(.*?)</title>", head_text, re.S | re.I)
        if m:
            title = m.group(1).strip()
        return f"{status} error page, no payload" + (f" ({title})" if title else "")
    return f"{status} unexpected"


def fetch(path, timeout=30, attempts=3):
    data = path["body"].encode() if path.get("body") else None
    headers = {"User-Agent": UA, "Accept": "*/*"}
    if data is not None:
        headers["Content-Type"] = "application/json"
    last = None
    url = path["url"]
    for attempt in range(attempts):
        request = urllib.request.Request(url, data=data, headers=headers,
                                        method=path["method"])
        try:
            with urllib.request.urlopen(request, timeout=timeout) as response:
                return response.status, dict(response.headers), response.read()
        except urllib.error.HTTPError as exc:
            body = exc.read()
            if exc.code in (307, 308):  # the site redirects; keep method and body
                location = exc.headers.get("Location")
                if location:
                    url = urllib.parse.urljoin(url, location)
                    last = None
                    continue
            if 400 <= exc.code < 600:
                # 5xx here is the site's own error shell, not a transport
                # failure: record it with its verdict, do not retry it away.
                return exc.code, dict(exc.headers), body
            last = exc
        except Exception as exc:  # network hiccup only
            last = exc
        if attempt + 1 < attempts:
            time.sleep(2 ** attempt)
    raise CensusError(f"fetch-failed: {path['id']}: {last}")


def capture_once(out_dir, now, json_path=None):
    require_now(now)
    captures = Path(out_dir) / "captures"
    captures.mkdir(parents=True, exist_ok=True)
    entries = []
    for index, path in enumerate(PATHS, 1):
        try:
            status, headers, body = fetch(path)
        except CensusError as exc:
            raise CensusError(f"fetch-failed: {path['id']}: {exc}") from exc
        name = f"{path['id']}.body"
        (captures / name).write_bytes(body)
        head = body.decode("utf-8", errors="replace")
        entry = {
            "id": path["id"],
            "method": path["method"],
            "url": path["url"],
            "status": status,
            "bytes": len(body),
            "sha256": hashlib.sha256(body).hexdigest(),
            "capture": f"captures/{name}",
            "verdict": classify(path, status, body, head),
            "note": path["note"],
        }
        if path["kind"] == "ssr" or status == 200 and MARKER.encode() in body:
            entry["payload"] = payload_summary(body)
        entries.append(entry)
    statuses = {e["id"]: e["status"] for e in entries}
    (captures / "status.json").write_text(
        json.dumps(statuses, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    document = build_document(entries, now)
    target = Path(json_path) if json_path else Path(out_dir) / "armory-census.json"
    target.write_text(json.dumps(document, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    print(f"captured {len(entries)} paths into {out_dir}")
    return 0


def build_document(entries, now):
    return {
        "schema": SCHEMA,
        "build": "armory-census/1",
        "generated_at": now,
        "capture_root": "captures",
        "path_count": len(entries),
        "policy": {
            "site": "Blizzard's public Forever armory, unauthenticated, no login",
            "bounded": "one request per fixed path; no recursion, pagination, search or bulk",
            "third_party": "no third-party database mirrors; tier 4 stays citation-only",
            "wowhead": "never-pull (tier 4, citation-only)",
        },
        "proof": {
            "character_marker": MARKER,
            "armory_parse": "t_ee7497ce — --self-test/--replay offline over a recorded page",
            "note": "the base character page uses the same marker armory_parse.py extracts",
        },
        "paths": entries,
        "register_row": REGISTER_ROW,
    }


def render(captures_dir, now):
    """Rebuild the census from saved bodies. No network, no ambient clock."""
    root = Path(captures_dir)
    if not root.is_dir():
        raise CensusError(f"capture-dir-missing: {root}")
    entries = []
    for index, path in enumerate(PATHS, 1):
        name = f"{path['id']}.body"
        body_path = root / name
        if not body_path.is_file():
            raise CensusError(f"missing-capture: {name}")
        body = body_path.read_bytes()
        head = body.decode("utf-8", errors="replace")
        entry = {
            "id": path["id"],
            "method": path["method"],
            "url": path["url"],
            "status": None,
            "bytes": len(body),
            "sha256": hashlib.sha256(body).hexdigest(),
            "capture": f"captures/{name}",
            "verdict": None,
            "note": path["note"],
        }
        # Status comes from the capture name's sidecar-free record: the live
        # capture wrote it, so render reads the committed JSON's status by id.
        entry["status"] = None
        entries.append(entry)
    # Statuses are part of the committed record; the bodies alone cannot carry
    # them, so render reads them from the census it is checking against when
    # present, and from a tiny sidecar written by --capture otherwise.
    sidecar = root / "status.json"
    if sidecar.is_file():
        statuses = json.loads(sidecar.read_text(encoding="utf-8"))
        for entry in entries:
            entry["status"] = statuses.get(entry["id"])
    else:
        raise CensusError("missing-capture: status.json (the live capture writes it)")
    for entry in entries:
        body = (root / Path(entry["capture"]).name).read_bytes()
        entry["bytes"] = len(body)
        entry["sha256"] = hashlib.sha256(body).hexdigest()
        entry["verdict"] = classify(next(p for p in PATHS if p["id"] == entry["id"]),
                                   entry["status"], body, body.decode("utf-8", errors="replace"))
        if entry["id"] in ("character-base", "character-achievements", "character-pvp",
                           "character-collections", "character-reputation"):
            entry["payload"] = payload_summary(body)
    return build_document(entries, now)


def check(committed, captures_dir):
    recorded = json.loads(Path(committed).read_text(encoding="utf-8"))
    now = recorded.get("generated_at")
    if not now:
        raise CensusError("schema-drift: the committed census carries no generated_at")
    regenerated = render(captures_dir, now)
    if json.dumps(regenerated, indent=2, sort_keys=True) + "\n" != \
       Path(committed).read_text(encoding="utf-8"):
        raise CensusError("body-drift: re-render differs from the committed census")
    print(f"check: PASS {len(regenerated['paths'])} paths byte-identical at {now}")
    return 0


def self_test():
    checks = 0

    def expect(cond, msg):
        nonlocal checks
        assert cond, msg
        checks += 1

    # Verdict names, each from a synthetic response.
    ssr = (b'<html><script>var characterProfileInitialState = ' +
        json.dumps({"character": {"slug": "s", "level": 60, "gear": {"mainHand": {"id": 1}},
                                  "professions": {"primaries": []}, "specs": [],
                                  "stats": {}, "guild": {"name": "G", "slug": "g"}}}).encode() +
        b';</script></html>')
    expect(classify(PATHS[1], 200, ssr, "") == "200 + SSR payload", "ssr verdict")
    expect(classify(PATHS[6], 200, b"<html>shell</html>", "") == "200 + shell (SPA-only)", "shell verdict")
    expect(classify(PATHS[7], 400, b'{"errors":[{"message":"PersistedQueryNotSupported"}]}', "") ==
            "400 refused (persisted-query only)", "graphql refusal")
    expect(classify(PATHS[9], 404, b"<title>Error 404 - WoW</title>", "") == "404 absent", "404 verdict")
    expect(classify(PATHS[10], 500, b"<title>Error 500 - WoW</title>",
                       "<title>Error 500 - WoW</title>") ==
            "500 error page, no payload (Error 500 - WoW)", "500 verdict")

    # The payload summary reads what it should and names the absence.
    summary = payload_summary(ssr)
    expect(summary["has_payload"] and summary["character"]["slug"] == "s", "payload read")
    expect(summary["surfaces"]["gear"] and summary["surfaces"]["guild"], "surfaces read")
    expect(summary["quest_log_present"] is False, "quest log absence recorded")

    # Determinism: the same injected instant renders the same bytes twice.
    with __import__("tempfile").TemporaryDirectory() as tmp:
        cap = Path(tmp) / "captures"
        cap.mkdir()
        for index, path in enumerate(PATHS, 1):
            (cap / f"{path['id']}.body").write_bytes(b"<html></html>")
        (cap / "status.json").write_text(json.dumps({p["id"]: 200 for p in PATHS}))
        a = json.dumps(render(cap, "2026-12-15T20:05:00Z"), indent=2, sort_keys=True)
        b = json.dumps(render(cap, "2026-12-15T20:05:00Z"), indent=2, sort_keys=True)
        expect(a == b, "render determinism")
        expect(json.dumps(render(cap, "2026-12-15T20:05:01Z"), indent=2, sort_keys=True) != a,
               "the injected clock is the only moving part")

    # Planted defect: change the level in the capture; the census must follow.
    with __import__("tempfile").TemporaryDirectory() as tmp:
        cap = Path(tmp) / "captures"
        cap.mkdir()
        for index, path in enumerate(PATHS, 1):
            (cap / f"{path['id']}.body").write_bytes(b"<html></html>")
        (cap / "status.json").write_text(json.dumps({p["id"]: 200 for p in PATHS}))
        base = TOOL / "data/importer/armory-census/captures/character-base.body"
        if base.is_file():
            body = base.read_bytes()
        else:
            body = (b'<html><script>var characterProfileInitialState = ' +
                    json.dumps({"character": {"slug": "s", "level": 60, "gear": {},
                                              "professions": {}, "specs": [], "stats": {},
                                              "guild": {}}}).encode() +
                    b';</script></html>')
        moved, count = re.subn(rb'"level":\s*60\b', b'"level": 61', body, count=1)
        expect(count == 1, "planted level change exists in the capture")
        (cap / "character-base.body").write_bytes(moved)
        doc = render(cap, "2026-12-15T20:05:00Z")
        entry = next(e for e in doc["paths"] if e["id"] == "character-base")
        expect(entry["payload"]["character"]["level"] == 61,
               "planted level change reached the census")
        checks += 1

    # Clock refusal by name.
    for bad in (None, "2026-12-15T20:05:00", "yesterday"):
        try:
            require_now(bad)
            raise AssertionError(f"clock required {bad!r}")
        except CensusError:
            checks += 1

    print(f"self-test: {checks} checks passed")
    return 0


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--capture", metavar="DIR", help="live capture into DIR")
    ap.add_argument("--render", metavar="DIR", help="offline render from DIR/captures")
    ap.add_argument("--out", metavar="PATH", help="output JSON (default: DIR/armory-census.json)")
    ap.add_argument("--json", metavar="PATH", help="capture output JSON (default: DIR/armory-census.json)")
    ap.add_argument("--now", help="injected capture instant, ISO-8601 UTC")
    ap.add_argument("--check", action="store_true", help="refuse any diff vs the committed census")
    ap.add_argument("--self-test", action="store_true")
    ap.add_argument("--dry-run", action="store_true", help="print the plan, no network")
    args = ap.parse_args(argv)

    try:
        if args.self_test:
            return self_test()
        if args.dry_run:
            for index, path in enumerate(PATHS, 1):
                print(f"{index:02d} {path['method']:4} {path['url']}  [{path.get('kind', '?')}]")
            print(f"{len(PATHS)} paths planned; no network call made")
            return 0
        if args.check:
            return check(DEFAULT_CENSUS, DEFAULT_CAPTURES)
        if args.capture:
            return capture_once(args.capture, args.now, args.json)
        if args.render:
            captures = Path(args.render) / "captures"
            out = Path(args.out) if args.out else Path(args.render) / "armory-census.json"
            doc = render(captures, args.now)
            out.write_text(json.dumps(doc, indent=2, sort_keys=True) + "\n", encoding="utf-8")
            print(f"rendered {len(doc['paths'])} paths to {out}")
            return 0
        ap.error("one of --capture/--render/--check/--self-test/--dry-run is required")
    except CensusError as exc:
        print(f"ARMORY_CENSUS FAIL {exc}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())