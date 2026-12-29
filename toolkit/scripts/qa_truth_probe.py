#!/usr/bin/env python3
"""Ground-truth accuracy probe for Notthott (falsifiable player facts).

Reads a versioned ground-truth fixture (default
``toolkit/validation/qa-ground-truth-v1.json``) and probes a live or preview
HTTP base (default ``https://notthott.bot``) using only the standard library
(``urllib.request``). No browser, no LLM, no database access.

Contract
--------
stdout is one line per check::

    PASS <id>
    FAIL <id>: <measured vs expected>

followed by exactly one summary line::

    truth_gate total=N passed=X failed=Y

Exit code 0 only when ``failed == 0``; otherwise exit 1. Fixture/usage errors
exit 2.

Disclaimers never pass
----------------------
A response that says "not a complete list", "partial crowd-sourced slice",
or carries any provenance caveat is still evaluated against every count, ID
and forbidden-substring expectation as served. Nothing is stripped, skipped,
down-weighted or whitelisted because the body hedges. A wrong trainer list
with an honest disclaimer is a FAIL.

Politeness
----------
Per-request timeout <= 15 s with one retry on network/5xx/429 errors; 0.5 s
spacing between distinct requests; at most 25 HTTP requests per run (responses
are cached per URL within a run).
"""
from __future__ import annotations

import argparse
import datetime as _dt
import json
import re
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

DEFAULT_FIXTURE = Path(__file__).resolve().parents[1] / "validation" / "qa-ground-truth-v1.json"
API_ASK_PATH = "/api/v1/ask"
USER_AGENT = "notthott-qa-truth-probe/1 (+https://notthott.bot)"
KNOWN_KINDS = (
    "ask_trainers",
    "ask_fact",
    "ask_no_trainers",
    "page_or_api",
    "manifest",
)
_MISSING = object()


class FetchResult:
    """One cached HTTP response (or transport error)."""

    __slots__ = ("url", "status", "body", "error")

    def __init__(self, url: str, status: int | None, body: str, error: str | None):
        self.url = url
        self.status = status
        self.body = body
        self.error = error

    @property
    def ok(self) -> bool:
        return self.error is None and self.status is not None and 200 <= self.status < 300


class Fetcher:
    """Polite stdlib HTTP GET with per-URL cache, retry-once and a hard cap."""

    def __init__(self, base: str, timeout: float = 15.0, spacing: float = 0.5,
                 max_requests: int = 25, sleep=time.sleep):
        self.base = base.rstrip("/")
        self.timeout = timeout
        self.spacing = spacing
        self.max_requests = max_requests
        self._sleep = sleep
        self._cache: dict[str, FetchResult] = {}
        self.requests = 0

    def get(self, path: str, params: dict | None = None) -> FetchResult:
        if not path.startswith("/"):
            path = "/" + path
        if params:
            path = path + "?" + urllib.parse.urlencode(params)
        if path in self._cache:
            return self._cache[path]
        if self.requests >= self.max_requests:
            res = FetchResult(self.base + path, None, "",
                              f"request budget exceeded ({self.max_requests} requests)")
            self._cache[path] = res
            return res
        if self.requests > 0 and self.spacing > 0:
            self._sleep(self.spacing)
        self.requests += 1
        url = self.base + path
        last_error = "request failed"
        for attempt in range(2):  # first try + one retry
            req = urllib.request.Request(url, headers={
                "User-Agent": USER_AGENT,
                "Accept": "application/json, text/html;q=0.9, */*;q=0.8",
            })
            try:
                with urllib.request.urlopen(req, timeout=self.timeout) as resp:
                    raw = resp.read()
                    body = raw.decode("utf-8", errors="replace")
                    status = getattr(resp, "status", None) or resp.getcode()
                    res = FetchResult(url, int(status), body, None)
                    self._cache[path] = res
                    return res
            except urllib.error.HTTPError as exc:
                err_body = ""
                try:
                    err_body = exc.read().decode("utf-8", errors="replace")
                except Exception:
                    pass
                try:
                    exc.close()
                except Exception:
                    pass
                last_error = f"HTTP {exc.code}"
                if exc.code in (408, 429, 500, 502, 503, 504) and attempt == 0:
                    continue
                res = FetchResult(url, exc.code, err_body, f"HTTP {exc.code}")
                self._cache[path] = res
                return res
            except (urllib.error.URLError, TimeoutError, OSError) as exc:
                last_error = f"network error: {exc}"
                if attempt == 0:
                    continue
        res = FetchResult(url, None, "", last_error)
        self._cache[path] = res
        return res


# --------------------------------------------------------------------------
# Small helpers
# --------------------------------------------------------------------------

def _dig(payload, dotted: str):
    """Resolve a dotted path in nested dicts; returns _MISSING when absent."""
    cur = payload
    for part in dotted.split("."):
        if isinstance(cur, dict) and part in cur:
            cur = cur[part]
        else:
            return _MISSING
    return cur


def _walk(obj, prefix: str = ""):
    """Yield (dotted_path, value) for every node, depth first."""
    if isinstance(obj, dict):
        for key, val in obj.items():
            path = f"{prefix}.{key}" if prefix else str(key)
            yield path, val
            yield from _walk(val, path)
    elif isinstance(obj, list):
        for idx, val in enumerate(obj):
            yield f"{prefix}[{idx}]", val
            yield from _walk(val, f"{prefix}[{idx}]")


def _is_int(val) -> bool:
    return isinstance(val, int) and not isinstance(val, bool)


def resolve_trainer_count(payload, count_candidates, list_candidates):
    """Return (field_path, count, error). Locates the taught-by count robustly.

    Tries the fixture's explicit field candidates, then falls back to any
    ``*taught_by_total`` / ``*trainer_count`` integer or ``*taught_by`` list
    so a renamed API field is still found (and its name reported).
    """
    count_candidates = list(count_candidates or [])
    list_candidates = list(list_candidates or [])
    for path in count_candidates:
        val = _dig(payload, path)
        if _is_int(val):
            return path, val, None
    for path, val in _walk(payload):
        leaf = path.rsplit(".", 1)[-1]
        if leaf in ("taught_by_total", "trainer_count", "trainers_total") and _is_int(val):
            return path, val, None
    for path in list_candidates:
        val = _dig(payload, path)
        if isinstance(val, list):
            return path, len(val), None
    for path, val in _walk(payload):
        leaf = path.rsplit(".", 1)[-1]
        if leaf in ("taught_by", "trainers") and isinstance(val, list):
            return path, len(val), None
    tried = ", ".join(count_candidates + list_candidates)
    return None, None, f"no trainer count field found (tried: {tried})"


def _ask_measure(payload: dict) -> dict:
    """Extract trainer IDs/count from an /api/v1/ask envelope."""
    view = payload.get("view") if isinstance(payload.get("view"), dict) else {}
    rows = view.get("rows") if isinstance(view.get("rows"), list) else []
    ids: list[int] = []
    for row in rows:
        if not isinstance(row, dict):
            continue
        nid = row.get("npc_id", row.get("id"))
        if _is_int(nid):
            ids.append(nid)
    total = view.get("total_matching")
    if not _is_int(total):
        total = None
        for entry in payload.get("trace") or []:
            match = re.match(r"count\s*·\s*(\d+)", str(entry))
            if match:
                total = int(match.group(1))
                break
    if total is None:
        total = len(ids) if rows else 0
    return {
        "trainer_ids": ids,
        "trainer_count": total,
        "rows_len": len(ids),
        "rows_present": bool(rows),
        "truncated": bool(view.get("truncated")),
    }


def check_spell_id(payload: dict, expected: int, main: str, body: str) -> str | None:
    """Fail unless the answer resolved to ``expected`` spell ID."""
    traces = [str(t) for t in (payload.get("trace") or [])]
    found = None
    for entry in traces:
        match = re.search(r"spell\s*·\s*(\d+)", entry) or re.search(r"spell\s*#(\d+)", entry)
        if match:
            found = int(match.group(1))
            break
    if found is None:
        match = re.search(r"\(#(\d+)\)", main + " " + body)
        if match:
            found = int(match.group(1))
    if found is None:
        return f"expected_spell_id={expected} not found in trace/main (trace={traces[:3]})"
    if found != expected:
        return f"resolved_spell_id={found} != expected_spell_id={expected}"
    return None


def html_trainer_row_count(html_text: str):
    """Count trainer table rows on a spell page; returns (count, method)."""
    tables = re.findall(
        r'<table\b[^>]*class="[^"]*trainers-table[^"]*"[^>]*>.*?</table>',
        html_text, flags=re.S | re.I)
    if not tables:
        section = re.search(
            r'<section\b[^>]*data-section="spell-trainers"[^>]*>.*?</section>',
            html_text, flags=re.S | re.I)
        if section:
            tables = re.findall(r"<table\b.*?</table>", section.group(0), flags=re.S | re.I)[:1]
    if tables:
        table = tables[0]
        tbody = re.search(r"<tbody\b.*?</tbody>", table, flags=re.S | re.I)
        if tbody:
            return len(re.findall(r"<tr\b", tbody.group(0), flags=re.I)), "trainers-table tbody"
        thead = re.search(r"<thead\b.*?</thead>", table, flags=re.S | re.I)
        rows = len(re.findall(r"<tr\b", table, flags=re.I))
        if thead:
            rows -= len(re.findall(r"<tr\b", thead.group(0), flags=re.I))
        return max(rows, 0), "trainers-table"
    section = re.search(
        r'<section\b[^>]*data-section="spell-trainers"[^>]*>.*?</section>',
        html_text, flags=re.S | re.I)
    if section:
        links = re.findall(r'href="/npcs/(\d+)"', section.group(0))
        if links:
            return len(set(links)), "spell-trainers npc links"
    return None, "no trainers table/section found in HTML"


def _json_or_fail(fr: FetchResult, label: str):
    if fr.error:
        return None, f"{label}: {fr.error}"
    try:
        return json.loads(fr.body), None
    except (ValueError, TypeError) as exc:
        return None, f"{label}: non-JSON response ({exc})"


def _short_list(items, limit: int = 8) -> str:
    shown = ", ".join(str(x) for x in items[:limit])
    if len(items) > limit:
        shown += f", +{len(items) - limit} more"
    return f"[{shown}]"


# --------------------------------------------------------------------------
# Check evaluators — each returns (problems: list[str], measured: dict)
# --------------------------------------------------------------------------

def _collect_source_strings(obj, key=""):
    """Collect string values under source/provenance-ish keys recursively."""
    out = []
    if isinstance(obj, dict):
        for k, v in obj.items():
            out.extend(_collect_source_strings(v, str(k).lower()))
    elif isinstance(obj, list):
        for el in obj:
            out.extend(_collect_source_strings(el, key))
    elif isinstance(obj, str) and any(
            tok in key for tok in ("source", "layer", "provenance", "attribution")):
        out.append(obj)
    return out


def eval_ask_trainers(check: dict, fetcher: Fetcher):
    expected = check.get("expect", {})
    problems: list[str] = []
    measured: dict = {}
    fr = fetcher.get(API_ASK_PATH, {"q": check["query"]})
    payload, err = _json_or_fail(fr, f"GET {API_ASK_PATH}")
    if err:
        return [err], measured
    if not isinstance(payload, dict):
        return ["ask response is not a JSON object"], measured

    main = str(payload.get("main") or "")
    body = str(payload.get("body") or "")
    text = main + "\n" + body
    status = payload.get("status")
    measured["status"] = status
    measured["intent"] = payload.get("intent")

    exp_status = expected.get("expected_status")
    if exp_status and status != exp_status:
        problems.append(f"status={status!r} != expected {exp_status!r}")

    exp_sid = expected.get("expected_spell_id")
    if exp_sid is not None:
        sid_problem = check_spell_id(payload, exp_sid, main, body)
        if sid_problem:
            problems.append(sid_problem)

    metrics = _ask_measure(payload)
    count = metrics["trainer_count"]
    ids = metrics["trainer_ids"]
    measured.update({
        "trainer_count": count,
        "rows_len": metrics["rows_len"],
        "npc_ids": ids,
    })

    min_count = expected.get("min_trainer_count")
    if min_count is not None and count < min_count:
        problems.append(f"trainer_count={count} < min_trainer_count={min_count}")
    if (metrics["rows_present"] and not metrics["truncated"] and _is_int(count)
            and metrics["rows_len"] != count):
        problems.append(
            f"view rows={metrics['rows_len']} != total_matching={count}")

    id_set = set(ids)
    must_include = expected.get("must_include_npc_ids") or []
    missing = [nid for nid in must_include if nid not in id_set]
    if missing:
        measured["missing_npc_ids"] = missing
        problems.append(
            f"missing_npc_ids={_short_list(missing)} "
            f"({len(missing)}/{len(must_include)} missing)")

    forbidden_present = []
    for fid in expected.get("forbid_npc_ids") or []:
        if fid in id_set:
            forbidden_present.append(fid)
            problems.append(f"forbidden_npc_id={fid} present in answer")
    if forbidden_present:
        measured["forbidden_npc_ids_present"] = forbidden_present

    lowered = text.lower()
    for sub in expected.get("forbid_main_or_body_substrings") or []:
        if sub.lower() in lowered:
            problems.append(f"forbidden_substring={sub!r} present in main/body")
    forbid_src = expected.get("forbid_source_substrings") or []
    if forbid_src:
        src_strings = _collect_source_strings(payload)
        for sub in forbid_src:
            hits = [s for s in src_strings if sub.lower() in s.lower()]
            if hits:
                problems.append(
                    f"forbidden_source_substring={sub!r} present in sources/provenance")

    cross = check.get("cross_surface")
    if cross:
        api_path = cross["api_path"]
        api_fr = fetcher.get(api_path)
        api_payload, api_err = _json_or_fail(api_fr, f"GET {api_path}")
        if api_err:
            problems.append(f"cross_surface {api_err}")
        elif not isinstance(api_payload, dict):
            problems.append(f"cross_surface: {api_path} is not a JSON object")
        else:
            field, api_count, count_err = resolve_trainer_count(
                api_payload,
                cross.get("count_field_candidates"),
                cross.get("list_field_candidates"),
            )
            if count_err:
                problems.append(f"cross_surface {api_path}: {count_err}")
            else:
                measured["cross_surface_api_path"] = api_path
                measured["cross_surface_field"] = field
                measured["cross_surface_count"] = api_count
                if api_count != count:
                    problems.append(
                        f"cross_surface mismatch: ask trainer_count={count} vs "
                        f"{api_path} {field}={api_count}")
    return problems, measured


def eval_ask_fact(check: dict, fetcher: Fetcher):
    expected = check.get("expect", {})
    problems: list[str] = []
    measured: dict = {}
    fr = fetcher.get(API_ASK_PATH, {"q": check["query"]})
    payload, err = _json_or_fail(fr, f"GET {API_ASK_PATH}")
    if err:
        return [err], measured
    if not isinstance(payload, dict):
        return ["ask response is not a JSON object"], measured
    main = str(payload.get("main") or "")
    body = str(payload.get("body") or "")
    text = main + "\n" + body
    status = payload.get("status")
    measured["status"] = status
    measured["main"] = main
    measured["intent"] = payload.get("intent")

    exp_status = expected.get("expected_status")
    if exp_status and status != exp_status:
        problems.append(f"status={status!r} != expected {exp_status!r}")
    exp_intent = expected.get("expected_intent")
    if exp_intent and payload.get("intent") != exp_intent:
        problems.append(f"intent={payload.get('intent')!r} != expected {exp_intent!r}")
    exp_sid = expected.get("expected_spell_id")
    if exp_sid is not None:
        sid_problem = check_spell_id(payload, exp_sid, main, body)
        if sid_problem:
            problems.append(sid_problem)
    lowered = text.lower()
    for sub in expected.get("must_contain_substrings") or []:
        if sub.lower() not in lowered:
            problems.append(f"missing expected substring={sub!r} in main/body")
    for sub in expected.get("forbid_main_or_body_substrings") or []:
        if sub.lower() in lowered:
            problems.append(f"forbidden_substring={sub!r} present in main/body")
    return problems, measured


def eval_ask_no_trainers(check: dict, fetcher: Fetcher):
    expected = check.get("expect", {})
    problems: list[str] = []
    measured: dict = {}
    fr = fetcher.get(API_ASK_PATH, {"q": check["query"]})
    payload, err = _json_or_fail(fr, f"GET {API_ASK_PATH}")
    if err:
        return [err], measured
    if not isinstance(payload, dict):
        return ["ask response is not a JSON object"], measured
    main = str(payload.get("main") or "")
    body = str(payload.get("body") or "")
    text = main + "\n" + body
    measured["status"] = payload.get("status")
    measured["main"] = main

    exp_sid = expected.get("expected_spell_id")
    if exp_sid is not None:
        sid_problem = check_spell_id(payload, exp_sid, main, body)
        if sid_problem:
            problems.append(sid_problem)

    metrics = _ask_measure(payload)
    count = metrics["trainer_count"]
    measured["trainer_count"] = count
    measured["npc_ids"] = metrics["trainer_ids"]
    max_count = expected.get("max_trainer_count", 0)
    if count > max_count:
        problems.append(
            f"trainer_count={count} > max_trainer_count={max_count} "
            f"(innate spell overclaims trainers)")
    if metrics["trainer_ids"]:
        problems.append(f"trainer rows present for innate spell: {_short_list(metrics['trainer_ids'])}")

    pattern = expected.get("forbid_main_or_body_regex")
    if pattern:
        match = re.search(pattern, text, flags=re.I)
        if match:
            problems.append(
                f"main/body claims trainers ({match.group(0)!r}) for a spell nobody teaches")
    for sub in expected.get("forbid_main_or_body_substrings") or []:
        if sub.lower() in text.lower():
            problems.append(f"forbidden_substring={sub!r} present in main/body")
    return problems, measured


def _collect_learn_fields(payload):
    """Return [(path, value)] for every item learn-source field in the payload."""
    out = []
    for path, val in _walk(payload):
        leaf = path.rsplit(".", 1)[-1]
        if "[" in leaf:
            continue
        if "learn" in leaf.lower() and isinstance(val, (list, dict)):
            out.append((path, val))
    return out


def _contains_item_id(val, item_id: int) -> bool:
    """True when a learn-source structure names ``item_id``."""
    needle_href = f"/items/{item_id}"
    if isinstance(val, str):
        return str(item_id) == val or needle_href in val
    if isinstance(val, dict):
        for key in ("item_id", "id"):
            if _is_int(val.get(key)) and val.get(key) == item_id:
                return True
        for key in ("href", "url"):
            if isinstance(val.get(key), str) and needle_href in val[key]:
                return True
        return any(_contains_item_id(v, item_id) for v in val.values())
    if isinstance(val, list):
        return any(_contains_item_id(v, item_id) for v in val)
    return False


def eval_page_or_api(check: dict, fetcher: Fetcher):
    expected = check.get("expect", {})
    problems: list[str] = []
    measured: dict = {}
    path = check["path"]
    fr = fetcher.get(path)
    if fr.error:
        return [f"GET {path}: {fr.error}"], measured
    measured["http_status"] = fr.status

    json_keys = ("json_field_equals", "json_forbid_item_id", "json_regex_absent")
    if any(key in expected for key in json_keys):
        payload, err = _json_or_fail(fr, f"GET {path}")
        if err:
            return [err], measured
        if not isinstance(payload, dict):
            return [f"GET {path}: not a JSON object"], measured

        for field, want in (expected.get("json_field_equals") or {}).items():
            got = _dig(payload, field)
            if got is _MISSING:
                problems.append(f"{field}: field missing (expected {want!r})")
            elif got != want:
                problems.append(f"{field}={got!r} != expected {want!r}")

        forbid_cfg = expected.get("json_forbid_item_id")
        if forbid_cfg:
            field = forbid_cfg["field"]
            item_id = forbid_cfg["item_id"]
            val = _dig(payload, field)
            checked_fields = []
            hits = []
            if val is not _MISSING and val is not None:
                checked_fields.append(field)
                if _contains_item_id(val, item_id):
                    hits.append(field)
            # Also scan any renamed learn-source field (or item-learn-source list).
            for lpath, lval in _collect_learn_fields(payload):
                if lpath in checked_fields:
                    continue
                checked_fields.append(lpath)
                if _contains_item_id(lval, item_id):
                    hits.append(lpath)
            measured["learn_fields_checked"] = checked_fields
            measured["forbidden_item_hits"] = hits
            if hits:
                problems.append(
                    f"forbidden item_id={item_id} present as learn source in "
                    f"{', '.join(hits)} (item must NOT be presented as a learn source)")

        for field, pattern in (expected.get("json_regex_absent") or {}).items():
            val = _dig(payload, field)
            if val is _MISSING:
                continue
            match = re.search(pattern, str(val), flags=re.I)
            if match:
                problems.append(
                    f"{field}: forbidden pattern {pattern!r} matched {match.group(0)!r}")

    if "html_forbidden_substrings" in expected:
        html_text = fr.body or ""
        for sub in expected.get("html_forbidden_substrings") or []:
            occurrences = html_text.lower().count(sub.lower())
            if occurrences:
                problems.append(
                    f"HTML {path} contains forbidden substring={sub!r} ({occurrences}x)")

    html_rows_cfg = expected.get("html_trainer_row_count_equals_api")
    if html_rows_cfg:
        html_text = fr.body or ""
        row_count, method = html_trainer_row_count(html_text)
        measured["html_trainer_rows"] = row_count
        measured["html_trainer_rows_method"] = method
        if row_count is None:
            problems.append(f"HTML {path}: {method}")
        else:
            api_path = html_rows_cfg["api_path"]
            api_fr = fetcher.get(api_path)
            api_payload, api_err = _json_or_fail(api_fr, f"GET {api_path}")
            if api_err:
                problems.append(f"cross_surface {api_err}")
            elif not isinstance(api_payload, dict):
                problems.append(f"cross_surface: {api_path} is not a JSON object")
            else:
                field, api_count, count_err = resolve_trainer_count(
                    api_payload,
                    html_rows_cfg.get("count_field_candidates"),
                    html_rows_cfg.get("list_field_candidates"),
                )
                if count_err:
                    problems.append(f"cross_surface {api_path}: {count_err}")
                else:
                    measured["api_trainer_count"] = api_count
                    measured["api_trainer_count_field"] = field
                    if row_count != api_count:
                        problems.append(
                            f"trainer table rows={row_count} ({method}) != "
                            f"{api_path} {field}={api_count}")

    return problems, measured


def eval_manifest(check: dict, fetcher: Fetcher, expect_sha: str | None):
    expected = check.get("expect", {})
    problems: list[str] = []
    measured: dict = {}
    path = check.get("path", "/api/v1/manifest")
    fr = fetcher.get(path)
    payload, err = _json_or_fail(fr, f"GET {path}")
    if err:
        return [err], measured
    if not isinstance(payload, dict):
        return [f"GET {path}: not a JSON object"], measured

    sha = _dig(payload, "code.sha")
    if not isinstance(sha, str):
        sha = ""
    measured["code_sha"] = sha
    build_version = _dig(payload, "build.version")
    measured["build_version"] = None if build_version is _MISSING else build_version
    measured["release_id"] = None if _dig(payload, "release.id") is _MISSING else _dig(payload, "release.id")

    if expected.get("code_sha_nonempty", True):
        if not sha.strip():
            problems.append("code.sha is empty/missing (manifest does not expose code provenance)")
        else:
            if not re.fullmatch(r"[0-9a-fA-F]{7,64}", sha.strip()):
                problems.append(f"code.sha={sha!r} is not a hex git sha")
    want_build = expected.get("build_version")
    if want_build and build_version != want_build:
        got = "missing" if build_version is _MISSING else repr(build_version)
        problems.append(f"build.version={got} != expected {want_build!r}")
    if expect_sha:
        want = expect_sha.strip().lower()
        got = sha.strip().lower()
        if not got:
            problems.append(f"code.sha missing; --expect-sha={want}")
        elif got != want and not (len(want) < 40 and got.startswith(want)):
            problems.append(f"code.sha={got} != --expect-sha {want}")
    return problems, measured


def run_check(check: dict, fetcher: Fetcher, expect_sha: str | None = None) -> dict:
    kind = check.get("kind")
    try:
        if kind == "ask_trainers":
            problems, measured = eval_ask_trainers(check, fetcher)
        elif kind == "ask_fact":
            problems, measured = eval_ask_fact(check, fetcher)
        elif kind == "ask_no_trainers":
            problems, measured = eval_ask_no_trainers(check, fetcher)
        elif kind == "page_or_api":
            problems, measured = eval_page_or_api(check, fetcher)
        elif kind == "manifest":
            problems, measured = eval_manifest(check, fetcher, expect_sha)
        else:
            problems, measured = [f"unknown check kind {kind!r}"], {}
    except Exception as exc:  # a malformed response must FAIL the check, never crash the gate
        problems, measured = [f"probe error: {type(exc).__name__}: {exc}"], {}
    return {
        "id": check.get("id"),
        "kind": kind,
        "status": "PASS" if not problems else "FAIL",
        "detail": "; ".join(problems),
        "measured": measured,
        "expected": check.get("expect", {}),
    }


def load_fixture(path: str | Path) -> dict:
    data = json.loads(Path(path).read_text(encoding="utf-8"))
    if not isinstance(data, dict):
        raise ValueError("fixture root must be a JSON object")
    if data.get("version") != 1:
        raise ValueError(f"unsupported fixture version {data.get('version')!r} (expected 1)")
    checks = data.get("checks")
    if not isinstance(checks, list) or not checks:
        raise ValueError("fixture must contain a non-empty 'checks' array")
    seen = set()
    for idx, check in enumerate(checks):
        if not isinstance(check, dict) or not check.get("id"):
            raise ValueError(f"check #{idx} missing 'id'")
        if check["id"] in seen:
            raise ValueError(f"duplicate check id {check['id']!r}")
        seen.add(check["id"])
        if check.get("kind") not in KNOWN_KINDS:
            raise ValueError(f"check {check['id']!r} has unknown kind {check.get('kind')!r}")
        if check["kind"] in ("ask_trainers", "ask_fact", "ask_no_trainers") and not check.get("query"):
            raise ValueError(f"check {check['id']!r} missing 'query'")
        if check["kind"] == "page_or_api" and not check.get("path"):
            raise ValueError(f"check {check['id']!r} missing 'path'")
    return data


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(
        description="Notthott ground-truth accuracy probe (falsifiable player facts; "
                    "disclaimers never pass).")
    parser.add_argument("--base", default="https://notthott.bot",
                        help="site base URL (default https://notthott.bot)")
    parser.add_argument("--fixture", default=str(DEFAULT_FIXTURE),
                        help="path to the versioned ground-truth JSON fixture")
    parser.add_argument("--expect-sha", default=None,
                        help="assert /api/v1/manifest code.sha equals this git sha")
    parser.add_argument("--json-out", default=None,
                        help="write machine-readable results to this path")
    parser.add_argument("--timeout", type=float, default=15.0,
                        help="per-request timeout seconds (<=15)")
    parser.add_argument("--spacing", type=float, default=0.5,
                        help="seconds between distinct requests (default 0.5)")
    parser.add_argument("--max-requests", type=int, default=25,
                        help="hard cap on HTTP requests per run (default 25)")
    args = parser.parse_args(argv)

    if args.timeout <= 0 or args.timeout > 15:
        print("qa_truth_probe: --timeout must be in (0, 15]", file=sys.stderr)
        return 2
    try:
        fixture = load_fixture(args.fixture)
    except (OSError, ValueError, json.JSONDecodeError) as exc:
        print(f"qa_truth_probe: fixture error: {exc}", file=sys.stderr)
        return 2

    fetcher = Fetcher(
        base=args.base,
        timeout=args.timeout,
        spacing=args.spacing,
        max_requests=args.max_requests,
    )
    results = []
    for check in fixture["checks"]:
        res = run_check(check, fetcher, expect_sha=args.expect_sha)
        results.append(res)
        if res["status"] == "PASS":
            print(f"PASS {res['id']}")
        else:
            print(f"FAIL {res['id']}: {res['detail']}")
        sys.stdout.flush()

    total = len(results)
    passed = sum(1 for r in results if r["status"] == "PASS")
    failed = total - passed
    print(f"truth_gate total={total} passed={passed} failed={failed}")
    sys.stdout.flush()

    if args.json_out:
        record = {
            "base": args.base,
            "fixture": {
                "path": str(args.fixture),
                "version": fixture.get("version"),
                "build": fixture.get("build"),
                "created_at": fixture.get("created_at"),
            },
            "expect_sha": args.expect_sha,
            "generated_at": _dt.datetime.now(_dt.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
            "requests": fetcher.requests,
            "summary": {"total": total, "passed": passed, "failed": failed, "exit_code": 0 if failed == 0 else 1},
            "results": results,
        }
        out_path = Path(args.json_out)
        if out_path.parent and not out_path.parent.exists():
            out_path.parent.mkdir(parents=True, exist_ok=True)
        out_path.write_text(json.dumps(record, indent=2, sort_keys=True) + "\n", encoding="utf-8")

    return 0 if failed == 0 else 1


if __name__ == "__main__":
    raise SystemExit(main())
