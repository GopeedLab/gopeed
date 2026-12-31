#!/usr/bin/env bash
# Run after host.sh in the scratch directory. Hold the embedded assets constant.
set -euo pipefail
for p in wasm off host; do
  (
    cd "build-$p"
    mkdir -p cmd/web/dist
    if [[ ! -e cmd/web/dist/index.html ]]; then printf 'test' >cmd/web/dist/index.html; fi
    tags=nosqlite,web
    export CGO_ENABLED=0
    if [[ "$p" == host ]]; then tags+=,ffmpeg; export CGO_ENABLED=1; fi
    go build -trimpath -buildvcs=false -tags "$tags" -ldflags="-s -w" -o ../"$p"-web ./cmd/web
  )
done
