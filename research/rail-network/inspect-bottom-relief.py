import os
import numpy as np,json,gzip
from pathlib import Path
D=json.load(open('../surface-ledger/feature-surface-adjacency.json'));R=json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))));edges=[x for x in D['edges'] if 104 in [x['feature_a'],x['feature_b']]]
for e in sorted(edges,key=lambda x:-x['interface_length_mm'])[:28]:
 id=e['feature_a'] if e['feature_b']==104 else e['feature_b'];r=R['regions'][id];print(id,round(e['interface_length_mm'],4),r['surface'],round(r['area'],4),np.round(r['min'],3),np.round(r['max'],3))
