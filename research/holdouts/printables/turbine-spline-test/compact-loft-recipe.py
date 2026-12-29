"""Encode and regenerate a measured symmetry-sector piecewise spline loft.
Only fitted controls and parameters are stored, never raw triangles.
"""
import argparse,json,zlib,struct,base64,time
from pathlib import Path
import numpy as np
import importlib.util
spec=importlib.util.spec_from_file_location("loft",Path(__file__).with_name("symmetry-loft-experiment.py"));loft=importlib.util.module_from_spec(spec);spec.loader.exec_module(loft)
MAGIC=b'DSLFT1\x00\x00'
def pack(d,q):
 P=np.round(np.array(d['controls'])/q).astype(np.int32)
 # Two-dimensional prediction: encode only local change in neighboring
 # control gradients, with exact reversible delta arithmetic.
 D=np.diff(np.diff(P,axis=1,prepend=np.zeros_like(P[:,:1])),axis=0,prepend=np.zeros_like(P[:1]))
 maxq=np.max(abs(D));dtype='<i2' if maxq<32768 else '<i4'
 meta={k:d[k]for k in ('frame','center','symmetry','innerPhase','fitTolerance')}
 meta|={'kind':'quantized-sector-spline-loft-v1','shape':P.shape,'q':q,'dtype':dtype,'x':d['x'],'u':d['u'],'innerRadius':d['innerRadius']}
 b=json.dumps(meta,separators=(',',':')).encode()
 return MAGIC+zlib.compress(struct.pack('<I',len(b))+b+D.astype(dtype).tobytes(),9)
def unpack(data):
 if not data.startswith(MAGIC):raise ValueError('unexpected loft format')
 b=zlib.decompress(data[len(MAGIC):]);n=struct.unpack_from('<I',b)[0];d=json.loads(b[4:4+n])
 D=np.frombuffer(b[4+n:],dtype=d['dtype']).astype(np.int32).reshape(d['shape'])
 P=np.cumsum(np.cumsum(D,axis=0),axis=1)*d['q']
 a=(P[:,0]+P[:,-1]@loft.rot(-2*np.pi/d['symmetry']).T)/2;P[:,0]=a;P[:,-1]=a@loft.rot(2*np.pi/d['symmetry']).T
 d['controls']=P.tolist();return d
if __name__=='__main__':
 p=argparse.ArgumentParser();p.add_argument('--chart');p.add_argument('--recipe',required=True);p.add_argument('--stl',required=True);p.add_argument('--q',type=float,default=.005);a=p.parse_args();t=time.time()
 if a.chart:
  data=pack(json.loads(Path(a.chart).read_text()),a.q);Path(a.recipe).write_bytes(data)
 else:data=Path(a.recipe).read_bytes()
 d=unpack(data);print('recipe bytes',len(data),'triangles',loft.replay(d,a.stl),'seconds',time.time()-t)
