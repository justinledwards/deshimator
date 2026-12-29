# Blender NumPy: use exact original crease segments from earlier diagnostic.
import sys,json,numpy as np,math,gzip
study,refs,pathscore,old,out=sys.argv[sys.argv.index('--')+1:]
d=json.load(open(study));r=json.load(open(refs))['benchy'];p=json.load(open(pathscore))
paths=p['straightPaths']+p['planePaths'];seg=np.array([(a,b) for q in paths for a,b in zip(q['Points'],q['Points'][1:])])
s=np.array([v['P'] for v in d['Seeds']['dyadic-ranked']])
raw=json.load(gzip.open(old,'rt') if old.endswith('.gz') else open(old))['benchy'];roof=r['rear-roof'];lines=[(a,b) for a,b,*_ in raw]
lines+= [(a,b) for a,b in zip(roof,roof[1:]) if math.dist(a,b)<.25]
pairs=np.array(lines);res=[]
for q in np.array_split(pairs,math.ceil(len(pairs)/96)):
 centers=q.mean(1);ds=np.min(np.sum((centers[:,None,:]-s)**2,axis=2),axis=1)
 x,y=seg[:,0],seg[:,1];w=y-x;t=np.clip(np.sum((centers[:,None,:]-x)*w,axis=2)/np.maximum(np.sum(w*w,axis=1),1e-20),0,1)
 dp=np.min(np.sum((centers[:,None,:]-x-w*t[:,:,None])**2,axis=2),axis=1)
 res.extend([[a.tolist(),b.tolist(),float(da**.5),float(min(da,db)**.5)] for (a,b),da,db in zip(q,ds,dp)])
json.dump(res,open(out,'w'))
