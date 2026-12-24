"""Diff page + data-release pages & API surface handlers (DIFF-PAGE-BRIEF slices 1+3)."""

from __future__ import annotations

import re
import sqlite3
from html import escape
from pathlib import Path
from typing import TYPE_CHECKING
from urllib.parse import quote

from . import diff_store, releases, schema

if TYPE_CHECKING:
    from .routes import RequestContext

_INT_RE = re.compile(r"^\d+$")

_DIFF_KIND_LABELS = {
    "item": "Items",
    "spell": "Spells",
    "quest": "Quests",
    "npc": "NPCs",
    "object": "Objects",
}

_NOT_RECORDED = '<span class="b warn">not recorded</span>'


def _diff_state_body(title: str, message: str) -> str:
    """Honest state body (503/400/404 pages): distinct wording, never blank."""
    return (
        '<div class="wrap-wide">'
        f'<h1 style="margin-top:20px">{escape(title)}</h1>'
        f'<p class="empty-note">{escape(message)}</p>'
        '<p><a class="t" href="/">Back to home</a></p></div>'
    )


def _diff_dbcache_note(pin: dict) -> str:
    status = pin.get("dbcache_status") or "missing"
    if status == "applied":
        return "hotfixes applied"
    if status in ("missing", ""):
        return "build-only"
    return f"dbcache {status}"


def _diff_pin_line(live: dict, era: dict) -> str:
    """Which two pins are compared, from the artifact's own meta (never typed)."""
    live_label = "Live"
    era_product = era.get("product") or "—"
    if era_product == "wow_classic_era":
        era_label = "Classic Era"
    elif era_product == (live.get("product") or ""):
        era_label = "Live"
    else:
        era_label = era_product
    return (
        f"{escape(live_label)} {escape(live.get('version') or '—')} "
        f"({escape(live.get('product') or '—')}, "
        f"{escape(_diff_dbcache_note(live))}) vs "
        f"{escape(era_label)} {escape(era.get('version') or '—')} "
        f"({escape(era_product)}, {escape(_diff_dbcache_note(era))})"
    )


def _diff_verdict_options(cross: bool, live_v: str, era_v: str):
    if cross:
        labels = {
            "all": "All verdicts",
            "only_live": "New in Forever",
            "only_era": "Only in Era",
            "changed": "Changed",
            "unchanged": "Unchanged",
        }
    else:
        labels = {
            "all": "All verdicts",
            "only_live": f"Live only ({live_v})",
            "only_era": f"Other side only ({era_v})",
            "changed": "Changed",
            "unchanged": "Unchanged",
        }
    return [(v, labels[v]) for v in diff_store.VERDICTS]


def _diff_verdict_badge(verdict: str, cross: bool) -> str:
    if verdict == "only_live":
        label = "New in Forever" if cross else "Live only"
        return f'<span class="badge good">{escape(label)}</span>'
    if verdict == "changed":
        return '<span class="badge warn">Changed</span>'
    if verdict == "only_era":
        label = "Only in Era" if cross else "Other side only"
        return f'<span class="badge info">{escape(label)}</span>'
    return '<span class="muted">unchanged</span>'


def _diff_entity_tr(row: dict, cross: bool) -> str:
    from . import server as _srv

    kind, eid = row["kind"], row["entity_id"]
    href = f"/{_srv.KIND_ROUTES[kind]}/{eid}"
    id_cell = f'<a href="{escape(href, quote=True)}">{escape(eid)}</a>'
    fields = ", ".join(row["changed_fields"])
    fields_cell = escape(fields) if fields else '<span class="muted">—</span>'
    return (
        f"<tr><td>{id_cell}</td>"
        f"<td>{_diff_verdict_badge(row['verdict'], cross)}</td>"
        f"<td>{fields_cell}</td></tr>"
    )


def _diff_envelope(store, policy, served_build, diff_id) -> dict:
    """The /api/v1/diff envelope (DIFF-PAGE-BRIEF §4); values from the artifact only."""
    def side(pin: dict) -> dict:
        return {
            "product": pin["product"],
            "build": pin["version"],
            "version": pin["version"],
            "build_key": pin["build_key"],
            "locale": pin["locale"],
            "source": pin["source"],
            "dbcache_status": pin["dbcache_status"],
        }

    live, era = store.live_pin, store.era_pin
    return {
        "policy": policy,
        "diff": {
            "id": diff_id,
            "schema_version": store.schema_version,
            "live": side(live),
            "era": side(era),
            "tool_version": store.tool_version,
            "generated_from": {
                "artifacts": [live["file_name"], era["file_name"]],
            },
            "stale_vs_manifest": store.stale_vs_manifest(served_build),
        },
        "kinds": store.kind_summary(),
        "fields": store.field_rows(),
        "skipped_tables": [s["table"] for s in store.census()["skipped"]],
        "caveats": store.caveats(),
    }


def _diff_page_html(
    store,
    policy: str | None,
    kind: str,
    verdict: str,
    page: int,
    served_build: str | None,
    diff_id: str,
    diff_sha: str | None,
) -> str:
    """The /diff SSR body (200 path)."""
    live, era = store.live_pin, store.era_pin
    cross = store.artifact_class() == "cross_product"
    stale = store.stale_vs_manifest(served_build)
    live_v = live["version"] or "—"
    era_v = era["version"] or "—"

    banners = ""
    if cross:
        banners += (
            '<p class="annot-line"><span class="badge warn">Different '
            'product/branch</span> <span class="muted">'
            f'{escape(live.get("product") or "—")} {escape(live_v)} vs '
            f'{escape(era.get("product") or "—")} {escape(era_v)} — this is '
            "not a like-for-like build delta; the hotfix-boundary and "
            "column-intersection caveats ride along with every value "
            "below.</span></p>"
        )
    if stale:
        banners += (
            '<p class="annot-line"><span class="badge bad">Stale diff '
            'pin</span> <span class="muted">This diff is pinned to live '
            f'build {escape(live_v)}; this server serves '
            f'{escape(served_build or "an unknown build")}. The page renders '
            "the pinned diff it holds — it does not describe the served "
            "build.</span></p>"
        )

    crumb = (
        '<div class="crumb"><a href="/">Home</a>'
        '<span class="sep" aria-hidden="true">›</span>Diff'
    )
    if kind:
        crumb += (
            '<span class="sep" aria-hidden="true">›</span>'
            f'{escape(_DIFF_KIND_LABELS[kind])}'
        )
    crumb += "</div>"

    kind_opts = (
        '<option value=""'
        + (" selected" if not kind else "")
        + ">All five kinds (sectioned)</option>"
        + "".join(
            f'<option value="{k}"'
            + (" selected" if kind == k else "")
            + f">{escape(_DIFF_KIND_LABELS[k])}</option>"
            for k in diff_store.KINDS
        )
    )
    verdict_opts = "".join(
        f'<option value="{v}"'
        + (" selected" if verdict == v else "")
        + f">{escape(lbl)}</option>"
        for v, lbl in _diff_verdict_options(cross, live_v, era_v)
    )
    form = (
        '<form class="bfilters" method="get" action="/diff">'
        f"<label>Kind<select name=\"kind\">{kind_opts}</select></label>"
        f"<label>Verdict<select name=\"verdict\">{verdict_opts}</select></label>"
        '<button type="submit" class="bf-btn">Apply</button>'
        '<a class="bf-clear" href="/diff">Clear</a></form>'
    )

    summary = store.kind_summary()
    if cross:
        cols = ["Kind", "New in Forever", "Only in Era", "Changed", "Unchanged", "Total"]
    else:
        cols = ["Kind", f"Live only · {live_v}", f"Other only · {era_v}", "Changed", "Unchanged", "Total"]
    head = "".join(f"<th>{escape(c)}</th>" for c in cols)
    trs = ""
    for row in summary:
        klabel = _DIFF_KIND_LABELS.get(row["kind"], row["kind"].title())
        kcell = f'<a href="/diff?kind={quote(row["kind"])}">{escape(klabel)}</a>'
        trs += (
            f"<tr><td>{kcell}</td>"
            f'<td class="num">{row["only_live"]:,}</td>'
            f'<td class="num">{row["only_era"]:,}</td>'
            f'<td class="num">{row["changed"]:,}</td>'
            f'<td class="num">{row["unchanged"]:,}</td>'
            f'<td class="num">{row["total"]:,}</td></tr>'
        )
    summary_table = (
        '<div class="diff-tablewrap"><table class="diff-table">'
        f"<thead><tr>{head}</tr></thead><tbody>{trs}</tbody></table></div>"
    )

    breakdown_html = ""
    current_kind = None
    field_rows_html = ""
    for row in store.field_breakdown():
        if row["kind"] != current_kind:
            if field_rows_html:
                breakdown_html += (
                    '<table class="diff-table"><thead><tr><th>Field</th>'
                    "<th>Comparison</th></tr></thead>"
                    f"<tbody>{field_rows_html}</tbody></table>"
                )
            current_kind = row["kind"]
            klabel = _DIFF_KIND_LABELS.get(row["kind"], row["kind"].title())
            breakdown_html += f'<div class="diff-section"><h2>{escape(klabel)}</h2>'
            field_rows_html = ""
        if row["state"] == "not_compared":
            text = '<span class="muted">not compared — column absent on both sides</span>'
        else:
            parts = []
            if row["changed"]:
                parts.append(f'{row["changed"]:,} changed')
            if row["only_live"]:
                parts.append(f'{row["only_live"]:,} live-side only')
            if row["only_era"]:
                parts.append(f'{row["only_era"]:,} other-side only')
            text = (
                escape(" · ".join(parts))
                if parts
                else ("compared — no changes" if row["state"] == "compared" else "compared — no changes recorded")
            )
        field_rows_html += f'<tr><td>{escape(row["field"])}</td><td>{text}</td></tr>'
    if field_rows_html:
        breakdown_html += (
            '<table class="diff-table"><thead><tr><th>Field</th>'
            "<th>Comparison</th></tr></thead>"
            f"<tbody>{field_rows_html}</tbody></table></div>"
        )

    if kind:
        rows, total = store.entities(kind, verdict, page, diff_store.PAGE_SIZE)
        last_page = max(1, -(-total // diff_store.PAGE_SIZE))
        start = (page - 1) * diff_store.PAGE_SIZE + 1
        end = start + len(rows) - 1
        if rows:
            trs = "".join(_diff_entity_tr(r, cross) for r in rows)
            listing = (
                '<div class="diff-tablewrap"><table class="diff-table">'
                "<thead><tr><th>Entity ID</th><th>Verdict</th>"
                "<th>Changed fields</th></tr></thead>"
                f"<tbody>{trs}</tbody></table></div>"
            )
            meta = (
                f'<p class="rmeta">Showing <strong>{start:,}–{end:,}</strong>'
                f" of <strong>{total:,}</strong> "
                f'{escape(_DIFF_KIND_LABELS[kind].lower())}</p>'
            )
        else:
            listing = '<p class="empty-note">No entities compared for this kind with these filters.</p>'
            meta = '<p class="rmeta"><strong>0</strong> records</p>'
        links = ""
        if page > 1:
            links += (
                f'<a class="t" rel="prev" href="/diff?kind={quote(kind)}'
                f'&amp;verdict={quote(verdict)}&amp;page={page - 1}">‹ Previous</a>'
            )
        if page * diff_store.PAGE_SIZE < total:
            links += (
                f'<a class="t" rel="next" href="/diff?kind={quote(kind)}'
                f'&amp;verdict={quote(verdict)}&amp;page={page + 1}">Next ›</a>'
            )
        pager = ""
        if links or total:
            pager = (
                f'<nav class="pager" aria-label="Diff pages">{links}'
                f'<span class="pmeta">Page {page} of {last_page}</span></nav>'
            )
        records_html = (
            f'<div class="diff-section"><h2>{escape(_DIFF_KIND_LABELS[kind])} records</h2>'
            f"{meta}{listing}{pager}</div>"
        )
    else:
        sections = ""
        for row in summary:
            k = row["kind"]
            rows, total = store.entities(k, verdict, 1, diff_store.PAGE_SIZE)
            if rows:
                trs = "".join(_diff_entity_tr(r, cross) for r in rows)
                listing = (
                    '<div class="diff-tablewrap"><table class="diff-table">'
                    "<thead><tr><th>Entity ID</th><th>Verdict</th>"
                    "<th>Changed fields</th></tr></thead>"
                    f"<tbody>{trs}</tbody></table></div>"
                )
                more = (
                    f' · <a class="t" href="/diff?kind={quote(k)}'
                    + (f"&amp;verdict={quote(verdict)}" if verdict != "all" else "")
                    + f'">Browse all {total:,} →</a>'
                ) if total > len(rows) else ""
                meta = f'<p class="rmeta">Showing <strong>{len(rows):,}</strong> of <strong>{total:,}</strong>{more}</p>'
            else:
                listing = '<p class="empty-note">No entities compared for this kind with these filters.</p>'
                meta = '<p class="rmeta"><strong>0</strong> records</p>'
            klabel = _DIFF_KIND_LABELS.get(k, k.title())
            sections += (
                f'<div class="diff-section"><h2><a href="/diff?kind={quote(k)}">'
                f"{escape(klabel)}</a></h2>{meta}{listing}</div>"
            )
        records_html = sections

    census = store.census()
    skipped_names = ", ".join(s["table"] for s in census["skipped"]) or "none"
    skipped_list = "".join(
        f"<li>{escape(s['table'])} — {escape(s['reason'])}</li>"
        for s in census["skipped"]
    )
    delta_trs = "".join(
        f"<tr><td>{escape(d['table'])}</td>"
        f'<td class="num">{d["both"]:,}</td>'
        f'<td class="num">{d["changed"]:,}</td>'
        f'<td class="num">{d["only_live"]:,}</td>'
        f'<td class="num">{d["only_era"]:,}</td></tr>'
        for d in census["top_deltas"]
    )
    census_html = (
        "<details><summary>Table census</summary>"
        f'<p class="muted">{census["shared"]:,} shared · '
        f'{census["live_only"]:,} live-only · {census["era_only"]:,} '
        "era-only tables. Shared tables without an ID column on both sides "
        "are skipped for per-id counts.</p>"
        f'<p class="muted">Skipped ({len(census["skipped"])}): {escape(skipped_names)}</p>'
        f'<ul class="muted">{skipped_list}</ul>'
        '<div class="diff-tablewrap"><table class="diff-table">'
        "<thead><tr><th>Table (top deltas)</th><th>Both</th><th>Changed</th>"
        "<th>Live only</th><th>Other only</th></tr></thead>"
        f"<tbody>{delta_trs}</tbody></table></div></details>"
    )

    sha_note = (
        f"sha256 <code>{escape(diff_sha)}</code>"
        if diff_sha
        else "sha256 not computed for this run"
    )
    prov_rows = [
        ("Tool", f'{escape(store.tool_version)} (diff_exports.py, schema v{escape(store.schema_version)})'),
        ("Live artifact", f'{escape(live["file_name"] or "—")} · exported {escape(live["exported_at"] or "—")}'),
        ("Live build key", f'<code>{escape(live["build_key"] or "—")}</code>'),
        ("Live defs commit", escape(live["defs_wowdbdefs_commit"] or "—")),
        ("Other-side artifact", f'{escape(era["file_name"] or "—")} · exported {escape(era["exported_at"] or "—")}'),
        ("Other-side build key", f'<code>{escape(era["build_key"] or "—")}</code>'),
        ("Other-side defs commit", escape(era["defs_wowdbdefs_commit"] or "—")),
        ("Diff artifact", f"{escape(diff_id)} · {sha_note}"),
        ("Method", "Per-record hash comparison over the intersection of column names, keyed by id; verdicts name changed fields only — the artifact stores hashes, never values."),
        ("Determinism", "No run timestamp is stored; re-runs over the same inputs are byte-identical."),
        (
            "Publication policy",
            f'{escape(policy or "unconfigured")} — the pinned diff this server is allowed to show '
            "(owner ruling D1, 2026-12-23); live-vs-PTR stays internal under every policy.",
        ),
    ]
    prov_table = "".join(f"<tr><th>{escape(k)}</th><td>{v}</td></tr>" for k, v in prov_rows)
    caveats_lis = "".join(f"<li>{escape(c)}</li>" for c in store.caveats())
    prov_html = (
        "<details><summary>Where this came from</summary>"
        f"<table>{prov_table}</table>"
        '<p class="muted">Caveats that ride along with every value:</p>'
        f"<ul>{caveats_lis}</ul></details>"
    )

    return (
        f'<div class="wrap-wide">{crumb}'
        '<h1 style="margin-top:20px">Diff</h1>'
        f'<p class="rmeta">{_diff_pin_line(live, era)}</p>'
        f"{banners}{form}"
        '<div class="diff-section"><h2>Kind summary</h2>'
        f"{summary_table}</div>"
        '<div class="diff-section"><h2>Field-change breakdown</h2>'
        f"{breakdown_html}</div>"
        f"{records_html}{census_html}{prov_html}</div>"
    )


def release_manifest_block(
    release_releases,
    diff_db,
    diff_policy,
    diff_sha: str | None = None,
    *,
    served_check: dict | None = None,
) -> dict:
    """The additive manifest ``release`` block (DIFF-PAGE-BRIEF §6)."""
    current = releases.current_release(release_releases)
    diff_available = False
    note = None
    if diff_db:
        try:
            with diff_store.DiffStore(diff_db) as store:
                ok, _code, _msg = diff_store.policy_decision(store, diff_policy)
                diff_available = ok
                rel_diff = (current or {}).get("diff")
                if ok and isinstance(rel_diff, dict) and rel_diff:
                    diff_check = releases.check_diff_pin(rel_diff, diff_db, diff_sha)
                    if diff_check["status"] != "match" and (
                        rel_diff.get("sha256") or rel_diff.get("id")
                    ):
                        diff_available = False
                        note = "release diff pin does not match the attached diff artifact"
        except (OSError, ValueError, sqlite3.Error):
            diff_available = False
    matches_served = None
    mismatched: list[str] = []
    if served_check is not None and served_check.get("release_current"):
        matches_served = bool(served_check.get("ok"))
        mismatched = [
            str(c.get("label") or "")
            for c in (served_check.get("checks") or [])
            if c.get("status") == "mismatch"
        ]
    if current is not None:
        block = {
            "id": current["id"],
            "created_at": current["created_at"],
            "policy": (current.get("policy") or {}).get("diff_publish"),
            "diff_available": diff_available,
            "matches_served": matches_served,
            "mismatched": mismatched,
        }
        if note:
            block["note"] = note
        return block
    return {
        "id": None,
        "created_at": None,
        "policy": None,
        "diff_available": diff_available,
        "matches_served": None,
        "mismatched": [],
        "note": "no data release recorded",
    }


def _release_summary(rel: dict) -> dict:
    b = rel.get("build") or {}
    diff = rel.get("diff") if isinstance(rel.get("diff"), dict) else None
    return {
        "id": rel["id"],
        "created_at": rel["created_at"],
        "build": {
            "version": b.get("version"),
            "build_key": b.get("build_key"),
            "product": b.get("product"),
            "locale": b.get("locale"),
        },
        "layers": rel.get("layers") or [],
        "diff_id": (diff or {}).get("id"),
    }


def _release_frow(label: str, value_html: str) -> str:
    return (
        f'<div class="frow"><div class="fl">{escape(label)}</div>'
        f'<div class="fv">{value_html}</div></div>'
    )


def _stat_served_layer(
    snap: dict | None, raw_path: str
) -> tuple[dict | None, str | None]:
    if not raw_path:
        return None, None
    p = Path(raw_path)
    if snap is None or snap.get("sha256") is None:
        return {"name": p.name, "sha256": None, "status": "unreadable"}, "unreadable"
    try:
        st = p.stat()
    except OSError:
        return {"name": p.name, "sha256": None, "status": "unreadable"}, "unreadable"
    if (st.st_size, st.st_mtime_ns) != (snap.get("size"), snap.get("mtime_ns")):
        return {"name": p.name, "sha256": None, "status": "changed"}, "changed"
    return {"name": snap["name"], "sha256": snap["sha256"], "status": "ok"}, None


def _served_build_from_conn(
    conn: sqlite3.Connection | None,
) -> dict[str, str | None] | None:
    if conn is None:
        return None
    try:
        m = schema.meta(conn)
    except sqlite3.Error:
        return None
    ver = m.get("build_version")
    if ver:
        ver = schema.normalize_client_build(ver) or ver
    return {"version": ver, "build_key": m.get("build_key")}


def _served_check_from_inputs(
    rel: dict,
    current: dict | None,
    served_build: dict[str, str | None] | None,
    digests: dict,
    paths: dict[str, str],
    diff_db: str,
    diff_sha: str | None,
) -> tuple[dict, dict[str, str], dict[str, str | None] | None]:
    """One source for the served check inputs: boot and request paths both
    call this before ``releases.served_checks``."""
    served_layers: dict[str, dict | None] = {}
    reasons: dict[str, str] = {}
    for layer_name, attr in releases.LAYER_HANDLER_ATTRS:
        raw_path = paths.get(attr) or ""
        info, reason = _stat_served_layer(digests.get(layer_name), raw_path)
        served_layers[layer_name] = info
        if reason:
            reasons[f"layer:{layer_name}"] = reason
    diff_stat_state = None
    if diff_db:
        diff_info, diff_reason = _stat_served_layer(digests.get("diff"), diff_db)
        if diff_reason:
            diff_stat_state = diff_reason
            reasons["diff"] = diff_reason
        elif diff_info and diff_info.get("sha256"):
            diff_sha = diff_info["sha256"]
    sc = releases.served_checks(
        rel,
        current,
        served_build,
        served_layers,
        diff_db=diff_db,
        diff_sha=diff_sha,
        diff_stat_state=diff_stat_state,
    )
    return sc, reasons, served_build


def _release_served_check(
    handler, conn: sqlite3.Connection | None, rel: dict
) -> tuple[dict, dict[str, str], dict[str, str | None] | None]:
    current = getattr(handler, "release_current", None)
    digests = getattr(handler, "served_digests", None) or {}
    served_build = _served_build_from_conn(conn)
    paths = {
        attr: getattr(handler, attr, "") or ""
        for _, attr in releases.LAYER_HANDLER_ATTRS
    }
    return _served_check_from_inputs(
        rel,
        current,
        served_build,
        digests,
        paths,
        getattr(handler, "diff_db", "") or "",
        getattr(handler, "diff_sha", None),
    )


def boot_served_check(
    current: dict,
    served_digests: dict,
    *,
    db_path,
    world_db=None,
    oracle_db=None,
    eglink_db=None,
    annot_db=None,
    diff_db=None,
    diff_sha: str | None = None,
) -> tuple[dict, dict[str, str], dict[str, str | None] | None]:
    """Evaluate the current release's served check once at server boot.

    Reuses the S1 startup digest snapshot and adds one read-only client
    ``_meta`` read (``schema.connect`` + ``schema.meta``). Same predicate
    and same input builder as the request path so the boot record equals
    ``GET /api/v1/data-releases/{current}``'s ``served_check``.
    """
    served_build = None
    conn = None
    try:
        conn = schema.connect(str(db_path))
        served_build = _served_build_from_conn(conn)
    except (OSError, sqlite3.Error, ValueError):
        served_build = None
    finally:
        if conn is not None:
            conn.close()
    paths = {
        "db_path": str(db_path) if db_path else "",
        "world_db": str(world_db) if world_db else "",
        "oracle_db": str(oracle_db) if oracle_db else "",
        "eglink_db": str(eglink_db) if eglink_db else "",
        "annot_db": str(annot_db) if annot_db else "",
    }
    return _served_check_from_inputs(
        current,
        current,
        served_build,
        served_digests or {},
        paths,
        str(diff_db) if diff_db else "",
        diff_sha,
    )


def _served_mismatch_text(
    check: dict, rel: dict, served_build: dict[str, str | None] | None
) -> str:
    return releases.served_mismatch_text(check, rel, served_build)


def _served_row_value_html(
    check: dict | None,
    rel: dict,
    served_build: dict[str, str | None] | None,
    reason: str | None,
    *,
    is_current: bool,
) -> str:
    if not is_current or check is None:
        return '<span class="muted">not checked — not the current release</span>'
    st = check["status"]
    if st == "match":
        return "yes"
    if st == "mismatch":
        detail = _served_mismatch_text(check, rel, served_build)
        return f'<span class="badge bad">no</span> — {escape(detail)}'
    if st == "not_recorded":
        return _NOT_RECORDED
    if st == "not_checked":
        return '<span class="muted">not checked — this server does not serve this layer</span>'
    msg = (
        "served file changed since server start"
        if reason == "changed"
        else "served digest unreadable"
    )
    return f'<span class="badge warn">unverified</span> — {escape(msg)}'


def _served_status_line_html(
    sc: dict,
    rel: dict,
    served_build: dict[str, str | None] | None,
    current_id: str | None,
) -> str:
    if not sc["release_current"]:
        cid = current_id or "the current release"
        return (
            '<p class="annot-line"><span class="muted">'
            f"This is not the current release; the served check applies to {escape(cid)}."
            "</span></p>"
        )
    checks = sc["checks"]
    mismatches = [c for c in checks if c["status"] == "mismatch"]
    if mismatches:
        clauses = [
            f"{c['label']}: {_served_mismatch_text(c, rel, served_build)}"
            for c in mismatches
        ]
        return (
            '<p class="annot-line">'
            '<span class="badge bad">Release pins do not match served data</span> '
            f'<span class="muted">{escape(", ".join(clauses))}.</span></p>'
        )
    unverified = [c for c in checks if c["status"] == "unverified"]
    if unverified:
        labels = ", ".join(c["label"] for c in unverified)
        return (
            '<p class="annot-line"><span class="muted">'
            f'Pins vs served: {sc["matched"]} of {sc["total"]} match; '
            f"{len(unverified)} could not be verified ({escape(labels)})."
            "</span></p>"
        )
    return (
        '<p class="annot-line"><span class="muted">'
        f'Pins vs served: {sc["matched"]} of {sc["total"]} match.'
        "</span></p>"
    )


def _release_index_pin_banner_html(
    sc: dict | None,
    rel: dict,
    served_build: dict[str, str | None] | None,
) -> str:
    """Mismatch-only / incomplete-only banner above the index table.

    All-match renders nothing (index reading words stay unchanged). Reuses
    S1's vocabulary and clause grammar; never called for a non-current release.
    """
    if not sc or not sc.get("release_current") or sc.get("ok"):
        return ""
    checks = sc.get("checks") or []
    mismatches = [c for c in checks if c.get("status") == "mismatch"]
    if mismatches:
        clauses = [
            f"{c['label']}: {_served_mismatch_text(c, rel, served_build)}"
            for c in mismatches
        ]
        return (
            '<p class="annot-line">'
            '<span class="badge bad">Release pins do not match served data</span> '
            f'<span class="muted">{escape(", ".join(clauses))}.</span></p>'
        )
    others = [c for c in checks if c.get("status") != "match"]
    labels = ", ".join(str(c.get("label") or "") for c in others)
    return (
        '<p class="annot-line"><span class="muted">'
        f'Pins vs served: {sc["matched"]} of {sc["total"]} match; '
        f"{len(others)} could not be verified ({escape(labels)})."
        "</span></p>"
    )


def _data_releases_index_html(rel_list: list, *, pin_banner_html: str = "") -> str:
    crumb = (
        '<div class="crumb"><a href="/">Home</a>'
        '<span class="sep" aria-hidden="true">›</span>Data releases</div>'
    )
    trs = ""
    for rel in rel_list:
        b = rel.get("build") or {}
        layers = rel.get("layers") or []
        layer_names = ", ".join(sorted({str(l.get("layer") or "?") for l in layers})) or "not recorded"
        diff = rel.get("diff") if isinstance(rel.get("diff"), dict) else None
        diff_cell = escape(diff["id"]) if diff and diff.get("id") else _NOT_RECORDED
        trs += (
            f'<tr><td><a href="/data-releases/{escape(rel["id"], quote=True)}">'
            f'{escape(rel["id"])}</a><br><span class="muted">'
            f'{escape(rel["created_at"])}</span></td>'
            f'<td>{escape(b.get("version") or "—")}<br><span class="muted">'
            f'{escape(b.get("product") or "—")}</span></td>'
            f'<td>{escape(layer_names)}<br><span class="muted">'
            f"{len(layers)} layer pins</span></td>"
            f"<td>{diff_cell}</td></tr>"
        )
    return (
        f'<div class="wrap-wide">{crumb}'
        '<h1 style="margin-top:20px">Data releases</h1>'
        '<p class="rmeta">Each release pins every input layer; re-pinned on '
        "every Forever build re-pin and on every layer re-import. Release "
        "ids (vYYYY.M.P) are minted by an operator and never reused.</p>"
        f"{pin_banner_html}"
        '<div class="diff-tablewrap"><table class="diff-table">'
        "<thead><tr><th>Release</th><th>Live build</th><th>Layers</th>"
        "<th>Diff</th></tr></thead>"
        f"<tbody>{trs}</tbody></table></div>"
        '<details><summary>Where this came from</summary>'
        '<p class="muted">Every value on this page comes from the private '
        "release metadata index attached to this server (one source: the "
        "same record backs /api/v1/manifest, the build drawer, and this "
        "page). No release id is ever fabricated.</p></details></div>"
    )


def _data_release_detail_html(
    rel: dict,
    *,
    served_check: dict | None = None,
    reasons: dict[str, str] | None = None,
    served_build: dict[str, str | None] | None = None,
    current_id: str | None = None,
) -> str:
    rid = rel["id"]
    sc = served_check or {
        "release_current": False,
        "ok": None,
        "matched": None,
        "total": None,
        "checks": [],
    }
    is_current = bool(sc.get("release_current"))
    reason_map = reasons or {}
    checks = sc.get("checks") or []
    build_check = next((c for c in checks if c.get("pin") == "build"), None)
    layer_checks = [c for c in checks if c.get("pin") == "layer"]
    diff_check = next((c for c in checks if c.get("pin") == "diff"), None)
    crumb = (
        '<div class="crumb"><a href="/">Home</a>'
        '<span class="sep" aria-hidden="true">›</span>'
        '<a href="/data-releases">Data releases</a>'
        '<span class="sep" aria-hidden="true">›</span>'
        f"{escape(rid)}</div>"
    )
    b = rel.get("build") or {}
    hotfix = b.get("hotfix")
    if not isinstance(hotfix, dict):
        hotfix = {}
    build_rows = "".join([
        _release_frow(
            "Matches served",
            _served_row_value_html(
                build_check, rel, served_build, reason_map.get("build"),
                is_current=is_current,
            ),
        ),
        _release_frow("Product", escape(b.get("product") or "—")),
        _release_frow("Version", escape(b.get("version") or "—")),
        _release_frow("Build key", f'<code>{escape(b.get("build_key") or "—")}</code>'),
        _release_frow("Locale", escape(b.get("locale") or "—")),
        _release_frow("Hotfix status", escape(hotfix.get("status") or "—")),
        _release_frow("DBCache sha256", f'<code>{escape(hotfix.get("dbcache_sha256") or "—")}</code>'),
    ])
    layers_html = ""
    layers = rel.get("layers") or []
    if layers:
        for idx, layer in enumerate(layers):
            lname = str(layer.get("layer") or "")
            lcheck = layer_checks[idx] if idx < len(layer_checks) else None
            commit_or_rel = layer.get("commit") or layer.get("release")
            layer_rows = "".join([
                _release_frow(
                    "Matches served",
                    _served_row_value_html(
                        lcheck, rel, served_build,
                        reason_map.get(f"layer:{lname}"),
                        is_current=is_current,
                    ),
                ),
                _release_frow("Layer", escape(str(layer.get("layer") or "—"))),
                _release_frow("Artifact", escape(str(layer.get("artifact") or "—"))),
                _release_frow("Source type", escape(str(layer.get("source_type") or "—"))),
                _release_frow(
                    "Commit / release",
                    escape(str(commit_or_rel)) if commit_or_rel else _NOT_RECORDED,
                ),
                _release_frow("Namespace", escape(str(layer.get("namespace") or "—"))),
                _release_frow("Target build", escape(str(layer.get("target_build") or "—"))),
                _release_frow(
                    "Retrieved at",
                    # Missing optional provenance renders the amber
                    # "not recorded" state (DIFF-PAGE-BRIEF §6/§7) — never
                    # a bare em-dash indistinguishable from an empty value.
                    escape(str(layer["retrieved_at"]))
                    if layer.get("retrieved_at") else _NOT_RECORDED,
                ),
                _release_frow("sha256", f'<code>{escape(str(layer.get("sha256") or "—"))}</code>'),
            ])
            layers_html += (
                '<div class="diff-section"><h2>'
                f'{escape(str(layer.get("artifact") or layer.get("layer") or "layer"))}</h2>'
                f'<div class="grid record-grid">{layer_rows}</div></div>'
            )
    else:
        layers_html = f'<p class="empty-note">No layer pins recorded. {_NOT_RECORDED}</p>'
    diff = rel.get("diff") if isinstance(rel.get("diff"), dict) else None
    if diff:
        dl, de = diff.get("live") or {}, diff.get("era") or {}
        diff_rows = "".join([
            _release_frow(
                "Matches served",
                _served_row_value_html(
                    diff_check, rel, served_build, reason_map.get("diff"),
                    is_current=is_current,
                ),
            ),
            _release_frow("Diff id", escape(str(diff.get("id") or "—"))),
            _release_frow("Schema version", escape(str(diff.get("schema_version") or "—"))),
            _release_frow(
                "Live side",
                escape(f'{dl.get("product") or "—"} {dl.get("version") or "—"} ({dl.get("build_key") or "—"})'),
            ),
            _release_frow(
                "Other side",
                escape(f'{de.get("product") or "—"} {de.get("version") or "—"} ({de.get("build_key") or "—"})'),
            ),
            _release_frow("sha256", f'<code>{escape(str(diff.get("sha256") or "—"))}</code>'),
            _release_frow("Policy", escape(str(diff.get("policy") or "—"))),
        ])
        diff_html = f'<div class="grid record-grid">{diff_rows}</div>'
    else:
        diff_html = f'<p class="empty-note">This release carries no diff artifact. {_NOT_RECORDED}</p>'
    policy = rel.get("policy") or {}
    status_line_html = _served_status_line_html(sc, rel, served_build, current_id)
    return (
        f'<div class="wrap-wide">{crumb}'
        f'<h1 style="margin-top:20px">{escape(rid)}</h1>'
        f'<p class="rmeta">Created {escape(rel["created_at"])} · re-pin '
        f'trigger: {escape(str(rel["repin_trigger"]))} · policy: '
        f'{escape(str(policy.get("diff_publish") or "—"))}</p>'
        f"{status_line_html}"
        '<div class="diff-section"><h2>Build pin</h2>'
        f'<div class="grid record-grid">{build_rows}</div></div>'
        '<div class="diff-section"><h2>Layer pins</h2>'
        f"{layers_html}</div>"
        '<div class="diff-section"><h2>Diff artifact</h2>'
        f"{diff_html}</div>"
        '<details><summary>Where this came from</summary>'
        '<p class="muted">This page renders the private release metadata '
        "record verbatim — the same record backs /api/v1/data-releases and "
        "the manifest release block. Missing optional values render as "
        "'not recorded' (amber), distinct from 'not applicable'.</p>"
        '<p class="muted">Matches served compares each pin\'s sha256 with '
        "the sha256 of the file this server was started with for that layer "
        "(computed at server start); a pin that cannot be compared renders "
        "not checked, an unreadable or changed digest renders unverified.</p>"
        "</details>"
        "</div>"
    )


def _effective_diff_policy(handler) -> str | None:
    if handler.diff_policy:
        return handler.diff_policy
    current = releases.current_release(getattr(handler, "release_releases", None))
    if current:
        pol = (current.get("policy") or {}).get("diff_publish")
        if pol in diff_store.POLICIES:
            return pol
    return None


def _served_build(conn: sqlite3.Connection) -> str | None:
    try:
        return schema.normalize_client_build(schema.meta(conn).get("build_version"))
    except sqlite3.Error:
        return None


def _open_diff_store(handler):
    if not handler.diff_db:
        return None, "diff_not_configured"
    try:
        return diff_store.DiffStore(handler.diff_db), None
    except (diff_store.DiffStoreError, OSError, sqlite3.Error):
        return None, "diff_unavailable"


def _diff_page_params(handler, qs: dict, artifact_kinds: tuple[str, ...]):
    kind = handler._one(qs, "kind").strip()
    if kind and kind not in diff_store.KINDS:
        return kind, "all", 1, (
            400,
            "Bad request",
            f"“{kind}” is not a diffed kind. The artifact covers: "
            + ", ".join(sorted(artifact_kinds)),
        )
    verdict = handler._one(qs, "verdict").strip() or "all"
    if verdict not in diff_store.VERDICTS:
        return kind, verdict, 1, (
            400,
            "Bad request",
            f"“{verdict}” is not a verdict filter. Values: "
            + ", ".join(diff_store.VERDICTS),
        )
    page_raw = handler._one(qs, "page")
    page = 1
    if page_raw:
        if not _INT_RE.match(page_raw) or int(page_raw) < 1:
            return kind, verdict, 1, (
                400,
                "Bad request",
                "Page must be a positive whole number.",
            )
        page = int(page_raw)
    return kind, verdict, page, None


def handle_diff_page(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    drawer = _srv._banner_html(
        conn, getattr(h, "code_sha", None), release=getattr(h, "release_current", None)
    )
    store, err = _open_diff_store(h)
    if store is None:
        msg = (
            "Diff not configured — no pinned diff artifact is attached to this server."
            if err == "diff_not_configured"
            else "Diff unavailable — the attached diff artifact could not be read."
        )
        h._send_html(
            503,
            _srv._html_page(
                "Diff unavailable", _diff_state_body("Diff unavailable", msg), drawer_html=drawer
            ),
        )
        return
    try:
        artifact_kinds = tuple(sorted(store.kinds_meta))
        ok, _code, msg = diff_store.policy_decision(store, _effective_diff_policy(h))
        if not ok:
            h._send_html(
                503,
                _srv._html_page(
                    "Diff unavailable", _diff_state_body("Diff not published", msg), drawer_html=drawer
                ),
            )
            return
        kind, verdict, page, error = _diff_page_params(h, ctx.qs, artifact_kinds)
        if error:
            status, title, message = error
            h._send_html(
                status,
                _srv._html_page(title, _diff_state_body(title, message), drawer_html=drawer),
            )
            return
        if kind and not store.has_kind(kind):
            h._send_html(
                400,
                _srv._html_page(
                    "Bad request",
                    _diff_state_body(
                        "Kind not in diff",
                        f"The attached diff artifact does not cover “{kind}”. It covers: "
                        + ", ".join(artifact_kinds),
                    ),
                    drawer_html=drawer,
                ),
            )
            return
        served = _served_build(conn)
        if kind:
            _rows, total = store.entities(kind, verdict, page, diff_store.PAGE_SIZE)
            last_page = max(1, -(-total // diff_store.PAGE_SIZE))
            if page > last_page:
                last_href = (
                    f"/diff?kind={quote(kind)}&amp;verdict={quote(verdict)}&amp;page={last_page}"
                )
                body = (
                    '<div class="wrap-wide">'
                    '<div class="crumb"><a href="/">Home</a>'
                    '<span class="sep" aria-hidden="true">›</span>'
                    '<a href="/diff">Diff</a>'
                    '<span class="sep" aria-hidden="true">›</span>'
                    f"{escape(_DIFF_KIND_LABELS[kind])}</div>"
                    '<h1 style="margin-top:20px">Page not found</h1>'
                    f'<p class="empty-note">Requested page {page} is '
                    f"beyond the last page ({last_page}) of the "
                    f"{escape(_DIFF_KIND_LABELS[kind].lower())} diff "
                    "records with these filters.</p>"
                    f'<p><a class="t" href="{last_href}">Go to the last page</a></p></div>'
                )
                h._send_html(404, _srv._html_page("Page not found", body, drawer_html=drawer))
                return
        body = _diff_page_html(
            store,
            _effective_diff_policy(h),
            kind,
            verdict,
            page,
            served,
            Path(h.diff_db).stem,
            getattr(h, "diff_sha", None),
        )
        h._send_html(200, _srv._html_page("Diff", body, drawer_html=drawer))
    finally:
        store.close()


def handle_api_diff(ctx: RequestContext) -> None:
    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    served = _served_build(conn)
    store, err = _open_diff_store(h)
    if store is None:
        msg = (
            "No pinned diff artifact is attached to this server."
            if err == "diff_not_configured"
            else "The attached diff artifact could not be read."
        )
        h._send_json({"error": err, "detail": msg}, 503)
        return
    try:
        ok, code, msg = diff_store.policy_decision(store, _effective_diff_policy(h))
        if not ok:
            h._send_json({"error": code, "detail": msg}, 503)
            return
        diff_id = Path(h.diff_db).stem
        effective_policy = _effective_diff_policy(h)
        if ctx.path.rstrip("/") == "/api/v1/diff":
            h._send_json(_diff_envelope(store, effective_policy, served, diff_id))
            return
        kind = ctx.path.rstrip("/").rsplit("/", 1)[1]
        if kind not in diff_store.KINDS:
            h._send_json({"error": "unknown_kind", "kinds": sorted(store.kinds_meta)}, 400)
            return
        if not store.has_kind(kind):
            h._send_json(
                {"error": "kind_not_in_diff", "kind": kind, "kinds": sorted(store.kinds_meta)}, 400
            )
            return
        verdict = h._one(ctx.qs, "verdict") or "all"
        if verdict not in diff_store.VERDICTS:
            h._send_json(
                {"error": "unknown_verdict", "verdict": verdict, "verdicts": list(diff_store.VERDICTS)},
                400,
            )
            return
        page_raw = h._one(ctx.qs, "page")
        page = 1
        if page_raw:
            if not _INT_RE.match(page_raw) or int(page_raw) < 1:
                h._send_json({"error": "invalid_page", "page": page_raw}, 400)
                return
            page = int(page_raw)
        size_raw = h._one(ctx.qs, "page_size")
        page_size = diff_store.PAGE_SIZE
        if size_raw:
            if not _INT_RE.match(size_raw) or not (1 <= int(size_raw) <= diff_store.MAX_PAGE_SIZE):
                h._send_json(
                    {
                        "error": "invalid_page_size",
                        "page_size": size_raw,
                        "max": diff_store.MAX_PAGE_SIZE,
                    },
                    400,
                )
                return
            page_size = int(size_raw)
        rows, total = store.entities(kind, verdict, page, page_size)
        last_page = max(1, -(-total // page_size))
        if page > last_page:
            h._send_json(
                {"error": "page_not_found", "page": page, "last_page": last_page, "total": total},
                404,
            )
            return
        envelope = _diff_envelope(store, effective_policy, served, diff_id)
        envelope.update({
            "kind": kind,
            "verdict": verdict,
            "total": total,
            "page": page,
            "page_size": page_size,
            "rows": rows,
        })
        h._send_json(envelope)
    finally:
        store.close()


def handle_api_data_releases(ctx: RequestContext) -> None:
    h = ctx.handler
    rel_list = getattr(h, "release_releases", None)
    if not rel_list:
        h._send_json(
            {"error": "releases_not_configured", "detail": "No data release recorded."}, 503
        )
        return
    if ctx.path.rstrip("/") == "/api/v1/data-releases":
        page_raw = h._one(ctx.qs, "page")
        page = 1
        if page_raw:
            if not _INT_RE.match(page_raw) or int(page_raw) < 1:
                h._send_json({"error": "invalid_page", "page": page_raw}, 400)
                return
            page = int(page_raw)
        size_raw = h._one(ctx.qs, "page_size")
        page_size = diff_store.PAGE_SIZE
        if size_raw:
            if not _INT_RE.match(size_raw) or not (1 <= int(size_raw) <= diff_store.MAX_PAGE_SIZE):
                h._send_json(
                    {
                        "error": "invalid_page_size",
                        "page_size": size_raw,
                        "max": diff_store.MAX_PAGE_SIZE,
                    },
                    400,
                )
                return
            page_size = int(size_raw)
        summaries = [_release_summary(r) for r in rel_list]
        total = len(summaries)
        last_page = max(1, -(-total // page_size))
        if page > last_page:
            h._send_json(
                {"error": "page_not_found", "page": page, "last_page": last_page, "total": total},
                404,
            )
            return
        start = (page - 1) * page_size
        h._send_json({
            "releases": summaries[start : start + page_size],
            "total": total,
            "page": page,
            "page_size": page_size,
        })
        return
    rid = ctx.path.rstrip("/").rsplit("/", 1)[1]
    if not releases.valid_release_id(rid):
        h._send_json({"error": "not_found"}, 404)
        return
    rel = next((r for r in rel_list if r["id"] == rid), None)
    if rel is None:
        h._send_json({"error": "not_found"}, 404)
        return
    sc, _reasons, _served_build = _release_served_check(h, ctx.conn, rel)
    payload = dict(rel)
    payload["served_check"] = sc
    h._send_json(payload)


def handle_data_releases_page(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    drawer = _srv._banner_html(
        conn, getattr(h, "code_sha", None), release=getattr(h, "release_current", None)
    )
    rel_list = getattr(h, "release_releases", None)
    if not rel_list:
        h._send_html(
            503,
            _srv._html_page(
                "Data releases",
                _diff_state_body(
                    "No data release recorded",
                    "No release metadata is attached to this server. "
                    "Releases are minted by an operator at release creation; "
                    "none is recorded here yet.",
                ),
                drawer_html=drawer,
            ),
        )
        return
    pin_banner = ""
    current = releases.current_release(rel_list)
    if current is not None:
        pin_sc, _pin_reasons, pin_build = _release_served_check(h, conn, current)
        pin_banner = _release_index_pin_banner_html(pin_sc, current, pin_build)
    h._send_html(
        200,
        _srv._html_page(
            "Data releases",
            _data_releases_index_html(
                rel_list, pin_banner_html=pin_banner
            ),
            drawer_html=drawer,
        ),
    )


def handle_data_release_detail_page(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    drawer = _srv._banner_html(
        conn, getattr(h, "code_sha", None), release=getattr(h, "release_current", None)
    )
    rel_list = getattr(h, "release_releases", None)
    rid = ctx.path.rstrip("/").rsplit("/", 1)[1]
    rel = None
    if rel_list and releases.valid_release_id(rid):
        rel = next((r for r in rel_list if r["id"] == rid), None)
    if rel is None:
        msg = (
            "No release metadata is attached to this server."
            if not rel_list
            else f"No data release recorded with id “{rid}”."
        )
        h._send_html(
            404,
            _srv._html_page("Not found", _diff_state_body("Unknown release", msg), drawer_html=drawer),
        )
        return
    sc, reasons, served_build = _release_served_check(h, conn, rel)
    current_id = (getattr(h, "release_current", None) or {}).get("id")
    h._send_html(
        200,
        _srv._html_page(
            f"Data release {rid}",
            _data_release_detail_html(
                rel,
                served_check=sc,
                reasons=reasons,
                served_build=served_build,
                current_id=current_id,
            ),
            drawer_html=drawer,
        ),
    )
