-- Challenge 17: Rainy Street
-- Buildings on both sides, diagonal rain, figure with umbrella

local d = require("dsl")

local cx = CX
local ground = GROUND

-- Buildings
local left_building_x = 5
local left_building_w = 30
local left_building_h = 120

local right_building_x = 115
local right_building_w = 30
local right_building_h = 100

-- Figure with umbrella
local figure_x = cx
local figure_bottom = ground
local figure_head_y = figure_bottom - 45
local figure_body_y = figure_head_y + 8

-- Umbrella position
local umbrella_center_x = figure_x
local umbrella_center_y = figure_head_y - 15
local umbrella_radius = 18

local tree = d.group({
  -- Left building
  d.rect(left_building_x, ground - left_building_h, left_building_w, left_building_h),

  -- Left building windows (2x3 grid)
  d.rect(left_building_x + 4, ground - left_building_h + 10, 6, 6),
  d.rect(left_building_x + 14, ground - left_building_h + 10, 6, 6),
  d.rect(left_building_x + 4, ground - left_building_h + 25, 6, 6),
  d.rect(left_building_x + 14, ground - left_building_h + 25, 6, 6),
  d.rect(left_building_x + 4, ground - left_building_h + 40, 6, 6),
  d.rect(left_building_x + 14, ground - left_building_h + 40, 6, 6),

  -- Right building
  d.rect(right_building_x, ground - right_building_h, right_building_w, right_building_h),

  -- Right building windows (2x2 grid)
  d.rect(right_building_x + 4, ground - right_building_h + 15, 6, 6),
  d.rect(right_building_x + 16, ground - right_building_h + 15, 6, 6),
  d.rect(right_building_x + 4, ground - right_building_h + 35, 6, 6),
  d.rect(right_building_x + 16, ground - right_building_h + 35, 6, 6),

  -- Rain - diagonal lines across the scene
  d.line(10, 50, 30, 100, {stroke=1}),
  d.line(30, 50, 50, 100, {stroke=1}),
  d.line(50, 50, 70, 100, {stroke=1}),
  d.line(70, 50, 90, 100, {stroke=1}),
  d.line(90, 50, 110, 100, {stroke=1}),
  d.line(110, 50, 130, 100, {stroke=1}),

  d.line(5, 100, 25, 150, {stroke=1}),
  d.line(25, 100, 45, 150, {stroke=1}),
  d.line(45, 100, 65, 150, {stroke=1}),
  d.line(65, 100, 85, 150, {stroke=1}),
  d.line(85, 100, 105, 150, {stroke=1}),
  d.line(105, 100, 125, 150, {stroke=1}),

  -- Puddle on ground
  d.oval(cx - 12, ground - 3, 12, 4, {fill="light"}),
  d.line(cx - 10, ground - 3, cx - 2, ground - 3, {stroke=1}),

  -- Figure body
  d.poly({
    figure_x - 4, figure_body_y,
    figure_x + 4, figure_body_y,
    figure_x + 3, ground,
    figure_x - 3, ground,
  }),

  -- Figure head
  d.circle(figure_x, figure_head_y, 5),

  -- Figure legs
  d.line(figure_x - 2, figure_body_y, figure_x - 2, ground),
  d.line(figure_x + 2, figure_body_y, figure_x + 2, ground),

  -- Umbrella - triangle above head
  d.poly({
    umbrella_center_x - umbrella_radius, umbrella_center_y,
    umbrella_center_x + umbrella_radius, umbrella_center_y,
    umbrella_center_x, umbrella_center_y - umbrella_radius,
  }),

  -- Umbrella handle (stick)
  d.line(umbrella_center_x, umbrella_center_y, figure_x, figure_head_y),

  -- Name
  d.text(cx, HEIGHT - 5, "Challenge 17: Rainy Street"),
})

render_tree(tree)
