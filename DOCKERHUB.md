# DiskBeacon

**How much room is left, and what filled up overnight?** DiskBeacon shows free space, storage warnings and which folders grew since your last scan. Run it on a Linux home server, NAS or VPS.

> **Release 0.2.0** · Linux AMD64 and ARM64 · [Docker Hub tags](https://hub.docker.com/r/nicxx2/diskbeacon/tags)

![DiskBeacon dashboard showing 84 GB free on the selected drive and a four-day trend](https://raw.githubusercontent.com/Nicxx2/diskbeacon/v0.2.0/docs/screenshots/overview.png)

*The dashboard uses sample readings. Start with storage alone and add connections when you need them.*

**Already installed?** [Upgrade your current stack](https://github.com/Nicxx2/diskbeacon/blob/v0.2.0/docs/GUIDE.md#upgrading-an-earlier-install) to keep your account, drive settings and history. The setup page is for fresh installations.

## Portainer

**[Download the offline setup page](https://github.com/Nicxx2/diskbeacon/raw/v0.2.0/docs/releases/0.2.0/portainer.html)** · Automatic drive discovery for a new [standalone Docker stack on Linux](https://github.com/Nicxx2/diskbeacon/blob/v0.2.0/docs/GUIDE.md#automatic-discovery-in-portainer).

Save the link above as `portainer.html` and open the file in your browser. If you see source code, go back and use **Save link as** or **Download link**. **Keep the setup tab open.** Reloading it generates a different private code.

1. **Choose access.** On the server, keep the default. For a phone or another computer on your private network, choose **On my trusted home network**. This opens unencrypted HTTP on all interfaces. Keep it off the public internet.
2. **Choose storage.** Under **Storage**, uncheck any missing or private folders. Uncheck all three to see just the system drive’s capacity. For other mounted storage, open **NAS & custom locations**.
3. **Deploy.** Choose **Copy stack YAML**. In Portainer, open **Stacks → Add stack → Web editor**, name your stack, paste the YAML and select **Deploy the stack**.
4. **Create your admin account.** Open `http://YOUR-SERVER:18787` using your server’s LAN address, or `http://127.0.0.1:18787` on the server. Return to the original tab, select **Copy setup code**, then paste it into DiskBeacon.
5. **Pick your drives.** Name your server, select the drives to watch, choose **Monitor selected** and turn on warnings only where you want them. You can also skip this and use **Overview → Manage drives** later.

**That’s it for Portainer.** On a trusted home network you can do this without a terminal, an `.env` file or YAML edits. Skip the manual Docker Compose section.

**Adding a drive?** Mount it under a shared folder. Check **Manage drives** after ten minutes or choose **Refresh**. Storage outside those folders needs a stack edit. The isolated reader has read-only access to the folders you share.

**Want folder reports?** For system drive folders, open **NAS & custom locations**, share the data folders and select **System drive → Allow shared folder scans** before copying the YAML. In DiskBeacon, enable **Allow folder scans** for each local drive you want to scan. Network shares support capacity checks only.

## What can I do in the dashboard?

- **Watch free space.** Check available space, reserved blocks and free inodes. Tap or click the graph to compare readings, from the last day to a year of recorded daily highs and lows.
- **See what grew.** Scan a shared local drive or selected folders. Expand a folder to find large files. Compare two complete scans of the same selection to see what changed.
- **Choose warnings per drive.** For example, warn at 15 GB free, go critical at 5 GB and recover after five minutes at or above 20 GB. Leave warnings off on drives you just want to watch.
- **Get phone alerts.** Open **Connections → Add connection → ntfy**. Select drives and events, test the connection, send a test notification and save. You can also choose **New storage detected**. No download client is required.

<details>
<summary><strong>Optional download protection</strong></summary>

Connect clients under **Connections**. Saving a client starts in monitor-only mode. For protection, start with **Dry run**. You can use qBittorrent 5.0.4 or 5.1.4, SABnzbd 4.5.3 or 4.5.5, or both. To control downloads, each client needs a verified connection, an explicit path mapping, a marked mount, a positive buffer and an enabled mode. Discovery alone never authorises download commands.

- **Shared storage** gets one budget. Both temporary and final locations need room. If either queue has unidentified jobs, new starts and restarts on the affected drives wait for fresh, complete readings.
- **SABnzbd repair and extraction** need conservative per-job allowances for existing downloads. While SABnzbd processes files, new starts and restarts wait on both clients. New NZB submissions request neither operation.
- **Auto queue** holds trusted `.torrent` and `.nzb` files in memory until they fit. After a restart only private receipts remain. Keep the original files. Check the client before reattaching a file or retrying any uncertain action.
- **Auto pause & resume** is experimental. It requires exclusive control of dedicated headless clients on private Linux loopback and can release only a new verified DiskBeacon hold. If anyone or any other tool uses the native client, keep this mode off. Standard modes require confirmation to resume an existing hold.

Keep client-native safeguards enabled. Docker control requires a verified child mount under a dedicated read-only `rslave` bind. Read [private recovery](https://github.com/Nicxx2/diskbeacon/blob/v0.2.0/docs/PROTECTION.md#private-automatic-recovery) before enabling control. See the [single-drive](https://github.com/Nicxx2/diskbeacon/blob/v0.2.0/protection.example.json) and [split-drive](https://github.com/Nicxx2/diskbeacon/blob/v0.2.0/protection.split.example.json) examples.

</details>

## Upgrades and backups

Disable download control and let pending work finish. Stop DiskBeacon and its reader if present. Back up the full state volume, including keys, and save the working configuration. Keep the same project, volumes, drive IDs and paths. Verify the drives, change the image version on both services if using the reader, and restart. Sign in with your existing account.

- Updating an older installation keeps its original storage setup. It does not add the discovery reader. Keep existing configuration files and secret mounts.
- If setup appears unexpectedly, stop and check the original state volume. Never delete the lock, journal or volume to restart setup. Avoid `docker compose down -v` when updating.
- For rollback, restore the previous image, configuration and matching stopped backup together. See [backup and recovery](https://github.com/Nicxx2/diskbeacon/blob/v0.2.0/docs/GUIDE.md#backup-and-recovery).
- On key-only installations, retain the original data bind and configuration. Use the existing administrator key once to create the account.

## Docker Compose

**Manual setup only.** Use this alternative for fixed paths on a Linux host with terminal access. If you already deployed the generated Portainer stack on port `18787`, you’re done.

<details>
<summary><strong>Fixed storage paths and terminal commands</strong></summary>

**Manual examples without an `.env` file** · [One drive](https://github.com/Nicxx2/diskbeacon/raw/v0.2.0/docs/releases/0.2.0/compose.one-drive.yaml) · [Two drives](https://github.com/Nicxx2/diskbeacon/raw/v0.2.0/docs/releases/0.2.0/compose.two-drives.yaml)

Save your choice as `compose.yaml` in a new directory. Edit the quoted paths at the top, then **skip to step 3**. Check that the right drives are mounted and readable by UID 65532. Never share `/` or DiskBeacon’s private state. In the two-drive example, the networkless `prepare` helper writes the settings and exits. This is expected.

**One drive with an `.env` file**

The following example monitors one folder and its filesystem. It requires an existing host path, uses port `8787` on the server only and stores the account and history in a named volume. It does not discover drives.

**1. Choose a folder.** In a new project directory, create a file named `.env` with this one line. Replace the example with an existing absolute path on the Docker host. Check that the right drive is mounted and UID 65532 can read and traverse the folder. Never use `/` or a directory containing DiskBeacon’s private state.

```dotenv
BEACON_STORAGE=/srv/archive
```

**2. Save this manual single-drive YAML as `compose.yaml`** beside `.env`. You can leave the server and drive names at their defaults or set `BEACON_SERVER` and `BEACON_DRIVE` in the same file.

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

**3. Start DiskBeacon.** Run these commands in the project directory with a recent Docker Compose v2. The last command prints the one-time setup code for a new installation.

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

**Using this manual YAML in Portainer?** Set `BEACON_STORAGE` under **Environment variables** to the existing host folder and deploy. Find the container name in Portainer. Replace `CONTAINER_NAME` in the command below, run it on the Docker host and follow step 4. The image has no interactive shell.

```sh
docker exec CONTAINER_NAME /diskbeacon -data /data/state -setup-code
```

**Only need the image?** Step 3 already pulls this version. To pull it separately, run the following command.

```sh
docker pull nicxx2/diskbeacon:0.2.0
```

The image runs as UID 65532. Keep the Docker socket and host root out of the container. A direct bind can stay attached to an old drive after the host unmounts it. Verify the mount and permissions independently. For custom layouts, see [configuration files and additional drives](https://github.com/Nicxx2/diskbeacon/blob/v0.2.0/docs/GUIDE.md#docker-with-a-configuration-file).

</details>

DiskBeacon uses the [Apache License 2.0](https://github.com/Nicxx2/diskbeacon/blob/v0.2.0/LICENSE). The image includes `/LICENSE` and `/THIRD_PARTY_NOTICES.txt`.

[GitHub](https://github.com/Nicxx2/diskbeacon) · [Setup and upgrades](https://github.com/Nicxx2/diskbeacon/blob/v0.2.0/docs/GUIDE.md) · [Download protection](https://github.com/Nicxx2/diskbeacon/blob/v0.2.0/docs/PROTECTION.md)
