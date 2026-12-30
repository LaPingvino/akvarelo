#!/usr/bin/env python3
"""Generate the luka pona render lexicon from SignScore's dictionary.

Input:  signscore/lexicon/lukapona.json (143 documented entries:
        handshape name + form prose from the sona pona Dictionary of
        luka pona, CC BY-SA 3.0 or later for wiki text; per-sign
        videos linked, never copied; dictionary warns it may be
        misleading or lack nuance).
Output: examples/sign-lexicon-lukapona.json (schematic rig poses for
        every documented entry).

Honesty contract: poses are a SCHEMATIC DERIVATION for display,
placeholder:true, validated:false, never a claim of the real form:
- the nine luka pona handshapes (wan tu tawa kiwen supa nena sike
  telo lili) map onto rig per-finger specs by the table below --
  a drawing approximation, palm orientation is not encoded by the
  rig (documented palm facing stays in full_form);
- location/movement/handedness are parsed from the documented form
  prose; the first documented variant is the display variant, other
  variants stay in the dictionary entry;
- entries with no documented form (JELO/SELI handshape only, SOKO
  empty, KU/PU fingerspelled-only) get a neutral placeholder pose
  flagged form-undocumented in full_form -- renderable so the
  dictionary is complete, never presented as the sign;
- classifier entries (CL:...) take the handshape named in the gloss;
  their location/movement are context-dependent in use, so the pose
  is a neutral classifier hold flagged as such;
- the 10 hand-tuned entries from the first showcase (ALA LUKA MI
  MOKU NI PAN PONA SINA SOWELI TOKI) are preserved verbatim from the
  committed render lexicon; regeneration derives the other 133.

Whole-sign concept fallbacks (fallback_donor entries, injected by
tools/gen-fallback-lexicon.py from signscore data/concepts.json)
are preserved verbatim here; run that generator after this one to
reconcile them. They are borrowed forms, never documented luka pona.

Regenerate: python3 tools/gen-lukapona-render-lexicon.py [signscore-dir]
Check:      python3 tools/gen-lukapona-render-lexicon.py --check [dir]
"""
import json
import pathlib
import re
import sys

def spec(i, m, r, p, thumb, spread=False):
    d = {"index": i, "middle": m, "ring": r, "pinky": p, "thumb": thumb}
    if spread:
        d["spread"] = True
    return d

F, E, C, B_, T = "folded", "extended", "curved", "bent", "touching"
# luka pona's nine handshapes -> rig spec (schematic approximation;
# parenthetical is the dictionary's own gloss of the shape)
HANDSHAPE_SPEC = {
    "wan":   spec(E, F, F, F, "across"),          # 1
    "tu":    spec(E, E, F, F, "across", True),    # V
    "tawa":  spec(E, F, F, F, "out"),             # L
    "kiwen": spec(F, F, F, F, "up"),              # OpenA
    "supa":  spec(E, E, E, E, "tucked"),          # FlatB
    "nena":  spec(B_, B_, B_, B_, "tucked"),      # BentB
    "sike":  spec(T, T, T, T, T),                 # O
    "telo":  spec(E, E, E, E, "out", True),       # 5
    "lili":  spec(T, E, E, E, T, True),           # 9
}
HANDSHAPE_CATEGORY = {
    "wan": "point", "tu": "v", "tawa": "point", "kiwen": "thumb",
    "supa": "flat", "nena": "bent", "sike": "pinch", "telo": "open",
    "lili": "pinch",
}
PRESERVED = ["ALA", "LUKA", "MI", "MOKU", "NI", "PAN", "PONA",
             "SINA", "SOWELI", "TOKI"]
REST_L = [235, 455]

# documented location phrase -> (right-hand xy, depth, contact?)
LOCATIONS = [
    ("opposite shoulder", [272, 302], -0.2, True),
    ("eye area", [395, 240], -0.3, True),
    ("at ear", [455, 250], -0.3, True),
    ("beside head", [445, 235], -0.2, False),
    ("side of head", [445, 235], -0.2, False),
    ("temple", [430, 215], -0.3, True),
    ("cheek", [420, 275], -0.3, True),
    ("chin", [370, 310], -0.4, True),
    ("mouth", [370, 295], -0.4, True),
    ("neck", [370, 330], -0.35, True),
    ("shoulder", [430, 320], -0.25, True),
    ("chest or belly", [360, 390], -0.35, True),
    ("chest", [360, 385], -0.35, True),
    ("belly", [360, 420], -0.3, True),
    ("other palm", [395, 400], 0.25, True),
    ("other hand", [395, 400], 0.25, True),
    ("wrist", [380, 400], 0.2, True),
]

def first_variant(form):
    """Display variant: prose up to the first Variant marker."""
    m = re.search(r"\bVariant\b", form)
    return (form[:m.start()] if m else form).strip()

def handshape_of(gloss, entry):
    hs = (entry.get("handshape") or "").strip()
    if hs:
        return hs.split("/")[0].strip(), hs
    if gloss.startswith("CL:"):
        base = gloss[3:].split("-")[0].lower()
        if base in HANDSHAPE_SPEC:
            return base, base + " (classifier handshape from gloss)"
    return None, hs

def parse(form):
    low = form.lower()
    two_sym = bool(re.search(r"palm\(s\)|hand\(s\)|finger\(s\)|thumb\(s\)|hands\b|both hands", low))
    base_hand = "other palm" in low or "other hand" in low or "flat other" in low
    loc, depth, contact = [425, 340], 0.3, False
    for phrase, xy, d, c in LOCATIONS:
        if phrase in low:
            loc, depth, contact = xy, d, c
            break
    orient = 0
    if "pointing down" in low or "fingertips pointing down" in low:
        orient = 180
    elif "pointing aside" in low or "pointing out" in low:
        orient = 90
    elif "pointing up" in low:
        orient = 0
    move = None
    for word, mv in [
        ("vertical circle", "circle-v"), ("horizontal circle", "circle-h"),
        ("alternating", "alternate"), ("move hand down", "down"),
        ("move hands down", "down"), ("move hand up", "up"),
        ("move hands up", "up"), ("move hand out", "out"),
        ("move hands out", "out"), ("move hand in", "in"),
        ("move hands in", "in"), ("move hand apart", "apart"),
        ("move hands apart", "apart"), ("move hand aside", "aside"),
        ("move hands aside", "aside"), ("across neck", "across"),
        ("side to side", "side"), ("wave", "wave"), ("shake", "shake"),
        ("trill", "trill"), ("flick", "flick"), ("flip", "flip"),
        ("tap", "tap"), ("brush", "brush"), ("flap", "flap"),
        ("twist", "twist"), ("draw shape", "draw"),
        ("up and down", "updown"), ("to destination", "out"),
        ("to recipient", "out"), ("from giver", "out"),
    ]:
        if word in low:
            move = mv
            break
    return {"two_sym": two_sym, "base_hand": base_hand, "loc": loc,
            "depth": depth, "contact": contact, "orient": orient,
            "move": move, "low": low}

def clamp(v, lo, hi):
    return max(lo, min(hi, v))

def pose(right, rdepth, hs, left=None, ldepth=0.15, lhs=None,
         rorient=0, lorient=0, contact="", brow="", mouth="",
         head_yaw=0, gaze="centre"):
    p = {"left_hand": left or REST_L, "right_hand": right,
         "left_depth": ldepth, "right_depth": rdepth,
         "left_shape": HANDSHAPE_CATEGORY.get(lhs, "open"),
         "right_shape": HANDSHAPE_CATEGORY.get(hs, "open"),
         "gaze": gaze}
    if lhs:
        p["left_handshape"] = HANDSHAPE_SPEC[lhs]
    if hs:
        p["right_handshape"] = HANDSHAPE_SPEC[hs]
    if rorient:
        p["right_orientation"] = rorient
    if lorient:
        p["left_orientation"] = lorient
    if contact:
        p["contact"] = contact
    if brow:
        p["brow"] = brow
    if mouth:
        p["mouth"] = mouth
    if head_yaw:
        p["head_yaw"] = head_yaw
    return p

def derive(gloss, entry):
    form = (entry.get("form") or "").strip()
    hs, hs_raw = handshape_of(gloss, entry)
    display = first_variant(form)
    f = parse(display)
    unknowns = []
    if not form:
        unknowns.append("no form documented in source (handshape only)"
                        if hs else "no form or handshape documented in source")
    if "no sign documented" in form.lower():
        unknowns.append("no sign documented; fingerspelled only in source")
    if gloss.startswith("CL:"):
        unknowns.append("classifier: location/movement are context-dependent in use; neutral hold shown")
    if not hs:
        unknowns.append("handshape not documented; open placeholder hand shown")
    x, y = f["loc"]
    depth, orient = f["depth"], f["orient"]
    # hand arrangement
    if f["base_hand"]:
        left, ldepth, lhs = [330, 415], 0.2, "supa"
    elif f["two_sym"]:
        left, ldepth, lhs = [640 - x, y], depth, hs
    else:
        left, ldepth, lhs = REST_L, 0.15, None
    lorient = -orient if f["two_sym"] and not f["base_hand"] else 0
    contact = "touch" if f["contact"] else ""
    brow = "furrow" if "furrow" in f["low"] else ""
    mouth = "flat" if "frown" in f["low"] else ""

    def P(rx, ry, rd=depth, ro=orient, lx=None, ly=None, c=contact, yaw=0):
        l = [lx, ly] if lx is not None else left
        return pose([clamp(rx, 90, 560), clamp(ry, 120, 540)], rd, hs,
                    left=l, ldepth=ldepth, lhs=lhs, rorient=ro,
                    lorient=lorient, contact=c, brow=brow, mouth=mouth,
                    head_yaw=yaw)

    mv = f["move"]
    if mv == "down":
        poses = [P(x, y - 35), P(x, y + 35)]
    elif mv == "up":
        poses = [P(x, y + 35), P(x, y - 35)]
    elif mv == "out":
        poses = [P(x, y, depth - 0.2), P(x + 25, y + 20, depth + 0.45)]
    elif mv == "in":
        poses = [P(x + 25, y + 20, depth + 0.4), P(x, y, depth - 0.2)]
    elif mv == "apart":
        poses = [P(x - 45, y, lx=640 - (x - 45), ly=y),
                 P(x + 45, y, lx=640 - (x + 45), ly=y)]
    elif mv in ("aside", "across", "side"):
        poses = [P(x - 45, y), P(x + 45, y)]
        if mv == "side":
            poses.append(P(x - 45, y))
    elif mv in ("circle-v", "circle-h", "twist"):
        poses = [P(x, y - 35), P(x + 40, y), P(x, y + 35), P(x - 40, y)]
    elif mv == "alternate":
        poses = [P(x, y - 30, lx=left[0], ly=y + 30),
                 P(x, y + 30, lx=left[0], ly=y - 30)]
    elif mv in ("wave", "shake", "trill", "flap"):
        poses = [P(x, y, ro=orient - 14), P(x + 18, y - 8, ro=orient + 14),
                 P(x, y, ro=orient - 14)]
    elif mv == "flick":
        poses = [P(x, y, ro=orient), P(x, y + 30, ro=orient + 70)]
    elif mv == "flip":
        poses = [P(x, y, ro=orient), P(x, y - 15, ro=orient + 160)]
    elif mv == "tap":
        poses = [P(x, y - 25, c=""), P(x, y, c="touch"), P(x, y - 25, c="")]
    elif mv == "brush":
        poses = [P(x, y + 35, c="brush"), P(x, y - 35, c="brush")]
    elif mv == "updown":
        poses = [P(x, y + 30), P(x, y - 30), P(x, y + 30)]
    elif mv == "draw":
        poses = [P(x - 50, y + 30), P(x, y - 40), P(x + 50, y + 30)]
    else:
        poses = [P(x, y), P(x, y - 8, c="hold" if contact else "")]
    if "shake head" in f["low"]:
        poses[0]["head_yaw"] = -6
        poses[-1]["head_yaw"] = 6
    full = []
    if hs:
        full.append(f"luka pona handshape {hs_raw}")
    if display:
        full.append("documented form (display variant): " + display)
    if entry.get("etymology"):
        full.append("etymology: " + entry["etymology"])
    full.append("schematic rig derivation from the documented description "
                "(tools/gen-lukapona-render-lexicon.py); placeholder, not "
                "signer-validated; palm orientation not encoded by the rig; "
                "dictionary warns it may be misleading or lack nuance")
    if unknowns:
        full.append("unknowns: " + "; ".join(unknowns))
    src = entry.get("source", "")
    video = entry.get("video", "")
    source = ("sona pona wiki, Dictionary of luka pona (CC BY-SA 3.0 or later "
              "for wiki text; per-sign video linked, never copied"
              + (f": {video}" if video else "") + ")")
    out = {"duration": 0.9 if len(poses) > 2 else 0.8,
           "full_form": "; ".join(full), "note": src,
           "placeholder": True, "poses": poses, "source": source,
           "validated": False}
    if hs:
        out["handshape"] = HANDSHAPE_SPEC[hs]
    return out

def main():
    args = [a for a in sys.argv[1:] if a != "--check"]
    check = "--check" in sys.argv
    here = pathlib.Path(__file__).resolve().parent.parent
    signscore = pathlib.Path(args[0]) if args else here.parent / "signscore"
    dict_path = signscore / "lexicon" / "lukapona.json"
    out_path = here / "examples" / "sign-lexicon-lukapona.json"
    dictionary = json.loads(dict_path.read_text())
    entries = dictionary["entries"]
    preserved = {}
    if out_path.exists():
        current = json.loads(out_path.read_text())
        for gloss in PRESERVED:
            if gloss in current.get("entries", {}):
                preserved[gloss] = current["entries"][gloss]
        # Borrowed whole-sign fallbacks (gen-fallback-lexicon.py):
        # preserved unless the gloss became documented.
        for gloss, entry in current.get("entries", {}).items():
            if entry.get("fallback") and entry.get("fallback_donor") \
                    and gloss not in entries:
                preserved[gloss] = entry
    render = {}
    for gloss in sorted(entries):
        if gloss in preserved:
            render[gloss] = preserved[gloss]
        else:
            render[gloss] = derive(gloss, entries[gloss])
    for gloss, entry in preserved.items():
        if gloss not in render:  # whole-sign fallback, not documented
            render[gloss] = entry
    render = dict(sorted(render.items()))
    doc = {
        "entries": render,
        "language": "lpsl",
        "note": ("Schematic render lexicon for all 143 documented luka pona "
                 "entries, generated by tools/gen-lukapona-render-lexicon.py "
                 "from signscore lexicon/lukapona.json (sona pona Dictionary "
                 "of luka pona, CC BY-SA 3.0 or later for wiki text; per-sign "
                 "videos linked, never copied). Every entry placeholder:true, "
                 "validated:false; poses are schematic derivations, not "
                 "signer-validated forms. 10 hand-tuned showcase entries "
                 "preserved verbatim. Borrowed whole-sign fallback "
                 "entries (fallback_donor, ^fb:<donor> opt-in, from "
                 "tools/gen-fallback-lexicon.py) may also be present; "
                 "they are not documented luka pona."),
        "version": 1,
    }
    text = json.dumps(doc, indent=1, sort_keys=True, ensure_ascii=False) + "\n"
    if check:
        if not out_path.exists() or out_path.read_text() != text:
            print("stale: regenerate with tools/gen-lukapona-render-lexicon.py")
            return 1
        print(f"current: {len(render)} luka pona render entries")
        return 0
    out_path.write_text(text)
    print(f"wrote {out_path}: {len(render)} entries "
          f"({len(preserved)} preserved hand-tuned)")
    return 0

if __name__ == "__main__":
    sys.exit(main())
