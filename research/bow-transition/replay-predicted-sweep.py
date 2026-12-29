import json,sys,numpy as np
from pathlib import Path
args=sys.argv[sys.argv.index("--")+1:]
d=json.load(open(args[0]));R=d["radius"]
def interp(ys,vs,z):
 i=np.clip(np.searchsorted(ys,z)-1,0,len(ys)-2);h=ys[i+1]-ys[i];t=(z-ys[i])/h
 a=max(0,i-1);b=min(len(ys)-1,i+2)
 m0=(vs[i+1]-vs[a])/(ys[i+1]-ys[a]);m1=(vs[b]-vs[i])/(ys[b]-ys[i])
 # Reflection makes the X/Z derivatives zero at the stem for all vectors.
 if i==0:
  m0=m0.copy();m0[[0,2,3,5,6,8,9]]=0
 return (2*t**3-3*t*t+1)*vs[i]+(t**3-2*t*t+t)*h*m0+(-2*t**3+3*t*t)*vs[i+1]+(t**3-t*t)*h*m1
def arc(ys,vs,z,n=17):
 k=interp(ys,vs,z);c,e,f,t=k[:3],k[3:6],k[6:9],k[9]
 e/=np.linalg.norm(e);f-=e*np.dot(e,f);f/=np.linalg.norm(f)
 t=np.linspace(0,t,n)
 return c+R*(np.cos(t[:,None])*e+np.sin(t[:,None])*f)
def mesh(ys,vs,ns,na):
 Z=np.linspace(ys[0],ys[-1],ns);P=np.array([arc(ys,vs,z,na) for z in Z]);N=P.shape[1]
 F=[]
 for i in range(len(Z)-1):
  for j in range(N-1):
   a=i*N+j;b=a+N;F.extend([(a,b,b+1),(a,b+1,a+1)])
 return P.reshape(-1,3),np.array(F)

P,F=mesh(np.array(d["ys"]),np.array(d["controls"]),d["longitudinalSamples"],d["angularSamples"])
Path(args[1]).write_text(json.dumps({"vertices":P.tolist(),"faces":F.tolist()},separators=(",",":")))
