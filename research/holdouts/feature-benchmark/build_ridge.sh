#!/usr/bin/env bash
# Build the independent CGAL Ridge/crest baseline.
#
# CGAL 6.1.1 headers + Boost + Eigen + GMP/MPFR are needed.  On a host where
# root/apt is available:  apt-get install libcgal-dev libboost-dev libeigen3-dev libgmp-dev libmpfr-dev
# On the monolith (no root) the benchmark run extracted the matching Ubuntu
# .deb packages under .bench-tmp/cgal and .bench-tmp/deps and passed their
# include/lib paths via CGAL_INC/DEPS_INC/DEPS_LIB below.  External packages
# are not committed to the repository.
set -euo pipefail
DIR="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$DIR/../../.." && pwd)"
OUT="${1:-$ROOT/.bench-tmp/bin/ridge_cgal}"
CXX="${CXX:-/usr/bin/g++}"
CGAL_INC="${CGAL_INC:-/usr/include}"
DEPS_INC="${DEPS_INC:-/usr/include}"
EIGEN_INC="${EIGEN_INC:-$DEPS_INC/eigen3}"
DEPS_LIB="${DEPS_LIB:-/usr/lib/x86_64-linux-gnu}"
mkdir -p "$(dirname "$OUT")"
"$CXX" -std=c++17 -O2 \
  -DCGAL_EIGEN3_ENABLED \
  -I"$CGAL_INC" -I"$DEPS_INC" -I"$EIGEN_INC" \
  "$DIR/ridge_cgal.cpp" -o "$OUT" \
  -L"$DEPS_LIB" -Wl,-rpath,"$DEPS_LIB" -lgmp -lmpfr
echo "built $OUT"
