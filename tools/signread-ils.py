#!/usr/bin/env python3
"""Signread observation on interpreted International Sign (STIL).

Source: archive.org item STIL-summary-report-IS-translation, a full IS
interpretation (Razaq Fakir, Laura Lesmana W.), CC BY-NC-ND 4.0 per
item metadata (verified by this tool at run time). ND = no derivative
redistribution: the video is downloaded to a cache OUTSIDE the repo
for private analysis only; no frames, contact sheets or media are
committed or published, only aggregate segmentation metrics.

IS has no documented lexicon here, so gloss candidates come from the
ASL donor lexicon via the concept fallback mechanism
(--concepts/--target-lang=ils/--donor-lexicon): every candidate is a
borrowed ASL form marked ^fb:ase, never a documented IS sign. The
measurement is segmentation behaviour on real interpreted IS plus how
often borrowed candidates are even proposed.

Usage: python3 tools/signread-ils.py [--cache DIR] [--seconds N] [--pose]
Requires ffmpeg/ffprobe and Go (builds akvarelo into cache).
"""
import json
import pathlib
import statistics
import subprocess
import sys
import urllib.request

ROOT = pathlib.Path(__file__).resolve().parent.parent
ITEM = "STIL-summary-report-IS-translation"
UA = {"User-Agent": "SignScore-signread-test "
                    "(github.com/LaPingvino/signscore)"}


def fetch_json(url):
    req = urllib.request.Request(url, headers=UA)
    with urllib.request.urlopen(req, timeout=60) as r:
        return json.load(r)


def main():
    cache = pathlib.Path.home() / ".cache/signscore/ils"
    seconds = 120
    pose = "--pose" in sys.argv
    args = [a for a in sys.argv[1:] if a != "--pose"]
    while args:
        a = args.pop(0)
        if a == "--cache":
            cache = pathlib.Path(args.pop(0))
        elif a == "--seconds":
            seconds = int(args.pop(0))
        else:
            raise SystemExit(__doc__)
    cache.mkdir(parents=True, exist_ok=True)

    meta = fetch_json(f"https://archive.org/metadata/{ITEM}")
    md = meta.get("metadata", {})
    licence = md.get("licenseurl", "")
    print(f"item: {md.get('title')}")
    print(f"creator: {md.get('creator')}  licenceurl: {licence}")
    assert "by-nc-nd" in licence, f"licence changed, re-check: {licence}"

    vids = [f for f in meta["files"]
            if f["name"].lower().endswith((".mp4", ".ogv", ".webm", ".mkv"))
            and int(f.get("size", 0)) > 0]
    vids.sort(key=lambda f: int(f["size"]))
    print("video files:", [(f["name"], f["size"]) for f in vids])
    # smallest derivative is plenty for motion-energy segmentation
    f = vids[0]
    local = cache / f["name"]
    if not local.exists():
        url = f"https://archive.org/download/{ITEM}/{f['name']}"
        req = urllib.request.Request(url, headers=UA)
        with urllib.request.urlopen(req, timeout=600) as r, \
                open(local, "wb") as out:
            while chunk := r.read(1 << 20):
                out.write(chunk)
    dur = float(subprocess.check_output(
        ["ffprobe", "-v", "quiet", "-show_entries", "format=duration",
         "-of", "csv=p=0", str(local)], text=True))
    print(f"duration: {dur:.1f}s  file: {local.name}")

    # analyse a middle slice (skip titles/intro), cache only
    start = min(60.0, max(0.0, dur / 2 - seconds / 2))
    clip = cache / f"stil-{int(start)}-{seconds}s.mp4"
    if not clip.exists():
        subprocess.run(["ffmpeg", "-v", "error", "-ss", str(start),
                        "-t", str(seconds), "-i", str(local),
                        "-an", "-c:v", "libx264", "-preset", "veryfast",
                        str(clip)], check=True)

    binary = cache / "akvarelo"
    go = pathlib.Path.home() / "go-sdk/go/bin/go"
    subprocess.run([str(go), "build", "-o", str(binary), "."],
                   cwd=ROOT, check=True)
    signscore = ROOT.parent / "signscore"
    out = cache / ("signread-out-pose" if pose else "signread-out")
    subprocess.run([str(binary), "signread", str(clip), str(out),
                    f"--concepts={signscore}/data/concepts.json",
                    "--target-lang=ils",
                    f"--donor-lexicon={ROOT}/examples/sign-lexicon-asl.json"]
                   + (["--pose"] if pose else []),
                   check=True, capture_output=True, text=True)
    manifest = json.load(open(out / "manifest.json"))
    segs = manifest["segments"]
    durs = [s["end"] - s["start"] for s in segs]
    unknowns = sum(len(s.get("unknowns", [])) for s in segs)
    with_cand = sum(1 for s in segs if s.get("candidates"))
    borrowed = sum(1 for s in segs for c in s.get("candidates", [])
                   if c.get("fallback"))
    print(f"slice: start={start:.0f}s len={seconds}s")
    print(f"segments: {len(segs)}  ({len(segs)/seconds*60:.1f}/min)")
    if durs:
        print(f"segment duration s: mean {statistics.mean(durs):.2f} "
              f"median {statistics.median(durs):.2f} "
              f"min {min(durs):.2f} max {max(durs):.2f}")
    print(f"unknowns: {unknowns} total, "
          f"{unknowns/max(len(segs),1):.1f}/segment")
    print(f"segments with candidates: {with_cand}/{len(segs)}; "
          f"borrowed (^fb:ase) candidates proposed: {borrowed}")
    top = [s["candidates"][0]["token"] for s in segs
           if s.get("candidates")][:20]
    print("first top candidates (borrowed, unvalidated):", top)


if __name__ == "__main__":
    main()
