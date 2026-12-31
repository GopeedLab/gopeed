# Optional native FFmpeg for Gopeed extensions

**Recommendation** — **Proceed with a tagged desktop pilot. Keep the current release behavior until extension compatibility is proven.** Static FFmpeg linked through cgo worked on all three desktop operating systems tested. The arm64 mobile experiments linked too. The strongest benefit was lower first-use latency and memory consumption. Package savings depend heavily on the feature set. With a broad codec and filter build the macOS library grew by 5.21 MiB and its compressed size barely changed.

This is a research experiment against Gopeed [7c500f6](https://github.com/GopeedLab/gopeed/commit/7c500f6a5333923a0ff0758000cdb9fb2049d5fe). It changes no product code or release workflow. [Reproduce the builds, checks and measurements](REPRODUCE.md).

## Background and build contract

The [current runtime](../../pkg/download/engine/ffmpeg/runtime.go) embeds go-ffmpreg's FFmpeg 5.1.10. It compiles the Wasm module once on first use, limits execution to two concurrent instances, and gives each operation isolated memory and host-controlled I/O. An extension can merge two tracks, add subtitles and chapters, or convert selected tracks. The existing distribution already needs no system FFmpeg. The goal is to remove the embedded module's cost while keeping ordinary builds independent of FFmpeg headers, libraries and executables.

Use **`cgo && ffmpeg`** for the native files, including C sources, and `!cgo || !ffmpeg` for the disabled implementation. Desktop bindings and gomobile already use cgo. Making cgo alone an opt-in would force those developers to provision FFmpeg. A Go build tag selects files. A separate, explicit build step must produce the libraries.

| CGO_ENABLED | ffmpeg tag | Proposed behavior |
|---|---|---|
| 0 | absent | Build the portable variant without media support |
| 1 | absent | Keep existing platform bindings and skip FFmpeg entirely |
| 0 | present | Disabled stub in this experiment. Reject this combination in media-enabled release jobs |
| 1 | present | Link the target's static libraries. Fail the build if they are missing |

The proposed disabled build omits `gopeed.runtime.ffmpeg` and has no Wasm fallback. Both disabled CLI variants downloaded a loopback file byte-for-byte on macOS and Linux. JS probes retained `fetch` and Blob URL creation, including when the tag was passed with cgo disabled. Check `typeof gopeed.runtime.ffmpeg?.merge === "function"` and check `convert` independently. Before changing defaults, update extensions that assume the module exists. Pick a combined stream, expose separate tracks, or explain which build is required before starting a download.

## Measured performance

Both paths call Gopeed's `ffmpeg.Run` with the same in-memory readers and non-seekable writer. The prototype uses custom AVIO callbacks and `runtime/cgo.Handle`, keeps a packet per input, rescales timestamps and passes packets to libavformat. It retains Gopeed's two slots and Go-side input handling. Native code uses FFmpeg libraries directly. It never invokes the FFmpeg executable.

| Host and backend | First merge (ms) | Warm merge (ms) | First process (ms) | Peak RSS (MiB) |
|---|---:|---:|---:|---:|
| macOS arm64 · Wasm | 3,226.971 | 35.428 | 3,321.541 | 389.75 |
| macOS arm64 · native copy | 1.593 | 1.127 | 8.477 | 22.05 |
| macOS arm64 · native with extra codecs | 3.975 | 2.763 | 11.044 | 25.44 |
| Linux amd64, WSL 2 · Wasm | 4,772.037 | 57.261 | 4,912.007 | 371.04 |
| Linux amd64, WSL 2 · native copy | 2.798 | 1.597 | 11.625 | 18.05 |
| Windows amd64 · Wasm | 6,116.009 | 80.860 | — | — |
| Windows amd64 · native copy | 15.154 | 5.198 | — | — |

- One 12 s synthetic H.264 640×360 25 fps video plus mono AAC 48 kHz silence, 4.17 MiB combined, merged into fragmented MP4. Five fresh processes per backend, medians of first calls and whole-process wall times. Peak RSS is the median of their individual high-water marks. Warm timings are the median of calls 2–31 in another process. The timer excludes reading files, reserving the output buffer and writing the result to disk.
- Go 1.27.4 on Apple M5 and Intel Core i7-14700. Windows PE executables ran through WSL interop on the same Intel host. Only their internal timings were recorded. The speedups of about 31×, 36× and 16× apply to warm local merging. No network, Flutter UI, mobile device, long-file or concurrent workload was timed. Native and Wasm also differ in enabled components and execution path.
- FFprobe matched all 300 video and 564 audio packets per output to the inputs by ordered SHA-256, PTS, DTS and reported packet durations. Codec configuration and time bases matched. **AAC track duration changed on both paths** from 577024 to 577536 ticks at 48 kHz (+10.67 ms). The lean muxer warned about estimating the last packet duration. Video duration stayed at 153600/12800 s. Windows outputs matched the corresponding Linux files byte-for-byte.
- The repository's short samples produced H.264/AAC in MP4, Matroska and MPEG-TS, and VP9/Opus in WebM on both Mac and Linux. These are two-stream probe checks. Selected engine tests covered JS/HTTP/mixed streams, title metadata, blobs, seekable inputs, malformed media, errors and cancellation.
- A **separate tool-level transcode** on macOS encoded 50 frames with one x264 thread, ultrafast and CRF 23. Three fresh-process median wall times were 3,430 ms for the embedded Wasm helper and 43.1 ms for the native FFmpeg CLI built alongside the broad libraries. Each output decoded to 50 frames. Both paths include startup and the Wasm process compiles its module each time. This test cannot establish warm encoding throughput or the performance of a future cgo `convert` implementation.

## Packaging

All values are MiB, shown as **raw / gzip level 6**. The AAR is already a ZIP and is shown at its actual file size. The last column compares the copy build with the current Wasm build. Deltas use unrounded byte counts.

| Artifact | Current Wasm | Disabled | Native copy | Change |
|---|---:|---:|---:|---:|
| macOS arm64 desktop dylib | 50.66 / 23.36 | 40.56 / 15.03 | 41.82 / 15.64 | −8.84 / −7.72 |
| Linux amd64 desktop .so | 58.77 / 25.52 | 48.26 / 17.10 | 49.69 / 17.75 | −9.08 / −7.77 |
| Windows amd64 desktop DLL | 54.91 / 25.02 | 44.67 / 16.64 | 45.93 / 17.24 | −8.98 / −7.78 |
| Android arm64 JNI .so | 55.54 / 23.78 | 45.14 / 15.47 | 46.55 / 16.12 | −8.99 / −7.66 |
| Android arm64 AAR | 24.43 | 16.08 | 16.77 | −7.66 |
| iOS arm64 test executable | 55.45 / 23.67 | 45.07 / 15.38 | 46.45 / 16.01 | −9.01 / −7.67 |
| macOS arm64 CLI | 49.64 / 22.94 | 39.47 / 14.59 | 40.02 / 15.08 | −9.62 / −7.86 |
| Linux amd64 CLI | 51.41 / 23.86 | 41.25 / 15.51 | 42.69 / 16.17 | −8.72 / −7.69 |
| macOS arm64 Web server | 51.47 / 23.52 | 41.30 / 15.16 | 41.79 / 15.63 | −9.69 / −7.89 |
| Linux amd64 Web server | 53.28 / 24.47 | 43.11 / 16.11 | 44.55 / 16.78 | −8.73 / −7.69 |

CLI and Web use the existing `CGO_ENABLED=0` baseline and disabled build, then enable cgo for native. Web uses an identical four-byte embedded index to isolate the backend. Desktop and mobile keep cgo on throughout. The iOS executable force-loads the device archive. The table measures linked artifacts, excluding installer overhead, Flutter assets and signing. Only FFmpeg and its selected codecs are static. OS libraries may remain dynamic. Dependency checks found no runtime libav dependency.

### What broader format support costs

| macOS arm64 desktop configuration | Raw / compressed | Change vs Wasm |
|---|---:|---:|
| Stream copy with selected demuxers, muxers, parsers and bitstream filters | 41.82 / 15.64 | −8.84 / −7.72 |
| Selected decoders and encoders, including x264, libvpx, LAME and Opus | 47.03 / 18.27 | −3.63 / −5.10 |
| Broad default codec, format and filter registries with those four libraries | 55.87 / 22.96 | +5.21 / −0.40 |

The last two are linked size experiments. The broad build references the filter registry to retain it. It omits external libaom and libwebp used by the current dependency and has different FFmpeg options. Neither estimate promises feature parity. Only the separate transcode experiment uses the CLI. There is no extra executable in the application measurements.

## Platform feasibility

The [release workflow](../../.github/workflows/build.yml), [CLI packaging](../../.github/workflows/scripts/package_cli.sh) and [Dockerfile](../../Dockerfile) need different treatment.

| Target | Evidence in this experiment | Remaining release work |
|---|---|---|
| macOS | arm64 dylib, CLI, Web server and merge tests ran or linked | Build a separate x86_64 SDK with matching deployment target, use the correct archives for each Go slice, then lipo and sign. Measure universal output separately |
| Linux desktop | amd64 glibc .so built and engine tests ran on Ubuntu in WSL 2 | Validate arm64 and the oldest supported glibc baseline. Exercise deb, RPM, AppImage and Snap. Build inside the Flatpak SDK from declared sources with checksums for offline Flathub builds |
| Windows | MinGW-w64 amd64 DLL linked. A Windows benchmark executable ran on the host | Check Flutter DLL loading and installers. Rebuild for arm64 with the workflow's LLVM-MinGW UCRT toolchain and verify the runtime imports again |
| Android | arm64-v8a API 21 AAR linked with NDK r28c. All JNI LOAD segments aligned to 16 KiB | Supply libraries per ABI, including armeabi-v7a and x86_64. Test 16 KiB ZIP alignment, universal and split APKs, memory pressure, cancellation and device playback |
| iOS | arm64 device XCFramework produced. A minimal iOS 14 executable linked when the final link explicitly included libavformat, libavcodec and libavutil | The gomobile archive retains unresolved FFmpeg symbols. Supply the matching libraries to Xcode or combine archives per slice. Build simulator slices separately. Test signed Runner, background execution and distribution terms on device |
| CLI and Web | macOS arm64 and Linux amd64 backend binaries built | Current jobs cross-compile with cgo disabled. Preserve that option. Use target compilers and SDKs for enabled packages, including Windows and applicable 32-bit Web targets. FFmpeg runs on the Web server. Browser-only builds cannot load cgo |
| Docker and QNAP | Workflow review only | The Alpine image needs a musl-compatible build per amd64, arm64, 386 and arm/v7, plus a runtime dependency check. QNAP consumes Linux Web binaries on amd64 and arm64. Validate NAS libc and CPU assumptions or retain the disabled build |

## Conditions for replacing the current runtime

1. **Match the extension API.** The prototype exposes two-track stream copy and an optional title. It rejects unsupported arguments and omits `convert` and chapter/subtitle flags. Implement the full validated option set, SubRip and mov_text, chapter timing and single-input conversion. Test audio-only M4A and MP3, track selection, H.264, VP8/VP9, AAC, ALAC, MP3 and Opus. A muxer alone cannot guarantee every codec/container combination. Include B-frames, missing timestamps, AV1/HEVC, long and truncated files, non-seekable input and output, and real extension workloads.
2. **Protect the host process.** Native parsers lose Wasm memory isolation and its per-instance limit. Keep network, paths and arbitrary arguments out of the bridge. Restrict nested demuxer opens, bound probing and allocation, propagate short writes, interrupt blocked work and test concurrent cancellation under sanitizers. Use a separate worker where crash containment is required. The broad profile enables file and pipe protocols for the standalone tool and needs a tighter application policy.
3. **Own the SDKs.** Pin and verify sources, build position-independent static archives for each OS, ABI, libc, minimum OS, toolchain and feature set, and publish checksums and license manifests. Cache those inputs separately from Go. Enable `CGO_ENABLED=1` and add `ffmpeg` to existing tags only in selected jobs. Check imports, the expected JS functions and a real merge in every enabled release. Keep a no-SDK build in CI. Run the full media test suite against both implementations before removing Wasm.
4. **Review redistribution.** The copy build reports LGPL 2.1 or later. The x264 configurations enable GPL. Gopeed already distributes GPL-enabled Wasm. Review [FFmpeg licensing](https://ffmpeg.org/legal.html), corresponding source, notices, static relinking obligations where applicable, codec patents and store conditions, especially on iOS. Match the base version here for comparison and select a maintained, security-patched version before distribution.

Start with tagged desktop builds and a disabled portable build. Add mobile and server releases after per-target tests and licensing review. Budget for near-neutral compressed size when retaining broad format support. The benchmark supports a latency and memory case for migration, while a production replacement still needs the compatibility work above.
