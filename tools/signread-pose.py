#!/usr/bin/env python3
"""Pose/keypoint layer for `akvarelo signread` (optional backend).

Runs MediaPipe Hands (21 landmarks/hand) + Pose (33 landmarks) over
a video at the signread sample rate and derives, per segment, the
observed features motion energy cannot see:

- selected-finger extension pattern -> handshape FAMILY guess
  (family-level only: a/s/t fists, v/h/r, 5/curved_5 are not
  separable from landmarks alone, and are never claimed as exact),
- major/minor location from the dominant wrist against face/torso
  pose landmarks (ASL-LEX major/minor vocabulary),
- two-handedness (both hands raised/active, not a resting lap hand),
- contact proximity (hand to face/torso/other hand),
- movement direction + repetition from the wrist trajectory.

Output is one JSON document: backend identity/version, per-segment
observed features with confidences, and the per-frame keypoints
themselves (the manifest's `keypoints` slot points at a per-segment
file `akvarelo signread --pose` writes from this). Features are
only asserted where landmarks were actually detected; a segment
with no hand detection gets nulls, and signread falls back to
motion-only scoring for it. Nothing here recognises a gloss.

Backend choice (2026-12-30): MediaPipe 0.10.21, Apache-2.0,
solutions Hands+Pose (models bundled in the wheel, no download at
run time, no vendored blobs in this repo). It is heavy (pulls
opencv-contrib/jax/matplotlib) and version-sensitive (needs
protobuf<5), so it lives in its own venv and signread works
without it:

  python3 -m venv ~/.cache/signscore/pose-venv
  ~/.cache/signscore/pose-venv/bin/pip install "mediapipe==0.10.21" "protobuf>=4.25.3,<5"

(On small-tmpfs machines set TMPDIR to a disk path first; pip
unpacks large wheels there.) `akvarelo signread --pose` finds that
venv automatically, or takes --pose-python=/path/to/python.

Usage:
  signread-pose.py <video> <segments.json> <out.json> [--fps=10] [--width=640]
  segments.json: [{"index":1,"start":0.0,"end":1.2}, ...]
  signread-pose.py --self-test   (pure geometry, no MediaPipe needed)
"""
import json
import math
import pathlib
import subprocess
import sys
import time

# Hand landmark indices (MediaPipe): wrist 0, thumb 1-4,
# index 5-8, middle 9-12, ring 13-16, pinky 17-20.
FINGERS = [("thumb", 2, 3, 4), ("index", 5, 6, 8), ("middle", 9, 10, 12),
           ("ring", 13, 14, 16), ("pinky", 17, 18, 20)]
FINGER_JOINTS = {"thumb": (1, 2, 3, 4), "index": (5, 6, 7, 8),
                 "middle": (9, 10, 11, 12), "ring": (13, 14, 15, 16),
                 "pinky": (17, 18, 19, 20)}
# Pose landmark indices used as location anchors.
POSE = {"nose": 0, "eye_l": 2, "eye_r": 5, "ear_l": 7, "ear_r": 8,
        "mouth_l": 9, "mouth_r": 10, "shoulder_l": 11, "shoulder_r": 12,
        "elbow_l": 13, "elbow_r": 14, "wrist_l": 15, "wrist_r": 16,
        "hip_l": 23, "hip_r": 24}


def dist(a, b):
    return math.hypot(a[0] - b[0], a[1] - b[1])


def median(vals):
    vals = sorted(vals)
    if not vals:
        return None
    n = len(vals)
    return vals[n // 2] if n % 2 else (vals[n // 2 - 1] + vals[n // 2]) / 2


def finger_straightness(hand, name):
    """|tip-base| / summed segment lengths: ~1 straight, low folded."""
    pts = [hand[i] for i in FINGER_JOINTS[name]]
    total = sum(dist(pts[i], pts[i + 1]) for i in range(len(pts) - 1))
    if total <= 0:
        return 0.0
    return dist(pts[0], pts[-1]) / total


def hand_size(hand):
    return dist(hand[0], hand[9]) or 1e-6  # wrist -> middle MCP


def classify_handshape(straight, thumb_tip_dist, pinch):
    """straight: {finger: 0..1}; thumb_tip_dist: thumb tip to index
    MCP in hand-size units; pinch: {finger: thumb-tip distance in
    hand-size units}. Returns (family, pattern, margin).

    Pattern is one char per finger (thumb..pinky): E extended,
    B bent/curved, F folded. Family is deliberately coarse -- the
    scorer matches it against a SET of lexicon handshapes.
    """
    state = {}
    for name, s in straight.items():
        if name == "thumb":
            state[name] = "E" if (s > 0.78 and thumb_tip_dist > 0.55) \
                else ("B" if s > 0.6 else "F")
        else:
            state[name] = "E" if s > 0.82 else ("B" if s > 0.62 else "F")
    pattern = "".join(state[n] for n, *_ in FINGERS)
    ext = {n for n in state if state[n] == "E"}
    bent = {n for n in state if state[n] == "B"}
    fingers = ext - {"thumb"}
    margin = min(abs(s - t) for s in straight.values() for t in (0.62, 0.82))
    # Pinch shapes first: thumb tip touching a fingertip while the
    # other fingers stay extended (f / open_8), or all fingertips
    # gathered to the thumb (o / baby_o).
    if pinch and min(pinch.values()) < 0.28:
        touching = min(pinch, key=pinch.get)
        if len(fingers) >= 3 and touching in ("index", "middle"):
            return "f", pattern, margin
        if len(fingers) <= 1 and len(bent) >= 2:
            return "o", pattern, margin
    if len(fingers) == 4:
        if "thumb" in ext:
            return "5", pattern, margin
        return "b", pattern, margin
    if fingers == {"index", "middle", "ring"}:
        return "w", pattern, margin
    if fingers == {"index", "middle"}:
        return "v", pattern, margin
    if fingers == {"index", "pinky"}:
        return "horns", pattern, margin
    if fingers == {"index"}:
        return ("l" if "thumb" in ext else "1"), pattern, margin
    if fingers == {"pinky"}:
        return ("y" if "thumb" in ext else "i"), pattern, margin
    if fingers == {"middle"}:
        return "f", pattern, margin  # 8/open_8 family
    if len(fingers) == 3:
        return "w", pattern, margin
    if not fingers:
        if len(bent) >= 3:
            # Curved but not gathered: c/claw/curved_5 territory.
            return "c", pattern, margin
        if bent == {"index"} or bent == {"index", "middle"}:
            return ("1" if len(bent) == 1 else "v"), pattern, margin
        return "fist", pattern, margin
    # Mixed extended/bent: name by the extended set's nearest family.
    if "index" in fingers and len(fingers) == 2:
        return "v", pattern, margin
    return "5", pattern, margin


def location_from_wrist(wrist, anchors, shoulder_w, other_wrist=None,
                        other_active=False):
    """anchors: {name: (x,y)} median pose landmarks. Returns
    (major, minor, minor_dist_in_shoulder_widths). Major/minor use
    ASL-LEX vocabulary (Head|Body|Hand|Neutral; Forehead|Eye|...).
    """
    def d(name):
        return dist(wrist, anchors[name]) / shoulder_w if name in anchors else 9e9

    head_x = anchors.get("nose", (wrist[0], 0))[0]
    shoulder_y = median([anchors[n][1] for n in ("shoulder_l", "shoulder_r")
                         if n in anchors]) or 1.0
    hip_y = median([anchors[n][1] for n in ("hip_l", "hip_r")
                    if n in anchors]) or 1.0
    mouth = None
    if "mouth_l" in anchors and "mouth_r" in anchors:
        mouth = ((anchors["mouth_l"][0] + anchors["mouth_r"][0]) / 2,
                 (anchors["mouth_l"][1] + anchors["mouth_r"][1]) / 2)
    minor_candidates = []
    if "nose" in anchors:
        nose = anchors["nose"]
        minor_candidates += [
            ("Forehead", dist(wrist, (nose[0], nose[1] - 0.35 * shoulder_w))),
            ("CheekNose", dist(wrist, nose)),
            ("HeadTop", dist(wrist, (nose[0], nose[1] - 0.9 * shoulder_w))),
        ]
    if mouth:
        minor_candidates += [
            ("Mouth", dist(wrist, mouth)),
            ("Chin", dist(wrist, (mouth[0], mouth[1] + 0.22 * shoulder_w))),
            ("UnderChin", dist(wrist, (mouth[0], mouth[1] + 0.4 * shoulder_w))),
        ]
    for name, label in (("eye_l", "Eye"), ("eye_r", "Eye"),
                        ("ear_l", "CheekNose"), ("ear_r", "CheekNose"),
                        ("shoulder_l", "Shoulder"), ("shoulder_r", "Shoulder"),
                        ("hip_l", "Hips"), ("hip_r", "Hips")):
        if name in anchors:
            minor_candidates.append((label, dist(wrist, anchors[name])))
    if "shoulder_l" in anchors and "shoulder_r" in anchors:
        chest = ((anchors["shoulder_l"][0] + anchors["shoulder_r"][0]) / 2,
                 shoulder_y + 0.35 * shoulder_w)
        minor_candidates.append(("TorsoTop", dist(wrist, chest)))
        minor_candidates.append(("Neck", dist(
            wrist, (chest[0], shoulder_y - 0.05 * shoulder_w))))
        mid = (chest[0], (shoulder_y + hip_y) / 2)
        minor_candidates.append(("TorsoMid", dist(wrist, mid)))
    minor, minor_d = None, None
    if minor_candidates:
        label, dd = min(minor_candidates, key=lambda kv: kv[1])
        minor_d = dd / shoulder_w
        if minor_d < 0.6:
            minor = label
    # Major: on the other hand beats geography; then head zone,
    # then torso box, else neutral space.
    if other_active and other_wrist is not None and \
            dist(wrist, other_wrist) / shoulder_w < 0.85:
        return "Hand", (minor or "Palm"), minor_d
    if wrist[1] < shoulder_y - 0.1 * shoulder_w and \
            abs(wrist[0] - head_x) < 1.3 * shoulder_w:
        return "Head", (minor or "HeadAway"), minor_d
    if shoulder_y - 0.1 * shoulder_w <= wrist[1] <= hip_y and \
            abs(wrist[0] - head_x) < 1.1 * shoulder_w and \
            minor in ("TorsoTop", "TorsoMid", "Neck", "Shoulder",
                      "Chin", "UnderChin", "Hips"):
        return "Body", minor, minor_d
    return "Neutral", (minor or "Neutral"), minor_d


def movement_from_trajectory(points):
    """points: [(t,x,y)] dominant wrist. Returns (direction,
    magnitude_frame_units, path_length, repeated). Direction is in
    image coordinates (left = signer's right in a frontal video)."""
    if len(points) < 3:
        return None, 0.0, 0.0, False
    pts = [(x, y) for _, x, y in points]
    path = sum(dist(pts[i], pts[i + 1]) for i in range(len(pts) - 1))
    q = max(1, len(pts) // 4)
    start = (median([p[0] for p in pts[:q]]), median([p[1] for p in pts[:q]]))
    end = (median([p[0] for p in pts[-q:]]), median([p[1] for p in pts[-q:]]))
    dx, dy = end[0] - start[0], end[1] - start[1]
    mag = math.hypot(dx, dy)
    if mag < 0.04:
        direction = "hold"
    elif abs(dx) > abs(dy):
        direction = "image_right" if dx > 0 else "image_left"
    else:
        direction = "down" if dy > 0 else "up"
    # Repetition: sign reversals along the principal axis.
    axis = 0 if abs(dx) >= abs(dy) else 1
    if path > 0.25 and mag < 0.04:
        # Big path, no net travel: oscillation on the larger axis.
        spread_x = max(p[0] for p in pts) - min(p[0] for p in pts)
        spread_y = max(p[1] for p in pts) - min(p[1] for p in pts)
        axis = 0 if spread_x >= spread_y else 1
    vals = [p[axis] for p in pts]
    reversals = 0
    last_sign = 0
    for i in range(1, len(vals)):
        step = vals[i] - vals[i - 1]
        if abs(step) < 0.01:
            continue
        sign = 1 if step > 0 else -1
        if last_sign and sign != last_sign:
            reversals += 1
        last_sign = sign
    repeated = reversals >= 3 and path > 0.3
    return direction, round(mag, 4), round(path, 4), repeated


def aggregate_segment(seg, frames):
    """frames: [{t, hands:{label:[[x,y,z]*21]}, pose:[[x,y,z,v]*33]|None}]
    within the segment. Pure function of landmarks -- self-tested."""
    n = len(frames)
    hand_frames = [f for f in frames if f["hands"]]
    pose_frames = [f for f in frames if f["pose"]]
    out = {
        "index": seg["index"], "start": seg["start"], "end": seg["end"],
        "frames": n,
        "hand_frames": len(hand_frames), "pose_frames": len(pose_frames),
        "hand_detection_rate": round(len(hand_frames) / n, 3) if n else 0,
        "pose_detection_rate": round(len(pose_frames) / n, 3) if n else 0,
        "dominant_hand": None, "observed": None,
        "keypoints": frames,
    }
    if not hand_frames:
        return out
    # Per-hand collection.
    by_hand = {}
    for f in hand_frames:
        for label, lm in f["hands"].items():
            by_hand.setdefault(label, []).append((f["t"], lm))
    stats = {}
    for label, rows in by_hand.items():
        traj = [(t, lm[0][0], lm[0][1]) for t, lm in rows]
        _, mag, path, _ = movement_from_trajectory(traj)
        stats[label] = {"rows": rows, "traj": traj, "path": path,
                        "median_wrist": (median([r[1][0][0] for r in rows]),
                                         median([r[1][0][1] for r in rows]))}
    dominant = max(stats, key=lambda l: len(stats[l]["rows"]) *
                   (0.5 + min(stats[l]["path"], 1.5)))
    out["dominant_hand"] = dominant
    rows = stats[dominant]["rows"]
    other = next((l for l in stats if l != dominant), None)

    straight = {}
    for name, *_ in FINGERS:
        straight[name] = round(median(
            [finger_straightness(lm, name) for _, lm in rows]), 3)
    thumb_tip = median([dist(lm[4], lm[5]) / hand_size(lm) for _, lm in rows])
    pinch = {}
    for name in ("index", "middle", "ring", "pinky"):
        tip = FINGER_JOINTS[name][-1]
        pinch[name] = round(median(
            [dist(lm[4], lm[tip]) / hand_size(lm) for _, lm in rows]), 3)
    family, pattern, margin = classify_handshape(straight, thumb_tip, pinch)
    det = out["hand_detection_rate"]
    hs_conf = round(min(0.95, det * (0.55 + min(margin * 3, 0.45))), 3)

    # Pose anchors (median over pose frames).
    anchors, shoulder_w = {}, None
    if pose_frames:
        for name, idx in POSE.items():
            anchors[name] = (median([f["pose"][idx][0] for f in pose_frames]),
                             median([f["pose"][idx][1] for f in pose_frames]))
        if "shoulder_l" in anchors and "shoulder_r" in anchors:
            shoulder_w = dist(anchors["shoulder_l"], anchors["shoulder_r"]) or None
    wrist = stats[dominant]["median_wrist"]
    major = minor = None
    minor_d = None
    if anchors and shoulder_w:
        other_wrist = stats[other]["median_wrist"] if other else None
        other_active = bool(other) and len(stats[other]["rows"]) >= 0.25 * n
        major, minor, minor_d = location_from_wrist(
            wrist, anchors, shoulder_w, other_wrist, other_active)

    # Two-handed: other hand present, raised above hips or moving.
    two = None
    if other and anchors:
        hip_y = median([anchors[k][1] for k in ("hip_l", "hip_r") if k in anchors])
        o = stats[other]
        raised = hip_y is not None and o["median_wrist"][1] < hip_y
        if len(o["rows"]) >= 0.25 * n and (raised or o["path"] > 0.2):
            two = True
        elif len(o["rows"]) < 0.1 * n or (not raised and o["path"] <= 0.2):
            two = False
    elif det >= 0.4:
        two = False

    # Contact: dominant fingertips/wrist near face/torso/other hand,
    # per frame, in shoulder-width units.
    contact = None
    contact_frac = None
    if anchors and shoulder_w:
        hits = total = 0
        for f in hand_frames:
            if dominant not in f["hands"] or not f["pose"]:
                continue
            total += 1
            lm = f["hands"][dominant]
            tips = [tuple(lm[i][:2]) for i in (0, 4, 8, 12, 16, 20)]
            targets = [tuple(f["pose"][POSE[k]][:2]) for k in
                       ("nose", "mouth_l", "shoulder_l", "shoulder_r",
                        "hip_l", "hip_r", "elbow_l", "elbow_r")]
            if other and other in f["hands"]:
                targets.append(tuple(f["hands"][other][9][:2]))
            if min(dist(t, g) for t in tips for g in targets) / shoulder_w < 0.5:
                hits += 1
        if total:
            contact_frac = round(hits / total, 3)
            if contact_frac >= 0.2:
                contact = True
            elif contact_frac < 0.05 and total >= 5:
                contact = False

    direction, mag, path, repeated = movement_from_trajectory(
        stats[dominant]["traj"])
    out["observed"] = {
        "handshape_family": family,
        "handshape_pattern": pattern,  # thumb..pinky E/B/F
        "selected_fingers": [name for name, *_ in FINGERS
                             if pattern[[n for n, *_ in FINGERS].index(name)] == "E"],
        "finger_straightness": straight,
        "pinch_distances": pinch,
        "handshape_confidence": hs_conf,
        "major_location": major,
        "minor_location": minor,
        "minor_distance_sw": round(minor_d, 3) if minor_d is not None else None,
        "two_handed": two,
        "contact": contact,
        "contact_fraction": contact_frac,
        "movement_direction": direction,
        "movement_magnitude": mag,
        "wrist_path": path,
        "repeated": repeated,
        "wrist_median": [round(wrist[0], 4), round(wrist[1], 4)],
        "confidence": round(min(hs_conf, det), 3),
    }
    return out


def probe(video):
    out = subprocess.check_output(
        ["ffprobe", "-v", "error", "-select_streams", "v:0",
         "-show_entries", "stream=width,height:format=duration",
         "-of", "json", video], text=True)
    data = json.loads(out)
    s = data["streams"][0]
    return float(data["format"]["duration"]), s["width"], s["height"]


def sample_frames(video, fps, width):
    dur, w, h = probe(video)
    W = min(width, w)
    H = max(2, int(h * W / w) // 2 * 2)
    raw = subprocess.check_output(
        ["ffmpeg", "-v", "error", "-i", video,
         "-vf", f"fps={fps},scale={W}:{H}",
         "-f", "rawvideo", "-pix_fmt", "rgb24", "-"])
    import numpy as np
    frames = np.frombuffer(raw, dtype=np.uint8)
    frames = frames[:len(frames) // (W * H * 3) * (W * H * 3)]
    return dur, w, h, frames.reshape(-1, H, W, 3)


def run(video, segments, fps, width):
    try:
        import mediapipe as mp
    except ImportError:
        raise SystemExit(
            "signread-pose: mediapipe not installed in this Python. "
            "Optional pose layer setup:\n"
            "  python3 -m venv ~/.cache/signscore/pose-venv\n"
            "  ~/.cache/signscore/pose-venv/bin/pip install "
            "\"mediapipe==0.10.21\" \"protobuf>=4.25.3,<5\"\n"
            "then pass --pose-python=~/.cache/signscore/pose-venv/bin/python "
            "to akvarelo signread (it also finds that venv automatically). "
            "signread without --pose needs none of this.")
    t0 = time.time()
    dur, w, h, frames = sample_frames(video, fps, width)
    per_frame = []
    # Hands in static-image mode at low detection threshold:
    # measured on SignDict sample, tracking mode at 0.3 found hands
    # in 115/377 frames, static at 0.1 in 135/377 (fast hands blur
    # and tracking loses them); confidence gating downstream
    # (detection rate, pattern margin) carries the false-positive
    # risk honestly instead of the detector threshold hiding it.
    with mp.solutions.hands.Hands(
            static_image_mode=True, max_num_hands=2,
            min_detection_confidence=0.1) as hands, \
            mp.solutions.pose.Pose(
            static_image_mode=False, model_complexity=1,
            min_detection_confidence=0.3) as pose:
        for i, fr in enumerate(frames):
            fr = fr.copy()
            hr = hands.process(fr)
            pr = pose.process(fr)
            hands_out = {}
            if hr.multi_hand_landmarks:
                for lm, handed in zip(hr.multi_hand_landmarks,
                                      hr.multi_handedness):
                    label = handed.classification[0].label
                    hands_out[label] = [[round(p.x, 4), round(p.y, 4),
                                         round(p.z, 4)]
                                        for p in lm.landmark]
            pose_out = None
            if pr.pose_landmarks:
                pose_out = [[round(p.x, 4), round(p.y, 4), round(p.z, 4),
                             round(p.visibility, 3)]
                            for p in pr.pose_landmarks.landmark]
            per_frame.append({"t": round(i / fps, 3), "hands": hands_out,
                              "pose": pose_out})
    segs = []
    for seg in segments:
        rows = [f for f in per_frame if seg["start"] <= f["t"] < seg["end"]]
        if not rows and per_frame:  # segment past last sample: nearest
            rows = [min(per_frame, key=lambda f: abs(f["t"] - seg["start"]))]
        segs.append(aggregate_segment(seg, rows))
    return {
        "tool": "signread-pose",
        "backend": {"name": "mediapipe", "version": mp.__version__,
                    "licence": "Apache-2.0",
                    "models": "solutions Hands (21/hand) + Pose (33), "
                              "bundled in wheel"},
        "video": {"duration": dur, "width": w, "height": h},
        "fps": fps, "frames": len(per_frame),
        "runtime_s": round(time.time() - t0, 2),
        "segments": segs,
    }


def _hand(finger_states):
    """Synthetic hand: finger_states {name: straight|bent|folded}.
    Joints laid out along +y from MCPs on a row; folded curls back."""
    lm = [[0.5, 0.8, 0.0]] * 21
    lm = [list(p) for p in lm]
    bases = {"thumb": (0.30, 0.72), "index": (0.44, 0.55),
             "middle": (0.5, 0.53), "ring": (0.56, 0.55),
             "pinky": (0.62, 0.58)}
    for name, joints in FINGER_JOINTS.items():
        bx, by = bases[name]
        state = finger_states.get(name, "folded")
        for k, idx in enumerate(joints):
            if state == "straight":
                dx = -0.04 * k if name == "thumb" else 0.0
                lm[idx] = [bx + dx, by - 0.07 * k, 0.0]
            elif state == "bent":
                lm[idx] = [bx, by + (0, -0.06, -0.09, -0.08)[k], 0.0]
            else:
                lm[idx] = [bx, by + (0, -0.05, -0.03, 0.02)[k], 0.0]
    return lm


def self_test():
    # Handshape families from synthetic landmark geometry.
    cases = [
        ({n: "straight" for n in FINGER_JOINTS}, "5"),
        ({"index": "straight"}, "1"),
        ({"index": "straight", "middle": "straight"}, "v"),
        ({"thumb": "straight", "index": "straight"}, "l"),
        ({"thumb": "straight", "pinky": "straight"}, "y"),
        ({}, "fist"),
        ({"index": "bent", "middle": "bent", "ring": "bent",
          "pinky": "bent"}, "c"),
    ]
    for states, want in cases:
        hand = _hand(states)
        straight = {n: finger_straightness(hand, n) for n in FINGER_JOINTS}
        thumb_tip = dist(hand[4], hand[5]) / hand_size(hand)
        pinch = {n: dist(hand[4], hand[FINGER_JOINTS[n][-1]]) / hand_size(hand)
                 for n in ("index", "middle", "ring", "pinky")}
        family, pattern, _ = classify_handshape(straight, thumb_tip, pinch)
        assert family == want, (states, family, pattern, straight)
    # Location: wrist at chin vs neutral space vs on other hand.
    anchors = {"nose": (0.5, 0.25), "mouth_l": (0.48, 0.32),
               "mouth_r": (0.52, 0.32), "shoulder_l": (0.35, 0.42),
               "shoulder_r": (0.65, 0.42), "hip_l": (0.4, 0.75),
               "hip_r": (0.6, 0.75)}
    major, minor, _ = location_from_wrist((0.5, 0.38), anchors, 0.3)
    assert (major, minor) == ("Head", "Chin"), (major, minor)
    major, minor, _ = location_from_wrist((0.85, 0.55), anchors, 0.3)
    assert major == "Neutral", (major, minor)
    major, _, _ = location_from_wrist((0.5, 0.55), anchors, 0.3,
                                      other_wrist=(0.52, 0.57),
                                      other_active=True)
    assert major == "Hand", major
    # Movement: down-stroke, hold, oscillation.
    down = [(i / 10, 0.5, 0.3 + 0.04 * i) for i in range(8)]
    assert movement_from_trajectory(down)[0] == "down"
    hold = [(i / 10, 0.5, 0.5) for i in range(8)]
    d, mag, _, rep = movement_from_trajectory(hold)
    assert d == "hold" and not rep
    osc = [(i / 10, 0.5 + (0.12 if i % 2 else -0.12), 0.5) for i in range(10)]
    assert movement_from_trajectory(osc)[3] is True
    # Aggregate: no hands -> observed null, never invented.
    seg = aggregate_segment({"index": 1, "start": 0, "end": 1},
                            [{"t": 0.0, "hands": {}, "pose": None}])
    assert seg["observed"] is None and seg["hand_detection_rate"] == 0
    print("self-test ok")
    return 0


def main(argv):
    if "--self-test" in argv:
        return self_test()
    fps, width, pos = 10.0, 640, []
    for a in argv:
        if a.startswith("--fps="):
            fps = float(a[6:])
        elif a.startswith("--width="):
            width = int(a[8:])
        else:
            pos.append(a)
    if len(pos) != 3:
        raise SystemExit(__doc__)
    video, seg_path, out_path = pos
    segments = json.loads(pathlib.Path(seg_path).read_text(encoding="utf-8"))
    result = run(video, segments, fps, width)
    pathlib.Path(out_path).write_text(
        json.dumps(result, ensure_ascii=False, indent=1), encoding="utf-8")
    for s in result["segments"]:
        obs = s["observed"] or {}
        print(f"S{s['index']:02d} hands {s['hand_frames']}/{s['frames']} "
              f"pose {s['pose_frames']}/{s['frames']} "
              f"family={obs.get('handshape_family')} "
              f"major={obs.get('major_location')} "
              f"minor={obs.get('minor_location')} "
              f"two={obs.get('two_handed')} contact={obs.get('contact')} "
              f"dir={obs.get('movement_direction')}")
    print(f"signread-pose: {result['frames']} frames in "
          f"{result['runtime_s']}s (mediapipe {result['backend']['version']})")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
