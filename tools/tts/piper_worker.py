#!/usr/bin/env python3
"""Piper speech worker for akvarelo's `command` engine.

Same protocol as omnivoice_worker.py: one JSON request per line on stdin,
one JSON reply per line on stdout, everything chatty on stderr.

    {"text": "...", "out": "/path/line.wav", "speed": 1.0,
     "sample_rate": 22050, "voice": "en_GB-alan-medium"}
    -> {"ok": true}                      (or {"ok": false, "error": "..."})
    {"batch": [ {...}, {...} ]}
    -> {"ok": true, "results": [{"ok": true}, ...]}

Why this exists alongside OmniVoice: OmniVoice covers 600+ languages
including Esperanto, which is why the film uses it, but on a CPU it runs
roughly three hundred times slower than real time — a four-word line took
over ten minutes here. Piper has no Esperanto voice and never will be
useful to the film, but for a project in a language it does have it
synthesizes faster than real time on the same machine. Two engines, chosen
by what the project is in.

`voice` names a model in --voices-dir (default: next to this script), so
casting a different reader is a voices.json edit rather than a flag.
Each cast entry may also carry `noise_scale`, `noise_w` and `speaker_id`,
which is how a monotone narrator is loosened up without changing the voice.
"""

import argparse
import json
import os
import sys
import wave

import numpy as np
try:
    from piper import PiperVoice, SynthesisConfig
except ImportError:
    from piper_tts import PiperVoice, SynthesisConfig

DEFAULT_VOICE = "en_GB-alan-medium"


def log(*a):
    print(*a, file=sys.stderr, flush=True)


def load(voices_dir, name, cache):
    if name in cache:
        return cache[name]
    path = os.path.join(voices_dir, name + ".onnx")
    if not os.path.exists(path):
        raise FileNotFoundError(
            f"no such voice: {path}\n"
            f"  download one with: python -m piper.download_voices {name}"
        )
    log(f"piper: loading {name}")
    cache[name] = PiperVoice.load(path)
    log("piper: ready")
    return cache[name]


def fnum(item, key, default=None):
    v = item.get(key)
    if v in (None, "", 0):
        return default
    try:
        return float(v)
    except (TypeError, ValueError):
        return default


def _synth_float(voice, text, cfg):
    chunks = [c.audio_float_array for c in voice.synthesize(text, syn_config=cfg)]
    if not chunks:
        return np.zeros(1, dtype=np.float32)
    return np.concatenate(chunks).astype(np.float32)


def _active_duration_s(y, sr):
    if len(y) < 32:
        return 0.0
    pk = float(np.max(np.abs(y)))
    if pk < 1e-5:
        return 0.0
    nz = np.where(np.abs(y) > pk * 0.05)[0]
    return float(nz[-1] - nz[0]) / sr if len(nz) >= 2 else 0.0


def _fade_edges(y, sr, fade_ms=15.0):
    n = min(len(y) // 4, int(sr * fade_ms / 1000.0))
    if n < 4:
        return y
    y = y.copy()
    ramp = 0.5 * (1.0 - np.cos(np.pi * np.arange(n, dtype=np.float32) / n))
    y[:n] *= ramp
    y[-n:] *= ramp[::-1]
    return y


def _is_isolated_single_word(text, short_max):
    """Only pad truly isolated single-word/single-letter lines (no spaces or
    internal punctuation). Multi-word phrases like 'A, avo.' or 'Bo. Birdo.'
    already have context and must never be carrier-trimmed."""
    inner = text.strip().rstrip(".!?")
    if not inner or len(inner) > short_max:
        return False
    return not any(ch in inner for ch in " ,.;:!?—–-\n\t")


def _synth_padded_short(voice, text, cfg, sr):
    """Wrap isolated single-word/letter lines (e.g. 'Jes!', 'Du.', 'ĥo')
    in a full-sentence double-comma carrier so VITS stays inside its trained
    sequence-length range, then slice strictly between the two comma silence
    valleys using pure-numpy RMS (no ASR / librosa dependency, ~100ms).
    Includes a duration sanity gate against raw synthesis so content is never eaten."""
    raw = _synth_float(voice, text, cfg)
    raw_act = _active_duration_s(raw, sr)

    inner = text.strip().rstrip(".!?")
    carrier = f"La vorto estas, , {inner}, , kaj tio sufiĉas."
    y = _synth_float(voice, carrier, cfg)
    if len(y) < int(0.5 * sr):
        return raw

    win = max(16, int(0.012 * sr))
    hop = max(8, int(0.005 * sr))
    n_fr = max(1, (len(y) - win) // hop + 1)
    idx = np.arange(win)[None, :] + np.arange(n_fr)[:, None] * hop
    rms = np.sqrt(np.mean(y[idx] ** 2, axis=1) + 1e-12)
    peak = float(np.max(rms))
    if peak < 1e-5:
        return raw

    active = np.where(rms > peak * 0.04)[0]
    if len(active) < 20:
        return raw
    a0, a1 = int(active[0]), int(active[-1])
    span = max(1, a1 - a0)

    silent = rms[a0:a1 + 1] < (peak * 0.05)
    valleys = []
    i, m = 0, len(silent)
    while i < m:
        if silent[i]:
            j = i
            while j < m and silent[j]:
                j += 1
            if (j - i) >= 4:
                valleys.append((a0 + i, a0 + j, j - i, (0.5 * (i + j)) / span))
            i = j
        else:
            i += 1

    left_cands = [v for v in valleys if 0.24 <= v[3] <= 0.56]
    if left_cands:
        v_left = max(left_cands, key=lambda v: v[2])
        min_right_fr = v_left[1] + int(0.10 / (hop / sr))
        right_cands = [v for v in valleys if v[0] >= min_right_fr and v[3] <= 0.84]
        if right_cands:
            v_right = max(right_cands, key=lambda v: v[2])
            pad = int(0.020 * sr)
            s0 = max(0, v_left[1] * hop - pad)
            s1 = min(len(y), v_right[0] * hop + win + pad)
            seg = y[s0:s1]
            seg_act = _active_duration_s(seg, sr)
            # Sanity gate: reject any trim that ate content (<50% of raw active dur) or leaked carrier (>1.4s)
            if seg_act >= max(0.14, 0.50 * raw_act) and len(seg) <= int(1.4 * sr):
                return _fade_edges(seg, sr, fade_ms=15.0)

    return raw


def synth(voice, item, default_rate, defaults):
    text = (item.get("text") or "").strip()
    if not text:
        raise ValueError("empty text")
    out = item["out"]

    # akvarelo sends the cast's espeak words-per-minute re-expressed as a factor
    # (160 wpm = 1.0). Piper's length_scale is the reciprocal: larger is
    # slower, so a request to speak faster has to divide rather than multiply.
    speed = float(item.get("speed") or 1.0)

    # noise_w_scale is the one that matters for narration. It controls how
    # much the predicted phoneme durations are allowed to vary, and at the
    # model default a long read comes out metronomic: every clause the same
    # length, every sentence the same shape. Raising it gives the rhythm
    # somewhere to move. noise_scale does the same for timbre, more subtly,
    # and too much of either turns natural into unsteady.
    cfg = SynthesisConfig(
        length_scale=(1.0 / speed if speed > 0 else 1.0),
        noise_scale=fnum(item, "noise_scale", defaults.get("noise_scale")),
        noise_w_scale=fnum(item, "noise_w", defaults.get("noise_w")),
        speaker_id=int(item["speaker_id"]) if item.get("speaker_id") not in (None, "") else None,
    )

    pad_short = item.get("pad_short", defaults.get("pad_short", False))
    short_max = int(item.get("short_max", defaults.get("short_max", 8)))

    os.makedirs(os.path.dirname(out) or ".", exist_ok=True)
    if pad_short and _is_isolated_single_word(text, short_max):
        sr = voice.config.sample_rate
        y = _synth_padded_short(voice, text, cfg, sr)
        pcm = np.clip(y * 32767.0, -32768, 32767).astype("<i2")
        with wave.open(out, "wb") as wav:
            wav.setnchannels(1)
            wav.setsampwidth(2)
            wav.setframerate(sr)
            wav.writeframes(pcm.tobytes())
    else:
        with wave.open(out, "wb") as wav:
            voice.synthesize_wav(text, wav, syn_config=cfg)

    # The caller splices lines with ffmpeg's concat demuxer, which refuses to
    # join clips whose format differs, so a rate mismatch has to be a loud
    # failure here rather than a confusing one three steps later.
    with wave.open(out, "rb") as wav:
        got = wav.getframerate()
    want = int(item.get("sample_rate") or default_rate or got)
    if want and got != want:
        raise ValueError(
            f"voice produced {got} Hz but the project asked for {want} Hz; "
            f'set "sample_rate": {got} in voices.json'
        )
    return got


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--voices-dir",
                    default=os.path.join(os.path.dirname(os.path.abspath(__file__)),
                                         "piper-voices"))
    ap.add_argument("--voice", default=DEFAULT_VOICE)
    ap.add_argument("--sample-rate", type=int, default=0,
                    help="expected output rate; 0 accepts whatever the voice is")
    ap.add_argument("--noise-scale", type=float, default=None,
                    help="timbre variation; model default if unset")
    ap.add_argument("--noise-w", type=float, default=None,
                    help="phoneme-duration variation. The lever against a "
                         "monotone read: try 0.9-1.2 for narration")
    ap.add_argument("--pad-short", action="store_true",
                    help="wrap isolated short single-clause lines (<=10 chars) in a "
                         "carrier sentence and valley-slice to avoid VITS 1-word glitches")
    ap.add_argument("--short-max", type=int, default=10,
                    help="max character length for --pad-short (default 10)")
    args = ap.parse_args()

    defaults = {
        "noise_scale": args.noise_scale,
        "noise_w": args.noise_w,
        "pad_short": args.pad_short,
        "short_max": args.short_max,
    }
    cache = {}

    for line in sys.stdin:
        line = line.strip()
        if not line:
            continue
        try:
            req = json.loads(line)
        except json.JSONDecodeError as e:
            print(json.dumps({"ok": False, "error": f"bad request: {e}"}), flush=True)
            continue

        items = req["batch"] if "batch" in req else [req]
        results = []
        for it in items:
            try:
                name = it.get("voice") or args.voice
                voice = load(args.voices_dir, name, cache)
                synth(voice, it, args.sample_rate, defaults)
                results.append({"ok": True})
            except Exception as e:  # noqa: BLE001 — one bad line must not kill the run
                log(f"piper: {type(e).__name__}: {e}")
                results.append({"ok": False, "error": f"{type(e).__name__}: {e}"})

        if "batch" in req:
            print(json.dumps({"ok": all(r["ok"] for r in results),
                              "results": results}), flush=True)
        else:
            print(json.dumps(results[0]), flush=True)


if __name__ == "__main__":
    main()
