/*
 * search-parse.js — the parse shown as editable chips, and the facets
 * that grow from the result set.
 *
 * Deterministic, no model in the loop: the same query string always
 * produces the same chips and the same facets. The search page and the
 * ask eval both load this file, so the chips are parsed queries, not a
 * second opinion.
 *
 * Supported filters (the index carries these fields):
 *   kind   item | quest | npc | spell | zone
 *          (words: item/items, quest/quests, npc/npcs, spell/spells,
 *          zone/zones — every kind the index ships, never a shorter list:
 *          a kind word the parser does not know stays in the text half and
 *          zero-states a query the index can answer)
 *   id     one id, or a range 100-200 (also "id 100-200")
 * Everything else is the text half of the query, matched against names.
 * A filter the index cannot carry is not silently applied: there is no
 * quality/price filter in this pilot, and a sentence with one still shows
 * its words as text rather than pretending to filter on them.
 */
(function (root) {
  'use strict';

  var KIND_WORDS = {
    item: 'item',
    items: 'item',
    spell: 'spell',
    spells: 'spell',
    quest: 'quest',
    quests: 'quest',
    npc: 'npc',
    npcs: 'npc',
    zone: 'zone',
    zones: 'zone'
  };

  var STOP_PREFIX = /^(?:show me|show me the|find|search for|i want|give me)\s+/i;

  function trim(s) {
    return String(s || '').replace(/\s+/g, ' ').trim();
  }

  /// Split off the kind words and id patterns, returning the chips and
  /// the text that remains. Order is stable: text first, then kinds, then
  /// ids — the order a reader expects to read the query in.
  function parseQuery(query) {
    var raw = trim(query);
    var work = raw.replace(STOP_PREFIX, '');
    var kinds = [];
    var ids = [];
    var m;

    // Kind words as standalone words. The index ships five kinds; a name
    // that happens to contain one of the words is the accepted ambiguity
    // of a name search: the word still parses as a kind chip, and when
    // that chip excludes every text match, filterEntries retries the
    // query as pure text (the zero-result fallback there).
    work = work.replace(/\b(item|items|spell|spells|quest|quests|npc|npcs|zone|zones)\b/gi, function (word) {
      kinds.push(KIND_WORDS[word.toLowerCase()]);
      return ' ';
    });

    // `id 100-200`, `id 100`, or a query that is nothing but an id/range.
    m = work.match(/\bid\s+(\d+)(?:\s*(?:[-–]|to)\s*(\d+))?/i);
    if (m) {
      ids.push({ value: m[1] + (m[2] ? '-' + m[2] : ''), kind: 'id' });
      work = work.replace(m[0], ' ');
    } else {
      var whole = work.trim().match(/^(\d+)\s*(?:[-–]|to)\s*(\d+)$/i);
      if (whole) {
        ids.push({ value: whole[1] + '-' + whole[2], kind: 'id' });
        work = '';
      } else {
        whole = work.trim().match(/^(\d+)$/);
        if (whole) {
          ids.push({ value: whole[1], kind: 'id' });
          work = '';
        }
      }
    }

    var text = trim(work);
    var chips = [];
    if (text) chips.push({ value: text, kind: 'text' });
    kinds.forEach(function (kind) {
      if (kind && chips.every(function (c) { return !(c.kind === 'kind' && c.value === kind); })) {
        chips.push({ value: kind, kind: 'kind' });
      }
    });
    ids.forEach(function (id) {
      if (chips.every(function (c) { return !(c.kind === 'id' && c.value === id.value); })) {
        chips.push(id);
      }
    });
    if (!chips.length) chips.push({ value: raw, kind: 'text' });
    var textChip = chips.filter(function (c) { return c.kind === 'text'; })[0];
    return {
      chips: chips,
      text: textChip ? textChip.value : '',
      kinds: kinds,
      ids: ids
    };
  }

  /// Rebuild a query string from chips (canonical order: text, kind,
  /// id). Used for history/links; the page renders chips as the source.
  var KIND_PLURAL = { item: 'items', quest: 'quests', npc: 'npcs',
                      spell: 'spells', zone: 'zones' };
  function chipsQuery(chips) {
    var parts = [];
    chips.forEach(function (c) {
      if (c.kind === 'text') parts.push(c.value);
      else if (c.kind === 'kind') parts.push(KIND_PLURAL[c.value] || c.value);
      else if (c.kind === 'id') parts.push(c.value);
    });
    return trim(parts.join(' '));
  }

  function entryMatchesText(entry, text) {
    if (!text) return true;
    var name = String(entry.name || '').toLowerCase();
    var tokens = text.toLowerCase().split(/\s+/).filter(Boolean);
    if (!tokens.length) return true;
    // All words must appear in the name; a quoted phrase is one substring.
    if (tokens.length === 1) return name.indexOf(tokens[0]) !== -1;
    for (var i = 0; i < tokens.length; i++) {
      if (name.indexOf(tokens[i]) === -1) return false;
    }
    return true;
  }

  function entryMatchesId(entry, value) {
    var bits = String(value).split('-');
    var lo = parseInt(bits[0], 10);
    var hi = bits.length > 1 ? parseInt(bits[1], 10) : lo;
    if (!isFinite(lo) || !isFinite(hi)) return false;
    return entry.id >= lo && entry.id <= hi;
  }

  /// Apply chips to the suggest entries. Text matching mirrors the
  /// search page's own rule (all words present), and the kind/id chips
  /// narrow it. The result set is what the facets grow from.
  function filterEntries(entries, chips, text, retryPool) {
    var kinds = new Set();
    var ids = [];
    chips.forEach(function (c) {
      if (c.kind === 'kind') kinds.add(c.value);
      else if (c.kind === 'id') ids.push(c.value);
    });
    var out = entries.filter(function (entry) {
      if (kinds.size && !kinds.has(entry.kind)) return false;
      if (ids.length && !ids.some(function (id) { return entryMatchesId(entry, id); })) return false;
      return entryMatchesText(entry, text || '');
    });
    // Zero-result fallback: a kind word can be part of a name ("Increase
    // Spell Dam 14"), not a filter — and splitting the word out of the
    // text can also break the text half itself ("Increase Dam 14" is no
    // name's substring). When the kind chips exclude everything, the
    // accepted ambiguity wins: the query is retried as pure text over
    // the retryPool — every word of the parsed query, kind words
    // included, must appear in the name. The caller passes the full
    // index (the shell passes `current`), which ships in documented
    // rank order, so the retry inherits the ranking instead of
    // reimplementing it. The fallback fires only on a total chip miss,
    // so a query the chips do answer ("frost spells") is untouched, and
    // it is a pure function of (entries, chips, retryPool): the same
    // query in, the same results out, every time.
    if (!out.length && kinds.size && retryPool) {
      var words = [];
      chips.forEach(function (c) {
        if (c.kind === 'text') {
          String(c.value).toLowerCase().split(/\s+/).forEach(function (w) {
            if (w) words.push(w);
          });
        } else if (c.kind === 'kind') {
          words.push(c.value);
        }
      });
      // The id chips survive the retry: an id miss through the
      // fallback is an honest zero, not a loose text match
      // ("spell id 99" must not answer the name that merely
      // contains "spell"). Same rule as the main filter above.
      return retryPool.filter(function (entry) {
        if (ids.length && !ids.some(function (id) { return entryMatchesId(entry, id); })) return false;
        return entryMatchesText(entry, words.join(' '));
      });
    }
    return out;
  }

  /// Facets from the result set: kind counts and the id span. No
  /// fixed panel of 40 checkboxes; these numbers are the result set.
  /// The kind keys are every kind the index ships, in the index's own
  /// order — a kind missing here is a kind the panel silently hides.
  function facetsFor(entries) {
    var kinds = { item: 0, quest: 0, npc: 0, spell: 0, zone: 0 };
    var min = null;
    var max = null;
    entries.forEach(function (entry) {
      if (Object.prototype.hasOwnProperty.call(kinds, entry.kind)) kinds[entry.kind] += 1;
      if (min === null || entry.id < min) min = entry.id;
      if (max === null || entry.id > max) max = entry.id;
    });
    return { total: entries.length, kinds: kinds, idMin: min, idMax: max };
  }

  var api = { parseQuery: parseQuery, chipsQuery: chipsQuery, filterEntries: filterEntries, facetsFor: facetsFor, entryMatchesText: entryMatchesText, entryMatchesId: entryMatchesId };
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
  // The browser global and the Node export are the same object: the page
  // and the eval read one parser, never a reimplementation.
  var globalScope = typeof window !== 'undefined' ? window : globalThis;
  globalScope.SearchParse = api;
})(typeof window !== 'undefined' ? window : globalThis);