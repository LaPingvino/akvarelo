-- Challenge 9: Door Ajar
-- A half-open door with visible interior space and light

local d = require("dsl")

local cx = CX
local ground = GROUND

-- Door frame (wall)
local frame_left = 20
local frame_right = WIDTH - 20
local frame_top = 40
local frame_bottom = ground - 10
local frame_w = frame_right - frame_left
local frame_h = frame_bottom - frame_top

-- Door position (half-open)
local door_left = frame_left + 10
local door_top = frame_top
local door_w = 50
local door_h = frame_h
local door_bottom = door_top + door_h

-- Door gap (edge of open door visible)
local gap_x = door_left + door_w

-- Interior space (what we see through the gap)
local interior_left = gap_x + 1
local interior_right = frame_right - 5

local tree = d.group({
  -- Wall/frame around door
  d.rect(frame_left, frame_top, frame_w, frame_h),

  -- Frame border (darker outline)
  d.line(frame_left, frame_top, frame_right, frame_top, {stroke=2}),
  d.line(frame_left, frame_bottom, frame_right, frame_bottom, {stroke=2}),
  d.line(frame_left, frame_top, frame_left, frame_bottom, {stroke=2}),
  d.line(frame_right, frame_top, frame_right, frame_bottom, {stroke=2}),

  -- Door surface (front-facing panel)
  d.rect(door_left, door_top, door_w, door_h),

  -- Door grain/texture lines
  d.line(door_left + door_w/2, door_top + 5, door_left + door_w/2, door_bottom - 5, {stroke=1}),

  -- Door panel lines (detail)
  d.line(door_left + 10, door_top + 10, door_left + 10, door_top + door_h - 10, {stroke=0.8}),
  d.line(door_left + 30, door_top + 10, door_left + 30, door_top + door_h - 10, {stroke=0.8}),

  -- Door handle (small circle on right edge)
  d.circle(door_left + door_w - 5, ground - 35, 3),

  -- Door edge (visible thickness)
  d.line(gap_x, door_top, gap_x, frame_bottom, {stroke=2}),

  -- Interior space (shadows/hints of interior)
  -- Back wall inside
  d.rect(interior_left, frame_top, interior_right - interior_left, frame_h),

  -- Interior details (furniture/items silhouetted)
  -- Hint of a chair or furniture
  d.rect(interior_left + 8, ground - 40, 12, 30),

  -- Hint of a window/light source inside
  d.rect(interior_left + 25, frame_top + 15, 20, 25),

  -- Light rays coming through gap (lines suggesting illumination)
  d.line(gap_x + 1, frame_top + 20, gap_x + 15, frame_top + 15, {stroke=1}),
  d.line(gap_x + 1, frame_top + 40, gap_x + 18, frame_top + 35, {stroke=1}),
  d.line(gap_x + 1, frame_top + 60, gap_x + 12, frame_top + 55, {stroke=1}),

  -- Hinge on door (small circles marking hinge positions)
  d.circle(door_left + 3, door_top + 20, 2),
  d.circle(door_left + 3, ground - 20, 2),

  -- Wood texture shadow on door
  d.line(door_left + 5, door_top + 15, door_left + 5, door_bottom - 15, {stroke=0.5}),
  d.line(door_left + 25, door_top + 10, door_left + 25, door_bottom - 10, {stroke=0.5}),

  -- Name
  d.text(cx, HEIGHT - 5, "Challenge 9: Door"),
})

render_tree(tree)
