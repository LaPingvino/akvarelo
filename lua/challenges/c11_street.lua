-- Challenge 11: Cobblestone street in perspective
-- A street receding into distance with perspective lines, buildings on sides getting smaller

local d = require("dsl")

local width = WIDTH
local height = HEIGHT
local cx = CX
local ground = GROUND

-- Vanishing point at center-top
local vp_x = cx
local vp_y = 30

-- Helper: interpolate position on converging lines
local function converge(x_base, progress)
  -- progress: 0 at foreground, 1 at vanishing point
  return cx + (x_base - cx) * (1 - progress)
end

local function converge_y(y_base, progress)
  return vp_y + (y_base - vp_y) * progress
end

-- Build street perspective
local tree = d.group({
  -- ===== SKY =====
  d.rect(0, 0, width, vp_y + 20),

  -- ===== STREET SURFACE =====

  -- Left edge of street
  d.line(15, ground, vp_x - 8, vp_y + 15),

  -- Right edge of street
  d.line(width - 15, ground, vp_x + 8, vp_y + 15),

  -- ===== COBBLESTONES (grid lines receding) =====

  -- Foreground horizontal stones
  d.line(15, ground - 10, width - 15, ground - 10),
  d.line(15, ground - 25, width - 15, ground - 25),
  d.line(15, ground - 40, width - 15, ground - 40),

  -- Mid-distance stones (converging)
  d.line(converge(15, 0.3), converge_y(ground - 55, 0.3), converge(width - 15, 0.3), converge_y(ground - 55, 0.3)),
  d.line(converge(15, 0.5), converge_y(ground - 80, 0.5), converge(width - 15, 0.5), converge_y(ground - 80, 0.5)),
  d.line(converge(15, 0.7), converge_y(ground - 100, 0.7), converge(width - 15, 0.7), converge_y(ground - 100, 0.7)),

  -- Far distance stones (near vanishing point)
  d.line(converge(15, 0.85), converge_y(ground - 110, 0.85), converge(width - 15, 0.85), converge_y(ground - 110, 0.85)),

  -- Vertical lines (side gutters) converging
  d.line(15, ground, vp_x - 8, vp_y + 15),
  d.line(width - 15, ground, vp_x + 8, vp_y + 15),

  -- ===== LEFT BUILDING =====

  -- Foreground: large building
  d.rect(0, 80, 30, 185),

  -- Mid: smaller building
  d.rect(converge(0, 0.4) - 5, converge_y(100, 0.4), 20, 140),

  -- Far: tiny building
  d.rect(converge(5, 0.75) - 3, converge_y(110, 0.75), 10, 80),

  -- ===== RIGHT BUILDING =====

  -- Foreground: large building
  d.rect(width - 30, 75, 30, 190),

  -- Mid: smaller building
  d.rect(converge(width, 0.4) - 15, converge_y(95, 0.4), 20, 145),

  -- Far: tiny building
  d.rect(converge(width - 5, 0.75) - 7, converge_y(105, 0.75), 10, 85),

  -- ===== WINDOWS ON FOREGROUND BUILDINGS =====

  -- Left building windows (grid)
  d.circle(8, 100, 3),
  d.circle(8, 130, 3),
  d.circle(8, 160, 3),
  d.circle(22, 100, 3),
  d.circle(22, 130, 3),
  d.circle(22, 160, 3),

  -- Right building windows
  d.circle(width - 22, 95, 3),
  d.circle(width - 22, 125, 3),
  d.circle(width - 22, 155, 3),
  d.circle(width - 8, 95, 3),
  d.circle(width - 8, 125, 3),
  d.circle(width - 8, 155, 3),

  -- ===== VANISHING POINT MARKER (distant feature) =====
  d.circle(vp_x, vp_y + 10, 2),

  -- ===== LABEL =====
  d.text(cx, height - 5, "Street in Perspective"),
})

render_tree(tree)
