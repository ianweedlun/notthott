package embed

// tooltipsJS is the embeddable tooltip script ported verbatim from the Python
// head (server.py `_EMBED_JS`). It reads the data-notthott attribute and
// fetches /api/v1/<kind>s/<id> credential-free from the origin that served it.
const tooltipsJS = `
(function () {
  'use strict';
  var KINDS = { item: 'items', spell: 'spells', quest: 'quests', npc: 'npcs', object: 'objects' };
  var QUALITY = { 0: '#9d9d9d', 1: '#ffffff', 2: '#1eff00', 3: '#3d8fe8', 4: '#b06ae8', 5: '#ff8000', 6: '#e6cc80', 7: '#00ccff' };
  var FALLBACK_ATTRIBUTION = 'Data: Notthott · WoW: Forever 1.60.1.71619';
  var base = '';
  try {
    var script = document.currentScript;
    if (script && script.src) base = new URL(script.src).origin;
  } catch (e) { /* fall through to the page origin */ }
  if (!base) base = window.location.origin;

  var style = document.createElement('style');
  style.textContent =
    '.notthott-tip{position:fixed;z-index:9999;max-width:min(320px,calc(100vw - 16px));' +
    'background:linear-gradient(180deg,#131519,#0e0f13);border:1px solid #6b5f4a;border-radius:4px;' +
    'box-shadow:0 12px 32px rgba(0,0,0,.45);color:#e8e9ec;padding:10px 12px;' +
    'font:13px/1.5 -apple-system,BlinkMacSystemFont,"Segoe UI",Inter,sans-serif;text-align:left}' +
    '.notthott-tip .nt-kind{font:700 12px ui-monospace,Menlo,monospace;letter-spacing:.08em;' +
    'text-transform:uppercase;color:#9aa0a8}' +
    '.notthott-tip .nt-name{font-size:15px;font-weight:650;margin-top:2px;overflow-wrap:anywhere}' +
    '.notthott-tip .nt-fact{color:#d6d9de;margin-top:4px;overflow-wrap:anywhere;white-space:pre-line}' +
    '.notthott-tip .nt-missing{color:#c9a86a;font-size:12px;font-style:italic;margin-top:4px}' +
    '.notthott-tip .nt-prov{border-top:1px solid #23262c;font-size: 12px;margin-top:8px;padding-top:6px}' +
    '.notthott-tip .nt-prov a{color:#5eb98a;text-decoration:none}' +
    '.notthott-tip .nt-prov a:hover{text-decoration:underline}';
  document.head.appendChild(style);

  var tip = document.createElement('div');
  tip.className = 'notthott-tip';
  tip.id = 'notthott-tip';
  tip.setAttribute('role', 'tooltip');
  tip.hidden = true;
  document.body.appendChild(tip);

  var cache = {};
  var current = null;
  var lastTouchTs = 0;

  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text != null) n.textContent = text;
    return n;
  }

  function parseSpec(elmt) {
    var raw = elmt.getAttribute('data-notthott') || '';
    var parts = raw.split(':');
    if (parts.length !== 2) return null;
    var kind = parts[0].trim();
    var id = parts[1].trim();
    if (!KINDS[kind] || !/^\d+$/.test(id)) return null;
    return { kind: kind, id: id };
  }

  function factsFor(rec) {
    var f = rec.fields || {};
    var out = [];
    function line(v) { if (v != null && v !== '') out.push(String(v)); }
    if (rec.kind === 'item') {
      if (f.item_level != null) line('Item Level ' + f.item_level);
      if (f.required_level != null) line(f.required_level === 0 ? 'No minimum level' : 'Requires Level ' + f.required_level);
      line(f.description);
    } else if (rec.kind === 'spell') {
      line(f.subtext); line(f.description); line(f.aura_description);
    } else if (rec.kind === 'quest') {
      if (f.level != null) line('Level ' + f.level + ' quest');
      if (f.objective_text != null && f.objective_text !== '') line(String(f.objective_text).replace(/\$[bB]/g, '\n'));
      if (f.zone_id != null) line(f.zone_name ? 'Zone: ' + f.zone_name + ' (ID ' + f.zone_id + ')' : 'Zone ID ' + f.zone_id + ' (name not resolved)');
    } else if (rec.kind === 'npc') {
      if (f.level != null && f.level !== '') line('Level ' + f.level);
      if (f.zone_id != null) line(f.zone_name ? 'Zone: ' + f.zone_name + ' (ID ' + f.zone_id + ')' : 'Zone ID ' + f.zone_id + ' (name not resolved)');
      if (f.spawns && f.spawns.point_count != null) line(f.spawns.point_count + ' spawn point(s) recorded');
      if (f.gives_quests && f.gives_quests.length) line('Gives ' + f.gives_quests.length + ' quest(s)');
    } else if (rec.kind === 'object') {
      if (f.zone_id != null) line(f.zone_name ? 'Zone: ' + f.zone_name + ' (ID ' + f.zone_id + ')' : 'Zone ID ' + f.zone_id + ' (name not resolved)');
      if (f.spawns && f.spawns.point_count != null) line(f.spawns.point_count + ' spawn point(s) recorded');
      if (f.linked_quests && f.linked_quests.length) line('Linked to ' + f.linked_quests.length + ' quest(s)');
    } else {
      line(f.name || f.title); line(f.description || f.objective_text);
    }
    return out;
  }

  function recordUrl(rec) {
    return base + '/' + (KINDS[rec.kind] || 'items') + '/' + encodeURIComponent(rec.id);
  }

  function render(rec, anchor) {
    tip.textContent = '';
    var f = rec.fields || {};
    tip.appendChild(el('div', 'nt-kind', rec.kind + ' · ' + rec.id));
    var name;
    if (rec.availability === 'not_available') {
      name = 'Not available in this build';
    } else {
      name = f.name || f.title || (rec.kind + ' ' + rec.id);
    }
    var nameEl = el('div', 'nt-name', String(name));
    if (rec.kind === 'item' && QUALITY[f.quality_id]) nameEl.style.color = QUALITY[f.quality_id];
    if (rec.kind === 'spell') nameEl.style.color = '#8fb3e8';
    tip.appendChild(nameEl);
    if (rec.availability === 'not_available') {
      tip.appendChild(el('div', 'nt-fact', 'No ' + rec.kind + ' record with ID ' + rec.id + ' in this build.'));
    } else {
      factsFor(rec).forEach(function (fact) { tip.appendChild(el('div', 'nt-fact', fact)); });
      if (rec.missing && rec.missing.length) {
        tip.appendChild(el('div', 'nt-missing', 'Some fields are not available in this build.'));
      }
    }
    var build = rec.build && rec.build.version;
    var attribution = build ? 'Data: Notthott · WoW: Forever ' + build : FALLBACK_ATTRIBUTION;
    var link = el('a', null, attribution);
    link.href = recordUrl(rec);
    var prov = el('div', 'nt-prov');
    prov.appendChild(link);
    tip.appendChild(prov);
    tip.hidden = false;
    anchor.setAttribute('aria-describedby', tip.id);
    position(anchor);
  }

  function position(anchor) {
    var rect = anchor.getBoundingClientRect();
    var w = tip.offsetWidth;
    var h = tip.offsetHeight;
    var left = Math.min(Math.max(8, rect.left), Math.max(8, window.innerWidth - w - 8));
    var top = rect.bottom + 8;
    if (top + h > window.innerHeight - 8) top = rect.top - h - 8;
    if (top < 8) top = 8;
    tip.style.left = left + 'px';
    tip.style.top = top + 'px';
  }

  function hide() {
    if (current) current.removeAttribute('aria-describedby');
    current = null;
    tip.hidden = true;
  }

  function fetchRecord(spec) {
    var key = spec.kind + ':' + spec.id;
    if (!cache[key]) {
      var url = base + '/api/v1/' + KINDS[spec.kind] + '/' + encodeURIComponent(spec.id);
      cache[key] = fetch(url, { credentials: 'omit' })
        .then(function (r) { return r.json(); })
        .catch(function () {
          return { kind: spec.kind, id: Number(spec.id), availability: 'not_available', fields: {}, build: null };
        });
    }
    return cache[key];
  }

  function show(anchor) {
    var spec = parseSpec(anchor);
    if (!spec) return;
    if (anchor.tagName !== 'A' && !anchor.hasAttribute('tabindex')) {
      anchor.setAttribute('tabindex', '0');
    }
    current = anchor;
    fetchRecord(spec).then(function (rec) {
      if (current === anchor) render(rec, anchor);
    });
  }

  function anchorFor(ev) {
    var t = ev.target;
    if (!t || !t.closest) return null;
    return t.closest('[data-notthott]');
  }

  function init() { /* delegation below needs no per-element wiring */ }

  // Event delegation: links present at load and links added later both work.
  // Touch state machine: a touchstart (or touch pointerdown) timestamps touch
  // interaction. A tap fires compatibility mouseover AND focusin just before
  // click; both are ignored within 1s of touch so neither sets current = anchor
  // (and mouseover is ignored so it cannot race-open a competing hover). First
  // tap click then sees current !== anchor -> preventDefault + show(anchor);
  // second tap on the open anchor sees current === anchor -> follows the link.
  document.addEventListener('touchstart', function () {
    lastTouchTs = Date.now();
  }, true);
  document.addEventListener('pointerdown', function (ev) {
    if (ev.pointerType === 'touch') lastTouchTs = Date.now();
  }, true);
  document.addEventListener('mouseover', function (ev) {
    if (Date.now() - lastTouchTs < 1000) return;
    var anchor = anchorFor(ev);
    if (anchor && anchor !== current) show(anchor);
  });
  document.addEventListener('mouseout', function (ev) {
    var anchor = anchorFor(ev);
    if (anchor && (!ev.relatedTarget || !anchor.contains(ev.relatedTarget))) hide();
  });
  document.addEventListener('focusin', function (ev) {
    if (Date.now() - lastTouchTs < 1000) return;
    var anchor = anchorFor(ev);
    if (anchor) show(anchor);
  });
  document.addEventListener('focusout', function (ev) {
    var anchor = anchorFor(ev);
    if (anchor && (!ev.relatedTarget || !anchor.contains(ev.relatedTarget))) hide();
  });
  document.addEventListener('click', function (ev) {
    var anchor = anchorFor(ev);
    if (!anchor) return;
    var coarse = window.matchMedia && window.matchMedia('(pointer: coarse)').matches;
    // ev.detail === 0 is keyboard Enter / assistive activation: never block it.
    if (coarse && ev.detail !== 0 && current !== anchor) { ev.preventDefault(); show(anchor); }
  });

  document.addEventListener('keydown', function (ev) {
    if (ev.key === 'Escape') hide();
  });
  window.addEventListener('resize', hide);
  window.addEventListener('scroll', hide, true);

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
`
