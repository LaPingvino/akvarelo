#!/usr/bin/env python3
"""Inject concept-keyed whole-sign fallbacks into the render lexica.

Input:  signscore/data/concepts.json -- the concept spine. Schema:
          {"version": 1, "concepts": [
            {"id": "today", "label": "today",
             "forms": {"ase": [{"gloss": "TODAY", "status": "documented",
                                "evidence": ...}],
                       "dse": [{"gloss": "VANDAAG", "status": "gap",
                                "evidence": ...}]},
             "provenance": ...}]}
        Engine codes are ase (ASL), dse (NGT), lpsl (luka pona).
        Plus the render lexica examples/sign-lexicon-{asl,ngt,
        lukapona}.json and the signscore dictionaries they derive
        from (lexicon/{asl,ngt,lukapona}.json).

Output: the same render lexica, with one borrowed whole-sign entry
        injected per gap form that has a documented donor form whose
        render entry exists. The entry copies the donor's poses /
        handshape / duration and is marked fallback:true,
        placeholder:true, validated:false with fallback_donor /
        fallback_concept / fallback_gloss / fallback_note naming the
        borrowing. It renders ONLY when written with the explicit
        opt-in marker (VANDAAG^fb:ase); bare VANDAAG errors. A
        fallback entry is never a documented entry and never enters
        a signscore dictionary.

Honesty contract:
- a gap gloss that IS in the target dictionary is an assertion
  failure: the concept spine is stale -- update concepts.json
  (gap -> documented), rerun, and the stale fallback entry is
  removed by this generator. Documenting a sign removes its
  fallback; that is the point of the mechanism.
- whole-sign fallback entries not generated from the current
  concepts.json are stale: removed on write, reported by --check.
- donor credit travels with the form: the donor entry's source is
  quoted, and an ASL donor keeps its ASL-LEX 2.0 credit (Sehyr et
  al. 2021 / Caselli et al. 2017, CC BY-NC 4.0 adopted).
- donor forms that are themselves fallbacks are never donors
  (no borrowing chains).

Run order: AFTER the per-language generators
(gen-asl-render-lexicon.py, gen-ngt-render-lexicon.py,
gen-lukapona-render-lexicon.py), which regenerate their lexicon
from the dictionary and preserve whole-sign fallback entries
verbatim; this generator then reconciles those entries against
concepts.json. Idempotent: running it twice changes nothing.

  python3 tools/gen-fallback-lexicon.py [--check] [signscore-dir]
  python3 tools/gen-fallback-lexicon.py --concepts=path [--check]
"""
import copy
import json
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent

# engine code -> (acronym, render lexicon, signscore dictionary,
#                 json dump kwargs matching that file's generator)
ENGINES = {
    "ase": ("ASL", "sign-lexicon-asl.json", "asl.json",
            dict(ensure_ascii=False, separators=(",", ":"))),
    "dse": ("NGT", "sign-lexicon-ngt.json", "ngt.json",
            dict(ensure_ascii=False, indent=2, sort_keys=True)),
    "lpsl": ("luka pona", "sign-lexicon-lukapona.json", "lukapona.json",
             dict(ensure_ascii=False, indent=1, sort_keys=True)),
    # DGS forms are video-only neutral placeholders: registered so a
    # future DGS gap can borrow, and so concepts can name DGS forms;
    # borrowing FROM DGS would copy a neutral pose, so donor credit
    # says video-only. No DGS gap forms exist yet.
    "gsg": ("DGS", "sign-lexicon-dgs.json", "dgs.json",
            dict(ensure_ascii=False, separators=(",", ":"), sort_keys=True)),
    # IS: deliberately empty dictionary, every concept a gap; the
    # render lexicon holds only IX + borrowed ^fb:ase entries.
    "ils": ("International Sign", "sign-lexicon-ils.json", "ils.json",
            dict(ensure_ascii=False, separators=(",", ":"), sort_keys=True)),
}
ASL_CREDIT = ("ASL-LEX 2.0 (Sehyr et al. 2021; Caselli et al. 2017), "
              "CC BY-NC 4.0 adopted")


def evidence_text(value):
    """Evidence/provenance may be a string or a structured record."""
    if value is None or value == "":
        return ""
    if isinstance(value, str):
        return value
    return json.dumps(value, ensure_ascii=False, sort_keys=True)


def sentence(text):
    """Evidence text as one sentence, no doubled full stop."""
    return text if text.endswith((".", "!", "?")) else text + "."


def is_whole_sign_fallback(entry):
    return bool(entry.get("fallback") and entry.get("fallback_donor"))


def fallback_entry(concept, target_code, gap, donor_code, donor_form,
                   donor_entry):
    target_name = ENGINES[target_code][0]
    donor_name = ENGINES[donor_code][0]
    gloss, donor_gloss = gap["gloss"], donor_form["gloss"]
    cid = concept["id"]
    label = concept.get("label") or cid
    marker = f"{gloss}^fb:{donor_code}"
    note = (f"Borrowed whole-sign fallback for concept {cid!r} "
            f"({label}): {donor_name} {donor_gloss} used for "
            f"undocumented {target_name} {gloss} only when written "
            f"{marker}. Not documented {target_name}; documenting "
            f"{gloss} in {target_name} removes this fallback.")
    gap_ev = evidence_text(gap.get("evidence"))
    donor_ev = evidence_text(donor_form.get("evidence"))
    provenance = evidence_text(concept.get("provenance"))
    source = (f"Borrowed fallback, not documented {target_name}: donor "
              f"{donor_name} {donor_gloss} from "
              f"{donor_entry.get('source') or 'the donor render lexicon'}. "
              f"Concept mapping: signscore data/concepts.json concept "
              f"{cid!r}" + (f" (provenance: {provenance})" if provenance
                            else "") + ".")
    if donor_code == "ase" and "ASL-LEX" not in source:
        source += f" Donor credit: {ASL_CREDIT}."
    if gap_ev:
        source += f" Gap evidence: {sentence(gap_ev)}"
    entry = {
        "duration": donor_entry.get("duration", 0.8),
        "fallback": True,
        "fallback_concept": cid,
        "fallback_donor": donor_code,
        "fallback_gloss": donor_gloss,
        "fallback_note": note,
        "full_form": (
            f"FALLBACK {marker}: borrowed {donor_name} {donor_gloss} "
            f"form for concept {cid!r} ({label}). Donor full_form: "
            f"{donor_entry.get('full_form') or '(none recorded)'} "
            f"Not a documented {target_name} entry -- {gloss} is a "
            f"documented gap in the concept spine. Schematic "
            f"placeholder, not signer-validated; documenting {gloss} "
            f"in {target_name} removes this fallback."),
        "note": note + (f" Gap evidence: {sentence(gap_ev)}" if gap_ev else "")
                + (f" Donor evidence: {sentence(donor_ev)}" if donor_ev else ""),
        "placeholder": True,
        "poses": copy.deepcopy(donor_entry["poses"]),
        "source": source,
        "validated": False,
        "variants": [],
    }
    if donor_entry.get("handshape") is not None:
        entry["handshape"] = copy.deepcopy(donor_entry["handshape"])
    return entry


def build(signscore, concepts_path):
    """Return {render filename: (lexicon dict, dump kwargs)} plus a
    list of human-readable actions (injected / skipped / stale)."""
    concepts = json.loads(concepts_path.read_text())
    if concepts.get("version") != 1:
        raise SystemExit(f"{concepts_path}: version "
                         f"{concepts.get('version')!r}, want 1")
    render, dictionary = {}, {}
    for code, (_, render_name, dict_name, _) in ENGINES.items():
        render[code] = json.loads(
            (ROOT / "examples" / render_name).read_text())
        dictionary[code] = json.loads(
            (signscore / "lexicon" / dict_name).read_text())

    generated = {code: {} for code in ENGINES}  # code -> gloss -> entry
    actions = []
    seen_ids = set()
    for concept in concepts.get("concepts", []):
        cid = concept.get("id")
        if not cid or cid in seen_ids:
            raise SystemExit(f"concepts.json: missing/duplicate id {cid!r}")
        seen_ids.add(cid)
        forms = concept.get("forms") or {}
        for code in forms:
            if code not in ENGINES:
                raise SystemExit(
                    f"concept {cid!r}: engine code {code!r} not one of "
                    f"{sorted(ENGINES)}")
        donors = [(code, form) for code, fs in forms.items()
                  for form in fs if form.get("status") == "documented"]
        gaps = [(code, form) for code, fs in forms.items()
                for form in fs if form.get("status") == "gap"]
        for target_code, gap in gaps:
            gloss = gap["gloss"]
            assert gloss not in dictionary[target_code].get("entries", {}), (
                f"{gloss} is in the {ENGINES[target_code][0]} dictionary "
                f"but concepts.json concept {cid!r} still calls it a gap; "
                f"update the concept spine (gap -> documented) and rerun "
                f"-- documenting a sign removes its fallback")
            chosen = None
            for donor_code, donor_form in donors:
                if donor_code == target_code:
                    continue
                donor_entry = render[donor_code]["entries"].get(
                    donor_form["gloss"])
                if donor_entry is None or is_whole_sign_fallback(donor_entry):
                    continue
                if not donor_entry.get("poses"):
                    continue
                chosen = (donor_code, donor_form, donor_entry)
                break
            if chosen is None:
                actions.append(
                    f"skip {ENGINES[target_code][0]} {gloss} "
                    f"(concept {cid!r}): no documented donor form with "
                    f"a render entry")
                continue
            donor_code, donor_form, donor_entry = chosen
            existing = render[target_code]["entries"].get(gloss)
            if existing is not None and not is_whole_sign_fallback(existing):
                raise SystemExit(
                    f"{ENGINES[target_code][0]} {gloss}: render entry "
                    f"exists and is not a whole-sign fallback, but "
                    f"concepts.json concept {cid!r} calls it a gap; "
                    f"refusing to overwrite a documented form")
            generated[target_code][gloss] = fallback_entry(
                concept, target_code, gap, donor_code, donor_form,
                donor_entry)
            actions.append(
                f"{ENGINES[target_code][0]} {gloss}^fb:{donor_code} "
                f"<- {ENGINES[donor_code][0]} {donor_form['gloss']} "
                f"(concept {cid!r})")

    out = {}
    for code, (_, render_name, _, dump_kwargs) in ENGINES.items():
        lex = copy.deepcopy(render[code])
        entries = lex["entries"]
        for gloss in sorted(entries):
            if is_whole_sign_fallback(entries[gloss]) and \
                    gloss not in generated[code]:
                actions.append(
                    f"stale {ENGINES[code][0]} {gloss}: whole-sign "
                    f"fallback not generated from concepts.json; removed")
                del entries[gloss]
        entries.update(generated[code])
        lex["entries"] = dict(sorted(entries.items()))
        out[render_name] = (lex, dump_kwargs)
    return out, actions


def main(argv):
    check = "--check" in argv
    args = [a for a in argv if a != "--check"]
    concepts_path = None
    positional = []
    for a in args:
        if a.startswith("--concepts="):
            concepts_path = pathlib.Path(a.split("=", 1)[1])
        elif a.startswith("--"):
            print(f"unknown flag {a}", file=sys.stderr)
            return 2
        else:
            positional.append(a)
    signscore = pathlib.Path(positional[0]) if positional \
        else ROOT.parent / "signscore"
    if concepts_path is None:
        concepts_path = signscore / "data" / "concepts.json"
    if not concepts_path.exists():
        print(f"no concepts file at {concepts_path}", file=sys.stderr)
        return 1
    built, actions = build(signscore, concepts_path)
    stale = []
    for render_name, (lex, dump_kwargs) in sorted(built.items()):
        path = ROOT / "examples" / render_name
        text = json.dumps(lex, **dump_kwargs) + "\n"
        if check:
            if not path.exists() or path.read_text() != text:
                stale.append(render_name)
        elif not path.exists() or path.read_text() != text:
            path.write_text(text)
            print(f"wrote {path}")
    for action in actions:
        print(("check: " if check else "") + action)
    if check and stale:
        print(f"STALE: {', '.join(stale)} differ(s) from generated "
              f"fallback output; rerun tools/gen-fallback-lexicon.py "
              f"(after the per-language generators)", file=sys.stderr)
        return 1
    if check:
        print("current: fallback entries match concepts.json")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
