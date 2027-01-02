#!/usr/bin/env python3
"""Generate the NGT render lexicon from SignScore's documented entries.

Input:  signscore/lexicon/ngt.json (documented entries: candidates/note
        carry Global Signbank phonology prose -- handedness, handshape
        class label, location, movement, contact, repetition).
Output: examples/sign-lexicon-ngt.json (schematic rig poses).

Honesty contract: the documented entries are description evidence,
placeholder:true, validated:false. The poses generated here are a
SCHEMATIC DERIVATION for display, never a claim of the real form:
- one documented candidate is chosen as the display candidate (the
  first fully described one); the choice is named in full_form and
  the remaining candidates/ambiguity stay in the dictionary entry;
- Signbank handshape CLASS LABELS are mapped onto rig hand specs by
  the approximation table below. That mapping is a drawing
  approximation, NOT a conversion of the class taxonomy: several
  classes collapse onto one rig shape, palm orientation is not
  encoded by the rig, and letter orientation is mostly unrecorded in
  the tables (only #H up / #N down is observed, #J arc, #U
  supination, #X flexion, #Z motivated-shape path);
- #L (not public) and #R (gloss does not exist) are NOT documented
  entries and never enter the dictionary. They are generated here
  only as explicit borrowed FALLBACKS (common French-tradition/ASL
  shapes; NGT's alphabet is French-tradition one-handed), marked
  fallback:true so the engine warns on every use, until NGT evidence
  confirms or replaces them.
- whole-sign concept fallbacks (GAAN/WERKEN borrowed; VANDAAG/NACHT documented 2027-01-02/2026-12-30,
  from ASL, fallback_donor entries) are injected by
  tools/gen-fallback-lexicon.py from signscore data/concepts.json
  and preserved verbatim here; run that generator AFTER this one to
  reconcile them. They render only written GAAN^fb:ase etc. and
  are never documented NGT.

Regenerate after learner runs add NGT entries:
  python3 tools/gen-ngt-render-lexicon.py [path-to-signscore]
Check committed output is current (exit 1 if stale):
  python3 tools/gen-ngt-render-lexicon.py --check [path-to-signscore]
"""
import json
import pathlib
import re
import sys

# --- handshape class label -> rig spec (schematic approximation) ---
# Spec fields mirror signhand.go signHandSpec JSON.
def spec(i, m, r, p, thumb, spread=False):
    d = {"index": i, "middle": m, "ring": r, "pinky": p, "thumb": thumb}
    if spread:
        d["spread"] = True
    return d

F, E, C, B_, T = "folded", "extended", "curved", "bent", "touching"
CLASS_SPEC = {
    # letter classes (Signbank class name = letter, marked 'letter')
    "A": spec(F, F, F, F, "side"),
    "B": spec(E, E, E, E, "tucked"),
    "C": spec(C, C, C, C, "bent"),
    "D": spec(E, T, T, T, T),
    "E": spec(F, F, F, F, "tucked"),
    "F": spec(T, E, E, E, T, True),
    "G": spec(E, F, F, F, "out"),
    "I": spec(F, F, F, E, "across"),
    "K": spec(E, E, F, F, "between", True),
    "L": spec(E, F, F, F, "out"),
    "M": spec(F, F, F, F, "under-three"),
    # NGT class N is documented (learner #H/#N/#U entries) as index+
    # middle extended together -- NOT the ASL fist-with-thumb-under-two.
    "N": spec(E, E, F, F, "tucked"),
    "O": spec(T, T, T, T, T),
    "P": spec(E, E, F, F, "between", True),
    "Q": spec(T, C, C, F, T),          # documented as Baby_beak_open
    "R": spec(E, "crossed", F, F, "across"),
    "S": spec(F, F, F, F, "across"),
    "T": spec(F, F, F, F, "between"),
    "U": spec(E, E, F, F, "tucked"),   # class N in the tables; see #U
    "V": spec(E, E, F, F, "across", True),
    "W": spec(E, E, E, F, T, True),
    "X": spec(B_, F, F, F, "across"),  # documented as 1_curved
    "Y": spec(F, F, F, E, "out"),
    # numeric classes
    "1": spec(E, F, F, F, "across"),
    "2": spec(E, E, F, F, "across", True),
    "3": spec(E, E, E, F, T, True),
    "4": spec(E, E, E, E, "tucked", True),
    "5": spec(E, E, E, E, "out", True),
    # class 9's shape is not described in the entries read; bent pinch
    # is a placeholder drawing, flagged as such in full_form.
    "9": spec(B_, B_, F, F, T),
    # named classes
    "Money": spec(T, T, F, F, T),
    "Beak": spec(T, T, T, T, T),
    "Beak_open": spec(C, C, C, C, "bent"),
    "Beak2_open_spread": spec(C, C, C, C, "bent", True),
    "Baby_beak": spec(T, T, F, F, T),
    "Baby_beak_open": spec(T, C, C, F, T),
    "Baby_C": spec(C, C, C, C, "bent"),
    "C_spread": spec(C, C, C, C, "bent", True),
    "C2_spread": spec(C, C, C, C, "bent", True),
    "1_curved": spec(B_, F, F, F, "across"),
}
# closest rig category name per spec, for shape fallback/hints
def category(s):
    ext = [s[k] == E for k in ("index", "middle", "ring", "pinky")]
    if all(ext) and s.get("spread"):
        return "open"
    if all(ext):
        return "flat"
    if ext == [True, True, False, False]:
        return "v"
    if ext == [True, False, False, False]:
        return "point"
    if all(s[k] == F for k in ("index", "middle", "ring", "pinky")):
        return "thumb" if s["thumb"] == "up" else "fist"
    if T in s.values():
        return "pinch"
    if C in s.values():
        return "claw" if s.get("spread") else "curved"
    return "bent"

REST_L, REST_R = [235, 455], [405, 455]
# documented location -> (right-hand xy, depth) schematic anchor
LOCATIONS = [
    ("Head/Forehead", [400, 205], -0.35), ("Forehead", [400, 205], -0.35),
    ("Head/Eye", [395, 240], -0.3), ("Head/Ear", [455, 250], -0.3),
    ("Cheekbone", [430, 275], -0.3), ("Cheek", [430, 285], -0.3),
    ("chin", [385, 320], -0.35), ("Chin", [385, 320], -0.35),
    ("Head/Mouth", [375, 300], -0.35), ("Mouth", [375, 300], -0.35),
    ("Chest", [370, 395], -0.4), ("Shoulder", [450, 330], -0.25),
    ("Head", [400, 230], -0.3),
    ("Weak hand: palm", [395, 400], 0.25),
    ("Weak hand: finger tips", [395, 385], 0.25),
    ("Weak hand: thumb side", [380, 400], 0.25),
    ("weak-hand palm", [395, 400], 0.25),
    ("Neutral space", [430, 360], 0.35), ("neutral space", [430, 360], 0.35),
    ("Variable", [430, 360], 0.35),
]
ORIENTATION = [  # documented orientation word -> schematic degrees
    ("Ulnar", 60), ("ulnar", 60), ("Radial", -60), ("radial", -60),
    ("Finger tips", 0), ("Palm", 0), ("Back", 0), ("Base", 0),
    ("Counting", 0),
]

def display_candidate(entry):
    """First candidate that actually describes a form (not an implied/
    unread/named-only variant). Falls back to the note's documented
    form prose."""
    for c in entry.get("candidates", []):
        form = c.get("form", "")
        if re.search(r"handshape class|class [A-Za-z0-9_]|handedness|hands?\b.*class", form) \
                and "not read" not in form and "implied" not in form \
                and "NOT listed" not in form and "not used" not in form:
            return form, c.get("source", "")
    note = entry.get("note", "")
    m = re.search(r"(Documented (?:form|candidate)[^.]*\.)", note)
    if m:
        return m.group(1), entry.get("source", "")
    return note.split(". ")[0], entry.get("source", "")

def parse_form(form):
    """Structured interpretation of the phonology prose."""
    low = form.lower()
    two = bool(re.search(r"handedness 2|2 hands|two-handed|both hands", low))
    classes = re.findall(r"class ([A-Za-z0-9_]+)", form)
    # JAAR-D 'class Y > R (letter)': display the starting class
    dom = classes[0] if classes else None
    weak = None
    m = re.search(r"nondominant (?:handshape )?class ([A-Za-z0-9_]+)", form)
    if m:
        weak = m.group(1)
    elif two and len(classes) > 1:
        weak = classes[1]
    elif two:
        weak = dom
    loc, depth = [430, 360], 0.35
    for name, xy, d in LOCATIONS:
        if name in form:
            loc, depth = xy, d
            break
    direction = None
    for word in ("Downwards", "downwards", "Upwards", "upwards",
                 "Forwards", "forwards", "Backwards", "backwards",
                 "Sideways", "sideways", "Ipsilateral", "ipsilateral",
                 "Contralateral", "contralateral", "Towards location"):
        if word in form:
            direction = word.lower()
            break
    return {
        "two": two, "dom": dom, "weak": weak, "loc": loc, "depth": depth,
        "direction": direction,
        "arc": "Arc" in form or "arc" in form,
        "circle": "Circle" in form or "circle" in form,
        "repeated": "repeated" in low,
        "contact_initial": "initial contact" in low or "contact type Initial" in form or "contact Initial" in form,
        "contact_final": "final contact" in low or "contact type Final" in form or "contact Final" in form or "contact Double" in form,
        "contact_continuous": "continuous contact" in low or "continuous" in low,
        "contact_brush": "Brush" in form,
        "closing": "Closing" in form, "opening": "Opening" in form,
        "wiggling": "Wiggling" in form,
        "orientation": next((deg for w, deg in ORIENTATION if w in form), 0),
        "supination": "Supination" in form, "flexion": "Flexion" in form,
        "rotation": "Rotation" in form,
    }

def move(loc, depth, direction, arc=False, circle=False):
    x, y = loc
    dx = dy = dz = 0
    if direction in ("downwards",):
        dy = 70
    elif direction in ("upwards",):
        dy = -70
    elif direction in ("forwards", "towards location"):
        dz, dy = 0.55, 25
    elif direction in ("backwards",):
        dz, dy = -0.35, -15
    elif direction in ("sideways", "contralateral"):
        dx = -110
    elif direction in ("ipsilateral",):
        dx = 80
    if arc and dy == 0 and dx == 0:
        dy = 45
    return [max(90, min(560, x + dx)), max(120, min(540, y + dy))], max(-0.7, min(0.95, depth + dz))

def pose(right, rdepth, rspec, left=None, ldepth=0.15, lspec=None,
         rorient=0, lorient=0, contact="", head_yaw=0):
    p = {"left_hand": left or REST_L, "right_hand": right,
         "left_depth": ldepth, "right_depth": rdepth,
         "left_shape": category(lspec) if lspec else "open",
         "right_shape": category(rspec) if rspec else "open"}
    if lspec:
        p["left_handshape"] = lspec
    if rspec:
        p["right_handshape"] = rspec
    if rorient:
        p["right_orientation"] = rorient
    if lorient:
        p["left_orientation"] = lorient
    if contact:
        p["contact"] = contact
    if head_yaw:
        p["head_yaw"] = head_yaw
    return p

def derive(gloss, entry):
    form, cand_source = display_candidate(entry)
    f = parse_form(form)
    dom_spec = CLASS_SPEC.get(f["dom"]) if f["dom"] else None
    weak_spec = CLASS_SPEC.get(f["weak"]) if f["weak"] else None
    start, depth = f["loc"], f["depth"]
    end, end_depth = move(start, depth, f["direction"], f["arc"], f["circle"])
    if f["circle"]:
        mid = [start[0] + 55, start[1] - 30]
    elif f["arc"]:
        mid = [(start[0] + end[0]) // 2, min(start[1], end[1]) - 45]
    else:
        mid = [(start[0] + end[0]) // 2, (start[1] + end[1]) // 2]
    end_spec = dom_spec
    if f["closing"]:
        end_spec = CLASS_SPEC["S"]
    if f["opening"]:
        end_spec = CLASS_SPEC["5"]
    orient, end_orient = f["orientation"], f["orientation"]
    if f["supination"]:
        end_orient = orient - 55
    if f["rotation"]:
        end_orient = orient + 70
    if f["flexion"] and gloss == "#X":
        end_spec = CLASS_SPEC["1_curved"]

    def frame(xy, d, s, o, contact=""):
        if f["two"]:
            # symmetric: mirror; asymmetric: weak hand is the base the
            # dominant hand works on/above.
            if weak_spec and weak_spec != dom_spec:
                return pose(xy, d, s, left=[xy[0] - 70, xy[1] + 55],
                            ldepth=max(-0.4, d - 0.15), lspec=weak_spec,
                            rorient=o, contact=contact)
            return pose(xy, d, s, left=[640 - xy[0], xy[1]], ldepth=d,
                        lspec=weak_spec or s, rorient=o, lorient=-o,
                        contact=contact)
        return pose(xy, d, s, rorient=o, contact=contact)

    c_start = "touch" if (f["contact_initial"] or f["contact_continuous"]) else ""
    c_end = "brush" if f["contact_brush"] else (
        "hold" if f["contact_continuous"] else
        "touch" if f["contact_final"] else "")
    poses = [frame(start, depth, dom_spec, orient, c_start),
             frame(mid, (depth + end_depth) / 2, dom_spec,
                   (orient + end_orient) / 2),
             frame(end, end_depth, end_spec, end_orient, c_end)]
    if f["wiggling"]:
        poses = [frame([start[0] + dx, start[1]], depth, dom_spec, orient)
                 for dx in (-28, 28, -28, 28)]
    if f["repeated"]:
        poses = [poses[0], poses[2], poses[0], poses[2]]
    duration = 1.15 if f["repeated"] else 0.85
    return form, cand_source, f, poses, duration

# Explicit overrides where prose is insufficient. Each states why.
OVERRIDES = {}

def letter_entry(gloss, entry):
    letter = gloss[1]
    form, cand_source, f, poses, dur = derive(gloss, entry)
    # Letters sit in neutral space; orientation only where documented.
    orient = {"H": 0, "N": 180}.get(letter, 0)  # observed up/down contrast
    spec_ = CLASS_SPEC.get(f["dom"]) or CLASS_SPEC.get(letter)
    base = [435, 330]
    if letter == "J":  # class I + arc downwards > contralateral
        poses = [pose(base, 0.35, spec_, rorient=orient),
                 pose([400, 395], 0.4, spec_, rorient=orient - 40),
                 pose([345, 420], 0.45, spec_, rorient=orient - 70)]
    elif letter == "Z":  # class 1, motivated-shape path (trace)
        poses = [pose([385, 300], 0.35, spec_), pose([490, 300], 0.35, spec_),
                 pose([390, 395], 0.4, spec_), pose([495, 395], 0.4, spec_)]
    elif letter == "U":  # class N + palm orientation + supination
        poses = [pose(base, 0.35, spec_, rorient=0),
                 pose(base, 0.4, spec_, rorient=-55)]
    elif letter == "X":  # 1_curved + flexion
        poses = [pose(base, 0.35, CLASS_SPEC["1"], rorient=0),
                 pose(base, 0.35, CLASS_SPEC["1_curved"], rorient=25)]
    elif letter == "D":  # class 1, downwards; weak S role unrecorded
        poses = [pose([435, 300], 0.35, spec_), pose([435, 375], 0.35, spec_)]
    else:
        poses = [pose(base, 0.35, spec_, rorient=orient),
                 pose(base, 0.38, spec_, rorient=orient)]
    return form, cand_source, f, poses, 0.55

def build(signscore_dir):
    lex = json.loads((signscore_dir / "lexicon" / "ngt.json").read_text())
    entries = {}
    for gloss in sorted(lex["entries"]):
        e = lex["entries"][gloss]
        if gloss.startswith("#") and len(gloss) == 2:
            form, cand_source, f, poses, dur = letter_entry(gloss, e)
        elif gloss == "ALFABET":
            # Documented as the sequence '#A + FINGERSPELL', no own
            # phonology: display exactly that sequence schematically.
            form = "#A + FINGERSPELL (documented sequence; no own phonology claimed)"
            cand_source = e.get("source", "")
            a, c = CLASS_SPEC["A"], CLASS_SPEC["C_spread"]
            poses = [pose([435, 330], 0.35, a),
                     pose([407, 360], 0.35, c), pose([463, 360], 0.35, c),
                     pose([407, 360], 0.35, c)]
            dur, f = 1.4, {"dom": None}
        elif gloss == "NOT":
            # No manual form documented (paper's annotation gloss,
            # label unconfirmed): schematic headshake only, hands rest.
            form = "no manual form documented; schematic headshake only (NGT negation is nonmanual-dominant, Oomen & Pfau 2017)"
            cand_source = e.get("source", "")
            poses = [pose(REST_R, 0.15, None, head_yaw=-13),
                     pose(REST_R, 0.15, None, head_yaw=13),
                     pose(REST_R, 0.15, None, head_yaw=-13)]
            dur, f = 0.9, {"dom": None}
        elif gloss == "PT":
            # Display PT-1hand (variable-direction point); direction
            # here is schematic neutral-forward. IK/JIJ/IX below carry
            # the person-locus forms.
            form, cand_source, f, poses, dur = derive(gloss, e)
            form = ("PT-1hand: 1 hand, handshape class 1, location Neutral space, "
                    "movement direction Variable (displayed forward); senses "
                    "daar/dat/deze/die/dit/het/hij/hun/zij/jij/jou")
            cand_source = e["candidates"][1]["source"]
            p = CLASS_SPEC["1"]
            poses = [pose([420, 365], 0.3, p), pose([400, 350], 0.8, p)]
            dur = 0.7
        elif gloss == "WAAR":
            form = ("WAAR-A: two-handed symmetric, handshape class 5 on both hands, "
                    "neutral space, movement ipsilateral-and-contralateral, repeated")
            cand_source = e.get("source", "")
            s5 = CLASS_SPEC["5"]
            poses = [pose([455, 365], 0.35, s5, left=[185, 365], ldepth=0.35, lspec=s5),
                     pose([405, 365], 0.35, s5, left=[235, 365], ldepth=0.35, lspec=s5),
                     pose([455, 365], 0.35, s5, left=[185, 365], ldepth=0.35, lspec=s5),
                     pose([405, 365], 0.35, s5, left=[235, 365], ldepth=0.35, lspec=s5)]
            dur, f = 1.15, {"dom": "5"}
        else:
            form, cand_source, f, poses, dur = derive(gloss, e)
        variants = []
        for c in e.get("candidates", []):
            m = re.match(r"([A-Z0-9#][A-Z0-9#\-:]*)", c.get("form", ""))
            if m and m.group(1) not in variants:
                variants.append(m.group(1))
        class_note = ""
        if f.get("dom"):
            class_note = (f" Signbank handshape class {f['dom']} is drawn with the "
                          "generator's schematic class-to-rig approximation "
                          "(tools/gen-ngt-render-lexicon.py), not a conversion "
                          "of the class taxonomy; palm orientation is not encoded.")
        entries[gloss] = {
            "duration": dur,
            "placeholder": True,
            "validated": False,
            "source": e.get("source", ""),
            "full_form": (
                f"Display candidate (chosen for the signer; citation form not "
                f"established where variants exist): {form} "
                f"[{cand_source}]. Schematic rig derivation from that "
                f"description only -- placeholder, not signer-validated; "
                f"other candidates and the open ambiguity remain in the "
                f"dictionary entry.{class_note}"),
            "note": (f"confidence: {e.get('confidence') or 'unrecorded'}; "
                     f"{e.get('provenance') or 'provenance unrecorded'}"),
            "variants": variants,
            "poses": poses,
        }
    # Pointing forms: IX is the writing-system pointing gloss; IK/JIJ
    # are written shorthand for IX(1)/IX(2), documented under PT.
    pt = lex["entries"]["PT"]
    point, bhand = CLASS_SPEC["1"], CLASS_SPEC["B"]
    entries["IX"] = {
        "duration": 0.7, "placeholder": True, "validated": False,
        "source": pt.get("source", ""),
        "full_form": ("Pointing gloss IX(x): form follows the documented PT "
                      "lemma (PT-1hand class 1, variable direction); the hand "
                      "travels to the bound locus. Display candidate only; "
                      "PT-Bhand and other PT forms remain in the PT entry."),
        "note": "confidence: medium; description evidence via PT entry",
        "variants": ["PT-1hand", "PT-Bhand"],
        "poses": [pose([420, 365], 0.3, point), pose([455, 350], 0.55, point)],
    }
    entries["IK"] = {
        "duration": 0.7, "placeholder": True, "validated": False,
        "source": pt.get("source", ""),
        "full_form": ("Written shorthand for IX(1) (first person), not a "
                      "Signbank lemma. Display form PT-Bhand:1: 1 hand, "
                      "handshape class B, location Chest, contact Final; "
                      "senses ik/mij/mijn. Schematic derivation, placeholder."),
        "note": "confidence: medium; description evidence via PT entry",
        "variants": ["PT-Bhand:1"],
        "poses": [pose([425, 370], 0.1, bhand),
                  pose([375, 395], -0.4, bhand, contact="touch")],
    }
    # Borrowed fallback letters: NOT in the documented dictionary
    # (asserted), generated so FS-/#L/#R render with a warning.
    for gloss in ("#L", "#R"):
        assert gloss not in lex["entries"], (
            f"{gloss} is now documented; remove the fallback and "
            "document it properly instead")
    fb_base = [435, 330]
    entries["#L"] = {
        "duration": 0.55, "placeholder": True, "validated": False,
        "fallback": True,
        "source": ("Borrowed fallback, not documented NGT: common "
                   "French-tradition/ASL manual-alphabet L (index up + "
                   "thumb out). NGT #L Signbank page is not public; "
                   "fallback until NGT evidence confirms."),
        "full_form": ("FALLBACK #L: borrowed common French-tradition/ASL "
                      "shape (index extended up, thumb out, other fingers "
                      "folded). Not a documented NGT entry -- the #L "
                      "Signbank page is not public. Placeholder, not "
                      "signer-validated; replace when evidence lands."),
        "note": "fallback: borrowed letter, not documented NGT; confidence: unrecorded",
        "variants": [],
        "poses": [pose(fb_base, 0.35, CLASS_SPEC["L"]),
                  pose(fb_base, 0.38, CLASS_SPEC["L"])],
    }
    entries["#R"] = {
        "duration": 0.55, "placeholder": True, "validated": False,
        "fallback": True,
        "source": ("Borrowed fallback, not documented NGT: common "
                   "French-tradition/ASL manual-alphabet R (index+middle "
                   "crossed). NGT #R gloss does not exist in Signbank; "
                   "fallback until NGT evidence confirms."),
        "full_form": ("FALLBACK #R: borrowed common French-tradition/ASL "
                      "shape (index+middle extended and crossed, other "
                      "fingers folded). Not a documented NGT entry -- the "
                      "#R gloss does not exist in Signbank. Placeholder, "
                      "not signer-validated; replace when evidence lands."),
        "note": "fallback: borrowed letter, not documented NGT; confidence: unrecorded",
        "variants": [],
        "poses": [pose(fb_base, 0.35, CLASS_SPEC["R"]),
                  pose(fb_base, 0.38, CLASS_SPEC["R"])],
    }
    entries["JIJ"] = {
        "duration": 0.7, "placeholder": True, "validated": False,
        "source": pt.get("source", ""),
        "full_form": ("Written shorthand for IX(2) (second person), not a "
                      "Signbank lemma. Display form PT-1hand: 1 hand, "
                      "handshape class 1, neutral space, variable direction "
                      "(displayed toward the addressee); senses jij/jou among "
                      "others. Schematic derivation, placeholder."),
        "note": "confidence: medium; description evidence via PT entry",
        "variants": ["PT-1hand"],
        "poses": [pose([420, 365], 0.3, point), pose([395, 350], 0.85, point)],
    }
    # Preserve borrowed whole-sign fallbacks injected by
    # gen-fallback-lexicon.py (concept-keyed, ^fb:<donor> opt-in);
    # a gloss that became documented above wins over its fallback.
    current_path = (pathlib.Path(__file__).resolve().parent.parent
                    / "examples" / "sign-lexicon-ngt.json")
    if current_path.exists():
        current = json.loads(current_path.read_text())
        for gloss, entry in current.get("entries", {}).items():
            if entry.get("fallback") and entry.get("fallback_donor") \
                    and gloss not in entries:
                entries[gloss] = entry
    return {
        "version": 1,
        "language": "dse",
        "note": (
            "GENERATED by tools/gen-ngt-render-lexicon.py from signscore "
            "lexicon/ngt.json -- do not hand-edit. Every documented NGT "
            f"entry ({len(lex['entries'])}) plus IX/IK/JIJ pointing has a "
            "schematic display form derived from its documented candidate "
            "description. All entries placeholder:true, validated:false; "
            "handshape class labels are mapped to rig shapes by a documented "
            "approximation table, not converted. #L (page not public) and "
            "#R (gloss does not exist) are present only as borrowed "
            "fallback:true entries (common French-tradition/ASL shapes), "
            "not documented NGT; using them warns. Borrowed whole-sign "
            "fallback entries (fallback_donor, written GLOSS^fb:<donor>, "
            "from tools/gen-fallback-lexicon.py over signscore "
            "data/concepts.json) may also be present; they are donor "
            "forms for documented NGT gaps, not documented NGT."),
        "entries": entries,
    }

def main(argv):
    check = "--check" in argv
    args = [a for a in argv if a != "--check"]
    root = pathlib.Path(__file__).resolve().parent.parent
    signscore = pathlib.Path(args[0]) if args else root.parent / "signscore"
    out = root / "examples" / "sign-lexicon-ngt.json"
    text = json.dumps(build(signscore), ensure_ascii=False, indent=2,
                      sort_keys=True) + "\n"
    if check:
        if not out.exists() or out.read_text() != text:
            print(f"STALE: {out} differs from generated output; regenerate")
            return 1
        print(f"current: {out}")
        return 0
    out.write_text(text)
    print(f"wrote {out}")
    return 0

if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
