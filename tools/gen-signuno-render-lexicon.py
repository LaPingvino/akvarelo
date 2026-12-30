#!/usr/bin/env python3
"""Generate the Signuno render lexicon from SignScore's dictionary.

Input:  signscore/lexicon/signuno.json (3,211 roots imported from
        reta-lernejo/relo-signuno under GPL-2.0 carve-out + 6 derived
        sample forms; root = handshape letter @ location 00-63,
        optional ending-movement suffix).
Output: examples/sign-lexicon-signuno.json (schematic rig poses for
        every entry). Derived from GPL-2.0 data: this file keeps GPL
        terms and credit; it is not MIT/CC BY core material.

Honesty contract: poses are a SCHEMATIC DERIVATION, placeholder:true,
validated:false:
- location coordinates/orientation/handedness come from the table
  below, read off the Esperanto location descriptions in relo
  lokoj.md (GPL-2.0); coordinates are schematic, palm orientation is
  not encoded by the rig, and locations differing only in palm
  facing (e.g. @14/@15/@16, @44/@46) collapse onto one pose -- the
  description stays in full_form;
- handshape letters are NOT rig-codified except b (flat hand) and C
  (curved), the two shapes checked sources describe. Every other
  letter (incl. l, g, S) renders as a generic open hand flagged
  handshape-letter-not-rig-codified in full_form, with its
  SignWriting FSW symbol recorded -- the shape is a known gap, not
  an invented form;
- ending movements (* touch, $ rub, / outward, -- straight outward,
  \\/ valley, /\\ mountain, ~~ oscillate, # circle, ...) become the
  pose sequence after the root location pose; roots without a
  movement approach their location and hold.

Regenerate: python3 tools/gen-signuno-render-lexicon.py [signscore-dir]
Check:      python3 tools/gen-signuno-render-lexicon.py --check [dir]
"""
import json
import pathlib
import re
import sys

# location -> (right xy, depth, finger orientation deg, mode, base)
# mode: one | sym (mirrored two-hand) | base (left base hand)
# base: rig shape category for the non-dominant hand, if any.
LOC = {
    "00": ([355, 300], -0.35, 0, "one", None),    # high on chin
    "01": ([405, 340], 0.3, 0, "sym", None),      # symmetric, palms fwd
    "02": ([380, 220], -0.3, 90, "one", None),    # fingers sideways, forehead
    "03": ([400, 300], 0.0, 45, "one", None),     # fingers slightly back
    "04": ([410, 240], -0.3, 0, "sym", None),     # near eyes/high cheeks
    "05": ([345, 260], -0.35, 0, "one", None),    # at nose
    "06": ([450, 250], -0.3, 0, "one", None),     # at ear
    "07": ([380, 350], 0.3, 0, "sym", None),      # fingertips touching
    "08": ([350, 285], -0.35, 0, "one", None),    # at lips
    "09": ([420, 275], -0.3, 0, "one", None),     # at/touching cheek
    "10": ([435, 325], 0.45, 0, "one", None),     # front of main shoulder
    "11": ([270, 340], -0.2, 0, "one", None),     # opposite upper arm
    "12": ([435, 325], 0.45, 0, "one", None),     # as @10, back of hand fwd
    "13": ([400, 390], 0.45, 0, "base", "flat"),  # before b base hand
    "14": ([420, 360], 0.7, 0, "one", None),      # fingers fwd, palm down
    "15": ([420, 360], 0.7, 0, "one", None),      # fingers fwd, palm sideways
    "16": ([420, 360], 0.7, 0, "one", None),      # fingers fwd, palm up
    "17": ([360, 430], 0.3, 90, "base", "fist"),  # touching other wrist, s base
    "18": ([425, 350], 0.3, 0, "one", None),      # neutral, fingers up
    "19": ([400, 400], 0.2, 180, "base", "flat"), # fingers down behind b base
    "20": ([405, 360], 0.35, 0, "sym", None),     # symmetric fingers up
    "21": ([300, 360], 0.3, 0, "base", "flat"),   # touches b base palm base
    "22": ([410, 540], 0.3, 180, "sym", None),    # before knees, fingers down
    "23": ([390, 340], 0.35, 0, "base", "flat"),  # b base before neck
    "24": ([430, 330], 0.55, 0, "sym", None),     # before shoulders, fwd
    "25": ([410, 360], 0.65, 0, "sym", None),     # fingers fwd, palms in
    "26": ([410, 540], 0.55, 0, "sym", None),     # before knees, fwd, palms up
    "27": ([390, 430], 0.4, 0, "base", "flat"),   # b base before stomach
    "28": ([410, 350], 0.3, 0, "sym", None),      # fingers up, palms in
    "29": ([390, 460], 0.35, 180, "base", "flat"),# fingers down to b base waist
    "30": ([370, 390], 0.35, 270, "base", "flat"),# back touches b base, heart
    "31": ([390, 400], 0.35, 90, "base", "open"), # S base (shape uncodified)
    "32": ([405, 385], 0.3, 270, "sym", None),    # before chest, fingers in
    "33": ([380, 380], 0.3, 45, "sym", None),     # edges touch, vertical X
    "34": ([375, 370], 0.6, 0, "sym", None),      # thumbs touching, fwd
    "35": ([410, 365], 0.6, 0, "sym", None),      # fingers fwd, palms in near
    "36": ([380, 390], 0.35, 90, "base", "point"),# touches vertical base hand
    "37": ([390, 410], 0.35, 0, "base", "flat"),  # on upturned b base palm
    "38": ([385, 350], 0.3, 0, "sym", None),      # fingers up, palms in near
    "39": ([390, 410], 0.4, 90, "base", "flat"),  # lies on b base back, horiz X
    "40": ([445, 470], -0.1, 180, "one", None),   # at hip, fingers down
    "41": ([440, 340], -0.25, 135, "one", None),  # shoulder/armpit
    "42": ([375, 330], -0.3, 90, "one", None),    # fingers sideways, throat
    "43": ([410, 350], 0.25, 270, "sym", None),   # fingers toward each other
    "44": ([425, 380], 0.3, 90, "one", None),     # fingers sideways, palm down
    "45": ([380, 390], -0.3, 90, "one", None),    # fingers sideways, heart
    "46": ([425, 380], 0.3, 90, "one", None),     # fingers sideways, palm up
    "47": ([400, 500], 0.25, 90, "sym", None),    # at pubis, palms perp.
    "48": ([410, 510], -0.1, 180, "one", None),   # low groin, fingers down
    "49": ([380, 390], -0.25, 90, "sym", None),   # palms to chest, crossed
    "50": ([390, 400], 0.35, 90, "base", "pinch"),# touches o base fingers
    "51": ([390, 400], 0.35, 90, "base", "open"), # toward g base (uncodified)
    "52": ([400, 390], 0.15, 0, "base", "flat"),  # behind b base, fingers up
    "53": ([405, 400], -0.2, 180, "sym", None),   # at breasts, palms down
    "54": ([385, 380], 0.6, 0, "sym", None),      # fingers fwd, edges touch
    "55": ([370, 440], -0.3, 90, "one", None),    # touching belly
    "56": ([450, 430], -0.1, 90, "one", None),    # just below elbow
    "57": ([410, 250], 0.35, 0, "sym", None),     # before face, eye level
    "58": ([470, 220], 0.2, 0, "one", None),      # high above shoulder
    "59": ([400, 375], 0.55, 0, "sym", None),     # main just above other hand
    "60": ([390, 270], 0.35, 0, "one", None),     # before face, no touch
    "61": ([390, 210], -0.3, 0, "one", None),     # wrist touches forehead
    "62": ([400, 180], -0.2, 90, "one", None),    # on/above head
    "63": ([400, 290], -0.2, 0, "one", None),     # beside lips
}
# Only b and C shapes are described in checked sources; the rest of
# the 52 letters stay uncodified (generic open hand + flag).
CODIFIED = {"b": "flat", "C": "curved"}
REST_L = [235, 455]
SOURCE = ("reta-lernejo/relo-signuno (GPL-2.0 carve-out) via "
          "signscore lexicon/signuno.json; schematic poses, "
          "placeholder, not signer-validated")
CODE_RE = re.compile(r"^([A-Za-z])@(\d\d)(.*)$")


def pose(xy, depth, orient, shape, mode, base):
    p = {"gaze": "centre", "left_depth": 0.15, "left_hand": REST_L,
         "left_shape": "open", "right_depth": depth,
         "right_hand": xy, "right_orientation": orient,
         "right_shape": shape}
    if mode == "sym":
        p["left_hand"] = [640 - xy[0], xy[1]]
        p["left_depth"] = depth
        p["left_shape"] = shape
        p["left_orientation"] = -orient
    elif mode == "base":
        p["left_hand"] = [330, xy[1] + 10]
        p["left_depth"] = max(-0.4, depth - 0.15)
        p["left_shape"] = base or "open"
        p["left_orientation"] = 90
    return p


def movement_poses(xy, depth, orient, shape, mode, base, suffix):
    """Ending-movement suffix -> extra keyframes after location pose."""
    x, y = xy
    def P(dx=0, dy=0, dd=0.0):
        return pose([x + dx, y + dy], round(depth + dd, 2), orient,
                    shape, mode, base)
    table = {
        "": [P(18, 22, 0.15), P()],                    # approach + hold
        "*": [P(0, 0, 0.2), P(0, 0, -0.15)],           # touch
        "**": [P(0, 0, 0.2), P(0, 0, -0.15), P(0, 0, 0.1), P(0, 0, -0.15)],
        "$": [P(-16, 6), P(16, -6)],                   # rub
        "$$": [P(-16, 6), P(16, -6), P(-16, 6), P(16, -6)],
        "/": [P(), P(34, -10, 0.1)],                   # small outward
        "//": [P(), P(58, -16, 0.15)],                 # outward
        "\\": [P(), P(-34, -10, 0.1)],                 # small inward
        "\\\\": [P(), P(-58, -16, 0.15)],              # inward
        "\\/": [P(), P(26, 30), P(52, 0)],             # valley (-is)
        "--": [P(), P(56, 0, 0.1)],                    # straight outward (-as)
        "/\\": [P(), P(26, -30), P(52, 0)],            # mountain (-os)
        "~~": [P(), P(20, -14), P(40, 14), P(60, 0)],  # oscillate (-us)
        "=": [P(), P(26, 0), P(12, 0), P(40, 0)],      # double small outward (-u)
        "-": [P(), P(34, 0, 0.08)],                    # small straight outward (-i)
        "~": [P(), P(-44, 0, 0.08)],                   # straight inward (-en)
        "#": [P(), P(24, -18), P(48, 0), P(24, 18), P()],  # circle (-e)
    }
    return table.get(suffix, [P(18, 22, 0.15), P()])


def build(signscore):
    dict_path = signscore / "lexicon" / "signuno.json"
    data = json.loads(dict_path.read_text(encoding="utf-8"))
    entries = {}
    for gloss, e in sorted(data["entries"].items()):
        m = CODE_RE.match(e["code"].strip())
        letter, loc, suffix = m.group(1), m.group(2), m.group(3).strip()
        xy, depth, orient, mode, base = LOC[loc]
        shape = CODIFIED.get(letter, "open")
        unknowns = ["palm orientation not encoded by rig"]
        if letter not in CODIFIED:
            unknowns.append(
                "handshape letter %s not rig-codified (generic open "
                "hand shown; FSW %s recorded in dictionary)"
                % (letter, e.get("fsw", "?")))
        entries[gloss] = {
            "duration": 1.0 if suffix else 0.8,
            "full_form": ("Signuno code %s: handshape %s at location "
                          "@%s (%s)%s. unknowns: %s."
                          % (e["code"], letter, loc,
                             e.get("location_description", ""),
                             (" + ending movement " + suffix)
                             if suffix else "",
                             "; ".join(unknowns))),
            "handshape_letter": letter,
            "location": "@" + loc,
            "placeholder": True,
            "poses": movement_poses(xy, depth, orient, shape, mode,
                                    base, suffix),
            "source": SOURCE,
            "validated": False,
            **({"variants": e["variants"]} if e.get("variants") else {}),
        }
    return {"entries": entries, "language": "sgnu",
            "note": ("Generated by tools/gen-signuno-render-lexicon.py "
                     "from signscore lexicon/signuno.json (GPL-2.0 "
                     "carve-out data, reta-lernejo/relo-signuno "
                     "credit). Schematic placeholder poses; handshape "
                     "letters uncodified except b/C; 0 validated."),
            "version": 2}


def main():
    args = [a for a in sys.argv[1:] if a != "--check"]
    check = "--check" in sys.argv
    here = pathlib.Path(__file__).resolve().parent.parent
    signscore = pathlib.Path(args[0]) if args else here.parent / "signscore"
    out = here / "examples" / "sign-lexicon-signuno.json"
    text = json.dumps(build(signscore), ensure_ascii=False,
                      separators=(",", ":"), sort_keys=True) + "\n"
    if check:
        if out.read_text(encoding="utf-8") != text:
            print("stale: examples/sign-lexicon-signuno.json",
                  file=sys.stderr)
            return 1
        print("current: %d signuno render entries"
              % len(json.loads(text)["entries"]))
        return 0
    out.write_text(text, encoding="utf-8")
    print("wrote %s: %d entries, %d bytes"
          % (out, len(json.loads(text)["entries"]), len(text.encode())))
    return 0


if __name__ == "__main__":
    sys.exit(main())
