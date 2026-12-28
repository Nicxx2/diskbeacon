"""H01 and H02. Test ext4 recovery and NFS outages inside disposable ARM64 Linux guests."""
import argparse
import lzma
import os
from pathlib import Path
import re
import secrets
import shutil
import subprocess
import tempfile
from threading import Timer

ROOT = Path(__file__).resolve().parents[1]
INIT = """#!/busybox sh
set -eu
export PATH=/bin
/busybox --install -s /bin
mount -t proc proc /proc
mount -t sysfs sys /sys
mount -t devtmpfs dev /dev
ip link set lo up
for driver in virtio_mmio virtio_blk quota_tree quota_v2
do
    insmod /$driver.ko
done
sleep 1
for disk in vda vdb
do
    case "$(cat /sys/block/$disk/serial)" in
        diskbeacon-state-lab) echo "$disk" >/state-device ;;
        diskbeacon-read-lab) echo "$disk" >/read-device ;;
        *) exit 1 ;;
    esac
done
mount -t ext4 -o usrquota /dev/$(cat /state-device) /data
mount -t ext4 -o usrquota /dev/$(cat /read-device) /pool
mkdir -p /pool/media
mount -o bind /pool/media /storage/data
@PROBE@
umount /data
umount /storage/data
umount /pool
echo '@TEST@ CLEAN'
poweroff -f
"""


DISK_INIT = """case "$(cat /proc/cmdline)" in
  *lab_boot=setup*) /probe setup ;;
  *lab_boot=recovery*) /probe recovery ;;
  *lab_boot=host*) /probe host ;;
  *) exit 1 ;;
esac
"""


def run(*cmd, **kwargs):
    subprocess.run(cmd, check=True, **kwargs)


NFS_MODULES = ("sunrpc", "grace", "lockd", "nfs_acl", "auth_rpcgss", "nfsd", "netfs", "nfs", "dns_resolver", "nfsv4")
NFS_INIT = """
for driver in @DRIVERS@
do
    insmod /$driver.ko
done
mkdir -p /var/lib/nfs/v4recovery /run /remote
mount -t nfsd nfsd /proc/fs/nfsd
echo '-3 +4' >/proc/fs/nfsd/versions
echo 10 >/proc/fs/nfsd/nfsv4leasetime
echo 10 >/proc/fs/nfsd/nfsv4gracetime
/exportfs -ra
/rpc.mountd -F -N 2 -N 3 &
sleep 1
echo 3 >/proc/fs/nfsd/threads
mount -i -t nfs4 -o ro,hard,addr=127.0.0.1,clientaddr=127.0.0.1,vers=4.0,proto=tcp,port=2049,timeo=10,retrans=1 127.0.0.1:/ /remote
/probe share
umount /remote
echo 0 >/proc/fs/nfsd/threads
/exportfs -au
""".replace("@DRIVERS@", " ".join(NFS_MODULES))


def nfs_files(root, tree):
    # Copy only the two trusted Debian guest programs and their runtime libraries.
    tree = tree.resolve(strict=True)
    (root / "lib").mkdir()

    def install(source, dest):
        if dest.exists():
            return
        if not source.resolve(strict=True).is_relative_to(tree):
            raise ValueError("Guest dependency outside the supplied tree")
        shutil.copyfile(source, dest)
        dest.chmod(0o755)
        metadata = subprocess.check_output(["readelf", "-d", source], text=True, env=dict(os.environ, LC_ALL="C"))
        for lib in re.findall(r"\(NEEDED\).*?\[(.*?)\]", metadata):
            if not re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9_.+-]+", lib):
                raise ValueError("Unexpected library name")
            install(tree / "usr/lib/aarch64-linux-gnu" / lib, root / "lib" / lib)

    for name in ("exportfs", "rpc.mountd"):
        install(tree / "usr/sbin" / name, root / name)
    (root / "etc").mkdir()
    (root / "etc/netconfig").write_text("tcp tpi_cots_ord v inet tcp - -\nudp tpi_clts v inet udp - -\n")
    (root / "etc/hosts").write_text("127.0.0.1 localhost\n")
    (root / "etc/passwd").write_text("root:x:0:0:root:/:/bin/sh\nnobody:x:65534:65534:nobody:/:/bin/sh\n")
    (root / "etc/group").write_text("root:x:0:\nnogroup:x:65534:\n")
    (root / "etc/exports").write_text("/pool/media 127.0.0.1(ro,fsid=0,sync,no_subtree_check)\n")


def initramfs(work, args):
    root = work / "initramfs"
    for folder in ("bin", "proc", "sys", "dev", "data", "pool", "storage", "storage/data", "tmp"):
        (root / folder).mkdir(parents=True)
        (root / folder).chmod(0o755)
    init = INIT.replace("@PROBE@", NFS_INIT if args.nfs_root else DISK_INIT)
    init = init.replace("@TEST@", "H02" if args.nfs_root else "H01")
    drivers = ("virtio_mmio", "virtio_blk", "quota_tree", "quota_v2")
    if args.nfs_root:
        nfs_files(root, args.nfs_root)
        drivers += NFS_MODULES
    (root / "init").write_text(init)
    (root / "init").chmod(0o755)
    (root / "fixture").write_text(secrets.token_hex(24))
    shutil.copyfile(args.busybox, root / "busybox")
    (root / "busybox").chmod(0o755)
    for driver in drivers:
        module, = args.modules.rglob(driver + ".ko.xz")
        (root / (driver + ".ko")).write_bytes(lzma.decompress(module.read_bytes()))
    for name, src in (("diskbeacon", "./cmd/diskbeacon"), ("probe", "tests/testdata/diskguest.go")):
        run("go", "build", "-buildvcs=false", "-trimpath", "-ldflags=-s -w", "-o", root / name, src,
            cwd=ROOT, env=dict(os.environ, GOOS="linux", GOARCH="arm64", CGO_ENABLED="0"))
        (root / name).chmod(0o755)
    files = "\n".join(str(p.relative_to(root)) for p in sorted(root.rglob("*"))) + "\n"
    with (work / "initrd").open("xb") as dest:
        run("cpio", "--quiet", "-o", "-H", "newc", "--owner=0:0", input=files.encode(), stdout=dest, cwd=root)


def boot(work, kernel, phase, slow):
    # Only the two fresh raw images are writable. No guest NIC, shared directories,
    # physical disks, hardware acceleration, privilege changes or management port.
    cmd = ["qemu-system-aarch64", "-machine", "virt,accel=tcg", "-cpu", "max", "-smp", "2",
           "-m", "512", "-nodefaults", "-nic", "none", "-display", "none", "-serial", "stdio",
           "-monitor", "none", "-no-reboot", "-sandbox", "on,obsolete=deny,elevateprivileges=deny,spawn=deny,resourcecontrol=deny",
           "-kernel", kernel, "-initrd", "initrd", "-append",
           "console=ttyAMA0 panic=1 quiet diskbeacon_lab=1 lab_boot=" + phase]
    throttle = ",throttling.iops-total=50,throttling.bps-total=4194304" if slow else ""
    for name in ("state", "read"):
        cmd += ["-drive", f"if=none,id={name},format=raw,file={name}.img,cache=writeback{throttle}",
                "-device", f"virtio-blk-device,drive={name},serial=diskbeacon-{name}-lab"]
    with subprocess.Popen(cmd, cwd=work, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                          stderr=subprocess.STDOUT, text=True, errors="replace") as vm:
        timer = Timer(140, vm.kill)
        timer.start()
        try:
            milestones = []
            for line in vm.stdout:
                print(line.rstrip(), flush=True)
                if line.startswith(("H01 ", "H02 ", "H03 ", "H04 ", "H05 ", "H06 ", "H07 ", "H08 ", "H09 ")):
                    milestones.append(line.strip())
                if line.strip() == "H02 CLEAN" and phase == "share" and vm.wait(timeout=15) == 0:
                    if milestones != ["H02 NFS timed out", "H02 NFS recovering", "H02 NFS normal",
                                      "H02 stopped during second outage", "H02 restarted", "H02 CLEAN"]:
                        raise RuntimeError("guest NFS evidence incomplete")
                    return
                if line.strip() == "H01 COMMITTED" and phase == "setup":
                    vm.kill()
                    vm.wait()
                    return
                if line.strip() == "H01 CLEAN" and phase in ("recovery", "host") and vm.wait(timeout=15) == 0:
                    if not milestones[0].startswith(f"H01 {phase} "):
                        raise RuntimeError("guest boot evidence incomplete")
                    expected = {
                        "recovery": [
                            "H01 restored administrator, scan and rules",
                            "H01 writer hit EDQUOT with free blocks",
                            "H01 EDQUOT blocked writes until restart",
                            "H01 writes recovered", "H03 ext4 monitoring, rename, restart and stop", "H01 CLEAN",
                        ],
                        "host": [
                            "H05 later ext4 mount requested reader refresh and recovered without a web restart",
                            "H04 running reader found a later mount without starting monitoring",
                            "H06 explicit read-only metadata scan, symlink exclusion and revocation",
                            "H09 nested selection, overlap refusal and saved scope after restart",
                            "H07 selected folders, hard links and replacement refusal",
                            "H08 ext4 move, explicit confirmation, grant reset and restart",
                            "H04 host inventory, ext4 selection and pinned mount loss", "H01 CLEAN",
                        ],
                    }
                    if milestones[1:] != expected[phase]:
                        raise RuntimeError(f"guest {phase} evidence incomplete")
                    return
            raise RuntimeError("guest exited before " + phase + " completed")
        finally:
            timer.cancel()
            if vm.poll() is None:
                vm.kill()
                vm.wait()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--kernel", required=True, type=Path)
    parser.add_argument("--modules", required=True, type=Path)
    parser.add_argument("--busybox", required=True, type=Path)
    parser.add_argument("--nfs-root", type=Path, help="Run H02 instead, with extracted ARM64 NFS server packages")
    parser.add_argument("--slow", action="store_true", help="Cap each virtual disk at 50 IOPS and 4 MiB/s")
    args = parser.parse_args()
    if os.getuid() == 0:
        raise RuntimeError("Run as an ordinary user")
    with tempfile.TemporaryDirectory() as name:
        work = Path(name)
        if args.slow:
            print("Virtual disks limited to 50 IOPS and 4 MiB/s each", flush=True)
        initramfs(work, args)
        for disk in ("state.img", "read.img"):
            with (work / disk).open("xb") as f:
                f.truncate(64 << 20)
            run("mke2fs", "-q", "-t", "ext4", "-O", "quota", disk, cwd=work)
        # Retain the same 140-second watchdog per boot. Run the longer
        # host discovery scenario after a clean restart on the same disks.
        for phase in (("share",) if args.nfs_root else ("setup", "recovery", "host")):
            boot(work, args.kernel.resolve(strict=True), phase, args.slow)
        for disk in ("state.img", "read.img"):
            run("e2fsck", "-fn", disk, cwd=work)
        print("H02 ARM64 NFS outage passed" if args.nfs_root else "H01 ARM64 emulated guest recovery and quota checks passed")


if __name__ == "__main__":
    main()
