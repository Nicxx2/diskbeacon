"""A23, R04. Offline full transfers on bounded shared RAM filesystems."""
from concurrent.futures import ThreadPoolExecutor
import argparse
import os
from pathlib import Path
import subprocess
import tempfile
import uuid

from clients import QB, SAB, QB_NEW, SAB_NEW, docker, ready


def news_boot(split):
    # Hold the real extractor briefly to sample processing deterministically.
    return r"""set -eu
umask 077
export HOME=/tmp
mkdir -p /pool/data/complete WORK/incomplete /tmp/tools
touch /pool/marker WORK/marker
cat >/tmp/tools/7zz <<'END'
#!/bin/sh
case "$1" in
  x|e)
    # Give the probe a bounded interval to verify the real API state.
    touch /tmp/feeds/extracting
    sleep 3
    rm -f /tmp/feeds/extracting
    ;;
esac
exec /usr/bin/7zz "$@"
END
chmod 700 /tmp/tools/7zz
export PATH=/tmp/tools:$PATH
cat >/tmp/sab.ini <<'END'
[misc]
download_dir = WORK/incomplete
complete_dir = /pool/data/complete
direct_unpack = 0
enable_all_par = 1
check_new_rel = 0
[servers]
[[fixture]]
name = fixture
host = 127.0.0.1
port = 9494
enable = 1
connections = 1
ssl = 0
[categories]
[[*]]
name = *
dir = ""
pp = 0
script = None
priority = 0
END
until [ -e /tmp/transfer_fixture.py ]; do sleep .1; done
DISKBEACON_ISOLATED=yes python3 -B /tmp/transfer_fixture.py >/tmp/feed.log 2>&1 &
feed=$!
until [ -e /tmp/feeds/ready ]; do kill -0 "$feed"; sleep .1; done
exec python3 /app/sabnzbd/SABnzbd.py -f /tmp/sab.ini -s 127.0.0.1:9292 -b 0 >/tmp/boot 2>&1
""".replace("WORK", "/stage" if split else "/pool/data")


def run(probe, qb, sab, split, sustained=False):
    layout = "split" if split else "single"
    label = " ".join(("Sustained lab" if sustained else "Transfer lab", "5.0.4" if qb == QB else "5.1.4",
                      "4.5.3" if sab == SAB else "4.5.5", layout))
    print("Starting", label, flush=True)
    tag = "db-flow-" + uuid.uuid4().hex
    q, s = tag + "-q", tag + "-s"
    args = ["--cap-drop=ALL", "--security-opt=no-new-privileges:true", "--entrypoint", "sh"]
    volumes = []
    try:
        # A maximum, not a preallocation. The test only writes synthetic
        # fixtures and a bounded competing reservation on these volumes.
        for path in (["pool", "stage"] if split else ["pool"]):
            vol = tag + "-" + path
            docker("volume", "create", "--opt", "type=tmpfs", "--opt", "device=tmpfs",
                   "--opt", "o=size=6100000000", vol)
            volumes.append(vol)
            args += ["--mount", f"type=volume,source={vol},target=/{path}"]
        docker("run", "-d", "--name", q, "--network", "none", *args, qb, "-c",
               "export HOME=/tmp; exec qbittorrent-nox --confirm-legal-notice --webui-port=9191 >/tmp/boot 2>&1")
        if docker("inspect", "--format", "{{.HostConfig.NetworkMode}}", q).stdout.strip() != b"none":
            raise RuntimeError("Lab network not isolated")
        profile = "DISKBEACON_SUSTAINED=" + ("yes" if sustained else "no")
        docker("run", "-d", "--name", s, "--network", "container:" + q, "-e", profile, *args, sab,
               "-c", news_boot(split))
        docker("exec", "-i", s, "sh", "-c",
               "umask 077; cat >/tmp/feed.py && mv /tmp/feed.py /tmp/transfer_fixture.py",
               body=Path("tests/transfer_fixture.py").read_bytes())
        docker("cp", str(probe), s + ":/tmp/transfers")
        ready(q, s, split)
        test = "TestR04Sustained" if sustained else "TestA23Transfers"
        result = docker("exec", "-e", "DISKBEACON_ISOLATED=yes", "-e", "DISKBEACON_LAYOUT=" + layout,
                        s, "/tmp/transfers", "-test.v", "-test.run=^" + test + "$",
                        "-test.timeout=240s" if sustained else "-test.timeout=150s", check=False,
                        timeout=270 if sustained else 180)
        print(label + "\n" + result.stdout.decode(), flush=True)
        output = result.stdout.decode()
        required = [test]
        if result.returncode or "--- FAIL:" in output:
            raise RuntimeError(f"{label} failed, see the first failing step above")
        if not sustained:
            if "A37 automatic recovery after competing allocation passed" not in output:
                raise RuntimeError("Missing real automatic recovery case")
            required += [test + "/" + case for case in ("alone.bin", "plain", "repair", "paired.bin-together",
                                                        "paronly", "clean", "beyond")]
        if result.returncode or "--- SKIP:" in output or any("--- PASS: " + name + " (" not in output for name in required):
            raise RuntimeError("Transfer test failed or missing")
    finally:
        for name in (s, q):
            docker("rm", "-fv", name, check=False)
        for vol in volumes:
            docker("volume", "rm", vol)


def verify(profiles):
    with tempfile.TemporaryDirectory() as work:
        probe = Path(work) / "transfers"
        subprocess.run(["go", "test", "-c", "-tags=transferlab", "-o", probe, "./internal/beacon"],
                       check=True, env=dict(os.environ, CGO_ENABLED="0"))
        probe.chmod(0o755)
        with ThreadPoolExecutor(max_workers=2) as workers:
            futures = [workers.submit(run, probe, *profile) for profile in profiles]
            for result in futures:
                result.result()


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--sustained", action="store_true", help="R04 long transfers on both layouts")
    if parser.parse_args().sustained:
        verify([(QB_NEW, SAB_NEW, split, True) for split in (False, True)])
    else:
        verify([(q, s, split) for q in (QB, QB_NEW) for s in (SAB, SAB_NEW) for split in (False, True)])

