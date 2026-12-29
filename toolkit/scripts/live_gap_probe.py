#!/usr/bin/env python3
"""Live cross-surface gap probe: nav kind x surface coverage matrix.
Read-only HTTP probes only; sample names/ids derived at runtime from the
probed site (no world-layer strings here). Rows: kinds the site's nav
claims. Columns: nav (<=2 clicks), search API, search-page tab, browse,
record, per-record API, media facets (icon/map/model/tooltip; evidence
only, markup searched after stripping script/style). ``reputation`` is
the collection view over factions (/reputation, /api/v1/reputation);
``faction`` checks the per-id surfaces. Exit 1 iff any MISSING.

Markers track the live Go markup:
- search_tab probes the /search page's kind filter (``?q=&kind=``) and
  accepts a row carrying ``data-notthott="<kind>:<id>"`` (tooltip-enabled
  kinds) or a row link at ``/<record-slug>/<id>`` (every kind).
- tooltip facet is the record hero card ``class="tooltip-hero"``.
- object media_map is kind-level: when the unfiltered /objects first page
  is spawn-less, spawned objects are sampled through the browse page's
  own Zone filter (``/objects?zone=<id>``) before the cell is judged.
- npc media_map and media_icon use the same kind-level fallback: curating
  the /npcs first page can move spawn-less, icon-less NPCs to the top, so
  a spawned NPC is sampled through ``/npcs?zone=<id>`` and an iconed NPC
  through the /npcs list's own icon tile (``/icons/...``) plus its
  ``/api/v1/npcs/{id}`` media before either cell is judged.
- search_api is judged against the live OpenAPI SearchHit.kind enum:
  a kind the contract does not declare for /api/v1/search is N-A, not
  MISSING (the HTML search kind filter for such kinds is still probed by
  search_tab).
"""
from __future__ import annotations
import argparse, html, json, re, sys, time
import urllib.error, urllib.parse, urllib.request
KINDS = {  # kind -> (browse slug, record slug, per-id API slug)
    "item": ("items", "items", "items"), "spell": ("spells", "spells", "spells"),
    "quest": ("quests", "quests", "quests"), "npc": ("npcs", "npcs", "npcs"),
    "object": ("objects", "objects", "objects"), "zone": ("zones", "zones", "zones"),
    "dungeon": ("dungeons", "dungeons", "dungeons"),
    "item_set": ("item-sets", "item-sets", "item-sets"),
    "faction": ("reputation", "factions", "factions"),
    "reputation": ("reputation", "factions", "reputation"),
    "vendor": ("vendors", "vendors", "vendors"),
    "trainer": ("trainers", "trainers", "trainers"),
}
SLUG2KIND = {}
for _k, (_b, _r, _a) in KINDS.items():
    SLUG2KIND.setdefault(_b, _k); SLUG2KIND.setdefault(_r, _k)
SLUG2KIND["reputation"] = "reputation"  # nav slug; faction is derived from /reputation links
SURFACES = ["nav", "search_api", "search_tab", "browse", "record", "record_api",
            "ask", "ask_not_found",
            "media_icon", "media_map", "media_model", "media_tooltip"]
LABELS = {"nav": "nav", "search_api": "srch-api", "search_tab": "srch-tab",
          "browse": "browse", "record": "record", "record_api": "rec-api",
          "ask": "ask", "ask_not_found": "ask-404",
          "media_icon": "m-icon", "media_map": "m-map", "media_model": "m-model",
          "media_tooltip": "m-tip"}
EXPECTED_FACETS = {"icon": {"item"}, "map": {"zone", "npc", "object"},
                   "model": {"item", "npc"}, "tooltip": {"item", "spell"}}
SEARCH_ALIAS = {"faction": "reputation", "reputation": "faction", "trainer": "npc"}
ASK_NOT_FOUND_QUERIES = {
    "item": ("what is the item level of ZzzMissingProbeItem?", None),
    "spell": ("what does ZzzMissingProbeSpell do?", None),
    "quest": ("quest ZzzMissingProbeQuest", None),
    "npc": ("npc ZzzMissingProbeNpc", None),
    "object": ("object ZzzMissingProbeObject", None),
    "zone": ("zone ZzzMissingProbeZone", None),
    "dungeon": ("what level should I be for ZzzMissingProbeDungeon?", "ZzzMissingProbeDungeon"),
    "item_set": ("set ZzzMissingProbeSet", None),
    "faction": ("faction ZzzMissingProbeFaction", None),
    "reputation": ("reputation ZzzMissingProbeRep", None),
    "vendor": ("who sells ZzzMissingProbeVendorItem?", None),
    "trainer": ("who teaches ZzzMissingProbeSpell rank 2?", None),
}
FACET_MARKERS = {
    "icon": re.compile(r'<img[^>]+src="/icons/', re.I),
    "map": re.compile(r'<[^>]+class="[^"]*(?:zone-map|record-map|route-map|map-frame)', re.I),
    "model": re.compile(r'<(?:model-viewer|model)[\s>]|data-model=|model-placeholder', re.I),
    "tooltip": re.compile(r'<[^>]+class="[^"]*\btooltip-hero\b', re.I)}
HREF_RE = re.compile(r'href="([^"]+)"')
H1_RE = re.compile(r"<h1[^>]*>(.*?)</h1>", re.S | re.I)
ZONE_SELECT_RE = re.compile(r'<select[^>]*name="zone"[^>]*>(.*?)</select>', re.S | re.I)
ZONE_OPTION_RE = re.compile(r'<option[^>]*value="(\d+)"', re.I)
OBJECT_LINK_RE = re.compile(r'href="/objects/(\d+)"')
NPC_LINK_RE = re.compile(r'href="/npcs/(\d+)"')
LIST_ITEM_RE = re.compile(r'<li\b.*?</li>', re.S | re.I)
def _text(fragment):
    return html.unescape(re.sub(r"<[^>]+>", "", fragment)).strip()
def _strip_noise(body):
    body = re.sub(r"<script.*?</script>", "", body, flags=re.S | re.I)
    return re.sub(r"<style.*?</style>", "", body, flags=re.S | re.I)
def _cell(status, reason="", evidence=""):
    return {"status": status, "reason": reason, "evidence": evidence}
def _default_fetcher(url):
    try:
        with urllib.request.urlopen(url, timeout=15) as resp:
            return resp.status, resp.read().decode("utf-8", "replace")
    except urllib.error.HTTPError as exc:
        return exc.code, exc.read().decode("utf-8", "replace")
    except Exception as exc:
        return 0, f"{type(exc).__name__}: {exc}"
class Probe:
    def __init__(self, base_url, fetcher=None):
        self.base = base_url.rstrip("/")
        self.fetcher = fetcher or _default_fetcher
        self.cache = {}
    def get(self, path):
        url = self.base + path
        if url not in self.cache:
            for attempt in range(4):  # ride out per-route rate limiting
                result = self.fetcher(url)
                if result[0] != 429 or attempt == 3:
                    break
                time.sleep(attempt + 1.0)
            self.cache[url] = result
        return self.cache[url]
    def get_json(self, path):
        status, body = self.get(path)
        if status != 200:
            return status, None
        try:
            return status, json.loads(body)
        except ValueError:
            return status, None
def _hrefs(body):
    out = []
    for href in HREF_RE.findall(body or ""):
        path = urllib.parse.urlparse(href).path
        if path.startswith("/") and not path.startswith("//"):
            out.append(path.rstrip("/") or "/")
    return out
def _nav_kinds(home_body):
    match = re.search(r'<span class="navlinks">(.*?)</span>', home_body, re.S)
    found = []
    for href in _hrefs(match.group(1) if match else home_body):
        kind = SLUG2KIND.get(href.strip("/").split("/")[0])
        if kind and kind not in found:
            found.append(kind)
    return [k for k in KINDS if k in found]
def _nav_depths(probe, home_body):
    depth1 = _hrefs(home_body)
    depth2 = []
    for path in dict.fromkeys(depth1):
        if path.startswith("/api") or "." in path.rsplit("/", 1)[-1]:
            continue
        status, body = probe.get(path)
        if status == 200:
            depth2.extend(_hrefs(body))
    depths = {}
    for kind, (browse_slug, record_slug, _api) in KINDS.items():
        browse_path, prefix = f"/{browse_slug}", f"/{record_slug}/"
        if kind == "faction":  # linked from the /reputation index at depth 2
            if any(p.startswith(prefix) for p in depth2):
                depths[kind] = 2
            continue
        if browse_path in depth1:
            depths[kind] = 1
        elif browse_path in depth2 or any(p.startswith(prefix) for p in depth2):
            depths[kind] = 2
    return depths
def _browse_rows(body, record_slug):
    rows = []
    for path, _id, inner in re.findall(
            r'href="(/' + re.escape(record_slug) + r'/(\d+))"[^>]*>(.*?)</a>',
            body or "", re.S):
        named = re.search(r'<span class="n">(.*?)</span>', inner, re.S)
        rows.append((int(path.rsplit("/", 1)[1]),
                     _text(named.group(1) if named else inner)))
    return rows
def _pick_samples(rows, sample):
    clean = [r for r in rows if r[1] and r[1][0].isalnum()]
    picked, seen = [], set()
    for rid, name in clean + rows:
        if rid not in seen:
            seen.add(rid); picked.append((rid, name))
        if len(picked) >= sample:
            break
    return picked
def _scalar_leaves(obj, prefix=""):
    if isinstance(obj, dict):
        for key, value in obj.items():
            yield from _scalar_leaves(value, f"{prefix}{key}.")
    elif isinstance(obj, list):
        for value in obj[:5]:
            yield from _scalar_leaves(value, prefix)
    elif obj not in (None, "", 0, False):
        yield prefix.rstrip(".").lower(), obj
def _facet_data(facet, apis):
    """True when sampled record API data supports this facet."""
    for data in apis:
        for key, value in _scalar_leaves(data):
            leaf = key.rsplit(".", 1)[-1]
            if facet == "icon" and leaf == "icon_id" and isinstance(value, int):
                return True
            if facet == "map" and leaf in {"spawns", "uimap_id", "map_id"}:
                return True
            if facet == "model" and ("model" in leaf or leaf == "display_id"):
                return True
            if facet == "tooltip" and "tooltip" in leaf:
                return True
    return False
def _search_api_contract_kinds(probe):
    """Kinds the live OpenAPI declares for /api/v1/search (SearchHit.kind enum).

    None when the document or schema cannot be read, so the probe falls
    back to expecting a row for every kind.
    """
    status, data = probe.get_json("/api/v1/openapi.json")
    if status != 200 or not isinstance(data, dict):
        return None
    try:
        enum = data["components"]["schemas"]["SearchHit"]["properties"]["kind"]["enum"]
    except (KeyError, TypeError):
        return None
    if not isinstance(enum, list) or not enum:
        return None
    return set(enum)
def _search_tab_hits(body, kind):
    """True when a row on the Go /search page carries this kind.

    Rows render ``data-notthott="<kind>:<id>"`` for the tooltip-enabled
    kinds (item/spell/quest/npc/object) and a record link
    ``/<record-slug>/<id>`` for every kind; the alias's row counts too.
    """
    kinds = [k for k in (kind, SEARCH_ALIAS.get(kind)) if k]
    if any(f'data-notthott="{k}:' in (body or "") for k in kinds):
        return True
    slugs = []
    for k in kinds:
        entry = KINDS.get(k)
        if entry and entry[1] not in slugs:
            slugs.append(entry[1])
    return any(re.search(r'href="/' + re.escape(slug) + r'/\d+"', body or "")
               for slug in slugs)
def _spawned_object_map_id(probe, browse_body, sample, exclude):
    """Object id from the zone-filtered browse that renders the record map.

    The unfiltered /objects first page is alphabetical and often holds
    spawn-less rows; the browse page's own Zone filter yields objects
    tied to a zone, and spawned ones render record-map.
    """
    match = ZONE_SELECT_RE.search(browse_body or "")
    if not match:
        return None
    zone_ids = list(dict.fromkeys(ZONE_OPTION_RE.findall(match.group(1))))[:4]
    for zone_id in zone_ids:
        status, body = probe.get(f"/objects?zone={zone_id}")
        if status != 200:
            continue
        ids = list(dict.fromkeys(OBJECT_LINK_RE.findall(body or "")))
        for oid in ids[:sample]:
            if oid in exclude:
                continue
            rst, rbody = probe.get(f"/objects/{oid}")
            if rst == 200 and FACET_MARKERS["map"].search(_strip_noise(rbody)):
                return oid
    return None
def _spawned_npc_map_id(probe, browse_body, sample, exclude):
    """NPC id from the zone-filtered browse that renders the record map.

    The curated /npcs first page can hold spawn-less NPCs; the browse page's
    own Zone filter yields NPCs tied to a zone, and spawned ones render
    record-map (same fallback shape as the object path).
    """
    match = ZONE_SELECT_RE.search(browse_body or "")
    if not match:
        return None
    zone_ids = list(dict.fromkeys(ZONE_OPTION_RE.findall(match.group(1))))[:4]
    for zone_id in zone_ids:
        status, body = probe.get(f"/npcs?zone={zone_id}")
        if status != 200:
            continue
        ids = list(dict.fromkeys(NPC_LINK_RE.findall(body or "")))
        for nid in ids[:sample]:
            if nid in exclude:
                continue
            rst, rbody = probe.get(f"/npcs/{nid}")
            if rst == 200 and FACET_MARKERS["map"].search(_strip_noise(rbody)):
                return nid
    return None


def _npc_icon_tile(probe, browse_body):
    """(id, media) for an NPC with a held icon tile on the /npcs list.

    Slice A ships NPC icons as list-row tiles plus additive
    /api/v1/npcs/{id} media — not as a record-page element — so sampling
    only the first record rows reads N-A while 540 NPCs carry icons. The
    list's own icon tile gives the id; its API media must confirm it.
    """
    for li in LIST_ITEM_RE.findall(browse_body or ""):
        if not FACET_MARKERS["icon"].search(li):
            continue
        match = NPC_LINK_RE.search(li)
        if not match:
            continue
        nid = match.group(1)
        status, data = probe.get_json(f"/api/v1/npcs/{nid}")
        media = (data or {}).get("media") if isinstance(data, dict) else None
        if status == 200 and isinstance(media, dict) and media.get("icon_url"):
            return nid, media
    return None, None


def _probe_ask(probe, kind, apis, samples):
    if kind == "vendor":
        for data in apis:
            rid = data.get("id")
            for entry in data.get("stock") or []:
                if isinstance(entry, dict) and entry.get("name"):
                    q = f"who sells {entry['name']}?"
                    qs = urllib.parse.urlencode({"q": q})
                    st, res = probe.get_json(f"/api/v1/ask?{qs}")
                    body = (res or {}).get("body") or "" if isinstance(res, dict) else ""
                    vendors = ((res or {}).get("view") or {}).get("vendors") or [] if isinstance(res, dict) else []
                    api_ok = (
                        st == 200 and isinstance(res, dict)
                        and res.get("intent") == "vendors.sold_by"
                        and res.get("status") == "answered"
                        and (f"#{rid}" in body or any(isinstance(v, dict) and v.get("npc_id") == rid for v in vendors))
                    )
                    sst, shtml = probe.get(f"/ask?{qs}")
                    ssr_ok = sst == 200 and f'href="/vendors/{rid}"' in (shtml or "")
                    if api_ok and ssr_ok:
                        return _cell("OK", evidence=f"{q} -> #{rid}")
                    return _cell(
                        "MISSING",
                        f"vendor ask failed for {q}",
                        f"api_status={st} intent={(res or {}).get('intent') if isinstance(res, dict) else None} "
                        f"status={(res or {}).get('status') if isinstance(res, dict) else None} ssr={sst}",
                    )
        return _cell("N-A", evidence="no sampled vendor stock item to ask")
    if kind == "trainer":
        for data in apis:
            rid = data.get("id")
            services = (data.get("recorded") or {}).get("services") or []
            ranked = [
                s for s in services
                if isinstance(s, dict) and s.get("name") and re.match(r"Rank\s+\d+", str(s.get("rank_text") or ""), re.I)
            ]
            ranked.sort(key=lambda s: 0 if re.match(r"Rank\s+2\b", str(s.get("rank_text") or ""), re.I) else 1)
            if ranked:
                svc = ranked[0]
                q = f"who teaches {svc['name']} {str(svc['rank_text']).strip().lower()}?"
                qs = urllib.parse.urlencode({"q": q})
                st, res = probe.get_json(f"/api/v1/ask?{qs}")
                body = (res or {}).get("body") or "" if isinstance(res, dict) else ""
                trainers = ((res or {}).get("view") or {}).get("trainers") or [] if isinstance(res, dict) else []
                api_ok = (
                    st == 200 and isinstance(res, dict)
                    and res.get("intent") == "trainers.taught_by"
                    and res.get("status") == "answered"
                    and (f"#{rid}" in body or any(isinstance(t, dict) and t.get("npc_id") == rid for t in trainers))
                )
                sst, shtml = probe.get(f"/ask?{qs}")
                ssr_ok = sst == 200 and f'href="/trainers/{rid}"' in (shtml or "")
                if api_ok and ssr_ok:
                    return _cell("OK", evidence=f"{q} -> #{rid}")
                return _cell(
                    "MISSING",
                    f"trainer ask failed for {q}",
                    f"api_status={st} intent={(res or {}).get('intent') if isinstance(res, dict) else None} "
                    f"status={(res or {}).get('status') if isinstance(res, dict) else None} ssr={sst}",
                )
        return _cell("N-A", evidence="no sampled trainer ranked service to ask")
    return _cell("N-A", evidence="no kind-specific ask probe")


def _probe_ask_not_found(probe, kind):
    q, override = ASK_NOT_FOUND_QUERIES.get(kind, (f"{kind} ZzzMissingProbe", None))
    expected = override if override is not None else f'"{q}"'
    qs = urllib.parse.urlencode({"q": q})
    st, res = probe.get_json(f"/api/v1/ask?{qs}")
    body = (res or {}).get("body") or "" if isinstance(res, dict) else ""
    api_ok = (
        st == 200 and isinstance(res, dict)
        and res.get("status") == "not_found"
        and expected in body
        and 'matched ""' not in body
    )
    sst, shtml = probe.get(f"/ask?{qs}")
    unescaped = html.unescape(shtml or "")
    ssr_ok = sst == 200 and expected in unescaped and 'matched ""' not in unescaped
    if api_ok and ssr_ok:
        return _cell("OK", evidence=f"not_found echoes {expected}")
    return _cell(
        "MISSING",
        f"ask not_found failed to echo {expected}",
        f"api_status={st} status={(res or {}).get('status') if isinstance(res, dict) else None} "
        f"body={body[:80]!r} ssr={sst}",
    )


def run_probe(base_url, fetcher=None, sample=3):
    probe = Probe(base_url, fetcher)
    home_status, home_body = probe.get("/")
    kinds = _nav_kinds(home_body) if home_status == 200 else []
    if not kinds:
        kinds = list(KINDS)
    elif "reputation" in kinds and "faction" not in kinds:
        _s, rep_body = probe.get("/reputation")
        if re.search(r'href="/factions/\d+"', rep_body or ""):
            kinds.insert(kinds.index("reputation"), "faction")
    nav_depths = _nav_depths(probe, home_body) if home_status == 200 else {}
    api_search_kinds = _search_api_contract_kinds(probe)
    matrix = {}
    for kind in kinds:
        browse_slug, record_slug, api_slug = KINDS[kind]
        cells = {}
        browse_status, browse_body = probe.get(f"/{browse_slug}")
        if kind in ("faction", "reputation"):
            _s, rep_data = probe.get_json("/api/v1/reputation?page=1&page_size=50")
            rows = [(int(r["id"]), str(r.get("name") or ""))
                    for r in (rep_data or {}).get("rows") or []
                    if isinstance(r, dict) and r.get("id")]
        else:
            rows = _browse_rows(browse_body, record_slug) if browse_status == 200 else []
        samples = _pick_samples(rows, sample)
        primary_name = next((n for _i, n in samples if n), "")
        if browse_status != 200:
            cells["browse"] = _cell("MISSING", f"GET /{browse_slug} -> {browse_status}", f"status {browse_status}")
        elif rows:
            cells["browse"] = _cell("OK", evidence=f"{len(rows)} record links on /{browse_slug}")
        else:
            cells["browse"] = _cell("MISSING", f"/{browse_slug} is a bare shell (no record rows)", "200 but zero record links")
        if not primary_name:
            for surface in ("search_api", "search_tab"):
                cells[surface] = _cell("MISSING", "no sampled name to search for", "no samples derived")
        else:
            query = urllib.parse.urlencode({"q": primary_name, "limit": 20})
            api_kinds = {kind, SEARCH_ALIAS.get(kind)} - {None}
            if api_search_kinds is not None and not (api_kinds & api_search_kinds):
                cells["search_api"] = _cell(
                    "N-A",
                    evidence=f"/api/v1/search SearchHit.kind enum excludes {kind} "
                             f"(OpenAPI contract); HTML search carries it")
            else:
                status, data = probe.get_json(f"/api/v1/search?{query}")
                results = (data or {}).get("results") or [] if isinstance(data, dict) else []
                hits = [r for r in results if isinstance(r, dict) and (
                    r.get("kind") in (kind, SEARCH_ALIAS.get(kind)) or str(r.get("path") or "").startswith(f"/{record_slug}/"))]
                cells["search_api"] = (
                    _cell("OK", evidence=f"{len(hits)} row(s) of kind {kind}") if status == 200 and hits else
                    _cell("MISSING", f"no {kind} row in search results for sampled name",
                          f"status {status}, {len(results)} result(s), kinds "
                          f"{sorted({str(r.get('kind')) for r in results if isinstance(r, dict)})}"))
            tab_kinds = [kind] + ([SEARCH_ALIAS[kind]] if kind in SEARCH_ALIAS else [])
            tab_status, tab_body, tab_kind = 0, "", tab_kinds[0]
            tab_ok = False
            for tab_kind in tab_kinds:
                tab_qs = urllib.parse.urlencode({"q": primary_name, "limit": 20, "kind": tab_kind})
                tab_status, tab_body = probe.get(f"/search?{tab_qs}")
                if tab_status == 200 and _search_tab_hits(_strip_noise(tab_body), kind):
                    tab_ok = True
                    break
            cells["search_tab"] = (
                _cell("OK", evidence=f"kind-filtered /search?kind={tab_kind} row for {kind}")
                if tab_ok else
                _cell("MISSING", f"no {kind} row on kind-filtered /search page",
                      f"status {tab_status}, no data-notthott/{kind} or /{record_slug}/ link"))
        passing, record_reason = [], f"no sampled /{record_slug}/<id> record"
        for rid, _name in samples:
            status, body = probe.get(f"/{record_slug}/{rid}")
            h1 = H1_RE.search(body or "")
            if status == 200 and h1 and _text(h1.group(1)):
                passing.append((rid, body))
            else:
                record_reason = f"/{record_slug}/{rid} -> status {status}, h1 {'empty' if h1 else 'missing'}"
        cells["record"] = (_cell("OK", evidence=f"/{record_slug}/{passing[0][0]} 200 with non-empty <h1>")
                           if passing else _cell("MISSING", record_reason, "tried sampled ids"))
        apis = []
        if kind == "reputation":
            status, data = probe.get_json("/api/v1/reputation?page=1&page_size=1")
            rep_rows = (data or {}).get("rows") or [] if isinstance(data, dict) else []
            cells["record_api"] = (_cell("OK", evidence="GET /api/v1/reputation JSON with rows")
                                   if status == 200 and rep_rows else
                                   _cell("MISSING", "reputation collection API empty/error", f"status {status}"))
            if isinstance(data, dict):
                apis.append(data)
        else:
            api_ok_id = None
            for rid, _name in samples:
                status, data = probe.get_json(f"/api/v1/{api_slug}/{rid}")
                if isinstance(data, dict) and data:
                    apis.append(data); api_ok_id = api_ok_id or rid
                elif status == 200:
                    api_ok_id = api_ok_id or rid
            cells["record_api"] = (_cell("OK", evidence=f"/api/v1/{api_slug}/{api_ok_id} 200 JSON")
                                   if api_ok_id else
                                   _cell("MISSING", f"no sampled /api/v1/{api_slug}/<id> returns JSON", "tried sampled ids"))
        bodies = [(rid, _strip_noise(body)) for rid, body in passing]
        for facet in ("icon", "map", "model", "tooltip"):
            surface = f"media_{facet}"
            if not bodies:
                cells[surface] = _cell("N-A", evidence="no sampled record page to inspect")
                continue
            present_id = next((rid for rid, b in bodies if FACET_MARKERS[facet].search(b)), None)
            present_ev = f"{facet} markup on /{record_slug}/{present_id}"
            if present_id is None and kind == "object" and facet == "map":
                spawned_id = _spawned_object_map_id(
                    probe, browse_body, sample, {str(rid) for rid, _n in samples})
                if spawned_id is not None:
                    present_id = int(spawned_id)
                    present_ev = (f"map markup on /objects/{spawned_id} "
                                  f"(zone-filtered spawned object; first page is spawn-less)")
            if present_id is None and kind == "npc" and facet == "map":
                spawned_id = _spawned_npc_map_id(
                    probe, browse_body, sample, {str(rid) for rid, _n in samples})
                if spawned_id is not None:
                    present_id = int(spawned_id)
                    present_ev = (f"map markup on /npcs/{spawned_id} "
                                  f"(zone-filtered spawned NPC; first page is spawn-less)")
            if present_id is None and kind == "npc" and facet == "icon":
                tile_id, media = _npc_icon_tile(probe, browse_body)
                if tile_id is not None:
                    cells[surface] = _cell(
                        "OK",
                        evidence=(f"icon tile on /npcs list + /api/v1/npcs/{tile_id} "
                                  f"media (icon_tier={media.get('icon_tier')})"))
                    continue
            if present_id is not None:
                cells[surface] = _cell("OK", evidence=present_ev)
            elif kind in EXPECTED_FACETS[facet] or _facet_data(facet, apis):
                supports = "record API data supports it" if _facet_data(facet, apis) else "template facet for this kind"
                cells[surface] = _cell("MISSING", f"no {facet} markup on sampled record(s)",
                                       f"absent; {supports}")
            else:
                cells[surface] = _cell("N-A", evidence=f"no {facet} data or markup in sampled records")
        depth = nav_depths.get(kind)
        cells["nav"] = (_cell("OK", evidence=f"reachable in {depth} click(s) from /") if depth else
                        _cell("MISSING", "not reachable within 2 clicks from /", "no target at depth <=2"))
        cells["ask"] = _probe_ask(probe, kind, apis, samples)
        cells["ask_not_found"] = _probe_ask_not_found(probe, kind)
        matrix[kind] = {s: cells[s] for s in SURFACES}
    missing = [f"{k}.{s}" for k in kinds for s in SURFACES if matrix[k][s]["status"] == "MISSING"]
    return {"base_url": probe.base, "kinds": kinds, "surfaces": SURFACES, "matrix": matrix,
            "missing": missing, "missing_count": len(missing), "exit_code": 1 if missing else 0}
def render_text(report):
    kinds, surfaces = report["kinds"], report["surfaces"]
    width = max((len(k) for k in kinds), default=4)
    lines = [f"live gap probe: {report['base_url']}",
             "kind".ljust(width) + "  " + " ".join(LABELS[s].ljust(8) for s in surfaces)]
    for kind in kinds:
        row = [("OK" if report["matrix"][kind][s]["status"] == "OK" else
                "MISS" if report["matrix"][kind][s]["status"] == "MISSING" else "N-A").ljust(8)
               for s in surfaces]
        lines.append(kind.ljust(width) + "  " + " ".join(row))
    lines.append(f"\nMISSING ({report['missing_count']}):")
    for item in report["missing"]:
        kind, surface = item.split(".", 1)
        cell = report["matrix"][kind][surface]
        lines.append(f"  {item}: {cell['reason']} ({cell['evidence']})")
    lines.append(f"exit_code: {report['exit_code']}")
    return "\n".join(lines)
def main(argv=None, fetcher=None):
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--base-url", default="http://127.0.0.1:8123")
    parser.add_argument("--json", action="store_true", help="emit the report as JSON")
    parser.add_argument("--out", help="also write the report to this path")
    parser.add_argument("--sample", type=int, default=3, help="records sampled per kind (default 3)")
    args = parser.parse_args(argv)
    report = run_probe(args.base_url, fetcher=fetcher, sample=max(1, args.sample))
    text = json.dumps(report, indent=2) if args.json else render_text(report)
    if args.out:
        with open(args.out, "w", encoding="utf-8") as fh:
            fh.write(text + "\n")
    print(text)
    return report["exit_code"]
if __name__ == "__main__":
    sys.exit(main())
