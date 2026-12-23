# DiskBeacon

Find out which drive is filling up, how much space is left and which folders grew since your last scan. DiskBeacon runs on your Linux server and works without any external accounts.

- Check capacity, free inodes and recent incidents from a phone or desktop.
- Set separate warning, critical and recovery limits for each drive.
- Compare on-demand folder scans by size or growth. Routine checks read filesystem counters.
- Add ntfy alerts when you want them. No download client required.

DiskBeacon never deletes or moves your files. Storage and alerts work independently of download clients.

## Quick start with Docker Compose

<!-- source-start -->
The Docker Hub repository is [nicxx2/diskbeacon](https://hub.docker.com/r/nicxx2/diskbeacon). This development build uses a local image. Build from the DiskBeacon source directory on your Linux Docker host with BuildKit and Compose v2.

```sh
docker build --label "org.opencontainers.image.version=$(cat VERSION)" -t diskbeacon:local .
```

**When a version is published**, you can skip the build and use `compose.hub.yaml` from the source bundle as `compose.yaml`. Set `DISKBEACON_VERSION` in `.env` to an exact [published tag](https://hub.docker.com/r/nicxx2/diskbeacon/tags) without a leading `v`. The YAML below is for a local build. Keep the same Compose project and state volume when switching.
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

**Upgrading an existing configuration?** Keep the original state volume. Use direct, regular files for optional setup and provider credentials. Keep them outside monitored paths, restrict write access and avoid links. Test changed connections again. Browser requests must match the actual origin of the HTTP listener. Forwarded headers do not change it.

## Portainer

Build `diskbeacon:local` on the same Docker engine first. In **Stacks → Add stack → Web editor**, paste the YAML above and set `BEACON_STORAGE` under **Environment variables**. Optionally set `BEACON_SERVER` and `BEACON_DRIVE` to friendly names. Use a standalone Docker stack with Compose support. Leave automatic image pulling off for this private build.

After starting the stack, find the container name in Portainer. From the Docker host terminal, replace `CONTAINER_NAME` in the command below.

```sh
docker exec CONTAINER_NAME /diskbeacon -data /data/state -setup-code
```

Keep the stack name and its named volume when updating. A new volume starts with an empty dashboard and asks for a new administrator.

## Storage and updates

- The image runs as UID 65532. Grant read and directory traversal access only as needed. The storage bind is read-only. Keep the Docker socket and host root out of the container.
- After an overdue check, the first good reading starts the recovery wait. An interrupted scan keeps the previous complete comparison.
- A bind mount can stay attached to an old drive after the host unmounts it. Verify the host mount and permissions independently.
- For extra drives or notifications, use the configuration-file example in the source bundle. Approve an endpoint, then test and save it under **Connections**.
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

Keep client-native safeguards enabled. Docker control requires a verified child mount under a dedicated read-only `rslave` bind. Read the private recovery section of `docs/PROTECTION.md` before enabling control. See `protection.example.json` and `protection.split.example.json` in the source bundle.

DiskBeacon uses the Apache License 2.0. The image includes /LICENSE and /THIRD_PARTY_NOTICES.txt. Keep your backup private and use the recovery instructions in docs/GUIDE.md before changing the image or state volume.
