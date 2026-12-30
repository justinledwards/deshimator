cmake_minimum_required(VERSION 3.24)
project(deshimator_union LANGUAGES CXX)
# The kernel is a statically linked native companion. No Python, MeshLab,
# package manager or internet access is needed at runtime.
include(FetchContent)
set(MANIFOLD_TEST OFF CACHE BOOL "" FORCE)
set(MANIFOLD_CBIND OFF CACHE BOOL "" FORCE)
set(MANIFOLD_PAR OFF CACHE BOOL "" FORCE)
set(MANIFOLD_DOWNLOADS OFF CACHE BOOL "" FORCE)
set(BUILD_SHARED_LIBS OFF CACHE BOOL "" FORCE)
FetchContent_Declare(manifold
  GIT_REPOSITORY https://github.com/elalish/manifold.git
  GIT_TAG 748bc174f1c4a79d77ab24cb67f0f47837d6bfce)
FetchContent_MakeAvailable(manifold)
add_executable(deshimator-union main.cpp)
target_compile_features(deshimator-union PRIVATE cxx_std_20)
target_link_libraries(deshimator-union PRIVATE manifold)
