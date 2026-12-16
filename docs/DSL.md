# DSL Cookbook — how to make pictures and episodes

Reference for authoring with akvarelo: screenplays with staging, sets,
props, characters, components. Written so that any model (or human)
can iterate productively without rediscovering conventions.

The examples below use a project called `demo` with two human
characters, `ana` and `bob`, a quadruped `dog`, and sets such as
`room` and `street`. Substitute your own.

## The iteration loop (memorize this)

For authoring work (screenplays, sets, props, characters) the `akvarelo`
binary is already built — use `./akvarelo` as-is. Only rebuild when you
changed .go files (scene authors never do):

```
go build -o akvarelo .                                    # after ANY Go change
./akvarelo render sets/room out.png 1920x1080             # draw a set, LOOK at it
./akvarelo render props/fumo out.png 400x400              # draw a prop
./akvarelo --project=demo pose bob sitting-smoking p.png  # character model
./akvarelo --project=demo fountain projects/demo/screenplay/demo.eo.fountain
./akvarelo --project=demo frame projects/demo/scenes/demo-003.json 44 f.png   # 44 = SECONDS, not frames
./akvarelo --project=demo episode demo                    # Lottie + SRT
./akvarelo --project=demo video demo                      # clean MP4 + SRT (dub-ready)
./akvarelo --project=demo video demo --subtekstoj         # burn subs (preview only)
```

`render` and `frame` write both .svg and .png. **Always look at the
PNG before moving on.** One render per change; tune numbers, repeat.
2–3 iterations per asset is normal — budget for it.

## Screenplay staging directives

Written as Fountain notes `[[...]]` on their own lines. Everything else
is standard Fountain (scene headings EN./EKST., ALL-CAPS speakers,
dialogue, action lines).

```
[[titolkarto: TITOLO | subtitolo]]                  title-card scene (4.5s)
[[scenejo: room]]                                   set from lua/sets/
[[scenejo: street, vespero=1]]                      set params (comma-separated
                                                    key=val after the name)
                                                    scenejo is OPTIONAL — a
                                                    scene with only [[fono:]]
                                                    renders on plain color
                                                    (plainness can be the joke)
[[stilo: dream]]                                    sketch|reklamo|dream|clean
[[fono: #d8d2c4]]                                   background color
[[rolulo: BOB ĉe 0.33 sidas fumas skalo=1.9]]       place character
[[rolulo: DOG ĉe 0.47 kuŝas]]                       pose change = hard-cut swap
[[eniras: DOG de maldekstre al 0.47 dum 5 skalo=1.1]]  (spegulita works here
                                                    too; but eniras/foriras honor
                                                    ONLY de/al/dum/skalo= — no
                                                    alto=; scale-as-depth entries
                                                    need a follow-up [[rolulo]])
[[foriras: DOG al dekstre dum 3]]
[[aĵo: fumo ĉe 0.355 0.545 skalo=0.8 forto=1.2]]    prop from lua/props/
[[paŭzo: 2]]                                        hold a beat (seconds)
[[malaperas: fumo]]                                 fade out a prop or
                                                    character in place
```

Props ANIMATE by re-placement: a second `[[aĵo: parasxuto ĉe X2 Y2]]`
later in the scene appends a keyframe and the prop INTERPOLATES from
its previous position — free drift/fall/throw animation. Interpolation
is LINEAR across the whole gap
with NO hold — to keep a prop still between moves, bracket the hold
with a duplicate placement at the same position (characters hold
automatically; props do not). Prop SCALE is constant per scene — only
x/y/opacity keyframe; growth needs separate prop elements or a
large prop drifting into frame. A prop's FIRST placement is visible from t=0
regardless of where the directive sits; add `ekde=nun` to make it
appear at that timeline moment instead (timed reveal — a tossed
waffle, a delivered letter). Staging tip: a vendor should stand OFFSET
from a tall counter-prop's x (e.g. prop at 0.42, vendor at 0.2) or the
prop occludes them entirely. Characters re-placed via `[[rolulo]]` glide
similarly (1.2s); `[[eniras]]`/`[[foriras]]` slide from/off screen.
Note: `akvarelo frame`/`render`/`pose` write a sibling `.svg` next to the
`.png` — clean both up.

- Positions: fractions of width (`0.33`) or `maldekstre / mezmaldekstre /
  centre / mezdekstre / dekstre`. For `aĵo`: two fractions = x
  (of WIDTH) and y (of HEIGHT) — y≈0.72 is hand/counter level for a
  standing character, y≈0.78 is lap level for a SEATED one (their head
  is higher than you think), y≈0.46-0.5 is head/speech-bubble level
  for a standing skalo=1.6 figure, y≈0.5 floats at awning height.
- Poses: `sidas staras fumas gestas kuŝas kuras` (combinable:
  `sidas fumas` → pose `sitting-smoking`). `spegulita` mirrors
  (characters face +x by default; mirror the right-hand conversation
  partner so they face inward). **Pose support differs by model**:
  humans (human.lua) draw standing/sitting/smoking/gesturing — `kuŝas`
  and `kuras` on a human currently fall back to standing; a quadruped
  model (a character whose script is `dog`, drawn by a `lua/dog.lua`
  your project supplies) draws standing/lying (`kuŝas`) /running (`kuras`).
- Title-card scenes (`[[titolkarto:]]`) are self-contained — they take
  no `[[rolulo]]`/`[[aĵo]]`; stage cameos in a normal scene instead.
- Z-order = directive order: the FIRST-placed element renders on top.
  A foreground prop that must occlude a character therefore needs its
  `[[aĵo]]` BEFORE that character's `[[rolulo]]`. Sets always render
  behind ALL elements. CAVEAT: every pose CHANGE appends a fresh
  element segment, which drops that character to the BOTTOM of the
  z-stack from that moment — if late-scene occlusion matters, offset
  the x positions instead of relying on layering.
- Voice-only is fragile across parallel authoring: if someone adds a
  character JSON matching your offstage speaker's name, it silently
  grows a body at screen center. For intended voices use names that
  will never be characters (RAKONTANTO, VOĈO, ĈIUJ) or explicitly
  place the character where you want it.
- Set/prop/script filenames: ASCII only — spell Esperanto letters in
  the x-system (`loĝejo` → `logxejo.lua`, referenced as
  `[[scenejo: logxejo]]`); dashes in names map to underscores.
- Directives happen **at the current timeline moment** — an `eniras`
  between two dialogue lines fires between those lines.
- Speakers map to `projects/<p>/characters/*.json` by id or name
  (case-insensitive; spaces in cues are treated as underscores, so
  ANA MARIA == ANA_MARIA). **The filename must equal the id.**
  For multi-word characters always use the FULL id token in speaker
  headings and `[[rolulo]]` — a partial token (ANA) matches nothing
  and silently becomes a voice. Unmatched speakers (e.g. RAKONTANTO)
  are voice-only: subtitles without a body. The INVERSE also bites:
  any speaker that matches a character but was never `[[rolulo]]`-placed
  gets auto-staged at a default spot — so the dialogue speaker must be
  the SAME token as the body you placed (staging BOB_OLD but
  speaking as BOB spawns a phantom second Bob).
- Timing is computed from reading speed (~18 chars/s per subtitle,
  +0.4s gap; action lines +1.5s).

## Scene geometry conventions

- Scenes are 1920x1080 @ 24fps. **Floor line = 0.88 × height (y=950).**
- Characters render on a 200x400 canvas; feet at canvas y=365; the
  element anchor is the canvas center. `[[rolulo]]` computes the y so
  feet land on the floor — you only choose x.
- Character scale: **1.9 seated in armchairs, 1.5–1.7 standing,
  1.0–1.2 for a dog-sized quadruped.** Size set furniture to match:
  an armchair set built for two seated characters wants them at scale
  1.9 around x=0.33 / 0.67.
- Props render on 400x400 canvases by default, anchored at center.
- Element z-order: first element in the scene JSON = on top.
- INSIDE a set/prop render tree it is the OPPOSITE: painter's order,
  later child = on top (draw background first, details last).

## Drawing scripts (Lua render trees)

Scripts build a tree with `lua/dsl.lua` and call `render_tree(tree)`:

```lua
local d = require("dsl")
local c = require("components")     -- reusable furniture etc.
-- d.circle(x,y,r,opts) d.oval d.rect(x,y,w,h,opts) d.line(x1,y1,x2,y2,opts)
-- d.poly({x1,y1,...},opts) d.dot(x,y,r) d.group(children) d.rough(children)
-- opts: fill="#hex", stroke="#hex", stroke_width=N, no_fill=true,
--       no_stroke=true, round=N (poly only: rounded corners — the
--       "thick marker" look; THE key primitive for character outlines)
render_tree(d.group(children))
```

### Character design principles

The house style is **one thick, confident, continuous outline with
rounded corners and oversized features.** Concretely:
- Outline weight carries the drawing: 5–5.5 stroke for body outlines,
  2.5 for whiskers/ears/tails. The thick/thin CONTRAST is the charm.
- Use `d.poly(..., {round=10..15})` for silhouettes, not assembled
  rects — sharp corners read as CAD, rounded corners read as marker.
- Oversize what matters: heads ~27px radius on the 200x400 canvas, big
  shoes, big snout, eyes as fat dots (r≥3.4). Tiny features vanish at
  scene scale.
- Clothing color fills (character JSON `"colors": {"body", "accent"}`,
  available as `char.colors.body`) separate characters from the
  paper-colored set. Heads/hands stay paper.
- Poses are substring-matched: `sitting-smoking` triggers both `sit`
  and `smok` branches. Keep pose logic as branch points in one script,
  not separate scripts per pose.

- Globals available: `WIDTH HEIGHT CX GROUND` (GROUND = HEIGHT-35,
  character-canvas convention), `STYLE_NAME`, `IN_SCENE` (truthy when
  composed into a scene — gate gallery labels on `not IN_SCENE`),
  `params` (from `aĵo`/`[[scenejo: name, key=val]]`), `char`
  (character scripts only). Numeric-looking param values arrive as
  numbers, everything else as strings — test flags numerically
  (`(params.open or 0) > 0`), never by truthiness (`"0"` is truthy,
  and `0` is truthy in Lua too!).
- `d.rough(children)` unions circles/ovals/rects into ONE wobbly
  outline — this is how bodies are drawn (see human.lua). Slow at
  1920x1080; avoid in sets.
- Colors: use `components.colors` (wall, wood, dark, fire, fabric,
  night, paper, brass...) so everything stays in one palette.
- The wobble is applied by the Go renderer; **never** add your own
  randomness (`math.random` breaks the boil — seeds must control
  everything).
- Sets always render BEHIND all characters/props — a set-drawn counter
  can never occlude a character's legs. Stage characters in front of
  furniture (direct-address framing fits the style), or accept the
  overlap.
- `d.text` renders at a fixed small size (gallery labels only) — do
  NOT use it for signage in sets; draw emblems/symbols instead.
- `d.poly` ALWAYS closes the path (last point connects to first) —
  open outlines (a "U", a hook) must be built from `d.line` segments;
  organic tapering shapes (tentacles, tails) need a perpendicular-offset
  OUTLINE polygon, not a no-fill poly-line.
- Preview a set's param variants from the CLI:
  `./akvarelo render sets/street out.png 1920x1080 vespero=1`.

### Components (lua/components.lua)

Scene-scale, all proportional to their (x, y, w, h) box:
`interior_room(w,h,floor_frac)`, `fireplace`, `armchair(x,y,w,h,facing)`,
`bookshelf`, `window_rain`, `standing_lamp(x,y,h)`, `rug`,
`side_table(x,y,w,h)`, `drinking_glass(x,y,h)`, `picture_frame`,
plus older small-canvas ones (window, door, table_prop, chair, building,
tree, cobblestone...).

**Add every new piece of furniture as a component**, then compose sets
from components. Sets = `lua/sets/<name>.lua` (scene-name dashes map to
underscores). Props (animatable overlays) = `lua/props/<name>.lua`.

Concurrency: `lua/components.lua` is shared between authors
working in parallel — append new components immediately before the
final `return components` line and re-read the file before editing if
your edit is rejected. Furniture orientation: chairs/armchairs have a
"facing" argument = the OPEN side where the sitter's legs go; for two
characters facing each other the backrests go on the OUTER sides.

Voice-only speakers are a deliberate device: ANY all-caps speaker that
matches no character JSON becomes a disembodied voice (subtitles, no
body) — use it for RAKONTANTO, offstage authority, crowds.

### Styles (wired end-to-end)

| name | wobble | stroke | use |
|---|---|---|---|
| sketch | 2.5 | 3.5 | default reality |
| reklamo | 0.6 | 5.0 | pitch/advert fantasy mode: too clean, too confident |
| dream | 3.4 | 2.4 | flashbacks, teasers |
| clean | 0.3 | 1.8 | diagrams/tests |

### The boil

Video renders at 12fps, re-seeding the wobble every 2 frames
(`video.go`: renderFPS/boilVariants/boilEvery). That shimmer is what
makes stills feel alive — flames flicker and rain falls "for free"
because they're wobbled lines. Speaking characters bob gently
(`Sub.Speaker` → element).

## Reference pictures → drawings

potrace + mkbitmap are installed; the `/draw` page of `akvarelo serve` has
a reference-image overlay and an auto-trace button (imagemagick
`convert` → `potrace -s`). Use it to bootstrap odd props from photos,
then simplify the traced path into DSL primitives (the style wants few,
confident shapes — a trace is a starting point, not an asset).

## Fraktalo: breaking flatness (the second-pass vocabulary)

A first pass tends to converge on one safe wide shot. These are
the tools for breaking it — use them at a scene's KEY BEAT, sparingly:

1. **Walk cycle — automatic.** Any human character moving horizontally
   (>40px/s) alternates leg phases in the video render; a character
   with script `dog` switches to its running pose. No directive needed —
   entrances/exits/repositions simply look better. (Video only.)
2. **Camera pan**: `[[panoramo: -120 120]]` drifts the stage across
   the scene with an edge-safe zoom (video only). For establishing
   shots and aftermaths. Keep |px| ≤ 150. Sign convention: positive starts the camera LEFT of center, so [120,-120] reads left-to-right; [0,-120] follows a leftward exit.
3. **Insert cards**: a close-up IS a set — draw the moment big as its
   own `lua/sets/` script (face fills frame, a param for the
   expression). A 5-10s insert scene between wide
   scenes is the strongest single flatness-breaker. Inserts may break
   the fourth wall. Scenes have a 5s MINIMUM duration; action lines add 1.5s each and
   produce NO subtitle — ideal silent beats for inserts. That minimum
   also floors silent inserts: a "quick 3s card" is NOT achievable —
   plan multi-card gags as 5s each, or cut a card rather than rush it. PHANTOM-BODY TRAP: any matched speaker in the
   insert scene gets auto-staged OVER your drawing — put inserts on
   RAKONTANTO/action-only beats, or explicitly `[[rolulo:]]` the
   speaker into a composition gap (e.g. ĉe 0.1, small).
4. **Scale-as-depth**: nothing forces everyone to the same size. A
   foreground figure at skalo 2.4 (alto=0.98) with a background figure
   at skalo 0.9 (alto=0.78) creates instant depth.
5. **Prop life**: `[[aĵo]]` re-placement drift + `ekde=nun` +
   `[[malaperas]]` = throws, falls, thefts, deliveries.
6. **Style as event**: one beat in `dream`/`reklamo` mid-scene (via a
   scene split) marks a memory, a daydream or a sales pitch.
7. **Perspective as a drawing**: low-angle (figures tower, ceiling
   visible), bird's-eye (street from above as a map with dot-people),
   through-a-window framing — like inserts, an angle IS a set; draw
   it, don't compute it.
8. **The wobble dial**: `[[tremolo: 5]]` makes a whole scene tremble
   (cold, fear, drink, rage); `[[tremolo: 0.8]]` goes eerily steady
   (shock, lies, dream-logic). It stacks on the current style — put [[stilo:]] BEFORE [[tremolo:]] (tremolo reads the scene style at that moment as its base).
9. **Multipanel comic gag**: lay 2-4 comic-panel cards (a filled paper
   card per panel, drawn in the set) across a set, each with a
   mini-doodle beat — good for a told story, a plan, or a how-it-works.
   The boil animates every panel at once. ORDER MATTERS: draw each
   panel card FIRST, then its doodles — the panel is a filled paper
   card and will occlude anything drawn before it.

Rule of thumb: ONE unexpected device per scene, never the same device
twice in an episode.

## Writing a scene

Everything is namespaced by the fountain filename:
`demo.eo.fountain` → scenes `demo-001.json…` → `akvarelo episode demo` /
`akvarelo video demo` → `output/demo.{json,srt,fountain,pdf,mp4}`.

1. Write `projects/<p>/screenplay/<name>.eo.fountain`: optional
   `[[titolkarto:]]` scenes to open and close, a few scenes with
   staging directives, narration as RAKONTANTO (voice-only).
2. Characters: one JSON per named speaker in `projects/<p>/characters/`
   (filename = id!) with `colors`.
3. Sets and props: reuse `lua/sets/` and `lua/props/`; build new ones
   from components. ALWAYS iterate: render → LOOK at the PNG → fix.
4. `./akvarelo --project=<p> fountain .../<name>.eo.fountain`, then
   `akvarelo frame` 2–3 key moments, LOOK at them, fix staging.

## Pitfalls

1. The `akvarelo` binary is gitignored — **rebuild after Go changes**.
2. Character filename ≠ id → "character not found" placeholders.
3. `d.rough` in a 1920x1080 set = seconds per render (rasterized union).
4. Subtitles longer than ~180 chars overflow 3 lines (wrapped at 60).
5. Lottie text layers (title cards) render in the browser player but
   may not survive Glaxnimate; the MP4 path draws text directly and is
   the source of truth for deliverables.
6. Element canvas is 200x400 (characters) / 400x400 (props): drawings
   that overflow the canvas get clipped only visually in Lottie — keep
   inside.
7. An `[[eniras]]`-staged element is INVISIBLE before its entry time —
   when verifying cameos with `akvarelo frame`, read the element's
   keyframe times from the generated scene JSON and sample after them.
   (Keyframe x/y in scene JSONs are absolute PIXELS at 1920x1080, not
   the fractions you wrote in the directive.)
8. Feminine hat: use feature `hat_lady` (tilted accent-colored oval
   with flower) — `hat` is the dark bowler/top hat.
