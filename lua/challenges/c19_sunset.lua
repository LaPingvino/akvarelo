-- Challenge 19: Sunset Skyline
-- City skyline with buildings of varying heights, layered sunset sky, large sun

local d = require("dsl")

local cx = CX
local ground = GROUND

local tree = d.group({
  -- Sky layers (color bands for sunset)
  -- Top layer - dark sky
  d.rect(0, 40, WIDTH, 40, {fill="dark"}),

  -- Middle layer - orange/red
  d.rect(0, 80, WIDTH, 40, {fill="medium"}),

  -- Lower layer - yellow
  d.rect(0, 120, WIDTH, 40, {fill="light"}),

  -- Sun - large circle
  d.circle(cx, 100, 25, {fill="bright"}),

  -- Sun rays (lines radiating from sun)
  d.line(cx, 70, cx, 50, {stroke=1.5}),
  d.line(cx, 130, cx, 150, {stroke=1.5}),
  d.line(cx - 25, 100, cx - 45, 100, {stroke=1.5}),
  d.line(cx + 25, 100, cx + 45, 100, {stroke=1.5}),
  d.line(cx - 18, 77, cx - 35, 60, {stroke=1.5}),
  d.line(cx + 18, 77, cx + 35, 60, {stroke=1.5}),
  d.line(cx - 18, 123, cx - 35, 140, {stroke=1.5}),
  d.line(cx + 18, 123, cx + 35, 140, {stroke=1.5}),

  -- Skyline - buildings of different heights
  -- Building 1 - left side, short
  d.rect(5, ground - 35, 18, 35),
  d.rect(8, ground - 28, 3, 5),    -- window
  d.rect(15, ground - 28, 3, 5),   -- window

  -- Building 2 - tall
  d.rect(28, ground - 65, 20, 65),
  d.rect(31, ground - 60, 4, 6),   -- window
  d.rect(40, ground - 60, 4, 6),   -- window
  d.rect(31, ground - 45, 4, 6),   -- window
  d.rect(40, ground - 45, 4, 6),   -- window
  d.rect(31, ground - 30, 4, 6),   -- window
  d.rect(40, ground - 30, 4, 6),   -- window

  -- Building 3 - medium
  d.rect(53, ground - 50, 18, 50),
  d.rect(56, ground - 45, 3, 5),   -- window
  d.rect(63, ground - 45, 3, 5),   -- window
  d.rect(56, ground - 30, 3, 5),   -- window
  d.rect(63, ground - 30, 3, 5),   -- window

  -- Building 4 - short
  d.rect(76, ground - 30, 20, 30),
  d.rect(79, ground - 22, 4, 5),   -- window
  d.rect(88, ground - 22, 4, 5),   -- window

  -- Building 5 - tall
  d.rect(101, ground - 70, 22, 70),
  d.rect(104, ground - 65, 4, 6),   -- window
  d.rect(113, ground - 65, 4, 6),   -- window
  d.rect(104, ground - 48, 4, 6),   -- window
  d.rect(113, ground - 48, 4, 6),   -- window
  d.rect(104, ground - 31, 4, 6),   -- window
  d.rect(113, ground - 31, 4, 6),   -- window

  -- Building 6 - right side, short-medium
  d.rect(128, ground - 40, 17, 40),
  d.rect(131, ground - 33, 3, 5),   -- window
  d.rect(138, ground - 33, 3, 5),   -- window

  -- Name
  d.text(cx, HEIGHT - 5, "Challenge 19: Sunset Skyline"),
})

render_tree(tree)
