"""Extend the recovered rectangular pocket and tilted socket wall below the
existing deck into their predicted blind stops, using their existing profiles.
No source mesh is required by this construction. These are negative-space
boundary surfaces; merge/trim with the parent hull is required."""
import json,math,numpy as np
from pathlib import Path
R=json.load(open('native-construction-recipe.json'));c=R['features']['pocket-84']['parameters'];S=R['pendingHullSockets'][0];K=R['features']['deck']['parameters'];plane=K['planes'][0];U=np.array(K['up']);L=np.array(K['longitudinal']);N=U-plane['slope']*L;D=plane['intercept'];P=np.array(c['Corners']);Q=np.array(c['StopCorners']);V=P-Q;t=(D-Q@N)/(V@N);top=Q+t[:,None]*V
# Existing upper cavity stops at the exact deck supporting plane. Extend
# its quadrilateral wall down to measured blind floor, no extraneous cap.
vertices=np.r_[top,Q].tolist();faces=[]
for i in range(4):j=(i+1)%4;faces.extend([[i,j,j+4],[i,j+4,i+4]])
faces.extend([[4,5,6],[4,6,7]]);Path('pocket-below-deck-surface.json').write_text(json.dumps({'vertices':vertices,'faces':faces,'top':top.tolist(),'floor':Q.tolist(),'scope':'direct extension of measured pocket boundary to 6.5 mm blind floor'},separators=(',',':')))
o=np.array(S['Origin']);d=np.array(S['Axis']);u=np.cross(d,[0.,1.,0.]);u/=np.linalg.norm(u);v=np.cross(d,u);n=144;a=np.linspace(0,2*math.pi,n,endpoint=False);rad=S['BoreRadius']*(np.cos(a)[:,None]*u+np.sin(a)[:,None]*v);A=o+S['OuterBase']*d+rad;B=o+S['BoreMin']*d+rad;V=np.r_[A,B,[o+S['BoreMin']*d]];F=[]
for i in range(n):
 j=(i+1)%n;F.extend([[i,j,j+n],[i,j+n,i+n],[i+n,j+n,2*n]])
Path('socket-below-sleeve-surface.json').write_text(json.dumps({'vertices':V.tolist(),'faces':F,'scope':'lower tilted 2 mm blind bore wall and measured stop'},separators=(',',':')))
print('pocket depth below deck',float(np.mean(top[:,2]-Q[:,2])),'socket extension',S['OuterBase']-S['BoreMin'],flush=True)
