"""Source-free loft regeneration from fitted station coefficients and two guides.
No source mesh, source triangles, or stored dense mesh are used."""
import numpy as np,json,sys
def interp(xx,cc,x):
 i=max(0,min(len(xx)-2,np.searchsorted(xx,x)-1))
 h=xx[i+1]-xx[i];t=(x-xx[i])/h;a=max(0,i-1);b=min(len(xx)-1,i+2)
 m0=(cc[i+1]-cc[a])/(xx[i+1]-xx[a]);m1=(cc[b]-cc[i])/(xx[b]-xx[i])
 return (2*t**3-3*t*t+1)*cc[i]+(t**3-2*t*t+t)*h*m0+(-2*t**3+3*t*t)*cc[i+1]+(t**3-t*t)*h*m1
def eval_profile(recipe,x,t):
 xx=np.asarray(recipe['x']);guides=np.asarray(recipe['guides']);coeff=np.asarray(recipe['coefficients'])
 g=interp(xx,guides,x)
 lo,hi=recipe['aft_line_interval']
 if lo<=x<=hi:g[:2]=[np.polyval(recipe['aft_line'],x),0]
 if x>=recipe['stem_y_zero_from_x']:g[0]=0
 g[0]=max(0,g[0])
 c=interp(xx,coeff,x)
 Q=np.stack([t]+[t*(1-t)*np.polynomial.chebyshev.chebval(2*t-1,[0]*j+[1]) for j in range(recipe['degree']+1)],1)
 return np.stack([np.full(len(t),x),np.maximum(0,g[0]+(g[2]-g[0])*(t+Q@c)),g[1]+(g[3]-g[1])*t],1)
def generate(recipe,dx,n):
 xx=np.asarray(recipe['x'])
 xs=np.unique(np.r_[np.linspace(xx[0],xx[-1],int(np.ceil((xx[-1]-xx[0])/dx))+1),xx])
 u=np.linspace(0,1,n+1)
 pos=[];idx={};F=[]
 def add(p):
  # Exact symmetry seams are shared; each half has independent visible trim.
  k=tuple(np.round(p,10))
  if k not in idx:idx[k]=len(pos);pos.append(p.tolist())
  return idx[k]
 for sign in (1,-1):
  cells=[]
  for x in xs:
   p=eval_profile(recipe,x,u);p[:,1]*=sign
   cells.append([add(q) for q in p])
  for i in range(len(xs)-1):
   for j in range(n):
    a,b=cells[i][j:j+2];c,d=cells[i+1][j:j+2]
    ff=[[a,b,c],[b,d,c]]
    # Positive Y side outward from t-up and x-forward.
    if sign<0:ff=[v[::-1] for v in ff]
    F.extend(v for v in ff if len(set(v))==3)
 return {'position':pos,'faces':F,'x_stations':len(xs),'vertical_intervals':n}
if __name__=='__main__':
 inp,dx,n,out=sys.argv[sys.argv.index('--')+1:]
 d=json.load(open(inp));r=d.get('guide_recipe',d)
 o=generate(r,float(dx),int(n));open(out,'w').write(json.dumps(o,separators=(',',':')));print(len(o['position']),len(o['faces']))
