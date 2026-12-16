-- Challenge 7: Market Stall
-- Bazaar booth with awning, counter, goods, and seller

local d = require("dsl")

local cx = CX
local ground = GROUND

-- Stall structure
local stall_left = 20
local stall_right = WIDTH - 20
local stall_w = stall_right - stall_left
local counter_y = ground - 40
local counter_h = 40

-- Awning
local awning_top = counter_y - 35
local awning_left = stall_left - 5
local awning_right = stall_right + 5

-- Seller position
local seller_x = cx + 25
local seller_head_y = counter_y - 65

local tree = d.group({
  -- Ground shadow/base
  d.rect(stall_left - 2, ground - 2, stall_w + 4, 2),

  -- Awning (striped tent canopy)
  d.poly({
    awning_left, awning_top,
    awning_left + 8, awning_top - 20,
    cx - 8, awning_top - 25,
    cx + 8, awning_top - 25,
    awning_right - 8, awning_top - 20,
    awning_right, awning_top,
  }),

  -- Awning stripes (vertical lines)
  d.line(awning_left + 8, awning_top, awning_left + 8, awning_top - 20),
  d.line(cx - 15, awning_top - 3, cx - 15, awning_top - 23),
  d.line(cx, awning_top - 5, cx, awning_top - 25),
  d.line(cx + 15, awning_top - 3, cx + 15, awning_top - 23),
  d.line(awning_right - 8, awning_top, awning_right - 8, awning_top - 20),

  -- Support poles/frame
  d.line(awning_left + 5, awning_top, awning_left + 5, counter_y),
  d.line(awning_right - 5, awning_top, awning_right - 5, counter_y),

  -- Counter/table
  d.rect(stall_left, counter_y, stall_w, counter_h),

  -- Counter edge detail
  d.line(stall_left, counter_y, stall_right, counter_y),

  -- Goods on counter (various rectangles and circles)
  -- Left side goods
  d.rect(stall_left + 8, counter_y - 20, 12, 16),   -- stack 1
  d.circle(stall_left + 30, counter_y - 18, 8),     -- round item
  d.rect(stall_left + 50, counter_y - 22, 10, 18),  -- tall item

  -- Center goods
  d.circle(cx - 15, counter_y - 12, 6),    -- small circle
  d.rect(cx - 8, counter_y - 18, 14, 16),  -- box
  d.circle(cx + 12, counter_y - 10, 7),    -- round

  -- Right side goods
  d.rect(stall_right - 50, counter_y - 20, 10, 18),  -- tall item
  d.circle(stall_right - 28, counter_y - 15, 7),     -- round
  d.rect(stall_right - 12, counter_y - 22, 8, 20),   -- stack

  -- Seller (simple humanoid behind counter)
  -- Head
  d.circle(seller_x, seller_head_y, 12),

  -- Body
  d.rect(seller_x - 10, seller_head_y + 14, 20, 30),

  -- Arms (simple lines)
  d.line(seller_x - 10, seller_head_y + 20, seller_x - 25, seller_head_y + 18),
  d.line(seller_x + 10, seller_head_y + 20, seller_x + 20, seller_head_y + 25),

  -- Hat (simple triangle on head)
  d.poly({
    seller_x - 14, seller_head_y - 10,
    seller_x + 14, seller_head_y - 10,
    seller_x, seller_head_y - 25,
  }),

  -- Smile
  d.line(seller_x - 5, seller_head_y + 2, seller_x + 5, seller_head_y + 2),

  -- Eyes (dots)
  d.dot(seller_x - 4, seller_head_y - 2, 2),
  d.dot(seller_x + 4, seller_head_y - 2, 2),

  -- Name
  d.text(cx, HEIGHT - 5, "Challenge 7: Market"),
})

render_tree(tree)
