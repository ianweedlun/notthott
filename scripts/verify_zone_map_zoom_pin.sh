#!/usr/bin/env bash
# verify_zone_map_zoom_pin.sh — Verify continuous cursor-anchored zoom/pan on
# /zones SVG maps (clean-room /static/zonemap.js) and SSR ?pin=x,y,Label deep links.
#
# Usage: scripts/verify_zone_map_zoom_pin.sh [BASE]
#   BASE defaults to http://127.0.0.1:8124.
# Prints PASS|FAIL <criterion> <measured> <threshold> lines; exit 0 iff all pass.
set -uo pipefail

BASE="${1:-http://127.0.0.1:8124}"
BASE="${BASE%/}"
CHROME_BIN="${CHROME_BIN:-/home/ian/.hermes/tools/chromium-1254/chrome-linux64/chrome}"

python3 - "$BASE" "$CHROME_BIN" <<'PY'
import base64
import json
import math
import os
import re
import shutil
import socket
import struct
import subprocess
import sys
import tempfile
import time
import urllib.parse
import urllib.request

BASE = sys.argv[1].rstrip("/")
CHROME = sys.argv[2]

failures = []


def report(ok, name, measured, threshold):
    status = "PASS" if ok else "FAIL"
    m = str(measured).replace("\n", " ")
    t = str(threshold).replace("\n", " ")
    print(f"{status} {name} {m} {t}", flush=True)
    if not ok:
        failures.append(name)


def get(url):
    req = urllib.request.Request(url, method="GET")
    try:
        with urllib.request.urlopen(req, timeout=15) as resp:
            return resp.status, dict(resp.headers), resp.read().decode("utf-8", "replace")
    except urllib.error.HTTPError as e:
        return e.code, dict(e.headers), e.read().decode("utf-8", "replace")


# ---- HTTP checks ----------------------------------------------------------
try:
    st, _, html = get(BASE + "/zones/40")
    m_vb = re.search(r'<svg[^>]*viewBox="([^"]+)"', html)
    vb_parts = [float(v) for v in m_vb.group(1).split()] if m_vb else [0, 0, 0, 0]
    m_a = re.search(r'<a[^>]*href="/dungeons/36"[^>]*>(.*?)</a>', html, re.S)
    m_c = re.search(r'<circle[^>]*cx="([^"]+)"[^>]*cy="([^"]+)"', m_a.group(1) if m_a else "")
    cx = float(m_c.group(1)) if m_c else -1
    cy = float(m_c.group(2)) if m_c else -1
    ok = (st == 200 and abs(vb_parts[2] - 1002) < 0.5 and abs(vb_parts[3] - 668) < 0.5
          and abs(cx - 382.76) <= 0.5 and abs(cy - 517.70) <= 0.5
          and "/static/zonemap.js" in html)
    report(ok, "http_default_map_ssr",
           f"status={st}_vb={vb_parts[2]:g}x{vb_parts[3]:g}_pin={cx:.2f},{cy:.2f}_js={'/static/zonemap.js' in html}",
           "200_vb=1002x668_pin=382.76,517.70(+-0.5)_js_ref")
except Exception as e:
    report(False, "http_default_map_ssr", f"error={type(e).__name__}:{e}", "200_ssr_map")

try:
    st, hdrs, js = get(BASE + "/static/zonemap.js")
    ct = hdrs.get("Content-Type", "")
    ok = st == 200 and "javascript" in ct and len(js.encode()) > 1500
    report(ok, "http_zonemap_js_asset",
           f"status={st}_ctype={ct.split(';')[0]}_bytes={len(js.encode())}",
           "200_javascript_ct_bytes>1500")
except Exception as e:
    report(False, "http_zonemap_js_asset", f"error={type(e).__name__}", "200_javascript")

try:
    st, _, body = get(BASE + "/zones/40?pin=38.2,77.5,Deadmines")
    circles = re.findall(r'<circle[^>]*>', body)
    up_circle = [c for c in circles if 'data-x-pct="38.2"' in c]
    cx_u = float(re.search(r'cx="([^"]+)"', up_circle[0]).group(1)) if up_circle else -1
    cy_u = float(re.search(r'cy="([^"]+)"', up_circle[0]).group(1)) if up_circle else -1
    ok = (st == 200 and body.count('class="url-pin"') == 1 and len(up_circle) == 1
          and abs(cx_u - 382.764) <= 0.5 and abs(cy_u - 517.7) <= 0.5
          and "Deadmines" in body and "Shared URL pin:" in body and "not a database record" in body)
    report(ok, "http_url_pin_valid",
           f"status={st}_gcount={body.count('class=' + chr(34) + 'url-pin' + chr(34))}_pos={cx_u:.2f},{cy_u:.2f}_caption={'Shared URL pin:' in body and 'not a database record' in body}",
           "200_1_marker_pos~382.76,517.70_caption")
except Exception as e:
    report(False, "http_url_pin_valid", f"error={type(e).__name__}", "200_1_marker_caption")

try:
    st, _, body = get(BASE + "/zones/40?pin=50,50,%3Cscript%3Ewindow.__xss=1%3C/script%3E")
    raw = "<script>window.__xss" in body or "<script>window.__xss" in body.lower()
    ok = st == 200 and not raw and "&lt;script&gt;" in body and body.count('class="url-pin"') == 1
    report(ok, "http_url_pin_xss_escaped",
           f"status={st}_raw_script={raw}_escaped={'&lt;script&gt;' in body}_marker={body.count('class=' + chr(34) + 'url-pin' + chr(34))}",
           "200_no_raw_script_escaped_lt_gt")
except Exception as e:
    report(False, "http_url_pin_xss_escaped", f"error={type(e).__name__}", "200_escaped")

for label, q in [("http_url_pin_invalid_range", "pin=300,10,bad"), ("http_url_pin_invalid_text", "pin=abc,50,x")]:
    try:
        st, _, body = get(BASE + "/zones/40?" + q)
        n_mark = body.count('class="url-pin"')
        ok = st == 200 and n_mark == 0 and "Invalid pin parameter" in body
        report(ok, label, f"status={st}_markers={n_mark}_note={'Invalid pin parameter' in body}",
               "200_markers=0_invalid_note")
    except Exception as e:
        report(False, label, f"error={type(e).__name__}", "200_markers=0")


# ---- Minimal RFC 6455 client for CDP (stdlib only) ------------------------
class WSClient:
    def __init__(self, ws_url):
        u = urllib.parse.urlparse(ws_url)
        self.sock = socket.create_connection((u.hostname, u.port), timeout=30)
        key = base64.b64encode(os.urandom(16)).decode()
        path = u.path or "/"
        req = (f"GET {path} HTTP/1.1\r\nHost: {u.hostname}:{u.port}\r\n"
               f"Upgrade: websocket\r\nConnection: Upgrade\r\n"
               f"Sec-WebSocket-Key: {key}\r\nSec-WebSocket-Version: 13\r\n\r\n")
        self.sock.sendall(req.encode())
        buf = b""
        while b"\r\n\r\n" not in buf:
            chunk = self.sock.recv(4096)
            if not chunk:
                raise RuntimeError("ws handshake closed")
            buf += chunk
        head, self.rest = buf.split(b"\r\n\r\n", 1)
        if b"101" not in head.split(b"\r\n")[0]:
            raise RuntimeError(f"ws handshake status: {head!r}")
        self._next_id = 0
        self.exceptions = []

    def _read_exact(self, n):
        while len(self.rest) < n:
            chunk = self.sock.recv(65536)
            if not chunk:
                raise RuntimeError("ws connection closed")
            self.rest += chunk
        out, self.rest = self.rest[:n], self.rest[n:]
        return out

    def _recv_frame(self):
        payload = b""
        while True:
            b1, b2 = self._read_exact(2)
            fin = b1 & 0x80
            opcode = b1 & 0x0F
            masked = b2 & 0x80
            length = b2 & 0x7F
            if length == 126:
                (length,) = struct.unpack("!H", self._read_exact(2))
            elif length == 127:
                (length,) = struct.unpack("!Q", self._read_exact(8))
            mask = self._read_exact(4) if masked else None
            data = self._read_exact(length)
            if mask:
                data = bytes(c ^ mask[i % 4] for i, c in enumerate(data))
            if opcode == 0x9:
                self._send_frame(data, 0xA)
                continue
            if opcode == 0x8:
                raise RuntimeError("ws close frame")
            payload += data
            if fin:
                return payload

    def _send_frame(self, payload, opcode=0x1):
        header = bytes([0x80 | opcode])
        n = len(payload)
        if n < 126:
            header += bytes([0x80 | n])
        elif n < 65536:
            header += bytes([0x80 | 126]) + struct.pack("!H", n)
        else:
            header += bytes([0x80 | 127]) + struct.pack("!Q", n)
        mask = os.urandom(4)
        masked = bytes(c ^ mask[i % 4] for i, c in enumerate(payload))
        self.sock.sendall(header + mask + masked)

    def _note_event(self, msg):
        if msg.get("method") == "Runtime.exceptionThrown":
            self.exceptions.append(msg["params"].get("exceptionDetails", {}).get("text", "exception"))

    def call(self, method, params=None):
        self._next_id += 1
        mid = self._next_id
        self._send_frame(json.dumps({"id": mid, "method": method, "params": params or {}}).encode())
        while True:
            msg = json.loads(self._recv_frame().decode("utf-8"))
            if msg.get("id") == mid:
                if "error" in msg:
                    raise RuntimeError(f"CDP error {method}: {msg['error']}")
                return msg.get("result", {})
            self._note_event(msg)

    def drain(self, seconds):
        deadline = time.time() + seconds
        self.sock.settimeout(0.05)
        while time.time() < deadline:
            try:
                msg = json.loads(self._recv_frame().decode("utf-8"))
                self._note_event(msg)
            except Exception:
                pass
        self.sock.settimeout(30)

    def close(self):
        try:
            self.sock.close()
        except Exception:
            pass


if not (os.path.isfile(CHROME) and os.access(CHROME, os.X_OK)):
    report(False, "chromium_available", f"missing={CHROME}", "executable_chromium")
else:
    report(True, "chromium_available", "present", "executable_chromium")
    udd = tempfile.mkdtemp(prefix="zm-cdp-")
    s = socket.socket()
    s.bind(("127.0.0.1", 0))
    port = s.getsockname()[1]
    s.close()
    logpath = os.path.join(udd, "chrome.log")
    logf = open(logpath, "wb")
    proc = None
    ws = None
    try:
        proc = subprocess.Popen([
            CHROME, "--headless=new", "--no-sandbox", "--disable-gpu",
            "--disable-dev-shm-usage", f"--remote-debugging-port={port}",
            f"--user-data-dir={udd}", "--window-size=1440,900", "about:blank",
        ], stdout=subprocess.DEVNULL, stderr=logf)

        page_ws = None
        deadline = time.time() + 25
        while time.time() < deadline:
            try:
                with urllib.request.urlopen(f"http://127.0.0.1:{port}/json/list", timeout=2) as resp:
                    targets = json.loads(resp.read().decode())
                page = next((t for t in targets if t.get("type") == "page"), None)
                if page and page.get("webSocketDebuggerUrl"):
                    page_ws = page["webSocketDebuggerUrl"]
                    break
            except Exception:
                pass
            time.sleep(0.2)

        if not page_ws:
            report(False, "chromium_cdp_ready", "timeout", "page_target_within_25s")
        else:
            report(True, "chromium_cdp_ready", "ready", "page_target_within_25s")
            ws = WSClient(page_ws)
            ws.call("Page.enable")
            ws.call("Runtime.enable")

            def evaluate(expr):
                r = ws.call("Runtime.evaluate", {"expression": expr, "returnByValue": True})
                if "exceptionDetails" in r:
                    raise RuntimeError(f"evaluate exception: {r['exceptionDetails']}")
                return r.get("result", {}).get("value")

            def visit(route, w, h, need_toolbar=True):
                ws.call("Emulation.setDeviceMetricsOverride",
                        {"width": w, "height": h, "deviceScaleFactor": 1, "mobile": False})
                ws.call("Page.navigate", {"url": BASE + route})
                deadline2 = time.time() + 20
                while time.time() < deadline2:
                    time.sleep(0.1)
                    st = evaluate("document.readyState")
                    cond = "!!document.querySelector('figure.zone-map svg')"
                    if need_toolbar:
                        cond += " && !!document.querySelector('.zm-toolbar button[aria-label=\"Zoom in\"]')"
                    if st == "complete" and evaluate(cond):
                        return True
                return False

            def vb_state():
                return evaluate(r"""
(() => {
  const svg = document.querySelector('figure.zone-map svg');
  const p = svg.getAttribute('viewBox').split(/[\s,]+/).map(Number);
  const c = svg.querySelector('a.zone-pin circle');
  const cr = c ? c.getBoundingClientRect() : null;
  return {x: p[0], y: p[1], w: p[2], h: p[3], pinDiam: cr ? cr.width : 0,
          pinHref: !!svg.querySelector('a.zone-pin[href="/dungeons/36"]')};
})()""")
            def user_to_screen(ux, uy):
                return evaluate(f"""
(() => {{
  const svg = document.querySelector('figure.zone-map svg');
  const r = svg.getBoundingClientRect();
  const p = svg.getAttribute('viewBox').split(/[\\s,]+/).map(Number);
  const s = Math.min(r.width / p[2], r.height / p[3]);
  const padX = (r.width - p[2] * s) / 2;
  const padY = (r.height - p[3] * s) / 2;
  return {{x: r.left + padX + ({ux} - p[0]) * s, y: r.top + padY + ({uy} - p[1]) * s,
          rectW: r.width, vw: window.innerWidth, vh: window.innerHeight}};
}})()""")

            # 1. Wheel zoom cursor anchor at (382.76, 517.70).
            ok_nav = visit("/zones/40", 1440, 900)
            vb0 = vb_state() if ok_nav else {"w": 0, "pinDiam": 0}
            anchor = user_to_screen(382.76, 517.70) if ok_nav else {"x": 0, "y": 0}
            if anchor.get("y", 0) > 820 or anchor.get("y", 0) < 40:
                evaluate("document.querySelector('figure.zone-map').scrollIntoView({block:'center'})")
                anchor = user_to_screen(382.76, 517.70)
            sx, sy = anchor["x"], anchor["y"]
            ws.call("Input.dispatchMouseEvent", {
                "type": "mouseWheel", "x": sx, "y": sy, "deltaX": 0, "deltaY": -100})
            ws.drain(0.5)
            vb1 = vb_state()
            proj1 = user_to_screen(382.76, 517.70)
            err_px = math.hypot(proj1["x"] - sx, proj1["y"] - sy)
            exp_w1 = vb0["w"] / 1.25
            report(abs(vb1["w"] - exp_w1) <= 0.02 * exp_w1 and err_px < 4.0,
                   "cdp_wheel1_scale_and_anchor",
                   f"vbw={vb1['w']:.2f}_exp={exp_w1:.2f}_anchor_err_px={err_px:.3f}",
                   "vbw_within_2pct_anchor_err<4px")

            # 4 more notches -> total 5 notches -> 1.25^5 = 3.0517578x
            for _ in range(4):
                ws.call("Input.dispatchMouseEvent", {
                    "type": "mouseWheel", "x": sx, "y": sy, "deltaX": 0, "deltaY": -100})
            ws.drain(0.55)
            vb5 = vb_state()
            scale5 = 1002.0 / vb5["w"] if vb5["w"] else 0
            exp5 = 1.25 ** 5
            report(abs(scale5 - exp5) <= 0.02 * exp5 and len(ws.exceptions) == 0,
                   "cdp_5notch_scale_and_exceptions",
                   f"scale={scale5:.4f}_exp={exp5:.4f}_exceptions={len(ws.exceptions)}",
                   "scale~3.0518(+-2%)_exceptions=0")

            # Constant-screen-size pins at exact 4x zoom via one wheel event.
            factor_needed = 4.0 / scale5
            dy_4x = -100.0 * math.log(factor_needed) / math.log(1.25)
            ws.call("Input.dispatchMouseEvent", {
                "type": "mouseWheel", "x": sx, "y": sy, "deltaX": 0, "deltaY": dy_4x})
            ws.drain(0.5)
            vb4x = vb_state()
            diam_ratio = (vb4x["pinDiam"] / vb0["pinDiam"]) if vb0["pinDiam"] else 0
            report(abs(diam_ratio - 1.0) < 0.30 and 3.8 <= (1002.0 / vb4x["w"]) <= 4.2,
                   "cdp_constant_pin_diameter_4x",
                   f"scale={1002.0 / vb4x['w']:.2f}_diam_ratio={diam_ratio:.3f}",
                   "scale~4_diam_ratio_in[0.7,1.3]")

            # 2. Drag pan from zoomed state -> viewBox x/y change and stay in bounds.
            before_drag = vb_state()
            r = evaluate("(() => { const r = document.querySelector('figure.zone-map svg').getBoundingClientRect(); return {x: r.left + r.width/2, y: r.top + r.height/2}; })()")
            ws.call("Input.dispatchMouseEvent", {"type": "mousePressed", "x": r["x"], "y": r["y"], "button": "left", "clickCount": 1})
            for i in range(1, 5):
                ws.call("Input.dispatchMouseEvent", {"type": "mouseMoved", "x": r["x"] + 80 * i / 4, "y": r["y"] + 40 * i / 4, "button": "left"})
            ws.call("Input.dispatchMouseEvent", {"type": "mouseReleased", "x": r["x"] + 80, "y": r["y"] + 40, "button": "left", "clickCount": 1})
            ws.drain(0.2)
            after_drag = vb_state()
            moved = (abs(after_drag["x"] - before_drag["x"]) > 0.5 or abs(after_drag["y"] - before_drag["y"]) > 0.5)
            in_bounds = (0 <= after_drag["x"] <= 1002 - after_drag["w"] + 0.01 and
                         0 <= after_drag["y"] <= 668 - after_drag["h"] + 0.01)
            report(moved and in_bounds, "cdp_drag_pan_clamped",
                   f"dx={after_drag['x'] - before_drag['x']:.2f}_dy={after_drag['y'] - before_drag['y']:.2f}_bounds={in_bounds}",
                   "viewBox_xy_changed_and_within_bounds")

            # Reset map button -> full extent.
            evaluate('document.querySelector("button[aria-label=\'Reset map\']").click()')
            ws.drain(0.5)
            vbr = vb_state()
            reset_ok = abs(vbr["w"] - 1002) < 1 and abs(vbr["x"]) < 1 and abs(vbr["y"]) < 1
            report(reset_ok and vbr["pinHref"], "cdp_reset_map_full_extent",
                   f"vb={vbr['x']:.2f},{vbr['y']:.2f},{vbr['w']:.2f}_pin_href={vbr['pinHref']}",
                   "vb~0,0,1002_pin_href_intact")

            # 3. URL pin deep link JS glide + XSS URL in browser.
            ok_pin_nav = visit("/zones/40?pin=38.2,77.5,Deadmines%20Entrance", 1440, 900)
            ws.drain(0.8)
            pin_js = evaluate(r"""
(() => {
  const svg = document.querySelector('figure.zone-map svg');
  const p = svg.getAttribute('viewBox').split(/[\s,]+/).map(Number);
  return {hasPin: !!document.querySelector('g.url-pin'), cx: p[0] + p[2]/2, cy: p[1] + p[3]/2, w: p[2]};
})()""") if ok_pin_nav else {"hasPin": False, "cx": 0, "cy": 0, "w": 99999}
            pin_err = math.hypot(pin_js["cx"] - 0.382 * 1002, pin_js["cy"] - 0.775 * 668)
            pin_ok = pin_js["hasPin"] and pin_js["w"] < 1002 and pin_err < max(15, 0.03 * 1002)
            report(pin_ok, "cdp_url_pin_initial_glide",
                   f"hasPin={pin_js['hasPin']}_center={pin_js['cx']:.2f},{pin_js['cy']:.2f}_target=382.76,517.70_err={pin_err:.2f}_w={pin_js['w']:.1f}",
                   f"center_within_{max(15, 0.03*1002):.1f}_units_and_w<1002")

            ok_xss_nav = visit("/zones/40?pin=50,50,%3Cscript%3Ewindow.__xss=1%3C/script%3E", 1440, 900)
            xss_state = evaluate("({xss: typeof window.__xss, hasPin: !!document.querySelector('g.url-pin'), scripts: document.querySelectorAll('g.url-pin script').length})") if ok_xss_nav else {"xss": "nav_fail"}
            report(ok_xss_nav and xss_state["xss"] == "undefined" and xss_state["hasPin"] and xss_state["scripts"] == 0 and len(ws.exceptions) == 0,
                   "cdp_xss_url_safe",
                   f"window.__xss={xss_state['xss']}_hasPin={xss_state.get('hasPin')}_nestedScripts={xss_state.get('scripts')}_exceptions={len(ws.exceptions)}",
                   "window.__xss_undefined_marker_present_exceptions=0")

            # 4. Viewport overflow checks at 390x844 and 1440x900 (plain + pin).
            for vw, vh in [(390, 844), (1440, 900)]:
                for tag, route in [("plain", "/zones/40"), ("pin", "/zones/40?pin=38.2,77.5,Deadmines%20Entrance")]:
                    visit(route, vw, vh, need_toolbar=True)
                    ws.drain(0.3)
                    ov = evaluate("({sw: document.documentElement.scrollWidth, iw: window.innerWidth, mw: document.querySelector('figure.zone-map svg').getBoundingClientRect().width})")
                    ok_ov = ov["sw"] <= ov["iw"] + 2 and ov["mw"] <= ov["iw"] + 2
                    report(ok_ov, f"cdp_overflow_{vw}_{tag}",
                           f"scrollWidth={ov['sw']}_innerWidth={ov['iw']}_mapW={ov['mw']:.1f}",
                           "scrollWidth<=innerWidth+2")

            if len(ws.exceptions) > 0:
                report(False, "cdp_no_uncaught_exceptions", len(ws.exceptions), 0)
    except Exception as e:
        report(False, "cdp_execution", f"error={type(e).__name__}:{str(e)[:120]}", "no_exception")
    finally:
        if ws:
            ws.close()
        if proc:
            proc.terminate()
            try:
                proc.wait(timeout=8)
            except Exception:
                proc.kill()
                try:
                    proc.wait(timeout=5)
                except Exception:
                    pass
        logf.close()
        shutil.rmtree(udd, ignore_errors=True)

if failures:
    print(f"RESULT FAIL ({len(failures)} failed: {', '.join(failures)})", flush=True)
    sys.exit(1)
print("RESULT PASS", flush=True)
sys.exit(0)
PY
