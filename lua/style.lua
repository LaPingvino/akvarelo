-- style.lua — shared style definitions and quirky drawing helpers
-- Changing these changes the look of EVERYTHING

STYLE = {
  stroke = 3.5,        -- base line thickness
  wobble = 2.5,        -- how imperfect lines are
  rounding = 12,       -- points on circles (fewer = more angular)
  gap_tolerance = 3,   -- lines allowed to not-quite-meet by this much
}

-- Quirky helpers that build on the Go primitives
-- These define the "look" — tweak them to change the whole style

-- Draw a "blobby" shape — like drawing with a compass that slips a little
function blob(x, y, r, squish)
  squish = squish or 1.0
  oval(x, y, r, r * squish)
end

-- A limb: thick line from a to b, like one stroke of a marker
function limb(x1, y1, x2, y2)
  line(x1, y1, x2, y2)
end

-- A "foot" — a chunky block at the bottom of a limb
function foot(x, y, w, h)
  rect(x - w/2, y, w, h)
end

-- An ear — just a line going up, like an antenna
function ear(base_x, base_y, tip_x, tip_y)
  line(base_x, base_y, tip_x, tip_y)
end

-- A snout/mouth — an oval bumping out from another shape
function snout(x, y, rx, ry)
  oval(x, y, rx, ry or rx * 0.7)
end

-- Eyes — one or two dots
function eyes(x, y, spacing)
  spacing = spacing or 7
  dot(x - spacing, y)
  dot(x + spacing, y)
end

function eye(x, y)
  dot(x, y)
end

-- A simple mouth line
function mouth(x, y, width)
  width = width or 10
  line(x - width/2, y, x + width/2, y + 1)
end

-- Whisker-like marks (mustache, etc.)
function whiskers(x, y, spread)
  spread = spread or 10
  line(x - spread, y + 2, x, y - 1)
  line(x, y - 1, x + spread, y + 2)
end

-- A tail — a line that curves up
function tail(x, y, dx, dy)
  line(x, y, x + dx, y + dy)
end

-- Smoke wisp from a cigarette
function smoke(x, y)
  stroke_width(1.5)
  line(x, y, x - 2, y - 18)
  stroke_width(STYLE.stroke)
end

-- Bow tie — two triangles meeting at center
function bowtie(x, y, size)
  size = size or 10
  poly(x, y, x - size, y - size*0.6, x - size, y + size*0.6)
  poly(x, y, x + size, y - size*0.6, x + size, y + size*0.6)
end

-- Glasses — two circles with a bridge
function spectacles(x, y, r)
  r = r or 7
  circle(x - r - 1, y, r)
  circle(x + r + 1, y, r)
  line(x - 1, y - r*0.7, x + 1, y - r*0.7)
end

-- Hat — brim + crown
function tophat(x, y, head_r)
  line(x - head_r - 10, y + 5, x + head_r + 10, y + 5)
  rect(x - head_r*0.7, y - 18, head_r*1.4, 23)
end

-- Label at bottom
function label(name)
  text(CX, HEIGHT - 5, name)
end
