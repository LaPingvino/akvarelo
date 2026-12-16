package main

import (
	"fmt"
	"math"
	"strings"

	lua "github.com/yuin/gopher-lua"
)

// Extract fill and stroke colors from a node's opts table
func getColors(node *lua.LTable, ctx *drawCtx) (fill, stroke string, strokeWidth float64) {
	fill = ctx.bg
	stroke = "#222"
	strokeWidth = 0 // 0 means use inherited

	opts := node.RawGetString("opts")
	if tbl, ok := opts.(*lua.LTable); ok {
		if f := tbl.RawGetString("fill"); f != lua.LNil {
			fill = f.String()
		}
		if s := tbl.RawGetString("stroke"); s != lua.LNil {
			stroke = s.String()
		}
		if sw := tbl.RawGetString("stroke_width"); sw != lua.LNil {
			strokeWidth = float64(lua.LVAsNumber(sw))
		}
		// "no_fill" option for shapes that should be outline-only
		if nf := tbl.RawGetString("no_fill"); nf == lua.LTrue {
			fill = "none"
		}
		// "no_stroke" for fill-only shapes
		if ns := tbl.RawGetString("no_stroke"); ns == lua.LTrue {
			stroke = "none"
		}
	}
	return
}

// Format stroke attributes for SVG
func strokeAttr(stroke string, strokeWidth float64) string {
	if stroke == "none" {
		return ` stroke="none"`
	}
	sw := ""
	if strokeWidth > 0 {
		sw = fmt.Sprintf(` stroke-width="%.1f"`, strokeWidth)
	}
	if stroke != "#222" {
		return fmt.Sprintf(` stroke="%s"%s`, stroke, sw)
	}
	if sw != "" {
		return sw
	}
	return ""
}

// Walk a render tree (Lua table) and produce SVG
func walkRenderTree(L *lua.LState, node *lua.LTable, ctx *drawCtx) {
	nodeType := node.RawGetString("type").String()

	switch nodeType {
	case "circle":
		x := float64(lua.LVAsNumber(node.RawGetString("x")))
		y := float64(lua.LVAsNumber(node.RawGetString("y")))
		r := float64(lua.LVAsNumber(node.RawGetString("r")))
		fill, stroke, sw := getColors(node, ctx)
		ctx.sb.WriteString(fmt.Sprintf(`<path d="%s" fill="%s"%s/>`,
			buildOvalPath(ctx.wb, x, y, r, r), fill, strokeAttr(stroke, sw)))

	case "oval":
		x := float64(lua.LVAsNumber(node.RawGetString("x")))
		y := float64(lua.LVAsNumber(node.RawGetString("y")))
		rx := float64(lua.LVAsNumber(node.RawGetString("rx")))
		ry := float64(lua.LVAsNumber(node.RawGetString("ry")))
		fill, stroke, sw := getColors(node, ctx)
		ctx.sb.WriteString(fmt.Sprintf(`<path d="%s" fill="%s"%s/>`,
			buildOvalPath(ctx.wb, x, y, rx, ry), fill, strokeAttr(stroke, sw)))

	case "rect":
		x := float64(lua.LVAsNumber(node.RawGetString("x")))
		y := float64(lua.LVAsNumber(node.RawGetString("y")))
		w := float64(lua.LVAsNumber(node.RawGetString("w")))
		h := float64(lua.LVAsNumber(node.RawGetString("h")))
		fill, stroke, sw := getColors(node, ctx)
		ctx.sb.WriteString(fmt.Sprintf(`<path d="%s" fill="%s"%s/>`,
			ctx.wb.rect(x, y, w, h), fill, strokeAttr(stroke, sw)))

	case "line":
		x1 := float64(lua.LVAsNumber(node.RawGetString("x1")))
		y1 := float64(lua.LVAsNumber(node.RawGetString("y1")))
		x2 := float64(lua.LVAsNumber(node.RawGetString("x2")))
		y2 := float64(lua.LVAsNumber(node.RawGetString("y2")))
		_, stroke, sw := getColors(node, ctx)
		ctx.sb.WriteString(fmt.Sprintf(`<path d="%s" fill="none"%s/>`,
			ctx.wb.line(x1, y1, x2, y2), strokeAttr(stroke, sw)))

	case "dot":
		x := float64(lua.LVAsNumber(node.RawGetString("x")))
		y := float64(lua.LVAsNumber(node.RawGetString("y")))
		r := float64(lua.LVAsNumber(node.RawGetString("r")))
		fill, _, _ := getColors(node, ctx)
		if fill == ctx.bg {
			fill = "#222" // dots default to dark, not background
		}
		ctx.sb.WriteString(fmt.Sprintf(`<circle cx="%.1f" cy="%.1f" r="%.1f" fill="%s" stroke="none"/>`,
			ctx.wb.w(x), ctx.wb.w(y), r, fill))

	case "text":
		x := float64(lua.LVAsNumber(node.RawGetString("x")))
		y := float64(lua.LVAsNumber(node.RawGetString("y")))
		str := node.RawGetString("str").String()
		fill, _, _ := getColors(node, ctx)
		if fill == ctx.bg {
			fill = "#222"
		}
		ctx.sb.WriteString(fmt.Sprintf(`<text x="%.0f" y="%.0f" text-anchor="middle" font-family="sans-serif" font-size="13" fill="%s" stroke="none" font-style="italic">%s</text>`,
			x, y, fill, xmlEscape(str)))

	case "poly":
		pts := node.RawGetString("points")
		if tbl, ok := pts.(*lua.LTable); ok {
			n := tbl.Len()
			if n >= 4 {
				// Optional corner rounding: opts.round = radius makes the
				// polygon look drawn with a marker instead of a ruler.
				round := 0.0
				if opts, ok := node.RawGetString("opts").(*lua.LTable); ok {
					if r := opts.RawGetString("round"); r != lua.LNil {
						round = float64(lua.LVAsNumber(r))
					}
				}
				var verts []pt
				for i := 1; i+1 <= n; i += 2 {
					verts = append(verts, pt{
						float64(lua.LVAsNumber(tbl.RawGetInt(i))),
						float64(lua.LVAsNumber(tbl.RawGetInt(i + 1))),
					})
				}
				var path string
				if round > 0 && len(verts) >= 3 {
					path = roundedPolyPath(verts, round, ctx.wb)
				} else {
					path = "M"
					for i, v := range verts {
						x, y := ctx.wb.w(v.x), ctx.wb.w(v.y)
						if i == 0 {
							path += fmt.Sprintf("%.1f %.1f", x, y)
						} else {
							path += fmt.Sprintf(" L%.1f %.1f", x, y)
						}
					}
					path += " Z"
				}
				fill, stroke, sw := getColors(node, ctx)
				ctx.sb.WriteString(fmt.Sprintf(`<path d="%s" fill="%s"%s/>`,
					path, fill, strokeAttr(stroke, sw)))
			}
		}

	case "group", "layers", "scene":
		children := node.RawGetString("children")
		if tbl, ok := children.(*lua.LTable); ok {
			tbl.ForEach(func(k, v lua.LValue) {
				if child, ok := v.(*lua.LTable); ok {
					walkRenderTree(L, child, ctx)
				}
			})
		}

	case "rough":
		children := node.RawGetString("children")
		if tbl, ok := children.(*lua.LTable); ok {
			var shapes []roughShape
			tbl.ForEach(func(k, v lua.LValue) {
				if child, ok := v.(*lua.LTable); ok {
					shape := tableToRoughShape(child)
					if shape != nil {
						shapes = append(shapes, shape)
					}
				}
			})
			if len(shapes) > 0 {
				path := roughUnion(shapes, ctx.wb, ctx.width, ctx.height)
				if path != "" {
					fill, stroke, sw := getColors(node, ctx)
					ctx.sb.WriteString(fmt.Sprintf(`<path d="%s" fill="%s"%s/>`,
						path, fill, strokeAttr(stroke, sw)))
				}
			}
		}
	}
}

// Convert a render tree node to a roughShape for union operations
func tableToRoughShape(node *lua.LTable) roughShape {
	nodeType := node.RawGetString("type").String()
	switch nodeType {
	case "circle":
		x := float64(lua.LVAsNumber(node.RawGetString("x")))
		y := float64(lua.LVAsNumber(node.RawGetString("y")))
		r := float64(lua.LVAsNumber(node.RawGetString("r")))
		return roughCircle{x, y, r, r}
	case "oval":
		x := float64(lua.LVAsNumber(node.RawGetString("x")))
		y := float64(lua.LVAsNumber(node.RawGetString("y")))
		rx := float64(lua.LVAsNumber(node.RawGetString("rx")))
		ry := float64(lua.LVAsNumber(node.RawGetString("ry")))
		return roughCircle{x, y, rx, ry}
	case "rect":
		x := float64(lua.LVAsNumber(node.RawGetString("x")))
		y := float64(lua.LVAsNumber(node.RawGetString("y")))
		w := float64(lua.LVAsNumber(node.RawGetString("w")))
		h := float64(lua.LVAsNumber(node.RawGetString("h")))
		return roughRect{x, y, w, h}
	}
	return nil
}

// roundedPolyPath draws a closed polygon with quadratic-rounded corners —
// the "thick marker" look of the original sticker. Radius is clamped to
// half of each adjacent edge.
func roundedPolyPath(verts []pt, r float64, wb *wobbler) string {
	n := len(verts)
	var sb strings.Builder
	for i := 0; i < n; i++ {
		v := verts[i]
		prev := verts[(i-1+n)%n]
		next := verts[(i+1)%n]

		inLen := math.Hypot(v.x-prev.x, v.y-prev.y)
		outLen := math.Hypot(next.x-v.x, next.y-v.y)
		ri := math.Min(r, inLen/2)
		ro := math.Min(r, outLen/2)

		// point before the corner (along incoming edge)
		var pin, pout pt
		if inLen > 0 {
			pin = pt{v.x - (v.x-prev.x)/inLen*ri, v.y - (v.y-prev.y)/inLen*ri}
		} else {
			pin = v
		}
		// point after the corner (along outgoing edge)
		if outLen > 0 {
			pout = pt{v.x + (next.x-v.x)/outLen*ro, v.y + (next.y-v.y)/outLen*ro}
		} else {
			pout = v
		}

		if i == 0 {
			sb.WriteString(fmt.Sprintf("M%.1f %.1f", wb.w(pin.x), wb.w(pin.y)))
		} else {
			sb.WriteString(fmt.Sprintf(" L%.1f %.1f", wb.w(pin.x), wb.w(pin.y)))
		}
		// corner curve through the raw vertex
		sb.WriteString(fmt.Sprintf(" Q%.1f %.1f %.1f %.1f", v.x, v.y, wb.w(pout.x), wb.w(pout.y)))
	}
	sb.WriteString(" Z")
	return sb.String()
}

// Build a wobbly oval SVG path
func buildOvalPath(wb *wobbler, x, y, rx, ry float64) string {
	numPts := 16
	var sb strings.Builder
	sb.WriteString("M")
	for i := 0; i <= numPts; i++ {
		angle := float64(i) * 2 * math.Pi / float64(numPts)
		px := x + wb.w(rx*math.Cos(angle))
		py := y + wb.w(ry*math.Sin(angle))
		if i == 0 {
			sb.WriteString(fmt.Sprintf("%.1f %.1f", px, py))
		} else {
			sb.WriteString(fmt.Sprintf(" L%.1f %.1f", px, py))
		}
	}
	sb.WriteString(" Z")
	return sb.String()
}

// Register a function that lets Lua scripts return render trees
func registerTreeRenderer(L *lua.LState, ctx *drawCtx) {
	L.SetGlobal("render_tree", L.NewFunction(func(L *lua.LState) int {
		tbl := L.CheckTable(1)
		walkRenderTree(L, tbl, ctx)
		return 0
	}))
}
