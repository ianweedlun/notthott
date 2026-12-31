package embed

// tooltipsJS is the embeddable tooltip script. It reads the data-notthott
// attribute and fetches /api/v1/<plural>/<id> credential-free from the origin that served it.
const tooltipsJS = `
(function () {
  'use strict';
  var KINDS = { item: 'items', spell: 'spells', quest: 'quests', npc: 'npcs', object: 'objects',
    'item-set': 'item-sets', dungeon: 'dungeons', zone: 'zones', faction: 'factions' };
  var QUALITY = { 0: '#9d9d9d', 1: '#ffffff', 2: '#1eff00', 3: '#3d8fe8', 4: '#b06ae8', 5: '#ff8000', 6: '#e6cc80', 7: '#00ccff' };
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
    '.notthott-tip .nt-prov a:hover{text-decoration:underline}' +
    // Invisible hover bridges across the 8px position() gap above/below the box so
    // moving the pointer from the anchor to the tooltip link never crosses bare body.
    '.notthott-tip::before,.notthott-tip::after{content:"";position:absolute;left:0;right:0;height:10px}' +
    '.notthott-tip::before{top:-10px}' +
    '.notthott-tip::after{bottom:-10px}';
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
    if (!Object.prototype.hasOwnProperty.call(KINDS, kind) || !/^\d+$/.test(id)) return null;
    return { kind: kind, id: id };
  }

  var spellFormula = /\$[0-9]*[A-Za-z]+[0-9A-Za-z]*|\$[?{<>\[\]]|%\$|\\\$[0-9]/;

  function cleanSpellText(value) {
    var text = value == null ? '' : String(value);
    if (!spellFormula.test(text)) return { text: text, hasFormula: false };
    // Keep only intact, period-terminated sentences; a decimal point is not a boundary.
    var chunks = text.match(/[\s\S]+?(?:\.(?=\s|$)|$)/g) || [];
    return { text: chunks.map(function (chunk) { return chunk.trim(); })
      .filter(function (chunk) { return chunk.endsWith('.') && !spellFormula.test(chunk); })
      .join(' '), hasFormula: true };
  }

  function factsFor(rec, kind) {
    var f = rec.fields || {};
    var out = [];
    var hasFormula = false;
    function line(v) { if (v != null && v !== '') out.push(String(v)); }
    if (kind === 'item') {
      if (f.item_level != null) line('Item Level ' + f.item_level);
      if (f.required_level != null) line(f.required_level === 0 ? 'No minimum level' : 'Requires Level ' + f.required_level);
      line(f.description);
    } else if (kind === 'spell') {
      [f.subtext, f.description, f.aura_description].forEach(function (value) {
        var clean = cleanSpellText(value);
        line(clean.text);
        hasFormula = hasFormula || clean.hasFormula;
      });
    } else if (kind === 'quest') {
      if (f.level != null) line('Level ' + f.level + ' quest');
      if (f.objective_text != null && f.objective_text !== '') line(String(f.objective_text).replace(/\$[bB]/g, '\n'));
      if (f.zone_id != null) line(f.zone_name ? 'Zone: ' + f.zone_name + ' (ID ' + f.zone_id + ')' : 'Zone ID ' + f.zone_id + ' (name not resolved)');
    } else if (kind === 'npc') {
      if (f.level_display != null && f.level_display !== '') line('Level ' + f.level_display);
      else if (f.level != null && f.level !== '') line('Level ' + (Array.isArray(f.level) ? (f.level[0] === f.level[1] ? String(f.level[0]) : String(f.level[0]) + '–' + String(f.level[1])) : String(f.level)));
      if (f.zone_id != null) line(f.zone_name ? 'Zone: ' + f.zone_name + ' (ID ' + f.zone_id + ')' : 'Zone ID ' + f.zone_id + ' (name not resolved)');
      if (f.spawns && f.spawns.point_count != null) line(f.spawns.point_count + ' spawn point(s) recorded');
      if (f.gives_quests && f.gives_quests.length) line('Gives ' + f.gives_quests.length + ' quest(s)');
    } else if (kind === 'object') {
      if (f.zone_id != null) line(f.zone_name ? 'Zone: ' + f.zone_name + ' (ID ' + f.zone_id + ')' : 'Zone ID ' + f.zone_id + ' (name not resolved)');
      if (f.spawns && f.spawns.point_count != null) line(f.spawns.point_count + ' spawn point(s) recorded');
      if (f.linked_quests && f.linked_quests.length) line('Linked to ' + f.linked_quests.length + ' quest(s)');
    } else if (kind === 'item-set') {
      if (Array.isArray(f.members)) line('Set pieces: ' + f.members.length);
      if (Array.isArray(f.bonuses)) line('Set bonuses: ' + f.bonuses.length);
    } else if (kind === 'dungeon') {
      if (f.min_level > 0) line('Levels: ' + f.min_level + (f.max_level_suggestion > f.min_level ? '–' + f.max_level_suggestion : '+'));
      if (f.encounter_count != null) line('Encounters: ' + f.encounter_count);
    } else if (kind === 'zone') {
      var range = f.level_range;
      if (range && range.min != null && range.max != null) {
        line('Exploration level: ' + range.min + (range.max !== range.min ? '–' + range.max : ''));
      }
      if (f.uimap_name && f.uimap_name !== f.name) line('Map: ' + f.uimap_name);
    } else if (kind === 'faction') {
      line(f.description);
      if (f.internal_template === true) line('Internal faction template');
      if (f.rep_quest_count > 0) line('Reputation quests: ' + f.rep_quest_count);
    }
    if (kind !== 'spell' && !out.length && typeof f.description === 'string') line(f.description.trim());
    // The title already displays the name; do not repeat it as a fact.
    return { facts: out, hasFormula: hasFormula };
  }

  function recordUrl(spec) {
    return base + '/' + KINDS[spec.kind] + '/' + encodeURIComponent(spec.id);
  }

  function render(rec, spec, anchor) {
    tip.textContent = '';
    var f = rec.fields || {};
    var kind = spec.kind;
    tip.appendChild(el('div', 'nt-kind', kind + ' · ' + spec.id));
    var name;
    if (rec.availability === 'not_available') {
      name = 'Not available in this build';
    } else {
      name = f.name || f.title || (kind + ' ' + spec.id);
    }
    var nameEl = el('div', 'nt-name', String(name));
    if (kind === 'item' && QUALITY[f.quality_id]) nameEl.style.color = QUALITY[f.quality_id];
    if (kind === 'spell') nameEl.style.color = '#8fb3e8';
    tip.appendChild(nameEl);
    if (rec.availability === 'not_available') {
      tip.appendChild(el('div', 'nt-fact', 'No ' + kind + ' record with ID ' + spec.id + ' in this build.'));
    } else {
      var details = factsFor(rec, kind);
      details.facts.forEach(function (fact) { tip.appendChild(el('div', 'nt-fact', fact)); });
      if (details.hasFormula) {
        tip.appendChild(el('div', 'nt-missing', 'Client formula values on the spell page'));
      }
      if (rec.missing && rec.missing.length) {
        tip.appendChild(el('div', 'nt-missing', 'Some fields are not available in this build.'));
      }
    }
    var link = el('a', null, 'Notthott');
    link.href = recordUrl(spec);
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
        .then(function (r) {
          if (!r.ok) return { availability: 'not_available' };
          return r.json();
        })
        .catch(function () {
          return { availability: 'not_available' };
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
      if (current === anchor) render(rec, spec, anchor);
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
    if (ev.relatedTarget && tip.contains(ev.relatedTarget)) return;
    if (tip.contains(ev.target)) {
      if (!ev.relatedTarget || (!tip.contains(ev.relatedTarget) && !(current && current.contains(ev.relatedTarget)))) hide();
      return;
    }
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
    if (ev.relatedTarget && tip.contains(ev.relatedTarget)) return;
    if (tip.contains(ev.target)) {
      if (!ev.relatedTarget || !tip.contains(ev.relatedTarget)) hide();
      return;
    }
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
