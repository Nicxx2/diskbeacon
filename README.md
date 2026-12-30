# DiskBeacon

**Running low on space?** DiskBeacon shows how much space is left on your Linux server, which folders grew and when to act.

![Storage dashboard with 84 GB free on Data NVMe and a graph of available space](https://raw.githubusercontent.com/Nicxx2/diskbeacon/v0.2.2/docs/screenshots/overview.png)

*Example dashboard with sample data.*

| In the dashboard | What you can do |
| --- | --- |
| Drives | Choose what to monitor. Tap the graph to compare readings. |
| Files | Scan shared folders on demand and see what grew. |
| Alerts | Set limits per drive and optionally send alerts to your phone with ntfy. |

## Portainer

> **Candidate source 0.3.0-rc.1** · The stack below installs the verified stable release.

> **Release 0.2.2** · Fresh installations only.

**Already installed?** [Upgrade your existing stack](https://github.com/Nicxx2/diskbeacon/blob/v0.2.2/docs/GUIDE.md#upgrading-an-earlier-install). Stop it and back up the state volume and keys first. Keep the same project, state volume, mounts and drive IDs. Update both image versions together if you use the reader.

**Trusted LAN only.** Use standalone Docker on Linux AMD64 or ARM64 with port `18787` free. This opens unencrypted HTTP on all interfaces, including IPv6 where enabled. Keep it off the public internet.

The isolated reader gets read-only access to `/mnt`, `/media` and `/srv`. Check that these folders, `/etc/os-release` and `/proc/1/mountinfo` exist. Only share folders the reader may access. For other paths, use **Custom storage** below. Missing folders stop deployment. Use Linux 5.12 or newer to keep nested mounts read-only.

**1. Paste once.** Open **Stacks → Add stack → Web editor**. Name the stack, paste everything below, restrict access to administrators and choose **Deploy the stack**.

```yaml
# Fresh Linux stacks on a trusted LAN only. Port 18787 opens on all interfaces.
# Only the isolated reader sees /mnt, /media and /srv. Review their contents before sharing.
services:
  reader:
    image: nicxx2/diskbeacon:0.2.2
    pull_policy: missing
    command: ["-host-reader", "-refresh-mounts", "-folder-insights", "-system-folders"]
    user: "65532:65532"
    network_mode: none
    read_only: true
    cap_drop: [ALL]
    security_opt: ["no-new-privileges:true"]
    restart: unless-stopped
    healthcheck:
      test: ["CMD", "/diskbeacon", "-reader-health"]
      interval: 30s
      timeout: 4s
      retries: 3
    volumes:
      - reader_link:/data
      - type: bind
        source: /proc/1/mountinfo
        target: /inventory
        read_only: true
        bind:
          create_host_path: false
      - type: bind
        source: /etc/os-release
        target: /sources/system
        read_only: true
        bind:
          create_host_path: false
      - type: bind
        source: /mnt
        target: /sources/mnt
        read_only: true
        bind:
          create_host_path: false
      - type: bind
        source: /media
        target: /sources/media
        read_only: true
        bind:
          create_host_path: false
      - type: bind
        source: /srv
        target: /sources/srv
        read_only: true
        bind:
          create_host_path: false
  diskbeacon:
    image: nicxx2/diskbeacon:0.2.2
    pull_policy: missing
    depends_on: [reader]
    command: ["-host-discovery", "-setup-volume", "/pairing/private", "-data", "/data/state", "-listen", "0.0.0.0:8787"]
    user: "65532:65532"
    read_only: true
    cap_drop: [ALL]
    security_opt: ["no-new-privileges:true"]
    restart: unless-stopped
    ports: ["18787:8787"]
    volumes:
      - diskbeacon_state:/data
      - setup:/pairing
      - type: volume
        source: reader_link
        target: /reader
        read_only: true
        volume:
          nocopy: true
volumes:
  diskbeacon_state:
  reader_link:
  setup:
```

**2. Create your account.** Open `http://YOUR-SERVER:18787` using your server’s LAN address. In Portainer, open **Volumes → Browse** on the volume ending in `_setup`. Download `private/setup.txt`, choose **Use file** in DiskBeacon and create your admin account. Delete the download.

<details>
<summary>No Browse button or expired code?</summary>

**No Browse button?** Open **diskbeacon → Console → Use custom command** in Portainer. Set **User** to `65532:65532`, run `/diskbeacon -pair-code` and paste the result into **Setup code**. Keep it private.

**Code expired?** The code lasts 15 minutes from startup. If setup was interrupted, try signing in first. Restart just the unclaimed **diskbeacon** container and get a new code.

</details>

**3. Choose your drives.** Name your server, tap **Choose drives**, tick the drives you want and tap **Monitor selected**. You can also choose **Decide later**. If no drives are ready, choose **Open dashboard**. Return to **Overview → Manage drives** at any time. Warnings and folder scans start off.

## On the website

- **Overview** shows space and history. Newly mounted drives under shared folders are checked about every 10 minutes. Use **Refresh** to check sooner.
- **What’s using space?** Choose **Allow scans**, then start a scan or choose folders. The gauge measures the entire drive. System scans cover shared folders only. Network storage supports capacity checks.
- **Rules** controls warnings for each drive. Scan protection stays on even with warnings off. Review the limits if a scan pauses.
- **Connections** is optional. For phone alerts, enable warnings and select the drive and events in ntfy. qBittorrent and SABnzbd start in monitor-only mode.

<details>
<summary>Missing a folder or updating an existing stack?</summary>

The standard reader sees eligible folders under `/mnt`, `/media` and `/srv`. Other locations need an explicit read-only share on the reader. Keep the existing stack and state volume. Never share the host root. If you see the setup page after an update, check the volume before making another account.

</details>

<details>
<summary>See setup and folder results</summary>

![Choose which detected drives to monitor on a phone](https://raw.githubusercontent.com/Nicxx2/diskbeacon/v0.2.2/docs/screenshots/choose-drives.png)

![Folders sorted by change between two comparable scans](https://raw.githubusercontent.com/Nicxx2/diskbeacon/v0.2.2/docs/screenshots/folders.png)

</details>

<details>
<summary>Custom storage, NAS and private access</summary>

[Download the offline setup page](https://github.com/Nicxx2/diskbeacon/raw/v0.2.2/docs/releases/0.2.2/portainer.html) for local-only access or specific shared paths. Keep the page open. Use **Copy stack YAML**, then **Copy setup code** from the same tab. This separate setup uses the builder’s code. A web setting cannot grant access beyond Docker’s read-only shares. See [custom storage](https://github.com/Nicxx2/diskbeacon/blob/v0.2.2/docs/GUIDE.md#nas-and-custom-locations).

</details>

## Docker Compose

<details>
<summary>Manual setup and native Linux</summary>

For the stack above, save the YAML as `compose.yaml` in a fresh directory, then run these commands interactively.

```sh
docker compose config -q
docker compose up -d --wait
docker compose exec diskbeacon /diskbeacon -pair-code
```

Open [DiskBeacon on the server](http://127.0.0.1:18787) and paste the one-time code. See the [installation guide](https://github.com/Nicxx2/diskbeacon/blob/v0.2.2/docs/GUIDE.md) for SSH, persistent state, manual mappings and native Linux.

[One drive](https://github.com/Nicxx2/diskbeacon/raw/v0.2.2/docs/releases/0.2.2/compose.one-drive.yaml) · [Two drives](https://github.com/Nicxx2/diskbeacon/raw/v0.2.2/docs/releases/0.2.2/compose.two-drives.yaml)

To pull this exact image separately

```sh
docker pull nicxx2/diskbeacon:0.2.2
```

</details>

[Setup and troubleshooting](https://github.com/Nicxx2/diskbeacon/blob/v0.2.2/docs/GUIDE.md) · [Download protection](https://github.com/Nicxx2/diskbeacon/blob/v0.2.2/docs/PROTECTION.md) · [Changelog](https://github.com/Nicxx2/diskbeacon/blob/v0.2.2/CHANGELOG.md)
