"""Oblique similarity, facet permutation and unrelated tapered eccentric spacer."""
import numpy as np,sys
from pathlib import Path
T=np.dtype([('n','3f4'),('v','(3,3)f4'),('a','u2')])
def write(path,tri):
    d=np.zeros(len(tri),dtype=T)
    d['v']=tri
    n=np.cross(tri[:,1]-tri[:,0],tri[:,2]-tri[:,0])
    d['n']=n/np.maximum(np.linalg.norm(n,axis=1)[:,None],1.e-25)
    with open(path,'wb') as f:
        f.write(bytes(80)+len(d).to_bytes(4,'little'))
        d.tofile(f)
def fixture():
    t=np.linspace(0,2*np.pi,160,endpoint=False)
    def ring(r,z,dx=0.):
        return np.c_[r*np.cos(t)+dx,r*np.sin(t),np.full(len(t),z)]
    rings=[ring(12.,0.),ring(9.75,6.2),ring(3.125,6.2,1.7),ring(3.125,0.,1.7)]
    tri=[]
    for a,b in zip(rings,rings[1:]+rings[:1]):
        for i in range(len(t)):
            j=(i+1)%len(t)
            tri.extend([(a[i],a[j],b[j]),(a[i],b[j],b[i])])
    return np.array(tri)
def pose(q):
    u=np.array([1.,-4.,3.]);u/=np.linalg.norm(u)
    a=1.157
    return (np.cos(a)*q+np.sin(a)*np.cross(u,q)+(1-np.cos(a))*(q@u)[...,None]*u)*.375+[5.17,-4.21,3.09]
def shuffle(q):
    a=q[np.random.default_rng(1081).permutation(len(q))].copy()
    for i in range(3):a[i::3]=np.roll(a[i::3],i,axis=1)
    return a
if __name__=='__main__':
    out=Path(sys.argv[2]);out.mkdir(exist_ok=True)
    v=np.fromfile(sys.argv[1],dtype=T,offset=84)['v'].astype(float)
    write(out/'permuted.stl',shuffle(v))
    write(out/'oblique.stl',shuffle(pose(v)))
    write(out/'spacer.stl',shuffle(pose(fixture())))
