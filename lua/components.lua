-- components.lua — Reusable background and prop components
-- Simple wobbly child's-drawing style

local d = require("dsl")

local components = {}

-- warm_room(x, y, w, h)
-- Interior: wall, floor line, maybe a baseboard
function components.warm_room(x, y, w, h)
  return d.group({
    -- Back wall
    d.rect(x, y, w, h),
    -- Floor line (horizontal)
    d.line(x, y + h - 10, x + w, y + h - 10),
    -- Baseboard (short rect at bottom)
    d.rect(x, y + h - 8, w, 6)
  })
end

-- window(x, y, w, h)
-- A window with cross frame (panes visible)
function components.window(x, y, w, h)
  return d.group({
    -- Outer frame
    d.rect(x, y, w, h),
    -- Vertical divider
    d.line(x + w*0.5, y, x + w*0.5, y + h),
    -- Horizontal divider
    d.line(x, y + h*0.5, x + w, y + h*0.5)
  })
end

-- door(x, y, w, h)
-- A simple door with handle
function components.door(x, y, w, h)
  return d.group({
    -- Door frame/panel
    d.rect(x, y, w, h),
    -- Door handle (small circle on right side)
    d.circle(x + w - 8, y + h*0.5, 3)
  })
end

-- table_prop(x, y, w, h)
-- A table: top surface + two legs
function components.table_prop(x, y, w, h)
  return d.group({
    -- Tabletop (rectangle at top)
    d.rect(x, y, w, h * 0.3),
    -- Left leg
    d.line(x + w*0.2, y + h*0.3, x + w*0.2, y + h),
    -- Right leg
    d.line(x + w*0.8, y + h*0.3, x + w*0.8, y + h)
  })
end

-- chair(x, y, w, h)
-- A chair: seat + back + legs
function components.chair(x, y, w, h)
  return d.group({
    -- Seat (rectangle)
    d.rect(x, y + h*0.6, w, h*0.2),
    -- Back (tall rectangle behind seat)
    d.rect(x + w*0.15, y, w*0.7, h*0.6),
    -- Left leg
    d.line(x + w*0.2, y + h*0.8, x + w*0.2, y + h),
    -- Right leg
    d.line(x + w*0.8, y + h*0.8, x + w*0.8, y + h)
  })
end

-- lamp(x, y)
-- A standing lamp: pole + bulb blob
function components.lamp(x, y)
  return d.group({
    -- Pole (vertical line)
    d.line(x, y, x, y - 30),
    -- Bulb (circle at top)
    d.circle(x, y - 35, 5)
  })
end

-- cobblestone(x, y, w, h)
-- Cobblestone ground pattern: grid of small rectangles
function components.cobblestone(x, y, w, h)
  local children = {}
  local stone_w = 15
  local stone_h = 12

  for ix = 0, 9 do
    for iy = 0, 3 do
      local sx = x + ix * stone_w
      local sy = y + iy * stone_h
      if sx < x + w and sy < y + h then
        table.insert(children, d.rect(sx, sy, stone_w - 2, stone_h - 2))
      end
    end
  end

  return d.group(children)
end

-- sky(x, y, w, h)
-- Empty sky area: just a horizon line
function components.sky(x, y, w, h)
  return d.group({
    -- Horizon line (separates sky from ground)
    d.line(x, y + h*0.6, x + w, y + h*0.6)
  })
end

-- building(x, y, w, h, floors)
-- A rough building with window marks per floor
function components.building(x, y, w, h, floors)
  floors = floors or 3
  local children = {}

  -- Main building outline
  table.insert(children, d.rect(x, y, w, h))

  -- Door at base
  table.insert(children, d.rect(x + w*0.35, y + h - 20, w*0.3, 20))

  -- Windows per floor
  local floor_h = h / floors
  for f = 1, floors do
    local floor_y = y + (f - 1) * floor_h
    -- Left window
    table.insert(children, d.rect(x + 10, floor_y + floor_h*0.3, 15, 12))
    -- Right window
    table.insert(children, d.rect(x + w - 25, floor_y + floor_h*0.3, 15, 12))
  end

  return d.group(children)
end

-- tree(x, y, h)
-- A simple tree: trunk line + blob top
function components.tree(x, y, h)
  return d.group({
    -- Trunk (vertical line)
    d.line(x, y, x, y + h),
    -- Tree top (blob as circle)
    d.circle(x, y - h*0.3, h*0.4)
  })
end

-- ============================================================
-- Scene-scale components (designed for 1920x1080 sets, but all
-- proportional to the x,y,w,h box you give them)
-- ============================================================

-- Palette for interiors — muted, warm, like old paper
components.colors = {
  wall     = "#dcc9a5",
  wall_dark= "#c9b48c",
  wood     = "#9a7048",
  wood_dark= "#6e4c2c",
  dark     = "#3a2a18",
  fire     = "#e8952e",
  fire_hot = "#f2c14e",
  night    = "#39445e",
  fabric   = "#a34f3a",
  fabric2  = "#5e6e4f",
  paper    = "#e8dcc8",
  brass    = "#c9a34e",
}
local C = components.colors

-- fireplace(x, y, w, h) — hearth with mantel, flames, clock.
-- y is the TOP of the mantel; the hearth reaches down to y+h.
function components.fireplace(x, y, w, h)
  local mantel_h = h * 0.06
  local open_x = x + w * 0.15
  local open_w = w * 0.7
  local open_y = y + h * 0.18
  local open_h = h - (open_y - y)
  local fb = open_y + open_h          -- fire base
  local cxm = x + w / 2
  return d.group({
    -- Chimney breast (brick surround)
    d.rect(x, y + mantel_h, w, h - mantel_h, {fill=C.wall_dark}),
    -- Mantel shelf
    d.rect(x - w*0.06, y, w * 1.12, mantel_h, {fill=C.wood}),
    -- Opening (dark)
    d.rect(open_x, open_y, open_w, open_h, {fill=C.dark}),
    -- Logs
    d.rect(open_x + open_w*0.15, fb - open_h*0.12, open_w*0.7, open_h*0.1, {fill=C.wood_dark}),
    -- Flames — jagged polys, the boil makes them flicker
    d.poly({
      open_x + open_w*0.2, fb - open_h*0.1,
      open_x + open_w*0.3, fb - open_h*0.55,
      open_x + open_w*0.38, fb - open_h*0.35,
      open_x + open_w*0.42, fb - open_h*0.1,
    }, {fill=C.fire, no_stroke=true}),
    d.poly({
      open_x + open_w*0.38, fb - open_h*0.1,
      open_x + open_w*0.5, fb - open_h*0.75,
      open_x + open_w*0.62, fb - open_h*0.3,
      open_x + open_w*0.58, fb - open_h*0.1,
    }, {fill=C.fire_hot, no_stroke=true}),
    d.poly({
      open_x + open_w*0.55, fb - open_h*0.1,
      open_x + open_w*0.68, fb - open_h*0.5,
      open_x + open_w*0.78, fb - open_h*0.15,
    }, {fill=C.fire, no_stroke=true}),
    -- Clock on the mantel
    d.circle(cxm, y - h*0.09, h*0.07, {fill=C.paper}),
    d.line(cxm, y - h*0.09, cxm, y - h*0.13),
    d.line(cxm, y - h*0.09, cxm + h*0.03, y - h*0.08),
  })
end

-- armchair(x, y, w, h, facing) — a fat comfy armchair.
-- x,y = top-left of the whole chair box; facing "right" or "left"
-- (the open side, where the sitter's legs go).
function components.armchair(x, y, w, h, facing)
  local seat_y = y + h * 0.55
  local back_w = w * 0.3
  local arm_w = w * 0.2
  local back_x = (facing == "left") and (x + w - back_w) or x
  local front_x = (facing == "left") and x or (x + w - arm_w)
  return d.group({
    -- Backrest: rounded top block on the back side
    d.oval(back_x + back_w/2, y + h*0.18, back_w/2, h*0.16, {fill=C.fabric}),
    d.rect(back_x, y + h*0.18, back_w, h*0.72, {fill=C.fabric}),
    -- Seat base
    d.rect(x, seat_y, w, h * 0.45, {fill=C.fabric}),
    -- Front armrest with rounded top
    d.oval(front_x + arm_w/2, y + h*0.48, arm_w/2, h*0.07, {fill=C.fabric}),
    d.rect(front_x, y + h*0.48, arm_w, h*0.35, {fill=C.fabric}),
    -- Cushion line on the seat
    d.line(x + w*0.2, seat_y + h*0.1, x + w*0.8, seat_y + h*0.1, {stroke_width=2.5}),
  })
end

-- bookshelf(x, y, w, h) — shelves crammed with book spines
function components.bookshelf(x, y, w, h)
  local children = {
    d.rect(x, y, w, h, {fill=C.wood}),
  }
  local shelves = 4
  local shelf_h = h / shelves
  -- Deterministic pseudo-random book heights/colors
  local cols = {C.fabric, C.fabric2, C.brass, C.wood_dark, C.paper}
  local n = 0
  for s = 0, shelves - 1 do
    local sy = y + s * shelf_h
    table.insert(children, d.line(x, sy + shelf_h, x + w, sy + shelf_h))
    local bx = x + w * 0.06
    while bx < x + w * 0.9 do
      n = n + 1
      local bw = w * (0.05 + 0.03 * ((n * 7) % 3))
      local bh = shelf_h * (0.6 + 0.1 * ((n * 5) % 3))
      table.insert(children, d.rect(bx, sy + shelf_h - bh, bw, bh, {fill=cols[(n % #cols) + 1]}))
      bx = bx + bw + w * 0.012
    end
  end
  return d.group(children)
end

-- window_rain(x, y, w, h) — night window with rain outside and curtains
function components.window_rain(x, y, w, h)
  local children = {
    -- Night outside
    d.rect(x, y, w, h, {fill=C.night}),
    -- Rain: diagonal dashes (boil makes them fall)
    }
  for i = 0, 5 do
    for j = 0, 3 do
      local rx = x + w * (0.12 + 0.15 * i)
      local ry = y + h * (0.1 + 0.24 * j)
      table.insert(children, d.line(rx, ry, rx - w*0.05, ry + h*0.1, {stroke="#8fa3c8", stroke_width=2.5}))
    end
  end
  -- Frame + cross
  table.insert(children, d.rect(x, y, w, h, {no_fill=true}))
  table.insert(children, d.line(x + w/2, y, x + w/2, y + h))
  table.insert(children, d.line(x, y + h/2, x + w, y + h/2))
  -- Curtains
  table.insert(children, d.rect(x - w*0.14, y - h*0.06, w*0.16, h*1.12, {fill=C.fabric}))
  table.insert(children, d.rect(x + w*0.98, y - h*0.06, w*0.16, h*1.12, {fill=C.fabric}))
  table.insert(children, d.line(x - w*0.18, y - h*0.06, x + w*1.18, y - h*0.06, {stroke_width=4}))
  return d.group(children)
end

-- standing_lamp(x, y, h) — floor lamp with warm glow; y = floor
function components.standing_lamp(x, y, h)
  return d.group({
    -- Glow halo centered on the shade (soft circle, no stroke)
    d.circle(x, y - h*0.68, h*0.2, {fill="#f2d98c", no_stroke=true}),
    -- Pole
    d.line(x, y, x, y - h*0.62),
    -- Base
    d.rect(x - h*0.09, y - h*0.02, h*0.18, h*0.02, {fill=C.wood_dark}),
    -- Shade (trapezoid)
    d.poly({
      x - h*0.08, y - h*0.75,
      x + h*0.08, y - h*0.75,
      x + h*0.12, y - h*0.62,
      x - h*0.12, y - h*0.62,
    }, {fill=C.brass}),
  })
end

-- rug(x, y, w, h) — oval rug on the floor
function components.rug(x, y, w, h)
  return d.group({
    d.oval(x + w/2, y + h/2, w/2, h/2, {fill=C.fabric2}),
    d.oval(x + w/2, y + h/2, w*0.36, h*0.32, {no_fill=true}),
  })
end

-- side_table(x, y, w, h) — small round table; y = floor, h = height
function components.side_table(x, y, w, h)
  return d.group({
    d.line(x + w/2, y - h, x + w/2, y),
    d.oval(x + w/2, y - h, w/2, h*0.14, {fill=C.wood}),
    d.line(x + w*0.25, y, x + w*0.4, y - h*0.5),
    d.line(x + w*0.75, y, x + w*0.6, y - h*0.5),
  })
end

-- drinking_glass(x, y, h) — small glass sitting on something; y = base
function components.drinking_glass(x, y, h)
  return d.group({
    d.poly({
      x - h*0.3, y - h,
      x + h*0.3, y - h,
      x + h*0.22, y,
      x - h*0.22, y,
    }, {fill="#c8d8e0"}),
    d.line(x - h*0.26, y - h*0.55, x + h*0.26, y - h*0.55, {stroke_width=1.5}),
  })
end

-- picture_frame(x, y, w, h) — framed picture with a tiny doodle inside
function components.picture_frame(x, y, w, h)
  return d.group({
    d.rect(x, y, w, h, {fill=C.paper}),
    d.rect(x - w*0.06, y - h*0.06, w*1.12, h*1.12, {no_fill=true, stroke_width=4}),
    -- tiny landscape doodle
    d.line(x + w*0.1, y + h*0.7, x + w*0.4, y + h*0.4),
    d.line(x + w*0.4, y + h*0.4, x + w*0.7, y + h*0.65),
    d.circle(x + w*0.75, y + h*0.25, h*0.1, {no_fill=true}),
  })
end

-- rowhouse(x, y, w, h, floors) — scene-scale terraced house/shop.
-- x,y = top-left; proportional windows and a door. Give it a fill via
-- the `col` arg (defaults to wall) so a row can vary tone.
function components.rowhouse(x, y, w, h, floors, col)
  floors = floors or 3
  col = col or C.wall_dark
  local children = {
    -- Body
    d.rect(x, y + h*0.12, w, h*0.88, {fill=col}),
    -- Roof (flat parapet cap)
    d.rect(x - w*0.04, y + h*0.06, w*1.08, h*0.08, {fill=C.wood_dark}),
    -- Door at street level
    d.rect(x + w*0.38, y + h - h*0.24, w*0.24, h*0.24, {fill=C.wood_dark}),
    d.circle(x + w*0.57, y + h - h*0.12, w*0.02, {fill=C.brass}),
  }
  -- Windows: one per floor on each side, proportional
  local floor_h = (h*0.88 - h*0.28) / floors
  for fl = 0, floors - 1 do
    local wy = y + h*0.2 + fl * floor_h
    table.insert(children, d.rect(x + w*0.12, wy, w*0.22, floor_h*0.55, {fill=C.paper}))
    table.insert(children, d.line(x + w*0.23, wy, x + w*0.23, wy + floor_h*0.55, {stroke_width=2}))
    table.insert(children, d.rect(x + w*0.66, wy, w*0.22, floor_h*0.55, {fill=C.paper}))
    table.insert(children, d.line(x + w*0.77, wy, x + w*0.77, wy + floor_h*0.55, {stroke_width=2}))
  end
  return d.group(children)
end

-- pawnbroker_balls(cx, y, r) — the lombardisto emblem: three brass balls
-- on a bracket. cx = center, y = top (bracket bar), r = ball radius.
function components.pawnbroker_balls(cx, y, r)
  local drop = r * 2.2
  return d.group({
    -- Bracket bar off the wall
    d.line(cx - r*2.6, y, cx + r*2.6, y, {stroke_width=5}),
    d.line(cx - r*2.6, y, cx - r*2.6, y - r*0.8, {stroke_width=4}),
    -- Three hanging balls (classic 2-over, 1-under triangle)
    d.line(cx - r*1.5, y, cx - r*1.5, y + drop*0.7, {stroke_width=3}),
    d.line(cx + r*1.5, y, cx + r*1.5, y + drop*0.7, {stroke_width=3}),
    d.line(cx, y, cx, y + drop*1.3, {stroke_width=3}),
    d.circle(cx - r*1.5, y + drop*0.7 + r, r, {fill=C.brass, stroke_width=4}),
    d.circle(cx + r*1.5, y + drop*0.7 + r, r, {fill=C.brass, stroke_width=4}),
    d.circle(cx,        y + drop*1.3 + r, r, {fill=C.brass, stroke_width=4}),
  })
end

-- wall_chart(x, y, w, h) — a framed sales chart with a rising black
-- zigzag line ("diknigra zigzaga streko"). y = top-left.
function components.wall_chart(x, y, w, h)
  return d.group({
    -- Paper
    d.rect(x, y, w, h, {fill=C.paper}),
    -- Frame
    d.rect(x - w*0.03, y - h*0.05, w*1.06, h*1.1, {no_fill=true, stroke_width=4}),
    -- Axes
    d.line(x + w*0.1, y + h*0.15, x + w*0.1, y + h*0.85, {stroke_width=2.5}),
    d.line(x + w*0.1, y + h*0.85, x + w*0.9, y + h*0.85, {stroke_width=2.5}),
    -- The thick rising zigzag — climbs toward the top-right
    d.poly({
      x + w*0.12, y + h*0.78,
      x + w*0.28, y + h*0.62,
      x + w*0.42, y + h*0.68,
      x + w*0.58, y + h*0.44,
      x + w*0.72, y + h*0.5,
      x + w*0.9,  y + h*0.2,
    }, {no_fill=true, stroke="#1a1a1c", stroke_width=6, round=8}),
  })
end

-- interior_room(w, h, floor_frac) — wall + floor base for interiors
function components.interior_room(w, h, floor_frac)
  floor_frac = floor_frac or 0.88
  local floor_y = h * floor_frac
  return d.group({
    -- Wall
    d.rect(-20, -20, w + 40, floor_y + 20, {fill=C.wall, no_stroke=true}),
    -- Floor
    d.rect(-20, floor_y, w + 40, h - floor_y + 20, {fill=C.wood, no_stroke=true}),
    -- Floor line + baseboard
    d.line(-10, floor_y, w + 10, floor_y),
    -- Floorboard hints
    d.line(w*0.2, floor_y + (h-floor_y)*0.4, w*0.35, floor_y + (h-floor_y)*0.4, {stroke_width=2}),
    d.line(w*0.55, floor_y + (h-floor_y)*0.7, w*0.75, floor_y + (h-floor_y)*0.7, {stroke_width=2}),
    d.line(w*0.8, floor_y + (h-floor_y)*0.3, w*0.9, floor_y + (h-floor_y)*0.3, {stroke_width=2}),
  })
end

-- cafe_chair(cx, floor_y, seat_h, back_h, facing) — a light bentwood
-- chair for a seated figure. cx = seat centre x, floor_y = floor line.
-- facing "left"/"right" = which way the backrest leans (behind sitter).
function components.cafe_chair(cx, floor_y, seat_h, back_h, facing)
  facing = facing or "right"
  local half = seat_h * 0.62
  local dir = (facing == "left") and -1 or 1
  local back_x = cx - dir * half
  local top_y = floor_y - seat_h - back_h
  return d.group({
    -- Back upright up to the curved back
    d.line(back_x, floor_y, back_x, top_y, {stroke_width=5}),
    d.line(back_x + dir*half*0.4, floor_y - seat_h,
           back_x + dir*half*0.4, top_y + back_h*0.2, {stroke_width=4}),
    -- Curved bentwood top rail
    d.oval(back_x + dir*half*0.2, top_y + back_h*0.1,
           half*0.5, back_h*0.28, {no_fill=true, stroke_width=5}),
    -- Seat
    d.oval(cx, floor_y - seat_h, half, seat_h*0.22, {fill=C.wood}),
    -- Front legs
    d.line(cx - half*0.7, floor_y - seat_h, cx - half*0.7, floor_y, {stroke_width=5}),
    d.line(cx + half*0.7, floor_y - seat_h, cx + half*0.7, floor_y, {stroke_width=5}),
  })
end

-- round_table(cx, floor_y, top_r, h) — small round pedestal cafe table
function components.round_table(cx, floor_y, top_r, h)
  local top_y = floor_y - h
  return d.group({
    -- Pedestal
    d.rect(cx - top_r*0.08, top_y, top_r*0.16, h, {fill=C.wood_dark}),
    -- Splayed foot
    d.line(cx - top_r*0.4, floor_y, cx + top_r*0.4, floor_y, {stroke_width=5}),
    -- Table top (oval)
    d.oval(cx, top_y, top_r, top_r*0.28, {fill=C.wood}),
    d.oval(cx, top_y, top_r, top_r*0.28, {no_fill=true, stroke_width=5}),
  })
end

-- teacup(cx, y, r) — small cup with saucer and handle; y = base
function components.teacup(cx, y, r)
  return d.group({
    d.oval(cx, y, r*1.4, r*0.35, {fill=C.paper}),               -- saucer
    d.rect(cx - r*0.7, y - r*0.95, r*1.4, r*0.9, {fill=C.paper}), -- cup body
    d.oval(cx, y - r*0.95, r*0.7, r*0.2, {fill="#c9a37a"}),      -- tea surface
    d.oval(cx + r*1.0, y - r*0.5, r*0.35, r*0.35, {no_fill=true, stroke_width=4}), -- handle
  })
end

-- frontdoor(x, y, w, h, open) — a panelled front door with surround,
-- number plate, letter slot and handle. x,y = top-left of the door leaf;
-- w,h = door leaf size. If `open` is truthy the leaf swings to reveal a
-- dark hallway (for the housewife standing in the doorway).
function components.frontdoor(x, y, w, h, open)
  local children = {
    -- Surround / architrave around the opening
    d.rect(x - w*0.16, y - h*0.06, w*1.32, h*1.06 + w*0.16, {fill=C.wall_dark}),
    -- The dark opening behind the leaf
    d.rect(x, y, w, h, {fill=C.dark}),
  }
  if open then
    -- Door swung inward: a narrow leaf hinged on the left, hall in shadow
    table.insert(children, d.rect(x, y, w*0.24, h, {fill=C.wood_dark}))
  else
    -- Closed panelled leaf
    table.insert(children, d.rect(x, y, w, h, {fill=C.wood}))
    -- Two upper + two lower recessed panels
    table.insert(children, d.rect(x + w*0.14, y + h*0.08, w*0.3, h*0.34, {no_fill=true, stroke_width=3}))
    table.insert(children, d.rect(x + w*0.56, y + h*0.08, w*0.3, h*0.34, {no_fill=true, stroke_width=3}))
    table.insert(children, d.rect(x + w*0.14, y + h*0.5, w*0.3, h*0.38, {no_fill=true, stroke_width=3}))
    table.insert(children, d.rect(x + w*0.56, y + h*0.5, w*0.3, h*0.38, {no_fill=true, stroke_width=3}))
    -- Letter slot
    table.insert(children, d.rect(x + w*0.34, y + h*0.46, w*0.32, h*0.03, {fill=C.brass}))
    -- Knob
    table.insert(children, d.circle(x + w*0.84, y + h*0.55, w*0.05, {fill=C.brass}))
  end
  -- Number plate on the surround
  table.insert(children, d.rect(x + w*0.34, y - h*0.02, w*0.32, h*0.06, {fill=C.paper}))
  return d.group(children)
end

-- hedge(x, y, w, h) — a low tended hedge / shrub row: a rounded green
-- mass with a few scalloped bumps along the top. y = top of the hedge.
function components.hedge(x, y, w, h)
  local children = {
    d.rect(x, y + h*0.3, w, h*0.7, {fill=C.fabric2}),
  }
  local bumps = 6
  local bw = w / bumps
  for i = 0, bumps - 1 do
    table.insert(children, d.oval(x + bw*(i+0.5), y + h*0.32, bw*0.62, h*0.36, {fill=C.fabric2}))
  end
  return d.group(children)
end

-- bunting(x, y, w, n) — a sagging string of triangular festival flags,
-- the universal "fair / celebration" signal. y = the height of the two
-- endpoints; the middle sags. n = number of flags, alternating colours.
function components.bunting(x, y, w, n)
  local children = {}
  local sag = w * 0.03
  -- sagging string (shallow parabola approximated by a poly)
  local sp = {}
  local steps = 10
  for i = 0, steps do
    local t = i / steps
    local sx = x + w * t
    local sy = y + sag * (1 - (2*t - 1)^2)
    table.insert(sp, sx); table.insert(sp, sy)
  end
  table.insert(children, d.poly(sp, {no_fill=true, stroke_width=3}))
  local cols = {C.fabric, C.brass, C.fabric2, C.fire}
  local fw = w / n
  for i = 0, n - 1 do
    local t = (i + 0.5) / n
    local fx = x + w * t
    local fy = y + sag * (1 - (2*t - 1)^2)
    local col = cols[(i % #cols) + 1]
    table.insert(children, d.poly(
      {fx - fw*0.42, fy, fx + fw*0.42, fy, fx, fy + w*0.035},
      {fill=col, round=4, stroke_width=2}))
  end
  return d.group(children)
end

-- gas_ring(cx, y, r) — a gas burner ring with blue flame tongues, seen
-- slightly from above. y = the surface it sits on (its top). Draw a pot
-- on top separately.
function components.gas_ring(cx, y, r)
  local flame = "#5a8fb0"
  local flame_hot = "#8fc0d8"
  local children = {
    d.oval(cx, y, r, r*0.34, {fill=C.dark}),           -- black burner base
    d.oval(cx, y - r*0.06, r*0.62, r*0.20, {fill=C.wall_dark}), -- metal ring
  }
  -- ring of flame tongues
  local n = 8
  for i = 0, n - 1 do
    local a = math.pi * 2 * i / n
    local fx = cx + math.cos(a) * r*0.58
    local fy = y - r*0.06 + math.sin(a) * r*0.16
    table.insert(children, d.poly(
      {fx - r*0.06, fy, fx + r*0.06, fy, fx, fy - r*0.22},
      {fill=flame, round=3, no_stroke=true}))
    table.insert(children, d.line(fx, fy, fx, fy - r*0.12, {stroke=flame_hot, stroke_width=2}))
  end
  return d.group(children)
end

-- produce_basket(x, floor_y, w, kind) — a woven market basket sitting on
-- the floor (or counter) with a heaped mound of produce. x = left edge,
-- floor_y = where the basket rests, w = basket width. kind = "carrots",
-- "onions", "cabbages" or "potatoes".
function components.produce_basket(x, floor_y, w, kind)
  local h = w * 0.42
  local top = floor_y - h
  local children = {
    -- basket body: trapezoid, wider at the rim
    d.poly({x - w*0.12, floor_y, x + w*1.12, floor_y, x + w, top, x, top},
           {fill=C.wood, round=6}),
    -- rim
    d.oval(x + w*0.5, top, w*0.62, h*0.16, {fill=C.wood_dark}),
    -- weave hint
    d.line(x - w*0.06, floor_y - h*0.4, x + w*1.06, floor_y - h*0.4, {stroke_width=2}),
    d.line(x - w*0.02, floor_y - h*0.7, x + w*1.02, floor_y - h*0.7, {stroke_width=2}),
  }
  local cx = x + w*0.5
  if kind == "carrots" then
    for i = 0, 6 do
      local px = x + w*(0.12 + 0.12*i)
      local py = top - h*(0.05 + 0.18*((i*3) % 3))
      -- orange body pointing down-out, green top up
      table.insert(children, d.poly({px - w*0.05, py, px + w*0.05, py, px, py + h*0.5},
        {fill=C.fire, round=4}))
      table.insert(children, d.line(px, py, px - w*0.02, py - h*0.28, {stroke=C.fabric2, stroke_width=3}))
      table.insert(children, d.line(px, py, px + w*0.02, py - h*0.24, {stroke=C.fabric2, stroke_width=3}))
    end
  elseif kind == "onions" then
    for i = 0, 5 do
      local px = x + w*(0.16 + 0.14*i)
      local py = top - h*(0.1 + 0.14*((i*2) % 3))
      table.insert(children, d.circle(px, py, w*0.09, {fill="#c9a878"}))
      table.insert(children, d.line(px, py - w*0.09, px, py - w*0.2, {stroke=C.wood_dark, stroke_width=2.5}))
    end
  elseif kind == "cabbages" then
    for i = 0, 3 do
      local px = x + w*(0.22 + 0.2*i)
      local py = top - h*(0.15 + 0.12*(i % 2))
      table.insert(children, d.circle(px, py, w*0.15, {fill=C.fabric2}))
      table.insert(children, d.oval(px, py - w*0.02, w*0.09, w*0.07, {no_fill=true, stroke_width=2}))
    end
  else -- potatoes
    for i = 0, 7 do
      local px = x + w*(0.12 + 0.11*i)
      local py = top - h*(0.05 + 0.16*((i*5) % 3))
      table.insert(children, d.oval(px, py, w*0.08, w*0.06, {fill="#b08a5a"}))
    end
  end
  return d.group(children)
end

-- roof_truss(x, y, w, h) — a steel roof truss: top & bottom chords with a
-- zigzag of diagonal braces and verticals between. The "big hall" ceiling
-- signal for the exhibition set.
function components.roof_truss(x, y, w, h)
  local children = {
    d.line(x, y, x + w, y, {stroke_width=5}),          -- top chord
    d.line(x, y + h, x + w, y + h, {stroke_width=4}),  -- bottom chord
  }
  local bays = 10
  local bw = w / bays
  for i = 0, bays do
    local bx = x + i * bw
    table.insert(children, d.line(bx, y, bx, y + h, {stroke_width=2.5}))
    if i < bays then
      table.insert(children, d.line(bx, y + h, bx + bw, y, {stroke_width=2}))
    end
  end
  return d.group(children)
end

-- hall_window(x, y, w, h) — a tall arched industrial window (clerestory of
-- an exhibition hall). Cool daylight fill, muntin grid, arched top.
function components.hall_window(x, y, w, h)
  local children = {
    d.rect(x, y + h*0.14, w, h*0.86, {fill="#c7d4dc"}),
    d.oval(x + w/2, y + h*0.14, w/2, h*0.16, {fill="#c7d4dc"}),
    d.rect(x, y + h*0.14, w, h*0.86, {no_fill=true, stroke_width=4}),
    d.oval(x + w/2, y + h*0.14, w/2, h*0.16, {no_fill=true, stroke_width=4}),
  }
  table.insert(children, d.line(x + w/2, y, x + w/2, y + h, {stroke_width=2.5}))
  table.insert(children, d.line(x, y + h*0.45, x + w, y + h*0.45, {stroke_width=2.5}))
  table.insert(children, d.line(x, y + h*0.72, x + w, y + h*0.72, {stroke_width=2.5}))
  return d.group(children)
end

-- ladder(x, floor_y, h, dir) — a leaning ladder; foot at (x, floor_y), top
-- leaning by dir (+1 right / -1 left, 0 straight).
function components.ladder(x, floor_y, h, dir)
  dir = dir or 0
  local top_x = x + dir * h * 0.18
  local top_y = floor_y - h
  local wdt = h * 0.11
  local children = {
    d.line(x - wdt/2, floor_y, top_x - wdt/2, top_y, {stroke_width=5}),
    d.line(x + wdt/2, floor_y, top_x + wdt/2, top_y, {stroke_width=5}),
  }
  local rungs = 6
  for i = 1, rungs do
    local t = i / (rungs + 1)
    local rx = x + (top_x - x) * t
    local ry = floor_y + (top_y - floor_y) * t
    table.insert(children, d.line(rx - wdt/2, ry, rx + wdt/2, ry, {stroke_width=3}))
  end
  return d.group(children)
end

-- crate(x, y, s) — a wooden packing crate (x,y = top-left, s = size)
function components.crate(x, y, s)
  return d.group({
    d.rect(x, y, s, s, {fill=C.wood}),
    d.line(x, y, x + s, y + s, {stroke_width=2.5}),
    d.line(x + s, y, x, y + s, {stroke_width=2.5}),
    d.rect(x, y, s, s*0.16, {fill=C.wood_dark}),
  })
end

-- crate_stack(x, floor_y, s) — a little pyramid of packing crates.
-- x = left edge of the bottom row, floor_y = floor line.
function components.crate_stack(x, floor_y, s)
  return d.group({
    components.crate(x, floor_y - s, s),
    components.crate(x + s*1.05, floor_y - s, s),
    components.crate(x + s*0.5, floor_y - s*2.05, s),
  })
end

-- fair_booth(x, floor_y, w, h, built, col) — an exhibition stand. x = left,
-- floor_y = floor, w/h = booth size. built truthy → finished stall with
-- striped awning, signboard, counter and goods; falsy → skeletal timber
-- frame under construction.
function components.fair_booth(x, floor_y, w, h, built, col)
  col = col or C.wall_dark
  local top_y = floor_y - h
  if built then
    local children = {
      d.rect(x, top_y, w, h, {fill=col}),
      d.rect(x - w*0.04, top_y - h*0.18, w*1.08, h*0.18, {fill=C.paper}),
      d.rect(x - w*0.04, top_y - h*0.18, w*1.08, h*0.18, {no_fill=true, stroke_width=4}),
      d.line(x + w*0.1, top_y - h*0.09, x + w*0.9, top_y - h*0.09, {stroke_width=3}),
      d.rect(x, floor_y - h*0.30, w, h*0.30, {fill=C.wood}),
      d.rect(x - w*0.03, floor_y - h*0.32, w*1.06, h*0.05, {fill=C.wood_dark}),
    }
    local stripes = 6
    local sw = w / stripes
    for i = 0, stripes - 1 do
      local fillc = (i % 2 == 0) and C.fabric or C.paper
      table.insert(children, d.poly({
        x + i*sw, top_y, x + (i+1)*sw, top_y,
        x + (i+1)*sw, top_y + h*0.12, x + i*sw, top_y + h*0.12,
      }, {fill=fillc, no_stroke=true}))
    end
    for i = 0, 3 do
      table.insert(children, d.circle(x + w*(0.16 + 0.22*i), floor_y - h*0.34, w*0.045, {fill=C.brass}))
    end
    return d.group(children)
  else
    return d.group({
      d.line(x, floor_y, x, top_y, {stroke_width=5}),
      d.line(x + w, floor_y, x + w, top_y, {stroke_width=5}),
      d.line(x - w*0.05, top_y, x + w*1.05, top_y, {stroke_width=5}),
      d.line(x, top_y, x + w*0.5, top_y - h*0.22, {stroke_width=4}),
      d.line(x + w, top_y, x + w*0.5, top_y - h*0.22, {stroke_width=4}),
      d.line(x + w*0.5, floor_y, x + w*0.5, top_y, {stroke_width=3}),
      d.line(x + w*0.2, floor_y - h*0.42, x + w*0.8, floor_y - h*0.42, {stroke_width=4}),
    })
  end
end

-- mini_worker(x, floor_y, h, pose, col) — a small background labourer for
-- busy scenes. pose: "hammer" / "paint" / "carry" / "climb" / "stand".
function components.mini_worker(x, floor_y, h, pose, col)
  pose = pose or "stand"
  col = col or C.night
  local head_r = h * 0.15
  local head_y = floor_y - h + head_r
  local sh_y = head_y + head_r
  local hip_y = floor_y - h*0.34
  local lw = h * 0.06
  local children = {
    d.line(x, hip_y, x - h*0.09, floor_y, {stroke_width=lw}),
    d.line(x, hip_y, x + h*0.09, floor_y, {stroke_width=lw}),
    d.rect(x - h*0.11, sh_y, h*0.22, hip_y - sh_y, {fill=col, stroke_width=3}),
    d.circle(x, head_y, head_r, {fill="#f5f0e8", stroke_width=3}),
  }
  if pose == "hammer" then
    table.insert(children, d.line(x + h*0.05, sh_y + h*0.05, x + h*0.24, sh_y - h*0.16, {stroke_width=lw}))
    table.insert(children, d.rect(x + h*0.2, sh_y - h*0.24, h*0.12, h*0.07, {fill=C.wood_dark}))
  elseif pose == "paint" then
    table.insert(children, d.line(x + h*0.05, sh_y + h*0.04, x + h*0.28, sh_y - h*0.06, {stroke_width=lw}))
    table.insert(children, d.line(x + h*0.28, sh_y - h*0.06, x + h*0.4, sh_y - h*0.16, {stroke_width=h*0.035}))
  elseif pose == "carry" then
    table.insert(children, d.line(x - h*0.12, sh_y + h*0.02, x + h*0.12, sh_y + h*0.02, {stroke_width=lw}))
  elseif pose == "climb" then
    table.insert(children, d.line(x - h*0.02, sh_y + h*0.04, x - h*0.16, sh_y - h*0.1, {stroke_width=lw}))
    table.insert(children, d.line(x + h*0.02, sh_y + h*0.04, x + h*0.16, sh_y - h*0.1, {stroke_width=lw}))
  else
    table.insert(children, d.line(x, sh_y + h*0.05, x + h*0.16, sh_y + h*0.16, {stroke_width=lw}))
  end
  return d.group(children)
end

-- bed(x, floor_y, w, mh) — a simple side-on bed for a domestic corner:
-- tall headboard on the left, shorter footboard on the right, a mattress
-- with a draped quilt and a fat pillow at the head. x = left edge
-- (headboard side), floor_y = floor line, w = length, mh = mattress-top
-- height above the floor.
function components.bed(x, floor_y, w, mh)
  local head_h = mh * 2.0
  local mat_y = floor_y - mh
  return d.group({
    -- Legs
    d.line(x + w*0.08, mat_y, x + w*0.08, floor_y, {stroke_width=5}),
    d.line(x + w*0.9, mat_y, x + w*0.9, floor_y, {stroke_width=5}),
    -- Headboard (left, tall)
    d.rect(x, floor_y - head_h, w*0.1, head_h, {fill=C.wood_dark, round=10}),
    -- Footboard (right, shorter)
    d.rect(x + w*0.92, floor_y - mh*1.45, w*0.09, mh*1.45, {fill=C.wood_dark, round=10}),
    -- Mattress base
    d.rect(x + w*0.07, mat_y, w*0.88, mh, {fill=C.paper, round=8}),
    -- Quilt draped over the near side, rounded folds
    d.poly({
      x + w*0.1, mat_y - mh*0.06,
      x + w*0.9, mat_y - mh*0.06,
      x + w*0.9, mat_y + mh*0.78,
      x + w*0.1, mat_y + mh*0.78,
    }, {fill=C.fabric, round=12}),
    -- Fold lines on the quilt
    d.line(x + w*0.34, mat_y, x + w*0.34, mat_y + mh*0.7, {stroke_width=2.5}),
    d.line(x + w*0.6, mat_y, x + w*0.6, mat_y + mh*0.7, {stroke_width=2.5}),
    -- Turned-back sheet at the head
    d.poly({
      x + w*0.1, mat_y,
      x + w*0.42, mat_y,
      x + w*0.42, mat_y + mh*0.18,
      x + w*0.1, mat_y + mh*0.18,
    }, {fill=C.paper, round=6}),
    -- Fat pillow at the head
    d.oval(x + w*0.24, mat_y - mh*0.02, w*0.15, mh*0.42, {fill=C.paper}),
  })
end

-- green_star(cx, cy, r, col) — the five-pointed verda stelo, emblem of the
-- Esperanto movement. cx,cy = centre, r = outer radius. Defaults to the
-- movement green (#3a7a3a). One point up. Reusable: banners, lapels, signs.
function components.green_star(cx, cy, r, col)
  col = col or "#3a7a3a"
  local inner = r * 0.40
  local pts = {}
  for i = 0, 9 do
    local ang = -math.pi/2 + i * math.pi/5   -- start at the top point
    local rad = (i % 2 == 0) and r or inner
    table.insert(pts, cx + math.cos(ang) * rad)
    table.insert(pts, cy + math.sin(ang) * rad)
  end
  return d.poly(pts, {fill=col, stroke="#245024", stroke_width=3, round=2})
end

-- zamenhof_portrait(x, y, w, h) — a modest framed doodle of a bearded,
-- bespectacled gentleman (the movement's founder). Deliberately naive:
-- a child's idea of "the man with the beard and glasses". x,y = top-left.
function components.zamenhof_portrait(x, y, w, h)
  local cxp = x + w/2
  local face_r = w * 0.24
  local face_y = y + h * 0.38
  return d.group({
    -- Mount / paper behind the portrait
    d.rect(x, y, w, h, {fill=C.paper}),
    -- Frame
    d.rect(x - w*0.05, y - h*0.05, w*1.1, h*1.1, {no_fill=true, stroke_width=5}),
    -- Shoulders / dark coat
    d.poly({
      cxp - w*0.34, y + h,
      cxp - w*0.30, y + h*0.66,
      cxp + w*0.30, y + h*0.66,
      cxp + w*0.34, y + h,
    }, {fill=C.night, round=10}),
    -- Head
    d.circle(cxp, face_y, face_r, {fill="#f0e6d2"}),
    -- Hair (little side tufts)
    d.oval(cxp, face_y - face_r*0.85, face_r*0.95, face_r*0.4, {fill=C.dark}),
    -- Big rounded beard covering the lower face
    d.poly({
      cxp - face_r*0.95, face_y - face_r*0.1,
      cxp - face_r*0.7,  face_y + face_r*1.5,
      cxp,               face_y + face_r*1.9,
      cxp + face_r*0.7,  face_y + face_r*1.5,
      cxp + face_r*0.95, face_y - face_r*0.1,
    }, {fill="#8a8078", round=12}),
    -- Round spectacles
    d.circle(cxp - face_r*0.42, face_y - face_r*0.1, face_r*0.34, {no_fill=true, stroke_width=3}),
    d.circle(cxp + face_r*0.42, face_y - face_r*0.1, face_r*0.34, {no_fill=true, stroke_width=3}),
    d.line(cxp - face_r*0.08, face_y - face_r*0.1, cxp + face_r*0.08, face_y - face_r*0.1, {stroke_width=2.5}),
    -- Eyes as fat dots behind the glasses
    d.dot(cxp - face_r*0.42, face_y - face_r*0.1, 3),
    d.dot(cxp + face_r*0.42, face_y - face_r*0.1, 3),
  })
end

-- railway_carriage(x, y, w, h, col) — a side-on railway carriage: body with
-- a lighter clerestory roof, a row of framed windows in the upper half, a
-- waist stripe, door divisions and an underframe with wheels. x = left edge,
-- y = top of the carriage BODY (not the roof), w/h = body size. col = livery.
-- Reusable for any departure/arrival platform scene.
function components.railway_carriage(x, y, w, h, col)
  col = col or "#6e3b32"
  local roof_col = "#4a4640"
  local win_col  = "#bcd0d6"
  local children = {
    -- Body
    d.rect(x, y, w, h, {fill=col, round=8}),
    -- Clerestory roof (slightly overhanging, rounded)
    d.rect(x - w*0.015, y - h*0.16, w*1.03, h*0.2, {fill=roof_col, round=14}),
    -- Waist stripe (lining) across the middle
    d.line(x, y + h*0.55, x + w, y + h*0.55, {stroke=C.brass, stroke_width=4}),
  }
  -- Row of windows in the upper band
  local n = 5
  local gap = w * 0.03
  local ww = (w - gap*(n+1)) / n
  local wy = y + h*0.14
  local wh = h*0.3
  for i = 0, n - 1 do
    local wx = x + gap + i*(ww + gap)
    table.insert(children, d.rect(wx, wy, ww, wh, {fill=win_col, round=4}))
    table.insert(children, d.rect(wx, wy, ww, wh, {no_fill=true, stroke_width=3}))
  end
  -- Door divisions (verticals) between the windows
  for i = 1, n - 1 do
    local dx = x + gap*0.5 + i*(ww + gap)
    table.insert(children, d.line(dx, y + h*0.05, dx, y + h*0.95, {stroke_width=2.5}))
  end
  -- Underframe (dark solebar under the body)
  table.insert(children, d.rect(x, y + h, w, h*0.12, {fill=C.dark, no_stroke=true}))
  -- Wheels below
  local wheel_r = h*0.13
  local wheel_y = y + h + h*0.12
  for i = 0, 3 do
    local cxw = x + w*(0.16 + 0.22*i)
    table.insert(children, d.circle(cxw, wheel_y, wheel_r, {fill=C.dark, stroke_width=3}))
    table.insert(children, d.circle(cxw, wheel_y, wheel_r*0.35, {fill=C.wall_dark, no_stroke=true}))
  end
  return d.group(children)
end

-- railway_engine(x, rail_y, w, h, faces_left) — a side-on steam locomotive:
-- long boiler cylinder, a tall chimney at the front, a domed cab with a
-- window at the rear, big driving wheels + a small leading wheel, and a
-- buffer beam. x = left edge, rail_y = the rail line the wheels sit on,
-- w/h = overall body size. faces_left true → chimney/smokebox on the LEFT.
-- Emit the steam separately (see the stacidomo set) so it can animate.
function components.railway_engine(x, rail_y, w, h, faces_left)
  local col = "#3a4a3f"          -- bottle-green locomotive
  local trim = "#7a1f1f"
  local front = faces_left and x or (x + w)
  local dir = faces_left and 1 or -1     -- +1 points into the body from front
  local body_y = rail_y - h
  local boiler_h = h*0.5
  local boiler_y = body_y + h*0.32
  local children = {
    -- Running board / footplate
    d.rect(x, rail_y - h*0.34, w, h*0.1, {fill=C.dark, no_stroke=true}),
    -- Boiler (long rounded cylinder)
    d.rect(x + w*0.06, boiler_y, w*0.88, boiler_h, {fill=col, round=18}),
  }
  -- Smokebox band at the front + chimney
  local sb_x = faces_left and (x + w*0.08) or (x + w*0.72)
  table.insert(children, d.rect(sb_x, boiler_y - h*0.02, w*0.2, boiler_h + h*0.04, {fill=C.dark, round=10}))
  -- Chimney on top of the smokebox
  local ch_x = sb_x + w*0.06
  table.insert(children, d.rect(ch_x, body_y - h*0.02, w*0.09, h*0.36, {fill=C.dark, round=6}))
  table.insert(children, d.rect(ch_x - w*0.015, body_y - h*0.04, w*0.12, h*0.06, {fill=C.dark, round=6}))
  -- Steam dome on the boiler
  table.insert(children, d.oval(x + w*0.5, boiler_y, w*0.06, h*0.12, {fill=trim}))
  -- Cab at the rear (opposite the front), taller box with a window
  local cab_x = faces_left and (x + w*0.72) or (x + w*0.06)
  local cab_w = w*0.22
  local cab_y = body_y
  table.insert(children, d.rect(cab_x, cab_y, cab_w, h*0.62, {fill=col, round=8}))
  table.insert(children, d.rect(cab_x + cab_w*0.22, cab_y + h*0.1, cab_w*0.56, h*0.24, {fill="#bcd0d6", round=4}))
  table.insert(children, d.rect(cab_x + cab_w*0.22, cab_y + h*0.1, cab_w*0.56, h*0.24, {no_fill=true, stroke_width=3}))
  -- Big driving wheels + a small leading wheel near the front
  local wheel_y = rail_y
  local big_r = h*0.26
  table.insert(children, d.circle(x + w*0.42, wheel_y, big_r, {fill=C.dark, stroke_width=4}))
  table.insert(children, d.circle(x + w*0.62, wheel_y, big_r, {fill=C.dark, stroke_width=4}))
  table.insert(children, d.circle(x + w*0.42, wheel_y, big_r*0.3, {fill=trim, no_stroke=true}))
  table.insert(children, d.circle(x + w*0.62, wheel_y, big_r*0.3, {fill=trim, no_stroke=true}))
  local lead_x = faces_left and (x + w*0.14) or (x + w*0.86)
  table.insert(children, d.circle(lead_x, wheel_y, big_r*0.5, {fill=C.dark, stroke_width=3}))
  -- Coupling rod hint across the driving wheels
  table.insert(children, d.line(x + w*0.42, wheel_y, x + w*0.62, wheel_y, {stroke=C.wall_dark, stroke_width=4}))
  -- Buffer beam at the front
  table.insert(children, d.rect(front - dir*w*0.03, rail_y - h*0.28, w*0.03, h*0.12, {fill=trim, no_stroke=true}))
  return d.group(children)
end

-- dining_table(cx, floor_y, w, h) — a cloth-draped rectangular dining
-- table seen head-on: a white cloth falling to a hem near the floor, a
-- table-top edge on the wooden top. cx = table centre x, floor_y = floor
-- line, w = table width, h = height of the top above the floor. (Sets
-- render behind characters, so seated figures sit in FRONT of it.)
function components.dining_table(cx, floor_y, w, h)
  local top_y = floor_y - h
  local x = cx - w / 2
  local hem_y = floor_y - h * 0.06
  return d.group({
    -- The draped cloth (front skirt down to the hem)
    d.rect(x, top_y, w, hem_y - top_y, {fill=C.paper}),
    -- Table-top lip / overhang
    d.rect(x - w*0.03, top_y - h*0.08, w*1.06, h*0.10, {fill=C.paper}),
    d.rect(x - w*0.03, top_y - h*0.08, w*1.06, h*0.10, {no_fill=true, stroke_width=4}),
    -- Cloth hem
    d.line(x, hem_y, x + w, hem_y, {stroke_width=3}),
    -- A couple of soft vertical folds in the cloth
    d.line(x + w*0.28, top_y + h*0.12, x + w*0.28, hem_y, {stroke_width=2}),
    d.line(x + w*0.72, top_y + h*0.12, x + w*0.72, hem_y, {stroke_width=2}),
  })
end

-- interior_door(x, floor_y, w, h, open) — a panelled interior door in a
-- wall. x = left of the opening, floor_y = floor line (door base rests on
-- it), w/h = door size. open truthy → the leaf swung inward to reveal a
-- dark passage (the farce exits/entrances happen through this door).
function components.interior_door(x, floor_y, w, h, open)
  local y = floor_y - h
  local children = {
    -- Architrave / surround
    d.rect(x - w*0.12, y - h*0.05, w*1.24, h*1.05, {fill=C.wood_dark}),
    -- Dark opening behind the leaf
    d.rect(x, y, w, h, {fill=C.dark}),
  }
  if open then
    -- Leaf swung inward: a narrow slab hinged left, hall in shadow beyond
    table.insert(children, d.rect(x, y, w*0.22, h, {fill=C.wood}))
    table.insert(children, d.circle(x + w*0.18, y + h*0.5, w*0.045, {fill=C.brass}))
  else
    table.insert(children, d.rect(x, y, w, h, {fill=C.wood}))
    -- Upper and lower recessed panels
    table.insert(children, d.rect(x + w*0.16, y + h*0.07, w*0.68, h*0.34, {no_fill=true, stroke_width=3}))
    table.insert(children, d.rect(x + w*0.16, y + h*0.48, w*0.68, h*0.44, {no_fill=true, stroke_width=3}))
    -- Knob
    table.insert(children, d.circle(x + w*0.86, y + h*0.5, w*0.05, {fill=C.brass}))
  end
  return d.group(children)
end

-- sampler(x, y, w, h) — a framed embroidered pious sampler: a red cross
-- over rows of stitched "verse" dashes on paper. The signal of a devout,
-- respectable household (the landlady's Bona Libro on the wall). x,y =
-- top-left of the paper.
function components.sampler(x, y, w, h)
  local cxs = x + w * 0.5
  local children = {
    -- Paper ground
    d.rect(x, y, w, h, {fill=C.paper}),
    -- Frame
    d.rect(x - w*0.06, y - h*0.06, w*1.12, h*1.12, {no_fill=true, stroke_width=4}),
    -- The cross, stitched in devout red
    d.line(cxs, y + h*0.12, cxs, y + h*0.5, {stroke=C.fabric, stroke_width=5}),
    d.line(cxs - w*0.16, y + h*0.26, cxs + w*0.16, y + h*0.26, {stroke=C.fabric, stroke_width=5}),
  }
  -- Rows of "verse" stitch-dashes below the cross
  for r = 0, 2 do
    local ry = y + h * (0.62 + r * 0.12)
    local dx = x + w * 0.16
    while dx < x + w * 0.84 do
      table.insert(children, d.line(dx, ry, dx + w*0.05, ry, {stroke=C.wood_dark, stroke_width=2.5}))
      dx = dx + w * 0.09
    end
  end
  return d.group(children)
end


-- komiksa_kadro(x, y, w, h) — a comic-book panel frame: wobbly double
-- border on a paper card, ready to be filled with mini-doodles. Lay 2-4
-- of these across a set for a multipanel gag (a told story, a montage,
-- a plan). Content inside panels: draw SMALL (mini figures like
-- foirhalo's workers), one idea per panel.
function components.komiksa_kadro(x, y, w, h)
  return d.group({
    d.rect(x - 6, y - 6, w + 12, h + 12, {fill="#f5f0e8", stroke_width=5}),
    d.rect(x, y, w, h, {no_fill=true, stroke_width=2.5}),
  })
end

return components
