package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	lua "github.com/yuin/gopher-lua"
)

// Resolve a set/prop name to a script path: dashes become underscores,
// .fennel preferred over .lua (same convention as characters).
func resolveScript(dir, name string) (string, error) {
	base := strings.ReplaceAll(name, "-", "_")
	for _, ext := range []string{".fennel", ".lua"} {
		p := filepath.Join(dir, base+ext)
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("script not found: %s in %s", name, dir)
}

func seedFromString(s string) int64 {
	seed := int64(0)
	for _, c := range s {
		seed = seed*31 + int64(c)
	}
	return seed
}

// Render a full-canvas set background: lua/sets/<name>.lua
func renderSet(luaDir, name string, w, h int, style string, seedOffset int64, params map[string]string) (string, error) {
	path, err := resolveScript(filepath.Join(luaDir, "sets"), name)
	if err != nil {
		return "", err
	}
	return runLuaScript(scriptJob{
		Path:    path,
		Width:   w,
		Height:  h,
		Seed:    seedFromString("set:"+name) + seedOffset*1000003,
		Style:   style,
		InScene: true,
		Setup:   paramsSetup(params),
	})
}

// Render an overlay prop: lua/props/<name>.lua at its own canvas size.
func renderProp(luaDir, name string, w, h int, style string, seedOffset int64, params map[string]string) (string, error) {
	path, err := resolveScript(filepath.Join(luaDir, "props"), name)
	if err != nil {
		return "", err
	}
	return runLuaScript(scriptJob{
		Path:    path,
		Width:   w,
		Height:  h,
		Seed:    seedFromString("prop:"+name) + seedOffset*1000003,
		Style:   style,
		InScene: true,
		Setup:   paramsSetup(params),
	})
}

func paramsSetup(params map[string]string) func(L *lua.LState) {
	return func(L *lua.LState) {
		t := L.NewTable()
		for k, v := range params {
			// numbers become numbers, everything else strings
			if n, ok := parseNumber(v); ok {
				t.RawSetString(k, lua.LNumber(n))
			} else {
				t.RawSetString(k, lua.LString(v))
			}
		}
		L.SetGlobal("params", t)
	}
}

func parseNumber(s string) (float64, bool) {
	var f float64
	n, err := fmt.Sscanf(s, "%g", &f)
	if n == 1 && err == nil {
		return f, true
	}
	return 0, false
}

// CLI: akvarelo render <script.lua|set-name> [out.svg] [WxH]
// Renders any drawing script to SVG for fast iteration without the server.
func renderCLI(args []string, luaDir string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: akvarelo render <script.lua|sets/name|props/name> [out.svg] [WxH] [style]")
	}
	target := args[0]
	out := "render.svg"
	w, h := 800, 450
	style := "sketch"
	params := map[string]string{}
	for _, a := range args[1:] {
		if strings.HasSuffix(a, ".svg") || strings.HasSuffix(a, ".png") {
			out = a
		} else if k, v, ok := strings.Cut(a, "="); ok {
			params[k] = v // set/prop params, e.g. konstruata=1
		} else if strings.Contains(a, "x") {
			fmt.Sscanf(a, "%dx%d", &w, &h)
		} else if _, ok := styles[a]; ok {
			style = a
		}
	}

	var path string
	var err error
	switch {
	case strings.HasSuffix(target, ".lua") || strings.HasSuffix(target, ".fennel"):
		path = target
	case strings.HasPrefix(target, "sets/"):
		path, err = resolveScript(filepath.Join(luaDir, "sets"), strings.TrimPrefix(target, "sets/"))
	case strings.HasPrefix(target, "props/"):
		path, err = resolveScript(filepath.Join(luaDir, "props"), strings.TrimPrefix(target, "props/"))
	default:
		path, err = resolveScript(luaDir, target)
	}
	if err != nil {
		return err
	}

	svg, err := runLuaScript(scriptJob{
		Path: path, Width: w, Height: h,
		Seed: seedFromString(target), Style: style,
		Setup: paramsSetup(params),
	})
	if err != nil {
		return err
	}

	svgOut := out
	if strings.HasSuffix(out, ".png") {
		svgOut = strings.TrimSuffix(out, ".png") + ".svg"
	}
	if err := os.WriteFile(svgOut, []byte(svg), 0644); err != nil {
		return err
	}
	fmt.Printf("Rendered: %s (%dx%d, style=%s)\n", svgOut, w, h, style)
	if strings.HasSuffix(out, ".png") {
		if err := rasterize(svgOut, out, w, h); err != nil {
			return fmt.Errorf("rasterizing: %w", err)
		}
		fmt.Printf("Rasterized: %s\n", out)
	}
	return nil
}
