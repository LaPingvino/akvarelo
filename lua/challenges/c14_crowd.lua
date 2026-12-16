-- Challenge 14: Crowd scene
-- 5-8 stick figures at varying sizes (smaller = further away). Different heights and poses.

local d = require("dsl")

local width = WIDTH
local height = HEIGHT
local cx = CX
local ground = GROUND

-- Helper: Draw a stick figure at position (x, y) with scale s
local function stick_figure(x, y, s, pose)
  local head_r = 6 * s
  local body_h = 25 * s
  local arm_len = 15 * s
  local leg_len = 20 * s

  local figures = {}

  -- Head
  table.insert(figures, d.circle(x, y - body_h - head_r, head_r))

  -- Body
  table.insert(figures, d.line(x, y - body_h, x, y - 8 * s))

  -- Arms (vary by pose)
  if pose == "arms_up" then
    table.insert(figures, d.line(x - arm_len, y - body_h + 5 * s, x, y - body_h + 5 * s))
    table.insert(figures, d.line(x, y - body_h + 5 * s, x + arm_len, y - body_h - 3 * s))
  elseif pose == "arms_out" then
    table.insert(figures, d.line(x - arm_len, y - body_h + 8 * s, x, y - body_h + 8 * s))
    table.insert(figures, d.line(x, y - body_h + 8 * s, x + arm_len, y - body_h + 8 * s))
  elseif pose == "arms_down" then
    table.insert(figures, d.line(x - 3 * s, y - body_h + 10 * s, x - 3 * s, y - 3 * s))
    table.insert(figures, d.line(x + 3 * s, y - body_h + 10 * s, x + 3 * s, y - 3 * s))
  else -- neutral
    table.insert(figures, d.line(x - arm_len * 0.6, y - body_h + 6 * s, x, y - body_h + 6 * s))
    table.insert(figures, d.line(x, y - body_h + 6 * s, x + arm_len * 0.6, y - body_h + 6 * s))
  end

  -- Legs
  table.insert(figures, d.line(x - 4 * s, y - 8 * s, x - 4 * s, y))
  table.insert(figures, d.line(x + 4 * s, y - 8 * s, x + 4 * s, y))

  -- Eyes
  table.insert(figures, d.dot(x - 2 * s, y - body_h - head_r + 2 * s))
  table.insert(figures, d.dot(x + 2 * s, y - body_h - head_r + 2 * s))

  return d.group(figures)
end

local tree = d.group({
  -- ===== BACKGROUND: SIMPLE PLAZA =====

  -- Sky
  d.rect(0, 0, width, ground - 20, {fill = "#fffacd"}),

  -- Ground/plaza
  d.rect(0, ground - 20, width, 20, {fill = "#d2b48c"}),

  -- ===== CROWD FIGURES (varying sizes and depths) =====

  -- Far back (small): figures 1, 2, 3 (smallest, further away)
  stick_figure(25, ground - 50, 0.6, "arms_up"),
  stick_figure(cx, ground - 55, 0.65, "neutral"),
  stick_figure(120, ground - 48, 0.6, "arms_out"),

  -- Mid-back (medium-small): figures 4, 5
  stick_figure(40, ground - 25, 0.85, "arms_down"),
  stick_figure(105, ground - 30, 0.8, "neutral"),

  -- Mid-foreground (medium): figures 6, 7
  stick_figure(20, ground - 5, 1.0, "arms_out"),
  stick_figure(130, ground - 10, 0.95, "arms_up"),

  -- Foreground (largest): figure 8
  stick_figure(cx, ground, 1.2, "neutral"),

  -- ===== PLAZA DETAILS =====

  -- Fountain in background (tiny circles)
  d.circle(cx - 8, ground - 70, 8),
  d.circle(cx - 5, ground - 72, 2),
  d.circle(cx + 5, ground - 72, 2),

  -- Simple trees (background)
  d.circle(15, ground - 120, 15),
  d.line(15, ground - 105, 15, ground - 60),

  d.circle(135, ground - 115, 12),
  d.line(135, ground - 103, 135, ground - 65),

  -- ===== LABEL =====
  d.text(cx, height - 5, "Crowd Scene"),
})

render_tree(tree)
