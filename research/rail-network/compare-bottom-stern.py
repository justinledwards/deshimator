import json,numpy as np,math
from pathlib import Path
exec(Path('stern-aware-hull.py').read_text().split("if __name__=='__main__':")[0])
P=np.array(json.load(open('bottom-contact-paths.json'))[0]['points']);P=P[(P[:,0]<-19.5)&(P[:,1]>=0)]
a=np.arctan2(P[:,1],P[:,0]-pole);actual=np.hypot(P[:,0]-pole,P[:,1])
spline=bmat(abs(a)/math.pi,B0['knots'])@np.array(B0['controls']);analytic=stern_r(a,np.zeros(len(a)))
def stat(e):return {'p95':float(np.percentile(abs(e),95)),'max':float(max(abs(e))),'rms':float(np.sqrt(np.mean(e*e)))}
print('bottom aft spline',stat(spline-actual),'analytic corner',stat(analytic-actual),flush=True)
# Quantify slope oscillations on the rear run. At transition, true curvature
# changes, so compare both methods directly with measured radial edge
# distances rather than label a visually smooth curve as accurate.
print('where largest spline errors',[(P[i].tolist(),float((spline-actual)[i])) for i in np.argsort(-abs(spline-actual))[:8]],flush=True)
Path('bottom-stern-comparison.json').write_text(json.dumps({'spline':stat(spline-actual),'analytic':stat(analytic-actual)},indent=2))
