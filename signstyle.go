package main

// Signer styles: presentation-only palettes and proportions for the
// schematic signer, so a reader who finds the default avatar hard to
// read can switch to something wildly different -- thicker outlines,
// bigger hands, a silhouette, a line figure, a blueprint, a night
// frame, a robot -- without the gloss, the poses or the meaning
// changing at all. Styles parameterise the existing renderer; pose
// logic is never forked per style.
//
// Readability rules every style keeps:
//   - brow, eyes/gaze and mouth (the non-manuals) stay visible:
//     feature colour always contrasts with the face it sits on;
//   - hands always contrast with torso and background, with an
//     outline, because handshape is the discriminating channel;
//   - locus markers and contact rings stay legible and are never
//     encoded red-vs-green (blue/orange + labels instead);
//   - captions and learning hints are unchanged in content, only
//     recoloured to match the frame.
//
// A style is chosen with --style=<name> on the CLI and the style
// picker in the playground. It never enters the .sgn line, the
// lexicon, the timeline or the VTT track.

import (
	"encoding/json"
	"fmt"
	"strings"
)

// signStyle is one signer presentation: palette plus the few
// proportion knobs (hand scale, arm width, outline weight) and a
// mode for the structural variants (line figure, silhouette, robot)
// whose head/torso drawing differs, not just their colours.
type signStyle struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Mode  string `json:"-"` // "" | "line" | "silhouette" | "robot"

	BG         string // frame background
	Space      string // signing-space grid/walls
	SpaceFront string // foreground floor fill
	Shadow     string // hand shadow on the plane

	Ink        string // outlines
	Skin       string // hands
	SkinShade  string // thenar mound
	Crease     string // knuckle/palm creases
	Crease2    string // palm crease lines
	FoldShade  string // folded-finger inner shade
	Nail       string
	NailStroke string

	Face      string
	Hair      string
	Feature   string // brow/eyes on the face
	MouthFill string // open/round mouth interior
	Teeth     string
	Neck      string

	Torso      string
	TorsoShade string
	Chest      string
	Seam       string
	Arm        string
	ArmOutline string

	CaptionBG  string
	CaptionInk string
	SubInk     string // "schematic prototype" line

	LocusFill   string
	LocusStroke string
	LocusInk    string
	Contact     string

	HintTileBG         string
	HintTileInk        string
	HintProgress       string
	HintPillBG         string
	HintPillInk        string
	HintStroke         string
	HintFallbackStroke string

	OutlineScale float64 // multiplies outline stroke widths
	HandScale    float64 // multiplies hand size
	ArmScale     float64 // multiplies arm sleeve width
}

// signStyles is the style inventory, in picker order. Default first:
// it stays the historical avatar (same palette and proportions), so
// existing frames and sheets do not drift in appearance.
func signStyles() []signStyle {
	def := signStyle{
		Name: "default", Label: "Default",
		BG: "#f7f3ea", Space: "#9b7b4f", SpaceFront: "#e9dcc3", Shadow: "#263238",
		Ink: "#263238", Skin: "#f2c9a0", SkinShade: "#e9ba8c",
		Crease: "#c98f5f", Crease2: "#d9a06b", FoldShade: "#e0aa76",
		Nail: "#f8e0c2", NailStroke: "#d9a06b",
		Face: "#f2c9a0", Hair: "#263238", Feature: "#263238",
		MouthFill: "#7a3b35", Teeth: "#ffffff", Neck: "#e8b98d",
		Torso: "#31556f", TorsoShade: "#24445e", Chest: "#3d6a8a",
		Seam: "#24445e", Arm: "#31556f", ArmOutline: "#263238",
		CaptionBG: "#ffffff", CaptionInk: "#263238", SubInk: "#7a6a55",
		LocusFill: "#ffffff", LocusStroke: "#9b7b4f", LocusInk: "#6d5838",
		Contact:    "#c2543a",
		HintTileBG: "#263238", HintTileInk: "#ffffff", HintProgress: "#263238",
		HintPillBG: "#ffffff", HintPillInk: "#263238",
		HintStroke: "#9b7b4f", HintFallbackStroke: "#b26a00",
		OutlineScale: 1, HandScale: 1.28, ArmScale: 1.05,
	}
	highContrast := def
	highContrast.Name, highContrast.Label = "high-contrast", "High contrast"
	highContrast.BG, highContrast.Space, highContrast.SpaceFront = "#ffffff", "#000000", "#ffffff"
	highContrast.Ink = "#000000"
	highContrast.Skin, highContrast.SkinShade = "#ffd400", "#f2b705"
	highContrast.Crease, highContrast.Crease2, highContrast.FoldShade = "#000000", "#000000", "#f2b705"
	highContrast.Nail, highContrast.NailStroke = "#ffffff", "#000000"
	highContrast.Face, highContrast.Hair, highContrast.Feature = "#ffffff", "#000000", "#000000"
	highContrast.MouthFill, highContrast.Neck = "#000000", "#ffffff"
	highContrast.Torso, highContrast.TorsoShade, highContrast.Chest = "#000000", "#333333", "#1a1a1a"
	highContrast.Seam, highContrast.Arm, highContrast.ArmOutline = "#ffd400", "#000000", "#000000"
	highContrast.CaptionBG, highContrast.CaptionInk, highContrast.SubInk = "#000000", "#ffd400", "#000000"
	highContrast.LocusFill, highContrast.LocusStroke, highContrast.LocusInk = "#ffffff", "#1d5fa8", "#1d5fa8"
	highContrast.Contact = "#e65100"
	highContrast.HintTileBG, highContrast.HintTileInk = "#000000", "#ffd400"
	highContrast.HintPillBG, highContrast.HintPillInk, highContrast.HintStroke = "#ffffff", "#000000", "#000000"
	highContrast.OutlineScale, highContrast.HandScale = 1.7, 1.42

	bigHands := def
	bigHands.Name, bigHands.Label = "big-hands", "Big hands"
	bigHands.BG, bigHands.Space, bigHands.SpaceFront = "#fbfaf7", "#b8c4cc", "#eef1f3"
	bigHands.Face, bigHands.Hair, bigHands.Neck = "#f6d7b8", "#90a4ae", "#eec39a"
	bigHands.Torso, bigHands.TorsoShade, bigHands.Chest = "#cfd8dc", "#b0bec5", "#e3e8ea"
	bigHands.Seam, bigHands.Arm = "#90a4ae", "#b0bec5"
	bigHands.HandScale, bigHands.ArmScale, bigHands.OutlineScale = 1.85, 0.8, 1.15

	silhouette := def
	silhouette.Name, silhouette.Label, silhouette.Mode = "silhouette", "Silhouette", "silhouette"
	silhouette.BG, silhouette.Space, silhouette.SpaceFront = "#f4f1e8", "#8a7a63", "#e9e2d0"
	silhouette.Ink = "#14181c"
	silhouette.Skin, silhouette.SkinShade = "#f7f3ea", "#e3dac6"
	silhouette.Crease, silhouette.Crease2, silhouette.FoldShade = "#8a7a63", "#a08b6d", "#e3dac6"
	silhouette.Nail, silhouette.NailStroke = "#ffffff", "#8a7a63"
	silhouette.Face, silhouette.Hair, silhouette.Feature = "#14181c", "#14181c", "#f7f3ea"
	silhouette.MouthFill, silhouette.Teeth, silhouette.Neck = "#f7f3ea", "#f7f3ea", "#14181c"
	silhouette.Torso, silhouette.TorsoShade, silhouette.Chest = "#14181c", "#000000", "#232a30"
	silhouette.Seam, silhouette.Arm, silhouette.ArmOutline = "#f7f3ea", "#14181c", "#14181c"
	silhouette.CaptionBG, silhouette.CaptionInk, silhouette.SubInk = "#14181c", "#f7f3ea", "#4a4234"
	silhouette.LocusStroke, silhouette.LocusInk = "#e65100", "#e65100"
	silhouette.Contact = "#e65100"
	silhouette.HandScale = 1.34

	line := def
	line.Name, line.Label, line.Mode = "line", "Line figure", "line"
	line.BG, line.Space, line.SpaceFront = "#ffffff", "#c9c9c9", "#ffffff"
	line.Ink = "#1a1a1a"
	line.Skin, line.SkinShade = "#ffffff", "#ffffff"
	line.Crease, line.Crease2, line.FoldShade = "#9e9e9e", "#bdbdbd", "#ffffff"
	line.Nail, line.NailStroke = "#ffffff", "#9e9e9e"
	line.Face, line.Hair, line.Feature = "#ffffff", "#ffffff", "#1a1a1a"
	line.MouthFill, line.Neck = "#1a1a1a", "#ffffff"
	line.Torso, line.TorsoShade, line.Chest = "#ffffff", "#ffffff", "#ffffff"
	line.Seam, line.Arm, line.ArmOutline = "#1a1a1a", "#ffffff", "#1a1a1a"
	line.CaptionBG, line.CaptionInk, line.SubInk = "#ffffff", "#1a1a1a", "#616161"
	line.LocusStroke, line.LocusInk = "#1d5fa8", "#1d5fa8"
	line.Contact = "#e65100"
	line.OutlineScale, line.HandScale, line.ArmScale = 0.8, 1.32, 0.42

	night := def
	night.Name, night.Label = "night", "Night"
	night.BG, night.Space, night.SpaceFront, night.Shadow = "#101418", "#546e7a", "#1c262e", "#000000"
	night.Ink = "#eceff1"
	night.Skin, night.SkinShade = "#f2c9a0", "#e0aa76"
	night.Face, night.Hair, night.Feature, night.Neck = "#f2c9a0", "#37474f", "#263238", "#e8b98d"
	night.Torso, night.TorsoShade, night.Chest = "#1d5fa8", "#14406e", "#2e7cc4"
	night.Seam, night.Arm, night.ArmOutline = "#0d2c4d", "#1d5fa8", "#eceff1"
	night.CaptionBG, night.CaptionInk, night.SubInk = "#263238", "#ffffff", "#b0bec5"
	night.LocusFill, night.LocusStroke, night.LocusInk = "#263238", "#ffb300", "#ffd54f"
	night.Contact = "#ffb300"
	night.HintTileBG, night.HintTileInk, night.HintProgress = "#eceff1", "#101418", "#eceff1"
	night.HintPillBG, night.HintPillInk, night.HintStroke = "#263238", "#ffffff", "#90a4ae"

	robot := def
	robot.Name, robot.Label, robot.Mode = "robot", "Robot (fun)", "robot"
	robot.BG, robot.Space, robot.SpaceFront = "#e8eef2", "#78909c", "#d7e3ea"
	robot.Ink = "#263238"
	robot.Skin, robot.SkinShade = "#ffb74d", "#fb8c00"
	robot.Crease, robot.Crease2, robot.FoldShade = "#6d4c41", "#8d6e63", "#fb8c00"
	robot.Nail, robot.NailStroke = "#ffe0b2", "#6d4c41"
	robot.Face, robot.Hair, robot.Feature, robot.Neck = "#cfd8dc", "#455a64", "#80deea", "#90a4ae"
	robot.MouthFill, robot.Teeth = "#263238", "#ffffff"
	robot.Torso, robot.TorsoShade, robot.Chest = "#607d8b", "#455a64", "#90a4ae"
	robot.Seam, robot.Arm, robot.ArmOutline = "#fb8c00", "#78909c", "#263238"
	robot.CaptionBG, robot.CaptionInk, robot.SubInk = "#ffffff", "#263238", "#546e7a"
	robot.LocusStroke, robot.LocusInk = "#1d5fa8", "#1d5fa8"
	robot.Contact = "#1d5fa8"
	robot.HintStroke = "#607d8b"
	robot.HandScale = 1.3

	// Blueprint pruned 2026-12-30: a palette swap over the same
	// avatar, differing on nothing that matters for reading a sign.
	// Night stays (dark-room readability); robot stays last, as fun.
	return []signStyle{def, highContrast, bigHands, silhouette, line, night, robot}
}

// signStyleNames is the inventory as names, picker order.
func signStyleNames() []string {
	var out []string
	for _, st := range signStyles() {
		out = append(out, st.Name)
	}
	return out
}

// resolveSignStyle looks a style up by name; "" is the default.
func resolveSignStyle(name string) (signStyle, bool) {
	if name == "" {
		name = "default"
	}
	for _, st := range signStyles() {
		if st.Name == name {
			return st, true
		}
	}
	return signStyle{}, false
}

// styleOrDefault resolves a render-option style name, falling back
// to default for unknown names. The CLI validates strictly; the
// renderer itself never fails a frame over presentation.
func styleOrDefault(name string) signStyle {
	st, ok := resolveSignStyle(name)
	if !ok {
		st, _ = resolveSignStyle("default")
	}
	return st
}

// signStylesJSON is the picker inventory for the playground: name +
// label, from the same table the renderer uses, so the page cannot
// offer a style the core does not have (or miss one it does).
func signStylesJSON() (string, error) {
	b, err := json.Marshal(map[string]any{"styles": signStyles()})
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// validateSignStyleName is the CLI gate: unknown style is an error
// naming the inventory, not a silent default.
func validateSignStyleName(name string) error {
	if _, ok := resolveSignStyle(name); !ok {
		return fmt.Errorf("unknown signer style %q (styles: %s)", name, strings.Join(signStyleNames(), ", "))
	}
	return nil
}

// torsoStrokeW is the torso outline weight: the historical avatar
// has none (0); line/robot/high-contrast need the body edge drawn.
func torsoStrokeW(st signStyle) float64 {
	switch st.Mode {
	case "line":
		return 2.5
	case "robot":
		return 4
	}
	if st.Name == "high-contrast" {
		return 5
	}
	return 0
}

// signHeadSVG draws the head group for a style: the historical
// round head with hair cap by default; a squared metal head with
// visor and antenna for robot; the same geometry recoloured for
// silhouette (dark head, light features) and line (white fill,
// ink outline, no hair mass). Brow/eyes/gaze/mouth geometry is
// shared -- non-manuals must read identically in every style, only
// their contrast pair changes.
func signHeadSVG(st signStyle, pose signPose, body signAvatarBody, headDX, headDY, browY, browTilt, gazeX, gazeY float64, eyelidSVG, mouth string) string {
	brow := fmt.Sprintf(`<path d="M268 %.0f L302 %.0f M338 %.0f L372 %.0f" stroke="%s" stroke-width="11" stroke-linecap="round"/><path d="M268 %.0f L302 %.0f M338 %.0f L372 %.0f" stroke="%s" stroke-width="6" stroke-linecap="round"/>`,
		browY+browTilt, browY-browTilt, browY-browTilt, browY+browTilt, browBase(st),
		browY+browTilt, browY-browTilt, browY-browTilt, browY+browTilt, st.Feature)
	// Eye whites + larger pupils: gaze direction is grammar and
	// must read at phone size, not as two dots. Robot keeps glowing
	// pupils on the visor; silhouette inverts (light eyes, dark pupil).
	eyeWhite, pupil := st.Teeth, st.Feature
	if st.Mode == "silhouette" {
		pupil = st.Ink
	}
	eyes := fmt.Sprintf(`<ellipse cx="285" cy="232" rx="14" ry="10" fill="%s"/><ellipse cx="355" cy="232" rx="14" ry="10" fill="%s"/><circle cx="%.0f" cy="%.0f" r="6.5" fill="%s"/><circle cx="%.0f" cy="%.0f" r="6.5" fill="%s"/><path data-nose="1" d="M320 240 Q326 254 318 258" fill="none" stroke="%s" stroke-width="3.5" stroke-linecap="round" opacity="0.55"/>`,
		eyeWhite, eyeWhite, 285+gazeX, 232+gazeY, pupil, 355+gazeX, 232+gazeY, pupil, st.Feature)
	if st.Mode == "robot" {
		eyes = fmt.Sprintf(`<circle cx="%.0f" cy="%.0f" r="8" fill="%s"/><circle cx="%.0f" cy="%.0f" r="8" fill="%s"/>`,
			285+gazeX, 232+gazeY, st.Feature, 355+gazeX, 232+gazeY, st.Feature)
	}
	var shape string
	switch st.Mode {
	case "robot":
		// Squared head, dark visor band carrying brow+eyes in light
		// cyan, antenna with orange tip, side ear discs. Mouth is
		// below the visor on the metal (recoloured by the caller).
		shape = fmt.Sprintf(`<line x1="320" y1="163" x2="320" y2="118" stroke="%s" stroke-width="6" stroke-linecap="round"/><circle data-antenna="1" cx="320" cy="108" r="11" fill="#fb8c00" stroke="%s" stroke-width="4"/><rect x="240" y="163" width="160" height="164" rx="26" fill="%s" stroke="%s" stroke-width="5"/><circle cx="240" cy="245" r="14" fill="%s" stroke="%s" stroke-width="4"/><circle cx="400" cy="245" r="14" fill="%s" stroke="%s" stroke-width="4"/><rect data-visor="1" x="256" y="188" width="128" height="66" rx="18" fill="#263238"/>`,
			st.Ink, st.Ink, st.Face, st.Ink, st.Hair, st.Ink, st.Hair, st.Ink)
	case "line":
		shape = fmt.Sprintf(`<circle cx="320" cy="245" r="82" fill="%s" stroke="%s" stroke-width="2.5"/><path d="M238 225 Q250 145 320 150 Q395 145 402 225" fill="none" stroke="%s" stroke-width="2.5"/>`,
			st.Face, st.Ink, st.Ink)
	default:
		// Ears + a hairline, not a helmet: the old cap covered half
		// the forehead and read as a swimming cap at small size.
		shape = fmt.Sprintf(`<circle cx="240" cy="252" r="15" fill="%s" stroke="%s" stroke-width="%.1f"/><circle cx="400" cy="252" r="15" fill="%s" stroke="%s" stroke-width="%.1f"/><circle cx="320" cy="245" r="82" fill="%s" stroke="%s" stroke-width="%.1f"/><path d="M240 228 Q252 152 320 152 Q390 152 400 228 Q372 182 320 180 Q268 182 240 228" fill="%s"/>`,
			st.Face, st.Ink, 4*st.OutlineScale, st.Face, st.Ink, 4*st.OutlineScale,
			st.Face, st.Ink, 5*st.OutlineScale, st.Hair)
	}
	return fmt.Sprintf(`<g data-brow="%s" data-avatar-head="scale:%.2f width:%.2f" transform="translate(%.1f %.1f) rotate(%.1f 320 245) translate(320 245) scale(%.3f %.3f) translate(-320 -245)">%s%s%s%s%s</g>`,
		xmlEscape(pose.Brow), body.HeadScale, body.HeadWidthScale, headDX, headDY, pose.HeadTilt,
		body.HeadWidthScale*body.HeadScale, body.HeadScale,
		shape, brow, eyes, eyelidSVG, mouth)
}

// browBase is the thick under-stroke behind the brow line: face
// colour normally (it carves the brow out of the hair cap), visor
// colour for robot, where the brow sits on the dark band.
func browBase(st signStyle) string {
	if st.Mode == "robot" {
		return "#263238"
	}
	return st.Face
}
