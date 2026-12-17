# Douglas about-portrait asset — dimensions and placement

Prepared 2026-12-17 for the about-page card (t_be25842c). The page itself is
t_66027a2c; this note is the contract it consumes.

## Deliverable

`assets/douglas-about-portrait.png`

- 1200 × 1800 px, 2:3, RGBA (straight alpha, no premultiplication).
- 1,176,610 bytes.
- Subject (Douglas) only: head, shoulders and upper chest. Nothing behind him —
  the area outside the bust is fully transparent (alpha 0), including all four
  corners and the left/right margins at every sampled row.
- Baked bottom fade: alpha is 255 through y = 1296 (72%), then a smoothstep to
  0 at y ≈ 1666 (92.5%). Below that is a short transparent tail (1666–1800).
  The v0.11.1 `.about__render` CSS mask can stay as a second, gentler fade; the
  asset already carries its own tail, so the chest cannot end in a hard line.

## Placement

- About page, left column: the v0.11.1 `.about` grid is
  `minmax(0, 44%) minmax(0, 1fr)` with a 52px gap, and `.about__art` is
  `max-width: 380px`. At that width this 2:3 asset renders at 380 × 570 CSS px.
- Centred in the column (`margin: 0 auto`), no border and no caption in the
  image — the page's `.about__plate` carries the nameplate, if any.
- Intended repo path if the page vendorises it: `content/assets/douglas-about-portrait.png`,
  served as `/assets/douglas-about-portrait.png`. Alt text: `Douglas Falcon`.
- Per the v0.11.1 rule that the armory render is "fetched for display only and
  never committed", this file belongs in the build/served output, not in git,
  unless Ian approves vendoring it. The page card should generate or fetch it
  at build time rather than commit the PNG.

## Treatment ("cheesy school photo")

- Lifted, warm, high-key grade with **no per-channel autocontrast**: one shared
  tone curve per channel (gamma 0.78 lift, exposure 1.45, soft shoulder above
  0.90, cap 250) plus a small input gain (R 1.15 / G 1.05 / B 0.90) and a
  +3/+4/+1 lift. The curve is monotonic and shared, so it carries luma without
  stretching a channel's histogram; the gain only warms it. Highlights roll off
  instead of clipping, and no pixel is emitted at 255.
- Saturation 1.12, contrast 1.04, then a 0.6 px soft-focus blur — school-
  portrait softness, not a crisp HDR look.
- Pale keyline: ~5 px outer edge, max alpha 107, warm off-white. It reads as a
  printed photo edge and is swallowed by the bottom fade.
- The grade is deliberately subtle in hue (skin stays brown) but lifted enough
  to read as a school photo rather than a night scene; the source is a dark
  low-key portrait.

## Source and provenance

- Source: `/home/ian/Downloads/Douglas.jpg` — 2400 × 1860 JPEG.
- Intermediate: `assets/douglas-cut.png` — 2400 × 1860 RGBA extract (u2net
  human-segmentation mask) of the figure from that JPEG. Verified: RGB matches
  the source pixel-for-pixel inside the opaque region (spot samples identical;
  mean difference inside opaque pixels is the segmentation's black edge fringe,
  removed by a 1 px min-filter before compositing).
- Build: `assets/build_portrait.py` (Pillow). It crops the bust (source
  x 1026–1378, y 815–1300), resizes once to 1100 px wide, applies the grade,
  adds the keyline, composites on the 1200 × 1800 canvas at (50, 150), bakes
  the fade, and zeroes RGB where alpha is 0.
- No original about-page mockup images exist in public history (t_ca4764f6);
  the look follows v0.11.1's about composition — bust on the left, transparent
  tail, no frame — rather than a mockup.

## Verified

- SHA-256 `572df3b8375d553ff815609984efa1733339509cac7676e6c3c8668b07c6faf0`;
  rebuild is byte-identical (`build_portrait.py` reads `douglas-cut.png`).
- 1200 × 1800, RGBA, alpha bbox (127, 217) – (1072, 1666) — unchanged.
- Opaque pixels: 616,143. Mean RGB inside the subject: 96/54/59 (lifted from
  the source's 36/21/26) with a warm skin ratio (R/G 1.55).
- **Clipped white: 0 pure-white pixels, 0 pixels with any channel at 255**;
  near-white (≥245 on all channels) 43 of 156,765 opaque samples (0.027%),
  specular only. The head region is 0.000% near-white (was 10.5% clipped).
  At the QA's canvas points: (500,600) → (178,120,31) warm brown (old
  delivered (228,220,54) yellow); (600,400) → (250,176,113) highlight (old
  255,255,255 white); (700,600) → (86,41,88) cool fabric/hair (old
  89,55,184 purple).
- Corners alpha 0; max alpha outside the bust 0; alpha 255 at y=1296, 227 at
  y=1400, 163 at y=1500, 89 at y=1600, 45 at y=1665, 0 at y=1700 (unchanged).
- At the intended 380 × 570 display: the samples track the full-res grade
  ((500,600) → (166,112,28)), corners 0, outside max 0, fade 255 → 176 → 74
  → 0 through the bottom.

Rebuild: `python3 content/assets/build_portrait.py` (defaults: host source
`/home/ian/notthott/assets/douglas-cut.png`, output
`content/assets/douglas-about-portrait.png`).