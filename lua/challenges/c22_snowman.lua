-- Snowman — Classic winter figure
-- Three stacked circles, coal features, scarf, hat, stick arms

local d = require("dsl")

local cx = CX
local ground = GROUND

-- === DIMENSIONS ===
-- Three circles for the body, stacked from bottom to top
local bottom_r = 35   -- largest (base)
local mid_r = 28      -- medium
local top_r = 20      -- smallest (head)

-- Y positions for circle centers
local bottom_cy = ground - bottom_r - 5  -- resting on ground
local mid_cy = bottom_cy - bottom_r - mid_r + 8  -- overlapping
local top_cy = mid_cy - mid_r - top_r + 6  -- overlapping

-- === FEATURES ===
local tree = d.group({
  -- === GROUND / SNOW ===
  d.rect(cx - 80, ground - 5, 160, 10, {fill="#ffffff"}),

  -- === SNOWFLAKES (decorative dots) ===
  d.dot(cx - 60, 30, 1.5),
  d.dot(cx + 55, 45, 1.2),
  d.dot(cx - 40, 60, 1.3),
  d.dot(cx + 70, 70, 1.2),
  d.dot(cx - 75, 100, 1.5),

  -- === BODY (three white circles) ===
  -- Bottom circle (largest)
  d.circle(cx, bottom_cy, bottom_r, {fill="#ffffff"}),

  -- Middle circle
  d.circle(cx, mid_cy, mid_r, {fill="#ffffff"}),

  -- Top circle (head)
  d.circle(cx, top_cy, top_r, {fill="#ffffff"}),

  -- === SCARF (red rectangle around neck) ===
  d.rect(cx - 32, mid_cy + mid_r - 5, 64, 8, {fill="#cc3333"}),

  -- === BUTTONS (three coal buttons on middle circle) ===
  d.dot(cx, mid_cy - 8, 2.5),
  d.dot(cx, mid_cy, 2.5),
  d.dot(cx, mid_cy + 8, 2.5),

  -- === EYES (two coal dots) ===
  d.dot(cx - 8, top_cy - 5, 2),
  d.dot(cx + 8, top_cy - 5, 2),

  -- === CARROT NOSE (small orange triangle) ===
  d.poly({
    cx, top_cy,
    cx + 10, top_cy - 2,
    cx + 10, top_cy + 2,
  }, {fill="#ff8833"}),

  -- === STICK ARMS (two lines with branches) ===
  -- Left arm main
  d.line(cx - mid_r - 2, mid_cy, cx - 50, mid_cy - 5,
    {stroke="#8b6f47", stroke_width=2}),
  -- Left arm branches
  d.line(cx - 40, mid_cy - 5, cx - 50, mid_cy - 18,
    {stroke="#8b6f47", stroke_width=1.5}),
  d.line(cx - 40, mid_cy - 5, cx - 52, mid_cy + 8,
    {stroke="#8b6f47", stroke_width=1.5}),

  -- Right arm main
  d.line(cx + mid_r + 2, mid_cy, cx + 50, mid_cy - 5,
    {stroke="#8b6f47", stroke_width=2}),
  -- Right arm branches
  d.line(cx + 40, mid_cy - 5, cx + 50, mid_cy - 18,
    {stroke="#8b6f47", stroke_width=1.5}),
  d.line(cx + 40, mid_cy - 5, cx + 52, mid_cy + 8,
    {stroke="#8b6f47", stroke_width=1.5}),

  -- === TOP HAT (black rectangle and brim) ===
  -- Hat brim (wider)
  d.rect(cx - 28, top_cy - top_r - 12, 56, 4, {fill="#1a1a1a"}),
  -- Hat crown (tall rectangle)
  d.rect(cx - 16, top_cy - top_r - 30, 32, 20, {fill="#1a1a1a"}),

  -- === LABEL ===
  d.text(cx, HEIGHT - 5, "Snowman"),
})

render_tree(tree)
