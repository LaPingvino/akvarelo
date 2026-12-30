#!/usr/bin/env python3
"""Cross-language signread transfer test: ASL-calibrated matcher, STS-shaped observations.

STS (Swedish Sign Language) dictionary import is blocked (no bulk/API
offered, no licence stated at source; see signscore languages/sts.md),
so this is a SYNTHETIC feature-transfer test, not STS recognition:
every ASL-LEX entry in signscore lexicon/asl.json is turned into a
synthetic segment query and ranked against the whole ASL lexicon with
the signread candidate weights (signread_candidates.go), under three
observation regimes:

- native: verifier-observed handshape + minor location + sign type +
  major location + handedness + contact (the ASL oracle-ish bound).
- transfer_coarse: only channels that survive a language switch
  without a shared label inventory -- coarse location band
  (head/body/neutral-hand), movement presence, repetition,
  two-handedness, contact. This models reading STS form descriptions
  (place/handshape names in Swedish transcription) with an
  ASL-calibrated matcher before any STS label mapping exists.
- transfer_family: transfer_coarse + handshape family (selected
  fingers + flexion class instead of the exact ASL-LEX label), the
  first mapping an STS import would add.

Recall@1/5/10 for the true gloss. Honest framing: queries are derived
from the same phonology records they are matched against, so native
numbers are an upper bound; the transfer drop is the measurement.

Usage: python3 tools/signread-transfer-sts.py [--self-test]
"""
import json
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
LEXICON = ROOT.parent / "signscore" / "lexicon" / "asl.json"


def band(major):
    return {"Head": "head", "Body": "body", "Arm": "body"}.get(major, "neutral")


def score(query, phon, freq, mode):
    s = 0.0
    moving = query["move"] not in ("None", "")
    repeated = query["repeat"] == "1"
    if mode == "native":
        if phon["major"] == query["major"]:
            s += 2
        if phon["hs"] == query["hs"]:
            s += 3
        if phon["minor"] == query["minor"]:
            s += 2
        if phon["type"] == query["type"]:
            s += 1.5
    else:
        if band(phon["major"]) == band(query["major"]):
            s += 2
        if mode == "transfer_family":
            if phon.get("sel") == query.get("sel") and phon.get("flex") == query.get("flex"):
                s += 1.5
    if moving and phon["move"] not in ("None", ""):
        s += 1.5
    if not moving and phon["move"] == "None":
        s += 1.5
    if repeated and phon["repeat"] == "1":
        s += 1
    if not repeated and phon["repeat"] == "0":
        s += 0.5
    if (phon["type"] != "OneHanded") == (query["type"] != "OneHanded"):
        s += 1.5
    if phon["contact"] in ("0", "1") and phon["contact"] == query["contact"]:
        s += 1
    if freq:
        s += min(1.0, max(0.0, (freq - 3) / 4))
    return s


def main():
    entries = {}
    for gloss, e in json.load(open(LEXICON, encoding="utf-8"))["entries"].items():
        if e.get("asl_lex"):
            entries[gloss] = (e["asl_lex"]["phonology"], e["asl_lex"].get("frequency") or 0)
    modes = ("native", "transfer_coarse", "transfer_family")
    hits = {m: [0, 0, 0] for m in modes}
    for gloss, (query, _) in entries.items():
        for mode in modes:
            ranked = sorted(
                entries.items(),
                key=lambda kv: (-score(query, kv[1][0], kv[1][1], mode), kv[0]),
            )
            rank = next(i for i, (g, _) in enumerate(ranked) if g == gloss)
            for j, k in enumerate((1, 5, 10)):
                if rank < k:
                    hits[mode][j] += 1
    n = len(entries)
    print(f"synthetic transfer test over {n} ASL-LEX entries (queries derived from phonology records; native = upper bound)")
    for mode in modes:
        h = hits[mode]
        print(f"{mode:16s} recall@1 {h[0]}/{n} ({h[0]/n:.1%})  @5 {h[1]}/{n} ({h[1]/n:.1%})  @10 {h[2]}/{n} ({h[2]/n:.1%})")
    if "--self-test" in sys.argv:
        assert hits["native"][2] > hits["transfer_coarse"][2], "native must beat coarse transfer"
        assert hits["transfer_family"][2] >= hits["transfer_coarse"][2], "family mapping must not hurt"
        print("self-test ok: native > transfer_coarse, family mapping does not hurt")


if __name__ == "__main__":
    main()
