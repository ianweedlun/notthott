"""Load test the read-only slice without bulk behavior.

Two entry points:

* ``run_load`` — fixed request count, in-process server (used by tests and the
  short prior runs).
* ``run_soak`` — duration-based soak against a real ``notthott serve``
  subprocess, with a documented route mix and optional rate-limit override.

Both fire only detail/search/manifest requests, assert search results stay
capped at 20, and check that /api/v1/export (and the other forbidden paths)
return 404. Neither issues a bulk/export/assets request during the run.
"""

from __future__ import annotations

import argparse
import csv
import hashlib
import itertools
import json
import os
import platform
import socket
import statistics
import subprocess
import sys
import tempfile
import threading
import time
import urllib.error
import urllib.request
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timezone
from pathlib import Path

from notthott.server import DEFAULT_RATE_LIMITS, make_server

FORBIDDEN_PATHS = ("/api/v1/export", "/api/v1/bulk", "/api/v1/assets/icon.png")
ROUTE_PATHS = {
    "manifest": "/api/v1/manifest",
    "item_detail": "/api/v1/items/25",
    "spell_detail": "/api/v1/spells/1",
    "search": "/api/v1/search?q=Worn&limit=20",
    "quest_detail": "/api/v1/quests/6",
    "reputation_factions": "/api/v1/reputation?view=factions&page_size=50",
    "reputation_quests": "/api/v1/reputation?view=quests&page_size=50",
    "faction_page": "/factions/69",
    "faction_detail": "/api/v1/factions/69",
    "faction_quests": "/api/v1/factions/69/quests?page_size=50",
}
DEFAULT_MIX = {"manifest": 0.25, "item_detail": 0.25, "spell_detail": 0.25, "search": 0.25}


def _one(port: int, path: str) -> tuple[int, float, str]:
    url = f"http://127.0.0.1:{port}{path}"
    started = time.perf_counter()
    try:
        with urllib.request.urlopen(url, timeout=30) as resp:
            body = resp.read().decode()
            return resp.status, time.perf_counter() - started, body
    except urllib.error.HTTPError as exc:
        body = exc.read().decode()
        exc.close()
        return exc.code, time.perf_counter() - started, body


def _sha256(path: str) -> str:
    digest = hashlib.sha256()
    with open(path, "rb") as fh:
        for chunk in iter(lambda: fh.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


def _percentile(ordered: list[float], q: float) -> float:
    if not ordered:
        return 0.0
    return ordered[min(len(ordered) - 1, max(0, int(round(q * (len(ordered) - 1)))))]


def _latency_stats(latencies: list[float]) -> dict[str, float | int]:
    if not latencies:
        return {"n": 0, "p50": 0.0, "p95": 0.0, "max": 0.0, "mean": 0.0}
    ordered = sorted(latencies)
    return {
        "n": len(ordered),
        "p50": round(_percentile(ordered, 0.50) * 1000, 3),
        "p95": round(_percentile(ordered, 0.95) * 1000, 3),
        "max": round(max(ordered) * 1000, 3),
        "mean": round(statistics.fmean(ordered) * 1000, 3),
    }


def _free_port() -> int:
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as sock:
        sock.bind(("127.0.0.1", 0))
        return int(sock.getsockname()[1])


def _wait_ready(port: int, process: subprocess.Popen, timeout: float = 30.0) -> None:
    deadline = time.monotonic() + timeout
    url = f"http://127.0.0.1:{port}/api/v1/manifest"
    while time.monotonic() < deadline:
        if process.poll() is not None:
            raise RuntimeError(f"server exited early with code {process.returncode}")
        try:
            with urllib.request.urlopen(url, timeout=1) as resp:
                if resp.status == 200:
                    return
        except (urllib.error.URLError, OSError):
            pass
        time.sleep(0.05)
    raise RuntimeError("server did not become ready in time")


def run_soak(
    db_path: str,
    duration_s: float,
    concurrency: int,
    search_term: str = "Worn",
    fts_db: str | None = None,
    rate_limits: dict[str, int] | None = None,
    mix: dict[str, float] | None = None,
    csv_path: str | None = None,
    label: str = "soak",
    fail_on_429: bool = False,
    server_python: str | None = None,
    oracle_db: str | None = None,
) -> dict:
    """Run a read-only soak against a real ``notthott serve`` process.

    The server runs as its own process (CLI, real port, real access log) so the
    client does not share the server's process/GIL. Only GET requests to the
    four documented read routes are sent; forbidden paths are never requested
    during the soak and are checked once afterwards with a 404 assertion.

    ``rate_limits`` is a harness override merged over the shipped defaults.
    Passing it is explicit and recorded in the report: it measures DB/HTTP
    capacity, not the per-IP ceiling that the defaults impose.
    """
    if duration_s <= 0 or concurrency <= 0:
        raise ValueError("duration_s and concurrency must be positive")
    mix = dict(DEFAULT_MIX if mix is None else mix)
    if abs(sum(mix.values()) - 1.0) > 1e-6:
        raise ValueError("mix weights must sum to 1")
    unknown = set(mix) - set(ROUTE_PATHS)
    if unknown:
        raise ValueError(f"unknown routes in mix: {sorted(unknown)}")

    # Deterministic low-discrepancy schedule (golden-ratio stride), so the
    # mix stays interleaved instead of collapsing onto one route for a while.
    bounds: list[tuple[float, str]] = []
    cumulative = 0.0
    for route, weight in mix.items():
        cumulative += weight
        bounds.append((cumulative, route))
    phi = 0.6180339887498949
    units: list[str] = []
    for i in range(1000):
        x = (i * phi) % 1.0
        units.append(next(route for bound, route in bounds if x < bound))
    if not units:
        raise ValueError("mix is empty")

    db_path = str(Path(db_path).resolve())
    sha_before = _sha256(db_path)
    with tempfile.TemporaryDirectory() as tmp:
        audit = str(Path(tmp) / "corrections.jsonl")
        log = str(Path(tmp) / "access.jsonl")
        port = _free_port()
        cmd = [
            server_python or sys.executable,
            *(["-m", "notthott"] if not server_python else []),
            "serve",
            "--db",
            db_path,
            "--audit",
            audit,
            "--log",
            log,
            "--host",
            "127.0.0.1",
            "--port",
            str(port),
        ]
        if fts_db:
            cmd.extend(["--fts-db", str(Path(fts_db).resolve())])
        if oracle_db:
            cmd.extend(["--oracle", str(Path(oracle_db).resolve())])
        if rate_limits:
            cmd.extend(["--rate-limits", json.dumps(rate_limits, sort_keys=True)])
        env = dict(os.environ)
        toolkit_dir = str(Path(__file__).resolve().parents[1])
        env["PYTHONPATH"] = toolkit_dir + (os.pathsep + env["PYTHONPATH"] if env.get("PYTHONPATH") else "")
        process = subprocess.Popen(
            cmd,
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
            text=True,
            env=env,
        )
        try:
            _wait_ready(port, process)
            deadline = time.monotonic() + duration_s
            counter = itertools.count()
            lock = threading.Lock()
            records: list[tuple[str, int, float, int | None]] = []
            timestamps: list[float] = []
            started = time.monotonic()

            def worker() -> None:
                while True:
                    with lock:
                        index = next(counter, None)
                        if index is None or time.monotonic() >= deadline:
                            return
                        route = units[index % len(units)]
                        path = ROUTE_PATHS[route]
                    status, latency, body = _one(port, path)
                    search_count = None
                    if route == "search" and status == 200:
                        try:
                            search_count = int(json.loads(body).get("count", -1))
                        except (json.JSONDecodeError, AttributeError):
                            search_count = -1
                    t_offset = time.monotonic() - started
                    with lock:
                        records.append((route, status, latency, search_count))
                        timestamps.append(t_offset)

            threads = [threading.Thread(target=worker, daemon=True) for _ in range(concurrency)]
            for thread in threads:
                thread.start()
            for thread in threads:
                thread.join(timeout=max(5.0, duration_s + 30))
            actual = time.monotonic() - started

            forbidden_status = {path: _one(port, path)[0] for path in FORBIDDEN_PATHS}
        finally:
            if process.poll() is None:
                process.terminate()
                try:
                    process.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    process.kill()
                    process.wait(timeout=5)
            process.stdout.close()

    sha_after = _sha256(db_path)

    routes = sorted(ROUTE_PATHS)
    statuses = [r[1] for r in records]
    latencies = [r[2] for r in records]
    per_route: dict[str, dict[str, object]] = {}
    for route in routes:
        route_records = [r for r in records if r[0] == route]
        route_lat = [r[2] for r in route_records]
        counts = Counter(r[1] for r in route_records)
        per_route[route] = {
            "requests": len(route_records),
            "status_counts": {str(s): counts[s] for s in sorted(counts)},
            "latency_ms": _latency_stats(route_lat),
        }

    search_counts = [r[3] for r in records if r[0] == "search" and r[3] is not None]
    cap_violations = sum(1 for count in search_counts if count > 20)
    errors = sum(1 for s in statuses if s not in (200, 429))
    server_errors = sum(1 for s in statuses if s >= 500)
    rate_limited = sum(1 for s in statuses if s == 429)
    forbidden_ok = all(code == 404 for code in forbidden_status.values())
    ok_latencies = [r[2] for r in records if r[1] == 200]
    ok = (
        errors == 0
        and cap_violations == 0
        and forbidden_ok
        and len(records) > 0
        and (rate_limited == 0 or not fail_on_429)
    )

    if csv_path:
        Path(csv_path).parent.mkdir(parents=True, exist_ok=True)
        with Path(csv_path).open("w", encoding="utf-8", newline="") as fh:
            writer = csv.writer(fh)
            writer.writerow(["t_offset_s", "route", "status", "latency_ms", "search_count"])
            for (route, status, latency, count), t_offset in zip(records, timestamps):
                writer.writerow([f"{t_offset:.3f}", route, status, f"{latency * 1000:.3f}", "" if count is None else count])

    return {
        "label": label,
        "generated_at": datetime.now(timezone.utc).isoformat(timespec="seconds"),
        "tool": "validation.loadtest.run_soak",
        "python": platform.python_version(),
        "server_command": cmd,
        "db": {
            "path": db_path,
            "bytes": Path(db_path).stat().st_size,
            "sha256_before": sha_before,
            "sha256_after": sha_after,
            "read_only_unchanged": sha_before == sha_after,
        },
        "config": {
            "duration_s": duration_s,
            "actual_duration_s": round(actual, 3),
            "concurrency": concurrency,
            "mix": mix,
            "rate_limits": {**DEFAULT_RATE_LIMITS, **(rate_limits or {})},
            "rate_limits_raised": bool(rate_limits),
            "fail_on_429": fail_on_429,
            "fts_backend": "fts5" if fts_db else "like",
            "search_term": search_term,
            "forbidden_paths_checked": list(FORBIDDEN_PATHS),
        },
        "requests_made": len(records),
        "achieved_rps": round(len(records) / actual, 3) if actual else 0.0,
        "status_counts": dict(sorted(Counter(statuses).items())),
        "route_status_counts": per_route,
        "latency_ms": _latency_stats(latencies),
        "latency_ms_ok": _latency_stats([r[2] for r in records if r[1] == 200]),
        "errors": errors,
        "server_errors": server_errors,
        "rate_limited": rate_limited,
        "error_rate": round(errors / len(records), 6) if records else 0.0,
        "search_counts_max": max(search_counts) if search_counts else 0,
        "search_cap_violations": cap_violations,
        "search_counts_within_cap": cap_violations == 0,
        "forbidden_paths_status": forbidden_status,
        "forbidden_negative_check": {
            "path": "/api/v1/export",
            "status": forbidden_status.get("/api/v1/export"),
        },
        "forbidden_requests_made": 0,
        "ok": ok,
    }


def run_load(db_path: str, requests: int, concurrency: int, search_term: str, fts_db: str | None = None) -> dict:
    """Fixed-count, in-process load (kept for tests and short prior runs)."""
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
            forbidden_status = {path: _one(port, path)[0] for path in FORBIDDEN_PATHS}
            errors = [s for s in statuses if s != 200]
            ordered = sorted(latencies)

            return {
                "requests": requests,
                "concurrency": concurrency,
                "search_backend": "fts5" if fts_db else "like",
                "status_counts": dict(sorted(Counter(statuses).items())),
                "latency_ms": _latency_stats(latencies),
                "errors": len(errors),
                "search_counts_max": max(search_counts) if search_counts else 0,
                "search_counts_within_cap": all(count <= 20 for count in search_counts),
                "forbidden_paths_status": forbidden_status,
                "forbidden_negative_check": {"path": "/api/v1/export", "status": forbidden_negative[0]},
                "forbidden_paths": list(FORBIDDEN_PATHS),
                "forbidden_requests_made": 0,
            }
        finally:
            httpd.shutdown()
            httpd.server_close()
            thread.join(timeout=5)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Load/soak the read-only slice (no bulk/export/assets)")
    parser.add_argument("--db", required=True)
    parser.add_argument("--requests", type=int, default=None, help="fixed request count (mutually exclusive with --duration)")
    parser.add_argument("--duration", type=float, default=None, help="soak duration in seconds (mutually exclusive with --requests)")
    parser.add_argument("--concurrency", type=int, default=10)
    parser.add_argument("--search-term", default="Worn")
    parser.add_argument("--fts-db", default=None, help="optional FTS5 sidecar for the load test")
    parser.add_argument("--oracle", default=None, help="optional Oracle synthesis DB for reputation/faction routes")
    parser.add_argument("--rate-limits", default=None, help="JSON object merged over DEFAULT_RATE_LIMITS, e.g. '{\"search\": 100000}'")
    parser.add_argument("--mix", default=None, help="JSON object route->weight summing to 1")
    parser.add_argument("--csv", default=None, help="optional per-request CSV path")
    parser.add_argument("--out", default="loadtest.json")
    parser.add_argument("--label", default="loadtest")
    parser.add_argument("--fail-on-429", action="store_true", help="treat any 429 as a failure")
    args = parser.parse_args(argv)

    if (args.requests is None) == (args.duration is None):
        parser.error("give exactly one of --requests or --duration")

    rate_limits = json.loads(args.rate_limits) if args.rate_limits else None
    mix = json.loads(args.mix) if args.mix else None

    if args.requests is not None:
        report = run_load(args.db, args.requests, args.concurrency, args.search_term, args.fts_db)
        report["label"] = args.label
    else:
        report = run_soak(
            args.db,
            args.duration,
            args.concurrency,
            args.search_term,
            args.fts_db,
            rate_limits,
            mix,
            args.csv,
            args.label,
            args.fail_on_429,
            None,
            args.oracle,
        )
    Path(args.out).parent.mkdir(parents=True, exist_ok=True)
    Path(args.out).write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(report, indent=2))
    ok = (
        report["errors"] == 0
        and report["search_counts_within_cap"]
        and report["forbidden_negative_check"]["status"] == 404
        and all(code == 404 for code in report.get("forbidden_paths_status", {}).values())
        and (report["rate_limited"] == 0 or not args.fail_on_429)
    )
    return 0 if ok else 1


if __name__ == "__main__":
    sys.exit(main())