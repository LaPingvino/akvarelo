package main

// Comic style packages: a style is a Lua file, not a CLI flag.
//
// A style package lives in lua/styles/<name>.lua (shared) or
// <project>/styles/<name>.lua (project-local, wins over shared), and
// returns a table — the same Lua the drawings already speak, and the
// same place the film's own styles live (lua/style.lua, lua/dsl.lua
// dsl.styles, scriptrun.go styles). Drop a file in, pick it by name:
//   ./akvarelo comic <name> --style=mia
// Any field may be left out: missing fields fall back to classic.
// The CLI --balloon-fill etc. flags still work, as overrides on top
// of the package, applied after it loads.
//
// Fields (tail_width is the tail's FULL width, as the --tail-width
// flag has it; the style keeps half of it):
//   fill, caption_fill, caption_text, text, stroke (colours, #rrggbb)
//   stroke_width, radius, tail_width, font_size (numbers)
//   accent (colour for SFX / titles; defaults to the paper accent)

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	lua "github.com/yuin/gopher-lua"
)

// comicBuiltinStyles is the fallback when no styles directory can be
// found at all (akvarelo run outside the repo): the two styles the comic
// shipped with, exactly as their Lua packages have them. A Lua package
// file always wins over this map.
var comicBuiltinStyles = map[string]comicStyle{
	"classic": {Fill: "#ffffff", CaptionFill: "#fff2b0", CaptionText: "#222222",
		Text: "#222222", Stroke: "#222222", StrokeWidth: 3.5, Radius: 14,
		TailHalf: 12, FontSize: 24, Accent: "#9e3a26"},
	"soft": {Fill: "#fffdf5", CaptionFill: "#ffedb0", CaptionText: "#222222",
		Text: "#222222", Stroke: "#3a3226", StrokeWidth: 2.5, Radius: 24,
		TailHalf: 16, FontSize: 23, Accent: "#b84a39"},
}

// comicStyleNameOK is what a style name may be: a bare name, never a
// path — a style package is looked up, never addressed by path.
var comicStyleNameOK = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

// comicStyleDirs are the directories searched for style packages, in
// order: project-local styles first, then the shared lua/styles.
func comicStyleDirs(projectDir, luaDir string) []string {
	var dirs []string
	if projectDir != "" {
		dirs = append(dirs, filepath.Join(projectDir, "styles"))
	}
	if luaDir != "" {
		dirs = append(dirs, filepath.Join(luaDir, "styles"))
	}
	return dirs
}

// comicStyleNames lists the style packages available in dirs (plus
// the builtins), sorted, for error messages and listings.
func comicStyleNames(dirs ...string) []string {
	seen := map[string]bool{}
	for name := range comicBuiltinStyles {
		seen[name] = true
	}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".lua") {
				seen[strings.TrimSuffix(e.Name(), ".lua")] = true
			}
		}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// comicStyleFor loads a style package by name: the first
// <dir>/styles/<name>.lua in dirs wins; a missing field falls back
// to classic; an unknown name (or a package that is not a table, or
// has a field of the wrong kind) is an error naming what is available.
func comicStyleFor(name string, dirs ...string) (comicStyle, error) {
	if !comicStyleNameOK.MatchString(name) {
		return comicStyle{}, fmt.Errorf("bad comic style name %q (a bare name, not a path)", name)
	}
	// Classic is the fallback for missing fields — and for the
	// classic package itself.
	base, _, err := comicStylePackage("classic", dirs)
	if errors.Is(err, errNoStylePackage) {
		// No styles directory at all: the builtin map.
		if b, ok := comicBuiltinStyles["classic"]; ok {
			base = b
			err = nil
		}
	}
	if err != nil {
		return comicStyle{}, err
	}
	if name == "classic" {
		return base, nil
	}
	st, set, err := comicStylePackage(name, dirs)
	if errors.Is(err, errNoStylePackage) {
		if b, ok := comicBuiltinStyles[name]; ok {
			return b, nil
		}
		return comicStyle{}, fmt.Errorf("unknown comic style %q (have: %s)", name,
			strings.Join(comicStyleNames(dirs...), ", "))
	}
	if err != nil {
		// The package exists but is broken (syntax, wrong kind,
		// unknown field): say so, never fall back silently.
		return comicStyle{}, err
	}
	// Missing fields fall back to classic, field by field. Only
	// *missing* fields: an explicit 0 is a choice (swiss radius = 0
	// means square corners) and used to be silently replaced by
	// classic's value — a style that did not apply.
	st.Fill = orStr(st.Fill, base.Fill)
	st.CaptionFill = orStr(st.CaptionFill, base.CaptionFill)
	st.CaptionText = orStr(st.CaptionText, base.CaptionText)
	st.Text = orStr(st.Text, base.Text)
	st.Stroke = orStr(st.Stroke, base.Stroke)
	st.Accent = orStr(st.Accent, base.Accent)
	if !set["stroke_width"] {
		st.StrokeWidth = base.StrokeWidth
	}
	if !set["radius"] {
		st.Radius = base.Radius
	}
	if !set["tail_width"] {
		st.TailHalf = base.TailHalf
	}
	if !set["font_size"] {
		st.FontSize = base.FontSize
	}
	return st, nil
}

func orStr(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

// comicStyleFields is every field a style package may set.
var comicStyleFields = []string{"fill", "caption_fill", "caption_text",
	"text", "stroke", "accent", "stroke_width", "radius", "tail_width",
	"font_size"}

// comicStylePackage loads one package file, or an error when no
// <dir>/styles/<name>.lua exists in dirs. The file must return a
// table; a field of the wrong kind — or an unknown field, the typo
// that silently does not apply — is an error naming the file. The
// returned set names the fields the package actually set, so an
// explicit 0 is told apart from a missing field.
var errNoStylePackage = errors.New("no style package")

func comicStylePackage(name string, dirs []string) (comicStyle, map[string]bool, error) {
	var path string
	for _, dir := range dirs {
		p := filepath.Join(dir, name+".lua")
		if _, err := os.Stat(p); err == nil {
			path = p
			break
		}
	}
	if path == "" {
		return comicStyle{}, nil, fmt.Errorf("%w %q", errNoStylePackage, name)
	}
	L := lua.NewState()
	defer L.Close()
	if err := L.DoFile(path); err != nil {
		return comicStyle{}, nil, fmt.Errorf("style package %s: %w", path, err)
	}
	if L.GetTop() < 1 {
		return comicStyle{}, nil, fmt.Errorf("style package %s: returns nothing (want a table)", path)
	}
	tbl, ok := L.Get(1).(*lua.LTable)
	if !ok {
		return comicStyle{}, nil, fmt.Errorf("style package %s: returns %s (want a table)", path, L.Get(1).Type())
	}
	known := map[string]bool{}
	for _, f := range comicStyleFields {
		known[f] = true
	}
	set := map[string]bool{}
	var unknown []string
	tbl.ForEach(func(k, _ lua.LValue) {
		ks, isStr := k.(lua.LString)
		if !isStr || !known[string(ks)] {
			unknown = append(unknown, fmt.Sprint(k))
			return
		}
		set[string(ks)] = true
	})
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return comicStyle{}, nil, fmt.Errorf("style package %s: unknown field(s) %s (want: %s)",
			path, strings.Join(unknown, ", "), strings.Join(comicStyleFields, ", "))
	}
	st := comicStyle{}
	strField := func(key string) (string, error) {
		v := tbl.RawGetString(key)
		if v == lua.LNil {
			return "", nil
		}
		s, ok := v.(lua.LString)
		if !ok {
			return "", fmt.Errorf("style package %s: %s is %s (want a string)", path, key, v.Type())
		}
		return string(s), nil
	}
	numField := func(key string) (float64, error) {
		v := tbl.RawGetString(key)
		if v == lua.LNil {
			return 0, nil
		}
		n, ok := v.(lua.LNumber)
		if !ok {
			return 0, fmt.Errorf("style package %s: %s is %s (want a number)", path, key, v.Type())
		}
		return float64(n), nil
	}
	var err error
	if st.Fill, err = strField("fill"); err != nil {
		return comicStyle{}, nil, err
	}
	if st.CaptionFill, err = strField("caption_fill"); err != nil {
		return comicStyle{}, nil, err
	}
	if st.CaptionText, err = strField("caption_text"); err != nil {
		return comicStyle{}, nil, err
	}
	if st.Text, err = strField("text"); err != nil {
		return comicStyle{}, nil, err
	}
	if st.Stroke, err = strField("stroke"); err != nil {
		return comicStyle{}, nil, err
	}
	if st.Accent, err = strField("accent"); err != nil {
		return comicStyle{}, nil, err
	}
	if st.StrokeWidth, err = numField("stroke_width"); err != nil {
		return comicStyle{}, nil, err
	}
	if st.Radius, err = numField("radius"); err != nil {
		return comicStyle{}, nil, err
	}
	tailWidth, err := numField("tail_width")
	if err != nil {
		return comicStyle{}, nil, err
	}
	st.TailHalf = tailWidth / 2
	if st.FontSize, err = numField("font_size"); err != nil {
		return comicStyle{}, nil, err
	}
	return st, set, nil
}
