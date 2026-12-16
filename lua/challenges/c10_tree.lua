-- Challenge 10: Tree in Wind
-- A tree with trunk and branches all leaning to one side, showing wind effect

local d = require("dsl")

local cx = CX
local ground = GROUND

-- Trunk (leaning to the right)
local trunk_x = cx - 15  -- base position
local trunk_top = ground - 80
local trunk_w = 12
local trunk_h = 80
local trunk_slant = 20  -- rightward lean

-- Major branches (also leaning right)
local branch1_base_x = trunk_x + trunk_w/2 + trunk_slant * 0.3
local branch1_base_y = trunk_top + 20
local branch1_len = 35
local branch1_angle = 25  -- degrees-ish, up-right

local branch2_base_x = trunk_x + trunk_w/2 + trunk_slant * 0.6
local branch2_base_y = trunk_top + 45
local branch2_len = 38
local branch2_angle = 22

local branch3_base_x = trunk_x + trunk_w/2 + trunk_slant * 0.5
local branch3_base_y = trunk_top + 65
local branch3_len = 32
local branch3_angle = 28

-- Smaller twigs
local twig_count = 12
local twig_len = 15

local tree = d.group({
  -- Trunk (leaning right due to wind)
  d.poly({
    trunk_x, ground,
    trunk_x + trunk_w, ground,
    trunk_x + trunk_w + trunk_slant, trunk_top,
    trunk_x + trunk_slant, trunk_top,
  }),

  -- Trunk shadow/detail line
  d.line(trunk_x + 3, ground, trunk_x + trunk_slant + 3, trunk_top, {stroke=1}),

  -- Branch 1 (upper left, leaning right)
  d.line(branch1_base_x, branch1_base_y,
         branch1_base_x + branch1_len * 0.8, branch1_base_y - branch1_len * 0.6),

  -- Sub-branches from branch 1
  d.line(branch1_base_x + 8, branch1_base_y - 6,
         branch1_base_x + 20, branch1_base_y - 18),
  d.line(branch1_base_x + 18, branch1_base_y - 12,
         branch1_base_x + 32, branch1_base_y - 22),

  -- Branch 2 (middle, more horizontal lean)
  d.line(branch2_base_x, branch2_base_y,
         branch2_base_x + branch2_len * 0.85, branch2_base_y - branch2_len * 0.5),

  -- Sub-branches from branch 2
  d.line(branch2_base_x + 10, branch2_base_y - 4,
         branch2_base_x + 24, branch2_base_y - 16),
  d.line(branch2_base_x + 20, branch2_base_y - 10,
         branch2_base_x + 35, branch2_base_y - 20),

  -- Branch 3 (lower, still leaning)
  d.line(branch3_base_x, branch3_base_y,
         branch3_base_x + branch3_len * 0.9, branch3_base_y - branch3_len * 0.45),

  -- Sub-branches from branch 3
  d.line(branch3_base_x + 8, branch3_base_y - 5,
         branch3_base_x + 22, branch3_base_y - 15),
  d.line(branch3_base_x + 18, branch3_base_y - 8,
         branch3_base_x + 30, branch3_base_y - 18),

  -- Leaves (small circles clustered at branch ends)
  -- Leaves at end of branch 1
  d.circle(branch1_base_x + 28, branch1_base_y - 20, 3),
  d.circle(branch1_base_x + 32, branch1_base_y - 24, 2.5),
  d.circle(branch1_base_x + 24, branch1_base_y - 22, 2.5),
  d.circle(branch1_base_x + 35, branch1_base_y - 18, 3),

  -- Leaves at sub-branch 1a
  d.circle(branch1_base_x + 20, branch1_base_y - 18, 2.5),
  d.circle(branch1_base_x + 22, branch1_base_y - 20, 2),
  d.circle(branch1_base_x + 18, branch1_base_y - 16, 2.5),

  -- Leaves at sub-branch 1b
  d.circle(branch1_base_x + 32, branch1_base_y - 22, 2.5),
  d.circle(branch1_base_x + 30, branch1_base_y - 25, 2),
  d.circle(branch1_base_x + 35, branch1_base_y - 20, 2.5),

  -- Leaves at end of branch 2
  d.circle(branch2_base_x + 30, branch2_base_y - 18, 3),
  d.circle(branch2_base_x + 34, branch2_base_y - 22, 2.5),
  d.circle(branch2_base_x + 26, branch2_base_y - 20, 2.5),
  d.circle(branch2_base_x + 37, branch2_base_y - 16, 3),

  -- Leaves at sub-branch 2a
  d.circle(branch2_base_x + 24, branch2_base_y - 16, 2.5),
  d.circle(branch2_base_x + 26, branch2_base_y - 18, 2),
  d.circle(branch2_base_x + 22, branch2_base_y - 14, 2.5),

  -- Leaves at sub-branch 2b
  d.circle(branch2_base_x + 35, branch2_base_y - 20, 2.5),
  d.circle(branch2_base_x + 33, branch2_base_y - 23, 2),
  d.circle(branch2_base_x + 37, branch2_base_y - 18, 2.5),

  -- Leaves at end of branch 3
  d.circle(branch3_base_x + 28, branch3_base_y - 15, 3),
  d.circle(branch3_base_x + 32, branch3_base_y - 19, 2.5),
  d.circle(branch3_base_x + 24, branch3_base_y - 17, 2.5),
  d.circle(branch3_base_x + 35, branch3_base_y - 13, 3),

  -- Leaves at sub-branch 3a
  d.circle(branch3_base_x + 22, branch3_base_y - 15, 2.5),
  d.circle(branch3_base_x + 24, branch3_base_y - 17, 2),
  d.circle(branch3_base_x + 20, branch3_base_y - 13, 2.5),

  -- Leaves at sub-branch 3b
  d.circle(branch3_base_x + 30, branch3_base_y - 18, 2.5),
  d.circle(branch3_base_x + 28, branch3_base_y - 21, 2),
  d.circle(branch3_base_x + 32, branch3_base_y - 16, 2.5),

  -- Wind lines (showing motion, behind tree)
  d.line(cx - 40, 50, cx - 25, 45, {stroke=1}),
  d.line(cx - 45, 80, cx - 28, 75, {stroke=1}),
  d.line(cx - 50, 120, cx - 32, 115, {stroke=1}),

  -- Name
  d.text(cx, HEIGHT - 5, "Challenge 10: Wind"),
})

render_tree(tree)
