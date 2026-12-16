-- Challenge 4: Window with rain
-- A window with cross-frame and diagonal rain lines outside. Dark background.

local d = require("dsl")

local cx = CX
local ground = GROUND

-- Window frame dimensions
local window_x = cx - 35
local window_y = ground - 100
local window_w = 70
local window_h = 80

-- Window panes
local pane_w = window_w / 2
local pane_h = window_h / 2

-- Dark sky/ground background
local tree = d.layers({
  -- Dark background (sky and ground outside)
  {
    type="rect",
    x=0,
    y=0,
    w=WIDTH,
    h=HEIGHT,
    opts={fill="dark", z=0}
  },

  -- Rain streaks (diagonal lines across the whole scene, fading)
  d.group({
    -- Top rain streaks
    d.line(20, 20, 35, 50, {stroke=0.8}),
    d.line(40, 15, 55, 45, {stroke=0.8}),
    d.line(60, 25, 75, 55, {stroke=0.8}),
    d.line(80, 20, 95, 50, {stroke=0.8}),
    d.line(100, 30, 115, 60, {stroke=0.8}),
    d.line(120, 15, 135, 45, {stroke=0.8}),
    d.line(10, 40, 25, 70, {stroke=0.7}),
    d.line(35, 35, 50, 65, {stroke=0.7}),
    d.line(55, 40, 70, 70, {stroke=0.7}),
    d.line(75, 35, 90, 65, {stroke=0.7}),
    d.line(95, 45, 110, 75, {stroke=0.7}),
    d.line(130, 40, 145, 70, {stroke=0.7}),
    d.line(15, 70, 30, 100, {stroke=0.6}),
    d.line(40, 65, 55, 95, {stroke=0.6}),
    d.line(65, 75, 80, 105, {stroke=0.6}),
    d.line(85, 70, 100, 100, {stroke=0.6}),
    d.line(110, 80, 125, 110, {stroke=0.6}),
    d.line(25, 100, 40, 130, {stroke=0.5}),
    d.line(50, 95, 65, 125, {stroke=0.5}),
    d.line(75, 105, 90, 135, {stroke=0.5}),
    d.line(100, 100, 115, 130, {stroke=0.5}),
  }, {z=1}),

  -- Window frame (outer border)
  d.poly({
    window_x, window_y,
    window_x + window_w, window_y,
    window_x + window_w, window_y + window_h,
    window_x, window_y + window_h,
  }, {z=10}),

  -- Vertical divider (middle)
  d.line(window_x + pane_w, window_y, window_x + pane_w, window_y + window_h, {stroke=2, z=10}),

  -- Horizontal divider (middle)
  d.line(window_x, window_y + pane_h, window_x + window_w, window_y + pane_h, {stroke=2, z=10}),

  -- Rain visible through window (more visible streaks inside)
  d.group({
    d.line(window_x + 8, window_y + 10, window_x + 15, window_y + 35, {stroke=1.2}),
    d.line(window_x + 25, window_y + 5, window_x + 32, window_y + 30, {stroke=1.2}),
    d.line(window_x + 42, window_y + 15, window_x + 49, window_y + 40, {stroke=1.2}),
    d.line(window_x + 58, window_y + 10, window_x + 65, window_y + 35, {stroke=1.2}),
    d.line(window_x + 10, window_y + 40, window_x + 20, window_y + 70, {stroke=1.1}),
    d.line(window_x + 30, window_y + 35, window_x + 40, window_y + 65, {stroke=1.1}),
    d.line(window_x + 50, window_y + 45, window_x + 60, window_y + 75, {stroke=1.1}),
    d.line(window_x + 15, window_y + 70, window_x + 25, window_y + 100, {stroke=0.9}),
    d.line(window_x + 35, window_y + 65, window_x + 45, window_y + 95, {stroke=0.9}),
    d.line(window_x + 55, window_y + 75, window_x + 65, window_y + 105, {stroke=0.9}),
  }, {z=11}),

  -- Windowsill/base detail
  d.rect(window_x - 5, window_y + window_h, window_w + 10, 4, {z=9}),

  -- Name
  d.text(cx, HEIGHT - 5, "Challenge 4: Rain", {z=15}),
})

render_tree(tree)
