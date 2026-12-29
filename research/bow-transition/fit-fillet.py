import json,numpy as np,sys
src,out=sys.argv[sys.argv.index('--')+1:]
d=json.load(open(src));rows=[]
def fit(p):
 a=p.mean(0);q=p-a
 X=np.c_[2*q,np.ones(len(q))];b=(q*q).sum(1);x=np.linalg.lstsq(X,b,rcond=None)[0]
 c=x[:2]+a;r=np.sqrt(max(0,x[2]+(x[:2]**2).sum()));return c,r
for sec in d:
 p=np.asarray(sec['segments']);ids=np.asarray(sec['labels']);r=[]
 for name,mask in [('hull_to_rail_blend',(ids==324)&(p[:,:,1].max(1)>23)),('lower_rail_round',(ids==322)&(p[:,:,0].mean(1)>29)&(p[:,:,1].mean(1)<26.05)&(p[:,:,1].mean(1)>25.68)),('upper_rail_round',(ids==322)&(p[:,:,0].mean(1)>29)&(p[:,:,1].mean(1)>27.19))]:
  q=p[mask]
  if len(q)<4:continue
  P=np.unique(q.reshape(-1,2),axis=0);P=P[np.argsort(P[:,1])]
  # Fit vertex set; independently verify edge-midpoint radial error.
  c,R=fit(P);mid=q.mean(1);e=np.abs(np.linalg.norm(mid-c,axis=1)-R)
  a=np.unwrap(np.arctan2(P[:,1]-c[1],P[:,0]-c[0]))
  r.append({'name':name,'n':len(q),'center':c.tolist(),'radius_mm':float(R),'p95_midpoint_mm':float(np.percentile(e,95)),'turn_deg':float(np.degrees(a.max()-a.min())),'z_min':float(P[:,1].min()),'z_max':float(P[:,1].max()),'x_min':float(P[:,0].min()),'x_max':float(P[:,0].max())})
 rows.append({'y':sec['y'],'fits':r})
 print('Y',sec['y'],[(p['name'],round(p['radius_mm'],4),round(p['p95_midpoint_mm'],5),round(p['turn_deg'],1)) for p in r],flush=True)
json.dump(rows,open(out,'w'),indent=2)
