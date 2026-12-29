#!/usr/bin/python3
"""Measure a loopback preview with Playwright and emit one JSON result."""

import argparse
import json
import math
import os
import re
import shutil
import sys
import tempfile
from urllib.parse import urlsplit

# Chromium's SingletonSocket lives under TMPDIR; sun_path caps at 108 bytes, so keep it short.
# /tmp is a tmpfs that fills under parallel load and can wedge the GPU process, so prefer
# /var/tmp (ext4) unless the caller pins a directory.
_PW_TMP_BASE = os.environ.get("NOTTHOTT_PW_TMPDIR") or "/var/tmp"
if not os.path.isdir(_PW_TMP_BASE):
    _PW_TMP_BASE = "/tmp"
_SHORT_TMP = tempfile.mkdtemp(prefix="pw-", dir=_PW_TMP_BASE)
os.environ["TMPDIR"] = _SHORT_TMP
tempfile.tempdir = None


class ProbeParser(argparse.ArgumentParser):
    def error(self, message):
        emit({"ok": False, "failures": [message], "viewports": {}}, 2)


def emit(result, status):
    print(json.dumps(result, allow_nan=False))
    if status:
        print("\n".join(result["failures"]), file=sys.stderr)
    raise SystemExit(status)


def loopback(url):
    try:
        u = urlsplit(url)
        return (u.scheme in {"http", "https"} and u.hostname in {"127.0.0.1", "localhost"}
                and u.username is None and (u.port is None or u.port > 0)
                and not any(c.isspace() or c == "\\" for c in url))
    except ValueError:
        return False


def positive_int(value):
    n = int(value)
    if n <= 0:
        raise argparse.ArgumentTypeError("expected a positive integer")
    return n


def viewport(value):
    match = re.fullmatch(r"([0-9]{1,5})x([0-9]{1,5})", value)
    if not match or not all(int(n) for n in match.groups()):
        raise argparse.ArgumentTypeError("expected a positive WxH viewport")
    return tuple(map(int, match.groups()))


def selector_value(convert):
    def parse(value):
        selector, sep, expected = value.rpartition("=")
        try:
            number = convert(expected)
            if sep and selector and number >= 0 and math.isfinite(number):
                return selector, number
        except (ValueError, OverflowError):
            pass
        raise argparse.ArgumentTypeError("expected SELECTOR=NUMBER (nonnegative)")
    return parse


def measure(page, args, data, failures):
    def check(message, ok, **values):
        data["checks"].append({**values, "ok": ok})
        if not ok:
            failures.append(message)

    page.goto(args.url, wait_until="networkidle", timeout=args.timeout_ms)
    if args.drawer_gate:
        check_details_drawer(page, data, failures)
    for selector, expected in args.expect_count:
        count = page.locator(selector).count()
        check(f"{selector}: count {count}, expected {expected}", count == expected,
              kind="count", selector=selector, count=count, expected=expected)
    if args.hover:
        target = page.locator(args.hover)
        target.evaluate("el => el.scrollIntoView({block:'center', inline:'center'})")
        page.wait_for_timeout(250)
        box = target.bounding_box()
        if box is None:
            raise ValueError(f"hover target not visible: {args.hover}")
        page.mouse.move(1, 1)
        page.mouse.move(box["x"] + box["width"] / 2, box["y"] + box["height"] / 2)
        page.wait_for_timeout(300)
    if args.text_present or args.text_absent:
        text = page.locator("body").inner_text()
        for expected, needles in ((True, args.text_present), (False, args.text_absent)):
            for needle in needles:
                present = needle in text
                check(f"text {needle!r}: present={present}, expected {expected}", present == expected,
                      kind="text", text=needle, present=present, expected=expected)
    for selector, expected in args.min_font_px:
        fonts = [el.evaluate("el => parseFloat(getComputedStyle(el).fontSize)")
                 for el in page.locator(selector).all() if el.is_visible()]
        found = min(fonts, default=None)
        check(f"{selector}: visible minimum font {found}, expected >= {expected}px",
              found is not None and found >= expected,
              kind="font", selector=selector, min_px=found, expected=expected)
    if args.check_overflow:
        scroll, inner = page.evaluate("[document.documentElement.scrollWidth, window.innerWidth]")
        data["overflow"] = {"scroll_width": scroll, "inner_width": inner, "ok": scroll <= inner}
        if scroll > inner:
            failures.append(f"horizontal overflow: scrollWidth {scroll} > innerWidth {inner}")


def check_details_drawer(page, data, failures):
    """Click the shared Details chip and assert the Build/Statements/Provenance
    panel is fully on-screen and right-aligned to the chip at the nav's right
    edge. Pins the mobile drawer that used to anchor to a left-aligned chip
    (F1, panel at x -204..84 at 390px)."""
    def check(message, ok, **values):
        data["checks"].append({"ok": ok, **values})
        if not ok:
            failures.append(message)

    page.locator("details.build-drawer > summary").click()
    page.wait_for_timeout(100)
    metrics = page.evaluate("""() => {
        const panel = document.querySelector('.drawer-inner');
        const chip = document.querySelector('details.build-drawer > summary');
        const container = document.querySelector('nav > div');
        const r = (el) => { if (!el) return null; const b = el.getBoundingClientRect(); return {x: b.x, y: b.y, width: b.width, height: b.height, right: b.right, bottom: b.bottom}; };
        return {panel: r(panel), chip: r(chip), container: r(container),
                innerWidth: window.innerWidth,
                open: document.querySelector('details.build-drawer').open,
                panelVisible: !!(panel && (panel.offsetWidth || panel.offsetHeight))};
    }""")
    if not metrics.get("panel") or not metrics.get("chip") or not metrics.get("container"):
        check("details drawer elements missing", False, metrics=metrics)
        return
    panel, chip, container = metrics["panel"], metrics["chip"], metrics["container"]
    check("drawer open", metrics["open"], open=metrics["open"])
    check("drawer visible", metrics["panelVisible"], visible=metrics["panelVisible"])
    check("drawer left edge on-screen", panel["x"] >= 0, left=panel["x"])
    check("drawer right edge within viewport", panel["right"] <= metrics["innerWidth"] + 0.5,
          right=panel["right"], innerWidth=metrics["innerWidth"])
    check("drawer right-aligned to chip", abs(panel["right"] - chip["right"]) <= 1,
          panel_right=panel["right"], chip_right=chip["right"])
    check("chip right-aligned in nav (not at left edge when alone)",
          abs(chip["right"] - container["right"]) <= 1,
          chip_right=chip["right"], container_right=container["right"])
    check("drawer inside nav content box", panel["x"] >= container["x"] - 0.5,
          panel_left=panel["x"], container_left=container["x"])


def main():
    p = ProbeParser(description=__doc__)
    p.add_argument("--url", required=True)
    p.add_argument("--viewport", action="append", type=viewport)
    p.add_argument("--expect-count", action="append", type=selector_value(int), default=[])
    p.add_argument("--hover")
    p.add_argument("--text-absent", action="append", default=[])
    p.add_argument("--text-present", action="append", default=[])
    p.add_argument("--min-font-px", action="append", type=selector_value(float), default=[])
    p.add_argument("--check-overflow", action="store_true")
    p.add_argument("--drawer-gate", action="store_true",
                   help="click the shared Details chip and assert the Build/Statements/Provenance panel is fully on-screen and right-aligned (F1)")
    p.add_argument("--timeout-ms", type=positive_int, default=20000)
    args = p.parse_args()
    if not loopback(args.url):
        p.error("refusing URL: expected an HTTP(S) loopback URL (127.0.0.1 or localhost)")

    result = {"ok": False, "failures": [], "viewports": {}}
    sizes = dict.fromkeys(args.viewport or [(1440, 900)])
    try:
        from playwright.sync_api import sync_playwright

        path = os.environ.get("CHROMIUM_PATH")
        fallback = "/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome"
        if not path and os.path.exists(fallback):
            path = fallback
        with sync_playwright() as pw:
            browser = pw.chromium.launch(executable_path=path, args=["--no-sandbox"],
                                         timeout=args.timeout_ms)
            try:
                for width, height in sizes:
                    key = f"{width}x{height}"
                    data = {"checks": [], "failures": []}
                    result["viewports"][key] = data
                    context = browser.new_context(viewport={"width": width, "height": height},
                                                  service_workers="block")
                    try:
                        context.route("**/*", lambda route: route.continue_()
                                      if loopback(route.request.url) and route.request.method == "GET"
                                      else route.abort())
                        page = context.new_page()
                        page.set_default_timeout(args.timeout_ms)
                        measure(page, args, data, data["failures"])
                    except Exception as exc:
                        data["failures"].append(f"{type(exc).__name__}: {exc}")
                    finally:
                        context.close()
                    data["ok"] = not data["failures"]
                    result["failures"].extend(f"{key}: {message}" for message in data["failures"])
            finally:
                browser.close()
    except Exception as exc:
        result["failures"].append(f"{type(exc).__name__}: {exc}")
    if len(sizes) == 1 and result["viewports"]:
        result.update({k: v for k, v in next(iter(result["viewports"].values())).items()
                       if k not in {"ok", "failures"}})
    result["ok"] = not result["failures"]
    emit(result, 0 if result["ok"] else 1)


if __name__ == "__main__":
    try:
        main()
    finally:
        shutil.rmtree(_SHORT_TMP, ignore_errors=True)
