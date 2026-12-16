# Akvarelo style library

A varied, public library of visual identities. Every style exists in
two matching halves, pickable by the same name:

- **Film look** — `[[look: NAME]]` in a screenplay (palette, font,
  wobble, backdrop, fps; see `looks.go`).
- **Comic style package** — `./akvarelo comic <name> --style=NAME`
  (balloons/captions; `lua/styles/NAME.lua`, see `comic_style.go`).

Drop your own package in `lua/styles/` (shared) or
`<project>/styles/` (project-local, wins) — a Lua file returning a
table; missing fields fall back to `classic`.

| Name | Identity | Wobble | Use it for |
|---|---|---|---|
| `pop` | Popping kids-TV: saturated magenta/cyan/yellow, sunburst, confetti, clean geometry | 0 | Teaching, alphabet, children (LUMA + PIPO, `tools/pop_alfabeto.py`) |
| `paper` | Warm cream paper, hand-wobbled ink, Patrick Hand | film default | Hand-drawn film look |
| `waterpaint` | Hand-inked European watercolor: sepia ink, parchment, terracotta | — | Comics, warm storybook work |
| `smoothy` | Straight clean sepia ink on parchment, terracotta accent (comic palette shared with `waterpaint`) | 0 | Video, explainers, comics |
| `wiggly` | Wobbly hand-inked look: cream paper, near-black ink, red accent | lively | Naive, hand-drawn stories |
| `classic` / `soft` | Comic balloons, dark outline / softer hand | — | Comics |
| `tech` | Dark slate precision explainer | 0 | Technical explainers |
| `cinema` | Midnight HUD, amber/cyan/emerald | 0 | Sci-fi, handoffs |
| `terminal` | Phosphor-slate developer terminal | 0 | CLI/dev stories |
| `noir` | 1940s silver-screen chiaroscuro, letterbox | 0 | Drama, mystery |
| `editorial` | Warm archival print, vermilion + Prussian blue | 0 | Documentary |
| `blueprint` | Architectural cyanotype drafting table | 0 | Plans, systems |
| `risograph` | Indie zine, fluorescent coral + cobalt, halftone | lively | Zines, posters |
| `chalkboard` | Slate-green lecture blackboard, pastel chalks | gentle | Lectures, teaching (quiet) |
| `synthwave` | 1980s neon sunset, perspective grid | 0 | Retro, music |
| `storybook` | Warm gouache picture-book | soft | Fables, children (quiet) |
| `swiss` | International Typographic Style, signal red/cobalt | 0 | Posters, data |

## The pop alfabeto style

Completely new for Esperanto teaching (esperanto-kurso.net later):
no wiggly line anywhere, popping rotating palettes, giant letter
card in the middle, fitting sample word + clean geometric
pictogram, little text. New characters: **LUMA** (magenta star,
teacher) and **PIPO** (cyan ball, learner).
Renderer: `tools/pop_alfabeto.py` (PIL, 1920×1080, 24fps, reuses
the Piper audio/SRT timing). Script stays direct-method:
hear → repeat → example, 28 letters, group + full recaps.

Voice order: eo-gosia leads (more accurate alphabet), eo-darkman repeats.
