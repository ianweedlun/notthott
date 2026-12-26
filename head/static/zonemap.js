// zonemap.js — clean-room progressive enhancement for /zones SVG map overlays.
// Operates purely on viewBox + matching <img> CSS transform; no dependencies.
(function () {
  "use strict";

  var MIN_SCALE = 1;
  var MAX_SCALE = 16;
  var WHEEL_BASE = 1.25;
  var DRAG_THRESHOLD_PX = 5;

  function clamp(v, lo, hi) {
    return Math.min(hi, Math.max(lo, v));
  }

  function initStage(stage) {
    if (stage.dataset.zmInit === "1") return;
    var svg = stage.querySelector("svg");
    if (!svg) return;
    stage.dataset.zmInit = "1";

    var vbParts = (svg.getAttribute("viewBox") || "0 0 100 100").trim().split(/[\s,]+/).map(Number);
    var defX = vbParts[0] || 0;
    var defY = vbParts[1] || 0;
    var defW = vbParts[2] || 100;
    var defH = vbParts[3] || 100;
    var defVBStr = defX + " " + defY + " " + defW + " " + defH;
    var boundW = defX + defW;
    var boundH = defY + defH;
    var img = stage.querySelector("img");

    var circles = Array.prototype.slice.call(svg.querySelectorAll("circle[data-base-r]")).map(function (el) {
      return { el: el, r: parseFloat(el.getAttribute("data-base-r")) || 0, s: parseFloat(el.getAttribute("data-base-stroke")) || 0 };
    });
    var texts = Array.prototype.slice.call(svg.querySelectorAll("text[data-base-font]")).map(function (el) {
      return {
        el: el,
        f: parseFloat(el.getAttribute("data-base-font")) || 0,
        dy: el.hasAttribute("data-base-dy") ? parseFloat(el.getAttribute("data-base-dy")) || 0 : null
      };
    });

    var cur = { x: defX, y: defY, w: defW, h: defH };
    var tgt = { x: defX, y: defY, w: defW, h: defH };
    var rafId = 0;
    var lastTime = 0;

    // Toolbar (JS-only: JS-off users get clean SSR map without dead buttons).
    var toolbar = document.createElement("div");
    toolbar.className = "zm-toolbar";
    toolbar.setAttribute("role", "group");
    toolbar.setAttribute("aria-label", "Map zoom controls");

    function makeBtn(label, text) {
      var b = document.createElement("button");
      b.type = "button";
      b.className = "zm-btn";
      b.setAttribute("aria-label", label);
      b.title = label;
      b.textContent = text;
      toolbar.appendChild(b);
      return b;
    }

    var btnIn = makeBtn("Zoom in", "+");
    var btnOut = makeBtn("Zoom out", "−");
    var btnReset = makeBtn("Reset map", "Reset");
    var status = document.createElement("span");
    status.className = "zm-status";
    status.setAttribute("aria-live", "polite");
    status.textContent = "Zoom 1.0×";
    toolbar.appendChild(status);
    stage.appendChild(toolbar);

    stage.setAttribute("tabindex", "0");
    stage.setAttribute("role", "region");
    stage.setAttribute("aria-label", "Interactive zone map: mouse wheel to zoom, drag to pan, arrow keys to pan, + or - to zoom, 0 to reset");

    function applyView(vb) {
      var atFull = Math.abs(vb.x - defX) < 1e-6 && Math.abs(vb.y - defY) < 1e-6 &&
        Math.abs(vb.w - defW) < 1e-6 && Math.abs(vb.h - defH) < 1e-6;
      svg.setAttribute("viewBox", atFull ? defVBStr : vb.x + " " + vb.y + " " + vb.w + " " + vb.h);
      var ratio = vb.w / defW;
      for (var i = 0; i < circles.length; i++) {
        circles[i].el.setAttribute("r", (circles[i].r * ratio).toFixed(3));
        if (circles[i].s > 0) circles[i].el.setAttribute("stroke-width", (circles[i].s * ratio).toFixed(3));
      }
      for (var j = 0; j < texts.length; j++) {
        texts[j].el.setAttribute("font-size", (texts[j].f * ratio).toFixed(3));
        if (texts[j].dy !== null) texts[j].el.setAttribute("dy", (texts[j].dy * ratio).toFixed(3));
      }
      if (img) {
        var rect = svg.getBoundingClientRect();
        if (rect.width > 0 && rect.height > 0) {
          var s = Math.min(rect.width / vb.w, rect.height / vb.h);
          var padX = (rect.width - vb.w * s) / 2;
          var padY = (rect.height - vb.h * s) / 2;
          img.style.transformOrigin = "0 0";
          img.style.transform = "translate(" + (padX - vb.x * s) + "px, " + (padY - vb.y * s) + "px) scale(" +
            (s * defW / rect.width) + ", " + (s * defH / rect.height) + ")";
        }
      }
      status.textContent = "Zoom " + (defW / vb.w).toFixed(1) + "×";
    }

    function tick(now) {
      rafId = 0;
      var dt = lastTime ? clamp((now - lastTime) / 1000, 0.001, 0.064) : 0.016;
      lastTime = now;
      var alpha = 1 - Math.exp(-dt * 14);
      cur.x += (tgt.x - cur.x) * alpha;
      cur.y += (tgt.y - cur.y) * alpha;
      cur.w += (tgt.w - cur.w) * alpha;
      cur.h += (tgt.h - cur.h) * alpha;
      if (Math.abs(tgt.w - cur.w) < 0.005 && Math.abs(tgt.x - cur.x) < 0.005 && Math.abs(tgt.y - cur.y) < 0.005) {
        cur.x = tgt.x; cur.y = tgt.y; cur.w = tgt.w; cur.h = tgt.h;
        applyView(cur);
        lastTime = 0;
        return;
      }
      applyView(cur);
      rafId = window.requestAnimationFrame(tick);
    }

    function schedule() {
      if (!rafId) {
        lastTime = 0;
        rafId = window.requestAnimationFrame(tick);
      }
    }

    function clampTargetBox(nw, nh, cxUser, cyUser) {
      var nx = cxUser - nw / 2;
      var ny = cyUser - nh / 2;
      return {
        x: clamp(nx, defX, Math.max(defX, boundW - nw)),
        y: clamp(ny, defY, Math.max(defY, boundH - nh)),
        w: nw,
        h: nh
      };
    }

    function zoomBy(factor, clientX, clientY) {
      var rect = svg.getBoundingClientRect();
      if (rect.width <= 0 || rect.height <= 0) return;
      var curScale = defW / tgt.w;
      var nextScale = clamp(curScale * factor, MIN_SCALE, MAX_SCALE);
      var nw = defW / nextScale;
      var nh = defH / nextScale;
      if (clientX === undefined || clientY === undefined) {
        tgt = clampTargetBox(nw, nh, tgt.x + tgt.w / 2, tgt.y + tgt.h / 2);
      } else {
        var cx = clientX - rect.left;
        var cy = clientY - rect.top;
        // Anchor point in map user units evaluated on the current target viewBox
        // so rapid wheel notches never accumulate anchor drift.
        var st = Math.min(rect.width / tgt.w, rect.height / tgt.h);
        var padXT = (rect.width - tgt.w * st) / 2;
        var padYT = (rect.height - tgt.h * st) / 2;
        var ux = tgt.x + (cx - padXT) / st;
        var uy = tgt.y + (cy - padYT) / st;
        var sn = Math.min(rect.width / nw, rect.height / nh);
        var padXN = (rect.width - nw * sn) / 2;
        var padYN = (rect.height - nh * sn) / 2;
        var nx = ux - (cx - padXN) / sn;
        var ny = uy - (cy - padYN) / sn;
        tgt = {
          x: clamp(nx, defX, Math.max(defX, boundW - nw)),
          y: clamp(ny, defY, Math.max(defY, boundH - nh)),
          w: nw,
          h: nh
        };
      }
      schedule();
    }

    function resetView() {
      tgt = { x: defX, y: defY, w: defW, h: defH };
      schedule();
    }

    stage.addEventListener("wheel", function (e) {
      e.preventDefault();
      var factor = clamp(Math.pow(WHEEL_BASE, -e.deltaY / 100), 0.6, 1.6);
      zoomBy(factor, e.clientX, e.clientY);
    }, { passive: false });

    btnIn.addEventListener("click", function () { zoomBy(WHEEL_BASE); });
    btnOut.addEventListener("click", function () { zoomBy(1 / WHEEL_BASE); });
    btnReset.addEventListener("click", function () { resetView(); });

    // Pointer drag pan: only capture the pointer once movement exceeds 5px so
    // ordinary clicks still dispatch natively to pin <a> links.
    var drag = null;
    var suppressClick = false;

    stage.addEventListener("pointerdown", function (e) {
      if (e.button !== 0 || e.target.closest(".zm-toolbar")) return;
      drag = {
        pid: e.pointerId,
        startX: e.clientX,
        startY: e.clientY,
        vbX: cur.x,
        vbY: cur.y,
        moved: false
      };
    });

    stage.addEventListener("pointermove", function (e) {
      if (!drag || e.pointerId !== drag.pid) return;
      var dx = e.clientX - drag.startX;
      var dy = e.clientY - drag.startY;
      if (!drag.moved) {
        if (Math.sqrt(dx * dx + dy * dy) < DRAG_THRESHOLD_PX) return;
        drag.moved = true;
        drag.vbX = cur.x;
        drag.vbY = cur.y;
        try { stage.setPointerCapture(drag.pid); } catch (_) {}
        stage.classList.add("zm-dragging");
      }
      var rect = svg.getBoundingClientRect();
      var s = Math.min(rect.width / cur.w, rect.height / cur.h);
      if (s <= 0) return;
      var nx = clamp(drag.vbX - dx / s, defX, Math.max(defX, boundW - cur.w));
      var ny = clamp(drag.vbY - dy / s, defY, Math.max(defY, boundH - cur.h));
      cur.x = nx; cur.y = ny;
      tgt.x = nx; tgt.y = ny;
      applyView(cur);
    });

    function endDrag(e) {
      if (!drag || (e.pointerId !== undefined && e.pointerId !== drag.pid)) return;
      if (drag.moved) {
        suppressClick = true;
        window.setTimeout(function () { suppressClick = false; }, 60);
        try { stage.releasePointerCapture(drag.pid); } catch (_) {}
        stage.classList.remove("zm-dragging");
      }
      drag = null;
    }

    stage.addEventListener("pointerup", endDrag);
    stage.addEventListener("pointercancel", endDrag);
    stage.addEventListener("click", function (e) {
      if (suppressClick) {
        e.preventDefault();
        e.stopPropagation();
        suppressClick = false;
      }
    }, true);

    stage.addEventListener("keydown", function (e) {
      if (e.target && /^(INPUT|TEXTAREA|SELECT)$/.test(e.target.tagName)) return;
      var step = Math.min(tgt.w, tgt.h) * 0.15;
      if (e.key === "ArrowLeft") {
        e.preventDefault();
        tgt.x = clamp(tgt.x - step, defX, Math.max(defX, boundW - tgt.w));
      } else if (e.key === "ArrowRight") {
        e.preventDefault();
        tgt.x = clamp(tgt.x + step, defX, Math.max(defX, boundW - tgt.w));
      } else if (e.key === "ArrowUp") {
        e.preventDefault();
        tgt.y = clamp(tgt.y - step, defY, Math.max(defY, boundH - tgt.h));
      } else if (e.key === "ArrowDown") {
        e.preventDefault();
        tgt.y = clamp(tgt.y + step, defY, Math.max(defY, boundH - tgt.h));
      } else if (e.key === "+" || e.key === "=") {
        e.preventDefault();
        zoomBy(WHEEL_BASE);
        return;
      } else if (e.key === "-" || e.key === "_") {
        e.preventDefault();
        zoomBy(1 / WHEEL_BASE);
        return;
      } else if (e.key === "0") {
        e.preventDefault();
        resetView();
        return;
      } else {
        return;
      }
      schedule();
    });

    function resync() {
      applyView(cur);
    }
    window.addEventListener("resize", resync);

    // Deep-link pin glide: center URL-supplied pin at 3× zoom inside map bounds.
    var pinXAttr = parseFloat(stage.getAttribute("data-initial-pin-x"));
    var pinYAttr = parseFloat(stage.getAttribute("data-initial-pin-y"));
    if (isFinite(pinXAttr) && isFinite(pinYAttr) &&
        stage.getAttribute("data-initial-pin-x") !== "" && stage.getAttribute("data-initial-pin-y") !== "") {
      var gw = defW / 3, gh = defH / 3;
      tgt = clampTargetBox(gw, gh, pinXAttr, pinYAttr);
      schedule();
    } else {
      applyView(cur);
    }
  }

  function boot() {
    var stages = document.querySelectorAll("[data-map-zoom]");
    for (var i = 0; i < stages.length; i++) initStage(stages[i]);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", boot);
  } else {
    boot();
  }
})();
