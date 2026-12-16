# Akvarelo-DSL v2: Fennel Edition — S-Expressions with Heart

## Critique of v1

**What Worked:**
- Human-friendly vocabulary (no magic numbers, plain words like `sitting`, `thoughtful`)
- Sensible defaults (white background, normal scale)
- Layering model (behind/in-front-of) is natural
- Prop library concept handles the "warm room" → drawing bridge

**What Missed:**
1. **YAML assumed a Python/Go parser.** Fennel is Lisp; we get S-expressions for free. Fighting that is a waste.
2. **Indentation is fragile.** Lisp's parentheses are actually cleaner once you stop fighting them.
3. **"warm room" is still vague.** A string hint requires human interpretation. Need to think about what actually gets drawn.
4. **No macro power.** Fennel shines at DSLs via macros; v1 doesn't use that at all.
5. **Extensibility was handwavy.** "Add presets" — but how? Fennel lets us define custom functions naturally.

---

## v2 Design: Lisp That Reads Like Poetry

### Core Idea
Keep the same vocabulary and simplicity, but let Fennel's S-expression syntax do the heavy lifting. Use macros to hide parentheses and make common patterns feel natural. Think: define a character once, use it everywhere; define a room mood once, apply it globally.

---

## Basic Syntax

```fennel
(scene "INT. BOB'S ROOM - DAY"
  (background "warm room" {:color :warm-beige :texture :rough})
  (camera :medium)

  (character bob
    {:at :center-left :pose :sitting :emotion :thoughtful})

  (prop chair {:at :center-left :behind bob})

  (timing 5s {:fade-in 0.3s :fade-out 0.5s}))
```

**Observations:**
- `(scene ...)` is visually similar to `scene:` in YAML but more honest about nesting.
- Named items like `character bob` use the symbol directly; no string quotes unless describing something.
- Maps `{...}` replace indentation; they're lightweight in Fennel.
- Duration is a unit (`:5s`), not a string.
- Symbols (`:center-left`, `:sitting`) avoid magic strings.

---

## Element Breakdown with Fennel Idioms

### Scene Heading
```fennel
(scene "Title"
  ;; content
  )
```

Simple, clear.

---

### Background: String Hint + Asset Library

v1's problem: "warm room" is poetic but doesn't draw itself.

**Solution: Background library as Fennel functions.**

```fennel
(background "warm room" {:color :warm-beige :texture :rough})
```

But the *rendering* part works like this:

```fennel
;; In the renderer (Fennel or Lua that calls Go):

(def backgrounds
  {:warm-room
   {:color [200 180 160]           ;; RGB hint for fallback
    :elements [{:type :rect :w 100% :h 100% :fill :warm-beige}
               {:type :poly :points [[0 0] [100 100]] :fill :wood-texture}]}})

(defn render-background [hint]
  (if-let [asset (. backgrounds (-> hint string.lower keyword))]
    ;; Use library preset: actual SVG/drawing calls
    (render-drawing preset)
    ;; Fallback: use color hint or default white
    (let [fallback-color (or (: bg-hint :color) [255 255 255])]
      (rect {:w 100% :h 100% :fill fallback-color}))))
```

**Key insight:** The renderer maps string hints to *predefined SVG/drawing templates*. "warm room" → a set of drawing primitives. We build a library of moods/environments, each with concrete visuals.

---

### Character

```fennel
(character alice
  {:at :center-left
   :pose :sitting
   :emotion :thoughtful
   :scale 1.0})
```

Or using a macro for brevity:

```fennel
(char alice :center-left :sitting :thoughtful)
```

That macro expands to the full form. Fennel's `defmacro` makes this easy:

```fennel
(defmacro char [name at pose emotion]
  `(character ~name {:at ~at :pose ~pose :emotion ~emotion}))
```

**Positions:** Same human-friendly vocabulary:
- `:center`, `:left`, `:right`
- `:center-left`, `:top-right`
- `[50% 30%]` (as Fennel vector)
- `[200 150]` (pixels)

**Poses, emotions, scale:** Same as v1 (fixed vocabulary, lookup tables in Go).

---

### Prop

```fennel
(prop chair {:at :center-left :behind alice})
```

Or minimal shorthand:

```fennel
(prop chair)  ;; defaults to :bottom-center, normal scale
```

**Relative positioning:** Same as v1.
- `:behind alice`
- `:in-front-of alice`
- `:at alice-hand` (special marker for character body parts)

---

### Camera

```fennel
(camera :wide)

;; Or explicit:
(camera :medium {:focus alice :angle 15deg})
```

Options: `:wide`, `:medium`, `:close`, `:overhead`, `:low`.

Angles in degrees; Fennel supports unit literals.

---

### Timing

```fennel
(timing 5s {:fade-in 0.3s :fade-out 0.5s})

;; Or motion:
(character alice
  {:at :center-left
   :pose :standing
   :move [{:from :center-left :to :center-right :duration 2s :ease :slow-in}]})
```

---

## The Macro Advantage: Reusable Patterns

One of Fennel's superpowers: define custom syntax for your DSL.

### Define a "room" once:

```fennel
(defmacro room [name mood]
  `(do
     (background ~name {:mood ~mood})
     (camera :medium)))

(scene "INT. STUDY"
  (room "A quiet study" :somber)
  (character bob {:at :center :pose :thinking}))
```

### Define character archetypes:

```fennel
(defmacro peasant [name at]
  `(character ~name
     {:at ~at
      :pose :standing
      :emotion :humble
      :scale 0.8
      :clothing :rags}))

(peasant giorgio :left)
(peasant lucia :right)
```

### Quick scenes:

```fennel
(defmacro interior [title mood & content]
  `(scene ~title
     (room ~title ~mood)
     ~@content))

(interior "INT. TAVERN - NIGHT" :crowded
  (character bob :center :standing)
  (character ana :right :sitting))
```

These macros are defined once in a library, then users write clean, minimal code.

---

## Complete Example: A Warm Room (Fennel)

```fennel
(scene "INT. BOB'S ROOM - DAY"
  (background "warm room" {:color :warm-beige :texture :rough})
  (camera :medium)

  (prop lamp {:at :top-right :glow true})
  (prop chair {:at :center-left :scale 0.9})

  (character bob
    {:at :center-left
     :pose :sitting
     :head :down
     :emotion :thoughtful
     :scale 1.0})

  (prop cigarette
    {:at :bob-hand :in-front-of bob})

  (prop table
    {:at :center :scale 1.1 :behind bob})

  (prop window
    {:at :right :glow :subtle})

  (timing 5s {:fade-in 0.3s}))
```

Compare v1:
```yaml
scene "INT. BOB'S ROOM - DAY"
  background: "warm, dimly lit room with wooden furniture"
  camera: medium
  prop lamp
    at: top-right
    glow: yes
  # ... etc
```

**Verdict:** The Fennel version is *slightly* more parentheses, but:
1. Unambiguous nesting (no indentation errors)
2. Can compose with macros
3. Plays nicely with Lua/Go interop
4. Easy to extend with Fennel functions

---

## Bridge: "Warm Room" → Drawing Calls

Here's the concrete answer to v1's fuzziness.

### Step 1: Asset Library (Fennel or Lua data)

```fennel
(def scene-assets
  {:backgrounds
   {:warm-room
    {:fallback-color [200 180 160]
     :drawing-fn (fn []
       (let [ctx (canvas:get-context)]
         (ctx:fill-rect {:x 0 :y 0 :w 800 :h 600 :fill "#C8B4A0"})
         (ctx:path [{:x 0 :y 550} {:x 800 :y 500}]
                   {:stroke "#8B7355" :width 4})))}}})
```

### Step 2: Renderer interprets the background hint

```fennel
(defn render-scene [scene-data]
  (let [bg-hint (: scene-data :background)]
    ;; Lookup or fallback
    (if-let [asset (. scene-assets :backgrounds (-> bg-hint keyword))]
      ((asset :drawing-fn))
      ;; Fallback: solid color
      (let [fallback-color (or (: bg-hint :color) [255 255 255])]
        (fill-rect {:w 100% :h 100% :fill fallback-color})))))
```

### Step 3: Props and characters are rendered on top

Same rendering order as v1: background, then props (sorted by z-depth), then characters.

---

## Why This Works Better than v1

1. **Fennel's power:** Macros, functions, and immutable data structures let us define reusable patterns.
2. **No indentation fragility:** Parentheses are explicit; whitespace doesn't matter.
3. **Concrete drawing bridge:** "warm room" maps to a function that actually draws. We build a library of moods.
4. **Extensible vocabulary:** Users can define new macros and functions without parser changes.
5. **Minimal still minimal:** Shorthand macros let common cases stay short:
   ```fennel
   (char bob :center-left :sitting :thoughtful)
   ```

---

## Implementation Notes

### Parser
- Use Fennel's built-in reader to parse S-expressions (no custom parser needed\!)
- Eval or compile the scene file to Lua tables
- Return the scene graph as nested Lua/Fennel data

### Validator
- After parsing, walk the AST and check:
  - All character names referenced in `:behind`, `:in-front-of`, etc. exist
  - Positions are valid keywords or vectors
  - Durations parse as numbers (`:5s` → 5.0)
  - Emotion/pose/camera values are in the allowed vocabulary

### Renderer (Go + Lua/Fennel bridge)
- Scene-assets library (backgrounds, character templates, props) is Fennel/Lua data
- Call Lua functions from Go to render primitives
- Compose SVG or call Cairo/Skia for raster output

### Macro Library (Fennel)
```fennel
;; scene.fnl - standard library

(defmacro char [name at pose emotion]
  `(character ~name {:at ~at :pose ~pose :emotion ~emotion}))

(defmacro room [name mood]
  `(do
     (background ~name {:mood ~mood})
     (camera :medium)))

(defmacro interior [title mood & content]
  `(scene ~title
     (room ~title ~mood)
     ~@content))
```

Users import and use these:
```fennel
(require :scene)

(interior "INT. TAVERN" :crowded
  (char alice :left :standing :cheerful)
  (char bob :right :sitting :tired))
```

---

## Street Scene Example (Fennel v2)

```fennel
(scene "EXT. OLD TOWN STREET - EVENING"
  (background "old town street" {:color :grey-blue :texture :cobblestone})
  (camera :wide)

  (character bob
    {:at [30% 50%]
     :pose :standing
     :emotion :cautious
     :scale 0.8})

  (character ana
    {:at [70% 50%]
     :pose :standing
     :head :left
     :emotion :cheerful
     :scale 0.8})

  (prop lamp-post {:at :center-right :scale 1.2})

  (timing 4s {:fade-in 0.2s :pan [:left :right 2s]}))
```

Clean, readable, and ready for macros.

---

## Minimal DSL (Pure Fennel Functions, No Custom Syntax)

If we want to reduce "magic," we could drop custom syntax entirely and use plain functions:

```fennel
(scene "INT. ROOM"
  (background "warm room")
  (camera :medium)
  (character bob {:at :center :pose :sitting :emotion :thoughtful})
  (prop chair {:at :center :behind bob})
  (timing 5s))
```

This is already *exactly* what we're proposing. No macros needed for the basic case. Macros are *optional* for power users.

---

## Comparison Table: v1 vs v2

| Aspect | v1 (YAML) | v2 (Fennel) |
|--------|-----------|------------|
| **Syntax** | Indentation | S-expressions |
| **Parser** | Custom | Built-in Fennel reader |
| **Extensibility** | Fixed vocabulary | Macros + functions |
| **Background hints** | String only | String + preset library |
| **Character definition** | Verbose | Macro shorthand optional |
| **Nesting clarity** | Indentation-dependent | Parentheses explicit |
| **Drawing bridge** | Vague ("warm room") | Concrete (preset functions) |
| **Learning curve** | Lower (YAML-like) | Slightly higher (Lisp mindset) |
| **Final code length** | ~20 lines | ~18 lines (with macros shorter) |

---

## Recommended First Steps

1. **Implement the core scene data structure** (Fennel functions that return nested tables)
2. **Build the asset library** (backgrounds, poses, emotions, props as Fennel data + drawing functions)
3. **Write a basic renderer** (Lua/Go bridge that walks scene data and calls drawing primitives)
4. **Add standard macros** (room, char, interior for common patterns)
5. **Iterate on actual scripts** (use real Esperanto scenes to find pain points)

The nice part: Fennel lets you *grow* this organically. Start with plain functions, add macros when patterns emerge.
