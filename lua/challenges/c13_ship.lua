-- Challenge 13: Ship on water
-- A simple sailing ship on wavy water. Hull, mast, sail as triangle, waves below.

local d = require("dsl")

local width = WIDTH
local height = HEIGHT
local cx = CX
local ground = GROUND

-- Ship center position
local ship_x = cx
local ship_y = ground - 100

-- Water line
local water_line = ground - 20

local tree = d.group({
  -- ===== SKY =====
  d.rect(0, 0, width, water_line, {fill = "#87ceeb"}),

  -- ===== WATER SURFACE =====
  d.rect(0, water_line, width, height - water_line, {fill = "#4a90e2"}),

  -- ===== WAVES (wavy lines in water) =====
  -- Wave 1 (foreground)
  d.line(0, water_line + 5, width, water_line + 5),
  d.line(0, water_line + 15, 20, water_line + 10),
  d.line(20, water_line + 10, 40, water_line + 15),
  d.line(40, water_line + 15, 60, water_line + 8),
  d.line(60, water_line + 8, 80, water_line + 16),
  d.line(80, water_line + 16, 100, water_line + 9),
  d.line(100, water_line + 9, 120, water_line + 14),
  d.line(120, water_line + 14, width, water_line + 10),

  -- Wave 2 (mid-distance)
  d.line(0, water_line + 35, 30, water_line + 30),
  d.line(30, water_line + 30, 60, water_line + 40),
  d.line(60, water_line + 40, 90, water_line + 32),
  d.line(90, water_line + 32, 120, water_line + 42),
  d.line(120, water_line + 42, width, water_line + 36),

  -- ===== SHIP HULL =====
  -- Hull as polygon (boat shape)
  d.poly({
    ship_x - 35, ship_y + 15,  -- left front
    ship_x - 30, ship_y - 5,   -- left side up
    ship_x - 25, ship_y - 12,  -- left side midship
    ship_x, ship_y - 15,       -- center (deepest)
    ship_x + 25, ship_y - 12,  -- right side midship
    ship_x + 30, ship_y - 5,   -- right side up
    ship_x + 35, ship_y + 15,  -- right front (water line)
    ship_x + 28, ship_y + 18,  -- right back
    ship_x - 28, ship_y + 18,  -- left back
  }),

  -- ===== MAST =====
  d.line(ship_x, ship_y - 15, ship_x, ship_y - 60),

  -- ===== SAIL (triangle) =====
  d.poly({
    ship_x, ship_y - 60,       -- top
    ship_x + 28, ship_y - 20,  -- right bottom
    ship_x + 5, ship_y - 15,   -- left bottom (attached to mast)
  }),

  -- ===== SMALL SAIL (jib, front) =====
  d.poly({
    ship_x, ship_y - 55,       -- top
    ship_x - 22, ship_y - 15,  -- bottom left
    ship_x - 5, ship_y - 18,   -- bottom right (attached to mast)
  }),

  -- ===== RIGGING (lines from mast to sails) =====
  d.line(ship_x, ship_y - 60, ship_x + 28, ship_y - 20),  -- main sail top
  d.line(ship_x, ship_y - 55, ship_x - 22, ship_y - 15),  -- jib top

  -- ===== CABIN/SUPERSTRUCTURE =====
  d.rect(ship_x - 12, ship_y - 5, 24, 12),

  -- Window
  d.circle(ship_x, ship_y + 1, 2),

  -- ===== ANCHOR/ROPE =====
  d.line(ship_x - 25, ship_y - 10, ship_x - 25, water_line),

  -- ===== REFLECTION (optional, subtle) =====
  d.line(0, water_line + 20, width, water_line + 20),

  -- ===== LABEL =====
  d.text(cx, height - 5, "Ship on Water"),
})

render_tree(tree)
