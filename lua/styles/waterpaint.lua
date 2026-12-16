-- lua/styles/waterpaint.lua — hand-inked European watercolor style:
--   fill / caption_text: warm parchment cream (#fbf4e2) instead of stark white
--   stroke / text: warm sepia ink (#241c15) instead of harsh #1a1a1a black
--   caption_fill: translucent-style deep espresso bar (#1e1812) for captions
--   accent: warm 1930s terracotta (#c95b2c) paired with golden sunburst (#f4b942)
--   stroke_width 3.0 + soft corners (radius 18) for organic hand-inked warmth.
return {
  fill = "#fbf4e2",
  caption_fill = "#1e1812",
  caption_text = "#fbf4e2",
  text = "#241c15",
  stroke = "#241c15",
  stroke_width = 3.0,
  radius = 18,
  tail_width = 26,
  font_size = 24,
  accent = "#c95b2c",
}
