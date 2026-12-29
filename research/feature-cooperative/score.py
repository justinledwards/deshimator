import sys,json,numpy as np,math
root,refs,out=sys.argv[sys.argv.index('--')+1:] if '--' in sys.argv else sys.argv[1:]
refs=json.load(open(refs));summary={}
for name,key in [('benchy-native','benchy'),('benchy-rotated','benchy')]:
 d=json.load(open(root+'/'+name+'.json'));paths=d['StraightPaths']+d['PlanePaths'];segs=[]
 for p in paths:
  pts=np.array(p['Points']);a,b=pts[0],pts[-1];v=b-a;t=np.clip(((pts-a)@v)/max(np.dot(v,v),1e-20),0,1)
  if np.linalg.norm(pts-a-v*t[:,None],axis=1).max()<=.025:pts=np.array([a,b])
  segs.extend(zip(pts,pts[1:]))
 seg=np.array(segs);variants={k:np.array([p['P'] for p in v]) for k,v in d['Seeds'].items() if 'residual' in k or k in ('dyadic-ranked','linear-ranked')};assert all(len(v)==1024 for v in variants.values())
 results={k:{} for k in variants}
 for group,points in refs[key].items():
  pts=np.array(points);ds=[];raw={k:[] for k in variants}
  for q in np.array_split(pts,max(1,math.ceil(len(pts)/128))):
   a,b=seg[:,0],seg[:,1];v=b-a
   t=np.clip(np.sum((q[:,None,:]-a)*v,axis=2)/np.maximum(np.sum(v*v,axis=1),1e-20),0,1)
   dp=np.min(np.sum((q[:,None,:]-a-v*t[:,:,None])**2,axis=2),axis=1)
   ds.extend(dp)
   for k,s in variants.items():
    dd=np.min(np.sum((q[:,None,:]-s)**2,axis=2),axis=1);raw[k].extend(dd)
  ds=np.array(ds)
  for k,x in raw.items():
   x=np.array(x);err=np.sqrt(np.minimum(x,ds));results[k][group]=[float(np.mean(err<=t)) for t in (.1,.25,.5,1)]
 summary[name]=results
 print(name,flush=True)
 for k,r in results.items():
  g=[v for n,v in r.items() if n!='all-sharp']
  print(k,[round(100*np.mean([x[i] for x in g]),1) for i in range(4)],flush=True)
json.dump(summary,open(out,'w'))
