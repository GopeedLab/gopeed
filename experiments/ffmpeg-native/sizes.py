"""Report bytes, MiB and the delta against the matching Wasm artifact."""
import gzip
from pathlib import Path

for suffix in ("-web", ".desktop", "-cli", "-nocgo", ".so", ".aar", ".device", ".dll"):
    baseline = Path("wasm" + suffix)
    if not baseline.is_file():
        continue
    for prefix in ("wasm", "off", "host", "extended", "broad", "android", "ios", "windows"):
        path = Path(prefix + suffix)
        if not path.is_file():
            continue
        size = path.stat().st_size
        if suffix == ".aar":
            compressed = size
        else:
            compressed = len(gzip.compress(path.read_bytes(), compresslevel=6, mtime=0))
        if prefix == "wasm":
            reference = compressed
        print(f"{path.name:20} {size:10} {size/2**20:6.2f} {compressed/2**20:6.2f}"
              f" {(size-baseline.stat().st_size)/2**20:+6.2f} {(compressed-reference)/2**20:+6.2f}")
