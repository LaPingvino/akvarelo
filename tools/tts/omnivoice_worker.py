#!/usr/bin/env python3
"""OmniVoice worker for akvarelo's `command` speech engine.

Protocol (see voiceengine.go): one JSON request per line on stdin, one JSON
reply per line on stdout. Everything chatty — model loading, progress bars,
warnings — goes to stderr, because stdout is the wire.

    {"text": "...", "out": "/path/line.wav", "instruct": "male, elderly",
     "ref": "ref.wav", "ref_text": "...", "speed": 1.1, "sample_rate": 24000}
    -> {"ok": true}   or   {"ok": false, "error": "..."}

The model is loaded on the first request, not at startup: akvarelo only starts a
worker when a line is actually missing from the cache, and a run where
everything is cached should cost nothing.

Two ways to give a character a voice:
  instruct  — describe it ("female, elderly, low pitch"). No audio needed,
              but OmniVoice trains voice design on Chinese and English only,
              so for Esperanto it is a suggestion, not a guarantee.
  ref/ref_text — clone it from a reference clip. Stable, and the only way to
              cast a specific voice. Any language of reference works.

The file is named *_worker.py, not omnivoice.py: a module named omnivoice.py
shadows the omnivoice package and the import fails.

Usage: omnivoice_worker.py [--model NAME] [--device cpu|cuda:0] [--steps N]
                           [--threads N] [--language eo]
"""

import argparse
import json
import os
import sys


def log(msg):
    print(msg, file=sys.stderr, flush=True)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--model", default="k2-fsa/OmniVoice")
    ap.add_argument("--device", default="cpu")
    ap.add_argument("--steps", type=int, default=32,
                    help="diffusion steps; 16 is roughly twice as fast")
    ap.add_argument("--language", default="eo")
    ap.add_argument("--threads", type=int, default=os.cpu_count(),
                    help="CPU threads for torch (cpu device only)")
    args = ap.parse_args()

    model = None

    for line in sys.stdin:
        line = line.strip()
        if not line:
            continue
        try:
            req = json.loads(line)
        except json.JSONDecodeError as e:
            print(json.dumps({"ok": False, "error": f"bad request: {e}"}), flush=True)
            continue

        try:
            if model is None:
                import torch
                from omnivoice import OmniVoice
                if args.device == "cpu" and args.threads:
                    # Torch defaults to physical cores; on this workload more
                    # threads still helps, and nothing else is competing for
                    # the machine during a synthesis run.
                    torch.set_num_threads(args.threads)
                log(f"omnivoice: loading {args.model} on {args.device} "
                    f"(first line only; this takes a while)")
                # float32 on CPU: half precision is not meaningfully faster
                # there and several ops fall back or fail outright.
                dtype = torch.float32 if args.device == "cpu" else torch.float16
                model = OmniVoice.from_pretrained(
                    args.model, device_map=args.device, dtype=dtype)
                log("omnivoice: ready")

            items = req["batch"] if "batch" in req else [req]
            results = write_batch(model, items, args)
            ok = all(r["ok"] for r in results)
            print(json.dumps({"ok": ok, "results": results}), flush=True)
        except Exception as e:  # one bad request must not kill the worker
            print(json.dumps({"ok": False, "error": f"{type(e).__name__}: {e}"}),
                  flush=True)


def write_batch(model, items, args):
    """Synthesize a batch, returning one {"ok": ...} per item, in order.

    Items are grouped by voice mode before generating: OmniVoice takes lists
    for text/instruct/speed, but cloning and voice design are different
    arguments, so a batch that mixes them goes out as one call per mode.
    """
    results = [None] * len(items)
    groups = {}
    for i, it in enumerate(items):
        mode = "clone" if it.get("ref") else ("design" if it.get("instruct") else "auto")
        groups.setdefault(mode, []).append(i)

    for mode, idx in groups.items():
        try:
            audios = generate(model, [items[i] for i in idx], mode, args)
        except Exception as e:
            # A batch is a convenience, not a contract: if the group fails,
            # retry its lines one at a time so one bad line costs one line.
            log(f"omnivoice: batch of {len(idx)} failed ({e}); retrying singly")
            audios = None

        for k, i in enumerate(idx):
            try:
                audio = audios[k] if audios is not None else \
                    generate(model, [items[i]], mode, args)[0]
                write_wav(audio, items[i])
                results[i] = {"ok": True}
            except Exception as e:
                results[i] = {"ok": False, "error": f"{type(e).__name__}: {e}"}
    return results


def generate(model, items, mode, args):
    kw = {"text": [it["text"] for it in items],
          # Language is per-item. Casting auditions in English, where voice
          # design is actually trained, and clones that clip into Esperanto
          # afterwards — designing a voice *while* speaking Esperanto is what
          # produces the rumble-laden takes.
          "language": [it.get("language") or args.language for it in items]}
    if mode == "clone":
        kw["ref_audio"] = [it["ref"] for it in items]
        if all(it.get("ref_text") for it in items):
            kw["ref_text"] = [it["ref_text"] for it in items]
    elif mode == "design":
        kw["instruct"] = [it["instruct"] for it in items]
    if any(it.get("speed") for it in items):
        kw["speed"] = [it.get("speed") or 1.0 for it in items]
    return model.generate(num_step=args.steps, **kw)


# OmniVoice sometimes lays an enormous sub-audible rumble over the speech —
# in one casting run, 22 of 41 clips had 94-100% of their total energy below
# 80 Hz, which swamps the voice and reads as "beating" or "static" depending on
# how much of it there is. The speech underneath is intact: filtering the
# rumble out recovers it. Nothing wanted is lost either way, since no voice in
# this film has content below 80 Hz.
HIGHPASS_HZ = 80.0


def highpass(audio, sr, cut=HIGHPASS_HZ):
    import numpy as np

    try:
        from scipy.signal import butter, sosfiltfilt
    except ImportError:
        # FFT fallback so the worker still cleans up without scipy.
        spec = np.fft.rfft(audio)
        f = np.fft.rfftfreq(len(audio), d=1.0 / sr)
        ratio = (f / cut) ** 2
        spec *= ratio / (1.0 + ratio)
        return np.fft.irfft(spec, n=len(audio)).astype(np.float32)

    sos = butter(4, cut, btype="highpass", fs=sr, output="sos")
    # Zero-phase: a one-directional filter would smear the transients that
    # make consonants legible.
    return sosfiltfilt(sos, audio).astype(np.float32)


def write_wav(audio, req):
    import numpy as np

    import soundfile as sf

    audio = np.asarray(audio, dtype=np.float32).reshape(-1)

    # OmniVoice emits 24 kHz. akvarelo splices the line into a track with the
    # ffmpeg concat demuxer, which refuses to join clips whose format differs
    # — so the rate it asked for is the rate it gets, mono 16-bit.
    want = int(req.get("sample_rate") or 24000)
    if want != 24000:
        audio = resample(audio, 24000, want)

    if req.get("highpass", HIGHPASS_HZ):
        audio = highpass(audio, want, float(req.get("highpass", HIGHPASS_HZ)))

    # Renormalize after filtering: when the rumble was most of the signal,
    # removing it leaves the speech far below the level of an unaffected clip,
    # and a cast at wildly different volumes is its own problem.
    peak = float(np.max(np.abs(audio))) if audio.size else 0.0
    if peak > 0:
        audio = audio * (0.5 / peak)

    sf.write(req["out"], audio, want, subtype="PCM_16")


def resample(audio, src, dst):
    import numpy as np
    import torch
    import torchaudio

    out = torchaudio.functional.resample(
        torch.from_numpy(audio).unsqueeze(0), src, dst)
    return out.squeeze(0).numpy().astype(np.float32)


if __name__ == "__main__":
    main()
