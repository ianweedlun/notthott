#!/usr/bin/env bash
# Verify #287 (touch first tap shows tooltip without navigating; second tap follows
# the link; mouse hover / keyboard focus / Escape / Enter stay intact) and #288
# (/embed five-kinds table uses per-kind live-verified example IDs).
#
# Serves the real Go embed.Routes() handler on spare port B and a foreign-origin
# page on port A, then drives headless Chromium via CDP with touch emulation and
# cross-origin CORS. Also builds pre-fix BASE_SHA (default origin/main) and proves
# the first-tap CDP check FAILS on the base binary (live sabotage control).
#
# Env overrides: BASE_SHA (default origin/main), SKIP_SABOTAGE=1, API_BASE, CHROMIUM_BIN.
set -euo pipefail

REPO_ROOT="$(git rev-parse --show-toplevel)"
BASE_SHA="${BASE_SHA:-origin/main}"
API_BASE="${API_BASE:-https://notthott.weedlun.me}"
SKIP_SABOTAGE="${SKIP_SABOTAGE:-0}"
CHROMIUM_BIN="${CHROMIUM_BIN:-$(command -v chromium 2>/dev/null || true)}"
if [[ -z "$CHROMIUM_BIN" && -x /snap/bin/chromium ]]; then
  CHROMIUM_BIN=/snap/bin/chromium
fi
if [[ -z "$CHROMIUM_BIN" ]]; then
  echo "FAIL: chromium binary not found (set CHROMIUM_BIN)" >&2
  exit 1
fi

TMP_WORK="$(mktemp -d "${TMPDIR:-/tmp}/verify-embed-touch.XXXXXX")"
CAND_GO_DIR=""
BASE_WT=""
cleanup() {
  if [[ -n "$CAND_GO_DIR" ]]; then rm -rf "$CAND_GO_DIR"; fi
  if [[ -n "$BASE_WT" ]]; then
    git -C "$REPO_ROOT" worktree remove --force "$BASE_WT" >/dev/null 2>&1 || rm -rf "$BASE_WT"
  fi
  rm -rf "$TMP_WORK"
}
trap cleanup EXIT

cat > "$TMP_WORK/srv.go" <<'GOEOF_SRV'
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/embed"
)

func main() {
	bPort := flag.Int("bport", 0, "script/API port B")
	aPort := flag.Int("aport", 0, "foreign page port A")
	itemJSONPath := flag.String("itemjson", "", "item 19019 API JSON file")
	flag.Parse()

	itemJSON, err := os.ReadFile(*itemJSONPath)
	if err != nil {
		log.Fatal(err)
	}

	bOrigin := fmt.Sprintf("http://127.0.0.1:%d", *bPort)
	embedHandler := platform.NewRouterWithPinger(nil, nil, embed.Routes())

	muxB := http.NewServeMux()
	muxB.HandleFunc("/api/v1/items/19019", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		_, _ = w.Write(itemJSON)
	})
	muxB.HandleFunc("/items/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		_, _ = fmt.Fprintf(w, "<!doctype html><html><body><h1>LANDED %s</h1></body></html>", r.URL.Path)
	})
	muxB.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		embedHandler.ServeHTTP(w, r)
	})
	hB := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		muxB.ServeHTTP(w, r)
	})

	muxA := http.NewServeMux()
	muxA.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		page := fmt.Sprintf(`<!doctype html><html><head><meta charset="utf-8"><title>Foreign embed test</title></head>
<body style="margin:0;font-family:sans-serif">
<div style="height:40px">Foreign origin harness (port A)</div>
<a id="static-a" data-notthott="item:19019" href="%s/items/19019" style="display:inline-block;padding:12px">Static item link</a>
<div style="height:120px"></div>
<a id="kb-a" data-notthott="item:19019" href="%s/items/keyboard" style="display:inline-block;padding:12px">Keyboard item link</a>
<div id="sandbox" style="margin-top:30px;height:150px"></div>
<script src="%s/embed/tooltips.js"></script>
<script>
window.__evlog = [];
document.addEventListener('click', function(ev) {
  window.__evlog.push({type: ev.type, detail: ev.detail, defaultPrevented: ev.defaultPrevented});
}, false);
window.makeAnchor = function(id, href) {
  var sb = document.getElementById('sandbox');
  sb.textContent = '';
  var a = document.createElement('a');
  a.id = id; a.setAttribute('data-notthott', 'item:19019'); a.href = href || '%s/items/19019';
  a.style.display = 'inline-block'; a.style.padding = '14px'; a.textContent = 'Fresh anchor ' + id;
  sb.appendChild(a);
  return {x: a.getBoundingClientRect().left + a.offsetWidth/2, y: a.getBoundingClientRect().top + a.offsetHeight/2};
};
</script>
<script src="%s/embed/tooltips.js"></script>
</body></html>`, bOrigin, bOrigin, bOrigin, bOrigin)
		_, _ = w.Write([]byte(page))
	})

	srvB := &http.Server{Addr: fmt.Sprintf("127.0.0.1:%d", *bPort), Handler: hB}
	srvA := &http.Server{Addr: fmt.Sprintf("127.0.0.1:%d", *aPort), Handler: muxA}
	go func() {
		if err := srvB.ListenAndServe(); err != nil {
			log.Fatal(err)
		}
	}()
	log.Printf("listening B=%s A=%d", bOrigin, *aPort)
	if err := srvA.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
GOEOF_SRV

cat > "$TMP_WORK/cdp_touch.py" <<'PYEOF_CDP'
#!/usr/bin/env python3
"""CDP touch-emulation verification for #287 against a running Go embed server pair.

Usage: cdp_touch.py <b_port> <a_port> <cdp_port> <chrome_profile_dir> <chromium_bin>
Exits 0 iff every #287 behavior check passes. Prints one PASS/FAIL line per check.
"""
import asyncio
import atexit
import json
import sys
import urllib.request

import websockets

B_PORT, A_PORT, CDP_PORT, PROFILE, CHROME_BIN = sys.argv[1:6]
A_URL = f"http://127.0.0.1:{A_PORT}/"
ITEM_LANDING = f"http://127.0.0.1:{B_PORT}/items/19019"

import subprocess

proc = subprocess.Popen(
    [
        CHROME_BIN,
        "--headless=new",
        "--no-sandbox",
        "--disable-gpu",
        "--disable-dev-shm-usage",
        f"--remote-debugging-port={CDP_PORT}",
        f"--user-data-dir={PROFILE}",
        "--window-size=390,844",
        "about:blank",
    ],
    stdout=subprocess.DEVNULL,
    stderr=subprocess.DEVNULL,
)


def cleanup(*_):
    try:
        proc.terminate()
        proc.wait(timeout=5)
    except Exception:
        proc.kill()


atexit.register(cleanup)


async def main():
    ws_url = None
    for _ in range(100):
        try:
            with urllib.request.urlopen(f"http://127.0.0.1:{CDP_PORT}/json/list", timeout=1) as r:
                targets = json.loads(r.read().decode())
            pages = [t for t in targets if t.get("type") == "page"]
            if pages:
                ws_url = pages[0]["webSocketDebuggerUrl"]
                break
        except Exception:
            pass
        await asyncio.sleep(0.1)
    if not ws_url:
        raise RuntimeError("chrome CDP endpoint never became ready")

    async with websockets.connect(ws_url, max_size=None) as ws:
        seq = 0

        async def cmd(method, **params):
            nonlocal seq
            seq += 1
            cid = seq
            await ws.send(json.dumps({"id": cid, "method": method, "params": params}))
            while True:
                msg = json.loads(await ws.recv())
                if msg.get("id") == cid:
                    if "error" in msg:
                        raise RuntimeError(f"CDP {method} error: {msg['error']}")
                    return msg.get("result", {})

        async def ev(expr):
            r = await cmd("Runtime.evaluate", expression=expr, returnByValue=True, awaitPromise=True)
            if "exceptionDetails" in r:
                raise RuntimeError(f"JS exception for {expr}: {r['exceptionDetails']}")
            return r.get("result", {}).get("value")

        async def open_foreign():
            await cmd("Page.navigate", url=A_URL)
            for _ in range(60):
                ready = await ev(
                    f"location.href === {json.dumps(A_URL)} && typeof window.makeAnchor === 'function' && !!document.getElementById('notthott-tip')"
                )
                if ready:
                    await asyncio.sleep(0.2)
                    return
                await asyncio.sleep(0.1)
            raise RuntimeError("foreign page did not load with cross-origin tooltips.js")

        async def center(sel):
            return await ev(
                f"(() => {{ const a = document.querySelector({json.dumps(sel)}); const r = a.getBoundingClientRect(); return {{x: r.left + r.width/2, y: r.top + r.height/2}}; }})()"
            )

        async def tap(x, y):
            # Genuine touch contact: pointerType === 'touch' plus touchstart/touchend,
            # so the browser's own compatibility mouse/focus/click pipeline runs.
            await cmd("Input.dispatchTouchEvent", type="touchStart", touchPoints=[{"x": x, "y": y}])
            await asyncio.sleep(0.06)
            await cmd("Input.dispatchTouchEvent", type="touchEnd", touchPoints=[])

        async def tip_state():
            return await ev(
                "(() => { const t = document.getElementById('notthott-tip'); const n = t ? t.querySelector('.nt-name') : null; return {exists: !!t, visible: t ? !t.hidden : false, name: n ? n.textContent : '', url: location.href}; })()"
            )

        async def wait_url_change(from_url):
            for _ in range(50):
                try:
                    cur = await ev("location.href")
                    if cur != from_url:
                        return cur
                except Exception:
                    # Execution context torn down mid-navigation; poll again.
                    pass
                await asyncio.sleep(0.1)
            try:
                return await ev("location.href")
            except Exception as e:
                return f"<unavailable: {e}>"

        failures = []

        def check(name, ok, detail):
            if not ok:
                failures.append(name)
            print(f"{'PASS' if ok else 'FAIL'} {name}: {json.dumps(detail, ensure_ascii=False)}", flush=True)

        await cmd("Page.enable")
        await cmd("Runtime.enable")
        await cmd("Emulation.setDeviceMetricsOverride", width=390, height=844, deviceScaleFactor=2, mobile=True)
        await cmd("Emulation.setTouchEmulationEnabled", enabled=True, maxTouchPoints=5)
        await open_foreign()

        script_src = await ev("document.querySelector('script[src*=\"tooltips.js\"]').src")
        foreign_origin_ok = script_src == f"http://127.0.0.1:{B_PORT}/embed/tooltips.js" and script_src != A_URL
        coarse = await ev("matchMedia('(pointer: coarse)').matches")
        check("touch emulation coarse + cross-origin script", coarse is True and foreign_origin_ok, {"pointerCoarse": coarse, "pageOrigin": A_URL, "scriptSrc": script_src})

        # First tap on two distinct fresh anchors on fresh page loads (100% reproducible, no navigation).
        for i in (1, 2):
            await open_foreign()
            await ev(f"makeAnchor('fresh{i}', {json.dumps(ITEM_LANDING)})")
            pos = await center(f"#fresh{i}")
            url_before = await ev("location.href")
            await ev("window.__evlog = []")
            await tap(pos["x"], pos["y"])
            await asyncio.sleep(0.8)
            st = await tip_state()
            click_ev = await ev("(window.__evlog || []).filter(e => e.type === 'click').pop() || null") if st.get("url") == A_URL else None
            ok = (
                url_before == A_URL
                and st.get("url") == A_URL
                and st.get("visible") is True
                and "Thunderfury" in (st.get("name") or "")
                and click_ev is not None
                and click_ev.get("defaultPrevented") is True
            )
            check(
                f"first_tap_fresh_anchor_{i}_shows_tooltip_no_nav",
                ok,
                {"url_before": url_before, "url_after": st.get("url"), "tooltip_visible": st.get("visible"), "nt_name": st.get("name"), "click": click_ev},
            )

        # Second tap on the already-open anchor (fresh2 from run 2) must follow the link.
        has_fresh2 = await ev("!!document.getElementById('fresh2') && location.href === " + json.dumps(A_URL))
        pos2 = (await center("#fresh2")) if has_fresh2 else {"x": 0, "y": 0}
        url_before2 = await ev("location.href")
        if has_fresh2:
            await tap(pos2["x"], pos2["y"])
            after2 = await wait_url_change(url_before2)
        else:
            after2 = "<tooltip not open on fresh2 (first tap navigated)>"
        check(
            "second_tap_same_anchor_navigates_to_href",
            isinstance(after2, str) and after2.startswith(ITEM_LANDING),
            {"url_before": url_before2, "url_after": after2, "expected_href": ITEM_LANDING},
        )

        # Mouse fine-pointer hover + mouseout dismissal on a fresh page.
        await cmd("Emulation.setTouchEmulationEnabled", enabled=False, maxTouchPoints=1)
        await asyncio.sleep(1.1)
        await open_foreign()
        coarse_mouse = await ev("matchMedia('(pointer: coarse)').matches")
        mpos = await center("#static-a")
        await cmd("Input.dispatchMouseEvent", type="mouseMoved", x=mpos["x"], y=mpos["y"])
        await asyncio.sleep(0.6)
        mstate = await tip_state()
        check(
            "mouse_fine_pointer_hover_shows_tooltip",
            coarse_mouse is False and mstate.get("visible") is True and "Thunderfury" in (mstate.get("name") or ""),
            {"pointerCoarse": coarse_mouse, **mstate},
        )
        await cmd("Input.dispatchMouseEvent", type="mouseMoved", x=4, y=4)
        await asyncio.sleep(0.2)
        mout = await tip_state()
        check("mouseout_hides_tooltip", mout.get("visible") is False, {"visible_after_mouseout": mout.get("visible")})

        # Keyboard focus shows, Escape hides.
        await ev("document.getElementById('kb-a').focus()")
        await asyncio.sleep(0.4)
        fstate = await tip_state()
        check("keyboard_focus_shows_tooltip", fstate.get("visible") is True and "Thunderfury" in (fstate.get("name") or ""), fstate)
        await cmd("Input.dispatchKeyEvent", type="keyDown", key="Escape", code="Escape", windowsVirtualKeyCode=27)
        await cmd("Input.dispatchKeyEvent", type="keyUp", key="Escape", code="Escape", windowsVirtualKeyCode=27)
        await asyncio.sleep(0.2)
        estate = await tip_state()
        check("escape_hides_tooltip", estate.get("visible") is False, {"visible_after_escape": estate.get("visible")})

        # Keyboard Enter activation with coarse pointer still active: detail=0 click must navigate.
        await cmd("Emulation.setTouchEmulationEnabled", enabled=True, maxTouchPoints=5)
        await open_foreign()
        coarse_kb = await ev("matchMedia('(pointer: coarse)').matches")
        await ev("document.getElementById('kb-a').focus()")
        await asyncio.sleep(0.3)
        await ev("window.__evlog = []")
        await cmd("Input.dispatchKeyEvent", type="keyDown", key="Enter", code="Enter", text="\r", unmodifiedText="\r", windowsVirtualKeyCode=13)
        await cmd("Input.dispatchKeyEvent", type="keyUp", key="Enter", code="Enter", windowsVirtualKeyCode=13)
        kb_after = await wait_url_change(A_URL)
        check(
            "keyboard_enter_click_navigates_on_coarse_pointer",
            coarse_kb is True and isinstance(kb_after, str) and kb_after.startswith(f"http://127.0.0.1:{B_PORT}/items/keyboard"),
            {"pointerCoarse": coarse_kb, "url_after_enter": kb_after, "expected_prefix": f"http://127.0.0.1:{B_PORT}/items/keyboard"},
        )

        await open_foreign()
        await cmd("Emulation.setTouchEmulationEnabled", enabled=True, maxTouchPoints=5)
        detail0 = await ev(
            f"(() => {{ const a = document.getElementById('kb-a'); const e = new MouseEvent('click', {{bubbles: true, cancelable: true, detail: 0}}); const notPrevented = a.dispatchEvent(e); return {{detail: e.detail, defaultPrevented: !notPrevented}}; }})()"
        )
        check("synthetic_detail0_click_not_defaultPrevented", detail0.get("defaultPrevented") is False, detail0)

        print("OVERALL:", "PASS" if not failures else "FAIL " + ",".join(failures), flush=True)
        return 0 if not failures else 1


try:
    sys.exit(asyncio.run(main()))
finally:
    cleanup()
PYEOF_CDP

cat > "$TMP_WORK/run_pair.py" <<'PYEOF_RUN'
#!/usr/bin/env python3
import os, signal, socket, subprocess, sys, time, urllib.request

kind, srv_bin, cdp_py, item_json, work_dir, chromium_bin = sys.argv[1:7]

def free_port():
    s = socket.socket(); s.bind(("127.0.0.1", 0)); p = s.getsockname()[1]; s.close(); return p

b_port, a_port, cdp_port = free_port(), free_port(), free_port()
srv = subprocess.Popen(
    [srv_bin, "-bport", str(b_port), "-aport", str(a_port), "-itemjson", item_json],
    stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, start_new_session=True,
)
try:
    ready = False
    for _ in range(60):
        try:
            with urllib.request.urlopen(f"http://127.0.0.1:{b_port}/embed/tooltips.js", timeout=1) as r:
                if r.status == 200:
                    if r.headers.get("Access-Control-Allow-Origin") != "*":
                        print("FAIL tooltips.js missing Access-Control-Allow-Origin: *", flush=True)
                        sys.exit(2)
                    ready = True
                    break
        except Exception:
            time.sleep(0.1)
    if not ready:
        print("FAIL server B never served /embed/tooltips.js", flush=True)
        sys.exit(2)
    if kind == "candidate":
        with urllib.request.urlopen(f"http://127.0.0.1:{b_port}/embed", timeout=5) as r:
            html = r.read().decode("utf-8")
        for want in ['data-notthott="item:19019"', 'data-notthott="spell:21992"', 'data-notthott="quest:5"', 'data-notthott="npc:3"', 'data-notthott="object:31"']:
            if want not in html:
                print(f"FAIL /embed docs table missing {want}", flush=True)
                sys.exit(2)
            print(f"PASS docs table contains {want}", flush=True)
        for bad in ["spell:19019", "quest:19019", "npc:19019"]:
            if bad in html:
                print(f"FAIL /embed docs still contains {bad}", flush=True)
                sys.exit(2)
        print("PASS /embed docs table has no spell:19019 / quest:19019 / npc:19019", flush=True)
    rc = subprocess.run(
        [sys.executable, cdp_py, str(b_port), str(a_port), str(cdp_port), os.path.join(work_dir, f"chrome-{kind}"), chromium_bin],
        timeout=120,
    ).returncode
    sys.exit(rc)
finally:
    try:
        os.killpg(srv.pid, signal.SIGTERM)
        srv.wait(timeout=5)
    except Exception:
        try:
            os.killpg(srv.pid, signal.SIGKILL)
        except Exception:
            pass
PYEOF_RUN

curl -fsSL "$API_BASE/api/v1/items/19019" -o "$TMP_WORK/item19019.json"

# Build helper binary importing internal packages from a temporary dot-dir inside
# head/ (dot-prefixed dirs are ignored by ./... and removed immediately after build).
CAND_GO_DIR="$(mktemp -d "$REPO_ROOT/head/.verify-embed-touch.XXXXXX")"
cp "$TMP_WORK/srv.go" "$CAND_GO_DIR/main.go"
(cd "$REPO_ROOT/head" && go build -o "$TMP_WORK/srv_candidate" "./$(basename "$CAND_GO_DIR")")
rm -rf "$CAND_GO_DIR"
CAND_GO_DIR=""

python3 "$TMP_WORK/run_pair.py" candidate "$TMP_WORK/srv_candidate" "$TMP_WORK/cdp_touch.py" "$TMP_WORK/item19019.json" "$TMP_WORK" "$CHROMIUM_BIN"
echo "VERIFY_EMBED_TOUCH CANDIDATE PASS"

if [[ "$SKIP_SABOTAGE" != "1" ]]; then
  BASE_WT="$TMP_WORK/base-src"
  git -C "$REPO_ROOT" worktree add --detach "$BASE_WT" "$BASE_SHA" >/dev/null
  BASE_GO_DIR="$(mktemp -d "$BASE_WT/head/.verify-embed-touch.XXXXXX")"
  cp "$TMP_WORK/srv.go" "$BASE_GO_DIR/main.go"
  (cd "$BASE_WT/head" && go build -o "$TMP_WORK/srv_base" "./$(basename "$BASE_GO_DIR")")
  rm -rf "$BASE_GO_DIR"
  git -C "$REPO_ROOT" worktree remove --force "$BASE_WT"
  BASE_WT=""

  set +e
  BASE_OUT="$(python3 "$TMP_WORK/run_pair.py" base "$TMP_WORK/srv_base" "$TMP_WORK/cdp_touch.py" "$TMP_WORK/item19019.json" "$TMP_WORK" "$CHROMIUM_BIN" 2>&1)"
  BASE_RC=$?
  set -e
  printf '%s\n' "$BASE_OUT"
  if [[ "$BASE_RC" -eq 0 ]] || ! grep -q "FAIL first_tap_fresh_anchor_1_shows_tooltip_no_nav" <<<"$BASE_OUT"; then
    echo "FAIL: pre-fix base did not fail the first-tap CDP check (exit $BASE_RC)" >&2
    exit 1
  fi
  echo "VERIFY_EMBED_TOUCH BASE SABOTAGE PASS (pre-fix binary failed first-tap check, exit $BASE_RC)"
fi
