package main

import (
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Synthetic bitmaps, generated in code: the tracer's contract is
// geometric, so the tests measure geometry — rasterise the traced
// paths back on a sampling grid and compare with the source mask
// (IoU), count segments, check holes/corners/determinism.

func traceTestImage(w, h int, fg func(x, y int) bool) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBA{255, 255, 255, 255}
			if fg(x, y) {
				c = color.NRGBA{0, 0, 0, 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func traceOpts() traceOptions {
	opts := defaultTraceOptions()
	opts.Threshold = 128
	return opts
}

// maskIoU rasterises the traced contours (even-odd over flattened
// polygons, sampled at pixel centres) and returns intersection over
// union against the source predicate.
func maskIoU(t *testing.T, res *traceResult, w, h int, fg func(x, y int) bool) float64 {
	t.Helper()
	var polys [][]tracePoint
	for _, layer := range res.Layers {
		for _, c := range layer.Contours {
			polys = append(polys, flattenContour(c, 0.05))
		}
	}
	inter, union := 0, 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			p := tracePoint{float64(x) + 0.5, float64(y) + 0.5}
			inside := false
			for _, poly := range polys {
				if pointInPolygon(p, poly) {
					inside = !inside
				}
			}
			want := fg(x, y)
			if inside && want {
				inter++
			}
			if inside || want {
				union++
			}
		}
	}
	if union == 0 {
		return 1
	}
	return float64(inter) / float64(union)
}

func TestTraceCircle(t *testing.T) {
	const w, h = 120, 120
	fg := func(x, y int) bool {
		dx, dy := float64(x)+0.5-60, float64(y)+0.5-60
		return dx*dx+dy*dy <= 40*40
	}
	res, err := traceImage(traceTestImage(w, h, fg), traceOpts())
	if err != nil {
		t.Fatal(err)
	}
	contours, segments := res.counts()
	if contours != 1 {
		t.Fatalf("circle: %d contours, want 1", contours)
	}
	// Curve smoothness: a handful of cubics, not a polygon of the
	// ~250 staircase boundary points.
	if segments > 12 {
		t.Errorf("circle: %d segments, want <= 12 (smooth curve fit)", segments)
	}
	cubics := 0
	for _, seg := range res.Layers[0].Contours[0].Segs {
		if !seg.Line {
			cubics++
		}
	}
	if cubics == 0 {
		t.Errorf("circle: no cubic segments, want curve fitting")
	}
	if iou := maskIoU(t, res, w, h, fg); iou < 0.97 {
		t.Errorf("circle: IoU %.4f, want > 0.97", iou)
	} else {
		t.Logf("circle: %d segments (%d cubics), IoU %.4f", segments, cubics, iou)
	}
	// Area within a few percent of pi*r^2.
	area := math.Abs(signedArea(flattenContour(res.Layers[0].Contours[0], 0.05)))
	if want := math.Pi * 1600; math.Abs(area-want)/want > 0.03 {
		t.Errorf("circle: traced area %.0f, want %.0f ±3%%", area, want)
	}
}

func TestTraceRectangleCornersStayCorners(t *testing.T) {
	const w, h = 120, 90
	fg := func(x, y int) bool { return x >= 20 && x < 100 && y >= 15 && y < 75 }
	res, err := traceImage(traceTestImage(w, h, fg), traceOpts())
	if err != nil {
		t.Fatal(err)
	}
	contours, segments := res.counts()
	if contours != 1 || segments != 4 {
		t.Fatalf("rectangle: %d contours / %d segments, want 1/4", contours, segments)
	}
	for _, seg := range res.Layers[0].Contours[0].Segs {
		if !seg.Line {
			t.Errorf("rectangle: cubic segment %+v, corners must stay corners", seg)
		}
	}
	if iou := maskIoU(t, res, w, h, fg); iou < 0.99 {
		t.Errorf("rectangle: IoU %.4f, want > 0.99", iou)
	} else {
		t.Logf("rectangle: IoU %.4f", iou)
	}
}

func TestTraceRingHasHole(t *testing.T) {
	const w, h = 120, 120
	fg := func(x, y int) bool {
		dx, dy := float64(x)+0.5-60, float64(y)+0.5-60
		d2 := dx*dx + dy*dy
		return d2 <= 45*45 && d2 > 20*20
	}
	res, err := traceImage(traceTestImage(w, h, fg), traceOpts())
	if err != nil {
		t.Fatal(err)
	}
	contours, _ := res.counts()
	holes := 0
	for _, c := range res.Layers[0].Contours {
		if c.Hole {
			holes++
			if c.Area >= 0 {
				t.Errorf("hole area %.0f, want negative (opposite winding)", c.Area)
			}
		}
	}
	if contours != 2 || holes != 1 {
		t.Fatalf("ring: %d contours / %d holes, want 2/1", contours, holes)
	}
	if iou := maskIoU(t, res, w, h, fg); iou < 0.97 {
		t.Errorf("ring: IoU %.4f, want > 0.97 (hole must stay empty)", iou)
	} else {
		t.Logf("ring: IoU %.4f", iou)
	}
	if svg := res.svg(traceOpts(), "ring.png"); !strings.Contains(svg, `fill-rule="evenodd"`) {
		t.Errorf("ring SVG lacks evenodd fill:\n%s", svg)
	}
}

func TestTraceTwoBlobs(t *testing.T) {
	fg := func(x, y int) bool {
		d1 := (x-30)*(x-30) + (y-40)*(y-40)
		d2 := (x-90)*(x-90) + (y-40)*(y-40)
		return d1 <= 18*18 || d2 <= 12*12
	}
	res, err := traceImage(traceTestImage(130, 80, fg), traceOpts())
	if err != nil {
		t.Fatal(err)
	}
	if contours, _ := res.counts(); contours != 2 {
		t.Fatalf("two blobs: %d contours, want 2", contours)
	}
}

func TestTraceSpeckleRemovedByTurdsize(t *testing.T) {
	// A solid block plus single-pixel dust and a 2x2 speck.
	fg := func(x, y int) bool {
		if x >= 30 && x < 70 && y >= 30 && y < 70 {
			return true
		}
		if (x == 5 && y == 5) || (x == 90 && y == 10) || (x == 10 && y == 90) {
			return true
		}
		return x >= 85 && x < 87 && y >= 85 && y < 87
	}
	img := traceTestImage(100, 100, fg)

	opts := traceOpts()
	opts.TurdSize = 5 // dust (1px) and speck (4px) both go
	res, err := traceImage(img, opts)
	if err != nil {
		t.Fatal(err)
	}
	if contours, _ := res.counts(); contours != 1 {
		t.Errorf("turdsize=5: %d contours, want 1 (speckles removed)", contours)
	}

	opts.TurdSize = 0 // keep everything: block + 3 dust + 1 speck
	res, err = traceImage(img, opts)
	if err != nil {
		t.Fatal(err)
	}
	if contours, _ := res.counts(); contours != 5 {
		t.Errorf("turdsize=0: %d contours, want 5 (nothing removed)", contours)
	}
}

func TestTraceInvert(t *testing.T) {
	// White disc on black: default traces the black surround (one
	// contour with a hole), invert traces the disc itself.
	fg := func(x, y int) bool { // black pixels
		dx, dy := float64(x)+0.5-50, float64(y)+0.5-50
		return dx*dx+dy*dy > 30*30
	}
	img := traceTestImage(100, 100, fg)

	res, err := traceImage(img, traceOpts())
	if err != nil {
		t.Fatal(err)
	}
	if contours, _ := res.counts(); contours != 2 {
		t.Errorf("default: %d contours, want 2 (surround + hole)", contours)
	}

	opts := traceOpts()
	opts.Invert = true
	res, err = traceImage(img, opts)
	if err != nil {
		t.Fatal(err)
	}
	contours, _ := res.counts()
	if contours != 1 || res.Layers[0].Contours[0].Hole {
		t.Errorf("invert: %d contours, want 1 solid disc", contours)
	}
	disc := func(x, y int) bool { return !fg(x, y) }
	if iou := maskIoU(t, res, 100, 100, disc); iou < 0.97 {
		t.Errorf("invert: IoU %.4f, want > 0.97", iou)
	}
}

func TestTraceOtsuOnGradient(t *testing.T) {
	// A smooth grey ramp: Otsu should split it near the middle,
	// where fixed mid-grey would too — the point is it finds a
	// sane split with no bimodality to lean on.
	img := image.NewNRGBA(image.Rect(0, 0, 256, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 256; x++ {
			img.SetNRGBA(x, y, color.NRGBA{uint8(x), uint8(x), uint8(x), 255})
		}
	}
	opts := defaultTraceOptions() // threshold auto
	res, err := traceImage(img, opts)
	if err != nil {
		t.Fatal(err)
	}
	if res.Threshold < 100 || res.Threshold > 160 {
		t.Errorf("otsu on ramp: threshold %d, want near 128", res.Threshold)
	}
	// And on a bimodal image (dark subject, light paper, both off
	// mid-grey) it must land between the modes, not at 128 by luck.
	img2 := traceTestImage(100, 60, func(x, y int) bool { return x < 40 })
	for y := 0; y < 60; y++ {
		for x := 0; x < 100; x++ {
			if x < 40 {
				img2.SetNRGBA(x, y, color.NRGBA{60, 60, 60, 255})
			} else {
				img2.SetNRGBA(x, y, color.NRGBA{210, 210, 210, 255})
			}
		}
	}
	res, err = traceImage(img2, opts)
	if err != nil {
		t.Fatal(err)
	}
	if res.Threshold <= 60 || res.Threshold > 210 {
		t.Errorf("otsu bimodal: threshold %d, want in (60, 210]", res.Threshold)
	}
	if contours, _ := res.counts(); contours != 1 {
		t.Errorf("otsu bimodal: %d contours, want 1", contours)
	}
	t.Logf("otsu thresholds: ramp and bimodal within range")
}

func TestTraceDeterministic(t *testing.T) {
	fg := func(x, y int) bool {
		dx, dy := float64(x)+0.5-50, float64(y)+0.5-50
		return dx*dx+dy*dy <= 35*35 && !(x > 50 && y > 50 && x < 75 && y < 75)
	}
	img := traceTestImage(100, 100, fg)
	opts := traceOpts()
	a, err := traceImage(img, opts)
	if err != nil {
		t.Fatal(err)
	}
	b, err := traceImage(img, opts)
	if err != nil {
		t.Fatal(err)
	}
	if a.svg(opts, "x.png") != b.svg(opts, "x.png") {
		t.Error("same input traced twice gave different SVG")
	}
	if a.luaSnippet(opts, "x.png") != b.luaSnippet(opts, "x.png") {
		t.Error("same input traced twice gave different Lua")
	}
}

func TestTracePolygonModeAndToleranceKnob(t *testing.T) {
	fg := func(x, y int) bool {
		dx, dy := float64(x)+0.5-60, float64(y)+0.5-60
		return dx*dx+dy*dy <= 45*45
	}
	img := traceTestImage(120, 120, fg)

	opts := traceOpts()
	opts.AlphaMax = 0 // polygon: lines only, more of them
	res, err := traceImage(img, opts)
	if err != nil {
		t.Fatal(err)
	}
	_, polySegs := res.counts()
	for _, seg := range res.Layers[0].Contours[0].Segs {
		if !seg.Line {
			t.Fatal("alphamax=0 produced a cubic segment")
		}
	}

	opts = traceOpts()
	opts.Tolerance = 3 // coarse: fewer segments than default
	res, err = traceImage(img, opts)
	if err != nil {
		t.Fatal(err)
	}
	_, coarseSegs := res.counts()

	opts = traceOpts()
	res, err = traceImage(img, opts)
	if err != nil {
		t.Fatal(err)
	}
	_, defaultSegs := res.counts()
	if !(coarseSegs < defaultSegs && defaultSegs < polySegs) {
		t.Errorf("segment counts coarse/default/polygon = %d/%d/%d, want increasing",
			coarseSegs, defaultSegs, polySegs)
	}
	t.Logf("circle segments: tolerance=3 -> %d, default -> %d, alphamax=0 polygon -> %d",
		coarseSegs, defaultSegs, polySegs)
}

func TestTraceColors(t *testing.T) {
	// Flat clipart: red disc on white, blue square overlapping.
	img := image.NewNRGBA(image.Rect(0, 0, 100, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 100; x++ {
			c := color.NRGBA{255, 255, 255, 255}
			dx, dy := float64(x)+0.5-35, float64(y)+0.5-40
			if dx*dx+dy*dy <= 25*25 {
				c = color.NRGBA{220, 30, 30, 255}
			}
			if x >= 55 && x < 90 && y >= 20 && y < 60 {
				c = color.NRGBA{30, 30, 220, 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	opts := defaultTraceOptions()
	opts.Colors = 3
	res, err := traceImage(img, opts)
	if err != nil {
		t.Fatal(err)
	}
	if res.Backfill != "#ffffff" {
		t.Errorf("backfill %s, want #ffffff (largest colour)", res.Backfill)
	}
	if len(res.Layers) != 2 {
		t.Fatalf("colors=3: %d layers, want 2 over the background", len(res.Layers))
	}
	fills := map[string]bool{}
	for _, l := range res.Layers {
		fills[l.Fill] = true
	}
	if !fills["#dc1e1e"] || !fills["#1e1edc"] {
		t.Errorf("layer fills %v, want the red and the blue", fills)
	}
	svg := res.svg(opts, "clipart.png")
	if !strings.Contains(svg, `<rect`) || strings.Count(svg, "<path") != 2 {
		t.Errorf("colour SVG should have a background rect and 2 paths:\n%s", svg)
	}
	// Deterministic palette too.
	res2, err := traceImage(img, opts)
	if err != nil {
		t.Fatal(err)
	}
	if res.svg(opts, "c.png") != res2.svg(opts, "c.png") {
		t.Error("colour trace not deterministic")
	}
}

func TestTraceLuaSnippetRendersInPanel(t *testing.T) {
	// Ring, so the hole-bridging path is exercised end to end:
	// snippet -> comic DSL file -> panel art render -> SVG with the
	// fill present.
	fg := func(x, y int) bool {
		dx, dy := float64(x)+0.5-50, float64(y)+0.5-50
		d2 := dx*dx + dy*dy
		return d2 <= 40*40 && d2 > 18*18
	}
	opts := traceOpts()
	opts.Fill = "#334455"
	res, err := traceImage(traceTestImage(100, 100, fg), opts)
	if err != nil {
		t.Fatal(err)
	}
	snippet := res.luaSnippet(opts, "ring.png")
	for _, want := range []string{"local traced_art = function(cx, cy, s)", "poly(unpack(a))", `set_bg(layer.fill)`, "#334455"} {
		if !strings.Contains(snippet, want) {
			t.Errorf("lua snippet missing %q", want)
		}
	}
	dir := t.TempDir()
	comicPath := filepath.Join(dir, "traced-comic.lua")
	src := snippet + `
local c = require("comic")
return c.comic{
  title = "Traced",
  pages = { c.page{ c.panel{ art = traced_art, caption = "ring" } } },
}
`
	if err := os.WriteFile(comicPath, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
	dsl, err := loadComicDSL(comicPath, "lua")
	if err != nil {
		t.Fatal(err)
	}
	defer dsl.L.Close()
	svg, err := dsl.renderDSLArt(dsl.Pages[0][0].Art, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(svg, `fill="#334455"`) {
		t.Errorf("panel render lacks traced fill:\n%.500s", svg)
	}
	if !strings.Contains(svg, "<path") {
		t.Errorf("panel render has no path:\n%.500s", svg)
	}
}

// windingNumber is the nonzero-fill test poly() rendering uses.
func windingNumber(p tracePoint, poly []tracePoint) int {
	wn := 0
	for i, a := range poly {
		b := poly[(i+1)%len(poly)]
		if a.Y <= p.Y {
			if b.Y > p.Y && b.sub(a).cross(p.sub(a)) > 0 {
				wn++
			}
		} else if b.Y <= p.Y && b.sub(a).cross(p.sub(a)) < 0 {
			wn--
		}
	}
	return wn
}

func TestTraceLuaPolysMultipleHoles(t *testing.T) {
	// Disc with two holes: the Lua polygon must leave both holes
	// empty under nonzero fill (chained bridges would fill the
	// area between them).
	fg := func(x, y int) bool {
		dx, dy := float64(x)+0.5-60, float64(y)+0.5-60
		if dx*dx+dy*dy > 50*50 {
			return false
		}
		h1 := (float64(x)+0.5-40)*(float64(x)+0.5-40) + (float64(y)+0.5-60)*(float64(y)+0.5-60)
		h2 := (float64(x)+0.5-82)*(float64(x)+0.5-82) + (float64(y)+0.5-60)*(float64(y)+0.5-60)
		return h1 > 12*12 && h2 > 12*12
	}
	res, err := traceImage(traceTestImage(120, 120, fg), traceOpts())
	if err != nil {
		t.Fatal(err)
	}
	polys := luaPolys(res.Layers[0].Contours, 0.5)
	if len(polys) != 1 {
		t.Fatalf("luaPolys: %d polys, want 1 outer with slit holes", len(polys))
	}
	for _, tc := range []struct {
		p      tracePoint
		filled bool
		what   string
	}{
		{tracePoint{60, 25}, true, "solid part of disc"},
		{tracePoint{40, 60}, false, "first hole"},
		{tracePoint{82, 60}, false, "second hole"},
		{tracePoint{61, 60}, true, "bridge between holes"},
		{tracePoint{5, 5}, false, "outside"},
	} {
		if got := windingNumber(tc.p, polys[0]) != 0; got != tc.filled {
			t.Errorf("%s at %v: filled=%v, want %v", tc.what, tc.p, got, tc.filled)
		}
	}
}

func TestTraceBadOptions(t *testing.T) {
	img := traceTestImage(10, 10, func(x, y int) bool { return x < 5 })
	for _, mutate := range []func(*traceOptions){
		func(o *traceOptions) { o.Threshold = 300 },
		func(o *traceOptions) { o.AlphaMax = 2 },
		func(o *traceOptions) { o.Tolerance = 0 },
		func(o *traceOptions) { o.Scale = -1 },
		func(o *traceOptions) { o.Colors = 1 },
		func(o *traceOptions) { o.Fill = `red" onload="x` },
		func(o *traceOptions) { o.Colors = 4; o.Invert = true },
	} {
		opts := traceOpts()
		mutate(&opts)
		if _, err := traceImage(img, opts); err == nil {
			t.Errorf("options %+v: want error, got nil", opts)
		}
	}
}

func TestTraceEmptyAndFull(t *testing.T) {
	white := traceTestImage(20, 20, func(x, y int) bool { return false })
	res, err := traceImage(white, defaultTraceOptions())
	if err != nil {
		t.Fatal(err)
	}
	if contours, _ := res.counts(); contours != 0 {
		t.Errorf("blank image: %d contours, want 0", contours)
	}
	black := traceTestImage(20, 20, func(x, y int) bool { return true })
	res, err = traceImage(black, defaultTraceOptions())
	if err != nil {
		t.Fatal(err)
	}
	contours, segments := res.counts()
	if contours != 1 || segments != 4 {
		t.Errorf("full image: %d contours / %d segments, want 1/4", contours, segments)
	}
}
