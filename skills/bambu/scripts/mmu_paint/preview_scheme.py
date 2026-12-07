import sys, numpy as np, meshlib as M
from PIL import Image, ImageDraw, ImageFont, ImageOps
from scheme import SCHEMES
def hexrgb(h): return tuple(int(h[i:i+2], 16)/255 for i in (1, 3, 5))
FONT = ImageFont.truetype("/System/Library/Fonts/Supplemental/DIN Condensed Bold.ttf", 34)
SMALL = ImageFont.truetype("/System/Library/Fonts/Helvetica.ttc", 20)
def sheet(key):
    cfg = SCHEMES[key]
    pal = np.array([hexrgb(cfg["colors"][0])] + [hexrgb(c) for c in cfg["colors"]])
    d = np.load(f"leaves_{key}_R.npz"); LV, LC = d["LV"], d["LC"]; LF = np.arange(len(LV)).reshape(-1, 3)
    c = pal[LC]
    S = 640
    persp = M.render(LV, LF, c, yaw=-30, pitch=-55, size=S, center=np.array([0, 20, 0.]), extent=85)
    top = M.render(LV, LF, c, yaw=0, pitch=0, size=S, center=np.array([0, 0, 0.]), extent=108)
    palm = M.render(LV, LF, c, yaw=180, pitch=-125, size=S, center=np.array([0, 20, 0.]), extent=85)
    t = np.load(f"leaves_{key}_T.npz"); TV, TC = t["LV"], t["LC"]
    W = TV.copy(); W[:, 2] = 26.8 - TV[:, 2]; TF = np.arange(len(TV)).reshape(-1, 3)[:, [0, 2, 1]]
    thumb = M.render(W, TF, pal[TC], yaw=0, pitch=-75, size=S, center=np.array([0, 0, 26.8]), extent=34)
    grey = ImageOps.grayscale(persp).convert("RGB")
    tiles = [persp, palm, top, thumb, grey]
    if cfg["stencil"]:
        dl = np.load(f"leaves_{key}_L.npz"); LVl = dl["LV"].copy(); LVl[:, 0] *= -1
        LFl = np.arange(len(LVl)).reshape(-1, 3)[:, [0, 2, 1]]
        tiles.append(M.render(LVl, LFl, pal[dl["LC"]], yaw=0, pitch=0, size=S, center=np.array([0, 15, 0.]), extent=50))
    else:
        tiles.append(M.render(LV, LF, c, yaw=0, pitch=0, size=S, center=np.array([0, 55, 0.]), extent=50))
    cols, H = 3, 150
    out = Image.new("RGB", (S * cols, S * 2 + H), (255, 255, 255))
    dr = ImageDraw.Draw(out)
    dr.text((24, 18), f"{key[0]}  {cfg['title']}", font=FONT, fill=(20, 20, 20))
    import textwrap
    for li, line in enumerate(textwrap.wrap(cfg["idea"], 150)[:2]):
        dr.text((24, 64 + 24 * li), line, font=SMALL, fill=(60, 60, 60))
    x = 24
    for i, (hx, nm) in enumerate(zip(cfg["colors"], cfg["names"])):
        if nm == "(unused)": continue
        dr.rectangle([x, 118, x + 22, 140], fill=hx, outline=(120, 120, 120))
        dr.text((x + 30, 118), f"{i+1} {nm}", font=SMALL, fill=(40, 40, 40)); x += 60 + 11 * len(nm) + 20
    for i, im in enumerate(tiles):
        out.paste(im, ((i % cols) * S, H + (i // cols) * S))
    out.save(f"sheet_{key}.png")
for k in sys.argv[1:]: sheet(k)
