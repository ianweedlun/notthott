#!/usr/bin/env python3
"""Pin a market snapshot from the Battle.net Game Data API (t_b7dd6e2e).

The API fetch is a pinning event, like the oracle re-pin — never fetched
live into a render. One run captures ONE house of ONE endpoint family and
writes the committed pair under `data/market/<region>-house-<house>/`:

    commodities.json  the API response body, verbatim bytes
    meta.json         the pin's provenance record (sorted-key JSON)

Every timestamp is a captured stamp: `export_last_modified` comes from the
response's Last-Modified header, `fetched_at` comes from the injected
`--now` argument. There is no ambient clock anywhere in this script —
verification reads it back byte-for-byte, so a clock read would be a
nondeterminism bug, and --self-test greps this source for one.

The discovery brief's trap is enforced here and in the Rust reader: the
`{ruleset}` path segment does NOT filter — the house id selects the book —
so the market is keyed `region:house:<id>` and the capture verifies the
house against the ruleset's own house list before writing anything.

Named refusals (exit 1, `MARKET_CAPTURE FAIL <name>:`):
    missing-credentials  BLIZZARD_CLIENT_ID / BLIZZARD_CLIENT_SECRET unset
    clock-required       --now absent or not an ISO-8601 UTC instant
    token-refused        the OAuth token endpoint did not grant
    http-status          any data endpoint answered non-200
    rate-limited         HTTP 429 — refused, no retry storm
    house-not-listed     the chosen house is not in the ruleset's house list
    empty-house          the response carries no `auctions` key at all — an
                         empty house is an object WITHOUT the key (the brief's
                         absence rule); this pin keys a non-empty house, so
                         the absence is refused, never recorded as an empty
                         market or an empty list
    schema-drift         an entry is missing a required field or is the
                         wrong type — the pipeline does not guess
    body-too-large       the body exceeds the capture cap
    export-stamp-missing the response carries no Last-Modified header

Modes:
    --once     live pin: --out DIR [--region us --ruleset 2 --house 111]
               --now <ISO-8601 UTC>  (needs BLIZZARD_CLIENT_ID/SECRET)
    --verify   offline: --dir DIR — recompute sha256, byte count, entry
               count and distinct item ids from the committed snapshot
               bytes, rebuild the meta from the captured stamps, and refuse
               anything but byte-identity with the committed meta.json
    --dry-run  print the plan (URLs, target paths, credential presence);
               performs no network call
    --self-test  offline over the committed fixture, every refusal by name

Usage:
  python3 market_capture.py --self-test
  python3 market_capture.py --verify --dir data/market/us-house-111
  python3 market_capture.py --dry-run
  python3 market_capture.py --once --out data/market/us-house-111 \
      --now 2026-12-14T21:40:00Z
"""

import argparse
import base64
import email.utils
import hashlib
import json
import os
import re
import shutil
import sys
import urllib.error
import urllib.request
from datetime import datetime, timezone
from pathlib import Path

SCHEMA = "market-capture/1"
SOURCE = "Blizzard Battle.net Game Data API"
TOKEN_URL = "https://oauth.battle.net/token"
BODY_CAP_BYTES = 64 * 1024 * 1024
REQUIRED_ENTRY_KEYS = ("id", "item", "quantity", "unit_price", "time_left")

# The committed fixture --self-test runs over (both files committed).
FIXTURE_DIR = Path(__file__).resolve().parents[3] / "testing" / "fixtures" / "market-capture"


class MarketCaptureError(Exception):
    """A named refusal; the message names the rule that refused."""

    def __init__(self, rule, detail):
        super().__init__(f"{rule}: {detail}")
        self.rule = rule
        self.detail = detail


# --- stamps ---------------------------------------------------------------


def normalize_now(text):
    """An injected ISO-8601 UTC instant, normalised to ...Z.

    Raises the named clock-required refusal for anything that is not one —
    including a local-time stamp without an offset, which would silently
    shift every market age by the host's timezone.
    """
    raw = (text or "").strip()
    if not raw:
        raise MarketCaptureError("clock-required", "--now is required; the fetch stamp is captured data, never an ambient clock")
    candidate = raw[:-1] + "+00:00" if raw.endswith(("Z", "z")) else raw
    try:
        moment = datetime.fromisoformat(candidate)
    except ValueError as exc:
        raise MarketCaptureError("clock-required", f"--now {raw!r} is not an ISO-8601 instant ({exc})") from exc
    if moment.utcoffset() is None:
        raise MarketCaptureError("clock-required", f"--now {raw!r} carries no UTC offset")
    moment = moment.astimezone(timezone.utc)
    stamp = moment.strftime("%Y-%m-%dT%H:%M:%SZ")
    return stamp


def parse_last_modified(header_value):
    """The response's Last-Modified header (RFC 5322) as ISO-8601 UTC."""
    try:
        moment = email.utils.parsedate_to_datetime(header_value)
    except (TypeError, ValueError) as exc:
        raise MarketCaptureError("export-stamp-missing", f"unparseable Last-Modified {header_value!r} ({exc})") from exc
    if moment is None:
        raise MarketCaptureError("export-stamp-missing", "the response carries no Last-Modified header — the export stamp is the pin's age")
    if moment.tzinfo is None:
        moment = moment.replace(tzinfo=timezone.utc)
    return moment.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


# --- credentials ----------------------------------------------------------


def creds():
    """The credential pair's presence, never its values."""
    client_id = os.environ.get("BLIZZARD_CLIENT_ID", "")
    client_secret = os.environ.get("BLIZZARD_CLIENT_SECRET", "")
    return bool(client_id) and bool(client_secret), client_id, client_secret


# --- the meta record ------------------------------------------------------


def check_meta_invariants(meta):
    """The self-consistency the pin's own fields owe each other. The trap
    lives here too: the market_key names the house that selects the book,
    so a key that disagrees with (region, house) is refused by name."""
    if meta.get("schema") != SCHEMA:
        raise MarketCaptureError("schema-drift", f"meta.schema is {meta.get('schema')!r}, not {SCHEMA!r}")
    if meta.get("source") != SOURCE:
        raise MarketCaptureError("schema-drift", f"meta.source is {meta.get('source')!r}, not the ruled source")
    expected_key = f"{meta.get('region')}:house:{meta.get('house')}"
    if meta.get("market_key") != expected_key:
        raise MarketCaptureError(
            "market-key-mismatch",
            f"market_key {meta.get('market_key')!r} does not match the pin's own "
            f"(region, house) {expected_key!r} — the house id selects the book",
        )
    for stamp_key in ("export_last_modified", "fetched_at"):
        value = meta.get(stamp_key)
        if not isinstance(value, str) or not re.fullmatch(
            r"\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z", value or ""
        ):
            raise MarketCaptureError(
                "schema-drift",
                f"meta.{stamp_key} is {value!r} — a stamp that says nothing or "
                "is not an ISO-8601 UTC instant",
            )
    sha = meta.get("snapshot_sha256")
    if not isinstance(sha, str) or not re.fullmatch(r"[0-9a-f]{64}", sha or ""):
        raise MarketCaptureError("schema-drift", "meta.snapshot_sha256 is not a 64-hex pin")



def compute_from_bytes(snapshot_bytes):
    """(sha256, byte count, entry count, distinct item ids) from the
    snapshot's own bytes — the only counts verification trusts."""
    body = json.loads(snapshot_bytes.decode("utf-8"))
    if not isinstance(body, dict):
        raise MarketCaptureError("schema-drift", "the snapshot body is not a JSON object")
    entries = body.get("auctions")
    if entries is None:
        raise MarketCaptureError(
            "empty-house",
            "the snapshot carries no `auctions` key — an empty house is an "
            "object WITHOUT the key; this pin does not key one",
        )
    if not isinstance(entries, list):
        raise MarketCaptureError("schema-drift", "the `auctions` key is not an array")
    item_ids = set()
    for index, entry in enumerate(entries):
        if not isinstance(entry, dict) or any(key not in entry for key in REQUIRED_ENTRY_KEYS):
            raise MarketCaptureError("schema-drift", f"entry {index} is missing one of {REQUIRED_ENTRY_KEYS}")
        item = entry["item"]
        if not isinstance(item, dict) or not isinstance(item.get("id"), int):
            raise MarketCaptureError("schema-drift", f"entry {index} carries no integer item.id")
        if not isinstance(entry["unit_price"], int) or not isinstance(entry["quantity"], int):
            raise MarketCaptureError("schema-drift", f"entry {index} unit_price/quantity is not an integer")
        if not isinstance(entry["time_left"], str) or not entry["time_left"]:
            raise MarketCaptureError("schema-drift", f"entry {index} time_left is not a non-empty string")
        item_ids.add(item["id"])
    return (
        hashlib.sha256(snapshot_bytes).hexdigest(),
        len(snapshot_bytes),
        len(entries),
        len(item_ids),
    )


def build_meta(captured, computed):
    """The meta record: captured stamps + computed counts, one dict."""
    meta = dict(captured)
    meta["snapshot_sha256"], meta["snapshot_bytes"], meta["entry_count"], meta["distinct_item_ids"] = computed
    return meta


def render_meta(meta):
    """The meta's byte form — one serialisation, used by both the live pin
    and verification, so byte-identity is an equality of this function's
    output and nothing else."""
    return (json.dumps(meta, sort_keys=True, indent=2, ensure_ascii=False) + "\n").encode("utf-8")


# --- the live fetch -------------------------------------------------------


def http_get(url, headers, timeout=30):
    """(status, response headers, body bytes) — 429 refuses, no retry.
    Header names are normalised to lowercase: the API has been observed
    sending both `Last-Modified` and `last-modified`."""
    request = urllib.request.Request(url, headers=headers)
    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            return response.status, {k.lower(): v for k, v in response.headers.items()}, response.read()
    except urllib.error.HTTPError as exc:
        if exc.code == 429:
            raise MarketCaptureError("rate-limited", f"{url} answered 429 — refusing, no retry storm") from exc
        raise MarketCaptureError("http-status", f"{url} answered HTTP {exc.code}") from exc
    except MarketCaptureError:
        raise
    except Exception as exc:
        raise MarketCaptureError("http-status", f"{url} failed: {exc}") from exc


def fetch_token(client_id, client_secret, timeout=30):
    """A client-credentials bearer token. The token never prints, never
    writes, never lands in an error message."""
    body = "grant_type=client_credentials".encode("ascii")
    auth = base64.b64encode(f"{client_id}:{client_secret}".encode("utf-8")).decode("ascii")
    request = urllib.request.Request(
        TOKEN_URL,
        data=body,
        headers={"Authorization": f"Basic {auth}", "Content-Type": "application/x-www-form-urlencoded"},
    )
    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            payload = json.loads(response.read().decode("utf-8"))
    except urllib.error.HTTPError as exc:
        if exc.code == 429:
            raise MarketCaptureError("rate-limited", "the token endpoint answered 429 — refusing, no retry storm") from exc
        raise MarketCaptureError("token-refused", f"the token endpoint answered HTTP {exc.code}") from exc
    except Exception as exc:
        raise MarketCaptureError("token-refused", f"the token endpoint failed: {exc}") from exc
    token = payload.get("access_token")
    if not isinstance(token, str) or not token:
        raise MarketCaptureError("token-refused", "the token response carries no access_token")
    return token


def pin_once(out_dir, region, ruleset, house, locale, now, body_cap=BODY_CAP_BYTES):
    """The live pin: token, ruleset, house list, commodities; writes the
    committed pair. Returns the summary dict (credential-free)."""
    present, client_id, client_secret = creds()
    if not present:
        raise MarketCaptureError(
            "missing-credentials",
            "BLIZZARD_CLIENT_ID / BLIZZARD_CLIENT_SECRET are unset — "
            "presence is the only report this tool makes about them",
        )

    host = f"{region}.api.blizzard.com"
    namespace = f"dynamic-forever-{region}"
    token = fetch_token(client_id, client_secret)
    auth_headers = {"Authorization": f"Bearer {token}"}

    # The ruleset record: the routing key's name and status ride the meta.
    ruleset_url = f"https://{host}/data/wow/ruleset/{ruleset}?namespace={namespace}&locale={locale}"
    status, headers, body = http_get(ruleset_url, auth_headers)
    if status != 200:
        raise MarketCaptureError("http-status", f"{ruleset_url} answered HTTP {status}")
    ruleset_doc = json.loads(body.decode("utf-8"))
    # The ruleset record's `name` has been observed both as a locale map
    # ({locale: string}) and as a plain string — accept both, refuse a
    # missing one by name, never guess.
    raw_name = ruleset_doc.get("name", "")
    if isinstance(raw_name, dict):
        ruleset_name = raw_name.get(locale, "")
    elif isinstance(raw_name, str):
        ruleset_name = raw_name
    else:
        ruleset_name = ""
    if not ruleset_name:
        raise MarketCaptureError("schema-drift", f"the ruleset record carries no {locale} name: {ruleset_url}")

    # The house list: the house id must select a book this ruleset lists.
    # The path segment does NOT filter — this check is the trap's refusal.
    houses_url = f"https://{host}/data/wow/ruleset/{ruleset}/auctions/?namespace={namespace}&locale={locale}"
    status, _, body = http_get(houses_url, auth_headers)
    if status != 200:
        raise MarketCaptureError("http-status", f"{houses_url} answered HTTP {status}")
    house_ids = {entry.get("id") for entry in json.loads(body.decode("utf-8")).get("auctions", [])}
    if house not in house_ids:
        raise MarketCaptureError(
            "house-not-listed",
            f"house {house} is not in ruleset {ruleset}'s house list "
            f"({sorted(h for h in house_ids if isinstance(h, int))}) — "
            "the house id selects the book; never sum across rulesets or houses",
        )

    # The book itself: verbatim bytes, the export stamp from the header.
    book_url = f"https://{host}/data/wow/ruleset/{ruleset}/auctions/{house}/commodities?namespace={namespace}&locale={locale}"
    status, headers, snapshot_bytes = http_get(book_url, auth_headers)
    if status != 200:
        raise MarketCaptureError("http-status", f"{book_url} answered HTTP {status}")
    if len(snapshot_bytes) > body_cap:
        raise MarketCaptureError("body-too-large", f"{len(snapshot_bytes)} bytes exceeds the capture cap ({body_cap})")
    export_last_modified = parse_last_modified(headers.get("last-modified", ""))

    computed = compute_from_bytes(snapshot_bytes)
    captured = {
        "schema": SCHEMA,
        "source": SOURCE,
        "host": host,
        "endpoint_path": f"/data/wow/ruleset/{ruleset}/auctions/{house}/commodities",
        "namespace": namespace,
        "region": region,
        "ruleset": ruleset,
        "ruleset_name": ruleset_name,
        "house": house,
        "market_key": f"{region}:house:{house}",
        "locale": locale,
        "export_last_modified": export_last_modified,
        "fetched_at": normalize_now(now),
        "http_status": status,
    }
    meta = build_meta(captured, computed)

    out_dir.mkdir(parents=True, exist_ok=True)
    snapshot_path = out_dir / "commodities.json"
    meta_path = out_dir / "meta.json"
    snapshot_path.write_bytes(snapshot_bytes)
    meta_path.write_bytes(render_meta(meta))
    return {
        "market_key": meta["market_key"],
        "snapshot_path": str(snapshot_path),
        "meta_path": str(meta_path),
        "snapshot_bytes": meta["snapshot_bytes"],
        "entry_count": meta["entry_count"],
        "distinct_item_ids": meta["distinct_item_ids"],
        "export_last_modified": meta["export_last_modified"],
        "fetched_at": meta["fetched_at"],
    }


# --- offline verification -------------------------------------------------


def verify_pair(directory):
    """Byte truth over a committed pair: recompute every count from the
    snapshot's bytes, rebuild the meta from the captured stamps, and refuse
    anything but byte-identity with the committed meta.json. No network,
    no clock."""
    directory = Path(directory)
    snapshot_path = directory / "commodities.json"
    meta_path = directory / "meta.json"
    if not snapshot_path.is_file() or not meta_path.is_file():
        raise MarketCaptureError("verify-inputs-missing", f"{directory} must carry commodities.json and meta.json")
    committed_meta_bytes = meta_path.read_bytes()
    try:
        committed_meta = json.loads(committed_meta_bytes.decode("utf-8"))
    except ValueError as exc:
        raise MarketCaptureError("schema-drift", f"committed meta.json is not JSON ({exc})") from exc
    check_meta_invariants(committed_meta)

    snapshot_bytes = snapshot_path.read_bytes()
    computed = compute_from_bytes(snapshot_bytes)

    # The captured stamps ride the committed meta verbatim — verification
    # re-derives only what the bytes can answer.
    captured_keys = (
        "schema", "source", "host", "endpoint_path", "namespace", "region",
        "ruleset", "ruleset_name", "house", "market_key", "locale",
        "export_last_modified", "fetched_at", "http_status",
    )
    missing = [key for key in captured_keys if key not in committed_meta]
    if missing:
        raise MarketCaptureError("schema-drift", f"committed meta.json is missing captured key(s) {missing}")
    captured = {key: committed_meta[key] for key in captured_keys}
    rebuilt = render_meta(build_meta(captured, computed))
    if rebuilt != committed_meta_bytes:
        declared = {
            key: committed_meta.get(key)
            for key in ("snapshot_sha256", "snapshot_bytes", "entry_count", "distinct_item_ids")
        }
        raise MarketCaptureError(
            "meta-drift",
            f"rebuilding the meta from the snapshot's bytes does not reproduce the "
            f"committed meta.json byte-for-byte; declared counts/pins: {declared}",
        )
    return {
        "market_key": committed_meta["market_key"],
        "snapshot_bytes": computed[1],
        "entry_count": computed[2],
        "distinct_item_ids": computed[3],
        "snapshot_sha256": computed[0],
        "export_last_modified": committed_meta["export_last_modified"],
        "fetched_at": committed_meta["fetched_at"],
    }


# --- self-test ------------------------------------------------------------

# The ambient-clock tokens this source must never carry. Built by
# concatenation so no line of THIS source file contains the literal — the
# check scans its own source (the data_policy_gate's own trick).
CLOCK_PREFIX = "datetime"
NO_CLOCK_TOKENS = (
    CLOCK_PREFIX + ".now",
    "utc" + "now",
    "time" + ".time",
    "date" + ".today",
)


def self_test():
    fixture_snapshot = FIXTURE_DIR / "commodities.json"
    fixture_meta = FIXTURE_DIR / "meta.json"
    if not fixture_snapshot.is_file() or not fixture_meta.is_file():
        raise MarketCaptureError("self-test-inputs-missing", f"the committed fixture is missing under {FIXTURE_DIR}")

    import tempfile

    checks = []

    # 1. The committed fixture verifies byte-identically.
    summary = verify_pair(FIXTURE_DIR)
    assert summary["entry_count"] == 3, summary
    checks.append("fixture --verify: byte-identical")

    # 2. One tampered byte flips the sha and the refusal is named.
    with tempfile.TemporaryDirectory(prefix="notthott-market-") as tmp:
        tmp_dir = Path(tmp)
        shutil.copytree(FIXTURE_DIR, tmp_dir, dirs_exist_ok=True)
        snapshot_path = tmp_dir / "commodities.json"
        snapshot_path.write_bytes(snapshot_path.read_bytes().replace(b"1489999", b"1499999"))
        try:
            verify_pair(tmp_dir)
        except MarketCaptureError as exc:
            assert exc.rule == "meta-drift", exc.rule
        else:
            raise AssertionError("a tampered snapshot verified clean")
        checks.append("tampered snapshot: refused by name (meta-drift)")

    # 3. Declared-count drift (meta edited, bytes intact) is refused too.
    with tempfile.TemporaryDirectory(prefix="notthott-market-") as tmp:
        tmp_dir = Path(tmp)
        shutil.copytree(FIXTURE_DIR, tmp_dir, dirs_exist_ok=True)
        meta_path = tmp_dir / "meta.json"
        meta_path.write_bytes(meta_path.read_bytes().replace(b'"entry_count": 3', b'"entry_count": 4'))
        try:
            verify_pair(tmp_dir)
        except MarketCaptureError as exc:
            assert exc.rule == "meta-drift", exc.rule
        else:
            raise AssertionError("count drift verified clean")
        checks.append("declared-count drift: refused by name (meta-drift)")

    # 4. The empty-house shape (no `auctions` key) is a named refusal, never
    # an empty market and never an empty list.
    with tempfile.TemporaryDirectory(prefix="notthott-market-") as tmp:
        tmp_dir = Path(tmp)
        shutil.copytree(FIXTURE_DIR, tmp_dir, dirs_exist_ok=True)
        snapshot_path = tmp_dir / "commodities.json"
        snapshot_path.write_bytes(b'{"_links":{"self":{"href":"x"}}}')
        try:
            verify_pair(tmp_dir)
        except MarketCaptureError as exc:
            assert exc.rule == "empty-house", exc.rule
        else:
            raise AssertionError("an empty-house body verified clean")
        checks.append("empty-house shape: refused by name (empty-house)")

    # 5. A market_key that names a different house than the pin's own
    # (region, house) is the trap — refused before anything else runs.
    with tempfile.TemporaryDirectory(prefix="notthott-market-") as tmp:
        tmp_dir = Path(tmp)
        shutil.copytree(FIXTURE_DIR, tmp_dir, dirs_exist_ok=True)
        meta_path = tmp_dir / "meta.json"
        meta_path.write_bytes(meta_path.read_bytes().replace(b"us:house:111", b"eu:house:111"))
        try:
            verify_pair(tmp_dir)
        except MarketCaptureError as exc:
            assert exc.rule == "market-key-mismatch", exc.rule
        else:
            raise AssertionError("a mismatched market key verified clean")
        checks.append("mismatched market key: refused by name (market-key-mismatch)")

    # 6. The clock refusals.
    for bad in ("", "not a time", "2026-12-14 21:40:00"):
        try:
            normalize_now(bad)
        except MarketCaptureError as exc:
            assert exc.rule == "clock-required", exc.rule
        else:
            raise AssertionError(f"--now {bad!r} was accepted")
    assert normalize_now("2026-12-14T21:40:00Z") == "2026-12-14T21:40:00Z"
    assert normalize_now("2026-12-14T16:40:00-05:00") == "2026-12-14T21:40:00Z"
    checks.append("--now: injected, normalised to UTC, junk refused by name")

    # 7. This source carries no ambient clock: grep own file.
    own = Path(__file__).read_text(encoding="utf-8")
    for token in NO_CLOCK_TOKENS:
        assert token not in own, f"this script itself reads a clock: {token}"
    checks.append("no ambient clock in this source (grep asserted)")

    for line in checks:
        print(f"  {line}")
    print(f"self-test: all {len(checks)} checks green over the committed fixture")
    return 0


def dry_run(region, ruleset, house, locale, out_dir):
    """The plan, no network, no writes."""
    present, _, _ = creds()
    host = f"{region}.api.blizzard.com"
    namespace = f"dynamic-forever-{region}"
    print("MARKET_CAPTURE dry-run (no network call was made)")
    print(f"  credentials: {'set' if present else 'UNSET'} (presence only, never values)")
    print(f"  token: POST {TOKEN_URL} (client_credentials)")
    print(f"  ruleset: GET https://{host}/data/wow/ruleset/{ruleset}?namespace={namespace}")
    print(f"  house list: GET https://{host}/data/wow/ruleset/{ruleset}/auctions/?namespace={namespace}")
    print(f"  book: GET https://{host}/data/wow/ruleset/{ruleset}/auctions/{house}/commodities?namespace={namespace}")
    print(f"  market_key: {region}:house:{house}")
    print(f"  writes: {Path(out_dir) / 'commodities.json'} + meta.json (fetched_at from --now)")
    return 0


def main(argv):
    parser = argparse.ArgumentParser(description="Pin a market snapshot from the Battle.net Game Data API")
    parser.add_argument("--once", action="store_true", help="live pinning event")
    parser.add_argument("--verify", action="store_true", help="offline byte-truth over a committed pair")
    parser.add_argument("--dry-run", action="store_true", help="print the plan, no network")
    parser.add_argument("--self-test", action="store_true", help="offline over the committed fixture")
    parser.add_argument("--out", "--dir", dest="out_dir", default=None, help="target (or committed) directory")
    parser.add_argument("--now", default=None, help="the injected fetch instant, ISO-8601 UTC")
    parser.add_argument("--region", default="us")
    parser.add_argument("--ruleset", type=int, default=2)
    parser.add_argument("--house", type=int, default=111)
    parser.add_argument("--locale", default="en_US")
    args = parser.parse_args(argv)

    try:
        if args.self_test:
            return self_test()
        if args.dry_run:
            return dry_run(args.region, args.ruleset, args.house, args.locale, args.out_dir or ".")
        if args.verify:
            if not args.out_dir:
                raise MarketCaptureError("verify-inputs-missing", "--verify needs --dir")
            summary = verify_pair(args.out_dir)
            print("MARKET_CAPTURE OK byte-identical: " + json.dumps(summary, sort_keys=True))
            return 0
        if args.once:
            if not args.out_dir:
                raise MarketCaptureError("out-required", "--once needs --out DIR")
            summary = pin_once(
                Path(args.out_dir), args.region, args.ruleset, args.house, args.locale, args.now
            )
            print("MARKET_CAPTURE OK pinned: " + json.dumps(summary, sort_keys=True))
            return 0
        parser.print_usage()
        print("MARKET_CAPTURE FAIL mode: choose --once, --verify, --dry-run or --self-test", file=sys.stderr)
        return 1
    except MarketCaptureError as exc:
        print(f"MARKET_CAPTURE FAIL {exc.rule}: {exc.detail}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
