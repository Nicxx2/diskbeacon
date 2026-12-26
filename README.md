<p align="center">
  <img src="internal/beacon/web/icon.svg" width="72" alt="">
</p>

<h1 align="center">DiskBeacon</h1>
<p align="center"><strong>How much room is left? What filled up since yesterday?</strong></p>
<p align="center">A self-hosted storage dashboard for your Linux home server, NAS or VPS.</p>

[See it in action](#see-it-in-action) · [Portainer](#portainer) · [Docker Compose](#docker-compose) · [Setup guide](docs/GUIDE.md) · [Changelog](CHANGELOG.md)

> **Release 0.2.0** · Linux AMD64 and ARM64 · [Docker Hub tags](https://hub.docker.com/r/nicxx2/diskbeacon/tags)

**New here?** [Set up drive discovery in Portainer](#portainer) or [monitor a specific folder with Docker Compose](#docker-compose). You can add alerts and download clients later.

**Upgrading?** [Back up your state and configuration](docs/GUIDE.md#upgrading-an-earlier-install) while stopped. Keep your existing stack, volumes, drive IDs and paths. Verify your drives before restarting. Change only the image version, on both services if you use the reader.

## See it in action

Yesterday’s backup ran. Your storage warning just appeared. You have **84 GB left**. Open the dashboard to see which drive needs attention and how quickly free space has changed.

![DiskBeacon shows 84 GB free on Data NVMe, two other drives and the available space graph](docs/screenshots/overview.png)

*Screenshots show DiskBeacon with sample storage readings. All server and folder names are fictional.*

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
| Find what grew | Explore large folders and files in a scan. Compare two points on the free-space graph or check daily highs and lows for up to a year. |
| Keep routine checks light | Check filesystem counters every 30 seconds by default. Folder scans run only when you ask. |
| Get a phone alert | Add **ntfy** on its own. Alerts identify the server and drive that need attention. |
| Keep files safe | Mount only the folders you choose, read-only. DiskBeacon never deletes, moves or tidies your files. |

Storage monitoring works by itself. No cloud account, external scripts or download clients required.

<details>
<summary><strong>🧪 Try it without configuring a drive</strong></summary>

[Build an offline tour](docs/GUIDE.md#try-it-locally) with sample data. Try the controls and reload to reset everything.

For a real local reading on Linux AMD64 or ARM64, run `sh try-local.sh` from the extracted directory. The launcher creates a temporary folder with sample files, prints the setup-code command and starts the [local dashboard](http://127.0.0.1:8787). Each run starts a fresh trial. Stop with Ctrl+C.

</details>

## Portainer

**New Linux stack?** [Download the offline setup page](https://github.com/Nicxx2/diskbeacon/raw/v0.2.0/docs/releases/0.2.0/portainer.html). Open the saved file in your browser and keep that tab open for your private setup code. Use standalone Docker on [a supported Linux host](docs/GUIDE.md#automatic-discovery-in-portainer).

1. For access on the server, keep the default. To use your phone on a private LAN, choose **On my trusted home network**. This opens unencrypted HTTP on all interfaces. Keep it off the public internet.
2. Uncheck any missing or private folders. Use **NAS & custom locations** for other mounted storage. For system capacity alone, uncheck all folders. Choose **Copy stack YAML**, paste into **Stacks → Add stack → Web editor** and deploy.
3. Open `http://127.0.0.1:18787` on the server. For home network access, replace `127.0.0.1` with your server’s LAN address.
4. Return to the setup tab and choose **Copy setup code**. Paste it into DiskBeacon, create your admin account, name the server and choose drives. You can skip warnings for any drive.

**Optional connections** · Set up ntfy, qBittorrent or SABnzbd under **Connections**. Download control needs separately verified storage mappings.

**Adding a drive later?** Mount it under a shared location. Check **Overview → Manage drives** after ten minutes or choose **Refresh**. A location outside those shares needs a stack edit. Folder scans cover only shared local data you allow. Network shares support capacity checks only.

**Already installed?** [Upgrade your existing stack](docs/GUIDE.md#upgrading-an-earlier-install). Do not use the fresh setup to replace it.

### Alternative · Manual single-drive stack

Use the following steps only for the single-drive Compose example. Skip them if you used the offline setup page.

<details>
<summary><strong>Monitor one folder on port 8787 instead</strong></summary>

Use **Stacks → Add stack → Web editor** on a standalone Docker endpoint. This example uses a private loopback port and needs terminal access. Paste the single-drive Compose YAML below and add `BEACON_STORAGE` under **Environment variables**. Set it to the existing folder on the Docker host. You can also set `BEACON_SERVER` and `BEACON_DRIVE` here. Deploy the stack and wait for the container to become healthy.

Find the container name in Portainer. In a terminal on the Docker host, replace `CONTAINER_NAME` below, then follow step 4 under Docker Compose. The image has no interactive shell.

```sh
docker exec CONTAINER_NAME /diskbeacon -data /data/state -setup-code
```

Keep the stack name and its named volume when updating. A new volume starts with an empty dashboard and asks for a new administrator.

</details>

## Docker Compose

For a manual setup, choose a file below or copy the YAML in step 2. If you used the offline Portainer setup, you can skip this section.

**One file, no `.env` needed** · [One drive](https://github.com/Nicxx2/diskbeacon/raw/v0.2.0/docs/releases/0.2.0/compose.one-drive.yaml) · [Two drives](https://github.com/Nicxx2/diskbeacon/raw/v0.2.0/docs/releases/0.2.0/compose.two-drives.yaml)

For a fresh Linux installation, download one of the **0.2.0** examples above. Save it as `compose.yaml` in a new directory, edit the quoted paths at the top and **skip to step 3**. If the file opens as text, copy the full contents. Check that the right drives are mounted and readable by UID 65532. Never use `/` or the private state directory.

The two-drive example runs a pinned BusyBox container called `prepare` to write the inline settings to a separate volume. It has no network access and cannot see your drives or account. A successful exit is expected. Both files were tested with Docker Compose 2.40.3 on Linux AMD64. For automatic discovery, use the Portainer instructions above.

<details>
<summary><strong>Adding another drive to an existing Compose installation</strong></summary>

**Adding a second drive?** If you use ntfy or download clients, keep your advanced configuration. For the one-drive quick start, stop DiskBeacon and back up the state volume first. Switch to the two-drive file. Keep the same project, volume, first drive path and ID `data`. Carry over your custom labels and run `docker compose up -d --force-recreate --wait`. Sign in with your existing account.

**Adding a third drive?** In the two-drive file, copy the `x-backup` line, its read-only bind and its entry in `Volumes`. Use a unique name like `media` in place of `backup` in all three copies, including `&media`, `*media` and `/storage/media`. Set the new host path and display name. Separate the last two entries with a comma. Keep existing IDs and paths unchanged. Validate and recreate the container after backing up.

</details>

### Copy and paste with a storage variable

Use a recent Docker Compose v2 on Linux. The example monitors one folder and its filesystem. It mounts the folder read-only and stores your account and history in a separate Docker volume. No download client or external account is required.

**Just want the image?** You can pull it directly. Compose also pulls this version in step 3.

```sh
docker pull nicxx2/diskbeacon:0.2.0
```

**1. Choose a folder.** In a new project directory, create a file named `.env` with this one line. Replace the example with an existing absolute path on the Docker host. Check that the right drive is mounted and UID 65532 can read and traverse the folder. Never use `/` or a directory containing DiskBeacon’s private state.

```dotenv
BEACON_STORAGE=/srv/archive
```

**2. Save this as `compose.yaml`** beside `.env`. You can leave the server and drive names at their defaults or set `BEACON_SERVER` and `BEACON_DRIVE` in the same file.

```yaml
services:
  diskbeacon:
    image: nicxx2/diskbeacon:0.2.0
    pull_policy: missing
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

**3. Start DiskBeacon.** Run these commands in the project directory. The last command prints the one-time setup code for a new installation.

```sh
docker compose config -q
docker compose pull diskbeacon
docker compose up -d --wait
docker compose exec diskbeacon /diskbeacon -data /data/state -setup-code
```

**4. Create your administrator account.** Open [http://127.0.0.1:8787](http://127.0.0.1:8787) on the Docker host. Paste the code, choose a username and set a password of 12 to 128 characters. Keep the code and password out of YAML, stack variables and logs.

**Using a remote NAS or VPS?** The port is private to the server. On your computer, replace `user@your-nas` with your SSH login and run the following command. Leave it running and open the same local link on your computer. Keep this HTTP port off the public internet.

```sh
ssh -N -L 8787:127.0.0.1:8787 user@your-nas
```

If setup loses the connection, choose **Retry dashboard** to check your session. **If a previous installation asks for a new administrator, stop and check the original project and state volume.** Keep both when updating. If **Retry sign out** appears, the dashboard is hidden but the session may still be active. Retry before leaving a shared device.

## 🚦 Will the next download fit?

Run **qBittorrent**, **SABnzbd** or both. When they share a disk, DiskBeacon gives them a single budget. If a 75 GB download has 3 TB free at its destination but only 18 GB left in its temporary budget, it waits. The dashboard shows **57 GB short** on the drive that matters. Smaller jobs can still get through.

This experimental feature is off by default. **Dry run** previews holds. **Pause only** stops eligible downloads under pressure. **Auto queue** also submits trusted `.torrent` and `.nzb` files queued in DiskBeacon after a stable fit. These modes leave restarts to you. Keep the original files and native space limits.

**Want hands-off recovery?** On [dedicated private Linux clients](docs/PROTECTION.md#private-automatic-recovery), **Auto pause & resume** can restart a download DiskBeacon paused in this session after every affected drive recovers. Choose **Keep paused** to override it. Leave this option off if you or another app use the native controls. Neither client identifies who last paused a job.

**After a restart**, check the native queue first. DiskBeacon remembers waiting items without storing their files. Re-enable Auto queue and choose **Reattach original** or **Forget receipt**. The simple Docker setup monitors a direct bind. Commands require a [verified child mount](docs/PROTECTION.md#protecting-a-docker-mount).

<details>
<summary><strong>See both queues and configure protection</strong></summary>

![Protection panel showing the staging drive 57 GB short, the final drive with 3 TB available and a smaller job continuing](docs/screenshots/protection.png)

This screenshot uses sample jobs. **An empty download queue can still mean a busy drive.** While SABnzbd repairs or unpacks files, DiskBeacon shows why both clients are waiting. New starts need a fresh space check once processing finishes. If either client leaves out a job identity, new starts and restarts on shared drives wait for complete readings. Jobs on independent drives can still proceed.

Working on an SSD and finishing on a hard drive? Start with the [two-drive example](protection.split.example.json). Shared paths on the same filesystem still count against one budget. Existing SABnzbd jobs can use explicit repair and unpack allowances. DiskBeacon submits new NZBs with those options off. Read the [supported versions, limits and setup instructions](docs/PROTECTION.md) before enabling controls. Curious how we test it? The [offline transfer lab](docs/TESTING.md#phase-8-transfer-lab) uses a local torrent peer, a local news server and deliberately damaged sample files.

</details>

## 🔔 Want a heads-up on your phone?

Choose **Connections → Add connection → ntfy**. Select the drives and events you care about. Test the connection and send a test notification. Once it arrives, save the connection. You can use ntfy on its own.

<details>
<summary><strong>More drives, optional connections and troubleshooting</strong></summary>

- [Add multiple drives or bring your existing configuration](docs/GUIDE.md#docker-with-a-configuration-file).
- [Understand capacity, missing mounts and partial scans](docs/GUIDE.md#reading-the-dashboard).
- [Back up and restore your installation](docs/GUIDE.md#backup-and-recovery).
- [Keep download connections in monitor mode](docs/GUIDE.md#optional-connections) to review estimates without sending commands.

</details>

## ✨ What’s new

**In 0.2** · [Set up a new Linux stack in Portainer](docs/GUIDE.md#automatic-discovery-in-portainer). Pick drives in the browser and skip warnings on any you just want to watch. When you mount a drive under a shared location, check **Manage drives** for a new arrival.

Tap the graph to compare two saved readings. Choose a day, week, month or year. Open a folder in a completed scan to see which of the largest files it contains. The system drive only shows folders you shared for scanning.

**Trying DiskBeacon for the first time?** Start with storage alone. Add ntfy for alerts, or connect a download client to preview which jobs fit. On shared storage, an unidentified queue entry now blocks new starts and restarts for both clients until the queue is complete and capacity is stable again. [Read the release notes](CHANGELOG.md).

<details>
<summary><strong>More changes in the 0.1 series</strong></summary>

A drive warning can change while your ntfy server is offline. DiskBeacon now keeps the latest pending alert for each drive. If a download client’s credentials change, DiskBeacon checks the other clients sharing that storage again before sending a command.

Corrected the clock on your NAS? You can scan again without waiting for the old timestamp to pass. If your list of [download exclusions fills up](docs/PROTECTION.md#when-the-exclusion-list-is-full), DiskBeacon shows how to make room. It keeps exclusions for job identities it can still match in your saved queues.

Lost contact while editing drive rules? DiskBeacon marks the readings offline and keeps your draft for that drive. Large queues now have **Previous jobs** and **Next jobs** so you can reach every decision.

An interrupted sign-in now has a retry button. The [backup and recovery guide](docs/GUIDE.md#backup-and-recovery) covers restoring a stopped Docker backup into a separate volume. See [qualification limits](docs/EVIDENCE.md#010-release-scope) before enabling controls on a NAS.

</details>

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

[Build and test locally](docs/GUIDE.md#development) · [Agent instructions](AGENTS.md) · [Test register](docs/TESTING.md) · [Verification results](docs/EVIDENCE.md) · [Release guide](docs/RELEASES.md) · [Docker Hub overview](DOCKERHUB.md)

[Contribute](CONTRIBUTING.md) · [Report a security issue privately](SECURITY.md)

DiskBeacon is licensed under the [Apache License 2.0](LICENSE). Included dependencies retain their [own licences and notices](THIRD_PARTY_NOTICES.txt).
