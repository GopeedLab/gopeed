#!/usr/bin/env bash
# Run in the scratch directory containing host/ and optionally extended/.
set -euo pipefail
exp=$(cd "$(dirname "$0")" && pwd)
export CGO_ENABLED=1
flags=(-trimpath -buildvcs=false -ldflags="-s -w")
profiles=(wasm off host)
if [[ -d extended/lib ]]; then profiles+=(extended); fi
for p in "${profiles[@]}"; do
  python3 "$exp/stage.py" "build-$p" "$p"
  (
    cd "build-$p"
    tags=nosqlite
    case "$p" in
      host|extended) tags+=,ffmpeg ;;
      wasm) go build "${flags[@]}" -o ../media ./cmd/media ;;
    esac
    if [[ "$p" != off ]]; then go build "${flags[@]}" -tags "$tags" -o ../"$p"-bench ./cmd/bench; fi
    go build "${flags[@]}" -tags "$tags" -o ../"$p"-cli ./cmd/gopeed
    go build "${flags[@]}" -tags "$tags" -buildmode=c-shared -o ../"$p".desktop ./bind/desktop
    if [[ "$p" != extended ]]; then
      CGO_ENABLED=0 go build "${flags[@]}" -tags "$tags" -o ../"$p"-nocgo ./cmd/gopeed
    fi
    if [[ "$p" == host || "$p" == extended ]]; then
      go test -tags "$tags" -run '^TestFFmpeg(JSStreams|MalformedMediaFails|BlobOpener|JSErrorAndCancel|SeekableBlobInputs)$' ./pkg/download/engine
    fi
    if [[ "$p" != wasm ]]; then
      if go list -deps -tags "$tags" ./cmd/gopeed | grep -E '^(codeberg.org/gruf/go-ffmpreg|github.com/tetratelabs/wazero)(/|$)'; then
        echo "Unexpected embedded FFmpeg dependency" >&2
        exit 1
      fi
    fi
  )
done
