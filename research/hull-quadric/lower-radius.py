import numpy as np,json,sys
s,o=sys.argv[sys.argv.index('--')+1:]
d=json.load(open(s));rows=[]
for station in d['verticalSections']:
 x=station['x']
 if not -23.3<=x<14:continue
 options=[np.asarray(p) for p in station['paths'] if len(p)>10 and min(q[1] for q in p)>-.05 and min(q[2] for q in p)<.01]
 if len(options)==0:continue
 p=max(options,key=len)
 if p[0,2]>p[-1,2]:p=p[::-1]
 # Use geometric source chords, resample arc length densely near bottom.
 l=np.r_[0,np.cumsum(np.linalg.norm(np.diff(p,axis=0),axis=1))]
 s1=np.linspace(0,min(4,l[-1]),max(2,int(min(4,l[-1])/.02)+1));p=np.stack([np.interp(s1,l,p[:,k]) for k in range(3)],1)
 base=p[0,1:];q=p[:,1:]-base
 result={'x':x,'base':base.tolist(),'samples':q.tolist(),'fits':[]}
 for h in [.08,.15,.25,.5,1.0,2.0]:
  v=q[(q[:,1]>.003)&(q[:,1]<h)]
  if len(v)<5:continue
  y,z=v[:,0],v[:,1]
  # Center tangent to bottom plane at measured bottom boundary.
  rad=np.dot(2*z,y*y+z*z)/np.dot(2*z,2*z)
  e=abs(np.sqrt(y*y+(z-rad)**2)-rad)
  # Unconstrained circle center permits the profile to have been trimmed.
  Q=np.stack([2*y,2*z,np.ones(len(y))],1);cx,cz,c=np.linalg.lstsq(Q,y*y+z*z,rcond=None)[0];r=np.sqrt(max(0,c+cx*cx+cz*cz))
  ef=abs(np.linalg.norm(v-[cx,cz],axis=1)-r)
  result['fits'].append({'height':h,'tangent_radius':float(rad),'tangent_p95':float(np.percentile(e,95)),'free_center':[float(cx),float(cz)],'free_radius':float(r),'free_p95':float(np.percentile(ef,95)),'n':len(v)})
 rows.append(result)
for r in rows[::3]:
 print('x',r['x'],[(v['height'],round(v['tangent_radius'],3),round(v['tangent_p95'],4),round(v['free_radius'],3),round(v['free_p95'],4)) for v in r['fits']])
open(o,'w').write(json.dumps(rows,indent=2))
