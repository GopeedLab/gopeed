#!/usr/bin/env bash
set -eu
fetch() {
  curl -fLsS --retry 2 "$2" -o "$1.tar.gz"
  echo "$3  $1.tar.gz" | shasum -a 256 -c -
}
fetch x264 https://codeload.github.com/mirror/x264/tar.gz/c24e06c2e184345ceb33eb20a15d1024d9fd3497 090d730e867fc63631782a1287974635d1237d0fa7c6fd1d09fd543620a56689
fetch lame https://deb.debian.org/debian/pool/main/l/lame/lame_3.100.orig.tar.gz ddfe36cab873794038ae2c1210557ad34857a4b6bdc515785d1da9e175b1da1e
fetch opus https://downloads.xiph.org/releases/opus/opus-1.5.2.tar.gz 65c1d2f78b9f2fb20082c38cbe47c951ad5839345876e46941612ee87f9a7ce1
fetch vpx https://codeload.github.com/webmproject/libvpx/tar.gz/refs/tags/v1.16.0 7a479a3c66b9f5d5542a4c6a1b7d3768a983b1e5c14c60a9396edc9b649e015c
work=$PWD
prefix=$work/codecs
mkdir -p "$prefix"
for name in x264 lame opus vpx; do
  mkdir -p "$name"
  tar xf "$name.tar.gz" -C "$name" --strip-components=1
  (
    cd "$name"
    case "$name" in
      x264) ./configure --prefix="$prefix" --enable-static --enable-pic --disable-cli --disable-opencl --disable-avs --disable-lavf --disable-swscale --disable-ffms ;;
      lame) CFLAGS="-O2 -fPIC -Wno-implicit-function-declaration" ./configure --prefix="$prefix" --disable-shared --enable-static --disable-frontend ;;
      opus) ./configure --prefix="$prefix" --disable-shared --enable-static --with-pic --disable-doc --disable-extra-programs ;;
      vpx) ./configure --prefix="$prefix" --target=arm64-darwin20-gcc --enable-pic --disable-shared --enable-static --disable-examples --disable-tools --disable-docs --disable-unit-tests ;;
    esac
    make -j6
    make install
  ) >"$work/$name.log" 2>&1
done
