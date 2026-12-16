-- lua/styles/wiggly.lua — the wobbly film look, as a comic style.
-- Every value traces to the film renderer's own code:
--   fill / text / stroke: paper #fffef0 and ink #1a1a1a; ink is also
--     the baked-subtitle fill (video.go subFill).
--   caption_fill / caption_text: the baked subtitles — cream text on
--     a dark plate.
--   stroke_width 3.5: the sketch drawing style (scriptrun.go styles).
--   accent: RED #d8241c, the advert-mode banner red.
--   radius / tail_width / font_size: the film has no balloons, so the
--     balloon geometry stays the classic one.
return {
  fill = "#fffef0",
  caption_fill = "#1a1a1a",
  caption_text = "#fffef0",
  text = "#1a1a1a",
  stroke = "#1a1a1a",
  stroke_width = 3.5,
  radius = 14,
  tail_width = 24,
  font_size = 24,
  accent = "#d8241c",
}
