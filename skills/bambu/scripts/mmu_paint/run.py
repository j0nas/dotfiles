"""Paint driver for the 4-finger hand example: paints object_1 (hand) and object_2 (thumb),
writes paint_<VARIANT>.pkl (hex strings per triangle) and leaves_<VARIANT>.npz (for previews)."""
import sys, time, pickle
import numpy as np, meshlib as M
from painter import Painter, to_hex, decode
from design import HandDesign, ThumbDesign

PAL = {0: (0.93,0.93,0.91), 1: (0.93,0.93,0.91), 2: (0.17,0.17,0.19), 3: (1.0,0.38,0.08), 4: (0.05,0.85,0.92), 5: (1.0,0.80,0.05)}

def paint_mesh(V, F, design, varies=None, min_edge=0.3):
    P = Painter(design.color, force_edge=2.0, min_edge=min_edge, varies=varies)
    strings = [""]*len(F)
    lv, lf, lc = [], [], []
    nsplit = 0
    for t in range(len(F)):
        ctx, patterned = design.classify(t)
        p = V[F[t]]
        nib, leaves = P.paint(p, ctx, patterned)
        if len(leaves) > 1: nsplit += 1
        s = to_hex(nib)
        if not (len(leaves) == 1 and leaves[0][1] == 0):
            strings[t] = s
        for q, st in leaves:
            base = len(lv)*3
            lv.append(q); lc.append(st)
    LV = np.concatenate(lv).reshape(-1,3)
    LF = np.arange(len(LV)).reshape(-1,3)
    return strings, LV, LF, np.array(lc), nsplit

if __name__ == "__main__":
    t0 = time.time()
    V, F = M.load("object_1"); lab = np.load("object_1_lab.npy")
    hd = HandDesign(V, F, lab)
    hs, LV, LF, LC, ns = paint_mesh(V, F, hd)
    print("hand: painted", sum(1 for s in hs if s), "split", ns, "leaves", len(LC), "chars", sum(len(s) for s in hs), f"{time.time()-t0:.1f}s")
    V2, F2 = M.load("object_2")
    td = ThumbDesign(V2, F2)
    ts, TV, TF, TC, ns2 = paint_mesh(V2, F2, td, varies=td.varies, min_edge=0.5)
    print("thumb: painted", sum(1 for s in ts if s), "split", ns2, "leaves", len(TC))
    # self-check: decode all
    for s in hs + ts:
        if s: decode(s)
    import os
    tag = os.environ.get("VARIANT", "full")
    pickle.dump(dict(hand=hs, thumb=ts), open(f"paint_{tag}.pkl","wb"))
    np.savez(f"leaves_{tag}.npz", LV=LV, LC=LC, TV=TV, TC=TC)
    print("state areas hand:", {int(k): round(float(v),0) for k,v in zip(*np.unique(LC, return_counts=True))})
