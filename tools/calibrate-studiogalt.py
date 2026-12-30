#!/usr/bin/env python3
"""StudioGalt mocap calibration: measured features vs schematic poses.

Reads the StudioGalt Sign Language Mocap Archive JSON pose pack
(CC0, hearing signer -- NOT a substitute for Deaf-led translation;
audited motions: 0 of 2,735 current at check 2026-12-30, so this
uses current unaudited motions and says so) from a local cache,
never committed. Forward kinematics over the Mixamo skeleton gives
hand/head/chest positions and finger segment directions, so unlike
3D-LEX body pose this also measures finger flexion / selected
fingers. Diffs measured features against ASL-LEX 2.0 phonology in
signscore lexicon/asl.json and our schematic render poses, in the
same channels as tools/calibrate-3dlex.py, and measures signread
candidate recall@1/5/10 (baseline motion features vs +observed
location/handedness/contact vs +measured finger extension).

Schematic poses stay placeholder/unvalidated whatever the rates
say; this is a calibration report, not a pose replacement.

Usage:
  python3 tools/calibrate-studiogalt.py [--cache=~/workspace/cache/studiogalt]
      [--signscore=../signscore] [--json-out=report.json]
Cache holds catalog.csv + json.zip (release pack SLMA-*-json.zip).
"""
import collections
import csv
import io
import json
import math
import pathlib
import re
import statistics
import sys
import zipfile

FINGERS = {"t": "Thumb", "i": "Index", "m": "Middle", "r": "Ring",
           "p": "Pinky"}


def qmul(a, b):
    x, y, z, w = a
    X, Y, Z, W = b
    return [w * X + x * W + y * Z - z * Y,
            w * Y - x * Z + y * W + z * X,
            w * Z + x * Y - y * X + z * W,
            w * W - x * X - y * Y - z * Z]


def qrot(q, v):
    x, y, z, w = q
    cx, cy, cz = y * v[2] - z * v[1], z * v[0] - x * v[2], x * v[1] - y * v[0]
    return [v[0] + 2 * (w * cx + y * cz - z * cy),
            v[1] + 2 * (w * cy + z * cx - x * cz),
            v[2] + 2 * (w * cz + x * cy - y * cx)]


def world_positions(d, fi):
    bones, parents = d["bones"], d["parents"]
    # older exports in metres, newer in centimetres: normalise by
    # hips height (1.0756 m in the metre exports)
    scale = d["hips_pos"][1] / 1.0756 if d["hips_pos"][1] > 10 else 1.0
    quats = [d["quats"][b][fi * 4:fi * 4 + 4] for b in bones]
    wq, wp = [None] * len(bones), [None] * len(bones)
    for _ in range(len(bones)):
        done = True
        for i, b in enumerate(bones):
            if wq[i] is not None:
                continue
            p = parents[i]
            if p == -1:
                wq[i] = quats[i]
                wp[i] = [x / scale for x in d["hips_pos"][fi * 3:fi * 3 + 3]]
            elif wq[p] is not None:
                wq[i] = qmul(wq[p], quats[i])
                r = qrot(wq[p], [x / scale for x in d["rest"][b]["t"]])
                wp[i] = [wp[p][j] + r[j] for j in range(3)]
            else:
                done = False
        if done:
            break
    return {b.split(":")[-1]: wp[i] for i, b in enumerate(bones)}


def median_pt(pts):
    return [statistics.median([p[j] for p in pts]) for j in range(3)]


def reversals(pts):
    """Direction reversals along dominant axis, swings over 40 mm."""
    if len(pts) < 10:
        return 0
    ranges = [max(p[j] for p in pts) - min(p[j] for p in pts)
              for j in range(3)]
    axis = max(range(3), key=lambda j: ranges[j])
    if ranges[axis] < 0.06:
        return 0
    vals = [p[axis] for p in pts]
    w = 9
    sm = [sum(vals[max(0, i - w):i + w + 1]) /
          len(vals[max(0, i - w):i + w + 1]) for i in range(len(vals))]
    extrema = [sm[0]]
    for v in sm[1:]:
        if len(extrema) % 2 == 1:
            if v > extrema[-1]:
                extrema[-1] = v
            elif extrema[-1] - v > 0.04:
                extrema.append(v)
        else:
            if v < extrema[-1]:
                extrema[-1] = v
            elif v - extrema[-1] > 0.04:
                extrema.append(v)
    return max(0, len(extrema) - 2)


def angle(a, b):
    da = math.sqrt(sum(x * x for x in a))
    db = math.sqrt(sum(x * x for x in b))
    if da < 1e-6 or db < 1e-6:
        return 0.0
    c = sum(a[i] * b[i] for i in range(3)) / (da * db)
    return math.degrees(math.acos(max(-1, min(1, c))))


def sub(a, b):
    return [a[j] - b[j] for j in range(3)]


def finger_bend(pos, side, finger):
    """Total bend (deg) across finger joints at one frame."""
    pts = [pos[f"{side}Hand"]] + \
          [pos[f"{side}Hand{finger}{k}"] for k in (1, 2, 3)]
    segs = [sub(pts[i + 1], pts[i]) for i in range(3)]
    return angle(segs[0], segs[1]) + angle(segs[1], segs[2])


def features(d):
    frames = [world_positions(d, fi) for fi in range(d["frames"])]
    L = [f["LeftHand"] for f in frames]
    R = [f["RightHand"] for f in frames]
    # some exports drop the Head bone; Neck + 18 cm approximates it
    head = [f.get("Head") or [f["Neck"][0], f["Neck"][1] + 0.18,
                              f["Neck"][2]] for f in frames]
    chest = [f["Spine2"] for f in frames]
    # motions start/end in T-pose: signing segment = a hand raised
    # into signing space (not out at T-pose width, not down at rest)
    def in_space(p):
        return p[1] > 0.95 and abs(p[0]) < 0.48
    act = [i for i in range(len(frames))
           if in_space(L[i]) or in_space(R[i])]
    if not act:
        raise ValueError("no active segment")
    a, b = act[0], act[-1]
    low_l = [p for p in L if p[1] < 0.9] or L[:15]
    low_r = [p for p in R if p[1] < 0.9] or R[:15]
    rest_l, rest_r = median_pt(low_l), median_pt(low_r)

    def travel(H):
        return sum(math.dist(H[i], H[i - 1]) for i in range(a + 1, b + 1))

    tl, tr = travel(L), travel(R)
    dom = "Right" if tr >= tl else "Left"
    H, O = (R, L) if dom == "Right" else (L, R)
    rest_h = rest_r if dom == "Right" else rest_l
    rest_o = rest_l if dom == "Right" else rest_r
    pts = H[a:b + 1]
    other_exc = max(math.dist(O[i], rest_o) for i in range(a, b + 1))
    hz = statistics.median([head[i][1] for i in range(a, b + 1)])
    cz = statistics.median([chest[i][1] for i in range(a, b + 1)])
    med = median_pt(pts)
    if med[1] >= hz - 0.22:
        band = "Head"
    elif med[1] >= cz - 0.35 and abs(med[2]) < 0.18:
        band = "Body"
    else:
        band = "Neutral"
    # contact measured fingertip-to-target: hand centre to chest
    # centre never gets close even when fingertips touch
    tips = [[frames[i][f"{dom}Hand{fn}3"] for fn in FINGERS.values()]
            for i in range(a, b + 1)]
    otips = [[frames[i][f"{'Left' if dom == 'Right' else 'Right'}"
                        f"Hand{fn}3"] for fn in FINGERS.values()]
             for i in range(a, b + 1)]
    mind_hands = min(math.dist(t, o) for ts, os_ in zip(tips, otips)
                     for t in ts for o in os_)
    mind_head = min(math.dist(t, head[a + j])
                    for j, ts in enumerate(tips) for t in ts)
    mind_body = min(math.dist(t, chest[a + j])
                    for j, ts in enumerate(tips) for t in ts)
    if mind_head < 0.22:
        anchor = "Head"
    elif mind_hands < 0.16:
        anchor = "Hand"
    elif mind_body < 0.20:
        anchor = "Body"
    else:
        anchor = "Neutral"
    exc = [math.dist(p, rest_h) for p in pts]
    core = [p for p, e in zip(pts, exc) if e > 0.65 * max(exc)] or pts
    k = max(1, len(core) // 10)
    st, en = median_pt(core[:k]), median_pt(core[-k:])
    disp = [en[j] - st[j] for j in range(3)]  # x side, y up, z fwd?
    axis = max(range(3), key=lambda j: abs(disp[j]))
    if abs(disp[axis]) < 0.06:
        direction = "small"
    elif axis == 1:
        direction = "up" if disp[1] > 0 else "down"
    elif axis == 2:
        direction = "forward" if disp[2] > 0 else "back"
    else:
        direction = "side"
    # finger bend: median over core frames (middle of active span)
    mid = list(range(a + (b - a) // 4, a + 3 * (b - a) // 4 + 1)) or [a]
    bend = {}
    for code, name in FINGERS.items():
        bend[code] = round(statistics.median(
            [finger_bend(frames[i], dom, name) for i in mid]), 1)
    ranges = [max(p[j] for p in pts) - min(p[j] for p in pts)
              for j in range(3)]
    return {
        "frames": d["frames"], "active": b - a + 1, "dom": dom,
        "two_handed": other_exc > 0.22, "band": band, "anchor": anchor,
        "range": [round(x, 3) for x in ranges],
        "mind_hands": round(mind_hands, 3),
        "mind_head": round(mind_head, 3),
        "mind_body": round(mind_body, 3),
        "contact": min(mind_head, mind_body, mind_hands) < 0.16,
        "disp": [round(x, 3) for x in disp], "direction": direction,
        "reversals": reversals(core), "travel": round(max(tl, tr), 3),
        "bend": bend,
        "extended": "".join(c for c in "timrp" if bend[c] < 70),
    }


def render_direction(entry):
    poses = entry.get("poses") or []
    if len(poses) < 2:
        return "small"
    a, b = poses[0], poses[-1]
    dx = b["right_hand"][0] - a["right_hand"][0]
    dy = b["right_hand"][1] - a["right_hand"][1]
    dd = b.get("right_depth", 0) - a.get("right_depth", 0)
    if abs(dd) > 0.45 and abs(dx) < 60 and abs(dy) < 60:
        return "forward" if dd > 0 else "back"
    if max(abs(dx), abs(dy)) < 40:
        return "small"
    if abs(dy) >= abs(dx):
        return "up" if dy < 0 else "down"
    return "side"


def rate(counter, keys):
    n = sum(counter[k] for k in keys if k in counter)
    d = sum(counter.values())
    return {"agree": n, "n": d, "rate": round(n / d, 3) if d else None}


def norm(s):
    return re.sub(r"[^A-Z0-9]", "", s.upper())


def main():
    opts = {"cache": str(pathlib.Path.home() / "workspace/cache/studiogalt"),
            "signscore": "../signscore", "json-out": ""}
    for arg in sys.argv[1:]:
        if arg.startswith("--") and "=" in arg:
            k, v = arg[2:].split("=", 1)
            opts[k] = v
    here = pathlib.Path(__file__).resolve().parent.parent
    cache = pathlib.Path(opts["cache"]).expanduser()
    ss = (here / opts["signscore"]).resolve()
    asl = json.loads((ss / "lexicon/asl.json").read_text())["entries"]
    asl_render = json.loads(
        (here / "examples/sign-lexicon-asl.json").read_text())["entries"]
    pool = {g: e for g, e in asl.items() if "asl_lex" in e}
    amap = {norm(g): g for g in pool}

    rows = list(csv.DictReader(open(cache / "catalog.csv")))
    cur = [r for r in rows if r["status"] == "current"]
    audited = [r for r in cur if r["audited"] == "yes"]

    zf = zipfile.ZipFile(cache / "json.zip")
    index = list(csv.DictReader(io.TextIOWrapper(
        zf.open([n for n in zf.namelist()
                 if n.endswith("index.csv")][0]), encoding="utf-8")))
    prefix = [n for n in zf.namelist()
              if n.endswith("index.csv")][0].rsplit("/", 1)[0] + "/"

    # one motion per gloss: prefer non-Alt/Var, then earliest date
    best = {}
    for r in index:
        gloss = None
        for cand in (r["group"], r["name"]):
            c = re.sub(r"\b(Alt|Var|Other|Ext|1H|2H)\b.*", "", cand).strip()
            c = re.sub(r"\s+\d+$", "", c)
            c = re.sub(r"\s*\(.*\)\s*$", "", c).strip()
            if norm(c) in amap:
                gloss = amap[norm(c)]
                break
        if not gloss:
            continue
        alt = bool(re.search(r"\b(Alt|Var|Other)\b", r["name"]))
        key = (alt, r["date"])
        if gloss not in best or key < best[gloss][0]:
            best[gloss] = (key, r)

    feats, skipped = {}, []
    for gloss, (_, r) in sorted(best.items()):
        try:
            d = json.loads(zf.read(prefix + r["file"]))
            feats[gloss] = features(d)
            feats[gloss]["motion"] = r["id"]
        except Exception as e:
            skipped.append({"gloss": gloss, "why": str(e)})

    report = {
        "source": "StudioGalt Sign Language Mocap Archive, CC0, "
                  "hearing signer, not a substitute for Deaf-led "
                  "translation; cite Studio Galt (2026) "
                  "doi:10.5281/zenodo.24378054; raw cache outside repo",
        "catalog": {"current_motions": len(cur),
                    "audited": len(audited),
                    "json_pack_motions": len(index)},
        "overlap_glosses": len(best), "usable": len(feats),
        "skipped": skipped,
    }

    loc, loc_a, hand, rep, contact, direc = (collections.Counter()
                                             for _ in range(6))
    sel_exact, sel_jac, flexc = collections.Counter(), [], collections.Counter()
    for gloss, f in feats.items():
        ph = pool[gloss]["asl_lex"]["phonology"]
        loc[(ph["major"], f["band"])] += 1
        loc_a[(ph["major"], f["anchor"])] += 1
        hand[(ph["type"] != "OneHanded", f["two_handed"])] += 1
        rep[(ph["repeat"] == "1", f["reversals"] >= 1)] += 1
        if ph.get("contact") in ("0", "1"):
            contact[(ph["contact"] == "1", f["contact"])] += 1
        if gloss in asl_render:
            rd = render_direction(asl_render[gloss])
            if rd != "small" and f["direction"] != "small":
                direc[(rd, f["direction"])] += 1
        sel = ph.get("sel") or ""
        if sel:
            meas = f["extended"]
            sel_exact[sel == meas] += 1
            inter = len(set(sel) & set(meas))
            union = len(set(sel) | set(meas)) or 1
            sel_jac.append(inter / union)
        if ph.get("flex") in ("FullyOpen", "Flat", "Curved", "Bent",
                              "FullyClosed") and sel:
            fingers = [c for c in sel if c != "t"] or list(sel)
            mean_bend = statistics.mean(f["bend"][c] for c in fingers)
            lex_open = ph["flex"] in ("FullyOpen", "Flat")
            flexc[(lex_open, mean_bend < 70)] += 1
    report["agreement"] = {
        "location_major_vs_median_band": {
            "confusion": {f"{k[0]}->{k[1]}": v
                          for k, v in sorted(loc.items())},
            **rate(loc, [k for k in loc if k[0] == k[1] or
                         (k[0] in ("Hand", "Arm") and
                          k[1] in ("Neutral", "Body"))])},
        "location_major_vs_anchor_band": {
            "confusion": {f"{k[0]}->{k[1]}": v
                          for k, v in sorted(loc_a.items())},
            **rate(loc_a, [k for k in loc_a if k[0] == k[1]])},
        "handedness_vs_asllex_type": {
            "confusion": {f"lex2={k[0]},meas2={k[1]}": v
                          for k, v in sorted(hand.items(), key=str)},
            **rate(hand, [(True, True), (False, False)])},
        "repetition_vs_asllex_repeat": {
            "confusion": {f"lex={k[0]},meas={k[1]}": v
                          for k, v in sorted(rep.items(), key=str)},
            **rate(rep, [(True, True), (False, False)])},
        "contact_vs_asllex_contact": {
            "confusion": {f"lex={k[0]},meas={k[1]}": v
                          for k, v in sorted(contact.items(), key=str)},
            **rate(contact, [(True, True), (False, False)])},
        "direction_render_vs_measured": {
            "confusion": {f"render={k[0]},meas={k[1]}": v
                          for k, v in sorted(direc.items())},
            **rate(direc, [k for k in direc if k[0] == k[1]])},
        "selected_fingers_exact": {
            **rate(sel_exact, [True]),
            "mean_jaccard": round(statistics.mean(sel_jac), 3)
            if sel_jac else None},
        "flexion_open_vs_mean_bend_lt70": {
            "confusion": {f"lex_open={k[0]},meas_open={k[1]}": v
                          for k, v in sorted(flexc.items(), key=str)},
            **rate(flexc, [(True, True), (False, False)])},
    }

    # direction alternatives: what if generic displacement (no
    # minor2 coded) pointed each way? Scored on measured direction
    # for signs where render direction comes only from the generic.
    alt = {}
    for cand in ("down", "forward", "side", "up", "back"):
        agree = n = 0
        for gloss, f in feats.items():
            ph = pool[gloss]["asl_lex"]["phonology"]
            if ph.get("minor2") not in (None, "None", ""):
                continue
            if ph.get("move") not in ("Straight", "Curved", "Other"):
                continue
            if f["direction"] == "small":
                continue
            n += 1
            agree += f["direction"] == cand
        alt[cand] = {"agree": agree, "n": n,
                     "rate": round(agree / n, 3) if n else None}
    report["direction_generic_alternatives"] = alt
    report["measured_direction_dist"] = dict(collections.Counter(
        f["direction"] for f in feats.values()))

    # ---- signread recall ----
    def score(gloss, f, mode, true_sel):
        ph = pool[gloss]["asl_lex"]["phonology"]
        s = 0.0
        major, band = ph["major"], f["band"]
        if mode == "baseline" and (
           (band == "Head" and major == "Head") or
           (band == "Body" and major in ("Body", "Arm")) or
           (band == "Neutral" and major in ("Neutral", "Hand"))):
            s += 2
        moving = max(f["range"]) > 0.08
        if moving == (ph["move"] not in ("None", "")):
            s += 1.5
        repeated = f["reversals"] >= 1
        if repeated and ph["repeat"] == "1":
            s += 1
        elif not repeated and ph["repeat"] == "0":
            s += 0.5
        freq = pool[gloss]["asl_lex"].get("frequency") or 0
        s += min(1, max(0, (freq - 3) / 4))
        if mode in ("observed", "fingers", "oracle"):
            if ph["major"] == f["anchor"] or \
               (f["anchor"] == "Neutral" and major == "Arm"):
                s += 2
            if (ph["type"] != "OneHanded") == f["two_handed"]:
                s += 1.5
            if ph.get("contact") in ("0", "1") and \
               (ph["contact"] == "1") == f["contact"]:
                s += 1
        if mode == "fingers":
            sel = ph.get("sel") or ""
            meas = f["extended"]
            inter = len(set(sel) & set(meas))
            union = len(set(sel) | set(meas)) or 1
            s += 3 * inter / union
        if mode == "oracle":
            if (ph.get("sel") or "") == true_sel:
                s += 3
        return s

    recall = {}
    for mode in ("baseline", "observed", "fingers", "oracle"):
        ranks = []
        for gloss_true, f in feats.items():
            true_sel = pool[gloss_true]["asl_lex"]["phonology"].get("sel")
            scored = sorted(pool, key=lambda g: (-score(g, f, mode,
                                                         true_sel), g))
            ranks.append(scored.index(gloss_true) + 1)
        recall[mode] = {
            "n": len(ranks),
            "recall_at_1": sum(1 for r in ranks if r <= 1),
            "recall_at_5": sum(1 for r in ranks if r <= 5),
            "recall_at_10": sum(1 for r in ranks if r <= 10),
            "median_rank": statistics.median(ranks),
        }
    report["signread_recall"] = recall
    report["segmentation"] = ("not evaluated: archive motions are "
                              "isolated signs, no continuous signing")

    print(json.dumps(report, indent=1))
    if opts["json-out"]:
        pathlib.Path(opts["json-out"]).write_text(
            json.dumps(report, indent=1))


if __name__ == "__main__":
    main()
