"""Mesh helpers for paint work: load a 3MF object mesh or an STL, connected components (one per
print-in-place part), normals, and a numba z-buffer renderer for previews."""
import re, zipfile
import numpy as np
from scipy.sparse import coo_matrix
from scipy.sparse.csgraph import connected_components
import numba
from PIL import Image

VRE = re.compile(rb'<vertex x="([^"]+)" y="([^"]+)" z="([^"]+)"/>')
TRE = re.compile(rb'<triangle v1="(\d+)" v2="(\d+)" v3="(\d+)"')


def load_model(data):
    """vertices and triangles of a 3D/Objects/*.model file (bytes), in file order"""
    V = np.array(VRE.findall(data), dtype=np.float64)
    F = np.array(TRE.findall(data), dtype=np.int64)
    return V, F


def load_3mf(path, member="3D/Objects/object_1.model"):
    return load_model(zipfile.ZipFile(path).read(member))


def load_stl(path):
    """binary or ASCII STL -> deduplicated V, F"""
    b = open(path, "rb").read()
    n = int(np.frombuffer(b[80:84], np.uint32)[0]) if len(b) >= 84 else 0
    if len(b) == 84 + 50 * n:
        rec = np.frombuffer(b[84:], dtype=np.dtype([("n", "<f4", 3), ("v", "<f4", (3, 3)), ("a", "<u2")]))
        T = rec["v"].astype(np.float64)
    else:
        T = np.array(re.findall(rb"vertex\s+(\S+)\s+(\S+)\s+(\S+)", b), dtype=np.float64).reshape(-1, 3, 3)
    V, inv = np.unique(T.reshape(-1, 3).round(5), axis=0, return_inverse=True)
    return V, inv.reshape(-1, 3).astype(np.int64)


def components(V, F):
    n = len(F)
    # faces sharing a vertex are connected
    rows = np.repeat(np.arange(n), 3)
    cols = F.ravel()
    A = coo_matrix((np.ones(len(rows)), (rows, cols + n)), shape=(n + len(V), n + len(V)))
    k, lab = connected_components(A, directed=False)
    flab = lab[:n]
    # relabel compactly ordered by size
    u, inv, cnt = np.unique(flab, return_inverse=True, return_counts=True)
    order = np.argsort(-cnt)
    remap = np.empty_like(order)
    remap[order] = np.arange(len(order))
    return remap[inv]


def normals(V, F):
    a, b, c = V[F[:, 0]], V[F[:, 1]], V[F[:, 2]]
    n = np.cross(b - a, c - a)
    area = np.linalg.norm(n, axis=1) / 2
    n = n / np.maximum(np.linalg.norm(n, axis=1, keepdims=True), 1e-12)
    return n, area


@numba.njit(cache=True)
def _raster(P, F, col, W, H, img, zb):
    for t in range(F.shape[0]):
        i0, i1, i2 = F[t, 0], F[t, 1], F[t, 2]
        x0, y0, z0 = P[i0, 0], P[i0, 1], P[i0, 2]
        x1, y1, z1 = P[i1, 0], P[i1, 1], P[i1, 2]
        x2, y2, z2 = P[i2, 0], P[i2, 1], P[i2, 2]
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
                if w0 < -1e-6 or w1 < -1e-6 or w2 < -1e-6:
                    continue
                z = w0 * z0 + w1 * z1 + w2 * z2
                if z < zb[y, x]:
                    zb[y, x] = z
                    img[y, x, 0] = col[t, 0]
                    img[y, x, 1] = col[t, 1]
                    img[y, x, 2] = col[t, 2]


def rot(yaw, pitch):
    """camera rotation: yaw about Z, then pitch about X (degrees)."""
    a, b = np.radians(yaw), np.radians(pitch)
    Rz = np.array([[np.cos(a), -np.sin(a), 0], [np.sin(a), np.cos(a), 0], [0, 0, 1]])
    Rx = np.array([[1, 0, 0], [0, np.cos(b), -np.sin(b)], [0, np.sin(b), np.cos(b)]])
    return Rx @ Rz


def render(V, F, base_rgb, yaw=0, pitch=-60, size=900, bg=(245, 245, 245), center=None, extent=None):
    """Orthographic render. base_rgb: (nF,3) floats 0..1. Camera looks along -Z of rotated frame
    (i.e. from +z down) after rotating the model by rot(yaw, pitch)."""
    R = rot(yaw, pitch)
    if center is None:
        center = (V.min(0) + V.max(0)) / 2
    Q = (V - center) @ R.T
    if extent is None:
        extent = np.abs(Q[:, :2]).max() * 1.05
    s = size / (2 * extent)
    P = np.empty_like(Q)
    P[:, 0] = Q[:, 0] * s + size / 2
    P[:, 1] = -Q[:, 1] * s + size / 2
    P[:, 2] = -Q[:, 2]  # nearer = smaller
    n, _ = normals(Q, F)
    light = np.array([0.35, 0.45, 0.82])
    light /= np.linalg.norm(light)
    lam = np.abs(n @ light)  # two-sided
    # facing-camera term for a bit of rim shading
    shade = 0.28 + 0.72 * lam
    col = np.clip(base_rgb * shade[:, None], 0, 1)
    col = (col * 255).astype(np.uint8)
    img = np.empty((size, size, 3), np.uint8)
    img[:] = bg
    zb = np.full((size, size), np.inf)
    _raster(P, F.astype(np.int64), col, size, size, img, zb)
    return Image.fromarray(img)


def grid(imgs, cols=2):
    w, h = imgs[0].size
    rows = (len(imgs) + cols - 1) // cols
    out = Image.new("RGB", (w * cols, h * rows), (255, 255, 255))
    for i, im in enumerate(imgs):
        out.paste(im, ((i % cols) * w, (i // cols) * h))
    return out
