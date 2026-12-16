-- examples/muso-kaj-zombioj.lua — the comic-elements DSL exercised
-- by a small (if silly) example: Pipo the mouse meets zombies. All
-- art is drawn with the built-in primitives (lua/comic.lua); nothing
-- here is anybody else's.
--   ./akvarelo comic examples/muso-kaj-zombioj.lua

local c = require("comic")

-- The dance: Pipo and a zombie, side by side, with music in the air.
local function danco()
  c.art.mouse(620, GROUND, 0.9)
  c.art.zombie(1350, GROUND, 0.9)
  dot(880, 320, 10)
  dot(960, 240, 8)
  dot(1040, 330, 10)
  line(880, 320, 880, 240)
  line(1040, 330, 1040, 250)
end

-- Pipo on the boat deck.
local function sur_boato()
  c.art.boat()
  c.art.mouse(1310, 655, 0.4)
end

return c.comic{
  title = "Muso kaj Zombioj",
  style = "wiggly",
  pages = {
    c.page{
      c.panel{ art = "moon",
               title = "MUSO KAJ ZOMBIOJ" },
      c.panel{ art = sur_boato,
               balloon = c.balloon("Pipo", "Ho, kia bela nokto por ŝipveturi!", {0.68, 0.42}),
               sfx = "TUUU-TUUU!" },
      c.panel{ art = "riverbank",
               caption = "Sed sur la bordo — zombioj vekiĝas!" },
      c.panel{ art = "zombie",
               balloon = c.balloon("Zombio", "Cerbo... cerbo... ni volas cerbojn!", {0.5, 0.55}) },
      c.panel{ art = "mouse",
               balloon = c.balloon("Pipo", "Cerbojn? Mi havas nur muzikon — kaj dancadon!", {0.53, 0.42}) },
      c.panel{ art = danco,
               balloon = c.balloon("Pipo", "Ĝis morgaŭ, amikoj!", {0.35, 0.47}),
               sfx = "DANCU! DANCU!" },
    },
    c.page{
      c.panel{ art = "moon",
               caption = "Kaj la zombioj dancis ĝis la sunleviĝo." },
      c.panel{ art = "mouse",
               balloon = c.balloon("Pipo", "Muso, zombioj, danco — ĉiuj bonvenaj!", {0.55, 0.42}) },
    },
  },
}
