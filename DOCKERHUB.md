# DiskBeacon

**How much room is left, and what filled up overnight?** DiskBeacon shows free space, storage warnings and which folders grew since your last scan. Run it on a Linux home server, NAS or VPS.

> **Release 0.1.0** · Linux AMD64 and ARM64 · [Docker Hub tags](https://hub.docker.com/r/nicxx2/diskbeacon/tags)

![DiskBeacon dashboard showing 84 GB free on the selected drive and a four-day trend](https://raw.githubusercontent.com/Nicxx2/diskbeacon/v0.1.0/docs/screenshots/overview.png)

*Dashboard with sample data. Choose one or two drives below.*

- See free space, available inodes and recent incidents on a phone or desktop.
- Set separate warning, critical and recovery thresholds for each drive.
- Compare on-demand folder scans by size or growth. Routine checks read filesystem counters.
- Add ntfy alerts with or without a download client. Download protection is optional and off by default.

[GitHub](https://github.com/Nicxx2/diskbeacon) · [Setup and upgrades](https://github.com/Nicxx2/diskbeacon/blob/v0.1.0/docs/GUIDE.md) · [Download protection](https://github.com/Nicxx2/diskbeacon/blob/v0.1.0/docs/PROTECTION.md)

## Quick start with Docker Compose

**One file, no `.env` needed** · [One drive](https://github.com/Nicxx2/diskbeacon/raw/88f059c1ee5282d5eeee7d58bfae751a86a145b4/docs/releases/0.1.0/compose.one-drive.yaml) · [Two drives](https://github.com/Nicxx2/diskbeacon/raw/88f059c1ee5282d5eeee7d58bfae751a86a145b4/docs/releases/0.1.0/compose.two-drives.yaml)

For a fresh Linux installation, download one of the **0.1.0** examples above. Save it as `compose.yaml` in a new directory, edit the quoted paths at the top and **skip to step 3**. If the file opens as text, copy the full contents. Check that the right drives are mounted and readable by UID 65532. Never use `/` or the private state directory.

The two-drive example runs a pinned BusyBox container called `prepare` to write the inline settings to a separate volume. It has no network access and cannot see your drives or account. A successful exit is expected. Both files were tested with Docker Compose 2.40.3 on Linux AMD64. For Portainer, follow the separate instructions below.

**Adding a second drive?** If you use ntfy or download clients, keep your advanced configuration. For the one-drive quick start, stop DiskBeacon and back up the state volume first. Switch to the two-drive file. Keep the same project, volume, first drive path and ID `data`. Carry over your custom labels and run `docker compose up -d --force-recreate --wait`. Sign in with your existing account.

**Adding a third drive?** In the two-drive file, copy the `x-backup` line, its read-only bind and its entry in `Volumes`. Use a unique name like `media` in place of `backup` in all three copies, including `&media`, `*media` and `/storage/media`. Set the new host path and display name. Separate the last two entries with a comma. Keep existing IDs and paths unchanged. Validate and recreate the container after backing up.

### Copy and paste with a storage variable

Use a recent Docker Compose v2 on Linux. The example monitors one folder and its filesystem. It mounts the folder read-only and stores your account and history in a separate Docker volume. No download client or external account is required.

**Just want the image?** You can pull it directly. Compose also pulls this version in step 3.

```sh
docker pull nicxx2/diskbeacon:0.1.0
```

**1. Choose a folder.** In a new project directory, create a file named `.env` with this one line. Replace the example with an existing absolute path on the Docker host. Check that the right drive is mounted and UID 65532 can read and traverse the folder. Never use `/` or a directory containing DiskBeacon’s private state.

```dotenv
BEACON_STORAGE=/srv/archive
```

**2. Save this as `compose.yaml`** beside `.env`. You can leave the server and drive names at their defaults or set `BEACON_SERVER` and `BEACON_DRIVE` in the same file.

```yaml
services:
  diskbeacon:
    image: nicxx2/diskbeacon:0.1.0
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

## Portainer

Use **Stacks → Add stack → Web editor** on a standalone Docker endpoint with Compose support. Paste the YAML above and add `BEACON_STORAGE` under **Environment variables**. Set it to the existing folder on the Docker host. You can also set `BEACON_SERVER` and `BEACON_DRIVE` here. Deploy the stack and wait for the container to become healthy.

Find the container name in Portainer. In a terminal on the Docker host, replace `CONTAINER_NAME` below, then follow step 4. The image has no interactive shell.

```sh
docker exec CONTAINER_NAME /diskbeacon -data /data/state -setup-code
```

Keep the stack name and its named volume when updating. A new volume starts with an empty dashboard and asks for a new administrator.

## Storage and updates

Stop the service and back up your state before changing the image tag. Choose an exact published version, keep the same project and volume, then repeat the first three commands in step 3. Sign in with your existing account.

- The image runs as UID 65532. Grant read and directory traversal access only as needed. The storage bind is read-only. Keep the Docker socket and host root out of the container.
- After an overdue check, the first good reading starts the recovery wait. An interrupted scan keeps the previous complete comparison.
- A bind mount can stay attached to an old drive after the host unmounts it. Verify the host mount and permissions independently.
- For custom layouts or notifications, [add a configuration file](https://github.com/Nicxx2/diskbeacon/blob/v0.1.0/docs/GUIDE.md#adding-more-drives-or-ntfy-to-a-quick-start-install) while keeping your state volume. Approve an endpoint, then test it under **Connections**. For ntfy, send a test notification and check your phone before saving.
- If the private database is missing alongside existing state, startup stops. Check the original volume and restore a complete stopped backup. If setup appears unexpectedly, stop and check the volume before proceeding. Never delete the lock or journal to restart setup.
- A writer can reach a quota while a drive still shows free space. Keep client safeguards on. Use monitor mode for unverified limits.
- The named volume stores the admin account, thresholds, scan results and history. Stop the app before backing up that volume. Keep the configuration and any secret files protected. Avoid `docker compose down -v` when updating.
- If upgrading a key-only installation, retain its existing data bind and configuration. Use the original administrator key once to create the account. Restore the earlier backup before rolling back to a key-only build.

## Optional download protection

Start with **Dry run**. You can connect qBittorrent 5.0.4 or 5.1.4, SABnzbd 4.5.3 or 4.5.5, or both. Each client needs a verified connection, an explicit path mapping, a marked mount, a positive buffer and an enabled mode. The simple Compose example above starts with storage alone.

- **Shared storage** gets one budget. Both temporary and final locations need room. If either queue has unidentified jobs, new starts and restarts on the affected drives wait for fresh, complete readings.
- **SABnzbd repair and extraction** need conservative per-job allowances for existing downloads. While SABnzbd processes files, new starts and restarts wait on both clients. New NZB submissions request neither operation.
- **Auto queue** holds trusted `.torrent` and `.nzb` files in memory until they fit. After a restart only private receipts remain. Keep the original files. Check the client before reattaching a file or retrying any uncertain action.
- **Auto pause & resume** is experimental. It requires exclusive control of dedicated headless clients on private Linux loopback and can release only a new verified DiskBeacon hold. If anyone or any other tool uses the native client, keep this mode off. Normal connections require manual restarts.

Keep client-native safeguards enabled. Docker control requires a verified child mount under a dedicated read-only `rslave` bind. Read [private recovery](https://github.com/Nicxx2/diskbeacon/blob/v0.1.0/docs/PROTECTION.md#private-automatic-recovery) before enabling control. See the [single-drive](https://github.com/Nicxx2/diskbeacon/blob/v0.1.0/protection.example.json) and [split-drive](https://github.com/Nicxx2/diskbeacon/blob/v0.1.0/protection.split.example.json) examples.

DiskBeacon uses the Apache License 2.0. The image includes /LICENSE and /THIRD_PARTY_NOTICES.txt. Keep your backup private and use the [recovery instructions](https://github.com/Nicxx2/diskbeacon/blob/v0.1.0/docs/GUIDE.md#backup-and-recovery) before changing the image or state volume.
