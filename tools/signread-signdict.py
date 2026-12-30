#!/usr/bin/env python3
"""Signread in-place test on SignDict (DGS) linked videos.

Downloads a small deterministic sample of current videos to a cache
OUTSIDE the repo for analysis only (per-video CC licences allow this;
nothing is redistributed, no frames/media are committed), runs
`akvarelo signread` on each, and measures:
- segmentation: segments found per single-sign dictionary video
  (ideal 1; >1 = over-segmentation of citation form + rest),
- motion-feature spread (duration, centroid, peak energy),
- candidate narrowing: leave-one-out retrieval among sample videos
  by motion features only -- for glosses with >=2 sampled videos,
  rank of the same-gloss video. The DGS lexicon itself has no
  phonology, so gloss candidate narrowing from features alone is
  expected to be ~chance; that weakness is the measurement.

Usage: python3 tools/signread-signdict.py [--cache DIR] [--pose] [--self-test]
--pose adds the MediaPipe pose layer (tools/signread-pose.py) and
pose features to same-gloss retrieval; compare against motion-only.
Requires ffmpeg/ffprobe and a built akvarelo binary (built into cache).
"""
import json
import math
import pathlib
import subprocess
import sys
import time
import urllib.request

ROOT = pathlib.Path(__file__).resolve().parent.parent
API = "https://signdict.org/graphql-api"
WORDS = ["Hallo", "danke", "Ja", "Nein", "Wasser", "essen", "Lernen",
         "Name", "Bitte", "Hund", "Katze", "Tag", "Nacht", "Morgen",
         "Abend", "Woche", "Jahr", "geben", "nehmen", "sehen",
         "machen", "arbeiten", "gut", "schlafen"]


def api(query):
    req = urllib.request.Request(
        API, data=json.dumps({"query": query}).encode(),
        headers={"Content-Type": "application/json",
                 "User-Agent": "SignScore-signread-test "
                               "(github.com/LaPingvino/signscore)"})
    with urllib.request.urlopen(req, timeout=60) as r:
        data = json.load(r)
    if "errors" in data:
        raise SystemExit(f"API error: {data['errors']}")
    return data["data"]


def fetch_sample(cache):
    """[{word, entry_id, video_id, license, copyright, url, file}]"""
    sample = []
    for word in WORDS:
        data = api('{ search(word: "%s") { id text url '
                   'videos { id videoUrl license copyright } } }' % word)
        time.sleep(0.5)
        for entry in data["search"]:
            if entry["text"].lower() != word.lower():
                continue
            for v in entry["videos"][:2]:  # up to 2 variants per gloss
                sample.append({"word": word, "entry_id": entry["id"],
                               "entry_url": entry["url"],
                               "video_id": v["id"],
                               "license": v["license"],
                               "copyright": v["copyright"],
                               "url": v["videoUrl"]})
            break
    vids = cache / "videos"
    vids.mkdir(parents=True, exist_ok=True)
    for s in sample:
        f = vids / f"{s['word'].lower()}-{s['video_id']}.mp4"
        s["file"] = str(f)
        if not f.exists():
            req = urllib.request.Request(
                s["url"], headers={"User-Agent": "SignScore-signread-test"})
            with urllib.request.urlopen(req, timeout=120) as r:
                f.write_bytes(r.read())
            time.sleep(0.5)
    return sample


def run_signread(cache, sample, pose=False):
    binary = cache / "akvarelo"
    if not binary.exists():
        subprocess.run(["go", "build", "-o", str(binary), "."],
                       cwd=ROOT, check=True)
    results = []
    for s in sample:
        out = cache / ("signread-pose" if pose else "signread") / f"{s['word'].lower()}-{s['video_id']}"
        manifest = out / "manifest.json"
        if not manifest.exists():
            subprocess.run([str(binary), "signread", s["file"], str(out),
                            "--lexicon=" + str(ROOT / "examples" /
                                               "sign-lexicon-dgs.json")]
                           + (["--pose"] if pose else []),
                           check=True, capture_output=True, text=True)
        m = json.loads(manifest.read_text(encoding="utf-8"))
        segs = m["segments"]
        main = max(segs, key=lambda x: x["peak_energy"]) if segs else None
        results.append({**s, "duration": m["duration"],
                        "segments": len(segs),
                        "main": main,
                        "unknowns": m["unknowns_summary"]})
    return results


def features(r):
    m = r["main"]
    if not m:
        return None
    f = m.get("features") or {}
    base = [r["duration"], m["duration"], m["centroid_x"],
            m["centroid_y"], m["peak_energy"],
            f.get("centroid_travel", 0), f.get("energy_peaks", 0),
            f.get("mean_energy", 0)]
    if "handshape_pattern" in f:  # pose layer ran: add its channels
        bits = [{"E": 1.0, "B": 0.5}.get(c, 0.0)
                for c in f["handshape_pattern"].ljust(5, "F")[:5]]
        majors = ["Head", "Body", "Hand", "Neutral"]
        base += bits + [1.0 if f.get("observed_major_location") == x
                        else 0.0 for x in majors] + \
            [f.get("wrist_x", 0.5), f.get("wrist_y", 0.5)]
    return base


def retrieval(results):
    """LOO rank of same-gloss video by z-scored motion features."""
    rows = [(r, features(r)) for r in results if features(r)]
    if not rows:
        return []
    dims = len(rows[0][1])
    mean = [sum(f[d] for _, f in rows) / len(rows) for d in range(dims)]
    sd = [math.sqrt(sum((f[d] - mean[d]) ** 2 for _, f in rows)
                    / len(rows)) or 1.0 for d in range(dims)]
    ranks = []
    for i, (r, f) in enumerate(rows):
        dists = sorted(
            (math.sqrt(sum(((f[d] - g[d]) / sd[d]) ** 2
                           for d in range(dims))), j)
            for j, (_, g) in enumerate(rows) if j != i)
        same = [k + 1 for k, (_, j) in enumerate(dists)
                if rows[j][0]["word"] == r["word"]]
        if same:
            ranks.append((r["word"], r["video_id"], min(same),
                          len(rows) - 1))
    return ranks


def main():
    if "--self-test" in sys.argv:
        fake = [{"word": "a", "video_id": 1, "duration": 2.0,
                 "main": {"duration": 1.0, "centroid_x": 0.5,
                          "centroid_y": 0.4, "peak_energy": 0.2,
                          "features": {}}},
                {"word": "a", "video_id": 2, "duration": 2.1,
                 "main": {"duration": 1.1, "centroid_x": 0.51,
                          "centroid_y": 0.41, "peak_energy": 0.21,
                          "features": {}}},
                {"word": "b", "video_id": 3, "duration": 5.0,
                 "main": {"duration": 4.0, "centroid_x": 0.1,
                          "centroid_y": 0.9, "peak_energy": 0.9,
                          "features": {}}}]
        ranks = retrieval(fake)
        assert ranks and all(r[2] == 1 for r in ranks), ranks
        print("self-test ok")
        return 0
    cache = pathlib.Path("/tmp/signdict-cache")
    if "--cache" in sys.argv:
        cache = pathlib.Path(sys.argv[sys.argv.index("--cache") + 1])
    sample = fetch_sample(cache)
    results = run_signread(cache, sample, pose="--pose" in sys.argv)
    seg_counts = [r["segments"] for r in results]
    ranks = retrieval(results)
    summary = {
        "videos": len(results),
        "glosses": len({r["word"] for r in results}),
        "segments_per_video": {
            "mean": sum(seg_counts) / len(seg_counts),
            "exactly_1": sum(1 for c in seg_counts if c == 1),
            "max": max(seg_counts)},
        "duration_s": {"min": min(r["duration"] for r in results),
                       "max": max(r["duration"] for r in results),
                       "mean": sum(r["duration"] for r in results)
                       / len(results)},
        "retrieval_same_gloss_rank": ranks,
        "retrieval_at_1": sum(1 for r in ranks if r[2] == 1),
        "retrieval_at_5": sum(1 for r in ranks if r[2] <= 5),
        "retrieval_n": len(ranks),
        "candidate_true_gloss_in_top10": sum(
            1 for r in results if r["main"] and any(
                c["gloss"] == r["word"].upper().replace("ß", "SS")
                for c in r["main"].get("candidates") or [])),
    }
    print(json.dumps(summary, ensure_ascii=False, indent=1))
    (cache / "signread-summary.json").write_text(
        json.dumps({"summary": summary,
                    "results": [{k: v for k, v in r.items()
                                 if k not in ("url", "file")}
                                for r in results]},
                   ensure_ascii=False, indent=1), encoding="utf-8")
    return 0


if __name__ == "__main__":
    sys.exit(main())
