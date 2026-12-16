-- test_scene.lua — A cozy room scene with two people at a table
-- Canvas: 150x300 (character gallery size)
-- All drawn with wobbly lines to look childlike and fun

local d = require("dsl")

local width = WIDTH
local height = HEIGHT
local cx = CX
local ground = GROUND

-- Build the complete scene as a render tree
local tree = d.group({
  -- ===== BACKGROUND: Floor and Walls =====

  -- Floor (warm beige/cream)
  d.rect(0, ground, width, height - ground, {fill = "#faf8f3"}),

  -- Wall line (horizontal, just above ground)
  d.line(0, ground - 2, width, ground - 2),

  -- Left wall edge
  d.line(2, ground - 2, 2, 0),

  -- Right wall edge
  d.line(width - 2, ground - 2, width - 2, 0),

  -- ===== WINDOW (upper right) =====

  -- Window frame
  d.rect(width * 0.65, 15, 50, 70),

  -- Vertical divider
  d.line(width * 0.65 + 25, 15, width * 0.65 + 25, 85),

  -- Horizontal divider
  d.line(width * 0.65, 50, width * 0.65 + 50, 50),

  -- ===== TABLE =====

  -- Table top (rectangular, centered lower)
  d.rect(cx - 35, ground - 55, 70, 20),

  -- Left table leg
  d.line(cx - 30, ground - 35, cx - 30, ground),

  -- Right table leg
  d.line(cx + 30, ground - 35, cx + 30, ground),

  -- ===== ANA (left person, sitting at table) =====

  -- Head
  d.circle(cx - 30, ground - 70, 12),

  -- Eye
  d.dot(cx - 32, ground - 72),

  -- Body (sitting)
  d.line(cx - 30, ground - 58, cx - 30, ground - 38),

  -- Left arm
  d.line(cx - 30, ground - 50, cx - 42, ground - 48),

  -- Right arm (on table)
  d.line(cx - 30, ground - 50, cx - 18, ground - 42),

  -- Left leg
  d.line(cx - 30, ground - 38, cx - 28, ground),

  -- Right leg
  d.line(cx - 30, ground - 38, cx - 32, ground),

  -- ===== BOB (right person, sitting at table) =====

  -- Head
  d.circle(cx + 30, ground - 70, 12),

  -- Eye + Glasses indicator (two dots)
  d.dot(cx + 27, ground - 72),
  d.dot(cx + 33, ground - 72),

  -- Glasses bridge
  d.line(cx + 29, ground - 72, cx + 31, ground - 72),

  -- Body (sitting)
  d.line(cx + 30, ground - 58, cx + 30, ground - 38),

  -- Left arm (on table)
  d.line(cx + 30, ground - 50, cx + 18, ground - 42),

  -- Right arm
  d.line(cx + 30, ground - 50, cx + 42, ground - 48),

  -- Left leg
  d.line(cx + 30, ground - 38, cx + 28, ground),

  -- Right leg
  d.line(cx + 30, ground - 38, cx + 32, ground),

  -- ===== DECORATIVE ELEMENTS =====

  -- Small lamp on table (simplified)
  d.circle(cx - 15, ground - 40, 3),
  d.line(cx - 15, ground - 37, cx - 15, ground - 33),

  -- Smile on Ana (happy)
  d.line(cx - 34, ground - 65, cx - 26, ground - 65),

  -- Smile on Bob (content)
  d.line(cx + 26, ground - 65, cx + 34, ground - 65),
})

-- Render the scene
render_tree(tree)
