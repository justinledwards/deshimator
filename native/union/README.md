# Native Boolean companion

Deshimator invokes this optional executable only after an explicit choice to
preview a union of intersecting, individually valid closed solids. The Go
application partitions, validates, and accepts or refuses the STL result.

This helper links Manifold, Apache-2.0, pinned to commit
748bc174f1c4a79d77ab24cb67f0f47837d6bfce from
https://github.com/elalish/manifold. Include MANIFOLD-LICENSE.txt in any
binary distribution. The helper is not a pure-Go Boolean algorithm; it
avoids a Python, MeshLab, or runtime package-manager dependency.

Build: cmake -S native/union -B build/union; cmake --build build/union --config Release
Place deshimator-union (or deshimator-union.exe) alongside the Go executable.
