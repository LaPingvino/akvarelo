# Akvarelo

Deterministic comic & animated-video toolkit: write a screenplay
(Fountain) or a comic script (Lua DSL), get paged comic PDFs/HTML,
Lottie, subtitled MP4s and stills — rendered from an exact
S-expression/render-tree model, no regeneration roulette.
TeX for comics, roughly.

## Build

```sh
go build -o akvarelo .
./akvarelo looks                       # built-in visual looks
./akvarelo comic examples/muso-kaj-zombioj.lua --style=storybook
./akvarelo [--project=NAME] fountain <file.fountain>
./akvarelo [--project=NAME] video <name>
./akvarelo render <script.lua> [out.png] [WxH] [style]
./akvarelo check <file.lua>            # invariant check (overflow/overlap/empty/contrast)
./akvarelo trace <in.png> [out.svg]    # bitmap -> vector paths (potrace equivalent)
./akvarelo sign examples/sign-demo.sgn out.mp4 --sheet=out.svg  # elevated gloss -> schematic signed video
./akvarelo inquire <comic.lua|scene.json> [out.dj] [--slides] [--no-images]
./akvarelo from-inquire <file.dj> [out.lua] [--scene]          # InQuire ->
```

Projects live in `projects/<name>/` (`characters/ scenes/ screenplay/
output/ assets/`, plus `voices.json` casting). Shared drawing code and
style packages live in `lua/` (`lua/styles/<name>.lua`).

## Styles

`classic soft paper pop tech cinema terminal noir editorial blueprint
risograph chalkboard synthwave storybook swiss waterpaint wiggly smoothy`
— see `docs/STYLES.md`.

## Docs

- `docs/DSL.md` — authoring cookbook (staging, components, geometry)
- `docs/PIPELINE.md` — technical handbook (commands, formats, gaps)
- `docs/STYLES.md` — style library
- `docs/TESTING.md` — test framework: goldens, invariants, contact sheet
- `docs/TRACE.md` — bitmap tracer (potrace equivalent)
- `docs/SIGN.md` — SignScore prototype: elevated gloss, lexicon poses, signed video
- **SignScore playground (live)**: <https://lapingvino.github.io/signscore/> — the sign
  engines in your browser (WASM core from this repo: `web-sign/` +
  `scripts/build-sign-web.sh`; the site lives in the signscore repo, whose
  Pages serve it): pick a language, edit gloss, look up dictionaries, and see
  the counted gaps (*signer baiting*). Format, dictionaries and data policy
  live in [LaPingvino/signscore](https://github.com/LaPingvino/signscore).
  This repo's own site is the project page: <https://lapingvino.github.io/akvarelo/>
- `docs/INQUIRE.md` — InQuire bridge: comic/scene ↔ .dj document/deck

## Licence

MIT — see `LICENSE` (Copyright © 2026 Joop Kiefte).
Vendored/third-party bits keep their own terms: `lua/fennel.lua` is
MIT (Calvin Rose and contributors); fonts in `assets/fonts/` are
Comic Neue and Patrick Hand under the SIL Open Font License 1.1
(`ComicNeue-OFL.txt`, `PatrickHand-OFL.txt`) and Schoolbell under
Apache-2.0 (`Schoolbell-Apache-2.0.txt`).
