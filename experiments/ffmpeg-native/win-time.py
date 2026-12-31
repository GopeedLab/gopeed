"""Run Windows benchmarks via WSL interop. Timings are captured inside the .exe."""
import json
from pathlib import Path
from statistics import median
import subprocess

for name in ("wasm", "windows"):
    def run(count):
        path = name + "-win.mp4"
        trial = subprocess.check_output(["./" + name + ".exe", "video.mp4", "audio.mp4",
                                         path, str(count), "mp4"], stderr=subprocess.DEVNULL)
        reference = "wasm.mp4" if name == "wasm" else "host.mp4"
        if Path(path).read_bytes() != Path(reference).read_bytes():
            raise ValueError(f"output differs from Linux for {name}")
        return [ns / 1e6 for ns in json.loads(trial)]
    print(name, "first ms", median(run(1)[0] for _ in range(5)), "warm ms", median(run(31)[1:]))
