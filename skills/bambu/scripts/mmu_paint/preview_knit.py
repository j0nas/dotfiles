import sys, numpy as np, meshlib as M
from PIL import Image, ImageOps
from knit import COLORS
tag = sys.argv[1] if len(sys.argv) > 1 else "knit"
def hexrgb(h): return tuple(int(h[i:i+2], 16)/255 for i in (1, 3, 5))
pal = np.array([hexrgb(COLORS[0])] + [hexrgb(c) for c in COLORS])
d = np.load(f"leaves_{tag}_R.npz"); LV, LC = d["LV"], d["LC"]; LF = np.arange(len(LV)).reshape(-1, 3)
c = pal[LC]; S = 700
v = {}
v["persp"] = M.render(LV, LF, c, yaw=-30, pitch=-55, size=S, center=np.array([0, 15, 0.]), extent=80)
v["back"] = M.render(LV, LF, c, yaw=0, pitch=0, size=S, center=np.array([0, 0, 0.]), extent=108)
v["palm"] = M.render(LV, LF, c, yaw=180, pitch=-125, size=S, center=np.array([0, 15, 0.]), extent=80)
v["backzoom"] = M.render(LV, LF, c, yaw=0, pitch=0, size=S, center=np.array([-2, 15, 0.]), extent=42)
v["side"] = M.render(LV, LF, c, yaw=60, pitch=-75, size=S, center=np.array([5, 10, 0.]), extent=55)
v["bottom"] = M.render(LV, LF, c, yaw=0, pitch=180, size=S, center=np.array([0, 0, 0.]), extent=108)
v["fingers"] = M.render(LV, LF, c, yaw=-20, pitch=-50, size=S, center=np.array([2, 72, 0.]), extent=38)
v["cuff"] = M.render(LV, LF, c, yaw=25, pitch=-55, size=S, center=np.array([2, -55, -4.]), extent=50)
t = np.load(f"leaves_{tag}_T.npz"); TV, TC = t["LV"], t["LC"]
W = TV.copy(); W[:, 2] = 26.8 - TV[:, 2]; TF = np.arange(len(TV)).reshape(-1, 3)[:, [0, 2, 1]]
for k, yaw in [("thumbA", 0), ("thumbB", 120), ("thumbC", 240)]:
    v[k] = M.render(W, TF, pal[TC], yaw=yaw, pitch=-80, size=S, center=np.array([0, 0, 33]), extent=24)
v["grey"] = ImageOps.grayscale(v["persp"]).convert("RGB")
order = sys.argv[2].split(",") if len(sys.argv) > 2 else list(v)
M.grid([v[k] for k in order], 3).save(f"sheet_{tag}.png")
for k in order: v[k].save(f"v_{tag}_{k}.png")
print("ok")
