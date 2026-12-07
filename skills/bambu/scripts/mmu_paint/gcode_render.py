import numpy as np, sys
from PIL import Image, ImageDraw
S = np.load(sys.argv[1]); out = sys.argv[2]
PAL = {1:(237,237,232),2:(38,38,43),3:(255,90,20),4:(20,210,230),5:(255,200,20)}
# drop prime tower (far right/back region) by bbox of most segments
x0, y0 = np.percentile(S[:,2], 0.5), np.percentile(S[:,3], 0.5)
m = (S[:,2] < 200) | (S[:,3] < 250)   # wipe tower at ~212,276 per settings
S = S[m]
lo = S[:,2:4].min(0) - 3; hi = S[:,2:4].max(0) + 3
sc = 6.0
W, H = ((hi - lo) * sc).astype(int)
def draw(sel, fname, flip=False):
    im = Image.new("RGB", (W, H), (250,250,250)); d = ImageDraw.Draw(im)
    for z, f, xa, ya, xb, yb in S[sel][np.argsort(S[sel][:,0], kind="stable")]:
        pa = ((xa-lo[0])*sc, (hi[1]-ya)*sc); pb = ((xb-lo[0])*sc, (hi[1]-yb)*sc)
        d.line([pa, pb], fill=PAL[int(f)], width=int(0.62*sc))
    if flip: im = im.transpose(Image.FLIP_LEFT_RIGHT)
    im.save(fname)
draw(np.ones(len(S), bool), out + "_top.png")
draw(S[:,0] < 0.31, out + "_firstlayer.png", flip=True)
