-- Synthetic fixture: one of each element (title, balloon+tail+SFX,
-- caption, silent art) on one page. Rendered in every style by the
-- style-matrix test and the contact sheet.
local c = require("comic")
return c.comic{
  title = "Fixture Basic",
  pages = {
    c.page{
      c.panel{ art = "moon", title = "FIXTURE" },
      c.panel{ art = "mouse",
               balloon = c.balloon("Muso", "Ho, kia bela nokto por ŝipveturi!", {0.5, 0.35}),
               sfx = "TUUU!" },
      c.panel{ art = "riverbank",
               caption = "Sed sur la bordo — zombioj vekiĝas!" },
      c.panel{ art = "zombie",
               balloon = c.balloon("Zombio", "Cerbo... cerbo...", {0.5, 0.4}) },
    },
  },
}
