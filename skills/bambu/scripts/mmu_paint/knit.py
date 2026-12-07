"""Christmas scheme for the 4-finger hand: Selbu knitwear.

The palm's outline is a mitten and the thumb is a stocking, so the hand is charted like
Norwegian stranded knitting: every pattern lives on one stitch grid (3.0 x 2.7 mm, about
1.1:1 like real colourwork), and every knitted area is two-colour, a dark ground with a
light pattern yarn.

  back of hand   eight-petal Selbu rose on a lice field (white on red)
  palm side      diamond lattice (white on red), the usual smaller palm pattern
  mitten edge    side-seam checks around the wall, between plain rows
  cuff (handle)  Fair Isle stripes; navy, green and gold live here, each dark row
                 separated from the next dark by a light row
  fingers        dotted segment tops, white tips; mechanism navy; pull rings gold
  thumb          stocking: checked cuff band at the palm, lice leg, white heel and toe
"""
import numpy as np
from scipy import ndimage
from scipy.spatial import cKDTree
import meshlib as M
from design import ROLE

RED, WHITE, NAVY, GREEN, GOLD = 1, 2, 3, 4, 5
BASE = 0  # object filament = slot 1 = red

COLORS = ["#A3192B", "#ECE9E1", "#1C2541", "#1E4D36", "#C8A63E"]
NAMES = ["silk red", "pearl white", "navy glitter", "magic green", "silk gold"]

SX, SY = 3.0, 2.7          # stitch width, row height
Z_BOT, Z_TOP = -8.28, 8.28
Z_EDGE = Z_BOT + 5 * SY    # 5.22: wall rows below, back-of-hand pattern above
Y_WRIST, Y_HOUSING = -15.6, 40.0
Y_RING = -76.0             # handle end loop

# rose centre = middle of the mitten body (palm top flat spans x -35.4..30.6, y -10.3..39.6,
# the thumb bulge is x < -25)
CX, CY = 2.8, 14.6


def star(h=4, L=3):
    """Eight-petal rose: petals are 45-degree parallelograms, axes and diagonals stay ground."""
    R = h + L
    a = np.zeros((2 * R + 1, 2 * R + 1), bool)
    for j in range(-R, R + 1):
        for i in range(-R, R + 1):
            I, J = abs(i), abs(j)
            if J > I:
                I, J = J, I
            a[R - j, i + R] = 1 <= J <= h and J < I <= J + L
    a[R, R] = True
    return a


ROSE = star()
RR = ROSE.shape[0] // 2


def cells(x, y, cx=CX, cy=CY):
    return np.floor((x - cx) / SX + 0.5).astype(int), np.floor((y - cy) / SY + 0.5).astype(int)


INSIDE = None  # set by KnitHand: fn(xy) -> distance inside the palm silhouette


def back_pattern(x, y):
    i, j = cells(x, y)
    out = np.full(len(x), RED)
    inrose = (np.abs(i) <= RR) & (np.abs(j) <= RR)
    out[inrose] = np.where(ROSE[RR - j[inrose], i[inrose] + RR], WHITE, RED)
    far = np.maximum(np.abs(i), np.abs(j)) >= RR + 2
    lice = ((i % 4 == 0) & (j % 4 == 0)) | ((i % 4 == 2) & (j % 4 == 2))
    keep = far & lice
    if INSIDE is not None and keep.any():
        ctr = np.stack([CX + i[keep] * SX, CY + j[keep] * SY], 1)
        k = np.where(keep)[0]
        keep[k[INSIDE(ctr) < 2.6]] = False
    out[keep] = WHITE
    return out


def palm_pattern(x, y):
    """diamond lattice with a dot in every diamond"""
    i, j = cells(x, y)
    a, b = (i + j) % 6, (i - j) % 6
    white = (a == 0) | (b == 0) | ((a == 3) & (b == 3))
    return np.where(white, WHITE, RED)


# cuff rows from the wrist toward the end loop
CUFF = [WHITE] + ([GREEN] * 3 + [GOLD]) * 12


def cuff_pattern(y):
    r = np.floor((Y_WRIST - y) / SY).astype(int).clip(0, len(CUFF) - 1)
    return np.array(CUFF)[r]


class Outline:
    """Arc length around the palm body's silhouette, for wall stitches."""

    def __init__(self, V, F, faces, res=0.2):
        tri = F[faces]
        lo = V[np.unique(tri), :2].min(0) - 2
        hi = V[np.unique(tri), :2].max(0) + 2
        W, H = np.ceil((hi - lo) / res).astype(int) + 1
        from painter import _raster_mask
        mask = np.zeros((H, W), np.bool_)
        _raster_mask((V[:, :2] - lo) / res, tri.astype(np.int64), W, H, mask)
        mask = ndimage.binary_closing(mask, iterations=3)
        mask = ndimage.binary_fill_holes(mask)
        edge = mask & ~ndimage.binary_erosion(mask)
        jj, ii = np.nonzero(edge)
        P = np.stack([ii * res + lo[0], jj * res + lo[1]], 1)
        c = P.mean(0)
        ang = np.arctan2(P[:, 1] - c[1], P[:, 0] - c[0])
        bins = np.floor((ang + np.pi) / (2 * np.pi) * 720).astype(int)
        pts = np.array([np.median(P[bins == b], 0) for b in range(720) if (bins == b).any()])
        seg = np.linalg.norm(np.diff(np.vstack([pts, pts[:1]]), axis=0), axis=1)
        self.arc = np.concatenate([[0], np.cumsum(seg)[:-1]])
        self.perim = seg.sum()
        self.n = int(round(self.perim / SX))
        self.sw = self.perim / self.n
        self.tree = cKDTree(pts)
        self.mask, self.lo, self.res = mask, lo, res
        self.D = ndimage.distance_transform_edt(~edge) * res
        self.Din = ndimage.distance_transform_edt(mask) * res

    def inside(self, xy):
        ij = np.floor((xy - self.lo) / self.res).astype(int)
        i = np.clip(ij[:, 0], 0, self.D.shape[1] - 1)
        j = np.clip(ij[:, 1], 0, self.D.shape[0] - 1)
        return self.Din[j, i]

    def column(self, xy):
        _, k = self.tree.query(xy)
        return np.floor(self.arc[k] / self.sw).astype(int)

    def near_edge(self, xy, tol=1.2):
        ij = np.floor((xy - self.lo) / self.res).astype(int)
        i = np.clip(ij[:, 0], 0, self.D.shape[1] - 1)
        j = np.clip(ij[:, 1], 0, self.D.shape[0] - 1)
        return self.D[j, i] <= tol


def wall_pattern(col, z):
    """rows from the bed: two plain rows, one row of side-seam checks, two plain rows"""
    r = np.floor((z - Z_BOT) / SY).astype(int)
    out = np.full(len(z), RED)
    chk = r == 2
    out[chk] = np.where(col[chk] % 2 == 0, WHITE, RED)
    return out


def finger_check(x, y):
    """quincunx dots, one stitch in four"""
    i, j = cells(x, y, cx=0.0, cy=0.0)
    return np.where((j % 2 == 0) & ((i + j // 2) % 2 == 0), WHITE, RED)


class KnitHand:
    def __init__(self, V, F, lab):
        self.V, self.F, self.lab = V, F, lab
        n, _ = M.normals(V, F)
        c = V[F].mean(1)
        self.n, self.c = n, c
        palm = lab == 0
        body = palm & (c[:, 1] > Y_WRIST) & (c[:, 1] < Y_HOUSING)
        self.outline = Outline(V, F, np.where(body)[0])
        global INSIDE
        INSIDE = self.outline.inside
        wall = body & (np.abs(n[:, 2]) < 0.35) & self.outline.near_edge(c[:, :2])
        self.region = np.full(len(F), "other", object)
        self.region[palm & (c[:, 1] >= Y_HOUSING)] = "housing"
        self.region[body & (c[:, 2] >= Z_EDGE - 0.6) & (n[:, 2] > 0.2)] = "back"
        self.region[wall] = "wall"
        self.region[body & (n[:, 2] < -0.99) & (np.abs(c[:, 2] - Z_BOT) < 0.02)] = "palm"
        self.region[palm & (c[:, 1] <= Y_WRIST)] = "cuff"
        segtop = np.isin(lab, [1, 2, 3, 4, 5, 6]) & (n[:, 2] > 0.99) & (np.abs(c[:, 2] - 3.96) < 0.03)
        self.region[segtop] = "fingertop"

    def classify(self, t):
        comp = int(self.lab[t])
        role = ROLE[comp]
        reg = self.region[t]
        if role == "palm":
            if reg == "housing":
                return ("const", NAVY), False
            if reg in ("back", "wall", "palm", "cuff", "other"):
                return (reg,), reg != "other"
        if reg == "fingertop":
            return ("fingertop",), True
        if role == "tip":
            return ("const", WHITE), False   # white fingertips, like the stocking's toe
        if role in ("seg_a", "seg_b"):
            return ("const", RED), False
        if role == "tendon":
            return ("const", GOLD), False
        return ("const", NAVY), False  # links, plates

    def color(self, P, ctx):
        kind = ctx[0]
        n = len(P)
        if kind == "const":
            return np.full(n, ctx[1], np.int64)
        if kind == "back":
            # pattern above the edge line, side rows below it (fillet crosses Z_EDGE)
            out = back_pattern(P[:, 0], P[:, 1])
            low = P[:, 2] < Z_EDGE
            if low.any():
                out[low] = wall_pattern(self.outline.column(P[low, :2]), P[low, 2])
            return out
        if kind == "wall":
            out = wall_pattern(self.outline.column(P[:, :2]), P[:, 2])
            high = P[:, 2] >= Z_EDGE
            if high.any():
                out[high] = back_pattern(P[high, 0], P[high, 1])
            return out
        if kind == "palm":
            return palm_pattern(P[:, 0], P[:, 1])
        if kind == "cuff":
            out = cuff_pattern(P[:, 1])
            out[P[:, 1] < Y_RING] = GREEN
            return out
        if kind == "fingertop":
            return finger_check(P[:, 0], P[:, 1])
        if kind == "other":
            return np.full(n, RED, np.int64)
        raise ValueError(kind)


class KnitThumb:
    """Stocking. Print height h = 26.8 - z; the plug (h < 14.6) sits in the palm socket.
    Rows start at the palm surface so the cuff band begins where the thumb leaves the hand."""
    H0 = 14.6
    NST = 12  # stitches around

    def __init__(self, V, F):
        self.V, self.F = V, F
        from scipy.spatial import ConvexHull
        h = 26.8 - V[:, 2]
        xy = V[(h > 16) & (h < 30), :2]
        poly = xy[ConvexHull(xy).vertices]
        # resample the shaft cross-section and use arc length for stitch columns
        pts, arc, acc = [], [], 0.0
        for a, b in zip(poly, np.roll(poly, -1, 0)):
            L = np.linalg.norm(b - a)
            for t in np.arange(0, L, 0.1):
                pts.append(a + (b - a) * t / L); arc.append(acc + t)
            acc += L
        self.tree, self.arc = cKDTree(np.array(pts)), np.array(arc)
        self.sw = acc / self.NST
        self.axis = poly.mean(0)
        print("thumb perimeter", round(acc, 1), "stitch", round(self.sw, 2))

    def classify(self, t):
        return ("thumb",), True

    def color(self, P, ctx):
        h = 26.8 - P[:, 2]
        x, y = P[:, 0] - self.axis[0], P[:, 1] - self.axis[1]
        _, k = self.tree.query(P[:, :2])
        col = np.floor(self.arc[k] / self.sw).astype(int) % self.NST
        r = np.floor((h - self.H0) / SY).astype(int)
        out = np.full(len(P), RED)
        out[r < 0] = WHITE                       # plug, hidden in the socket
        out[r == 0] = WHITE
        chk = (r == 1) | (r == 2)
        out[chk] = np.where((col[chk] + r[chk]) % 2 == 0, WHITE, RED)
        out[r == 3] = WHITE
        out[(r == 5) & (col % 2 == 0)] = WHITE      # one dotted row on the leg
        # heel: outside of the bend (-x side), toe: the dome
        # the foot leaves the leg along +x+y; heel on the outside corner, toe at the tip
        sd = (x + y) * 0.7071
        along = sd * 0.47 + (h - 35.0) * 0.88
        out[(h > 32.9) & (sd < -5.5) & (along < 7.5)] = WHITE
        out[along > 13.0] = WHITE
        return out
