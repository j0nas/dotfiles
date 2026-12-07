"""Paint design for the 4-finger mechanical hand.

Filament roles (state = filament slot):
  1 ARMOR  base armor (palm, segments)          -> put on the fixed left nozzle
  2 FRAME  dark mechanism (links, plates, knuckle housing, seams)
  3 HOT    fingertips, pull rings, thumb tip, core
  4 GLOW   chevrons / conduits / core ring / nail lights / thumb ring
  5 TRIM   plate rim, hazard stripes, segment armor inlays
"""
import os
import numpy as np
import meshlib as M

LEAN = os.environ.get("VARIANT") == "lean"
from painter import Painter, FaceField

ARMOR, FRAME, HOT, GLOW, TRIM = 1, 2, 3, 4, 5
BASE = 0  # unpainted -> object's filament (slot 1)

FINGER_X = [-17.6, 2.4, 22.4]
ROLE = {0: "palm"}
for c in (4, 5, 6):
    ROLE[c] = "seg_a"
for c in (1, 2, 3):
    ROLE[c] = "seg_b"
for c in (7, 8, 21):
    ROLE[c] = "tip"
for c in (9, 10, 11):
    ROLE[c] = "tendon"
for c in (12, 13, 14):
    ROLE[c] = "link"
for c in list(range(15, 21)) + [22, 23, 24]:
    ROLE[c] = "plate"
for c in range(25, 40):
    ROLE[c] = "tip"

Z_PALM_TOP, Z_SEG_TOP, Z_HANDLE_TOP, Z_BOTTOM = 8.28, 3.96, -3.28, -8.28


def seg_dist(P, a, b):
    a, b = np.asarray(a, float), np.asarray(b, float)
    ab = b - a
    t = np.clip(((P - a) @ ab) / (ab @ ab), 0, 1)
    return np.linalg.norm(P - (a + t[:, None] * ab), axis=1)


def hexr(P, c, flat_top=True):
    d = np.abs(P - np.asarray(c))
    if flat_top:
        return np.maximum(d[:, 0] * 0.8660254 + d[:, 1] * 0.5, d[:, 1])
    return np.maximum(d[:, 1] * 0.8660254 + d[:, 0] * 0.5, d[:, 0])


class HandDesign:
    def __init__(self, V, F, lab):
        self.V, self.F, self.lab = V, F, lab
        n, _ = M.normals(V, F)
        cz = V[F].mean(1)[:, 2]
        up, dn = n[:, 2] > 0.99, n[:, 2] < -0.99
        palm = lab == 0
        segs = np.isin(lab, [1, 2, 3])
        self.is_palm_top = palm & up & (np.abs(cz - Z_PALM_TOP) < 0.02)
        self.is_handle_top = palm & up & (np.abs(cz - Z_HANDLE_TOP) < 0.02) & (V[F].mean(1)[:, 1] < -14)
        self.is_palm_bot = palm & dn & (np.abs(cz - Z_BOTTOM) < 0.02) & (V[F].mean(1)[:, 1] > -16)
        self.is_seg_top = segs & up & (np.abs(cz - Z_SEG_TOP) < 0.03)
        self.is_tip_top = np.isin(lab, [7, 8, 21]) & up & (np.abs(cz - Z_SEG_TOP) < 0.03)
        tend = np.isin(lab, [9, 10, 11])
        self.is_tendon_skin = tend & ((up & (np.abs(cz + 2.81) < 0.03)) | (dn & (np.abs(cz - Z_BOTTOM) < 0.02)))
        self.f_palm_top = FaceField(V, F, np.where(self.is_palm_top)[0])
        self.f_seg_top = FaceField(V, F, np.where(self.is_seg_top)[0])

        # chevrons and conduits on the palm top: slide each finger's chevron pair down
        # until it clears the rim + seam band with margin
        self.chev = []
        self.conduits = []
        self.core = np.array([-1.0, 7.0])
        # one aligned row: highest apex y where all three pairs fit, each allowed to slide
        # up to 6 mm toward the palm centre (outer fingers sit over the rim)
        HW, DROP, GAP, T = 4.2, 3.8, 5.6, 1.15

        def pair_at(cx, y):
            return [((cx - HW, yy - DROP), (cx, yy), (cx + HW, yy - DROP)) for yy in (y, y - GAP)]

        def fits(pair):
            pts = []
            for a, b, c in pair:
                a, b, c = map(np.array, (a, b, c))
                for s in np.linspace(0, 1, 24):
                    pts += [a + s * (b - a), b + s * (c - b)]
            return self.f_palm_top.dist(np.array(pts)).min() >= 4.4 + T + 0.5

        for ya in np.arange(40.0, 15.0, -0.25):
            row = []
            for fx in FINGER_X:
                sgn = -np.sign(fx - 2.4)
                for sh in np.arange(0, 6.01, 0.5):
                    pr = pair_at(fx + sgn * sh, ya)
                    if fits(pr):
                        row.append(pr)
                        break
                else:
                    break
            if len(row) == 3:
                break
        for i, pr in enumerate(row):
            self.chev += pr
            cx = pr[0][1][0]
            start = self.core + np.array([(-4.6, 0.0, 4.6)[i], 7.4])
            self.conduits.append((start, (cx, ya - GAP - DROP + 0.3)))
        print("chevron row apex y", ya, "centres", [round(pr[0][1][0], 1) for pr in row])

    # ---------- per-root classification ----------
    def classify(self, t):
        role = ROLE[int(self.lab[t])]
        if role == "palm":
            if self.is_palm_top[t]:
                return ("palm_top",), True
            if self.is_handle_top[t]:
                return ("handle_top",), True
            if self.is_palm_bot[t]:
                return ("palm_bot",), True
            return ("palm_other",), False
        if role == "seg_a":
            return ("const", FRAME), False
        if role == "seg_b":
            if self.is_seg_top[t]:
                return ("const", TRIM), False
            return ("const", BASE), False
        if role == "tip":
            if self.is_tip_top[t]:
                return ("tip_top",), True
            return ("const", FRAME if LEAN else HOT), False
        if role == "tendon":
            if LEAN:
                return ("const", HOT if self.is_tendon_skin[t] else FRAME), False
            return ("const", HOT), False
        return ("const", FRAME), False  # link, plate

    # ---------- colour function ----------
    def color(self, P, ctx):
        kind = ctx[0]
        n = len(P)
        if kind == "const":
            return np.full(n, ctx[1], np.int64)
        xy = P[:, :2]
        out = np.full(n, BASE, np.int64)
        if kind == "palm_other":
            out[P[:, 1] > 43.0] = FRAME
            return out
        if kind == "palm_top":
            D = self.f_palm_top.dist(xy)
            inner = D >= 4.4
            g = np.zeros(n, bool)
            for a, b, c in self.chev:
                g |= (seg_dist(xy, a, b) < 1.15) | (seg_dist(xy, b, c) < 1.15)
            for a, b in self.conduits:
                g |= seg_dist(xy, a, b) < 0.95
            h = hexr(xy, self.core)
            g |= (h > 6.2) & (h < 8.4)
            out[inner & g] = GLOW
            out[inner & (h < 3.8)] = HOT
            out[(D < 4.4) & (D >= 2.8)] = FRAME
            out[D < 2.8] = TRIM
            return out
        if kind == "handle_top":
            s = (xy[:, 0] * 0.7071 + xy[:, 1] * 0.7071) / 3.6
            out[:] = np.where(np.floor(s).astype(int) % 2 == 0, TRIM, FRAME)
            return out
        if kind == "palm_bot":
            c = np.array([2.0, -4.5])
            r = np.linalg.norm(xy - c, axis=1)
            out[(r > 6.0) & (r < 8.2)] = GLOW
            out[r < 3.6] = HOT
            return out
        if kind == "seg_top":
            D = self.f_seg_top.dist(xy)
            out[D >= 1.5] = TRIM
            return out
        if kind == "tip_top":
            out[:] = HOT
            for fx in FINGER_X:
                m = (np.abs(xy[:, 0] - fx) < 2.6) & (xy[:, 1] > 95.0) & (xy[:, 1] < 101.5)
                out[m] = GLOW
            return out
        raise ValueError(kind)


class ThumbDesign:
    """Bands by print height h = 26.8 - z (thumb prints plug-down)."""
    BANDS = [(14.6, FRAME), (30.0, BASE), (31.8, GLOW), (36.6, FRAME), (1e9, HOT)]

    def __init__(self, V, F):
        self.V, self.F = V, F
        self.edges = np.array([b[0] for b in self.BANDS])
        self.states = np.array([b[1] for b in self.BANDS])

    def classify(self, t):
        return ("thumb",), False

    def band(self, h):
        return np.searchsorted(self.edges, h, side="right").clip(0, len(self.edges) - 1)

    def color(self, P, ctx):
        return self.states[self.band(26.8 - P[:, 2])]

    def varies(self, p, ctx):
        b = self.band(26.8 - p[:, 2])
        return b.min() != b.max()
