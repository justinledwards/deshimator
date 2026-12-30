# Independent M3 audit of 48b9104
Fresh Mac build of the isolated DSH patch on 13defcd; targeted solver and
CLI tests passed. The same seven frozen defective CC0 refs were checked
using their SHA-256 and a separate native Go comparator with dense,
two-way/local sample sets, exact dimensions and volume checks. All seven
second repairs produced identical binary STL, no DSH artifacts, and
unchanged output coordinates/bounds to numerical precision. See
m3-audit.jsonl. The classifier, solver field and release code are not
modified.

**One fully repaired, four partially repaired, two unsupported unchanged.**
3DTrenchy becomes valid with four closed components and zero remaining
crossings. Benchy and its rotated copy remove *all* 502 non-manifold
edges; both remain self-intersecting (147/155), so correctly fail. LowPoly
Trenchy and teapot also retain crossings. Bananas and its rotated
copy retain 2004 shell crossings; no unsafe merge or shell loss.
Topology and source geometry are separate gates: zero numerical surface
deviation alone is not repaired geometry.

Integration smoke test: the independently repaired 3DTrenchy is accepted
by the opt-in sampled sign witness (previously refused); its reconstruction
is locally valid and closed, components 4, Euler 4, no intersections.
Its local error is 0.277215 vs 0.273579 goal, so it does not pass the full
fit gate. Do not claim fully automated general reconstruction for this
case yet. Source repair remains a source-derived diagnosis/repair mode,
not a spline recipe.
