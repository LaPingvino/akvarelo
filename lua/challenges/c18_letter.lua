-- Challenge 18: Letter/Envelope
-- Close-up of hands holding an envelope with visible writing

local d = require("dsl")

local cx = CX
local ground = GROUND

-- Envelope dimensions
local envelope_left = cx - 35
local envelope_right = cx + 35
local envelope_top = ground - 80
local envelope_bottom = ground - 20

local envelope_w = envelope_right - envelope_left
local envelope_h = envelope_bottom - envelope_top

-- Envelope flap
local flap_peak_x = cx
local flap_peak_y = envelope_top - 15

-- Hands
local left_hand_x = cx - 45
local left_hand_y = ground - 25

local right_hand_x = cx + 45
local right_hand_y = ground - 20

local tree = d.group({
  -- Left hand outline
  d.poly({
    left_hand_x - 8, left_hand_y - 15,
    left_hand_x + 5, left_hand_y - 20,
    left_hand_x + 10, left_hand_y - 15,
    left_hand_x + 12, left_hand_y,
    left_hand_x + 8, left_hand_y + 8,
    left_hand_x - 5, left_hand_y + 10,
    left_hand_x - 10, left_hand_y + 2,
  }),

  -- Left hand fingers
  d.line(left_hand_x - 5, left_hand_y - 18, left_hand_x - 8, left_hand_y - 25),
  d.line(left_hand_x + 3, left_hand_y - 22, left_hand_x + 2, left_hand_y - 30),

  -- Right hand outline
  d.poly({
    right_hand_x - 10, right_hand_y - 15,
    right_hand_x - 8, right_hand_y - 20,
    right_hand_x + 5, right_hand_y - 18,
    right_hand_x + 12, right_hand_y,
    right_hand_x + 10, right_hand_y + 8,
    right_hand_x, right_hand_y + 10,
    right_hand_x - 8, right_hand_y + 2,
  }),

  -- Right hand fingers
  d.line(right_hand_x + 5, right_hand_y - 22, right_hand_x + 8, right_hand_y - 30),
  d.line(right_hand_x + 10, right_hand_y - 18, right_hand_x + 15, right_hand_y - 28),

  -- Envelope body (rectangle)
  d.rect(envelope_left, envelope_top, envelope_w, envelope_h),

  -- Envelope flap (triangle)
  d.poly({
    envelope_left, envelope_top,
    envelope_right, envelope_top,
    flap_peak_x, flap_peak_y,
  }),

  -- Writing lines on envelope (horizontal lines suggesting text)
  d.line(envelope_left + 5, envelope_top + 20, envelope_right - 5, envelope_top + 20, {stroke=0.8}),
  d.line(envelope_left + 5, envelope_top + 32, envelope_right - 5, envelope_top + 32, {stroke=0.8}),
  d.line(envelope_left + 5, envelope_top + 44, envelope_right - 10, envelope_top + 44, {stroke=0.8}),

  -- Envelope flap closure seam
  d.line(flap_peak_x, flap_peak_y, flap_peak_x, envelope_top),

  -- Envelope stamp area (small rectangle on flap)
  d.rect(envelope_right - 15, envelope_top + 3, 10, 8, {fill="light"}),

  -- Name
  d.text(cx, HEIGHT - 5, "Challenge 18: Letter"),
})

render_tree(tree)
