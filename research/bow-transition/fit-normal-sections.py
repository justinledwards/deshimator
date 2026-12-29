import numpy as np,json,gzip,sys
src,regionfile,sectionfile,out=sys.argv[sys.argv.index('--')+1:]
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')])
T=np.frombuffer(open(src,'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(regionfile))['faceRegion'])
sec=json.load(open(sectionfile));y=np.array([s['y'] for s in sec])
rail=[]
for s in sec:
 p=np.array(s['segments']);idx=np.array(s['labels']);p=p[idx==322].reshape(-1,2)
 mx=p[:,0].max();rail.append([mx,s['y'],np.median(p[p[:,0]>mx-.01,1])])
rail=np.asarray(rail);print('rail guide',rail.tolist(),flush=True)
# Fit local second-degree guide around each sample for derivative; no global
# assumed symmetry except derivative X=0 at center for y=0.
rows=[]
def circ(P):
 c0=P.mean(0);q=P-c0
 c=np.linalg.lstsq(np.c_[2*q,np.ones(len(q))],(q*q).sum(1),rcond=None)[0];r=np.sqrt(max(0,c[2]+(c[:2]**2).sum()));return c[:2]+c0,r
for k,s in enumerate(sec):
 if k==0:tan=np.array([0,1,0.])
 else:
  near=np.argsort(abs(y-y[k]))[:min(5,len(y))]
  p=np.polyfit(y[near]-y[k],rail[near],2);tan=p[1]
 tan/=np.linalg.norm(tan);o=rail[k]
 # outward horizontal-ish and vertical-ish frame in true 3D normal plane.
 ex=np.array([1.,0,0]);ex-=tan*np.dot(tan,ex);ex/=np.linalg.norm(ex)
 ez=np.cross(ex,tan)
 if ez[2]<0:ez=-ez
 v=(T-o)@tan
 mask=(v.min(1)<0)&(v.max(1)>0)&(T[:,:,0].max(1)>15)&(T[:,:,2].max(1)>15)&np.isin(rid,[324,322,43,521,520,518,517,507,598,599])
 Q=T[mask];lab=rid[mask];v=v[mask];n=np.full((len(Q),2,3),np.nan);cnt=np.zeros(len(Q),int)
 for j in range(3):
  a,b=Q[:,j],Q[:,(j+1)%3];va,vb=v[:,j],v[:,(j+1)%3];ii=np.flatnonzero((va<0)!=(vb<0));t=-va[ii]/(vb[ii]-va[ii]);n[ii,cnt[ii]]=a[ii]+t[:,None]*(b[ii]-a[ii]);cnt[ii]+=1
 labs=lab[cnt==2];q=n[cnt==2];center=q.mean(1)
 local=(np.linalg.norm(center-o,axis=1)<4)
 q=q[local];labs=labs[local]
 P=np.stack([(q-o)@ex,(q-o)@ez],2)
 r=[]
 # Select hull blend by known region. Lower/upper round require near forward rail lip.
 for name,m in [('hull_to_rail',(labs==324)),('lower_round',(labs==322)&(P[:,:,0].mean(1)>-.25)&(P[:,:,1].mean(1)<.16)),('upper_round',(labs==322)&(P[:,:,1].mean(1)>1.10)&(P[:,:,0].mean(1)>-.65))]:
  pp=P[m];p=np.unique(pp.reshape(-1,2),axis=0)
  if len(p)<5:continue
  c,R=circ(p);e=abs(np.linalg.norm(pp.mean(1)-c,axis=1)-R)
  r.append({'name':name,'radius':float(R),'p95':float(np.percentile(e,95)),'n':len(pp)})
 rows.append({'y':float(y[k]),'guide':o.tolist(),'tangent':tan.tolist(),'fits':r})
 print('normal plane Y',y[k],[(v['name'],round(v['radius'],4),round(v['p95'],5)) for v in r],flush=True)
json.dump(rows,open(out,'w'),indent=2)
