# Reproducing the native FFmpeg experiment

Use a fresh scratch directory outside the repository with no spaces in its path. The commands below run from that directory after the initial setup. They download source archives and build local binaries. They do not change the checkout, install a system FFmpeg or publish anything.

Tested with Go 1.27.4, Python 3.9+ and Bash on macOS arm64 and Ubuntu 26.04 amd64 under WSL 2. Use a C/C++ compiler, make, pkg-config, curl, tar, shasum and the [desktop build dependencies](../../.github/workflows/build.yml) for your host. Linux used GCC 15.2, GTK 3 and WebKitGTK 4.1 development files. The x86_64 builds disable x86 assembly. Apple builds need Xcode command-line tools.

## Set up from the repository root

```sh
export EXP="$PWD/experiments/ffmpeg-native"
export GOTOOLCHAIN=go1.27.4
WORK=$(mktemp -d)
cd "$WORK"
curl -fLsS --retry 2 https://codeload.github.com/FFmpeg/FFmpeg/tar.gz/refs/tags/n5.1.10 -o ffmpeg.tar.gz
echo '2bef2153333b2eaf04a9caefb419213dd8bd1885b7d591205164fd9c9e50415e  ffmpeg.tar.gz' | shasum -a 256 -c -
tar xf ffmpeg.tar.gz
bash "$EXP/build-libs.sh" FFmpeg-n5.1.10 host
```

For the two optional macOS arm64 size comparisons, also run the following **before** `host.sh`. [codecs.sh](codecs.sh) pins the archives and checks their hashes. It builds x264, LAME 3.100, Opus 1.5.2 and libvpx 1.16.0. These configurations enable GPL components.

```sh
bash "$EXP/codecs.sh"
bash "$EXP/build-libs.sh" FFmpeg-n5.1.10 extended host codecs
bash "$EXP/broad.sh" FFmpeg-n5.1.10
python3 "$EXP/stage.py" build-broad broad
(
  cd build-broad
  go build -tags nosqlite,ffmpeg -trimpath -buildvcs=false -ldflags="-s -w" \
    -buildmode=c-shared -o ../broad.desktop ./bind/desktop
  go test -tags nosqlite,ffmpeg -run '^TestFFmpegJSStreams$' ./pkg/download/engine
)
otool -L broad.desktop
```

## Host performance, correctness and packaging

```sh
bash "$EXP/host.sh"
bash "$EXP/web.sh"
python3 "$EXP/verify.py"
python3 "$EXP/measure.py"
python3 "$EXP/sizes.py"
```

- [stage.py](stage.py) creates a new source tree per build. The `wasm` control preserves the existing runtime. The `off` and SDK variants substitute the same tagged native files and disabled stub, omit Wasm-only internals and tests in the copy, and expose only the implemented JS capabilities. The SDK variant injects static linker flags from the prefix's pkg-config files. Go and C sources here live under `testdata` to keep them out of normal package discovery.
- To check the ordinary build **without provisioning any FFmpeg SDK**, run `python3 "$EXP/stage.py" plain off` in an empty scratch directory and then `(cd plain && CGO_ENABLED=0 go build -tags nosqlite ./cmd/gopeed)`. Default cgo-enabled desktop builds also skip the guarded native files. The staged module keeps the original go.mod for the control and fixture helper. The helper is a separate command.
- [host.sh](host.sh) produces stripped, path-trimmed CLI, desktop binding and benchmark binaries. It checks the proposed CLI dependency graph and runs selected unmodified integration tests on native profiles. It does not run the full media suite. [verify.py](verify.py) probes JS, then checks local HTTP downloads against known bytes. Inspect system dependencies with `otool -L host.desktop` on macOS or `ldd host.desktop` on Linux.
- [measure.py](measure.py) generates synthetic fixtures with the project's embedded dependency and uses its FFprobe for checks. The video SHA-256 was `52bdcd5b1af74acc5a5fe7f3b0cc8498afd9b3aa46ba3678caf11ec36ef27b60` and the audio SHA-256 was `69a01e08ca82a7e5d35d01095a16bdd24a5131043b52bc8a5186379372ef6349` on both hosts. Run it after compilation has stopped. Each benchmark writes diagnostics to its own log. Inspect any duration changes printed separately.
- For the separate 50-frame CLI transcode after a broad build and fixture generation, run `python3 "$EXP/transcode.py"`. Timings include process startup. The native tool is used only by that script.
- [sizes.py](sizes.py) prints bytes, raw MiB, compressed MiB, and the raw and compressed changes relative to Wasm. Run it again after any optional platform build. `-nocgo` names the portable CLI, `-cli` uses cgo, and `host-nocgo` tests the tag with cgo disabled. The Web comparison embeds a fixed placeholder page in place of a Flutter release.

## Windows amd64 from WSL 2

Use the Linux scratch directory above and a MinGW-w64 POSIX compiler on PATH. Tested with Ubuntu's x86_64 GCC/G++ 13.2 POSIX cross-toolchain and mingw-w64 headers. The final step requires Windows executable interop and the Linux results from `measure.py`. It runs Windows PE binaries and compares each output against its Linux counterpart.

```sh
bash "$EXP/build-libs.sh" FFmpeg-n5.1.10 windows windows
bash "$EXP/windows.sh"
python3 "$EXP/win-time.py"
python3 "$EXP/sizes.py"
```

## Mobile arm64 from macOS

Use the Android SDK, NDK 28.2.13676358, a JDK and Xcode with the iPhoneOS SDK. Set `ANDROID_HOME`, `ANDROID_NDK_HOME` and `JAVA_HOME`. Put the matching gomobile and gobind on PATH. The following uses a scratch-local bin directory.

```sh
export GOBIN="$WORK/bin"
export PATH="$GOBIN:$PATH"
mobile=v0.0.0-20260611195102-4dd8f1dbf5d2
go install golang.org/x/mobile/cmd/gomobile@"$mobile"
go install golang.org/x/mobile/cmd/gobind@"$mobile"
gomobile init
bash "$EXP/build-libs.sh" FFmpeg-n5.1.10 android android
bash "$EXP/mobile.sh" android
bash "$EXP/build-libs.sh" FFmpeg-n5.1.10 ios ios
bash "$EXP/mobile.sh" ios
python3 "$EXP/sizes.py"
```

The Android script lists ELF dependencies and segment alignment. The iOS script force-loads the gomobile archive and resolves FFmpeg at the final executable link. Both scripts measure one ABI. They do not sign, install or run a Flutter application.
