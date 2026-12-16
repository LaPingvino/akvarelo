package main

import (
	"fmt"
	"math"
	"strings"
)

type pt struct{ x, y float64 }

// Shape types for the rough union
type roughShape interface {
	contains(x, y float64) bool
}

type roughCircle struct {
	cx, cy, rx, ry float64
}

func (c roughCircle) contains(x, y float64) bool {
	dx := (x - c.cx) / c.rx
	dy := (y - c.cy) / c.ry
	return dx*dx+dy*dy <= 1.0
}

type roughRect struct {
	x, y, w, h float64
}

func (r roughRect) contains(x, y float64) bool {
	return x >= r.x && x <= r.x+r.w && y >= r.y && y <= r.y+r.h
}

// Rasterize shapes to a boolean grid, trace the outline, smooth it
func roughUnion(shapes []roughShape, wb *wobbler, viewW, viewH int) string {
	// Higher resolution for smoother outlines
	res := 4.0
	gridW := int(float64(viewW)*res) + 1
	gridH := int(float64(viewH)*res) + 1

	// Fill the grid
	grid := make([]bool, gridW*gridH)
	for gy := 0; gy < gridH; gy++ {
		y := float64(gy) / res
		for gx := 0; gx < gridW; gx++ {
			x := float64(gx) / res
			for _, s := range shapes {
				if s.contains(x, y) {
					grid[gy*gridW+gx] = true
					break
				}
			}
		}
	}

	// Extract boundary cells
	var boundary []pt
	for gy := 1; gy < gridH-1; gy++ {
		for gx := 1; gx < gridW-1; gx++ {
			if !grid[gy*gridW+gx] {
				continue
			}
			if !grid[gy*gridW+gx-1] || !grid[gy*gridW+gx+1] ||
				!grid[(gy-1)*gridW+gx] || !grid[(gy+1)*gridW+gx] {
				boundary = append(boundary, pt{float64(gx) / res, float64(gy) / res})
			}
		}
	}

	if len(boundary) == 0 {
		return ""
	}

	// Order boundary points by walking the contour
	ordered := orderBoundary(boundary, 1.0/res*2)

	if len(ordered) < 6 {
		return ""
	}

	// Simplify to ~60 points, evenly spaced along the path
	simplified := resamplePath(ordered, 60)

	// Add wobble
	for i := range simplified {
		simplified[i].x = wb.w(simplified[i].x)
		simplified[i].y = wb.w(simplified[i].y)
	}

	// Build smooth SVG path using quadratic bezier curves through the points
	return smoothPath(simplified)
}

// Resample a path to N evenly-spaced points
func resamplePath(pts []pt, n int) []pt {
	if len(pts) <= n {
		return pts
	}

	// Calculate total path length
	totalLen := 0.0
	for i := 1; i < len(pts); i++ {
		dx := pts[i].x - pts[i-1].x
		dy := pts[i].y - pts[i-1].y
		totalLen += math.Sqrt(dx*dx + dy*dy)
	}

	// Walk the path, sampling at even intervals
	spacing := totalLen / float64(n)
	result := []pt{pts[0]}
	accumulated := 0.0

	for i := 1; i < len(pts); i++ {
		dx := pts[i].x - pts[i-1].x
		dy := pts[i].y - pts[i-1].y
		segLen := math.Sqrt(dx*dx + dy*dy)

		if segLen < 0.001 {
			continue
		}

		accumulated += segLen
		for accumulated >= spacing && len(result) < n {
			// Interpolate position
			overshoot := accumulated - spacing
			t := 1.0 - overshoot/segLen
			result = append(result, pt{
				x: pts[i-1].x + dx*t,
				y: pts[i-1].y + dy*t,
			})
			accumulated -= spacing
		}
	}

	return result
}

// Build a smooth closed SVG path using quadratic bezier curves
func smoothPath(pts []pt) string {
	n := len(pts)
	if n < 3 {
		return ""
	}

	var sb strings.Builder

	// Start at the midpoint between first and second point
	mx := (pts[0].x + pts[1].x) / 2
	my := (pts[0].y + pts[1].y) / 2
	sb.WriteString(fmt.Sprintf("M%.1f %.1f", mx, my))

	// Quadratic bezier through each point, using midpoints as on-curve points
	for i := 1; i < n; i++ {
		next := (i + 1) % n
		mx = (pts[i].x + pts[next].x) / 2
		my = (pts[i].y + pts[next].y) / 2
		sb.WriteString(fmt.Sprintf(" Q%.1f %.1f %.1f %.1f",
			pts[i].x, pts[i].y, mx, my))
	}

	// Close back to start
	mx = (pts[0].x + pts[1].x) / 2
	my = (pts[0].y + pts[1].y) / 2
	sb.WriteString(fmt.Sprintf(" Q%.1f %.1f %.1f %.1f Z",
		pts[0].x, pts[0].y, mx, my))

	return sb.String()
}

// Order boundary points by walking the contour (nearest-neighbor)
func orderBoundary(points []pt, maxDist float64) []pt {
	if len(points) == 0 {
		return nil
	}

	used := make([]bool, len(points))
	result := make([]pt, 0, len(points))

	// Start from the topmost-leftmost point
	startIdx := 0
	for i, p := range points {
		if p.y < points[startIdx].y || (p.y == points[startIdx].y && p.x < points[startIdx].x) {
			startIdx = i
		}
	}

	current := startIdx
	used[current] = true
	result = append(result, points[current])

	for {
		bestIdx := -1
		bestDist := math.MaxFloat64
		for i, p := range points {
			if used[i] {
				continue
			}
			dx := p.x - points[current].x
			dy := p.y - points[current].y
			d := dx*dx + dy*dy
			if d < bestDist {
				bestDist = d
				bestIdx = i
			}
		}

		if bestIdx == -1 || bestDist > maxDist*maxDist*25 {
			break
		}

		used[bestIdx] = true
		result = append(result, points[bestIdx])
		current = bestIdx
	}

	return result
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
