#!/bin/sh
# Reconstructed exact baseline commands (fac8ba2). Inputs are the CC0 STLs ${MODELS_DIRECTORY}/...
/tmp/deshimator pack -in "${MODELS_DIRECTORY}/3dbenchy/Single-part/3DBenchy.stl" -out results/3DBenchy -target 30000 -thin-aware -goal-units 0.166203 -attempts 3 -detail 25000
/tmp/deshimator pack -in "${MODELS_DIRECTORY}/-3dtrenchy/3DTrenchy.stl" -out results/3DTrenchy -target 30000 -thin-aware -goal-units 0.231106 -attempts 3 -detail 25000
/tmp/deshimator pack -in "${MODELS_DIRECTORY}/-3dtrenchy/LowPoly_Trenchy(70kTris).stl" -out results/LowPoly_Trenchy -target 23989 -thin-aware -goal-units 0.203236 -attempts 3 -detail 25000
/tmp/deshimator pack -in "${MODELS_DIRECTORY}/image3d-free-stl-library/models/bananas/model.stl" -out results/bananas -target 14060 -thin-aware -goal-units 0.277 -attempts 3 -detail 25000
/tmp/deshimator pack -in "${MODELS_DIRECTORY}/image3d-free-stl-library/models/ceramic-pot/model.stl" -out results/ceramic-pot -target 1078 -thin-aware -goal-units 0.277 -attempts 3 -detail 25000
/tmp/deshimator pack -in "${MODELS_DIRECTORY}/image3d-free-stl-library/models/simple-gear-wheel/model.stl" -out results/simple-gear-wheel -target 922 -thin-aware -goal-units 0.006601 -attempts 3 -detail 25000
/tmp/deshimator pack -in "${MODELS_DIRECTORY}/image3d-free-stl-library/models/utah-teapot-solid/model.stl" -out results/utah-teapot-solid -target 2831 -thin-aware -goal-units 0.048686 -attempts 3 -detail 25000
/tmp/deshimator pack -in "${MODELS_DIRECTORY}/image3d-free-stl-library/models/carved-wooden-elephant/model.stl" -out results/carved-wooden-elephant -target 826 -thin-aware -goal-units 0.277 -attempts 3 -detail 25000
/tmp/deshimator pack -in "${MODELS_DIRECTORY}/image3d-free-stl-library/models/croissant/model.stl" -out results/croissant -target 597 -thin-aware -goal-units 0.277 -attempts 3 -detail 25000
/tmp/deshimator pack -in "${MODELS_DIRECTORY}/image3d-free-stl-library/models/rubber-duck-toy/model.stl" -out results/rubber-duck-toy -target 1286 -thin-aware -goal-units 0.277 -attempts 3 -detail 25000
/tmp/deshimator pack -in "${MODELS_DIRECTORY}/image3d-free-stl-library/models/food-apple-01/model.stl" -out results/food-apple-01 -target 2104 -thin-aware -goal-units 0.277 -attempts 3 -detail 25000
