#!/usr/bin/env bash
set -euo pipefail
source "$(dirname "$0")/env.sh"
mkdir -p .tools/release
export ZIG_GLOBAL_CACHE_DIR="$PWD/.tools/zig-cache"
export ZIG_LOCAL_CACHE_DIR="$PWD/.tools/zig-local"
export CC="${ZIG:-$PWD/.tools/zig/ziglang/zig} cc -target x86_64-linux-musl"
cd server
CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -trimpath -tags netgo,osusergo,sqlite_omit_load_extension -ldflags='-s -w -linkmode external -extldflags "-static"' -o ../.tools/release/framepick .
file ../.tools/release/framepick
