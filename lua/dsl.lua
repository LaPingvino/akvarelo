-- dsl.lua — Scene DSL that returns render trees (tables, not side effects)
-- Components are functions that return tree nodes.
-- Go walks the tree and calls drawing primitives.

local dsl = {}

-- Node constructors — each returns a table describing what to draw

function dsl.circle(x, y, r, opts)
  return {type="circle", x=x, y=y, r=r, opts=opts or {}}
end

function dsl.oval(x, y, rx, ry, opts)
  return {type="oval", x=x, y=y, rx=rx, ry=ry, opts=opts or {}}
end

function dsl.rect(x, y, w, h, opts)
  return {type="rect", x=x, y=y, w=w, h=h, opts=opts or {}}
end

function dsl.line(x1, y1, x2, y2, opts)
  return {type="line", x1=x1, y1=y1, x2=x2, y2=y2, opts=opts or {}}
end

function dsl.dot(x, y, r)
  return {type="dot", x=x, y=y, r=r or 2.5}
end

function dsl.text(x, y, str, opts)
  return {type="text", x=x, y=y, str=str, opts=opts or {}}
end

function dsl.poly(points, opts)
  return {type="poly", points=points, opts=opts or {}}
end

-- Group — contains children, optional transform
function dsl.group(children, opts)
  return {type="group", children=children, opts=opts or {}}
end

-- Layers — children sorted by z-order
function dsl.layers(children)
  -- Sort by z field if present
  table.sort(children, function(a, b)
    local za = (a.opts and a.opts.z) or 0
    local zb = (b.opts and b.opts.z) or 0
    return za < zb
  end)
  return {type="layers", children=children}
end

-- Rough union — children combined into single outline
function dsl.rough(children, opts)
  return {type="rough", children=children, opts=opts or {}}
end

-- Scene — top-level container
function dsl.scene(heading, opts, children)
  return {
    type="scene",
    heading=heading,
    style=opts.style or "sketch",
    duration=opts.duration or 5,
    fade_in=opts.fade_in or 0,
    children=children
  }
end

-- Named position resolution
local positions = {
  ["center"]       = function(w, h) return w*0.5, h*0.5 end,
  ["left"]         = function(w, h) return w*0.2, h*0.5 end,
  ["right"]        = function(w, h) return w*0.8, h*0.5 end,
  ["center-left"]  = function(w, h) return w*0.35, h*0.5 end,
  ["center-right"] = function(w, h) return w*0.65, h*0.5 end,
  ["top"]          = function(w, h) return w*0.5, h*0.2 end,
  ["bottom"]       = function(w, h) return w*0.5, h*0.8 end,
  ["top-left"]     = function(w, h) return w*0.2, h*0.2 end,
  ["top-right"]    = function(w, h) return w*0.8, h*0.2 end,
  ["bottom-left"]  = function(w, h) return w*0.2, h*0.8 end,
  ["bottom-right"] = function(w, h) return w*0.8, h*0.8 end,
}

function dsl.resolve_position(pos, w, h)
  if type(pos) == "string" and positions[pos] then
    return positions[pos](w, h)
  elseif type(pos) == "table" then
    return pos[1], pos[2]
  end
  return w*0.5, h*0.5  -- default center
end

-- Style presets — INFORMATIONAL ONLY. The authoritative registry is
-- scriptrun.go (styles map); these mirror it for Lua-side reference.
dsl.styles = {
  sketch  = {stroke=3.5, wobble=2.5},
  reklamo = {stroke=5.0, wobble=0.6}, -- pitch-mode: too clean, too confident
  dream   = {stroke=2.4, wobble=3.4},
  clean   = {stroke=1.8, wobble=0.3},
}

return dsl
