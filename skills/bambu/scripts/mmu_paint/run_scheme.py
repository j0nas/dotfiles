"""usage: run_scheme.py <scheme-key>  -> paint_<key>.pkl, leaves_<key>_{R,L,T}.npz"""
import sys, pickle, time
import numpy as np, meshlib as M
from run import paint_mesh
from scheme import SCHEMES, SchemeHand, SchemeThumb
key = sys.argv[1]; cfg = SCHEMES[key]; t0 = time.time()
V, F = M.load("object_1"); lab = np.load("object_1_lab.npy")
out = {}
for side in (["R", "L"] if cfg["stencil"] else ["R"]):
    d = SchemeHand(V, F, lab, cfg, side)
    s, LV, LF, LC, ns = paint_mesh(V, F, d)
    out["hand" if side == "R" else "hand_left"] = s
    np.savez(f"leaves_{key}_{side}.npz", LV=LV, LC=LC)
V2, F2 = M.load("object_2")
td = SchemeThumb(cfg)
ts, TV, TF, TC, _ = paint_mesh(V2, F2, td, varies=td.varies, min_edge=0.5)
out["thumb"] = ts
np.savez(f"leaves_{key}_T.npz", LV=TV, LC=TC)
pickle.dump(out, open(f"paint_{key}.pkl", "wb"))
print(key, "done", f"{time.time()-t0:.0f}s")
