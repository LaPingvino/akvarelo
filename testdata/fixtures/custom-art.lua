-- Synthetic fixture: a hand-written art function using the raw
-- primitives, including text() with XML-special characters (must be
-- escaped, not break the SVG) and set_bg fills.
local c = require("comic")
local function domo()
  set_bg("#c95b2c")
  rect(760, 520, 400, 400)
  set_bg("#f5f0e8")
  poly(720, 520, 960, 320, 1200, 520)
  circle(960, 700, 70)
  line(0, GROUND, WIDTH, GROUND)
  text(960, 300, "domo & <ĝardeno>")
end
return c.comic{
  title = "Fixture Custom Art",
  pages = {
    c.page{
      c.panel{ art = domo, caption = "Mia domo." },
      c.panel{ art = "boat", balloon = c.balloon("Muso", "Ekveturu!", {0.5, 0.5}) },
    },
  },
}
