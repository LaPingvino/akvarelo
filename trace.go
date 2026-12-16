package main

// trace.go — a potrace-equivalent bitmap tracer, clean-room.
//
// Joop asked for "maybe a potrace equivalent to the toolkit" after
// wonky generated-art results: tracing real raster art (a photo, a
// hand drawing, clipart) into clean vector paths a comic panel can
// use, instead of embedding the raster or regenerating it. The
// drawing tool (draw.go) already shells out to an external potrace
// binary when one is installed; this is the built-in equivalent, so
// `akvarelo trace` works anywhere the binary does, deterministically
// and with no extra dependency.
//
// It is an independent implementation from the published algorithm
// ideas (threshold, despeckle, contour following, polygon
// simplification, corner detection, least-squares cubic fitting —
// the same family of techniques potrace popularised), written from
// scratch for this MIT codebase. No potrace source (GPL) was copied
// or consulted; the parameter names (turdsize, alphamax, tolerance)
// deliberately echo potrace's so existing intuition transfers, but
// the exact semantics are ours and documented in docs/TRACE.md.
//
// Pipeline (mono): decode -> luminance (alpha composited on white)
// -> threshold (fixed or Otsu) -> optional invert -> despeckle
// (drop foreground components and fill holes smaller than turdsize)
// -> crack-following contour extraction on the pixel grid (holes
// come out as opposite-winding subpaths) -> Douglas-Peucker
// simplification -> corner detection (alphamax) -> Schneider-style
// least-squares cubic Bézier fitting between corners, splitting
// spans until the fit is within tolerance -> SVG path (fill-rule
// evenodd) or a Lua snippet for comic panels.
//
// Colour mode (--colors=N) k-means quantizes the image to N
// colours and traces each colour as its own layer over a background
// rect of the largest colour. Flat clipart traces beautifully;
// photos posterize, which is sometimes exactly the look wanted.
//
// Everything is deterministic: fixed scan orders, stable sorting, no
// maps iterated for output, no randomness. Same input and flags,
// byte-identical output.

import (
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// traceOptions is the full knob set. The zero value is not usable;
// start from defaultTraceOptions.
type traceOptions struct {
	Threshold int     // 0..255, foreground is luminance < Threshold; -1 = Otsu auto
	Invert    bool    // trace the light side instead of the dark side
	TurdSize  int     // drop fg components / fill holes with area < TurdSize px
	AlphaMax  float64 // 0..1.3333 corner threshold; 0 = polygon (no curves)
	Tolerance float64 // max fit deviation, source px (simplify + curve fit)
	Scale     float64 // output coordinate multiplier (SVG only)
	Fill      string  // mono fill colour
	Colors    int     // 0 = mono silhouette; >=2 = k-means colour layers
}

func defaultTraceOptions() traceOptions {
	return traceOptions{
		Threshold: -1, // Otsu: hand drawings and clipart rarely sit at 50% grey
		TurdSize:  2,
		AlphaMax:  1.0,
		Tolerance: 0.5,
		Scale:     1,
		Fill:      "#000000",
	}
}

func (o traceOptions) validate() error {
	if o.Threshold < -1 || o.Threshold > 255 {
		return fmt.Errorf("--threshold must be 0..255 or auto, got %d", o.Threshold)
	}
	if o.TurdSize < 0 {
		return fmt.Errorf("--turdsize must be >= 0, got %d", o.TurdSize)
	}
	if o.AlphaMax < 0 || o.AlphaMax > 1.3333 {
		return fmt.Errorf("--alphamax must be 0..1.3333, got %g", o.AlphaMax)
	}
	if o.Tolerance <= 0 {
		return fmt.Errorf("--tolerance must be > 0, got %g", o.Tolerance)
	}
	if o.Scale <= 0 {
		return fmt.Errorf("--scale must be > 0, got %g", o.Scale)
	}
	if o.Colors == 1 || o.Colors < 0 || o.Colors > 64 {
		return fmt.Errorf("--colors must be 0 (mono) or 2..64, got %d", o.Colors)
	}
	if o.Colors > 0 && o.Invert {
		return fmt.Errorf("--invert does not apply with --colors (each colour is its own layer)")
	}
	if !validTraceFill(o.Fill) {
		return fmt.Errorf("--fill %q is not a plain colour (#rgb, #rrggbb or a colour name)", o.Fill)
	}
	return nil
}

// validTraceFill keeps the fill a plain colour so it can be dropped
// into an SVG attribute / Lua string without escaping surprises.
func validTraceFill(s string) bool {
	if s == "" || len(s) > 32 {
		return false
	}
	for _, r := range s {
		ok := r == '#' || r == '(' || r == ')' || r == ',' || r == '%' || r == '.' || r == ' ' ||
			(r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
		if !ok {
			return false
		}
	}
	return true
}

// tracePoint is a point in source-image pixel coordinates. Contour
// vertices sit on pixel-grid corners, so a filled pixel (x,y) spans
// (x,y)..(x+1,y+1) and the traced area equals the pixel count.
type tracePoint struct{ X, Y float64 }

func (p tracePoint) sub(q tracePoint) tracePoint { return tracePoint{p.X - q.X, p.Y - q.Y} }
func (p tracePoint) add(q tracePoint) tracePoint { return tracePoint{p.X + q.X, p.Y + q.Y} }
func (p tracePoint) scale(k float64) tracePoint  { return tracePoint{p.X * k, p.Y * k} }
func (p tracePoint) dot(q tracePoint) float64    { return p.X*q.X + p.Y*q.Y }
func (p tracePoint) cross(q tracePoint) float64  { return p.X*q.Y - p.Y*q.X }
func (p tracePoint) len() float64                { return math.Hypot(p.X, p.Y) }
func (p tracePoint) dist(q tracePoint) float64   { return p.sub(q).len() }
func (p tracePoint) unit() tracePoint {
	if l := p.len(); l > 0 {
		return p.scale(1 / l)
	}
	return tracePoint{}
}

// traceSeg is one path segment ending at P1. Line segments ignore
// C1/C2; cubic segments use them as control points. The segment
// starts where the previous one ended (or at the contour start).
type traceSeg struct {
	Line   bool
	C1, C2 tracePoint
	P1     tracePoint
}

// traceContour is one closed subpath: an outer boundary or a hole.
// Area is the signed pixel-grid area before fitting (positive for
// outer boundaries, negative for holes, in y-down coordinates).
type traceContour struct {
	Start tracePoint
	Segs  []traceSeg
	Hole  bool
	Area  float64
}

type traceLayer struct {
	Fill     string
	Contours []traceContour
}

type traceResult struct {
	W, H      int
	Layers    []traceLayer
	Backfill  string // colour-mode background rect fill; "" = none
	Threshold int    // threshold actually used (mono); -1 in colour mode
	Palette   []string
}

func (r *traceResult) counts() (contours, segments int) {
	for _, l := range r.Layers {
		contours += len(l.Contours)
		for _, c := range l.Contours {
			segments += len(c.Segs)
		}
	}
	return
}

// --- image -> mask -------------------------------------------------

// tracePixels flattens an image to per-pixel 8-bit RGB composited on
// white (so transparency reads as paper) plus an alpha channel.
// image.Image.RGBA() is alpha-premultiplied, which makes compositing
// on white a plain addition.
func tracePixels(img image.Image) (w, h int, r, g, b, a []uint8) {
	bounds := img.Bounds()
	w, h = bounds.Dx(), bounds.Dy()
	r = make([]uint8, w*h)
	g = make([]uint8, w*h)
	b = make([]uint8, w*h)
	a = make([]uint8, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r16, g16, b16, a16 := img.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
			white := 65535 - a16
			i := y*w + x
			r[i] = uint8((r16 + white) >> 8)
			g[i] = uint8((g16 + white) >> 8)
			b[i] = uint8((b16 + white) >> 8)
			a[i] = uint8(a16 >> 8)
		}
	}
	return
}

func traceLuminance(r, g, b uint8) uint8 {
	return uint8((299*int(r) + 587*int(g) + 114*int(b) + 500) / 1000)
}

// otsuThreshold picks the threshold maximising between-class
// variance of the luminance histogram. Ties (a pure black/white
// image ties everywhere between the two spikes) resolve to the
// middle of the tied range. A uniform image has no split: dark
// uniform counts as all foreground, light uniform as none.
func otsuThreshold(hist [256]int, total int) int {
	sum := 0.0
	for i, n := range hist {
		sum += float64(i) * float64(n)
	}
	best := -1.0
	bestLo, bestHi := 0, 0
	w0, sum0 := 0, 0.0
	for t := 0; t < 256; t++ {
		w0 += hist[t]
		sum0 += float64(t) * float64(hist[t])
		w1 := total - w0
		if w0 == 0 || w1 == 0 {
			continue
		}
		m0 := sum0 / float64(w0)
		m1 := (sum - sum0) / float64(w1)
		between := float64(w0) * float64(w1) * (m0 - m1) * (m0 - m1)
		// Foreground is luminance < threshold, so a split after
		// grey level t means threshold t+1.
		if between > best+1e-9 {
			best, bestLo, bestHi = between, t+1, t+1
		} else if between > best-1e-9 {
			bestHi = t + 1
		}
	}
	if best < 0 {
		// Uniform image: find its single grey level.
		for i, n := range hist {
			if n > 0 {
				if i > 127 {
					return i // nothing is darker than itself: empty
				}
				return i + 1 // everything is foreground
			}
		}
		return 128
	}
	return (bestLo + bestHi) / 2
}

// despeckle removes foreground components smaller than turdsize and
// fills background holes (components not touching the border)
// smaller than turdsize — the dust and pinholes of a scan.
// Foreground connectivity is 8-way (a diagonal pen stroke is one
// component), background 4-way, the consistent dual pairing.
func despeckle(mask []bool, w, h, turdsize int) {
	if turdsize <= 1 {
		return
	}
	// Foreground speckles.
	for _, comp := range traceComponents(mask, w, h, true, true) {
		if len(comp) < turdsize {
			for _, i := range comp {
				mask[i] = false
			}
		}
	}
	// Background holes.
	for _, comp := range traceComponents(mask, w, h, false, false) {
		if len(comp) >= turdsize {
			continue
		}
		touchesBorder := false
		for _, i := range comp {
			x, y := i%w, i/w
			if x == 0 || y == 0 || x == w-1 || y == h-1 {
				touchesBorder = true
				break
			}
		}
		if !touchesBorder {
			for _, i := range comp {
				mask[i] = true
			}
		}
	}
}

// traceComponents returns the connected components of cells equal to
// want, in scan order of their first cell. eight selects diagonal
// neighbours too.
func traceComponents(mask []bool, w, h int, want, eight bool) [][]int {
	seen := make([]bool, w*h)
	var comps [][]int
	var stack []int
	for start := 0; start < w*h; start++ {
		if seen[start] || mask[start] != want {
			continue
		}
		var comp []int
		stack = append(stack[:0], start)
		seen[start] = true
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			comp = append(comp, i)
			x, y := i%w, i/w
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if dx == 0 && dy == 0 {
						continue
					}
					if !eight && dx != 0 && dy != 0 {
						continue
					}
					nx, ny := x+dx, y+dy
					if nx < 0 || ny < 0 || nx >= w || ny >= h {
						continue
					}
					j := ny*w + nx
					if !seen[j] && mask[j] == want {
						seen[j] = true
						stack = append(stack, j)
					}
				}
			}
		}
		comps = append(comps, comp)
	}
	return comps
}

// --- contour extraction --------------------------------------------

// traceContours follows the cracks between foreground and background
// pixels. Every foreground pixel contributes a directed edge along
// each side facing background, directed so the foreground stays on
// the walker's right: outer boundaries then wind clockwise (positive
// signed area in y-down coordinates) and holes counter-clockwise.
// Edges chain into closed loops; at a saddle vertex (two foreground
// pixels touching diagonally) the walk prefers the sharpest right
// turn, which keeps the two pixels as separate loops instead of a
// figure-eight. A boundary that pinches through one vertex likewise
// comes out as two loops sharing the vertex — same fill, cleaner
// paths.
func traceContours(mask []bool, w, h int) [][]tracePoint {
	// Directions 0..3 = E, S, W, N (y down, so +1 is a right turn).
	dx := [4]int{1, 0, -1, 0}
	dy := [4]int{0, 1, 0, -1}
	type edge struct{ v, dir int } // v = vertex index y*(w+1)+x
	outgoing := map[int][4]bool{}
	var edges []edge
	add := func(x, y, dir int) {
		v := y*(w+1) + x
		dirs := outgoing[v]
		dirs[dir] = true
		outgoing[v] = dirs
		edges = append(edges, edge{v, dir})
	}
	fg := func(x, y int) bool {
		return x >= 0 && y >= 0 && x < w && y < h && mask[y*w+x]
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if !mask[y*w+x] {
				continue
			}
			if !fg(x, y-1) {
				add(x, y, 0) // top side, walk east
			}
			if !fg(x+1, y) {
				add(x+1, y, 1) // right side, walk south
			}
			if !fg(x, y+1) {
				add(x+1, y+1, 2) // bottom side, walk west
			}
			if !fg(x-1, y) {
				add(x, y+1, 3) // left side, walk north
			}
		}
	}
	used := make(map[edge]bool, len(edges))
	var loops [][]tracePoint
	for _, start := range edges {
		if used[start] {
			continue
		}
		var pts []tracePoint
		v, dir := start.v, start.dir
		for {
			used[edge{v, dir}] = true
			pts = append(pts, tracePoint{float64(v % (w + 1)), float64(v / (w + 1))})
			vx, vy := v%(w+1)+dx[dir], v/(w+1)+dy[dir]
			v = vy*(w+1) + vx
			if v == start.v {
				break
			}
			// Next edge at this vertex: right turn, straight,
			// left turn, back — first one still unused.
			next := -1
			for _, cand := range [4]int{(dir + 1) % 4, dir, (dir + 3) % 4, (dir + 2) % 4} {
				if outgoing[v][cand] && !used[edge{v, cand}] {
					next = cand
					break
				}
			}
			if next < 0 {
				break // cannot happen on a closed crack network
			}
			dir = next
		}
		if len(pts) >= 4 {
			loops = append(loops, pts)
		}
	}
	// Stable output order: topmost, then leftmost, then largest.
	sort.SliceStable(loops, func(i, j int) bool {
		ai, aj := loops[i], loops[j]
		mini, minj := ai[0], aj[0]
		for _, p := range ai {
			if p.Y < mini.Y || (p.Y == mini.Y && p.X < mini.X) {
				mini = p
			}
		}
		for _, p := range aj {
			if p.Y < minj.Y || (p.Y == minj.Y && p.X < minj.X) {
				minj = p
			}
		}
		if mini != minj {
			if mini.Y != minj.Y {
				return mini.Y < minj.Y
			}
			return mini.X < minj.X
		}
		return math.Abs(signedArea(ai)) > math.Abs(signedArea(aj))
	})
	return loops
}

func signedArea(pts []tracePoint) float64 {
	sum := 0.0
	for i, p := range pts {
		q := pts[(i+1)%len(pts)]
		sum += p.X*q.Y - q.X*p.Y
	}
	return sum / 2
}

// --- simplification + curve fitting --------------------------------

// dropCollinear removes vertices lying on a straight run, so a
// rectangle contour is its four corners before anything else runs.
func dropCollinear(pts []tracePoint) []tracePoint {
	n := len(pts)
	if n <= 3 {
		return pts
	}
	var out []tracePoint
	for i, p := range pts {
		prev := pts[(i+n-1)%n]
		next := pts[(i+1)%n]
		if p.sub(prev).cross(next.sub(p)) != 0 {
			out = append(out, p)
		}
	}
	if len(out) < 3 {
		return pts
	}
	return out
}

// simplifyClosed is Douglas-Peucker for a closed loop: anchor at the
// vertex farthest from the centroid, split the loop into two chains
// at the vertex farthest from the anchor, simplify each chain.
func simplifyClosed(pts []tracePoint, eps float64) []tracePoint {
	n := len(pts)
	if n <= 4 {
		return pts
	}
	var centroid tracePoint
	for _, p := range pts {
		centroid = centroid.add(p)
	}
	centroid = centroid.scale(1 / float64(n))
	anchor, best := 0, -1.0
	for i, p := range pts {
		if d := p.dist(centroid); d > best {
			anchor, best = i, d
		}
	}
	far, best := anchor, -1.0
	for i, p := range pts {
		if d := p.dist(pts[anchor]); d > best {
			far, best = i, d
		}
	}
	chain := func(from, to int) []tracePoint {
		var c []tracePoint
		for i := from; ; i = (i + 1) % n {
			c = append(c, pts[i])
			if i == to {
				return c
			}
		}
	}
	s1 := douglasPeucker(chain(anchor, far), eps)
	s2 := douglasPeucker(chain(far, anchor), eps)
	out := append(s1[:len(s1)-1], s2[:len(s2)-1]...)
	if len(out) < 3 {
		return pts
	}
	return out
}

func douglasPeucker(pts []tracePoint, eps float64) []tracePoint {
	n := len(pts)
	if n <= 2 {
		return pts
	}
	keep := make([]bool, n)
	keep[0], keep[n-1] = true, true
	type span struct{ lo, hi int }
	stack := []span{{0, n - 1}}
	for len(stack) > 0 {
		s := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		worst, worstDist := -1, eps
		for i := s.lo + 1; i < s.hi; i++ {
			if d := pointSegDist(pts[i], pts[s.lo], pts[s.hi]); d > worstDist {
				worst, worstDist = i, d
			}
		}
		if worst >= 0 {
			keep[worst] = true
			stack = append(stack, span{s.lo, worst}, span{worst, s.hi})
		}
	}
	var out []tracePoint
	for i, p := range pts {
		if keep[i] {
			out = append(out, p)
		}
	}
	return out
}

func pointSegDist(p, a, b tracePoint) float64 {
	ab := b.sub(a)
	if l2 := ab.dot(ab); l2 > 0 {
		t := math.Max(0, math.Min(1, p.sub(a).dot(ab)/l2))
		return p.dist(a.add(ab.scale(t)))
	}
	return p.dist(a)
}

// cornerThresholdDeg maps alphamax to the deflection angle (degrees)
// at or above which a simplified vertex stays a sharp corner.
// alphamax 0 is polygon mode (handled by the caller), 1 (default)
// keeps deflections of 75 degrees and up — rectangle corners stay,
// a 20-gon circle (18 degree deflections) smooths — and 1.3333
// smooths everything short of a near-reversal.
func cornerThresholdDeg(alphamax float64) float64 {
	return 15 + 60*alphamax
}

// detectCorners returns indices of vertices whose deflection over a
// window of boundary (arc length, px) meets the alphamax threshold.
// Measuring over a window, not to immediate neighbours, is what
// separates shape corners from pixel staircase: a staircase step
// deflects 90 degrees locally but ~0 over a few pixels, while a
// real corner deflects the same at any window staying on its edges.
func detectCorners(pts []tracePoint, threshold, window float64) []int {
	n := len(pts)
	if n < 3 {
		return nil
	}
	neighbour := func(i, step int) tracePoint {
		for walked, j := 0.0, i; ; {
			next := (j + step + n) % n
			walked += pts[next].dist(pts[j])
			j = next
			if walked >= window || j == i {
				return pts[j]
			}
		}
	}
	var corners []int
	for i, p := range pts {
		in := p.sub(neighbour(i, -1))
		out := neighbour(i, +1).sub(p)
		deflection := math.Atan2(math.Abs(in.cross(out)), in.dot(out)) * 180 / math.Pi
		if deflection >= threshold {
			corners = append(corners, i)
		}
	}
	return corners
}

// smoothLoop averages the staircase oscillation out of a contour:
// two box-average passes over a window of boundary arc length,
// with detected corners pinned and spans smoothed independently so
// smoothing never crosses a corner. Without this, curve fitting
// chases pixel steps (their amplitude exceeds any sane tolerance)
// and collapses to line segments. The window scales down for small
// contours so a tiny dot is not averaged away.
func smoothLoop(pts []tracePoint, corners []int) []tracePoint {
	n := len(pts)
	if n <= 4 {
		return pts
	}
	perimeter := 0.0
	for i, p := range pts {
		perimeter += p.dist(pts[(i+1)%n])
	}
	window := math.Min(1.6, perimeter/60)
	if window < 0.3 {
		return pts
	}
	if len(corners) == 0 {
		return smoothChain(pts, true, window)
	}
	out := append([]tracePoint{}, pts...)
	for ci, from := range corners {
		to := corners[(ci+1)%len(corners)]
		var idx []int
		for i := from; ; i = (i + 1) % n {
			idx = append(idx, i)
			if i == to && len(idx) > 1 {
				break
			}
		}
		if len(idx) <= 2 {
			continue
		}
		chain := make([]tracePoint, len(idx))
		for k, i := range idx {
			chain[k] = pts[i]
		}
		smoothed := smoothChain(chain, false, window)
		for k, i := range idx {
			out[i] = smoothed[k]
		}
	}
	return out
}

// smoothChain box-averages a chain over ±window arc length, twice.
// Open chains keep their endpoints (corners) fixed. Prefix sums and
// sliding window bounds keep it linear.
func smoothChain(chain []tracePoint, closed bool, window float64) []tracePoint {
	n := len(chain)
	if n <= 2 {
		return chain
	}
	pts := chain
	for pass := 0; pass < 2; pass++ {
		// Cumulative arc length; closed chains are duplicated so
		// windows can wrap.
		m := n
		if closed {
			m = 2 * n
		}
		cum := make([]float64, m)
		ext := make([]tracePoint, m)
		for i := 0; i < m; i++ {
			ext[i] = pts[i%n]
			if i > 0 {
				cum[i] = cum[i-1] + ext[i].dist(ext[i-1])
			}
		}
		prefix := make([]tracePoint, m+1)
		for i := 0; i < m; i++ {
			prefix[i+1] = prefix[i].add(ext[i])
		}
		out := make([]tracePoint, n)
		lo, hi := 0, 0
		for i := 0; i < n; i++ {
			center := i
			if closed {
				center = i + n // work in the duplicated middle copy
			}
			if lo < center-n {
				lo = center - n
			}
			for lo < center && cum[center]-cum[lo] > window {
				lo++
			}
			if hi < center {
				hi = center
			}
			for hi+1 < m && cum[hi+1]-cum[center] <= window {
				hi++
			}
			for hi > center && cum[hi]-cum[center] > window {
				hi--
			}
			count := float64(hi - lo + 1)
			out[i] = prefix[hi+1].sub(prefix[lo]).scale(1 / count)
		}
		if !closed {
			out[0], out[n-1] = pts[0], pts[n-1]
		}
		pts = out
	}
	return pts
}

// fitContour turns one pixel-grid loop into line/cubic segments:
// pin corners, smooth the staircase away, simplify, then fit each
// span between corners.
func fitContour(loop []tracePoint, opts traceOptions) traceContour {
	area := signedArea(loop)
	raw := dropCollinear(loop)
	window := math.Max(3, 4*opts.Tolerance)
	threshold := cornerThresholdDeg(opts.AlphaMax)
	pinThreshold := threshold
	if opts.AlphaMax == 0 {
		// Polygon mode still smooths the staircase; only the
		// final segments are straight.
		pinThreshold = cornerThresholdDeg(1)
	}
	smoothed := smoothLoop(raw, detectCorners(raw, pinThreshold, window))
	pts := simplifyClosed(smoothed, math.Max(opts.Tolerance, 0.05))
	contour := traceContour{Hole: area < 0, Area: area}
	n := len(pts)
	if opts.AlphaMax == 0 || n <= 3 {
		// Polygon mode: the simplified loop as straight segments.
		contour.Start = pts[0]
		for i := 1; i <= n; i++ {
			contour.Segs = append(contour.Segs, traceSeg{Line: true, P1: pts[i%n]})
		}
		return contour
	}
	corners := detectCorners(pts, threshold, window)
	if len(corners) == 0 {
		// One smooth closed span; start at the first vertex with
		// its central-difference tangent at both ends.
		chain := append(append([]tracePoint{}, pts...), pts[0])
		tangent := pts[1].sub(pts[n-1]).unit()
		contour.Start = pts[0]
		contour.Segs = fitSpan(chain, tangent, tangent, opts.Tolerance, 0)
		return contour
	}
	contour.Start = pts[corners[0]]
	for ci, from := range corners {
		to := corners[(ci+1)%len(corners)]
		var chain []tracePoint
		for i := from; ; i = (i + 1) % n {
			chain = append(chain, pts[i])
			if i == to && len(chain) > 1 {
				break
			}
		}
		// Tangents leave/enter the corner along its own edges, so
		// the corner stays sharp; interior joins are smoothed by
		// fitSpan's split tangents.
		t0 := chain[1].sub(chain[0]).unit()
		t1 := chain[len(chain)-1].sub(chain[len(chain)-2]).unit()
		contour.Segs = append(contour.Segs, fitSpan(chain, t0, t1, opts.Tolerance, 0)...)
	}
	return contour
}

// fitSpan fits a chain of points (both endpoints included) with
// lines and cubics whose end tangents are t0/t1, splitting at the
// worst-fitting point until every span is within tolerance. A span
// whose points all lie within tolerance of its chord is a line —
// that is what keeps straight edges straight even when the pixel
// staircase wobbles along them.
func fitSpan(pts []tracePoint, t0, t1 tracePoint, tolerance float64, depth int) []traceSeg {
	last := pts[len(pts)-1]
	if len(pts) == 2 {
		return []traceSeg{{Line: true, P1: last}}
	}
	maxChord := 0.0
	for _, p := range pts[1 : len(pts)-1] {
		maxChord = math.Max(maxChord, pointSegDist(p, pts[0], last))
	}
	if maxChord <= tolerance {
		return []traceSeg{{Line: true, P1: last}}
	}
	if depth > 24 {
		// Give up fitting and walk the points: still within the
		// simplification tolerance of the original boundary.
		var segs []traceSeg
		for _, p := range pts[1:] {
			segs = append(segs, traceSeg{Line: true, P1: p})
		}
		return segs
	}
	seg, worst, worstErr := fitCubic(pts, t0, t1)
	if worstErr <= tolerance {
		return []traceSeg{seg}
	}
	if worst <= 0 || worst >= len(pts)-1 {
		worst = len(pts) / 2
	}
	tangent := pts[worst+1].sub(pts[worst-1]).unit()
	left := fitSpan(pts[:worst+1], t0, tangent, tolerance, depth+1)
	right := fitSpan(pts[worst:], tangent, t1, tolerance, depth+1)
	return append(left, right...)
}

// fitCubic is Schneider's least-squares cubic fit: chord-length
// parameterisation, solve for the two control-point distances along
// the end tangents, one Newton reparameterisation round, refit.
// Returns the segment, the worst-fitting point index and its error.
func fitCubic(pts []tracePoint, t0, t1 tracePoint) (traceSeg, int, float64) {
	n := len(pts)
	u := make([]float64, n)
	for i := 1; i < n; i++ {
		u[i] = u[i-1] + pts[i].dist(pts[i-1])
	}
	if u[n-1] == 0 {
		return traceSeg{Line: true, P1: pts[n-1]}, 0, 0
	}
	for i := range u {
		u[i] /= u[n-1]
	}
	var seg traceSeg
	for round := 0; round < 2; round++ {
		seg = solveCubic(pts, u, t0, t1)
		if round == 0 {
			for i := 1; i < n-1; i++ {
				u[i] = newtonParam(seg, pts[0], pts[i], u[i])
			}
		}
	}
	worst, worstErr := 0, 0.0
	for i := 1; i < n-1; i++ {
		if err := cubicAt(seg, pts[0], u[i]).dist(pts[i]); err > worstErr {
			worst, worstErr = i, err
		}
	}
	return seg, worst, worstErr
}

func solveCubic(pts []tracePoint, u []float64, t0, t1 tracePoint) traceSeg {
	p0, p3 := pts[0], pts[len(pts)-1]
	var c00, c01, c11, x0, x1 float64
	for i, p := range pts {
		uu := u[i]
		b0 := (1 - uu) * (1 - uu) * (1 - uu)
		b1 := 3 * (1 - uu) * (1 - uu) * uu
		b2 := 3 * (1 - uu) * uu * uu
		b3 := uu * uu * uu
		a1 := t0.scale(b1)  // control1 = p0 + alpha1*t0
		a2 := t1.scale(-b2) // control2 = p3 - alpha2*t1
		tmp := p.sub(p0.scale(b0 + b1)).sub(p3.scale(b2 + b3))
		c00 += a1.dot(a1)
		c01 += a1.dot(a2)
		c11 += a2.dot(a2)
		x0 += a1.dot(tmp)
		x1 += a2.dot(tmp)
	}
	det := c00*c11 - c01*c01
	chord := p0.dist(p3)
	alpha1, alpha2 := chord/3, chord/3
	if math.Abs(det) > 1e-12 {
		alpha1 = (x0*c11 - x1*c01) / det
		alpha2 = (c00*x1 - c01*x0) / det
	}
	// A negative or runaway alpha means the tangents fight the data
	// (span too curvy for one cubic); fall back to a tame guess and
	// let the error check split the span.
	if alpha1 <= 0 || alpha2 <= 0 || alpha1 > 2*chord+1 || alpha2 > 2*chord+1 {
		alpha1, alpha2 = chord/3, chord/3
	}
	return traceSeg{
		C1: p0.add(t0.scale(alpha1)),
		C2: p3.sub(t1.scale(alpha2)),
		P1: p3,
	}
}

func cubicAt(seg traceSeg, p0 tracePoint, u float64) tracePoint {
	b0 := (1 - u) * (1 - u) * (1 - u)
	b1 := 3 * (1 - u) * (1 - u) * u
	b2 := 3 * (1 - u) * u * u
	b3 := u * u * u
	return p0.scale(b0).add(seg.C1.scale(b1)).add(seg.C2.scale(b2)).add(seg.P1.scale(b3))
}

func newtonParam(seg traceSeg, p0, p tracePoint, u float64) float64 {
	// One Newton step on |B(u)-p|^2, clamped to [0,1].
	b := cubicAt(seg, p0, u)
	d1 := seg.C1.sub(p0).scale(3 * (1 - u) * (1 - u)).
		add(seg.C2.sub(seg.C1).scale(6 * (1 - u) * u)).
		add(seg.P1.sub(seg.C2).scale(3 * u * u))
	d2 := seg.C1.scale(2).sub(p0).sub(seg.C2).scale(6 * (1 - u)).
		add(seg.P1.sub(seg.C2.scale(2)).add(seg.C1).scale(6 * u))
	diff := b.sub(p)
	denom := d1.dot(d1) + diff.dot(d2)
	if denom == 0 {
		return u
	}
	return math.Max(0, math.Min(1, u-diff.dot(d1)/denom))
}

// flattenContour samples a fitted contour into a polygon (for the
// Lua poly() snippet and for tests rasterising the result back).
// Cubics subdivide until flat within eps.
func flattenContour(c traceContour, eps float64) []tracePoint {
	pts := []tracePoint{c.Start}
	cur := c.Start
	for _, seg := range c.Segs {
		if seg.Line {
			pts = append(pts, seg.P1)
		} else {
			flattenCubic(cur, seg, eps, 0, &pts)
		}
		cur = seg.P1
	}
	// The last point closes back on the start; drop the duplicate.
	if len(pts) > 1 && pts[len(pts)-1].dist(pts[0]) < 1e-9 {
		pts = pts[:len(pts)-1]
	}
	return pts
}

func flattenCubic(p0 tracePoint, seg traceSeg, eps float64, depth int, pts *[]tracePoint) {
	flat := math.Max(pointSegDist(seg.C1, p0, seg.P1), pointSegDist(seg.C2, p0, seg.P1))
	if flat <= eps || depth > 16 {
		*pts = append(*pts, seg.P1)
		return
	}
	// de Casteljau split at u=0.5.
	m01 := p0.add(seg.C1).scale(0.5)
	m12 := seg.C1.add(seg.C2).scale(0.5)
	m23 := seg.C2.add(seg.P1).scale(0.5)
	m012 := m01.add(m12).scale(0.5)
	m123 := m12.add(m23).scale(0.5)
	mid := m012.add(m123).scale(0.5)
	flattenCubic(p0, traceSeg{C1: m01, C2: m012, P1: mid}, eps, depth+1, pts)
	flattenCubic(mid, traceSeg{C1: m123, C2: m23, P1: seg.P1}, eps, depth+1, pts)
}

// --- colour quantization -------------------------------------------

type traceRGB struct{ r, g, b uint8 }

func (c traceRGB) hex() string { return fmt.Sprintf("#%02x%02x%02x", c.r, c.g, c.b) }

// quantizePalette reduces sampled pixels to at most n colours with
// deterministic k-means over a colour histogram. Seeding is
// farthest-point weighted by population (first seed: the commonest
// colour; each next seed maximises count x squared distance to the
// seeds so far), so flat clipart gets its exact colours back and a
// lone outlier pixel never claims a palette slot. Lloyd iterations
// then run to convergence (max 64). No randomness anywhere: ties
// break by sorted colour order, so the palette is reproducible.
// Images with very many distinct colours are pre-binned to 5 bits
// per channel to bound the work.
func quantizePalette(samples []traceRGB, n int) []traceRGB {
	if len(samples) == 0 {
		return nil
	}
	type entry struct {
		r, g, b float64 // average colour of the bin
		count   int
	}
	hist := map[traceRGB]int{}
	for _, s := range samples {
		hist[s]++
	}
	var entries []entry
	if len(hist) <= 8192 {
		keys := make([]traceRGB, 0, len(hist))
		for k := range hist {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			if keys[i].r != keys[j].r {
				return keys[i].r < keys[j].r
			}
			if keys[i].g != keys[j].g {
				return keys[i].g < keys[j].g
			}
			return keys[i].b < keys[j].b
		})
		for _, k := range keys {
			entries = append(entries, entry{float64(k.r), float64(k.g), float64(k.b), hist[k]})
		}
	} else {
		type bin struct{ sr, sg, sb, count int }
		bins := map[[3]uint8]*bin{}
		for _, s := range samples {
			key := [3]uint8{s.r >> 3, s.g >> 3, s.b >> 3}
			bn := bins[key]
			if bn == nil {
				bn = &bin{}
				bins[key] = bn
			}
			bn.sr += int(s.r)
			bn.sg += int(s.g)
			bn.sb += int(s.b)
			bn.count++
		}
		keys := make([][3]uint8, 0, len(bins))
		for k := range bins {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			for c := 0; c < 3; c++ {
				if keys[i][c] != keys[j][c] {
					return keys[i][c] < keys[j][c]
				}
			}
			return false
		})
		for _, k := range keys {
			bn := bins[k]
			m := float64(bn.count)
			entries = append(entries, entry{float64(bn.sr) / m, float64(bn.sg) / m, float64(bn.sb) / m, bn.count})
		}
	}
	if n > len(entries) {
		n = len(entries)
	}
	dist2 := func(e entry, c [3]float64) float64 {
		dr, dg, db := e.r-c[0], e.g-c[1], e.b-c[2]
		return dr*dr + dg*dg + db*db
	}
	// Farthest-point seeding, population-weighted.
	centroids := make([][3]float64, 0, n)
	{
		best := 0
		for i, e := range entries {
			if e.count > entries[best].count {
				best = i
			}
		}
		e := entries[best]
		centroids = append(centroids, [3]float64{e.r, e.g, e.b})
	}
	for len(centroids) < n {
		best, bestScore := -1, -1.0
		for i, e := range entries {
			nearest := math.Inf(1)
			for _, c := range centroids {
				nearest = math.Min(nearest, dist2(e, c))
			}
			if score := float64(e.count) * nearest; score > bestScore {
				best, bestScore = i, score
			}
		}
		e := entries[best]
		centroids = append(centroids, [3]float64{e.r, e.g, e.b})
	}
	// Lloyd iterations to convergence.
	assign := make([]int, len(entries))
	for iter := 0; iter < 64; iter++ {
		changed := false
		for i, e := range entries {
			best, bestDist := 0, math.Inf(1)
			for ci, c := range centroids {
				if d := dist2(e, c); d < bestDist {
					best, bestDist = ci, d
				}
			}
			if assign[i] != best {
				assign[i] = best
				changed = true
			}
		}
		sums := make([][3]float64, n)
		counts := make([]int, n)
		for i, e := range entries {
			ci := assign[i]
			sums[ci][0] += e.r * float64(e.count)
			sums[ci][1] += e.g * float64(e.count)
			sums[ci][2] += e.b * float64(e.count)
			counts[ci] += e.count
		}
		for ci := range centroids {
			if counts[ci] > 0 {
				m := float64(counts[ci])
				centroids[ci] = [3]float64{sums[ci][0] / m, sums[ci][1] / m, sums[ci][2] / m}
			}
		}
		if !changed && iter > 0 {
			break
		}
	}
	palette := make([]traceRGB, n)
	for i, c := range centroids {
		palette[i] = traceRGB{
			uint8(math.Max(0, math.Min(255, math.Round(c[0])))),
			uint8(math.Max(0, math.Min(255, math.Round(c[1])))),
			uint8(math.Max(0, math.Min(255, math.Round(c[2])))),
		}
	}
	return palette
}

// --- top level ------------------------------------------------------

// traceImage traces a decoded image. It is the whole engine; the CLI
// is a thin wrapper, and tests drive this directly.
func traceImage(img image.Image, opts traceOptions) (*traceResult, error) {
	if err := opts.validate(); err != nil {
		return nil, err
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("image is empty (%dx%d)", w, h)
	}
	if int64(w)*int64(h) > 1<<26 {
		return nil, fmt.Errorf("image is %dx%d; tracing is capped at %d pixels (downscale first)", w, h, 1<<26)
	}
	_, _, r, g, b, a := tracePixels(img)
	res := &traceResult{W: w, H: h, Threshold: -1}

	traceMask := func(mask []bool, fill string) traceLayer {
		despeckle(mask, w, h, opts.TurdSize)
		layer := traceLayer{Fill: fill}
		for _, loop := range traceContours(mask, w, h) {
			layer.Contours = append(layer.Contours, fitContour(loop, opts))
		}
		return layer
	}

	if opts.Colors == 0 {
		threshold := opts.Threshold
		if threshold < 0 {
			var hist [256]int
			for i := range r {
				hist[traceLuminance(r[i], g[i], b[i])]++
			}
			threshold = otsuThreshold(hist, w*h)
		}
		res.Threshold = threshold
		mask := make([]bool, w*h)
		for i := range r {
			fg := int(traceLuminance(r[i], g[i], b[i])) < threshold
			if opts.Invert {
				fg = !fg
			}
			// Fully transparent pixels are paper, never ink —
			// even inverted, where "light side" would claim them.
			if a[i] == 0 {
				fg = false
			}
			mask[i] = fg
		}
		res.Layers = []traceLayer{traceMask(mask, opts.Fill)}
		return res, nil
	}

	// Colour mode: k-means over opaque-ish pixels (deterministic
	// stride sample for very large images), assign every pixel to
	// its nearest palette colour, trace each colour as a layer.
	stride := 1
	for (w*h)/stride > 1<<18 {
		stride++
	}
	var samples []traceRGB
	for i := 0; i < w*h; i += stride {
		if a[i] >= 128 {
			samples = append(samples, traceRGB{r[i], g[i], b[i]})
		}
	}
	if len(samples) == 0 {
		return nil, fmt.Errorf("image has no opaque pixels to trace in colour mode")
	}
	palette := quantizePalette(samples, opts.Colors)
	assign := make([]int, w*h)
	counts := make([]int, len(palette))
	for i := range assign {
		if a[i] < 128 {
			assign[i] = -1
			continue
		}
		best, bestDist := 0, math.MaxInt
		for pi, pc := range palette {
			dr := int(r[i]) - int(pc.r)
			dg := int(g[i]) - int(pc.g)
			db := int(b[i]) - int(pc.b)
			if d := dr*dr + dg*dg + db*db; d < bestDist {
				best, bestDist = pi, d
			}
		}
		assign[i] = best
		counts[best]++
	}
	// Largest colour becomes the background rect; the rest trace as
	// layers, largest first so smaller details paint over seams.
	order := make([]int, len(palette))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return counts[order[i]] > counts[order[j]] })
	res.Backfill = palette[order[0]].hex()
	for _, pi := range order {
		res.Palette = append(res.Palette, palette[pi].hex())
	}
	for _, pi := range order[1:] {
		if counts[pi] == 0 {
			continue
		}
		mask := make([]bool, w*h)
		for i, v := range assign {
			mask[i] = v == pi
		}
		layer := traceMask(mask, palette[pi].hex())
		if len(layer.Contours) > 0 {
			res.Layers = append(res.Layers, layer)
		}
	}
	return res, nil
}

// --- SVG output -----------------------------------------------------

func traceNum(v float64) string {
	s := strconv.FormatFloat(v, 'f', 2, 64)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	if s == "-0" || s == "" {
		s = "0"
	}
	return s
}

// svg renders the result as a standalone SVG document. Coordinates
// are source pixels times Scale; one <path> per layer, subpaths for
// holes, fill-rule evenodd so hole winding never matters.
func (r *traceResult) svg(opts traceOptions, source string) string {
	var sb strings.Builder
	w := traceNum(float64(r.W) * opts.Scale)
	h := traceNum(float64(r.H) * opts.Scale)
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	fmt.Fprintf(&sb, "<!-- akvarelo trace %s: %s -->\n", source, opts.describe(r))
	fmt.Fprintf(&sb, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %s %s" width="%s" height="%s">`+"\n", w, h, w, h)
	if r.Backfill != "" {
		fmt.Fprintf(&sb, `<rect x="0" y="0" width="%s" height="%s" fill="%s"/>`+"\n", w, h, r.Backfill)
	}
	for _, layer := range r.Layers {
		if len(layer.Contours) == 0 {
			continue
		}
		var d strings.Builder
		for _, c := range layer.Contours {
			fmt.Fprintf(&d, "M%s %s", traceNum(c.Start.X*opts.Scale), traceNum(c.Start.Y*opts.Scale))
			for _, seg := range c.Segs {
				if seg.Line {
					fmt.Fprintf(&d, "L%s %s", traceNum(seg.P1.X*opts.Scale), traceNum(seg.P1.Y*opts.Scale))
				} else {
					fmt.Fprintf(&d, "C%s %s %s %s %s %s",
						traceNum(seg.C1.X*opts.Scale), traceNum(seg.C1.Y*opts.Scale),
						traceNum(seg.C2.X*opts.Scale), traceNum(seg.C2.Y*opts.Scale),
						traceNum(seg.P1.X*opts.Scale), traceNum(seg.P1.Y*opts.Scale))
				}
			}
			d.WriteString("Z")
		}
		fmt.Fprintf(&sb, `<path d="%s" fill="%s" fill-rule="evenodd"/>`+"\n", d.String(), layer.Fill)
	}
	sb.WriteString("</svg>\n")
	return sb.String()
}

func (o traceOptions) describe(r *traceResult) string {
	if o.Colors > 0 {
		return fmt.Sprintf("colors=%d turdsize=%d alphamax=%g tolerance=%g",
			o.Colors, o.TurdSize, o.AlphaMax, o.Tolerance)
	}
	thr := fmt.Sprintf("threshold=%d", r.Threshold)
	if o.Threshold < 0 {
		thr += " (otsu)"
	}
	if o.Invert {
		thr += " invert"
	}
	return fmt.Sprintf("%s turdsize=%d alphamax=%g tolerance=%g", thr, o.TurdSize, o.AlphaMax, o.Tolerance)
}

// --- Lua output -----------------------------------------------------

// luaSnippet renders the result as a comic-panel art function in the
// lua/comic.lua idiom: art functions take (cx, cy, s) — centre x,
// feet y, scale — and draw with the luabridge primitives. There is
// no filled-path primitive (rawpath exists but is fill="none"), so
// the snippet flattens the Béziers and draws each contour with
// poly() + set_bg(), the same primitives comic.art.boat uses; the
// panel's stroke group outlines it, and the house wobble applies,
// which suits traced art. Holes are bridged into their outer polygon
// (a degenerate cut in and back out, opposite winding) so the
// nonzero fill leaves them empty. The art is fitted into a
// 1600x900 box at s=1, centred on cx, feet at cy, like the
// built-in art functions.
func (r *traceResult) luaSnippet(opts traceOptions, source string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "-- Traced by `akvarelo trace %s --lua` (%s).\n", source, opts.describe(r))
	sb.WriteString(`-- Paste into a comic script and use as panel art:
--
--   c.panel{ art = traced_art, caption = "..." }
--
-- or call traced_art(cx, cy, s) inside your own art function to
-- place it next to other drawing (cx = centre x, cy = feet y,
-- s = scale; at s=1 it fits a 1600x900 box on the 1920x1080 panel).
-- Béziers are flattened to poly() points because the drawing
-- primitives have no filled-path call yet (rawpath is unfilled);
-- set_bg() picks each layer's fill and is restored afterwards.
local traced_art = function(cx, cy, s)
  cx = cx or CX
  cy = cy or GROUND
  s = s or 1
`)
	fit := math.Min(1600/float64(r.W), 900/float64(r.H))
	fmt.Fprintf(&sb, "  local k = s * %s -- fit %dx%d source into 1600x900\n", traceNum(fit), r.W, r.H)
	fmt.Fprintf(&sb, "  local x0, y0 = cx - %s * k, cy - %d * k\n", traceNum(float64(r.W)/2), r.H)
	sb.WriteString("  local layers = {\n")
	// Flattening tolerance: fine enough to keep the curve, coarse
	// enough that the panel wobble (±2.5px per point) reads as a
	// hand-drawn line rather than spikes.
	eps := math.Max(opts.Tolerance, math.Min(float64(r.W), float64(r.H))/350)
	writeLayer := func(fill string, polys [][]tracePoint) {
		fmt.Fprintf(&sb, "    { fill = %q, polys = {\n", fill)
		for _, poly := range polys {
			sb.WriteString("      {")
			for i, p := range poly {
				if i > 0 {
					sb.WriteString(",")
				}
				fmt.Fprintf(&sb, "%s,%s", traceNum(p.X), traceNum(p.Y))
			}
			sb.WriteString("},\n")
		}
		sb.WriteString("    } },\n")
	}
	if r.Backfill != "" {
		writeLayer(r.Backfill, [][]tracePoint{{
			{0, 0}, {float64(r.W), 0}, {float64(r.W), float64(r.H)}, {0, float64(r.H)},
		}})
	}
	for _, layer := range r.Layers {
		writeLayer(layer.Fill, luaPolys(layer.Contours, eps))
	}
	sb.WriteString(`  }
  stroke_width(2) -- traced outline + hole slits, finer than panel art
  for _, layer in ipairs(layers) do
    set_bg(layer.fill)
    for _, p in ipairs(layer.polys) do
      local a = {}
      for i = 1, #p, 2 do
        a[#a + 1] = x0 + p[i] * k
        a[#a + 1] = y0 + p[i + 1] * k
      end
      poly(unpack(a))
    end
  end
  stroke_width(3.5) -- back to the panel default stroke
  set_bg("#f5f0e8") -- back to the panel default fill
end
`)
	return sb.String()
}

// luaPolys flattens contours to polygons, cutting each hole into
// its outer polygon with a retraced slit: walk the outer boundary,
// detour around the hole (opposite winding) and back along the
// same slit, then continue. The slit is degenerate, so the nonzero
// fill poly() produces leaves the hole empty; chaining holes end
// to end instead would enclose real area between the bridges and
// fill it wrongly. Islands inside holes stay separate polygons;
// painting largest-first keeps them on top.
func luaPolys(contours []traceContour, eps float64) [][]tracePoint {
	type flat struct {
		pts  []tracePoint
		hole bool
		area float64
	}
	var outers, holes []flat
	for _, c := range contours {
		pts := douglasPeuckerClosed(flattenContour(c, eps), eps)
		if len(pts) < 3 {
			continue
		}
		f := flat{pts: pts, hole: c.Hole, area: signedArea(pts)}
		if c.Hole {
			holes = append(holes, f)
		} else {
			outers = append(outers, f)
		}
	}
	sort.SliceStable(outers, func(i, j int) bool {
		return math.Abs(outers[i].area) > math.Abs(outers[j].area)
	})
	// anchors[outer][vertex] = hole loops to detour into at that vertex
	anchors := make([]map[int][][]tracePoint, len(outers))
	for _, hole := range holes {
		// Smallest outer containing the hole's first point.
		best := -1
		for i, o := range outers {
			if pointInPolygon(hole.pts[0], o.pts) &&
				(best < 0 || math.Abs(o.area) < math.Abs(outers[best].area)) {
				best = i
			}
		}
		if best < 0 {
			continue // hole with no outer: nothing to cut it from
		}
		holePts := hole.pts
		if (hole.area > 0) == (outers[best].area > 0) {
			// Slit fill needs opposite winding to cancel.
			holePts = append([]tracePoint{}, holePts...)
			for i, j := 0, len(holePts)-1; i < j; i, j = i+1, j-1 {
				holePts[i], holePts[j] = holePts[j], holePts[i]
			}
		}
		// Anchor at the outer vertex nearest the hole, and rotate
		// the hole to start at its point nearest that vertex, so
		// the slit (which the panel stroke will draw) is short.
		anchor, anchorDist := 0, math.Inf(1)
		for i, p := range outers[best].pts {
			for _, q := range holePts {
				if d := p.dist(q); d < anchorDist {
					anchor, anchorDist = i, d
				}
			}
		}
		startAt, startDist := 0, math.Inf(1)
		for i, q := range holePts {
			if d := outers[best].pts[anchor].dist(q); d < startDist {
				startAt, startDist = i, d
			}
		}
		rotated := append(append([]tracePoint{}, holePts[startAt:]...), holePts[:startAt]...)
		if anchors[best] == nil {
			anchors[best] = map[int][][]tracePoint{}
		}
		anchors[best][anchor] = append(anchors[best][anchor], rotated)
	}
	polys := make([][]tracePoint, len(outers))
	for i, o := range outers {
		var poly []tracePoint
		for v, p := range o.pts {
			poly = append(poly, p)
			for _, hole := range anchors[i][v] {
				poly = append(poly, hole...)
				poly = append(poly, hole[0], p) // close hole, retrace slit
			}
		}
		polys[i] = poly
	}
	return polys
}

func douglasPeuckerClosed(pts []tracePoint, eps float64) []tracePoint {
	if len(pts) <= 4 {
		return pts
	}
	return simplifyClosed(pts, eps)
}

func pointInPolygon(p tracePoint, poly []tracePoint) bool {
	inside := false
	for i, a := range poly {
		b := poly[(i+1)%len(poly)]
		if (a.Y > p.Y) != (b.Y > p.Y) &&
			p.X < (b.X-a.X)*(p.Y-a.Y)/(b.Y-a.Y)+a.X {
			inside = !inside
		}
	}
	return inside
}

// --- CLI ------------------------------------------------------------

const traceUsage = `Usage: akvarelo trace <in.png|in.jpg|in.gif> [out.svg] [flags]
       akvarelo trace <in.png> [out.lua] --lua [flags]

Trace a bitmap into clean vector paths (a built-in potrace
equivalent): threshold, despeckle, follow contours, simplify,
detect corners, fit cubic Béziers. Output defaults to the input
name with a .svg (or .lua) extension; "-" writes to stdout.

Flags:
  --threshold=N|auto  foreground is darker than N (0..255);
                      auto = Otsu threshold (default)
  --invert            trace the light side instead of the dark
  --turdsize=N        drop specks / fill holes smaller than N px
                      (default 2; 0 keeps everything)
  --alphamax=F        corner threshold 0..1.3333 (default 1;
                      0 = polygon, larger = fewer corners)
  --tolerance=F       max fit deviation in source px (default 0.5;
                      smaller = more segments, closer fit)
  --scale=F           multiply SVG coordinates (default 1)
  --fill=COLOR        mono fill colour (default #000000)
  --colors=N          colour layers: quantize to N colours
                      (2..64) and trace each; largest colour
                      becomes the background
  --lua               emit a comic-panel art function (Lua snippet
                      for lua/comic.lua panels) instead of SVG

Examples:
  akvarelo trace drawing.png
  akvarelo trace photo.jpg silhouette.svg --threshold=auto --turdsize=8
  akvarelo trace clipart.png --colors=6
  akvarelo trace mouse.png mouse.lua --lua --fill=#222222
`

func runTrace(args []string) error {
	opts := defaultTraceOptions()
	luaOut := false
	var positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--help" || arg == "-h" || arg == "help" {
			fmt.Print(traceUsage)
			return nil
		}
		if !strings.HasPrefix(arg, "--") {
			positional = append(positional, arg)
			continue
		}
		name, value, hasValue := strings.Cut(arg[2:], "=")
		needValue := func() (string, error) {
			if hasValue {
				return value, nil
			}
			if i+1 < len(args) {
				i++
				return args[i], nil
			}
			return "", fmt.Errorf("--%s needs a value\n\n%s", name, traceUsage)
		}
		var err error
		switch name {
		case "invert":
			opts.Invert = true
		case "lua":
			luaOut = true
		case "threshold":
			var v string
			if v, err = needValue(); err == nil {
				if v == "auto" {
					opts.Threshold = -1
				} else if opts.Threshold, err = strconv.Atoi(v); err != nil {
					err = fmt.Errorf("--threshold must be 0..255 or auto, got %q", v)
				}
			}
		case "turdsize":
			var v string
			if v, err = needValue(); err == nil {
				if opts.TurdSize, err = strconv.Atoi(v); err != nil {
					err = fmt.Errorf("--turdsize must be an integer, got %q", v)
				}
			}
		case "colors":
			var v string
			if v, err = needValue(); err == nil {
				if opts.Colors, err = strconv.Atoi(v); err != nil {
					err = fmt.Errorf("--colors must be an integer, got %q", v)
				}
			}
		case "alphamax", "tolerance", "scale":
			var v string
			if v, err = needValue(); err == nil {
				var f float64
				if f, err = strconv.ParseFloat(v, 64); err != nil {
					err = fmt.Errorf("--%s must be a number, got %q", name, v)
				} else {
					switch name {
					case "alphamax":
						opts.AlphaMax = f
					case "tolerance":
						opts.Tolerance = f
					case "scale":
						opts.Scale = f
					}
				}
			}
		case "fill":
			opts.Fill, err = needValue()
		default:
			err = fmt.Errorf("unknown flag --%s\n\n%s", name, traceUsage)
		}
		if err != nil {
			return err
		}
	}
	if len(positional) == 0 || len(positional) > 2 {
		return fmt.Errorf("trace needs an input image and optionally an output file\n\n%s", traceUsage)
	}
	if err := opts.validate(); err != nil {
		return err
	}
	inPath := positional[0]
	outPath := ""
	if len(positional) == 2 {
		outPath = positional[1]
	} else {
		ext := ".svg"
		if luaOut {
			ext = ".lua"
		}
		outPath = strings.TrimSuffix(inPath, filepath.Ext(inPath)) + ext
	}

	f, err := os.Open(inPath)
	if err != nil {
		return fmt.Errorf("trace: %w", err)
	}
	img, format, err := image.Decode(f)
	f.Close()
	if err != nil {
		return fmt.Errorf("trace %s: cannot decode image (want PNG, JPEG or GIF): %w", inPath, err)
	}
	res, err := traceImage(img, opts)
	if err != nil {
		return fmt.Errorf("trace %s: %w", inPath, err)
	}
	_ = format

	var out string
	if luaOut {
		out = res.luaSnippet(opts, filepath.Base(inPath))
	} else {
		out = res.svg(opts, filepath.Base(inPath))
	}
	contours, segments := res.counts()
	summary := fmt.Sprintf("traced %s (%dx%d) -> %s: %d layer(s), %d contour(s), %d segment(s), %s",
		inPath, res.W, res.H, outPath, len(res.Layers), contours, segments, opts.describe(res))
	if contours == 0 {
		summary += "\n  warning: no foreground found — try --invert or a different --threshold"
	}
	if outPath == "-" {
		fmt.Fprint(os.Stdout, out)
		fmt.Fprintln(os.Stderr, summary)
		return nil
	}
	if err := os.WriteFile(outPath, []byte(out), 0644); err != nil {
		return fmt.Errorf("trace: writing %s: %w", outPath, err)
	}
	fmt.Println(summary)
	return nil
}
