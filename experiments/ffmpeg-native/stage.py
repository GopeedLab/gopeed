"""Create an isolated Gopeed source tree for the optional backend experiment."""
from pathlib import Path
import os
import shutil
import subprocess
import sys

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]


def replace_once(path, before, after):
    source = path.read_text()
    if source.count(before) != 1:
        raise ValueError(f"unexpected source in {path}: {before}")
    path.write_text(source.replace(before, after))


def stage(dest, profile):
    dest.mkdir()
    for item in ["go.mod", "go.sum"]:
        shutil.copyfile(ROOT / item, dest / item)
    for item in ["bind", "cmd", "internal", "pkg"]:
        shutil.copytree(ROOT / item, dest / item)
    for name in ["bench", "media"]:
        shutil.copytree(HERE / "testdata" / name, dest / "cmd" / name)
    if profile == "wasm":
        return

    engine = dest / "pkg/download/engine"
    media = engine / "ffmpeg"
    runtime = media / "runtime.go"
    # Retain input handling, concurrency slots, allowlists and argument building.
    source = runtime.read_text()
    imports = source[:source.index('\t"io/fs"')] + '\t"strings"\n\t"sync"\n)\n\n'
    slots = source[source.index("var slots ="):source.index("func initialize()")]
    host = source[source.index("// Output arguments"):source.index("func runMedia(")]
    runtime.write_text(imports + slots + host + "const Available = available\n")
    for name in ["memory.go", "memory_other.go", "memory_windows.go"]:
        (media / name).unlink()
    # These tests instantiate the removed Wasm execution engine directly.
    # Keep integration tests in the parent engine package unchanged.
    for name in ["memory_test.go", "memory_windows_test.go", "runtime_test.go", "media_options_test.go"]:
        (media / name).unlink()

    for name in ["native.go", "native.c", "off.go"]:
        shutil.copyfile(HERE / "testdata" / name, media / name)
    if profile != "off":
        prefix = Path(profile).resolve()
        env = dict(os.environ, PKG_CONFIG_LIBDIR=str(prefix / "lib/pkgconfig"), PKG_CONFIG_PATH="")
        modules = ["libavformat", "libavcodec", "libavutil"]
        if (prefix / "lib/libavfilter.a").exists():
            # Pull the filter registry into the linked size comparison.
            modules.insert(0, "libavfilter")
            replace_once(media / "native.c", "#include <stdint.h>",
                         "#include <stdint.h>\n#include <libavfilter/avfilter.h>")
            replace_once(media / "native.c", "Track tracks[2] = {0};",
                         'if (!avfilter_get_by_name("scale")) return AVERROR_FILTER_NOT_FOUND;\n    Track tracks[2] = {0};')
        libs = subprocess.check_output(
            ["pkg-config", "--static", "--libs", *modules],
            text=True, env=env).strip()
        replace_once(media / "native.go", "/*", f"/*\n#cgo CFLAGS: -I{prefix}/include\n#cgo LDFLAGS: {libs}")

    inject = engine / "inject/ffmpeg"
    signature = "func Enable(vm *goja.Runtime, loop *eventloop.EventLoop, cfg *Config) error {"
    replace_once(inject / "module.go", signature, signature + "\n\tif !media.Available { return nil }")
    replace_once(inject / "ffmpeg.js",
                 "merge, convert, supportsSubtitleInput: true, supportsChapters: true,",
                 "merge,")
    replace_once(engine.parent / "extension_runtime_webview.go",
                 'if err := runtimeObject.Set("ffmpeg", vm.Get("__gopeed_ffmpeg")); err != nil {\n\t\t\treturn err\n\t\t}',
                 '''if module := vm.Get("__gopeed_ffmpeg"); module != nil && !goja.IsUndefined(module) {
            if err := runtimeObject.Set("ffmpeg", module); err != nil {
                return err
            }
        }''')


if __name__ == "__main__":
    stage(Path(sys.argv[1]), sys.argv[2])
