# DiskBeacon

<img src="https://img.shields.io/docker/pulls/nicxx2/diskbeacon" alt="Docker pulls"> <img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="Apache 2.0 licence"> <img src="https://img.shields.io/github/stars/Nicxx2/diskbeacon" alt="GitHub stars">

**Where did my free space go?** DiskBeacon tracks the drives on your Linux server. Check a reading, see which shared folders grew and get a warning before a drive fills up.

![Storage dashboard with 84 GB free on Data NVMe and a graph of available space](https://raw.githubusercontent.com/Nicxx2/diskbeacon/v0.4.0/docs/screenshots/overview.png)

*A sample drive with 84 GB free. Storage monitoring works on its own.*

| In the dashboard | What you can do |
| --- | --- |
| Drives | Choose which drives to follow. Tap the graph to compare readings. |
| Files | Scan all shared folders or pick a few. Explore the results by size or change. |
| Alerts | Choose limits and ntfy topics for each drive. |

## Portainer

> **Release 0.4.0** · Fresh installations only.

**Already installed?** [Upgrade your existing stack](https://github.com/Nicxx2/diskbeacon/blob/v0.4.0/docs/GUIDE.md#upgrading-an-earlier-install). Stop it and back up its state volume and keys first. Keep the project, volumes, mounts and drive IDs. Update both images together if you use the reader.

**Trusted LAN only.** Use standalone Docker on Linux AMD64 or ARM64 with port `18787` free. This opens unencrypted HTTP on all interfaces, including IPv6 where enabled. Keep it off the public internet.

**Check the shared folders.** The isolated reader gets read-only access to `/mnt`, `/media` and `/srv`. Only share data it may read. These folders, `/etc/os-release` and `/proc/1/mountinfo` must exist or deployment stops. Use Linux 5.12 or newer for read-only nested mounts. For different paths, see **Custom storage** below.

**1. Paste once.** Open **Stacks → Add stack → Web editor**. Name the stack, paste everything below, restrict access to administrators and choose **Deploy the stack**.

```yaml
# Fresh Linux stacks on a trusted LAN only. Port 18787 opens on all interfaces.
# Only the isolated reader sees /mnt, /media and /srv. Review their contents before sharing.
services:
  reader:
    image: nicxx2/diskbeacon:0.4.0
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
    image: nicxx2/diskbeacon:0.4.0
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

**2. Create your account.** Open `http://YOUR-SERVER:18787` using your server’s LAN address. In Portainer, find the volume ending in `_setup` under **Volumes**. Choose **Browse** and download `private/setup.txt`. In DiskBeacon, select **Use file**, create your admin account and delete the download. Keep the file private.

<details>
<summary>No Browse button or expired code?</summary>

**No Browse button?** Open **diskbeacon → Console → Use custom command** in Portainer. Set **User** to `65532:65532`, run `/diskbeacon -pair-code-wait` and paste the first line into **Setup code**. Press Enter to close the console. Keep it private.

**Code expired?** The code lasts 15 minutes from startup. If setup was interrupted, try signing in first. Restart just the unclaimed **diskbeacon** container and get a new code.

</details>

**3. Choose your drives.** Name your server. Tap **Choose drives**, tick the ready drives you want and tap **Monitor selected**. You can also choose **Decide later**. If no drives are ready, choose **Open dashboard** and return to **Overview → Manage drives** later.

Warnings and folder scans start off. Open **Low-space warnings** to switch on alerts for individual drives. Each switch saves immediately.

## On the website

- **Overview** shows the current reading. Expand **Recent activity** for earlier events. New mounts under shared folders are checked about every 10 minutes. Use **Refresh** under **Other storage** to check sooner.
- **What’s using space?** Select **Allow scans**, then start a scan or use **Choose folders**. The gauge measures the whole drive. System scans cover shared folders only. Network storage supports capacity checks.
- **Rules** shows how many GB each percentage represents. Choose **Apply to other drives** to reuse the limits. Timing and the warning switch stay separate unless selected. Scan protection stays on even with warnings off. If low space pauses a scan, choose **Review limits**.
- **Connections** is optional. For phone alerts, subscribe in ntfy, then test and save a topic for your chosen drives and events. qBittorrent and SABnzbd start in monitor-only mode.

<details>
<summary>Missing a folder?</summary>

Inside an existing share, use **Choose folders**. A folder outside those shares needs read-only access on the reader. Never share the host root.

With scans allowed on a healthy system drive, open **Manage drives → Server shared folders → Manage shared folders**. You can also start from a drive card. Edit the list and choose **Review changes**. If your stack matches the standard settings, confirm **Use full YAML** and select **Copy full YAML**. For a custom or local build, keep your settings and edit only **reader → volumes**.

If copying fails, choose **Download YAML** for a full stack, or copy the selected text manually. Back up the stopped installation and update the **same stack** in Portainer. DiskBeacon remembers verified shares after the update. Closing the editor discards drafts. [Check requirements and rollback steps](https://github.com/Nicxx2/diskbeacon/blob/v0.4.0/docs/GUIDE.md#manage-shared-folders).

</details>

<details>
<summary>See drive selection, folder results, rules and the phone dashboard</summary>

![Choose which detected drives to monitor on a phone](https://raw.githubusercontent.com/Nicxx2/diskbeacon/v0.4.0/docs/screenshots/choose-drives.png)

![Folders sorted by change between two comparable scans](https://raw.githubusercontent.com/Nicxx2/diskbeacon/v0.4.0/docs/screenshots/folders.png)

![Drive rules with percentage limits and estimated gigabytes](https://raw.githubusercontent.com/Nicxx2/diskbeacon/v0.4.0/docs/screenshots/rules.png)

![Phone dashboard with the selected drive and free space](https://raw.githubusercontent.com/Nicxx2/diskbeacon/v0.4.0/docs/screenshots/phone.png)

</details>

<details>
<summary>Custom storage, NAS and private access</summary>

[Download the offline setup page](https://github.com/Nicxx2/diskbeacon/raw/v0.4.0/docs/releases/0.4.0/portainer.html) for local-only access or specific shared paths. Keep the page open. Use **Copy stack YAML**, then **Copy setup code** from the same tab. This separate setup uses the builder’s code. A web setting cannot grant access beyond Docker’s read-only shares. See [custom storage](https://github.com/Nicxx2/diskbeacon/blob/v0.4.0/docs/GUIDE.md#nas-and-custom-locations).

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

Open [DiskBeacon on the server](http://127.0.0.1:18787) and paste the one-time code. See the [installation guide](https://github.com/Nicxx2/diskbeacon/blob/v0.4.0/docs/GUIDE.md) for SSH, persistent state, manual mappings and native Linux.

[One drive](https://github.com/Nicxx2/diskbeacon/raw/v0.4.0/docs/releases/0.4.0/compose.one-drive.yaml) · [Two drives](https://github.com/Nicxx2/diskbeacon/raw/v0.4.0/docs/releases/0.4.0/compose.two-drives.yaml)

To pull this exact image separately

```sh
docker pull nicxx2/diskbeacon:0.4.0
```

</details>

<details>
<summary>Optional Android sounds for ntfy</summary>

Give several topics the same sound or choose a different sound for each group. Quiet hours and a single morning reminder are optional. [Tasker project and setup instructions](https://github.com/Nicxx2/diskbeacon/blob/v0.4.0/docs/TASKER.md) · Experimental, requires Android testing.

</details>

[Setup and troubleshooting](https://github.com/Nicxx2/diskbeacon/blob/v0.4.0/docs/GUIDE.md) · [Download protection](https://github.com/Nicxx2/diskbeacon/blob/v0.4.0/docs/PROTECTION.md) · [Changelog](https://github.com/Nicxx2/diskbeacon/blob/v0.4.0/CHANGELOG.md)
