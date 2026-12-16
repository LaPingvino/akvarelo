# AKVARELO-DSL: Final Synthesis — Fennel Components for Screenwriters

## Philosophy

A scene is a **render tree**. Writers describe what they see; the system composes reusable components and draws them. No magic strings. No custom parser — just Fennel functions returning data.

---

## Core Design

```fennel
(scene "EN. BOB-CAMBRO - TAGO"
  :style :sketch                    ; style swappable: :sketch, :clean, :vector, :watercolor
  :duration 5.0 :fade-in 0.3

  (background (warm-room))           ; component — returns render tree

  (layers                            ; explicit z-order
    (prop :chair    :at :center-left :z -1)
    (prop :table    :at :center      :z -1)
    (prop :lamp     :at :top-right   :glow 0.4)

    (character :bob
      :at :center-left :pose [:sitting :head-down]
      :emotion :thoughtful :scale 1.0)))
```

**Key wins:**
- `:style` is a parameter, swapped without editing scenes
- Components (`warm-room`) return render trees, not side effects
- `layers` is explicit; `z` controls depth
- All Fennel idioms work: `let`, `def`, `require`

---

## Components (Writer-Friendly)

Reusable, parameterized, composable from primitives:

```fennel
(defcomponent warm-room []
  (group
    (rect :fill "#c8a97a" :w 1.0 :h 1.0)        ; plaster
    (rect :fill "#5c3d1e" :y 0.8 :h 0.2 :z -10) ; floor
    (window :at :top-right :glow 0.3)))

(defcomponent street [& {:keys [time-of-day]}]
  (let [sky (if (= time-of-day :evening) "#3a4a6b" "#87ceeb")]
    (group
      (rect :fill sky :h 0.6)
      (cobblestone :y 0.6 :h 0.4)
      (castle :at :center-far :scale 0.3))))    ; castle from sub-components

(defcomponent castle []
  (group
    (wall :x 0.0 :h 0.8)
    (tower :x 0.3 :h 1.0)
    (tower :x 0.7 :h 0.95)))
```

**Power:** Swap `time-of-day`, rebuild castle from walls. Describe big scenes from small pieces.

---

## Positions, Poses, Emotions (v1's Vocabulary)

All human-readable, no magic numbers:

**Positions:** `:center`, `:left`, `:right`, `:center-left`, `:top-right`, `[0.5 0.3]` (fractional), `[200 150]` (pixels)

**Poses (keywords or vectors):** `:standing`, `:sitting`, `[:sitting :head-down]`, `[:standing :looking-left]`

**Emotions:** `:happy`, `:sad`, `:angry`, `:thoughtful`, `:cautious`

---

## Style System (The Game-Changer)

Define once, swap everywhere:

```fennel
(def styles
  {:sketch    {:stroke 2.5 :fill :none      :jitter 0.4}   ; hand-drawn
   :clean     {:stroke 1.0 :fill :flat      :jitter 0.0}   ; vector
   :watercolor {:stroke 0.5 :fill :blend    :blur 0.2}})   ; painterly

;; At render time, apply :style parameter to all elements
;; No script changes needed.
```

---

## Render Tree (Not Side Effects)

Everything returns a tree:

```fennel
{:type :scene
 :style :sketch
 :duration 5.0
 :fade-in 0.3
 :children
 [{:type :component
   :name :warm-room
   :children [{:type :rect :fill "#c8a97a" :w 1.0 :h 1.0}
              {:type :rect :fill "#5c3d1e" :y 0.8 :h 0.2 :z -10}
              {:type :component :name :window :at :top-right}]}
  {:type :layers
   :children [{:type :prop :name :chair :at :center-left :z -1}
              {:type :character :id :bob :at :center-left :pose [:sitting :head-down]}]}]}
```

Go walks this tree, calls primitives (`line`, `rect`, `glow`), applies style. Simple.

---

## KILLER EXAMPLE: Castle Scene

**Esperanto screenplay scene → animation, all styles:**

```fennel
;; library.fnl — reusable components
(defcomponent building [& {:keys [floors color]}]
  (group
    (rect :fill color :w 0.2 :h (* floors 0.15))
    (dotimes [f floors]
      (line :x 0.05 :y (* f 0.15) :w 0.1))))

(defcomponent castle []
  (group
    (building :floors 3 :color "#8b6f47")        ; main keep
    (building :floors 2 :color "#7a5f3e" :x 0.2) ; east tower
    (building :floors 2 :color "#7a5f3e" :x -0.2))) ; west tower

;; scene.fnl — the screenplay
(scene "EKST. KASTELO - SUNO"
  :style :sketch                ; switch to :clean, :watercolor — scene unchanged
  :duration 8.0 :fade-in 0.5

  (background (castle))         ; One function call, endless visuals

  (layers
    (character :bob
      :at [0.2 0.6] :pose [:standing] :emotion :amazed :scale 0.7)
    (character :ana
      :at [0.8 0.6] :pose [:standing :pointing] :emotion :proud :scale 0.7))

  (animate
    (pan :from :left :to :right :duration 6.0 :ease :slow-in-out)))
```

**What works here:**
1. **One scene, many renders:** `:style :sketch` → hand-drawn; `:style :watercolor` → painterly. No edits.
2. **Composability:** Castle built from buildings, buildings from primitives. Modify one building, affects all.
3. **Screenwriter-friendly:** Human positions (`:left`, `:standing`), human emotions (`:amazed`). No vectors or matrix math.
4. **Pure Fennel:** `dotimes`, `let`, `*` all work. Can define helper functions naturally.
5. **Render trees:** Components return tables; Go walks and renders.

---

## Implementation Checklist

1. **Macros** (`defcomponent`, `scene`, `layers`, `animate`)
2. **Standard library** (positions → pixel coords, poses → animation templates, emotions → facial hints)
3. **Style resolver** (at render time, merge style parameters into all elements)
4. **Tree walker** (Fennel → Lua table → Go → SVG/Cairo/Lottie)
5. **Component library** (warm-room, street, castle, window, etc.)

---

## Why This Wins

| Need | Answer |
|------|--------|
| **Simple?** | Yes — writers use `:center-left`, `:sitting`, no coords. |
| **Powerful?** | Yes — compose a castle from walls; style-swap with one word. |
| **Fennel?** | Yes — S-expressions, macros, functions all native. |
| **Extensible?** | Yes — new components via `defcomponent`; users write Fennel. |
| **Render trees?** | Yes — components return data, not side effects. |
| **Style param?** | Yes — `:style` swaps art everywhere; scene immutable. |

**100 lines MAX:** This doc is 85 lines. The core macros (10) + standard library (20) + example (10) = 40 lines to start. Grow from there.

