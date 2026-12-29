import os,json,gzip,numpy as np
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
D=json.load(open('auto-projected-operations-socket.json'));s=D['Sockets'][0];o=np.array(s['Origin']);axis=np.array(s['Axis']);dt=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion'])
def bvh(k):
 d=json.load(open('native-projected-sockets/'+str(s['BoreRegion'])+'-'+k+'.json'));return BVHTree.FromPolygons([Vector(p)for p in d['vertices']],d['faces'],all_triangles=True)
A=bvh('sleeve');B=bvh('bore');rng=np.random.default_rng(12)
def sample(T,n):
 a=np.linalg.norm(np.cross(T[:,1]-T[:,0],T[:,2]-T[:,0]),axis=1);i=rng.choice(len(T),n,p=a/a.sum());u=np.sqrt(rng.random(n));v=rng.random(n);return T[i,0]*(1-u[:,None])+T[i,1]*(u*(1-v))[:,None]+T[i,2]*(u*v)[:,None]
def stats(p,tree):
 e=np.array([tree.find_nearest(Vector(q))[3]for q in p]);return {'n':len(e),'p95':float(np.percentile(e,95)), 'max':float(max(e)), 'within0p01':float(np.mean(e<=.01))}
outer=sample(T[np.isin(rid,s['OuterRegions'])],16000);bore=sample(T[np.isin(rid,[s['BoreRegion'],s['StopPlane']])],16000)
P=T[np.isin(rid,s['LipRegions'])];q=P-o;t=q@axis;r=np.linalg.norm(q-t[:,:,None]*axis,axis=2);mask=np.all((t>s['LipStart']-.025)&(t<s['BoreMax']+.003)&(r>s['BoreRadius']-.003)&(r<s['OuterRadius']+.004),axis=1);lip=sample(P[mask],12000)
result={'outer':stats(outer,A),'boreAndBlindFloor':stats(bore,B),'lip':stats(lip,A),'notes':'Independent source samples validate observed sleeve/lip and full cutter. The positive blank is not yet trimmed/unioned to native hull.'};print(result,flush=True);Path('native-socket-validation.json').write_text(json.dumps(result,indent=2))
