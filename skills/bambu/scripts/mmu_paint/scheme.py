"""Parametrised paint schemes for the 4-finger hand (round 2, after the design guide).

Colour follows parts: every boundary is a component boundary, the knuckle-housing line, a flat
top face, or a horizontal band on the standing thumb. The only surface graphics are the handle's
hazard stripes (all schemes) and an optional stencilled L/R hand mark.
"""
import numpy as np
from PIL import Image, ImageDraw, ImageFont
import meshlib as M
from painter import FaceField
from design import ROLE, Z_PALM_TOP, Z_HANDLE_TOP

BASE = 0
DIN = "/System/Library/Fonts/Supplemental/DIN Condensed Bold.ttf"

SCHEMES = {
    "A-shop-robot": dict(
        title="Shop robot",
        idea="Industrial robot arm: safety-orange body, graphite joints, graphite grip pads on the "
             "fingertips, caution-yellow pull rings and handle stripes, stencilled hand mark.",
        colors=["#E8601C", "#2B2D30", "#F2C100", "#9A9A9A", "#BBBBBB"],
        names=["safety orange", "graphite", "caution yellow", "(unused)", "(unused)"],
        mech=2, seg_b=BASE, tip=[2, 2, 2], ring=[3, 3, 3], hazard=(3, 2), stencil=2,
        thumb=[(14.6, 2), (36.6, BASE), (1e9, 2)]),
    "B-signal": dict(
        title="Signal",
        idea="Quiet grey machine with a black mechanism; red appears only on the fingertips and the "
             "pull rings that move them; yellow/black hazard stripes on the handle.",
        colors=["#C9CCCF", "#1E1F21", "#D7261E", "#F2C100", "#BBBBBB"],
        names=["light grey", "black", "signal red", "caution yellow", "(unused)"],
        mech=2, seg_b=BASE, tip=[3, 3, 3], ring=[3, 3, 3], hazard=(4, 2), stencil=None,
        thumb=[(14.6, 2), (36.6, BASE), (1e9, 3)]),
    "C-tendon-code": dict(
        title="Tendon code",
        idea="Each pull ring matches the fingertip it moves, in a yellow-orange-red sequence from "
             "index to ring finger; white body, black mechanism, hazard stripes on the handle.",
        colors=["#EFEEEA", "#1E1F21", "#F2C100", "#F07D19", "#D7261E"],
        names=["white", "black", "yellow (index)", "orange (middle)", "red (ring finger)"],
        mech=2, seg_b=BASE, tip=[3, 4, 5], ring=[3, 4, 5], hazard=(3, 2), stencil=None,
        thumb=[(14.6, 2), (1e9, BASE)]),
}


def finger_of(V, F, lab):
    """component -> finger index 0..2 by x centre (index finger = thumb side = -x)."""
    out = {}
    for c in range(lab.max() + 1):
        idx = np.unique(F[lab == c])
        cx = (V[idx, 0].min() + V[idx, 0].max()) / 2
        out[c] = 0 if cx < -7 else (1 if cx < 12 else 2)
    return out


class Stencil:
    """Glyph mask in model XY. mirror=True draws it flipped so it reads correctly on the
    mirrored (left-hand) instance."""

    def __init__(self, text, cap_mm, field, mirror, res=0.05, margin=3.5, grow_mm=0.5):
        font = ImageFont.truetype(DIN, 400)
        x0, y0, x1, y1 = font.getbbox(text)
        img = Image.new("L", (x1 - x0 + 4, y1 - y0 + 4), 0)
        ImageDraw.Draw(img).text((2 - x0, 2 - y0), text, font=font, fill=255)
        g = np.array(img) > 127
        g = g[::-1]  # image rows go down; model y goes up
        if mirror:
            g = g[:, ::-1]
        scale = cap_mm / g.shape[0]  # mm per glyph pixel
        # thicken strokes: a 0.6 mm nozzle fills a stroke solid only from ~3 mm up
        from scipy import ndimage
        r = int(round(grow_mm / scale))
        pad = r + 2
        g = np.pad(g, pad)
        yy, xx = np.mgrid[-r:r + 1, -r:r + 1]
        g = ndimage.binary_dilation(g, structure=(xx ** 2 + yy ** 2) <= r * r)
        self.g, self.scale = g, scale
        h_mm, w_mm = g.shape[0] * scale, g.shape[1] * scale
        # place: pinky-side wrist corner of the palm back, clear of the edge by `margin`
        ys, xs = np.nonzero(g)
        pts_local = np.stack([xs * scale, ys * scale], 1)[::7]
        best = None
        for oy in np.arange(-16, 20, 0.5):
            for ox in np.arange(-10, 34, 0.5):
                p = pts_local + [ox, oy]
                if field.dist(p).min() >= margin:
                    score = oy - 0.5 * ox
                    if best is None or score < best[0]:
                        best = (score, ox, oy)
        assert best, "stencil does not fit"
        self.ox, self.oy = best[1], best[2]
        print(f"stencil '{text}' at ({self.ox:.1f},{self.oy:.1f}) size {w_mm:.1f}x{h_mm:.1f} mm")

    def inside(self, xy):
        i = np.floor((xy[:, 0] - self.ox) / self.scale).astype(int)
        j = np.floor((xy[:, 1] - self.oy) / self.scale).astype(int)
        ok = (i >= 0) & (j >= 0) & (i < self.g.shape[1]) & (j < self.g.shape[0])
        out = np.zeros(len(xy), bool)
        out[ok] = self.g[j[ok], i[ok]]
        return out


class SchemeHand:
    def __init__(self, V, F, lab, cfg, side="R"):
        self.V, self.F, self.lab, self.cfg = V, F, lab, cfg
        n, _ = M.normals(V, F)
        c = V[F].mean(1)
        up = n[:, 2] > 0.99
        palm = lab == 0
        self.is_palm_top = palm & up & (np.abs(c[:, 2] - Z_PALM_TOP) < 0.02)
        self.is_handle_top = palm & up & (np.abs(c[:, 2] - Z_HANDLE_TOP) < 0.02) & (c[:, 1] < -14)
        self.finger = finger_of(V, F, lab)
        self.stencil = None
        if cfg["stencil"]:
            field = FaceField(V, F, np.where(self.is_palm_top)[0])
            self.stencil = Stencil("R" if side == "R" else "L", 18.0, field, mirror=(side == "L"))

    def classify(self, t):
        comp = int(self.lab[t])
        role = ROLE[comp]
        cfg = self.cfg
        if role == "palm":
            if self.is_handle_top[t]:
                return ("hazard",), True
            if self.is_palm_top[t] and self.stencil:
                return ("stencil",), True
            return ("palm_other",), False
        if role == "seg_a":
            return ("const", cfg["mech"]), False
        if role == "seg_b":
            return ("const", cfg["seg_b"]), False
        if role == "tip":
            return ("const", cfg["tip"][self.finger[comp]]), False
        if role == "tendon":
            return ("const", cfg["ring"][self.finger[comp]]), False
        return ("const", cfg["mech"]), False

    def color(self, P, ctx):
        kind = ctx[0]
        n = len(P)
        if kind == "const":
            return np.full(n, ctx[1], np.int64)
        out = np.full(n, BASE, np.int64)
        if kind == "palm_other":
            out[P[:, 1] > 43.0] = self.cfg["mech"]
            return out
        if kind == "hazard":
            light, dark = self.cfg["hazard"]
            s = (P[:, 0] * 0.7071 + P[:, 1] * 0.7071) / 3.6
            return np.where(np.floor(s).astype(int) % 2 == 0, light, dark)
        if kind == "stencil":
            out[self.stencil.inside(P[:, :2])] = self.cfg["stencil"]
            return out
        raise ValueError(kind)


class SchemeThumb:
    def __init__(self, cfg):
        self.edges = np.array([b[0] for b in cfg["thumb"]])
        self.states = np.array([b[1] for b in cfg["thumb"]])

    def classify(self, t):
        return ("thumb",), False

    def band(self, h):
        return np.searchsorted(self.edges, h, side="right").clip(0, len(self.edges) - 1)

    def color(self, P, ctx):
        return self.states[self.band(26.8 - P[:, 2])]

    def varies(self, p, ctx):
        b = self.band(26.8 - p[:, 2])
        return b.min() != b.max()
