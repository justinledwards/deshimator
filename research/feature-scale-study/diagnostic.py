# Blender Python NumPy; each independent reference sample evaluated to actual detected segments.
import sys,json,numpy as np,math
study,refs,pathscore,out=sys.argv[sys.argv.index('--')+1:]
d=json.load(open(study));r=json.load(open(refs))['benchy'];p=json.load(open(pathscore))
paths=p['straightPaths']+p['planePaths'];seg=np.array([(a,b) for q in paths for a,b in zip(q['Points'],q['Points'][1:])])
s=np.array([v['P'] for v in d['Seeds']['dyadic-ranked']]);result={}
for k in ['rear-roof','bottom-perimeter','cargo-rim','stern-relief']:
 v=np.array(r[k]);a=[];b=[]
 for q in np.array_split(v,max(1,math.ceil(len(v)/96))):
  ds=np.min(np.sum((q[:,None,:]-s)**2,axis=2),axis=1)
  x,y=seg[:,0],seg[:,1];w=y-x;t=np.clip(np.sum((q[:,None,:]-x)*w,axis=2)/np.maximum(np.sum(w*w,axis=1),1e-20),0,1)
  dp=np.min(np.sum((q[:,None,:]-x-w*t[:,:,None])**2,axis=2),axis=1)
  a.extend(np.sqrt(ds).tolist());b.extend(np.sqrt(np.minimum(ds,dp)).tolist())
 result[k]={'points':v.tolist(),'baseline':a,'combined':b}
json.dump({'refs':result,'straight':p['straightPaths'],'planes':p['planePaths'],'counts':d['ScaleCounts']},open(out,'w'))
