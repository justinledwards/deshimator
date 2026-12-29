# Independent boundary-adjacency graph on original triangle topology.
import numpy as np,sys,json,gzip,struct,collections,math,time
src,report,ledger,out=sys.argv[sys.argv.index('--')+1:]
raw=open(src,'rb').read();dt=np.dtype([('normal','<f4',(3,)),('vert','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(raw,dtype=dt,offset=84,count=struct.unpack_from('<I',raw,80)[0])['vert'].astype(float)
D=json.load(gzip.open(report));rid=np.array(D['faceRegion'],int);L=json.load(open(ledger))
V,idx=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);F=idx.reshape(-1,3)
N=np.cross(T[:,1]-T[:,0],T[:,2]-T[:,0]);area=np.linalg.norm(N,axis=1)*.5;N/=np.maximum(2*area[:,None],1e-20)
valid=(area>1e-10)&(rid>=0);ids=np.flatnonzero(valid);f=F[ids]
# stable welded topology incidence
E=np.sort(np.stack((f,np.roll(f,-1,axis=1)),axis=2).reshape(-1,2),axis=1);face=np.repeat(ids,3);order=np.lexsort((E[:,1],E[:,0]));E=E[order];face=face[order]
start=np.r_[0,np.flatnonzero(np.any(E[1:]!=E[:-1],axis=1))+1,len(E)]
cnt=np.diff(start);j=start[:-1][cnt==2];a,b=face[j],face[j+1];different=rid[a]!=rid[b];a,b,j=a[different],b[different],j[different]
pairs=np.sort(np.stack([rid[a],rid[b]],axis=1),axis=1);length=np.linalg.norm(V[E[j,1]]-V[E[j,0]],axis=1);angle=np.degrees(np.arccos(np.clip(np.sum(N[a]*N[b],axis=1),-1,1)))
o=np.lexsort((pairs[:,1],pairs[:,0]));pairs,length,angle,j=pairs[o],length[o],angle[o],j[o]
regions={r['id']:r for r in D['regions']};rows={r['feature_id']:r for r in L['rows']}
def unit(v):
 v=np.asarray(v,float);return v/np.linalg.norm(v)
def compatible(a,b):
 if a['surface']!=b['surface'] or a['surface'] not in ('plane','cylinder','cone','torus'):return False,None,None,None
 m1,m2=a.get('model'),b.get('model')
 if not m1 or not m2:return False,None,None,None
 u=unit(m1['axis']);v=unit(m2['axis']);dot=float(u@v);sgn=1 if dot>=0 else -1;ang=float(np.degrees(np.arccos(np.clip(abs(dot),-1,1))))
 delta=np.array(m2['origin'])-np.array(m1['origin'])
 if a['surface']=='plane':dist=abs(float(delta@u));return ang<=.25 and dist<=.025,ang,dist,None
 dist=float(np.linalg.norm(np.cross(delta,u)));radius=abs(m1['radius']-m2['radius'])
 if a['surface']=='cylinder':return ang<=.25 and dist<=.025 and radius<=.025,ang,dist,radius
 if a['surface']=='cone':
  slope1=m1['slope'];slope2=sgn*m2['slope'];radius=abs(m1['radius']+slope1*float(delta@u)-m2['radius'])
  return ang<=.25 and dist<=.025 and radius<=.025 and abs(slope1-slope2)<.002,ang,dist,radius
 dist=float(np.linalg.norm(delta));return ang<=.25 and dist<=.025 and radius<=.025 and abs(m1['majorRadius']-m2['majorRadius'])<=.025,ang,dist,radius
def quant(a,w,q):
 i=np.argsort(a);return float(a[i[min(len(i)-1,np.searchsorted(np.cumsum(w[i]),q*np.sum(w)))]] )
starts=np.r_[0,np.flatnonzero(np.any(pairs[1:]!=pairs[:-1],axis=1))+1,len(pairs)]
rels=[]
for a,b in zip(starts,starts[1:]):
 v,w=map(int,pairs[a]);l=length[a:b];an=angle[a:b];L0=l.sum();m=quant(an,l,.5);p95=quant(an,l,.95);sharp=float(l[an>=25].sum()/L0);tangent=float(l[an<=5].sum()/L0)
 same,axis,off,radius=compatible(regions[v],regions[w])
 typ='smooth_tangent' if tangent>=.9 else 'sharp_crease' if sharp>=.9 else 'mixed_transition'
 rels.append(dict(feature_a=v,feature_b=w,surface_a=regions[v]['surface'],surface_b=regions[w]['surface'],interface_length_mm=float(L0),shared_mesh_edges=int(b-a),median_dihedral_degrees=m,p95_dihedral_degrees=p95,tangent_length_fraction=tangent,sharp_length_fraction=sharp,interface_kind=typ,same_support_candidate=same,axis_angle_degrees=axis,support_offset_mm=off,radius_difference_mm=radius,solved_a_pct=100*rows[v]['solved_area_mm2']/max(rows[v]['source_area_mm2'],1e-20),solved_b_pct=100*rows[w]['solved_area_mm2']/max(rows[w]['source_area_mm2'],1e-20)))
# Greedy union candidates only. Actual merged recipes still need validation.
parent={k:k for k in regions}
def root(x):
 while parent[x]!=x:x=parent[x]
 return x
for e in rels:
 if e['same_support_candidate'] and e['interface_kind']=='smooth_tangent':
  a,b=root(e['feature_a']),root(e['feature_b']);parent[max(a,b)]=min(a,b)
groups=collections.defaultdict(list)
for i in sorted(parent):groups[root(i)].append(i)
merge=[g for g in groups.values() if len(g)>1]
stats=collections.defaultdict(lambda:[0,0.])
for e in rels:z=stats[e['interface_kind']];z[0]+=1;z[1]+=e['interface_length_mm']
print('adjacent pairs',len(rels),'interface length',sum(e['interface_length_mm'] for e in rels),dict(stats))
print('same support candidates',sum(e['same_support_candidate'] for e in rels),'merge groups',len(merge),merge)
json.dump({'nodes':len(regions),'edges':rels,'candidate_merge_groups':merge,'summary':dict(stats),'single_incidence_edges':int((cnt==1).sum()),'nonmanifold_incidence_edges':int((cnt>2).sum())},open(out,'w'),sort_keys=True,separators=(',',':'))
