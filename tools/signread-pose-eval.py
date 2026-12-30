#!/usr/bin/env python3
"""Evaluate the signread pose layer against motion-only baselines.

Parts (all analysis in place; cached media outside the repo, no
frames/media committed, only aggregate metrics printed):
  synthetic  luka pona round-trip per signer style, motion vs pose
             candidate recall@1/5/10 (synthetic pipeline proof --
             the avatar is schematic and MediaPipe was trained on
             real hands, so detection here is a lower bound);
  asl        synthetic ASL signs rendered from the render lexicon,
             candidates scored against ASL-LEX phonology
             (signscore lexicon/asl.json): the discriminating test
             for handshape-family + location scoring;
  signdict   42 cached SignDict DGS videos: same-gloss retrieval
             LOO by motion features vs motion+pose features, plus
             candidate top-10 (DGS render poses are neutral
             placeholders, so candidate ranking is expected ~tie --
             retrieval is the honest metric there);
  stil       cached STIL IS slice: unknowns before/after pose,
             detection rates (CC BY-NC-ND, aggregate metrics only);
  conv1      ASL Conversation-1 upload: segments/unknowns/
             detection, candidate top-1s motion vs pose.

Usage: python3 tools/signread-pose-eval.py [--parts=a,b,c] [--fresh]
Requires the pose venv (tools/signread-pose.py header) and Go.
"""
import json
import math
import pathlib
import subprocess
import sys
import time

ROOT = pathlib.Path(__file__).resolve().parent.parent
SIGNSCORE = ROOT.parent / "signscore"
CACHE = pathlib.Path.home() / ".cache/signscore/pose-eval"
BIN = CACHE / "akvarelo"
STYLES = ["default", "high-contrast", "big-hands", "silhouette",
          "line", "blueprint", "night", "robot"]
LUKA_SIGNS = ("SOWELI PAN MOKU MI SINA TOKI PONA ALA LUKA NI MUN "
              "SUNO").split()
ASL_SIGNS = ("HELLO THANK-YOU WATER EAT DRINK GO COME SEE WANT "
             "LEARN NAME GOOD YES NO DEAF HOW WHERE WHEN WHO BOOK "
             "HOUSE DOG CAT SUN MOON").split()


def build(fresh):
    CACHE.mkdir(parents=True, exist_ok=True)
    if fresh or not BIN.exists():
        go = pathlib.Path.home() / "go-sdk/go/bin/go"
        subprocess.run([str(go), "build", "-o", str(BIN), "."],
                       cwd=ROOT, check=True)


def signread(video, out, extra, fresh):
    manifest = out / "manifest.json"
    if fresh or not manifest.exists():
        out.mkdir(parents=True, exist_ok=True)
        r = subprocess.run([str(BIN), "signread", str(video), str(out)] + extra,
                           cwd=ROOT, capture_output=True, text=True)
        if r.returncode:
            raise SystemExit(f"signread {video}: {r.stderr[-500:]}")
    return json.loads(manifest.read_text(encoding="utf-8"))


def render(lang, gloss, lexicon, style, fresh):
    mp4 = CACHE / "render" / f"{lang}-{style}-{gloss}.mp4"
    if fresh or not mp4.exists():
        mp4.parent.mkdir(parents=True, exist_ok=True)
        sgn = CACHE / "render" / "one.sgn"
        sgn.write_text(f"# lang: {lang}\n{gloss}\n", encoding="utf-8")
        r = subprocess.run([str(BIN), "sign", str(sgn), str(mp4),
                            f"--lexicon={lexicon}", "--no-hints",
                            "--fps=10", f"--style={style}"],
                           cwd=ROOT, capture_output=True, text=True)
        if r.returncode:
            return None
    return mp4


def recall(rows, k):
    return sum(1 for r in rows if r["rank"] and r["rank"] <= k)


def rank_of(manifest, gloss):
    segs = manifest.get("segments") or []
    if not segs:
        return None, 0, None
    cands = [c["gloss"] for c in segs[0].get("candidates", [])]
    return (cands.index(gloss) + 1 if gloss in cands else None,
            len(segs), segs[0])


def synthetic(fresh):
    lexicon = ROOT / "examples/sign-lexicon-lukapona.json"
    out = {}
    for style in STYLES:
        rows = {"motion": [], "pose": []}
        det = []
        for gloss in LUKA_SIGNS:
            mp4 = render("lpsl", gloss, lexicon, style, fresh)
            if mp4 is None:
                continue
            for mode, extra in (("motion", []), ("pose", ["--pose"])):
                m = signread(mp4, CACHE / "synthetic" / style / mode / gloss,
                             [f"--lexicon={lexicon}"] + extra, fresh)
                rank, nseg, seg = rank_of(m, gloss)
                rows[mode].append({"gloss": gloss, "rank": rank,
                                   "segments": nseg})
                if mode == "pose" and seg:
                    f = seg.get("features") or {}
                    det.append(f.get("pose_hand_detection_rate", 0))
        out[style] = {
            mode: {"n": len(r), "one_segment": sum(
                       1 for x in r if x["segments"] == 1),
                   "recall_at_1": recall(r, 1), "recall_at_5": recall(r, 5),
                   "recall_at_10": recall(r, 10)}
            for mode, r in rows.items()}
        out[style]["pose_hand_detection_mean"] = \
            round(sum(det) / len(det), 3) if det else None
        print("synthetic", style, json.dumps(out[style]))
    return out


def asl(fresh):
    render_lex = ROOT / "examples/sign-lexicon-asl.json"
    dict_lex = SIGNSCORE / "lexicon/asl.json"
    entries = json.loads(dict_lex.read_text(encoding="utf-8"))["entries"]
    rows = {"motion": [], "pose": []}
    det, fams = [], []
    for gloss in ASL_SIGNS:
        if gloss not in entries:
            print("asl: gloss not in dictionary, skipped:", gloss)
            continue
        mp4 = render("ase", gloss, render_lex, "default", fresh)
        if mp4 is None:
            print("asl: render failed, skipped:", gloss)
            continue
        for mode, extra in (("motion", []), ("pose", ["--pose"])):
            m = signread(mp4, CACHE / "asl" / mode / gloss,
                         [f"--lexicon={dict_lex}"] + extra, fresh)
            rank, nseg, seg = rank_of(m, gloss)
            rows[mode].append({"gloss": gloss, "rank": rank,
                               "segments": nseg,
                               "top": [c["gloss"] for c in
                                       (seg or {}).get("candidates", [])[:3]]})
            if mode == "pose" and seg:
                f = seg.get("features") or {}
                det.append(f.get("pose_hand_detection_rate", 0))
                phon = (entries[gloss].get("asl_lex") or {}).get("phonology") or {}
                fams.append({"gloss": gloss, "true_hs": phon.get("hs"),
                             "true_major": phon.get("major"),
                             "family": f.get("observed_handshape_family"),
                             "major": f.get("observed_major_location")})
    out = {mode: {"n": len(r), "recall_at_1": recall(r, 1),
                  "recall_at_5": recall(r, 5), "recall_at_10": recall(r, 10),
                  "rows": r} for mode, r in rows.items()}
    out["pose_hand_detection_mean"] = round(sum(det) / len(det), 3) if det else None
    out["family_vs_true"] = fams
    print("asl", json.dumps({k: v for k, v in out.items()
                             if k != "family_vs_true"}))
    print("asl families", json.dumps(fams))
    return out


def motion_features(manifest):
    segs = manifest.get("segments") or []
    if not segs:
        return None, None
    main = max(segs, key=lambda s: s["peak_energy"])
    f = main.get("features") or {}
    return main, [manifest["duration"], main["duration"],
                  main["centroid_x"], main["centroid_y"],
                  main["peak_energy"], f.get("centroid_travel", 0),
                  f.get("energy_peaks", 0), f.get("mean_energy", 0)]


def pose_features(main):
    f = main.get("features") or {}
    pattern = f.get("handshape_pattern") or "FFFFF"
    bits = [{"E": 1.0, "B": 0.5}.get(c, 0.0) for c in pattern.ljust(5, "F")[:5]]
    majors = ["Head", "Body", "Hand", "Neutral"]
    onehot = [1.0 if f.get("observed_major_location") == m else 0.0
              for m in majors]
    def tri(v):
        return 0.5 if v is None else (1.0 if v else 0.0)
    return bits + onehot + [f.get("wrist_x", 0.5), f.get("wrist_y", 0.5),
                            tri(f.get("observed_two_handed")),
                            tri(f.get("observed_contact")),
                            1.0 if f.get("observed_repeated") else 0.0,
                            f.get("pose_hand_detection_rate", 0)]


def retrieval(rows):
    """rows: [(word, feature-vector)] -> LOO same-gloss ranks."""
    if not rows:
        return []
    dims = len(rows[0][1])
    mean = [sum(f[d] for _, f in rows) / len(rows) for d in range(dims)]
    sd = [math.sqrt(sum((f[d] - mean[d]) ** 2 for _, f in rows) / len(rows))
          or 1.0 for d in range(dims)]
    ranks = []
    for i, (word, f) in enumerate(rows):
        dists = sorted(
            (math.sqrt(sum(((f[d] - g[d]) / sd[d]) ** 2 for d in range(dims))), j)
            for j, (_, g) in enumerate(rows) if j != i)
        same = [k + 1 for k, (_, j) in enumerate(dists)
                if rows[j][0] == word]
        if same:
            ranks.append(min(same))
    return ranks


def signdict(fresh):
    cache = pathlib.Path("/tmp/signdict-cache")
    videos = sorted((cache / "videos").glob("*.mp4"))
    lexicon = ROOT / "examples/sign-lexicon-dgs.json"
    rows = {"motion": [], "pose": []}
    det, top10 = [], {"motion": 0, "pose": 0}
    for video in videos:
        word = video.name.rsplit("-", 1)[0]
        for mode, extra in (("motion", []), ("pose", ["--pose"])):
            m = signread(video, CACHE / "signdict" / mode / video.stem,
                         [f"--lexicon={lexicon}"] + extra, fresh)
            main, feats = motion_features(m)
            if main is None:
                continue
            if mode == "pose":
                feats = feats + pose_features(main)
                det.append((main.get("features") or {}).get(
                    "pose_hand_detection_rate", 0))
            rows[mode].append((word, feats))
            if any(c["gloss"] == word.upper()
                   for c in main.get("candidates") or []):
                top10[mode] += 1
    out = {}
    for mode in rows:
        ranks = retrieval(rows[mode])
        out[mode] = {"videos": len(rows[mode]), "retrieval_n": len(ranks),
                     "retrieval_at_1": sum(1 for r in ranks if r == 1),
                     "retrieval_at_5": sum(1 for r in ranks if r <= 5),
                     "retrieval_at_10": sum(1 for r in ranks if r <= 10),
                     "candidate_true_gloss_in_top10": top10[mode]}
    out["pose_hand_detection_mean"] = round(sum(det) / len(det), 3) if det else None
    out["pose_hand_detection_zero"] = sum(1 for d in det if d == 0)
    print("signdict", json.dumps(out))
    return out


def unknowns_pair(video, extra, name, fresh):
    out = {}
    for mode, pose in (("motion", []), ("pose", ["--pose"])):
        m = signread(video, CACHE / name / mode, extra + pose, fresh)
        segs = m.get("segments") or []
        det = [(s.get("features") or {}).get("pose_hand_detection_rate")
               for s in segs]
        det = [d for d in det if d is not None]
        out[mode] = {
            "segments": len(segs),
            "unknowns": m["unknowns_summary"],
            "pose_hand_detection_mean":
                round(sum(det) / len(det), 3) if det else None,
            "top1": [s["candidates"][0]["token"] if s.get("candidates")
                     and s["candidates"][0].get("token")
                     else (s["candidates"][0]["gloss"]
                           if s.get("candidates") else None)
                     for s in segs],
        }
        print(name, mode, json.dumps(out[mode]))
    return out


def stil(fresh):
    clip = pathlib.Path.home() / ".cache/signscore/ils/stil-37-120s.mp4"
    if not clip.exists():
        print("stil: cached slice missing, skipped (run signread-ils.py)")
        return {"skipped": "cached slice missing"}
    return unknowns_pair(clip, [
        f"--concepts={SIGNSCORE}/data/concepts.json",
        "--target-lang=ils",
        f"--donor-lexicon={ROOT}/examples/sign-lexicon-asl.json"],
        "stil", fresh)


def conv1(fresh):
    video = (pathlib.Path.home() / "workspace/user/media_library/video/54/"
             "54cdc0631e743f1736f886ecd0fa32adb1e96605b0ddb2acebbf1a65e1f85c96.webm")
    if not video.exists():
        print("conv1: upload missing, skipped")
        return {"skipped": "upload missing"}
    return unknowns_pair(video, [f"--lexicon={SIGNSCORE}/lexicon/asl.json"],
                         "conv1", fresh)


def main():
    parts = ["synthetic", "asl", "signdict", "stil", "conv1"]
    fresh = "--fresh" in sys.argv
    for a in sys.argv:
        if a.startswith("--parts="):
            parts = a[8:].split(",")
    build(fresh)
    t0 = time.time()
    summary = {}
    for part in parts:
        t = time.time()
        summary[part] = globals()[part](fresh)
        summary[part + "_runtime_s"] = round(time.time() - t, 1)
        print(part, "runtime_s", summary[part + "_runtime_s"], flush=True)
    summary["total_runtime_s"] = round(time.time() - t0, 1)
    (CACHE / "summary.json").write_text(
        json.dumps(summary, ensure_ascii=False, indent=1), encoding="utf-8")
    print("summary:", CACHE / "summary.json")
    return 0


if __name__ == "__main__":
    sys.exit(main())
