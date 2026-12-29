"""Source-free replay of independent measured top/bottom guide fitting.
The pre-existing outer ledge and inner attachment stay exactly shared."""
import json,math,numpy as np,sys
from pathlib import Path
args=sys.argv[sys.argv.index('--')+1:] if '--' in sys.argv else []
base=args[0] if args else 'closed-cap-global-guide-before-side-correction.json'
out=args[1] if len(args)>1 else 'closed-cap-side-guide-replayed.json'
r=json.load(open('closed-rail-angular-recipe.json'));ns={'recipe':r,'np':np,'math':math,'json':json,'R':r['radius'],'pole':r['pole']};src=Path('replay-closed-rail.py').read_text();exec(src[src.index("P=recipe['profile']"):src.index('P,F,nodes=mesh')],ns)
bmat=ns['bmat'];fit=json.load(open(args[2] if len(args)>2 else 'side-cap-guide-correction-recipe.json'));lo,hi=fit['xLimits'];k=fit['knots'];c=np.array(fit['controls'])
def correction(x,i):
 u=np.clip((x-lo)/(hi-lo),0,1);q=bmat(u,k)@c[:,i];fade=fit['fadeMm'];f=np.clip(np.minimum((x-lo)/fade,(hi-x)/fade),0,1);f=f*f*(3-2*f);return q*f
C=json.load(open(base));B=np.array(C['vertices']).reshape(-1,C['ringSize'],3);sign=np.sign(B[:,7,1]);lower=sign*correction(B[:,7,0],0);upper=sign*correction(B[:,9,0],1)
v=B[:,3,:2]-B[:,0,:2];width=np.linalg.norm(v,axis=1);direction=v/np.maximum(width[:,None],1e-12);projection=direction[:,1]*lower;floor=np.minimum(fit['minimumLedgeWidthMm'],width*.85);bad=(width+projection<floor)&(abs(direction[:,1])>1e-8);lower[bad]=(floor[bad]-width[bad])/direction[bad,1]
for j in range(1,18):
 if j<=3:shift=lower*j/3
 elif j<=7:shift=lower
 elif j==8:shift=(lower+upper)/2
 elif j<=13:shift=upper
 else:shift=upper*(17-j)/4
 B[:,j,1]+=shift
C['vertices']=B.reshape(-1,3).tolist();Path(out).write_text(json.dumps(C,separators=(',',':')))
