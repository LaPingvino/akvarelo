#!/usr/bin/env python3
"""Check the lines that went into an episode for the rumble defect.

OmniVoice occasionally lays a huge sub-80 Hz rumble over a line, which reads
as beating or static. Cloned lines are largely free of it and designed ones
are not, but "largely" is not "never", and a defect found the morning after a
nine-hour run is expensive.

So each episode gets checked as it is produced. The concat list akvarelo writes
names exactly the clips that went into the track, which makes this a read of
the real thing rather than a guess.

    tools/tts/qc.py projects/production/audio/lines/ep01-concat.txt

Prints one line per bad clip and a summary; exits non-zero if any line is bad,
so a production script can record it without parsing anything.
"""

import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from cast import MAX_FLATNESS, MAX_HISS, MAX_RUMBLE, measure  # noqa: E402


def main(argv):
    if len(argv) != 2:
        print(__doc__.strip(), file=sys.stderr)
        return 2
    listing = argv[1]
    try:
        with open(listing) as fh:
            paths = [line.strip()[6:-1].replace("'\\''", "'")
                     for line in fh if line.startswith("file '")]
    except OSError as e:
        print(f"cannot read {listing}: {e}", file=sys.stderr)
        return 2

    # Silence padding is generated, not synthesized; it has nothing to say
    # about the model's output and would count as a hundred false positives.
    paths = [p for p in paths if "/sil-" not in p]

    bad = []
    for path in paths:
        try:
            seconds, rms, rumble, hiss, flatness = measure(path)
        except Exception as e:
            bad.append((path, f"unreadable ({e})"))
            continue
        if rumble > MAX_RUMBLE:
            bad.append((path, f"{rumble:.0%} below 80 Hz"))
        elif flatness > MAX_FLATNESS and hiss > MAX_HISS:
            bad.append((path, f"noise (flatness {flatness:.2f})"))

    for path, why in bad:
        print(f"  {os.path.basename(path)}: {why}")
    print(f"{len(bad)}/{len(paths)} line(s) with rumble")
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
