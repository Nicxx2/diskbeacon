# Hardware and release rehearsal

**Late mounts.** Follow the [integrated test](TESTING.md#phase-71-automatic-access). Use a standalone Docker engine with recursive read-only binds. Record kernel and Docker versions, container IDs, restart counts, mount location, actual read-only evidence and the result after removal. Keep physical hotplug and Portainer editor trials separate from Linux guest evidence.

**Automatic discovery preview.** Before public use test Portainer’s standalone stack editor on a disposable Linux host with a matching image. Check an existing drive, a new mount after startup, a replacement, a blocked mount table, a missing share, a permission failure and a reader recreation. Verify actual recursive read-only binds, system file identity, health checks, notification silence and retained data after restart. Cover native AMD64 and ARM64, restricted configurations and physical drive sleep separately. Do not mount personal folders in test stacks.

**Local rehearsal.** See the [0.1.0 release scope](EVIDENCE.md#010-release-scope) for outstanding hardware checks. The [evidence log](EVIDENCE.md#phase-10--hardware-and-release-rehearsal) records measured outcomes. The steps below describe how to reproduce them. Passing a local check never authorises publication.

| Question | Local check | What still needs a device |
| --- | --- | --- |
| Will it start on a small ARM server? | H01 boots a 512 MiB ARM64 virtual machine. D01 and D04 exercise the ARM64 Docker image with an explicit emulator. | Native ARM64 scheduling, thermal limits, actual storage and container runtime |
| Can it lose a confirmed save? | H01 interrupts the guest after an acknowledged rule edit. On the next boot it checks the account, rules and scan. | Power failure through a physical controller and disk write cache |
| Can polling recover from an unresponsive share? | H02 takes a kernel NFSv4 server offline while a hard mount is in use, then restarts it. | A separate NAS, real link loss, prolonged outages and vendor reconnect behaviour |
| What if the writer hits its quota? | H01 returns real Linux quota errors in the guest on each of two ext4 disks. | Check the actual writer identity, groups, quotas and filesystem on each target |
| Can I undo an upgrade? | D11 uses a populated, stopped backup, upgrades a copy and restores a separate copy for the earlier binary. | A previously published version and supported NAS volume drivers |
| Are both images consistent? | D03 compares the two image archives against the compiled binaries, produces a local OCI layout and lists components. | Native smoke on both platforms, licence review, signed provenance and separate approval |

## H01 · Linux guest with two disposable disks

Run on a test host as a non-root user. Provide trusted local developer tools. The driver never downloads dependencies or takes a disk path. It creates two **new 64 MiB image files** in a private temporary directory. The virtual machine uses software emulation, no network card, no shared directory, no forwarded ports and no physical disks. Its only network communication is on its own loopback interface. The temporary account and virtual disks disappear with the test. Never run the guest probe directly or supply a live device.

The tested setup used QEMU 10.0.13 with the ARM system emulator, GNU cpio, e2fsprogs 1.47.2, Debian 13 ARM64 cloud kernel 6.12.117 and static BusyBox 1.37.0. Use the same distribution's signed packages for the kernel, matching modules and ARM64 BusyBox. The kernel needs built-in ext4, initramfs, ext4 quota support, devtmpfs and a serial console, with virtio_mmio, virtio_blk, quota_tree and quota_v2 supplied as compressed .ko.xz modules. Use a single kernel version in the modules directory. Supply the actual paths in these three variables.

```sh
python3 -B scripts/guest.py --kernel "$ARM64_KERNEL" --modules "$ARM64_MODULES" --busybox "$ARM64_BUSYBOX"
```

The two drives are identified by virtual serial numbers, since device order can change. A non-root DiskBeacon instance claims a synthetic account, scans two entries on the second drive and updates a rule on the first. The harness kills only its own QEMU process after the application confirms the write, without a guest shutdown. The host OS remains up. A fresh boot must restore the exact threshold, login and scan. The guest then limits an unprivileged writer on the second drive to 1 KiB. It must see EDQUOT while space remains. The application never writes to the monitored path. The test writer uses a sibling directory.

The same quota on the state disk must reject the next settings change. Keep the previous value, show degraded state and reject more writes even after the quota clears. Restart, write a different value, restart again, verify it, unmount both filesystems and require two clean read-only e2fsck checks. Each guest has a 140-second timeout. Any missing milestone, tool, module or supported filesystem operation fails the rehearsal.

This tests a lost guest kernel and filesystem cache. It cannot establish physical power-loss safety, real SSD endurance or performance on an ARM board. If quota access differs from reported free blocks, use monitor mode. Never assume a positive capacity reading grants a download permission to write.

## H03 · Drive management

[H07 and D40](TESTING.md#phase-72-nas-and-scan-scope) cover the shared-folder picker. For D40 create distinct synthetic files in `/data` and `/backups`. Put decoys in an unshared directory, a hidden directory, a symbolic link target, a child filesystem and `/volume1`. Expect only the first two files in the system report. Revoke scans and require an empty report. Grant again, choose only `/data` and expect just its file. Use a disposable guest with no host storage or external network.

The H01 recovery boot continues with a read-only bind of the entire synthetic ext4 filesystem. The non-root app uses an empty configuration and the optional discovery scope. Exercise the real authenticated API. Require an initial candidate with no monitoring, a valid capacity and history after selection, refused scan, rename, same-mount restart and stop. Verify the initial quiet preference and enable warnings through the API. Require the saved choice after the restart. Require the exact H03 milestone at both disk speeds. The guest uses a real Linux mount and filesystem under emulation. Physical hardware and hot-plug qualification remain separate.

## H02 · NFSv4 service interruption

Use the H01 setup with matching kernel modules for the Linux NFSv4 client, nfsd and their dependencies. Set `ARM64_NFS_ROOT` to an isolated package tree from the same Debian ARM64 distribution. Provide `usr/sbin/exportfs`, `usr/sbin/rpc.mountd`, the ARM64 loader and shared libraries under `usr/lib/aarch64-linux-gnu`. Install readelf on the test host. The script copies the two utilities and their library dependencies. It generates a synthetic export configuration. Never point it at server state or a real export.

```sh
python3 -B scripts/guest.py --kernel "$ARM64_KERNEL" --modules "$ARM64_MODULES" \
  --busybox "$ARM64_BUSYBOX" --nfs-root "$ARM64_NFS_ROOT"
```

H02 runs in place of H01. The client and server share the isolated guest's loopback interface. The probe checks for a real NFS superblock and starts DiskBeacon as UID 65532 with a read-only NFSv4.0 hard mount and a local path. It stops nfsd in this guest, waits for a check timeout, verifies the previous available capacity and watches another six seconds for a fresh local sample. Restart nfsd and require Recovering before Normal. Stop nfsd a second time and require a clean DiskBeacon shutdown in under ten seconds despite the outstanding check. Restart both, sign in and confirm normal readings. Both ext4 disks must pass read-only filesystem checks. The local view and export use the same test filesystem. This tests independent polling, with no download commands or claim that the two paths have separate space budgets.

Repeat **both** commands with `--slow` to cap each virtual drive at 50 operations per second and 4 MiB/s. These are imposed limits. Actual throughput depends on the workload. This does not measure drive spin-up, media failure or traffic across a physical network.

## D11 · Upgrade and rollback

Use trusted binaries from the prior private package and the new build on the same architecture. Provide paths to **executables only**. All configuration, monitored files, accounts and state are disposable. The script starts services on random loopback ports. A process pause exercises overdue polling. It does not suspend the host.

```sh
python3 -B scripts/upgrade.py --previous "$PRIOR_AMD64" --current bin/diskbeacon-linux-amd64 --pause
python3 -B scripts/upgrade.py --previous "$PRIOR_ARM64" --current bin/diskbeacon-linux-arm64 --emulator "$QEMU_AARCH64"
```

Require the original user and rules, matching scan visibility, no enabled connections, a successful settings change after upgrade, rejection of a replaced marker in both builds and SQLite integrity after each shutdown. Rollback uses an independent copy of the pre-upgrade backup. Keep the current database intact for investigation. See the [operator instructions](GUIDE.md#backup-and-recovery).

## D03 · Offline image rehearsal

Use an isolated local Docker engine with the pinned builder and Go toolchain from the Dockerfile. Use throwaway local image names on a clean test engine. The checker expects one Linux manifest per Docker image save archive. It allows a single nested OCI index and raw or gzip tar layers. Both the exported blob digest and the uncompressed layer identity must match. Compressed streams must end cleanly in less than 32 MiB. Additional manifests, including attached attestations, require separate review. Collect signed release provenance separately. Put outputs in a fresh private directory **outside** the source tree. No registry writes, release tags or latest operation are involved.

```sh
set -eu
work=$(mktemp -d)
for arch in amd64 arm64; do
  CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -buildvcs=false -trimpath -ldflags="-s -w" \
    -o "$work/diskbeacon-linux-$arch" ./cmd/diskbeacon
  docker build --provenance=false --sbom=false --platform "linux/$arch" --label "org.opencontainers.image.version=$(cat VERSION)" \
    -t "diskbeacon:local-$arch" .
  docker image save "diskbeacon:local-$arch" -o "$work/$arch.tar"
done
python3 -B scripts/container.py diskbeacon:local-amd64
python3 -B scripts/container.py diskbeacon:local-arm64 --arm64-emulator "$QEMU_AARCH64"
python3 -B scripts/artifacts.py --amd64 "$work/amd64.tar" --arm64 "$work/arm64.tar" \
  --binaries "$work" --output "$work/audit"
(cd "$work/audit" && sha256sum --check SHA256SUMS)
```

The second container smoke uses a trusted static qemu-aarch64 executable as a read-only test mount. It invokes the ARM64 server, health command, setup command and probe explicitly through the emulator. It leaves host binary format registration unchanged. Run the same command **without** the emulator on native ARM64 before release.

The audit checks layer and configuration digests, executable bytes, ELF architecture, version labels, runtime user, entrypoint, command, environment, state permissions, health check, matching trust bundles, Go settings, dependency checksums, licence texts and the presence and integrity of the runtime notices. Both executable files must match fresh builds of the current source, including the embedded VERSION. D17 checks the stopped backup, offline reset and login with the restored account in a separate volume. It builds an offline OCI image index and a CycloneDX component inventory. Its local digests describe the uncompressed rehearsal layout. A registry can use other encodings and digests. Never use these local digests as publication evidence. The [component review](PRE-RELEASE.md#component-and-licence-review) describes the checked materials. Final licence obligations, CA source availability, provenance, image vulnerabilities and public privacy require separate approval.

On a build network with a private TLS proxy, only if required by the operator, add `--secret id=ca,src=/path/to/trusted-bundle.pem` to the Docker build. The optional BuildKit secret is used during module download and verification only. Never disable TLS verification or add private CA files to the image. Use a fresh dependency layer when testing a change to the trust chain. BuildKit does not invalidate its cache when a secret changes.

## Physical qualification still required

Use only a dedicated lab machine with blank, expendable test storage and synthetic data. Never power off a shared host, detach a real user's drives or fill a system disk. Record platform, kernel, architecture, filesystem, mount propagation, container engine, storage type and limits without serial numbers, addresses or private paths.

1. Repeat the [resource tests](TESTING.md#phase-9-workloads-and-recovery) on actual AMD64 and ARM64 servers. Compare a sleeping HDD, SSD and network share. Measure wake-ups externally, CPU, RSS, write bytes, open descriptors, startup time and dashboard latency. Measure full-day idle and multi-hour mixed transfers.
2. On disposable shares test server loss and delayed recovery, permission revocation, different writer quotas and a missing mount with an ordinary directory below it. Verify no starts against untrusted paths, continued monitoring of independent drives and a fresh dwell on recovery. Stop on any unbounded worker growth or unintended client command.
3. Exercise host suspend, slow I/O, controller restarts, storage replacement and vendor-specific Docker propagation. Repeat a power interruption only in a hardware lab designed for it. Verify backup integrity, acknowledged settings, no automatic replay and no surprise registration.
4. Save the exact commands, test durations, failed cases and retest results. Require independent security and accessibility review, approved project licensing, compatible notices and the complete [release checklist](RELEASES.md). Leave any unsupported combination clearly unqualified.
