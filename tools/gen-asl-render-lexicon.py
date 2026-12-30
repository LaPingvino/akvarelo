#!/usr/bin/env python3
"""Generate the ASL render lexicon from SignScore's ASL dictionary.

Input:  signscore/lexicon/asl.json -- Conversation-1 entries plus
        the ASL-LEX 2.0 database import (tools/import-asl-lex.py in
        signscore; each imported entry carries asl_lex.phonology).
        Entries without an ASL-LEX record keep their poses from
        examples/sign-lexicon-asl-schematic.json.
Output: examples/sign-lexicon-asl.json (schematic rig poses).

Honesty contract: ASL-LEX phonology is researcher coding, not
signer validation; every entry placeholder:true, validated:false.
Mapping tables below are a SCHEMATIC APPROXIMATION for display:
- dominant handshape spec is derived from selected fingers +
  flexion + thumb position/contact + spread (principled, from the
  source fields), with label adjustments for named shapes;
- non-dominant handshape has only a label in the source, mapped by
  the label table (several labels collapse onto one rig shape);
- minor locations map to schematic signing-space anchors;
- movement type + second minor location give the pose path;
  where no second location is coded, the generic displacement is
  toward the midline (calibrated 2026-12-30: measured direction
  for that subset is side 46% / down 25% in 3D-LEX mocap and
  side 38% / down 14% in StudioGalt mocap, side movement toward
  midline 31/35; tools/calibrate-3dlex.py, calibrate-studiogalt.py);
  repetition repeats the path; contact sets contact/depth;
  ulnar rotation / flexion change / spread change animate the
  corresponding channel;
- ORIENTATION (palm/finger direction) is absent from ASL-LEX:
  poses use neutral orientation and every imported entry says so.
Credit: ASL-LEX 2.0, Sehyr et al. (2021) + Caselli et al. (2017);
CC BY-NC 4.0 adopted (BY vs BY-NC discrepancy, stricter governs);
videos © ASL-LEX.org, link-only, never copied.

Whole-sign concept fallbacks (fallback_donor entries, injected by
tools/gen-fallback-lexicon.py from signscore data/concepts.json)
are preserved verbatim here; run that generator after this one to
reconcile them. They are borrowed forms, never documented ASL.

Regenerate: python3 tools/gen-asl-render-lexicon.py [path-to-signscore]
Check:      python3 tools/gen-asl-render-lexicon.py --check [path]
"""
import json
import math
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
F, E, C, B, T = "folded", "extended", "curved", "bent", "touching"
REST_L, REST_R = [235, 455], [405, 455]
CREDIT = ("ASL-LEX 2.0 (Sehyr et al. 2021; Caselli et al. 2017), "
          "CC BY-NC 4.0 adopted; videos © ASL-LEX.org link-only")

# minor location -> (right-hand anchor xy, depth), schematic
LOC = {
    "Neutral": ([430, 360], 0.35), "HeadAway": ([470, 250], 0.15),
    "BodyAway": ([450, 390], 0.3), "HandAway": ([430, 370], 0.45),
    "ArmAway": ([470, 400], 0.3), "OtherAway": ([450, 350], 0.3),
    "Forehead": ([400, 205], -0.35), "HeadTop": ([400, 175], -0.3),
    "Eye": ([395, 240], -0.3), "CheekNose": ([415, 270], -0.35),
    "Mouth": ([380, 300], -0.35), "UpperLip": ([380, 290], -0.35),
    "Chin": ([385, 325], -0.35), "UnderChin": ([390, 345], -0.3),
    "Neck": ([400, 350], -0.35), "Clavicle": ([400, 370], -0.4),
    "Shoulder": ([455, 335], -0.25), "TorsoTop": ([390, 400], -0.4),
    "TorsoMid": ([390, 440], -0.4), "TorsoBottom": ([390, 480], -0.4),
    "Waist": ([395, 495], -0.35), "Hips": ([430, 510], -0.3),
    "UpperArm": ([480, 390], -0.1), "ElbowBack": ([500, 440], -0.1),
    "ForearmUlnar": ([470, 450], 0.1), "ForearmBack": ([470, 440], 0.05),
    "ForearmFront": ([455, 455], 0.2), "ForearmRadial": ([460, 445], 0.15),
    "WristBack": ([430, 430], 0.25), "WristFront": ([425, 440], 0.3),
    # hand-as-location: dominant hand at the non-dominant hand,
    # which sits at the neutral base (see derive()).
    "Palm": ([395, 400], 0.3), "PalmBack": ([395, 390], 0.25),
    "Heel": ([390, 420], 0.3), "FingerFront": ([395, 385], 0.3),
    "FingerBack": ([395, 380], 0.25), "FingerTip": ([395, 365], 0.3),
    "FingerRadial": ([375, 385], 0.3), "FingerUlnar": ([415, 385], 0.3),
    "Other": ([430, 340], 0.2),
}
HAND_LOCS = {"Palm", "PalmBack", "Heel", "FingerFront", "FingerBack",
             "FingerTip", "FingerRadial", "FingerUlnar"}


def spec(i, m, r, p, thumb, spread=False):
    d = {"index": i, "middle": m, "ring": r, "pinky": p, "thumb": thumb}
    # rig model: spread needs a raised finger to spread
    if spread and any(v in (E, B, C, "crossed") for v in (i, m, r, p)):
        d["spread"] = True
    return d


def category(s):
    if not s:
        return "open"
    ext = [s[k] == E for k in ("index", "middle", "ring", "pinky")]
    if all(ext):
        return "open" if s.get("spread") else "flat"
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


# Non-dominant label -> spec (label only in source; approximation).
# Dominant labels that need adjustment beyond selected-fingers
# derivation are handled in dominant_spec().
LABEL_SPEC = {
    "1": spec(E, F, F, F, "across"), "3": spec(E, E, F, F, "out", True),
    "4": spec(E, E, E, E, "tucked", True), "5": spec(E, E, E, E, "out", True),
    "7": spec(B, B, B, E, T), "8": spec(T, E, E, E, T, True),
    "a": spec(F, F, F, F, "side"), "A": spec(F, F, F, F, "side"),
    "b": spec(E, E, E, E, "tucked"), "B": spec(E, E, E, E, "tucked"),
    "c": spec(C, C, C, C, "bent"), "C": spec(C, C, C, C, "bent"),
    "d": spec(E, T, T, T, T), "e": spec(F, F, F, F, "tucked"),
    "f": spec(T, E, E, E, T, True), "g": spec(E, F, F, F, "out"),
    "h": spec(E, E, F, F, "tucked"), "i": spec(F, F, F, E, "across"),
    "k": spec(E, E, F, F, "between", True), "l": spec(E, F, F, F, "out"),
    "o": spec(T, T, T, T, T), "O": spec(T, T, T, T, T),
    "p": spec(E, E, F, F, "between", True), "r": spec(E, "crossed", F, F, "across"),
    "s": spec(F, F, F, F, "across"), "S": spec(F, F, F, F, "across"),
    "t": spec(F, F, F, F, "between"), "v": spec(E, E, F, F, "across", True),
    "w": spec(E, E, E, F, T, True), "y": spec(F, F, F, E, "out"),
    "open_b": spec(E, E, E, E, "out"), "flat_b": spec(E, E, E, E, "tucked"),
    "closed_b": spec(E, E, E, E, "tucked"), "curved_b": spec(C, C, C, C, "tucked"),
    "curved_5": spec(C, C, C, C, "bent", True),
    "flatspread_5": spec(E, E, E, E, "out", True),
    "stacked_5": spec(B, B, B, B, "bent", True),
    "baby_o": spec(T, T, F, F, T), "flat_o": spec(B, B, B, B, "bent"),
    "open_8": spec(B, E, E, E, "out", True), "bent_1": spec(B, F, F, F, "across"),
    "curved_1": spec(C, F, F, F, "across"), "flat_1": spec(E, F, F, F, "out"),
    "bent_v": spec(B, B, F, F, "across", True),
    "curved_v": spec(C, C, F, F, "across", True),
    "flat_v": spec(E, E, F, F, "across", True),
    "open_h": spec(E, E, F, F, "out"), "flat_h": spec(E, E, F, F, "tucked"),
    "curved_h": spec(C, C, F, F, "tucked"),
    "curved_l": spec(C, F, F, F, "out"), "bent_l": spec(B, F, F, F, "out"),
    "flat_m": spec(E, E, E, F, "tucked"),
    "flat_n": spec(E, E, F, F, "tucked"),
    "horns": spec(E, F, F, E, "across"), "flat_horns": spec(E, F, F, E, "out"),
    "ily": spec(E, F, F, E, "out"), "flat_ily": spec(E, F, F, E, "out"),
    "goody_goody": spec(E, F, F, E, "out"),
    "open_e": spec(C, C, C, C, "tucked"), "closed_e": spec(F, F, F, F, "tucked"),
    "spread_e": spec(C, C, C, C, "tucked", True),
    "spread_open_e": spec(C, C, C, C, "bent", True),
    "open_f": spec(T, E, E, E, T, True),
    "curved_4": spec(C, C, C, C, "tucked", True),
    "flat_4": spec(E, E, E, E, "tucked", True),
    # violation/lax labels: shape not cleanly coded; neutral open
    # hand, flagged in full_form via the label itself.
    "DominanceConditionViolation": spec(E, E, E, E, "out", True),
    "SymmetryViolation": spec(E, E, E, E, "out", True),
    "Lax": spec(C, C, C, C, "bent"),
}

FLEX_STATE = {"FullyOpen": E, "Flat": E, "Bent": B, "Curved": C,
              "FullyClosed": F, "Stacked": B, "Crossed": "crossed"}


def dominant_spec(phon):
    """Selected fingers + flexion + thumb + spread -> rig spec."""
    sel = phon.get("sel", "imrp")
    state = FLEX_STATE.get(phon.get("flex", ""), E)
    fingers = {}
    for letter, name in zip("imrp", ("index", "middle", "ring", "pinky")):
        fingers[name] = state if letter in sel else F
    if phon.get("flex") == "Crossed" and "i" in sel and "m" in sel:
        fingers["index"], fingers["middle"] = E, "crossed"
    if "t" in sel:
        thumb = "out" if phon.get("thumb_pos") == "Open" else "up"
        if phon.get("flex") in ("Curved", "Bent"):
            thumb = "bent"
    elif phon.get("thumb_contact") == "1":
        thumb = T
        # thumb touching selected fingers: they touch back (baby_o, f, o)
        for name in fingers:
            if fingers[name] in (E, C, B):
                fingers[name] = T
    elif phon.get("thumb_pos") == "Open":
        thumb = "out"
    else:
        thumb = "tucked" if phon.get("hs") in ("b", "flat_b", "closed_b", "e") else "across"
    return spec(fingers["index"], fingers["middle"], fingers["ring"],
                fingers["pinky"], thumb, phon.get("spread") == "1")


def changed_spec(s, phon):
    """End-of-sign spec when flexion/spread change is coded."""
    out = dict(s)
    if phon.get("flex_change") == "1":
        # direction not coded; schematic close (most common reading)
        for k in ("index", "middle", "ring", "pinky"):
            if out[k] == E:
                out[k] = C
    if phon.get("spread_change") == "1":
        raised = any(out[k] in (E, B, C, "crossed")
                     for k in ("index", "middle", "ring", "pinky"))
        if raised and not out.get("spread"):
            out["spread"] = True
        elif out.get("spread"):
            del out["spread"]
    return out


def pose(right, rdepth, rspec, left, ldepth, lspec, rorient=0, lorient=0,
         contact=""):
    p = {"left_hand": left, "right_hand": right, "left_depth": ldepth,
         "right_depth": rdepth, "left_shape": category(lspec),
         "right_shape": category(rspec)}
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
    return p


def clamp(xy):
    return [max(80, min(570, round(xy[0]))), max(110, min(550, round(xy[1])))]


def path_points(start, end, move):
    """Schematic path keyframes (xy list) for a movement type."""
    sx, sy = start
    ex, ey = end
    if move == "None" or start == end:
        return [start, end] if start != end else [start, [sx, sy + 12]]
    if move == "Curved":
        return [start, [(sx + ex) / 2, min(sy, ey) - 45], end]
    if move == "Circular":
        cx, cy, r = (sx + ex) / 2, (sy + ey) / 2, 42
        return [[cx + r * math.cos(a), cy + r * math.sin(a)]
                for a in (-1.57, 0, 1.57, 3.14, 4.71)]
    if move == "BackAndForth":
        return [start, end, start, end]
    if move == "Z-shaped":
        return [start, [ex, sy], [sx, ey], end]
    if move == "X-shaped":
        return [start, end, [sx, ey], [ex, sy]]
    return [start, [(sx + ex) / 2, (sy + ey) / 2], end]  # Straight/Other


def derive(gloss, entry):
    rec = entry["asl_lex"]
    phon = rec["phonology"]
    dom = dominant_spec(phon)
    dom_end = changed_spec(dom, phon)
    typ = phon.get("type", "OneHanded")
    start, sdepth = LOC.get(phon.get("minor", "Neutral"), LOC["Neutral"])
    end_loc = phon.get("minor2")
    if end_loc and end_loc in LOC:
        end, edepth = LOC[end_loc]
    elif phon.get("move") in ("Straight", "Curved", "Other"):
        end, edepth = [start[0] - 55, start[1] + 15], min(0.9, sdepth + 0.2)
    else:
        end, edepth = start, sdepth
    pts = path_points(start, end, phon.get("move", "None"))
    if phon.get("repeat") == "1" and len(pts) > 1:
        pts = pts + pts[1:]
    contact = "touch" if phon.get("contact") == "1" else ""
    ulnar = 55 if phon.get("ulnar") == "1" else 0

    nd_label = phon.get("ndhs")
    nd = LABEL_SPEC.get(nd_label) if nd_label else None
    poses = []
    n = len(pts)
    for i, xy in enumerate(pts):
        frac = i / max(1, n - 1)
        depth = round(sdepth + (edepth - sdepth) * frac, 2)
        rspec = dom_end if i == n - 1 and dom_end != dom else dom
        rorient = round(ulnar * frac)
        if typ == "OneHanded":
            left, ldepth, lspec, lorient = REST_L, 0.15, None, 0
        elif typ == "SymmetricalOrAlternating":
            left = clamp([640 - xy[0], xy[1] + (18 if i % 2 else 0)])
            ldepth, lspec, lorient = depth, nd or dom, -rorient
        else:  # asymmetrical / violations: non-dominant base hand
            if phon.get("minor") in HAND_LOCS or end_loc in HAND_LOCS:
                left, ldepth = [395, 400], 0.25
            else:
                left, ldepth = [300, 410], 0.2
            lspec, lorient = nd or dom, 0
        poses.append(pose(clamp(xy), depth, rspec, left, ldepth, lspec,
                          rorient, lorient,
                          contact if i in (0, n - 1) else ""))
    form = (f"ASL-LEX {rec['entry_id']}: hs={phon.get('hs')}"
            + (f" ndhs={nd_label}" if nd_label else "")
            + f" type={typ} move={phon.get('move')} "
              f"loc={phon.get('major')}/{phon.get('minor')}"
              + (f">{end_loc}" if end_loc else "")
            + "; schematic derivation, orientation not in source")
    return {
        "duration": 0.9 if phon.get("repeat") == "1" else 0.75,
        "placeholder": True, "validated": False,
        "source": f"{CREDIT}; entry {rec['entry_id']}",
        "note": ("Documented-from-database (ASL-LEX 2.0 researcher "
                 "coding), not signer-validated. Poses are a schematic "
                 "derivation; orientation absent from source, neutral "
                 "here. Reference video © ASL-LEX.org, link-only."),
        "full_form": form,
        "poses": poses,
    }


def build(signscore):
    dict_path = signscore / "lexicon" / "asl.json"
    dictionary = json.loads(dict_path.read_text())
    schematic = json.loads(
        (ROOT / "examples" / "sign-lexicon-asl-schematic.json").read_text())
    entries = {}
    for gloss, entry in sorted(dictionary["entries"].items()):
        if "asl_lex" in entry:
            entries[gloss] = derive(gloss, entry)
        elif gloss in schematic["entries"]:
            entries[gloss] = schematic["entries"][gloss]
        else:
            raise SystemExit(f"{gloss}: no ASL-LEX record and no schematic poses")
    entries["IX"] = schematic["entries"]["IX"]
    # Preserve borrowed whole-sign fallbacks injected by
    # gen-fallback-lexicon.py (concept-keyed, ^fb:<donor> opt-in);
    # a gloss that became documented above wins over its fallback.
    current_path = ROOT / "examples" / "sign-lexicon-asl.json"
    if current_path.exists():
        current = json.loads(current_path.read_text())
        for gloss, entry in current.get("entries", {}).items():
            if entry.get("fallback") and entry.get("fallback_donor") \
                    and gloss not in entries:
                entries[gloss] = entry
    return {"version": 1, "language": "ase",
            "entries": dict(sorted(entries.items()))}


def main():
    args = [a for a in sys.argv[1:] if a != "--check"]
    signscore = pathlib.Path(args[0]) if args else ROOT.parent / "signscore"
    out = build(signscore)
    text = json.dumps(out, ensure_ascii=False, separators=(",", ":")) + "\n"
    target = ROOT / "examples" / "sign-lexicon-asl.json"
    print(f"render entries={len(out['entries'])} bytes={len(text)}")
    if "--check" in sys.argv:
        if not target.exists() or target.read_text() != text:
            print("examples/sign-lexicon-asl.json stale; rerun generator",
                  file=sys.stderr)
            return 1
        print("examples/sign-lexicon-asl.json current")
        return 0
    target.write_text(text)
    return 0


if __name__ == "__main__":
    sys.exit(main())
