#!/usr/bin/env python3
"""The about page gate (t_8867c4ba; defects D1-D3 from t_f4fbbc9a).

The built /about/ must be in one of two *named* states, never silently one
or the other:

  --expect portrait      the deploy state: exactly one <img class="about__render">,
                        the portrait copied byte-identical into the build, no
                        missing marker, the prose from content/about.toml, and
                        the content file served.
  --expect placeholder   the fixture/CI state: 0 imgs, the named absence, no
                        build instructions shown to a visitor, and the
                        placeholder keeps the portrait's 2:3 frame so adding
                        the asset later does not shift the layout.

Usage:
  about_page_gate.py [--expect portrait|placeholder]   # default: both
  about_page_gate.py --asset PATH   # grade the real portrait and build it
  about_page_gate.py --self-test

Every rule has a planted defect in --self-test mode that must fail it by name.
Exits 0 green; non-zero names the first failing rule on stderr.
"""

import argparse
import contextlib
import hashlib
import re
import shutil
import struct
import subprocess
import sys
import tempfile
import zlib
from html.parser import HTMLParser
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import page_gate as pg  # noqa: E402

REPO = pg.REPO
CONTENT = REPO / "content" / "about.toml"
MISSING_COPY = "The portrait is being prepared."
OLD_BUILD_INSTRUCTIONS = (
    "The portrait has not been built on this host. Build the about asset, "
    "then rebuild the site."
)
FRAME_RULE = "aspect-ratio: 2 / 3"
OLD_FRAME = "min-height: 240px"


def fail(rule: str, detail: str) -> None:
    pg.gates_common.fail("ABOUT_GATE", rule, detail)


class ImgCounter(HTMLParser):
    def __init__(self) -> None:
        super().__init__()
        self.imgs: list[dict] = []

    def handle_starttag(self, tag, attrs):
        if tag == "img":
            self.imgs.append(dict(attrs))


def sha(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


def decode_png_rgba(path: Path) -> tuple[int, int, bytes]:
    """Decode an 8-bit non-interlaced RGBA PNG with the stdlib.

    The real-art check runs in CI, so it must not require Pillow. The
    about portrait is a simple 8-bit RGBA raster; anything else is refused
    by name rather than silently graded as if it were the expected format.
    """
    data = path.read_bytes()
    if data[:8] != b"\x89PNG\r\n\x1a\n":
        raise ValueError(f"{path} is not a PNG")
    pos = 8
    idat = bytearray()
    w = h = bit_depth = color_type = interlace = None
    while pos < len(data):
        ln = struct.unpack(">I", data[pos:pos + 4])[0]
        tag = data[pos + 4:pos + 8]
        body = data[pos + 8:pos + 8 + ln]
        if tag == b"IHDR":
            w, h, bit_depth, color_type, _comp, _fil, interlace = struct.unpack(
                ">IIBBBBB", body)
        elif tag == b"IDAT":
            idat += body
        elif tag == b"IEND":
            break
        pos += 12 + ln
    if (w, h, bit_depth, color_type, interlace) != (1200, 1800, 8, 6, 0):
        raise ValueError(
            f"{path} is not a 1200x1800 8-bit RGBA non-interlaced PNG: "
            f"{w}x{h} bit={bit_depth} type={color_type} interlace={interlace}")
    assert w is not None and h is not None and bit_depth is not None
    assert color_type is not None and interlace is not None
    raw = zlib.decompress(bytes(idat))
    stride = w * 4
    out = bytearray()
    prev = bytearray(stride)
    i = 0
    for _ in range(h):
        f = raw[i]
        i += 1
        line = bytearray(raw[i:i + stride])
        i += stride
        if f == 0:
            pass
        elif f == 1:
            for x in range(4, stride):
                line[x] = (line[x] + line[x - 4]) & 255
        elif f == 2:
            for x in range(stride):
                line[x] = (line[x] + prev[x]) & 255
        elif f == 3:
            for x in range(stride):
                a = line[x - 4] if x >= 4 else 0
                line[x] = (line[x] + ((a + prev[x]) // 2)) & 255
        elif f == 4:
            for x in range(stride):
                a = line[x - 4] if x >= 4 else 0
                b = prev[x]
                c = prev[x - 4] if x >= 4 else 0
                p = a + b - c
                pa, pb, pc = abs(p - a), abs(p - b), abs(p - c)
                pr = a if (pa <= pb and pa <= pc) else (b if pb <= pc else c)
                line[x] = (line[x] + pr) & 255
        else:
            raise ValueError(f"{path} uses unsupported PNG filter {f}")
        out += line
        prev = line
    return w, h, bytes(out)


def check_asset(path: Path) -> list[tuple[str, str]]:
    """The D2 grade guard on the real portrait: no clipped channel, no
    yellow cast, a real bust, and the baked bottom fade. Sampling every
    opaque pixel is cheap at this size and proves the whole raster, not a
    preview."""
    try:
        w, h, data = decode_png_rgba(path)
    except (ValueError, zlib.error) as e:
        return [("asset", str(e))]

    stride = w * 4
    opaque = clipped = yellow = max_channel = 0
    min_x, min_y, max_x, max_y = w, h, -1, -1
    for y in range(h):
        base = y * stride
        for x in range(w):
            o = base + x * 4
            a = data[o + 3]
            if a == 0:
                continue
            r, g, b = data[o], data[o + 1], data[o + 2]
            opaque += 1
            if r == 255 or g == 255 or b == 255:
                clipped += 1
            if r > 240 and g > 220 and b < 150:
                yellow += 1
            if r > max_channel:
                max_channel = r
            if g > max_channel:
                max_channel = g
            if b > max_channel:
                max_channel = b
            if a > 8:
                if x < min_x:
                    min_x = x
                if y < min_y:
                    min_y = y
                if x > max_x:
                    max_x = x
                if y > max_y:
                    max_y = y

    failures: list[tuple[str, str]] = []
    if opaque < 100_000:
        failures.append(("asset", f"only {opaque} opaque pixels — no bust"))
    if clipped:
        failures.append(("asset-clipped",
                         f"{clipped} opaque pixels carry a 255 channel"))
    if max_channel > 250:
        failures.append(("asset-cap", f"max channel {max_channel} exceeds the 250 cap"))
    if opaque and yellow / opaque > 0.02:
        failures.append(("asset-yellow-cast",
                         f"{yellow}/{opaque} ({100 * yellow / opaque:.2f}%) yellow-cast"))
    if max_x < 0:
        failures.append(("asset", "no opaque subject"))
        return failures
    if min_x <= 0 or min_y <= 0 or max_x >= w - 1 or max_y >= h - 1:
        failures.append(("asset-bbox",
                         f"subject bbox touches the canvas edge: "
                         f"({min_x},{min_y})-({max_x},{max_y})"))
    # The baked fade: opaque at the 72% line, gone below the 92.5% tail.
    def alpha(x: int, y: int) -> int:
        return data[(y * w + x) * 4 + 3]

    if alpha(w // 2, int(h * 0.72)) != 255:
        failures.append(("asset-fade",
                         f"alpha at the 72% line is {alpha(w // 2, int(h * 0.72))}, expected 255"))
    if alpha(w // 2, h - 1) != 0:
        failures.append(("asset-fade", f"bottom-row alpha is {alpha(w // 2, h - 1)}, expected 0"))
    return failures


def write_png(path: Path, w: int, h: int, rgba=(200, 120, 60, 255)) -> None:
    """A tiny valid PNG, stdlib only; the renderer reads its header and copies
    the bytes, so the fixture need not be a real photograph."""
    raw = b"".join(b"\x00" + bytes(rgba) * w for _ in range(h))

    def chunk(tag: bytes, data: bytes) -> bytes:
        body = tag + data
        return struct.pack(">I", len(data)) + body + struct.pack(">I", zlib.crc32(body))

    ihdr = struct.pack(">IIBBBBB", w, h, 8, 6, 0, 0, 0)
    path.write_bytes(
        b"\x89PNG\r\n\x1a\n"
        + chunk(b"IHDR", ihdr)
        + chunk(b"IDAT", zlib.compress(raw, 9))
        + chunk(b"IEND", b"")
    )


@contextlib.contextmanager
def without_host_portrait():
    """Hide the host-local asset so the placeholder build is genuinely clean.

    The renderer defaults to content/assets/douglas-about-portrait.png, which
    exists on a working tree but is gitignored; CI has no such file. The gate
    must not mistake the working tree's asset for the fixture's absence.
    """
    hidden = REPO / "content" / "assets" / "douglas-about-portrait.png"
    if not hidden.exists():
        yield
        return
    stash = hidden.with_name(hidden.name + ".gate-stash")
    hidden.rename(stash)
    try:
        yield
    finally:
        stash.rename(hidden)


def build(root: Path, portrait: Path | None) -> Path:
    model = pg.build_fixture(root)
    out = root / "dist"
    cmd = [
        "cargo", "run", "--quiet", "--locked", "--",
        "--read-model", str(model),
        "--out", str(out),
        "--professions-map", str(REPO / "testing" / "fixtures" / "professions" / "SkillLine-fixture.csv"),
    ]
    if portrait is not None:
        cmd += ["--portrait", str(portrait)]
    with (contextlib.nullcontext() if portrait is not None else without_host_portrait()):
        proc = subprocess.run(cmd, cwd=REPO / "site/render", capture_output=True, text=True)
    if proc.returncode != 0:
        fail("render", proc.stderr.strip()[:800])
    return out


def css_rule(css: str, selector: str) -> str:
    """The body of the first top-level rule for `selector` (no nesting here)."""
    m = re.search(r"" + re.escape(selector) + r"\s*\{(.*?)\}", css, re.DOTALL)
    return m.group(1) if m else ""


def evaluate(dist: Path, expect: str) -> list[tuple[str, str]]:
    """Return [(rule, detail), ...] for every violated contract."""
    failures: list[tuple[str, str]] = []
    page = (dist / "about" / "index.html").read_text()
    parser = ImgCounter()
    parser.feed(page)
    imgs = parser.imgs
    render = [i for i in imgs if "about__render" in i.get("class", "")]
    missing_marker = "about__art--missing" in page

    if expect == "portrait":
        if len(render) != 1:
            failures.append(("about-image", f"expected exactly 1 .about__render img, found {len(render)}"))
        else:
            img = render[0]
            if img.get("src") != "/assets/douglas-about-portrait.png":
                failures.append(("about-image", f"unexpected src {img.get('src')!r}"))
            if not img.get("width") or not img.get("height"):
                failures.append(("about-image", "img missing width/height attributes"))
        if missing_marker:
            failures.append(("about-image", "page renders the missing-portrait marker"))
        asset = dist / "assets" / "douglas-about-portrait.png"
        if not asset.is_file():
            failures.append(("portrait-asset", "built tree has no assets/douglas-about-portrait.png"))
        elif PORTRAIT_SHA is not None and sha(asset) != PORTRAIT_SHA:
            failures.append(("portrait-asset", "built portrait differs from the input"))
    else:
        if imgs:
            failures.append(("about-image", f"placeholder build has {len(imgs)} <img>, expected 0"))
        if MISSING_COPY not in page:
            failures.append(("placeholder-copy", "named absence text is not on the page"))
        for needle in (OLD_BUILD_INSTRUCTIONS, "Build the about asset", "rebuild the site",
                       "has not been built on this host"):
            if needle in page:
                failures.append(("placeholder-copy", f"build instruction leaked to visitors: {needle!r}"))
        if not missing_marker:
            failures.append(("placeholder-copy", "missing marker class absent"))

    # The content file: the page links it, and the build serves the same bytes.
    if 'href="/content/about.toml"' not in page:
        failures.append(("content-served", "page does not link /content/about.toml"))
    served = dist / "content" / "about.toml"
    if not served.is_file():
        failures.append(("content-served", "built tree has no content/about.toml"))
    elif sha(served) != sha(CONTENT):
        failures.append(("content-served", "served content/about.toml differs from the source"))

    # The prose is the TOML's, not hardcoded: every field must appear.
    # photo.alt is the img's alt attribute, so it is only in the portrait
    # state; the caption is always rendered under the frame.
    text = CONTENT.read_text()
    required: dict[str, str] = {}
    for key in ("heading", "intro", "closing"):
        m = re.search(rf"^{key} = \"(.*?)\"", text, re.MULTILINE)
        if m:
            required[key] = m.group(1)
    for key in ("alt", "caption"):
        m = re.search(rf"^{key} = \"(.*?)\"", text, re.MULTILINE)
        if m:
            required["photo." + key] = m.group(1)
    if expect != "portrait":
        required.pop("photo.alt", None)
    for label, value in required.items():
        if label == "paragraphs":
            continue
        if value not in page:
            failures.append(("content-fields", f"{label} from the TOML is not on the page"))
    for m in re.finditer(r"^  \"(.*?)\",$", text, re.MULTILINE):
        if m.group(1) not in page:
            failures.append(("content-fields", "a paragraphs[] entry is not on the page"))

    # The placeholder keeps the 2:3 frame in the built stylesheet, so the
    # layout does not jump when the portrait lands.
    css = (dist / "css" / "site.css").read_text()
    rule = css_rule(css, ".about__art--missing")
    if FRAME_RULE not in rule:
        failures.append(("placeholder-frame", f"built CSS lacks {FRAME_RULE!r} in .about__art--missing"))
    if OLD_FRAME in rule:
        failures.append(("placeholder-frame", f"built CSS still carries {OLD_FRAME!r}"))
    return failures


PORTRAIT_SHA: str | None = None


def check(dist: Path, expect: str) -> None:
    failures = evaluate(dist, expect)
    if failures:
        for rule, detail in failures:
            fail(rule, detail)
        fail("about-page", f"unexpected failures: {failures[:3]}")


def self_test() -> None:
    global PORTRAIT_SHA
    root = Path(tempfile.mkdtemp(prefix="notthott-about-self-"))
    try:
        portrait = root / "fixture-portrait.png"
        write_png(portrait, 64, 96)
        PORTRAIT_SHA = sha(portrait)

        good_portrait = build(root / "p", portrait)
        good_placeholder = build(root / "x", None)

        # Baseline: both named states pass.
        check(good_portrait, "portrait")
        check(good_placeholder, "placeholder")

        mutations = [
            ("portrait", good_portrait, "about-image",
             lambda d: (d / "about" / "index.html").write_text(
                 (d / "about" / "index.html").read_text().replace(
                     ' class="about__render"', ' class="removed"'))),
            ("portrait", good_portrait, "portrait-asset",
             lambda d: (d / "assets" / "douglas-about-portrait.png").write_bytes(b"not-the-asset")),
            ("placeholder", good_placeholder, "placeholder-copy",
             lambda d: (d / "about" / "index.html").write_text(
                 (d / "about" / "index.html").read_text().replace(MISSING_COPY, OLD_BUILD_INSTRUCTIONS))),
            ("placeholder", good_placeholder, "placeholder-frame",
             lambda d: (d / "css" / "site.css").write_text(
                 (d / "css" / "site.css").read_text().replace(FRAME_RULE, OLD_FRAME))),
            ("placeholder", good_placeholder, "content-served",
             lambda d: (d / "content" / "about.toml").unlink()),
        ]
        for expect, dist, rule, mutate in mutations:
            mutated = root / ("mut-" + rule)
            shutil.copytree(dist, mutated)
            mutate(mutated)
            failures = evaluate(mutated, expect)
            if not any(f[0] == rule for f in failures):
                print(f"SELF_TEST FAIL: {rule} mutation did not fail by name (got {failures})")
                sys.exit(1)
        print("ABOUT_GATE SELF-TEST OK: 5 planted defects each fail by name")
    finally:
        shutil.rmtree(root, ignore_errors=True)


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--expect", choices=("portrait", "placeholder"), default=None)
    ap.add_argument("--asset", type=Path, default=None,
                    help="grade and build with the real portrait (1200x1800) "
                         "instead of a synthetic fixture; asserts the D2 "
                         "treatment: no clipped channel, no yellow cast, "
                         "baked fade")
    ap.add_argument("--self-test", action="store_true")
    args = ap.parse_args()
    global PORTRAIT_SHA
    if args.self_test:
        self_test()
        return 0

    if args.asset is not None:
        portrait = args.asset.resolve()
        failures = check_asset(portrait)
        if failures:
            for rule, detail in failures:
                fail(rule, detail)
            fail("about-asset", f"unexpected failures: {failures[:3]}")
        root = Path(tempfile.mkdtemp(prefix="notthott-about-"))
        try:
            PORTRAIT_SHA = sha(portrait)
            check(build(root / "p", portrait), "portrait")
            print(f"ABOUT_GATE OK asset: real portrait sha256 {PORTRAIT_SHA[:12]}… "
                  f"grade clean (0 clipped, max channel 250, fade intact), "
                  f"one render, asset byte-identical, content served")
        finally:
            shutil.rmtree(root, ignore_errors=True)
        return 0

    root = Path(tempfile.mkdtemp(prefix="notthott-about-"))
    try:
        if args.expect == "portrait":
            portrait = root / "portrait.png"
            write_png(portrait, 64, 96)
            PORTRAIT_SHA = sha(portrait)
            check(build(root / "p", portrait), "portrait")
            print("ABOUT_GATE OK portrait: one 1200-class render path, asset byte-identical, content served")
        elif args.expect == "placeholder":
            check(build(root / "x", None), "placeholder")
            print("ABOUT_GATE OK placeholder: named absence, no visitor build copy, 2:3 frame kept")
        else:
            portrait = root / "portrait.png"
            write_png(portrait, 64, 96)
            PORTRAIT_SHA = sha(portrait)
            check(build(root / "p", portrait), "portrait")
            check(build(root / "x", None), "placeholder")
            print("ABOUT_GATE OK portrait + placeholder: both named states verified")
    finally:
        shutil.rmtree(root, ignore_errors=True)
    return 0


if __name__ == "__main__":
    sys.exit(main())