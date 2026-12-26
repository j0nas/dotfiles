#!/usr/bin/env python3
"""Layer time, outer wall speed, fan and volume by height, from a sliced plate.

layer_times.py <plate.gcode | sliced.3mf> [--jump 1.3] [--object ID]

Prints a line where a run of similar layers starts, and marks with << the ones where layer time,
outer wall speed or volume changes by more than the factor, or the fan by 10 points: a band in the
gloss there, and the weakest layer to put a load on. Times are path length over feed rate, without
acceleration, so short layers really take longer; compare layers with each other, not with a clock.
--object limits the wall speed to one object (the "unique label id" in the G-code).
"""
import argparse
import io
import math
import re
import zipfile
from collections import defaultdict


def lines(path):
    if not path.endswith(".3mf"):
        return open(path)
    z = zipfile.ZipFile(path)
    names = [n for n in z.namelist() if n.endswith(".gcode")]
    if not names:
        raise SystemExit("no G-code in it: slice it first")
    return io.TextIOWrapper(z.open(names[0]))


def read(path, only):
    z = x = y = feed = 0.0
    obj, feature, height = None, "", 0.0
    time, volume = defaultdict(float), defaultdict(float)
    walls, fans, fan = defaultdict(list), {}, 0.0
    absolute_e, e0 = False, 0.0
    for line in lines(path):
        if line.startswith("; Z_HEIGHT:"):
            z = round(float(line[11:]), 3)
            fans[z] = fan
        elif line.startswith("; FEATURE:"):
            feature = line[10:].strip()
        elif line.startswith("; start printing object"):
            obj = re.search(r"id:?\s*(\d+)", line).group(1)
        elif line.startswith("; stop printing object"):
            obj = None
        elif line.startswith(("M82", "M83")):
            absolute_e = line.startswith("M82")
        elif line.startswith("G92") and "E" in line:
            e0 = float(re.search(r"E(-?[\d.]+)", line).group(1))
        elif line.startswith("M106"):
            # The part fan is the one without a P, or P1.
            s = re.search(r"S([\d.]+)", line)
            if s and re.search(r"P(\d+)", line + " P1").group(1) == "1":
                fan = fans[z] = float(s.group(1)) / 2.55
        elif line.startswith(("G0 ", "G1 ", "G2 ", "G3 ")):
            d = {w[0]: float(w[1:]) for w in line.split(";")[0].split()[1:] if len(w) > 1}
            feed = d.get("F", feed * 60) / 60
            nx, ny = d.get("X", x), d.get("Y", y)
            if line[1] in "23" and "I" in d:
                r = math.hypot(d["I"], d.get("J", 0))
                chord = math.hypot(nx - x, ny - y)
                length = 2 * r * math.asin(min(1, chord / (2 * r))) if r else chord
            else:
                length = math.hypot(nx - x, ny - y)
            x, y = nx, ny
            e = d.get("E", 0.0)
            if absolute_e and "E" in d:
                e, e0 = e - e0, e
            # Only what is printed: the prime line and the purging have no layer height yet.
            if z and feed and length:
                time[z] += length / feed
                if e > 0:
                    volume[z] += e * math.pi * 1.75**2 / 4
                    if feature == "Outer wall" and only in (None, obj):
                        walls[z].append((feed, length))
    out = []
    for z in sorted(time):
        if not volume[z]:
            continue
        w = walls[z]
        speed = sum(v * l for v, l in w) / sum(l for _, l in w) if w else 0.0
        out.append((z, time[z], speed, fans.get(z, 0.0), volume[z]))
    return out


def main():
    a = argparse.ArgumentParser()
    a.add_argument("file")
    a.add_argument("--jump", type=float, default=1.3)
    a.add_argument("--object")
    a = a.parse_args()
    rows = read(a.file, a.object)
    ratio = lambda p, q: max(p, q) / min(p, q) if min(p, q) > 0 else 1.0
    print(f"{'z mm':>7} {'time s':>7} {'wall mm/s':>9} {'fan %':>6} {'mm3':>7}")
    shown, last = None, None
    for r in rows:
        jump = last and (
            any(ratio(r[i], last[i]) > a.jump for i in (1, 2, 4)) or abs(r[3] - last[3]) > 10
        )
        drift = shown and (
            any(ratio(r[i], shown[i]) > a.jump for i in (1, 2, 4)) or abs(r[3] - shown[3]) > 10
        )
        if not shown or jump or drift or r is rows[-1]:
            print(f"{r[0]:7.2f} {r[1]:7.1f} {r[2]:9.0f} {r[3]:6.0f} {r[4]:7.1f}{'  <<' if jump else ''}")
            shown = r
        last = r


main()
