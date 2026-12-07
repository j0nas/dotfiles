"""usage: gcode_render.py segs.npy out_prefix "#hex1,#hex2,..."
Top view of the toolpaths coloured by filament slot (later layers drawn over earlier ones), and
the first layer seen from below. The real check that a painted pattern survives the nozzle:
strokes narrower than ~3 mm at 0.6 mm print as outline loops with a gap."""
import sys
import numpy as np
from PIL import Image, ImageDraw
S = np.load(sys.argv[1]); out = sys.argv[2]
PAL = {k + 1: tuple(int(h[i:i + 2], 16) for i in (1, 3, 5)) for k, h in enumerate(sys.argv[3].split(","))}
lo = S[:, 2:4].min(0) - 3; hi = S[:, 2:4].max(0) + 3; sc = 6.0
W, H = ((hi - lo) * sc).astype(int)


def draw(sel, fname, flip=False):
    im = Image.new("RGB", (W, H), (250, 250, 250)); d = ImageDraw.Draw(im)
    T = S[sel]
    for z, f, xa, ya, xb, yb in T[np.argsort(T[:, 0], kind="stable")]:
        d.line([((xa - lo[0]) * sc, (hi[1] - ya) * sc), ((xb - lo[0]) * sc, (hi[1] - yb) * sc)],
               fill=PAL[int(f)], width=int(0.62 * sc))
    if flip:
        im = im.transpose(Image.FLIP_LEFT_RIGHT)
    im.save(fname)


draw(np.ones(len(S), bool), out + "_top.png")
draw(S[:, 0] <= S[:, 0].min() + 1e-6, out + "_firstlayer.png", flip=True)
