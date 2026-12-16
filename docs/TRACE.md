# Tracing bitmaps to vector paths

`akvarelo trace` is a built-in potrace equivalent: it turns a raster
image (a photo, a hand drawing, clipart, a film still) into clean
vector paths that comic panels, the InQuire bridge and any SVG
consumer can use — instead of embedding the raster with `image()`
or regenerating the art and hoping. It is pure Go, standard library
only, deterministic (same input and flags, byte-identical output),
and needs no external `potrace` binary. (The drawing tool's
auto-trace in `draw.go` still shells out to a system potrace when
one is installed; this command is the portable equivalent, and
wiring the drawing tool to it is a natural follow-up.)

The parameter names deliberately echo potrace's (`--turdsize`,
`--alphamax`, `--tolerance`) so existing intuition transfers, but
the implementation is clean-room — written from the published
algorithm ideas, no potrace source (GPL) copied or consulted — and
the exact semantics below are Akvarelo's own.

## Usage

```sh
akvarelo trace <in.png|in.jpg|in.gif> [out.svg] [flags]
akvarelo trace <in.png> [out.lua] --lua [flags]
akvarelo trace --help
```

Output defaults to the input name with a `.svg` (or `.lua`)
extension; `-` as the output writes to stdout (the summary line
then goes to stderr). Every run prints a one-line summary: layers,
contours, segments, and the parameters actually used — including
the threshold Otsu picked, so a good auto trace is reproducible as
an explicit one.

```sh
akvarelo trace drawing.png
akvarelo trace photo.jpg silhouette.svg --turdsize=20
akvarelo trace clipart.png --colors=6
akvarelo trace mouse.png mouse.lua --lua --fill=#222222
akvarelo trace scan.png - --threshold=180 --invert
```

## Parameters

| Flag | Default | Meaning |
|---|---|---|
| `--threshold=N\|auto` | `auto` | Foreground is darker than `N` (0–255). `auto` picks the Otsu threshold. Potrace defaults to a fixed 50% grey; hand drawings and clipart rarely sit there, so auto is the default here and the chosen value is printed. |
| `--invert` | off | Trace the light side instead of the dark side (white chalk on a blackboard, a light subject on a dark ground). Fully transparent pixels are always paper, never ink, even inverted. |
| `--turdsize=N` | `2` | Despeckle: foreground components and enclosed holes with area **smaller than** `N` px are dropped/filled. `0` keeps everything. Scans and film stills want 8–50; the grain is real pixels, and this is the knob that eats it. |
| `--alphamax=F` | `1` | Corner threshold, 0–1.3333. `0` is polygon mode (straight segments only, still smoothed/simplified). Larger means fewer corners: a vertex stays a sharp corner when its deflection over a few px of boundary is at least `15 + 60·F` degrees — 75° at the default (rectangle corners stay, circles smooth), 45° at `0.5` (more corners kept), ~95° at `1.3333` (nearly everything smooths, rectangle corners included). |
| `--tolerance=F` | `0.5` | Maximum fit deviation in source pixels, used both for polygon simplification and as the curve-fit error bound. Smaller = more segments, closer fit; larger = chunkier, smaller files. |
| `--scale=F` | `1` | Multiply SVG coordinates and canvas size. Tolerance stays in source pixels, so scale up a small icon without re-tuning. |
| `--fill=COLOR` | `#000000` | Mono fill colour (`#rgb`, `#rrggbb`, or a colour name). |
| `--colors=N` | off | Colour mode, `N` = 2–64: quantize to `N` colours and trace each as its own layer (below). |
| `--lua` | off | Emit a comic-panel art function instead of SVG (below). |

Bad flags, out-of-range values, undecodable files and contradictory
combinations (`--invert` with `--colors`) are errors with the usage
text, never silent wonkiness. Images are capped at 2^26 pixels
(~67 Mpx); downscale first beyond that.

## How it works

Mono pipeline (`trace.go`):

1. **Decode** PNG/JPEG/GIF with the standard library. Alpha is
   composited on white — transparency reads as paper.
2. **Threshold** luminance (Rec. 601) at the fixed value or the
   Otsu split of the histogram. Ties (a pure black/white image)
   resolve to the middle of the tied range; a uniform image counts
   as all-foreground if dark, empty if light.
3. **Despeckle**: connected components smaller than `--turdsize`
   are removed (foreground is 8-connected, so a diagonal pen stroke
   is one component; background holes are 4-connected, the
   consistent dual).
4. **Contour extraction** by crack following: every foreground
   pixel contributes a directed edge along each side facing
   background, foreground on the walker's right. Outer boundaries
   wind one way, holes the other, and both become subpaths of one
   `fill-rule="evenodd"` path per layer. At saddle vertices
   (diagonally touching pixels) the walk prefers the sharpest right
   turn, keeping the pixels as separate loops rather than a
   figure-eight. Vertices sit on pixel-grid corners, so traced area
   equals pixel count before fitting.
5. **Corner pinning + smoothing**: corners are detected by
   deflection measured over a window of boundary (a staircase step
   deflects 90° locally but ~0 over a few px; a real corner
   deflects the same at any window on its edges). The staircase
   oscillation is then averaged out between pinned corners —
   without this, curve fitting chases pixel steps, whose amplitude
   exceeds any sane tolerance, and collapses to line segments.
6. **Simplification**: Douglas–Peucker at `--tolerance`.
7. **Curve fitting**: each span between corners is fitted with
   Schneider-style least-squares cubic Béziers (chord-length
   parameterisation, one Newton reparameterisation round), splitting
   at the worst-fitting point until the fit is within
   `--tolerance`. A span whose points all lie within tolerance of
   its chord becomes a straight line, which is what keeps straight
   edges straight. End tangents follow the corner edges, so corners
   stay sharp; split joins are tangent-continuous.

Colour mode (`--colors=N`): deterministic k-means quantization over
a colour histogram (farthest-point seeding weighted by population,
so flat clipart gets its exact colours back and a lone outlier
pixel never claims a palette slot; very colourful images are
pre-binned to 5 bits per channel). Every pixel joins its nearest
palette colour; the largest colour becomes a background `<rect>`
and the rest trace as layers, largest first, so smaller details
paint over the seams where independently fitted neighbours meet.
Semi-transparent pixels (alpha < 128) join no layer.

Output is sorted stably (contours topmost-then-leftmost, layers by
area) and coordinates are printed trimmed to two decimals. The SVG
carries an XML comment with the parameters used, for provenance.

## Using traced art in comic panels

`--lua` emits a snippet in the `lua/comic.lua` idiom — an art
function with the same `(cx, cy, s)` convention as the built-in
`comic.art.*` functions (centre x, feet y, scale; at `s=1` the art
fits a 1600×900 box on the 1920×1080 panel):

```sh
akvarelo trace drawing.png drawing.lua --lua --turdsize=8
```

Paste the snippet into a comic script, then either use it directly
as panel art or call it inside your own art function to stage it
next to other drawing:

```lua
c.panel{ art = traced_art, caption = "Traced, not embedded!" }
-- or:  art = function() traced_art(700, GROUND, 0.9); c.art.zombie(1400, GROUND, 0.9) end
```

There is no filled-path drawing primitive yet (`rawpath` exists but
is `fill="none"`), so the snippet flattens the Béziers and draws
each contour with `poly()` + `set_bg()` — the same primitives
`comic.art.boat` uses — which means the house wobble applies and
traced art sits naturally next to hand-drawn art. Holes are cut
into their outer polygon with a retraced slit (opposite winding),
so the nonzero fill leaves them empty; the slit is anchored at the
nearest boundary point and drawn at a finer stroke width, which
the snippet restores afterwards along with the panel default fill.
Colour traces emit one layer per colour, background included.

For decks and documents, trace to SVG and let the InQuire bridge
carry it: a traced SVG is a normal panel-art image, and
`akvarelo inquire` renders panel art to SVG images in the `.dj`
(see `docs/INQUIRE.md`). Tracing first and embedding the SVG keeps
the document resolution-independent where `image()` would embed
the raster.

## Worked example

Page 1 of the example comic, rendered by
`akvarelo comic examples/muso-kaj-zombioj.lua` (1240×1700, 189 KB
PNG), traced five ways:

| Settings | Contours | Segments | SVG |
|---|---|---|---|
| defaults (Otsu 155) | 670 | 6088 | 83 KB |
| `--tolerance=0.15` | 670 | 8375 | 113 KB |
| `--tolerance=2 --turdsize=20` | 589 | 3116 | 39 KB |
| `--alphamax=0` (polygon) | 670 | 7680 | 75 KB |
| `--colors=4` | 5054 (3 layers + bg) | 24539 | 284 KB |

The default mono trace keeps every balloon, panel border and glyph;
most contours are lettering, which is why `--turdsize=20` drops
few of them. `--colors=4` separates the paper, ink, SFX red and
fills into flat layers. Synthetic-shape accuracy (tests):
a filled circle traces to 5 cubics at IoU 0.995 against the source
mask, a ring (hole included) 0.991, a rectangle exactly 4 line
segments at IoU 1.0.

## Limitations, honestly

- **It traces regions, not strokes.** Like potrace, this is a
  silhouette/region tracer: a pen line becomes a thin filled shape
  with two boundaries, not a centreline path with a stroke width.
  Centreline tracing for line art (skeletonize, then fit) is a
  different algorithm and a possible next step.
- **Thresholding is global.** Uneven lighting, shadows and
  gradients split where they split; Otsu finds the best single cut,
  not a local one. Adaptive/local thresholding would help scans of
  book pages.
- **Colour seams.** Each colour layer is fitted independently, so
  neighbouring layers can leave hairline gaps or overlaps along
  shared boundaries. Largest-first painting over a background rect
  hides most of it; a shared-boundary (topological) tracer would
  eliminate it.
- **Photos posterize.** `--colors` on a photograph gives flat
  bands and, at high `N` with grain, a great many small contours.
  Raise `--turdsize` with `N`. This is a look, not a defect — but
  it is not photo vectorization in the Illustrator sense.
- **Small features round off.** Smoothing and simplification are
  pixel-scale operations; details under ~3 px (serifs at small
  sizes, distant eyes) soften or vanish into `--turdsize`. Trace
  the largest source you have and `--scale` the output.
- **Lua output is flattened.** The snippet carries polygons, not
  Béziers, because the drawing primitives have no filled path. A
  `filledpath(d, fill, x, y, scale)` primitive in `luabridge.go`
  would let the snippet carry the exact curves (and drop the slit
  trick for holes); the SVG output already has them.
- **Versus potrace proper:** potrace's optimal-polygon stage and
  curve optimisation produce somewhat fewer segments on noisy
  input, and it has decades of edge-case tuning. This tracer is in
  the same quality class on clean art (single-digit cubics for a
  circle, exact rectangles, faithful silhouettes), is deterministic
  and dependency-free, and speaks Akvarelo (Lua panels, colour
  layers, Otsu by default). If a system potrace is installed, the
  drawing tool can still use it.

## Next steps

- Centreline tracing mode for line art and handwriting.
- A `filledpath` Lua primitive, and `--lua` emitting exact Béziers.
- Wire the drawing tool's auto-trace (`draw.go`) to this engine so
  it works without a system potrace.
- Adaptive thresholding for uneven scans; `--blur` pre-smoothing
  for grainy sources (cheaper than a huge `--turdsize`).
- Shared-boundary colour tracing to remove layer seams.
