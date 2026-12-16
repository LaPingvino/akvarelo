package main

// Look presets: cohesive visual identities spanning hand-drawn paper, crisp
// technical explainers, sci-fi HUD cinema, silver-screen noir, archival
// editorial, architectural cyanotype, indie risograph, classroom chalkboard,
// retro synthwave, and warm illustrated storybook.
//
// Every look installs a shared semantic palette (ink, muted, faint, accent,
// accent2, good, warn, alert, surface) plus look-specific aliases, so switching
// [[look: ...]] re-themes a whole screenplay harmoniously without rewriting
// individual hex codes.

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

// LookSpec defines a complete visual identity applied by [[look: name]].
type LookSpec struct {
	Name          string
	Aliases       []string
	Summary       string
	Background    string
	Gradient      string // optional linear ("#a #b") or radial ("radial #a #b")
	Ink           string
	Font          string
	MonoFont      string
	Wobble        *float64 // nil = default film wobble (1.6)
	Radius        float64
	Backdrop      string // "", "dots", "grid", "scanlines", "grain", "halftone", "blueprint", "synthgrid"
	BackdropColor string
	Vignette      float64 // 0..1
	Letterbox     float64 // 0 = off, 2.39 = anamorphic bars
	RenderFPS     int     // 0 = default 12; 24 for smooth motion-graphics looks
	Palette       map[string]string
}

func fptr(v float64) *float64 { return &v }

// builtInLooks returns all registered look presets in display order.
func builtInLooks() []LookSpec {
	return []LookSpec{
		{
			Name:       "paper",
			Aliases:    []string{"filmo"},
			Summary:    "Warm cream paper, hand-wobbled ink, Patrick Hand lettering (12fps boil)",
			Background: "#e8dcc8",
			Ink:        "#2b2b2b",
			Wobble:     nil,
			RenderFPS:  12,
			Palette: map[string]string{
				"ink":     "#2b2b2b",
				"muted":   "#6b5c49",
				"faint":   "#b5a48b",
				"accent":  "#9e3a26",
				"accent2": "#2d5a7b",
				"prefix":  "#9e3a26",
				"host":    "#2d5a7b",
				"good":    "#3b7a4a",
				"warn":    "#c47d1a",
				"alert":   "#b83227",
				"surface": "#dfd0b6",
			},
		},
		{
			Name:       "tech",
			Summary:    "Dark slate precision explainer — Noto Sans + Source Code Pro, exact geometry (24fps)",
			Background: "#0E1116",
			Ink:        "#E6EDF5",
			Font:       "Noto Sans",
			MonoFont:   "Source Code Pro",
			Wobble:     fptr(0),
			Radius:     6,
			RenderFPS:  24,
			Palette: map[string]string{
				"ink":     "#E6EDF5",
				"muted":   "#A3B2C4",
				"faint":   "#5A6878",
				"prefix":  "#F5A65B",
				"host":    "#5BC8F5",
				"accent":  "#F5A65B",
				"accent2": "#5BC8F5",
				"warn":    "#F5A65B",
				"alert":   "#FF6B6B",
				"good":    "#7BD88F",
				"surface": "#161C25",
			},
		},
		{
			Name:          "cinema",
			Aliases:       []string{"handoff", "scifi"},
			Summary:       "Midnight obsidian HUD cinema — radial glow, vignette, Courier Prime + Noto Sans, amber/cyan/emerald (24fps)",
			Background:    "#070B14",
			Gradient:      "radial #131E36 #05070E",
			Ink:           "#EEF2F8",
			Font:          "Noto Sans",
			MonoFont:      "Courier Prime",
			Wobble:        fptr(0),
			Radius:        8,
			Backdrop:      "dots",
			BackdropColor: "#263654",
			Vignette:      0.42,
			RenderFPS:     24,
			Palette: map[string]string{
				"ink":     "#EEF2F8",
				"muted":   "#96A6C2",
				"faint":   "#3F5070",
				"accent":  "#F59E0B",
				"accent2": "#38BDF8",
				"amber":   "#F59E0B",
				"cyan":    "#38BDF8",
				"emerald": "#10B981",
				"violet":  "#A78BFA",
				"prefix":  "#F59E0B",
				"host":    "#38BDF8",
				"good":    "#10B981",
				"warn":    "#F59E0B",
				"alert":   "#F43F5E",
				"surface": "#0E1626",
			},
		},
		{
			Name:          "terminal",
			Aliases:       []string{"crt", "tty"},
			Summary:       "Phosphor-slate developer terminal — subtle scanlines, Source Code Pro, emerald & amber phosphor (24fps)",
			Background:    "#060C0A",
			Gradient:      "radial #0E1F1A #040807",
			Ink:           "#D4F5E3",
			Font:          "Source Code Pro",
			MonoFont:      "Source Code Pro",
			Wobble:        fptr(0),
			Radius:        4,
			Backdrop:      "scanlines",
			BackdropColor: "#143026",
			Vignette:      0.45,
			RenderFPS:     24,
			Palette: map[string]string{
				"ink":     "#D4F5E3",
				"muted":   "#6CA88A",
				"faint":   "#284A3B",
				"accent":  "#34D399",
				"accent2": "#FBBF24",
				"green":   "#34D399",
				"amber":   "#FBBF24",
				"cyan":    "#22D3EE",
				"prefix":  "#34D399",
				"host":    "#22D3EE",
				"good":    "#34D399",
				"warn":    "#FBBF24",
				"alert":   "#FB7185",
				"surface": "#0A1713",
			},
		},
		{
			Name:          "noir",
			Summary:       "1940s silver-screen chiaroscuro — velvet black spotlight, bone ivory, crimson accent, 2.39:1 letterbox (24fps)",
			Background:    "#09090B",
			Gradient:      "radial #222228 #050507",
			Ink:           "#F2EFE9",
			Font:          "Noto Serif",
			MonoFont:      "Courier Prime",
			Wobble:        fptr(0),
			Radius:        0,
			Backdrop:      "grain",
			BackdropColor: "#FFFFFF",
			Vignette:      0.62,
			Letterbox:     2.39,
			RenderFPS:     24,
			Palette: map[string]string{
				"ink":     "#F2EFE9",
				"muted":   "#A8A29E",
				"faint":   "#44403C",
				"accent":  "#D63447",
				"accent2": "#E5C07B",
				"crimson": "#D63447",
				"gold":    "#E5C07B",
				"prefix":  "#D63447",
				"host":    "#E5C07B",
				"good":    "#D6D3D1",
				"warn":    "#E5C07B",
				"alert":   "#D63447",
				"surface": "#16161A",
			},
		},
		{
			Name:          "editorial",
			Aliases:       []string{"magazine", "essay"},
			Summary:       "Warm archival print documentary — ivory newsprint, Palatino serif, vermilion & Prussian blue, sharp rules (24fps)",
			Background:    "#F6F1E7",
			Gradient:      "#FAF6EE #EFE8DA",
			Ink:           "#181614",
			Font:          "P052",
			MonoFont:      "Source Code Pro",
			Wobble:        fptr(0),
			Radius:        0,
			Backdrop:      "grain",
			BackdropColor: "#6B5E4C",
			Vignette:      0.10,
			RenderFPS:     24,
			Palette: map[string]string{
				"ink":       "#181614",
				"muted":     "#5E574E",
				"faint":     "#C8BEB0",
				"accent":    "#C83E2B",
				"accent2":   "#1F4E79",
				"vermilion": "#C83E2B",
				"prussian":  "#1F4E79",
				"prefix":    "#C83E2B",
				"host":      "#1F4E79",
				"good":      "#2E6F4E",
				"warn":      "#B86B11",
				"alert":     "#C83E2B",
				"surface":   "#EAE1D0",
			},
		},
		{
			Name:          "blueprint",
			Aliases:       []string{"cyanotype", "draft"},
			Summary:       "Architectural cyanotype drafting table — Prussian blue, technical grid, chalk-white & drafting-cyan lines (24fps)",
			Background:    "#0D2B4E",
			Gradient:      "radial #133B69 #081D38",
			Ink:           "#EEF6FF",
			Font:          "Nimbus Sans Narrow",
			MonoFont:      "Courier Prime Code",
			Wobble:        fptr(0),
			Radius:        0,
			Backdrop:      "blueprint",
			BackdropColor: "#5AA9E6",
			Vignette:      0.32,
			RenderFPS:     24,
			Palette: map[string]string{
				"ink":     "#EEF6FF",
				"muted":   "#9CC8EE",
				"faint":   "#3B6C9E",
				"accent":  "#FFD166",
				"accent2": "#67D4FF",
				"chalk":   "#EEF6FF",
				"cyan":    "#67D4FF",
				"yellow":  "#FFD166",
				"prefix":  "#FFD166",
				"host":    "#67D4FF",
				"good":    "#7CE5A3",
				"warn":    "#FFD166",
				"alert":   "#FF758F",
				"surface": "#10355E",
			},
		},
		{
			Name:          "risograph",
			Aliases:       []string{"riso", "zine"},
			Summary:       "Indie print-studio zine — warm uncoated stock, halftone dots, fluorescent coral + cobalt ink, lively wobble (12fps)",
			Background:    "#F7EFE1",
			Ink:           "#1D2B64",
			Font:          "URW Gothic",
			MonoFont:      "Courier Prime",
			Wobble:        fptr(0.95),
			Radius:        4,
			Backdrop:      "halftone",
			BackdropColor: "#D9C7AE",
			Vignette:      0.08,
			RenderFPS:     12,
			Palette: map[string]string{
				"ink":     "#1D2B64",
				"muted":   "#5C6899",
				"faint":   "#C9BDAA",
				"accent":  "#FF4D6D",
				"accent2": "#00A896",
				"coral":   "#FF4D6D",
				"cobalt":  "#1D4ED8",
				"sun":     "#F59E0B",
				"mint":    "#00A896",
				"prefix":  "#FF4D6D",
				"host":    "#1D4ED8",
				"good":    "#00A896",
				"warn":    "#F59E0B",
				"alert":   "#FF4D6D",
				"surface": "#EFE2CC",
			},
		},
		{
			Name:          "chalkboard",
			Aliases:       []string{"chalk", "lecture"},
			Summary:       "Slate-green lecture blackboard — dusty white & pastel chalks, gentle hand-drawn tremor, Patrick Hand (12fps)",
			Background:    "#192B24",
			Gradient:      "radial #21382F #111F1A",
			Ink:           "#F2F0E6",
			Font:          "Patrick Hand",
			MonoFont:      "Source Code Pro",
			Wobble:        fptr(0.8),
			Radius:        6,
			Backdrop:      "grain",
			BackdropColor: "#E8E4D4",
			Vignette:      0.40,
			RenderFPS:     12,
			Palette: map[string]string{
				"ink":     "#F2F0E6",
				"muted":   "#A7B8AE",
				"faint":   "#465E53",
				"accent":  "#F9D56E",
				"accent2": "#7EC8E3",
				"yellow":  "#F9D56E",
				"blue":    "#7EC8E3",
				"pink":    "#F4978E",
				"mint":    "#A8E6CF",
				"prefix":  "#F9D56E",
				"host":    "#7EC8E3",
				"good":    "#A8E6CF",
				"warn":    "#F9D56E",
				"alert":   "#F4978E",
				"surface": "#1F352C",
			},
		},
		{
			Name:          "synthwave",
			Aliases:       []string{"outrun", "neon"},
			Summary:       "1980s neon sunset — midnight plum gradient, perspective grid, laser cyan & electric magenta glow (24fps)",
			Background:    "#120826",
			Gradient:      "#0D0620 #2B0B3E",
			Ink:           "#FFF0FA",
			Font:          "URW Gothic",
			MonoFont:      "Source Code Pro",
			Wobble:        fptr(0),
			Radius:        6,
			Backdrop:      "synthgrid",
			BackdropColor: "#FF2E97",
			Vignette:      0.44,
			RenderFPS:     24,
			Palette: map[string]string{
				"ink":     "#FFF0FA",
				"muted":   "#C89FD6",
				"faint":   "#592E73",
				"accent":  "#FF2E97",
				"accent2": "#00F0FF",
				"magenta": "#FF2E97",
				"cyan":    "#00F0FF",
				"gold":    "#FFB800",
				"prefix":  "#FF2E97",
				"host":    "#00F0FF",
				"good":    "#00F5A0",
				"warn":    "#FFB800",
				"alert":   "#FF3366",
				"surface": "#1C0D38",
			},
		},
		{
			Name:          "storybook",
			Aliases:       []string{"gouache", "fable"},
			Summary:       "Warm illustrated picture-book — parchment lamp glow, sepia ink, forest sage & ochre gold, Bookman serif (12fps)",
			Background:    "#F4EBD9",
			Gradient:      "radial #FBF5E8 #E2D1B3",
			Ink:           "#2C1E14",
			Font:          "URW Bookman",
			MonoFont:      "Courier Prime",
			Wobble:        fptr(1.35),
			Radius:        10,
			Backdrop:      "grain",
			BackdropColor: "#8C6D46",
			Vignette:      0.24,
			RenderFPS:     12,
			Palette: map[string]string{
				"ink":        "#2C1E14",
				"muted":      "#6F5844",
				"faint":      "#C2AE92",
				"accent":     "#B84A39",
				"accent2":    "#3A6B52",
				"ochre":      "#C88A2E",
				"sage":       "#3A6B52",
				"terracotta": "#B84A39",
				"prefix":     "#C88A2E",
				"host":       "#3A6B52",
				"good":       "#3A6B52",
				"warn":       "#C88A2E",
				"alert":      "#B84A39",
				"surface":    "#EAE0CC",
			},
		},
		{
			Name:          "swiss",
			Aliases:       []string{"bauhaus", "poster"},
			Summary:       "International Typographic Style — crisp Swiss grid, signal red, cobalt & jet black, bold sans (24fps)",
			Background:    "#F4F3EE",
			Ink:           "#111111",
			Font:          "Nimbus Sans Narrow",
			MonoFont:      "Source Code Pro",
			Wobble:        fptr(0),
			Radius:        0,
			Backdrop:      "grid",
			BackdropColor: "#B8B5AC",
			Vignette:      0,
			RenderFPS:     24,
			Palette: map[string]string{
				"ink":     "#111111",
				"muted":   "#4D4C48",
				"faint":   "#C8C5BC",
				"accent":  "#E62E2D",
				"accent2": "#0052CC",
				"red":     "#E62E2D",
				"cobalt":  "#0052CC",
				"yellow":  "#E5A400",
				"prefix":  "#E62E2D",
				"host":    "#0052CC",
				"good":    "#0E7C52",
				"warn":    "#E5A400",
				"alert":   "#E62E2D",
				"surface": "#E9E7DF",
			},
		},
		{
			Name:          "pop",
			Aliases:       []string{"poparto", "alfabeto", "kids"},
			Summary:       "Popping kids-TV — saturated magenta/cyan/yellow, clean geometry, zero wobble, sunburst + confetti (24fps)",
			Background:    "#FF2E88",
			Gradient:      "#FF2E88 #AA00FF",
			Ink:           "#14142B",
			Font:          "Noto Sans Display",
			MonoFont:      "Source Code Pro",
			Wobble:        fptr(0),
			Radius:        36,
			Backdrop:      "dots",
			BackdropColor: "#FFF200",
			Vignette:      0,
			RenderFPS:     24,
			Palette: map[string]string{
				"ink":     "#14142B",
				"muted":   "#FFFFFF",
				"faint":   "#FFD1E8",
				"accent":  "#FFF200",
				"accent2": "#00E5FF",
				"magenta": "#FF2E88",
				"cyan":    "#00E5FF",
				"yellow":  "#FFF200",
				"orange":  "#FF6D00",
				"green":   "#00FF87",
				"blue":    "#1A1AFF",
				"prefix":  "#FF2E88",
				"host":    "#00C2FF",
				"good":    "#00C853",
				"warn":    "#FF6D00",
				"alert":   "#FF2E88",
				"surface": "#FFFFFF",
			},
		},
	}
}

func findLook(name string) (LookSpec, bool) {
	q := strings.ToLower(strings.TrimSpace(name))
	for _, lk := range builtInLooks() {
		if lk.Name == q {
			return lk, true
		}
		for _, a := range lk.Aliases {
			if a == q {
				return lk, true
			}
		}
	}
	return LookSpec{}, false
}

// applyLookSpec installs a LookSpec onto a sceneBuilder. Palette keys already
// set explicitly via [[palette:]] are preserved.
func (b *sceneBuilder) applyLookSpec(lk LookSpec) {
	b.scene.Look = lk.Name
	b.scene.Background = lk.Background
	b.scene.Gradient = lk.Gradient
	b.scene.Ink = lk.Ink
	b.scene.Font = lk.Font
	b.scene.MonoFont = lk.MonoFont
	if lk.Wobble != nil {
		w := *lk.Wobble
		b.scene.Wobble = &w
	} else {
		b.scene.Wobble = nil
	}
	b.scene.Radius = lk.Radius
	b.scene.Backdrop = lk.Backdrop
	b.scene.BackdropColor = lk.BackdropColor
	b.scene.Vignette = lk.Vignette
	b.scene.Letterbox = lk.Letterbox
	// Keep tech and paper legacy JSON outputs compatible unless explicitly
	// smooth-cinema looks; tech already renders cleanly at default or 24fps.
	if lk.Name != "paper" && lk.Name != "tech" && lk.RenderFPS > 0 {
		b.scene.RenderFPS = lk.RenderFPS
	}
	for k, v := range lk.Palette {
		if _, taken := b.palette[k]; !taken {
			b.palette[k] = v
		}
	}
}

// renderLooksContactSheet renders a 1920x1080 visual swatch sheet of all
// built-in looks so authors can pick a visual identity at a glance.
func renderLooksContactSheet(outPNG string) error {
	looks := builtInLooks()
	cols := 4
	rows := (len(looks) + cols - 1) / cols
	pad := 28
	tileW := 446
	tileH := 320
	headerH := 76
	W := pad + cols*(tileW+pad)
	H := headerH + pad + rows*(tileH+pad)

	var sb strings.Builder
	fmt.Fprintf(&sb, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d">`, W, H)
	fmt.Fprintf(&sb, `<rect width="%d" height="%d" fill="#0B0D12"/>`, W, H)
	fmt.Fprintf(&sb, `<text x="%d" y="48" font-family="Noto Sans, sans-serif" font-size="30" font-weight="700" fill="#F0F4FA" letter-spacing="2">AKVARELO LOOKS — BUILT-IN VISUAL IDENTITIES</text>`, pad)
	fmt.Fprintf(&sb, `<text x="%d" y="48" text-anchor="end" font-family="Source Code Pro, monospace" font-size="18" fill="#7B8BA3">[[look: &lt;name&gt;]]  ·  %d presets</text>`, W-pad, len(looks))

	for i, lk := range looks {
		col := i % cols
		row := i / cols
		tx := pad + col*(tileW+pad)
		ty := headerH + pad + row*(tileH+pad)

		// Build a mini Scene for each tile and reuse the real renderer!
		mini := Scene{
			ID:            "look-" + lk.Name,
			Width:         tileW,
			Height:        tileH,
			Background:    lk.Background,
			Gradient:      lk.Gradient,
			Ink:           lk.Ink,
			Font:          lk.Font,
			MonoFont:      lk.MonoFont,
			Wobble:        lk.Wobble,
			Radius:        lk.Radius,
			Backdrop:      lk.Backdrop,
			BackdropColor: lk.BackdropColor,
			Vignette:      lk.Vignette,
			Letterbox:     lk.Letterbox,
		}
		ds := styleOf(mini)
		clipID := fmt.Sprintf("tile_%d", i)
		fmt.Fprintf(&sb, `<defs><clipPath id="%s"><rect x="%d" y="%d" width="%d" height="%d" rx="10"/></clipPath></defs>`,
			clipID, tx, ty, tileW, tileH)
		fmt.Fprintf(&sb, `<g clip-path="url(#%s)"><g transform="translate(%d,%d)">`, clipID, tx, ty)
		sb.WriteString(renderSceneSurface(mini, fmt.Sprintf("lk%d", i)))

		// Sample card + accents + typography in this look's voice
		accent := lk.Palette["accent"]
		accent2 := lk.Palette["accent2"]
		muted := lk.Palette["muted"]
		surface := lk.Palette["surface"]
		good := lk.Palette["good"]
		alert := lk.Palette["alert"]

		// Keep tile content clear of letterbox bars when a look enables them.
		cardY := 26.0
		if lk.Letterbox > 0 {
			mini.Letterbox = 0 // draw subtle 16:9-proportioned cinema bars inside the tile
			cardY = 34.0
		}

		// Sample panel card
		card := Element{ID: "c", Shape: "rect", Geom: []float64{26, cardY, float64(tileW - 52), 144}, Color: accent, Fill: surface, StrokeWidth: 2}
		sb.WriteString(renderShapeSVG(card, ds, 1, int64(i+1)))

		// Title + mono subtitle
		titleEl := Element{ID: "t", Text: strings.ToUpper(lk.Name), Geom: []float64{46, cardY + 48}, Size: 30, Color: lk.Ink, Anchor: "start", Weight: "700", Tracking: 2}
		sb.WriteString(renderTextSVG(titleEl, ds, 1))
		subEl := Element{ID: "s", Text: fmt.Sprintf("[[look: %s]]  ·  %dfps", lk.Name, max(lk.RenderFPS, 12)), Geom: []float64{46, cardY + 80}, Size: 16, Color: accent, Anchor: "start", Mono: true}
		sb.WriteString(renderTextSVG(subEl, ds, 1))

		// Mini diagram: curved arrow + pill + ring
		arr := Element{ID: "a", Shape: "curvearrow", Geom: []float64{46, cardY + 116, 126, cardY + 94, 210, cardY + 116}, Color: accent2, StrokeWidth: 2.5}
		sb.WriteString(renderShapeSVG(arr, ds, 1, int64(i+3)))
		ring := Element{ID: "r", Shape: "ring", Geom: []float64{366, cardY + 72, 28}, Color: accent2, StrokeWidth: 5}
		sb.WriteString(renderShapeSVG(ring, ds, 1, int64(i+5)))
		pill := Element{ID: "p", Shape: "pill", Geom: []float64{226, cardY + 100, 102, 28}, Color: good, Fill: surface, StrokeWidth: 2}
		sb.WriteString(renderShapeSVG(pill, ds, 1, int64(i+7)))
		pillLbl := Element{ID: "pl", Text: "LIVE", Geom: []float64{277, cardY + 119}, Size: 13, Color: good, Anchor: "middle", Mono: true, Weight: "700"}
		sb.WriteString(renderTextSVG(pillLbl, ds, 1))

		// Palette swatches along bottom
		swColors := []string{lk.Ink, muted, accent, accent2, good, alert}
		for si, col := range swColors {
			if col == "" {
				continue
			}
			sx := 26 + si*66
			fmt.Fprintf(&sb, `<rect x="%d" y="196" width="54" height="22" rx="4" fill="%s" stroke="%s" stroke-opacity="0.35" stroke-width="1"/>`,
				sx, col, lk.Ink)
		}

		// Caption summary
		capLines := wrapText(lk.Summary, 48)
		if len(capLines) > 3 {
			capLines = capLines[:3]
		}
		capEl := Element{ID: "cap", Text: strings.Join(capLines, "\n"), Geom: []float64{26, 244}, Size: 13.5, Color: muted, Anchor: "start"}
		sb.WriteString(renderTextSVG(capEl, ds, 1))

		// Post-FX + sleek 16:9-proportioned letterbox preview bars if enabled
		sb.WriteString(renderScenePostFX(mini, fmt.Sprintf("lk%d", i)))
		if lk.Letterbox > 0 {
			fmt.Fprintf(&sb, `<rect x="0" y="0" width="%d" height="20" fill="#050507"/>`, tileW)
			fmt.Fprintf(&sb, `<rect x="0" y="%d" width="%d" height="20" fill="#050507"/>`, tileH-20, tileW)
		}
		sb.WriteString(`</g></g>`)
		// Tile border
		fmt.Fprintf(&sb, `<rect x="%d" y="%d" width="%d" height="%d" rx="10" fill="none" stroke="#2B3444" stroke-width="1.5"/>`,
			tx, ty, tileW, tileH)
	}

	sb.WriteString(`</svg>`)
	svgPath := strings.TrimSuffix(outPNG, ".png") + ".svg"
	if err := os.WriteFile(svgPath, []byte(sb.String()), 0644); err != nil {
		return err
	}
	if err := rasterize(svgPath, outPNG, W, H); err != nil {
		return err
	}
	fmt.Printf("Looks contact sheet: %s (%d looks)\n", outPNG, len(looks))
	return nil
}

// printLooks prints all built-in looks and their semantic palettes.
func printLooks() {
	looks := builtInLooks()
	fmt.Printf("Built-in looks (%d) — use [[look: <name>]] in any screenplay:\n\n", len(looks))
	for _, lk := range looks {
		aliases := ""
		if len(lk.Aliases) > 0 {
			aliases = " (aliases: " + strings.Join(lk.Aliases, ", ") + ")"
		}
		fmt.Printf("  %-12s%s\n    %s\n", lk.Name, aliases, lk.Summary)
		keys := make([]string, 0, len(lk.Palette))
		for k := range lk.Palette {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		fmt.Printf("    palette: %s\n\n", strings.Join(keys, " "))
	}
}
