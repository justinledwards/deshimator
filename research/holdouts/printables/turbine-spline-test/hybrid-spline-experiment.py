"""Cubic profile splines with conservative piecewise-linear axial lofting.
Learned rotational axis and order, not user-selected planes. Source-free replay.
"""
import argparse,json,time,zlib,struct
from pathlib import Path
import numpy as np
import importlib.util
spec=importlib.util.spec_from_file_location('tensor',Path(__file__).with_name('tensor-spline-experiment.py'));tensor=importlib.util.module_from_spec(spec);spec.loader.exec_module(tensor)
loft=tensor.loft
def fit(d,tol,maxcontrols,q):
 P=np.asarray(d['controls']);U=np.asarray(d['u'],float)
 rad=np.linalg.norm(P,axis=2);spread=np.ptp(rad,axis=1)
 ring=spread<.05
 wall=float(np.median(rad[ring].mean(1)-np.asarray(d['innerRadius'])[ring])) if np.any(ring) else 0.
 # A blade shrinks into the shaft near its ends. A cubic fit to nearly
 # coincident local controls can invert here. Retain the measured piecewise
 # curve ONLY on low-excursion rows and their immediate neighbors.
 bad=np.where(spread<max(.05,2*wall))[0]
 bad=np.unique(np.clip(np.r_[bad,bad-1,bad+1],0,len(P)-1))
 F=np.round(P[bad]/.00001).astype(np.int32)
 FD=np.diff(np.diff(F,axis=1,prepend=np.zeros_like(F[:,:1])),axis=0,prepend=np.zeros_like(F[:1]))
 # The fallback is still curve controls, not original triangles.

 K,C,e,m=tensor.fit_axis(U,P.transpose(1,0,2),tol*.30,maxcontrols,8,99.5)
 C=C.transpose(1,0,2)
 d={k:d[k]for k in ('frame','center','symmetry','innerPhase','fitTolerance','x','innerRadius','u')}
 Q=np.round(C/q).astype(np.int32)
 D=np.diff(np.diff(Q,axis=1,prepend=np.zeros_like(Q[:,:1])),axis=0,prepend=np.zeros_like(Q[:1]))
 dt='<i2' if np.max(abs(D))<32768 else '<i4'
 d|={'fallbackRows':bad.tolist(),'fallbackShape':F.shape,'fallbackQuantization':.00001,'kind':'cubic-sector-profile-linear-loft-v2','profileKnots':K.tolist(),'shape':Q.shape,'dtype':dt,'quantization':q,'fitP95':e,'fitMax':m}
 m=json.dumps(d,separators=(',',':')).encode();return b'DSCUB2\x00\x00'+zlib.compress(struct.pack('<I',len(m))+m+D.astype(dt).tobytes()+FD.astype('<i4').tobytes(),9)
def replay(b,out):
 if b[:8]!=b'DSCUB2\x00\x00':raise ValueError('invalid cubic sector')
 a=zlib.decompress(b[8:]);n=struct.unpack_from('<I',a)[0];d=json.loads(a[4:4+n])
 count=int(np.prod(d['shape']));deltaBytes=count*np.dtype(d['dtype']).itemsize
 D=np.frombuffer(a[4+n:4+n+deltaBytes],dtype=d['dtype']).astype(np.int32).reshape(d['shape'])
 FD=np.frombuffer(a[4+n+deltaBytes:],dtype='<i4').reshape(d['fallbackShape'])
 C=np.cumsum(np.cumsum(D,axis=0),axis=1)*d['quantization']
 U=np.array(d['u'],float);K=np.array(d['profileKnots'])
 P=np.einsum('abk,jb->ajk',C,tensor.basis(U,K),optimize=True)
 P[d['fallbackRows']]=np.cumsum(np.cumsum(FD,axis=0),axis=1)*d['fallbackQuantization']
 print('low-excursion fallback rows',len(d['fallbackRows']))
 s=(P[:,0]+P[:,-1]@loft.rot(-2*np.pi/d['symmetry']).T)/2;P[:,0]=s;P[:,-1]=s@loft.rot(2*np.pi/d['symmetry']).T
 d['controls']=P.tolist();print('true cubic profile controls',C.shape[1],'axial profiles',len(C),'recipe bytes',len(b),'fitP95',d['fitP95'],'fitMax',d['fitMax'])
 return loft.replay(d,out)
if __name__=='__main__':
 p=argparse.ArgumentParser();p.add_argument('--chart');p.add_argument('--recipe',required=True);p.add_argument('--stl',required=True);p.add_argument('--tol',type=float,default=.1);p.add_argument('--controls',type=int,default=120);p.add_argument('--q',type=float,default=.005);a=p.parse_args();t=time.time()
 if a.chart:b=fit(json.loads(Path(a.chart).read_text()),a.tol,a.controls,a.q);Path(a.recipe).write_bytes(b)
 else:b=Path(a.recipe).read_bytes()
 print('triangles',replay(b,a.stl),'elapsed',time.time()-t)
