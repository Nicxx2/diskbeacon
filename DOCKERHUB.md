# DiskBeacon

**How much room is left, and what filled up overnight?** DiskBeacon shows free space, storage warnings and which folders grew since your last scan. Run it on a Linux home server, NAS or VPS.

> **Release 0.2.0** · Linux AMD64 and ARM64 · [Docker Hub tags](https://hub.docker.com/r/nicxx2/diskbeacon/tags)

![DiskBeacon dashboard showing 84 GB free on the selected drive and a four-day trend](https://raw.githubusercontent.com/Nicxx2/diskbeacon/v0.2.0/docs/screenshots/overview.png)

*The dashboard uses sample readings. Start with storage alone and add connections when you need them.*

- Tap the free-space graph to compare readings, from the last day to a year of recorded highs and lows.
- Set warning, critical and recovery thresholds per drive, or watch free space without low-space alerts.
- Explore large files and folders in an on-demand scan. Compare scans to see what grew.
- Connect ntfy, qBittorrent or SABnzbd in the browser. Download protection is off by default.

[GitHub](https://github.com/Nicxx2/diskbeacon) · [Setup and upgrades](https://github.com/Nicxx2/diskbeacon/blob/v0.2.0/docs/GUIDE.md) · [Download protection](https://github.com/Nicxx2/diskbeacon/blob/v0.2.0/docs/PROTECTION.md)

## Portainer

**New Linux stack?** [Download the offline setup page](https://github.com/Nicxx2/diskbeacon/raw/v0.2.0/docs/releases/0.2.0/portainer.html). Open the saved file in your browser and keep that tab open for your private setup code. Use standalone Docker on [a supported Linux host](https://github.com/Nicxx2/diskbeacon/blob/v0.2.0/docs/GUIDE.md#automatic-discovery-in-portainer).

1. For access on the server, keep the default. To use your phone on a private LAN, choose **On my trusted home network**. This opens unencrypted HTTP on all interfaces. Keep it off the public internet.
2. Uncheck any missing or private folders. Use **NAS & custom locations** for other mounted storage. For system capacity alone, uncheck all folders. Choose **Copy stack YAML**, paste into **Stacks → Add stack → Web editor** and deploy.
3. Open `http://127.0.0.1:18787` on the server. For home network access, replace `127.0.0.1` with your server’s LAN address.
4. Return to the setup tab and choose **Copy setup code**. Paste it into DiskBeacon, create your admin account, name the server and choose drives. You can skip warnings for any drive.

**Optional connections** · Set up ntfy, qBittorrent or SABnzbd under **Connections**. Download control needs separately verified storage mappings.

**Adding a drive later?** Mount it under a shared location. Check **Overview → Manage drives** after ten minutes or choose **Refresh**. A location outside those shares needs a stack edit. Folder scans cover only shared local data you allow. Network shares support capacity checks only.

**Already installed?** [Upgrade your existing stack](https://github.com/Nicxx2/diskbeacon/blob/v0.2.0/docs/GUIDE.md#upgrading-an-earlier-install). Do not use the fresh setup to replace it.

### Alternative · Manual single-drive stack

Use the following steps only for the single-drive Compose example. Skip them if you used the offline setup page.

Use **Stacks → Add stack → Web editor** on a standalone Docker endpoint. This example uses a private loopback port and needs terminal access. Paste the single-drive Compose YAML below and add `BEACON_STORAGE` under **Environment variables**. Set it to the existing folder on the Docker host. You can also set `BEACON_SERVER` and `BEACON_DRIVE` here. Deploy the stack and wait for the container to become healthy.

Find the container name in Portainer. In a terminal on the Docker host, replace `CONTAINER_NAME` below, then follow step 4 under Docker Compose. The image has no interactive shell.

```sh
docker exec CONTAINER_NAME /diskbeacon -data /data/state -setup-code
```

Keep the stack name and its named volume when updating. A new volume starts with an empty dashboard and asks for a new administrator.

## Docker Compose

For a manual setup, choose a file below or copy the YAML in step 2. If you used the offline Portainer setup, you can skip this section.

**One file, no `.env` needed** · [One drive](https://github.com/Nicxx2/diskbeacon/raw/v0.2.0/docs/releases/0.2.0/compose.one-drive.yaml) · [Two drives](https://github.com/Nicxx2/diskbeacon/raw/v0.2.0/docs/releases/0.2.0/compose.two-drives.yaml)

For a fresh Linux installation, download one of the **0.2.0** examples above. Save it as `compose.yaml` in a new directory, edit the quoted paths at the top and **skip to step 3**. If the file opens as text, copy the full contents. Check that the right drives are mounted and readable by UID 65532. Never use `/` or the private state directory.

The two-drive example runs a pinned BusyBox container called `prepare` to write the inline settings to a separate volume. It has no network access and cannot see your drives or account. A successful exit is expected. Both files were tested with Docker Compose 2.40.3 on Linux AMD64. For automatic discovery, use the Portainer instructions above.

**Adding a second drive?** If you use ntfy or download clients, keep your advanced configuration. For the one-drive quick start, stop DiskBeacon and back up the state volume first. Switch to the two-drive file. Keep the same project, volume, first drive path and ID `data`. Carry over your custom labels and run `docker compose up -d --force-recreate --wait`. Sign in with your existing account.

**Adding a third drive?** In the two-drive file, copy the `x-backup` line, its read-only bind and its entry in `Volumes`. Use a unique name like `media` in place of `backup` in all three copies, including `&media`, `*media` and `/storage/media`. Set the new host path and display name. Separate the last two entries with a comma. Keep existing IDs and paths unchanged. Validate and recreate the container after backing up.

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

## Storage and updates

**Upgrading an existing stack?** Disable download control and let pending work finish. Stop DiskBeacon and its reader if present. Back up the entire state volume, including keys, and save your configuration. Keep the same project, volumes, drive IDs and paths. Verify your drives. Update the image on both services if you use the reader. Restart and sign in with your existing account. Changing the image alone keeps your current storage setup.

- The image runs as UID 65532. Grant read and directory traversal access only as needed. The storage bind is read-only. Keep the Docker socket and host root out of the container.
- After an overdue check, the first good reading starts the recovery wait. An interrupted scan keeps the previous complete comparison.
- A bind mount can stay attached to an old drive after the host unmounts it. Verify the host mount and permissions independently.
- For deployment-managed connections or custom layouts, [add a configuration file](https://github.com/Nicxx2/diskbeacon/blob/v0.2.0/docs/GUIDE.md#adding-more-drives-or-ntfy-to-a-quick-start-install) while keeping your state volume. Approve an endpoint, then test it under **Connections**. For ntfy, send a test notification and check your phone before saving.
- If the private database is missing alongside existing state, startup stops. Check the original volume and restore a complete stopped backup. If setup appears unexpectedly, stop and check the volume before proceeding. Never delete the lock or journal to restart setup.
- To get phone alerts, choose **Connections → Add connection → ntfy**, select drives and events, then test and save. No download client is required.
- A writer can reach a quota while a drive still shows free space. Keep client safeguards on. Use monitor mode for unverified limits.
- The named volume stores the admin account, thresholds, scan results and history. Stop the app before backing up that volume. Keep the configuration and any secret files protected. Avoid `docker compose down -v` when updating.
- If upgrading a key-only installation, retain its existing data bind and configuration. Use the original administrator key once to create the account. Restore the earlier backup before rolling back to a key-only build.

## Optional download protection

Connect clients under **Connections**. Saving a client starts in monitor-only mode. For protection, start with **Dry run**. You can use qBittorrent 5.0.4 or 5.1.4, SABnzbd 4.5.3 or 4.5.5, or both. To control downloads, each client needs a verified connection, an explicit path mapping, a marked mount, a positive buffer and an enabled mode. The simple Compose example above starts with storage alone.

- **Shared storage** gets one budget. Both temporary and final locations need room. If either queue has unidentified jobs, new starts and restarts on the affected drives wait for fresh, complete readings.
- **SABnzbd repair and extraction** need conservative per-job allowances for existing downloads. While SABnzbd processes files, new starts and restarts wait on both clients. New NZB submissions request neither operation.
- **Auto queue** holds trusted `.torrent` and `.nzb` files in memory until they fit. After a restart only private receipts remain. Keep the original files. Check the client before reattaching a file or retrying any uncertain action.
- **Auto pause & resume** is experimental. It requires exclusive control of dedicated headless clients on private Linux loopback and can release only a new verified DiskBeacon hold. If anyone or any other tool uses the native client, keep this mode off. Normal connections require manual restarts.

Keep client-native safeguards enabled. Docker control requires a verified child mount under a dedicated read-only `rslave` bind. Read [private recovery](https://github.com/Nicxx2/diskbeacon/blob/v0.2.0/docs/PROTECTION.md#private-automatic-recovery) before enabling control. See the [single-drive](https://github.com/Nicxx2/diskbeacon/blob/v0.2.0/protection.example.json) and [split-drive](https://github.com/Nicxx2/diskbeacon/blob/v0.2.0/protection.split.example.json) examples.

DiskBeacon uses the Apache License 2.0. The image includes /LICENSE and /THIRD_PARTY_NOTICES.txt. Keep your backup private and use the [recovery instructions](https://github.com/Nicxx2/diskbeacon/blob/v0.2.0/docs/GUIDE.md#backup-and-recovery) before changing the image or state volume.
