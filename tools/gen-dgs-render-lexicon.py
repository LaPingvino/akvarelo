#!/usr/bin/env python3
"""Generate examples/sign-lexicon-dgs.json from signscore lexicon/dgs.json.

SignDict entries are video-link documentation with NO phonology, so
every render entry is the same neutral placeholder pose, flagged
video-only in full_form/note: the signer shows that a sign exists and
where to watch it, never an invented form. IX pointing is added
(generic pointing, not a SignDict entry). Whole-sign fallback entries
(gen-fallback-lexicon.py) are preserved verbatim.

  python3 tools/gen-dgs-render-lexicon.py [--check] [signscore-dir]
"""
import json
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
NEUTRAL = {"left_hand": [235, 455], "right_hand": [405, 455],
           "left_depth": 0.15, "right_depth": 0.15,
           "left_shape": "open", "right_shape": "open"}


def build(signscore):
    lex = json.loads((signscore / "lexicon" / "dgs.json").read_text(
        encoding="utf-8"))
    entries = {}
    for gloss, e in sorted(lex["entries"].items()):
        assert e.get("video_only"), f"{gloss}: not video_only"
        assert e["placeholder"] and not e["validated"], gloss
        entries[gloss] = {
            "duration": 0.8, "poses": [dict(NEUTRAL)],
            "placeholder": True, "validated": False,
            "full_form": "video-only: neutral placeholder, watch linked video",
            "note": "SignDict crowdsourced, confidence low",
            "source": "SignDict API import 2026-12-30 (see dictionary)",
        }
    entries["IX"] = {
        "duration": 0.6, "poses": [dict(NEUTRAL)],
        "placeholder": True, "validated": False,
        "full_form": "generic pointing placeholder (not a SignDict entry)",
        "note": "pointing pose is computed from the locus by the rig",
        "source": "SignScore generic pointing; no DGS form claimed",
    }
    return {"version": 1, "language": "gsg", "entries": entries}


def main():
    check = "--check" in sys.argv
    args = [a for a in sys.argv[1:] if not a.startswith("--")]
    signscore = pathlib.Path(args[0]) if args else ROOT.parent / "signscore"
    out_path = ROOT / "examples" / "sign-lexicon-dgs.json"
    new = build(signscore)
    if out_path.exists():
        old = json.loads(out_path.read_text(encoding="utf-8"))
        for gloss, e in old.get("entries", {}).items():
            if e.get("fallback") and e.get("fallback_donor"):
                new["entries"][gloss] = e
    text = json.dumps(new, ensure_ascii=False, separators=(",", ":"),
                      sort_keys=True) + "\n"
    if check:
        cur = out_path.read_text(encoding="utf-8") if out_path.exists() else ""
        if cur != text:
            print("sign-lexicon-dgs.json stale; regenerate")
            return 1
        print(f"dgs render lexicon current: {len(new['entries'])} entries")
        return 0
    out_path.write_text(text, encoding="utf-8")
    print(f"wrote {out_path}: {len(new['entries'])} entries, "
          f"{len(text)} bytes")
    return 0


if __name__ == "__main__":
    sys.exit(main())
