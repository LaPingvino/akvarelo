package main

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
)

// Wobble adds imperfection to coordinates — the soul of the style
type wobbler struct {
	rng    *rand.Rand
	amount float64
}

func newWobbler(seed int64, amount float64) *wobbler {
	return &wobbler{rng: rand.New(rand.NewSource(seed)), amount: amount}
}

func (w *wobbler) w(v float64) float64 {
	return v + (w.rng.Float64()*2-1)*w.amount
}

// Draw a wobbly line as a quadratic bezier with a bent midpoint
func (w *wobbler) line(x1, y1, x2, y2 float64) string {
	mx := (x1+x2)/2 + (w.rng.Float64()*2-1)*w.amount*1.5
	my := (y1+y2)/2 + (w.rng.Float64()*2-1)*w.amount*1.5
	return fmt.Sprintf(`M%.1f %.1f Q%.1f %.1f %.1f %.1f`,
		w.w(x1), w.w(y1), mx, my, w.w(x2), w.w(y2))
}

// Draw a wobbly rectangle — lines don't quite meet
func (w *wobbler) rect(x, y, width, height float64) string {
	return fmt.Sprintf(`M%.1f %.1f L%.1f %.1f L%.1f %.1f L%.1f %.1f Z`,
		w.w(x), w.w(y),
		w.w(x+width), w.w(y),
		w.w(x+width), w.w(y+height),
		w.w(x), w.w(y+height))
}

// Draw a wobbly oval/circle using smooth jittered quadratic curves.
func (w *wobbler) oval(cx, cy, rx, ry float64) string {
	const n = 12
	pts := make([][2]float64, n)
	for i := 0; i < n; i++ {
		a := 2 * math.Pi * float64(i) / n
		pts[i] = [2]float64{w.w(cx + rx*math.Cos(a)), w.w(cy + ry*math.Sin(a))}
	}
	var sb strings.Builder
	mx0 := (pts[n-1][0] + pts[0][0]) / 2
	my0 := (pts[n-1][1] + pts[0][1]) / 2
	fmt.Fprintf(&sb, "M%.1f %.1f", mx0, my0)
	for i := 0; i < n; i++ {
		next := pts[(i+1)%n]
		mx := (pts[i][0] + next[0]) / 2
		my := (pts[i][1] + next[1]) / 2
		fmt.Fprintf(&sb, " Q%.1f %.1f %.1f %.1f", pts[i][0], pts[i][1], mx, my)
	}
	sb.WriteString(" Z")
	return sb.String()
}
