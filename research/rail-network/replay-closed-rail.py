import sys,json,numpy as np,math
from pathlib import Path
args=sys.argv[sys.argv.index("--")+1:]
recipe=json.load(open(args[0]));R=recipe["radius"];pole=recipe["pole"]
P=recipe['profile'];Q0=np.array(P['rearCenter']);Rb=P['rearRadius'];m1,b1=P['ramp'];m2,b2=P['bow'];rr=P['blendRadius'];C1,C2=np.array(P['blendCenters']);P0,P1,P2,P3=np.array(P['tangencies'])
def top(x):
 if x<P0[0]:return Q0[1]-math.sqrt(max(0,Rb*Rb-(x-Q0[0])**2))
 if x<P1[0]:return C1[1]-math.sqrt(max(0,rr*rr-(x-C1[0])**2))
 if x<P2[0]:return m1*x+b1
 if x<P3[0]:return C2[1]+math.sqrt(max(0,rr*rr-(x-C2[0])**2))
 return m2*x+b2
def slope(x):
 if x<P0[0]:return (x-Q0[0])/math.sqrt(max(1e-12,Rb*Rb-(x-Q0[0])**2))
 if x<P1[0]:return (x-C1[0])/math.sqrt(max(1e-12,rr*rr-(x-C1[0])**2))
 if x<P2[0]:return m1
 if x<P3[0]:return -(x-C2[0])/math.sqrt(max(1e-12,rr*rr-(x-C2[0])**2))
 return m2
X=np.linspace(-30,31.5,14001);Z=np.array([top(x) for x in X]);M=np.array([slope(x) for x in X]);N=np.sqrt(1+M*M)
OX=X+(1.7+R)*M/N;OZ=Z-(1.7+R)/N
SX=X+1.7*M/N;SZ=Z-1.7/N
assert np.all(np.diff(OX)>0)
def bmat(t,k,p=3):
 t=np.atleast_1d(t);K=np.array([0.]*(p+1)+list(k)+[1.]*(p+1));n=len(K)-1
 B=np.zeros((len(t),n))
 for j in range(n):B[:,j]=(t>=K[j])&(t<K[j+1])
 for d in range(1,p+1):
  Q=np.zeros((len(t),n-d))
  for j in range(n-d):
   if K[j+d]>K[j]:Q[:,j]+=(t-K[j])/(K[j+d]-K[j])*B[:,j]
   if K[j+d+1]>K[j+1]:Q[:,j]+=(K[j+d+1]-t)/(K[j+d+1]-K[j+1])*B[:,j+1]
  B=Q
 B[t>=1]=0;B[t>=1,-1]=1
 return B
def geometry(phi,row,na):
 t=np.abs(phi)/math.pi;rad=bmat(t,row['radial_knots'])@np.array(row['radial_controls'])
 x=pole+rad*np.cos(phi);y=rad*np.sin(phi);z=np.interp(x,OX,OZ);C=np.c_[x,y,z]
 eps=1e-5;lo=(phi-eps+math.pi)%(2*math.pi)-math.pi;hi=(phi+eps+math.pi)%(2*math.pi)-math.pi
 def xy(phi):
  r=bmat(np.abs(phi)/math.pi,row['radial_knots'])@np.array(row['radial_controls'])
  x=pole+r*np.cos(phi);return x,r*np.sin(phi),np.interp(x,OX,OZ)
 T=np.stack(xy(lo),1)-np.stack(xy(hi),1);T/=np.maximum(np.linalg.norm(T,axis=1),1e-12)[:,None]
 m=np.interp(x,OX,M);E=np.c_[-m,np.zeros(len(x)),np.ones(len(x))];E/=np.linalg.norm(E,axis=1)[:,None]
 F=np.cross(T,E);F/=np.maximum(np.linalg.norm(F,axis=1),1e-12)[:,None]
 a=(bmat(t,row['angle_knots'])@np.array(row['angle_controls']))[:,None]*np.linspace(1,0,na)[None,:]
 return C[:,None]+R*(np.cos(a)[:,:,None]*E[:,None]+np.sin(a)[:,:,None]*F[:,None])
def mesh(row,ns,na):
 phi=np.linspace(math.pi,-math.pi,ns,endpoint=False)
 # Adaptive sampling of actual generated arcs, with exact shared wrap.
 # Add angular knots and recursively enforce maximum midpoint deviation.
 def pt(a):return geometry(np.atleast_1d(a),row,na)[0]
 def subdiv(a,b,A,B,depth=0):
  m=(a+b)/2;M=pt(m);err=np.linalg.norm(M-(A+B)/2,axis=1).max()
  if depth<10 and err>.012:return subdiv(a,m,A,M,depth+1)[:-1]+subdiv(m,b,M,B,depth+1)
  return [a,b]
 nodes=[]
 for a,b in zip(np.r_[phi,-math.pi][:-1],np.r_[phi,-math.pi][1:]):nodes+=subdiv(a,b,pt(a),pt(b))[:-1]
 P=geometry(np.array(nodes),row,na).reshape(-1,3);F=[];ns=len(nodes)
 for i in range(ns):
  j=(i+1)%ns
  for k in range(na-1):
   a=i*na+k;b=j*na+k;F.extend([(a,b,b+1),(a,b+1,a+1)])
 return P,np.array(F),nodes

P,F,nodes=mesh(recipe,recipe["ni"],recipe["na"])
Path(args[1]).write_text(json.dumps({"vertices":P.tolist(),"faces":F.tolist()},separators=(",",":")))
