"""Bambu Studio MMU paint writer.

Encodes per-triangle paint (TriangleSelector bitstream, 3MF attribute paint_color) with
recursive 4-way (3-side) splits where a pattern changes inside a triangle.
Split layout (BambuStudio TriangleSelector::perform_split, case 3):
  c0=(v0,m01,m20) c1=(m01,v1,m12) c2=(m12,v2,m20) c3=(m01,m12,m20); serialized c3..c0.
"""
import numpy as np
import numba
from scipy import ndimage

HEX = "0123456789ABCDEF"


def leaf_nibbles(state):
    if state < 3:
        return [state << 2]
    n = state - 3
    out = [0b1100]
    while n >= 15:
        out.append(15)
        n -= 15
    out.append(n)
    return out


# barycentric sample pattern (order-4 grid, 15 points)
_B = []
for i in range(5):
    for j in range(5 - i):
        k = 4 - i - j
        _B.append((i / 4, j / 4, k / 4))
_B = np.array(_B)


class Painter:
    def __init__(self, colorfn, force_edge=2.0, min_edge=0.3, varies=None):
        """colorfn(points (N,3), ctx) -> int states; ctx is whatever classify() returned.
        force_edge: patterned triangles are split at least until max edge < force_edge."""
        self.colorfn = colorfn
        self.force_edge = force_edge
        self.min_edge = min_edge
        self.varies = varies

    def paint(self, p, ctx, patterned):
        nibbles = []
        leaves = []
        self._rec(p, ctx, patterned, nibbles, leaves)
        return nibbles, leaves

    def _rec(self, p, ctx, patterned, nib, leaves):
        e = max(np.linalg.norm(p[0] - p[1]), np.linalg.norm(p[1] - p[2]), np.linalg.norm(p[2] - p[0]))
        pts = _B @ p
        st = self.colorfn(pts, ctx)
        uniform = (st == st[0]).all()
        if uniform and self.varies is not None and self.varies(p, ctx):
            uniform = False
        must = patterned and e > self.force_edge
        if (uniform and not must) or e <= self.min_edge:
            s = int(st[0]) if uniform else int(np.bincount(st).argmax())
            nib.extend(leaf_nibbles(s))
            leaves.append((p, s))
            return
        v0, v1, v2 = p
        m01, m12, m20 = (v0 + v1) / 2, (v1 + v2) / 2, (v2 + v0) / 2
        kids = [np.array([v0, m01, m20]), np.array([m01, v1, m12]), np.array([m12, v2, m20]), np.array([m01, m12, m20])]
        sub_n = []
        sub_l = []
        child_states = []
        for c in reversed(kids):  # serialization order c3, c2, c1, c0
            cn, cl = [], []
            self._rec(c, ctx, patterned, cn, cl)
            sub_n.append(cn)
            sub_l.append(cl)
            child_states.append(cl[0][1] if len(cl) == 1 else None)
        # collapse if all four children are identical leaves
        if all(s is not None for s in child_states) and len(set(child_states)) == 1:
            s = child_states[0]
            nib.extend(leaf_nibbles(s))
            leaves.append((p, s))
            return
        nib.append(3)  # split_sides=3, special_side=0
        for cn in sub_n:
            nib.extend(cn)
        for cl in sub_l:
            leaves.extend(cl)


def to_hex(nibbles):
    return "".join(HEX[n] for n in reversed(nibbles))


def decode(hexstr):
    """Decode a paint string back to a nested structure (for self-checks)."""
    nibs = [int(c, 16) for c in reversed(hexstr)]
    pos = [0]

    def rd():
        n = nibs[pos[0]]
        pos[0] += 1
        return n

    def node():
        code = rd()
        ss = code & 3
        if ss == 0:
            if code & 0b1100 == 0b1100:
                n = rd()
                num = 0
                while n == 15:
                    num += 1
                    n = rd()
                return n + 15 * num + 3
            return code >> 2
        ch = [node() for _ in range(ss + 1)]  # c3..c0
        return list(reversed(ch))

    r = node()
    assert pos[0] == len(nibs), (pos[0], len(nibs))
    return r


def remap_states(hexstr, mapping):
    """Rewrite the leaf states of a paint string ({old: new}, unlisted states kept), leaving
    the split structure untouched. Repairs paint after a filament reorder or a Studio sync."""
    nibs = [int(c, 16) for c in reversed(hexstr)]
    out, i = [], 0

    def node():
        nonlocal i
        code = nibs[i]
        i += 1
        if code & 3:
            out.append(code)
            for _ in range((code & 3) + 1):
                node()
            return
        if code & 0b1100 == 0b1100:
            n, num = nibs[i], 0
            i += 1
            while n == 15:
                num += 1
                n = nibs[i]
                i += 1
            st = n + 15 * num + 3
        else:
            st = code >> 2
        out.extend(leaf_nibbles(mapping.get(st, st)))

    node()
    assert i == len(nibs)
    return to_hex(out)


# ---------- 2D masks + distance fields for flat faces ----------

@numba.njit(cache=True)
def _raster_mask(P, F, W, H, mask):
    for t in range(F.shape[0]):
        x0, y0 = P[F[t, 0], 0], P[F[t, 0], 1]
        x1, y1 = P[F[t, 1], 0], P[F[t, 1], 1]
        x2, y2 = P[F[t, 2], 0], P[F[t, 2], 1]
        minx = max(int(np.floor(min(x0, x1, x2))), 0)
        maxx = min(int(np.ceil(max(x0, x1, x2))), W - 1)
        miny = max(int(np.floor(min(y0, y1, y2))), 0)
        maxy = min(int(np.ceil(max(y0, y1, y2))), H - 1)
        den = (y1 - y2) * (x0 - x2) + (x2 - x1) * (y0 - y2)
        if abs(den) < 1e-12:
            continue
        for y in range(miny, maxy + 1):
            for x in range(minx, maxx + 1):
                px = x + 0.5
                py = y + 0.5
                w0 = ((y1 - y2) * (px - x2) + (x2 - x1) * (py - y2)) / den
                w1 = ((y2 - y0) * (px - x2) + (x0 - x2) * (py - y2)) / den
                w2 = 1.0 - w0 - w1
                if w0 >= -1e-9 and w1 >= -1e-9 and w2 >= -1e-9:
                    mask[y, x] = True


class FaceField:
    """Rasterized flat-face region with inside-distance lookup (mm)."""

    def __init__(self, V, F, faces, res=0.1, pad=2.0):
        tri = F[faces]
        used = np.unique(tri)
        lo = V[used, :2].min(0) - pad
        hi = V[used, :2].max(0) + pad
        self.lo, self.res = lo, res
        W, H = (np.ceil((hi - lo) / res)).astype(int) + 1
        P = (V[:, :2] - lo) / res
        mask = np.zeros((H, W), np.bool_)
        _raster_mask(P, tri.astype(np.int64), W, H, mask)
        self.mask = mask
        self.D = ndimage.distance_transform_edt(mask) * res
        self.W, self.H = W, H

    def dist(self, xy):
        ij = np.floor((xy - self.lo) / self.res).astype(int)
        i = np.clip(ij[:, 0], 0, self.W - 1)
        j = np.clip(ij[:, 1], 0, self.H - 1)
        return self.D[j, i]


def paint_mesh(V, F, design, varies=None, force_edge=2.0, min_edge=0.3):
    """Paint every triangle. design.classify(t) -> (ctx, patterned); design.color(points, ctx) ->
    states. Returns the paint_color strings (file order, "" = unpainted), and the leaf triangles
    with their states for previews (render LV with faces arange(len(LV)).reshape(-1, 3))."""
    P = Painter(design.color, force_edge=force_edge, min_edge=min_edge, varies=varies)
    strings = [""] * len(F)
    lv, lc = [], []
    for t in range(len(F)):
        ctx, patterned = design.classify(t)
        nib, leaves = P.paint(V[F[t]], ctx, patterned)
        if not (len(leaves) == 1 and leaves[0][1] == 0):
            strings[t] = to_hex(nib)
        for q, st in leaves:
            lv.append(q)
            lc.append(st)
    return strings, np.concatenate(lv).reshape(-1, 3), np.array(lc)
