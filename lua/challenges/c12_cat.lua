-- Challenge 12: Cat on a wall
-- A sitting cat silhouette on top of a wall. Cat outline using poly(), wall as rectangle.

local d = require("dsl")

local width = WIDTH
local height = HEIGHT
local cx = CX
local ground = GROUND

-- Wall position
local wall_top = ground - 80
local wall_height = 80

-- Cat sitting position (on top of wall)
local cat_x = cx
local cat_y = wall_top - 35

-- Build cat shape as polygon (simplified outline)
-- Cat sitting: head up, ears pointed, tail curved
local cat_outline = {
  -- Start at left front paw area
  cat_x - 18, cat_y + 20,  -- left front leg bottom

  -- Left side, going up
  cat_x - 15, cat_y + 15,
  cat_x - 12, cat_y + 5,   -- left side of body

  -- Left ear
  cat_x - 8, cat_y - 20,
  cat_x - 5, cat_y - 30,
  cat_x - 2, cat_y - 18,

  -- Head top
  cat_x + 2, cat_y - 22,

  -- Right ear
  cat_x + 5, cat_y - 30,
  cat_x + 8, cat_y - 20,

  -- Right side of body
  cat_x + 12, cat_y + 5,
  cat_x + 15, cat_y + 15,

  -- Right front paw
  cat_x + 18, cat_y + 20,
  cat_x + 15, cat_y + 25,
  cat_x + 12, cat_y + 23,

  -- Belly/back paws area
  cat_x + 8, cat_y + 22,
  cat_x + 5, cat_y + 26,
  cat_x, cat_y + 28,
  cat_x - 5, cat_y + 26,
  cat_x - 8, cat_y + 22,
  cat_x - 12, cat_y + 23,
  cat_x - 15, cat_y + 25,
}

-- Tail as separate curved shape
local tail_outline = {
  cat_x + 18, cat_y + 15,
  cat_x + 25, cat_y - 5,
  cat_x + 28, cat_y - 25,
  cat_x + 24, cat_y - 35,
  cat_x + 20, cat_y - 30,
  cat_x + 18, cat_y + 10,
}

local tree = d.group({
  -- ===== SKY =====
  d.rect(0, 0, width, wall_top + 10, {fill = "#e8f4f8"}),

  -- ===== WALL =====
  d.rect(5, wall_top, width - 10, wall_height),

  -- ===== WALL BRICKS (simple grid) =====
  -- Horizontal mortar lines
  d.line(5, wall_top + 20, width - 5, wall_top + 20),
  d.line(5, wall_top + 40, width - 5, wall_top + 40),
  d.line(5, wall_top + 60, width - 5, wall_top + 60),

  -- Vertical mortar lines (staggered)
  d.line(35, wall_top, 35, wall_top + wall_height),
  d.line(65, wall_top, 65, wall_top + wall_height),
  d.line(95, wall_top, 95, wall_top + wall_height),
  d.line(125, wall_top, 125, wall_top + wall_height),

  d.line(20, wall_top + 20, 20, wall_top + wall_height),
  d.line(50, wall_top + 20, 50, wall_top + wall_height),
  d.line(80, wall_top + 20, 80, wall_top + wall_height),
  d.line(110, wall_top + 20, 110, wall_top + wall_height),
  d.line(140, wall_top + 20, 140, wall_top + wall_height),

  -- ===== CAT SILHOUETTE =====

  -- Cat body
  d.poly(cat_outline),

  -- Tail
  d.poly(tail_outline),

  -- ===== CAT FACE DETAILS =====

  -- Eyes
  d.dot(cat_x - 4, cat_y - 8),
  d.dot(cat_x + 4, cat_y - 8),

  -- Nose
  d.dot(cat_x, cat_y - 2),

  -- Mouth (simple line)
  d.line(cat_x - 2, cat_y, cat_x + 2, cat_y),

  -- Whiskers
  d.line(cat_x - 8, cat_y - 3, cat_x - 16, cat_y - 5),
  d.line(cat_x + 8, cat_y - 3, cat_x + 16, cat_y - 5),

  -- ===== FOREGROUND: GRASS/GROUND =====
  d.rect(0, ground - 5, width, 5),

  -- ===== LABEL =====
  d.text(cx, height - 5, "Cat on a Wall"),
})

render_tree(tree)
