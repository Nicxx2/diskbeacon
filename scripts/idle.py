"""Measure one idle DiskBeacon process on four temporary Linux paths."""
import json
import os
from pathlib import Path
import platform
import subprocess
import sys
import tempfile
import time


def sample(proc):
    stat = (proc / "stat").read_text().split()
    rss = int((proc / "statm").read_text().split()[1]) * os.sysconf("SC_PAGE_SIZE")
    io = dict(line.split(": ") for line in (proc / "io").read_text().splitlines())
    return dict(cpu=int(stat[13]) + int(stat[14]), rss=rss, fd=len(list((proc / "fd").iterdir())),
                threads=int(stat[19]), writes=int(io["write_bytes"]), reads=int(io["syscr"]))


def measure(root, storage, seconds, discovery=False):
    volumes = []
    for i in range(4):
        path = storage / f"disk-{i}"
        path.mkdir()
        volumes.append(dict(ID=str(i), Name=f"Volume {i}", Path=str(path)))
    (root / "config.json").write_text(json.dumps(dict(Server="Perf", Volumes=volumes)))
    options = ["-discover-root", storage] if discovery else []
    p = subprocess.Popen([root / "db", "-listen", "127.0.0.1:0", "-config", root / "config.json",
                          "-data", root / "state", *options])
    proc = Path("/proc") / str(p.pid)
    try:
        time.sleep(3)
        if p.poll() is not None or not (root / "state/diskbeacon.db").is_file():
            raise SystemExit("Monitor did not start")
        start = time.monotonic()
        first = sample(proc)
        peak = first.copy()
        count = 1
        while True:
            time.sleep(max(0, min(5, seconds - (time.monotonic() - start))))
            if p.poll() is not None:
                raise SystemExit("Monitor exited during measurement")
            last = sample(proc)
            count += 1
            peak = {k: max(peak[k], last[k]) for k in last}
            elapsed = time.monotonic() - start
            if elapsed >= seconds:
                break
        cpu = (last["cpu"] - first["cpu"]) * 100 / elapsed / os.sysconf("SC_CLK_TCK")
        print(platform.machine(), platform.release(), f"{elapsed:.2f}s", count, "samples",
              f"RSS final {last['rss']/2**20:.1f} peak {peak['rss']/2**20:.1f} MiB",
              f"CPU {cpu:.3f}% of one core", f"FD {first['fd']} to {last['fd']} peak {peak['fd']}",
              f"threads peak {peak['threads']}, read calls {last['reads']-first['reads']},",
              f"filesystem writes {last['writes']-first['writes']} bytes")
        if seconds >= 900 and (peak["rss"] >= 64 << 20 or cpu >= 1 or last["fd"] > first["fd"] + 4):
            raise SystemExit("Idle resource budget exceeded")
        if storage != root and last["writes"] != first["writes"]:
            raise SystemExit("Unchanged private filesystem triggered writes")
    finally:
        p.terminate()
        if p.wait(timeout=10) != 0:
            raise SystemExit("Monitor shutdown failed")


if __name__ == "__main__":
    duration = int(sys.argv[1]) if len(sys.argv) > 1 else 900
    if not 1 <= duration <= 86400:
        raise SystemExit("Specify 1 to 86400 seconds")
    with tempfile.TemporaryDirectory() as work:
        root = Path(work)
        subprocess.run(["go", "build", "-buildvcs=false", "-o", root / "db", "./cmd/diskbeacon"], check=True)
        measure(root, root, duration)
