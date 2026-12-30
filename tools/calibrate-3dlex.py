#!/usr/bin/env python3
"""3D-LEX calibration: measured mocap features vs schematic poses.

Reads the 3D-LEX v1.0 Vicon body-pose zips from a local cache
(never committed; CC BY 4.0, Ranum et al. 2024, OSF osf.io/cv276),
derives per-sign measured features (location anchor band,
handedness, movement direction, repetition reversals, contact,
travel, keyframe extremes), and diffs them against:

  - ASL-LEX 2.0 phonology in signscore lexicon/asl.json, and
  - our schematic render poses (examples/sign-lexicon-asl.json,
    sign-lexicon-ngt.json), and NGT documented candidate prose.

It also measures signread candidate recall@1/5/10 over the ASL
overlap: motion-energy-style features only (location band,
movement, repetition, frequency prior -- the Go scorer in
signread_candidates.go) versus adding pose-layer observed features
(measured major location, two-handedness, contact), plus an
oracle-handshape upper bound (handshape from ASL-LEX itself, NOT
measured -- glove data is 15 GB and deferred; the oracle number
only sizes the handshape bottleneck).

Schematic poses stay placeholder/unvalidated whatever the rates
say; this is a calibration report, not a pose replacement.

Usage:
  python3 tools/calibrate-3dlex.py [--cache=~/workspace/cache/3dlex]
      [--signscore=../signscore] [--json-out=report.json]
"""
import collections
import json
import math
import pathlib
import re
import statistics
import sys
import zipfile

MARKERS = ["LIHAND", "LOHAND", "RIHAND", "ROHAND", "LFHD", "RFHD",
           "STRN", "CLAV"]


def read_markers(zf, name):
    lines = zf.read(name).decode("utf-8", "replace").splitlines()
    hdr = lines[1].split(",")
    idx = {}
    for i, h in enumerate(hdr):
        m = re.match(r"(.+)<T-([XYZ])>", h)
        if m:
            idx.setdefault(m.group(1), {})[m.group(2)] = i
    rows = []
    for line in lines[2:]:
        p = line.split(",")
        if len(p) < len(hdr):
            continue
        row = {}
        for m in MARKERS:
            try:
                row[m] = tuple(float(p[idx[m][a]]) for a in "XYZ")
            except (KeyError, ValueError):
                row[m] = None
        rows.append(row)
    return rows


def avg(a, b):
    if a and b:
        return tuple((a[i] + b[i]) / 2 for i in range(3))
    return a or b


def median_pt(pts):
    return [statistics.median([p[j] for p in pts]) for j in range(3)]


def reversals(pts):
    """Direction reversals along the dominant movement axis,
    smoothed, counting only swings over 40 mm: repetition hint."""
    if len(pts) < 10:
        return 0
    ranges = [max(p[j] for p in pts) - min(p[j] for p in pts)
              for j in range(3)]
    axis = max(range(3), key=lambda j: ranges[j])
    if ranges[axis] < 60:
        return 0
    vals = [p[axis] for p in pts]
    w = 9
    sm = [sum(vals[max(0, i - w):i + w + 1]) /
          len(vals[max(0, i - w):i + w + 1]) for i in range(len(vals))]
    # alternating extrema separated by >40mm swings
    extrema = [sm[0]]
    for v in sm[1:]:
        if len(extrema) % 2 == 1:  # tracking a peak
            if v > extrema[-1]:
                extrema[-1] = v
            elif extrema[-1] - v > 40:
                extrema.append(v)
        else:  # tracking a valley
            if v < extrema[-1]:
                extrema[-1] = v
            elif v - extrema[-1] > 40:
                extrema.append(v)
    return max(0, len(extrema) - 2)


def features(rows):
    L = [avg(r["LIHAND"], r["LOHAND"]) for r in rows]
    R = [avg(r["RIHAND"], r["ROHAND"]) for r in rows]
    head = [avg(r["LFHD"], r["RFHD"]) for r in rows]
    strn = [r["STRN"] for r in rows]
    if not any(head) or not any(strn) or not any(L) or not any(R):
        raise ValueError("missing markers")
    rest_l = median_pt([p for p in L[:20] if p])
    rest_r = median_pt([p for p in R[:20] if p])
    act = [i for i in range(len(rows))
           if L[i] and R[i] and (math.dist(L[i], rest_l) > 220 or
                                 math.dist(R[i], rest_r) > 220)]
    if not act:
        raise ValueError("no active segment")
    a, b = act[0], act[-1]

    def travel(H):
        return sum(math.dist(H[i], H[i - 1])
                   for i in range(a + 1, b + 1) if H[i] and H[i - 1])

    tl, tr = travel(L), travel(R)
    dom = "R" if tr >= tl else "L"
    H, O = (R, L) if dom == "R" else (L, R)
    rest_o = rest_l if dom == "R" else rest_r
    pts = [H[i] for i in range(a, b + 1) if H[i]]
    other_exc = max((math.dist(O[i], rest_o)
                     for i in range(a, b + 1) if O[i]), default=0)
    hz = statistics.median([head[i][2] for i in range(a, b + 1)
                            if head[i]])
    sz = statistics.median([strn[i][2] for i in range(a, b + 1)
                            if strn[i]])
    sy = statistics.median([strn[i][1] for i in range(a, b + 1)
                            if strn[i]])
    med = median_pt(pts)
    # median-position band (motion-centroid style)
    if med[2] >= hz - 220:
        band = "Head"
    elif med[1] - sy < 180 and med[2] >= sz - 350:
        band = "Body"
    else:
        band = "Neutral"
    mind_hands = min(math.dist(H[i], O[i])
                     for i in range(a, b + 1) if H[i] and O[i])
    mind_head = min(math.dist(H[i], head[i])
                    for i in range(a, b + 1) if H[i] and head[i])
    mind_body = min(math.dist(H[i], strn[i])
                    for i in range(a, b + 1) if H[i] and strn[i])
    # anchor band: nearest articulation anchor the hand reaches
    if mind_head < 300:
        anchor = "Head"
    elif mind_hands < 220:
        anchor = "Hand"
    elif mind_body < 250:
        anchor = "Body"
    else:
        anchor = "Neutral"
    # Core segment: hand well into signing space (>65% of max
    # excursion from rest). Direction/repetition measured there,
    # so rest->sign onset and return do not dominate.
    rest_h = rest_r if dom == "R" else rest_l
    exc = [math.dist(p, rest_h) for p in pts]
    core = [p for p, e in zip(pts, exc) if e > 0.65 * max(exc)] or pts
    k = max(1, len(core) // 10)
    st = median_pt(core[:k])
    en = median_pt(core[-k:])
    disp = [en[j] - st[j] for j in range(3)]
    axis = max(range(3), key=lambda j: abs(disp[j]))
    if abs(disp[axis]) < 60:
        direction = "small"
    elif axis == 2:
        direction = "up" if disp[2] > 0 else "down"
    elif axis == 1:
        direction = "forward" if disp[1] > 0 else "back"
    else:
        direction = "side"
    ranges = [max(p[j] for p in pts) - min(p[j] for p in pts)
              for j in range(3)]
    return {
        "frames": len(rows), "active": b - a + 1, "dom": dom,
        "two_handed": other_exc > 220, "band": band, "anchor": anchor,
        "med": [round(x) for x in med], "range": [round(x) for x in ranges],
        "mind_hands": round(mind_hands), "mind_head": round(mind_head),
        "mind_body": round(mind_body),
        "contact": min(mind_head, mind_body, mind_hands) < 220,
        "disp": [round(x) for x in disp], "direction": direction,
        "reversals": reversals(core), "travel": round(max(tl, tr)),
        "extremes": {
            "x": [round(min(p[0] for p in pts)), round(max(p[0] for p in pts))],
            "y": [round(min(p[1] for p in pts)), round(max(p[1] for p in pts))],
            "z": [round(min(p[2] for p in pts)), round(max(p[2] for p in pts))],
        },
    }


def render_direction(entry):
    poses = entry.get("poses") or []
    if len(poses) < 2:
        return "small"
    a, b = poses[0], poses[-1]
    dx = b["right_hand"][0] - a["right_hand"][0]
    dy = b["right_hand"][1] - a["right_hand"][1]  # screen y down
    dd = b.get("right_depth", 0) - a.get("right_depth", 0)
    if abs(dd) > 0.45 and abs(dx) < 60 and abs(dy) < 60:
        return "forward" if dd > 0 else "back"
    if max(abs(dx), abs(dy)) < 40:
        return "small"
    if abs(dy) >= abs(dx):
        return "up" if dy < 0 else "down"
    return "side"


def render_two_handed(entry):
    return any(p["left_hand"] != [235, 455] for p in entry.get("poses", []))


def rate(counter, keys):
    n = sum(counter[k] for k in keys if k in counter)
    d = sum(counter.values())
    return {"agree": n, "n": d, "rate": round(n / d, 3) if d else None}


def main():
    opts = {"cache": str(pathlib.Path.home() / "workspace/cache/3dlex"),
            "signscore": "../signscore", "json-out": ""}
    for arg in sys.argv[1:]:
        if arg.startswith("--") and "=" in arg:
            k, v = arg[2:].split("=", 1)
            opts[k] = v
    here = pathlib.Path(__file__).resolve().parent.parent
    cache = pathlib.Path(opts["cache"]).expanduser()
    ss = (here / opts["signscore"]).resolve()
    asl = json.loads((ss / "lexicon/asl.json").read_text())["entries"]
    ngt = json.loads((ss / "lexicon/ngt.json").read_text())["entries"]
    asl_render = json.loads(
        (here / "examples/sign-lexicon-asl.json").read_text())["entries"]
    ngt_render = json.loads(
        (here / "examples/sign-lexicon-ngt.json").read_text())["entries"]

    report = {"source": "3D-LEX v1.0 Vicon body pose (Ranum et al. 2024), "
                        "CC BY 4.0, OSF osf.io/cv276; raw cache outside repo"}

    # ---- ASL ----
    zf = zipfile.ZipFile(cache / "ASL_Vicon_MarkerData.zip")
    names = zf.namelist()
    feats, skipped = {}, []
    for name in names:
        gloss = name.split("/")[-1].replace("_V3D_MarkerData.csv", "").upper()
        if gloss not in asl or "asl_lex" not in asl[gloss]:
            continue
        try:
            feats[gloss] = features(read_markers(zf, name))
        except Exception as e:  # missing markers etc: counted, not hidden
            skipped.append({"gloss": gloss, "why": str(e)})
    report["asl"] = {"files": len(names), "overlap": len(feats) + len(skipped),
                     "usable": len(feats), "skipped": skipped}

    loc = collections.Counter()
    loc_anchor = collections.Counter()
    hand = collections.Counter()
    rep = collections.Counter()
    contact = collections.Counter()
    direc = collections.Counter()
    for gloss, f in feats.items():
        ph = asl[gloss]["asl_lex"]["phonology"]
        loc[(ph["major"], f["band"])] += 1
        loc_anchor[(ph["major"], f["anchor"])] += 1
        hand[(ph["type"] != "OneHanded", f["two_handed"])] += 1
        rep[(ph["repeat"] == "1", f["reversals"] >= 1)] += 1
        if ph.get("contact") in ("0", "1"):
            contact[(ph["contact"] == "1", f["contact"])] += 1
        if gloss in asl_render:
            rd = render_direction(asl_render[gloss])
            if rd != "small" and f["direction"] != "small":
                direc[(rd, f["direction"])] += 1
    report["asl"]["agreement"] = {
        "location_major_vs_median_band": {
            "confusion": {f"{k[0]}->{k[1]}": v for k, v in sorted(loc.items())},
            **rate(loc, [k for k in loc if k[0] == k[1] or
                         (k[0] in ("Hand", "Arm") and k[1] in ("Neutral", "Body"))])},
        "location_major_vs_anchor_band": {
            "confusion": {f"{k[0]}->{k[1]}": v for k, v in sorted(loc_anchor.items())},
            **rate(loc_anchor, [k for k in loc_anchor if k[0] == k[1]])},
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
        "handshape": "not measured: glove data (15 GB) deferred; "
                     "oracle bound in recall section only",
    }

    # ---- signread recall over ASL overlap ----
    pool = {g: e for g, e in asl.items() if "asl_lex" in e}

    def score(gloss, f, mode):
        ph = pool[gloss]["asl_lex"]["phonology"]
        s = 0.0
        major = ph["major"]
        band = f["band"]
        if mode == "baseline" and (
           (band == "Head" and major == "Head") or
           (band == "Body" and major in ("Body", "Arm")) or
           (band == "Neutral" and major in ("Neutral", "Hand"))):
            s += 2
        moving = max(f["range"]) > 80
        if moving == (ph["move"] not in ("None", "")):
            s += 1.5
        repeated = f["reversals"] >= 1
        if repeated and ph["repeat"] == "1":
            s += 1
        elif not repeated and ph["repeat"] == "0":
            s += 0.5
        freq = pool[gloss]["asl_lex"].get("frequency") or 0
        s += min(1, max(0, (freq - 3) / 4))
        if mode in ("observed", "oracle"):
            if ph["major"] == f["anchor"] or \
               (f["anchor"] == "Neutral" and major == "Arm"):
                s += 2
            if (ph["type"] != "OneHanded") == f["two_handed"]:
                s += 1.5
            if ph.get("contact") in ("0", "1") and \
               (ph["contact"] == "1") == f["contact"]:
                s += 1
        if mode == "oracle":
            true_hs = asl[gloss_true]["asl_lex"]["phonology"]["hs"]
            if ph["hs"] == true_hs:
                s += 3
        return s

    recall = {}
    for mode in ("baseline", "observed", "oracle"):
        ranks = []
        for gloss_true, f in feats.items():
            scored = sorted(pool, key=lambda g: (-score(g, f, mode), g))
            ranks.append(scored.index(gloss_true) + 1)
        recall[mode] = {
            "n": len(ranks),
            "recall_at_1": sum(1 for r in ranks if r <= 1),
            "recall_at_5": sum(1 for r in ranks if r <= 5),
            "recall_at_10": sum(1 for r in ranks if r <= 10),
            "median_rank": statistics.median(ranks),
        }
    report["asl"]["signread_recall"] = recall

    # ---- NGT ----
    zf = zipfile.ZipFile(cache / "NGT_Vicon_MarkerData.zip")
    names = zf.namelist()
    nfeats, nskipped = {}, []
    for name in names:
        gloss = name.split("/")[-1].replace("_V3D_MarkerData.csv", "")
        base = re.sub(r"-[A-Z]$", "", gloss)
        if base not in ngt:
            continue
        try:
            nfeats[gloss] = features(read_markers(zf, name))
        except Exception as e:
            nskipped.append({"gloss": gloss, "why": str(e)})
    lemmas = {re.sub(r"-[A-Z]$", "", g) for g in nfeats}
    report["ngt"] = {"files": len(names), "overlap_files": len(nfeats),
                     "overlap_lemmas": len(lemmas), "skipped": nskipped}
    nloc, nhand, nrep, ndir = (collections.Counter() for _ in range(4))
    for gloss, f in nfeats.items():
        base = re.sub(r"-[A-Z]$", "", gloss)
        entry = ngt[base]
        text = " ".join(c.get("form", "") for c in entry.get("candidates", []))
        text += " " + entry.get("note", "")
        # documented location (first candidate prose)
        m = re.search(r"location ([A-Za-z/ ]+?)[,;]", text)
        if m:
            locw = m.group(1).strip()
            band = ("Head" if any(w in locw for w in
                    ("Head", "Forehead", "Cheek", "Mouth", "Eye", "Chin"))
                    else "Body" if any(w in locw for w in ("Chest", "Shoulder"))
                    else "Neutral" if "Neutral" in locw else None)
            if band:
                nloc[(band, f["anchor"])] += 1
        m = re.search(r"(?:handedness|Documented form:?|form) ([12][sa]?)\b", text)
        if not m:
            m = re.search(r"\b([12]) hand", text)
        if m:
            ndoc2 = m.group(1).startswith("2")
            nhand[(ndoc2, f["two_handed"])] += 1
        if "repeated" in text.lower():
            nrep[(True, f["reversals"] >= 1)] += 1
        for word, d in (("Downwards", "down"), ("Upwards", "up"),
                        ("Forwards", "forward"), ("Backwards", "back")):
            if word in text and f["direction"] != "small":
                ndir[(d, f["direction"])] += 1
                break
    report["ngt"]["agreement"] = {
        "location_documented_vs_anchor": {
            "confusion": {f"{k[0]}->{k[1]}": v for k, v in sorted(nloc.items())},
            **rate(nloc, [k for k in nloc if k[0] == k[1]])},
        "handedness_documented_vs_measured": {
            "confusion": {f"doc2={k[0]},meas2={k[1]}": v
                          for k, v in sorted(nhand.items(), key=str)},
            **rate(nhand, [(True, True), (False, False)])},
        "repetition_documented_vs_measured": {
            "confusion": {f"doc={k[0]},meas={k[1]}": v
                          for k, v in sorted(nrep.items(), key=str)},
            **rate(nrep, [(True, True), (False, False)])},
        "direction_documented_vs_measured": {
            "confusion": {f"doc={k[0]},meas={k[1]}": v
                          for k, v in sorted(ndir.items())},
            **rate(ndir, [k for k in ndir if k[0] == k[1]])},
    }
    report["features_sample"] = {
        g: feats[g] for g in ("HELLO", "MOTHER", "BOOK", "PLEASE")
        if g in feats}
    out = json.dumps(report, indent=1)
    if opts["json-out"]:
        pathlib.Path(opts["json-out"]).write_text(out + "\n")
    print(out)
    return 0


if __name__ == "__main__":
    sys.exit(main())
