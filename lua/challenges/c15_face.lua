-- Challenge 15: Close-up face
-- A man's face filling most of the frame. Big circle head, visible eyes, mustache, mouth, ear, cigarette. Expressive.

local d = require("dsl")

local width = WIDTH
local height = HEIGHT
local cx = CX
local ground = GROUND

-- Face fills most of frame
local face_cx = cx
local face_cy = height * 0.35
local head_r = 65

local tree = d.group({
  -- ===== BACKGROUND: Soft fill =====
  d.rect(0, 0, width, height, {fill = "#f5e6d3"}),

  -- ===== HEAD (large circle) =====
  d.circle(face_cx, face_cy, head_r),

  -- ===== LEFT EAR =====
  d.circle(face_cx - head_r + 8, face_cy, 18),

  -- ===== EYES (large, expressive) =====

  -- Left eye
  d.circle(face_cx - 20, face_cy - 15, 12),
  d.dot(face_cx - 20, face_cy - 15),  -- pupil
  d.dot(face_cx - 18, face_cy - 17),  -- light reflection

  -- Right eye
  d.circle(face_cx + 20, face_cy - 15, 12),
  d.dot(face_cx + 20, face_cy - 15),  -- pupil
  d.dot(face_cx + 22, face_cy - 17),  -- light reflection

  -- ===== EYEBROWS =====
  d.line(face_cx - 30, face_cy - 30, face_cx - 12, face_cy - 32),
  d.line(face_cx + 30, face_cy - 30, face_cx + 12, face_cy - 32),

  -- ===== NOSE =====
  d.line(face_cx, face_cy - 10, face_cx, face_cy + 5),
  d.line(face_cx - 2, face_cy + 5, face_cx - 6, face_cy + 8),
  d.line(face_cx + 2, face_cy + 5, face_cx + 6, face_cy + 8),

  -- ===== MUSTACHE (distinctive, curled) =====
  -- Left side of mustache
  d.line(face_cx - 5, face_cy + 12, face_cx - 25, face_cy + 10),
  d.line(face_cx - 25, face_cy + 10, face_cx - 32, face_cy + 5),

  -- Right side of mustache
  d.line(face_cx + 5, face_cy + 12, face_cx + 25, face_cy + 10),
  d.line(face_cx + 25, face_cy + 10, face_cx + 32, face_cy + 5),

  -- ===== MOUTH =====
  -- Slight smile line
  d.line(face_cx - 15, face_cy + 22, face_cx + 15, face_cy + 22),

  -- Mouth corners (slight curve)
  d.line(face_cx - 15, face_cy + 22, face_cx - 12, face_cy + 28),
  d.line(face_cx + 15, face_cy + 22, face_cx + 12, face_cy + 28),

  -- ===== BEARD/CHIN SHAPE =====
  -- Chin definition
  d.line(face_cx - 30, face_cy + 30, face_cx + 30, face_cy + 30),

  -- ===== CIGARETTE =====
  -- Cigarette in mouth (right side)
  d.line(face_cx + 15, face_cy + 20, face_cx + 40, face_cy + 5),
  d.line(face_cx + 40, face_cy + 5, face_cx + 45, face_cy - 5),

  -- Smoke wisps (simple)
  d.circle(face_cx + 48, face_cy - 15, 3),
  d.circle(face_cx + 52, face_cy - 20, 2),
  d.circle(face_cx + 50, face_cy - 25, 2.5),

  -- ===== HAIR (top outline suggestion) =====
  d.line(face_cx - 50, face_cy - 55, face_cx - 40, face_cy - 65),
  d.line(face_cx - 40, face_cy - 65, face_cx, face_cy - head_r),
  d.line(face_cx, face_cy - head_r, face_cx + 40, face_cy - 65),
  d.line(face_cx + 40, face_cy - 65, face_cx + 50, face_cy - 55),

  -- ===== FACIAL HAIR STUBBLE (optional texture) =====
  d.dot(face_cx - 18, face_cy + 30),
  d.dot(face_cx - 8, face_cy + 32),
  d.dot(face_cx + 8, face_cy + 32),
  d.dot(face_cx + 18, face_cy + 30),

  -- ===== NECK (simple line below) =====
  d.line(face_cx - 20, face_cy + head_r - 5, face_cx - 20, face_cy + head_r + 15),
  d.line(face_cx + 20, face_cy + head_r - 5, face_cx + 20, face_cy + head_r + 15),

  -- ===== LABEL =====
  d.text(cx, height - 5, "Challenge 15: Close-Up Face"),
})

render_tree(tree)
