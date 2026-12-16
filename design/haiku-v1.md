# Akvarelo-DSL v1: Simple Scene Description Language

## Philosophy
A scene is just a picture. A picture has a background, characters, props, and a camera. Non-programmers should be able to sketch a scene using plain English-ish words, not brackets and syntax. Think: a child describing what they drew.

## Core Syntax

### Structure: Indentation-based, YAML-friendly
```
scene "Room where Bob waits"
  background: "warm room"
  camera: wide

  character bob
    at: center-left
    pose: sitting

  prop chair
    at: center-left
    behind: bob

  timing: 3s
```

**Why indentation?**
- Natural, like outlining
- No parentheses or brackets needed
- Easy to sketch by hand then type

---

## Element: Scene Heading

```
scene "Title or location description"
```

The title can be anything. It's documentation. Think: "ACT I, INT. ROOM - DAY".

---

## Element: Background

Describe what the scene looks like. Dead simple.

```
background: "warm room"
```

Or with visual hints for the Go renderer:
```
background "dark street corner"
  color: charcoal       -- hint to renderer
  texture: cobblestone  -- hint: rough, detailed
```

If nothing specified, default = white (like paper).

**Why a string first?** Because humans describe rooms in words. "a castle on a hill" is the instruction. The renderer (or an artist) decides how to draw it.

---

## Element: Character

A character is a stick figure with a pose.

```
character bob
  at: center-left
  pose: sitting
  emotion: thoughtful
  scale: 1.0
```

**Position options:**
- `center`, `left`, `right`, `top`, `bottom`
- `center-left`, `top-right` (compound positions)
- `50% 30%` (x y percentages of canvas)
- `200 150` (pixel coordinates — for fine control)

**Poses:** Predefined, like a puppet master's list:
- `standing`, `sitting`, `lying`, `crouching`, `reaching`, `waving`
- `head-down`, `head-up`, `looking-left`, `looking-right`
- Combine them: `sitting head-down` = contemplative person on chair

**Emotion:** Visual hint (bigger eyes, angle of mouth):
- `happy`, `sad`, `angry`, `confused`, `thoughtful`

**Scale:** Relative size (1.0 = normal, 0.7 = smaller, 1.3 = bigger).

---

## Element: Prop

Objects in the scene.

```
prop chair
  at: center-left
  behind: bob
  scale: 0.9
```

Or minimal:
```
prop lamp
  at: top-right
```

**Common props:** Implied from name.
- `chair`, `table`, `lamp`, `window`, `door`, `cigarette`, `cup`, `book`
- The renderer has a library; if not found, it's drawn as a rectangle.

**Position and ordering:**
- `at:` places it on the canvas
- `behind: character-name` puts it in the background (z-depth)
- `in-front-of: character-name` puts it in the foreground

---

## Element: Camera / Framing

How we see the scene.

```
camera: wide        -- full scene, all characters visible
```

Options:
- `wide` — pull back, see everything
- `medium` — focus on one area
- `close` — zoom on one character's face
- `overhead` — bird's-eye view
- `low` — looking up (dramatic)
- `pan-left`, `pan-right` — over time

Or explicit:
```
camera
  type: wide
  focus: bob     -- keep this character in frame center
  angle: 15deg      -- tilt (visual style)
```

---

## Element: Timing

How long this scene lasts, or animation within it.

```
timing: 3s         -- scene duration
```

Or with motion:
```
timing: 3s
  fade-in: 0.5s
  fade-out: 0.5s
```

Motion examples:
```
character bob
  at: center-left
  pose: sitting
  move:
    from: center-left
    to: center-right
    duration: 2s
    ease: slow-in
```

Easing options:
- `linear`, `slow-in`, `slow-out`, `slow-in-out`, `bounce`

---

## Complete Example: A Warm Room

```
scene "INT. BOB'S ROOM - DAY"

  background: "warm, dimly lit room with wooden furniture"
    color: warm-beige
    texture: rough

  camera: medium

  prop lamp
    at: top-right
    glow: yes

  prop chair
    at: center-left
    scale: 0.9

  character bob
    at: center-left
    pose: sitting head-down
    emotion: thoughtful
    scale: 1.0

  prop cigarette
    at: bob-hand      -- special: relative to character
    in-front-of: bob

  prop table
    at: center
    scale: 1.1
    behind: bob

  prop window
    at: right
    glow: subtle

  timing: 5s
    fade-in: 0.3s
```

---

## Another Example: Street Scene

```
scene "EXT. OLD TOWN STREET - EVENING"

  background: "cobblestone street, castle in distance"
    color: grey-blue
    texture: cobblestone

  camera: wide

  character bob
    at: left 30%
    pose: standing
    emotion: cautious
    scale: 0.8

  character ana
    at: right 30%
    pose: standing looking-left
    emotion: cheerful
    scale: 0.8

  prop lamp-post
    at: center-right
    scale: 1.2

  timing: 4s
    fade-in: 0.2s
    pan: "left to right" 2s
```

---

## Why This Works for Non-Programmers

1. **No brackets or braces** — indentation is visual, intuitive
2. **Plain words for everything** — `sitting`, `happy`, `left`, not `pose: 3` or `emotion_enum::sad`
3. **Optional details** — minimal scenes work; add `color` and `texture` when you care
4. **Position is human** — "center-left" beats `(350, 200)`
5. **Props are named** — `prop chair` not `poly(100,200, 150,200, ...)`
6. **Combines easily** — stick multiple properties together without syntax
7. **Comment-ready** — humans can add notes:

```
character bob
  at: center-left
  pose: sitting        -- he's been waiting, tired
  emotion: thoughtful
```

---

## Rendering Path

1. **Parser** (Fennel or Lua): reads the DSL into a table
2. **Renderer** (Go engine):
   - Looks up character templates (for "sitting", "standing" etc)
   - Looks up prop templates (for "chair", "lamp" etc)
   - Interprets background hints
   - Calls primitive functions: `line()`, `circle()`, `rect()`, `poly()`, etc.
3. **Output**: SVG for preview, compile to Lottie for video

---

## Implementation Notes

- **Vocabulary is fixed but extensible**: new poses, emotions, props added as templates in Go
- **Relative positioning** (`bob-hand`, `behind: character`) compiled to absolute pixel coords at render time
- **Easing and timing** delegates to animation engine (Lottie, etc.)
- **Color and texture hints** are optional; renderer has defaults for mood

---

## Future: Shorthand for Common Scenes

For even faster sketching, add presets:

```
scene:bedroom(bob, sitting, thoughtful)
  prop: lamp, book
  timing: 3s
```

But keep the full version above as the canonical form.
