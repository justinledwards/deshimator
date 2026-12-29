#!/bin/sh
set -eu
mkdir -p scratch
export UV_CACHE_DIR="$PWD/scratch/uv"
uv venv --python 3.12 scratch/env
uv pip install --python scratch/env/bin/python 'trimesh==5.2.5' numpy==2.6.0 scipy==1.18.1 networkx==3.7
scratch/env/bin/python tools/external.py scratch/qa
