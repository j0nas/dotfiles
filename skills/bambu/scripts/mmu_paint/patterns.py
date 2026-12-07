"""Charted patterns for paint schemes: every motif on one stitch grid, the way colourwork knitters
chart them. Cells are (i, j) integer stitch indices; a motif is a function of (i, j) or a boolean
chart array. Colours are filament slot numbers.

A 3.0 x 2.7 mm stitch (about real colourwork's 1.1:1) fills solid with a 0.6 mm nozzle and puts row
boundaries on layer lines at 0.3 mm layers (9 layers per row).
"""
import numpy as np
from scipy import ndimage
from scipy.spatial import cKDTree


class Grid:
    def __init__(self, sx=3.0, sy=2.7, cx=0.0, cy=0.0):
        self.sx, self.sy, self.cx, self.cy = sx, sy, cx, cy

    def cells(self, x, y):
        """stitch indices; cell (0, 0) is centred on (cx, cy)"""
        return (np.floor((x - self.cx) / self.sx + 0.5).astype(int),
                np.floor((y - self.cy) / self.sy + 0.5).astype(int))

    def centre(self, i, j):
        return np.stack([self.cx + i * self.sx, self.cy + j * self.sy], -1)

    def rows(self, z, z0=0.0):
        """row index for wall patterns, counted from z0 (the bed)"""
        return np.floor((z - z0) / self.sy).astype(int)


def star(h=4, L=3):
    """Eight-petal (Selbu) rose chart, (2(h+L)+1)^2 cells. Petals are 45-degree parallelograms;
    the axes and diagonals stay ground, which keeps every petal two cells wide or more."""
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


def chart_at(chart, i, j):
    """look a chart up with its centre cell at (0, 0); outside the chart -> False"""
    r = chart.shape[0] // 2
    ok = (np.abs(i) <= r) & (np.abs(j) <= r)
    out = np.zeros(len(i), bool)
    out[ok] = chart[r - j[ok], i[ok] + r]
    return out


def lice(i, j, step=4):
    """scattered single dots on two offset lattices"""
    h = step // 2
    return ((i % step == 0) & (j % step == 0)) | ((i % step == h) & (j % step == h))


def diamond_lattice(i, j, period=6):
    """diagonal lines forming diamonds, with a dot in each diamond"""
    a, b = (i + j) % period, (i - j) % period
    m = period // 2
    return (a == 0) | (b == 0) | ((a == m) & (b == m))


def quincunx(i, j):
    """one stitch in four, staggered row to row"""
    return (j % 2 == 0) & ((i + j // 2) % 2 == 0)


def side_checks(col, row, at_row):
    """one row of alternating stitches around a wall, the rest ground"""
    return (row == at_row) & (col % 2 == 0)


def whole(grid, i, j, inside, margin):
    """keep only cells whose centre lies at least `margin` inside the face (inside(xy) -> mm),
    so an isolated motif is never cut into a sliver by an edge or fillet"""
    return inside(grid.centre(i, j)) >= margin


class Outline:
    """Silhouette of a set of faces seen from above: arc length around it gives wall stitch
    columns that follow the outline at even width (angle or x/y indexing gives slivers on
    non-round shapes), plus distance-to-edge lookups."""

    def __init__(self, V, F, faces, stitch=3.0, res=0.2):
        from painter import _raster_mask
        tri = F[faces]
        used = np.unique(tri)
        lo = V[used, :2].min(0) - 2
        hi = V[used, :2].max(0) + 2
        W, H = np.ceil((hi - lo) / res).astype(int) + 1
        mask = np.zeros((H, W), np.bool_)
        _raster_mask((V[:, :2] - lo) / res, tri.astype(np.int64), W, H, mask)
        mask = ndimage.binary_fill_holes(ndimage.binary_closing(mask, iterations=3))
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
        self.n = int(round(self.perim / stitch))
        self.sw = self.perim / self.n
        self.tree = cKDTree(pts)
        self.lo, self.res = lo, res
        self.D = ndimage.distance_transform_edt(~edge) * res
        self.Din = ndimage.distance_transform_edt(mask) * res

    def _ij(self, xy):
        ij = np.floor((xy - self.lo) / self.res).astype(int)
        return np.clip(ij[:, 1], 0, self.D.shape[0] - 1), np.clip(ij[:, 0], 0, self.D.shape[1] - 1)

    def inside(self, xy):
        """distance inside the silhouette (0 outside)"""
        return self.Din[self._ij(xy)]

    def near_edge(self, xy, tol=1.2):
        return self.D[self._ij(xy)] <= tol

    def column(self, xy):
        _, k = self.tree.query(xy)
        return np.floor(self.arc[k] / self.sw).astype(int)
