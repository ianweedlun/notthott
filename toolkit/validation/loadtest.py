"""Load test the read-only slice without bulk behavior.

Fires only detail/search/manifest requests, asserts search results stay capped,
and checks that /api/v1/export still returns 404. Reports latency and errors.
"""

from __future__ import annotations

import argparse
import json
import statistics
import sys
import tempfile
import threading
import time
import urllib.error
import urllib.request
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from notthott.server import make_server

FORBIDDEN_PATHS = ("/api/v1/export", "/api/v1/bulk", "/api/v1/assets")


def _one(port: int, path: str) -> tuple[int, float, str]:
    url = f"http://127.0.0.1:{port}{path}"
    started = time.perf_counter()
    try:
        with urllib.request.urlopen(url, timeout=10) as resp:
            body = resp.read().decode()
            return resp.status, time.perf_counter() - started, body
    except urllib.error.HTTPError as exc:
        body = exc.read().decode()
        exc.close()
        return exc.code, time.perf_counter() - started, body


def run_load(db_path: str, requests: int, concurrency: int, search_term: str, fts_db: str | None = None) -> dict:
    with tempfile.TemporaryDirectory() as tmp:
        audit = str(Path(tmp) / "corrections.jsonl")
        log = str(Path(tmp) / "access.jsonl")
        httpd = make_server(
            db_path,
            audit,
            "127.0.0.1",
            0,
            rate_limits={
                "page": 100_000,
                "search": 100_000,
                "item_detail": 100_000,
                "spell_detail": 100_000,
                "manifest": 100_000,
            },
            log_path=log,
            fts_db=fts_db,
        )
        port = httpd.server_address[1]
        thread = threading.Thread(target=httpd.serve_forever, daemon=True)
        thread.start()
        try:
            paths = [
                "/api/v1/manifest",
                "/api/v1/items/25",
                "/api/v1/spells/1",
                f"/api/v1/search?q={search_term}&limit=20",
            ]
            with ThreadPoolExecutor(max_workers=concurrency) as pool:
                results = list(pool.map(lambda i: _one(port, paths[i % len(paths)]), range(requests)))

            statuses = [r[0] for r in results]
            latencies = [r[1] for r in results]
            search_counts = []
            for status, _, body in results:
                if status != 200:
                    continue
                try:
                    payload = json.loads(body)
                except json.JSONDecodeError:
                    continue
                if "count" in payload:
                    search_counts.append(int(payload["count"]))

            forbidden_negative = _one(port, "/api/v1/export")
            errors = [s for s in statuses if s != 200]
            ordered = sorted(latencies)

            def pct(q: float) -> float:
                return ordered[min(len(ordered) - 1, max(0, int(round(q * (len(ordered) - 1)))))]

            return {
                "requests": requests,
                "concurrency": concurrency,
                "search_backend": "fts5" if fts_db else "like",
                "status_counts": {str(s): statuses.count(s) for s in sorted(set(statuses))},
                "latency_ms": {
                    "p50": round(pct(0.50) * 1000, 3),
                    "p95": round(pct(0.95) * 1000, 3),
                    "max": round(max(latencies) * 1000, 3),
                    "mean": round(statistics.fmean(latencies) * 1000, 3),
                },
                "errors": len(errors),
                "search_counts_max": max(search_counts) if search_counts else 0,
                "search_counts_within_cap": all(count <= 20 for count in search_counts),
                "forbidden_negative_check": {"path": "/api/v1/export", "status": forbidden_negative[0]},
                "forbidden_paths": list(FORBIDDEN_PATHS),
                "forbidden_requests_made": 0,
            }
        finally:
            httpd.shutdown()
            httpd.server_close()
            thread.join(timeout=5)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Load test the read-only slice (no bulk/export/assets)")
    parser.add_argument("--db", required=True)
    parser.add_argument("--requests", type=int, default=100)
    parser.add_argument("--concurrency", type=int, default=10)
    parser.add_argument("--search-term", default="Worn")
    parser.add_argument("--fts-db", default=None, help="optional FTS5 sidecar for the load test")
    parser.add_argument("--out", default="loadtest.json")
    args = parser.parse_args(argv)

    report = run_load(args.db, args.requests, args.concurrency, args.search_term, args.fts_db)
    Path(args.out).parent.mkdir(parents=True, exist_ok=True)
    Path(args.out).write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(report, indent=2))
    ok = (
        report["errors"] == 0
        and report["search_counts_within_cap"]
        and report["forbidden_negative_check"]["status"] == 404
    )
    return 0 if ok else 1


if __name__ == "__main__":
    sys.exit(main())
