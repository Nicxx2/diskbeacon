"""R03. A real monitor, a million empty files and repeated private storage faults."""
import argparse
import contextlib
import ctypes
import http.cookiejar
import json
import os
from pathlib import Path
import re
import secrets
import sqlite3
import subprocess
import sys
import tempfile
import time
import urllib.request


def require(ok, message):
    if not ok:
        raise RuntimeError(message)


def ramdisk(path, mib, inodes):
    # Every mountpoint is beneath the driver's new temporary directory.
    # Use the same Linux mount interface as the Go mount lab. No setuid
    # helpers or privileges outside this task's private user namespace.
    library = ctypes.CDLL(None, use_errno=True)
    flags = 2 | 4 | 8  # MS_NOSUID | MS_NODEV | MS_NOEXEC
    limits = f"size={mib}m,nr_inodes={inodes}".encode()
    if library.mount(b"tmpfs", os.fsencode(path), b"tmpfs", ctypes.c_ulong(flags), limits):
        raise OSError(ctypes.get_errno(), "Private tmpfs unavailable")
    stats = os.statvfs(path)
    require(os.path.ismount(path) and stats.f_frsize * stats.f_blocks == mib << 20 and stats.f_files == inodes
            and subprocess.check_output(["stat", "-f", "-c", "%T", path]).strip() == b"tmpfs",
            "Refusing unexpected filesystem")


def prepare(root):
    tree, fault = root / "tree", root / "fault"
    tree.mkdir()
    fault.mkdir()
    ramdisk(tree, 64, 1100000)
    ramdisk(fault, 8, 128)
    (fault / "proof").touch(exist_ok=False)
    for group in range(10):
        top = tree / str(group)
        top.mkdir()
        for sub in range(100):
            folder = top / str(sub)
            folder.mkdir()
            fd = os.open(folder, os.O_RDONLY | os.O_DIRECTORY)
            try:
                for i in range(1000):
                    os.close(os.open(str(i), os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600, dir_fd=fd))
            finally:
                os.close(fd)
    rules = dict(Unit="%", Critical=5, Warning=10, Recovery=12, Dwell=3, Interval=5)
    volumes = [dict(ID=p.name, Name=p.name, Path=str(p), Marker="proof" if p == fault else "",
                    RequireMount=True, Rules=rules) for p in (tree, fault)]
    (root / "config").write_text(json.dumps(dict(Server="Lab", Volumes=volumes)))
    print("Created 1,000,000 empty files in 1,010 folders on private tmpfs", flush=True)


@contextlib.contextmanager
def monitor(root, account, setup=False):
    with subprocess.Popen([root / "db", "-data", root / "state", "-listen", "127.0.0.1:0",
                           "-config", root / "config"], stderr=subprocess.PIPE, text=True) as proc:
        try:
            address = re.search(r"listening on 127\.0\.0\.1:(\d+)$", proc.stderr.readline())
            require(address, "Monitor startup failed")
            url = "http://127.0.0.1:" + address[1] + "/api/"
            client = urllib.request.build_opener(urllib.request.ProxyHandler({}),
                                                 urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))

            def api(path, body=None):
                req = urllib.request.Request(url + path, data=json.dumps(body).encode() if body else None,
                                             headers={"X-DiskBeacon": "1", "Content-Type": "application/json"})
                with client.open(req, timeout=3) as reply:
                    return json.load(reply)
            if setup:
                api("setup", dict(Key=(root / "state/admin.key").read_text().strip(), **account))
            else:
                api("login", account)
            yield api, Path("/proc") / str(proc.pid)
        finally:
            proc.terminate()
            require(proc.wait(timeout=10) == 0, "Monitor shutdown failed")


def resources(proc):
    stat = (proc / "stat").read_text().split()
    rss = int((proc / "statm").read_text().split()[1]) * os.sysconf("SC_PAGE_SIZE")
    return (rss, len(list((proc / "fd").iterdir())), int(stat[19]), int(stat[13]) + int(stat[14]))


def exercise(root):
    account = dict(Username="fixture", Password=secrets.token_hex(16))
    fault = root / "fault"
    with monitor(root, account, True) as (api, proc):
        start = time.monotonic()
        initial = resources(proc)
        peak = initial
        latency, checks = [], set()

        def dashboard():
            nonlocal peak
            before = time.monotonic()
            data = api("dashboard")
            latency.append(time.monotonic() - before)
            peak = tuple(map(max, zip(peak, resources(proc))))
            require(not data["Degraded"] and not data["Connections"], "Lost state or unexpected connection")
            tree = data["Volumes"][0]
            require(tree["State"] == "Normal" and tree["Age"] < 10,
                    f"Unexpected independent drive state {tree['State']}, age {tree['Age']}, "
                    f"reason {tree['Reason']}, API latency {latency[-1]:.3f}s")
            checks.add(tree["Checked"])
            return data

        def wait(predicate, label, timeout=13):
            end = time.monotonic() + timeout
            while time.monotonic() < end:
                data = dashboard()
                if predicate(data):
                    return data
                time.sleep(.1)
            raise RuntimeError("Timeout waiting for " + label)

        def state(want):
            return wait(lambda d: d["Volumes"][1]["State"] == want, want)["Volumes"][1]

        healthy = state("Normal")
        api("scan", dict(ID="tree"))
        wait(lambda d: d["Scanning"] == "tree", "active scan")
        time.sleep(.5)
        api("cancel", dict(ID="tree"))
        stopped = wait(lambda d: not d["Scanning"], "cancellation")
        require(stopped["Scans"]["tree"]["Partial"], "Cancelled scan published a complete result")
        time.sleep(5.1)
        scan_start = time.monotonic()
        api("scan", dict(ID="tree"))
        for cycle in range(6):
            if cycle % 2 == 0:
                # Cover the original with a different filesystem and the same marker name.
                ramdisk(fault, 8, 128)
                (fault / "proof").touch(exist_ok=False)
                missing = state("Unavailable")
                require(missing["Available"] == healthy["Available"] and missing["Good"] != missing["Checked"]
                        and "changed" in missing["Reason"].lower(), "Accepted replacement")
                if ctypes.CDLL(None, use_errno=True).umount(os.fsencode(fault)):
                    raise OSError(ctypes.get_errno(), "Could not uncover the original test filesystem")
            else:
                # 7.75 MiB on the verified 8 MiB tmpfs. Release by closing the fixture.
                with tempfile.TemporaryFile(dir=fault) as competing:
                    os.posix_fallocate(competing.fileno(), 0, 31 << 18)
                    require(state("Critical")["Available"] <= 1 << 18, "Missed storage pressure")
            recovering = state("Recovering")
            require(recovering["Pool"] == healthy["Pool"], "Different device on return")
            healthy = state("Normal")
            require(healthy["Available"] == 8 << 20, "Competing allocation leaked")
            print("Recovery cycle", cycle + 1, "passed", flush=True)
        data = wait(lambda d: not d["Scanning"], "large scan", 200)
        result = data["Scans"]["tree"]
        require(not result["Partial"] and result["Entries"] == 1001010 and len(result["Folders"]) == 10
                and all(group["Bytes"] == 0 for group in result["Folders"]), "Lost or miscounted entries")
        require(len(checks) >= 18 and len(latency) >= 500, "Insufficient concurrent monitoring evidence")
        require(len(data["Events"]) == 18, "Unexpected number of incident transitions")
        end = resources(proc)
        elapsed = time.monotonic() - start
        cpu = (end[3] - initial[3]) * 100 / elapsed / os.sysconf("SC_CLK_TCK")
        p95 = sorted(latency)[int(.95 * len(latency))]
        print(f"Scan observed complete at {time.monotonic()-scan_start:.2f}s, monitor {elapsed:.2f}s, "
              f"{len(checks)} tree samples, {len(latency)} dashboard reads, p95 {p95*1000:.2f}ms, "
              f"max {max(latency)*1000:.2f}ms, CPU {cpu:.2f}% of one core, sampled RSS peak {peak[0]/2**20:.1f} MiB, "
              f"FD {initial[1]} to {end[1]} peak {peak[1]}, peak threads {peak[2]}", flush=True)
        require(peak[0] < 128 << 20 and end[1] <= initial[1] + 4 and p95 < .5, "Resource budget exceeded")
    # Compare every original field after restart. The 1,000 nested
    # directories also have to exercise the exact live detail cap.
    branches = result.pop("Branches", [])
    expected = {f"{i}/{j}/" for i in range(10) for j in range(100)}
    require(result.pop("Clipped", False) is True and len(branches) == 128
            and len({row["Name"] for row in branches}) == 128
            and all(row["Name"] in expected and row["Bytes"] == 0 and row["Previous"] is None
                    for row in branches) and not result.get("Files"), "Unexpected live folder detail")
    with monitor(root, account) as (api, _):
        restored = api("dashboard")
        require(restored["Scans"]["tree"] == result and restored["Events"] == data["Events"]
                and not restored["Scanning"], "Completed state lost after restart")
    db = root / "state/diskbeacon.db"
    with contextlib.closing(sqlite3.connect(f"file:{db}?mode=ro", uri=True)) as conn:
        require(conn.execute("PRAGMA integrity_check").fetchone() == ("ok",), "SQLite integrity")
    print("R03 passed, restart and integrity verified, SQLite bytes", db.stat().st_size)


if __name__ == "__main__":
    namespace = os.readlink("/proc/self/ns/mnt")
    parser = argparse.ArgumentParser()
    parser.add_argument("--idle", action="store_true", help="15-minute idle run on an unchanged private filesystem")
    parser.add_argument("--discovery", action="store_true", help="include metadata discovery during the private idle run")
    args = parser.parse_args()
    if args.discovery and not args.idle:
        parser.error("--discovery needs --idle")
    original = os.environ.get("DISKBEACON_TEST_NAMESPACE")
    if not original:
        with tempfile.TemporaryDirectory(dir="/tmp" if args.discovery else None) as work:
            subprocess.run(["go", "build", "-buildvcs=false", "-o", Path(work) / "db", "./cmd/diskbeacon"],
                           check=True)
            subprocess.run(["unshare", "--user", "--map-root-user", "--mount", "--propagation", "private",
                            sys.executable, "-B", Path(__file__).resolve(), *sys.argv[1:]],
                           cwd=work, timeout=960 if args.idle else 420, check=True,
                           env=dict(os.environ, DISKBEACON_TEST_NAMESPACE=namespace))
    else:
        mapping = Path("/proc/self/uid_map").read_text().split()
        require(namespace != original and os.getuid() == 0
                and len(mapping) == 3 and mapping[0] == "0" and int(mapping[1]) > 0 and mapping[2] == "1"
                and Path("db").is_file(), "Requires an unprivileged user in a fresh private namespace")
        if args.idle:
            from idle import measure
            storage = Path.cwd() / "steady"
            storage.mkdir()
            ramdisk(storage, 8, 128)
            measure(Path.cwd(), storage, 900, discovery=args.discovery)
        else:
            prepare(Path.cwd())
            exercise(Path.cwd())
