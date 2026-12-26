#!/usr/bin/env bash
# verify_layerindex_mobile_tables.sh — QA-61 #294 (/vendors and /trainers 390px
# horizontal page overflow) verification against a running HTTP server.
# Checks inline scroll wrapper HTML plus real headless-Chromium computed layout
# over CDP at 390x844 (and desktop sanity at 1440x900).
# Usage: scripts/verify_layerindex_mobile_tables.sh http://127.0.0.1:<port>
#    or  BASE=http://127.0.0.1:<port> scripts/verify_layerindex_mobile_tables.sh
set -euo pipefail

BASE="${BASE:-${1:-http://127.0.0.1:8123}}"
CHROME_BIN="${CHROME_BIN:-/home/ian/.hermes/tools/chromium-1254/chrome-linux64/chrome}"
export BASE CHROME_BIN

python3 - <<'PY'
import base64
import json
import os
import re
import shutil
import socket
import struct
import subprocess
import sys
import time
import urllib.parse
import urllib.request
from html.parser import HTMLParser

BASE = os.environ["BASE"].rstrip("/")
CHROME = os.environ["CHROME_BIN"]
failures = []


def report(ok, criterion, measured, threshold):
    status = "PASS" if ok else "FAIL"
    print(f"{status} {criterion} {measured} {threshold}", flush=True)
    if not ok:
        failures.append(criterion)


class WrapParser(HTMLParser):
    def __init__(self):
        super().__init__()
        self.wraps = []
        self.titles = []
        self._in_title = False

    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        if tag == "div" and "sources-tablewrap" in a.get("class", "").split():
            self.wraps.append(a)
        if tag == "title":
            self._in_title = True
            self.titles.append("")

    def handle_data(self, data):
        if self._in_title and self.titles:
            self.titles[-1] += data

    def handle_endtag(self, tag):
        if tag == "title":
            self._in_title = False


def fetch(path, hx=False):
    headers = {"User-Agent": "verify-layerindex-mobile/1.0"}
    if hx:
        headers["HX-Request"] = "true"
    req = urllib.request.Request(BASE + path, headers=headers)
    try:
        with urllib.request.urlopen(req, timeout=30) as resp:
            return resp.status, resp.read().decode("utf-8")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8")


# 1. HTML checks (static + HX fragment)
for route in ("/vendors", "/trainers"):
    tag = route.strip("/")
    for hx in (False, True):
        suffix = "_hx" if hx else ""
        try:
            st, html = fetch(route, hx=hx)
        except Exception as e:
            report(False, f"html_wrap_{tag}{suffix}", f"error={type(e).__name__}", "http_200")
            continue
        p = WrapParser()
        p.feed(html)
        if st != 200 or not p.wraps:
            report(False, f"html_wrap_{tag}{suffix}", f"status={st}_wraps={len(p.wraps)}", "status=200_wraps>=1")
            continue
        styles = [(w.get("style") or "").replace(" ", "").lower() for w in p.wraps]
        ok = all("overflow-x:auto" in s and "max-width:100%" in s for s in styles)
        report(ok, f"html_wrap_{tag}{suffix}",
               f"status={st}_count={len(p.wraps)}_overflow_x_auto={sum('overflow-x:auto' in s for s in styles)}",
               "status=200_all_overflow-x:auto")

for route, want_title in (("/vendors?page=999", "Vendors — Notthott"), ("/trainers?page=999", "Trainers — Notthott")):
    tag = route.split("?")[0].strip("/")
    try:
        st, html = fetch(route)
        p = WrapParser()
        p.feed(html)
        got = (p.titles[0].strip() if p.titles else "")
        report(st == 404 and got == want_title, f"oor_title_{tag}",
               f"status={st}_title={got.replace(' ', '_')}", f"status=404_title={want_title.replace(' ', '_')}")
    except Exception as e:
        report(False, f"oor_title_{tag}", f"error={type(e).__name__}", "status=404")


# 2. Minimal RFC 6455 client for CDP (stdlib only)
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
            if opcode == 0x9:  # ping -> pong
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

    def close(self):
        try:
            self.sock.close()
        except Exception:
            pass


MEASURE_JS = r"""
(() => {
  const doc = document.documentElement;
  const wrap = document.querySelector('.sources-tablewrap');
  const base = {scrollWidth: doc.scrollWidth, innerWidth: window.innerWidth, clientWidth: doc.clientWidth, hasWrap: !!wrap};
  if (!wrap) return base;
  const ox = getComputedStyle(wrap).overflowX;
  wrap.scrollLeft = wrap.scrollWidth;
  const ths = wrap.querySelectorAll('thead th');
  const last = ths.length ? ths[ths.length - 1] : null;
  const r = last ? last.getBoundingClientRect() : null;
  const table = wrap.querySelector('table');
  return Object.assign(base, {
    overflowX: ox,
    wrapScrollWidth: wrap.scrollWidth,
    wrapClientWidth: wrap.clientWidth,
    scrollLeft: wrap.scrollLeft,
    lastHeaderRight: r ? Math.round(r.right * 100) / 100 : null,
    tableWidth: table ? Math.round(table.getBoundingClientRect().width) : null
  });
})()
"""

if not (os.path.isfile(CHROME) and os.access(CHROME, os.X_OK)):
    report(False, "chromium_available", "missing=" + CHROME.replace(" ", "_"), "executable_chromium")
else:
    report(True, "chromium_available", "present", "executable_chromium")
    udd = f"/tmp/chrome-w2b-{os.getpid()}"
    shutil.rmtree(udd, ignore_errors=True)
    s = socket.socket()
    s.bind(("127.0.0.1", 0))
    port = s.getsockname()[1]
    s.close()
    logpath = f"{udd}.chrome.log"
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

            def visit(route, w, h, tag):
                ws.call("Emulation.setDeviceMetricsOverride",
                        {"width": w, "height": h, "deviceScaleFactor": 1, "mobile": False})
                ws.call("Page.navigate", {"url": BASE + route})
                deadline2 = time.time() + 20
                val = None
                while time.time() < deadline2:
                    time.sleep(0.15)
                    st = ws.call("Runtime.evaluate", {"expression": "document.readyState", "returnByValue": True})
                    if st.get("result", {}).get("value") == "complete":
                        time.sleep(0.25)
                        res = ws.call("Runtime.evaluate", {"expression": MEASURE_JS, "returnByValue": True})
                        val = res.get("result", {}).get("value")
                        break
                if not val or not val.get("hasWrap"):
                    report(False, f"cdp_wrap_{tag}", f"measured={val}", "sources-tablewrap_present")
                    return
                if w == 390:
                    ok1 = val["scrollWidth"] <= val["innerWidth"] + 2
                    report(ok1, f"doc_scrollwidth_{tag}",
                           f"scrollWidth={val['scrollWidth']}_innerWidth={val['innerWidth']}_clientWidth={val['clientWidth']}",
                           f"scrollWidth<={val['innerWidth'] + 2}")
                    ox = val.get("overflowX")
                    report(ox in ("auto", "scroll"), f"wrap_overflowx_{tag}", f"overflowX={ox}", "auto|scroll")
                    lr = val.get("lastHeaderRight")
                    ok3 = lr is not None and lr <= val["innerWidth"]
                    report(ok3, f"last_col_reachable_{tag}",
                           f"lastHeaderRight={lr}_innerWidth={val['innerWidth']}_wrapScroll={val['wrapScrollWidth']}_wrapClient={val['wrapClientWidth']}",
                           f"lastHeaderRight<={val['innerWidth']}")
                else:
                    lr = val.get("lastHeaderRight")
                    ok = val["scrollWidth"] <= val["innerWidth"] and lr is not None and lr <= val["innerWidth"] and (val.get("tableWidth") or 0) > 0
                    report(ok, f"desktop_layout_{tag}",
                           f"scrollWidth={val['scrollWidth']}_innerWidth={val['innerWidth']}_tableWidth={val.get('tableWidth')}_lastHeaderRight={lr}",
                           f"scrollWidth<={val['innerWidth']}_lastHeaderRight<={val['innerWidth']}")

            for route, label in (("/vendors", "vendors"), ("/trainers", "trainers"),
                                 ("/vendors?q=Godric", "vendors_q_Godric"),
                                 ("/trainers?tier=cjber", "trainers_tier_cjber")):
                visit(route, 390, 844, f"{label}_390x844")
            for route, label in (("/vendors", "vendors"), ("/trainers", "trainers")):
                visit(route, 1440, 900, f"{label}_1440x900")
    except Exception as e:
        report(False, "cdp_execution", f"error={type(e).__name__}:{str(e)[:80]}", "no_exception")
    finally:
        if ws is not None:
            ws.close()
        if proc is not None:
            proc.terminate()
            try:
                proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait(timeout=5)
        logf.close()
        shutil.rmtree(udd, ignore_errors=True)
        try:
            os.remove(logpath)
        except OSError:
            pass

if failures:
    print(f"RESULT FAIL failed={len(failures)}")
    sys.exit(1)
print("RESULT PASS")
PY
