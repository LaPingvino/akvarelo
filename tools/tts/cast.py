#!/usr/bin/env python3
"""Cast the speaking parts: one fixed reference clip per character.

`instruct` describes a *category* of voice, not a voice. OmniVoice picks a
fresh one satisfying "male, elderly, low pitch" on every call, so a character
sounds like a different person from line to line — which is exactly what you
hear if you listen to a whole episode.

Casting fixes that. Each character is auditioned once from their `instruct`,
the take is kept, and every line they speak from then on is *cloned* from that
clip. Cloning is also OmniVoice's most stable mode — voice design is trained
on Chinese and English only, cloning is not — so this buys consistency and
cleaner audio at once.

    tools/tts/cast.py                        # cast whoever is not cast yet
    tools/tts/cast.py --list                 # the whole cast, all versions
    tools/tts/cast.py --takes 3 bob          # three candidates, cast nobody
    tools/tts/cast.py --pick bob=v3          # bob is v3 from now on
    tools/tts/cast.py --recast ana           # new version, adopted at once

**Casting is sticky.** Running it again casts only parts that have no voice
yet and leaves every existing one exactly as it was, so re-running before a
production pass is safe and a rerun of the series keeps the same cast. Nothing
changes a voice except an explicit --recast or --pick.

**Casting is versioned.** A take is never overwritten: each audition writes
the next `<id>-vN.wav` and they all stay on disk, recorded in casting.json
with the instruct and date they came from. Adopting a version is a pointer
change, so going back to the voice you had two attempts ago costs nothing and
loses nothing. Only the recast character's lines fall out of the audio cache;
everyone else's stay.

A part you would rather record yourself needs no tooling: put the WAV in
assets/voices/, set `ref` and `ref_text` (the words actually spoken in it) on
that speaker in voices.json, and casting will leave it alone from then on.

The audition line is deliberately ordinary: a reference clip is a sample of a
voice, not a performance, and anything with strong emotion in it would be
cloned along with the timbre into every line the character ever says.
"""

import argparse
import datetime
import json
import os
import subprocess
import sys

# Auditions are in English, though every line in the film is in Esperanto.
#
# Voice design is trained on English and Chinese only, so asking for "female,
# elderly, low pitch" in English is a request the model was actually taught to
# honour; asking for it in Esperanto is not, and the attributes come back
# loosely applied. Nobody ever hears this clip — it donates a timbre and
# nothing else.
#
# What does carry over is a light anglophone accent in the cloned Esperanto;
# audition in another language if a character should sound different.
AUDITION_LANGUAGE = "en"
AUDITION = ("Good afternoon. I am one of the people in this story, and this "
            "is how I speak when I am telling you something.")

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(os.path.dirname(HERE))


def main():
    ap = argparse.ArgumentParser(
        description="Cast character voices (see the module docstring).")
    ap.add_argument("--project", default="production")
    ap.add_argument("--list", action="store_true",
                    help="show the cast: current version and all takes")
    ap.add_argument("--takes", type=int, metavar="N",
                    help="audition N new versions of each named part without "
                         "adopting any of them")
    ap.add_argument("--pick", nargs="+", metavar="ID=vN", default=None,
                    help="adopt an existing version as a part's voice")
    ap.add_argument("--recast", action="store_true",
                    help="audition a new version of each named part and adopt "
                         "it immediately")
    ap.add_argument("--steps", type=int, default=32,
                    help="diffusion steps for the audition (default 32: this "
                         "clip is cloned into every line the part ever says)")
    ap.add_argument("--repair", action="store_true",
                    help="filter the rumble out of afflicted clips in place, "
                         "as a new version, instead of re-auditioning them")
    ap.add_argument("--retries", type=int, default=2,
                    help="re-auditions allowed when a take comes back unusable")
    ap.add_argument("--reel", action="store_true",
                    help="stitch the whole cast into one WAV for listening, "
                         "with an index of who comes in when")
    ap.add_argument("--dry-run", action="store_true")
    ap.add_argument("parts", nargs="*", help="part names to act on")
    args = ap.parse_args()

    project = os.path.join(ROOT, "projects", args.project)
    cfg_path = os.path.join(project, "voices.json")
    with open(cfg_path) as fh:
        cfg = json.load(fh)

    voice_dir = os.path.join(project, "assets", "voices")
    os.makedirs(voice_dir, exist_ok=True)
    book = Casting(os.path.join(voice_dir, "casting.json"))

    # narrator and default are parts too — they speak more lines than most.
    parts = {"narrator": cfg["narrator"], "default": cfg["default"]}
    parts.update(cfg.get("speakers", {}))

    if args.list:
        return do_list(parts, book, project)
    if args.reel:
        return do_reel(parts, book, project, voice_dir, args.parts)
    if args.pick:
        return do_pick(args.pick, cfg, cfg_path, parts, book, project)
    if args.repair:
        return do_repair(args, cfg, cfg_path, parts, book, project, voice_dir)

    names = args.parts
    if args.takes or args.recast:
        if not names:
            print("name at least one part to recast", file=sys.stderr)
            return 1
        unknown = [n for n in names if n not in parts]
        if unknown:
            print(f"no such part(s): {', '.join(unknown)}", file=sys.stderr)
            return 1
        takes = args.takes or 1
        adopt = bool(args.recast)
    else:
        # The sticky default: only parts with no voice at all.
        names = [n for n, s in sorted(parts.items()) if not s.get("ref")]
        takes, adopt = 1, True
        if not names:
            print("everyone is cast; --recast or --takes to change that")
            return 0

    jobs = []
    for name in names:
        spec = parts[name]
        if not spec.get("instruct"):
            print(f"  {name}: no instruct to audition from, skipping")
            continue
        for _ in range(takes):
            v = book.next_version(name)
            jobs.append({
                "name": name, "version": v,
                "text": AUDITION,
                "language": AUDITION_LANGUAGE,
                "out": os.path.join(voice_dir, f"{name}-v{v}.wav"),
                "instruct": spec["instruct"],
                "sample_rate": cfg.get("sample_rate", 24000),
                # No speed: the reference is the character's natural voice.
                # Per-line pacing is applied when the line is spoken, not
                # baked into the identity every line is cloned from.
            })
            print(f"  {name} v{v}: {spec['instruct']}")

    if not jobs:
        print("nothing to audition")
        return 0
    print(f"auditioning {len(jobs)} take(s)"
          + (" (adopted on success)" if adopt else " (adopting nothing)"))
    if args.dry_run:
        return 0

    # A take now and then comes back as near-silence or a stub. Adopting one
    # would give a character a voice that cannot be heard, and the failure
    # would only surface an episode later, so each take is checked and a bad
    # one is re-auditioned rather than adopted. Rejects keep their version
    # number and stay on disk: the point of versioning is that nothing is
    # quietly thrown away, including the evidence.
    pending, attempt = jobs, 0
    while pending:
        done = run_worker(cfg, pending, args.steps)
        retry = []
        for job in pending:
            if job["out"] not in done:
                continue
            ok, why = check_take(job["out"])
            book.record(job["name"], job["version"], os.path.basename(job["out"]),
                        job["instruct"], args.steps, rejected=None if ok else why)
            if ok:
                if adopt:
                    adopt_version(cfg, parts, job["name"], job["version"],
                                  book, project)
            else:
                print(f"  {job['name']} v{job['version']} rejected: {why}")
                retry.append(job)

        attempt += 1
        if not retry or attempt > args.retries:
            for job in retry:
                print(f"  {job['name']}: still bad after {attempt} attempt(s) "
                      f"— left uncast, try --recast {job['name']}",
                      file=sys.stderr)
            break
        pending = []
        for job in retry:
            v = book.next_version(job["name"])
            pending.append(dict(job, version=v,
                                out=os.path.join(voice_dir,
                                                 f"{job['name']}-v{v}.wav")))
        print(f"re-auditioning {len(pending)} take(s)")
    book.save()

    if adopt:
        save_cfg(cfg, cfg_path)
        print(f"\ncast {len(done)} part(s)")
    else:
        print(f"\n{len(done)} take(s) recorded but not adopted. Listen, then:")
        print(f"  tools/tts/cast.py --pick {jobs[0]['name']}=v{jobs[0]['version']}")
    return 0 if len(done) == len(jobs) else 1


class Casting:
    """casting.json: every take ever made, and which one is in use.

    Kept beside the clips rather than inside voices.json because it is a
    history, not configuration — voices.json says who speaks how, this says
    what was tried and when.
    """

    def __init__(self, path):
        self.path = path
        self.data = {"audition_text": AUDITION, "parts": {}}
        if os.path.exists(path):
            with open(path) as fh:
                self.data = json.load(fh)
        self.data.setdefault("parts", {})

    def part(self, name):
        return self.data["parts"].setdefault(name, {"current": None, "versions": []})

    def next_version(self, name):
        vs = [v["v"] for v in self.part(name)["versions"]]
        return max(vs, default=0) + 1

    def record(self, name, version, filename, instruct, steps, rejected=None):
        p = self.part(name)
        p["versions"] = [v for v in p["versions"] if v["v"] != version]
        entry = {
            "v": version, "file": filename, "instruct": instruct,
            "steps": steps,
            "created": datetime.datetime.now().replace(microsecond=0).isoformat(),
        }
        if rejected:
            entry["rejected"] = rejected
        p["versions"].append(entry)
        p["versions"].sort(key=lambda v: v["v"])

    def adopt(self, name, version):
        self.part(name)["current"] = version

    def file_for(self, name, version):
        for v in self.part(name)["versions"]:
            if v["v"] == version:
                return v["file"]
        return None

    def save(self):
        with open(self.path, "w") as fh:
            json.dump(self.data, fh, indent=2, ensure_ascii=False)
            fh.write("\n")


# A usable audition is a few seconds of audible speech. These bounds are
# loose on purpose — they are here to catch silence and stubs, not to have
# opinions about anyone's delivery.
MIN_SECONDS = 3.0
MIN_RMS = 0.03
# Sub-80 Hz share above this is rumble, not voice. Clean takes measure 0.00 to
# 0.11 here and afflicted ones 0.94 to 1.00, so the threshold sits in a gap
# rather than on a slope.
MAX_RUMBLE = 0.30
# Hiss, as opposed to rumble. A "whisper" instruct in particular comes back as
# broadband noise rather than a voice: spectral flatness 0.56 and a fifth of
# the energy above 6 kHz, where every usable clip measures under 0.31 and
# under 2%. These two together separate hiss from speech without tripping on
# a bright voice.
MAX_FLATNESS = 0.45
MAX_HISS = 0.10


def measure(path):
    """(seconds, rms, rumble, hiss, flatness) for a clip."""
    import numpy as np
    import soundfile as sf

    audio, sr = sf.read(path, dtype="float32")
    if audio.ndim > 1:
        audio = audio[:, 0]
    mag = np.abs(np.fft.rfft(audio)) + 1e-10
    spectrum = mag ** 2
    freqs = np.fft.rfftfreq(len(audio), d=1.0 / sr)
    total = spectrum.sum() + 1e-12
    rumble = float(spectrum[freqs < 80].sum() / total)
    hiss = float(spectrum[freqs > 6000].sum() / total)
    flatness = float(np.exp(np.mean(np.log(mag))) / np.mean(mag))
    return (len(audio) / sr, float(np.sqrt(np.mean(audio ** 2))),
            rumble, hiss, flatness)


def check_take(path):
    """Is this clip usable as a reference? Returns (ok, reason)."""
    try:
        import numpy  # noqa: F401
        import soundfile  # noqa: F401
    except ImportError:
        return True, ""  # no audio tooling: do not block casting on a check
    try:
        seconds, rms, rumble, hiss, flatness = measure(path)
    except Exception as e:
        return False, f"unreadable ({e})"
    if seconds < MIN_SECONDS:
        return False, f"only {seconds:.1f}s of audio"
    if rumble > MAX_RUMBLE:
        return False, f"{rumble:.0%} of energy below 80 Hz (rumble)"
    if flatness > MAX_FLATNESS and hiss > MAX_HISS:
        return False, (f"noise, not voice (flatness {flatness:.2f}, "
                       f"{hiss:.0%} above 6 kHz)")
    if rms < MIN_RMS:
        return False, f"near-silent (rms {rms:.3f})"
    return True, ""


def adopt_version(cfg, parts, name, version, book, project):
    filename = book.file_for(name, version) or f"{name}-v{version}.wav"
    spec = cfg["speakers"][name] if name in cfg.get("speakers", {}) else cfg[name]
    spec["ref"] = os.path.join("assets", "voices", filename)
    spec["ref_text"] = AUDITION
    parts[name] = spec
    book.adopt(name, version)


def save_cfg(cfg, cfg_path):
    with open(cfg_path, "w") as fh:
        json.dump(cfg, fh, indent=2, ensure_ascii=False)
        fh.write("\n")


def do_list(parts, book, project):
    print(f"{'part':14s} {'now':>4s}  {'takes':<12s} {'instruct'}")
    for name, spec in sorted(parts.items()):
        p = book.part(name)
        cur = p["current"]
        vs = ",".join(f"v{v['v']}" + ("✗" if v.get("rejected") else "")
                      for v in p["versions"]) or "—"
        ref = spec.get("ref")
        flag = ""
        if ref and not os.path.exists(os.path.join(project, ref)):
            flag = "  !! ref missing"
        elif ref and cur is None:
            flag = "  (hand-set ref)"
        elif not ref:
            flag = "  (uncast)"
        print(f"{name:14s} {('v%s' % cur) if cur else '—':>4s}  {vs:<12s} "
              f"{spec.get('instruct', '')}{flag}")
    return 0


def do_repair(args, cfg, cfg_path, parts, book, project, voice_dir):
    """Rescue afflicted takes by filtering, not by re-auditioning them.

    The rumble sits *over* intact speech, so a take that fails the check is
    usually recoverable — and recovering it keeps the voice you already have
    rather than rolling the dice for a new one. The filtered result is a new
    version like any other, so the original stays on disk and --pick can go
    back to it.
    """
    sys.path.insert(0, HERE)
    from omnivoice_worker import highpass
    import numpy as np
    import soundfile as sf

    names = args.parts or sorted(parts)
    repaired = []
    for name in names:
        spec = parts.get(name)
        if spec is None or not spec.get("ref"):
            continue
        src = os.path.join(project, spec["ref"])
        if not os.path.exists(src):
            print(f"  {name}: ref missing, skipping", file=sys.stderr)
            continue
        ok, why = check_take(src)
        if ok:
            continue
        if "rumble" not in why:
            print(f"  {name}: {why} — not a rumble, needs --recast")
            continue

        audio, sr = sf.read(src, dtype="float32")
        if audio.ndim > 1:
            audio = audio[:, 0]
        fixed = highpass(audio, sr)
        peak = float(np.max(np.abs(fixed)))
        if peak > 0:
            fixed = fixed * (0.5 / peak)

        v = book.next_version(name)
        dst = os.path.join(voice_dir, f"{name}-v{v}.wav")
        sf.write(dst, fixed, sr, subtype="PCM_16")
        ok, why2 = check_take(dst)
        if not ok:
            # Nothing under the rumble worth keeping. Record the attempt so it
            # is not tried again, and leave the part for --recast.
            book.record(name, v, os.path.basename(dst), spec.get("instruct", ""),
                        0, rejected=f"repair failed: {why2}")
            print(f"  {name} v{v}: repair failed ({why2}) — try --recast {name}")
            continue
        book.record(name, v, os.path.basename(dst), spec.get("instruct", ""), 0)
        adopt_version(cfg, parts, name, v, book, project)
        repaired.append(f"{name} v{v}")
        print(f"  {name}: repaired as v{v}")

    book.save()
    if repaired:
        save_cfg(cfg, cfg_path)
    print(f"\nrepaired {len(repaired)} part(s)")
    return 0


def do_reel(parts, book, project, voice_dir, only):
    """One WAV of the whole cast, in order, for judging them against each other.

    Comparing forty voices by opening forty files is not really comparing them.
    The index printed alongside gives the timestamp each part comes in at, so
    anything that stands out can be found and recast by name.
    """
    import numpy as np
    import soundfile as sf

    names = only or sorted(parts)
    gap = None
    pieces, index, t, sr = [], [], 0.0, None
    for name in names:
        spec = parts.get(name)
        if not spec or not spec.get("ref"):
            continue
        path = os.path.join(project, spec["ref"])
        if not os.path.exists(path):
            continue
        audio, rate = sf.read(path, dtype="float32")
        if audio.ndim > 1:
            audio = audio[:, 0]
        if sr is None:
            sr, gap = rate, np.zeros(int(rate * 0.6), dtype=np.float32)
        cur = book.part(name)["current"]
        index.append((t, name, f"v{cur}" if cur else "hand-set",
                      spec.get("instruct", "")))
        pieces.extend([audio, gap])
        t += len(audio) / sr + len(gap) / sr

    if not pieces:
        print("nothing cast yet", file=sys.stderr)
        return 1

    out = os.path.join(voice_dir, "casting-reel.wav")
    sf.write(out, np.concatenate(pieces), sr, subtype="PCM_16")

    lines = [f"{int(s) // 60:d}:{int(s) % 60:02d}  {n:<14s} {v:<10s} {i}"
             for s, n, v, i in index]
    with open(os.path.join(voice_dir, "casting-reel.txt"), "w") as fh:
        fh.write("\n".join(lines) + "\n")
    print("\n".join(lines))
    print(f"\n{len(index)} parts, {t / 60:.1f} min -> "
          f"{os.path.relpath(out, ROOT)}")
    return 0


def do_pick(picks, cfg, cfg_path, parts, book, project):
    chosen = []
    for pick in picks:
        if "=" not in pick:
            print(f"expected ID=vN, got {pick!r}", file=sys.stderr)
            return 1
        name, _, ver = pick.partition("=")
        if name not in parts:
            print(f"no such part: {name}", file=sys.stderr)
            return 1
        try:
            version = int(ver.lstrip("vV"))
        except ValueError:
            print(f"expected a version like v2, got {ver!r}", file=sys.stderr)
            return 1
        entry = next((v for v in book.part(name)["versions"] if v["v"] == version), None)
        if entry and entry.get("rejected"):
            print(f"{name} v{version} was rejected: {entry['rejected']}",
                  file=sys.stderr)
            return 1
        filename = book.file_for(name, version)
        if not filename or not os.path.exists(
                os.path.join(project, "assets", "voices", filename)):
            have = ",".join(f"v{v['v']}" for v in book.part(name)["versions"])
            print(f"{name} has no v{version} (has: {have or 'nothing'})",
                  file=sys.stderr)
            return 1
        chosen.append((name, version, filename))

    for name, version, filename in chosen:
        adopt_version(cfg, parts, name, version, book, project)
        print(f"{name}: now v{version} ({filename})")
    book.save()
    save_cfg(cfg, cfg_path)
    print(f"\n{len(chosen)} part(s) recast. Their lines re-synthesize on the "
          f"next run; everyone else's stay cached.")
    return 0


def run_worker(cfg, jobs, steps):
    """Drive the ordinary synthesis worker over its ordinary protocol.

    Returns the set of output paths that were written. Casting is just
    synthesis with the result kept, so it reuses the worker rather than
    loading a second copy of the model logic.
    """
    argv = list(cfg["command"])
    for i, a in enumerate(argv):
        if a == "--steps" and i + 1 < len(argv):
            argv[i + 1] = str(steps)
            break
    else:
        argv += ["--steps", str(steps)]

    batch = max(1, int(cfg.get("batch", 1)))
    proc = subprocess.Popen(argv, cwd=ROOT, stdin=subprocess.PIPE,
                            stdout=subprocess.PIPE, text=True)
    done = set()
    try:
        for start in range(0, len(jobs), batch):
            chunk = jobs[start:start + batch]
            # The worker's protocol has no idea what a part is; strip the
            # bookkeeping before it goes over the wire.
            wire = [{k: v for k, v in j.items() if k not in ("name", "version")}
                    for j in chunk]
            req = wire[0] if len(wire) == 1 else {"batch": wire}
            proc.stdin.write(json.dumps(req) + "\n")
            proc.stdin.flush()
            line = proc.stdout.readline()
            if not line:
                print("worker died", file=sys.stderr)
                break
            reply = json.loads(line)
            results = reply.get("results") or [reply]
            for job, r in zip(chunk, results):
                if r.get("ok"):
                    done.add(job["out"])
                    print(f"  {job['name']} v{job['version']} ✓")
                else:
                    print(f"  {job['name']} v{job['version']} FAILED: "
                          f"{r.get('error')}", file=sys.stderr)
    finally:
        proc.stdin.close()
        proc.wait()
    return done


if __name__ == "__main__":
    sys.exit(main())
