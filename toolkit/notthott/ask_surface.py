"""/ask HTML surface handler."""

from __future__ import annotations

from html import escape
from typing import TYPE_CHECKING

if TYPE_CHECKING:
    from .routes import RequestContext


def handle_ask_page(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    query = h._one(ctx.qs, "q")
    # Rare Slice 4: "rare mobs in <zone>" resolves via the
    # npc.rare ask intent (oracle annotation); the Slice 1
    # interim redirect to npc search applies to /search only.
    ask_wconn = h._open_world() if h.world_db else None
    ask_oconn = h._open_oracle() if h.oracle_db else None
    from . import diff_surface
    ask_diff_store, _ = diff_surface._open_diff_store(h)
    try:
        ask_body = _srv._ask_html(conn, query, ask_wconn, h.map_art_dir, ask_oconn, diff_store=ask_diff_store)
    finally:
        if ask_wconn is not None:
            ask_wconn.close()
        if ask_oconn is not None:
            ask_oconn.close()
        if ask_diff_store is not None:
            ask_diff_store.close()
    h._send_html(
        200,
        _srv._html_page(
            "Ask",
            ask_body,
            drawer_html=_srv._banner_html(conn, getattr(h, "code_sha", None), release=getattr(h, "release_current", None)),
            icons_enabled=bool(h.icons_dir),
        ),
    )


def ask_reputation_clarify_view(result: dict, build: dict, hotfix: dict) -> tuple[str, str, list[str]]:
    reason = result.get("reason")
    cands = result.get("candidates") or []
    trace = [f"build · {build.get('version')}", f"hotfix · {hotfix.get('status')}"]
    if reason:
        trace.append(f"reason · {reason}")
    if reason == "faction_table_unavailable":
        return (
            "Faction data unavailable",
            "The client Faction table is not present in this export.",
            trace,
        )
    if cands:
        sample = ", ".join(str(c.get("name") or f"#{c.get('id')}") for c in cands[:5])
        body = (
            f"Name a faction to see its reputation overview and reward rows (for example: {sample})."
        )
    else:
        body = "Name a faction (by name or ID, e.g. 'Stormwind reputation' or 'faction 72') to see its reputation overview."
    return "Which faction?", body, trace


def ask_reputation_view(result: dict, build: dict, hotfix: dict) -> tuple[str, str, list[str]]:
    entity = result.get("entity") or {}
    view = result.get("view") or {}
    fid = entity.get("id")
    fname = str(entity.get("name") or f"Faction #{fid}")
    avail = str(view.get("availability") or "empty")
    served_layer = str(view.get("served_layer") or "world:questie")
    total = int(view.get("total_matching") or 0)
    conflicts_total = int(view.get("conflicts_total") or 0)
    missing = list(result.get("missing") or [])
    faction = view.get("faction") or {}

    trace = [f"faction · {fname} · {fid}"] if fid is not None else ["faction · unresolved"]
    trace.append(f"reputation · availability {avail}")
    if avail != "unavailable":
        trace.append(f"layer · {served_layer}")
    if conflicts_total:
        trace.append(f"gap · rep_reward_conflicts {conflicts_total}")
    for m in missing:
        trace.append(f"missing · {m}")
    trace.append(f"build · {build.get('version')}")
    trace.append(f"hotfix · {hotfix.get('status')}")

    if avail == "unavailable":
        return (
            f"{fname} — reputation rewards unavailable",
            (
                "Oracle reputation-reward layer is not attached in this runtime; "
                f"client Faction #{fid} metadata is shown (missing: {', '.join(missing) or 'reputation_rewards'})."
            ),
            trace,
        )
    if total == 0 and conflicts_total == 0:
        return (
            f"{fname} — 0 reputation reward quests recorded",
            (
                f"No quest reputation rewards recorded for {fname} in {served_layer}. "
                f"Client metadata: reputation_index={faction.get('reputation_index')}, "
                f"template_rows={faction.get('template_rows', 0)}, "
                f"item_links={faction.get('item_link_rows', 0)}."
            ),
            trace,
        )
    if conflicts_total:
        main = f"{fname}: {total} rep quests ({conflicts_total} per-faction conflicts)"
        body = (
            f"Served layer: {served_layer}. {conflicts_total} quest(s) disagree with Polestar "
            f"for {fname} (listed in the per-faction conflict drawer; no layer silently preferred)."
        )
    else:
        main = f"{fname}: {total} rep quests"
        body = (
            f"Served layer: {served_layer}. All {total} quest reward row(s) agree across wired layers; "
            f"template_rows={faction.get('template_rows', 0)}, item_links={faction.get('item_link_rows', 0)}."
        )
    if missing:
        body += f" Missing fields: {', '.join(missing)}."
    return main, body, trace


def ask_reputation_html(view: dict) -> str:
    """Server-rendered faction reputation overview + per-faction conflict drawer (R2)."""
    if not isinstance(view, dict) or view.get("kind") != "reputation":
        return ""
    faction = view.get("faction") or {}
    fid = faction.get("id")
    fname = str(faction.get("name") or f"Faction #{fid}")
    avail = str(view.get("availability") or "empty")
    served_layer = str(view.get("served_layer") or "world:questie")
    rows = view.get("rows") or []
    total = int(view.get("total_matching") or 0)
    truncated = bool(view.get("truncated"))
    conflicts = view.get("conflicts") or []
    conflicts_total = int(view.get("conflicts_total") or 0)
    conflicts_truncated = bool(view.get("conflicts_truncated"))

    def _fmt_amt(val: object) -> str:
        if val is None:
            return "not in layer"
        if isinstance(val, float) and val.is_integer():
            return f"{int(val):+d}"
        if isinstance(val, int):
            return f"{val:+d}"
        return str(val)

    parts: list[str] = ['<div class="reputation-ask">']

    # Existing client reputation metadata
    desc_state = faction.get("description_state")
    if desc_state == "present":
        desc_html = escape(str(faction.get("description") or ""))
    elif desc_state == "empty":
        desc_html = '<span class="muted">empty (present, no description)</span>'
    else:
        desc_html = '<span class="muted">not recorded (missing)</span>'

    parent_id = faction.get("parent_id") or 0
    parent_name = faction.get("parent_name")
    if not parent_id:
        parent_html = "—"
    elif parent_name:
        parent_html = f'<a href="/factions/{int(parent_id)}">{escape(str(parent_name))}</a> (#{int(parent_id)})'
    else:
        parent_html = f"Faction #{int(parent_id)} (name not resolved)"

    rep_idx = faction.get("reputation_index")
    rep_idx_html = str(rep_idx) if rep_idx is not None else "not recorded"
    parts.append(
        '<div class="rep-meta">'
        f"<p>{desc_html}</p>"
        f'<p class="muted">Reputation index: {escape(rep_idx_html)} · '
        f"Parent: {parent_html} · "
        f"Template rows: {int(faction.get('template_rows') or 0)} · "
        f"Item links: {int(faction.get('item_link_rows') or 0)}</p>"
        "</div>"
    )

    if rows:
        row_html = []
        for r in rows:
            qid = int(r["quest_id"])
            qtitle = r.get("quest_title")
            qlabel = escape(str(qtitle)) if qtitle else f"Quest #{qid}"
            lvl = str(r["level"]) if r.get("level") is not None else "—"
            amt = escape(_fmt_amt(r.get("amount")))
            layer = escape(str(r.get("layer") or served_layer))
            status_cell = "Disputed (see drawer)" if r.get("conflict") else "Agreed"
            row_html.append(
                f'<tr><td><a href="/quests/{qid}">{qlabel}</a></td>'
                f'<td class="num">{escape(lvl)}</td>'
                f'<td class="num">{amt}</td>'
                f"<td>{layer}</td>"
                f"<td>{status_cell}</td></tr>"
            )
        cap_note = f" (showing first {len(rows)} of {total})" if truncated else ""
        parts.append(
            f"<h3>Quest reputation rewards ({escape(served_layer)}){escape(cap_note)}</h3>"
            '<div class="sources-tablewrap"><table class="sources-table">'
            "<thead><tr><th>Quest</th><th>Level</th><th>Amount</th><th>Layer</th><th>Status</th></tr></thead>"
            f"<tbody>{''.join(row_html)}</tbody></table></div>"
        )
    elif avail == "unavailable":
        parts.append('<p class="muted">Quest reputation rewards unavailable: Oracle layer not attached.</p>')

    if conflicts_total > 0:
        first_c = conflicts[0]
        c_layer = str(first_c.get("chosen_layer") or "world:questie")
        o_layer = str(first_c.get("other_layer") or "world:polestar")
        c_build = first_c.get("chosen_build")
        o_build = first_c.get("other_build")
        c_hdr = f"{c_layer} ({c_build})" if c_build else c_layer
        o_hdr = f"{o_layer} ({o_build})" if o_build else o_layer
        c_rows_html = []
        for c in conflicts:
            qid = int(c["quest_id"])
            qtitle = c.get("quest_title")
            qlabel = escape(str(qtitle)) if qtitle else f"Quest #{qid}"
            c_val = escape(_fmt_amt(c.get("chosen_amount")))
            o_val = escape(_fmt_amt(c.get("other_amount")))
            c_rows_html.append(
                f'<tr><td><a href="/quests/{qid}">{qlabel}</a></td>'
                f'<td class="num">{c_val}</td>'
                f'<td class="num">{o_val}</td></tr>'
            )
        c_note = (
            f'<p class="muted">Showing first {len(conflicts)} of {conflicts_total} conflicts for {escape(fname)}. '
            "Both layers are shown with no silent precedence.</p>"
            if conflicts_truncated
            else f'<p class="muted">Both layers are shown for {escape(fname)} with no silent precedence.</p>'
        )
        parts.append(
            f'<details class="rep-conflicts-drawer">'
            f"<summary>Per-faction reward conflicts ({conflicts_total}) — "
            f"{escape(c_layer)} vs {escape(o_layer)}</summary>"
            + c_note
            + '<div class="sources-tablewrap"><table class="sources-table">'
            + f"<thead><tr><th>Quest</th><th>{escape(c_hdr)}</th><th>{escape(o_hdr)}</th></tr></thead>"
            + f"<tbody>{''.join(c_rows_html)}</tbody></table></div>"
            + "</details>"
        )

    if fid is not None:
        parts.append(
            f'<p class="muted" style="margin-top:8px">Full faction record: '
            f'<a href="/factions/{int(fid)}">/factions/{int(fid)}</a>.</p>'
        )
    parts.append("</div>")
    return "".join(parts)
