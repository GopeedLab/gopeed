#!/usr/bin/env bash
# A deliberately broad macOS comparison with the same four external codec libraries.
set -euo pipefail
source_dir=$(cd "$1" && pwd)
codecs=$(cd codecs && pwd)
out=$PWD/broad
export PKG_CONFIG_PATH="$codecs/lib/pkgconfig"
mkdir -p "$out/build"
cd "$out/build"
"$source_dir/configure" --prefix="$out" --disable-autodetect --enable-small \
  --disable-shared --enable-static --enable-pic --disable-debug --disable-doc \
  --disable-network --disable-avdevice --disable-protocols --enable-protocol=file,pipe \
  --disable-ffplay --disable-ffprobe --enable-gpl --enable-version3 \
  --enable-libx264 --enable-libvpx --enable-libopus --enable-libmp3lame \
  --extra-cflags="-I$codecs/include" --extra-ldflags="-L$codecs/lib"
make -j"${JOBS:-8}"
make install
