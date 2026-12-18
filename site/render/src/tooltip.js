/*
 * tooltip.js — the site's one tooltip behaviour.
 *
 * A field is any element carrying data-tip (pre-rendered text) or
 * data-field (a page fact row: the row's th/label, data-value,
 * data-source, data-tier, data-built-at and optional data-sha256 are the
 * tooltip). An item mention carries data-item-name: its tooltip is the
 * item's own name in its tier colour, then the tier word and the id. The
 * entity is the page's <h1 data-entity-id>: a field's tooltip opens with
 * the page's name and id, then the field's own facts. Every string comes
 * from the rendered page; nothing is fetched or invented.
 *
 * Hover and keyboard focus open it; Esc and focusout close it; touch gets
 * tap-to-open (a tap on a link still follows the link — the tooltip is
 * for fields, and a link's destination is the action). One tap opens and
 * the next closes: the synthetic mouseover/focus a tap emits never opens
 * the row, so the tap's click is the only flip.
 */
(function () {
  'use strict';
  // Inline in a headless vm or a sandboxed pane that has no DOM: there is
  // nothing to bind to, and the page's own behaviour is unaffected.
  if (typeof window === 'undefined' || typeof document === 'undefined') return;
  if (!document.addEventListener || !document.body) return;
  if (window.__nttTooltip) return;
  window.__nttTooltip = true;

  // Fact rows are plain table cells: not focusable by default, so a
  // keyboard visitor could not reach the tooltip. Give the page's
  // data-field / data-tip rows a tab stop (tabindex 0) unless they are
  // natively focusable or already carry a real tab order — an anchor or
  // button keeps its own stop and its action. Focus (Tab, or Enter/Space
  // on a focused row) opens the tooltip through the focusin handler below;
  // nothing else is added, so no row gains a second way to activate.
  var NATIVE_FOCUSABLE = 'a[href],area,button,input,select,textarea,iframe,' +
    '[contenteditable="true"]';
  Array.prototype.forEach.call(
    document.querySelectorAll('[data-field],[data-tip]'),
    function (el) {
      if (el.matches(NATIVE_FOCUSABLE)) return;
      var tabindex = el.getAttribute('tabindex');
      if (tabindex === null || tabindex === '-1') el.setAttribute('tabindex', '0');
    }
  );

  // The one selector that opens a tooltip. An item mention is a row too,
  // so hover, focus, Esc and touch all reach it through the same paths.
  var ROW = '[data-tip],[data-field],[data-item-name]';

  var tip = document.getElementById('ntt-tooltip');
  if (!tip) {
    tip = document.createElement('div');
    tip.id = 'ntt-tooltip';
    tip.setAttribute('role', 'tooltip');
    tip.hidden = true;
    document.body.appendChild(tip);
  }
  var current = null;

  // The page's data-field names are the model's column names. The tooltip
  // speaks player words: a row header wins (the ordinary fact row), then
  // this map (bare table cells whose column header is not a row label),
  // then the name spaced out — never an identifier echoed at the visitor.
  var LABELS = {
    quest_drop_kind: 'Kind',
    quest_drop_name: 'Source',
    quest_drop_zone: 'Zone',
    quest_drop_levels: 'Levels',
    quest_drop_chance: 'Chance',
    drop_chance: 'Drop chance'
  };

  function labelFor(row) {
    var tr = row.closest ? row.closest('tr') : null;
    var th = tr ? tr.querySelector('th[scope="row"]') : null;
    if (th && th.textContent.trim()) return th.textContent.trim();
    var name = row.getAttribute('data-field') || '';
    if (LABELS[name]) return LABELS[name];
    return name.replace(/_/g, ' ').replace(/(^|\s)\S/g, function (c) {
      return c.toUpperCase();
    });
  }

  function entity() {
    var h1 = document.querySelector('h1[data-entity-id]');
    if (!h1) return null;
    return { name: h1.textContent.trim(), id: h1.getAttribute('data-entity-id') };
  }

  function fieldText(row) {
    var lines = [];
    var ent = entity();
    if (ent) lines.push(ent.name + ' — id ' + ent.id);
    var label = labelFor(row);
    if (row.hasAttribute('data-absent')) {
      lines.push((label ? label + ': ' : '') + 'not recorded');
      return lines.join('\n');
    }
    if (row.getAttribute('data-value') !== null) {
      lines.push((label ? label + ': ' : '') + row.getAttribute('data-value'));
    }
    if (row.getAttribute('data-source')) lines.push('Source: ' + row.getAttribute('data-source'));
    if (row.getAttribute('data-tier')) lines.push('Tier: ' + row.getAttribute('data-tier'));
    if (row.getAttribute('data-built-at')) lines.push('Built: ' + row.getAttribute('data-built-at'));
    if (row.getAttribute('data-sha256')) lines.push('sha256: ' + row.getAttribute('data-sha256'));
    if (lines.length === 1) lines.push('the page carries no separate fact for this field.');
    return lines.join('\n');
  }

  function place(anchor) {
    var r = anchor.getBoundingClientRect();
    tip.hidden = false;
    var w = tip.offsetWidth, h = tip.offsetHeight;
    var left = r.left + r.width / 2 - w / 2;
    left = Math.min(Math.max(8, left), window.innerWidth - w - 8);
    var top = r.bottom + 8;
    if (top + h > window.innerHeight - 8) top = Math.max(8, r.top - h - 8);
    tip.style.left = left + 'px';
    tip.style.top = top + 'px';
  }

  function show(text, anchor) {
    tip.textContent = text;
    current = anchor;
    place(anchor);
  }

  // An item mention's tooltip: the name in its tier colour, then the tier
  // word and the id. The class arrives from the renderer (the same one the
  // mention paints with) and the colour from the palette the bubble already
  // carries; this script names neither a hex nor a tier. Built from text
  // nodes and one span — never innerHTML — so a name holding `<`, `&` or a
  // quote stays inert text.
  function showItem(anchor, name) {
    var tier = anchor.getAttribute('data-quality-name') || '';
    var cls = anchor.getAttribute('data-quality-class') || '';
    var id = anchor.getAttribute('data-item-id') || '?';
    tip.textContent = '';
    var nameEl = document.createElement('span');
    nameEl.className = 'item-tip-name' + (cls ? ' ' + cls : '');
    nameEl.textContent = name;
    tip.appendChild(nameEl);
    var meta = document.createElement('span');
    meta.className = 'item-tip-meta';
    meta.textContent = '\n' + (tier ? tier + ' item' : 'item') +
      ' — id ' + id + (tier ? '' : ' (the model names no quality for it)');
    tip.appendChild(meta);
    current = anchor;
    place(anchor);
  }

  function hide() {
    current = null;
    tip.hidden = true;
  }

  function rowFor(target) {
    return target && target.closest ? target.closest(ROW) : null;
  }

  function showRow(row) {
    if (!row) return false;
    if (row.getAttribute('data-item-name') !== null) {
      showItem(row, row.getAttribute('data-item-name'));
      return true;
    }
    if (row.getAttribute('data-tip') !== null) show(row.getAttribute('data-tip'), row);
    else show(fieldText(row), row);
    return true;
  }

  // Touch: one tap arrives as touchstart, touchend, then the synthetic
  // mouseover, focusin and click. The hover and focus paths would open the
  // row on that synthetic mouseover, and the tap's own click would then
  // toggle it shut — the tap double-flips (tap 1 hides, tap 2 opens). While a
  // tap is in flight the passive opens stand down and the click alone decides
  // the state. The window is cleared by that click, and expires on its own
  // for taps that emit none (a link's navigation, a long press). Nothing here
  // fires for a mouse, so desktop hover, focus, Esc and focusout are
  // unchanged.
  var tapAt = 0;
  function inTap() {
    return tapAt !== 0 && Date.now() - tapAt < 1000;
  }
  function noteTouch() {
    tapAt = Date.now();
  }

  document.addEventListener('touchstart', noteTouch, true);
  document.addEventListener('touchend', noteTouch, true);
  document.addEventListener('touchcancel', noteTouch, true);

  document.addEventListener('mouseover', function (e) {
    // A tap on a touch screen emits a synthetic mouseover before its click;
    // letting the hover path open here would make the same tap's click close
    // it again (open-then-close reads as "nothing happened"). While a touch
    // gesture is in flight the click owns the state.
    if (inTap()) return;
    var row = rowFor(e.target);
    if (!row) { hide(); return; }
    if (row === current) return;
    showRow(row);
  });

  document.addEventListener('mouseout', function (e) {
    var row = rowFor(e.target);
    if (!row || row !== current) return;
    var to = e.relatedTarget;
    if (to && row.contains(to)) return; // still inside the row
    if (to) {
      var next = to.closest ? to.closest(ROW) : null;
      if (next && next !== row) return; // moving to another row; its mouseover shows it
    }
    hide();
  });

  document.addEventListener('focusin', function (e) {
    // A tap focuses the row it lands on; that focus is part of the tap, and
    // the click decides the state (see inTap above). Keyboard focus never
    // arrives with a touch event, so Tab still opens the tooltip.
    if (inTap()) return;
    var row = rowFor(e.target);
    if (row) showRow(row);
  });

  document.addEventListener('focusout', function (e) {
    var row = rowFor(e.target);
    if (!row) return;
    if (row.contains(e.relatedTarget)) return;
    hide();
  });

  document.addEventListener('keydown', function (e) {
    if (e.key === 'Escape') hide();
  });

  document.addEventListener('click', function (e) {
    var row = rowFor(e.target);
    var tapped = inTap();
    if (tapped) tapAt = 0; // the click is the last event of the tap
    if (!row) { hide(); return; }
    // Touch has no hover: a tap on a field toggles. A mouse click on a
    // hovered row never toggles — the hover opened it already. A tap on a
    // link keeps its navigation (the link is the action); only non-link
    // fields toggle.
    if ((tapped || (window.matchMedia && window.matchMedia('(hover: none)').matches)) &&
        !e.target.closest('a')) {
      if (current === row) hide();
      else showRow(row);
    }
  });
})();