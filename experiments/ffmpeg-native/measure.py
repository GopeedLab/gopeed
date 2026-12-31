"""Time separate backends, then compare packets using embedded FFprobe."""
import json
import os
from pathlib import Path
from statistics import median
import subprocess
import sys
import tempfile
import time

HERE = Path(__file__).resolve().parent
FIXTURES = HERE.parents[1] / "pkg/download/engine/testdata/ffmpeg"
WORK = Path.cwd()
BACKENDS = ["wasm", "host"]
if (WORK / "extended-bench").is_file():
    BACKENDS.append("extended")


def fixtures(work):
    ffmpeg = [work / "media", "ffmpeg", "-v", "error"]
    for name, source, encoder in [
        ("video", "testsrc2=s=640x360:r=25",
         ["-c:v", "libx264", "-preset", "ultrafast", "-crf", "14", "-g", "25"]),
        ("audio", "anullsrc=r=48000:cl=mono", ["-c:a", "aac", "-frag_duration", "1000000"]),
    ]:
        with (work / (name + ".mp4")).open("wb") as output:
            subprocess.run([*ffmpeg, "-f", "lavfi", "-i", source, "-t", "12", *encoder,
                            "-movflags", "frag_keyframe+empty_moov+default_base_moof",
                            "-f", "mp4", "pipe:1"], stdout=output, check=True)


def probe(path):
    fields = "stream=codec_name,time_base,duration_ts,extradata_hash:packet=pts,dts,duration,data_hash,stream_index"
    with path.open("rb") as source:
        info = json.loads(subprocess.check_output([
            WORK / "media", "ffprobe", "-v", "error", "-show_packets", "-show_data_hash",
            "sha256", "-show_entries", fields, "-of", "json", "pipe:0"
        ], stdin=source))
    tracks = []
    for index, stream in enumerate(info["streams"]):
        packets = [p.copy() for p in info["packets"] if p["stream_index"] == index]
        if not packets or any(not p.get("data_hash") for p in packets):
            raise ValueError(f"missing packets or hashes in {path}")
        for packet in packets:
            del packet["stream_index"]
        tracks.append((stream, packets))
    return tracks


def measure(work, backend, iterations):
    args = [work / (backend + "-bench"), work / "video.mp4", work / "audio.mp4",
            work / (backend + ".mp4"), str(iterations), "mp4"]
    # wait4 returns the individual child's peak RSS, unlike RUSAGE_CHILDREN.
    with tempfile.TemporaryFile() as output, (work / (backend + ".log")).open("ab") as log:
        start = time.perf_counter_ns()
        with subprocess.Popen(args, stdout=output, stderr=log) as child:
            _, status, usage = os.wait4(child.pid, 0)
            child.returncode = os.waitstatus_to_exitcode(status)
            if child.returncode:
                raise subprocess.CalledProcessError(child.returncode, args)
        elapsed = time.perf_counter_ns() - start
        output.seek(0)
        times = json.load(output)
    rss = usage.ru_maxrss / (1024**2 if sys.platform == "darwin" else 1024)
    return times, elapsed, rss


def compare(work):
    cold = {name: [] for name in BACKENDS}
    for trial in range(5):
        for name in (BACKENDS if trial % 2 == 0 else reversed(BACKENDS)):
            times, wall, rss = measure(work, name, 1)
            cold[name].append((times[0] / 1e6, wall / 1e6, rss))
    for name in BACKENDS:
        first, wall, rss = map(median, zip(*cold[name]))
        times, _, _ = measure(work, name, 31)
        print(f"{name}: first {first:.3f} ms, process {wall:.3f} ms, peak {rss:.2f} MiB,"
              f" warm {median(times[1:]) / 1e6:.3f} ms")

    source = probe(work / "video.mp4") + probe(work / "audio.mp4")
    for name in BACKENDS:
        path = work / (name + ".mp4")
        tracks = probe(path)
        if len(tracks) != 2:
            raise ValueError(f"missing tracks in {path}")
        for (meta, packets), (original, before) in zip(tracks, source):
            if any(meta[k] != original[k] for k in ("codec_name", "time_base", "extradata_hash")):
                raise ValueError(f"{name} changed track configuration")
            if packets != before:
                raise ValueError(f"{name} changed packet data, order or timing")
            print(name, path.stat().st_size, meta["codec_name"], len(packets),
                  meta["time_base"], "duration_ts", original["duration_ts"], "->", meta["duration_ts"])

    for fmt in ("mp4", "mkv", "webm", "mpegts"):
        ext = "webm" if fmt == "webm" else "mp4"
        for name in BACKENDS:
            path = work / (name + "-fixture." + fmt)
            with (work / (name + ".log")).open("ab") as log:
                result = subprocess.run([work / (name + "-bench"), FIXTURES / ("video." + ext),
                                         FIXTURES / ("audio." + ext), path, "1", fmt],
                                        stderr=log, stdout=subprocess.DEVNULL)
            if result.returncode:
                raise RuntimeError(f"{fmt} {name} failed, see {name}.log")
            codecs = [meta["codec_name"] for meta, _ in probe(path)]
            print(fmt, name, codecs)
            if codecs != (["vp9", "opus"] if ext == "webm" else ["h264", "aac"]):
                raise ValueError(f"unexpected streams in {path}")


if __name__ == "__main__":
    if sys.platform not in ("linux", "darwin"):
        sys.exit("Run on Linux or macOS for per-process RSS measurements.")
    fixtures(WORK)
    compare(WORK)
