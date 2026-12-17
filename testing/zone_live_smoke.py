#!/usr/bin/env python3
"""The live zone smoke: what the SERVING process answers, not what the tree holds.

The QA of the zone-search slice (`t_ef726e58`, defect D1) found the branch
green and the live process answering `404` for every `/zone/` URL, because
the read model and the served tree predated the render that added zones. A
branch render gate cannot see that: it grades a tree nobody is serving. This
probe fetches the host that fronts the site and asserts the visitor-facing
facts:

  - `/zone/45/` answers 200 and carries the zone identity row;
  - `/zone/16941/` answers 404 (the CraftingQuestNameOnly bucket is not a
    place — `t_26ca7b7a` D5);
  - `/search.json` carries the `zone` kind;
  - "arathi highlands" resolves to exactly one zone row, area 45;
  - no two zone rows share a name, and no zone row carries a raw AreaTable
    placeholder (`UNUSED`, `***…***`) — `t_26ca7b7a` D2.

Run it after `systemctl --user restart notthott-site`, against the base URL
the process serves (default `http://127.0.0.1:8765`):

    python3 testing/zone_live_smoke.py
    python3 testing/zone_live_smoke.py --base-url http://127.0.0.1:8765

Exits 0 green, non-zero names the failing rule.
"""

import argparse
import json
import sys
import urllib.error
import urllib.request

KNOWN_ZONE = 45
NOT_A_PLACE = 16941
KNOWN_NAME = "arathi highlands"


def fail(rule, detail):
    print(f"ZONE_LIVE_SMOKE FAIL {rule}: {detail}", file=sys.stderr)
    sys.exit(1)


def get(base, path):
    """(status, body) for one GET; an HTTP error status is a value, not a crash."""
    url = base.rstrip("/") + path
    try:
        with urllib.request.urlopen(url, timeout=10) as response:
            return response.status, response.read().decode("utf-8", "replace")
    except urllib.error.HTTPError as error:
        return error.code, error.read().decode("utf-8", "replace")
    except urllib.error.URLError as error:
        fail("unreachable", f"{url}: {error.reason}")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--base-url", default="http://127.0.0.1:8765")
    args = parser.parse_args()
    base = args.base_url

    status, page = get(base, f"/zone/{KNOWN_ZONE}/")
    if status != 200:
        fail("zone-page-live",
             f"/zone/{KNOWN_ZONE}/ answers {status} — the served tree predates "
             "the zone render (D1)")
    if 'data-field="zone_name"' not in page:
        fail("zone-page-live",
             f"/zone/{KNOWN_ZONE}/ has no zone_name identity row")
    if "Arathi Highlands" not in page:
        fail("zone-page-live",
             f"/zone/{KNOWN_ZONE}/ does not name Arathi Highlands")

    status, _ = get(base, f"/zone/{NOT_A_PLACE}/")
    if status != 404:
        fail("non-place-page",
             f"/zone/{NOT_A_PLACE}/ answers {status} — the Crafting bucket "
             "still serves a zone page (D5)")

    status, body = get(base, "/search.json")
    if status != 200:
        fail("search-index", f"/search.json answers {status}")
    try:
        index = json.loads(body)
    except json.JSONDecodeError as error:
        fail("search-index", f"/search.json is not JSON: {error}")
    zone_rows = [entry for entry in index if entry.get("kind") == "zone"]
    if not zone_rows:
        fail("zone-kind-live",
             "the served search index carries no zone kind — the read model "
             "or the render predates the zone slice (D1)")

    hits = [entry for entry in zone_rows if KNOWN_NAME in entry["name"].casefold()]
    if [entry["id"] for entry in hits] != [KNOWN_ZONE]:
        fail("zone-query",
             f'"{KNOWN_NAME}" resolves to zone rows '
             f"{[entry['id'] for entry in hits]}, expected [{KNOWN_ZONE}]")

    seen = {}
    for entry in zone_rows:
        name = entry["name"].casefold()
        if "***" in name or "unused" in name:
            fail("zone-placeholder-name",
                 f"zone {entry['id']} carries the placeholder {entry['name']!r}")
        if name in seen:
            fail("zone-name-collision",
                 f"zones {seen[name]} and {entry['id']} both render as "
                 f"{entry['name']!r}")
        seen[name] = entry["id"]

    print(
        f"ZONE_LIVE_SMOKE OK {base}: /zone/{KNOWN_ZONE}/ 200, "
        f"/zone/{NOT_A_PLACE}/ 404, {len(zone_rows)} zone rows, "
        f'"{KNOWN_NAME}" -> 1 row, 0 collisions, 0 placeholders'
    )


if __name__ == "__main__":
    main()
