// The market index filter. No data, no fetch: the rows are already in the
// page, and the filter only hides them. If JavaScript is unavailable, the
// full table is still there.
(function () {
  var input = document.getElementById('market-filter');
  if (!input) return;
  var rows = Array.prototype.slice.call(
    document.querySelectorAll('#market-table tbody tr')
  );
  var count = document.getElementById('market-count');
  function apply() {
    var q = input.value.trim().toLowerCase();
    var shown = 0;
    rows.forEach(function (row) {
      var hay = (row.getAttribute('data-search') || row.textContent).toLowerCase();
      var keep = !q || hay.indexOf(q) >= 0;
      row.hidden = !keep;
      if (keep) shown += 1;
    });
    if (count) {
      count.textContent = shown + ' of ' + rows.length + ' items';
    }
  }
  input.addEventListener('input', apply);
  apply();
})();