# Akvarelo-DSL v2: Fennel S-Expression Scene Description

## Philosophy

A scene is a composition of reusable pieces. Build a castle from walls and towers.
The DSL *is* Fennel — no separate parser. Plain-English names for positions and poses
stolen from v1 (they were right). But components are real functions, not string hints.

---

## Core: Composable Components

```fennel
;; Reusable background — knows HOW to draw itself
(defcomponent warm-room []
  (layers
    (rect :fill "#c8a97a" :w 1.0 :h 1.0)           ; warm plaster wall
    (rect :fill "#5c3d1e" :y 0.8 :h 0.2)            ; wooden floor
    (window :at :top-right :glow 0.4)
    (shadow :dir :soft-down :alpha 0.3)))

;; Parameterized — same component, different renders
(defcomponent street [& {:keys [time-of-day]}]
  (let [sky (if (= time-of-day :evening) "#3a4a6b" "#87ceeb")]
    (layers
      (rect :fill sky :h 0.6)
      (cobblestone :y 0.6 :h 0.4 :color "#6b6b6b")
      (castle :at :center-far :scale 0.3)           ; castle = tower + wall components
      (lamp-post :at :center-right :scale 1.2 :glow 0.6))))

;; A lamp-post IS drawable geometry, not a string
(defcomponent lamp-post [& {:keys [at scale glow]}]
  (group :at at :scale scale
    (rect :fill "#1a1a1a" :w 0.03 :h 0.7 :anchor :bottom-center)
    (ellipse :fill "#ffffaa" :w 0.12 :h 0.08 :anchor :top :glow glow)))
```

---

## Layers, Positions, Style

**Layers**: explicit draw order. Props use `:z -1` (behind) / `:z 1` (in front).

**Positions**: named (`:center-left`, `:top-right`), fractional (`[0.5 0.3]`), or pixel (`[200 150]`).

**Style switching**: set `:style` on scene, swap to re-render everything.
```fennel
(def styles
  {:sketch {:stroke 2.5 :fill :none :jitter 0.4}
   :clean  {:stroke 1.0 :fill :flat :jitter 0.0}})
```

---

## Scene: INT. Bob's Room

```fennel
(scene :id "scene-01"
  :heading "EN. BOB-CAMBRO - TAGO"
  :style :sketch
  :duration 5.0 :fade-in 0.3

  (layers
    (warm-room)                                    ; full background from components

    (prop :lamp   :at :top-right   :glow 0.4)
    (prop :table  :at :center      :scale 1.1 :z -1)
    (prop :chair  :at :center-left :scale 0.9 :z -1)
    (prop :window :at :right       :glow 0.2)

    (character :id :bob
      :at :center-left
      :pose [:sitting :head-down]
      :emotion :thoughtful)))
```

---

## Scene: EXT. Old Town Street

```fennel
(scene :id "scene-02"
  :heading "EKST. MALNOVA STRATO - VESPERO"
  :style :sketch
  :duration 4.0 :fade-in 0.2

  (layers
    (street :time-of-day :evening)                 ; swap :evening -> :day, reuse same component

    (character :id :bob
      :at [0.3 0.7] :pose [:standing] :emotion :cautious :scale 0.8)

    (character :id :ana
      :at [0.7 0.7] :pose [:standing :looking-left] :emotion :cheerful :scale 0.8))

  (animate
    (pan :from :left :to :right :duration 2.0 :ease :slow-in-out)))
```

---

## What v1 Got Right (Kept)

- Named positions — human-readable, resolved to coords at render time
- Pose/emotion as plain-English keywords, combinable: `[:sitting :head-down]`
- Optional detail: minimal scenes work; add `:glow` and `:scale` when you care
- Timing: `:fade-in`, `:fade-out`, `(animate (pan ...))`

## What v1 Missed (Added)

- **Composability**: `(warm-room)` draws itself. `(castle ...)` is built from sub-components.
- **Layers**: explicit, ordered, transparent.
- **Parameterized components**: `(street :time-of-day :evening)` — one component, many renders.
- **Style switching**: `:style :sketch` -> `:style :clean` with zero scene edits.
- **It's just Fennel**: `require`, `let`, `def` all work. No separate DSL parser.

---

## Rendering Path

1. Fennel reads file; `scene`/`layers`/`defcomponent` are macros — no extra parser
2. Component calls return render trees (tables: `:type`, `:params`, `:children`)
3. Go renderer walks tree, calls `line()`, `rect()`, `poly()`, `glow()`
4. Output: SVG preview, Lottie for video
