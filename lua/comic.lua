-- lua/comic.lua — basic comic-elements DSL.
--
-- A comic is a Lua file that returns a comic table, built with these
-- constructors (the same plain-tables idiom as lua/dsl.lua — Go walks
-- the tables, it does not run side effects):
--
--   local c = require("comic")
--   return c.comic{
--     title = "Muso kaj Zombioj",
--     style = "wiggly",               -- a style package (lua/styles/); optional
--     pages = {
--       c.page{
--         c.panel{ art = "boat",
--                  balloon = c.balloon("Pipo", "Ho, kia bela nokto!", {0.5, 0.3}),
--                  sfx = "TUUU-TUUU!" },
--         c.panel{ art = "zombie",
--                  caption = "Sed sur la bordo — zombioj!" },
--       },
--     },
--   }
--
-- Elements:
--   comic{title, style, pages}  — the whole comic; style is a style
--     package name (default classic when left out; a --style= flag on
--     the command line wins over the file).
--   page{panel, ...}            — one page; panels lay out 2x3, as the
--     scene comics do (6 per page by default).
--   panel{art, balloon, caption, sfx, title}
--     art     — a built-in art name (comic.art.boat, .mouse, .zombie,
--       .moon, .riverbank) or a function()
--       using the drawing primitives (line, oval, circle, rect, dot,
--       text, poly, set_bg, stroke_width, image) on a 1920x1080
--       canvas (WIDTH, HEIGHT, CX, GROUND are set). One panel, one
--       beat. image(path, x, y, w, h) places a PNG/JPEG from a path
--       next to the comic file (assets/ lives there), embedded in
--       the SVG, so the panel can use a real picture (one you have
--       the rights to).
--     balloon — c.balloon(speaker, text, tail): a speech balloon in
--       the strip above the picture; tail is {x, y}, fractions of
--       the picture (0..1), where the tail points — leave it out
--       and the balloon has no tail.
--     caption — a plain string: narration in a caption box instead
--       of a balloon.
--     sfx     — big SFX lettering over the picture, in the style's
--       accent colour.
--     title   — a title lettered big over the picture.
--   A panel with neither balloon nor caption is a silent beat: just
--   the picture. Long balloon text splits across panels (3 lines
--   each), as the scene comics do.
--
-- Run it:  ./akvarelo comic <file.lua> [--style=NAME]
-- (the same `comic` command as the scene comics; a .lua file is a
-- DSL comic, a .json file is a scene, a name is an episode).

local comic = {}

function comic.comic(t)
  t.kind = "comic"
  return t
end

function comic.page(panels)
  return {kind = "page", panels = panels}
end

function comic.panel(t)
  t.kind = "panel"
  return t
end

-- balloon(speaker, text, tail): tail is {x, y} in fractions of the
-- picture (0..1), or nil for no tail.
function comic.balloon(speaker, text, tail)
  return {kind = "balloon", speaker = speaker, text = text, tail = tail}
end

function comic.sfx(text)
  return {kind = "sfx", text = text}
end

function comic.title(text)
  return {kind = "title", text = text}
end

-- Built-in art: simple naive drawings with the raw primitives, on a
-- 1920x1080 canvas. Each takes (cx, cy, s): the figure's centre x,
-- feet y, and scale. They are starting points, not assets — a script
-- can draw its own art the same way (see the demo's dance panel).
comic.art = {}

-- A river steamboat: hull, cabin, smokestack, wheel, flag, water.
function comic.art.boat(cx, cy, s)
  cx = cx or 960
    cy = cy or 720
    s = s or 0.8
  -- water
  line(0, cy + 130 * s, WIDTH, cy + 130 * s)
  line(0, cy + 190 * s, WIDTH, cy + 190 * s)
  -- hull: a trapezoid
  poly(cx - 520 * s, cy - 60 * s, cx + 520 * s, cy - 60 * s,
    cx + 380 * s, cy + 110 * s, cx - 380 * s, cy + 110 * s)
  -- cabin + windows
  rect(cx - 170 * s, cy - 260 * s, 340 * s, 200 * s)
  dot(cx - 90 * s, cy - 160 * s, 12)
  dot(cx + 90 * s, cy - 160 * s, 12)
  -- smokestack + smoke
  rect(cx + 230 * s, cy - 430 * s, 100 * s, 370 * s)
  dot(cx + 280 * s, cy - 490 * s, 16)
  dot(cx + 330 * s, cy - 560 * s, 12)
  dot(cx + 240 * s, cy - 620 * s, 10)
  -- paddle wheel
  circle(cx - 330 * s, cy - 120 * s, 95 * s)
  line(cx - 330 * s, cy - 215 * s, cx - 330 * s, cy - 25 * s)
  line(cx - 425 * s, cy - 120 * s, cx - 235 * s, cy - 120 * s)
  -- flag
  line(cx - 170 * s, cy - 260 * s, cx - 170 * s, cy - 380 * s)
  poly(cx - 170 * s, cy - 380 * s, cx - 60 * s, cy - 350 * s, cx - 170 * s, cy - 320 * s)
end

-- A cartoon mouse, drawn: round ears, snout, long tail.
-- (cx, cy) is the feet.
function comic.art.mouse(cx, cy, s)
  cx = cx or 960
    cy = cy or GROUND
    s = s or 1
  -- tail
  line(cx - 95 * s, cy - 90 * s, cx - 210 * s, cy - 40 * s)
  line(cx - 210 * s, cy - 40 * s, cx - 250 * s, cy - 110 * s)
  -- legs
  line(cx - 40 * s, cy - 40 * s, cx - 50 * s, cy)
  line(cx + 40 * s, cy - 40 * s, cx + 50 * s, cy)
  -- body
  oval(cx, cy - 190 * s, 105 * s, 145 * s)
  -- arms
  line(cx - 95 * s, cy - 250 * s, cx - 175 * s, cy - 150 * s)
  line(cx + 95 * s, cy - 250 * s, cx + 175 * s, cy - 170 * s)
  -- head + ears
  circle(cx, cy - 410 * s, 95 * s)
  circle(cx - 70 * s, cy - 490 * s, 45 * s)
  circle(cx + 70 * s, cy - 490 * s, 45 * s)
  -- snout + nose + eyes
  oval(cx + 45 * s, cy - 380 * s, 45 * s, 30 * s)
  dot(cx + 85 * s, cy - 380 * s, 9)
  dot(cx - 30 * s, cy - 430 * s, 8)
  dot(cx + 30 * s, cy - 430 * s, 8)
end

-- A shambling zombie: pale green, arms out, torn shirt.
function comic.art.zombie(cx, cy, s)
  cx = cx or 960
    cy = cy or GROUND
    s = s or 1
  set_bg("#a8c686") -- zombie skin
  circle(cx, cy - 400 * s, 85 * s)
  set_bg("#f5f0e8")
  -- eyes + mouth
  dot(cx - 30 * s, cy - 420 * s, 8)
  dot(cx + 30 * s, cy - 420 * s, 8)
  line(cx - 30 * s, cy - 370 * s, cx + 30 * s, cy - 370 * s)
  -- body: torn shirt
  rect(cx - 95 * s, cy - 310 * s, 190 * s, 210 * s)
  line(cx - 95 * s, cy - 210 * s, cx + 95 * s, cy - 240 * s)
  -- arms out
  line(cx - 95 * s, cy - 270 * s, cx - 230 * s, cy - 250 * s)
  line(cx + 95 * s, cy - 270 * s, cx + 230 * s, cy - 250 * s)
  dot(cx - 230 * s, cy - 250 * s, 10)
  dot(cx + 230 * s, cy - 250 * s, 10)
  -- legs
  line(cx - 40 * s, cy - 100 * s, cx - 60 * s, cy)
  line(cx + 40 * s, cy - 100 * s, cx + 60 * s, cy)
end

-- Night sky: moon, stars, hills, river.
function comic.art.moon(cx, cy, s)
  cx = cx or 960
    cy = cy or GROUND
    s = s or 1
  set_bg("#fff3c4")
  circle(1560, 230, 130)
  set_bg("#f5f0e8")
  dot(300, 150, 6)
  dot(520, 90, 5)
  dot(900, 180, 6)
  dot(1200, 110, 5)
  dot(1700, 420, 5)
  set_bg("#2e7d6b")
  oval(400, 1080, 700, 180)
  set_bg("#256b5c")
  oval(1500, 1080, 800, 220)
  set_bg("#f5f0e8")
  line(0, 880, WIDTH, 880)
end

-- A riverbank at night: ground, bushes, fence.
function comic.art.riverbank(cx, cy, s)
  cx = cx or 960
    cy = cy or GROUND
    s = s or 1
  -- trees and bushes fill the bank; zombie silhouettes rise behind
  set_bg("#256b5c")
  oval(240, GROUND - 260, 190, 260)
  oval(1700, GROUND - 280, 210, 290)
  set_bg("#2e7d6b")
  oval(560, GROUND - 170, 150, 180)
  oval(1380, GROUND - 160, 140, 170)
  set_bg("#a8c686")
  circle(820, GROUND - 330, 62)
  circle(1120, GROUND - 300, 54)
  set_bg("#f5f0e8")
  rect(760, GROUND - 270, 120, 270)
  rect(1068, GROUND - 248, 104, 248)
  line(760, GROUND - 210, 610, GROUND - 190)
  line(880, GROUND - 210, 1010, GROUND - 190)
  dot(798, GROUND - 345, 7)
  dot(842, GROUND - 345, 7)
  dot(1102, GROUND - 313, 6)
  dot(1140, GROUND - 313, 6)
  line(0, GROUND, WIDTH, GROUND)
  set_bg("#2e7d6b")
  circle(300, GROUND - 40, 70)
  circle(420, GROUND - 30, 55)
  circle(1500, GROUND - 40, 70)
  circle(1620, GROUND - 30, 55)
  set_bg("#f5f0e8")
  line(700, GROUND - 160, 700, GROUND)
  line(1000, GROUND - 160, 1000, GROUND)
  line(1300, GROUND - 160, 1300, GROUND)
  line(650, GROUND - 110, 1350, GROUND - 110)
end

return comic
