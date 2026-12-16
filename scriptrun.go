package main

import (
	"fmt"
	"math/rand"
	"regexp"
	"strings"

	lua "github.com/yuin/gopher-lua"
)

// Visual style presets — wobble amount and stroke width wired through
// the whole pipeline. "sketch" is reality; "reklamo" is the pitch-mode
// (too clean, too confident); "dream" for flashbacks/fantasy.
type visualStyle struct {
	Wobble float64
	Stroke float64
}

var styles = map[string]visualStyle{
	"sketch":  {Wobble: 2.5, Stroke: 3.5},
	"reklamo": {Wobble: 0.6, Stroke: 5.0},
	"dream":   {Wobble: 3.4, Stroke: 2.4},
	"clean":   {Wobble: 0.3, Stroke: 1.8},
}

// styleByName resolves a style name. A "@N" suffix overrides the wobble
// amount — the emotion dial: "sketch@5" trembles (cold, fear, drink),
// "sketch@0.8" goes eerily steady. Works everywhere styles are accepted.
func styleByName(name string) visualStyle {
	base := name
	var wobble float64
	if i := strings.Index(name, "@"); i >= 0 {
		base = name[:i]
		fmt.Sscanf(name[i+1:], "%g", &wobble)
	}
	s, ok := styles[base]
	if !ok {
		s = styles["sketch"]
	}
	if wobble > 0 {
		s.Wobble = wobble
	}
	return s
}

// A generic Lua/Fennel drawing script invocation.
type scriptJob struct {
	Path    string              // lua script path
	Width   int                 // canvas width
	Height  int                 // canvas height
	Seed    int64               // wobble seed (vary for boil effect)
	Style   string              // style preset name
	Wobble  float64             // >0 overrides the style's wobble (the emotion dial)
	BG      string              // background fill for closed shapes
	Setup   func(L *lua.LState) // set extra globals (char, params, ...)
	InScene bool                // suppress gallery labels etc.
}

// Run a Lua/Fennel drawing script and return SVG.
// This is the single entry point for characters, sets and props.
func runLuaScript(job scriptJob) (string, error) {
	st := styleByName(job.Style)
	if job.Wobble > 0 {
		st.Wobble = job.Wobble
	}

	ctx := &drawCtx{
		wb:     &wobbler{rng: rand.New(rand.NewSource(job.Seed)), amount: st.Wobble},
		width:  job.Width,
		height: job.Height,
		bg:     "#f5f0e8",
	}
	if job.BG != "" {
		ctx.bg = job.BG
	}

	L := lua.NewState()
	defer L.Close()

	registerDrawLib(L, ctx)
	registerTreeRenderer(L, ctx)

	L.DoString(`package.path = "lua/?.lua;" .. package.path`)

	if err := loadFennel(L); err != nil {
		fmt.Printf("  Note: fennel not loaded: %v\n", err)
	}

	L.SetGlobal("dofile", L.NewFunction(func(L *lua.LState) int {
		path := L.CheckString(1)
		if err := doFileAuto(L, path); err != nil {
			L.RaiseError("dofile %s: %s", path, err.Error())
		}
		return 0
	}))

	L.SetGlobal("STYLE_NAME", lua.LString(job.Style))
	// params is always a table so scripts can read params.x safely
	// even when rendered standalone via `akvarelo render`
	L.SetGlobal("params", L.NewTable())
	if job.InScene {
		L.SetGlobal("IN_SCENE", lua.LTrue)
	}
	if job.Setup != nil {
		job.Setup(L)
	}

	ctx.sb.WriteString(fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d">`, job.Width, job.Height))
	ctx.sb.WriteString(fmt.Sprintf(`<g stroke="#222" stroke-width="%.1f" stroke-linecap="round" stroke-linejoin="round">`, st.Stroke))

	if err := doFileAuto(L, job.Path); err != nil {
		return "", fmt.Errorf("script %s: %w", job.Path, err)
	}

	ctx.sb.WriteString(`</g></svg>`)
	return ctx.sb.String(), nil
}

// Build the char table for character scripts.
func charGlobals(L *lua.LState, ch Character, pose string) *lua.LTable {
	charTable := L.NewTable()
	charTable.RawSetString("id", lua.LString(ch.ID))
	charTable.RawSetString("name", lua.LString(ch.Name))
	charTable.RawSetString("pose", lua.LString(pose))
	charTable.RawSetString("height_class", lua.LString(ch.Body.Height))
	charTable.RawSetString("build", lua.LString(ch.Body.Build))
	charTable.RawSetString("head_shape", lua.LString(ch.Head.Shape))
	featTable := L.NewTable()
	for _, f := range ch.Features {
		featTable.RawSetString(f, lua.LTrue)
	}
	charTable.RawSetString("features", featTable)
	colTable := L.NewTable()
	for k, v := range ch.Colors {
		colTable.RawSetString(k, lua.LString(v))
	}
	charTable.RawSetString("colors", colTable)
	return charTable
}

// svgInner extracts the drawable content between <svg>...</svg> so a
// rendered script can be embedded in a larger frame with a transform.
var svgInnerRe = regexp.MustCompile(`(?s)<svg[^>]*>(.*)</svg>`)

func svgInner(svg string) string {
	m := svgInnerRe.FindStringSubmatch(svg)
	if m == nil {
		return svg
	}
	return m[1]
}

// stripText removes <text> elements (gallery labels) from an SVG
// fragment so they don't show up inside composed scene frames.
var textElemRe = regexp.MustCompile(`(?s)<text[^>]*>.*?</text>`)

func stripText(svg string) string {
	return textElemRe.ReplaceAllString(svg, "")
}
