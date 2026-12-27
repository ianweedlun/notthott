// talents.js — clean-room progressive enhancement for /talents/{class} and
// /talents/{tabID}. The SSR tree grid is the data (data-talent-id, data-tab-id,
// data-max-rank, data-tier, data-prereq, data-rank); budgets are UI conventions
// disclosed on the page (level - 9 points, 51 total, 31 per tree, 5 per tier).
// Also extends the house tooltip experience for talent cells without touching
// static tooltips.js (house spell links keep data-notthott="spell:<id>").
(function () {
  "use strict";

  var TREE_CAP = 31;
  var TOTAL_CAP = 51;
  var TIER_STEP = 5;
  var DEFAULT_LEVEL = 60;
  var MIN_LEVEL = 10;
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

  function setBarStyle(el, cssText) {
    if (el) el.style.cssText = cssText;
  }

  // layoutArrows snaps every prereq arrow wrapper + segment to the live icon
  // boxes relative to its positioned container (pure CSS-grid or SSR table).
  function layoutArrows(root) {
    var wraps = (root || document).querySelectorAll(".tgrid, .tgrid-wrap");
    Array.prototype.forEach.call(wraps, function (wrap) {
      var wrect = wrap.getBoundingClientRect();
      var ox = wrect.left + (wrap.clientLeft || 0) - wrap.scrollLeft;
      var oy = wrect.top + (wrap.clientTop || 0) - wrap.scrollTop;
      var cells = {};
      Array.prototype.forEach.call(wrap.querySelectorAll("article.talent-cell[data-talent-id]"), function (c) {
        cells[c.getAttribute("data-talent-id")] = c;
      });
      var arrows = wrap.querySelectorAll(".talent-arrow[data-from][data-to]");
      Array.prototype.forEach.call(arrows, function (a) {
        var fc = cells[a.getAttribute("data-from")];
        var tc = cells[a.getAttribute("data-to")];
        if (!fc || !tc) return;
        var fi = fc.querySelector(".ticon-wrap") || fc;
        var ti = tc.querySelector(".ticon-wrap") || tc;
        var fr = fi.getBoundingClientRect();
        var tr = ti.getBoundingClientRect();
        if (!fr.width || !tr.width) return;
        var s1 = a.querySelector(".tarrow-s1");
        var s2 = a.querySelector(".tarrow-s2");
        var s3 = a.querySelector(".tarrow-s3");
        var hd = a.querySelector(".tarrow-head");
        var fromTier = num(fc.getAttribute("data-tier"), 0);
        var toTier = num(tc.getAttribute("data-tier"), 0);

        function put(el, left, top, width, height, extra) {
          if (!el) return;
          el.style.cssText = "position:absolute;" +
            "left:" + left + "px;top:" + top + "px;" +
            (width !== null ? "width:" + width + "px;" : "") +
            (height !== null ? "height:" + height + "px;" : "") +
            (extra || "");
        }

        if (fromTier === toTier) {
          // Straight horizontal between icon sides.
          var ltr = (fr.left + fr.width / 2) <= (tr.left + tr.width / 2);
          var sx = ltr ? (fr.right - 2 - ox) : (fr.left + 2 - ox);
          var ex = ltr ? (tr.left + 2 - ox) : (tr.right - 2 - ox);
          var wy = ((fr.top + tr.top) / 2 + fr.height / 2 - oy) - 6;
          var wx = Math.min(sx, ex);
          var ww = Math.max(Math.abs(ex - sx), 12);
          a.className = "talent-arrow tarrow " + (ltr ? "tarrow-hr" : "tarrow-hl");
          a.style.cssText = "left:" + wx + "px;top:" + wy + "px;width:" + ww + "px;height:12px;";
          if (ltr) {
            put(s1, 0, 5, null, 2, "right:8px;");
            if (s1) s1.style.width = Math.max(1, ww - 8) + "px";
            put(s2, 0, 0, 0, 0, "display:none;");
            put(s3, 0, 0, 0, 0, "display:none;");
            if (hd) hd.style.cssText = "left:auto;right:0;top:0;";
          } else {
            put(s1, 8, 5, Math.max(1, ww - 8), 2, "");
            put(s2, 0, 0, 0, 0, "display:none;");
            put(s3, 0, 0, 0, 0, "display:none;");
            if (hd) hd.style.cssText = "left:0;right:auto;top:0;";
          }
          return;
        }

        // Vertical (same column) or 3-segment elbow (diagonal / multi-row).
        var px = fr.left + fr.width / 2 - ox;
        var qx = tr.left + tr.width / 2 - ox;
        var py = fr.bottom - oy - 2;
        var qy = tr.top - oy + 2;
        var h = Math.max(qy - py, 24);
        a.className = "talent-arrow tarrow tarrow-v";
        if (Math.abs(qx - px) < 2) {
          var mid = Math.min(14, Math.max(6, Math.round(h / 3)));
          a.style.cssText = "left:" + (px - 6) + "px;top:" + py + "px;width:12px;height:" + h + "px;";
          put(s1, 5, 0, 2, mid + 1, "");
          put(s2, 0, 0, 0, 0, "display:none;");
          put(s3, 5, mid, 2, Math.max(1, h - mid - 8), "");
          if (hd) hd.style.cssText = "left:0;right:auto;bottom:0;top:auto;";
        } else {
          var l = Math.min(px, qx);
          var span = Math.max(Math.abs(qx - px), 12);
          var stX = px - l;
          var enX = qx - l;
          var midH = Math.min(16, Math.max(8, Math.round(h * 0.32)));
          a.style.cssText = "left:" + l + "px;top:" + py + "px;width:" + span + "px;height:" + h + "px;";
          put(s1, stX - 1, 0, 2, midH + 1, "");
          put(s2, Math.min(stX, enX), midH - 1, Math.max(2, Math.abs(enX - stX)), 2, "");
          put(s3, enX - 1, midH, 2, Math.max(1, h - midH - 8), "");
          if (hd) hd.style.cssText = "left:" + (enX - 6) + "px;right:auto;bottom:0;top:auto;";
        }
      });
    });
  }

  // ---------------------------------------------------------------------
  // Rich talent tooltip (house-consistent palette).
  // ---------------------------------------------------------------------
  var tipEl = null;
  var tipNameEl = null;
  var tipRankEl = null;
  var tipLabelEl = null;
  var tipDescEl = null;
  var tipPrereqEl = null;
  var tipLinkEl = null;
  var tipCell = null;
  var tipDescToken = 0;
  var spellCache = {};

  function decodeLines(s) {
    return String(s || "").replace(/\r\n/g, "\n").replace(/\$B/g, "\n").replace(/\$b/g, "\n");
  }

  function cleanTalentDesc(text) {
    var formula = /\$(?:[a-z0-9?{<>\[\]]|\/\d)|%\$/i;
    if (!formula.test(text)) return text;
    // Keep only intact sentences, not fragments split at a decimal point.
    var sentences = text.match(/[\s\S]+?(?:\.(?=\s|$)|$)/g) || [];
    var clean = sentences.map(function (sentence) { return sentence.trim(); })
      .filter(function (sentence) { return sentence.endsWith(".") && !formula.test(sentence); })
      .join(" ");
    return clean.length >= 12 ? clean : "Formula values are shown on the spell page.";
  }

  function mkEl(tag, cls, text) {
    var e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text != null) e.textContent = text;
    return e;
  }

  function ensureTip() {
    if (tipEl) return tipEl;
    tipEl = document.createElement("div");
    tipEl.id = "talent-tooltip";
    tipEl.className = "talent-tip";
    tipEl.setAttribute("data-talent-tooltip", "1");
    tipEl.setAttribute("role", "tooltip");
    tipEl.hidden = true;
    tipNameEl = mkEl("div", "tt-name");
    tipNameEl.setAttribute("data-tip-name", "1");
    tipRankEl = mkEl("div", "tt-rank");
    tipRankEl.setAttribute("data-tip-rank", "1");
    tipLabelEl = mkEl("div", "tt-dlbl");
    tipDescEl = mkEl("div", "tt-desc");
    tipDescEl.setAttribute("data-tip-desc", "1");
    tipPrereqEl = mkEl("div", "tt-prereq");
    tipPrereqEl.setAttribute("data-tip-prereq", "1");
    tipLinkEl = mkEl("a", "tt-spell");
    tipLinkEl.setAttribute("data-spell-link", "1");
    tipEl.appendChild(mkEl("div", "tt-kind", "Talent"));
    tipEl.appendChild(tipNameEl);
    tipEl.appendChild(tipRankEl);
    tipEl.appendChild(tipLabelEl);
    tipEl.appendChild(tipDescEl);
    tipEl.appendChild(tipPrereqEl);
    tipEl.appendChild(tipLinkEl);
    document.body.appendChild(tipEl);
    return tipEl;
  }

  function cellPlainName(cell) {
    var n = cell.querySelector(".tcell-name");
    var t = n ? n.textContent.trim() : "Talent";
    if (t.length >= 2 && t.charAt(0) === "[" && t.charAt(t.length - 1) === "]") {
      return t.slice(1, -1);
    }
    return t;
  }

  function positionTip(cell) {
    if (!tipEl || tipEl.hidden) return;
    var r = cell.getBoundingClientRect();
    var w = tipEl.offsetWidth;
    var h = tipEl.offsetHeight;
    var left = Math.min(Math.max(8, r.left + r.width / 2 - w / 2), Math.max(8, window.innerWidth - w - 8));
    var top = r.bottom + 10;
    if (top + h > window.innerHeight - 8) top = r.top - h - 10;
    if (top < 8) top = Math.max(8, window.innerHeight - h - 8);
    tipEl.style.left = Math.round(left) + "px";
    tipEl.style.top = Math.round(top) + "px";
  }

  function hideTip() {
    if (!tipEl || tipEl.hidden) return;
    tipEl.hidden = true;
    if (tipCell) {
      var a = tipCell.querySelector("a[data-notthott]");
      if (a) a.removeAttribute("aria-describedby");
    }
    tipCell = null;
    tipDescToken += 1;
  }

  function fetchSpellDesc(spellID) {
    if (!Object.prototype.hasOwnProperty.call(spellCache, spellID)) {
      spellCache[spellID] = fetch("/api/v1/spells/" + encodeURIComponent(spellID), { credentials: "omit" })
        .then(function (r) { return r.ok ? r.json() : null; })
        .catch(function () { return null; });
    }
    return spellCache[spellID];
  }

  function showTipFor(cell) {
    var tip = ensureTip();
    var hostTip = document.getElementById("notthott-tip");
    if (hostTip) hostTip.hidden = true;

    var name = cellPlainName(cell);
    var rank = num(cell.getAttribute("data-rank"), 0);
    var max = num(cell.getAttribute("data-max-rank"), 0);
    var tDesc = (cell.getAttribute("data-description") || "").trim();
    var spellID = cell.getAttribute("data-spell-id") || "";
    var src = cell.getAttribute("data-prov-source") || "statement model";
    var build = cell.getAttribute("data-prov-build") || "";
    var preEl = cell.querySelector(".talent-prereq");
    var preText = preEl ? preEl.textContent.trim() : "";

    tipCell = cell;
    tipNameEl.textContent = name;
    tipRankEl.textContent = "Rank " + rank + "/" + max;
    if (tDesc) {
      tipLabelEl.textContent = "Description";
      tipDescEl.textContent = cleanTalentDesc(decodeLines(tDesc));
      tipDescEl.setAttribute("data-ready", "1");
    } else if (spellID) {
      tipLabelEl.textContent = "Description (spell; client talent description empty)";
      tipDescEl.textContent = "Loading spell description…";
      tipDescEl.setAttribute("data-ready", "0");
    } else {
      tipLabelEl.textContent = "Description";
      tipDescEl.textContent = "Description not available in this build.";
      tipDescEl.setAttribute("data-ready", "1");
    }
    tipPrereqEl.textContent = preText || "Prerequisite: none";
    if (spellID) {
      tipLinkEl.hidden = false;
      tipLinkEl.href = "/spells/" + encodeURIComponent(spellID);
      tipLinkEl.textContent = "[" + name + "] spell #" + spellID;
    } else {
      tipLinkEl.hidden = true;
      tipLinkEl.textContent = "";
    }
    tip.setAttribute("data-source", src);
    tip.setAttribute("data-build", build);
    tip.hidden = false;
    positionTip(cell);

    var link = cell.querySelector("a[data-notthott]");
    if (link) link.setAttribute("aria-describedby", tip.id);

    if (!tDesc && spellID) {
      var token = ++tipDescToken;
      fetchSpellDesc(spellID).then(function (rec) {
        if (token !== tipDescToken || tipCell !== cell) return;
        var f = rec && rec.fields ? rec.fields : {};
        if (f.description && String(f.description).trim()) {
          tipDescEl.textContent = cleanTalentDesc(decodeLines(f.description));
          tipDescEl.setAttribute("data-ready", "1");
        } else {
          tipDescEl.textContent = "Description not available for this talent in this build.";
          tipDescEl.setAttribute("data-ready", "1");
        }
        positionTip(cell);
      });
    } else {
      tipDescToken += 1;
    }
  }

  function initTooltipsAndIcons() {
    document.addEventListener("mouseover", function (ev) {
      var t = ev.target;
      var cell = t && t.closest ? t.closest("article.talent-cell[data-talent-id]") : null;
      if (!cell) return;
      ev.stopPropagation();
      if (cell !== tipCell) showTipFor(cell);
    }, true);

    document.addEventListener("mouseout", function (ev) {
      if (!tipCell || !tipEl || tipEl.hidden) return;
      var to = ev.relatedTarget;
      if (to && (tipCell.contains(to) || tipEl.contains(to))) return;
      hideTip();
    }, true);

    document.addEventListener("focusin", function (ev) {
      var t = ev.target;
      var cell = t && t.closest ? t.closest("article.talent-cell[data-talent-id]") : null;
      if (!cell) return;
      ev.stopPropagation();
      showTipFor(cell);
    }, true);

    document.addEventListener("focusout", function (ev) {
      if (!tipCell) return;
      var to = ev.relatedTarget;
      if (to && (tipCell.contains(to) || (tipEl && tipEl.contains(to)))) return;
      hideTip();
    }, true);

    document.addEventListener("click", function (ev) {
      var t = ev.target;
      if (tipEl && !tipEl.hidden && t && t.closest && t.closest("#talent-tooltip a")) {
        ev.stopPropagation();
      }
    }, true);

    document.addEventListener("keydown", function (ev) {
      if (ev.key === "Escape") hideTip();
    });
    window.addEventListener("resize", function () { hideTip(); layoutArrows(document); });
    window.addEventListener("scroll", function (ev) {
      // Keep the tooltip anchored to its cell when scrolling inside the page.
      if (tipCell && tipEl && !tipEl.hidden) positionTip(tipCell);
    }, true);

    // Never leave a broken image box: swap failed talent icons to placeholder.
    document.addEventListener("error", function (ev) {
      var el = ev.target;
      if (el && el.tagName === "IMG" && el.classList && el.classList.contains("talent-icon")) {
        var ph = document.createElement("span");
        ph.className = "tcell-icon-ph";
        ph.setAttribute("role", "img");
        ph.setAttribute("aria-label", "Icon not available in this build");
        ph.setAttribute("data-icon-placeholder", "1");
        ph.textContent = "?";
        if (el.parentNode) {
          el.parentNode.insertBefore(ph, el);
          el.parentNode.removeChild(el);
        }
      }
    }, true);
  }

  function initPanel(panel) {
    if (panel.dataset.plannerInit === "1") return;
    panel.dataset.plannerInit = "1";

    var cellEls = Array.prototype.slice.call(document.querySelectorAll("article.talent-cell[data-talent-id]"));
    var treeCap = num(panel.dataset.treeCap, TREE_CAP);
    var totalCap = num(panel.dataset.totalCap, TOTAL_CAP);
    var tierStep = num(panel.dataset.tierStep, TIER_STEP);
    var defaultTab = panel.dataset.tabId || "";

    var talents = cellEls.map(function (el) {
      var prereq = [];
      try { prereq = JSON.parse(el.dataset.prereq || "[]"); } catch (e) { prereq = []; }
      if (!Array.isArray(prereq)) prereq = [];
      return {
        id: el.dataset.talentId,
        tabId: el.dataset.tabId || defaultTab,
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

    // Sibling-tree spend carried in a single-tree ?b= link (class pages hold
    // all 3 trees on the page, so other is empty there).
    var other = parsePairs(panel.dataset.otherBuild || "").filter(function (p) { return p.rank > 0; });

    var treeSpentEl = panel.querySelector("[data-tree-spent]");
    var totalSpentEl = panel.querySelector("[data-total-spent]");
    var capLabelEl = panel.querySelector("[data-cap-label]");
    var availEl = panel.querySelector("[data-available-points]");
    var levelInput = panel.querySelector("[data-level-input]");
    var copyBtn = panel.querySelector("[data-planner-copy]");
    var resetBtn = panel.querySelector("[data-planner-reset]");
    var urlEl = panel.querySelector("[data-planner-url]");
    var noticeEl = panel.querySelector("[data-planner-notice]");
    var otherLine = panel.querySelector("[data-planner-other]");
    var treePtEls = {};
    Array.prototype.forEach.call(document.querySelectorAll("[data-tree-points]"), function (el) {
      treePtEls[el.getAttribute("data-tree-points")] = el;
    });
    var treeTallyEls = {};
    Array.prototype.forEach.call(document.querySelectorAll("[data-tree-tally]"), function (el) {
      treeTallyEls[el.getAttribute("data-tree-tally")] = el;
    });
    var arrowEls = Array.prototype.slice.call(document.querySelectorAll(".talent-arrow[data-from][data-to]"));

    function levelValue() {
      if (!levelInput) return DEFAULT_LEVEL;
      var lv = num(levelInput.value, DEFAULT_LEVEL);
      return Math.max(MIN_LEVEL, lv);
    }

    function availCap() {
      var lv = levelValue();
      return Math.min(totalCap, Math.max(0, lv - 9));
    }

    function otherSpent() {
      return other.reduce(function (s, p) { return s + p.rank; }, 0);
    }

    function tabSpent(tabId) {
      return talents.reduce(function (s, t) { return t.tabId === tabId ? s + t.rank : s; }, 0);
    }

    function totalAllSpent() {
      return talents.reduce(function (s, t) { return s + t.rank; }, 0) + otherSpent();
    }

    function rankOf(id) {
      if (Object.prototype.hasOwnProperty.call(byId, id)) return byId[id].rank;
      for (var i = 0; i < other.length; i++) {
        if (other[i].id === id) return other[i].rank;
      }
      return 0;
    }

    function spentBelow(t) {
      return talents.reduce(function (s, o) {
        return (o.tabId === t.tabId && o.tier < t.tier) ? s + o.rank : s;
      }, 0);
    }

    function prereqsMet(t) {
      for (var i = 0; i < t.prereqs.length; i++) {
        var p = t.prereqs[i];
        if (!p || p.id === undefined) continue;
        // data-prereq p.rank is the raw DBC PrereqRank (0-based rank index);
        // required point count is p.rank + 1. Removal goes through canRemove
        // -> stateValid -> prereqsMet, so stranded dependents are blocked too.
        if (rankOf(String(p.id)) < num(p.rank, 0) + 1) return false;
      }
      return true;
    }

    function canAdd(t) {
      if (t.rank >= t.max) return false;
      if (!prereqsMet(t)) return false;
      if (spentBelow(t) < t.tier * tierStep) return false;
      if (tabSpent(t.tabId) + 1 > treeCap) return false;
      if (totalAllSpent() + 1 > availCap()) return false;
      return true;
    }

    function stateValid() {
      for (var i = 0; i < talents.length; i++) {
        var t = talents[i];
        if (t.rank <= 0) continue;
        if (!prereqsMet(t)) return false;
        if (spentBelow(t) < t.tier * tierStep) return false;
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
      var ts = totalAllSpent();
      var cap = availCap();
      if (totalSpentEl) totalSpentEl.textContent = String(ts);
      if (capLabelEl) capLabelEl.textContent = String(cap);
      if (availEl) availEl.textContent = String(Math.max(0, cap - ts));
      panel.setAttribute("data-avail-cap", String(cap));
      if (levelInput) levelInput.setAttribute("aria-valuenow", String(levelValue()));
      if (treeSpentEl) {
        var oneTab = defaultTab || (talents.length ? talents[0].tabId : "");
        treeSpentEl.textContent = String(tabSpent(oneTab));
      }
      Object.keys(treePtEls).forEach(function (tabId) {
        treePtEls[tabId].textContent = tabSpent(tabId) + "/" + treeCap;
      });
      Object.keys(treeTallyEls).forEach(function (tabId) {
        treeTallyEls[tabId].textContent = String(tabSpent(tabId));
      });
      arrowEls.forEach(function (a) {
        var from = a.getAttribute("data-from");
        // data-req-rank is required POINTS (DBC PrereqRank + 1, always >= 1),
        // matching Go SSR ArrowVM.ReqRank and MetAttr.
        var req = num(a.getAttribute("data-req-rank"), 1);
        a.setAttribute("data-met", rankOf(from) >= req ? "1" : "0");
      });
      if (tipCell && tipEl && !tipEl.hidden && tipRankEl) {
        var cur = byId[tipCell.getAttribute("data-talent-id")];
        if (cur) tipRankEl.textContent = "Rank " + cur.rank + "/" + cur.max;
      }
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
      try { window.history.replaceState(null, "", href); } catch (e) { /* ignore */ }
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

    function resetTree(tabId) {
      talents.forEach(function (t) {
        if (t.tabId === tabId) t.rank = 0;
      });
      render();
      updateURL();
    }

    function resetAll() {
      talents.forEach(function (t) { t.rank = 0; });
      other = [];
      render();
      updateURL();
      if (otherLine) otherLine.hidden = true;
      if (urlEl) { urlEl.hidden = true; urlEl.textContent = ""; }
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
      } catch (e) { /* selection convenience only */ }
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

    if (levelInput) {
      levelInput.addEventListener("input", function () { render(); });
      levelInput.addEventListener("change", function () {
        var v = num(levelInput.value, DEFAULT_LEVEL);
        if (v < MIN_LEVEL) v = MIN_LEVEL;
        levelInput.value = String(v);
        render();
      });
    }
    if (copyBtn) {
      copyBtn.hidden = false;
      copyBtn.addEventListener("click", copyLink);
    }
    if (resetBtn) {
      resetBtn.hidden = false;
      resetBtn.addEventListener("click", resetAll);
    }
    Array.prototype.forEach.call(document.querySelectorAll("[data-tree-reset]"), function (b) {
      b.addEventListener("click", function (ev) {
        ev.preventDefault();
        resetTree(b.getAttribute("data-tree-reset"));
      });
    });

    render();
    layoutArrows(document);
  }

  function init() {
    initTooltipsAndIcons();
    var panel = document.getElementById("talent-planner");
    if (panel) initPanel(panel);
    layoutArrows(document);
    window.addEventListener("load", function () { layoutArrows(document); });
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", init);
  } else {
    init();
  }
})();
