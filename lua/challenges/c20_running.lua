-- Challenge 20: Dog Running
-- The dog mid-stride with extended legs, tilted body, speed lines

local d = require("dsl")

local cx = CX
local ground = GROUND

-- Running dog dimensions (modified from standing pose)
local body_w = 50
local body_h = 35
local leg_w = 18
local leg_h = 38

-- Position: dog faces RIGHT, centered on canvas, tilted for running
local body_left = cx - body_w/2 - 5
local body_right = body_left + body_w
local body_top = ground - leg_h - body_h + 3  -- slightly lower, tilted
local body_bottom = body_top + body_h

-- Front legs extended forward (reaching)
local front_leg_left = body_left + 8
local front_leg_right = front_leg_left + leg_w
local front_leg_ground = ground + 2

-- Back legs extended backward (pushing)
local back_leg_left = body_right - leg_w - 8
local back_leg_right = body_right - 8
local back_leg_ground = ground + 3

-- Head: extends right, tilted for motion
local head_left = body_right - 3
local head_right = head_left + 20
local head_top = body_top - 12
local head_bottom = head_top + 30
local head_w = head_right - head_left
local head_h = head_bottom - head_top

-- Snout: extends right from head
local snout_left = head_right
local snout_top = head_top + 6
local snout_bottom = snout_top + 11
local snout_right = snout_left + 24

local tree = d.group({
  -- Speed lines behind the dog
  d.line(body_left - 20, body_top + 5, body_left - 5, body_top + 5, {stroke=1.5}),
  d.line(body_left - 22, body_top + 15, body_left - 3, body_top + 15, {stroke=1.5}),
  d.line(body_left - 18, body_top + 25, body_left - 2, body_top + 25, {stroke=1.2}),

  -- Front legs extended forward (running pose)
  d.poly({
    front_leg_left, body_bottom,
    front_leg_right, body_bottom,
    front_leg_right - 2, front_leg_ground,
    front_leg_left + 2, front_leg_ground,
  }),

  -- Back legs extended backward (pushing off)
  d.poly({
    back_leg_left, body_bottom,
    back_leg_right, body_bottom,
    back_leg_right - 2, back_leg_ground,
    back_leg_left + 2, back_leg_ground,
  }),

  -- Main body outline - tilted polygon for running motion
  d.poly({
    -- Front (left side)
    body_left, body_top + 5,
    body_left, body_bottom - 2,
    -- Front legs attachment
    front_leg_left - 1, body_bottom,
    front_leg_right + 1, body_bottom,
    -- Right side of body (tilted)
    body_right - 1, body_bottom,
    body_right, body_top + 8,
    -- Head attachment
    head_left, body_top - 5,
    head_left, head_top,
    -- Top of head
    head_right - 2, head_top,
    -- Snout attachment
    head_right - 1, snout_top + 1,
    -- Snout extends right
    snout_right, snout_top,
    snout_right, snout_bottom,
    -- Back from snout
    head_right + 1, snout_bottom - 1,
    -- Down rest of head
    head_right + 1, head_bottom,
    -- Back to body (neck)
    head_left + 2, head_bottom - 2,
    -- Down to back legs
    back_leg_right + 1, body_bottom,
    back_leg_left - 1, body_bottom,
    -- Back legs
    back_leg_left, body_bottom,
    body_left - 2, body_bottom - 2,
  }),

  -- Eye — single dot
  d.dot(head_left + head_w * 0.5, head_top + head_h * 0.3),

  -- Ears — two lines going up from top of head (wind-swept)
  d.line(head_left + 5, head_top - 2, head_left + 2, head_top - 18),
  d.line(head_left + 15, head_top - 1, head_left + 18, head_top - 20),

  -- Tail — line going up and back (wind effect)
  d.line(body_left - 2, body_top + 8, body_left - 15, body_top - 12),

  -- Mouth line (panting)
  d.line(snout_left + 3, snout_top + 4, snout_left + 8, snout_top + 2),

  -- Name
  d.text(cx, HEIGHT - 5, "Challenge 20: Dog Running"),
})

render_tree(tree)
