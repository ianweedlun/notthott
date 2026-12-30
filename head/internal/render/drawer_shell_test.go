package render_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/gatekit"
	render "github.com/ianweedlun/notthott/head/internal/render"
)

const mobileMenuProbePy = `
import json
import os
import sys

from playwright.sync_api import sync_playwright

url = sys.argv[1]
viewports = sys.argv[2].split(",")
result = {"ok": True, "failures": []}

def fail(name, msg, **meta):
    result["ok"] = False
    entry = {"name": name, "reason": msg}
    entry.update(meta)
    result["failures"].append(entry)

JS_MEASURE = """() => {
  const nav = document.querySelector('nav.site-nav');
  const input = document.querySelector('.navomniwrap input[name="q"]');
  const chip = document.querySelector('details.build-drawer > summary');
  const menu = document.querySelector('details.nav-menu-details > summary');
  const r = (el) => { if (!el) return null; const b = el.getBoundingClientRect(); return {x: b.x, y: b.y, width: b.width, height: b.height, right: b.right, bottom: b.bottom}; };
  const visible = (el) => { if (!el) return false; const s = getComputedStyle(el); const b = el.getBoundingClientRect(); return s.display !== 'none' && s.visibility !== 'hidden' && b.width > 0 && b.height > 0; };
  let phInfo = null;
  if (input) {
    const cs = getComputedStyle(input);
    const cv = document.createElement('canvas').getContext('2d');
    cv.font = cs.fontSize + ' ' + cs.fontFamily;
    const ph = input.getAttribute('placeholder') || '';
    const textW = cv.measureText(ph).width;
    const pad = parseFloat(cs.paddingLeft) + parseFloat(cs.paddingRight);
    phInfo = {placeholder: ph, text_width: textW, padding: pad, inner_width: input.clientWidth - pad, fits: textW <= (input.clientWidth - pad)};
  }
  return {
    innerWidth: window.innerWidth,
    scrollWidth: document.documentElement.scrollWidth,
    navHeight: nav ? nav.getBoundingClientRect().height : null,
    input: r(input),
    inputVisible: visible(input),
    phInfo: phInfo,
    chipVisible: visible(chip),
    menuSummaryVisible: visible(menu),
    menuSummaryText: menu ? (menu.innerText || '').trim() : ''
  };
}"""

JS_MENU = """() => {
  const menu = document.querySelector('details.nav-menu-details');
  const panel = menu ? menu.querySelector('.nav-menu-panel') : null;
  const body = menu ? menu.querySelector('[data-navdrawer-details]') : null;
  const detailsGroup = menu ? Array.from(menu.querySelectorAll('.navdrawer-group')).some(g => (g.textContent || '').trim() === 'Data version') : false;
  const r = (el) => { if (!el) return null; const b = el.getBoundingClientRect(); return {x: b.x, y: b.y, width: b.width, height: b.height, right: b.right, bottom: b.bottom}; };
  const visible = (el) => { if (!el) return false; const s = getComputedStyle(el); const b = el.getBoundingClientRect(); return s.display !== 'none' && s.visibility !== 'hidden' && b.width > 0 && b.height > 0; };
  return {
    open: !!(menu && menu.open),
    panel: r(panel),
    panelVisible: visible(panel),
    linkCount: menu ? menu.querySelectorAll('a[href]').length : 0,
    detailsGroup: detailsGroup,
    buildBodyVisible: !!visible(body),
    buildBodyRect: r(body),
    buildBodyText: body ? (body.innerText || '') : '',
    innerWidth: window.innerWidth,
    scrollWidth: document.documentElement.scrollWidth
  };
}"""

with sync_playwright() as pw:
    path = os.environ.get("CHROMIUM_PATH")
    fallback = "/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome"
    if not path and os.path.exists(fallback):
        path = fallback
    browser = pw.chromium.launch(executable_path=path, args=["--no-sandbox", "--disable-dev-shm-usage"])
    try:
        for vp in viewports:
            w, h = [int(x) for x in vp.split("x")]
            ctx = browser.new_context(viewport={"width": w, "height": h})
            page = ctx.new_page()
            page.set_default_timeout(15000)
            try:
                page.goto(url, wait_until="domcontentloaded")
                page.wait_for_timeout(150)
                m = page.evaluate(JS_MEASURE)
                if not (m["navHeight"] is not None and m["navHeight"] <= 60):
                    fail(vp + " header height", "closed header height > 60px", navHeight=m["navHeight"])
                if not (m["scrollWidth"] <= m["innerWidth"]):
                    fail(vp + " overflow", "scrollWidth > innerWidth", scrollWidth=m["scrollWidth"], innerWidth=m["innerWidth"])
                if not m["inputVisible"]:
                    fail(vp + " input", "search input not visible")
                elif m["input"]["width"] < 115:
                    fail(vp + " input width", "search input width < 115px", width=m["input"]["width"])
                if not (m["phInfo"] and m["phInfo"]["fits"]):
                    fail(vp + " placeholder", "placeholder does not fit input", phInfo=m["phInfo"])
                if m["chipVisible"]:
                    fail(vp + " top-row data version", "top-row Data version chip still visible on mobile")
                if not m["menuSummaryVisible"]:
                    fail(vp + " menu", "mobile Menu summary not visible")
                page.locator("details.nav-menu-details > summary").click()
                page.wait_for_timeout(120)
                mm = page.evaluate(JS_MENU)
                if not mm["open"]:
                    fail(vp + " menu open", "Menu details did not open on click")
                if not (mm["panel"] and mm["panelVisible"]):
                    fail(vp + " menu panel", "Menu panel not visible")
                elif mm["panel"]["x"] < 0 or mm["panel"]["right"] > mm["innerWidth"] + 0.5:
                    fail(vp + " menu panel bounds", "Menu panel outside viewport", panel=mm["panel"], innerWidth=mm["innerWidth"])
                if mm["linkCount"] < 20:
                    fail(vp + " menu links", "Menu panel missing nav links", count=mm["linkCount"])
                if not mm["detailsGroup"]:
                    fail(vp + " menu data version", "Menu missing Data version entry")
                if not mm["buildBodyVisible"]:
                    fail(vp + " data version body visible", "Data version body inside menu not visible")
                else:
                    rect = mm["buildBodyRect"]
                    if rect["x"] < 0 or rect["right"] > mm["innerWidth"] + 0.5:
                        fail(vp + " data version bounds", "Data version body outside viewport", rect=rect, innerWidth=mm["innerWidth"])
                    if "Build" not in mm["buildBodyText"] or "Sources" not in mm["buildBodyText"]:
                        fail(vp + " data version body", "Data version body missing build/sources rows", text=mm["buildBodyText"])
                page.keyboard.press("Escape")
                page.wait_for_timeout(120)
                if page.evaluate("document.querySelector('details.nav-menu-details').open"):
                    fail(vp + " escape close", "Escape did not close Menu")
                page.locator("details.nav-menu-details > summary").focus()
                page.keyboard.press("Enter")
                page.wait_for_timeout(120)
                if not page.evaluate("document.querySelector('details.nav-menu-details').open"):
                    fail(vp + " keyboard open", "Enter on Menu summary did not open")
                page.keyboard.press("Enter")
                page.wait_for_timeout(120)
                if page.evaluate("document.querySelector('details.nav-menu-details').open"):
                    fail(vp + " keyboard close", "second Enter on Menu summary did not close")
            except Exception as exc:
                fail(vp + " exception", "%s: %s" % (type(exc).__name__, exc))
            finally:
                ctx.close()
    finally:
        browser.close()

print(json.dumps(result))
sys.exit(0 if result["ok"] else 1)
`

// TestDetailsDrawerViewportGate pins F1: the shared Data version/Build drawer must
// open fully on-screen and right-aligned to the chip at the desktop/nav
// widths where the top-row chip renders (768x900 breakpoint boundary, 1024x900
// and 1440x900). At <=767px the top-row chip is hidden and Data version lives in
// the mobile Menu drawer, covered by TestMobileMenuDrawerGate below (Polish
// E3: mobile header crowding fix — brand + search + one Menu control).
func TestDetailsDrawerViewportGate(t *testing.T) {
	if err := exec.Command("/usr/bin/python3", "-B", "-c", "import playwright").Run(); err != nil {
		t.Skip("Playwright unavailable in /usr/bin/python3")
	}
	html := renderDetailsDrawerShell(t)
	srv := newShellStaticServer(t, html)
	defer srv.Close()

	for _, viewport := range []string{"768x900", "1024x900", "1440x900"} {
		probe := gatekit.BrowserProbe(t, srv.URL, "--drawer-gate", "--viewport", viewport, "--check-overflow")
		if probe["ok"] != true {
			t.Errorf("Details drawer gate failed at %s: %v", viewport, probe["failures"])
		}
	}
}

// TestMobileMenuDrawerGate pins the Polish E3 mobile header contract at
// 390x844 and 767x900: one compact closed row (<=60px) with the brand, a
// single search input >=115px wide whose "Search" placeholder fits untruncated,
// and one Menu control. The top-row Data version chip is hidden; the Menu drawer
// carries nav links plus a Data version block (Build/Sources) fully on-screen.
// Menu summary opens/closes with click, Escape and Tab+Enter.
func TestMobileMenuDrawerGate(t *testing.T) {
	if err := exec.Command("/usr/bin/python3", "-B", "-c", "import playwright").Run(); err != nil {
		t.Skip("Playwright unavailable in /usr/bin/python3")
	}
	html := renderDetailsDrawerShell(t)
	srv := newShellStaticServer(t, html)
	defer srv.Close()

	script := filepath.Join(t.TempDir(), "mobile_menu_probe.py")
	if err := os.WriteFile(script, []byte(mobileMenuProbePy), 0o600); err != nil {
		t.Fatalf("write mobile probe: %v", err)
	}
	cmd := exec.Command("/usr/bin/python3", "-B", script, srv.URL, "390x844,767x900")
	out, err := cmd.CombinedOutput()
	var res struct {
		OK       bool             `json:"ok"`
		Failures []map[string]any `json:"failures"`
	}
	if jsonErr := json.Unmarshal(out, &res); jsonErr != nil {
		t.Fatalf("mobile menu probe output not JSON: %v\n%s", jsonErr, out)
	}
	if !res.OK || err != nil {
		t.Errorf("mobile menu drawer gate failed: %v", res.Failures)
	}
}

func newShellStaticServer(t *testing.T, html string) *httptest.Server {
	t.Helper()
	root, err := repoRoot()
	if err != nil {
		t.Fatal(err)
	}
	staticDir := filepath.Join(root, "head", "static")
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, html)
		case "/static/app.css":
			http.ServeFile(w, r, filepath.Join(staticDir, "app.css"))
		case "/static/htmx.min.js":
			http.ServeFile(w, r, filepath.Join(staticDir, "htmx.min.js"))
		case "/favicon.ico", "/static/favicon.svg":
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
}

func renderDetailsDrawerShell(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	if err := render.Shell(render.PageMeta{Title: "Drawer gate", Build: "1.60.1.71619"}).Render(context.Background(), &b); err != nil {
		t.Fatalf("render Shell: %v", err)
	}
	return b.String()
}

func repoRoot() (string, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "", fmt.Errorf("cannot locate drawer_shell_test.go")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
	if _, err := os.Stat(filepath.Join(root, "head", "go.mod")); err != nil {
		return "", fmt.Errorf("repo root %s: %w", root, err)
	}
	return root, nil
}
