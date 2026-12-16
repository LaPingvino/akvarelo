-- Challenge 16: Room with Fireplace
-- Interior with fireplace, mantelpiece, flames, clock

local d = require("dsl")

local cx = CX
local ground = GROUND

-- Wall
local wall_left = 10
local wall_right = 140
local wall_top = 50
local wall_bottom = ground

-- Fireplace opening
local fireplace_left = cx - 25
local fireplace_right = cx + 25
local fireplace_top = ground - 70
local fireplace_bottom = ground

-- Mantelpiece
local mantel_top = fireplace_top
local mantel_height = 8
local mantel_left = fireplace_left - 8
local mantel_right = fireplace_right + 8

-- Clock on mantel
local clock_x = cx
local clock_y = mantel_top - 12
local clock_r = 8

local tree = d.group({
  -- Wall background
  d.rect(wall_left, wall_top, wall_right - wall_left, wall_bottom - wall_top, {fill="light"}),

  -- Fireplace opening (dark)
  d.rect(fireplace_left, fireplace_top, fireplace_right - fireplace_left, fireplace_bottom - fireplace_top, {fill="dark"}),

  -- Mantelpiece (shelf)
  d.rect(mantel_left, mantel_top - mantel_height, mantel_right - mantel_left, mantel_height),

  -- Flames - zigzag lines and triangles
  -- Flame 1 - left side
  d.poly({
    fireplace_left + 5, fireplace_bottom - 5,
    fireplace_left + 8, fireplace_bottom - 20,
    fireplace_left + 12, fireplace_bottom - 15,
    fireplace_left + 15, fireplace_bottom - 28,
    fireplace_left + 12, fireplace_bottom,
  }),

  -- Flame 2 - center
  d.poly({
    cx - 3, fireplace_bottom - 8,
    cx - 1, fireplace_bottom - 25,
    cx + 4, fireplace_bottom - 30,
    cx + 2, fireplace_bottom - 18,
    cx + 5, fireplace_bottom,
  }),

  -- Flame 3 - right side
  d.poly({
    fireplace_right - 12, fireplace_bottom - 5,
    fireplace_right - 10, fireplace_bottom - 22,
    fireplace_right - 6, fireplace_bottom - 18,
    fireplace_right - 2, fireplace_bottom - 26,
    fireplace_right - 5, fireplace_bottom,
  }),

  -- Embers (small dots)
  d.dot(fireplace_left + 8, fireplace_bottom - 10, 1.5),
  d.dot(fireplace_left + 18, fireplace_bottom - 12, 1),
  d.dot(cx - 5, fireplace_bottom - 15, 1.5),
  d.dot(cx + 8, fireplace_bottom - 8, 1),
  d.dot(fireplace_right - 15, fireplace_bottom - 10, 1),

  -- Clock on mantel (circle)
  d.circle(clock_x, clock_y, clock_r),

  -- Clock hands
  d.line(clock_x, clock_y, clock_x, clock_y - 4),  -- hour hand
  d.line(clock_x, clock_y, clock_x + 3, clock_y - 2),  -- minute hand

  -- Clock center dot
  d.dot(clock_x, clock_y, 1),

  -- Fireplace frame/border
  d.line(fireplace_left, fireplace_top, fireplace_left, fireplace_bottom),
  d.line(fireplace_right, fireplace_top, fireplace_right, fireplace_bottom),
  d.line(fireplace_left, fireplace_bottom, fireplace_right, fireplace_bottom),

  -- Name
  d.text(cx, HEIGHT - 5, "Challenge 16: Fireplace"),
})

render_tree(tree)
