<p align="center">
  <img src="internal/beacon/web/icon.svg" width="72" alt="">
</p>

<h1 align="center">DiskBeacon</h1>
<p align="center"><strong>How much room is left? What filled up since yesterday?</strong></p>
<p align="center">A self-hosted storage dashboard for your Linux home server, NAS or VPS.</p>

[See it in action](#see-it-in-action) · [Docker Compose](#docker-compose) · [Portainer](#portainer) · [Setup guide](docs/GUIDE.md) · [Changelog](CHANGELOG.md)

> **Release candidate 0.1.0-rc.1 · Build from source** · [Run with Docker](#docker-compose) or [try a sample folder on Linux](docs/GUIDE.md#try-it-locally). If you have an earlier install, [keep your current state and configuration](docs/GUIDE.md#upgrading-an-earlier-install) before switching builds.

## See it in action

Yesterday’s backup ran. Your storage warning just appeared. You have **84 GB left**. Open the dashboard to see which drive needs attention and how quickly free space has changed.

![DiskBeacon shows 84 GB free on Data NVMe, two other drives and a four-day capacity trend](docs/screenshots/overview.png)

*Screenshots show the working app with sample storage readings. All server and folder names are fictional.*

<details>
<summary><strong>📸 Find the folder that grew, adjust drive rules, and see the phone layout</strong></summary>

### What changed overnight?

Run **Scan folders**. After two comparable scans, sort by **Change**. In this example, Photos is the largest folder, but Backups grew by **58 GB**. That’s where to look first.

![Folder results sorted by growth with Backups up 58 GB and Temporary down 3 GB](docs/screenshots/folders.png)

### Give each drive its own limits

Use percentages on a small drive and GB on your big archive. Set the recovery wait so one brief rise in free space won’t clear the alert too early.

![Drive rules with separate warning, critical and recovery thresholds and a five-minute wait](docs/screenshots/rules.png)

### From first sign-in to a quick check on your phone

<p align="center">
  <a href="docs/screenshots/setup.png"><img src="docs/screenshots/setup.png" width="46%" alt="Create the first local administrator with a one-time setup code"></a>
  <a href="docs/screenshots/phone.png"><img src="docs/screenshots/phone.png" width="34%" alt="Dark mode storage warning on a phone with drive selector and capacity gauge"></a>
</p>

</details>

## ⚡ At a glance

| You want to… | DiskBeacon helps you… |
| --- | --- |
| Catch a full disk early | Check free space, reserved blocks and free inodes. See when the last reading was taken. |
| Know when a drive disappears | Spot missing, changed or stale storage and review recent incidents. |
| Keep routine checks light | Check filesystem counters every 30 seconds by default. Folder scans run only when you ask. |
| Get a phone alert | Add **ntfy** on its own. Alerts identify the server and drive that need attention. |
| Keep files safe | Mount only the folders you choose, read-only. DiskBeacon never deletes, moves or tidies your files. |

Storage monitoring works by itself. No cloud account, external scripts or download clients required.

<details>
<summary><strong>🧪 Try it without configuring a drive</strong></summary>

[Build an offline tour](docs/GUIDE.md#try-it-locally) with sample data. Try the controls and reload to reset everything.

For a real local reading on Linux AMD64 or ARM64, run `sh try-local.sh` from the extracted directory. The launcher creates a temporary folder with sample files, prints the setup-code command and starts the [local dashboard](http://127.0.0.1:8787). Each run starts a fresh trial. Stop with Ctrl+C.

</details>

## Docker Compose

<!-- source-start -->
The Docker Hub repository is [nicxx2/diskbeacon](https://hub.docker.com/r/nicxx2/diskbeacon). For a local image, run this command from the DiskBeacon source directory on a Linux Docker host with BuildKit and Compose v2.

```sh
docker build --label "org.opencontainers.image.version=$(cat VERSION)" -t diskbeacon:local .
```

**When a version is published**, you can skip the build and use [compose.hub.yaml](compose.hub.yaml) as `compose.yaml`. Set `DISKBEACON_VERSION` in `.env` to an exact [published tag](https://hub.docker.com/r/nicxx2/diskbeacon/tags) without a leading `v`. The YAML below is for a local build. Keep the same Compose project and state volume when switching.
<!-- source-end -->

Set **one required value** in a file named `.env` beside `compose.yaml`. Replace the example with an existing absolute directory on the Docker host. Verify the correct disk is mounted first. Never choose `/` or a directory containing DiskBeacon’s private state.

```dotenv
BEACON_STORAGE=/srv/archive
```

Use the supplied `compose.yaml` or copy it here.

```yaml
services:
  diskbeacon:
    image: diskbeacon:local
    pull_policy: never
    command:
      - -single-volume
      - /storage/data
      - -server
      - "${BEACON_SERVER:-Home NAS}"
      - -drive
      - "${BEACON_DRIVE:-Data}"
      - -data
      - /data/state
      - -listen
      - "0.0.0.0:8787"
    ports:
      - "127.0.0.1:8787:8787"
    volumes:
      - diskbeacon_state:/data
      - type: bind
        source: "${BEACON_STORAGE:?Set BEACON_STORAGE to an existing absolute storage path}"
        target: /storage/data
        read_only: true
        bind:
          create_host_path: false
    read_only: true
    cap_drop: [ALL]
    security_opt: ["no-new-privileges:true"]
    restart: unless-stopped

volumes:
  diskbeacon_state:
```

Start DiskBeacon with Docker Compose v2. After the health check passes, read your one-time setup code in the terminal.

```sh
docker compose up -d --wait
docker compose exec diskbeacon /diskbeacon -data /data/state -setup-code
```

Open [DiskBeacon on this machine](http://127.0.0.1:8787). Paste the code, choose a username and save a password of 12 to 128 characters. Next time you’ll need only your username and password. Keep both the code and password out of YAML, stack variables and logs.

If the connection drops during setup, choose **Retry dashboard**. DiskBeacon checks the session without creating another account. **If an existing installation asks you to create an administrator, stop and check the original project and state volume.**

Keep the dashboard on loopback or use the SSH tunnel below. Use a trusted browser profile. If **Retry sign out** appears, the dashboard is hidden but the server may still have an active session. Retry before leaving a shared device.

**Using a remote NAS?** The port is private to the server. From your computer, use `ssh -N -L 8787:127.0.0.1:8787 user@your-nas` with your own SSH login, then open the same link. Keep the tunnel open while you use the dashboard.

The container runs as UID 65532 with a read-only filesystem. It needs permission to read the selected folder. Account settings, rules, scans and history live in the private named volume. **Keep that volume when updating.** For optional labels, see [the example environment file](.env.example).

## Portainer

<details>
<summary><strong>Use the same YAML in a Portainer stack</strong></summary>

Build `diskbeacon:local` on the same Docker engine first. In **Stacks → Add stack → Web editor**, paste the YAML above and set `BEACON_STORAGE` under **Environment variables**. Optionally set `BEACON_SERVER` and `BEACON_DRIVE` to friendly names. Use a standalone Docker stack with Compose support. Leave automatic image pulling off for this private build.

After starting the stack, find the container name in Portainer. From the Docker host terminal, replace `CONTAINER_NAME` in the command below.

```sh
docker exec CONTAINER_NAME /diskbeacon -data /data/state -setup-code
```

Keep the stack name and its named volume when updating. A new volume starts with an empty dashboard and asks for a new administrator.

</details>

## 🚦 Will the next download fit?

Run **qBittorrent**, **SABnzbd** or both. When they share a disk, DiskBeacon gives them a single budget. If a 75 GB download has 3 TB free at its destination but only 18 GB left in its temporary budget, it waits. The dashboard shows **57 GB short** on the drive that matters. Smaller jobs can still get through.

This experimental feature is off by default. **Dry run** previews holds. **Pause only** stops eligible downloads under pressure. **Auto queue** also submits trusted `.torrent` and `.nzb` files queued in DiskBeacon after a stable fit. These modes leave restarts to you. Keep the original files and native space limits.

**Want hands-off recovery?** On [dedicated private Linux clients](docs/PROTECTION.md#private-automatic-recovery), **Auto pause & resume** can restart a download DiskBeacon paused in this session after every affected drive recovers. Choose **Keep paused** to override it. Leave this option off if you or another app use the native controls. Neither client identifies who last paused a job.

**After a restart**, check the native queue first. DiskBeacon remembers waiting items without storing their files. Re-enable Auto queue and choose **Reattach original** or **Forget receipt**. The simple Docker setup monitors a direct bind. Commands require a [verified child mount](docs/PROTECTION.md#protecting-a-docker-mount).

<details>
<summary><strong>See both queues and configure protection</strong></summary>

![Protection panel showing the staging drive 57 GB short, the final drive with 3 TB available and a smaller job continuing](docs/screenshots/protection.png)

This screenshot uses sample jobs. **An empty download queue can still mean a busy drive.** While SABnzbd repairs or unpacks files, DiskBeacon shows why both clients are waiting. New starts need a fresh space check once processing finishes. If either client leaves out a job identity, new starts and restarts on shared drives wait for complete readings. Jobs on independent drives can still proceed.

Working on an SSD and finishing on a hard drive? Start with the [two-drive example](protection.split.example.json). Shared paths on the same filesystem still count against one budget. Existing SABnzbd jobs can use explicit repair and unpack allowances. DiskBeacon submits new NZBs with those options off. Read the [supported versions, limits and setup instructions](docs/PROTECTION.md) before enabling controls. Try the offline preview under **Connections → Add connection** first. Curious how we test it? The [offline transfer lab](docs/TESTING.md#phase-8-transfer-lab) uses a local torrent peer, a local news server and deliberately damaged sample files.

</details>

## 🔔 Want a heads-up on your phone?

You can use ntfy even if all you run is a backup server. [Configure your server and topic](docs/GUIDE.md#optional-connections), then choose **Connections → Add connection → ntfy**. Test the connection, send a test message if you want to check delivery, and save. No external service is contacted on a fresh install.

<details>
<summary><strong>More drives, optional connections and troubleshooting</strong></summary>

- [Add multiple drives or bring your existing configuration](docs/GUIDE.md#docker-with-a-configuration-file).
- [Understand capacity, missing mounts and partial scans](docs/GUIDE.md#reading-the-dashboard).
- [Back up and restore your installation](docs/GUIDE.md#backup-and-recovery).
- [Keep download connections in monitor mode](docs/GUIDE.md#optional-connections) to review estimates without sending commands.

</details>

## ✨ What’s new

**Trying DiskBeacon for the first time?** Start with storage alone. Add ntfy for alerts, or connect a download client to preview which jobs fit. On shared storage, an unidentified queue entry now blocks new starts and restarts for both clients until the queue is complete and capacity is stable again. [Read the candidate notes](CHANGELOG.md).

A drive warning can change while your ntfy server is offline. DiskBeacon now keeps the latest pending alert for each drive. If a download client’s credentials change, DiskBeacon checks the other clients sharing that storage again before sending a command.

Corrected the clock on your NAS? You can scan again without waiting for the old timestamp to pass. If your list of [download exclusions fills up](docs/PROTECTION.md#when-the-exclusion-list-is-full), DiskBeacon shows how to make room. It keeps exclusions for job identities it can still match in your saved queues.

Lost contact while editing drive rules? DiskBeacon marks the readings offline and keeps your draft for that drive. Large queues now have **Previous jobs** and **Next jobs** so you can reach every decision.

An interrupted sign-in now has a retry button. The [backup and recovery guide](docs/GUIDE.md#backup-and-recovery) covers restoring a stopped Docker backup into a separate volume. The [pre-release audit](docs/PRE-RELEASE.md) explains who can safely test this build and which checks remain.

**Before upgrading**, keep your original project name, volume, configuration and a stopped backup. Omit unused settings instead of setting individual flags or paths to JSON `null`. Keep credentials outside monitored folders. [Read the upgrade notes](docs/GUIDE.md#upgrading-an-earlier-install).

<details>
<summary><strong>Earlier development highlights</strong></summary>

Keyboard focus now stays with an open help section when a drive refreshes. The chart and form borders have stronger contrast. Repeated actions identify the client or download they affect. Signing out clears private views across tabs when browser storage is available.

**Before upgrading**, make sure optional credentials are direct files outside monitored paths. A failed connection retest now requires a fresh successful test before saving. See the [security and accessibility review](docs/SECURITY-ACCESSIBILITY.md) for all changes and known limits.

If DiskBeacon finds signs of an existing installation but the database is gone, it now stops before setup. A [recovery rehearsal](docs/QUALIFICATION.md) caught a settings change that could disappear after a sudden shutdown. The updated build preserved that change on reboot. [Check the upgrade steps](docs/GUIDE.md#upgrading-an-earlier-install) before switching builds.

If a drive stops responding, DiskBeacon keeps its last good reading and waits for stable checks when it returns. Interrupted folder scans now keep the last complete comparison. The [workload tests](docs/TESTING.md#phase-9-workloads-and-recovery) exercise a million files, drive failures and two busy download queues.

Earlier work added shared download budgets, selective holds, first-run admin setup, one-drive Compose, drive rules, a capacity chart, incident history, folder growth comparisons, ntfy alerts and read-only download estimates. [See the changelog](CHANGELOG.md) for all changes and [the roadmap](ROADMAP.md) for work in progress.

</details>

## Development

[Build and test locally](docs/GUIDE.md#development) · [Agent instructions](AGENTS.md) · [Test register](docs/TESTING.md) · [Verification results](docs/EVIDENCE.md) · [Release guide](docs/RELEASES.md) · [Docker Hub draft](DOCKERHUB.md)

[Contribute](CONTRIBUTING.md) · [Report a security issue privately](SECURITY.md)

DiskBeacon is licensed under the [Apache License 2.0](LICENSE). Included dependencies retain their [own licences and notices](THIRD_PARTY_NOTICES.txt).
