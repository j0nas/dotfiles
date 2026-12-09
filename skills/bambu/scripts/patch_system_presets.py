#!/usr/bin/env python3
"""Write Jonas's filament defaults into Bambu Studio's own (system) presets for the H2C.

Studio's AMS sync maps a tray to a system preset by material type ("Generic PLA" ->
"Generic PLA @BBL H2C"), and it has no setting to prefer a user preset instead. So the
defaults go into the system presets themselves, in the copy Studio loads at start:
  ~/Library/Application Support/BambuStudio/system/BBL/filament/

  - High Flow max volumetric speed on the Generic H2C presets (the H2C only ever has
    0.6 High Flow hotends). Values are Bambu's own for the matching Bambu material on
    the H2C 0.6 nozzle (e.g. "Bambu PLA Basic @BBL H2C 0.6 nozzle": Standard 30, HF 40);
    Generic ships 12 mm3/s on every hotend, which more than halves print speed.
  - A 60 °C bed on every H2C PLA preset (all PEI plate types, initial and later layers),
    in place of Bambu's 55 °C. Cool Plate and Supertack stay as shipped.

Studio replaces this folder when Bambu ships a profile update (and when a newer app
copies its bundled profiles in), which reverts the edit. The LaunchAgent
com.jonas.bambu.presets runs this script whenever that folder changes (launchd
WatchPaths, no polling) and at login. Idempotent: a file is rewritten only when a value
differs, so its own writes settle after one extra run. Changes apply at Studio's next start.

Usage: patch_system_presets.py [--dry-run]
"""
import json
import os
import sys
import time
from pathlib import Path

ROOT = Path.home() / "Library/Application Support/BambuStudio/system/BBL/filament"

# filament_max_volumetric_speed per hotend variant: [Direct Drive Standard, High Flow];
# the E3D High Flow entry (third, unused on this printer) is left as shipped.
FLOW = {
    "Generic PLA @BBL H2C": ("30", "40"),       # Bambu PLA Basic/Matte @BBL H2C 0.6 nozzle
    "Generic PLA Silk @BBL H2C": ("12", "12"),  # Bambu PLA Silk @BBL H2C (12 on every hotend)
    "Generic PETG @BBL H2C": ("30", "35"),      # Bambu PETG HF @BBL H2C 0.6 nozzle
    "Generic ABS @BBL H2C": ("25", "30"),       # Bambu ABS @BBL H2C 0.6 nozzle
    "Generic ASA @BBL H2C": ("25", "30"),       # Bambu ASA @BBL H2C 0.6 nozzle
}
PLA_BED = "60"
BED_KEYS = [k + s for k in ("hot_plate_temp", "textured_plate_temp", "eng_plate_temp", "effect_plate_temp")
            for s in ("", "_initial_layer")]


def load(name, cache={}):
    if name not in cache:
        p = ROOT / f"{name}.json"
        cache[name] = json.loads(p.read_text()) if p.exists() else None
    return cache[name]


def resolve(name, key):
    d = load(name)
    while d is not None:
        if key in d:
            return d[key]
        d = load(d["inherits"]) if d.get("inherits") else None
    return None


def main(dry):
    if not ROOT.is_dir():
        print(f"{ROOT} not found (Bambu Studio not installed or not started yet); nothing to do")
        return
    time.sleep(3)  # launched by a folder change: let Studio finish writing the update
    changed = []
    for path in sorted(ROOT.glob("*@BBL H2C*.json")):
        name = path.stem
        d = json.loads(path.read_text())
        new = dict(d)
        if name in FLOW:
            cur = list(resolve(name, "filament_max_volumetric_speed") or [])
            want = list(cur)
            if len(want) >= 2:
                want[0], want[1] = FLOW[name]
            if want != cur:
                new["filament_max_volumetric_speed"] = want
        ftype = (resolve(name, "filament_type") or [""])[0]
        if ftype.startswith("PLA"):
            for k in BED_KEYS:
                cur = resolve(name, k)
                if cur is not None and cur != [PLA_BED] * len(cur):
                    new[k] = [PLA_BED] * len(cur)
        if new != d:
            changed.append(name)
            if not dry:
                tmp = path.with_suffix(".json.tmp")
                tmp.write_text(json.dumps(new, indent=4) + "\n")
                os.replace(tmp, path)
    stamp = time.strftime("%Y-%m-%d %H:%M:%S")
    if changed:
        print(f"{stamp} {'would patch' if dry else 'patched'} {len(changed)} presets: {', '.join(changed)}")
    else:
        print(f"{stamp} all presets already patched")


if __name__ == "__main__":
    main("--dry-run" in sys.argv[1:])
