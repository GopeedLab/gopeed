"""Compare fresh processes at the FFmpeg tool boundary, outside the Go bridge."""
from pathlib import Path
from statistics import median
import subprocess
import time

tools = {"wasm": ["./media", "ffmpeg"], "native": ["./broad/bin/ffmpeg"]}
times = {name: [] for name in tools}
for trial in range(3):
    for name in (tools if trial % 2 == 0 else reversed(tools)):
        args = [*tools[name], "-v", "error", "-threads", "1", "-i", "pipe:0",
                "-map", "0:v:0", "-frames:v", "50", "-c:v", "libx264", "-threads", "1",
                "-preset", "ultrafast", "-crf", "23", "-movflags",
                "frag_keyframe+empty_moov+default_base_moof", "-f", "mp4", "pipe:1"]
        with open("video.mp4", "rb") as source, open(name + "-encode.mp4", "wb") as output:
            start = time.perf_counter_ns()
            subprocess.run(args, stdin=source, stdout=output, check=True)
            times[name].append((time.perf_counter_ns() - start) / 1e6)
for name in tools:
    path = Path(name + "-encode.mp4")
    with path.open("rb") as source:
        check = subprocess.check_output(["./media", "ffprobe", "-v", "error", "-count_frames",
                                         "-show_entries", "stream=codec_name,nb_read_frames",
                                         "-of", "csv=p=0", "pipe:0"], stdin=source).strip()
    if check != b"h264,50":
        raise ValueError(check)
    print(name, times[name], "median ms", median(times[name]), "bytes", path.stat().st_size)
