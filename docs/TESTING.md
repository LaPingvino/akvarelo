# Testing Akvarelo

The test framework exists because creations kept coming out wonky in
ways nobody caught until eyeballing the page: nearly-empty panels, a
night panel reading as sunset, art under speech, clipped text,
styles silently not applying. Each of those classes now has a named
test or a named checker invariant.

## Running

```sh
test/run.sh        # gofmt check + go vet + go test ./...
go test ./...      # just the tests
```

CI (`.github/workflows/ci.yml`) runs the same on push/PR.

## What is tested

- **Golden/snapshot** (`golden_test.go`, `testdata/golden/`): small
  synthetic fixtures (`testdata/fixtures/basic|longtext|custom-art.lua`)
  rendered to page SVG in representative styles and compared in full
  (data-URI images normalized to length+hash, one element per line,
  so diffs are readable). The bundled example and the full
  18-style matrix are hash+excerpt goldens instead: sha256 + size of
  the normalized SVG plus every lettering line — full SVG there
  would embed PNG stills / repeat the same art 18 times, while the
  excerpt keeps word changes reviewable and the contact sheet shows
  the pictures.
- **Style matrix** (`check_test.go`): every `lua/styles/*.lua` on
  disk (discovered, not hardcoded — a new package is tested
  automatically) loads with *all* fields set, passes the style
  invariants, renders the basic fixture with no checker errors, and
  produces output distinct from `classic` and from every other
  style. One pinned exception: `smoothy` and `waterpaint` currently
  carry identical comic values although `docs/STYLES.md` describes
  different looks; the test pins the alias so diverging them is a
  deliberate, visible change.
- **Determinism**: fixtures and the example rendered five times
  (fresh Lua states) are byte-identical; style listing order is
  sorted, not map order. Seeds: DSL art wobble is seeded per panel
  (1000+), SFX synthesis uses seed 42 — both fixed, now proven.
- **Invariants** (`check.go`): see below. The checker is also fed
  crafted bad panels/SVGs to prove it catches each class, not just
  passes clean input.
- **Load-time rejection**: unknown DSL/style fields (the typo that
  silently does not apply), balloon tails outside the picture, and
  explicit zero style values (`swiss` `radius = 0` = square corners,
  previously replaced by classic's 14).

## Updating goldens

After an *intentional* rendering change:

```sh
AKVARELO_UPDATE_GOLDEN=1 go test -run 'Golden|StyleMatrix' .
git diff testdata/golden/     # review every line that moved
tools/contactsheet.sh         # eyeball all 18 styles
```

Never update goldens to make a red test green without reading the
diff: the diff *is* the review.

## Adding a fixture

Drop a `.lua` comic in `testdata/fixtures/`, add a case to
`TestGoldenFixtures`, run with `AKVARELO_UPDATE_GOLDEN=1`, and add
the path to `TestCheckFixturesAndExampleClean`. Keep fixtures small
and synthetic — one element or one failure class each.

## The checker (`check.go`)

`checkComicFile` / `checkDSLComic` render a comic in memory and
report `checkIssue`s (`error` = will look broken, `warn` = likely
wonky), each with a stable code and page/panel identification:

| code | meaning |
|---|---|
| `empty-art` / `near-empty-art` | panel art ink coverage zero / below 0.4% |
| `shape-off-canvas` | a shape entirely outside the panel canvas |
| `text-overflow` | balloon/caption line wider than its box (estimated) |
| `balloon-covers-art` | balloon body taller than the strip above the picture |
| `balloon-outside-panel`, `balloon-overlap`, `panel-overlap`, `panel-off-page` | layout escapes |
| `tail-outside-picture` | balloon tail tip outside the picture |
| `sfx-overflow` / `title-overflow` | display lettering too wide even at floor size |
| `off-page` | an element escapes the page (panel art is clipped to its picture first) |
| `invalid-xml`, `nan-inf`, `negative-size` | malformed SVG output |
| `contrast` | text/background WCAG ratio below 4.5:1 (warn) / 3:1 (error); accent/stroke below 3:1 (warn) |
| `style-colour`, `style-font-size`, `style-negative` | unparseable colour, absurd numbers |

Approximations, deliberately: text width is estimated by character
class (`estTextWidth` in `comic.go`, calibrated to the DejaVu Sans
fallback, since Patrick Hand is not everywhere — the old flat
11px/char let lines run off balloons wherever the font was missing);
ink coverage is estimated from shape bounding boxes in the panel
SVG (filled shapes 65% of clipped bbox, stroke-only shapes
half-perimeter × stroke width, images in full, paper-coloured fills
count only their stroke). Crude as art criticism, plenty to tell
"drawn" from "nearly empty".

### `akvarelo check` (wiring)

`runCheckCLI(args, projectDir, luaDir) int` in `check.go` already
implements `akvarelo check <file.lua> [--style=NAME]` (exit 0 clean
or warnings only, 1 errors, 2 could not check). It only needs a
case in `main.go`'s switch and a usage line:

```go
case "check":
    os.Exit(runCheckCLI(os.Args[2:], projectDir, luaDir))
```

## Contact sheet

```sh
tools/contactsheet.sh [out.html]   # basic fixture × every style
```

One HTML page, each style's first page inline with its checker
issue count. Eyeball it after any style/layout change; goldens
catch *that* something changed, the sheet shows *whether it looks
right*.

## Where wonkiness enters (audit summary)

- **Silent non-application**: unknown keys in DSL/style tables were
  ignored; explicit `0` style values were treated as missing;
  partial style packages fall back to classic field-by-field. Fixed:
  unknown keys error, zeros apply, matrix test requires complete
  library packages.
- **Text metrics**: wrapping was character-count at a Patrick-Hand
  calibration; the DejaVu fallback is wider, so text clipped.
  Captions never wrapped at all; long words never split; SFX/title/
  page-title had no fit check; line height ignored `font_size`.
  Fixed: width-based wrapping, caption wrap+split, hard-split,
  display auto-shrink, scaled line height, fewer lines per panel
  when type is big.
- **Geometry**: tail fractions unvalidated; `--per-page` > 6 runs
  panels off the page; balloon body could outgrow its strip.
  Fixed/checked: tail range errors at load, checker flags the rest.
- **Art state**: `set_bg` is sticky fill state — forget to reset it
  and later shapes fill paper-coloured (invisible) or wrong; there
  is no per-panel background, so `moon` art on cream paper reads as
  day/sunset, not night. Coverage check catches the invisible case;
  backgrounds are improvement #1 below.
- **Escaping**: `text()` primitives emitted unescaped text
  (`a & b` = invalid XML). Fixed; checker validates XML.
- **Determinism**: wobble/SFX seeds are fixed; the risks are map
  iteration (style names, palettes) and Lua table order. Sorted
  where output-visible; determinism test renders repeatedly.

## Further improvement ideas, ranked

Ranked by wonkiness-prevented per effort:

1. **Per-panel background** (`bg = "#101830"` on a panel, or art
   functions declaring one): night panels stop reading as sunset;
   also gives contrast checks a real background for SFX/title.
   Small: one DSL field + one rect + checker pair. *Highest value.*
2. **Wire `akvarelo check` into `comic`**: run the checker before
   writing files, print warnings, fail on errors (flag to force).
   Prevents shipping a wonky comic at all; the checker exists.
3. **Embed the lettering font** (`@font-face` data URI in page SVG,
   or rasterize with the bundled TTF): metrics become exact
   everywhere, wrapping can use real Patrick Hand widths (tighter
   balloons, name back on the first line), PDF/HTML/PNG agree.
4. **Real text measurement**: parse Patrick Hand's `hmtx` once
   (stdlib-only TTF reader for advance widths) and replace
   character-class estimates; pairs with #3.
5. **Seed pinning in output metadata**: stamp style name, seed base
   and akvarelo version into SVG comments/PDF metadata, so a wonky
   page found later can be reproduced exactly.
6. **Asset lint**: check `image()` assets exist, aspect vs box,
   resolution vs panel size at load/check time (missing already
   errors; stretched/blurry does not).
7. **Split-panel lettering**: a split balloon repeats SFX/title on
   every chunk panel; only the first should carry them. Also the
   speaker name repeats — decide and pin with a fixture.
8. **Layout solver for balloons**: balloon width/position from text
   amount and speaker position instead of fixed 468px; two balloons
   per panel (dialogue) with overlap avoidance. Bigger; the checker
   invariants already describe the constraints it must satisfy.
9. **Visual diff tooling**: render goldens to PNG in CI and diff
   pixels with a tolerance, uploading before/after on failure.
   Catches rasterizer/font drift that SVG goldens cannot.
10. **Scene-comic fixtures**: golden + invariant coverage for the
    scene/episode path (`comicPanels`, speaker heads), not only the
    DSL; needs a tiny synthetic scene + character fixture.
11. **Fuzz the DSL loader**: `go test -fuzz` over comic/style Lua
    tables for panics and silent acceptance.
12. **`set_bg` scoping**: save/restore fill around art functions, or
    a `with_bg(color, fn)` primitive, so fill state cannot leak
    between shapes/panels.
