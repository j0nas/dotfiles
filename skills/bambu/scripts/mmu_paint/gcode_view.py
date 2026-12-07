import re, sys, numpy as np
from PIL import Image, ImageDraw
G = open(sys.argv[1]).read().split("\n")
PAL = {1:(237,237,232),2:(38,38,43),3:(255,90,20),4:(20,210,230),5:(255,200,20)}
# collect extrusion segments: (z, filament, x0,y0,x1,y1)
segs = []
z = 0; x = y = 0; fil = 1; e_rel = True; cur_fil = None
for ln in G:
    if ln.startswith("; Z_HEIGHT:"): z = float(ln.split(":")[1]); continue
    if ln.startswith("M620 S"):
        m = re.match(r"M620 S(\d+)A", ln)
        if m: cur_fil = int(m.group(1)) + 1
        continue
    if ln.startswith("; FEATURE:"):
        feat = ln.split(":")[1].strip(); continue
    if ln.startswith("G1 ") or ln.startswith("G0 ") or ln.startswith("G2") or ln.startswith("G3"):
        d = dict(re.findall(r"([XYZEF])([-\d.]+)", ln))
        nx, ny = float(d.get("X", x)), float(d.get("Y", y))
        if "E" in d and float(d["E"]) > 0 and ("X" in d or "Y" in d) and cur_fil:
            segs.append((z, cur_fil, x, y, nx, ny, feat))
        x, y = nx, ny
S = np.array([s[:6] for s in segs]); feats = [s[6] for s in segs]
print("segments", len(S))
np.save(sys.argv[2], S)
