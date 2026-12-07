"""Paint the hand on a mesh cut along the cuff rows (cutmesh.py). Cuff triangles each lie in one
row, so they get one colour from their centroid. -> paint_knit_cut.pkl (with the cut mesh)."""
import pickle, time
import numpy as np, meshlib as M
from run import paint_mesh
from painter import decode
import knit
from knit import KnitHand, cuff_pattern, GREEN, Y_WRIST, Y_RING, SY
from cutmesh import cut_planes

t0 = time.time()
V0, F0 = M.load("object_1")
lab0 = np.load("object_1_lab.npy")
planes = [Y_WRIST - k * SY for k in range(int((Y_WRIST - Y_RING) / SY) + 1)] + [Y_RING]
V, F, par = cut_planes(V0, F0, lab0 == 0, 1, planes)
lab = lab0[par]
print("cut mesh", len(F0), "->", len(F), "faces")


class CutHand(KnitHand):
    def classify(self, t):
        if self.region[t] == "cuff":
            y = self.c[t, 1]
            col = GREEN if y < Y_RING else int(cuff_pattern(np.array([y]))[0])
            return ("const", col), False
        return super().classify(t)


d = CutHand(V, F, lab)
s, LV, LF, LC, ns = paint_mesh(V, F, d)
np.savez("leaves_knitcut_R.npz", LV=LV, LC=LC)
for x in s:
    if x:
        decode(x)
old = pickle.load(open("paint_knit.pkl", "rb"))
pickle.dump(dict(hand=s, thumb=old["thumb"], hand_V=V, hand_F=F), open("paint_knit_cut.pkl", "wb"))
print("hand chars", sum(map(len, s)), "leaves", len(LC), f"{time.time()-t0:.0f}s")
