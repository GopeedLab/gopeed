#!/usr/bin/env bash
# Run in the scratch directory containing the android/ and ios/ prefixes.
set -euo pipefail
exp=$(cd "$(dirname "$0")" && pwd)
target=${1:?android or ios}
case "$target" in android|ios) ;; *) exit 2 ;; esac
for p in wasm off "$target"; do
  dir=mobile-$target-$p
  python3 "$exp/stage.py" "$dir" "$p"
  (
    cd "$dir"
    go get -tool golang.org/x/mobile/cmd/gobind@v0.0.0-20260611195102-4dd8f1dbf5d2
    tags=nosqlite
    if [[ $p == "$target" ]]; then tags+=,ffmpeg; fi
    pkg=github.com/GopeedLab/gopeed/bind/mobile
    if [[ $target == android ]]; then
      gomobile bind -tags "$tags" -target=android/arm64 -androidapi 21 -javapkg=com.gopeed \
        -ldflags="-w -s -checklinkname=0 -extldflags=-Wl,-z,max-page-size=16384" -o ../"$p".aar "$pkg"
      unzip -p ../"$p".aar jni/arm64-v8a/libgojni.so > ../"$p".so
      "$ANDROID_NDK_HOME/toolchains/llvm/prebuilt/darwin-x86_64/bin/llvm-readelf" -dl ../"$p".so | grep -E 'LOAD|NEEDED'
    else
      gomobile bind -tags "$tags" -target=ios/arm64 -ldflags="-w -s" -o Libgopeed.xcframework "$pkg"
      echo 'int main(void) { return 0; }' > smoke.c
      archive=Libgopeed.xcframework/ios-arm64/Libgopeed.framework/Libgopeed
      # Force the executable link. Creating an archive does not resolve FFmpeg.
      linking=(-framework Foundation -framework CoreMedia -framework CoreVideo
        -framework CFNetwork -framework Security -framework CoreFoundation -lresolv -lc++)
      if [[ $p == ios ]]; then linking+=(-L../ios/lib -lavformat -lavcodec -lavutil); fi
      xcrun --sdk iphoneos clang -target arm64-apple-ios14.0 smoke.c \
        -Wl,-force_load,"$archive" "${linking[@]}" -o ../"$p".device
      otool -L ../"$p".device
    fi
  )
done
