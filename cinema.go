package main

// Cinema rendering helpers: SVG gradients, fast <pattern> backdrops,
// vignette & anamorphic letterbox overlays, drop-shadow / glow filters,
// and hybrid raster image layers (PNG/JPG/WebP + Accolade [[board:]] plates).

import (
	"encoding/base64"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// renderSceneDefs emits reusable SVG filter definitions (drop shadow and
// luminous glow) when any element in the scene requests them.
func renderSceneDefs(scene Scene) string {
	needShadow, needGlow := false, false
	for _, el := range scene.Elements {
		if el.Shadow {
			needShadow = true
		}
		if el.Glow {
			needGlow = true
		}
	}
	if !needShadow && !needGlow {
		return ""
	}
	var sb strings.Builder
	sb.WriteString(`<defs>`)
	if needShadow {
		sb.WriteString(`<filter id="akvareloShadow" x="-20%" y="-20%" width="140%" height="140%">` +
			`<feDropShadow dx="0" dy="8" stdDeviation="10" flood-color="#000000" flood-opacity="0.48"/>` +
			`</filter>`)
	}
	if needGlow {
		sb.WriteString(`<filter id="akvareloGlow" x="-30%" y="-30%" width="160%" height="160%">` +
			`<feGaussianBlur in="SourceGraphic" stdDeviation="6" result="blur"/>` +
			`<feMerge><feMergeNode in="blur"/><feMergeNode in="SourceGraphic"/></feMerge>` +
			`</filter>`)
	}
	sb.WriteString(`</defs>`)
	return sb.String()
}

// renderSceneSurface draws the scene's base fill (solid or linear/radial
// gradient) plus its screen-fixed backdrop texture using lightweight SVG
// <pattern> definitions.
func renderSceneSurface(scene Scene, prefix string) string {
	w, h := scene.Width, scene.Height
	bg := scene.Background
	if bg == "" {
		bg = "#e8dcc8"
	}
	var sb strings.Builder
	if scene.Gradient != "" {
		fields := strings.Fields(scene.Gradient)
		gid := prefix + "bggrad"
		switch {
		case len(fields) >= 3 && strings.EqualFold(fields[0], "radial"):
			fmt.Fprintf(&sb,
				`<defs><radialGradient id="%s" cx="50%%" cy="45%%" r="70%%"><stop offset="0%%" stop-color="%s"/><stop offset="100%%" stop-color="%s"/></radialGradient></defs>`+
					`<rect width="%d" height="%d" fill="url(#%s)"/>`,
				gid, fields[1], fields[2], w, h, gid)
		case len(fields) >= 3 && strings.EqualFold(fields[0], "horiz"):
			fmt.Fprintf(&sb,
				`<defs><linearGradient id="%s" x1="0%%" y1="0%%" x2="100%%" y2="0%%"><stop offset="0%%" stop-color="%s"/><stop offset="100%%" stop-color="%s"/></linearGradient></defs>`+
					`<rect width="%d" height="%d" fill="url(#%s)"/>`,
				gid, fields[1], fields[2], w, h, gid)
		case len(fields) >= 2:
			fmt.Fprintf(&sb,
				`<defs><linearGradient id="%s" x1="0%%" y1="0%%" x2="0%%" y2="100%%"><stop offset="0%%" stop-color="%s"/><stop offset="100%%" stop-color="%s"/></linearGradient></defs>`+
					`<rect width="%d" height="%d" fill="url(#%s)"/>`,
				gid, fields[0], fields[1], w, h, gid)
		default:
			fmt.Fprintf(&sb, `<rect width="%d" height="%d" fill="%s"/>`, w, h, bg)
		}
	} else {
		fmt.Fprintf(&sb, `<rect width="%d" height="%d" fill="%s"/>`, w, h, bg)
	}
	sb.WriteString(renderBackdropPattern(scene, scene.BackdropColor, prefix))
	return sb.String()
}

// renderBackdropPattern draws screen-fixed surface textures via SVG <pattern>,
// avoiding hundreds of repeated primitives per frame.
func renderBackdropPattern(scene Scene, color, prefix string) string {
	if scene.Backdrop == "" {
		return ""
	}
	if color == "" {
		color = "#243040"
	}
	w, h := scene.Width, scene.Height
	pid := prefix + "pat"

	switch scene.Backdrop {
	case "dots":
		return fmt.Sprintf(
			`<defs><pattern id="%s" width="60" height="60" patternUnits="userSpaceOnUse">`+
				`<circle cx="30" cy="30" r="1.6" fill="%s" opacity="0.48"/>`+
				`</pattern></defs><rect width="%d" height="%d" fill="url(#%s)"/>`,
			pid, color, w, h, pid)

	case "grid":
		return fmt.Sprintf(
			`<defs><pattern id="%s" width="60" height="60" patternUnits="userSpaceOnUse">`+
				`<path d="M 60 0 L 0 0 0 60" fill="none" stroke="%s" stroke-width="1" opacity="0.28"/>`+
				`</pattern></defs><rect width="%d" height="%d" fill="url(#%s)"/>`,
			pid, color, w, h, pid)

	case "blueprint":
		// Minor 24px grid nested inside major 120px architectural drafting grid.
		return fmt.Sprintf(
			`<defs><pattern id="%s" width="120" height="120" patternUnits="userSpaceOnUse">`+
				`<path d="M 24 0 L 24 120 M 48 0 L 48 120 M 72 0 L 72 120 M 96 0 L 96 120 `+
				`M 0 24 L 120 24 M 0 48 L 120 48 M 0 72 L 120 72 M 0 96 L 120 96" `+
				`fill="none" stroke="%s" stroke-width="0.7" opacity="0.16"/>`+
				`<path d="M 120 0 L 0 0 0 120" fill="none" stroke="%s" stroke-width="1.3" opacity="0.32"/>`+
				`</pattern></defs><rect width="%d" height="%d" fill="url(#%s)"/>`,
			pid, color, color, w, h, pid)

	case "scanlines":
		return fmt.Sprintf(
			`<defs><pattern id="%s" width="8" height="6" patternUnits="userSpaceOnUse">`+
				`<rect x="0" y="0" width="8" height="2" fill="%s" opacity="0.28"/>`+
				`</pattern></defs><rect width="%d" height="%d" fill="url(#%s)"/>`,
			pid, color, w, h, pid)

	case "halftone":
		return fmt.Sprintf(
			`<defs><pattern id="%s" width="22" height="22" patternUnits="userSpaceOnUse">`+
				`<circle cx="6" cy="6" r="2.1" fill="%s" opacity="0.34"/>`+
				`<circle cx="17" cy="17" r="1.5" fill="%s" opacity="0.24"/>`+
				`</pattern></defs><rect width="%d" height="%d" fill="url(#%s)"/>`,
			pid, color, color, w, h, pid)

	case "grain":
		// Deterministic stipple grain tile — fast in rsvg-convert and adds
		// tactile paper/film texture without SVG turbulence stalls.
		return fmt.Sprintf(
			`<defs><pattern id="%s" width="48" height="48" patternUnits="userSpaceOnUse">`+
				`<circle cx="7" cy="9" r="0.9" fill="%s" opacity="0.09"/>`+
				`<circle cx="21" cy="5" r="0.7" fill="%s" opacity="0.07"/>`+
				`<circle cx="38" cy="14" r="1.0" fill="%s" opacity="0.08"/>`+
				`<circle cx="13" cy="27" r="0.8" fill="%s" opacity="0.06"/>`+
				`<circle cx="31" cy="29" r="0.9" fill="%s" opacity="0.08"/>`+
				`<circle cx="44" cy="39" r="0.7" fill="%s" opacity="0.07"/>`+
				`<circle cx="19" cy="43" r="1.0" fill="%s" opacity="0.06"/>`+
				`</pattern></defs><rect width="%d" height="%d" fill="url(#%s)"/>`,
			pid, color, color, color, color, color, color, color, w, h, pid)

	case "synthgrid":
		// Retro perspective horizon + glowing floor grid in the lower third.
		var sb strings.Builder
		horizon := float64(h) * 0.64
		fmt.Fprintf(&sb, `<line x1="0" y1="%.1f" x2="%d" y2="%.1f" stroke="%s" stroke-width="2" opacity="0.45"/>`,
			horizon, w, horizon, color)
		for i := 1; i <= 7; i++ {
			f := float64(i) / 7.0
			y := horizon + (float64(h)-horizon)*(f*f)
			fmt.Fprintf(&sb, `<line x1="0" y1="%.1f" x2="%d" y2="%.1f" stroke="%s" stroke-width="1.2" opacity="%.2f"/>`,
				y, w, y, color, 0.14+0.24*f)
		}
		cx := float64(w) / 2
		for i := -8; i <= 8; i++ {
			bx := cx + float64(i)*float64(w)*0.11
			tx := cx + float64(i)*float64(w)*0.025
			fmt.Fprintf(&sb, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%d" stroke="%s" stroke-width="1.1" opacity="0.22"/>`,
				tx, horizon, bx, h, color)
		}
		return sb.String()
	}
	return ""
}

// renderScenePostFX draws screen-space finishing layers (vignette and cinema
// letterbox bars) over the stage, beneath fades.
func renderScenePostFX(scene Scene, prefix string) string {
	w, h := scene.Width, scene.Height
	var sb strings.Builder
	if scene.Vignette > 0 {
		v := math.Min(math.Max(scene.Vignette, 0), 1)
		vid := prefix + "vig"
		fmt.Fprintf(&sb,
			`<defs><radialGradient id="%s" cx="50%%" cy="50%%" r="72%%">`+
				`<stop offset="48%%" stop-color="#000000" stop-opacity="0"/>`+
				`<stop offset="100%%" stop-color="#000000" stop-opacity="%.2f"/>`+
				`</radialGradient></defs><rect width="%d" height="%d" fill="url(#%s)"/>`,
			vid, v, w, h, vid)
	}
	if scene.Letterbox > 0 {
		ratio := scene.Letterbox
		if ratio < 1.8 {
			ratio = 2.39
		}
		activeH := float64(w) / ratio
		barH := (float64(h) - activeH) / 2
		if barH > 4 {
			fmt.Fprintf(&sb, `<rect x="0" y="0" width="%d" height="%.1f" fill="#050507"/>`, w, barH)
			fmt.Fprintf(&sb, `<rect x="0" y="%.1f" width="%d" height="%.1f" fill="#050507"/>`, float64(h)-barH, w, barH+1)
		}
	}
	return sb.String()
}

// resolveImagePath finds an image referenced by [[image:]] or [[board:]],
// checking absolute paths, scene.DataPath, projectDir, projectDir/assets, and
// the current working directory.
func resolveImagePath(imgPath string, scene Scene, projectDir string) string {
	if filepath.IsAbs(imgPath) {
		return imgPath
	}
	candidates := []string{}
	if scene.DataPath != "" {
		if filepath.IsAbs(scene.DataPath) {
			candidates = append(candidates, filepath.Join(scene.DataPath, imgPath))
		} else {
			if projectDir != "" {
				candidates = append(candidates,
					filepath.Join(projectDir, scene.DataPath, imgPath),
					filepath.Join(projectDir, "screenplay", scene.DataPath, imgPath),
				)
			}
			candidates = append(candidates, filepath.Join(scene.DataPath, imgPath))
		}
	}
	if projectDir != "" {
		candidates = append(candidates,
			filepath.Join(projectDir, imgPath),
			filepath.Join(projectDir, "assets", imgPath),
			filepath.Join(projectDir, "screenplay", imgPath),
		)
	}
	candidates = append(candidates, imgPath)
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			if abs, err := filepath.Abs(c); err == nil {
				return abs
			}
			return c
		}
	}
	if abs, err := filepath.Abs(imgPath); err == nil {
		return abs
	}
	return imgPath
}

var (
	imageDataMu    sync.RWMutex
	imageDataCache = map[string]string{}
)

// imageDataURI reads an image file once and caches a data: URI so rsvg-convert
// renders local artwork reliably regardless of directory/sandbox boundaries.
func imageDataURI(absPath string) string {
	info, err := os.Stat(absPath)
	if err != nil {
		return ""
	}
	key := fmt.Sprintf("%s|%d|%d", absPath, info.Size(), info.ModTime().UnixNano())
	imageDataMu.RLock()
	if uri, ok := imageDataCache[key]; ok {
		imageDataMu.RUnlock()
		return uri
	}
	imageDataMu.RUnlock()

	raw, err := os.ReadFile(absPath)
	if err != nil {
		return ""
	}
	mime := "image/png"
	switch strings.ToLower(filepath.Ext(absPath)) {
	case ".jpg", ".jpeg":
		mime = "image/jpeg"
	case ".webp":
		mime = "image/webp"
	case ".gif":
		mime = "image/gif"
	case ".svg":
		mime = "image/svg+xml"
	}
	uri := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(raw)
	imageDataMu.Lock()
	imageDataCache[key] = uri
	imageDataMu.Unlock()
	return uri
}

// renderImageSVG embeds a raster image (PNG/JPG/WebP) directly into the SVG
// stage with optional aspect-fit mode and rounded-corner clipping.
func renderImageSVG(elem Element, scene Scene, projectDir string) string {
	x, y, w, h := imageBounds(elem, scene)
	abs := resolveImagePath(elem.Image, scene, projectDir)
	href := imageDataURI(abs)
	if href == "" {
		return ""
	}
	par := "xMidYMid slice"
	if strings.EqualFold(elem.Fit, "contain") {
		par = "xMidYMid meet"
	} else if strings.EqualFold(elem.Fit, "stretch") {
		par = "none"
	}
	var sb strings.Builder
	clipAttr := ""
	if elem.Radius > 0 {
		cid := "imclip_" + sanitiseID(elem.ID)
		fmt.Fprintf(&sb, `<defs><clipPath id="%s"><rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="%.1f" ry="%.1f"/></clipPath></defs>`,
			cid, x, y, w, h, elem.Radius, elem.Radius)
		clipAttr = fmt.Sprintf(` clip-path="url(#%s)"`, cid)
	}
	fmt.Fprintf(&sb, `<image href="%s" x="%.1f" y="%.1f" width="%.1f" height="%.1f" preserveAspectRatio="%s"%s/>`,
		href, x, y, w, h, par, clipAttr)
	if elem.Color != "" && elem.StrokeWidth > 0 {
		r := ""
		if elem.Radius > 0 {
			r = fmt.Sprintf(` rx="%.1f" ry="%.1f"`, elem.Radius, elem.Radius)
		}
		fmt.Fprintf(&sb, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f"%s fill="none" stroke="%s" stroke-width="%.2f"/>`,
			x, y, w, h, r, elem.Color, elem.StrokeWidth)
	}
	return sb.String()
}

func imageBounds(elem Element, scene Scene) (x, y, w, h float64) {
	if len(elem.Geom) >= 4 {
		return elem.Geom[0], elem.Geom[1], elem.Geom[2], elem.Geom[3]
	}
	if len(elem.Geom) == 2 {
		return elem.Geom[0], elem.Geom[1], float64(scene.Width), float64(scene.Height)
	}
	return 0, 0, float64(scene.Width), float64(scene.Height)
}
