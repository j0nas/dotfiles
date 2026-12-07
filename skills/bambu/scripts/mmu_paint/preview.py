import numpy as np, meshlib as M, sys
from run import PAL
tag = sys.argv[1] if len(sys.argv) > 1 else "full"
d = np.load(f"leaves_{tag}.npz")
LV, LC, TV, TC = d["LV"], d["LC"], d["TV"], d["TC"]
pal = np.array([PAL[i] for i in range(6)])
LF = np.arange(len(LV)).reshape(-1,3); TF = np.arange(len(TV)).reshape(-1,3)
c = pal[LC]
center = np.array([0,0,0.]); ext=108
ims = [M.render(LV,LF,c,yaw=0,pitch=0,size=1000,center=center,extent=ext),
       M.render(LV,LF,c,yaw=0,pitch=180,size=1000,center=center,extent=ext),
       M.render(LV,LF,c,yaw=25,pitch=-50,size=1000,center=center,extent=ext),
       M.render(LV,LF,c,yaw=205,pitch=-50,size=1000,center=center,extent=ext)]
M.grid(ims,2).save(f"prev_hand_{tag}.png")
# zoom on palm+fingers top
M.render(LV,LF,c,yaw=0,pitch=0,size=1100,center=np.array([0,40,0.]),extent=66).save(f"prev_zoom_top_{tag}.png")
M.render(LV,LF,c,yaw=-30,pitch=-55,size=1100,center=np.array([0,55,0.]),extent=60).save(f"prev_zoom_persp_{tag}.png")
W = TV.copy(); W[:,2] = 26.8 - TV[:,2]; TF2 = TF[:, [0,2,1]]
tc = pal[TC]
M.grid([M.render(W,TF2,tc,yaw=y,pitch=-75,size=500,center=np.array([0,0,26.8]),extent=32) for y in (0,90,180,270)],4).save(f"prev_thumb_{tag}.png")
