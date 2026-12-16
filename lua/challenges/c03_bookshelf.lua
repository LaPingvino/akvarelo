-- Challenge 3: Bookshelf
-- A wall with 3 shelves, each filled with books of varying widths and heights

local d = require("dsl")

local cx = CX
local ground = GROUND

-- Wall dimensions
local wall_x = cx - 50
local wall_y = ground - 140
local wall_w = 100
local wall_h = 140

-- Shelf dimensions and positions
local shelf_y_top = ground - 120
local shelf_y_mid = ground - 80
local shelf_y_bot = ground - 40

-- Shelf spacing
local shelf_thickness = 2
local book_margin = 8

local function create_books(shelf_x, shelf_y, count, seed)
  local books = {}
  local x = shelf_x + book_margin

  for i = 1, count do
    local book_w = 8 + ((i + seed) % 8)  -- varying widths
    local book_h = 15 + ((i + seed * 2) % 12)  -- varying heights

    table.insert(books, d.rect(x, shelf_y - book_h, book_w, book_h))
    x = x + book_w + 2
  end

  return books
end

local tree = d.group({
  -- Wall background (light rectangle)
  d.rect(wall_x, wall_y, wall_w, wall_h, {fill="light"}),

  -- Top shelf (holds books)
  d.rect(wall_x, shelf_y_top, wall_w, shelf_thickness),

  -- Books on top shelf
  unpack(create_books(wall_x, shelf_y_top, 7, 1)),

  -- Middle shelf
  d.rect(wall_x, shelf_y_mid, wall_w, shelf_thickness),

  -- Books on middle shelf
  unpack(create_books(wall_x, shelf_y_mid, 6, 3)),

  -- Bottom shelf
  d.rect(wall_x, shelf_y_bot, wall_w, shelf_thickness),

  -- Books on bottom shelf
  unpack(create_books(wall_x, shelf_y_bot, 8, 2)),

  -- Wall details (vertical lines to show structure)
  d.line(wall_x + 2, wall_y, wall_x + 2, wall_y + wall_h, {stroke=0.5}),
  d.line(wall_x + 50, wall_y, wall_x + 50, wall_y + wall_h, {stroke=0.5}),
  d.line(wall_x + 98, wall_y, wall_x + 98, wall_y + wall_h, {stroke=0.5}),

  -- Name
  d.text(cx, HEIGHT - 5, "Challenge 3: Bookshelf"),
})

render_tree(tree)
