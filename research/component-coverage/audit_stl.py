"""Independent audit of emitted binary STL topology (not an intersection certifier)."""
import argparse, collections, hashlib, json, pathlib, struct
import numpy as np
from scipy.sparse import coo_matrix
from scipy.sparse.csgraph import connected_components

DT=np.dtype([("normal","<f4",(3,)),("tri","<f4",(3,3)),("attr","<u2")])

def audit(p):
    raw=p.read_bytes()
    n,=struct.unpack_from("<I",raw,80)
    assert len(raw)==84+50*n and n>0, f"invalid STL length {p}"
    triangles=np.frombuffer(raw,dtype=DT,offset=84)["tri"].astype(np.float64)
    assert np.all(np.isfinite(triangles))
    verts,inv=np.unique(triangles.reshape(-1,3),axis=0,return_inverse=True)
    faces=inv.reshape(-1,3)
    lo,hi=verts.min(0),verts.max(0)
    extent=np.max(hi-lo)
    v=(verts-(lo+hi)/2)/(extent/100)
    ecount=collections.defaultdict(list)
    incidence=collections.defaultdict(list)
    for i,f in enumerate(faces):
        for a,b in zip(f,np.roll(f,-1)):
            ecount[(min(a,b),max(a,b))].append((i,a<b))
            incidence[a].append(i)
    boundary=sum(len(x)==1 for x in ecount.values())
    nonmanifold=sum(len(x)>2 for x in ecount.values())
    winding=sum(len(x)==2 and x[0][1]==x[1][1] for x in ecount.values())
    links=collections.defaultdict(set)
    for (a,b),rows in ecount.items():
        if len(rows)!=2: continue
        u,w=rows[0][0],rows[1][0]
        for p0 in (a,b):
            links[(p0,u)].add(w);links[(p0,w)].add(u)
    pinched=0
    for k,fs in incidence.items():
        f0=fs[0];seen={f0};queue=[f0]
        while queue:
            for j in links[(k,queue.pop())]:
                if j not in seen:seen.add(j);queue.append(j)
        pinched+=len(seen)!=len(set(fs))
    xyz=v[faces]
    degenerate=int(np.sum(np.linalg.norm(np.cross(xyz[:,1]-xyz[:,0],xyz[:,2]-xyz[:,0]),axis=1)<1e-7))
    duplicate=len(faces)-len(np.unique(np.sort(faces,axis=1),axis=0))
    graph=coo_matrix((np.ones(faces.size,dtype=np.uint8),(faces.ravel(),np.roll(faces,-1,axis=1).ravel())),shape=(len(verts),len(verts))).tocsr()
    components,_=connected_components(graph,directed=False)
    volume=float(np.sum(np.einsum('ij,ij->i',xyz[:,0],np.cross(xyz[:,1],xyz[:,2])))/6*(extent/100)**3)
    valid=boundary==nonmanifold==winding==pinched==degenerate==duplicate==0 and volume>0
    return {"file":p.name,"sha256":hashlib.sha256(raw).hexdigest(),"triangles":n,"vertices":len(verts),"components":components,"euler":len(verts)-len(ecount)+n,"boundary":boundary,"nonmanifold":nonmanifold,"winding":winding,"pinched":pinched,"degenerate":degenerate,"duplicate":duplicate,"signedVolume":volume,"bounds":[lo.tolist(),hi.tolist()],"closedTopology":bool(valid)}

def main():
    a=argparse.ArgumentParser();a.add_argument("output_dir",type=pathlib.Path);args=a.parse_args()
    root=args.output_dir;r=json.loads((root/"report.json").read_text())
    audit_rows=[]
    for p in sorted(root.glob("component-*.stl")):
        x=audit(p);assert x["closedTopology"] and x["components"]==1, str(x)
        audit_rows.append(x)
    assert len(audit_rows)==r["ValidComponents"]
    assert sum(x["triangles"] for x in audit_rows)==r["OutputTriangles"]
    joint=None
    if (root/"assembly.stl").exists():
        joint=audit(root/"assembly.stl")
        assert r["JointAssemblyValid"] and joint["closedTopology"] and joint["components"]==r["ComponentCount"],str(joint)
    else: assert not r["JointAssemblyValid"]
    print(json.dumps({"parts":audit_rows,"joint":joint}, default=lambda x:x.item() if isinstance(x,np.generic) else x))
if __name__=="__main__":main()
