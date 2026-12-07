"""-> paint_knit.pkl, leaves_knit_{R,T}.npz"""
import sys, pickle, time
import numpy as np, meshlib as M
from run import paint_mesh
from painter import decode
from knit import KnitHand, KnitThumb
t0 = time.time()
V, F = M.load("object_1"); lab = np.load("object_1_lab.npy")
d = KnitHand(V, F, lab)
print("outline perimeter", round(d.outline.perim, 1), "stitches", d.outline.n, "width", round(d.outline.sw, 2))
print({r: int((d.region == r).sum()) for r in np.unique(d.region)})
s, LV, LF, LC, ns = paint_mesh(V, F, d)
np.savez("leaves_knit_R.npz", LV=LV, LC=LC)
V2, F2 = M.load("object_2")
td = KnitThumb(V2, F2)
ts, TV, TF, TC, _ = paint_mesh(V2, F2, td, min_edge=0.3)
np.savez("leaves_knit_T.npz", LV=TV, LC=TC)
for x in s + ts:
    if x: decode(x)
pickle.dump(dict(hand=s, thumb=ts), open("paint_knit.pkl", "wb"))
print("hand chars", sum(map(len, s)), "thumb chars", sum(map(len, ts)), f"{time.time()-t0:.0f}s")
