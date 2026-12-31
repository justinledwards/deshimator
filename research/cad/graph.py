"""Construct the DAG only from detector output for THIS run. Prior relationships
are from rail-network/build-native-recipe.py, with no archived validation files.
Detector support ranks candidates. Kernel and written-surface gates are separate.
"""
import json
from pathlib import Path
D=json.load(open('operations.json'))
K=json.load(open('deck.json'))
def plausible(kind):
 return [{'operation':p} for p in D.get(kind) or [] if p.get('Valid')]
trims=plausible('Trims')
raised=plausible('Raised')
roof=plausible('RoofPlates')
stack=plausible('AxialStacks')
cavity=plausible('Cavities')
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
for e in D.get('Enclosures') or []:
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
 cid=put('cavity-'+key,'stepped_cavity',c['operation'])
 prev=node('cavity-cut-'+key,'subtract',[prev,cid])
 links=set(e['InnerWalls']+[j for g in e['OuterPlaneGroups'] for j in g]);seen=set()
 for q in D['Cuts'] or []:
  if not q['Accepted'] or q['StopPlane'] is None or 'through_cut' not in q['Kind'] or not links.intersection((q['Plane'],q['StopPlane'])):continue
  pair=tuple(sorted((q['Plane'],q['StopPlane'])))
  if pair in seen:continue
  seen.add(pair);cutid=put('opening-'+'-'.join(map(str,pair)),'cylindrical_cut' if q['CylinderRadius']>0 else 'projected_cut',q)
  prev=node('subtract-'+cutid,'subtract',[prev,cutid])
 # An exterior trim and the inner wall can each report the same aperture.
 # Extend the inner opening through the trim. Choosing by numeric region ID
 # can leave a thin tunnel under the trim when the face order changes.
 arches=sorted(D.get('OpenCuts') or [],key=lambda q:(q['Plane'] not in e['InnerWalls'],q['ArcP95']+q['ArcReverseP95']))
 for q in arches:
  if not q['Valid'] or not links.intersection((q['Plane'],q['OppositePlane'])):continue
  pair=tuple(sorted((q['Plane'],q['OppositePlane'])))
  if pair in seen:continue
  seen.add(pair);cutid=put('arch-'+'-'.join(map(str,pair)),'open_arch_cut',q);prev=node('subtract-'+cutid,'subtract',[prev,cutid])
 for t in trims:
  q=t['operation']
  if q['HostPlane'] not in links:continue
  q=dict(q);q['HostOverlap']=min(e['Thicknesses'])*.025;name=put('trim-'+str(q['Plane']),'trim',q);prev=node('add-'+name,'union',[prev,name])
 cavityWalls=set(c['operation']['UpperWalls']+c['operation']['LowerWalls']+[c['operation']['StepPlane']])
 for q in D.get('Revolved') or []:
  # A cylindrical cut already owns these walls. Replaying a proposed
  # revolution there would put material back inside the measured opening.
  used={j for f in features.values() if f['kind'].endswith('_cut') for j in f['parameters'].get('Walls') or []}
  if used.intersection(q['CylinderRegions']):continue
  k='-'.join(map(str,q['CylinderRegions']));accepted=q['Valid']
  if not accepted or not cavityWalls.intersection(q.get('AttachmentRegions') or []):continue
  name=put('revolve-'+k,'revolution',q);prev=node('add-'+name,'union',[prev,name])
 for p in attached:
  q=next((q for q in D['Cuts'] or [] if q['Accepted'] and q['Plane']==p['TopPlane'] and q['StopPlane']==p['HoleStopPlane']),None)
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
recipe={'schema':'measured.cad.support.1','sourceDiagonal':D['Diagonal'],'features':features,'nodes':nodes,'outputs':steps,'pendingHullSockets':[q for q in D.get('Sockets') or [] if q['Valid']],'unresolved':['exterior shell and interior wall loft','joint outer cap rolls and bore trim','freeform relief on shell','closed hull boundary to native support']}
if len(steps)!=1:raise ValueError('no unique supported enclosure chain')
for f in features.values():
 f['parameters'].pop('SourceFaces',None)
attached={f['parameters']['BoreRegion'] for f in features.values() if f['kind']=='axial_blind_bore'}
recipe['pendingHullSockets']=[q for q in recipe['pendingHullSockets'] if q['BoreRegion'] not in attached]
Path('recipe.json').write_text(json.dumps(recipe,indent=2))
print('measured graph',len(features),'features',len(nodes),'nodes')
