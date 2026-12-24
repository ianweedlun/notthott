"""Record detail HTML surface handlers and co-located item/spell detail renderers."""

from __future__ import annotations

import sqlite3
from html import escape
from pathlib import Path

from . import ask as ask_engine
from . import held_drops, schema, trainers_surface, vendors_surface
from typing import TYPE_CHECKING

if TYPE_CHECKING:
    from .routes import RequestContext


def _item_field_display(field: str, value: object, fields: dict) -> str:
    """HTML display text for one item field: decoded enums, honest level 0."""
    from . import server as _srv

    if field == "class_id" and isinstance(value, int):
        name = _srv._ITEM_CLASS_NAMES.get(value)
        return f"{name} ({value})" if name else str(value)
    if field == "subclass_id" and isinstance(value, int):
        per_class = _srv._ITEM_SUBCLASS_NAMES.get(fields.get("class_id"))
        name = per_class.get(value) if per_class else None
        return f"{name} ({value})" if name else str(value)
    if field == "inventory_type" and isinstance(value, int):
        name = _srv._INVENTORY_TYPE_NAMES.get(value)
        return f"{name} ({value})" if name else str(value)
    if field == "quality_id" and value is not None:
        name = ask_engine.quality_name(value)
        return f"{name.capitalize()} ({value})" if name else str(value)
    if field == "required_level" and value == 0:
        # Verified against the export (e.g. items 4977/6802/6829/281289): 0 is
        # the stored value and reads as "no minimum level", not a level a
        # player must reach. Say so instead of printing a bare "0".
        return "0 (no minimum level)"
    return _srv._fmt(value)


def _item_set_memberships(conn: sqlite3.Connection, item_id: int) -> list[tuple[int, str | None]]:
    """Sets whose ItemSet.ItemID_* slots contain ``item_id`` (id, name)."""
    from . import server as _srv

    if not _srv._has_table(conn, "ItemSet"):
        return []
    try:
        cols = [r[1] for r in conn.execute("PRAGMA table_info(ItemSet)")]
        slot_cols = sorted(
            (c for c in cols if c.startswith("ItemID_") and c[7:].isdigit()),
            key=lambda c: int(c[7:]),
        )
        if not slot_cols:
            return []
        cond = " OR ".join(f"{c} = ?" for c in slot_cols)
        rows = conn.execute(
            f"SELECT ID, Name_lang FROM ItemSet WHERE {cond} ORDER BY ID",
            [item_id] * len(slot_cols),
        ).fetchall()
    except sqlite3.Error:
        return []
    return [(int(r["ID"]), r["Name_lang"]) for r in rows]


def _spell_icon_tile_html(
    icon_id: object, *, icons_enabled: bool, icons_dir: str = ""
) -> str:
    """Spell hero icon tile (MEDIA-NA-DISPOSITION-BRIEF §3 D1-1).

    Server-rendered and JS-off safe: an ``<img>`` is emitted only when the
    export carries a nonzero ``SpellMisc.SpellIconFileDataID`` and the icon
    sidecar actually holds that PNG. Otherwise the deliberate "?" placeholder
    tile is emitted with no image element (never an empty-src ``<img>``).
    """
    has_fdid = (
        isinstance(icon_id, int) and not isinstance(icon_id, bool) and icon_id > 0
    )
    has_png = False
    if icons_enabled and has_fdid and icons_dir:
        try:
            has_png = (Path(icons_dir) / f"{icon_id}.png").is_file()
        except OSError:
            has_png = False
    if has_png:
        return (
            '<span class="tt-icon spell-icon" data-icon-state="image" '
            'aria-hidden="true"><span class="noicon">?</span>'
            f'<img src="/icons/{icon_id}.png" alt=""></span>'
        )
    return (
        '<span class="tt-icon spell-icon" data-icon-state="placeholder" '
        'aria-hidden="true"><span class="noicon">?</span></span>'
    )


def _item_set_icon_tile_html(
    icon_id: object, *, icons_enabled: bool, icons_dir: str = ""
) -> str:
    """Item-set header icon tile (MEDIA-NA-DISPOSITION-BRIEF §3 D1-2).

    Server-rendered and JS-off safe: an ``<img>`` is emitted only when a
    derived member item carries a nonzero ``Item.IconFileDataID`` and the
    icon sidecar actually holds that PNG. Otherwise the deliberate "?"
    placeholder tile is emitted with no image element (never an empty-src
    ``<img>``).
    """
    has_fdid = (
        isinstance(icon_id, int) and not isinstance(icon_id, bool) and icon_id > 0
    )
    has_png = False
    if icons_enabled and has_fdid and icons_dir:
        try:
            has_png = (Path(icons_dir) / f"{icon_id}.png").is_file()
        except OSError:
            has_png = False
    if has_png:
        return (
            '<span class="set-icon" data-icon-state="image" '
            'aria-hidden="true"><span class="noicon">?</span>'
            f'<img src="/icons/{icon_id}.png" alt=""></span>'
        )
    return (
        '<span class="set-icon" data-icon-state="placeholder" '
        'aria-hidden="true"><span class="noicon">?</span></span>'
    )


def _detail_html(
    conn: sqlite3.Connection,
    kind: str,
    ident: int,
    rec: dict,
    *,
    icons_enabled: bool = False,
    icons_dir: str = "",
    code: dict[str, str] | None = None,
    models_dir: str = "",
    drop_sources_ctx: dict | None = None,
    sold_by_ctx: dict | None = None,
    taught_by_ctx: dict | None = None,
    release: dict | None = None,
) -> tuple[int, str]:
    from . import server as _srv

    drawer = _srv._banner_html(conn, code, release)
    if rec["availability"] == "not_available":
        body = (
            '<div class="wrap-detail"><div class="crumb"><a href="/">Home</a></div>'
            f"<h1>Not available</h1><p>No {escape(kind)} record with ID {ident}.</p></div>"
        )
        return 404, _srv._html_page(f"{kind} {ident} not available", body, drawer_html=drawer, icons_enabled=icons_enabled)

    fields = rec["fields"]
    prov = rec.get("provenance") or {}
    name = fields.get("name") or "not available"
    is_item = kind == "item"

    def display(field: str, value: object) -> str:
        if value is None:
            return '<span class="missing">not in export</span>'
        if value == "":
            return '<span class="empty">empty — present, no text</span>'
        if is_item:
            return _item_field_display(field, value, fields)
        return escape(str(value))

    class_word = _srv._ITEM_CLASS_NAMES.get(fields.get("class_id")) if is_item else None
    subclass_word = None
    if is_item:
        per_class = _srv._ITEM_SUBCLASS_NAMES.get(fields.get("class_id"))
        subclass_word = per_class.get(fields.get("subclass_id")) if per_class else None
    inv_word = _srv._INVENTORY_TYPE_NAMES.get(fields.get("inventory_type")) if is_item else None
    type_parts = [w for w in (class_word, subclass_word, inv_word) if w]
    type_line = " · ".join(type_parts) if type_parts else ("Item" if is_item else "Spell")

    # Spell tooltip hero (record page only): resolve template tokens from
    # SpellEffect with per-token provenance chips / honest unresolved
    # states. API and embed stay on the raw fields (SPELL-TOOLTIP-BRIEF §2).
    spell_tokens: list[str] = []
    spell_resolutions: dict[str, dict] = {}
    spell_dup_fields: list[str] = []
    _meta_map: dict[str, str] = {}
    if not is_item:
        try:
            _meta_map = schema.meta(conn)
        except Exception:
            _meta_map = {}
        _seen_tok: set[str] = set()
        for _f in ("description", "subtext", "aura_description"):
            for _m in ask_engine._TEMPLATE_UNIT_RE.finditer(str(fields.get(_f) or "")):
                if _m.group(0) not in _seen_tok:
                    _seen_tok.add(_m.group(0))
                    spell_tokens.append(_m.group(0))
        spell_resolutions = ask_engine.resolve_spell_template(conn, ident, spell_tokens)

    def _tok_state_copy(res: dict) -> str:
        state = res.get("state") or ""
        if state == "not-in-export":
            src = res.get("source_spell")
            if res.get("via_spell") is not None and src is not None and src != ident:
                return f"not in export (spell {src})"
            if src is not None and src != ident:
                return f"not in export (spell {src})"
            return "not in export"
        if state == "slot-absent":
            return "not resolved — slot absent"
        if state == "ambiguous":
            rows_n = res.get("rows") or 0
            return (f"not resolved — ambiguous slot ({rows_n} rows, values differ)"
                    if rows_n else "not resolved — ambiguous slot")
        if state == "scales":
            return "not resolved — scales with level"
        if state == "duration":
            return "not resolved — duration not wired"
        if state == "expression":
            return "not resolved — expression cannot be evaluated"
        return "not resolved — token semantics not defined"

    def _source_desc(src: dict, *, full: bool) -> str:
        # Full form (chip title) carries the client: prefix; the panel's
        # short source stays behind the disclosure's wording (YELLOW-6).
        parts = [f"client:SpellEffect.{src.get('column', '')}" if full
                 else f"SpellEffect.{src.get('column', '')}"]
        if src.get("via_spell") is not None:
            parts.append(f"spell {src['via_spell']} → spell {src.get('source_spell')}")
        else:
            parts.append(f"spell {src.get('source_spell')}")
        parts.append(f"slot {src.get('slot')}")
        rows_n = src.get("rows") or 0
        parts.append("1 row agrees" if rows_n == 1 else f"{rows_n} rows agree")
        if full:
            parts.append("difficulty 0 (base/all)")
            if src.get("confidence") == "lower":
                parts.append("lower confidence")
            parts.append(f"build {_meta_map.get('build_version') or 'unknown'}")
            parts.append(_meta_map.get("locale") or "unknown locale")
            parts.append(f"dbcache {_meta_map.get('dbcache_status') or 'unknown'}")
        return " · ".join(str(p) for p in parts)

    def _chip_html(res: dict) -> str:
        descs = [_source_desc(s, full=True) for s in res.get("sources") or []]
        title = "; ".join(descs)
        return (f'<span class="src-chip source-chip" title="{escape(title)}" '
                f'aria-label="Source: {escape(title)}">SpellEffect</span>')

    def _render_spell_line(text: str) -> str:
        out = ""
        pos = 0
        for m in ask_engine._TEMPLATE_UNIT_RE.finditer(text):
            out += escape(text[pos:m.start()])
            unit = m.group(0)
            res = spell_resolutions.get(unit) or {}
            if res.get("status") == "resolved":
                out += f"{escape(str(res.get('value')))}{_chip_html(res)}"
            else:
                out += (f'<span class="tok-unres">{escape(unit)} '
                        f'<span class="tok-state">({_tok_state_copy(res)})</span></span>')
            pos = m.end()
        out += escape(text[pos:])
        return out

    # Tooltip hero card: in-game look, raw values only, no build line (that
    # lives in the header Details drawer now).
    h1_style = _srv._quality_style(fields.get("quality_id")) if is_item else ' style="color:#8fb3e8"'
    icon = (
        _srv._icon_tile_html(fields.get("icon_id"), "tt-icon", icons_enabled=icons_enabled)
        if is_item else
        _spell_icon_tile_html(
            fields.get("icon_id"), icons_enabled=icons_enabled, icons_dir=icons_dir
        )
    )
    # Spell hero icon provenance chip (D1-1): build-pinned client layer label
    # beside the tile; shown whenever the export carries a nonzero FDID.
    icon_chip = ""
    _icon_fdid = fields.get("icon_id")
    if (not is_item and isinstance(_icon_fdid, int)
            and not isinstance(_icon_fdid, bool) and _icon_fdid > 0):
        _icon_title = " · ".join(str(p) for p in (
            "client:SpellMisc.SpellIconFileDataID",
            f"build {_meta_map.get('build_version') or 'unknown'}",
            _meta_map.get("locale") or "unknown locale",
            f"dbcache {_meta_map.get('dbcache_status') or 'unknown'}",
        ))
        icon_chip = (
            f'<span class="src-chip icon-chip" title="{escape(_icon_title)}" '
            f'aria-label="Source: {escape(_icon_title)}">'
            "client:SpellMisc.SpellIconFileDataID</span>"
        )
    tt_lines = []
    if is_item and fields.get("item_level") is not None:
        tt_lines.append(f'<div class="tt-line">Item Level {escape(str(fields["item_level"]))}</div>')
    if is_item and fields.get("required_level") is not None:
        req = fields["required_level"]
        req_text = "No minimum level" if req == 0 else f"Requires Level {req}"
        tt_lines.append(f'<div class="tt-line req">{escape(req_text)}</div>')
    desc = fields.get("description")
    if is_item and desc:
        tt_lines.append(f'<div class="tt-desc">{escape(str(desc))}</div>')
    if not is_item:
        _seen_raw: set[str] = set()
        _hero_rendered = False
        for _field, _cls in (("description", "tt-desc"), ("subtext", "tt-desc"),
                             ("aura_description", "tt-aura")):
            _raw = fields.get(_field)
            if not _raw:
                continue
            _raw_s = str(_raw)
            if _raw_s in _seen_raw:
                spell_dup_fields.append(_field)
                continue
            _seen_raw.add(_raw_s)
            tt_lines.append(f'<div class="{_cls}">{_render_spell_line(_raw_s)}</div>')
            _hero_rendered = True
        if not _hero_rendered and all(fields.get(f) == "" for f in
                                       ("description", "subtext", "aura_description")):
            tt_lines.append('<div class="empty-note">empty — present, no text</div>')
    elif fields.get("aura_description"):
        tt_lines.append(f'<div class="tt-aura">{escape(str(fields["aura_description"]))}</div>')
    if rec["availability"] == "partial" or rec.get("missing"):
        tt_lines.append('<div class="tt-partial">Some fields are not in this export — see below.</div>')
    ttcard = (
        '<div class="ttcard' + ('' if is_item else ' spell') + '"><div class="tt-head">' + icon
        + f"<h1{h1_style}>{escape(str(name))}</h1></div>"
        + f'<div class="tt-type">{escape(type_line)}</div>'
        + (f'<div class="tt-type">{icon_chip}</div>' if icon_chip else '')
        + "".join(tt_lines) + "</div>"
    )

    # Plain-language first line beside the hero.
    if is_item:
        bits = []
        if fields.get("item_level") is not None:
            bits.append(f"Item Level {fields['item_level']}")
        if fields.get("required_level") is not None:
            bits.append("no minimum level" if fields["required_level"] == 0 else f"requires level {fields['required_level']}")
        first = f"{name} — {escape(type_line)}" + (f", {', '.join(bits)}." if bits else ".")
    else:
        sub = fields.get("subtext")
        first = escape(str(name)) + (f" — {escape(str(sub))}." if sub else " — a spell in this export.")

    field_labels = {
        "name": "Name", "description": "Description", "item_level": "Item level",
        "required_level": "Required level", "quality_id": "Quality",
        "class_id": "Class", "subclass_id": "Subclass",
        "inventory_type": "Inventory type", "material": "Material", "icon_id": "Icon file ID",
        "subtext": "Subtext", "aura_description": "Aura description",
    }
    if is_item:
        grid_fields = ("name", "description", "item_level", "required_level", "quality_id",
                       "class_id", "subclass_id", "inventory_type")
    else:
        grid_fields = ("name", "subtext", "description", "aura_description")
    grid_rows = ""
    for f in grid_fields:
        p = prov.get(f) or {}
        # Density S3 (PAGE-DENSITY-BRIEF §3/§8 ruling 3): the row-expand
        # keeps the status span only; source/build/locale live in the
        # "Where this came from" disclosure below, not beside every row.
        prov_spans = "".join(
            f"<span>{escape(label)} <b>{escape(str(p.get(key) or '—'))}</b></span>"
            for label, key in (("status", "status"),)
        )
        grid_rows += (
            f'<div class="frow"><span class="fl">{escape(field_labels.get(f, f))}</span>'
            f'<span class="fv">{display(f, fields.get(f))}</span></div>'
            f'<div class="prov">{prov_spans}</div>'
        )

    # Full provenance behind one disclosure — including the raw Material /
    # Icon file ID values, which stay out of the primary grid (RED-6b).
    prov_rows = ""
    for f, p in prov.items():
        value_text = _item_field_display(f, fields.get(f), fields) if is_item else _srv._fmt(fields.get(f))
        prov_rows += (
            f"<tr><th>{escape(f)}</th><td>{value_text}</td>"
            f"<td>{escape(p.get('source') or '—')}</td><td>{escape(p.get('status') or '—')}</td>"
            f"<td>{escape(p.get('build') or '—')}</td><td>{escape(p.get('locale') or '—')}</td></tr>"
        )

    extra = ""
    conflicts = rec.get("conflicts") or []
    if conflicts:
        rows = "".join(
            f"<tr><td>{escape(c.get('field', '—'))}</td><td>{_srv._fmt(c.get('client'))}</td>"
            f"<td>{_srv._fmt(c.get('secondary'))}</td></tr>" for c in conflicts
        )
        extra += (
            "<section><h2>Secondary source conflicts</h2><table><tr><th>Field</th><th>Client</th>"
            f"<th>Secondary</th></tr>{rows}</table>"
            '<p class="muted">The client value remains primary; review the secondary value and open a correction.</p></section>'
        )
    stale = rec.get("stale") or {}
    if stale.get("reasons"):
        extra += (
            "<section><h2>Stale secondary source</h2>"
            f"<p>{escape('; '.join(stale.get('reasons') or []))}</p>"
            '<p class="muted">The client value remains primary; do not treat the secondary snapshot as current.</p></section>'
        )

    effects_html = ""
    if not is_item and spell_tokens:
        tokens = spell_tokens
        resolved_n = sum(1 for t in tokens
                         if spell_resolutions.get(t, {}).get("status") == "resolved")
        erows = ""
        for tok in tokens:
            res = spell_resolutions.get(tok) or {}
            if res.get("status") == "resolved":
                src_short = "; ".join(_source_desc(s, full=False) for s in res.get("sources") or [])
                if res.get("confidence") == "lower":
                    src_short += " · lower confidence"
                erows += (f'<div class="erow"><span class="tok">{escape(tok)}</span>'
                          f'<span class="val">{escape(str(res.get("value")))}</span>'
                          f'<span class="src">{escape(src_short)}</span></div>')
            else:
                erows += (f'<div class="erow"><span class="tok">{escape(tok)}</span>'
                          f'<span class="val unres">{escape(_tok_state_copy(res))}</span>'
                          f'<span class="src"></span></div>')
        # Audit-only rows: effect slots no text token references, and any
        # field identical to an earlier hero line (shown once in the hero).
        referenced_slots: set[int] = set()
        for tok in tokens:
            for mm in ask_engine._PLACEHOLDER_RE.finditer(tok):
                if mm.group(1) is not None:
                    continue
                if mm.group(2) == "s" and mm.group(3) and int(mm.group(3)) >= 1:
                    referenced_slots.add(int(mm.group(3)) - 1)
                elif mm.group(2) == "x":
                    referenced_slots.add(int(mm.group(3)) - 1 if mm.group(3) else 0)
                elif mm.group(4) == "x":
                    referenced_slots.add(0)
        for slot_row in ask_engine.spell_effect_audit_slots(conn, ident):
            if slot_row["slot"] in referenced_slots:
                continue
            if slot_row["status"] == "resolved" and slot_row.get("value") is not None:
                val_txt = str(slot_row["value"])
            else:
                val_txt = _tok_state_copy({"state": slot_row.get("state") or "",
                                           "rows": slot_row.get("rows") or 0,
                                           "source_spell": ident, "via_spell": None})
            erows += (f'<div class="erow audit"><span class="tok">effect slot {slot_row["slot"]}</span>'
                      f'<span class="val">{escape(val_txt)}</span>'
                      f'<span class="src">not referenced by text</span></div>')
        _field_labels = {"description": "Description", "subtext": "Subtext",
                         "aura_description": "Aura description"}
        for dup_field in spell_dup_fields:
            erows += (f'<div class="erow audit"><span class="tok">{escape(_field_labels.get(dup_field, dup_field))}</span>'
                      f'<span class="val">identical to an earlier line — shown once in hero</span>'
                      f'<span class="src"></span></div>')
        effects_html = (
            '<div class="effects"><div class="effects-head"><h2>Template variables</h2>'
            f'<span class="hint">{len(tokens)} found · {resolved_n} resolved · '
            f'{len(tokens) - resolved_n} unresolved</span></div>'
            + erows
            + '<div class="effects-foot">Resolved values come from SpellEffect rows '
              'for this spell. Anything else is shown as not resolved or not in export '
              'rather than guessed.</div></div>'
        )
        # Template-variable provenance joins the one main disclosure
        # below (YELLOW-6: no second "Where this came from" flap).
        prov_rows += (
            "<tr><th>template variables</th><td>Resolved values come from "
            "client:SpellEffect rows for this spell. Anything not listed there is shown as not resolved "
            "or not in export rather than guessed.</td><td>client:SpellEffect</td><td>available</td><td>—</td><td>—</td></tr>"
        )

    item_set_html = ""
    if is_item:
        memberships = _item_set_memberships(conn, ident)
        if memberships:
            links = ", ".join(
                f'<a href="/item-sets/{sid}">{_srv._qescape(name) if name else f"Item set {sid}"}</a>'
                for sid, name in memberships
            )
            item_set_html = (
                f'<section><h2>Item set</h2><p>Part of {links}.</p></section>'
            )

    drop_sources_html = ""
    if is_item and drop_sources_ctx is not None:
        drop_sources_html = held_drops.render_drop_sources_section(drop_sources_ctx, ident)
        prov_rows += held_drops.drop_sources_drawer_rows(drop_sources_ctx)

    sold_by_html = ""
    if is_item and sold_by_ctx is not None:
        sold_by_html = vendors_surface.render_item_sold_by_section(sold_by_ctx, ident)
        prov_rows += vendors_surface.sold_by_drawer_rows(sold_by_ctx)

    taught_by_html = ""
    if not is_item and taught_by_ctx is not None:
        taught_by_html = trainers_surface.render_spell_taught_by_section(taught_by_ctx, ident)
        prov_rows += trainers_surface.taught_by_drawer_rows(taught_by_ctx)

    missing_note = ""
    if rec.get("missing"):
        missing_note = (
            '<div class="missing-note"><b>Some fields are not in this export.</b> '
            f"Missing: {escape(', '.join(rec.get('missing') or []))}. "
            f"Gaps: {escape(', '.join(rec.get('gaps') or []) or '—')}.</div>"
        )

    crumb_parts = [f'<a href="/search">{"Items" if is_item else "Spells"}</a>']
    if is_item and class_word:
        crumb_parts.append(f'<span class="sep" aria-hidden="true">›</span>{escape(class_word)}')
    crumb_parts.append(f'<span class="sep" aria-hidden="true">›</span>{escape(str(name))}')
    crumb = f'<div class="crumb">{"".join(crumb_parts)}</div>'

    correction_field = "description" if is_item else "description"
    body = f"""
<div class="wrap-detail">
{crumb}
<div class="hero-detail">
{ttcard}
<div class="titleblock">
<div class="titlecard"><span class="idchip{' spell' if not is_item else ''}">{escape(kind)} · {ident}</span></div>
<div class="typeline">{escape(type_line)}</div>
<p class="firstline">{first}</p>
{_srv._detail_badge(rec['availability'])}
</div>
</div>
{extra}
<div class="grid">{grid_rows}</div>
{effects_html}
{item_set_html}
{drop_sources_html}
{sold_by_html}
{taught_by_html}
{missing_note}
<details><summary>Where this came from</summary><table><tr><th>Field</th><th>Value</th><th>Source</th><th>Status</th><th>Build</th><th>Locale</th></tr>{prov_rows}</table></details>
{_srv._model_section_html(conn, kind, ident, models_dir) if is_item else ""}
<div class="cta"><a class="cbtn" href="/corrections?kind={escape(kind)}&amp;id={ident}&amp;field={escape(correction_field)}">Something wrong? Propose a correction</a><span class="ctatext">A person reviews it first — nothing on this page changes on its own.</span></div>
<p><a class="t" href="/api/v1/{escape(kind)}s/{ident}">JSON</a></p>
</div>
"""
    page_title = str(name) if name and name != "not available" else f"{kind} {ident}"
    return 200, _srv._html_page(page_title, body, drawer_html=drawer, icons_enabled=icons_enabled)


def _oracle_drawer_rows(
    rec: dict,
    conn: sqlite3.Connection | None = None,
) -> str:
    """Conflicts-ledger + attribution rows for the provenance drawer.

    Empty outside oracle mode, so non-oracle pages are byte-identical.
    One line per conflicting field/other layer, never an option menu.
    Reputation conflicts render a pair-level diff with faction names
    (R3); other fields keep the raw ledger rendering.
    """
    from . import server as _srv

    if not rec.get("oracle"):
        return ""
    rows = ""
    conflicts = rec.get("oracle_conflicts") or []
    if conflicts:
        for c in conflicts:
            rep_detail = None
            if c.get("field") == "reputation_rewards":
                rep_detail = _srv._rep_conflict_detail(c, rec, conn)
            if rep_detail is not None:
                rows += (f"<tr><th>{_srv._qescape(c.get('field') or '—')}</th>"
                         f"<td>{rep_detail}</td></tr>")
                continue
            detail = (
                f"also in {_srv._qescape(c.get('other_layer') or '—')}: "
                f"{_srv._qescape(_srv._oracle_value_str(c.get('other_value')))}"
            )
            if c.get("other_build"):
                detail += f" · build {_srv._qescape(str(c['other_build']))}"
            detail += (
                f"<br>chosen: {_srv._qescape(c.get('chosen_layer') or '—')}: "
                f"{_srv._qescape(_srv._oracle_value_str(c.get('chosen_value')))}"
            )
            rows += f"<tr><th>{_srv._qescape(c.get('field') or '—')}</th><td>{detail}</td></tr>"
    else:
        rows += (
            "<tr><th>conflicts</th><td>No conflicts recorded for this "
            "record in the Oracle ledger.</td></tr>"
        )
    attribution = "<br>".join(_srv._qescape(part) for part in _srv._ORACLE_ATTRIBUTION)
    rows += f"<tr><th>attribution</th><td>{attribution}</td></tr>"
    return rows


def handle_item_or_spell_page(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    kind = "item" if ctx.path.startswith("/items/") else "spell"
    raw_id = ctx.path.rstrip("/").rsplit("/", 1)[1]
    if _srv._numeric_out_of_sqlite_range(raw_id):
        h._send_json({"error": "invalid_id"}, 400)
        return
    try:
        ident = int(raw_id)
    except ValueError:
        h._send_html(404, _srv._html_page("Not found", "<p>Not found.</p>"))
        return
    rec = h._detail_record(conn, kind, ident)
    ds_ctx = None
    sb_ctx = None
    tb_ctx = None
    cbuild = schema.normalize_client_build(rec.get("build"))
    if kind == "item" and rec.get("availability") != "not_available":
        oconn = h._open_oracle() if h.oracle_db else None
        try:
            ds_ctx = held_drops.item_drop_sources_context(
                oconn, ident, client_conn=conn, client_build=cbuild
            )
            sb_ctx = vendors_surface.item_sold_by_context(
                oconn, ident, client_conn=conn, client_build=cbuild
            )
        finally:
            if oconn is not None:
                oconn.close()
    elif kind == "spell" and rec.get("availability") != "not_available":
        oconn = h._open_oracle() if h.oracle_db else None
        try:
            tb_ctx = trainers_surface.spell_taught_by_context(
                oconn, ident, client_conn=conn, client_build=cbuild
            )
        finally:
            if oconn is not None:
                oconn.close()
    status, body = _detail_html(
        conn,
        kind,
        ident,
        rec,
        icons_enabled=bool(h.icons_dir),
        icons_dir=str(h.icons_dir) if h.icons_dir else "",
        code=getattr(h, "code_sha", None),
        models_dir=getattr(h, "models_dir", ""),
        drop_sources_ctx=ds_ctx,
        sold_by_ctx=sb_ctx,
        taught_by_ctx=tb_ctx,
        release=getattr(h, "release_current", None),
    )
    h._send_html(status, body)


def handle_quest_page(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    raw_id = ctx.path.rstrip("/").rsplit("/", 1)[1]
    if _srv._numeric_out_of_sqlite_range(raw_id):
        h._send_json({"error": "invalid_id"}, 400)
        return
    ident = _srv._parse_path_id(raw_id)
    if ident is None:
        h._send_html(400, _srv._html_page("Bad request", "<p>Invalid quest ID.</p>"))
        return
    rec = h._quest_record(conn, ident)
    if rec is None:
        h._send_html(
            503,
            _srv._html_page(
                "Unavailable",
                "<p>"
                + ("Oracle layer unavailable (oracle_unavailable)." if h.oracle_db else "World layer unavailable (world_unavailable).")
                + "</p>",
            ),
        )
        return
    guide = (
        h._quest_guide(ident, rec)
        if rec["availability"] != "not_available" and not rec.get("oracle")
        else None
    )
    status, body = _srv._quest_html(
        conn,
        ident,
        rec,
        icons_enabled=bool(h.icons_dir),
        guide=guide,
        code=getattr(h, "code_sha", None),
        release=getattr(h, "release_current", None),
    )
    h._send_html(status, body)


def handle_npc_or_object_page(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    kind = "npc" if ctx.path.startswith("/npcs/") else "object"
    raw_id = ctx.path.rstrip("/").rsplit("/", 1)[1]
    if _srv._numeric_out_of_sqlite_range(raw_id):
        h._send_json({"error": "invalid_id"}, 400)
        return
    ident = _srv._parse_path_id(raw_id)
    if ident is None:
        h._send_html(400, _srv._html_page("Bad request", f"<p>Invalid {kind} ID.</p>"))
        return
    rec = h._world_record(conn, kind, ident)
    if rec is None:
        h._send_html(
            503,
            _srv._html_page(
                "Unavailable",
                "<p>"
                + ("Oracle layer unavailable (oracle_unavailable)." if h.oracle_db else "World layer unavailable (world_unavailable).")
                + "</p>",
            ),
        )
        return
    focus_raw = ctx.qs["focus"][0] if ctx.qs.get("focus") else None
    map_html = h._record_map_html(conn, kind, ident, focus_raw)
    vendor_record_html = ""
    if kind == "npc" and h.oracle_db:
        v_oconn = h._open_oracle()
        try:
            ready, _reason, _meta = vendors_surface.is_vendor_oracle_ready(v_oconn)
            if ready and v_oconn is not None:
                has_v = v_oconn.execute(
                    "SELECT 1 FROM oracle_vendors WHERE npc_id = ?", (ident,)
                ).fetchone()
                if has_v is not None:
                    vendor_record_html = f'<p class="sources-lead"><a href="/vendors/{ident}">Vendor record</a></p>'
            t_ready, _t_reason, _t_meta = trainers_surface.is_trainer_oracle_ready(v_oconn)
            if t_ready and v_oconn is not None:
                has_t = v_oconn.execute(
                    "SELECT 1 FROM oracle_trainers WHERE npc_id = ?", (ident,)
                ).fetchone()
                if has_t is not None:
                    vendor_record_html += f'<p class="sources-lead"><a href="/trainers/{ident}">Trainer record</a></p>'
        finally:
            if v_oconn is not None:
                v_oconn.close()
    status, body = _srv._npc_object_html(
        conn,
        ident,
        rec,
        kind,
        icons_enabled=bool(h.icons_dir),
        code=getattr(h, "code_sha", None),
        map_html=map_html,
        models_dir=getattr(h, "models_dir", ""),
        vendor_record_html=vendor_record_html,
        release=getattr(h, "release_current", None),
    )
    h._send_html(status, body)


def handle_dungeon_page(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    raw_id = ctx.path.rstrip("/").rsplit("/", 1)[1]
    if _srv._numeric_out_of_sqlite_range(raw_id):
        h._send_json({"error": "invalid_id"}, 400)
        return
    ident = 0 if raw_id == "0" else _srv._parse_path_id(raw_id)
    if ident is None:
        h._send_html(400, _srv._html_page("Bad request", "<p>Invalid dungeon ID.</p>"))
        return
    rec = h._world_record(conn, "dungeon", ident)
    if rec is None:
        h._send_html(
            503,
            _srv._html_page("Unavailable", "<p>World layer unavailable (world_unavailable).</p>"),
        )
        return
    status, body = _srv._dungeon_html(conn, ident, rec, icons_enabled=bool(h.icons_dir))
    h._send_html(status, body)


def handle_item_sets_page(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    status, body = _srv._item_sets_index_html(conn)
    h._send_html(status, body)


def handle_item_set_page(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    raw_id = ctx.path.rstrip("/").rsplit("/", 1)[1]
    if _srv._numeric_out_of_sqlite_range(raw_id):
        h._send_json({"error": "invalid_id"}, 400)
        return
    ident = _srv._parse_path_id(raw_id)
    if ident is None:
        h._send_html(400, _srv._html_page("Bad request", "<p>Invalid item-set ID.</p>"))
        return
    rec = h._item_set_record(conn, ident)
    if rec is None:
        h._send_html(503, _srv._html_page("Unavailable", "<p>Database unavailable.</p>"))
        return
    status, body = _srv._item_set_html(
        conn,
        ident,
        rec,
        icons_enabled=bool(h.icons_dir),
        icons_dir=str(h.icons_dir) if h.icons_dir else "",
    )
    h._send_html(status, body)
