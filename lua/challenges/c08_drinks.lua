-- Challenge 8: Table with Drinks
-- Still life: two glasses and a bottle on a table, side view

local d = require("dsl")

local cx = CX
local ground = GROUND

-- Table position
local table_top = ground - 50
local table_left = 15
local table_right = WIDTH - 15
local table_w = table_right - table_left
local table_h = 8

-- Glass 1 (left) — seen in profile
local glass1_x = 35
local glass1_top = table_top - 35
local glass1_w = 12
local glass1_h = 35

-- Glass 2 (right) — seen in profile
local glass2_x = WIDTH - 35
local glass2_top = table_top - 32
local glass2_w = 12
local glass2_h = 32

-- Bottle (center)
local bottle_x = cx
local bottle_top = table_top - 45
local bottle_w = 8
local bottle_h = 40
local bottle_neck_w = 4
local bottle_neck_h = 8

local tree = d.group({
  -- Table surface (front edge, foreshortened)
  d.rect(table_left, table_top, table_w, table_h),

  -- Table front face
  d.rect(table_left, table_top, table_w, 45),

  -- Left leg (visible)
  d.line(table_left + 5, table_top + 8, table_left + 5, ground),

  -- Right leg (visible)
  d.line(table_right - 5, table_top + 8, table_right - 5, ground),

  -- Glass 1 outline (trapezoid in profile)
  d.poly({
    glass1_x - 6, glass1_top,         -- top left rim
    glass1_x + 6, glass1_top,         -- top right rim
    glass1_x + glass1_w/2, table_top, -- bottom right
    glass1_x - glass1_w/2, table_top, -- bottom left
  }),

  -- Glass 1 liquid (half-filled)
  d.poly({
    glass1_x - 5, glass1_top + 12,
    glass1_x + 5, glass1_top + 12,
    glass1_x + glass1_w/2 - 1, table_top - 1,
    glass1_x - glass1_w/2 + 1, table_top - 1,
  }),

  -- Glass 1 highlight (small line)
  d.line(glass1_x - 4, glass1_top + 5, glass1_x - 4, glass1_top + 20, {stroke=1}),

  -- Glass 2 outline (trapezoid in profile)
  d.poly({
    glass2_x - 6, glass2_top,         -- top left rim
    glass2_x + 6, glass2_top,         -- top right rim
    glass2_x + glass2_w/2, table_top, -- bottom right
    glass2_x - glass2_w/2, table_top, -- bottom left
  }),

  -- Glass 2 liquid (more filled)
  d.poly({
    glass2_x - 5, glass2_top + 5,
    glass2_x + 5, glass2_top + 5,
    glass2_x + glass2_w/2 - 1, table_top - 1,
    glass2_x - glass2_w/2 + 1, table_top - 1,
  }),

  -- Glass 2 highlight
  d.line(glass2_x - 4, glass2_top + 2, glass2_x - 4, glass2_top + 18, {stroke=1}),

  -- Bottle body (cylinder in profile)
  d.poly({
    bottle_x - bottle_w/2, bottle_top,         -- top left
    bottle_x + bottle_w/2, bottle_top,         -- top right
    bottle_x + bottle_w/2 + 1, bottle_top + bottle_h,  -- bottom right
    bottle_x - bottle_w/2 - 1, bottle_top + bottle_h,  -- bottom left
  }),

  -- Bottle neck
  d.poly({
    bottle_x - bottle_neck_w/2, bottle_top,
    bottle_x + bottle_neck_w/2, bottle_top,
    bottle_x + bottle_neck_w/2 - 1, bottle_top - bottle_neck_h,
    bottle_x - bottle_neck_w/2 + 1, bottle_top - bottle_neck_h,
  }),

  -- Bottle cap (small circle at top)
  d.circle(bottle_x, bottle_top - bottle_neck_h - 2, 2),

  -- Bottle label (horizontal line)
  d.line(bottle_x - bottle_w/2 - 1, bottle_top + 15, bottle_x + bottle_w/2 + 1, bottle_top + 15, {stroke=1}),

  -- Bottle highlight
  d.line(bottle_x - bottle_w/2 + 1, bottle_top + 5, bottle_x - bottle_w/2 + 1, bottle_top + 30, {stroke=0.5}),

  -- Small decorative items on table (napkin, maybe)
  d.rect(table_left + 12, table_top - 8, 8, 6),

  -- Shadows under glasses
  d.line(glass1_x - 5, table_top + 1, glass1_x + 5, table_top + 1, {stroke=1}),
  d.line(glass2_x - 5, table_top + 1, glass2_x + 5, table_top + 1, {stroke=1}),

  -- Name
  d.text(cx, HEIGHT - 5, "Challenge 8: Drinks"),
})

render_tree(tree)
