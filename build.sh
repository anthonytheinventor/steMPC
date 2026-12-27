#!/bin/bash
# Builds the stem engine for the MPC (Cortex-A76) into build/bs_roformer-cli.
set -euo pipefail
cd "$(dirname "$0")"; ROOT=$PWD; mkdir -p build; cd build
[ -d venv ] || { python3 -m venv venv; venv/bin/pip install -q ziglang==0.17.1 cmake==4.5.2; }
export MPC_PY=$ROOT/build/venv/bin/python PATH=$ROOT/build/venv/bin:$PATH
get() { # url commit dir patch
  [ -d "$3" ] && return; git init -q "$3"; git -C "$3" fetch -q --depth 1 "$1" "$2"; git -C "$3" checkout -q FETCH_HEAD; git -C "$3" apply "$ROOT/patches/$4"; }
get https://github.com/chenmozhijin/BSRoformer.cpp a7b9625f0f4146cacf3c46080d1139833cd4d4c2 engine bsroformer.patch
get https://github.com/ggml-org/ggml f158c1924db896324d47aa7ef6314a86540584b5 ggml ggml.patch
cmake -S engine -B out -DCMAKE_TOOLCHAIN_FILE="$ROOT/toolchain/mpc.cmake" -DCMAKE_BUILD_TYPE=Release -DCMAKE_C_FLAGS="-mcpu=cortex_a76 -O3" -DCMAKE_CXX_FLAGS="-mcpu=cortex_a76 -O3" \
  -DGGML_DIR="$ROOT/build/ggml" -DGGML_NATIVE=OFF -DGGML_OPENMP=OFF -DGGML_CUDA=OFF -DGGML_VULKAN=OFF -DGGML_LLAMAFILE=ON -DBUILD_SHARED_LIBS=OFF -DBSR_BUILD_CLI=ON -DBSR_BUILD_TESTS=OFF > cmake.log
cmake --build out -j 6 > make.log 2>&1 || { tail -30 make.log; exit 1; }
cp out/bs_roformer-cli .; ls -la bs_roformer-cli
