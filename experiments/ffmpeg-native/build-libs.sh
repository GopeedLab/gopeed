#!/usr/bin/env bash
# Usage: build-libs.sh FFmpeg-source output-dir [host|android|ios|windows] [codec-prefix]
# Use a new output directory for each ABI and profile.
set -euo pipefail
source_dir=$(cd "$1" && pwd)
mkdir -p "$2"
out=$(cd "$2" && pwd)
target=${3:-host}
flags=(--enable-pic)
case "$target" in
  host)
    if [[ $(uname -m) == x86_64 ]]; then flags+=(--disable-x86asm); fi
    ;;
  windows)
    flags+=(--enable-cross-compile --arch=x86_64 --target-os=mingw32
      --cross-prefix=x86_64-w64-mingw32- --disable-x86asm)
    ;;
  android)
    tools="${ANDROID_NDK_HOME:?}/toolchains/llvm/prebuilt/darwin-x86_64/bin"
    flags+=(--enable-cross-compile --arch=aarch64 --target-os=android
      --cc="$tools/aarch64-linux-android21-clang" --ar="$tools/llvm-ar"
      --ranlib="$tools/llvm-ranlib" --nm="$tools/llvm-nm" --strip="$tools/llvm-strip"
      --extra-ldflags=-Wl,-z,max-page-size=16384)
    ;;
  ios)
    sdk=$(xcrun --sdk iphoneos --show-sdk-path)
    flags+=(--enable-cross-compile --arch=arm64 --target-os=darwin
      --sysroot="$sdk" --cc="clang -target arm64-apple-ios13.0" --disable-securetransport)
    ;;
  *) exit 2 ;;
esac
if [[ -n ${4:-} ]]; then
  codecs=$(cd "$4" && pwd)
  export PKG_CONFIG_PATH="$codecs/lib/pkgconfig"
  flags+=(--enable-gpl --enable-libx264 --enable-libvpx --enable-libopus --enable-libmp3lame
    --extra-cflags="-I$codecs/include" --extra-ldflags="-L$codecs/lib"
    --enable-swscale --enable-swresample
    --enable-decoder=h264,hevc,vp8,vp9,aac,mp3,opus,vorbis,flac,alac,ac3,eac3,subrip,movtext
    --enable-encoder=libx264,libvpx_vp8,libvpx_vp9,aac,libmp3lame,libopus,alac,movtext,subrip)
fi
mkdir -p "$out/build"
cd "$out/build"
"$source_dir/configure" --prefix="$out" --disable-autodetect --disable-everything \
  --disable-shared --enable-static --enable-small --disable-debug \
  --disable-doc --disable-programs --disable-network --disable-avdevice --disable-avfilter \
  --disable-swscale --disable-swresample \
  --enable-demuxer=mov,matroska,mpegts,aac,mp3,ogg,flac,srt,ffmetadata \
  --enable-muxer=mp4,matroska,webm,mpegts,mp3,ipod \
  --enable-parser=h264,hevc,av1,vp8,vp9,aac,mpegaudio,opus,vorbis,flac,ac3 \
  --enable-bsf=aac_adtstoasc,h264_mp4toannexb,hevc_mp4toannexb,extract_extradata,vp9_superframe \
  "${flags[@]}"
make -j"${JOBS:-6}"
make install
