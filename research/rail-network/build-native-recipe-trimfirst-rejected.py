"""Select independently validated native feature hypotheses and emit a
compact editable construction graph. Evidence region IDs are references,
not rules. The graph explicitly marks unsupported operations."""
import json
from pathlib import Path
D=json.load(open('auto-projected-operations-socket.json'));K=json.load(open('automatic-deck-recipe.json'))
def validated(file,metric,limit=.1,coverage=.99):
 out=[]
 for r in json.load(open(file)):
  if not r.get('valid'):continue
  q=r.get(metric,{})
  if q.get('p95',1e9)<=limit and q.get('within0p1',0)>=coverage:out.append(r)
 return out
trims=[r for r in json.load(open('native-projected-trims-validation.json')) if r['valid'] and min(r['validation']['reverse']['within0p1'],r['validation']['forwardTop']['within0p1'])>=.99]
revolved=validated('native-projected-revolutions-validation.json','sourceValidation')
raised=validated('native-projected-raised-validation.json','outerValidation')
roof=validated('native-projected-roofs-validation.json','validation')
stack=validated('native-projected-stacks-validation.json','sourceValidation')
cavity=validated('native-projected-cavities-validation.json','sourceWallValidation')
# Region-set matching is by graph relations, not names or fixed IDs.
features={'deck':{'kind':'deck_support','parameters':K}}
steps=[];nodes=[]
def put(name,kind,p):features[name]={'kind':kind,'parameters':p};nodes.append({'id':name,'operation':kind,'dependsOn':[]});return name
def node(name,op,args,alternate=None):
 r={'id':name,'operation':op,'dependsOn':args}
 if alternate:r['alternates']=alternate
 nodes.append(r)
 return name
put('deck','deck_support',K)
for e in D['Enclosures']:
 if not e['Valid']:continue
 key=str(e['CeilingPlane']);c=next((x for x in cavity if x['operation']['CeilingPlane']==e['CeilingPlane']),None)
 if not c:continue
 rp=next((dict(x['operation']) for x in roof if x['operation']['CeilingPlane']==e['CeilingPlane']),None)
 if rp:
  current=next((v for v in D['RoofPlates'] if v['CeilingPlane']==e['CeilingPlane']),None)
  if current:rp.update(JunctionRadius=current.get('JunctionRadius',0),JunctionRegions=current.get('JunctionRegions',[]))
 core='host-'+key
 put(core,'rounded_enclosure_support',{'enclosure':e,'topCorners':rp['HostTopCorners'] if rp else e['TopCorners']})
 links=set(e['InnerWalls']+[j for g in e['OuterPlaneGroups'] for j in g]);attached=[];parent=core
 # Predict the common wall and deliberately overlap the positive supports
 # before cutting either wall or deck. Extend only the hidden attachment
 # plane along its side supports, and trim the common base afterwards.
 for x in raised:
  p=dict(x['operation']);match=next(((i,j)for i,g in enumerate(e['OuterPlaneGroups']) for j in p['TopWalls'] if j in g and j in p['LowerWalls']),None)
  if match is None:continue
  i,j=match;thickness=e['Thicknesses'][i];p.update(AttachmentWall=j,AttachmentExtension=.05*thickness,AttachmentBasePad=.075*thickness)
  name=put('raised-'+str(p['TopPlane']),'raised_parent',p);parent=node('add-'+name,'union',[parent,name],['defer_to_hull_join_if_invalid']);attached.append(p)
 prev=node('base-trim-'+key,'subtract',[parent,'deck']);nodes[-1]['parameters']={'baseOverlap':.025*min(e['Thicknesses']),'direction':K['up']}
 if rp:
  rid=put('roof-'+str(rp['TopPlane']),'roof_plate',rp)
  prev=node('roof-join-'+key,'union',[prev,rid])
  if rp.get('JunctionRadius',0)>0:
   prev=node('roof-junction-'+key,'roof_junction_fillet',[prev]);nodes[-1]['parameters']={'roofFeature':rid,'radius':rp['JunctionRadius'],'sourceRegions':rp['JunctionRegions']}
 for t in trims:
  q=t['operation']
  if q['HostPlane'] not in links:continue
  q=dict(q);q['HostOverlap']=min(e['Thicknesses'])*.025;q['BlankBeforeCut']=True;name=put('trim-'+str(q['Plane']),'trim',q);prev=node('add-'+name,'union',[prev,name])
 cid=put('cavity-'+key,'stepped_cavity',c['operation'])
 prev=node('cavity-cut-'+key,'subtract',[prev,cid])
 links=set(e['InnerWalls']+[j for g in e['OuterPlaneGroups'] for j in g]);seen=set()
 for q in D['Cuts']:
  if not q['Accepted'] or q['StopPlane'] is None or 'through_cut' not in q['Kind'] or not links.intersection((q['Plane'],q['StopPlane'])):continue
  pair=tuple(sorted((q['Plane'],q['StopPlane'])))
  if pair in seen:continue
  seen.add(pair);cutid=put('opening-'+'-'.join(map(str,pair)),'cylindrical_cut' if q['CylinderRadius']>0 else 'projected_cut',q)
  prev=node('subtract-'+cutid,'subtract',[prev,cutid])
 for q in D['OpenCuts']:
  if not q['Valid'] or not links.intersection((q['Plane'],q['OppositePlane'])):continue
  pair=tuple(sorted((q['Plane'],q['OppositePlane'])))
  if pair in seen:continue
  seen.add(pair);cutid=put('arch-'+'-'.join(map(str,pair)),'open_arch_cut',q);prev=node('subtract-'+cutid,'subtract',[prev,cutid])
 cavityWalls=set(c['operation']['UpperWalls']+c['operation']['LowerWalls']+[c['operation']['StepPlane']])
 for q in D['Revolved']:
  k='-'.join(map(str,q['CylinderRegions']));accepted=next((x for x in revolved if x['key']==k),None)
  if not accepted or not cavityWalls.intersection(q.get('AttachmentRegions') or []):continue
  name=put('revolve-'+k,'revolution',q);prev=node('add-'+name,'union',[prev,name])
 for p in attached:
  q=next((q for q in D['Cuts'] if q['Accepted'] and q['Plane']==p['TopPlane'] and q['StopPlane']==p['HoleStopPlane']),None)
  if q:
   cid=put('pocket-'+str(q['Plane']),'projected_cut',q);prev=node('subtract-'+cid,'subtract_if_attached',[prev,cid],['defer_to_hull_join'])
 for x in stack:
  q=x['operation']
  if not rp or q['AttachmentPlane']!=rp['TopPlane']:continue
  name=put('axial-'+str(q['Regions'][0]),'axial_outer',q);prev=node('add-'+name,'union',[prev,name])
  name=put('axial-bore-'+str(q['BoreRegion']),'axial_blind_bore',q);prev=node('subtract-'+name,'subtract',[prev,name])
 # Shallow relief is attached to the independently recovered host wall.
 if Path('relief-construction-profiles.json').exists():
  rel=json.load(open('relief-construction-profiles.json'));engraves=[];adds=[]
  for i,r in enumerate(rel):
   if r['HostPlane'] not in links:continue
   rid=put('relief-'+str(r['HostPlane'])+'-'+str(i),'planar_relief',r)
   (engraves if r['SignedDepth']<0 else adds).append(rid)
  if engraves:prev=node('engrave-'+key,'cut_all',[prev]+engraves,['defer_to_relief_review_if_invalid'])
  for rid in adds:prev=node('emboss-'+rid,'union',[prev,rid],['defer_to_relief_review_if_invalid'])
 steps.append(prev)
recipe={'schema':'DeshimatorConstructionRecipe-0.1','sourceDiagonal':D['Diagonal'],'features':features,'nodes':nodes,'outputs':steps,'pendingHullSockets':[q for q in D.get('Sockets',[]) if q['Valid']],'unresolved':['native complete outer hull and inner cavity join','lower part of rectangular pocket requires hull union to close the floor','flagpole socket needs hull-parent trim and full blind bore subtraction','remaining exterior lettering/embossings not yet validated','unvalidated candidate operation graphs'],'notes':'Canonical recipe only; no stored triangles or STEP required to regenerate. Region numbers are source-evidence references, not input-specific recognition rules.'}
Path('native-construction-recipe.json').write_text(json.dumps(recipe,indent=2));print('features',len(features),'nodes',len(nodes),'bytes',Path('native-construction-recipe.json').stat().st_size)
