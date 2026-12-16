# PIPELINE — how the machine actually works (as built)

Technical handbook for iterating on this project, written for future
sessions (any model) and for humans working without an LLM.
Last verified against the code: 2026-07-06 (builds clean, `go vet` clean).

## One-paragraph summary

`akvarelo` is a single Go binary. It turns **Fountain screenplays** into
**scene JSONs**, scene JSONs into **Lottie animations**, and previews
everything in a browser with live file-watching. Characters are JSON
descriptors rendered by **Lua/Fennel scripts** that return *render
trees* (plain tables); Go walks the tree and emits wobbly hand-drawn
SVG, which is converted to Lottie shapes. Lottie is only an export
format (for Glaxnimate → KDEnlive); the DSL is the source of truth.

## Data flow

```
screenplay/demo.eo.fountain
    │  akvarelo fountain <file>        (fountain.go — minimal parser,
    ▼                                Esperanto headings EN./EKST/…)
scenes/scene-001.json               (Scene struct in main.go: elements,
    │                                keyframes, subtitles)
    │  akvarelo generate <scene.json>  (main.go sceneToLottie)
    │        │
    │        ├── characters/<id>.json   (character.go — body/head/
    │        │        │                  features/poses + "script" field)
    │        │        ▼
    │        │   lua/<script>.lua|.fennel   (runs via luabridge.go;
    │        │        │                      gopher-lua + embedded fennel.lua)
    │        │        ▼
    │        │   render tree (lua/dsl.lua tables)
    │        │        ▼
    │        │   rendertree.go walks tree → wobbly SVG
    │        │   (wobble.go jitter, rough.go outline-union)
    │        │        ▼
    │        │   svg2lottie.go → Lottie shape groups
    │        ▼
    ▼   output/<scene-id>.json      (Lottie 5.7.0)
browser preview (lottie-web CDN player + subtitle overlay)
```

## Commands (all in `main.go`)

```
go build -o akvarelo .                    # REQUIRED after any Go change —
                                       # the binary is gitignored and NOT
                                       # rebuilt automatically
./akvarelo [--project=NAME] fountain <file.fountain>   # screenplay → scene JSONs
./akvarelo [--project=NAME] generate <scene.json>      # scene → Lottie
./akvarelo [--project=NAME] episode <name>             # all scenes → one Lottie + SRT
./akvarelo [--project=NAME] video <name>               # all scenes → MP4 (rsvg-convert+ffmpeg)
                                                    # both synthesize speech FIRST and lay the
                                                    # picture out around it; --no-voices to skip
./akvarelo [--project=NAME] comic <name|scene.json|file.lua> [--per-page=N]  # scenes or a DSL comic → PDF + HTML
                                                    # [--style=NAME] picks a style package (below);
                                                    # --balloon-fill, --caption-fill, --stroke,
                                                    # --stroke-width, --radius, --tail-width,
                                                    # --font-size override one field of the
                                                    # package. One panel per line (long lines
                                                    # split), balloon in a strip above the
                                                    # picture, body + tail as one path (no seam),
                                                    # tail to the speaker's head; voice-only
                                                    # lines become yellow caption boxes.

Comic style packages (comic_style.go, lua/styles/): a style is a
Lua file returning a table — the same Lua the drawings already
speak. Drop a file
in lua/styles/<name>.lua (shared) or <project>/styles/<name>.lua
(project-local, wins over shared) and pick it by name:
  ./akvarelo comic <name> --style=mia
Fields: fill, caption_fill, caption_text, text, stroke (colours,
#rrggbb), stroke_width, radius, tail_width (full width, not half),
font_size, accent (SFX / title colour). Any field may be left out;
missing fields fall back to classic. An unknown --style= is an
error listing what is available. Built in:
  classic — the comic's original: white balloons, #222 outline.
  soft    — same balloon, rounder, thinner, warmer.
  wiggly  — the video renderer's look carried over to the comic:
    paper #fffef0 and ink #1a1a1a, captions styled like baked
    video subtitles (cream text on a dark plate), sketch stroke
    3.5, accent red #d8241c. Video has no balloons, so the
    balloon geometry stays classic.
  A --style= flag on the command line wins over a DSL file's own
  style; --flags override one field of the loaded package.

Comic-elements DSL (lua/comic.lua, comic_dsl.go): a .lua file given
to the comic command returns a comic table built with the
constructors — c.comic{title, style, pages}, c.page{panels},
c.panel{art, balloon, caption, sfx, title},
c.balloon(speaker, text, tail) with tail {x, y} as fractions of
the picture. art is a built-in name (boat, mouse, zombie,
moon, riverbank) or a function() using the
drawing primitives on a 1920x1080 canvas. Long balloon text splits
across panels (3 lines each), as the scene comics do; a panel with
neither balloon nor caption is a silent beat. Demo, a drawn mouse
vs zombies:
  examples/muso-kaj-zombioj.lua
  ./akvarelo comic examples/muso-kaj-zombioj.lua
Images as art: the drawing primitives include image(path, x, y, w,
h), which places a PNG or JPEG in the panel (luabridge.go). The
file is embedded in the SVG as a data URI, so the panel stays
self-contained; the aspect is kept, centred in the w×h box — pass
w/h in the image's own aspect to fill it. The path resolves against
the comic file's directory first, then the working directory
(assets/ lives next to the comic), and a missing file is a clear
error, not a silent empty panel. Use only pictures you have the
rights to. The style in the file (wiggly in the demo) is the
package unless --style= says otherwise.
./akvarelo [--project=NAME] voices <name> [--fit]      # voice track on its own (espeak-ng)
./akvarelo [--project=NAME] frame <scene.json> <t> [out.png]  # one frame → PNG
./akvarelo render <script|sets/X|props/X> [out.png] [WxH] [style]  # any drawing → SVG/PNG
./akvarelo [--project=NAME] all [port]                 # generate all + serve
./akvarelo [--project=NAME] serve [port]               # preview server (default 8080)
./akvarelo [--project=NAME] watch                      # poll every 5s, regen on change
```

Authoring reference (staging directives, components, styles, geometry
conventions, the boil): **`docs/DSL.md`** — read it before drawing or
writing scenes.

`--project=NAME` selects `projects/<name>/`
(each has its own `characters/ scenes/ screenplay/ output/ assets/`).
Without the flag the repo root is used (legacy mode; root
`characters/ scenes/ screenplay/` are now empty — content lives in
`projects/`). `lua/` is always shared across projects.

## Server routes (serve mode)

- `/` — Lottie player, scene list, project switcher (switching is live,
  it just repoints the served directories)
- `/characters` — gallery: every character × pose rendered to SVG
  (gallery.go)
- `/draw` — drawing tool with reference-image overlay and potrace
  auto-trace (draw.go); saves to `assets/drawings/`
- `/changes` — file-watcher change log UI (watch.go, `changes.json`)
- `/api/scenes`, `/api/projects`, `/api/switch-project`, …

Auth: WebAuthn passkeys (auth.go, auth_store.go), credentials in
`.akvarelo-auth.json` (gitignored). First visit registers a passkey
("ensalutŝlosilo"). Deployment: `setup-caddy.sh` patches the Caddyfile
on the server to reverse-proxy `example.com/akvarelo/*` →
`localhost:9090`; the `AKVARELO_BASE_PATH` env var injects the URL prefix
into the served HTML (the `B` JS variable).

## File formats

### Character (`projects/*/characters/*.json`)
```json
{
  "id": "dog",
  "name": "Dog",
  "description": "…",
  "body":  {"height": "short", "build": "slim"},
  "head":  {"shape": "long"},
  "script": "dog",              // lua/<script>.lua or .fennel; default "human"
  "features": [],
  "poses": ["standing", "sitting"]
}
```
The script gets globals (character fields, pose, canvas size — see
luabridge.go) and either calls drawing primitives or, preferably,
returns/passes a render tree via `render_tree(...)`.

### Render tree (`lua/dsl.lua`)
Constructors: `circle oval rect line dot text poly group layers rough`.
`rough(children)` unions shapes into a single wobbly outline (rough.go).
`opts`: `fill`, `stroke`, `stroke_width`, `no_fill`, `no_stroke`, `z`
(sorting inside `layers`). Named positions and a `styles` table
(sketch/clean/watercolor/dream/silhouette) exist in dsl.lua. The
scene-level styles that are actually applied (sketch/reklamo/dream/
clean, wobble + stroke) live in scriptrun.go — see docs/DSL.md.

### Scene (`projects/*/scenes/*.json`)
See the `Scene` struct at the top of main.go: id, title, size, fps,
duration_seconds, background, `elements` (character or asset +
scale + position/opacity keyframes), `subtitles` (time/duration/text —
rendered as an HTML overlay, not baked into the Lottie).

### Voices (`projects/*/voices.json`)
Casting for the speech track: `narrator` (subtitles with no `speaker`),
`default` (fallback), and `speakers` keyed by character ID. Each entry is
an espeak-ng variant name plus speed / pitch / amplitude / word-gap —
the language is always Esperanto, so the full espeak voice is `eo+<voice>`.
`espeak-ng --voices` and `ls /usr/share/espeak-ng-data/voices/!v/` list the
100+ available variants. Created with a default cast on first run; edit to
recast, then re-run `voices` (only changed lines re-synthesize).

Why espeak: it has a **native** Esperanto voice — its own letter-to-phoneme
rules, correct phonemes, correct penultimate stress. It is not the
Polish-transliteration trick, though the two agree on every consonant.
Verify with `espeak-ng -v eo --ipa -q "Ĉu vi ŝatas?"`. What it lacks is
prosody, which a rough, hand-drawn house style can live with, and it costs
nothing to run.

### Speech engines (`voiceengine.go`)
Synthesis is a plug; the caching, layout and muxing never cared how a WAV
was made. `"engine"` in `voices.json` (or `--engine=NAME` on any command,
which wins) picks one:

| engine | what it does |
|---|---|
| `espeak` | the default, described above. 22050 Hz, instant, deterministic |
| `command` | hands each line to an external program — a neural TTS behind a script |

The `command` engine knows nothing about any particular model. Trying a
different one is a `"command"` line in `voices.json` plus a script that
writes a WAV; no Go changes. It runs **one long-lived worker**, not a
process per line, because a neural model spends tens of seconds loading
weights. The worker starts only when a line is actually missing from the
cache, so a fully cached run never loads a model at all.

Protocol — one JSON request per line on stdin, one JSON reply per line on
stdout, everything chatty on stderr:

```json
{"text":"…","out":"…/line.wav","voice":"","instruct":"male, elderly, low pitch",
 "ref":"","ref_text":"","speed":1.11,"sample_rate":24000}
→ {"ok":true}    or    {"ok":false,"error":"…"}
```

The script must write mono 16-bit PCM at the requested `sample_rate`: lines
are spliced with the ffmpeg concat demuxer, which refuses to join clips whose
format differs. Silence padding and the final track follow the engine's rate.
`speed` is the cast's espeak words-per-minute re-expressed as a factor
(160 wpm = 1.0), so per-character pacing carries across engines. Relative
paths in `"command"` are relative to where you run `akvarelo` (the repo root);
`ref` clips resolve against the project dir.

**OmniVoice** (`tools/tts/omnivoice_worker.py`) is the first such script —
a 600+ language zero-shot model that covers `eo`, unlike Piper (no `eo`
voice exists) or Meta's MMS (no `epo` checkpoint). Two ways to cast a
character, both fields on a `voices.json` speaker entry:

- `instruct` — describe the voice: `male`/`female`, `child`…`elderly`,
  `very low`…`very high pitch`, `whisper`. No audio needed. But OmniVoice
  trains voice *design* on Chinese and English only, so on Esperanto it is a
  suggestion — a character can drift between lines.
- `ref` + `ref_text` — clone from a reference clip. Stable, and the only way
  to cast a *specific* voice. The reference may be in any language.

The default cast carries `instruct` values mapped from its espeak settings. The
model is CC-BY-NC (its code is Apache 2.0) — fine for trying, a licensing
question before shipping.

Setup is out-of-tree, since it is a ~2 GB model and a torch install:
```bash
python3 -m venv ~/.venvs/tts
~/.venvs/tts/bin/pip install torch torchaudio --index-url https://download.pytorch.org/whl/cpu
~/.venvs/tts/bin/pip install omnivoice soundfile
./akvarelo --project=demo --out=provo --engine=command voices demo
```
A `"command"` entry in a project's `voices.json` that names that venv path
must be adjusted for another machine.

Cache keys are namespaced by engine, so espeak and neural lines coexist in
`audio/lines/` and switching back and forth costs nothing.

The key covers `engine_name` and the cast fields — **not** the script's own
arguments, which Go never sees. So raising `--steps` (quality) or moving to
`--device cuda:0` will *not* re-synthesize anything already cached, and an
episode rendered before the change would keep its old lines while later
episodes got new ones. When you change something that should change the
sound, bump `"engine_name"` (`omnivoice` → `omnivoice-s32`) to start a fresh
namespace; the old lines stay on disk and remain reachable by changing it back.

**Throughput.** A neural engine is slow enough that it is worth attacking from
both sides, set in `voices.json`:

- `"workers"` — how many worker processes run at once. Each holds its own copy
  of the model, so this trades memory for throughput; it pays off because one
  stream leaves most of a multi-core machine idle.
- `"batch"` — how many lines go into one request. The script may synthesize
  them in one call; larger matmuls keep the CPU busier than one line at a time.

`buildVoicePlan` collects every uncached line of the episode *before* laying
anything out and offers the lot to a `BatchEngine` in one go — that pre-pass is
what makes both possible. It only fills the cache; the layout pass that follows
is unchanged and still walks the episode line by line, so timing does not
depend on it having run. Round-robin, not contiguous chunks: line lengths vary
enough that a worker handed all the narrator's paragraphs would still be going
long after one handed short replies had finished.

### Speaker IDs and timing

Speaker IDs are normalized before lookup: the fountain parser emits
scene-numbered variants (`ana7`, `bob6`, `dog5`) for the same
character, and trailing digits are stripped so each character keeps one
voice.

**Audio is the timing authority, and the render measures it first.**
Scene JSONs carry *authored* subtitle durations — someone's estimate.
Synthesized speech has a real one, and the estimates tend to run short —
on a long project fitting can add minutes.

`episode` and `video` therefore synthesize the speech **before** laying
anything out, and build the Lottie, the SRT and the frames around the
result — one pass, no separate fitting step, and **nothing in
`projects/*/scenes/` is modified**. The adjustment is computed in memory
every run, so it is always current and cannot go stale against the
screenplay.

Two rules make the layout musical rather than merely correct:

- A line occupies exactly as long as it takes to say.
- The pause *between* lines is preserved from the authored timing. Beats
  are pacing — the silence before a punchline is deliberate — so slots
  stretch while gaps stay put. Deriving the gap from the running cursor
  instead would silently swallow every pause after the first overrun.

When a scene stretches, element keyframes are rescaled by the same factor;
otherwise the animation would finish early and hold on its last pose
(`elementAt` clamps to the final keyframe). `fade_in`/`fade_out` and `pan`
derive from `duration_seconds` and follow on their own.

`--no-voices` (aliases `--voiceless`, `--sen-voĉoj`, `--sen-vocxoj`) renders
silent on the authored timings, as does a missing espeak-ng.

`voices <name>` still exists to build the track on its own. `--fit` writes
the fitted timings into the scene JSONs — unnecessary for rendering, useful
when the scene files themselves are the handoff (e.g. into Glaxnimate).
It is idempotent.

## Known gaps / where the design is ahead of the code

1. **The Fennel scene DSL is designed, not implemented.**
   `design/final-dsl.md` (synthesized from a Haiku/Sonnet debate, see
   the other files in `design/`) describes s-expression scenes with
   components, named positions, poses, emotions and a style resolver.
   What exists today: JSON scenes (now with sets/styles/props/staging
   directives — see docs/DSL.md) + the render-tree DSL for *drawing*.
   The Fennel compiler is already embedded (luabridge.go), so the path
   is open.
2. **SVG→Lottie fidelity.** svg2lottie.go handles the wobbly paths but
   the conversion is approximate; the MP4 renderer (video.go) draws
   directly from the render trees and is the deliverable path. Lottie
   remains for the browser player and Glaxnimate/KDEnlive editing.
3. **Characters c01–c22** in `projects/test/characters/` are not
   characters: they are preview stubs so the 22 drawing challenges
   (`lua/challenges/`, from `design/challenges.md`) show up in the
   gallery.
4. **No audio.** The MP4 is silent and (by design) has NO burned
   subtitles — dialogue lives in the `.srt` next to it, so a dub can
   replace the subs entirely. `--subtekstoj` burns them for previews.
   Voice recording and foley are the next production layer; KDEnlive
   marries video + audio + SRT.
5. **Movement is minimal by design** — pose changes are hard cuts and
   the boil carries the life. The only automatic motion is the
   video-only walk cycle for horizontally moving characters (see
   docs/DSL.md, "Fraktalo").

## Iterating WITHOUT an LLM (the human loop)

1. `go build -o akvarelo . && ./akvarelo --project=demo all 9090`
2. In a second terminal: `./akvarelo --project=demo watch`
3. Edit any `.fountain`, character JSON, or Lua script → the watcher
   regenerates, `/changes` shows what happened, reload the player.
4. Draw new props at `/draw` with a photo as overlay; potrace turns it
   into a path; save to assets.
5. Export: open `output/*.json` in Glaxnimate, then KDEnlive.

The tight loop is: **edit Lua challenge file → gallery reload**. That is
the intended way to grow the component library (`lua/components.lua`) —
every recurring piece of furniture or scenery a project needs (a stand,
a pot, a booth) should become a component there.

## Iterating WITH an LLM (what to tell it)

Point it at this file and `docs/DSL.md`. The productive tasks are
closed-loop and verifiable: write a Lua challenge and check the SVG,
extend components.lua, write a fountain scene and regenerate, implement
one of the gaps above.

## Explainer additions (camera, native shapes, spoken forms)

Added while making an IPv6 explainer with this pipeline. None of it is
specific to that film or to English; any project can use all of it.

### Camera (`explain.go`)

`Scene.Camera` is a list of `{time, x, y, zoom, ease}` keyframes. `x,y` is the
scene-space point held in the centre of frame. It supersedes `Pan`, which was
a single horizontal drift with an automatic compensating zoom; when a scene
has a `Camera`, `Pan` is ignored.

Zoom interpolates **geometrically**. A linear ramp from 1× to 64× spends
almost all its time in the last few multiples and arrives as a lurch;
interpolating the logarithm makes the apparent rate constant, which is what
flying in is supposed to feel like.

Screenplay:

```
[[camera: 730 540 8.5 for 3.0]]      # look at 730,540 at 8.5×, over 3s
[[camera: 960 540 1 for 2 ease=linear]]
```

Named easings on keyframes: `smooth` (default, the smoothstep this always
used), `linear`, `in`, `out`. `linear` matters for a continuous zoom — easing
at every keyframe makes the move stutter at points the viewer is not supposed
to notice.

### Richer keyframes

`Keyframe` gained `scale`, `rotate`, `reveal` and `ease`. `scale` and
`reveal` are pointers, because zero is meaningful for both: a keyframe that
does not mention them inherits rather than snapping the element to nothing.
`scale` multiplies `Element.Scale`, so existing scenes are unaffected.

`reveal` (0..1) wipes an element in — the stand-in for Manim's `Create()`.
It is a clip wipe rather than a pen following the outline, which works on any
SVG (text, a cached character render, a wobbled path) without knowing path
lengths, and at speed the difference is not visible.

### Native diagram elements

An element with `shape` or `text` set is drawn by Go straight into the frame
in scene coordinates, skipping the Lua pipeline entirely (`prerenderScene`
skips them; there is nothing to pre-render). A character needs a canvas and a
pose; a diagram needs exact geometry.

Shapes: `rect line arrow bracket grid`, drawn with the same wobbler the
characters use, so a diagram looks hand-drawn like everything else. Stroke
width is divided by the current camera zoom, so lines keep their apparent
weight however far in the camera flies.

```
[[shape: outer rect 60 120 1800 840 width=6]]
[[shape: cells grid 360 200 1200 760 16 16 width=2 color=#3a6ea5]]
[[label: cap "2001:db8::/32" 960 90 size=44 mono]]
[[draw: outer for 1.0]]
[[move: cap to 400 90 for 0.8]]
[[grow: cap to 1.4 for 0.5]]
```

Options anywhere in a directive: `color= fill= width= size= anchor= ease=`
and the bare flag `mono`. `\n` in a label is a line break. Every directive
name has an Esperanto form too (`kamerao formo etikedo desegnu movu
grandigu`).

### Narrator lines

A speaker named `NARRATOR` / `RAKONTANTO` / `VOĈO` places nobody on the
stage: the subtitle is left unattributed, which is what routes it to the
narrator voice. Action lines still only advance time, as before.

### Written vs spoken (`{written|spoken}`)

Notation is unreadable aloud. espeak says "ipv six" for `IPv6`, "aaaa" for
`AAAA`, and turns `2001:db8::/32` into "colonslash". But the viewer has to
see the notation, because the notation is the subject.

```
Every link gets a {/64|slash sixty-four}.
```

The subtitle reads `/64`; the speech engine is given "sixty-four".

Punctuation names go in the written half only. "slash sixty-four" and
"two thousand colon colon slash three" are how notation is transcribed, not
how anyone says it aloud; a reader watching `2001:db8::/32` on screen does
not need the colons read out, because the screen already has them. The
written half carries the precision and the spoken half only has to be
sayable, so the two diverge on purpose:

| on screen | spoken |
|---|---|
| `/64` | sixty-four |
| `2000::/3` | two triple oh |
| `fe80::/10` | F E eight zero |
| `fd00::/8` | F D double oh |
| `IPv6` | I P v six |
| `MAC address` | Mac address |
| `VLAN` | Veelan |

Address digits are hexadecimal, so they are read as digits and never as a
decimal number: `2000::/3` is "two triple oh", not "two thousand", and
`fe80::/10` is "F E eight zero", not "F E eighty". Prefix *lengths* after the
slash are ordinary decimal numbers and are read as such.

Check a new one with `espeak-ng -v en-us --ipa -q "<text>"` before trusting
it: Piper phonemises through espeak, so that output is what the voice will
actually say. `IPv6` comes out as a single mangled token, and there is no way
to hear that from reading the script.
`Sub.Say` holds the spoken form when it differs; `Sub.Spoken()` is what
synthesis uses. Useful well beyond notation — any abbreviation, number or
name the engine mispronounces.

### Voice language

`voices.json` gained `lang` (project-wide) and `VoiceSpec.lang`
(per-speaker), defaulting to `eo`. The espeak voice is now
`<lang>+<variant>` rather than a hardcoded `eo+<variant>`.

Cache keys append the language **only when it is not Esperanto**, so an
existing Esperanto `audio/lines/` cache is byte-identical and untouched; a
project in another language gets its own namespace, which it must, or it
would be served Esperanto audio.

### Looks: a second visual identity

`[[look: tech]]` sets a whole identity at once — dark background, exact
geometry, a dot backdrop, Noto Sans and Source Code Pro, and a named palette.
`[[look: paper]]` returns to the default cream-and-wobble.

The palette is the part worth copying. `[[palette: name=#hex ...]]` (or the
names a look installs) lets a screenplay say `color=prefix` instead of
repeating a hex code forty times, which means the whole piece can be
recoloured from one line. It also makes the colours carry an argument: in the
IPv6 explainer everything structural is `prefix` and everything belonging to
the viewer is `host`, consistently, so the eye learns the distinction before
the narration states it.

Installed by `tech`: `ink muted faint prefix host alert good surface`.

Individual knobs, if a look is too much: `[[wobble: 0]]`, `[[radius: 6]]`,
`[[font: Noto Sans | Source Code Pro]]`, `[[backdrop: dots #27303f]]`.

Labels take `weight=` and `tracking=` — a tracked-out small caps header is
most of what makes a diagram look typeset rather than lettered.

**Cost.** A `dots` backdrop is around five hundred circles re-rasterized every
frame, and it roughly halves render throughput. A `<pattern>` fill would be
the cheap version if this starts to hurt.

### Ambient bed

`voices.json` gained `bed` (a file, relative to the project), `bed_gain_db`
(negative, -24 is a reasonable start) and `bed_duck`.

With ducking the bed is sidechained to the narration, so it steps back
whenever anyone is talking and returns in the gaps. That is the difference
between a bed you stop noticing and one you have to turn off: a constant pad
quiet enough never to intrude is also too quiet to do anything, while a
ducked one can sit high enough to be felt.

`tools/make-bed.sh` generates one from nothing — a stack of open fifths, each
breathing on its own slow cycle, every frequency and drift period chosen so
the file loops without a click. Useful when a piece needs room tone and
nobody wants a licensing conversation.

### A second speech engine: Piper

`tools/tts/piper_worker.py` speaks the same protocol as the OmniVoice worker
and is chosen the same way, by a `command` line in voices.json:

```json
"command": ["python3",
            "tools/tts/piper_worker.py", "--voice", "en_GB-alan-medium"],
"sample_rate": 22050
```

Voices live in `tools/tts/piper-voices/`; fetch one with
`python -m piper.download_voices en_GB-alan-medium`. `voice` on a speaker
entry picks a different model per character.

**Why two engines.** OmniVoice covers 600+ languages including Esperanto,
which makes it the choice for an Esperanto project. But on a CPU it can
synthesize at roughly three hundred times slower than real time — a
four-word line took over ten minutes, so an episode is not a thing you can
render at all without a GPU. Piper has no Esperanto voice; for a project in a
language it does have, it did a 57-line, eight-minute track in 2m08s. Pick
the engine by what the project is in, not by which is better.

Piper's `length_scale` is the reciprocal of akvarelo's speed factor, so the
worker divides rather than multiplies; and it refuses to write a clip whose
sample rate differs from the project's, because the concat demuxer would fail
three steps later with a much less obvious message.

## Cinema & mixed-media pipeline additions

Built to elevate `akvarelo` from single-look cartoons/slides to mixed-media short
films and high-craft explainers, while keeping existing projects
backwards-compatible.

### 12 built-in looks (`looks.go`)

Run `./akvarelo looks` to list all presets, or `./akvarelo looks --preview sheet.png`
to render a 4×3 visual specimen sheet:

`paper` (`filmo`), `tech`, `cinema` (`handoff`, `scifi`), `terminal` (`crt`),
`noir`, `editorial` (`magazine`), `blueprint` (`cyanotype`), `risograph`
(`riso`), `chalkboard` (`chalk`), `synthwave` (`outrun`), `storybook`
(`gouache`), `swiss` (`bauhaus`).

Every look installs a shared semantic palette (`ink`, `muted`, `faint`,
`accent`, `accent2`, `good`, `warn`, `alert`, `surface`), fonts, wobble,
corner radius, gradient/backdrop texture, vignette, optional letterbox, and
default render FPS (24fps for smooth motion-graphics looks; 12fps for
hand-drawn boil looks). Putting `[[look: ...]]` or `[[dataPath: ...]]` before
the first scene heading sets a file-wide default for every scene in the script.

### Hybrid artwork & Accolade storyboards (`cinema.go`)

- `[[image: id "path.png" x y w h fit=cover|contain radius=8 opacity=0.9 kenburns]]`
  composites raster artwork (PNG/JPG/WebP) directly into the SVG stage with
  camera motion, scaling, rotation, reveal wipes, and filters.
- Native **Accolade Storyboard** support: `[[dataPath: folder]]` and
  `[[board: shot.png, duration: 5.50]]` (or `[[board: shot.png | 5.5s]]`) place
  full-frame timed storyboard plates behind foreground overlays with gentle Ken
  Burns drift so Accolade storyboards render directly into animatics.

### Richer primitives, HUD layer, filters, & choreography (`explain.go`, `explainscript.go`)

- **New shapes:** `circle`, `ellipse`, `ring` (arc sweep driven by `reveal`),
  `pill`/`badge`, `curve`, `curvearrow`, `bar` (progress fill driven by
  `reveal`), `panel` (window/terminal frame with header bar and `title=`).
- **New styling & flags:** `fixed` (screen-pinned HUD layer immune to camera
  zoom/pan), `dashed` / `dash=10,6`, `shadow`, `glow`, `typewriter`
  (character-by-character label reveal with cursor), `bg=#hex pad=14`
  (rounded background plate behind labels).
- **Surface & post-FX directives:** `[[gradient: radial #a #b]]`,
  `[[vignette: 0.45]]`, `[[letterbox: 2.39]]` (`on`/`off`), `[[fps: 24]]`,
  `[[backdrop: dots|grid|blueprint|scanlines|halftone|grain|synthgrid #col]]`
  (rendered via fast SVG `<pattern>` definitions).
- **Parallel choreography & transitions:** `async` / `kune` flag on `draw`,
  `move`, `grow`, `fade`, `hide`, `rotate`, and `camera` starts the animation
  without advancing the timeline cursor; new easings `cubic`, `out-cubic`,
  `in-cubic`, `back`, `elastic`; `[[transition: crossfade 0.7]]` blends
  consecutive scenes picture-to-picture without drifting audio timestamps.

### Procedural SFX, voice filters, & multi-track mastering (`sfx.go`, `video.go`)

- `[[sfx: chime vol=-6]]` (or `[[sono: ...]]`) schedules either one of 12
  built-in pure-Go synthesized stereo WAV presets (`click`, `tick`, `pop`,
  `chime`, `ping`, `whoosh`, `thud`, `drop`, `klaxon`, `snap`, `shimmer`,
  `riser`) or any external audio file, automatically rescaled alongside camera
  keyframes when speech stretches/trims a scene.
- `VoiceSpec.Filter` in `voices.json` applies named presets (`radio`, `phone`,
  `reverb`, `warm`, `bright`) or raw ffmpeg `-af` chains per character.
- `video` mixes voices + timed SFX + ducked ambient bed (and works for
  SFX/bed-only films without narration), with content-hash frame deduplication
  cutting `rsvg-convert` work by 60–85% on held beats.

