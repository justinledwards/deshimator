import numpy as np,json,math
from pathlib import Path
D=json.load(open('curvature-guides-spans.json'));G=D['Guides'];P=np.concatenate([np.array(q['Points'])for q in G]);center=(P.max(0)+P.min(0))/2;W=2100;H=1080
parts=[f'<svg xmlns="http://www.w3.org/2000/svg" width="{W}" height="{H}" viewBox="0 0 {W} {H}"><rect width="{W}" height="{H}" fill="#0c121b"/>']
def text(x,y,s,size=30,fill='#ecf4ff'):parts.append(f'<text x="{x}" y="{y}" fill="{fill}" font-size="{size}" font-family="Arial">{s}</text>')
text(48,60,'DESHIMATOR | Second-order curvature guide discovery',42);text(48,105,f"{len(G)} held-out fitted guide spans · {D['TracedSeeds']} automatic seeds · {D['ElapsedMS']:.0f} ms · no section planes",28,'#a6bdce')
for j,(view,name) in enumerate([((1.4,-1.7,1.3),'Perspective'),((0,0,1),'Top'),((1,0,.06),'Side')]):
 d=np.array(view,dtype=float);d/=np.linalg.norm(d);r=np.cross([0,0,1.],d)
 if np.linalg.norm(r)<.01:r=np.array([1.,0,0])
 r/=np.linalg.norm(r);u=np.cross(d,r);mat=np.stack([r,-u],1);Q=(P-center)@mat;s=min(630/max(1,np.ptp(Q[:,0])),760/max(1,np.ptp(Q[:,1])));o=np.array([350+700*j,550])
 parts.append(f'<rect x="{18+700*j}" y="135" width="664" height="830" rx="18" fill="#111c29" stroke="#25394a"/>')
 text(40+700*j,180,name,26,'#b9c8d5')
 for q in sorted(G,key=lambda q:float(np.mean(np.array(q['Points'])@d))):
  p=(np.array(q['Points'])-center)@mat*s+o;col='#55e3f3' if q['Family']==0 else '#dc70ee';v=' '.join(f'{x:.2f},{y:.2f}'for x,y in p);parts.append(f'<polyline points="{v}" fill="none" stroke="{col}" stroke-width="2.6" stroke-linejoin="round" opacity=".88"/>')
text(54,1020,'CYAN / MAGENTA — principal curvature directional families; sampled traces shown, not a completed surface solve.',25,'#a6bdce')
parts.append('</svg>');Path('curvature-guides-spans-preview.svg').write_text(''.join(parts))
