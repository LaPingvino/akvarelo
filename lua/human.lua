-- Human — child-drawing figure with the sticker's logic: thick rounded
-- outlines, big head, big shoes, colored jacket (char.colors.body).
-- Poses combine: standing / sitting / smoking / gesturing (substrings).

local d = require("dsl")

local cx = CX
local ground = GROUND
local f = char.features
local col = char.colors or {}
local body_col = col.body or "#c9b48c"
local accent = col.accent or "#7a2f2f"
local paper = "#f5f0e8"
local dark = "#3a2a18"

local pose = char.pose or "standing"
local sitting = string.find(pose, "sit") ~= nil
local smoking = string.find(pose, "smok") ~= nil
local gesturing = string.find(pose, "gestur") ~= nil
-- Walk cycle: "walk1" = left leg forward, "walk2" = right leg forward.
-- The video renderer alternates these automatically when a character
-- moves horizontally; screenplays never reference them directly.
local walk = 0
if string.find(pose, "walk1") then walk = 1 end
if string.find(pose, "walk2") then walk = 2 end

-- Size classes
local s = 1.0
if char.height_class == "short" then s = 0.88 end
if char.height_class == "tall" then s = 1.1 end
local ws = 1.0
if char.build == "slim" then ws = 0.86 end
if char.build == "stocky" then ws = 1.2 end

-- Vertical layout (from the ground up)
local shoe_h = 15 * s
local leg_h = 52 * s
local torso_h = 88 * s
local head_r = 27 * s

local leg_bottom = ground - shoe_h + 6 * s -- shoes overlap leg ends
local hip_y, shoulder_y, head_cy

if sitting then
  hip_y = ground - 62 * s
  shoulder_y = hip_y - torso_h
else
  hip_y = leg_bottom - leg_h
  shoulder_y = hip_y - torso_h
end
head_cy = shoulder_y - head_r + 8 * s -- head sits right on the shoulders

local sh_w = 30 * s * ws  -- half shoulder width
local hip_w = 37 * s * ws -- half hip width

local nodes = {}

-- == ARMS (behind the torso) ==
local arm_sw = 9 * s
local hand_r = 7.5 * s
local axl, axr = cx - sh_w + 3, cx + sh_w - 3
local ay = shoulder_y + 12 * s

local function arm(x1, y1, x2, y2)
  table.insert(nodes, d.line(x1, y1, x2, y2, {stroke_width=arm_sw}))
  table.insert(nodes, d.circle(x2, y2, hand_r, {fill=paper, stroke_width=3.5}))
end

local cig_hand_x, cig_hand_y = cx + head_r + 12 * s, head_cy + 10 * s

if sitting then
  -- Left hand rests forward on the knee/armrest
  arm(axl, ay, cx - sh_w - 14 * s, hip_y - 4 * s)
  if smoking then
    arm(axr, ay, cig_hand_x, cig_hand_y)
  else
    arm(axr, ay, cx + sh_w + 16 * s, hip_y - 4 * s)
  end
elseif gesturing then
  arm(axl, ay, cx - sh_w - 22 * s, ay + 30 * s)
  arm(axr, ay, cx + sh_w + 26 * s, ay - 26 * s) -- raised, making the point
elseif smoking then
  arm(axl, ay, cx - sh_w - 12 * s, ay + 34 * s)
  arm(axr, ay, cig_hand_x, cig_hand_y)
else
  arm(axl, ay, cx - sh_w - 12 * s, ay + 34 * s)
  arm(axr, ay, cx + sh_w + 12 * s, ay + 34 * s)
end

-- == LEGS + SHOES ==
if sitting then
  -- One child-drawing leg mass: thighs forward, shin down, big shoe
  local thigh_l = 46 * s
  local knee_x = cx + thigh_l
  table.insert(nodes, d.poly({
    cx - 6 * s, hip_y - 6 * s,
    knee_x, hip_y - 4 * s,
    knee_x, leg_bottom,
    knee_x - 20 * s, leg_bottom,
    knee_x - 20 * s, hip_y + 20 * s,
    cx - 6 * s, hip_y + 24 * s,
  }, {round=10, fill=body_col, stroke_width=4.5}))
  -- Big shoe pointing forward
  table.insert(nodes, d.poly({
    knee_x - 22 * s, leg_bottom,
    knee_x + 16 * s, leg_bottom,
    knee_x + 16 * s, leg_bottom + shoe_h,
    knee_x - 22 * s, leg_bottom + shoe_h,
  }, {round=7, fill=dark, stroke_width=3.5}))
elseif walk > 0 then
  -- Mid-stride: one leg swings forward, one trails back; both shoes
  -- point the walking direction (+x). walk1/walk2 swap which leads.
  local leg_w = 19 * s
  local lead = (walk == 1) and -1 or 1 -- which hip side leads
  for side = -1, 1, 2 do
    local fwd = (side == lead) and 16 * s or -14 * s
    local lx = cx + side * 6 * s - leg_w / 2
    table.insert(nodes, d.poly({
      lx, hip_y,
      lx + leg_w, hip_y,
      lx + leg_w + fwd, leg_bottom,
      lx + fwd, leg_bottom,
    }, {round=8, fill=body_col, stroke_width=4.5}))
    table.insert(nodes, d.poly({
      lx + fwd - 2 * s, leg_bottom,
      lx + fwd + leg_w + 14 * s, leg_bottom,
      lx + fwd + leg_w + 14 * s, leg_bottom + shoe_h,
      lx + fwd - 2 * s, leg_bottom + shoe_h,
    }, {round=7, fill=dark, stroke_width=3.5}))
  end
else
  local leg_w = 19 * s
  local gap = 5 * s
  for side = -1, 1, 2 do
    local lx = cx + side * (gap / 2) + (side < 0 and -leg_w or 0)
    table.insert(nodes, d.rect(lx, hip_y, leg_w, leg_bottom - hip_y, {fill=body_col, stroke_width=4.5}))
    -- Big shoes pointing outward
    local sx = (side < 0) and (lx - 13 * s) or lx
    table.insert(nodes, d.poly({
      sx, leg_bottom,
      sx + leg_w + 13 * s, leg_bottom,
      sx + leg_w + 13 * s, leg_bottom + shoe_h,
      sx, leg_bottom + shoe_h,
    }, {round=7, fill=dark, stroke_width=3.5}))
  end
end

-- == TORSO (the jacket) ==
table.insert(nodes, d.poly({
  cx - sh_w, shoulder_y,
  cx + sh_w, shoulder_y,
  cx + hip_w, hip_y + 10 * s,
  cx - hip_w, hip_y + 10 * s,
}, {round=15, fill=body_col, stroke_width=5}))

-- Jacket detail: two buttons
table.insert(nodes, d.dot(cx, shoulder_y + torso_h * 0.4, 2.5))
table.insert(nodes, d.dot(cx, shoulder_y + torso_h * 0.6, 2.5))

-- == HEAD ==
if char.head_shape == "long" or char.head_shape == "oval" then
  table.insert(nodes, d.oval(cx, head_cy, head_r * 0.88, head_r * 1.08, {fill=paper, stroke_width=5}))
elseif char.head_shape == "square" then
  table.insert(nodes, d.oval(cx, head_cy, head_r * 1.02, head_r * 0.92, {fill=paper, stroke_width=5}))
else
  table.insert(nodes, d.circle(cx, head_cy, head_r, {fill=paper, stroke_width=5}))
end

-- == FACE ==
local eye_y = head_cy - 4 * s
table.insert(nodes, d.dot(cx - 9 * s, eye_y, 3.4 * s))
table.insert(nodes, d.dot(cx + 9 * s, eye_y, 3.4 * s))

-- Smile (slight curve made of two strokes)
local mouth_y = head_cy + 12 * s
if not f.mustache then
  table.insert(nodes, d.line(cx - 7 * s, mouth_y - 1, cx, mouth_y + 2, {stroke_width=3}))
  table.insert(nodes, d.line(cx, mouth_y + 2, cx + 7 * s, mouth_y - 1, {stroke_width=3}))
end

if f.mustache then
  -- Proper thick handlebar
  table.insert(nodes, d.line(cx - 2, head_cy + 8 * s, cx - 14 * s, head_cy + 12 * s, {stroke_width=4.5}))
  table.insert(nodes, d.line(cx + 2, head_cy + 8 * s, cx + 14 * s, head_cy + 12 * s, {stroke_width=4.5}))
  -- Smile peeking under it
  table.insert(nodes, d.line(cx - 4 * s, mouth_y + 4, cx + 4 * s, mouth_y + 4, {stroke_width=2.5}))
end

if f.blindfold then
  -- Mind-reader's blindfold: dark band across the eyes, knot ties behind
  table.insert(nodes, d.rect(cx - head_r * 0.95, eye_y - 6 * s, head_r * 1.9, 12 * s, {fill=dark, stroke_width=3}))
  table.insert(nodes, d.line(cx + head_r * 0.9, eye_y - 2, cx + head_r * 1.25, eye_y - 8 * s, {stroke_width=2.5}))
  table.insert(nodes, d.line(cx + head_r * 0.9, eye_y + 2, cx + head_r * 1.3, eye_y + 4 * s, {stroke_width=2.5}))
end

if f.glasses and not f.blindfold then
  table.insert(nodes, d.circle(cx - 9 * s, eye_y, 7 * s, {no_fill=true, stroke_width=2.5}))
  table.insert(nodes, d.circle(cx + 9 * s, eye_y, 7 * s, {no_fill=true, stroke_width=2.5}))
  table.insert(nodes, d.line(cx - 2 * s, eye_y - 2, cx + 2 * s, eye_y - 2, {stroke_width=2.5}))
end

if f.beard then
  table.insert(nodes, d.oval(cx, head_cy + head_r * 0.72, 11 * s, 9 * s, {fill="#8a7a68", stroke_width=3}))
end

if f.hat then
  local brim_y = head_cy - head_r * 0.72
  table.insert(nodes, d.line(cx - head_r - 10 * s, brim_y, cx + head_r + 10 * s, brim_y, {stroke_width=4.5}))
  table.insert(nodes, d.poly({
    cx - head_r * 0.72, brim_y,
    cx + head_r * 0.72, brim_y,
    cx + head_r * 0.6, brim_y - 26 * s,
    cx - head_r * 0.6, brim_y - 26 * s,
  }, {round=8, fill=dark, stroke_width=4}))
end

if f.hat_lady then
  -- Small tilted lady's hat with a flower, in the accent color
  local hy = head_cy - head_r * 0.82
  table.insert(nodes, d.oval(cx + 4 * s, hy, head_r * 0.95, 8 * s, {fill=accent, stroke_width=3.5}))
  table.insert(nodes, d.oval(cx + 8 * s, hy - 9 * s, head_r * 0.5, 9 * s, {fill=accent, stroke_width=3}))
  table.insert(nodes, d.dot(cx - head_r * 0.5 + 4 * s, hy - 2, 4 * s))
end

if f.bow_tie then
  local by = shoulder_y + 4 * s
  local bs = 9 * s
  table.insert(nodes, d.poly({cx - 1, by, cx - bs, by - bs * 0.7, cx - bs, by + bs * 0.7}, {fill=accent, stroke_width=2.5}))
  table.insert(nodes, d.poly({cx + 1, by, cx + bs, by - bs * 0.7, cx + bs, by + bs * 0.7}, {fill=accent, stroke_width=2.5}))
  table.insert(nodes, d.dot(cx, by, 2.5))
end

if f.cigarette and smoking then
  -- Cigarette held in the raised hand, glowing tip
  table.insert(nodes, d.line(cig_hand_x + 2, cig_hand_y - 2, cig_hand_x + 16 * s, cig_hand_y - 12 * s, {stroke_width=3}))
  table.insert(nodes, d.dot(cig_hand_x + 17 * s, cig_hand_y - 13 * s, 2.8))
elseif f.cigarette then
  -- Resting in the mouth corner
  table.insert(nodes, d.line(cx + 8 * s, mouth_y, cx + 24 * s, mouth_y - 5 * s, {stroke_width=3}))
  table.insert(nodes, d.dot(cx + 25 * s, mouth_y - 6 * s, 2.5))
end

-- Name (gallery only)
if not IN_SCENE then
  table.insert(nodes, d.text(cx, HEIGHT - 5, char.name))
end

render_tree(d.group(nodes))
