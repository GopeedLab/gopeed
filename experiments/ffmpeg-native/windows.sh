#!/usr/bin/env bash
# Cross-link from Linux using the MinGW-w64 POSIX toolchain.
set -euo pipefail
exp=$(cd "$(dirname "$0")" && pwd)
export GOOS=windows GOARCH=amd64 CGO_ENABLED=1
export CC=x86_64-w64-mingw32-gcc CXX=x86_64-w64-mingw32-g++
for p in windows off wasm; do
  python3 "$exp/stage.py" "win-$p" "$p"
  (
    cd "win-$p"
    tags=nosqlite
    if [[ $p == windows ]]; then tags+=,ffmpeg; fi
    flags=(-trimpath -buildvcs=false -tags "$tags" -ldflags="-s -w -extldflags=-static")
    go build "${flags[@]}" -buildmode=c-shared -o ../"$p".dll ./bind/desktop
    x86_64-w64-mingw32-objdump -p ../"$p".dll | grep 'DLL Name'
    go build "${flags[@]}" -o ../"$p".exe ./cmd/bench
  )
done
