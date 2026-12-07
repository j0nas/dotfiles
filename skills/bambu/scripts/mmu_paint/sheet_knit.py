import numpy as np, meshlib as M
from PIL import Image, ImageDraw, ImageFont, ImageOps
from knit import COLORS, NAMES
def hexrgb(h): return tuple(int(h[i:i+2], 16)/255 for i in (1, 3, 5))
pal = np.array([hexrgb(COLORS[0])] + [hexrgb(c) for c in COLORS])
d = np.load("leaves_knit_R.npz"); LV, LC = d["LV"], d["LC"]; LF = np.arange(len(LV)).reshape(-1, 3); c = pal[LC]
S = 640
t = [M.render(LV, LF, c, yaw=-30, pitch=-55, size=S, center=np.array([0, 15, 0.]), extent=80),
     M.render(LV, LF, c, yaw=0, pitch=0, size=S, center=np.array([-2, 15, 0.]), extent=42),
     M.render(LV, LF, c, yaw=0, pitch=180, size=S, center=np.array([-2, 15, 0.]), extent=42),
     M.render(LV, LF, c, yaw=60, pitch=-75, size=S, center=np.array([5, 10, 0.]), extent=55),
     M.render(LV, LF, c, yaw=-20, pitch=-50, size=S, center=np.array([2, 72, 0.]), extent=38),
     M.render(LV, LF, c, yaw=25, pitch=-55, size=S, center=np.array([2, -55, -4.]), extent=50)]
T = np.load("leaves_knit_T.npz"); TV, TC = T["LV"], T["LC"]
W = TV.copy(); W[:, 2] = 26.8 - TV[:, 2]; TF = np.arange(len(TV)).reshape(-1, 3)[:, [0, 2, 1]]
th = [M.render(W, TF, pal[TC], yaw=y, pitch=-80, size=S // 2 * 2, center=np.array([0, 0, 34]), extent=27) for y in (45, 135)]
t += [Image.fromarray(np.hstack([np.array(th[0])[:, S//4:S - S//4], np.array(th[1])[:, S//4:S - S//4]])),
      ImageOps.grayscale(t[0]).convert("RGB"),
      M.render(LV, LF, c, yaw=180, pitch=-125, size=S, center=np.array([0, 15, 0.]), extent=80)]
FONT = ImageFont.truetype("/System/Library/Fonts/Supplemental/DIN Condensed Bold.ttf", 36)
SMALL = ImageFont.truetype("/System/Library/Fonts/Helvetica.ttc", 20)
H = 150; out = Image.new("RGB", (S * 3, S * 3 + H), (255, 255, 255)); dr = ImageDraw.Draw(out)
dr.text((24, 16), "Selbu", font=FONT, fill=(20, 20, 20))
dr.text((24, 64), "The palm is a mitten and the thumb a stocking, so the hand is charted as Norwegian stranded knitting on one 3 mm stitch grid:", font=SMALL, fill=(60, 60, 60))
dr.text((24, 88), "eight-petal rose on the back, diamond lattice on the palm, side-seam checks, Fair Isle cuff, checked stocking cuff, white heel, toe and fingertips.", font=SMALL, fill=(60, 60, 60))
x = 24
for i, (hx, nm) in enumerate(zip(COLORS, NAMES)):
    dr.rectangle([x, 120, x + 22, 142], fill=hx, outline=(120, 120, 120))
    lab = f"{i+1} {nm}" + (" (left nozzle)" if i == 0 else "")
    dr.text((x + 30, 120), lab, font=SMALL, fill=(40, 40, 40)); x += 50 + int(dr.textlength(lab, font=SMALL)) + 10
for i, im in enumerate(t):
    out.paste(im, ((i % 3) * S, H + (i // 3) * S))
out.save("selbu_views.png"); print("ok")
