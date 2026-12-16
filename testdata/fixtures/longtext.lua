-- Synthetic fixture: the overflow cases. Long balloon (splits),
-- long caption (wraps+splits), one very long word (hard-split),
-- long speaker name (own line / ellipsised), long SFX and panel
-- title (auto-shrunk). Every panel must still pass the checker.
local c = require("comic")
return c.comic{
  title = "Fixture Long Text With A Rather Long Page Title Indeed",
  pages = {
    c.page{
      c.panel{ art = "boat",
               balloon = c.balloon("Kapitano", "Ni veturas tra la nokto kaj la rivero kantas sub la luno dum la zombioj dancas sur la bordo ĝis la sunleviĝo denove.", {0.5, 0.4}) },
      c.panel{ art = "moon",
               caption = "Kaj tiel la publika muso kaj la zombioj dancis kune tra la tuta nokto sen ia ajn cerbo-manko." },
      c.panel{ art = "mouse",
               balloon = c.balloon("LaLongegaParolantoNomo", "Supercalifragilisticexpialidocious estas longa vorto.", {0.5, 0.35}),
               sfx = "BRRRRRRRRRRRRRRRRRRR!" },
      c.panel{ art = "zombie", title = "LA NOKTO DE LA DANCANTAJ ZOMBIOJ" },
    },
  },
}
