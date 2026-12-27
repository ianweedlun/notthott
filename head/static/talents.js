// talents.js — clean-room progressive enhancement for the /talents/{tabID}
// planner. No dependencies, no network requests: the SSR tree grid IS the
// data (each talent cell carries data-talent-id, data-max-rank, data-tier,
// data-prereq and data-rank) and the planner budget is a UI convention
// disclosed on the page (51 class points, 31 per tree, 5 points per tier row).
(function () {
  "use strict";

  var TREE_CAP = 31;
  var TOTAL_CAP = 51;
  var TIER_STEP = 5;
  var FILLED = "●";
  var EMPTY = "○";

  function num(v, fallback) {
    var n = parseInt(v, 10);
    return isNaN(n) ? fallback : n;
  }

  function parsePairs(enc) {
    var out = [];
    if (!enc) return out;
    enc.split(",").forEach(function (part) {
      part = part.trim();
      if (!part) return;
      var seg = part.split(":");
      if (seg.length !== 2) return;
      var id = seg[0].trim();
      var rank = parseInt(seg[1], 10);
      if (!/^[0-9]+$/.test(id) || !(rank > 0)) return;
      out.push({ id: id, rank: rank });
    });
    return out;
  }

  function encodePairs(list) {
    var copy = list.slice();
    copy.sort(function (a, b) {
      var d = num(a.id, 0) - num(b.id, 0);
      if (d !== 0) return d;
      return a.id < b.id ? -1 : a.id > b.id ? 1 : 0;
    });
    return copy.map(function (p) { return p.id + ":" + p.rank; }).join(",");
  }

  function initPanel(panel) {
    if (panel.dataset.plannerInit === "1") return;
    var cells = Array.prototype.slice.call(document.querySelectorAll("article.talent-cell[data-talent-id]"));
    if (!cells.length) return;
    panel.dataset.plannerInit = "1";

    var treeCap = num(panel.dataset.treeCap, TREE_CAP);
    var totalCap = num(panel.dataset.totalCap, TOTAL_CAP);
    var tierStep = num(panel.dataset.tierStep, TIER_STEP);

    var talents = cells.map(function (el) {
      var prereq = [];
      try { prereq = JSON.parse(el.dataset.prereq || "[]"); } catch (e) { prereq = []; }
      if (!Array.isArray(prereq)) prereq = [];
      return {
        id: el.dataset.talentId,
        el: el,
        max: num(el.dataset.maxRank, 0),
        tier: num(el.dataset.tier, 0),
        prereqs: prereq,
        rank: num(el.dataset.rank, 0),
        pipsEl: el.querySelector("[data-rank-pips]"),
        textEl: el.querySelector("[data-rank-text]"),
        btn: el.querySelector("[data-talent-add]")
      };
    });
    var byId = {};
    talents.forEach(function (t) { byId[t.id] = t; });

    // Points in sibling trees of the same class, validated server-side and
    // carried through the link so the class total cap stays honest.
    var other = parsePairs(panel.dataset.otherBuild || "").filter(function (p) { return p.rank > 0; });

    var treeSpentEl = panel.querySelector("[data-tree-spent]");
    var totalSpentEl = panel.querySelector("[data-total-spent]");
    var copyBtn = panel.querySelector("[data-planner-copy]");
    var resetBtn = panel.querySelector("[data-planner-reset]");
    var urlEl = panel.querySelector("[data-planner-url]");
    var noticeEl = panel.querySelector("[data-planner-notice]");
    var otherLine = panel.querySelector("[data-planner-other]");

    function treeSpent() {
      return talents.reduce(function (s, t) { return s + t.rank; }, 0);
    }

    function otherSpent() {
      return other.reduce(function (s, p) { return s + p.rank; }, 0);
    }

    function rankOf(id) {
      if (Object.prototype.hasOwnProperty.call(byId, id)) return byId[id].rank;
      for (var i = 0; i < other.length; i++) {
        if (other[i].id === id) return other[i].rank;
      }
      return 0;
    }

    function spentBelow(tier) {
      return talents.reduce(function (s, t) {
        return t.tier < tier ? s + t.rank : s;
      }, 0);
    }

    function prereqsMet(t) {
      for (var i = 0; i < t.prereqs.length; i++) {
        var p = t.prereqs[i];
        if (!p || p.id === undefined) continue;
        if (rankOf(String(p.id)) < num(p.rank, 0)) return false;
      }
      return true;
    }

    function canAdd(t) {
      if (t.rank >= t.max) return false;
      if (!prereqsMet(t)) return false;
      if (spentBelow(t.tier) < t.tier * tierStep) return false;
      if (treeSpent() + 1 > treeCap) return false;
      if (treeSpent() + otherSpent() + 1 > totalCap) return false;
      return true;
    }

    // Removing a point is allowed only if the remaining build stays fully
    // legal: no stranded prerequisite dependents and no stranded tier rows.
    function stateValid() {
      for (var i = 0; i < talents.length; i++) {
        var t = talents[i];
        if (t.rank <= 0) continue;
        if (!prereqsMet(t)) return false;
        if (spentBelow(t.tier) < t.tier * tierStep) return false;
      }
      return true;
    }

    function canRemove(t) {
      if (t.rank <= 0) return false;
      t.rank -= 1;
      var ok = stateValid();
      t.rank += 1;
      return ok;
    }

    function pipsText(t) {
      var out = "";
      for (var i = 0; i < t.max; i++) out += i < t.rank ? FILLED : EMPTY;
      return out;
    }

    function render() {
      talents.forEach(function (t) {
        t.el.dataset.rank = String(t.rank);
        if (t.pipsEl) t.pipsEl.textContent = pipsText(t);
        if (t.textEl) t.textEl.textContent = t.rank + "/" + t.max;
      });
      var ts = treeSpent();
      if (treeSpentEl) treeSpentEl.textContent = String(ts);
      if (totalSpentEl) totalSpentEl.textContent = String(ts + otherSpent());
    }

    function currentEncoding() {
      var list = [];
      talents.forEach(function (t) {
        if (t.rank > 0) list.push({ id: t.id, rank: t.rank });
      });
      other.forEach(function (p) {
        if (p.rank > 0 && !Object.prototype.hasOwnProperty.call(byId, p.id)) {
          list.push({ id: p.id, rank: p.rank });
        }
      });
      return encodePairs(list);
    }

    function updateURL() {
      var enc = currentEncoding();
      var href = window.location.pathname + (enc ? "?b=" + enc : "");
      try { window.history.replaceState(null, "", href); } catch (e) { /* file:// etc. */ }
      Array.prototype.forEach.call(panel.querySelectorAll("[data-other-tab]"), function (a) {
        var base = "/talents/" + a.getAttribute("data-other-tab");
        a.setAttribute("href", base + (enc ? "?b=" + enc : ""));
      });
      if (noticeEl) noticeEl.hidden = true;
    }

    function applyAdd(t) {
      if (!canAdd(t)) return;
      t.rank += 1;
      render();
      updateURL();
    }

    function applyRemove(t) {
      if (!canRemove(t)) return;
      t.rank -= 1;
      render();
      updateURL();
    }

    function resetBuild() {
      talents.forEach(function (t) { t.rank = 0; });
      other = [];
      render();
      updateURL();
      if (otherLine) otherLine.hidden = true;
      if (urlEl) {
        urlEl.hidden = true;
        urlEl.textContent = "";
      }
      if (copyBtn) copyBtn.textContent = "Copy link";
    }

    function showURLFallback(href) {
      if (!urlEl) return;
      urlEl.textContent = href;
      urlEl.hidden = false;
      try {
        var range = document.createRange();
        range.selectNodeContents(urlEl);
        var sel = window.getSelection();
        sel.removeAllRanges();
        sel.addRange(range);
      } catch (e) { /* selection is a convenience only */ }
    }

    function copyLink() {
      updateURL();
      var href = window.location.href;
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(href).then(function () {
          if (copyBtn) copyBtn.textContent = "Link copied";
        }, function () {
          showURLFallback(href);
        });
      } else {
        showURLFallback(href);
      }
    }

    talents.forEach(function (t) {
      var el = t.el;
      el.style.cursor = "pointer";
      el.title = "Click to add a point; right-click or Shift+click to remove one";
      if (t.btn) {
        t.btn.hidden = false;
        t.btn.addEventListener("click", function (ev) {
          ev.stopPropagation();
          if (ev.shiftKey) applyRemove(t); else applyAdd(t);
        });
        t.btn.addEventListener("keydown", function (ev) {
          if ((ev.key === "Enter" || ev.key === " ") && ev.shiftKey) {
            ev.preventDefault();
            applyRemove(t);
          }
        });
      }
      el.addEventListener("click", function (ev) {
        if (ev.target && ev.target.closest && ev.target.closest("a, summary, details, button")) return;
        if (ev.shiftKey) applyRemove(t); else applyAdd(t);
      });
      el.addEventListener("contextmenu", function (ev) {
        if (ev.target && ev.target.closest && ev.target.closest("a, summary, details")) return;
        ev.preventDefault();
        applyRemove(t);
      });
    });

    if (copyBtn) {
      copyBtn.hidden = false;
      copyBtn.addEventListener("click", copyLink);
    }
    if (resetBtn) {
      resetBtn.hidden = false;
      resetBtn.addEventListener("click", resetBuild);
    }

    render();
  }

  function init() {
    var panel = document.getElementById("talent-planner");
    if (panel) initPanel(panel);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", init);
  } else {
    init();
  }
})();
