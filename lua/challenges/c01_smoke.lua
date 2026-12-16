-- Challenge 1: Cigarette Smoke
-- A man's face in profile with a cigarette and visible smoke wisps

local d = require("dsl")

local cx = CX
local ground = GROUND

-- Head in profile (facing right)
local head_left = cx - 20
local head_top = ground - 80
local head_w = 40
local head_h = 45

-- Eye
local eye_x = head_left + 28
local eye_y = head_top + 15

-- Nose and mouth area
local nose_x = head_left + head_w - 5
local nose_y = head_top + 20

-- Cigarette in mouth, angled slightly upward
local cig_x1 = nose_x + 5
local cig_y1 = nose_y + 5
local cig_x2 = cig_x1 + 35
local cig_y2 = cig_y1 - 8

-- Smoke wisps (curved lines getting thinner)
local smoke_base_x = cig_x2
local smoke_base_y = cig_y2

local tree = d.group({
  -- Face outline (simple profile)
  d.poly({
    head_left, head_top,           -- top left
    head_left + head_w, head_top,  -- top right (forehead)
    head_left + head_w - 2, head_top + 15,  -- nose area
    head_left + head_w - 1, head_top + 25,  -- chin extends right
    head_left + head_w - 5, head_top + head_h,  -- chin
    head_left + 5, head_top + head_h,  -- neck left
    head_left, head_top + head_h - 15,  -- jaw left
  }),

  -- Eye (dot)
  d.dot(eye_x, eye_y, 3),

  -- Mouth line
  d.line(nose_x - 3, nose_y + 5, nose_x + 2, nose_y + 3),

  -- Cigarette (brown/tan line)
  d.line(cig_x1, cig_y1, cig_x2, cig_y2, {stroke=2}),

  -- Cigarette tip (small circle)
  d.circle(cig_x2, cig_y2, 2),

  -- Smoke wisps (wavy lines getting thinner, rising upward)
  -- Wisp 1 - leftmost
  d.line(smoke_base_x - 8, smoke_base_y, smoke_base_x - 15, smoke_base_y - 25, {stroke=1.5}),
  d.line(smoke_base_x - 15, smoke_base_y - 25, smoke_base_x - 12, smoke_base_y - 45, {stroke=1}),

  -- Wisp 2 - center
  d.line(smoke_base_x, smoke_base_y, smoke_base_x + 3, smoke_base_y - 28, {stroke=1.5}),
  d.line(smoke_base_x + 3, smoke_base_y - 28, smoke_base_x + 1, smoke_base_y - 50, {stroke=0.8}),

  -- Wisp 3 - rightmost
  d.line(smoke_base_x + 8, smoke_base_y, smoke_base_x + 18, smoke_base_y - 26, {stroke=1.5}),
  d.line(smoke_base_x + 18, smoke_base_y - 26, smoke_base_x + 15, smoke_base_y - 48, {stroke=0.8}),

  -- Hair (messy lines on top)
  d.line(head_left + 8, head_top, head_left + 5, head_top - 8),
  d.line(head_left + 18, head_top - 2, head_left + 20, head_top - 12),
  d.line(head_left + 28, head_top - 1, head_left + 32, head_top - 10),

  -- Name
  d.text(cx, HEIGHT - 5, "Challenge 1: Smoke"),
})

render_tree(tree)
