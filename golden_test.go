package main

// Golden/snapshot tests: render fixtures (and the bundled example)
// to page SVGs and compare against testdata/golden/.
//
// Two kinds of golden, on purpose:
//   - Full normalized SVG for small synthetic fixtures in a few
//     representative styles: a diff shows exactly what moved.
//   - Hash + excerpt for the style matrix (18 styles) and the
//     bundled example (embedded PNG stills make full goldens huge
//     and unreadable): sha256 of the normalized SVG, byte count, and
//     the lettering lines, so a failure says what changed in words
//     and the contact sheet shows it in pictures.
//
// Normalization: data-URI images are replaced by a placeholder with
// their length and hash (the bytes are an asset, not renderer
// output), and elements are put one per line for readable diffs.
// There are no timestamps or random ids in the output to strip —
// the determinism test proves that.
//
// Update goldens after an intentional rendering change:
//
//	AKVARELO_UPDATE_GOLDEN=1 go test -run 'Golden|StyleMatrix' .
//
// then eyeball the diff (and the contact sheet) before committing.

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var dataURIRe = regexp.MustCompile(`data:image/[^;]+;base64,[A-Za-z0-9+/=]+`)

func normalizeSVG(svg string) string {
	svg = dataURIRe.ReplaceAllStringFunc(svg, func(m string) string {
		sum := sha256.Sum256([]byte(m))
		return fmt.Sprintf("data:image/placeholder;len=%d;sha256=%x", len(m), sum[:6])
	})
	svg = strings.ReplaceAll(svg, "><", ">\n<")
	return svg + "\n"
}

// goldenCompare compares got with testdata/golden/<name>, or rewrites
// it when AKVARELO_UPDATE_GOLDEN=1.
func goldenCompare(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", "golden", name)
	if os.Getenv("AKVARELO_UPDATE_GOLDEN") == "1" {
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0644); err != nil {
			t.Fatal(err)
		}
		t.Logf("updated golden %s (%d bytes)", path, len(got))
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("golden %s: %v (run with AKVARELO_UPDATE_GOLDEN=1 to create)", path, err)
	}
	if string(want) != got {
		t.Errorf("golden %s differs:\n%s\n(if intentional: AKVARELO_UPDATE_GOLDEN=1 go test -run Golden . and review the diff)",
			path, firstDiff(string(want), got))
	}
}

// firstDiff shows the first differing line with context, so a golden
// failure is debuggable without dumping both files.
func firstDiff(want, got string) string {
	wl, gl := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < len(wl) && i < len(gl); i++ {
		if wl[i] != gl[i] {
			var sb strings.Builder
			fmt.Fprintf(&sb, "first difference at line %d:\n", i+1)
			for j := max(0, i-2); j < i; j++ {
				fmt.Fprintf(&sb, "  %s\n", wl[j])
			}
			fmt.Fprintf(&sb, "- %s\n+ %s\n", wl[i], gl[i])
			return sb.String()
		}
	}
	return fmt.Sprintf("line counts differ: golden %d lines, got %d lines", len(wl), len(gl))
}

// renderFixture loads a fixture/example comic and renders its pages
// in a style. The caller does not close anything.
func renderFixture(t *testing.T, path, styleName string) []string {
	t.Helper()
	dsl, err := loadComicDSL(path, "lua")
	if err != nil {
		t.Fatal(err)
	}
	defer dsl.L.Close()
	if styleName == "" {
		styleName = dsl.Style
	}
	if styleName == "" {
		styleName = "classic"
	}
	st, err := comicStyleFor(styleName, testStyleDirs(t)...)
	if err != nil {
		t.Fatal(err)
	}
	pages, err := dslComicPageSVGs(dsl, comicPerPage, st)
	if err != nil {
		t.Fatal(err)
	}
	return pages
}

func TestGoldenFixtures(t *testing.T) {
	cases := []struct{ fixture, style string }{
		{"basic", "classic"},
		{"basic", "pop"},   // biggest type/radius/stroke in the library
		{"basic", "noir"},  // dark caption plate, square-ish corners
		{"basic", "swiss"}, // radius = 0: square corners must apply
		{"longtext", "classic"},
		{"longtext", "pop"},
		{"custom-art", "classic"},
	}
	for _, tc := range cases {
		t.Run(tc.fixture+"-"+tc.style, func(t *testing.T) {
			pages := renderFixture(t, filepath.Join("testdata", "fixtures", tc.fixture+".lua"), tc.style)
			var sb strings.Builder
			for i, p := range pages {
				fmt.Fprintf(&sb, "<!-- page %d -->\n%s", i+1, normalizeSVG(p))
			}
			goldenCompare(t, tc.fixture+"-"+tc.style+".svg", sb.String())
		})
	}
}

// hashGolden renders pages to the hash+excerpt form: per page the
// sha256 and size of the normalized SVG plus every lettering line,
// so a change in words is visible even though geometry is hashed.
func hashGolden(pages []string) string {
	var sb strings.Builder
	for i, p := range pages {
		norm := normalizeSVG(p)
		sum := sha256.Sum256([]byte(norm))
		fmt.Fprintf(&sb, "page %d: sha256=%x bytes=%d\n", i+1, sum, len(norm))
		shapes, _, _, _ := parseSVG(p, "golden")
		var texts []string
		for _, sh := range shapes {
			if sh.Kind == "text" && strings.TrimSpace(sh.Text) != "" {
				texts = append(texts, sh.Text)
			}
		}
		for _, tx := range texts {
			fmt.Fprintf(&sb, "  text: %s\n", tx)
		}
	}
	return sb.String()
}

func TestGoldenExampleComic(t *testing.T) {
	// The bundled example in its own style (wiggly): hash+excerpt keeps the golden small and
	// the lettering reviewable.
	pages := renderFixture(t, testDemoComic, "")
	goldenCompare(t, "example-muso.txt", hashGolden(pages))
}

// TestStyleMatrixGolden hashes the basic fixture in every style
// package on disk: any style edit (or a style silently not applying)
// changes exactly its line.
func TestStyleMatrixGolden(t *testing.T) {
	names := styleNamesOnDisk(t)
	var sb strings.Builder
	for _, name := range names {
		pages := renderFixture(t, "testdata/fixtures/basic.lua", name)
		norm := normalizeSVG(strings.Join(pages, "\n"))
		sum := sha256.Sum256([]byte(norm))
		fmt.Fprintf(&sb, "%s sha256=%x bytes=%d\n", name, sum, len(norm))
	}
	goldenCompare(t, "style-matrix.txt", sb.String())
}

// styleNamesOnDisk lists lua/styles/*.lua, sorted — the matrix is
// driven by the directory, so a new style package is tested (and
// needs a golden line) automatically.
func styleNamesOnDisk(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join("lua", "styles"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".lua") {
			names = append(names, strings.TrimSuffix(e.Name(), ".lua"))
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		t.Fatal("no style packages found")
	}
	return names
}
