/* The omnibar's keyboard contract, and the ask handoff the label promises.
 *
 * The bar itself is a plain GET form in the masthead (`design::omnibar`):
 * with this script blocked or absent, Enter still submits `?q=` to
 * `/search/`, whose zero state prints the honest absence and carries the
 * text into an `/ask/?q=` link. So this file adds no fetch, no index and no
 * second source of truth — it makes the one box reachable and escapable
 * from the keyboard, and hands text that is a question, not a name, to the
 * ask engine:
 *
 *   /      focus the bar, unless the visitor is already typing somewhere
 *   Esc    clear the bar; a second Esc leaves the control
 *   Enter  a question ("what level is the barrens", or anything ending in
 *          "?") goes to /ask/?q=; a name or a filter goes to /search/?q=
 *          exactly as the form says
 *
 * The landing (`/`) has its own bar and its own handoff; it does not load
 * this file. `/ask/` is server-rendered but serves this same asset, so its
 * bar takes the same binding — the route builds the script tag from the
 * bytes it ships, and there is no second copy of this contract.
 */
(function () {
  'use strict';

  // One bar per page, two ids: shell pages carry `#omnibar`, and `/search/`
  // moved that page's own `#q` field into the masthead (t_9bd162ea). Same
  // one control either way — the keyboard contract must not depend on which
  // seam the page was written through.
  var bar = document.getElementById('omnibar') || document.getElementById('q');
  if (!bar) return;

  // A question, not a name. The masthead carries no index, so the shape of
  // the text is the only signal available to it; everything else keeps the
  // form's own GET to /search/, where an unmatched name gets the honest
  // "not in the KB" answer rather than a detour.
  function isQuestion(text) {
    var t = String(text || '').trim();
    if (!t) return false;
    if (t.indexOf('?') !== -1) return true;
    return /^(?:what|where|when|who|whom|whose|why|how|which|does|do|did|can|could|should|would|is|are|was|were)\b/i
      .test(t);
  }

  var form = bar.form || (bar.closest ? bar.closest('form') : null);
  if (form) {
    form.addEventListener('submit', function (ev) {
      if (!isQuestion(bar.value)) return;
      ev.preventDefault();
      window.location.assign('/ask/?q=' + encodeURIComponent(bar.value.trim()));
    });
  }

  document.addEventListener('keydown', function (ev) {
    if (ev.key !== '/' || ev.metaKey || ev.ctrlKey || ev.altKey) return;
    var target = ev.target || {};
    var tag = String(target.tagName || '').toLowerCase();
    if (tag === 'input' || tag === 'textarea' || tag === 'select' ||
        target.isContentEditable) return;
    ev.preventDefault();
    bar.focus();
    bar.select();
  });

  bar.addEventListener('keydown', function (ev) {
    if (ev.key !== 'Escape') return;
    if (bar.value !== '') {
      // First Esc empties the box; the form's own state stays untouched.
      bar.value = '';
      ev.preventDefault();
      return;
    }
    bar.blur();
  });
})();
