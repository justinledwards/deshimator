# Reduction following the sign-constrained solve
Same 17 eligible closed inputs, fixed 30% input triangle target (min 4,
max 30,000), no manual model selections. Both arms use sign bits + MLS
and the existing QEM; the only change is maximum collapse edge length
(1.7 or 5.0 normalized units). Independent full geometry and exact
standalone recipe replay. See reduction.jsonl.

| Gate | Unreduced sign solve | QEM edge 1.7 | QEM edge 5.0 |
|---|---:|---:|---:|
| Valid topology, closed, components/Euler preserved | 17/17 | 17/17 | 17/17 |
| Full geometry | 15/17 | 9/17 | 9/17 |
| Meets budget and full geometry | N/A | 2/17 | 3/17 |
| Actual reduction vs input and full geometry | N/A | 3/17 | 4/17 |
| Exact standalone replay | 17/17 | 17/17 | 17/17 |
| Median triangles | 121240 | 7328 | 3936 |

The stronger reduction preserves topology but loses accuracy on six
cases at each edge limit. The larger edge limit additionally achieves
the fixed triangle goal on Fandisk, with Rocker Arm and Armadillo both
succeeding at both limits. It did not make a generally useful reducer.
Simple boxes and some other low-poly inputs cannot meet their budgets
with this field/QEM path, and the analytic dispatch is much better.
Multiple dimension failures occurred despite good global surface fit
(carved elephant, Spot, croissant). Other failures were local/high
curvature errors (thin sheet, gear, disconnected solids). The next
test is explicit extremum protection and local feature preservation,
not a relaxed acceptance metric.

Experimental commands: `signwitness pack ... -mode signs -target N
-max-edge 1.7` or `-max-edge 5.0`. These are separate DSHW recipes,
not defaults or production DSH support. 
