#!/usr/bin/env python3
"""Synthetic signread round-trip: render signs, read them back.

Renders each gloss as its own short video with `akvarelo sign`
(schematic avatar, no hints), runs `akvarelo signread --lexicon`
on it, and measures segment detection (exactly one segment?) and
candidate recall@1/5/10 for the true gloss.

This proves the pipeline end to end on synthetic material whose
ground truth is known. It does NOT measure real-world recognition:
the avatar is schematic, the lexicon poses generated the video, and
handshape -- the discriminating channel -- is invisible to motion
energy. Report numbers with that framing.

Usage:
  python3 tools/signread-roundtrip.py [--lang=lpsl]
      [--lexicon=examples/sign-lexicon-lukapona.json]
      [--signs=SOWELI,PAN,...] [--bin=/tmp/akvarelo] [--oracle=1]
      [--style=default|high-contrast|big-hands|silhouette|line|
               blueprint|night|robot] [--pose=1]

--oracle=1 passes each sign's handshape_letter/location from the
lexicon as verifier-observed features: an upper bound showing what
the discriminating channel would buy, never a recognition claim.
"""
import json
import pathlib
import subprocess
import sys
import tempfile

DEFAULT_SIGNS = ("SOWELI PAN MOKU MI SINA TOKI PONA ALA LUKA NI MUN "
                 "SUNO TELO KASI WASO KALA JAN MELI MIJE TOMO LUPA MA "
                 "KON KULE").split()

def main():
    opts = {"lang": "lpsl",
            "lexicon": "examples/sign-lexicon-lukapona.json",
            "signs": ",".join(DEFAULT_SIGNS), "bin": "/tmp/akvarelo"}
    for a in sys.argv[1:]:
        if a.startswith("--") and "=" in a:
            k, v = a[2:].split("=", 1)
            opts[k] = v
    signs = opts["signs"].split(",")
    here = pathlib.Path(__file__).resolve().parent.parent
    lexicon = here / opts["lexicon"]
    results = []
    with tempfile.TemporaryDirectory() as td:
        td = pathlib.Path(td)
        for gloss in signs:
            sgn = td / "one.sgn"
            sgn.write_text(f"# lang: {opts['lang']}\n{gloss}\n")
            mp4 = td / "one.mp4"
            style = [f"--style={opts['style']}"] if opts.get("style") else []
            r = subprocess.run([opts["bin"], "sign", str(sgn), str(mp4),
                                f"--lexicon={lexicon}", "--no-hints",
                                "--fps=10"] + style,
                               capture_output=True, text=True)
            if r.returncode:
                results.append({"gloss": gloss, "error": r.stderr[-200:]})
                continue
            out = td / "out"
            extra = []
            if opts.get("oracle"):
                entry = json.loads(lexicon.read_text())["entries"][gloss]
                if entry.get("handshape_letter"):
                    extra.append("--observed-handshape="
                                 + entry["handshape_letter"])
                if entry.get("location"):
                    extra.append("--observed-location="
                                 + entry["location"])
            if opts.get("pose"):
                extra = extra + ["--pose"]
            r = subprocess.run([opts["bin"], "signread", str(mp4), str(out),
                                f"--lexicon={lexicon}"] + extra,
                               capture_output=True, text=True)
            if r.returncode:
                results.append({"gloss": gloss, "error": r.stderr[-200:]})
                continue
            manifest = json.loads((out / "manifest.json").read_text())
            segs = manifest.get("segments") or []
            rank = None
            if segs:
                cands = [c["gloss"] for c in segs[0].get("candidates", [])]
                if gloss in cands:
                    rank = cands.index(gloss) + 1
            results.append({"gloss": gloss, "segments": len(segs),
                            "rank": rank,
                            "top": [c["gloss"] for c in
                                    segs[0].get("candidates", [])[:5]]
                            if segs else []})
    ok = [r for r in results if "error" not in r]
    n = len(ok)
    def recall(k):
        return sum(1 for r in ok if r["rank"] and r["rank"] <= k)
    summary = {
        "style": opts.get("style", "default"),
        "pose": bool(opts.get("pose")),
        "signs": len(signs), "rendered": n,
        "one_segment": sum(1 for r in ok if r["segments"] == 1),
        "recall_at_1": recall(1), "recall_at_5": recall(5),
        "recall_at_10": recall(10),
        "note": "synthetic round-trip; pipeline proof, not real-world recognition",
    }
    print(json.dumps({"summary": summary, "results": results}, indent=1))
    return 0

if __name__ == "__main__":
    sys.exit(main())
