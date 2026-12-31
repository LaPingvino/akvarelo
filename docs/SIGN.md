# SignScore in akvarelo (prototype)

`akvarelo sign` renders an elevated-gloss line as deterministic signed
video: one flowing gloss sentence (no block/newline-per-sign), sparse
markers for what gloss drops, loci as checked variables, and a lexicon
supplying each gloss's schematic pose keyframes. Detail budget: a
marker is written only if it changes meaning or a synthesis choice;
defaults stay silent, full form lives in the lexicon entry.

```sh
akvarelo sign examples/sign-demo.sgn out.mp4 --sheet=out.svg \
  --captions=out.vtt --timeline=out.json
akvarelo sign utterance.sgn out.mp4 --lexicon=bsl-lexicon.json
akvarelo sign utterance.sgn --check
akvarelo sign --languages          # codified per-language engines
akvarelo sign --languages=json     # registry as data (examples/sign-languages.json)
akvarelo sign utterance.sgn --lang=ngt --engine=my-pack.json --check
```

```text
# lang: bsl
rh:HELLO IX(b) [? IX(a) GIVE(a>b)^arc BOOK~ ] | THANK-YOU
```

## Surface syntax

- `GLOSS` ID-gloss (stable label per sign type, lexicon-backed; not a
  translation). Classifier glosses work: `CL:VEHICLE(a>b)`.
- `IX(a)` binds locus `a`; `GIVE(a>b)` is rejected if either locus is
  unbound. Loci are spatial: IX points at its locus, agreeing verbs
  travel between loci, swapping loci reverses the sign. `1` and `2` are
  the reserved person loci (first/second person, always bound):
  `IX(1)`, `IX(2)`, `GIVE(1>2)`. No `IX(3)` — third person is a bound
  letter locus, not a fixed place. Legacy `s` canonicalises to `1`.
  A pack may shorthand written person glosses onto 1/2
  (`pointing_shorthands`): NGT `IK` = `IX(1)`, `JIJ` = `IX(2)`, gloss
  kept as written, form resolved from the pointing entry.
- Locus placement is optional encoding, written at binding time only
  when location carries meaning: `IX(a)^right-high-far`,
  `IX(b)^left-low-near`. Axes are `left|centre|right`, `high|low`,
  `near|far` (near/far relative to the signer — the demonstrative
  distance contrast); unspecified axes keep the letter's default slot,
  partial placements merge axis-wise on re-pointing, and a conflicting
  placement is an error (a locus cannot move mid-utterance). Placement
  on person loci, shorthand or verbs is rejected. Unwritten location
  stays predictable and silent — code it when it matters, omit it when
  it doesn't.
- Scopes: `[? …]` yes/no question, `[wh …]` wh-question,
  `[topic …]`, `[neg …]` (headshake over the span), `[cond …]`,
  `[rs:a …]` role shift, `[mouth:pt …]` mouthing. Unknown scopes are
  errors. Marker semantics are per-language in reality; the schematic
  defaults here must be overridden by a language pack/signer testing.
- `lh:` / `rh:` one-hand control; the other hand rests (buoy base).
- Movement markers: `^arc ^circle ^straight ^fast ^slow ^big ^small
  ^toward ^away`. Toward/away is pure depth movement (below).
- `WALK++` repetition, `BOOK~` hold, `|` / `||` pauses.
- Unknown glosses are errors. The renderer refuses to invent a form.
  Unknown well-formed markers are signer quirks (above), not errors.

## Signing space is 3-D, camera tilted

Poses carry depth (`left_depth`/`right_depth`, -1 body plane to +1
fully toward the viewer) and loci sit at depths (`1` signer at the
body plane, `2` addressee toward the viewer, `a`/`b` forward in
neutral space, `e`/`f` further forward). The camera is recessed-avatar: the signer sits back
against the body-plane back wall, smaller and higher in frame, and
the signing space -- floor trapezoid, side walls, loci, hands --
occupies the foreground, with the near floor drawn translucently in
front of the waist. Still a tilt, not a three-quarter turn, so
face/non-manuals stay frontal and legible: a hand coming toward the
viewer grows markedly, expands from centre, drops in frame over the
plane, casts a lower shadow, and occludes the farther hand. That makes depth grammar readable: `GIVE(1>b)` travels toward
the viewer, `GIVE(b>1)` away, `^toward`/`^away` move in depth with
x/y unchanged, body contact is negative depth. `# dominant: left`
mirrors the whole rig (hands, loci, gaze) for a left-dominant signer;
depth is unchanged.

## Visual hints (presentation only)

`--hints` (default) / `--no-hints` / `--hints=false` controls a
subtitle-style learning aid drawn over the frame, top-left, clear
of the signer, the loci and the caption bar. While a fingerspelled
letter is on screen, a dark tile shows that letter large, with the
spelled word building up beneath it letter by letter (`J O A _`) —
fingerspelling is hard to read by necessity, and the hint lets a
learner follow and pick up TTV output quicker. For a gloss carrying
a handshape (`^hs:` annotation, or a `NAME-SIGN` whose handshape
lives in its lexicon entry) the hint line names it: `NAME-SIGN-A ·
handshape: thumb`.

Hints are presentation, like captions — **not** encoding. They
change nothing in the `.sgn` line, the lexicon, the timeline or the
VTT track, and they never enter those outputs. Turn them off for
clean output, and always off for comprehension testing: a viewer
who can read the hint is not demonstrating comprehension of the
sign.

## Signer styles (presentation only)

`--style=<name>` (`--styles` lists them) and the playground's
signer-style picker choose how the schematic signer is drawn, for
readers who find the default avatar hard to read: `default`,
`high-contrast` (black/white/yellow, thick outlines), `big-hands`
(hands ~1.45x the default's already-large hands, body muted),
`silhouette` (dark figure, light hands and face features), `line`
(thin line figure, joint dots), `night` (dark frame, light figure)
and `robot` (squared head, visor, antenna, segmented arms, orange
hands; last in the picker, as fun). Styles must differ where
reading differs — hand size, contrast, silhouette, skeleton;
`blueprint` was pruned 2026-12-30 as a palette swap over the same
avatar. The default itself carries the showcase proportions: large
separated fingers, eye whites so gaze reads, no perspective-box
grid competing with the signer. Styles parameterise the one renderer (`signstyle.go`:
palette, outline weight, hand/arm scale, head/torso mode); pose
logic is never forked. Every style keeps brow/eyes/gaze/mouth
visible against the face, hands contrasting with torso and
background, and locus/contact markers legible without red-vs-green
encoding. Captions and hints are unchanged in content, recoloured
only. The playground picker persists in localStorage and deep-links
as `#ase:WATER&style=robot`; switching redraws the current frame
without re-evaluating the gloss. Like hints, style is presentation:
it never enters the `.sgn` line, lexicon, timeline or VTT.

## Per-language gloss engines

Elevated gloss is one surface syntax, not one language. Each
language has a codified engine (`signlang.go`, registry in
`examples/sign-languages.json`): ISO 639-3 code + aliases, gloss-label
language, mouthing languages, fingerspelling handedness/charset/rate,
notation conventions, marker set, and scope (non-manual) semantics.

| code | language | gloss/mouthing | fingerspelling | notation |
|---|---|---|---|---|
| `bfi` (bsl) | BSL | English | **two-handed** | `FS-...` rejects `lh:`/`rh:` |
| `sfb` (lsfb) | LSFB | French | one-handed | |
| `dse` (ngt) | NGT | Dutch | one-handed, 24 documented + 2 fallback / 26 letters codified | `#j-o-a-o` corpus notation; `#A` letter gloss; digit glosses (`1`, `10`) |
| `ase` (asl) | ASL | English | one-handed | `#BACK` loan sign = `LOAN-BACK` |
| `psr` (lgp) | LGP | Portuguese | one-handed, Ç+accents | |
| `bzs` (libras) | Libras | Portuguese | one-handed, Ç+accents | Unicode gloss labels (`ENTENDER-NÃO`) |
| `lpsl` (luka-pona) | luka pona | Toki Pona | one-handed, 14 letters | pointing gloss `NI`, not `IX`; `[?` overridden (furrow + head tilt) |
| `sgnu` (signuno) | Signuno | Esperanto | one-handed, no-motion alphabet | gloss = Esperanto word; form lives in the code (`l@00` + ending movement); complete 3,211-root lexicon from relo-signuno GPL-2.0 carve-out, all render schematically, handshape letters codified only b/C |
| `ils` (international-sign) | International Sign | English | one-handed (pragmatic default) | contact variety, no standard; registration/annotation only |

The last three rows are the adaptation proof for the writing-system
core: `lpsl` and `sgnu` are constructed/auxiliary systems documented
openly by their communities, codified in full as exemplar packs (see
the signscore repo's showcase lexica), and `ils` is deliberately
minimal -- a contact variety gets a registry entry, not invented
conventions.

Rules the engines enforce: unknown language is an error (codify it
with `--engine=pack.json`, template in
`examples/sign-language-engine-template.json`); lexicon language must
match utterance language, alias-aware (`bsl` == `bfi`), because gloss
labels are per-language; `FS-Ç` is LGP/Libras and a charset error in
ASL; fingerspelling duration scales with letters at the engine rate;
role shift `[rs:a ...]` requires `a` bound; unexpected mouthing
language warns. Aliases (`INDEX` -> `IX`) are notation variants only,
never translations -- an NGT gloss label is Dutch, not an English
label in disguise, and LGP/Libras share gloss language Portuguese
while remaining different sign languages with different lexicons.

Honesty: built-in scope semantics are schematic defaults shared
across engines, status `schematic-unvalidated`, warned on every run.
Structural facts (codes, gloss/mouthing language, fingerspelling
handedness/charset, notation) are codified per engine with sources in
the registry. A pack merges over the built-in engine and only states
what it codifies differently -- that is where signer/grammar-checked
per-language non-manual semantics go, flipping status to
`signer-validated` only when actually checked.

## Lexicon

JSON (see `examples/sign-lexicon-template.json`): language plus entries
keyed by ID-gloss. Each entry has duration, pose keyframes in a
640×640 signing space (hand targets + depth, handshape as a category
preset or a per-finger spec — iteration 16, finger
orientation degrees, contact `touch tap brush hold rub`, brow, eyelids,
mouth, gaze, head tilt/pitch/yaw), an optional entry-level `handshape`,
and provenance: `full_form`
(FSW SignWriting / SLIPA, stored once), `source`, `signer`,
`validated`, `placeholder`, `variants`. Validation rejects unknown
shapes/contacts/enums, impossible handshape specs and hands outside signing space; `--check`
warns on placeholder, unvalidated, or provenance-free entries instead
of letting them pass silently. Interpolation is smoothstep, angles
along the shortest arc, with 140 ms coarticulation crossfades between
signs.

The built-in demo lexicon is explicitly placeholder movement, labelled
in every frame. It is **not BSL, LSFB or LGP**, and no lexical form is
claimed. A real lexicon needs Deaf-signer authorship/validation,
per-language marker semantics, consent/provenance, and comprehension
testing (signer comprehension, not gloss BLEU).

## Sources for a real lexicon

Machine-readable registry: `examples/sign-sources.json`. Headlines,
with licences checked at the source:

- **BSL dictionary:** BSL SignBank (UCL DCAL),
  <https://bslsignbank.ucl.ac.uk/about/dictionary/> — ID-glosses,
  variants, handshape/location search. Non-commercial only, **not**
  available for licensing or bulk redistribution: link to entries,
  validate signer-authored entries against it, do not scrape it into
  a shipped lexicon.
- **BSL corpus:** BSL Corpus Project, <https://bslcorpusproject.org/projects/>
  — naturalistic usage/variation; mixed open/registered access.
- **BSL grammar:** Sutton-Spence & Woll, *The Linguistics of British
  Sign Language* (1999).
- **LSFB dictionary/corpus:** Corpus LSFB / Lex-LSFB (UNamur),
  CC BY-NC-SA 4.0; bilingual contextual dictionary at UNamur.
  (Spelling: LSFB, langue des signes de Belgique francophone.)
- **LSFB grammar:** Meurant, *Le regard en langue des signes* (2008)
  on anaphora/loci/gaze; LSFB asbl, *Grammaire de LSFB* (2014).
- **Annotation standard:** *Digging into Signs* (2015) — ID-gloss
  discipline, LH/RH tiers, buoys, pointing, classifiers.
- **Notation:** Formal SignWriting FSW (ASCII, stable since 2012) for
  `full_form`; SWU is experimental, not part of the Unicode standard.
  Glyph-marker display must use official Sutton SignWriting block
  symbols (U+1D800–U+1DAAF), composited, never SWU codepoints.

BSL is the natural first lexicon here (the intended tester's strongest
sign language, English gloss labels his to confirm/rename/reject);
LSFB second. Neither is started: entries must be signer-authored or
signer-validated, ~20–50 signs first, chosen to test agreement,
question, negation, topic and role shift.

## Iterations (2026-12-17)

Each round test-pinned (`sign_test.go`), local only, not pushed:

1. Finger/palm orientation, shortest-arc interpolation.
2. Contact (`touch/tap/brush/hold/rub`), rendered + validated.
3. Handshape inventory beyond open/point/pinch/fist.
4. Legible non-manuals: stronger brows, eyelids, mouth shapes,
   gaze up/down, nod/shake as functions of scope phase.
5. Spatial loci: IX points, agreement travels, bound loci drawn.
6. Timing: pauses, holds, coarticulation transitions.
7. One-hand/buoy control (`lh:`/`rh:`).
8. Sparse movement markers (`^arc` etc.), classifier glosses.
9. Lexicon provenance/schema validation + warnings, scope vocabulary.
10. Outputs/QA: WebVTT gloss captions, timeline JSON, wrapped
    contact sheet, source registry, richer demo.
11. Finger visuals: long-U fingers (near-parallel sides, rounded
    tip, legs curving into the palm as webbing; no closed oval
    bottom, no internal line work) with differing lengths, thumb always
    drawn (inner side, mirrored for
    the left hand), folded fingers as bumps in front of the palm
    (point/v/thumb/fist), pinch tips meeting. Test-pinned: every
    shape draws exactly five named digits.
12. Slightly 3-D rig: depth axis on poses/loci, elevated-camera tilt
    projection, signing-space plane, hand shadows, far-to-near draw
    order, `^toward`/`^away`, agreement along z, `# dominant: left`
    mirroring. Test-pinned: projection monotonic in depth, toward/
    away and `s>b` vs `b>s` depth direction.
13. Per-language gloss engines (`signlang.go`): BSL/LSFB/NGT/ASL/
    LGP/Libras codified (ISO codes, gloss/mouthing language,
    fingerspelling handedness/charset/rate, notation conventions,
    scope semantics), JSON packs, `--languages[=json]`, lexicon/
    utterance language match. Test-pinned: registry facts, BSL
    two-handed FS rejection, ASL loan vs NGT #a-b, charset split,
    pack merge, registry file in sync with code.

14. Avatar in the 3-D space: the body itself now adjusts, not just
    the hands. Lean/yaw/pitch are derived continuously from the
    pose (hands weighted by distance from rest, so one-handed signs
    turn the body toward the signing hand): forward signing leans
    chest/head/shoulders toward the viewer, body contact settles
    back, signing to one side twists the torso (far shoulder
    forward, near shoulder back, chest foreshortened, seam shifted,
    head turned and narrowed). Shoulders are projected 3-D points
    pulled by their own hand's reach, and arms attach to them --
    no fixed shoulder pixels. The signing-space grid stays behind
    the torso with only its front edge and the hand shadows in
    front of the waist. Test-pinned: rest body neutral, forward
    lean monotonic in shoulder depth/screen-drop/head scale, yaw
    sign and shoulder-depth asymmetry flip with the signing side.

15. Recessed avatar, foreground space: stronger perspective
    (scale 1+0.30z, +68px drop per unit depth), head/torso smaller
    and higher against a body-plane back wall, signing-space floor
    and loci in the foreground, near floor translucent over the
    waist. The avatar no longer fills the front plane; hands sign
    in front of it. Test-pinned: recessed head/shoulder projection,
    foreground-vs-body scale/drop separation, forward loci.

16. Full handshape support (`signhand.go`). Per-finger model:
    index/middle/ring/pinky states (extended, bent, curved, folded,
    touching, crossed), thumb states (out, up, side, across, between,
    touching, bent, tucked, under-two, under-three) and spread; the
    ten old categories survive as presets over the model. Specs are
    validated on load — impossible combinations (crossed ring finger,
    thumb under-two over unfolded fingers, spread with nothing
    raised) are errors, never silently rendered. One spec-driven
    renderer replaces the per-category hand drawing; every hand
    emits its spec signature (`data-hand-spec`). Lexicon entries
    carry a `handshape` field; poses carry `left_handshape` /
    `right_handshape`; the gloss line gains `^hs:<preset|letter>`
    (unknown value = parse error). ASL manual alphabet codified as
    data over the model — all 26 letters, minimal pairs pinned by
    test (A/S/T thumb position, U/V spread, M/N under-three/
    under-two, G/Q and K/P orientation pairs, J/Z motion letters) —
    and `FS-…` now renders letter by letter in engines that have an
    alphabet. NGT alphabet codified from the documented `#A`-`#Z`
    dictionary entries (24 documented + 2 borrowed fallbacks / 26:
    `#L` not public, `#R` does not exist in the dataset, so L/R use
    the common French-tradition/ASL shapes marked `fallback` in the
    data -- using them warns "borrowed fallback letter -- not
    documented NGT", and they never count as documented until
    evidence confirms; `#H` up vs `#N` down is the observed
    orientation contrast, `#J` is class I + arc). Every documented
    NGT entry renders in the playground signer from
    `examples/sign-lexicon-ngt.json`, GENERATED by
    `tools/gen-ngt-render-lexicon.py` from signscore's
    `lexicon/ngt.json`: one documented candidate is the display
    candidate, Signbank handshape class labels map to rig shapes by
    a documented approximation table (not a conversion), ambiguity
    stays in the dictionary entry, all placeholder/unvalidated.
    Regenerate + `--check` after learner runs add entries;
    `sign_ngt_test.go` enumerates all documented entries through
    parse/validate/render and pins the playground sample to
    documented glosses. The ASL pack alone declares
    `name_sign_convention: gloss+handshape` (an ASL particularity;
    core format and other engines stay neutral), and the validator
    warns on an ASL `NAME-SIGN…` without a handshape. Sheets:
    `--alphabet` and `--handsheet`. Test-pinned (`signhand_test.go`):
    preset distinctness, spec validation, 26 unique letter
    signatures, `^hs:` parse/apply, FS letter rendering + timing,
    name-sign warning scope (ASL only).

17. Visual hints (presentation layer, `signhint_test.go`):
    subtitle-style learning aids in the rendered frames only —
    current fingerspelled letter on a dark tile plus the spelled
    word building up (`J O A _`), and a `GLOSS · handshape: name`
    pill for `^hs:` signs and name signs with an entry handshape.
    `--hints` on by default, `--no-hints` for clean output (and
    required for comprehension testing). Test-pinned: per-letter
    hint state and progressive build-up over `FS-JOAO`, hints-off
    frames carry no hint elements, name-sign hint text, and hints
    never leak into VTT/timeline.
18. Hand renderer craft (renderer only — model, presets and `^hs:`
    unchanged): fingers are filled long U shapes, not long O
    shapes (Joop, 2026-12-30) — near-parallel sides, semicircular
    tip, legs curving outward into webbing; each digit is ONE
    solid path (style skin fill, contour stroke, open U whose
    fill closes unstroked across the leg ends inside the palm)
    drawn over the palm, so digits lying on the palm (thumb
    across/tucked, between/under wedges, C/O/claw arcs) read
    solid instead of hollow outline loops, and the palm's top
    edge carries no stroke across the finger bases. Knuckle creases, fingernails, joint discs,
    thenar mound, palm creases and wrist shading were removed
    2026-12-30: at signing size the internal line work cluttered
    the fingers into unreadability (Joop); bases widened to 9.5
    apart so selected fingers keep a real gap. Folded fingers are
    knuckle domes merged into the palm, and every thumb
    state is based at the palm heel so the thumb opposes instead
    of sticking out of the palm's side. `under-two` / `under-three`
    now draw the thumb tip as a narrow wedge poking up between the
    folded fingers at the read gap (middle|ring vs ring|pinky), so
    M/N differ in the picture, not only in the signature text;
    `touching` fingers bow outward so D/F/O enclose a hole, and
    pinch tips coincide. A/S/T survive at sheet size (side hug /
    tapered across / centre wedge). Volume round (Joop,
    2026-12-30: filling/padding for true hands): fingers padded
    to ~7 wide (flare trimmed so the gap survives), folded domes
    and thumb padded to match, palm widened with a knuckle-ridge
    top edge and a wrist stub tapering into the sleeve, and
    thenar/hypothenar/knuckle padding as soft two-tone filled
    shapes per style — silhouette and shade, never crease lines
    returning. Tests pin finger width/gap, palm area proxy,
    padding shapes and a distinct shade per style. Digits are
    defined once as a wireframe skeleton (`digitWire` joint
    points + width). The frame renderer is the hybrid of the
    two skins tried over that skeleton (Joop, 2026-12-30: "a
    bit of both"): a contour silhouette base (SDF union of palm
    + extended/folded finger capsules, marching-squares trace,
    folded knuckles smooth-min merged so valleys cannot pinch
    into dot holes, dot-sized enclosed holes filled) carrying
    webbing and finger mass, with filled-U occlusion digits
    over it wherever placement is the contrast -- every thumb
    state, and bent/curved/touching/crossed fingers -- so
    A/S/T, M/N and C/O/claw survive. Pure contour
    (`--contour-handsheet=out.svg`) and pure filled-U
    (`--filled-u-handsheet=out.svg`) sheets remain for
    comparison; `--handsheet=out.svg` is the hybrid inventory.
    Base paths cache by handshape signature (style/scale/mirror
    live outside the path, specs switch rather than
    interpolate), so animation frames are a map hit (~15us/hand
    measured) and only a first-sight spec pays the trace
    (~3ms/hand, vs the contour prototype's ~20ms uncached).

19. Concept-keyed whole-sign fallback (`sign_fallback_test.go`):
    signscore `data/concepts.json` is the concept spine -- per
    concept, documented forms and documented gaps per engine code
    (`ase`/`dse`/`lpsl`). Where a language has a gap and another
    has a documented form, `tools/gen-fallback-lexicon.py` injects
    a borrowed entry into the target render lexicon (donor
    poses/handshape/duration copied; `fallback`/`placeholder:true`,
    `validated:false`, `fallback_donor`/`fallback_concept`/
    `fallback_gloss`/`fallback_note` naming the borrowing, donor
    credit travelling with the form -- ASL donors keep their
    ASL-LEX 2.0 CC BY-NC credit). Current gaps: NGT
    VANDAAG/GAAN/WERKEN borrowing ASL TODAY/GO/WORK (NACHT
    documented 2026-12-30, its fallback removed by the generator).
    The borrowing is explicit in the writing or it does not happen:
    bare `VANDAAG` errors naming the required marker,
    `VANDAAG^fb:ase` renders with a "borrowed whole-sign fallback
    -- ASL TODAY for concept today, not documented NGT" warning and
    a fallback hint pill (caption gloss stays VANDAAG), a wrong
    donor errors, `^fb:` on a documented entry errors (documented
    signs are never silently replaced), aliases canonicalise
    (`^fb:asl` = `^fb:ase`), self/unknown/duplicate donors are
    parse errors. This is distinct from borrowed fallback LETTERS
    (#L/#R: `fallback` with no donor fields, no marker, letter
    warning unchanged). Fallback entries never enter a dictionary
    and never count as documented (NGT documented count
    moves only with documented entries, 85 after 2026-12-31); the generator
    asserts a gap gloss is absent from the target dictionary and
    removes stale fallback entries, so documenting a sign removes
    its fallback. Run order: per-language generators first (they
    preserve fallback entries verbatim), then
    `gen-fallback-lexicon.py`; all four `--check` modes must pass.
    The playground ships `concepts.json`, lists fallback signs in
    the dictionary labelled `(fallback)` with concept/donor/gap
    evidence, and "Show in signer" loads the `^fb:` token.

Known rig gaps before lexicon work: orientation is finger direction
only (no true palm facing — and it interacts with handshape: a spec
says nothing about palm facing, so the same spec at a different palm
orientation is a different sign the rig cannot yet distinguish),
contact is marked not felt, handshape specs are schematic (D's
touching cluster is still approximate, bent/claw/curved read as
curls from the back and are hard to tell apart, C forms no open C
gap, O's ring is a teardrop, G/Q thumbs sit oddly under rotation),
only the ASL alphabet is codified (BSL's
two-handed alphabet slot is deliberately empty), depth is a
normalized schematic axis, scope semantics are schematic-unvalidated
per language, no ELAN/MediaPipe import yet.

## Reading video back: `akvarelo signread` (VTT front-end)

`akvarelo signread <video> <outdir>` is the mechanical front-end for
the video-to-text direction. It does not recognise signs. It does the
deterministic part an LLM is expensive at: sample frames (ffmpeg,
10 fps, grayscale), compute motion energy, segment signing activity
(low percentile threshold for rest vs activity + valley splitting
inside activity — back-to-back signs dip but never rest), pick the
sharpest still per segment, crop around the motion centroid, and emit
the verification package: `manifest.json` + labelled
`contact-sheet.jpg` + per-segment stills/crops + `energy.csv`.

The manifest is designed to be the WHOLE input for the next stage —
an LLM (or human) verifies from the sheet and stills, never the raw
video. Each segment carries an empty draft-gloss scaffold **and an
explicit unknowns list**: every field the machine could not determine
(gloss, handshape, movement type, non-manuals, locus, signer, form),
each addressed to the stage that resolves it (`llm_verification`,
then `signer_validation`). Unknowns are only ever resolved, never
silently filled; `unknowns_summary` counts what remains per video —
a reliability meter that should only shrink down the pipeline.

First test (ASL Conversation-1, 36.7 s, verified transcript exists):
16 segments (2 title-card artefacts, 14 in the signing region) vs 24
lexical signs + 2 interaction moves in the transcript; 25/26 sign
onsets fall inside a segment. The grain is between turn and sign —
some turns merge (one segment covers ~6 signs), some split — and
still-picking can land on the wrong side of a hard cut. That is the
honest first slice; the pose layer below now fills the manifest
`keypoints` slot. Full
pipeline and roadmap: signscore `docs/roadmap.md`, "The mechanical
reader".

Lexicon candidates (2026-12-30, ASL-LEX import): with
`--lexicon=<signscore>/lexicon/asl.json`, each segment also carries
measured motion features (duration, centroid, centroid travel,
energy peaks, location band) and a ranked top-10 gloss candidate
list scored deterministically against ASL-LEX phonology
(location/movement/repetition/frequency; Sehyr et al. 2021, Caselli
et al. 2017, CC BY-NC 4.0 adopted). Candidates narrow the gloss
unknown; they do not resolve it, and are marked unvalidated.
Measured on Conversation-1: baseline reproduced exactly (16
segments, 113 unknowns = 97 LLM / 16 signer) and unknowns are
unchanged with candidates — mechanical features alone recall the
transcript gloss in the top 10 for only 2 of 13 gloss-bearing
segments (two signers + merged turns defeat centroid location;
handshape, the discriminating channel, is not measurable from
motion energy). With verifier-observed handshape + minor location
supplied as constraints, the true gloss ranks #1 in 5/5 sampled
signs (HELLO, DEAF-1, YES, NAME, GOOD) — the candidate matcher is
built for that verifier/pose stage, not as recognition.

Pose-layer observed features (2026-12-30, 3D-LEX calibration):
the scorer also accepts observed major location, two-handedness
and contact (`ObservedMajor`/`ObservedTwoHanded`/`ObservedContact`),
the channels a pose backend can measure. On 982 3D-LEX ASL signs
(Ranum et al. 2024, CC BY 4.0; `tools/calibrate-3dlex.py`, raw
mocap cached outside the repo) they lift candidate recall@10 from
14 to 41 of 982 (median rank 825 -> 450); oracle handshape bound
401/982, so handshape stays the bottleneck. Measured agreement
with documented phonology: location 61%, handedness 91%, contact
73%, repetition 56%, render movement direction 26%.

Pose layer (2026-12-30): `akvarelo signread --pose` shells out to
`tools/signread-pose.py` -- MediaPipe 0.10.21 Hands+Pose
(Apache-2.0, models bundled in the wheel, pinned in its own venv
at `~/.cache/signscore/pose-venv`, protobuf<5; setup in that
file's header). Strictly optional: without `--pose` signread never
looks for Python/MediaPipe, and a segment with no detected
landmarks falls back to motion-only features. Per segment it
writes `keypoints-NNN.json` (21 landmarks/hand + 33 pose, per
sampled frame) and derives observed features for the scorer:
selected-finger extension pattern -> handshape FAMILY (coarse by
design -- landmarks do not separate a/s/t or v/h/r, so the scorer
matches the family against a set of lexicon handshapes at +2.5,
below exact verifier-observed +3), major/minor location from the
dominant wrist against face/torso anchors, two-handedness,
contact proximity, wrist movement direction/repetition.
Handshape/movement unknowns resolve only at the measured level
(family / direction) and only with confidence; gloss, form,
non-manuals, signer and locus stay open.

Measured (`tools/signread-pose-eval.py`, motion-only vs pose):
SignDict DGS 42 videos same-gloss retrieval LOO improves
@1 3->5, @5 4->8, @10 8->14 of 36 (hand detection mean 61% of
segment frames; candidate top-10 stays 0/42 -- DGS render poses
are neutral placeholders, so ranking there is a tie by
construction). Conversation-1 unknowns 113 -> 82 (hand detection
92%); STIL IS slice 218 -> 156 (99%). Synthetic avatar is the
honest failure: MediaPipe was trained on real hands and mostly
does not see the schematic signer (hand detection 0-14% per style,
46% on night with spurious landmarks that hurt recall); ASL
synthetic candidate recall@10 1/24 motion, 0/24 pose. Pose helps
on real video, is a no-op or noise on our own renders -- the
round-trip stays a pipeline proof, not a pose benchmark. Runtime:
~2-4 s per short dictionary video, ~37 s for 36.7 s Conversation-1,
on this VM.

Borrowed fallback candidates: with
`--concepts=<signscore>/data/concepts.json --target-lang=dse
--donor-lexicon=examples/sign-lexicon-asl.json`, each segment may
also carry concept-keyed borrowed candidates -- donor forms for
the target language's documented gaps, scored from the donor
entry's poses, glossed with the TARGET gap gloss and token
(`VANDAAG^fb:ase`), marked `fallback` with `concept` and
`donor_language`. They are appended BELOW the native candidates
and only when native evidence is weak (best native score < 3.0,
`srFallbackNativeThreshold`, or no native lexicon) or the best
borrowed form explains the segment at least as well as the best
native entry -- feature-level measurement showed some native entry
always clears 3.0, so the threshold alone would never surface an
actually-borrowed sign. A borrowed candidate never displaces a
native top-k whatever its score, so native recall is unchanged. The gloss unknown
names native and borrowed candidates distinctly. The native
scorer skips whole-sign fallback entries in a render lexicon, so
a borrowed form is never offered as a native candidate.

## Why akvarelo

Akvarelo already owns deterministic SVG frames, rasterisation and MP4
assembly. SignScore adds the missing signer rig (two-segment arms,
hands, face/non-manuals, loci) as another exact render tree, rather
than a video-generation model. A future TTV model can target the same
gloss+marker tokens; a future pose importer can target the lexicon pose
format. Neither is claimed here.
