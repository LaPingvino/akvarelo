-- Challenge 5: Street lamp at night
-- A street lamp post with a circle of light. Dark ground and sky.

local d = require("dsl")

local cx = CX
local ground = GROUND

-- Lamp post dimensions
local post_x = cx - 2
local post_y = ground - 90
local post_w = 4
local post_h = 70

-- Lamp head dimensions
local lamp_head_x = post_x + post_w / 2
local lamp_head_y = post_y
local lamp_head_r = 8

-- Light circle (glow around lamp)
local light_x = lamp_head_x
local light_y = lamp_head_y
local light_r = 35

-- Dark background
local tree = d.layers({
  -- Dark sky (almost black)
  d.rect(0, 0, WIDTH, HEIGHT / 2, {fill="dark", z=0}),

  -- Dark ground
  d.rect(0, HEIGHT / 2, WIDTH, HEIGHT / 2, {fill="darker", z=0}),

  -- Light circle (yellowish glow) — layered to show depth
  d.group({
    -- Outer glow (faint)
    d.circle(light_x, light_y, light_r, {fill="light_glow", stroke=0.5, z=1}),
    -- Middle glow
    d.circle(light_x, light_y, light_r * 0.7, {fill="medium_glow", stroke=0.5, z=2}),
    -- Inner bright circle
    d.circle(light_x, light_y, light_r * 0.4, {fill="bright", z=3}),
  }, {z=5}),

  -- Street lamp post (vertical rectangle)
  d.rect(post_x, post_y, post_w, post_h, {z=10}),

  -- Lamp head (metal fixture)
  d.circle(lamp_head_x, lamp_head_y, lamp_head_r, {z=11}),

  -- Lamp bulb (small bright spot inside the head)
  d.circle(lamp_head_x, lamp_head_y + 2, 3, {fill="bright", z=12}),

  -- Ground details (maybe some pavement marks in the light)
  d.line(light_x - 10, ground - 5, light_x + 10, ground - 5, {stroke=0.8, z=8}),
  d.line(light_x - 12, ground + 5, light_x + 12, ground + 5, {stroke=0.8, z=8}),
  d.line(light_x - 8, ground + 15, light_x + 8, ground + 15, {stroke=0.8, z=8}),

  -- Lamp arm/bracket (angled support)
  d.line(post_x + post_w / 2, post_y + 10, lamp_head_x + 3, lamp_head_y - 2, {stroke=1.5, z=9}),

  -- Name
  d.text(cx, HEIGHT - 5, "Challenge 5: Lamp", {z=20}),
})

render_tree(tree)
