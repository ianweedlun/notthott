var KINDS = {item: 0, quest: 1, npc: 2, spell: 3, zone: 4};
var MIN_TERM = 3;
// One quality lookup, keyed by the client's OverallQualityID, generated from
// `site/render/src/quality.rs` — the only place a tier colour is chosen. An
// id the table does not define gets no class and therefore the default
// colour: a named absence, never a guessed quality.
var QUALITY_CLASS = {
  0: 'q-poor', 1: 'q-common', 2: 'q-uncommon', 3: 'q-rare', 4: 'q-epic', 5: 'q-legendary', 6: 'q-artifact', 7: 'q-heirloom'
};
function nttQualityClass(e) {
  var q = e && e.quality;
  if (q === null || q === undefined || !Object.prototype.hasOwnProperty.call(QUALITY_CLASS, q)) return '';
  return QUALITY_CLASS[q];
}
// An id outside the table's eight — or a row with no quality at all — is the
// named absence: default colour, and a marker the gates can grep.
function nttQualityState(e) {
  var q = e && e.quality;
  if (q === null || q === undefined) return 'absent';
  if (!Object.prototype.hasOwnProperty.call(QUALITY_CLASS, q)) return 'unmapped';
  return '';
}
function nttEsc(s) {
  return s.replace(/[&<>"']/g, function (c) {
    return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c];
  });
}
// Name-match tier (exact>prefix>substring>id) then (length,kind,id);
// query-relative, so name matches lead for ANY query (t_15c87f1a).
function nttMatchTier(name, q) {
  var n = name.toLowerCase(), i = n.indexOf(q);
  return n === q ? 0 : i === 0 ? 1 : i > 0 ? 2 : 3;
}
function nttRank(a, b, q) {
  return (nttMatchTier(a.name, q) - nttMatchTier(b.name, q)) ||
         (a.name.length - b.name.length) ||
         (KINDS[a.kind] - KINDS[b.kind]) || (a.id - b.id);
}
function nttFind(entries, t) {
  var q = t.toLowerCase();
  var digits = /^[0-9]+$/.test(t), out = [];
  for (var i = 0; i < entries.length; i++) {
    var e = entries[i];
    if ((digits && String(e.id) === t) ||
        e.name.toLowerCase().indexOf(q) >= 0) out.push(e);
  }
  out.sort(function(a,b){return nttRank(a,b,q);});
  return out;
}
// The matched span carries the row's generated tier class (QUALITY_CLASS
// comes from quality.rs): a bare <mark> is at the mercy of a page-scoped
// colour rule, which is the accent blue that shipped on the night surface.
function nttMark(name, t, q) {
  var i = t ? name.toLowerCase().indexOf(t.toLowerCase()) : -1;
  if (i < 0) return nttEsc(name);
  var cls = q ? ' class="' + q + '"' : '';
  return nttEsc(name.slice(0, i)) + '<mark' + cls + '>' + nttEsc(name.slice(i, i + t.length)) +
         '</mark>' + nttEsc(name.slice(i + t.length));
}
function nttRow(e, t) {
  var tag = '<span class="kind">' + e.kind + '</span>';
  var q = nttQualityClass(e);
  // The name carries the colour; the id and kind stay neutral so a row is
  // readable at a glance. No quality (or an unknown id) is the default
  // colour, and the absent marker makes the named absence greppable.
  var nameClass = 'name' + (q ? ' ' + q : '');
  var state = nttQualityState(e);
  var absent = state ? ' data-quality="' + state + '"' : '';
  var meta = window.NTT_META || {};
  var bits = [e.name, 'id ' + e.id, e.kind];
  if (e.quality !== null && e.quality !== undefined) bits.push('quality ' + e.quality);
  if (meta.built_at) bits.push('read model built ' + meta.built_at + (meta.build ? ' (KB ' + meta.build + ')' : ''));
  var body = '<span class="id">' + e.id + '</span>' +
    '<span class="' + nameClass + '">' + nttMark(e.name, t, q) + '</span>';
  return '<a href="' + e.url + '"' + absent + ' data-tip="' + nttEsc(bits.join('\n')) + '">' + tag + body + '</a>';
}
function nttWatch(fetchUrl, onLoad, onFail) {
  var note = document.getElementById('index-note');
  return fetch(fetchUrl).then(function (r) {
    if (!r.ok) throw new Error(r.status);
    return r.json();
  }).then(onLoad).catch(function () {
    // A sandboxed pane kills fetch() silently. The degradation is VISIBLE:
    // the page says exactly what it is searching instead. A page that
    // fetched an asset it can name passes onFail and owns the sentence.
    if (onFail) { onFail(); return; }
    note.hidden = false;
    note.textContent = 'The full search index did not load in this pane — showing ' +
      'the first ' + INDEX.top.length + ' of ' + INDEX.total + ' named rows only.';
  });
}
