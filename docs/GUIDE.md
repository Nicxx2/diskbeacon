# DiskBeacon setup and administration

[Back to the quick start](../README.md#docker-compose) · [First sign-in](#first-sign-in) · [Forgot your password?](#password-recovery) · [Upgrade guide](#upgrading-an-earlier-install)

A local Linux storage dashboard with optional alerts, download estimates and opt-in protection. [Pull the published Docker image](#using-a-published-docker-image) or run a local build.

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

Open the local dashboard. Use the single-use setup code from `data/admin.key` for a native installation, or run the command in the [Docker quick start](../README.md#docker-compose). The native binary also supports `-data ./data -setup-code` while setup is pending. With `-key-file`, supply a protected file containing 32 random bytes encoded in 64 hex characters and use that value directly. Never place the password in an environment variable or pass it as a command argument.

Choose a case-sensitive username of 1–64 ASCII letters, digits, dots, underscores or hyphens, beginning with a letter or digit. Choose a separate password of 12–128 characters. Save both in a password manager. The server stores one administrator with a random 16-byte salt and a PBKDF2-HMAC-SHA256 hash using 600,000 iterations. The original code file stays private on disk but cannot create another account or sign in after setup. A pre-setup backup still permits its original code. Protect all backups.

**If the connection drops**, use **Retry dashboard**. This only reads the session. A successful claim can leave you signed in or require a normal sign-in if the cookie did not arrive. A completed claim cannot be repeated. Choose **Sign out** to end a possible session on a shared device. If another tab created the administrator, sign in with those credentials. Never remove the database or create a fresh volume to resolve a browser problem.

The password check and setup share a limit of eight failed attempts per minute. Private sessions expire after eight hours and end on restart. Use loopback or a trusted SSH tunnel. The built-in HTTP server does not encrypt traffic. Keep a trusted hostname and browser profile for DiskBeacon. Cookies can cross ports on one host. The session cookie is HTTP-only, same-site Strict and restricted to the API path. Do not rely on port numbers or cookie paths to separate untrusted services. The HTTP listener requires a matching browser origin and ignores forwarded origin headers.

**Signing out** clears the private view. When storage is available, the browser shares a pending flag with other tabs on that origin. It contains no credentials. If the server reply is lost, use **Retry sign out** after reconnecting. Assume the old session may still be active until confirmed. Clear site cookies before leaving a shared browser. Signing out does not stop monitoring or disarm previously authorised protection.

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

- After a backwards clock correction, a folder scan dated in the future is hidden. You can scan again once the drive has a current reading. The next complete scan establishes a new baseline. A second complete scan at a later time can show changes again.
- **Offline** means the browser lost contact with DiskBeacon. It checks again automatically. The last readings stay visible, but navigation and controls are unavailable until a fresh response arrives. You can still sign out. An open rules form keeps its draft for the selected drive. Removing that drive closes the form.
- Available space is the filesystem's reported unprivileged capacity. Used and reserved blocks are shown separately. Other applications can have different quotas, privileges and write permissions. An observed reading does not certify mount identity, disk health or writer access.
- Rules use decimal GB or whole percentages. Defaults are 5% critical, 10% warning and 12% recovery, with 30-second samples and five minutes of sustained recovery. Free inode thresholds are 2%, 5% and 7% when available. Saved per-drive rules take precedence over startup defaults.
- Incident history stores up to 200 transitions. The available-space chart starts after two changed, comparable readings at least 15 minutes apart. It shows up to seven days. No periodic writes for unchanged capacity. Future points and points older than the chart window stay off the dashboard. After the clock moves back, new valid readings can replace the affected history.
- A manual scan reads metadata, counts allocated blocks and keeps up to 100 largest top-level groups. A directory can be busy, partially readable or contain nested mounts. Skipped entries produce partial results. A single scan is bounded to 10 minutes, 2 million entries, 64 levels, 4096 groups and 100,000 hard-link identities. Changes require two complete comparable scans. An interrupted or partial scan leaves the previous complete comparison available. Wait five seconds before retrying. A scan that finds the configured root has changed cannot become the next comparison. Shared extents, hard links and snapshots can make estimates differ from capacity.
- `/healthz` reports process liveness only. Check the dashboard for storage state. If local state fails, resolve the issue and restart. A corrupt or newer database fails startup. Read-only mode remains available for diagnosis.

## Using a published Docker image

The [one-drive quick start](../README.md#docker-compose) and [compose.yaml](../compose.yaml) use a published image. Supply just `BEACON_STORAGE` in your private `.env` file or Portainer stack. The path must be an existing absolute directory on the Docker host. Verify the drive is mounted before starting.

1. For a fresh install, save the quick-start YAML as `compose.yaml`. For an existing installation, stop and back up first. Keep the same Compose project name, custom settings and state volume. Do not switch a bind-mounted installation to this template.
2. Run `docker compose config -q`, then `docker compose pull diskbeacon` and `docker compose up -d --wait`. Follow [first sign-in](#first-sign-in) on a new installation. An existing account should still work.
3. For an upgrade, review the release notes, check the [published tags](https://hub.docker.com/r/nicxx2/diskbeacon/tags) and edit the image tag after taking a stopped backup. Keep the old image digest and matching backup for rollback. Use a specific version without the Git tag’s leading `v`. The unversioned image name requests `latest`, which is reserved for stable releases.

**Prefer a version variable?** The separate [compose.hub.yaml](../compose.hub.yaml) template requires `DISKBEACON_VERSION` as well as `BEACON_STORAGE`. Use that template if your stack already manages its version this way. The quick-start YAML pins the image directly and ignores `DISKBEACON_VERSION`.

### Build a local Docker image

For development, run this from the source directory on a Linux host with BuildKit. In a separate project directory, copy the quick-start YAML and replace the image line with `image: diskbeacon:local` and the pull policy with `pull_policy: never`. Keep your test storage and state separate from any existing installation.

```sh
docker build --label "org.opencontainers.image.version=$(cat VERSION)" -t diskbeacon:local .
```

Set `BEACON_STORAGE` in the test project’s `.env` and run `docker compose up -d --wait` there. Skip the pull command for a local build. Use the same first sign-in steps.

## Docker with a configuration file

Use a recent Docker Compose v2 with support for `--wait`, `pull_policy` and `create_host_path`. For the common one-drive setup, use the [quick start](../README.md#docker-compose). The required value is `BEACON_STORAGE`. If you also want custom display names, copy [the example environment](../.env.example) to `.env` and edit its values. Running `docker compose config -q` checks syntax. Verify the actual host mount before starting. All normal checks and scans run under UID 65532 in the image. Grant only the read and traverse permissions needed. Never mount the host root or Docker socket. Use a recent Linux kernel with read-only submount support, and avoid writable nested mounts.

### One file for one or more drives

For a fresh Linux installation with Docker Compose, pick the [one-drive](https://github.com/Nicxx2/diskbeacon/raw/88f059c1ee5282d5eeee7d58bfae751a86a145b4/docs/releases/0.1.0/compose.one-drive.yaml) or [two-drive](https://github.com/Nicxx2/diskbeacon/raw/88f059c1ee5282d5eeee7d58bfae751a86a145b4/docs/releases/0.1.0/compose.two-drives.yaml) example for 0.1.0. Save it as `compose.yaml`. Edit the quoted paths at the top and check that the correct filesystems are mounted. Follow [steps 3 and 4](../README.md#docker-compose). Neither download needs a separate settings file. The two-drive file creates settings in a private volume using a network-disabled BusyBox helper. The helper exits after writing the settings. Keep credentials out of the YAML.

For an existing one-drive quick start, stop and [back up](#backup-and-recovery) the original project before switching files. Retain the same project, named volume, first drive ID `data` and path. Copy any custom display names. For a third drive, duplicate the second path definition, its read-only bind and its inline volume entry. For example, change `x-backup` to `x-media` in the copy and use `&media`, `*media`, `/storage/media` and ID `media` consistently. Use a distinct host path. Separate the inline entries with commas. Keep all existing IDs intact.

Run `docker compose config -q` and `docker compose up -d --force-recreate --wait`. Sign in with the existing account and check the drive readings. If setup appears unexpectedly, stop and verify the original volume. Keep using the advanced file below if you have providers configured.

### Adding more drives or ntfy to a quick-start install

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

**Phase 9** keeps the existing configuration, administrator, storage markers and SQLite schema. Back up the stopped service’s state and configuration together. Restore both with the matching earlier binary to roll back. Protection starts disarmed. If a volume check is overdue by more than two sampling intervals, a successful reading starts a fresh recovery wait. A delayed or failed check can keep a download waiting longer. This is expected. Check the drive, server clock and available space before intervening.

**Phase 8** requires no database migration or new settings. A processing notice can remain visible after SABnzbd removes an item from the download queue. Both clients wait for processing to end and capacity to recover. If a slow torrent check ends in an uncertain result, inspect that exact job before acknowledging. Never add another copy to clear the warning. Keep the existing state, credentials, mounts and marker files when upgrading. Roll back using the stopped service’s pre-upgrade backup and matching configuration.

**Phase 7** keeps the same storage schema, account and single-root configuration. Unchanged provider settings retain their fingerprints. No new fields are required. Stop the service and keep a private copy of state and configuration together before changing them. Restore both when rolling back. Older builds cannot interpret the new split profile. Keep original descriptors and review both clients after an upgrade. Adding a temporary mapping or allowances changes the connection fingerprint and requires testing and saving again. Reconcile any waiting receipts first.

The earlier key-only review build used a JSON bind and `./data`. The new default Compose file uses a named volume, which would start a separate installation. **Keep the old binds.** Stop the earlier build, back up the entire state and configuration, and use `docker compose -f compose.config.yaml up -d --build` with your existing files, user IDs and project name. Native builds can keep their existing flags.

Use the original `admin.key` or configured `-key-file` once to create the account. The old key alone no longer signs in. Creating the account saves a salted password hash and advances the SQLite schema from 1 to 2 in a single transaction. Earlier builds reject that database. To roll back, stop the service and restore the old binary **and its pre-upgrade state backup** together. If a previously configured installation unexpectedly shows first-run setup, stop and check the volume, project name, backup and paths first.

## Optional connections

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

- **ntfy** checks the health endpoint. Only an explicit test message demonstrates publish acceptance. Saving enables incident notifications with server name, drive name and capacity. A drive has one pending alert. A newer incident replaces it. DiskBeacon tries up to three times on HTTP 429 and 503 and checks the drive state and saved connection before retrying. Changing or disconnecting the saved connection invalidates old queued alerts. An in-flight message may still arrive. It cannot guarantee delivery to a phone or replay missed alerts while offline.
- **qBittorrent and SABnzbd** start with read-only estimates. For opt-in controls on supported versions, follow [the protection guide](PROTECTION.md). Each adapter accepts a final volume and an optional [temporary volume](PROTECTION.md#working-on-an-ssd-and-finishing-on-another-drive). The monitor-only projection groups matching device observations, accounts for active work before waiting candidates and subtracts the critical reserve and largest configured outside buffer per pool. This illustrates fit only. It cannot establish true future capacity. SABnzbd repair and extraction peaks, ambiguous paths and unknown active writers require review. Existing jobs may change during an observation.
- No production client compatibility is claimed. Preserve client-native safeguards. Use only isolated test clients while evaluating this build.

Use **Previous jobs** and **Next jobs** above a long list to see up to 100 jobs at a time. Ordering can change as new readings arrive. Check the client and job before confirming any action. **Connection checks incomplete** means a reading is pending or unavailable. You can still use **Disable all** while a protection mode is active.

If you sign out, lose the dashboard connection, leave Connections or disarm the client while choosing a file, check the queue before selecting the file again. A request already delivered to the server cannot be recalled by signing out. Use **Cancel submission** for a file still waiting in DiskBeacon.

## Backup and recovery

A failed database write or detected replacement disables further state writes. A successful health check only means the web process is alive. Investigate the storage warning before restarting. A quota-limited writer can run out of room on a drive that looks healthy. Keep protections in monitor mode unless the clients and monitor share a verified usable budget.

Stop DiskBeacon before copying the entire private data directory, deployment configuration and secret files to protected storage. Restore a consistent set using the same build. Start with providers omitted, confirm the intended storage and configuration, and recheck integrations deliberately. Never open a newer schema with an older binary. Restore the matching state backup if a downgrade is necessary.

### Single-drive Docker backup

These Bash examples apply only to the unmodified named-volume [quick start](../README.md#docker-compose). First save your Compose file, private `.env`, exact local image ID and source bundle separately. Store everything outside the project and monitored folders. Protect these files like passwords. Disable protection and confirm the original project and account. Run from that project's directory.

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
