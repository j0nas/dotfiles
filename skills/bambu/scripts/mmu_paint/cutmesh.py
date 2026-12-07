"""Re-triangulate a mesh along planes (axis = value) so colour boundaries that follow those
planes become mesh edges. The shape is unchanged; the painter then colours each triangle
whole instead of subdividing it, which keeps Bambu Studio's top/bottom paint projection fast."""
import numpy as np


def cut_planes(V, F, mask, axis, values, eps=0.05):
    """Split every face in `mask` that crosses a plane. Returns V, F, parent (original face index
    of each output face). Edges shared by two cut faces get one shared vertex, so the mesh stays
    conforming. Vertices within eps of a plane count as lying on it (no slivers)."""
    V = [tuple(v) for v in V]
    F = [tuple(f) for f in F]
    parent = list(range(len(F)))
    mask = list(mask)
    for val in values:
        Va = np.asarray(V)
        d = Va[:, axis] - val
        side = np.where(d > eps, 1, np.where(d < -eps, -1, 0))
        Fa = np.asarray(F)
        s = side[Fa]
        hit = np.where(np.asarray(mask) & (s.max(1) == 1) & (s.min(1) == -1))[0]
        cache = {}

        def split_vertex(a, b):
            key = (min(a, b), max(a, b))
            if key not in cache:
                pa, pb = Va[a], Va[b]
                t = (val - pa[axis]) / (pb[axis] - pa[axis])
                p = pa + t * (pb - pa)
                p[axis] = val
                cache[key] = len(V)
                V.append(tuple(p))
            return cache[key]

        for t in hit:
            f = F[t]
            poly = []  # (vertex, side) around the face, in winding order
            for k in range(3):
                a, b = f[k], f[(k + 1) % 3]
                poly.append((a, side[a]))
                if side[a] * side[b] == -1:
                    poly.append((split_vertex(a, b), 0))
            pieces = []
            for sgn in (1, -1):
                ring = [v for v, sd in poly if sd == sgn or sd == 0]
                for k in range(1, len(ring) - 1):
                    pieces.append((ring[0], ring[k], ring[k + 1]))
            F[t] = pieces[0]
            for p in pieces[1:]:
                F.append(p)
                parent.append(parent[t])
                mask.append(True)
    return np.asarray(V), np.asarray(F, dtype=np.int64), np.asarray(parent)


if __name__ == "__main__":
    # self-check on the hand: area preserved, no degenerate faces, mesh still closed
    import meshlib as M
    from knit import Y_WRIST, Y_RING, SY
    V, F = M.load("object_1")
    lab = np.load("object_1_lab.npy")
    planes = [Y_WRIST - k * SY for k in range(int((Y_WRIST - Y_RING) / SY) + 1)] + [Y_RING]
    V2, F2, par = cut_planes(V, F, lab == 0, 1, planes)
    _, a1 = M.normals(V, F)
    _, a2 = M.normals(V2, F2)
    print("faces", len(F), "->", len(F2), "verts", len(V), "->", len(V2))
    print("area", a1.sum(), a2.sum(), "min face area", a2.min())
    e = np.sort(np.concatenate([F2[:, [0, 1]], F2[:, [1, 2]], F2[:, [2, 0]]]), axis=1)
    _, cnt = np.unique(e, axis=0, return_counts=True)
    print("edges used other than twice:", int((cnt != 2).sum()))
