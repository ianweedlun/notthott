"""Build the about-page Douglas portrait asset.

Source: /home/ian/notthott/assets/douglas-cut.png — full-canvas RGBA extract of Douglas from
/home/ian/Downloads/Douglas.jpg (2400x1860), verified pixel-identical inside
the opaque region.

Output: 1200x1800 (2:3) RGBA PNG. Bust only, transparent background, baked
bottom fade, warm high-key "school photo" grade with a subtle pale keyline.

Treatment notes (QA t_f4fbbc9a D2):
The old script ran ImageOps.autocontrast per channel, which stretches each
channel independently and moves the hue (skin brown -> yellow), then a hard
+45% brightness that clipped the head white. The new grade applies one shared
tone curve (gamma lift + soft shoulder, capped below 255) with a small per
channel warm gain before it. Luma is carried by the curve; chroma is only
touched by the gain/saturation, so skin stays brown and no pixel reaches
pure white. The asset gate asserts clipped-white == 0 and a warm skin ratio.
"""

import argparse
import math
import os
from pathlib import Path

from PIL import Image, ImageChops, ImageEnhance, ImageFilter

ap = argparse.ArgumentParser(description="Build the about-page Douglas portrait.")
ap.add_argument("--src", default="/home/ian/notthott/assets/douglas-cut.png",
                help="host-only 2400x1860 RGBA extract (default: the asset card's source)")
ap.add_argument("--out", default="content/assets/douglas-about-portrait.png",
                help="output PNG (default: the committed page art)")
args = ap.parse_args()

SRC = args.src
OUT_DIR = str(Path(args.out).parent)
os.makedirs(OUT_DIR, exist_ok=True)

W, H = 1200, 1800
FADE_START = int(H * 0.72)      # 1296
FADE_END = H                    # 1800

# --- school-photo treatment -------------------------------------------------
# Per channel input gain: a little more red, a little less blue, warm without
# stretching any channel's histogram (the old per-channel autocontrast did).
GAINS = (1.15, 1.05, 0.90)
GAMMA = 0.78          # lift the shadows; applied as x**GAMMA after the gain
EXPOSURE = 1.45       # cap: the soft shoulder absorbs the top end
SHOULDER = 0.90       # above this, roll off smoothly instead of clipping
CAP = 250             # never emit 255; the pale keyline stays < 255 too
SATURATION = 1.12
CONTRAST = 1.04
LIFT = (3, 4, 1)      # tiny warm lift after the curve, still under CAP


def _tone_lut(gain: float) -> list[int]:
    """One shared tone curve for a channel: gamma lift, soft shoulder, cap.

    Monotonic, so it cannot invert or stretch a channel's histogram; the only
    per-channel difference is the input gain that makes the grade warm.
    """
    lut = []
    for i in range(256):
        x = min(1.0, (i / 255) * gain)
        y = (x**GAMMA) * EXPOSURE
        if y > SHOULDER:
            # Smooth shoulder: 1 - exp, normalized to reach 1.0 at x = 1.
            t = (y - SHOULDER) / (1 - SHOULDER)
            y = SHOULDER + (1 - SHOULDER) * (1 - math.exp(-t)) / (1 - math.exp(-1))
        lut.append(max(0, min(CAP, round(y * 255))))
    return lut


LUTS = tuple(_tone_lut(g) for g in GAINS)

im = Image.open(SRC).convert("RGBA")
alpha = im.getchannel("A")
bbox = alpha.point(lambda v: 255 if v > 8 else 0).getbbox()
x0, y0, x1, y1 = bbox

# Bust crop: head + shoulders + upper chest, with a little air around it.
# The figure occupies x 1051-1353, y 837-1442; the bust runs to the chest (~1300).
crop_box = (x0 - 25, y0 - 22, x1 + 25, 1300)
crop = im.crop(crop_box)

# Trim the 1px black fringe the segmentation left on semi-transparent edges.
a = crop.getchannel("A").filter(ImageFilter.MinFilter(3))
crop.putalpha(a.filter(ImageFilter.GaussianBlur(0.4)))

# Resize once, to the final asset width.
target_w = 1100
ratio = target_w / crop.width
crop = crop.resize((target_w, max(1, round(crop.height * ratio))), Image.LANCZOS)

# --- grade: luma-preserving tone, warm gain, soft clip ----------------------
r, g, b = crop.convert("RGB").split()
r = r.point(LUTS[0])
g = g.point(LUTS[1])
b = b.point(LUTS[2])
rgb = Image.merge("RGB", (r, g, b))
rgb = ImageEnhance.Color(rgb).enhance(SATURATION)
rgb = ImageEnhance.Contrast(rgb).enhance(CONTRAST)
r, g, b = rgb.split()
r = r.point(lambda v: min(CAP, v + LIFT[0]))
g = g.point(lambda v: min(CAP, v + LIFT[1]))
b = b.point(lambda v: min(CAP, v + LIFT[2]))
rgb = Image.merge("RGB", (r, g, b))
rgb = rgb.filter(ImageFilter.GaussianBlur(0.6))
subject = rgb.convert("RGBA")
subject.putalpha(crop.getchannel("A"))

# --- pale keyline: a soft printed-photo edge, eaten away by the fade ---------
alpha_full = subject.getchannel("A")
dilated = alpha_full.filter(ImageFilter.MaxFilter(11))
key_alpha = ImageChops.subtract(dilated, alpha_full).point(lambda v: min(255, v // 2))
key_layer = Image.new("RGBA", subject.size, (248, 244, 236, 0))
key_layer.putalpha(key_alpha)

# --- compose on the canvas ----------------------------------------------------
canvas = Image.new("RGBA", (W, H), (0, 0, 0, 0))
canvas.alpha_composite(key_layer, (50, 150))
canvas.alpha_composite(subject, (50, 150))

# --- baked fade: 100% to 72%, smoothstep to zero at the bottom ----------------
# Interior stays fully opaque; only the outer anti-aliased edge is soft.
solid = canvas.getchannel("A").point(lambda v: 255 if v > 250 else v)
canvas.putalpha(solid)

mask = Image.new("L", (W, H), 255)
px = mask.load()
for y in range(FADE_START, H):
    t = (y - FADE_START) / (FADE_END - FADE_START)
    t = t * t * (3 - 2 * t)          # smoothstep
    for x in range(W):
        px[x, y] = round(255 * (1 - t))
old = canvas.getchannel("A")
clear = Image.new("L", (W, H), 0)
canvas.putalpha(Image.composite(old, clear, mask))

# Zero RGB where fully transparent so no fringe survives in the PNG.
flat = canvas.convert("RGBA")
r, g, b, a = flat.split()
transparent = a.point(lambda v: 255 if v == 0 else 0)
black = Image.new("L", (W, H), 0)
r = Image.composite(black, r, transparent)
g = Image.composite(black, g, transparent)
b = Image.composite(black, b, transparent)
canvas = Image.merge("RGBA", (r, g, b, a))

out = os.path.join(OUT_DIR, "douglas-about-portrait.png")
canvas.save(out, "PNG", optimize=True)
print(out, canvas.size, canvas.mode, os.path.getsize(out))