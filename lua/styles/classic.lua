-- lua/styles/classic.lua — the comic style the comic shipped with:
-- white balloons, dark outline, small round corners.
-- A style package is a Lua file returning a table; any field may be
-- left out, and the missing ones fall back to this file (see
-- comic_style.go). Fields: fill, caption_fill, caption_text, text,
-- stroke, stroke_width, radius, tail_width (full width, not half),
-- font_size, accent (for SFX / titles; defaults to the paper accent).
return {
  fill = "#ffffff",
  caption_fill = "#fff2b0",
  caption_text = "#222222",
  text = "#222222",
  stroke = "#222222",
  stroke_width = 3.5,
  radius = 14,
  tail_width = 24,
  font_size = 24,
  accent = "#9e3a26",
}
