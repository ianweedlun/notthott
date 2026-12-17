/* The omnibar's keyboard contract, and nothing else.
 *
 * The bar itself is a plain GET form in the masthead (`design::omnibar`):
 * with this script blocked or absent, Enter still submits `?q=` to
 * `/search/`, which is the whole fallback path. So this file adds no
 * fetch, no index and no second source of truth — it only makes the one
 * box reachable and escapable from the keyboard:
 *
 *   /    focus the bar, unless the visitor is already typing somewhere
 *   Esc  clear the bar; a second Esc leaves the control
 *
 * The landing (`/`) and `/ask/` predate the masthead and keep their own
 * input and their own behaviour; they do not load this file.
 */
(function () {
  'use strict';

  var bar = document.getElementById('omnibar');
  if (!bar) return;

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
