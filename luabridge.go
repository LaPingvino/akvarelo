package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	lua "github.com/yuin/gopher-lua"
)

// loadImageFile reads a PNG or JPEG for the image() drawing
// primitive: baseDir first, then the path as given. The MIME type
// comes from the file's magic bytes, not its extension.
func loadImageFile(baseDir, path string) ([]byte, string, error) {
	candidates := []string{path}
	if baseDir != "" && !filepath.IsAbs(path) {
		candidates = []string{filepath.Join(baseDir, path), path}
	}
	var data []byte
	var err error
	for _, c := range candidates {
		data, err = os.ReadFile(c)
		if err == nil {
			break
		}
	}
	if err != nil {
		return nil, "", err
	}
	switch {
	case bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G'}):
		return data, "image/png", nil
	case bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}):
		return data, "image/jpeg", nil
	default:
		return nil, "", fmt.Errorf("not a PNG or JPEG")
	}
}

// SVG drawing context passed to Lua scripts
type drawCtx struct {
	sb      strings.Builder
	wb      *wobbler
	width   int
	height  int
	bg      string // background fill for closed shapes (covers overlaps)
	baseDir string // image() resolves relative paths against this first ("" = cwd)
}

// Register drawing functions into a Lua state
func registerDrawLib(L *lua.LState, ctx *drawCtx) {
	// line(x1, y1, x2, y2) — wobbly line (no fill, just stroke)
	L.SetGlobal("line", L.NewFunction(func(L *lua.LState) int {
		x1 := float64(L.CheckNumber(1))
		y1 := float64(L.CheckNumber(2))
		x2 := float64(L.CheckNumber(3))
		y2 := float64(L.CheckNumber(4))
		ctx.sb.WriteString(fmt.Sprintf(`<path d="%s" fill="none"/>`, ctx.wb.line(x1, y1, x2, y2)))
		return 0
	}))

	// rect(x, y, w, h) — wobbly rectangle, filled with bg
	L.SetGlobal("rect", L.NewFunction(func(L *lua.LState) int {
		x := float64(L.CheckNumber(1))
		y := float64(L.CheckNumber(2))
		w := float64(L.CheckNumber(3))
		h := float64(L.CheckNumber(4))
		ctx.sb.WriteString(fmt.Sprintf(`<path d="%s" fill="%s"/>`, ctx.wb.rect(x, y, w, h), ctx.bg))
		return 0
	}))

	// dot(x, y, r) — filled circle (eye, etc.)
	L.SetGlobal("dot", L.NewFunction(func(L *lua.LState) int {
		x := float64(L.CheckNumber(1))
		y := float64(L.CheckNumber(2))
		r := float64(L.OptNumber(3, 2.5))
		ctx.sb.WriteString(fmt.Sprintf(`<circle cx="%.1f" cy="%.1f" r="%.1f" fill="#222" stroke="none"/>`,
			ctx.wb.w(x), ctx.wb.w(y), r))
		return 0
	}))

	// Helper to build a wobbly closed path with N points around center
	buildOval := func(x, y, rx, ry float64) string {
		numPts := 16
		path := "M"
		for i := 0; i <= numPts; i++ {
			angle := float64(i) * 2 * math.Pi / float64(numPts)
			px := x + ctx.wb.w(rx*math.Cos(angle))
			py := y + ctx.wb.w(ry*math.Sin(angle))
			if i == 0 {
				path += fmt.Sprintf("%.1f %.1f", px, py)
			} else {
				path += fmt.Sprintf(" L%.1f %.1f", px, py)
			}
		}
		path += " Z"
		return path
	}

	// circle(x, y, r) — wobbly circle, filled with bg
	L.SetGlobal("circle", L.NewFunction(func(L *lua.LState) int {
		x := float64(L.CheckNumber(1))
		y := float64(L.CheckNumber(2))
		r := float64(L.CheckNumber(3))
		ctx.sb.WriteString(fmt.Sprintf(`<path d="%s" fill="%s"/>`, buildOval(x, y, r, r), ctx.bg))
		return 0
	}))

	// oval(x, y, rx, ry) — wobbly oval, filled with bg
	L.SetGlobal("oval", L.NewFunction(func(L *lua.LState) int {
		x := float64(L.CheckNumber(1))
		y := float64(L.CheckNumber(2))
		rx := float64(L.CheckNumber(3))
		ry := float64(L.CheckNumber(4))
		ctx.sb.WriteString(fmt.Sprintf(`<path d="%s" fill="%s"/>`, buildOval(x, y, rx, ry), ctx.bg))
		return 0
	}))

	// poly(x1,y1, x2,y2, ...) — closed wobbly polygon, filled with bg
	L.SetGlobal("poly", L.NewFunction(func(L *lua.LState) int {
		n := L.GetTop()
		if n < 4 || n%2 != 0 {
			L.ArgError(1, "poly needs pairs of x,y coordinates")
			return 0
		}
		path := "M"
		for i := 1; i <= n; i += 2 {
			x := ctx.wb.w(float64(L.CheckNumber(i)))
			y := ctx.wb.w(float64(L.CheckNumber(i + 1)))
			if i == 1 {
				path += fmt.Sprintf("%.1f %.1f", x, y)
			} else {
				path += fmt.Sprintf(" L%.1f %.1f", x, y)
			}
		}
		path += " Z"
		ctx.sb.WriteString(fmt.Sprintf(`<path d="%s" fill="%s"/>`, path, ctx.bg))
		return 0
	}))

	// rawpath(svg_path_string) — raw SVG path, no fill
	L.SetGlobal("rawpath", L.NewFunction(func(L *lua.LState) int {
		p := L.CheckString(1)
		ctx.sb.WriteString(fmt.Sprintf(`<path d="%s" fill="none"/>`, p))
		return 0
	}))

	// text(x, y, str) — label
	L.SetGlobal("text", L.NewFunction(func(L *lua.LState) int {
		x := float64(L.CheckNumber(1))
		y := float64(L.CheckNumber(2))
		s := L.CheckString(3)
		ctx.sb.WriteString(fmt.Sprintf(`<text x="%.0f" y="%.0f" text-anchor="middle" font-family="sans-serif" font-size="13" fill="#222" stroke="none" font-style="italic">%s</text>`,
			x, y, xmlEscape(s)))
		return 0
	}))

	// stroke_width(w) — change stroke width mid-drawing
	L.SetGlobal("stroke_width", L.NewFunction(func(L *lua.LState) int {
		w := float64(L.CheckNumber(1))
		ctx.sb.WriteString(fmt.Sprintf(`</g><g stroke="#222" stroke-width="%.1f" stroke-linecap="round" stroke-linejoin="round">`, w))
		return 0
	}))

	// rough(function) — collect shapes, render as single union outline
	// Inside the function, use rough_circle, rough_oval, rough_rect, rough_poly
	// to add shapes. The union is traced and drawn as one wobbly path.
	var roughShapes []roughShape

	L.SetGlobal("rough_circle", L.NewFunction(func(L *lua.LState) int {
		x := float64(L.CheckNumber(1))
		y := float64(L.CheckNumber(2))
		r := float64(L.CheckNumber(3))
		roughShapes = append(roughShapes, roughCircle{x, y, r, r})
		return 0
	}))

	L.SetGlobal("rough_oval", L.NewFunction(func(L *lua.LState) int {
		x := float64(L.CheckNumber(1))
		y := float64(L.CheckNumber(2))
		rx := float64(L.CheckNumber(3))
		ry := float64(L.CheckNumber(4))
		roughShapes = append(roughShapes, roughCircle{x, y, rx, ry})
		return 0
	}))

	L.SetGlobal("rough_rect", L.NewFunction(func(L *lua.LState) int {
		x := float64(L.CheckNumber(1))
		y := float64(L.CheckNumber(2))
		w := float64(L.CheckNumber(3))
		h := float64(L.CheckNumber(4))
		roughShapes = append(roughShapes, roughRect{x, y, w, h})
		return 0
	}))

	L.SetGlobal("rough", L.NewFunction(func(L *lua.LState) int {
		fn := L.CheckFunction(1)
		roughShapes = nil // reset
		if err := L.CallByParam(lua.P{Fn: fn, NRet: 0, Protect: true}); err != nil {
			L.ArgError(1, err.Error())
			return 0
		}
		if len(roughShapes) > 0 {
			path := roughUnion(roughShapes, ctx.wb, ctx.width, ctx.height)
			if path != "" {
				ctx.sb.WriteString(fmt.Sprintf(`<path d="%s" fill="%s"/>`, path, ctx.bg))
			}
		}
		roughShapes = nil
		return 0
	}))

	// set_bg(color) — change the background fill color
	L.SetGlobal("set_bg", L.NewFunction(func(L *lua.LState) int {
		ctx.bg = L.CheckString(1)
		return 0
	}))

	// image(path, x, y, w, h) — place a raster image (PNG or JPEG)
	// with its top-left at (x, y), scaled to w×h (aspect kept,
	// centred — pass w/h in the image's own aspect to fill the box).
	// The file is embedded as a data URI, so the SVG stays
	// self-contained and rsvg-convert needs no file access. The path
	// resolves against the draw context's base directory first
	// (for a DSL comic: the comic file's directory), then the
	// working directory.
	L.SetGlobal("image", L.NewFunction(func(L *lua.LState) int {
		path := L.CheckString(1)
		x := float64(L.CheckNumber(2))
		y := float64(L.CheckNumber(3))
		w := float64(L.CheckNumber(4))
		h := float64(L.CheckNumber(5))
		data, mime, err := loadImageFile(ctx.baseDir, path)
		if err != nil {
			L.RaiseError("image %q: %v", path, err)
			return 0
		}
		ctx.sb.WriteString(fmt.Sprintf(`<image x="%.1f" y="%.1f" width="%.1f" height="%.1f" href="data:%s;base64,%s" preserveAspectRatio="xMidYMid meet"/>`,
			x, y, w, h, mime, base64.StdEncoding.EncodeToString(data)))
		return 0
	}))

	// Canvas dimensions
	L.SetGlobal("WIDTH", lua.LNumber(ctx.width))
	L.SetGlobal("HEIGHT", lua.LNumber(ctx.height))
	L.SetGlobal("CX", lua.LNumber(ctx.width/2))
	L.SetGlobal("GROUND", lua.LNumber(ctx.height-35))
}

// Load fennel compiler into a Lua state and make it available via require
func loadFennel(L *lua.LState) error {
	// Load fennel.lua and store the result as package.loaded["fennel"]
	code := `
		package.path = "lua/?.lua;" .. package.path
		local fennel = dofile("lua/fennel.lua")
		package.loaded["fennel"] = fennel
	`
	if err := L.DoString(code); err != nil {
		return fmt.Errorf("loading fennel: %w", err)
	}
	return nil
}

// Run a file that could be .lua or .fennel
func doFileAuto(L *lua.LState, path string) error {
	if strings.HasSuffix(path, ".fennel") {
		// Read the fennel source, compile to Lua, execute
		src, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("reading %s: %w", path, err)
		}
		// Use fennel.eval which compiles and runs in one step
		L.SetGlobal("__fennel_src", lua.LString(string(src)))
		L.SetGlobal("__fennel_file", lua.LString(path))
		code := `
			local fennel = package.loaded["fennel"]
			if not fennel then error("fennel not loaded") end
			fennel.eval(__fennel_src, {filename=__fennel_file})
			__fennel_src = nil
			__fennel_file = nil
		`
		return L.DoString(code)
	}
	return L.DoFile(path)
}

// Run a Lua/Fennel character script and return SVG (gallery version:
// default style, deterministic seed, labels visible).
func runLuaCharacter(scriptPath string, ch Character, pose string, width, height int) (string, error) {
	return runLuaCharacterStyled(scriptPath, ch, pose, width, height, "sketch", 0, false)
}

// Character render with style + seed offset (for scenes and boil frames).
func runLuaCharacterStyled(scriptPath string, ch Character, pose string, width, height int, style string, seedOffset int64, inScene bool) (string, error) {
	seed := int64(0)
	for _, c := range ch.ID + pose {
		seed = seed*31 + int64(c)
	}
	return runLuaScript(scriptJob{
		Path:    scriptPath,
		Width:   width,
		Height:  height,
		Seed:    seed + seedOffset*1000003,
		Style:   style,
		InScene: inScene,
		Setup: func(L *lua.LState) {
			L.SetGlobal("char", charGlobals(L, ch, pose))
		},
	})
}
