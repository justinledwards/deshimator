#!/usr/bin/env python3
"""Exercise the real Deshimator executable and its local HTTP API, not mocked handlers."""
import argparse
import base64
import collections
import gzip
import http.client
import json
import math
import os
from pathlib import Path
import socket
import struct
import subprocess
import tempfile
import time

ROOT = Path(__file__).resolve().parents[2]
VERTICES = [(0,0,0),(1,0,0),(1,1,0),(0,1,0),(0,0,1),(1,0,1),(1,1,1),(0,1,1)]
FACES = [(0,3,2),(0,2,1),(4,5,6),(4,6,7),(0,1,5),(0,5,4),
         (3,7,6),(3,6,2),(0,4,7),(0,7,3),(1,2,6),(1,6,5)]


def require(condition, message):
    if not condition:
        raise AssertionError(message)


def box_stl(faces=FACES):
    return bytes(80) + struct.pack("<I", len(faces)) + b"".join(
        struct.pack("<12fH", 0,0,0, *(x for i in face for x in VERTICES[i]), 0) for face in faces)


def ascii_stl():
    return ("solid box\n" + "".join(
        "facet normal 0 0 0\nouter loop\n" +
        "".join(f"vertex {x} {y} {z}\n" for x,y,z in (VERTICES[i] for i in face)) +
        "endloop\nendfacet\n" for face in FACES) + "endsolid box\n").encode()


def fixtures(directory):
    directory.mkdir()
    vertices = "".join(f"{x} {y} {z}\n" for x,y,z in VERTICES)
    obj = "".join("v " + v + "\n" for v in vertices.splitlines()) + "".join(
        "f " + " ".join(str(i+1) for i in face) + "\n" for face in FACES)
    ply = ("ply\nformat ascii 1.0\nelement vertex 8\nproperty float x\nproperty float y\nproperty float z\n"
           "element face 12\nproperty list uchar int vertex_indices\nend_header\n" +
           vertices + "".join("3 " + " ".join(map(str,face)) + "\n" for face in FACES))
    scan = {"Position":[x for v in VERTICES for x in v], "Index":[i for face in FACES for i in face]}
    items = {"box.obj":obj.encode(), "box.ply":ply.encode(), "box.json":json.dumps(scan).encode(),
             "box_bin.stl":box_stl(), "box_ascii.stl":ascii_stl()}
    for name, payload in items.items():
        (directory/name).write_bytes(payload)
    (directory/"ignore.txt").write_text("not a mesh")
    return items


def verify_box(raw):
    """Independent simple-fixture audit of actual binary STL, not a solver report."""
    require(len(raw)>=84, "truncated STL")
    n, = struct.unpack_from("<I", raw, 80)
    require(n == 12 and len(raw) == 84 + 50*n, f"unexpected triangle count/length: {n}/{len(raw)}")
    edges, directed = collections.Counter(), collections.Counter()
    vertices = set()
    volume = 0.0
    for i in range(n):
        vals = struct.unpack_from("<12fH", raw, 84+50*i)
        p = [tuple(vals[3+3*j:6+3*j]) for j in range(3)]
        require(all(math.isfinite(x) for v in p for x in v), "nonfinite STL")
        require(len(set(p)) == 3, "degenerate triangle")
        vertices.update(p)
        a,b,c = p
        volume += (a[0]*(b[1]*c[2]-b[2]*c[1]) + a[1]*(b[2]*c[0]-b[0]*c[2]) + a[2]*(b[0]*c[1]-b[1]*c[0]))/6
        for u,v in zip(p,p[1:]+p[:1]):
            edges[tuple(sorted((u,v)))]+=1
            directed[(u,v)]+=1
    require(len(vertices)==8 and len(edges)==18, "wrong box topology")
    require(all(c==2 for c in edges.values()), "nonmanifold or open edge")
    require(all(directed[(u,v)]==1 and directed[(v,u)]==1 for u,v in edges), "inconsistent winding")
    require(all(min(math.dist(v, target) for target in VERTICES) < 1e-6 for v in vertices) and all(min(math.dist(v,target) for v in vertices)<1e-6 for target in VERTICES) and abs(volume-1)<1e-6, f"wrong coordinates or signed volume: {vertices}, {volume}")


def coverage_union(paths):
    blocks = {}
    for path in paths:
        for line in path.read_text().splitlines()[1:]:
            location, count, hits = line.rsplit(" ", 2)
            count, hits = int(count), int(hits)
            previous = blocks.get(location)
            if previous is not None and previous[0] != count:
                raise AssertionError("incompatible coverage block: " + location)
            blocks[location] = (count, bool(hits) or bool(previous and previous[1]))
    for package in ("deshimator/cmd/deshimator", "deshimator/solver"):
        matching = [v for k,v in blocks.items() if k.rsplit("/",1)[0] == package]
        total = sum(n for n,_ in matching)
        covered = sum(n for n,hit in matching if hit)
        require(total > 0, f"missing coverage data: {package}")
        print(f"Combined unit + real CLI {package}: {100*covered/total:.1f}% ({covered}/{total} statements)")


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--combined",action="store_true",help="Also run Go unit tests and report the union of covered statement blocks")
    args=parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="deshimator-cli-qa-") as name:
        work = Path(name)
        source = work/"input"
        items = fixtures(source)
        cover = work/"coverage"
        cover.mkdir()
        binary = work/("deshimator.exe" if os.name=="nt" else "deshimator")
        subprocess.run(["go","build","-cover","-coverpkg=./...","-o",str(binary),"./cmd/deshimator"],cwd=ROOT,check=True)
        env = dict(os.environ,GOCOVERDIR=str(cover))
        passed = 0

        def command(*args, code=0):
            nonlocal passed
            run = subprocess.run([str(binary),*map(str,args)],env=env,cwd=work,capture_output=True,timeout=60)
            require(run.returncode==code, f"{args}: exit {run.returncode}, wanted {code}\n{run.stdout.decode(errors='replace')}{run.stderr.decode(errors='replace')}")
            passed += 1
            return run

        def report(prefix):
            return json.loads(Path(str(prefix)+"-report.json").read_text())

        command("help")
        command("not-a-command",code=1)
        command("pack",code=1)
        command("pack","-definitely-not-a-flag",code=2)

        for filename in items:
            prefix = work/("pack-"+filename)
            command("pack","-in",source/filename,"-out",prefix,"-source-detail","-target",12,"-detail",1024,"-goal-units",.01)
            r = report(prefix)
            require(r["GeometryPassed"] and r["TargetMet"] and not r["Reduced"] and not r["Accepted"] and not r["SourceFree"], f"{filename}: failed source-derived gates: " + str({k:r.get(k) for k in ("GeometryPassed","TargetMet","Accepted","SourceFree","ReferenceDefective","SourceUnitGoal","SourceUnitsP95","Warnings","Input","Output","Validation")}))
            verify_box(Path(str(prefix)+".stl").read_bytes())
            require(not Path(str(prefix)+".dsh.gz").exists(), "source-derived result falsely emitted recipe")

        batch = work/"batch"
        command("batch","-in",source,"-out",batch,"-source-detail","-target",12,"-detail",1024,"-goal-units",.01)
        require(len(list(batch.glob("*.stl")))==len(items), "batch skipped or included unsupported input")
        for f in batch.glob("*.stl"):
            verify_box(f.read_bytes())

        clean = work/"repair"
        command("source","-in",source/"box_bin.stl","-out",clean,"-detail",128)
        require(report(clean)["status"]=="clean","clean source mislabeled")
        verify_box(Path(str(clean)+".stl").read_bytes())
        missing = work/"missing.stl"
        missing.write_bytes(box_stl(FACES[1:]))
        partial = work/"partial"
        command("source","-in",missing,"-out",partial,"-detail",128,code=2)
        require(report(partial)["status"]=="partial","partial source mislabeled")
        stale = work/"stale"
        Path(str(stale)+".dsh.gz").write_bytes(b"sentinel")
        command("pack","-in",source/"box_bin.stl","-out",stale,"-source-detail","-target",12,code=1)
        require(Path(str(stale)+".dsh.gz").read_bytes()==b"sentinel" and not Path(str(stale)+".stl").exists(), "stale recipe overwritten")
        before = (source/"box_bin.stl").read_bytes()
        command("source","-unfold","-in",source/"box_bin.stl","-out",source/"box_bin",code=1)
        require((source/"box_bin.stl").read_bytes()==before,"in-place fold repair altered source")

        analytic = work/"analytic"
        command("pack","-in",source/"box_bin.stl","-out",analytic,"-auto-structural","-target",12,"-detail",1024,"-goal-units",.01)
        r = report(analytic)
        require(r["GeometryPassed"] and r["TargetMet"] and r["SourceFree"], "analytic recipe not validated")
        expected = Path(str(analytic)+".stl").read_bytes()
        verify_box(expected)
        recipe = Path(str(analytic)+".dsh.gz").read_bytes()
        plain = work/"analytic.dsh"
        plain.write_bytes(gzip.decompress(recipe))
        for i, path in enumerate((Path(str(analytic)+".dsh.gz"),plain)):
            result = work/f"replayed-{i}.stl"
            command("unpack","-in",path,"-out",result)
            require(result.read_bytes()==expected, f"DSH replay {i} changed STL bytes")
        for bad, payload in (("bad.stl",b"not a mesh"),("bad.ply",b"ply\nformat ascii 1.0\n"),("bad.obj",b"v broken\n"),("bad.dsh",b"garbagegarbage")):
            f = work/bad
            f.write_bytes(payload)
            if bad.endswith(".dsh"):
                command("unpack","-in",f,"-out",work/"invalid.stl",code=1)
                require(not (work/"invalid.stl").exists(),"invalid DSH emitted STL")
            else:
                out=work/"invalid"
                command("pack","-in",f,"-out",out,code=1)
                require(not Path(str(out)+".stl").exists(),"invalid mesh emitted STL")

        # A genuine curve-stream recipe, not just an analytic box container.
        demo = work/"torus"
        command("demo","-kind","torus","-out",demo,"-detail",2048,"-attempts",2)
        curve = Path(str(demo)+".dsh.gz")
        require(gzip.decompress(curve.read_bytes()).startswith((b"DSHM2",b"DSHM3")), "demo did not emit curve container")
        restored = work/"torus-replay.stl"
        command("unpack","-in",curve,"-out",restored)
        require(restored.read_bytes()==Path(str(demo)+".stl").read_bytes(),"curve DSH replay changed STL")
        # DSHM1 lacks settings; the library accepts an explicit config but the CLI
        # must not pretend a raw control stream is self-contained.
        payload=gzip.decompress(curve.read_bytes())
        n,=struct.unpack_from("<I",payload,8)
        raw_v1=work/"raw-v1.dsh"
        raw_v1.write_bytes(payload[12+n:])
        require(raw_v1.read_bytes().startswith(b"DSHM1"),"expected raw v1 payload")
        command("unpack","-in",raw_v1,"-out",work/"raw-v1.stl",code=1)
        require(not (work/"raw-v1.stl").exists(),"config-free v1 unexpectedly emitted STL")

        print(f"{passed} real CLI process checks passed",flush=True)

        # Exercise the actual HTTP viewer server on loopback; never any external host.
        with socket.socket() as listener:
            listener.bind(("127.0.0.1",0))
            port=listener.getsockname()[1]
        stdout=work/"serve.log"
        with stdout.open("wb") as log:
            server=subprocess.Popen([str(binary),"serve","-port",str(port)],env=env,cwd=work,stdout=log,stderr=log)
            try:
                def request(method,path,body=None,headers=None):
                    conn=http.client.HTTPConnection("127.0.0.1",port,timeout=20)
                    try:
                        conn.request(method,path,body=body,headers=headers or {})
                        response=conn.getresponse()
                        return response.status,dict(response.getheaders()),response.read()
                    finally:
                        conn.close()
                for _ in range(80):
                    require(server.poll() is None, f"viewer exited: {stdout.read_text()}")
                    try:
                        ready=request("GET","/")
                        if ready[0]==200: break
                    except OSError:
                        pass
                    time.sleep(.05)
                else:
                    raise AssertionError("viewer never became ready")
                require(ready[1].get("X-Content-Type-Options")=="nosniff" and b"Deshimator" in ready[2],"unexpected embedded viewer")
                require(request("GET","/api/import")[0]==405,"method guard failed")
                require(request("POST","/api/import",recipe,{"Origin":"http://invalid.example"})[0]==403,"origin guard failed")
                require(request("GET","/",headers={"Host":"invalid.example"})[0]==403,"host guard failed")
                require(request("POST","/api/reconstruct?name=bad.exe",b"x")[0]==422,"extension guard failed")
                require(request("POST","/api/reconstruct?name=box.stl&target=bad",items["box_bin.stl"])[0]==422,"query validation failed")
                require(request("POST","/api/import",b"not-a-recipe")[0]==422,"invalid recipe guard failed")
                for filename,payload in items.items():
                    status,headers,data=request("POST",f"/api/reconstruct?name={filename}&source-detail=true&target=12&detail=1024&goal-units=.01",payload)
                    require(status==200, f"HTTP {filename}: {status}: {data[:200]}")
                    q=json.loads(data)
                    require(q["report"]["GeometryPassed"] and q["report"]["TargetMet"],"HTTP geometry gates failed")
                    verify_box(base64.b64decode(q["stl"]))
                    require(headers.get("Cache-Control")=="no-store","missing cache guard")
                status,_,data=request("POST","/api/import",recipe)
                require(status==200 and base64.b64decode(json.loads(data)["stl"])==expected,"HTTP DSH replay changed STL")
                print("13 real HTTP viewer checks passed",flush=True)
            finally:
                server.terminate()
                try: server.wait(timeout=10)
                except subprocess.TimeoutExpired:
                    server.kill(); server.wait()
        # Coverage is for normally exited real CLI processes; forcibly stopped
        # serve may not flush counters, so report HTTP results independently.
        subprocess.run(["go","tool","covdata","percent","-i="+str(cover)],cwd=ROOT,check=True)
        if args.combined:
            process = work/"process.out"
            unit = work/"unit.out"
            subprocess.run(["go","tool","covdata","textfmt","-i="+str(cover),"-o="+str(process)],cwd=ROOT,check=True)
            subprocess.run(["go","test","-count=1","-coverpkg=./...",f"-coverprofile={unit}","./..."],cwd=ROOT,check=True)
            coverage_union([process,unit])


if __name__=="__main__":
    main()
