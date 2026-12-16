-- Challenge 2: Armchair with person sitting
-- A big comfortable armchair with someone in it

local d = require("dsl")

local cx = CX
local ground = GROUND

-- Armchair dimensions
local chair_x = cx - 40
local chair_y = ground - 90
local chair_w = 80
local chair_h = 60
local arm_w = 12
local arm_h = 35
local backrest_h = 70

-- Chair back outline (tall backrest)
local back_outline = {
  chair_x, chair_y + chair_h,                    -- bottom left
  chair_x, chair_y,                              -- top left of back
  chair_x + 5, chair_y - backrest_h + chair_h,  -- top back (slanted)
  chair_x + chair_w - 5, chair_y - backrest_h + chair_h,  -- top right of back (slanted)
  chair_x + chair_w, chair_y,                    -- top right of back seat
  chair_x + chair_w, chair_y + chair_h,         -- bottom right
}

-- Person sitting in chair
local person_x = cx - 8
local person_y = chair_y + 10
local person_head_x = person_x
local person_head_y = chair_y - 35

local tree = d.group({
  -- Armchair seat and back (single polygon outline)
  d.poly(back_outline),

  -- Left armrest
  d.rect(chair_x - arm_w, chair_y, arm_w, arm_h),

  -- Right armrest
  d.rect(chair_x + chair_w, chair_y, arm_w, arm_h),

  -- Person sitting: body
  d.rect(person_x - 8, person_y, 16, 25),

  -- Person's head
  d.circle(person_head_x, person_head_y, 9),

  -- Eyes
  d.dot(person_head_x - 4, person_head_y - 2, 2),
  d.dot(person_head_x + 4, person_head_y - 2, 2),

  -- Nose (small line)
  d.line(person_head_x, person_head_y + 1, person_head_x, person_head_y + 4),

  -- Smile
  d.line(person_head_x - 3, person_head_y + 5, person_head_x + 3, person_head_y + 5),

  -- Hair (messy lines)
  d.line(person_head_x - 8, person_head_y - 8, person_head_x - 5, person_head_y - 12),
  d.line(person_head_x, person_head_y - 10, person_head_x + 2, person_head_y - 13),
  d.line(person_head_x + 8, person_head_y - 8, person_head_x + 5, person_head_y - 12),

  -- Left leg visible
  d.line(person_x - 6, person_y + 25, person_x - 8, ground),
  d.line(person_x - 8, ground, person_x - 5, ground),  -- foot
  d.line(person_x - 5, ground, person_x - 6, person_y + 25),

  -- Right leg visible
  d.line(person_x + 6, person_y + 25, person_x + 8, ground),
  d.line(person_x + 8, ground, person_x + 5, ground),  -- foot
  d.line(person_x + 5, ground, person_x + 6, person_y + 25),

  -- Cushion texture (small wavy lines on seat)
  d.line(chair_x + 10, chair_y + 20, chair_x + 15, chair_y + 22),
  d.line(chair_x + 30, chair_y + 20, chair_x + 35, chair_y + 22),
  d.line(chair_x + 50, chair_y + 20, chair_x + 55, chair_y + 22),

  -- Name
  d.text(cx, HEIGHT - 5, "Challenge 2: Armchair"),
})

render_tree(tree)
