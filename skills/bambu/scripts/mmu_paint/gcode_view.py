"""usage: gcode_view.py plate_1.gcode segs.npy
Extrusion segments of a Bambu G-code as rows (z, filament slot, x0, y0, x1, y1), prime tower left
out. The G-code is Metadata/plate_1.gcode inside a sliced 3MF."""
import re, sys
import numpy as np
segs = []
z = x = y = 0.0
fil = None
feat = ""
for ln in open(sys.argv[1]):
    if ln.startswith("; Z_HEIGHT:"):
        z = float(ln.split(":")[1])
    elif ln[:1] == "T" and " H-1" in ln:  # H2C filament switch: T<slot-1> H-1
        fil = int(ln[1:].split()[0]) + 1
    elif ln.startswith("M620 S"):          # AMS load (older printers switch only this way)
        m = re.match(r"M620 S(\d+)A", ln)
        if m:
            fil = int(m.group(1)) + 1
    elif ln.startswith("; FEATURE:"):
        feat = ln.split(":", 1)[1].strip()
    elif ln[:3] in ("G1 ", "G0 ", "G2 ", "G3 "):
        d = dict(re.findall(r"([XYZEF])([-\d.]+)", ln))
        nx, ny = float(d.get("X", x)), float(d.get("Y", y))
        if "E" in d and float(d["E"]) > 0 and ("X" in d or "Y" in d) and fil and "tower" not in feat.lower():
            segs.append((z, fil, x, y, nx, ny))
        x, y = nx, ny
S = np.array(segs)
print("segments", len(S), "layers", len(np.unique(S[:, 0])), "max z", S[:, 0].max())
np.save(sys.argv[2], S)
