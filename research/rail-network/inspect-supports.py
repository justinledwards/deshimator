import os
import json,gzip,numpy as np
from pathlib import Path
report=json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))))
for a in report['regions']:
 if a['surface']!='plane':continue
 n=np.array(a['model']['axis'])
 if abs(abs(n@np.array([.2873479,0,-.957826]))-1)<.00001:
  print(a['id'],a['area'],np.round(a['model']['origin'],3),np.dot(n,a['model']['origin']),np.round(n,5),np.round(a['min'],2),np.round(a['max'],2))
