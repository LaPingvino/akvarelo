package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Convert SVG content (from our Lua renderer) into Lottie shape layer items.
// We parse the simple SVG elements our renderer produces:
// - <path d="..." fill="..." />
// - <circle cx="" cy="" r="" fill="" />
// - <text ...>...</text> (ignored for now — subtitles handle text)
//
// This is NOT a general SVG parser — it only handles our own output.

type lottieShapeItem = map[string]any

func svgToLottieShapes(svgContent string) []lottieShapeItem {
	var shapes []lottieShapeItem

	// Parse path elements
	pathRe := regexp.MustCompile(`<path\s+d="([^"]+)"[^/]*/?>`)
	fillRe := regexp.MustCompile(`fill="([^"]*)"`)
	strokeRe := regexp.MustCompile(`stroke="([^"]*)"`)
	strokeWidthRe := regexp.MustCompile(`stroke-width="([^"]*)"`)

	// Find all path and circle elements
	elementRe := regexp.MustCompile(`<(path|circle)[^>]*>`)
	elements := elementRe.FindAllString(svgContent, -1)

	for _, elem := range elements {
		if strings.HasPrefix(elem, "<circle") {
			shape := parseCircleElement(elem)
			if shape != nil {
				shapes = append(shapes, shape)
			}
			continue
		}

		pathMatch := pathRe.FindStringSubmatch(elem)
		if pathMatch == nil {
			continue
		}
		pathData := pathMatch[1]

		// Get fill
		fill := "none"
		if m := fillRe.FindStringSubmatch(elem); m != nil {
			fill = m[1]
		}

		// Get stroke
		stroke := "#222"
		if m := strokeRe.FindStringSubmatch(elem); m != nil {
			stroke = m[1]
		}

		sw := 3.5
		if m := strokeWidthRe.FindStringSubmatch(elem); m != nil {
			if v, err := strconv.ParseFloat(m[1], 64); err == nil {
				sw = v
			}
		}

		// Convert SVG path to Lottie path shape
		vertices, inPts, outPts, closed := parseSVGPath(pathData)
		if len(vertices) < 2 {
			continue
		}

		// Path shape
		pathShape := lottieShapeItem{
			"ty": "sh",
			"ks": map[string]any{
				"a": 0,
				"k": map[string]any{
					"c": closed,
					"v": vertices,
					"i": inPts,
					"o": outPts,
				},
			},
		}
		shapes = append(shapes, pathShape)

		// Stroke
		if stroke != "none" && stroke != "" {
			sc := hexToLottieColor(stroke)
			shapes = append(shapes, lottieShapeItem{
				"ty": "st",
				"c":  map[string]any{"a": 0, "k": sc},
				"o":  map[string]any{"a": 0, "k": 100},
				"w":  map[string]any{"a": 0, "k": sw},
				"lc": 2, // round cap
				"lj": 2, // round join
			})
		}

		// Fill
		if fill != "none" && fill != "" {
			fc := hexToLottieColor(fill)
			shapes = append(shapes, lottieShapeItem{
				"ty": "fl",
				"c":  map[string]any{"a": 0, "k": fc},
				"o":  map[string]any{"a": 0, "k": 100},
			})
		}
	}

	return shapes
}

func parseCircleElement(elem string) lottieShapeItem {
	cxRe := regexp.MustCompile(`cx="([^"]*)"`)
	cyRe := regexp.MustCompile(`cy="([^"]*)"`)
	rRe := regexp.MustCompile(`\sr="([^"]*)"`)
	fillRe := regexp.MustCompile(`fill="([^"]*)"`)

	cxM := cxRe.FindStringSubmatch(elem)
	cyM := cyRe.FindStringSubmatch(elem)
	rM := rRe.FindStringSubmatch(elem)
	if cxM == nil || cyM == nil || rM == nil {
		return nil
	}

	cx, _ := strconv.ParseFloat(cxM[1], 64)
	cy, _ := strconv.ParseFloat(cyM[1], 64)
	r, _ := strconv.ParseFloat(rM[1], 64)

	fill := "#222"
	if m := fillRe.FindStringSubmatch(elem); m != nil {
		fill = m[1]
	}

	// Lottie ellipse shape
	result := []lottieShapeItem{
		{
			"ty": "el",
			"p":  map[string]any{"a": 0, "k": []float64{cx, cy}},
			"s":  map[string]any{"a": 0, "k": []float64{r * 2, r * 2}},
		},
	}

	if fill != "none" {
		fc := hexToLottieColor(fill)
		result = append(result, lottieShapeItem{
			"ty": "fl",
			"c":  map[string]any{"a": 0, "k": fc},
			"o":  map[string]any{"a": 0, "k": 100},
		})
	}

	// Group them
	return lottieShapeItem{
		"ty": "gr",
		"it": append(result, lottieShapeItem{
			"ty": "tr",
			"p":  map[string]any{"a": 0, "k": []float64{0, 0}},
			"a":  map[string]any{"a": 0, "k": []float64{0, 0}},
			"s":  map[string]any{"a": 0, "k": []float64{100, 100}},
			"r":  map[string]any{"a": 0, "k": 0},
			"o":  map[string]any{"a": 0, "k": 100},
		}),
	}
}

// Parse a simple SVG path (M, L, Q, Z commands) into Lottie vertices
func parseSVGPath(d string) (vertices [][]float64, inTangents [][]float64, outTangents [][]float64, closed bool) {
	// Tokenize
	re := regexp.MustCompile(`([MLQZmlqz])|(-?\d+\.?\d*)`)
	tokens := re.FindAllString(d, -1)

	var verts [][]float64
	var ins [][]float64
	var outs [][]float64

	cmd := ""
	var nums []float64
	var lastX, lastY float64

	flush := func() {
		switch cmd {
		case "M", "m":
			if len(nums) >= 2 {
				if cmd == "m" && len(verts) > 0 {
					nums[0] += lastX
					nums[1] += lastY
				}
				verts = append(verts, []float64{nums[0], nums[1]})
				ins = append(ins, []float64{0, 0})
				outs = append(outs, []float64{0, 0})
				lastX, lastY = nums[0], nums[1]
			}
		case "L", "l":
			for i := 0; i+1 < len(nums); i += 2 {
				x, y := nums[i], nums[i+1]
				if cmd == "l" {
					x += lastX
					y += lastY
				}
				verts = append(verts, []float64{x, y})
				ins = append(ins, []float64{0, 0})
				outs = append(outs, []float64{0, 0})
				lastX, lastY = x, y
			}
		case "Q", "q":
			// Quadratic bezier: control point + end point
			for i := 0; i+3 < len(nums); i += 4 {
				cpx, cpy := nums[i], nums[i+1]
				ex, ey := nums[i+2], nums[i+3]
				if cmd == "q" {
					cpx += lastX
					cpy += lastY
					ex += lastX
					ey += lastY
				}
				// Set out-tangent of previous point
				if len(outs) > 0 {
					outs[len(outs)-1] = []float64{
						(cpx - lastX) * 1.0,
						(cpy - lastY) * 1.0,
					}
				}
				// Add end point with in-tangent
				verts = append(verts, []float64{ex, ey})
				ins = append(ins, []float64{
					(cpx - ex) * 1.0,
					(cpy - ey) * 1.0,
				})
				outs = append(outs, []float64{0, 0})
				lastX, lastY = ex, ey
			}
		case "Z", "z":
			closed = true
		}
		nums = nil
	}

	for _, tok := range tokens {
		if len(tok) == 1 && strings.ContainsAny(tok, "MLQZmlqz") {
			flush()
			cmd = tok
		} else {
			if v, err := strconv.ParseFloat(tok, 64); err == nil {
				nums = append(nums, v)
			}
		}
	}
	flush()

	return verts, ins, outs, closed
}

func hexToLottieColor(hex string) []float64 {
	hex = strings.TrimPrefix(hex, "#")
	if len(hex) == 3 {
		hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
	}
	if len(hex) != 6 {
		return []float64{0, 0, 0, 1}
	}
	r, _ := strconv.ParseInt(hex[0:2], 16, 64)
	g, _ := strconv.ParseInt(hex[2:4], 16, 64)
	b, _ := strconv.ParseInt(hex[4:6], 16, 64)
	return []float64{
		float64(r) / 255.0,
		float64(g) / 255.0,
		float64(b) / 255.0,
		1,
	}
}

// Render a character to Lottie shapes for embedding in a scene
func characterToLottieShapes(ch Character, pose string, luaDir string) ([]any, error) {
	svg, err := renderCharacterAuto(ch, pose, 200, 400, luaDir)
	if err != nil {
		return nil, fmt.Errorf("rendering character %s: %w", ch.ID, err)
	}

	shapes := svgToLottieShapes(svg)
	result := make([]any, len(shapes))
	for i, s := range shapes {
		result[i] = s
	}
	return result, nil
}
