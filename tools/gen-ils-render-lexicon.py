#!/usr/bin/env python3
"""Generate examples/sign-lexicon-ils.json (International Sign).

The IS dictionary (signscore lexicon/ils.json) is deliberately empty:
IS has no standardised lexicon and no openly licensed IS dictionary is
importable (checked 2026-12-30, signscore languages/ils.md). So this
render lexicon contains only generic IX pointing; every sign form is
a borrowed ASL fallback injected by gen-fallback-lexicon.py from
data/concepts.json (45 concept gaps), rendering only on explicit
GLOSS^fb:ase opt-in. A borrowed form is never a documented IS sign.
Fallback entries are preserved verbatim across regeneration.

  python3 tools/gen-ils-render-lexicon.py [--check] [signscore-dir]
"""
import json
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
NEUTRAL = {"left_hand": [235, 455], "right_hand": [405, 455],
           "left_depth": 0.15, "right_depth": 0.15,
           "left_shape": "open", "right_shape": "open"}


def build(signscore):
    lex = json.loads((signscore / "lexicon" / "ils.json").read_text(
        encoding="utf-8"))
    assert not lex.get("entries"), (
        "lexicon/ils.json gained entries: documented IS forms need "
        "per-item provenance and a real generator, not this shell")
    entries = {"IX": {
        "duration": 0.6, "poses": [dict(NEUTRAL)],
        "placeholder": True, "validated": False,
        "full_form": "generic pointing placeholder (not an IS entry)",
        "note": "pointing pose is computed from the locus by the rig",
        "source": "SignScore generic pointing; no IS form claimed",
    }}
    return {"version": 1, "language": "ils", "entries": entries}


def main():
    check = "--check" in sys.argv
    args = [a for a in sys.argv[1:] if not a.startswith("--")]
    signscore = pathlib.Path(args[0]) if args else ROOT.parent / "signscore"
    out_path = ROOT / "examples" / "sign-lexicon-ils.json"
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
            print("sign-lexicon-ils.json stale; regenerate")
            return 1
        print(f"ils render lexicon current: {len(new['entries'])} entries")
        return 0
    out_path.write_text(text, encoding="utf-8")
    print(f"wrote {out_path}: {len(new['entries'])} entries, "
          f"{len(text)} bytes")
    return 0


if __name__ == "__main__":
    sys.exit(main())
