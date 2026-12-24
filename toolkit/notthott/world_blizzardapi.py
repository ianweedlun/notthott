"""Private pilot importer for the Blizzard Battle.net game-data API.

Stdlib only (``urllib`` + ``json`` + ``sqlite3``). Fetches the four
index-driven complete sets named in ``docs/evidence/BLIZZARD-API-COVERAGE.md`` §7 —
achievements, item sets, talent trees and talents — from the US host
under the requested namespace ``static-forever-us`` and writes a
**private** SQLite file outside the repo (default target
``/home/ian/notthott-data/world-blizzardapi-static-1.60.1_70399-forever-us.sqlite``).
No API bodies, tokens or credentials are ever written to git, no Oracle
rows are produced and no display/page/server code is touched.

Credentials are read only from the ``BLIZZARD_CLIENT_ID`` /
``BLIZZARD_CLIENT_SECRET`` environment variables and are never printed,
logged or stored. Every run first resolves the namespace with a live
guard probe: if the resolved ``battlenet-namespace`` is not
``static-1.60.1_70399-forever-us`` the import stops loudly (reporting the
new resolved namespace and build) instead of importing blind. Raw
responses are cached in the caller-supplied private cache directory so
re-runs do not re-burn API quota (the guard probe itself is always live).
"""

from __future__ import annotations

import base64
import hashlib
import json
import os
import sqlite3
import time
import urllib.error
import urllib.parse
import urllib.request
from dataclasses import dataclass, field
from datetime import datetime, timezone
from pathlib import Path
from typing import Any, Callable

SOURCE = "world:blizzardapi"
REQUESTED_NAMESPACE = "static-forever-us"
EXPECTED_RESOLVED_NAMESPACE = "static-1.60.1_70399-forever-us"
EXPECTED_BUILD = "1.60.1_70399"
HOST = "https://us.api.blizzard.com"
TOKEN_URL = "https://oauth.battle.net/token"
LOCALE = "en_US"
GUARD_PATH = "/data/wow/playable-class/index"
DEFAULT_RPS = 10.0

# endpoint -> (index path, index list key); talent-tree is href-driven.
SLICES = (
    ("achievement", "/data/wow/achievement/index", "achievements"),
    ("item-set", "/data/wow/item-set/index", "item_sets"),
    ("talent", "/data/wow/talent/index", "talents"),
    ("talent-tree", "/data/wow/talent-tree/index", None),
)
EXPECTED_COUNTS = {"achievement": 176, "item-set": 163, "talent": 652, "talent-tree": 36}


class BlizzardApiError(ValueError):
    """The API (or its credentials) could not satisfy the import."""


class BuildGuardError(BlizzardApiError):
    """The resolved namespace is not the pinned 70399 build; import refused."""


def build_from_namespace(resolved: str) -> str:
    """``static-1.60.1_70399-forever-us`` -> ``1.60.1_70399`` ('' if unparsable)."""
    parts = (resolved or "").split("-")
    return parts[1] if len(parts) >= 2 and parts[0] == "static" else ""


def get_credentials(env: Any = None) -> tuple[str, str]:
    env = os.environ if env is None else env
    missing = [n for n in ("BLIZZARD_CLIENT_ID", "BLIZZARD_CLIENT_SECRET") if not env.get(n)]
    if missing:
        raise BlizzardApiError(
            "missing required environment variable(s): " + ", ".join(missing)
            + " (set them in the environment; never commit them)"
        )
    return env["BLIZZARD_CLIENT_ID"], env["BLIZZARD_CLIENT_SECRET"]


@dataclass
class RawResponse:
    status: int
    headers: dict[str, str]  # keys lower-cased
    body: bytes


# method, url, headers, body-bytes -> RawResponse
Transport = Callable[[str, str, dict[str, str], bytes | None], RawResponse]


def _urllib_transport(method: str, url: str, headers: dict[str, str], body: bytes | None) -> RawResponse:
    req = urllib.request.Request(url, data=body, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=60) as resp:
            return RawResponse(resp.status, {k.lower(): v for k, v in resp.headers.items()}, resp.read())
    except urllib.error.HTTPError as exc:
        return RawResponse(exc.code, {k.lower(): v for k, v in (exc.headers or {}).items()}, exc.read() or b"")


@dataclass
class FetchRecord:
    endpoint: str
    path: str
    body: bytes
    status: int
    namespace_resolved: str
    schema: str
    schema_revision: str
    retrieved_at: str
    from_cache: bool

    @property
    def sha256(self) -> str:
        return hashlib.sha256(self.body).hexdigest()

    @property
    def build(self) -> str:
        return build_from_namespace(self.namespace_resolved)

    def payload(self) -> Any:
        return json.loads(self.body.decode("utf-8"))


@dataclass
class Client:
    cache_dir: Path
    transport: Transport = _urllib_transport
    sleeper: Callable[[float], None] = time.sleep
    clock: Callable[[], float] = time.monotonic
    wallclock: Callable[[], str] = lambda: datetime.now(timezone.utc).isoformat()
    rps: float = DEFAULT_RPS
    max_retries: int = 5
    host: str = HOST
    _token: str = field(default="", repr=False)
    _last_request_at: float = field(default=0.0, repr=False)
    stats: dict[str, int] = field(default_factory=lambda: {"calls": 0, "cache_hits": 0, "retries_429": 0})

    # -- token ------------------------------------------------------------
    def fetch_token(self, client_id: str, client_secret: str) -> str:
        basic = base64.b64encode(f"{client_id}:{client_secret}".encode()).decode()
        body = urllib.parse.urlencode({"grant_type": "client_credentials"}).encode()
        raw = self._request(
            "POST", TOKEN_URL,
            {"Authorization": f"Basic {basic}", "Content-Type": "application/x-www-form-urlencoded"},
            body, auth=False,
        )
        if raw.status != 200:
            raise BlizzardApiError(f"token request failed with HTTP {raw.status}")
        token = json.loads(raw.body.decode("utf-8")).get("access_token", "")
        if not token:
            raise BlizzardApiError("token response carried no access_token")
        self._token = token
        return token

    # -- low-level request with rate limiting + 429/5xx backoff -----------
    def _throttle(self) -> None:
        if self.rps <= 0:
            return
        wait = (1.0 / self.rps) - (self.clock() - self._last_request_at)
        if self._last_request_at and wait > 0:
            self.sleeper(wait)

    def _request(self, method: str, url: str, headers: dict[str, str], body: bytes | None, *, auth: bool = True) -> RawResponse:
        attempt = 0
        while True:
            self._throttle()
            self._last_request_at = self.clock()
            self.stats["calls"] += 1
            raw = self.transport(method, url, headers, body)
            if raw.status == 429 or 500 <= raw.status < 600:
                if attempt >= self.max_retries:
                    raise BlizzardApiError(f"{method} {urllib.parse.urlparse(url).path} failed with HTTP {raw.status} after retries")
                retry_after = raw.headers.get("retry-after", "")
                try:
                    delay = float(retry_after)
                except ValueError:
                    delay = min(60.0, 2.0 ** attempt)
                if raw.status == 429:
                    self.stats["retries_429"] += 1
                self.sleeper(delay)
                attempt += 1
                continue
            return raw

    # -- cache -------------------------------------------------------------
    def _cache_key(self, path: str) -> str:
        return hashlib.sha256(f"{REQUESTED_NAMESPACE}\n{LOCALE}\n{path}".encode()).hexdigest()

    def _cache_read(self, path: str) -> FetchRecord | None:
        f = self.cache_dir / f"{self._cache_key(path)}.json"
        if not f.exists():
            return None
        try:
            data = json.loads(f.read_text(encoding="utf-8"))
            return FetchRecord(
                endpoint="", path=path, body=base64.b64decode(data["body_b64"]),
                status=int(data["http_status"]), namespace_resolved=data["namespace_resolved"],
                schema=data.get("schema", ""), schema_revision=data.get("schema_revision", ""),
                retrieved_at=data["retrieved_at"], from_cache=True,
            )
        except (OSError, ValueError, KeyError):
            return None

    def _cache_write(self, rec: FetchRecord) -> None:
        self.cache_dir.mkdir(parents=True, exist_ok=True)
        f = self.cache_dir / f"{self._cache_key(rec.path)}.json"
        f.write_text(json.dumps({
            "body_b64": base64.b64encode(rec.body).decode(),
            "http_status": rec.status, "namespace_resolved": rec.namespace_resolved,
            "schema": rec.schema, "schema_revision": rec.schema_revision,
            "retrieved_at": rec.retrieved_at,
        }), encoding="utf-8")

    # -- public fetch --------------------------------------------------------
    def get(self, endpoint: str, path: str, *, use_cache: bool = True) -> FetchRecord:
        if use_cache:
            hit = self._cache_read(path)
            if hit is not None:
                hit.endpoint = endpoint
                self.stats["cache_hits"] += 1
                return hit
        url = f"{self.host}{path}?locale={LOCALE}"
        raw = self._request("GET", url, {
            "Authorization": f"Bearer {self._token}",
            "Battlenet-Namespace": REQUESTED_NAMESPACE,
            "Accept": "application/json",
        }, None)
        if raw.status != 200:
            raise BlizzardApiError(f"GET {path} failed with HTTP {raw.status}")
        rec = FetchRecord(
            endpoint=endpoint, path=path, body=raw.body, status=raw.status,
            namespace_resolved=raw.headers.get("battlenet-namespace", ""),
            schema=raw.headers.get("battlenet-schema", ""),
            schema_revision=raw.headers.get("battlenet-schema-revision", ""),
            retrieved_at=self.wallclock(), from_cache=False,
        )
        self._cache_write(rec)
        return rec

    def guard_probe(self) -> FetchRecord:
        """Always-live namespace resolution; trips loudly on a build change."""
        rec = self.get("playable-class", GUARD_PATH, use_cache=False)
        if rec.namespace_resolved != EXPECTED_RESOLVED_NAMESPACE:
            raise BuildGuardError(
                f"build guard tripped: namespace {REQUESTED_NAMESPACE!r} resolved to "
                f"{rec.namespace_resolved!r} (build {rec.build or 'unknown'}), expected "
                f"{EXPECTED_RESOLVED_NAMESPACE!r} (build {EXPECTED_BUILD}); refusing to import"
            )
        return rec


def _detail_paths(endpoint: str, index_payload: Any) -> list[str]:
    if endpoint == "talent-tree":
        paths = []
        for key in ("spec_talent_trees", "class_talent_trees"):
            for entry in index_payload.get(key, []) or []:
                href = ""
                if isinstance(entry, dict):
                    href = entry.get("href", "") or (entry.get("key") or {}).get("href", "")
                if href:
                    paths.append(urllib.parse.urlparse(href).path)
        return paths
    list_key = dict((e, k) for e, _, k in SLICES)[endpoint]
    return [f"/data/wow/{endpoint}/{e['id']}" for e in index_payload.get(list_key, []) if isinstance(e, dict) and "id" in e]


def import_blizzardapi(
    out: str | Path,
    cache_dir: str | Path,
    *,
    env: Any = None,
    transport: Transport | None = None,
    sleeper: Callable[[float], None] = time.sleep,
    clock: Callable[[], float] = time.monotonic,
    wallclock: Callable[[], str] | None = None,
    rps: float = DEFAULT_RPS,
    retrieved_at: str | None = None,
) -> dict[str, Any]:
    client_id, client_secret = get_credentials(env)
    client = Client(
        cache_dir=Path(cache_dir),
        transport=transport or _urllib_transport,
        sleeper=sleeper, clock=clock, rps=rps,
        wallclock=wallclock or (lambda: retrieved_at or datetime.now(timezone.utc).isoformat()),
    )
    client.fetch_token(client_id, client_secret)
    guard = client.guard_probe()

    records: list[FetchRecord] = [guard]
    counts: dict[str, int] = {}
    index_counts: dict[str, int] = {}
    for endpoint, index_path, _key in SLICES:
        index_rec = client.get(endpoint, index_path)
        records.append(index_rec)
        paths = _detail_paths(endpoint, index_rec.payload())
        index_counts[endpoint] = len(paths)
        fetched = 0
        for path in paths:
            records.append(client.get(endpoint, path))
            fetched += 1
        counts[endpoint] = fetched

    out_path = Path(out)
    out_path.parent.mkdir(parents=True, exist_ok=True)
    tmp = out_path.parent / f".{out_path.name}.tmp-{os.getpid()}"
    try:
        _write_db(tmp, records, counts, index_counts, client.stats, guard)
        os.replace(tmp, out_path)
    finally:
        if tmp.exists():
            tmp.unlink()

    return {
        "source": SOURCE,
        "out": str(out),
        "namespace_requested": REQUESTED_NAMESPACE,
        "namespace_resolved": guard.namespace_resolved,
        "build": guard.build,
        "counts": counts,
        "index_counts": index_counts,
        "expected_counts": dict(EXPECTED_COUNTS),
        "count_mismatches": {k: counts.get(k) for k in EXPECTED_COUNTS if counts.get(k) != EXPECTED_COUNTS[k]},
        "calls": client.stats["calls"],
        "cache_hits": client.stats["cache_hits"],
        "retries_429": client.stats["retries_429"],
        "responses": len(records),
        "sqlite_bytes": out_path.stat().st_size,
    }


def _write_db(path: Path, records: list[FetchRecord], counts: dict, index_counts: dict, stats: dict, guard: FetchRecord) -> None:
    if path.exists():
        path.unlink()
    conn = sqlite3.connect(path)
    try:
        conn.executescript(
            """
            CREATE TABLE api_responses(
                endpoint TEXT NOT NULL, path TEXT NOT NULL,
                namespace_requested TEXT NOT NULL, namespace_resolved TEXT NOT NULL,
                build TEXT NOT NULL, retrieved_at TEXT NOT NULL,
                http_status INTEGER NOT NULL, schema TEXT NOT NULL,
                schema_revision TEXT NOT NULL, response_sha256 TEXT NOT NULL,
                PRIMARY KEY(endpoint, path));
            CREATE TABLE entities(
                endpoint TEXT NOT NULL, entity_id INTEGER, path TEXT NOT NULL,
                response_sha256 TEXT NOT NULL, body_json TEXT NOT NULL,
                PRIMARY KEY(endpoint, path));
            CREATE INDEX entities_endpoint_id ON entities(endpoint, entity_id);
            CREATE TABLE import_meta(key TEXT PRIMARY KEY, value TEXT NOT NULL);
            """
        )
        for rec in records:
            conn.execute(
                "INSERT OR REPLACE INTO api_responses VALUES (?,?,?,?,?,?,?,?,?,?)",
                (rec.endpoint, rec.path, REQUESTED_NAMESPACE, rec.namespace_resolved,
                 rec.build, rec.retrieved_at, rec.status, rec.schema, rec.schema_revision, rec.sha256),
            )
            entity_id = None
            if "/index" not in rec.path:
                try:
                    payload = rec.payload()
                    entity_id = payload.get("id") if isinstance(payload, dict) else None
                except ValueError:
                    entity_id = None
            conn.execute(
                "INSERT OR REPLACE INTO entities VALUES (?,?,?,?,?)",
                (rec.endpoint, entity_id, rec.path, rec.sha256, rec.body.decode("utf-8")),
            )
        meta = {
            "source": SOURCE, "namespace_requested": REQUESTED_NAMESPACE,
            "namespace_resolved": guard.namespace_resolved, "build": guard.build,
            "counts_json": json.dumps(counts, sort_keys=True),
            "index_counts_json": json.dumps(index_counts, sort_keys=True),
            "calls": str(stats["calls"]), "cache_hits": str(stats["cache_hits"]),
            "retries_429": str(stats["retries_429"]),
            "retrieved_at": guard.retrieved_at,
        }
        conn.executemany("INSERT INTO import_meta VALUES (?,?)", sorted(meta.items()))
        conn.commit()
    finally:
        conn.close()
