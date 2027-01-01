# DiskBeacon setup and administration

[Back to the quick start](../README.md#portainer) · [First sign-in](#first-sign-in) · [Forgot your password?](#password-recovery) · [Upgrade guide](#upgrading-an-earlier-install)

A local Linux storage dashboard with optional alerts, download estimates and opt-in protection. [Pull the published Docker image](#using-a-published-docker-image) or run a local build.

## DiskBeacon 0.4.0

**New installation?** Check [Docker Hub](https://hub.docker.com/r/nicxx2/diskbeacon/tags) for `nicxx2/diskbeacon:0.4.0` on your platform. On a trusted Linux LAN, copy the [0.4.0 Portainer YAML](releases/0.4.0/compose.yaml) and follow [one-paste setup](#one-paste-setup). This stack opens port 18787 and shares `/mnt`, `/media` and `/srv` read-only with the isolated reader.

For a different layout, choose the [custom Portainer builder](releases/0.4.0/portainer.html), [one-drive example](releases/0.4.0/compose.one-drive.yaml) or [two-drive example](releases/0.4.0/compose.two-drives.yaml). The custom builder generates its own setup code. Keep the tab open. The manual examples require existing storage paths.

**Already installed?** [Upgrade your existing stack](#upgrading-an-earlier-install) to preserve your account, settings and history. After signing in, [manage shared folders](#manage-shared-folders) or [review ntfy alerts](#03--connections-and-ntfy). The [offline dashboard](preview.html) uses sample data.

- **Setup** · For an unclaimed installation without Browse, use the web container’s private console as `65532:65532`. Run `/diskbeacon -pair-code-wait` as one command. Copy the first line before the window closes. Enter ends the session early. Reopening it never extends the 15-minute setup window. Logs contain instructions only.
- **Folders** · Look under **Manage drives → Server shared folders** or a healthy monitored drive. The editor verifies the system drive’s existing extra shares only. With no verified grant, use local reader entries with your current stack. Config folders can contain credentials. Keep them private and share a separate data folder. For a confirmed standard stack use **Download YAML** if the browser blocks copying. Review the downloaded file and remove it after use.
- **Rules** · Start with the drive you want to copy from. Expand **Apply to other drives** and select some or all available drives. Check the count. Limits apply once to the whole selection. Timing and the warning switch copy only when requested. With hidden limits, explicitly choose to copy the switch alone. An invalid limit or stale drive blocks the entire save. Check the dashboard before retrying an interrupted save.
- **Connections** · Use the eye to view a newly typed topic. Saved topics and access tokens stay private. [Optional Android sounds](TASKER.md) run on the phone and require no server changes.

## Testing 0.4.0-rc.1

See the [candidate instructions](https://github.com/Nicxx2/diskbeacon/blob/v0.4.0-rc.1/docs/GUIDE.md#testing-040-rc1) and [verification results](EVIDENCE.md#040-release-candidate).

## DiskBeacon 0.3.0

For the previous version, use the [0.3.0 stack](releases/0.3.0/compose.yaml) and [matching guide](https://github.com/Nicxx2/diskbeacon/blob/v0.3.0/docs/GUIDE.md#diskbeacon-030). The older console command is `/diskbeacon -pair-code`.

## Testing 0.3.0-rc.1

See the [candidate instructions](https://github.com/Nicxx2/diskbeacon/blob/v0.3.0-rc.1/docs/GUIDE.md#testing-030-rc1) and [verification results](EVIDENCE.md#030-release-candidate).

## DiskBeacon 0.2.2

See the [0.2.2 installation guide](https://github.com/Nicxx2/diskbeacon/blob/v0.2.2/docs/GUIDE.md#diskbeacon-022), [scans and alerts](#scans-and-alerts-in-022) and [verified images](EVIDENCE.md#022-release).

## DiskBeacon 0.2.1

For the previous version, see the [0.2.1 guide](https://github.com/Nicxx2/diskbeacon/blob/v0.2.1/docs/GUIDE.md#diskbeacon-021) and [verified images](EVIDENCE.md#021-release).

## Testing 0.2.2-rc.1

See the [candidate installer and upgrade notes](https://github.com/Nicxx2/diskbeacon/blob/v0.2.2-rc.1/docs/GUIDE.md#testing-022-rc1) and [verification results](EVIDENCE.md#022-release-candidate).

## Scans and alerts in 0.2.2

**What do my percentages mean?** In **Drive rules**, enter the critical, warning and recovery percentages. With a current capacity reading, the preview shows each limit in GB. You can cancel without changing the saved rules.

**Why is my scan paused?** Open **What’s using space? → Review limits**. The drive can be monitored silently while its safety limits remain active. For example, 5% of a 2 TB drive is 100 GB. With 46 GB available, the default critical limit has been reached. After a critical reading, available space must rise above the warning limit and free inodes must exceed 5% where measured. A safe drive can scan during the recovery wait. Adjust limits only after checking how much room your work and any protected downloads need. Turning on warnings is optional.

**Why is the scan much smaller than the drive usage?** The bar compares listed groups within a report. A selection, a partial scan or the top 100 groups can cover only part of the drive. The live gauge also reflects other files, filesystem overhead and changes since the report. Reserved space is separate. Sparse files, hard links and shared blocks can make folder estimates differ from other tools.

**Include more folders** helps with the standard two-service Linux stack. If the reader has scans or system folder sharing turned off, open **What’s using space? → Show sharing instructions** first. The standard stack already includes both reader options. After allowing scans, use **Choose folders** to see eligible shares. For a different existing local data folder on the system drive, follow these steps.

1. Make a stopped backup of the existing state and stack configuration. Check the real folder and its parents on the Docker host. Exclude secrets, links, nested mounts, and private or application data. A read-only bind can still expose file contents to the reader.
2. Select **Include more folders** and enter only the extra host paths. Do not paste credentials or a stack. The guide runs locally in the browser. It checks spelling and common unsafe locations but cannot verify the host or see your complete stack.
3. Use **Copy entries**. On a browser without clipboard access, copy the selected text manually. In Portainer, edit your existing stack. Append the entries under **reader → volumes**, alongside the read-only storage binds. Check the indentation, existing shares and the limit of eight extras. Keep the original setup, ports and volumes.
4. Update the stack and review **Manage drives**. Confirm an original drive only with independent evidence. Review scan permission and choose the folders again if needed. Granting access does not start a scan. To undo the change, remove only the added entries and update the same stack.

**What survived an update?** Sign in and open the server name for state volume guidance. Check the actual server name, monitored drives, rules, history and connections. A recognised account alone cannot establish that every setting was restored.

**Will I receive an alert?** Connections identifies muted low-space routes and links to the affected drive. Separate outage and discovery choices still apply. A test is a single explicit message, even on a disabled topic.

**Missing drive on an ntfy topic?** Other monitored drives keep their own alert settings. To re-enable a disabled topic, resume monitoring the missing drive or use **Edit** to remove its assignment and save.

## 0.3 · Setup and recovery

1. **Create admin account**. Use the private setup file or code for your installation. In Portainer, open **Where do I find my code?** for the volume and console instructions. If the code expires, restart just the **diskbeacon** container, choose **Check again** and get the new file. Keep the original stack and volumes.
2. **Your server**. Keep the suggested name or type a new one. **Choose drives** opens the full list. Only **Monitor selected** starts monitoring those drives. **Decide later** opens the dashboard with monitoring off. You can return through **Manage drives**. A drive marked **Needs access** still needs a read-only share or permission.

Open **Low-space warnings** for switches that save immediately. **Review drive rules** finishes setup and opens Rules. Folder scans remain a separate choice.

**Connection interrupted?** Use **Retry dashboard** to check your session. This sends no password or setup code. If another tab changed setup, copy any name you want to keep before choosing **Use current name**. Reopen the drive list and select again.

**Welcome back** means an account already exists. Open **Can’t sign in?** for help or follow [Password recovery](#password-recovery). Check your drives, rules, connections and history after a reinstall. If you expected your account and see registration instead, verify the original state volume before proceeding.

## 0.3 · Download protection

Open **Connections**. If your client supports protection, expand its current mode and start with **Dry run**. Opening the menu leaves the mode unchanged. The [protection guide](PROTECTION.md) explains the requirements for each mode.

Active protection appears above saved connections. Look for an uncertain command first, then held downloads. **Keep paused** prevents an eligible hold from restarting. **Resume now** requires a separate confirmation and fresh checks on every affected drive. **Other downloads** expands routine decisions. The order on screen never changes which file can start.

**Disable all** stops future commands and leaves existing pauses in place. It keeps only receipts for pending files, so retain the originals. If an action is unconfirmed, check the client directly before doing anything else. An acknowledgement leaves automation off.

## 0.3 · Connections and ntfy

Open **Connections** and choose **Add connection** → **ntfy**. Name the topic so you can recognise it later. If you use your own server, set its URL first. Enter your private topic and any access token. Changing the server clears both entries.

Open **Drives and alerts** to choose what goes where. Use **Add topic** for a different destination, up to eight in total. **New storage detected** applies to the whole server and works without selecting a drive.

**Test connection** checks the server. **Send test notification** sends one message. Check your device, then choose **Save connection**. **Change** lets you revise and retest. If a reply is lost, check your device or the saved connection before trying again.

On a saved topic, **Send test** asks before sending and leaves automatic alerts unchanged. **Disabled** turns off automatic delivery for the whole topic. **Some alerts off** means drive rules mute low-space alerts for one or more drives. Follow the link to review those rules. For a missing drive, resume monitoring or explicitly remove its assignment in **Edit**.

**Edit** keeps the saved private destination unless you choose **Replace topic, server or token** or the app asks you to verify it again. If the connection or its assigned drives change during an edit, go back and reopen it. Saving a download client starts in monitor-only mode.

## 0.3 · Rules and safeguards

Open **Drive rules**. Set **Critical**, **Warning** and **Recovery** in increasing order. Percentages show an estimate in GB under each field while a current reading is available. Switching units keeps the numbers, so check all three before saving.

**Timing** shows the check interval and recovery wait. Expand it to edit seconds. The default checks free space every 30 seconds and waits for five continuous minutes at or above the recovery limit. Folder scans run on demand.

**Low-space warnings** can stay off. Choose **Edit limits and timing** to review the safeguards. For example, with 5% critical and 10% warning, scans pause at 5% free or less. You can scan again above 10% if enough inodes are free. **How do limits work?** explains the inode thresholds. Changing the limits can also affect download protection on configured drives.

**Save rules** takes you to the first invalid entry. If the reply is lost, check the saved settings before trying again. **Reload rules** discards your draft and shows the latest settings. **Cancel** leaves without sending changes.

## 0.3 · Manage drives

In setup or **Overview → Manage drives**, tick the drives you want. **Select all** skips unavailable drives. The number on **Monitor selected** tells you how many you’ll add. **Close** or Escape discards your selection. To allow manual folder scans, tick **Allow folder scans** after choosing eligible drives. Changing the selection clears this permission request.

Expand a monitored drive to **Save name**. To stop checks, open **Stop monitoring** and choose **Confirm stop**. Your files stay in place. DiskBeacon keeps the rules and history under normal retention and clears scan permission, the folder selection and the report.

If the reader goes offline, check the reader container and choose **Retry reader**. When the list changes, choose **Review current list** and check the drive again. If a save is unconfirmed, check the current list before retrying. [Confirm the original, reconnect a moved drive or start fresh for a replacement](#reconnecting-a-drive) only after verifying which drive you have.


## Manage shared folders

**Available since 0.3.0.** The 0.2.2 image offers [extra reader entries](#scans-and-alerts-in-022). The folder editor and full YAML option below require the newer build.

**Already shared?** Use **Choose folders** to scan inside a shared location. No stack change is needed. The gauge measures the filesystem. Scans cover only folders available to the isolated reader.

**Need a folder outside those shares?** For an existing local data folder on the system drive, follow these steps.

1. In 0.4.0 open **Manage drives → Server shared folders → Manage shared folders** or start from a healthy monitored drive. In 0.3.0 open **What’s using space? → Include more folders → Manage shared folders** on the system drive with scans allowed. DiskBeacon asks the reader which extra locations it can verify. The standard folders `/mnt`, `/media` and `/srv` stay in place.
2. Edit a path, choose **Add folder**, or select **Remove**. Use **Undo** to restore an original row. Check the real folder, its parents and its contents on the host. Exclude private data, links and nested mounts. Read-only access can still expose file contents. Keep at most eight extra folders. DiskBeacon cannot check a proposed path before you share it.
3. Choose **Review changes**. An edit removes one mapping and adds another. Check each removal. Removing a mapping leaves the files in place. Edits stay in the open dialog. Copying changes nothing on your server.
4. For a standard stack on a trusted LAN, compare the installed stack with the standard template. Only if the extra folders differ, confirm **Use full YAML** and select **Copy full YAML**. If copying fails in 0.4.0, choose **Download YAML** and open the file privately. Check both image tags, the port, setup method and volumes. The standard stack exposes port 18787 on all interfaces.
5. For a custom stack, keep your YAML. Remove only the marked reader binds, then append any copied entries under **reader → volumes**. If the editor cannot verify every share, the [extra entries guide](#scans-and-alerts-in-022) still helps with additions. Check for overlaps yourself. If copying is blocked, copy the selected text manually.
6. Back up your stack and stopped state volume before applying changes. Update the **same stack** in Portainer. Check **Manage drives** and allow scans again if asked. Reopen the editor to see what the reader verified after the update or a restart. If the update failed, check the deployed stack. Restore the previous YAML in that stack to undo the change.

DiskBeacon cannot read your Portainer configuration or change Docker access. Full YAML requires the standard pairing setup, the default reader shares on the system drive, automatic refresh, a recognised version and direct HTTP access on port 18787. When in doubt, keep your current stack and use only reader entries. Keep copied paths and backups private.

**Built from source?** Keep both `diskbeacon:local` images and `pull_policy: never`. The full template uses numbered registry images. A local build can show a published version number while containing newer features. Use reader entries only in this case.

## Testing 0.2.1-rc.1

For the earlier test build, see the [candidate installer and notes](https://github.com/Nicxx2/diskbeacon/blob/v0.2.1-rc.1/docs/GUIDE.md#testing-021-rc1) and [verification results](EVIDENCE.md#021-release-candidate).

## Try it locally

The source ZIP needs Go 1.26.12 and access to the pinned Go modules. The optional Linux review ZIP also includes unsigned executables for x86-64 and ARM64. Use a recent Linux kernel with openat2 support and an ordinary user account. Run from the extracted DiskBeacon directory.

```sh
sh try-local.sh
```

The launcher creates a fresh private trial under /tmp, starts DiskBeacon on [the local dashboard](http://127.0.0.1:8787) and prints a command to read the one-time setup code in another terminal. If your extractor lost the Linux executable permission, restore it with `chmod +x bin/diskbeacon-linux-*`. If the binary is absent the launcher builds from source using Go 1.26.12.

The trial shows real filesystem capacity for the filesystem containing that temporary directory. Folder analysis stays inside the newly created sample tree. Stop with Ctrl+C. Keep the printed directory if you want to inspect it. Each launch creates a new trial. DiskBeacon never deletes the trial tree.

An optional standalone HTML review page uses sample data, simulated actions and no server. It resets on reload. It cannot measure disks. Recreate it with `python3 -B scripts/offline.py ../DiskBeacon-preview.html` after installing the browser test dependencies.

## Use your own configuration

Write a local `diskbeacon.json`. Directories are allowlisted at startup. The browser cannot add new filesystem paths. No drives is a valid configuration.

```json
{
  "Server": "Home NAS",
  "Volumes": [
    {"ID":"archive","Name":"Archive HDD","Path":"/srv/archive","RequireMount":true},
    {"ID":"projects","Name":"Projects","Path":"/srv/projects"}
  ]
}
```

Use stable unique IDs. Set `RequireMount` on paths expected to be mount roots. A missing path never falls back to its parent. A plain directory intentionally observes its containing filesystem. To add evidence of identity, set `Marker` to the name of an existing operator-managed regular file at that root, such as `archive-identity-7`. DiskBeacon checks its presence and never creates it. A pinned container bind can remain available after a host unmount. See [the protected mount setup](PROTECTION.md#protecting-a-docker-mount) for Docker commands. The first valid marked observation in this build records a local identity fingerprint. A changed device, root inode or marker metadata can block subsequent checks, including after restarting. Avoid editing, touching or renaming the marker. Renaming it back can still change its recorded metadata. Verify the actual drive, its contents and its mappings before deliberately enrolling a different existing marker name in the configuration. Back up state first. A re-created container alone can change a mount ID without invalidating the saved device fingerprint. Confirm the host mount separately. A device, mount or directory identity change observed while running requires operator inspection and a restart. Choose a new ID when repurposing a volume to avoid mixing history.

```sh
mkdir -m 700 data
./bin/diskbeacon-linux-amd64 -config diskbeacon.json -data ./data
```

Use `diskbeacon-linux-arm64` on 64-bit ARM. In a source checkout, use `go run -buildvcs=false ./cmd/diskbeacon -config diskbeacon.json -data ./data`. The dashboard defaults to 127.0.0.1 port 8787. For an unauthenticated, loopback-only readout with no persistence, scans or integrations, add `-read-only`. Keep the default authenticated mode on shared machines. For access from another machine use an SSH tunnel to loopback. Do not expose HTTP to the internet.

Run with a dedicated, local state directory outside all monitored paths. Its parent must exist without symlinks. Use an account with only read access to targets.

## First sign-in

Open the local dashboard. Use the single-use setup code from `data/admin.key` for a native installation, or follow the [setup instructions for your Docker stack](#first-run-guide-in-02). The native binary also supports `-data ./data -setup-code` while setup is pending. With `-key-file`, supply a protected file containing 32 random bytes encoded in 64 hex characters and use that value directly. Never place the password in an environment variable or pass it as a command argument.

Choose a case-sensitive username of 1–64 ASCII letters, digits, dots, underscores or hyphens, beginning with a letter or digit. Choose a separate password of 12–128 characters. Save both in a password manager. The server stores one administrator with a random 16-byte salt and a PBKDF2-HMAC-SHA256 hash using 600,000 iterations. The original code file stays private on disk but cannot create another account or sign in after setup. A pre-setup backup still permits its original code. Protect all backups.

**If the connection drops**, use **Retry dashboard**. This only reads the session. A successful claim can leave you signed in or require a normal sign-in if the cookie did not arrive. A completed claim cannot be repeated. Choose **Sign out** to end a possible session on a shared device. If another tab created the administrator, sign in with those credentials. Never remove the database or create a fresh volume to resolve a browser problem.

The password check and setup share a limit of eight failed attempts per minute. Private sessions expire after eight hours and end on restart. Use loopback or a trusted SSH tunnel. The built-in HTTP server does not encrypt traffic. Keep a trusted hostname and browser profile for DiskBeacon. Cookies can cross ports on one host. The session cookie is HTTP-only, same-site Strict and restricted to the API path. Do not rely on port numbers or cookie paths to separate untrusted services. The HTTP listener requires a matching browser origin and ignores forwarded origin headers.

**Signing out** clears the private view. When storage is available, the browser shares a pending flag with other tabs on that origin. It contains no credentials. If the server reply is lost, use **Retry sign out** after reconnecting. Assume the old session may still be active until confirmed. Clear site cookies before leaving a shared browser. Signing out does not stop monitoring or disarm previously authorised protection.

### One-paste setup

For a fresh standalone Linux Docker stack use the [0.4.0 YAML](releases/0.4.0/compose.yaml) after confirming image availability. For a local source build use the [development quick start](quickstart.md). The 0.2.0 image cannot use the private setup volume.

**Trusted LAN only.** Port 18787 publishes plain HTTP on all available interfaces, including IPv6 where enabled. Keep the host off public networks. For a remote machine use `127.0.0.1:18787:8787` with the SSH tunnel below. A proxy changing the scheme or Host can break sign-in. Never disable origin checks.

1. Check that the chosen image is available, port 18787 is free, and `/proc/1/mountinfo`, `/etc/os-release`, `/mnt`, `/media` and `/srv` exist. Empty directories are fine. Only share those trees if the isolated reader may read them. For other layouts use the [custom setup](#nas-and-custom-locations). Missing sources stop deployment before the website opens.
2. In Portainer choose **Stacks → Add stack → Web editor**. Use a fresh stack name. Paste the complete [0.4.0 stack](releases/0.4.0/compose.yaml) once. Use [compose.quickstart.yaml](../compose.quickstart.yaml) only for a local build. Leave access set to **Administrators** and deploy. Open `http://your-server:18787` on your trusted network.
3. In Portainer choose **Volumes → Browse** on the volume ending in `_setup`. Open **private** and download **setup.txt**. In DiskBeacon tap **Use file**, select it, then create the administrator. Delete the download. Keep Portainer, the file and any clipboard copies private. No code appears in the logs.
4. Name your server. Tap **Choose drives**, select the drives to watch, then tap **Monitor selected**. Review **Low-space warnings** if you want them and select **Open dashboard**. Folder scans need separate permission and an explicit scan.

**Prefer to skip selection?** Choose **Decide later**. When no drive is ready, use **Open dashboard**. You can return to **Overview → Manage drives** at any time. If the reader is offline, check the reader container in Portainer. For **Needs access**, check the shared folder and its permissions. Avoid granting access to the host root.

**Setup volume error?** Check that only the dedicated setup volume is mounted at `/pairing`. DiskBeacon rejects unexpected files in its private directory. Keep your files, correct the mount and restart the web container. Leave the state volume at `/data` alone.

**No Browse button?** In the **diskbeacon** container choose **Console → Use custom command**. Enter `/diskbeacon -pair-code-wait`, set **User** to `65532:65532` and connect. Paste the first line in **Setup code**. Press Enter to close the console. For Compose, run `docker compose exec diskbeacon /diskbeacon -pair-code-wait` interactively in the stack directory. If you named the file `compose.quickstart.yaml`, use `docker compose -f compose.quickstart.yaml exec diskbeacon /diskbeacon -pair-code-wait`. Keep the console private. If neither route is available, choose the offline builder below for a separate fresh stack.

The file expires 15 minutes after web startup. If it expires or the download is lost, restart just the **diskbeacon** container. Check again in the website and get the new file. If the reply was interrupted, reload and try signing in first. Keep the state volume. Once claimed, restarting cannot reopen setup. If storage is damaged, stop and restore a matching private state backup. Never share a setup volume between stacks or include it in a backup.

#### Scan from Overview

In 0.4.0, the quick-start stack already includes the reader options. Choose a drive and scroll to **What’s using space?**.

1. Choose **Allow scans**. This only saves permission. You can leave a drive on capacity monitoring alone.
2. Choose **Scan all shared** on the system drive or **Scan whole drive** on a verified local data drive. For a smaller scan, choose **Choose folders**.
3. Tap **›** beside a folder to look inside. Tick a folder to include its eligible contents. Use **Back** to pick from another location. A dash in a checkbox means you selected something inside. Choose **Scan selected** to start. Longer scans show an entry count. **Cancel scan** stops the walk.
4. Sort by **Size** or **Change**. Expand a folder to see more detail or open **Largest files**. The report estimates allocated space. After two complete scans of the same selection, changes appear beside matching paths. A missing comparison can mean a file was outside the earlier top ten. An incomplete report shows skipped entries and does not replace the last complete comparison. Wait five seconds between reports.

**If saving fails**, DiskBeacon keeps the previous selection and marks the report incomplete. Check free space, permissions and the original private state volume. Once you have fixed the problem, restart DiskBeacon with that same volume. Review the saved selection before starting another scan. Restarting never starts a scan.

**Next time**, use **Scan selected** to repeat the verified selection, even after restarting the app. **Choose folders** lets you change it. **Clear selection** clears the draft. Scan a new selection to save it, or expand **All shared folders** or **Whole drive** for a broader scan. To remove access, clear the selection and discard results, use **Manage drives → your drive → Turn off scans**. Capacity monitoring continues.

**Missing folder?** For folders outside the standard shares, see [Manage shared folders](#manage-shared-folders). Inside the picker, open each level separately. The picker goes five levels deep and lists up to 128 eligible folders per level. You can choose up to 32 folders, fewer for deep selections. If a folder moves, access changes or a filesystem cannot reliably identify it after an edit, check the original storage and choose the folders again. A failed selection never switches to a broader scan.

**What’s included?** The capacity gauge measures the filesystem. The reader can inspect metadata only inside its read-only shares. On the system drive the standard stack can cover eligible folders under `/mnt`, `/media` and `/srv`. Files elsewhere on the host stay outside the report. Nested mounts are separate. A third-party download client is unnecessary.

**If scanning is unavailable**, follow the reason on the card. A verified shared location can work while other locations are hidden. An incomplete list, a conflicting child mount, missing read access, a network drive or critical pressure can block a scan. **Recovering** alone does not block a verified safe reading. Use **Show sharing instructions** for older stacks. A path outside the original shares still needs a read-only mapping on the host. Never expose the host root or grant elevated privileges.

#### After a reader restart

In 0.4.0, leave your stack and state volume in place. The website checks for the reader in the background. Allow a few seconds for the storage list to refresh. **Retry reader** requests a new check if the reader is offline. **Refresh storage** checks for a missing mount or a change in read-only access. Repeated taps share a 15-second cooldown.

An eligible local ext4 or XFS drive can reconnect automatically when only Docker’s bind changes. This requires previously saved evidence and the same host boot, mount, disk generation and filesystem evidence. Older monitors, other filesystems, a host reboot or an unavailable kernel counter may require confirmation. Do not add privileges to get that counter.

If **Review drive** appears, open it and check the drive before choosing.

- **Confirm original drive** keeps its name, rules, history and alert choices after verification. A copy can look identical. When unsure, leave it unconfirmed.
- **Is this a replacement? → Monitor as new** starts a separate history with warnings, phone alerts and scans off. The old records stay archived. Use this for a known replacement even if its mount details look the same.

If you see **Drive identity check unavailable**, leave the monitor in place. Choose **Refresh storage** and retry when the reader can check the drive again. Your saved settings stay in place.

After a binding change, turn folder scans back on separately if available. **Recovering** means DiskBeacon has a reading and is waiting for stable readings under the drive rules. It does not enable file access. No connection or download-control permissions are added.

For rollback, restore a stopped, matching backup of state and configuration made before the upgrade. Earlier versions may reject the additional private drive settings.

## Automatic discovery in Portainer

**Fresh Linux stack only.** Use standalone Docker, a recent Linux kernel (5.12 or later), recursive read-only binds, openat2 and statx. Avoid Swarm and Docker Desktop. For an existing installation, [back up and upgrade in place](#upgrading-an-earlier-install) first. Do not replace a configured stack with a fresh project.

**For the standard 0.4.0 stack**, follow [one-paste setup](#one-paste-setup). The instructions below are for the optional offline builder.

- **Docker Hub** · For **0.4.0**, [download the custom setup page](releases/0.4.0/portainer.html) after verifying image availability. For **0.2.0**, [download the setup page](https://github.com/Nicxx2/diskbeacon/raw/v0.2.0/docs/releases/0.2.0/portainer.html) and allow image pulls. Both services use the same version. The 0.1.0 image cannot run this profile.
- **Offline review** · Import just the matching local image archive for your CPU, or [build the local image](#development) on the endpoint. Use the [local setup page](portainer.html) with `diskbeacon:local` and leave image pulls disabled. Importing another archive with the same name can replace that local tag.

1. Save the matching setup page and open it locally in a modern browser. Keep that tab open. It works offline. If you use a phone on your own secure LAN, choose **On my trusted home network**. This publishes HTTP on all interfaces. Keep it behind a firewall. On a shared network keep the default **On this server or via SSH**. From your computer, use `ssh -N -L 18787:127.0.0.1:18787 user@your-nas` with your own SSH login, then open [the local dashboard](http://127.0.0.1:18787). A proxy that passes HTTPS browser requests to the built-in HTTP listener can cause sign-in to fail. Keep the origin check enabled.
2. Review **Storage**. Leave only existing folders that are safe to share with the reader checked. You can uncheck all three for the system drive alone. For other locations, expand **NAS & custom locations** before copying. Choose **Copy stack YAML**.
3. In Portainer choose **Stacks → Add stack → Web editor**. Use a fresh name, paste the YAML and deploy with the pull setting above. The two services use different volumes. Wait for the reader and DiskBeacon to start.
4. Open DiskBeacon on port **18787**. For LAN access use the server’s address. Return to the builder and select **Copy setup code**. Paste it into DiskBeacon and create the administrator. Close the builder and clear your clipboard. The stack contains a verifier, so reading it cannot supply the private setup code.
5. On **Your server**, name the server and select **Choose drives**. Select individual drives or **Select all**, then **Monitor selected**. You can also skip this step. **Overview → Manage drives** lets you change your choices later. Capacity and history start for selected drives. Low-space warnings start off until you enable them. Drive discovery never enables folder scans, phone messages or download control.

**What appears?** The reader checks the host mount list every ten minutes in the background. Use **Refresh** to check sooner. It looks for mounted filesystems, including supported ext4, XFS, Btrfs, ZFS, NFS and SMB roots. It excludes pseudo-filesystems, typical system internals, unsupported subvolume binds, unmounted devices and ambiguous mounts. It combines aliases by device within a snapshot. Separate filesystems may share a pool. Up to 64 candidates appear. Capacity is measured only for selected drives. Sleep behaviour depends on the device and kernel.

**What gets shared?** Only the networkless reader sees the host mount list, one system file (`/etc/os-release`) and the selected read-only storage trees under `/mnt`, `/media` and `/srv` or the extra locations you selected. Read-only access can still expose filenames and readable contents to that process. Exclude sensitive folders, secrets and private state. The reader uses mount metadata and filesystem counters. The web service receives names, types, opaque identifiers and measurements via a private socket. It has no host storage binds. The reader verifies the system file against the host root filesystem. A separate system file mount or a different root layout can make that drive unavailable.

### NAS and custom locations

For the usual Linux folders, leave the extra options closed. Otherwise, add an existing mount such as `/volume1` or its parent such as `/tank`. Choose a quick button or enter one absolute Linux directory per line. Use the real path on the Docker host. Never enter an SMB address, credentials, a device name or a symlink. Mount network shares on Linux first. Network filesystems support capacity checks only.

Use up to eight additional locations. Use short paths with English letters, digits, spaces, underscores, dots or hyphens. Private and system paths, hidden names, duplicate or overlapping trees and paths longer than 180 bytes are refused. For example, to share only `/srv/Media`, uncheck `/srv` first. A directory is a share boundary. It does not create another drive or another pool of free space.

**One system disk?** To analyse your local data, share only the data directories you trust, for example `/data` and `/backups`. Uncheck any unused defaults. Set **System drive → Allow shared folder scans**. After deployment enable **Allow folder scans** for the system drive on the website. **Scan all shared** covers shared data on that filesystem. **Choose folders** lets you select individual shares. The rest of the OS stays outside the scan. The default **Space only** measures system capacity without enabling scans.

**Changing the shares.** Adding a new mount inside an already shared tree usually needs no stack edit. A new path outside it requires a deliberate change in Portainer. For an existing preview, back up stopped state, keep both volumes and the same project, and review the new reader binds and flags against the old stack. Keep existing settings and setup verifier. Replace both services with matching builds, then verify drive identities and scan permissions. To roll back use the previous stack, image and matching stopped backup. Do not mix reader and web versions. The reader does not import a 0.1.0 stack.

### Adding drives after setup

1. Mount the drive in Linux under a folder you shared when installing, for example `/mnt/Archive`. DiskBeacon never formats or mounts disks.
2. Open **Overview → Manage drives** after the next background check or choose **Refresh** in storage discovery. The web service checks every ten minutes with no browser open. **Refreshing drive access** means you can leave the page. A private reader may restart itself. The web service checks again after 30 seconds.
3. Choose the new drive. For space and history, choose **Monitor selected**. You can rename it and set warnings on the website. A reader restart may change how Linux identifies an existing mount. Use **Check drive identity** and confirm the original only if you recognise it. Choose **Monitor as new** for a replacement.

**Optional file and folder insights.** Select only eligible local drives you want to scan and check **Allow folder scans**. Changing the selection clears this choice. You can also expand a monitored drive in **Manage drives** and allow scans later. Choose **Scan whole drive** for one data drive. For a smaller report, open **What’s using space? → Choose folders**. Select up to 32 top-level folders and choose **Scan selected**. Subfolders are included. The picker reads at most 4,096 entries and offers up to 128 eligible folders. A missing or replaced selection needs a fresh choice. No scan starts just from opening the picker. **Largest files** lists up to ten relative names by allocated size. Results can differ from apparent sizes. A scan can wake sleeping disks.

The reader checks metadata within the selected filesystem, skips symbolic links, hidden entries and common private or NAS service folders, and avoids crossing mount boundaries. Hard links count once across a selection. Compare changes using the same scope on two complete scans. It keeps up to 100 top-level groups and omits file paths longer than 512 bytes from the largest-file list. Permissions, limits and unsupported names may leave gaps. A scan stops after two million entries or ten minutes. Check the incomplete warning before drawing conclusions. Results and comparisons are held in memory. Turning scans off or stopping the drive clears its report. Only allow scans where the administrator should see file and folder names. Mounts named with `dev-disk-by-` use a private label such as **Storage a1b2c3d4**. You can rename these and enable scans on verified local drives. The system file bind itself and network drives support capacity checks only. Download control remains separate.

**How access refresh works.** The generated stack uses `-refresh-mounts` and `-folder-insights` on the isolated reader. Its private binds remain read-only. After two matching mount lists, a clean reader exit lets Docker’s `unless-stopped` policy re-open the shared trees. No stack edit or web restart is needed on supported engines. The reader waits until an active scan finishes. To prevent restart loops, unchanged failures are suppressed and attempts are limited to one per minute and three per hour. A small private retry record contains a digest and timestamps. The existing `-host-reader` mode alone does neither automatic refresh nor scans. A website cannot grant Linux permissions or access to unshared folders.

### When a drive needs attention

- **Needs access** means Linux sees a mount but the reader cannot verify a matching bind. Allow time for automatic refresh. If access stays unavailable, check the selected share, reader status and Docker support for recursive read-only mounts. A restricted runtime may still require an operator to recreate the reader. Preserve both volumes. Refresh and check drive identity. For other locations check [NAS and custom locations](#nas-and-custom-locations) or use a dedicated [scoped installation](#storage-discovery-in-02). Never grant privileged mode or share the whole host.
- **No list or stale readings** can indicate a missing reader, blocked access to the Linux mount table, a changed identity or a slow device. Check the two service statuses and permissions. The app retries a failed inventory after 30 seconds. A failed check is never proof that a drive is empty. Remounts, replacements and reboots may need review.
- **Stack fails to start** if a selected source is missing, the image is absent, a bind is prohibited or the port is occupied. No source folders are created. Deselect missing shares in the builder. Keep the system file and mount table private. On hosts blocking these binds use the existing scoped or single-drive setup.
- **Lost the setup tab?** Before creating the first account you can generate a fresh stack and update the same services, preserving both volumes. Use its matching code. Reloading the builder alone changes the code. After setup, the saved admin wins. The [plain template](../compose.portainer.yaml) omits the generated verifier and uses the existing local setup-code procedure below.
- **Existing installation?** Keep your current stack and state. This profile is a separate opt-in installation. Never point two instances at the same state. Back up stopped state, stack and configuration together. Restore the matching state and original image for rollback. There is no schema conversion or automatic import into this profile.

## First-run guide in 0.2

For 0.4.0, follow [Setup and recovery](#03--setup-and-recovery).

**1. Create your admin account.** Choose the setup method for your stack.

- **0.2.2 quick start** · In Portainer, browse the volume ending in `_setup`. Download `private/setup.txt`, choose **Use file** in DiskBeacon and delete the download after setup. If Browse is unavailable, run `/diskbeacon -pair-code` as `65532:65532` in the web container’s interactive console. This code expires 15 minutes after startup. Restart just the unclaimed web container to get a new code.
- **Offline builder** · Select **Copy setup code** in the tab where you generated the stack.
- **Manual setup** · Expand **Where do I find my code?** With the default state directory, run `/diskbeacon -data /data/state -setup-code` in the web container. Use the custom command option because the image has no shell.

**2. Choose a server name and drives.** In 0.2.2, tap **Choose drives**, select the drives to show and tap **Monitor selected**. You can also choose **Decide later** or **Open dashboard**. Drive selections save independently of the name. **Discard name change** keeps the previous name. In 0.2.0 this button says **Skip for now**.

**3. Set optional warnings.** Expand **Low-space warnings** to choose individual drives. Each switch saves immediately. You can return to [Rules](#low-space-warnings) or **Overview → Manage drives** later. Phone alerts need [an ntfy connection](#multiple-ntfy-topics). A drive selected on the website can receive alerts.

An interrupted guide resumes after sign-in. Draft names only last while the page is open. If another tab changes the name, review the current value before saving. Existing accounts skip the guide. A storage fault or pending protection work takes priority so safety controls remain accessible.

### Low-space warnings

In **Rules**, choose a drive and set **Low-space warnings**. Choose **Save rules** to apply your changes. Repeat for any other drive. For example, to warn at **15 GB** free, select **GB** and enter **5** for Critical, **15** for Warning and **20** for Recovery. With the default timing, readings are taken every 30 seconds. Recovery requires at least 20 GB free and enough free inodes for five continuous minutes.

- **Off** keeps capacity, the chart and past activity. No new low-space or inode warnings or matching recovery notices are generated. Missing, stale or changed storage still needs attention. A message already in flight can arrive. After you turn warnings back on, the next reading can open one current incident.
- **Edit limits and timing** is available even with warnings off. A switch alone preserves saved thresholds, scan safeguards, download reserves and recovery waits. Changing actual limits can affect protection. Review edited values before saving. For low-space notifications, enable warnings on the drive and select that drive and the relevant events in a saved, enabled ntfy topic. This also works for drives added on the website. A successful test means the server accepted the message. Check your phone separately.
- **Upgrades** retain configured drives, their warning behaviour and any previously saved limits. A newly selected or replacement drive added on the website starts with warnings off. A stopped drive keeps its choice on resume. Startup drives default to warnings on. No database migration or Compose changes are needed for this preference. Before upgrading, back up stopped state and configuration together. Restore that matching backup for rollback. Older builds do not honour this preference.
- **Trouble saving?** If another tab changed a rule, choose **Reload rules** to review the saved version. After a lost reply check the current settings before retrying. Wait for a current reading after an outage. If a smaller drive invalidates GB limits, enter lower limits or choose percent after verifying the original storage.

## Storage discovery in 0.2

**What can DiskBeacon see?** For [automatic host discovery](#automatic-discovery-in-portainer), use the offline builder above. For a dedicated directory, follow this section. With discovery enabled, the first-run guide shows a count. On **Overview**, expand **Other storage** to see additional locations. With no configured drives, the list appears directly. **Refresh** checks again. The dashboard can stay closed between visits.

Discovery lists mount names and filesystem types. It never starts monitoring by itself. After the one-time setup below you can choose any eligible drive already visible in that scope without changing the stack.

### Choose drives on the website

1. Open **Manage drives** during first sign-in or on **Overview**. Tick one or more names, or use **Select all**. Choose **Monitor selected**. You can also close the list and decide later.
2. On **Overview**, select the drive to check available space, inodes, history and local incidents. New drives added here start with low-space warnings off. Turn them on under **Rules**.
3. In **Manage drives**, expand a monitored drive to rename it or **Stop monitoring**. Its rules and history stay in private storage subject to normal retention. In **Stopped**, expand it and choose **Resume monitoring** only if it is the original drive.
4. **Ignore** hides an available mount. **Ignored → Restore** puts it back in the list without starting checks. A different mount can appear again at the same path.

**What stays separate?** Drives selected here have local capacity checks only. Adding one grants no folder scans, phone alerts or download commands. Startup entries take priority. Their rules remain editable, while their paths, names and permissions stay under deployment control. The combined limit is 64 monitors. The private list holds 128 choices including stopped, ignored and archived entries.

### New storage after setup

The first complete list after setup sets a quiet baseline. Later eligible locations appear in **Overview → Manage drives** even if your browser was closed. Choose **Monitor selected**, **Remind tomorrow** (24 hours) or **Ignore**. A reminder returns on the dashboard while that location is available. You can restore ignored choices later.

For an optional phone alert, edit the website ntfy connection. Under **Drives and alerts** select **New storage detected** and complete the test and save steps. It can be the only event, even before monitoring a drive. DiskBeacon can group arrivals into one message. The message carries the server name and omits storage paths. If delivery fails, the dashboard remains the place to review arrivals. Deferring a location does not send another notification.

The list remembers up to 256 location and filesystem-type pairs. Reconnecting at the same place usually stays quiet. A location can be new after a move or after many other mounts. A replacement at the same location can look familiar. Always check identity separately. An incomplete list or a reader outage cannot confirm an arrival. Newly shared paths outside the original deployment still require a stack change.

### Reconnecting a drive

**After a restart**, an unchanged monitor checks the original mount and root again. A brief disconnection hides the old reading until a fresh check succeeds. A missing reader can also interrupt checks. Restore access and refresh storage before treating a drive as removed.

- **Same location, changed mount** · In **Manage drives → Check drive identity**, choose **Confirm original drive** only after you recognise the original. A reboot or container recreation can change the mount even when the data is unchanged.
- **New location** · Expand the missing drive and look for **Did this drive move?** Choose the new location and select **Confirm and reconnect**. DiskBeacon checks only that choice. A confirmed original keeps its name, rules, warnings, subscriptions and retained history. Allow folder scans separately if you still want them.
- **Replacement** · At the old location, expand **Is this a replacement? → Monitor as new**. At a different location, add a new monitor. The replacement starts with warnings off and its own history. Previous records stay private under the original ID. Review notification preferences separately.

**If you’re unsure, leave it disconnected.** Exact copies can share every visible identifier. An identical label, size or filesystem ID cannot prove which physical device you have. If DiskBeacon cannot confirm an original, check the host’s mount and the reader’s access. Never confirm a copy to recover history.

<details>
<summary>When is a location change available?</summary>

The original must be absent from a complete inventory. An available location must have the same supported filesystem type. A move requires saved and current matching metadata from an ext4, XFS or Btrfs data root, including a nonzero filesystem ID, root inode and creation time. The system file, network shares and roots without enough metadata keep the stricter same-location check. A known conflict blocks a move. No search of unselected drives takes place.

Older preview records without this evidence still work at their original location. Stopping and resuming an original at its verified location can enrol its metadata for future moves. This resets folder permission. Keep the web app and reader on matching builds. Upgrade with a stopped state backup. For rollback restore that backup and the matching old build together. Deployment-defined IDs, download mappings and marker checks stay separate.

</details>

**When saving fails**, check that all selected drives are mounted and readable. Refresh storage and review the list. A failed verification starts none of the batch. If a network response was lost, check what the dashboard saved before trying again. A detached state directory needs review and restart.

### Try it with a local build

The published 0.1.0 image does not accept this option. For a test with no monitored drives, use a separate state directory and a configuration containing `{"Server":"Home NAS","Volumes":[]}`. On native Linux, append `-discover-root /srv/disks` to your normal command if that is your dedicated storage parent. For example, with your own paths and local build, run

```sh
./diskbeacon -data ./test-state -config ./diskbeacon.json -discover-root /srv/disks
```

For the [local Docker build](#build-a-local-docker-image), keep your existing command arguments and add `-discover-root` and the **container** folder as two more arguments. Here is a complete example for an isolated test project with a fresh named volume. It requires recent Compose with inline configs and a pre-existing, dedicated directory containing only storage safe to share with this container. Replace `/srv/disks` as needed. Review the mount permissions first.

```yaml
services:
  diskbeacon:
    image: diskbeacon:local
    pull_policy: never
    user: "65532:65532"
    read_only: true
    cap_drop: [ALL]
    security_opt: ["no-new-privileges:true"]
    ports: ["127.0.0.1:8787:8787"]
    command: ["-config", "/config.json", "-data", "/data/state", "-listen", "0.0.0.0:8787", "-discover-root", "/storage"]
    configs:
      - source: settings
        target: /config.json
    volumes:
      - state:/data
      - type: bind
        source: /srv/disks
        target: /storage
        read_only: true
        bind:
          create_host_path: false
    restart: unless-stopped
configs:
  settings:
    content: |
      {"Server":"Home NAS","Volumes":[]}
volumes:
  state:
```

Use [first sign-in](#first-sign-in) on the Docker host. In Portainer, the local image must already exist on that endpoint and the stack must support inline configs. A loopback port is only reachable on the host. Use an SSH tunnel for remote access.

**Keep the boundary small.** A read-only mapping can still expose readable contents to processes in the container. Never share the host root, devices, Docker socket, state or secrets. Verify nested mounts are also read-only. This depends on the kernel and runtime. If you cannot guarantee it, use individual approved read-only mappings or leave discovery off. DiskBeacon reads only its own Linux mount table for discovery. The authenticated dashboard receives relative names, which may themselves be sensitive.

### When a drive is missing

- Only **mounted filesystem roots below** the chosen folder are candidates. The parent itself, ordinary folders, file binds, non-root subvolume binds, unmounted devices, runtime filesystems and overlays are excluded. Use a canonical directory, without symlinks. Examples include ext4, XFS, Btrfs roots, ZFS datasets, exFAT, NTFS3, NFS and SMB. A name cannot establish whether a disk is solid-state, healthy or independent of another location.
- Docker normally uses private mounts. A drive mounted later on the host may need a container recreation before it appears. Refresh cannot change Docker permissions. One-way propagation can expose new **writable** submounts, even under a read-only parent. The example deliberately leaves it off.
- The list updates at startup and every ten minutes. Manual checks share one worker and have a 15-second cooldown. The last successful list stays labelled if a check fails or stalls. Wait for a successful check before drawing conclusions. A restart rebuilds the list.
- Configured locations take priority. For a given device number in this snapshot, one visible name is shown. This can hide aliases. Shared pools can still appear more than once. Never add the free space together. At most 64 locations are displayed. Unclear, overmounted or unsafe names can be hidden.
- Keep existing flags, volume IDs, mount paths and private state on an upgrade. To turn discovery off, remove the two discovery arguments and restart. Remove any test-only mapping separately. Existing web choices are dormant until the same scope returns. Back up stopped state before upgrades. No database migration or rule change is needed. See [upgrade and rollback](#upgrading-an-earlier-install).

## Change the server name in 0.2

Sign in and select the name at the top of the page. The pencil appears on hover or keyboard focus and stays visible on touch screens. Enter a short, recognisable name such as **Home NAS**, then choose **Save name**. No restart is needed. The name appears in the dashboard, future alert titles and new protection records. Keep private details out of the name. A notification already in progress can retain the earlier name.

The initial name comes from the deployment. A saved name stays in the private state volume across restarts. To follow the deployment again, select the server name and choose **Use configured name**. This restores the current value of `-server` or `Server` and picks up future changes to that value after restart. DiskBeacon leaves the hostname, Compose file, drive identities, thresholds and connection permissions alone.

Names can use up to 120 UTF-8 bytes. Control and directional formatting characters are rejected. If another tab saved first or a reply was lost, close the dialog and reopen it to check the saved name. A lost connection keeps your draft until you cancel or sign out. A read-only session has no edit button.

**Upgrading from 0.1.0.** Follow the [backup procedure](#backup-and-recovery) while stopped. Keep the same state directory and configuration. The new build adds a private settings record on first open. The administrator database stays at schema 2. No YAML migration is required. A matching stopped backup and the prior binary or image are the rollback path. The public 0.1.0 image does not include this editor.

## Password recovery

Anyone able to write the private database or control the Docker engine can replace the administrator password. Restrict both. Stop the service and back up its state first. The offline tool takes one line from standard input, preserves the username and never reopens registration. It refuses to modify a running instance.

For the single-drive Compose setup, use Bash on the host with shell tracing off. Type the new password at the hidden prompt. Save it before starting the service again.

```bash
(
  set +x
  set -euo pipefail
  docker compose stop diskbeacon
  IFS= read -r -s -p "New DiskBeacon password: " secret
  printf '\n'
  printf '%s\n' "$secret" | docker compose run --rm --no-deps -T diskbeacon -data /data/state -reset-password-stdin
  docker compose start diskbeacon
)
```

For the older bind-mounted setup, use `docker compose -f compose.config.yaml` and change the data path to `/data`. For native installations, stop the binary, replace the command after the pipe with `./bin/diskbeacon-linux-amd64 -data ./data -reset-password-stdin` for your architecture, then restart normally. A failed reset leaves the old account in place.

## Reading the dashboard

In the [local preview](preview.html), **Recent activity** shows the last event and its local time for the selected drive. Expand it for the five latest events. **Earlier activity** appears when there are more. Check the gauge for the drive's current status. Open **How this drive is measured** for details about saved readings and gaps in the chart.

Tap anywhere on a row with a chevron to expand it. With a keyboard, press **Tab** to focus the row, then **Enter** or **Space**. Opening a row shows existing information. It never starts a scan. Switching drives or receiving a new report closes the previous file list.

- After a backwards clock correction, a folder scan dated in the future is hidden. You can scan again once the drive has a current reading. The next complete scan establishes a new baseline. A second complete scan at a later time can show changes again.
- **Offline** means the browser lost contact with DiskBeacon. It checks again automatically. The last readings stay visible, but navigation and controls are unavailable until a fresh response arrives. You can still sign out. An open rules form keeps its draft for the selected drive. Removing that drive closes the form.
- Available space is the filesystem's reported unprivileged capacity. Used and reserved blocks are shown separately. Other applications can have different quotas, privileges and write permissions. An observed reading does not certify mount identity, disk health or writer access.
- Rules use decimal GB or whole percentages. Defaults are 5% critical, 10% warning and 12% recovery, with 30-second samples and five minutes of sustained recovery. Free inode thresholds are 2%, 5% and 7% when available. Saved per-drive rules take precedence over startup defaults.
- Incident history stores up to 200 transitions. The 0.1.0 available-space chart starts after two changed, comparable readings at least 15 minutes apart. It shows up to seven days. The [0.2 chart](#capacity-history-in-02) adds longer views. No periodic writes for unchanged capacity. Future points and points older than the chart window stay off the dashboard. After the clock moves back, new valid readings can replace the affected history.
- A manual scan reads metadata, counts allocated blocks and keeps up to 100 largest top-level groups. A directory can be busy, partially readable or contain nested mounts. Skipped entries produce partial results. An incomplete scan with no readable files cannot prove a folder is empty. Scanning pauses during critical space or inode pressure. If the status stays critical after you free some space, wait for a reading above both warning limits. Check free inodes too. A single scan is bounded to 10 minutes, 2 million entries, 64 levels, 4096 groups and 100,000 hard-link identities. Changes require two complete comparable scans. An interrupted or partial scan leaves the previous complete comparison available. Wait five seconds before retrying. A scan that finds the configured root has changed cannot become the next comparison. Shared extents, hard links and snapshots can make estimates differ from capacity.
- `/healthz` reports process liveness only. Check the dashboard for storage state. If local state fails, resolve the issue and restart. A corrupt or newer database fails startup. Read-only mode remains available for diagnosis.

### Explore the latest scan in 0.2

In the [local preview](preview.html), the scan controls sit above the results. Check the next scan’s scope before starting. During a scan you can cancel or keep reading **Last report**. Its time and scope describe the previous scan. Removing access hides that report.

**Not listed individually** accounts for space included in a folder total beyond the direct rows shown. For example, a 200 GB folder with a 3 GB subfolder and a 1 GB file has 196 GB unlisted. Opening the 3 GB subfolder shows what it contains without counting those bytes again. A detail limit affects the saved list. **Scan incomplete** means some items could not be checked. Incomplete reports omit this calculation and changes. An empty result only applies to the scanned locations.

Under **What’s using space?**, expand a folder with an arrow. Each row shows allocated space. Changes need two comparable complete scans. A nested row can show its change when both reports are still in memory. Open **Largest files** for up to ten file paths. Opening a row uses saved results without scanning again.

The report shows up to 100 groups and a sample of up to 128 nested folders. Missing rows may reflect scope, permissions, hidden names, link accounting or a detail limit. File names and nested rows disappear after a restart. Scan again to refresh them. Persistent summaries for configured drives keep the existing top-level groups. A system scan covers the shared areas only.

### Capacity history in 0.2

Select **Compare readings** to jump to a saved low or high. Choose **Compare from here**, then tap another point or use the arrow keys to see how much more or less space was free. **Clear comparison** removes the reference. Changing the drive or time range clears it too. If a pinned sample expires or changes, select a new one.

Open **Overview → Capacity → Available space**. Tap or click the chart to see the nearest saved reading in your local time. Use the two arrows below it to step through crowded readings. With the keyboard, focus the chart and use the arrow keys, Home, End or Page Up and Page Down. Your selection stays on that reading during updates. Switching drives clears it.

| Range | What you see |
| --- | --- |
| **24h** or **7d** | Saved changes in the last day or week, up to 672 points. The change shown is the difference between the first and last saved readings in view. |
| **30d** or **1y** | The lowest and highest saved readings for each UTC day, including today. The longest view covers 365 days. The heading shows the lowest saved value in view. |

The large gauge shows current space. History starts with the first reading and saves a changed reading at most once every 15 minutes. A brief dip between saves may be absent. A gap can mean unchanged space or no observations. An isolated reading shows its value without a connecting line. No folder scan or download action runs when you browse history.

An upgrade keeps the existing week and builds the longer record as you go. Older discarded readings cannot be reconstructed. A detected change in total capacity starts a fresh comparison. A replacement monitor has its own record. No new YAML, credentials or background job are required.

## Using a published Docker image

For a new installation with discovery, use the [Portainer quick start](../README.md#portainer). Its two-service stack needs no storage variable. To keep an existing installation, [upgrade in place](#upgrading-an-earlier-install).

### Manual single-drive installation

The repository’s [compose.yaml](../compose.yaml) keeps the original fixed-path layout. Supply just `BEACON_STORAGE` in your private `.env` file or Portainer stack. The path must be an existing absolute directory on the Docker host. Verify the drive is mounted before starting.

1. For a fresh single-drive install, save the [manual file](../compose.yaml) as `compose.yaml`. For an existing installation, stop and back up first. Keep the same Compose project name, custom settings and state volume. Do not switch a bind-mounted installation to this template.
2. Run `docker compose config -q`, then `docker compose pull diskbeacon` and `docker compose up -d --wait`. Follow [first sign-in](#first-sign-in) on a new installation. An existing account should still work.
3. For an upgrade, review the release notes, check the [published tags](https://hub.docker.com/r/nicxx2/diskbeacon/tags) and edit the image tag after taking a stopped backup. Keep the old image digest and matching backup for rollback. Use a specific version without the Git tag’s leading `v`. The unversioned image name requests `latest`, which is reserved for stable releases.

**Prefer a version variable?** The separate [compose.hub.yaml](../compose.hub.yaml) template requires `DISKBEACON_VERSION` as well as `BEACON_STORAGE`. Use that template if your stack already manages its version this way. The manual file pins the image directly and ignores `DISKBEACON_VERSION`.

### Build a local Docker image

For development, run this from the source directory on a Linux host with BuildKit. In a separate project directory, copy the [manual single-drive file](../compose.yaml) and replace the image line with `image: diskbeacon:local` and the pull policy with `pull_policy: never`. Keep your test storage and state separate from any existing installation.

```sh
docker build --label "org.opencontainers.image.version=$(cat VERSION)" -t diskbeacon:local .
```

Set `BEACON_STORAGE` in the test project’s `.env` and run `docker compose up -d --wait` there. Skip the pull command for a local build. Use the same first sign-in steps.

## Docker with a configuration file

Use a recent Docker Compose v2 with support for `--wait`, `pull_policy` and `create_host_path`. For a fixed path, use the [manual single-drive file](#manual-single-drive-installation). The required value is `BEACON_STORAGE`. If you also want custom display names, copy [the example environment](../.env.example) to `.env` and edit its values. Running `docker compose config -q` checks syntax. Verify the actual host mount before starting. All normal checks and scans run under UID 65532 in the image. Grant only the read and traverse permissions needed. Never mount the host root or Docker socket. Use a recent Linux kernel with read-only submount support, and avoid writable nested mounts.

### One file for one or more drives

For 0.4.0, choose the [one-drive](releases/0.4.0/compose.one-drive.yaml) or [two-drive](releases/0.4.0/compose.two-drives.yaml) example. To use the older image, pick the [one-drive](https://github.com/Nicxx2/diskbeacon/raw/v0.2.0/docs/releases/0.2.0/compose.one-drive.yaml) or [two-drive](https://github.com/Nicxx2/diskbeacon/raw/v0.2.0/docs/releases/0.2.0/compose.two-drives.yaml) example for 0.2.0. Save it as `compose.yaml`. Edit the quoted paths at the top and check that the correct filesystems are mounted. Run `docker compose config -q` and `docker compose up -d --wait`. Get the code with `docker compose exec diskbeacon /diskbeacon -data /data/state -setup-code`. Open `http://127.0.0.1:8787` on the host. Neither download needs a separate settings file. The two-drive file creates settings in a private volume using a network-disabled BusyBox helper. The helper exits after writing the settings. Keep credentials out of the YAML.

For an existing one-drive quick start, stop and [back up](#backup-and-recovery) the original project before switching files. Retain the same project, named volume, first drive ID `data` and path. Copy any custom display names. For a third drive, duplicate the second path definition, its read-only bind and its inline volume entry. For example, change `x-backup` to `x-media` in the copy and use `&media`, `*media`, `/storage/media` and ID `media` consistently. Use a distinct host path. Separate the inline entries with commas. Keep all existing IDs intact.

Run `docker compose config -q` and `docker compose up -d --force-recreate --wait`. Sign in with the existing account and check the drive readings. If setup appears unexpectedly, stop and verify the original volume. Keep using the advanced file below if you have providers configured.

### Adding more drives or ntfy to a quick-start install

**Using the two-service stack?** Use **Overview → Manage drives** for storage under the shared locations. Use **Connections → Add connection → ntfy** for [phone alerts](#multiple-ntfy-topics). Neither needs a JSON file. For paths outside the shares, see [custom locations](#nas-and-custom-locations).

**Manual one-drive installations only.** Follow these steps only to switch from `-single-volume` to an administrator-managed JSON configuration. Keep the existing stack for website alerts.

1. Stop the service and back up your named volume. Keep the same Compose project name, volume, service name and `/data/state` directory.
2. Copy `diskbeacon.example.json` to `diskbeacon.json`. Keep the ID `data` and path `/storage/data` to retain the first drive’s history. Copy your chosen server and drive names into the JSON. Add other volumes or providers as needed.
3. Replace the entire `command` list in the quick-start Compose file with `command: ["-config", "/config.json", "-data", "/data/state", "-listen", "0.0.0.0:8787"]`. Keep the state mount and the existing read-only bind. Add the following entry **under the service’s volumes list**.

```yaml
      - type: bind
        source: ./diskbeacon.json
        target: /config.json
        read_only: true
        bind:
          create_host_path: false
```

4. Give each extra drive its own read-only bind like the first, with the corresponding container path in the JSON. For secrets, bind a dedicated file per provider read-only. Files must be readable by the container user. Use absolute paths on the engine host in Portainer.
5. Check `docker compose config -q`, then run `docker compose up -d --force-recreate`. Verify the existing account and readings. A bind may stay attached to an old file after an atomic replacement. Recreate the container when changing mounted configuration or secret files.

### Dedicated bind-mounted configuration

For a new advanced installation with state on the host, use [compose.config.yaml](../compose.config.yaml). The container reads `/config.json` and writes to `/data`. Prepare a private directory outside monitored folders. Use your actual storage path and a non-root identity with read access to it.

```sh
cp diskbeacon.example.json diskbeacon.json
mkdir -m 700 data
export BEACON_UID="$(id -u)" BEACON_GID="$(id -g)"
export BEACON_STORAGE=/srv/archive
docker compose -f compose.config.yaml config -q
docker compose -f compose.config.yaml up -d --build --wait
docker compose -f compose.config.yaml exec diskbeacon /diskbeacon -data /data -setup-code
```

With rootless Docker, account for the daemon’s UID mapping when provisioning `/data`. A default rootless bind may not be writable by the remapped user. Never fix this by opening the directory to all users. Use the same Compose file and project name for subsequent commands.

## Upgrading an earlier install

**Trying a development build?** Use a separate test stack, a different port, fresh named volumes and sample folders. Leave your original stack and its state intact. The fresh-install YAML creates a new setup on an empty state volume.

**Keeping a working installation?** Save the stack definition. Disable protection and let pending commands finish. Stop the services and [back up the entire state volume and keys](#backup-and-recovery). Once the intended release is available for your platform, change only the image versions in the same project. Keep the existing setup method, volume names, drive IDs, ports and paths. Update the reader and web image together.

Sign in and check the server name, drive identities, rules, history and alert assignments before re-enabling protection. If asked to create a new account unexpectedly, stop and check the state volume. To roll back, stop the services and use the previous stack definition with a separate restored copy of the pre-upgrade state. Keep the newer state until the restore has been verified.

**Moving from 0.3.0 or 0.4.0-rc.1 to 0.4.0?** Confirm the image is available for your platform. After the stopped backup, change each existing DiskBeacon image to `nicxx2/diskbeacon:0.4.0`. Keep your current volumes, custom reader folders and published port. SQLite stays at schema 2. Verify scan permissions and ntfy routes before enabling protection. The [full YAML option](#manage-shared-folders) is for changing folder shares on an already matching standard stack.

**Upgrading to 0.2.2 from 0.2.0, 0.2.1 or 0.2.2-rc.1?** Disable download protection and wait for pending commands to finish. Stop both services if you use the reader. [Back up the entire stopped state](#backup-and-recovery), including keys and the matching stack configuration. After verifying image availability, change only the image version on each existing DiskBeacon service to `nicxx2/diskbeacon:0.2.2`. If setup appears instead of sign-in, stop and check the original volume before continuing. Keep your project, state volume, IDs and mount paths. Check the original drives, history, alerts and scan access before re-enabling protection. SQLite stays at schema 2, but older versions may reject new settings. To roll back, stop DiskBeacon and restore the old image, configuration and matching stopped backup together.

**Already using 0.1.0?** Keep the same stack, volume, drive IDs, paths and startup options. After the backup, change only the image version. Your account and monitored drives stay in place. The new two-service Portainer setup is a separate installation profile. It does not import your existing drive configuration. Do not mix `-host-discovery` with `-single-volume` or `-config`. If you want to discover mounted drives inside a directory already shared with your existing configuration, see the `-discover-root` example above.

**Upgrading to 0.2.0** · Disable protection, let pending commands finish and stop DiskBeacon and its reader if present. [Back up the complete stopped state](#backup-and-recovery), including keys, and save the working configuration. Keep your volume and drive IDs. Verify the drives, change the image version on both services if using the reader, and restart. SQLite stays at schema 2. To roll back, restore the previous image, configuration and matching stopped backup together.

**Check the actual drives before the first upgraded start.** Version 0.1.0 did not save an identity for unmarked drives. A previous scan can reveal a different device or directory inode. Without that evidence the first successful reading establishes the reference. The app cannot prove what was attached before the upgrade.

For an unmarked drive the reference combines the configured path with filesystem and root directory metadata, including birth time when available. It ignores ordinary content changes, display names and temporary mount numbers. This is a best-effort check. A device number change may require review, and some cloned or remapped storage can look identical. It grants no download permissions.

For a drive added on the website, see [Choose drives on the website](#choose-drives-on-the-website). If **Storage identity changed** appears on a configured drive, check the host mount, path and Docker mapping. Restore the original mapping and restart to recover its history. Give a replacement its own new ID in the JSON configuration. Keep the original state volume. Until identity matches, previous readings and folder results are hidden and changes to drive rules are blocked. Removing a previously enrolled marker cannot turn its ID into a new unmarked drive.

**0.1.0 from 0.1.0-rc.1** · The application uses the same storage schema, API and configuration. No password reset is needed. Disable protection, let pending commands finish and [back up the stopped service](#backup-and-recovery). Check [Docker Hub](https://hub.docker.com/r/nicxx2/diskbeacon/tags) for the published version before changing the image. Keep the same Compose project, state volume and storage paths. Use the existing account, verify the footer version and check the actual mount and native client queues before rearming. If first-run setup appears, stop and check the state volume. To roll back, use the RC1 image with a separate restored copy of its stopped backup.

**First candidate (0.1.0-rc.1)** · Coming from the audited 0.1.0-dev build? There is no new database migration, API change or required configuration change. Disable protection and let any in-flight command finish. Stop the service and [back up the entire state and configuration](#backup-and-recovery). Keep the same Compose project, state volume and mounts. Sign in with the existing account, check the version in the dashboard footer and review drives, holds and queues before rearming. If setup appears unexpectedly, stop and check the volume. To roll back, use the earlier build and an independent copy of its stopped backup.

**Private recovery** keeps schema 2. Existing settings remain on manual restart for native holds. The earlier Automatic mode is now called **Auto queue**. No configuration change is needed for it. To opt in to **Auto pause & resume**, first read [the private client requirements](PROTECTION.md#private-automatic-recovery). Do not use it with a shared native UI. Test and save changed connections before enabling protection. Disable the mode and remove `PrivateRecovery` before rolling back to a build that predates the field.

**Source and reliability updates** retain schema 2. Back up the stopped service as described below, then keep the same state and configuration. Let any active client command settle and inspect both queues first. A connection change on a shared drive can block either client. Retest the affected connection and review any uncertain action before rearming.

The clock and exclusion fixes keep schema 2, the same saved rules, queue exclusions and configuration format. Reload open tabs after updating. A restart always leaves protection off. Check the [full exclusion list procedure](PROTECTION.md#when-the-exclusion-list-is-full) before clearing any records. A backup from before that action can contain different exclusions.

The dashboard follow-up needs no configuration or database changes. Reload open tabs after updating and check the drive and queue before rearming protection.

**Phase 12** keeps schema 2. Use the same Compose project, mounts and private volume. Follow [backup and recovery](#backup-and-recovery) first. Check JSON templates for scalar `null` values such as `"RequireMount":null`. Omit an unused field or set its proper value. Use `true` for a required mount. Existing null collections and null rule pointers remain compatible. Use exactly one maintenance operation with at most one `-data` flag. Supply no positional arguments. Use `-version` and `-health` alone.

Newly claimed accounts remember a one-way fingerprint of the random setup code solely to prevent choosing it as a reset password. Older accounts check a retained local code on their first reset. DiskBeacon cannot recognise a retired external code for an older account without this information. Always choose a fresh, unrelated password. Never use an old code as a password. Restore the matching prior backup and build together to roll back. Protection starts disarmed.

**Phase 11** keeps schema 2. Stop DiskBeacon, back up the original state and configuration together and keep the same volume. Use one UTF-8 JSON object up to 128 KiB. Duplicate fields, including mixed-case versions of one name, are refused. First-run and integration credentials must be direct regular files outside monitored trees. Check the entire path for links. Use a private local directory and read-only mounts, with only the permissions needed by the service user. Avoid hard links and world-writable files. A previously saved provider can become unavailable if its file no longer passes these checks. Restore a safe direct file and test again. Use loopback or the documented SSH tunnel. A proxy changing the scheme or Host can cause an origin rejection. Read the [review and upgrade checklist](SECURITY-ACCESSIBILITY.md) before switching. To roll back, use the matching prior app and stopped backup together. Review all holds before rearming.

**Phase 10** keeps schema 2, the administrator and the existing configuration. Before upgrading, stop the app and back up the entire private state directory and deployment files together. Use a local filesystem supporting directory locks, file locks and durable SQLite DELETE journals. The first startup checks SQLite integrity. A missing database beside an existing lock, setup key or journal, an empty file, an unknown schema or an incompatible journal mode now blocks startup.

If startup fails, check the volume name, mount, ownership, permissions, remaining space, inode count and quota. Preserve the affected state and restore a matching stopped backup to a separate private location. Never delete a lock, journal or setup key to force registration. A wholly empty replacement volume still looks like a new installation. **Stop immediately if an existing installation asks for first-run setup.** For rollback restore the prior executable or image together with its original backup. Keep download protection disarmed until every pending action has been checked.

**Phase 10** adds optional daily summaries in the existing settings table. Back up the stopped private state first. Keep setup and storage files unchanged. To roll back, restore that backup with the matching earlier version. Do not mix a newer database with an old writer.

**Phase 9** keeps the existing configuration, administrator, storage markers and SQLite schema. Back up the stopped service’s state and configuration together. Restore both with the matching earlier binary to roll back. Protection starts disarmed. If a volume check is overdue by more than two sampling intervals, a successful reading starts a fresh recovery wait. A delayed or failed check can keep a download waiting longer. This is expected. Check the drive, server clock and available space before intervening.

**Phase 8** requires no database migration or new settings. A processing notice can remain visible after SABnzbd removes an item from the download queue. Both clients wait for processing to end and capacity to recover. If a slow torrent check ends in an uncertain result, inspect that exact job before acknowledging. Never add another copy to clear the warning. Keep the existing state, credentials, mounts and marker files when upgrading. Roll back using the stopped service’s pre-upgrade backup and matching configuration.

**Phase 7** keeps the same storage schema, account and single-root configuration. Unchanged provider settings retain their fingerprints. No new fields are required. Stop the service and keep a private copy of state and configuration together before changing them. Restore both when rolling back. Older builds cannot interpret the new split profile. Keep original descriptors and review both clients after an upgrade. Adding a temporary mapping or allowances changes the connection fingerprint and requires testing and saving again. Reconcile any waiting receipts first.

The earlier key-only review build used a JSON bind and `./data`. The new default Compose file uses a named volume, which would start a separate installation. **Keep the old binds.** Stop the earlier build, back up the entire state and configuration, and use `docker compose -f compose.config.yaml up -d --build` with your existing files, user IDs and project name. Native builds can keep their existing flags.

Use the original `admin.key` or configured `-key-file` once to create the account. The old key alone no longer signs in. Creating the account saves a salted password hash and advances the SQLite schema from 1 to 2 in a single transaction. Earlier builds reject that database. To roll back, stop the service and restore the old binary **and its pre-upgrade state backup** together. If a previously configured installation unexpectedly shows first-run setup, stop and check the volume, project name, backup and paths first.

## Optional connections

### Multiple ntfy topics

Version 0.2.2 uses your existing stack. Existing website alerts appear as **Alerts**. You can rename this first topic without retyping the saved credentials. A connection supplied by the administrator in the deployment configuration still uses that configuration.

1. Open **Connections**. Choose **Add connection → ntfy** for the first topic, then **Add topic** for another. Use a short display name such as **System alerts**. Keep private details out of the name.
2. Enter the private topic and subscribe to it in ntfy. Use a protected or unpredictable topic. For another service or a token, expand **Server and access token**.
3. In **Drives and alerts**, pick the drives and events for this topic. For example, send critical system alerts to one topic and low space and recovery alerts for media to another. Select both drives for a shared topic. A drive can send to multiple topics. **New storage detected** applies to new arrivals across the server.
4. Choose **Test connection**, **Send test notification**, then **Save connection** within five minutes. Check your phone too. The server can accept a message even if your device never receives it.

**Edit** shows your choices. Leave **Replace topic, server or token** off to keep the private values. Turn it on to supply the complete new destination, including any token. Test and save again. **Back** discards your changes. The saved route stays active until a successful save. Editing a disabled topic leaves it disabled.

**Send test** on a saved card asks before sending one message, even when automatic alerts are disabled. The latest result is for this running session. **Disable** pauses automatic messages. **Enable** resumes future alerts. To delete a topic, open **Edit → Remove topic** and confirm. Up to eight website topics can be saved, including disabled ones. Edit an existing topic to add drives to it.

If the drive mapping changed, review it and test the new destination before saving. For rollback, restore the matching stopped backup and image together. Never start the older image against newer connection settings.

### Website setup in 0.2

After signing in, open **Connections → Add connection**. To receive only **New storage detected** alerts, enable discovery and select that event. You can leave the drive list empty. For drive alerts and client estimates, choose a drive to monitor first. Choose only the services you use. You can connect them in any order. If a service already has an entry in the startup configuration, it keeps its original server-managed setup instead.

**Get a phone alert with ntfy**

1. Subscribe to a topic in the ntfy app. Use a protected topic or a long, unpredictable name on a public server. On a shared service, anyone with access to the topic could see the messages.
2. Select **ntfy** and enter the topic. The default server is `https://ntfy.sh`. Expand **Server and access token** for a different server or authentication. Paste only the token.
3. Review **Drives and alerts**. Select the drives you want to hear about. Choose low space, critical space, unavailable and recovery events independently. For a first alert at 15 GB, enable warnings in **Rules**, choose GB and try 5 critical, 15 warning and 20 recovery on a drive large enough for those limits.
4. Choose **Test connection**, then **Send test notification**. Check your device and select **Save connection** within five minutes. A receipt means the server accepted the message. Delivery to your phone still depends on your subscription and device settings.

Only new incidents are eligible. The first complete drive inventory stays quiet. New storage alerts omit location names. Review pending arrivals on Overview even if an external message failed. Muting pressure on a drive leaves outage detection intact. Adding another drive does not subscribe it automatically. Messages include the server label and drive label. Give discovered drives short, non-sensitive display names. An unnamed discovery uses a generic label or its position in the selection.

**See downloads**

- Choose **qBittorrent**. Enter the Web UI base URL, username and password. For **SABnzbd**, enter the service base URL and full API key. Use the base path if behind a proxy. DiskBeacon adds the API route itself.
- Select the download drive. Enter the absolute folder as the download client sees it, for example `/downloads`. Choose **Test connection** and **Save connection**. Repeat for the other client if needed. No queue command is authorised. Incomplete paths or capacity evidence can leave jobs marked **Needs review**.
- A discovery-only stack can observe queues. Download commands still require the [separate verified storage setup](PROTECTION.md#boundaries). Eligible deployments can expand **Protection options** to set a positive GB buffer, staging drive and path, and optional SABnzbd processing allowances. Enable a mode separately after checking both mappings. Private automatic recovery remains deployment-only.

**If something goes wrong**

- Use loopback or an SSH tunnel for browser access. Choose HTTPS for service addresses where possible. The address must be reachable **from DiskBeacon**. A Docker service name works on a shared network. Plain HTTP is restricted to private addresses and remains pinned to the tested address. If that address changes, edit and retest. Loopback, link-local addresses, redirects, URL credentials, queries and fragments are rejected. Use a trusted certificate or the existing server-managed configuration for dedicated loopback clients.
- In 0.2.2, choose **Connections → Edit** beside qBittorrent or SABnzbd. Leave **Keep** selected to change a drive, folder or buffer. Choose **Replace** to enter a new password or API key. Changing the server or username clears the field. Verify the destination before entering anything. If a private HTTP address changes or the original mapping is lost, check the server and drive before replacing the credential.
- Choose **Test connection**, then **Save connection** within five minutes. **Change** lets you adjust and retest. **Back** leaves the old connection active. Saving starts in monitor-only mode. If an earlier command needs review, check the actual queue before acknowledging it in Connections.
- In 0.2.0, **Edit** requires entering credentials again. A new test replaces the previous test for that service. A failed edit leaves the current saved service in place. If a tab is stale, reopen the editor. Review pending work and disable protection before changing download clients. **Disconnect** removes the saved entry. Revoke the original credential at the service if necessary.
- **Review drive mapping** means the configured drive route changed or disappeared. Check the intended drive before editing and retesting. No previous permission follows the new route. For a service you want to move into startup JSON, disconnect the website entry before adding the deployment entry.
- Keep `connections.key` private, mode 0600. It is generated when storing website connections. Back up the entire stopped state directory including this file before upgrading. Restore the matching key and database together if startup reports a key error. Anyone with both can recover credentials. For rollback, restore the previous image, configuration and its matching stopped backup. Older builds cannot run these new connections.

### Server-managed connections


The default configuration makes no outbound requests. Select **Connections → Add connection** to see available integrations. An administrator first provisions allowed destinations in the startup JSON. The dashboard then tests and saves each connection explicitly. The following is an illustrative `Providers` array. Use only the entries you need, with your own trusted addresses. Store actual credentials in separate protected files mounted read-only where applicable.

```json
[
  {"Kind":"ntfy","URL":"https://notify.example.invalid","Topic":"private-topic","SecretFile":"/run/secrets/notify"},
  {"Kind":"qb","URL":"https://torrent.example.invalid","Username":"operator","SecretFile":"/run/secrets/client-password","Volume":"archive","Prefix":"/downloads"},
  {"Kind":"sab","URL":"https://news.example.invalid","SecretFile":"/run/secrets/client-api-key","Volume":"archive"}
]
```

Keep each SecretFile outside the monitored tree on a private, local filesystem. Use a clean absolute path with no symlink components, one regular file per credential, a single line and at most 4,096 bytes. Use mode 0600 when the file is owned by the service user. A failed retest invalidates the earlier approval even when the previous file is restored. Test again before saving.

Use HTTPS and omit the trailing slash. Plain HTTP is permitted only for an explicit private or loopback IP and provides no transport encryption. Avoid credentials on untrusted networks. Each secret file contains one token, password or key. ntfy can omit its secret for a deliberately anonymous server. Protect topic names. Changing endpoints, credentials or provider settings requires a new test and save. No saved connection is needed to monitor storage.

- **ntfy** · Choose **Test connection**, then **Send test notification**. Check your phone and choose **Save connection**. In 0.2, a new save requires a matching server receipt within five minutes of the health check. A failed send or a new test clears the receipt. Retest after a credential change. Previously saved connections continue to work. Saving enables incident notifications with server name, drive name and capacity. A drive has one pending alert. In 0.2, its low-space preference also controls pressure messages. Outages remain enabled. A newer incident replaces it. DiskBeacon tries up to three times on HTTP 429 and 503 and checks the drive state and saved connection before retrying. Changing or disconnecting the saved connection invalidates old queued alerts. An in-flight message may still arrive. It cannot guarantee delivery to a phone or replay missed alerts while offline.
- **qBittorrent and SABnzbd** start with read-only estimates. For opt-in controls on supported versions, follow [the protection guide](PROTECTION.md). Each adapter accepts a final volume and an optional [temporary volume](PROTECTION.md#working-on-an-ssd-and-finishing-on-another-drive). The monitor-only projection groups matching device observations, accounts for active work before waiting candidates and subtracts the critical reserve and largest configured outside buffer per pool. This illustrates fit only. It cannot establish true future capacity. SABnzbd repair and extraction peaks, ambiguous paths and unknown active writers require review. Existing jobs may change during an observation.
- No production client compatibility is claimed. Preserve client-native safeguards. Use only isolated test clients while evaluating this build.

Use **Previous jobs** and **Next jobs** above a long list to see up to 100 jobs at a time. Ordering can change as new readings arrive. Check the client and job before confirming any action. **Connection checks incomplete** means a reading is pending or unavailable. You can still use **Disable all** while a protection mode is active.

If you sign out, lose the dashboard connection, leave Connections or disarm the client while choosing a file, check the queue before selecting the file again. A request already delivered to the server cannot be recalled by signing out. Use **Cancel submission** for a file still waiting in DiskBeacon.

## Backup and recovery

A failed database write or detected replacement disables further state writes. A successful health check only means the web process is alive. Investigate the storage warning before restarting. A quota-limited writer can run out of room on a drive that looks healthy. Keep protections in monitor mode unless the clients and monitor share a verified usable budget.

Stop DiskBeacon before copying the entire private data directory, deployment configuration and secret files to protected storage. Restore a consistent set using the same build. Start with providers omitted, confirm the intended storage and configuration, and recheck integrations deliberately. Never open a newer schema with an older binary. Restore the matching state backup if a downgrade is necessary.

### Single-drive Docker backup

These Bash examples apply only to the unmodified [manual single-drive installation](#manual-single-drive-installation) with a named volume. First save your Compose file, private `.env`, exact local image ID and source bundle separately. Store everything outside the project and monitored folders. Protect these files like passwords. Disable protection and confirm the original project and account. Run from that project's directory.

```bash
(
  set -euo pipefail
  umask 077
  docker compose stop diskbeacon
  id=$(docker compose ps --all --quiet diskbeacon)
  test -n "$id"
  test "$(docker inspect --format '{{.State.Status}}' "$id")" = exited
  test "$(docker inspect --format '{{.State.ExitCode}}' "$id")" = 0
  save=$(mktemp -d "$HOME/diskbeacon-backup.XXXXXXXX")
  docker cp -a "$id:/data/state" - > "$save/state.tar"
  tar -tf "$save/state.tar" | grep -Fx state/diskbeacon.db
  (cd "$save" && sha256sum state.tar > SHA256SUMS)
  printf 'Private backup saved in %s\n' "$save"
)
```

Only a completed archive with its checksum is a backup. Keep a second protected copy off the server. Use `docker compose start diskbeacon` if you are resuming the original after a routine backup. Leave it stopped for an upgrade or recovery.

### Restore without overwriting the original

Use the same trusted image, Compose file and storage mapping. Set `save` to the backup directory printed above. Choose a **new, unused** project name. The example uses `beaconrecovery`. Keep the old service stopped and the original volume intact. Verify the archive source yourself. A checksum can detect damage but cannot establish who supplied an archive.

```bash
(
  set -euo pipefail
  : "${save:?Set save to your private backup directory}"
  (cd "$save" && sha256sum --check SHA256SUMS)
  project=beaconrecovery
  present=$(docker volume ls -q --filter "name=^${project}_diskbeacon_state$")
  test -z "$present"
  existing=$(docker compose -p "$project" ps --all --quiet)
  test -z "$existing"
  docker compose -p "$project" create diskbeacon
  id=$(docker compose -p "$project" ps --all --quiet diskbeacon)
  test "$(docker inspect --format '{{.State.Status}}' "$id")" = created
  test "$(docker inspect --format '{{range .Mounts}}{{if eq .Destination "/data"}}{{.Name}}{{end}}{{end}}' "$id")" = "${project}_diskbeacon_state"
  docker cp -a - "$id:/data" < "$save/state.tar"
  docker compose -p "$project" start diskbeacon
)
```

If a command fails, keep both volumes and investigate before continuing. Sign in with the password at backup time. Check the original drive, rules, incidents and last scan. If setup appears unexpectedly, stop the recovery project immediately. Keep using the chosen project name for subsequent commands. Never run two controllers against the same storage. For host binds or Portainer, restore the entire stopped state into a separate private directory or volume using your platform's backup tools. Preserve the service UID, permissions and original directory layout. Never restore only the database while the server is running.

## Development

Use Linux with Go 1.26.12, a C compiler for race tests, Python 3.10+ and Chromium. The checker needs `unshare` from util-linux, `ip` from iproute2 and permission to create unprivileged user, network and mount namespaces. It verifies isolation before bringing up private loopback or mounting the browser test's temporary RAM filesystem. If this is blocked, use a compatible test runner. Keep host networking and permissions unchanged. These prerequisites apply only to development. Existing installations need no configuration or database changes for these checks.

Run the entire checker after each phase.

```sh
python3 -m venv .venv
.venv/bin/python -m pip install playwright==1.62.0
.venv/bin/python -m playwright install chromium
.venv/bin/python -B scripts/check.py
```

See [developer rules](../AGENTS.md), [roadmap](../ROADMAP.md), [verification evidence](EVIDENCE.md), [test register](TESTING.md), [storage safety](SPACE-POLICY.md), [release policy](RELEASES.md), [hardware rehearsal](QUALIFICATION.md) and [changelog](../CHANGELOG.md). The [specification](../SPEC.md) and [original design](../DESIGN.md) include future capabilities. Licensing and publication remain owner decisions.
