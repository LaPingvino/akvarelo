-- Challenge 6: Edinburgh Castle
-- Castle on a rocky cliff, skyline view with towers and stone walls

local d = require("dsl")

local cx = CX
local ground = GROUND

-- Rock/cliff base (jagged bottom)
local rock_top = ground - 80
local rock_left = 10
local rock_right = WIDTH - 10

-- Castle wall positions
local wall_left = 25
local wall_right = WIDTH - 25
local wall_top = rock_top - 60
local wall_h = 40

-- Tower positions
local tower1_x = 35
local tower1_top = wall_top - 35
local tower_w = 15
local tower_h = 40

local tower2_x = cx
local tower2_top = wall_top - 42
local tower2_w = 12
local tower2_h = 48

local tower3_x = WIDTH - 40
local tower3_top = wall_top - 38
local tower3_w = 14
local tower3_h = 44

-- Crenellations (notches on top of wall)
local cren_h = 8
local cren_gap = 12

local tree = d.group({
  -- Sky background (subtle)
  d.rect(0, 0, WIDTH, 120, {fill="light"}),

  -- Jagged rock/cliff base as polygon
  d.poly({
    rock_left, ground,
    rock_left + 15, rock_top + 25,
    rock_left + 8, rock_top + 15,
    rock_left + 30, rock_top + 8,
    rock_left + 22, rock_top,
    rock_left + 45, rock_top - 5,
    rock_left + 38, rock_top + 12,
    rock_left + 60, rock_top - 8,
    rock_left + 52, rock_top + 5,
    cx - 15, rock_top - 10,
    cx - 20, rock_top + 8,
    cx + 18, rock_top - 12,
    cx + 10, rock_top + 6,
    rock_right - 45, rock_top - 6,
    rock_right - 52, rock_top + 10,
    rock_right - 30, rock_top - 8,
    rock_right - 38, rock_top + 8,
    rock_right - 15, rock_top - 5,
    rock_right - 22, rock_top + 15,
    rock_right - 8, rock_top + 20,
    rock_right, ground,
  }),

  -- Main castle wall
  d.rect(wall_left, wall_top, wall_right - wall_left, wall_h),

  -- Tower 1 (left)
  d.rect(tower1_x, tower1_top, tower_w, tower_h),
  -- Crenellations on tower 1
  d.line(tower1_x + 3, tower1_top, tower1_x + 3, tower1_top - cren_h),
  d.line(tower1_x + 9, tower1_top, tower1_x + 9, tower1_top - cren_h),

  -- Tower 2 (center-tall)
  d.rect(tower2_x, tower2_top, tower2_w, tower2_h),
  -- Crenellations on tower 2
  d.line(tower2_x + 2, tower2_top, tower2_x + 2, tower2_top - cren_h - 2),
  d.line(tower2_x + 7, tower2_top, tower2_x + 7, tower2_top - cren_h - 2),

  -- Tower 3 (right)
  d.rect(tower3_x, tower3_top, tower3_w, tower3_h),
  -- Crenellations on tower 3
  d.line(tower3_x + 2, tower3_top, tower3_x + 2, tower3_top - cren_h),
  d.line(tower3_x + 8, tower3_top, tower3_x + 8, tower3_top - cren_h),

  -- Crenellations (notches) on main wall
  d.line(wall_left + 8, wall_top, wall_left + 8, wall_top - cren_h),
  d.line(wall_left + 18, wall_top, wall_left + 18, wall_top - cren_h),
  d.line(cx - 12, wall_top, cx - 12, wall_top - cren_h),
  d.line(cx + 5, wall_top, cx + 5, wall_top - cren_h),
  d.line(wall_right - 18, wall_top, wall_right - 18, wall_top - cren_h),
  d.line(wall_right - 8, wall_top, wall_right - 8, wall_top - cren_h),

  -- Windows (small rectangles on towers)
  d.rect(tower1_x + 4, tower1_top + 8, 5, 5),
  d.rect(tower2_x + 2, tower2_top + 12, 6, 6),
  d.rect(tower3_x + 3, tower3_top + 10, 6, 5),

  -- Flags on top of towers (small triangles/lines)
  d.line(tower1_x + tower_w/2, tower1_top - 35, tower1_x + tower_w/2, tower1_top - 45),
  d.line(tower2_x + tower2_w/2, tower2_top - 48, tower2_x + tower2_w/2, tower2_top - 60),
  d.line(tower3_x + tower3_w/2, tower3_top - 44, tower3_x + tower3_w/2, tower3_top - 55),

  -- Name
  d.text(cx, HEIGHT - 5, "Challenge 6: Castle"),
})

render_tree(tree)
