# InQuire bridge

Akvarelo and [InQuire](https://github.com/LaPingvino/inquire) share a
model — exact tree, plain text, deterministic render — so they hook
into each other through InQuire's `.dj` format (Djot + TOML front
matter). No InQuire code needed on either side: `.dj` is the wire.

## Akvarelo → InQuire (comic/scene becomes document or deck)

```sh
akvarelo inquire examples/muso-kaj-zombioj.lua          # .dj document
akvarelo inquire examples/muso-kaj-zombioj.lua --slides # .dj deck
akvarelo inquire comic.lua --slides --no-images                 # text only
akvarelo inquire scene.json deck.dj --slides
inquire convert deck.dj deck.pptx   # or .pdf .odp .docx .epub ...
inquire check deck.dj
```

Mapping: page → `## Page N` section (document) or panel → `##` slide
(slides); panel title → heading; caption → paragraph; balloon →
`*Speaker:* "text"` plus speaker notes in a deck; SFX → `[sfx: …]`.
Panel art — named or function — is rendered to an SVG in a
`<base>-assets/` folder next to the `.dj` and referenced as a Djot
image (`![mouse](deck-assets/panel-02.svg)`), so InQuire embeds the
picture in pptx/pdf/... (960×540, composed full-frame:
sky/ground scene, art zoomed to fill, balloon/caption/title/SFX
lettered in the picture; on slides the words then ride in the
speaker notes instead of repeating as body text). With
`--no-images`, art stays a text marker: `[art: name]`, or
`[art: function]` for function art.

## InQuire → Akvarelo (deck/document becomes comic or video base)

```sh
akvarelo from-inquire deck.dj                 # deck.lua comic DSL
akvarelo from-inquire deck.dj scene.json --scene   # video scene base
akvarelo comic deck.lua --style=storybook
```

Mapping: `##` heading → page (title slide included); bullet or
paragraph → panel caption (one beat each); `*Speaker:* "text"` (or
Markdown `**Speaker:**`) → balloon; `::: notes` → its own caption
panel in a comic, subtitle text in a scene; `[art:]`/`[sfx:]` lines
restore art/SFX. `--scene` emits a 1920×1080 scene JSON: first title
as title card, dialogue/notes/captions as timed subtitles
(~14 chars/s) to stage characters and voices over.

The `.dj` reader here is deliberately a small subset (front matter,
headings, bullets, paragraphs, notes); InQuire owns full Djot.
Words round-trip losslessly; layout/art are re-staged, not copied —
that is the point: a deck becomes the *base* of a comic/video, and
a comic becomes an editable document/deck.

Example: `examples/muso-kaj-zombioj.dj` is the generated
deck for the example comic, panel art in
`examples/muso-kaj-zombioj-assets/`; `inquire check` passes
on it and it converts to a `.pptx` with the pictures embedded.
