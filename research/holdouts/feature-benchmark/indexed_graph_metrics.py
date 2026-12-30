#!/usr/bin/env python3
"""Grade sharp-edge graph topology on indexed OBJ + ABC-style labels.

Never weld positions: coincident vertices can belong to different shells.
This is a grading-only tool; labels are never used to select predicted edges.
Exact index metrics complement the existing distance-tolerant curve metrics.
Only reports aggregates, not geometry. Standard library only.
"""
import argparse
from collections import defaultdict, Counter
from math import cos, radians, dist, sqrt
import json
import re
import benchlib

def edge(a, b):
    return (min(a, b), max(a, b))

def incidence(verts, faces):
    normals, adj = [], defaultdict(list)
    for i, (a,b,c) in enumerate(faces):
        p,q,r = verts[a], verts[b], verts[c]
        u = [q[k]-p[k] for k in range(3)]
        v = [r[k]-p[k] for k in range(3)]
        n = [u[1]*v[2]-u[2]*v[1],u[2]*v[0]-u[0]*v[2],u[0]*v[1]-u[1]*v[0]]
        mag = sqrt(sum(x*x for x in n))
        normals.append(tuple(x/mag for x in n) if mag else None)
        for x,y in ((a,b),(b,c),(c,a)):
            if x != y: adj[edge(x,y)].append(i)
    return normals, adj

def crease_edges(normals, adj, angle):
    result = set()
    threshold = cos(radians(angle))
    for e, fs in adj.items():
        if len(fs)!=2: continue
        a,b = (normals[f] for f in fs)
        if a is not None and b is not None and sum(x*y for x,y in zip(a,b)) < threshold:
            result.add(e)
    return result

def truth_edges(path, mesh_edges, nverts, index_base):
    text = open(path, encoding="utf-8").read()
    body = re.search(r"(?ms)^curves:\s*\n(.*?)(?=^surfaces:|\Z)",text)
    if not body: raise ValueError("curves section missing")
    curves = []
    split_counts = Counter()
    for part in re.split(r"(?m)^- ",body.group(1)):
        if not re.search(r"(?m)^\s*sharp:\s*true\s*$",part): continue
        m = re.search(r"vert_indices:\s*\[(.*?)\]",part,re.S)
        if not m: raise ValueError("sharp curve missing indices")
        indices = [int(x) for x in re.findall(r"-?\d+",m.group(1))]
        if len(indices)<2: raise ValueError("sharp curve missing segments")
        curves.append(indices)
    if not curves: raise ValueError("no sharp curves found")
    def decode(base):
        segments = set()
        ends = Counter()
        for c in curves:
            v = [i-base for i in c]
            if any(i<0 or i>=nverts for i in v): return None
            for a,b in zip(v,v[1:]):
                if a==b: continue
                e = edge(a,b)
                if e not in mesh_edges: return None
                segments.add(e)
            if v[0]!=v[-1]:
                ends.update([v[0],v[-1]])
        return segments, ends
    if index_base=="auto":
        valid = [(base,decode(base)) for base in (0,1)]
        valid = [(base,d) for base,d in valid if d is not None]
        if len(valid)!=1: raise ValueError("ambiguous or invalid label index base; specify and verify explicitly")
        base,(segments,ends) = valid[0]
    else:
        base = int(index_base)
        decoded = decode(base)
        if decoded is None: raise ValueError("labeled pairs are not valid indexed mesh edges")
        segments,ends = decoded
    return segments,ends,base,len(curves)

def graph(edges):
    adjacent = defaultdict(set)
    for a,b in edges:
        adjacent[a].add(b);adjacent[b].add(a)
    deg = {v:len(ns) for v,ns in adjacent.items()}
    seen=set(); components=0
    for v in sorted(deg):
        if v in seen: continue
        components+=1;stack=[v];seen.add(v)
        while stack:
            for n in adjacent[stack.pop()]:
                if n not in seen: seen.add(n);stack.append(n)
    return deg, {"edges":len(edges),"vertices":len(deg),"components":components,
                 "cycle_rank":len(edges)-len(deg)+components,
                 "branches":sum(d>=3 for d in deg.values()),
                 "free_ends":sum(d==1 for d in deg.values())}

def evaluate(verts,truth,predicted):
    td,t = graph(truth); pd,p = graph(predicted)
    tb={v for v,d in td.items() if d>=3};pb={v for v,d in pd.items() if d>=3}
    def length(es): return sum(dist(verts[a],verts[b]) for a,b in sorted(es))
    both=truth & predicted; matched=tb & pb
    tp,pp,mm=length(truth),length(predicted),length(both)
    return {"truth":t,"predicted":p,
            "matched_edges":len(both),"exact_length_precision":mm/pp if pp else 0,
            "exact_length_recall":mm/tp if tp else 0,
            "matched_branches":len(matched),
            "exact_degree_branches":sum(td[v]==pd[v] for v in matched),
            "branch_precision":len(matched)/len(pb) if pb else 0,
            "branch_recall":len(matched)/len(tb) if tb else 0}

def main():
    ap=argparse.ArgumentParser(description=__doc__)
    ap.add_argument("obj"); ap.add_argument("labels")
    ap.add_argument("--index-base",choices=["auto","0","1"],default="auto")
    ap.add_argument("--angles",type=float,nargs="+",default=[20,30])
    a=ap.parse_args()
    verts,faces=benchlib.read_obj(a.obj)
    normals,adj=incidence(verts,faces)
    truth,ends,base,curves=truth_edges(a.labels,adj,len(verts),a.index_base)
    deg,t=graph(truth)
    out={"mesh_vertices":len(verts),"mesh_faces":len(faces),
         "label_index_base":base,"labeled_curves":curves,
         "degree_two_split_vertices":sum(deg.get(v)==2 for v in ends),
         "methods":{str(i):evaluate(verts,truth,crease_edges(normals,adj,i)) for i in a.angles}}
    print(json.dumps(out,indent=2,sort_keys=True))

if __name__=="__main__": main()
