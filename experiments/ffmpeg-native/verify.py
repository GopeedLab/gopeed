"""Exercise extension feature detection and ordinary downloads without FFmpeg."""
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
import json
from pathlib import Path
import subprocess
import tempfile
import threading

expression = """[
  typeof gopeed.runtime.ffmpeg, typeof gopeed.runtime.ffmpeg?.merge,
  typeof gopeed.runtime.ffmpeg?.convert, typeof gopeed.runtime.blob.createObjectURL, typeof fetch
]"""
for name in ("wasm-nocgo", "off-nocgo", "host-nocgo", "off-cli", "host-cli"):
    binary = Path.cwd() / name
    result = json.loads(subprocess.check_output(
        [binary, "ext", "eval", "--format", "json", "-e", expression]))
    print(name, result)
    enabled = name in ("wasm-nocgo", "host-cli")
    expected = ["object", "function"] if enabled else ["undefined", "undefined"]
    expected += ["function" if name == "wasm-nocgo" else "undefined", "function", "function"]
    if result != expected:
        raise ValueError(f"unexpected capabilities in {name}")

with tempfile.TemporaryDirectory() as root:
    source = Path(root) / "fixture.bin"
    source.write_bytes(bytes(range(256)) * 128)
    handler = partial(SimpleHTTPRequestHandler, directory=root)
    with ThreadingHTTPServer(("127.0.0.1", 0), handler) as server:
        threading.Thread(target=server.serve_forever, daemon=True).start()
        try:
            for name in ("off-cli", "off-nocgo"):
                dest = Path(root) / name
                dest.mkdir()
                subprocess.run([Path.cwd() / name, "-D", dest, "-C", "1",
                                f"http://127.0.0.1:{server.server_port}/fixture.bin"],
                               timeout=30, check=True, stdout=subprocess.DEVNULL)
                if (dest / source.name).read_bytes() != source.read_bytes():
                    raise ValueError(f"bad download in {name}")
                print(name, "download OK")
        finally:
            server.shutdown()
