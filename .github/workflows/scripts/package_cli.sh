#!/usr/bin/env bash
set -euo pipefail

version=${1:?expected release version}
export CGO_ENABLED=0
dist="$PWD/dist/cli"
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
mkdir -p "$dist"
archives=()

for os in linux darwin windows; do
  platform=$os
  binary=gopeed
  case "$os" in
    darwin) platform=macos ;;
    windows) binary=gopeed.exe ;;
  esac

  for arch in amd64 arm64; do
    name="gopeed-cli-v${version}-$platform-$arch"
    path="$stage/$name/$binary"
    GOOS="$os" GOARCH="$arch" go build -trimpath -tags nosqlite \
      -ldflags="-s -w -X github.com/GopeedLab/gopeed/pkg/base.Version=$version" \
      -o "$path" ./cmd/gopeed

    go version -m "$path" > "$stage/build-info"
    for setting in "GOOS=$os" "GOARCH=$arch" "CGO_ENABLED=0"; do
      grep -Fxq $'\tbuild\t'"$setting" "$stage/build-info"
    done
    (cd "$stage" && zip -q "$name.zip" "$name/$binary")
    mv "$stage/$name.zip" "$dist/"
    archives+=("$name.zip")
  done
done
(cd "$dist" && sha256sum "${archives[@]}" > gopeed-cli-checksums.txt)

# Run the packaged Linux executable on the build runner and in a minimal image.
name="gopeed-cli-v${version}-linux-amd64"
unzip -q "$dist/$name.zip" -d "$stage/check"
cli="$stage/check/$name/gopeed"
"$cli" ext eval --format json -e 'gopeed.host.env.version' | jq -e --arg version "$version" '. == $version'
"$cli" ext eval --format json -e 'gopeed.runtime.webview.isAvailable()' | jq -e '. == false'
docker run --rm -v "$stage/check/$name:/cli:ro" busybox:1.37 sh -eu -c '
  mkdir -p /tmp/www /tmp/out
  echo "portable CLI" > /tmp/www/file.txt
  httpd -p 127.0.0.1:8080 -h /tmp/www
  /cli/gopeed -D /tmp/out http://127.0.0.1:8080/file.txt
  cmp /tmp/www/file.txt /tmp/out/file.txt
'
